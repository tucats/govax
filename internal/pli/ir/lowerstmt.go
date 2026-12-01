package ir

import (
	"github.com/tucats/govax/internal/pli/sema"
)

// store assigns a value to a variable or an element: a character value
// moved, padded or cut to the target's length, or given a VARYING one with
// its length (12.1, storeString, which takes SUBSTR as a target too); a bit
// string inserted or moved, padded with zeros or cut (storeBits, SUBSTR
// too); a FIXED DECIMAL one
// computed into it or shifted to its scale (storeDecimal); a FLOAT one
// computed into it or converted to its format (storeFloat); a FIXED BINARY
// one moved to the target's scale (lowerbinary.go) and converted to its
// width.
func (l *lowerer) store(target sema.Expr, e sema.Expr) {
	switch target.Type().Kind {
	case sema.Character:
		l.storeString(target, e)

		return
	case sema.Bit:
		l.storeBits(target, e)

		return
	case sema.Picture:
		l.storePicture(target, e)

		return
	}

	to := l.placeOf(target)
	t := target.Type()

	switch t.Kind {
	case sema.FixedDecimal:
		l.storeDecimal(target, to, t, e)

		return
	case sema.FloatBinary, sema.FloatDecimal:
		l.storeFloat(to, t, e)

		return
	}

	if e.Type().Scale != t.Scale {
		l.add(&Assign{To: to, Value: narrowed(l.binaryAt(e, t.Scale), WidthOf(t))})

		return
	}

	l.add(&Assign{To: to, Value: l.valueAt(e, WidthOf(t))})
}

// assign lowers an assignment. An aggregate as the value is copied into
// each target, an aggregate like it (10.1.4, 10.2.3). Otherwise one target
// that isn't an aggregate is given the value directly; with several
// targets, or an aggregate given a scalar, the value is computed once
// (12.1, holdValue) and each target, or each element or base member, given
// it with its own conversion. Assigning a scalar variable to itself
// changes nothing, so storing it in one target can't change what the next
// one gets, and such a store is left out.
func (l *lowerer) assign(s *sema.Assign) {
	if isAggregate(s.Value) {
		for _, t := range s.Targets {
			l.copyAggregate(t, s.Value)
		}

		return
	}

	if len(s.Targets) == 1 && !isAggregate(s.Targets[0]) {
		l.store(s.Targets[0], s.Value)

		return
	}

	h := l.holdValue(s.Value)
	value, _ := s.Value.(*sema.Ref)

	for _, t := range s.Targets {
		r, isRef := t.(*sema.Ref)

		switch {
		case plainArray(t):
			l.fillArray(r.Sym, h)
		case isAggregate(t):
			l.eachScalar(t, func(at Mem, typ sema.Type) {
				l.storeHeld(at, typ, h)
			})
		case isRef && value != nil && r.Sym == value.Sym:
			// A scalar given itself.
		default:
			l.storeHeld(l.placeOf(t), t.Type(), h)
		}
	}
}

// ifStmt lowers IF test THEN action [ELSE action] (14.4): a branch to the
// THEN action's block or to the ELSE action's, each going on after the IF.
func (l *lowerer) ifStmt(s *sema.If) {
	then := l.pending("IF's THEN")
	after := l.pending("after the IF")
	otherwise := after

	if s.Else != nil {
		otherwise = l.pending("IF's ELSE")
	}

	l.branch(s.Test, then, otherwise)

	l.place(then)
	l.statement(s.Then)

	if s.Else != nil {
		l.jumpTo(after)
		l.place(otherwise)
		l.statement(s.Else)
	}

	l.place(after)
}

// do lowers a DO group of any kind.
func (l *lowerer) do(s *sema.Do) {
	body := "DO's body"
	if s.Label != "" {
		body = s.Label + "'s body"
	}

	switch s.Kind {
	case sema.DoGroup:
		// 14.1.1: the statements, once.
		l.statements(s.Body)
		l.add(&Line{Pos: s.EndPos})
	case sema.DoWhile:
		l.doWhile(s, body)
	case sema.DoControlled:
		l.controlled(s, body)
	}
}

