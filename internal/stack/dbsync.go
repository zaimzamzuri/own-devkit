package stack

// A project's database to and from its site on a Project OWN server. Pull
// brings the live database here, push sends this one there; the side being
// replaced is saved first (here, in the kit's data folder; there, by the
// server). A WordPress site's address is stored inside its database, so it's
// changed on the way, everywhere, PHP's serialized settings included, with
// WP-CLI.

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
	"github.com/zaimzamzuri/own-devkit/internal/project"
)

const keepLocalSaves = 3

// DBSync is what a project's database sync would move.
type DBSync struct {
	Local     string `json:"local,omitempty"`     // this project's database
	Tool      string `json:"tool,omitempty"`      // mariadb or mysql
	Server    string `json:"server,omitempty"`    // its site's database on the server
	WordPress bool   `json:"wordpress,omitempty"` // its address is changed on the way
	Why       string `json:"why,omitempty"`       // why it can't, when it can't
}

// DatabaseSync says whether a project's database can be synced, and how.
func (s *Stack) DatabaseSync(ctx context.Context, name string) (DBSync, PublishServer, PublishLink, error) {
	var d DBSync
	link, ok := s.Settings().Publish[name]
	if !ok {
		d.Why = "link it to a site first"
		return d, PublishServer{}, link, nil
	}
	srv, ok := s.ServerFor(link.Server)
	if !ok {
		return d, srv, link, errors.New("connect " + link.Server + " again (Settings, Project OWN servers)")
	}
	in := s.DetectProject(s.ProjectDir(name))
	d.Local, d.Tool, d.WordPress = in.Database, in.DBTool, in.Kind == "wordpress"
	switch {
	case d.Local == "":
		d.Why = "this project has no database"
	case d.Tool != "mariadb" && d.Tool != "mysql":
		d.Why = "Project OWN's databases are MariaDB: sync works for a MariaDB or MySQL project"
	}
	var site struct {
		Databases []string `json:"databases"`
	}
	if err := panelCall(ctx, srv, http.MethodGet, "/api/sites/"+url.PathEscape(link.Site), nil, &site); err != nil {
		return d, srv, link, err
	}
	if len(site.Databases) > 0 {
		d.Server = site.Databases[0]
	} else if d.Why == "" {
		d.Why = link.Domain + " has no database on the server"
	}
	return d, srv, link, nil
}

// PullDatabase replaces this project's database with its site's.
func (s *Stack) PullDatabase(ctx context.Context, name string, step func(string)) (string, error) {
	d, srv, link, err := s.DatabaseSync(ctx, name)
	if err != nil {
		return "", err
	}
	if d.Why != "" {
		return "", errors.New(d.Why)
	}
	dir := s.syncDir()
	stamp := time.Now().Format("20060102-150405")
	step("Saving this project's database first")
	saved := filepath.Join(dir, name+"-before-pull-"+stamp+".sql")
	if err := s.dumpOne(ctx, d.Tool, d.Local, saved); err != nil {
		return "", fmt.Errorf("this project's database couldn't be saved first, so nothing was changed: %w", err)
	}
	pruneSaves(dir, name+"-before-pull-")
	step("Downloading " + d.Server + " from " + link.Domain)
	live := filepath.Join(dir, name+"-from-server-"+stamp+".sql")
	defer os.Remove(live)
	if err := panelDownload(ctx, srv, "/api/databases/"+url.PathEscape(d.Server)+"/export", live); err != nil {
		return "", err
	}
	step("Loading it into " + d.Local)
	if err := s.replaceLocal(ctx, d.Tool, d.Local, live); err != nil {
		s.replaceLocal(ctx, d.Tool, d.Local, saved)
		return "", fmt.Errorf("%w (this project's database is as it was)", err)
	}
	if d.WordPress {
		local := s.SiteURL(name)
		step("Changing WordPress's address to " + local)
		from, err := s.wp(ctx, name, "option", "get", "siteurl")
		if err == nil && strings.TrimSpace(from) != "" && strings.TrimSpace(from) != local {
			_, err = s.wp(ctx, name, "search-replace", strings.TrimSpace(from), local, "--all-tables-with-prefix", "--skip-columns=guid", "--quiet")
		}
		if err != nil {
			return "", fmt.Errorf("the database is here, but WordPress's address couldn't be changed: %w", err)
		}
	}
	return "This project now has " + link.Domain + "'s database. Its own, from before, is saved in " + saved, nil
}

