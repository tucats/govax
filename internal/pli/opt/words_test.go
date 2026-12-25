package opt

import (
	"slices"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/pli/ir"
)

// bytesOf is the size the routine's variable has: 2 for a word left a
// word, 4 for one Words made a longword.
func bytesOf(t *testing.T, r *ir.Routine, name string) int {
	t.Helper()

	// (A variable the register allocator took is in Registers, not
	// Slots.)
	for _, s := range slices.Concat(r.Slots, r.Registers) {
		if s.Name == name || strings.HasPrefix(s.Name, name+"$") {
			return s.Size
		}
	}

	t.Fatalf("no slot %s", name)

	return 0
}

// TestWords: words.go's example. A FIXED BINARY(15) counter and a FIXED
// BINARY(7) one become longwords and go in registers: the loops close
// with AOBLEQ, the subscripts are the registers, and no instruction
// converts I or B from a word or a byte. A store whose value might not
// fit keeps its check (CVTLW), and widens what the check leaves (CVTWL).
func TestWords(t *testing.T) {
	t.Parallel()

	prog := lowerWith(t, true,
		"T: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE (I, J) FIXED BINARY(15), B FIXED BINARY(7), (A(100), N) FIXED BINARY(31);",
		"    GET LIST(A, N);",
		"    DO I = 1 TO 100;",
		"        A(I) = A(I) + I;",
		"    END;",
		"    DO B = 1 TO 100;",
		"        A(B) = A(B) - B;",
		"    END;",
		"    J = N;",
		"    PUT SKIP LIST(A(J), J + I + B);",
		"END T;")

	Optimize(prog.Program)
	r := routineNamed(t, prog, "T")

	for _, name := range []string{"I", "J", "B"} {
		if size := bytesOf(t, r, name); size != 4 {
			t.Errorf("%s is %d bytes, not a longword", name, size)
		}
	}

	code := generate(t, prog, true)
	text := strings.Join(code, "\n")

	if n := strings.Count(text, "AOBLEQ #100,R"); n != 2 {
		t.Errorf("%d loops closed with AOBLEQ on a register, want 2", n)
	}

	for _, line := range code {
		if (strings.HasPrefix(line, "CVTW") || strings.HasPrefix(line, "CVTB")) && strings.Contains(line, "(FP)") {
			t.Errorf("a word or a byte is still converted from the frame: %s", line)
		}
	}

	// J = N: the check that N fits a word, and the word widened again.
	if !strings.Contains(text, "CVTLW T.N(FP),R0\nCVTWL R0,R") {
		t.Errorf("J = N has no CVTLW followed by CVTWL")
	}

	if t.Failed() {
		t.Log("\n" + text)
	}
}

// TestWordsRefusals: the words that stay words, each for words.go's
// reason, beside one in the same routine that is widened.
func TestWordsRefusals(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name  string
		lines []string
	}{
		// GET LIST assigns W only if the input has a field for it.
		{"a GET that may leave it unassigned", []string{
			"    DECLARE (W, OK) FIXED BINARY(15);",
			"    GET LIST(W);",
			"    OK = 5;",
			"    PUT SKIP LIST(W + OK);",
		}},
		// A procedure given W's address reads and writes two bytes.
		{"passed by reference", []string{
			"    DECLARE (W, OK) FIXED BINARY(15);",
			"    DECLARE EXT ENTRY(FIXED BINARY(15));",
			"    W = 3; OK = 5;",
			"    CALL EXT(W);",
			"    PUT SKIP LIST(W + OK);",
		}},
		// On the path where N isn't positive, W is read unassigned.
		{"read before it is assigned", []string{
			"    DECLARE (W, OK) FIXED BINARY(15), N FIXED BINARY(31);",
			"    GET LIST(N);",
			"    IF N > 0 THEN W = 3;",
			"    OK = 5;",
			"    PUT SKIP LIST(W + OK);",
		}},
		// An ON-unit is a routine of its own that reaches W.
		{"an ON-unit reads it", []string{
			"    DECLARE (W, OK) FIXED BINARY(15), N FIXED BINARY(31);",
			"    ON ZERODIVIDE BEGIN; PUT SKIP LIST(W); STOP; END;",
			"    GET LIST(N);",
			"    W = 3; OK = 5;",
			"    PUT SKIP LIST(W + OK / N);",
		}},
		// A label reached from the ON-unit: W holds whatever it held
		// when the condition was raised. (W + 1, a read of W by the
		// routine's own code: PUT LIST(W) alone would read the word
		// through its address, which is right whatever the longword's
		// upper half holds.)
		{"read after a label an ON-unit goes to", []string{
			"    DECLARE (W, OK) FIXED BINARY(15), N FIXED BINARY(31);",
			"    ON ZERODIVIDE GOTO OUT;",
			"    GET LIST(N);",
			"    W = 3; OK = 5;",
			"    OK = OK / N;",
			"    PUT SKIP LIST(OK + N);",
			"OUT: PUT SKIP LIST(W + 1);",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			lines := slices.Concat([]string{"T: PROCEDURE OPTIONS(MAIN);"}, tc.lines, []string{"END T;"})
			prog := lowerWith(t, true, lines...)
			Optimize(prog.Program)
			r := routineNamed(t, prog, "T")

			if size := bytesOf(t, r, "W"); size != 2 {
				t.Errorf("W is %d bytes: it should have stayed a word\n%s", size, ir.Dump(prog.Program))
			}

			if size := bytesOf(t, r, "OK"); size != 4 {
				t.Errorf("OK is %d bytes: it should be a longword", size)
			}
		})
	}
}

