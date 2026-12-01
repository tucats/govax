// Package flow is the control flow analysis both of govax's compilers'
// optimizers share (Decision 3 of docs/planning/PHASE-131 - PLI
// optimizer.md): a graph of a routine's basic blocks, its dominators, and
// its natural loops. It knows nothing of either language's IR. A graph is
// of any comparable node type, a compiler's *ir.Block, and is made from a
// function that names each node's successors.
//
// # The graph
//
// A routine's blocks are its nodes, and an edge goes from a block to each
// place its terminator can go. Every analysis starts here, never from the
// loops the source wrote, since a loop needn't be one: a GO TO back to an
// earlier label is as much a loop as any DO.
//
// A routine may have more than one way in: a FORTRAN or PL/I ENTRY
// statement, a PL/I statement a nested block reaches by a nonlocal GOTO.
// They all hang from one imaginary root, which precedes every entry, and
// an analysis that forgot one would reason about code from paths that
// aren't all its paths. The caller lists them.
//
// # Dominators
//
// Block A dominates block B if every path from the root to B goes through
// A. It is what lets a pass say "this has always run by the time we get
// here". Each block but the entries has an immediate dominator, the
// closest of those that dominate it, so they make a tree, found by the
// simple iteration of Cooper, Harvey, and Kennedy's "A Simple, Fast
// Dominance Algorithm": take the blocks in reverse postorder (a block
// before its successors, loops aside), and set each one's immediate
// dominator to the nearest common ancestor of what's known for its
// predecessors, until nothing changes.
//
// # Natural loops
//
// An edge from N to H is a back edge if H dominates N: control has to pass
// H to get to N, and N goes back to H. The natural loop of that edge is H
// and every block that can reach N without going through H. Since H
// dominates N, each of those blocks is dominated by H too, so H is the
// loop's only way in. That one way in is what makes a loop safe to work
// on: code put just before H runs once before the loop, on every path into
// it. A cycle with a second way in (an ENTRY statement in a loop's body)
// isn't a natural loop: its edge is listed as Irreducible, its blocks are
// in no loop for it, and no pass may move code out of it.
//
// Two back edges to one header are one loop. Any two loops with different
// headers are either nested or have no block in common.
package flow

import "slices"

// Edge is one way from a node to another.
type Edge[N comparable] struct {
	From, To N
}

// Graph is a routine's control flow graph, with its dominators and loops.
// It is a picture of the routine when it was made: a pass that changes the
// blocks makes a new one.
type Graph[N comparable] struct {
	// Entries are the ways into the routine, as New was given them.
	Entries []N

	// Order is every node reachable from an entry, in reverse postorder:
	// unless an edge closes a cycle, a node comes before the nodes it goes
	// to, which is the order a forward analysis wants. A node not here
	// can't run.
	Order []N

	// Loops are the natural loops, an outer loop before those inside it.
	Loops []*Loop[N]

	// Irreducible are the edges that close a cycle that isn't a natural
	// loop, one with a second way in.
	Irreducible []Edge[N]

	succs, preds map[N][]N
	number       map[N]int
	idom         map[N]N
	innermost    map[N]*Loop[N]
}

// Loop is a natural loop.
type Loop[N comparable] struct {
	// Header is the loop's only way in. Every node of the loop is
	// dominated by it.
	Header N

	// Blocks are the loop's nodes in the graph's Order, so the header is
	// first.
	Blocks []N

	// Latches are the nodes with an edge back to the header.
	Latches []N

	// Exits are the edges from a node in the loop to one outside.
	Exits []Edge[N]

	// Parent is the smallest loop this one is inside; nil for an outermost
	// loop. Children are the loops immediately inside this one.
	Parent   *Loop[N]
	Children []*Loop[N]

	// Depth is how many loops the loop is in, itself included: 1 for an
	// outermost loop.
	Depth int

	body map[N]bool
}

// Contains reports whether n is in the loop, or in a loop inside it.
func (l *Loop[N]) Contains(n N) bool { return l.body[n] }

// New makes the graph of the nodes the entries reach, each node's
// successors being succs(node).
func New[N comparable](entries []N, succs func(N) []N) *Graph[N] {
	g := &Graph[N]{
		Entries:   entries,
		succs:     map[N][]N{},
		preds:     map[N][]N{},
		number:    map[N]int{},
		idom:      map[N]N{},
		innermost: map[N]*Loop[N]{},
	}

	retreating := g.walk(succs)

	for _, n := range g.Order {
		for _, s := range g.succs[n] {
			g.preds[s] = append(g.preds[s], n)
		}
	}

	g.findDominators()
	g.findLoops(retreating)

	return g
}

// Reach is the set of nodes the entries reach.
func Reach[N comparable](entries []N, succs func(N) []N) map[N]bool {
	reached := map[N]bool{}

	var visit func(N)

	visit = func(n N) {
		if reached[n] {
			return
		}

		reached[n] = true

		for _, s := range succs(n) {
			visit(s)
		}
	}

	for _, n := range entries {
		visit(n)
	}

	return reached
}

