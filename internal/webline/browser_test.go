package webline_test

import (
	"bytes"
	"fmt"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tucats/govax/internal/browsertest"
	"github.com/tucats/govax/internal/webline"
)

// The page in a real browser (docs/planning/PHASE-182 - web browser
// under test.md), driven by internal/browsertest and skipped where there
// is no browser. These tests put the page in front of a fake host: a
// server whose dialog logs in at once and whose "session" is the test,
// which reads the keys the page sends and writes what the page shows.
// The tests with a whole system are system_test.go's kind, further down.

// fakeHost is a web server whose sessions the test plays.
type fakeHost struct {
	url   string
	lines chan *webline.Line
}

// newFakeHost starts a server whose login dialog asks nothing and whose
// Login hands each line to the test.
func newFakeHost(t *testing.T) *fakeHost {
	t.Helper()

	h := &fakeHost{lines: make(chan *webline.Line, 4)}

	srv, err := webline.New(webline.Config{
		Dialog: func(*webline.Line) (string, error) { return "TEST", nil },
		Login: func(l *webline.Line) error {
			h.lines <- l

			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	go func() { _ = srv.Serve(l) }()

	t.Cleanup(func() { _ = srv.Close() })

	h.url = "http://" + l.Addr().String() + "/"

	return h
}

// hostSession is one line at the fake host: the keys the page sent.
type hostSession struct {
	line *webline.Line

	mu   sync.Mutex
	keys bytes.Buffer
}

// session waits for the page's connection and takes its keys.
func (h *fakeHost) session(t *testing.T) *hostSession {
	t.Helper()

	select {
	case l := <-h.lines:
		s := &hostSession{line: l}
		l.SetKeys(func(k []byte) {
			s.mu.Lock()
			s.keys.Write(k)
			s.mu.Unlock()
		}, nil)

		return s
	case <-time.After(10 * time.Second):
		t.Fatal("the page didn't connect")
	}

	return nil
}

// received is what the page has sent.
func (s *hostSession) received() string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.keys.String()
}

// eventually waits up to 10 seconds for cond, failing the test with
// what's wrong otherwise (the last of what's message).
func eventually(t *testing.T, what func() string, cond func() bool) {
	t.Helper()

	deadline := time.Now().Add(10 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("it didn't come: %s", what())
		}

		time.Sleep(10 * time.Millisecond)
	}
}

// pageString is a string the page's test hook gives.
func pageString(t *testing.T, b browsertest.Browser, expression string) string {
	t.Helper()

	var s string
	if err := b.Evaluate(expression, &s); err != nil {
		t.Fatal(err)
	}

	return s
}

// pageSize is the page's screen size, [columns, rows].
func pageSize(t *testing.T, b browsertest.Browser) [2]int {
	t.Helper()

	var s [2]int
	if err := b.Evaluate("govaxTerminal.size()", &s); err != nil {
		t.Fatal(err)
	}

	return s
}

// TestBrowserPage: the page loads with no errors and connects; its size
// is the window's in its font's cells, and reaches the line; what the
// host writes is on the screen; keys typed reach the host; the core's
// answers go back; a resize changes the screen and the line.
func TestBrowserPage(t *testing.T) {
	t.Parallel()

	b := browsertest.ForTest(t, browsertest.Options{Width: 900, Height: 540})
	h := newFakeHost(t)

	if err := b.Open(h.url); err != nil {
		t.Fatal(err)
	}

	s := h.session(t)

	size := pageSize(t, b)
	if size[0] < 80 || size[1] < 24 {
		t.Errorf("a 900 by 540 window is a screen of %v", size)
	}

	eventually(t, func() string { c, r := s.line.Size(); return fmt.Sprintf("the line is %d by %d", c, r) },
		func() bool { c, r := s.line.Size(); return c == size[0] && r == size[1] })

	if state := pageString(t, b, "govaxTerminal.connection()"); state != "connected" {
		t.Errorf("the connection is %s", state)
	}

	_, _ = s.line.Write([]byte("\x1b[2J\x1b[HHello from the host\r\n$ "))

	picture := func() string { return pageString(t, b, "govaxTerminal.picture()") }
	eventually(t, picture, func() bool { return strings.Contains(picture(), "|Hello from the host") })

	if p := picture(); !strings.Contains(p, ", cursor 2,3,") {
		t.Errorf("the cursor isn't after the prompt:\n%s", p)
	}

	if err := b.Type("show time\r"); err != nil {
		t.Fatal(err)
	}

	if err := b.Key("CTRL/Z"); err != nil {
		t.Fatal(err)
	}

	eventually(t, s.received, func() bool { return s.received() == "show time\r\x1a" })

	// DA: the core answers as a VT100 with AVO.
	_, _ = s.line.Write([]byte("\x1b[c"))
	eventually(t, s.received, func() bool { return strings.HasSuffix(s.received(), "\x1b[?1;2c") })

	// What the page received, for a capture, is what the host wrote.
	var got struct {
		Data string
		End  int
	}

	if err := b.Evaluate("govaxTerminal.received(4)", &got); err != nil {
		t.Fatal(err)
	}

	if got.Data != "\x1b[HHello from the host\r\n$ \x1b[c" || got.End != 33 {
		t.Errorf("received(4) = %q, %d", got.Data, got.End)
	}

	if err := b.Resize(600, 300); err != nil {
		t.Fatal(err)
	}

	eventually(t, func() string { return "a 600 by 300 window" }, func() bool { return pageSize(t, b)[0] < size[0] })

	small := pageSize(t, b)
	eventually(t, func() string { return "the line's size after the resize" },
		func() bool { c, r := s.line.Size(); return c == small[0] && r == small[1] })

	if !s.line.TakeResize() {
		t.Error("the line wasn't told of the resize")
	}

	browsertest.NoErrors(t, b)
}
