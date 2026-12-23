// Package ui is OWN DevKit's window: a small web app served on 127.0.0.1
// to the app's own WebView2 window (or a browser), guarded by a random
// token, so no other program or web page on the PC can drive it.
package ui

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
	"github.com/zaimzamzuri/own-devkit/internal/project"
	"github.com/zaimzamzuri/own-devkit/internal/stack"
	"github.com/zaimzamzuri/own-devkit/internal/update"
)

//go:embed web
var webFS embed.FS

// Server serves the window.
type Server struct {
	stack   *stack.Stack
	token   string
	addr    string
	version string

	mu   sync.Mutex
	jobs map[string]*job
	busy map[string]bool // tools with a job running
	// work is what jobs run under: it ends when OWN DevKit leaves a drive.
	work    context.Context
	endWork context.CancelFunc

	upd updateState
}

type job struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Status string `json:"status"` // running, done, failed
	Done   int64  `json:"done"`
	Total  int64  `json:"total"`
	Step   string `json:"step,omitempty"`
	Error  string `json:"error,omitempty"`
	Result any    `json:"result,omitempty"`
	// Taken: it failed because another program has a service's port.
	Taken *stack.PortTaken `json:"taken,omitempty"`
	// Note is something to tell about what was done.
	Note string `json:"note,omitempty"`
}

func randomHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// Start listens on a free port on 127.0.0.1 and serves until ctx ends. It
// returns the address to open, with the token in it.
func Start(ctx context.Context, st *stack.Stack, version string) (string, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	s := &Server{stack: st, token: randomHex(24), addr: ln.Addr().String(), version: version, jobs: map[string]*job{}, busy: map[string]bool{}}
	s.work, s.endWork = context.WithCancel(context.Background())
	st.FreshList = update.FreshList(st.KeepCatalog)
	srv := &http.Server{Handler: s.routes(), ReadHeaderTimeout: 10 * time.Second}
	current = s
	go srv.Serve(ln)
	go s.updateLoop(ctx)
	go s.backupLoop(ctx)
	st.RunPulse(ctx)
	go st.ResumeShares(ctx)
	go func() {
		<-ctx.Done()
		srv.Close()
	}()
	return "http://" + s.addr + "/?t=" + s.token, nil
}

func (s *Server) routes() http.Handler {
	m := http.NewServeMux()
	static, _ := fs.Sub(webFS, "web")
	files := http.FileServer(http.FS(static))
	page, _ := fs.ReadFile(static, "index.html")
	m.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		// The first visit brings the token in the address; it becomes a
		// cookie only this window has.
		if t := r.URL.Query().Get("t"); t != "" && subtle.ConstantTimeCompare([]byte(t), []byte(s.token)) == 1 {
			http.SetCookie(w, &http.Cookie{Name: "devkit", Value: s.token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
			http.Redirect(w, r, "/", http.StatusFound)
			return
		}
		if r.URL.Path == "/" { // the page starts with its look on, so nothing flashes
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			w.Write(bytes.Replace(page, []byte(`<html lang="en">`), []byte(`<html lang="en" data-look="`+s.stack.Settings().Look+`">`), 1))
			return
		}
		files.ServeHTTP(w, r)
	})
	api := func(pattern string, h func(*http.Request) (any, error)) {
		m.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			if !s.allowed(r) {
				http.Error(w, `{"error":"not allowed"}`, http.StatusForbidden)
				return
			}
			out, err := h(r)
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			if err != nil {
				w.WriteHeader(http.StatusBadRequest)
				json.NewEncoder(w).Encode(map[string]string{"error": explained(err.Error())})
				return
			}
			if out == nil {
				out = map[string]bool{"ok": true}
			}
			json.NewEncoder(w).Encode(out)
		})
	}
	api("GET /api/state", s.state)
	api("GET /api/jobs/{id}", s.getJob)
	api("POST /api/install", s.install)
	api("POST /api/use", s.use)
	api("POST /api/remove", s.remove)
	api("POST /api/path", s.setPath)
	api("POST /api/service", s.service)
	api("POST /api/open", s.open)
	api("POST /api/terminal", s.terminal)
	api("POST /api/projects", s.newProject)
	api("POST /api/settings", s.settings)
	api("POST /api/update/check", s.updateCheck)
	api("POST /api/update", s.updateInstall)
	api("POST /api/tools/check", s.toolsCheck)
	s.moreRoutes(api)
	s.projectRoutes(api)
	s.kitRoutes(api)
	s.backupRoutes(api)
	s.publishSiteRoutes(api)
	s.desktopRoutes(api)
	s.httpsRoutes(api)
	s.debugRoutes(api)
	return m
}

