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
	"time"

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
		if runtime.GOOS == "windows" {
			more, _ = filepath.EvalSymlinks(more) // written out, not RUNNER~1
		}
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

// A frozen program has its port, though it answers nobody once its queue is
// full: a start must not take the port for free.
func TestFrozenProgram(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	port := l.Addr().(*net.TCPAddr).Port
	var queue []net.Conn // (nobody accepts these)
	defer func() {
		for _, c := range queue {
			c.Close()
		}
	}()
	for len(queue) < 5000 {
		c, err := net.DialTimeout("tcp", l.Addr().String(), 200*time.Millisecond)
		if err != nil {
			break
		}
		queue = append(queue, c)
	}
	if freeNow(port) {
		t.Errorf("free, with %d in the queue", len(queue))
	}
}

// The web server's inner ports are ones that nobody has; a shared project
// whose port another program has by now moves to the next, and says so.
func TestFreePorts(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	taken := l.Addr().(*net.TCPAddr).Port
	if freeNow(taken) || !listening(taken) {
		t.Error("a port something listens on is free")
	}
	for _, p := range freePorts(taken, 3) {
		if p <= taken || listening(p) {
			t.Error("not free:", p)
		}
	}
	s, err := OpenAt(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	s.Update(func(st *Settings) {
		st.Shares = map[string]Share{"shop": {Network: true, Port: taken}, "blog": {Public: true, Port: taken + 1}}
	})
	p := s.moveShare("shop")
	if got := s.Settings().Shares["shop"]; p == taken || p == taken+1 || got.Port != p || !got.Network || s.Settings().Shares["blog"].Port != taken+1 {
		t.Error("moved to", p, got)
	}
	if n := s.TakeNotes(); len(n) != 1 || !strings.Contains(n[0], "shop has a new shared address") || strings.Contains(n[0], "public link") {
		t.Error(n)
	}
	s.moveShare("blog")
	if n := s.TakeNotes(); len(n) != 1 || !strings.Contains(n[0], "public link again") {
		t.Error(n)
	}
}

// A program that ends as it starts is told at once, with its own last
// words, also when another one answers on its port.
func TestComesUp(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	port := l.Addr().(*net.TCPAddr).Port
	log := filepath.Join(t.TempDir(), "x.log")
	os.WriteFile(log, []byte("starting\ncould not bind: Address already in use\n"), 0o644)
	began := time.Now()
	err = comesUp(context.Background(), "Apache", port, func() bool { return false }, 10*time.Second, log)
	if err == nil || !strings.Contains(err.Error(), "Apache stopped again as it started") || !strings.Contains(err.Error(), "Address already in use") || time.Since(began) > 2*time.Second {
		t.Error(time.Since(began), err)
	}
	if err := comesUp(context.Background(), "Apache", port, func() bool { return true }, 10*time.Second, log); err != nil {
		t.Error(err)
	}
	l.Close()
	if err := comesUp(context.Background(), "Apache", port, func() bool { return true }, 300*time.Millisecond, log); err == nil || !strings.Contains(err.Error(), "isn't answering on port") {
		t.Error(err)
	}
}
