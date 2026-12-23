package stack

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
	"github.com/zaimzamzuri/own-devkit/internal/project"
)

func zipOf(t *testing.T, files map[string]string) []byte {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(body))
	}
	z.Close()
	return buf.Bytes()
}

func sum(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

func TestInstallUseRemove(t *testing.T) {
	v1 := zipOf(t, map[string]string{"node-v1/node.exe": "one", "node-v1/npm.cmd": "npm"})
	v2 := zipOf(t, map[string]string{"node-v2/node.exe": "two"})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1.zip":
			w.Write(v1)
		case "/v2.zip":
			w.Write(v2)
		case "/bad.zip":
			w.Write([]byte("not what was pinned"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	tool := catalog.Tool{Name: "node", Title: "Node.js", Bin: []string{""}, Versions: []catalog.Build{
		{Version: "24.1.0", Line: "24", URL: srv.URL + "/v2.zip", SHA256: sum(v2), Format: "zip", Strip: 1},
		{Version: "22.5.0", Line: "22", URL: srv.URL + "/gone.zip", Mirrors: []string{srv.URL + "/v1.zip"}, SHA256: sum(v1), Format: "zip", Strip: 1},
	}}
	s, err := OpenAt(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	// a download that doesn't match its pin is refused
	bad := catalog.Build{Version: "9.9.9", URL: srv.URL + "/bad.zip", SHA256: sum(v1), Format: "zip"}
	if _, err := s.Install(ctx, tool, bad, nil); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Errorf("bad download: %v", err)
	}
	// the first install comes from the mirror, and is put in use
	b22, _ := tool.Find("22")
	var seen int64
	if _, err := s.Install(ctx, tool, b22, func(done, total int64) { seen = done }); err != nil {
		t.Fatal(err)
	}
	if s.Active("node") != "22.5.0" || seen == 0 {
		t.Fatalf("active = %q, progress %d", s.Active("node"), seen)
	}
	if b, _ := os.ReadFile(filepath.Join(s.Current("node"), "node.exe")); string(b) != "one" {
		t.Errorf("current\\node has %q", b)
	}
	// a second version doesn't take over until asked
	b24, _ := tool.Find("")
	if _, err := s.Install(ctx, tool, b24, nil); err != nil {
		t.Fatal(err)
	}
	if got := s.Installed("node"); strings.Join(got, ",") != "24.1.0,22.5.0" || s.Active("node") != "22.5.0" {
		t.Errorf("installed %v, active %s", got, s.Active("node"))
	}
	if err := s.Use(tool, "24.1.0"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(s.Current("node"), "node.exe")); string(b) != "two" {
		t.Errorf("after switching: %q", b)
	}
	// settings survive reopening
	s2, _ := OpenAt(s.Root, true)
	if s2.Active("node") != "24.1.0" {
		t.Error("settings weren't saved")
	}
	// removing the one in use falls back to the other; removing the last leaves none
	if err := s.Remove(tool, "24.1.0"); err != nil || s.Active("node") != "22.5.0" {
		t.Errorf("remove: %v, active %s", err, s.Active("node"))
	}
	if err := s.Remove(tool, "22.5.0"); err != nil || s.Active("node") != "" || len(s.Installed("node")) != 0 {
		t.Errorf("remove last: %v", err)
	}
	if _, err := os.Lstat(s.Current("node")); err == nil {
		t.Error("current\\node is still there")
	}
}

func TestOwnTOMLAndEnv(t *testing.T) {
	s, _ := OpenAt(t.TempDir(), true)
	for _, v := range []string{"8.4.20", "8.3.30", "8.3.9"} {
		d := s.ToolDir("php", v)
		os.MkdirAll(d, 0o755)
		os.WriteFile(filepath.Join(d, ".own-build"), []byte(v), 0o644)
	}
	s.Update(func(st *Settings) { st.Active["php"] = "8.4.20" })
	proj := filepath.Join(t.TempDir(), "shop")
	os.MkdirAll(filepath.Join(proj, "src"), 0o755)
	os.WriteFile(filepath.Join(proj, "own.toml"), []byte("# shop\nphp = \"8.3\"  # the server's\nnode = '22'\n"), 0o644)
	want, err := ProjectVersions(filepath.Join(proj, "src")) // found from a subfolder
	if err != nil || want["php"] != "8.3" || want["node"] != "22" {
		t.Fatalf("own.toml = %v, %v", want, err)
	}
	if s.Match("php", "8.3") != "8.3.30" || s.Match("php", "8.3.9") != "8.3.9" || s.Match("php", "7") != "" || s.Match("php", "") != "8.4.20" {
		t.Error("Match")
	}
	env, notes, err := s.Env(proj)
	if err != nil {
		t.Fatal(err)
	}
	var path string
	for _, e := range env {
		if strings.HasPrefix(strings.ToUpper(e), "PATH=") {
			path = e
		}
	}
	if !strings.Contains(path, filepath.Join("php", "8.3.30")) || strings.Contains(path, "8.4.20") {
		t.Errorf("PATH = %s", path)
	}
	if !strings.Contains(strings.Join(notes, "\n"), "own add node 22") {
		t.Errorf("notes = %v", notes)
	}
	if _, err := parseOwnTOML("nope = \"1\"\n"); err == nil {
		t.Error("an unknown tool in own.toml")
	}
}

func TestUnzipRefusesEscapes(t *testing.T) {
	dir := t.TempDir()
	evil := filepath.Join(dir, "evil.zip")
	os.WriteFile(evil, zipOf(t, map[string]string{"../../outside.txt": "x"}), 0o644)
	if err := unzip(evil, filepath.Join(dir, "out"), 0, ""); err == nil {
		t.Error("a zip that writes outside its folder was unpacked")
	}
	nupkg := filepath.Join(dir, "python.nupkg")
	os.WriteFile(nupkg, zipOf(t, map[string]string{"tools/python.exe": "py", "tools/Lib/os.py": "", "python.nuspec": "", "_rels/.rels": ""}), 0o644)
	out := filepath.Join(dir, "py")
	if err := unzip(nupkg, out, 0, "tools/"); err != nil {
		t.Fatal(err)
	}
	if !fileExists(filepath.Join(out, "python.exe")) || !fileExists(filepath.Join(out, "Lib", "os.py")) || fileExists(filepath.Join(out, "python.nuspec")) || fileExists(filepath.Join(out, "_rels")) {
		t.Error("prefix: only what's under tools/")
	}
}

func TestPHPIni(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "ext"), 0o755)
	for _, e := range []string{"curl", "mbstring", "pdo_mysql", "exif"} {
		os.WriteFile(filepath.Join(dir, "ext", extFile(e)), nil, 0o644)
	}
	os.WriteFile(filepath.Join(dir, "php.ini-development"), []byte("[PHP]\r\nmemory_limit = 128M\r\n; On windows:\r\n;extension_dir = \"ext\"\r\n;extension=curl\r\n;extension=mbstring\r\n;extension=pdo_mysql\r\n;extension=exif      ; Must be after mbstring\r\n;extension=ldap\r\n"), 0o644)
	st, _ := OpenAt(t.TempDir(), true)
	if err := st.PHPIni(dir); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "php.ini"))
	ini := string(b)
	for _, want := range []string{"extension_dir = \"" + filepath.Join(dir, "ext") + "\"", eol + "extension=curl" + eol, "extension=pdo_mysql", eol + "extension=exif      ; Must be after mbstring" + eol, ";extension=ldap", "memory_limit = 512M", "upload_max_filesize = 64M"} {
		if !strings.Contains(ini, want) {
			t.Errorf("php.ini lacks %q:\n%s", want, ini)
		}
	}
	// moved: only extension_dir follows; the owner's own changes stay
	os.WriteFile(filepath.Join(dir, "php.ini"), []byte(strings.Replace(ini, "memory_limit = 512M", "memory_limit = 1G", 1)), 0o644)
	moved := t.TempDir()
	os.Rename(filepath.Join(dir, "php.ini"), filepath.Join(moved, "php.ini"))
	st.PHPIni(moved)
	b, _ = os.ReadFile(filepath.Join(moved, "php.ini"))
	if !strings.Contains(string(b), filepath.Join(moved, "ext")) || !strings.Contains(string(b), "memory_limit = 1G") {
		t.Errorf("after moving:\n%s", b)
	}
}

