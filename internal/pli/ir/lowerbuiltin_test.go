package ir

import (
	"testing"

	"github.com/tucats/govax/internal/mthrtl"
	"github.com/tucats/govax/internal/pli/sema"
	"github.com/tucats/govax/internal/vaxfloat"
)

// TestMathRoutinesExist checks that every MTH$ routine a built-in calls, in
// every format, is one of govax's MTHRTL routines reached by CALLS: each
// mathematical built-in (ATAN and ATAND with one argument and with two),
// and FLOAT's FLOOR, CEIL, TRUNC, and MOD.
func TestMathRoutinesExist(t *testing.T) {
	t.Parallel()

	have := map[string]bool{}
	for _, r := range mthrtl.Routines {
		have[r.Name] = true
	}

	var names []string

	for _, f := range []vaxfloat.Format{vaxfloat.F, vaxfloat.D, vaxfloat.G, vaxfloat.H} {
		for fn := sema.FnAcos; fn <= sema.FnTanh; fn++ {
			names = append(names, mathRoutine(fn, 1, f))
		}

		names = append(names, mathRoutine(sema.FnAtan, 2, f), mathRoutine(sema.FnAtand, 2, f), wholeParts[f], remainders[f])
	}

	if len(names) != 4*23 {
		t.Fatalf("%d names, want %d", len(names), 4*23)
	}

	for _, name := range names {
		if !have[name] {
			t.Errorf("%s isn't an MTHRTL routine", name)
		}
	}
}
