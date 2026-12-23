// Package files moves files and folders the way Windows needs it.
package files

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
)

// patience is how long Move waits for a file another program has open.
var patience = 10 * time.Second

// Move renames a file or a folder. On Windows, a virus scanner opens what
// has just been written, and until it's done, neither the file nor the
// folder it's in can be moved ("Access is denied"): it's tried again.
func Move(from, to string) error {
	err := os.Rename(from, to)
	wait := 50 * time.Millisecond
	for until := time.Now().Add(patience); busy(err) && time.Now().Before(until); wait = min(2*wait, time.Second) {
		time.Sleep(wait)
		err = os.Rename(from, to)
	}
	return err
}

// In lists what's in a folder, by a pattern for the names, in order.
// (filepath.Glob takes the folder's own name for a pattern too: in one called
// "Kits [old]" it finds nothing.)
func In(dir, pattern string) []string {
	entries, _ := os.ReadDir(dir)
	var out []string
	for _, e := range entries {
		if ok, _ := filepath.Match(pattern, e.Name()); ok {
			out = append(out, filepath.Join(dir, e.Name()))
		}
	}
	return out
}

// busy says an error may be another program's doing, over in a moment.
func busy(err error) bool {
	const inUse = syscall.Errno(32) // ERROR_SHARING_VIOLATION
	return runtime.GOOS == "windows" && (errors.Is(err, fs.ErrPermission) || errors.Is(err, inUse))
}
