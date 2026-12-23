//go:build !darwin

package update

// On Windows, OWN DevKit is a few files in a folder. Windows won't replace
// a program that's running, but it will rename it, so each old file is
// renamed first (NAME-….old) and removed at the next start.

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/zaimzamzuri/own-devkit/internal/files"
)

const (
	platform = "windows-x64"
	system   = "Windows"
)

// unpack takes the files at the top of the zip (the release has no
// folders) and refuses anything else.
func unpack(archive, dir string) error {
	if err := unzip(archive, dir); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(dir, "OWN DevKit.exe")); err != nil {
		return errors.New("the release's zip has no OWN DevKit.exe")
	}
	return nil
}

func unzip(archive, dir string) error {
	r, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer r.Close()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, f := range r.File {
		name := strings.ReplaceAll(f.Name, `\`, "/")
		if strings.HasSuffix(name, "/") {
			continue
		}
		if strings.Contains(name, "/") || name == ".." || name == "." || strings.ContainsAny(name, `:*?"<>|`) {
			return fmt.Errorf("unexpected file %q in the release", f.Name)
		}
		in, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			in.Close()
			return err
		}
		_, err = io.Copy(out, io.LimitReader(in, 200<<20))
		in.Close()
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// Home is what an update replaces: the folder this program is in.
func Home(exe string) (string, error) { return filepath.Dir(exe), nil }

// Swap puts each file from the unpacked release into the program's folder.
// The old one is renamed first, NAME-….old (Windows allows that while it
// runs); if anything fails, the old files come back as they were.
func Swap(from, to string) error {
	entries, err := os.ReadDir(from)
	if err != nil {
		return err
	}
	type moved struct{ dst, old string }
	var done []moved
	undo := func() {
		for i := len(done) - 1; i >= 0; i-- {
			os.Remove(done[i].dst)
			if done[i].old != "" {
				files.Move(done[i].old, done[i].dst)
			}
		}
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		dst := filepath.Join(to, e.Name())
		m := moved{dst: dst}
		if _, err := os.Stat(dst); err == nil {
			// (a name of its own: the last update's may still run, own in a terminal)
			m.old = fmt.Sprintf("%s-%d.old", dst, time.Now().UnixNano())
			if err := files.Move(dst, m.old); err != nil {
				undo()
				return fmt.Errorf("couldn't move the old %s aside (is the folder read-only?): %w", e.Name(), err)
			}
		}
		done = append(done, m)
		if err := copyFile(filepath.Join(from, e.Name()), dst); err != nil {
			undo()
			return fmt.Errorf("couldn't put the new %s in place: %w", e.Name(), err)
		}
	}
	return nil
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(to)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// Clean removes what the last update left in the program's folder: the old
// program files, which can go once the old program has quit.
func Clean(dir string) {
	old := files.In(dir, "*.old")
	for i := 0; i < 20 && len(old) > 0; i++ {
		var left []string
		for _, f := range old {
			if err := os.Remove(f); err != nil && !os.IsNotExist(err) {
				left = append(left, f)
			}
		}
		old = left
		if len(old) > 0 {
			time.Sleep(500 * time.Millisecond)
		}
	}
}
