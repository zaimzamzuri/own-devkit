package stack

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// a stand-in Project OWN panel serving one backup store
type fakeMirror struct {
	mu    sync.Mutex
	files map[string][]byte
	cut   map[string]bool // send only half of these, once
	bad   map[string]bool // send these spoiled
	asked []string
}

func named(body string) (string, []byte) {
	sum := sha256.Sum256([]byte(body))
	h := hex.EncodeToString(sum[:])
	return h, []byte(body)
}

func (f *fakeMirror) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "Bearer tok" {
		http.Error(w, `{"error":"no"}`, 401)
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	switch {
	case r.URL.Path == "/api/mirror":
		json.NewEncoder(w).Encode(map[string]any{"server": "box", "stores": []any{map[string]string{"id": "abcdefabcdef", "label": "shop.example.com", "kind": "site"}}})
	case r.URL.Path == "/api/mirror/abcdefabcdef/files":
		var list []map[string]any
		for p, b := range f.files {
			list = append(list, map[string]any{"path": p, "size": len(b)})
		}
		json.NewEncoder(w).Encode(map[string]any{"files": list})
	case r.URL.Path == "/api/mirror/abcdefabcdef/file":
		p := r.URL.Query().Get("path")
		f.asked = append(f.asked, p+" "+r.Header.Get("Range"))
		b, ok := f.files[p]
		if !ok {
			http.NotFound(w, r)
			return
		}
		if f.bad[p] {
			delete(f.bad, p)
			b = append([]byte("X"), b[1:]...)
		}
		if rg := r.Header.Get("Range"); rg != "" {
			var from int
			fmt.Sscanf(rg, "bytes=%d-", &from)
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", from, len(b)-1, len(b)))
			w.WriteHeader(http.StatusPartialContent)
			w.Write(b[from:])
			return
		}
		if f.cut[p] {
			delete(f.cut, p)
			w.Header().Set("Content-Length", fmt.Sprint(len(b)))
			w.Write(b[:len(b)/2]) // the connection breaks halfway
			if hj, ok := w.(http.Hijacker); ok {
				c, _, _ := hj.Hijack()
				c.Close()
			}
			return
		}
		w.Write(b)
	}
}

func TestServerCopy(t *testing.T) {
	fm := &fakeMirror{files: map[string][]byte{}, cut: map[string]bool{}, bad: map[string]bool{}}
	packName, pack := named(strings.Repeat("pack data ", 5000))
	idxName, idx := named("index one")
	snapName, snap := named("snapshot one")
	fm.files["config"] = []byte("repo config")
	fm.files["data/"+packName[:2]+"/"+packName] = pack
	fm.files["index/"+idxName] = idx
	fm.files["snapshots/"+snapName] = snap
	fm.cut["data/"+packName[:2]+"/"+packName] = true
	fm.bad["index/"+idxName] = true
	ts := httptest.NewTLSServer(fm)
	defer ts.Close()
	sum := sha256.Sum256(ts.Certificate().Raw)
	srv := PublishServer{URL: ts.URL, Token: "tok", Pin: hex.EncodeToString(sum[:])}
	dest := t.TempDir()
	c := ServerCopy{Server: ts.URL, Dest: dest, KeepDays: 1}
	res, err := copyServer(context.Background(), srv, c, func(string) {}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Stores != 1 || res.Fetched != 4 {
		t.Errorf("first copy: %+v (asked %v)", res, fm.asked)
	}
	dir := filepath.Join(c.Folder(), "abcdefabcdef")
	for p, want := range fm.files {
		got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(p)))
		if err != nil || string(got) != string(want) {
			t.Errorf("%s: %v", p, err)
		}
	}
	// the broken download carried on from where it stopped; the spoiled one was fetched again
	if !strings.Contains(strings.Join(fm.asked, "\n"), "data/"+packName[:2]+"/"+packName+" bytes=") {
		t.Errorf("no carrying on: %v", fm.asked)
	}
	if _, err := os.Stat(filepath.Join(c.Folder(), "README.txt")); err != nil {
		t.Error("no README")
	}
	// again: nothing new to fetch
	fm.asked = nil
	if res, _ := copyServer(context.Background(), srv, c, func(string) {}, nil); res.Fetched != 0 || len(fm.asked) != 0 {
		t.Errorf("second copy fetched %v", fm.asked)
	}
	// the server's keep rule removes the snapshot: kept here a while, then let go
	delete(fm.files, "snapshots/"+snapName)
	copyServer(context.Background(), srv, c, func(string) {}, nil)
	snapFile := filepath.Join(dir, "snapshots", snapName)
	if _, err := os.Stat(snapFile); err != nil {
		t.Fatal("a file the server removed went at once")
	}
	var st copyState
	b, _ := os.ReadFile(filepath.Join(c.Folder(), ".own-copy.json"))
	json.Unmarshal(b, &st)
	st.Gone["abcdefabcdef"]["snapshots/"+snapName] = time.Now().Add(-48 * time.Hour)
	b, _ = json.Marshal(st)
	os.WriteFile(filepath.Join(c.Folder(), ".own-copy.json"), b, 0o644)
	if res, _ := copyServer(context.Background(), srv, c, func(string) {}, nil); res.Removed != 1 {
		t.Errorf("after its days: %+v", res)
	}
	if _, err := os.Stat(snapFile); err == nil {
		t.Error("still there after its days")
	}
	// a wrong token is refused
	if _, err := copyServer(context.Background(), PublishServer{URL: ts.URL, Token: "nope", Pin: srv.Pin}, c, func(string) {}, nil); err == nil {
		t.Error("a wrong token worked")
	}
}

// TestServerCopyLive copies a real Project OWN server's backups when given
// one (OWN_TEST_PANEL=https://host:8443, OWN_TEST_TOKEN, OWN_TEST_PIN).
func TestServerCopyLive(t *testing.T) {
	u, tok := os.Getenv("OWN_TEST_PANEL"), os.Getenv("OWN_TEST_TOKEN")
	if u == "" || tok == "" {
		t.Skip("no test panel given")
	}
	srv := PublishServer{URL: u, Token: tok, Pin: os.Getenv("OWN_TEST_PIN")}
	c := ServerCopy{Server: u, Dest: t.TempDir()}
	res, err := copyServer(context.Background(), srv, c, func(s string) { t.Log(s) }, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Stores == 0 || res.Fetched == 0 || res.Bytes == 0 {
		t.Fatalf("copied %+v", res)
	}
	t.Logf("copied %+v into %s", res, c.Folder())
	again, err := copyServer(context.Background(), srv, c, func(string) {}, nil)
	if err != nil || again.Fetched != 0 {
		t.Errorf("a second copy fetched %d (%v)", again.Fetched, err)
	}
}
