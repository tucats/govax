package opt

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/fortran/ir"
)

// movesModule is a module whose subroutine S has the statements given. Its
// variables: records A and B (B the module's), an array of records C, a
// dummy argument D, strings X and Y, a VOLATILE record V, a long record
// BIG, and RA, an array of a structure with a union, whose fields S1 and S2
// are records laid over each other four bytes apart.
func movesModule(statements ...string) []string {
	lines := []string{
		"module m",
		"  type p",
		"    integer :: n(5)",
		"  end type",
		"  type long",
		"    integer :: n(40)",
		"  end type",
		"  type(p) :: b",
		"contains",
		"  subroutine s(d, i, j)",
		"    type(p) :: a, c(4), d",
		"    type(p), volatile :: v",
		"    type(long) :: big, big2",
		"    integer :: i, j",
		"    character(len=8) :: x, y",
		"    character(len=31) :: odd, odd2",
		"    structure /inner/",
		"      integer two(2)",
		"    end structure",
		"    structure /u/",
		"      union",
		"        map",
		"          record /inner/ s1",
		"          integer pad",
		"        end map",
		"        map",
		"          integer skip",
		"          record /inner/ s2",
		"        end map",
		"      end union",
		"    end structure",
		"    record /u/ r, ra(3)",
	}

	for _, st := range statements {
		lines = append(lines, "    "+st)
	}

	return append(lines, "  end subroutine", "end module")
}

// TestMoves checks which moves are made in pieces.
func TestMoves(t *testing.T) {
	cases := []struct {
		statement string
		pieces    bool
	}{
		// Two variables, a variable and what a dummy points at.
		{"a = b", true},
		{"a = d", true},
		{"d = a", true},
		{"x = y", true},
		{"odd = odd2", true},

		// Two elements of one array, the same one or not; an element and a
		// variable.
		{"c(i) = c(j)", true},
		{"c(i) = c(i + 1)", true},
		{"c(i) = a", true},

		// Parts of one string: side by side, and overlapping.
		{"x(1:4) = x(5:8)", true},
		{"x(2:5) = x(1:4)", false},

		// A union's fields, laid over each other in part: one record's, and
		// two elements' (which the subscripts may make one).
		{"r%s1 = r%s2", false},
		{"ra(i)%s1 = ra(j)%s2", false},
		{"ra(i)%s1 = ra(j)%s1", false},

		// VOLATILE, and a record too long for pieces.
		{"v = a", false},
		{"a = v", false},
		{"big = big2", false},
	}

	for _, c := range cases {
		r := lowered90(t, movesModule(c.statement)...)["M.S"]
		run([]*ir.Routine{r}, []Pass{{"moves", Moves}})

		text := codeText(r)

		if got := strings.Contains(text, " in pieces"); got != c.pieces {
			t.Errorf("%s: in pieces %v, want %v:\n%s", c.statement, got, c.pieces, text)
		}
	}
}

// TestMovesCode checks the instructions of a move in pieces: quadwords,
// then a longword, a word, and a byte for what is left; an element's
// address computed once; and an entry mask that saves nothing, since no
// MOVC3 is left to change R2 to R5.
func TestMovesCode(t *testing.T) {
	text := macro90(t, movesModule("a = b", "odd = odd2", "c(i) = a")...)
	s := text[strings.Index(text, ".ENTRY\tM.S"):]

	for _, want := range []string{
		".ENTRY\tM.S,^M<>",
		"MOVQ\tM.B,M.S.A\n\tMOVQ\tM.B+8,M.S.A+8\n\tMOVL\tM.B+16,M.S.A+16\n",
		"MOVQ\tM.S.ODD2+16,M.S.ODD+16\n\tMOVL\tM.S.ODD2+24,M.S.ODD+24\n\tMOVW\tM.S.ODD2+28,M.S.ODD+28\n\tMOVB\tM.S.ODD2+30,M.S.ODD+30\n",
		",R0\n\tMOVQ\tM.S.A,(R0)\n\tMOVQ\tM.S.A+8,8(R0)\n\tMOVL\tM.S.A+16,16(R0)\n",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("no %q in:\n%s", want, s)
		}
	}

	if strings.Contains(s, "MOVC") {
		t.Errorf("a MOVC is left:\n%s", s)
	}
}
