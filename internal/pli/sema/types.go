package sema

import (
	"fmt"

	"github.com/tucats/govax/internal/pli/picture"
	"github.com/tucats/govax/internal/vaxfloat"
)

// Kind is what family a Type is.
type Kind int

// The kinds of type sema computes with.
const (
	// Invalid is the type of an expression already reported as wrong or
	// not implemented. Nothing reports anything about it again, so one
	// mistake gives one message.
	Invalid Kind = iota

	// FixedBinary is FIXED BINARY(p,q): a two's complement integer a in a
	// byte, word, or longword, meaning a·2⁻ᵠ (8.2.1, 8.2.6).
	FixedBinary

	// FixedDecimal is FIXED DECIMAL(p,q): VAX packed decimal of p digits,
	// the decimal point q digits from the right (8.2.2). VAX-11 PL/I's
	// integer constants are FIXED DECIMAL too (8.2.1).
	FixedDecimal

	// FloatBinary and FloatDecimal are FLOAT BINARY(p) and FLOAT
	// DECIMAL(p): one of the VAX's F, D, G, and H formats, chosen by the
	// precision (Table 8-3, FloatFormat). The base only says how the
	// precision is counted, in bits or in digits (8.2.3.2).
	FloatBinary
	FloatDecimal

	// Character is CHARACTER(n), or CHARACTER(n) VARYING when the type's
	// Varying is set (8.3.2).
	Character

	// Bit is BIT(n) (8.4): n bits, the first the lowest bit of the lowest
	// byte (Phase 124's A.2). A comparison's value is BIT(1). An
	// expression's type is VARYING when its length is known only when the
	// program runs (a SUBSTR of a computed length, a || of one), at most
	// Length; PL/I has no BIT VARYING variables.
	Bit

	// Structure is a major or minor structure (10.2), or one element of an
	// array of them, as a whole: its Length is its size in bytes. It is
	// never an operand, only an assignment's target or value and a PUT
	// LIST item.
	Structure

	// LabelValue is a LABEL value (14.6): a statement and the block
	// activation it is in, two longwords, its address and the activation's
	// frame pointer (PHASE-119's Decision 10).
	LabelValue

	// EntryValue is an ENTRY value (13.2.1.2): an entry point and the
	// static link its call needs, two longwords, the routine's address and
	// the frame pointer of the activation it was taken in (0 for an
	// external procedure's).
	EntryValue

	// PointerValue is a POINTER (9.5.1.1): a longword, an address; NULL()
	// is 0 (Phase 126's A.2).
	PointerValue

	// OffsetValue is an OFFSET (9.5.1.2): a longword, a byte offset from
	// its area's start; the null offset is 0 (Phase 126's A.5).
	OffsetValue

	// AreaValue is an AREA(n) (9.5.1.2): n bytes, its first longword
	// reserved and zero; Length is n.
	AreaValue

	// FileValue is a FILE value (16.1.1): a longword, the address of the
	// file's block, the file constant's program section (PLIGRTL's
	// file control block's address, then its description: PHASE-128's
	// A.2). A file constant names its block; a FILE VARIABLE holds one's
	// address.
	FileValue

	// Picture is PICTURE 'p' (8.2.4): Length characters, holding a FIXED
	// DECIMAL(Precision, Scale) value edited by the picture, whose text,
	// iteration factors expanded, is Picture (internal/pli/picture). In
	// an arithmetic context it is that value (PictureValue), in a
	// character one its characters (Phase 124's A.4).
	Picture

	// Complex is IBM's COMPLEX mode (a govax extension,
	// docs/planning/PHASE-136 - PLI COMPLEX.md): two values of one real
	// arithmetic type side by side, the real part first. Part is that
	// type's kind, FIXED BINARY, FIXED DECIMAL, FLOAT BINARY, or FLOAT
	// DECIMAL, and Precision, Scale, and Format are its; Real is the
	// part's whole type. A complex type is no arithmetic type to
	// IsArithmetic, so that every rule written for real values refuses it
	// until it is taught complex values (complex.go).
	Complex
)

