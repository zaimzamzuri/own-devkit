package stack

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
)

// A service whose port something else holds says in plain words what that is,
// or, when that can't be told, what it usually is, naming no other product.
func TestPortTakenSaysWhat(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip(err)
	}
	defer l.Close()
	port := l.Addr().(*net.TCPAddr).Port
	s, _ := OpenAt(t.TempDir(), true)
	maria, _ := catalog.Get("mariadb")
	d := s.ToolDir("mariadb", "11.8.10")
	os.MkdirAll(d, 0o755)
	os.WriteFile(filepath.Join(d, ".own-build"), []byte("11.8.10"), 0o644)
	s.Update(func(st *Settings) {
		st.Active["mariadb"] = "11.8.10"
		st.Ports["mariadb"] = port
	})
	err = s.Start(context.Background(), maria)
	// this test itself has the port: a PC and a Mac can tell
	who, more := "something else", "another MySQL or MariaDB server, perhaps one that came with another program"
	if runtime.GOOS != "linux" {
		more, _ = os.Executable()
		who = filepath.Base(more)
	}
	more = " (" + more + ")"
	if runtime.GOOS == "darwin" && !filepath.IsAbs(os.Args[0]) {
		more = "" // started as ./stack.test, a Mac knows no more than that
	}
	want := who + " on " + thisPC + " already uses port " + strconv.Itoa(port) + more + ": stop it, or give MariaDB another port"
	if err == nil || !strings.EqualFold(err.Error(), want) {
		t.Errorf("got  %v\nwant %s", err, want)
	}
	// and it offers a port that nothing has
	var taken *PortTaken
	if !errors.As(err, &taken) || taken.Tool != "mariadb" || taken.Port != port || taken.Free <= port || taken.Free > port+20 || listening(taken.Free) {
		t.Errorf("to use instead: %+v", taken)
	}
	caddy, _ := catalog.Get("caddy")
	if p := s.freePort(caddy, 80); p < 8080 || p > 8099 {
		t.Errorf("instead of 80: %d", p)
	}
	s.Update(func(st *Settings) { st.WebPort, st.HTTPS = 8443, true })
	if p := s.freePort(caddy, 443); p < 8444 || p > 8460 {
		t.Errorf("instead of 443, with the web server's own port at 8443: %d", p)
	}
	mail, _ := catalog.Get("mailpit")
	s.Update(func(st *Settings) { st.WebPort = 8026 })
	if p := s.freePort(mail, 1025); p < 1027 || p > 1040 {
		t.Errorf("instead of 1025, when the web server has the next inbox's port: %d", p)
	}
	if name, _ := listener(1); name != "" {
		t.Errorf("nothing listens on port 1, yet: %s", name)
	}
	pg, _ := catalog.Get("postgresql")
	if got := portHolder(pg); got != "another PostgreSQL, perhaps one that came with another program" {
		t.Errorf("PostgreSQL: %s", got)
	}
}
