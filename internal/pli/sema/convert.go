package sema

import (
	"math/big"
	"strings"

	"github.com/tucats/govax/internal/pli/diag"

	"github.com/tucats/govax/internal/pli/source"
	"github.com/tucats/govax/internal/vaxfloat"
)

// Conversions between arithmetic values and character strings
// (docs/planning/PHASE-124 - PLI strings bits and pictures.md, A.5; the
// 1983 manual's Appendix A and 12.4).
//
// Each conversion makes an intermediate value of the source, then fits it
// to the target:
//
//   - An arithmetic value becomes a character string of a length fixed by
//     its type (TextLength): a FIXED DECIMAL(p,q) value p+3 characters, its
//     digits right-justified with a point before the last q and a minus
//     just before the first (A.3.1.1); a FIXED BINARY(p,q) value first
//     made FIXED DECIMAL(1+⌈p/3.32⌉, ⌈q/3.32⌉), its excess fractional
//     digits truncated; a FLOAT value an E form of its decimal precision's
//     digits, rounded (A.3.1.2). The string is then padded with blanks or
//     cut, as any character value given a character target is. This is
//     exactly what PUT LIST writes (PLIGRTL's PLIG$CVT_TEXT does both),
//     except that a FIXED BINARY value with more digits than its converted
//     precision is FIXEDOVERFLOW here and a wider item in PUT LIST.
//   - A character string becomes a number by being read as an arithmetic
//     constant (A.1.4): blanks at either end, an optional sign, a fixed-
//     or floating-point decimal constant; a null or blank string is 0;
//     anything else is the ERROR condition (until Phase 127, PLIGRTL
//     signals OTS$_INPCONERR). The value is exact until its one truncation
//     or rounding to the target (A.1.1). Where a character value is an
//     operand of an arithmetic operator, its type is FIXED DECIMAL(31,0)
//     (12.4.2), so '1.5' + 1 is 2.
//
// Worked through: FIXED DECIMAL(7,5) 12.34567 is "  12.34567"; given a
// CHARACTER(4) target, "  12" (19.2's CHARACTER example). FIXED BINARY(15)
// -42 is FIXED DECIMAL(6), "    -42". FLOAT DECIMAL(2) 25E25 is " 2.5E+26".
// ' -1.5E1 ' given FIXED DECIMAL(5,1) is -15.0.
//
// A constant is converted now, by the same rules (TextForm, ParseNumber);
// a character constant that isn't a number is CONSTCONV, a warning, and is
// left to fail when the program runs. Each assignment, INITIAL value, or
// operand that crosses between arithmetic, character, and bit values is
// reported (ASSIGNCVT, INITCVT, NOTARITH: 12.4.3's warning), not one
// between arithmetic types; a conversion built-in is how not to be warned.

// class is which of the three families of computational values a type is
// in, for the implicit-conversion warnings: arithmetic, character, or bit.
func class(t Type) Kind {
	if t.IsNumeric() || t.Kind == Picture {
		return FixedDecimal
	}

	return t.Kind
}

// computational reports whether a type is one of the computational types
// the conversions are between: arithmetic (real or complex), character,
// bit, and picture.
func computational(t Type) bool {
	return t.IsNumeric() || t.IsString() || t.Kind == Picture
}

// crosses reports whether a conversion from one type to another crosses
// between arithmetic, character, and bit values.
func crosses(from, to Type) bool {
	return class(from) != class(to)
}

// TextLength is the length of the character string an arithmetic value of
// type t converts to (A.5): p+3 for FIXED DECIMAL(p,q); for FIXED
// BINARY(p,q) the same of its converted precision, 1+⌈p/3.32⌉ (1+⌈(p-q)/
// 3.32⌉ when q is negative, the value an integer of that many more bits);
// for FLOAT, its decimal precision p and p+6 (F and D), p+7 (G), or p+8
// (H): a sign, a digit, a point, p-1 digits, E, a sign, and the exponent's
// digits.
func TextLength(t Type) int {
	switch t.Kind {
	case Complex:
		// IBM's: both parts' and the I, 2p+7 for FIXED DECIMAL(p,q),
		// 2p+17 for FLOAT DECIMAL(p) (complex.go's text form).
		return 2*TextLength(t.Real()) + 1
	case FixedDecimal:
		return t.Precision + 3
	case FixedBinary:
		return binaryDigits(t) + 3
	}

	return t.DecimalPrecision() + 4 + exponentDigits(t.Format)
}

