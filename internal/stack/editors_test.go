package stack

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
)

// An editor's extensions and settings follow it from version to version,
// survive removing the last one, and come back with the next install.
func TestEditorDataTravels(t *testing.T) {
	s, _ := OpenAt(t.TempDir(), true)
	code := catalog.Tool{Name: "vscode", Title: "VS Code", Editor: &catalog.Editor{Exe: "Code.exe", Data: "data"}}
	place := func(v string) {
		t.Helper()
		d := s.ToolDir("vscode", v)
		os.MkdirAll(d, 0o755)
		os.WriteFile(filepath.Join(d, ".own-build"), []byte(v), 0o644)
		if err := s.editorPlaced(code, d); err != nil {
			t.Fatal(err)
		}
	}
	ext := func(v string) string { return filepath.Join(s.ToolDir("vscode", v), "data", "extensions", "php.txt") }
	place("1.0")
	if err := s.Use(code, "1.0"); err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Dir(ext("1.0")), 0o755)
	os.WriteFile(ext("1.0"), []byte("intelephense"), 0o644)

	place("2.0")
	if err := s.Use(code, "2.0"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(ext("2.0")); string(b) != "intelephense" {
		t.Fatal("the extensions didn't move to the new version")
	}
	if fileExists(filepath.Join(s.ToolDir("vscode", "1.0"), "data")) {
		t.Error("the old version still has a data folder")
	}
	if exe, _ := s.EditorExe(code); exe != filepath.Join(s.ToolDir("vscode", "2.0"), "Code.exe") {
		t.Errorf("EditorExe = %s", exe)
	}
	if err := s.Remove(code, "1.0"); err != nil {
		t.Fatal(err)
	}
	if err := s.Remove(code, "2.0"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(s.DataDir("vscode"), "extensions", "php.txt")); string(b) != "intelephense" {
		t.Fatal("removing the last version lost the extensions")
	}
	place("3.0")
	if b, _ := os.ReadFile(ext("3.0")); string(b) != "intelephense" {
		t.Error("the extensions didn't come back with the next install")
	}
}

func TestJetBrainsPortable(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "tools", "phpstorm", "2026.3")
	os.MkdirAll(filepath.Join(dir, "bin"), 0o755)
	props := filepath.Join(dir, "bin", "idea.properties")
	os.WriteFile(props, []byte("# idea.config.path=${user.home}/.PhpStorm/config\r\nidea.max.intellisense.filesize=2500\r\n"), 0o644)
	for i := 0; i < 2; i++ { // twice: the lines go in once
		if err := jetbrainsPortable(props, "phpstorm"); err != nil {
			t.Fatal(err)
		}
	}
	b, _ := os.ReadFile(props)
	text := string(b)
	if strings.Count(text, "idea.config.path=${idea.home.path}/../../../data/phpstorm/config") != 1 || !strings.Contains(text, "idea.max.intellisense.filesize=2500") {
		t.Errorf("idea.properties:\n%s", text)
	}
}

func TestKitEnv(t *testing.T) {
	s, _ := OpenAt(t.TempDir(), true)
	env, _, err := s.Env(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(env, "\n")
	if !strings.Contains(joined, "GIT_CONFIG_GLOBAL="+filepath.Join(s.Root, "data", "git", "gitconfig")) || !strings.Contains(joined, "XDG_CONFIG_HOME=") {
		t.Errorf("a portable kit's terminals miss its settings:\n%s", joined)
	}
	if got := withEnv([]string{"A=1", "git_config_global=x", "B=2"}, []string{"GIT_CONFIG_GLOBAL=y"}); strings.Join(got, ",") != "A=1,B=2,GIT_CONFIG_GLOBAL=y" {
		t.Errorf("withEnv = %v", got)
	}
	inst, _ := OpenAt(t.TempDir(), false)
	if len(inst.kitEnv()) != 0 {
		t.Error("an installed copy changed Git's settings")
	}
}
