package stack

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/zaimzamzuri/own-devkit/internal/project"
)

func TestGitStatus(t *testing.T) {
	st := parseGitStatus("## main...origin/main [ahead 2, behind 1]\n M app/Cart.php\n?? notes.txt\n")
	if st.Branch != "main" || st.Ahead != 2 || st.Behind != 1 || st.Changed != 2 || !st.Upstream {
		t.Errorf("%+v", st)
	}
	if st := parseGitStatus("## No commits yet on main\n"); st.Branch != "main" || st.Changed != 0 || st.Upstream {
		t.Errorf("%+v", st)
	}
	// a branch made here and not pushed yet
	if st := parseGitStatus("## try-new-header\n"); st.Branch != "try-new-header" || st.Upstream || st.Ahead != 0 {
		t.Errorf("%+v", st)
	}
}

func TestRepoName(t *testing.T) {
	for in, want := range map[string]string{
		"https://github.com/you/shop.git": "shop",
		"https://github.com/you/shop":     "shop",
		"git@github.com:you/my-site.git":  "my-site",
		"ssh://git@host/team/api.git/":    "api",
	} {
		if got, err := RepoName(in); err != nil || got != want {
			t.Errorf("RepoName(%q) = %q, %v", in, got, err)
		}
	}
	for _, bad := range []string{"--upload-pack=evil", "C:\\code\\shop", "shop"} {
		if _, err := RepoName(bad); err == nil {
			t.Errorf("RepoName(%q) took it", bad)
		}
	}
}

func TestSetEnvKeys(t *testing.T) {
	in := "APP_URL=http://localhost\nDB_CONNECTION=mysql\n# DB_HOST=127.0.0.1\n# DB_PORT=3306\nDB_DATABASE=shop\n"
	out := setEnvKeys(in, map[string]string{"DB_HOST": "127.0.0.1", "DB_PORT": "3317", "APP_URL": "http://shop.localhost", "MAIL_PORT": "1035"})
	for _, want := range []string{"APP_URL=http://shop.localhost\n", "DB_HOST=127.0.0.1\n", "DB_PORT=3317\n", "MAIL_PORT=1035\n", "DB_DATABASE=shop\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "# DB_PORT") {
		t.Errorf("the commented line stayed:\n%s", out)
	}
}

func TestPulseParsing(t *testing.T) {
	sites := map[string]string{"shop.localhost": "shop"}
	ports := map[string]string{"8101": "shop"}
	e, ok := visit(`{"level":"info","ts":1796000000.5,"msg":"handled request","request":{"method":"GET","host":"shop.localhost","uri":"/cart"},"duration":0.038,"status":200}`, sites, ports)
	if !ok || e.App != "shop" || e.Kind != "GET" || e.Text != "/cart" || e.Tail != "200 · 38 ms" || e.Level != "ok" {
		t.Errorf("visit: %+v", e)
	}
	if _, ok := visit(`{"request":{"method":"GET","host":"shop.localhost","uri":"/build/assets/app.js"},"status":200}`, sites, ports); ok {
		t.Error("an asset showed")
	}
	if e, _ := visit(`{"request":{"method":"POST","host":"192.168.1.5:8101","uri":"/checkout"},"status":500,"duration":0.4}`, sites, ports); e.App != "shop" || e.Level != "error" {
		t.Errorf("a shared visit: %+v", e)
	}
	dir := filepath.Join(string(filepath.Separator), "kit", "www", "shop")
	infos := []project.Info{{Name: "shop", Dir: dir}}
	e, ok = phpError(`[01-Dec-2026 12:04:35 UTC] PHP Warning:  Undefined array key "qty" in `+filepath.Join(dir, "app", "CartService.php")+` on line 42`, infos)
	if !ok || e.App != "shop" || e.Level != "warn" || e.Tail != "CartService.php:42" {
		t.Errorf("php: %+v", e)
	}
	if e, _ := phpError(`[01-Dec-2026 12:05:00 UTC] PHP Fatal error:  Uncaught Error: Call to undefined function x()`, infos); e.Level != "error" {
		t.Errorf("fatal: %+v", e)
	}
	p := &Pulse{offsets: map[string]int64{}, mail: map[string]bool{}}
	for i := 0; i < pulseKeep+5; i++ {
		p.add(Event{Text: "x"})
	}
	if got := p.Since(pulseKeep); len(got) != 5 || got[0].Seq != pulseKeep+1 {
		t.Errorf("Since: %d", len(got))
	}
}

