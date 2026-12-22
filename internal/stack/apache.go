package stack

// Apache, behind Caddy, for PHP projects that want their .htaccess rules
// (WordPress permalinks, older PHP apps). Caddy stays in front: it answers
// NAME.localhost, over HTTPS too, shares, logs every visit for Pulse, and
// forwards a PHP project to Apache, which serves it on a port of its own
// on 127.0.0.1, with AllowOverride All, its PHP through the kit's PHP
// workers (FastCGI, as Caddy does), and HTTPS=on when the visit came over
// HTTPS. php_value and php_flag lines in .htaccess are for mod_php, which
// Windows' PHP doesn't have: put those settings in php.ini.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// ApacheServesPHP says Apache serves PHP projects (it's turned on, and in
// the kit).
func (s *Stack) ApacheServesPHP() bool {
	return s.Settings().PHPServer == "apache" && s.Active("apache") != ""
}

// SetPHPServer has Apache serve PHP projects, or Caddy itself.
func (s *Stack) SetPHPServer(apache bool) error {
	if apache && s.Active("apache") == "" {
		return errors.New("add Apache first")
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
func apacheConf(root, data, logs string, sites []webSite, workers map[string][]string, has func(module string) bool) string {
	q := func(p string) string { return `"` + filepath.ToSlash(p) + `"` }
	var b strings.Builder
	b.WriteString("# Written by OWN DevKit each time the web server starts: Apache, behind\n# Caddy, for PHP projects; it answers 127.0.0.1 only.\n")
	fmt.Fprintf(&b, "ServerRoot %s\nServerName localhost\nPidFile %s\nErrorLog %s\nLogLevel warn\n", q(root), q(filepath.Join(data, "httpd.pid")), q(filepath.Join(logs, "apache-error.log")))
	b.WriteString("ThreadsPerChild 64\nAcceptFilter http none\nEnableSendfile off\nTimeout 300\nProxyTimeout 300\n\n")
	for _, m := range apacheModules {
		if has(m) {
			fmt.Fprintf(&b, "LoadModule %s_module modules/mod_%s.so\n", m, m)
		}
	}
	// PHP's FastCGI workers aren't PHP-FPM; and on Windows, Apache hands
	// them the script as /C:/..., which PHP can't open, so the slash goes
	b.WriteString("\nProxyFCGIBackendType GENERIC\nProxyFCGISetEnvIf \"reqenv('SCRIPT_FILENAME') =~ m#^/([A-Za-z]:/.*)$#\" SCRIPT_FILENAME \"$1\"\n")
	b.WriteString("\nTypesConfig conf/mime.types\nDirectoryIndex index.php index.html index.htm\n")
	b.WriteString("<Directory />\n\tAllowOverride None\n\tRequire all denied\n</Directory>\n")
	b.WriteString("<Files \".ht*\">\n\tRequire all denied\n</Files>\n")
	// the visit came over HTTPS to Caddy: PHP is told so
	b.WriteString("SetEnvIf X-Forwarded-Proto \"^https$\" HTTPS=on\n")
	if has("remoteip") {
		b.WriteString("RemoteIPHeader X-Forwarded-For\nRemoteIPInternalProxy 127.0.0.1\n")
	}
	var versions []string
	for v := range workers {
		versions = append(versions, v)
	}
	sort.Strings(versions)
	for _, v := range versions {
		fmt.Fprintf(&b, "\n<Proxy \"balancer://php-%s/\">\n", v)
		for _, addr := range workers[v] {
			fmt.Fprintf(&b, "\tBalancerMember \"fcgi://%s\"\n", addr)
		}
		b.WriteString("</Proxy>\n")
	}
	for _, w := range sites {
		if w.Apache == 0 {
			continue
		}
		fmt.Fprintf(&b, "\n# %s\nListen 127.0.0.1:%d\n<VirtualHost 127.0.0.1:%d>\n\tServerName %s\n\tDocumentRoot %s\n", w.Name, w.Apache, w.Apache, w.Host, q(w.Root))
		fmt.Fprintf(&b, "\t<Directory %s>\n\t\tOptions FollowSymLinks\n\t\tAllowOverride All\n\t\tRequire all granted\n\t</Directory>\n", q(w.Root))
		// hidden names and PHP's source, by whatever name they're asked for:
		// Apache looks up the real one (.env may also be ENV~1 on Windows)
		fmt.Fprintf(&b, "\t<DirectoryMatch \"(?i)^%s/(.*/)?\\.(?!well-known(/|$))\">\n\t\tRequire all denied\n\t</DirectoryMatch>\n", regexp.QuoteMeta(filepath.ToSlash(w.Root)))
		b.WriteString("\t<FilesMatch \"^\\.(?!well-known$)|\\.(?i:phtml|pht)$\">\n\t\tRequire all denied\n\t</FilesMatch>\n")
		fmt.Fprintf(&b, "\t<FilesMatch \"\\.php$\">\n\t\tSetHandler \"proxy:balancer://php-%s/\"\n\t</FilesMatch>\n</VirtualHost>\n", w.PHP)
	}
	return b.String()
}

// startApache (re)starts Apache for the PHP projects it serves, before
// Caddy, which forwards to it.
func (s *Stack) startApache(sites []webSite, workers map[string][]string) error {
	s.stopPIDs("apache")
	n := 0
	for _, w := range sites {
		if w.Apache > 0 {
			n++
		}
	}
	if n == 0 {
		return nil
	}
	if !vcRuntime() {
		return errors.New("Apache needs Microsoft's Visual C++ runtime, which this PC doesn't have: install it from Microsoft (aka.ms/vs/17/release/vc_redist.x64.exe), or turn Apache off in Settings")
	}
	root := s.ToolDir("apache", s.Active("apache"))
	data := s.DataDir("apache")
	os.MkdirAll(data, 0o755)
	conf := filepath.Join(data, "httpd.conf")
	has := func(m string) bool { return fileExists(filepath.Join(root, "modules", "mod_"+m+".so")) }
	if err := os.WriteFile(conf, []byte(apacheConf(root, data, filepath.Join(s.Root, "logs"), sites, workers, has)), 0o644); err != nil {
		return err
	}
	os.Remove(filepath.Join(data, "httpd.pid"))
	if err := s.spawn("apache", nil, filepath.Join(root, "bin", "httpd"+exeSuffix), "-f", conf, "-d", root); err != nil {
		return fmt.Errorf("Apache didn't start: %w", err)
	}
	for _, w := range sites {
		if w.Apache > 0 {
			if !waitPort(context.Background(), w.Apache, 15*time.Second) {
				return fmt.Errorf("Apache started but isn't answering on port %d: see %s", w.Apache, filepath.Join(s.Root, "logs", "apache-error.log"))
			}
			break
		}
	}
	return nil
}

// vcRuntime says Microsoft's Visual C++ runtime is on the PC (Apache's
// build, like PHP's, needs it).
func vcRuntime() bool {
	if exeSuffix == "" {
		return true // not Windows
	}
	sys := filepath.Join(os.Getenv("SystemRoot"), "System32")
	return fileExists(filepath.Join(sys, "vcruntime140.dll")) && fileExists(filepath.Join(sys, "msvcp140.dll"))
}
