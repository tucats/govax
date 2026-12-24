package ir

import (
	"fmt"

	"github.com/tucats/govax/internal/pli/sema"
)

// Character strings (docs/planning/PHASE-124 - PLI strings bits and
// pictures.md, A.8). A string is a Text: where its characters are, and its
// length, known when compiling or, for a VARYING value, read when the
// program runs (Text.Len). So
//
//   - a CHARACTER(n) variable is its place and n;
//   - a CHARACTER(n) VARYING variable is its place two bytes in, at most n
//     long, its length the word at its place (an element's, whose place
//     has an index, copied to a temporary longword first: Text.Len reads a
//     place without one);
//   - x || y is a temporary of the two maxima's bytes, x moved to its start
//     and y after x, at x's length when that is known only when the program
//     runs (an index of x's length, by bytes); its length the sum;
//   - SUBSTR(s, i, j) is s's place moved i-1 characters on, no move at all,
//     j long, a computed i-1 or j held in a temporary longword (19.2's
//     limits aren't checked: outside them the result is undefined unless
//     /CHECK, Phase 132).
//
// Assignment to a fixed string is a Move, padding with blanks or cutting
// (12.1); to a VARYING one, a Move of min(length, maximum) characters and a
// store of that length in its word (8.3.2.2), the characters first, so a
// value read from the target itself is read before the target changes.
//
// Every temporary has the most bytes its string can take, known when
// compiling, so all are frame slots (A.8's frame temporaries); a string
// whose longest isn't known when compiling (COPY with a computed count,
// a run-time extent) is a later subtask's, and will be made on the stack.

// textOf is a CHARACTER expression's string, computed first if it must be:
// a constant's datum, a variable's or element's place, a || into a
// temporary, a SUBSTR's part of its string.
func (l *lowerer) textOf(e sema.Expr) Text {
	switch e := e.(type) {
	case *sema.Const:
		return Text{At: Mem{Datum: l.text(e.Text)}, Length: len(e.Text)}
	case *sema.Ref, *sema.Elem, *sema.FuncCall, *sema.Shared, *sema.Held:
		return l.textAt(l.placeOf(e), e.Type())
	case *sema.Concat:
		return l.concat(e)
	case *sema.Substr:
		return l.substr(e)
	case *sema.Convert:
		return l.convertText(e)
	case *sema.BuiltinCall:
		return l.stringCall(e)
	case *sema.StringOf:
		// STRING(r): r's storage itself (19.2).
		return Text{At: l.placeOf(e.Of), Length: e.T.Length}
	}

	panic(fmt.Sprintf("ir: %T as a character value", e))
}

// textAt is the string of a CHARACTER variable of type t at a place: n
// characters there, or for VARYING its characters after its length word.
func (l *lowerer) textAt(at Mem, t sema.Type) Text {
	if t.Star {
		// Reached through its slot, which holds its length after its
		// address (a CHARACTER(*) parameter's, or a run-time extent's).
		length := Mem{Slot: at.Slot, Offset: at.Offset + 4, Frame: at.Frame}

		var n Value = &Load{From: length, W: Long}
		if at.Frame != nil {
			n = l.heldLength(n)
		}

		return Text{At: at, Length: t.Length, Len: n}
	}

	if !t.Varying {
		return Text{At: at, Length: t.Length}
	}

	chars := at
	chars.Offset += 2

	return Text{At: chars, Length: t.Length, Len: l.lengthWord(at)}
}

// lengthWord is a VARYING variable's length, the word at its place, as a
// Text's Len: the load of the word itself, or of a temporary longword it
// is converted into when the place has an index or is in another
// activation's frame.
func (l *lowerer) lengthWord(at Mem) Value {
	word := &Load{From: at, W: Word}
	if at.Index == nil && at.Frame == nil {
		return word
	}

	return l.heldLength(narrowed(word, Long))
}

// heldLength computes a length into a temporary longword for the
// statement, and returns its load: a Text's Len.
func (l *lowerer) heldLength(v Value) Value {
	slot := l.temporary(Temporary, 4, "a string's length")
	l.add(&Assign{To: Mem{Slot: slot}, Value: v})

	return &Load{From: Mem{Slot: slot}, W: Long}
}

// lengthValue is a string's length as a longword value.
func lengthValue(t Text) Value {
	if t.Len == nil {
		return &Const{Value: int64(t.Length), W: Long}
	}

	return narrowed(t.Len, Long)
}

