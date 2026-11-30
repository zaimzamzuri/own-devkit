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
	Proxy int    // its dev server's port, for proxy
	Share int    // its share port, 0 when it isn't shared
	Open  bool   // the share port answers on every network
}

// webPlan is every project's address, as things are now.
func (s *Stack) webPlan() []webSite {
	var out []webSite
	shares := s.Settings().Shares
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
				w.Serve = "static"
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
	seen := map[string]bool{}
	var versions []string
	for _, w := range sites {
		if w.PHP != "" && !seen[w.PHP] {
			seen[w.PHP] = true
			versions = append(versions, w.PHP)
		}
	}
	sort.Strings(versions)
	workers := phpWorkerPorts(versions)
	for _, v := range versions {
		dir := s.ToolDir("php", v)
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
	if err := os.WriteFile(filepath.Join(data, "index", "index.html"), []byte(indexPage(sites, port)), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(data, "Caddyfile"), []byte(caddyfile(data, port, sites, workers)), 0o644); err != nil {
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
	if s.ours(t) {
		if err := s.Stop(ctx, t); err != nil {
			return err
		}
	}
	return s.Start(ctx, t)
}

func hostPort(name string, port int) string {
	if port == 80 {
		return "http://" + name
	}
	return fmt.Sprintf("http://%s:%d", name, port)
}

// caddyfile is the web server's settings.
func caddyfile(data string, port int, sites []webSite, php map[string][]string) string {
	q := func(p string) string { return `"` + filepath.ToSlash(p) + `"` }
	logTo := fmt.Sprintf("\tlog {\n\t\toutput file %s {\n\t\t\troll_size 10MiB\n\t\t\troll_keep 2\n\t\t}\n\t\tformat json\n\t}\n", q(filepath.Join(data, "access.log")))
	handle := func(b *strings.Builder, w webSite) {
		switch w.Serve {
		case "proxy":
			// The dev server sees its own address, so Vite and friends
			// answer whatever name the visit came by.
			fmt.Fprintf(b, "\treverse_proxy 127.0.0.1:%d {\n\t\theader_up Host {upstream_hostport}\n\t}\n", w.Proxy)
		default:
			fmt.Fprintf(b, "\troot * %s\n\tencode gzip\n", q(w.Root))
			if w.Serve == "php" && len(php[w.PHP]) > 0 {
				fmt.Fprintf(b, "\tphp_fastcgi %s\n", strings.Join(php[w.PHP], " "))
			}
			b.WriteString("\tfile_server\n")
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# Written by OWN DevKit each time the web server starts.\n{\n\tadmin off\n\tauto_https off\n\tpersist_config off\n\tdefault_bind 127.0.0.1\n\tstorage file_system %s\n}\n\n", q(filepath.Join(data, "storage")))
	fmt.Fprintf(&b, "%s {\n\troot * %s\n\tfile_server\n}\n", hostPort("localhost", port), q(filepath.Join(data, "index")))
	for _, w := range sites {
		fmt.Fprintf(&b, "\n%s {\n%s", hostPort(w.Host, port), logTo)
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

// SiteURL is where a project is served.
func (s *Stack) SiteURL(project string) string {
	return hostPort(siteName(project)+".localhost", s.Settings().WebPort)
}

func indexPage(sites []webSite, port int) string {
	var b strings.Builder
	b.WriteString(`<!doctype html><meta charset="utf-8"><title>OWN DevKit</title><meta name="viewport" content="width=device-width,initial-scale=1">
<style>body{font:16px/1.5 system-ui,sans-serif;max-width:40rem;margin:3rem auto;padding:0 1rem;background:#0a0b0d;color:#eceff3}a{color:#ff8a6b}li{margin:.3rem 0}</style>
<h1>OWN DevKit</h1><p>Your projects:</p><ul>`)
	for _, w := range sites {
		u := hostPort(w.Host, port)
		fmt.Fprintf(&b, `<li><a href="%s">%s</a></li>`, u, u)
	}
	if len(sites) == 0 {
		b.WriteString("<li>None yet: make one in OWN DevKit, or put a folder in the projects folder.</li>")
	}
	b.WriteString("</ul>")
	return b.String()
}
