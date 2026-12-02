package ir

import "github.com/tucats/govax/internal/pli/sema"

// This file lowers IBM's array expressions (sema's arrayexpr.go, a govax
// extension): an ArrayAssign, target(i, j) = value(i, j) at each position,
// and an ArrayReduce, SUM and its family, an accumulator updated at each.
// Both are loops over an ArrayLoop's dimensions, the first outermost, each
// index in a slot of the frame that sema's Held values of its part read.

// arrayLoop lowers an array expression's loops around body: each looped
// dimension's index, held in its part's slot, running from the
// dimension's lower bound through its extent (arrayShape's, so bounds
// computed when the program runs are read then).
func (l *lowerer) arrayLoop(loop *sema.ArrayLoop, note string, body func()) {
	if l.helds == nil {
		l.helds = map[sema.HeldPart]Mem{}
	}

	lower, _, extent := l.arrayShape(&sema.Ref{Sym: loop.Sym, Locator: loop.Locator, Pos: loop.Pos})

	indexes := make([]Mem, len(loop.Dims))
	for k := range loop.Dims {
		indexes[k] = Mem{Slot: l.temporary(Temporary, 4, "an array expression's subscript")}
		l.helds[loop.Base+sema.HeldPart(k)] = indexes[k]
	}

	var nest func(k int)

	nest = func(k int) {
		if k == len(loop.Dims) {
			body()

			return
		}

		d := loop.Dims[k]

		l.eachElement(extent[d], note, func(offset Value) {
			l.add(&Assign{To: indexes[k], Value: &Op{Kind: Add, Left: lower[d], Right: offset}})
			nest(k + 1)
		})
	}

	nest(0)
}

// arrayAssign lowers an array assignment computed element by element:
// each element's assignment a statement of its own as to strings made on
// the stack, given back before the next.
func (l *lowerer) arrayAssign(s *sema.ArrayAssign) {
	l.arrayLoop(s.Loop, "an array assignment's elements", func() {
		l.withStack(func() { l.store(s.Target, s.Value) })
	})
}

// reduce lowers SUM, PROD, ANY, ALL, or POLY: its accumulators given
// their first values, then updated at each position of its loop, in
// order. It returns the place of its result, which the statement's
// temporaries hold until the statement ends.
func (l *lowerer) reduce(e *sema.ArrayReduce) Mem {
	if l.helds == nil {
		l.helds = map[sema.HeldPart]Mem{}
	}

	for _, init := range e.Inits {
		at := Mem{Slot: l.temporary(Temporary, init.T.Size(), "an array built-in's value so far")}
		l.helds[init.Part] = at
		l.store(&sema.Held{Part: init.Part, T: init.T}, init.Value)
	}

	l.arrayLoop(e.Loop, e.Fn+"'s elements", func() {
		for _, step := range e.Steps {
			l.store(&sema.Held{Part: step.Part, T: step.T}, step.Value)
		}
	})

	return l.placeOf(e.Result)
}

// hoistReduces computes the array built-ins in a test now, before its
// straight-line parts are built, and keeps their places for them to read
// (placeOf). A test is lowered once, where it runs (a DO's each pass), so
// they are computed each time it is.
func (l *lowerer) hoistReduces(e sema.Expr) {
	for _, r := range sema.Reduces(e) {
		l.reduced[r] = l.reduce(r)
	}
}
