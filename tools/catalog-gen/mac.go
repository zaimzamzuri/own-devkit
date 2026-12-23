package main

// The Mac's list: official builds for Apple silicon, from the same release
// lists; and PHP and MariaDB, which have none, as this repository's
// workflows build them from source (php-mac.yml, mariadb-mac.yml). Written
// with -mac, to internal/catalog/catalog-mac.json.

import (
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
)

const thisRepo = "zaimzamzuri/own-devkit"

func macCatalog() catalog.Catalog {
	return catalog.Catalog{Generated: time.Now().UTC().Format(time.RFC3339), Platform: "mac-arm64", Tools: macTools(), CACert: caCert()}
}

func macTools() []catalog.Tool {
	shared := func(name string) catalog.Tool { // the same on every system
		for _, x := range extras {
			if x.name == name {
				return x.tool()
			}
		}
		die("no extra called %s", name)
		return catalog.Tool{}
	}
	return []catalog.Tool{
		{Name: "php", Title: "PHP", Kind: "language", License: "PHP License", Homepage: "https://www.php.net",
			Description: "For WordPress, Laravel and any PHP app. PHP's own source, built for Apple silicon in OWN DevKit's public repository, with the extensions PHP apps expect (curl, mbstring, openssl, pdo_mysql, mysqli, pdo_pgsql, sqlite3, intl, gd, zip, redis, sodium and more) and Xdebug. Comes with php.ini set up for development.",
			Bin:         []string{""}, Versions: vers("php", macPHP)},
		{Name: "composer", Title: "Composer", Kind: "tool", License: "MIT", Homepage: "https://getcomposer.org", Needs: []string{"php"},
			Description: "PHP's package manager.", Bin: []string{""}, Versions: vers("composer", composer)},
		{Name: "node", Title: "Node.js", Kind: "language", License: "MIT", Homepage: "https://nodejs.org",
			Description: "JavaScript on the server, with npm and npx. The long-term-support lines and the current one.",
			Bin:         []string{"bin"}, Versions: vers("node", macNode)},
		{Name: "bun", Title: "Bun", Kind: "language", License: "MIT", Homepage: "https://bun.sh",
			Description: "A fast JavaScript and TypeScript runtime, package manager and test runner.", Bin: []string{""}, Versions: vers("bun", macBun)},
		{Name: "deno", Title: "Deno", Kind: "language", License: "MIT", Homepage: "https://deno.com",
			Description: "TypeScript and JavaScript, secure by default.", Bin: []string{""}, Versions: vers("deno", macDeno)},
		{Name: "python", Title: "Python", Kind: "language", License: "PSF", Homepage: "https://www.python.org",
			Description: "With pip. Each version is a full Python that runs from any folder, from the python-build-standalone project.",
			Bin:         []string{"bin"}, Versions: vers("python", macPython)},
		{Name: "go", Title: "Go", Kind: "language", License: "BSD-3-Clause", Homepage: "https://go.dev",
			Description: "The Go toolchain.", Bin: []string{"bin"}, Versions: vers("go", macGo)},
		{Name: "java", Title: "Java (Temurin)", Kind: "language", License: "GPL-2.0 with Classpath Exception", Homepage: "https://adoptium.net",
			Description: "The Eclipse Temurin JDK, long-term-support versions.", Bin: []string{"bin"}, Versions: vers("java", macJava)},
		{Name: "mariadb", Title: "MariaDB", Kind: "database", License: "GPL-2.0", Homepage: "https://mariadb.org",
			Description: "The MySQL-compatible database. User root, no password, on this Mac only. MariaDB's own source, built for Apple silicon in OWN DevKit's public repository.",
			Bin:         []string{"bin"}, Service: &catalog.Service{Port: 3306, Note: "Host 127.0.0.1, port {port}, user root, no password"}, Versions: vers("mariadb", macMariaDB)},
		{Name: "postgresql", Title: "PostgreSQL", Kind: "database", License: "PostgreSQL", Homepage: "https://www.postgresql.org",
			Description: "The advanced open-source database. User postgres, no password, on this Mac only.",
			Bin:         []string{"bin"}, Service: &catalog.Service{Port: 5432, Note: "Host 127.0.0.1, port {port}, user postgres, no password"}, Versions: vers("postgresql", macPostgres)},
		{Name: "mysql", Title: "MySQL", Kind: "database", License: "GPL-2.0", Homepage: "https://dev.mysql.com",
			Description: "Oracle's MySQL, for apps that need MySQL itself rather than MariaDB. User root, no password, on this Mac only. On 3306 like MariaDB: give one of them another port to run both.",
			Bin:         []string{"bin"}, Service: &catalog.Service{Port: 3306, Note: "Host 127.0.0.1, port {port}, user root, no password"}, Versions: vers("mysql", macMySQL)},
		{Name: "dotnet", Title: ".NET Runtime", Kind: "tool", License: "MIT", Homepage: "https://dotnet.microsoft.com",
			Description: "Microsoft's .NET runtime, which .NET apps such as Garnet run on. It's added with them, stays in the kit, and changes nothing on the Mac.",
			Bin:         []string{}, Versions: vers("dotnet", func() []catalog.Build { return dotnetFor("dotnet-runtime-osx-arm64.tar.gz", "tar.gz") })},
		{Name: "garnet", Title: "Garnet", Kind: "database", License: "MIT", Homepage: "https://microsoft.github.io/garnet/",
			Description: "Microsoft's Redis-compatible cache store: Redis clients, and Laravel's cache, queues and sessions, talk to it as to Redis. On this Mac only, kept in memory.",
			Bin:         []string{}, Needs: []string{"dotnet"}, Service: &catalog.Service{Port: 6379, Note: "Host 127.0.0.1, port {port}, no password (Redis' protocol)"}, Versions: vers("garnet", macGarnet)},
		{Name: "sqlite", Title: "SQLite", Kind: "database", License: "Public domain", Homepage: "https://sqlite.org",
			Description: "SQLite's command line (sqlite3), to open and query SQLite databases. PHP and Python have SQLite built in already.",
			Bin:         []string{""}, Versions: vers("sqlite", func() []catalog.Build { return sqliteFor("osx-arm64") })},
		shared("adminer"), shared("phpmyadmin"), shared("wpcli"),
		{Name: "mailpit", Title: "Mailpit", Kind: "server", License: "MIT", Homepage: "https://mailpit.axllent.org",
			Description: "Catches every email your apps send, in an inbox in your browser, so nothing reaches real people.",
			Bin:         []string{""}, Service: &catalog.Service{Port: 1025, UI: "http://127.0.0.1:{inbox}", Note: "SMTP on 127.0.0.1:{port}, no login; the inbox at http://127.0.0.1:{inbox}"},
			Versions: vers("mailpit", func() []catalog.Build {
				r := github("axllent/mailpit")
				return []catalog.Build{macAsset(r, "mailpit-darwin-arm64.tar.gz", "v", 1)}
			})},
		{Name: "git", Title: "Git", Kind: "tool", License: "GPL-2.0", Homepage: "https://git-scm.com",
			Description: "Git, as GitHub Desktop brings it: no need for Apple's developer tools.",
			Bin:         []string{"cmd"}, Versions: vers("git", macGit)},
		{Name: "cloudflared", Title: "cloudflared", Kind: "tool", License: "Apache-2.0", Homepage: "https://github.com/cloudflare/cloudflared",
			Description: "Cloudflare's tunnel, for a project's public link: no account, no router settings. Installed when you first share a project publicly.",
			Bin:         []string{""}, Versions: vers("cloudflared", func() []catalog.Build {
				return []catalog.Build{macAsset(github("cloudflare/cloudflared"), "cloudflared-darwin-arm64.tgz", "", 1)}
			})},
		{Name: "restic", Title: "restic", Kind: "tool", License: "BSD-2-Clause", Homepage: "https://restic.net",
			Description: "Backups that keep only what changed, encrypted. OWN DevKit's backups use it; it's fetched the first time you turn them on.",
			Bin:         []string{""}, Versions: vers("restic", macRestic)},
		{Name: "caddy", Title: "Caddy", Kind: "server", License: "Apache-2.0", Homepage: "https://caddyserver.com",
			Description: "Optional web server: serves each folder in your projects folder at http://NAME.localhost, with PHP. Skip it if you use each framework's own dev server.",
			Bin:         []string{""}, Service: &catalog.Service{Port: 80, UI: "http://localhost", Note: "Each project at http://NAME.localhost (port {port})"},
			Versions: vers("caddy", func() []catalog.Build {
				r := github("caddyserver/caddy")
				return []catalog.Build{macAsset(r, "caddy_"+strings.TrimPrefix(r.TagName, "v")+"_mac_arm64.tar.gz", "v", 1)}
			})},
	}
}

