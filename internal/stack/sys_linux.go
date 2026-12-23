package stack

// Enough of a system for the tests to run on Linux; OWN DevKit itself is
// for Windows and the Mac.

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
)

func kitFolder() (string, bool, error) {
	home, err := os.UserHomeDir()
	return filepath.Join(home, ".own-devkit"), false, err
}

func (s *Stack) projectsFolder() string { return filepath.Join(s.Root, "www") }

func startedAt(pid int) time.Time { return time.Time{} }

func running(who int) bool { return syscall.Kill(who, 0) == nil }

func systemEditors() []catalog.Tool { return nil }

func lookPath(name string) (string, error) { return exec.LookPath(name) }

func LookPath(name string) (string, error) { return exec.LookPath(name) }

func usable(program string) bool { return true }

func (s *Stack) noGit() string { return "" }

func basePath(path string) string { return path }

// NetworkHint is for the Mac.
func NetworkHint(said string) string { return "" }

func skipsUnseen(dir string) bool { return false }

func ownDrive(dir string) bool { return false }

func (s *Stack) watchDrive(bool) {}

func listener(port int) (name, more string) { return "", "" }

func setUserPath(root string, dirs []string, on bool) error { return nil }
