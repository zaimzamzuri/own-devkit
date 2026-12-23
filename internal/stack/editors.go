package stack

// Editors and IDEs, kept portable: whatever they save (extensions,
// settings, keyboard shortcuts, plugins) stays in OWN DevKit's folder, so
// a kit on a USB stick is the same on every PC.
//
//   - VS Code, VSCodium and Sublime Text keep it in a folder inside the
//     version ("data", "Data"), which moves to the new version when you
//     switch, and to data\NAME when the last version is removed (it comes
//     back with the next install).
//   - JetBrains IDEs are told, in bin\idea.properties, to keep it in
//     data\NAME, by a path from their own folder, so a changed drive
//     letter doesn't matter.
//   - Neovim and Git read it from where OWN DevKit's terminals point them
//     (see kitEnv).

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
	"github.com/zaimzamzuri/own-devkit/internal/files"
)

// editorPlaced readies a freshly unpacked version of an editor.
func (s *Stack) editorPlaced(t catalog.Tool, dir string) error {
	e := t.Editor
	if e.Data != "" {
		data := filepath.Join(dir, e.Data)
		// settings kept when the last version was removed come back
		if saved := s.DataDir(t.Name); fileExists(saved) && s.Active(t.Name) == "" {
			os.RemoveAll(data)
			if err := files.Move(saved, data); err != nil {
				return fmt.Errorf("couldn't bring back your %s settings: %w", t.Title, err)
			}
		}
		// VS Code and VSCodium run portable when this folder exists
		return os.MkdirAll(data, 0o755)
	}
	if props := filepath.Join(dir, "bin", "idea.properties"); fileExists(props) {
		return jetbrainsPortable(props, t.Name)
	}
	return nil
}

// moveEditorData takes an editor's settings from the version in use to
// the one being switched to.
func (s *Stack) moveEditorData(t catalog.Tool, from, to string) error {
	if t.Editor == nil || t.Editor.Data == "" || from == "" || from == to {
		return nil
	}
	src := filepath.Join(s.ToolDir(t.Name, from), t.Editor.Data)
	dst := filepath.Join(s.ToolDir(t.Name, to), t.Editor.Data)
	if !fileExists(src) {
		return nil
	}
	// the new version's own, untouched folder makes way
	stock := dst + ".stock"
	os.RemoveAll(stock)
	if fileExists(dst) {
		if err := files.Move(dst, stock); err != nil {
			return fmt.Errorf("close %s first: %w", t.Title, err)
		}
	}
	if err := files.Move(src, dst); err != nil {
		files.Move(stock, dst)
		return fmt.Errorf("close %s first, so its settings can move to %s: %w", t.Title, to, err)
	}
	os.RemoveAll(stock)
	return nil
}

// keepEditorData saves an editor's settings when its last version goes.
func (s *Stack) keepEditorData(t catalog.Tool, version string) error {
	if t.Editor == nil || t.Editor.Data == "" {
		return nil
	}
	src := filepath.Join(s.ToolDir(t.Name, version), t.Editor.Data)
	if !fileExists(src) {
		return nil
	}
	dst := s.DataDir(t.Name)
	os.RemoveAll(dst)
	os.MkdirAll(filepath.Dir(dst), 0o755)
	if err := files.Move(src, dst); err != nil {
		return fmt.Errorf("close %s first, so its settings can be kept: %w", t.Title, err)
	}
	return nil
}

const ideaMark = "# OWN DevKit:"

// jetbrainsPortable points a JetBrains IDE's settings, plugins, caches and
// logs at data\NAME. The IDE is at tools\NAME\VERSION, so that's three
// folders up from its own.
func jetbrainsPortable(props, name string) error {
	b, err := os.ReadFile(props)
	if err != nil {
		return err
	}
	text := string(b)
	if strings.Contains(text, ideaMark) {
		return nil
	}
	base := "${idea.home.path}/../../../data/" + name
	add := "\n" + ideaMark + " settings, plugins, caches and logs stay in the kit (a path from\n" +
		"# this IDE's own folder, so a USB stick's drive letter can change).\n" +
		"idea.config.path=" + base + "/config\n" +
		"idea.system.path=" + base + "/system\n" +
		"idea.plugins.path=" + base + "/plugins\n" +
		"idea.log.path=" + base + "/log\n"
	return os.WriteFile(props, []byte(strings.TrimRight(text, "\r\n")+"\n"+add), 0o644)
}

// onPC begins the names of the editors found on a Windows PC, outside the
// kit.
const onPC = "pc-"

// Editors are the editors to open projects in: the ones in the kit, in the
// catalog's order (on Windows), and those found on the PC or the Mac.
func (s *Stack) Editors() []catalog.Tool {
	var out []catalog.Tool
	for _, t := range catalog.All().Tools {
		if t.Editor != nil && s.Active(t.Name) != "" {
			out = append(out, t)
		}
	}
	for _, t := range systemEditors() {
		// (Windows may know the kit's own, and that's above)
		if r, err := filepath.Rel(s.Root, t.Editor.Exe); err != nil || strings.HasPrefix(r, "..") {
			out = append(out, t)
		}
	}
	return out
}

// Editor is the editor projects open in: the one chosen, or the first
// installed.
func (s *Stack) Editor() (catalog.Tool, bool) {
	eds := s.Editors()
	want := s.Settings().Editor
	for _, t := range eds {
		if t.Name == want {
			return t, true
		}
	}
	if len(eds) > 0 {
		return eds[0], true
	}
	return catalog.Tool{}, false
}