func TestQR(t *testing.T) {
	svg := qrSVG("http://192.168.1.23:8101")
	if !strings.HasPrefix(svg, "<svg") || strings.Count(svg, "h1v1h-1z") < 100 {
		t.Errorf("qr: %.80s…", svg)
	}
}

func TestAtLeast(t *testing.T) {
	for _, c := range []struct {
		v, min string
		ok     bool
	}{{"8.4.28", "8.2", true}, {"8.1.34", "8.2", false}, {"24.22.3", "20.9", true}, {"20.1.0", "20.9", false}, {"3.14.10", "3.14", true}, {"1.0", "", true}} {
		if atLeast(c.v, c.min) != c.ok {
			t.Errorf("atLeast(%s, %s)", c.v, c.min)
		}
	}
}

// A project that needs a tool this system's kit doesn't have runs with the
// person's own, or says what to do.
func TestToolNotInTheKit(t *testing.T) {
	s, _ := OpenAt(t.TempDir(), true)
	in := project.Info{Name: "blog", Dir: t.TempDir(), Needs: []project.Need{{Tool: "no-such-tool"}}}
	err := s.Prepare(context.Background(), in, func(string) {}, nil)
	if err == nil || !strings.Contains(err.Error(), "Install no-such-tool yourself") {
		t.Errorf("a tool that's nowhere: %v", err)
	}
	own := "sh"
	if runtime.GOOS == "windows" {
		own = "cmd"
	}
	in.Needs[0].Tool = own
	if err := s.Prepare(context.Background(), in, func(string) {}, nil); err != nil {
		t.Errorf("a tool of the person's own: %v", err)
	}
	if got := errNotHere("ruby").Error(); !strings.Contains(got, "it needs Ruby, which OWN DevKit doesn't bring to "+systemName) {
		t.Error(got)
	}
}

// The page for an address with no project says so, and which there are.
func TestNoProjectPage(t *testing.T) {
	sites := []webSite{{Name: "shop", Host: "shop.localhost", Serve: "static"}}
	url := func(h string) string { return "http://" + h }
	none, index := indexPage(sites, nil, url, true), indexPage(sites, nil, url, false)
	for _, p := range []string{none, index} {
		if !strings.Contains(p, `<a href="http://shop.localhost">`) {
			t.Errorf("the project isn't on the page:\n%s", p)
		}
	}
	if !strings.Contains(none, "<h1>No project at this address</h1>") || strings.Contains(index, "No project") {
		t.Errorf("the pages say:\n%s\n%s", none, index)
	}
}

