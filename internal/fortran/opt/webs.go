package opt

import (
	"sort"
	"strconv"

	"github.com/tucats/govax/internal/fortran/ir"
)

// Webs: a variable's separate lives given cells of their own.
//
//	      SUM = 0.0
//	      DO 10 I = 1, N
//	   10 SUM = SUM + A(I)
//	      PRINT *, SUM*2.0
//	      SUM = 0.0
//	      DO 20 I = 1, M
//	   20 SUM = SUM + B(I)*X
//	      PRINT *, SUM*2.0
//
// The program has one SUM and one I, but each is used for two things that
// have nothing to do with each other. Nothing the first loop leaves in SUM
// is read by the second, which starts by storing 0.0 again. A compiler
// writer calls each such use a web, or a live range: a set of stores into a
// variable together with every read that can see what they stored.
//
// The register allocator (registers.go) gives a register to a whole cell
// for as long as the cell is in use. If SUM is one cell, it needs one
// register from the first store to the last read, and a register it can't
// have through the first loop (X isn't even in use there, but something
// else is) it can't have at all. Split into two cells, each web competes
// only with what is in use while it is, and each can be in a different
// register, or one in a register and the other in memory.
//
// # Which cells
//
// Only cells whose values can die (deadcode.go's "Which places can die"):
// the compiler's temporaries, and the program's scalar variables that
// nothing reads after the routine returns. Such a cell has no home that
// must hold its latest value, so its webs can be different cells. A
// variable that a later call may read (one live where the routine starts)
// has one home, and stays one cell.
//
// Every use of the cell must also be of the whole of it as a value: a read,
// a store, an index. A cell that is anywhere used in part, or through its
// address, is left alone, and so is one that shares its storage with another
// variable by EQUIVALENCE, which a store to the other variable changes.
//
// # Finding the webs
//
// For each store into the cell, the pass asks which reads it reaches: the
// classic "reaching definitions" analysis. A store reaches a point if some
// path from the store to the point has no other store into the cell on it.
// It is worked out forward over the blocks: what reaches a block's start is
// what reaches the end of any block that goes to it, and what reaches a
// block's end is the block's own last store, if it has one, or else what
// reached its start. A loop makes that circular, so it goes round until
// nothing changes.
//
// Then each read ties together every store that reaches it: they must all
// be the same cell, since the read can't know which one ran. Stores tied
// together, directly or through other reads, are one web (found with a
// union-find structure: each store starts as its own group, and tying two
// merges their groups).
//
// # The new cells
//
// The first web, in the order of the code, keeps the variable's own cell.
// Each other web gets a temporary, $W1, $W2, ..., which the storage map
// lists by the variable's name (ir.Cell.Of): "R8 is $W1: SUM".
//
// Webs runs just before Registers, after the passes that move and merge
// values, which make temporaries of their own.

// Webs is the pass.
func Webs(r *ir.Routine) {
	if len(r.Blocks) == 0 {
		return
	}

	// Nothing to do once registers have been given out: the pass serves the
	// allocator, which runs once (Registers).
	for _, c := range r.Cells {
		if c.Register != 0 {
			return
		}
	}

	d := newLiveness(r)
	d.solve()

	g := d.g
	expressions := ir.ExpressionBlocks(r)
	named := highestNamed(r, "$W")

	for i, c := range d.s.dying {
		// A value that lasts from one call to the next has one home.
		if d.exit[i] || c.Register != 0 || c.Size != c.T.Size() || c.T == ir.None {
			continue
		}

		if c.Kind != ir.VariableCell && c.Kind != ir.TempCell {
			continue
		}

		// A variable that shares storage with another (EQUIVALENCE) is
		// stored into by statements that don't name it.
		if d.s.overlapsAnother(c) {
			continue
		}

		w := &webs{r: r, g: g, cell: c}
		if !w.find(expressions) || w.count < 2 {
			continue
		}

		// Each web after the first gets a cell of its own.
		cells := make([]*ir.Cell, w.count)
		cells[0] = c

		for n := 1; n < w.count; n++ {
			named++
			cells[n] = newTemporary(r, "$W"+strconv.Itoa(named), c.T)
			cells[n].Of = c.Name

			if c.Of != "" {
				cells[n].Of = c.Of
			}
		}

		w.rewrite(cells)
	}
}

// webs is the analysis of one cell.
type webs struct {
	r    *ir.Routine
	g    *Graph
	cell *ir.Cell

	// defs are the statements that store into the cell, each with its block
	// and its place in the block, in the order of the code. A store's
	// number here is its name everywhere below.
	defs []webPoint

	// lastDef is the number of the last store in each block that has one,
	// and defAt the number of the store at a place.
	lastDef map[*ir.Block]int
	defAt   map[webPoint]int

	// does is what each statement of each block does with the cell, by
	// its number in the block (the terminator's is the last), looked up
	// once (uses) and kept.
	does map[*ir.Block][]webUse

	// in is which stores reach each block's start.
	in map[*ir.Block][]bool

	// parent is the union-find structure over the stores: a store's group
	// is found by following parent until a store is its own parent.
	parent []int

	// web is each store's web, numbered from 0 in the order of the code,
	// and count how many webs there are.
	web   []int
	count int
}

// webUse is what one statement does with the cell.
type webUse struct {
	reads, writes bool
}

// webPoint is a statement's place: its block, and its number among the
// block's statements (the terminator's is the number after the last).
type webPoint struct {
	block *ir.Block
	at    int
}

