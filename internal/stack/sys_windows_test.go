package stack

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// npm, Composer and WP-CLI are batch files: in a folder of any name, their
// programs get exactly what was meant for them.
func TestBatch(t *testing.T) {
	say := map[string]string{ // what prints its arguments as JSON
		"node":   `-e "console.log(JSON.stringify(process.argv.slice(1)))" --`,
		"php":    `-n -r "echo json_encode(array_slice($argv, 1));" --`,
		"python": `-c "import json, sys; print(json.dumps(sys.argv[1:]))"`,
	}
	for name := range say {
		prog, _ := exec.LookPath(name) // not another batch file of that name
		if filepath.Ext(prog) != ".exe" || exec.Command(prog, "--version").Run() != nil {
			delete(say, name)
		}
	}
	if len(say) == 0 {
		t.Skip("no Node.js, PHP or Python here")
	}
	for i, folder := range []string{"plain", "R&D", "own-devkit (1)", "a(1)", "x^y", "a,b=c", "Tom's & co, 50% ~x!", "%PATH%", "ä 电"} {
		dir := filepath.Join(t.TempDir(), folder)
		os.MkdirAll(dir, 0o755)
		for name, args := range say {
			if i > 1 && name != "node" && len(say) == 3 {
				continue // each folder with one of them, two with all
			}
			prog, _ := exec.LookPath(name)
			os.WriteFile(filepath.Join(dir, "say.cmd"), []byte("@\"%OWN_TEST_EXE%\" "+args+" %*\r\n"), 0o644)
			for _, want := range [][]string{
				{"run", "dev", "--port", "5173"},
				{"", "two words", "a&b", "(x)", "^", "%PATH%", "50%", "/%postname%/", `say "hi" & go`, `back\`, `back \`, `a\"b`, `a\\" b`, "!x!", "<a>|b", ";,=", "it's", "größe", "a\tb", `C:\R&D\x`},
				{`one " & two`, "a&b", `c|d "`, `"<e>"`, `(f)`, `^`, `"^"`, `"%PATH%`, `x" ^& (y)`},
			} {
				for _, start := range []func(*exec.Cmd){Batch, hide} {
					cmd := exec.Command(filepath.Join(dir, "say.cmd"), want...)
					cmd.Env = append(os.Environ(), "OWN_TEST_EXE="+prog)
					start(cmd)
					out, err := cmd.Output()
					var got []string
					if err != nil || json.Unmarshal(out, &got) != nil || fmt.Sprintf("%q", got) != fmt.Sprintf("%q", want) {
						t.Errorf("%s in %q: %v\n got %q\nwant %q\n%s", name, folder, err, got, want, out)
					}
				}
			}
		}
		link := filepath.Join(dir, "link here")
		if err := relink(link, dir); err != nil || !fileExists(filepath.Join(link, "say.cmd")) {
			t.Errorf("a link in %q: %v", folder, err)
		}
		if unlink(link); !fileExists(filepath.Join(dir, "say.cmd")) {
			t.Errorf("in %q what the link points at went with it", folder)
		}
	}
	exe := exec.Command(os.Args[0], "x")
	if Batch(exe); exe.Path != os.Args[0] || strings.Join(exe.Args[1:], " ") != "x" || exe.SysProcAttr != nil {
		t.Error("a program isn't a batch file", exe.Path, exe.Args)
	}
}

func TestOwnDrive(t *testing.T) {
	if home, _ := os.UserHomeDir(); ownDrive(home) {
		t.Error("the disk Windows is on isn't one to unplug")
	}
	if ownDrive(`\\server\share\kit`) || ownDrive("") {
		t.Error("that isn't a drive")
	}
}
