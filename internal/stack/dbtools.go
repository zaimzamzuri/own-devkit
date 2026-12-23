package stack

// Database browsers: Adminer (MariaDB, PostgreSQL) and phpMyAdmin
// (MariaDB), served by the web server at adminer.localhost and
// phpmyadmin.localhost, on this PC only, already signed in to the kit's
// databases (root and postgres, which have no password and listen on
// 127.0.0.1 only). A page on another site can't make them do anything:
// the web server refuses requests other sites send that would change
// something, and each one checks its own token as well.

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
	"github.com/zaimzamzuri/own-devkit/internal/project"
)

// toolSite is a database browser the web server serves.
type toolSite struct {
	Name string // adminer
	Host string // adminer.localhost
	Root string
	PHP  string
	Deny []string // paths it never serves
}

// DBTools are the database browsers.
var DBTools = []string{"adminer", "phpmyadmin"}

func phpLine(v string) string {
	p := strings.SplitN(v, ".", 3)
	if len(p) < 2 {
		return v
	}
	return p[0] + "." + p[1]
}

// phpFor is the PHP version a PHP app runs on: the one in use, or, when
// the app only supports older lines (phpMyAdmin 5.2: up to 8.3), the
// newest installed one it does ("" if none is installed).
func (s *Stack) phpFor(t catalog.Tool, version string) string {
	max := ""
	for _, b := range t.Versions {
		if b.Version == version {
			max = b.PHP
		}
	}
	if max == "" {
		return s.Active("php")
	}
	best := ""
	for _, v := range s.Installed("php") {
		if !catalog.Less(max, phpLine(v)) && (best == "" || catalog.Less(best, v)) {
			best = v
		}
	}
	return best
}

// ensurePHPUpTo installs the newest PHP of a line (8.3) when no installed
// PHP is that old, for an app that doesn't run on newer ones.
func (s *Stack) ensurePHPUpTo(ctx context.Context, maxLine string, progress Progress) error {
	for _, v := range s.Installed("php") {
		if !catalog.Less(maxLine, phpLine(v)) {
			return nil
		}
	}
	t, err := catalog.Get("php")
	if err != nil {
		return err
	}
	b, err := t.Find(maxLine)
	if err != nil {
		return err
	}
	_, err = s.Install(ctx, t, b, progress)
	return err
}

// toolSites are the database browsers to serve: installed, with a PHP to
// run on, and their name not taken by a project.
func (s *Stack) toolSites(sites []webSite) []toolSite {
	taken := map[string]bool{}
	for _, w := range sites {
		taken[w.Host] = true
	}
	var out []toolSite
	for _, name := range DBTools {
		v, host := s.Active(name), name+".localhost"
		t, err := catalog.Get(name)
		if v == "" || taken[host] || err != nil {
			continue
		}
		php := s.phpFor(t, v)
		if php == "" {
			continue
		}
		w := toolSite{Name: name, Host: host, PHP: php}
		switch name {
		case "adminer":
			w.Root = filepath.Join(s.DataDir("caddy"), "adminer")
			if s.writeAdminer(w.Root, filepath.Join(s.ToolDir(name, v), "adminer.php")) != nil {
				continue
			}
		case "phpmyadmin":
			w.Root = s.ToolDir(name, v)
			if s.writePMAConfig(w.Root) != nil {
				continue
			}
			// what phpMyAdmin's own guide says never to serve
			w.Deny = []string{"/setup*", "/libraries*", "/templates*", "/sql*", "/vendor*", "/tmp*", "/test*", "/po*", "/locale*", "/config*", "/composer.*", "/package.json", "/yarn.lock", "/*.md"}
		}
		out = append(out, w)
	}
	return out
}

// kitDatabase is one of the kit's database servers, as the browsers sign
// in to it.
type kitDatabase struct {
	Tool     string `json:"tool"`   // mariadb, mysql, postgresql
	Driver   string `json:"driver"` // Adminer's: server (MariaDB, MySQL), pgsql
	Server   string `json:"server"` // 127.0.0.1:3306
	Username string `json:"username"`
	Title    string `json:"title"`
}

func (s *Stack) kitDatabases() []kitDatabase {
	var out []kitDatabase
	for _, d := range []struct{ tool, driver, user string }{{"mariadb", "server", "root"}, {"mysql", "server", "root"}, {"postgresql", "pgsql", "postgres"}} {
		t, err := catalog.Get(d.tool)
		if err != nil || s.Active(d.tool) == "" {
			continue
		}
		out = append(out, kitDatabase{Tool: d.tool, Driver: d.driver, Server: "127.0.0.1:" + strconv.Itoa(s.portOf(t)), Username: d.user, Title: t.Title})
	}
	return out
}

// withKitDB points a project that wants MariaDB at MySQL when the kit has
// MySQL and no MariaDB: they speak the same protocol.
func (s *Stack) withKitDB(in project.Info) project.Info {
	if in.DBTool != "mariadb" || s.Active("mariadb") != "" || s.Active("mysql") == "" {
		return in
	}
	in.DBTool = "mysql"
	needs := make([]project.Need, len(in.Needs))
	for i, n := range in.Needs {
		if n.Tool == "mariadb" {
			n.Tool = "mysql"
		}
		needs[i] = n
	}
	in.Needs = needs
	return in
}

