package stack

import "testing"

func TestWhoListens(t *testing.T) {
	netstat := `Active Internet connections (including servers)
Proto Recv-Q Send-Q  Local Address          Foreign Address        (state)          rxbytes      txbytes  rhiwat  shiwat          process:pid    state  options           gencnt    flags   flags1 usecnt rtncnt fltrs
tcp4       0      0  192.168.0.3.55555      192.168.0.9.80         ESTABLISHED          10           10  131072  131072        My Browser:77     00100 00000006 00000000001b4191 00000000 00000800      1      0 000000
tcp46      0      0  *.80                   *.*                    LISTEN                 0            0  131072  131072            caddy:73049  00100 00000206 00000000001b40b7 00000000 00000800      1      0 000000
tcp4       0      0  *.8080                 *.*                    LISTEN                 0            0  131072  131072       Some Server:81   00100 00000206 00000000001b40b7 00000000 00000800      1      0 000000
tcp4       0      0  127.0.0.1.8080         *.*                    LISTEN                 0            0  131072  131072             node:82    00100 00000106 00000000001b40b3 00000001 00000800      1      0 000000
tcp6       0      0  ::1.8021               *.*                    LISTEN                 0            0  131072  131072          launchd:1     00180 00000006 0000000000188d11 00000000 00000800      1      0 000000
`
	for port, want := range map[int]int{80: 73049, 8080: 82, 8021: 0, 55555: 0, 81: 0} {
		if got := netstatPID(netstat, port); got != want {
			t.Errorf("netstat, port %d: %d, not %d", port, got, want)
		}
	}
	// as macOS 14 and older write it: no names, so lsof is asked
	if got := netstatPID("tcp4       0      0  *.80                   *.*                    LISTEN      131072 131072  73049      0 0x0100 0x00000006\n", 80); got != 0 {
		t.Errorf("an older netstat: %d", got)
	}
	lsof := "p81\nf5\nn*:8080\np82\nf9\nn127.0.0.1:8080\nf10\nn[::1]:8080\np83\nf9\nn*:18080\n"
	if got := lsofPID(lsof, 8080); got != 82 {
		t.Errorf("lsof: %d, not 82", got)
	}
	if got := lsofPID("", 8080); got != 0 {
		t.Errorf("lsof, nothing: %d", got)
	}
}
