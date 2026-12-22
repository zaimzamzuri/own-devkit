//go:build !windows

package stack

// A shell with the kit first on its PATH. Setting PATH isn't enough on a
// Mac: its login shells put the system's folders first again, and people's
// own files add theirs. So the shell reads the person's files as always,
// and OWN DevKit's folders go in front once it's done.

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// The files zsh reads (from ZDOTDIR, which points at them), in its order.
// Each reads the person's own, from their folder, then goes on as itself.
var zshFiles = map[string]string{
	".zshenv": `# Written by OWN DevKit, for terminals opened from it: your own files are
# read as always, and then your kit goes first on PATH.
own_devkit_mine=$ZDOTDIR
ZDOTDIR=${OWN_DEVKIT_ZDOTDIR:-$HOME}
[[ -f $ZDOTDIR/.zshenv ]] && source $ZDOTDIR/.zshenv
own_devkit_yours=${ZDOTDIR:-$HOME}
ZDOTDIR=$own_devkit_mine
own_devkit_ready() {
	path=(${(s.:.)OWN_DEVKIT_FRONT} $path)
	[[ -n $OWN_DEVKIT_NOGIT && $(whence -p git) == /usr/bin/git ]] && path=($OWN_DEVKIT_NOGIT $path)
	path=(${(u)path})
	export PATH
	if [[ -n $OWN_DEVKIT_ZDOTDIR || $own_devkit_yours != $HOME ]]; then export ZDOTDIR=$own_devkit_yours; else unset ZDOTDIR; fi
	unset own_devkit_mine own_devkit_yours OWN_DEVKIT_FRONT OWN_DEVKIT_NOGIT OWN_DEVKIT_ZDOTDIR
	unfunction own_devkit_ready
}
[[ -o interactive || -o login ]] || own_devkit_ready
`,
	".zprofile": `ZDOTDIR=$own_devkit_yours
[[ -f $ZDOTDIR/.zprofile ]] && source $ZDOTDIR/.zprofile
own_devkit_yours=${ZDOTDIR:-$HOME}
ZDOTDIR=$own_devkit_mine
[[ -o interactive ]] || own_devkit_ready
`,
	".zshrc": `[[ $HISTFILE == $own_devkit_mine/* ]] && HISTFILE=$own_devkit_yours/.zsh_history
ZDOTDIR=$own_devkit_yours
[[ -f $ZDOTDIR/.zshrc ]] && source $ZDOTDIR/.zshrc
own_devkit_yours=${ZDOTDIR:-$HOME}
ZDOTDIR=$own_devkit_mine
[[ -o login ]] || own_devkit_ready
`,
	".zlogin": `ZDOTDIR=$own_devkit_yours
[[ -f $ZDOTDIR/.zlogin ]] && source $ZDOTDIR/.zlogin
own_devkit_yours=${ZDOTDIR:-$HOME}
(( $+functions[own_devkit_ready] )) && own_devkit_ready
`,
}

const bashFile = `# Written by OWN DevKit, for terminals opened from it: your own files are
# read as always, and then your kit goes first on PATH.
for f in ~/.bash_profile ~/.bash_login ~/.profile; do [ -f "$f" ] && { . "$f"; break; }; done
[ -f ~/.bashrc ] && . ~/.bashrc
PATH="$OWN_DEVKIT_FRONT:$PATH"
[ -n "$OWN_DEVKIT_NOGIT" ] && [ "$(type -P git)" = /usr/bin/git ] && PATH="$OWN_DEVKIT_NOGIT:$PATH"
export PATH; unset OWN_DEVKIT_FRONT OWN_DEVKIT_NOGIT
`

// ShellEnv adds to env (one from Env) what a shell needs to keep the kit
// first on PATH.
func (s *Stack) ShellEnv(env []string) []string {
	var front []string
	yours, noGit := "", s.noGit()
	for _, e := range env {
		k, v, _ := strings.Cut(e, "=")
		switch k {
		case "PATH":
			for _, d := range filepath.SplitList(v) {
				if strings.HasPrefix(d, s.Root+string(os.PathSeparator)) && d != noGit {
					front = append(front, d)
				}
			}
		case "ZDOTDIR":
			yours = v
		}
	}
	dir := filepath.Join(s.Root, "data", "shell")
	os.MkdirAll(dir, 0o755)
	for name, text := range zshFiles {
		writeIfNew(filepath.Join(dir, name), text)
	}
	writeIfNew(filepath.Join(dir, "bashrc"), bashFile)
	if yours == dir { // a shell from a shell of ours
		yours = ""
	}
	return withEnv(env, []string{"OWN_DEVKIT_FRONT=" + strings.Join(front, ":"), "OWN_DEVKIT_NOGIT=" + noGit, "OWN_DEVKIT_ZDOTDIR=" + yours, "ZDOTDIR=" + dir,
		// the history goes on in the person's own file, not in one per window
		"SHELL_SESSIONS_DISABLE=1", "BASH_SILENCE_DEPRECATION_WARNING=1"})
}

// Shell is the person's own shell, in dir, with the kit first on PATH.
func (s *Stack) Shell(dir string, env []string) *exec.Cmd {
	env = s.ShellEnv(env)
	sh := os.Getenv("SHELL")
	if !fileExists(sh) {
		sh = "/bin/sh"
	}
	var args []string
	switch filepath.Base(sh) {
	case "zsh":
		args = []string{"-l"}
	case "bash":
		args = []string{"--rcfile", filepath.Join(s.Root, "data", "shell", "bashrc"), "-i"}
	case "fish":
		args = []string{"-l", "-C", `set -gx PATH (string split : -- $OWN_DEVKIT_FRONT) $PATH; ` +
			`if test -n "$OWN_DEVKIT_NOGIT"; and test (command -s git) = /usr/bin/git; set -gx PATH $OWN_DEVKIT_NOGIT $PATH; end; set -e OWN_DEVKIT_FRONT; set -e OWN_DEVKIT_NOGIT`}
	default:
		for _, e := range env {
			if v, ok := strings.CutPrefix(e, "OWN_DEVKIT_FRONT="); ok && v != "" {
				env = withEnv(env, []string{"PATH=" + v + ":" + os.Getenv("PATH")})
			}
		}
	}
	cmd := exec.Command(sh, args...)
	cmd.Dir, cmd.Env = dir, env
	return cmd
}

func writeIfNew(path, text string) {
	if readFile(path) != text {
		os.WriteFile(path, []byte(text), 0o644)
	}
}
