package opt

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/fortran/diag"
	"github.com/tucats/govax/internal/fortran/ir"
	"github.com/tucats/govax/internal/fortran/lex"
	"github.com/tucats/govax/internal/fortran/parse"
	"github.com/tucats/govax/internal/fortran/sema"
	"github.com/tucats/govax/internal/fortran/source"
)

// improvedWith is improved for a routine compiled with the /CHECK options
// given: the routine named, lowered and with every pass before the
// allocator run.
func improvedWith(t *testing.T, checks sema.Checks, name string, lines ...string) *ir.Routine {
	t.Helper()

	var messages diag.List

	program := source.Read(source.Form{}, &source.File{Spec: "TEST", Lines: fixedLines(lines)}, definitions{}, &messages)
	tree := parse.Parse(lex.Lex(program.Statements, &messages), &messages)
	prog := sema.Analyze(tree, "T$MAIN", sema.Options{Checks: checks}, &messages)

	if messages.Failed() {
		t.Fatalf("the program doesn't compile:\n%s", strings.Join(lines, "\n"))
	}

	for _, r := range ir.Lower(prog) {
		if r.Name == name {
			run([]*ir.Routine{r}, beforeRegisters())

			return r
		}
	}

	t.Fatalf("no routine %s", name)

	return nil
}

// remainder is MOD(x, m) as lowering writes it and the dump shows it.
func remainder(x, m string) string {
	return "sub.L(" + x + ", mul.L(div.L(" + x + ", " + m + "), " + m + "))"
}

// TestRangesMod checks MOD by a constant where the number's range is
// known: a DO variable from 1 isn't negative, so MOD by a power of two is a
// mask; with a constant limit, three times it is known too; MOD by 7 stays
// a division; and "is it odd" is the variable's low bit.
func TestRangesMod(t *testing.T) {
	s := improved(t, "S",
		"SUBROUTINE S(N, M)",
		"DO 10 I = 1, N",
		"M = M + MOD(I, 8) + MOD(I*3, 16) + MOD(I, 7)",
		"IF (MOD(I, 2) .EQ. 1) M = M + 1",
		"10:CONTINUE",
		"END")

	// To a limit that isn't known, I*3 may wrap: its MOD stays.
	expect(t, s, []string{
		"assign @M = add.L(add.L(add.L(@M, and.L(I, 7)), " + remainder("$T1", "16") + "), " + remainder("I", "7") + ")",
		"branch I B3 B4",
	}, nil)

	s = improved(t, "S",
		"SUBROUTINE S(N, M)",
		"DO 10 I = 1, 20000",
		"M = M + MOD(I*3, 16)",
		"10:CONTINUE",
		"END")

	expect(t, s, []string{"assign @M = add.L(@M, and.L($T1, 15))"}, nil)

	// A loop that steps down ends at 0: within the loop the variable is 1
	// to 10, and after it 0, whose MOD is itself.
	s = improved(t, "S",
		"SUBROUTINE S(N, M)",
		"DO 10 I = 10, 1, -1",
		"M = M + MOD(I, 4)",
		"10:CONTINUE",
		"M = M + MOD(I, 4)",
		"END")

	expect(t, s, []string{"assign @M = add.L(@M, and.L(I, 3))", "assign @M = add.L(@M, I)"}, nil)
}

// TestRangesParity checks the tests that need no range: MOD by a power of
// two compared with 0 is a test of the low bits whatever the sign. Compared
// with 1, or used as a value, it isn't: MOD(-3, 2) is -1.
func TestRangesParity(t *testing.T) {
	s := improved(t, "S",
		"SUBROUTINE S(N, M)",
		"IF (MOD(N, 2) .EQ. 0) M = 1",
		"IF (MOD(N, 8) .NE. 0) M = 2",
		"IF (MOD(N, 2) .EQ. 1) M = 3",
		"IF (MOD(N, -4) .EQ. 0) M = 4",
		"IF (MOD(N, 6) .EQ. 0) M = 5",
		"M = M + MOD(N, 4)",
		"END")

	expect(t, s, []string{
		"branch not.L(@N) B2 B3",
		"branch ne.L(and.L(@N, 7), 0) B4 B5",
		"branch eq.L(" + remainder("@N", "2") + ", 1) B6 B7",
		"branch eq.L(and.L(@N, 3), 0) B8 B9",
		"branch eq.L(" + remainder("@N", "6") + ", 0) B10 B11",
		"assign @M = add.L(@M, " + remainder("@N", "4") + ")",
	}, nil)

	// A number that isn't negative: every form is a test of the low bit.
	s = improved(t, "S",
		"SUBROUTINE S(N, M)",
		"K = IAND(N, 255)",
		"IF (MOD(K, 2) .EQ. 1) M = 1",
		"IF (MOD(K, 2) .NE. 1) M = 2",
		"IF (IAND(N, 1) .NE. 0) M = 3",
		"END")

	expect(t, s, []string{"branch K B2 B3", "branch not.L(K) B4 B5", "branch @N B6 B7"}, nil)
}

