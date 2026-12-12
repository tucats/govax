package edt

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/edt/buffer"
)

// TestDeleteBuffers walks the delete buffers' rules (the manual's D and
// UNDC, edt168b's U01): nothing deleted puts nothing back; a count keeps
// only the last piece; D with an entity that has no buffer leaves them
// all; a terminator goes back as a line break; UNDL's count puts the line
// back that many times, the cursor on the first; and the lines' numbers
// by Decision 6.
func TestDeleteBuffers(t *testing.T) {
	t.Parallel()

	s := probeSession("LIST.TXT;1")
	s.nkEnter()

	for _, step := range []struct{ cmds, want, nums string }{
		{"UNDC UNDW UNDL", "[A]lpha line one", ""},
		{"3DC", "[h]a line one", ""},
		{"UNDC", "[p]ha line one", ""},
		{"DW", "[l]ine one", ""},
		{`D"one"`, "[o]ne", ""},
		{"UNDW", "[p]ha one", ""},
		{"EL DC", "pha one[B]ravo", "1 3 4"},
		// The split line keeps its number, the rest numbered after it.
		{"UNDC", "pha one[<CR>]", "1 2 3"},
		{"L", "[B]ravo", ""},
		{"DL", "[C]harlie line three is the longest", "1 3 4"},
		// Whole lines go before the cursor's, numbered between.
		{"2UNDL", "[B]ravo", "1 1.1 1.2 3"},
		{"L", "[B]ravo", ""},
		{"L", "[C]harlie line three is the longest", ""},
		{"-DL", "[C]harlie line three is the longest", "1 1.1 3"},
		{"UNDL", "[C]harlie line three is the longest", "1 1.1 2.1 3"},
		{"-L", "[B]ravo", ""},
	} {
		if err := s.nkLine(step.cmds); err != nil {
			t.Fatalf("%q: %s", step.cmds, err.msg)
		}

		w, p := s.cursor()
		if got := s.cursorText(w, p); got != step.want {
			t.Errorf("%q: %q, want %q", step.cmds, got, step.want)
		}

		if got := firstNumbers(w, 3+len(step.nums)/4); step.nums != "" && !strings.HasPrefix(got, step.nums+" ") {
			t.Errorf("%q: numbers %q, want %q first", step.cmds, got, step.nums)
		}
	}
}

// firstNumbers is the numbers of w's buffer's first n lines, each
// followed by a blank.
func firstNumbers(w walker, n int) string {
	var out strings.Builder

	for i := range n {
		if l, ok := w.b.Line(i); ok {
			out.WriteString(l.Num.String() + " ")
		}
	}

	return out.String()
}

// TestCutAppendNumbers follows edt168c's Y04 past the CUTW it can't
// replay (edt168d's Z01): CUT numbers its lines before the buffer's old
// first line and drops the old ones; APPEND numbers after the last line,
// the old partial last line joining the first new one, which keeps the
// new number; PASTE at [EOB] numbers after the last line, where VMS left
// the partial line's number unset (Decision 6).
func TestCutAppendNumbers(t *testing.T) {
	t.Parallel()

	s := probeSession("LIST.TXT;1")
	s.nkEnter()

	for _, step := range []struct{ cmds, buf, want string }{
		{"L CUTEL", "PASTE", "1 Bravo"},
		{"L APPENDL", "PASTE", "2 BravoCharlie line three is the longest|3 "},
		{"BR APPEND2C", "PASTE", "2 BravoCharlie line three is the longest|4 Al"},
		{"ER PASTE", "MAIN", "1 pha line one|2 |4 Delta|5 |6 Echo final line|7 BravoCharlie line three is the longest|8 Al"},
		{"BR L CUTL=NEW", "NEW", "1 |2 "},
		{"BR CUTL=NEW", "NEW", "0.1 pha line one|0.2 "},
		{"APPENDL=NEW", "NEW", "0.1 pha line one|1.2 Delta|2.2 "},
		{"BR APPENDNL=NEW", "NEW", "0.1 pha line one|1.2 Delta|3.2 |4.2 "},
	} {
		if err := s.nkLine(step.cmds); err != nil {
			t.Fatalf("%q: %s", step.cmds, err.msg)
		}

		if got := bufferLines(s.buffers.Get(step.buf)); got != step.want {
			t.Errorf("%q: %s is %q, want %q", step.cmds, step.buf, got, step.want)
		}
	}
}

// bufferLines is b's lines, each its number, a blank, and its text, with
// "|" between them.
func bufferLines(b *buffer.Buffer) string {
	var lines []string

	for i := range b.Len() {
		l, _ := b.Line(i)
		lines = append(lines, l.Num.String()+" "+l.Text)
	}

	return strings.Join(lines, "|")
}

// TestSRSearchString is SR with no select range (Decision 8 of
// docs/planning/PHASE-170 - EDT keypad mode.md): the search string when
// the cursor is where the last search left it, its start under SET SEARCH
// BEGIN, after it under END; otherwise "No select range active". D SR is
// unconfirmed (SUBS's CUTSR and CHNGCASE's chart showed it).
func TestSRSearchString(t *testing.T) {
	t.Parallel()

	s := probeSession("LIST.TXT;1")
	s.nkEnter()

	for _, step := range []struct{ cmds, want, err string }{
		{`"line"`, "Alpha [l]ine one", ""},
		{"DSR", "Alpha [ ]one", ""},
		// The string is gone: SR is no longer it.
		{"DSR", "Alpha [ ]one", errNoSelect},
		{`"line" C DSR`, "Charlie l[i]ne three is the longest", errNoSelect},
		{`EXT SET SEARCH END`, "Charlie l[i]ne three is the longest", ""},
		{`BR "one" DSR`, "Alpha  [<CR>]", ""},
	} {
		err := s.nkLine(step.cmds)

		got := ""
		if err != nil {
			got = err.msg
		}

		if got != step.err {
			t.Errorf("%q: error %q, want %q", step.cmds, got, step.err)
		}

		w, p := s.cursor()
		if text := s.cursorText(w, p); text != step.want {
			t.Errorf("%q: %q, want %q", step.cmds, text, step.want)
		}
	}
}
