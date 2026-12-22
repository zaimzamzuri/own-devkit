package ui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/zaimzamzuri/own-devkit/internal/stack"
)

// openPath shows a folder in the Finder (or whatever opens folders on this
// Mac), or a page in the default browser.
func openPath(target string) error { return opened(exec.Command("/usr/bin/open", target)) }

func opened(cmd *exec.Cmd) error {
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("the Mac couldn't open it: %s", strings.TrimSpace(string(out)))
	}
	return nil
}

// startEditor opens dir in an editor, one of the Mac's apps: through its
// own command line where it has one, so a new window has the kit's tools.
func startEditor(s *stack.Stack, app, cli, dir string, env []string, _ bool) error {
	if cli != "" {
		cmd := exec.Command(cli, dir)
		cmd.Dir, cmd.Env = dir, s.ShellEnv(env)
		if cmd.Start() == nil {
			go cmd.Wait()
			return nil
		}
	}
	args := []string{"-a", app}
	for _, e := range env {
		if strings.HasPrefix(e, "PATH=") {
			args = append(args, "--env", e) // (a running app keeps the one it has)
		}
	}
	return opened(exec.Command("/usr/bin/open", append(args, dir)...))
}

// openTerminal opens a terminal window in dir, with the kit's tools first
// on PATH: a small script the Mac's terminal runs, which starts `own shell`.
func openTerminal(s *stack.Stack, dir string, env []string) error {
	own := filepath.Join(s.Root, "bin", "own")
	if _, err := os.Stat(own); err != nil {
		return fmt.Errorf("OWN DevKit's command line isn't in %s", filepath.Dir(own))
	}
	run := filepath.Join(s.Root, "run")
	os.MkdirAll(run, 0o755)
	f, err := os.CreateTemp(run, "terminal-*.command")
	if err != nil {
		return err
	}
	text := "#!/bin/sh\nrm -f \"$0\"\nclear\n"
	if os.Getenv("OWN_DEVKIT_HOME") != "" { // a kit somewhere else
		text += "export OWN_DEVKIT_HOME=" + stack.ShellQuote(s.Root) + "\n"
	}
	text += "cd " + stack.ShellQuote(dir) + " && exec " + stack.ShellQuote(own) + " shell\n"
	_, err = f.WriteString(text)
	f.Close()
	if err == nil {
		err = os.Chmod(f.Name(), 0o700)
	}
	if err == nil {
		err = opened(exec.Command("/usr/bin/open", f.Name()))
	}
	if err != nil {
		os.Remove(f.Name())
	}
	return err
}
