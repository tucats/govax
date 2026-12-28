package webline

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/breakin"
	"github.com/tucats/govax/internal/websocket"
)

// The security review's tests (docs/planning/PHASE-180 - web login
// dialog.md, subtask 7), for what Phase 179's Decision 9 asks that the
// other tests don't already show: a flood of connections that never
// finish, a message too large, a browser that stops reading, and a
// guesser moving between the listeners. The phase doc's "The security
// review" lists every item and its test.

// TestHalfOpenFlood: connections that start a request and never finish
// it, and WebSockets that start a frame and never finish it, don't stop
// the server serving the page; the WebSockets beyond MaxPending are
// refused, and those waiting are closed at LoginGrace, after which a new
// one is let in.
func TestHalfOpenFlood(t *testing.T) {
	t.Parallel()

	const pending = 4

	// The grace is long enough for the connections below to be made on a
	// loaded host: with 500 ms, the first of them had sometimes been
	// closed by the time the last was made.
	const grace = 2 * time.Second

	_, addr := start(t, Config{MaxPending: pending, MaxPendingPerAddress: pending, LoginGrace: grace})

	// Requests begun and never finished: net/http gives each its own
	// goroutine and its header timeout.
	for range 30 {
		c, err := net.Dial("tcp", addr)
		if err != nil {
			t.Fatal(err)
		}

		t.Cleanup(func() { _ = c.Close() })

		_, _ = c.Write([]byte("GET / HTTP/1.1\r\nHost: " + addr + "\r\nX-Slow: "))
	}

	// WebSockets holding every pending place, each with half a frame
	// sent: a binary frame's first byte, then nothing.
	var held []*websocket.Conn

	holding := time.Now()

	for range pending {
		tcp, ws := dialRaw(t, addr)
		_, _ = tcp.Write([]byte{0x82})
		held = append(held, ws)
	}

	// A host that stalled the test past the grace has freed a place, and
	// the answer then says nothing.
	var he *websocket.HandshakeError
	if _, err := dial(t, addr, ""); (!errors.As(err, &he) || !strings.Contains(he.Status, "503")) && time.Since(holding) < grace {
		t.Errorf("a WebSocket past MaxPending: %v, want 503", err)
	}

	start := time.Now()

	if resp, _ := get(t, "GET", addr, "/", ""); resp.StatusCode != 200 {
		t.Errorf("the page during the flood = %d", resp.StatusCode)
	}

	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("the page took %v during the flood", took)
	}

	// At LoginGrace the half frames' connections are closed, and their
	// places are free again.
	for _, ws := range held {
		if _, _, err := ws.ReadMessage(); err == nil {
			t.Error("a half frame's connection wasn't closed")
		}
	}

	if _, err := dial(t, addr, ""); err != nil {
		t.Errorf("a WebSocket after the grace: %v", err)
	}
}

// dialRaw opens a terminal at addr with no origin, and returns the
// connection under the WebSocket too.
func dialRaw(t *testing.T, addr string) (net.Conn, *websocket.Conn) {
	t.Helper()

	tcp, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = tcp.Close() })

	_ = tcp.SetDeadline(time.Now().Add(10 * time.Second))

	ws, err := websocket.Dial(tcp, websocket.DialOptions{Host: addr, Path: terminalPath}, websocket.Options{})
	if err != nil {
		t.Fatal(err)
	}

	return tcp, ws
}

// TestMessageTooBig: a message past the server's limit (maxMessage) ends
// the connection with 1009, before its dialog has had a key.
func TestMessageTooBig(t *testing.T) {
	t.Parallel()

	_, addr := start(t, Config{})

	ws, err := dial(t, addr, "")
	if err != nil {
		t.Fatal(err)
	}

	sendKeys(t, ws, strings.Repeat("A", maxMessage+1))

	output, _, code := drain(t, ws)
	if output != "" || code != websocket.CloseTooBig {
		t.Errorf("%q, close %d; want nothing, 1009", output, code)
	}
}

