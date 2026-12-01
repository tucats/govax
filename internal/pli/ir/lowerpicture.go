package ir

import (
	"github.com/tucats/govax/internal/pli/sema"
)

// Pictures (docs/planning/PHASE-124 - PLI strings bits and pictures.md,
// A.6). A picture variable is its characters; the compiler writes each
// distinct picture's block once in the routine's constant data
// (PictureDatum), and GOVAX$PLIRTL edits, extracts, and checks by it:
//
//   - a value given a picture (sema made it FIXED DECIMAL(p,q) first) is
//     PLIG$PIC_EDIT(value, block, target), into the target itself or into
//     a temporary of the picture's length when the edited characters are
//     an operand;
//   - a picture's value where a number is needed is
//     PLIG$PIC_VALUE(block, characters, value), into a FIXED DECIMAL(p,q)
//     temporary or target;
//   - VALID(x) is PLIG$PIC_VALID(block, characters), 1 or 0;
//   - a picture's characters, where a string is needed, are its place, no
//     move at all.

// GOVAX$PLIRTL's picture routines.
const (
	PictureEdit  = "PLIG$PIC_EDIT"
	PictureValue = "PLIG$PIC_VALUE"
	PictureValid = "PLIG$PIC_VALID"
)

// pictureBlock is a picture type's block, once per routine.
func (l *lowerer) pictureBlock(t sema.Type) *Datum {
	return l.datum("picture "+t.Picture, func() *Datum { return &Datum{Kind: PictureDatum, Text: t.Picture} })
}

// editPicture edits p, packed decimal of the picture type t's FIXED
// DECIMAL(p,q), into the characters at dst: PLIG$PIC_EDIT.
func (l *lowerer) editPicture(p Packed, t sema.Type, dst Mem) {
	from := l.described(packedDescriptor(p, t.Scale), p.At, "a picture's value's descriptor")
	to := l.described(Descriptor{Class: ClassS, Dtype: DtypeT, Length: t.Length}, dst, "a picture's descriptor")
	l.add(&Call{Routine: PictureEdit, Args: []Value{&Addr{Of: from}, &Addr{Of: Mem{Datum: l.pictureBlock(t)}}, &Addr{Of: to}}})
}

// pictureDec is a value sema made FIXED DECIMAL (of any precision and
// scale) as the picture type t's FIXED DECIMAL(p,q) exactly, which
// PLIG$PIC_EDIT edits: shifted into a temporary of p digits when it is
// another, its excess fraction truncated and too many integral digits a
// decimal overflow (FIXEDOVERFLOW, A.6.3).
func (l *lowerer) pictureDec(e sema.Expr, t sema.Type) Packed {
	vt, from := t.PictureValue(), e.Type()

	if from.Precision == vt.Precision && from.Scale == vt.Scale {
		return l.dec(e)
	}

	dst := l.packedTemp(vt.Precision)
	l.add(&Shift{To: dst, From: l.dec(e), Count: vt.Scale - from.Scale})

	return dst
}

// pictureToPacked extracts the value of a picture of type t, its
// characters text, into dst, packed decimal of FIXED DECIMAL(p,q):
// PLIG$PIC_VALUE.
func (l *lowerer) pictureToPacked(text Text, t sema.Type, dst Packed) {
	to := l.described(packedDescriptor(dst, t.Scale), dst.At, "a picture's value's descriptor")
	l.add(&Call{Routine: PictureValue, Args: []Value{&Addr{Of: Mem{Datum: l.pictureBlock(t)}}, &Addr{Of: l.textItem(text)}, &Addr{Of: to}}})
}

// validPicture is VALID(x) as a longword, 1 or 0: PLIG$PIC_VALID.
func (l *lowerer) validPicture(x sema.Expr) Value {
	t := x.Type()

	return l.callValue(PictureValid, &Addr{Of: Mem{Datum: l.pictureBlock(t)}}, &Addr{Of: l.textItem(l.textOf(x))})
}

// storePicture assigns e to a picture target: the same picture's
// characters moved; a value sema made a Convert to the picture edited
// straight into the target.
func (l *lowerer) storePicture(target, e sema.Expr) {
	t := target.Type()
	to := l.placeOf(target)

	if c, ok := e.(*sema.Convert); ok && c.T.Kind == sema.Picture {
		l.editPicture(l.pictureDec(c.Operand, t), t, to)

		return
	}

	l.storeText(to, sema.Char(t.Length), l.textOf(e))
}

// pictureText is a Convert to a picture as characters: the value edited
// into a temporary of the picture's length.
func (l *lowerer) pictureText(e *sema.Convert) Text {
	n := e.T.Length
	at := Mem{Slot: l.temporary(Temporary, max(n, 1), "an edited value")}
	l.editPicture(l.pictureDec(e.Operand, e.T), e.T, at)

	return Text{At: at, Length: n}
}

// storeHeldPicture stores a held value at a place of a picture type t, or
// a held picture's value at a place of another type; it reports whether
// either was so. A picture's characters go to a character target or one
// of the same picture as they are; to anything else its value, extracted.
// A value of another type given a picture is made FIXED DECIMAL(p,q),
// then edited.
func (l *lowerer) storeHeldPicture(to Mem, t sema.Type, h held) bool {
	switch {
	case h.typ.Kind == sema.Picture && (t.Kind == sema.Character || t == h.typ):
		l.storeText(to, sema.Char(t.Length), h.text)
	case h.typ.Kind == sema.Picture:
		vt := h.typ.PictureValue()
		dec := l.packedTemp(vt.Precision)
		l.pictureToPacked(h.text, h.typ, dec)
		l.storeHeld(to, t, held{dec: dec, decScale: vt.Scale, isDec: true, typ: vt})
	case t.Kind == sema.Picture:
		vt := t.PictureValue()
		dec := l.packedTemp(vt.Precision)
		l.storeHeld(dec.At, vt, h)
		l.editPicture(dec, t, to)
	default:
		return false
	}

	return true
}
