package webline_test

import (
	"bytes"
	"errors"
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/tucats/govax/internal/browsertest"
	"github.com/tucats/govax/internal/forksafe"
	"github.com/tucats/govax/internal/testproc"
	"github.com/tucats/govax/internal/vtscreen"
	"github.com/tucats/govax/internal/webline"
)

// The page in a real browser (docs/planning/PHASE-182 - web browser
// under test.md), driven by internal/browsertest and skipped where there
// is no browser. These tests put the page in front of a fake host: a
// server whose dialog logs in at once and whose "session" is the test,
// which reads the keys the page sends and writes what the page shows.
// The tests with a whole system (system_test.go's webSystem) run its
// loop on a goroutine of their own while they drive the browser.

// fakeHost is a web server whose sessions the test plays.
type fakeHost struct {
	url   string
	srv   *webline.Server
	lines chan *webline.Line

	// refuse is the next login's refusal, if not empty.
	refuse atomic.Pointer[string]

	// conns are the connections the server accepted, the last last, so a
	// test can cut one as a lost network would.
	mu    sync.Mutex
	conns []net.Conn
}

// newFakeHost starts a server whose login dialog asks nothing and whose
// Login hands each line to the test.
func newFakeHost(t *testing.T) *fakeHost {
	t.Helper()

	h := &fakeHost{lines: make(chan *webline.Line, 4)}

	srv, err := webline.New(webline.Config{
		Dialog: func(*webline.Line) (string, error) { return "TEST", nil },
		Login: func(l *webline.Line) error {
			if why := h.refuse.Swap(nil); why != nil {
				return errors.New(*why)
			}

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

	h.srv = srv

	// The listener is forksafe's under the recording one, which the
	// server can't wrap for itself: no Chrome started beside this test
	// inherits a connection that cut means to close.
	go func() { _ = srv.Serve(recordingListener{forksafe.Listener(l), h}) }()

	t.Cleanup(func() { _ = srv.Close() })

	h.url = "http://" + l.Addr().String() + "/"

	return h
}

// recordingListener keeps the connections it accepts in its host.
type recordingListener struct {
	net.Listener
	h *fakeHost
}

func (l recordingListener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err == nil {
		l.h.mu.Lock()
		l.h.conns = append(l.h.conns, c)
		l.h.mu.Unlock()
	}

	return c, err
}

// cut closes the connections the host has accepted, with no close
// frame: to the page, the network lost.
func (h *fakeHost) cut() {
	h.mu.Lock()
	defer h.mu.Unlock()

	for _, c := range h.conns {
		_ = c.Close()
	}

	h.conns = nil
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

		// The server has the connection before the page knows that its
		// socket is open, and the page sends nothing until then: a key
		// typed at once would be dropped. The page's first message, sent
		// when its socket opens, is its size.
		deadline := time.Now().Add(10 * time.Second)

		for columns, _ := l.Size(); columns == 0 && !l.HungUp(); columns, _ = l.Size() {
			if time.Now().After(deadline) {
				t.Fatal("the page's connection didn't open")
			}

			time.Sleep(time.Millisecond)
		}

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

// TestBrowserCompression: a real browser asks for the page's files
// compressed, and is sent them so (pagefile.go): for each script and the
// style, the browser's own record of what it loaded shows fewer bytes
// received than the file has.
func TestBrowserCompression(t *testing.T) {
	t.Parallel()

	b := browsertest.ForTest(t, browsertest.Options{Width: 900, Height: 540})
	h := newFakeHost(t)

	if err := b.Open(h.url); err != nil {
		t.Fatal(err)
	}

	h.session(t)

	// Each file the page loaded: its URL, the size of what was received
	// (encoded), and the size of the file it became (decoded).
	var loaded []struct {
		Name             string
		Encoded, Decoded int
	}

	err := b.Evaluate(`performance.getEntriesByType("resource").map(e => ({
		name: e.name, encoded: e.encodedBodySize || 0, decoded: e.decodedBodySize || 0}))`, &loaded)
	if err != nil {
		t.Fatal(err)
	}

	var files, encoded, decoded int

	for _, f := range loaded {
		if !strings.HasSuffix(f.Name, ".js") && !strings.HasSuffix(f.Name, ".css") {
			continue
		}

		// A browser that keeps no sizes reports them as 0.
		if f.Decoded == 0 {
			continue
		}

		files++
		encoded += f.Encoded
		decoded += f.Decoded

		if f.Encoded >= f.Decoded {
			t.Errorf("%s: %d bytes received for a file of %d", f.Name, f.Encoded, f.Decoded)
		}
	}

	if files == 0 {
		t.Skipf("the browser reports no sizes for the %d files it loaded", len(loaded))
	}

	if files < 15 {
		t.Errorf("the browser loaded %d scripts and styles: %+v", files, loaded)
	}

	t.Logf("%d files: %d bytes received for %d", files, encoded, decoded)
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

// TestBrowserKeys: every key a script names, pressed in the browser,
// sends the bytes vtscreen's KeyCode gives, at power-up and with the
// keypad and the cursor keys in application mode (DECKPAM, DECCKM): the
// harness's table (browsertest's keys.go) and the page's (keyboard.js)
// agree, and the page uses the core's modes.
func TestBrowserKeys(t *testing.T) {
	t.Parallel()

	b := browsertest.ForTest(t, browsertest.Options{})
	h := newFakeHost(t)

	if err := b.Open(h.url); err != nil {
		t.Fatal(err)
	}

	s := h.session(t)
	sent := 0

	for _, modes := range []struct{ name, set, heading string }{
		{"power-up", "", "keypad numeric, cursor keys normal"},
		{"application", "\x1b=\x1b[?1h", "keypad application, cursor keys application"},
	} {
		if modes.set != "" {
			_, _ = s.line.Write([]byte(modes.set))
		}

		picture := func() string { return pageString(t, b, "govaxTerminal.picture()") }
		eventually(t, picture, func() bool { return strings.Contains(picture(), modes.heading) })

		scr := vtscreen.New(80, 24)
		_, _ = scr.Write([]byte(modes.set))

		var want strings.Builder

		for _, name := range vtscreen.KeyNames() {
			if name == "BREAK" || !canPress(b, name) {
				continue
			}

			code, err := scr.Key(name)
			if err != nil {
				t.Fatal(err)
			}

			if err := b.Key(name); err != nil {
				t.Fatalf("%s: %v", name, err)
			}

			want.Write(code)
		}

		eventually(t, func() string { return fmt.Sprintf("%s: the host has %q", modes.name, s.received()[sent:]) },
			func() bool { return len(s.received()) >= sent+want.Len() })

		if got := s.received()[sent:]; got != want.String() {
			t.Errorf("%s: the keys sent\n%q\nwant\n%q", modes.name, got, want.String())
		}

		sent = len(s.received())
	}

	browsertest.NoErrors(t, b)
}

// canPress reports whether b's driver can press the named key: Safari's
// WebDriver has no F13 to F20 (browsertest's TestWebDriverKeys).
func canPress(b browsertest.Browser, name string) bool {
	if b.Name() != "safari" {
		return true
	}

	switch name {
	case "F13", "F14", "HELP", "DO", "F17", "F18", "F19", "F20":
		return false
	}

	return true
}

// runInBackground runs ws's system loop on a goroutine of its own until
// the test ends, so that the test may drive the browser while the
// system runs, as cmd/govax's main goroutine runs a multiuser govax's.
// The test mustn't call the system itself (Dispatch, run) meanwhile.
func (ws *webSystem) runInBackground() {
	var stop atomic.Bool

	done := make(chan struct{})

	go func() {
		defer close(done)

		// A run ends when its budget passes; the loop goes on until the
		// test ends.
		for !stop.Load() {
			_ = ws.sys.RunUntil(stop.Load)
		}
	}()

	ws.t.Cleanup(func() {
		stop.Store(true)
		<-done
	})
}

// waitPicture waits up to 30 seconds for the page's screen to satisfy
// cond, failing the test with the screen otherwise.
func waitPicture(t *testing.T, b browsertest.Browser, what string, cond func(string) bool) string {
	t.Helper()

	deadline := time.Now().Add(30 * time.Second)

	for {
		p := pageString(t, b, "govaxTerminal.picture()")
		if cond(p) {
			return p
		}

		if time.Now().After(deadline) {
			t.Fatalf("no %s on the screen:\n%s", what, p)
		}

		time.Sleep(20 * time.Millisecond)
	}
}

// pageReceived is everything the page has received.
func pageReceived(t *testing.T, b browsertest.Browser) string {
	t.Helper()

	var r struct{ Data string }
	if err := b.Evaluate("govaxTerminal.received(0)", &r); err != nil {
		t.Fatal(err)
	}

	return r.Data
}

// dcl types a command at the page and waits for DCL's next prompt.
func dcl(t *testing.T, b browsertest.Browser, command string) {
	t.Helper()

	prompts := strings.Count(pageReceived(t, b), "$ ")

	if err := b.Type(command + "\r"); err != nil {
		t.Fatal(err)
	}

	eventually(t, func() string {
		return "DCL's prompt after " + command + ":\n" + pageString(t, b, "govaxTerminal.picture()")
	},
		func() bool { return strings.Count(pageReceived(t, b), "$ ") > prompts })
}

// terminalSize is SHOW TERMINAL's Width and Page, the last shown.
var terminalSize = regexp.MustCompile(`Width:\s+(\d+).*\n.*Page:\s+(\d+)`)

func shownSize(t *testing.T, p string) [2]int {
	t.Helper()

	m := terminalSize.FindAllStringSubmatch(p, -1)
	if m == nil {
		t.Fatalf("no SHOW TERMINAL on the screen:\n%s", p)
	}

	last := m[len(m)-1]
	w, _ := strconv.Atoi(last[1])
	h, _ := strconv.Atoi(last[2])

	return [2]int{w, h}
}

// TestBrowserLogin: a whole system's login through VMS's dialog in the
// browser, as a person would make it: Return, the username, the
// password unechoed; DCL's prompt on the screen; SHOW TERMINAL naming
// TTW0: at the screen's size; a resize of the window reaching SHOW
// TERMINAL; LOGOUT leaving the page logged out; Return logging in again.
func TestBrowserLogin(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	ws := newWebSystem(t)
	b := browsertest.ForTest(t, browsertest.Options{Width: 1000, Height: 600})

	ws.runInBackground()

	if err := b.Open("http://" + ws.addr + "/"); err != nil {
		t.Fatal(err)
	}

	eventually(t, func() string { return "the connection" },
		func() bool { return pageString(t, b, "govaxTerminal.connection()") == "connected" })

	if err := b.Key("RETURN"); err != nil {
		t.Fatal(err)
	}

	waitPicture(t, b, "Username:", func(p string) bool { return strings.Contains(p, "|Username: ") })

	if err := b.Type("alice\r"); err != nil {
		t.Fatal(err)
	}

	waitPicture(t, b, "Password:", func(p string) bool { return strings.Contains(p, "|Password: ") })

	prompts := strings.Count(pageReceived(t, b), "$ ")

	if err := b.Type(password + "\r"); err != nil {
		t.Fatal(err)
	}

	eventually(t, func() string { return "DCL's prompt:\n" + pageString(t, b, "govaxTerminal.picture()") },
		func() bool { return strings.Count(pageReceived(t, b), "$ ") > prompts })

	p := pageString(t, b, "govaxTerminal.picture()")
	if !strings.Contains(p, "|Username: alice") || !strings.Contains(p, "Welcome to GOVAX") || strings.Contains(p, password) {
		t.Errorf("the login:\n%s", p)
	}

	size := pageSize(t, b)

	dcl(t, b, "SHOW TERMINAL")

	p = pageString(t, b, "govaxTerminal.picture()")
	if !strings.Contains(p, "Terminal: _TTW0:") || shownSize(t, p) != size {
		t.Errorf("SHOW TERMINAL at a %v screen:\n%s", size, p)
	}

	if err := b.Resize(700, 400); err != nil {
		t.Fatal(err)
	}

	eventually(t, func() string { return "the screen's new size" }, func() bool { return pageSize(t, b) != size })

	size = pageSize(t, b)

	dcl(t, b, "SHOW TERMINAL")

	if p = pageString(t, b, "govaxTerminal.picture()"); shownSize(t, p) != size {
		t.Errorf("SHOW TERMINAL after the resize to a %v screen:\n%s", size, p)
	}

	if err := b.Type("LOGOUT\r"); err != nil {
		t.Fatal(err)
	}

	eventually(t, func() string { return "the logout:\n" + pageString(t, b, "govaxTerminal.picture()") },
		func() bool { return pageString(t, b, "govaxTerminal.connection()") == "loggedout" })

	waitPicture(t, b, "the logout's report", func(p string) bool { return strings.Contains(p, "ALICE        logged out at") })

	// Return logs in again: a new connection, whose dialog the Return
	// begins, as at a VMS terminal after LOGOUT.
	usernames := strings.Count(pageReceived(t, b), "Username: ")

	if err := b.Key("RETURN"); err != nil {
		t.Fatal(err)
	}

	eventually(t, func() string { return "a second Username prompt:\n" + pageString(t, b, "govaxTerminal.picture()") },
		func() bool { return strings.Count(pageReceived(t, b), "Username: ") > usernames })

	passwords := strings.Count(pageReceived(t, b), "Password: ")

	if err := b.Type("alice\r"); err != nil {
		t.Fatal(err)
	}

	eventually(t, func() string { return "a second Password prompt" },
		func() bool { return strings.Count(pageReceived(t, b), "Password: ") > passwords })

	prompts = strings.Count(pageReceived(t, b), "$ ")

	if err := b.Type(password + "\r"); err != nil {
		t.Fatal(err)
	}

	eventually(t, func() string {
		return "DCL's prompt after logging in again:\n" + pageString(t, b, "govaxTerminal.picture()")
	},
		func() bool { return strings.Count(pageReceived(t, b), "$ ") > prompts })

	dcl(t, b, "SHOW TERMINAL")

	if p := pageString(t, b, "govaxTerminal.picture()"); !strings.Contains(p, "Terminal: _TTW") {
		t.Errorf("SHOW TERMINAL after logging in again:\n%s", p)
	}

	browsertest.NoErrors(t, b)
}

// drawnRow is a row as the page drew it (render.js): its classes, its
// line's computed transform, and its runs, each a span's classes and
// text.
type drawnRow struct {
	Class     string
	Transform string
	Runs      [][2]string
}

// drawnRows reads the page's drawn rows, after the next frame.
func drawnRows(t *testing.T, b browsertest.Browser) []drawnRow {
	t.Helper()

	var rows []drawnRow

	err := b.Evaluate(`govaxTerminal.drawn().then(() => [...document.querySelectorAll("#screen .row")].map((row) => ({
		Class: row.className,
		Transform: getComputedStyle(row.firstChild).transform,
		Runs: [...row.firstChild.children].map((s) => [s.className, s.textContent]),
	})))`, &rows)
	if err != nil {
		t.Fatal(err)
	}

	return rows
}

// pageStyle is a computed style's property of the first element a CSS
// selector finds in the page.
func pageStyle(t *testing.T, b browsertest.Browser, selector, property string) string {
	t.Helper()

	return pageString(t, b, fmt.Sprintf("getComputedStyle(document.querySelector(%q)).%s", selector, property))
}

// TestBrowserRendering: the page draws what the core holds (render.js):
// each run of a rendition a span with its classes and look, a doubled
// line's transform, the special graphics as Unicode, the cursor's cell,
// the whole screen reversed by DECSCNM; and a change to one row draws
// that row alone again.
func TestBrowserRendering(t *testing.T) {
	t.Parallel()

	b := browsertest.ForTest(t, browsertest.Options{Width: 900, Height: 540})
	h := newFakeHost(t)

	if err := b.Open(h.url); err != nil {
		t.Fatal(err)
	}

	s := h.session(t)

	_, _ = s.line.Write([]byte("\x1b[2J\x1b[H" +
		"plain \x1b[1mbold\x1b[m \x1b[4munder\x1b[m \x1b[5mblink\x1b[m \x1b[7mrev\x1b[m \x1b[1;4;5;7mall\x1b[m\r\n" +
		"\x1b#6Wide\r\n" +
		"\x1b#3Tall\r\n" +
		"\x1b#4Tall\r\n" +
		"\x1b(0lqk\x1b(B\r\n" +
		"\x1b[6;3H"))

	picture := func() string { return pageString(t, b, "govaxTerminal.picture()") }
	eventually(t, picture, func() bool { return strings.Contains(picture(), ", cursor 6,3,") })

	rows := drawnRows(t, b)
	if len(rows) != pageSize(t, b)[1] {
		t.Fatalf("%d rows drawn for a screen of %v", len(rows), pageSize(t, b))
	}

	wantRuns := [][2]string{
		{"", "plain "}, {"b", "bold"}, {"", " "}, {"u", "under"}, {"", " "},
		{"k", "blink"}, {"", " "}, {"r", "rev"}, {"", " "}, {"b u k r", "all"},
	}
	if got := rows[0].Runs; len(got) != len(wantRuns)+1 || fmt.Sprint(got[:len(wantRuns)]) != fmt.Sprint(wantRuns) {
		t.Errorf("row 1's runs: %q", got)
	}

	for i, want := range []struct{ class, transform, text string }{
		{"row dw", "matrix(2, 0, 0, 1, 0, 0)", "Wide"},
		{"row dht", "matrix(2, 0, 0, 2, 0, 0)", "Tall"},
		{"row dhb", "matrix(2, 0, 0, 2, 0, 0)", "Tall"},
	} {
		r := rows[i+1]
		if r.Class != want.class || r.Transform != want.transform || !strings.HasPrefix(r.Runs[0][1], want.text) {
			t.Errorf("row %d: %+v", i+2, r)
		}
	}

	if got := rows[4].Runs[0][1]; !strings.HasPrefix(got, "┌─┐") {
		t.Errorf("row 5's box: %q", got)
	}

	// The cursor at row 6, column 3: its cell a run of its own.
	if got := rows[5].Runs; len(got) != 3 || got[1] != [2]string{"c", " "} {
		t.Errorf("row 6, the cursor's: %q", got)
	}

	// The renditions' looks: bold heavier, reverse the colors swapped.
	if w := pageStyle(t, b, "#screen .b", "fontWeight"); w != "700" {
		t.Errorf("bold's weight: %s", w)
	}

	fg := pageStyle(t, b, "#screen", "color")
	if bg := pageStyle(t, b, "#screen .r", "backgroundColor"); bg != fg {
		t.Errorf("reverse's background %s, the screen's characters %s", bg, fg)
	}

	if d := pageStyle(t, b, "#screen .u", "textDecorationLine"); d != "underline" {
		t.Errorf("underline's decoration: %s", d)
	}

	// Only a changed row is drawn again: mark each row's line, change
	// row 2, and see which marks are gone.
	if err := b.Evaluate(`document.querySelectorAll("#screen .row").forEach((r) => { r.firstChild.dataset.mark = "1"; })`, nil); err != nil {
		t.Fatal(err)
	}

	_, _ = s.line.Write([]byte("\x1b[2;1HN"))
	eventually(t, picture, func() bool { return strings.Contains(picture(), "|Nide") })

	var marked []bool
	if err := b.Evaluate(`govaxTerminal.drawn().then(() => [...document.querySelectorAll("#screen .row")].slice(0, 7).map((r) => r.firstChild.dataset.mark === "1"))`, &marked); err != nil {
		t.Fatal(err)
	}

	// Row 2 changed, and so did rows 2 and 6 for the cursor's move.
	if fmt.Sprint(marked) != "[true false true true true false true]" {
		t.Errorf("the rows kept after a change to row 2: %v", marked)
	}

	// DECSCNM: the whole screen in reverse.
	before := pageStyle(t, b, "#screen", "backgroundColor")

	_, _ = s.line.Write([]byte("\x1b[?5h"))
	eventually(t, func() string { return pageString(t, b, `document.querySelector("#screen").className`) },
		func() bool {
			return strings.Contains(pageString(t, b, `document.querySelector("#screen").className`), "reverse")
		})

	if after := pageStyle(t, b, "#screen", "backgroundColor"); after == before || after != fg {
		t.Errorf("DECSCNM's background: %s, before %s", after, before)
	}

	browsertest.NoErrors(t, b)
}

// pageClick clicks the element a CSS selector finds, as a person's click
// does (the element's click event).
func pageClick(t *testing.T, b browsertest.Browser, selector string) {
	t.Helper()

	if err := b.Evaluate(fmt.Sprintf("document.querySelector(%q).click()", selector), nil); err != nil {
		t.Fatalf("clicking %s: %v", selector, err)
	}
}

// pageSettings are the page's settings (settings.js).
type pageSettings struct {
	FontSize   int
	Bell       string
	Answerback string
	Keypad     bool
}

func settingsOf(t *testing.T, b browsertest.Browser) pageSettings {
	t.Helper()

	var s pageSettings
	if err := b.Evaluate("govaxTerminal.settings()", &s); err != nil {
		t.Fatal(err)
	}

	return s
}

// bellRung is how many rings the page's bell has made.
func bellRung(t *testing.T, b browsertest.Browser) int {
	t.Helper()

	var r struct{ Rung int }
	if err := b.Evaluate("govaxTerminal.bell()", &r); err != nil {
		t.Fatal(err)
	}

	return r.Rung
}

// TestBrowserFrame: the status bar shows the connection, the screen's
// size, and the LEDs DECLL lights; the bell flashes, rings once for a
// burst, and not at all when the settings say so; the settings panel
// changes the font's size (and so the screen's), the bell, and the
// answerback (a control character in it written by name), keeps the keys
// typed in it from the host, and its choices
// are there when the page is loaded again.
func TestBrowserFrame(t *testing.T) {
	t.Parallel()

	b := browsertest.ForTest(t, browsertest.Options{Width: 900, Height: 540})
	h := newFakeHost(t)

	if err := b.Open(h.url); err != nil {
		t.Fatal(err)
	}

	s := h.session(t)
	size := pageSize(t, b)

	text := func(selector string) func() string {
		return func() string {
			return pageString(t, b, fmt.Sprintf("document.querySelector(%q).textContent", selector))
		}
	}

	eventually(t, text("#state"), func() bool { return text("#state")() == "Connected" })
	eventually(t, text("#size"), func() bool { return text("#size")() == fmt.Sprintf("%d×%d", size[0], size[1]) })

	// DECLL: L1 and L3 lit, then all put out.
	lit := func() string {
		return pageString(t, b, `[...document.querySelectorAll("#leds .led")].map((l) => l.classList.contains("on") ? "1" : "0").join("")`)
	}

	_, _ = s.line.Write([]byte("\x1b[1;3q"))
	eventually(t, lit, func() bool { return lit() == "1010" })

	_, _ = s.line.Write([]byte("\x1b[0;4q"))
	eventually(t, lit, func() bool { return lit() == "0001" })

	// The bell: a flash, and two BELs together ring once.
	_, _ = s.line.Write([]byte("\x07\x07"))
	eventually(t, func() string { return fmt.Sprintf("the bell rang %d times", bellRung(t, b)) },
		func() bool { return bellRung(t, b) == 1 })

	flashOver := func() bool {
		return !strings.Contains(pageString(t, b, `document.querySelector("#screen").className`), "flash")
	}
	eventually(t, func() string { return "the flash's end" }, flashOver)

	time.Sleep(150 * time.Millisecond)

	_, _ = s.line.Write([]byte("\x07"))
	eventually(t, func() string { return fmt.Sprintf("the bell rang %d times", bellRung(t, b)) },
		func() bool { return bellRung(t, b) == 2 })

	// The settings panel: two sizes larger, the bell silenced, an
	// answerback typed.
	pageClick(t, b, "#settings-button")

	if pageString(t, b, "String(govaxTerminal.settingsOpen())") != "true" {
		t.Fatal("the settings panel didn't open")
	}

	pageClick(t, b, "#font-larger")
	pageClick(t, b, "#font-larger")
	pageClick(t, b, "#bell-none")

	if err := b.Evaluate(`document.querySelector("#answerback").focus()`, nil); err != nil {
		t.Fatal(err)
	}

	before := s.received()

	if err := b.Type("ANS 1<CR>"); err != nil {
		t.Fatal(err)
	}

	eventually(t, func() string { return fmt.Sprintf("%+v", settingsOf(t, b)) },
		func() bool {
			return settingsOf(t, b) == pageSettings{FontSize: 17, Bell: "none", Answerback: "ANS 1<CR>"}
		})

	// A larger font is a smaller screen, and the line hears of it.
	eventually(t, func() string { return fmt.Sprintf("the screen at 17 pixels: %v", pageSize(t, b)) },
		func() bool { return pageSize(t, b)[0] < size[0] && pageSize(t, b)[1] < size[1] })

	larger := pageSize(t, b)
	eventually(t, func() string { return "the line's size" },
		func() bool { c, r := s.line.Size(); return c == larger[0] && r == larger[1] })

	if got := pageStyle(t, b, "#screen", "fontSize"); got != "17px" {
		t.Errorf("the screen's font: %s", got)
	}

	// Escape closes the panel; the next key is the terminal's again.
	if err := b.Key("ESCAPE"); err != nil {
		t.Fatal(err)
	}

	if pageString(t, b, "String(govaxTerminal.settingsOpen())") != "false" {
		t.Error("Escape didn't close the settings panel")
	}

	if err := b.Type("x"); err != nil {
		t.Fatal(err)
	}

	eventually(t, s.received, func() bool { return s.received() == before+"x" })

	// ENQ is answered with the answerback, its <CR> a carriage return;
	// BEL rings nothing.
	_, _ = s.line.Write([]byte("\x05\x07"))
	eventually(t, s.received, func() bool { return s.received() == before+"xANS 1\r" })

	time.Sleep(150 * time.Millisecond)

	if n := bellRung(t, b); n != 2 {
		t.Errorf("a silenced bell rang: %d rings", n)
	}

	// Loaded again, the page has the same settings.
	if err := b.Open(h.url); err != nil {
		t.Fatal(err)
	}

	h.session(t)

	if got := settingsOf(t, b); got != (pageSettings{FontSize: 17, Bell: "none", Answerback: "ANS 1<CR>"}) {
		t.Errorf("the settings after a reload: %+v", got)
	}

	browsertest.NoErrors(t, b)
}

// pageFocus is the id of the element with the page's keyboard focus.
func pageFocus(t *testing.T, b browsertest.Browser) string {
	t.Helper()

	return pageString(t, b, "govaxTerminal.focus()")
}

// TestBrowserKeyboard: the terminal's text area has the keys from the
// start and gets them back after a click; DECARM's reset makes a held
// key send once; an input method's composed character and a paste
// arrive as text, a newline as CR; the key display shows what a key
// sent; and the full screen button asks for full screen.
func TestBrowserKeyboard(t *testing.T) {
	t.Parallel()

	b := browsertest.ForTest(t, browsertest.Options{Width: 900, Height: 540})
	h := newFakeHost(t)

	if err := b.Open(h.url); err != nil {
		t.Fatal(err)
	}

	s := h.session(t)

	if f := pageFocus(t, b); f != "input" {
		t.Errorf("the focus at the start: %q", f)
	}

	// A click on the screen, selecting nothing, gives the keys back.
	if err := b.Evaluate(`(document.activeElement.blur(), document.querySelector("#area").dispatchEvent(new MouseEvent("mouseup", {bubbles: true})))`, nil); err != nil {
		t.Fatal(err)
	}

	if f := pageFocus(t, b); f != "input" {
		t.Errorf("the focus after a click on the screen: %q", f)
	}

	// A key held down: its repeats are sent while DECARM is set (the
	// power-up state) and ignored once the host resets it.
	held := `(() => { const i = document.querySelector("#input");
		for (const repeat of [false, true, true]) {
			i.dispatchEvent(new KeyboardEvent("keydown", {key: "%s", code: "Key%s", repeat, bubbles: true, cancelable: true}));
		} })()`

	if err := b.Evaluate(fmt.Sprintf(held, "a", "A"), nil); err != nil {
		t.Fatal(err)
	}

	eventually(t, s.received, func() bool { return s.received() == "aaa" })

	_, _ = s.line.Write([]byte("\x1b[?8l"))
	eventually(t, func() string { return pageString(t, b, "govaxTerminal.state()") },
		func() bool { return !strings.Contains(pageString(t, b, "govaxTerminal.state()"), "DECARM") })

	if err := b.Evaluate(fmt.Sprintf(held, "b", "B"), nil); err != nil {
		t.Fatal(err)
	}

	if err := b.Type("c"); err != nil {
		t.Fatal(err)
	}

	eventually(t, s.received, func() bool { return s.received() == "aaabc" })

	// An input method's composition: nothing sent while it composes, the
	// character (Latin-1's e acute, one byte) when it ends.
	if err := b.Evaluate(`(() => { const i = document.querySelector("#input");
		i.dispatchEvent(new CompositionEvent("compositionstart", {data: ""}));
		i.value = "é";
		i.dispatchEvent(new InputEvent("input", {data: "é", isComposing: true, bubbles: true}));
		i.dispatchEvent(new CompositionEvent("compositionend", {data: "é"}));
		i.dispatchEvent(new InputEvent("input", {data: "é", isComposing: false, bubbles: true})); })()`, nil); err != nil {
		t.Fatal(err)
	}

	eventually(t, s.received, func() bool { return s.received() == "aaabc\xe9" })

	// Text inserted with no keys, as a paste or a phone's keyboard does:
	// a newline is RETURN's CR.
	if err := b.Paste("show time\n"); err != nil {
		t.Fatal(err)
	}

	eventually(t, s.received, func() bool { return s.received() == "aaabc\xe9show time\r" })

	if v := pageString(t, b, `document.querySelector("#input").value`); v != "" {
		t.Errorf("the text area kept %q", v)
	}

	// Full screen: the button asks for it, the bar hiding the browser's
	// own. A headless Chrome refuses full screen whatever the page does
	// ("not granted"), and Safari's WebDriver grants it, so the request
	// is caught here, out of full screen, and full screen itself, with
	// Keyboard Lock, is the author's hands-on check.
	var asked string

	pageClick(t, b, "#fullscreen-button") // as a person's click: refused, or granted

	if err := b.Evaluate(`(async () => {
		if (document.fullscreenElement) { await document.exitFullscreen(); }
		window.zzAsked = [];
		document.documentElement.requestFullscreen = (o) => { window.zzAsked.push(JSON.stringify(o)); return Promise.resolve(); };
		document.querySelector("#fullscreen-button").click();
		return window.zzAsked.join(); })()`, &asked); err != nil {
		t.Fatal(err)
	}

	if asked != `{"navigationUI":"hide"}` {
		t.Errorf("the full screen button asked for %q", asked)
	}

	if f := pageFocus(t, b); f != "input" {
		t.Errorf("the focus after the full screen button: %q", f)
	}

	browsertest.NoErrors(t, b)

	// The key display: ?keys in the address shows each key's event and
	// what the terminal made of it.
	if err := b.Open(h.url + "?keys"); err != nil {
		t.Fatal(err)
	}

	h.session(t)

	if err := b.Key("KP7"); err != nil {
		t.Fatal(err)
	}

	info := func() string { return pageString(t, b, `document.querySelector("#keyinfo").textContent`) }
	eventually(t, info, func() bool { return strings.Contains(info(), "code Numpad7") && strings.HasSuffix(info(), ": KP7") })

	browsertest.NoErrors(t, b)
}

// padPress presses an on-screen keypad key by its name, as a finger or
// the mouse does: down, then, unless hold is false, up.
func padPress(t *testing.T, b browsertest.Browser, name, events string) {
	t.Helper()

	js := fmt.Sprintf(`(() => { const b = document.querySelector('#keypad button[data-key=%q]');
		for (const kind of %s) { b.dispatchEvent(new PointerEvent(kind, {bubbles: true, cancelable: true, pointerId: 1})); } })()`,
		name, events)

	if err := b.Evaluate(js, nil); err != nil {
		t.Fatalf("pressing %s: %v", name, err)
	}
}

// TestBrowserKeypad: the on-screen keypad, shown by its button (and
// remembered), narrows the screen; each of its keys sends vtscreen's
// bytes for that key, in numeric and application modes, and leaves the
// keys with the terminal; EDT's names show in application mode; a key
// held repeats, unless DECARM is reset.
func TestBrowserKeypad(t *testing.T) {
	t.Parallel()

	b := browsertest.ForTest(t, browsertest.Options{Width: 1000, Height: 600})
	h := newFakeHost(t)

	if err := b.Open(h.url); err != nil {
		t.Fatal(err)
	}

	s := h.session(t)
	size := pageSize(t, b)

	var kp struct{ Shown, EDT bool }

	keypadState := func() string {
		if err := b.Evaluate("govaxTerminal.keypad()", &kp); err != nil {
			t.Fatal(err)
		}

		return fmt.Sprintf("%+v", kp)
	}

	if keypadState(); kp.Shown {
		t.Fatal("the keypad shows at the start")
	}

	pageClick(t, b, "#keypad-button")

	if keypadState(); !kp.Shown || !settingsOf(t, b).Keypad {
		t.Fatalf("the keypad button: %+v, %+v", kp, settingsOf(t, b))
	}

	eventually(t, func() string { return fmt.Sprintf("the screen beside the keypad: %v", pageSize(t, b)) },
		func() bool { return pageSize(t, b)[0] < size[0] })

	narrow := pageSize(t, b)
	eventually(t, func() string { return "the line's size" },
		func() bool { c, r := s.line.Size(); return c == narrow[0] && r == narrow[1] })

	var names []string
	if err := b.Evaluate(`[...document.querySelectorAll("#keypad button")].map((b) => b.dataset.key)`, &names); err != nil {
		t.Fatal(err)
	}

	if len(names) != 4+18+12 {
		t.Errorf("the keypad's keys: %q", names)
	}

	sent := 0

	for _, modes := range []struct{ name, set string }{
		{"numeric", ""},
		{"application", "\x1b=\x1b[?1h"},
	} {
		if modes.set != "" {
			_, _ = s.line.Write([]byte(modes.set))
			eventually(t, keypadState, func() bool { keypadState(); return kp.EDT })
		}

		scr := vtscreen.New(80, 24)
		_, _ = scr.Write([]byte(modes.set))

		var want strings.Builder

		for _, name := range names {
			code, err := scr.Key(name)
			if err != nil {
				t.Fatal(err)
			}

			want.Write(code)
			padPress(t, b, name, `["pointerdown", "pointerup"]`)
		}

		eventually(t, func() string { return fmt.Sprintf("%s: the host has %q", modes.name, s.received()[sent:]) },
			func() bool { return len(s.received()) >= sent+want.Len() })

		if got := s.received()[sent:]; got != want.String() {
			t.Errorf("%s: the keypad sent\n%q\nwant\n%q", modes.name, got, want.String())
		}

		sent = len(s.received())
	}

	// EDT's names on the keys in application mode.
	if fn := pageString(t, b, `document.querySelector('#keypad button[data-key="KP7"] .fn').textContent`); fn != "PAGE" {
		t.Errorf("KP7's EDT function: %q", fn)
	}

	if d := pageStyle(t, b, `#keypad button[data-key="KP7"] .gold`, "display"); d != "block" {
		t.Errorf("KP7's GOLD function shows as %q", d)
	}

	if f := pageFocus(t, b); f != "input" {
		t.Errorf("the focus after the keypad: %q", f)
	}

	// Back to numeric mode: EDT's names go. A key held repeats.
	_, _ = s.line.Write([]byte("\x1b>"))
	eventually(t, keypadState, func() bool { keypadState(); return !kp.EDT })

	// Neither hold below is timed by the test's clock: a page with no
	// processor repeats late, and a test with none looks at what the
	// host has before the host has read it. The host has everything the
	// page has sent when the two counts differ by what they differ by
	// now, with every key so far compared.
	pageSent := func() int {
		var n int
		if err := b.Evaluate("govaxTerminal.sent().end", &n); err != nil {
			t.Fatal(err)
		}

		return n
	}

	ahead := pageSent() - len(s.received())

	hostHasAll := func() {
		t.Helper()

		eventually(t, func() string {
			return fmt.Sprintf("the page has sent %d bytes and the host has %d of them", pageSent()-ahead, len(s.received()))
		}, func() bool { return len(s.received()) == pageSent()-ahead })
	}

	// The key is held until it has repeated twice at least.
	padPress(t, b, "KP5", `["pointerdown"]`)
	eventually(t, func() string { return fmt.Sprintf("KP5 held: the host has %q", s.received()[sent:]) },
		func() bool { return strings.Count(s.received()[sent:], "5") >= 3 })
	padPress(t, b, "KP5", `["pointerup"]`)

	hostHasAll()

	sent = len(s.received())

	// With DECARM reset, a key held sends once. It is held for 0.8
	// seconds of the page's own time, in one script: the page's timers
	// run in the order they come due, so the key's first repeat, due at
	// half a second, has had its turn when the script's timer has.
	_, _ = s.line.Write([]byte("\x1b[?8l"))
	eventually(t, func() string { return pageString(t, b, "govaxTerminal.state()") },
		func() bool { return !strings.Contains(pageString(t, b, "govaxTerminal.state()"), "DECARM") })

	if err := b.Evaluate(`(() => {
		const b = document.querySelector('#keypad button[data-key="KP5"]');
		const event = (kind) => b.dispatchEvent(new PointerEvent(kind, {bubbles: true, cancelable: true, pointerId: 1}));
		event("pointerdown");
		return new Promise((done) => setTimeout(() => { event("pointerup"); done(true); }, 800));
	})()`, nil); err != nil {
		t.Fatalf("holding KP5: %v", err)
	}

	hostHasAll()

	if got := s.received()[sent:]; got != "5" {
		t.Errorf("KP5 held under DECARM's reset sent %q", got)
	}

	browsertest.NoErrors(t, b)

	// Loaded again, the keypad shows.
	if err := b.Open(h.url); err != nil {
		t.Fatal(err)
	}

	h.session(t)

	if keypadState(); !kp.Shown {
		t.Error("the keypad isn't shown after a reload")
	}

	if got := pageSize(t, b); got != narrow {
		t.Errorf("the screen beside the keypad after a reload: %v, before %v", got, narrow)
	}

	browsertest.NoErrors(t, b)
}

// screenBox is the drawn screen's width and height on the page, and the
// area's it is drawn in, in CSS pixels.
type screenBox struct {
	Width, Height, AreaWidth, AreaHeight float64
	Transform                            string
}

func screenBoxOf(t *testing.T, b browsertest.Browser) screenBox {
	t.Helper()

	var box screenBox

	err := b.Evaluate(`govaxTerminal.drawn().then(() => {
		const s = document.querySelector("#screen").getBoundingClientRect();
		const a = document.querySelector("#area");
		return {Width: s.width, Height: s.height, AreaWidth: a.clientWidth, AreaHeight: a.clientHeight,
			Transform: getComputedStyle(document.querySelector("#screen")).transform};
	})`, &box)
	if err != nil {
		t.Fatal(err)
	}

	return box
}

// TestBrowserSize: DECCOLM makes the screen 132 or 80 columns on the
// same lines, scaled to fill the area's width, without telling the host
// a size (the host chose it); the status bar says so; a RIS or the
// window's next resize returns the screen to the window's size, and the
// host hears of the resize.
func TestBrowserSize(t *testing.T) {
	t.Parallel()

	b := browsertest.ForTest(t, browsertest.Options{Width: 900, Height: 540})
	h := newFakeHost(t)

	if err := b.Open(h.url); err != nil {
		t.Fatal(err)
	}

	s := h.session(t)
	size := pageSize(t, b)

	eventually(t, func() string { return "the line's size" },
		func() bool { c, r := s.line.Size(); return c == size[0] && r == size[1] })

	_ = s.line.TakeResize()

	if box := screenBoxOf(t, b); box.Transform != "none" || box.Width > box.AreaWidth {
		t.Errorf("the screen at the window's size: %+v", box)
	}

	sizeText := func() string { return pageString(t, b, `document.querySelector("#size").textContent`) }

	for _, c := range []struct {
		set     string
		columns int
	}{
		{"\x1b[?3h", 132}, // more columns than the window holds: smaller characters
		{"\x1b[?3l", 80},  // fewer: wider characters on the same lines
	} {
		_, _ = s.line.Write([]byte(c.set + "\x1b[HDECCOLM"))
		eventually(t, func() string { return fmt.Sprintf("%d columns: %v", c.columns, pageSize(t, b)) },
			func() bool { return pageSize(t, b) == [2]int{c.columns, size[1]} })

		box := screenBoxOf(t, b)
		if box.Transform == "none" || box.Width < box.AreaWidth-1 || box.Width > box.AreaWidth+1 || box.Height > box.AreaHeight+1 {
			t.Errorf("%d columns drawn as %+v", c.columns, box)
		}

		want := fmt.Sprintf("%d×%d (DECCOLM)", c.columns, size[1])
		eventually(t, sizeText, func() bool { return sizeText() == want })

		if cols, rows := s.line.Size(); cols != size[0] || rows != size[1] || s.line.TakeResize() {
			t.Errorf("DECCOLM told the host a size: %d by %d", cols, rows)
		}
	}

	// RIS: the power-up width, the window's.
	_, _ = s.line.Write([]byte("\x1bc"))
	eventually(t, func() string { return fmt.Sprintf("after RIS: %v", pageSize(t, b)) },
		func() bool { return pageSize(t, b) == size })

	if box := screenBoxOf(t, b); box.Transform != "none" {
		t.Errorf("after RIS the screen is drawn %+v", box)
	}

	// DECCOLM again, then the window resized: the window's size, and the
	// host told.
	_, _ = s.line.Write([]byte("\x1b[?3h"))
	eventually(t, func() string { return fmt.Sprintf("132 columns: %v", pageSize(t, b)) },
		func() bool { return pageSize(t, b)[0] == 132 })

	if err := b.Resize(800, 500); err != nil {
		t.Fatal(err)
	}

	eventually(t, func() string { return fmt.Sprintf("after the resize: %v", pageSize(t, b)) },
		func() bool { p := pageSize(t, b); return p[0] < size[0] && p[0] != 132 })

	resized := pageSize(t, b)
	eventually(t, func() string { return "the line's size after the resize" },
		func() bool { c, r := s.line.Size(); return c == resized[0] && r == resized[1] })

	if box := screenBoxOf(t, b); box.Transform != "none" {
		t.Errorf("after the resize the screen is drawn %+v", box)
	}

	browsertest.NoErrors(t, b)
}

// pagePaste gives the page a paste of text, as the browser's Paste
// command does: a paste event carrying the clipboard's text.
func pagePaste(t *testing.T, b browsertest.Browser, text string) {
	t.Helper()

	pagePasting(t, b, text)
}

// pagePasting is pagePaste, and reports whether the page was still
// sending the paste when its paste event had been handled: asked in the
// same script as the paste, since a second question takes a round trip
// to the browser, which on a loaded host outlasts a short paste.
func pagePasting(t *testing.T, b browsertest.Browser, text string) bool {
	t.Helper()

	js := fmt.Sprintf(`(() => { const dt = new DataTransfer(); dt.setData("text/plain", %q);
		document.querySelector("#input").dispatchEvent(new ClipboardEvent("paste", {clipboardData: dt, bubbles: true, cancelable: true}));
		return govaxTerminal.pasting(); })()`, text)

	var pasting bool
	if err := b.Evaluate(js, &pasting); err != nil {
		t.Fatal(err)
	}

	return pasting
}

// TestBrowserPasteCopy: a paste is typed at a typist's pace, its line
// ends as CR and its hidden control characters dropped; a key typed
// during it ends it; a copy of the screen's text drops each line's
// trailing blanks.
func TestBrowserPasteCopy(t *testing.T) {
	t.Parallel()

	b := browsertest.ForTest(t, browsertest.Options{Width: 900, Height: 540})
	h := newFakeHost(t)

	if err := b.Open(h.url); err != nil {
		t.Fatal(err)
	}

	s := h.session(t)

	// 1,000 bytes: eight chunks of 128, so at least seven waits of 30 ms.
	var text, want strings.Builder
	for i := 0; text.Len() < 1000; i++ {
		fmt.Fprintf(&text, "WRITE SYS$OUTPUT %d\n", i)
		fmt.Fprintf(&want, "WRITE SYS$OUTPUT %d\r", i)
	}

	start := time.Now()

	if !pagePasting(t, b, text.String()) {
		t.Error("a paste of 1,000 bytes was sent at once")
	}

	eventually(t, func() string {
		got, want := s.received(), want.String()

		at := 0
		for at < len(got) && at < len(want) && got[at] == want[at] {
			at++
		}

		return fmt.Sprintf("%d bytes of the paste's %d, the same up to byte %d; the page sent %s bytes",
			len(got), len(want), at, pageString(t, b, "String(govaxTerminal.sent().end)"))
	}, func() bool { return s.received() == want.String() })

	if took := time.Since(start); took < 7*30*time.Millisecond {
		t.Errorf("1,000 bytes pasted in %v", took)
	}

	// Hidden control characters dropped, Tab kept.
	pagePaste(t, b, "a\tb\x19c\x1b[2Jd")
	eventually(t, s.received, func() bool { return strings.HasSuffix(s.received(), "a\tbc[2Jd") })

	// A key typed during a long paste ends it.
	before := len(s.received())

	pagePaste(t, b, strings.Repeat("y", 20000))

	if err := b.Key("CTRL/C"); err != nil {
		t.Fatal(err)
	}

	eventually(t, func() string { return "Ctrl/C after the paste" }, func() bool { return strings.HasSuffix(s.received(), "\x03") })

	if got := s.received()[before:]; len(got) >= 20000 || strings.Trim(got, "y") != "\x03" {
		t.Errorf("the paste Ctrl/C ended: %d bytes, %q at its end", len(got), got[max(len(got)-5, 0):])
	}

	if pageString(t, b, "String(govaxTerminal.pasting())") != "false" {
		t.Error("the paste goes on after Ctrl/C")
	}

	// A copy of rows 1 and 2, as the browser's Copy makes it.
	_, _ = s.line.Write([]byte("\x1b[2J\x1b[H$ dir   \r\n  file.txt\r\n"))
	eventually(t, func() string { return pageString(t, b, "govaxTerminal.picture()") },
		func() bool { return strings.Contains(pageString(t, b, "govaxTerminal.picture()"), "|  file.txt") })

	copied := pageString(t, b, `govaxTerminal.drawn().then(() => {
		const rows = document.querySelectorAll("#screen .row");
		const range = document.createRange();
		range.setStart(rows[0], 0);
		range.setEnd(rows[1], rows[1].childNodes.length);
		const sel = window.getSelection();
		sel.removeAllRanges();
		sel.addRange(range);
		const dt = new DataTransfer();
		document.dispatchEvent(new ClipboardEvent("copy", {clipboardData: dt, bubbles: true, cancelable: true}));
		return dt.getData("text/plain");
	})`)

	if copied != "$ dir\n  file.txt" {
		t.Errorf("the copy: %q", copied)
	}

	// A paste made while the page is still connecting is dropped whole,
	// as keys typed then are. The page sends nothing until its socket is
	// open, so a paste that began before then arrived without its first
	// chunk (this test's "882 bytes of the paste" on a loaded host, when
	// the browser was slower to open its socket than the test to paste).
	// Return after the session's end connects again, and the paste comes
	// in the same script, before the socket can have opened.
	s.line.HangUp()
	eventually(t, func() string { return pageString(t, b, "govaxTerminal.connection()") },
		func() bool { return pageString(t, b, "govaxTerminal.connection()") == "loggedout" })

	during := pageString(t, b, fmt.Sprintf(`(() => {
		const input = document.querySelector("#input");
		input.dispatchEvent(new KeyboardEvent("keydown", {key: "Enter", code: "Enter", bubbles: true, cancelable: true}));
		const state = govaxTerminal.connection();
		const dt = new DataTransfer(); dt.setData("text/plain", %q);
		input.dispatchEvent(new ClipboardEvent("paste", {clipboardData: dt, bubbles: true, cancelable: true}));
		return state + ", pasting " + govaxTerminal.pasting(); })()`, text.String()))
	if during != "connecting, pasting false" {
		t.Errorf("a paste as the page connected: %s; want connecting, pasting false", during)
	}

	next := h.session(t)

	if err := b.Type("Z"); err != nil {
		t.Fatal(err)
	}

	eventually(t, func() string { return fmt.Sprintf("%d bytes after the connection: %.40q", len(next.received()), next.received()) },
		func() bool { return strings.HasSuffix(next.received(), "Z") })

	if got := next.received(); got != "\rZ" {
		t.Errorf("the new connection was sent %d bytes, %.40q; want the Return and the Z", len(got), got)
	}

	browsertest.NoErrors(t, b)
}

// TestBrowserReconnect: each way a session ends shows in the status bar
// with what to do; keys other than Return do nothing then; Return makes a
// new connection, starts its dialog with the Return, and resets the modes
// a new session expects, the screen's text kept. The ends: a logout, a
// lost connection, a refused login, and the server's shutdown.
func TestBrowserReconnect(t *testing.T) {
	t.Parallel()

	b := browsertest.ForTest(t, browsertest.Options{Width: 900, Height: 540})
	h := newFakeHost(t)

	if err := b.Open(h.url); err != nil {
		t.Fatal(err)
	}

	s := h.session(t)

	stateText := func() string { return pageString(t, b, `document.querySelector("#state").textContent`) }
	connections := func() int {
		var n int
		if err := b.Evaluate("govaxTerminal.connections()", &n); err != nil {
			t.Fatal(err)
		}

		return n
	}

	// again checks the page after a session's end: the state and the
	// bar's words; a key other than Return doing nothing; Return making a
	// new connection whose first key is that Return.
	again := func(state, words string) *hostSession {
		t.Helper()

		eventually(t, stateText, func() bool { return stateText() == words })

		if got := pageString(t, b, "govaxTerminal.connection()"); got != state {
			t.Errorf("the connection's state: %s, want %s", got, state)
		}

		n := connections()

		if err := b.Type("x"); err != nil {
			t.Fatal(err)
		}

		if err := b.Key("KP7"); err != nil {
			t.Fatal(err)
		}

		if connections() != n {
			t.Errorf("a key other than Return connected again in state %s", state)
		}

		if err := b.Key("RETURN"); err != nil {
			t.Fatal(err)
		}

		next := h.session(t)
		eventually(t, next.received, func() bool { return next.received() == "\r" })
		eventually(t, stateText, func() bool { return stateText() == "Connected" })

		if connections() != n+1 {
			t.Errorf("Return made %d connections", connections()-n)
		}

		return next
	}

	// LOGOUT, in the middle of an EDT session's modes and with text on
	// the screen.
	_, _ = s.line.Write([]byte("\x1b[2J\x1b[HEDT's last screen\x1b=\x1b[?1h\x1b[2;20r\x1b[1;7m\x1b[1q"))
	eventually(t, func() string { return pageString(t, b, "govaxTerminal.state()") },
		func() bool { return strings.Contains(pageString(t, b, "govaxTerminal.state()"), "DECKPAM") })

	s.line.HangUp()

	// The new session isn't used: the next step cuts the network
	// under it (h.cut).
	again("loggedout", "Logged out: press Return to log in")

	p := pageString(t, b, "govaxTerminal.picture()")
	st := pageString(t, b, "govaxTerminal.state()")

	if !strings.Contains(p, "|EDT's last screen") || !strings.Contains(p, "keypad numeric, cursor keys normal") ||
		strings.Contains(st, "DECKPAM") || !strings.Contains(st, "rendition none") || !strings.Contains(st, "LEDs none") {
		t.Errorf("the screen after a new connection:\n%s\n%s", p, st)
	}

	// A connection lost: the network gone, no close frame.
	h.cut()

	s = again("closed", "Connection lost: press Return to connect again")

	// A login refused: its text on the screen.
	why := "%LOGIN-F-EXQUOTA, maximum number of users exceeded - try again later"
	h.refuse.Store(&why)

	s.line.HangUp()

	eventually(t, stateText, func() bool { return stateText() == "Logged out: press Return to log in" })

	if err := b.Key("RETURN"); err != nil {
		t.Fatal(err)
	}

	eventually(t, stateText, func() bool { return stateText() == "Login refused: press Return to try again" })
	waitPicture(t, b, "the refusal", func(p string) bool { return strings.Contains(p, "|"+why) })

	if err := b.Key("RETURN"); err != nil {
		t.Fatal(err)
	}

	s = h.session(t)
	eventually(t, stateText, func() bool { return stateText() == "Connected" })

	// Leaving the page for another in its tab hangs the line up, as
	// closing the tab does, though the browser may keep the page to go
	// back to (its back/forward cache, which would keep the connection
	// open too). The page opened again connects again.
	if err := b.Open("about:blank"); err != nil {
		t.Fatal(err)
	}

	eventually(t, func() string { return "the line's hang-up after the page was left" }, s.line.HungUp)

	if err := b.Open(h.url); err != nil {
		t.Fatal(err)
	}

	s = h.session(t)
	eventually(t, stateText, func() bool { return stateText() == "Connected" })

	// The server's shutdown: the session ended after Close.
	_ = h.srv.Close()

	s.line.HangUp()

	eventually(t, stateText, func() bool { return stateText() == "govax has shut down: press Return to connect again" })

	if got := pageString(t, b, "govaxTerminal.connection()"); got != "shutdown" {
		t.Errorf("after the shutdown the connection is %s", got)
	}

	// The browser fetches the page's icon when it pleases. A fetch that
	// came after the server's Close above was refused, which is the
	// test's doing and no fault of the page's.
	for _, e := range b.Errors() {
		if strings.Contains(e, "ERR_CONNECTION_REFUSED") && strings.Contains(e, "/icon.svg") {
			continue
		}

		t.Errorf("the page's error: %s", e)
	}

	// With the server gone, Return finds no one: the connection is lost
	// (and the browser reports the refusal, the one error allowed).
	if err := b.Key("RETURN"); err != nil {
		t.Fatal(err)
	}

	eventually(t, stateText, func() bool { return stateText() == "Connection lost: press Return to connect again" })

	for _, e := range b.Errors() {
		if !strings.Contains(e, "ERR_CONNECTION_REFUSED") {
			t.Errorf("the page's error: %s", e)
		}
	}
}
