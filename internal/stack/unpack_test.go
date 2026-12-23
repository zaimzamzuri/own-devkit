package stack

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"encoding/base64"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/ulikunitz/xz"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
)

type entry struct{ name, body string } // body: "->x" links to x, "=>x" is x under another name; +x at the end of a name is a program

func writeTar(t *testing.T, format string, entries []entry) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "a."+format)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	var z io.WriteCloser = gzip.NewWriter(f)
	if format == "tar.xz" {
		if z, err = xz.NewWriter(f); err != nil {
			t.Fatal(err)
		}
	}
	tw := tar.NewWriter(z)
	for _, e := range entries {
		name, x := strings.CutSuffix(e.name, "+x")
		h := &tar.Header{Name: name, Mode: 0o644, Size: int64(len(e.body)), Typeflag: tar.TypeReg}
		switch {
		case strings.HasSuffix(name, "/"):
			h = &tar.Header{Name: name, Mode: 0o755, Typeflag: tar.TypeDir}
		case strings.HasPrefix(e.body, "->"):
			h = &tar.Header{Name: name, Linkname: e.body[2:], Typeflag: tar.TypeSymlink}
		case strings.HasPrefix(e.body, "=>"):
			h = &tar.Header{Name: name, Linkname: e.body[2:], Typeflag: tar.TypeLink}
		case x:
			h.Mode = 0o755
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if h.Typeflag == tar.TypeReg {
			tw.Write([]byte(e.body))
		}
	}
	tw.Close()
	z.Close()
	f.Close()
	return path
}

func TestUnpackTar(t *testing.T) {
	for _, format := range []string{"tar.xz", "tar.gz"} {
		dir := t.TempDir()
		a := writeTar(t, format, []entry{
			{"./kit/", ""},
			{"./kit/bin/tool+x", "program"},
			{"kit/etc/tool.conf", "[options]\n"},
			{"kit/empty/", ""},
			{"kit/lib/libz.1.dylib", "library"},
			{"kit/lib/libz.dylib", "->libz.1.dylib"},
			{"kit/bin/alias", "->../lib/libz.1.dylib"},
			{"kit/bin/same", "=>kit/bin/tool"},
			{"kit/desktop app/Contents/big", "not wanted"},
			{"kit/desktop app 2/small", "wanted"},
		})
		if err := unpackBuild(a, dir, catalog.Build{Format: format, Strip: 1, Omit: []string{"desktop app"}}); err != nil {
			t.Fatal(format, err)
		}
		for name, want := range map[string]string{"bin/tool": "program", "etc/tool.conf": "[options]\n", "lib/libz.1.dylib": "library", "bin/same": "program", "desktop app 2/small": "wanted"} {
			if b, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name))); string(b) != want {
				t.Errorf("%s: %s is %q", format, name, b)
			}
		}
		if st, err := os.Stat(filepath.Join(dir, "empty")); err != nil || !st.IsDir() {
			t.Errorf("%s: no empty folder", format)
		}
		if fileExists(filepath.Join(dir, "desktop app")) {
			t.Errorf("%s: what's left out is there", format)
		}
		if runtime.GOOS == "windows" {
			if fileExists(filepath.Join(dir, "lib", "libz.dylib")) {
				t.Errorf("%s: a link on Windows", format)
			}
			continue
		}
		for _, name := range []string{"lib/libz.dylib", "bin/alias"} {
			if b, _ := os.ReadFile(filepath.Join(dir, name)); string(b) != "library" {
				t.Errorf("%s: %s doesn't lead to the library (%q)", format, name, b)
			}
		}
		for name, x := range map[string]bool{"bin/tool": true, "etc/tool.conf": false} {
			if st, _ := os.Stat(filepath.Join(dir, name)); (st.Mode()&0o111 != 0) != x {
				t.Errorf("%s: %s has mode %v", format, name, st.Mode())
			}
		}
	}
}