// MaxBinary and MaxDecimal are the largest precisions of FIXED BINARY and
// FIXED DECIMAL (8.2.1, 8.2.2): IBM's M and N in the derived-precision
// rules (arith.go).
const (
	MaxBinary  = 31
	MaxDecimal = 31
)

// The largest floating precisions (8.2.3.2, Table 8-3): 113 bits or 34
// digits under /G_FLOAT, which alone makes H_floating possible; 53 bits or
// 15 digits, D_floating, without it (Phase 123's A.2).
const (
	MaxFloatBinary  = 113
	MaxFloatDecimal = 34
	MaxDBinary      = 53
	MaxDDecimal     = 15
)

// MaxLength is the longest CHARACTER value (8.3: 32767 characters).
const MaxLength = 32767

// Type is a value's type: its kind and its precision and scale (an
// arithmetic type's) or length (a string's).
type Type struct {
	Kind Kind

	// Precision is an arithmetic type's number of binary or decimal
	// digits: a FIXED type's whole value, a FLOAT type's mantissa.
	Precision int

	// Scale is a FIXED type's scale factor q, its fractional digits: from
	// -31 to p for binary, 0 to p for decimal (8.2.6). FLOAT has none.
	Scale int

	// Format is a FLOAT type's VAX format, F, D, G, or H (FloatFormat).
	Format vaxfloat.Format

	// Part is a Complex type's parts' kind (FixedBinary ... FloatDecimal).
	Part Kind

	// Length is a CHARACTER or BIT type's length, in characters or bits:
	// a VARYING one's maximum.
	Length int

	// Varying is set on CHARACTER(n) VARYING: a variable's current length
	// is a word before its characters (8.3.2.2), and an expression's is
	// known only when the program runs (a VARYING operand's ||, a SUBSTR
	// of a length the program computes), at most Length.
	Varying bool

	// Picture is a PICTURE type's picture, its iteration factors expanded.
	Picture string

	// Star is set on a CHARACTER string (or a BIT(*) parameter's bit
	// string, starBits) whose length is known only when the program runs
	// and whose storage has no length word: a
	// CHARACTER(*) parameter's (its argument's length) or an AUTOMATIC
	// CHARACTER(n) with n an expression (evaluated at block entry). Such a
	// type is VARYING too, at most Length, for every rule that needs only
	// "a length known when the program runs"; assignment to one pads and
	// cuts as to a fixed string. Its variable's slot holds the string's
	// address and its length (Phase 125's A.7).
	Star bool

	// MaxStar is set on a CHARACTER(*) VARYING parameter's type: a VARYING
	// string, its current length in the word before its characters as
	// any VARYING string's, whose maximum is its argument's, which a class
	// VS descriptor gives when the program runs. Length is MaxLength, the
	// most it can be; its variable's slot holds the string's address and
	// that maximum (docs/planning/PHASE-130 - PLI and VMS.md, A.11).
	MaxStar bool
}

// starChar is the type of a CHARACTER string of a run-time length.
var starChar = Type{Kind: Character, Length: MaxLength, Varying: true, Star: true}

// starVarying is a CHARACTER(*) VARYING parameter's type.
var starVarying = Type{Kind: Character, Length: MaxLength, Varying: true, MaxStar: true}

// starBits is a BIT(*) parameter's type: a bit string whose length is its
// argument's, known when the program runs, as a CHARACTER(*)'s is (Star,
// and Varying for every rule that needs only a run-time length). Its
// variable's slot holds the class UBS descriptor's address, length, and
// first bit's position (A.11).
var starBits = Type{Kind: Bit, Length: MaxLength, Varying: true, Star: true}

// PictureOf is the type of a picture read by package picture.
func PictureOf(p *picture.Picture) Type {
	return Type{Kind: Picture, Precision: p.Precision, Scale: p.Scale, Length: p.Length, Picture: p.Text}
}

// PictureValue is the FIXED DECIMAL(p,q) type a picture's value has.
func (t Type) PictureValue() Type { return Fixed(FixedDecimal, t.Precision, t.Scale) }

// Pic is a PICTURE type's picture, read again (it was checked when it was
// declared).
func (t Type) Pic() *picture.Picture {
	p, err := picture.Parse(t.Picture)
	if err != nil {
		panic("sema: a PICTURE type's picture is bad: " + err.Error())
	}

	return p
}

