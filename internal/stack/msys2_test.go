package stack

import (
	"archive/tar"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ulikunitz/xz"
)

func writeTarXZ(t *testing.T, entries map[string]string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "a.tar.xz")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	x, err := xz.NewWriter(f)
	if err != nil {
		t.Fatal(err)
	}
	tw := tar.NewWriter(x)
	for name, body := range entries {
		h := &tar.Header{Name: name, Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg}
		if strings.HasSuffix(name, "/") {
			h = &tar.Header{Name: name, Mode: 0o755, Typeflag: tar.TypeDir}
		} else if strings.HasPrefix(body, "->") {
			h = &tar.Header{Name: name, Linkname: body[2:], Typeflag: tar.TypeSymlink}
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if h.Typeflag == tar.TypeReg {
			tw.Write([]byte(body))
		}
	}
	tw.Close()
	x.Close()
	f.Close()
	return path
}

func TestUntarXZ(t *testing.T) {
	dir := t.TempDir()
	a := writeTarXZ(t, map[string]string{
		"msys64/":                       "",
		"msys64/usr/bin/msys-2.0.dll":   "dll",
		"msys64/etc/pacman.conf":        "[options]\n",
		"msys64/ucrt64/":                "",
		"msys64/usr/bin/link-elsewhere": "->/etc/passwd",
	})
	if err := untarXZ(a, dir, 1); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "usr", "bin", "msys-2.0.dll")); string(b) != "dll" {
		t.Errorf("file: %q", b)
	}
	if st, err := os.Stat(filepath.Join(dir, "ucrt64")); err != nil || !st.IsDir() || !fileExists(filepath.Join(dir, "etc", "pacman.conf")) {
		t.Error("folders and files missing")
	}
	if _, err := os.Lstat(filepath.Join(dir, "usr", "bin", "link-elsewhere")); err == nil {
		t.Error("a symbolic link was made")
	}
	bad := writeTarXZ(t, map[string]string{"msys64/../../outside.txt": "x"})
	if err := untarXZ(bad, t.TempDir(), 1); err == nil || !strings.Contains(err.Error(), "outside") {
		t.Errorf("a name outside the folder: %v", err)
	}
}
