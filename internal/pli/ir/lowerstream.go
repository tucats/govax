package ir

import (
	"github.com/tucats/govax/internal/pli/sema"
)

// PLIGRTL's print files' routines: LINENO, PAGENO, and PAGENO as a
// pseudovariable.
const (
	LinenoRtn    = "PLIG$LINENO"
	PagenoRtn    = "PLIG$PAGENO"
	SetPagenoRtn = "PLIG$SET_PAGENO"
)

// StateSize is how many bytes of the frame a GET or PUT statement's state
// takes while it runs (PHASE-128's A.4): PLIGRTL's to use, from the
// statement's begin to its end, PLIRTL_STREAM.MAR's ST_ fields. In the
// frame, not in PLIGRTL's data, so that a PUT in an ON-unit for a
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
	ctlData   = 1 << 7 // DATA (lowerdata.go)
	ctlOption = 8      // OPTIONS' bits (sema's Opt...) from here
)

// stream lowers a GET or PUT statement (PHASE-128's A.4): PLIG$IO_BEGIN
// with the statement's state in the frame, its control, its file, and its
// positioning options' values (PLIGRTL does them first, as 17.1.2.1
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
	case sema.DataMode:
		control |= ctlData
	}

	var file Value = &Const{Value: 0, W: Long}

	switch {
	case s.File != nil:
		file = l.long(s.File)
	case s.String != nil && s.Get:
		// GET STRING(e): the string's descriptor (17.2.3).
		control |= ctlString
		file = &Addr{Of: l.item(s.String)}
	case s.String != nil:
		// PUT STRING(v): the variable's, class VS for VARYING, whose
		// length PLIGRTL sets.
		control |= ctlString
		t := s.String.Type()
		at := l.placeOf(s.String)

		switch {
		case t.Varying && !t.Star:
			file = &Addr{Of: l.vsDescriptor(at, t, "PUT STRING's VARYING variable's descriptor")}
		default:
			file = &Addr{Of: l.textItem(l.textAt(at, t))}
		}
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

	var format, args Value = zero, zero
	if s.Mode == sema.EditMode {
		format, args = l.formatTable(s.Format)
	}

	l.add(&Call{Routine: IOBegin, Args: []Value{
		stateAddr(), &Const{Value: int64(control), W: Long}, file, skip, line, prompt, format, args,
	}})

	routine := IOPut
	if s.Get {
		routine = IOGet
	}

	outer, outerRoutine, outerField, outerData, outerEdit := l.ioState, l.ioRoutine, l.ioField, l.ioData, l.ioEdit
	l.ioState, l.ioRoutine, l.ioData, l.ioEdit = state, routine, s.Mode == sema.DataMode, s.Mode == sema.EditMode

	if s.Get {
		l.ioField = l.temporary(Temporary, 8, "a GET's field: its address and length")
	}

	if s.Get && s.Mode == sema.DataMode {
		l.getData(s.Names)
	} else {
		l.streamItems(s.Items)
	}

	l.ioState, l.ioRoutine, l.ioField, l.ioData, l.ioEdit = outer, outerRoutine, outerField, outerData, outerEdit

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
		l.envList(s.EnvList),
	}})
}

// closeFile lowers CLOSE (16.1.3): PLIG$CLOSE(file, environment).
func (l *lowerer) closeFile(s *sema.Close) {
	l.add(&Call{Routine: CloseFile, Args: []Value{l.long(s.File), l.envList(s.EnvList)}})
}

// envList is an OPEN's or a CLOSE's ENVIRONMENT list in the frame
// (PHASE-129's A.8), its address, or 0 for none: each option two
// longwords, its number and its value, evaluated now: a Boolean's or an
// integer's value, a protection string's descriptor's address, a
// variable's address; then a longword 0.
func (l *lowerer) envList(list []sema.EnvValue) Value {
	if len(list) == 0 {
		return &Const{Value: 0, W: Long}
	}

	slot := l.temporary(Temporary, 8*len(list)+4, "an ENVIRONMENT list")

	for i, v := range list {
		var value Value

		switch {
		case v.Var != nil:
			value = &Addr{Of: l.placeOf(v.Var)}
		case v.Kind == sema.EnvProt && v.Value != nil:
			value = &Addr{Of: l.item(v.Value)}
		case v.Kind == sema.EnvProt:
			d := l.descriptor(Descriptor{Class: ClassS, Dtype: DtypeT, Length: len(v.Text), Points: l.text(v.Text)})
			value = &Addr{Of: Mem{Datum: d}}
		case v.Value != nil:
			value = l.long(v.Value)
		default:
			value = &Const{Value: v.Int, W: Long}
		}

		l.add(&Assign{To: Mem{Slot: slot, Offset: 8 * i}, Value: &Const{Value: int64(v.Code), W: Long}})
		l.add(&Assign{To: Mem{Slot: slot, Offset: 8*i + 4}, Value: value})
	}

	l.add(&Assign{To: Mem{Slot: slot, Offset: 8 * len(list)}, Value: &Const{Value: 0, W: Long}})

	return &Addr{Of: Mem{Slot: slot}}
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

		if l.ioData && l.ioRoutine == IOPut {
			l.putData(item)
			l.giveBack(held)

			continue
		}

		if l.ioRoutine == IOGet {
			l.getTargets(item)
			l.giveBack(held)

			continue
		}

		put := func(desc Mem) { l.add(&Call{Routine: routine, Args: []Value{stateAddr(), &Addr{Of: desc}}}) }

		switch r, _ := item.(*sema.Ref); {
		case plainArray(item):
			l.eachArrayElement([]*sema.Ref{r}, nil, "each element of "+r.Sym.QualifiedName(), func(ats []Mem, _ Value, _ []Value) {
				l.putScalarAt(r.Sym.Type, ats[0], put)
			})
		case isAggregate(item):
			l.eachScalar(item, func(at Mem, t sema.Type) {
				l.putScalarAt(t, at, put)
			})
		case l.ioEdit && item.Type().IsComplex():
			l.putParts(item.Type(), l.complexPlace(item), put)
		default:
			put(l.item(item))
		}

		l.giveBack(held)
	}
}

