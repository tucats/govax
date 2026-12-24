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
// a sum that lives across them all, take two registers, not nine.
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

	// The register of each variable's cell, and the registers in all.
	where := map[string]int{}
	registers := map[int]bool{}

	for _, cell := range routineNamed(t, prog, "T").Registers {
		if cell.Sym != nil {
			where[cell.Name] = cell.Register
			registers[cell.Register] = true
		}
	}

	for _, v := range append(names, "S") {
		if _, ok := where[v]; !ok {
			t.Errorf("cells %v: no %s", where, v)
		}
	}

	if len(registers) != 2 || where["I"] == where["S"] {
		t.Errorf("cells %v: want the loops' variables in one register and S in another", where)
	}
}

// TestRegistersEarnTheirSave: a register from R2 up is saved and restored
// on every call of the routine that uses it, two memory references, so a
// variable used twice in a routine with no loop isn't worth one. But R0
// and R1 are never saved: such a variable goes there if the statements it
// lives across leave one free, and F's entry mask stays empty. A
// function's value that is a variable is computed in R0, where it is
// returned: G's B, with no move at its end. G's loop has three values
// and needs a register for I * I besides, so two of the four are saved,
// where each of the three had one of its own to save.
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

	where := func(routine string) map[string]int {
		at := map[string]int{}
		for _, cell := range routineNamed(t, prog, routine).Registers {
			at[cell.Name] = cell.Register
		}

		return at
	}

	if f := where("T.F"); len(f) != 1 || f["B"] > 1 {
		t.Errorf("F's cells %v: want B alone, in R0 or R1", f)
	}

	if g := where("T.G"); len(g) != 3 || g["B"] != 0 {
		t.Errorf("G's cells %v: want B in R0, I, and the loop's limit", g)
	}

	code := generate(t, prog, true)
	text := strings.Join(code, "\n")

	if !strings.Contains(text, ".ENTRY T.F,^M<IV,DV>") {
		t.Errorf("F saves a register:\n%s", text)
	}

	at := strings.Index(text, ".ENTRY T.G,")
	if at < 0 {
		t.Fatalf("no G in\n%s", text)
	}

	if entry, _, _ := strings.Cut(text[at:], "\n"); strings.Count(entry, ",R") != 2 {
		t.Errorf("G's entry %q: want two registers saved", entry)
	}

	if strings.Contains(text[at:], "MOVL R") {
		t.Errorf("G moves a register: its value isn't computed where it is returned:\n%s", text[at:])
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

// TestRegistersScratch: variables in R0 to R5, the registers the code
// generator computes expressions in and that some instructions change by
// themselves. In T, the loop's variable and its limit are in two of R2 to
// R5, which the routine saves anyway (its MOVC3 changes them) and which
// nothing needs once the loop is done; M, which is wanted after the
// MOVC3, the CMPC3, and the call, is in none of R0 to R5. In U, B is in
// R0, which costs nothing and is where the function's value is returned:
// U touches no memory but its argument. And the code generator is told,
// for each statement, which of the registers hold variables (Held).
func TestRegistersScratch(t *testing.T) {
	t.Parallel()

	prog := lowerWith(t, true,
		"T: PROCEDURE(S, R, N) RETURNS(FIXED BINARY(31));",
		"    DECLARE (S, R) CHARACTER(100), (N, I, K, M) FIXED BINARY(31);",
		"    K = N * 2;",
		"    M = N + 7;",
		"    DO I = 1 TO N;",
		"        K = K + I * M;",
		"    END;",
		"    S = R;",
		"    IF S < R THEN K = K + M;",
		"    K = K + U(K);",
		"    RETURN(K + M);",
		"U: PROCEDURE(A) RETURNS(FIXED BINARY(31));",
		"    DECLARE (A, B) FIXED BINARY(31);",
		"    B = A * A;",
		"    IF B > 100 THEN B = B - 100;",
		"    RETURN(B);",
		"END U;",
		"END T;")
	Optimize(prog.Program)

	main := routineNamed(t, prog, "T")
	where := map[string]int{}

	for _, cell := range main.Registers {
		where[cell.Name] = cell.Register
	}

	if i, ok := where["I"]; !ok || i < 2 || i > 5 {
		t.Errorf("T's cells %v: want I in one of R2 to R5", where)
	}

	if m, ok := where["M"]; !ok || m < 6 {
		t.Errorf("T's cells %v: want M above R5, since it lives across a MOVC3 and a call", where)
	}

	// Some statement of the loop is told that I's register is taken.
	told := false

	for _, hold := range main.Held {
		if hold.Busy&(1<<where["I"]) != 0 {
			told = true
		}
	}

	if !told {
		t.Errorf("no statement of T has I's register, R%d, among those held: %v", where["I"], main.Held)
	}

	if u := routineNamed(t, prog, "T.U").Registers; len(u) != 1 || u[0].Name != "B" || u[0].Register != 0 {
		t.Errorf("U's cells: want B alone, in R0")
	}

	text := strings.Join(generate(t, prog, true), "\n")

	at := strings.Index(text, ".ENTRY T.U,")
	if at < 0 {
		t.Fatalf("no U in\n%s", text)
	}

	if u := text[at:]; !strings.Contains(u, ".ENTRY T.U,^M<IV,DV>") || strings.Contains(u, "(FP)") || strings.Contains(u, "MOVL") {
		t.Errorf("U saves a register, uses its frame, or moves its value:\n%s", u)
	}
}
