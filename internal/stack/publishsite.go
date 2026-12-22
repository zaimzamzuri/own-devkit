package stack

// Making a project's site on a Project OWN server, from here: the right kind
// of site on the nearest version the server has, its database when the
// project uses one, its repository connected with the build that fits its
// framework, and the files a deploy keeps (.env, wp-config.php) written for
// the server. Then the first Publish. Needs a token with the owner's access
// (making sites is for owners and admins).

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/zaimzamzuri/own-devkit/internal/project"
)

// SitePlan is the site a project gets on a server.
type SitePlan struct {
	Framework  string   `json:"framework"`            // Laravel 12, Rails 8...
	Kind       string   `json:"kind"`                 // php, static, ruby, node, python, go
	PHPVersion string   `json:"phpVersion,omitempty"` // 8.4
	Runtime    string   `json:"runtime,omitempty"`    // ruby@3.4
	Start      string   `json:"start,omitempty"`
	Database   bool     `json:"database"`
	DBEngine   string   `json:"databaseEngine,omitempty"` // mariadb or postgresql, with a database
	WebDir     string   `json:"webDir"`
	Build      string   `json:"build"`
	Shared     []string `json:"shared"`
	Files      []string `json:"files,omitempty"` // kept files OWN DevKit writes for the server
	Repo       string   `json:"repo"`
	Branch     string   `json:"branch"`
	Private    bool     `json:"private"` // the server needs the site's deploy key on the repository
	KeyURL     string   `json:"keyUrl,omitempty"`
	Notes      []string `json:"notes,omitempty"`
}

var railsBuild = "bundle config set --local without 'development test'\nbundle install\nbin/rails assets:precompile\nbin/rails db:prepare"

