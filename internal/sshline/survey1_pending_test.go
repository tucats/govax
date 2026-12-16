package sshline

import (
	"net"
	"testing"
)

// addrConn is a connection whose remote address a test chooses.
type addrConn struct {
	net.Conn
	remote net.Addr
}

func (c addrConn) RemoteAddr() net.Addr { return c.remote }

// TestPendingIPv6Network: pending logins from one IPv6 /64 network are
// counted together (docs/SECURITY.md, finding S1-8).
func TestPendingIPv6Network(t *testing.T) {
	t.Parallel()

	s := &Server{cfg: Config{MaxPending: 10, MaxPendingPerAddress: 2}, pending: map[net.Conn]string{}, perAddress: map[string]int{}}

	steps := []struct {
		address string
		want    bool
	}{
		{"[2001:db8:1:2::1]:50000", true},
		{"[2001:db8:1:2::2]:50001", true},
		{"[2001:db8:1:2:ffff::3]:50002", false},
		{"[2001:db8:1:3::1]:50003", true},
		{"192.0.2.1:50004", true},
	}

	for _, st := range steps {
		a, b := net.Pipe()
		t.Cleanup(func() { _ = a.Close(); _ = b.Close() })

		addr, err := net.ResolveTCPAddr("tcp", st.address)
		if err != nil {
			t.Fatal(err)
		}

		if got := s.admit(addrConn{Conn: a, remote: addr}); got != st.want {
			t.Errorf("admit from %s = %v, want %v", st.address, got, st.want)
		}
	}
}
