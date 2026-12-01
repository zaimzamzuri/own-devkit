//go:build windows

package stack

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"testing"
	"time"

	"golang.org/x/sys/windows/registry"
)

// Trusting works on a store of its own: adding to the real "ROOT" makes
// Windows ask the person, and isn't for a test to do.
func TestTrustRoot(t *testing.T) {
	const store = "OWNDevKitTest"
	defer func() { // the store's key, its subkeys first
		base := `Software\Microsoft\SystemCertificates\` + store
		if k, err := registry.OpenKey(registry.CURRENT_USER, base, registry.ENUMERATE_SUB_KEYS); err == nil {
			subs, _ := k.ReadSubKeyNames(-1)
			k.Close()
			for _, sub := range subs {
				registry.DeleteKey(registry.CURRENT_USER, base+`\`+sub)
			}
		}
		registry.DeleteKey(registry.CURRENT_USER, base)
	}()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "OWN DevKit test root"}, NotBefore: time.Now(), NotAfter: time.Now().Add(time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	if rootTrusted(der, store) {
		t.Fatal("trusted before it was added")
	}
	if err := trustRoot(der, store); err != nil {
		t.Fatal(err)
	}
	if !rootTrusted(der, store) {
		t.Fatal("not trusted after it was added")
	}
	if err := trustRoot(der, store); err != nil {
		t.Errorf("adding it again: %v", err)
	}
	if err := untrustRoot(der, store); err != nil {
		t.Fatal(err)
	}
	if rootTrusted(der, store) {
		t.Fatal("still trusted after it was taken out")
	}
	if err := untrustRoot(der, store); err != nil {
		t.Errorf("taking it out again: %v", err)
	}
}