// PlanSite works out a project's site on a server.
func (s *Stack) PlanSite(ctx context.Context, in project.Info, srv PublishServer) (SitePlan, error) {
	var p SitePlan
	p.Framework = in.Title
	repo, branch, err := s.gitRemote(ctx, in.Dir)
	if err != nil {
		return p, err
	}
	p.Repo, p.Branch, p.Private, p.KeyURL = repo, branch, false, ""
	if https, ok := githubPublic(ctx, repo); ok {
		p.Repo = https
	} else {
		p.Repo, p.KeyURL = sshRepo(repo)
		p.Private = true
	}
	lines, err := serverLines(ctx, srv)
	if err != nil {
		return p, err
	}
	pick := func(tool, kind string) string {
		v := s.versionFor(tool, in.Dir)
		l := nearestLine(v, lines[kind])
		if l == "" {
			return ""
		}
		return kind + "@" + l
	}
	usesDB := in.DBTool == "mariadb" || in.DBTool == "mysql" || in.DBTool == "postgresql"
	switch in.Kind {
	case "laravel":
		p.Kind, p.WebDir, p.Database = "php", "public", true
		p.Build = "composer install --no-dev --optimize-autoloader\nphp artisan migrate --force"
		p.Shared, p.Files = []string{".env", "storage"}, []string{".env"}
	case "wordpress":
		p.Kind, p.Database = "php", true
		p.Shared, p.Files = []string{"wp-content/uploads", "wp-config.php"}, []string{"wp-config.php"}
		p.Notes = append(p.Notes, "The site's content is in its database: after the first deploy, Push the database (below) to bring yours along.")
	case "symfony":
		p.Kind, p.WebDir, p.Database = "php", "public", usesDB
		p.Build = "composer install --no-dev --optimize-autoloader"
		p.Shared = []string{".env.local", "var"}
		p.Notes = append(p.Notes, "Put the server's settings in .env.local (the site's Deploy tab in the panel).")
	case "php":
		p.Kind, p.Database = "php", usesDB
		if fileExists(filepath.Join(in.Dir, "public", "index.php")) {
			p.WebDir = "public"
		}
		if fileExists(filepath.Join(in.Dir, "composer.json")) {
			p.Build = "composer install --no-dev --optimize-autoloader"
		}
	case "static":
		p.Kind, p.WebDir = "static", relRoot(in)
	case "vite", "astro":
		p.Kind, p.WebDir, p.Build = "static", "dist", "npm ci\nnpm run build"
		p.Notes = append(p.Notes, "The build runs on the server with its Node.js: install Node.js there from Packages first.")
	case "rails", "sinatra", "rack":
		p.Kind, p.Runtime = "ruby", pick("ruby", "ruby")
		p.Build = "bundle config set --local without 'development test'\nbundle install"
		if in.Kind == "rails" {
			p.Build, p.Shared = railsBuild, []string{"storage"}
			p.Database = usesDB
		}
	case "next", "express", "fastify", "node", "nuxt", "sveltekit":
		p.Kind, p.Runtime = "node", pick("node", "node")
		p.Build, p.Start = "npm ci\nnpm run build --if-present", "npm start"
		switch in.Kind {
		case "nuxt":
			p.Start = "node .output/server/index.mjs"
		case "sveltekit":
			p.Start = "node build"
			p.Notes = append(p.Notes, "SvelteKit runs on a server with adapter-node.")
		}
		p.Database = usesDB
	case "django", "flask", "fastapi", "python":
		p.Kind, p.Runtime = "python", pick("python", "python")
		p.Build = "pip install -r requirements.txt"
		p.Database = usesDB
		switch in.Kind {
		case "django":
			p.Build += "\npython manage.py migrate --noinput"
			p.Start = "gunicorn " + djangoModule(in.Dir) + ".wsgi --bind 127.0.0.1:$PORT"
		case "flask":
			p.Start = "gunicorn app:app --bind 127.0.0.1:$PORT"
		case "fastapi":
			p.Start = "uvicorn main:app --host 127.0.0.1 --port $PORT"
		}
		if server := strings.Fields(p.Start + " "); len(server) > 0 && server[0] != "" && !strings.Contains(strings.ToLower(readFile(filepath.Join(in.Dir, "requirements.txt"))), server[0]) {
			p.Notes = append(p.Notes, server[0]+" runs it on the server: add it to requirements.txt.")
		}
	case "go":
		p.Kind, p.Runtime = "go", pick("go", "go")
		p.Build, p.Start = "go build -o app .", "./app"
		p.Notes = append(p.Notes, "The app listens on the port in $PORT.")
	default:
		return p, fmt.Errorf("OWN DevKit doesn't know how to run %s on a server yet: make its site in the panel, then link it here", firstNonEmpty(in.Title, "this project"))
	}
	if p.Kind == "php" {
		p.PHPVersion = nearestLine(s.versionFor("php", in.Dir), []string{"8.5", "8.4", "8.3", "8.2", "8.1"})
	}
	if p.Runtime == "" && (p.Kind == "ruby" || p.Kind == "node" || p.Kind == "python" || p.Kind == "go") {
		p.Notes = append(p.Notes, "The server's own "+p.Kind+" package runs it (no version of it matched).")
	}
	if p.Database {
		// the project's own engine, as Project OWN v0.24.0 makes either;
		// WordPress needs MariaDB
		p.DBEngine = "mariadb"
		if in.DBTool == "postgresql" && in.Kind != "wordpress" {
			p.DBEngine = "postgresql"
		}
	}
	return p, nil
}

// relRoot is a static project's served folder, inside it.
func relRoot(in project.Info) string {
	if in.Root == "" {
		return ""
	}
	if r, err := filepath.Rel(in.Dir, in.Root); err == nil && r != "." && !strings.HasPrefix(r, "..") {
		return filepath.ToSlash(r)
	}
	return ""
}

var djangoSettingsRe = regexp.MustCompile(`DJANGO_SETTINGS_MODULE['"]?\s*,\s*['"]([A-Za-z0-9_]+)\.settings['"]`)

// djangoModule is the Django project's package (where its wsgi.py is).
func djangoModule(dir string) string {
	if m := djangoSettingsRe.FindStringSubmatch(readFile(filepath.Join(dir, "manage.py"))); m != nil {
		return m[1]
	}
	return "config"
}