// doWhile lowers DO WHILE (test); ... END; (14.1.2): the test before each
// pass, the group's end going back to it.
func (l *lowerer) doWhile(s *sema.Do, note string) {
	test := l.pending("DO WHILE's test")
	body := l.pending(note)
	after := l.pending("after the DO")

	l.place(test)
	l.branch(s.While, body, after)

	l.place(body)
	l.statements(s.Body)
	l.add(&Line{Pos: s.EndPos})
	l.jumpTo(test)

	l.place(after)
}

// controlled lowers DO v = start [TO limit] [BY step]; ... END; by the
// expansion Part A's A.4 gives (14.1.4, with IBM's order): the start, the
// limit, and the step evaluated once, the start first, then the variable
// set; before each pass the variable compared with the limit by the step's
// sign; after each pass the step added to it, converted to its width (so a
// step past its storage is FIXEDOVERFLOW). After the loop the variable
// holds the first value out of range.
//
// A constant needs no temporary, and its sign makes the test one
// comparison. Without TO or BY the group runs once (14.1.4: "there is no
// TO or BY expression to change the value of the variable"); with BY but no
// TO it runs until something leaves it.
func (l *lowerer) controlled(s *sema.Do, note string) {
	if t := s.Var.Type; s.Next != nil || t.Kind != sema.FixedBinary || t.Scale != 0 {
		l.generalDo(s, note)

		return
	}

	w := WidthOf(s.Var.Type)
	varMem := l.varMem(s.Var)

	var held []*Slot

	// once holds an expression's value until the loop ends, unless it is a
	// constant.
	once := func(e sema.Expr) Value {
		if c, ok := e.(*sema.Const); ok {
			return &Const{Value: constValue(c), W: Long}
		}

		slot := l.hold(Control, 4, "a controlled DO's start, limit, or step")
		held = append(held, slot)
		l.add(&Assign{To: Mem{Slot: slot}, Value: l.long(e)})

		return &Load{From: Mem{Slot: slot}, W: Long}
	}

	// The start goes into the variable after the limit and step are
	// evaluated, since they may use the variable's value before the loop:
	// DO I = I+1 TO I*2. So a start that isn't constant is held too when
	// there is a limit or step to evaluate after it.
	_, startConst := s.Start.(*sema.Const)
	_, toConst := s.To.(*sema.Const)
	_, byConst := s.By.(*sema.Const)
	later := (s.To != nil && !toConst) || (s.By != nil && !byConst)

	var start Value
	if !startConst && later {
		start = narrowed(once(s.Start), w)
	}

	var limit, step Value

	parts := []func(){
		func() {
			if s.To != nil {
				limit = once(s.To)
			}
		},
		func() {
			if s.By != nil {
				step = once(s.By)
			}
		},
	}

	if s.ByBeforeTo {
		parts[0], parts[1] = parts[1], parts[0]
	}

	for _, part := range parts {
		part()
	}

	if start == nil {
		start = l.valueAt(s.Start, w)
	}

	l.add(&Assign{To: varMem, Value: start})

	if step == nil {
		step = &Const{Value: 1, W: Long}
	}

	value := func() Value {
		return narrowed(&Load{From: varMem, W: w}, Long)
	}

	if s.To == nil && s.By == nil {
		l.statements(s.Body)
		l.add(&Line{Pos: s.EndPos})

		return
	}

	// With no limit there is no test: the step goes back to the body.
	body := l.pending(note)
	after := l.pending("after the DO")
	test := body

	if limit != nil {
		test = l.pending("DO's test")
		l.place(test)
		l.current.End = &Branch{If: inRange(value, limit, step), Then: body, Else: after}
	}

	l.place(body)
	l.statements(s.Body)

	l.add(&Line{Pos: s.EndPos})
	l.add(&Assign{To: varMem, Value: narrowed(&Op{Kind: Add, Left: value(), Right: step}, w)})
	l.jumpTo(test)

	l.place(after)

	for _, slot := range held {
		l.release(slot)
	}
}

