package stack

// Xdebug, PHP's step debugger, per PHP version: Xdebug's own Windows build
// for that PHP line (from xdebug.org, pinned to its SHA-256), copied into
// that PHP's ext folder and loaded as a Zend extension, set to step-debug
// every request with whatever listens on port 9003 (VS Code's PHP Debug),
// and to say nothing when nothing does.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
)

var xdebugOnRe = regexp.MustCompile(`(?m)^\s*zend_extension\s*=\s*` + iniExt("xdebug") + `\s*(;.*)?$`)

// XdebugOn says Xdebug is on for a PHP version.
func (s *Stack) XdebugOn(version string) bool {
	return xdebugOnRe.MatchString(readFile(filepath.Join(s.ToolDir("php", version), "php.ini")))
}

// SetXdebug turns Xdebug on or off for a PHP version (the web server's PHP
// workers pick it up when they restart).
func (s *Stack) SetXdebug(ctx context.Context, version string, on bool, progress Progress) error {
	dir := s.ToolDir("php", version)
	if !fileExists(filepath.Join(dir, "php.ini")) {
		return fmt.Errorf("PHP %s isn't in the kit", version)
	}
	file := filepath.Join(dir, "ext", extFile("xdebug"))
	if !on {
		if !fileExists(file) {
			return nil
		}
		return s.SetExtension(version, "xdebug", false)
	}
	if err := s.getXdebug(ctx, version, file, progress); err != nil {
		return err
	}
	if err := s.SetExtension(version, "xdebug", true); err != nil {
		return err
	}
	return SetPHPIni(dir, map[string]string{
		"xdebug.mode":               "debug",
		"xdebug.start_with_request": "yes",
		"xdebug.client_host":        "127.0.0.1",
		"xdebug.client_port":        "9003",
		"xdebug.log_level":          "0", // quiet when no debugger listens
		// and quick: on Windows, a refused connection takes a few hundred
		// milliseconds; one that's listening answers in under one
		"xdebug.connect_timeout_ms": "20",
	})
}

// getXdebug puts Xdebug in a PHP's ext folder: its own build for Windows.
// The kit's PHP for the Mac comes with one, so there's no tool to add.
func (s *Stack) getXdebug(ctx context.Context, version, file string, progress Progress) error {
	none := fmt.Errorf("Xdebug has no build for PHP %s yet: use another PHP version to debug", phpLine(version))
	t, err := catalog.Get("xdebug")
	if err != nil {
		if !fileExists(file) {
			return none
		}
		return nil
	}
	b, err := t.Find(phpLine(version))
	if err != nil || b.Line != phpLine(version) {
		return none
	}
	if err := s.installBuild(ctx, t, b, progress); err != nil {
		return err
	}
	if sum, _ := fileSHA256(file); sum != b.SHA256 {
		if err := copyFile(filepath.Join(s.ToolDir("xdebug", b.Version), b.File), file); err != nil {
			return fmt.Errorf("couldn't put Xdebug in PHP %s (stop the web server first if it's running): %w", version, err)
		}
	}
	return nil
}

// vsCodeLaunch is a launch.json with one way in: listen for Xdebug.
const vsCodeLaunch = `{
  "version": "0.2.0",
  "configurations": [
    {
      "name": "Listen for Xdebug (OWN DevKit)",
      "type": "php",
      "request": "launch",
      "port": 9003
    }
  ]
}
`

// likeVSCode are the editors VS Code's extensions go in, with their command
// line's name in the kit on Windows.
var likeVSCode = map[string]string{"vscode": "code.cmd", "vscodium": "codium.cmd", "cursor": "-", "windsurf": "-", "antigravity": "-", "antigravity-ide": "-"}

// SetUpVSCodeDebug gets a project ready to debug in VS Code: a
// .vscode/launch.json that listens for Xdebug (when it has none), and VS
// Code's PHP Debug extension in the kit's VS Code or VSCodium, if that's
// the editor. It says what it did.
func (s *Stack) SetUpVSCodeDebug(ctx context.Context, projectDir string) (string, error) {
	var did []string
	launch := filepath.Join(projectDir, ".vscode", "launch.json")
	if fileExists(launch) {
		var cur struct {
			Configurations []struct {
				Type string `json:"type"`
			} `json:"configurations"`
		}
		json.Unmarshal([]byte(readFile(launch)), &cur)
		has := false
		for _, c := range cur.Configurations {
			has = has || c.Type == "php"
		}
		if has {
			did = append(did, ".vscode/launch.json already listens for Xdebug")
		} else {
			did = append(did, ".vscode/launch.json is there already, without Xdebug: add a \"php\" launch configuration on port 9003")
		}
	} else {
		if err := os.MkdirAll(filepath.Dir(launch), 0o755); err != nil {
			return "", err
		}
		if err := os.WriteFile(launch, []byte(vsCodeLaunch), 0o644); err != nil {
			return "", err
		}
		did = append(did, "wrote .vscode/launch.json")
	}
	if t, ok := s.Editor(); ok && likeVSCode[strings.TrimPrefix(t.Name, onPC)] != "" {
		bin := t.Editor.CLI // the PC's own, or a Mac app's
		if bin == "" {
			bin = filepath.Join(s.ToolDir(t.Name, s.Active(t.Name)), "bin", likeVSCode[t.Name])
		}
		if !fileExists(bin) {
			return strings.Join(did, "; "), errors.New("the editor's command line isn't in its folder")
		}
		cmd := exec.CommandContext(ctx, bin, "--install-extension", "xdebug.php-debug")
		env, _, _ := s.Env(projectDir)
		cmd.Env = env
		hide(cmd)
		if out, err := cmd.CombinedOutput(); err != nil {
			return strings.Join(did, "; "), fmt.Errorf("%s couldn't add PHP Debug: %s", t.Title, lastLines(string(out), 2))
		}
		did = append(did, "added PHP Debug to "+t.Title)
	} else {
		did = append(did, "in VS Code, add the PHP Debug extension (xdebug.php-debug)")
	}
	return strings.Join(did, "; "), nil
}