// TestRangesLoop checks a loop the program writes with GO TO: the test at
// its top bounds the variable inside it, though the analysis first throws
// the bound out to the largest longword (widening) and has to bring it back
// (narrowing). K is 1 to 100 where it is used: its MOD by 16 a mask, its
// MOD by 1000 itself, and its ABS no test at all.
func TestRangesLoop(t *testing.T) {
	s := improved(t, "S",
		"SUBROUTINE S(N, M)",
		"K = 1",
		"10:IF (K .GT. 100) GO TO 20",
		"M = M + MOD(K, 16) + IABS(K) + MOD(K, 1000)",
		"K = K + 3",
		"GO TO 10",
		"20:CONTINUE",
		"END")

	expect(t, s, []string{"assign @M = add.L(add.L(add.L(@M, and.L(K, 15)), $T1), K)"}, []string{"assign $T1 = neg.L($T1)"})

	// With no test that bounds it, a sum may wrap, and nothing is known.
	s = improved(t, "S",
		"SUBROUTINE S(N, M)",
		"K = 1",
		"10:M = M + MOD(K, 8)",
		"K = K + 1",
		"IF (M .LT. N) GO TO 10",
		"END")

	expect(t, s, []string{"assign @M = add.L(@M, " + remainder("K", "8") + ")"}, nil)
}

// TestRangesValues checks intervals through arithmetic: a mask, a quotient,
// a product that fits and one that may wrap, and two ways meeting.
func TestRangesValues(t *testing.T) {
	s := improved(t, "S",
		"SUBROUTINE S(N, M)",
		"J = IAND(N, 255)",
		"M = MOD(J, 16) + MOD(J, 256) + MOD(J/2, 128)",
		"END")

	expect(t, s, []string{"assign @M = add.L(add.L(and.L(J, 15), J), $T1)"}, nil)

	s = improved(t, "S",
		"SUBROUTINE S(N, M)",
		"J = IAND(N, 65535)",
		"K = J * 65536",
		"L = J * 16",
		"M = MOD(K, 8) + MOD(L, 8)",
		"END")

	expect(t, s, []string{"assign @M = add.L(" + remainder("K", "8") + ", and.L(L, 7))"}, nil)

	// -3 or 5: within 8 of zero either way, but not within 4, and not
	// surely positive.
	s = improved(t, "S",
		"SUBROUTINE S(N, M)",
		"IF (N .GT. 0) THEN",
		"K = 5",
		"ELSE",
		"K = -3",
		"END IF",
		"M = MOD(K, 4) + MOD(K, 8)",
		"END")

	expect(t, s, []string{"assign @M = add.L(" + remainder("K", "4") + ", K)"}, nil)
}

// TestRangesUnknown checks the variables nothing is known of, whatever was
// assigned to them: one a call was given, one in COMMON, a VOLATILE one,
// one that shares storage, a function's value, and one set before an ENTRY
// statement that a call may come in after.
func TestRangesUnknown(t *testing.T) {
	for _, tc := range []struct {
		name  string
		lines []string
		x     string
	}{
		{"given to a call", []string{"K = 5", "CALL T(K)", "M = MOD(K, 8)"}, "K"},
		{"in COMMON", []string{"COMMON /C/ K", "K = 5", "CALL T", "M = MOD(K, 8)"}, "K"},
		{"VOLATILE", []string{"VOLATILE K", "K = 5", "M = MOD(K, 8)"}, "K{volatile}"},
		{"sharing storage", []string{"EQUIVALENCE (K, L)", "K = 5", "L = N", "M = MOD(K, 8)"}, "K"},
		{"a function's value", []string{"K = 3", "IF (N .GT. 0) K = IFN(N)", "M = MOD(K, 8)"}, "K"},
		{"sharing storage, set on one path", []string{"EQUIVALENCE (K, L)", "K = IAND(N, 3)", "IF (N .GT. 5) L = -9", "M = MOD(K, 8)"}, "K"},
		{"down to the modulus itself", []string{"K = IAND(N, 15) - 8", "M = MOD(K, 8)"}, "K"},
		{"past an ENTRY", []string{"K = 5", "ENTRY E(M)", "M = MOD(K, 8)"}, "K"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := improved(t, "S", append(append([]string{"SUBROUTINE S(N, M)"}, tc.lines...), "END")...)

			expect(t, s, []string{"assign @M = " + remainder(tc.x, "8")}, nil)
		})
	}
}