// generalDo lowers a controlled DO whose variable isn't FIXED BINARY(p) or
// whose parts aren't all integers, by the same expansion in PL/I's own
// types (sema's generalDo): the limit and step that aren't constants held
// in temporaries of their types (the Held values sema's Test and Next
// read), in the order written, after the start, which is held too (in a
// temporary of the variable's type) when the parts after it may read the
// variable; then the variable set; the test before each pass; the
// variable given Next after it.
func (l *lowerer) generalDo(s *sema.Do, note string) {
	v := &sema.Ref{Sym: s.Var}
	l.helds = map[sema.HeldPart]Mem{}

	var held []*Slot

	// hold computes e, of type t, into a new slot until the loop ends: the
	// place of the Held value part.
	hold := func(part sema.HeldPart, e sema.Expr, t sema.Type) {
		slot := l.hold(Control, t.Size(), "a controlled DO's start, limit, or step")
		held = append(held, slot)
		l.helds[part] = Mem{Slot: slot}
		l.store(&sema.Held{Part: part, T: t}, e)
	}

	_, startConst := s.Start.(*sema.Const)
	_, toConst := s.To.(*sema.Const)
	_, byConst := s.By.(*sema.Const)
	later := (s.To != nil && !toConst) || (s.By != nil && !byConst)
	start := s.Start

	if !startConst && later {
		hold(sema.HeldStart, s.Start, s.Var.Type)
		start = &sema.Held{Part: sema.HeldStart, T: s.Var.Type}
	}

	parts := []func(){
		func() {
			if s.To != nil && !toConst {
				hold(sema.HeldLimit, s.To, s.To.Type())
			}
		},
		func() {
			if s.By != nil && !byConst {
				hold(sema.HeldStep, s.By, s.By.Type())
			}
		},
	}

	if s.ByBeforeTo {
		parts[0], parts[1] = parts[1], parts[0]
	}

	for _, part := range parts {
		part()
	}

	l.store(v, start)

	if s.To == nil && s.By == nil {
		l.statements(s.Body)
		l.add(&Line{Pos: s.EndPos})

		return
	}

	body := l.pending(note)
	after := l.pending("after the DO")
	test := body

	if s.Test != nil {
		test = l.pending("DO's test")
		l.place(test)
		l.branch(s.Test, body, after)
	}

	l.place(body)

	// The body may hold a DO of its own: its held values are its own.
	saved := l.helds
	l.statements(s.Body)
	l.helds = saved

	l.add(&Line{Pos: s.EndPos})
	l.store(v, s.Next)
	l.jumpTo(test)

	l.place(after)

	for _, slot := range held {
		l.release(slot)
	}
}

// inRange is the condition for another pass of a controlled DO: the
// variable at most the limit for a step of 0 or more, at least the limit
// for a negative step (A.4). A constant step's sign is known now.
func inRange(value func() Value, limit, step Value) Cond {
	if c, ok := step.(*Const); ok {
		if c.Value >= 0 {
			return &Cmp{Rel: Le, Left: value(), Right: limit}
		}

		return &Cmp{Rel: Ge, Left: value(), Right: limit}
	}

	zero := &Const{Value: 0, W: Long}

	return &Or{
		Left:  &And{Left: &Cmp{Rel: Ge, Left: step, Right: zero}, Right: &Cmp{Rel: Le, Left: value(), Right: limit}},
		Right: &And{Left: &Cmp{Rel: Lt, Left: step, Right: zero}, Right: &Cmp{Rel: Ge, Left: value(), Right: limit}},
	}
}