// nearestLine is the server's line for a local version: the same line, else
// the oldest newer one, else the newest older one.
func nearestLine(version string, lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	sorted := append([]string(nil), lines...)
	sort.Slice(sorted, func(i, j int) bool { return lineLess(sorted[i], sorted[j]) })
	for _, l := range sorted {
		if version == l || strings.HasPrefix(version, l+".") {
			return l
		}
	}
	for _, l := range sorted {
		if lineLess(version, l) {
			return l
		}
	}
	return sorted[len(sorted)-1]
}

func lineLess(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(pa) && i < len(pb); i++ {
		x, _ := strconv.Atoi(pa[i])
		y, _ := strconv.Atoi(pb[i])
		if x != y {
			return x < y
		}
	}
	return len(pa) < len(pb)
}

// serverLines are the runtime versions a server offers, by kind.
func serverLines(ctx context.Context, srv PublishServer) (map[string][]string, error) {
	var r struct {
		Kinds []struct {
			Kind  struct{ Name string } `json:"kind"`
			Lines []string              `json:"lines"`
		} `json:"kinds"`
	}
	if err := panelCall(ctx, srv, http.MethodGet, "/api/runtimes", nil, &r); err != nil {
		return nil, err
	}
	out := map[string][]string{}
	for _, k := range r.Kinds {
		out[k.Kind.Name] = k.Lines
	}
	return out, nil
}

// gitRemote is a project's repository address and branch.
func (s *Stack) gitRemote(ctx context.Context, dir string) (string, string, error) {
	gitExe, err := s.git()
	if err != nil {
		return "", "", err
	}
	run := func(args ...string) string {
		cmd := exec.CommandContext(ctx, gitExe, append([]string{"-C", dir}, args...)...)
		hide(cmd)
		out, _ := cmd.Output()
		return strings.TrimSpace(string(out))
	}
	repo := run("remote", "get-url", "origin")
	if repo == "" {
		return "", "", errors.New("Project OWN deploys from Git: push this project to a repository (GitHub, say) first, as origin")
	}
	return withoutLogin(repo), firstNonEmpty(run("branch", "--show-current"), "main"), nil
}

// withoutLogin is a repository's address without a token or a password in
// it, which is never sent anywhere. SSH's user stays: it's part of the
// address (ssh://git@git.example.com:2222/team/app.git).
func withoutLogin(repo string) string {
	u, err := url.Parse(repo)
	if err != nil || u.User == nil {
		return repo
	}
	if name := u.User.Username(); u.Scheme == "ssh" && name != "" {
		u.User = url.User(name)
	} else {
		u.User = nil
	}
	return u.String()
}

var githubRe = regexp.MustCompile(`^(?:https://github\.com/|git@github\.com:|ssh://git@github\.com/)([A-Za-z0-9_.-]+)/([A-Za-z0-9_.-]+?)(?:\.git)?/?$`)

