package opt

import (
	"strings"
	"testing"
)

// TestMoves: moves.go's examples. A structure copied to another variable
// goes by MOVQ and MOVL, so the routine saves no register; a constant
// assigned to a longer string is padded when compiling; and a copy
// between two parameters, which may be the same storage or overlap, stays
// a MOVC3.
func TestMoves(t *testing.T) {
	t.Parallel()

	prog := lowerWith(t, true,
		"T: PROCEDURE(A, B);",
		"    DECLARE 1 A, 2 X FLOAT BINARY(53), 2 Y FLOAT BINARY(53), 2 N FIXED BINARY(31);",
		"    DECLARE 1 B LIKE A, 1 V LIKE A;",
		"    DECLARE KEY CHARACTER(8) STATIC;",
		"    V.N = 0;",
		"    B = V;",
		"    KEY = 'SYM';",
		"END T;",
		"U: PROCEDURE(A, B);",
		"    DECLARE 1 A, 2 X FLOAT BINARY(53), 2 Y FLOAT BINARY(53), 2 N FIXED BINARY(31);",
		"    DECLARE 1 B LIKE A;",
		"    B = A;",
		"END U;")

	Optimize(prog.Program)
	code := generate(t, prog, true)
	text := strings.Join(code, "\n")

	at := strings.Index(text, ".ENTRY U,")
	if at < 0 {
		t.Fatalf("no U in\n%s", text)
	}

	first, second := text[:at], text[at:]

	if strings.Contains(first, "MOVC") || strings.Contains(first, "R2") {
		t.Errorf("T moves by a character instruction, or saves R2:\n%s", first)
	}

	if strings.Count(first, "MOVQ") < 3 {
		t.Errorf("T's 20 bytes and its padded constant aren't moved by quadwords:\n%s", first)
	}

	if !strings.Contains(second, "MOVC3 #20,") {
		t.Errorf("U's parameters, which may overlap, aren't copied by MOVC3:\n%s", second)
	}
}

// TestFloatLiterals: a floating zero is cleared and tested for without a
// constant in memory, and a constant with a short literal is written in
// its instruction.
func TestFloatLiterals(t *testing.T) {
	t.Parallel()

	prog := lowerWith(t, true,
		"T: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE (X, Y) FLOAT BINARY(53);",
		"    GET LIST(Y);",
		"    X = 0;",
		"    IF Y < 0 THEN X = Y * 2 + 0.5E0;",
		"    Y = X * 3.14E0;",
		"    PUT SKIP LIST(X, Y);",
		"END T;")

	Optimize(prog.Program)
	text := strings.Join(generate(t, prog, true), "\n")

	for _, want := range []string{"CLRQ T.X(FP)", "TSTD T.Y(FP)", "#2.0,", "#0.5,"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in\n%s", want, text)
		}
	}

	// 3.14 has no short literal: it stays a constant in memory.
	if strings.Contains(text, "#3.14") {
		t.Errorf("3.14 written as a literal:\n%s", text)
	}
}
