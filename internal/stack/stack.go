// Package stack is the tools installed on this PC: where they live, which
// version of each is in use, which are on PATH, and installing, switching
// and removing them.
//
// Everything lives in one folder (Root):
//
//	tools\NAME\VERSION\    each version, unpacked from its official build
//	current\NAME           a junction to the version in use, so PATH never changes
//	data\NAME\             databases and other services' files
//	logs\, downloads\, run\
//	settings.json
//
// Portable: next to the program, when a file called portable.txt is there
// (copy the folder to a USB stick and it comes along). Installed: in
// %LOCALAPPDATA%\OWN DevKit, for this Windows user only, with no admin rights.
package stack

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
	"github.com/zaimzamzuri/own-devkit/internal/files"
)

// Stack is the tools in one root folder.
type Stack struct {
	Root     string
	Portable bool
	// NoLinks: the drive can't hold junctions (exFAT and FAT32, as most
	// USB sticks are), so current\NAME isn't used: PATH points at the
	// version in use itself, and moves when the version does.
	NoLinks bool

	mu       sync.Mutex
	settings Settings
	// svcMu: one service starts or stops at a time. Two projects run at
	// once would otherwise both start the web server: the second copy
	// fails on the port, yet its PID file is the one kept, and the kit no
	// longer knows the copy that runs as its own.
	svcMu sync.Mutex
}

// Settings are what the owner chose; they're saved in settings.json.
type Settings struct {
	Active    map[string]string `json:"active"`              // tool → version in use
	Path      map[string]bool   `json:"path"`                // tool → on this user's PATH
	Autostart map[string]bool   `json:"autostart"`           // services started with the app
	Projects  string            `json:"projects,omitempty"`  // the projects folder
	WebPort   int               `json:"webPort,omitempty"`   // Caddy's port (80)
	Ports     map[string]int    `json:"ports,omitempty"`     // other services' ports, if not their usual one
	Installed time.Time         `json:"installed,omitempty"` // first run
	// CLIOffered: the own command was put on PATH once, at the first start;
	// after that, whatever the owner chose stays.
	CLIOffered bool `json:"cliOffered,omitempty"`
	// Editor opens projects (vscode, phpstorm…); "" is the first installed.
	Editor string `json:"editor,omitempty"`
	// NoUpdateCheck: don't ask GitHub once a day for a newer OWN DevKit.
	NoUpdateCheck bool `json:"noUpdateCheck,omitempty"`
	// ProjectPorts: each project's own port for its dev servers.
	ProjectPorts map[string]int `json:"projectPorts,omitempty"`
	// Pins: the version of a tool a project uses when it isn't the one in
	// use (a project that needs PHP 8.2 while 8.4 is in use).
	Pins map[string]map[string]string `json:"pins,omitempty"`
	// Shares: how each project is shared.
	Shares map[string]Share `json:"shares,omitempty"`
	// Backup: where backups go and when the last one was.
	Backup BackupSettings `json:"backup,omitempty"`
	// Servers are the Project OWN servers to publish to, and Publish the
	// site each project publishes to.
	Servers []PublishServer        `json:"servers,omitempty"`
	Publish map[string]PublishLink `json:"publish,omitempty"`
	// ServerCopies are copies of servers' backups kept on this PC.
	ServerCopies []ServerCopy `json:"serverCopies,omitempty"`
	// PHPServer is what serves PHP projects behind Caddy: "" for Caddy
	// itself, "apache" for Apache (their .htaccess rules work).
	PHPServer string `json:"phpServer,omitempty"`
	// HTTPS: projects also answer at https://NAME.localhost (on HTTPSPort,
	// 443 when it's 0), with certificates from the web server's own
	// authority, and their links use it.
	HTTPS     bool `json:"https,omitempty"`
	HTTPSPort int  `json:"httpsPort,omitempty"`
	// NoTray: closing the window quits OWN DevKit. By default it stays in
	// the tray, so backups keep their schedule.
	NoTray bool `json:"noTray,omitempty"`
	// StartWithWindows: OWN DevKit starts in the tray when you sign in.
	StartWithWindows bool `json:"startWithWindows,omitempty"`
	// TrayTold: the note that OWN DevKit stays in the tray was shown.
	TrayTold bool `json:"trayTold,omitempty"`
}

