package webline

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tucats/govax/internal/websocket"
)

// Line is a browser's terminal session as a terminal line
// (docs/planning/PHASE-179 - web terminal plan and server.md, Decisions 3
// and 6): the keys typed in the browser come in, and what is written goes
// out to it. It has the methods of internal/corevms's KeyLine (a Line
// whose keys are pushed to the terminal driver), so a Terminal made on it
// is driven by govax's own driver, which echoes and edits; and
// Controller, so its unit is a browser's, TTW.
//
// The wire (Decision 3): a binary message carries the terminal's bytes,
// keys from the browser and output to it. A text message carries a
// control message, a small JSON object: from the browser {"size":[columns,
// rows]} (at the start and after each resize) and {"type":"vt100"}; to the
// browser {"state":"loggedout"} and the like, for the page's status bar.
//
// Before the login, the keys are the login dialog's: Config.Dialog reads
// them with ReadKeys. Those it leaves, typed ahead, go to the terminal
// driver once the login has given the line its handlers (SetKeys).
//
// Three goroutines use a Line: the connection's, which reads the
// browser's messages and pushes the keys (pump); the terminal driver's
// drain, which writes; and the machine's, which hangs it up and asks its
// size. Everything they share is under mu or atomic.
type Line struct {
	address string
	ws      *websocket.Conn
	conn    net.Conn

	// pushing is held while keys go to the driver, so the keys SetKeys
	// hands over (those that came before it) reach the driver before any
	// the pump delivers afterwards.
	pushing sync.Mutex

	mu       sync.Mutex
	username string
	columns  int
	rows     int
	termType string

	// keys and hangUp are the driver's functions (SetKeys); held, the keys
	// that came before them; ended, that the connection has gone.
	keys   func([]byte)
	hangUp func()
	held   []byte
	ended  bool

	// arrived is signalled when keys come or the line ends, for ReadKeys.
	arrived chan struct{}

	// wake is the System's wake-up (SetWakeUp).
	wake atomic.Pointer[func()]

	// resized is set by a size message after the login, until the machine
	// takes it (TakeResize).
	resized atomic.Bool

	// hung is set once the line has hung up, from either end, and hungUp
	// closed then. Output is thrown away from then on.
	hung   atomic.Bool
	hungUp chan struct{}

	// answered counts the pongs that have come, for the keep-alive.
	answered atomic.Uint64

	// keysIn and bytesOut count the bytes of keys the browser has sent
	// and of output sent to it, for a test harness that asks whether the
	// two ends have caught up (KeysReceived, BytesSent).
	keysIn, bytesOut atomic.Int64

	// dialogReading is set while the login dialog waits in ReadKeys with
	// no keys held (DialogReading).
	dialogReading atomic.Bool

	// writeLimit is how long one write to the browser may take (send).
	writeLimit time.Duration

	// shutdown, the server's, is set once the server has closed: a line
	// hung up after it is the system's shutdown, which the page is told
	// of as such (HangUp).
	shutdown *atomic.Bool

	closeOnce sync.Once
}

// The largest size a browser may give (columns and rows): VMS's limits
// for a terminal's width and page length. A larger one is taken as the
// largest.
const (
	maxColumns = 511
	maxRows    = 255
)

// defaultType is the terminal type a line has until the page names one:
// the emulator is a VT100.
const defaultType = "vt100"

// webController is the controller a browser's line takes its unit from:
// corevms's WebController, written here since webline knows nothing of
// corevms.
const webController = "TTW"

// ErrHungUp is ReadKeys's error once the line has hung up.
var ErrHungUp = errors.New("webline: the line has hung up")

// ErrTimeout is ReadKeys's error when no key came in time.
var ErrTimeout = errors.New("webline: no key came in time")

// newLine returns the Line of a connection from address, each write to
// it allowed writeLimit; its WebSocket is given when the upgrade has made
// it (attach).
func newLine(address string, writeLimit time.Duration) *Line {
	return &Line{
		address: address, termType: defaultType, writeLimit: writeLimit,
		arrived: make(chan struct{}, 1), hungUp: make(chan struct{}),
	}
}