// allowed: the cookie (or header) with the token, sent to the address the
// window opened (no DNS rebinding), and not from another site's page.
func (s *Server) allowed(r *http.Request) bool {
	if r.Host != s.addr {
		return false
	}
	if o := r.Header.Get("Origin"); o != "" && o != "http://"+s.addr {
		return false
	}
	tok := r.Header.Get("X-Token")
	if c, err := r.Cookie("devkit"); err == nil {
		tok = c.Value
	}
	return subtle.ConstantTimeCompare([]byte(tok), []byte(s.token)) == 1
}

func decode(r *http.Request, v any) error {
	return json.NewDecoder(http.MaxBytesReader(nil, r.Body, 64<<10)).Decode(v)
}

// ---- state

type versionView struct {
	Version   string `json:"version"`
	Line      string `json:"line"`
	Installed bool   `json:"installed"`
	Active    bool   `json:"active"`
	SizeMB    int64  `json:"sizeMb,omitempty"`
}

type toolView struct {
	catalog.Tool
	Versions []versionView      `json:"versions"`
	Active   string             `json:"active"`
	Path     bool               `json:"path"`
	PathDirs []string           `json:"pathDirs"`
	State    stack.ServiceState `json:"state"`
	Auto     bool               `json:"autostart"`
	Busy     bool               `json:"busy"`
	TakesOwn bool               `json:"takesOwn"` // your own build of it
}

type projectView struct {
	Name     string            `json:"name"`
	Dir      string            `json:"dir"`
	URL      string            `json:"url"`
	Versions map[string]string `json:"versions"`
}

