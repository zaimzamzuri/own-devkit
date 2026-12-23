package stack

// Stack files (the versions a team uses, to set up the same elsewhere),
// your own builds, and PHP's extensions.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strings"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
	"github.com/zaimzamzuri/own-devkit/internal/files"
)

// ---- stack files

// StackFile is a stack to share: which version of each tool, and which
// services run. Teammates load it to get the same.
type StackFile struct {
	Kind     string            `json:"kind"` // own-devkit-stack
	Version  int               `json:"version"`
	Tools    map[string]string `json:"tools"`
	Services []string          `json:"services,omitempty"`
}

const stackKind = "own-devkit-stack"

// Export is this PC's stack: the version in use of every installed tool,
// and the services that start with OWN DevKit.
func (s *Stack) Export() StackFile {
	f := StackFile{Kind: stackKind, Version: 1, Tools: map[string]string{}}
	set := s.Settings()
	for _, t := range catalog.All().Tools {
		if v := s.Active(t.Name); v != "" {
			f.Tools[t.Name] = v
			if t.Service != nil && set.Autostart[t.Name] {
				f.Services = append(f.Services, t.Name)
			}
		}
	}
	sort.Strings(f.Services)
	return f
}

var versionText = regexp.MustCompile(`^[0-9][0-9A-Za-z.+_-]{0,40}$`)

// ParseStackFile reads and checks a stack file.
func ParseStackFile(b []byte) (StackFile, error) {
	var f StackFile
	if err := json.Unmarshal(b, &f); err != nil || f.Kind != stackKind {
		return f, errors.New("that isn't an OWN DevKit stack file")
	}
	for name, v := range f.Tools {
		if _, err := catalog.Get(name); err != nil {
			return f, err
		}
		if !versionText.MatchString(v) {
			return f, fmt.Errorf("%s: %q isn't a version", name, v)
		}
	}
	for _, name := range f.Services {
		t, err := catalog.Get(name)
		if err != nil || t.Service == nil {
			return f, fmt.Errorf("%s isn't a service", name)
		}
	}
	return f, nil
}

// ---- your own builds

// TakesOwn says whether a tool can be your own build: whether OWN DevKit
// knows by which file to tell that it's really that tool.
func TakesOwn(tool string) bool { return len(exeOf[tool]) > 0 }

// AddLocal adds your own build of a tool, from a folder or a zip, as a
// version of its own: a PHP with extra extensions, a nightly Node.js.
func (s *Stack) AddLocal(t catalog.Tool, version, src string) error {
	if !TakesOwn(t.Name) {
		var takes []string
		for _, o := range catalog.All().Tools {
			if TakesOwn(o.Name) {
				takes = append(takes, o.Title)
			}
		}
		return fmt.Errorf("%s can't be a build of your own: %s can", t.Title, strings.Join(takes, ", "))
	}
	if !versionText.MatchString(version) {
		return errors.New("give it a version such as 8.4.14-custom")
	}
	done, err := s.alone(context.Background(), "install-"+t.Name+"-"+version, nil)
	if err != nil {
		return err
	}
	defer done()
	dest := s.ToolDir(t.Name, version)
	if fileExists(dest) {
		return fmt.Errorf("%s %s is already installed", t.Title, version)
	}
	st, err := os.Stat(src)
	if err != nil {
		return fmt.Errorf("can't read %s", src)
	}
	tmp := dest + ".new"
	os.RemoveAll(tmp)
	defer os.RemoveAll(tmp)
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return err
	}
	switch {
	case st.IsDir():
		err = copyTree(src, tmp)
	case strings.EqualFold(filepath.Ext(src), ".zip"):
		err = unzip(src, tmp, 0, "")
		if err == nil {
			err = liftSingleFolder(tmp)
		}
	case strings.HasSuffix(strings.ToLower(src), ".tar.gz"), strings.EqualFold(filepath.Ext(src), ".tgz"):
		err = unpackBuild(src, tmp, catalog.Build{Format: "tar.gz"})
		if err == nil {
			err = liftSingleFolder(tmp)
		}
	case t.Name == "composer" && strings.EqualFold(filepath.Ext(src), ".phar"):
		err = copyFile(src, filepath.Join(tmp, "composer.phar"))
	default:
		err = errors.New("give a folder, a .zip or a .tar.gz")
	}
	if err != nil {
		return err
	}
	found := false
	for _, e := range exeOf[t.Name] {
		if fileExists(filepath.Join(tmp, filepath.FromSlash(e))) {
			found = true
		}
	}
	if !found {
		return fmt.Errorf("that doesn't look like %s: there's no %s at its top", t.Title, strings.Join(exeOf[t.Name], " or "))
	}
	if err := afterInstall(nil, t, tmp); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(tmp, ".own-build"), []byte(version+" your own build\n"), 0o644); err != nil {
		return err
	}
	if err := files.Move(tmp, dest); err != nil {
		return err
	}
	if t.Name == "php" {
		s.PHPIni(dest)
	}
	return s.useIfNone(t, version)
}

