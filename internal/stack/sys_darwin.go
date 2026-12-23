package stack

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// kitFolder is where the kit lives: next to the app when a file called
// portable.txt is there, else ~/.own-devkit. Not in Library's "Application
// Support": the space in that name breaks scripts that pip, npm and other
// tools write. OWN_DEVKIT_HOME is for another one (tests). The window
// (mac/DevKit.swift) finds it the same way.
func kitFolder() (root string, portable bool, err error) {
	if d := os.Getenv("OWN_DEVKIT_HOME"); filepath.IsAbs(d) {
		return filepath.Clean(d), false, nil
	}
	if exe, err := os.Executable(); err == nil {
		if dir := portableKit(exe); dir != "" {
			return dir, true, nil
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", false, err
	}
	return filepath.Join(home, ".own-devkit"), false, nil
}

// projectsFolder is where projects are unless the owner chose a folder:
// ~/Sites, the Mac's own name for it.
func (s *Stack) projectsFolder() string {
	if home, err := os.UserHomeDir(); err == nil && s.Root == filepath.Join(home, ".own-devkit") {
		return filepath.Join(home, "Sites")
	}
	return filepath.Join(s.Root, "www")
}

// startedAt is when a process started.
func startedAt(pid int) time.Time {
	k, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		return time.Time{}
	}
	sec, nsec := k.Proc.P_starttime.Unix()
	return time.Unix(sec, nsec)
}

// running says a program (or for -N, one of the group N) hasn't ended. On a
// Mac, kill can't be asked: it no longer sees a program that has begun to
// end, and whose ports and files are still open.
func running(who int) bool {
	const zombie = 5 // it has ended, but whoever started it doesn't know yet
	what := "kern.proc.pid"
	if who < 0 {
		what = "kern.proc.pgrp"
	}
	list, err := unix.SysctlKinfoProcSlice(what, max(who, -who))
	if err != nil {
		return unix.Kill(who, 0) == nil
	}
	return slices.ContainsFunc(list, func(p unix.KinfoProc) bool { return p.Proc.P_stat != zombie })
}

// NetworkHint adds what an error doesn't say. macOS keeps an app, and what
// runs in it, from the devices on its owner's network until they allow it;
// all a program hears then is that there's no route to them.
func NetworkHint(said string) string {
	if !strings.Contains(strings.ToLower(said), "no route to host") {
		return ""
	}
	return ". If that's a device on your own network, macOS may be keeping OWN DevKit from it: allow it in System Settings, Privacy & Security, Local Network"
}

// skipsUnseen says a folder is on a drive that leaves out letters nobody
// sees when it compares names: ".env" with a zero-width joiner in it is
// the same file there. That's HFS+, as on older Macs and many external
// drives.
func skipsUnseen(dir string) bool {
	var st unix.Statfs_t
	return unix.Statfs(dir, &st) == nil && unix.ByteSliceToString(st.Fstypename[:]) == "hfs"
}

// ---- programs outside the kit

// usable says a program does something. A Mac without Apple's developer
// tools has stand-ins for git, python3, make and more in /usr/bin, which
// only open Apple's "install the tools" window.
func usable(program string) bool {
	if filepath.Dir(program) != "/usr/bin" {
		return true
	}
	switch filepath.Base(program) {
	case "ruby", "gem", "bundle", "bundler", "rake", "irb":
		return false // the Mac's own Ruby is 2.6, too old for today's apps
	}
	b, err := os.ReadFile(program)
	if err != nil || len(b) > 1<<20 || !bytes.Contains(b, []byte("/usr/lib/libxcselect.dylib")) {
		return true // a program of the Mac's own
	}
	return exec.Command("/usr/bin/xcode-select", "-p").Run() == nil
}

// lookPath finds a program of the Mac's or the person's own.
func lookPath(name string) (string, error) {
	if strings.Contains(name, "/") { // a program by its own path
		return exec.LookPath(name)
	}
	for _, dir := range filepath.SplitList(basePath(os.Getenv("PATH"))) {
		p := filepath.Join(dir, name)
		if st, err := os.Stat(p); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 && usable(p) {
			return p, nil
		}
	}
	return "", exec.ErrNotFound
}

// noGit is a folder with a "git" that only says there's none, for a Mac
// without one ("" when there is one). Composer, create-next-app and others
// look for Git as they go; the Mac's stand-in would answer each of them
// with Apple's "install the developer tools" window.
func (s *Stack) noGit() string {
	if _, err := s.git(); err == nil {
		return ""
	}
	dir := filepath.Join(s.Root, "data", "nogit")
	file := filepath.Join(dir, "git")
	os.MkdirAll(dir, 0o755)
	writeIfNew(file, "#!/bin/sh\necho \"There's no Git on this Mac yet. Add it to your kit: own add git\" >&2\nexit 127\n")
	os.Chmod(file, 0o755)
	return dir
}

