package files

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMove(t *testing.T) {
	dir := t.TempDir()
	from, to := filepath.Join(dir, "a.new"), filepath.Join(dir, "a")
	os.MkdirAll(from, 0o755)
	os.WriteFile(filepath.Join(from, "x"), []byte("x"), 0o644)
	if err := Move(from, to); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(to, "x")); string(b) != "x" {
		t.Error("the folder came without its file")
	}
	if err := Move(from, to); !os.IsNotExist(err) {
		t.Errorf("moving what isn't there: %v", err)
	}
}
