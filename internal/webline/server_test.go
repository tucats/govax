package webline

import (
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/websocket"
)

// start runs a Server with cfg on the loopback for the test's length, and
// returns it and its address ("127.0.0.1:port").
func start(t *testing.T, cfg Config) (*Server, string) {
	t.Helper()

	s, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	served := make(chan error, 1)

	go func() { served <- s.Serve(l) }()

	t.Cleanup(func() {
		_ = s.Close()

		if err := <-served; err != nil {
			t.Errorf("Serve: %v", err)
		}

		s.Wait()
	})

	return s, l.Addr().String()
}

// get makes a request with method to the server at addr, Host given or
// the address, and returns the reply with its body read.
func get(t *testing.T, method, addr, path, host string, header ...string) (*http.Response, string) {
	t.Helper()

	req, err := http.NewRequest(method, "http://"+addr+path, nil)
	if err != nil {
		t.Fatal(err)
	}

	if host != "" {
		req.Host = host
	}

	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)

	return resp, string(body)
}

// TestPage: the page's files, the security headers, and what isn't
// served.
func TestPage(t *testing.T) {
	t.Parallel()

	_, addr := start(t, Config{})

	resp, body := get(t, "GET", addr, "/", "")
	if resp.StatusCode != 200 || !strings.Contains(body, "govax") {
		t.Fatalf("GET / = %d %q", resp.StatusCode, body)
	}

	want := map[string]string{
		"Content-Type":           "text/html; charset=utf-8",
		"X-Frame-Options":        "DENY",
		"X-Content-Type-Options": "nosniff",
		"Referrer-Policy":        "no-referrer",
		"Cache-Control":          "no-cache",
		"Server":                 "govax",
	}

	for name, value := range want {
		if got := resp.Header.Get(name); got != value {
			t.Errorf("%s = %q, want %q", name, got, value)
		}
	}

	csp := resp.Header.Get("Content-Security-Policy")
	for _, part := range []string{"default-src 'self'", "frame-ancestors 'none'", "connect-src 'self' ws://" + addr} {
		if !strings.Contains(csp, part) {
			t.Errorf("the policy %q lacks %q", csp, part)
		}
	}

	if resp, _ := get(t, "GET", addr, "/index.html", ""); resp.StatusCode != 200 {
		t.Errorf("GET /index.html = %d", resp.StatusCode)
	}

	if resp, body := get(t, "HEAD", addr, "/", ""); resp.StatusCode != 200 || body != "" {
		t.Errorf("HEAD / = %d %q", resp.StatusCode, body)
	}

	for _, path := range []string{"/nothing.js", "/../../etc/passwd", "/static/index.html"} {
		if resp, _ := get(t, "GET", addr, path, ""); resp.StatusCode != 404 {
			t.Errorf("GET %s = %d, want 404", path, resp.StatusCode)
		}
	}

	resp, _ = get(t, "POST", addr, "/", "")
	if resp.StatusCode != 405 || resp.Header.Get("Allow") != "GET, HEAD" {
		t.Errorf("POST / = %d, Allow %q", resp.StatusCode, resp.Header.Get("Allow"))
	}
}

// TestHosts: a Host that isn't an address, localhost, or a configured
// name is refused (DNS rebinding).
func TestHosts(t *testing.T) {
	t.Parallel()

	_, addr := start(t, Config{Hosts: []string{"vax.example.com"}})
	_, port, _ := net.SplitHostPort(addr)

	cases := map[string]int{
		"localhost:" + port:        200,
		"LOCALHOST":                200,
		"[::1]:" + port:            200,
		"vax.example.com:" + port:  200,
		"evil.example:" + port:     403,
		"vax.example.com.evil.net": 403,
	}

	for host, status := range cases {
		if resp, _ := get(t, "GET", addr, "/", host); resp.StatusCode != status {
			t.Errorf("Host %s: %d, want %d", host, resp.StatusCode, status)
		}
	}
}

// dial opens a WebSocket to the server's terminal from origin ("" for
// none).
func dial(t *testing.T, addr, origin string) (*websocket.Conn, error) {
	t.Helper()

	tcp, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = tcp.Close() })

	_ = tcp.SetDeadline(time.Now().Add(10 * time.Second))

	return websocket.Dial(tcp, websocket.DialOptions{Host: addr, Path: terminalPath, Origin: origin}, websocket.Options{})
}

