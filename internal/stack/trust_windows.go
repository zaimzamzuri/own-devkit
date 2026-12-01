//go:build windows

package stack

// The Windows user's trusted root certificates. Adding one to (or taking
// one out of) "ROOT" makes Windows ask the person to confirm; the dialog is
// brought to the front, since it belongs to no window of its own.

import (
	"bytes"
	"errors"
	"os"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// userRoots is this Windows user's trusted root certificates.
const userRoots = "ROOT"

func openStore(name string) (windows.Handle, error) {
	n, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return 0, err
	}
	return windows.CertOpenStore(windows.CERT_STORE_PROV_SYSTEM, 0, 0, windows.CERT_SYSTEM_STORE_CURRENT_USER, uintptr(unsafe.Pointer(n)))
}

// findCert is der's certificate in a store, or nil (free it when not nil).
func findCert(store windows.Handle, der []byte) *windows.CertContext {
	var prev *windows.CertContext
	for {
		c, err := windows.CertEnumCertificatesInStore(store, prev)
		if err != nil || c == nil {
			return nil
		}
		if int(c.Length) == len(der) && bytes.Equal(unsafe.Slice(c.EncodedCert, c.Length), der) {
			return c
		}
		prev = c
	}
}

func rootTrusted(der []byte, storeName string) bool {
	store, err := openStore(storeName)
	if err != nil {
		return false
	}
	defer windows.CertCloseStore(store, 0)
	c := findCert(store, der)
	if c == nil {
		return false
	}
	windows.CertFreeCertificateContext(c)
	return true
}

func trustRoot(der []byte, storeName string) error {
	if len(der) == 0 {
		return errors.New("no certificate")
	}
	store, err := openStore(storeName)
	if err != nil {
		return err
	}
	defer windows.CertCloseStore(store, 0)
	c, err := windows.CertCreateCertificateContext(windows.X509_ASN_ENCODING|windows.PKCS_7_ASN_ENCODING, &der[0], uint32(len(der)))
	if err != nil {
		return err
	}
	defer windows.CertFreeCertificateContext(c)
	done := raiseDialog()
	err = windows.CertAddCertificateContextToStore(store, c, windows.CERT_STORE_ADD_REPLACE_EXISTING, nil)
	close(done)
	if errors.Is(err, windows.ERROR_CANCELLED) {
		return errors.New("not trusted: Windows' question was answered No")
	}
	return err
}

func untrustRoot(der []byte, storeName string) error {
	store, err := openStore(storeName)
	if err != nil {
		return err
	}
	defer windows.CertCloseStore(store, 0)
	c := findCert(store, der)
	if c == nil {
		return nil // not there
	}
	done := raiseDialog()
	err = windows.CertDeleteCertificateFromStore(c) // frees c
	close(done)
	if errors.Is(err, windows.ERROR_CANCELLED) {
		return errors.New("still trusted: Windows' question was answered No")
	}
	return err
}

var (
	user32dll          = windows.NewLazySystemDLL("user32.dll")
	procGetClassName   = user32dll.NewProc("GetClassNameW")
	procSetForeground  = user32dll.NewProc("SetForegroundWindow")
	dialogMu           sync.Mutex
	dialogFound        windows.HWND
	enumDialogCallback = windows.NewCallback(func(h windows.HWND, _ uintptr) uintptr {
		var pid uint32
		windows.GetWindowThreadProcessId(h, &pid)
		if pid != uint32(os.Getpid()) || !windows.IsWindowVisible(h) {
			return 1
		}
		var name [32]uint16
		procGetClassName.Call(uintptr(h), uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)))
		if windows.UTF16ToString(name[:]) == "#32770" { // a dialog box
			dialogFound = h
			return 0
		}
		return 1
	})
)

// raiseDialog brings Windows' confirmation to the front when it shows,
// until done is closed.
func raiseDialog() chan struct{} {
	done := make(chan struct{})
	go func() {
		for i := 0; i < 100; i++ {
			select {
			case <-done:
				return
			case <-time.After(100 * time.Millisecond):
			}
			dialogMu.Lock()
			dialogFound = 0
			windows.EnumWindows(enumDialogCallback, nil)
			h := dialogFound
			dialogMu.Unlock()
			if h != 0 {
				procSetForeground.Call(uintptr(h))
				return
			}
		}
	}()
	return done
}
