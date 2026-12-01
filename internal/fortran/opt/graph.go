package opt

import (
	"slices"

	"github.com/tucats/govax/internal/flow"
	"github.com/tucats/govax/internal/fortran/ir"
)

// The control flow graph. A routine's blocks are its nodes, and an edge goes from
// a block to each place its terminator can go. Every other analysis starts here,
// never from the DO statements in the source, since a loop needn't be one:
//
//	   10 IF (A(I) .GE. X) GO TO 20
//	      I = I + 1
//	      GO TO 10
//	   20 ...
//
// is as much a loop as any DO, and a DO isn't always the simple shape it looks: the
// extended range of section 5.3.1.4 leaves the loop by GO TO and comes back (Decision 1
// of docs/planning/PHASE-84 - FORTRAN optimizer.md).
//
// # Every way in
//
// A routine has more than one way in, and an analysis that forgot one would
// reason about code from paths that aren't all its paths:
//
//	      SUBROUTINE S(N)
//	      K = 0
//	      ENTRY T(N)
//	      K = K + N
//
// A call of T arrives at the second assignment with no first assignment run. So
// the graph's Entries are the first block, each ENTRY statement's block, and the
// first block of each variable format expression, which FTNRTL calls in the middle
// of an I/O statement. They all hang from one imaginary root, which precedes
// every entry.
//
// An assigned GO TO goes wherever the variable says, and section 5.6.3 says of its
// list that it "does not affect statement execution". So
//
//	      ASSIGN 30 TO K
//	      GO TO K, (20)
//
// goes to 30. The edges of an IndirectJump are the blocks its list names and every
// block whose label the unit ASSIGNs, the only other places the variable can hold,
// since an ASSIGN and its GO TO must be in one unit. A block whose label is ASSIGNed
// where no jump could reach it counts as one more entry: its address is in use, and
// its code must stay.
//
// # Dominators
//
// Block A dominates block B if every path from the root to B goes through A. It is
// what lets a pass say "this has always run by the time we get here": in
//
//	      X = 1
//	      IF (L) Y = 2
//	      Z = 3
//
// the block with X = 1 dominates the one with Z = 3, and the one with Y = 2 doesn't.
// Each block but the entries has an immediate dominator, the closest of those that
// dominate it, so they make a tree. IDom is that tree, found by the simple iteration
// of Cooper, Harvey, and Kennedy's "A Simple, Fast Dominance Algorithm": take the
// blocks in reverse postorder (a block before its successors, loops aside), and set
// each one's immediate dominator to the nearest common ancestor of what's known for
// its predecessors, until nothing changes.

// The graph, its dominators, and its loops are internal/flow's, which the
// PL/I compiler's optimizer shares (Decision 3 of docs/planning/PHASE-131 -
// PLI optimizer.md); what is FORTRAN's is which blocks are its nodes'
// successors and which are ways in.

// Edge is one way from a block to another.
type Edge = flow.Edge[*ir.Block]

// Loop is a natural loop (loops.go).
type Loop = flow.Loop[*ir.Block]

// Graph is a routine's control flow graph, with its dominators and loops. It is a
// picture of the routine when it was made: a pass that changes the blocks makes a
// new one. Its Entries are the ways into the routine, the first block first; its
// Order is every block reachable from an entry, in reverse postorder; its Loops
// are the natural loops, an outer loop before those inside it; and its
// Irreducible are the edges that close a cycle that isn't a natural loop, one with
// a second way in: an ENTRY statement in a loop's body, say. The blocks of such a
// cycle are in no loop for it, and no pass may move code out of it.
type Graph struct {
	*flow.Graph[*ir.Block]

	// Routine is the routine the graph is of.
	Routine *ir.Routine
}

// NewGraph makes routine r's graph. A block data subprogram's has no blocks.
func NewGraph(r *ir.Routine) *Graph {
	if len(r.Blocks) == 0 {
		return &Graph{Graph: flow.New[*ir.Block](nil, nil), Routine: r}
	}

	assigned := assignedBlocks(r)

	succs := func(b *ir.Block) []*ir.Block {
		list := ir.Successors(b.End)

		if _, ok := b.End.(*ir.IndirectJump); ok {
			list = union(list, assigned)
		}

		return list
	}

	return &Graph{Graph: flow.New(findEntries(r, assigned, succs), succs), Routine: r}
}

// assignedBlocks are the blocks whose labels an ASSIGN in the routine takes, each
// once.
func assignedBlocks(r *ir.Routine) []*ir.Block {
	storage := &Storage{r: r}

	var list []*ir.Block

	for _, b := range r.Blocks {
		list = union(list, storage.BlockEffects(b).Labels)
	}

	return list
}

// union is list, then what's in more that isn't in it.
func union(list, more []*ir.Block) []*ir.Block {
	for _, b := range more {
		if !slices.Contains(list, b) {
			list = append(list, b)
		}
	}

	return list
}

// findEntries lists the routine's entries: the first block, the ENTRY statements',
// the variable format expressions', and any assigned block those don't reach.
func findEntries(r *ir.Routine, assigned []*ir.Block, succs func(*ir.Block) []*ir.Block) []*ir.Block {
	entries := union(nil, r.Blocks[:1])

	for _, e := range r.Entries {
		if e.First != nil {
			entries = union(entries, []*ir.Block{e.First})
		}
	}

	for _, v := range r.VFEs {
		entries = union(entries, v.Cases)
	}

	for _, b := range assigned {
		if !flow.Reach(entries, succs)[b] {
			entries = append(entries, b)
		}
	}

	return entries
}

// IDom is b's immediate dominator, or nil for a block only the imaginary root
// dominates, as an entry is, or one that can't run.
func (g *Graph) IDom(b *ir.Block) *ir.Block {
	d, _ := g.Graph.IDom(b)

	return d
}
