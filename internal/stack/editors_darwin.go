package stack

// On the Mac, editors aren't put in the kit: they're the apps people have,
// with settings of their own. OWN DevKit finds the ones it knows and opens
// projects in the one that's chosen.

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
)

// macApps are the editors looked for. cli is the command line inside the
// app, for those that have one: a window opened through it gets the kit's
// tools.
var macApps = []struct{ name, title, app, cli string }{
	{"vscode", "VS Code", "Visual Studio Code.app", "Contents/Resources/app/bin/code"},
	{"vscodium", "VSCodium", "VSCodium.app", "Contents/Resources/app/bin/codium"},
	{"cursor", "Cursor", "Cursor.app", "Contents/Resources/app/bin/cursor"},
	{"windsurf", "Windsurf", "Windsurf.app", "Contents/Resources/app/bin/windsurf"},
	{"antigravity-ide", "Antigravity IDE", "Antigravity IDE.app", "Contents/Resources/app/bin/antigravity-ide"},
	{"antigravity", "Antigravity", "Antigravity.app", "Contents/Resources/app/bin/antigravity"},
	{"zed", "Zed", "Zed.app", "Contents/MacOS/cli"},
	{"sublime", "Sublime Text", "Sublime Text.app", "Contents/SharedSupport/bin/subl"},
	{"nova", "Nova", "Nova.app", ""},
	{"phpstorm", "PhpStorm", "PhpStorm.app", ""},
	{"webstorm", "WebStorm", "WebStorm.app", ""},
	{"pycharm", "PyCharm", "PyCharm.app", ""},
	{"intellij", "IntelliJ IDEA", "IntelliJ IDEA.app", ""},
	{"goland", "GoLand", "GoLand.app", ""},
	{"bbedit", "BBEdit", "BBEdit.app", ""},
	{"textmate", "TextMate", "TextMate.app", "Contents/MacOS/mate"},
	{"xcode", "Xcode", "Xcode.app", ""},
}

// EditorCommand opens a folder in an editor, one of the Mac's apps:
// through the app's own command line where it has one, so a new window has
// the kit's tools; else as the Finder would.
func (s *Stack) EditorCommand(t catalog.Tool, app, dir string, env []string) *exec.Cmd {
	if t.Editor.CLI != "" {
		cmd := exec.Command(t.Editor.CLI, dir)
		cmd.Dir, cmd.Env = dir, s.ShellEnv(env)
		return cmd
	}
	args := []string{"-a", app}
	for _, e := range env {
		if strings.HasPrefix(e, "PATH=") {
			args = append(args, "--env", e) // (an app that's open keeps the one it has)
		}
	}
	return exec.Command("/usr/bin/open", append(args, dir)...)
}

// appFolders are where apps are.
var appFolders = func() []string {
	home, _ := os.UserHomeDir()
	return []string{"/Applications", filepath.Join(home, "Applications")}
}

// systemEditors are the editors found on the Mac.
func systemEditors() []catalog.Tool {
	var out []catalog.Tool
	for _, a := range macApps {
		for _, dir := range appFolders() {
			if app := filepath.Join(dir, a.app); fileExists(filepath.Join(app, "Contents", "Info.plist")) {
				e := &catalog.Editor{Exe: app}
				if a.cli != "" && fileExists(filepath.Join(app, filepath.FromSlash(a.cli))) {
					e.CLI = filepath.Join(app, filepath.FromSlash(a.cli))
				}
				if a.name == "antigravity" && e.CLI == "" {
					break // since its version 2, the editor is an app of its own, the IDE
				}
				out = append(out, catalog.Tool{Name: a.name, Title: a.title, Kind: "editor", Editor: e})
				break
			}
		}
	}
	return out
}
