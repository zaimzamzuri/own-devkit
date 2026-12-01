package ui

// Making a project's site on a Project OWN server, and moving its database
// to and from it.

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/zaimzamzuri/own-devkit/internal/stack"
)

func (s *Server) publishSiteRoutes(api func(string, func(*http.Request) (any, error))) {
	api("GET /api/publish/plan", s.publishPlan)
	api("POST /api/publish/make", s.publishMake)
	api("GET /api/publish/{name}/database", s.publishDatabase)
	api("POST /api/publish/database", s.publishDatabaseRun)
	api("POST /api/publish/staging", s.publishStaging)
	api("POST /api/publish/staging/push", s.publishStagingPush)
}

// publishStaging makes a staging copy of a project's site, and links the
// project to it when asked.
func (s *Server) publishStaging(r *http.Request) (any, error) {
	var a struct {
		Project, Domain string
		Link            bool
	}
	if err := decode(r, &a); err != nil {
		return nil, err
	}
	in, err := s.info(a.Project)
	if err != nil {
		return nil, err
	}
	return s.startJob("publish:"+in.Name, "Making a staging copy for "+in.Name, func(j *job, _ stack.Progress) error {
		made, err := s.stack.MakeStaging(context.Background(), in.Name, a.Domain, a.Link, func(t string) {
			s.mu.Lock()
			j.Step = t
			s.mu.Unlock()
		})
		s.mu.Lock()
		j.Result = made
		s.mu.Unlock()
		return err
	})
}

// publishStagingPush pushes the staging copy a project publishes to onto
// its live site.
func (s *Server) publishStagingPush(r *http.Request) (any, error) {
	var a struct {
		Project         string
		Files, Database bool
	}
	if err := decode(r, &a); err != nil {
		return nil, err
	}
	in, err := s.info(a.Project)
	if err != nil {
		return nil, err
	}
	if !a.Files && !a.Database {
		return nil, errors.New("choose what to push: its files, its databases, or both")
	}
	return s.startJob("publish:"+in.Name, "Pushing "+in.Name+"'s staging copy to the live site", func(j *job, _ stack.Progress) error {
		note, err := s.stack.PushStaging(context.Background(), in.Name, a.Files, a.Database, func(t string) {
			s.mu.Lock()
			j.Step = t
			s.mu.Unlock()
		})
		s.mu.Lock()
		j.Result = map[string]string{"note": note}
		s.mu.Unlock()
		return err
	})
}

// publishPlan is the site a project would get on a server.
func (s *Server) publishPlan(r *http.Request) (any, error) {
	in, err := s.info(r.URL.Query().Get("project"))
	if err != nil {
		return nil, err
	}
	srv, ok := s.stack.ServerFor(r.URL.Query().Get("server"))
	if !ok {
		return nil, errors.New("connect that server first")
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	return s.stack.PlanSite(ctx, in, srv)
}

// publishMake makes the site, links the project and publishes it.
func (s *Server) publishMake(r *http.Request) (any, error) {
	var a struct{ Project, Server, Domain string }
	if err := decode(r, &a); err != nil {
		return nil, err
	}
	in, err := s.info(a.Project)
	if err != nil {
		return nil, err
	}
	if a.Domain == "" {
		return nil, errors.New("give the site's domain, such as shop.example.com")
	}
	return s.startJob("publish:"+in.Name, "Making "+a.Domain+" for "+in.Name, func(j *job, _ stack.Progress) error {
		made, err := s.stack.MakeSite(context.Background(), in.Name, a.Server, a.Domain, func(t string) {
			s.mu.Lock()
			j.Step = t
			s.mu.Unlock()
		})
		s.mu.Lock()
		j.Result = made
		s.mu.Unlock()
		return err
	})
}

// publishDatabase says whether a project's database can be synced.
func (s *Server) publishDatabase(r *http.Request) (any, error) {
	in, err := s.info(r.PathValue("name"))
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	d, _, _, err := s.stack.DatabaseSync(ctx, in.Name)
	return d, err
}

// publishDatabaseRun pulls the site's database here, or pushes this one
// there.
func (s *Server) publishDatabaseRun(r *http.Request) (any, error) {
	var a struct{ Project, Direction string }
	if err := decode(r, &a); err != nil {
		return nil, err
	}
	in, err := s.info(a.Project)
	if err != nil {
		return nil, err
	}
	run := s.stack.PullDatabase
	title := "Pulling the database of " + in.Name
	switch a.Direction {
	case "pull":
	case "push":
		run, title = s.stack.PushDatabase, "Pushing the database of "+in.Name
	default:
		return nil, errors.New("pull or push")
	}
	return s.startJob("publish:"+in.Name, title, func(j *job, _ stack.Progress) error {
		note, err := run(context.Background(), in.Name, func(t string) {
			s.mu.Lock()
			j.Step = t
			s.mu.Unlock()
		})
		s.mu.Lock()
		j.Result = map[string]string{"note": note}
		s.mu.Unlock()
		return err
	})
}
