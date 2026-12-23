package stack

// Apache, behind Caddy, for PHP projects that want their .htaccess rules
// (WordPress permalinks, older PHP apps). Caddy stays in front: it answers
// NAME.localhost, over HTTPS too, shares, logs every visit for Pulse, and
// forwards a PHP project to Apache, which serves it on a port of its own
// on 127.0.0.1, with AllowOverride All, its PHP through the kit's PHP
// workers (FastCGI, as Caddy does), and HTTPS=on when the visit came over
// HTTPS. php_value and php_flag lines in .htaccess are for mod_php, which
// the kit's PHP doesn't have: put those settings in php.ini. On Windows
// Apache comes with the kit; a Mac has its own.

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// apacheBuild is the Apache to run: its program, its own folder, and where
// its modules and its list of file types are.
type apacheBuild struct {
	Program, Root, Modules, MimeTypes string
	// Unix: how it handles visitors (its MPM) is a module too, and it goes
	// to the background unless it's told not to.
	Unix bool
}

func (a apacheBuild) has(module string) bool {
	return fileExists(filepath.Join(a.Modules, "mod_"+module+".so"))
}

// ApacheServesPHP says Apache serves PHP projects (it's turned on, and
// there).
func (s *Stack) ApacheServesPHP() bool {
	if s.Settings().PHPServer != "apache" {
		return false
	}
	_, err := s.apache()
	return err == nil
}

// SetPHPServer has Apache serve PHP projects, or Caddy itself.
func (s *Stack) SetPHPServer(apache bool) error {
	if apache {
		if _, err := s.apache(); err != nil {
			return err
		}
	}
	return s.Update(func(st *Settings) {
		st.PHPServer = map[bool]string{true: "apache", false: ""}[apache]
	})
}

// apacheModules are the modules it loads, of those its build has: what
// PHP through FastCGI needs, and what .htaccess files commonly use.
var apacheModules = []string{
	"authz_core", "authz_host", "authz_user", "authz_groupfile", "access_compat", "authn_core", "authn_file", "auth_basic",
	"alias", "allowmethods", "autoindex", "dir", "env", "expires", "filter", "headers", "log_config", "mime", "negotiation",
	"rewrite", "setenvif", "version", "remoteip",
	"proxy", "proxy_fcgi", "proxy_balancer", "slotmem_shm", "lbmethod_byrequests",
}

