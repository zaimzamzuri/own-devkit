package stack

// Projects that run. OWN DevKit gets a project going from what it is
// (package project says): the tool versions it asks for, installed if
// missing; its database server started and its database made; its setup
// steps (composer install, npm install, a .env pointing at OWN DevKit's
// database and mail catcher, migrations); then its dev servers, in the
// background, each on a port of its own, with its .localhost address
// forwarding to them.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
	"github.com/zaimzamzuri/own-devkit/internal/project"
)

// firstProjectPort is where projects' dev server ports start; each project
// has two (its server, and a second for a front-end build such as Vite).
const firstProjectPort = 3100

// ProjectPort is a project's own port, the same every time.
func (s *Stack) ProjectPort(name string) int {
	if p := s.Settings().ProjectPorts[name]; p > 0 {
		return p
	}
	taken := map[int]bool{}
	for _, p := range s.Settings().ProjectPorts {
		taken[p] = true
	}
	p := firstProjectPort
	for taken[p] || !freeNow(p) || !freeNow(p+1) {
		p += 2
	}
	s.Update(func(st *Settings) {
		if st.ProjectPorts == nil {
			st.ProjectPorts = map[string]int{}
		}
		st.ProjectPorts[name] = p
	})
	return p
}

// ProjectDir is a project's folder.
func (s *Stack) ProjectDir(name string) string { return filepath.Join(s.Settings().Projects, name) }

// versionFor is the version of a tool a project uses: what its own.toml
// asks for, else what OWN DevKit picked for it, else the one in use.
func (s *Stack) versionFor(tool, dir string) string {
	if want, _ := ProjectVersions(dir); want[tool] != "" {
		if v := s.Match(tool, want[tool]); v != "" {
			return v
		}
	}
	if p := s.Settings().Pins[filepath.Base(dir)][tool]; p != "" {
		if v := s.Match(tool, p); v != "" {
			return v
		}
	}
	return s.Active(tool)
}

// atLeast says whether version v is on line min or newer (8.4.28 ≥ 8.2).
func atLeast(v, min string) bool {
	if min == "" {
		return true
	}
	parts := strings.Split(v, ".")
	n := len(strings.Split(min, "."))
	if len(parts) > n {
		parts = parts[:n]
	}
	return !catalog.Less(strings.Join(parts, "."), min)
}

// ensureTool finds a version of a tool that's new enough, installing the
// newest that is when none is.
func (s *Stack) ensureTool(ctx context.Context, t catalog.Tool, min string, progress Progress) (string, error) {
	if v := s.Active(t.Name); v != "" && atLeast(v, min) {
		return v, nil
	}
	for _, v := range s.Installed(t.Name) {
		if atLeast(v, min) {
			return v, nil
		}
	}
	var pick *catalog.Build
	for i := range t.Versions {
		b := t.Versions[i]
		if atLeast(b.Version, min) && (pick == nil || catalog.Less(pick.Version, b.Version)) {
			pick = &b
		}
	}
	if pick == nil {
		return "", fmt.Errorf("it needs %s %s or newer, and OWN DevKit's newest is older", t.Title, min)
	}
	b, err := s.Install(ctx, t, *pick, progress)
	return b.Version, err
}

// pin keeps the version a project uses when it isn't the one in use.
func (s *Stack) pin(project, tool, version string) {
	s.Update(func(st *Settings) {
		if st.Pins == nil {
			st.Pins = map[string]map[string]string{}
		}
		if st.Pins[project] == nil {
			st.Pins[project] = map[string]string{}
		}
		if version == "" || version == st.Active[tool] {
			delete(st.Pins[project], tool)
			return
		}
		st.Pins[project][tool] = version
	})
}

