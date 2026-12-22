package stack

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakePanel answers like a Project OWN panel with one site.
func fakePanel(t *testing.T, branch string) (*httptest.Server, *int) {
	deploys := 0
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer good-token" {
			http.Error(w, `{"error":"not signed in"}`, http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.Method + " " + r.URL.Path {
		case "GET /api/sites":
			w.Write([]byte(`[{"id":"s1","domain":"shop.example.com","kind":"php","level":"deploy"}]`))
		case "GET /api/sites/s1/deploy":
			w.Write([]byte(`{"connected":true,"repo":"git@example.com:me/shop.git","branch":"` + branch + `","history":[]}`))
		case "POST /api/sites/s1/deploy":
			deploys++
			w.Write([]byte(`{"job":"j1"}`))
		case "GET /api/jobs/j1":
			w.Write([]byte(`{"id":"j1","status":"done","log":"Deployed release 20261201"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	return srv, &deploys
}

func TestConnectServerPinsItsCertificate(t *testing.T) {
	srv, _ := fakePanel(t, "main")
	defer srv.Close()
	s, _ := OpenAt(t.TempDir(), true)
	_, err := s.ConnectServer(context.Background(), srv.URL, "good-token", "")
	var u *UntrustedError
	if !errors.As(err, &u) || len(u.Fingerprint) != 64 {
		t.Fatalf("a self-signed panel was trusted without asking: %v", err)
	}
	if _, err := s.ConnectServer(context.Background(), srv.URL, "good-token", strings.Repeat("ab", 32)); !errors.As(err, &u) {
		t.Fatalf("a wrong pin was accepted: %v", err)
	}
	sites, err := s.ConnectServer(context.Background(), srv.URL, "good-token", PrettyFingerprint(u.Fingerprint))
	if err != nil || len(sites) != 1 || sites[0].Domain != "shop.example.com" {
		t.Fatalf("sites = %v, %v", sites, err)
	}
	if got, ok := s.ServerFor(srv.URL); !ok || got.Pin != u.Fingerprint {
		t.Errorf("not kept with its pin: %+v", got)
	}
	if _, err := s.ConnectServer(context.Background(), srv.URL, "bad-token", u.Fingerprint); err == nil || !strings.Contains(err.Error(), "token") {
		t.Errorf("a wrong token: %v", err)
	}
	for in, want := range map[string]string{"panel.example.com:8443": "https://panel.example.com:8443", "https://p.example.com/x/": "https://p.example.com"} {
		if got, err := NormalizeServer(in); err != nil || got != want {
			t.Errorf("NormalizeServer(%q) = %q, %v", in, got, err)
		}
	}
	if _, err := NormalizeServer("http://insecure.example.com"); err == nil {
		t.Error("plain HTTP accepted")
	}
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	program, err := lookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(program, append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v %s", args, err, out)
	}
}

func TestPublish(t *testing.T) {
	if _, err := lookPath("git"); err != nil {
		t.Skip("no git here")
	}
	srv, deploys := fakePanel(t, "main")
	defer srv.Close()
	s, _ := OpenAt(t.TempDir(), true)
	// a remote, and the project cloned from it with one commit not pushed
	remote := filepath.Join(t.TempDir(), "shop.git")
	os.MkdirAll(remote, 0o755)
	git(t, remote, "init", "-q", "--bare", "-b", "main")
	dir := s.ProjectDir("shop")
	os.MkdirAll(dir, 0o755)
	git(t, dir, "init", "-q", "-b", "main")
	git(t, dir, "remote", "add", "origin", remote)
	os.WriteFile(filepath.Join(dir, "index.php"), []byte("<?php echo 1;"), 0o644)
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "first")
	git(t, dir, "push", "-q", "-u", "origin", "main")
	os.WriteFile(filepath.Join(dir, "index.php"), []byte("<?php echo 2;"), 0o644)
	git(t, dir, "commit", "-q", "-am", "second")

	var fp *UntrustedError
	_, err := s.ConnectServer(context.Background(), srv.URL, "good-token", "")
	errors.As(err, &fp)
	if _, err := s.ConnectServer(context.Background(), srv.URL, "good-token", fp.Fingerprint); err != nil {
		t.Fatal(err)
	}
	s.Update(func(st *Settings) {
		st.Publish = map[string]PublishLink{"shop": {Server: srv.URL, Site: "s1", Domain: "shop.example.com"}}
	})

	// uncommitted changes stop it
	os.WriteFile(filepath.Join(dir, "draft.txt"), []byte("x"), 0o644)
	if _, err := s.Publish(context.Background(), "shop", func(string) {}); err == nil || !strings.Contains(err.Error(), "committed") {
		t.Fatalf("published with changes not committed: %v", err)
	}
	os.Remove(filepath.Join(dir, "draft.txt"))

	var steps []string
	u, err := s.Publish(context.Background(), "shop", func(x string) { steps = append(steps, x) })
	if err != nil || u != "https://shop.example.com" || *deploys != 1 {
		t.Fatalf("publish: %q, %v, deploys %d, steps %v", u, err, *deploys, steps)
	}
	if !strings.Contains(strings.Join(steps, "|"), "git push (1 commits)") {
		t.Errorf("didn't push: %v", steps)
	}
	if out, _ := exec.Command("git", "-C", remote, "log", "--oneline", "-1").Output(); !strings.Contains(string(out), "second") {
		t.Errorf("the remote didn't get the commit: %s", out)
	}
}

func TestPublishOtherBranch(t *testing.T) {
	if _, err := lookPath("git"); err != nil {
		t.Skip("no git here")
	}
	srv, deploys := fakePanel(t, "production")
	defer srv.Close()
	s, _ := OpenAt(t.TempDir(), true)
	dir := s.ProjectDir("shop")
	os.MkdirAll(dir, 0o755)
	git(t, dir, "init", "-q", "-b", "main")
	os.WriteFile(filepath.Join(dir, "a"), []byte("a"), 0o644)
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "a")
	var fp *UntrustedError
	_, err := s.ConnectServer(context.Background(), srv.URL, "good-token", "")
	errors.As(err, &fp)
	s.ConnectServer(context.Background(), srv.URL, "good-token", fp.Fingerprint)
	s.Update(func(st *Settings) {
		st.Publish = map[string]PublishLink{"shop": {Server: srv.URL, Site: "s1", Domain: "shop.example.com"}}
	})
	if _, err := s.Publish(context.Background(), "shop", func(string) {}); err == nil || !strings.Contains(err.Error(), "production") || *deploys != 0 {
		t.Fatalf("deployed the wrong branch: %v", err)
	}
}

func TestRestoredPathAndPassword(t *testing.T) {
	if filepath.Separator == '\\' {
		if got := snapPath(`E:\Kit\www\shop`); got != "/E/Kit/www/shop" {
			t.Errorf("snapPath = %s", got)
		}
	} else if got := snapPath("/kit/www/shop"); got != "/kit/www/shop" {
		t.Errorf("snapPath = %s", got)
	}
	if got := resticErr("restoring…\nignoring error for \\C\\Users: Access is denied.\nSummary: Restored 13 / 14\nFatal: There were 1 errors\n"); !strings.Contains(got, "Access is denied") || strings.Contains(got, "Summary") {
		t.Errorf("resticErr = %q", got)
	}
	s, _ := OpenAt(t.TempDir(), true)
	a, err := s.BackupPassword()
	b, _ := s.BackupPassword()
	if err != nil || a != b || len(a) != 35 || strings.Count(a, "-") != 5 {
		t.Errorf("password %q, %v (and again %q)", a, err, b)
	}
	if !snapIDRe("a1b2c3d4") || snapIDRe("../x") || snapIDRe("--help") {
		t.Error("snapshot IDs")
	}
}

func TestRetentionAndPatterns(t *testing.T) {
	if got := strings.Join(DefaultRetention.forgetArgs(), " "); got != "--keep-within 24h --keep-within-daily 14d --keep-within-weekly 56d --keep-within-monthly 12m" {
		t.Errorf("default retention = %s", got)
	}
	if got := strings.Join(Retention{Days: 30, Years: 3}.forgetArgs(), " "); got != "--keep-within-daily 30d --keep-within-yearly 3y" {
		t.Errorf("retention = %s", got)
	}
	if (Retention{All: true}).forgetArgs() != nil || (Retention{All: true}).Check() != nil {
		t.Error("keep every backup")
	}
	if (Retention{}).Check() == nil || (Retention{Hours: -1, Days: 3}).Check() == nil || (Retention{Hours: 1}).Check() != nil {
		t.Error("retention checks")
	}
	var b BackupSettings
	if b.Interval() != time.Hour || b.Retention() != DefaultRetention {
		t.Error("backup defaults")
	}
	b.Every = 15
	if b.Interval() != 15*time.Minute {
		t.Error("interval")
	}
	if got := globSafe("/public/[id]/*$HOME?.php"); got != "/public/?id?/??HOME?.php" {
		t.Errorf("globSafe = %s", got)
	}
	d := t.TempDir()
	os.Mkdir(filepath.Join(d, "shop-restored"), 0o755)
	os.Mkdir(filepath.Join(d, "shop-restored-2"), 0o755)
	if got := freeDir(filepath.Join(d, "shop-restored")); filepath.Base(got) != "shop-restored-3" {
		t.Errorf("freeDir = %s", got)
	}
}
