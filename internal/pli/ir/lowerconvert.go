package ir

import (
	"fmt"
	"math/big"

	"github.com/tucats/govax/internal/pli/sema"
	"github.com/tucats/govax/internal/vaxfloat"
)

// Conversions between the arithmetic types (PHASE-123's A.5 and A.8).
//
// Sema writes a Convert wherever a value the program computes meets a type
// of another kind; lowering turns it into instructions by the pair of kinds.
// Every conversion to a FIXED type truncates toward zero (A.1.1: "the
// excess fractional digits of the source are truncated"), and every one to
// FLOAT rounds once, to the target's format:
//
//	from \ to      FIXED BINARY(p',q')     FIXED DECIMAL(p',q')    FLOAT
//	FIXED BINARY   shifts (lowerbinary.go) CVTLP, then exact MULP  CVTLx, then exact MULx
//	FIXED DECIMAL  exact MULP/DIVP, CVTPL  ASHP                    PLIG$CVT_PF
//	FLOAT          exact MULx, CVTxL       PLIG$CVT_FP             CVTxy
//
// Each is exact until its one truncation or rounding, so the result is the
// source's value converted, not a value near it:
//
//   - Binary to decimal: a FIXED BINARY(p,q) value a·2⁻ᵠ is a·5ᵠ·10⁻ᵠ, so
//     CVTLP of a, then MULP by the packed constant 5ᵠ, is its value with q
//     decimal places, exactly (a·5ᵠ < 2³¹·5³¹ = 10³¹ fits 31 digits); an
//     ASHP then moves it to the target's scale, truncating. A negative q
//     multiplies by 2⁻ᵠ instead, an integer.
//   - Decimal to binary: the target holds trunc(V·2^q'/10^q) for the
//     digits V of scale q. With q' at most 0 that is the integer part of
//     the value (ASHP right q, CVTPL) divided by 2^-q' (DIVL, truncating);
//     with q ≥ q' > 0 it is V shifted right q-q' digits (ASHP) divided by
//     5^q' (DIVP), since 10^q/2^q' = 10^(q-q')·5^q'; with q < q' it is V
//     times 2^(q'-q) (MULP) divided by 5^q (DIVP). Each step truncates
//     toward zero, and truncating twice by positive divisors is truncating
//     once by their product. A result that fits a longword never needs
//     more than 31 digits on the way.
//   - Binary to FLOAT: CVTLx rounds a to the format, and the scale is a
//     multiplication by 2⁻ᵠ, exact in every format: one rounding.
//   - FLOAT to binary: a multiplication by 2^q' (exact), then CVTxL, which
//     truncates toward zero and traps when the value doesn't fit.
//   - Decimal and FLOAT have no VAX instruction between them, so
//     GOVAX$PLIRTL converts (A.8): PLIG$CVT_PF turns the digits into text
//     (CVTPS) and has LIBRTL's OTS$CVT_T_x read it, one rounding;
//     PLIG$CVT_FP takes the value's exact digits from LIBRTL's
//     OTS$$CVT_x_T_R8 and keeps those before the target's scale.
//
// A value too large for its target traps where the hardware finds it: a
// decimal overflow (CVTLP, ASHP, MULP), an integer overflow (CVTPL, CVTxL,
// a narrowing CVTLW), all PL/I's FIXEDOVERFLOW (A.7).

// GOVAX$PLIRTL's conversions between packed decimal and FLOAT, each called
// with the source's descriptor and the target's, class SD.
const (
	ConvertPackedFloat = "PLIG$CVT_PF"
	ConvertFloatPacked = "PLIG$CVT_FP"
)

// GOVAX$PLIRTL's conversions between arithmetic values and characters
// (PHASE-124's A.5 and A.11): PLIG$CVT_TEXT(source, target) makes an
// arithmetic value, described as a PUT LIST item is, the characters PL/I
// converts it to, fitted to a class S target; PLIG$CVT_FROM_TEXT(source,
// target) reads a class S string as an arithmetic constant into a class
// SD packed or floating target.
const (
	ConvertToText   = "PLIG$CVT_TEXT"
	ConvertFromText = "PLIG$CVT_FROM_TEXT"
)

// longDigits is how many decimal digits any longword has room for: CVTLP's
// result of a longword is at most 10 digits.
const longDigits = 10