// uses reports what the statement or terminator at b's place at does with
// the cell: whether it reads it, whether it stores into it, and whether
// every mention is of the whole cell as a value (ok).
func (w *webs) uses(b *ir.Block, at int) (reads, writes, ok bool) {
	ok = true
	walk := memWalker{visit: func(m *ir.Mem, role memRole, _ bool) {
		if m.Cell != w.cell {
			return
		}

		switch {
		case !exact(m, w.cell.T) || role == roleAddress || role == roleText:
			ok = false
		case role == roleWrite:
			writes = true
		default:
			reads = true
		}
	}}

	if at == len(b.Stmts) {
		if b.End != nil {
			walk.terminator(b.End)
		}
	} else {
		walk.stmt(b.Stmts[at])
	}

	return reads, writes, ok
}

// find works out the cell's webs, and reports whether it could: false if
// the cell is used in a way the pass doesn't follow.
func (w *webs) find(expressions map[*ir.Block]bool) bool {
	w.lastDef = map[*ir.Block]int{}
	w.defAt = map[webPoint]int{}
	w.does = map[*ir.Block][]webUse{}

	// The stores, in the order of the code. Every block is looked at,
	// whether or not it can run, so that a use the pass doesn't follow is
	// seen wherever it is.
	for _, b := range w.r.Blocks {
		w.does[b] = make([]webUse, len(b.Stmts)+1)

		for at := 0; at <= len(b.Stmts); at++ {
			reads, writes, ok := w.uses(b, at)
			if !ok || ((reads || writes) && expressions[b]) {
				return false
			}

			w.does[b][at] = webUse{reads, writes}

			if writes {
				w.lastDef[b] = len(w.defs)
				w.defAt[webPoint{b, at}] = len(w.defs)
				w.defs = append(w.defs, webPoint{b, at})
			}
		}
	}

	if len(w.defs) < 2 {
		return false
	}

	// Which stores reach each block's start: round and round until
	// nothing changes.
	w.in = map[*ir.Block][]bool{}
	for _, b := range w.g.Order {
		w.in[b] = make([]bool, len(w.defs))
	}

	for changed := true; changed; {
		changed = false

		for _, b := range w.g.Order {
			for _, p := range w.g.Preds(b) {
				from, reachable := w.in[p]
				if !reachable {
					continue
				}

				// What leaves p: its own last store alone, or what came in.
				if last, has := w.lastDef[p]; has {
					if !w.in[b][last] {
						w.in[b][last], changed = true, true
					}

					continue
				}

				for n, reaches := range from {
					if reaches && !w.in[b][n] {
						w.in[b][n], changed = true, true
					}
				}
			}
		}
	}

	// Each read ties together the stores that reach it.
	w.parent = make([]int, len(w.defs))
	for n := range w.parent {
		w.parent[n] = n
	}

	for _, b := range w.g.Order {
		for at := 0; at <= len(b.Stmts); at++ {
			if !w.does[b][at].reads {
				continue
			}

			reaching := w.reaching(b, at)
			if len(reaching) == 0 {
				// A read no store reaches: the cell's value from before the
				// routine began, which liveness said can't be. Leave it.
				return false
			}

			for _, n := range reaching[1:] {
				w.parent[w.group(n)] = w.group(reaching[0])
			}
		}
	}

	// Number the groups in the order of their first stores.
	w.web = make([]int, len(w.defs))
	number := map[int]int{}

	for n := range w.defs {
		root := w.group(n)

		if _, seen := number[root]; !seen {
			number[root] = w.count
			w.count++
		}

		w.web[n] = number[root]
	}

	return true
}

// group is the store that stands for the group store n is in.
func (w *webs) group(n int) int {
	for w.parent[n] != n {
		n = w.parent[n]
	}

	return n
}

// reaching is the stores that reach the statement at b's place at: the
// last store before it in the block, if there is one, or else whatever
// reaches the block's start.
func (w *webs) reaching(b *ir.Block, at int) []int {
	for before := at - 1; before >= 0; before-- {
		if w.does[b][before].writes {
			return []int{w.defAt[webPoint{b, before}]}
		}
	}

	var list []int

	for n, reaches := range w.in[b] {
		if reaches {
			list = append(list, n)
		}
	}

	sort.Ints(list)

	return list
}

// rewrite makes each mention of the cell a mention of its web's cell.
func (w *webs) rewrite(cells []*ir.Cell) {
	// in is a copy of the place m in the cell to.
	in := func(m *ir.Mem, to *ir.Cell) *ir.Mem {
		n := *m
		n.Cell = to

		return &n
	}

	for _, b := range w.g.Order {
		for at := 0; at <= len(b.Stmts); at++ {
			reads, writes := w.does[b][at].reads, w.does[b][at].writes
			if !reads && !writes {
				continue
			}

			// The cell the statement reads, and the one it stores into: the
			// same unless it reads one web's value to start another
			// (K = K + 1, with nothing after it reading the old K's web).
			var read, written *ir.Cell

			if reads {
				read = cells[w.web[w.reaching(b, at)[0]]]
			}

			if writes {
				written = cells[w.web[w.defAt[webPoint{b, at}]]]
			}

			if read == nil {
				read = written
			}

			// Every mention becomes the read cell's, and then the place
			// stored into is put right.
			rep := &replacer{place: func(m *ir.Mem) *ir.Mem {
				if m.Cell == w.cell {
					return in(m, read)
				}

				return nil
			}}
			rep.rewrite(b, at, at)

			if written == nil || written == read {
				continue
			}

			switch st := b.Stmts[at].(type) {
			case *ir.Assign:
				st.Dst = in(st.Dst, written)

				// The value is no longer an operation on the place stored
				// into, which is what InPlace says.
				st.InPlace = false
			case *ir.Call:
				st.Result = in(st.Result, written)
			case *ir.StackAllocate:
				st.Dst = in(st.Dst, written)
			case *ir.StackMark:
				st.Dst = in(st.Dst, written)
			}
		}
	}
}
