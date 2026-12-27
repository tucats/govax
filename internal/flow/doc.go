// Package flow analyzes the control flow of a routine for the optimizers of the
// FORTRAN and PL/I compilers.
//
// An optimizer needs to know the paths that a program can take. It can move a
// computation out of a loop, for example, only if it knows where the loop is
// and how control enters it. This package answers those questions with a graph
// of the routine, its dominators, and its loops.
//
// The package is a leaf: it imports nothing from govax, and knows nothing of
// either language. The type [Graph] is generic. Its nodes can have any
// comparable type, and each compiler uses its own type of basic block. [New]
// builds a graph from the entries of the routine and a function that returns the
// successors of a block.
//
// # The graph
//
// A basic block is a run of instructions with one way in, at the top, and one
// way out, at the bottom. The blocks are the nodes of the graph. An edge goes
// from a block to each block that can run next. The analysis uses only this
// graph, and not the loops that the programmer wrote, because a GO TO back to an
// earlier label is as much a loop as a DO statement.
//
// A routine can have more than one entry. FORTRAN and PL/I have an ENTRY
// statement, and in PL/I a nested block can jump into the block around it. The
// caller must list every entry. An analysis that missed one would draw false
// conclusions about the code after it.
//
// Order lists the blocks in reverse postorder. Except where an edge closes a
// cycle, a block comes before its successors in this order. A pass that carries
// facts forward through the routine should visit the blocks in this order.
//
// # Dominators
//
// Block A dominates block B if every path from an entry to B goes through A. A
// pass can then rely on everything in A having run before B. Consider this
// graph, in which A tests a condition:
//
//	  A
//	 / \
//	B   C
//	 \ /
//	  D
//
// A dominates all the blocks. B does not dominate D, because the path through C
// avoids it. The closest dominator of a block is its immediate dominator
// ([Graph.IDom]), and the immediate dominators form a tree. The algorithm is
// from "A Simple, Fast Dominance Algorithm" by Cooper, Harvey, and Kennedy. It
// visits the blocks in reverse postorder and repeats until nothing changes.
//
// # Natural loops
//
// An edge from N to H is a back edge if H dominates N. The natural loop of the
// edge is H, called the header, and every block that can reach N without going
// through H. The header is the only way into the loop. That property makes a loop
// safe to optimize, because code placed just before the header runs once before
// the loop on every path into it.
//
// Two back edges to the same header form one loop. Two loops with different
// headers are either nested or have no block in common. A [Loop] records its
// blocks, its exits, and the loops around and inside it.
//
// A cycle can have a second way in, such as an ENTRY statement in the body of a
// loop. It is not a natural loop. Its edge is listed in Irreducible, and no loop
// is created for it. A pass must not move code out of such a cycle.
//
// # Use
//
// A graph describes the routine at the time of the call to New. A pass that
// changes the blocks must build a new graph. The callers are the opt packages of
// the two compilers, internal/fortran/opt and internal/pli/opt.
//
// The tests in flow_test.go draw small graphs and check the results.
// docs/planning/PHASE-131 - PLI optimizer.md records the design.
package flow
