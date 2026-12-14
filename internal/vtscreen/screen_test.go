package vtscreen

import (
	"strings"
	"testing"
)

// Each test's expected screen is worked out by hand from the VT100 User
// Guide's chapter 3 (the section each test names), never copied from a
// run. Most use a small screen, so the expected rows are short to write;
// a VT100's own size is 80 or 132 by 24.

// run makes a columns-by-rows screen and gives it out.
func run(columns, rows int, out string) *Screen {
	s := New(columns, rows)
	_, _ = s.Write([]byte(out))

	return s
}

// wantText checks the screen's text: each row without trailing blanks.
func wantText(t *testing.T, s *Screen, rows ...string) {
	t.Helper()

	if got, want := s.Text(), strings.Join(rows, "\n"); got != want {
		t.Errorf("screen:\n%s\nwant:\n%s", got, want)
	}
}

// wantCursor checks the cursor's position, counted from 1.
func wantCursor(t *testing.T, s *Screen, row, col int) {
	t.Helper()

	if r, c := s.Cursor(); r != row || c != col {
		t.Errorf("cursor at %d,%d, want %d,%d", r, c, row, col)
	}
}

// TestPowerUp checks New's state: blank, home, the whole screen the
// scrolling region, ANSI mode with autowrap.
func TestPowerUp(t *testing.T) {
	t.Parallel()

	s := New(80, 24)

	if c, r := s.Size(); c != 80 || r != 24 {
		t.Errorf("size %dx%d", c, r)
	}

	wantCursor(t, s, 1, 1)

	if top, bottom := s.Margins(); top != 1 || bottom != 24 {
		t.Errorf("margins %d-%d", top, bottom)
	}

	if s.Modes() != powerUpModes {
		t.Errorf("modes %+v", s.Modes())
	}

	if s.Text() != strings.Repeat("\n", 23) {
		t.Errorf("not blank: %q", s.Text())
	}
}

// TestPrintAndAutowrap: DECAWM and the WRAPAROUND feature. The 11th
// character on a 10-column line goes to the next line's start; the 10th
// leaves the cursor in the last column.
func TestPrintAndAutowrap(t *testing.T) {
	t.Parallel()

	s := run(10, 3, "0123456789")
	wantText(t, s, "0123456789", "", "")
	wantCursor(t, s, 1, 10)

	_, _ = s.Write([]byte("AB"))
	wantText(t, s, "0123456789", "AB", "")
	wantCursor(t, s, 2, 3)

	// A carriage return cancels the pending wrap: the next character
	// replaces the first on the same line.
	s = run(10, 3, "0123456789\rX")
	wantText(t, s, "X123456789", "", "")
	wantCursor(t, s, 1, 2)

	// Reset: "displayable characters received when the cursor is at the
	// right margin replace any previous characters there."
	s = run(10, 3, "\x1b[?7l0123456789AB")
	wantText(t, s, "012345678B", "", "")
	wantCursor(t, s, 1, 10)

	// A wrap on the last line scrolls the screen up.
	s = run(4, 2, "\x1b[2;1Habcdef")
	wantText(t, s, "abcd", "ef")
	wantCursor(t, s, 2, 3)
}

// TestControlCharacters: table 3-10.
func TestControlCharacters(t *testing.T) {
	t.Parallel()

	// BS stops at the left margin; HT goes to the next stop (every eight
	// columns at power-up), or to the right margin; CR to the left margin.
	s := run(20, 3, "\bab\bX\tY\tZ\rC")
	wantText(t, s, "CX      Y       Z", "", "")
	wantCursor(t, s, 1, 2)

	// LF, VT, and FF each move down a line without returning.
	s = run(10, 4, "a\nb\vc\fd")
	wantText(t, s, "a", " b", "  c", "   d")

	// NUL, DEL, ENQ, and the unused controls do nothing; BEL is counted.
	s = run(10, 2, "a\x00\x7f\x05\x01\x07b")
	wantText(t, s, "ab", "")

	if s.Bells() != 1 {
		t.Errorf("bells %d, want 1", s.Bells())
	}
}

