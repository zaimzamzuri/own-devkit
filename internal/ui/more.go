package ui

// Presets, stack files, your own builds and PHP's extensions.

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
	"github.com/zaimzamzuri/own-devkit/internal/stack"
)

func (s *Server) moreRoutes(api func(string, func(*http.Request) (any, error))) {
	api("GET /api/presets", s.presets)
	api("POST /api/presets", s.applyPreset)
	api("GET /api/stackfile", s.exportStack)
	api("POST /api/stackfile", s.loadStack)
	api("POST /api/local", s.addLocal)
	api("GET /api/php/{version}/extensions", s.extensions)
	api("POST /api/php/extension", s.setExtension)
}

type presetView struct {
	catalog.Preset
	Ready bool `json:"ready"` // everything in it is installed
}

func (s *Server) presets(r *http.Request) (any, error) {
	var out []presetView
	for _, p := range catalog.Presets {
		ready := true
		for _, pt := range p.Tools {
			if s.stack.Match(pt.Name, pt.Line) == "" {
				ready = false
			}
		}
		out = append(out, presetView{Preset: p, Ready: ready})
	}
	return out, nil
}

// want is one tool and version to set up for a preset or a stack file.
type want struct {
	tool    catalog.Tool
	version string // a line such as 8.4, or an exact version
	use     bool   // make it the version in use
}

// setUp installs what's missing, then starts the services, one by one,
// reporting each step on the job.
func (s *Server) setUp(j *job, progress stack.Progress, wants []want, start []string) error {
	ctx := context.Background()
	for _, w := range wants {
		v := s.stack.Match(w.tool.Name, w.version)
		if v == "" {
			b, err := w.tool.Find(w.version)
			if err != nil {
				return err
			}
			s.mu.Lock()
			j.Step, j.Done, j.Total = "Installing "+w.tool.Title+" "+b.Version, 0, 0
			s.mu.Unlock()
			if b, err = s.stack.Install(ctx, w.tool, b, progress); err != nil {
				return fmt.Errorf("%s: %w", w.tool.Title, err)
			}
			v = b.Version
		}
		if w.use && s.stack.Active(w.tool.Name) != v {
			if err := s.stack.Switch(ctx, w.tool, v); err != nil {
				return err
			}
		}
	}
	var problems []string
	for _, name := range start {
		t, _ := catalog.Get(name)
		s.stack.Update(func(st *stack.Settings) { st.Autostart[name] = true })
		if s.stack.State(t).Running {
			continue
		}
		s.mu.Lock()
		j.Step, j.Done, j.Total = "Starting "+t.Title, 0, 0
		s.mu.Unlock()
		if err := s.stack.Start(ctx, t); err != nil {
			problems = append(problems, t.Title+": "+err.Error())
		}
	}
	if len(problems) > 0 {
		return fmt.Errorf("everything is installed, but %s", problems[0])
	}
	return nil
}

func (s *Server) applyPreset(r *http.Request) (any, error) {
	var a struct{ ID string }
	if err := decode(r, &a); err != nil {
		return nil, err
	}
	p, ok := catalog.GetPreset(a.ID)
	if !ok {
		return nil, errors.New("no such stack")
	}
	var wants []want
	for _, pt := range p.Tools {
		t, err := catalog.Get(pt.Name)
		if err != nil {
			return nil, err
		}
		wants = append(wants, want{tool: t, version: pt.Line})
	}
	return s.startJob("stack", "Setting up "+p.Title, func(j *job, progress stack.Progress) error {
		return s.setUp(j, progress, wants, p.Start)
	})
}

func (s *Server) exportStack(r *http.Request) (any, error) { return s.stack.Export(), nil }

func (s *Server) loadStack(r *http.Request) (any, error) {
	var a struct {
		Content string `json:"content"`
	}
	if err := decode(r, &a); err != nil {
		return nil, err
	}
	f, err := stack.ParseStackFile([]byte(a.Content))
	if err != nil {
		return nil, err
	}
	var wants []want
	for name, v := range f.Tools {
		t, _ := catalog.Get(name)
		wants = append(wants, want{tool: t, version: v, use: true})
	}
	return s.startJob("stack", "Setting up the stack from the file", func(j *job, progress stack.Progress) error {
		return s.setUp(j, progress, wants, f.Services)
	})
}

func (s *Server) addLocal(r *http.Request) (any, error) {
	var a struct{ Tool, Version, Path string }
	if err := decode(r, &a); err != nil {
		return nil, err
	}
	t, err := catalog.Get(a.Tool)
	if err != nil {
		return nil, err
	}
	return s.startJob(t.Name, "Adding your "+t.Title+" "+a.Version, func(j *job, _ stack.Progress) error {
		return s.stack.AddLocal(t, a.Version, a.Path)
	})
}

func (s *Server) extensions(r *http.Request) (any, error) {
	return s.stack.Extensions(r.PathValue("version"))
}

func (s *Server) setExtension(r *http.Request) (any, error) {
	var a struct {
		Version, Name string
		On            bool
	}
	if err := decode(r, &a); err != nil {
		return nil, err
	}
	if s.stack.Match("php", a.Version) != a.Version {
		return nil, errors.New("that PHP isn't installed")
	}
	return nil, s.stack.SetExtension(a.Version, a.Name, a.On)
}
