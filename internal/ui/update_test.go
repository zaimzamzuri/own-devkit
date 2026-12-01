package ui

import "testing"

func TestUpdatedByPath(t *testing.T) {
	for path, want := range map[string]string{
		`C:\Users\me\scoop\apps\own-devkit\0.13.1\OWN DevKit.exe`:                                                                 "scoop update own-devkit",
		`C:\Users\me\scoop\apps\own-devkit\current\own.exe`:                                                                       "scoop update own-devkit",
		`C:\Users\me\AppData\Local\Microsoft\WinGet\Packages\zaimzamzuri.OWNDevKit_Microsoft.Winget.Source_8wekyb3d8bbwe\own.exe`: "winget upgrade zaimzamzuri.OWNDevKit",
		`C:\Users\me\AppData\Local\Microsoft\WinGet\Links\own.exe`:                                                                "winget upgrade zaimzamzuri.OWNDevKit",
		`C:\Users\me\AppData\Local\Programs\OWN DevKit\OWN DevKit.exe`:                                                            "",
		`E:\OWN DevKit\OWN DevKit.exe`:                                                                                            "",
		`C:\Users\me\scoop\apps\other-app\1.0\OWN DevKit.exe`:                                                                     "",
	} {
		if got := updatedByPath(path); got != want {
			t.Errorf("%s: %q, want %q", path, got, want)
		}
	}
}
