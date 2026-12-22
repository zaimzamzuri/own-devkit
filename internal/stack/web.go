package stack

// The web server. Caddy gives every project an address of its own,
// http://NAME.localhost: a PHP project through PHP's FastCGI workers for
// the PHP version that project uses (several versions side by side), a
// static one as files, and the rest by forwarding to their dev server. A
// shared project also answers on a port of its own: on every network when
// it's shared there, or on this PC only for its public link's tunnel.
// Each visit is logged, for Pulse.

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
	"github.com/zaimzamzuri/own-devkit/internal/project"
)

// webSite is one project's address.
type webSite struct {
	Name  string // its folder
	Host  string // shop.localhost
	Serve string // php, static, proxy
	Root  string
	PHP   string // PHP version, for php
	NoPHP bool   // it's PHP, and there's none to run it
	Proxy int    // its dev server's port, for proxy
	Share int    // its share port, 0 when it isn't shared
	Open  bool   // the share port answers on every network
	// Apache is the port Apache serves it on, behind Caddy, when Apache
	// serves PHP projects (0 otherwise).
	Apache int
}

// webPlan is every project's address, as things are now.
func (s *Stack) webPlan() []webSite {
	var out []webSite
	shares := s.Settings().Shares
	apache := s.ApacheServesPHP()
	for _, in := range project.Scan(s.Settings().Projects) {
		w := webSite{Name: in.Name, Host: siteName(in.Name) + ".localhost", Serve: in.Serve, Root: in.Root}
		switch in.Serve {
		case "":
			if in.Kind != "folder" {
				continue
			}
			w.Serve, w.Root = "static", in.Dir // a plain folder: its files
		case "php":
			if w.PHP = s.versionFor("php", in.Dir); w.PHP == "" {
				w.Serve, w.NoPHP = "static", true
			} else if apache {
				w.Apache = s.ProjectPort(in.Name)
			}
		case "proxy":
			w.Proxy = s.ProjectPort(in.Name)
		}
		if sh := shares[in.Name]; sh.Network || sh.Public {
			w.Share, w.Open = sh.Port, sh.Network
		}
		out = append(out, w)
	}
	return out
}

// phpWorkerPorts are the FastCGI addresses for each PHP version, in order.
func phpWorkerPorts(versions []string) map[string][]string {
	out := map[string][]string{}
	for i, v := range versions {
		for j := 0; j < phpWorkers; j++ {
			out[v] = append(out[v], fmt.Sprintf("127.0.0.1:%d", 9100+10*i+j))
		}
	}
	return out
}

// startWeb starts PHP's workers for every PHP version a project uses, then
// Caddy with settings for every project.
func (s *Stack) startWeb(dir string, port int) error {
	data := s.DataDir("caddy")
	os.MkdirAll(filepath.Join(data, "index"), 0o755)
	os.MkdirAll(s.Settings().Projects, 0o755)
	sites := s.webPlan()
	tools := s.toolSites(sites)
	seen := map[string]bool{}
	var versions []string
	for _, v := range append(phpOf(sites), phpOfTools(tools)...) {
		if v != "" && !seen[v] {
			seen[v] = true
			versions = append(versions, v)
		}
	}
	sort.Strings(versions)
	workers := phpWorkerPorts(versions)
	for _, v := range versions {
		dir := s.ToolDir("php", v)
		// A PHP put in while its list of trusted certificates couldn't be
		// fetched (v0.20.0 and older went on without it) gets it now.
		if !fileExists(filepath.Join(dir, "extras", "ssl", "cacert.pem")) {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			if s.phpCAList(ctx, dir) == nil {
				PHPIni(dir)
			}
			cancel()
		}
		// PHP's warnings and errors go to one log, for Pulse.
		SetPHPIni(dir, map[string]string{"log_errors": "On", "error_log": `"` + filepath.ToSlash(s.logFile("php-errors")) + `"`})
		for j, addr := range workers[v] {
			// PHP_FCGI_MAX_REQUESTS=0: on Windows a worker would otherwise
			// quit after 500 requests, with nothing to start it again.
			if err := s.spawn(fmt.Sprintf("php-cgi-%s-%d", v, j), []string{"PHP_FCGI_MAX_REQUESTS=0", "PHPRC=" + dir},
				filepath.Join(dir, "php-cgi"+exeSuffix), "-b", addr); err != nil {
				return fmt.Errorf("PHP %s's workers didn't start: %w", v, err)
			}
		}
	}
	if err := s.startApache(sites, workers); err != nil {
		return err
	}
	https := s.HTTPSPort()
	if err := os.WriteFile(filepath.Join(data, "index", "index.html"), []byte(indexPage(sites, tools, s.toolURL)), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(data, "Caddyfile"), []byte(caddyfile(data, port, https, sites, workers, tools)), 0o644); err != nil {
		return err
	}
	return s.spawn("caddy", []string{"XDG_DATA_HOME=" + data, "XDG_CONFIG_HOME=" + data}, filepath.Join(dir, "caddy"+exeSuffix),
		"run", "--config", filepath.Join(data, "Caddyfile"), "--adapter", "caddyfile")
}