func (s *Server) state(r *http.Request) (any, error) {
	set := s.stack.Settings()
	var tools []toolView
	for _, t := range catalog.All().Tools {
		v := toolView{Tool: t, Active: s.stack.Active(t.Name), Path: set.Path[t.Name], Auto: set.Autostart[t.Name], PathDirs: s.stack.PathEntries(t), TakesOwn: stack.TakesOwn(t.Name)}
		installed := map[string]bool{}
		for _, iv := range s.stack.Installed(t.Name) {
			installed[iv] = true
		}
		seen := map[string]bool{}
		for _, b := range t.Versions {
			vv := versionView{Version: b.Version, Line: b.Line, Installed: installed[b.Version], Active: b.Version == v.Active}
			if vv.Installed {
				vv.SizeMB = s.stack.VersionSize(t.Name, b.Version) >> 20
			}
			v.Versions = append(v.Versions, vv)
			seen[b.Version] = true
		}
		// versions still installed that the catalog no longer lists
		for iv := range installed {
			if !seen[iv] {
				v.Versions = append(v.Versions, versionView{Version: iv, Installed: true, Active: iv == v.Active,
					SizeMB: s.stack.VersionSize(t.Name, iv) >> 20})
			}
		}
		if t.Service != nil {
			v.State = s.stack.State(t)
		}
		s.mu.Lock()
		v.Busy = s.busy[t.Name]
		s.mu.Unlock()
		tools = append(tools, v)
	}
	var projects []projectView
	for _, p := range s.stack.Projects() {
		dir := filepath.Join(set.Projects, p)
		want, _ := stack.ProjectVersions(dir)
		projects = append(projects, projectView{Name: p, Dir: dir, URL: s.stack.SiteURL(p), Versions: want})
	}
	editor, apps := "", []catalog.Tool{}
	if t, ok := s.stack.Editor(); ok {
		editor = t.Name
	}
	for _, t := range s.stack.Editors() {
		if filepath.IsAbs(t.Editor.Exe) { // the PC's own, or the Mac's apps
			apps = append(apps, t)
		}
	}
	var starts []string // the templates whose tools this system's kit has
	for id, t := range templates {
		if !slices.ContainsFunc(t.needs, func(n project.Need) bool { _, err := catalog.Get(n.Tool); return err != nil }) {
			starts = append(starts, id)
		}
	}
	home := "" // to say ~ for, on a Mac
	if runtime.GOOS != "windows" {
		home, _ = os.UserHomeDir()
	}
	return map[string]any{"version": s.version, "backupTrouble": backupTrouble(set), "root": s.stack.Root, "home": home, "portable": s.stack.Portable, "onDrive": s.stack.OnDrive, "catalog": catalog.All().Generated,
		"editor": editor, "update": s.updateView(), "noLinks": s.stack.NoLinks, "mica": Mica, "desktop": s.desktopView(), "https": s.httpsView(), "phpServer": set.PHPServer, "xdebug": s.xdebugView(),
		"projectsDir": set.Projects, "webPort": set.WebPort, "tools": tools, "projects": projects, "windows": runtime.GOOS == "windows",
		"mac": runtime.GOOS == "darwin", "apps": apps, "templates": starts, "apacheInKit": stack.ApacheInKit}, nil
}

func (s *Server) getJob(r *http.Request) (any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j, ok := s.jobs[r.PathValue("id")]
	if !ok {
		return nil, errors.New("no such job")
	}
	c := *j
	return c, nil
}

// explained is an error with what it leaves out.
func explained(said string) string { return said + stack.NetworkHint(said) }

// startJob runs work in the background, one job per tool at a time.
func (s *Server) startJob(tool, title string, work func(j *job, progress stack.Progress) error) (any, error) {
	s.mu.Lock()
	if s.busy[tool] {
		s.mu.Unlock()
		return nil, fmt.Errorf("%s is busy: wait for it to finish", tool)
	}
	j := &job{ID: randomHex(8), Title: title, Status: "running"}
	s.jobs[j.ID] = j
	s.busy[tool] = true
	s.mu.Unlock()
	go func() {
		err := work(j, func(done, total int64) {
			s.mu.Lock()
			j.Done, j.Total = done, total
			s.mu.Unlock()
		})
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.busy, tool)
		j.Note = strings.Join(s.stack.TakeNotes(), " ")
		if err != nil {
			j.Status, j.Error = "failed", explained(err.Error())
			errors.As(err, &j.Taken)
		} else {
			j.Status = "done"
		}
	}()
	return map[string]string{"job": j.ID}, nil
}

type toolArgs struct {
	Tool    string `json:"tool"`
	Version string `json:"version"`
	On      bool   `json:"on"`
	Action  string `json:"action"`
	Port    int    `json:"port"`
}

func (s *Server) args(r *http.Request) (toolArgs, catalog.Tool, error) {
	var a toolArgs
	if err := decode(r, &a); err != nil {
		return a, catalog.Tool{}, err
	}
	t, err := catalog.Get(a.Tool)
	return a, t, err
}

func (s *Server) install(r *http.Request) (any, error) {
	a, t, err := s.args(r)
	if err != nil {
		return nil, err
	}
	b, err := t.Find(a.Version)
	if err != nil {
		return nil, err
	}
	return s.startJob(t.Name, "Installing "+t.Title+" "+b.Version, func(j *job, progress stack.Progress) error {
		j.Step = "Downloading from " + hostOf(b.URL)
		_, err := s.stack.Install(s.work, t, b, progress)
		return err
	})
}