// powerDatum is the packed constant base^n, as an operand of its own
// digits.
func (l *lowerer) powerDatum(base, n int64) Packed {
	v := new(big.Int).Exp(big.NewInt(base), big.NewInt(n), nil)
	d := digitCount(v)

	return Packed{At: Mem{Datum: l.packed(v, d)}, Digits: d}
}

// binaryToPacked stores v, a longword holding a FIXED BINARY value of scale
// q, in dst, packed decimal of scale dq: CVTLP, a multiplication by 5^q (or
// 2^-q) that makes it exact with q decimal places, and a shift to dq.
func (l *lowerer) binaryToPacked(v Value, q int, dst Packed, dq int) {
	v = widened(v)

	if q == 0 && dq == 0 {
		l.add(&LongToPacked{To: dst, From: v})

		return
	}

	whole := l.packedTemp(longDigits)
	l.add(&LongToPacked{To: whole, From: v})

	exact, scale := whole, 0

	switch {
	case q > 0:
		factor := l.powerDatum(5, int64(q))
		exact = l.packedTemp(min(sema.MaxDecimal, longDigits+factor.Digits))
		l.add(&Decimal{Kind: Mul, To: exact, Left: whole, Right: factor})
		scale = q
	case q < 0:
		factor := l.powerDatum(2, int64(-q))
		exact = l.packedTemp(min(sema.MaxDecimal, longDigits+factor.Digits))
		l.add(&Decimal{Kind: Mul, To: exact, Left: whole, Right: factor})
	}

	l.add(&Shift{To: dst, From: exact, Count: dq - scale})
}

// packedToBinary is p, packed decimal of scale q, as a longword holding the
// FIXED BINARY value of scale bq it converts to (the rules at the top of
// this file), computed into a temporary.
func (l *lowerer) packedToBinary(p Packed, q, bq int) Value {
	var integer Packed

	switch {
	case bq <= 0:
		integer = p

		if q > 0 {
			integer = l.packedTemp(max(1, p.Digits-q))
			l.add(&Shift{To: integer, From: p, Count: -q})
		}
	case q >= bq:
		shifted := p

		if q > bq {
			shifted = l.packedTemp(max(1, p.Digits-(q-bq)))
			l.add(&Shift{To: shifted, From: p, Count: -(q - bq)})
		}

		integer = l.packedTemp(shifted.Digits)
		l.add(&Decimal{Kind: Div, To: integer, Left: shifted, Right: l.powerDatum(5, int64(bq))})
	default:
		product := l.packedTemp(sema.MaxDecimal)
		l.add(&Decimal{Kind: Mul, To: product, Left: p, Right: l.powerDatum(2, int64(bq-q))})

		integer = product

		if q > 0 {
			integer = l.packedTemp(sema.MaxDecimal)
			l.add(&Decimal{Kind: Div, To: integer, Left: product, Right: l.powerDatum(5, int64(q))})
		}
	}

	temp := l.temporary(Temporary, int(Long), "a converted value")
	l.add(&PackedToLong{To: Mem{Slot: temp}, From: integer})

	v := Value(&Load{From: Mem{Slot: temp}, W: Long})
	if bq < 0 {
		v = truncated(v, -bq)
	}

	return v
}

// binaryToFloat stores v, a longword holding a FIXED BINARY value of scale
// q, in dst: CVTLx, then a multiplication by 2^-q.
func (l *lowerer) binaryToFloat(v Value, q int, dst Floating) {
	l.add(&LongToFloat{To: dst, From: widened(v)})

	if q != 0 {
		l.add(&Float{Kind: Mul, To: dst, Left: dst, Right: l.powerOfTwo(-q, dst.Format)})
	}
}

// floatToBinary is f as a longword holding the FIXED BINARY value of scale
// bq it converts to: multiplied by 2^bq, then CVTxL, truncating, into a
// temporary.
func (l *lowerer) floatToBinary(f Floating, bq int) Value {
	if bq != 0 {
		scaled := l.floatTemp(f.Format)
		l.add(&Float{Kind: Mul, To: scaled, Left: f, Right: l.powerOfTwo(bq, f.Format)})
		f = scaled
	}

	temp := l.temporary(Temporary, int(Long), "a converted value")
	l.add(&FloatToLong{To: Mem{Slot: temp}, From: f})

	return &Load{From: Mem{Slot: temp}, W: Long}
}

