package stack

import (
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
)

// The window and own in a terminal, open at the same time: each sees what
// the other saved, and neither undoes it.
func TestSettingsShared(t *testing.T) {
	window, err := OpenAt(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	terminal, err := OpenAt(window.Root, true)
	if err != nil {
		t.Fatal(err)
	}
	if err := terminal.Update(func(c *Settings) { c.Active["php"] = "8.3.38"; c.Autostart["caddy"] = true }); err != nil {
		t.Fatal(err)
	}
	if got := window.Settings().Active["php"]; got != "8.3.38" {
		t.Errorf("the window has PHP %q", got)
	}
	if err := window.Update(func(c *Settings) { c.Look = "dark"; delete(c.Autostart, "caddy") }); err != nil {
		t.Fatal(err)
	}
	set := terminal.Settings()
	if set.Active["php"] != "8.3.38" || set.Look != "dark" || set.Autostart["caddy"] {
		t.Errorf("in the terminal: %+v", set)
	}
	// a save that leaves the file as long as it was, within one tick of the
	// drive's clock
	before, _ := os.Stat(window.settingsFile())
	window.Settings()
	if err := terminal.Update(func(c *Settings) { c.Active["php"] = "8.4.29" }); err != nil {
		t.Fatal(err)
	}
	os.Chtimes(window.settingsFile(), before.ModTime(), before.ModTime())
	if after, _ := os.Stat(window.settingsFile()); after.Size() != before.Size() {
		t.Fatal("this test wants two files of one length")
	}
	if got := window.Settings().Active["php"]; got != "8.4.29" {
		t.Errorf("the window has PHP %q after a save with the same time and length", got)
	}
	// once it's been left alone, it isn't read again until it changes
	old := time.Now().Add(-time.Hour)
	os.Chtimes(window.settingsFile(), old, old)
	if window.Settings(); !window.seen.settled {
		t.Error("an old file is read again each time")
	}
	os.WriteFile(window.settingsFile(), []byte(`{"active":{"php":"8.2.37"},"webPort":8088}`), 0o644) // by hand
	if set := window.Settings(); set.Active["php"] != "8.2.37" || set.WebPort != 8088 || set.Look != "" {
		t.Errorf("after an edit by hand: %+v", set)
	}
	// half an edit is left alone, and one wrong value costs only itself
	os.WriteFile(window.settingsFile(), []byte(`{"active":{"php":"8.1.`), 0o644)
	if got := window.Settings(); got.Active["php"] != "8.2.37" || got.WebPort != 8088 {
		t.Errorf("with half a file: %+v", got)
	}
	os.WriteFile(window.settingsFile(), []byte(`{"active":{"php":"8.1.34"},"webPort":"80","look":"light"}`), 0o644)
	if set := window.Settings(); set.Active["php"] != "8.1.34" || set.WebPort != 80 || set.Look != "light" {
		t.Errorf("with one wrong value: %+v", set)
	}
	if left, _ := filepath.Glob(window.settingsFile() + ".*"); len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}
}

func TestSettingsAtOnce(t *testing.T) {
	root := t.TempDir()
	const programs, times = 4, 25
	var wg sync.WaitGroup
	for p := 0; p < programs; p++ {
		s, err := OpenAt(root, true)
		if err != nil {
			t.Fatal(err)
		}
		for g := 0; g < 2; g++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := 0; i < times; i++ {
					if err := s.Update(func(c *Settings) { c.Ports["n"]++ }); err != nil {
						t.Error(err)
					}
					if s.Settings().Ports["n"] == 0 {
						t.Error("read while another program saved, and got nothing")
					}
				}
			}()
		}
	}
	wg.Wait()
	s, _ := OpenAt(root, true)
	if got := s.Settings().Ports["n"]; got != programs*2*times {
		t.Errorf("%d of %d changes are there", got, programs*2*times)
	}
}

func TestSettingsBroken(t *testing.T) {
	root := t.TempDir()
	const half = `{"active":{"php":"8.4.29"},`
	os.WriteFile(filepath.Join(root, "settings.json"), []byte(half), 0o644)
	s, err := OpenAt(root, true)
	if err != nil {
		t.Fatal(err)
	}
	if s.Settings().Installed.IsZero() {
		t.Error("it doesn't start anew")
	}
	if b, _ := os.ReadFile(filepath.Join(root, "settings.json.broken")); string(b) != half {
		t.Errorf("the broken one isn't kept: %q", b)
	}
}

// Removing a version takes all of it, or nothing: Windows doesn't delete a
// program that runs, and a half of the version was left.
func TestRemoveWhileUsed(t *testing.T) {
	if os.Getenv("OWN_TEST_RUNNING") != "" { // this test, as the program that runs
		time.Sleep(time.Minute)
		return
	}
	s, err := OpenAt(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	tool := catalog.Tool{Name: "node", Title: "Node.js", Bin: []string{""}}
	me, _ := os.Executable()
	prog, err := os.ReadFile(me)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{"24.1.0", "22.5.0"} {
		dir := s.ToolDir("node", v)
		os.MkdirAll(dir, 0o755)
		os.WriteFile(filepath.Join(dir, ".own-build"), []byte(v), 0o644)
		os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one"), 0o644)
	}
	exe := filepath.Join(s.ToolDir("node", "24.1.0"), "node.exe")
	if err := os.WriteFile(exe, prog, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := s.Use(tool, "24.1.0"); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "-test.run=^TestRemoveWhileUsed$")
	cmd.Env = append(os.Environ(), "OWN_TEST_RUNNING=1")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	err = s.Remove(tool, "24.1.0")
	if err != nil { // Windows says no when a file of it is open: then it's all still there
		if s.Active("node") != "24.1.0" || !fileExists(filepath.Join(s.ToolDir("node", "24.1.0"), "a.txt")) {
			t.Errorf("half of it went: in use %q, installed %v, %v", s.Active("node"), s.Installed("node"), err)
		}
	} else if s.Active("node") != "22.5.0" || fileExists(s.ToolDir("node", "24.1.0")) {
		t.Errorf("half of it stayed: in use %q, installed %v", s.Active("node"), s.Installed("node"))
	}
	cmd.Process.Kill()
	cmd.Wait()
	if err != nil {
		if err := s.Remove(tool, "24.1.0"); err != nil {
			t.Fatal(err)
		}
	}
	// what couldn't be deleted while it ran goes at the next start
	if s, err = OpenAt(s.Root, true); err != nil {
		t.Fatal(err)
	}
	if s.Active("node") != "22.5.0" || fileExists(s.ToolDir("node", "24.1.0")) {
		t.Errorf("after: in use %q, installed %v", s.Active("node"), s.Installed("node"))
	}
	if left, _ := filepath.Glob(filepath.Join(s.Root, "run", "removed-*")); len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}
}
