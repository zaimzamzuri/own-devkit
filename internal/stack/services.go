package stack

// Services: databases, the mail catcher and the web server, run in the
// background with no window, listening only on 127.0.0.1, so they're
// never reachable from the network and Windows Firewall never asks. They
// keep running when the app closes; Stop or Stop all ends them.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
	"github.com/zaimzamzuri/own-devkit/internal/files"
)

// ServiceState is how a service is.
type ServiceState struct {
	Running bool `json:"running"` // our copy is running
	// Taken: another program on this PC (another database server, say) has its port.
	Taken bool   `json:"taken,omitempty"`
	Port  int    `json:"port"`
	Note  string `json:"note,omitempty"`
	UI    string `json:"ui,omitempty"` // its own page, on the port it really has
}

// inboxPort is where Mailpit's inbox listens: 7000 above its SMTP port, so
// 8025 for the usual 1025, and it moves along when the SMTP port does.
func inboxPort(smtp int) int { return smtp + 7000 }

// fill puts a service's ports into a note or address from the catalog.
func fill(text string, port int) string {
	return strings.NewReplacer("{port}", strconv.Itoa(port), "{inbox}", strconv.Itoa(inboxPort(port))).Replace(text)
}

// ports are every port a service listens on.
func (s *Stack) ports(t catalog.Tool, port int) []int {
	switch t.Name {
	case "mailpit":
		return []int{port, inboxPort(port)}
	case "caddy":
		if h := s.HTTPSPort(); h > 0 {
			return []int{port, h}
		}
	}
	return []int{port}
}

// portHolder says, in general terms, what usually holds a service's port, for
// when the program itself can't be told. It names no other product: a database
// server often comes inside another program.
func portHolder(t catalog.Tool) string {
	switch t.Name {
	case "mariadb", "mysql":
		return "another MySQL or MariaDB server, perhaps one that came with another program"
	}
	return "another " + t.Title + ", perhaps one that came with another program"
}

// inUse says what has a port: the program itself, when that can be told, or
// else what it usually is. stop starts the advice: when Windows keeps the
// port back, there's nothing to stop.
func inUse(port int, what, usually string) (said, stop string) {
	name, more := listener(port)
	if name == "" && keptBack(port) {
		return fmt.Sprintf("Windows keeps back port %d%s (it holds some for Hyper-V, WSL and Docker)", port, what), ""
	}
	if name == "" {
		name, more = "something else", usually
	}
	if more != "" {
		more = " (" + more + ")"
	}
	return fmt.Sprintf("%s on %s already uses port %d%s%s", name, thisPC, port, what, more), "stop it, or "
}

// PortTaken is why a service can't start: another program has its port.
type PortTaken struct {
	Tool  string `json:"tool"`
	Port  int    `json:"port"`
	HTTPS bool   `json:"https,omitempty"` // it's the web server's port for HTTPS
	Free  int    `json:"free,omitempty"`  // one to give the service instead
	said  string
}

func (e *PortTaken) Error() string { return e.said }

// portTaken says that something has p, a service's port or its second one.
func (s *Stack) portTaken(t catalog.Tool, port, p int) error {
	e := &PortTaken{Tool: t.Name, Port: p}
	switch {
	case p == port:
		e.Free = s.freePort(t, port)
		said, stop := inUse(p, "", portHolder(t))
		e.said = fmt.Sprintf("%s: %sgive %s another port", said, stop, t.Title)
	case t.Name == "caddy":
		e.HTTPS, e.Free = true, s.freePort(t, p)
		said, stop := inUse(p, ", where projects would answer over HTTPS", "another web server"+likeIIS)
		e.said = said + ": " + stop + "give HTTPS another port in Settings (8443, say)"
	default: // Mailpit's inbox
		e.Free = s.freePort(t, port)
		said, stop := inUse(p, ", where "+t.Title+"'s inbox would be", "another "+t.Title+", say")
		e.said = fmt.Sprintf("%s: %sgive %s another port (the inbox moves with it)", said, stop, t.Title)
	}
	return e
}

