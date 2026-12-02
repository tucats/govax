package ir

import (
	"math/big"

	"github.com/tucats/govax/internal/pli/sema"
)

// PUT DATA (docs/planning/PHASE-134 - PLI GET and PUT DATA.md, A.5 and
// A.8), govax's extension from IBM's PL/I, is PUT LIST with a name before
// each element: for every scalar the item holds, in PUT LIST's order,
//
//	PLIG$IO_PUT_NAME(state, name, n, s1, ..., sn)
//	PLIG$IO_PUT(state, descriptor)
//
// name a descriptor of the element's fully qualified name, a constant in
// $PDATA, and s1 to sn its subscripts' values, longwords, which
// GOVAX$PLIRTL writes as A(2,3)= before the value. A whole array's
// subscripts are the loops' counters plus each dimension's lower bound;
// an element's are its own subscripts' values, each computed once
// (sema.Shared) for the name and the element's address both.

// IOPutName is GOVAX$PLIRTL's routine for a PUT DATA item's name.
const IOPutName = "PLIG$IO_PUT_NAME"

// putData lowers one item of a PUT DATA: a scalar, an element, a whole
// array, or a structure (or an array of them), each of its scalars of a
// computational type written with its name. A repetitive item is its DO
// (streamItems).
func (l *lowerer) putData(item sema.Expr) {
	switch e := item.(type) {
	case *sema.Elem:
		subs := make([]sema.Expr, len(e.Subscripts))
		values := make([]Value, len(e.Subscripts))

		for i, s := range e.Subscripts {
			subs[i] = s
			if _, ok := s.(*sema.Const); !ok {
				subs[i] = &sema.Shared{Of: s}
			}

			values[i] = l.long(subs[i])
		}

		l.putDataScalar(e.Sym, values, l.streamItemAt(e.Sym.Type, l.placeOf(&sema.Elem{
			Sym: e.Sym, Subscripts: subs, Pos: e.Pos, Locator: e.Locator,
		})))
	case *sema.Ref:
		switch {
		case plainArray(e):
			l.putDataArray(e)
		case isAggregate(e):
			var dims []dataDim
			if e.Sym.Array != nil {
				dims = dataDims(e.Sym, allDims(e.Sym), len(e.Sym.Array.Bounds))
			}

			l.walkData(e.Sym, l.symMem(e.Sym, e.Locator), dims, nil)
		default:
			l.putDataScalar(e.Sym, nil, l.streamItemAt(e.Sym.Type, l.placeOf(e)))
		}
	}
}

// putDataScalar writes one scalar: its name and subscripts, then its
// value at a place.
func (l *lowerer) putDataScalar(sym *sema.Symbol, subs []Value, at Mem) {
	state := func() Value { return &Addr{Of: Mem{Slot: l.ioState}} }
	name := l.dataNameDesc(sym)

	args := []Value{state(), &Addr{Of: Mem{Datum: name}}, &Const{Value: int64(len(subs)), W: Long}}
	args = append(args, subs...)

	l.add(&Call{Routine: IOPutName, Args: args})
	l.add(&Call{Routine: IOPut, Args: []Value{state(), &Addr{Of: at}}})
}

// dataNameDesc is a descriptor, in $PDATA, of a variable's fully
// qualified name as the stream has it: IN.PRICE.RETAIL.
func (l *lowerer) dataNameDesc(sym *sema.Symbol) *Datum {
	name := sym.QualifiedName()

	return l.descriptor(Descriptor{Class: ClassS, Dtype: DtypeT, Length: len(name), Points: l.text(name)})
}

// putDataArray writes a whole array of scalars, its elements in storage
// order, which is row-major (10.1.5), as one loop over their numbers from
// the first; each element's subscripts are found from its number, the
// last dimension's varying fastest: subscript k is its dimension's lower
// bound plus the number, divided by the extents of the dimensions after
// k, modulo k's extent. The bounds are constants, or, for an array whose
// bounds are computed, read now as LBOUND and DIMENSION would be.
func (l *lowerer) putDataArray(r *sema.Ref) {
	n := len(r.Sym.Array.Bounds)
	lower := make([]Value, n)
	extent := make([]Value, n)

	for k := range n {
		lower[k], extent[k] = l.dataBounds(r, k)
	}

	base := l.placeOf(r)

	l.eachElement(l.elementCount(r), "each element of "+r.Sym.QualifiedName(), func(index Value) {
		subs := make([]Value, n)
		rest := index

		for k := n - 1; k >= 0; k-- {
			quotient := &Op{Kind: Div, Left: rest, Right: extent[k]}
			remainder := &Op{Kind: Sub, Left: rest, Right: &Op{Kind: Mul, Left: quotient, Right: extent[k]}}
			subs[k] = &Op{Kind: Add, Left: lower[k], Right: remainder}
			rest = quotient
		}

		if n == 1 {
			subs[0] = &Op{Kind: Add, Left: lower[0], Right: index}
		}

		l.putDataScalar(r.Sym, subs, l.streamItemAt(r.Sym.Type, l.nthElement(r.Sym, base, index)))
	})
}