// A Laravel project just made says http://localhost:8000: its uploads and
// the links in its emails would go there.
func TestNewLaravel(t *testing.T) {
	s, err := OpenAt(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	dir := s.ProjectDir("My Shop")
	os.MkdirAll(dir, 0o755)
	if err := s.NewLaravel(dir); err != nil || fileExists(filepath.Join(dir, ".env")) {
		t.Errorf("with no .env: %v", err)
	}
	os.WriteFile(filepath.Join(dir, "composer.json"), []byte(`{"require":{"laravel/framework":"^13.0"}}`), 0o644)
	os.WriteFile(filepath.Join(dir, ".env"), []byte("APP_NAME=Laravel\nAPP_KEY=base64:x\nAPP_URL=http://localhost:8000\n\nDB_CONNECTION=sqlite\n# DB_HOST=127.0.0.1\n# DB_PORT=3306\nMAIL_MAILER=log\n"), 0o644)
	if err := s.NewLaravel(dir); err != nil {
		t.Fatal(err)
	}
	if got, want := readFile(filepath.Join(dir, ".env")), "APP_NAME=Laravel\nAPP_KEY=base64:x\nAPP_URL=http://my-shop.localhost\n\nDB_CONNECTION=sqlite\n# DB_HOST=127.0.0.1\n# DB_PORT=3306\nMAIL_MAILER=log\n"; got != want {
		t.Errorf("%q\nnot\n%q", got, want)
	}
}

// A project's own server, in the ways one can be: this test's own program.
func TestHelperServe(t *testing.T) {
	how := os.Getenv("OWN_TEST_SERVE")
	switch how {
	case "":
		return
	case "ends":
		fmt.Println("Cannot find module 'left-pad'")
		os.Exit(1)
	case "late":
		time.Sleep(700 * time.Millisecond)
		l, err := net.Listen("tcp", "127.0.0.1:"+os.Getenv("PORT"))
		if err != nil {
			t.Fatal(err)
		}
		defer l.Close()
	}
	time.Sleep(time.Minute)
}

// "It's running" is said when a project's server answers, not when it was
// started: one that ends again is an error, one that answers nowhere is told.
func TestRunProjectAnswers(t *testing.T) {
	s, err := OpenAt(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	in := project.Info{Name: "shop", Dir: t.TempDir(), Dev: []project.Command{
		{Name: "web", Args: []string{self, "-test.run=^TestHelperServe$"}, Show: "npm run dev", Serves: true},
	}}
	port := s.ProjectPort("shop")
	t.Cleanup(func() { s.StopProject("shop") })

	t.Setenv("OWN_TEST_SERVE", "ends")
	if err := s.RunProject(t.Context(), in); err == nil || err.Error() != "npm run dev started, but ended again: its log says why" {
		t.Errorf("a server that ended: %v", err)
	}
	if said := s.ProjectLog(in)["web"]; !strings.Contains(said, "left-pad") {
		t.Errorf("its log says %q", said)
	}

	t.Setenv("OWN_TEST_SERVE", "late")
	if err := s.RunProject(t.Context(), in); err != nil || !listening(port) {
		t.Errorf("one that takes a moment: %v, and port %d answers: %v", err, port, listening(port))
	}
	if n := s.TakeNotes(); len(n) > 0 {
		t.Errorf("there's nothing to tell about it: %q", n)
	}
	s.StopProject("shop")

	// one that only starts the server, and ends itself
	l, err := net.Listen("tcp", fmt.Sprint("127.0.0.1:", port))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.answers(t.Context(), in, time.Second); err != nil {
		t.Errorf("a server that something else started: %v", err)
	}
	l.Close()

	// one that uses a port of its own
	t.Setenv("OWN_TEST_SERVE", "never")
	cmd, err := s.command(t.Context(), in, in.Dev[0].Args)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.spawnCmd(procPrefix("shop")+"web", s.projectLog("shop", "web"), cmd, "npm start"); err != nil {
		t.Fatal(err)
	}
	if err := s.answers(t.Context(), in, 500*time.Millisecond); err != nil {
		t.Errorf("a server on a port of its own: %v", err)
	}
	if n := strings.Join(s.TakeNotes(), " "); !strings.Contains(n, fmt.Sprintf("nothing answers on port %d yet", port)) || !strings.Contains(n, "in PORT") {
		t.Errorf("told about it: %q", n)
	}
	in.Dev[0].Args = append(in.Dev[0].Args, "--port={port}")
	s.answers(t.Context(), in, 100*time.Millisecond)
	if n := strings.Join(s.TakeNotes(), " "); !strings.HasSuffix(n, "yet.") {
		t.Errorf("one that's told its port, too: %q", n)
	}
}
