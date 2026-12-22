package stack

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
)

func TestStackFile(t *testing.T) {
	s, _ := OpenAt(t.TempDir(), true)
	for _, tv := range [][2]string{{"php", "8.4.20"}, {"mariadb", "11.8.3"}} {
		d := s.ToolDir(tv[0], tv[1])
		os.MkdirAll(d, 0o755)
		os.WriteFile(filepath.Join(d, ".own-build"), []byte(tv[1]), 0o644)
	}
	s.Update(func(st *Settings) {
		st.Active["php"], st.Active["mariadb"] = "8.4.20", "11.8.3"
		st.Autostart["mariadb"] = true
	})
	f := s.Export()
	b, _ := json.Marshal(f)
	back, err := ParseStackFile(b)
	if err != nil || back.Tools["php"] != "8.4.20" || back.Tools["mariadb"] != "11.8.3" || strings.Join(back.Services, ",") != "mariadb" {
		t.Fatalf("round trip: %+v %v", back, err)
	}
	for _, bad := range []string{`{"kind":"nope"}`, `{"kind":"own-devkit-stack","tools":{"rust":"1.0"}}`, `{"kind":"own-devkit-stack","tools":{"php":"8.4; rm"}}`, `{"kind":"own-devkit-stack","services":["php"]}`} {
		if _, err := ParseStackFile([]byte(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	for _, p := range catalog.Presets {
		for _, pt := range p.Tools {
			tool, err := catalog.Get(pt.Name)
			if err != nil {
				t.Fatalf("preset %s: %v", p.ID, err)
			}
			if _, err := tool.Find(pt.Line); err != nil {
				t.Errorf("preset %s: %v", p.ID, err)
			}
		}
	}
}

func TestAddLocal(t *testing.T) {
	s, _ := OpenAt(t.TempDir(), true)
	node, _ := catalog.Get("node")
	exe := exeOf["node"][0] // node.exe, or bin/node
	src := t.TempDir()
	os.MkdirAll(filepath.Dir(filepath.Join(src, exe)), 0o755)
	os.WriteFile(filepath.Join(src, exe), []byte("mine"), 0o755)
	if err := s.AddLocal(node, "25.0.0-nightly", src); err != nil {
		t.Fatal(err)
	}
	if s.Active("node") != "25.0.0-nightly" || !s.Own("node", "25.0.0-nightly") {
		t.Error("your own build is in use, and marked yours")
	}
	if st, err := os.Stat(filepath.Join(s.ToolDir("node", "25.0.0-nightly"), exe)); err != nil || exeSuffix == "" && st.Mode()&0o100 == 0 {
		t.Errorf("a program that can't be started: %v %v", st, err)
	}
	// a zip with one folder at its top is lifted out of it
	zipPath := filepath.Join(t.TempDir(), "node.zip")
	os.WriteFile(zipPath, zipOf(t, map[string]string{"node-v26/" + exe: "z", "node-v26/npm.cmd": ""}), 0o644)
	if err := s.AddLocal(node, "26.0.0-mine", zipPath); err != nil || !fileExists(filepath.Join(s.ToolDir("node", "26.0.0-mine"), exe)) {
		t.Errorf("zip: %v", err)
	}
	// the wrong program is refused, and nothing is left behind
	php, _ := catalog.Get("php")
	if err := s.AddLocal(php, "8.4.0-mine", src); err == nil || !strings.Contains(err.Error(), exeOf["php"][0]) {
		t.Errorf("wrong program: %v", err)
	}
	if fileExists(s.ToolDir("php", "8.4.0-mine")) {
		t.Error("a refused build left its folder")
	}
	if err := s.AddLocal(node, "../x", src); err == nil {
		t.Error("a version that's a path")
	}
}

func TestExtensions(t *testing.T) {
	s, _ := OpenAt(t.TempDir(), true)
	dir := s.ToolDir("php", "8.4.20")
	os.MkdirAll(filepath.Join(dir, "ext"), 0o755)
	for _, e := range []string{"curl", "ldap", "opcache", "xdebug"} {
		os.WriteFile(filepath.Join(dir, "ext", extFile(e)), nil, 0o644)
	}
	os.WriteFile(filepath.Join(dir, "php.ini"), []byte("[PHP]\r\n;extension=curly\r\nextension=curl\r\n;extension=ldap\r\n"), 0o644)
	exts, err := s.Extensions("8.4.20")
	if err != nil || len(exts) != 4 || !exts[0].On || exts[1].On {
		t.Fatalf("extensions = %+v %v", exts, err)
	}
	if err := s.SetExtension("8.4.20", "ldap", true); err != nil {
		t.Fatal(err)
	}
	s.SetExtension("8.4.20", "curl", false)
	s.SetExtension("8.4.20", "xdebug", true)
	b, _ := os.ReadFile(filepath.Join(dir, "php.ini"))
	ini := string(b)
	if ini != "[PHP]\r\n;extension=curly\r\n;extension=curl\r\nextension=ldap"+eol+"zend_extension=xdebug"+eol {
		t.Errorf("php.ini:\n%q", ini)
	}
	if s.SetExtension("8.4.20", "nope", true) == nil || s.SetExtension("8.4.20", "../x", true) == nil {
		t.Error("an extension this PHP doesn't have")
	}
}

// Mailpit's inbox follows its SMTP port, so moving it off a busy port moves
// both; every port is checked.
func TestMailpitInboxFollowsItsPort(t *testing.T) {
	mp := catalog.Tool{Name: "mailpit", Title: "Mailpit", Service: &catalog.Service{Port: 1025, UI: "http://127.0.0.1:{inbox}", Note: "SMTP on 127.0.0.1:{port}; the inbox at http://127.0.0.1:{inbox}"}}
	if got := fill(mp.Service.Note, 1035); got != "SMTP on 127.0.0.1:1035; the inbox at http://127.0.0.1:8035" {
		t.Errorf("note: %q", got)
	}
	if got := fill(mp.Service.UI, 1025); got != "http://127.0.0.1:8025" {
		t.Errorf("ui: %q", got)
	}
	s, _ := OpenAt(t.TempDir(), true)
	if p := s.ports(mp, 1025); len(p) != 2 || p[1] != 8025 {
		t.Errorf("ports: %v", p)
	}
	if p := s.ports(catalog.Tool{Name: "mariadb"}, 3306); len(p) != 1 {
		t.Errorf("mariadb ports: %v", p)
	}
	caddy := catalog.Tool{Name: "caddy"}
	if p := s.ports(caddy, 80); len(p) != 1 {
		t.Errorf("caddy without HTTPS: %v", p)
	}
	s.SetHTTPS(true, 8443)
	if p := s.ports(caddy, 80); len(p) != 2 || p[1] != 8443 {
		t.Errorf("caddy with HTTPS: %v", p)
	}
}

// On a USB stick formatted exFAT there are no junctions: switching still
// works, and PATH names the version in use itself.
func TestWithoutJunctions(t *testing.T) {
	s, _ := OpenAt(t.TempDir(), true)
	if s.NoLinks {
		t.Skip("this test's own drive takes no links")
	}
	s.NoLinks = true
	php, _ := catalog.Get("php")
	for _, v := range []string{"8.4.20", "8.3.30"} {
		d := s.ToolDir("php", v)
		os.MkdirAll(d, 0o755)
		os.WriteFile(filepath.Join(d, ".own-build"), []byte(v), 0o644)
	}
	if err := s.Use(php, "8.4.20"); err != nil {
		t.Fatal(err)
	}
	if e := s.PathEntries(php); len(e) != 1 || e[0] != s.ToolDir("php", "8.4.20") {
		t.Errorf("PATH entries = %v", e)
	}
	if err := s.Use(php, "8.3.30"); err != nil || s.Active("php") != "8.3.30" {
		t.Fatalf("switch: %v, active %q", err, s.Active("php"))
	}
	if e := s.PathEntries(php); e[0] != s.ToolDir("php", "8.3.30") {
		t.Errorf("PATH entries after the switch = %v", e)
	}
	if _, err := os.Lstat(s.Current("php")); !os.IsNotExist(err) {
		t.Error("a current link was made anyway")
	}
	s.Repair() // must not try to link
	if _, err := os.Lstat(s.Current("php")); !os.IsNotExist(err) {
		t.Error("Repair made a link")
	}
}
