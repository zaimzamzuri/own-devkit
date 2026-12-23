package stack

// A project's database to and from its site on a Project OWN server. Pull
// brings the live database here, push sends this one there; the side being
// replaced is saved first (here, in the kit's data folder; there, by the
// server). A WordPress site's address is stored inside its database, so it's
// changed on the way, everywhere, PHP's serialized settings included, with
// WP-CLI.

import (
	"bufio"
	"bytes"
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
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
	"github.com/zaimzamzuri/own-devkit/internal/files"
	"github.com/zaimzamzuri/own-devkit/internal/project"
)

const keepLocalSaves = 3

// DBSync is what a project's database sync would move.
type DBSync struct {
	Local     string `json:"local,omitempty"`     // this project's database
	Tool      string `json:"tool,omitempty"`      // mariadb, mysql or postgresql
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
	case d.Tool != "mariadb" && d.Tool != "mysql" && d.Tool != "postgresql":
		d.Why = "sync works for a MariaDB, MySQL or PostgreSQL project"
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
	if d.Server != "" && d.Why == "" {
		// the same engine on both sides: a dump doesn't cross between them
		engine, err := serverEngine(ctx, srv, d.Server)
		if err != nil {
			return d, srv, link, err
		}
		if want := engineFor(d.Tool); engine != want {
			d.Why = fmt.Sprintf("%s's database on the server is %s and this project's is %s, so they can't be synced", link.Domain, engineTitle(engine), engineTitle(want))
		}
	}
	return d, srv, link, nil
}

// engineFor is the server engine a kit database tool syncs with: MySQL's
// dumps load into MariaDB.
func engineFor(tool string) string {
	if tool == "postgresql" {
		return "postgresql"
	}
	return "mariadb"
}

func engineTitle(engine string) string {
	if engine == "postgresql" {
		return "PostgreSQL"
	}
	return "MariaDB"
}

// serverEngine is a server database's engine; panels before Project OWN
// v0.24.0 only had MariaDB, and don't say.
func serverEngine(ctx context.Context, srv PublishServer, name string) (string, error) {
	var dbs []struct {
		Name   string `json:"name"`
		Engine string `json:"engine"`
	}
	if err := panelCall(ctx, srv, http.MethodGet, "/api/databases", nil, &dbs); err != nil {
		return "", err
	}
	for _, x := range dbs {
		if x.Name == name && x.Engine == "postgresql" {
			return "postgresql", nil
		}
	}
	return "mariadb", nil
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
	ctx, done, err := s.whole(ctx) // from here there's no way back but through
	if err != nil {
		return "", err
	}
	defer done()
	step("Loading it into " + d.Local)
	os.WriteFile(s.cutFile(d.Tool, d.Local), []byte(filepath.Base(saved)), 0o600)
	if err := s.replaceLocal(ctx, d.Tool, d.Local, live); err != nil {
		if back := s.replaceLocal(ctx, d.Tool, d.Local, saved); back != nil {
			return "", fmt.Errorf("%w. This project's own database couldn't be put back either (%v): it's saved in %s", err, back, saved)
		}
		return "", fmt.Errorf("%w (this project's database is as it was)", err)
	}
	if d.WordPress {
		local := s.SiteURL(name)
		step("Changing WordPress's address to " + local)
		if err := s.wpMove(ctx, name, local, ""); err != nil {
			return "", fmt.Errorf("the database is here, but WordPress's address couldn't be changed: %w", err)
		}
	}
	return "This project now has " + link.Domain + "'s database. Its own, from before, is saved in " + saved, nil
}

// cutFile is there from when a database is emptied until a dump is loaded
// into it (see ImportSQL), and says where it's saved as it was.
func (s *Stack) cutFile(tool, db string) string {
	return filepath.Join(s.DataDir("db-sync"), tool+"-"+db+".replacing")
}

