package ui

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// A new Go project compiles.
func TestGoTemplate(t *testing.T) {
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Skip("no go here")
	}
	dir := filepath.Join(t.TempDir(), "My API")
	newGo(dir, "My API")
	cmd := exec.Command(goTool, "vet", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOFLAGS=", "GOWORK=off", "GOTOOLCHAIN=local")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Errorf("%v\n%s", err, out)
	}
}