// powerOfTwo is the floating constant 2^k in format f, exactly (|k| ≤ 31
// is within every format's range).
func (l *lowerer) powerOfTwo(k int, f vaxfloat.Format) Floating {
	r := new(big.Rat).SetInt(new(big.Int).Lsh(big.NewInt(1), uint(abs(k))))
	if k < 0 {
		r.Inv(r)
	}

	c := &sema.Const{T: sema.Type{Kind: sema.FloatBinary, Format: f}, Float: vaxfloat.FromRat(r), Exact: true}

	return Floating{At: Mem{Datum: l.floatDatum(c, f)}, Format: f}
}

// abs is |n|.
func abs(n int) int {
	if n < 0 {
		return -n
	}

	return n
}

// packedToFloat stores p, packed decimal of scale q, in dst: GOVAX$PLIRTL's
// PLIG$CVT_PF, with the two values' descriptors.
func (l *lowerer) packedToFloat(p Packed, q int, dst Floating) {
	from := l.described(packedDescriptor(p, q), p.At, "a converted value's descriptor")
	to := l.described(floatDescriptor(dst.Format), dst.At, "a converted value's descriptor")
	l.add(&Call{Routine: ConvertPackedFloat, Args: []Value{&Addr{Of: from}, &Addr{Of: to}}})
}

// floatToPacked stores f in dst, packed decimal of scale dq, truncated:
// GOVAX$PLIRTL's PLIG$CVT_FP, with the two values' descriptors.
func (l *lowerer) floatToPacked(f Floating, dst Packed, dq int) {
	from := l.described(floatDescriptor(f.Format), f.At, "a converted value's descriptor")
	to := l.described(packedDescriptor(dst, dq), dst.At, "a converted value's descriptor")
	l.add(&Call{Routine: ConvertFloatPacked, Args: []Value{&Addr{Of: from}, &Addr{Of: to}}})
}

// packedDescriptor is the class SD descriptor of a packed operand of scale
// q, as decimalItem's (its pointer not yet given).
func packedDescriptor(p Packed, q int) Descriptor {
	return Descriptor{Class: ClassSD, Dtype: DtypeP, Length: p.Digits, Digits: p.Digits, Scale: -q}
}

// floatDescriptor is the class SD descriptor of a floating value of format
// f (its pointer not yet given).
func floatDescriptor(f vaxfloat.Format) Descriptor {
	return Descriptor{Class: ClassSD, Dtype: FloatDtype(f), Length: f.Size()}
}

// convertLong is a Convert to FIXED BINARY as a longword at its scale.
func (l *lowerer) convertLong(e *sema.Convert) Value {
	from, to := e.Operand.Type(), e.T

	switch {
	case from.Kind == sema.FixedBinary:
		return align(l.long(e.Operand), from.Scale, to.Scale)
	case from.Kind == sema.FixedDecimal:
		return l.packedToBinary(l.dec(e.Operand), from.Scale, to.Scale)
	case from.IsFloat():
		return l.floatToBinary(l.flt(e.Operand), to.Scale)
	case from.Kind == sema.Character:
		return l.textToLong(l.textOf(e.Operand), to.Scale)
	case from.Kind == sema.Bit:
		return align(l.bitsToLong(l.bitsOf(e.Operand)), 0, to.Scale)
	}

	panic(fmt.Sprintf("ir: converting %s to %s", from, to))
}

// convertPacked is a Convert to FIXED DECIMAL, its value put in into if it
// isn't nil (a place of the Convert's type), else in a new temporary.
func (l *lowerer) convertPacked(e *sema.Convert, into *Packed) Packed {
	from, to := e.Operand.Type(), e.T
	dst := l.result(into, to)

	switch {
	case from.Kind == sema.FixedBinary:
		l.binaryToPacked(l.long(e.Operand), from.Scale, dst, to.Scale)
	case from.Kind == sema.FixedDecimal:
		l.add(&Shift{To: dst, From: l.dec(e.Operand), Count: to.Scale - from.Scale})
	case from.IsFloat():
		l.floatToPacked(l.flt(e.Operand), dst, to.Scale)
	case from.Kind == sema.Character:
		l.textToPacked(l.textOf(e.Operand), dst, to.Scale)
	case from.Kind == sema.Picture:
		l.pictureToPacked(l.textOf(e.Operand), from, dst)
	default:
		panic(fmt.Sprintf("ir: converting %s to %s", from, to))
	}

	return dst
}

