package opt

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/macgen"
	"github.com/tucats/govax/internal/pli/ir"
)

// TestFlatten: flatten.go's example. After the pass no statement is a
// When and no comparison carries statements of its own, in a program
// with ABS inside a test and a function called on the right of |, and
// the program's code, which the pass only describes differently, has the
// same instructions.
func TestFlatten(t *testing.T) {
	t.Parallel()

	source := []string{
		"T: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE (X, Y, LIMIT) FLOAT BINARY(53), (I, K) FIXED BINARY(31);",
		"    IF ABS(X) > LIMIT | F(Y) > 0 THEN I = 1;",
		"    K = MOD(I, 7) + MAX(I, K);",
		"    DO WHILE(ABS(Y) > 1 & I < 9); I = I + 1; Y = Y / 2; END;",
		"F:  PROCEDURE(A) RETURNS(FIXED BINARY(31));",
		"    DECLARE A FLOAT BINARY(53);",
		"    RETURN(1);",
		"END F;",
		"END T;",
	}

	before := lowerWith(t, true, source...)
	after := lowerWith(t, true, source...)

	nested := func(prog compiled) int {
		n := 0

		for _, r := range prog.Routines {
			for _, b := range r.Blocks {
				for _, st := range b.Stmts {
					if isWhen(st) {
						n++
					}
				}

				if branch, ok := b.End.(*ir.Branch); ok && hasBefore(branch.If) {
					n++
				}
			}
		}

		return n
	}

	if nested(before) == 0 {
		t.Fatal("the program lowers to no When and no comparison with statements: the test tests nothing")
	}

	run(after.Program, []Pass{{"flatten", Flatten}})

	if n := nested(after); n != 0 {
		t.Errorf("%d Whens or comparisons with statements are left:\n%s", n, ir.Dump(after.Program))
	}

	// The same instructions, in the same order, but for the labels'
	// numbers and the jumps to the next instruction, which the code
	// generator leaves out when a block follows the one before.
	plain := func(prog compiled) []string {
		var list []string

		for _, line := range generate(t, prog, false) {
			f := strings.Fields(line)
			if strings.HasSuffix(f[0], ":") || f[0] == "BRW" || f[0] == "SUBL2" {
				continue
			}

			if macgen.IsConditional(f[0]) {
				line = f[0]
			}

			list = append(list, line)
		}

		return list
	}

	a, b := plain(before), plain(after)
	if strings.Join(a, "\n") != strings.Join(b, "\n") {
		t.Errorf("flattening changed the instructions:\n%s\n\nfrom:\n%s", strings.Join(b, "\n"), strings.Join(a, "\n"))
	}
}

// TestForwardAcrossBlocks: what a store said is known in the blocks after
// it (forwardFacts). K's constant reaches the assignment after the IF,
// which both of its ways lead to; a constant only one way stores doesn't.
func TestForwardAcrossBlocks(t *testing.T) {
	t.Parallel()

	prog := lowerWith(t, true,
		"T: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE (I, J, K, M) FIXED BINARY(31);",
		"    GET LIST(I);",
		"    K = 5;",
		"    M = 1;",
		"    IF I > 0 THEN M = 2;",
		"    J = K + M;",
		"    PUT SKIP LIST(J);",
		"END T;")

	Optimize(prog.Program)
	text := strings.Join(generate(t, prog, true), "\n")

	if !strings.Contains(text, "#5,") {
		t.Errorf("K's 5 doesn't reach the sum:\n%s", text)
	}

	if strings.Contains(text, "ADDL3 #5,#") || strings.Contains(text, "MOVL #6,") || strings.Contains(text, "MOVL #7,") {
		t.Errorf("M, which the IF may change, was taken for a constant:\n%s", text)
	}
}
