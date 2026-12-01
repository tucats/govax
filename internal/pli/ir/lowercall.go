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

// callee is the routine of an internal procedure the current block calls,
// and the static link it needs (A.6): this activation's FP when the
// procedure is declared in this block, else the link walked out to the
// block it is declared in. The callee's routine may not be made yet (a
// procedure called from a sibling lowered before it), but its name follows
// from its parent's, which is made: the parent's activation is this one or
// around it.
func (l *lowerer) callee(proc *sema.Block) (string, Value) {
	parent := l.ctx.routines[proc.Parent]
	name := nestedName(parent.Name, proc)

	var link Value = &Register{N: FP}
	if proc.Parent != l.block {
		link = l.frameOf(parent)
	}

	return name, link
}

// funcCall lowers a function reference: the call, and the value's place.
func (l *lowerer) funcCall(e *sema.FuncCall) Mem {
	name, link := l.callee(e.Proc)
	args := l.arguments(e.Args)
	t := *e.Proc.Returns

	switch e.Proc.ResultBy {
	case sema.ResultInRegisters:
		at := Mem{Slot: l.temporary(Temporary, 8, "a function's value, from R0:R1")}
		l.add(&Call{Routine: name, Args: args, Link: link, Result: &at, Quad: true})

		return at
	case sema.ResultByDynamicDescriptor:
		return l.dynamicResult(name, link, args)
	}

	at := Mem{Slot: l.temporary(Temporary, max(t.Size(), 1), "a function's value")}
	hidden := Value(&Addr{Of: at})

	if e.Proc.ResultBy == sema.ResultByVaryingDescriptor {
		desc := Mem{Slot: l.temporary(DescriptorSlot, 8, "a class VS descriptor of a function's value")}
		l.add(&Assign{To: desc, Value: descriptorHead(t.Length, DtypeVT, ClassVS)})
		l.add(&Assign{To: Mem{Slot: desc.Slot, Offset: 4}, Value: &Addr{Of: at}})
		hidden = &Addr{Of: desc}
	}

	l.add(&Call{Routine: name, Args: append([]Value{hidden}, args...), Link: link})

	return at
}

// dynamicResult calls a RETURNS(CHARACTER(*)) function with an empty class
// D descriptor first, and copies the string it is given to the stack, a
// VARYING value: its length word, then its characters.
func (l *lowerer) dynamicResult(name string, link Value, args []Value) Mem {
	desc := l.temporary(DescriptorSlot, 8, "a class D descriptor of a function's value")
	l.add(&Assign{To: Mem{Slot: desc}, Value: descriptorHead(0, DtypeT, ClassD)})
	l.add(&Assign{To: Mem{Slot: desc, Offset: 4}, Value: &Const{Value: 0, W: Long}})
	l.add(&Call{Routine: name, Args: append([]Value{&Addr{Of: Mem{Slot: desc}}}, args...), Link: link})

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
	at := Mem{Slot: l.temporary(Temporary, max(t.Size(), 1), "a value computed once")}
	l.storeHeld(at, t, l.holdValue(e.Of))

	if l.shared == nil {
		l.shared = map[*sema.Shared]Mem{}
	}

	l.shared[e] = at

	return at
}
