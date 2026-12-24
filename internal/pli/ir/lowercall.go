package ir

import "github.com/tucats/govax/internal/pli/sema"

// Functions (PHASE-125's A.8): a function reference is a call whose value
// the caller holds in a temporary of its own, and a function's RETURN
// stores its value in the place sema's Result names before returning.
// Where the value goes is sema's ResultMechanism:
//
//	R0:R1       the caller stores R0:R1 (MOVQ) in an eight-byte
//	            temporary; the function's RETURN loads them from its own
//	            eight-byte slot
//	reference   the caller passes its temporary's address first, ahead
//	            of the arguments; the function stores through it
//	class VS    the caller passes a class VS descriptor of its VARYING
//	            temporary; the function stores through its pointer
//	class D     the caller passes an empty class D descriptor; the
//	            function's RETURN fills it with LIBRTL's STR$COPY_DX, and
//	            the caller copies the string to the stack as a VARYING
//	            value and gives the descriptor's storage back with
//	            STR$FREE1_DX
//
// A Shared expression, a power's base with a function reference in it,
// is computed once, into a temporary, at its first place in the tree; its
// other places read the temporary.

// The LIBRTL routines a RETURNS(CHARACTER(*)) function and its caller use.
const (
	StringCopyDx  = "STR$COPY_DX"
	StringFree1Dx = "STR$FREE1_DX"
)

// The longword at a descriptor's start: DSC$W_LENGTH, DSC$B_DTYPE, and
// DSC$B_CLASS.
func descriptorHead(length int, dtype Dtype, class Class) *Const {
	return &Const{Value: int64(length) | int64(dtype)<<16 | int64(class)<<24, W: Long}
}

// callee is what a call invokes: a routine and the static link it needs,
// or an ENTRY value's place (the routine's address and the link it holds).
//
// An internal procedure's link is this activation's FP when the procedure
// is declared in this block, else the link walked out to the block it is
// declared in (A.6). Its routine may not be made yet (a procedure called
// from a sibling lowered before it), but its name follows from its
// parent's, which is made: the parent's activation is this one or around
// it. An ENTRY statement's entry point is named as a procedure in the same
// block would be. An external procedure is its global name, with no link.
func (l *lowerer) callee(c sema.Callee) (string, *Mem, Value) {
	switch {
	case c.Value != nil:
		at := l.placeOf(c.Value)

		return "", &at, &Load{From: after(at, &Const{Value: 4, W: Long}), W: Long}
	case c.Proc == nil:
		return c.Global, nil, nil
	}

	parent := l.ctx.routines[c.Proc.Parent]
	name := nestedName(parent.Name, c.Proc)

	if c.Entry != nil {
		name = entryName(parent, c.Entry)
	}

	var link Value = &Register{N: FP}
	if c.Proc.Parent != l.block {
		link = l.frameOf(parent)
	}

	return name, nil, link
}

// entryName is the routine name of an entry point of a procedure whose
// routine's parent is parent (nil for an external procedure, whose entry
// points are global names of their own).
func entryName(parent *Routine, ep *sema.EntryPoint) string {
	if parent == nil {
		return ep.Name
	}

	return shortRoutineName(parent.Name+"."+ep.Name, parent.Name, ep.Pos)
}

// funcCall lowers a function reference: the call, and the value's place.
func (l *lowerer) funcCall(e *sema.FuncCall) Mem {
	args := l.arguments(e.Args)
	name, via, link := l.callee(e.Callee)
	t := *e.Sig.Returns

	switch e.Sig.ResultBy {
	case sema.ResultInRegisters:
		// Under /OPTIMIZE a value of four bytes or fewer (FIXED BINARY, a
		// POINTER, a short bit string, FLOAT BINARY(24)) is received as
		// the longword R0 alone: R1 holds nothing of it, and a longword
		// temporary is one the register allocator can leave in R0, where
		// the value arrived, or join with the variable it is assigned to.
		// The quadword of R0 and R1, in the frame, is neither.
		//
		//	P = LOOKUP(KEY);      MOVQ  R0,T.$T4(FP)      without
		//	                      MOVL  T.$T4(FP),R6
		//
		//	                      MOVL  R0,R6             with
		if l.ctx.opts.Optimize && t.Size() <= 4 {
			at := Mem{Slot: l.temporary(Temporary, 4, "a function's value, from R0")}
			l.add(&Call{Routine: name, Via: via, Args: args, Link: link, Result: &at})

			return at
		}

		at := Mem{Slot: l.temporary(Temporary, 8, "a function's value, from R0:R1")}
		l.add(&Call{Routine: name, Via: via, Args: args, Link: link, Result: &at, Quad: true})

		return at
	case sema.ResultByDynamicDescriptor:
		return l.dynamicResult(&Call{Routine: name, Via: via, Link: link}, args)
	}

	at := Mem{Slot: l.temporary(Temporary, max(t.Size(), 1), "a function's value")}
	hidden := Value(&Addr{Of: at})

	if e.Sig.ResultBy == sema.ResultByVaryingDescriptor {
		desc := Mem{Slot: l.temporary(DescriptorSlot, 8, "a class VS descriptor of a function's value")}
		l.add(&Assign{To: desc, Value: descriptorHead(t.Length, DtypeVT, ClassVS)})
		l.add(&Assign{To: Mem{Slot: desc.Slot, Offset: 4}, Value: &Addr{Of: at}})
		hidden = &Addr{Of: desc}
	}

	l.add(&Call{Routine: name, Via: via, Args: append([]Value{hidden}, args...), Link: link})

	return at
}