// freePort is a port to give a service instead of one that's taken: the
// next that nothing has, no other service of the kit either. The web
// server's 80 and 443 become 8080 and 8443, as people know them.
func (s *Stack) freePort(t catalog.Tool, taken int) int {
	kits := map[int]bool{}
	for _, o := range catalog.All().Tools {
		if o.Service != nil && o.Name != t.Name {
			for _, p := range s.ports(o, s.portOf(o)) {
				kits[p] = true
			}
		}
	}
	from := taken + 1
	if t.Name == "caddy" {
		kits[s.Settings().WebPort], kits[s.HTTPSPort()] = true, true
		if from < 1024 {
			from = taken + 8000
		}
	}
	for p := from; p < from+100; p++ {
		all := []int{p}
		if t.Name == "mailpit" {
			all = append(all, inboxPort(p))
		}
		if !slices.ContainsFunc(all, func(q int) bool { return q > 65535 || kits[q] || !freeNow(q) }) {
			return p
		}
	}
	return 0
}

// takenPort is the first of a service's ports that something else has.
func (s *Stack) takenPort(t catalog.Tool, port int) int {
	for _, p := range s.ports(t, port) {
		if listening(p) {
			return p
		}
	}
	return 0
}

// State says whether our copy of a service is running (its process is
// alive), or whether something else holds its port.
func (s *Stack) State(t catalog.Tool) ServiceState {
	if t.Service == nil {
		return ServiceState{}
	}
	port := s.portOf(t)
	st := ServiceState{Running: s.ours(t), Port: port, Note: fill(t.Service.Note, port), UI: fill(t.Service.UI, port)}
	st.Taken = !st.Running && s.takenPort(t, port) != 0
	return st
}

// ours says whether the service's process, started here, is alive.
func (s *Stack) ours(t catalog.Tool) bool {
	pidFile := filepath.Join(s.Root, "run", t.Name+".pid")
	if t.Name == "postgresql" {
		// pg_ctl starts it; PostgreSQL keeps its own PID file.
		v := s.Active(t.Name)
		if v == "" {
			return false
		}
		pidFile = filepath.Join(s.DataDir("postgresql"), s.lineOf(t, v), "postmaster.pid")
	}
	return livePID(pidFile) != 0
}

// pidIn is the process number in a PID file, and when that process started
// by the file's own word (the zero time when it doesn't say), give or take
// about.
func pidIn(file string) (pid int, began time.Time, about time.Duration) {
	b, err := os.ReadFile(file)
	if err != nil {
		return 0, began, 0
	}
	lines := strings.Split(string(b), "\n")
	number := func(i int) int64 {
		if i >= len(lines) {
			return 0
		}
		n, _ := strconv.ParseInt(strings.TrimSpace(lines[i]), 10, 64)
		return max(n, 0)
	}
	if ms := number(1); ms > 0 { // ours (see keepPID)
		began, about = time.UnixMilli(ms), time.Second
	} else if sec := number(2); sec > 0 { // PostgreSQL's, from a moment into its start
		began, about = time.Unix(sec, 0), time.Minute
	}
	return int(number(0)), began, about
}

// livePID is the process a PID file names, or 0 when it's gone. Another one
// may have its number by now: numbers are given out again, after a restart
// of the computer say, and a portable kit's files come along to the next
// computer. When it started tells them apart.
func livePID(file string) int {
	pid, began, about := pidIn(file)
	if pid == 0 || !alive(pid) {
		return 0
	}
	at := startedAt(pid)
	switch {
	case at.IsZero():
	case began.IsZero(): // a file from v0.21.1 or older: written right after the start
		if st, err := os.Stat(file); err != nil || at.After(st.ModTime().Add(2*time.Second)) {
			return 0
		}
	case at.Sub(began).Abs() > about:
		return 0
	}
	return pid
}

// keepPID writes the PID file of a program just started: its number, and
// when it started.
func (s *Stack) keepPID(name string, pid int) error {
	defer s.watchDrive(false)
	return os.WriteFile(filepath.Join(s.Root, "run", name+".pid"), []byte(pidText(pid)), 0o644)
}

func pidText(pid int) string {
	text := strconv.Itoa(pid)
	if at := startedAt(pid); !at.IsZero() {
		text += "\n" + strconv.FormatInt(at.UnixMilli(), 10)
	}
	return text
}

func (s *Stack) portOf(t catalog.Tool) int {
	if t.Name == "caddy" {
		return s.Settings().WebPort
	}
	if p := s.Settings().Ports[t.Name]; p > 0 {
		return p
	}
	return t.Service.Port
}

