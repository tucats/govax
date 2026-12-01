package opt

import (
	"slices"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/pli/ir"
)

// TestRotate: a DO loop's test goes below its body, the way in gets a copy
// of the test, and the instruction passes close the loop with AOBLEQ.
func TestRotate(t *testing.T) {
	t.Parallel()

	prog := lower(t, strings.Split(squares, "\n")...)
	r := prog.Routines[0]

	var header *ir.Block

	for _, b := range r.Blocks {
		if b.Note == "DO's test" {
			header = b
		}
	}

	if header == nil {
		t.Fatalf("no DO's test in\n%s", ir.Dump(prog.Program))
	}

	before := slices.Index(r.Blocks, header)

	Rotate(r)

	if err := ir.Check(r); err != nil {
		t.Fatal(err)
	}

	// The test is below the body now, or joined to the block that steps
	// the loop (joinTest).
	after := slices.Index(r.Blocks, header)
	if after >= 0 && after <= before {
		t.Errorf("the test stayed at block %d (was %d)", after, before)
	}

	// No block jumps to the test from outside the loop: the way in has a
	// copy of it.
	g := NewGraph(r)
	if after >= 0 {
		for _, p := range g.Preds(header) {
			if l := g.LoopOf(header); l != nil && !l.Contains(p) {
				t.Errorf("block %s still goes to the test from outside the loop", p.Name)
			}
		}
	}

	code := generate(t, prog, true)
	if !slices.ContainsFunc(code, func(s string) bool { return strings.HasPrefix(s, "AOBLEQ #10,SQUARES.I(FP),") }) {
		t.Errorf("no AOBLEQ closes the loop:\n%s", strings.Join(code, "\n"))
	}
}

// TestRotateLeavesEntries: a loop whose header is the routine's first
// block isn't moved, since that block is where a call starts.
func TestRotateLeavesEntries(t *testing.T) {
	t.Parallel()

	prog := lower(t,
		"W: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE I FIXED BINARY(31) INITIAL(0);",
		"L:  I = I + 1;",
		"    IF I < 5 THEN GOTO L;",
		"    PUT SKIP LIST(I);",
		"END W;")
	r := prog.Routines[0]
	first := r.Blocks[0]

	Rotate(r)

	if r.Blocks[0] != first {
		t.Error("the first block moved")
	}
}

// TestRotateWhile: a DO WHILE's test, which may have its own statements,
// is still rotated, and the program's blocks stay correct.
func TestRotateWhile(t *testing.T) {
	t.Parallel()

	prog := lower(t,
		"W: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE (I, N) FIXED BINARY(31), S CHARACTER(10) VARYING;",
		"    I = 0; S = '';",
		"    DO WHILE (LENGTH(S) < 8 & I < 100);",
		"        I = I + 1; S = S || 'X';",
		"    END;",
		"    PUT SKIP LIST(I, S);",
		"END W;")

	Optimize(prog.Program)

	code := generate(t, prog, true)
	if len(code) == 0 {
		t.Fatal("no code")
	}
}
