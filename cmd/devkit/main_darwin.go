// OWN DevKit on a Mac: the program behind the window. The app (package
// mac's DevKit.swift) shows the window and the menu bar icon, and starts
// this program, which does everything else, the same as on Windows. They
// talk in lines of JSON: this one says what the window needs to know on
// its output, and the app asks for things on its input. When the app is
// gone, the input ends, and so does this program; services and projects
// keep running, unless the kit is on a drive.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sys/unix"

	"github.com/zaimzamzuri/own-devkit/internal/stack"
	"github.com/zaimzamzuri/own-devkit/internal/ui"
	"github.com/zaimzamzuri/own-devkit/internal/update"
)

var version = "dev"

// event is what this program tells the app.
type event struct {
	Event  string `json:"event"` // ready, trouble, tray, look, status, note, restart, quit
	URL    string `json:"url,omitempty"`
	Text   string `json:"text,omitempty"`
	On     bool   `json:"on"`
	Backup bool   `json:"backup"` // backups are set up
	Login  bool   `json:"login"`  // it opens at sign-in
	Drive  bool   `json:"drive"`  // the kit is on a drive that can be ejected
}

var (
	outLock sync.Mutex
	out     = json.NewEncoder(os.Stdout)
)

func say(e event) {
	outLock.Lock()
	defer outLock.Unlock()
	out.Encode(e)
}

func main() {
	moreFiles()
	exe, _ := os.Executable()
	st, err := stack.Open()
	if err != nil {
		say(event{Event: "trouble", Text: err.Error()})
		os.Exit(1)
	}
	// program is what opens OWN DevKit: the app's own, not this one
	program := os.Getenv("OWN_DEVKIT_APP")
	if program == "" {
		program = exe
	}
	if app, err := update.Home(exe); err == nil {
		go update.Clean(app) // the app an update replaced
	}
	st.Repair()
	st.SetupCLI(filepath.Join(filepath.Dir(exe), "own"))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Opening at sign-in follows the app when it's moved.
	if st.Settings().StartWithWindows && atSignIn() != program {
		setAtSignIn(program, true)
	}
	ui.SetStartWithWindows = func(on bool) error { return setAtSignIn(program, on) }
	ui.StartsWithWindows = atSignIn
	ui.Exe = program
	ui.SetTray = func(on bool) { say(event{Event: "tray", On: on}) }
	ui.SetLook = func(look string, dark bool) { say(event{Event: "look", Text: look}) }
	var again atomic.Bool // it's only ending to open again, updated
	ui.Restart = func() { again.Store(true); say(event{Event: "restart"}) }
	ui.Quit = func() { say(event{Event: "quit"}) }
	st.WatchDrive()

	url, err := ui.Start(ctx, st, version)
	if err != nil {
		say(event{Event: "trouble", Text: "OWN DevKit couldn't start: " + err.Error()})
		os.Exit(1)
	}
	say(event{Event: "look", Text: st.Settings().Look})
	say(event{Event: "ready", URL: url, On: !st.Settings().NoTray, Drive: st.OnDrive})
	go autostart(ctx, st)

	in := bufio.NewScanner(os.Stdin)
	for in.Scan() {
		switch strings.TrimSpace(in.Text()) {
		case "status":
			text := ui.Summary()
			if text != "" {
				text = strings.ToUpper(text[:1]) + text[1:]
			}
			say(event{Event: "status", Text: text, Backup: ui.BackupsReady(), Login: atSignIn() == program})
		case "backup":
			go ui.BackupNow()
		case "stop":
			go ui.StopEverything()
		case "login":
			go ui.SetStartup(atSignIn() != program)
		case "closed": // the window was closed; the first time, say where OWN DevKit went
			if !st.Settings().TrayTold {
				st.Update(func(s *stack.Settings) { s.TrayTold = true })
				say(event{Event: "note"})
			}
		}
	}
	if st.OnDrive && !again.Load() { // the drive is about to be ejected
		ui.StopEverything()
	}
	cancel()
	time.Sleep(200 * time.Millisecond) // the page's server lets go
}

// moreFiles lets what's started from here open more files at once: an app
// gets 256 on a Mac, and a dev server that watches a project needs more.
func moreFiles() {
	var l unix.Rlimit
	if unix.Getrlimit(unix.RLIMIT_NOFILE, &l) != nil {
		return
	}
	for _, n := range []uint64{65536, 10240} {
		if n <= l.Max && unix.Setrlimit(unix.RLIMIT_NOFILE, &unix.Rlimit{Cur: n, Max: l.Max}) == nil {
			return
		}
	}
}