// SetPort moves a service to another port (say, when MySQL already has
// 3306), from its next start.
func (s *Stack) SetPort(t catalog.Tool, port int) error {
	if t.Service == nil {
		return fmt.Errorf("%s isn't a service", t.Title)
	}
	min := 1024
	if t.Name == "caddy" {
		min = 80
	}
	max := 65535
	if t.Name == "mailpit" {
		max = 65535 - 7000 // its inbox is 7000 above
	}
	if port < min || port > max {
		return fmt.Errorf("pick a port from %d to %d", min, max)
	}
	if s.State(t).Running {
		return fmt.Errorf("stop %s first", t.Title)
	}
	was := s.portOf(t)
	return s.Update(func(st *Settings) { st.moveTo(t.Name, was, port) })
}

// SetWebPort gives the web server another port. When it runs, it's there
// after RefreshWeb.
func (s *Stack) SetWebPort(port int) error {
	if port < 80 || port > 65535 {
		return errors.New("pick a port from 80 to 65535")
	}
	was := s.Settings().WebPort
	if port == was {
		return nil
	}
	if port == s.HTTPSPort() {
		return errors.New("that's the port for HTTPS: pick another, such as 8080")
	}
	if !freeNow(port) {
		said, stop := inUse(port, "", "another web server"+likeIIS)
		return errors.New(said + ": " + stop + "pick another port")
	}
	return s.Update(func(st *Settings) { st.moveTo("caddy", was, port) })
}

// connects says whether something takes a connection to 127.0.0.1 at a port.
func connects(port int) bool {
	c, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(port), 300*time.Millisecond)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

// freeNow says whether a program can have a port of 127.0.0.1: nothing
// listens there, a frozen program neither (it doesn't answer, but has it),
// and the system doesn't keep it back. It tries the port for a moment, so
// only a start asks this, never a look at how things are.
func freeNow(port int) bool {
	if listening(port) {
		return false
	}
	if everywhere(port) {
		return true // (trying it would mean every address)
	}
	l, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		return false
	}
	l.Close()
	return true
}

// freePorts are the next n ports, from one on, that a program can have.
func freePorts(from, n int) []int {
	var out []int
	for p := from; len(out) < n; p++ {
		if freeNow(p) {
			out = append(out, p)
		}
	}
	return out
}

// comesUp waits until a program just started answers on its port. If it ends
// before that, there's nothing to wait for, and its log says why. (Without a
// look at the program itself, another one's answer there would pass for it.)
func comesUp(ctx context.Context, title string, port int, runs func() bool, d time.Duration, log string) error {
	for end := time.Now().Add(d); time.Now().Before(end) && ctx.Err() == nil; time.Sleep(50 * time.Millisecond) {
		if !runs() {
			return fmt.Errorf("%s stopped again as it started: %s (its log: %s)", title, lastLines(stripANSI(tail(log, 2000)), 3), log)
		}
		if listening(port) {
			return nil
		}
	}
	return fmt.Errorf("%s started but isn't answering on port %d: see its log in %s", title, port, log)
}

func (s *Stack) logFile(name string) string { return filepath.Join(s.Root, "logs", name+".log") }

