package webline

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tucats/govax/internal/websocket"
)

// drain reads ws to its end: the binary messages' bytes, the states the
// text messages gave (space-separated), and the close code (0 if the
// connection ended without one).
func drain(t *testing.T, ws *websocket.Conn) (output, states string, code int) {
	t.Helper()

	var out bytes.Buffer

	var st []string

	for {
		kind, data, err := ws.ReadMessage()
		if err != nil {
			var ce *websocket.CloseError
			if errors.As(err, &ce) {
				code = ce.Code
			}

			return out.String(), strings.Join(st, " "), code
		}

		if kind == websocket.BinaryMessage {
			out.Write(data)

			continue
		}

		var m struct{ State string }
		if json.Unmarshal(data, &m) == nil && m.State != "" {
			st = append(st, m.State)
		}
	}
}

// readLine is a test dialog's read: keys to the first Return, the rest
// given back.
func readLine(l *Line) (string, error) {
	var got []byte

	for {
		keys, err := l.ReadKeys(0)
		if err != nil {
			return "", err
		}

		got = append(got, keys...)

		if i := bytes.IndexByte(got, '\r'); i >= 0 {
			l.UnreadKeys(got[i+1:])

			return string(got[:i]), nil
		}
	}
}

// session is what a test's Login saw: the line, the keys the driver was
// given, and whether it was told of a hang-up.
type session struct {
	line *Line

	mu   sync.Mutex
	keys []byte
	hung bool
}

func (s *session) got() (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return string(s.keys), s.hung
}

// loginServer runs a Server whose dialog reads a username to Return
// (refused if it is "NOBODY") and whose Login gives the line a driver
// that records, or refuses with refusal if it isn't "".
func loginServer(t *testing.T, cfg Config, refusal string) (string, <-chan *session) {
	t.Helper()

	sessions := make(chan *session, 4)

	cfg.Dialog = func(l *Line) (string, error) {
		name, err := readLine(l)
		if err != nil {
			return "", err
		}

		if strings.EqualFold(name, "nobody") {
			_, _ = l.Write([]byte("\r\nUser authorization failure\r\n"))

			return "", errors.New("refused")
		}

		return name, nil
	}

	cfg.Login = func(l *Line) error {
		if refusal != "" {
			return errors.New(refusal)
		}

		s := &session{line: l}
		l.SetKeys(func(k []byte) {
			s.mu.Lock()
			s.keys = append(s.keys, k...)
			s.mu.Unlock()
		}, func() {
			s.mu.Lock()
			s.hung = true
			s.mu.Unlock()
		})
		sessions <- s

		return nil
	}

	_, addr := start(t, cfg)

	return addr, sessions
}

func sendControl(t *testing.T, ws *websocket.Conn, msg string) {
	t.Helper()

	if err := ws.WriteMessage(websocket.TextMessage, []byte(msg)); err != nil {
		t.Fatal(err)
	}
}

func sendKeys(t *testing.T, ws *websocket.Conn, keys string) {
	t.Helper()

	if err := ws.WriteMessage(websocket.BinaryMessage, []byte(keys)); err != nil {
		t.Fatal(err)
	}
}

// eventually waits up to 5 seconds for cond.
func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()

	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if cond() {
			return
		}
	}

	t.Fatalf("timed out waiting for %s", what)
}

// TestSession: a login from the dialog's username; the size and type the
// page gave; type-ahead after the username kept for the driver; keys,
// output, and a resize after the login; and govax's hang-up, the page
// told it has logged out and the WebSocket closed normally.
func TestSession(t *testing.T) {
	t.Parallel()

	addr, sessions := loginServer(t, Config{}, "")

	ws, err := dial(t, addr, "http://"+addr)
	if err != nil {
		t.Fatal(err)
	}

	sendControl(t, ws, `{"size":[100,30]}`)
	sendControl(t, ws, `{"type":"vt100"}`)
	sendKeys(t, ws, "smith\rDIR")

	s := <-sessions
	l := s.line

	if l.Username() != "SMITH" || l.Controller() != "TTW" || l.Type() != "vt100" {
		t.Errorf("username %q, controller %q, type %q", l.Username(), l.Controller(), l.Type())
	}

	if c, r := l.Size(); c != 100 || r != 30 {
		t.Errorf("size %d by %d, want 100 by 30", c, r)
	}

	if l.TakeResize() {
		t.Error("a resize before the login")
	}

	sendKeys(t, ws, "ECTORY\r")
	eventually(t, "the keys", func() bool { k, _ := s.got(); return k == "DIRECTORY\r" })

	sendControl(t, ws, `{"size":[1000,50]}`)
	eventually(t, "the resize", func() bool { return l.TakeResize() })

	if c, r := l.Size(); c != maxColumns || r != 50 {
		t.Errorf("size after the resize %d by %d, want %d by 50", c, r, maxColumns)
	}

	_, _ = l.Write([]byte("$ "))
	l.HangUp()

	output, states, code := drain(t, ws)
	if output != "$ " || states != "loggedout" || code != websocket.CloseNormal {
		t.Errorf("output %q, states %q, close %d", output, states, code)
	}

	if _, hung := s.got(); !hung || !l.HungUp() {
		t.Error("the driver wasn't told of the hang-up")
	}
}

