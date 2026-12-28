package webline

import (
	"bufio"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tucats/govax/internal/websocket"
)

// docs/SECURITY.md's sixth survey: the probes of its findings that are
// the web listener's to hold.

// held opens a connection to addr and says nothing on it: a connection
// that holds one of the server's file descriptors.
func held(t *testing.T, addr string) net.Conn {
	t.Helper()

	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = conn.Close() })

	return conn
}

// refused reports whether the server closed conn without a word within
// wait: a read ends, where a connection the server took would wait for
// the client's request.
func refused(conn net.Conn, wait time.Duration) bool {
	_ = conn.SetReadDeadline(time.Now().Add(wait))

	_, err := conn.Read(make([]byte, 1))

	// A deadline passed is a connection the server is still holding.
	if ne, ok := err.(net.Error); ok && ne.Timeout() {
		return false
	}

	return err != nil
}

// The waits of refused: a connection the server takes is seen to be
// held after a short one, and one it closes is given long enough for
// the close to arrive on a busy host.
const (
	heldWait    = 300 * time.Millisecond
	refusedWait = 10 * time.Second
)

// page asks for the page on conn and returns the reply's status.
func page(t *testing.T, conn net.Conn, addr string) int {
	t.Helper()

	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))

	if _, err := io.WriteString(conn, "GET / HTTP/1.1\r\nHost: "+addr+"\r\nConnection: close\r\n\r\n"); err != nil {
		t.Fatal(err)
	}

	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatalf("no reply: %v", err)
	}

	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()

	return resp.StatusCode
}

// TestSecurity6Connections is finding S6-8: the web server counted the
// connections waiting to log in at a terminal, and no others, so a
// client could open any number that asked for nothing, or for the page
// slowly, each holding a file descriptor of the one process every
// session shares. The connections that aren't a terminal's are now
// counted from the accept, in all and by address, and one past a limit
// is closed at once. A place is given back when its connection closes.
func TestSecurity6Connections(t *testing.T) {
	t.Parallel()

	var (
		told     sync.Mutex
		problems []Problem
	)

	s, addr := start(t, Config{
		MaxConnections: 5, MaxConnectionsPerAddress: 3,
		Problem: func(p Problem) {
			told.Lock()
			defer told.Unlock()

			problems = append(problems, p)
		},
	})

	// Three from one address are taken, each left saying nothing.
	conns := []net.Conn{held(t, addr), held(t, addr), held(t, addr)}

	for i, conn := range conns {
		if refused(conn, heldWait) {
			t.Fatalf("connection %d of 3 was refused", i+1)
		}
	}

	// The fourth is closed without a reply, and so is a fifth: the
	// operator is told once of the two.
	for _, n := range []string{"fourth", "fifth"} {
		if !refused(held(t, addr), refusedWait) {
			t.Errorf("a %s connection from one address was taken", n)
		}
	}

	// A place given back is another's: the page is served on it.
	_ = conns[0].Close()

	deadline := time.Now().Add(5 * time.Second)

	for s.connections() != 2 {
		if time.Now().After(deadline) {
			t.Fatalf("%d connections counted after one of three closed, want 2", s.connections())
		}

		time.Sleep(5 * time.Millisecond)
	}

	if status := page(t, held(t, addr), addr); status != http.StatusOK {
		t.Errorf("the page on a freed place: status %d", status)
	}

	told.Lock()
	defer told.Unlock()

	if len(problems) != 1 || problems[0].Kind != ProblemConnections || problems[0].Address != "127.0.0.1" {
		t.Errorf("the problems told: %+v; want one, of ProblemConnections, from 127.0.0.1", problems)
	}
}

// TestSecurity6ConnectionsInAll: the limit on all the connections holds
// whatever their addresses. A proxy's connections (Config.Proxies) are
// its clients', so the limit by address passes them and the limit in
// all still counts them.
func TestSecurity6ConnectionsInAll(t *testing.T) {
	t.Parallel()

	_, addr := start(t, Config{
		MaxConnections: 4, MaxConnectionsPerAddress: 2,
		Proxies: []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")},
	})

	for i := range 4 {
		if refused(held(t, addr), heldWait) {
			t.Fatalf("connection %d of 4 from a proxy was refused", i+1)
		}
	}

	if !refused(held(t, addr), refusedWait) {
		t.Error("a fifth connection was taken with four in all allowed")
	}
}

// TestSecurity6TerminalNotCounted: a connection that becomes a terminal
// gives its place back, since the terminals have limits of their own
// (the pending limits, and the terminal units), and its session isn't
// ended by the time limit on a reply.
func TestSecurity6TerminalNotCounted(t *testing.T) {
	t.Parallel()

	s, addr := start(t, Config{
		MaxConnections: 2, MaxConnectionsPerAddress: 2, WriteTimeout: 300 * time.Millisecond,
	})

	// Three terminals, one more than the connections allowed, and as
	// many as may wait to log in from one address.
	for i := range 3 {
		_, ws := dialRaw(t, addr)

		deadline := time.Now().Add(5 * time.Second)

		for s.connections() != 0 {
			if time.Now().After(deadline) {
				t.Fatalf("terminal %d is counted among the connections: %d", i+1, s.connections())
			}

			time.Sleep(5 * time.Millisecond)
		}

		// Past the reply's time limit, the terminal's dialog still
		// answers a key.
		time.Sleep(500 * time.Millisecond)
		sendKeys(t, ws, "\r")
		expectOutput(t, ws, "\a\n\r\n\rUsername: ")
	}
}

// TestSecurity6ReplyTimeLimit: the HTTP server limits how long a reply
// may take to write, so a client that reads the page slowly doesn't keep
// its connection.
func TestSecurity6ReplyTimeLimit(t *testing.T) {
	t.Parallel()

	s, err := New(Config{})
	if err != nil {
		t.Fatal(err)
	}

	if s.http.WriteTimeout != DefaultWriteTimeout || DefaultWriteTimeout <= 0 {
		t.Errorf("the reply's time limit is %v, want %v", s.http.WriteTimeout, DefaultWriteTimeout)
	}

	if !strings.Contains((Problem{Kind: ProblemConnections, Address: "10.0.0.1"}).String(), "too many connections") {
		t.Errorf("the problem's line: %s", Problem{Kind: ProblemConnections, Address: "10.0.0.1"})
	}
}

// TestSecurity6TerminalOverTLSNotCounted: over TLS the connection that
// net/http hands over is TLS's, over the counted one, and its place is
// given back all the same: with one connection allowed, a second
// terminal opens while the first is still there.
func TestSecurity6TerminalOverTLSNotCounted(t *testing.T) {
	t.Parallel()

	addr, tc := startTLS(t, Config{MaxConnections: 1, MaxConnectionsPerAddress: 1})

	for i := range 2 {
		raw, err := net.Dial("tcp", addr)
		if err != nil {
			t.Fatal(err)
		}

		t.Cleanup(func() { _ = raw.Close() })

		config := tc.Clone()
		config.ServerName = "127.0.0.1"

		ws, err := websocket.Dial(tls.Client(raw, config),
			websocket.DialOptions{Host: addr, Path: terminalPath, Origin: "https://" + addr}, websocket.Options{})
		if err != nil {
			t.Fatalf("terminal %d: %v", i+1, err)
		}

		sendKeys(t, ws, "\r")
		expectOutput(t, ws, "\a\n\r\n\rUsername: ")
	}
}