// TestRangesPartStore checks that a variable stored into in part isn't
// followed. Lowering makes no such store to an integer variable, so the
// test makes one: two bytes of K, between K = 5 and MOD(K, 8).
func TestRangesPartStore(t *testing.T) {
	lines := []string{"SUBROUTINE S(N, M)", "K = 5", "L = 0", "M = MOD(K, 8)", "END"}

	// As lowered, with K plainly 5: its MOD is itself, which the passes
	// Ranges runs after a change make the constant.
	s := routineOf(t, "S", lines...)
	Ranges(s)
	expect(t, s, []string{"assign @M = 5"}, nil)

	s = routineOf(t, "S", lines...)

	for _, st := range s.Blocks[0].Stmts {
		if a, ok := st.(*ir.Assign); ok && a.Dst.Cell != nil && a.Dst.Cell.Name == "L" {
			a.Dst = &ir.Mem{Cell: s.Blocks[0].Stmts[0].(*ir.Assign).Dst.Cell, Offset: 2, T: ir.Word}
			a.Src = ir.IntConst(ir.Word, -1)
		}
	}

	Ranges(s)
	expect(t, s, []string{"assign @M = " + remainder("K", "8")}, nil)
}

// TestRangesNotMod checks the expressions that look like MOD and aren't:
// a quotient of another number, or multiplied back by another constant.
func TestRangesNotMod(t *testing.T) {
	s := improved(t, "S",
		"SUBROUTINE S(N, M)",
		"J = IAND(N, 255)",
		"K = IAND(M, 255)",
		"M = (K - (J/8)*8) + (K - (K/8)*4)",
		"END")

	expect(t, s, []string{"assign @M = add.L(sub.L(K, mul.L(div.L(J, 8), 8)), sub.L(K, mul.L(div.L(K, 8), 4)))"}, nil)

	// MOD's own value is less than the modulus, so a second MOD of it by
	// a larger one is itself: of a number that isn't negative, 0 to 9; of
	// any number, -9 to 9, which MOD by 8 may still change.
	s = improved(t, "S",
		"SUBROUTINE S(N, M)",
		"J = MOD(IAND(N, 1023), 10)",
		"K = MOD(N, 10)",
		"M = MOD(J, 16) + MOD(K, 16) + MOD(K, 8)",
		"END")

	expect(t, s, []string{"assign @M = add.L(add.L(J, K), " + remainder("K", "8") + ")"}, nil)
}

// TestRangesTests checks what a test tells of the number tested, on each
// way out: K is -8 to 7, and its MOD by 4 is a mask only where it is known
// not to be negative.
func TestRangesTests(t *testing.T) {
	for _, tc := range []struct {
		name, test string
		mask       bool
	}{
		{"greater than -1", "IF (K .GT. -1)", true},
		{"greater than -2", "IF (K .GT. -2)", false},
		{"not less than 0", "IF (.NOT. (K .LT. 0))", true},
		{"less than 0", "IF (K .LT. 0)", false},
		{"both of two", "IF (K .GE. 0 .AND. N .GT. 0)", true},
		{"either of two", "IF (K .GE. 0 .OR. N .GT. 0)", false},
		{"neither of two", "IF (.NOT. (K .LT. 0 .OR. N .GT. 0))", true},
		{"not both", "IF (.NOT. (K .LT. 0 .AND. N .GT. 0))", false},
		{"equal to 3", "IF (K .EQ. 3)", true},
		{"not equal to 3", "IF (K .NE. 3)", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := improved(t, "S",
				"SUBROUTINE S(N, M)",
				"K = IAND(N, 15) - 8",
				tc.test+" M = MOD(K, 4) + 100",
				"END")

			// Equal to 3 is less than 4: the MOD is K itself.
			want := "assign @M = add.L(" + remainder("K", "4") + ", 100)"

			switch {
			case tc.mask && tc.name == "equal to 3":
				want = "assign @M = add.L(K, 100)"
			case tc.mask:
				want = "assign @M = add.L(and.L(K, 3), 100)"
			}

			expect(t, s, []string{want}, nil)
		})
	}
}