// Prepare readies a project: its tools, its services and database, then
// the setup steps it hasn't had yet.
func (s *Stack) Prepare(ctx context.Context, in project.Info, step func(string), progress Progress) error {
	for _, n := range in.Needs {
		t, err := catalog.Get(n.Tool)
		if err != nil { // not in this system's kit: the person's own will do
			if _, err := lookPath(n.Tool); err != nil {
				return errNotHere(n.Tool)
			}
			continue
		}
		if v := s.versionFor(t.Name, in.Dir); v != "" && atLeast(v, n.Min) {
			continue
		}
		step("Getting " + t.Title + map[bool]string{true: "", false: " " + n.Min + " or newer"}[n.Min == ""])
		v, err := s.ensureTool(ctx, t, n.Min, progress)
		if err != nil {
			return err
		}
		if t.Service == nil {
			s.pin(in.Name, t.Name, v)
		}
	}
	for _, n := range in.Needs {
		if t, err := catalog.Get(n.Tool); err == nil && t.Service != nil && !s.State(t).Running {
			step("Starting " + t.Title)
			if err := s.EnsureStarted(ctx, t); err != nil {
				return err
			}
		}
	}
	// Mail goes to Mailpit when it's here.
	if t, err := catalog.Get("mailpit"); err == nil && s.Active("mailpit") != "" && !s.State(t).Running {
		s.EnsureStarted(ctx, t)
	}
	if in.DBTool != "" && in.Database != "" {
		step("Making its database, " + in.Database)
		if err := s.createDatabase(ctx, in.DBTool, in.Database); err != nil {
			return err
		}
	}
	for _, c := range in.Setup {
		if s.stepDone(in, c) {
			continue
		}
		step(c.Show)
		if err := s.runStep(ctx, in, c); err != nil {
			return fmt.Errorf("%s didn't work: %w", c.Show, err)
		}
	}
	return nil
}

// errNotHere is for a project that needs a tool the kit doesn't have on
// this system.
func errNotHere(tool string) error {
	name := map[string]string{"ruby": "Ruby", "msys2": "MSYS2"}[tool]
	if name == "" {
		name = tool
	}
	return fmt.Errorf("it needs %[1]s, which OWN DevKit doesn't bring to %[2]s yet. Install %[1]s yourself, and OWN DevKit uses yours", name, systemName)
}

func (s *Stack) markerDir(name string) string {
	return filepath.Join(s.DataDir("projects"), siteName(name))
}

// begun is there from when a setup step's command begins until it has done
// its work. One that was cut short (OWN DevKit quit, the connection broke) is
// done again, though the folder that tells it's done is there.
func (s *Stack) begun(name, unless string) string {
	return filepath.Join(s.markerDir(name), "begun-"+strings.ReplaceAll(unless, "/", "-"))
}

func (s *Stack) stepDone(in project.Info, c project.Command) bool {
	if c.Unless != "" && fileExists(s.begun(in.Name, c.Unless)) {
		return false
	}
	switch c.Unless {
	case "":
		return false
	case "app-key":
		return regexp.MustCompile(`(?m)^APP_KEY=\S+`).MatchString(readFile(filepath.Join(in.Dir, ".env")))
	case "migrated", "bundled":
		return fileExists(filepath.Join(s.markerDir(in.Name), c.Unless))
	}
	return fileExists(filepath.Join(in.Dir, filepath.FromSlash(c.Unless)))
}

// writeIfNew writes a text file, unless it says that already.
func writeIfNew(path, text string) {
	if readFile(path) != text {
		os.WriteFile(path, []byte(text), 0o644)
	}
}

func readFile(p string) string {
	b, _ := os.ReadFile(p)
	return string(b)
}

// ProjectEnv is the environment a project's commands run with: the
// versions it uses on PATH, the kit's settings, and its port.
func (s *Stack) ProjectEnv(in project.Info) ([]string, error) {
	env, _, err := s.Env(in.Dir)
	if err != nil {
		return nil, err
	}
	port := s.ProjectPort(in.Name)
	extra := []string{"PORT=" + strconv.Itoa(port), "BROWSER=none",
		"COREPACK_ENABLE_AUTO_PIN=0", "COREPACK_ENABLE_DOWNLOAD_PROMPT=0"} // package.json stays as it is, and nothing asks
	dbhost := ""
	if t, err := catalog.Get(in.DBTool); err == nil && t.Service != nil {
		dbhost = "127.0.0.1:" + strconv.Itoa(s.portOf(t))
	}
	for k, v := range in.Env {
		if strings.Contains(v, "{dbhost}") && dbhost == "" {
			continue
		}
		extra = append(extra, k+"="+strings.ReplaceAll(v, "{dbhost}", dbhost))
	}
	return withEnv(env, extra), nil
}