// TestSlowReader: a browser that stops reading, its connection open,
// while its session writes: once the network's buffers are full a write
// can't finish, and each write has the keep-alive's limit, so the line is
// lost then. A hang-up while a write is stuck doesn't wait at all (Phase
// 184's security review): the connection closes closeGrace later, which
// ends the writes still waiting.
func TestSlowReader(t *testing.T) {
	t.Parallel()

	// A write may take 90 seconds (the default KeepAliveInterval times
	// KeepAliveMax): the hang-up mustn't wait for it.
	addr, sessions := loginServer(t, Config{}, "")

	tcp, ws := dialRaw(t, addr)
	_ = tcp.SetDeadline(time.Time{})

	sendKeys(t, ws, "alice\r")

	s := <-sessions

	// The session writes until the line is gone; the browser reads
	// nothing.
	wrote := make(chan int, 1)

	go func() {
		chunk := bytes.Repeat([]byte("output "), 1<<13)
		total := 0

		for !s.line.HungUp() && total < 1<<30 {
			n, _ := s.line.Write(chunk)
			total += n
		}

		wrote <- total
	}()

	// Once the writes are stuck, the system hangs the line up.
	time.Sleep(500 * time.Millisecond)

	done := make(chan struct{})

	go func() {
		s.line.HangUp()
		close(done)
	}()

	// HangUp is the machine's: it returns at once. The writes still
	// waiting end when the connection closes, closeGrace later.
	for _, w := range []struct {
		name  string
		done  <-chan struct{}
		limit time.Duration
	}{
		{"HangUp", done, time.Second},
		{"the session's writes", doneOf(wrote), closeGrace + 5*time.Second},
	} {
		select {
		case <-w.done:
		case <-time.After(w.limit):
			t.Fatalf("%s waited on a browser not reading", w.name)
		}
	}

	_, _ = io.Copy(io.Discard, tcp)
}

// doneOf is a channel closed when ch has a value.
func doneOf[T any](ch <-chan T) <-chan struct{} {
	done := make(chan struct{})

	go func() {
		<-ch
		close(done)
	}()

	return done
}

