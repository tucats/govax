package webline

import (
	"net"
	"testing"
)

// TestPendingIPv6Network: pending logins from one IPv6 /64 network are
// counted together, so that one host can't hold every slot from many of
// its addresses (docs/SECURITY.md, finding S1-8).
func TestPendingIPv6Network(t *testing.T) {
	t.Parallel()

	s, err := New(Config{MaxPending: 10, MaxPendingPerAddress: 2})
	if err != nil {
		t.Fatal(err)
	}

	steps := []struct {
		address string
		want    bool
	}{
		{"2001:db8:1:2::1", true},
		{"2001:db8:1:2::2", true},
		{"2001:db8:1:2:ffff::3", false}, // the network's two are taken
		{"2001:db8:1:3::1", true},       // another network
		{"192.0.2.1", true},
	}

	for _, st := range steps {
		a, b := net.Pipe()
		t.Cleanup(func() { _ = a.Close(); _ = b.Close() })

		if full := s.full(st.address); full == st.want {
			t.Errorf("full(%s) = %v, want %v", st.address, full, !st.want)
		}

		if got := s.admit(a, st.address); got != st.want {
			t.Errorf("admit from %s = %v, want %v", st.address, got, st.want)
		}
	}
}
