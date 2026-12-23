package stack

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zaimzamzuri/own-devkit/internal/catalog"
)

// waiting is a program that runs until it's ended: this test's own.
func waiting(t *testing.T, prog string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command(prog, "-test.run=^TestHelperWait$")
	cmd.Env = append(os.Environ(), "OWN_TEST_WAIT=1")
	hide(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	return cmd
}

func TestHelperWait(t *testing.T) {
	if os.Getenv("OWN_TEST_WAIT") != "" {
		time.Sleep(time.Minute)
	}
}

// Numbers are given out again, after a restart of the computer say: a PID
// file's is only taken for the program it's about.
func TestLivePID(t *testing.T) {
	s, err := OpenAt(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	cmd := waiting(t, os.Args[0])
	pid := cmd.Process.Pid
	if err := s.keepPID("caddy", pid); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(s.Root, "run", "caddy.pid")
	if got := livePID(file); got != pid {
		t.Errorf("the program just started, %d, is %d by its file:\n%s", pid, got, readFile(file))
	}
	began := startedAt(pid)
	tells := !began.IsZero() // (Linux, where only the tests run, doesn't say)
	if since := time.Since(began); tells && (since < 0 || since > time.Minute) {
		t.Errorf("it started %s ago", since)
	}
	n, now, hour := strconv.Itoa(pid), time.Now(), time.Hour
	for _, c := range []struct {
		what, text string
		written    time.Time
		live       bool
	}{
		{"another one had the number", n + "\n" + strconv.FormatInt(now.Add(-hour).UnixMilli(), 10), now, false},
		{"v0.21.1's file, right after the start", n, now, true},
		{"v0.21.1's file, from before a restart", n, now.Add(-hour), false},
		{"PostgreSQL's own", fmt.Sprintf("%d\n/kit/data\n%d\n5432\n\n127.0.0.1\n", pid, now.Unix()), now, true},
		{"PostgreSQL's own, from before a restart", fmt.Sprintf("%d\n/kit/data\n%d\n5432\n\n127.0.0.1\n", pid, now.Add(-hour).Unix()), now, false},
		{"PostgreSQL's own, on Windows", fmt.Sprintf("%d\r\nD:/kit/data\r\n%d\r\n", pid, now.Unix()), now, true},
		{"no such program", "0", now, false},
		{"not a number", "caddy", now, false},
		{"empty", "", now, false},
	} {
		os.WriteFile(file, []byte(c.text), 0o644)
		os.Chtimes(file, c.written, c.written)
		if got := livePID(file) != 0; got != c.live && (tells || c.live || !strings.HasPrefix(c.text, n)) {
			t.Errorf("%s: alive is %v", c.what, got)
		}
	}
	if livePID(filepath.Join(s.Root, "run", "none.pid")) != 0 {
		t.Error("no file, yet a program")
	}

	// Stop never ends what isn't the kit's
	ended := make(chan struct{})
	go func() { cmd.Wait(); close(ended) }()
	if tells {
		os.WriteFile(file, []byte(n+"\n1"), 0o644)
		s.stopPIDs("caddy")
		select {
		case <-ended:
			t.Fatal("another program was ended, for its number")
		case <-time.After(300 * time.Millisecond):
		}
		if fileExists(file) {
			t.Error("the old PID file is still there")
		}
	}
	s.keepPID("tunnel-shop-admin", pid)
	s.stopPID("tunnel-shop") // another project's link stays
	select {
	case <-ended:
		t.Fatal("shop's link ended shop-admin's")
	case <-time.After(300 * time.Millisecond):
	}
	s.stopPID("tunnel-shop-admin")
	select {
	case <-ended:
	case <-time.After(10 * time.Second):
		t.Error("its own program wasn't ended")
	}
}

// One at a time: the next waits for the first, or gives up when asked to.
func TestAlone(t *testing.T) {
	s, err := OpenAt(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	other, _ := OpenAt(s.Root, true) // own, in a terminal
	done, err := s.alone(context.Background(), "install-php-8.4.1", nil)
	if err != nil {
		t.Fatal(err)
	}
	soon, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	told := 0
	if _, err := other.alone(soon, "install-php-8.4.1", func() { told++ }); !errors.Is(err, context.DeadlineExceeded) || told == 0 {
		t.Errorf("while the first is at it: %v, told %d times", err, told)
	}
	if d, err := other.alone(context.Background(), "install-php-8.3.1", nil); err != nil {
		t.Errorf("another version: %v", err)
	} else {
		d()
	}
	got := make(chan func())
	go func() {
		d, _ := other.alone(context.Background(), "install-php-8.4.1", nil)
		got <- d
	}()
	select {
	case <-got:
		t.Fatal("two at once")
	case <-time.After(400 * time.Millisecond):
	}
	done()
	select {
	case d := <-got:
		d()
	case <-time.After(5 * time.Second):
		t.Fatal("the next never got its turn")
	}
	if left, _ := os.ReadDir(filepath.Join(s.Root, "run")); leftOver(left, ".lock") != "" {
		t.Errorf("left behind: %s", leftOver(left, ".lock"))
	}
	// many, one after another
	var in, most, all atomic.Int32
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			k := s
			if i%2 == 1 {
				k = other
			}
			d, err := k.alone(context.Background(), "many", nil)
			if err != nil {
				t.Error(err)
				return
			}
			if n := in.Add(1); n > most.Load() {
				most.Store(n)
			}
			time.Sleep(5 * time.Millisecond)
			in.Add(-1)
			all.Add(1)
			d()
		})
	}
	wg.Wait()
	if most.Load() != 1 || all.Load() != 8 {
		t.Errorf("%d of 8 had a turn, up to %d at once", all.Load(), most.Load())
	}
}

