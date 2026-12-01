package stack

// HTTPS for projects. The web server has a certificate authority of its
// own, made in the kit (data\caddy\storage\pki) the first time it starts
// with HTTPS on, and it signs a certificate for each NAME.localhost.
// Browsers trust those once this Windows user trusts the authority, which
// Windows asks them to confirm. The authority's key never leaves the kit.

import (
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// HTTPSPort is where projects answer over HTTPS, or 0 when that's off.
func (s *Stack) HTTPSPort() int {
	set := s.Settings()
	switch {
	case !set.HTTPS:
		return 0
	case set.HTTPSPort > 0:
		return set.HTTPSPort
	}
	return 443
}

// httpsAddr is a site's HTTPS address, as the web server is told it.
func httpsAddr(host string, port int) string {
	if port == 443 {
		return "https://" + host
	}
	return fmt.Sprintf("https://%s:%d", host, port)
}

// SetHTTPS turns HTTPS for projects on or off, on a port (0 keeps it).
func (s *Stack) SetHTTPS(on bool, port int) error {
	if port != 0 && (port < 443 || port > 65535) {
		return errors.New("pick a port from 443 to 65535 (8443 if something else has 443)")
	}
	if port != 0 && port == s.Settings().WebPort {
		return errors.New("that's the port for plain http: pick another, such as 8443")
	}
	return s.Update(func(st *Settings) {
		st.HTTPS = on
		if port != 0 {
			st.HTTPSPort = port
		}
	})
}

// localCAFile is the authority's certificate, once the web server made it.
func (s *Stack) localCAFile() string {
	return filepath.Join(s.DataDir("caddy"), "storage", "pki", "authorities", "local", "root.crt")
}

// LocalCA is the authority's certificate (DER).
func (s *Stack) LocalCA() ([]byte, error) {
	b, err := os.ReadFile(s.localCAFile())
	if err != nil {
		return nil, errors.New("the web server makes its certificate authority when it first starts with HTTPS on")
	}
	p, _ := pem.Decode(b)
	if p == nil || p.Type != "CERTIFICATE" {
		return nil, errors.New("the certificate authority's file isn't a certificate")
	}
	return p.Bytes, nil
}

// LocalCAInfo is what the window shows about the authority.
type LocalCAInfo struct {
	Name        string    `json:"name"`
	Fingerprint string    `json:"fingerprint"` // SHA-256
	Until       time.Time `json:"until"`
	Trusted     bool      `json:"trusted"` // by this Windows user
}

// LocalCAState says whether there's an authority yet, and whether this
// Windows user trusts it.
func (s *Stack) LocalCAState() (LocalCAInfo, bool) {
	der, err := s.LocalCA()
	if err != nil {
		return LocalCAInfo{}, false
	}
	c, err := x509.ParseCertificate(der)
	if err != nil {
		return LocalCAInfo{}, false
	}
	sum := sha256.Sum256(der)
	return LocalCAInfo{Name: c.Subject.CommonName, Fingerprint: hex.EncodeToString(sum[:]), Until: c.NotAfter, Trusted: rootTrusted(der, userRoots)}, true
}

// waitLocalCA waits for the web server to make its authority.
func (s *Stack) waitLocalCA(d time.Duration) {
	for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
		if fileExists(s.localCAFile()) {
			return
		}
	}
}

// TrustLocalCA has this Windows user trust the authority: Windows asks
// them to confirm, and browsers that use Windows' certificates (Edge,
// Chrome) then show the padlock for every NAME.localhost.
func (s *Stack) TrustLocalCA() error {
	der, err := s.LocalCA()
	if err != nil {
		return err
	}
	return trustRoot(der, userRoots)
}

// UntrustLocalCA takes the authority out of this Windows user's trusted
// certificates (Windows asks to confirm that too).
func (s *Stack) UntrustLocalCA() error {
	der, err := s.LocalCA()
	if err != nil {
		return err
	}
	return untrustRoot(der, userRoots)
}
