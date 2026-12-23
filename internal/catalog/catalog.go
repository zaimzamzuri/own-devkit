// Package catalog is what OWN DevKit can install: each tool's versions,
// each pinned to its SHA-256, made by tools/catalog-gen from the projects'
// own release lists. Windows and the Mac each have a list: official builds
// for that system, and on the Mac, PHP and MariaDB as this repository
// builds them from source, for there are no others.
package catalog

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
)

// Tool is something to install: a language, a database, a web server or a
// helper such as Composer.
type Tool struct {
	Name        string `json:"name"` // php, node, mariadb...
	Title       string `json:"title"`
	Kind        string `json:"kind"` // language, database, server, tool
	Description string `json:"description"`
	Homepage    string `json:"homepage"`
	License     string `json:"license"`
	// Bin are the folders, inside a version, that go on PATH ("" is its top).
	Bin []string `json:"bin"`
	// Service says how it runs in the background, if it does.
	Service *Service `json:"service,omitempty"`
	// Needs names tools it needs (Composer needs PHP).
	Needs []string `json:"needs,omitempty"`
	// Editor says how an editor opens a project and where it keeps your
	// settings and extensions, so they stay in the kit.
	Editor   *Editor `json:"editor,omitempty"`
	Versions []Build `json:"versions"`
}

// Editor is an editor or IDE kept portable: everything it saves stays in
// OWN DevKit's folder, so a USB stick brings it along.
type Editor struct {
	Exe string `json:"exe"` // opens a folder: Code.exe, inside the version
	// Data is its portable-settings folder inside the version (VS Code's
	// "data"), moved along when the version changes. JetBrains IDEs are
	// pointed at OWN DevKit's data folder through bin\idea.properties.
	Data string `json:"data,omitempty"`
	// Terminal: it runs in a terminal (Neovim).
	Terminal bool `json:"terminal,omitempty"`
	// CLI is the command line of an editor outside the kit: a Mac app's
	// opens a folder with the environment it's given.
	CLI string `json:"cli,omitempty"`
}

// Service is a tool that runs in the background: a database, a mail
// catcher, a web server.
type Service struct {
	Port int    `json:"port"`           // where it listens, on 127.0.0.1
	UI   string `json:"ui,omitempty"`   // a page it serves, such as Mailpit's inbox
	Note string `json:"note,omitempty"` // how to connect, for people
}

// Build is one version's download.
type Build struct {
	Version string `json:"version"` // 8.4.14
	Line    string `json:"line"`    // 8.4: what own.toml and people ask for
	URL     string `json:"url"`
	// Mirrors are other places with the same file (PHP moves old builds
	// to an archive folder).
	Mirrors []string `json:"mirrors,omitempty"`
	SHA256  string   `json:"sha256"`
	// Format: zip, 7z, tar.xz, tar.gz, bz2 (one file, packed), or file (a
	// single file, such as composer.phar).
	Format string `json:"format"`
	// Strip drops leading folders from the archive's paths; Prefix keeps
	// only files under it (NuGet packages keep Python under tools/).
	Strip  int    `json:"strip,omitempty"`
	Prefix string `json:"prefix,omitempty"`
	// Omit leaves out what's under these paths (once Strip or Prefix has
	// been taken off): the desktop program that comes with a database.
	Omit []string `json:"omit,omitempty"`
	File string   `json:"file,omitempty"` // for formats file and bz2: the name to save it as
	Size int64    `json:"size,omitempty"` // bytes, for progress
	// PHP is the newest PHP line a PHP app runs on, when it's not the
	// newest of all (phpMyAdmin 5.2: 8.3).
	PHP string `json:"php,omitempty"`
}

// Catalog is every tool, in the order they're shown.
type Catalog struct {
	Generated string `json:"generated"`
	// Platform is the system the list is for: "" for Windows, "mac-arm64".
	// A signed list for another one is refused.
	Platform string `json:"platform,omitempty"`
	Tools    []Tool `json:"tools"`
	// CACert is Mozilla's list of trusted certificates, from curl.se, for PHP.
	CACert *Build `json:"cacert,omitempty"`
}

// builtin is the catalog this OWN DevKit was released with; cur is the one
// in use: builtin, or builtin with newer versions from a signed tool list
// (see signed.go).
var (
	builtin Catalog
	cur     atomic.Pointer[Catalog]
)

func init() {
	if err := json.Unmarshal(raw, &builtin); err != nil {
		panic(File + ": " + err.Error())
	}
	c := builtin
	cur.Store(&c)
}

// For makes this package go by another built-in list than this system's:
// tools/catalog-gen makes and checks every system's.
func For(list []byte) error {
	var c Catalog
	if err := json.Unmarshal(list, &c); err != nil {
		return err
	}
	builtin = c
	cur.Store(&c)
	return nil
}

// All is the whole catalog.
func All() Catalog { return *cur.Load() }

// Builtin is the catalog this OWN DevKit was released with.
func Builtin() Catalog { return builtin }

// Get finds a tool.
func Get(name string) (Tool, error) {
	for _, t := range All().Tools {
		if t.Name == name {
			return t, nil
		}
	}
	return Tool{}, fmt.Errorf("there's no tool called %q (see own list)", name)
}

// Find picks a tool's build: an exact version, a line such as 8.4 (its
// newest build), or "" for the newest of all.
func (t Tool) Find(want string) (Build, error) {
	want = strings.TrimPrefix(strings.TrimSpace(want), "v")
	var best *Build
	for i := range t.Versions {
		b := &t.Versions[i]
		if want == "" || b.Version == want || b.Line == want || strings.HasPrefix(b.Version, want+".") {
			if best == nil || Less(best.Version, b.Version) {
				best = b
			}
		}
	}
	if best == nil {
		var lines []string
		for _, b := range t.Versions {
			lines = append(lines, b.Line)
		}
		return Build{}, fmt.Errorf("%s has no version %q; there's %s", t.Title, want, strings.Join(lines, ", "))
	}
	return *best, nil
}

// Less compares version numbers part by part: 8.4.9 < 8.4.10.
func Less(a, b string) bool {
	pa, pb := strings.FieldsFunc(a, sep), strings.FieldsFunc(b, sep)
	for i := 0; i < len(pa) && i < len(pb); i++ {
		na, ea := strconv.Atoi(pa[i])
		nb, eb := strconv.Atoi(pb[i])
		if ea == nil && eb == nil {
			if na != nb {
				return na < nb
			}
			continue
		}
		if pa[i] != pb[i] {
			return pa[i] < pb[i]
		}
	}
	return len(pa) < len(pb)
}

func sep(r rune) bool { return r == '.' || r == '-' || r == '+' || r == '_' }

// SortVersions sorts newest first.
func SortVersions(v []string) {
	sort.Slice(v, func(i, j int) bool { return Less(v[j], v[i]) })
}
