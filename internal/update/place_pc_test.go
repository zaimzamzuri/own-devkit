//go:build !darwin

package update

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zaimzamzuri/own-devkit/internal/files"
)

func makeZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var b strings.Builder
	w := zip.NewWriter(&nopWriter{&b})
	for name, body := range files {
		f, _ := w.Create(name)
		f.Write([]byte(body))
	}
	w.Close()
	return []byte(b.String())
}

type nopWriter struct{ b *strings.Builder }

func (n *nopWriter) Write(p []byte) (int, error) { return n.b.Write(p) }

func TestFetchAndSwap(t *testing.T) {
	good := makeZip(t, map[string]string{"OWN DevKit.exe": "new app", "own.exe": "new cli", "README.md": "new readme"})
	sum := sha256.Sum256(good)
	sums := hex.EncodeToString(sum[:]) + "  OWN-DevKit-0.3.0-windows-x64.zip\n" + strings.Repeat("0", 64) + "  install.ps1\n"
	tamper := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/" + Repo + "/releases/latest":
			fmt.Fprint(w, `{"tag_name":"v0.3.0","html_url":"x","body":"notes","published_at":"2026-12-01T00:00:00Z"}`)
		case "/" + Repo + "/releases/download/v0.3.0/SHA256SUMS":
			fmt.Fprint(w, sums)
		case "/" + Repo + "/releases/download/v0.3.0/OWN-DevKit-0.3.0-windows-x64.zip":
			if tamper {
				w.Write(append([]byte{}, good[:len(good)-1]...))
				return
			}
			w.Write(good)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	API, Web = srv.URL, srv.URL

	rel, err := Latest(context.Background())
	if err != nil || rel.Tag != "v0.3.0" || rel.Version != "0.3.0" || rel.Notes != "notes" {
		t.Fatalf("Latest = %+v, %v", rel, err)
	}

	// The program's folder, as installed, with a portable.txt the release doesn't have.
	app := t.TempDir()
	for name, body := range map[string]string{"OWN DevKit.exe": "old app", "own.exe": "old cli", "README.md": "old readme", "portable.txt": "keep"} {
		os.WriteFile(filepath.Join(app, name), []byte(body), 0o644)
	}
	work := t.TempDir()

	tamper = true
	if _, err := Fetch(context.Background(), rel, work, get, nil); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Fatalf("a changed download was taken: %v", err)
	}
	tamper = false
	os.WriteFile(filepath.Join(work, "0123456789ab-OWN-DevKit-0.2.0-windows-x64.zip"), []byte("an earlier one"), 0o644)
	dir, err := Fetch(context.Background(), rel, work, get, nil)
	if err != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(work); len(left) != 1 || filepath.Join(work, left[0].Name()) != dir {
		t.Errorf("downloads has %v", left)
	}
	if err := Swap(dir, app); err != nil {
		t.Fatal(err)
	}
	read := func(name string) string { b, _ := os.ReadFile(filepath.Join(app, name)); return string(b) }
	if read("OWN DevKit.exe") != "new app" || read("own.exe") != "new cli" || read("portable.txt") != "keep" {
		t.Errorf("after the swap: %q %q %q", read("OWN DevKit.exe"), read("own.exe"), read("portable.txt"))
	}
	if old := files.In(app, "OWN DevKit.exe-*.old"); len(old) != 1 || read(filepath.Base(old[0])) != "old app" {
		t.Error("the old program wasn't kept aside:", old)
	}
	// the next update comes while the old one still runs (own, in a terminal)
	if err := Swap(dir, app); err != nil || len(files.In(app, "own.exe-*.old")) != 2 {
		t.Error("a second update:", err, files.In(app, "*.old"))
	}
	Clean(app)
	if left := files.In(app, "*.old"); len(left) != 0 || read("own.exe") != "new cli" {
		t.Error("Clean left", left)
	}

	// A tag that isn't a release name is refused before anything is fetched.
	if _, err := Fetch(context.Background(), Release{Tag: "v1; rm", Version: "1"}, work, get, nil); err == nil {
		t.Error("a bad tag was accepted")
	}
}

func TestSwapPutsBackOnFailure(t *testing.T) {
	from, to := t.TempDir(), t.TempDir()
	os.WriteFile(filepath.Join(from, "a.exe"), []byte("new a"), 0o644)
	os.WriteFile(filepath.Join(to, "a.exe"), []byte("old a"), 0o644)
	os.WriteFile(filepath.Join(to, "b.exe"), []byte("old b"), 0o644)
	if os.Symlink("nowhere", filepath.Join(from, "b.exe")) != nil { // the new b.exe can't be read
		t.Skip("no symbolic links for this user")
	}
	if err := Swap(from, to); err == nil {
		t.Fatal("expected a failure")
	}
	for name, want := range map[string]string{"a.exe": "old a", "b.exe": "old b"} {
		if b, _ := os.ReadFile(filepath.Join(to, name)); string(b) != want {
			t.Errorf("%s is %q after a failed swap", name, b)
		}
	}
}

func TestUnpackRefusesFolders(t *testing.T) {
	z := makeZip(t, map[string]string{"../evil.exe": "x"})
	p := filepath.Join(t.TempDir(), "r.zip")
	os.WriteFile(p, z, 0o644)
	if err := unpack(p, t.TempDir()); err == nil {
		t.Error("a path outside the folder was accepted")
	}
}
