//go:build windows

// OWN DevKit: your web dev stack on Windows. The window is the app's own
// small web page (package ui) in WebView2, which Windows 10 and 11 have.
package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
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
	// One window at a time: a second start brings the first one forward.
	// Started by an update, it waits a moment for the old one to quit.
	updated := slices.Contains(os.Args, "--updated")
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
			focus()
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
	width, height := windowSize(1180, 820)
	mica := micaReady() && os.Getenv("OWN_DEVKIT_NO_MICA") == ""
	beforeWindow(mica)
	w := webview2.NewWithOptions(webview2.WebViewOptions{
		AutoFocus:     true,
		DataPath:      filepath.Join(st.Root, "data", "window"),
		WindowOptions: webview2.WindowOptions{Title: title, Width: width, Height: height, IconId: 1, Center: true},
	})
	if w == nil {
		// No WebView2 (an old Windows 10 without it): the browser will do.
		openBrowser(url)
		message("OWN DevKit is open in your browser. Close this box to quit it (services keep running).")
		return
	}
	defer w.Destroy()
	hwnd := uintptr(w.Window())
	styleWindow(hwnd, mica, true)
	ui.Mica = mica
	ui.SetDark = func(dark bool) { w.Dispatch(func() { setDarkTitle(hwnd, dark) }) }
	// After an update: the new program starts, and this one closes.
	ui.Restart = func() {
		windows.CloseHandle(mutex)
		if err := exec.Command(exe, "--updated").Start(); err != nil {
			message("OWN DevKit is updated. Open it again to use the new version.")
		}
		w.Dispatch(w.Terminate)
	}
	w.SetSize(int(width), int(height), webview2.HintNone)
	w.Navigate(url)
	w.Run()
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