// TestBrowserGoes: the browser's connection ending hangs the line up and
// tells the driver.
func TestBrowserGoes(t *testing.T) {
	t.Parallel()

	addr, sessions := loginServer(t, Config{}, "")

	ws, err := dial(t, addr, "")
	if err != nil {
		t.Fatal(err)
	}

	sendKeys(t, ws, "JONES\r")

	s := <-sessions
	_ = ws.Close()

	eventually(t, "the hang-up", func() bool { _, hung := s.got(); return hung && s.line.HungUp() })
}

// TestLostLineIsHungUp: once the login dialog's read fails because the
// connection has gone, the line reports that it has hung up. The server
// goes by that report to tell a lost line from a dialog that ended by
// itself, whose line it refuses (session): a lost line that didn't
// report it yet was refused, its connection left open for closeGrace
// (TestHalfOpenFlood's failure on a loaded host).
//
// The dialog here reads without waiting, again and again, while the
// connection's goroutine loses the line, so that some read falls between
// the steps of the loss.
func TestLostLineIsHungUp(t *testing.T) {
	t.Parallel()

	for range 2000 {
		browser, conn := net.Pipe()
		_ = browser.Close()

		l := newLine("192.0.2.1", 0)
		l.attach(nil, conn)

		early := make(chan bool)

		go func() {
			for {
				if _, err := l.ReadKeys(time.Nanosecond); err == ErrHungUp {
					early <- !l.HungUp()

					return
				}
			}
		}()

		// The dialog is reading by the time the line is lost.
		for !l.dialogReading.Load() {
			runtime.Gosched()
		}

		l.lost()

		if <-early {
			t.Fatal("the dialog's read failed for a lost line that didn't yet report it had hung up")
		}
	}
}

// TestRefusals: a dialog that refuses, and a login that is refused: what
// each wrote, the page told, and close code 1008.
func TestRefusals(t *testing.T) {
	t.Parallel()

	addr, _ := loginServer(t, Config{}, "")

	ws, err := dial(t, addr, "")
	if err != nil {
		t.Fatal(err)
	}

	sendKeys(t, ws, "NOBODY\r")

	if output, states, code := drain(t, ws); output != "\r\nUser authorization failure\r\n" || states != "refused" || code != websocket.ClosePolicyViolation {
		t.Errorf("a refused dialog: %q, states %q, close %d", output, states, code)
	}

	const exquota = "%LOGIN-F-EXQUOTA, maximum number of users exceeded - try again later"

	addr, _ = loginServer(t, Config{}, exquota)

	ws, err = dial(t, addr, "")
	if err != nil {
		t.Fatal(err)
	}

	sendKeys(t, ws, "SMITH\r")

	if output, states, code := drain(t, ws); output != exquota+"\r\n" || states != "refused" || code != websocket.ClosePolicyViolation {
		t.Errorf("a refused login: %q, states %q, close %d", output, states, code)
	}
}

// TestPendingAndGrace: while one connection waits in its dialog, a second
// from the same address is refused (503); the first is closed when its
// login grace runs out.
func TestPendingAndGrace(t *testing.T) {
	t.Parallel()

	addr, _ := loginServer(t, Config{MaxPendingPerAddress: 1, LoginGrace: 500 * time.Millisecond}, "")

	first, err := dial(t, addr, "")
	if err != nil {
		t.Fatal(err)
	}

	_, err = dial(t, addr, "")

	var he *websocket.HandshakeError
	if !errors.As(err, &he) || !strings.Contains(he.Status, "503") {
		t.Errorf("a second pending connection: %v, want 503", err)
	}

	start := time.Now()

	_, _, _ = drain(t, first)

	if d := time.Since(start); d > 3*time.Second {
		t.Errorf("the grace ended the connection after %v", d)
	}

	// Its place is free again.
	eventually(t, "the place freed", func() bool {
		ws, err := dial(t, addr, "")
		if err != nil {
			return false
		}

		_ = ws.Close()

		return true
	})
}

