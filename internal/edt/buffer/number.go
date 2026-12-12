package buffer

import (
	"errors"
	"strconv"
	"strings"
)

// Number is an EDT line number: an exact decimal with a whole part and a
// fraction, such as 2, 2.1, or 4.01. Line numbers are kept exact (never
// as a float, whose 0.1 isn't exact) by holding the number as a count of
// FractionDigits-th parts of 1: 2.11 is 211000.
//
// How many fraction digits VMS's EDT keeps is unconfirmed; five allows
// INSERT's steps down to 0.00001 (the phase doc's subtask 3).
type Number int64

// FractionDigits is how many decimal places a Number holds.
const FractionDigits = 5

// One is the Number 1; One/10 is 0.1, and so on down to Smallest.
const One Number = 100000

// Smallest is the smallest step between two line numbers, 0.00001.
const Smallest Number = 1

// ErrNoRoom says no line numbers are left between two lines for the lines
// to go between them, even at the smallest step. What VMS's EDT does then
// is unconfirmed.
var ErrNoRoom = errors.New("no line numbers left between the lines")

// Whole is the line number n.
func Whole(n int) Number { return Number(n) * One }

// ParseNumber reads a line number as line mode's ranges write it: digits,
// with a "." and more digits ("2", "2.11", "2.", ".5"). Digits past
// FractionDigits places are cut (1.1234567 is 1.12345), and a whole part
// past any line's is taken as the largest (TYPE 99999999 is [EOB];
// testdata/edt167's R02). It reports false for anything else.
func ParseNumber(s string) (Number, bool) {
	whole, frac, _ := strings.Cut(s, ".")
	if whole == "" && frac == "" {
		return 0, false
	}

	if !allDigits(whole) || !allDigits(frac) {
		return 0, false
	}

	frac = frac[:min(len(frac), FractionDigits)]

	var n Number

	if whole != "" {
		w, err := strconv.ParseInt(whole, 10, 64)
		if err != nil || w > int64(maxWhole) {
			w = int64(maxWhole)
		}

		n = Number(w) * One
	}

	// The fraction's digits are its value in FractionDigits places:
	// ".1" is 10000, ".01" is 1000.
	if frac != "" {
		f, _ := strconv.ParseInt(frac+strings.Repeat("0", FractionDigits-len(frac)), 10, 64)
		n += Number(f)
	}

	return n, true
}

// maxWhole bounds the whole part ParseNumber takes, so that a Number
// can't overflow; it is far above any line number a file can have.
const maxWhole = 1 << 40

// allDigits reports whether s is decimal digits only ("" is).
func allDigits(s string) bool {
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}

	return true
}

// WholePart is the number's whole part (2 for 2.11).
func (n Number) WholePart() int64 { return int64(n / One) }

// IsWhole reports whether the number has no fraction.
func (n Number) IsWhole() bool { return n%One == 0 }

// fraction is the number's fraction as EDT writes it: "" for none, else
// "." and its digits without trailing zeros (".1", ".11", ".01").
func (n Number) fraction() string {
	f := int64(n % One)
	if f == 0 {
		return ""
	}

	digits := strconv.FormatInt(f, 10)
	digits = strings.Repeat("0", FractionDigits-len(digits)) + digits

	return "." + strings.TrimRight(digits, "0")
}

// String is the number as EDT writes it in text: "2", "2.11", "4.1".
func (n Number) String() string {
	return strconv.FormatInt(n.WholePart(), 10) + n.fraction()
}

// NumberColumns is how many columns line mode gives a line's number: the
// text starts in the column after them, column 13.
const NumberColumns = 12

// wholeColumns is how many columns the whole part is right-aligned in.
const wholeColumns = 5

// Column is the number as line mode writes it before a line's text
// (testdata/edt166, A.5): the whole part right-aligned in five columns,
// the fraction after it, then blanks to fill twelve columns, so
// "    2.11    " and "  100       ". A number too long for that (a whole
// part over 99999, unconfirmed) is followed by one blank.
func (n Number) Column() string {
	s := n.String()
	whole, _, _ := strings.Cut(s, ".")

	if pad := wholeColumns - len(whole); pad > 0 {
		s = strings.Repeat(" ", pad) + s
	}

	if pad := NumberColumns - len(s); pad > 0 {
		return s + strings.Repeat(" ", pad)
	}

	return s + " "
}

// Numbering gives the numbers for count lines going between a line
// numbered prev and one numbered next, as INSERT numbers them (A.5): the
// numbers after prev in the largest step of 1, 0.1, 0.01, ... that keeps
// them all below next. With no line before, prev is 0; with no line
// after (hasNext false), the step is 1. Past 0.01 the smaller steps are
// unconfirmed, and so are numbers that start from a prev with more
// places than the step (2.15 and then 2.25).
func Numbering(prev, next Number, hasNext bool, count int) ([]Number, error) {
	if count <= 0 {
		return nil, nil
	}

	step, err := chooseStep(prev, next, hasNext, count)
	if err != nil {
		return nil, err
	}

	nums := make([]Number, count)
	for i := range nums {
		nums[i] = prev + Number(i+1)*step
	}

	return nums, nil
}

// chooseStep is Numbering's step: the largest power of ten, from 1 down to
// Smallest, that fits count lines between prev and next.
func chooseStep(prev, next Number, hasNext bool, count int) (Number, error) {
	if !hasNext {
		return One, nil
	}

	for step := One; step >= Smallest; step /= 10 {
		if prev+Number(count)*step < next {
			return step, nil
		}
	}

	return 0, ErrNoRoom
}