// TestScrolling: LF and IND at the bottom margin scroll up; RI at the top
// margin scrolls down (IND, RI, NEL).
func TestScrolling(t *testing.T) {
	t.Parallel()

	s := run(5, 3, "1\r\n2\r\n3\r\n4")
	wantText(t, s, "2", "3", "4")
	wantCursor(t, s, 3, 2)

	// RI at the top line scrolls down, a blank line coming in at the top.
	s = run(5, 3, "1\r\n2\r\n3\x1b[H\x1bMx")
	wantText(t, s, "x", "1", "2")

	// NEL is a carriage return and an index; IND keeps the column.
	s = run(5, 3, "ab\x1bDc\x1bEd")
	wantText(t, s, "ab", "  c", "d")
}

// TestScrollingRegion: DECSTBM. Lines outside the region don't move; the
// cursor goes home; a region of fewer than two lines is ignored.
func TestScrollingRegion(t *testing.T) {
	t.Parallel()

	setup := "A\r\nB\r\nC\r\nD\r\nE" // a five-line screen, filled
	s := run(5, 5, setup+"\x1b[2;4r")
	wantCursor(t, s, 1, 1)

	if top, bottom := s.Margins(); top != 2 || bottom != 4 {
		t.Errorf("margins %d-%d, want 2-4", top, bottom)
	}

	// An LF on the bottom margin scrolls lines 2 to 4 only.
	_, _ = s.Write([]byte("\x1b[4;1H\nx"))
	wantText(t, s, "A", "C", "D", "x", "E")

	// RI on the top margin scrolls them down.
	_, _ = s.Write([]byte("\x1b[2;1H\x1bMy"))
	wantText(t, s, "A", "y", "C", "D", "E")

	// Below the region, an LF on the last line doesn't scroll.
	_, _ = s.Write([]byte("\x1b[5;1H\n\nz"))
	wantText(t, s, "A", "y", "C", "D", "z")

	// Top not above bottom: ignored, the cursor left where it was.
	_, _ = s.Write([]byte("\x1b[3;3H\x1b[4;4r"))

	if top, bottom := s.Margins(); top != 2 || bottom != 4 {
		t.Errorf("margins %d-%d after a bad DECSTBM, want 2-4", top, bottom)
	}

	wantCursor(t, s, 3, 3)

	// No parameters: the whole screen again.
	_, _ = s.Write([]byte("\x1b[r"))

	if top, bottom := s.Margins(); top != 1 || bottom != 5 {
		t.Errorf("margins %d-%d, want 1-5", top, bottom)
	}
}

// TestCursorMovement: CUU, CUD, CUF, CUB, CUP, and HVP, with their
// defaults (a parameter of 0 or none is 1) and their stops at the
// margins.
func TestCursorMovement(t *testing.T) {
	t.Parallel()

	cases := []struct {
		out      string
		row, col int
	}{
		{"\x1b[3;4H", 3, 4},
		{"\x1b[3;4f", 3, 4},          // HVP is CUP
		{"\x1b[H", 1, 1},             // no parameters: home
		{"\x1b[0;0H", 1, 1},          // 0 is the default, 1
		{"\x1b[;5H", 1, 5},           // the line left out
		{"\x1b[99;99H", 5, 10},       // clamped to the screen
		{"\x1b[3;4H\x1b[A", 2, 4},    // CUU's default, 1
		{"\x1b[3;4H\x1b[0A", 2, 4},   // a parameter of 0 is 1
		{"\x1b[3;4H\x1b[9A", 1, 4},   // stops at the top margin
		{"\x1b[3;4H\x1b[2B", 5, 4},   // CUD
		{"\x1b[3;4H\x1b[9B", 5, 4},   // stops at the bottom margin
		{"\x1b[3;4H\x1b[3C", 3, 7},   // CUF
		{"\x1b[3;4H\x1b[99C", 3, 10}, // stops at the right margin
		{"\x1b[3;4H\x1b[2D", 3, 2},   // CUB
		{"\x1b[3;4H\x1b[99D", 3, 1},  // stops at the left margin
		{"\x1b[003;0004H", 3, 4},     // leading zeroes are ignored
	}

	for _, c := range cases {
		s := run(10, 5, c.out)
		if r, col := s.Cursor(); r != c.row || col != c.col {
			t.Errorf("%q: cursor %d,%d, want %d,%d", c.out, r, col, c.row, c.col)
		}
	}

	// With a region of lines 2 to 4: CUU and CUD stop at its margins from
	// inside it, and at the screen's edge from outside it.
	region := "\x1b[2;4r"

	for _, c := range []struct {
		out      string
		row, col int
	}{
		{region + "\x1b[3;1H\x1b[9A", 2, 1},
		{region + "\x1b[3;1H\x1b[9B", 4, 1},
		{region + "\x1b[1;1H\x1b[9B", 4, 1}, // from above, it stops at the bottom margin
		{region + "\x1b[5;1H\x1b[9A", 2, 1}, // from below, at the top margin
		{region + "\x1b[1;1H\x1b[A", 1, 1},
		{region + "\x1b[5;1H\x1b[B", 5, 1},
	} {
		s := run(10, 5, c.out)
		if r, col := s.Cursor(); r != c.row || col != c.col {
			t.Errorf("%q: cursor %d,%d, want %d,%d", c.out, r, col, c.row, c.col)
		}
	}
}