// Own says whether a version is your own build.
func (s *Stack) Own(name, version string) bool {
	b, _ := os.ReadFile(filepath.Join(s.ToolDir(name, version), ".own-build"))
	return strings.Contains(string(b), "your own build")
}

// liftSingleFolder moves a zip's only top folder's contents up a level.
func liftSingleFolder(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || !entries[0].IsDir() {
		return err
	}
	inner := filepath.Join(dir, entries[0].Name())
	kids, err := os.ReadDir(inner)
	if err != nil {
		return err
	}
	for _, k := range kids {
		if err := files.Move(filepath.Join(inner, k.Name()), filepath.Join(dir, k.Name())); err != nil {
			return err
		}
	}
	return os.Remove(inner)
}

// copyTree copies a folder. Programs stay programs, and on the Mac links
// stay links; on Windows links are left out.
func copyTree(src, dst string) error {
	return filepath.Walk(src, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		to := filepath.Join(dst, rel)
		if info.Mode()&os.ModeSymlink != 0 {
			if runtime.GOOS == "windows" {
				return nil
			}
			target, err := os.Readlink(p)
			if err != nil {
				return err
			}
			return os.Symlink(target, to)
		}
		if info.IsDir() {
			return os.MkdirAll(to, 0o755)
		}
		in, err := os.Open(p)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(to, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0o644|info.Mode().Perm()&0o111)
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, in); err != nil {
			out.Close()
			return err
		}
		return out.Close()
	})
}

// ---- PHP's extensions

// Extension is one of a PHP's extensions, and whether php.ini loads it.
type Extension struct {
	Name string `json:"name"`
	On   bool   `json:"on"`
	// BuiltIn: it's part of this PHP, always on.
	BuiltIn bool `json:"builtIn,omitempty"`
}

func extKey(name string) string {
	if name == "opcache" || name == "xdebug" {
		return "zend_extension"
	}
	return "extension"
}

// iniExt is how php.ini may name an extension: curl, php_curl.dll, curl.so.
func iniExt(name string) string { return `"?(php_)?` + regexp.QuoteMeta(name) + `(\.dll|\.so)?"?` }

// Extensions lists the extensions a PHP version has: the files in its ext
// folder, and the ones inside it.
func (s *Stack) Extensions(version string) ([]Extension, error) {
	dir := s.ToolDir("php", version)
	ini, err := os.ReadFile(filepath.Join(dir, "php.ini"))
	if err != nil {
		return nil, errors.New("that PHP has no php.ini")
	}
	before, after, _ := strings.Cut(extFile("*"), "*")
	var out []Extension
	for _, f := range files.In(filepath.Join(dir, "ext"), extFile("*")) {
		name := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(f), before), after)
		on := regexp.MustCompile(`(?m)^\s*` + extKey(name) + `\s*=\s*` + iniExt(name) + `\s*(;.*)?$`).Match(ini)
		out = append(out, Extension{Name: name, On: on})
	}
	for _, name := range builtInExtensions(dir) {
		if !slices.ContainsFunc(out, func(e Extension) bool { return e.Name == name }) {
			out = append(out, Extension{Name: name, On: true, BuiltIn: true})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// SetExtension turns an extension on or off in a PHP version's php.ini.
func (s *Stack) SetExtension(version, name string, on bool) error {
	dir := s.ToolDir("php", version)
	if !regexp.MustCompile(`^[a-z0-9_]{1,40}$`).MatchString(name) {
		return errors.New("that's not an extension's name")
	}
	if !fileExists(filepath.Join(dir, "ext", extFile(name))) {
		if slices.Contains(builtInExtensions(dir), name) {
			if on {
				return nil
			}
			return fmt.Errorf("%s is part of this PHP: it's always on", name)
		}
		return fmt.Errorf("this PHP has no %s extension", name)
	}
	path := filepath.Join(dir, "php.ini")
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	text := string(b)
	key := extKey(name)
	line := regexp.MustCompile(`(?m)^[ \t]*;?[ \t]*` + key + `\s*=\s*` + iniExt(name) + `(\s|$)`)
	if loc := line.FindStringSubmatchIndex(text); loc != nil {
		repl := key + "=" + name
		if !on {
			repl = ";" + repl
		}
		text = text[:loc[0]] + repl + text[loc[len(loc)-2]:] // (what ends the name stays)
	} else if on {
		text = strings.TrimRight(text, "\r\n") + eol + key + "=" + name + eol
	}
	return os.WriteFile(path, []byte(text), 0o644)
}