// macAsset is one file of a GitHub release, with the SHA-256 GitHub keeps
// for it. before is what the tag has before the version, parts how much of
// the version is its line.
func macAsset(r ghRelease, name, before string, parts int) catalog.Build {
	v := strings.TrimPrefix(r.TagName, before)
	format := "tar.gz"
	switch path.Ext(name) {
	case ".zip":
		format = "zip"
	case ".xz":
		format = "tar.xz"
	case ".bz2":
		format = "bz2"
	}
	for _, a := range r.Assets {
		if a.Name == name {
			sum := strings.TrimPrefix(a.Digest, "sha256:")
			if len(sum) != 64 {
				sum, _ = hashOf(a.URL)
			}
			return catalog.Build{Version: v, Line: line(v, parts), Format: format, URL: a.URL, Size: a.Size, SHA256: sum}
		}
	}
	die("release %s has no %s", r.TagName, name)
	return catalog.Build{}
}

func macNode() []catalog.Build { return nodeFor("osx-arm64-tar", "-darwin-arm64.tar.gz", "tar.gz") }

func macBun() []catalog.Build {
	b := macAsset(github("oven-sh/bun"), "bun-darwin-aarch64.zip", "bun-v", 1)
	b.Strip = 1
	return []catalog.Build{b}
}

