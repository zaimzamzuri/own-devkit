package stack

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
)

// A service whose port something else holds says so in plain words, and
// names no other product.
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
	want := "something else on " + thisPC + " already uses port " + strconv.Itoa(port) +
		" (another MySQL or MariaDB server, perhaps one that came with another program): stop it, or give MariaDB another port"
	if err == nil || err.Error() != want {
		t.Errorf("got  %v\nwant %s", err, want)
	}
	pg, _ := catalog.Get("postgresql")
	if got := portHolder(pg); got != "another PostgreSQL, perhaps one that came with another program" {
		t.Errorf("PostgreSQL: %s", got)
	}
}
