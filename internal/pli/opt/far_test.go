package opt

import (
	"errors"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/asm"
	"github.com/tucats/govax/internal/macgen"
	"github.com/tucats/govax/internal/pli/codegen"
)

// TestFarBranchesOptimized checks that under /OPTIMIZE too a routine
// longer than a BRW reaches (32,767 bytes) assembles: macgen.Far makes its
// long jumps JMPs before the branch pass chooses short forms, which must
// leave them alone. (codegen's TestFarBranches is the same without
// /OPTIMIZE.)
func TestFarBranchesOptimized(t *testing.T) {
	t.Parallel()

	lines := []string{
		"FAR: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE (I, J, K) FIXED BINARY(31), (A, B)(10) FIXED BINARY(31);",
		"    GET LIST(J, K);",
		"    DO I = 1 TO 3;",
		"    IF J > K THEN DO;",
	}

	// Statements that no pass can merge: each stores to memory another
	// reads.
	for n := range 2000 {
		lines = append(lines, "        A(MOD(J + "+[]string{"1", "2", "3", "4", "5"}[n%5]+", 10) + 1) = B(K) + A(I) * J; B(K) = A(J) - K;")
	}

	lines = append(lines, "    END;", "    END;", "    PUT LIST(A(1));", "END FAR;")

	prog := lowerWith(t, true, lines...)
	Optimize(prog.Program)

	var w macgen.Writer

	w.Statement("", ".TITLE", "T", "")
	codegen.Generate(&w, prog.Program, prog.lines, false, codegen.Options{Improve: Improve, Optimize: true})

	text := strings.Join(w.Lines(), "\n") + "\n"
	if !strings.Contains(text, "JMP\tL^") {
		t.Fatal("no JMP in a routine longer than a BRW reaches")
	}

	lib, err := asm.SystemMacros()
	if err != nil {
		t.Fatal(err)
	}

	a := asm.New(false)
	a.SetDialect(asm.DialectMACRO)
	a.SetMacroLibraries(lib)

	if _, err := a.Assemble(text); err != nil {
		var list *asm.Errors
		if errors.As(err, &list) {
			err = errors.Join(list.List...)
		}

		t.Fatalf("the MACRO file doesn't assemble: %v", err)
	}
}

// TestFarTableOptimized checks that under /OPTIMIZE a GOTO to a label
// array's element assembles when an element's statement is farther from
// the CASEL's table than a word's distance (macgen.Far's "A CASEL's
// table"): the table's far entries go through JMPs beside it, with a
// branch around them where the code generator laid the default's code
// right after the table. (codegen's TestFarTable is the same without
// /OPTIMIZE.)
func TestFarTableOptimized(t *testing.T) {
	t.Parallel()

	lines := []string{
		"FAR: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE (I, J, K, N) FIXED BINARY(31), (A, B)(10) FIXED BINARY(31);",
		"    GET LIST(I, J, K, N);",
		"    GOTO STEP(N);",
		"STEP(1):",
	}

	for n := range 3000 {
		lines = append(lines, "    A(MOD(J + "+[]string{"1", "2", "3", "4", "5"}[n%5]+", 10) + 1) = B(K) + A(I) * J; B(K) = A(J) - K;")
	}

	lines = append(lines, "STEP(2):", "    A(1) = 2;", "STEP(3):", "    A(1) = 3;", "    PUT LIST(A(1));", "END FAR;")

	prog := lowerWith(t, true, lines...)
	Optimize(prog.Program)

	var w macgen.Writer

	w.Statement("", ".TITLE", "T", "")
	codegen.Generate(&w, prog.Program, prog.lines, false, codegen.Options{Improve: Improve, Optimize: true})

	text := strings.Join(w.Lines(), "\n") + "\n"
	if !strings.Contains(text, "30000$:") {
		t.Fatal("no JMP beside the table of a GOTO whose elements are far")
	}

	lib, err := asm.SystemMacros()
	if err != nil {
		t.Fatal(err)
	}

	a := asm.New(false)
	a.SetDialect(asm.DialectMACRO)
	a.SetMacroLibraries(lib)

	if _, err := a.Assemble(text); err != nil {
		var list *asm.Errors
		if errors.As(err, &list) {
			err = errors.Join(list.List...)
		}

		t.Fatalf("the MACRO file doesn't assemble: %v", err)
	}
}