// ScanProjects reads every project, each pointed at the kit's databases.
func (s *Stack) ScanProjects() []project.Info {
	out := project.Scan(s.Settings().Projects)
	mine := owners(s.Projects())
	for i := range out {
		out[i] = withTwin(s.withKitDB(out[i]), mine[siteName(out[i].Name)])
	}
	return out
}

// DetectProject reads one project, pointed at the kit's databases.
func (s *Stack) DetectProject(dir string) project.Info {
	in := s.withKitDB(project.Detect(dir))
	if filepath.Dir(dir) != filepath.Clean(s.Settings().Projects) {
		return in
	}
	return withTwin(in, s.Twin(in.Name))
}

// withTwin has a project whose address is another one's say so: until one
// of them has another name there's nothing of it to run or open.
func withTwin(in project.Info, owner string) project.Info {
	if owner != "" && owner != in.Name {
		in.Twin, in.Serve, in.Dev, in.Setup = owner, "", nil, nil
		in.Notes = []string{SameAddress(in.Name, owner).Error() + "."}
	}
	return in
}

// adminerPHP signs Adminer in to the kit's databases (theirs alone, as
// their own users), then hands over to Adminer itself.
const adminerPHP = `<?php
// Written by OWN DevKit each time the web server starts: Adminer, signed in
// to this kit's databases, which have no password and answer this PC only.
if (!in_array($_SERVER['REMOTE_ADDR'] ?? '', ['127.0.0.1', '::1'], true)) {
	http_response_code(403);
	exit('This PC only.');
}
$own = json_decode(%s, true);
$driver = null;
foreach (['server', 'pgsql', 'sqlite'] as $d) {
	if (isset($_GET[$d])) {
		$driver = $d;
		break;
	}
}
if ($driver === null && !$_POST && $own) {
	header('Location: ?' . http_build_query([$own[0]['driver'] => $own[0]['server'], 'username' => $own[0]['username']]));
	exit;
}
if ($driver !== null && !isset($_POST['auth']) && !isset($_POST['logout'])) {
	foreach ($own as $o) {
		if ($o['driver'] !== $driver || $o['server'] !== $_GET[$driver] || $o['username'] !== ($_GET['username'] ?? null)) {
			continue;
		}
		if (session_status() === PHP_SESSION_NONE) {
			session_cache_limiter('');
			session_name('adminer_sid');
			session_set_cookie_params(['lifetime' => 0, 'path' => '/', 'domain' => '', 'secure' => !empty($_SERVER['HTTPS']) && $_SERVER['HTTPS'] !== 'off', 'httponly' => true, 'samesite' => 'lax']);
			session_start();
		}
		if (!isset($_SESSION['pwds'][$driver][$o['server']][$o['username']])) {
			$_POST['auth'] = ['driver' => $driver, 'server' => $o['server'], 'username' => $o['username'], 'password' => '', 'db' => $_GET['db'] ?? ''];
		}
	}
	// Adminer sets its session up itself, and opens this same one again
	if (session_status() === PHP_SESSION_ACTIVE) {
		session_write_close();
	}
}
function adminer_object() {
	return new class extends \Adminer\Adminer {
		// the kit's databases have no password, and answer this PC only
		function login($login, $password) {
			return true;
		}
		// signed in here, not through Adminer's form; posts from other
		// sites are refused by the web server
		function verifyLoginToken() {
			return false;
		}
	};
}
include %s;
`

func (s *Stack) writeAdminer(root, adminer string) error {
	if !fileExists(adminer) {
		return fmt.Errorf("no %s", adminer)
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return err
	}
	dbs, _ := json.Marshal(s.kitDatabases())
	if string(dbs) == "null" {
		dbs = []byte("[]")
	}
	php := fmt.Sprintf(adminerPHP, phpString(string(dbs)), phpString(filepath.ToSlash(adminer)))
	return os.WriteFile(filepath.Join(root, "index.php"), []byte(php), 0o644)
}

// phpString is a PHP single-quoted string.
func phpString(s string) string {
	return "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(s) + "'"
}

