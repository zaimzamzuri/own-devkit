package stack

import (
	"strings"
	"syscall"
	"testing"
	"time"
)

// The moment running doesn't see programs any more, their ports are free.
func TestRunning(t *testing.T) {
	for i := 0; i < 8; i++ {
		pid, ports := listeners(t)
		if !running(pid) || !running(-pid) {
			t.Fatal("it isn't seen")
		}
		syscall.Kill(-pid, syscall.SIGTERM)
		for end := time.Now().Add(20 * time.Second); running(-pid); {
			if time.Now().After(end) {
				t.Fatal("it's still there")
			}
		}
		allFree(t, i, ports)
	}
}

func TestNetworkHint(t *testing.T) {
	for said, want := range map[string]bool{
		"ssh: connect to host 192.168.1.9 port 22: No route to host": true,
		"dial tcp 192.168.1.9:8443: connect: no route to host":       true,
		"dial tcp 192.168.1.9:8443: connect: connection refused":     false,
		"git@git.example.com: Permission denied (publickey)":         false,
	} {
		if got := strings.Contains(NetworkHint(said), "Local Network"); got != want {
			t.Errorf("%s: %v", said, got)
		}
	}
}