// RefreshWeb has the web server pick up projects as they are now (a dev
// server's port, a share): it's started, installing Caddy first if need
// be, or restarted.
func (s *Stack) RefreshWeb(ctx context.Context) error {
	t, err := catalog.Get("caddy")
	if err != nil {
		return err
	}
	if s.Active("caddy") == "" {
		if _, err := s.ensureTool(ctx, t, "", nil); err != nil {
			return err
		}
	}
	s.svcMu.Lock()
	defer s.svcMu.Unlock()
	if s.ours(t) {
		if err := s.stop(ctx, t); err != nil {
			return err
		}
	}
	return s.start(ctx, t)
}

func hostPort(name string, port int) string {
	if port == 80 {
		return "http://" + name
	}
	return fmt.Sprintf("http://%s:%d", name, port)
}

func phpOf(sites []webSite) (v []string) {
	for _, w := range sites {
		v = append(v, w.PHP)
	}
	return v
}

func phpOfTools(tools []toolSite) (v []string) {
	for _, w := range tools {
		v = append(v, w.PHP)
	}
	return v
}

// caddyfile is the web server's settings. With HTTPS on (https is its
// port), each site also answers over HTTPS, with a certificate from the
// web server's own authority, which it never installs anywhere itself.
func caddyfile(data string, port, https int, sites []webSite, php map[string][]string, tools []toolSite) string {
	addr := func(host string) string {
		a := hostPort(host, port)
		if https > 0 {
			a += ", " + httpsAddr(host, https)
		}
		return a
	}
	q := func(p string) string { return `"` + filepath.ToSlash(p) + `"` }
	logTo := fmt.Sprintf("\tlog {\n\t\toutput file %s {\n\t\t\troll_size 10MiB\n\t\t\troll_keep 2\n\t\t}\n\t\tformat json\n\t}\n", q(filepath.Join(data, "access.log")))
	handle := func(b *strings.Builder, w webSite) {
		runs := w.Serve == "php" && len(php[w.PHP]) > 0
		if w.Serve != "proxy" {
			b.WriteString(guard(w, runs))
		}
		if w.Apache > 0 {
			// Apache serves it (its .htaccess rules work), told by the
			// X-Forwarded headers Caddy adds how the visit came
			fmt.Fprintf(b, "\tencode gzip\n\treverse_proxy 127.0.0.1:%d\n", w.Apache)
			return
		}
		switch w.Serve {
		case "proxy":
			// The dev server sees its own address, so Vite and friends
			// answer whatever name the visit came by.
			fmt.Fprintf(b, "\treverse_proxy 127.0.0.1:%d {\n\t\theader_up Host {upstream_hostport}\n\t}\n", w.Proxy)
		default:
			fmt.Fprintf(b, "\troot * %s\n\tencode gzip\n", q(w.Root))
			if runs {
				fmt.Fprintf(b, "\tphp_fastcgi %s\n", strings.Join(php[w.PHP], " "))
			}
			b.WriteString("\tfile_server\n")
		}
	}
	var b strings.Builder
	tls := "\tauto_https off\n"
	if https > 0 {
		tls = "\tauto_https disable_redirects\n\tlocal_certs\n\tskip_install_trust\n"
	}
	fmt.Fprintf(&b, "# Written by OWN DevKit each time the web server starts.\n{\n\tadmin off\n%s\tpersist_config off\n\tdefault_bind 127.0.0.1\n\tstorage file_system %s\n}\n\n", tls, q(filepath.Join(data, "storage")))
	fmt.Fprintf(&b, "%s {\n\troot * %s\n\tfile_server\n}\n", addr("localhost"), q(filepath.Join(data, "index")))
	for _, w := range tools {
		fmt.Fprintf(&b, "\n# %s, on this PC only\n%s {\n", w.Name, addr(w.Host))
		// another site's page can't make it change anything
		b.WriteString("\t@foreign {\n\t\theader Sec-Fetch-Site cross-site\n\t\tnot method GET HEAD\n\t}\n\trespond @foreign \"Refused: a request from another site.\" 403\n")
		if len(w.Deny) > 0 {
			fmt.Fprintf(&b, "\t@deny path %s\n\trespond @deny 404\n", strings.Join(w.Deny, " "))
		}
		fmt.Fprintf(&b, "\troot * %s\n\tencode gzip\n\tphp_fastcgi %s\n\tfile_server\n}\n", q(w.Root), strings.Join(php[w.PHP], " "))
	}
	for _, w := range sites {
		fmt.Fprintf(&b, "\n%s {\n%s", addr(w.Host), logTo)
		handle(&b, w)
		b.WriteString("}\n")
		if w.Share > 0 {
			bind := "127.0.0.1" // for its tunnel only
			if w.Open {
				bind = "0.0.0.0"
			}
			fmt.Fprintf(&b, "\n# %s, shared\nhttp://:%d {\n\tbind %s\n%s", w.Name, w.Share, bind, logTo)
			handle(&b, w)
			b.WriteString("}\n")
		}
	}
	return b.String()
}