// The types sema makes most often.
var (
	invalid = Type{Kind: Invalid}
	bit1    = Type{Kind: Bit, Length: 1}
)

// Binary is FIXED BINARY(p).
func Binary(p int) Type { return Type{Kind: FixedBinary, Precision: p} }

// Decimal is FIXED DECIMAL(p).
func Decimal(p int) Type { return Type{Kind: FixedDecimal, Precision: p} }

// Fixed is FIXED BINARY(p,q) or FIXED DECIMAL(p,q), by kind.
func Fixed(kind Kind, p, q int) Type { return Type{Kind: kind, Precision: p, Scale: q} }

// Float is FLOAT BINARY(p) or FLOAT DECIMAL(p), by kind, in its format
// (FloatFormat).
func Float(kind Kind, p int, gFloat bool) Type {
	return Type{Kind: kind, Precision: p, Format: FloatFormat(kind == FloatBinary, p, gFloat)}
}

// Char is CHARACTER(n).
func Char(n int) Type { return Type{Kind: Character, Length: n} }

// VaryingChar is CHARACTER(n) VARYING.
func VaryingChar(n int) Type { return Type{Kind: Character, Length: n, Varying: true} }

// Bits is BIT(n).
func Bits(n int) Type { return Type{Kind: Bit, Length: n} }

// VaryingBits is a bit string's type whose length is known only when the
// program runs, at most n: an expression's, never a variable's.
func VaryingBits(n int) Type { return Type{Kind: Bit, Length: n, Varying: true} }

// ComplexOf is the complex type whose parts are of the real arithmetic
// type t.
func ComplexOf(t Type) Type {
	t.Part, t.Kind = t.Kind, Complex

	return t
}

// Real is a complex type's parts' type; any other type is itself.
func (t Type) Real() Type {
	if t.Kind != Complex {
		return t
	}

	t.Kind, t.Part = t.Part, Invalid

	return t
}

// IsComplex reports whether the type is complex.
func (t Type) IsComplex() bool { return t.Kind == Complex }

// IsNumeric reports whether the type is arithmetic, real or complex.
func (t Type) IsNumeric() bool { return t.IsArithmetic() || t.Kind == Complex }

// IsString reports whether the type is CHARACTER or BIT.
func (t Type) IsString() bool { return t.Kind == Character || t.Kind == Bit }

// IsPair reports whether the type is a LABEL or ENTRY value: two
// longwords, an address and a frame, which only = and ^= compare and
// which only a variable of the same kind may be given.
func (t Type) IsPair() bool { return t.Kind == LabelValue || t.Kind == EntryValue }

// IsLocator reports whether the type is a POINTER (or, with areas, an
// OFFSET): a longword address.
func (t Type) IsLocator() bool { return t.Kind == PointerValue || t.Kind == OffsetValue }

// Noncomputational reports whether the type is a LABEL, ENTRY, or
// locator value: compared only by = and ^=, given only a value of its own
// kind.
func (t Type) Noncomputational() bool {
	return t.IsPair() || t.IsLocator() || t.Kind == AreaValue || t.Kind == FileValue
}

// FloatFormat is Table 8-3, the VAX format of FLOAT BINARY(p) (binary) or
// FLOAT DECIMAL(p):
//
//	FLOAT DECIMAL(p)   FLOAT BINARY(p)    format
//	1 <= p <= 7        1 <= p <= 24       F
//	8 <= p <= 15       25 <= p <= 53      D, or G under /G_FLOAT (note 1)
//	16 <= p <= 34      54 <= p <= 113     H, only under /G_FLOAT (note 2)
//
// Without /G_FLOAT a precision past 53 bits or 15 digits was made one of
// them when it was declared (FLOATPREC), so it is D here.
func FloatFormat(binary bool, p int, gFloat bool) vaxfloat.Format {
	single, double := 7, MaxDDecimal
	if binary {
		single, double = 24, MaxDBinary
	}

	switch {
	case p <= single:
		return vaxfloat.F
	case p <= double && gFloat:
		return vaxfloat.G
	case p <= double || !gFloat:
		return vaxfloat.D
	}

	return vaxfloat.H
}

