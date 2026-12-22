package stack

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
)

func TestProgramOf(t *testing.T) {
	for line, want := range map[string]string{
		`"C:\Users\A B\Code.exe" "%1"`: `C:\Users\A B\Code.exe`,
		`C:\Windows\notepad.EXE %1`:    `C:\Windows\notepad.EXE`,
		`D:\My Apps\x.exe "%1"`:        `D:\My Apps\x.exe`,
		"":                             "",
		"rundll32 foo.dll":             "",
	} {
		if got := programOf(line); got != want {
			t.Errorf("%s: %q", line, got)
		}
	}
}

// The editors a PC has are found where Windows says, in the usual folders
// or by their command line on PATH, and the kit's own come first.
func TestSystemEditors(t *testing.T) {
	home, files, path := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("LOCALAPPDATA", home)
	t.Setenv("ProgramFiles", files)
	t.Setenv("PATH", path)
	put := func(p string) string {
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte("x"), 0o755); err != nil {
			t.Fatal(err)
		}
		return p
	}
	told := map[string]string{}
	was := registered
	registered = func(exe string) string { return told[exe] }
	defer func() { registered = was }()

	s, _ := OpenAt(t.TempDir(), true)
	if l := s.Editors(); len(l) != 0 {
		t.Fatalf("found in empty folders: %v", l)
	}
	told["Code.exe"] = put(filepath.Join(home, "elsewhere", "Code.exe"))
	put(filepath.Join(home, "elsewhere", "bin", "code.cmd"))
	told["Zed.exe"] = put(filepath.Join(s.Root, "tools", "zed", "Zed.exe")) // the kit's own: not one more
	npp := put(filepath.Join(files, "Notepad++", "notepad++.exe"))
	put(filepath.Join(files, "JetBrains", "PhpStorm 2026.2.1", "bin", "phpstorm64.exe"))
	storm := put(filepath.Join(files, "JetBrains", "PhpStorm 2026.3", "bin", "phpstorm64.exe"))
	codium := put(filepath.Join(path, "codium.cmd"))
	got := map[string]*catalog.Editor{}
	var names []string
	for _, e := range s.Editors() {
		got[e.Name], names = e.Editor, append(names, e.Name)
	}
	if !slices.Equal(names, []string{"pc-vscode", "pc-vscodium", "pc-notepadpp", "pc-phpstorm"}) {
		t.Fatalf("found %v", names)
	}
	if e := got["pc-vscode"]; e.Exe != told["Code.exe"] || !strings.HasSuffix(e.CLI, `elsewhere\bin\code.cmd`) {
		t.Errorf("VS Code: %+v", e)
	}
	if e := got["pc-vscodium"]; !strings.EqualFold(e.Exe, codium) || e.CLI != e.Exe {
		t.Errorf("VSCodium, by PATH: %+v", e)
	}
	if got["pc-notepadpp"].Exe != npp || got["pc-phpstorm"].Exe != storm {
		t.Errorf("Notepad++ %s, PhpStorm %s", got["pc-notepadpp"].Exe, got["pc-phpstorm"].Exe)
	}
	if e, ok := s.Editor(); !ok || e.Name != "pc-vscode" {
		t.Errorf("projects open in %s", e.Name)
	}
	if exe, err := s.EditorExe(catalog.Tool{Name: "pc-notepadpp", Editor: got["pc-notepadpp"]}); err != nil || exe != npp {
		t.Errorf("Notepad++'s program: %s, %v", exe, err)
	}
}

func TestEditorCommand(t *testing.T) {
	s, _ := OpenAt(t.TempDir(), true)
	for name, want := range map[string]string{
		"vscode": "--preserve-env .", "pc-vscode": "--preserve-env .", "pc-antigravity-ide": "--preserve-env .", "sublime": ".", "pc-phpstorm": ".",
		"notepadpp": `-multiInst -nosession -openFoldersAsWorkspace D:\Sites\shop`,
	} {
		c := s.EditorCommand(catalog.Tool{Name: name, Editor: &catalog.Editor{}}, `C:\x\x.exe`, `D:\Sites\shop`, []string{"A=1"})
		if got := strings.Join(c.Args[1:], " "); got != want || c.Dir != `D:\Sites\shop` || !slices.Equal(c.Env, []string{"A=1"}) {
			t.Errorf("%s: %s in %s", name, got, c.Dir)
		}
	}
}