// send writes one frame to the browser with write, within writeLimit. A
// browser that stops reading, its connection open, would otherwise hold
// a write (and every write after it: the keep-alive's ping, the close
// frame of a hang-up) for ever once the network's buffers were full. A
// write that fails, in time or otherwise, leaves the frame half sent, so
// the connection is closed, and its reader sees the loss (lost).
func (l *Line) send(write func() error) error {
	if l.writeLimit > 0 {
		_ = l.conn.SetWriteDeadline(time.Now().Add(l.writeLimit))
	}

	err := write()
	if err != nil && !errors.Is(err, websocket.ErrClosed) {
		_ = l.conn.Close()
	}

	return err
}

// attach gives the line its WebSocket and the connection under it.
func (l *Line) attach(ws *websocket.Conn, conn net.Conn) {
	l.ws, l.conn = ws, conn
}

// pong is the WebSocket's OnPong: the keep-alive's question answered.
func (l *Line) pong([]byte) { l.answered.Add(1) }

// Username is the account the line logged in as, uppercased; "" before
// the login dialog has given it.
func (l *Line) Username() string {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.username
}

// Address is the browser's address, without its port.
func (l *Line) Address() string { return l.address }

// Controller names the browsers' terminal controller, TTW (corevms's
// controllerLine).
func (l *Line) Controller() string { return webController }

// Read is the end of the input: the keys come through SetKeys's
// function, and nothing reads the line itself.
func (l *Line) Read([]byte) (int, error) { return 0, io.EOF }

// Write sends p to the browser as a binary message, until the line hangs
// up. A write that fails (the connection has gone) loses p; the
// connection's goroutine sees the loss.
func (l *Line) Write(p []byte) (int, error) {
	if l.hung.Load() || len(p) == 0 {
		return len(p), nil
	}

	if l.send(func() error { return l.ws.WriteMessage(websocket.BinaryMessage, p) }) == nil {
		l.bytesOut.Add(int64(len(p)))
	}

	return len(p), nil
}

// KeysReceived is how many bytes of keys the browser has sent the line.
// Any goroutine may call it.
//
// A key is counted once it has reached the driver (or is held for it).
func (l *Line) KeysReceived() int64 { return l.keysIn.Load() }

// BytesSent is how many bytes of output the line has sent the browser.
// Any goroutine may call it.
func (l *Line) BytesSent() int64 { return l.bytesOut.Load() }

// Size is the browser's window, in characters: columns and rows, or 0, 0
// when it gave none.
func (l *Line) Size() (columns, rows int) {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.columns, l.rows
}

// TakeResize reports whether the window has changed size since the last
// call: the machine gives the terminal its new size when it does.
func (l *Line) TakeResize() bool { return l.resized.Swap(false) }

// Type is the page's name for its terminal, "vt100" unless it gave
// another.
func (l *Line) Type() string {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.termType
}

// SetWakeUp gives the line the System's wake-up, called after keys come,
// when the window changes, and when the connection goes.
func (l *Line) SetWakeUp(wake func()) {
	if wake == nil {
		l.wake.Store(nil)

		return
	}

	l.wake.Store(&wake)
}

func (l *Line) wakeUp() {
	if wake := l.wake.Load(); wake != nil {
		(*wake)()
	}
}

// SetKeys gives the line its Terminal's key and hang-up handlers, with
// the keys that came before (those typed ahead of the login), and the
// hang-up if the connection has gone.
func (l *Line) SetKeys(keys func([]byte), hangUp func()) {
	l.pushing.Lock()
	l.mu.Lock()
	l.keys, l.hangUp = keys, hangUp
	held, ended := l.held, l.ended
	l.held = nil
	l.mu.Unlock()

	if len(held) > 0 && keys != nil {
		keys(held)
	}

	l.pushing.Unlock()

	if ended && hangUp != nil {
		hangUp()
	}
}

// ReadKeys is the login dialog's read: the keys that have come and not
// yet been read, waiting up to timeout for some (for ever if timeout is
// 0). It fails with ErrHungUp once the line has hung up and with
// ErrTimeout when no key came. Only the dialog calls it, before the login.
func (l *Line) ReadKeys(timeout time.Duration) ([]byte, error) {
	var expired <-chan time.Time

	if timeout > 0 {
		t := time.NewTimer(timeout)
		defer t.Stop()

		expired = t.C
	}

	return l.readKeys(expired)
}

