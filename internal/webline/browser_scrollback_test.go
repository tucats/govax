package webline_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/browsertest"
)

// pageScrollback is the page's scrollback as its test hook gives it
// (main.js): the most lines kept, the lines kept, the view's place in
// lines above the screen, whether the scroll bar shows, and the kept
// lines' text, oldest first.
type pageScrollback struct {
	Limit  int
	Lines  int
	Offset int
	Bar    bool
	Text   []string
}

func scrollbackOf(t *testing.T, b browsertest.Browser) pageScrollback {
	t.Helper()

	var s pageScrollback
	if err := b.Evaluate("govaxTerminal.scrollback()", &s); err != nil {
		t.Fatal(err)
	}

	return s
}

// drawnLines are the screen's rows as the page drew them, each without
// its trailing blanks, once the screen has been drawn.
func drawnLines(t *testing.T, b browsertest.Browser) []string {
	t.Helper()

	var lines []string

	err := b.Evaluate(`govaxTerminal.drawn().then(() =>
		[...document.querySelectorAll("#screen .row")].map((r) => r.textContent.trimEnd()))`, &lines)
	if err != nil {
		t.Fatal(err)
	}

	return lines
}

// pageEval runs a script in the page whose result doesn't matter.
func pageEval(t *testing.T, b browsertest.Browser, js string) {
	t.Helper()

	if err := b.Evaluate(js, nil); err != nil {
		t.Fatalf("%s: %v", js, err)
	}
}

// numbered is n lines, "L001" on, each ended by CR LF.
func numbered(from, n int) string {
	var sb strings.Builder
	for i := from; i < from+n; i++ {
		fmt.Fprintf(&sb, "L%03d\r\n", i)
	}

	return sb.String()
}