// Open finds the root (portable if portable.txt is next to the program)
// and reads its settings.
func Open() (*Stack, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	dir := filepath.Dir(exe)
	root, portable := dir, true
	if _, err := os.Stat(filepath.Join(dir, "portable.txt")); err != nil {
		base := os.Getenv("LOCALAPPDATA")
		if base == "" {
			base, _ = os.UserConfigDir()
		}
		root, portable = filepath.Join(base, "OWN DevKit"), false
	}
	s, err := OpenAt(root, portable)
	if err != nil {
		return nil, err
	}
	// newer tool versions this kit took from a signed list
	s.LoadCatalog()
	return s, nil
}

// OpenAt opens a stack in a given folder.
func OpenAt(root string, portable bool) (*Stack, error) {
	s := &Stack{Root: root, Portable: portable}
	for _, d := range []string{"tools", "current", "data", "logs", "downloads", "run"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			return nil, fmt.Errorf("can't use %s: %w", root, err)
		}
	}
	b, err := os.ReadFile(filepath.Join(root, "settings.json"))
	if err == nil {
		json.Unmarshal(b, &s.settings)
	}
	if s.settings.Active == nil {
		s.settings.Active = map[string]string{}
	}
	if s.settings.Path == nil {
		s.settings.Path = map[string]bool{}
	}
	if s.settings.Autostart == nil {
		s.settings.Autostart = map[string]bool{}
	}
	if s.settings.Ports == nil {
		s.settings.Ports = map[string]int{}
	}
	s.NoLinks = !linksWork(filepath.Join(root, "run"))
	if s.settings.Installed.IsZero() {
		s.settings.Installed = time.Now().UTC()
		s.save()
	}
	return s, nil
}

// Settings is a copy of the settings.
func (s *Stack) Settings() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.settings
	c.Active, c.Path, c.Autostart, c.Ports = copyMap(c.Active), copyMap(c.Path), copyMap(c.Autostart), copyMap(c.Ports)
	c.ProjectPorts, c.Shares, c.Publish = copyMap(c.ProjectPorts), copyMap(c.Shares), copyMap(c.Publish)
	c.Servers = append([]PublishServer(nil), c.Servers...)
	pins := map[string]map[string]string{}
	for k, v := range c.Pins {
		pins[k] = copyMap(v)
	}
	c.Pins = pins
	if c.Projects == "" {
		c.Projects = filepath.Join(s.Root, "www")
	}
	if c.WebPort == 0 {
		c.WebPort = 80
	}
	return c
}

// Update changes the settings and saves them.
func (s *Stack) Update(f func(*Settings)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	f(&s.settings)
	return s.save()
}

func (s *Stack) save() error {
	b, _ := json.MarshalIndent(s.settings, "", "  ")
	tmp := filepath.Join(s.Root, "settings.json.new")
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return files.Move(tmp, filepath.Join(s.Root, "settings.json"))
}

func copyMap[V any](m map[string]V) map[string]V {
	c := make(map[string]V, len(m))
	for k, v := range m {
		c[k] = v
	}
	return c
}

// ToolDir is where a version of a tool is unpacked.
func (s *Stack) ToolDir(name, version string) string {
	return filepath.Join(s.Root, "tools", name, version)
}

// linksWork tries a junction in dir, to see whether its drive takes them.
func linksWork(dir string) bool {
	link := filepath.Join(dir, ".link-probe")
	defer unlink(link)
	return relink(link, dir) == nil
}

// Current is the junction to the version of a tool in use.
func (s *Stack) Current(name string) string { return filepath.Join(s.Root, "current", name) }

// DataDir is a service's own files.
func (s *Stack) DataDir(name string) string { return filepath.Join(s.Root, "data", name) }