// binaryDigits is the precision of the FIXED DECIMAL value a FIXED
// BINARY(p,q) value converts to on its way to characters.
func binaryDigits(t Type) int {
	if t.Scale < 0 {
		return DecimalFromBinary(t.Precision - t.Scale)
	}

	return DecimalFromBinary(min(t.Precision, MaxBinary))
}

// binaryFraction is the fractional digits of the FIXED DECIMAL value a
// FIXED BINARY(p,q) value converts to: ⌈q/3.32⌉, 0 for q ≤ 0.
func binaryFraction(t Type) int {
	if t.Scale <= 0 {
		return 0
	}

	return (100*t.Scale + 331) / 332
}

// exponentDigits is how many digits a FLOAT value's exponent is written
// with: two for F_ and D_floating, three for G_, four for H_.
func exponentDigits(f vaxfloat.Format) int {
	switch f {
	case vaxfloat.G:
		return 3
	case vaxfloat.H:
		return 4
	}

	return 2
}

// TextForm is an arithmetic constant as the character string it converts
// to (A.5), TextLength(c.T) characters, or more for a FIXED BINARY value
// with more digits than its converted precision (as PUT LIST widens it).
func TextForm(c *Const) string {
	t := c.T

	if t.IsFloat() {
		v, err := floatOf(c, t.Format)
		if err != nil {
			v = c.Float
		}

		return floatForm(v.Rat(), min(t.DecimalPrecision(), MaxFloatDecimal), exponentDigits(t.Format))
	}

	p, q := t.Precision, t.Scale
	if t.Kind == FixedBinary {
		p, q = binaryDigits(t), binaryFraction(t)
	}

	return fixedForm(scaled(c.Rat(), Fixed(FixedDecimal, p, q)), p, q)
}

// fixedForm is A.3.1.1's characters for the integer v, a FIXED DECIMAL(p,q)
// value's digits: right-justified in p+3 characters (more if v has more
// than p digits), the point before the last q digits with at least one
// digit before it, the sign just before the first digit.
func fixedForm(v *big.Int, p, q int) string {
	digits := new(big.Int).Abs(v).String()

	if q > 0 {
		if len(digits) <= q {
			digits = strings.Repeat("0", q-len(digits)+1) + digits
		}

		digits = digits[:len(digits)-q] + "." + digits[len(digits)-q:]
	}

	if v.Sign() < 0 {
		digits = "-" + digits
	}

	width := p + 3
	if q > 0 {
		width = max(width, len(digits))
	} else {
		width = max(width, len(digits)+3-signWidth(v))
	}

	return strings.Repeat(" ", width-len(digits)) + digits
}

// signWidth is 1 for a negative value, whose minus takes the sign's place,
// 0 otherwise.
func signWidth(v *big.Int) int {
	if v.Sign() < 0 {
		return 1
	}

	return 0
}

// floatForm is A.3.1.2's characters for the value r of a FLOAT type of
// decimal precision p whose exponent has e digits: a minus or a blank, a
// digit (0 only for zero), a point, p-1 digits, E, the exponent's sign and
// digits; the value rounded to p significant digits, half up.
func floatForm(r *big.Rat, p, e int) string {
	sign := " "
	if r.Sign() < 0 {
		sign = "-"
	}

	mag := new(big.Rat).Abs(r)
	exp := 0
	digits := strings.Repeat("0", p)

	if mag.Sign() != 0 {
		// exp is the value's decimal exponent as 0.ddd x 10**exp: 10**(exp-1)
		// ≤ mag < 10**exp.
		exp = len(mag.Num().String()) - len(mag.Denom().String())
		for mag.Cmp(pow10Rat(exp)) >= 0 {
			exp++
		}

		for mag.Cmp(pow10Rat(exp-1)) < 0 {
			exp--
		}

		// The p digits, rounded half up; a carry out of them (9.99 to 10.0)
		// moves the exponent.
		s := new(big.Rat).Mul(mag, pow10Rat(p-exp))
		s.Add(s, big.NewRat(1, 2))
		n := new(big.Int).Quo(s.Num(), s.Denom())

		if len(n.String()) > p {
			n.Quo(n, big.NewInt(10))
			exp++
		}

		digits = n.String()
		exp-- // d.ddd x 10**(exp-1)
	}

	esign := "+"
	if exp < 0 {
		esign, exp = "-", -exp
	}

	ed := big.NewInt(int64(exp)).String()
	ed = strings.Repeat("0", max(0, e-len(ed))) + ed

	return sign + digits[:1] + "." + digits[1:] + "E" + esign + ed
}