// TestBrowserScrollback: lines that scroll off the screen are kept, as
// many as the settings say; the wheel, Shift+Page Up, and the scroll
// bar's track move the view back, the screen's rows then showing the kept
// lines; new output leaves the view on what it showed; a key typed
// brings it back to the screen; a scrollback of 0 hides the bar and
// widens the screen, and the host hears of the new size; Clear forgets
// the lines kept, and so does a logout, the screen's text kept; and the
// size is a setting kept in the browser, the lines are not.
func TestBrowserScrollback(t *testing.T) {
	t.Parallel()

	b := browsertest.ForTest(t, browsertest.Options{Width: 900, Height: 540})
	h := newFakeHost(t)

	if err := b.Open(h.url); err != nil {
		t.Fatal(err)
	}

	s := h.session(t)
	size := pageSize(t, b)
	rows := size[1]

	sb := scrollbackOf(t, b)
	if sb.Limit != 1000 || sb.Lines != 0 || sb.Offset != 0 || !sb.Bar {
		t.Fatalf("a first visit's scrollback: %+v", sb)
	}

	// 100 lines, each ended by CR LF: the screen shows the last rows-1 and
	// a blank line, and the rest are kept.
	_, _ = s.line.Write([]byte(numbered(1, 100)))

	want := 101 - rows
	eventually(t, func() string { return fmt.Sprintf("%+v", scrollbackOf(t, b)) },
		func() bool { return scrollbackOf(t, b).Lines == want })

	sb = scrollbackOf(t, b)
	if sb.Text[0] != "L001" || sb.Text[want-1] != fmt.Sprintf("L%03d", want) {
		t.Errorf("the lines kept: %q ... %q", sb.Text[0], sb.Text[want-1])
	}

	// The wheel turned three lines toward the person: the view three lines
	// back, the kept lines' last three above the screen's.
	pageEval(t, b, `document.querySelector("#area").dispatchEvent(
		new WheelEvent("wheel", {deltaY: -3, deltaMode: 1, bubbles: true, cancelable: true}))`)

	eventually(t, func() string { return fmt.Sprintf("%+v", scrollbackOf(t, b).Offset) },
		func() bool { return scrollbackOf(t, b).Offset == 3 })

	lines := drawnLines(t, b)
	if len(lines) != rows || lines[0] != fmt.Sprintf("L%03d", want-2) || lines[3] != fmt.Sprintf("L%03d", want+1) {
		t.Errorf("three lines back, the screen shows %q", lines)
	}

	scrolledText := func() string { return pageString(t, b, `document.querySelector("#scrolled").textContent`) }
	eventually(t, scrolledText, func() bool { return scrolledText() == "Scrolled back 3 lines" })

	// Shift+Page Up: a screenful (the rows less one) further back, and
	// nothing sent to the host.
	before := s.received()

	pageEval(t, b, `document.dispatchEvent(new KeyboardEvent("keydown",
		{code: "PageUp", key: "PageUp", shiftKey: true, bubbles: true, cancelable: true}))`)

	if got := scrollbackOf(t, b).Offset; got != 3+rows-1 {
		t.Errorf("after Shift+Page Up the view is %d back, not %d", got, 3+rows-1)
	}

	// Output while the view is back: five more lines kept, and the view
	// moves on with them, showing what it showed.
	top := drawnLines(t, b)[0]

	_, _ = s.line.Write([]byte(numbered(101, 5)))
	eventually(t, func() string { return fmt.Sprintf("%+v", scrollbackOf(t, b).Lines) },
		func() bool { return scrollbackOf(t, b).Lines == want+5 })

	if got := scrollbackOf(t, b).Offset; got != 3+rows-1+5 {
		t.Errorf("after output the view is %d back, not %d", got, 3+rows-1+5)
	}

	if got := drawnLines(t, b)[0]; got != top {
		t.Errorf("output moved the view: its top line was %q, is %q", top, got)
	}

	// A key typed: sent, and the view back on the screen.
	if err := b.Type("x"); err != nil {
		t.Fatal(err)
	}

	eventually(t, s.received, func() bool { return s.received() == before+"x" })

	if got := scrollbackOf(t, b).Offset; got != 0 {
		t.Errorf("after a key the view is %d back", got)
	}

	eventually(t, scrolledText, func() bool { return scrolledText() == "" })

	// A press on the track above the thumb (which is at the bottom): a
	// screenful back.
	pageEval(t, b, `(() => { const bar = document.querySelector("#scrollbar");
		const box = bar.getBoundingClientRect();
		const at = {clientX: box.left + box.width / 2, clientY: box.top + 4, button: 0, bubbles: true, cancelable: true, pointerId: 1};
		bar.dispatchEvent(new PointerEvent("pointerdown", at));
		bar.dispatchEvent(new PointerEvent("pointerup", at)); })()`)

	if got := scrollbackOf(t, b).Offset; got != rows-1 {
		t.Errorf("after a press on the track the view is %d back, not %d", got, rows-1)
	}

	// Shift+End: the screen again.
	pageEval(t, b, `document.dispatchEvent(new KeyboardEvent("keydown",
		{code: "End", key: "End", shiftKey: true, bubbles: true, cancelable: true}))`)

	if got := scrollbackOf(t, b).Offset; got != 0 {
		t.Errorf("after Shift+End the view is %d back", got)
	}

	// The settings: 0 lines hides the bar, the screen is wider, and the
	// host hears of it.
	setScrollback := func(n int) {
		t.Helper()
		pageEval(t, b, fmt.Sprintf(`(() => { const f = document.querySelector("#scrollback-lines");
			f.value = "%d"; f.dispatchEvent(new Event("change", {bubbles: true})); })()`, n))
	}

	pageClick(t, b, "#settings-button")
	setScrollback(0)

	sb = scrollbackOf(t, b)
	if sb.Limit != 0 || sb.Lines != 0 || sb.Bar {
		t.Errorf("with a scrollback of 0: %+v", sb)
	}

	eventually(t, func() string { return fmt.Sprintf("the screen without the bar: %v", pageSize(t, b)) },
		func() bool { return pageSize(t, b)[0] > size[0] })

	wider := pageSize(t, b)
	eventually(t, func() string { return "the line's size without the bar" },
		func() bool { c, r := s.line.Size(); return c == wider[0] && r == wider[1] })

	_, _ = s.line.Write([]byte(numbered(1, 50)))
	eventually(t, func() string { return "the output" },
		func() bool { return strings.Contains(strings.Join(drawnLines(t, b), "\n"), "L050") })

	if got := scrollbackOf(t, b).Lines; got != 0 {
		t.Errorf("a scrollback of 0 kept %d lines", got)
	}

	// Wheel with nothing kept: nothing moves.
	pageEval(t, b, `document.querySelector("#area").dispatchEvent(
		new WheelEvent("wheel", {deltaY: -3, deltaMode: 1, bubbles: true, cancelable: true}))`)

	if got := scrollbackOf(t, b).Offset; got != 0 {
		t.Errorf("the wheel moved a view with nothing kept: %d", got)
	}

	// 20 lines: the bar again, the screen its first size, and at most 20
	// kept, the last of them the line above the screen's rows-1.
	setScrollback(20)
	eventually(t, func() string { return fmt.Sprintf("the screen with the bar: %v", pageSize(t, b)) },
		func() bool { return pageSize(t, b) == size })

	_, _ = s.line.Write([]byte(numbered(1, 100)))
	eventually(t, func() string { return fmt.Sprintf("%+v", scrollbackOf(t, b)) },
		func() bool { sb := scrollbackOf(t, b); return sb.Lines == 20 && sb.Text[19] == fmt.Sprintf("L%03d", 101-rows) })

	keptText := func() string { return pageString(t, b, `document.querySelector("#scrollback-kept").textContent`) }
	eventually(t, keptText, func() bool { return keptText() == "20 kept" })

	// Clear: the lines forgotten.
	pageEval(t, b, `govaxTerminal.drawn()`)
	pageClick(t, b, "#scrollback-clear")

	if got := scrollbackOf(t, b).Lines; got != 0 {
		t.Errorf("after Clear %d lines are kept", got)
	}

	eventually(t, keptText, func() bool { return keptText() == "0 kept" })

	// A logout, with the view scrolled back: the lines forgotten, the
	// view on the screen, and the screen's text kept.
	_, _ = s.line.Write([]byte(numbered(1, 100)))
	eventually(t, func() string { return "lines kept before the logout" },
		func() bool { return scrollbackOf(t, b).Lines == 20 })
	pageClick(t, b, "#settings-button")
	pageEval(t, b, `document.querySelector("#area").dispatchEvent(
		new WheelEvent("wheel", {deltaY: -3, deltaMode: 1, bubbles: true, cancelable: true}))`)

	if got := scrollbackOf(t, b).Offset; got != 3 {
		t.Fatalf("before the logout the view is %d back, not 3", got)
	}

	s.line.HangUp()
	eventually(t, func() string { return fmt.Sprintf("after the logout: %+v", scrollbackOf(t, b)) },
		func() bool { sb := scrollbackOf(t, b); return sb.Lines == 0 && sb.Offset == 0 })

	if got := pageString(t, b, "govaxTerminal.connection()"); got != "loggedout" {
		t.Errorf("the connection's state: %s, want loggedout", got)
	}

	if !strings.Contains(pageString(t, b, "govaxTerminal.picture()"), "L100") {
		t.Errorf("the logout cleared the screen:\n%s", pageString(t, b, "govaxTerminal.picture()"))
	}

	// Return: a new session, which the next step's reload ends.
	if err := b.Key("RETURN"); err != nil {
		t.Fatal(err)
	}

	s = h.session(t)

	// Loaded again: the size kept, the lines not.
	_, _ = s.line.Write([]byte(numbered(1, 100)))
	eventually(t, func() string { return "lines kept before the reload" },
		func() bool { return scrollbackOf(t, b).Lines == 20 })

	if err := b.Open(h.url); err != nil {
		t.Fatal(err)
	}

	h.session(t)

	sb = scrollbackOf(t, b)
	if sb.Limit != 20 || sb.Lines != 0 || !sb.Bar {
		t.Errorf("after a reload: %+v", sb)
	}

	browsertest.NoErrors(t, b)
}
