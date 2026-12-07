package console

import (
	"errors"
	"io"
	"strings"
	"testing"
)

// TestLineReader: RunLines' lines are read as they stand. A newline (or
// a carriage return and newline) ends a line; a Ctrl/C byte drops the
// line read so far; a Ctrl/Z ends a line of text, leaving the end of
// file for the next read, and is the end of file itself on an empty line;
// a last line without a newline is still a line; and then the input's
// end.
func TestLineReader(t *testing.T) {
	t.Parallel()

	r := strings.NewReader("ONE\r\nTW\x03TWO\nTHREE\x1a\x1aFOUR")

	type result struct {
		text string
		end  byte
		eof  bool
	}

	want := []result{
		{"ONE", 0, false},
		{"", keyCtrlC, false},
		{"TWO", 0, false},
		{"THREE", keyCtrlZ, false},
		{"", keyCtrlZ, false}, // the end of file THREE's Ctrl/Z left
		{"", keyCtrlZ, false}, // the second Ctrl/Z, on an empty line
		{"FOUR", 0, true},
		{"", 0, true},
	}

	var l lineReader

	for i, w := range want {
		text, end, err := l.read(r)
		if err != nil && !errors.Is(err, io.EOF) {
			t.Fatalf("read %d: %v", i, err)
		}

		if got := (result{text, end, err != nil}); got != w {
			t.Errorf("read %d = %+v, want %+v", i, got, w)
		}
	}
}
