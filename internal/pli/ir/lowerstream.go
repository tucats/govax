package ir

import (
	"github.com/tucats/govax/internal/pli/sema"
)

// StateSize is how many bytes of the frame a GET or PUT statement's state
// takes while it runs (PHASE-128's A.4): GOVAX$PLIRTL's to use, from the
// statement's begin to its end, PLIRTL_STREAM.MAR's ST_ fields. In the
// frame, not in GOVAX$PLIRTL's data, so that a PUT in an ON-unit for a
// condition another PUT raised has a state of its own.
const StateSize = 96

// The bits of a stream statement's control longword, which PLIG$IO_BEGIN
// takes (PLIRTL_STREAM.MAR's CTL_ bits).
const (
	ctlPut    = 1 << 0 // PUT (else GET)
	ctlList   = 1 << 1 // LIST
	ctlEdit   = 1 << 2 // EDIT
	ctlString = 1 << 3 // STRING (else FILE)
	ctlSkip   = 1 << 4 // SKIP
	ctlLine   = 1 << 5 // LINE
	ctlPage   = 1 << 6 // PAGE
	ctlOption = 8      // OPTIONS' bits (sema's Opt...) from here
)

// stream lowers a GET or PUT statement (PHASE-128's A.4): PLIG$IO_BEGIN
// with the statement's state in the frame, its control, its file, and its
// positioning options' values (GOVAX$PLIRTL does them first, as 17.1.2.1
// says, wherever they were written); then a call per data item, its
// descriptor given (PLIG$IO_PUT, PLIG$IO_GET); then PLIG$IO_END. An array
// or structure is its elements or members in order.
func (l *lowerer) stream(s *sema.Stream) {
	state := l.temporary(Temporary, StateSize, "a GET or PUT statement's state")
	stateAddr := func() Value { return &Addr{Of: Mem{Slot: state}} }

	control := s.Options << ctlOption
	if !s.Get {
		control |= ctlPut
	}

	switch s.Mode {
	case sema.ListMode:
		control |= ctlList
	case sema.EditMode:
		control |= ctlEdit
	}

	var file Value = &Const{Value: 0, W: Long}
	if s.File != nil {
		file = l.long(s.File)
	}

	skip, line := Value(&Const{Value: 0, W: Long}), Value(&Const{Value: 0, W: Long})

	if s.Skip != nil {
		control |= ctlSkip
		skip = l.long(s.Skip)
	}

	if s.Line != nil {
		control |= ctlLine
		line = l.long(s.Line)
	}

	if s.Page {
		control |= ctlPage
	}

	var prompt Value = &Const{Value: 0, W: Long}
	if s.Prompt != nil {
		prompt = &Addr{Of: l.item(s.Prompt)}
	}

	zero := &Const{Value: 0, W: Long}

	l.add(&Call{Routine: IOBegin, Args: []Value{
		stateAddr(), &Const{Value: int64(control), W: Long}, file, skip, line, prompt, zero, zero,
	}})

	routine := IOPut
	if s.Get {
		routine = IOGet
	}

	outer, outerRoutine, outerField := l.ioState, l.ioRoutine, l.ioField
	l.ioState, l.ioRoutine = state, routine

	if s.Get {
		l.ioField = l.temporary(Temporary, 8, "a GET's field: its address and length")
	}

	l.streamItems(s.Items)

	l.ioState, l.ioRoutine, l.ioField = outer, outerRoutine, outerField

	l.add(&Call{Routine: IOEnd, Args: []Value{stateAddr()}})
}

// open lowers OPEN (16.1.2): PLIG$OPEN(file, attributes, title, line size,
// page size, environment, default name), the strings by descriptor (0 for
// none), the sizes as values (0 for none: the attributes' OpenLineSize and
// OpenPageSize say which were given).
func (l *lowerer) open(s *sema.Open) {
	zero := func() Value { return &Const{Value: 0, W: Long} }
	text := func(e sema.Expr) Value {
		if e == nil {
			return zero()
		}

		return &Addr{Of: l.item(e)}
	}
	long := func(e sema.Expr) Value {
		if e == nil {
			return zero()
		}

		return l.long(e)
	}

	l.add(&Call{Routine: OpenFile, Args: []Value{
		l.long(s.File), &Const{Value: int64(s.Attrs), W: Long}, text(s.Title),
		long(s.LineSize), long(s.PageSize), &Const{Value: int64(s.Env), W: Long}, text(s.DefaultName),
	}})
}