// TestKeepAlive: a browser that answers pings stays; one that doesn't is
// taken to be lost after KeepAliveMax intervals.
func TestKeepAlive(t *testing.T) {
	t.Parallel()

	// 200 ms intervals: the answering browser must answer within three
	// (600 ms), room for its reading goroutine stalled on a busy host
	// (sshline's TestKeepAlive failed a Linux full run at 50 ms,
	// 2026-12-19).
	addr, sessions := loginServer(t, Config{KeepAliveInterval: 200 * time.Millisecond, KeepAliveMax: 3}, "")

	answering, err := dial(t, addr, "")
	if err != nil {
		t.Fatal(err)
	}

	sendKeys(t, answering, "A\r")

	a := <-sessions

	// Reading answers the pings.
	go func() { _, _, _ = drain(t, answering) }()

	silent, err := dial(t, addr, "")
	if err != nil {
		t.Fatal(err)
	}

	sendKeys(t, silent, "B\r")

	b := <-sessions

	eventually(t, "the silent browser lost", func() bool { _, hung := b.got(); return hung })

	if _, hung := a.got(); hung {
		t.Error("the answering browser was taken to be lost")
	}

	a.line.HangUp()
}

// TestCloseServer: Close ends the connections still in their dialogs,
// each page told "shutdown" and given close code 1001; a session logged
// in is left alone until it ends, which after Close is the system's
// shutdown, told the page the same way.
func TestCloseServer(t *testing.T) {
	t.Parallel()

	logged := make(chan *Line, 1)

	s, addr := start(t, Config{
		// "L" logs in at once; anything else waits for more.
		Dialog: func(l *Line) (string, error) {
			k, err := l.ReadKeys(0)
			if err != nil || string(k) == "L" {
				return "ALICE", err
			}

			_, err = l.ReadKeys(0)

			return "", err
		},
		Login: func(l *Line) error { logged <- l; return nil },
	})

	in, err := dial(t, addr, "")
	if err != nil {
		t.Fatal(err)
	}

	sendKeys(t, in, "L")

	alice := <-logged

	waiting, err := dial(t, addr, "")
	if err != nil {
		t.Fatal(err)
	}

	sendKeys(t, waiting, "x")

	eventually(t, "the connection pending", func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()

		return len(s.pending) == 1
	})

	_ = s.Close()

	if _, states, code := drain(t, waiting); states != "shutdown" || code != websocket.CloseGoingAway {
		t.Errorf("the pending connection at Close: states %q, close code %d", states, code)
	}

	if alice.HungUp() {
		t.Fatal("Close hung up a session logged in")
	}

	alice.HangUp() // the system's shutdown ending the session

	if _, states, code := drain(t, in); states != "shutdown" || code != websocket.CloseGoingAway {
		t.Errorf("the session ended after Close: states %q, close code %d", states, code)
	}
}

// TestCloseDuringUpgrade: a connection whose upgrade the browser has had
// the answer to, but which the server hasn't yet made a line it knows
// when Close comes, is told "shutdown" and given close code 1001 like
// every other connection in its dialog. Close used to close such a
// connection outright, and the page took the network to have failed
// (TestCloseServer's failure on a loaded host, when the server's
// goroutine was stalled between the two steps).
//
// The test takes the server's steps one at a time, as upgrade does them,
// with Close between the answer and the line's serving.
func TestCloseDuringUpgrade(t *testing.T) {
	t.Parallel()

	s, err := New(Config{
		Dialog: func(l *Line) (string, error) {
			_, err := l.ReadKeys(0)

			return "", err
		},
		Login: func(*Line) error { return nil },
	})
	if err != nil {
		t.Fatal(err)
	}

	server, browser := net.Pipe()

	t.Cleanup(func() { _ = server.Close(); _ = browser.Close() })

	_ = browser.SetDeadline(time.Now().Add(10 * time.Second))

	dialed := make(chan *websocket.Conn, 1)

	go func() {
		ws, err := websocket.Dial(browser, websocket.DialOptions{Host: "govax", Path: terminalPath}, websocket.Options{})
		if err != nil {
			t.Errorf("the browser's upgrade: %v", err)
		}

		dialed <- ws
	}()

	br := bufio.NewReader(server)

	req, err := http.ReadRequest(br)
	if err != nil {
		t.Fatal(err)
	}

	key, err := websocket.CheckUpgrade(req.Method, req.Header)
	if err != nil {
		t.Fatal(err)
	}

	const address = "192.0.2.1"

	if !s.admit(server, address) {
		t.Fatal("the connection wasn't admitted")
	}

	line, ok := s.upgradeLine(server, br, key, address)
	if !ok {
		t.Fatal("the upgrade's answer couldn't be written")
	}

	ws := <-dialed
	if ws == nil {
		t.FailNow()
	}

	_ = s.Close()

	s.serveLine(line)

	if _, states, code := drain(t, ws); states != "shutdown" || code != websocket.CloseGoingAway {
		t.Errorf("a connection upgraded as Close came: states %q, close code %d", states, code)
	}

	s.Wait()

	if !line.HungUp() {
		t.Error("the line wasn't hung up")
	}
}
