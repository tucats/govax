package opt

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/macgen"
)

// code makes a routine's instruction list of lines as MACRO writes them:
// "LABEL:", ";" for a source line's comment, or an opcode and its
// operands.
func code(lines ...string) *macgen.Code {
	c := &macgen.Code{Variables: map[string]*macgen.Variable{
		"T.I(FP)": {Overlap: macgen.InStorage, Region: "frame", Offset: -4, Size: 4},
		"T.J(FP)": {Overlap: macgen.InStorage, Region: "frame", Offset: -8, Size: 4},
	}}

	for _, line := range lines {
		switch {
		case strings.HasSuffix(line, ":"):
			c.AddLabel(strings.TrimSuffix(line, ":"), "", false)
		case strings.HasPrefix(line, ";"):
			c.AddText([]string{line})
		default:
			op, operands, _ := strings.Cut(line, " ")
			c.AddInstruction(op, "", strings.Split(operands, ","))
		}
	}

	return c
}

// text is an instruction list as code's lines.
func text(c *macgen.Code) string {
	var out []string

	for _, it := range c.Items {
		switch it.Kind {
		case macgen.Label:
			out = append(out, it.Name+":")
		case macgen.Text:
			out = append(out, it.Lines...)
		default:
			out = append(out, it.Opcode+" "+strings.Join(it.Operands, ","))
		}
	}

	return strings.Join(out, "\n")
}

// TestTests: each of tests.go's rules, where it applies and where its
// conditions keep it from applying.
func TestTests(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		what     string
		in, want []string
	}{
		{"a test of a result just computed goes",
			[]string{"SUBL3 R0,T.I(FP),R7", "TSTL R7", "BLSS L", "L:"},
			[]string{"SUBL3 R0,T.I(FP),R7", "BLSS L", "L:"}},
		{"and a second one, after a branch",
			[]string{"SUBL3 R0,R1,R7", "TSTL R7", "BLSS L", "TSTL R7", "BGTR L", "L:"},
			[]string{"SUBL3 R0,R1,R7", "BLSS L", "BGTR L", "L:"}},
		{"a test of a move's source goes (ABS)",
			[]string{"MOVG @4(AP),R2", "TSTG @4(AP)", "BGEQ L", "MNEGG R2,R2", "L:"},
			[]string{"MOVG @4(AP),R2", "BGEQ L", "MNEGG R2,R2", "L:"}},
		{"but not if the move changed the register the source is reached by",
			[]string{"MOVL (R0),R0", "TSTL (R0)", "BEQL L", "L:"},
			[]string{"MOVL (R0),R0", "TSTL (R0)", "BEQL L", "L:"}},
		{"nor a test of another type's value",
			[]string{"MOVW T.I(FP),R0", "TSTL R0", "BEQL L", "L:"},
			[]string{"MOVW T.I(FP),R0", "TSTL R0", "BEQL L", "L:"}},
		{"nor where a label lets another path in",
			[]string{"ADDL2 R0,R7", "M:", "TSTL R7", "BEQL M"},
			[]string{"ADDL2 R0,R7", "M:", "TSTL R7", "BEQL M"}},
		{"nor before an unsigned branch, which reads the carry",
			[]string{"ADDL2 R0,R7", "TSTL R7", "BGTRU L", "L:"},
			[]string{"ADDL2 R0,R7", "TSTL R7", "BGTRU L", "L:"}},
		{"nor where the branch's target reads the carry",
			[]string{"ADDL2 R0,R7", "TSTL R7", "BEQL L", "CLRL R0", "L:", "BLSSU M", "M:"},
			[]string{"ADDL2 R0,R7", "TSTL R7", "BEQL L", "CLRL R0", "L:", "BLSSU M", "M:"}},
		{"storage an AST could change is read once only within a statement",
			[]string{"MOVL @4(AP),R0", ";   12      IF X = 0", "TSTL @4(AP)", "BEQL L", "L:"},
			[]string{"MOVL @4(AP),R0", ";   12      IF X = 0", "TSTL @4(AP)", "BEQL L", "L:"}},
		{"a frame variable needs no such care",
			[]string{"MOVL T.I(FP),R0", ";   12      IF I = 0", "TSTL T.I(FP)", "BEQL L", "L:"},
			[]string{"MOVL T.I(FP),R0", ";   12      IF I = 0", "BEQL L", "L:"}},
		{"a step of -1 is DECL, which closes a loop with its branch",
			[]string{"L:", "ADDL2 #-1,R6", "TSTL R6", "BGEQ L"},
			[]string{"L:", "DECL R6", "BGEQ L"}},
		{"a register's low bit is branched on by BLBS and BLBC",
			[]string{"BBS #0,R6,L", "BBC #0,T.I(FP),L", "L:"},
			[]string{"BLBS R6,L", "BBC #0,T.I(FP),L", "L:"}},
		{"a register moved to itself goes, unless a branch reads what it set",
			[]string{"MOVL R6,R6", "CLRL R0", "MOVL R7,R7", "BEQL L", "L:"},
			[]string{"CLRL R0", "MOVL R7,R7", "BEQL L", "L:"}},
		{"two zeros pushed are one quadword cleared",
			[]string{"PUSHL #0", "PUSHL #0", "PUSHL #0", "PUSHL #1"},
			[]string{"CLRQ -(SP)", "PUSHL #0", "PUSHL #1"}},
	} {
		list := code(c.in...)
		Tests(list)

		if got, want := text(list), strings.Join(c.want, "\n"); got != want {
			t.Errorf("%s:\n%s\nwant:\n%s", c.what, got, want)
		}
	}
}