func macDeno() []catalog.Build {
	return []catalog.Build{macAsset(github("denoland/deno"), "deno-aarch64-apple-darwin.zip", "v", 1)}
}

func macGo() []catalog.Build { return golangFor("darwin", "arm64", ".tar.gz", "tar.gz") }

var macPythonRe = regexp.MustCompile(`^cpython-(\d+\.\d+\.\d+)\+\d+-aarch64-apple-darwin-install_only_stripped\.tar\.gz$`)

// macPython is python-build-standalone's: Pythons made to run from any
// folder (uv's and Rye's too), the newest three lines.
func macPython() []catalog.Build {
	r := github("astral-sh/python-build-standalone")
	var out []catalog.Build
	for _, a := range r.Assets {
		if m := macPythonRe.FindStringSubmatch(a.Name); m != nil {
			b := macAsset(r, a.Name, "", 1)
			b.Version, b.Line, b.Strip = m[1], line(m[1], 2), 1
			out = append(out, b)
		}
	}
	sort.Slice(out, func(i, j int) bool { return catalog.Less(out[j].Version, out[i].Version) })
	return out[:min(3, len(out))]
}

func macJava() []catalog.Build { return javaFor("mac", "aarch64", ".tar.gz", "tar.gz") }

// macPostgres is EDB's build, the one postgresql.org points Mac people to.
// Its download also has a desktop program, headers and the manual: left out.
func macPostgres() []catalog.Build {
	out := postgresFor("osx")
	for i := range out {
		out[i].Omit = []string{"pgAdmin 4.app", "stackbuilder.app", "doc", "include"}
	}
	return out
}

