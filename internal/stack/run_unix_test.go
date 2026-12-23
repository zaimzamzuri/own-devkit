//go:build !windows

package stack

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A database's socket is in the kit, unless its path is too long there; and
// each program of the kit (the window, own) has the same.
func TestSocketFile(t *testing.T) {
	short, err := os.MkdirTemp("", "k")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(short)
	deep := filepath.Join(short, strings.Repeat("a long name ", 8), "kit")
	for root, inKit := range map[string]bool{short: true, deep: false} {
		a, err := OpenAt(root, true)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := OpenAt(root, true)
		f := a.socketFile("mariadb")
		if f != b.socketFile("mariadb") || f == a.socketFile("mysql") || inKit != strings.HasPrefix(f, root) {
			t.Error(root, "has", f, "and", b.socketFile("mariadb"))
		}
		l, err := net.Listen("unix", f)
		if err != nil {
			t.Error(err)
			continue
		}
		l.Close()
	}
	if left, _ := filepath.Glob(filepath.Join(short, "run", ".sock-*")); left != nil {
		t.Error("left behind:", left)
	}
}
