package main

import (
	"bytes"
	"errors"
	"io"
	"sync/atomic"
	"testing"
	"time"
)

// fakeKeys plays the keyboard for a lineDiscipline: each chunk sent is one
// Read's keys, an empty chunk a Read that returns nothing (the source woken
// so the discipline looks at atPrompt again), and closing it the end of
// the input.
type fakeKeys chan []byte

func (k fakeKeys) Read(p []byte) (int, error) {
	chunk, ok := <-k
	if !ok {
		return 0, io.EOF
	}

	return copy(p, chunk), nil
}

// discipline returns a discipline on fresh keys, its echo, and its prompt
// switch.
func discipline() (*lineDiscipline, fakeKeys, *bytes.Buffer, *atomic.Bool) {
	keys := make(fakeKeys, 16)
	echo := &bytes.Buffer{}
	prompt := &atomic.Bool{}

	return newLineDiscipline(keys, prompt.Load, echo), keys, echo, prompt
}

// readOnce is one Read of d, as the pump makes it.
func readOnce(t *testing.T, d *lineDiscipline) (string, error) {
	t.Helper()

	buf := make([]byte, 4096)
	n, err := d.Read(buf)

	return string(buf[:n]), err
}

// expectRead checks the next Read's bytes.
func expectRead(t *testing.T, d *lineDiscipline, want string) {
	t.Helper()

	got, err := readOnce(t, d)
	if err != nil || got != want {
		t.Fatalf("read = %q, %v; want %q", got, err, want)
	}
}

// expectEcho checks what has been echoed so far.
func expectEcho(t *testing.T, echo *bytes.Buffer, want string) {
	t.Helper()

	if echo.String() != want {
		t.Errorf("echo = %q; want %q", echo.String(), want)
	}
}

func TestLineDiscipline_line(t *testing.T) {
	d, keys, echo, _ := discipline()

	keys <- []byte("ab")
	keys <- []byte("c\r")

	expectRead(t, d, "abc\n")
	expectEcho(t, echo, "abc\r\n")
}

func TestLineDiscipline_linesInOneRead(t *testing.T) {
	d, keys, _, _ := discipline()

	keys <- []byte("one\rtwo\r")

	expectRead(t, d, "one\n")
	expectRead(t, d, "two\n")
}

// TestLineDiscipline_erase: DEL erases the character before the cursor;
// Ctrl/H, VMS's, moves to the line's start, where d overstrikes a.
func TestLineDiscipline_erase(t *testing.T) {
	d, keys, echo, _ := discipline()

	keys <- []byte("ab\x7fc\bd\r")

	expectRead(t, d, "dc\n")
	expectEcho(t, echo, "ab\b\x1b[Kc\b\bdc\b\r\n")
}

func TestLineDiscipline_eraseLine(t *testing.T) {
	d, keys, echo, _ := discipline()

	keys <- []byte("abc\x15x\r")

	expectRead(t, d, "x\n")
	expectEcho(t, echo, "abc\b\b\b\x1b[Kx\r\n")
}

// TestLineDiscipline_ctrlZ: the reads a Unix terminal gives for CTRL/Z,
// which the pump turns into VMS's.
func TestLineDiscipline_ctrlZ(t *testing.T) {
	d, keys, echo, _ := discipline()

	keys <- []byte("ab\x1a\x1a")

	expectRead(t, d, "ab")

	if got, err := readOnce(t, d); got != "" || !errors.Is(err, io.EOF) {
		t.Fatalf("CTRL/Z on an empty line: read = %q, %v; want nothing, io.EOF", got, err)
	}

	// The input goes on after it.
	keys <- []byte("c\r")

	expectRead(t, d, "c\n")
	expectEcho(t, echo, "abc\r\n")
}

func TestLineDiscipline_interruptKeys(t *testing.T) {
	d, keys, _, _ := discipline()

	keys <- []byte("ab\x03cd\x19e\r")

	expectRead(t, d, "\x03")
	expectRead(t, d, "\x19")
	expectRead(t, d, "e\n") // the line before each key is dropped
}

// TestLineDiscipline_escapesDropped: an escape sequence that edits
// nothing (Up with nothing to recall, PF1, Delete, ESC x) is dropped.
func TestLineDiscipline_escapesDropped(t *testing.T) {
	d, keys, echo, _ := discipline()

	keys <- []byte("a\x1b[Ab\x1bOPc\x1b[3~\x1bxd\r")

	expectRead(t, d, "abcd\n")
	expectEcho(t, echo, "abcd\r\n")
}

// TestLineDiscipline_controlCharacters: a control key that edits nothing
// (the bell) is ignored; a tab is a character, which DEL erases over its
// columns.
func TestLineDiscipline_controlCharacters(t *testing.T) {
	d, keys, echo, _ := discipline()

	keys <- []byte("a\x07\tb\x7f\x7f\x7fc\r")

	expectRead(t, d, "c\n")
	expectEcho(t, echo, "a\tb\b\x1b[K\b\b\b\b\b\b\b\x1b[K\b\x1b[Kc\r\n")
}

func TestLineDiscipline_utf8(t *testing.T) {
	d, keys, echo, _ := discipline()

	keys <- []byte("caf\xc3")
	keys <- []byte("\xa9!\x7f\x7fe\r")

	expectRead(t, d, "cafe\n")
	expectEcho(t, echo, "caf\xc3\xa9!\b\x1b[K\b\x1b[Ke\r\n")
}

