package sema

import "fmt"

// Kind is what family a Type is.
type Kind int

// The kinds of type the subset computes with (Part A's A.3.1).
const (
	// Invalid is the type of an expression already reported as wrong or
	// not implemented. Nothing reports anything about it again, so one
	// mistake gives one message.
	Invalid Kind = iota

	// FixedBinary is FIXED BINARY(p,0): variables, and every arithmetic
	// result with a binary operand.
	FixedBinary

	// FixedDecimal is FIXED DECIMAL(p,0): in the subset only integer
	// constants, and expressions of them, which are folded (8.2.1: VAX-11
	// PL/I's integer constants are decimal).
	FixedDecimal

	// Character is CHARACTER(n), not VARYING.
	Character

	// Bit is BIT(n). In the subset only BIT(1), the value of a comparison
	// and of &, |, and ^ on comparisons, used only as a test.
	Bit

	// Structure is a major or minor structure (10.2), or one element of an
	// array of them, as a whole: its Length is its size in bytes. It is
	// never an operand, only an assignment's target or value and a PUT
	// LIST item.
	Structure
)

// MaxBinary and MaxDecimal are the largest precisions of FIXED BINARY and
// FIXED DECIMAL (8.2.1, 8.2.2): IBM's M and N in the derived-precision
// rules (A.3.3).
const (
	MaxBinary  = 31
	MaxDecimal = 31
)

// MaxLength is the longest CHARACTER value (8.3: 32767 characters).
const MaxLength = 32767

// Type is a value's type: its kind and its precision (a fixed type's) or
// length (a string's).
type Type struct {
	Kind Kind

	// Precision is a FIXED type's number of binary or decimal digits.
	Precision int

	// Length is a CHARACTER or BIT type's length.
	Length int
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

// Char is CHARACTER(n).
func Char(n int) Type { return Type{Kind: Character, Length: n} }

// IsFixed reports whether the type is FIXED, binary or decimal.
func (t Type) IsFixed() bool {
	return t.Kind == FixedBinary || t.Kind == FixedDecimal
}

// Size is how many bytes a variable of the type takes (8.2.1, 8.3):
// FIXED BINARY(p) a byte up to 7 digits, a word up to 15, a longword up to
// 31; CHARACTER(n) n bytes; FIXED DECIMAL(p) ⌊p/2⌋+1 bytes of packed
// decimal.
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
	case Character:
		return t.Length
	case Bit:
		return (t.Length + 7) / 8
	case Structure:
		return t.Length
	}

	return 0
}

// Align is the boundary a variable of the type is placed on in the frame:
// a binary number's own size, a structure a longword (A.8, govax's choice),
// anything else a byte.
func (t Type) Align() int {
	switch t.Kind {
	case FixedBinary:
		return t.Size()
	case Structure:
		return 4
	}

	return 1
}

// String is the type as PL/I writes it, for messages and the storage map:
// FIXED BINARY(31), CHARACTER(10).
func (t Type) String() string {
	switch t.Kind {
	case FixedBinary:
		return fmt.Sprintf("FIXED BINARY(%d)", t.Precision)
	case FixedDecimal:
		return fmt.Sprintf("FIXED DECIMAL(%d)", t.Precision)
	case Character:
		return fmt.Sprintf("CHARACTER(%d)", t.Length)
	case Bit:
		return fmt.Sprintf("BIT(%d)", t.Length)
	case Structure:
		return fmt.Sprintf("structure of %d bytes", t.Length)
	}

	return "invalid"
}

// Short is the type as the dump writes it after an expression: BIN(31),
// DEC(2), CHAR(10), BIT(1).
func (t Type) Short() string {
	switch t.Kind {
	case FixedBinary:
		return fmt.Sprintf("BIN(%d)", t.Precision)
	case FixedDecimal:
		return fmt.Sprintf("DEC(%d)", t.Precision)
	case Character:
		return fmt.Sprintf("CHAR(%d)", t.Length)
	case Bit:
		return fmt.Sprintf("BIT(%d)", t.Length)
	case Structure:
		return fmt.Sprintf("STRUCT(%d)", t.Length)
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

// arithmeticType is the type of left op right for two FIXED operands, by
// the derived-type rule (12.4.1: BINARY if either is) and IBM's
// RULES(ANS) precision (A.3.3, Table 26), where a decimal operand meeting
// a binary one counts as the binary precision it converts to. ok is false
// for the one case the subset can't compute: a decimal division, whose
// result is scaled (Phase 123).
func arithmeticType(op Op, left, right Type) (Type, bool) {
	if left.Kind == FixedDecimal && right.Kind == FixedDecimal {
		p1, p2 := left.Precision, right.Precision

		switch op {
		case Add, Sub:
			return Decimal(min(MaxDecimal, 1+max(p1, p2))), true
		case Mul:
			return Decimal(min(MaxDecimal, 1+p1+p2)), true
		}

		return invalid, false
	}

	p1, p2 := binaryPrecision(left), binaryPrecision(right)

	switch op {
	case Add, Sub:
		return Binary(min(MaxBinary, 1+max(p1, p2))), true
	case Mul:
		return Binary(min(MaxBinary, 1+p1+p2)), true
	}

	return Binary(MaxBinary), true // Div: an integer, truncated toward zero
}

// binaryPrecision is a FIXED type's precision as a binary one: its own if
// binary, its conversion's if decimal.
func binaryPrecision(t Type) int {
	if t.Kind == FixedDecimal {
		return BinaryFromDecimal(t.Precision)
	}

	return t.Precision
}
