package ui

// For the tests: OWN DevKit itself is for Windows and the Mac.

import (
	"errors"
	"os/exec"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
	"github.com/zaimzamzuri/own-devkit/internal/stack"
)

func openPath(target string) error { return exec.Command("xdg-open", target).Start() }

func openTerminal(s *stack.Stack, dir string, env []string) error {
	return errors.New("opening a terminal is only on Windows and the Mac")
}

func startEditor(s *stack.Stack, t catalog.Tool, exe, dir string, env []string) error {
	return s.EditorCommand(t, exe, dir, env).Start()
}