// convertFloat is a Convert to FLOAT, its value put in into if it isn't
// nil (a place of the Convert's format), else in a new temporary.
func (l *lowerer) convertFloat(e *sema.Convert, into *Floating) Floating {
	from, to := e.Operand.Type(), e.T
	dst := l.floatResult(into, to.Format)

	switch {
	case from.Kind == sema.FixedBinary:
		l.binaryToFloat(l.long(e.Operand), from.Scale, dst)
	case from.Kind == sema.FixedDecimal:
		l.packedToFloat(l.dec(e.Operand), from.Scale, dst)
	case from.IsFloat():
		l.add(&FloatMove{To: dst, From: l.flt(e.Operand)})
	case from.Kind == sema.Character:
		l.textToFloat(l.textOf(e.Operand), dst)
	default:
		panic(fmt.Sprintf("ir: converting %s to %s", from, to))
	}

	return dst
}

// storeConverted stores a held value of another kind than its target's at
// to, a place of type t, converting it by the rules at the top of this
// file. It reports whether it did: whether the kinds differ.
func (l *lowerer) storeConverted(to Mem, t sema.Type, h held) bool {
	switch {
	case h.isDec && t.Kind == sema.FixedBinary:
		l.add(&Assign{To: to, Value: narrowed(l.packedToBinary(h.dec, h.decScale, t.Scale), WidthOf(t))})
	case h.isDec && t.IsFloat():
		l.packedToFloat(h.dec, h.decScale, Floating{At: to, Format: t.Format})
	case h.isFloat && t.Kind == sema.FixedBinary:
		l.add(&Assign{To: to, Value: narrowed(l.floatToBinary(h.flt, t.Scale), WidthOf(t))})
	case h.isFloat && t.Kind == sema.FixedDecimal:
		l.floatToPacked(h.flt, Packed{At: to, Digits: t.Precision}, t.Scale)
	case h.binary != nil && t.Kind == sema.FixedDecimal:
		l.binaryToPacked(h.binary, h.binScale, Packed{At: to, Digits: t.Precision}, t.Scale)
	case h.binary != nil && t.IsFloat():
		l.binaryToFloat(h.binary, h.binScale, Floating{At: to, Format: t.Format})
	default:
		return false
	}

	return true
}

// textToPacked stores the number a string reads as (A.1.4) in dst, packed
// decimal of scale dq, its excess fractional digits truncated:
// GOVAX$PLIRTL's PLIG$CVT_FROM_TEXT.
func (l *lowerer) textToPacked(t Text, dst Packed, dq int) {
	to := l.described(packedDescriptor(dst, dq), dst.At, "a converted value's descriptor")
	l.add(&Call{Routine: ConvertFromText, Args: []Value{&Addr{Of: l.textItem(t)}, &Addr{Of: to}}})
}

// textToFloat stores the number a string reads as in dst, rounded to its
// format: PLIG$CVT_FROM_TEXT.
func (l *lowerer) textToFloat(t Text, dst Floating) {
	to := l.described(floatDescriptor(dst.Format), dst.At, "a converted value's descriptor")
	l.add(&Call{Routine: ConvertFromText, Args: []Value{&Addr{Of: l.textItem(t)}, &Addr{Of: to}}})
}

// textToLong is the number a string reads as, as a longword holding the
// FIXED BINARY value of scale bq it converts to: read into FIXED
// DECIMAL(31, max(bq,0)) first, which keeps every fractional digit that
// matters (each multiple of 2^-bq has bq decimal places, so truncating to
// them truncates to a multiple of 2^-bq too), then converted as any packed
// value is.
func (l *lowerer) textToLong(t Text, bq int) Value {
	q := max(bq, 0)
	p := l.packedTemp(sema.MaxDecimal)
	l.textToPacked(t, p, q)

	return l.packedToBinary(p, q, bq)
}

