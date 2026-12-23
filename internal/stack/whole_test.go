package stack

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/zaimzamzuri/own-devkit/internal/files"
	"github.com/zaimzamzuri/own-devkit/internal/project"
)

// Quitting ends the jobs, and waits for one that can't be left halfway.
func TestWhole(t *testing.T) {
	s, err := OpenAt(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	job, end := context.WithCancel(context.Background())
	ctx, done, err := s.whole(job)
	if err != nil {
		t.Fatal(err)
	}
	end()
	if ctx.Err() != nil {
		t.Error("it was ended halfway")
	}
	over := make(chan bool)
	go func() { s.Finish(); close(over) }()
	select {
	case <-over:
		t.Error("nobody waited for it")
	case <-time.After(300 * time.Millisecond):
	}
	done()
	done() // (a second time is the same)
	select {
	case <-over:
	case <-time.After(5 * time.Second):
		t.Fatal("it's done, and Finish still waits")
	}
	if _, _, err := s.whole(job); !errors.Is(err, context.Canceled) {
		t.Error("one began when the jobs had been ended:", err)
	}
	s.Finish()
}

// A database that was emptied for another one, which never came: the window
// says where it is as it was.
func TestCutShort(t *testing.T) {
	s, err := OpenAt(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	in := project.Info{Name: "shop", Dir: s.ProjectDir("shop"), DBTool: "mariadb", Database: "shop"}
	if c := s.ProjectStatus(in).Cut; c != "" {
		t.Error(c)
	}
	saved := filepath.Join(s.syncDir(), "shop-before-pull-20261223-120000.sql")
	os.WriteFile(saved, []byte("x"), 0o600)
	os.WriteFile(s.cutFile("mariadb", "shop"), []byte(filepath.Base(saved)), 0o600)
	if c := s.ProjectStatus(in).Cut; c != saved {
		t.Error(c)
	}
	_, done, _ := s.whole(t.Context())
	if c := s.ProjectStatus(in).Cut; c != "" {
		t.Error("while it's loaded:", c)
	}
	done()
	in.Database = "../../x" // (as a wp-config.php may have it)
	if c := s.ProjectStatus(in).Cut; c != "" {
		t.Error(c)
	}
}

// A setup step that was cut short has left its folder half filled, and is
// done again.
func TestStepCutShort(t *testing.T) {
	s, err := OpenAt(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	in := project.Info{Name: "shop", Dir: s.ProjectDir("shop")}
	os.MkdirAll(in.Dir, 0o755)
	step := func(end string) project.Command {
		c := project.Command{Name: "install", Args: []string{"/bin/sh", "-c", "mkdir -p node_modules; " + end}, Show: "npm install", Unless: "node_modules"}
		if runtime.GOOS == "windows" {
			c.Args = []string{"cmd", "/c", "(if not exist node_modules mkdir node_modules) & " + end}
		}
		return c
	}
	for i, end := range []string{"exit 1", "exit 1", "exit 0"} {
		if s.stepDone(in, step(end)) {
			t.Fatal("it's done, says the kit, before time", i+1)
		}
		if err := s.runStep(t.Context(), in, step(end)); (err != nil) != (end == "exit 1") {
			t.Fatal(end, err)
		}
		if !fileExists(filepath.Join(in.Dir, "node_modules")) {
			t.Fatal("no folder")
		}
	}
	if !s.stepDone(in, step("")) {
		t.Error("it's done, and would be done again")
	}
}

// A database's data folder is there whole, or not at all.
func TestNewData(t *testing.T) {
	s, err := OpenAt(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	data := filepath.Join(s.DataDir("mariadb"), "12.3")
	half := func(made, _ string) error {
		os.MkdirAll(filepath.Join(made, "mysql"), 0o755)
		return errors.New("it was ended")
	}
	if err := s.newData("mariadb", data, "mysql", half); err == nil || filesIn(filepath.Dir(data)) != 0 {
		t.Error("half a folder was left:", err)
	}

	// what makes it is known while it runs, and ends with the job
	ctx, cancel := context.WithCancel(t.Context())
	t.Setenv("OWN_TEST_WAIT", "1")
	pid := 0
	err = s.newData("mariadb", data, "mysql", func(made, id string) error {
		half(made, id)
		go func() {
			for file := filepath.Join(s.Root, "run", id+".pid"); pid == 0; time.Sleep(10 * time.Millisecond) {
				pid = livePID(file)
			}
			cancel()
		}()
		return s.runAs(ctx, id, "mariadb", os.Args[0], "-test.run=^TestHelperWait$")
	})
	if left := append(files.In(filepath.Dir(data), "*"), files.In(filepath.Join(s.Root, "run"), "*.pid")...); err == nil || alive(pid) || len(left) != 0 {
		t.Error("something was left:", err, pid, alive(pid), left)
	}

	// OWN DevKit itself was ended, and what makes the folder goes on
	cut, still := data+".new-000000.000", waiting(t, os.Args[0])
	detach(still)
	half(cut, "")
	s.keepPID("making-mariadb", still.Process.Pid)
	os.MkdirAll(data, 0o755)
	os.WriteFile(filepath.Join(data, "aria_log_control"), nil, 0o644) // v0.21.1's
	err = s.newData("mariadb", data, "mysql", func(made, id string) error {
		if made == cut || fileExists(cut) || alive(still.Process.Pid) {
			t.Error("two are at it")
		}
		half(cut, "") // (its last words)
		half(made, id)
		return os.WriteFile(filepath.Join(made, "mysql", "user"), nil, 0o644)
	})
	if err != nil || !fileExists(filepath.Join(data, "mysql", "user")) || fileExists(filepath.Join(data, "aria_log_control")) {
		t.Error("it isn't there:", err)
	}
	if in, _ := os.ReadDir(filepath.Dir(data)); len(in) != 2 || !strings.HasPrefix(in[1].Name(), "12.3.old-") {
		t.Error(in)
	}
	if err := s.newData("mariadb", data, "mysql", half); err != nil {
		t.Error("a whole one was made again:", err)
	}
}

// The backups' password can be told, and opens them, wherever the change was
// cut short. (This restic keeps the ways in as lines of a file.)
func TestBackupPasswordCutShort(t *testing.T) {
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
keys="$RESTIC_REPOSITORY/keys" way=none new= cut=$(cat "$RESTIC_REPOSITORY/cut" 2>/dev/null)
[ -n "$RESTIC_PASSWORD_FILE" ] && way=$(cat "$RESTIC_PASSWORD_FILE")
[ "$cut $1" = "late key" ] && cat "$RESTIC_REPOSITORY/late" > "$keys"
grep -qx -- "$way" "$keys" || { echo "Fatal: wrong password or no key found"; exit 12; }
[ "$1 $2" = "key passwd" ] || exit 0
case "$3" in --new-password-file) new=$(cat "$4") ;; *) new=none ;; esac
[ "$cut" = first ] && { echo "Fatal: cut short"; exit 1; }
echo "$new" >> "$keys"
[ "$cut" = middle ] && { echo "Fatal: cut short"; exit 1; }
grep -vx -- "$way" "$keys" > "$keys.new"; mv "$keys.new" "$keys"
[ "$cut" = last ] && { echo "Fatal: cut short"; exit 1; }
exit 0
`), 0o755)
	ctx := t.Context()
	pw, err := s.BackupPassword()
	if err != nil {
		t.Fatal(err)
	}
	keys, cut := filepath.Join(repo, "keys"), filepath.Join(repo, "cut")
	os.WriteFile(keys, []byte(pw+"\n"), 0o600)
	opens := func() bool { return s.resticCmd(ctx, "cat", "config").Run() == nil }
	for _, when := range []string{"first", "middle", "last", ""} {
		for _, on := range []bool{false, true} {
			os.WriteFile(cut, []byte(when), 0o600)
			err := s.SetBackupPassword(ctx, on)
			if !opens() {
				t.Fatalf("cut short %q, password %v: %v, and nothing opens them (%q)", when, on, err, readFile(keys))
			}
			if want := when == "first" || when == "middle"; (err != nil) != want {
				t.Errorf("cut short %q, password %v: %v", when, on, err)
			}
			os.WriteFile(cut, nil, 0o600)
			if err := s.SetBackupPassword(ctx, on); err != nil || !opens() || s.Settings().Backup.NoPassword == on {
				t.Fatalf("again after %q, password %v: %v", when, on, err)
			}
			if on && strings.TrimSpace(readFile(keys)) == pw {
				t.Error("the password from before was taken again")
			}
		}
	}
	// OWN DevKit itself was ended when restic had changed them: the next
	// change finds that out
	os.WriteFile(keys, []byte("none\n"), 0o600)
	if err := s.SetBackupPassword(ctx, false); err != nil || !opens() {
		t.Error("taken off already:", err)
	}
	next, _ := s.BackupPassword()
	os.WriteFile(keys, []byte(next+"\n"), 0o600)
	if err := s.SetBackupPassword(ctx, true); err != nil || !opens() {
		t.Error("on already:", err)
	}
	// or it changes them only as the next one begins
	if err := s.SetBackupPassword(ctx, false); err != nil {
		t.Fatal(err)
	}
	next, _ = s.BackupPassword()
	os.WriteFile(filepath.Join(repo, "late"), []byte(next+"\n"), 0o600)
	os.WriteFile(cut, []byte("late"), 0o600)
	if err := s.SetBackupPassword(ctx, true); err != nil || !opens() {
		t.Error("on in the meantime:", err)
	}
}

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