func TestLineDiscipline_noEcho(t *testing.T) {
	d, keys, echo, _ := discipline()

	restore := d.setEcho(false)

	keys <- []byte("pw\x7fx\r")

	expectRead(t, d, "px\n")
	expectEcho(t, echo, "\r\n")

	restore()

	keys <- []byte("ok\r")

	expectRead(t, d, "ok\n")
	expectEcho(t, echo, "\r\nok\r\n")
}

// TestLineDiscipline_atPrompt: readline's keys pass as they come, all of
// them, with no editing and no echo.
func TestLineDiscipline_atPrompt(t *testing.T) {
	d, keys, echo, prompt := discipline()

	prompt.Store(true)

	keys <- []byte("a\x7f\x1b[A\x1a\x03\r")

	expectRead(t, d, "a\x7f\x1b[A\x1a\x03\r")
	expectEcho(t, echo, "")
}

// TestLineDiscipline_typeAhead: a line half typed before the prompt goes
// to readline when the prompt begins, once the source is woken, ahead of
// what is typed then.
func TestLineDiscipline_typeAhead(t *testing.T) {
	keys := make(fakeKeys, 16)
	echo := &lockedBuffer{}
	prompt := &atomic.Bool{}
	d := newLineDiscipline(keys, prompt.Load, echo)

	// The pump is reading when the keys are typed, before the prompt.
	got := make(chan string, 1)

	go func() {
		buf := make([]byte, 4096)
		n, _ := d.Read(buf)
		got <- string(buf[:n])
	}()

	keys <- []byte("SHO")

	deadline := time.Now().Add(5 * time.Second)
	for echo.String() != "SHO" {
		if time.Now().After(deadline) {
			t.Fatalf("echo = %q; want %q", echo.String(), "SHO")
		}

		time.Sleep(time.Millisecond)
	}

	prompt.Store(true)
	keys <- []byte{} // the source woken: the prompt began

	if s := <-got; s != "SHO" {
		t.Fatalf("read = %q; want %q", s, "SHO")
	}

	keys <- []byte("W\r")

	expectRead(t, d, "W\r")

	if echo.String() != "SHO" {
		t.Errorf("echo = %q; want %q", echo.String(), "SHO")
	}
}

func TestLineDiscipline_endOfInput(t *testing.T) {
	d, keys, _, _ := discipline()

	close(keys)

	if _, err := readOnce(t, d); !errors.Is(err, io.EOF) {
		t.Fatalf("read at the end of the input: %v; want io.EOF", err)
	}
}

// TestLineDiscipline_underThePump: the discipline gives the pump the reads
// a cooked Unix terminal gives it, so the pump makes the same VMS keys of
// them as TestAttentionStdin_ctrlZ's.
func TestLineDiscipline_underThePump(t *testing.T) {
	d, keys, echo, _ := discipline()

	keys <- []byte("one\r")
	keys <- []byte("\x1a")
	keys <- []byte("two\x1athree\r")
	close(keys)

	s, echoes, _ := newTestStdin(d, true, testAttentionEngine())

	if got, want := readAll(t, s), "one\n\x1Atwo\x1A\x1Athree\n"; got != want {
		t.Errorf("read %q, want %q", got, want)
	}

	if got, want := echoes.String(), echoExit+"\r\n\r\n"; got != want {
		t.Errorf("the pump echoed %q, want %q", got, want)
	}

	expectEcho(t, echo, "one\r\ntwothree\r\n")
}

// TestLineDiscipline_editingKeys: the keys VMS's line editing gives a
// program's read: the arrows, Ctrl/A to insert, Ctrl/E, Ctrl/J.
func TestLineDiscipline_editingKeys(t *testing.T) {
	d, keys, _, _ := discipline()

	keys <- []byte("ac\x1b[D\x01b\r")

	expectRead(t, d, "abc\n")

	keys <- []byte("one two\n\x05!\r")

	expectRead(t, d, "one !\n")
}

// TestLineDiscipline_recall: Up recalls the last line read, once: the
// driver's recall is one line.
func TestLineDiscipline_recall(t *testing.T) {
	d, keys, _, _ := discipline()

	keys <- []byte("first\r")

	expectRead(t, d, "first\n")

	keys <- []byte("second\r\x1b[A\x1b[A\r")

	expectRead(t, d, "second\n")
	expectRead(t, d, "second\n")
}

// TestLineDiscipline_f6: F6 is Ctrl/C.
func TestLineDiscipline_f6(t *testing.T) {
	d, keys, _, _ := discipline()

	keys <- []byte("ab\x1b[17~c\r")

	expectRead(t, d, "\x03")
	expectRead(t, d, "c\n")
}

// TestLineDiscipline_noEchoTerminators: with the echo off, the line isn't
// edited, and a control key of VMS's default terminators ends it.
func TestLineDiscipline_noEchoTerminators(t *testing.T) {
	d, keys, echo, _ := discipline()

	d.setEcho(false)

	keys <- []byte("pw\x0f")

	expectRead(t, d, "pw\n")
	expectEcho(t, echo, "")
}
