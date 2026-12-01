//go:build windows

package main

// Starting with Windows: a value under the user's Run key (no admin
// rights), starting OWN DevKit in the tray. Only one OWN DevKit starts
// with Windows; turning it on for a kit replaces another kit's value.

import (
	"errors"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const runName = "OWN DevKit"

// runKey is the user's Run key (another one in the tests).
var runKey = `Software\Microsoft\Windows\CurrentVersion\Run`

func runCommand(exe string) string { return `"` + exe + `" --tray` }

// atSignIn is the program set to start with Windows ("" for none).
func atSignIn() string {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	v, _, err := k.GetStringValue(runName)
	if err != nil {
		return ""
	}
	if strings.HasPrefix(v, `"`) {
		if i := strings.Index(v[1:], `"`); i >= 0 {
			return v[1 : i+1]
		}
	}
	return strings.TrimSuffix(v, " --tray")
}

// setAtSignIn makes exe start with Windows, or stops it: a value another
// kit put there is left alone when this one is turned off.
func setAtSignIn(exe string, on bool) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if on {
		return k.SetStringValue(runName, runCommand(exe))
	}
	if !strings.EqualFold(atSignIn(), exe) {
		return nil
	}
	if err := k.DeleteValue(runName); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}