func hostOf(u string) string {
	u = strings.TrimPrefix(strings.TrimPrefix(u, "https://"), "http://")
	return strings.SplitN(u, "/", 2)[0]
}

func (s *Server) use(r *http.Request) (any, error) {
	a, t, err := s.args(r)
	if err != nil {
		return nil, err
	}
	if t.Service != nil && s.stack.State(t).Running {
		return nil, fmt.Errorf("stop %s first, then switch", t.Title)
	}
	if s.stack.WebServes(t.Name) { // projects go on with it: that takes a moment
		return s.startJob(t.Name, "Switching to "+t.Title+" "+a.Version, func(j *job, _ stack.Progress) error {
			return s.stack.Switch(s.work, t, a.Version)
		})
	}
	return nil, s.stack.Switch(r.Context(), t, a.Version)
}

func (s *Server) remove(r *http.Request) (any, error) {
	a, t, err := s.args(r)
	if err != nil {
		return nil, err
	}
	if t.Service != nil && s.stack.State(t).Running && s.stack.Active(t.Name) == a.Version {
		return nil, fmt.Errorf("stop %s first", t.Title)
	}
	if s.stack.WebServes(t.Name) {
		return s.startJob(t.Name, "Removing "+t.Title+" "+a.Version, func(j *job, _ stack.Progress) error { return s.stack.Remove(t, a.Version) })
	}
	return nil, s.stack.Remove(t, a.Version)
}

func (s *Server) setPath(r *http.Request) (any, error) {
	a, t, err := s.args(r)
	if err != nil {
		return nil, err
	}
	return nil, s.stack.SetPath(t, a.On)
}

func (s *Server) service(r *http.Request) (any, error) {
	a, t, err := s.args(r)
	if err != nil {
		return nil, err
	}
	switch a.Action {
	case "start":
		return s.startJob(t.Name, "Starting "+t.Title, func(j *job, _ stack.Progress) error { return s.stack.Start(s.work, t) })
	case "stop":
		return s.startJob(t.Name, "Stopping "+t.Title, func(j *job, _ stack.Progress) error { return s.stack.Stop(context.Background(), t) })
	case "restart":
		return s.startJob(t.Name, "Restarting "+t.Title, func(j *job, _ stack.Progress) error { return s.stack.Restart(s.work, t) })
	case "autostart":
		return nil, s.stack.Update(func(st *stack.Settings) { st.Autostart[t.Name] = a.On })
	case "port":
		return nil, s.stack.SetPort(t, a.Port)
	}
	return nil, errors.New("unknown action")
}

