package stack

// The Mac's own shells, started as OWN DevKit's terminals start them.

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// kitWithNode is a kit with one tool in it.
func kitWithNode(t *testing.T) (*Stack, string) {
	t.Helper()
	s, err := OpenAt(filepath.Join(t.TempDir(), "my kit"), false)
	if err != nil {
		t.Fatal(err)
	}
	dir := s.ToolDir("node", "24.0.0")
	os.MkdirAll(filepath.Join(dir, "bin"), 0o755)
	os.WriteFile(filepath.Join(dir, ".own-build"), nil, 0o644)
	os.WriteFile(filepath.Join(dir, "bin", "node"), []byte("#!/bin/sh\necho the kit\\'s node\n"), 0o755)
	s.Update(func(st *Settings) { st.Active["node"] = "24.0.0" })
	return s, filepath.Join(dir, "bin")
}

// inShell runs lines in a shell that thinks it's a terminal's.
func inShell(t *testing.T, s *Stack, home, shell, lines string) string {
	t.Helper()
	t.Setenv("HOME", home)
	t.Setenv("SHELL", shell)
	t.Setenv("PATH", "/usr/bin:/bin:/usr/sbin:/sbin")
	env, _, err := s.Env(home)
	if err != nil {
		t.Fatal(err)
	}
	cmd := s.Shell(home, env)
	cmd.Args = append(cmd.Args, "-i")
	cmd.Stdin = strings.NewReader(lines)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%s: %v\n%s", shell, err, out)
	}
	return string(out)
}

func TestShells(t *testing.T) {
	s, bin := kitWithNode(t)
	home := t.TempDir()
	os.MkdirAll(filepath.Join(home, "mine"), 0o755)
	os.WriteFile(filepath.Join(home, "mine", "node"), []byte("#!/bin/sh\necho an older one\n"), 0o755)
	// a person's own files, which put their folders first and set things up
	for f, text := range map[string]string{
		".zshenv": "export FROM_ENV=1\n", ".zprofile": "export PATH=\"$HOME/mine:$PATH\"\n", ".zshrc": "export FROM_RC=$FROM_ENV$ZDOTDIR; alias hi='echo hello'; PATH=\"$HOME/mine:$PATH\"\n",
		".bash_profile": "export FROM_RC=1; alias hi='echo hello'; PATH=\"$HOME/mine:$PATH\"\n",
	} {
		os.WriteFile(filepath.Join(home, f), []byte(text), 0o644)
	}
	lines := "node\necho \"rc=$FROM_RC\"\nhi\necho \"path=$PATH\"\necho \"left=$OWN_DEVKIT_FRONT$OWN_DEVKIT_NOGIT$OWN_DEVKIT_ZDOTDIR zdot=${ZDOTDIR-none}\"\necho \"history=$HISTFILE\"\ngit --version 2>&1\necho done\n"
	for _, sh := range []string{"/bin/zsh", "/bin/bash"} {
		out := inShell(t, s, home, sh, lines)
		for _, want := range []string{"the kit's node\n", "rc=1", "hello\n", "path=", bin + ":", "left= ", "done\n"} {
			if !strings.Contains(out, want) {
				t.Errorf("%s lacks %q:\n%s", sh, want, out)
			}
		}
		if strings.Index(out, bin) > strings.Index(out, filepath.Join(home, "mine")) {
			t.Errorf("%s: the kit isn't first on PATH:\n%s", sh, out)
		}
		if sh == "/bin/zsh" && (!strings.Contains(out, "zdot="+home) && !strings.Contains(out, "zdot=none") || !strings.Contains(out, "history="+filepath.Join(home, ".zsh_history"))) {
			t.Errorf("zsh isn't the person's own again:\n%s", out)
		}
		// no Git: said by our stand-in, not by Apple's window
		if s.noGit() != "" && !strings.Contains(out, "own add git") {
			t.Errorf("%s: Git's stand-in didn't answer:\n%s", sh, out)
		}
	}
}

// A Git the person has, only in their own shell's PATH, is the one used.
func TestShellOwnGit(t *testing.T) {
	s, _ := kitWithNode(t)
	home := t.TempDir()
	os.MkdirAll(filepath.Join(home, "mine"), 0o755)
	os.WriteFile(filepath.Join(home, "mine", "git"), []byte("#!/bin/sh\necho my own git\n"), 0o755)
	os.WriteFile(filepath.Join(home, ".zshrc"), []byte("PATH=\"$HOME/mine:$PATH\"\n"), 0o644)
	os.WriteFile(filepath.Join(home, ".bashrc"), []byte("PATH=\"$HOME/mine:$PATH\"\n"), 0o644)
	for _, sh := range []string{"/bin/zsh", "/bin/bash"} {
		if out := inShell(t, s, home, sh, "git\n"); !strings.Contains(out, "my own git") {
			t.Errorf("%s: %s", sh, out)
		}
	}
}

func TestSetUserPath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	root := filepath.Join(home, "it's a kit")
	os.MkdirAll(filepath.Join(root, "a"), 0o755)
	mine := "# mine\nexport X=1" // no line end
	os.WriteFile(filepath.Join(home, ".zprofile"), []byte(mine), 0o644)
	a, b := filepath.Join(root, "a"), filepath.Join(root, "b c")
	path := func() string {
		out, err := exec.Command("/bin/zsh", "-l", "-c", `print -r -- "$PATH"`).Output()
		if err != nil {
			t.Fatal(err)
		}
		return string(out)
	}
	for _, d := range []string{a, b, a} {
		if err := setUserPath(root, []string{d}, true); err != nil {
			t.Fatal(err)
		}
	}
	if p := path(); strings.Count(p, a) != 1 || strings.Count(p, b) != 1 || !strings.HasPrefix(p, a+":"+b+":") {
		t.Errorf("PATH in a new terminal: %s", p)
	}
	if got := readFile(filepath.Join(home, ".zprofile")); strings.Count(got, pathMark) != 1 || !strings.HasPrefix(got, mine+"\n") {
		t.Errorf(".zprofile:\n%s", got)
	}
	setUserPath(root, []string{a}, false)
	if p := path(); strings.Contains(p, a) || !strings.Contains(p, b) {
		t.Errorf("PATH without a: %s", p)
	}
	setUserPath(root, []string{b}, false)
	if got := readFile(filepath.Join(home, ".zprofile")); got != mine+"\n" {
		t.Errorf(".zprofile after all: %q", got)
	}
	if fileExists(filepath.Join(root, "env")) {
		t.Error("the PATH file is still there")
	}
}

// Apple's stand-ins for developer tools are never run.
func TestUsable(t *testing.T) {
	if usable("/usr/bin/ruby") {
		t.Error("the Mac's old Ruby would be used")
	}
	for _, p := range []string{"/usr/bin/ssh", "/usr/bin/curl", "/bin/zsh"} {
		if !usable(p) {
			t.Errorf("%s isn't used", p)
		}
	}
	if exec.Command("/usr/bin/xcode-select", "-p").Run() != nil { // no developer tools here
		for _, p := range []string{"/usr/bin/git", "/usr/bin/python3", "/usr/bin/make"} {
			if usable(p) {
				t.Errorf("%s would be run", p)
			}
		}
	}
	if p, err := lookPath("/bin/sh"); err != nil || p != "/bin/sh" {
		t.Errorf("by its own path: %q, %v", p, err)
	}
}