// PushDatabase replaces the site's database on the server with this one.
func (s *Stack) PushDatabase(ctx context.Context, name string, step func(string)) (string, error) {
	d, srv, link, err := s.DatabaseSync(ctx, name)
	if err != nil {
		return "", err
	}
	if d.Why != "" {
		return "", errors.New(d.Why)
	}
	dir := s.syncDir()
	out := filepath.Join(dir, name+"-to-server-"+time.Now().Format("20060102-150405")+".sql")
	defer os.Remove(out)
	if d.WordPress {
		live := "https://" + link.Domain
		step("Exporting it with WordPress's address as " + live)
		from, err := s.wp(ctx, name, "option", "get", "siteurl")
		if err != nil {
			return "", err
		}
		// --export writes the changed copy and leaves this database as it is
		if _, err := s.wp(ctx, name, "search-replace", strings.TrimSpace(from), live, "--all-tables-with-prefix", "--skip-columns=guid", "--export="+out, "--quiet"); err != nil {
			return "", err
		}
	} else {
		step("Exporting " + d.Local)
		if err := s.dumpOne(ctx, d.Tool, d.Local, out); err != nil {
			return "", err
		}
	}
	if err := stripSandboxLine(out); err != nil {
		return "", err
	}
	step("Sending it to " + link.Domain + " (the server keeps its database as it was first)")
	var started struct {
		Job string `json:"job"`
	}
	if err := panelUpload(ctx, srv, "/api/databases/"+url.PathEscape(d.Server)+"/import", out, &started); err != nil {
		return "", err
	}
	if _, err := waitPanelJob(ctx, srv, started.Job, step); err != nil {
		return "", fmt.Errorf("the server couldn't load it, so its database is as it was: %w", err)
	}
	return link.Domain + " now has this project's database. The server kept its own, from before.", nil
}

func (s *Stack) syncDir() string {
	dir := s.DataDir("db-sync")
	os.MkdirAll(dir, 0o700)
	return dir
}

// pruneSaves keeps the newest few saved databases of one kind.
func pruneSaves(dir, prefix string) {
	m, _ := filepath.Glob(filepath.Join(dir, prefix+"*.sql"))
	sort.Strings(m)
	for len(m) > keepLocalSaves {
		os.Remove(m[0])
		m = m[1:]
	}
}

// dbBin is a database server's programs and port in the kit, started.
func (s *Stack) dbBin(ctx context.Context, tool string) (string, string, error) {
	t, err := catalog.Get(tool)
	if err != nil {
		return "", "", err
	}
	v := s.Active(tool)
	if v == "" {
		return "", "", errors.New(t.Title + " isn't in the kit")
	}
	if err := s.EnsureStarted(ctx, t); err != nil {
		return "", "", err
	}
	return filepath.Join(s.ToolDir(tool, v), "bin"), strconv.Itoa(s.portOf(t)), nil
}

// dumpOne dumps one database, as a server can load it into a database of
// another name: no CREATE DATABASE or USE.
func (s *Stack) dumpOne(ctx context.Context, tool, db, file string) error {
	if !dbNameRe.MatchString(db) {
		return fmt.Errorf("the database name %q has characters OWN DevKit won't use", db)
	}
	bin, port, err := s.dbBin(ctx, tool)
	if err != nil {
		return err
	}
	dump := filepath.Join(bin, "mariadb-dump"+exeSuffix)
	if !fileExists(dump) {
		dump = filepath.Join(bin, "mysqldump"+exeSuffix)
	}
	cmd := exec.CommandContext(ctx, dump, "-u", "root", "-h", "127.0.0.1", "-P", port, "--single-transaction", "--routines", "--events",
		"--default-character-set=utf8mb4", "--skip-dump-date", "--result-file="+file, db)
	hide(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("couldn't export %s: %s", db, lastLines(string(out), 2))
	}
	return nil
}

