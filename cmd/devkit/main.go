//go:build windows

// OWN DevKit: your web dev stack on Windows. The window is the app's own
// small web page (package ui) in WebView2, which Windows 10 and 11 have.
// With the tray icon on (the default), closing the window leaves OWN
// DevKit running in the tray, and the window is made again when it's
// opened; --tray starts it there, which is how it starts with Windows.
package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/jchv/go-webview2"
	"golang.org/x/sys/windows"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
	"github.com/zaimzamzuri/own-devkit/internal/stack"
	"github.com/zaimzamzuri/own-devkit/internal/ui"
	"github.com/zaimzamzuri/own-devkit/internal/update"
)

var version = "dev"

const title = "OWN DevKit"

func main() {
	// the window and its messages stay on the thread that made them
	runtime.LockOSThread()
	// One OWN DevKit at a time: a second start opens the first one's
	// window. Started by an update, it waits a moment for the old one to quit.
	updated := slices.Contains(os.Args, "--updated")
	hidden := slices.Contains(os.Args, "--tray")
	name, _ := windows.UTF16PtrFromString(`Local\OWNDevKit`)
	var mutex windows.Handle
	for i := 0; ; i++ {
		h, err := windows.CreateMutex(nil, false, name)
		if err != windows.ERROR_ALREADY_EXISTS {
			mutex = h
			break
		}
		windows.CloseHandle(h)
		if !updated || i == 30 {
			if !hidden && !askRunning() {
				focus() // one from before the tray
			}
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
	exe, _ := os.Executable()
	go update.Clean(filepath.Dir(exe)) // the old program files an update left
	st, err := stack.Open()
	if err != nil {
		message(err.Error())
		return
	}
	st.Repair()
	st.SetupCLI(filepath.Join(filepath.Dir(exe), "own.exe"))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	url, err := ui.Start(ctx, st, version)
	if err != nil {
		message("OWN DevKit couldn't start: " + err.Error())
		return
	}
	go autostart(ctx, st)
	// --url-file FILE writes the window's private address to FILE, for
	// driving the window from a test browser.
	for i, a := range os.Args {
		if a == "--url-file" && i+1 < len(os.Args) {
			os.WriteFile(os.Args[i+1], []byte(url), 0o600)
		}
	}

	// Starting with Windows follows the kit: one that moved (a USB stick
	// with another drive letter) points Windows at where it is now.
	if st.Settings().StartWithWindows && !strings.EqualFold(atSignIn(), exe) {
		setAtSignIn(exe, true)
	}
	ui.SetStartWithWindows = func(on bool) error { return setAtSignIn(exe, on) }
	ui.StartsWithWindows = atSignIn
	ui.Exe = exe

	d := &desktop{st: st, url: url, wake: make(chan struct{}, 1)}
	t := &tray{
		open: d.open, quit: d.quit, backup: ui.BackupNow, stopAll: ui.StopEverything,
		status: ui.Summary, canBackup: ui.BackupsReady,
		startsWithWindows: func() bool { return strings.EqualFold(atSignIn(), exe) },
		toggleStartup:     func() { ui.SetStartup(!strings.EqualFold(atSignIn(), exe)) },
	}
	t.start()
	defer t.remove()
	trayOn := func() bool { return !st.Settings().NoTray }
	t.show(trayOn())
	ui.SetTray = t.show
	// After an update: the new program starts, and this one quits.
	ui.Restart = func() {
		windows.CloseHandle(mutex)
		if err := exec.Command(exe, "--updated").Start(); err != nil {
			message("OWN DevKit is updated. Open it again to use the new version.")
		}
		d.quit()
	}

	if hidden && !trayOn() {
		hidden = false // no icon to open it from
	}
	for {
		if hidden {
			<-d.wake
			if d.quitting() {
				return
			}
		}
		if !d.window() || d.quitting() || !trayOn() {
			return
		}
		hidden = true // the window was closed: OWN DevKit stays in the tray
		if !st.Settings().TrayTold {
			t.note()
			st.Update(func(s *stack.Settings) { s.TrayTold = true })
		}
	}
}

// desktop is the window, while there is one, and what the tray asks of it.
type desktop struct {
	st   *stack.Stack
	url  string
	wake chan struct{} // the tray asks for the window

	mu  sync.Mutex
	w   webview2.WebView // nil while OWN DevKit is in the tray
	bye bool             // quitting
}

// open brings the window forward, or has one made.
func (d *desktop) open() {
	d.mu.Lock()
	has := d.w != nil
	d.mu.Unlock()
	if has {
		focus()
		return
	}
	select {
	case d.wake <- struct{}{}:
	default:
	}
}

// quit closes the window, if there is one, and OWN DevKit with it.
func (d *desktop) quit() {
	d.mu.Lock()
	d.bye = true
	w := d.w
	d.mu.Unlock()
	if w != nil {
		w.Dispatch(w.Terminate)
		return
	}
	select {
	case d.wake <- struct{}{}:
	default:
	}
}

func (d *desktop) quitting() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.bye
}

// window makes the window and runs it until it's closed; false when there
// can't be one (no WebView2: the browser does instead).
func (d *desktop) window() bool {
	width, height := windowSize(1180, 820)
	mica := micaReady() && os.Getenv("OWN_DEVKIT_NO_MICA") == ""
	beforeWindow(mica)
	w := webview2.NewWithOptions(webview2.WebViewOptions{
		AutoFocus:     true,
		DataPath:      filepath.Join(d.st.Root, "data", "window"),
		WindowOptions: webview2.WindowOptions{Title: title, Width: width, Height: height, IconId: 1, Center: true},
	})
	if w == nil {
		// No WebView2 (an old Windows 10 without it): the browser will do.
		openBrowser(d.url)
		message("OWN DevKit is open in your browser. Close this box to quit it (services keep running).")
		return false
	}
	hwnd := uintptr(w.Window())
	styleWindow(hwnd, mica, true)
	ui.Mica = mica
	ui.SetDark = func(dark bool) { w.Dispatch(func() { setDarkTitle(hwnd, dark) }) }
	w.SetSize(int(width), int(height), webview2.HintNone)
	w.Navigate(d.url)
	d.mu.Lock()
	d.w = w
	d.mu.Unlock()
	w.Run()
	d.mu.Lock()
	d.w = nil
	d.mu.Unlock()
	ui.SetDark = func(bool) {}
	w.Destroy()
	return true
}

// autostart starts the services the owner asked to start with the app.
func autostart(ctx context.Context, st *stack.Stack) {
	auto := st.Settings().Autostart
	for _, t := range catalog.All().Tools {
		if t.Service != nil && auto[t.Name] && st.Active(t.Name) != "" && !st.State(t).Running {
			st.Start(ctx, t)
		}
	}
}

var (
	user32           = windows.NewLazySystemDLL("user32.dll")
	findWindow       = user32.NewProc("FindWindowW")
	showWindow       = user32.NewProc("ShowWindow")
	setForeground    = user32.NewProc("SetForegroundWindow")
	messageBox       = user32.NewProc("MessageBoxW")
	getDpiForSystem  = user32.NewProc("GetDpiForSystem")
	getSystemMetrics = user32.NewProc("GetSystemMetrics")
	shell32          = windows.NewLazySystemDLL("shell32.dll")
	shellExecute     = shell32.NewProc("ShellExecuteW")
)

// windowSize scales a size at 100% to the screen's scaling (the app's
// manifest says it handles scaling itself, so text stays sharp at 125% and
// 150%), and keeps the window on a small screen.
func windowSize(w, h uint) (uint, uint) {
	dpi, _, _ := getDpiForSystem.Call()
	if dpi == 0 {
		dpi = 96
	}
	w, h = w*uint(dpi)/96, h*uint(dpi)/96
	// SM_CXFULLSCREEN, SM_CYFULLSCREEN: the screen less the taskbar.
	sw, _, _ := getSystemMetrics.Call(16)
	sh, _, _ := getSystemMetrics.Call(17)
	if sw > 0 && sh > 0 {
		w, h = min(w, uint(sw)*94/100), min(h, uint(sh)*94/100)
	}
	return w, h
}

func focus() {
	t, _ := windows.UTF16PtrFromString(title)
	if hwnd, _, _ := findWindow.Call(0, uintptr(unsafe.Pointer(t))); hwnd != 0 {
		showWindow.Call(hwnd, 9) // SW_RESTORE
		setForeground.Call(hwnd)
	}
}

func message(text string) {
	t, _ := windows.UTF16PtrFromString(text)
	c, _ := windows.UTF16PtrFromString(title)
	messageBox.Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)), 0x40) // MB_ICONINFORMATION
}

func openBrowser(url string) {
	verb, _ := windows.UTF16PtrFromString("open")
	u, _ := windows.UTF16PtrFromString(url)
	shellExecute.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(u)), 0, 0, 1)
}
