package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
)

const sum = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func TestPrevListsAndTolerant(t *testing.T) {
	old := catalog.Catalog{Generated: "2026-12-01T03:00:00Z", Tools: []catalog.Tool{
		{Name: "mysql", Versions: []catalog.Build{{Version: "8.4.13", Line: "8.4", URL: "https://cdn.mysql.com/x-8.4.13.zip", SHA256: sum, Size: 123, Format: "zip"}}},
	}}
	repo := catalog.Catalog{Tools: []catalog.Tool{
		{Name: "mysql", Versions: []catalog.Build{{Version: "8.4.12", URL: "https://cdn.mysql.com/x-8.4.12.zip", SHA256: sum, Format: "zip"}}},
		{Name: "sqlite", Versions: []catalog.Build{{Version: "3.54.1", URL: "https://sqlite.org/x.zip", SHA256: sum, Format: "zip"}}},
	}}
	dir := t.TempDir()
	write := func(name string, c catalog.Catalog) string {
		b, _ := json.Marshal(c)
		p := filepath.Join(dir, name)
		os.WriteFile(p, b, 0o644)
		return p
	}
	known, prev = map[string]struct {
		sum  string
		size int64
	}{}, map[string][]catalog.Build{}
	usePrev(write("published.json", old) + "," + write("repo.json", repo))
	// a URL seen before isn't downloaded again
	if s, n := hashOf("https://cdn.mysql.com/x-8.4.13.zip"); s != sum || n != 123 {
		t.Fatalf("reused: %s %d", s, n)
	}
	// with -tolerant, a failing tool keeps the first list's versions
	tolerant = true
	defer func() { tolerant = false }()
	got := vers("mysql", func() []catalog.Build { die("cdn.mysql.com: 503"); return nil })
	if len(got) != 1 || got[0].Version != "8.4.13" {
		t.Fatalf("kept: %+v", got)
	}
	if got := vers("sqlite", func() []catalog.Build { die("down"); return nil }); got[0].Version != "3.54.1" {
		t.Fatalf("a gap filled from the second list: %+v", got)
	}
	func() {
		defer func() {
			if _, ok := recover().(fatal); !ok {
				t.Error("a tool with no earlier versions didn't stop the run")
			}
		}()
		vers("brand-new", func() []catalog.Build { die("down"); return nil })
	}()
	// without -tolerant, a failure stops the run
	tolerant = false
	func() {
		defer func() {
			if _, ok := recover().(fatal); !ok {
				t.Error("a failure didn't stop a strict run")
			}
		}()
		vers("mysql", func() []catalog.Build { die("down"); return nil })
	}()
}
