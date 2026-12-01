//go:build !windows

package stack

// Stand-ins so the stack's logic can be built and tested off Windows.

import (
	"os"
	"os/exec"
	"syscall"
)

func relink(link, target string) error {
	unlink(link)
	return os.Symlink(target, link)
}

func unlink(link string) { os.Remove(link) }

// setUserPath only means something on Windows.
func setUserPath(dirs []string, on bool) error { return nil }

func hide(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }

func alive(pid int) bool { return syscall.Kill(pid, 0) == nil }

func kill(pid int) error { return syscall.Kill(-pid, syscall.SIGTERM) }

// stopProcessesIn only matters on Windows (MSYS2).
func stopProcessesIn(dir string) {}

const exeSuffix = ""