// pow10Rat is 10**n as a rational, n of either sign.
func pow10Rat(n int) *big.Rat {
	p := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(abs(n))), nil)
	if n < 0 {
		return new(big.Rat).SetFrac(big.NewInt(1), p)
	}

	return new(big.Rat).SetInt(p)
}

// maxExponent is the largest exponent ParseNumber keeps: a value of more
// is past every target's range, of less below every target's last place,
// and a larger one would only take time to compute.
const maxExponent = 1000

// ParseNumber reads a character string as an arithmetic constant (A.1.4):
// blanks at either end; an optional sign; digits with at most one point,
// at least one digit; then optionally E (or e), an optional sign, and
// digits. A null or all-blank string is 0. It returns the value exactly
// as a FIXED DECIMAL constant's digits and scale (an exponent folded in),
// and whether the string is a number. Blanks within it are not allowed
// (unconfirmed: the manual says only "a valid arithmetic constant"; IBM
// allows blanks only at the ends too). PLIGRTL's PLIG$CVT_FROM_TEXT
// reads by the same rule.
func ParseNumber(text string) (v *big.Int, scale int, ok bool) {
	s := strings.Trim(text, " ")
	if s == "" {
		return new(big.Int), 0, true
	}

	negative := false

	if s[0] == '+' || s[0] == '-' {
		negative = s[0] == '-'
		s = s[1:]
	}

	var mantissa strings.Builder

	point, seen, frac := false, false, 0

	for s != "" && (s[0] >= '0' && s[0] <= '9' || s[0] == '.') {
		switch {
		case s[0] == '.' && point:
			return nil, 0, false
		case s[0] == '.':
			point = true
		default:
			mantissa.WriteByte(s[0])

			seen = true

			if point {
				frac++
			}
		}

		s = s[1:]
	}

	if !seen {
		return nil, 0, false
	}

	exp := 0

	if s != "" && (s[0] == 'E' || s[0] == 'e') {
		s = s[1:]

		eneg := false
		if s != "" && (s[0] == '+' || s[0] == '-') {
			eneg = s[0] == '-'
			s = s[1:]
		}

		if s == "" {
			return nil, 0, false
		}

		for s != "" && s[0] >= '0' && s[0] <= '9' {
			exp = min(10*exp+int(s[0]-'0'), maxExponent)
			s = s[1:]
		}

		if eneg {
			exp = -exp
		}
	}

	if s != "" {
		return nil, 0, false
	}

	v, _ = new(big.Int).SetString(mantissa.String(), 10)
	if negative {
		v.Neg(v)
	}

	scale = frac - exp
	if scale < 0 {
		v.Mul(v, new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(-scale)), nil))
		scale = 0
	}

	return v, scale, true
}

// toText converts an arithmetic value to a character target of type to:
// a constant now, to its TextForm fitted to the target; any other value to
// a Convert of its TextLength's characters, which the target's store fits.
func (a *analyzer) toText(value Expr, to Type) Expr {
	if c, ok := value.(*Const); ok {
		text := TextForm(c)

		return convertString(&Const{T: Char(len(text)), Text: text, Pos: c.Pos}, to)
	}

	return &Convert{Operand: value, T: Char(TextLength(value.Type()))}
}

