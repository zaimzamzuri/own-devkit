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
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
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
	First bool   // PHP reads first.php before its pages (see needsFirst)
	Proxy int    // its dev server's port, for proxy
	Share int    // its share port, 0 when it isn't shared
	Open  bool   // the share port answers on every network
	// Apache is the port Apache serves it on, behind Caddy, when Apache
	// serves PHP projects (0 otherwise).
	Apache   int
	ByApache bool // Apache serves it (at Apache, the port it gets when the web server starts)
	// Front says it has no .htaccess of its own: then Apache hands addresses
	// that aren't files to its index.php, as Caddy does (WordPress' own).
	Front bool
	// Unseen says its drive leaves out letters nobody sees when it compares
	// names, as older Macs' drives do.
	Unseen bool
}

// webPlan is every project's address, as things are now.
func (s *Stack) webPlan() []webSite {
	var out []webSite
	shares := s.Settings().Shares
	apache := s.ApacheServesPHP()
	mine := owners(s.Projects())
	for _, in := range project.Scan(s.Settings().Projects) {
		if mine[siteName(in.Name)] != in.Name {
			continue // (two sites with one address, and the web server doesn't start)
		}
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
				w.ByApache = true
				w.Front = !fileExists(filepath.Join(w.Root, ".htaccess")) && fileExists(filepath.Join(w.Root, "index.php"))
			}
		case "proxy":
			w.Proxy = s.ProjectPort(in.Name)
		}
		w.Unseen = skipsUnseen(w.Root)
		if sh := shares[in.Name]; sh.Network || sh.Public {
			w.Share, w.Open = sh.Port, sh.Network
		}
		w.First = w.Serve == "php" && needsFirst(w.Root, w.Share > 0)
		out = append(out, w)
	}
	return out
}

// firstInnerPort is where the ports of the web server's own parts begin:
// PHP's workers, and Apache for each project. Each start takes the ones that
// are free from there on (another kit, or a monitoring program, has some).
const firstInnerPort = 9100

// phpServer is the name of what serves a PHP version: its log's and PID
// file's.
func phpServer(version string) string { return phpProgram + "-" + version }