// readKeys is ReadKeys with the wait's end given as a channel: the read
// fails with ErrTimeout when expired receives (never, if it is nil). The
// login dialog's, whose clock may be a test's (Config.Clock).
func (l *Line) readKeys(expired <-chan time.Time) ([]byte, error) {
	for {
		l.mu.Lock()
		held, ended := l.held, l.ended
		l.held = nil
		l.mu.Unlock()

		if len(held) > 0 {
			return held, nil
		}

		if ended || l.hung.Load() {
			return nil, ErrHungUp
		}

		l.dialogReading.Store(true)

		select {
		case <-l.arrived:
		case <-l.hungUp:
		case <-expired:
			l.dialogReading.Store(false)

			return nil, ErrTimeout
		}

		l.dialogReading.Store(false)
	}
}

// DialogReading reports whether the login dialog waits for keys, none
// held: a test harness's question (multitest's Web), whether the page's
// next key is awaited. Any goroutine may call it.
func (l *Line) DialogReading() bool {
	if !l.dialogReading.Load() {
		return false
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	return len(l.held) == 0
}

// takeKeys is the keys that have come and not yet been read, without
// waiting: the dialog's, during a check.
func (l *Line) takeKeys() []byte {
	l.mu.Lock()
	defer l.mu.Unlock()

	held := l.held
	l.held = nil

	return held
}

// UnreadKeys gives back keys ReadKeys returned that the dialog didn't
// use (those typed after its last Return): they come first in the next
// read, or go to the terminal driver as type-ahead, as VMS keeps what is
// typed ahead of the login.
func (l *Line) UnreadKeys(keys []byte) {
	if len(keys) == 0 {
		return
	}

	l.mu.Lock()
	l.held = append(append([]byte(nil), keys...), l.held...)
	l.mu.Unlock()

	l.signal()
}

// signal tells ReadKeys that something has come.
func (l *Line) signal() {
	select {
	case l.arrived <- struct{}{}:
	default:
	}
}

// deliver gives keys to the driver, or holds them until it has a keys
// function (for the dialog's ReadKeys, and as type-ahead). The pump's.
func (l *Line) deliver(keys []byte) {
	l.pushing.Lock()
	l.mu.Lock()

	push := l.keys
	if push == nil {
		l.held = append(l.held, keys...)
	}

	l.mu.Unlock()

	if push != nil {
		push(keys)
	} else {
		l.signal()
	}

	l.pushing.Unlock()
	l.wakeUp()

	// Counted once the driver has them and the system is woken, so a
	// harness that sees as many keys here as the page sent knows each has
	// reached the driver (KeysReceived).
	l.keysIn.Add(int64(len(keys)))
}

// control is a control message from the browser (Decision 3); a field
// the message doesn't have is nil or "".
type control struct {
	Size []int  `json:"size"`
	Type string `json:"type"`
}

// maxTypeName is the longest terminal type a page may give.
const maxTypeName = 32

// handleControl acts on a text message from the browser. One it can't
// read is ignored, as a terminal ignores an escape sequence it doesn't
// know.
func (l *Line) handleControl(text []byte) {
	var c control
	if json.Unmarshal(text, &c) != nil {
		return
	}

	if len(c.Size) == 2 && c.Size[0] > 0 && c.Size[1] > 0 {
		l.mu.Lock()
		l.columns, l.rows = min(c.Size[0], maxColumns), min(c.Size[1], maxRows)
		loggedIn := l.keys != nil
		l.mu.Unlock()

		// Before the login, the size is the one the terminal starts with;
		// after it, a change the machine takes.
		if loggedIn {
			l.resized.Store(true)
			l.wakeUp()
		}
	}

	if c.Type != "" && len(c.Type) <= maxTypeName && printable(c.Type) {
		l.mu.Lock()
		l.termType = c.Type
		l.mu.Unlock()
	}
}

// printable reports whether s is all printable ASCII.
func printable(s string) bool {
	for i := range len(s) {
		if s[i] < ' ' || s[i] > '~' {
			return false
		}
	}

	return true
}

// stateMessage is the text message that tells the page what has become
// of its session ({"state":"loggedout"}, ...), for its status bar.
func stateMessage(state string) []byte {
	msg, _ := json.Marshal(struct {
		State string `json:"state"`
	}{state})

	return msg
}

// pump reads the browser's messages until the connection ends: binary
// messages are keys, text messages control. Its end, however it comes, is
// the line's loss (lost).
func (l *Line) pump() {
	defer l.lost()

	for {
		kind, data, err := l.ws.ReadMessage()
		if err != nil {
			return
		}

		switch kind {
		case websocket.BinaryMessage:
			if len(data) > 0 {
				l.deliver(data)
			}
		case websocket.TextMessage:
			l.handleControl(data)
		}
	}
}

// lost is the connection's end, seen by the connection's goroutine: the
// line hangs up, and the driver is told.
//
// The line is marked hung up before anything can learn that the
// connection has gone. The login dialog's ReadKeys fails once ended is
// set, and the server then asks HungUp to tell a line that was lost from
// a dialog that ended by itself, which it must refuse: with the mark made
// afterwards, a dialog that ran between the two steps had its lost line
// refused, and the connection was left open for closeGrace.
func (l *Line) lost() {
	first := !l.hung.Swap(true)

	l.mu.Lock()
	l.ended = true
	hangUp := l.hangUp
	l.mu.Unlock()

	// govax's own hang-up came first: the driver has been told, and the
	// connection is closed when the browser answers, or at closeGrace.
	if !first {
		l.signal()

		return
	}

	close(l.hungUp)

	_ = l.conn.Close()

	l.signal()

	if hangUp != nil {
		hangUp()
	}

	l.wakeUp()
}

// HangUp drops the line from govax's end (the session on it is over):
// the page is told it has logged out, the WebSocket closes normally, and
// the driver is told. After the server's Close, the session's end is the
// system's shutdown: the page is told "shutdown", and the close code is
// 1001, the server going away.
func (l *Line) HangUp() {
	if l.shutdown != nil && l.shutdown.Load() {
		l.goingAway()

		return
	}

	l.end("loggedout", websocket.CloseNormal)
}

// goingAway hangs the line up for the server's going: "shutdown", then
// close code 1001.
func (l *Line) goingAway() {
	l.end("shutdown", websocket.CloseGoingAway)
}

// end hangs the line up from govax's end: the page told state, the
// close frame with code, the connection closed once the browser has
// answered or after closeGrace, and the driver told.
func (l *Line) end(state string, code int) {
	if l.hung.Swap(true) {
		return
	}

	close(l.hungUp)

	l.close(state, code)

	l.mu.Lock()
	hangUp := l.hangUp
	l.mu.Unlock()

	if hangUp != nil {
		hangUp()
	}

	l.wakeUp()
}

// HungUp reports whether the line has hung up, from either end.
func (l *Line) HungUp() bool { return l.hung.Load() }

// close tells the page state and sends the close frame with code, and
// closes the connection, once: at once if the browser answers (the
// pump's ReadMessage closes it when the answer comes), else after
// closeGrace.
//
// Nothing here waits on the browser. HangUp is called on the machine's
// goroutine, and a browser that has stopped reading would hold each
// write until its deadline (writeLimit, 90 seconds by default), the
// whole system with it (the security review of docs/planning/PHASE-184
// - web terminal milestone.md). So the frames are written on a goroutine
// of their own, and the connection is closed at closeGrace from now
// whatever the browser has done, which ends the writes still waiting.
func (l *Line) close(state string, code int) {
	l.closeOnce.Do(func() {
		time.AfterFunc(closeGrace, func() { _ = l.conn.Close() })

		go func() {
			if state != "" {
				_ = l.send(func() error { return l.ws.WriteMessage(websocket.TextMessage, stateMessage(state)) })
			}

			_ = l.send(func() error { return l.ws.WriteClose(code, "") })
		}()
	})
}

// refuse ends a session that won't log in: text on a line of its own, the
// page told, and the line hung up with close code 1008.
func (l *Line) refuse(text string) {
	if text != "" {
		_, _ = l.Write([]byte(text + "\r\n"))
	}

	l.end("refused", websocket.ClosePolicyViolation)
}