func TestCaddyfile(t *testing.T) {
	sites := []webSite{
		{Name: "My Shop", Host: "my-shop.localhost", Serve: "php", Root: "/dk/www/My Shop/public", PHP: "8.4.28", Share: 8101, Open: true},
		{Name: "old", Host: "old.localhost", Serve: "php", Root: "/dk/www/old", PHP: "8.2.36"},
		{Name: "site", Host: "site.localhost", Serve: "proxy", Proxy: 3102, Share: 8102},
		{Name: "landing", Host: "landing.localhost", Serve: "static", Root: "/dk/www/landing"},
	}
	php := phpAddresses([]string{"8.2.36", "8.4.28"}, []int{9100, 9103})
	if php["8.2.36"] != "127.0.0.1:9100" || php["8.4.28"] != "127.0.0.1:9103" {
		t.Errorf("PHP's addresses: %v", php)
	}
	c := caddyfile("/dk/data/caddy", 80, 0, sites, php, nil)
	// only this computer is answered: by address, or on a Mac's port 80 by
	// turning the others away
	here, not := "default_bind 127.0.0.1", "abort @away"
	if everywhere(80) {
		here, not = "http://my-shop.localhost {\n\t@away not remote_ip 127.0.0.0/8 ::1\n\tabort @away", "default_bind"
	}
	if strings.Contains(c, not) {
		t.Errorf("Caddyfile has %q:\n%s", not, c)
	}
	for _, want := range []string{"admin off", here, "http://localhost {", "http://:80 {", "rewrite * /none.html\n\tfile_server {\n\t\tstatus 404",
		"http://my-shop.localhost {", `root * "/dk/www/My Shop/public"`, "php_fastcgi " + php["8.4.28"] + " {",
		"http://old.localhost {", "php_fastcgi " + php["8.2.36"] + " {",
		"http://:8101 {\n\tbind 0.0.0.0", "reverse_proxy 127.0.0.1:3102 {\n\t\theader_up Host {upstream_hostport}",
		"http://:8102 {\n\tbind 127.0.0.1", "format json"} {
		if !strings.Contains(c, want) {
			t.Errorf("Caddyfile lacks %q:\n%s", want, c)
		}
	}
	// a public link's tunnel says how a visit came; PHP is told the site's own
	// address where it's shared, and only there
	if !strings.Contains(c, "trusted_proxies static 127.0.0.1/32 ::1/128") {
		t.Errorf("the tunnel isn't believed:\n%s", c)
	}
	if n := strings.Count(c, "header_up X-OWN-DevKit-Site my-shop.localhost\n\t\tenv SERVER_NAME my-shop.localhost\n"); n != 1 || strings.Count(c, siteHeader) != 1 || strings.Count(c, "SERVER_NAME") != 1 {
		t.Errorf("PHP is told its site's address %d times:\n%s", n, c)
	}
	// a page waits for PHP that's just starting (and goes on to the next
	// worker when one is gone): the shared one, twice, and old
	if n := strings.Count(c, "lb_try_duration 3s\n\t\tlb_retry_match {\n\t\t\tmethod NONE\n\t\t}"); n != 3 {
		t.Errorf("a page waits for PHP (and isn't asked for twice) %d times, not 3:\n%s", n, c)
	}
	// a dev server that isn't running: a page that says so, where the site is
	// and where it's shared; its looks aren't in the log
	if n := strings.Count(c, "handle_errors 502 {\n\t\t@page {\n\t\t\tmethod GET\n\t\t\theader Accept *text/html*"); n != 2 || strings.Count(c, "log_skip @look") != 2 || strings.Count(c, "rewrite * /down.html") != 2 {
		t.Errorf("a stopped project says so %d times, not 2:\n%s", n, c)
	}
	for _, a := range []struct {
		port, https int
		want        string
	}{{80, 0, "x.localhost"}, {8080, 0, "x.localhost:8080"}, {80, 443, "x.localhost"}, {8080, 8443, "x.localhost:8080,x.localhost:8443"}, {80, 8443, "x.localhost,x.localhost:8443"}} {
		if got := ownAddresses("x.localhost", a.port, a.https); got != a.want {
			t.Errorf("own addresses on %d and %d: %s, not %s", a.port, a.https, got, a.want)
		}
	}
	// hidden files: nobody's to read, in the three it serves itself (one is
	// shared too), but a dev server answers for its own
	if n := strings.Count(c, "respond @hidden 404\n\t@inside path_regexp ^/\\.well-known/(.*/)?\\.\n\trespond @inside 404"); n != 4 {
		t.Errorf("hidden files are kept back %d times, not 4:\n%s", n, c)
	}
	if c := caddyfile("/d", 8080, 0, []webSite{{Name: "x", Host: "x.localhost", Serve: "static", Root: "/w/x"}}, nil, nil); !strings.Contains(c, "http://x.localhost:8080 {") || !strings.Contains(c, "default_bind 127.0.0.1") || strings.Contains(c, "php_fastcgi") || !strings.Contains(c, "auto_https off") {
		t.Errorf("no PHP, port 8080:\n%s", c)
	}
	// an older Mac's drive takes a name with unseen letters in it for the
	// same file: they go before the rules look
	if strings.Contains(c, "uri path_regexp") {
		t.Errorf("letters go though the drive minds them:\n%s", c)
	}
	if c := caddyfile("/d", 80, 0, []webSite{{Name: "x", Host: "x.localhost", Serve: "static", Unseen: true, Root: "/w/x"}}, nil, nil); !strings.Contains(c, "\turi path_regexp (?i)%E2%80%(8[C-F]|A[A-E])|%E2%81%A[A-F]|%EF%BB%BF \"\"\n\t@hidden {") {
		t.Errorf("a project on an older Mac's drive:\n%s", c)
	}
	// PHP's source is never shown: not in a plain folder, nor in a project
	// whose PHP is gone (its front page says what to do), nor in a file
	// PHP doesn't run
	if n := strings.Count(caddyfile("/dk/data/caddy", 80, 0, sites, php, nil), "respond @phtml "); n != 3 {
		t.Errorf(".phtml files are kept back %d times, not 3", n)
	}
	if n := strings.Count(c, "respond @php "); n != 1 {
		t.Errorf("PHP's source is kept back %d times, not once (in landing):\n%s", n, c)
	}
	if c := caddyfile("/d", 80, 0, []webSite{{Name: "x", Host: "x.localhost", Serve: "static", NoPHP: true, Root: "/w/x"}}, nil, nil); !strings.Contains(c, "respond @php ") || !strings.Contains(c, "respond / ") {
		t.Errorf("a PHP project with no PHP:\n%s", c)
	}
	for folder, want := range map[string]string{"My_App 2!": "my-app-2", "Café": "caf", "商店": "site-61f96c", "-": "site-3973e0"} {
		if got := siteName(folder); got != want {
			t.Errorf("%s is at %s, not %s", folder, got, want)
		}
	}
	// a folder may be called anything: that's its files' place, and nothing
	// of Caddy's own
	c = caddyfile("/{k}", 80, 0, []webSite{{Name: "x", Host: "x.localhost", Serve: "static", Root: `/w/[a] {b} "c"`}}, nil, nil)
	for _, want := range []string{`root * "/w/[a] \{b\} \"c\""`, `root * "/\{k\}/index"`, `output file "/\{k\}/access.log"`, `storage file_system "/{k}/storage"`} {
		if !strings.Contains(c, want) {
			t.Errorf("folders with quotes and braces: no %s in\n%s", want, c)
		}
	}
	// HTTPS on 8443, and the database browsers
	tools := []toolSite{{Name: "adminer", Host: "adminer.localhost", Root: "/dk/data/caddy/adminer", PHP: "8.4.28"},
		{Name: "phpmyadmin", Host: "phpmyadmin.localhost", Root: "/dk/tools/phpmyadmin/5.2.3", PHP: "8.2.36", Deny: []string{"/setup*", "/libraries*"}}}
	c = caddyfile("/dk/data/caddy", 80, 8443, sites[:1], php, tools)
	for _, want := range []string{"auto_https disable_redirects\n\tlocal_certs\n\tskip_install_trust", "http://localhost, https://localhost:8443 {",
		"http://my-shop.localhost, https://my-shop.localhost:8443 {", "http://adminer.localhost, https://adminer.localhost:8443 {",
		"header Sec-Fetch-Site cross-site\n\t\tnot method GET HEAD", `respond @foreign "Refused: a request from another site." 403`,
		"@deny path /setup* /libraries*\n\trespond @deny 404", `root * "/dk/tools/phpmyadmin/5.2.3"`, "php_fastcgi " + php["8.2.36"] + " {"} {
		if !strings.Contains(c, want) {
			t.Errorf("HTTPS Caddyfile lacks %q:\n%s", want, c)
		}
	}
	if strings.Contains(c, "auto_https off") || strings.Contains(c, "http://:8101, https") {
		t.Errorf("HTTPS Caddyfile: auto_https off, or a share port over HTTPS:\n%s", c)
	}
	if got := caddyfile("/d", 80, 443, []webSite{{Name: "x", Host: "x.localhost", Serve: "static", Root: "/w/x"}}, nil, nil); !strings.Contains(got, "http://x.localhost, https://x.localhost {") {
		t.Errorf("HTTPS on 443:\n%s", got)
	}
}