// expand fills a command's {port}, {port2} and {python}.
func (s *Stack) expand(in project.Info, args []string) []string {
	port := s.ProjectPort(in.Name)
	python := "python"
	for _, p := range []string{filepath.Join(in.Dir, ".venv", "Scripts", "python.exe"), filepath.Join(in.Dir, ".venv", "bin", "python")} {
		if fileExists(p) {
			python = p
		}
	}
	r := strings.NewReplacer("{port}", strconv.Itoa(port), "{port2}", strconv.Itoa(port+1), "{python}", python)
	out := make([]string, len(args))
	for i, a := range args {
		out[i] = r.Replace(a)
	}
	return out
}

// lookPathIn finds a program on an environment's PATH (npm is npm.cmd).
func lookPathIn(env []string, name string) (string, error) {
	if filepath.IsAbs(name) {
		return name, nil
	}
	var path string
	for _, e := range env {
		if k, v, ok := strings.Cut(e, "="); ok && strings.EqualFold(k, "PATH") {
			path = v
		}
	}
	exts := []string{""}
	if exeSuffix != "" && filepath.Ext(name) == "" {
		exts = []string{".exe", ".cmd", ".bat", ".com"}
	}
	for _, dir := range filepath.SplitList(path) {
		for _, x := range exts {
			p := filepath.Join(dir, name+x)
			if st, err := os.Stat(p); err == nil && !st.IsDir() && usable(p) {
				return p, nil
			}
		}
	}
	return "", fmt.Errorf("%s isn't installed (or isn't on the project's PATH)", name)
}

// command makes a project command ready to run.
func (s *Stack) command(ctx context.Context, in project.Info, args []string) (*exec.Cmd, error) {
	env, err := s.ProjectEnv(in)
	if err != nil {
		return nil, err
	}
	args = s.expand(in, args)
	prog, err := lookPathIn(env, args[0])
	if err != nil && (args[0] == "pnpm" || args[0] == "yarn") {
		if cerr := s.enableCorepack(ctx, in, env); cerr != nil {
			return nil, fmt.Errorf("%s couldn't be added: %w", args[0], cerr)
		}
		prog, err = lookPathIn(env, args[0])
	}
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, prog, args[1:]...)
	cmd.Dir, cmd.Env = in.Dir, s.rubyEnv(prog, env)
	hide(cmd)
	return cmd, nil
}

// enableCorepack puts pnpm and yarn beside the kit's Node.js that a project
// uses. They're Corepack's, which gets the version the project's
// package.json asks for, or else the newest. Node.js itself brought Corepack
// up to version 24; a newer one gets it with npm, the first time.
func (s *Stack) enableCorepack(ctx context.Context, in project.Info, env []string) error {
	node, err := lookPathIn(env, "node")
	if err != nil {
		return err
	}
	dir := filepath.Dir(node)
	if exeSuffix == "" {
		dir = filepath.Dir(dir) // it's in bin there
	}
	if !strings.HasPrefix(dir, filepath.Join(s.Root, "tools")) {
		return errors.New("add Node.js to your kit first") // not into someone's own
	}
	done, err := s.alone(ctx, "corepack", nil)
	if err != nil {
		return err
	}
	defer done()
	run := func(name string, args ...string) error {
		prog, err := lookPathIn(env, name)
		if err != nil {
			return err
		}
		cmd := exec.CommandContext(ctx, prog, args...)
		cmd.Dir, cmd.Env = in.Dir, env
		hide(cmd)
		out, err := cmd.CombinedOutput()
		if log, e := os.OpenFile(s.projectLog(in.Name, ""), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); e == nil {
			fmt.Fprintf(log, "\n$ %s %s\n%s", name, strings.Join(args, " "), out)
			log.Close()
		}
		if err != nil {
			return fmt.Errorf("%v: %s", err, lastLines(string(out), 3))
		}
		return nil
	}
	if _, err := lookPathIn(env, "corepack"); err != nil {
		if err := run("npm", "install", "--global", "--prefix", dir, "corepack"); err != nil {
			return err
		}
	}
	return run("corepack", "enable")
}

