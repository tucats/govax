package opt

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/dbgtable"
	"github.com/tucats/govax/internal/macgen"
	"github.com/tucats/govax/internal/pli/codegen"
	"github.com/tucats/govax/internal/pli/ir"
)

// routineNames are the names of the program's routines, in order.
func routineNames(prog compiled) []string {
	var names []string

	for _, r := range prog.Routines {
		names = append(names, r.Name)
	}

	return names
}

// callsOf are the routines routine r calls by name, each call once, in
// the order of the blocks.
func callsOf(r *ir.Routine) []string {
	var names []string

	for _, b := range r.Blocks {
		for _, st := range b.Stmts {
			if call, ok := st.(*ir.Call); ok && call.Via == nil {
				names = append(names, call.Routine)
			}
		}
	}

	return names
}

// TestInline: inline.go's example. SQ's call in a loop is replaced by its
// code and SQ is gone from the program; its parameter N is the argument I
// itself, so nothing takes I's address and nothing reads through one; and
// the same for a procedure with several returns, one that changes its
// argument, and one that reads the caller's variables as an outer
// block's.
func TestInline(t *testing.T) {
	t.Parallel()

	prog := lowerWith(t, true,
		"T: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE (I, S) FIXED BINARY(31);",
		"    S = 0;",
		"    DO I = 1 TO 10;",
		"        S = S + SQ(I) + SIGN_OF(I - 5);",
		"        CALL ADD(S);",
		"    END;",
		"    PUT SKIP LIST(S);",
		"SQ: PROCEDURE(N) RETURNS(FIXED BINARY(31));",
		"    DECLARE N FIXED BINARY(31);",
		"    RETURN(N * N);",
		"END SQ;",
		"SIGN_OF: PROCEDURE(N) RETURNS(FIXED BINARY(31));",
		"    DECLARE N FIXED BINARY(31);",
		"    IF N < 0 THEN RETURN(-1);",
		"    IF N = 0 THEN RETURN(0);",
		"    RETURN(1);",
		"END SIGN_OF;",
		"ADD: PROCEDURE(TO);",
		"    DECLARE TO FIXED BINARY(31);",
		"    TO = TO + I;",
		"END ADD;",
		"END T;")

	Optimize(prog.Program)

	if got := routineNames(prog); !slices.Equal(got, []string{"T"}) {
		t.Fatalf("the routines are %v, want T alone", got)
	}

	main := prog.Routines[0]

	if calls := callsOf(main); slices.ContainsFunc(calls, func(name string) bool { return strings.HasPrefix(name, "T.") }) {
		t.Errorf("T still calls %v", calls)
	}

	// No parameter is left an address in a slot: each argument was a
	// variable or a temporary of T's.
	for _, s := range main.Slots {
		if strings.Contains(s.Note, "the address of") {
			t.Errorf("slot %s (%s) holds an address", s.Name, s.Note)
		}
	}

	text := strings.Join(generate(t, prog, true), "\n")

	for _, unwanted := range []string{"CALLS #1,G^T.", "PUSHAB T.I(FP)", "PUSHAB T.S(FP)", "(AP)", "@"} {
		if strings.Contains(text, unwanted) {
			t.Errorf("%q is left in\n%s", unwanted, text)
		}
	}

	// I and S are in registers through the loop, and SQ's multiplication
	// is of the register.
	if !strings.Contains(text, "MULL3 R") {
		t.Errorf("no multiplication of a register in\n%s", text)
	}
}