// dataBounds is an array's dimension k's lower bound and extent: constants
// where they are, else what LBOUND and DIMENSION read now.
func (l *lowerer) dataBounds(r *sema.Ref, k int) (Value, Value) {
	if r.Sym.Array.ConstantDim(k) {
		b := r.Sym.Array.Bounds[k]

		return &Const{Value: b.Lower, W: Long}, &Const{Value: r.Sym.Array.Extent(k), W: Long}
	}

	dim := &sema.Const{T: sema.Binary(sema.MaxBinary), Value: big.NewInt(int64(k + 1))}
	at := func(fn sema.Fn) Value {
		v := l.temporary(Temporary, 4, "a dimension's bound, for PUT DATA's subscripts")
		l.add(&Assign{To: Mem{Slot: v}, Value: l.starBound(&sema.BuiltinCall{Fn: fn, Args: []sema.Expr{r, dim}})})

		return &Load{From: Mem{Slot: v}, W: Long}
	}

	return at(sema.FnLbound), at(sema.FnDimension)
}

// dataDim is a dimension of walkData's walk: walk's, and its lower bound.
type dataDim struct {
	dim
	lower int64
}

// dataDims are the last n of a symbol's dimensions (all of them, or a
// member's own), each with its lower bound, a constant: walkData's
// aggregates are those whose bounds are.
func dataDims(sym *sema.Symbol, dims []dim, n int) []dataDim {
	if sym.Array == nil {
		return nil
	}

	bounds := sym.Array.Bounds[len(sym.Array.Bounds)-n:]
	out := make([]dataDim, len(dims))

	for i, d := range dims {
		out[i] = dataDim{dim: d, lower: bounds[i].Lower}
	}

	return out
}

// walkData is eachScalar's walk (walk) for PUT DATA: the same order, a
// structure's members each in turn and an array of structures each
// structure in turn, keeping each scalar's subscripts, the counters of
// the loops around it plus their lower bounds, inherited ones first, so
// that ROWS(2).V(3) is written ROWS.V(2,3)=. A member of a type PUT DATA
// doesn't move (a POINTER, say) is left out, as sema left it out of the
// statement's names.
func (l *lowerer) walkData(sym *sema.Symbol, base Mem, dims []dataDim, subs []Value) {
	if len(dims) > 0 {
		d := dims[0]

		l.eachElement(&Const{Value: d.extent, W: Long}, "each element of "+sym.QualifiedName(), func(index Value) {
			here := append(append([]Value{}, subs...), &Op{Kind: Add, Left: &Const{Value: d.lower, W: Long}, Right: index})

			if d.bits {
				l.walkData(sym, bitAt(base, &Op{Kind: Mul, Left: index, Right: &Const{Value: d.stride, W: Long}}), dims[1:], here)

				return
			}

			l.walkData(sym, offsetBy(base, index, d.stride), dims[1:], here)
		})

		return
	}

	if !sym.IsStructure() {
		if dataComputational(sym.Type) {
			l.putDataScalar(sym, subs, l.streamItemAt(sym.Type, base))
		}

		return
	}

	for _, m := range sym.Member.Members {
		at := base
		delta := m.Member.Offset - sym.Member.Offset
		at.Offset += int(delta / 8)

		if delta%8 != 0 {
			at = bitAt(at, &Const{Value: delta % 8, W: Long})
		}

		var own []dataDim
		if m.Member.Own > 0 {
			own = dataDims(m, ownDims(m), m.Member.Own)
		}

		l.walkData(m, at, own, subs)
	}
}

// dataComputational reports whether GET DATA and PUT DATA move a value of
// a type: arithmetic, CHARACTER, BIT, or PICTURE.
func dataComputational(t sema.Type) bool {
	return t.IsArithmetic() || t.Kind == sema.Character || t.Kind == sema.Bit || t.Kind == sema.Picture
}
