package stack

import (
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

// ownDrive says a folder is on a drive that can be unplugged: a USB stick
// or disk, or a memory card.
func ownDrive(dir string) bool {
	drive, err := windows.UTF16PtrFromString(`\\.\` + filepath.VolumeName(dir))
	if err != nil {
		return false
	}
	h, err := windows.CreateFile(drive, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return false // a network drive, say
	}
	defer windows.CloseHandle(h)
	const queryProperty = 0x2d1400 // IOCTL_STORAGE_QUERY_PROPERTY
	var ask [12]byte               // STORAGE_PROPERTY_QUERY: the device's descriptor
	var said [1024]byte            // STORAGE_DEVICE_DESCRIPTOR
	var n uint32
	if windows.DeviceIoControl(h, queryProperty, &ask[0], uint32(len(ask)), &said[0], uint32(len(said)), &n, nil) != nil || n < 32 {
		return false
	}
	switch *(*uint32)(unsafe.Pointer(&said[28])) { // its BusType
	case 4, 7, 12, 13, 15: // FireWire, USB, SD, MMC, a virtual disk that was opened
		return true
	}
	return said[10] != 0 // RemovableMedia
}

// watchDrive is for the Mac: on Windows, programs end when their drive goes.
func (s *Stack) watchDrive(bool) {}