// TestOriginMode: DECOM. Lines count from the top margin and the cursor
// can't leave the region; setting or resetting the mode sends the cursor
// home.
func TestOriginMode(t *testing.T) {
	t.Parallel()

	s := run(10, 6, "\x1b[3;5r\x1b[?6h")
	wantCursor(t, s, 3, 1)

	_, _ = s.Write([]byte("\x1b[2;4H"))
	wantCursor(t, s, 4, 4)

	_, _ = s.Write([]byte("\x1b[9;1H"))
	wantCursor(t, s, 5, 1) // held at the bottom margin

	// The cursor position report counts from the top margin too.
	_, _ = s.Write([]byte("\x1b[6n"))

	if got := string(s.TakeReplies()); got != "\x1b[3;1R" {
		t.Errorf("CPR in origin mode %q", got)
	}

	_, _ = s.Write([]byte("\x1b[?6l"))
	wantCursor(t, s, 1, 1)
}

// TestErase: ED and EL with each parameter. The cursor doesn't move.
func TestErase(t *testing.T) {
	t.Parallel()

	fill := "abcde\r\nfghij\r\nklmno\x1b[2;3H" // the cursor on the "h"

	cases := []struct {
		seq  string
		rows []string
	}{
		{"\x1b[J", []string{"abcde", "fg", ""}},
		{"\x1b[0J", []string{"abcde", "fg", ""}},
		{"\x1b[1J", []string{"", "   ij", "klmno"}},
		{"\x1b[2J", []string{"", "", ""}},
		{"\x1b[K", []string{"abcde", "fg", "klmno"}},
		{"\x1b[1K", []string{"abcde", "   ij", "klmno"}},
		{"\x1b[2K", []string{"abcde", "", "klmno"}},
		{"\x1b[5J", []string{"abcde", "fghij", "klmno"}}, // other values: nothing
	}

	for _, c := range cases {
		s := run(5, 3, fill+c.seq)
		wantText(t, s, c.rows...)
		wantCursor(t, s, 2, 3)
	}
}

// TestTabStops: HTS and TBC, and the power-up stops.
func TestTabStops(t *testing.T) {
	t.Parallel()

	// A stop set in column 4, and the one in column 9 cleared.
	s := run(20, 2, "\x1b[1;4H\x1bH\x1b[1;9H\x1b[g\r\tA\tB")
	wantText(t, s, "   A            B", "")

	// All cleared: a tab goes to the right margin.
	s = run(20, 2, "\x1b[3g\tC")
	wantText(t, s, "                   C", "")

	// TBC's other values are ignored.
	s = run(20, 2, "\x1b[2g\tD")
	wantText(t, s, "        D", "")
}