// after is a place n bytes past at, n a constant or a longword: an offset,
// or an index of bytes added to any index the place has (always an index
// for a place reached through an address, which can take no offset).
func after(at Mem, n Value) Mem {
	if c, ok := n.(*Const); ok && !at.Deferred {
		at.Offset += int(c.Value)

		return at
	}

	switch {
	case at.Index == nil:
		at.Index, at.Scale = n, 1
	case at.Scale == 1:
		at.Index = &Op{Kind: Add, Left: at.Index, Right: n}
	default:
		bytes := &Op{Kind: Mul, Left: at.Index, Right: &Const{Value: int64(at.Scale), W: Long}}
		at.Index, at.Scale = &Op{Kind: Add, Left: bytes, Right: n}, 1
	}

	return at
}

// concat computes x || y into a temporary (12.2.2): x's characters, then
// y's after them; its length the sum, cut at 32767 for a VARYING result
// (A.8, unconfirmed).
func (l *lowerer) concat(e *sema.Concat) Text {
	left, right := l.textOf(e.Left), l.textOf(e.Right)
	room := left.Length + right.Length
	at := l.room(room, &Op{Kind: Add, Left: lengthValue(left), Right: lengthValue(right)}, "a || value")

	l.add(&Move{To: Text{At: at, Length: left.Length, Len: left.Len}, From: left})
	l.add(&Move{To: Text{At: after(at, lengthValue(left)), Length: right.Length, Len: right.Len}, From: right})

	if !e.T.Varying {
		return Text{At: at, Length: room}
	}

	sum := l.heldLength(&Op{Kind: Add, Left: lengthValue(left), Right: lengthValue(right)})

	if room > sema.MaxLength {
		limit := &Const{Value: sema.MaxLength, W: Long}
		l.add(&When{
			If:   &Cmp{Rel: Gt, Left: sum, Right: limit},
			Then: []Stmt{&Assign{To: sum.(*Load).From, Value: limit}},
		})
	}

	// Its room holds both, but it is no longer than a string may be, as
	// its length is cut: a descriptor's length word holds no more.
	return Text{At: at, Length: min(room, sema.MaxLength), Len: sum}
}

// substr is SUBSTR(s, i[, j])'s string: s's characters from i, j of them,
// or the rest of s.
func (l *lowerer) substr(e *sema.Substr) Text {
	s := l.textOf(e.String)
	skip, j := l.substrArgs(e, lengthValue(s))

	at := after(s.At, skip)

	// room is the most the substring can be: what is left of s's room
	// after a constant start, all of it after a computed one.
	room := s.Length
	if c, ok := skip.(*Const); ok {
		room -= int(c.Value)
	}

	switch {
	case !e.T.Varying:
		return Text{At: at, Length: e.T.Length}
	case e.Length != nil:
		return Text{At: at, Length: room, Len: j}
	}

	// SUBSTR(s, i): the rest of s, its length less i-1.
	return Text{At: at, Length: room, Len: l.heldLength(&Op{Kind: Sub, Left: lengthValue(s), Right: skip})}
}

// substrArgs are SUBSTR(s, i, j)'s i-1 (skip), how far into s the
// substring starts, and j, its length (nil if not written), each a
// constant or held in a temporary, as the substring's place and length
// use them; length is s's length. Under /CHECK they are checked against
// it (lowercheck.go). A j a fixed result's type gives is computed only
// when it is checked.
func (l *lowerer) substrArgs(e *sema.Substr, length Value) (skip, j Value) {
	if c, ok := e.Start.(*sema.Const); ok {
		skip = &Const{Value: constValue(c) - 1, W: Long}
	} else {
		skip = l.heldLength(&Op{Kind: Sub, Left: l.long(e.Start), Right: &Const{Value: 1, W: Long}})
	}

	if e.Length != nil && (e.T.Varying || l.checking()) {
		if c, ok := e.Length.(*sema.Const); ok && !e.T.Varying {
			j = &Const{Value: constValue(c), W: Long}
		} else {
			j = l.heldLength(l.long(e.Length))
		}
	}

	if l.checking() {
		l.checkSubstr(skip, j, length)
	}

	return skip, j
}

// stringLength is LENGTH(s) of a string whose length is found when the
// program runs: s's Len, a longword.
func (l *lowerer) stringLength(e *sema.StringLength) Value {
	if e.Of.Type().Kind == sema.Bit {
		_, n := l.bitValueOrPlace(e.Of)

		return n
	}

	return lengthValue(l.textOf(e.Of))
}