// Installed lists the versions of a tool that are installed, newest first.
func (s *Stack) Installed(name string) []string {
	entries, _ := os.ReadDir(filepath.Join(s.Root, "tools", name))
	var out []string
	for _, e := range entries {
		if e.IsDir() && fileExists(filepath.Join(s.Root, "tools", name, e.Name(), ".own-build")) {
			out = append(out, e.Name())
		}
	}
	catalog.SortVersions(out)
	return out
}

// Active is the version of a tool in use, if it's installed.
func (s *Stack) Active(name string) string {
	v := s.Settings().Active[name]
	if v != "" && fileExists(filepath.Join(s.ToolDir(name, v), ".own-build")) {
		return v
	}
	return ""
}

// BinDirs are the folders of a tool's version that go on PATH.
func (s *Stack) BinDirs(t catalog.Tool, dir string) []string {
	var out []string
	for _, b := range t.Bin {
		out = append(out, filepath.Join(dir, filepath.FromSlash(b)))
	}
	return out
}

// Progress reports a download: bytes so far, and the total (0 if unknown).
type Progress func(done, total int64)

// Install downloads, checks and unpacks a version, then makes it the one in
// use if the tool had none.
func (s *Stack) Install(ctx context.Context, t catalog.Tool, b catalog.Build, progress Progress) error {
	if err := s.installBuild(ctx, t, b, progress); err != nil {
		return err
	}
	// what it runs on: a PHP line phpMyAdmin still supports, then what it
	// needs if there's none (PHP for Adminer and Composer, .NET for Garnet)
	if b.PHP != "" {
		if err := s.ensurePHPUpTo(ctx, b.PHP, progress); err != nil {
			return fmt.Errorf("%s runs on PHP %s or older, which couldn't be added: %w", t.Title, b.PHP, err)
		}
	}
	for _, n := range t.Needs {
		if need, err := catalog.Get(n); err == nil && len(s.Installed(n)) == 0 {
			if _, err := s.ensureTool(ctx, need, "", progress); err != nil {
				return fmt.Errorf("%s needs %s, which couldn't be added: %w", t.Title, need.Title, err)
			}
		}
	}
	return nil
}

func (s *Stack) installBuild(ctx context.Context, t catalog.Tool, b catalog.Build, progress Progress) error {
	dest := s.ToolDir(t.Name, b.Version)
	if fileExists(filepath.Join(dest, ".own-build")) {
		return s.useIfNone(t, b.Version)
	}
	archive, err := s.download(ctx, b, progress)
	if err != nil {
		return err
	}
	tmp := dest + ".new"
	os.RemoveAll(tmp)
	defer os.RemoveAll(tmp)
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return err
	}
	switch b.Format {
	case "zip":
		err = unzip(archive, tmp, b.Strip, b.Prefix)
	case "7z":
		err = s.un7z(ctx, archive, tmp, b.Strip, progress)
	case "tar.xz":
		err = untarXZ(archive, tmp, b.Strip)
	case "file":
		err = copyFile(archive, filepath.Join(tmp, b.File))
	default:
		err = fmt.Errorf("unknown format %q", b.Format)
	}
	if err != nil {
		return fmt.Errorf("couldn't unpack %s %s: %w", t.Title, b.Version, err)
	}
	if err := afterInstall(ctx, t, tmp); err != nil {
		return fmt.Errorf("%s %s is unpacked, but setting it up failed: %w", t.Title, b.Version, err)
	}
	if err := os.WriteFile(filepath.Join(tmp, ".own-build"), []byte(b.Version+" "+b.SHA256+"\n"), 0o644); err != nil {
		return err
	}
	os.RemoveAll(dest)
	if err := files.Move(tmp, dest); err != nil {
		return err
	}
	if err := s.afterPlace(ctx, t, dest); err != nil {
		os.Remove(filepath.Join(dest, ".own-build"))
		return fmt.Errorf("%s %s is unpacked, but setting it up failed: %w", t.Title, b.Version, err)
	}
	os.Remove(archive) // keep the disk tidy; it can be fetched again
	return s.useIfNone(t, b.Version)
}