func TestDBToolsAndHTTPS(t *testing.T) {
	s, _ := OpenAt(t.TempDir(), true)
	s.Update(func(st *Settings) {
		st.Active["mariadb"], st.Active["postgresql"], st.Active["adminer"], st.Active["phpmyadmin"] = "12.3.4", "19.0", "6.3.1", "5.2.3"
		st.Ports["mariadb"], st.WebPort = 3317, 8088
	})
	for tool, v := range map[string]string{"mariadb": "12.3.4", "postgresql": "19.0", "adminer": "6.3.1", "phpmyadmin": "5.2.3"} {
		os.MkdirAll(s.ToolDir(tool, v), 0o755)
		os.WriteFile(filepath.Join(s.ToolDir(tool, v), ".own-build"), []byte(v), 0o644)
	}
	// links: over http, then over HTTPS once it's on
	if u, _ := s.DBToolURL("adminer", "mariadb", "shop"); u != "http://adminer.localhost:8088/?db=shop&server=127.0.0.1%3A3317&username=root" {
		t.Errorf("Adminer link = %s", u)
	}
	if u, _ := s.DBToolURL("adminer", "postgresql", ""); u != "http://adminer.localhost:8088/?pgsql=127.0.0.1%3A5432&username=postgres" {
		t.Errorf("Adminer PostgreSQL link = %s", u)
	}
	if u, _ := s.DBToolURL("phpmyadmin", "mariadb", "shop"); u != "http://phpmyadmin.localhost:8088/index.php?db=shop&route=%2Fdatabase%2Fstructure" {
		t.Errorf("phpMyAdmin link = %s", u)
	}
	if _, err := s.DBToolURL("phpmyadmin", "postgresql", ""); err == nil {
		t.Error("phpMyAdmin opened PostgreSQL")
	}
	if err := s.SetHTTPS(true, 80); err == nil {
		t.Error("HTTPS on port 80 was accepted")
	}
	if err := s.SetHTTPS(true, 8088); err == nil {
		t.Error("HTTPS on the plain-http port was accepted")
	}
	s.SetHTTPS(true, 8443)
	if s.HTTPSPort() != 8443 || s.SiteURL("My Shop") != "https://my-shop.localhost:8443" {
		t.Errorf("HTTPS: port %d, %s", s.HTTPSPort(), s.SiteURL("My Shop"))
	}
	if u, _ := s.DBToolURL("phpmyadmin", "", ""); u != "https://phpmyadmin.localhost:8443/" {
		t.Errorf("phpMyAdmin over HTTPS = %s", u)
	}
	s.SetHTTPS(false, 0)
	if s.HTTPSPort() != 0 || s.SiteURL("x") != "http://x.localhost:8088" {
		t.Error("HTTPS off")
	}
	// what each browser is given
	root := filepath.Join(t.TempDir(), "adminer")
	adminer := filepath.Join(t.TempDir(), "it's", "adminer.php")
	os.MkdirAll(filepath.Dir(adminer), 0o755)
	os.WriteFile(adminer, []byte("<?php"), 0o644)
	if err := s.writeAdminer(root, adminer); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(root, "index.php"))
	for _, want := range []string{`"driver":"server","server":"127.0.0.1:3317","username":"root"`, `"driver":"pgsql","server":"127.0.0.1:5432","username":"postgres"`,
		`include '` + strings.ReplaceAll(filepath.ToSlash(adminer), "'", `\'`) + `';`, "function login($login, $password)", "['127.0.0.1', '::1']"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("Adminer's index.php lacks %q:\n%s", want, b)
		}
	}
	pma := t.TempDir()
	if err := s.writePMAConfig(pma); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(filepath.Join(pma, "config.inc.php"))
	for _, want := range []string{"'port' => '3317'", "'AllowNoPassword' => true", "'auth_type' => 'config'", "$cfg['VersionCheck'] = false;", "hex2bin('"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("phpMyAdmin's config lacks %q:\n%s", want, b)
		}
	}
	if strings.Contains(string(b), "'5432'") { // (its random secret may have those digits)
		t.Error("phpMyAdmin was given PostgreSQL")
	}
	// phpMyAdmin runs on the newest PHP it supports
	s.Update(func(st *Settings) { st.Active["php"] = "8.5.13" })
	for _, v := range []string{"8.5.13", "8.3.37", "8.2.36"} {
		os.MkdirAll(s.ToolDir("php", v), 0o755)
		os.WriteFile(filepath.Join(s.ToolDir("php", v), ".own-build"), []byte(v), 0o644)
	}
	pmaTool := catalog.Tool{Name: "phpmyadmin", Versions: []catalog.Build{{Version: "5.2.3", PHP: "8.3"}}}
	if got := s.phpFor(pmaTool, "5.2.3"); got != "8.3.37" {
		t.Errorf("phpMyAdmin's PHP = %q", got)
	}
	if got := s.phpFor(catalog.Tool{Name: "adminer", Versions: []catalog.Build{{Version: "6.3.1"}}}, "6.3.1"); got != "8.5.13" {
		t.Errorf("Adminer's PHP = %q", got)
	}
	if phpString(`a\'b`) != `'a\\\'b'` {
		t.Error(phpString(`a\'b`))
	}
}

