package stack

import (
	"strings"
	"testing"
)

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
