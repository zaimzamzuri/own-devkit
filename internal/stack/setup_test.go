package stack

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The Mac's Git gets a command that says where its parts are, and signs in
// in the browser if it has the helper for that; done twice, once.
func TestGitCommand(t *testing.T) {
	dir := t.TempDir()
	put := func(text string, path ...string) string {
		f := filepath.Join(append([]string{dir}, path...)...)
		os.MkdirAll(filepath.Dir(f), 0o755)
		os.WriteFile(f, []byte(text), 0o755)
		return f
	}
	put("", "bin", "git")
	conf := put("[include]\n\tpath=/etc/gitconfig\n", "etc", "gitconfig")
	read := func(f string) string { b, _ := os.ReadFile(f); return string(b) }
	if err := gitCommand(dir); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(read(conf), "credential") {
		t.Errorf("it's told to use a helper it doesn't have: %s", read(conf))
	}
	if c := read(filepath.Join(dir, "cmd", "git")); !strings.Contains(c, "GIT_EXEC_PATH=$d/libexec/git-core") || !strings.Contains(c, `exec "$d/bin/git" "$@"`) {
		t.Errorf("cmd/git: %s", c)
	}
	if fileExists(filepath.Join(dir, "cmd", "scalar")) {
		t.Error("cmd/scalar, with no scalar")
	}
	put("", "libexec", "git-core", "git-credential-manager")
	for range 2 {
		if err := gitCommand(dir); err != nil {
			t.Fatal(err)
		}
	}
	if c := read(conf); !strings.HasPrefix(c, "[include]") || strings.Count(c, "[credential]\n\thelper = manager\n") != 1 {
		t.Errorf("etc/gitconfig: %s", c)
	}
}

func TestPharCommand(t *testing.T) {
	dir := t.TempDir()
	if err := pharCommand(dir, "wp", "wp-cli.phar"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "wp"))
	if string(b) != "#!/bin/sh\nphp \"$(dirname \"$0\")/wp-cli.phar\" \"$@\"\n" {
		t.Errorf("wp: %s", b)
	}
	if bat := fileExists(filepath.Join(dir, "wp.bat")); bat != (runtime.GOOS == "windows") {
		t.Errorf("wp.bat there: %v", bat)
	}
}
