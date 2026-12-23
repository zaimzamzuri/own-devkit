package stack

// The editors already on the PC, beside the kit's own: OWN DevKit opens
// projects in them with the kit's tools, and leaves the rest alone. They
// keep their own settings and extensions.

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
)

// pcEditors are the editors looked for: their program, the folder they go
// in when nobody chose another one, and, for those that take VS Code's
// extensions, their command line, from there.
var pcEditors = []struct{ name, title, exe, dir, cli string }{
	{"vscode", "VS Code", "Code.exe", `Microsoft VS Code`, `bin\code.cmd`},
	{"vscodium", "VSCodium", "VSCodium.exe", `VSCodium`, `bin\codium.cmd`},
	{"cursor", "Cursor", "Cursor.exe", `cursor`, `resources\app\bin\cursor.cmd`},
	{"windsurf", "Windsurf", "Windsurf.exe", `Windsurf`, `bin\windsurf.cmd`},
	{"antigravity-ide", "Antigravity IDE", "Antigravity IDE.exe", `Antigravity IDE`, `bin\antigravity-ide.cmd`},
	{"zed", "Zed", "Zed.exe", `Zed`, ""},
	{"sublime", "Sublime Text", "sublime_text.exe", `Sublime Text`, ""},
	{"notepadpp", "Notepad++", "notepad++.exe", `Notepad++`, ""},
	{"phpstorm", "PhpStorm", "phpstorm64.exe", `PhpStorm*\bin`, ""},
	{"webstorm", "WebStorm", "webstorm64.exe", `WebStorm*\bin`, ""},
	{"pycharm", "PyCharm", "pycharm64.exe", `PyCharm*\bin`, ""},
	{"intellij", "IntelliJ IDEA", "idea64.exe", `IntelliJ IDEA*\bin`, ""},
	{"goland", "GoLand", "goland64.exe", `GoLand*\bin`, ""},
}

// systemEditors are the editors found on the PC. Their names begin with
// "pc-": the kit may have the same one.
func systemEditors() []catalog.Tool {
	var out []catalog.Tool
	for _, e := range pcEditors {
		exe := registered(e.exe)
		if exe == "" {
			exe = inProgramFolders(filepath.Join(e.dir, e.exe))
		}
		ed := &catalog.Editor{Exe: exe}
		if exe == "" && e.cli != "" { // somewhere else, with its command line on PATH
			name := strings.TrimSuffix(filepath.Base(e.cli), ".cmd")
			if p, err := exec.LookPath(name); err == nil && filepath.IsAbs(p) {
				ed.Exe, ed.CLI = p, p
			}
		} else if cli := filepath.Join(filepath.Dir(exe), e.cli); e.cli != "" && fileExists(cli) {
			ed.CLI = cli
		}
		if ed.Exe != "" {
			out = append(out, catalog.Tool{Name: onPC + e.name, Title: e.title, Kind: "editor", Editor: ed})
		}
	}
	return out
}

// registered is a program's place as its installer told Windows, "" if it
// didn't, or if it's gone.
var registered = func(exe string) string {
	for _, root := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		k, err := registry.OpenKey(root, `Software\Classes\Applications\`+exe+`\shell\open\command`, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		line, _, _ := k.GetStringValue("")
		k.Close()
		if p := programOf(line); strings.EqualFold(filepath.Base(p), exe) && filepath.IsAbs(p) && fileExists(p) {
			return p
		}
	}
	return ""
}

// programOf is the program in a command line: "C:\a b\x.exe" "%1", or
// C:\x.exe %1.
func programOf(line string) string {
	if rest, ok := strings.CutPrefix(line, `"`); ok {
		p, _, _ := strings.Cut(rest, `"`)
		return p
	}
	if i := strings.Index(strings.ToLower(line), ".exe"); i > 0 {
		return line[:i+4]
	}
	return ""
}

// inProgramFolders finds a program where programs go, by a path with
// wildcards; of several versions, the last.
func inProgramFolders(path string) string {
	var in []string
	if d := os.Getenv("LOCALAPPDATA"); d != "" {
		in = append(in, filepath.Join(d, "Programs"))
	}
	if d := os.Getenv("ProgramFiles"); d != "" {
		in = append(in, d, filepath.Join(d, "JetBrains"))
	}
	for _, dir := range in {
		if found, _ := filepath.Glob(filepath.Join(dir, path)); len(found) > 0 {
			return found[len(found)-1]
		}
	}
	return ""
}

// EditorCommand opens a folder in an editor, the kit's or the PC's.
func (s *Stack) EditorCommand(t catalog.Tool, exe, dir string, env []string) *exec.Cmd {
	args := []string{"."}
	switch name := strings.TrimPrefix(t.Name, onPC); {
	case likeVSCode[name] != "":
		// when it's open already, the new window gets this project's
		// versions, not those of the first
		args = []string{"--preserve-env", "."}
	case name == "notepadpp":
		// the folder at the side, in a window of its own; it would open
		// every file in it
		args = []string{"-multiInst", "-nosession", "-openFoldersAsWorkspace", dir}
	}
	cmd := exec.Command(exe, args...)
	cmd.Dir, cmd.Env = dir, env
	if strings.EqualFold(filepath.Ext(exe), ".cmd") {
		hide(cmd) // no console window beside the editor's
	}
	return cmd
}
