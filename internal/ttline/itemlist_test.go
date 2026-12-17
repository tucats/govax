package ttline

import (
	"bytes"
	"testing"
)

// TestInitialEchoFrom: an initial text whose first part is on the screen
// already echoes only the rest (an item-list read's TRM$_INIOFFSET), and
// the line holds all of it.
func TestInitialEchoFrom(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		echoFrom int
		echo     string
	}{
		{name: "all echoed", echoFrom: 0, echo: "> ABC"},
		{name: "from 1", echoFrom: 1, echo: "> BC"},
		{name: "none", echoFrom: 3, echo: "> "},
		{name: "past the end", echoFrom: 9, echo: "> "},
	}

	for _, c := range cases {
		p := plain()
		p.Prompt = []byte("> ")
		p.Initial = "ABC"
		p.EchoFrom = c.echoFrom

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
