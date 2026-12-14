package webline_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
	"github.com/tucats/govax/internal/vtscreen"
	"github.com/tucats/govax/internal/webline"
	"github.com/tucats/govax/internal/websocket"
)

// Web logins to a whole system (docs/planning/PHASE-179 - web terminal
// plan and server.md, subtask 6): a multitest system in system mode, its
// loop run by the test's goroutine, and webline's server in front of it,
// as cmd/govax sets them up. Phase 180's login dialog doesn't exist yet,
// so the test's dialog (dialog) reads a username to Return and asks no
// password. Clients are internal/websocket's, as a browser's page would
// be.

var (
	alice = corevms.UserAccount{Name: "ALICE", UIC: 0o200<<16 | 0o1}
	bob   = corevms.UserAccount{Name: "BOB", UIC: 0o200<<16 | 0o2}
)

// webSystem is a booted system with a web server in front of it.
type webSystem struct {
	t       *testing.T
	sys     *multitest.System
	console *multitest.Line
	addr    string
}

// dialog is the test's login dialog: the keys to the first Return are the
// username, the rest are type-ahead.
func dialog(l *webline.Line) (string, error) {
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

// newWebSystem boots a system (in system mode, with alice and bob, and
// two browsers' units) and starts a web server for it.
func newWebSystem(t *testing.T) *webSystem {
	t.Helper()

	s := multitest.New(t, multitest.Options{System: true, WebUnits: 2, Accounts: []corevms.UserAccount{alice, bob}})
	sys := s.C.RTL.System

	// The operator's session, at the console, as a multiuser govax always
	// has: it waits at its prompt throughout.
	console, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	srv, err := webline.New(webline.Config{
		Dialog: dialog,
		Login:  func(l *webline.Line) error { return sys.PostLogin(l, l.Username()) },
	})
	if err != nil {
		t.Fatal(err)
	}

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	go func() { _ = srv.Serve(l) }()

	t.Cleanup(func() {
		_ = srv.Close()
		sys.CloseLogins()
	})

	return &webSystem{t: t, sys: s, console: console, addr: l.Addr().String()}
}

// client is a browser's page: its WebSocket, what the session has
// written, the states it was sent, and the close code it ended with.
type client struct {
	ws *websocket.Conn

	mu     sync.Mutex
	output strings.Builder
	states []string
	code   int
	ended  bool
}

// dial opens a terminal from the server's own origin, gives the window's
// size, and types the username and Return.
func (ws *webSystem) dial(user string, columns, rows int) *client {
	ws.t.Helper()

	tcp, err := net.Dial("tcp", ws.addr)
	if err != nil {
		ws.t.Fatal(err)
	}

	ws.t.Cleanup(func() { _ = tcp.Close() })

	conn, err := websocket.Dial(tcp, websocket.DialOptions{Host: ws.addr, Path: "/terminal", Origin: "http://" + ws.addr}, websocket.Options{})
	if err != nil {
		ws.t.Fatal(err)
	}

	c := &client{ws: conn}

	go c.read()

	c.control(ws.t, fmt.Sprintf(`{"size":[%d,%d]}`, columns, rows))
	c.send(ws.t, user+"\r")

	return c
}

// read collects what the server sends until the connection ends.
func (c *client) read() {
	for {
		kind, data, err := c.ws.ReadMessage()

		c.mu.Lock()

		if err != nil {
			var ce *websocket.CloseError
			if errors.As(err, &ce) {
				c.code = ce.Code
			}

			c.ended = true
			c.mu.Unlock()

			return
		}

		if kind == websocket.BinaryMessage {
			c.output.Write(data)
		} else {
			var m struct{ State string }
			if json.Unmarshal(data, &m) == nil {
				c.states = append(c.states, m.State)
			}
		}

		c.mu.Unlock()
	}
}

// text is what the session has written, its returns and NULs taken out
// (a NUL is fill, which a terminal shows as nothing).
func (c *client) text() string {
	c.mu.Lock()
	defer c.mu.Unlock()

	return strings.NewReplacer("\r", "", "\x00", "").Replace(c.output.String())
}

// screen is what a VT100 of columns by rows shows after the session's
// output so far.
func (c *client) screen(columns, rows int) *vtscreen.Screen {
	c.mu.Lock()
	raw := c.output.String()
	c.mu.Unlock()

	scr := vtscreen.New(columns, rows)
	_, _ = scr.Write([]byte(raw))

	return scr
}

// has is a RunUntil condition: the session has written want, count
// times at least.
func (c *client) has(want string, count int) func() bool {
	return func() bool { return strings.Count(c.text(), want) >= count }
}

// end is how the connection ended: the states sent, and the close code;
// ok is false while it hasn't.
func (c *client) end() (states string, code int, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	return strings.Join(c.states, " "), c.code, c.ended
}

func (c *client) send(t *testing.T, keys string) {
	t.Helper()

	if err := c.ws.WriteMessage(websocket.BinaryMessage, []byte(keys)); err != nil {
		t.Fatal(err)
	}
}

func (c *client) control(t *testing.T, msg string) {
	t.Helper()

	if err := c.ws.WriteMessage(websocket.TextMessage, []byte(msg)); err != nil {
		t.Fatal(err)
	}
}

// run runs the system until cond, failing the test with what the
// session wrote if it doesn't come.
func (ws *webSystem) run(c *client, cond func() bool) {
	ws.t.Helper()

	if err := ws.sys.RunUntil(cond); err != nil {
		text := ""
		if c != nil {
			text = c.text()
		}

		ws.t.Fatalf("%v; the session has:\n%s", err, text)
	}
}

// login dials as user and runs the system until the session's first
// prompt.
func (ws *webSystem) login(user string, columns, rows int) *client {
	ws.t.Helper()

	c := ws.dial(user, columns, rows)
	ws.run(c, c.has("$ ", 1))

	return c
}

// sessions is how many sessions there are besides the console's.
func (ws *webSystem) sessions() int {
	return ws.sys.C.RTL.System.SessionsLeft(ws.console.Env)
}

// item is F$GETDVI(unit, item) as a number, or -1.
func (ws *webSystem) item(unit, item string) int {
	out := strings.TrimSpace(ws.sys.Dispatch(`WRITE SYS$OUTPUT F$GETDVI("` + unit + `:","` + item + `")`))

	n, err := strconv.Atoi(out)
	if err != nil {
		return -1
	}

	return n
}

// TestWebLogin: a browser logs in on TTW0 at its window's size; a resize
// reaches the unit; Ctrl/Y interrupts a command; LOGOUT tells the page
// and closes the WebSocket normally.
func TestWebLogin(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	ws := newWebSystem(t)

	// The SHOW TIME typed ahead of the login (dial adds its Return)
	// reaches DCL: its prompt, and the one after it.
	c := ws.dial("alice\rSHOW TIME", 100, 30)
	ws.run(c, c.has("$ ", 2))

	if !strings.Contains(c.text(), "Welcome to GOVAX") || !strings.Contains(c.text(), "$ SHOW TIME\n") {
		t.Errorf("no welcome or SHOW TIME:\n%s", c.text())
	}

	// At the window's VT100, the cursor waits after DCL's prompt.
	scr := c.screen(100, 30)
	if row, col := scr.Cursor(); strings.TrimRight(scr.Row(row), " ") != "$" || col != 3 {
		t.Errorf("the cursor is at %d,%d:\n%s", row, col, scr.Picture())
	}

	c.send(t, "WRITE SYS$OUTPUT F$GETJPI(\"\",\"USERNAME\"), \" \", F$GETJPI(\"\",\"TERMINAL\"), \" \", F$MODE()\r")
	ws.run(c, c.has("$ ", 3))

	if !strings.Contains(c.text(), "ALICE        TTW0: INTERACTIVE") {
		t.Errorf("the session:\n%s", c.text())
	}

	if w, p := ws.item("TTW0", "DEVBUFSIZ"), ws.item("TTW0", "TT_PAGE"); w != 100 || p != 30 {
		t.Errorf("TTW0 is %d by %d, want 100 by 30", w, p)
	}

	c.control(t, `{"size":[132,40]}`)
	ws.run(c, func() bool { return ws.item("TTW0", "DEVBUFSIZ") == 132 })

	if p := ws.item("TTW0", "TT_PAGE"); p != 40 {
		t.Errorf("TTW0's page after the resize is %d, want 40", p)
	}

	c.send(t, "WAIT 00:00:30\r")
	ws.run(c, c.has("WAIT 00:00:30", 1))

	// Ctrl/Y: the driver's Interrupt, then DCL's prompt again.
	c.send(t, "\x19")
	ws.run(c, c.has("$ ", 4))

	if !strings.Contains(c.text(), " Interrupt ") {
		t.Errorf("no Ctrl/Y:\n%s", c.text())
	}

	c.send(t, "LOGOUT\r")
	ws.run(c, func() bool { _, _, ended := c.end(); return ended })

	if !strings.Contains(c.text(), "ALICE        logged out at") {
		t.Errorf("no LOGOUT report:\n%s", c.text())
	}

	if states, code, _ := c.end(); states != "loggedout" || code != websocket.CloseNormal {
		t.Errorf("the end: states %q, close %d", states, code)
	}
}

// TestWebTwoUsersAndDrop: two browsers on TTW0 and TTW1; one closed
// mid-command deletes its session, as a dropped SSH connection does,
// and the other goes on.
func TestWebTwoUsersAndDrop(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	ws := newWebSystem(t)

	a := ws.login("ALICE", 80, 24)
	b := ws.login("BOB", 80, 24)

	b.send(t, "WRITE SYS$OUTPUT F$GETJPI(\"\",\"TERMINAL\")\r")
	ws.run(b, b.has("$ ", 2))

	if !strings.Contains(b.text(), "TTW1:") {
		t.Errorf("BOB's session:\n%s", b.text())
	}

	b.send(t, "WAIT 00:00:30\r")
	ws.run(b, b.has("WAIT 00:00:30", 1))

	start := time.Now()

	_ = b.ws.Close()
	ws.run(nil, func() bool { return ws.sessions() == 1 })

	if took := time.Since(start); took > 10*time.Second {
		t.Errorf("the session went %v after its connection", took)
	}

	a.send(t, "WRITE SYS$OUTPUT \"still here\"\r")
	ws.run(a, a.has("still here", 2))
}

// TestWebLoginRefused: a login the system refuses (an account that
// doesn't exist) is told on the page, and the WebSocket closes with
// 1008.
func TestWebLoginRefused(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	ws := newWebSystem(t)

	c := ws.dial("NOBODY", 80, 24)
	ws.run(c, func() bool { _, _, ended := c.end(); return ended })

	if states, code, _ := c.end(); states != "refused" || code != websocket.ClosePolicyViolation {
		t.Errorf("the end: states %q, close %d; the page has:\n%s", states, code, c.text())
	}

	if strings.TrimSpace(c.text()) == "" {
		t.Error("the refusal wasn't written")
	}

	if n := ws.sessions(); n != 0 {
		t.Errorf("%d sessions after a refused login", n)
	}
}