// IsFixed reports whether the type is FIXED, binary or decimal.
func (t Type) IsFixed() bool {
	return t.Kind == FixedBinary || t.Kind == FixedDecimal
}

// IsFloat reports whether the type is FLOAT, binary or decimal.
func (t Type) IsFloat() bool {
	return t.Kind == FloatBinary || t.Kind == FloatDecimal
}

// IsArithmetic reports whether the type is FIXED or FLOAT.
func (t Type) IsArithmetic() bool { return t.IsFixed() || t.IsFloat() }

// IsBinary reports whether an arithmetic type's base is BINARY.
func (t Type) IsBinary() bool {
	return t.Kind == FixedBinary || t.Kind == FloatBinary
}

// IsInteger reports whether the type is FIXED with a scale factor of 0, the
// "integer" a subscript or count needs (10.1.2).
func (t Type) IsInteger() bool { return t.IsFixed() && t.Scale == 0 }

// Size is how many bytes a variable of the type takes (8.2.1, 8.2.2.2,
// Table 8-2, 8.3): FIXED BINARY(p) a byte up to 7 digits, a word up to 15,
// a longword up to 31; FIXED DECIMAL(p) ⌊p/2⌋+1 bytes of packed decimal;
// FLOAT its format's 4, 8, or 16 bytes; CHARACTER(n) n bytes, and VARYING
// two more, its length word (19.2's SIZE: CHARACTER(5) VARYING is 7).
func (t Type) Size() int {
	switch t.Kind {
	case FixedBinary:
		switch {
		case t.Precision <= 7:
			return 1
		case t.Precision <= 15:
			return 2
		default:
			return 4
		}
	case FixedDecimal:
		return t.Precision/2 + 1
	case FloatBinary, FloatDecimal:
		return t.Format.Size()
	case Character:
		switch {
		case t.Star:
			return 8 // its address and its length
		case t.Varying:
			return t.Length + 2
		}

		return t.Length
	case Bit:
		return (t.Length + 7) / 8
	case Structure, Picture:
		return t.Length
	case Complex:
		return 2 * t.Real().Size()
	case LabelValue, EntryValue:
		return 8
	case PointerValue, OffsetValue, FileValue:
		return 4
	case AreaValue:
		if t.Star {
			return 8 // its address and its extent
		}

		return t.Length
	}

	return 0
}

// Align is the boundary a variable of the type is placed on in the frame:
// a binary number's own size, a floating one and a structure a longword
// (Phase 121's A.8, govax's choice), a VARYING string its length word's
// word, anything else a byte.
func (t Type) Align() int {
	switch t.Kind {
	case FixedBinary:
		return t.Size()
	case Complex:
		// "the alignment requirements are the same" as the real
		// counterpart's (IBM, 158).
		return t.Real().Align()
	case FloatBinary, FloatDecimal, Structure, LabelValue, EntryValue, PointerValue, OffsetValue, AreaValue, FileValue:
		return 4
	case Character:
		if t.Star {
			return 4
		}

		if t.Varying {
			return 2
		}
	}

	return 1
}

// String is the type as PL/I writes it, for messages and the storage map:
// FIXED BINARY(31), FIXED DECIMAL(7,2), FLOAT BINARY(53), CHARACTER(10).
func (t Type) String() string {
	switch t.Kind {
	case FixedBinary:
		return "FIXED BINARY" + t.precision()
	case FixedDecimal:
		return "FIXED DECIMAL" + t.precision()
	case FloatBinary:
		return "FLOAT BINARY" + t.precision()
	case FloatDecimal:
		return "FLOAT DECIMAL" + t.precision()
	case Complex:
		return "COMPLEX " + t.Real().String()
	case Character:
		switch {
		case t.Star:
			return "CHARACTER(*)"
		case t.MaxStar:
			return "CHARACTER(*) VARYING"
		case t.Varying:
			return fmt.Sprintf("CHARACTER(%d) VARYING", t.Length)
		}

		return fmt.Sprintf("CHARACTER(%d)", t.Length)
	case Bit:
		if t.Star {
			return "BIT(*)"
		}

		return fmt.Sprintf("BIT(%d)", t.Length)
	case Structure:
		return fmt.Sprintf("structure of %d bytes", t.Length)
	case Picture:
		return "PICTURE '" + t.Picture + "'"
	case LabelValue:
		return "LABEL"
	case EntryValue:
		return "ENTRY"
	case PointerValue:
		return "POINTER"
	case FileValue:
		return "FILE"
	case OffsetValue:
		return "OFFSET"
	case AreaValue:
		if t.Star {
			return "AREA(*)"
		}

		return fmt.Sprintf("AREA(%d)", t.Length)
	}

	return "invalid"
}