func TestMySQLStandsIn(t *testing.T) {
	s, _ := OpenAt(t.TempDir(), true)
	installed := func(tool, v string) {
		s.Update(func(st *Settings) { st.Active[tool] = v })
		os.MkdirAll(s.ToolDir(tool, v), 0o755)
		os.WriteFile(filepath.Join(s.ToolDir(tool, v), ".own-build"), []byte(v), 0o644)
	}
	in := project.Info{Name: "shop", DBTool: "mariadb", Database: "shop", Needs: []project.Need{{Tool: "php"}, {Tool: "mariadb"}},
		Env: map[string]string{"DATABASE_URL": "mysql2://root@{dbhost}/shop"}}
	if got := s.withKitDB(in); got.DBTool != "mariadb" {
		t.Error("MySQL stood in with no MySQL")
	}
	installed("mysql", "8.4.13")
	s.Update(func(st *Settings) { st.Ports["mysql"] = 3316 })
	got := s.withKitDB(in)
	if got.DBTool != "mysql" || got.Needs[1].Tool != "mysql" || in.Needs[1].Tool != "mariadb" {
		t.Errorf("MySQL didn't stand in: %+v (the original: %+v)", got, in)
	}
	env, err := s.ProjectEnv(got)
	if err != nil || !strings.Contains(strings.Join(env, "\n"), "DATABASE_URL=mysql2://root@127.0.0.1:3316/shop") {
		t.Errorf("DATABASE_URL: %v %v", err, env)
	}
	installed("mariadb", "12.3.4")
	if s.withKitDB(in).DBTool != "mariadb" {
		t.Error("MySQL stood in with MariaDB there")
	}
	// phpMyAdmin numbers the kit's servers: MariaDB 1, MySQL 2
	installed("phpmyadmin", "5.2.3")
	if u, _ := s.DBToolURL("phpmyadmin", "mysql", "shop"); !strings.Contains(u, "server=2") || !strings.Contains(u, "db=shop") {
		t.Errorf("phpMyAdmin on MySQL = %s", u)
	}
	if u, _ := s.DBToolURL("phpmyadmin", "mariadb", ""); strings.Contains(u, "server=") {
		t.Errorf("phpMyAdmin on MariaDB = %s", u)
	}
	installed("adminer", "6.3.1")
	if u, _ := s.DBToolURL("adminer", "mysql", ""); !strings.Contains(u, "server=127.0.0.1%3A3316") {
		t.Errorf("Adminer on MySQL = %s", u)
	}
}