func TestUnpackStaysInside(t *testing.T) {
	for _, bad := range [][]entry{
		{{"kit/../../evil", "x"}},
		{{"kit/link", "->/etc/passwd"}, {"kit/ok", "x"}},
		{{"kit/a/link", "->../../../elsewhere"}},
		{{"kit/link", "->../outside"}, {"kit/link/evil", "x"}},
		{{"kit/copy", "=>kit/../../evil"}},
	} {
		dir := t.TempDir()
		err := unpackBuild(writeTar(t, "tar.gz", bad), filepath.Join(dir, "in"), catalog.Build{Format: "tar.gz", Strip: 1})
		if runtime.GOOS == "windows" && strings.HasPrefix(bad[0].body, "->") {
			if err != nil {
				t.Errorf("%v: links are left out on Windows, not refused: %v", bad, err)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), "outside") {
			t.Errorf("%v: %v", bad, err)
		}
		if fileExists(filepath.Join(dir, "evil")) || fileExists(filepath.Join(dir, "outside")) {
			t.Errorf("%v: something landed outside", bad)
		}
	}
}

func TestUnpackBzip2AndFile(t *testing.T) {
	const script = "#!/bin/sh\necho hello\n"
	packed, _ := base64.StdEncoding.DecodeString("QlpoOTFBWSZTWUhN/UcAAAJRgAAQaACaZYgAIAAxAAAKaMnpoamFo7GCnCN35Jgfi7kinChIJCb+o4A=")
	src := t.TempDir()
	os.WriteFile(filepath.Join(src, "a.bz2"), packed, 0o644)
	os.WriteFile(filepath.Join(src, "a.phar"), []byte(script), 0o644)
	dir := t.TempDir()
	if err := unpackBuild(filepath.Join(src, "a.bz2"), dir, catalog.Build{Format: "bz2", File: "tool"}); err != nil {
		t.Fatal(err)
	}
	if err := unpackBuild(filepath.Join(src, "a.phar"), dir, catalog.Build{Format: "file", File: "tool.phar"}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"tool", "tool.phar"} {
		if b, _ := os.ReadFile(filepath.Join(dir, name)); string(b) != script {
			t.Errorf("%s: %q", name, b)
		}
	}
	if st, _ := os.Stat(filepath.Join(dir, "tool")); runtime.GOOS != "windows" && st.Mode()&0o111 == 0 {
		t.Error("the unpacked program can't be run")
	}
	if err := unpackBuild(filepath.Join(src, "a.phar"), dir, catalog.Build{Format: "msi"}); err == nil {
		t.Error("an unknown format was unpacked")
	}
}

// A zip made on a Mac or Linux says which files are programs, and has links.
func TestUnzipFromUnix(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.zip")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	for _, e := range []struct {
		name, body string
		mode       os.FileMode
	}{{"pgsql/bin/psql", "program", 0o755}, {"pgsql/share/notes.txt", "text", 0o644}, {"pgsql/lib/libpq.dylib", "libpq.5.dylib", 0o777 | os.ModeSymlink}, {"pgsql/lib/libpq.5.dylib", "library", 0o644}} {
		h := &zip.FileHeader{Name: e.name}
		h.SetMode(e.mode) // marks it as made on Unix
		w, err := z.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(e.body))
	}
	z.Close()
	f.Close()
	dir := t.TempDir()
	if err := unpackBuild(path, dir, catalog.Build{Format: "zip", Strip: 1}); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		return
	}
	if st, _ := os.Stat(filepath.Join(dir, "bin", "psql")); st == nil || st.Mode()&0o111 == 0 {
		t.Error("psql isn't a program")
	}
	if st, _ := os.Stat(filepath.Join(dir, "share", "notes.txt")); st == nil || st.Mode()&0o111 != 0 {
		t.Error("the notes became a program")
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "lib", "libpq.dylib")); string(b) != "library" {
		t.Errorf("the library's link: %q", b)
	}
}
