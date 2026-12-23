package stack

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
)

// Two folders whose names make the same address, and one whose name makes
// none: every other project keeps running, and each says how it is.
func TestTwins(t *testing.T) {
	s, err := OpenAt(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"My Shop", "my-shop", "Other_One", "other one", "商店", "blog"} {
		os.MkdirAll(s.ProjectDir(name), 0o755)
		os.WriteFile(filepath.Join(s.ProjectDir(name), "index.html"), []byte("hi"), 0o644)
	}
	// a Mac has these as names too: they'd be settings of their own in the
	// web server's
	if runtime.GOOS != "windows" {
		for _, name := range []string{"a\nb", `c\d`} {
			if err := os.Mkdir(s.ProjectDir(name), 0o755); err != nil {
				t.Fatal(err)
			}
		}
	}
	if n, l := len(s.Projects()), len(s.ScanProjects()); n != 6 || l != 6 {
		t.Error(n, "and", l, "projects, not 6")
	}
	got := map[string]string{}
	for _, w := range s.webPlan() {
		if got[w.Host] != "" {
			t.Error("two at", w.Host)
		}
		got[w.Host] = w.Name
	}
	want := map[string]string{"my-shop.localhost": "my-shop", "other-one.localhost": "Other_One", "site-61f96c.localhost": "商店", "blog.localhost": "blog"}
	for host, name := range want {
		if got[host] != name {
			t.Errorf("%s is %s, not %s", host, got[host], name)
		}
	}
	if len(got) != len(want) {
		t.Error(got)
	}
	for name, twin := range map[string]string{"My Shop": "my-shop", "my-shop": "", "other one": "Other_One", "Other_One": "", "商店": "", "MY SHOP": "my-shop", "new": ""} {
		if o := s.Twin(name); o != twin {
			t.Errorf("%s's twin is %q, not %q", name, o, twin)
		}
	}
	in := s.DetectProject(s.ProjectDir("My Shop"))
	if in.Twin != "my-shop" || in.Serve != "" || len(in.Notes) != 1 || !strings.Contains(in.Notes[0], "my-shop.localhost") {
		t.Errorf("%+v", in)
	}
	yes := true
	if err := s.RunProject(t.Context(), in); err == nil || !strings.Contains(err.Error(), "another name") {
		t.Error("it runs:", err)
	}
	if err := s.SetShare(t.Context(), "My Shop", &yes, nil, nil); err == nil || len(s.Settings().Shares) != 0 {
		t.Error("it's shared:", err)
	}
	if in := s.DetectProject(s.ProjectDir("my-shop")); in.Twin != "" || in.Serve != "static" {
		t.Errorf("%+v", in)
	}
	for _, in := range s.ScanProjects() {
		if (in.Twin != "") != (in.Name == "My Shop" || in.Name == "other one") {
			t.Errorf("%s: twin %q", in.Name, in.Twin)
		}
	}
}

// What WP-CLI is asked to look for when a site's database moves.
func TestMovePattern(t *testing.T) {
	const start, end = `https?:(\\*/)\g{1}(?:`, `)(?![\w-]|\.\w|:\d)`
	const devices = `|\d+\.\d+\.\d+\.\d+:8101|[\w-]+\.[\w-]+\.ts\.net:8101|[\w-]+\.trycloudflare\.com`
	const shop = `shop\.localhost(?::\d+)?`
	type l = []string
	for _, c := range []struct {
		what       string
		homes, own l
		to         string
		share      int
		find, with string
	}{
		{"to the server", l{"http://shop.localhost", "http://shop.localhost"}, l{"http://shop.localhost"}, "https://example.com", 0,
			shop, "https:${1}${1}example.com"},
		{"from another port, shared", l{"http://shop.localhost:8080", "http://shop.localhost"}, l{"http://shop.localhost:8080"}, "https://example.com", 8101,
			shop + devices, "https:${1}${1}example.com"},
		{"WordPress in a folder of its own", l{"http://shop.localhost"}, l{"http://shop.localhost:8080/wp"}, "https://example.com", 0,
			shop, "https:${1}${1}example.com"},
		{"in one also in the database, which has another address", l{"http://shop.localhost", "http://old.example.com"}, l{"http://shop.localhost/wp", "http://old.example.com/wp"}, "https://example.com", 0,
			`old\.example\.com|` + shop, "https:${1}${1}example.com"},
		{"the site was in a folder", l{"http://shop.localhost/blog", "http://shop.localhost"}, l{"http://shop.localhost/blog"}, "https://example.com", 0,
			shop + `\g{1}blog|` + shop, "https:${1}${1}example.com"},
		{"so was the live one", l{"https://example.com/blog"}, l{"https://example.com/blog"}, "https://example.com", 0,
			`example\.com\g{1}blog`, "https:${1}${1}example.com"},
		{"from a folder of another server on this computer", l{"http://localhost/shop"}, l{"http://localhost/shop/wp"}, "https://example.com", 0,
			`localhost\g{1}shop`, "https:${1}${1}example.com"},
		{"a copy of the live site itself", l{"https://Example.com", "http://shop.localhost"}, l{"https://example.com/wp"}, "https://example.com", 0,
			shop, "https:${1}${1}example.com"},
		{"a live site that's HTTPS now", l{"http://example.com"}, l{"http://example.com/wp"}, "https://example.com", 0,
			`example\.com`, "https:${1}${1}example.com"},
		{"half of one", l{"https://example.com"}, l{"http://example.com/wp"}, "https://example.com", 0,
			`example\.com`, "https:${1}${1}example.com"},
		{"a site with a front of its own", l{"http://localhost:3000", "http://shop.localhost"}, l{"http://shop.localhost"}, "https://example.com", 0,
			`localhost:3000|` + shop, "https:${1}${1}example.com"},
		{"from the server", l{"http://blog.localhost:8080", "https://www.example.com"}, l{"https://example.com"}, "http://blog.localhost:8080", 0,
			`www\.example\.com|example\.com`, "http:${1}${1}blog.localhost:8080"},
	} {
		if find, with := movePattern(c.homes, c.own, c.to, c.share); find != start+c.find+end || with != c.with {
			t.Errorf("%s:\n%s\n%s\nnot\n%s\n%s", c.what, find, with, start+c.find+end, c.with)
		}
	}
	if find, _ := movePattern(l{"https://example.com"}, l{"https://example.com/wp"}, "https://example.com", 0); find != "" {
		t.Error("there's nothing to change, and it looks for", find)
	}
}

