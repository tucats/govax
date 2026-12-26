package ir

import "github.com/tucats/govax/internal/fortran/sema"

// maxWordLength is the most bytes a word can say: a descriptor's length, or
// the length MOVC3 takes.
const maxWordLength = 65535

// fieldMem is where a field reference's field is (section 2.2.5.2):
// the record's place, plus the offset of each field on the way down in its
// structure, plus, for each part with subscripts (an element of an array of
// records, an element of an array field), that element's offset, computed as
// an array element's is (mem) with the element's length as its size. So
// HISTORY(I).YEAR, with RECORD /DATE/ HISTORY(10) and YEAR at +2 in DATE's 4
// bytes, is at HISTORY + 2 + (I-1)*4.
//
// The constant parts of that are the place's offset. What isn't constant is a
// count of bytes, which the VAX's indexed mode can take only as a count of the
// field's own size, which it multiplies by: HISTORY+2-4[I] as a word, since
// 4*(I-1) bytes is 2*(I-1) words. A structure is packed (structure.go), so a
// length needn't be a multiple of a field's size; a place where one isn't is
// reached through its address, computed with the bytes as the index
// (MOVAB HISTORY+1-5[R0],R1, then (R1)): Decision 2 of docs/planning/PHASE-82 - FORTRAN
// DEC extensions.md. A CHARACTER field's place is a Byte place, whose index
// is a count of bytes already, as is a substructure's, which is bytes itself.
//
// A record that is a dummy argument is reached through its address. A dummy's
// place in the ordinary form says an offset as a count of its elements, which a
// field's offset needn't be, so the place here is a computed address too.
//
// The element of an adjustable array of records is at its A0, and the extents
// of its dimensions are in its descriptor (lowerbounds.go): its subscripts, each
// multiplied by the extents before it, are one count of records.
func (l *lowerer) fieldMem(e *sema.FieldRef) *Mem {
	return l.fieldPlace(e, true)
}

// fieldPlace is fieldMem's work. A field that is a pointer component
// (docs/planning/PHASE-107 - Fortran 90 pointers.md, finding 7) holds an
// address, not the rest of the reference: the place so far is that address's
// longword (a CHARACTER pointer's descriptor's POINTER), loaded, and the
// reference goes on from where it points, at an offset of 0. So
// HEAD%NEXT%VALUE, with HEAD a NODE whose NEXT is at +4 and VALUE at +0, is
//
//	MOVL   HEAD+4,R0            NEXT's address
//	MOVL   (R0),R1              its VALUE
//
// If target is false and the last field is a pointer, the place is the
// pointer's own storage instead (its longword, or a CHARACTER one's descriptor),
// a Long: what pointer assignment, NULLIFY, ASSOCIATED, and ALLOCATE work on
// (pointerStorage).
func (l *lowerer) fieldPlace(e *sema.FieldRef, target bool) *Mem {
	base := l.symbolMem(e.Sym)
	if base.Param != nil {
		base = &Mem{Ptr: &ArgPointer{base.Param}, T: base.T, Volatile: base.Volatile}
	}

	offset := base.Offset

	// parts are the subscripts' variable parts, each with the bytes one of it
	// moves the place.
	type part struct {
		v      Expr
		stride int
	}

	var parts []part

	element := func(subs []sema.Expr, dims []sema.Dim, size int) {
		multiplier := size

		for i, sub := range subs {
			v, k := l.checkedSubscript(l.expr(sub), e.Sym, dims, i)
			offset += (int(k) - dims[i].Lower) * multiplier

			if v != nil {
				parts = append(parts, part{v, multiplier})
			}

			multiplier *= dims[i].Extent()
		}
	}

	// finish is the place base+offset+parts as a place of type t, whose unit
	// is the bytes an index counts: indexed by the parts if each is a
	// multiple of it, else through the address computed with the bytes.
	finish := func(t Type, unit int) *Mem {
		scaled := true

		for _, p := range parts {
			scaled = scaled && p.stride%unit == 0
		}

		if !scaled {
			unit = 1
		}

		var index Expr

		for _, p := range parts {
			index = arith(Add, Long, index, arith(Mul, Long, p.v, LongConst(int32(p.stride/unit))))
		}

		m := *base
		m.Offset, m.Index = offset, index

		if scaled {
			m.T = t

			return &m
		}

		m.T = Byte

		return &Mem{Ptr: &Addr{&m}, T: t, Volatile: m.Volatile, Pointee: m.Pointee}
	}

	if c := l.adjustableOf(e.Sym); c != nil && e.Subs != nil && e.Sym.Strided() {
		// An assumed-shape array's elements are each its own strides apart
		// (lowershaped.go), which needn't be the type's size: the record is
		// at the address stridedElement computes.
		el := l.stridedElement(sema.NewElem(e.Sym, e.Subs, nil, e.NamePos), c)
		base = &Mem{Ptr: el.Ptr, T: Byte, Volatile: e.Sym.Volatile, Pointee: el.Pointee}
	} else if c != nil && e.Subs != nil {
		a0 := l.guardedElement(&Load{&Mem{Cell: c, Offset: A0Offset, T: Long}}, e.Sym, c)
		base = &Mem{Ptr: a0, T: Byte, Volatile: e.Sym.Volatile}
		v, k := split(l.adjustableIndex(e.Subs, e.Sym, c, nil))
		offset += int(k) * e.Sym.Struct.Size

		if v != nil {
			parts = append(parts, part{v, e.Sym.Struct.Size})
		}
	} else {
		element(e.Subs, e.Sym.Dims, e.Sym.Struct.Size)
	}

	for i, s := range e.Path {
		offset += s.Field.Offset

		if !s.Field.Pointer {
			element(s.Subs, s.Field.Dims, s.Field.ElementSize())

			continue
		}

		if i == len(e.Path)-1 && !target {
			return finish(Long, Long.Size())
		}

		// Go on at the pointer's target.
		if s.Field.Type.Kind == sema.Character && s.Field.Struct == nil {
			offset += PointerOffset
		}

		address := finish(Long, Long.Size())
		target := l.guardedAddress(&Load{address}, nil, ftnNotAssoc)
		base = &Mem{Ptr: target, T: Byte, Volatile: address.Volatile, Pointee: pointee(sema.FieldTargetType(s.Field))}
		offset, parts = 0, nil
	}

	t := l.typeOf(e.T)
	unit := t.Size()

	if e.T.Kind == sema.Character {
		unit = 1
	}

	return finish(t, unit)
}

