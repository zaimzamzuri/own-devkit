package stack

// Copies of Project OWN servers' backups, kept on this PC (or a drive or a
// NAS share it can reach): OWN DevKit asks each server for its backup
// stores and fetches the files it doesn't have yet. The PC asks and the
// server answers, so it works behind a home router, and the server holds
// no key to the copy, so a break-in there can't reach it. The files are
// restic's, encrypted as they were: the server's recovery kit opens them.
// Each one is named after the SHA-256 of its contents (but config), which
// is checked; a file the server no longer has (its keep rule removed it)
// stays here for KeepDays more.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/zaimzamzuri/own-devkit/internal/files"
)

// ServerCopy is a copy of one server's backups.
type ServerCopy struct {
	Server   string    `json:"server"`             // the panel's address (one of Settings.Servers)
	Dest     string    `json:"dest"`               // the folder the copy goes in
	KeepDays int       `json:"keepDays,omitempty"` // how long files the server removed stay (0: 30)
	Every    int       `json:"every,omitempty"`    // minutes between copies (0: 360)
	Last     time.Time `json:"last,omitempty"`
	Error    string    `json:"error,omitempty"`
	Stores   int       `json:"stores,omitempty"` // sites and apps in the copy
	Bytes    int64     `json:"bytes,omitempty"`  // its size
}

func (c ServerCopy) Keep() time.Duration {
	if c.KeepDays <= 0 {
		return 30 * 24 * time.Hour
	}
	return time.Duration(c.KeepDays) * 24 * time.Hour
}

func (c ServerCopy) Interval() time.Duration {
	if c.Every <= 0 {
		return 6 * time.Hour
	}
	return time.Duration(c.Every) * time.Minute
}

// Folder is where this server's copy is, inside Dest.
func (c ServerCopy) Folder() string {
	host := c.Server
	if u, err := url.Parse(c.Server); err == nil && u.Host != "" {
		host = u.Host
	}
	return filepath.Join(c.Dest, "Project OWN "+strings.NewReplacer(":", "-", "/", "-", "\\", "-").Replace(host))
}

var (
	copyIDRe   = regexp.MustCompile(`^[a-z0-9]{12}$`)
	copyPathRe = regexp.MustCompile(`^(config|(keys|index|snapshots)/[0-9a-f]{64}|data/[0-9a-f]{2}/[0-9a-f]{64})$`)
)

// copyState is what a copy remembers between runs: the stores' names, and
// since when each file the server no longer has has been gone.
type copyState struct {
	Labels map[string]string               `json:"labels"`
	Gone   map[string]map[string]time.Time `json:"gone"` // store → path → since
}

// CopyResult is what a copy run did.
type CopyResult struct {
	Stores  int   `json:"stores"`
	Fetched int   `json:"fetched"` // files fetched
	Bytes   int64 `json:"bytes"`   // the copy's size
	Removed int   `json:"removed"` // files gone from the server long enough
}

// AddServerCopy keeps a copy of a server's backups in dest.
func (s *Stack) AddServerCopy(server, dest string, keepDays, every int) error {
	if _, ok := s.ServerFor(server); !ok {
		return errors.New("connect that server first (Settings, Project OWN servers)")
	}
	dest = strings.TrimSpace(dest)
	if dest == "" || !filepath.IsAbs(dest) {
		return errors.New("choose a folder for the copy, such as " + ExamplePath("Server backups"))
	}
	if keepDays < 0 || keepDays > 3650 || every < 0 || every > 7*24*60 {
		return errors.New("that schedule isn't right")
	}
	return s.Update(func(st *Settings) {
		out := []ServerCopy{{Server: server, Dest: dest, KeepDays: keepDays, Every: every}}
		for _, c := range st.ServerCopies {
			if c.Server != server {
				out = append(out, c)
			}
		}
		st.ServerCopies = out
	})
}

// RemoveServerCopy stops copying a server's backups (what's there stays).
func (s *Stack) RemoveServerCopy(server string) error {
	return s.Update(func(st *Settings) {
		out := []ServerCopy{}
		for _, c := range st.ServerCopies {
			if c.Server != server {
				out = append(out, c)
			}
		}
		st.ServerCopies = out
	})
}