// put lowers PUT [SKIP[(n)]] [LIST(items)] to SYSPRINT as GOVAX$PLIRTL's
// calls (Part A's A.7): PLIG$PUT_BEGIN with the statement's control block,
// which does the SKIP (17.1.2: before any item, wherever it was written);
// PLIG$PUT_ITEM with each item's descriptor; PLIG$PUT_END.
func (l *lowerer) put(s *sema.Put) {
	l.add(&Call{Routine: PutBegin, Args: []Value{&Addr{Of: Mem{Datum: l.control(s.Skip)}}}})

	for _, item := range s.Items {
		held := len(l.taken)

		switch r, _ := item.(*sema.Ref); {
		case plainArray(item):
			// A whole array, an element at a time (10.1.5).
			l.eachElement(r.Sym.Array.Count, "each element of "+r.Sym.QualifiedName(), func(index Value) {
				at := l.itemAt(r.Sym.Type, l.nthElement(r.Sym, index))
				l.add(&Call{Routine: PutItem, Args: []Value{&Addr{Of: at}}})
			})
		case isAggregate(item):
			// A structure, or an array of them or of a member, a scalar at
			// a time (17.1.2.1).
			l.eachScalar(item, func(at Mem, t sema.Type) {
				l.add(&Call{Routine: PutItem, Args: []Value{&Addr{Of: l.itemAt(t, at)}}})
			})
		default:
			l.add(&Call{Routine: PutItem, Args: []Value{&Addr{Of: l.item(item)}}})
		}

		l.giveBack(held)
	}

	l.add(&Call{Routine: PutEnd})
}

// item is a LIST item's descriptor (A.7): class S of text for a CHARACTER
// value; class SD for a FIXED one, its digits the precision that sets the
// item's width in the line (A.5.2), of a byte, word, or longword for a
// binary value and packed for a decimal one, with its scale (decimalItem).
// What is in $PDATA is
// described there; what is in the frame needs a descriptor in the frame,
// copied from a prototype and given the address at each use (so a
// recursive activation can't see another's, FORTRAN's Phase 89 rule). A
// binary expression is computed into a temporary first.
func (l *lowerer) item(e sema.Expr) Mem {
	t := e.Type()

	switch t.Kind {
	case sema.Bit:
		return l.bitItem(e)
	case sema.Picture:
		// Its characters (17.1.2.4, A.3.2).
		return l.textItem(l.textOf(e))
	case sema.Character:
		d := Descriptor{Class: ClassS, Dtype: DtypeT, Length: t.Length}

		if c, ok := e.(*sema.Const); ok {
			d.Points = l.text(c.Text)

			return Mem{Datum: l.descriptor(d)}
		}

		return l.textItem(l.textOf(e))
	case sema.FixedDecimal:
		d := decimalItem(t)

		switch x := e.(type) {
		case *sema.Const:
			d.Points = l.packed(x.Value, t.Precision)

			return Mem{Datum: l.descriptor(d)}
		case *sema.Ref, *sema.Elem:
			return l.framed(d, l.placeOf(e))
		}

		temp := l.packedTemp(t.Precision)

		return l.framed(d, l.decInto(e, &temp).At)
	case sema.FloatBinary, sema.FloatDecimal:
		d := floatItem(t)

		switch x := e.(type) {
		case *sema.Const:
			d.Points = l.floatDatum(x, t.Format)

			return Mem{Datum: l.descriptor(d)}
		case *sema.Ref, *sema.Elem:
			return l.framed(d, l.placeOf(e))
		}

		temp := l.floatTemp(t.Format)

		return l.framed(d, l.fltInto(e, &temp).At)
	}

	d := binaryItem(t, Long)

	switch e := e.(type) {
	case *sema.Const:
		d.Points = l.longDatum(constValue(e))

		return Mem{Datum: l.descriptor(d)}
	case *sema.Ref, *sema.Elem:
		// A VALUE variable has no place: its value goes in a temporary.
		if symbolic(e) == nil {
			return l.itemAt(t, l.placeOf(e))
		}
	}

	temp := l.temporary(Temporary, 4, "a value for a statement")
	l.add(&Assign{To: Mem{Slot: temp}, Value: l.long(e)})

	return l.framed(d, Mem{Slot: temp})
}

