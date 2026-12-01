package opt

import (
	"slices"

	"github.com/tucats/govax/internal/flow"
	"github.com/tucats/govax/internal/pli/ir"
)

// The control flow graph of a PL/I routine (internal/flow's, over its
// blocks), with every way in (Decision 1 of docs/planning/PHASE-131 - PLI
// optimizer.md):
//
//   - the first block, where a call of the procedure starts;
//   - each ENTRY statement's prologue (Routine.Entries), another place a
//     call can start;
//   - each exported block, which a nested block's nonlocal GOTO, or a
//     LABEL value an outer statement made, reaches by an unwind rather
//     than by an edge of this routine's graph;
//   - each block the routine makes a LABEL value of (SetLabel) that
//     nothing else reaches.
//
// A GOTO through a LABEL variable (JumpVia) may go to any block the
// routine has made a LABEL value of, the only places such a variable can
// hold a statement of this activation.

// Graph is a routine's graph.
type Graph = flow.Graph[*ir.Block]

// Loop is a natural loop of a routine.
type Loop = flow.Loop[*ir.Block]

// NewGraph makes routine r's graph.
func NewGraph(r *ir.Routine) *Graph {
	labelled := labelledBlocks(r)

	succs := func(b *ir.Block) []*ir.Block {
		list := ir.Successors(b.End)

		if _, ok := b.End.(*ir.JumpVia); ok {
			for _, l := range labelled {
				if !slices.Contains(list, l) {
					list = append(list, l)
				}
			}
		}

		return list
	}

	var entries []*ir.Block

	add := func(b *ir.Block) {
		if b != nil && !slices.Contains(entries, b) {
			entries = append(entries, b)
		}
	}

	if len(r.Blocks) > 0 {
		add(r.Blocks[0])
	}

	for _, e := range r.Entries {
		add(e.First)
	}

	for _, b := range r.Blocks {
		if b.Exported {
			add(b)
		}
	}

	reached := flow.Reach(entries, succs)

	for _, b := range labelled {
		if !reached[b] {
			add(b)
		}
	}

	return flow.New(entries, succs)
}

// labelledBlocks are the blocks the routine makes LABEL values of, each
// once.
func labelledBlocks(r *ir.Routine) []*ir.Block {
	var list []*ir.Block

	for _, b := range r.Blocks {
		for _, st := range b.Stmts {
			if set, ok := st.(*ir.SetLabel); ok && set.Routine == nil && !slices.Contains(list, set.Block) {
				list = append(list, set.Block)
			}
		}
	}

	return list
}
