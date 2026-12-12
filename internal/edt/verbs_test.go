package edt

import (
	"strings"
	"testing"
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
