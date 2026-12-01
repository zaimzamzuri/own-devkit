package ui

// Debugging and databases in the window: Xdebug per PHP version, VS Code
// set up to listen for it, and a .sql file loaded into a project's
// database.

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
	"github.com/zaimzamzuri/own-devkit/internal/stack"
)

func (s *Server) debugRoutes(api func(string, func(*http.Request) (any, error))) {
	api("POST /api/xdebug", s.setXdebug)
	api("POST /api/projects/vscode-debug", s.vscodeDebug)
	api("POST /api/db/import", s.importSQL)
}

// xdebugView says, for each PHP version in the kit, whether Xdebug is on.
func (s *Server) xdebugView() map[string]bool {
	out := map[string]bool{}
	for _, v := range s.stack.Installed("php") {
		out[v] = s.stack.XdebugOn(v)
	}
	return out
}

func (s *Server) setXdebug(r *http.Request) (any, error) {
	var a struct {
		Version string `json:"version"`
		On      bool   `json:"on"`
	}
	if err := decode(r, &a); err != nil {
		return nil, err
	}
	title := map[bool]string{true: "Turning Xdebug on for PHP ", false: "Turning Xdebug off for PHP "}[a.On] + a.Version
	return s.startJob("php", title, func(j *job, progress stack.Progress) error {
		ctx := context.Background()
		// PHP's workers hold the extension while they run: stop the web
		// server, change it, and start it again
		restart := s.webRunning()
		if restart {
			s.stopWeb(ctx)
		}
		err := s.stack.SetXdebug(ctx, a.Version, a.On, progress)
		if restart {
			if e := s.stack.RefreshWeb(ctx); err == nil {
				err = e
			}
		}
		return err
	})
}

func (s *Server) vscodeDebug(r *http.Request) (any, error) {
	var a struct{ Name string }
	if err := decode(r, &a); err != nil {
		return nil, err
	}
	in, err := s.info(a.Name)
	if err != nil {
		return nil, err
	}
	return s.startJob("project:"+in.Name, "Setting VS Code up to debug "+in.Name, func(j *job, _ stack.Progress) error {
		did, err := s.stack.SetUpVSCodeDebug(context.Background(), in.Dir)
		s.mu.Lock()
		j.Result = map[string]string{"did": did}
		s.mu.Unlock()
		return err
	})
}

// importSQL takes a .sql file (the request's body) and loads it into a
// project's database.
func (s *Server) importSQL(r *http.Request) (any, error) {
	in, err := s.info(r.URL.Query().Get("project"))
	if err != nil {
		return nil, err
	}
	if in.Database == "" || in.DBTool == "" {
		return nil, errors.New(in.Name + " has no database of the kit's")
	}
	dir := filepath.Join(s.stack.Root, "data", "import")
	os.MkdirAll(dir, 0o755)
	f, err := os.CreateTemp(dir, "import-*.sql")
	if err != nil {
		return nil, err
	}
	_, err = io.Copy(f, http.MaxBytesReader(nil, r.Body, 8<<30))
	f.Close()
	if err != nil {
		os.Remove(f.Name())
		return nil, err
	}
	file := f.Name()
	return s.startJob("project:"+in.Name, "Loading the .sql into "+in.Database, func(j *job, _ stack.Progress) error {
		defer os.Remove(file)
		s.mu.Lock()
		j.Step = "Loading it into " + in.Database
		s.mu.Unlock()
		return s.stack.ImportSQL(context.Background(), in.DBTool, in.Database, file)
	})
}

func (s *Server) webRunning() bool {
	t, err := catalog.Get("caddy")
	return err == nil && s.stack.State(t).Running
}

func (s *Server) stopWeb(ctx context.Context) {
	if t, err := catalog.Get("caddy"); err == nil {
		s.stack.Stop(ctx, t)
	}
}
