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
	if sizedWhole(to) || sizedWhole(from) {
		l.copySized(to.(*sema.Ref).Sym, from.(*sema.Ref).Sym)

		return
	}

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

	l.add(&Move{To: Text{At: l.placeOf(to), Length: size}, From: Text{At: l.placeOf(from), Length: size}, Whole: true})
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
// there are, the bytes from one to the next, or the bits, in a packed
// array of bit strings (bits), and the lower bound (PUT DATA writes the
// subscripts). Each is a value: a constant, or, for a dimension whose
// bounds are known only when the program runs, a value read then.
type dim struct {
	extent, stride, lower Value
	bits                  bool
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
		l.walk(e.Sym, l.symMem(e.Sym, e.Locator), l.allDims(e.Sym, e.Locator), visit)
	case *sema.Elem:
		l.walk(e.Sym, l.elemMem(e), nil, visit)
	}
}

// allDims are every dimension of a variable, inherited ones too. Those an
// array of structures whose bounds are computed, or are * bounds, gives
// the names in it (Array.Owner's) are its shape now, each stride its
// stride in structures times the structure's size; the rest are
// constants.
func (l *lowerer) allDims(sym *sema.Symbol, locator sema.Expr) []dim {
	arr := sym.Array
	if arr == nil {
		return nil
	}

	dims := make([]dim, len(arr.Bounds))
	computed := 0

	if owner := arr.Owner; owner != nil && (arr.Dynamic || arr.Star) {
		computed = arr.Computed
		owned := &sema.Ref{Sym: owner, Locator: locator}
		lower, _, extent := l.arrayShape(owned)
		strides := l.elementStrides(owned)
		unit := &Const{Value: int64(owner.Type.Size()), W: Long}

		for k := range computed {
			dims[k] = dim{extent: extent[k], stride: &Op{Kind: Mul, Left: strides[k], Right: unit}, lower: lower[k]}
		}
	}

	for i := computed; i < len(dims); i++ {
		dims[i] = dim{
			extent: &Const{Value: arr.Extent(i), W: Long},
			stride: &Const{Value: arr.Strides[i], W: Long},
			lower:  &Const{Value: arr.Bounds[i].Lower, W: Long},
			bits:   arr.Bits,
		}
	}

	return dims
}

// ownDims are a member's own dimensions, the last of its Array's:
// constants, a member's own bounds being so.
func (l *lowerer) ownDims(sym *sema.Symbol) []dim {
	dims := l.allDims(sym, nil)

	return dims[len(dims)-sym.Member.Own:]
}

// walk visits the scalars of sym's storage at base: a loop over each of
// dims in turn, the leftmost outermost, then a structure's members, each
// at its offset from sym's, with its own dimensions.
func (l *lowerer) walk(sym *sema.Symbol, base Mem, dims []dim, visit func(Mem, sema.Type)) {
	if len(dims) > 0 {
		d := dims[0]

		l.eachElement(d.extent, "each element of "+sym.QualifiedName(), func(index Value) {
			if d.bits {
				l.walk(sym, bitAt(base, &Op{Kind: Mul, Left: index, Right: d.stride}), dims[1:], visit)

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
		var own []dim
		if m.Member.Own > 0 {
			own = l.ownDims(m)
		}

		l.walk(m, l.memberAt(sym, m, base), own, visit)
	}
}

// memberAt is a member m's place in its structure sym's at base: its
// offset from sym's, in bytes and then bits. A structure whose size is
// found when its block starts has one instance, and its members' places
// are their own (lowersized.go).
func (l *lowerer) memberAt(sym, m *sema.Symbol, base Mem) Mem {
	if sym.Member.Sized && sym.Array == nil {
		return l.varMem(m)
	}

	at := base
	delta := m.Member.Offset - sym.Member.Offset
	at.Offset += int(delta / 8)

	if delta%8 != 0 {
		at = bitAt(at, &Const{Value: delta % 8, W: Long})
	}

	return at
}

// offsetBy is a place moved on by index times stride bytes, its index
// counting bytes.
func offsetBy(m Mem, index, stride Value) Mem {
	term := index
	if c, ok := stride.(*Const); !ok || c.Value != 1 {
		term = &Op{Kind: Mul, Left: index, Right: stride}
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
