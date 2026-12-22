//go:build windows

package ui

import (
	"os/exec"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
	"github.com/zaimzamzuri/own-devkit/internal/stack"
)

// openPath shows a folder in Explorer, or a page in the default browser.
func openPath(target string) error {
	if strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") {
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", target).Start()
	}
	return exec.Command("explorer.exe", target).Start()
}

// startEditor opens dir in an editor, in a console of its own if it's a
// terminal editor such as Neovim.
func startEditor(s *stack.Stack, t catalog.Tool, exe, dir string, env []string) error {
	cmd := s.EditorCommand(t, exe, dir, env)
	if t.Editor.Terminal {
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_CONSOLE}
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// openTerminal opens a console in dir with env (the stack on PATH). It's
// its own window, so it doesn't share Windows Terminal's environment.
func openTerminal(_ *stack.Stack, dir string, env []string) error {
	shell, args := "cmd.exe", []string{"/k", "echo OWN DevKit: your tools are on PATH in this window (type own list to see them). && echo."}
	for _, ps := range []string{"pwsh.exe", "powershell.exe"} {
		if p, err := exec.LookPath(ps); err == nil {
			shell = p
			args = []string{"-NoLogo", "-NoExit", "-Command", "Write-Host 'OWN DevKit: your tools are on PATH in this window (own list shows them).'"}
			break
		}
	}
	cmd := exec.Command(shell, args...)
	cmd.Dir, cmd.Env = dir, env
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_CONSOLE}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
