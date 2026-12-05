package stack

import "testing"

func TestVenturiSum(t *testing.T) {
	a := "dcf371608f3f1722ad59a6bc7ee1f1e8a59e9f5154611fa9b0c2755f140a76e9"
	sums := a + "  venturi-0.7.0.zip\n" + a + " *venturi.zip\n"
	if got := venturiSum(sums); got != a {
		t.Errorf("venturiSum = %q", got)
	}
	for _, bad := range []string{"", "abc  venturi.zip\n", a + "  other.zip\n", "<html>Not Found</html>"} {
		if got := venturiSum(bad); got != "" {
			t.Errorf("venturiSum(%q) = %q", bad, got)
		}
	}
	if p := venturiPassword(); len(p) != 20 || p == venturiPassword() {
		t.Errorf("venturiPassword = %q", p)
	}
}
