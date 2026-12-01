package ui

// HTTPS for projects, and the database browsers, in the window.

import (
	"context"
	"net/http"
	"time"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
)

func (s *Server) httpsRoutes(api func(string, func(*http.Request) (any, error))) {
	api("POST /api/https", s.setHTTPS)
	api("POST /api/https/trust", s.trustHTTPS)
	api("POST /api/dbtool", s.openDBTool)
}

// httpsView is what the Settings page shows about HTTPS.
func (s *Server) httpsView() map[string]any {
	set := s.stack.Settings()
	port := set.HTTPSPort
	if port == 0 {
		port = 443
	}
	out := map[string]any{"on": set.HTTPS, "port": port}
	if ca, ok := s.stack.LocalCAState(); ok {
		out["ca"] = ca
	}
	return out
}

// restartWeb restarts the web server, if it runs, so it picks a change up;
// with HTTPS on, it waits for the authority the web server makes.
func (s *Server) restartWeb(ctx context.Context) error {
	t, err := catalog.Get("caddy")
	if err != nil || !s.stack.State(t).Running {
		return nil
	}
	if err := s.stack.RefreshWeb(ctx); err != nil {
		return err
	}
	if s.stack.HTTPSPort() > 0 {
		for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
			if _, ok := s.stack.LocalCAState(); ok {
				break
			}
		}
	}
	return nil
}

func (s *Server) setHTTPS(r *http.Request) (any, error) {
	var a struct {
		On   bool `json:"on"`
		Port int  `json:"port"`
	}
	if err := decode(r, &a); err != nil {
		return nil, err
	}
	if err := s.stack.SetHTTPS(a.On, a.Port); err != nil {
		return nil, err
	}
	err := s.restartWeb(r.Context()) // first: the view shows what it made
	return s.httpsView(), err
}

// trustHTTPS has this Windows user trust the web server's authority, or
// stop: Windows asks the person, so this waits for their answer.
func (s *Server) trustHTTPS(r *http.Request) (any, error) {
	var a struct {
		On bool `json:"on"`
	}
	if err := decode(r, &a); err != nil {
		return nil, err
	}
	if _, ok := s.stack.LocalCAState(); !ok && a.On {
		// no authority yet: the web server makes it when it starts with HTTPS on
		if t, err := catalog.Get("caddy"); err == nil && !s.stack.State(t).Running {
			if err := s.stack.RefreshWeb(r.Context()); err != nil {
				return nil, err
			}
		}
		if err := s.restartWeb(r.Context()); err != nil {
			return nil, err
		}
	}
	var err error
	if a.On {
		err = s.stack.TrustLocalCA()
	} else {
		err = s.stack.UntrustLocalCA()
	}
	return s.httpsView(), err
}

// openDBTool opens a database browser on the kit's databases (one of a
// project's, when it says which), starting what it needs first.
func (s *Server) openDBTool(r *http.Request) (any, error) {
	var a struct {
		Tool     string `json:"tool"`
		DBTool   string `json:"dbTool"`
		Database string `json:"database"`
		NoOpen   bool   `json:"noOpen"` // only get it ready, and say where
	}
	if err := decode(r, &a); err != nil {
		return nil, err
	}
	u, err := s.stack.ReadyDBTool(r.Context(), a.Tool, a.DBTool, a.Database)
	if err != nil || a.NoOpen {
		return map[string]string{"url": u}, err
	}
	return map[string]string{"url": u}, openPath(u)
}
