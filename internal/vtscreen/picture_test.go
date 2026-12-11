package vtscreen

import (
	"strings"
	"testing"
)

// TestPicture checks the picture's form (the phase doc's Decision 5),
// worked by hand: the heading, each row in full between bars, the line
// sizes, and the renditions as runs.
func TestPicture(t *testing.T) {
	t.Parallel()

	s := run(12, 4, "\x1b[1;1H\x1b[7mMAIN\x1b[m  \x1b[1mb\x1b[m\x1b[1mold\x1b[m"+
		"\x1b[2;1H\x1b(0lqk\x1b(B"+
		"\x1b[3;1H\x1b#6wide"+
		"\x1b[4;1H\x1b[4mu\x1b[mx\x1b[4;5mu\x1b[m"+
		"\x1b[2;3r\x1b=\x1b[?1h\x1b[2;2H")

	want := strings.Join([]string{
		"SCREEN 12x4, cursor 2,2, keypad application, cursor keys application, scrolling region 2-3",
		"   1 |MAIN  bold  |",
		"   2 |┌─┐         |",
		"   3 |wide  | double width",
		"   4 |uxu         |",
		"     bold: row 1, columns 7-10",
		"     reverse: row 1, columns 1-4",
		"     underline: row 4, columns 1, 3",
		"     blink: row 4, columns 3",
	}, "\n")

	if got := s.Picture(); got != want {
		t.Errorf("picture:\n%s\nwant:\n%s", got, want)
	}

	// The heading lists the other modes only when they differ from the
	// power-up state.
	s = run(10, 2, "\x1b[?2l")
	if got := strings.SplitN(s.Picture(), "\n", 2)[0]; got != "SCREEN 10x2, cursor 1,1, keypad numeric, cursor keys normal, VT52 mode" {
		t.Errorf("VT52 heading %q", got)
	}

	s = run(10, 2, "\x1b[?6h\x1b[?7l\x1b[20h\x1b[?5h")
	if got := strings.SplitN(s.Picture(), "\n", 2)[0]; got !=
		"SCREEN 10x2, cursor 1,1, keypad numeric, cursor keys normal, origin mode, no autowrap, new line mode, reverse screen" {
		t.Errorf("modes heading %q", got)
	}
}

// FuzzScreen checks that no output can make a screen panic or put its
// cursor off the screen, and that the screen's text keeps its size.
func FuzzScreen(f *testing.F) {
	f.Add([]byte("\x1b[2;4r\x1b[?6h\x1b[99;99H\x1b#6abcdefghijkl\x1bM\x1bD\x1b[?3h\x1b[?3l"))
	f.Add([]byte("\x1b[?2l\x1bY\x7f\x7f\x1bI\x1b<\x9b6n\x1b[c"))
	f.Add([]byte("\x1b7\x1b[?3h\x1b[1;132H\x1b[?3l\x1b8x"))

	f.Fuzz(func(t *testing.T, out []byte) {
		s := New(20, 6)
		_, _ = s.Write(out)

		cols, rows := s.Size()

		r, c := s.Cursor()
		if r < 1 || r > rows || c < 1 || c > cols {
			t.Fatalf("cursor %d,%d off a %dx%d screen", r, c, cols, rows)
		}

		if c > s.width(r-1) {
			t.Fatalf("cursor column %d past line %d's width %d", c, r, s.width(r-1))
		}

		if top, bottom := s.Margins(); top < 1 || bottom > rows || top >= bottom {
			t.Fatalf("margins %d-%d", top, bottom)
		}

		if got := strings.Count(s.Text(), "\n"); got != rows-1 {
			t.Fatalf("text has %d lines, want %d", got+1, rows)
		}

		_ = s.Picture()
	})
}