// textItem is a string's class S descriptor in the frame, for PUT LIST: a
// string whose length is found when the program runs (a VARYING value's,
// 17.1.2.4: its current characters) has the length stored in it too.
func (l *lowerer) textItem(t Text) Mem {
	d := l.framed(Descriptor{Class: ClassS, Dtype: DtypeT, Length: t.Length}, t.At)
	if t.Len != nil {
		l.add(&Assign{To: d, Value: narrowed(t.Len, Word)})
	}

	return d
}

// itemAt is the descriptor of a variable or element of type t at a place:
// class S for CHARACTER, class UBS for BIT, class SD of its width for FIXED
// BINARY.
func (l *lowerer) itemAt(t sema.Type, at Mem) Mem {
	switch t.Kind {
	case sema.Bit:
		return l.bitDesc(bitStr{At: at, Length: t.Length}).(*Addr).Of
	case sema.Picture:
		return l.framed(Descriptor{Class: ClassS, Dtype: DtypeT, Length: t.Length}, at)
	case sema.Character:
		if t.Varying {
			// The length word is read where it is, with any index the
			// place has: a descriptor's length can be any value.
			chars := at
			chars.Offset += 2
			d := l.framed(Descriptor{Class: ClassS, Dtype: DtypeT, Length: t.Length}, chars)
			l.add(&Assign{To: d, Value: &Load{From: at, W: Word}})

			return d
		}

		return l.framed(Descriptor{Class: ClassS, Dtype: DtypeT, Length: t.Length}, at)
	case sema.FixedDecimal:
		return l.framed(decimalItem(t), at)
	case sema.FloatBinary, sema.FloatDecimal:
		return l.framed(floatItem(t), at)
	}

	return l.framed(binaryItem(t, WidthOf(t)), at)
}

// binaryItem is the class SD descriptor of a FIXED BINARY(p,q) value of
// width w (its pointer not yet given): DSC$B_DIGITS its p, and for a
// scaled one DSC$B_SCALE -q with DSC$V_FL_BINSCALE set, a power of two
// (GOVAX$PLIRTL converts it to decimal, A.11).
func binaryItem(t sema.Type, w Width) Descriptor {
	d := Descriptor{Class: ClassSD, Dtype: DtypeOf(w), Length: int(w), Digits: t.Precision}
	if t.Scale != 0 {
		d.Scale, d.BinaryScale = -t.Scale, true
	}

	return d
}

// decimalItem is the class SD descriptor of a FIXED DECIMAL(p,q) value
// (its pointer not yet given): packed, DSC$W_LENGTH its p digits, and
// DSC$B_SCALE -q, the calling standard's power of ten the integer the
// digits make is multiplied by.
func decimalItem(t sema.Type) Descriptor {
	return Descriptor{Class: ClassSD, Dtype: DtypeP, Length: t.Precision, Digits: t.Precision, Scale: -t.Scale}
}

// framed is a descriptor in the frame for a value in the frame: the
// prototype d copied whole into a descriptor slot, then the value's
// address stored in its pointer, 4 bytes in.
func (l *lowerer) framed(d Descriptor, of Mem) Mem {
	return l.described(d, of, "a LIST item's descriptor")
}

// described is framed's work, the slot's note saying what it describes.
func (l *lowerer) described(d Descriptor, of Mem, note string) Mem {
	proto := l.descriptor(d)
	slot := l.temporary(DescriptorSlot, d.Size(), note)

	l.add(&Move{To: Text{At: Mem{Slot: slot}, Length: d.Size()}, From: Text{At: Mem{Datum: proto}, Length: d.Size()}})
	l.add(&Assign{To: Mem{Slot: slot, Offset: 4}, Value: &Addr{Of: of}})

	return Mem{Slot: slot}
}