// projectLog is the log of a project's setup, or of one of its commands.
func (s *Stack) projectLog(name, cmd string) string {
	if cmd == "" {
		return s.logFile("proj-" + siteName(name))
	}
	return s.logFile("proj-" + siteName(name) + "--" + cmd)
}

// RunIn runs one command in a project's folder, to its end, logged.
func (s *Stack) RunIn(ctx context.Context, in project.Info, c project.Command) error {
	return s.runStep(ctx, in, c)
}

func (s *Stack) runStep(ctx context.Context, in project.Info, c project.Command) error {
	switch c.Args[0] {
	case "copy-env":
		return s.copyEnv(in)
	case "venturi-install":
		return s.venturiInstall(ctx, in)
	}
	cmd, err := s.command(ctx, in, c.Args)
	if err != nil {
		return err
	}
	log, err := os.OpenFile(s.projectLog(in.Name, ""), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	fmt.Fprintf(log, "\n$ %s\n", c.Show)
	cmd.Stdout, cmd.Stderr = log, log
	begun := s.begun(in.Name, c.Unless)
	if c.Unless != "" {
		os.MkdirAll(filepath.Dir(begun), 0o755)
		os.WriteFile(begun, nil, 0o644)
	}
	err = cmd.Run()
	log.Close()
	if err != nil {
		return fmt.Errorf("%v: %s", err, lastLines(tail(s.projectLog(in.Name, ""), 4096), 3))
	}
	os.Remove(begun)
	switch c.Unless {
	case "migrated", "bundled":
		os.WriteFile(filepath.Join(s.markerDir(in.Name), c.Unless), nil, 0o644)
	case ".venv/.own-installed":
		os.WriteFile(filepath.Join(in.Dir, ".venv", ".own-installed"), nil, 0o644)
	}
	return nil
}

// tail is the end of a file.
func tail(path string, n int64) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	st, _ := f.Stat()
	off := st.Size() - n
	if off < 0 {
		off = 0
	}
	b := make([]byte, st.Size()-off)
	f.ReadAt(b, off)
	return string(b)
}

// copyEnv makes .env from .env.example, pointed at OWN DevKit's database,
// mail catcher and the project's own address.
func (s *Stack) copyEnv(in project.Info) error {
	return s.kitsEnv(in, readFile(filepath.Join(in.Dir, ".env.example")))
}

// NewLaravel does the same for a Laravel project just made, whose .env is
// Laravel's own: its address would be http://localhost:8000, and uploads and
// links in emails are named after that.
func (s *Stack) NewLaravel(dir string) error {
	text := readFile(filepath.Join(dir, ".env"))
	if text == "" {
		return nil
	}
	return s.kitsEnv(s.DetectProject(dir), text)
}

func (s *Stack) kitsEnv(in project.Info, text string) error {
	set := map[string]string{"APP_URL": s.SiteURL(in.Name)}
	if t, err := catalog.Get(in.DBTool); err == nil && t.Service != nil {
		user := "root"
		if in.DBTool == "postgresql" {
			user = "postgres"
		}
		set["DB_HOST"], set["DB_PORT"], set["DB_USERNAME"], set["DB_PASSWORD"], set["DB_DATABASE"] = "127.0.0.1", strconv.Itoa(s.portOf(t)), user, "", in.Database
	}
	if t, err := catalog.Get("mailpit"); err == nil && s.Active("mailpit") != "" {
		set["MAIL_MAILER"], set["MAIL_HOST"], set["MAIL_PORT"] = "smtp", "127.0.0.1", strconv.Itoa(s.portOf(t))
	}
	if t, err := catalog.Get("garnet"); err == nil && s.Active("garnet") != "" {
		set["REDIS_HOST"], set["REDIS_PORT"] = "127.0.0.1", strconv.Itoa(s.portOf(t)) // Garnet speaks Redis
	}
	return os.WriteFile(filepath.Join(in.Dir, ".env"), []byte(setEnvKeys(text, set)), 0o644)
}