// phpAddresses is where each PHP version answers (FastCGI), in order.
func phpAddresses(versions []string, free []int) map[string]string {
	out := map[string]string{}
	for i, v := range versions {
		out[v] = fmt.Sprintf("127.0.0.1:%d", free[i])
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
	if err := s.writePHPFirst(sites); err != nil {
		return err
	}
	s.stopPIDs(phpProgram) // left by a web server that ended by itself, with the old PHP
	s.stopPIDs("apache")
	// Two kits may start in the same moment (when the computer does): the
	// second one picks its ports when the first one's are in use.
	turn, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if done, err := aloneAt(turn, filepath.Join(os.TempDir(), "own-devkit-ports.lock"), nil); err == nil {
		defer done()
	}
	free := freePorts(firstInnerPort, len(versions)+len(sites))
	php := phpAddresses(versions, free)
	for i := range sites {
		w := &sites[i]
		if w.ByApache {
			w.Apache = free[len(versions)+i]
		}
		if w.Share > 0 && !freeNow(w.Share) {
			w.Share = s.moveShare(w.Name)
		}
	}
	for _, v := range versions {
		dir := s.ToolDir("php", v)
		// A PHP put in while its list of trusted certificates couldn't be
		// fetched (v0.20.0 and older went on without it) gets it now.
		if !fileExists(filepath.Join(dir, "extras", "ssl", "cacert.pem")) {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			if s.phpCAList(ctx, dir) == nil {
				s.PHPIni(dir)
			}
			cancel()
		}
		// PHP's warnings and errors go to one log, for Pulse.
		SetPHPIni(dir, map[string]string{"log_errors": "On", "error_log": `"` + filepath.ToSlash(s.logFile("php-errors")) + `"`})
		if err := s.servePHP(v, dir, php[v]); err != nil {
			return fmt.Errorf("PHP %s's workers didn't start: %w", v, err)
		}
	}
	apache := s.startApache(sites, php)
	https := s.HTTPSPort()
	for name, page := range map[string]string{
		"index.html": indexPage(sites, tools, s.toolURL, false), "none.html": indexPage(sites, tools, s.toolURL, true), "down.html": downPage(),
	} {
		if err := os.WriteFile(filepath.Join(data, "index", name), []byte(page), 0o644); err != nil {
			return err
		}
	}
	if err := os.WriteFile(filepath.Join(data, "Caddyfile"), []byte(caddyfile(data, port, https, sites, php, tools)), 0o644); err != nil {
		return err
	}
	// (it comes up beside PHP and Apache, and holds a page until they're there)
	if err := s.spawn("caddy", []string{"XDG_DATA_HOME=" + data, "XDG_CONFIG_HOME=" + data}, filepath.Join(dir, "caddy"+exeSuffix),
		"run", "--config", filepath.Join(data, "Caddyfile"), "--adapter", "caddyfile"); err != nil {
		return err
	}
	// If one of them never answers, the other projects run all the same.
	if err := s.phpAnswers(versions, php); err != nil {
		return err
	}
	if apache == nil {
		apache = s.apacheAnswers(sites)
	}
	return apache
}

// phpAnswers waits until every PHP's workers answer: a page asked for
// sooner would only show an error, and a new PHP takes a few seconds the
// first time, while the system looks it over.
func (s *Stack) phpAnswers(versions []string, php map[string]string) error {
	for _, v := range versions {
		port, _ := strconv.Atoi(php[v][strings.LastIndex(php[v], ":")+1:])
		name := phpServer(v)
		if err := comesUp(context.Background(), "PHP "+v, port, func() bool { return s.pidAlive(name) }, 20*time.Second, s.logFile(name)); err != nil {
			return fmt.Errorf("the projects that use PHP %s can't be shown: %w", v, err)
		}
	}
	return nil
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
	defer s.oneService()()
	return s.restart(ctx, t)
}

// restart stops a service if it runs, and starts it (with oneService).
func (s *Stack) restart(ctx context.Context, t catalog.Tool) error {
	if s.ours(t) {
		if err := s.stop(ctx, t); err != nil {
			return err
		}
	}
	return s.start(ctx, t)
}

// webFollows starts the web server again when it runs and serves pages with
// a tool that changed: PHP, or one of the database browsers. Whether it
// runs is asked in turn: another program may have it stopped just now, to
// start it again.
func (s *Stack) webFollows(ctx context.Context, tool string) error {
	if !servesPages(tool) {
		return nil
	}
	defer s.oneService()()
	if caddy, err := catalog.Get("caddy"); err == nil && s.ours(caddy) {
		return s.restart(ctx, caddy)
	}
	return nil
}

func servesPages(tool string) bool { return tool == "php" || slices.Contains(DBTools, tool) }

// WebServes says whether the web server runs, and serves pages with a tool.
func (s *Stack) WebServes(tool string) bool {
	caddy, err := catalog.Get("caddy")
	return servesPages(tool) && err == nil && s.ours(caddy)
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
func caddyfile(data string, port, https int, sites []webSite, php map[string]string, tools []toolSite) string {
	addr := func(host string) string {
		a := hostPort(host, port)
		if https > 0 {
			a += ", " + httpsAddr(host, https)
		}
		return a
	}
	// a folder may have any name: "quoted" on a Mac, or with {braces}, which
	// Caddy would take for one of its own words (in all but its storage)
	named := strings.NewReplacer(`"`, `\"`, `{`, `\{`, `}`, `\}`)
	q := func(p string) string { return `"` + named.Replace(filepath.ToSlash(p)) + `"` }
	// ports a Mac only gives on every address: other computers are turned
	// away, so only this one gets an answer, as with 127.0.0.1
	bind, here := "\tdefault_bind 127.0.0.1\n", ""
	if everywhere(port) || everywhere(https) {
		bind, here = "", "\t@away not remote_ip 127.0.0.0/8 ::1\n\tabort @away\n"
	}
	logTo := fmt.Sprintf("\tlog {\n\t\toutput file %s {\n\t\t\troll_size 10MiB\n\t\t\troll_keep 2\n\t\t}\n\t\tformat json\n\t}\n", q(filepath.Join(data, "access.log")))
	handle := func(b *strings.Builder, w webSite, shared bool) {
		site := "" // at a shared address, PHP is told the project's own
		if shared {
			site = "\t\theader_up " + siteHeader + " " + ownAddresses(w.Host, port, https) + "\n"
		}
		runs := w.Serve == "php" && php[w.PHP] != ""
		if w.Serve != "proxy" {
			b.WriteString(guard(w, runs))
		}
		if w.Apache > 0 {
			// Apache serves it (its .htaccess rules work), told by the
			// X-Forwarded headers Caddy adds how the visit came
			fmt.Fprintf(b, "\tencode gzip\n\treverse_proxy 127.0.0.1:%d%s\n", w.Apache, block(site+holds))
			return
		}
		switch w.Serve {
		case "proxy":
			// The dev server sees its own address, so Vite and friends
			// answer whatever name the visit came by.
			fmt.Fprintf(b, "\treverse_proxy 127.0.0.1:%d {\n\t\theader_up Host {upstream_hostport}\n\t}\n", w.Proxy)
			// one that isn't running says so (to people, not to programs), in
			// a page that opens it when it is; its looks aren't visits
			fmt.Fprintf(b, "\thandle_errors 502 {\n\t\t@page {\n\t\t\tmethod GET\n\t\t\theader Accept *text/html*\n\t\t}\n\t\thandle @page {\n\t\t\troot * %s\n\t\t\trewrite * /down.html\n\t\t\tfile_server {\n\t\t\t\tstatus 502\n\t\t\t}\n\t\t}\n\t}\n"+
				"\t@look header X-OWN-DevKit look\n\tlog_skip @look\n", q(filepath.Join(data, "index")))
		default:
			fmt.Fprintf(b, "\troot * %s\n\tencode gzip\n", q(w.Root))
			if runs {
				if shared {
					site += "\t\tenv SERVER_NAME " + w.Host + "\n" // (see writePHPFirst)
				}
				b.WriteString(fastCGI(php[w.PHP], site))
			}
			b.WriteString("\tfile_server\n")
		}
	}
	var b strings.Builder
	tls := "\tauto_https off\n"
	if https > 0 {
		tls = "\tauto_https disable_redirects\n\tlocal_certs\n\tskip_install_trust\n"
	}
	fmt.Fprintf(&b, "# Written by OWN DevKit each time the web server starts.\n{\n\tadmin off\n%s\tpersist_config off\n%s\tgrace_period 1s\n\tstorage file_system \"%s\"\n"+
		// a public link's tunnel, on this computer, says how a visit came
		"\tservers {\n\t\ttrusted_proxies static 127.0.0.1/32 ::1/128\n\t}\n}\n\n", tls, bind, strings.ReplaceAll(filepath.ToSlash(filepath.Join(data, "storage")), `"`, `\"`))
	index := q(filepath.Join(data, "index"))
	fmt.Fprintf(&b, "%s {\n%s\troot * %s\n\tfile_server\n}\n", addr("localhost"), here, index)
	fmt.Fprintf(&b, "\n# an address with no project\nhttp://:%d {\n%s\troot * %s\n\trewrite * /none.html\n\tfile_server {\n\t\tstatus 404\n\t}\n}\n", port, here, index)
	for _, w := range tools {
		fmt.Fprintf(&b, "\n# %s, on this PC only\n%s {\n%s", w.Name, addr(w.Host), here)
		// another site's page can't make it change anything
		b.WriteString("\t@foreign {\n\t\theader Sec-Fetch-Site cross-site\n\t\tnot method GET HEAD\n\t}\n\trespond @foreign \"Refused: a request from another site.\" 403\n")
		if len(w.Deny) > 0 {
			fmt.Fprintf(&b, "\t@deny path %s\n\trespond @deny 404\n", strings.Join(w.Deny, " "))
		}
		fmt.Fprintf(&b, "\troot * %s\n\tencode gzip\n%s\tfile_server\n}\n", q(w.Root), fastCGI(php[w.PHP], ""))
	}
	for _, w := range sites {
		fmt.Fprintf(&b, "\n%s {\n%s%s", addr(w.Host), here, logTo)
		handle(&b, w, false)
		b.WriteString("}\n")
		if w.Share > 0 {
			bind := "127.0.0.1" // for its tunnel only
			if w.Open {
				bind = "0.0.0.0"
			}
			fmt.Fprintf(&b, "\n# %s, shared\nhttp://:%d {\n\tbind %s\n%s", w.Name, w.Share, bind, logTo)
			handle(&b, w, true)
			b.WriteString("}\n")
		}
	}
	return b.String()
}

// holds has a page wait up to three seconds for PHP or Apache, which may
// just be starting. A page they were already at is never asked for again,
// as Caddy would: one that crashes PHP would end each worker in turn.
const holds = "\t\tlb_try_duration 3s\n\t\tlb_retry_match {\n\t\t\tmethod NONE\n\t\t}\n"

// fastCGI passes PHP pages to a version's workers. What a page prints bit by
// bit (a long job's progress) shows as it comes.
func fastCGI(php, more string) string {
	return "\tphp_fastcgi " + php + block(more+"\t\tflush_interval -1\n"+holds) + "\n"
}

// block is a directive's settings in the Caddyfile, if it has any.
func block(settings string) string {
	if settings == "" {
		return ""
	}
	return " {\n" + settings + "\t}"
}

// siteName is a project folder's name as a host name: my_App 2 → my-app-2.
// One with nothing in it a host name can have (商店) gets one made for it.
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
	name := strings.Trim(string(out), "-")
	if name == "" {
		sum := sha256.Sum256([]byte(folder))
		name = "site-" + hex.EncodeToString(sum[:3])
	}
	return name
}

// owners says which project has each address. Two folders' names may make
// the same one (My Shop and my-shop): the one that's called so has it, or
// else the first.
func owners(names []string) map[string]string {
	of := map[string]string{}
	for _, n := range names {
		host := siteName(n)
		if _, taken := of[host]; !taken || n == host {
			of[host] = n
		}
	}
	return of
}

// Twin is the project that has the address a folder's name makes, when
// that's another one.
func (s *Stack) Twin(name string) string {
	if o := owners(s.Projects())[siteName(name)]; o != name {
		return o
	}
	return ""
}

// SameAddress says that a project can't have its address, which its twin has.
func SameAddress(name, twin string) error {
	return fmt.Errorf("%s.localhost is the address of %s already: give one of the two folders another name", siteName(name), twin)
}

// guard keeps back what's nobody's to read, least of all through a public
// link: .env, .git and other hidden names, and PHP's source where nothing
// runs it (there may be passwords in it), also by a name Windows takes for
// the same: wp-config.php. and "wp-config.php ". Short names such as ENV~1
// are refused by Caddy itself, and by Apache's own rules.
func guard(w webSite, runs bool) string {
	g := ""
	if w.Unseen {
		// what the drive leaves out, before the rules look: the zero-width
		// joiner and its like (U+200C to 200F, 202A to 202E, 206A to 206F,
		// FEFF), as an address has them
		g = "\turi path_regexp (?i)%E2%80%(8[C-F]|A[A-E])|%E2%81%A[A-F]|%EF%BB%BF \"\"\n"
	}
	g += "\t@hidden {\n\t\tpath */.*\n\t\tnot path /.well-known /.well-known/*\n\t}\n\trespond @hidden 404\n" +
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

// pageHead starts the web server's own pages, with their title.
const pageHead = `<!doctype html><html lang="en"><meta charset="utf-8"><title>%[1]s</title><meta name="viewport" content="width=device-width,initial-scale=1">
<style>:root{color-scheme:light dark;--bg:#faf9f7;--ink:#1b1d21;--link:#a63a1b}@media(prefers-color-scheme:dark){:root{--bg:#0a0b0d;--ink:#eceff3;--link:#ff8a6b}}
body{font:16px/1.5 system-ui,sans-serif;max-width:40rem;margin:3rem auto;padding:0 1rem;background:var(--bg);color:var(--ink)}a{color:var(--link)}li{margin:.3rem 0}</style>
<h1>%[1]s</h1>`

// downPage is shown for a project whose dev server isn't running (or is just
// starting): it looks every second, and opens the project when it's there.
// Someone at a shared address isn't told to press Run.
func downPage() string {
	return fmt.Sprintf(pageHead, "This project isn't running") +
		`<p id="run" hidden>Press <b>Run</b> on it in OWN DevKit.</p><p>As soon as it's up, it opens here by itself.</p>
<script>
run.hidden = !location.hostname.endsWith('.localhost')
setInterval(async () => {
  if (document.hidden) return
  try { if ((await fetch(location.href, { cache: 'no-store', headers: { 'X-OWN-DevKit': 'look' } })).status !== 502) location.reload() } catch {}
}, 1000)
</script>`
}

// indexPage lists the projects, at http://localhost; with none, for an
// address that has no project.
func indexPage(sites []webSite, tools []toolSite, urlOf func(string) string, none bool) string {
	var b strings.Builder
	title := "OWN DevKit"
	if none {
		title = "No project at this address"
	}
	fmt.Fprintf(&b, pageHead, title)
	if none {
		b.WriteString("<p>OWN DevKit serves each folder in your projects folder at its own name: a folder called <b>shop</b> is at shop.localhost. If this one is new, press Run on it in OWN DevKit.</p>")
	}
	b.WriteString("<p>Your projects:</p><ul>")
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
