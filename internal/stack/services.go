package stack

// Services: databases, the mail catcher and the web server, run in the
// background with no window, listening only on 127.0.0.1, so they're
// never reachable from the network and Windows Firewall never asks. They
// keep running when the app closes; Stop or Stop all ends them.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
)

// phpWorkers is how many PHP processes serve web pages for Caddy: PHP's
// FastCGI server answers one request at a time on Windows.
const phpWorkers = 4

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

// portHolder says, in general terms, what usually holds a service's port. It
// names no other product: a database server often comes inside another program.
func portHolder(t catalog.Tool) string {
	switch t.Name {
	case "mariadb", "mysql":
		return "another MySQL or MariaDB server, perhaps one that came with another program"
	}
	return "another " + t.Title + ", perhaps one that came with another program"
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
	b, err := os.ReadFile(pidFile)
	if err != nil {
		return false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(strings.SplitN(string(b), "\n", 2)[0]))
	return err == nil && pid > 0 && alive(pid)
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
	return s.Update(func(st *Settings) {
		if t.Name == "caddy" {
			st.WebPort = port
			return
		}
		st.Ports[t.Name] = port
	})
}

func listening(port int) bool {
	c, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(port), 300*time.Millisecond)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

func waitPort(ctx context.Context, port int, d time.Duration) bool {
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if listening(port) {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(250 * time.Millisecond):
		}
	}
	return false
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
	pid := cmd.Process.Pid
	cmd.Process.Release()
	return os.WriteFile(filepath.Join(s.Root, "run", name+".pid"), []byte(strconv.Itoa(pid)), 0o644)
}