// TestInlineArguments: what a parameter becomes. An array element whose
// subscript is a variable is found once, into the parameter's own slot,
// as a call would find it (the procedure may change the subscript); the
// caller's own parameter passed on is still that parameter; an
// expression's value, in a temporary, is that temporary.
func TestInlineArguments(t *testing.T) {
	t.Parallel()

	prog := lowerWith(t, true,
		"T: PROCEDURE(OUTER) OPTIONS(MAIN);",
		"    DECLARE OUTER FIXED BINARY(31);",
		"    DECLARE (J, K) FIXED BINARY(31), A(5) FIXED BINARY(31);",
		"    J = 2;",
		"    CALL NEXT(A(J));",
		"    CALL BUMP(OUTER);",
		"    CALL BUMP(J + 1);",
		"    PUT SKIP LIST(J, A(2), OUTER);",
		"NEXT: PROCEDURE(E);",
		"    DECLARE E FIXED BINARY(31);",
		"    J = J + 1;",
		"    E = E + 1;",
		"END NEXT;",
		"BUMP: PROCEDURE(N);",
		"    DECLARE N FIXED BINARY(31);",
		"    N = N + 1;",
		"END BUMP;",
		"END T;")

	run(prog.Program, Passes[:inlineAfter()])
	Inline(prog.Program)

	if got := routineNames(prog); !slices.Equal(got, []string{"T"}) {
		t.Fatalf("the routines are %v, want T alone", got)
	}

	dump := ir.Dump(prog.Program)

	// One slot holds an address the copies made: the element's.
	var addresses []string

	for _, s := range prog.Routines[0].Slots {
		if strings.HasPrefix(s.Name, "$I") && strings.Contains(s.Note, "the address of") {
			addresses = append(addresses, s.Note)
		}
	}

	if len(addresses) != 1 || !strings.HasPrefix(addresses[0], "E of T.NEXT, expanded in line") {
		t.Errorf("the slots holding addresses are %q, want E of T.NEXT's alone:\n%s", addresses, dump)
	}

	for _, want := range []string{
		"assign $I1 = addr(A-4[J.L*4])", // found once, before NEXT changes J
		"assign @$I1 = add(@$I1.L, 1.L)",
		"assign @OUTER = add(@OUTER.L, 1.L)", // T's own parameter, passed on
	} {
		if !strings.Contains(dump, want) {
			t.Errorf("no %q in\n%s", want, dump)
		}
	}

	check(prog.Routines[0], "inlining")
}

