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
	// INT or POSINT as a pseudovariable: the value's low bits put in the
	// field, INSV (12.5).
	if b, ok := target.(*sema.BuiltinCall); ok {
		if b.Fn == sema.FnPageno {
			// PAGENO(f) = n: PLIGRTL sets it (12.5).
			l.add(&Call{Routine: SetPagenoRtn, Args: []Value{l.long(b.Args[0]), l.long(e)}})

			return
		}

		if b.Fn == sema.FnOnsource || b.Fn == sema.FnOnchar {
			// IBM's ONSOURCE() = s, ONCHAR() = c: PLIGRTL fixes the
			// CONVERSION's text.
			routine := map[sema.Fn]string{sema.FnOnsource: SetOnsourceRtn, sema.FnOnchar: SetOncharRtn}[b.Fn]
			l.add(&Call{Routine: routine, Args: []Value{l.onArgs(), l.stringDesc(e)}})

			return
		}

		l.add(&Insert{To: l.intField(b), Size: l.long(b.Args[2]), Value: l.long(e)})

		return
	}

	switch target.Type().Kind {
	case sema.Complex:
		l.storeComplex(target, e)

		return
	case sema.Character:
		l.storeString(target, e)

		return
	case sema.Bit:
		l.storeBits(target, e)

		return
	case sema.Picture:
		l.storePicture(target, e)

		return
	case sema.LabelValue, sema.EntryValue:
		l.storeLabel(l.placeOf(target), e)

		return
	case sema.AreaValue:
		// The whole area copied (9.5.1.2).
		n := target.Type().Length
		l.add(&Move{To: Text{At: l.placeOf(target), Length: n}, From: Text{At: l.placeOf(e), Length: n}})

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
			l.fillArray(r, h)
		case isAggregate(t):
			l.eachScalar(t, func(at Mem, typ sema.Type) {
				l.storeHeld(at, typ, h)
			})
		case isRef && value != nil && sameStorage(r, value):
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

	l.branchStacked(s.Test, s.TestStacked, then, otherwise)

	l.place(then)
	l.statement(s.Then)

	if s.Else != nil {
		l.jumpTo(after)
		l.place(otherwise)
		l.statement(s.Else)
	}

	l.place(after)
}

// do lowers a DO group (14.1). Its exit, the block after its END, is
// where a LEAVE of it goes (exits).
func (l *lowerer) do(s *sema.Do) {
	body := "DO's body"
	if s.Label != "" {
		body = s.Label + "'s body"
	}

	after := l.pending("after the DO")
	l.exits[s] = after

	switch s.Kind {
	case sema.DoGroup:
		// 14.1.1: the statements, once.
		l.doBody(s)
		l.add(&Line{Pos: s.EndPos})
	case sema.DoWhile:
		l.doWhile(s, body, after)
	case sema.DoControlled:
		l.controlled(s, body, after)
	}

	l.jumpTo(after)
	l.place(after)
}

// leave lowers LEAVE: a jump to its DO group's exit (14.7); or ITERATE, a
// jump to its continuation, after the body's statements (doBody).
func (l *lowerer) leave(s *sema.Leave) {
	if s.Iterate {
		l.current.End = &Jump{To: l.continues[s.Target]}
		l.iterated[s.Target] = true
		l.place(l.pending("after an ITERATE"))

		return
	}

	l.current.End = &Jump{To: l.exits[s.Target]}
	l.place(l.pending("after a LEAVE"))
}

// doBody lowers a DO group's statements, then, if an ITERATE went to it,
// places its continuation: what follows (its END's line, its UNTIL, its
// step) runs for an ITERATE as for the body's end. A group no ITERATE
// names has no such block, its code as it always was.
func (l *lowerer) doBody(s *sema.Do) {
	cont := l.pending("DO's END")
	l.continues[s] = cont

	l.statements(s.Body)

	if l.iterated[s] {
		l.place(cont)
	}
}

// doWhile lowers DO WHILE (w) UNTIL (u) (14.1.2, 14.1.3): w tested before
// each pass, u after it, either or both.
func (l *lowerer) doWhile(s *sema.Do, note string, after *Block) {
	test := l.pending("DO WHILE's test")
	body := l.pending(note)

	l.place(test)

	if s.While != nil {
		l.branchStacked(s.While, s.WhileStacked, body, after)
	} else {
		l.jumpTo(body)
	}

	l.place(body)
	l.doBody(s)
	l.add(&Line{Pos: s.EndPos})

	if s.Until != nil {
		l.branchStacked(s.Until, s.UntilStacked, after, test)

		return
	}

	l.jumpTo(test)
}