// TestRendition: SGR. Attributes accumulate until 0 (or no parameter);
// other values are ignored; several parameters act in order.
func TestRendition(t *testing.T) {
	t.Parallel()

	s := run(10, 2, "a\x1b[1mb\x1b[4;7mc\x1b[mD\x1b[5;31me\x1b[0;04;005mf\x1b[;7mg")

	want := []Attr{0, Bold, Bold | Underline | Reverse, 0, Blink, Underline | Blink, Reverse}
	for i, a := range want {
		if got := s.Cell(1, i+1).Attr; got != a {
			t.Errorf("column %d: attr %v, want %v", i+1, got, a)
		}
	}

	// Erasing leaves blanks with no rendition.
	_, _ = s.Write([]byte("\x1b[7m\x1b[1;1H\x1b[K"))

	if got := s.Cell(1, 1); got != blank {
		t.Errorf("erased cell %+v", got)
	}
}

// TestCharacterSets: SCS, SO, SI, and table 3-9.
func TestCharacterSets(t *testing.T) {
	t.Parallel()

	cases := []struct{ out, want string }{
		{"\x1b(0lqk\r\nx x\r\nmqj", "┌─┐\n│ │\n└─┘"},
		{"\x1b(0_`afgjklmnopqrstuvwxyz{|}~", " ◆▒°±┘┐┌└┼⎺⎻─⎼⎽├┤┴┬│≤≥π≠£·"},
		{"\x1b(0ABC^\x1b(BAB", "ABC^AB"},   // only 137 to 176 octal change
		{"\x1b(A#3\x1b(B#", "£3#"},         // the UK set's one difference
		{"\x1b)0aq\x0eaq\x0faq", "aq▒─aq"}, // G1 by SO, G0 again by SI
		{"\x1b(1q\x1b(2q", "q─"},           // the alternate ROM sets
		{"\x1b(Zq", "q"},                   // an unknown set changes nothing
	}

	for _, c := range cases {
		s := run(30, 3, c.out)
		if got := strings.TrimRight(s.Text(), "\n"); got != c.want {
			t.Errorf("%q: %q, want %q", c.out, got, c.want)
		}
	}
}

// TestSaveRestore: DECSC saves the position, the rendition, and the
// character sets; DECRC brings them back.
func TestSaveRestore(t *testing.T) {
	t.Parallel()

	s := run(10, 3, "\x1b[2;3H\x1b[1m\x1b(0\x1b7\x1b[m\x1b(B\x1b[H\x1b8q")
	wantText(t, s, "", "  ─", "")
	wantCursor(t, s, 2, 4)

	if s.Cell(2, 3).Attr != Bold {
		t.Errorf("restored rendition %v", s.Cell(2, 3).Attr)
	}

	// Nothing saved: home, with the power-up rendition and set.
	s = run(10, 3, "\x1b[2;3H\x1b[7m\x1b8q")
	wantText(t, s, "q", "", "")

	if s.Cell(1, 1).Attr != 0 {
		t.Errorf("rendition %v after a DECRC with nothing saved", s.Cell(1, 1).Attr)
	}
}

// TestReplies: DA, DECID, DSR, CPR, and DECREQTPARM.
func TestReplies(t *testing.T) {
	t.Parallel()

	cases := []struct{ out, want string }{
		{"\x1b[c", "\x1b[?1;2c"},
		{"\x1b[0c", "\x1b[?1;2c"},
		{"\x1b[1c", ""}, // a DA with a parameter is a report, not a request
		{"\x1bZ", "\x1b[?1;2c"},
		{"\x1b[5n", "\x1b[0n"},
		{"\x1b[3;7H\x1b[6n", "\x1b[3;7R"},
		{"\x1b[x", "\x1b[2;1;1;112;112;1;0x"},
		{"\x1b[1x", "\x1b[3;1;1;112;112;1;0x"},
		{"\x1b[c\x1b[5n", "\x1b[?1;2c\x1b[0n"},
	}

	for _, c := range cases {
		s := run(10, 5, c.out)
		if got := string(s.TakeReplies()); got != c.want {
			t.Errorf("%q: replied %q, want %q", c.out, got, c.want)
		}

		if again := s.TakeReplies(); len(again) != 0 {
			t.Errorf("%q: replies kept after TakeReplies: %q", c.out, again)
		}
	}
}

