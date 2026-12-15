package browsertest

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sync"
	"time"

	"github.com/tucats/govax/internal/vtscreen"
)

// Terminal scripts through the browser (Phase 179's Decision 17;
// docs/planning/PHASE-184 - web terminal milestone.md, subtask 6).
//
// A Terminal is govax's web terminal, open in a Browser, as the far end a
// terminal script types at: it has the methods of internal/termscript's
// Terminal interface, which it satisfies without importing the package.
// The script's keys reach govax as a person's would: each key a key
// event in the browser, which the page's keyboard turns into the bytes it
// sends. Its output is what the page received (the test hook's
// received), so its capture is the bytes govax sent the browser. The
// page's own emulator answers the host's requests (a DA, a cursor
// position report), so the Terminal tells the script engine not to
// (AnswersItself).
//
// The engine gives Feed bytes, its key names already turned into the
// codes a VT100 sends in its present modes. Feed turns them back into
// keys (keySteps): each code a named key has in the page's present
// modes, which the Terminal follows from the bytes the page received,
// is that key, pressed; the rest is text, typed a key a character.
//
// Whether the session waits for keys (WAIT INPUT, and SYNC at govax) is
// the Host's to say, when the harness knows the line's far end: the
// session's read armed with its output sent, the machine idle, every key
// the page sent taken by the line, and every byte the line sent received
// by the page. Without a Host the Terminal can't know, and a script waits
// for text or quiet, as at a real VMS.
//
// The page connects again when a key that begins VMS's login dialog is
// pressed after its connection has ended, so a script logs in again at
// the same Terminal after a LOGOUT, as at a VMS terminal; its output
// goes on from the page's connection before. Only govax's shutdown ends
// the Terminal's session (Ended).

// A Host is a web line's far end as the harness sees it: govax's side of
// the WebSocket the page is connected to. Any goroutine may call its
// methods.
type Host interface {
	// KeysReceived is how many bytes of keys the line has taken from
	// the page, and BytesSent how many bytes of output it has sent it,
	// since the page was opened.
	KeysReceived() int64
	BytesSent() int64

	// Reading reports whether the page's latest connection waits for
	// keys: its session's read armed, its output all sent, the machine
	// idle; before a login, its dialog waiting for a key; after its end,
	// the page waiting for one to connect again.
	Reading() bool
}

// Terminal is a browser's page as a terminal script's terminal (see
// above). Its methods are for one goroutine, the script engine's, but
// HangUp and Ended, which any may call.
type Terminal struct {
	b    Browser
	host Host

	mu     sync.Mutex
	out    []byte           // the bytes the page has received since base, as far as read
	base   int64            // where out begins in the page's bytes (Restart)
	screen *vtscreen.Screen // the page's modes, followed from out, for Feed
	ended  bool             // hung up, or the browser failed
	err    error            // the browser's first failure
}

// pageCounts is the test hook's view of the bytes that have passed.
type pageCounts struct {
	Received, Sent int64
}

// NewTerminal returns the page open in b as a script's terminal, once
// its connection is up (within 30 seconds). host is the line's far end,
// nil when the harness doesn't know it.
func NewTerminal(b Browser, host Host) (*Terminal, error) {
	deadline := time.Now().Add(30 * time.Second)

	for {
		var state string
		if err := b.Evaluate("govaxTerminal.connection()", &state); err != nil {
			return nil, err
		}

		if state == "connected" {
			break
		}

		if time.Now().After(deadline) {
			return nil, fmt.Errorf("browsertest: the page's connection is %s, not connected", state)
		}

		time.Sleep(20 * time.Millisecond)
	}

	columns, rows, err := pageSize(b)
	if err != nil {
		return nil, err
	}

	return &Terminal{b: b, host: host, screen: vtscreen.New(columns, rows)}, nil
}

// pageSize is the page's screen's size.
func pageSize(b Browser) (columns, rows int, err error) {
	var size [2]int
	if err := b.Evaluate("govaxTerminal.size()", &size); err != nil {
		return 0, 0, err
	}

	return size[0], size[1], nil
}

// fail records the browser's failure, the first: the session is over.
func (t *Terminal) fail(err error) {
	if t.err == nil {
		t.err = err
	}

	t.ended = true
}

// Err is the first failure of the browser the Terminal saw, nil for none.
func (t *Terminal) Err() error {
	t.mu.Lock()
	defer t.mu.Unlock()

	return t.err
}

// Feed types keys at the page (see above).
func (t *Terminal) Feed(keys []byte) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.ended {
		return
	}

	if err := PressKeys(t.b, keys, t.screen.Modes()); err != nil {
		t.fail(err)
	}
}