// walk visits the graph depth first from the entries, setting Order, each
// node's number, and its successors, and returns the retreating edges,
// each of which goes back to a node still being visited: every cycle has
// at least one.
func (g *Graph[N]) walk(succs func(N) []N) []Edge[N] {
	var (
		post       []N
		retreating []Edge[N]
	)

	const (
		visiting = 1
		finished = 2
	)

	state := map[N]int{}

	var visit func(N)

	visit = func(n N) {
		state[n] = visiting
		g.succs[n] = succs(n)

		for _, s := range g.succs[n] {
			switch state[s] {
			case 0:
				visit(s)
			case visiting:
				retreating = append(retreating, Edge[N]{n, s})
			}
		}

		state[n] = finished

		post = append(post, n)
	}

	for _, n := range g.Entries {
		if state[n] == 0 {
			visit(n)
		}
	}

	g.Order = make([]N, len(post))

	for i, n := range post {
		place := len(post) - 1 - i
		g.Order[place] = n
		g.number[n] = place
	}

	return retreating
}

// findDominators sets each node's immediate dominator (the package
// comment). A node is known by its place in Order plus 1, 0 being the
// imaginary root, so that walking up the tree always goes to a smaller
// number.
func (g *Graph[N]) findDominators() {
	const root = 0

	entry := map[N]bool{}
	for _, n := range g.Entries {
		entry[n] = true
	}

	// doms[i] is what's known of node i's immediate dominator, -1 for
	// nothing yet.
	doms := make([]int, len(g.Order)+1)
	for i := range doms {
		doms[i] = -1
	}

	doms[root] = root

	common := func(a, b int) int {
		for a != b {
			for a > b {
				a = doms[a]
			}

			for b > a {
				b = doms[b]
			}
		}

		return a
	}

	for changed := true; changed; {
		changed = false

		for i, n := range g.Order {
			at, nearest := i+1, -1

			if entry[n] {
				nearest = root
			}

			for _, p := range g.preds[n] {
				m := g.number[p] + 1

				switch {
				case doms[m] == -1:
					// Not reached yet on this round: it says nothing so far.
				case nearest == -1:
					nearest = m
				default:
					nearest = common(nearest, m)
				}
			}

			if nearest != doms[at] {
				doms[at] = nearest
				changed = true
			}
		}
	}

	for i, n := range g.Order {
		if d := doms[i+1]; d != root {
			g.idom[n] = g.Order[d-1]
		}
	}
}

// findLoops sorts the retreating edges into back edges and the rest, and
// makes the loops of the back edges.
func (g *Graph[N]) findLoops(retreating []Edge[N]) {
	byHeader := map[N]*Loop[N]{}

	for _, e := range retreating {
		if !g.Dominates(e.To, e.From) {
			g.Irreducible = append(g.Irreducible, e)

			continue
		}

		l := byHeader[e.To]
		if l == nil {
			l = &Loop[N]{Header: e.To, body: map[N]bool{e.To: true}}
			byHeader[e.To] = l
		}

		l.Latches = append(l.Latches, e.From)
		g.addToLoop(l, e.From)
	}

	// In Order an outer loop's header comes before the headers of the
	// loops inside it, since it dominates them.
	for _, n := range g.Order {
		if l := byHeader[n]; l != nil {
			g.Loops = append(g.Loops, l)
		}
	}

	for _, l := range g.Loops {
		// The loop's parent is the innermost of the loops before it
		// holding its header: as they nest, that's the smallest one
		// holding all of it.
		if p := g.innermost[l.Header]; p != nil {
			l.Parent = p
			l.Depth = p.Depth
			p.Children = append(p.Children, l)
		}

		l.Depth++

		for _, n := range g.Order {
			if l.body[n] {
				l.Blocks = append(l.Blocks, n)
				g.innermost[n] = l

				for _, s := range g.succs[n] {
					if !l.body[s] {
						l.Exits = append(l.Exits, Edge[N]{n, s})
					}
				}
			}
		}
	}
}

// addToLoop adds n and everything that reaches n to loop l, walking
// predecessors back until they stop at nodes already in it, the header
// first among them.
func (g *Graph[N]) addToLoop(l *Loop[N], n N) {
	if l.body[n] {
		return
	}

	l.body[n] = true

	for _, p := range g.preds[n] {
		g.addToLoop(l, p)
	}
}

// Succs are the nodes n can go to.
func (g *Graph[N]) Succs(n N) []N { return g.succs[n] }

// Preds are the reachable nodes that can go to n. An entry may have some
// too.
func (g *Graph[N]) Preds(n N) []N { return g.preds[n] }

// Reachable reports whether n can run.
func (g *Graph[N]) Reachable(n N) bool {
	_, ok := g.number[n]

	return ok
}

// IsEntry reports whether n is one of the ways into the routine.
func (g *Graph[N]) IsEntry(n N) bool {
	return slices.Contains(g.Entries, n)
}

// IDom is n's immediate dominator, and false for a node only the
// imaginary root dominates, as an entry is, or one that can't run.
func (g *Graph[N]) IDom(n N) (N, bool) {
	d, ok := g.idom[n]

	return d, ok
}

// Dominates reports whether every path from an entry to b goes through a.
// A node dominates itself; a node that can't run neither dominates nor is
// dominated.
func (g *Graph[N]) Dominates(a, b N) bool {
	if !g.Reachable(a) || !g.Reachable(b) {
		return false
	}

	for {
		if a == b {
			return true
		}

		d, ok := g.idom[b]
		if !ok {
			return false
		}

		b = d
	}
}

// LoopOf is the smallest loop n is in, or nil.
func (g *Graph[N]) LoopOf(n N) *Loop[N] { return g.innermost[n] }
