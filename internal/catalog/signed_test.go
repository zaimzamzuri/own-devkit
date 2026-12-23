package catalog

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

// withKey signs with a key of the test's own, and puts the built-in
// catalog back in use afterwards.
func withKey(t *testing.T) func(Catalog) ([]byte, []byte) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	old := publicKey
	publicKey = pub
	t.Cleanup(func() {
		publicKey = old
		c := builtin
		cur.Store(&c)
	})
	return func(c Catalog) ([]byte, []byte) {
		b, _ := json.Marshal(c)
		return b, ed25519.Sign(priv, b)
	}
}

const sum = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

// later is a moment after the built-in list was made.
func later(d time.Duration) time.Time {
	at, ok := generatedAt(builtin.Generated)
	if !ok {
		panic("the built-in list has no date")
	}
	return at.Add(d)
}

// newerList is the built-in catalog as made at when, with a newer PHP.
func newerList(when time.Time) Catalog {
	c := builtin
	c.Generated = when.UTC().Format(time.RFC3339)
	c.Tools = append([]Tool(nil), builtin.Tools...)
	for i, tl := range c.Tools {
		if tl.Name == "php" {
			tl.Versions = append([]Build{{Version: "8.4.99", Line: "8.4", URL: "https://windows.php.net/downloads/releases/php-8.4.99-nts-Win32-vs17-x64.zip", SHA256: sum, Format: "zip"}}, tl.Versions...)
			c.Tools[i] = tl
		}
	}
	return c
}

func phpHas(v string) bool {
	t, _ := Get("php")
	for _, b := range t.Versions {
		if b.Version == v {
			return true
		}
	}
	return false
}

func TestSignedListAccepted(t *testing.T) {
	sign := withKey(t)
	data, sig := sign(newerList(later(2 * time.Hour)))
	if err := Accept(data, sig); err != nil {
		t.Fatal(err)
	}
	if !phpHas("8.4.99") || !Updated() {
		t.Fatal("the newer PHP isn't in use")
	}
	if All().Generated == builtin.Generated {
		t.Fatal("the list's date wasn't taken")
	}
}

func TestTamperedListRefused(t *testing.T) {
	sign := withKey(t)
	data, sig := sign(newerList(later(2 * time.Hour)))
	bad := []byte(strings.Replace(string(data), sum, strings.Repeat("f", 64), 1))
	if err := Accept(bad, sig); err == nil {
		t.Fatal("a changed list was accepted")
	}
	short := sig[:10]
	if err := Accept(data, short); err == nil {
		t.Fatal("a cut signature was accepted")
	}
	// signed with another key
	_, other, _ := ed25519.GenerateKey(rand.Reader)
	if err := Accept(data, ed25519.Sign(other, data)); err == nil {
		t.Fatal("a list signed with another key was accepted")
	}
	if phpHas("8.4.99") {
		t.Fatal("a refused list changed what's in use")
	}
}

// Windows' list and the Mac's are signed with the same key: each system
// takes only its own.
func TestOtherSystemsListRefused(t *testing.T) {
	sign := withKey(t)
	other := newerList(later(2 * time.Hour))
	other.Platform += "-other"
	if err := Accept(sign(other)); err == nil || !strings.Contains(err.Error(), "another system") {
		t.Fatalf("a list for another system: %v", err)
	}
	if phpHas("8.4.99") {
		t.Fatal("a refused list changed what's in use")
	}
}

// Every list here names its system, and says so in its own file.
func TestListsNameTheirSystem(t *testing.T) {
	for file, want := range map[string]string{"catalog.json": "", "catalog-mac.json": "mac-arm64"} {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var c Catalog
		if err := json.Unmarshal(b, &c); err != nil {
			t.Fatal(err)
		}
		if c.Platform != want {
			t.Errorf("%s is for %q", file, c.Platform)
		}
		for _, tl := range c.Tools {
			if len(tl.Versions) == 0 {
				t.Errorf("%s: %s has no versions", file, tl.Name)
			}
			for _, v := range tl.Versions {
				if !Usable(v) {
					t.Errorf("%s: %s %s can't be installed from this list", file, tl.Name, v.Version)
				}
			}
		}
	}
}

// The Mac's PHP and MariaDB are made by this project's own workflows: a
// stand-in from a try must never be released in their place.
func TestMacBuildsAreReal(t *testing.T) {
	b, err := os.ReadFile("catalog-mac.json")
	if err != nil {
		t.Fatal(err)
	}
	var c Catalog
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, tool := range c.Tools {
		for _, v := range tool.Versions {
			if !strings.Contains(v.URL, "/own-devkit/releases/download/") {
				continue
			}
			seen++
			if v.Size < 30<<20 || !strings.Contains(v.URL, "/"+tool.Name+"-"+v.Version+"-b") || strings.HasSuffix(v.Version, ".0-b0") || strings.Contains(v.URL, "-b0-") {
				t.Errorf("%s %s isn't a real build: %d bytes at %s", tool.Title, v.Version, v.Size, v.URL)
			}
		}
	}
	if seen < 6 {
		t.Errorf("only %d of our own builds are in the Mac's list", seen)
	}
}