// TestModes: SM and RM, ANSI and DEC private, and the keypad modes.
func TestModes(t *testing.T) {
	t.Parallel()

	s := run(80, 24, "\x1b[?1h\x1b=\x1b[?4;5;8;9h\x1b[20h")
	want := Modes{
		ANSI: true, CursorKeys: true, KeypadApplication: true, SmoothScroll: true,
		ReverseScreen: true, Autowrap: true, AutoRepeat: true, Interlace: true, NewLine: true,
	}

	if s.Modes() != want {
		t.Errorf("modes set:\n%+v\nwant\n%+v", s.Modes(), want)
	}

	_, _ = s.Write([]byte("\x1b[?1l\x1b>\x1b[?4;5;8;9l\x1b[20l\x1b[?0h\x1b[?99h"))

	want = Modes{ANSI: true, Autowrap: true}
	if s.Modes() != want {
		t.Errorf("modes reset:\n%+v\nwant\n%+v", s.Modes(), want)
	}

	// LNM: LF also returns the carriage.
	s = run(10, 3, "\x1b[20hab\ncd")
	wantText(t, s, "ab", "cd", "")
}

// TestColumns: DECCOLM. 132 or 80 columns, the screen cleared, the
// margins reset, the cursor home.
func TestColumns(t *testing.T) {
	t.Parallel()

	s := run(80, 24, "text\x1b[5;10r\x1b[10;10H\x1b[?3h")

	if c, _ := s.Size(); c != 132 || !s.Modes().Columns132 {
		t.Errorf("columns %d after DECCOLM set", c)
	}

	wantCursor(t, s, 1, 1)

	if top, bottom := s.Margins(); top != 1 || bottom != 24 {
		t.Errorf("margins %d-%d", top, bottom)
	}

	if strings.TrimSpace(s.Text()) != "" {
		t.Errorf("not cleared: %q", s.Text())
	}

	_, _ = s.Write([]byte("\x1b[1;132HZ"))

	if s.Cell(1, 132).Rune != 'Z' {
		t.Error("nothing in column 132")
	}

	_, _ = s.Write([]byte("\x1b[?3l"))

	if c, _ := s.Size(); c != 80 {
		t.Errorf("columns %d after DECCOLM reset", c)
	}
}

// TestEmbeddedControls: a control character in a sequence acts at once
// and the sequence goes on; ESC starts a new one; CAN and SUB end it and
// show the error character (table 3-10 and "Control Characters").
func TestEmbeddedControls(t *testing.T) {
	t.Parallel()

	// BS inside ESC [ 2 C: the cursor goes back one, then forward two.
	s := run(10, 2, "abc\x1b[2\bCX")
	wantText(t, s, "abc X", "")

	// ESC inside a sequence abandons it: ESC [ 3 is lost, ESC [ 1 C acts.
	s = run(10, 2, "\x1b[3\x1b[1CY")
	wantText(t, s, " Y", "")

	// CAN: the sequence is not carried out; the error character shows,
	// and the rest is text.
	s = run(10, 2, "\x1b[2\x18C")
	wantText(t, s, "▒C", "")

	s = run(10, 2, "a\x1aB")
	wantText(t, s, "a▒B", "")
}

// TestIgnoredSequences: sequences a VT100 doesn't have are read to their
// end and do nothing.
func TestIgnoredSequences(t *testing.T) {
	t.Parallel()

	for _, out := range []string{
		"\x1b[>5h",     // another private marker
		"\x1b[1?h",     // a marker after a parameter
		"\x1b[1 q",     // an intermediate
		"\x1b[1:2m",    // a colon
		"\x1b[5S",      // a final the VT100 hasn't
		"\x1b%G",       // an escape sequence it hasn't
		"\x1b(%5",      // two intermediates
		"\x1b[?1;2;3J", // a private ED
	} {
		s := run(10, 2, "a"+out+"b")
		wantText(t, s, "ab", "")

		if s.Modes() != powerUpModes {
			t.Errorf("%q changed the modes: %+v", out, s.Modes())
		}
	}
}