// putScalarAt puts the scalar of type t at a place: its descriptor, or
// under EDIT a complex value's parts.
func (l *lowerer) putScalarAt(t sema.Type, at Mem, put func(Mem)) {
	if l.ioEdit && t.IsComplex() {
		l.putParts(t, at, put)

		return
	}

	put(l.streamItemAt(t, at))
}

// putParts puts a complex value of type t at a place under EDIT, its real
// part then its imaginary part, each as a real item matched to the next
// data format item (IBM's C item, two of them: sema's format.go), each
// computed into a temporary of its own as a real item's value is.
func (l *lowerer) putParts(t sema.Type, at Mem, put func(Mem)) {
	p := l.placedAt(at, t, nil)
	put(l.item(&sema.Part{Of: p}))
	put(l.item(&sema.Part{Of: p, Imag: true}))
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
	each := l.getScalar

	switch r, _ := item.(*sema.Ref); {
	case plainArray(item):
		l.eachArrayElement([]*sema.Ref{r}, nil, "each element of "+r.Sym.QualifiedName(), func(at []Mem, _ Value, _ []Value) {
			each(at[0], r.Sym.Type)
		})
	case isAggregate(item):
		l.eachScalar(item, each)
	default:
		each(l.placeOf(item), item.Type())
	}
}

// getScalar is one scalar's GET: PLIG$IO_GET's next field, assigned to
// the scalar at a place, of a type, converted to it, unless the field is
// null or the input has ended.
func (l *lowerer) getScalar(at Mem, t sema.Type) {
	if l.ioEdit && t.IsComplex() {
		// EDIT: the real part's field, then the imaginary part's, each
		// read by its own format item (IBM's C item).
		l.getScalar(at, t.Real())
		l.getScalar(imagPlace(at, t), t.Real())

		return
	}

	kind := 0
	if t.IsNumeric() || t.Kind == sema.Picture {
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

// formatTable is a format list compiled (PHASE-128's A.11): a FormatDatum
// in $PDATA, and the argument vector its entries' computed arguments are
// in, a slot of the frame filled now, every argument evaluated once, in
// order, before the statement's first item (govax's choice: IBM evaluates
// one each time its item is used). It returns both addresses (the vector
// 0 when nothing is computed).
func (l *lowerer) formatTable(items []*sema.FormatItem) (Value, Value) {
	var computed []sema.Expr

	var entries []FormatEntry

	arg := func(e *FormatEntry, i int, x sema.Expr) {
		given, vector := FormatArg1, FormatArg1Vector
		if i == 1 {
			given, vector = FormatArg2, FormatArg2Vector
		}

		e.Flags |= given

		if c, ok := x.(*sema.Const); ok && c.Value != nil && c.Value.IsInt64() {
			e.Args[i] = c.Value.Int64()

			return
		}

		e.Flags |= vector
		e.Args[i] = int64(len(computed))
		computed = append(computed, x)
	}

	var walk func(items []*sema.FormatItem)

	walk = func(items []*sema.FormatItem) {
		for _, item := range items {
			// A factor, or a group, is a group's start and end around it.
			grouped := item.Factor != nil || item.Kind == sema.FormatGroup
			start := len(entries)

			if grouped {
				e := FormatEntry{Kind: int(sema.FormatGroup)}

				if item.Factor != nil {
					arg(&e, 0, item.Factor)
				} else {
					e.Flags |= FormatArg1
					e.Args[0] = 1
				}

				entries = append(entries, e)
			}

			if item.Kind == sema.FormatGroup {
				walk(item.Group)
			} else {
				e := FormatEntry{Kind: int(item.Kind), Base: item.Base}

				for i, x := range item.Args {
					arg(&e, i, x)
				}

				if item.Kind == sema.FormatP {
					e.Picture = l.pictureBlock(item.Picture)
				}

				entries = append(entries, e)
			}

			if grouped {
				entries = append(entries, FormatEntry{Kind: int(sema.FormatGroupEnd)})
				entries[start].ToEnd = len(entries) - 1 - start
			}
		}
	}

	walk(items)
	entries = append(entries, FormatEntry{Kind: int(sema.FormatEnd)})

	datum := &Datum{Kind: FormatDatum, Entries: entries, Name: l.name("$K")}
	l.r.Data = append(l.r.Data, datum)

	var vector Value = &Const{Value: 0, W: Long}

	if len(computed) > 0 {
		slot := l.temporary(Temporary, 4*len(computed), "a format list's computed arguments")
		for i, x := range computed {
			l.add(&Assign{To: Mem{Slot: slot, Offset: 4 * i}, Value: l.long(x)})
		}

		vector = &Addr{Of: Mem{Slot: slot}}
	}

	return &Addr{Of: Mem{Datum: datum}}, vector
}