// setEnvKeys sets KEY=value lines in a .env, uncommenting "# KEY=" ones.
func setEnvKeys(text string, set map[string]string) string {
	for k, v := range set {
		re := regexp.MustCompile(`(?m)^#?\s*` + regexp.QuoteMeta(k) + `=.*$`)
		line := k + "=" + v
		if re.MatchString(text) {
			done := false
			text = re.ReplaceAllStringFunc(text, func(string) string {
				if done {
					return ""
				}
				done = true
				return line
			})
		} else {
			text = strings.TrimRight(text, "\r\n") + "\n" + line + "\n"
		}
	}
	return text
}

var dbNameRe = regexp.MustCompile(`^[A-Za-z0-9_]{1,64}$`)

// createDatabase makes a database if it isn't there.
func (s *Stack) createDatabase(ctx context.Context, tool, name string) error {
	if !dbNameRe.MatchString(name) {
		return fmt.Errorf("the database name %q has characters OWN DevKit won't use; rename it in .env", name)
	}
	t, err := catalog.Get(tool)
	if err != nil {
		return err
	}
	v := s.Active(tool)
	if v == "" {
		return errors.New(t.Title + " isn't installed")
	}
	bin := filepath.Join(s.ToolDir(tool, v), "bin")
	port := strconv.Itoa(s.portOf(t))
	switch tool {
	case "mariadb", "mysql":
		return s.run(ctx, tool, s.sqlClient(tool), "-u", "root", "-h", "127.0.0.1", "-P", port, "-e",
			"CREATE DATABASE IF NOT EXISTS `"+name+"` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci")
	case "postgresql":
		out, _ := exec.CommandContext(ctx, filepath.Join(bin, "psql"+exeSuffix), "-U", "postgres", "-h", "127.0.0.1", "-p", port, "-d", "postgres", "-tAc",
			"SELECT 1 FROM pg_database WHERE datname='"+name+"'").Output()
		if strings.TrimSpace(string(out)) == "1" {
			return nil
		}
		return s.run(ctx, "postgresql", filepath.Join(bin, "createdb"+exeSuffix), "-U", "postgres", "-h", "127.0.0.1", "-p", port, name)
	}
	return nil
}

// procPrefix is how a project's processes are named in run\ and logs\.
func procPrefix(name string) string { return "proj-" + siteName(name) + "--" }

// RunProject starts a project's dev servers (after Prepare), then has the
// web server pick up its address.
func (s *Stack) RunProject(ctx context.Context, in project.Info) error {
	if in.Twin != "" {
		return SameAddress(in.Name, in.Twin)
	}
	s.StopProject(in.Name)
	if p := s.Settings().ProjectPorts[in.Name]; p > 0 && len(in.Dev) > 0 && !(freeNow(p) && freeNow(p+1)) {
		s.Update(func(st *Settings) { delete(st.ProjectPorts, in.Name) }) // another program has it by now: the next one, then
	}
	for _, c := range in.Dev {
		cmd, err := s.command(context.Background(), in, c.Args) // (it goes on when ctx ends)
		if err != nil {
			return err
		}
		if err := s.spawnCmd(procPrefix(in.Name)+c.Name, s.projectLog(in.Name, c.Name), cmd, c.Show); err != nil {
			return fmt.Errorf("%s didn't start: %w", c.Show, err)
		}
	}
	if in.Serve != "" {
		if err := s.RefreshWeb(ctx); err != nil {
			return err
		}
	}
	return s.answers(ctx, in, 30*time.Second)
}

