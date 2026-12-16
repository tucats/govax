package breakin

import "testing"

// TestSourceAddress: an IPv6 address is counted as its /64, an IPv4
// address (mapped or not) as itself, and what isn't an address as it is.
func TestSourceAddress(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"192.0.2.7":            "192.0.2.7",
		"::ffff:192.0.2.7":     "192.0.2.7",
		"2001:db8:1:2:3:4:5:6": "2001:db8:1:2::",
		"2001:db8:1:2:ffff::1": "2001:db8:1:2::",
		"[2001:db8:1:3::9]":    "2001:db8:1:3::",
		"fe80::1%en0":          "fe80::",
		"::1":                  "::",
		"_OPA0:":               "_OPA0:",
		"":                     "",
	}

	for in, want := range cases {
		if got := SourceAddress(in); got != want {
			t.Errorf("SourceAddress(%q) = %q, want %q", in, got, want)
		}
	}
}
