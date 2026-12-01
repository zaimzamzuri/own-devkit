//go:build windows

package main

// The tray icon. With it, closing the window leaves OWN DevKit running in
// the tray (backups keep their schedule, the window's browser engine is
// let go); a click opens the window again, and its menu backs up, stops
// everything, starts OWN DevKit with Windows, or quits.
//
// It has a thread of its own, with a hidden window of a known class: a
// second start of OWN DevKit finds it and asks for the window.

import (
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	trayClass = "OWNDevKitTray"

	wmNull        = 0x0000
	wmTimer       = 0x0113
	wmLButtonUp   = 0x0202
	wmRButtonUp   = 0x0205
	wmContextMenu = 0x007B
	wmApp         = 0x8000
	wmTray        = wmApp + 1 // the icon's mouse messages
	wmTrayOpen    = wmApp + 2 // another start asks for the window
	wmTrayShow    = wmApp + 3 // show (wParam 1) or hide (0) the icon
	wmTrayNote    = wmApp + 4 // the "still running here" note

	nimAdd, nimModify, nimDelete = 0, 1, 2
	nifMessage, nifIcon, nifTip  = 0x1, 0x2, 0x4
	nifInfo                      = 0x10
	niifUser                     = 0x4

	mfString, mfGrayed, mfChecked, mfSeparator   = 0x0, 0x1, 0x8, 0x800
	tpmRightButton, tpmBottomAlign, tpmReturnCmd = 0x2, 0x20, 0x100

	cmdOpen, cmdBackup, cmdStopAll, cmdStartup, cmdQuit = 1, 2, 3, 4, 5
)

var (
	registerClassEx       = user32.NewProc("RegisterClassExW")
	createWindowEx        = user32.NewProc("CreateWindowExW")
	defWindowProc         = user32.NewProc("DefWindowProcW")
	getMessage            = user32.NewProc("GetMessageW")
	translateMessage      = user32.NewProc("TranslateMessage")
	dispatchMessage       = user32.NewProc("DispatchMessageW")
	postMessage           = user32.NewProc("PostMessageW")
	setTimer              = user32.NewProc("SetTimer")
	createPopupMenu       = user32.NewProc("CreatePopupMenu")
	appendMenu            = user32.NewProc("AppendMenuW")
	setMenuDefaultItem    = user32.NewProc("SetMenuDefaultItem")
	trackPopupMenu        = user32.NewProc("TrackPopupMenu")
	destroyMenu           = user32.NewProc("DestroyMenu")
	getCursorPos          = user32.NewProc("GetCursorPos")
	loadImage             = user32.NewProc("LoadImageW")
	registerWindowMessage = user32.NewProc("RegisterWindowMessageW")
	shellNotifyIcon       = shell32.NewProc("Shell_NotifyIconW")
	getModuleHandle       = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetModuleHandleW")
)

type wndClassEx struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSm     uintptr
}

type winMsg struct {
	HWnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	X, Y    int32
	Private uint32
}

type notifyIconData struct {
	Size            uint32
	HWnd            uintptr
	ID              uint32
	Flags           uint32
	CallbackMessage uint32
	Icon            uintptr
	Tip             [128]uint16
	State           uint32
	StateMask       uint32
	Info            [256]uint16
	Version         uint32
	InfoTitle       [64]uint16
	InfoFlags       uint32
	GUID            windows.GUID
	BalloonIcon     uintptr
}

// tray is the icon and what its menu does.
type tray struct {
	hwnd           uintptr
	icon           uintptr
	shown          bool
	taskbarCreated uintptr

	open, quit, backup, stopAll, toggleStartup func()
	status                                     func() string // what runs, for the tip and the menu
	canBackup, startsWithWindows               func() bool
}

var theTray *tray // for the window procedure

// start makes the tray's thread and hidden window; the icon shows once
// show(true) is called.
func (t *tray) start() {
	theTray = t
	ready := make(chan struct{})
	go func() {
		runtime.LockOSThread()
		inst, _, _ := getModuleHandle.Call(0)
		class, _ := windows.UTF16PtrFromString(trayClass)
		wc := wndClassEx{WndProc: windows.NewCallback(trayProc), Instance: inst, ClassName: class}
		wc.Size = uint32(unsafe.Sizeof(wc))
		registerClassEx.Call(uintptr(unsafe.Pointer(&wc)))
		t.hwnd, _, _ = createWindowEx.Call(0, uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(class)), 0, 0, 0, 0, 0, 0, 0, inst, 0)
		// the icon at the tray's size, from the program's own icon (#1)
		cx, _, _ := getSystemMetrics.Call(49) // SM_CXSMICON
		cy, _, _ := getSystemMetrics.Call(50)
		t.icon, _, _ = loadImage.Call(inst, 1, 1 /* IMAGE_ICON */, cx, cy, 0)
		tc, _ := windows.UTF16PtrFromString("TaskbarCreated")
		t.taskbarCreated, _, _ = registerWindowMessage.Call(uintptr(unsafe.Pointer(tc)))
		setTimer.Call(t.hwnd, 1, 15000, 0) // keep the tip current
		close(ready)
		var m winMsg
		for {
			r, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(r) <= 0 {
				return
			}
			translateMessage.Call(uintptr(unsafe.Pointer(&m)))
			dispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
		}
	}()
	<-ready
}

// show puts the icon in the tray, or takes it out.
func (t *tray) show(on bool) {
	w := uintptr(0)
	if on {
		w = 1
	}
	postMessage.Call(t.hwnd, wmTrayShow, w, 0)
}