// PressKeys types keys, the bytes a terminal script would send, at the
// page in b as key events: each code a named key sends in modes m that
// key pressed, the rest typed as text (keySteps).
func PressKeys(b Browser, keys []byte, m vtscreen.Modes) error {
	for _, step := range keySteps(keys, m) {
		var err error

		if step.name != "" {
			err = b.Key(step.name)
		} else {
			err = b.Type(step.text)
		}

		if err != nil {
			return err
		}
	}

	return nil
}

// Restart makes the page's bytes so far no longer the Terminal's: the
// next Output begins with what the page receives from here, as a fresh
// line's would, for a script run after another at the same page (a test
// whose login was a script of its own). The page's modes are kept.
func (t *Terminal) Restart() {
	_ = t.Output()

	t.mu.Lock()
	defer t.mu.Unlock()

	t.base += int64(len(t.out))
	t.out = nil
}

// Output is everything the page has received so far (since Restart).
// The caller reads it and never changes it.
func (t *Terminal) Output() []byte {
	t.mu.Lock()
	defer t.mu.Unlock()

	if !t.ended {
		var r struct {
			Data       string
			Start, End int64
		}

		from := t.base + int64(len(t.out))

		if err := t.b.Evaluate(fmt.Sprintf("govaxTerminal.received(%d)", from), &r); err != nil {
			t.fail(err)
		} else if r.Start > from {
			t.fail(fmt.Errorf("browsertest: the page dropped the bytes from %d to %d", from, r.Start))
		} else {
			fresh := latin1(r.Data)
			t.out = append(t.out, fresh...)

			// The page answers the host itself: the model's answers are
			// thrown away.
			_, _ = t.screen.Write(fresh)
			_ = t.screen.TakeReplies()
		}
	}

	return t.out
}

// latin1 is the test hook's string of bytes, a character a byte, as the
// bytes.
func latin1(s string) []byte {
	b := make([]byte, 0, len(s))

	for _, r := range s {
		b = append(b, byte(r))
	}

	return b
}

// pollEvery is how often a script engine's wait looks at the page again:
// the browser tells the Terminal of nothing, so Changed's channel is a
// timer's.
const pollEvery = 10 * time.Millisecond

// Changed returns a channel closed after pollEvery: the engine then looks
// at the page again.
func (t *Terminal) Changed() <-chan struct{} {
	ch := make(chan struct{})
	time.AfterFunc(pollEvery, func() { close(ch) })

	return ch
}

// KnowsInput reports whether WaitingForInput means anything: whether the
// harness gave a Host.
func (t *Terminal) KnowsInput() bool { return t.host != nil }

// AnswersItself says the page answers the host's requests itself
// (termscript's SelfAnswerer).
func (t *Terminal) AnswersItself() bool { return true }

// WaitingForInput reports that the session waits for keys, and that the
// page and the line have caught up with each other both ways (see above).
func (t *Terminal) WaitingForInput() bool {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.host == nil || t.ended || !t.host.Reading() {
		return false
	}

	sent, keys := t.host.BytesSent(), t.host.KeysReceived()

	var page pageCounts
	if err := t.b.Evaluate(`({Received: govaxTerminal.received(Number.MAX_SAFE_INTEGER).end,
		Sent: govaxTerminal.sent(Number.MAX_SAFE_INTEGER).end})`, &page); err != nil {
		t.fail(err)

		return false
	}

	return page.Received == sent && page.Sent == keys &&
		t.host.Reading() && t.host.BytesSent() == sent && t.host.KeysReceived() == keys
}

// Ended reports that the session is over: govax has shut down, or the
// Terminal hung up, or the browser failed. A page whose connection has
// ended otherwise (a logout, a refusal, the connection lost) isn't: like
// a VMS terminal nobody is logged in at, it takes a Return (or Ctrl/C,
// Ctrl/Y, Ctrl/Z) to begin a login again, as a script's next LOGIN does.
func (t *Terminal) Ended() bool {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.ended {
		return true
	}

	var state string
	if err := t.b.Evaluate("govaxTerminal.connection()", &state); err != nil {
		t.fail(err)

		return true
	}

	return state == "shutdown"
}

// HangUp ends the session as closing the tab would: the page goes, and
// with it the WebSocket, which govax sees as the line's loss.
func (t *Terminal) HangUp() {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.ended {
		return
	}

	t.ended = true

	_ = t.b.Open("about:blank")
}

// Picture is the page's screen in vtscreen's picture form.
func (t *Terminal) Picture() (string, error) {
	var p string
	err := t.b.Evaluate("govaxTerminal.picture()", &p)

	return p, err
}

