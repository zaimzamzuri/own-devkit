//go:build !windows

package stack

// Programs and links on the Mac (and on Linux, where the tests run too).

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
	"time"
)

func relink(link, target string) error {
	unlink(link)
	return os.Symlink(target, link)
}

// unlink removes a link (not what it points at).
func unlink(link string) { os.Remove(link) }

// lockFile takes a file's lock, unless someone else has it: then it's taken.
// (A drive that has no locks takes nothing.)
func lockFile(f *os.File) (taken bool) {
	return errors.Is(syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB), syscall.EWOULDBLOCK)
}

func unlockFile(f *os.File) { syscall.Flock(int(f.Fd()), syscall.LOCK_UN) }

// dropLock gives a lock back, with its file.
func dropLock(f *os.File, path string) {
	os.Remove(path) // while it's still ours: after that, it may be the next one's
	unlockFile(f)
	f.Close()
}

// hide runs a program in a session of its own: no terminal, so it carries
// on when the app or the terminal it was started from closes, and a group
// of its own, so what it starts ends with it.
func hide(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if cmd.Cancel != nil { // asked first, so restic takes its lock off the backups
		cmd.Cancel = func() error {
			all := -cmd.Process.Pid
			time.AfterFunc(3*time.Second, func() { syscall.Kill(all, syscall.SIGKILL) })
			syscall.Kill(all, syscall.SIGTERM)
			return nil
		}
	}
}

func listening(port int) bool { return connects(port) }

// keptBack is about Windows' reserved ports.
func keptBack(port int) bool { return false }

// Batch is for Windows' .cmd and .bat files.
func Batch(cmd *exec.Cmd) {}

// detach lets a started program run by itself. Its end has to be heard, or
// it would stay in the process list, looking alive.
func detach(cmd *exec.Cmd) { go cmd.Wait() }

// Become has this program go on as another one, in the same terminal.
func Become(cmd *exec.Cmd) error {
	if cmd.Err != nil {
		return cmd.Err
	}
	env := cmd.Environ()
	if cmd.Dir != "" {
		if err := os.Chdir(cmd.Dir); err != nil {
			return err
		}
	}
	return &os.PathError{Op: "exec", Path: cmd.Path, Err: syscall.Exec(cmd.Path, cmd.Args, env)}
}

// alive says whether a process is still running.
func alive(pid int) bool { return syscall.Kill(pid, 0) == nil }

// killWait is how long a program asked to end may take before it's made to.
var killWait = 10 * time.Second

// kill ends a process and the processes it started: they're asked to
// first, so a database finishes writing.
func kill(pid int) error {
	who := -pid
	if syscall.Kill(who, 0) != nil {
		who = pid // it has no group of its own
	}
	err := syscall.Kill(who, syscall.SIGTERM)
	for end := time.Now().Add(killWait); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if syscall.Kill(who, 0) != nil {
			return err
		}
	}
	err = syscall.Kill(who, syscall.SIGKILL)
	for i := 0; i < 100 && syscall.Kill(who, 0) == nil; i++ {
		time.Sleep(20 * time.Millisecond)
	}
	return err
}

// stopProcessesIn only matters on Windows (MSYS2).
func stopProcessesIn(dir string) {}

const exeSuffix = ""
