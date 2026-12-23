package stack

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// A job that's ended takes what its program started with it (npm's Node.js,
// say), and doesn't pass for one that finished.
func TestCancel(t *testing.T) {
	file := filepath.Join(t.TempDir(), "pid")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", `sleep 300 & echo $! > "$0"; wait`, file)
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, "powershell", "-NoProfile", "-Command",
			`$p = Start-Process ping -ArgumentList '-n 300 127.0.0.1' -WindowStyle Hidden -PassThru; Set-Content '`+file+`' $p.Id; $p.WaitForExit()`)
	}
	hide(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	child := 0
	for i := 0; i < 200 && child == 0; i++ {
		time.Sleep(50 * time.Millisecond)
		b, _ := os.ReadFile(file)
		child, _ = strconv.Atoi(strings.TrimSpace(string(b)))
	}
	if child == 0 || !alive(child) {
		t.Fatal("it never started its own")
	}
	began := time.Now()
	cancel()
	if err := cmd.Wait(); err == nil {
		t.Error("ended before its time, it said it was done")
	}
	for i := 0; alive(child) && i < 60; i++ {
		time.Sleep(50 * time.Millisecond)
	}
	if alive(child) {
		t.Error("what it started still runs")
	}
	if d := time.Since(began); d > 5*time.Second {
		t.Errorf("that took %v", d)
	}
}
