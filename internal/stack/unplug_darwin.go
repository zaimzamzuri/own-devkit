package stack

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

// ownDrive says a folder isn't on the Mac's own disk, the one with your
// home folder, but on a drive that can be taken away.
func ownDrive(dir string) bool {
	var it, yours unix.Statfs_t
	home, err := os.UserHomeDir()
	return err == nil && unix.Statfs(dir, &it) == nil && unix.Statfs(home, &yours) == nil && it.Mntonname != yours.Mntonname
}

// When a drive is pulled out, the programs that run from it lose their own
// code. Most end there and then; those written in Go (this one, Caddy,
// Mailpit) go round in circles instead, each on two or three cores, until
// the Mac restarts. So the Mac's own shell, which isn't on the drive, looks
// every three seconds whether it's still there, and ends what's left of the
// kit when it isn't. It goes by itself when nothing of the kit runs.
//
// $0 is the kit, $1 where its drive is and $2 the drive's number, $3 the
// program that asked (its process ID and when it started, as in PID files).
// A program counts as long as it, or one it started, runs: PHP's workers
// outlive the one that started them.
const driveWatch = `cd /
ours=
while [ -e "$0/portable.txt" ] || [ "$(stat -f %d "$1" 2>/dev/null)" = "$2" ]; do
	all=$3 now=
	for f in "$0"/run/*.pid; do
		n= at=
		{ read -r n; read -r at; } < "$f"
		[ -n "$at" ] && all="$all $n:$at"
	done 2>/dev/null
	for p in $all; do
		n=${p%:*}
		case " $ours " in
		*" $p "*) ;;
		*) # new: is it that one, or has another program its number by now?
			began=$(date -j -f '%a %b %d %T %Y' "$(LC_ALL=C ps -o lstart= -p "$n")" +%s 2>/dev/null) || continue
			off=$((began - ${p#*:} / 1000))
			[ "${off#-}" -le 3 ] || continue ;;
		esac
		{ kill -0 "$n" || kill -0 "-$n"; } 2>/dev/null && now="$now $p"
	done
	[ -n "$now" ] || exit 0
	ours=$now
	sleep 3
done
for p in $ours; do
	kill -9 "-${p%:*}" 2>/dev/null
	kill -9 "${p%:*}" 2>/dev/null
done
ps -axo pid=,command= | while read -r n what; do
	case $what in "$0"/*) kill -9 "$n" ;; esac
done
`

func watcher(kit, drive, number, me string) *exec.Cmd {
	cmd := exec.Command("/bin/sh", "-c", driveWatch, kit, drive, number, me)
	cmd.Dir, cmd.Env = "/", []string{"PATH=/usr/bin:/bin:/usr/sbin:/sbin", "LC_ALL=en_US.UTF-8"}
	hide(cmd)
	return cmd
}

// WatchDrive has it look after this program too (the window's).
func (s *Stack) WatchDrive() { s.watchDrive(true) }

// watchDrive starts that, for a kit on a drive: for this program itself, or
// for what it has just started, unless one looks already.
func (s *Stack) watchDrive(itself bool) {
	if !s.OnDrive {
		return
	}
	file, me := filepath.Join(s.Root, "run", "watch"), ""
	if itself {
		me = strings.Replace(pidText(os.Getpid()), "\n", ":", 1)
	} else if livePID(file) != 0 {
		return
	}
	var fs unix.Statfs_t
	var st unix.Stat_t
	if unix.Statfs(s.Root, &fs) != nil {
		return
	}
	drive := unix.ByteSliceToString(fs.Mntonname[:])
	if unix.Stat(drive, &st) != nil {
		return
	}
	if cmd := watcher(s.Root, drive, fmt.Sprint(st.Dev), me); cmd.Start() == nil {
		os.WriteFile(file, []byte(pidText(cmd.Process.Pid)), 0o644)
		detach(cmd)
	}
}
