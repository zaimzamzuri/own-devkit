package stack

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/zaimzamzuri/own-devkit/internal/files"
)

// SetupCLI keeps bin\own.exe (bin/own on a Mac) the same as the one next to the app and,
// the first time, puts bin on this user's PATH, so "own" works in any
// terminal. If the owner takes it off PATH later, it stays off.
func (s *Stack) SetupCLI(src string) error {
	if !fileExists(src) {
		return nil
	}
	bin := filepath.Join(s.Root, "bin")
	dst := filepath.Join(bin, "own"+exeSuffix)
	if a, _ := fileSHA256(src); a != "" {
		if b, _ := fileSHA256(dst); a != b {
			os.MkdirAll(bin, 0o755)
			if err := copyFile(src, dst+".new"); err != nil {
				return err
			}
			os.Chmod(dst+".new", 0o755)
			// one that's running (own shell, in an open terminal) can't be
			// deleted on Windows, but it can be moved out of the way
			os.Rename(dst, fmt.Sprintf("%s-%d.old", dst, time.Now().UnixNano()))
			if err := files.Move(dst+".new", dst); err != nil {
				return err
			}
		}
		for _, f := range files.In(bin, "own*.old") {
			os.Remove(f)
		}
	}
	// A portable copy leaves the PC as it found it: PATH only changes when
	// the owner turns a tool on PATH.
	if s.Settings().CLIOffered || s.Portable {
		return nil
	}
	if err := setUserPath(s.Root, []string{bin}, true); err != nil {
		return err
	}
	return s.Update(func(st *Settings) { st.CLIOffered = true })
}
