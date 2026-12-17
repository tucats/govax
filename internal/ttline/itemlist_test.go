package ttline

import (
	"bytes"
	"testing"
)

// TestInitialEchoFrom: a TRM$_INISTRNG's TRM$_INIOFFSET is one-based: 0
// echoes the prompt and the whole text, n the text from its nth
// character and no prompt (VMS 7.1: testdata/get190b's Q02, Q22 to Q24,
// Q29);
// the line holds all of it.
func TestInitialEchoFrom(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		echoFrom int
		echo     string
	}{
		{name: "all echoed", echoFrom: 0, echo: "> ABC"},
		{name: "from 1", echoFrom: 1, echo: "ABC"},
		{name: "from 2", echoFrom: 2, echo: "BC"},
		{name: "from 3", echoFrom: 3, echo: "C"},
		{name: "one past it", echoFrom: 4, echo: ""},
	}

	for _, c := range cases {
		p := plain()
		p.Prompt = []byte("> ")
		p.Initial = "ABC"
		p.EchoFrom = c.echoFrom
		p.Preloaded = true

		e, echo := New(p)
		if string(echo) != c.echo {
			t.Errorf("%s: echo %q, want %q", c.name, echo, c.echo)
		}

		if e.Line() != "ABC" || e.Cursor() != 3 {
			t.Errorf("%s: line %q cursor %d, want ABC at 3", c.name, e.Line(), e.Cursor())
		}

		// The editor knows where the cursor is: the next key's echo
		// follows on.
		if out, _ := e.Key('D'); string(out) != "D" {
			t.Errorf("%s: D echoed %q", c.name, out)
		}
	}
}

// TestEscapeRoom: an escape sequence ending a line may use the room past
// MaxLen (TRM$_ESCTRMOVR); without it, the part that fits is a partial
// escape.
func TestEscapeRoom(t *testing.T) {
	t.Parallel()

	p := plain()
	p.Escape = true
	p.MaxLen = 3

	e, _ := New(p)
	for _, b := range []byte("ab\x1bOP") {
		e.Key(b)
	}

	if r := e.Result(); r.Reason != PartEscape || string(r.Terminator) != "\x1b" {
		t.Errorf("no room: %+v, want a partial escape ESC", r)
	}

	p.EscapeRoom = 3

	e, _ = New(p)
	for _, b := range []byte("ab\x1bOP") {
		e.Key(b)
	}

	if r := e.Result(); r.Reason != Terminated || string(r.Terminator) != "\x1bOP" || string(r.Line) != "ab" {
		t.Errorf("with room: %+v, want ab ended by ESC O P", r)
	}

	// The room is for the terminator only: the data still stops at
	// MaxLen.
	e, _ = New(p)
	for _, b := range []byte("abc") {
		e.Key(b)
	}

	if r := e.Result(); r.Reason != Full || !bytes.Equal(r.Line, []byte("abc")) {
		t.Errorf("data: %+v, want abc, full", r)
	}
}

// TestResultCursor: a line's result says where the cursor was when it
// ended, which an item-list read's IOSB counts from.
func TestResultCursor(t *testing.T) {
	t.Parallel()

	e, _ := New(edited())
	for _, b := range []byte("abcd\x1b[D\x1b[D\r") {
		e.Key(b)
	}

	if r := e.Result(); string(r.Line) != "abcd" || r.Cursor != 2 {
		t.Errorf("result %+v, want abcd with the cursor at 2", r)
	}
}

// TestPreloadedFull: a TRM$_INISTRNG that fills the buffer ends the read
// at once, with no terminator (VMS 7.1: testdata/get190b's Q25).
func TestPreloadedFull(t *testing.T) {
	t.Parallel()

	p := plain()
	p.Prompt, p.Initial, p.Preloaded, p.MaxLen = []byte("Q> "), "abc", true, 3

	e, echo := New(p)
	if r := e.Result(); string(echo) != "Q> abc" || string(r.Line) != "abc" || r.Reason != Full || r.Terminator != nil {
		t.Errorf("echo %q, %+v; want the prompt and abc, the line full", echo, r)
	}
}

// TestReturnAsData: with line editing and the read's own terminators,
// Return not among them is data, echoed as a new line (get190b's Q21).
func TestReturnAsData(t *testing.T) {
	t.Parallel()

	p := plain()
	p.Editing = true
	set := Set{}
	set.Add(0x07)
	p.Terminators = &set

	e, _ := New(p)

	var echo []byte

	for _, b := range []byte("a\rb\x07") {
		out, _ := e.Key(b)
		echo = append(echo, out...)
	}

	if r := e.Result(); string(r.Line) != "a\rb" || string(r.Terminator) != "\x07" {
		t.Errorf("%+v, want a, Return, b, ended by Ctrl/G", r)
	}

	if string(echo) != "a\r\nb\x07" {
		t.Errorf("echo %q, want a, a new line, b, and the bell", echo)
	}
}
