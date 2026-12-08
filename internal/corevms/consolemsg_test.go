package corevms

import (
	"bytes"
	"fmt"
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

	pid := fmt.Sprintf("%08X ", f.env.Process.PID)

	want := "\r\nA\r" + "\n" + pid + "DEBUG: one\r\n" + pid + "DEBUG: two\r" + "\nB\r"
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

	want := fmt.Sprintf("%08X DEBUG: one\r", f.env.Process.PID) + "\nHELLO\r\n" + "AGAIN\r\n"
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

	want := fmt.Sprintf("$ ru\r\n%08X DEBUG: news\r\n$ ru", f.env.Process.PID)
	if got := f.line.TakeOutput(); got != want {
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

	if got, want := buf.String(), fmt.Sprintf("%08X DEBUG: one\n", f.env.Process.PID); got != want {
		t.Errorf("fallback %q, want the complete line only, %q", got, want)
	}

	if got := f.line.TakeOutput(); got != "" {
		t.Errorf("the terminal was sent %q, want nothing", got)
	}
}

// TestConsoleMessages_pid: each line starts with the PID of the process
// current when it was begun, so a line finished after the current
// process has gone keeps its PID, and a line begun with no current
// process has 00000000.
func TestConsoleMessages_pid(t *testing.T) {
	t.Parallel()

	f := newOutputFixture(t)
	f.env.System.SetConsoleDevice("OPA0")

	var buf bytes.Buffer

	w := f.env.System.ConsoleMessages(&buf)
	_, _ = io.WriteString(w, "DEBUG: one")

	f.env.System.procs.current = nil

	_, _ = io.WriteString(w, " ends\nDEBUG: two\n")

	want := fmt.Sprintf("%08X DEBUG: one ends\n00000000 DEBUG: two\n", f.env.Process.PID)
	if got := buf.String(); got != want {
		t.Errorf("fallback %q, want %q", got, want)
	}
}