func (s *Stack) useIfNone(t catalog.Tool, version string) error {
	if s.Active(t.Name) == "" {
		return s.Use(t, version)
	}
	return nil
}

// download fetches a build (from its URL or a mirror) and checks its SHA-256.
func (s *Stack) download(ctx context.Context, b catalog.Build, progress Progress) (string, error) {
	path := filepath.Join(s.Root, "downloads", b.SHA256[:12]+"-"+filepath.Base(strings.Split(b.URL, "?")[0]))
	if sum, _ := fileSHA256(path); sum == b.SHA256 {
		return path, nil
	}
	var last error
	for _, url := range append([]string{b.URL}, b.Mirrors...) {
		if err := fetch(ctx, url, path, b.SHA256, b.Size, progress); err != nil {
			last = err
			continue
		}
		return path, nil
	}
	return "", last
}

// Download fetches url to path, checked against a SHA-256. OWN DevKit's
// own updates come through it too.
func (s *Stack) Download(ctx context.Context, url, path, sha256 string, size int64, progress func(done, total int64)) error {
	return fetch(ctx, url, path, sha256, size, progress)
}

// fetchIdle is how long a download may go with nothing arriving before
// it's dropped and tried again; fetchPause is the wait before trying again.
var fetchIdle, fetchPause = time.Minute, 2 * time.Second

// errFinal is a download failure another try won't fix.
type errFinal struct{ error }

// fetch downloads url to path, checked against its SHA-256. A download that
// stalls or breaks off (common on long routes to far-away servers) is tried
// again, carrying on from what already arrived where the server allows it;
// it gives up after three tries that bring nothing new, or twenty in all.
func fetch(ctx context.Context, url, path, want string, size int64, progress Progress) error {
	part := path + ".part"
	os.Remove(part)
	var err error
	fruitless := 0
	for try := 1; ; try++ {
		var moved bool
		moved, err = fetchTry(ctx, url, part, want, size, progress)
		var final errFinal
		if err == nil || errors.As(err, &final) || ctx.Err() != nil {
			break
		}
		if !moved {
			fruitless++
		}
		if fruitless == 3 || try == 20 {
			break
		}
		select {
		case <-ctx.Done():
		case <-time.After(time.Duration(min(try, 6)) * fetchPause):
		}
	}
	if err != nil {
		os.Remove(part)
		return err
	}
	os.Remove(path)
	return files.Move(part, path)
}

