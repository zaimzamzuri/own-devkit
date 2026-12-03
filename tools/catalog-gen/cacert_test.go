package main

import "testing"

func TestNewestCACert(t *testing.T) {
	page := `<a href="/ca/cacert-2026-09-25.pem">x</a> <a href="/ca/cacert-2026-12-03.pem">y</a> cacert-2026-11-05.pem cacert.pem`
	if got := newestCACert(page); got != "2026-12-03" {
		t.Errorf("newest = %q", got)
	}
	if got := newestCACert("cacert.pem only"); got != "" {
		t.Errorf("no dated list: %q", got)
	}
}
