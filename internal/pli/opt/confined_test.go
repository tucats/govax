package opt

import (
	"slices"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/pli/ir"
)

// confinedProgram has one variable of MAIN's for each thing a procedure
// can do with an address it is given. Each is passed to the procedure
// named after what it does.
const confinedProgram = `T: PROCEDURE OPTIONS(MAIN);
    DECLARE (READ, WRITTEN, ON_READ, ON_WRITTEN, PRINTED, GOT) FIXED BINARY(31);
    DECLARE (KEPT, ADDED, OUT, NESTED, LOOPED, BOTH) FIXED BINARY(31);
    DECLARE KEEP POINTER STATIC, ELSEWHERE ENTRY(FIXED BINARY(31));
    DECLARE N FIXED BINARY(31) STATIC;
    READ = 1; WRITTEN = 2; ON_READ = 3; ON_WRITTEN = 4; PRINTED = 5; GOT = 6;
    KEPT = 7; ADDED = 8; OUT = 9; NESTED = 10; LOOPED = 11; BOTH = 12;
    CALL READS(READ); CALL WRITES(WRITTEN);
    CALL PASSES_TO_READS(ON_READ); CALL PASSES_TO_WRITES(ON_WRITTEN);
    CALL PRINTS(PRINTED); CALL GETS(GOT);
    CALL KEEPS(KEPT); CALL ADDS(ADDED); CALL PASSES_OUT(OUT);
    CALL HAS_NESTED(NESTED); CALL LOOPS(LOOPED);
    CALL READS(BOTH); CALL WRITES(BOTH);
    PUT SKIP LIST(N);

READS: PROCEDURE(X);
    DECLARE X FIXED BINARY(31);
    N = N + X;
END READS;
WRITES: PROCEDURE(X);
    DECLARE X FIXED BINARY(31);
    X = X + N;
END WRITES;
PASSES_TO_READS: PROCEDURE(X);
    DECLARE X FIXED BINARY(31);
    CALL READS(X);
END PASSES_TO_READS;
PASSES_TO_WRITES: PROCEDURE(X);
    DECLARE X FIXED BINARY(31);
    CALL PASSES_TO_READS(X);
    CALL WRITES(X);
END PASSES_TO_WRITES;
PRINTS: PROCEDURE(X);
    DECLARE X FIXED BINARY(31);
    PUT SKIP LIST(X);
END PRINTS;
GETS: PROCEDURE(X);
    DECLARE X FIXED BINARY(31);
    GET LIST(X);
END GETS;
KEEPS: PROCEDURE(X);
    DECLARE X FIXED BINARY(31);
    KEEP = ADDR(X);
END KEEPS;
ADDS: PROCEDURE(X);
    DECLARE X FIXED BINARY(31), P POINTER, B FIXED BINARY(31) BASED(P);
    P = ADDR(X);
    N = N + P->B;
END ADDS;
PASSES_OUT: PROCEDURE(X);
    DECLARE X FIXED BINARY(31);
    CALL ELSEWHERE(X);
END PASSES_OUT;
HAS_NESTED: PROCEDURE(X);
    DECLARE X FIXED BINARY(31);
    CALL INNER;
INNER: PROCEDURE;
    N = N + X;
END INNER;
END HAS_NESTED;
LOOPS: PROCEDURE(X);
    DECLARE X FIXED BINARY(31);
    IF N < 100 THEN DO; N = N + X; CALL LOOPS(X); END;
END LOOPS;
END T;`

// TestConfined: confined.go's rules, one variable for each. A variable
// is confined to a procedure that only loads and stores through its
// parameter, passes it on to one that does, or gives it to PLIGRTL; as
// read or as written by what the procedure, or any it passes the address
// to, does. One whose address a procedure keeps, computes with, passes
// to a routine the compilation doesn't have, or lets a nested procedure
// read, is taken. The answers are the same before and after the linkage
// pass moves the parameters to the argument list.
func TestConfined(t *testing.T) {
	t.Parallel()

	want := map[string]confinement{
		"READ":       confinedRead,
		"WRITTEN":    confinedWrite,
		"ON_READ":    confinedRead,
		"ON_WRITTEN": confinedWrite,
		"PRINTED":    confinedRead,
		"GOT":        confinedWrite,
		"KEPT":       unconfined,
		"ADDED":      unconfined,
		"OUT":        unconfined,
		"NESTED":     unconfined,
		"LOOPED":     confinedRead,
		"BOTH":       confinedWrite,
	}

	check := func(t *testing.T, prog compiled) {
		t.Helper()

		sum := Summarize(prog.Program)
		main := routineNamed(t, prog, "T")

		for name, level := range want {
			slot := slotNamed(t, main, name)

			got := unconfined

			switch {
			case sum.taken[slot]:
			case sum.givenWritten(slot):
				got = confinedWrite
			case sum.given(slot):
				got = confinedRead
			}

			if got != level {
				t.Errorf("%s: confinement %d, want %d", name, got, level)
			}

			if (level == unconfined) != sum.taken[slot] {
				t.Errorf("%s: taken %v", name, sum.taken[slot])
			}
		}

		if t.Failed() {
			t.Log("\n" + ir.Dump(prog.Program))
		}
	}

	t.Run("as lowered", func(t *testing.T) {
		t.Parallel()

		check(t, lowerWith(t, true, strings.Split(confinedProgram, "\n")...))
	})

	t.Run("after linkage", func(t *testing.T) {
		t.Parallel()

		prog := lowerWith(t, true, strings.Split(confinedProgram, "\n")...)

		// Without Inline, which would leave no call to ask about.
		for i, p := range Passes {
			if p.Name == "moves" {
				run(prog.Program, Passes[:i])

				break
			}
		}

		check(t, prog)
	})
}