func TestRollbackRefused(t *testing.T) {
	sign := withKey(t)
	newer, newerSig := sign(newerList(later(2 * time.Hour)))
	older, olderSig := sign(newerList(later(time.Hour)))
	if err := Accept(newer, newerSig); err != nil {
		t.Fatal(err)
	}
	if err := Accept(older, olderSig); !errors.Is(err, ErrNotNewer) {
		t.Fatalf("an older list: %v", err)
	}
	if err := Accept(newer, newerSig); !errors.Is(err, ErrNotNewer) {
		t.Fatalf("the same list again: %v", err)
	}
	// older than the built-in list itself
	stale := newerList(time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC))
	c := builtin
	cur.Store(&c)
	d, s := sign(stale)
	if err := Accept(d, s); !errors.Is(err, ErrNotNewer) {
		t.Fatalf("a list older than the built-in one: %v", err)
	}
	future, futureSig := sign(newerList(time.Now().Add(10 * 24 * time.Hour)))
	if err := Accept(future, futureSig); err == nil {
		t.Fatal("a list dated next week was accepted")
	}
}

func TestMergeRules(t *testing.T) {
	signed := newerList(time.Now())
	signed.Tools = append(signed.Tools, Tool{Name: "brand-new", Title: "Unknown", Versions: []Build{{Version: "1", URL: "https://x/y.zip", SHA256: sum, Format: "zip"}}})
	for i, tl := range signed.Tools {
		switch tl.Name {
		case "node": // every build in a format this OWN DevKit can't unpack
			tl.Versions = []Build{{Version: "99.0.0", Line: "99", URL: "https://nodejs.org/x.msi", SHA256: sum, Format: "msi"}}
		case "go": // one usable build, one without a SHA-256, one over http
			tl.Versions = []Build{{Version: "1.99.0", Line: "1.99", URL: "https://go.dev/dl/go1.99.0.windows-amd64.zip", SHA256: sum, Format: "zip"},
				{Version: "1.98.0", Line: "1.98", URL: "https://go.dev/dl/go1.98.0.windows-amd64.zip", Format: "zip"},
				{Version: "1.97.0", Line: "1.97", URL: "http://go.dev/dl/go1.97.0.windows-amd64.zip", SHA256: sum, Format: "zip"}}
		case "composer": // a single file whose name would climb out of its folder
			tl.Versions = []Build{{Version: "9.9.9", Line: "9", URL: "https://getcomposer.org/x", SHA256: sum, Format: "file", File: `..\composer.phar`}}
		case "mariadb": // a changed description must not be taken
			tl.Description = "changed"
		}
		signed.Tools[i] = tl
	}
	m := Merge(builtin, signed)
	if len(m.Tools) != len(builtin.Tools) {
		t.Fatalf("tools: %d, want %d (an unknown tool slipped in?)", len(m.Tools), len(builtin.Tools))
	}
	byName := map[string]Tool{}
	for _, tl := range m.Tools {
		byName[tl.Name] = tl
	}
	if _, ok := byName["brand-new"]; ok {
		t.Error("an unknown tool was taken")
	}
	bi := map[string]Tool{}
	for _, tl := range builtin.Tools {
		bi[tl.Name] = tl
	}
	if len(byName["node"].Versions) != len(bi["node"].Versions) || byName["node"].Versions[0].Format == "msi" {
		t.Error("an unknown format was taken (or replaced the known versions)")
	}
	if g := byName["go"].Versions; len(g) != 1 || g[0].Version != "1.99.0" {
		t.Errorf("go: %+v", g)
	}
	if c := byName["composer"].Versions; c[0].Version == "9.9.9" {
		t.Error("a file name with a path in it was taken")
	}
	if byName["mariadb"].Description != bi["mariadb"].Description {
		t.Error("a tool's description came from the signed list")
	}
	if byName["php"].Versions[0].Version != "8.4.99" {
		t.Error("the newer PHP wasn't taken")
	}
}

func TestNoKeyNoList(t *testing.T) {
	old := publicKey
	publicKey = nil
	t.Cleanup(func() { publicKey = old })
	if err := Accept([]byte(`{}`), make([]byte, 64)); err == nil {
		t.Fatal("a list was taken with no key built in")
	}
	if parseKey([]byte("No key yet.")) != nil {
		t.Fatal("text read as a key")
	}
}
