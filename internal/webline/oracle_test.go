package webline

import (
	"bytes"
	"fmt"
	"net"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tucats/govax/internal/breakin"
	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/websocket"
)

// The login dialog's oracle (docs/planning/PHASE-180 - web login
// dialog.md, subtask 6): the probes' records of VMS 7.1's dialog at the
// simh VAX's console (testdata/web180, testdata/web180b, and conn177's
// C04), replayed at a web line piece by piece, each piece's keys typed
// and govax's answer held to the bytes VMS sent after them.
//
// Where the two differ by design (Decisions 3 and 7):
//
//   - After a good password the dialog ends at its CR LF: VMS's LOGIN
//     messages, the welcome, the terminal inquiries, and the session are
//     DCL's, not the dialog's, so a login's piece is held only to its
//     first CR LF, and the pieces after it, the session's, are passed
//     over until the record's "logged out at".
//   - A dialog that ends without a login leaves VMS's console with no
//     dialog, and hangs a web line up. Where the record's next piece
//     starts a dialog (its output begins with the bell), the oracle
//     waits for govax's line to hang up and opens a new connection, as
//     the page will.
//
// The records' timings aren't kept: the pieces are typed one after
// another, and govax's LGI_RETRY_TMO is shortened (oracleRetry) so that
// a prompt left unanswered times out within the test.

// oracleRetry is the oracle's LGI_RETRY_TMO: long enough for a case's
// keys to be typed, short enough for a timeout to come soon.
const oracleRetry = 2 * time.Second

// vaxAnnouncement is the simh VAX's SYS$ANNOUNCE as its dialog showed it.
const vaxAnnouncement = "        Welcome to OpenVMS (TM) VAX Operating System, Version V7.1    "

// oraclePasswords are the probes' accounts and their passwords: the
// throwaway accounts' as the scripts typed them, SYSTEM's a stand-in for
// the one the probe's operator typed (TYPE PASSWORD SYSTEM).
var oraclePasswords = map[string]string{
	"W180":   "W180Q4XJ9P",
	"C177":   "C177Q7ZK3W",
	"SYSTEM": "PW-SYSTEM",
}

func TestWeb180Oracle(t *testing.T) {
	t.Parallel()

	runOracle(t, "web180", nil, "")
}

func TestWeb180bOracle(t *testing.T) {
	t.Parallel()

	runOracle(t, "web180b", nil, "")
}

// TestConn177Oracle: C04, its logins typed by the script, up to the
// hand-over that ends it, whose keys the record doesn't have.
func TestConn177Oracle(t *testing.T) {
	t.Parallel()

	runOracle(t, "conn177", []string{"C04"}, "Username: ")
}

// runOracle replays probe's record at a server with the dialog: its
// cases (or only those named), the last piece of the last held only up
// to cutLast's first appearance when it is given.
func runOracle(t *testing.T, probe string, only []string, cutLast string) {
	t.Helper()

	runOracleWith(t, probe, only, cutLast, func(o *oracle) oracleConn { return dialOracle(o.t, o.addr) })
}

