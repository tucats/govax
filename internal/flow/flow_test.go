package flow

import (
	"slices"
	"testing"
)

// graphOf makes a graph of nodes named by strings from a table of edges.
func graphOf(entries []string, edges map[string][]string) *Graph[string] {
	return New(entries, func(n string) []string { return edges[n] })
}

// TestDominators: in a diamond, the top dominates everything and neither
// side dominates the bottom.
func TestDominators(t *testing.T) {
	t.Parallel()

	g := graphOf([]string{"A"}, map[string][]string{"A": {"B", "C"}, "B": {"D"}, "C": {"D"}, "X": {"D"}})

	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"A", "D", true}, {"B", "D", false}, {"C", "D", false}, {"D", "D", true}, {"X", "D", false}, {"A", "X", false},
	} {
		if got := g.Dominates(c.a, c.b); got != c.want {
			t.Errorf("Dominates(%s, %s) = %v, want %v", c.a, c.b, got, c.want)
		}
	}

	if d, ok := g.IDom("D"); !ok || d != "A" {
		t.Errorf("IDom(D) = %s, %v, want A", d, ok)
	}

	if _, ok := g.IDom("A"); ok {
		t.Error("the entry has an immediate dominator")
	}

	if g.Reachable("X") {
		t.Error("X, which nothing reaches, is reachable")
	}

	if got := g.Preds("D"); len(got) != 2 {
		t.Errorf("Preds(D) = %v, want B and C only", got)
	}
}

// TestNestedLoops: two loops, one inside the other, each with its header,
// latches, exits, and depth.
func TestNestedLoops(t *testing.T) {
	t.Parallel()

	// A; H1: if done goto Z; H2: if done goto L1; B; goto H2; L1: goto H1; Z.
	g := graphOf([]string{"A"}, map[string][]string{
		"A": {"H1"}, "H1": {"H2", "Z"}, "H2": {"B", "L1"}, "B": {"H2"}, "L1": {"H1"},
	})

	if len(g.Loops) != 2 {
		t.Fatalf("%d loops, want 2", len(g.Loops))
	}

	outer, inner := g.Loops[0], g.Loops[1]

	if outer.Header != "H1" || inner.Header != "H2" {
		t.Fatalf("headers %s and %s, want H1 and H2", outer.Header, inner.Header)
	}

	if inner.Parent != outer || inner.Depth != 2 || outer.Depth != 1 {
		t.Errorf("inner's parent %v, depths %d and %d", inner.Parent, outer.Depth, inner.Depth)
	}

	if !slices.Equal(inner.Latches, []string{"B"}) || !slices.Equal(outer.Latches, []string{"L1"}) {
		t.Errorf("latches %v and %v", outer.Latches, inner.Latches)
	}

	if !outer.Contains("B") || inner.Contains("L1") {
		t.Error("the loops' bodies are wrong")
	}

	if g.LoopOf("B") != inner || g.LoopOf("L1") != outer || g.LoopOf("Z") != nil {
		t.Error("LoopOf is wrong")
	}

	if len(outer.Exits) != 1 || outer.Exits[0] != (Edge[string]{"H1", "Z"}) {
		t.Errorf("outer's exits %v", outer.Exits)
	}
}

// TestIrreducible: a cycle with a second way in is no loop.
func TestIrreducible(t *testing.T) {
	t.Parallel()

	// Two entries, A and E, into a cycle B <-> C.
	g := graphOf([]string{"A", "E"}, map[string][]string{"A": {"B"}, "E": {"C"}, "B": {"C"}, "C": {"B"}})

	if len(g.Loops) != 0 || len(g.Irreducible) != 1 {
		t.Errorf("%d loops, %d irreducible edges; want 0 and 1", len(g.Loops), len(g.Irreducible))
	}
}

// TestReach is the set of nodes the entries reach.
func TestReach(t *testing.T) {
	t.Parallel()

	got := Reach([]string{"A"}, func(n string) []string { return map[string][]string{"A": {"B"}, "B": {"A"}, "C": {"A"}}[n] })
	if !got["A"] || !got["B"] || got["C"] {
		t.Errorf("Reach = %v", got)
	}
}
