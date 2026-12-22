package stack

// The Mac user's trusted certificates: the authority goes in their login
// keychain, trusted for websites. The Mac asks them for their password or
// fingerprint, for adding it as for taking it out.

import (
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const userRoots = "login.keychain-db"

var (
	trustMu    sync.Mutex
	trustKnown = map[[32]byte]struct {
		yes bool
		at  time.Time
	}{}
)

// certFile writes a certificate where `security` can read it.
func certFile(der []byte) (path string, done func(), err error) {
	dir, err := os.MkdirTemp("", "own-devkit-")
	if err != nil {
		return "", nil, err
	}
	path = filepath.Join(dir, "authority.pem")
	err = os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600)
	return path, func() { os.RemoveAll(dir) }, err
}

func security(wait time.Duration, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/usr/bin/security", args...).CombinedOutput()
	return string(bytes.TrimSpace(out)), err
}

// rootTrusted says whether this Mac user trusts the authority. The window
// asks often, so the answer is kept for a few seconds.
func rootTrusted(der []byte, _ string) bool {
	key := sha256.Sum256(der)
	trustMu.Lock()
	defer trustMu.Unlock()
	if k, ok := trustKnown[key]; ok && time.Since(k.at) < 20*time.Second {
		return k.yes
	}
	path, done, err := certFile(der)
	if err != nil {
		return false
	}
	defer done()
	// -l: it's an authority's own certificate; -L: ask nobody online
	_, err = security(5*time.Second, "verify-cert", "-q", "-L", "-l", "-p", "basic", "-c", path)
	k := trustKnown[key]
	k.yes, k.at = err == nil, time.Now()
	trustKnown[key] = k
	return k.yes
}

func trustRoot(der []byte, keychain string) error {
	if len(der) == 0 {
		return errors.New("no certificate")
	}
	path, done, err := certFile(der)
	if err != nil {
		return err
	}
	defer done()
	defer forgetTrust(der)
	out, err := security(5*time.Minute, "add-trusted-cert", "-r", "trustRoot", "-p", "ssl", "-p", "basic", "-k", keychainFile(keychain), path)
	return trustAnswer(out, err, "not trusted: the Mac's question was cancelled")
}

func untrustRoot(der []byte, keychain string) error {
	path, done, err := certFile(der)
	if err != nil {
		return err
	}
	defer done()
	defer forgetTrust(der)
	if !rootTrusted(der, keychain) {
		return nil
	}
	out, err := security(5*time.Minute, "remove-trusted-cert", path)
	if err := trustAnswer(out, err, "still trusted: the Mac's question was cancelled"); err != nil {
		return err
	}
	sum := sha1.Sum(der) // (how `security` finds a certificate)
	security(30*time.Second, "delete-certificate", "-Z", strings.ToUpper(hex.EncodeToString(sum[:])), keychainFile(keychain))
	return nil
}

func forgetTrust(der []byte) {
	trustMu.Lock()
	delete(trustKnown, sha256.Sum256(der))
	trustMu.Unlock()
}

func keychainFile(name string) string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "Keychains", name)
}

func trustAnswer(out string, err error, cancelled string) error {
	if err == nil {
		return nil
	}
	low := strings.ToLower(out)
	switch {
	case strings.Contains(low, "canceled") || strings.Contains(low, "cancelled"):
		return errors.New(cancelled)
	case strings.Contains(low, "no user interaction"):
		return errors.New("the Mac has to ask you, on its own screen: do this from OWN DevKit's window there")
	}
	return errors.New("the Mac's keychain said: " + lastLines(out, 1))
}
