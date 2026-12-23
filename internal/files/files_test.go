package files

import (
	"os"
	"path/filepath"
	"testing"
)

// A folder's own name isn't a pattern, whatever is in it.
func TestIn(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Kits [old]")
	os.MkdirAll(filepath.Join(dir, "removed-php"), 0o755)
	for _, f := range []string{"b.pid", "a.pid", "a.lock"} {
		os.WriteFile(filepath.Join(dir, f), nil, 0o644)
	}
	names := func(l []string) (s string) {
		for _, f := range l {
			if filepath.Dir(f) != dir {
				t.Errorf("%s isn't in %s", f, dir)
			}
			s += filepath.Base(f) + " "
		}
		return s
	}
	if got := names(In(dir, "*.pid")); got != "a.pid b.pid " {
		t.Errorf("PID files: %s", got)
	}
	if got := names(In(dir, "removed-*")); got != "removed-php " {
		t.Errorf("folders: %s", got)
	}
	if got := In(filepath.Join(dir, "none"), "*"); got != nil {
		t.Errorf("in no folder: %v", got)
	}
}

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
