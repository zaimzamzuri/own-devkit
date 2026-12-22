//go:build !darwin

package stack

import (
	"os/exec"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
)

// EditorCommand opens a folder in an editor of the kit.
func (s *Stack) EditorCommand(t catalog.Tool, exe, dir string, env []string) *exec.Cmd {
	cmd := exec.Command(exe, ".")
	cmd.Dir, cmd.Env = dir, env
	return cmd
}
