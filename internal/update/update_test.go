package update

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		running, release string
		want             bool
	}{
		{"0.2.4", "v0.3.0", true},
		{"0.3.0", "v0.3.0", false},
		{"0.3.1", "v0.3.0", false},
		{"0.2.10", "v0.2.9", false},
		{"0.2.9", "v0.2.10", true},
		{"dev", "v9.9.9", false},
		{"0.3.0-dev", "v9.9.9", false},
	} {
		if got := Newer(c.running, c.release); got != c.want {
			t.Errorf("Newer(%q, %q) = %v", c.running, c.release, got)
		}
	}
	if !Dev("dev") || !Dev("0.3.0-dev") || Dev("0.3.0") {
		t.Error("Dev")
	}
}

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

// get is a downloader like the stack's: fetch, check the SHA-256, save.
func get(ctx context.Context, url, path, want string, _ int64, _ func(int64, int64)) error {
	resp, err := http.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	sum := sha256.Sum256(b)
	if hex.EncodeToString(sum[:]) != want {
		return fmt.Errorf("the download doesn't match its pinned SHA-256")
	}
	return os.WriteFile(path, b, 0o644)
}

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
	dir, err := Fetch(context.Background(), rel, work, get, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := Swap(dir, app); err != nil {
		t.Fatal(err)
	}
	read := func(name string) string { b, _ := os.ReadFile(filepath.Join(app, name)); return string(b) }
	if read("OWN DevKit.exe") != "new app" || read("own.exe") != "new cli" || read("portable.txt") != "keep" {
		t.Errorf("after the swap: %q %q %q", read("OWN DevKit.exe"), read("own.exe"), read("portable.txt"))
	}
	if read("OWN DevKit.exe.old") != "old app" {
		t.Error("the old program wasn't kept aside")
	}
	Clean(app)
	if _, err := os.Stat(filepath.Join(app, "OWN DevKit.exe.old")); !os.IsNotExist(err) {
		t.Error("Clean left the old program")
	}

	// A tag that isn't a release name is refused before anything is fetched.
	if _, err := Fetch(context.Background(), Release{Tag: "v1; rm", Version: "1"}, work, get, nil); err == nil {
		t.Error("a bad tag was accepted")
	}
}

func TestSwapPutsBackOnFailure(t *testing.T) {
	from, to := t.TempDir(), t.TempDir()
	os.WriteFile(filepath.Join(from, "a.exe"), []byte("new a"), 0o644)
	os.WriteFile(filepath.Join(from, "b.exe"), []byte("new b"), 0o644)
	os.WriteFile(filepath.Join(to, "a.exe"), []byte("old a"), 0o644)
	os.WriteFile(filepath.Join(to, "b.exe"), []byte("old b"), 0o644)
	// the old b.exe can't be moved aside: a folder with files is in the way.
	os.MkdirAll(filepath.Join(to, "b.exe.old", "x"), 0o755)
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

func TestFetchCatalog(t *testing.T) {
	big := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/" + Repo + "/releases/download/" + CatalogTag + "/" + catalog.File:
			if big {
				w.Write(make([]byte, 9<<20))
				return
			}
			w.Write([]byte(`{"generated":"2026-12-01T03:00:00Z"}`))
		case "/" + Repo + "/releases/download/" + CatalogTag + "/" + catalog.File + ".sig":
			w.Write(make([]byte, 64))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	old := Web
	Web = srv.URL
	defer func() { Web = old }()
	data, sig, err := FetchCatalog(context.Background())
	if err != nil || !strings.Contains(string(data), "2026-12-01T03") || len(sig) != 64 {
		t.Fatalf("fetch: %v %q %d", err, data, len(sig))
	}
	big = true
	if _, _, err := FetchCatalog(context.Background()); err == nil || !strings.Contains(err.Error(), "too big") {
		t.Errorf("a 9 MB list: %v", err)
	}
	Web = srv.URL + "/nothing"
	if _, _, err := FetchCatalog(context.Background()); err != ErrNoCatalog {
		t.Errorf("none published: %v", err)
	}
}
