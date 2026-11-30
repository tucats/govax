package prep

import (
	"fmt"
	"math/big"
	"regexp"
	"strings"
)

// The preprocessor's data (the 1983 manual's 20.2.3.5; PHASE-122's A.4).
// A preprocessor variable is one of three types, each with fixed
// attributes:
//
//	FIXED      FIXED DECIMAL(10,0), initially 0
//	CHARACTER  CHARACTER(255) VARYING, initially ''
//	BIT        BIT(31), initially (31)'0'B
//
// Every value an expression computes is one of the three too, though a
// string in the middle of an expression may be longer than a variable can
// hold: it is cut only when it is assigned (cut, below).

// valueKind is a preprocessor value's type.
type valueKind int

// The preprocessor's types.
const (
	Fixed valueKind = iota
	Character
	Bit
)

// kindNames are the types' names, as messages and declarations spell them.
var kindNames = map[valueKind]string{Fixed: "FIXED", Character: "CHARACTER", Bit: "BIT"}

// String is the type's name.
func (k valueKind) String() string {
	return kindNames[k]
}

// The preprocessor's limits.
const (
	// maxFixed is the largest magnitude a FIXED DECIMAL(10,0) value holds.
	maxFixed = 9_999_999_999

	// charLength is a CHARACTER variable's longest value, and bitLength a
	// BIT variable's length.
	charLength = 255
	bitLength  = 31

	// fixedText is the length of a FIXED value converted to CHARACTER: a
	// FIXED DECIMAL(p,0) value becomes p+3 characters (Appendix A.3.1.1).
	fixedText = 13

	// longest is the longest string an expression may compute, PL/I's
	// longest CHARACTER string (8.3.1), so that COPY('A', 9999999999)
	// is a message rather than the compiler running out of memory.
	longest = 32767
)

// value is a preprocessor value: a FIXED one's number in n, a CHARACTER
// one's characters in s, a BIT one's bits in s as the characters 0 and 1.
type value struct {
	kind valueKind
	n    int64
	s    string
}

// fixedValue, charValue, and bitValue make values of each type.
func fixedValue(n int64) value   { return value{kind: Fixed, n: n} }
func charValue(s string) value   { return value{kind: Character, s: s} }
func bitValue(bits string) value { return value{kind: Bit, s: bits} }

// initial is a newly declared variable's value (20.2.3.5's table).
func initial(k valueKind) value {
	switch k {
	case Character:
		return charValue("")
	case Bit:
		return bitValue(strings.Repeat("0", bitLength))
	}

	return fixedValue(0)
}

// String shows a value as a constant of its type would be written, for
// messages and tests: 5, 'AB', '0101'B.
func (v value) String() string {
	switch v.kind {
	case Character:
		return "'" + strings.ReplaceAll(v.s, "'", "''") + "'"
	case Bit:
		return "'" + v.s + "'B"
	}

	return fmt.Sprint(v.n)
}

// conversionError is a value that can't be converted: the message to
// report and its arguments, which the evaluator reports where the
// conversion was asked for.
type conversionError struct {
	ident string
	args  []any
}

// fitFixed checks that an integer fits FIXED DECIMAL(10,0): a larger one is
// the FIXEDOVERFLOW condition.
func fitFixed(n *big.Int) (int64, *conversionError) {
	if n.CmpAbs(big.NewInt(maxFixed)) > 0 {
		return 0, &conversionError{"FIXEDOVERFLOW", []any{n.String()}}
	}

	return n.Int64(), nil
}

// numberForm is the form of a character string that converts to a number:
// an arithmetic constant, perhaps signed, perhaps with blanks around it
// (Appendix A.1.4).
var numberForm = regexp.MustCompile(`^[+-]?(\d+\.?\d*|\.\d+)([Ee][+-]?\d+)?$`)

// truncated is the integer part of a decimal constant's text, its fraction
// dropped (20.2.3.1: "fractional digits are truncated"); ok is false if the
// text is no number.
func truncated(text string) (*big.Int, bool) {
	r, ok := new(big.Rat).SetString(text)
	if !ok {
		return nil, false
	}

	return new(big.Int).Quo(r.Num(), r.Denom()), true
}

// toFixed converts a value to FIXED (Appendix A.1): a CHARACTER string is
// read as a constant (blanks or nothing are 0), a BIT string's bits as a
// nonnegative integer.
func toFixed(v value) (value, *conversionError) {
	switch v.kind {
	case Character:
		text := strings.Trim(v.s, " ")
		if text == "" {
			return fixedValue(0), nil
		}

		if !numberForm.MatchString(text) {
			return value{}, &conversionError{"CONVERSION", []any{v.s, "FIXED"}}
		}

		n, _ := truncated(strings.TrimPrefix(text, "+"))
		f, err := fitFixed(n)

		return fixedValue(f), err

	case Bit:
		n := new(big.Int)
		if v.s != "" {
			n.SetString(v.s, 2)
		}

		f, err := fitFixed(n)

		return fixedValue(f), err
	}

	return v, nil
}

// toCharacter converts a value to CHARACTER (Appendix A.3): a FIXED value
// is 13 characters, right-justified, its sign before its first digit; a
// BIT string's bits are the characters 0 and 1.
func toCharacter(v value) value {
	switch v.kind {
	case Fixed:
		return charValue(fmt.Sprintf("%*d", fixedText, v.n))
	case Bit:
		return charValue(v.s)
	}

	return v
}

// toBit converts a value to BIT (Appendix A.2): a FIXED value's magnitude
// as a binary integer of 31 bits (longer if it needs more, which only an
// assignment cuts), a CHARACTER string of 0s and 1s as those bits.
func toBit(v value) (value, *conversionError) {
	switch v.kind {
	case Fixed:
		n := v.n
		if n < 0 {
			n = -n
		}

		return bitValue(fmt.Sprintf("%0*b", bitLength, n)), nil

	case Character:
		if strings.Trim(v.s, "01") != "" {
			return value{}, &conversionError{"CONVERSION", []any{v.s, "BIT"}}
		}

		return bitValue(v.s), nil
	}

	return v, nil
}

// convert converts a value to a type.
func convert(v value, k valueKind) (value, *conversionError) {
	switch k {
	case Fixed:
		return toFixed(v)
	case Bit:
		return toBit(v)
	}

	return toCharacter(v), nil
}

// cut fits a converted value to a variable of its type: a CHARACTER value
// to 255 characters, a BIT value to 31 bits (padded with zeros on the
// right if shorter, as PL/I assigns to a fixed-length bit string). It
// reports whether anything was cut, which PREPTRUNC warns of (A.4: a cut
// value is most likely text that will no longer parse).
func cut(v value) (value, bool) {
	switch v.kind {
	case Character:
		if len(v.s) > charLength {
			return charValue(v.s[:charLength]), true
		}

	case Bit:
		if len(v.s) > bitLength {
			return bitValue(v.s[:bitLength]), true
		}

		return bitValue(v.s + strings.Repeat("0", bitLength-len(v.s))), false
	}

	return v, false
}
