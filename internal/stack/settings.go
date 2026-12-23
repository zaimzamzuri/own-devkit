package stack

// settings.json belongs to every program of the kit at once: the window,
// and own in as many terminals as there are. Each of them reads it again
// when another one saved it, and changes what's in the file now, one at a
// time, so none undoes what another did.

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/zaimzamzuri/own-devkit/internal/files"
)

// settingsMark is settings.json as this program last read it.
type settingsMark struct {
	mod  time.Time
	size int64
	// settled: nobody had saved it for a while when it was read. Right
	// after a save another one can carry the same time (a USB stick's
	// clock ticks every two seconds), so it's read each time until then.
	settled bool
}

func (s *Stack) settingsFile() string { return filepath.Join(s.Root, "settings.json") }

// Settings is a copy of the settings, as they are now.
func (s *Stack) Settings() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.readSettings(false)
	c := s.settings
	c.Active, c.Path, c.Autostart, c.Ports = copyMap(c.Active), copyMap(c.Path), copyMap(c.Autostart), copyMap(c.Ports)
	c.ProjectPorts, c.Shares, c.Publish, c.Moved = copyMap(c.ProjectPorts), copyMap(c.Shares), copyMap(c.Publish), copyMap(c.Moved)
	c.Servers = append([]PublishServer(nil), c.Servers...)
	pins := map[string]map[string]string{}
	for k, v := range c.Pins {
		pins[k] = copyMap(v)
	}
	c.Pins = pins
	if c.Projects == "" {
		c.Projects = s.projectsFolder()
	}
	if c.WebPort == 0 {
		c.WebPort = 80
	}
	return c
}

// Update changes the settings and saves them.
func (s *Stack) Update(f func(*Settings)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.lock("settings", 5*time.Second)()
	s.readSettings(true)
	f(&s.settings)
	return s.save()
}

// readSettings takes in settings.json if it changed since the last time, or
// either way with again. While it can't be read, or isn't whole (someone is
// editing it by hand, say), what's in memory stays.
func (s *Stack) readSettings(again bool) {
	fi, err := os.Stat(s.settingsFile())
	if err != nil {
		return
	}
	if !again && s.seen.settled && fi.ModTime().Equal(s.seen.mod) && fi.Size() == s.seen.size {
		return
	}
	b, err := os.ReadFile(s.settingsFile())
	for i := 0; again && err != nil && i < 20; i++ { // an antivirus has it, say
		time.Sleep(25 * time.Millisecond)
		b, err = os.ReadFile(s.settingsFile())
	}
	if err != nil {
		return
	}
	var set Settings
	var oneBad *json.UnmarshalTypeError // the others are fine
	if err := json.Unmarshal(b, &set); err != nil && !errors.As(err, &oneBad) {
		return
	}
	s.settings = set
	s.settings.fill()
	age := time.Since(fi.ModTime())
	s.seen = settingsMark{fi.ModTime(), fi.Size(), age > 3*time.Second || age < -3*time.Second}
}

// fill makes the maps the rest of the kit writes to.
func (c *Settings) fill() {
	if c.Active == nil {
		c.Active = map[string]string{}
	}
	if c.Path == nil {
		c.Path = map[string]bool{}
	}
	if c.Autostart == nil {
		c.Autostart = map[string]bool{}
	}
	if c.Ports == nil {
		c.Ports = map[string]int{}
	}
}

// save writes the settings: whole, or not at all.
func (s *Stack) save() error {
	b, _ := json.MarshalIndent(s.settings, "", "  ")
	tmp := s.settingsFile() + ".new"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync() // on the drive before it's the file, should the power go
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	s.seen = settingsMark{}
	return files.Move(tmp, s.settingsFile()) // another program may be reading it
}

// lock has the kit's programs do something one at a time, across all of
// them: a lock on a file, which goes with the program that has it. Where it
// can't be had (a drive without locks, a program that hangs with it), the
// work is done all the same.
func (s *Stack) lock(name string, wait time.Duration) (unlock func()) {
	f, err := os.OpenFile(filepath.Join(s.Root, "run", name+".lock"), os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return func() {}
	}
	for end := time.Now().Add(wait); lockFile(f) && time.Now().Before(end); {
		time.Sleep(10 * time.Millisecond)
	}
	return func() { unlockFile(f); f.Close() }
}

// alone waits for its turn at what only one job, in one of the kit's
// programs, may be at: getting a version of a tool, say, which two projects
// need at once. It waits as long as the other one is at it, or until ctx
// ends; waiting (or nil) is called now and then meanwhile.
func (s *Stack) alone(ctx context.Context, name string, waiting func()) (done func(), err error) {
	return aloneAt(ctx, filepath.Join(s.Root, "run", name+".lock"), waiting)
}

func aloneAt(ctx context.Context, path string, waiting func()) (done func(), err error) {
	for {
		f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o644)
		if err != nil {
			return func() {}, nil
		}
		for lockFile(f) {
			if waiting != nil {
				waiting()
			}
			select {
			case <-ctx.Done():
				f.Close()
				return nil, ctx.Err()
			case <-time.After(200 * time.Millisecond):
			}
		}
		// the one before deletes the file when it's done
		if a, err := f.Stat(); err == nil {
			if b, err := os.Stat(path); err == nil && os.SameFile(a, b) {
				return func() { dropLock(f, path) }, nil
			}
		}
		f.Close()
	}
}

func copyMap[V any](m map[string]V) map[string]V {
	c := make(map[string]V, len(m))
	for k, v := range m {
		c[k] = v
	}
	return c
}
