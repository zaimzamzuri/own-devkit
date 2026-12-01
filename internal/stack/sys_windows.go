//go:build windows

package stack

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// relink points link at target: a directory junction, which any user can
// make (a symbolic link would need admin rights or developer mode).
func relink(link, target string) error {
	unlink(link)
	cmd := exec.Command("cmd", "/c", "mklink", "/J", link, target)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// unlink removes a junction (not what it points at).
func unlink(link string) {
	os.Remove(link)
}

// setUserPath adds folders to this user's PATH (HKCU\Environment), or
// takes them off, then tells Windows, so new terminals see the change.
func setUserPath(dirs []string, on bool) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, "Environment", registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	cur, kind, err := k.GetStringValue("Path")
	if err != nil && err != registry.ErrNotExist {
		return err
	}
	if kind == 0 {
		kind = registry.EXPAND_SZ
	}
	var parts []string
	for _, p := range strings.Split(cur, ";") {
		if p == "" {
			continue
		}
		mine := false
		for _, d := range dirs {
			if strings.EqualFold(strings.TrimRight(p, `\`), strings.TrimRight(d, `\`)) {
				mine = true
			}
		}
		if !mine {
			parts = append(parts, p)
		}
	}
	if on {
		parts = append(dirs, parts...) // first, so they win over older copies
	}
	val := strings.Join(parts, ";")
	if kind == registry.EXPAND_SZ {
		err = k.SetExpandStringValue("Path", val)
	} else {
		err = k.SetStringValue("Path", val)
	}
	if err != nil {
		return err
	}
	broadcastEnvironment()
	return nil
}

func broadcastEnvironment() {
	user32 := windows.NewLazySystemDLL("user32.dll")
	send := user32.NewProc("SendMessageTimeoutW")
	env, _ := windows.UTF16PtrFromString("Environment")
	var result uintptr
	const hwndBroadcast, wmSettingChange, smtoAbortIfHung = 0xffff, 0x001A, 0x0002
	send.Call(hwndBroadcast, wmSettingChange, 0, uintptr(unsafe.Pointer(env)), smtoAbortIfHung, 3000, uintptr(unsafe.Pointer(&result)))
}

// hide runs a program with no console window, in its own process group,
// so it carries on when the app closes.
func hide(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true,
		CreationFlags: windows.CREATE_NO_WINDOW | windows.CREATE_NEW_PROCESS_GROUP}
}

// alive says whether a process is still running.
func alive(pid int) bool {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	var code uint32
	if windows.GetExitCodeProcess(h, &code) != nil {
		return false
	}
	return code == 259 // STILL_ACTIVE
}

// kill ends a process and the processes it started.
func kill(pid int) error {
	cmd := exec.Command("taskkill", "/T", "/F", "/PID", fmt.Sprint(pid))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	return cmd.Run()
}

// stopProcessesIn ends this user's processes whose program is inside dir
// (what MSYS2 leaves running, such as gpg-agent).
func stopProcessesIn(dir string) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return
	}
	defer windows.CloseHandle(snap)
	prefix := strings.ToLower(strings.TrimRight(dir, `\/`) + `\`)
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err := windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_TERMINATE, false, e.ProcessID)
		if err != nil {
			continue
		}
		buf := make([]uint16, windows.MAX_LONG_PATH)
		n := uint32(len(buf))
		if windows.QueryFullProcessImageName(h, 0, &buf[0], &n) == nil && strings.HasPrefix(strings.ToLower(windows.UTF16ToString(buf[:n])), prefix) {
			windows.TerminateProcess(h, 1)
		}
		windows.CloseHandle(h)
	}
}

const exeSuffix = ".exe"