// note says, once, that OWN DevKit is still running in the tray.
func (t *tray) note() { postMessage.Call(t.hwnd, wmTrayNote, 0, 0) }

func (t *tray) data(flags uint32) notifyIconData {
	d := notifyIconData{HWnd: t.hwnd, ID: 1, Flags: flags, CallbackMessage: wmTray, Icon: t.icon}
	d.Size = uint32(unsafe.Sizeof(d))
	return d
}

func setText(dst []uint16, s string) {
	u, _ := windows.UTF16FromString(s)
	if len(u) > len(dst) {
		u = append(u[:len(dst)-1], 0)
	}
	copy(dst, u)
}

func (t *tray) tip() string {
	if s := t.status(); s != "" {
		return "OWN DevKit · " + s
	}
	return "OWN DevKit"
}

func (t *tray) add() {
	d := t.data(nifMessage | nifIcon | nifTip)
	setText(d.Tip[:], t.tip())
	// Explorer may not be up yet (OWN DevKit starts at sign-in): it says
	// "TaskbarCreated" when it is, and the icon is added then.
	shellNotifyIcon.Call(nimAdd, uintptr(unsafe.Pointer(&d)))
}

func (t *tray) remove() {
	d := t.data(0)
	shellNotifyIcon.Call(nimDelete, uintptr(unsafe.Pointer(&d)))
}

func trayProc(hwnd, msg, wp, lp uintptr) uintptr {
	t := theTray
	switch {
	case t == nil:
	case msg == wmTray:
		switch lp & 0xFFFF {
		case wmLButtonUp:
			t.open()
		case wmRButtonUp, wmContextMenu:
			t.menu()
		}
		return 0
	case msg == wmTrayOpen:
		t.open()
		return 0
	case msg == wmTrayShow:
		if wp == 1 && !t.shown {
			t.add()
		} else if wp == 0 && t.shown {
			t.remove()
		}
		t.shown = wp == 1
		return 0
	case msg == wmTrayNote:
		if t.shown {
			d := t.data(nifInfo)
			setText(d.InfoTitle[:], "OWN DevKit is still running")
			setText(d.Info[:], "It's here in the tray, so backups keep their schedule. Click the icon to open it again; Quit is in its menu.")
			d.InfoFlags = niifUser
			shellNotifyIcon.Call(nimModify, uintptr(unsafe.Pointer(&d)))
		}
		return 0
	case msg == wmTimer:
		if t.shown {
			d := t.data(nifTip)
			setText(d.Tip[:], t.tip())
			shellNotifyIcon.Call(nimModify, uintptr(unsafe.Pointer(&d)))
		}
		return 0
	case t.taskbarCreated != 0 && msg == t.taskbarCreated:
		if t.shown { // Explorer restarted (or started late): add the icon again
			t.add()
		}
		return 0
	}
	r, _, _ := defWindowProc.Call(hwnd, msg, wp, lp)
	return r
}

func (t *tray) menu() {
	m, _, _ := createPopupMenu.Call()
	if m == 0 {
		return
	}
	defer destroyMenu.Call(m)
	add := func(flags, id uintptr, text string) {
		p, _ := windows.UTF16PtrFromString(text)
		appendMenu.Call(m, flags, id, uintptr(unsafe.Pointer(p)))
	}
	add(mfString, cmdOpen, "Open OWN DevKit")
	setMenuDefaultItem.Call(m, cmdOpen, 0)
	if s := t.status(); s != "" {
		add(mfString|mfGrayed, 0, strings.ToUpper(s[:1])+s[1:])
	}
	appendMenu.Call(m, mfSeparator, 0, 0)
	flags := uintptr(mfString)
	if !t.canBackup() {
		flags |= mfGrayed
	}
	add(flags, cmdBackup, "Back up now")
	add(mfString, cmdStopAll, "Stop everything")
	flags = mfString
	if t.startsWithWindows() {
		flags |= mfChecked
	}
	add(flags, cmdStartup, "Start with Windows")
	appendMenu.Call(m, mfSeparator, 0, 0)
	add(mfString, cmdQuit, "Quit OWN DevKit")
	var pt struct{ X, Y int32 }
	getCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	// the menu closes when clicked away from only if its window is in front
	setForeground.Call(t.hwnd)
	cmd, _, _ := trackPopupMenu.Call(m, tpmRightButton|tpmBottomAlign|tpmReturnCmd, uintptr(pt.X), uintptr(pt.Y), 0, t.hwnd, 0)
	postMessage.Call(t.hwnd, wmNull, 0, 0)
	switch cmd {
	case cmdOpen:
		t.open()
	case cmdBackup:
		go t.backup()
	case cmdStopAll:
		go t.stopAll()
	case cmdStartup:
		go t.toggleStartup()
	case cmdQuit:
		t.remove()
		t.shown = false
		t.quit()
	}
}

// askRunning asks an OWN DevKit already running for its window: true if
// there was one to ask.
func askRunning() bool {
	class, _ := windows.UTF16PtrFromString(trayClass)
	hwnd, _, _ := findWindow.Call(uintptr(unsafe.Pointer(class)), 0)
	if hwnd == 0 {
		return false
	}
	// this start is what the person just clicked, so it may hand the
	// right to come to the front over to the one already running
	var pid uint32
	windows.GetWindowThreadProcessId(windows.HWND(hwnd), &pid)
	allowSetForeground.Call(uintptr(pid))
	postMessage.Call(hwnd, wmTrayOpen, 0, 0)
	return true
}

var allowSetForeground = user32.NewProc("AllowSetForegroundWindow")