// answers waits until a project's own server does, for wait at most, so that
// it's only said to run when it does. One that ended instead is an error.
func (s *Stack) answers(ctx context.Context, in project.Info, wait time.Duration) error {
	i := slices.IndexFunc(in.Dev, func(c project.Command) bool { return c.Serves })
	if i < 0 {
		return nil
	}
	c, port := in.Dev[i], s.ProjectPort(in.Name)
	seen := time.Now() // when it was last there
	for end := seen.Add(wait); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if ctx.Err() != nil || listening(port) {
			return nil
		}
		if s.pidAlive(procPrefix(in.Name) + c.Name) {
			seen = time.Now()
		} else if time.Since(seen) > time.Second { // (one that only starts a server ends just before that answers)
			return fmt.Errorf("%s started, but ended again: its log says why", c.Show)
		}
	}
	say := fmt.Sprintf("%s runs, but nothing answers on port %d yet.", c.Show, port)
	if !strings.Contains(strings.Join(c.Args, " "), "{port}") {
		say += " It's given that port in PORT: a server that uses another one can't open at its .localhost address."
	}
	s.note(say)
	return nil
}

// StopProject stops a project's dev servers.
func (s *Stack) StopProject(name string) { s.stopPIDs(procPrefix(name)) }

// ProcState is one of a project's running commands.
type ProcState struct {
	Name    string `json:"name"`
	Show    string `json:"show"`
	Running bool   `json:"running"`
	Serves  bool   `json:"serves,omitempty"`
}

// ProjectState is how a project is.
type ProjectState struct {
	Running bool        `json:"running"`
	Procs   []ProcState `json:"procs"`
	Port    int         `json:"port,omitempty"`
	// Pending are its setup steps still to do.
	Pending []string `json:"pending,omitempty"`
	// Cut: its database's last pull was cut short; saved here is how it was.
	Cut string `json:"cut,omitempty"`
}

// ProjectStatus says what of a project runs.
func (s *Stack) ProjectStatus(in project.Info) ProjectState {
	st := ProjectState{Procs: []ProcState{}, Cut: s.cutShort(in.DBTool, in.Database)}
	for _, c := range in.Dev {
		p := ProcState{Name: c.Name, Show: c.Show, Serves: c.Serves, Running: s.pidAlive(procPrefix(in.Name) + c.Name)}
		st.Running = st.Running || p.Running
		st.Procs = append(st.Procs, p)
	}
	if len(in.Dev) > 0 {
		st.Port = s.ProjectPort(in.Name)
	} else if in.Serve != "" || in.Kind == "folder" {
		// PHP and static projects (and plain folders) run whenever the web server does.
		if t, err := catalog.Get("caddy"); err == nil {
			st.Running = s.ours(t)
		}
	}
	for _, c := range in.Setup {
		if !s.stepDone(in, c) {
			st.Pending = append(st.Pending, c.Show)
		}
	}
	return st
}

func (s *Stack) pidAlive(name string) bool {
	return livePID(filepath.Join(s.Root, "run", name+".pid")) != 0
}

// spawnCmd starts a prepared command in the background, its output in a
// log, and keeps its process ID.
func (s *Stack) spawnCmd(name, logPath string, cmd *exec.Cmd, show string) error {
	log, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer log.Close()
	fmt.Fprintf(log, "\n$ %s\n", show)
	cmd.Stdout, cmd.Stderr = log, log
	if err := cmd.Start(); err != nil {
		return err
	}
	defer detach(cmd)
	return s.keepPID(name, cmd.Process.Pid)
}

// ProjectLog is the end of a project's logs: its setup, then each command.
func (s *Stack) ProjectLog(in project.Info) map[string]string {
	out := map[string]string{"setup": stripANSI(tail(s.projectLog(in.Name, ""), 6000))}
	for _, c := range in.Dev {
		out[c.Name] = stripANSI(tail(s.projectLog(in.Name, c.Name), 6000))
	}
	return out
}

var ansiRe = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]|\x1b\][^\x07]*\x07`)

func stripANSI(s string) string { return ansiRe.ReplaceAllString(s, "") }