// writePMAConfig writes phpMyAdmin's settings: signed in to the kit's
// MariaDB as root, no update checks or error reports sent anywhere.
func (s *Stack) writePMAConfig(root string) error {
	secretFile := filepath.Join(s.DataDir("phpmyadmin"), "secret")
	tmp := filepath.Join(s.DataDir("phpmyadmin"), "tmp")
	os.MkdirAll(tmp, 0o755)
	secret, _ := os.ReadFile(secretFile)
	if len(secret) != 64 {
		b := make([]byte, 32)
		if _, err := rand.Read(b); err != nil {
			return err
		}
		secret = []byte(hex.EncodeToString(b))
		if err := os.WriteFile(secretFile, secret, 0o600); err != nil {
			return err
		}
	}
	var b strings.Builder
	b.WriteString("<?php\n// Written by OWN DevKit each time the web server starts: phpMyAdmin, signed in\n// to this kit's MariaDB, which has no password and answers " + thisPC + " only.\n")
	fmt.Fprintf(&b, "$cfg['blowfish_secret'] = hex2bin(%s);\n", phpString(string(secret)))
	i := 0
	for _, d := range s.kitDatabases() {
		if d.Driver != "server" {
			continue // phpMyAdmin is for MariaDB and MySQL
		}
		i++
		host, port, _ := strings.Cut(d.Server, ":")
		fmt.Fprintf(&b, "$cfg['Servers'][%d] = ['verbose' => %s, 'host' => %s, 'port' => %s, 'auth_type' => 'config', 'user' => %s, 'password' => '', 'AllowNoPassword' => true];\n",
			i, phpString(d.Title), phpString(host), phpString(port), phpString(d.Username))
	}
	fmt.Fprintf(&b, "$cfg['TempDir'] = %s;\n", phpString(filepath.ToSlash(tmp)))
	b.WriteString("$cfg['VersionCheck'] = false;\n$cfg['SendErrorReports'] = 'never';\n$cfg['ShowPhpInfo'] = false;\n")
	return os.WriteFile(filepath.Join(root, "config.inc.php"), []byte(b.String()), 0o644)
}

// DBToolURL is where a database browser opens: a kit database server
// (mariadb, postgresql) and, if given, one of its databases.
func (s *Stack) DBToolURL(tool, dbTool, db string) (string, error) {
	if s.Active(tool) == "" {
		return "", fmt.Errorf("add %s first", tool)
	}
	base := s.toolURL(tool + ".localhost")
	switch tool {
	case "adminer":
		for _, d := range s.kitDatabases() {
			if d.Tool == dbTool || dbTool == "" {
				q := url.Values{d.Driver: {d.Server}, "username": {d.Username}}
				if db != "" {
					q.Set("db", db)
				}
				return base + "/?" + q.Encode(), nil
			}
		}
		return base + "/", nil
	case "phpmyadmin":
		if dbTool == "postgresql" {
			return "", fmt.Errorf("phpMyAdmin is for MariaDB and MySQL: open PostgreSQL in Adminer")
		}
		// its servers are the kit's MariaDB and MySQL, numbered from 1
		server, i := 0, 0
		for _, d := range s.kitDatabases() {
			if d.Driver == "server" {
				i++
				if d.Tool == dbTool || (dbTool == "" && server == 0) {
					server = i
				}
			}
		}
		q := url.Values{}
		if server > 1 {
			q.Set("server", strconv.Itoa(server))
		}
		if db != "" {
			q.Set("route", "/database/structure")
			q.Set("db", db)
		}
		if len(q) == 0 {
			return base + "/", nil
		}
		return base + "/index.php?" + q.Encode(), nil
	}
	return "", fmt.Errorf("%s isn't a database browser", tool)
}

// ReadyDBTool gets a database browser ready and says where it opens: the
// database server is started if it isn't running, and the web server
// (re)started if it doesn't serve the browser yet.
func (s *Stack) ReadyDBTool(ctx context.Context, tool, dbTool, db string) (string, error) {
	u, err := s.DBToolURL(tool, dbTool, db)
	if err != nil {
		return "", err
	}
	t, err := catalog.Get(tool)
	if err != nil {
		return "", err
	}
	if s.phpFor(t, s.Active(tool)) == "" {
		for _, b := range t.Versions {
			if b.Version == s.Active(tool) && b.PHP != "" {
				return "", fmt.Errorf("%s runs on PHP %s or older: add PHP %s in My kit", t.Title, b.PHP, b.PHP)
			}
		}
		return "", fmt.Errorf("%s needs PHP: add it in My kit", t.Title)
	}
	for _, name := range []string{"mariadb", "mysql", "postgresql"} {
		if dbTool != "" && dbTool != name {
			continue
		}
		if d, err := catalog.Get(name); err == nil && s.Active(name) != "" && !s.ours(d) && s.takenPort(d, s.portOf(d)) == 0 {
			if err := s.EnsureStarted(ctx, d); err != nil {
				return "", err
			}
		}
	}
	caddy, err := catalog.Get("caddy")
	if err != nil {
		return "", err
	}
	if !s.ours(caddy) || !strings.Contains(readFile(filepath.Join(s.DataDir("caddy"), "Caddyfile")), "# "+tool+", on this PC only") {
		if err := s.RefreshWeb(ctx); err != nil {
			return "", err
		}
	} else {
		// the kit's databases as they are now (one added, a port moved):
		// PHP reads these files on each visit, so no restart is needed
		s.toolSites(s.webPlan())
	}
	return u, nil
}

// toolURL is a kit host's address, over HTTPS when that's on.
func (s *Stack) toolURL(host string) string {
	if p := s.HTTPSPort(); p > 0 {
		return strings.TrimSuffix(httpsAddr(host, p), "/")
	}
	return hostPort(host, s.Settings().WebPort)
}