func leftOver(entries []os.DirEntry, suffix string) string {
	var out []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), suffix) && e.Name() != "settings.lock" && e.Name() != "use.lock" && e.Name() != "services.lock" {
			out = append(out, e.Name())
		}
	}
	return strings.Join(out, " ")
}

// Two projects need the same tool at once, one through the window and one
// through own in a terminal: it's fetched once, and both have it.
func TestInstallTwiceAtOnce(t *testing.T) {
	file := strings.Repeat("a tool ", 1000)
	sum := sha256.Sum256([]byte(file))
	var asked atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		w.Write([]byte(file[:100]))
		w.(http.Flusher).Flush()
		time.Sleep(700 * time.Millisecond)
		w.Write([]byte(file[100:]))
	}))
	defer srv.Close()
	b := catalog.Build{Version: "1.0.1", Line: "1.0", URL: srv.URL + "/tool", SHA256: hex.EncodeToString(sum[:]), Size: int64(len(file)), Format: "file", File: "tool"}
	tool := catalog.Tool{Name: "sometool", Title: "Some Tool", Bin: []string{""}, Versions: []catalog.Build{b}}
	getTool = func(string) (catalog.Tool, error) { return tool, nil }
	defer func() { getTool = catalog.Get }()
	// (in a folder whose name means something to a pattern)
	root := filepath.Join(t.TempDir(), "Kits [old] & 'new'")
	window, err := OpenAt(root, true)
	if err != nil {
		t.Fatal(err)
	}
	terminal, _ := OpenAt(root, true)
	var wg sync.WaitGroup
	var steps [2]atomic.Int32
	for i, s := range []*Stack{window, terminal} {
		wg.Go(func() {
			if _, err := s.Install(context.Background(), tool, b, func(done, total int64) { steps[i].Add(1) }); err != nil {
				t.Errorf("%d: %v", i, err)
			}
		})
	}
	wg.Wait()
	if asked.Load() != 1 {
		t.Errorf("fetched %d times", asked.Load())
	}
	if steps[0].Load() == 0 || steps[1].Load() == 0 {
		t.Errorf("one showed no progress: %d and %d", steps[0].Load(), steps[1].Load())
	}
	if got := readFile(filepath.Join(window.ToolDir("sometool", "1.0.1"), "tool")); got != file {
		t.Errorf("what's in place has %d bytes", len(got))
	}
	if window.Active("sometool") != "1.0.1" || terminal.Active("sometool") != "1.0.1" {
		t.Error("it isn't in use")
	}
	for _, d := range []string{"downloads", "run"} {
		if left, _ := os.ReadDir(filepath.Join(root, d)); leftOver(left, ".lock")+leftOver(left, ".part") != "" {
			t.Errorf("left behind in %s: %v", d, left)
		}
	}
}