// TestGuessingAcrossListeners: wrong passwords at the web dialog and at
// another listener (SSH's, here its Checker called directly) count
// together; past LGI_BRK_LIM the right password is refused at the web
// dialog as any failure is, "User authorization failure".
func TestGuessingAcrossListeners(t *testing.T) {
	t.Parallel()

	checker, err := breakin.New(breakin.Config{
		Delay: time.Millisecond,
		Rules: breakin.Rules{Limit: 3},
		Authenticate: func(username, password string) breakin.Result {
			if username != "ALICE" {
				return breakin.UnknownUser
			}

			if password != "secret" {
				return breakin.WrongPassword
			}

			return breakin.OK
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	logins := make(chan string, 1)

	_, addr := start(t, Config{
		Checker: checker,
		Login: func(l *Line) error {
			logins <- l.Username()

			return nil
		},
	})

	// Two wrong passwords "at SSH", from the address the web's come
	// from.
	for range 2 {
		if checker.Check("ALICE", "127.0.0.1", "guess") {
			t.Fatal("a wrong password passed")
		}
	}

	// Two more at the web dialog: the fourth failure, past the limit,
	// begins the evasion.
	ws, err := dial(t, addr, "")
	if err != nil {
		t.Fatal(err)
	}

	sendKeys(t, ws, "\r")
	expectOutput(t, ws, "\a\n\r\n\rUsername: ")

	for i, pw := range []string{"guess", "guess", "secret"} {
		if i > 0 {
			sendKeys(t, ws, "\r")
			expectOutput(t, ws, "\n\rUsername: ")
		}

		sendKeys(t, ws, "alice\r")
		expectOutput(t, ws, "alice\r\n\rPassword: ")
		sendKeys(t, ws, pw+"\r")
		expectOutput(t, ws, "\r\nUser authorization failure\r")
	}

	select {
	case name := <-logins:
		t.Errorf("%s logged in during an evasion", name)
	default:
	}

	// The evasion is the Checker's, for every listener.
	if checker.Check("ALICE", "127.0.0.1", "secret") {
		t.Error("the other listener let the right password in during the evasion")
	}

	if !checker.Check("ALICE", "10.0.0.9", "secret") {
		t.Error("another address was refused")
	}
}

// TestCompressionHoldsNoSecret: the server compresses the page's files
// (pagefile.go), and a compressed reply's length tells an eavesdropper
// something of what is in it, even under TLS. That is harmless only
// while nothing compressed holds a secret beside text an attacker chose.
// So: a compressed file's bytes are the same whatever a request adds to
// it; no other reply is compressed; and the WebSocket, where passwords
// travel, agrees to no compression though the browser offers it.
func TestCompressionHoldsNoSecret(t *testing.T) {
	t.Parallel()

	_, addr := start(t, Config{})

	pages, err := pageFiles()
	if err != nil {
		t.Fatal(err)
	}

	want := string(pages["main.js"].zipped)
	if want == "" {
		t.Fatal("main.js has no compressed form")
	}

	// Nothing of a request reaches a compressed reply.
	for _, c := range []struct {
		path   string
		header []string
	}{
		{"/main.js", nil},
		{"/main.js?password=SECRET&guess=AAAAAAAAAAAAAAAA", nil},
		{"/./vt100/../main.js", nil},
		{"/main.js", []string{"Cookie", "session=SECRET", "Referer", "http://evil.example/AAAAAAAA", "User-Agent", "AAAAAAAAAAAAAAAA"}},
		{"/main.js", []string{"Origin", "http://evil.example", "X-Guess", "function"}},
	} {
		header := append([]string{"Accept-Encoding", "gzip"}, c.header...)

		resp, body := get(t, "GET", addr, c.path, "", header...)
		if resp.StatusCode != 200 || resp.Header.Get("Content-Encoding") != "gzip" || body != want {
			t.Errorf("GET %s with %q: status %d, encoding %q, the file's own bytes %v",
				c.path, c.header, resp.StatusCode, resp.Header.Get("Content-Encoding"), body == want)
		}
	}

	// Only the page's files are compressed: no refusal is.
	for _, c := range []struct {
		method, path, host string
		status             int
	}{
		{"GET", "/nothing.js", "", 404},
		{"POST", "/main.js", "", 405},
		{"GET", terminalPath, "", 400},
		{"GET", "/main.js", "evil.example", 403},
	} {
		resp, _ := get(t, c.method, addr, c.path, c.host, "Accept-Encoding", "gzip")
		if resp.StatusCode != c.status || resp.Header.Get("Content-Encoding") != "" {
			t.Errorf("%s %s: status %d, encoding %q, want %d and none",
				c.method, c.path, resp.StatusCode, resp.Header.Get("Content-Encoding"), c.status)
		}
	}

	// A browser offers to compress the WebSocket's messages; the server's
	// answer takes no extension, so they travel as they are.
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))

	_, err = io.WriteString(conn, "GET "+terminalPath+" HTTP/1.1\r\nHost: "+addr+"\r\n"+
		"Upgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Version: 13\r\n"+
		"Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\n"+
		"Sec-WebSocket-Extensions: permessage-deflate; client_max_window_bits\r\n\r\n")
	if err != nil {
		t.Fatal(err)
	}

	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatal(err)
	}

	if resp.StatusCode != 101 {
		t.Fatalf("the upgrade: status %d, want 101", resp.StatusCode)
	}

	if got := resp.Header.Values("Sec-WebSocket-Extensions"); len(got) != 0 {
		t.Errorf("the upgrade agreed to the extensions %q", got)
	}
}
