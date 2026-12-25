package opt

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/pli/ir"
)

// rangeStored is the range the routine's ranges give the value assigned
// to the variable named, where it is assigned (the first assignment in
// the layout): what the analysis knows at that place.
func rangeStored(t *testing.T, prog compiled, routine, name string) interval {
	t.Helper()

	r := routineNamed(t, prog, routine)
	rg := newRanges(r, NewStorage(r, Summarize(prog.Program)))

	for _, b := range r.Blocks {
		for i, st := range b.Stmts {
			if a, ok := st.(*ir.Assign); ok && plainSlot(a.To) && a.To.Slot.Name == name {
				rg.moveTo(b, i)

				return rg.of(a.Value)
			}
		}
	}

	t.Fatalf("no assignment to %s in\n%s", name, ir.Dump(prog.Program))

	return noValue
}

// TestFlowRanges: flowranges.go's cases. What a loop's test says of its
// counter is known in the body, in a loop inside the body, and after the
// loop; what an IF says is known in each of its arms; and a counter
// whose limit isn't known keeps only what its start says.
func TestFlowRanges(t *testing.T) {
	t.Parallel()

	prog := lowerWith(t, true,
		"T: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE (I, J, K, N, M) FIXED BINARY(31);",
		"    DECLARE (BODY, INNER, AFTER, THEN, ELSE, BOTH, OPEN, PART) FIXED BINARY(31);",
		"    GET LIST(N, M);",
		"    DO I = 1 TO 500;",
		"        BODY = I;",
		"        J = N;",
		"        DO WHILE (J > 0);",
		"            INNER = I;",
		"            J = J - 1;",
		"        END;",
		"    END;",
		"    AFTER = I;",
		"    K = N;",
		"    IF K < 10 THEN THEN = K;",
		"    ELSE ELSE = K;",
		"    IF K >= 3 & K <= 7 THEN BOTH = K;",
		"    IF K < 3 | K > 7 THEN M = 0; ELSE PART = K;",
		"    DO I = 1 TO N;",
		"        OPEN = I;",
		"    END;",
		"    PUT SKIP LIST(BODY + INNER + AFTER + THEN + ELSE + BOTH + OPEN + PART + M);",
		"END T;")

	// Every pass up to the first that asks for ranges.
	for i, p := range Passes {
		if p.Name == "simplify" {
			run(prog.Program, Passes[:i])

			break
		}
	}

	const lowest, highest = -1 << 31, 1<<31 - 1

	for _, tc := range []struct {
		name string
		want interval
	}{
		{"BODY", interval{1, 500}},
		{"INNER", interval{1, 500}},
		{"AFTER", interval{501, 501}},
		{"THEN", interval{lowest, 9}},
		{"ELSE", interval{10, highest}},
		{"BOTH", interval{3, 7}},
		{"PART", interval{3, 7}},
		{"OPEN", interval{1, highest}},
	} {
		if got := rangeStored(t, prog, "T", tc.name); got != tc.want {
			t.Errorf("%s: the value stored is in %d to %d, want %d to %d", tc.name, got.lo, got.hi, tc.want.lo, tc.want.hi)
		}
	}

	if t.Failed() {
		t.Log("\n" + ir.Dump(prog.Program))
	}
}

// TestFlowRangesEntries: a block entered from outside the routine's own
// paths, here a label an ON-unit's GOTO reaches, promises nothing: the
// variables hold whatever they held when the condition was raised, which
// may be in the middle of the loop or after it.
func TestFlowRangesEntries(t *testing.T) {
	t.Parallel()

	prog := lowerWith(t, true,
		"T: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE (I, N, SEEN) FIXED BINARY(31);",
		"    ON ZERODIVIDE GOTO OUT;",
		"    GET LIST(N);",
		"    DO I = 1 TO 500;",
		"        N = N + 100 / (N - I);",
		"    END;",
		"    I = 7;",
		"OUT: SEEN = I;",
		"    PUT SKIP LIST(SEEN + N);",
		"END T;")

	for i, p := range Passes {
		if p.Name == "simplify" {
			run(prog.Program, Passes[:i])

			break
		}
	}

	if got := rangeStored(t, prog, "T", "SEEN"); got != wholeLong {
		t.Errorf("after the label, I is in %d to %d: nothing should be known\n%s", got.lo, got.hi, ir.Dump(prog.Program))
	}
}

// TestFlowRangesSettle: a test the ranges settle goes, with the code only
// it led to, and one they don't stays.
func TestFlowRangesSettle(t *testing.T) {
	t.Parallel()

	code := func(test string) string {
		prog := lowerWith(t, true,
			"T: PROCEDURE OPTIONS(MAIN);",
			"    DECLARE (I, S) FIXED BINARY(31);",
			"    S = 0;",
			"    DO I = 1 TO 10;",
			"        IF "+test+" THEN S = S + 1000;",
			"        S = S + I;",
			"    END;",
			"    PUT SKIP LIST(S);",
			"END T;")

		Optimize(prog.Program)

		return strings.Join(generate(t, prog, true), "\n")
	}

	if text := code("I > 50"); strings.Contains(text, "#1000") {
		t.Errorf("I > 50 can't hold in a loop to 10, and its statement is still there:\n%s", text)
	}

	if text := code("I > 5"); !strings.Contains(text, "#1000") {
		t.Errorf("I > 5 can hold, and its statement is gone:\n%s", text)
	}
}

// TestMarks: an end of a range that keeps moving jumps to the next of
// its variable's marks, and past the last to the longword's limit.
func TestMarks(t *testing.T) {
	t.Parallel()

	marks := []int64{-128, 0, 500, 32767}

	for _, tc := range []struct{ v, above, below int64 }{
		{3, 500, 0},
		{500, 500, 500},
		{501, 32767, 500},
		{40000, wholeLong.hi, 32767},
		{-129, -128, wholeLong.lo},
	} {
		if got := markAbove(marks, tc.v); got != tc.above {
			t.Errorf("markAbove(%d) = %d, want %d", tc.v, got, tc.above)
		}

		if got := markBelow(marks, tc.v); got != tc.below {
			t.Errorf("markBelow(%d) = %d, want %d", tc.v, got, tc.below)
		}
	}
}
