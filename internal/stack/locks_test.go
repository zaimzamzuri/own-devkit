package stack

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Backups go on after a restic that was stopped halfway, whose lock is still
// there, and wait for one that isn't done yet. (This restic answers like the
// real one: 11 for a locked repository, and unlock leaves a live one's lock.)
func TestBackupLocks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("its restic is a shell script")
	}
	s, err := OpenAt(filepath.Join(t.TempDir(), "kit"), true)
	if err != nil {
		t.Fatal(err)
	}
	dest := t.TempDir()
	s.Update(func(st *Settings) {
		st.Active = map[string]string{"restic": "1.0"}
		st.Backup.Dest = dest
	})
	repo := s.BackupRepo()
	os.MkdirAll(repo, 0o755)
	os.WriteFile(filepath.Join(repo, "config"), nil, 0o644)
	os.MkdirAll(s.ToolDir("restic", "1.0"), 0o755)
	os.WriteFile(filepath.Join(s.ToolDir("restic", "1.0"), ".own-build"), nil, 0o644)
	os.WriteFile(filepath.Join(s.ToolDir("restic", "1.0"), "restic"), []byte(`#!/bin/sh
echo "$*" >> "$RESTIC_REPOSITORY/asked"
lock=$(cat "$RESTIC_REPOSITORY/lock" 2>/dev/null)
[ "$1" = unlock ] && { [ "$lock" = left ] && rm "$RESTIC_REPOSITORY/lock"; exit 0; }
case "$lock $*" in " "*|*--no-lock*|"live "*--retry-lock*) echo '[]'; exit 0 ;; esac
echo "unable to create lock in backend: repository is already locked exclusively by PID 1" >&2; exit 11
`), 0o755)
	ctx, lock, asked := t.Context(), filepath.Join(repo, "lock"), filepath.Join(repo, "asked")
	for _, c := range []struct{ lock, asks string }{
		{"", "backup x\n"},
		{"left", "backup x\nunlock\nbackup x --retry-lock 1m\n"},
		{"live", "backup x\nunlock\nbackup x --retry-lock 1m\n"},
	} {
		os.Remove(asked)
		if c.lock != "" {
			os.WriteFile(lock, []byte(c.lock), 0o600)
		}
		if _, err := s.restic(ctx, "backup", "x"); err != nil {
			t.Errorf("with the lock %q: %v", c.lock, err)
		}
		if got := readFile(asked); got != c.asks {
			t.Errorf("with the lock %q, restic was asked:\n%s", c.lock, got)
		}
	}
	if _, err := s.Snapshots(ctx); err != nil { // (the live lock is there still)
		t.Error("the list, while old ones are tidied:", err)
	}
	if n := strings.Count(readFile(asked), "unlock"); n != 1 {
		t.Errorf("the list needs no lock, but asked for it: %d times", n)
	}
}
