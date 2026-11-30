//go:build !windows

package ui

import (
	"errors"
	"os/exec"
)

func openPath(target string) error { return exec.Command("xdg-open", target).Start() }

func openTerminal(dir string, env []string) error {
	return errors.New("opening a terminal is only on Windows")
}

func startEditor(exe, dir string, env []string, terminal bool) error {
	cmd := exec.Command(exe, ".")
	cmd.Dir, cmd.Env = dir, env
	return cmd.Start()
}