// TestInlineRefusals: the calls that stay calls, each for one of
// examine's or refusal's reasons.
func TestInlineRefusals(t *testing.T) {
	t.Parallel()

	// A body of statements, to make a routine larger than smallRoutine.
	var large []string
	for i := range smallRoutine + 5 {
		large = append(large, fmt.Sprintf("    N = N + %d;", i))
	}

	for name, tc := range map[string]struct {
		keeps string
		lines []string
	}{
		"a routine that calls itself, in itself": {"T.FACT", []string{
			"T: PROCEDURE OPTIONS(MAIN);",
			"    PUT SKIP LIST(FACT(5));",
			"FACT: PROCEDURE(N) RETURNS(FIXED BINARY(31)) RECURSIVE;",
			"    DECLARE N FIXED BINARY(31);",
			"    IF N <= 1 THEN RETURN(1);",
			"    RETURN(N * FACT(N - 1));",
			"END FACT;",
			"END T;",
		}},
		"ON statements": {"T.P", []string{
			"T: PROCEDURE OPTIONS(MAIN);",
			"    DECLARE N FIXED BINARY(31);",
			"    CALL P;",
			"P: PROCEDURE;",
			"    ON ZERODIVIDE N = 0;",
			"    N = 1;",
			"END P;",
			"END T;",
		}},
		"an ENTRY statement": {"T.P", []string{
			"T: PROCEDURE OPTIONS(MAIN);",
			"    DECLARE N FIXED BINARY(31);",
			"    CALL P;",
			"    CALL Q;",
			"P: PROCEDURE;",
			"    N = 1;",
			"Q: ENTRY;",
			"    N = N + 1;",
			"END P;",
			"END T;",
		}},
		"a GOTO to an outer block's label": {"T.P", []string{
			"T: PROCEDURE OPTIONS(MAIN);",
			"    DECLARE N FIXED BINARY(31);",
			"    CALL P;",
			"OUT: N = 2;",
			"P: PROCEDURE;",
			"    N = 1;",
			"    GOTO OUT;",
			"END P;",
			"END T;",
		}},
		"a string of a length found at run time": {"T.P", []string{
			"T: PROCEDURE OPTIONS(MAIN);",
			"    DECLARE N FIXED BINARY(31);",
			"    N = 3;",
			"    CALL P;",
			"P: PROCEDURE;",
			"    DECLARE S CHARACTER(N);",
			"    S = 'ABC';",
			"    PUT SKIP LIST(S);",
			"END P;",
			"END T;",
		}},
		"a procedure of its own that isn't expanded": {"T.P", []string{
			"T: PROCEDURE OPTIONS(MAIN);",
			"    DECLARE N FIXED BINARY(31);",
			"    CALL P;",
			"P: PROCEDURE;",
			"    N = FACT(3);",
			"FACT: PROCEDURE(K) RETURNS(FIXED BINARY(31)) RECURSIVE;",
			"    DECLARE K FIXED BINARY(31);",
			"    IF K <= 1 THEN RETURN(1);",
			"    RETURN(K * FACT(K - 1));",
			"END FACT;",
			"END P;",
			"END T;",
		}},
		"a large routine called from two places": {"T.P", slices.Concat([]string{
			"T: PROCEDURE OPTIONS(MAIN);",
			"    DECLARE N FIXED BINARY(31);",
			"    N = 0;",
			"    CALL P;",
			"    CALL P;",
			"P: PROCEDURE;",
		}, large, []string{
			"END P;",
			"END T;",
		})},
		"a call through an ENTRY variable": {"T.P", []string{
			"T: PROCEDURE OPTIONS(MAIN);",
			"    DECLARE N FIXED BINARY(31), E ENTRY VARIABLE;",
			"    E = P;",
			"    CALL E;",
			"P: PROCEDURE;",
			"    N = 1;",
			"END P;",
			"END T;",
		}},
		"OPTIONS(UNDERFLOW) in one of the two": {"P", []string{
			"T: PROCEDURE OPTIONS(MAIN);",
			"    DECLARE P ENTRY;",
			"    CALL P;",
			"END T;",
			"P: PROCEDURE OPTIONS(UNDERFLOW);",
			"    DECLARE X FLOAT BINARY(24) STATIC;",
			"    X = 1.0E0;",
			"END P;",
		}},
	} {
		prog := lowerWith(t, true, tc.lines...)
		Optimize(prog.Program)

		if !slices.Contains(routineNames(prog), tc.keeps) {
			t.Errorf("%s: %s is gone; the routines are %v", name, tc.keeps, routineNames(prog))

			continue
		}

		// Something still calls it, or (the ENTRY variable) names it.
		called := false

		for _, r := range prog.Routines {
			called = called || slices.Contains(callsOf(r), tc.keeps)
		}

		if !called && !strings.Contains(name, "ENTRY variable") {
			t.Errorf("%s: nothing calls %s:\n%s", name, tc.keeps, ir.Dump(prog.Program))
		}
	}
}

// TestInlineSizes: a routine larger than smallRoutine is expanded where
// it is called from one place, and taken out; called from two, it stays
// (TestInlineRefusals). A small one is expanded at every call. An
// external procedure is expanded where the file calls it, and stays for
// other modules' calls.
func TestInlineSizes(t *testing.T) {
	t.Parallel()

	var large []string
	for i := range smallRoutine + 5 {
		large = append(large, fmt.Sprintf("    N = N + %d;", i))
	}

	prog := lowerWith(t, true, slices.Concat([]string{
		"T: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE N FIXED BINARY(31);",
		"    N = 0;",
		"    CALL LARGE;",
		"    CALL SMALL;",
		"    CALL SMALL;",
		"    CALL OUTSIDE(N);",
		"    PUT SKIP LIST(N);",
		"LARGE: PROCEDURE;",
	}, large, []string{
		"END LARGE;",
		"SMALL: PROCEDURE;",
		"    N = N * 2;",
		"END SMALL;",
		"END T;",
		"OUTSIDE: PROCEDURE(K);",
		"    DECLARE K FIXED BINARY(31);",
		"    K = K + 1;",
		"END OUTSIDE;",
	})...)

	Optimize(prog.Program)

	if got := routineNames(prog); !slices.Equal(got, []string{"T", "OUTSIDE"}) {
		t.Errorf("the routines are %v, want T and OUTSIDE", got)
	}

	if calls := callsOf(prog.Routines[0]); slices.Contains(calls, "OUTSIDE") || slices.Contains(calls, "T.SMALL") || slices.Contains(calls, "T.LARGE") {
		t.Errorf("T still calls %v", calls)
	}
}

