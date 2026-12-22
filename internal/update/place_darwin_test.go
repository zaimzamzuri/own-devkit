package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// makeApp makes a small app, signed as OWN DevKit's is, that prints text.
func makeApp(t *testing.T, dir, text string) string {
	t.Helper()
	app := filepath.Join(dir, appName)
	os.MkdirAll(filepath.Join(app, "Contents", "MacOS"), 0o755)
	os.WriteFile(filepath.Join(app, "Contents", "Info.plist"), []byte(`<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict><key>CFBundleIdentifier</key><string>test.own-devkit</string><key>CFBundleExecutable</key><string>run</string></dict></plist>`), 0o644)
	os.WriteFile(filepath.Join(app, "Contents", "MacOS", "run"), []byte("#!/bin/sh\necho "+text+"\n"), 0o755)
	if err := run("/usr/bin/codesign", "--force", "--sign", "-", app); err != nil {
		t.Fatal(err)
	}
	return app
}

func says(t *testing.T, app string) string {
	t.Helper()
	out, err := exec.Command(filepath.Join(app, "Contents", "MacOS", "run")).Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

func TestFetchAndSwap(t *testing.T) {
	made := makeApp(t, t.TempDir(), "new")
	pack := func() []byte {
		zip := filepath.Join(t.TempDir(), "app.zip")
		if err := run("/usr/bin/ditto", "-c", "-k", "--keepParent", made, zip); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(zip)
		return b
	}
	zip := pack()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/" + Repo + "/releases/download/v0.3.0/SHA256SUMS":
			sum := sha256.Sum256(zip)
			fmt.Fprintf(w, "%s  OWN-DevKit-0.3.0-windows-x64.zip\n%s  OWN-DevKit-0.3.0-mac-arm64.zip\n", strings.Repeat("0", 64), hex.EncodeToString(sum[:]))
		case "/" + Repo + "/releases/download/v0.3.0/OWN-DevKit-0.3.0-mac-arm64.zip":
			w.Write(zip)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	was := Web
	Web = srv.URL
	defer func() { Web = was }()
	rel := Release{Tag: "v0.3.0", Version: "0.3.0"}

	// The app may have another name, and a space in its folder's.
	folder := filepath.Join(t.TempDir(), "My Apps")
	os.MkdirAll(folder, 0o755)
	app := filepath.Join(folder, "DevKit.app")
	if err := os.Rename(makeApp(t, t.TempDir(), "old"), app); err != nil {
		t.Fatal(err)
	}
	if home, err := Home(filepath.Join(app, "Contents", "Helpers", "devkit")); err != nil || home != app {
		t.Fatalf("Home = %q, %v", home, err)
	}
	if _, err := Home("/usr/local/bin/devkit"); err == nil {
		t.Error("a program outside an app has a home")
	}

	downloads := t.TempDir()
	os.WriteFile(filepath.Join(downloads, "0123456789ab-OWN-DevKit-0.2.0-mac-arm64.zip"), []byte("an earlier one"), 0o644)
	dir, err := Fetch(context.Background(), rel, downloads, get, nil)
	if err != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(downloads); len(left) != 1 || filepath.Join(downloads, left[0].Name()) != dir {
		t.Errorf("downloads has %v", left)
	}
	if err := Swap(dir, app); err != nil {
		t.Fatal(err)
	}
	if says(t, app) != "new" {
		t.Error("the new app isn't in place")
	}
	_, old := beside(app)
	if says(t, old) != "old" {
		t.Error("the old app isn't beside it")
	}
	Clean(app)
	if left, _ := os.ReadDir(folder); len(left) != 1 {
		t.Errorf("Clean left %v", left)
	}

	// Nothing to put in place: the app stays as it was.
	if err := Swap(t.TempDir(), app); err == nil || says(t, app) != "new" {
		t.Errorf("a swap with nothing: %v", err)
	}

	// An app changed after it was signed is refused.
	os.WriteFile(filepath.Join(made, "Contents", "MacOS", "run"), []byte("#!/bin/sh\necho changed\n"), 0o755)
	zip = pack()
	if _, err := Fetch(context.Background(), rel, t.TempDir(), get, nil); err == nil || !strings.Contains(err.Error(), "signature") {
		t.Errorf("a changed app was taken: %v", err)
	}
}