// run runs a program to completion (setting a database up), hidden.
func (s *Stack) run(ctx context.Context, name, prog string, args ...string) error {
	cmd := exec.CommandContext(ctx, prog, args...)
	cmd.Dir = filepath.Dir(prog)
	hide(cmd)
	out, err := cmd.CombinedOutput()
	log, _ := os.OpenFile(s.logFile(name), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if log != nil {
		log.Write(out)
		log.Close()
	}
	if err != nil {
		return fmt.Errorf("%s: %v: %s", filepath.Base(prog), err, lastLines(string(out), 3))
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
		b, _ := os.ReadFile(s.logFile(name))
		return fmt.Errorf("%s: %v: %s", filepath.Base(prog), err, lastLines(string(b[min(int(from), len(b)):]), 3))
	}
	return nil
}

func (s *Stack) stopPIDs(prefix string) {
	files, _ := filepath.Glob(filepath.Join(s.Root, "run", prefix+"*.pid"))
	for _, f := range files {
		if b, err := os.ReadFile(f); err == nil {
			if pid, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && alive(pid) {
				kill(pid)
			}
		}
		os.Remove(f)
	}
}

func (s *Stack) lineOf(t catalog.Tool, version string) string {
	for _, b := range t.Versions {
		if b.Version == version {
			return b.Line
		}
	}
	return strings.Join(strings.SplitN(version, ".", 3)[:2], ".")
}

// Start starts a service with the version in use.
func (s *Stack) Start(ctx context.Context, t catalog.Tool) error {
	s.svcMu.Lock()
	defer s.svcMu.Unlock()
	return s.start(ctx, t)
}

// EnsureStarted starts a service unless the kit's own copy runs already
// (a project's run, while another project's run may be starting it).
func (s *Stack) EnsureStarted(ctx context.Context, t catalog.Tool) error {
	s.svcMu.Lock()
	defer s.svcMu.Unlock()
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
	if p := s.takenPort(t, port); p != 0 {
		if p != port && t.Name == "caddy" {
			return fmt.Errorf("something else on this PC already uses port %d, where projects would answer over HTTPS (another web server, such as IIS): stop it, or give HTTPS another port in Settings (8443, say)", p)
		}
		if p != port { // Mailpit's inbox
			return fmt.Errorf("something else on this PC already uses port %d, where %s's inbox would be (another %s, say): stop it, or give %s another port (the inbox moves with it)", p, t.Title, t.Title, t.Title)
		}
		return fmt.Errorf("something else on this PC already uses port %d (%s): stop it, or give %s another port", port, portHolder(t), t.Title)
	}
	dir := s.ToolDir(t.Name, v)
	switch t.Name {
	case "mariadb":
		data := filepath.Join(s.DataDir("mariadb"), s.lineOf(t, v))
		if !fileExists(filepath.Join(data, "mysql")) {
			os.MkdirAll(filepath.Dir(data), 0o755)
			if err := s.run(ctx, "mariadb", filepath.Join(dir, "bin", "mariadb-install-db"+exeSuffix), "--datadir="+data, "--port="+strconv.Itoa(port)); err != nil {
				return fmt.Errorf("couldn't set MariaDB's data folder up: %w", err)
			}
		}
		server := filepath.Join(dir, "bin", "mariadbd"+exeSuffix)
		if !fileExists(server) {
			server = filepath.Join(dir, "bin", "mysqld"+exeSuffix)
		}
		if err := s.spawn("mariadb", nil, server, "--no-defaults", "--datadir="+data, "--port="+strconv.Itoa(port),
			"--bind-address=127.0.0.1", "--character-set-server=utf8mb4", "--collation-server=utf8mb4_unicode_ci"); err != nil {
			return err
		}
	case "mysql":
		data := filepath.Join(s.DataDir("mysql"), s.lineOf(t, v))
		server := filepath.Join(dir, "bin", "mysqld"+exeSuffix)
		if !fileExists(filepath.Join(data, "mysql.ibd")) {
			os.MkdirAll(filepath.Dir(data), 0o755)
			// root with no password, as the kit's other databases
			if err := s.run(ctx, "mysql", server, "--no-defaults", "--initialize-insecure", "--basedir="+dir, "--datadir="+data); err != nil {
				return fmt.Errorf("couldn't set MySQL's data folder up: %w", err)
			}
		}
		if err := s.spawn("mysql", nil, server, "--no-defaults", "--basedir="+dir, "--datadir="+data, "--port="+strconv.Itoa(port),
			"--bind-address=127.0.0.1", "--mysqlx=OFF", "--log-error="+s.logFile("mysql-server"),
			"--character-set-server=utf8mb4", "--collation-server=utf8mb4_unicode_ci"); err != nil {
			return err
		}
	case "postgresql":
		data := filepath.Join(s.DataDir("postgresql"), s.lineOf(t, v))
		if !fileExists(filepath.Join(data, "PG_VERSION")) {
			os.MkdirAll(filepath.Dir(data), 0o755)
			if err := s.run(ctx, "postgresql", filepath.Join(dir, "bin", "initdb"+exeSuffix), "-D", data, "-U", "postgres", "-A", "trust", "-E", "UTF8", "--no-locale"); err != nil {
				return fmt.Errorf("couldn't set PostgreSQL's data folder up: %w", err)
			}
		}
		if err := s.runLeaving(ctx, "postgresql", filepath.Join(dir, "bin", "pg_ctl"+exeSuffix), "-D", data, "-l", s.logFile("postgresql-server"),
			"-o", fmt.Sprintf("-p %d -h 127.0.0.1", port), "start"); err != nil {
			return err
		}
	case "mailpit":
		os.MkdirAll(s.DataDir("mailpit"), 0o755)
		// Every PHP sends mail() here, on whatever port Mailpit has.
		for _, v := range s.Installed("php") {
			SetPHPIni(s.ToolDir("php", v), map[string]string{"SMTP": "127.0.0.1", "smtp_port": strconv.Itoa(port), "sendmail_from": "devkit@localhost"})
		}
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
		if err := s.spawn("garnet", []string{"DOTNET_ROOT=" + root, "DOTNET_ROOT_X64=" + root, "DOTNET_MULTILEVEL_LOOKUP=0"}, filepath.Join(dir, "GarnetServer"+exeSuffix), "--bind", "127.0.0.1", "--port", strconv.Itoa(port),
			"--lua", "--index", "16m", "--memory", "512m", "--logger-level", "Warning"); err != nil {
			return err
		}
	default:
		return fmt.Errorf("%s can't be started yet", t.Title)
	}
	if !waitPort(ctx, port, 30*time.Second) {
		return fmt.Errorf("%s started but isn't answering on port %d: see its log in %s", t.Title, port, s.logFile(t.Name))
	}
	return nil
}

// Stop stops a service.
func (s *Stack) Stop(ctx context.Context, t catalog.Tool) error {
	s.svcMu.Lock()
	defer s.svcMu.Unlock()
	return s.stop(ctx, t)
}

func (s *Stack) stop(ctx context.Context, t catalog.Tool) error {
	if t.Service == nil {
		return fmt.Errorf("%s isn't a service", t.Title)
	}
	if !s.ours(t) {
		// Never anything else's: another program may hold the same port.
		if t.Name == "caddy" {
			s.stopPIDs("apache")
			s.stopPIDs("php-cgi")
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
		s.stopPIDs("php-cgi")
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
