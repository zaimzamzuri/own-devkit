package stack

// Staging copies on a Project OWN server (v0.25.0 and newer), from the
// Publish tab: make one of a project's site, publish a branch to it, and
// push it to the live site when it's right (the server takes a safety
// snapshot of the live site first).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// SiteStaging is what a panel says of a site and staging: the live site of
// a copy, or whether a live site can have one.
type SiteStaging struct {
	Of *struct {
		ID     string `json:"id"`
		Domain string `json:"domain"`
	} `json:"of,omitempty"`
	CanCopy bool `json:"canCopy,omitempty"`
}

// siteStaging asks the panel about one site.
func siteStaging(ctx context.Context, srv PublishServer, site string) (SiteStaging, error) {
	var x struct {
		Staging SiteStaging `json:"staging"`
	}
	err := panelCall(ctx, srv, http.MethodGet, "/api/sites/"+url.PathEscape(site), nil, &x)
	return x.Staging, err
}

// stagingBranch points a staging copy's deploys at the branch this project
// is on: a copy is where a branch is tried before it reaches the live site.
func stagingBranch(ctx context.Context, srv PublishServer, site string, d DeployState, branch string) error {
	shared := d.Shared
	if shared == nil {
		shared = []string{}
	}
	return panelCall(ctx, srv, http.MethodPut, "/api/sites/"+url.PathEscape(site)+"/deploy",
		map[string]any{"repo": d.Repo, "branch": branch, "webDir": d.WebDir, "build": d.Build, "shared": shared, "auto": false}, nil)
}

// MadeStaging is a staging copy made from the Publish tab.
type MadeStaging struct {
	Site   string `json:"site"`
	Domain string `json:"domain"`
	Linked bool   `json:"linked"`
	// a private repository needs the copy's own deploy key added first
	PublicKey string `json:"publicKey,omitempty"`
	KeyURL    string `json:"keyUrl,omitempty"`
}

// MakeStaging makes a staging copy of the site a project publishes to; with
// link, the project then publishes to the copy.
func (s *Stack) MakeStaging(ctx context.Context, name, domain string, link bool, step func(string)) (MadeStaging, error) {
	var out MadeStaging
	l, ok := s.Settings().Publish[name]
	if !ok {
		return out, errors.New("pick the site this project publishes to first")
	}
	srv, ok := s.ServerFor(l.Server)
	if !ok {
		return out, errors.New("connect " + l.Server + " again (Settings, Project OWN servers)")
	}
	domain = strings.ToLower(strings.TrimSpace(domain))
	step("Making a staging copy of " + l.Domain + " (its files and databases)")
	var made struct {
		Job    string `json:"job"`
		SiteID string `json:"siteId"`
	}
	if err := panelCall(ctx, srv, http.MethodPost, "/api/sites/"+url.PathEscape(l.Site)+"/staging", map[string]string{"domain": domain}, &made); err != nil {
		if strings.Contains(err.Error(), "older than this") || strings.Contains(err.Error(), "404") {
			return out, errors.New("staging copies need Project OWN v0.25.0 or newer on the server: update it first")
		}
		return out, err
	}
	result, err := waitPanelJob(ctx, srv, made.Job, step)
	if err != nil {
		return out, fmt.Errorf("the server couldn't make the copy: %w", err)
	}
	var r struct {
		SiteID string `json:"siteId"`
		Domain string `json:"domain"`
	}
	json.Unmarshal(result, &r)
	out.Site, out.Domain = firstNonEmpty(r.SiteID, made.SiteID), firstNonEmpty(r.Domain, domain)
	// the copy has a deploy key of its own (keys aren't copied): a private
	// repository has to be given it before the copy can deploy
	var dk struct {
		Repo      string `json:"repo"`
		PublicKey string `json:"publicKey"`
	}
	if panelCall(ctx, srv, http.MethodGet, "/api/sites/"+url.PathEscape(out.Site)+"/deploy", nil, &dk) == nil && dk.Repo != "" && !strings.HasPrefix(dk.Repo, "https://") {
		out.PublicKey = dk.PublicKey
		_, out.KeyURL = sshRepo(dk.Repo)
	}
	if link {
		if err := s.Update(func(st *Settings) {
			st.Publish[name] = PublishLink{Server: l.Server, Site: out.Site, Domain: out.Domain}
		}); err != nil {
			return out, err
		}
		out.Linked = true
	}
	return out, nil
}

// PushStaging pushes the staging copy a project publishes to onto its live
// site: its files, its databases, or both.
func (s *Stack) PushStaging(ctx context.Context, name string, files, database bool, step func(string)) (string, error) {
	l, ok := s.Settings().Publish[name]
	if !ok {
		return "", errors.New("pick the site this project publishes to first")
	}
	srv, ok := s.ServerFor(l.Server)
	if !ok {
		return "", errors.New("connect " + l.Server + " again (Settings, Project OWN servers)")
	}
	st, err := siteStaging(ctx, srv, l.Site)
	if err != nil {
		return "", err
	}
	if st.Of == nil {
		return "", errors.New(l.Domain + " isn't a staging copy")
	}
	step("Pushing " + l.Domain + " to " + st.Of.Domain + " (the server keeps a safety snapshot of it first)")
	var started struct {
		Job string `json:"job"`
	}
	if err := panelCall(ctx, srv, http.MethodPost, "/api/sites/"+url.PathEscape(l.Site)+"/staging/push",
		map[string]bool{"files": files, "database": database}, &started); err != nil {
		return "", err
	}
	if _, err := waitPanelJob(ctx, srv, started.Job, step); err != nil {
		return "", err
	}
	// the live site still deploys its own branch: its next deploy would
	// undo the push unless the copy's branch is merged into it
	merge := ""
	if cd, err := Deploy(ctx, srv, l.Site); err == nil && cd.Connected {
		if ld, err := Deploy(ctx, srv, st.Of.ID); err == nil && ld.Connected && ld.Branch != "" && cd.Branch != "" && ld.Branch != cd.Branch {
			merge = " Merge " + cd.Branch + " into " + ld.Branch + ": " + st.Of.Domain + " deploys " + ld.Branch + ", so its next deploy would otherwise go back to it."
		}
	}
	what := "files and databases"
	if !database {
		what = "files"
	} else if !files {
		what = "databases"
	}
	return st.Of.Domain + " now has " + l.Domain + "'s " + what + ". The server kept a safety snapshot of it first." + merge, nil
}
