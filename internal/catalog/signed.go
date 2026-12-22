package catalog

// Newer tool versions between OWN DevKit's own releases. Each day a
// workflow on GitHub makes the tool list again (tools/catalog-gen, each
// build pinned to its SHA-256) and signs it with a key that only the
// workflow holds; OWN DevKit fetches it, checks the signature against the
// public key built in here, and takes from it only what it can use: newer
// versions of the tools it already knows, in formats it can unpack. A list
// that isn't newer than the one in use is refused, so an old list can't be
// played back to pin old versions. Downloads still go through each build's
// SHA-256, as always.

import (
	"crypto/ed25519"
	"crypto/x509"
	_ "embed"
	"encoding/json"
	"encoding/pem"
	"errors"
	"regexp"
	"strings"
	"time"
)

// catalog-key.pem is the public half of the key the tool list is signed
// with; the private half is only in the repository's CATALOG_SIGNING_KEY
// secret (tools/catalog-key.sh makes the pair).
//
//go:embed catalog-key.pem
var keyPEM []byte

// publicKey is nil when no key is built in: then no signed list is taken.
var publicKey = parseKey(keyPEM)

func parseKey(b []byte) ed25519.PublicKey {
	block, _ := pem.Decode(b)
	if block == nil {
		return nil
	}
	k, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil
	}
	if pk, ok := k.(ed25519.PublicKey); ok {
		return pk
	}
	return nil
}

// Signing says whether this OWN DevKit can take signed tool lists.
func Signing() bool { return publicKey != nil }

// Formats are the kinds of download OWN DevKit can unpack (stack's
// installBuild): a build in any other is left out of a signed list.
var Formats = map[string]bool{"zip": true, "7z": true, "tar.xz": true, "tar.gz": true, "bz2": true, "file": true}

// Verify checks a tool list's signature (64 raw bytes, Ed25519, over the
// file exactly as published).
func Verify(data, sig []byte) error {
	if publicKey == nil {
		return errors.New("this OWN DevKit has no key to check tool lists with")
	}
	if len(sig) != ed25519.SignatureSize || !ed25519.Verify(publicKey, data, sig) {
		return errors.New("the tool list's signature doesn't check out")
	}
	return nil
}

// generatedAt reads a list's date: a day (2026-12-01, as older lists have)
// or a moment (2026-12-01T03:17:00Z).
func generatedAt(s string) (time.Time, bool) {
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.UTC(), true
	}
	if t, err := time.Parse("2006-01-02", s); err == nil {
		return t.UTC(), true
	}
	return time.Time{}, false
}

var hex64 = regexp.MustCompile(`^[0-9a-f]{64}$`)

// Usable says whether this OWN DevKit can install a build from a signed
// list: a format it unpacks, an https download, a SHA-256 to check it by.
func Usable(b Build) bool {
	if !Formats[b.Format] || b.Version == "" || !hex64.MatchString(b.SHA256) || !strings.HasPrefix(b.URL, "https://") {
		return false
	}
	for _, m := range b.Mirrors {
		if !strings.HasPrefix(m, "https://") {
			return false
		}
	}
	return b.Format != "file" && b.Format != "bz2" || (b.File != "" && !strings.ContainsAny(b.File, `/\:`))
}

// Merge is base with each known tool's versions from a signed list, where
// it has usable ones; everything else about a tool (how it's set up, run
// and shown) stays as this OWN DevKit knows it. Tools only the signed list
// has are left out: this OWN DevKit wouldn't know how to set them up.
func Merge(base, signed Catalog) Catalog {
	out := base
	out.Generated = signed.Generated
	newer := map[string][]Build{}
	for _, t := range signed.Tools {
		var vs []Build
		for _, b := range t.Versions {
			if Usable(b) {
				vs = append(vs, b)
			}
		}
		if len(vs) > 0 {
			newer[t.Name] = vs
		}
	}
	out.Tools = make([]Tool, len(base.Tools))
	for i, t := range base.Tools {
		if vs, ok := newer[t.Name]; ok {
			t.Versions = vs
		}
		out.Tools[i] = t
	}
	if c := signed.CACert; c != nil && c.Format == "file" && Usable(*c) {
		cc := *c
		out.CACert = &cc
	}
	return out
}

// ErrNotNewer means a signed list is no newer than the one in use.
var ErrNotNewer = errors.New("the tool list isn't newer than the one in use")

// Accept checks a signed tool list and, when it's newer than the one in
// use, puts its versions into use. A list that isn't newer is refused
// (ErrNotNewer), even with a good signature: that stops an old list being
// played back to pin old versions.
func Accept(data, sig []byte) error {
	if err := Verify(data, sig); err != nil {
		return err
	}
	var signed Catalog
	if err := json.Unmarshal(data, &signed); err != nil {
		return errors.New("the tool list can't be read: " + err.Error())
	}
	if signed.Platform != builtin.Platform {
		return errors.New("the tool list is for another system")
	}
	at, ok := generatedAt(signed.Generated)
	if !ok {
		return errors.New("the tool list has no date")
	}
	now, _ := generatedAt(All().Generated)
	if !at.After(now) {
		return ErrNotNewer
	}
	if at.After(time.Now().Add(48 * time.Hour)) {
		return errors.New("the tool list is dated in the future")
	}
	c := Merge(builtin, signed)
	cur.Store(&c)
	return nil
}

// Updated says whether the catalog in use came from a signed tool list.
func Updated() bool { return All().Generated != builtin.Generated }