// runOracleWith is runOracle with dial making each connection: a
// WebSocket of the test's own (runOracle), or a browser's page
// (TestBrowserWeb180Oracle). It returns the oracle, its replay done.
func runOracleWith(t *testing.T, probe string, only []string, cutLast string, dial func(o *oracle) oracleConn) *oracle {
	t.Helper()

	record, err := termscript.ReadRecord(filepath.Join("..", "..", "testdata", probe, "vax", probe+".capture"))
	if err != nil {
		t.Fatal(err)
	}

	logins := make(chan string, 1)
	o := &oracle{t: t, logins: logins, state: inSession, dial: dial}

	checker, err := breakin.New(breakin.Config{
		Delay: time.Millisecond,
		// The probes' failures at the console, which VMS always allows,
		// would make govax's address an intruder.
		Rules: breakin.Rules{Limit: 1000},
		Authenticate: func(username, password string) breakin.Result {
			want, ok := oraclePasswords[username]

			switch {
			case !ok:
				return breakin.UnknownUser
			case password != want:
				return breakin.WrongPassword
			}

			return breakin.OK
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	_, o.addr = start(t, Config{
		Checker:      checker,
		Announcement: func() string { return vaxAnnouncement },
		RetryTimeout: oracleRetry,
		Login: func(l *Line) error {
			o.mu.Lock()
			o.line = l
			o.mu.Unlock()

			logins <- l.Username()
			o.loggedIn()

			return nil
		},
	})

	cases := record.Cases
	if only != nil {
		cases = nil

		for _, id := range only {
			cases = append(cases, record.Case(id))
		}
	}

	for ci, c := range cases {
		for pi, p := range c.Pieces {
			want := p.Output
			if cutLast != "" && ci == len(cases)-1 && pi == len(c.Pieces)-1 {
				if i := bytes.Index(want, []byte(cutLast)); i >= 0 {
					want = want[:i+len(cutLast)]
				}
			}

			if err := o.piece(p, want); err != nil {
				t.Fatalf("%s case %s, piece %d (%s): %v", probe, c.ID, pi+1, p.Sent, err)
			}
		}
	}

	o.hangUp()

	return o
}

// The oracle's states.
const (
	// inSession: a session is logged in (the record's, before its first
	// logout, or after a login): its pieces are DCL's, passed over.
	inSession = iota

	// inDialog: a connection is open, with a dialog or none yet.
	inDialog

	// idle: no connection; the next piece's keys open one.
	idle
)

// oracle is a replay in progress.
type oracle struct {
	t      *testing.T
	addr   string
	logins chan string
	state  int

	// dial makes a connection.
	dial func(o *oracle) oracleConn

	mu     sync.Mutex // over client and line, which Login reaches
	client oracleConn
	line   *Line // the last login's line
}

// oracleConn is a connection the oracle types at: a WebSocket of its own
// (oracleClient) or a browser's page.
type oracleConn interface {
	// send types keys.
	send(keys string)

	// collect waits until n bytes have come (then a moment more), the
	// login has, the connection ends, or a timeout's time passes, and
	// takes what came.
	collect(n int) []byte

	// take is what has come and not been taken.
	take() []byte

	// wrote reports whether the server has sent anything.
	wrote() bool

	// closed reports whether the connection has ended; waitClosed waits
	// up to limit for it to.
	closed() bool
	waitClosed(limit time.Duration) bool

	// markLogin says the login has come: nothing more is the dialog's.
	markLogin()

	// hangUp ends the connection.
	hangUp()
}

// loggedIn tells the connection's collect that its login has come:
// nothing more of the piece's answer is the dialog's.
func (o *oracle) loggedIn() {
	o.mu.Lock()
	c := o.client
	o.mu.Unlock()

	c.markLogin()
}

func (c *oracleClient) markLogin() {
	c.mu.Lock()
	c.login = true
	c.more.Broadcast()
	c.mu.Unlock()
}

func (c *oracleClient) hangUp() { _ = c.ws.Close() }

// piece replays one piece: its keys typed, govax's answer held to want.
func (o *oracle) piece(p termscript.RecordPiece, want []byte) error {
	if o.state == inSession {
		if bytes.Contains(p.Output, []byte("logged out at")) {
			o.hangUp()
			o.state = idle
		}

		return nil
	}

	keys, err := pieceKeys(p)
	if err != nil {
		return err
	}

	starts := bytes.HasPrefix(want, []byte("\a\n"))

	if o.state == inDialog && starts && o.client.wrote() {
		// VMS's dialog had ended, its console left with no dialog: govax's
		// line must have hung up, or do so once its timer runs out.
		if !o.client.waitClosed(oracleRetry + 3*time.Second) {
			return fmt.Errorf("the record starts a new dialog, but govax's line is still up, having written %q",
				o.client.take())
		}

		o.state = idle
	}

	if o.state == idle {
		c := o.dial(o)

		o.mu.Lock()
		o.client = c
		o.mu.Unlock()

		o.state = inDialog
	}

	o.client.send(keys)

	got := o.client.collect(len(want))

	select {
	case name := <-o.logins:
		// The dialog ends at the password's CR LF; the rest is the
		// session's (Decision 3).
		if i := bytes.Index(want, []byte("\r\n")); i >= 0 {
			want = want[:i+2]
		}

		if string(got) != string(want) {
			return fmt.Errorf("the login as %s wrote %q, VMS %q", name, got, want)
		}

		o.state = inSession

		return nil
	default:
	}

	if string(got) != string(want) {
		return fmt.Errorf("govax wrote %q, VMS %q", got, want)
	}

	if o.client.closed() {
		o.state = idle
	}

	return nil
}

// hangUp closes the oracle's connection, if it has one.
func (o *oracle) hangUp() {
	o.mu.Lock()
	c := o.client
	o.client = nil
	o.mu.Unlock()

	// Unlocked: a browser's page hangs up the login's line, which it
	// reads under mu.
	if c != nil {
		c.hangUp()
	}
}

// pieceKeys are the keys a piece typed: its Keys, or for what a capture
// doesn't spell out, a KEY's control key and a TYPE PASSWORD's stand-in.
func pieceKeys(p termscript.RecordPiece) (string, error) {
	if p.Keys != "" {
		return p.Keys, nil
	}

	word, rest, _ := strings.Cut(p.Sent, " ")

	switch {
	case word == "KEY" && len(rest) == 6 && strings.HasPrefix(rest, "CTRL/"):
		return string(rest[5] - '@'), nil
	case word == "TYPE" && strings.HasPrefix(rest, "PASSWORD "):
		account := strings.TrimPrefix(rest, "PASSWORD ")
		if pw, ok := oraclePasswords[account]; ok {
			return pw + "\r", nil
		}
	}

	return "", fmt.Errorf("no keys for %q", p.Sent)
}

// oracleClient is the oracle's browser: its WebSocket, and what the
// server has sent and not yet been taken.
type oracleClient struct {
	ws *websocket.Conn

	mu     sync.Mutex
	more   *sync.Cond
	output []byte
	ended  bool

	// any says something has come; login, that the login has.
	any, login bool
}

// wrote reports whether the server has sent anything: a dialog begun.
func (c *oracleClient) wrote() bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.any
}

// dialOracle opens a terminal at addr.
func dialOracle(t *testing.T, addr string) *oracleClient {
	t.Helper()

	tcp, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = tcp.Close() })

	ws, err := websocket.Dial(tcp, websocket.DialOptions{Host: addr, Path: terminalPath}, websocket.Options{})
	if err != nil {
		t.Fatal(err)
	}

	c := &oracleClient{ws: ws}
	c.more = sync.NewCond(&c.mu)

	go func() {
		for {
			kind, data, err := ws.ReadMessage()

			c.mu.Lock()

			if err != nil {
				c.ended = true
				c.more.Broadcast()
				c.mu.Unlock()

				return
			}

			if kind == websocket.BinaryMessage {
				c.output = append(c.output, data...)
				c.any = true
				c.more.Broadcast()
			}

			c.mu.Unlock()
		}
	}()

	return c
}