// TestUpgradeRefusals: what isn't a good upgrade from an allowed origin.
func TestUpgradeRefusals(t *testing.T) {
	t.Parallel()

	_, addr := start(t, Config{})

	if resp, _ := get(t, "GET", addr, terminalPath, ""); resp.StatusCode != 400 {
		t.Errorf("a plain GET of the terminal = %d, want 400", resp.StatusCode)
	}

	resp, _ := get(t, "GET", addr, terminalPath, "", "Upgrade", "websocket", "Connection", "Upgrade",
		"Sec-WebSocket-Version", "8", "Sec-WebSocket-Key", "dGhlIHNhbXBsZSBub25jZQ==")
	if resp.StatusCode != 426 || resp.Header.Get("Sec-WebSocket-Version") != "13" {
		t.Errorf("version 8 = %d, %q", resp.StatusCode, resp.Header.Get("Sec-WebSocket-Version"))
	}

	for _, origin := range []string{"http://evil.example", "https://" + addr, "http://" + addr + "/page", "null"} {
		_, err := dial(t, addr, origin)

		var he *websocket.HandshakeError
		if !errors.As(err, &he) || !strings.Contains(he.Status, "403") {
			t.Errorf("origin %s: %v, want 403", origin, err)
		}
	}
}

// TestDialogWithoutChecker: with no Checker, a terminal from the
// server's own origin, or from no browser, gets VMS's login dialog, but
// nothing logs in: three failures, and the line hangs up with close code
// 1008.
func TestDialogWithoutChecker(t *testing.T) {
	t.Parallel()

	_, addr := start(t, Config{})

	for _, origin := range []string{"http://" + addr, ""} {
		ws, err := dial(t, addr, origin)
		if err != nil {
			t.Fatalf("origin %q: %v", origin, err)
		}

		sendKeys(t, ws, "\r")
		expectOutput(t, ws, "\a\n\r\n\rUsername: ")

		for i := range 3 {
			if i > 0 {
				sendKeys(t, ws, "\r")
				expectOutput(t, ws, "\n\rUsername: ")
			}

			sendKeys(t, ws, "alice\r")
			expectOutput(t, ws, "alice\r\n\rPassword: ")
			sendKeys(t, ws, "secret\r")

			if i < 2 {
				expectOutput(t, ws, "\r\nUser authorization failure\r")
			}
		}

		output, states, code := drain(t, ws)
		if output != "\r\nUser authorization failure\r" || states != "refused" || code != websocket.ClosePolicyViolation {
			t.Errorf("origin %q: %q, states %q, close %d", origin, output, states, code)
		}
	}
}

// expectOutput reads the browser's messages until the output read is
// want, and fails if it becomes anything else.
func expectOutput(t *testing.T, ws *websocket.Conn, want string) {
	t.Helper()

	var got []byte

	for len(got) < len(want) {
		kind, data, err := ws.ReadMessage()
		if err != nil {
			t.Fatalf("waiting for %q, after %q: %v", want, got, err)
		}

		if kind == websocket.BinaryMessage {
			got = append(got, data...)
		}
	}

	if string(got) != want {
		t.Fatalf("output %q, want %q", got, want)
	}
}

// TestOrigins: the rules of originAllowed.
func TestOrigins(t *testing.T) {
	t.Parallel()

	s, err := New(Config{Origins: []string{"https://vax.example.com/"}})
	if err != nil {
		t.Fatal(err)
	}

	r := &http.Request{Host: "127.0.0.1:8080"}

	cases := map[string]bool{
		"":                          true,
		"http://127.0.0.1:8080":     true,
		"HTTP://127.0.0.1:8080":     true,
		"http://127.0.0.1:8081":     false,
		"https://127.0.0.1:8080":    false,
		"http://localhost:8080":     false,
		"https://vax.example.com":   true,
		"https://vax.example.com:1": false,
	}

	for origin, want := range cases {
		if got := s.originAllowed(origin, r); got != want {
			t.Errorf("origin %q: %v, want %v", origin, got, want)
		}
	}
}

// TestPendingLimits: the pending connections counted, by address and in
// all, and released once.
func TestPendingLimits(t *testing.T) {
	t.Parallel()

	s, err := New(Config{MaxPending: 3, MaxPendingPerAddress: 2})
	if err != nil {
		t.Fatal(err)
	}

	conns := make([]net.Conn, 4)
	for i := range conns {
		a, b := net.Pipe()
		t.Cleanup(func() { _ = a.Close(); _ = b.Close() })
		conns[i] = a
	}

	steps := []struct {
		conn    int
		address string
		want    bool
	}{
		{0, "10.0.0.1", true},
		{1, "10.0.0.1", true},
		{2, "10.0.0.1", false}, // two from one address
		{2, "10.0.0.2", true},
		{3, "10.0.0.3", false}, // three in all
	}

	// Each admitted connection is counted in wg too, which this test
	// never waits on.
	for _, st := range steps {
		if got := s.admit(conns[st.conn], st.address); got != st.want {
			t.Errorf("admit %d from %s = %v, want %v", st.conn, st.address, got, st.want)
		}
	}

	s.release(conns[0])
	s.release(conns[0])

	if !s.admit(conns[3], "10.0.0.1") {
		t.Error("a released connection's place wasn't freed")
	}

	if !s.full("10.0.0.9") {
		t.Error("full() with three pending = false")
	}
}
