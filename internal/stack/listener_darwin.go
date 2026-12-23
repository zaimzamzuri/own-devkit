package stack

import (
	"bytes"
	"context"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// netstat's lines, such as
//
//	tcp46  0  0  *.80  *.*  LISTEN  0  0  131072  131072  caddy:73049  00100 …
var netstatRe = regexp.MustCompile(`(?m)^tcp\S*\s+\d+\s+\d+\s+(\S+)\.(\d+)\s+\S+\s+LISTEN\s+(?:\d+\s+){4}\S.*?:(\d+)\s`)

// listener is the program that answers on 127.0.0.1 at a port: its name, and
// its file. Empty when macOS doesn't say.
func listener(port int) (name, more string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// everyone's programs, on newer versions of macOS
	out, _ := exec.CommandContext(ctx, "/usr/sbin/netstat", "-anv", "-p", "tcp").Output()
	pid := netstatPID(string(out), port)
	if pid == 0 { // or else this user's
		out, _ = exec.CommandContext(ctx, "/usr/sbin/lsof", "-nP", "-iTCP:"+strconv.Itoa(port), "-sTCP:LISTEN", "-Fpn").Output()
		pid = lsofPID(string(out), port)
	}
	switch pid {
	case 0:
		return "", ""
	case 1:
		return "macOS itself", ""
	}
	file := ""
	if b, err := unix.SysctlRaw("kern.procargs2", pid); err == nil && len(b) > 4 { // a number, then the file it runs
		p, _, _ := bytes.Cut(b[4:], []byte{0})
		file = string(p)
	}
	if !filepath.IsAbs(file) { // another user's, perhaps
		out, _ = exec.CommandContext(ctx, "/bin/ps", "-p", strconv.Itoa(pid), "-o", "comm=").Output()
		file = strings.TrimSpace(string(out))
	}
	if file == "" {
		return "", ""
	}
	if app, _, ok := strings.Cut(file, ".app/"); ok {
		return filepath.Base(app), app + ".app"
	}
	if !filepath.IsAbs(file) { // as it was started: ./caddy
		return filepath.Base(file), ""
	}
	return filepath.Base(file), file
}

// answers ranks an address by whether 127.0.0.1 reaches it, and how directly.
func answers(address string) int {
	switch address {
	case "127.0.0.1":
		return 2
	case "*":
		return 1
	}
	return 0
}

func netstatPID(out string, port int) (pid int) {
	best := 0
	for _, m := range netstatRe.FindAllStringSubmatch(out, -1) {
		if r := answers(m[1]); m[2] == strconv.Itoa(port) && r > best {
			best = r
			pid, _ = strconv.Atoi(m[3])
		}
	}
	return pid
}

// lsofPID reads lsof -Fpn: a line pPID, then a line nADDRESS:PORT for each of its sockets.
func lsofPID(out string, port int) (pid int) {
	best, now := 0, 0
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, "p") {
			now, _ = strconv.Atoi(l[1:])
		} else if a, ok := strings.CutSuffix(l, ":"+strconv.Itoa(port)); ok && strings.HasPrefix(a, "n") {
			if r := answers(a[1:]); r > best {
				best, pid = r, now
			}
		}
	}
	return pid
}