// Resize makes the page's screen columns wide and rows long, as a person
// would: by resizing the window until the page fits that many characters
// in it (termscript's Resizer, a script's SET SIZE). The page tells the
// host the new size, as on any resize.
func (t *Terminal) Resize(columns, rows int) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	if err := ResizeScreen(t.b, columns, rows); err != nil {
		return err
	}

	t.screen = vtscreen.New(columns, rows)
	_, _ = t.screen.Write(t.out)
	_ = t.screen.TakeReplies()

	return nil
}

// ResizeScreen resizes b's window until the page's screen is columns by
// rows, within 10 tries, measuring a character's cell from the page each
// time: the window's size for a screen's size depends on the font's
// size, the status bar, and the browser.
func ResizeScreen(b Browser, columns, rows int) error {
	type metrics struct {
		AreaWidth, AreaHeight, InnerWidth, InnerHeight float64
		Columns, Rows                                  int
	}

	measure := func() (metrics, error) {
		var m metrics

		err := b.Evaluate(`(() => {
			const a = document.querySelector("#area");
			const [c, r] = govaxTerminal.size();
			return {AreaWidth: a.clientWidth, AreaHeight: a.clientHeight,
				InnerWidth: innerWidth, InnerHeight: innerHeight, Columns: c, Rows: r};
		})()`, &m)

		return m, err
	}

	for range 10 {
		m, err := measure()
		if err != nil {
			return err
		}

		if m.Columns == columns && m.Rows == rows {
			return nil
		}

		if m.Columns == 0 || m.Rows == 0 {
			return errors.New("browsertest: the page has no screen to measure")
		}

		// A cell's size, as the page fits the area (whole cells): the
		// area holds Columns cells and less than one more. Half a cell
		// more than the cells asked for lands between the two.
		cellWidth, cellHeight := m.AreaWidth/(float64(m.Columns)+0.5), m.AreaHeight/(float64(m.Rows)+0.5)
		width := m.InnerWidth - m.AreaWidth + (float64(columns)+0.5)*cellWidth
		height := m.InnerHeight - m.AreaHeight + (float64(rows)+0.5)*cellHeight

		if err := b.Resize(int(math.Round(width)), int(math.Round(height))); err != nil {
			return err
		}

		// The page follows the window at its next frame.
		before := [2]int{m.Columns, m.Rows}
		deadline := time.Now().Add(2 * time.Second)

		for time.Now().Before(deadline) {
			c, r, err := pageSize(b)
			if err != nil {
				return err
			}

			if [2]int{c, r} != before {
				break
			}

			time.Sleep(20 * time.Millisecond)
		}
	}

	c, r, err := pageSize(b)
	if err != nil {
		return err
	}

	if c != columns || r != rows {
		return fmt.Errorf("browsertest: the page's screen is %d by %d, not %d by %d, after 10 resizes", c, r, columns, rows)
	}

	return nil
}

// A keyStep is one thing a person does at the page: press the key name,
// or type text, a key a character.
type keyStep struct {
	name, text string
}

// preferredNames are the names chosen for a code that several keys send
// (Return and the keypad's Enter in numeric mode; CTRL/I and Tab).
var preferredNames = []string{"RETURN", "TAB", "ESCAPE", "DELETE", "BACKSPACE", "LINEFEED"}

// keySteps splits keys, the bytes a script typed, into steps (see the
// file's comment): each code a named key sends in modes m, the longest
// first, is that key, and the rest is text. A key whose code is one
// printable character (the keypad's digits in numeric mode, SPACE) is
// typed as that character, which sends the same byte.
func keySteps(keys []byte, m vtscreen.Modes) []keyStep {
	codes := map[string]string{}
	longest := 0

	names := vtscreen.KeyNames()
	slices.SortStableFunc(names, func(a, b string) int {
		ia, ib := slices.Index(preferredNames, a), slices.Index(preferredNames, b)
		if ia < 0 {
			ia = len(preferredNames)
		}

		if ib < 0 {
			ib = len(preferredNames)
		}

		return ia - ib
	})

	for _, name := range names {
		code, err := vtscreen.KeyCode(name, m)
		if err != nil || len(code) == 0 || len(code) == 1 && code[0] >= ' ' && code[0] < 0x7F {
			continue
		}

		if _, taken := codes[string(code)]; !taken {
			codes[string(code)] = name
			longest = max(longest, len(code))
		}
	}

	var (
		steps []keyStep
		text  []rune
	)

	flush := func() {
		if len(text) > 0 {
			steps = append(steps, keyStep{text: string(text)})
			text = nil
		}
	}

next:
	for i := 0; i < len(keys); {
		for n := min(longest, len(keys)-i); n > 0; n-- {
			if name, ok := codes[string(keys[i:i+n])]; ok {
				flush()
				steps = append(steps, keyStep{name: name})
				i += n

				continue next
			}
		}

		text = append(text, rune(keys[i]))
		i++
	}

	flush()

	return steps
}
