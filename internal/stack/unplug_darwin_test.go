package stack

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A drive that's gone: what ran from it is ended, and nothing else is, also
// not a program that has the number of one that ended long ago.
func TestDriveWatch(t *testing.T) {
	kit := filepath.Join(t.TempDir(), "Tom's (2) & co")
	os.MkdirAll(filepath.Join(kit, "run"), 0o755)
	mark := filepath.Join(kit, "portable.txt")
	os.WriteFile(mark, nil, 0o644)
	start := func(name string, args ...string) *exec.Cmd {
		cmd := exec.Command(name, args...)
		cmd.Env = append(os.Environ(), "OWN_TEST_WAIT=1")
		hide(cmd)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { cmd.Process.Kill() })
		return cmd
	}
	copied := filepath.Join(kit, "own") // a program of the kit's own that has no PID file: this one
	if err := copyFile(os.Args[0], copied); err != nil {
		t.Fatal(err)
	}
	os.Chmod(copied, 0o755)
	ours, stranger, own, me := start("/bin/sleep", "300"), start("/bin/sleep", "300"), start(copied, "-test.run=^TestWait$"), start("/bin/sleep", "300")
	// one that ended, with a program it started still there
	worker := filepath.Join(kit, "worker")
	master := exec.Command("/bin/sh", "-c", `sleep 300 & echo $! > "$0"; wait`, worker)
	hide(master)
	if err := master.Start(); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(kit, "run", "php.pid"), []byte(pidText(master.Process.Pid)), 0o644)
	os.WriteFile(filepath.Join(kit, "run", "node.pid"), []byte(pidText(ours.Process.Pid)), 0o644)
	os.WriteFile(filepath.Join(kit, "run", "old.pid"), []byte(strconv.Itoa(stranger.Process.Pid)+"\n1700000000000"), 0o644)
	os.WriteFile(filepath.Join(kit, "run", "older.pid"), []byte("1"), 0o644) // v0.21.1's had no time in them

	watch := watcher(kit, filepath.Dir(kit), "no such number", strings.Replace(pidText(me.Process.Pid), "\n", ":", 1))
	if err := watch.Start(); err != nil {
		t.Fatal(err)
	}
	ended := func(cmd *exec.Cmd, within time.Duration) bool {
		done := make(chan struct{})
		go func() { cmd.Wait(); close(done) }()
		select {
		case <-done:
			return true
		case <-time.After(within):
			return false
		}
	}
	time.Sleep(time.Second)
	master.Process.Kill()
	master.Wait()
	b, _ := os.ReadFile(worker)
	left, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	if left == 0 || !alive(left) {
		t.Fatal("the worker should outlive its master")
	}
	time.Sleep(3 * time.Second) // it looks again, and still counts it
	for name, cmd := range map[string]*exec.Cmd{"one with a PID file": ours, "a stranger": stranger, "the kit's own": own, "the program itself": me} {
		if out, _ := exec.Command("/bin/ps", "-o", "stat=", "-p", strconv.Itoa(cmd.Process.Pid)).Output(); len(out) == 0 || out[0] == 'Z' {
			t.Errorf("the drive is there, but %s has ended", name)
		}
	}
	os.Remove(mark)
	for name, cmd := range map[string]*exec.Cmd{"one with a PID file": ours, "the kit's own": own, "the program itself": me} {
		if !ended(cmd, 10*time.Second) {
			t.Errorf("the drive is gone, and %s still runs", name)
		}
	}
	for i := 0; alive(left); i++ {
		if i == 50 {
			syscall.Kill(left, syscall.SIGKILL)
			t.Fatal("the drive is gone, and a worker of the kit's still runs")
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !ended(watch, 5*time.Second) {
		t.Error("the watch still runs")
	}
	if !alive(stranger.Process.Pid) {
		t.Error("another program was ended: only its number was in a PID file")
	}
}

// TestWait is that program of the kit's own.
func TestWait(t *testing.T) {
	if os.Getenv("OWN_TEST_WAIT") == "" {
		t.Skip("only for TestDriveWatch")
	}
	time.Sleep(5 * time.Minute)
}

// With nothing of the kit running, there's nothing to watch.
func TestDriveWatchEnds(t *testing.T) {
	kit := t.TempDir()
	os.WriteFile(filepath.Join(kit, "portable.txt"), nil, 0o644)
	watch := watcher(kit, kit, "1", "")
	began := time.Now()
	if err := watch.Run(); err != nil || time.Since(began) > 2*time.Second {
		t.Errorf("it took %v: %v", time.Since(began), err)
	}
}

func TestOwnDrive(t *testing.T) {
	home, _ := os.UserHomeDir()
	if ownDrive(home) || ownDrive("/Applications") {
		t.Error("the Mac's own disk isn't one to eject")
	}
}