// fetchTry is one try, carrying on from part when the server sends the
// rest (206); moved says whether anything arrived.
func fetchTry(parent context.Context, url, part, want string, size int64, progress Progress) (moved bool, err error) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	var stalled atomic.Bool
	idle := time.AfterFunc(fetchIdle, func() { stalled.Store(true); cancel() })
	defer idle.Stop()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return false, errFinal{err}
	}
	req.Header.Set("User-Agent", "OWN-DevKit (+https://github.com/zaimzamzuri/own-devkit)")
	var have int64
	if st, err := os.Stat(part); err == nil && st.Size() > 0 {
		have = st.Size()
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", have))
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		if stalled.Load() {
			return false, fmt.Errorf("nothing arrived from %s for %s", url, fetchIdle)
		}
		return false, fmt.Errorf("couldn't download it: %w", err)
	}
	defer resp.Body.Close()
	h := sha256.New()
	var f *os.File
	switch {
	case have > 0 && resp.StatusCode == http.StatusPartialContent &&
		strings.HasPrefix(resp.Header.Get("Content-Range"), fmt.Sprintf("bytes %d-", have)):
		// the rest: what's here goes into the checksum first
		if f, err = os.OpenFile(part, os.O_RDWR, 0); err != nil {
			return false, errFinal{err}
		}
		if n, err := io.Copy(h, io.LimitReader(f, have)); err != nil || n != have {
			f.Close()
			os.Remove(part)
			return false, fmt.Errorf("the part already downloaded couldn't be read again: %v", err)
		}
		if _, err := f.Seek(have, io.SeekStart); err != nil {
			f.Close()
			return false, errFinal{err}
		}
	case resp.StatusCode == http.StatusOK:
		have = 0
		if f, err = os.Create(part); err != nil {
			return false, errFinal{err}
		}
	case resp.StatusCode == http.StatusRequestedRangeNotSatisfiable || resp.StatusCode == http.StatusPartialContent:
		os.Remove(part) // what's here doesn't fit: from the start next time
		return false, fmt.Errorf("%s answered %s", url, resp.Status)
	case resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500:
		return false, fmt.Errorf("%s answered %s", url, resp.Status)
	default:
		return false, errFinal{fmt.Errorf("%s answered %s", url, resp.Status)}
	}
	total := size
	if resp.ContentLength > 0 {
		total = have + resp.ContentLength
	}
	done := have
	buf := make([]byte, 256<<10)
	last := time.Time{}
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			idle.Reset(fetchIdle)
			moved = true
			if _, err := f.Write(buf[:n]); err != nil {
				f.Close()
				return moved, errFinal{err}
			}
			h.Write(buf[:n])
			done += int64(n)
			if progress != nil && time.Since(last) > 200*time.Millisecond {
				progress(done, total)
				last = time.Now()
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			if stalled.Load() {
				return moved, fmt.Errorf("nothing arrived from %s for %s", url, fetchIdle)
			}
			return moved, fmt.Errorf("the download stopped: %w", rerr)
		}
	}
	if err := f.Close(); err != nil {
		return moved, errFinal{err}
	}
	if progress != nil {
		progress(done, total)
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		os.Remove(part)
		return moved, errFinal{fmt.Errorf("the download doesn't match its pinned SHA-256 (got %s), so it wasn't used", got[:16])}
	}
	return moved, nil
}

// Use makes a version the one in use: current\NAME points at it.
func (s *Stack) Use(t catalog.Tool, version string) error {
	dir := s.ToolDir(t.Name, version)
	if !fileExists(filepath.Join(dir, ".own-build")) {
		return fmt.Errorf("%s %s isn't installed", t.Title, version)
	}
	if t.Service != nil && s.Active(t.Name) != version && s.ours(t) {
		return fmt.Errorf("stop %s first, then switch", t.Title)
	}
	before := s.PathEntries(t)
	if err := s.moveEditorData(t, s.Active(t.Name), version); err != nil {
		return err
	}
	if s.NoLinks {
		unlink(s.Current(t.Name))
	} else if err := relink(s.Current(t.Name), dir); err != nil {
		return fmt.Errorf("couldn't switch %s to %s: %w", t.Title, version, err)
	}
	if err := s.Update(func(st *Settings) { st.Active[t.Name] = version }); err != nil {
		return err
	}
	// Without junctions, PATH names the version itself: move it along.
	if s.NoLinks && s.Settings().Path[t.Name] {
		setUserPath(before, false)
		return setUserPath(s.PathEntries(t), true)
	}
	return nil
}

// Remove deletes a version. If it was in use, the newest other version
// takes its place; with none left, the tool comes off PATH.
func (s *Stack) Remove(t catalog.Tool, version string) error {
	dir := s.ToolDir(t.Name, version)
	if !fileExists(filepath.Join(dir, ".own-build")) {
		return fmt.Errorf("%s %s isn't installed", t.Title, version)
	}
	if t.Service != nil && s.Active(t.Name) == version && s.ours(t) {
		return fmt.Errorf("stop %s first", t.Title)
	}
	if s.Active(t.Name) == version {
		var next string
		for _, v := range s.Installed(t.Name) {
			if v != version {
				next = v
				break
			}
		}
		if next != "" {
			if err := s.Use(t, next); err != nil {
				return err
			}
		} else {
			if err := s.keepEditorData(t, version); err != nil {
				return err
			}
			unlink(s.Current(t.Name))
			if s.Settings().Path[t.Name] {
				s.SetPath(t, false)
			}
			s.Update(func(st *Settings) { delete(st.Active, t.Name) })
		}
	}
	// Only ever inside tools\NAME.
	if filepath.Dir(dir) != filepath.Join(s.Root, "tools", t.Name) {
		return errors.New("refusing to delete outside the tools folder")
	}
	return os.RemoveAll(dir)
}