// own is open in a terminal while a new one comes: Windows doesn't replace a
// program that runs, so it's moved aside, and gone the next time.
func TestSetupCLIWhileItRuns(t *testing.T) {
	s, err := OpenAt(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetupCLI(os.Args[0]); err != nil {
		t.Fatal(err)
	}
	own := filepath.Join(s.Root, "bin", "own"+exeSuffix)
	cmd := waiting(t, own)
	src := filepath.Join(t.TempDir(), "own"+exeSuffix)
	os.WriteFile(src, []byte("a newer own"), 0o755)
	start := time.Now()
	if err := s.SetupCLI(src); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("it took %s", took)
	}
	if got := readFile(own); got != "a newer own" {
		t.Errorf("own is still the old one (%d bytes)", len(got))
	}
	cmd.Process.Kill()
	cmd.Wait()
	for i := 0; i < 20; i++ {
		if s.SetupCLI(src); filesIn(filepath.Join(s.Root, "bin")) == 1 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if n := filesIn(filepath.Join(s.Root, "bin")); n != 1 {
		t.Errorf("%d files in bin, not one", n)
	}
}

func filesIn(dir string) int {
	e, _ := os.ReadDir(dir)
	return len(e)
}

// Whoever comes after a program that was ended finds its ports free, also
// those of the programs it started. (On Windows that isn't so by itself.)
func TestKill(t *testing.T) {
	for i := 0; i < 8; i++ {
		pid, ports := listeners(t)
		if err := kill(pid); err != nil || alive(pid) {
			t.Error(err, alive(pid))
		}
		allFree(t, i, ports)
	}
}

// listeners starts three programs, each started by the one before it and
// listening on a port of its own.
func listeners(t *testing.T) (pid int, ports []string) {
	for range 3 {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer l.Close()
		_, p, _ := net.SplitHostPort(l.Addr().String())
		ports = append(ports, p)
		l.Close()
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperListen$")
	cmd.Env = append(os.Environ(), "OWN_TEST_LISTEN="+strings.Join(ports, ","))
	hide(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pid = cmd.Process.Pid
	detach(cmd)
	for _, p := range ports {
		for end := time.Now().Add(20 * time.Second); ; time.Sleep(10 * time.Millisecond) {
			if c, err := net.Dial("tcp", "127.0.0.1:"+p); err == nil {
				c.Close()
				break
			} else if time.Now().After(end) {
				kill(pid)
				t.Fatal("the helper didn't listen: ", err)
			}
		}
	}
	return pid, ports
}

func allFree(t *testing.T, round int, ports []string) {
	for n, p := range ports {
		l, err := net.Listen("tcp", "127.0.0.1:"+p)
		if err != nil {
			t.Errorf("round %d, program %d: %v", round, n, err)
			continue
		}
		l.Close()
	}
}

// TestHelperListen listens on the first port, and starts another for the
// rest. Those in the middle go when their parent does, as Node.js has it.
func TestHelperListen(t *testing.T) {
	ports := os.Getenv("OWN_TEST_LISTEN")
	if ports == "" {
		return
	}
	time.AfterFunc(time.Minute, func() { os.Exit(0) })
	mine, rest, more := strings.Cut(ports, ",")
	l, err := net.Listen("tcp", "127.0.0.1:"+mine)
	if err != nil {
		t.Fatal(err)
	}
	if more {
		child := exec.Command(os.Args[0], "-test.run=^TestHelperListen$")
		child.Env = append(os.Environ(), "OWN_TEST_LISTEN="+rest, "OWN_TEST_PARENT=1")
		if err := child.Start(); err != nil {
			t.Fatal(err)
		}
		if os.Getenv("OWN_TEST_PARENT") != "" {
			go func() {
				for alive(os.Getppid()) {
					time.Sleep(100 * time.Microsecond)
				}
				os.Exit(0)
			}()
		}
	}
	for {
		if c, err := l.Accept(); err == nil {
			c.Close()
		}
	}
}