// githubPublic says whether a repository is a public one on GitHub, and its
// https address: the server can fetch it with no key.
func githubPublic(ctx context.Context, repo string) (string, bool) {
	m := githubRe.FindStringSubmatch(repo)
	if m == nil {
		return "", false
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/repos/"+m[1]+"/"+m[2], nil)
	req.Header.Set("Accept", "application/vnd.github+json")
	c := &http.Client{Timeout: 15 * time.Second}
	resp, err := c.Do(req)
	if err != nil {
		return "", false
	}
	defer resp.Body.Close()
	var r struct {
		Private bool `json:"private"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&r) != nil || r.Private {
		return "", false
	}
	return "https://github.com/" + m[1] + "/" + m[2] + ".git", true
}

// sshRepo is the address a server fetches a private repository at, with its
// deploy key, and where to add that key when it's on GitHub.
func sshRepo(repo string) (string, string) {
	if m := githubRe.FindStringSubmatch(repo); m != nil {
		return "git@github.com:" + m[1] + "/" + m[2] + ".git", "https://github.com/" + m[1] + "/" + m[2] + "/settings/keys/new"
	}
	return repo, ""
}

// MadeSite is what making a site did.
type MadeSite struct {
	Site      string `json:"site"`
	Domain    string `json:"domain"`
	PublicKey string `json:"publicKey,omitempty"` // to add to the repository first
	KeyURL    string `json:"keyUrl,omitempty"`
	Published string `json:"published,omitempty"`
}

// MakeSite makes a project's site on a server, links the project to it and,
// unless the repository first needs the site's deploy key, publishes it.
func (s *Stack) MakeSite(ctx context.Context, name, server, domain string, step func(string)) (MadeSite, error) {
	var out MadeSite
	srv, ok := s.ServerFor(server)
	if !ok {
		return out, errors.New("connect that server first")
	}
	in := s.DetectProject(s.ProjectDir(name))
	plan, err := s.PlanSite(ctx, in, srv)
	if err != nil {
		return out, err
	}
	domain = strings.ToLower(strings.TrimSpace(domain))
	step("Making " + domain + " on " + strings.TrimPrefix(srv.URL, "https://"))
	body := map[string]any{"domain": domain, "kind": plan.Kind, "database": plan.Database}
	if plan.DBEngine == "postgresql" {
		body["databaseEngine"] = plan.DBEngine
	}
	if plan.PHPVersion != "" {
		body["phpVersion"] = plan.PHPVersion
	}
	if plan.Runtime != "" {
		body["runtime"] = plan.Runtime
	}
	if plan.Start != "" {
		body["start"] = plan.Start
	}
	var made struct {
		SiteID string `json:"siteId"`
		Job    string `json:"job"`
	}
	if err := panelCall(ctx, srv, http.MethodPost, "/api/sites", body, &made); err != nil {
		if strings.Contains(err.Error(), "owners and admins") {
			return out, errors.New("making a site needs a token with your own access: in the panel, Settings, API tokens, make one with \"Same access as me\", and connect the server again with it")
		}
		if strings.Contains(err.Error(), "databaseEngine") {
			return out, errors.New("this project's database is PostgreSQL, and the server's Project OWN makes PostgreSQL databases from v0.24.0: update it (Settings in the panel), then try again")
		}
		return out, err
	}
	result, err := waitPanelJob(ctx, srv, made.Job, step)
	if err != nil {
		return out, fmt.Errorf("the server couldn't make the site: %w", err)
	}
	out.Site, out.Domain = made.SiteID, domain
	var res struct {
		Database struct{ Name, User, Password, Host, Engine string } `json:"database"`
	}
	json.Unmarshal(result, &res)
	db := res.Database

	step("Connecting its repository")
	shared := plan.Shared
	if shared == nil {
		shared = []string{}
	}
	if err := panelCall(ctx, srv, http.MethodPut, "/api/sites/"+url.PathEscape(made.SiteID)+"/deploy",
		map[string]any{"repo": plan.Repo, "branch": plan.Branch, "webDir": plan.WebDir, "build": plan.Build, "shared": shared, "auto": false}, nil); err != nil {
		return out, err
	}
	for _, f := range plan.Files {
		step("Writing its " + f + " for the server")
		content, err := s.serverFile(in, f, domain, plan.DBEngine, db.Name, db.User, db.Password)
		if err != nil {
			return out, err
		}
		if err := panelCall(ctx, srv, http.MethodPut, "/api/sites/"+url.PathEscape(made.SiteID)+"/deploy/files",
			map[string]string{"path": f, "content": content}, nil); err != nil {
			return out, err
		}
	}
	if plan.Database && db.Name != "" && plan.Kind != "php" && plan.Kind != "static" {
		step("Giving the app its database")
		if err := s.setAppSetting(ctx, srv, made.SiteID, "DATABASE_URL", databaseURL(in, plan.DBEngine, db.User, db.Password, db.Name)); err != nil {
			return out, err
		}
	}
	if err := s.Update(func(st *Settings) {
		if st.Publish == nil {
			st.Publish = map[string]PublishLink{}
		}
		st.Publish[name] = PublishLink{Server: srv.URL, Site: made.SiteID, Domain: domain}
	}); err != nil {
		return out, err
	}
	if plan.Private {
		var d struct {
			PublicKey string `json:"publicKey"`
		}
		panelCall(ctx, srv, http.MethodGet, "/api/sites/"+url.PathEscape(made.SiteID)+"/deploy", nil, &d)
		out.PublicKey, out.KeyURL = d.PublicKey, plan.KeyURL
		return out, nil
	}
	u, err := s.Publish(ctx, name, step)
	out.Published = u
	return out, err
}

// databaseURL is an app's DATABASE_URL for its database on the server.
func databaseURL(in project.Info, engine, user, pass, name string) string {
	if engine == "postgresql" {
		return "postgresql://" + url.QueryEscape(user) + ":" + url.QueryEscape(pass) + "@127.0.0.1:5432/" + name
	}
	scheme := "mysql"
	switch in.Kind {
	case "rails":
		scheme = "mysql2"
		if strings.Contains(readFile(filepath.Join(in.Dir, "config", "database.yml")), "trilogy") {
			scheme = "trilogy"
		}
	}
	return scheme + "://" + url.QueryEscape(user) + ":" + url.QueryEscape(pass) + "@127.0.0.1:3306/" + name
}

// setAppSetting adds one setting to an app's settings on the server.
func (s *Stack) setAppSetting(ctx context.Context, srv PublishServer, site, key, value string) error {
	var cur struct {
		Env map[string]string `json:"env"`
	}
	if err := panelCall(ctx, srv, http.MethodGet, "/api/sites/"+url.PathEscape(site)+"/app/env", nil, &cur); err != nil {
		return err
	}
	if cur.Env == nil {
		cur.Env = map[string]string{}
	}
	cur.Env[key] = value
	var started struct {
		Job string `json:"job"`
	}
	if err := panelCall(ctx, srv, http.MethodPut, "/api/sites/"+url.PathEscape(site)+"/app/env", map[string]any{"env": cur.Env}, &started); err != nil {
		return err
	}
	_, err := waitPanelJob(ctx, srv, started.Job, nil)
	return err
}

// serverFile is a kept file written for the server: the project's own,
// with the server's database, address and fresh secrets.
func (s *Stack) serverFile(in project.Info, name, domain, engine, db, user, pass string) (string, error) {
	switch name {
	case ".env":
		return laravelServerEnv(readFile(filepath.Join(in.Dir, ".env")), domain, engine, db, user, pass), nil
	case "wp-config.php":
		sample := readFile(filepath.Join(in.Dir, "wp-config-sample.php"))
		if sample == "" {
			return "", errors.New("the project has no wp-config-sample.php to make the server's wp-config.php from")
		}
		return wpServerConfig(sample, db, user, pass), nil
	}
	return "", fmt.Errorf("OWN DevKit doesn't write %s", name)
}

// laravelServerEnv is a Laravel app's .env for the server: the local one's
// settings, with production's own and the server's database, a new app key,
// and the kit's local services (Mailpit, Garnet) taken out.
func laravelServerEnv(local, domain, engine, db, user, pass string) string {
	key := make([]byte, 32)
	rand.Read(key)
	set := map[string]string{
		"APP_ENV": "production", "APP_DEBUG": "false", "APP_URL": "https://" + domain,
		"APP_KEY":       "base64:" + base64.StdEncoding.EncodeToString(key),
		"DB_CONNECTION": "mariadb", "DB_HOST": "127.0.0.1", "DB_PORT": "3306",
		"DB_DATABASE": db, "DB_USERNAME": user, "DB_PASSWORD": pass,
		"MAIL_MAILER": "log", "LOG_LEVEL": "error",
	}
	if engine == "postgresql" {
		set["DB_CONNECTION"], set["DB_PORT"] = "pgsql", "5432"
	}
	// the kit's Redis-compatible store isn't on the server
	for _, k := range []string{"CACHE_STORE", "CACHE_DRIVER", "QUEUE_CONNECTION", "SESSION_DRIVER"} {
		if v := envValue(local, k); v == "redis" || v == "" {
			set[k] = "database"
		}
	}
	drop := map[string]bool{"MAIL_HOST": true, "MAIL_PORT": true, "REDIS_HOST": true, "REDIS_PORT": true, "REDIS_PASSWORD": true, "DB_URL": true}
	var lines []string
	seen := map[string]bool{}
	for _, line := range strings.Split(strings.ReplaceAll(local, "\r\n", "\n"), "\n") {
		k, _, ok := strings.Cut(strings.TrimSpace(line), "=")
		k = strings.TrimSpace(strings.TrimPrefix(k, "export "))
		switch {
		case !ok || strings.HasPrefix(strings.TrimSpace(line), "#"):
			lines = append(lines, line)
		case drop[k]:
		case set[k] != "":
			lines = append(lines, k+"="+envQuote(set[k]))
			seen[k] = true
		default:
			lines = append(lines, line)
		}
	}
	var extra []string
	for k := range set {
		if !seen[k] {
			extra = append(extra, k+"="+envQuote(set[k]))
		}
	}
	sort.Strings(extra)
	if len(extra) > 0 {
		lines = append(lines, "", "# Set by OWN DevKit for the server")
		lines = append(lines, extra...)
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n") + "\n"
}

func envValue(text, key string) string {
	for _, line := range strings.Split(text, "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(line), "="); ok && strings.TrimSpace(k) == key {
			return strings.Trim(strings.TrimSpace(v), `"'`)
		}
	}
	return ""
}

