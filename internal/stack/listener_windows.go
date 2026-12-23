package stack

import (
	"encoding/binary"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

var getExtendedTCPTable = windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetExtendedTcpTable")

// listener is the program that answers on 127.0.0.1 at a port: its name, and
// its file or what else there is to know. Empty when Windows doesn't say.
func listener(port int) (name, more string) {
	pid := listenerPID(port)
	switch pid {
	case 0:
		return "", ""
	case 4: // Windows itself: its HTTP.sys answers for IIS and others
		return "Windows' own web server", "IIS, or another program that uses it"
	}
	if h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid); err == nil {
		b := make([]uint16, windows.MAX_LONG_PATH)
		n := uint32(len(b))
		err = windows.QueryFullProcessImageName(h, 0, &b[0], &n)
		windows.CloseHandle(h)
		if err == nil {
			file := windows.UTF16ToString(b[:n])
			return filepath.Base(file), file
		}
	}
	// a service, or another user's: only its name
	all, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return "", ""
	}
	defer windows.CloseHandle(all)
	e := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(all, &e); err == nil; err = windows.Process32Next(all, &e) {
		if e.ProcessID == pid {
			return windows.UTF16ToString(e.ExeFile[:]), ""
		}
	}
	return "", ""
}

// listenerPID is the process that listens there: on 127.0.0.1 itself, or
// else on every address, IPv6's included.
func listenerPID(port int) uint32 {
	pid, best := uint32(0), 0
	look := func(family, size, portAt, pidAt int, rank func(row []byte) int) {
		b := tcpListeners(family)
		if len(b) < 4 {
			return
		}
		for i, n := 0, int(binary.LittleEndian.Uint32(b)); i < n && 4+(i+1)*size <= len(b); i++ {
			row := b[4+i*size:][:size]
			if int(binary.BigEndian.Uint16(row[portAt:])) != port {
				continue
			}
			if r := rank(row); r > best {
				best, pid = r, binary.LittleEndian.Uint32(row[pidAt:])
			}
		}
	}
	// MIB_TCPROW_OWNER_PID, then MIB_TCP6ROW_OWNER_PID
	look(windows.AF_INET, 24, 8, 20, func(row []byte) int {
		switch [4]byte(row[4:8]) {
		case [4]byte{127, 0, 0, 1}:
			return 3
		case [4]byte{}:
			return 2
		}
		return 0
	})
	look(windows.AF_INET6, 56, 20, 52, func(row []byte) int {
		if [16]byte(row[:16]) == [16]byte{} {
			return 1
		}
		return 0
	})
	return pid
}

func tcpListeners(family int) []byte {
	const listeners = 3 // TCP_TABLE_OWNER_PID_LISTENER
	size := uint32(16 << 10)
	for range 5 { // it can grow between two calls
		b := make([]byte, size)
		r, _, _ := getExtendedTCPTable.Call(uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&size)), 0, uintptr(family), listeners, 0)
		if r == 0 {
			return b
		}
		if windows.Errno(r) != windows.ERROR_INSUFFICIENT_BUFFER {
			break
		}
	}
	return nil
}