// TestRangesSettle checks the tests the ranges settle: a DO variable from 1
// is greater than 0, a number masked to four bits isn't over 20, and one
// more than it is positive, for an arithmetic IF.
func TestRangesSettle(t *testing.T) {
	s := improved(t, "S",
		"SUBROUTINE S(N, M)",
		"DO 10 I = 1, N",
		"IF (I .GT. 0) M = M + 1",
		"10:CONTINUE",
		"K = IAND(N, 15)",
		"IF (K .GT. 20) M = 7",
		"K = K + 1",
		"IF (K) 20, 30, 40",
		"20:M = 8",
		"30:M = 9",
		"40:CONTINUE",
		"END")

	expect(t, s, []string{"assign @M = add.L(@M, 1)"},
		[]string{"branch gt.L(I, 0) B3 B4", "assign @M = 7", "assign @M = 8", "assign @M = 9"})

	// A test that could come out either way stays: K is 0 to 15.
	s = improved(t, "S",
		"SUBROUTINE S(N, M)",
		"K = IAND(N, 15)",
		"IF (K .GT. 14) M = 7",
		"IF (K .EQ. 0) M = 8",
		"END")

	expect(t, s, []string{"branch gt.L(K, 14) B2 B3", "branch eq.L(K, 0) B4 B5"}, nil)

	// And an arithmetic IF of a number that may be 0 keeps its three ways.
	s = improved(t, "S",
		"SUBROUTINE S(N, M)",
		"K = IAND(N, 15)",
		"IF (K) 20, 30, 40",
		"20:M = 8",
		"30:M = 9",
		"40:CONTINUE",
		"END")

	expect(t, s, []string{"assign @M = 9"}, nil)

	found := false

	for _, line := range strings.Split(codeText(s), "\n") {
		found = found || strings.HasPrefix(line, "sign K ")
	}

	if !found {
		t.Errorf("the arithmetic IF is gone:\n%s", codeText(s))
	}
}

// TestRangesSubscript checks /CHECK=BOUNDS: the check of a subscript that
// is surely within its dimension goes, and any other stays.
func TestRangesSubscript(t *testing.T) {
	s := improvedWith(t, sema.Checks{Bounds: true}, "S",
		"SUBROUTINE S(A, N)",
		"INTEGER A(10)",
		"DO 10 I = 1, 10",
		"A(I) = 0",
		"10:CONTINUE",
		"DO 20 I = 1, N",
		"A(I) = 1",
		"20:CONTINUE",
		"J = IAND(N, 7)",
		"A(J + 1) = 2",
		"A(J + 4) = 3",
		"A(J - 2) = 4",
		"END")

	expect(t, s, []string{
		"assign @A-4[I] = 0",
		"assign @A-4[inrange(I, 1, 10)] = 1",
		"assign @A[J] = 2",
		"assign @A+12[inrange(J, -3, 6)] = 3",
		"assign @A-12[inrange(J, 3, 12)] = 4",
	}, nil)
}

// TestRangesProducts checks constants multiplied in turn, which are
// multiplied once, except under /CHECK=OVERFLOW, where which product
// overflows is the program's business.
func TestRangesProducts(t *testing.T) {
	lines := []string{"SUBROUTINE S(N, M)", "M = 2*N*4 + 3*(N*5)", "END"}

	expect(t, improved(t, "S", lines...), []string{"assign @M = add.L(mul.L(@N, 8), mul.L(@N, 15))"}, nil)

	expect(t, improvedWith(t, sema.Checks{Overflow: true}, "S", lines...),
		[]string{"assign @M = add.L(mul.L(mul.L(2, @N), 4), mul.L(3, mul.L(@N, 5)))"}, nil)
}
