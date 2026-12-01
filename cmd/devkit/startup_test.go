//go:build windows

package main

import (
	"testing"

	"golang.org/x/sys/windows/registry"
)

// The Run key's handling, on a key of its own (never the real Run key,
// which would start something at sign-in).
func TestAtSignIn(t *testing.T) {
	runKey = `Software\OWN DevKit test\Run`
	defer func() {
		registry.DeleteKey(registry.CURRENT_USER, `Software\OWN DevKit test\Run`)
		registry.DeleteKey(registry.CURRENT_USER, `Software\OWN DevKit test`)
	}()
	kitA, kitB := `E:\Kit A\OWN DevKit.exe`, `C:\Users\me\AppData\Local\OWN DevKit\OWN DevKit.exe`
	if got := atSignIn(); got != "" {
		t.Fatalf("nothing set, got %q", got)
	}
	if err := setAtSignIn(kitA, true); err != nil {
		t.Fatal(err)
	}
	k, _ := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	v, _, _ := k.GetStringValue(runName)
	k.Close()
	if v != `"E:\Kit A\OWN DevKit.exe" --tray` {
		t.Errorf("value = %q", v)
	}
	if got := atSignIn(); got != kitA {
		t.Errorf("atSignIn = %q", got)
	}
	// turning it off for another kit leaves this one's value alone
	if err := setAtSignIn(kitB, false); err != nil || atSignIn() != kitA {
		t.Errorf("another kit's off removed it: %v, %q", err, atSignIn())
	}
	// turning it on for another kit replaces it
	setAtSignIn(kitB, true)
	if atSignIn() != kitB {
		t.Errorf("replace: %q", atSignIn())
	}
	// off, for the kit that has it (any letter case)
	if err := setAtSignIn(`c:\users\me\appdata\local\own devkit\own devkit.exe`, false); err != nil || atSignIn() != "" {
		t.Errorf("off: %v, %q", err, atSignIn())
	}
	if err := setAtSignIn(kitA, false); err != nil {
		t.Errorf("off when already off: %v", err)
	}
}