// TestInlineKeepsWholeRoutines: nothing is expanded for the debugger, nor
// in a program that can see frames: one that uses ONARGSLIST, or calls
// LIB$ESTABLISH or LIB$REVERT.
func TestInlineKeepsWholeRoutines(t *testing.T) {
	t.Parallel()

	program := func(extra ...string) []string {
		return slices.Concat([]string{
			"T: PROCEDURE OPTIONS(MAIN);",
			"    DECLARE N FIXED BINARY(31), P POINTER;",
			"    DECLARE (LIB$REVERT, LIB$ESTABLISH) ENTRY;",
			"    N = 1;",
			"    CALL BUMP;",
		}, extra, []string{
			"BUMP: PROCEDURE;",
			"    N = N + 1;",
			"END BUMP;",
			"END T;",
		})
	}

	for name, tc := range map[string]struct {
		debug bool
		lines []string
	}{
		"/DEBUG":        {true, program()},
		"ONARGSLIST":    {false, program("    ON ERROR BEGIN; P = ONARGSLIST(); END;")},
		"LIB$REVERT":    {false, program("    CALL LIB$REVERT;")},
		"LIB$ESTABLISH": {false, program("    CALL LIB$ESTABLISH;")},
	} {
		prog := lowerWith(t, true, tc.lines...)
		prog.DebugSymbols = tc.debug

		Optimize(prog.Program)

		if !slices.Contains(routineNames(prog), "T.BUMP") || !slices.Contains(callsOf(prog.Routines[0]), "T.BUMP") {
			t.Errorf("%s: BUMP was expanded; T calls %v", name, callsOf(prog.Routines[0]))
		}
	}

	// And with none of those, it is.
	prog := lowerWith(t, true, program()...)
	Optimize(prog.Program)

	if slices.Contains(routineNames(prog), "T.BUMP") {
		t.Errorf("BUMP wasn't expanded: the routines are %v", routineNames(prog))
	}
}