// fieldArrayDescriptor is a class A descriptor of a whole array field (section
// 2.2.6's array name reference): an output or input list's item, an internal
// file, or a CHARACTER array field as an argument. Its elements' place and
// bounds are the field's.
func (l *lowerer) fieldArrayDescriptor(e *sema.FieldRef) *Mem {
	f := e.Field()
	d := &Descriptor{DType: l.dtypeOf(e.T), Class: ClassA, Length: e.T.Size}

	for _, dim := range f.Dims {
		d.Dims = append(d.Dims, Bound{Lower: dim.Lower, Upper: dim.Upper})
	}

	return l.describe(d, l.fieldMem(e))
}

// moveRecord lowers an aggregate assignment (section 3.4): the value's bytes
// moved to the target's, a CharMove of the record's length, which being one for
// both is a MOVC3. A MOVC3's length is a word, so a longer record goes in pieces,
// the two addresses computed once first, since a piece may change what a
// subscript depends on. A structure's union may let its two records overlap,
// which one MOVC3 allows for and pieces don't; that takes a record longer than
// 65,535 bytes overlapping itself, and is left undefined (ours).
func (l *lowerer) moveRecord(s *sema.Assign) {
	if l.recordsStore(s.Target) {
		l.recordStore(s.Target, s.Value, false)

		return
	}

	// A structure constructor none of whose values reads the target is built
	// there (lowerstruct.go).
	if v, ok := s.Value.(*sema.StructValue); ok && s.InPlace {
		l.buildRecord(l.mem(s.Target), v)

		return
	}

	// A function's value of a derived type, stored from R0 and R1 when one
	// instruction can (lowerresult.go).
	if f, ok := s.Value.(*sema.FuncRef); ok && !f.Pointer && l.assignResult(s.Target, f) {
		return
	}

	l.moveBytes(l.mem(s.Target), l.mem(s.Value), s.Target.Type().Size)

	// The move just written is of one whole record to another (a longer
	// record's pieces, through computed addresses, aren't marked).
	if n := len(l.cur.Stmts); n > 0 && s.Target.Type().Size <= maxWordLength {
		if m, ok := l.cur.Stmts[n-1].(*CharMove); ok {
			m.Whole = true
		}
	}
}

// moveBytes moves size bytes from src to dst, two Byte places, in pieces of
// at most a word's length.
func (l *lowerer) moveBytes(dst, src *Mem, size int) {
	if size <= maxWordLength {
		n := LongConst(int32(size))
		l.emit(&CharMove{origin: l.origin(), Dst: Text{dst, n}, Src: Text{src, n}})

		return
	}

	address := func(m *Mem) Expr {
		t := l.temp(Long)
		l.emit(&Assign{origin: l.origin(), Dst: t, Src: &Addr{m}})

		return &Load{t}
	}

	to, from := address(dst), address(src)

	for done := 0; done < size; done += maxWordLength {
		n := LongConst(int32(min(size-done, maxWordLength)))
		l.emit(&CharMove{origin: l.origin(), Dst: Text{&Mem{Ptr: to, Offset: done, T: Byte}, n}, Src: Text{&Mem{Ptr: from, Offset: done, T: Byte}, n}})
	}
}