// cutShort is that saved copy when nothing was loaded any more (the computer
// went off, say): the database may not be whole.
func (s *Stack) cutShort(tool, db string) string {
	if s.halfway.Load() > 0 || !dbNameRe.MatchString(db) {
		return ""
	}
	if name := readFile(s.cutFile(tool, db)); name != "" {
		if saved := filepath.Join(s.DataDir("db-sync"), name); fileExists(saved) {
			return saved
		}
	}
	return ""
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
		live := "https://" + strings.ToLower(link.Domain)
		step("Exporting it with WordPress's address as " + live)
		if err := s.wpMove(ctx, name, live, out); err != nil {
			return "", err
		}
		// the live site would open at whatever this says: better look twice
		for _, option := range []string{"siteurl", "home"} {
			if got := dumpedOption(out, option); strings.TrimRight(strings.ToLower(got), "/") != live {
				return "", fmt.Errorf("nothing was sent: the site would have %q as its address, not %s. In this project's terminal, wp option update %s %s sets that right; then push again", got, live, option, s.SiteURL(name))
			}
		}
		if err := startWith(out, dumpStart); err != nil {
			return "", err
		}
	} else {
		step("Exporting " + d.Local)
		if err := s.dumpOne(ctx, d.Tool, d.Local, out); err != nil {
			return "", err
		}
	}
	if d.Tool != "postgresql" {
		if err := stripSandboxLine(out); err != nil {
			return "", err
		}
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
	m := files.In(dir, prefix+"*.sql")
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
	if tool == "postgresql" {
		// plain SQL without owners or grants: it loads into a database of
		// any name, owned by the server's own user for it
		pgDump := filepath.Join(bin, "pg_dump"+exeSuffix)
		args := []string{"-U", "postgres", "-h", "127.0.0.1", "-p", port, "--no-owner", "--no-privileges", "--quote-all-identifiers", "-f", file}
		// statistics (pg_dump 18 and later) load only into a PostgreSQL as
		// new as the kit's, and a server is usually older
		if pgMajor(ctx, pgDump) >= 18 {
			args = append(args, "--no-statistics")
		}
		cmd := exec.CommandContext(ctx, pgDump, append(args, db)...)
		hide(cmd)
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("couldn't export %s: %s", db, lastLines(string(out), 2))
		}
		return nil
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

// pgMajor is a PostgreSQL program's major version ("pg_dump (PostgreSQL)
// 18.1" is 18), or 0 when it can't tell.
func pgMajor(ctx context.Context, prog string) int {
	cmd := exec.CommandContext(ctx, prog, "--version")
	hide(cmd)
	out, err := cmd.Output()
	if err != nil {
		return 0
	}
	return parsePGMajor(string(out))
}

func parsePGMajor(version string) int {
	for _, f := range strings.Fields(version) {
		if f[0] >= '0' && f[0] <= '9' {
			n, _ := strconv.Atoi(strings.SplitN(f, ".", 2)[0])
			return n
		}
	}
	return 0
}

// replaceLocal makes a local database again and loads a dump into it.
func (s *Stack) replaceLocal(ctx context.Context, tool, db, file string) error {
	bin, port, err := s.dbBin(ctx, tool)
	if err != nil {
		return err
	}
	if tool == "postgresql" {
		cmd := exec.CommandContext(ctx, filepath.Join(bin, "dropdb"+exeSuffix), "-U", "postgres", "-h", "127.0.0.1", "-p", port, "--if-exists", "--force", db)
		hide(cmd)
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("couldn't empty %s: %s", db, lastLines(string(out), 2))
		}
		return s.ImportSQL(ctx, tool, db, file)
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

// dumpStart is how a database's own dumps begin, and WP-CLI's exports
// don't: that the text is UTF-8 (a server that isn't told may take it for
// latin1, and "Größe" becomes "GrÃ¶ÃŸe"), and that a table may come before
// the one it refers to.
const dumpStart = "/*!40101 SET NAMES utf8mb4 */;\n/*!40014 SET FOREIGN_KEY_CHECKS=0 */;\n/*!40101 SET SQL_MODE='NO_AUTO_VALUE_ON_ZERO' */;\n"

// startWith puts a text at the beginning of a file.
func startWith(file, text string) error {
	in, err := os.Open(file)
	if err != nil {
		return err
	}
	defer in.Close()
	return rewrite(file, io.MultiReader(strings.NewReader(text), in), in)
}

// rewrite replaces a file with what r reads (from the file itself, open as
// in, which is closed first: Windows doesn't replace an open one).
func rewrite(file string, r io.Reader, in *os.File) error {
	tmp := file + ".tmp"
	out, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, r)
	in.Close()
	if e := out.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = files.Move(tmp, file)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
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
	return rewrite(file, r, f)
}

// wpAddresses are the addresses a WordPress site has, its home's and
// WordPress's own: from its database, and from its wp-config.php, which may
// have others.
func (s *Stack) wpAddresses(ctx context.Context, name string) (homes, own []string, err error) {
	const mark = "OWN DevKit: "
	out, err := s.wp(ctx, name, "eval", `global $wpdb; $of = function ($o) use ($wpdb) { return [get_option($o), $wpdb->get_var("SELECT option_value FROM {$wpdb->options} WHERE option_name = '$o'")]; }; echo "\n`+mark+`", json_encode([$of("home"), $of("siteurl")]), "\n";`)
	if err != nil {
		return nil, nil, err
	}
	// (only that line: the site's own code may print something too)
	var all [2][]string
	for _, line := range strings.Split(out, "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), mark); ok {
			json.Unmarshal([]byte(rest), &all)
		}
	}
	for i, from := range all {
		good := from[:0]
		for _, a := range from {
			if a = strings.TrimRight(strings.TrimSpace(a), "/"); siteAddress.MatchString(a) {
				good = append(good, a)
			}
		}
		all[i] = good
	}
	if len(all[0]) == 0 {
		return nil, nil, errors.New("WordPress doesn't say what its address is")
	}
	return all[0], all[1], nil
}

var siteAddress = regexp.MustCompile(`^(?i)https?://[^/\s"'<>\\]+(/[^\s"'<>\\]*)?$`)