// TestInlineMarks: what a traceback needs of expanded code. OUTER's call
// of MIDDLE and MIDDLE's of INNER are both expanded: INNER's blocks say
// they are INNER's code for the call on MIDDLE's line, inside MIDDLE's
// for the call on OUTER's line; every source-line mark in the copies is
// flagged, so its text is shown only where its routine was; and the MACRO
// file brackets each stretch with the code generator's comments, which
// nest and are all closed by the routine's end.
func TestInlineMarks(t *testing.T) {
	t.Parallel()

	prog := lowerWith(t, true,
		"T: PROCEDURE OPTIONS(MAIN);", // line 1
		"    DECLARE N FIXED BINARY(31);",
		"    N = 1;",
		"    CALL MIDDLE;", // line 4
		"    PUT SKIP LIST(N);",
		"MIDDLE: PROCEDURE;",
		"    N = N + 1;",
		"    CALL INNER;", // line 8
		"    N = N + 2;",
		"END MIDDLE;",
		"INNER: PROCEDURE;",
		"    N = N * 3;",
		"END INNER;",
		"END T;")

	Optimize(prog.Program)

	if got := routineNames(prog); !slices.Equal(got, []string{"T"}) {
		t.Fatalf("the routines are %v, want T alone", got)
	}

	var inner, middle, own int

	for _, b := range prog.Routines[0].Blocks {
		in := b.Inline

		switch {
		case in == nil:
			own++
		case in.Routine == "T.INNER":
			inner++

			if in.Line != 8 || in.Parent == nil || in.Parent.Routine != "T.MIDDLE" || in.Parent.Line != 4 || in.Parent.Parent != nil {
				t.Errorf("block %s: INNER's code is marked %+v, in %+v", b.Name, in, in.Parent)
			}
		case in.Routine == "T.MIDDLE":
			middle++

			if in.Line != 4 || in.Parent != nil {
				t.Errorf("block %s: MIDDLE's code is marked %+v", b.Name, in)
			}
		default:
			t.Errorf("block %s is marked %+v", b.Name, in)
		}

		for _, st := range b.Stmts {
			if line, ok := st.(*ir.Line); ok && in != nil && !line.Inlined {
				t.Errorf("block %s: line %d's mark isn't flagged", b.Name, line.Pos.Line.Listing)
			}
		}
	}

	if inner == 0 || middle < 2 || own < 2 {
		t.Errorf("%d blocks of INNER's, %d of MIDDLE's, %d of T's own", inner, middle, own)
	}

	// The MACRO file: MIDDLE's stretch opens, INNER's opens and closes
	// inside it, MIDDLE's goes on and closes.
	var (
		w     macgen.Writer
		marks []string
		shown = map[int]int{}
	)

	codegen.Generate(&w, prog.Program, prog.lines, false, codegen.Options{Improve: Improve, Optimize: true})

	for _, line := range w.Lines() {
		if routine, at, end, ok := dbgtable.InlineComment(line); ok {
			if end {
				marks = append(marks, "end")
			} else {
				marks = append(marks, fmt.Sprintf("%s %d", routine, at))
			}

			continue
		}

		// A source line's text (not a repeat mark, which ends in "=").
		if n, ok := dbgtable.SourceLine(line); ok {
			shown[n]++
		}
	}

	want := []string{"T.MIDDLE 4", "T.INNER 8", "end", "end"}

	// A stretch may be written in pieces (MIDDLE's code after INNER's is
	// its own piece only if a block of T's own came between), so only
	// the nesting is held: never more ends than beginnings, all closed,
	// and INNER's inside MIDDLE's.
	depth, deepest := 0, 0

	for _, m := range marks {
		if m == "end" {
			depth--
		} else {
			depth++
		}

		if depth < 0 {
			t.Fatalf("an end with nothing open: %v", marks)
		}

		deepest = max(deepest, depth)
	}

	if depth != 0 || deepest != 2 || len(marks) < len(want) || marks[0] != want[0] || !slices.Contains(marks, want[1]) {
		t.Errorf("the marks are %v, want %v, nested", marks, want)
	}

	// Each line's text once, though MIDDLE's and INNER's code is in T.
	for n, times := range shown {
		if times != 1 {
			t.Errorf("line %d's text is shown %d times", n, times)
		}
	}

	// MIDDLE's and INNER's own statements among them.
	for _, n := range []int{7, 9, 12} {
		if shown[n] == 0 {
			t.Errorf("line %d's text isn't shown", n)
		}
	}
}

