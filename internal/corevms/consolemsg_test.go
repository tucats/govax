package corevms

import (
	"bytes"
	"io"
	"testing"
)

// TestConsoleMessages_rows: a message to the console starts on a row of
// its own after a program's write, which leaves the cursor at the start
// of the row its text is on ("line feed, text, carriage return"), so it
// doesn't overwrite that text; its lines end with carriage return and
// line feed, as the raw host terminal needs; a line is held until its
// newline comes; and the program's next write goes on below it, with
// no blank row between.
func TestConsoleMessages_rows(t *testing.T) {
	t.Parallel()

	f := newOutputFixture(t)
	w := f.env.System.ConsoleMessages(io.Discard)

	f.write(t, 0, "\nA\r")

	_, _ = io.WriteString(w, "DEBUG: one\nDEBUG: ")
	_, _ = io.WriteString(w, "two\n")

	f.write(t, 0, "\nB\r")

	want := "\r\nA\r" + "\nDEBUG: one\r\nDEBUG: two\r" + "\nB\r"
	if got := f.line.TakeOutput(); got != want {
		t.Errorf("output %q, want %q", got, want)
	}
}

// TestConsoleMessages_dclWrite: a write in DCL's convention ("text,
// carriage return, line feed"), which starts wherever the cursor is,
// goes on the row below a message, not over it.
func TestConsoleMessages_dclWrite(t *testing.T) {
	t.Parallel()

	f := newOutputFixture(t)
	w := f.env.System.ConsoleMessages(io.Discard)

	_, _ = io.WriteString(w, "DEBUG: one\n")
	f.write(t, 0, "HELLO\r\n")
	f.write(t, 0, "AGAIN\r\n")

	want := "DEBUG: one\r" + "\nHELLO\r\n" + "AGAIN\r\n"
	if got := f.line.TakeOutput(); got != want {
		t.Errorf("output %q, want %q", got, want)
	}
}

// TestConsoleMessages_editing: a message that comes while a line is being
// typed goes out at once, on a row of its own below the line, and the
// prompt and line are shown again below it.
func TestConsoleMessages_editing(t *testing.T) {
	t.Parallel()

	f := newOutputFixture(t)
	w := f.env.System.ConsoleMessages(io.Discard)

	f.read(t, "$ ")
	f.line.Feed("ru")

	_, _ = io.WriteString(w, "DEBUG: news\n")

	if got, want := f.line.TakeOutput(), "$ ru\r\nDEBUG: news\r\n$ ru"; got != want {
		t.Errorf("output %q, want %q", got, want)
	}
}

// TestConsoleMessages_fallback: with no driven console terminal, the
// lines go to the fallback writer as they were written.
func TestConsoleMessages_fallback(t *testing.T) {
	t.Parallel()

	f := newOutputFixture(t)
	f.env.System.SetConsoleDevice("OPA0")

	var buf bytes.Buffer

	w := f.env.System.ConsoleMessages(&buf)
	_, _ = io.WriteString(w, "DEBUG: one\nDEBUG: tw")

	if got := buf.String(); got != "DEBUG: one\n" {
		t.Errorf("fallback %q, want the complete line only", got)
	}

	if got := f.line.TakeOutput(); got != "" {
		t.Errorf("the terminal was sent %q, want nothing", got)
	}
}
