package stack

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
)

// A version counts as installed only when its last step is done: one that
// the computer went off in the middle of must be added again, not used.
func TestInstalledWhenWhole(t *testing.T) {
	s, err := OpenAt(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	zip, list := zipOf(t, map[string]string{"php.ini-development": "; php\n", "php.exe": "x", "php": "x"}), []byte("certificates")
	var during []string
	fail := true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/php.zip":
			w.Write(zip)
		case fail:
			http.NotFound(w, r)
		default:
			during = append(during, "asked: "+strings.Join(s.Installed("php"), ","))
			w.Write(list)
		}
	}))
	defer srv.Close()
	ca := catalog.All().CACert
	was := *ca
	*ca = catalog.Build{Version: "test", URL: srv.URL + "/cacert.pem", SHA256: sum(list), Size: int64(len(list)), Format: "file"}
	defer func() { *ca = was }()
	tool := catalog.Tool{Name: "php", Title: "PHP", Bin: []string{""}, Versions: []catalog.Build{
		{Version: "8.5.1", Line: "8.5", URL: srv.URL + "/php.zip", SHA256: sum(zip), Size: int64(len(zip)), Format: "zip"}}}
	if _, err := s.Install(context.Background(), tool, tool.Versions[0], nil); err == nil || !strings.Contains(err.Error(), "setting it up failed") {
		t.Fatalf("without its certificates: %v", err)
	}
	if got := s.Installed("php"); len(got) != 0 || s.Active("php") != "" {
		t.Errorf("installed after its last step failed: %v", got)
	}
	fail = false
	if _, err := s.Install(context.Background(), tool, tool.Versions[0], nil); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(during, []string{"asked: "}) {
		t.Errorf("in the middle of its last step: %q, wanted it asked for once, with nothing installed", during)
	}
	if got := s.Installed("php"); !slices.Equal(got, []string{"8.5.1"}) || s.Active("php") != "8.5.1" {
		t.Errorf("installed: %v, in use: %q", got, s.Active("php"))
	}
	if b, _ := os.ReadFile(s.ToolDir("php", "8.5.1") + "/extras/ssl/cacert.pem"); string(b) != "certificates" {
		t.Errorf("its certificates: %q", b)
	}
}

// What a developer has set for Docker in Git Bash doesn't reach the make
// that compiles a gem, and stays for everything else.
func TestRubyEnv(t *testing.T) {
	s := &Stack{Root: t.TempDir()}
	env := []string{"Path=C:\\Windows", "Msys_No_PathConv=1", "HOMEDRIVE=C:", "MSYS2_ARG_CONV_EXCL=*", "MSYSTEM=MINGW64"}
	all := slices.Clone(env)
	if got := s.rubyEnv(filepath.Join(s.ToolDir("ruby", "4.0.1"), "bin", "gem.cmd"), env); !slices.Equal(got, []string{"Path=C:\\Windows", "HOMEDRIVE=C:", "MSYSTEM=MINGW64"}) {
		t.Errorf("for gem: %q", got)
	}
	if got := s.rubyEnv(filepath.Join(s.ToolDir("node", "24.1.0"), "npm.cmd"), env); !slices.Equal(got, all) || !slices.Equal(env, all) {
		t.Errorf("for npm: %q, and what it was given is now %q", got, env)
	}
}
