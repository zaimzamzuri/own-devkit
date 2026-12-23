package stack

// Unpacking what tools come as: zip, tar.xz and tar.gz, and a single file
// packed with bzip2. Leading folders are dropped, only what's wanted is
// kept, and nothing lands outside the folder it's unpacked to. On the Mac,
// programs keep their x bit, and links are made (a Mac's builds use them
// for library versions, and for npm); Windows' builds have neither.

import (
	"archive/tar"
	"archive/zip"
	"compress/bzip2"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/ulikunitz/xz"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
)

// unpacked is where a build's files go, and the links to make at the end.
type unpacked struct {
	dir    string
	strip  int
	prefix string
	omit   []string
	links  []link
}

type link struct {
	at, to string
	hard   bool
}

func into(dir string, b catalog.Build) *unpacked {
	return &unpacked{dir: filepath.Clean(dir), strip: b.Strip, prefix: b.Prefix, omit: b.Omit}
}

// place is where an entry goes, or "" when it's left out.
func (u *unpacked) place(name string) (string, error) {
	name = strings.ReplaceAll(name, "\\", "/")
	if u.prefix != "" {
		if !strings.HasPrefix(strings.TrimPrefix(name, "./"), u.prefix) {
			return "", nil
		}
		name = strings.TrimPrefix(strings.TrimPrefix(name, "./"), u.prefix)
	}
	parts := strings.Split(strings.Trim(name, "/"), "/")
	for len(parts) > 0 && parts[0] == "." { // ./bin/node, as some tar files have it
		parts = parts[1:]
	}
	if name == "" || len(parts) <= u.strip {
		return "", nil
	}
	rel := strings.Join(parts[u.strip:], "/")
	for _, o := range u.omit {
		if rel == o || strings.HasPrefix(rel, o+"/") {
			return "", nil
		}
	}
	dest := filepath.Join(u.dir, filepath.FromSlash(rel))
	if !strings.HasPrefix(dest, u.dir+string(os.PathSeparator)) {
		return "", errors.New("a file in it would land outside its folder")
	}
	return dest, nil
}

// file writes one file; x says it's a program.
func (u *unpacked) file(dest string, x bool, r io.Reader) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	mode := os.FileMode(0o644)
	if x {
		mode = 0o755
	}
	out, err := os.OpenFile(dest, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, r)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return err
}

// symlink keeps a link for the end: made once every file is there, so
// nothing is ever written through one. It has to stay inside the folder.
func (u *unpacked) symlink(at, to string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	target := filepath.Join(filepath.Dir(at), filepath.FromSlash(to))
	if filepath.IsAbs(to) || !strings.HasPrefix(target, u.dir+string(os.PathSeparator)) {
		return fmt.Errorf("a link in it points outside its folder (%s)", to)
	}
	u.links = append(u.links, link{at: at, to: to})
	return nil
}

func (u *unpacked) finish() error {
	for _, l := range u.links {
		if err := os.MkdirAll(filepath.Dir(l.at), 0o755); err != nil {
			return err
		}
		os.Remove(l.at)
		make := os.Symlink
		if l.hard {
			make = os.Link
		}
		if err := make(l.to, l.at); err != nil {
			return err
		}
	}
	return nil
}

// unpackBuild unpacks a download into dir (7z aside, which needs 7-Zip's
// own extractor: see un7z).
func unpackBuild(archive, dir string, b catalog.Build) error {
	if b.Format == "zip" {
		return unzipBuild(archive, into(dir, b))
	}
	f, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer f.Close()
	switch b.Format {
	case "tar.xz":
		x, err := xz.NewReader(f)
		if err != nil {
			return err
		}
		return untar(x, into(dir, b))
	case "tar.gz":
		x, err := gzip.NewReader(f)
		if err != nil {
			return err
		}
		return untar(x, into(dir, b))
	case "bz2":
		return into(dir, b).file(filepath.Join(dir, b.File), true, bzip2.NewReader(f))
	case "file":
		return into(dir, b).file(filepath.Join(dir, b.File), false, f)
	}
	return fmt.Errorf("unknown format %q", b.Format)
}

// unzip unpacks a zip, dropping strip leading folders and keeping only
// names under prefix (if set).
func unzip(archive, dir string, strip int, prefix string) error {
	return unzipBuild(archive, into(dir, catalog.Build{Strip: strip, Prefix: prefix}))
}

func unzipBuild(archive string, u *unpacked) error {
	z, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer z.Close()
	for _, f := range z.File {
		dest, err := u.place(f.Name)
		if err != nil {
			return err
		}
		if dest == "" {
			continue
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(dest, 0o755); err != nil {
				return err
			}
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		if f.Mode()&os.ModeSymlink != 0 {
			to, _ := io.ReadAll(io.LimitReader(rc, 4096))
			err = u.symlink(dest, string(to))
		} else {
			// a zip made on Windows doesn't say which files are programs
			unix := f.CreatorVersion>>8 == 3 || f.CreatorVersion>>8 == 19
			err = u.file(dest, !unix || f.Mode().Perm()&0o111 != 0, rc)
		}
		rc.Close()
		if err != nil {
			return err
		}
	}
	return u.finish()
}

// untar unpacks a tar stream: folders, plain files and links.
func untar(r io.Reader, u *unpacked) error {
	tr := tar.NewReader(r)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return u.finish()
		}
		if err != nil {
			return err
		}
		dest, err := u.place(h.Name)
		if err != nil {
			return err
		}
		if dest == "" {
			continue
		}
		switch h.Typeflag {
		case tar.TypeDir:
			err = os.MkdirAll(dest, 0o755)
		case tar.TypeReg:
			err = u.file(dest, h.Mode&0o111 != 0, tr)
		case tar.TypeSymlink:
			err = u.symlink(dest, h.Linkname)
		case tar.TypeLink: // the same file under another name
			var from string
			if from, err = u.place(h.Linkname); err == nil && from != "" {
				u.links = append(u.links, link{at: dest, to: from, hard: true})
			}
		}
		if err != nil {
			return err
		}
	}
}