func (s *Stack) serverCopy(server string) (ServerCopy, bool) {
	for _, c := range s.Settings().ServerCopies {
		if c.Server == server {
			return c, true
		}
	}
	return ServerCopy{}, false
}

// CopyServerBackups brings a server's copy up to date.
func (s *Stack) CopyServerBackups(ctx context.Context, server string, step func(string), progress Progress) (CopyResult, error) {
	var res CopyResult
	c, ok := s.serverCopy(server)
	if !ok {
		return res, errors.New("there's no copy of that server's backups")
	}
	srv, ok := s.ServerFor(server)
	if !ok {
		return res, errors.New("connect " + server + " again (Settings, Project OWN servers)")
	}
	res, err := copyServer(ctx, srv, c, step, progress)
	s.Update(func(st *Settings) {
		for i := range st.ServerCopies {
			if st.ServerCopies[i].Server == server {
				st.ServerCopies[i].Last, st.ServerCopies[i].Error = time.Now(), ""
				if err != nil {
					st.ServerCopies[i].Error = err.Error()
				} else {
					st.ServerCopies[i].Stores, st.ServerCopies[i].Bytes = res.Stores, res.Bytes
				}
			}
		}
	})
	return res, err
}

func copyServer(ctx context.Context, srv PublishServer, c ServerCopy, step func(string), progress Progress) (CopyResult, error) {
	var res CopyResult
	var list struct {
		Server string `json:"server"`
		Stores []struct {
			ID    string `json:"id"`
			Label string `json:"label"`
			Kind  string `json:"kind"`
		} `json:"stores"`
	}
	if err := panelCall(ctx, srv, http.MethodGet, "/api/mirror", nil, &list); err != nil {
		if strings.Contains(err.Error(), "404") {
			return res, errors.New("copies of backups need Project OWN v0.29.0 or newer on the server: update it first")
		}
		return res, err
	}
	base := c.Folder()
	if err := os.MkdirAll(base, 0o755); err != nil {
		return res, err
	}
	state := copyState{Labels: map[string]string{}, Gone: map[string]map[string]time.Time{}}
	statePath := filepath.Join(base, ".own-copy.json")
	if b, err := os.ReadFile(statePath); err == nil {
		json.Unmarshal(b, &state)
		if state.Labels == nil {
			state.Labels = map[string]string{}
		}
		if state.Gone == nil {
			state.Gone = map[string]map[string]time.Time{}
		}
	}
	defer func() {
		b, _ := json.MarshalIndent(state, "", "  ")
		os.WriteFile(statePath, b, 0o644)
	}()
	writeCopyReadme(base, srv.URL)
	for _, st := range list.Stores {
		if !copyIDRe.MatchString(st.ID) {
			continue
		}
		state.Labels[st.ID] = st.Label
		step(fmt.Sprintf("Copying the backups of %s", st.Label))
		var files struct {
			Files []struct {
				Path string `json:"path"`
				Size int64  `json:"size"`
			} `json:"files"`
		}
		if err := panelCall(ctx, srv, http.MethodGet, "/api/mirror/"+st.ID+"/files", nil, &files); err != nil {
			return res, fmt.Errorf("%s: %w", st.Label, err)
		}
		dir := filepath.Join(base, st.ID)
		have := map[string]bool{}
		var total, done int64
		for _, f := range files.Files {
			total += f.Size
		}
		for _, f := range files.Files {
			if !copyPathRe.MatchString(f.Path) {
				continue
			}
			have[f.Path] = true
			local := filepath.Join(dir, filepath.FromSlash(f.Path))
			if info, err := os.Stat(local); err == nil && info.Size() == f.Size {
				done += f.Size
				continue
			}
			if err := fetchCopyFile(ctx, srv, st.ID, f.Path, local, f.Size); err != nil {
				return res, fmt.Errorf("%s: %w", st.Label, err)
			}
			res.Fetched++
			done += f.Size
			if progress != nil {
				progress(done, total)
			}
		}
		// files the server no longer has: kept a while, then let go
		gone := state.Gone[st.ID]
		if gone == nil {
			gone = map[string]time.Time{}
		}
		for p := range gone {
			if have[p] {
				delete(gone, p) // back again
			}
		}
		filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
			if err != nil || !d.Type().IsRegular() {
				return nil
			}
			rel, _ := filepath.Rel(dir, p)
			rel = filepath.ToSlash(rel)
			if !copyPathRe.MatchString(rel) || have[rel] {
				return nil
			}
			since, ok := gone[rel]
			if !ok {
				gone[rel] = time.Now()
			} else if time.Since(since) > c.Keep() {
				if os.Remove(p) == nil {
					delete(gone, rel)
					res.Removed++
				}
			}
			return nil
		})
		state.Gone[st.ID] = gone
		res.Stores++
	}
	res.Bytes = folderSize(base)
	return res, nil
}

