package codegen

import (
	"github.com/tucats/govax/internal/dbgtable"
	"github.com/tucats/govax/internal/pli/ir"
)

// enter writes, before a block's code, the comments that tell the
// traceback whose code it is (ir.Inline, internal/dbgtable's InlineBegin):
// the stretches of code expanded in line that end where the block before
// it ended, and those that begin with this block.
//
// The blocks are written one after another, each either the routine's own
// code (scope nil) or inside one or more expansions, each within the one
// before: OUTER's call of MIDDLE expanded, and in it MIDDLE's call of
// INNER. Going from one block to the next, the expansions both are in
// stay open; the rest of the last block's are ended, innermost first, and
// the rest of this block's begun, outermost first.
func (g *routineGen) enter(scope *ir.Inline) {
	if scope == g.scope || g.survey != nil {
		return
	}

	// The chains, outermost first.
	chain := func(s *ir.Inline) []*ir.Inline {
		var list []*ir.Inline
		for ; s != nil; s = s.Parent {
			list = append([]*ir.Inline{s}, list...)
		}

		return list
	}

	was, now := chain(g.scope), chain(scope)

	same := 0
	for same < len(was) && same < len(now) && was[same] == now[same] {
		same++
	}

	var lines []string

	for range was[same:] {
		lines = append(lines, dbgtable.InlineEnd())
	}

	for _, s := range now[same:] {
		lines = append(lines, dbgtable.InlineBegin(s.Routine, s.Line))
	}

	g.code.AddText(lines)
	g.scope = scope
}
