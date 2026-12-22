//go:build windows

package main

// The window's look on Windows 11: a title bar that follows the page's
// light or dark theme, and Mica (Windows 11 22H2 and later) behind a
// see-through page, so the desktop's colour shows faintly, as in Windows'
// own apps.

import (
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	dwmapi                = windows.NewLazySystemDLL("dwmapi.dll")
	dwmSetWindowAttribute = dwmapi.NewProc("DwmSetWindowAttribute")
	dwmExtendFrame        = dwmapi.NewProc("DwmExtendFrameIntoClientArea")
)

const (
	dwmwaUseImmersiveDarkMode = 20
	dwmwaSystemBackdropType   = 38
	dwmsbtMainWindow          = 2 // Mica
)

// micaReady says whether this Windows has Mica for apps (22H2, build 22621).
func micaReady() bool {
	return windows.RtlGetVersion().BuildNumber >= 22621
}

// systemDark says whether apps are dark on this Windows (Settings,
// Personalization, Colors), which the page finds out by itself.
func systemDark() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	light, _, err := k.GetIntegerValue("AppsUseLightTheme")
	return err == nil && light == 0
}

// beforeWindow is called before the window exists: for Mica, the page's
// background has to be see-through from the start.
func beforeWindow(mica bool) {
	if mica {
		os.Setenv("WEBVIEW2_DEFAULT_BACKGROUND_COLOR", "00000000")
	}
}

// styleWindow gives the window Mica and a dark or light title bar.
func styleWindow(hwnd uintptr, mica, dark bool) {
	setDarkTitle(hwnd, dark)
	if mica {
		margins := [4]int32{-1, -1, -1, -1}
		dwmExtendFrame.Call(hwnd, uintptr(unsafe.Pointer(&margins)))
		v := int32(dwmsbtMainWindow)
		dwmSetWindowAttribute.Call(hwnd, dwmwaSystemBackdropType, uintptr(unsafe.Pointer(&v)), 4)
	}
}

func setDarkTitle(hwnd uintptr, dark bool) {
	v := int32(0)
	if dark {
		v = 1
	}
	dwmSetWindowAttribute.Call(hwnd, dwmwaUseImmersiveDarkMode, uintptr(unsafe.Pointer(&v)), 4)
}