// controlled lowers a controlled DO: the longword loop when sema made its
// one specification FIXED BINARY (longLoop), else the general loop.
func (l *lowerer) controlled(s *sema.Do, note string, after *Block) {
	if spec := s.Specs[0]; len(s.Specs) == 1 && spec.Next == nil && spec.Test == nil && spec.While == nil &&
		spec.Until == nil && !spec.Repeat {
		if t := s.Var.Type(); t.Kind == sema.FixedBinary && t.Scale == 0 && isIntegerSpec(spec) {
			l.longLoop(s, spec, note, after)

			return
		}
	}

	l.generalDo(s, note, after)
}

// isIntegerSpec reports whether sema made a specification's parts FIXED
// BINARY integers, the longword loop's.
func isIntegerSpec(spec *sema.DoSpec) bool {
	for _, x := range []sema.Expr{spec.Start, spec.To, spec.By} {
		if x != nil && (x.Type().Kind != sema.FixedBinary || x.Type().Scale != 0) {
			return false
		}
	}

	return true
}

// longLoop lowers a controlled DO whose variable and parts are FIXED
// BINARY integers as a longword loop: the limit and step held in
// temporaries (constants as they are), the test by the step's sign
// (inRange), the step added in place.
func (l *lowerer) longLoop(s *sema.Do, spec *sema.DoSpec, note string, after *Block) {
	w := WidthOf(s.Var.Type())
	varMem := l.placeOf(s.Var)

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
	_, startConst := spec.Start.(*sema.Const)
	_, toConst := spec.To.(*sema.Const)
	_, byConst := spec.By.(*sema.Const)
	later := (spec.To != nil && !toConst) || (spec.By != nil && !byConst)

	var start Value
	if !startConst && later {
		start = narrowed(once(spec.Start), w)
	}

	var limit, step Value

	parts := []func(){
		func() {
			if spec.To != nil {
				limit = once(spec.To)
			}
		},
		func() {
			if spec.By != nil {
				step = once(spec.By)
			}
		},
	}

	if spec.ByBeforeTo {
		parts[0], parts[1] = parts[1], parts[0]
	}

	for _, part := range parts {
		part()
	}

	if start == nil {
		start = l.valueAt(spec.Start, w)
	}

	l.add(&Assign{To: varMem, Value: start})

	if step == nil {
		step = &Const{Value: 1, W: Long}
	}

	value := func() Value {
		return narrowed(&Load{From: varMem, W: w}, Long)
	}

	if spec.To == nil && spec.By == nil {
		l.doBody(s)
		l.add(&Line{Pos: s.EndPos})

		return
	}

	// With no limit there is no test: the step goes back to the body.
	body := l.pending(note)
	test := body

	if limit != nil {
		test = l.pending("DO's test")
		l.place(test)
		l.current.End = &Branch{If: inRange(value, limit, step), Then: body, Else: after}
	}

	l.place(body)
	l.doBody(s)

	l.add(&Line{Pos: s.EndPos})
	l.add(&Assign{To: varMem, Value: narrowed(&Op{Kind: Add, Left: value(), Right: step}, w)})
	l.jumpTo(test)

	// The held values stay taken until the DO's exit is placed, which the
	// caller does next; releasing them now is safe, since nothing between
	// here and the exit computes anything.
	for _, slot := range held {
		l.release(slot)
	}
}