// TestConfinedInRegisters: confined.go's example, with a loop inside the
// loop so that the register is plainly worth its save. TOTAL, passed by
// reference to a procedure that isn't expanded in line, is in a register
// in the loops; its frame slot is written before the call and read back
// after it.
func TestConfinedInRegisters(t *testing.T) {
	t.Parallel()

	prog := lowerWith(t, true,
		"T: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE (I, J, N, TOTAL, LIMIT) FIXED BINARY(31);",
		"    GET LIST(N, LIMIT);",
		"    TOTAL = 0;",
		"    DO I = 1 TO N;",
		"        DO J = 1 TO 100;",
		"            TOTAL = TOTAL + J;",
		"        END;",
		"        IF TOTAL > LIMIT THEN CALL TRIM(TOTAL);",
		"    END;",
		"    PUT SKIP LIST(TOTAL);",
		"TRIM: PROCEDURE(X);",
		"    DECLARE X FIXED BINARY(31);",
		"    X = X / 2;",
		"    IF X > 1000 THEN CALL TRIM(X);",
		"END TRIM;",
		"END T;")

	optimizeCalls(prog)

	main := routineNamed(t, prog, "T")
	if cells := cellsOf(main); !slices.Contains(cells, "TOTAL") {
		t.Fatalf("TOTAL has no register: the cells are %v\n%s", cells, ir.Dump(prog.Program))
	}

	code := generate(t, prog, true)

	call := slices.IndexFunc(code, func(line string) bool { return strings.Contains(line, "T.TRIM") && strings.HasPrefix(line, "CALLS") })
	if call < 2 {
		t.Fatalf("no call of TRIM in\n%s", strings.Join(code, "\n"))
	}

	// MOVL Rn,T.TOTAL(FP), the address pushed, the call, and MOVL
	// T.TOTAL(FP),Rn.
	before, after := code[call-2], code[call+1]

	if !strings.HasPrefix(before, "MOVL R") || !strings.HasSuffix(before, ",T.TOTAL(FP)") {
		t.Errorf("before the call: %s, want TOTAL's register stored in its frame slot", before)
	}

	if !strings.HasPrefix(after, "MOVL T.TOTAL(FP),R") {
		t.Errorf("after the call: %s, want TOTAL's register loaded from its frame slot", after)
	}

	// The sum itself is in the register.
	if !slices.ContainsFunc(code, func(line string) bool { return strings.HasPrefix(line, "ADDL2 R") && strings.Contains(line, ",R") }) {
		t.Errorf("TOTAL = TOTAL + I isn't an addition of registers")
	}

	if t.Failed() {
		t.Log("\n" + strings.Join(code, "\n"))
	}
}

// TestKeepBit: a bit array's subscript that carrying a constant forward
// puts outside the array (a mistake in the program, which /CHECK reports
// when it runs) stays a position worked out when the program runs: a
// constant position outside its variable is one ir.Check refuses, and
// Optimize would panic. One inside the array becomes the constant.
// (rewrite.go's keepBit; found when confined slots let I, passed to a
// procedure, be carried forward.)
func TestKeepBit(t *testing.T) {
	t.Parallel()

	positions := func(subscript string) (constant, computed int) {
		prog := lowerWith(t, true,
			"T: PROCEDURE OPTIONS(MAIN);",
			"    DECLARE B(8) BIT(1), I FIXED BINARY(31);",
			"    B = '0'B;",
			"    I = "+subscript+";",
			"    B(I) = '1'B;",
			"    PUT SKIP LIST(B(1));",
			"END T;")

		Optimize(prog.Program)

		for _, b := range routineNamed(t, prog, "T").Blocks {
			for _, st := range b.Stmts {
				if insert, ok := st.(*ir.Insert); ok && insert.To.Slot != nil && insert.To.Slot.Name == "B" {
					if _, isConst := insert.To.Bit.(*ir.Const); isConst {
						constant++
					} else {
						computed++
					}
				}
			}
		}

		return constant, computed
	}

	if constant, computed := positions("3"); constant != 1 || computed != 0 {
		t.Errorf("B(3): %d constant positions and %d computed, want 1 and 0", constant, computed)
	}

	if constant, computed := positions("9"); constant != 0 || computed != 1 {
		t.Errorf("B(9): %d constant positions and %d computed, want 0 and 1", constant, computed)
	}
}