// open shows a folder in Explorer, or a project in the browser or VS Code.
func (s *Server) open(r *http.Request) (any, error) {
	var a struct{ What, Name string }
	if err := decode(r, &a); err != nil {
		return nil, err
	}
	set := s.stack.Settings()
	var target string
	switch a.What {
	case "root":
		target = s.stack.Root
	case "logs":
		target = filepath.Join(s.stack.Root, "logs")
	case "projects":
		os.MkdirAll(set.Projects, 0o755)
		target = set.Projects
	case "project", "browser", "code":
		dir, err := s.projectDir(a.Name)
		if err != nil {
			return nil, err
		}
		target = dir
		if a.What == "browser" {
			target = s.stack.SiteURL(a.Name)
		}
		if a.What == "code" {
			return nil, s.openEditor(target)
		}
	case "site": // the site a project publishes to: its address comes from settings
		link, ok := set.Publish[a.Name]
		if !ok || link.Domain == "" || strings.ContainsAny(link.Domain, "/\\ ") {
			return nil, errors.New("it doesn't publish anywhere yet")
		}
		target = "https://" + link.Domain
	case "deploykey": // GitHub's page for adding a deploy key to the project's own repository
		target = s.stack.DeployKeyURL(r.Context(), a.Name)
		if target == "" {
			return nil, errors.New("add the key in your Git host's settings for the repository")
		}
	case "servercopy": // a copy of a server's backups, by the server's address
		for _, c := range set.ServerCopies {
			if c.Server == a.Name {
				target = c.Folder()
			}
		}
		if target == "" {
			return nil, errors.New("there's no copy of that server's backups")
		}
		os.MkdirAll(target, 0o755)
	case "backups":
		target = filepath.Join(s.stack.Root, "data", "backup")
		if set.Backup.Dest != "" && !set.Backup.Remote() { // remote backups: the kit's own part of them
			if _, err := os.Stat(s.stack.BackupRepo()); err == nil {
				target = s.stack.BackupRepo()
			}
		}
		os.MkdirAll(target, 0o755)
	case "url":
		if !strings.HasPrefix(a.Name, "http://127.0.0.1:") && !strings.HasPrefix(a.Name, "http://localhost") {
			return nil, errors.New("only local pages")
		}
		target = a.Name
	case "release":
		s.upd.mu.Lock()
		rel := s.upd.latest
		s.upd.mu.Unlock()
		if rel == nil || !releaseURL(rel.URL) {
			return nil, errors.New("no release to show")
		}
		target = rel.URL
	case "homepage":
		// A tool's makers' site: the address comes from the catalogue, never
		// from the page.
		t, err := catalog.Get(a.Name)
		if err != nil {
			return nil, err
		}
		if !strings.HasPrefix(t.Homepage, "https://") {
			return nil, errors.New("no site for " + t.Title)
		}
		target = t.Homepage
	default:
		return nil, errors.New("open what?")
	}
	return nil, openPath(target)
}

// projectDir is the folder of a project that's there, whatever it's called.
func (s *Server) projectDir(name string) (string, error) {
	if !slices.Contains(s.stack.Projects(), name) {
		return "", fmt.Errorf("there's no project called %s", name)
	}
	return s.stack.ProjectDir(name), nil
}

