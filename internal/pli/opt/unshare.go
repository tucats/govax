package opt

import "github.com/tucats/govax/internal/pli/ir"

// Unsharing: every statement gets value trees of its own.
//
// # Background, for a reader new to this
//
// A statement of the IR holds its expressions as trees of nodes: "the
// longword in slot T", "the sum of these two", and so on (ir.Value). A
// tree is reached through pointers, and nothing in Go stops two statements
// from pointing at the same node. Lowering does that where it is handy:
// for ABS(L) it makes one node, "T's value", and uses it in three
// statements,
//
//	T = L
//	if T < 0 then T = -T        the test and the negation read T
//	... T & 7 ...               and so does whatever uses the result
//
// which is perfectly good as long as nobody changes a node.
//
// The optimizer's passes change nodes in place: that is how a read of a
// slot becomes a constant, or a read of a register. For most changes it
// doesn't matter that the node is in two statements, because the change is
// right for both (every read of a temporary known to hold 5 is 5). It
// matters when the change is right for one of them only. The register
// allocator gives each life of a slot its own register (registers.go):
// in the example the first T, a copy of L, shares L's register, R6, and
// the negated T has another, R11. Rewriting "T = -T" changed its node to
// "R6", and with it, since it was the same node, the read in "T & 7",
// which should have become "R11": the program used L where it meant
// ABS(L). (One of the random programs of Phase 205 found this.)
//
// So before the passes run, and again before the register allocator,
// which depends on it most, each statement is replaced by a copy that
// shares no node with any other statement, or with itself. The passes
// that move or duplicate values copy them as they do (ir.CloneValue), so
// the trees stay apart afterwards; the second unsharing is there in case
// one forgets.

// unshare replaces each of routine r's statements and terminators with a
// copy whose values are its own. The blocks, slots, and constants they
// name are the same ones.
func unshare(r *ir.Routine) {
	fresh := &copier{}

	for _, b := range r.Blocks {
		for i, st := range b.Stmts {
			b.Stmts[i] = fresh.stmt(st)
		}

		if b.End != nil {
			b.End = fresh.term(b.End)
		}
	}
}
