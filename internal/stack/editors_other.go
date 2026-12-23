//go:build !darwin && !windows

package stack

import (
	"os/exec"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
)

// EditorCommand opens a folder in an editor (for the tests on Linux).
func (s *Stack) EditorCommand(t catalog.Tool, exe, dir string, env []string) *exec.Cmd {
	cmd := exec.Command(exe, ".")
	cmd.Dir, cmd.Env = dir, env
	return cmd
}