// siteName is a project folder's name as a host name: my_App 2 → my-app-2.
func siteName(folder string) string {
	var out []rune
	for _, r := range strings.ToLower(folder) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			out = append(out, r)
		default:
			if len(out) > 0 && out[len(out)-1] != '-' {
				out = append(out, '-')
			}
		}
	}
	return strings.Trim(string(out), "-")
}

// guard keeps back what's nobody's to read, least of all through a public
// link: .env, .git and other hidden names, and PHP's source where nothing
// runs it (there may be passwords in it), also by a name Windows takes for
// the same: wp-config.php. and "wp-config.php ". Short names such as ENV~1
// are refused by Caddy itself, and by Apache's own rules.
func guard(w webSite, runs bool) string {
	g := "\t@hidden {\n\t\tpath */.*\n\t\tnot path /.well-known /.well-known/*\n\t}\n\trespond @hidden 404\n" +
		"\t@inside path_regexp ^/\\.well-known/(.*/)?\\.\n\trespond @inside 404\n"
	if runs {
		return g + "\t@phtml path_regexp \"(?i)\\.(phtml|pht)[. ]*(/|$)\"\n\trespond @phtml \"PHP runs the files here that end in .php, not .phtml.\" 404\n"
	}
	const say = `"This page needs PHP: press Run on the project in OWN DevKit, and it's added." 503`
	g += "\t@php path_regexp \"(?i)\\.(php|phtml|pht)[. ]*(/|$)\"\n\trespond @php " + say + "\n"
	if w.NoPHP {
		g += "\trespond / " + say + "\n"
	}
	return g
}

// SiteURL is where a project is served (over HTTPS when that's on).
func (s *Stack) SiteURL(project string) string {
	return s.toolURL(siteName(project) + ".localhost")
}

func indexPage(sites []webSite, tools []toolSite, urlOf func(string) string) string {
	var b strings.Builder
	b.WriteString(`<!doctype html><meta charset="utf-8"><title>OWN DevKit</title><meta name="viewport" content="width=device-width,initial-scale=1">
<style>body{font:16px/1.5 system-ui,sans-serif;max-width:40rem;margin:3rem auto;padding:0 1rem;background:#0a0b0d;color:#eceff3}a{color:#ff8a6b}li{margin:.3rem 0}</style>
<h1>OWN DevKit</h1><p>Your projects:</p><ul>`)
	for _, w := range sites {
		u := urlOf(w.Host)
		fmt.Fprintf(&b, `<li><a href="%s">%s</a></li>`, u, u)
	}
	if len(sites) == 0 {
		b.WriteString("<li>None yet: make one in OWN DevKit, or put a folder in the projects folder.</li>")
	}
	b.WriteString("</ul>")
	if len(tools) > 0 {
		b.WriteString("<p>Your databases:</p><ul>")
		for _, w := range tools {
			u := urlOf(w.Host)
			fmt.Fprintf(&b, `<li><a href="%s">%s</a></li>`, u, u)
		}
		b.WriteString("</ul>")
	}
	return b.String()
}