// generalDo lowers a controlled DO in PL/I's own types (sema's DoSpec),
// each specification in turn with the one body (Phase 125's A.2). For a
// specification:
//
//	init:  its limit and step held (Held), the variable given its start
//	test:  its Test (the limit's), then its WHILE; false goes on to the
//	       next specification's init (after the last, the DO's exit)
//	enter: the specification's number in a hidden longword, when there
//	       are several, and on to the body
//	cont:  after the body, its UNTIL (true goes on to the next
//	       specification), then step
//	step:  the variable given Next, and back to test; with no Next (no
//	       TO, BY, or REPEAT), on to the next specification
//
// After the body, the hidden number says which specification's cont
// follows.
func (l *lowerer) generalDo(s *sema.Do, note string, after *Block) {
	body := l.pending(note)
	n := len(s.Specs)

	var which Mem
	if n > 1 {
		which = Mem{Slot: l.hold(Control, 4, "which of a DO's specifications runs")}
	}

	var held []*Slot

	conts := make([]*Block, n)
	saved := l.helds

	for i, spec := range s.Specs {
		next := after
		if i+1 < n {
			next = l.pending("a DO's next specification")
		}

		l.helds = map[sema.HeldPart]Mem{}
		held = append(held, l.specInit(s.Var, spec)...)

		test := l.pending("DO's test")
		l.jumpTo(test)
		l.place(test)

		if spec.Test != nil {
			passed := l.pending("DO's WHILE")
			l.branch(spec.Test, passed, next)
			l.place(passed)
		}

		if spec.While != nil {
			passed := l.pending("DO's entry")
			l.branchStacked(spec.While, spec.WhileStacked, passed, next)
			l.place(passed)
		}

		if n > 1 {
			l.add(&Assign{To: which, Value: &Const{Value: int64(i), W: Long}})
		}

		l.jumpTo(body)

		// cont and step, reached from the body's end.
		conts[i] = l.pending("DO's UNTIL")
		l.place(conts[i])

		step := l.pending("DO's step")

		// UPTHRU's and DOWNTHRU's test comes after UNTIL's, before the step.
		afterUntil := step
		if spec.Thru != nil {
			afterUntil = l.pending("DO's UPTHRU or DOWNTHRU")
		}

		if spec.Until != nil {
			l.branchStacked(spec.Until, spec.UntilStacked, next, afterUntil)
		} else {
			l.jumpTo(afterUntil)
		}

		if spec.Thru != nil {
			l.place(afterUntil)
			l.branch(spec.Thru, next, step)
		}

		l.place(step)

		if spec.Next == nil && spec.To == nil && spec.By == nil {
			l.jumpTo(next)
		} else {
			l.store(s.Var, spec.Next)
			l.jumpTo(test)
		}

		if next != after {
			l.place(next)
		}
	}

	l.helds = saved

	// The last specification's test went on to the exit; the body follows.
	l.jumpTo(after)
	l.place(body)
	l.doBody(s)
	l.helds = saved
	l.add(&Line{Pos: s.EndPos})

	// Which specification's cont follows the body.
	for i := 0; i < n-1; i++ {
		other := l.pending("DO's next specification's UNTIL")
		l.current.End = &Branch{If: &Cmp{Rel: Eq, Left: &Load{From: which, W: Long}, Right: &Const{Value: int64(i), W: Long}}, Then: conts[i], Else: other}
		l.place(other)
	}

	l.jumpTo(conts[n-1])

	for _, slot := range held {
		l.release(slot)
	}

	if n > 1 {
		l.release(which.Slot)
	}
}

// specInit holds a specification's limit and step (constants as they are)
// and gives the variable its start, returning the slots it held. The start
// is held first when the limit or step computed after it may read the
// variable (DO I = I+1 TO I*2).
func (l *lowerer) specInit(v sema.Expr, spec *sema.DoSpec) []*Slot {
	var held []*Slot

	hold := func(part sema.HeldPart, e sema.Expr, t sema.Type) {
		slot := l.hold(Control, t.Size(), "a controlled DO's start, limit, or step")
		held = append(held, slot)
		l.helds[part] = Mem{Slot: slot}
		l.store(&sema.Held{Part: part, T: t}, e)
	}

	_, startConst := spec.Start.(*sema.Const)
	_, toConst := spec.To.(*sema.Const)
	_, byConst := spec.By.(*sema.Const)
	later := (spec.To != nil && !toConst) || (spec.By != nil && !byConst)
	start := spec.Start

	if !startConst && later {
		hold(sema.HeldStart, spec.Start, v.Type())
		start = &sema.Held{Part: sema.HeldStart, T: v.Type()}
	}

	parts := []func(){
		func() {
			if spec.To != nil && !toConst {
				hold(sema.HeldLimit, spec.To, spec.To.Type())
			}
		},
		func() {
			if spec.By != nil && !byConst {
				hold(sema.HeldStep, spec.By, spec.By.Type())
			}
		},
	}

	if spec.ByBeforeTo {
		parts[0], parts[1] = parts[1], parts[0]
	}

	for _, part := range parts {
		part()
	}

	l.store(v, start)

	return held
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
	case sema.Complex:
		return l.complexItem(t, l.complexPlace(e))
	case sema.Bit:
		return l.bitItem(e)
	case sema.Picture:
		// Its characters (17.1.2.4, A.3.2), as a numeric string, which
		// PLIGRTL writes without the apostrophes a CHARACTER item
		// has in a file that isn't a print file (PHASE-128's A.7).
		return l.stringItem(l.textOf(e), DtypeNU)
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
	return l.stringItem(t, DtypeT)
}

// stringItem is textItem's descriptor, of data type dtype: T for
// CHARACTER, NU for a picture's characters.
func (l *lowerer) stringItem(t Text, dtype Dtype) Mem {
	d := l.framed(Descriptor{Class: ClassS, Dtype: dtype, Length: t.Length}, t.At)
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
	case sema.Complex:
		return l.complexItem(t, at)
	case sema.Bit:
		return l.bitDesc(bitStr{At: at, Length: t.Length}).(*Addr).Of
	case sema.Picture:
		return l.framed(Descriptor{Class: ClassS, Dtype: DtypeT, Length: t.Length}, at)
	case sema.Character:
		if t.Star {
			// A string of a run-time length: its place holds its address
			// and that length.
			return l.textItem(l.textAt(at, t))
		}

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
// (PLIGRTL converts it to decimal, A.11).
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
