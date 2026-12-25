package codegen

import (
	"errors"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/asm"
	"github.com/tucats/govax/internal/macgen"
	"github.com/tucats/govax/internal/pli/diag"
	"github.com/tucats/govax/internal/pli/ir"
	"github.com/tucats/govax/internal/pli/parse"
	"github.com/tucats/govax/internal/pli/prep"
	"github.com/tucats/govax/internal/pli/sema"
	"github.com/tucats/govax/internal/pli/source"
)

// update rewrites the golden files from what the code generator writes:
// go test ./internal/pli/codegen -update. Review the diff before committing.
var update = flag.Bool("update", false, "rewrite the golden .mar files")

// generateLines compiles a file of the lines given through every pass and
// returns the MACRO file's lines (without the driver's header), failing the
// test if anything but a warning was reported.
func generateLines(t *testing.T, lines ...string) []string {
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

	lowered := ir.Lower(prog)

	for _, r := range lowered.Routines {
		if err := ir.Check(r); err != nil {
			t.Fatalf("Check: %v\n%s", err, ir.Dump(lowered))
		}
	}

	var w macgen.Writer

	w.Statement("", ".TITLE", "T", "")
	Generate(&w, lowered, pre.Lines, false, Options{})

	return w.Lines()
}

// assemble assembles a MACRO file with govax's own MACRO and its system
// macros, and fails the test if MACRO says anything at all: every .MAR file
// the compiler writes must assemble without a message (Decision 3).
func assemble(t *testing.T, lines []string) {
	t.Helper()

	lib, err := asm.SystemMacros()
	if err != nil {
		t.Fatal(err)
	}

	a := asm.New(false)
	a.SetDialect(asm.DialectMACRO)
	a.SetMacroLibraries(lib)

	if _, err := a.Assemble(strings.Join(lines, "\n") + "\n"); err != nil {
		var list *asm.Errors
		if errors.As(err, &list) {
			err = errors.Join(list.List...)
		}

		t.Fatalf("the MACRO file doesn't assemble: %v", err)
	}

	if w := a.Warnings(); len(w) > 0 {
		t.Errorf("MACRO warns: %v", errors.Join(w...))
	}

	if m := a.Messages(); len(m) > 0 {
		t.Errorf("MACRO says: %s", strings.Join(m, "\n"))
	}

	if _, err := a.Object(asm.ObjectOptions{}); err != nil {
		t.Errorf("no object module: %v", err)
	}
}

// TestGolden compiles each testdata/*.pli, compares the MACRO file with
// its .mar file, and assembles it.
func TestGolden(t *testing.T) {
	t.Parallel()

	sources, err := filepath.Glob("testdata/*.pli")
	if err != nil || len(sources) == 0 {
		t.Fatalf("no test sources: %v", err)
	}

	for _, src := range sources {
		t.Run(filepath.Base(src), func(t *testing.T) {
			t.Parallel()

			data, err := os.ReadFile(src)
			if err != nil {
				t.Fatal(err)
			}

			lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
			out := generateLines(t, lines...)
			got := strings.Join(out, "\n") + "\n"
			want := strings.TrimSuffix(src, ".pli") + ".mar"

			assemble(t, out)

			if *update {
				if err := os.WriteFile(want, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}

				return
			}

			data, err = os.ReadFile(want)
			if err != nil {
				t.Fatalf("%v (run with -update to create it)", err)
			}

			if got != string(data) {
				t.Errorf("%s differs from its golden file:\n%s", src, got)
			}
		})
	}
}

// deepSum is a sum of 2^levels products I*J, as a balanced tree: an
// expression needing levels+1 registers.
func deepSum(levels int) string {
	if levels == 0 {
		return "I*J"
	}

	return "(" + deepSum(levels-1) + "+" + deepSum(levels-1) + ")"
}

// TestSpills checks that an expression needing more registers than R0 to
// R5 has parts computed into spill slots in the frame, which the storage
// map lists and the frame covers, and that one needing six has none.
// internal/console's TestPLICodeRuns runs such an expression.
func TestSpills(t *testing.T) {
	t.Parallel()

	program := func(levels int) []string {
		return []string{
			"DEEP: PROCEDURE OPTIONS(MAIN);",
			"    DECLARE (I, J, K) FIXED BINARY(31);",
			"    K = " + deepSum(levels) + ";",
			"END DEEP;",
		}
	}

	out := generateLines(t, program(6)...)
	assemble(t, out)

	text := strings.Join(out, "\n")
	for _, want := range []string{"DEEP.$X1 = -20", "SUBL2\t#20,SP", "R5"} {
		if !strings.Contains(text, want) {
			t.Errorf("seven registers' need: no %q in\n%s", want, text)
		}
	}

	out = generateLines(t, program(5)...)
	assemble(t, out)

	if text := strings.Join(out, "\n"); strings.Contains(text, "$X1") || !strings.Contains(text, "R5") {
		t.Errorf("six registers' need: a spill, or R5 unused:\n%s", text)
	}
}