var projectName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._-]{0,60}$`)

// newProjectDir is the folder for a new project: with a name that every
// tool can take, and an address that's still free.
func (s *Server) newProjectDir(name string) (string, error) {
	name = strings.TrimRight(strings.TrimSpace(name), ".") // (Windows leaves dots out at the end)
	if !projectName.MatchString(name) || strings.Contains(name, "..") {
		return "", errors.New("a new project's name has letters from a to z, digits, spaces, dots, _ and -, and begins with a letter or a digit")
	}
	dir := s.stack.ProjectDir(name)
	if _, err := os.Stat(dir); err == nil {
		return "", fmt.Errorf("there's already a project called %s", name)
	}
	if o := s.stack.Twin(name); o != "" {
		return "", fmt.Errorf("%s has the address %s already: take another name", o, strings.TrimPrefix(s.stack.SiteURL(name), "http://"))
	}
	return dir, nil
}

// terminal opens a terminal with the stack on PATH (the versions a
// project's own.toml asks for, in a project), without changing PATH for
// the rest of Windows.
func (s *Server) terminal(r *http.Request) (any, error) {
	var a struct{ Name string }
	decode(r, &a)
	dir := s.stack.Settings().Projects
	if a.Name != "" {
		d, err := s.projectDir(a.Name)
		if err != nil {
			return nil, err
		}
		dir = d
	}
	os.MkdirAll(dir, 0o755)
	env, _, err := s.stack.Env(dir)
	if err != nil {
		return nil, err
	}
	return nil, openTerminal(s.stack, dir, env)
}

func (s *Server) newProject(r *http.Request) (any, error) {
	var a struct {
		Name    string            `json:"name"`
		Starter string            `json:"starter"` // php, html or empty
		Pin     map[string]string `json:"pin"`     // versions for own.toml
	}
	if err := decode(r, &a); err != nil {
		return nil, err
	}
	dir, err := s.newProjectDir(a.Name)
	if err != nil {
		return nil, err
	}
	a.Name = filepath.Base(dir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	switch a.Starter {
	case "php":
		os.WriteFile(filepath.Join(dir, "index.php"), []byte("<?php\necho '<h1>Hello from ' . htmlspecialchars(basename(__DIR__)) . '</h1><p>PHP ' . PHP_VERSION . '</p>';\n"), 0o644)
	case "html":
		os.WriteFile(filepath.Join(dir, "index.html"), []byte("<!doctype html>\n<meta charset=\"utf-8\">\n<title>"+a.Name+"</title>\n<h1>Hello from "+a.Name+"</h1>\n"), 0o644)
	}
	if len(a.Pin) > 0 {
		var b strings.Builder
		b.WriteString("# Versions this project uses (OWN DevKit): own shell, and the DevKit's terminal, put them first on PATH.\n")
		for k, v := range a.Pin {
			if _, err := catalog.Get(k); err == nil && regexp.MustCompile(`^[0-9][0-9.]*$`).MatchString(v) {
				fmt.Fprintf(&b, "%s = %q\n", k, v)
			}
		}
		os.WriteFile(filepath.Join(dir, "own.toml"), []byte(b.String()), 0o644)
	}
	return map[string]string{"dir": dir, "url": s.stack.SiteURL(a.Name)}, nil
}

func (s *Server) settings(r *http.Request) (any, error) {
	var a struct {
		Projects    string `json:"projects"`
		WebPort     int    `json:"webPort"`
		Editor      string `json:"editor"`
		UpdateCheck *bool  `json:"updateCheck"`
	}
	if err := decode(r, &a); err != nil {
		return nil, err
	}
	if a.Editor != "" && !slices.ContainsFunc(s.stack.Editors(), func(t catalog.Tool) bool { return t.Name == a.Editor }) {
		return nil, errors.New("pick an installed editor")
	}
	if a.Projects != "" {
		if !filepath.IsAbs(a.Projects) {
			return nil, errors.New("the projects folder must be a full path, such as " + stack.ExamplePath("Code"))
		}
		if err := os.MkdirAll(a.Projects, 0o755); err != nil {
			return nil, err
		}
	}
	now := s.stack.Settings()
	if a.WebPort != 0 {
		if err := s.stack.SetWebPort(a.WebPort); err != nil {
			return nil, err
		}
	}
	err := s.stack.Update(func(st *stack.Settings) {
		if a.Projects != "" {
			st.Projects = a.Projects
		}
		if a.Editor != "" {
			st.Editor = a.Editor
		}
		if a.UpdateCheck != nil {
			st.NoUpdateCheck = !*a.UpdateCheck
		}
	})
	if set := s.stack.Settings(); err == nil && (set.WebPort != now.WebPort || set.Projects != now.Projects) {
		err = s.restartWeb(s.work)
	}
	return map[string]string{"note": strings.Join(s.stack.TakeNotes(), " ")}, err
}

// openEditor opens a folder in the editor projects open in, with the kit's
// tools on its PATH (so its own terminal has them too).
func (s *Server) openEditor(dir string) error {
	t, ok := s.stack.Editor()
	if !ok {
		if runtime.GOOS == "darwin" {
			return errors.New("no editor found in Applications: get one, such as VS Code, and OWN DevKit opens projects in it")
		}
		return launch("code", dir) // an editor installed the usual way, if any
	}
	exe, err := s.stack.EditorExe(t)
	if err != nil {
		return err
	}
	env, _, err := s.stack.Env(dir)
	if err != nil {
		return err
	}
	return startEditor(s.stack, t, exe, dir, env)
}

func launch(prog string, args ...string) error {
	cmd := exec.Command(prog, args...)
	stack.Batch(cmd)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("couldn't start %s: is it installed and on PATH?", prog)
	}
	cmd.Process.Release()
	return nil
}
