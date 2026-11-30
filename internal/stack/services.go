package stack

// Services: databases, the mail catcher and the web server, run in the
// background with no window, listening only on 127.0.0.1, so they're
// never reachable from the network and Windows Firewall never asks. They
// keep running when the app closes; Stop or Stop all ends them.

import (
	"context"
	"errors"
	"fmt"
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
	// Taken: another program on this PC (MySQL, Herd, XAMPP...) has its port.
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
func ports(t catalog.Tool, port int) []int {
	if t.Name == "mailpit" {
		return []int{port, inboxPort(port)}
	}
	return []int{port}
}

// takenPort is the first of a service's ports that something else has.
func takenPort(t catalog.Tool, port int) int {
	for _, p := range ports(t, port) {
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
	st.Taken = !st.Running && takenPort(t, port) != 0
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
	if p := takenPort(t, port); p != 0 {
		if p != port { // Mailpit's inbox
			return fmt.Errorf("something else on this PC already uses port %d, where %s's inbox would be (another %s, say): stop it, or give %s another port (the inbox moves with it)", p, t.Title, t.Title, t.Title)
		}
		return fmt.Errorf("something else on this PC already uses port %d (another %s, or a program such as MySQL, XAMPP or Herd): stop it, or give %s another port", port, t.Title, t.Title)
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
	case "postgresql":
		data := filepath.Join(s.DataDir("postgresql"), s.lineOf(t, v))
		if !fileExists(filepath.Join(data, "PG_VERSION")) {
			os.MkdirAll(filepath.Dir(data), 0o755)
			if err := s.run(ctx, "postgresql", filepath.Join(dir, "bin", "initdb"+exeSuffix), "-D", data, "-U", "postgres", "-A", "trust", "-E", "UTF8", "--no-locale"); err != nil {
				return fmt.Errorf("couldn't set PostgreSQL's data folder up: %w", err)
			}
		}
		// pg_ctl starts the server in the background and returns.
		if err := s.run(ctx, "postgresql", filepath.Join(dir, "bin", "pg_ctl"+exeSuffix), "-D", data, "-l", s.logFile("postgresql-server"),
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
	if t.Service == nil {
		return fmt.Errorf("%s isn't a service", t.Title)
	}
	if !s.ours(t) {
		// Never anything else's: another program may hold the same port.
		if t.Name == "caddy" {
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
	case "mariadb":
		if v := s.Active(t.Name); v != "" {
			admin := filepath.Join(s.ToolDir(t.Name, v), "bin", "mariadb-admin"+exeSuffix)
			if fileExists(admin) && s.run(ctx, "mariadb", admin, "-u", "root", "-h", "127.0.0.1", "-P", strconv.Itoa(s.portOf(t)), "shutdown") == nil {
				os.Remove(filepath.Join(s.Root, "run", "mariadb.pid"))
				return nil
			}
		}
		s.stopPIDs("mariadb")
	case "caddy":
		s.stopPIDs("caddy")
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

// startWeb writes Caddy's settings for the projects folder, starts PHP's
// workers if PHP is installed, then Caddy.
func (s *Stack) startWeb(dir string, port int) error {
	data := s.DataDir("caddy")
	os.MkdirAll(filepath.Join(data, "index"), 0o755)
	projects := s.Settings().Projects
	os.MkdirAll(projects, 0o755)
	php := s.Active("php")
	var upstreams []string
	if php != "" {
		cgi := filepath.Join(s.ToolDir("php", php), "php-cgi"+exeSuffix)
		for i := 0; i < phpWorkers; i++ {
			addr := fmt.Sprintf("127.0.0.1:%d", 9100+i)
			// PHP_FCGI_MAX_REQUESTS=0: on Windows a worker would otherwise
			// quit after 500 requests, with nothing to start it again.
			if err := s.spawn(fmt.Sprintf("php-cgi-%d", i), []string{"PHP_FCGI_MAX_REQUESTS=0", "PHPRC=" + s.ToolDir("php", php)}, cgi, "-b", addr); err != nil {
				return fmt.Errorf("PHP's workers didn't start: %w", err)
			}
			upstreams = append(upstreams, addr)
		}
	}
	if err := os.WriteFile(filepath.Join(data, "index", "index.html"), []byte(indexPage(s.Projects(), port)), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(data, "Caddyfile"), []byte(caddyfile(data, projects, s.Projects(), port, upstreams)), 0o644); err != nil {
		return err
	}
	return s.spawn("caddy", []string{"XDG_DATA_HOME=" + data, "XDG_CONFIG_HOME=" + data}, filepath.Join(dir, "caddy"+exeSuffix),
		"run", "--config", filepath.Join(data, "Caddyfile"), "--adapter", "caddyfile")
}

func hostPort(name string, port int) string {
	if port == 80 {
		return "http://" + name
	}
	return fmt.Sprintf("http://%s:%d", name, port)
}

// caddyfile serves each project at NAME.localhost (from its public folder
// if it has one, as Laravel and Symfony do), with PHP when it's installed.
func caddyfile(data, root string, projects []string, port int, php []string) string {
	q := func(p string) string { return `"` + filepath.ToSlash(p) + `"` }
	var b strings.Builder
	fmt.Fprintf(&b, "# Written by OWN DevKit each time the web server starts.\n{\n\tadmin off\n\tauto_https off\n\tpersist_config off\n\tdefault_bind 127.0.0.1\n\tstorage file_system %s\n}\n\n", q(filepath.Join(data, "storage")))
	fmt.Fprintf(&b, "%s {\n\troot * %s\n\tfile_server\n}\n", hostPort("localhost", port), q(filepath.Join(data, "index")))
	for _, p := range projects {
		dir := filepath.Join(root, p)
		if fileExists(filepath.Join(dir, "public")) {
			dir = filepath.Join(dir, "public")
		}
		fmt.Fprintf(&b, "\n%s {\n\troot * %s\n\tencode gzip\n", hostPort(siteName(p)+".localhost", port), q(dir))
		if len(php) > 0 {
			fmt.Fprintf(&b, "\tphp_fastcgi %s\n", strings.Join(php, " "))
		}
		b.WriteString("\tfile_server\n}\n")
	}
	return b.String()
}

// siteName is a project folder's name as a host name: my_App 2 → my-app-2.
func siteName(folder string) string {
	var out []rune
	for _, r := range strings.ToLower(folder) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			out = append(out, r)
		default:
			if len(out) > 0 && out[len(out)-1] != '-' {
				out = append(out, '-')
			}
		}
	}
	return strings.Trim(string(out), "-")
}

// SiteURL is where a project is served.
func (s *Stack) SiteURL(project string) string {
	return hostPort(siteName(project)+".localhost", s.Settings().WebPort)
}

func indexPage(projects []string, port int) string {
	var b strings.Builder
	b.WriteString(`<!doctype html><meta charset="utf-8"><title>OWN DevKit</title><meta name="viewport" content="width=device-width,initial-scale=1">
<style>body{font:16px/1.5 system-ui,sans-serif;max-width:40rem;margin:3rem auto;padding:0 1rem;background:#f2efe7;color:#16150f}a{color:#b5341c}li{margin:.3rem 0}</style>
<h1>OWN DevKit</h1><p>Your projects:</p><ul>`)
	for _, p := range projects {
		u := hostPort(siteName(p)+".localhost", port)
		fmt.Fprintf(&b, `<li><a href="%s">%s</a></li>`, u, u)
	}
	if len(projects) == 0 {
		b.WriteString("<li>None yet: put a folder in the projects folder, then restart the web server.</li>")
	}
	b.WriteString("</ul>")
	return b.String()
}