// TestLineSize: DECDWL, DECDHL, DECSWL. A doubled line holds half the
// columns, loses what was past them, and wraps at its half; ED's whole
// lines become single width.
func TestLineSize(t *testing.T) {
	t.Parallel()

	s := run(10, 3, "0123456789\x1b[1;8H\x1b#6")

	if s.LineSize(1) != DoubleWidth {
		t.Errorf("line size %v", s.LineSize(1))
	}

	if got := s.Row(1); got != "01234" {
		t.Errorf("double-width row %q", got)
	}

	wantCursor(t, s, 1, 5) // past the right margin: moved to it

	_, _ = s.Write([]byte("XY"))
	wantText(t, s, "0123X", "Y", "")

	_, _ = s.Write([]byte("\x1b[1;1H\x1b#5"))

	if got := s.Row(1); got != "0123X     " {
		t.Errorf("single-width again %q", got)
	}

	// Moving onto a doubled line past its right margin puts the cursor
	// at the margin.
	_, _ = s.Write([]byte("\x1b[1;1H\x1b#6\x1b[2;9H\x1bM"))
	wantCursor(t, s, 1, 5)

	_, _ = s.Write([]byte("\x1b[2;9H\x1b[A"))
	wantCursor(t, s, 1, 5)

	_, _ = s.Write([]byte("\x1b[2;1H\x1b#3\x1b[3;1H\x1b#4"))

	if s.LineSize(2) != DoubleHeightTop || s.LineSize(3) != DoubleHeightBottom {
		t.Errorf("line sizes %v %v", s.LineSize(2), s.LineSize(3))
	}

	_, _ = s.Write([]byte("\x1b[2J"))

	if s.LineSize(2) != SingleWidth || s.LineSize(3) != SingleWidth {
		t.Error("ED 2 left a double line")
	}
}

// TestAlignmentAndReset: DECALN fills the screen with E; RIS and DECTST
// go back to the power-up state.
func TestAlignmentAndReset(t *testing.T) {
	t.Parallel()

	s := run(3, 2, "\x1b#8")
	wantText(t, s, "EEE", "EEE")

	s = run(10, 4, "text\x1b[2;3r\x1b[?1h\x1b=\x1b[1m\x1b(0\x1b[3g\x1b7\x1b[1q\x1bc")
	wantText(t, s, "", "", "", "")
	wantCursor(t, s, 1, 1)

	if s.Modes() != powerUpModes || s.LEDs() != [4]bool{} {
		t.Errorf("modes %+v, LEDs %v after RIS", s.Modes(), s.LEDs())
	}

	if top, bottom := s.Margins(); top != 1 || bottom != 4 {
		t.Errorf("margins %d-%d after RIS", top, bottom)
	}

	_, _ = s.Write([]byte("\tq"))
	wantText(t, s, "        q", "", "", "") // tabs, rendition, and set back

	if s.Cell(1, 9).Attr != 0 {
		t.Error("rendition kept through RIS")
	}

	s = run(10, 2, "x\x1b[?6h\x1b[2;0y")
	wantText(t, s, "", "")

	if s.Modes() != powerUpModes {
		t.Error("DECTST didn't reset")
	}
}

// TestLEDs: DECLL.
func TestLEDs(t *testing.T) {
	t.Parallel()

	s := run(10, 2, "\x1b[1;3q")
	if s.LEDs() != [4]bool{true, false, true, false} {
		t.Errorf("LEDs %v", s.LEDs())
	}

	_, _ = s.Write([]byte("\x1b[q\x1b[4;9q"))

	if s.LEDs() != [4]bool{false, false, false, true} {
		t.Errorf("LEDs %v", s.LEDs())
	}
}