// fetchCopyFile fetches one file of a backup store, carrying on from a
// part fetched before, and checks it against its name.
func fetchCopyFile(ctx context.Context, srv PublishServer, store, rel, local string, size int64) error {
	if err := os.MkdirAll(filepath.Dir(local), 0o755); err != nil {
		return err
	}
	part := local + ".part"
	for try := 0; try < 3; try++ {
		var from int64
		if info, err := os.Stat(part); err == nil && info.Size() < size {
			from = info.Size()
		} else {
			os.Remove(part)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/api/mirror/"+store+"/file?path="+url.QueryEscape(rel), nil)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+srv.Token)
		req.Header.Set("User-Agent", "OWN-DevKit")
		if from > 0 {
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-", from))
		}
		resp, err := panelClientTimeout(srv.Pin, 2*time.Hour).Do(req)
		if err != nil {
			continue
		}
		flags := os.O_CREATE | os.O_WRONLY | os.O_TRUNC
		if resp.StatusCode == http.StatusPartialContent && from > 0 {
			flags = os.O_CREATE | os.O_WRONLY | os.O_APPEND
		} else if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			return fmt.Errorf("the server answered %s for %s", resp.Status, rel)
		}
		f, err := os.OpenFile(part, flags, 0o644)
		if err != nil {
			resp.Body.Close()
			return err
		}
		_, err = io.Copy(f, resp.Body)
		resp.Body.Close()
		f.Close()
		if err != nil {
			continue // carry on from what arrived
		}
		if err := checkCopyFile(part, rel, size); err != nil {
			os.Remove(part)
			continue
		}
		return files.Move(part, local)
	}
	return fmt.Errorf("couldn't fetch %s in three tries", rel)
}

// checkCopyFile checks a fetched file's size and, but for config, that its
// SHA-256 is its name.
func checkCopyFile(p, rel string, size int64) error {
	f, err := os.Open(p)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return err
	}
	if n != size {
		return fmt.Errorf("%s is %d bytes, not %d", rel, n, size)
	}
	if rel != "config" && hex.EncodeToString(h.Sum(nil)) != path.Base(rel) {
		return fmt.Errorf("%s isn't what it should be", rel)
	}
	return nil
}

func folderSize(dir string) int64 {
	var n int64
	filepath.WalkDir(dir, func(_ string, d os.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			if info, err := d.Info(); err == nil {
				n += info.Size()
			}
		}
		return nil
	})
	return n
}

func writeCopyReadme(base, server string) {
	text := "A copy of the backups of the Project OWN server at " + server + ", kept by OWN DevKit.\r\n\r\n" +
		"Each folder is one site's or app's backup store (restic), encrypted as it is on the server. To open one,\r\n" +
		"you need that site's key from the server's recovery kit (Project OWN, Backups, Download the recovery kit).\r\n" +
		"OWN DevKit opens them with it: Backups, Copies of your servers' backups, Open.\r\n\r\n" +
		"To bring a site back on a new server: put its folder back at /var/backups/own/SITE-ID on a server with\r\n" +
		"Project OWN, then use Bring sites back with the recovery kit. Or look inside with restic:\r\n" +
		"  restic -r \"<this folder>" + string(os.PathSeparator) + "SITE-ID\" snapshots   (it asks for the key from the kit)\r\n\r\n" +
		".own-copy.json is what OWN DevKit remembers between copies: leave it.\r\n"
	text = strings.ReplaceAll(text, "\r\n", eol)
	p := filepath.Join(base, "README.txt")
	if cur, err := os.ReadFile(p); err != nil || string(cur) != text {
		os.WriteFile(p, []byte(text), 0o644)
	}
}