// spawn starts a program in the background, its output in its log, and
// keeps its process ID so Stop can find it.
func (s *Stack) spawn(name string, env []string, prog string, args ...string) error {
	log, err := os.OpenFile(s.logFile(name), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer log.Close()
	fmt.Fprintf(log, "\n--- %s: starting %s\n", time.Now().Format(time.DateTime), filepath.Base(prog))
	cmd := exec.Command(prog, args...)
	cmd.Dir = filepath.Dir(prog)
	cmd.Stdout, cmd.Stderr = log, log
	if env != nil {
		cmd.Env = append(os.Environ(), env...)
	}
	hide(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	defer detach(cmd)
	return s.keepPID(name, cmd.Process.Pid)
}

// run runs a program to completion, hidden.
func (s *Stack) run(ctx context.Context, name, prog string, args ...string) error {
	return s.runAs(ctx, "", name, prog, args...)
}

// runAs keeps its process ID while it runs, too: a program goes on when this
// one is ended from outside.
func (s *Stack) runAs(ctx context.Context, id, name, prog string, args ...string) error {
	cmd := exec.CommandContext(ctx, prog, args...)
	cmd.Dir = filepath.Dir(prog)
	hide(cmd)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Start()
	if err == nil {
		if id != "" {
			s.keepPID(id, cmd.Process.Pid)
			defer os.Remove(filepath.Join(s.Root, "run", id+".pid"))
		}
		err = cmd.Wait()
	}
	log, _ := os.OpenFile(s.logFile(name), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if log != nil {
		log.Write(out.Bytes())
		log.Close()
	}
	if err != nil {
		return fmt.Errorf("%s: %v: %s", filepath.Base(prog), err, lastLines(out.String(), 3))
	}
	return nil
}

// runLeaving is run for a program that starts another one and leaves it
// running. On Windows that one keeps the output open too, and whoever waits
// for the end of it waits until the other one ends. So it goes into the log
// itself, which nobody waits for.
func (s *Stack) runLeaving(ctx context.Context, name, prog string, args ...string) error {
	log, err := os.OpenFile(s.logFile(name), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer log.Close()
	from, _ := log.Seek(0, io.SeekEnd)
	cmd := exec.CommandContext(ctx, prog, args...)
	cmd.Dir = filepath.Dir(prog)
	cmd.Stdout, cmd.Stderr = log, log
	hide(cmd)
	if err := cmd.Run(); err != nil {
		said := readFile(s.logFile(name))
		return fmt.Errorf("%s: %v: %s", filepath.Base(prog), err, lastLines(said[min(int(from), len(said)):], 3))
	}
	return nil
}

// stopPIDs ends every program whose PID file's name starts with prefix.
func (s *Stack) stopPIDs(prefix string) {
	for _, f := range files.In(filepath.Join(s.Root, "run"), prefix+"*.pid") {
		s.stopPID(strings.TrimSuffix(filepath.Base(f), ".pid"))
	}
}

// stopPID ends the program a PID file names, and what it started.
func (s *Stack) stopPID(name string) {
	f := filepath.Join(s.Root, "run", name+".pid")
	if pid := livePID(f); pid != 0 {
		if kill(pid); livePID(f) == pid {
			return // it wouldn't: it still runs, and is known to
		}
	}
	os.Remove(f)
}

func (s *Stack) lineOf(t catalog.Tool, version string) string {
	for _, b := range t.Versions {
		if b.Version == version {
			return b.Line
		}
	}
	return strings.Join(strings.SplitN(version, ".", 3)[:2], ".")
}

// oneService has one service at a time start or stop: in this program, and
// in the kit's others (the window, own in a terminal).
func (s *Stack) oneService() (done func()) {
	s.svcMu.Lock()
	unlock := s.lock("services", 2*time.Minute)
	return func() { unlock(); s.svcMu.Unlock() }
}

// Start starts a service with the version in use.
func (s *Stack) Start(ctx context.Context, t catalog.Tool) error {
	defer s.oneService()()
	return s.start(ctx, t)
}

// EnsureStarted starts a service unless the kit's own copy runs already
// (a project's run, while another project's run may be starting it).
func (s *Stack) EnsureStarted(ctx context.Context, t catalog.Tool) error {
	defer s.oneService()()
	if s.ours(t) {
		return nil
	}
	return s.start(ctx, t)
}

func (s *Stack) start(ctx context.Context, t catalog.Tool) error {
	if t.Service == nil {
		return fmt.Errorf("%s isn't a service", t.Title)
	}
	v := s.Active(t.Name)
	if v == "" {
		return fmt.Errorf("install %s first", t.Title)
	}
	port := s.portOf(t)
	if s.ours(t) {
		return fmt.Errorf("%s is already running", t.Title)
	}
	for _, p := range s.ports(t, port) {
		if !freeNow(p) {
			return s.portTaken(t, port, p)
		}
	}
	dir := s.ToolDir(t.Name, v)
	switch t.Name {
	case "mariadb":
		data := filepath.Join(s.DataDir("mariadb"), s.lineOf(t, v))
		if err := s.newData(t.Name, data, "mysql", func(made, id string) error {
			prog, args := setUpMariaDB(dir, made, port)
			err := s.runAs(ctx, id, "mariadb", prog, args...)
			if ini := filepath.Join(made, "my.ini"); fileExists(ini) { // (Windows' names its folder)
				writeIfNew(ini, strings.ReplaceAll(readFile(ini), filepath.ToSlash(made), filepath.ToSlash(data)))
			}
			return err
		}); err != nil {
			return fmt.Errorf("couldn't set MariaDB's data folder up: %w", err)
		}
		server := filepath.Join(dir, "bin", "mariadbd"+exeSuffix)
		if !fileExists(server) {
			server = filepath.Join(dir, "bin", "mysqld"+exeSuffix)
		}
		if err := s.spawn("mariadb", nil, server, append([]string{"--no-defaults", "--datadir=" + data, "--port=" + strconv.Itoa(port),
			"--bind-address=127.0.0.1", "--character-set-server=utf8mb4", "--collation-server=utf8mb4_unicode_ci"}, s.socketArgs("mariadb", dir)...)...); err != nil {
			return err
		}
		s.setAllPHP(s.phpSocket("mariadb"))
	case "mysql":
		data := filepath.Join(s.DataDir("mysql"), s.lineOf(t, v))
		server := filepath.Join(dir, "bin", "mysqld"+exeSuffix)
		if err := s.newData(t.Name, data, "mysql.ibd", func(made, id string) error {
			// root with no password, as the kit's other databases
			return s.runAs(ctx, id, "mysql", server, "--no-defaults", "--initialize-insecure", "--basedir="+dir, "--datadir="+made)
		}); err != nil {
			return fmt.Errorf("couldn't set MySQL's data folder up: %w", err)
		}
		if err := s.spawn("mysql", nil, server, append([]string{"--no-defaults", "--basedir=" + dir, "--datadir=" + data, "--port=" + strconv.Itoa(port),
			"--bind-address=127.0.0.1", "--mysqlx=OFF", "--log-error=" + s.logFile("mysql-server"),
			"--character-set-server=utf8mb4", "--collation-server=utf8mb4_unicode_ci"}, s.socketArgs("mysql", dir)...)...); err != nil {
			return err
		}
		if maria, err := catalog.Get("mariadb"); err != nil || !s.ours(maria) {
			s.setAllPHP(s.phpSocket("mysql"))
		}
	case "postgresql":
		data := filepath.Join(s.DataDir("postgresql"), s.lineOf(t, v))
		if err := s.newData(t.Name, data, "PG_VERSION", func(made, id string) error {
			return s.runAs(ctx, id, "postgresql", filepath.Join(dir, "bin", "initdb"+exeSuffix), "-D", made, "-U", "postgres", "-A", "trust", "-E", "UTF8", "--no-locale")
		}); err != nil {
			return fmt.Errorf("couldn't set PostgreSQL's data folder up: %w", err)
		}
		// It wouldn't start while any program has the number in its old PID
		// file, taking that for itself (after a restart of the computer).
		if old := filepath.Join(data, "postmaster.pid"); fileExists(old) {
			if pid, _, _ := pidIn(old); pid > 0 && alive(pid) {
				os.Remove(old)
			}
		}
		if err := s.runLeaving(ctx, "postgresql", filepath.Join(dir, "bin", "pg_ctl"+exeSuffix), "-D", data, "-l", s.logFile("postgresql-server"),
			"-o", fmt.Sprintf("-p %d -h 127.0.0.1", port), "start"); err != nil {
			return err
		}
	case "mailpit":
		os.MkdirAll(s.DataDir("mailpit"), 0o755)
		// Every PHP sends mail() here, on whatever port Mailpit has.
		s.setAllPHP(s.phpMail(port))
		if err := s.spawn("mailpit", nil, filepath.Join(dir, "mailpit"+exeSuffix), "--listen", "127.0.0.1:"+strconv.Itoa(inboxPort(port)),
			"--smtp", "127.0.0.1:"+strconv.Itoa(port), "--database", filepath.Join(s.DataDir("mailpit"), "mailpit.db")); err != nil {
			return err
		}
	case "caddy":
		if err := s.startWeb(dir, port); err != nil {
			return err
		}
	case "garnet":
		// It runs on the kit's .NET runtime, never on one installed on the PC.
		rt := s.Active("dotnet")
		if rt == "" {
			return errors.New("Garnet runs on the .NET runtime: add .NET Runtime in My kit (adding Garnet again does it too)")
		}
		root := s.ToolDir("dotnet", rt)
		// Redis' protocol, kept in memory; Lua on, for Laravel's queues
		if err := s.spawn("garnet", dotnetEnv(root), filepath.Join(dir, "GarnetServer"+exeSuffix), "--bind", "127.0.0.1", "--port", strconv.Itoa(port),
			"--lua", "--index", "16m", "--memory", "512m", "--logger-level", "Warning"); err != nil {
			return err
		}
	default:
		return fmt.Errorf("%s can't be started yet", t.Title)
	}
	log := s.logFile(t.Name)
	if t.Name == "mysql" {
		log = s.logFile("mysql-server")
	}
	if err := comesUp(ctx, t.Title, port, func() bool { return s.ours(t) }, 30*time.Second, log); err != nil {
		return err
	}
	s.follow(ctx, t, port)
	return nil
}

// newData has a database's data folder made, unless the file or folder a
// whole one has is there. It's made under another name: one that was cut
// short (OWN DevKit quit, say) looks whole, and lets nobody in. What made
// that one may be at it still, so it's ended, and the name is new each time.
func (s *Stack) newData(tool, data, has string, set func(made, id string) error) error {
	if fileExists(filepath.Join(data, has)) {
		return nil
	}
	id := "making-" + tool
	s.stopPID(id)
	dir, name := filepath.Split(data)
	clean := func() {
		for _, half := range files.In(dir, name+".new-*") {
			os.RemoveAll(half)
		}
	}
	clean()
	defer clean()
	os.MkdirAll(dir, 0o755)
	made := data + time.Now().Format(".new-150405.000")
	if err := set(made, id); err != nil {
		return err
	}
	if os.Remove(data); fileExists(data) { // (what v0.21.1 left halfway, or somebody else's)
		if err := files.Move(data, data+".old-"+time.Now().Format("20060102-150405")); err != nil {
			return err
		}
	}
	return files.Move(made, data)
}

// setAllPHP changes settings in every PHP's php.ini.
func (s *Stack) setAllPHP(kv map[string]string) {
	if len(kv) == 0 {
		return
	}
	for _, v := range s.Installed("php") {
		SetPHPIni(s.ToolDir("php", v), kv)
	}
}

// Stop stops a service. With the web server, the public links end: they'd
// lead to a port that's anyone's. (None starts meanwhile: see startTunnel.)
func (s *Stack) Stop(ctx context.Context, t catalog.Tool) error {
	defer s.oneService()()
	if t.Name == "caddy" {
		s.stopPIDs("tunnel-")
	}
	return s.stop(ctx, t)
}

// Pause stops one that's started again in a moment.
func (s *Stack) Pause(ctx context.Context, t catalog.Tool) error {
	defer s.oneService()()
	return s.stop(ctx, t)
}

// Restart stops a service, if it runs, and starts it.
func (s *Stack) Restart(ctx context.Context, t catalog.Tool) error {
	defer s.oneService()()
	return s.restart(ctx, t)
}

func (s *Stack) stop(ctx context.Context, t catalog.Tool) error {
	if t.Service == nil {
		return fmt.Errorf("%s isn't a service", t.Title)
	}
	if !s.ours(t) {
		// Never anything else's: another program may hold the same port.
		if t.Name == "caddy" {
			s.stopPIDs("apache")
			s.stopPIDs(phpProgram)
		}
		return nil
	}
	switch t.Name {
	case "postgresql":
		if v := s.Active(t.Name); v != "" {
			data := filepath.Join(s.DataDir("postgresql"), s.lineOf(t, v))
			s.run(ctx, "postgresql", filepath.Join(s.ToolDir(t.Name, v), "bin", "pg_ctl"+exeSuffix), "-D", data, "stop", "-m", "fast")
		}
	case "mariadb", "mysql":
		if v := s.Active(t.Name); v != "" {
			bin := filepath.Join(s.ToolDir(t.Name, v), "bin")
			admin := filepath.Join(bin, "mariadb-admin"+exeSuffix)
			if !fileExists(admin) {
				admin = filepath.Join(bin, "mysqladmin"+exeSuffix)
			}
			if fileExists(admin) && s.run(ctx, t.Name, admin, "-u", "root", "-h", "127.0.0.1", "-P", strconv.Itoa(s.portOf(t)), "shutdown") == nil {
				for i := 0; i < 40 && s.ours(t); i++ { // it finishes writing first
					time.Sleep(250 * time.Millisecond)
				}
				if !s.ours(t) {
					os.Remove(filepath.Join(s.Root, "run", t.Name+".pid"))
					return nil
				}
			}
		}
		s.stopPIDs(t.Name)
	case "caddy":
		s.stopPIDs("caddy")
		s.stopPIDs("apache")
		s.stopPIDs(phpProgram)
	default:
		s.stopPIDs(t.Name)
	}
	for i := 0; i < 40 && s.ours(t); i++ {
		time.Sleep(250 * time.Millisecond)
	}
	if s.ours(t) {
		return errors.New(t.Title + " didn't stop")
	}
	return nil
}

// StopAll stops every running service.
func (s *Stack) StopAll(ctx context.Context) {
	for _, t := range catalog.All().Tools {
		if t.Service != nil && s.State(t).Running {
			s.Stop(ctx, t)
		}
	}
}