// replaceLocal makes a local database again and loads a dump into it.
func (s *Stack) replaceLocal(ctx context.Context, tool, db, file string) error {
	bin, port, err := s.dbBin(ctx, tool)
	if err != nil {
		return err
	}
	client := filepath.Join(bin, "mariadb"+exeSuffix)
	if !fileExists(client) {
		client = filepath.Join(bin, "mysql"+exeSuffix)
	}
	cmd := exec.CommandContext(ctx, client, "-u", "root", "-h", "127.0.0.1", "-P", port, "-e", "DROP DATABASE IF EXISTS `"+db+"`")
	hide(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("couldn't empty %s: %s", db, lastLines(string(out), 2))
	}
	return s.ImportSQL(ctx, tool, db, file)
}

// stripSandboxLine takes out the first line newer MariaDB dumps start with
// ("enable the sandbox mode"), which older clients can't read.
func stripSandboxLine(file string) error {
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	r := bufio.NewReader(f)
	first, err := r.ReadString('\n')
	if err != nil && err != io.EOF {
		f.Close()
		return err
	}
	if !strings.Contains(first, "enable the sandbox mode") {
		f.Close()
		return nil
	}
	tmp := file + ".tmp"
	out, err := os.Create(tmp)
	if err != nil {
		f.Close()
		return err
	}
	_, err = io.Copy(out, r)
	f.Close()
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, file)
}

// wp runs WP-CLI in a WordPress project, with its PHP, added the first time.
func (s *Stack) wp(ctx context.Context, name string, args ...string) (string, error) {
	t, err := catalog.Get("wpcli")
	if err != nil {
		return "", err
	}
	v, err := s.ensureTool(ctx, t, "", nil)
	if err != nil {
		return "", fmt.Errorf("WP-CLI couldn't be added: %w", err)
	}
	in := project.Info{Name: name, Dir: s.ProjectDir(name)}
	env, err := s.ProjectEnv(in)
	if err != nil {
		return "", err
	}
	php, err := lookPathIn(env, "php")
	if err != nil {
		return "", errors.New("WordPress needs PHP in the kit")
	}
	full := append([]string{filepath.Join(s.ToolDir("wpcli", v), "wp-cli.phar"), "--path=" + in.Dir, "--skip-plugins", "--skip-themes"}, args...)
	cmd := exec.CommandContext(ctx, php, full...)
	cmd.Dir, cmd.Env = in.Dir, env
	hide(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("WP-CLI: %s", lastLines(string(out), 2))
	}
	return string(out), nil
}

// panelDownload saves a panel's file answer.
func panelDownload(ctx context.Context, srv PublishServer, path, dest string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+srv.Token)
	req.Header.Set("User-Agent", "OWN-DevKit")
	resp, err := panelClientTimeout(srv.Pin, 2*time.Hour).Do(req)
	if err != nil {
		return fmt.Errorf("couldn't reach the panel at %s: %w", srv.URL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return panelError(resp)
	}
	f, err := os.OpenFile(dest, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, resp.Body)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// panelUpload sends a file as a request's body.
func panelUpload(ctx context.Context, srv PublishServer, path, file string, out any) error {
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, srv.URL+path, f)
	if err != nil {
		return err
	}
	req.ContentLength = st.Size()
	req.Header.Set("Authorization", "Bearer "+srv.Token)
	req.Header.Set("Content-Type", "application/sql")
	req.Header.Set("User-Agent", "OWN-DevKit")
	resp, err := panelClientTimeout(srv.Pin, 2*time.Hour).Do(req)
	if err != nil {
		return fmt.Errorf("couldn't reach the panel at %s: %w", srv.URL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return panelError(resp)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func panelError(resp *http.Response) error {
	var e struct {
		Error string `json:"error"`
	}
	json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&e)
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return errors.New("the panel didn't accept the token")
	case resp.StatusCode == http.StatusNotFound && e.Error == "":
		return errors.New("the server's Project OWN is older than this: update it (v0.23.0 or newer moves databases)")
	case e.Error != "":
		return errors.New("the panel says: " + e.Error)
	}
	return fmt.Errorf("the panel answered %s", resp.Status)
}