// TestVT52Mode: DECANM reset, and the VT52-mode sequences.
func TestVT52Mode(t *testing.T) {
	t.Parallel()

	// ESC Y line column, each plus 37 octal: line 3, column 6.
	s := run(10, 5, "\x1b[?2l\x1bY\x22\x25X")
	wantText(t, s, "", "", "     X", "", "")

	if s.Modes().ANSI {
		t.Error("still in ANSI mode")
	}

	// In VT52 mode an ANSI sequence isn't read: ESC [ is a VT52 ESC with
	// an unknown final, and the rest is text.
	_, _ = s.Write([]byte("\x1bH\x1b[2J"))
	wantText(t, s, "2J", "", "     X", "", "")

	// The cursor moves, graphics, erasing, identify, and the keypad.
	s = run(10, 4, "\x1b[?2labc\x1bD\x1bD\x1bBd\x1bAe\x1bCf\x1bFq\x1bGq\x1b=\x1bZ")
	wantText(t, s, "abe f─q", " d", "", "")

	if got := string(s.TakeReplies()); got != "\x1b/Z" {
		t.Errorf("VT52 identify replied %q", got)
	}

	if !s.Modes().KeypadApplication {
		t.Error("ESC = in VT52 mode didn't set the keypad mode")
	}

	// ESC H home, ESC I a reverse line feed at the top (a scroll down),
	// ESC Y to line 2, ESC K erasing it, ESC Y to line 1 column 2, and ESC
	// J erasing to the end of the screen.
	s = run(10, 3, "\x1b[?2la\r\nb\r\nc\x1bH\x1bIX\x1bY\x21\x20\x1bK")
	wantText(t, s, "X", "", "b")

	_, _ = s.Write([]byte("\x1bY\x20\x21\x1bJ"))
	wantText(t, s, "X", "", "")

	// ESC < goes back to ANSI mode.
	s = run(10, 2, "\x1b[?2l\x1b<\x1b[1;3HZ")
	wantText(t, s, "  Z", "")
}

// TestEightBit: bytes beyond the VT100's 7-bit set. The 8-bit CSI, IND,
// NEL, HTS, and RI act as their ESC forms; other C1 controls are ignored;
// 0xA0 to 0xFF show as Latin-1.
func TestEightBit(t *testing.T) {
	t.Parallel()

	// CSI 2;3 H, then NEL to line 3, IND there scrolling up, RI back to
	// line 2, and 0x90 (DCS) ignored.
	s := run(10, 3, "a\x9b2;3Hb\x85c\x84d\x8de\x90f\xe9")
	wantText(t, s, "  b", "c efé", " d")

	s = run(10, 3, "\xe9t\xe9")
	wantText(t, s, "été", "", "")
}

// TestResize: a script's SET SIZE. What fits stays, the margins become
// the whole screen, and the cursor is kept on the screen.
func TestResize(t *testing.T) {
	t.Parallel()

	s := run(10, 4, "ab\r\ncd\r\nef\x1b[2;3r\x1b[4;9H")
	s.Resize(5, 2)

	if c, r := s.Size(); c != 5 || r != 2 {
		t.Errorf("size %d x %d", c, r)
	}

	wantText(t, s, "ab", "cd")
	wantCursor(t, s, 2, 5)

	if top, bottom := s.Margins(); top != 1 || bottom != 2 {
		t.Errorf("margins %d-%d", top, bottom)
	}

	// Larger again: the new cells are blank, and the last column takes
	// characters.
	s.Resize(132, 50)
	wantText(t, s, append([]string{"ab", "cd"}, make([]string, 48)...)...)

	if !s.Modes().Columns132 {
		t.Error("132 columns not DECCOLM's")
	}

	_, _ = s.Write([]byte("\x1b[50;132HZ"))

	if s.Cell(50, 132).Rune != 'Z' {
		t.Errorf("cell 50,132 is %q", s.Cell(50, 132).Rune)
	}

	// RIS keeps the new size.
	_, _ = s.Write([]byte("\x1bc"))

	if c, r := s.Size(); c != 132 || r != 50 {
		t.Errorf("size %d x %d after RIS", c, r)
	}

	// On a doubled line, the cursor is kept within the line's half of
	// the new width: 41 columns hold 20 doubled characters (found by
	// Phase 181's random test of the JavaScript core).
	s = run(80, 24, "\x1b[1;80H\x1b#3")
	wantCursor(t, s, 1, 40)
	s.Resize(41, 5)
	wantCursor(t, s, 1, 20)
}