// PathEntries are the folders a tool adds to PATH (through current\NAME).
//
// On a drive without junctions, it's the version in use itself.
func (s *Stack) PathEntries(t catalog.Tool) []string {
	if s.NoLinks {
		if v := s.Active(t.Name); v != "" {
			return s.BinDirs(t, s.ToolDir(t.Name, v))
		}
	}
	return s.BinDirs(t, s.Current(t.Name))
}

// SetPath puts a tool on this Windows user's PATH, or takes it off.
func (s *Stack) SetPath(t catalog.Tool, on bool) error {
	if on && s.Active(t.Name) == "" {
		return fmt.Errorf("install %s first", t.Title)
	}
	if err := setUserPath(s.PathEntries(t), on); err != nil {
		return err
	}
	return s.Update(func(st *Settings) { st.Path[t.Name] = on })
}

// Env is the environment for a shell in dir: the versions its own.toml
// asks for first, then every tool in use, then the PATH it already had.
func (s *Stack) Env(dir string) ([]string, []string, error) {
	want, err := ProjectVersions(dir)
	if err != nil {
		return nil, nil, err
	}
	var paths, notes []string
	// the versions OWN DevKit picked for a project in the projects folder
	var pins map[string]string
	if set := s.Settings(); strings.EqualFold(filepath.Clean(filepath.Dir(dir)), filepath.Clean(set.Projects)) {
		pins = set.Pins[filepath.Base(dir)]
	}
	for _, t := range catalog.All().Tools {
		v := s.Active(t.Name)
		if p := pins[t.Name]; p != "" {
			if b := s.Match(t.Name, p); b != "" {
				v = b
			}
		}
		if w, ok := want[t.Name]; ok {
			b := s.Match(t.Name, w)
			if b == "" {
				notes = append(notes, fmt.Sprintf("own.toml asks for %s %s, which isn't installed (own add %s %s)", t.Title, w, t.Name, w))
			} else {
				v = b
				notes = append(notes, fmt.Sprintf("%s %s (own.toml)", t.Title, v))
			}
		}
		if v != "" {
			paths = append(paths, s.BinDirs(t, s.ToolDir(t.Name, v))...)
		}
	}
	env := os.Environ()
	for i, e := range env {
		if k, v, ok := strings.Cut(e, "="); ok && strings.EqualFold(k, "PATH") {
			env[i] = k + "=" + strings.Join(append(paths, v), string(os.PathListSeparator))
		}
	}
	return withEnv(env, s.kitEnv()), notes, nil
}

// Match is the newest installed version of a tool that a request such as
// 8.4 or 22 or 8.4.14 means.
func (s *Stack) Match(name, want string) string {
	for _, v := range s.Installed(name) { // newest first
		if want == "" || v == want || strings.HasPrefix(v, want+".") { // "" is any
			return v
		}
	}
	return ""
}

// ProjectVersions reads own.toml in dir or the nearest folder above it:
//
//	php = "8.3"
//	node = "22"
func ProjectVersions(dir string) (map[string]string, error) {
	for d := dir; d != ""; {
		b, err := os.ReadFile(filepath.Join(d, "own.toml"))
		if err == nil {
			return parseOwnTOML(string(b))
		}
		parent := filepath.Dir(d)
		if parent == d {
			break
		}
		d = parent
	}
	return map[string]string{}, nil
}

