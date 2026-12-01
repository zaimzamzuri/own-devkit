package ui

// The program around the window: its tray icon and starting with Windows.
// cmd/devkit fills these in; elsewhere (tests, other systems) they stay nil.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/zaimzamzuri/own-devkit/internal/project"
	"github.com/zaimzamzuri/own-devkit/internal/stack"
)

var (
	// SetStartWithWindows makes this OWN DevKit start with Windows, or not.
	SetStartWithWindows func(on bool) error
	// StartsWithWindows is the OWN DevKit set to start with Windows ("" for none).
	StartsWithWindows func() string
	// SetTray shows or hides the tray icon.
	SetTray func(on bool)
	// Exe is this program.
	Exe string
)

// current is the window's server, for the tray.
var current *Server

func (s *Server) desktopRoutes(api func(string, func(*http.Request) (any, error))) {
	api("POST /api/desktop", s.desktopSettings)
}

// desktopView is what the Settings page shows about the tray and starting
// with Windows.
func (s *Server) desktopView() map[string]any {
	set := s.stack.Settings()
	out := map[string]any{"supported": SetStartWithWindows != nil, "tray": !set.NoTray}
	if StartsWithWindows != nil {
		at := StartsWithWindows()
		out["startWithWindows"] = at != "" && strings.EqualFold(at, Exe)
		if at != "" && !strings.EqualFold(at, Exe) {
			out["other"] = at // another kit starts with Windows
		}
	}
	return out
}

func (s *Server) desktopSettings(r *http.Request) (any, error) {
	var a struct {
		Tray             *bool `json:"tray"`
		StartWithWindows *bool `json:"startWithWindows"`
	}
	if err := decode(r, &a); err != nil {
		return nil, err
	}
	if a.StartWithWindows != nil {
		return nil, SetStartup(*a.StartWithWindows)
	}
	if a.Tray != nil {
		return nil, setTray(*a.Tray)
	}
	return nil, nil
}

// SetStartup turns starting with Windows on or off. It starts OWN DevKit
// in the tray, so the tray icon comes on with it.
func SetStartup(on bool) error {
	s := current
	if s == nil || SetStartWithWindows == nil {
		return errors.New("starting with Windows is only for OWN DevKit's window on Windows")
	}
	if err := SetStartWithWindows(on); err != nil {
		return err
	}
	err := s.stack.Update(func(st *stack.Settings) {
		st.StartWithWindows = on
		if on {
			st.NoTray = false
		}
	})
	if on && SetTray != nil {
		SetTray(true)
	}
	return err
}

// setTray turns the tray icon on or off; without it, closing the window
// quits OWN DevKit, so it can't start with Windows either.
func setTray(on bool) error {
	s := current
	if !on && s.stack.Settings().StartWithWindows {
		if err := SetStartup(false); err != nil {
			return err
		}
	}
	if SetTray != nil {
		SetTray(on)
	}
	return s.stack.Update(func(st *stack.Settings) { st.NoTray = !on })
}

// Summary says what runs, for the tray: "2 projects running · backed up
// 5 min ago".
func Summary() string {
	s := current
	if s == nil {
		return ""
	}
	set := s.stack.Settings()
	n := 0
	for _, in := range project.Scan(set.Projects) {
		if in.Kind != "empty" && s.stack.ProjectStatus(in).Running {
			n++
		}
	}
	out := "nothing running"
	if n == 1 {
		out = "1 project running"
	} else if n > 1 {
		out = fmt.Sprintf("%d projects running", n)
	}
	if set.Backup.Configured() && !set.Backup.Last.IsZero() {
		out += " · backed up " + agoText(set.Backup.Last)
	}
	return out
}

func agoText(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < 90*time.Second:
		return "just now"
	case d < 90*time.Minute:
		return fmt.Sprintf("%d min ago", int(d.Minutes()+0.5))
	case d < 36*time.Hour:
		return fmt.Sprintf("%d h ago", int(d.Hours()+0.5))
	}
	return t.Local().Format("2 Jan")
}

// BackupsReady says backups have somewhere to go.
func BackupsReady() bool {
	s := current
	return s != nil && s.stack.Settings().Backup.Configured()
}

// BackupNow starts a backup, as the window's Back up now does.
func BackupNow() {
	if s := current; s != nil {
		s.startBackup()
	}
}

// StopEverything stops every project, its shares, and every service.
func StopEverything() {
	s := current
	if s == nil {
		return
	}
	ctx := context.Background()
	off := false
	for _, in := range project.Scan(s.stack.Settings().Projects) {
		s.stack.StopProject(in.Name)
		if sh := s.stack.Settings().Shares[in.Name]; sh.Network || sh.Public {
			s.stack.SetShare(ctx, in.Name, &off, &off, nil)
		}
	}
	s.stack.StopAll(ctx)
}