// wpMove gives a WordPress site another address, everywhere in its database
// (guid aside, which is a post's name for good); or in a copy of it, an SQL
// file, and the database stays as it is.
func (s *Stack) wpMove(ctx context.Context, name, to, export string) error {
	homes, own, err := s.wpAddresses(ctx, name)
	if err != nil {
		return err
	}
	args := []string{"--regex", "--regex-flags=i", "--all-tables-with-prefix", "--skip-columns=guid", "--quiet"}
	share := 0
	if export != "" { // --export writes the changed copy and leaves this database as it is
		args = append(args, "--export="+export)
		homes, share = append(homes, s.SiteURL(name)), s.Settings().Shares[name].Port
	}
	find, with := movePattern(homes, own, to, share)
	if find == "" {
		return nil
	}
	_, err = s.wp(ctx, name, append([]string{"search-replace", find, with}, args...)...)
	return err
}

// movePattern is what WP-CLI is to look for, and to put there instead, to
// change a site's addresses to another one: over HTTP and HTTPS, also as
// JSON has them (http:\/\/). WordPress's own address, when it's in a folder of
// the site (shop.localhost/wp), goes along with the site's. With share (the
// project's port when it's shared) also the addresses other devices open it
// at, should a plugin have kept one: a live site has no use for them.
func movePattern(homes, own []string, to string, share int) (find, with string) {
	to = strings.ToLower(to)
	scheme, here, _ := strings.Cut(to, "://")
	bare := func(a string) string { // without http://, and without the port the kit's web server had
		_, at, _ := strings.Cut(a, "://")
		return kitPort.ReplaceAllString(at, "$1")
	}
	under := func(a, b string) bool { return a == b || strings.HasPrefix(a, b+"/") }
	var ats []string
	for _, a := range homes {
		if a = strings.ToLower(a); a != to {
			ats = append(ats, bare(a))
		}
	}
	for _, a := range own {
		a = strings.ToLower(a)
		switch at := bare(a); {
		case under(a, to): // as it should be
		case slices.ContainsFunc(ats, func(home string) bool { return under(at, home) }):
		case under(at, here): // http://, where it's https:// now
			ats = append(ats, here)
		default:
			ats = append(ats, at)
		}
	}
	// shop.localhost/blog before shop.localhost
	sort.SliceStable(ats, func(i, j int) bool { return len(ats[i]) > len(ats[j]) })
	var all []string
	for _, at := range ats {
		host, path, _ := strings.Cut(at, "/")
		if host = regexp.QuoteMeta(host); strings.HasSuffix(host, `\.localhost`) {
			host += `(?::\d+)?`
		}
		if path != "" {
			host += `\g{1}` + strings.ReplaceAll(regexp.QuoteMeta(path), "/", `\g{1}`)
		}
		if !slices.Contains(all, host) {
			all = append(all, host)
		}
	}
	if share > 0 {
		p := strconv.Itoa(share)
		all = append(all, `\d+\.\d+\.\d+\.\d+:`+p, `[\w-]+\.[\w-]+\.ts\.net:`+p, `[\w-]+\.trycloudflare\.com`)
	}
	if len(all) == 0 {
		return "", ""
	}
	return `https?:(\\*/)\g{1}(?:` + strings.Join(all, "|") + `)(?![\w-]|\.\w|:\d)`, scheme + ":${1}${1}" + strings.ReplaceAll(here, "/", "${1}")
}

var (
	kitPort  = regexp.MustCompile(`^([^/:]+\.localhost):\d+`)
	siteRows = regexp.MustCompile("_\\d+_options` \\(") // wp_2_options: another site of a multisite
)

// dumpedOption is a WordPress option's value in an SQL file WP-CLI wrote,
// which has a line for each row.
func dumpedOption(file, option string) string {
	f, err := os.Open(file)
	if err != nil {
		return ""
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 1<<20)
	options, others, other := false, false, ""
	for {
		line, err := r.ReadString('\n')
		if strings.HasPrefix(line, "INSERT INTO ") {
			options, others = strings.Contains(line, "options` ("), siteRows.MatchString(line)
		} else if _, after, ok := strings.Cut(line, ", '"+option+"', '"); ok && options {
			value, _, _ := strings.Cut(after, "'")
			if !others {
				return value
			}
			if other == "" {
				other = value
			}
		}
		if err != nil {
			return other
		}
	}
}

// wp runs WP-CLI in a WordPress project, with its PHP, added the first time,
// and gives what it answered: PHP's warnings go where errors go.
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
	full := append([]string{"-d", "display_errors=stderr", filepath.Join(s.ToolDir("wpcli", v), "wp-cli.phar"), "--path=" + in.Dir, "--skip-plugins", "--skip-themes"}, args...)
	cmd := exec.CommandContext(ctx, php, full...)
	cmd.Dir, cmd.Env = in.Dir, env
	hide(cmd)
	var out, said bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &said
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("WP-CLI: %s", lastLines(out.String()+"\n"+said.String(), 2))
	}
	return out.String(), nil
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