// convertText is a Convert to CHARACTER(n): an arithmetic value made the
// characters PL/I converts it to (A.5) by PLIG$CVT_TEXT, padded with
// blanks or cut to n, in a temporary of n bytes; a character value (19.2's
// CHARACTER(s, n)) moved there, padded or cut.
func (l *lowerer) convertText(e *sema.Convert) Text {
	switch {
	case e.T.Kind == sema.Picture:
		return l.pictureText(e)
	case e.Operand.Type().Kind == sema.Picture:
		// A picture's characters are themselves (A.5).
		return l.textOf(e.Operand)
	}

	n := e.T.Length
	slot := l.temporary(Temporary, max(n, 1), "a converted value")
	dst := Text{At: Mem{Slot: slot}, Length: n}

	switch e.Operand.Type().Kind {
	case sema.Character:
		l.add(&Move{To: dst, From: l.textOf(e.Operand)})

		return dst
	case sema.Bit:
		b := l.bitsOf(e.Operand)
		l.bitsToText(b, dst)

		if e.T.Varying {
			dst.Len = b.Len
		}

		return dst
	}

	l.toText(l.item(e.Operand), dst)

	return dst
}

// toText converts the arithmetic value src describes (a PUT LIST item's
// descriptor) into dst's characters, padded or cut: PLIG$CVT_TEXT.
func (l *lowerer) toText(src Mem, dst Text) {
	to := l.described(Descriptor{Class: ClassS, Dtype: DtypeT, Length: dst.Length}, dst.At, "a converted value's descriptor")
	l.add(&Call{Routine: ConvertToText, Args: []Value{&Addr{Of: src}, &Addr{Of: to}}})
}

// storeCrossing stores a held value at a place of type t when the two are
// of different families, arithmetic, character, and bit, converting it
// (A.5); it reports whether it did.
func (l *lowerer) storeCrossing(to Mem, t sema.Type, h held) bool {
	if l.storeHeldPicture(to, t, h) {
		return true
	}

	switch {
	case h.isText && t.Kind == sema.FixedDecimal:
		l.textToPacked(h.text, Packed{At: to, Digits: t.Precision}, t.Scale)
	case h.isText && t.IsFloat():
		l.textToFloat(h.text, Floating{At: to, Format: t.Format})
	case h.isText && t.Kind == sema.FixedBinary:
		l.add(&Assign{To: to, Value: narrowed(l.textToLong(h.text, t.Scale), WidthOf(t))})
	case t.Kind == sema.Character && h.typ.IsArithmetic():
		text := l.heldText(h)
		l.storeText(to, t, text)
	case h.isBits && t.IsArithmetic():
		l.storeHeld(to, t, held{binary: l.bitsToLong(h.bits), typ: sema.Binary(sema.MaxBinary)})
	case h.isBits && t.Kind == sema.Character:
		dst := Text{At: Mem{Slot: l.temporary(Temporary, max(h.bits.Length, 1), "a converted value")}, Length: h.bits.Length}
		l.bitsToText(h.bits, dst)
		dst.Len = h.bits.Len
		l.storeText(to, t, dst)
	case t.Kind == sema.Bit && h.isText:
		n := h.text.Length
		b := bitStr{At: l.bitTemp(n, "a converted value"), Length: n, Len: h.text.Len}
		l.add(&Call{Routine: ConvertTextBits, Args: []Value{&Addr{Of: l.textItem(h.text)}, l.bitDesc(b)}})
		l.moveBits(bitStr{At: to, Length: t.Length}, b)
	case t.Kind == sema.Bit && h.typ.IsArithmetic():
		n := sema.BitLength(h.typ)
		b := bitStr{At: l.bitTemp(n, "a converted value"), Length: n}

		var v Value
		if h.constant != nil {
			v = &Const{Value: constValue(h.constant), W: Long}
		} else {
			v = l.heldLong(h)
		}

		l.add(&Call{Routine: ConvertLongBits, Args: []Value{v, l.bitDesc(b)}})
		l.moveBits(bitStr{At: to, Length: t.Length}, b)
	default:
		return false
	}

	return true
}

