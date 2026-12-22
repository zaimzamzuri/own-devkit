package stack

import (
	"os"
	"os/exec"
)

// Shell is a shell in dir, with the kit first on PATH: PowerShell 7 where
// there is one, else the Command Prompt.
func (s *Stack) Shell(dir string, env []string) *exec.Cmd {
	sh := os.Getenv("COMSPEC")
	if p, err := exec.LookPath("pwsh"); err == nil {
		sh = p
	}
	cmd := exec.Command(sh)
	cmd.Dir, cmd.Env = dir, env
	return cmd
}