// TestCopier: a copy of each statement and terminator of a program that
// uses many kinds of them reads the same as the original and shares no
// place with it: changing every place of the copy leaves the original as
// it was.
func TestCopier(t *testing.T) {
	t.Parallel()

	prog := lowerWith(t, true,
		"T: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE (I, N) FIXED BINARY(31), W FIXED BINARY(15);",
		"    DECLARE A(10) FIXED BINARY(31);",
		"    DECLARE (X, Y) FLOAT BINARY(53), F FLOAT BINARY(24);",
		"    DECLARE D FIXED DECIMAL(7,2), C CHARACTER(10), V CHARACTER(20) VARYING;",
		"    DECLARE B BIT(8), P POINTER, L LABEL, Z FIXED BINARY(31) BASED(P);",
		"    DECLARE 1 S, 2 M FIXED BINARY(31), 2 Q CHARACTER(4);",
		"    DECLARE 1 R LIKE S;",
		"    N = 3; W = N; X = 1.5E0; D = 12.34; C = 'ABC'; V = C || 'DEF'; B = '10100000'B;",
		"    DO I = 1 TO 10; A(I) = MOD(I * N, 7) + ABS(W); END;",
		"    Y = SQRT(X) + X ** N + FLOAT(D, 15); F = X;",
		"    D = D * 2 + DECIMAL(N, 7); N = D; N = X;",
		"    S.M = MAX(N, I); S.Q = SUBSTR(C, 2, 4); R = S;",
		"    IF C < V & (B | '01'B) THEN N = INDEX(V, 'D'); ELSE N = LENGTH(V);",
		"    SUBSTR(B, 3, 2) = '11'B;",
		"    P = ADDR(S); L = DONE;",
		"    N = TWICE(N);",
		"    PUT SKIP LIST(N, X, D, C, V, B, P->Z);",
		"    PUT SKIP EDIT(N, X)(F(5), E(12,4));",
		"    GOTO L;",
		"DONE: STOP;",
		"TWICE: PROCEDURE(K) RETURNS(FIXED BINARY(31));",
		"    DECLARE K FIXED BINARY(31);",
		"    RETURN(K + K);",
		"END TWICE;",
		"END T;")

	kinds := map[string]bool{}

	for _, r := range prog.Routines {
		for _, b := range r.Blocks {
			same := &copier{}
			moved := &copier{place: func(m ir.Mem) ir.Mem {
				m.Offset += 1000

				return m
			}}

			for _, st := range b.Stmts {
				kinds[fmt.Sprintf("%T", st)] = true

				before := ir.Statement(st)

				if got := ir.Statement(same.stmt(st)); got != before {
					t.Errorf("a copy of %q reads %q", before, got)
				}

				other := ir.Statement(moved.stmt(st))
				if after := ir.Statement(st); after != before {
					t.Errorf("changing a copy of %q left it %q", before, after)
				}

				// (An assignment has a place, which the change moved.)
				if _, ok := st.(*ir.Assign); ok && other == before {
					t.Errorf("the copy of %q has no place changed", before)
				}
			}

			kinds[fmt.Sprintf("%T", b.End)] = true

			// A terminator's blocks are the same blocks unless told
			// otherwise, and replaced when told.
			to := &ir.Block{Name: "NEW"}
			retarget := &copier{blocks: map[*ir.Block]*ir.Block{}}

			for _, next := range ir.Successors(b.End) {
				retarget.blocks[next] = to
			}

			if got := ir.Successors(same.term(b.End)); !slices.Equal(got, ir.Successors(b.End)) {
				t.Errorf("block %s: a copy of its end goes to other blocks", b.Name)
			}

			for _, next := range ir.Successors(retarget.term(b.End)) {
				if next != to {
					t.Errorf("block %s: a block wasn't replaced in a copy of its end", b.Name)
				}
			}
		}
	}

	// The program is a fair sample of the IR.
	if len(kinds) < 18 {
		t.Errorf("only %d kinds of statement and terminator were copied: %v", len(kinds), kinds)
	}
}

