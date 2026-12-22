package stack

// Publish: from a project here to its site on a Project OWN (Open Web
// Node) server. The server deploys from the site's Git repository, so
// Publish pushes the commits you haven't pushed yet, then has the server
// deploy, and follows the deploy to its end. It uses an API token made in
// the panel (Settings, API tokens) that may deploy the site.
//
// A panel with a certificate from a public authority is checked as any
// HTTPS site; one with its own (self-signed) certificate is trusted the
// first time, after you've seen its fingerprint, and pinned after that.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os/exec"
	"strings"
	"time"
)

// PublishServer is a Project OWN server to publish to.
type PublishServer struct {
	URL   string `json:"url"`
	Token string `json:"token"`
	Pin   string `json:"pin,omitempty"` // its certificate's SHA-256, when it's its own
}

// PublishLink is the site a project publishes to.
type PublishLink struct {
	Server string `json:"server"` // the server's URL
	Site   string `json:"site"`   // the site's ID
	Domain string `json:"domain"`
}

// UntrustedError: the panel's certificate is its own; trust it by its
// fingerprint first.
type UntrustedError struct{ Fingerprint string }

func (e *UntrustedError) Error() string {
	return "the panel uses its own certificate (fingerprint " + e.Fingerprint + "): trust it to go on"
}

// PrettyFingerprint is a fingerprint as people read it: AB:CD:…
func PrettyFingerprint(fp string) string {
	var parts []string
	for i := 0; i+2 <= len(fp); i += 2 {
		parts = append(parts, strings.ToUpper(fp[i:i+2]))
	}
	return strings.Join(parts, ":")
}

// panelClient talks to a panel: public certificates as usual, its own
// certificate only if it matches the pin.
func panelClient(pin string) *http.Client { return panelClientTimeout(pin, 60*time.Second) }

// panelClientTimeout is panelClient for longer transfers (a database).
func panelClientTimeout(pin string, timeout time.Duration) *http.Client {
	conf := &tls.Config{InsecureSkipVerify: true, VerifyConnection: func(cs tls.ConnectionState) error {
		if len(cs.PeerCertificates) == 0 {
			return errors.New("the panel sent no certificate")
		}
		leaf := cs.PeerCertificates[0]
		pool := x509.NewCertPool()
		for _, c := range cs.PeerCertificates[1:] {
			pool.AddCert(c)
		}
		if _, err := leaf.Verify(x509.VerifyOptions{DNSName: cs.ServerName, Intermediates: pool}); err == nil {
			return nil
		}
		sum := sha256.Sum256(leaf.Raw)
		fp := hex.EncodeToString(sum[:])
		if pin != "" && strings.EqualFold(pin, fp) {
			return nil
		}
		return &UntrustedError{Fingerprint: fp}
	}}
	return &http.Client{Timeout: timeout, Transport: &http.Transport{TLSClientConfig: conf, Proxy: http.ProxyFromEnvironment}}
}

// NormalizeServer checks a panel address: https://host[:port], no path.
func NormalizeServer(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.Scheme != "https" || u.User != nil {
		return "", errors.New("give the panel's address, such as https://panel.example.com:8443")
	}
	return "https://" + u.Host, nil
}

