package catalog

import (
	"regexp"
	"testing"
)

// The CA list for PHP is pinned by its dated copy on curl.se, which never
// changes. cacert.pem itself is replaced by every new list, so its pinned
// SHA-256 stopped matching and PHP was installed without one.
func TestCACertIsADatedCopy(t *testing.T) {
	ca := All().CACert
	if ca == nil {
		t.Fatal("no CA list in the catalog")
	}
	if !regexp.MustCompile(`^https://curl\.se/ca/cacert-\d{4}-\d{2}-\d{2}\.pem$`).MatchString(ca.URL) {
		t.Errorf("the CA list's address can change under its SHA-256: %s", ca.URL)
	}
	if len(ca.SHA256) != 64 || ca.File != "cacert.pem" {
		t.Errorf("CA list: %+v", *ca)
	}
}