// apacheConf is Apache's settings: one virtual host per PHP project, on its
// own port, each version of PHP a balancer of the kit's PHP workers.
func apacheConf(a apacheBuild, data, logs string, sites []webSite, php map[string]string, has func(module string) bool) string {
	q := func(p string) string { return `"` + strings.ReplaceAll(filepath.ToSlash(p), `"`, `\"`) + `"` }
	// in <Directory>, [client] is one of six letters: ? stands for any
	glob := strings.NewReplacer("[", "?", "*", "?", `"`, "?")
	var b strings.Builder
	b.WriteString("# Written by OWN DevKit each time the web server starts: Apache, behind\n# Caddy, for PHP projects; it answers 127.0.0.1 only.\n")
	fmt.Fprintf(&b, "ServerRoot %s\nServerName localhost\nPidFile %s\nErrorLog %s\nLogLevel warn\n", q(a.Root), q(filepath.Join(data, "httpd.pid")), q(filepath.Join(logs, "apache-error.log")))
	b.WriteString("ThreadsPerChild 64\nAcceptFilter http none\nEnableSendfile off\nTimeout 300\nProxyTimeout 300\n\n")
	modules := apacheModules
	if a.Unix {
		// two processes of 64 are plenty here; what it keeps while it runs
		// goes in its data folder, not in the Mac's own
		fmt.Fprintf(&b, "DefaultRuntimeDir %s\n", q(data))
		modules = append([]string{"mpm_event", "unixd"}, modules...)
	}
	for _, m := range modules {
		if has(m) {
			fmt.Fprintf(&b, "LoadModule %s_module %s\n", m, q(filepath.Join(a.Modules, "mod_"+m+".so")))
		}
	}
	if a.Unix {
		b.WriteString("StartServers 1\nServerLimit 2\nMaxRequestWorkers 128\nMinSpareThreads 32\nMaxSpareThreads 128\n")
	}
	// PHP gets the script's plain path, as from Caddy; and on Windows,
	// Apache hands it over as /C:/..., which PHP can't open, so the slash goes
	b.WriteString("\nProxyFCGIBackendType GENERIC\nProxyFCGISetEnvIf \"reqenv('SCRIPT_FILENAME') =~ m#^/([A-Za-z]:/.*)$#\" SCRIPT_FILENAME \"$1\"\n")
	fmt.Fprintf(&b, "\nTypesConfig %s\nDirectoryIndex index.php index.html index.htm\n", q(a.MimeTypes))
	b.WriteString("<Directory />\n\tAllowOverride None\n\tRequire all denied\n</Directory>\n")
	b.WriteString("<Files \".ht*\">\n\tRequire all denied\n</Files>\n")
	// the visit came over HTTPS to Caddy: PHP is told so
	b.WriteString("SetEnvIf X-Forwarded-Proto \"^https$\" HTTPS=on\n")
	if has("remoteip") {
		b.WriteString("RemoteIPHeader X-Forwarded-For\nRemoteIPInternalProxy 127.0.0.1\n")
	}
	var versions []string
	for v := range php {
		versions = append(versions, v)
	}
	sort.Strings(versions)
	for _, v := range versions {
		// what a page sends bit by bit (live updates) goes on at once
		fmt.Fprintf(&b, "\n<Proxy \"balancer://php-%s/\">\n\tBalancerMember \"fcgi://%s\" flushpackets=auto\n</Proxy>\n", v, php[v])
	}
	for _, w := range sites {
		if w.Apache == 0 {
			continue
		}
		fmt.Fprintf(&b, "\n# %s\nListen 127.0.0.1:%d\n<VirtualHost 127.0.0.1:%d>\n\tServerName %s\n\tDocumentRoot %s\n", w.Name, w.Apache, w.Apache, w.Host, q(w.Root))
		if w.First {
			fmt.Fprintf(&b, "\tProxyFCGISetEnvIf \"true\" SERVER_NAME \"%s\"\n", w.Host) // (see writePHPFirst)
		}
		// PHP sees a login header (Authorization) too, as from Caddy
		front := ""
		if w.Front {
			front = "\t\tFallbackResource /index.php\n"
		}
		fmt.Fprintf(&b, "\t<Directory %s>\n\t\tOptions FollowSymLinks\n\t\tAllowOverride All\n\t\tCGIPassAuth On\n%s\t\tRequire all granted\n\t</Directory>\n", q(glob.Replace(w.Root)), front)
		// hidden names and PHP's source, by whatever name they're asked for:
		// Apache looks up the real one (.env may also be ENV~1 on Windows),
		// though not on a Mac, where wp-config.php is WP-CONFIG.PHP too
		fmt.Fprintf(&b, "\t<DirectoryMatch \"(?i)^%s/(.*/)?\\.(?!well-known(/|$))\">\n\t\tRequire all denied\n\t</DirectoryMatch>\n", strings.ReplaceAll(regexp.QuoteMeta(filepath.ToSlash(w.Root)), `"`, `\x22`))
		b.WriteString("\t<FilesMatch \"^\\.(?!well-known$)|\\.(?i:phtml|pht)$\">\n\t\tRequire all denied\n\t</FilesMatch>\n")
		fmt.Fprintf(&b, "\t<FilesMatch \"(?i:\\.php)$\">\n\t\tSetHandler \"proxy:balancer://php-%s/\"\n\t</FilesMatch>\n</VirtualHost>\n", w.PHP)
	}
	return b.String()
}

// startApache (re)starts Apache for the PHP projects it serves, before
// Caddy, which forwards to it.
func (s *Stack) startApache(sites []webSite, php map[string]string) error {
	n := 0
	for _, w := range sites {
		if w.Apache > 0 {
			n++
		}
	}
	if n == 0 {
		return nil
	}
	if err := apacheRuns(); err != nil {
		return err
	}
	a, err := s.apache()
	if err != nil {
		return err
	}
	data := s.DataDir("apache")
	os.MkdirAll(data, 0o755)
	conf := filepath.Join(data, "httpd.conf")
	if err := os.WriteFile(conf, []byte(apacheConf(a, data, filepath.Join(s.Root, "logs"), sites, php, a.has)), 0o644); err != nil {
		return err
	}
	os.Remove(filepath.Join(data, "httpd.pid"))
	args := []string{"-f", conf, "-d", a.Root}
	if a.Unix {
		args = append(args, "-D", "FOREGROUND")
	}
	if err := s.spawn("apache", nil, a.Program, args...); err != nil {
		return fmt.Errorf("Apache didn't start: %w", err)
	}
	return nil
}

// apacheAnswers waits until Apache answers, when it serves a project.
func (s *Stack) apacheAnswers(sites []webSite) error {
	for _, w := range sites {
		if w.Apache > 0 {
			if err := comesUp(context.Background(), "Apache", w.Apache, func() bool { return s.pidAlive("apache") }, 15*time.Second, s.logFile("apache")); err != nil {
				return fmt.Errorf("the PHP projects can't be shown: %w", err)
			}
			break
		}
	}
	return nil
}