// fromText converts a character value to arithmetic type to: a constant
// now, if it is a number (A.1.4), with convertConst's checks of the
// target's range; one that isn't is CONSTCONV, a warning, and is converted
// when the program runs, where it fails. ok is false only when an error
// was reported.
func (a *analyzer) fromText(value Expr, to Type) (Expr, bool) {
	c, isConst := value.(*Const)
	if !isConst {
		return &Convert{Operand: value, T: to}, true
	}

	// A complex value's text gives a real target its real part (IBM's
	// rule, a govax extension: complex.go).
	re, _ := SplitComplex(c.Text)

	v, scale, ok := ParseNumber(re)
	if !ok {
		a.report("CONSTCONV", c.Pos, quoted(c.Text), to.String())

		return &Convert{Operand: value, T: to}, true
	}

	number := &Const{T: Fixed(FixedDecimal, max(1, len(new(big.Int).Abs(v).String())), scale), Value: v, Pos: c.Pos}

	converted, good := a.convertConst(number, to)
	if !good {
		return &broken{pos: c.Pos}, false
	}

	return converted, true
}

// quoted is a character constant as PL/I writes it, for a message.
func quoted(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

// textOperand is the type a character value has as an operand of an
// arithmetic operator or built-in (12.4.2): FIXED DECIMAL(31,0).
var textOperand = Decimal(MaxDecimal)

// arithOperand is a value where an arithmetic one is needed, an operand of
// + - * / ** or prefix + and -, or an arithmetic built-in's argument: an
// arithmetic value as it is; a character string converted to FIXED
// DECIMAL(31,0) (12.4.2), a bit string to FIXED BINARY(31,0), with
// NOTARITH. what says where, for the message.
func (a *analyzer) arithOperand(e Expr, what string) Expr {
	switch t := e.Type(); {
	case t.Kind == Invalid, t.IsArithmetic():
		return e
	case t.IsComplex():
		a.report("COMPLEXUSE", e.Position(), what)

		return &broken{pos: e.Position()}
	case t.Kind == Picture:
		return a.picValue(e)
	case t.Kind == Character:
		a.report("NOTARITH", e.Position(), t.String(), textOperand.String(), what)

		converted, _ := a.fromText(e, textOperand)

		return converted
	case t.Kind == Bit:
		a.report("NOTARITH", e.Position(), t.String(), Binary(MaxBinary).String(), what)

		converted, ok := a.fromBits(e, Binary(MaxBinary))
		if ok {
			return converted
		}
	default:
		a.notImpl(e.Position(), diag.Article(t.String())+" value "+what)
	}

	return &broken{pos: e.Position()}
}

// numericOperand is arithOperand, but a complex value is taken as it is:
// an operand of an operator that complex values have (+ - * / **).
func (a *analyzer) numericOperand(e Expr, what string) Expr {
	if e.Type().IsComplex() {
		return e
	}

	return a.arithOperand(e, what)
}

// charBuiltin types CHARACTER(x[,l]) (19.2): x converted to a character
// string by A.5's rules, the conversion built-in that makes no warning; with
// l, from 0 to 32767, the result is CHARACTER(l), the converted string
// padded with blanks or cut. 19.2's example: FIXED DECIMAL(7,5) 12.34567
// is "  12.34567", and with l = 4 "  12". A character x is itself, a bit
// string its 0s and 1s, a picture its characters. A computed l makes the
// string on the stack (A.8): FnCharacter.
func (a *analyzer) charBuiltin(c *builtinCall) Expr {
	if !a.argCount(c, 1, 2) {
		return &broken{pos: c.pos}
	}

	x := a.expr(c.args[0])
	if x.Type().Kind == Invalid {
		return x
	}

	length, computed, ok := a.resultLength(c)
	if !ok {
		return &broken{pos: c.pos}
	}

	x = a.charOf(c, x, length)

	switch {
	case x.Type().Kind == Invalid, computed == nil:
		return x
	case !a.needStack(computed.Position(), "CHARACTER with a computed length"):
		return &broken{pos: c.pos}
	}

	return &BuiltinCall{Fn: FnCharacter, Args: []Expr{x, computed}, T: VaryingChar(MaxLength), Pos: c.pos}
}

// charOf is CHARACTER(x, l)'s value, or CHARACTER(x)'s for l < 0.
func (a *analyzer) charOf(c *builtinCall, x Expr, length int) Expr {
	xt := x.Type()
	_, isConst := x.(*Const)

	switch {
	case xt.IsArithmetic() && length < 0:
		return a.toText(x, Char(TextLength(xt)))
	case xt.IsArithmetic() && isConst:
		return a.toText(x, Char(length))
	case xt.IsArithmetic():
		return &Convert{Operand: x, T: Char(length)}
	case xt.Kind == Picture:
		x = picText(x)
	case xt.Kind == Bit:
		x = bitsToText(x, Type{Kind: Character, Length: xt.Length, Varying: xt.Varying})
	case xt.Kind != Character:
		a.report("BADCONARG", x.Position(), c.name, xt.String())

		return &broken{pos: c.pos}
	}

	_, isConst = x.(*Const)

	switch {
	case length < 0:
		return x
	case isConst:
		return convertString(x, Char(length))
	}

	return &Convert{Operand: x, T: Char(length)}
}

// Conversions involving bit strings (A.5): a number becomes the binary
// digits of its absolute value's integral part, BitLength of them, the
// first the most significant; a bit string becomes the nonnegative FIXED
// BINARY(31) integer its bits spell, the first the most significant, and
// FIXEDOVERFLOW at 2³¹ or more; a bit string becomes a character string of
// a '0' or '1' per bit, and a character string of nothing but those
// becomes the bits they spell (any other character is ERROR). Each
// intermediate is then fitted to the target: a bit string padded with
// zeros or cut on the right (8.4.2), a character string with blanks.
//
// Worked through: BIT(10) given the constant 1, FIXED DECIMAL(1), is
// ⌈3.32⌉ = 4 bits, '0001'B, padded to '0001000000'B (8.4.4's example);
// FIXED BINARY(15) -6 is '000000000000110'B; '1010'B is 10.

// BitLength is the length of the bit string an arithmetic value of type t
// converts to (IBM's rule, which 8.4.4's example needs; the review's
// question 5): FIXED BINARY(p,q) p-q bits, FIXED DECIMAL(p,q) ⌈3.32·(p-q)⌉,
// FLOAT BINARY(p) p, FLOAT DECIMAL(p) ⌈3.32·p⌉, each from 0 to 31.
func BitLength(t Type) int {
	var n int

	switch t.Kind {
	case FixedBinary:
		n = t.Precision - t.Scale
	case FixedDecimal:
		n = bitsOfDigits(t.Precision - t.Scale)
	case FloatBinary:
		n = t.Precision
	default:
		n = bitsOfDigits(t.Precision)
	}

	return min(max(n, 0), MaxBinary)
}

// bitsText is the n binary digits of v's low bits, the most significant
// first, as a bit-string constant's text.
func bitsText(v *big.Int, n int) string {
	var b strings.Builder

	for i := n - 1; i >= 0; i-- {
		b.WriteByte('0' + byte(v.Bit(i)))
	}

	return b.String()
}

// longLimit is 2³¹, the least value no FIXED BINARY(31) holds.
var longLimit = new(big.Int).Lsh(big.NewInt(1), MaxBinary)

// integral is an arithmetic value as the FIXED BINARY(31) integer its
// conversion to bits starts from: itself if it is one already, else
// converted (truncated toward zero) when the program runs.
func integral(value Expr) Expr {
	if t := value.Type(); t.Kind == FixedBinary && t.Scale == 0 {
		return value
	}

	return &Convert{Operand: value, T: Binary(MaxBinary)}
}

// toBits converts a computational value to a bit-string target of type to:
// a constant now (CONSTRANGE for a number past 31 bits, CONSTCONV for a
// string that isn't 0s and 1s, left to fail when the program runs); any
// other value to a Convert of its intermediate length, which the store
// fits. ok is false only when an error was reported.
func (a *analyzer) toBits(value Expr, to Type) (Expr, bool) {
	t := value.Type()
	c, isConst := value.(*Const)

	switch {
	case t.IsArithmetic() && isConst:
		r := c.Rat()
		v := new(big.Int).Quo(r.Num(), r.Denom())
		v.Abs(v)

		if v.Cmp(longLimit) >= 0 {
			a.report("CONSTRANGE", c.Pos, c.Literal(), Binary(MaxBinary).String())

			return &broken{pos: c.Pos}, false
		}

		return convertString(&Const{T: Bits(BitLength(t)), Text: bitsText(v, BitLength(t)), Pos: c.Pos}, to), true
	case t.IsArithmetic():
		return &Convert{Operand: integral(value), T: Bits(BitLength(t))}, true
	case t.Kind == Character && isConst:
		if strings.Trim(c.Text, "01") != "" {
			a.report("CONSTCONV", c.Pos, quoted(c.Text), to.String())

			return &Convert{Operand: value, T: Bits(t.Length)}, true
		}

		return convertString(&Const{T: Bits(len(c.Text)), Text: c.Text, Pos: c.Pos}, to), true
	case t.Kind == Character:
		return &Convert{Operand: value, T: Type{Kind: Bit, Length: t.Length, Varying: t.Varying}}, true
	}

	return value, true
}

// fromBits converts a bit string to arithmetic type to: the FIXED
// BINARY(31) integer its bits spell (a constant's now, CONSTRANGE at 2³¹
// or more), then converted to to as any arithmetic value is.
func (a *analyzer) fromBits(value Expr, to Type) (Expr, bool) {
	c, isConst := value.(*Const)
	if !isConst {
		return a.convertTo(&Convert{Operand: value, T: Binary(MaxBinary)}, to, value.Position(), "")
	}

	v, _ := new(big.Int).SetString("0"+c.Text, 2)
	if v.Cmp(longLimit) >= 0 {
		a.report("CONSTRANGE", c.Pos, quoted(c.Text)+"B", Binary(MaxBinary).String())

		return &broken{pos: c.Pos}, false
	}

	number := &Const{T: Binary(MaxBinary), Value: v, Pos: c.Pos, Converted: true}

	return a.convertTo(number, to, c.Pos, "")
}

// bitsToText converts a bit string to a character target of type to: a
// constant's 0s and 1s now; any other a Convert to as many characters as
// it has bits, which the store fits.
func bitsToText(value Expr, to Type) Expr {
	if c, ok := value.(*Const); ok {
		return convertString(&Const{T: Char(len(c.Text)), Text: c.Text, Pos: c.Pos}, to)
	}

	t := value.Type()

	return &Convert{Operand: value, T: Type{Kind: Character, Length: t.Length, Varying: t.Varying}}
}

// bitBuiltin types BIT(x[,l]) (19.2): x converted to a bit string by
// A.5's rules, without a warning; with l, from 0 to 32767, the result is
// BIT(l), the converted string padded with zeros or cut. A computed l makes
// the string on the stack (A.8): FnBit.
func (a *analyzer) bitBuiltin(c *builtinCall) Expr {
	if !a.argCount(c, 1, 2) {
		return &broken{pos: c.pos}
	}

	x := a.expr(c.args[0])
	if x.Type().Kind == Invalid {
		return x
	}

	length, computed, ok := a.resultLength(c)
	if !ok {
		return &broken{pos: c.pos}
	}

	x = a.bitOf(c, x, length)

	switch {
	case x.Type().Kind == Invalid, computed == nil:
		return x
	case !a.needStack(computed.Position(), "BIT with a computed length"):
		return &broken{pos: c.pos}
	}

	return &BuiltinCall{Fn: FnBit, Args: []Expr{x, computed}, T: Type{Kind: Bit, Length: MaxLength, Varying: true}, Pos: c.pos}
}

// bitOf is BIT(x, l)'s value, or BIT(x)'s for l < 0.
func (a *analyzer) bitOf(c *builtinCall, x Expr, length int) Expr {
	xt := x.Type()

	if xt.Kind == Picture {
		x = a.picValue(x)
		xt = x.Type()
	}

	if !xt.IsArithmetic() && !xt.IsString() {
		a.report("BADCONARG", x.Position(), c.name, xt.String())

		return &broken{pos: c.pos}
	}

	if xt.Kind == Bit && length < 0 {
		return x
	}

	if xt.Kind != Bit {
		to := Bits(length)
		if length < 0 {
			to = Type{Kind: Bit, Length: xt.Length, Varying: xt.Varying}
			if xt.IsArithmetic() {
				to = Bits(BitLength(xt))
			}
		}

		converted, good := a.toBits(x, to)
		if !good {
			return &broken{pos: c.pos}
		}

		if length < 0 {
			return converted
		}

		x = converted
	}

	if _, isConst := x.(*Const); isConst {
		return convertString(x, Bits(length))
	}

	return &Convert{Operand: x, T: Bits(length)}
}

// resultLength is a conversion built-in's optional second argument, the
// result's length: a constant from 0 to 32767 (-1 if there is none), or
// computed, the expression returned. ok is false when it was reported.
func (a *analyzer) resultLength(c *builtinCall) (int, Expr, bool) {
	if len(c.args) < 2 {
		return -1, nil, true
	}

	e := a.integerArg(c, 1)

	switch n, ok := intConst(e); {
	case e.Type().Kind == Invalid:
		return 0, nil, false
	case !ok:
		return -1, e, true
	case n < 0 || n > MaxLength:
		a.report("BADLENGTH", e.Position(), "result", c.name, MaxLength)

		return 0, nil, false
	default:
		return int(n), nil, true
	}
}

// needStack reports whether a string whose length is known only when the
// program runs, made on the stack (A.8), may be made here: in a statement
// whose code gives the room back (stackOK). Anywhere else, a declaration's
// extent or a DO's limit, it is NOTIMPL, what saying what it is.
func (a *analyzer) needStack(pos source.Pos, what string) bool {
	if !a.stackOK {
		a.notImpl(pos, what+" outside the expression of a statement")

		return false
	}

	a.stackUsed++

	return true
}

// Pictures as values (A.4, A.5, A.6): a picture is its FIXED DECIMAL(p,q)
// value where a number is needed (picValue: extracted, 8.2.4.3), its
// characters where a string is (picText: in a comparison with a character
// string, ||, CHARACTER(), SUBSTR, and a character target), and any value
// given a picture is made FIXED DECIMAL(p,q) by the rules above and then
// edited (toPicture, 8.2.4.2). A constant is extracted or edited now by
// package picture, the run time's own model.

// picValue is a picture's value: a constant's extracted now, any other a
// Convert to FIXED DECIMAL(p,q), which PLIGRTL extracts.
func (a *analyzer) picValue(e Expr) Expr {
	t := e.Type()

	if c, ok := e.(*Const); ok {
		if v, good := t.Pic().Extract(c.Text); good {
			return &Const{T: t.PictureValue(), Value: v, Pos: c.Pos}
		}
	}

	return &Convert{Operand: e, T: t.PictureValue()}
}

// picText is a picture's characters, CHARACTER(n).
func picText(e Expr) Expr {
	t := e.Type()

	if c, ok := e.(*Const); ok {
		return &Const{T: Char(t.Length), Text: c.Text, Pos: c.Pos}
	}

	return &Convert{Operand: e, T: Char(t.Length)}
}

// toPicture converts a value to picture type to: the same picture's
// characters as they are; anything else made FIXED DECIMAL(p,q) and
// edited, a constant now (CONSTCONV for a negative one given a picture
// without a sign, left to fail when the program runs), any other value a
// Convert to the picture, which PLIGRTL edits.
func (a *analyzer) toPicture(value Expr, to Type, pos source.Pos) (Expr, bool) {
	if value.Type() == to {
		return value, true
	}

	dec, ok := a.convertTo(value, to.PictureValue(), pos, "")
	if !ok {
		return dec, false
	}

	if c, isConst := dec.(*Const); isConst {
		text, err := to.Pic().Edit(c.Value)
		if err == nil {
			return &Const{T: to, Text: text, Pos: c.Pos}, true
		}

		a.report("CONSTCONV", c.Pos, c.Literal(), to.String())
	}

	return &Convert{Operand: dec, T: to}, true
}

// validBuiltin types VALID(x) (19.2): x a reference to a picture variable
// or element; BIT(1), '1'B when its characters are ones the picture can
// make.
func (a *analyzer) validBuiltin(c *builtinCall) Expr {
	if !a.argCount(c, 1, 1) {
		return &broken{pos: c.pos}
	}

	x := a.expr(c.args[0])
	t := x.Type()

	if t.Kind == Invalid {
		return x
	}

	switch x.(type) {
	case *Ref, *Elem:
		if t.Kind == Picture {
			return &BuiltinCall{Fn: FnValid, Args: []Expr{x}, T: bit1, Pos: c.pos}
		}
	}

	a.report("BUILTINTYPE", x.Position(), c.name, "a reference to a picture", "this "+t.String()+" value")

	return &broken{pos: c.pos}
}