func (c *oracleClient) send(keys string) {
	_ = c.ws.WriteMessage(websocket.BinaryMessage, []byte(keys))
}

// collect waits until n bytes have come (then a moment more, for any
// beyond them), the connection ends, or a timeout's time has passed, and
// takes what came.
func (c *oracleClient) collect(n int) []byte {
	limit := oracleRetry + 3*time.Second
	if n == 0 {
		limit = 150 * time.Millisecond
	}

	c.waitFor(limit, func() bool { return c.login || (len(c.output) >= n && n > 0) })

	if n > 0 {
		c.waitFor(50*time.Millisecond, func() bool { return false })
	}

	return c.take()
}

// waitFor waits until cond (checked under mu), the connection's end, or
// limit.
func (c *oracleClient) waitFor(limit time.Duration, cond func() bool) bool {
	timer := time.AfterFunc(limit, func() {
		c.mu.Lock()
		c.more.Broadcast()
		c.mu.Unlock()
	})
	defer timer.Stop()

	deadline := time.Now().Add(limit)

	c.mu.Lock()
	defer c.mu.Unlock()

	for !cond() && !c.ended && time.Now().Before(deadline) {
		c.more.Wait()
	}

	return cond()
}

// waitClosed waits up to limit for the connection to end, and reports
// whether it has.
func (c *oracleClient) waitClosed(limit time.Duration) bool {
	c.waitFor(limit, func() bool { return c.ended })

	return c.closed()
}

func (c *oracleClient) closed() bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.ended
}

// take is what has come and not been taken.
func (c *oracleClient) take() []byte {
	c.mu.Lock()
	defer c.mu.Unlock()

	out := c.output
	c.output = nil

	return out
}
