package ir

import (
	"github.com/tucats/govax/internal/pli/sema"
)

// Structures (PHASE-121's A.7): a member's place is its major structure's
// slot at the member's offset (varMem), and an element of a member that is
// an array is found through the member's Array as any element is
// (elemMem). A whole aggregate (a structure, an array of them, or a member
// array of one) is copied as one block of storage, or walked a scalar at
// a time: given a scalar value, or written by PUT LIST.

// copyAggregate assigns one aggregate to another like it (10.1.4,
// 10.2.3): their storage, byte for byte, as one move. Neither is an
// unconnected array (sema has seen to it), so each is one block. A
// variable assigned to itself is left alone.
func (l *lowerer) copyAggregate(to, from sema.Expr) {
	if runTimeWhole(to) || runTimeWhole(from) {
		l.copyArray(to.(*sema.Ref), from.(*sema.Ref))

		return
	}

	size := sema.AggregateSize(to)
	if size == 0 {
		return
	}

	if t, ok := to.(*sema.Ref); ok {
		if f, ok := from.(*sema.Ref); ok && sameStorage(t, f) {
			return
		}
	}

	if bits, ok := unalignedBits(to); ok {
		l.copyBits(l.placeOf(to), l.placeOf(from), bits)

		return
	}

	l.add(&Move{To: Text{At: l.placeOf(to), Length: size}, From: Text{At: l.placeOf(from), Length: size}})
}

// sameStorage reports whether two references to whole variables are the
// same storage, so assigning one to the other does nothing: the same
// symbol, unless it is BASED, whose two references (Q->N and P->N) may be
// at two places.
func sameStorage(x, y *sema.Ref) bool {
	return x.Sym == y.Sym && x.Sym.Home() != sema.BasedHome
}

// unalignedBits is how many bits an aggregate of nothing but unaligned bit
// strings takes, inside a structure, and whether it is one: its bits share
// bytes with its neighbors', so it is copied bit by bit. (A whole array of
// bit strings that is no member has its bytes to itself.)
func unalignedBits(e sema.Expr) (int64, bool) {
	var sym *sema.Symbol

	count := int64(1)

	switch e := e.(type) {
	case *sema.Ref:
		sym = e.Sym
		if sym.Array != nil {
			count = sym.Array.Count
		}
	case *sema.Elem:
		sym = e.Sym
	default:
		return 0, false
	}

	if sym.Member == nil || !sym.Member.Unaligned {
		return 0, false
	}

	return sym.Member.Bits * count, true
}

// maxBitMove is the most bits one class UBS descriptor describes: its
// length is a word.
const maxBitMove = 32768

// copyBits copies n bits from one place to another, in pieces a descriptor
// can describe.
func (l *lowerer) copyBits(to, from Mem, n int64) {
	for done := int64(0); done < n; done += maxBitMove {
		piece := int(min(n-done, maxBitMove))
		skip := &Const{Value: done, W: Long}
		l.moveBits(bitStr{At: bitAt(to, skip), Length: piece}, bitStr{At: bitAt(from, skip), Length: piece})
	}
}

// dim is one dimension of a walk over an aggregate's elements: how many
// there are and the bytes from one to the next, or the bits, in a packed
// array of bit strings (bits).
type dim struct {
	extent, stride int64
	bits           bool
}

// eachScalar calls visit with the place and type of every scalar in an
// aggregate reference, in storage order: an array's elements in row-major
// order (10.1.5), a structure's base members in the order declared, and an
// array of structures each structure in turn, member by member (17.1.2.1).
// The places of an array's elements are its first element's, indexed by a
// count of bytes the loops around visit compute.
func (l *lowerer) eachScalar(e sema.Expr, visit func(at Mem, t sema.Type)) {
	switch e := e.(type) {
	case *sema.Ref:
		l.walk(e.Sym, l.symMem(e.Sym, e.Locator), allDims(e.Sym), visit)
	case *sema.Elem:
		l.walk(e.Sym, l.elemMem(e), nil, visit)
	}
}

// allDims are every dimension of a variable, inherited ones too.
func allDims(sym *sema.Symbol) []dim {
	if sym.Array == nil {
		return nil
	}

	dims := make([]dim, len(sym.Array.Bounds))

	for i := range dims {
		dims[i] = dim{sym.Array.Extent(i), sym.Array.Strides[i], sym.Array.Bits}
	}

	return dims
}

// ownDims are a member's own dimensions, the last of its Array's.
func ownDims(sym *sema.Symbol) []dim {
	dims := allDims(sym)

	return dims[len(dims)-sym.Member.Own:]
}

// walk visits the scalars of sym's storage at base: a loop over each of
// dims in turn, the leftmost outermost, then a structure's members, each
// at its offset from sym's, with its own dimensions.
func (l *lowerer) walk(sym *sema.Symbol, base Mem, dims []dim, visit func(Mem, sema.Type)) {
	if len(dims) > 0 {
		d := dims[0]

		l.eachElement(&Const{Value: d.extent, W: Long}, "each element of "+sym.QualifiedName(), func(index Value) {
			if d.bits {
				l.walk(sym, bitAt(base, &Op{Kind: Mul, Left: index, Right: &Const{Value: d.stride, W: Long}}), dims[1:], visit)

				return
			}

			l.walk(sym, offsetBy(base, index, d.stride), dims[1:], visit)
		})

		return
	}

	if !sym.IsStructure() {
		visit(base, sym.Type)

		return
	}

	for _, m := range sym.Member.Members {
		at := base
		delta := m.Member.Offset - sym.Member.Offset
		at.Offset += int(delta / 8)

		if delta%8 != 0 {
			at = bitAt(at, &Const{Value: delta % 8, W: Long})
		}

		var own []dim
		if m.Member.Own > 0 {
			own = ownDims(m)
		}

		l.walk(m, at, own, visit)
	}
}

// offsetBy is a place moved on by index times stride bytes, its index
// counting bytes.
func offsetBy(m Mem, index Value, stride int64) Mem {
	term := index
	if stride != 1 {
		term = &Op{Kind: Mul, Left: index, Right: &Const{Value: stride, W: Long}}
	}

	switch {
	case m.Index == nil:
		m.Index = term
	case m.Scale != 1:
		m.Index = &Op{Kind: Add, Left: &Op{Kind: Mul, Left: m.Index, Right: &Const{Value: int64(m.Scale), W: Long}}, Right: term}
	default:
		m.Index = &Op{Kind: Add, Left: m.Index, Right: term}
	}

	m.Scale = 1

	return m
}

// plainArray reports whether a reference is a whole array of scalars in
// one block of storage (not a member of an array of structures), whose
// elements are found by their number from its start.
func plainArray(e sema.Expr) bool {
	r, ok := e.(*sema.Ref)
	if !ok || r.Sym.Array == nil || r.Sym.Type.Kind == sema.Structure {
		return false
	}

	return r.Sym.Member == nil || r.Sym.Member.Own == len(r.Sym.Array.Bounds)
}

// isAggregate reports whether a reference is a whole array or a
// structure.
func isAggregate(e sema.Expr) bool {
	if r, ok := e.(*sema.Ref); ok && r.Sym.Array != nil {
		return true
	}

	return e.Type().Kind == sema.Structure
}