// dynamicResult makes call, of a RETURNS(CHARACTER(*)) function, with an
// empty class D descriptor first, and copies the string it is given to the stack, a
// VARYING value: its length word, then its characters.
func (l *lowerer) dynamicResult(call *Call, args []Value) Mem {
	desc := l.temporary(DescriptorSlot, 8, "a class D descriptor of a function's value")
	l.add(&Assign{To: Mem{Slot: desc}, Value: descriptorHead(0, DtypeT, ClassD)})
	l.add(&Assign{To: Mem{Slot: desc, Offset: 4}, Value: &Const{Value: 0, W: Long}})
	call.Args = append([]Value{&Addr{Of: Mem{Slot: desc}}}, args...)
	l.add(call)

	length := l.heldLength(&Convert{To: Long, From: &Load{From: Mem{Slot: desc}, W: Word}})
	pointer := l.temporary(Temporary, 4, "the function's string's address")
	l.add(&Assign{To: Mem{Slot: pointer}, Value: &Load{From: Mem{Slot: desc, Offset: 4}, W: Long}})

	at := l.stackSpace(&Op{Kind: Add, Left: length, Right: &Const{Value: 2, W: Long}}, "a function's CHARACTER(*) value")
	l.add(&Assign{To: at, Value: narrowed(length, Word)})
	l.add(&Move{
		To:   Text{At: after(at, &Const{Value: 2, W: Long}), Length: sema.MaxLength, Len: length},
		From: Text{At: Mem{Slot: pointer, Deferred: true}, Length: sema.MaxLength, Len: length},
	})
	l.add(&Call{Routine: StringFree1Dx, Args: []Value{&Addr{Of: Mem{Slot: desc}}}})

	return at
}

// returnStmt lowers RETURN (13.1.6): a function's value stored first, in
// its Result's place (for RETURNS(CHARACTER(*)), copied by STR$COPY_DX to
// the class D descriptor the caller passed), then the return.
func (l *lowerer) returnStmt(s *sema.Return) {
	if s.Target != nil {
		l.withStack(func() {
			sym := s.Target.(*sema.Ref).Sym
			if sym.Block.ResultBy != sema.ResultByDynamicDescriptor {
				l.store(s.Target, s.Value)

				return
			}

			text := l.textOf(s.Value)
			desc := &Load{From: l.varMem(sym), W: Long}
			l.add(&Call{Routine: StringCopyDx, Args: []Value{desc, &Addr{Of: l.textItem(text)}}})
		})
	}

	l.current.End = l.returning()
}

// sharedPlace is a Shared expression's place: computed into a temporary of
// its type the first time, read from there after.
func (l *lowerer) sharedPlace(e *sema.Shared) Mem {
	if at, ok := l.shared[e]; ok {
		return at
	}

	t := e.Type()

	var at Mem

	if t.IsComplex() {
		// A complex place (a function's value, a ComplexOp's temporary, an
		// element) is read where it is.
		at = l.complexPlace(e.Of)
	} else {
		at = Mem{Slot: l.temporary(Temporary, max(t.Size(), 1), "a value computed once")}
		l.storeHeld(at, t, l.holdValue(e.Of))
	}

	if l.shared == nil {
		l.shared = map[*sema.Shared]Mem{}
	}

	l.shared[e] = at

	return at
}

// Arguments for non-PL/I procedures (A.10): by immediate value, a
// longword in the list; by descriptor, a descriptor's address (the
// DESCRIPTOR built-in's); an ANY parameter's dummy, of the type sema
// chose.

// valueArg is a VALUE or ANY VALUE argument's longword: a FIXED
// BINARY(31) value, a BIT(32) ALIGNED string's 32 bits, or an ENTRY
// value's routine address.
func (l *lowerer) valueArg(arg *sema.Argument) Value {
	t := *arg.As

	switch t.Kind {
	case sema.FixedBinary:
		return l.long(arg.Value)
	case sema.EntryValue:
		return &Load{From: l.labelPlace(arg.Value), W: Long}
	}

	return &Load{From: l.dummy(arg.Value, t), W: Long}
}

// descriptorArg is DESCRIPTOR(x)'s argument (13.2.2.3): a descriptor of x,
// a variable, or of a dummy holding x's value.
func (l *lowerer) descriptorArg(arg *sema.Argument) Value {
	t := arg.Value.Type()

	var at Mem
	if arg.ByRef {
		at = l.placeOf(arg.Value)
	} else {
		at = l.dummy(arg.Value, t)
	}

	switch {
	case t.Kind == sema.Character && t.Varying && !t.Star:
		return &Addr{Of: l.vsDescriptor(at, t, "a class VS descriptor")}
	case t.Kind == sema.Character:
		return &Addr{Of: l.textItem(l.textAt(at, t))}
	}

	return &Addr{Of: l.itemAt(t, at)}
}

// dummy is a dummy argument of type t holding e's value, its place; a
// CHARACTER(*) dummy (a VARYING value made fixed, UG 14.3.3.2) is a copy
// of the string's characters, its own length.
func (l *lowerer) dummy(e sema.Expr, t sema.Type) Mem {
	if t.Star {
		from := l.textOf(e)
		to := Text{At: l.room(from.Length, lengthValue(from), "a dummy argument"), Length: from.Length, Len: from.Len}
		l.add(&Move{To: to, From: from})

		return to.At
	}

	at := Mem{Slot: l.temporary(Temporary, max(t.Size(), 4), "a dummy argument")}
	l.storeHeld(at, t, l.holdValue(e))

	return at
}