// storeText assigns a string to a CHARACTER target of type t at a place
// (12.1): a fixed target given it padded with blanks or cut; a VARYING one
// given at most its maximum, and that length in its word.
func (l *lowerer) storeText(at Mem, t sema.Type, from Text) {
	if t.Star {
		// Padded or cut to its run-time length, as a fixed string.
		l.add(&Move{To: l.textAt(at, t), From: from})

		return
	}

	if !t.Varying {
		l.add(&Move{To: Text{At: at, Length: t.Length}, From: from})

		return
	}

	chars := at
	chars.Offset += 2

	// n is how many characters the target takes: a constant, or the
	// source's length, made at most the maximum when it might be more.
	var n Value

	switch {
	case t.MaxStar:
		// A CHARACTER(*) VARYING parameter's maximum is its argument's.
		n = l.heldLength(narrowed(lengthValue(from), Long))
		limit := l.maxLength(at, t)
		l.add(&When{
			If:   &Cmp{Rel: Gt, Left: n, Right: limit},
			Then: []Stmt{&Assign{To: n.(*Load).From, Value: limit}},
		})
	case from.Len == nil:
		n = &Const{Value: int64(min(from.Length, t.Length)), W: Long}
	case from.Length <= t.Length:
		n = from.Len
	default:
		n = l.heldLength(narrowed(from.Len, Long))
		limit := &Const{Value: int64(t.Length), W: Long}
		l.add(&When{
			If:   &Cmp{Rel: Gt, Left: n, Right: limit},
			Then: []Stmt{&Assign{To: n.(*Load).From, Value: limit}},
		})
	}

	if c, ok := n.(*Const); ok {
		l.add(&Move{To: Text{At: chars, Length: int(c.Value)}, From: Text{At: from.At, Length: int(c.Value)}})
	} else {
		l.add(&Move{To: Text{At: chars, Length: t.Length, Len: n}, From: Text{At: from.At, Length: from.Length, Len: n}})
	}

	l.add(&Assign{To: at, Value: narrowed(n, Word)})
}

// storeString assigns e to a CHARACTER target: a variable, an element, or
// SUBSTR as a pseudovariable (12.5), whose characters are stored in place,
// padded or cut to its length, a VARYING string's length unchanged.
func (l *lowerer) storeString(target, e sema.Expr) {
	if l.appendInPlace(target, e) {
		return
	}

	from := l.textOf(e)

	switch t := target.(type) {
	case *sema.Substr:
		l.add(&Move{To: l.substr(t), From: from})

		return
	case *sema.StringOf:
		// STRING as a pseudovariable (12.5): the value across r's storage,
		// padded or cut.
		l.add(&Move{To: l.textOf(t), From: from})

		return
	}

	// One fixed-length string variable assigned to another: a move the
	// language says is of storage that doesn't overlap (Move.Whole).
	if t := target.Type(); !t.Varying && !t.Star && isVariable(target) && isVariable(e) {
		l.add(&Move{To: Text{At: l.placeOf(target), Length: t.Length}, From: from, Whole: true})

		return
	}

	l.storeText(l.placeOf(target), target.Type(), from)
}

// isVariable reports whether an expression is a reference to a variable,
// a member, or an element: storage the program names, not a value it
// computes.
func isVariable(e sema.Expr) bool {
	switch e.(type) {
	case *sema.Ref, *sema.Elem:
		return true
	}

	return false
}

// maxLength is a VARYING string variable's maximum length, a longword: its
// type's, or a CHARACTER(*) VARYING parameter's, which its slot holds after
// the string's address (its argument's descriptor's DSC$W_MAXSTRLEN).
func (l *lowerer) maxLength(at Mem, t sema.Type) Value {
	if !t.MaxStar {
		return &Const{Value: int64(t.Length), W: Long}
	}

	return &Load{From: Mem{Slot: at.Slot, Offset: at.Offset + 4, Frame: at.Frame}, W: Long}
}

// vsDescriptor is a class VS descriptor of a VARYING string variable at a
// place, in the frame: DSC$W_MAXSTRLEN its maximum, DSC$A_POINTER its
// length word.
func (l *lowerer) vsDescriptor(at Mem, t sema.Type, note string) Mem {
	d := l.described(Descriptor{Class: ClassVS, Dtype: DtypeVT, Length: t.Length}, at, note)

	if t.MaxStar {
		l.add(&Assign{To: d, Value: narrowed(l.maxLength(at, t), Word)})
	}

	return d
}