// heldText is a held arithmetic value as the characters it converts to: a
// constant's made now, any other's by PLIG$CVT_TEXT into a temporary.
func (l *lowerer) heldText(h held) Text {
	if h.constant != nil {
		s := sema.TextForm(h.constant)

		return Text{At: Mem{Datum: l.text(s)}, Length: len(s)}
	}

	var src Mem

	switch {
	case h.isDec:
		src = l.framed(decimalItem(h.typ), h.dec.At)
	case h.isFloat:
		src = l.framed(floatItem(h.typ), h.flt.At)
	default:
		temp := l.temporary(Temporary, 4, "a value for a statement")
		l.add(&Assign{To: Mem{Slot: temp}, Value: widened(h.binary)})
		src = l.framed(binaryItem(h.typ, Long), Mem{Slot: temp})
	}

	n := sema.TextLength(h.typ)
	slot := l.temporary(Temporary, n, "a converted value")
	dst := Text{At: Mem{Slot: slot}, Length: n}
	l.toText(src, dst)

	return dst
}

// GOVAX$PLIRTL's conversions involving bit strings (PHASE-124's A.5 and
// A.11), each bit string by a class UBS descriptor, each character string
// by class S: PLIG$CVT_BITS_TO_L(bits) returns the FIXED BINARY(31) integer
// the bits spell, first bit most significant (FIXEDOVERFLOW past 2³¹-1);
// PLIG$CVT_L_TO_BITS(value, bits) writes the binary digits of |value|'s
// low bits, as many as the target has, most significant first;
// PLIG$CVT_BITS_TEXT(bits, text) writes a '0' or '1' per bit, padded with
// blanks or cut; PLIG$CVT_TEXT_BITS(text, bits) the bits a string of 0s
// and 1s spells, padded with zeros or cut (ERROR for any other character).
const (
	ConvertBitsLong = "PLIG$CVT_BITS_TO_L"
	ConvertLongBits = "PLIG$CVT_L_TO_BITS"
	ConvertBitsText = "PLIG$CVT_BITS_TEXT"
	ConvertTextBits = "PLIG$CVT_TEXT_BITS"
)

// convertBits is a Convert to BIT(n) as a place: a temporary of n bits
// given a number's binary digits (sema made the operand a FIXED BINARY(31)
// integer), a character string's bits, or a bit string padded or cut
// (BIT(b, n)). A string whose length is found when the program runs gives
// the result that length.
func (l *lowerer) convertBits(e *sema.Convert) bitStr {
	n := e.T.Length
	to := bitStr{At: l.bitTemp(n, "a converted value"), Length: n}
	from := e.Operand.Type()

	switch {
	case from.Kind == sema.Bit:
		l.moveBits(to, l.bitsOf(e.Operand))
	case from.Kind == sema.Character:
		text := l.textOf(e.Operand)
		to.Len = text.Len
		l.add(&Call{Routine: ConvertTextBits, Args: []Value{&Addr{Of: l.textItem(text)}, l.bitDesc(to)}})
	default:
		l.add(&Call{Routine: ConvertLongBits, Args: []Value{l.long(e.Operand), l.bitDesc(to)}})
	}

	return to
}

// bitsToLong is a bit string's value as the FIXED BINARY(31) integer its
// bits spell: PLIG$CVT_BITS_TO_L.
func (l *lowerer) bitsToLong(b bitStr) Value {
	return l.callValue(ConvertBitsLong, l.bitDesc(b))
}

// bitsToText converts a bit string into dst's characters, a '0' or '1' per
// bit, padded with blanks or cut: PLIG$CVT_BITS_TEXT.
func (l *lowerer) bitsToText(b bitStr, dst Text) {
	to := l.described(Descriptor{Class: ClassS, Dtype: DtypeT, Length: dst.Length}, dst.At, "a converted value's descriptor")
	l.add(&Call{Routine: ConvertBitsText, Args: []Value{l.bitDesc(b), &Addr{Of: to}}})
}

// heldLong is a held arithmetic value as the FIXED BINARY(31) integer its
// conversion to bits starts from, truncated toward zero.
func (l *lowerer) heldLong(h held) Value {
	switch {
	case h.isDec:
		return l.packedToBinary(h.dec, h.decScale, 0)
	case h.isFloat:
		return l.floatToBinary(h.flt, 0)
	}

	return align(widened(h.binary), h.binScale, 0)
}
