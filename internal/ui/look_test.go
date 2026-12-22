package ui

import (
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zaimzamzuri/own-devkit/internal/stack"
)

// The look picked in the window is kept, the page starts with it, and the
// window around the page hears of it.
func TestLook(t *testing.T) {
	st, err := stack.OpenAt(filepath.Join(t.TempDir(), "kit"), false)
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{stack: st, token: "tok", addr: "127.0.0.1:1", version: "test", jobs: map[string]*job{}, busy: map[string]bool{}}
	h := s.routes()
	var heard []string
	SetLook = func(look string, dark bool) {
		heard = append(heard, look+map[bool]string{true: "+dark", false: "+light"}[dark])
	}
	defer func() { SetLook = nil }()
	page := func() string {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "http://127.0.0.1:1/", nil))
		b, _ := io.ReadAll(w.Body)
		return string(b)
	}
	post := func(body string) int {
		r := httptest.NewRequest("POST", "http://127.0.0.1:1/api/window", strings.NewReader(body))
		r.Header.Set("X-Token", "tok")
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	if p := page(); !strings.Contains(p, `<html lang="en" data-look="">`) || !strings.Contains(p, `<script src="look.js">`) {
		t.Fatalf("a new kit's page: %.200s", p)
	}
	if c := post(`{"look":"light","dark":false}`); c != http.StatusOK {
		t.Fatalf("light: %d", c)
	}
	if !strings.Contains(page(), `data-look="light"`) {
		t.Error("the choice isn't on the page")
	}
	if c := post(`{"dark":true}`); c != http.StatusOK || st.Settings().Look != "light" {
		t.Errorf("saying what's on changed the choice: %d, %q", c, st.Settings().Look)
	}
	if c := post(`{"look":"\"><script>","dark":true}`); c == http.StatusOK || st.Settings().Look != "light" {
		t.Errorf("a made-up look was taken: %d, %q", c, st.Settings().Look)
	}
	if c := post(`{"look":"","dark":true}`); c != http.StatusOK || !strings.Contains(page(), `data-look=""`) {
		t.Error("automatic again")
	}
	if got := strings.Join(heard, " "); got != "light+light light+dark +dark" {
		t.Errorf("the window heard %q", got)
	}
}