// varyingDummy is a dummy argument for a CHARACTER(*) VARYING parameter
// (sema's args.go): a VARYING copy of a character value, its maximum the
// value's length, made on the stack, and the address of a class VS
// descriptor of it.
func (l *lowerer) varyingDummy(e sema.Expr) Value {
	from := l.textOf(e)
	n := l.heldLength(narrowed(lengthValue(from), Long))

	// The dummy's maximum is the value's, but no string is longer than
	// 32767: a || of VARYING strings may have room for more, its length
	// cut to that when it is made (concat), and a descriptor's maximum is
	// a word.
	most := min(from.Length, sema.MaxLength)
	at := l.room(most+2, &Op{Kind: Add, Left: n, Right: &Const{Value: 2, W: Long}}, "a VARYING dummy argument")

	chars := at
	chars.Offset += 2

	l.add(&Assign{To: at, Value: narrowed(n, Word)})
	l.add(&Move{To: Text{At: chars, Length: most, Len: n}, From: Text{At: from.At, Length: most, Len: n}})

	d := l.described(Descriptor{Class: ClassVS, Dtype: DtypeVT, Length: most}, at, "a VARYING dummy argument's descriptor")
	l.add(&Assign{To: d, Value: narrowed(n, Word)})

	return &Addr{Of: d}
}


// appendInPlace, under /OPTIMIZE, lowers S = S || x, S a VARYING variable,
// as x's characters stored where S's end and S's length made longer:
//
//	OUT = OUT || C;
//
// is, as written, OUT copied into a temporary, C after it, and the whole
// copied back, about a dozen instructions and two MOVC3s; appended, it is
//
//	        CVTWL   T.OUT(FP),R0        ; OUT's length
//	        ...                         ; room for one more?
//	        MOVB    T.C(FP),T.OUT+2(FP)[R0]
//	        INCW    T.OUT(FP)
//
// The result is the same (8.3.2.2): S's characters are unchanged, x's
// follow, as many as fit in S's maximum, and the length is what that
// makes it. x is computed before anything is stored, and an x that reads
// S itself reads only S's characters, which the append doesn't touch.
// It reports false, and lowers nothing, for any other assignment: S must
// be a variable of a VARYING type of a length known when compiling, at a
// place of its own frame or static storage, and the || its first operand
// S itself.
func (l *lowerer) appendInPlace(target, e sema.Expr) bool {
	if !l.ctx.opts.Optimize {
		return false
	}

	c, ok := e.(*sema.Concat)
	if !ok {
		return false
	}

	s, ok1 := target.(*sema.Ref)
	left, ok2 := c.Left.(*sema.Ref)

	if !ok1 || !ok2 || s.Sym != left.Sym || s.Locator != nil || left.Locator != nil {
		return false
	}

	t := s.Type()
	if !t.Varying || t.Star || t.MaxStar || !c.T.Varying {
		return false
	}

	at := l.placeOf(target)
	if at.Index != nil || at.Frame != nil || at.Deferred || at.Bit != nil {
		return false
	}

	right := l.textOf(c.Right)

	chars := at
	chars.Offset += 2

	room := &Const{Value: int64(t.Length), W: Long}
	n := l.heldLength(narrowed(&Load{From: at, W: Word}, Long))
	end := after(chars, n)

	if right.Len == nil {
		// x's length is known: if it fits, a move of that many characters,
		// which for a few is MOVB, MOVW, or MOVL; if it doesn't, as many
		// as there is room for.
		sum := &Op{Kind: Add, Left: n, Right: &Const{Value: int64(right.Length), W: Long}}
		k := l.temporary(Temporary, 4, "a string's length")
		kLoad := &Load{From: Mem{Slot: k}, W: Long}

		l.add(&When{
			If: &Cmp{Rel: Le, Left: sum, Right: room},
			Then: []Stmt{
				&Move{To: Text{At: end, Length: right.Length}, From: Text{At: right.At, Length: right.Length}},
				&Assign{To: at, Value: narrowed(CloneValue(sum), Word)},
			},
			Else: []Stmt{
				&Assign{To: Mem{Slot: k}, Value: &Op{Kind: Sub, Left: room, Right: CloneValue(n)}},
				&Move{To: Text{At: end, Length: t.Length, Len: kLoad}, From: Text{At: right.At, Length: right.Length, Len: kLoad}},
				&Assign{To: at, Value: narrowed(room, Word)},
			},
		})

		return true
	}

	// x's length is known only when the program runs: as many of its
	// characters as fit.
	k := l.heldLength(narrowed(right.Len, Long))
	kMem := k.(*Load).From

	l.add(&When{
		If:   &Cmp{Rel: Gt, Left: &Op{Kind: Add, Left: n, Right: k}, Right: room},
		Then: []Stmt{&Assign{To: kMem, Value: &Op{Kind: Sub, Left: room, Right: CloneValue(n)}}},
	})
	l.add(&Move{To: Text{At: end, Length: t.Length, Len: CloneValue(k)}, From: Text{At: right.At, Length: right.Length, Len: CloneValue(k)}})
	l.add(&Assign{To: at, Value: narrowed(&Op{Kind: Add, Left: CloneValue(n), Right: CloneValue(k)}, Word)})

	return true
}