// panelCall makes one API call to a panel.
func panelCall(ctx context.Context, srv PublishServer, method, path string, body, out any) error {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, srv.URL+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+srv.Token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "OWN-DevKit")
	resp, err := panelClient(srv.Pin).Do(req)
	if err != nil {
		var u *UntrustedError
		if errors.As(err, &u) {
			return u
		}
		return fmt.Errorf("couldn't reach the panel at %s: %w", srv.URL, err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode/100 != 2 {
		var e struct {
			Error string `json:"error"`
		}
		json.Unmarshal(b, &e)
		switch {
		case resp.StatusCode == http.StatusUnauthorized:
			return errors.New("the panel didn't accept the token: make one in the panel's Settings, API tokens, that may deploy the site")
		case e.Error != "":
			return errors.New("the panel says: " + e.Error)
		}
		return fmt.Errorf("the panel answered %s", resp.Status)
	}
	if out != nil {
		return json.Unmarshal(b, out)
	}
	return nil
}

// PanelSite is a site on a panel.
type PanelSite struct {
	ID     string `json:"id"`
	Domain string `json:"domain"`
	Kind   string `json:"kind"`
	Level  string `json:"level"`
	// a staging copy's live site, or whether this one can have a copy (v0.25.0)
	Staging *SiteStaging `json:"staging,omitempty"`
}

// PanelSites lists the sites a server's token can see.
func PanelSites(ctx context.Context, srv PublishServer) ([]PanelSite, error) {
	var sites []PanelSite
	err := panelCall(ctx, srv, http.MethodGet, "/api/sites", nil, &sites)
	return sites, err
}

// ConnectServer checks a panel and its token, and keeps them.
func (s *Stack) ConnectServer(ctx context.Context, raw, token, pin string) ([]PanelSite, error) {
	u, err := NormalizeServer(raw)
	if err != nil {
		return nil, err
	}
	token = strings.TrimSpace(token)
	if token == "" {
		return nil, errors.New("paste an API token from the panel (Settings, API tokens)")
	}
	srv := PublishServer{URL: u, Token: token, Pin: strings.ToLower(strings.ReplaceAll(pin, ":", ""))}
	sites, err := PanelSites(ctx, srv)
	if err != nil {
		return nil, err
	}
	return sites, s.Update(func(st *Settings) {
		out := []PublishServer{srv}
		for _, x := range st.Servers {
			if x.URL != u {
				out = append(out, x)
			}
		}
		st.Servers = out
	})
}

// ServerFor is a kept server.
func (s *Stack) ServerFor(u string) (PublishServer, bool) {
	for _, x := range s.Settings().Servers {
		if x.URL == u {
			return x, true
		}
	}
	return PublishServer{}, false
}

// DeployState is a site's deploy, as the panel has it.
type DeployState struct {
	Connected bool     `json:"connected"`
	Repo      string   `json:"repo,omitempty"`
	Branch    string   `json:"branch,omitempty"`
	WebDir    string   `json:"webDir,omitempty"`
	Build     string   `json:"build,omitempty"`
	Shared    []string `json:"shared,omitempty"`
	Auto      bool     `json:"auto,omitempty"`
	History   []struct {
		Started time.Time `json:"started"`
		OK      bool      `json:"ok"`
		Error   string    `json:"error,omitempty"`
		Release string    `json:"release,omitempty"`
		Commit  string    `json:"commit,omitempty"`
		Message string    `json:"message,omitempty"`
		By      string    `json:"by,omitempty"`
	} `json:"history,omitempty"`
}

// Deploy is a site's deploy state on its panel.
func Deploy(ctx context.Context, srv PublishServer, site string) (DeployState, error) {
	var d DeployState
	err := panelCall(ctx, srv, http.MethodGet, "/api/sites/"+url.PathEscape(site)+"/deploy", nil, &d)
	return d, err
}

// gitNow is a project's Git state right now (not the card's cached one).
func (s *Stack) gitNow(dir string) GitState {
	gitMu.Lock()
	delete(gitCache, dir)
	gitMu.Unlock()
	return s.Git(dir)
}

// Publish sends a project to its site: push, deploy, wait.
func (s *Stack) Publish(ctx context.Context, name string, step func(string)) (string, error) {
	link, ok := s.Settings().Publish[name]
	if !ok {
		return "", errors.New("pick the site this project publishes to first")
	}
	srv, ok := s.ServerFor(link.Server)
	if !ok {
		return "", errors.New("connect " + link.Server + " again (Settings, Project OWN servers)")
	}
	dir := s.ProjectDir(name)
	g := s.gitNow(dir)
	if !g.Repo {
		return "", errors.New("Project OWN deploys from Git: make this project a Git repository, push it, and connect that repository to the site in the panel (its Deploy tab)")
	}
	if g.Changed == 1 {
		return "", errors.New("1 change isn't committed yet: commit it, and Publish pushes it")
	}
	if g.Changed > 1 {
		return "", fmt.Errorf("%d changes aren't committed yet: commit them, and Publish pushes them", g.Changed)
	}
	step("Asking the panel about " + link.Domain)
	d, err := Deploy(ctx, srv, link.Site)
	if err != nil {
		return "", err
	}
	if !d.Connected {
		return "", errors.New("the site isn't connected to a Git repository yet: connect it in the panel (the site's Deploy tab)")
	}
	if d.Branch != "" && g.Branch != "" && d.Branch != g.Branch {
		// a staging copy is where a branch is tried: it deploys this one now
		if st, err := siteStaging(ctx, srv, link.Site); err == nil && st.Of != nil {
			if err := stagingBranch(ctx, srv, link.Site, d, g.Branch); err != nil {
				return "", err
			}
			step(link.Domain + " (a staging copy) deploys branch " + g.Branch + " now, instead of " + d.Branch)
		} else {
			return "", fmt.Errorf("the server deploys branch %s, and this project is on %s (a staging copy of the site can take any branch)", d.Branch, g.Branch)
		}
	}
	if g.Behind > 0 {
		return "", fmt.Errorf("the remote has %d commits this project doesn't: pull them first", g.Behind)
	}
	newBranch := !g.Upstream && g.Branch != ""
	if g.Ahead > 0 || newBranch {
		if newBranch {
			step("git push (the new branch " + g.Branch + ")")
		} else {
			step(fmt.Sprintf("git push (%d commits)", g.Ahead))
		}
		gitExe, err := s.git()
		if err != nil {
			return "", err
		}
		args := []string{"-C", dir, "push"}
		if newBranch {
			args = append(args, "-u", "origin", g.Branch)
		}
		cmd := exec.CommandContext(ctx, gitExe, args...)
		env, _, _ := s.Env(dir)
		cmd.Env = withEnv(env, []string{"GIT_TERMINAL_PROMPT=0"})
		hide(cmd)
		if out, err := cmd.CombinedOutput(); err != nil {
			say := gitSays(string(out))
			if gitLoginRe.MatchString(say) {
				say += ". Push once from a terminal, so Git knows your login"
			}
			return "", errors.New("git push didn't work: " + say)
		}
	}
	step("Deploying on the server")
	var started struct {
		Job string `json:"job"`
	}
	if err := panelCall(ctx, srv, http.MethodPost, "/api/sites/"+url.PathEscape(link.Site)+"/deploy", nil, &started); err != nil {
		return "", err
	}
	deadline := time.Now().Add(20 * time.Minute)
	for time.Now().Before(deadline) {
		var j struct {
			Status string `json:"status"`
			Error  string `json:"error"`
			Log    string `json:"log"`
		}
		if err := panelCall(ctx, srv, http.MethodGet, "/api/jobs/"+url.PathEscape(started.Job), nil, &j); err != nil {
			return "", err
		}
		switch j.Status {
		case "done":
			return "https://" + link.Domain, nil
		case "failed":
			return "", fmt.Errorf("the deploy failed on the server: %s", firstNonEmpty(j.Error, lastLines(j.Log, 2)))
		}
		if lines := strings.Split(strings.TrimSpace(j.Log), "\n"); len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) != "" {
			step("Server: " + clip(strings.TrimSpace(lines[len(lines)-1]), 120))
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	return "", errors.New("the deploy is taking longer than 20 minutes: see it in the panel")
}

func firstNonEmpty(a ...string) string {
	for _, x := range a {
		if strings.TrimSpace(x) != "" {
			return x
		}
	}
	return ""
}