func parseOwnTOML(text string) (map[string]string, error) {
	out := map[string]string{}
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || line == "[tools]" {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			return nil, fmt.Errorf("own.toml line %d: expected name = \"version\"", i+1)
		}
		k = strings.TrimSpace(k)
		v = strings.Trim(strings.TrimSpace(strings.SplitN(v, "#", 2)[0]), `"'`)
		if _, err := catalog.Get(k); err != nil {
			return nil, fmt.Errorf("own.toml line %d: %v", i+1, err)
		}
		out[k] = v
	}
	return out, nil
}

// ---- files

// unzip unpacks a zip, dropping strip leading folders, keeping only names
// under prefix (if set), and refusing any name that would land outside dir.
func unzip(archive, dir string, strip int, prefix string) error {
	z, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer z.Close()
	clean := filepath.Clean(dir) + string(os.PathSeparator)
	for _, f := range z.File {
		name := strings.ReplaceAll(f.Name, "\\", "/")
		if prefix != "" {
			if !strings.HasPrefix(name, prefix) {
				continue
			}
			name = strings.TrimPrefix(name, prefix)
		}
		parts := strings.Split(strings.Trim(name, "/"), "/")
		if len(parts) <= strip || name == "" {
			continue
		}
		rel := filepath.Join(parts[strip:]...)
		dest := filepath.Join(dir, rel)
		if !strings.HasPrefix(dest, clean) {
			return errors.New("a file in it would land outside its folder")
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(dest, 0o755); err != nil {
				return err
			}
			continue
		}
		if f.Mode()&os.ModeSymlink != 0 {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(dest, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
		if err == nil {
			_, err = io.Copy(out, rc)
			out.Close()
		}
		rc.Close()
		if err != nil {
			return err
		}
	}
	return nil
}

// un7z unpacks a .7z download (Ruby comes as one) with 7-Zip's own small
// extractor, fetched the first time one's needed, then drops leading
// folders as unzip does. 7-Zip keeps every file inside the folder it's
// given (it drops ".." and drive letters from names).
func (s *Stack) un7z(ctx context.Context, archive, dir string, strip int, progress Progress) error {
	t, err := catalog.Get("7zip")
	if err != nil {
		return err
	}
	v, err := s.ensureTool(ctx, t, "", progress)
	if err != nil {
		return fmt.Errorf("7-Zip's extractor couldn't be fetched: %w", err)
	}
	raw := dir + ".7z"
	os.RemoveAll(raw)
	defer os.RemoveAll(raw)
	cmd := exec.CommandContext(ctx, filepath.Join(s.ToolDir("7zip", v), "7zr.exe"), "x", "-y", "-bso0", "-bsp0", "-o"+raw, archive)
	hide(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("7zr: %v: %s", err, lastLines(string(out), 3))
	}
	src := raw
	for i := 0; i < strip; i++ {
		entries, err := os.ReadDir(src)
		if err != nil || len(entries) != 1 || !entries[0].IsDir() {
			return errors.New("the archive isn't laid out as expected (one folder at its top)")
		}
		src = filepath.Join(src, entries[0].Name())
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if err := files.Move(filepath.Join(src, e.Name()), filepath.Join(dir, e.Name())); err != nil {
			return err
		}
	}
	return nil
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(to)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// VersionSize is how much disk an installed version uses, measured once
// and kept next to it.
func (s *Stack) VersionSize(name, version string) int64 {
	dir := s.ToolDir(name, version)
	cache := filepath.Join(dir, ".own-size")
	if b, err := os.ReadFile(cache); err == nil {
		var n int64
		if _, err := fmt.Sscan(string(b), &n); err == nil {
			return n
		}
	}
	n := Size(dir)
	os.WriteFile(cache, []byte(fmt.Sprint(n)), 0o644)
	return n
}

// Size is how much disk a folder uses, in bytes.
func Size(dir string) int64 {
	var n int64
	filepath.WalkDir(dir, func(_ string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if i, err := d.Info(); err == nil {
				n += i.Size()
			}
		}
		return nil
	})
	return n
}

// Projects lists the folders in the projects folder.
func (s *Stack) Projects() []string {
	entries, _ := os.ReadDir(s.Settings().Projects)
	var out []string
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out
}