// envQuote quotes a .env value when it needs it.
func envQuote(v string) string {
	if strings.ContainsAny(v, " #\"'$\\") {
		return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, `$`, `\$`).Replace(v) + `"`
	}
	return v
}

// wpServerConfig is WordPress's settings for the server, from its sample:
// the server's database and fresh secret keys.
func wpServerConfig(sample, db, user, pass string) string {
	set := func(name, value string) {
		re := "define( '" + name + "', '"
		if i := strings.Index(sample, re); i >= 0 {
			j := strings.Index(sample[i+len(re):], "'")
			if j >= 0 {
				sample = sample[:i+len(re)] + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(value) + sample[i+len(re)+j:]
			}
		}
	}
	set("DB_NAME", db)
	set("DB_USER", user)
	set("DB_PASSWORD", pass)
	set("DB_HOST", "localhost")
	for strings.Contains(sample, "put your unique phrase here") {
		sample = strings.Replace(sample, "put your unique phrase here", wpSalt(), 1)
	}
	return sample
}

// waitPanelJob follows a job on a panel to its end, and gives its result.
func waitPanelJob(ctx context.Context, srv PublishServer, id string, step func(string)) (json.RawMessage, error) {
	deadline := time.Now().Add(40 * time.Minute)
	for time.Now().Before(deadline) {
		var j struct {
			Status string          `json:"status"`
			Error  string          `json:"error"`
			Log    string          `json:"log"`
			Result json.RawMessage `json:"result"`
		}
		if err := panelCall(ctx, srv, http.MethodGet, "/api/jobs/"+url.PathEscape(id), nil, &j); err != nil {
			return nil, err
		}
		switch j.Status {
		case "done":
			return j.Result, nil
		case "failed":
			return nil, errors.New(firstNonEmpty(j.Error, lastLines(j.Log, 2)))
		}
		if lines := strings.Split(strings.TrimSpace(j.Log), "\n"); step != nil && len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) != "" {
			step("Server: " + clip(strings.TrimSpace(lines[len(lines)-1]), 120))
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	return nil, errors.New("the server is taking longer than 40 minutes: see it in the panel")
}

// DeployKeyURL is GitHub's page for adding a deploy key to a project's own
// repository ("" when it isn't on GitHub).
func (s *Stack) DeployKeyURL(ctx context.Context, name string) string {
	repo, _, err := s.gitRemote(ctx, s.ProjectDir(name))
	if err != nil {
		return ""
	}
	_, u := sshRepo(repo)
	return u
}
