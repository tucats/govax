package opt

import (
	"slices"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/pli/ir"
)

// TestDescriptorsHeld: descriptors.go's case. Two PUT statements build
// their items' descriptors in one descriptor slot; at each PLIG$IO_PUT
// the slot is known to hold the address of that statement's variable
// and not the other's.
func TestDescriptorsHeld(t *testing.T) {
	t.Parallel()

	prog := lowerWith(t, true,
		"T: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE (A, B) FIXED BINARY(31);",
		"    A = 1; B = 2;",
		"    PUT SKIP LIST(A);",
		"    PUT SKIP LIST(B);",
		"END T;")

	var given []string

	for _, b := range routineNamed(t, prog, "T").Blocks {
		held := descriptorsHeld(b)

		for _, st := range b.Stmts {
			call, ok := st.(*ir.Call)
			if !ok || call.Routine != "PLIG$IO_PUT" {
				continue
			}

			if len(held[call]) != 1 {
				t.Fatalf("a PLIG$IO_PUT with %d descriptors known, want 1\n%s", len(held[call]), ir.Dump(prog.Program))
			}

			for d, slots := range held[call] {
				var names []string
				for _, slot := range slots {
					names = append(names, slot.Name)
				}

				given = append(given, d.Name+" holds "+strings.Join(names, ","))
			}
		}
	}

	if len(given) != 2 || !strings.HasSuffix(given[0], " holds A") || !strings.HasSuffix(given[1], " holds B") ||
		strings.Fields(given[0])[0] != strings.Fields(given[1])[0] {
		t.Errorf("the two PUTs' descriptors: %q; want one slot, holding A and then B", given)
	}
}

// TestRTLTouches: a variable printed once, after a loop, isn't written
// to the frame in the loop for the sake of the loop's own calls of
// PLIGRTL, which are never given its address. (Before, every PLIGRTL
// call was taken to read every variable any PLIGRTL call is given.)
func TestRTLTouches(t *testing.T) {
	t.Parallel()

	prog := lowerWith(t, true,
		"T: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE (I, COUNT, AT) FIXED BINARY(31), S CHARACTER(40) VARYING;",
		"    GET LIST(S);",
		"    COUNT = 0;",
		"    DO I = 1 TO 10;",
		"        AT = INDEX(S, 'AB');",
		"        COUNT = COUNT + I + AT;",
		"    END;",
		"    PUT SKIP LIST(COUNT);",
		"END T;")

	Optimize(prog.Program)

	code := generate(t, prog, true)

	if !slices.ContainsFunc(code, func(line string) bool { return strings.Contains(line, "PLIG$INDEX") }) {
		t.Fatalf("no call of PLIG$INDEX in\n%s", strings.Join(code, "\n"))
	}

	stores := 0

	for _, line := range code {
		if strings.HasSuffix(line, ",T.COUNT(FP)") {
			stores++
		}
	}

	if stores != 1 {
		t.Errorf("COUNT is stored in the frame %d times, want once, before the PUT\n%s", stores, strings.Join(code, "\n"))
	}
}

// TestStoresThrough: which arguments PLIGRTL's routines may store
// through.
func TestStoresThrough(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name string
		n    int
		want bool
	}{
		{"PLIG$IO_PUT", 1, false},       // only reads
		{"PLIG$INDEX", 0, false},        // only reads
		{"PLIG$CVT_TEXT", 0, false},     // the number converted
		{"PLIG$CVT_TEXT", 1, true},      // the string it is converted into
		{"PLIG$CVT_FROM_TEXT", 0, true}, // ONSOURCE may store into the source
		{"PLIG$CVT_FROM_TEXT", 1, true},
		{"PLIG$IO_GET", 1, true},
		{"PLIG$READ", 0, true},
	} {
		if got := storesThrough(tc.name, tc.n); got != tc.want {
			t.Errorf("storesThrough(%s, %d) = %v, want %v", tc.name, tc.n, got, tc.want)
		}
	}
}

// TestReadOnce: storage reached through an address, read three times in
// one statement, is read once (commonvalues.go); read twice, it is left,
// since the one read would cost what it saved.
func TestReadOnce(t *testing.T) {
	t.Parallel()

	reads := func(expression string) (through int, temporary bool) {
		prog := lowerWith(t, true,
			"T: PROCEDURE(X, Y);",
			"    DECLARE (X, Y) FIXED BINARY(31);",
			"    Y = "+expression+";",
			"END T;")

		Optimize(prog.Program)
		r := routineNamed(t, prog, "T")

		count := &rewriter{value: func(v ir.Value) ir.Value {
			if load, ok := v.(*ir.Load); ok && load.From.Deferred {
				through++
			}

			return v
		}}

		for _, b := range r.Blocks {
			count.stmts(b.Stmts)
			count.term(b.End)
		}

		temporary = slices.ContainsFunc(slices.Concat(r.Slots, r.Registers), func(s *ir.Slot) bool { return strings.HasPrefix(s.Name, "$G") })

		return through, temporary
	}

	if through, temporary := reads("X * X + X"); through != 1 || !temporary {
		t.Errorf("X * X + X: X read %d times through its address, a temporary %v; want 1 and true", through, temporary)
	}

	if through, temporary := reads("X * X"); through != 2 || temporary {
		t.Errorf("X * X: X read %d times through its address, a temporary %v; want 2 and false", through, temporary)
	}
}
