package opt

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/pli/ir"
)

// TestSplit: webs.go's point. A temporary that lowering uses for one
// built-in's value after another's is a slot for each after the pass, a
// value that two paths store (MOD's remainder and its correction) stays
// one slot, and the program's own variables are left alone.
func TestSplit(t *testing.T) {
	t.Parallel()

	prog := lowerWith(t, true,
		"T: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE (I, J, K) FIXED BINARY(31);",
		"    GET LIST(I);",
		"    J = MOD(I, 7);",
		"    K = ABS(I) + MOD(J, 5);",
		"    J = MAX(K, I);",
		"    PUT SKIP LIST(J, K);",
		"END T;")

	run(prog.Program, []Pass{{"flatten", Flatten}})

	r := routineNamed(t, prog, "T")
	before := len(r.Slots)

	// How many stores each slot has: a temporary with stores of several
	// statements' values is what the pass splits.
	storesOf := func() map[*ir.Slot]int {
		n := map[*ir.Slot]int{}

		for _, b := range r.Blocks {
			for _, st := range b.Stmts {
				if slot := definesSlot(st); slot != nil {
					n[slot]++
				}
			}
		}

		return n
	}

	busiest := 0
	for slot, n := range storesOf() {
		if slot.Kind == ir.Temporary {
			busiest = max(busiest, n)
		}
	}

	if busiest < 4 {
		t.Fatalf("no temporary is used for several values (at most %d stores): the test tests nothing\n%s", busiest, ir.Dump(prog.Program))
	}

	run(prog.Program, []Pass{{"split", Split}})

	if len(r.Slots) <= before {
		t.Errorf("no slot was made:\n%s", ir.Dump(prog.Program))
	}

	for slot, n := range storesOf() {
		switch {
		case slot.Kind == ir.Temporary && n > 3:
			// One built-in's value has up to three stores (MOD's: the
			// dividend for a zero divisor, the remainder, and its
			// correction), which are one web.
			t.Errorf("%s still has %d stores:\n%s", slot.Name, n, ir.Dump(prog.Program))
		case slot.Kind == ir.Variable && strings.Contains(slot.Name, "$"):
			t.Errorf("a variable was split: %s", slot.Name)
		}
	}
}

// TestWebs: the example in webs.go's comment, by findWebs itself. The
// variable has three stores in two webs; the second web's reads may see
// either of its stores.
func TestWebs(t *testing.T) {
	t.Parallel()

	prog := lowerWith(t, true,
		"T: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE (I, J, K, N, V) FIXED BINARY(31);",
		"    GET LIST(I, K, N);",
		"    V = N - 1;",
		"    IF I > V THEN J = 1;",
		"    V = K * 3;",
		"    IF V < 0 THEN V = V + 7;",
		"    J = V;",
		"    PUT SKIP LIST(J);",
		"END T;")

	r := routineNamed(t, prog, "T")
	v := slotNamed(t, r, "V")
	ws := findWebs(r, NewGraph(r), map[*ir.Slot]bool{v: true}, nil)

	var lives []*web

	for _, w := range ws.webs {
		if len(w.stores) > 0 {
			lives = append(lives, w)
		}
	}

	if len(lives) != 2 || len(lives[0].stores) != 1 || len(lives[1].stores) != 2 {
		t.Fatalf("V has %d webs, want 2, of 1 store and of 2:\n%s", len(lives), ir.Dump(prog.Program))
	}

	if len(lives[0].reads) != 1 || len(lives[1].reads) != 3 {
		t.Errorf("the webs have %d and %d reads, want 1 and 3", len(lives[0].reads), len(lives[1].reads))
	}

	for _, w := range lives {
		if w.entry {
			t.Error("a web of V, which is stored before every read, may read what the slot held at entry")
		}
	}
}
