package ir

import (
	"github.com/tucats/govax/internal/pli/sema"
)

// store assigns a value to a variable: a character value moved, padded or
// cut to the variable's length (12.1); a FIXED BINARY one converted to the
// variable's width.
func (l *lowerer) store(sym *sema.Symbol, e sema.Expr) {
	to := l.varMem(sym)

	if sym.Type.Kind == sema.Character {
		l.add(&Move{To: Text{At: to, Length: sym.Type.Length}, From: l.textOf(e)})

		return
	}

	l.add(&Assign{To: to, Value: l.valueAt(e, WidthOf(sym.Type))})
}

// assign lowers an assignment. With several targets (A, B = value;) the
// value is computed once (12.1), into a temporary, and each target is
// given it with its own conversion. A constant or a variable needs no
// temporary: assigning a variable to itself changes nothing, so storing
// it in one target can't change what the next one gets, and such a store
// is left out.
func (l *lowerer) assign(s *sema.Assign) {
	switch value := s.Value.(type) {
	case *sema.Const:
		for _, sym := range s.Targets {
			l.store(sym, value)
		}

		return
	case *sema.Ref:
		for _, sym := range s.Targets {
			if sym != value.Sym {
				l.store(sym, value)
			}
		}

		return
	}

	if len(s.Targets) == 1 {
		l.store(s.Targets[0], s.Value)

		return
	}

	// Several targets of a computed value: FIXED BINARY, since the
	// subset's only character values are constants and variables.
	temp := l.temporary(Temporary, 4, "a value for a statement")
	l.add(&Assign{To: Mem{Slot: temp}, Value: l.long(s.Value)})

	for _, sym := range s.Targets {
		value := narrowed(&Load{From: Mem{Slot: temp}, W: Long}, WidthOf(sym.Type))
		l.add(&Assign{To: l.varMem(sym), Value: value})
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

		l.add(&Call{Routine: PutItem, Args: []Value{&Addr{Of: l.item(item)}}})
		l.giveBack(held)
	}

	l.add(&Call{Routine: PutEnd})
}

// item is a LIST item's descriptor (A.7): class S of text for a CHARACTER
// value; class SD for a FIXED one, its digits the precision that sets the
// item's width in the line (A.5.2), of a byte, word, or longword for a
// binary value and packed for a decimal constant. What is in $PDATA is
// described there; what is in the frame needs a descriptor in the frame,
// copied from a prototype and given the address at each use (so a
// recursive activation can't see another's, FORTRAN's Phase 89 rule). A
// binary expression is computed into a temporary first.
func (l *lowerer) item(e sema.Expr) Mem {
	t := e.Type()

	switch t.Kind {
	case sema.Character:
		d := Descriptor{Class: ClassS, Dtype: DtypeT, Length: t.Length}

		if c, ok := e.(*sema.Const); ok {
			d.Points = l.text(c.Text)

			return Mem{Datum: l.descriptor(d)}
		}

		return l.framed(d, l.varMem(e.(*sema.Ref).Sym))
	case sema.FixedDecimal:
		c := e.(*sema.Const)
		d := Descriptor{Class: ClassSD, Dtype: DtypeP, Length: t.Precision, Digits: t.Precision}
		d.Points = l.packed(c.Value, t.Precision)

		return Mem{Datum: l.descriptor(d)}
	}

	d := Descriptor{Class: ClassSD, Dtype: DtypeL, Length: 4, Digits: t.Precision}

	switch e := e.(type) {
	case *sema.Const:
		d.Points = l.longDatum(constValue(e))

		return Mem{Datum: l.descriptor(d)}
	case *sema.Ref:
		w := WidthOf(e.Sym.Type)
		d.Dtype, d.Length = DtypeOf(w), int(w)

		return l.framed(d, l.varMem(e.Sym))
	}

	temp := l.temporary(Temporary, 4, "a value for a statement")
	l.add(&Assign{To: Mem{Slot: temp}, Value: l.long(e)})

	return l.framed(d, Mem{Slot: temp})
}

// framed is a descriptor in the frame for a value in the frame: the
// prototype d copied whole into a descriptor slot, then the value's
// address stored in its pointer, 4 bytes in.
func (l *lowerer) framed(d Descriptor, of Mem) Mem {
	proto := l.descriptor(d)
	slot := l.temporary(DescriptorSlot, d.Size(), "a LIST item's descriptor")

	l.add(&Move{To: Text{At: Mem{Slot: slot}, Length: d.Size()}, From: Text{At: Mem{Datum: proto}, Length: d.Size()}})
	l.add(&Assign{To: Mem{Slot: slot, Offset: 4}, Value: &Addr{Of: of}})

	return Mem{Slot: slot}
}