// EditorExe is the program that opens a folder in an editor.
func (s *Stack) EditorExe(t catalog.Tool) (string, error) {
	if t.Editor != nil && filepath.IsAbs(t.Editor.Exe) {
		return t.Editor.Exe, nil // the PC's own, or an app on the Mac
	}
	v := s.Active(t.Name)
	if t.Editor == nil || v == "" {
		return "", errors.New(t.Title + " isn't installed")
	}
	return filepath.Join(s.ToolDir(t.Name, v), filepath.FromSlash(t.Editor.Exe)), nil
}

// withEnv sets each KEY=value of set in env, in place of what env had.
func withEnv(env, set []string) []string {
	for _, kv := range set {
		k, _, _ := strings.Cut(kv, "=")
		out := env[:0:0]
		for _, e := range env {
			if ek, _, _ := strings.Cut(e, "="); !strings.EqualFold(ek, k) {
				out = append(out, e)
			}
		}
		env = append(out, kv)
	}
	return env
}

// without is env less the variables called names.
func without(env []string, names ...string) []string {
	return slices.DeleteFunc(slices.Clone(env), func(kv string) bool {
		k, _, _ := strings.Cut(kv, "=")
		return slices.ContainsFunc(names, func(n string) bool { return strings.EqualFold(k, n) })
	})
}

// npmCache is where npm keeps what it downloads for a portable kit: with the
// rest, unless the kit's drive keeps a file's time to two seconds only, as
// FAT32 does. There npx, and npm create with it, take their own lock for
// someone else's and stop, so the computer's temporary folder has it.
func (s *Stack) npmCache(inKit string) string {
	s.npmOnce.Do(func() {
		s.npmDir = inKit
		// (never /tmp, which other users can write to)
		if t := os.TempDir(); t != "/tmp" && evenSeconds(s.Root) {
			s.npmDir = filepath.Join(t, "own-devkit-npm")
		}
	})
	return s.npmDir
}

func evenSeconds(dir string) bool {
	f, err := os.CreateTemp(dir, ".own-time-*")
	if err != nil {
		return false
	}
	f.Close()
	defer os.Remove(f.Name())
	odd := time.Unix(1700000001, 0)
	if os.Chtimes(f.Name(), odd, odd) != nil {
		return false
	}
	fi, err := os.Stat(f.Name())
	return err == nil && fi.ModTime().Unix() != odd.Unix()
}

// kitEnv is what a portable kit's terminals and editors are told, for a
// folder, so the rest of your setup travels too, and nothing stays on the
// computer: Git's settings (your name and email), Neovim's (and other XDG
// programs') settings and plugins, and what the package managers download
// and remember.
func (s *Stack) kitEnv(dir string) []string {
	var env []string
	// with HTTPS on, Node.js trusts the web server's authority too, so a
	// project can call https://NAME.localhost (Node doesn't read Windows'
	// certificates)
	if s.Settings().HTTPS && fileExists(s.localCAFile()) {
		env = append(env, "NODE_EXTRA_CA_CERTS="+s.localCAFile())
	}
	// Ruby compiles gems with the kit's MSYS2
	env = append(env, s.msys2Env()...)
	if !s.Portable {
		return env
	}
	home := filepath.Join(s.Root, "data", "home")
	git := filepath.Join(s.Root, "data", "git")
	os.MkdirAll(git, 0o755)
	at := func(name ...string) string { return filepath.Join(append([]string{home}, name...)...) }
	env = append(env,
		"GIT_CONFIG_GLOBAL="+filepath.Join(git, "gitconfig"),
		"XDG_CONFIG_HOME="+at("config"),
		"XDG_DATA_HOME="+at("share"),
		"XDG_STATE_HOME="+at("state"),
		"XDG_CACHE_HOME="+at("cache"),
		"npm_config_cache="+s.npmCache(at("cache", "npm")),
		"COREPACK_HOME="+at("cache", "corepack"),
		"YARN_GLOBAL_FOLDER="+at("cache", "yarn"),
		"BUN_INSTALL="+at("bun"),
		"DENO_DIR="+at("cache", "deno"),
		"COMPOSER_HOME="+at("composer"),
		"WP_CLI_CACHE_DIR="+at("cache", "wp-cli"),
		"WP_CLI_PACKAGES_DIR="+at("wp-cli", "packages"),
		"PIP_CACHE_DIR="+at("cache", "pip"),
		"GOPATH="+at("go"),
		"GOCACHE="+at("cache", "go-build"),
		"BUNDLE_USER_HOME="+at("bundle"),
		"GRADLE_USER_HOME="+at("gradle"),
		"MAVEN_USER_HOME="+at("maven"),
	)
	if repo := at("maven", "repository"); !strings.ContainsAny(repo, " \t") {
		env = append(env, "MAVEN_ARGS=-Dmaven.repo.local="+repo) // (it can't take a space)
	}
	// Yarn 1 has only this; a newer Yarn would take it over a project's own
	// setting, and look for the packages kept in the project elsewhere
	if strings.Contains(readFile(filepath.Join(dir, "yarn.lock")), "# yarn lockfile v1") {
		env = append(env, "YARN_CACHE_FOLDER="+at("cache", "yarn1"))
	}
	return env
}
