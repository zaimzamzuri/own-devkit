package main

// Opening at sign-in: a LaunchAgent in the person's own Library, which
// starts the app in the menu bar. Only one OWN DevKit opens at sign-in.

import (
	"encoding/xml"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const agentName = "my.zaimzamzuri.own-devkit"

// agentsFolder is where the person's LaunchAgents are (another one in the
// tests).
var agentsFolder = func() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "LaunchAgents")
}

func agentFile() string { return filepath.Join(agentsFolder(), agentName+".plist") }

var firstArgument = regexp.MustCompile(`(?s)<key>ProgramArguments</key>\s*<array>\s*<string>(.*?)</string>`)

// atSignIn is the program that opens at sign-in ("" for none).
func atSignIn() string {
	b, err := os.ReadFile(agentFile())
	if err != nil {
		return ""
	}
	m := firstArgument.FindSubmatch(b)
	if m == nil {
		return ""
	}
	var text struct {
		T string `xml:",chardata"`
	}
	if xml.Unmarshal([]byte("<s>"+string(m[1])+"</s>"), &text) != nil {
		return ""
	}
	return text.T
}

// setAtSignIn makes program open at sign-in, or stops it: another OWN
// DevKit's is left alone when this one is turned off.
func setAtSignIn(program string, on bool) error {
	if !on {
		if atSignIn() != program {
			return nil
		}
		if err := os.Remove(agentFile()); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	var name strings.Builder
	xml.EscapeText(&name, []byte(program))
	if err := os.MkdirAll(agentsFolder(), 0o755); err != nil {
		return err
	}
	return os.WriteFile(agentFile(), []byte(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key><string>`+agentName+`</string>
	<key>ProgramArguments</key>
	<array>
		<string>`+name.String()+`</string>
		<string>--tray</string>
	</array>
	<key>RunAtLoad</key><true/>
	<key>ProcessType</key><string>Interactive</string>
</dict>
</plist>
`), 0o644)
}
