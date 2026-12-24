package ir

import (
	"slices"

	"github.com/tucats/govax/internal/pli/sema"
)

// Whole arrays of scalars walked an element at a time (PHASE-135's
// subtask 4): given a scalar, assigned another array, written by PUT, read
// by GET. An array of constant bounds, or of bounds computed at its
// block's entry or (BASED) at the reference, has its elements in
// row-major order, one after another (10.1.5), so one loop counts them
// and the n'th is n elements from the first. A parameter with * bounds
// has its argument's layout, which for more than one dimension may be
// FORTRAN's column-major one (lowerstar.go): its elements are found from
// their subscripts through its strides, so a walk that has one takes a
// loop per dimension, the first outermost, and each array's element from
// the subscripts' distances from their lower bounds.

// multiStar reports whether a whole array is a parameter with * bounds of
// more than one dimension, whose storage order is its argument's.
func multiStar(r *sema.Ref) bool {
	return r.Sym.Array.Star && len(r.Sym.Array.Bounds) > 1
}

// eachArrayElement walks whole arrays of one shape together (sema has seen
// to the shape) in row-major order, calling body with each one's element
// at the same position. bases are the arrays' places, nil to find them
// now. body has the position as an element number from the first (the
// one loop's), or as each dimension's distance from its lower bound (the
// loops' per dimension), the other nil.
func (l *lowerer) eachArrayElement(refs []*sema.Ref, bases []Mem, note string, body func(at []Mem, number Value, offsets []Value)) {
	if bases == nil {
		bases = make([]Mem, len(refs))
		for i, r := range refs {
			bases[i] = l.placeOf(r)
		}
	}

	ats := make([]Mem, len(refs))

	if !slices.ContainsFunc(refs, multiStar) {
		l.eachElement(l.elementCount(refs[0]), note, func(index Value) {
			for i, r := range refs {
				ats[i] = l.nthElement(r.Sym, bases[i], index)
			}

			body(ats, index, nil)
		})

		return
	}

	n := len(refs[0].Sym.Array.Bounds)
	_, _, extents := l.arrayShape(refs[0])

	strides := make([][]Value, len(refs))
	for i, r := range refs {
		strides[i] = l.elementStrides(r)
	}

	offsets := make([]Value, n)

	var loop func(k int)

	loop = func(k int) {
		if k < n {
			l.eachElement(extents[k], note, func(j Value) {
				offsets[k] = j
				loop(k + 1)
			})

			return
		}

		for i, r := range refs {
			var index Value

			for d := range n {
				term := Value(&Op{Kind: Mul, Left: offsets[d], Right: strides[i][d]})
				if index == nil {
					index = term
				} else {
					index = &Op{Kind: Add, Left: index, Right: term}
				}
			}

			ats[i] = l.nthElement(r.Sym, bases[i], index)
		}

		body(ats, nil, offsets)
	}

	loop(0)
}

// arrayShape is a whole array's bounds and extents now, a value for each
// dimension: constants; for an array whose bounds are computed at its
// block's entry, or a parameter with * bounds, its class A descriptor's
// (the bounds after the multipliers, lowerstar.go); for a BASED one, its
// bounds evaluated now.
func (l *lowerer) arrayShape(r *sema.Ref) (lower, upper, extent []Value) {
	arr := r.Sym.Array
	n := len(arr.Bounds)

	if arr.Dynamic && arr.AtReference {
		shape := l.basedShapeOf(arr.Owner, r.Locator)

		return shape.lower, shape.upper, shape.extent
	}

	lower, upper, extent = make([]Value, n), make([]Value, n), make([]Value, n)

	if !arr.Star && !arr.Dynamic {
		for k, b := range arr.Bounds {
			lower[k] = &Const{Value: b.Lower, W: Long}
			upper[k] = &Const{Value: b.Upper, W: Long}
			extent[k] = &Const{Value: arr.Extent(k), W: Long}
		}

		return lower, upper, extent
	}

	info := l.arrayInfo(r.Sym)

	for k := range n {
		lower[k] = &Load{From: l.descField(info, dscM1+4*n+8*k), W: Long}
		upper[k] = &Load{From: l.descField(info, dscM1+4*n+8*k+4), W: Long}
		extent[k] = &Load{From: l.descField(info, dscM1+4*k), W: Long}
	}

	return lower, upper, extent
}

// elementStrides are a whole array's strides counted in elements, for a
// walk by subscripts: a parameter with * bounds' own, found at its entry;
// for any other, row-major's, the last dimension's 1 and each to its left
// the one to its right times that dimension's extent, held in temporaries.
func (l *lowerer) elementStrides(r *sema.Ref) []Value {
	n := len(r.Sym.Array.Bounds)
	strides := make([]Value, n)

	if r.Sym.Array.Star {
		info := l.starInfo(r.Sym)
		for k := range n {
			strides[k] = &Load{From: l.at(info.strides[k]), W: Long}
		}

		return strides
	}

	_, _, extent := l.arrayShape(r)
	strides[n-1] = &Const{Value: 1, W: Long}

	for k := n - 2; k >= 0; k-- {
		slot := l.temporary(Temporary, 4, "a stride of "+r.Sym.Name+", in elements")
		l.add(&Assign{To: Mem{Slot: slot}, Value: &Op{Kind: Mul, Left: strides[k+1], Right: extent[k+1]}})
		strides[k] = &Load{From: Mem{Slot: slot}, W: Long}
	}

	return strides
}

// copyArray assigns one whole array of scalars to another of its type,
// or of structures to another of their shape, when either's bounds are
// known only when the program runs: an element at a time, in row-major
// order, a structure moved whole. Under /CHECK=BOUNDS each dimension's
// bounds are first compared, and a difference is the ERROR condition
// with the subscript range cause of that dimension (10.1.4 requires the
// same bounds; govax's choice of cause). An array assigned to itself is
// left alone.
func (l *lowerer) copyArray(to, from *sema.Ref) {
	if sameStorage(to, from) {
		return
	}

	if l.checking() {
		tl, tu, _ := l.arrayShape(to)
		fl, fu, _ := l.arrayShape(from)

		for k := range tl {
			low := l.checkedLong(tl[k], "a target's lower bound")
			high := l.checkedLong(tu[k], "a target's upper bound")
			l.checkRange(fl[k], low, low, subrangeCode(k))
			l.checkRange(fu[k], high, high, subrangeCode(k))
		}
	}

	size := to.Sym.Type.Size()

	l.eachArrayElement([]*sema.Ref{to, from}, nil, "each element of "+to.Sym.QualifiedName(), func(at []Mem, _ Value, _ []Value) {
		if starString(to.Sym) || starString(from.Sym) {
			// Strings of computed lengths, padded or cut to the target's.
			l.storeText(at[0], to.Sym.Type, l.textAt(at[1], from.Sym.Type))

			return
		}

		l.add(&Move{To: Text{At: at[0], Length: size}, From: Text{At: at[1], Length: size}, Whole: true})
	})
}

// runTimeWhole reports whether an expression is a whole array of scalars,
// or of structures, whose bounds are known only when the program runs
// (sema's runTimeAggregate, less the unconnected arrays no assignment
// copies).
func runTimeWhole(e sema.Expr) bool {
	r, ok := e.(*sema.Ref)
	if !ok || r.Sym.Array == nil || !r.Sym.Array.Dynamic && !r.Sym.Array.Star {
		return false
	}

	return plainArray(r) || r.Sym.Member != nil && r.Sym.Member.Major == r.Sym
}
