package opt

import (
	"slices"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/macgen"
	"github.com/tucats/govax/internal/pli/codegen"
	"github.com/tucats/govax/internal/pli/diag"
	"github.com/tucats/govax/internal/pli/ir"
	"github.com/tucats/govax/internal/pli/parse"
	"github.com/tucats/govax/internal/pli/prep"
	"github.com/tucats/govax/internal/pli/sema"
	"github.com/tucats/govax/internal/pli/source"
)

// compiled is a program lowered, with the source lines the code generator
// copies as comments.
type compiled struct {
	*ir.Program
	lines []*source.Line
}

// lower compiles the lines given as a file through lowering, failing the
// test if anything but a warning was reported.
func lower(t *testing.T, lines ...string) compiled {
	t.Helper()

	return lowerWith(t, false, lines...)
}

// lowerWith is lower, with lowering's /OPTIMIZE forms if optimizeLowering
// is set.
func lowerWith(t *testing.T, optimizeLowering bool, lines ...string) compiled {
	t.Helper()

	var messages diag.List

	pre := prep.Process([]*source.File{{Spec: "T.PLI", Lines: lines}}, prep.Options{}, &messages)
	prog := sema.Analyze(parse.Parse(pre.Tokens, &messages), &messages)

	if messages.Failed() {
		for _, m := range messages.Messages() {
			t.Errorf("%d:%d %s %s", m.Pos.Line, m.Pos.Column, m.Ident, m.Text)
		}

		t.FailNow()
	}

	lowered := ir.LowerWith(prog, ir.Options{Optimize: optimizeLowering})

	for _, r := range lowered.Routines {
		if err := ir.Check(r); err != nil {
			t.Fatalf("Check: %v\n%s", err, ir.Dump(lowered))
		}
	}

	return compiled{lowered, pre.Lines}
}

// generate is the MACRO code of a lowered program, with the instruction
// passes and the code generator's /OPTIMIZE forms when optimize is set:
// the instructions only, each as "OPCODE operands", and labels as
// "label:", without comments, storage maps, or data.
func generate(t *testing.T, prog compiled, optimize bool) []string {
	t.Helper()

	var (
		w    macgen.Writer
		opts codegen.Options
	)

	if optimize {
		opts = codegen.Options{Improve: Improve, Optimize: true}
	}

	codegen.Generate(&w, prog.Program, prog.lines, false, opts)

	var code []string

	inCode := false

	for _, line := range w.Lines() {
		fields := strings.Fields(strings.SplitN(line, ";", 2)[0])

		switch {
		case len(fields) == 0:
			continue
		case fields[0] == ".PSECT":
			inCode = strings.HasPrefix(fields[1], "$CODE")
		case !inCode:
			continue
		case strings.HasSuffix(fields[0], ":"):
			code = append(code, fields[0])
		default:
			code = append(code, strings.Join(fields, " "))
		}
	}

	return code
}

// optimizeCalls runs every pass on a program but the expansion of calls
// in line: for a test of the code a call and a called routine get
// (linkage, the registers around a call), whose small procedures Optimize
// would expand, leaving no call to look at.
func optimizeCalls(prog compiled) {
	run(prog.Program, Passes)
}

const squares = `SQUARES: PROCEDURE OPTIONS(MAIN);
    DECLARE (I, S) FIXED BINARY(31);
    S = 0;
    DO I = 1 TO 10;
        S = S + I * I;
    END;
    PUT SKIP LIST(S);
END SQUARES;`

// TestOptimizeChecksEachPass: a pass that breaks a routine is a panic
// naming the pass and the routine, not a wrong program.
func TestOptimizeChecksEachPass(t *testing.T) {
	t.Parallel()

	prog := lower(t, strings.Split(squares, "\n")...)

	breaker := Pass{"breaker", func(r *ir.Routine, _ *Storage) { r.Blocks[0].End = nil }}

	defer func() {
		got, _ := recover().(string)
		if !strings.Contains(got, "SQUARES") || !strings.Contains(got, "after breaker") {
			t.Errorf("panic = %q, want one naming SQUARES and the breaker pass", got)
		}
	}()

	run(prog.Program, []Pass{breaker})
	t.Error("a broken routine passed")
}

// TestImproveChecksEachPass: an instruction pass that leaves a branch to
// nowhere is a panic naming the pass.
func TestImproveChecksEachPass(t *testing.T) {
	t.Parallel()

	c := &macgen.Code{}
	c.AddLabel("L1", "", false)
	c.AddInstruction("BRB", "", []string{"L1"})

	breaker := CodePass{"breaker", func(c *macgen.Code) { c.Items = c.Items[1:] }}

	defer func() {
		got, _ := recover().(string)
		if !strings.Contains(got, "after breaker") {
			t.Errorf("panic = %q, want one naming the breaker pass", got)
		}
	}()

	improve(c, []CodePass{breaker})
	t.Error("a broken routine passed")
}

// TestOptimizeKeepsRoutinesCorrect: every pass, run on a program, leaves
// each routine correct, and the code it leads to has every label its
// branches name.
func TestOptimizeKeepsRoutinesCorrect(t *testing.T) {
	t.Parallel()

	prog := lower(t, strings.Split(squares, "\n")...)
	Optimize(prog.Program)

	if code := generate(t, prog, true); len(code) == 0 {
		t.Error("no code")
	}
}

// TestNames: the names are the passes', IR passes first, with the two
// steps that work on the whole program where Optimize runs them:
// "constant sets" and "inline", after flatten.
func TestNames(t *testing.T) {
	t.Parallel()

	var want []string

	for _, p := range Passes {
		want = append(want, p.Name)

		if p.Name == "flatten" {
			want = append(want, "constant sets", "inline")
		}
	}

	for _, p := range CodePasses {
		want = append(want, p.Name)
	}

	if names := Names(); !slices.Equal(names, want) {
		t.Errorf("Names() = %q, want %q", names, want)
	}
}
