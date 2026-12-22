package stack

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
)

// A long, lossy route: each answer breaks off after 1,500 bytes; each try
// carries on where the last stopped, and the file comes out whole.
func TestFetchCarriesOn(t *testing.T) {
	oldIdle, oldPause := fetchIdle, fetchPause
	fetchIdle, fetchPause = 300*time.Millisecond, 5*time.Millisecond
	defer func() { fetchIdle, fetchPause = oldIdle, oldPause }()
	body := strings.Repeat("0123456789", 1000)
	sum := sha256.Sum256([]byte(body))
	var calls atomic.Int32
	var mu sync.Mutex
	var ranges []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		mu.Lock()
		ranges = append(ranges, r.Header.Get("Range"))
		mu.Unlock()
		from := 0
		if rg := r.Header.Get("Range"); rg != "" {
			fmt.Sscanf(rg, "bytes=%d-", &from)
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", from, len(body)-1, len(body)))
			w.WriteHeader(http.StatusPartialContent)
		}
		end := min(from+1500, len(body))
		w.Write([]byte(body[from:end]))
		if end < len(body) {
			w.(http.Flusher).Flush()
			conn, _, _ := w.(http.Hijacker).Hijack()
			conn.Close()
		}
	}))
	defer srv.Close()
	path := filepath.Join(t.TempDir(), "php.zip")
	var last int64
	if err := fetch(context.Background(), srv.URL, path, hex.EncodeToString(sum[:]), 0, func(done, total int64) { last = done }); err != nil {
		t.Fatalf("%v after %d tries (%v)", err, calls.Load(), ranges)
	}
	if b, _ := os.ReadFile(path); string(b) != body || last != int64(len(body)) {
		t.Errorf("got %d bytes, progress said %d", len(b), last)
	}
	if calls.Load() != 7 || ranges[0] != "" || ranges[1] != "bytes=1500-" {
		t.Errorf("%d tries: %v", calls.Load(), ranges)
	}
	if _, err := os.Stat(path + ".part"); err == nil {
		t.Error("the part file was left behind")
	}
}

// A server that goes silent is noticed, and isn't waited on for ever; a
// file that isn't there isn't asked for again.
func TestFetchStallAndNotFound(t *testing.T) {
	oldIdle, oldPause := fetchIdle, fetchPause
	fetchIdle, fetchPause = 150*time.Millisecond, 5*time.Millisecond
	defer func() { fetchIdle, fetchPause = oldIdle, oldPause }()
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1); r.URL.Path == "/missing" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte("x"))
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer srv.Close()
	start := time.Now()
	err := fetch(context.Background(), srv.URL, filepath.Join(t.TempDir(), "f"), strings.Repeat("0", 64), 0, nil)
	if err == nil || !strings.Contains(err.Error(), "nothing arrived") || time.Since(start) > 10*time.Second {
		t.Errorf("stall: %v after %s", err, time.Since(start))
	}
	calls.Store(0)
	if err := fetch(context.Background(), srv.URL+"/missing", filepath.Join(t.TempDir(), "g"), strings.Repeat("0", 64), 0, nil); err == nil || calls.Load() != 1 {
		t.Errorf("not found: %v after %d tries", err, calls.Load())
	}
}

// The makers took a version away, as many do once there's a newer one: the
// newest tool list is asked once, and what took its place comes instead.
func TestInstallSuccessor(t *testing.T) {
	file := "the newer one"
	sum := sha256.Sum256([]byte(file))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/1.0.2/tool":
			w.Write([]byte(file))
		case "/latest/tool": // always the newest, so not what was pinned
			w.Write([]byte("something else by now"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	build := func(version, path, sha string) catalog.Build {
		return catalog.Build{Version: version, Line: "1.0", URL: srv.URL + path, SHA256: sha, Format: "file", File: "tool"}
	}
	newer := build("1.0.2", "/1.0.2/tool", hex.EncodeToString(sum[:]))
	tool := catalog.Tool{Name: "sometool", Title: "Some Tool", Bin: []string{""}}
	defer func() { getTool = catalog.Get }()
	for _, path := range []string{"/1.0.1/tool", "/latest/tool"} {
		s, err := OpenAt(t.TempDir(), true)
		if err != nil {
			t.Fatal(err)
		}
		asked := 0
		s.FreshList = func(context.Context) error {
			asked++
			getTool = func(string) (catalog.Tool, error) {
				fresh := tool
				fresh.Versions = []catalog.Build{newer}
				return fresh, nil
			}
			return nil
		}
		old := build("1.0.1", path, strings.Repeat("a", 64))
		s.Update(func(st *Settings) { st.NoUpdateCheck = true })
		if _, err := s.Install(context.Background(), tool, old, nil); err == nil || asked != 0 {
			t.Errorf("%s: asked %d times though that's turned off: %v", path, asked, err)
		}
		s.Update(func(st *Settings) { st.NoUpdateCheck = false })
		b, err := s.Install(context.Background(), tool, old, nil)
		if err != nil || b.Version != "1.0.2" || asked != 1 || s.Active("sometool") != "1.0.2" {
			t.Errorf("%s: got %q after asking %d times, %q in use: %v", path, b.Version, asked, s.Active("sometool"), err)
		}
	}
}
