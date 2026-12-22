package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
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
