package stack

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

// A program leaves another one running, which has its output still, as
// PostgreSQL's pg_ctl does on Windows: nobody waits for that one's end.
func TestRunLeaving(t *testing.T) {
	s, err := OpenAt(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	for _, say := range []string{"it's there", "it couldn't"} {
		t.Setenv("OWN_TEST_LEAVE", say)
		start := time.Now()
		err := s.runLeaving(t.Context(), "leaving", os.Args[0], "-test.run=^TestHelperLeave$")
		if took := time.Since(start); took > 30*time.Second {
			t.Errorf("%s: it waited %s", say, took)
		}
		b, _ := os.ReadFile(s.logFile("leaving"))
		log := string(b)
		_, left, _ := strings.Cut(log[max(strings.LastIndex(log, "left "), 0):], " ")
		left, _, _ = strings.Cut(left, "\n")
		pid, _ := strconv.Atoi(strings.TrimSpace(left))
		if p, err := os.FindProcess(pid); pid == 0 || err != nil || p.Kill() != nil {
			t.Errorf("%s: it left nothing running: %s", say, log)
		}
		if say == "it's there" && err != nil || say != "it's there" && (err == nil || !strings.Contains(err.Error(), say) || strings.Contains(err.Error(), "it's there")) {
			t.Errorf("%s: %v", say, err)
		}
	}
}

func TestHelperLeave(t *testing.T) {
	say := os.Getenv("OWN_TEST_LEAVE")
	switch say {
	case "":
		return
	case "wait": // the one that's left running
		time.Sleep(time.Minute)
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperLeave$")
	cmd.Env = append(os.Environ(), "OWN_TEST_LEAVE=wait")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	fmt.Printf("left %d\n%s\n", cmd.Process.Pid, say)
	if say != "it's there" {
		os.Exit(3)
	}
	os.Exit(0)
}