// closeFile lowers CLOSE (16.1.3): PLIG$CLOSE(file).
func (l *lowerer) closeFile(s *sema.Close) {
	l.add(&Call{Routine: CloseFile, Args: []Value{l.long(s.File)}})
}

// streamItems lowers a GET's or PUT's data items: a call each, with the
// statement's state (l.ioState) and the item's descriptor; an array or
// structure is its elements or members in order (10.1.5, 17.1.2.1); a
// repetitive item is its DO, whose body (sema's StreamItems) comes back
// here.
func (l *lowerer) streamItems(items []sema.Expr) {
	stateAddr := func() Value { return &Addr{Of: Mem{Slot: l.ioState}} }
	routine := l.ioRoutine

	for _, item := range items {
		if d, ok := item.(*sema.DataDo); ok {
			l.do(d.Do)

			continue
		}

		held := len(l.taken)

		if l.ioRoutine == IOGet {
			l.getTargets(item)
			l.giveBack(held)

			continue
		}

		switch r, _ := item.(*sema.Ref); {
		case plainArray(item):
			base := l.placeOf(r)
			l.eachElement(r.Sym.Array.Count, "each element of "+r.Sym.QualifiedName(), func(index Value) {
				at := l.streamItemAt(r.Sym.Type, l.nthElement(r.Sym, base, index))
				l.add(&Call{Routine: routine, Args: []Value{stateAddr(), &Addr{Of: at}}})
			})
		case isAggregate(item):
			l.eachScalar(item, func(at Mem, t sema.Type) {
				l.add(&Call{Routine: routine, Args: []Value{stateAddr(), &Addr{Of: l.streamItemAt(t, at)}}})
			})
		default:
			l.add(&Call{Routine: routine, Args: []Value{stateAddr(), &Addr{Of: l.item(item)}}})
		}

		l.giveBack(held)
	}
}

// streamItemAt is a GET's or PUT's item's descriptor at a place: itemAt's,
// but a picture's characters a numeric string (NU), which PUT LIST writes
// without apostrophes in any file (stringItem).
func (l *lowerer) streamItemAt(t sema.Type, at Mem) Mem {
	if t.Kind == sema.Picture {
		return l.framed(Descriptor{Class: ClassS, Dtype: DtypeNU, Length: t.Length}, at)
	}

	return l.itemAt(t, at)
}

// getTargets lowers a GET LIST's target (PHASE-128's A.8): for each
// scalar of it, an array's elements and a structure's members in order,
// PLIG$IO_GET finds the next field and gives its characters' address and
// count in the statement's field slot, and R0 1; then the field is
// assigned to the scalar as a CHARACTER value would be, converted to its
// type (storeHeld). R0 0, a null field or the file's end, leaves it as it
// was.
func (l *lowerer) getTargets(item sema.Expr) {
	each := func(at Mem, t sema.Type) {
		kind := 0
		if t.IsArithmetic() || t.Kind == sema.Picture {
			kind = 1
		}

		got := Mem{Slot: l.temporary(Temporary, 4, "a GET's answer")}
		l.add(&Call{Routine: IOGet, Args: []Value{
			&Addr{Of: Mem{Slot: l.ioState}}, &Addr{Of: Mem{Slot: l.ioField}}, &Const{Value: int64(kind), W: Long},
		}, Result: &got})

		assign := l.pending("a GET's field assigned")
		after := l.pending("after a GET's field")
		l.current.End = &Branch{If: &Cmp{Rel: Ne, Left: &Load{From: got, W: Long}, Right: &Const{Value: 0, W: Long}}, Then: assign, Else: after}

		l.place(assign)

		field := Text{
			At:     Mem{Slot: l.ioField, Deferred: true},
			Length: sema.MaxLength,
			Len:    &Load{From: Mem{Slot: l.ioField, Offset: 4}, W: Long},
		}
		l.storeHeld(at, t, held{text: field, isText: true, typ: sema.Type{Kind: sema.Character, Length: sema.MaxLength, Star: true}})

		l.place(after)
	}

	switch r, _ := item.(*sema.Ref); {
	case plainArray(item):
		base := l.placeOf(r)
		l.eachElement(r.Sym.Array.Count, "each element of "+r.Sym.QualifiedName(), func(index Value) {
			each(l.nthElement(r.Sym, base, index), r.Sym.Type)
		})
	case isAggregate(item):
		l.eachScalar(item, each)
	default:
		each(l.placeOf(item), item.Type())
	}
}
