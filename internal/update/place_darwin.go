package update

// On a Mac, OWN DevKit is one app. The new one is put beside the old one,
// then they change places by renaming; the old one runs on from where it
// was moved until it quits, and is removed at the next start.

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const (
	platform = "mac-arm64"
	system   = "Macs"
	appName  = "OWN DevKit.app"
)

// Home is what an update replaces: the app this program is in.
func Home(exe string) (string, error) {
	for d := filepath.Dir(exe); len(d) > 1; d = filepath.Dir(d) {
		if strings.HasSuffix(d, ".app") {
			return d, nil
		}
	}
	return "", errors.New("this OWN DevKit isn't in its app")
}

// unpack takes the app out of the release's zip, and checks that nothing
// in it changed since it was signed.
func unpack(archive, dir string) error {
	if err := run("/usr/bin/ditto", "-x", "-k", archive, dir); err != nil {
		return err
	}
	app := filepath.Join(dir, appName)
	if _, err := os.Stat(filepath.Join(app, "Contents", "Info.plist")); err != nil {
		return errors.New("the release's zip has no " + appName)
	}
	if err := whole(app); err != nil {
		return fmt.Errorf("the new app's signature doesn't check out: %w", err)
	}
	return nil
}

// whole says that all of an app is there, as it was signed.
func whole(app string) error {
	return run("/usr/bin/codesign", "--verify", "--deep", "--strict", app)
}

func run(program string, args ...string) error {
	if out, err := exec.Command(program, args...).CombinedOutput(); err != nil {
		if text := strings.TrimSpace(string(out)); text != "" {
			return errors.New(text)
		}
		return err
	}
	return nil
}

// beside are the names the new and the old app have for a moment, next to
// the app itself (a leading dot keeps them out of the Finder).
func beside(app string) (next, old string) {
	dir, name := filepath.Split(app)
	return filepath.Join(dir, "."+name+".new"), filepath.Join(dir, "."+name+".old")
}

// Swap puts the app in from, an unpacked release, in place of the one at
// app. If anything fails, the old one is as it was.
func Swap(from, app string) error {
	next, old := beside(app)
	os.RemoveAll(next)
	os.RemoveAll(old)
	defer os.RemoveAll(next)
	if err := run("/usr/bin/ditto", filepath.Join(from, appName), next); err != nil {
		return fmt.Errorf("couldn't put the new app beside the old one: %w", err)
	}
	if whole(next) != nil { // on a full disk, ditto leaves out what doesn't fit and says all is well
		return errors.New("the new app didn't fit beside the old one: make some room on that disk, then try again")
	}
	if err := os.Rename(app, old); err != nil {
		return fmt.Errorf("couldn't move the old app aside: %w", err)
	}
	if err := os.Rename(next, app); err != nil {
		os.Rename(old, app)
		return fmt.Errorf("couldn't put the new app in place: %w", err)
	}
	return nil
}

// Clean removes the app the last update replaced, once it has quit.
func Clean(app string) {
	_, old := beside(app)
	for i := 0; i < 20; i++ {
		if _, err := os.Lstat(old); err != nil {
			return
		}
		if os.RemoveAll(old) == nil {
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
}