// precision is an arithmetic type's (p) or (p,q), the scale written only
// when it isn't 0.
func (t Type) precision() string {
	if t.Scale != 0 {
		return fmt.Sprintf("(%d,%d)", t.Precision, t.Scale)
	}

	return fmt.Sprintf("(%d)", t.Precision)
}

// Short is the type as the dump writes it after an expression: BIN(31),
// DEC(7,2), FLT BIN(24) F, CHAR(10), BIT(1).
func (t Type) Short() string {
	switch t.Kind {
	case FixedBinary:
		return "BIN" + t.precision()
	case FixedDecimal:
		return "DEC" + t.precision()
	case FloatBinary:
		return "FLT BIN" + t.precision() + " " + t.Format.String()
	case FloatDecimal:
		return "FLT DEC" + t.precision() + " " + t.Format.String()
	case Complex:
		return "CPLX " + t.Real().Short()
	case Character:
		if t.Star {
			return "CHAR(*)"
		}

		if t.MaxStar {
			return "CHAR(*) VAR"
		}

		if t.Varying {
			return fmt.Sprintf("CHAR(%d) VAR", t.Length)
		}

		return fmt.Sprintf("CHAR(%d)", t.Length)
	case Bit:
		if t.Varying {
			return fmt.Sprintf("BIT(%d) VAR", t.Length)
		}

		return fmt.Sprintf("BIT(%d)", t.Length)
	case Structure:
		return fmt.Sprintf("STRUCT(%d)", t.Length)
	case Picture:
		return "PIC'" + t.Picture + "'"
	case LabelValue:
		return "LABEL"
	case EntryValue:
		return "ENTRY"
	case PointerValue:
		return "PTR"
	case FileValue:
		return "FILE"
	case OffsetValue:
		return "OFFSET"
	case AreaValue:
		return fmt.Sprintf("AREA(%d)", t.Length)
	}

	return "?"
}

// BinaryFromDecimal is the precision of FIXED BINARY a FIXED DECIMAL(p)
// value converts to: 1+⌈3.32·p⌉, at most 31 (A.3.3's r, IBM's rule; the
// VAX manuals don't give it). 3.32 is log₂10 rounded: the bits one decimal
// digit needs. The sum is done in hundredths so that no floating point
// rounding can move the ceiling.
func BinaryFromDecimal(p int) int {
	return min(MaxBinary, 1+(332*p+99)/100)
}

// DecimalFromBinary is the precision of FIXED DECIMAL a FIXED BINARY(p)
// value converts to: 1+⌈p/3.32⌉ (A.5.2; IBM's rule, which the 1983
// manual's PUTL example confirms for p = 31: 11 digits). PUT LIST writes a
// FIXED BINARY(p) value in this many digits' room.
func DecimalFromBinary(p int) int {
	return 1 + (100*p+331)/332
}

// DecimalPrecision is a FLOAT type's precision in decimal digits: a FLOAT
// DECIMAL(p)'s p, a FLOAT BINARY(p)'s ⌈p/3.32⌉, the FLOAT DECIMAL
// precision PL/I converts it to before it becomes characters (A.3.1.2, with
// IBM's rule for the conversion; FLOAT BINARY(24) is 8 digits, (53) 16),
// at most 34, FLOAT DECIMAL's limit (so FLOAT BINARY(113)'s 35 is 34).
func (t Type) DecimalPrecision() int {
	if t.Kind == FloatBinary {
		return min(MaxFloatDecimal, (100*t.Precision+331)/332)
	}

	return t.Precision
}