func TestDumpedOption(t *testing.T) {
	f := filepath.Join(t.TempDir(), "x.sql")
	os.WriteFile(f, []byte("INSERT INTO `wp_commentmeta` (`meta_id`, `comment_id`, `meta_key`, `meta_value`) VALUES \n('1', '1', 'siteurl', 'https://no.example.com');\n"+
		"INSERT INTO `wp_options` (`option_id`, `option_name`, `option_value`, `autoload`) VALUES \n('1', 'cron', 'it\\'s a, \\'siteurl\\', \\'x\\'', 'on'),\n('2', 'siteurl', 'https://example.com', 'on'),\n('3', 'home', 'https://example.com', 'on');\n"), 0o644)
	if got := dumpedOption(f, "siteurl"); got != "https://example.com" {
		t.Error(got)
	}
	if got := dumpedOption(f, "blogname"); got != "" {
		t.Error(got)
	}
	// a multisite's other sites have theirs, in tables that may come first
	other := "INSERT INTO `wp_2_options` (`option_id`, `option_name`, `option_value`, `autoload`) VALUES \n('2', 'siteurl', 'https://two.example.com', 'on');\n"
	os.WriteFile(f, []byte(other+readFile(f)), 0o644)
	if got := dumpedOption(f, "siteurl"); got != "https://example.com" {
		t.Error(got)
	}
	os.WriteFile(f, []byte(other), 0o644) // (or the site's own tables are called wp_2_)
	if got := dumpedOption(f, "siteurl"); got != "https://two.example.com" {
		t.Error(got)
	}
}

// A public link that's on ends with the web server, and starts again when
// that does: never before, and not when it's off by then.
func TestResumeShares(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("its cloudflared is a shell script")
	}
	s, err := OpenAt(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(s.ProjectDir("shop"), 0o755)
	os.MkdirAll(s.ProjectDir("blog"), 0o755)
	program := filepath.Join(s.ToolDir("cloudflared", "1.0"), "cloudflared")
	os.MkdirAll(filepath.Dir(program), 0o755)
	os.WriteFile(program, []byte("#!/bin/sh\necho \"$@\" https://a-b.trycloudflare.com\nexec sleep 60\n"), 0o755)
	os.WriteFile(filepath.Join(filepath.Dir(program), ".own-build"), nil, 0o644)
	s.Update(func(st *Settings) {
		st.Active = map[string]string{"cloudflared": "1.0"}
		st.Shares = map[string]Share{"shop": {Public: true, Port: 8101}, "blog": {Port: 8102}}
	})
	// Cloudflare gives a name, which exists a little later
	var asked atomic.Int32
	defer func(was func(context.Context) func(string) bool) { linkNames = was }(linkNames)
	linkNames = func(context.Context) func(string) bool {
		return func(name string) bool {
			if name != "a-b.trycloudflare.com" {
				t.Error("asked for", name)
			}
			if s.publicLink("shop") != "" {
				t.Error("shown before it can be opened")
			}
			return asked.Add(1)%3 == 0
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	over := make(chan bool)
	go func() { s.ResumeShares(ctx); close(over) }()
	defer func() { cancel(); <-over; s.stopPIDs("tunnel-") }()
	link := func() string { return s.ShareStatus("shop").PublicURL }
	time.Sleep(300 * time.Millisecond)
	if link() != "" {
		t.Error("a link, and no web server")
	}
	caddy, err := catalog.Get("caddy")
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		web := exec.Command("sleep", "60")
		hide(web)
		if err := web.Start(); err != nil {
			t.Fatal(err)
		}
		go web.Wait()
		s.keepPID("caddy", web.Process.Pid)
		for i := 0; i < 60 && link() == ""; i++ {
			time.Sleep(100 * time.Millisecond)
		}
		if link() != "https://a-b.trycloudflare.com" || !strings.Contains(tail(s.logFile("tunnel-shop"), 1000), "http://127.0.0.1:8101 ") {
			t.Error("no link once the web server runs:", link())
		}
		if s.pidAlive("tunnel-blog") {
			t.Error("a link that's off was started")
		}
		s.Stop(ctx, caddy)
		if s.pidAlive("tunnel-shop") || !s.ShareStatus("shop").PublicDown {
			t.Error("the link outlives the web server")
		}
		if _, err := s.startTunnel(ctx, "shop", nil); err == nil || s.pidAlive("tunnel-shop") {
			t.Error("one started when the web server had stopped:", err)
		}
	}
	// one that ends says why, and at once
	os.WriteFile(program, []byte("#!/bin/sh\necho no network\n"), 0o755)
	web := exec.Command("sleep", "60")
	hide(web)
	web.Start()
	go web.Wait()
	s.keepPID("caddy", web.Process.Pid)
	defer s.Stop(context.Background(), caddy)
	began := time.Now()
	if _, err := s.startTunnel(ctx, "blog", nil); err == nil || !strings.Contains(err.Error(), "no network") || time.Since(began) > 5*time.Second {
		t.Errorf("after %v: %v", time.Since(began), err)
	}
}
