package files

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// scanner opens a file as a virus scanner may: nobody else can move or
// delete it meanwhile.
func scanner(t *testing.T, file string) syscall.Handle {
	p, err := syscall.UTF16PtrFromString(file)
	if err != nil {
		t.Fatal(err)
	}
	h, err := syscall.CreateFile(p, syscall.GENERIC_READ, syscall.FILE_SHARE_READ, nil, syscall.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestMoveWhileScanned(t *testing.T) {
	dir := t.TempDir()
	from, to := filepath.Join(dir, "tool.new"), filepath.Join(dir, "tool")
	os.MkdirAll(filepath.Join(from, "bin"), 0o755)
	exe := filepath.Join(from, "bin", "tool.exe")
	os.WriteFile(exe, []byte("x"), 0o644)
	h := scanner(t, exe)
	if err := os.Rename(from, to); err == nil {
		t.Fatal("a folder with an open file in it was moved: this test tests nothing")
	}
	go func() {
		time.Sleep(700 * time.Millisecond)
		syscall.CloseHandle(h)
	}()
	start := time.Now()
	if err := Move(from, to); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took < 500*time.Millisecond || took > 5*time.Second {
		t.Errorf("moved after %s", took)
	}
	// one that never lets go is said so, in the end
	patience = 300 * time.Millisecond
	h = scanner(t, filepath.Join(to, "bin", "tool.exe"))
	defer syscall.CloseHandle(h)
	if err := Move(to, from); err == nil {
		t.Error("moved a folder that's in use")
	}
}
