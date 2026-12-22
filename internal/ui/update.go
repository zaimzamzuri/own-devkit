package ui

// Keeping OWN DevKit itself up to date: a look at GitHub once a day (unless
// turned off), a banner when there's a newer release, and the update
// itself, which swaps the program files and starts the new one.

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
	"github.com/zaimzamzuri/own-devkit/internal/stack"
	"github.com/zaimzamzuri/own-devkit/internal/update"
)

// Restart starts the updated program and ends this one; the app sets it.
// Without it (a test), an update is installed and the next start uses it.
var Restart func()

type updateState struct {
	mu      sync.Mutex
	latest  *update.Release
	checked time.Time
	err     string
	soon    string // a release that's out, while its zip for this system isn't yet
	// the signed tool list (newer tool versions between releases)
	toolsChecked time.Time
	toolsErr     string
}

// updatedBy is the command that updates OWN DevKit when a package manager
// installed it: Scoop keeps the program in scoop\apps\own-devkit\VERSION,
// winget in WinGet\Packages\zaimzamzuri.OWNDevKit_... (run through a link in
// WinGet\Links). Swapping the files itself would leave the package manager
// out of step, so it says how to update instead. "" otherwise.
func updatedBy() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return updatedByPath(exe)
}

func updatedByPath(exe string) string {
	paths := []string{exe}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		paths = append(paths, real)
	}
	for _, p := range paths {
		p = strings.ToLower(strings.ReplaceAll(p, `\`, "/"))
		switch {
		case strings.Contains(p, "/scoop/apps/own-devkit/"):
			return "scoop update own-devkit"
		case strings.Contains(p, "/microsoft/winget/packages/zaimzamzuri.owndevkit_"), strings.Contains(p, "/microsoft/winget/links/"):
			return "winget upgrade zaimzamzuri.OWNDevKit"
		}
	}
	return ""
}

func (s *Server) updateView() map[string]any {
	s.upd.mu.Lock()
	defer s.upd.mu.Unlock()
	v := map[string]any{"dev": update.Dev(s.version), "auto": !s.stack.Settings().NoUpdateCheck}
	if by := updatedBy(); by != "" {
		v["via"] = by
	}
	if !s.upd.checked.IsZero() {
		v["checked"] = s.upd.checked.UTC().Format(time.RFC3339)
	}
	if s.upd.err != "" {
		v["error"] = s.upd.err
	}
	if s.upd.soon != "" {
		v["soon"] = s.upd.soon
	}
	if s.upd.latest != nil && update.Newer(s.version, s.upd.latest.Tag) {
		v["available"] = s.upd.latest
	}
	tools := map[string]any{"date": catalog.All().Generated, "updated": catalog.Updated(), "signing": catalog.Signing()}
	if !s.upd.toolsChecked.IsZero() {
		tools["checked"] = s.upd.toolsChecked.UTC().Format(time.RFC3339)
	}
	if s.upd.toolsErr != "" {
		tools["error"] = s.upd.toolsErr
	}
	v["tools"] = tools
	return v
}

// refreshTools fetches the signed tool list and, if it checks out and is
// newer than the one in use, takes its newer tool versions and keeps it.
func (s *Server) refreshTools(ctx context.Context) {
	if !catalog.Signing() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	data, sig, err := update.FetchCatalog(ctx)
	if err == nil {
		err = s.stack.KeepCatalog(data, sig)
	}
	if errors.Is(err, catalog.ErrNotNewer) || errors.Is(err, update.ErrNoCatalog) {
		err = nil
	}
	s.upd.mu.Lock()
	defer s.upd.mu.Unlock()
	s.upd.toolsChecked, s.upd.toolsErr = time.Now(), ""
	if err != nil {
		s.upd.toolsErr = err.Error()
	}
}

// toolsCheck looks for newer tool versions now.
func (s *Server) toolsCheck(r *http.Request) (any, error) {
	s.refreshTools(r.Context())
	return s.updateView(), nil
}

func (s *Server) checkNow(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	rel, err := update.Latest(ctx)
	s.upd.mu.Lock()
	defer s.upd.mu.Unlock()
	s.upd.checked, s.upd.soon = time.Now(), ""
	var soon update.NotYet
	if errors.As(err, &soon) {
		s.upd.err, s.upd.latest = "", nil
		if update.Newer(s.version, string(soon)) {
			s.upd.soon = soon.Error()
		}
		return
	}
	if err != nil {
		s.upd.err = err.Error()
		return
	}
	s.upd.err, s.upd.latest = "", &rel
}

// updateLoop looks once soon after the start, then once a day: for newer
// tool versions, and (in a release, not a development build) for a newer
// OWN DevKit.
func (s *Server) updateLoop(ctx context.Context) {
	wait := 20 * time.Second
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		wait = 24 * time.Hour
		if s.stack.Settings().NoUpdateCheck {
			continue
		}
		s.refreshTools(ctx)
		if !update.Dev(s.version) {
			s.checkNow(ctx)
		}
	}
}

func (s *Server) updateCheck(r *http.Request) (any, error) {
	if update.Dev(s.version) {
		return nil, errors.New("this is a development build, which doesn't update itself")
	}
	s.checkNow(r.Context())
	return s.updateView(), nil
}

// updateInstall downloads the latest release, checks it against its
// SHA-256 list, puts it in place of this program and restarts.
func (s *Server) updateInstall(r *http.Request) (any, error) {
	if update.Dev(s.version) {
		return nil, errors.New("this is a development build, which doesn't update itself")
	}
	s.upd.mu.Lock()
	rel := s.upd.latest
	s.upd.mu.Unlock()
	if rel == nil || !update.Newer(s.version, rel.Tag) {
		return nil, errors.New("there's no newer OWN DevKit: check first")
	}
	if by := updatedBy(); by != "" {
		return nil, errors.New("OWN DevKit came through a package manager: update it with " + by + ", in a terminal")
	}
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	home, err := update.Home(exe)
	if err != nil {
		return nil, err
	}
	return s.startJob("own-devkit", "Updating OWN DevKit to "+rel.Version, func(j *job, progress stack.Progress) error {
		j.Step = "Downloading OWN DevKit " + rel.Version + " from GitHub"
		dir, err := update.Fetch(context.Background(), *rel, filepath.Join(s.stack.Root, "downloads"), s.stack.Download, progress)
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		j.Step = "Putting it in place"
		if err := update.Swap(dir, home); err != nil {
			return err
		}
		// own.exe on PATH (bin\own.exe) is refreshed by the new program.
		j.Step = "Restarting"
		if Restart != nil {
			go func() {
				time.Sleep(1500 * time.Millisecond) // let the window hear it's done
				Restart()
			}()
		}
		return nil
	})
}

// releaseURL is a release's page, only ever on GitHub.
func releaseURL(u string) bool {
	return strings.HasPrefix(u, "https://github.com/"+update.Repo+"/releases/")
}