// TestWordsDebug: with /DEBUG the program's variables stay as declared,
// where the debugger's DEPOSIT finds them.
func TestWordsDebug(t *testing.T) {
	t.Parallel()

	prog := lowerWith(t, true,
		"T: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE (I, S) FIXED BINARY(15);",
		"    S = 0;",
		"    DO I = 1 TO 10; S = S + I; END;",
		"    PUT SKIP LIST(S);",
		"END T;")

	prog.DebugSymbols = true
	Optimize(prog.Program)
	r := routineNamed(t, prog, "T")

	for _, name := range []string{"I", "S"} {
		if size := bytesOf(t, r, name); size != 2 {
			t.Errorf("%s is %d bytes with /DEBUG, want 2", name, size)
		}
	}
}

// TestWordsKeepOverflow: a store that can overflow a word still raises
// FIXEDOVERFLOW, and one whose value is known to fit has no check: I's
// step in a loop to 100 can't pass 101, while a loop to N, a word, steps
// I past 32767 when N is 32767.
func TestWordsKeepOverflow(t *testing.T) {
	t.Parallel()

	count := func(limit string) int {
		prog := lowerWith(t, true,
			"T: PROCEDURE OPTIONS(MAIN);",
			"    DECLARE (I, N) FIXED BINARY(15), S FIXED BINARY(31);",
			"    GET LIST(S); N = S;",
			"    DO I = 1 TO "+limit+"; S = S + I; END;",
			"    PUT SKIP LIST(S);",
			"END T;")

		Optimize(prog.Program)

		// The checks of values in registers: N = S's is one. (GET LIST
		// has a CVTLW of its own, into the frame.)
		n := 0

		for _, line := range generate(t, prog, true) {
			if strings.HasPrefix(line, "CVTLW ") && !strings.HasSuffix(line, "(FP)") {
				n++
			}
		}

		return n
	}

	if n := count("100"); n != 1 {
		t.Errorf("a loop to 100 has %d checks, want 1 (N = S's)", n)
	}

	if n := count("N"); n != 2 {
		t.Errorf("a loop to N has %d checks, want 2 (N = S's and the step's)", n)
	}
}

// TestUnassigned: a variable assigned on every path to a read isn't
// found; one assigned on only some is, and so is one read in a loop
// before the loop's own assignment of it.
func TestUnassigned(t *testing.T) {
	t.Parallel()

	prog := lowerWith(t, true,
		"T: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE (BOTH, ONE, LOOPED, N, K) FIXED BINARY(31);",
		"    GET LIST(N);",
		"    IF N > 0 THEN DO; BOTH = 1; ONE = 1; END;",
		"    ELSE BOTH = 2;",
		"    DO K = 1 TO N;",
		"        N = N + LOOPED;",
		"        LOOPED = K;",
		"    END;",
		"    PUT SKIP LIST(BOTH + ONE);",
		"END T;")

	run(prog.Program, Passes[:inlineAfter()])

	r := routineNamed(t, prog, "T")
	slots := map[*ir.Slot]bool{}

	for _, name := range []string{"BOTH", "ONE", "LOOPED", "K"} {
		slots[slotNamed(t, r, name)] = true
	}

	var names []string

	for slot := range unassigned(r, slots) {
		names = append(names, slot.Name)
	}

	slices.Sort(names)

	if want := []string{"LOOPED", "ONE"}; !slices.Equal(names, want) {
		t.Errorf("unassigned: %v, want %v", names, want)
	}
}
