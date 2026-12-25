package opt

import (
	"slices"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/pli/ir"
)

// mentionsOf are the lines of a routine's code that name a frame slot,
// "T.COUNT(FP)".
func mentionsOf(code []string, slot string) []string {
	var lines []string

	for _, line := range code {
		if strings.Contains(line, slot) {
			lines = append(lines, strings.TrimSpace(line))
		}
	}

	return lines
}

// TestIOGivenAt checks what the calls of a GET or PUT statement are
// taken to have been given (ioGivenAt): a variable an earlier call of
// the same statement was given, and none of another statement's; and
// nothing is said of a call whose statement began in another block.
func TestIOGivenAt(t *testing.T) {
	t.Parallel()

	prog := lowerWith(t, true,
		"T: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE (A, B, C, I) FIXED BINARY(31), V(3) FIXED BINARY(31);",
		"    PUT LIST(A, B);",
		"    PUT SKIP LIST(C);",
		"    PUT SKIP LIST('text');",
		"    PUT SKIP LIST(A, (V(I) DO I = 1 TO 3));",
		"END T;")

	upTo(prog, "registers")

	r := routineNamed(t, prog, "T")
	al := &allocator{r: r, s: NewStorage(r, Summarize(prog.Program)), g: NewGraph(r)}

	// Each stream I/O call in the routine's order, with the names of
	// the variables its statement had been given by then, "?" where
	// the block doesn't show the statement's start.
	var got []string

	for _, b := range r.Blocks {
		given := al.ioGivenAt(b)

		for _, st := range b.Stmts {
			call, ok := st.(*ir.Call)
			if !ok || !ioFamily(call.Routine) {
				continue
			}

			set, known := given[call]
			if !known {
				got = append(got, strings.TrimPrefix(call.Routine, "PLIG$IO_")+" ?")

				continue
			}

			var names []string

			for slot := range set {
				if slot.Sym != nil {
					names = append(names, slot.Name)
				}
			}

			slices.Sort(names)
			got = append(got, strings.TrimSpace(strings.TrimPrefix(call.Routine, "PLIG$IO_")+" "+strings.Join(names, ",")))
		}
	}

	want := []string{
		// PUT LIST(A, B): B isn't given until its own call.
		"BEGIN", "PUT A", "PUT A,B", "END A,B",
		// PUT SKIP LIST(C): neither A nor B.
		"BEGIN", "PUT C", "END C",
		// A constant: nothing of the program's.
		"BEGIN", "PUT", "END",
		// The last statement begins in one block, and its loop's calls
		// and its end are in others.
		"BEGIN", "PUT A", "PUT ?", "END ?",
	}

	if !slices.Equal(got, want) {
		t.Errorf("the stream I/O calls were given\n%q\nwant\n%q", got, want)
	}
}

// TestIOStatementsApart checks that a variable one PUT statement prints
// isn't kept up in the frame for the routine's other PUT statements: a
// count changed and a line written on each trip of a loop, the count
// printed before the loop and after it, is stored in the frame twice,
// before each statement that prints it, and not on each trip.
func TestIOStatementsApart(t *testing.T) {
	t.Parallel()

	prog := lowerWith(t, true,
		"T: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE (I, COUNT) FIXED BINARY(31);",
		"    GET LIST(I);",
		"    COUNT = I;",
		"    PUT SKIP LIST(COUNT);",
		"    DO I = 1 TO 10;",
		"        COUNT = COUNT + I;",
		"        PUT SKIP LIST('a trip');",
		"    END;",
		"    PUT SKIP LIST(COUNT);",
		"END T;")

	Optimize(prog.Program)

	stores, addresses, other := 0, 0, 0

	for _, line := range mentionsOf(generate(t, prog, true), "T.COUNT(FP)") {
		switch {
		case strings.HasPrefix(line, "MOVL R") && strings.HasSuffix(line, ",T.COUNT(FP)"):
			stores++
		case strings.HasPrefix(line, "MOVAB T.COUNT(FP),"):
			addresses++
		default:
			other++
			t.Logf("COUNT's frame slot in %q", line)
		}
	}

	if stores != 2 || addresses != 2 || other != 0 {
		t.Errorf("COUNT is stored in the frame %d times and its address taken %d times, with %d other uses: want 2, 2, and none", stores, addresses, other)
	}
}

// TestFloatGiven checks that a floating variable a PUT prints is in a
// register through the loop before it, its frame slot written once for
// the PUT (floatCandidates), and that one whose address the program
// keeps in a pointer stays in the frame.
func TestFloatGiven(t *testing.T) {
	t.Parallel()

	prog := lowerWith(t, true,
		"T: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE (S, Q) FLOAT BINARY(53), F FLOAT BINARY(24), P POINTER, I FIXED BINARY(31);",
		"    S = 0;",
		"    Q = 0;",
		"    F = 0;",
		"    P = ADDR(Q);",
		"    DO I = 1 TO 10;",
		"        S = S + I;",
		"        Q = Q + I;",
		"        F = F + I;",
		"    END;",
		"    PUT SKIP LIST(S, F);",
		"    PUT SKIP LIST(Q);",
		"END T;")

	Optimize(prog.Program)

	code := generate(t, prog, true)

	// S and F: the address for the PUT's descriptor, and one store.
	for slot, store := range map[string]string{"T.S(FP)": "MOVQ R", "T.F(FP)": "MOVL R"} {
		lines := mentionsOf(code, slot)

		if len(lines) != 2 || !slices.ContainsFunc(lines, func(line string) bool {
			return strings.HasPrefix(line, store) && strings.HasSuffix(line, ","+slot)
		}) {
			t.Errorf("%s isn't in a register with one store before its PUT: %q", slot, lines)
		}
	}

	// Q is added to where it is.
	if !slices.ContainsFunc(mentionsOf(code, "T.Q(FP)"), func(line string) bool {
		return strings.HasPrefix(line, "ADDD2 ") && strings.HasSuffix(line, ",T.Q(FP)")
	}) {
		t.Errorf("Q, whose address a pointer holds, isn't added to in the frame:\n%s", strings.Join(code, "\n"))
	}
}
