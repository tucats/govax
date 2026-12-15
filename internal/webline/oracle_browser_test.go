package webline

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tucats/govax/internal/browsertest"
	"github.com/tucats/govax/internal/vtscreen"
)

// The login dialog's oracle in a browser (docs/planning/PHASE-184 - web
// terminal milestone.md, subtask 7, the milestone's item 1): the
// probes' records replayed as runOracle replays them, but typed at the
// page in a real browser as key events, and govax's answers read from
// the bytes the page received. A dialog that ended without a login is
// begun again as a person would: the record's key (Return, or Ctrl/C,
// Ctrl/Y, or Ctrl/Z, which begin VMS's dialog too) at the page, which
// connects again and sends that key. At the end, the page's screen is held
// to vtscreen's picture of the same bytes.

func TestBrowserWeb180Oracle(t *testing.T) {
	t.Parallel()

	runBrowserOracle(t, "web180", nil, "")
}

func TestBrowserWeb180bOracle(t *testing.T) {
	t.Parallel()

	runBrowserOracle(t, "web180b", nil, "")
}

func TestBrowserConn177Oracle(t *testing.T) {
	t.Parallel()

	runBrowserOracle(t, "conn177", []string{"C04"}, "Username: ")
}

// runBrowserOracle replays a probe's record at a browser's page.
func runBrowserOracle(t *testing.T, probe string, only []string, cutLast string) {
	t.Helper()

	b := browsertest.ForTest(t, browsertest.Options{Width: 1000, Height: 700})
	page := &oraclePage{t: t, b: b}

	runOracleWith(t, probe, only, cutLast, func(o *oracle) oracleConn { return page.dial(o) })

	if !page.opened {
		t.Fatal("the replay never opened the page")
	}

	// The page's screen is vtscreen's picture of the bytes it received.
	var size [2]int
	if err := b.Evaluate("govaxTerminal.size()", &size); err != nil {
		t.Fatal(err)
	}

	model := vtscreen.New(size[0], size[1])
	_, _ = model.Write(page.all())

	var picture string
	if err := b.Evaluate("govaxTerminal.picture()", &picture); err != nil {
		t.Fatal(err)
	}

	if want := model.Picture(); picture != want {
		t.Errorf("the page's screen:\n%s\nvtscreen's of the same bytes:\n%s", picture, want)
	}

	browsertest.NoErrors(t, b)
}

// oraclePage is the browser's page the replay types at, one connection
// after another.
type oraclePage struct {
	t      *testing.T
	b      browsertest.Browser
	opened bool

	mu       sync.Mutex
	received []byte // everything the page has received, as far as read
}

// dial is the next connection: the page opened at the first, and at the
// later ones the page as its last connection left it, which the first
// key, a Return, connects again.
func (p *oraclePage) dial(o *oracle) oracleConn {
	if !p.opened {
		if err := p.b.Open("http://" + o.addr + "/"); err != nil {
			p.t.Fatal(err)
		}

		p.opened = true

		if !p.waitState(10*time.Second, "connected") {
			p.t.Fatal("the page didn't connect")
		}
	}

	return &pageConn{page: p, o: o, start: len(p.pull())}
}

// pull reads what the page has received since the last pull, and gives
// everything so far.
func (p *oraclePage) pull() []byte {
	p.mu.Lock()
	defer p.mu.Unlock()

	var r struct {
		Data string `json:"data"`
	}

	if err := p.b.Evaluate(fmt.Sprintf("govaxTerminal.received(%d)", len(p.received)), &r); err != nil {
		p.t.Errorf("reading the page: %v", err)

		return p.received
	}

	for _, c := range r.Data {
		p.received = append(p.received, byte(c))
	}

	return p.received
}

// all is everything the page has received.
func (p *oraclePage) all() []byte { return p.pull() }

// state is the page's connection's state.
func (p *oraclePage) state() string {
	var s string
	if err := p.b.Evaluate("govaxTerminal.connection()", &s); err != nil {
		p.t.Errorf("reading the page: %v", err)
	}

	return s
}