func TestApache(t *testing.T) {
	sites := []webSite{
		{Name: "blog", Host: "blog.localhost", Serve: "php", Root: "/dk/www/blog", PHP: "8.4.28", Apache: 3104},
		{Name: "landing", Host: "landing.localhost", Serve: "static", Root: "/dk/www/landing"},
	}
	php := phpAddresses([]string{"8.4.28"}, []int{9100})
	root := "/dk/tools/apache/2.4.71"
	build := apacheBuild{Program: root + "/bin/httpd.exe", Root: root, Modules: root + "/modules", MimeTypes: root + "/conf/mime.types"}
	conf := apacheConf(build, "/dk/data/apache", "/dk/logs", sites, php, func(m string) bool { return m != "remoteip" })
	for _, want := range []string{`ServerRoot "/dk/tools/apache/2.4.71"`, `LoadModule rewrite_module "/dk/tools/apache/2.4.71/modules/mod_rewrite.so"`,
		`LoadModule proxy_fcgi_module "/dk/tools/apache/2.4.71/modules/mod_proxy_fcgi.so"`, `TypesConfig "/dk/tools/apache/2.4.71/conf/mime.types"`,
		"Listen 127.0.0.1:3104", "<VirtualHost 127.0.0.1:3104>", "ServerName blog.localhost", "AllowOverride All\n\t\tCGIPassAuth On", `SetEnvIf X-Forwarded-Proto "^https$" HTTPS=on`,
		"<Proxy \"balancer://php-8.4.28/\">\n\tBalancerMember \"fcgi://127.0.0.1:9100\" flushpackets=auto", `<FilesMatch "(?i:\.php)$">` + "\n\t\tSetHandler \"proxy:balancer://php-8.4.28/\"",
		"ProxyFCGIBackendType GENERIC", `SCRIPT_FILENAME "$1"`, "Require all denied",
		`<DirectoryMatch "(?i)^/dk/www/blog/(.*/)?\.(?!well-known(/|$))">` + "\n\t\tRequire all denied", `<FilesMatch "^\.(?!well-known$)|\.(?i:phtml|pht)$">` + "\n\t\tRequire all denied"} {
		if !strings.Contains(conf, want) {
			t.Errorf("httpd.conf lacks %q:\n%s", want, conf)
		}
	}
	// with no .htaccess, a site's own addresses go to its index.php
	if strings.Contains(conf, "FallbackResource") {
		t.Errorf("blog's .htaccess doesn't decide alone:\n%s", conf)
	}
	sites[0].Front = true
	if conf := apacheConf(build, "/dk/data/apache", "/dk/logs", sites, php, func(m string) bool { return true }); !strings.Contains(conf, "FallbackResource /index.php") {
		t.Errorf("blog has no .htaccess, and its own addresses go nowhere:\n%s", conf)
	}
	odd := []webSite{{Name: "x", Host: "x.localhost", Serve: "php", Root: `/w/[a] "b"`, PHP: "8.4.28", Apache: 3105}}
	if conf := apacheConf(build, "/d", "/l", odd, php, func(m string) bool { return true }); !strings.Contains(conf, `DocumentRoot "/w/[a] \"b\""`) || !strings.Contains(conf, `<Directory "/w/?a] ?b?">`) || !strings.Contains(conf, `<DirectoryMatch "(?i)^/w/\[a\] \x22b\x22/`) {
		t.Errorf("a project's folder with quotes and brackets:\n%s", conf)
	}
	if strings.Contains(conf, "mpm_event") || strings.Contains(conf, "DefaultRuntimeDir") {
		t.Errorf("Windows' httpd.conf has the Mac's lines:\n%s", conf)
	}
	mac := apacheConf(apacheBuild{Program: "/usr/sbin/httpd", Root: "/usr", Modules: "/usr/libexec/apache2", MimeTypes: "/private/etc/apache2/mime.types", Unix: true},
		"/dk/data/apache", "/dk/logs", sites, php, func(m string) bool { return true })
	for _, want := range []string{`LoadModule mpm_event_module "/usr/libexec/apache2/mod_mpm_event.so"`, "LoadModule unixd_module", `DefaultRuntimeDir "/dk/data/apache"`, "ServerLimit 2", `TypesConfig "/private/etc/apache2/mime.types"`} {
		if !strings.Contains(mac, want) {
			t.Errorf("the Mac's httpd.conf lacks %q:\n%s", want, mac)
		}
	}
	if strings.Contains(conf, "landing") || strings.Contains(conf, "remoteip") || strings.Contains(conf, "Listen 0.0.0.0") || strings.Contains(conf, "Listen 80") {
		t.Errorf("httpd.conf serves more than it should:\n%s", conf)
	}
	c := caddyfile("/dk/data/caddy", 80, 0, sites, php, nil)
	if !strings.Contains(c, "http://blog.localhost {") || !strings.Contains(c, "respond @hidden 404") || !strings.Contains(c, "\tencode gzip\n\treverse_proxy 127.0.0.1:3104") || strings.Contains(c, "php_fastcgi") {
		t.Errorf("Caddy doesn't hand blog to Apache:\n%s", c)
	}
	s, _ := OpenAt(t.TempDir(), true)
	if s.ApacheServesPHP() || ApacheInKit && s.SetPHPServer(true) == nil {
		t.Error("Apache serves PHP without being in the kit")
	}
}

