package opt

import (
	"slices"
	"strings"
	"testing"
)

// TestRegisters: a loop's variables are register cells, and AOBLEQ closes
// the loop on one; a variable PUT LIST writes is a cell too, its home
// written before the PUT's calls; a variable an ON-unit writes out by PUT
// LIST, which reaches it only by its address, stays in memory.
func TestRegisters(t *testing.T) {
	t.Parallel()

	prog := lowerWith(t, true,
		"T: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE (I, S, DONE) FIXED BINARY(31);",
		"    ON FINISH PUT SKIP LIST(DONE);",
		"    S = 0; DONE = 0;",
		"    DO I = 1 TO 10;",
		"        S = S + I;",
		"        DONE = DONE + 1;",
		"    END;",
		"    PUT SKIP LIST(S);",
		"END T;")

	Optimize(prog.Program)

	r := routineNamed(t, prog, "T")
	cells := cellsOf(r)

	if !slices.Contains(cells, "I") || !slices.Contains(cells, "S") || slices.Contains(cells, "DONE") {
		t.Errorf("cells %v: want I and S, and not DONE, which the ON-unit writes out", cells)
	}

	code := generate(t, prog, true)
	text := strings.Join(code, "\n")

	if !slices.ContainsFunc(code, func(s string) bool { return strings.HasPrefix(s, "AOBLEQ #10,R") }) {
		t.Errorf("no AOBLEQ on a register:\n%s", text)
	}

	if !slices.ContainsFunc(code, func(s string) bool { return strings.HasPrefix(s, "MOVL R") && strings.HasSuffix(s, ",T.S(FP)") }) {
		t.Errorf("S's home isn't written before the PUT:\n%s", text)
	}
}

// TestRegistersShared: variables whose lives don't overlap share a
// register. Eight loops in a row, each with a DO variable of its own, and
// a sum that lives across them all, take two registers, not nine: the
// routine saves and restores only those (its entry mask).
func TestRegistersShared(t *testing.T) {
	t.Parallel()

	lines := []string{
		"T: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE (I, J, K, L, M, N, O, P, S, A(10)) FIXED BINARY(31);",
		"    GET LIST(S);",
	}

	names := []string{"I", "J", "K", "L", "M", "N", "O", "P"}
	for n, v := range names {
		lines = append(lines, "    DO "+v+" = 1 TO 10; S = S + A("+v+") * "+string(rune('2'+n))+"; END;")
	}

	prog := lowerWith(t, true, append(lines, "    PUT LIST(S);", "END T;")...)
	Optimize(prog.Program)

	cells := cellsOf(routineNamed(t, prog, "T"))
	for _, v := range append(names, "S") {
		if !slices.Contains(cells, v) {
			t.Errorf("cells %v: no %s", cells, v)
		}
	}

	code := generate(t, prog, true)

	if entry := code[0]; !strings.Contains(entry, "R6,R7>") || strings.Contains(entry, "R8") {
		t.Errorf("the entry mask %q: want R6 and R7 the only cells' registers", entry)
	}
}

// TestRegistersEarnTheirSave: a register from R6 up is saved and restored
// on every call of the routine that uses it, two memory references. A
// variable used twice in a routine with no loop saves no more than that
// in a register, and stays in memory; the same variable in a loop gets
// one.
func TestRegistersEarnTheirSave(t *testing.T) {
	t.Parallel()

	prog := lowerWith(t, true,
		"T: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE (X, Y) FIXED BINARY(31);",
		"    GET LIST(X);",
		"    Y = F(X) + G(X);",
		"    PUT LIST(Y);",
		"F: PROCEDURE(A) RETURNS(FIXED BINARY(31));",
		"    DECLARE (A, B) FIXED BINARY(31);",
		"    B = A + 1;",
		"    RETURN(B * 2);",
		"END F;",
		"G: PROCEDURE(A) RETURNS(FIXED BINARY(31));",
		"    DECLARE (A, B, I) FIXED BINARY(31);",
		"    B = 0;",
		"    DO I = 1 TO A; B = B + I * I; END;",
		"    RETURN(B);",
		"END G;",
		"END T;")
	Optimize(prog.Program)

	if cells := cellsOf(routineNamed(t, prog, "T.F")); len(cells) != 0 {
		t.Errorf("F's cells %v: want none, B being used twice", cells)
	}

	if cells := cellsOf(routineNamed(t, prog, "T.G")); !slices.Contains(cells, "B") || !slices.Contains(cells, "I") {
		t.Errorf("G's cells %v: want B and I, used in its loop", cells)
	}
}

// TestRegistersForTheDebugger: compiled with /DEBUG's symbols, each
// variable the program declares has one register for the whole routine,
// which the debugger's table can name, and no other variable is given it,
// even one whose life starts after the first's last use: the debugger may
// ask for a variable at any statement. Without /DEBUG the same eight loop
// variables share a register (TestRegistersShared).
func TestRegistersForTheDebugger(t *testing.T) {
	t.Parallel()

	lines := []string{
		"T: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE (I, J, K, S, A(10)) FIXED BINARY(31);",
		"    GET LIST(S);",
		"    DO I = 1 TO 10; S = S + A(I); END;",
		"    DO J = 1 TO 10; S = S + A(J) * 2; END;",
		"    DO K = 1 TO 10; S = S + A(K) * 3; END;",
		"    DO I = 1 TO 10; S = S + A(I) * 4; END;",
		"    PUT LIST(S);",
		"END T;",
	}

	prog := lowerWith(t, true, lines...)
	prog.DebugSymbols = true
	Optimize(prog.Program)

	registers := map[int]string{}

	for _, cell := range routineNamed(t, prog, "T").Registers {
		if cell.Sym == nil {
			continue
		}

		if cell.Partial {
			t.Errorf("%s's cell in R%d holds it only in places", cell.Name, cell.Register)
		}

		if other, taken := registers[cell.Register]; taken {
			t.Errorf("%s and %s are both in R%d", other, cell.Name, cell.Register)
		}

		registers[cell.Register] = cell.Name
	}

	if len(registers) != 4 {
		t.Errorf("the variables' registers %v: want one each for I, J, K, and S", registers)
	}
}