// over reports whether the page's connection has ended.
func (p *oraclePage) over() bool {
	s := p.state()

	return s != "connecting" && s != "connected"
}

// waitState waits up to limit for the page's connection to be in one of
// states.
func (p *oraclePage) waitState(limit time.Duration, states ...string) bool {
	deadline := time.Now().Add(limit)

	for {
		s := p.state()
		for _, want := range states {
			if s == want {
				return true
			}
		}

		if time.Now().After(deadline) {
			return false
		}

		time.Sleep(10 * time.Millisecond)
	}
}

// pageConn is one connection's part of the replay at the page.
type pageConn struct {
	page *oraclePage
	o    *oracle

	mu    sync.Mutex
	start int  // where this connection's bytes begin in the page's
	taken int  // how far they have been taken
	login bool // the login has come
}

// send types keys as key events, in a VT100's modes at power-up. A key
// that begins VMS's login dialog (Return, Ctrl/C, Ctrl/Y, Ctrl/Z) at a
// page whose connection has ended connects again, and is the new
// connection's first key.
func (c *pageConn) send(keys string) {
	modes := vtscreen.New(80, 24).Modes()

	if keys != "" && strings.ContainsRune("\r\x03\x19\x1a", rune(keys[0])) && c.page.over() {
		if err := browsertest.PressKeys(c.page.b, []byte(keys[:1]), modes); err != nil {
			c.page.t.Errorf("typing %q: %v", keys[:1], err)
		}

		if !c.page.waitState(10*time.Second, "connected") {
			c.page.t.Errorf("%q didn't connect the page again", keys[:1])
		}

		keys = keys[1:]
	}

	if err := browsertest.PressKeys(c.page.b, []byte(keys), modes); err != nil {
		c.page.t.Errorf("typing %q: %v", keys, err)
	}
}

// fresh is how many of this connection's bytes haven't been taken.
func (c *pageConn) fresh() int {
	all := c.page.pull()

	c.mu.Lock()
	defer c.mu.Unlock()

	return len(all) - c.start - c.taken
}

func (c *pageConn) collect(n int) []byte {
	limit := oracleRetry + 3*time.Second
	if n == 0 {
		limit = 150 * time.Millisecond
	}

	c.waitFor(limit, func() bool { return c.loggedIn() || (n > 0 && c.fresh() >= n) })

	if n > 0 {
		time.Sleep(50 * time.Millisecond)
	}

	return c.take()
}

// waitFor polls cond until it holds, the connection ends, or limit.
func (c *pageConn) waitFor(limit time.Duration, cond func() bool) {
	deadline := time.Now().Add(limit)

	for !cond() && !c.closed() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
}

func (c *pageConn) loggedIn() bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.login
}

func (c *pageConn) take() []byte {
	all := c.page.pull()

	c.mu.Lock()
	defer c.mu.Unlock()

	from := c.start + c.taken
	c.taken = len(all) - c.start

	return append([]byte(nil), all[from:]...)
}

func (c *pageConn) wrote() bool {
	all := c.page.pull()

	c.mu.Lock()
	defer c.mu.Unlock()

	return len(all) > c.start
}

func (c *pageConn) closed() bool { return c.page.over() }

func (c *pageConn) waitClosed(limit time.Duration) bool {
	c.waitFor(limit, func() bool { return false })

	return c.closed()
}

func (c *pageConn) markLogin() {
	c.mu.Lock()
	c.login = true
	c.mu.Unlock()
}

// hangUp hangs up the logged-in session's line, as its LOGOUT would:
// the page's connection ends, and its next Return logs in again.
func (c *pageConn) hangUp() {
	c.o.mu.Lock()
	l := c.o.line
	c.o.line = nil
	c.o.mu.Unlock()

	if l == nil {
		return
	}

	l.HangUp()

	if !c.page.waitState(10*time.Second, "loggedout", "closed", "refused", "shutdown") {
		c.page.t.Errorf("the page's connection didn't end at the hang-up: %s", c.page.state())
	}
}