// LookPath finds a program on PATH that does something.
func LookPath(name string) (string, error) { return lookPath(name) }

// basePath is the PATH a program started from the Mac's desktop gets, with
// the folders people's own command line tools are in, which it lacks.
func basePath(path string) string {
	list := filepath.SplitList(path)
	for _, dir := range []string{"/opt/homebrew/bin", "/usr/local/bin"} {
		if !slices.Contains(list, dir) && fileExists(dir) {
			list = append([]string{dir}, list...)
		}
	}
	return strings.Join(list, ":")
}

// ---- PATH
//
// A Mac has no PATH setting to change: each terminal's shell reads files.
// OWN DevKit keeps its part in one of its own (ROOT/env), and the shell's
// file gets one line that reads it: ~/.zprofile for zsh, the Mac's shell,
// and ~/.bash_profile (or what bash reads instead) where there's one. When
// nothing is on PATH any more, both go.

const pathMark = "# OWN DevKit"

// pathFirst puts a folder first on PATH, also when it's on it already: a
// shell started in another one (an editor's terminal, tmux) has it from
// there, but behind the Mac's own folders, which macOS puts first again.
const pathFirst = `own_devkit_add() {
  own_devkit_path=":$PATH:"
  case "$own_devkit_path" in *":$1:"*) own_devkit_path="${own_devkit_path%%":$1:"*}:${own_devkit_path#*":$1:"}" ;; esac
  own_devkit_path="${own_devkit_path#:}"
  own_devkit_path="${own_devkit_path%:}"
  PATH="$1${own_devkit_path:+:$own_devkit_path}"
}
`

var pathLine = regexp.MustCompile(`(?m)^own_devkit_add '((?:[^']|'\\'')*)'$`)

// setUserPath puts folders on this user's PATH, first, so they win over
// older copies, or takes them off. New terminals see the change.
func setUserPath(root string, dirs []string, on bool) error {
	file := filepath.Join(root, "env")
	now, _ := os.ReadFile(file)
	var list []string // the last one added is found first
	for _, m := range pathLine.FindAllStringSubmatch(string(now), -1) {
		if d := strings.ReplaceAll(m[1], `'\''`, `'`); !slices.Contains(dirs, d) {
			list = append(list, d)
		}
	}
	if on {
		for i := len(dirs) - 1; i >= 0; i-- {
			list = append(list, dirs[i])
		}
	}
	if len(list) == 0 {
		os.Remove(file)
		return shellReads(file, false)
	}
	var b strings.Builder
	b.WriteString("# Written by OWN DevKit: what you put on PATH there, for new terminals.\n" + pathFirst)
	for _, d := range list {
		b.WriteString("own_devkit_add " + ShellQuote(d) + "\n")
	}
	b.WriteString("export PATH\nunset -f own_devkit_add\nunset own_devkit_path\n")
	if err := os.WriteFile(file, []byte(b.String()), 0o644); err != nil {
		return err
	}
	return shellReads(file, true)
}

// shellReads adds the line that reads file to the shells' own files, or
// takes it out.
func shellReads(file string, on bool) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	zsh := filepath.Join(zshFolder(home), ".zprofile")
	files := []string{zsh}
	for _, n := range []string{".bash_profile", ".bash_login", ".profile"} { // bash reads the first there is
		if f := filepath.Join(home, n); fileExists(f) {
			files = append(files, f)
			break
		}
	}
	q := ShellQuote(file)
	line := "[ -f " + q + " ] && . " + q + " " + pathMark
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil && (!on || !os.IsNotExist(err)) {
			if os.IsNotExist(err) {
				continue
			}
			return err
		}
		text := string(b)
		has := strings.Contains("\n"+text, "\n"+line+"\n")
		switch {
		case on && !has:
			if text != "" && !strings.HasSuffix(text, "\n") {
				text += "\n"
			}
			text += line + "\n"
		case !on && has:
			text = strings.TrimPrefix(strings.Replace("\n"+text, "\n"+line+"\n", "\n", 1), "\n")
		default:
			continue
		}
		if text == "" { // it only had our line
			err = os.Remove(f)
		} else {
			err = os.WriteFile(f, []byte(text), 0o644) // (a file that's there keeps its mode, and a link its target)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// zshFolder is where zsh reads its files: the home folder, or the one a
// ~/.zshenv names in ZDOTDIR.
func zshFolder(home string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/bin/zsh", "-c", `print -rn -- "${ZDOTDIR:-$HOME}"`).Output()
	if d := string(out); err == nil && filepath.IsAbs(d) && !strings.Contains(d, "\n") && fileExists(d) {
		return d
	}
	return home
}