// TestInlineDescriptors: a function of a VARYING value is given a
// descriptor of the place for the value, built in the caller's frame.
// Expanded in line, its code reads the place's address out of that
// descriptor and stores through it; the storage analysis must then count
// the place as one whose address is in use (effects.go's read), or a pass
// would carry what the place held across the store. (A test driver of
// PCALC's printed a number's old length that way.)
func TestInlineDescriptors(t *testing.T) {
	t.Parallel()

	prog := lowerWith(t, true,
		"T: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE K FIXED BINARY(31), S CHARACTER(40) VARYING;",
		"    K = 12;",
		"    S = 'a' || INT_TEXT(K) || 'b' || INT_TEXT(K + 1);",
		"    PUT SKIP LIST(S);",
		"INT_TEXT: PROCEDURE(N) RETURNS(CHARACTER(12) VARYING);",
		"    DECLARE N FIXED BINARY(31);",
		"    RETURN(TRIM(CHARACTER(N)));",
		"END INT_TEXT;",
		"END T;")

	run(prog.Program, Passes[:inlineAfter()])
	Inline(prog.Program)

	if got := routineNames(prog); !slices.Equal(got, []string{"T"}) {
		t.Fatalf("the routines are %v, want T alone", got)
	}

	main := prog.Routines[0]
	sum := Summarize(prog.Program)

	// The descriptors T's own statements read, and the places whose
	// addresses T's statements put in them.
	read := map[*ir.Slot]bool{}
	held := map[*ir.Slot][]*ir.Slot{}

	scan := &copier{value: func(v ir.Value) ir.Value {
		if l, ok := v.(*ir.Load); ok && l.From.Slot != nil && l.From.Slot.Kind == ir.DescriptorSlot && !l.From.Deferred {
			read[l.From.Slot] = true
		}

		return nil
	}}

	for _, b := range main.Blocks {
		for _, st := range b.Stmts {
			scan.stmt(st)

			if a, ok := st.(*ir.Assign); ok && a.To.Slot != nil && a.To.Slot.Kind == ir.DescriptorSlot {
				if of := addressed(a.Value); of != nil {
					held[a.To.Slot] = append(held[a.To.Slot], of)
				}
			}
		}
	}

	if len(read) == 0 {
		t.Fatalf("no descriptor is read by T's own statements: the test has nothing to show\n%s", ir.Dump(prog.Program))
	}

	for d := range read {
		if len(held[d]) == 0 {
			t.Errorf("descriptor %s is read, and no address is put in it", d.Name)
		}

		for _, place := range held[d] {
			if !sum.taken[place] {
				t.Errorf("%s's address is read out of descriptor %s, and %s isn't taken", place.Name, d.Name, place.Name)
			}
		}
	}

	// And the whole program still compiles to code the checks pass.
	Optimize(prog.Program)

	if code := generate(t, prog, true); len(code) == 0 {
		t.Error("no code")
	}
}

// TestInlineStackRoom: a procedure that makes room on the stack for a
// statement's string and gives it back at the statement's end is
// expanded (stackBalanced); one whose room lasts as long as its block,
// an array with computed bounds, which its RET gives back, stays a call.
func TestInlineStackRoom(t *testing.T) {
	t.Parallel()

	calls := func(body ...string) []string {
		lines := slices.Concat([]string{
			"T: PROCEDURE OPTIONS(MAIN);",
			"    DECLARE (V, W) CHARACTER(60), (I, N) FIXED BINARY(31);",
			"    GET LIST(V, W, N);",
			"    DO I = 1 TO 3;",
			"        N = N + P(V, W, N);",
			"    END;",
			"    PUT SKIP LIST(N);",
			"P: PROCEDURE(LEFT, RIGHT, SIZE) RETURNS(FIXED BINARY(31));",
			"    DECLARE (LEFT, RIGHT) CHARACTER(*), SIZE FIXED BINARY(31);",
		}, body, []string{
			"END P;",
			"END T;",
		})

		prog := lowerWith(t, true, lines...)
		Optimize(prog.Program)

		var internal []string

		for _, name := range callsOf(routineNamed(t, prog, "T")) {
			if !strings.HasPrefix(name, "PLIG$") {
				internal = append(internal, name)
			}
		}

		return internal
	}

	// (LEFT and RIGHT are CHARACTER(*): what joins them is as long as
	// the program finds them to be.)
	if got := calls(
		"    DECLARE BOTH CHARACTER(200) VARYING;",
		"    BOTH = LEFT || '-' || RIGHT;",
		"    RETURN(LENGTH(BOTH));",
	); len(got) != 0 {
		t.Errorf("a statement's room on the stack: T still calls %v", got)
	}

	if got := calls(
		"    DECLARE ROOM(SIZE) FIXED BINARY(31);",
		"    ROOM(1) = LENGTH(LEFT) + LENGTH(RIGHT);",
		"    RETURN(ROOM(1));",
	); len(got) != 1 {
		t.Errorf("a block's room on the stack: T calls %v, want P alone", got)
	}
}