func macMySQL() []catalog.Build {
	// the file names the macOS it was built on
	return mysqlFor("tar.gz", "macos27-arm64.tar.gz", "macos26-arm64.tar.gz", "macos15-arm64.tar.gz")
}

func macGarnet() []catalog.Build {
	b := macAsset(github("microsoft/garnet"), "osx-arm64-based.tar.xz", "v", 1)
	b.Strip = 1
	return []catalog.Build{b}
}

func macRestic() []catalog.Build {
	r := github("restic/restic")
	b := macAsset(r, "restic_"+strings.TrimPrefix(r.TagName, "v")+"_darwin_arm64.bz2", "v", 2)
	b.File = "restic"
	return []catalog.Build{b}
}

var macGitRe = regexp.MustCompile(`^dugite-native-v([0-9.]+)-[0-9a-f]+-macOS-arm64\.tar\.gz$`)

// macGit is GitHub Desktop's Git, which runs from any folder.
func macGit() []catalog.Build {
	r := github("desktop/dugite-native")
	for _, a := range r.Assets {
		if m := macGitRe.FindStringSubmatch(a.Name); m != nil {
			b := macAsset(r, a.Name, "", 1)
			b.Version, b.Line = m[1], line(m[1], 1)
			return []catalog.Build{b}
		}
	}
	die("dugite-native %s has no Git for Macs", r.TagName)
	return nil
}

// ---- this repository's own builds

// ownDir has builds just made (a workflow's files), to list before they're
// on their release (-own-builds).
var ownDir string

// ownBuild names this repository's builds: php-8.4.29-b12-mac-arm64.tar.gz.
// The number goes up with every build, so a version built again is another
// file, and a list that pins the earlier one stays right.
var ownBuild = regexp.MustCompile(`^(php|mariadb)-(\d+\.\d+\.\d+)-b(\d+)-mac-arm64\.tar\.gz$`)

func macPHP() []catalog.Build     { return ownBuilds("php") }
func macMariaDB() []catalog.Build { return ownBuilds("mariadb") }

// ownBuilds are the newest builds of a tool, one per line.
func ownBuilds(tool string) []catalog.Build {
	type made struct {
		b catalog.Build
		n int
	}
	best := map[string]made{}
	add := func(name string, b func() catalog.Build) {
		m := ownBuild.FindStringSubmatch(name)
		if m == nil || m[1] != tool {
			return
		}
		n, _ := strconv.Atoi(m[3])
		l := line(m[2], 2)
		if cur, ok := best[l]; ok && (catalog.Less(m[2], cur.b.Version) || m[2] == cur.b.Version && n < cur.n) {
			return
		}
		x := b()
		x.Version, x.Line, x.Strip = m[2], l, 1
		best[l] = made{x, n}
	}
	if ownDir != "" {
		files, _ := filepath.Glob(filepath.Join(ownDir, "*", tool+"-*.tar.gz"))
		more, _ := filepath.Glob(filepath.Join(ownDir, tool+"-*.tar.gz"))
		for _, f := range append(files, more...) {
			name := filepath.Base(f)
			add(name, func() catalog.Build {
				st, err := os.Stat(f)
				must(err)
				return catalog.Build{Format: "tar.gz", Size: st.Size(), SHA256: hashFile(f),
					URL: "https://github.com/" + thisRepo + "/releases/download/" + tool + "-mac/" + url.PathEscape(name)}
			})
		}
	} else {
		var r ghRelease
		getJSON("https://api.github.com/repos/"+thisRepo+"/releases/tags/"+tool+"-mac", &r)
		for _, a := range r.Assets {
			add(a.Name, func() catalog.Build { return macAsset(r, a.Name, "", 1) })
		}
	}
	var out []catalog.Build
	for _, m := range best {
		out = append(out, m.b)
	}
	return out
}
