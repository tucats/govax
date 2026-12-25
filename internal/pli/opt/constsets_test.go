package opt

import (
	"slices"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/pli/ir"
)

// setCalls are the string routines the program's main routine calls
// after ConstantSets, by name.
func setCalls(t *testing.T, lines ...string) []string {
	t.Helper()

	prog := lowerWith(t, true, lines...)

	// The passes Optimize runs before it.
	run(prog.Program, Passes[:inlineAfter()])
	ConstantSets(prog.Program)

	var names []string

	for _, r := range prog.Routines {
		if err := ir.Check(r); err != nil {
			t.Fatal(err)
		}
	}

	for _, name := range callsOf(prog.Routines[0]) {
		if strings.HasPrefix(name, "PLIG$TRANSLATE") || strings.HasPrefix(name, "PLIG$VERIFY") || strings.HasPrefix(name, "PLIG$SEARCH") {
			names = append(names, name)
		}
	}

	return names
}

// TestConstantSets: constsets.go's example. STATIC strings that nothing
// changes, READONLY or not, are constants to TRANSLATE, SEARCH, and
// VERIFY: the calls are of the routines' table forms.
func TestConstantSets(t *testing.T) {
	t.Parallel()

	got := setCalls(t,
		"T: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE LOWER CHARACTER(26) STATIC INITIAL('abcdefghijklmnopqrstuvwxyz');",
		"    DECLARE UPPER CHARACTER(26) STATIC INITIAL('ABCDEFGHIJKLMNOPQRSTUVWXYZ');",
		"    DECLARE DIGITS CHARACTER(10) STATIC READONLY INITIAL('0123456789');",
		"    DECLARE (S, U) CHARACTER(20), N FIXED BINARY(31);",
		"    GET LIST(S);",
		"    U = TRANSLATE(S, UPPER, LOWER);",
		"    N = VERIFY(S, DIGITS) + SEARCH(S, UPPER);",
		"    PUT SKIP LIST(U, N);",
		"END T;")

	if want := []string{"PLIG$TRANSLATE_T", "PLIG$VERIFY_T", "PLIG$SEARCH_T"}; !slices.Equal(got, want) {
		t.Errorf("the calls are %v, want %v", got, want)
	}
}

// TestConstantSetsRefusals: a STATIC string that something may change
// is a variable still. Each program changes UPPER, or lets something
// that could, in one of the ways constsets.go lists.
func TestConstantSetsRefusals(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name    string
		declare string
		change  []string
	}{
		{"assigned", "", []string{
			"    IF N > 3 THEN UPPER = 'XYZ';",
		}},
		{"a part assigned", "", []string{
			"    IF N > 3 THEN SUBSTR(UPPER, 2, 1) = '?';",
		}},
		{"read into", "", []string{
			"    IF N > 3 THEN GET LIST(UPPER);",
		}},
		{"passed to a procedure", "    DECLARE ELSEWHERE ENTRY(CHARACTER(26));", []string{
			"    IF N > 3 THEN CALL ELSEWHERE(UPPER);",
		}},
		{"its address taken", "    DECLARE P POINTER;", []string{
			"    P = ADDR(UPPER);",
		}},
		{"assigned in a nested procedure", "", []string{
			"    IF N > 3 THEN CALL INNER;",
			"INNER: PROCEDURE;",
			"    UPPER = 'XYZ';",
			"END INNER;",
		}},
		{"external", "    DECLARE UPPER CHARACTER(26) STATIC EXTERNAL INITIAL('ABCDEFGHIJKLMNOPQRSTUVWXYZ');", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			upper := "    DECLARE UPPER CHARACTER(26) STATIC INITIAL('ABCDEFGHIJKLMNOPQRSTUVWXYZ');"
			if strings.Contains(tc.declare, "UPPER") {
				upper = ""
			}

			lines := slices.Concat([]string{
				"T: PROCEDURE OPTIONS(MAIN);",
				upper,
				tc.declare,
				"    DECLARE FIXED_SET CHARACTER(3) STATIC INITIAL('abc');",
				"    DECLARE S CHARACTER(20), N FIXED BINARY(31);",
				"    GET LIST(S, N);",
				"    N = N + VERIFY(S, UPPER) + VERIFY(S, FIXED_SET);",
				"    PUT SKIP LIST(N);",
			}, tc.change, []string{
				"END T;",
			})

			// UPPER's stays a call of PLIG$VERIFY; FIXED_SET's, in the
			// same statement, is the table form.
			if got, want := setCalls(t, lines...), []string{"PLIG$VERIFY", "PLIG$VERIFY_T"}; !slices.Equal(got, want) {
				t.Errorf("the calls are %v, want %v", got, want)
			}
		})
	}
}
