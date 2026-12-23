package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestAtSignIn(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "LaunchAgents")
	was := agentsFolder
	agentsFolder = func() string { return dir }
	defer func() { agentsFolder = was }()

	mine := "/Applications/Tom & Ada's <kit>/OWN DevKit.app/Contents/MacOS/OWN DevKit"
	if atSignIn() != "" {
		t.Fatal("something opens at sign-in before anything was set")
	}
	if err := setAtSignIn(mine, false); err != nil {
		t.Fatalf("turning it off when it's off: %v", err)
	}
	if err := setAtSignIn(mine, true); err != nil {
		t.Fatal(err)
	}
	if got := atSignIn(); got != mine {
		t.Errorf("at sign-in: %q", got)
	}
	// the Mac reads the file as we do
	out, err := exec.Command("/usr/libexec/PlistBuddy", "-c", "Print :ProgramArguments:0", agentFile()).Output()
	if err != nil || string(out) != mine+"\n" {
		t.Errorf("the Mac reads %q, %v", out, err)
	}
	// turning another copy off leaves this one
	if err := setAtSignIn("/elsewhere/OWN DevKit", false); err != nil || atSignIn() != mine {
		t.Errorf("another copy turned it off: %q, %v", atSignIn(), err)
	}
	if err := setAtSignIn(mine, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(agentFile()); !os.IsNotExist(err) {
		t.Error("its file is still there")
	}
}