func TestWordPressAndXdebug(t *testing.T) {
	sample := "<?php\ndefine( 'DB_NAME', 'database_name_here' );\ndefine( 'DB_USER', 'username_here' );\ndefine( 'DB_PASSWORD', 'password_here' );\ndefine( 'DB_HOST', 'localhost' );\n" +
		"define( 'AUTH_KEY',         'put your unique phrase here' );\ndefine( 'NONCE_SALT',       'put your unique phrase here' );\n"
	c := wpConfig(sample, "my_shop", "127.0.0.1:3317")
	for _, want := range []string{"define( 'DB_NAME', 'my_shop' );", "define( 'DB_USER', 'root' );", "define( 'DB_PASSWORD', '' );", "define( 'DB_HOST', '127.0.0.1:3317' );"} {
		if !strings.Contains(c, want) {
			t.Errorf("wp-config lacks %q:\n%s", want, c)
		}
	}
	if strings.Contains(c, "put your unique phrase here") || strings.ContainsAny(wpSalt(), `'\`) || len(wpSalt()) != 64 {
		t.Errorf("keys: %s", c)
	}
	s, _ := OpenAt(t.TempDir(), true)
	dir := s.ToolDir("php", "8.4.28")
	os.MkdirAll(filepath.Join(dir, "ext"), 0o755)
	os.WriteFile(filepath.Join(dir, "php.ini"), []byte("[PHP]\r\n;zend_extension=xdebug\r\n"), 0o644)
	if s.XdebugOn("8.4.28") {
		t.Error("Xdebug on in a commented line")
	}
	os.WriteFile(filepath.Join(dir, "php.ini"), []byte("[PHP]\r\nzend_extension=xdebug\r\n"), 0o644)
	if !s.XdebugOn("8.4.28") {
		t.Error("Xdebug off")
	}
	if err := s.SetXdebug(context.Background(), "8.6.0", true, nil); err == nil {
		t.Error("Xdebug on a PHP that isn't there")
	}
	proj := t.TempDir()
	did, _ := s.SetUpVSCodeDebug(context.Background(), proj)
	b, _ := os.ReadFile(filepath.Join(proj, ".vscode", "launch.json"))
	if !strings.Contains(string(b), `"port": 9003`) || !strings.Contains(did, "wrote .vscode/launch.json") {
		t.Errorf("launch.json: %s / %s", did, b)
	}
	if did, _ := s.SetUpVSCodeDebug(context.Background(), proj); !strings.Contains(did, "already listens") {
		t.Errorf("a second time: %s", did)
	}
}

// A portable kit is found by each of its programs, wherever they are in it.
func TestPortableKit(t *testing.T) {
	kit := filepath.Join(t.TempDir(), "My Kit")
	for _, p := range []string{"own", "bin/own", "OWN DevKit.app/Contents/Helpers/own", "OWN DevKit.app/Contents/MacOS/OWN DevKit"} {
		exe := filepath.Join(kit, filepath.FromSlash(p))
		os.MkdirAll(filepath.Dir(exe), 0o755)
		os.Remove(filepath.Join(kit, "portable.txt"))
		if got := portableKit(exe); got != "" {
			t.Errorf("without portable.txt, %s is in %q", p, got)
		}
		os.WriteFile(filepath.Join(kit, "portable.txt"), nil, 0o644)
		if got := portableKit(exe); got != kit {
			t.Errorf("%s is in %q", p, got)
		}
	}
	// a tool in the kit isn't one of its programs
	if got := portableKit(filepath.Join(kit, "tools", "php", "8.4.1", "php")); got != "" {
		t.Errorf("a tool found a kit: %q", got)
	}
	for _, portable := range []bool{true, false} {
		s, err := OpenAt(kit, portable)
		if err != nil {
			t.Fatal(err)
		}
		env, _, err := s.Env(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		first := false
		for _, e := range env {
			if k, v, _ := strings.Cut(e, "="); strings.EqualFold(k, "PATH") {
				first = strings.HasPrefix(v, filepath.Join(kit, "bin")+string(os.PathListSeparator))
			}
		}
		if first != portable {
			t.Errorf("portable %v, and own first on PATH: %v", portable, first)
		}
	}
}

// A folder whose name would break PATH is refused in words, and nothing is put there.
func TestFolderName(t *testing.T) {
	bad := filepath.Join(t.TempDir(), "a"+string(os.PathListSeparator)+"b")
	if _, err := OpenAt(bad, false); err == nil || !strings.Contains(err.Error(), "another name") || fileExists(bad) {
		t.Fatal(err, fileExists(bad))
	}
	if _, err := OpenAt(filepath.Join(t.TempDir(), "Tom's (2) & co, ~x! 50%"), false); err != nil {
		t.Fatal(err)
	}
}