// TestDollarNames checks that a PL/I variable named like one of the
// compiler's temporaries ($T1) gets a symbol of its own.
func TestDollarNames(t *testing.T) {
	t.Parallel()

	out := generateLines(t,
		"D: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE ($T1, I) FIXED BINARY(31);",
		"    PUT LIST(I + 1, $T1);",
		"END D;",
	)
	assemble(t, out)

	text := strings.Join(out, "\n")
	for _, want := range []string{"D.$$T1 = -8", "D.$T1 = "} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in\n%s", want, text)
		}
	}
}

// TestEmptySwitch checks that a Switch with no targets is a branch to its
// default and no CASEL, whose limit of -1 would be read unsigned. Nothing
// the IR makes now has none, so the test empties a label array's.
func TestEmptySwitch(t *testing.T) {
	t.Parallel()

	var messages diag.List

	lines := []string{
		"S: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE I FIXED BINARY(31);",
		"    I = 2;",
		"    GOTO L(I);",
		"L(1): I = 3;",
		"L(2): I = 4;",
		"END S;",
	}
	pre := prep.Process([]*source.File{{Spec: "T.PLI", Lines: lines}}, prep.Options{}, &messages)
	prog := sema.Analyze(parse.Parse(pre.Tokens, &messages), &messages)

	if messages.Failed() {
		t.Fatalf("%v", messages.Messages())
	}

	lowered := ir.Lower(prog)
	emptied := 0

	for _, r := range lowered.Routines {
		for _, b := range r.Blocks {
			if s, ok := b.End.(*ir.Switch); ok {
				s.Targets = nil
				emptied++
			}
		}
	}

	if emptied == 0 {
		t.Fatalf("no Switch in\n%s", ir.Dump(lowered))
	}

	var w macgen.Writer

	w.Statement("", ".TITLE", "T", "")
	Generate(&w, lowered, pre.Lines, false, Options{})
	assemble(t, w.Lines())

	if text := strings.Join(w.Lines(), "\n"); strings.Contains(text, "CASEL") || !strings.Contains(text, "BRW") {
		t.Errorf("an empty Switch: a CASEL, or no BRW, in\n%s", text)
	}
}

// TestFarBranches checks that a routine longer than a BRW reaches (32,767
// bytes) assembles: the jump from the end of its long loop back to the
// start, and the one past its long IF, are JMPs (macgen.Far), and a
// routine that isn't that long has none.
func TestFarBranches(t *testing.T) {
	t.Parallel()

	program := func(statements int) []string {
		lines := []string{
			"FAR: PROCEDURE OPTIONS(MAIN);",
			"    DECLARE (I, J, K) FIXED BINARY(31), A(10) FIXED BINARY(31);",
			"    DO I = 1 TO 3;",
			"    IF J > K THEN DO;",
		}

		for range statements {
			lines = append(lines, "        A(I) = A(J) + A(K) * (I + J);")
		}

		return append(lines, "    END;", "    END;", "END FAR;")
	}

	out := generateLines(t, program(2500)...)
	assemble(t, out)

	if text := strings.Join(out, "\n"); !strings.Contains(text, "JMP\tL^") {
		t.Error("no JMP in a routine longer than a BRW reaches")
	}

	out = generateLines(t, program(25)...)
	assemble(t, out)

	if text := strings.Join(out, "\n"); strings.Contains(text, "JMP") {
		t.Errorf("a JMP in a short routine:\n%s", text)
	}
}

// TestFarTable checks that a GOTO to a label array's element assembles
// when an element's statement is farther from the CASEL's table than a
// word's distance: the table's entry is a JMP beside the table
// (macgen.Far's "A CASEL's table"), under a local label.
func TestFarTable(t *testing.T) {
	t.Parallel()

	lines := []string{
		"FAR: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE (I, J, K) FIXED BINARY(31), A(10) FIXED BINARY(31);",
		"    GOTO STEP(I);",
		"STEP(1):",
	}

	for range 2500 {
		lines = append(lines, "    A(I) = A(J) + A(K) * (I + J);")
	}

	out := generateLines(t, append(lines, "STEP(2):", "    A(1) = 2;", "STEP(3):", "    A(1) = 3;", "END FAR;")...)
	assemble(t, out)

	text := strings.Join(out, "\n")

	if !strings.Contains(text, "30000$:") || !strings.Contains(text, "30001$:") || strings.Contains(text, "30002$:") {
		t.Error("not two JMPs beside the table, for the two elements past the long statements")
	}
}

// TestLabelRegisters checks that a statement that assigns a LABEL value,
// or goes to one, gives back the register it reached the value through:
// each used to keep it for the rest of the routine, so the seventh such
// statement of a procedure found none left of R0 to R5, and the compiler
// stopped ("out of registers").
func TestLabelRegisters(t *testing.T) {
	t.Parallel()

	lines := []string{
		"T: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE (L1, L2, L3, L4, L5, L6, L7) LABEL, I FIXED BINARY(31);",
	}

	for _, v := range []string{"L1", "L2", "L3", "L4", "L5", "L6", "L7"} {
		lines = append(lines, "    "+v+" = TOP;", "    IF I = 0 THEN GOTO "+v+";")
	}

	out := generateLines(t, append(lines, "TOP:", "    I = 2;", "END T;")...)
	assemble(t, out)

	// Every statement starts with R0 free.
	if text := strings.Join(out, "\n"); strings.Contains(text, "R1") {
		t.Errorf("a register past R0 used:\n%s", text)
	}
}
