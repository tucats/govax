package dbgtable

import (
	"strconv"
	"strings"
)

// The table's grammar, which FORTRAN's records (internal/fortran/dbgtable)
// and PL/I's (plitable.go) share: each line a comment starting with Prefix,
// its fields separated by blanks, a place written as Place.String writes
// it, and bounds as Bound.String and BoundsText write them.

// Prefix starts each of the table's lines.
const Prefix = ";DBG$ "

// PlaceKind says how to find a variable.
type PlaceKind byte

// The kinds of place.
const (
	Static     PlaceKind = 'S' // at the address of Symbol
	Argument   PlaceKind = 'A' // at the address in argument N of the routine's frame
	Through    PlaceKind = 'T' // at the address in the cell Symbol, a routine with ENTRY statements
	Frame      PlaceKind = 'F' // N bytes from the routine's FP: AUTOMATIC, or a RECURSIVE unit's local
	InRegister PlaceKind = 'R' // in register N

	// ThroughFrame is at the address in the longword N bytes from the
	// routine's FP: a FORTRAN RECURSIVE unit's ENTRY cell, a PL/I
	// parameter's copy of its argument's address.
	ThroughFrame PlaceKind = 'P'

	// Described is a variable whose own storage is a descriptor at Symbol, which says
	// where its elements are (Fortran 90's dynamic arrays): an allocatable array's
	// class NCA descriptor, an automatic array's class A one, an automatic CHARACTER
	// scalar's class S one, or an assumed-shape dummy's class NCA copy. Its POINTER is
	// the first element's address, 0 for an allocatable array not allocated, and a
	// class NCA one's strides say where the others are. DescribedFrame is the same
	// descriptor N bytes from the routine's FP, in a RECURSIVE unit.
	Described      PlaceKind = 'D'
	DescribedFrame PlaceKind = 'G'

	// ThroughRegister is at the address in register N: a PL/I parameter
	// whose address /OPTIMIZE keeps in a register.
	ThroughRegister PlaceKind = 'I'

	// Based is a PL/I BASED variable: at the address in the pointer
	// variable named Symbol, its declared locator, found as a name in the
	// variable's block is.
	Based PlaceKind = 'B'

	// DescribedArgument is a PL/I parameter with * bounds: argument N of
	// the routine's frame is the address of its argument's class A
	// descriptor, which has its bounds and its first element's address.
	DescribedArgument PlaceKind = 'H'

	// Controlled is a PL/I CONTROLLED variable: the longword at Symbol
	// holds the address of its newest generation's 16-byte header (0
	// with none), the variable right after it; for an array whose
	// bounds are computed, its class A descriptor there, then the
	// elements.
	Controlled PlaceKind = 'C'

	// Defined is a PL/I DEFINED variable: N bits on from the start of its
	// base, Symbol, a reference found as a name in the variable's block
	// is. An array whose bounds are computed has its class A descriptor
	// Desc bytes from the routine's FP, when HasDesc, for its bounds.
	Defined PlaceKind = 'E'
)

// Place is where a variable is. For a FORTRAN CHARACTER variable that's a
// dummy argument, the address found is a descriptor's, which has the
// length and the text's address.
type Place struct {
	Kind   PlaceKind
	Symbol string
	N      int

	// Desc, when HasDesc, is a Defined place's descriptor's displacement
	// from FP.
	Desc    int
	HasDesc bool
}

// symbolic reports whether a kind of place is named by a symbol rather
// than a number.
func (k PlaceKind) symbolic() bool {
	return k == Static || k == Through || k == Described || k == Based || k == Controlled
}

// String is the place as a line writes it: a kind, a colon, and a symbol
// or a number; a Defined place's bits, its descriptor's displacement or
// -, and its base, separated by colons (E:16:-:BASE).
func (p Place) String() string {
	switch {
	case p.Kind == Defined:
		desc := "-"
		if p.HasDesc {
			desc = strconv.Itoa(p.Desc)
		}

		return string(p.Kind) + ":" + strconv.Itoa(p.N) + ":" + desc + ":" + p.Symbol
	case p.Kind.symbolic():
		return string(p.Kind) + ":" + p.Symbol
	}

	return string(p.Kind) + ":" + strconv.Itoa(p.N)
}

// ParsePlace reads a place as Place.String writes it.
func ParsePlace(text string) (Place, bool) {
	kind, value, ok := strings.Cut(text, ":")
	if !ok || len(kind) != 1 {
		return Place{}, false
	}

	p := Place{Kind: PlaceKind(kind[0])}

	switch p.Kind {
	case Static, Through, Described, Based, Controlled:
		p.Symbol = value
	case Defined:
		f := strings.SplitN(value, ":", 3)
		if len(f) != 3 || f[2] == "" {
			return Place{}, false
		}

		n, err := strconv.Atoi(f[0])
		if err != nil {
			return Place{}, false
		}

		p.N, p.Symbol = n, f[2]

		if f[1] != "-" {
			if p.Desc, err = strconv.Atoi(f[1]); err != nil {
				return Place{}, false
			}

			p.HasDesc = true
		}
	case Argument, Frame, InRegister, ThroughFrame, DescribedFrame, ThroughRegister, DescribedArgument:
		n, err := strconv.Atoi(value)
		if err != nil {
			return Place{}, false
		}

		p.N = n
	default:
		return Place{}, false
	}

	return p, true
}

// Bound is one dimension. Known says its numbers are good; otherwise the variable's
// descriptor has them. Assumed is an upper bound of *, which nothing has.
type Bound struct {
	Lower, Upper int
	Known        bool
	Assumed      bool
}

func (b Bound) String() string {
	switch {
	case b.Assumed && b.Known:
		return strconv.Itoa(b.Lower) + ":*"
	case b.Assumed:
		return "?:*"
	case b.Known:
		return strconv.Itoa(b.Lower) + ":" + strconv.Itoa(b.Upper)
	}

	return "?:?"
}

// BoundsText is a line's bounds, or - for none.
func BoundsText(bounds []Bound) string {
	if len(bounds) == 0 {
		return "-"
	}

	parts := make([]string, len(bounds))
	for i, b := range bounds {
		parts[i] = b.String()
	}

	return strings.Join(parts, ",")
}

// ParseBounds reads a line's bounds.
func ParseBounds(text string) ([]Bound, bool) {
	if text == "-" {
		return nil, true
	}

	var bounds []Bound

	for _, part := range strings.Split(text, ",") {
		b, ok := ParseBound(part)
		if !ok {
			return nil, false
		}

		bounds = append(bounds, b)
	}

	return bounds, true
}

// ParseBound reads one dimension's bounds.
func ParseBound(text string) (Bound, bool) {
	low, high, ok := strings.Cut(text, ":")
	if !ok {
		return Bound{}, false
	}

	b := Bound{Assumed: high == "*"}

	if low == "?" {
		return b, high == "?" || b.Assumed
	}

	lower, err := strconv.Atoi(low)
	if err != nil {
		return Bound{}, false
	}

	b.Lower, b.Known = lower, true

	switch high {
	case "*":
		return b, true
	case "?":
		b.Known = false

		return b, true
	}

	upper, err := strconv.Atoi(high)
	if err != nil {
		return Bound{}, false
	}

	b.Upper = upper

	return b, true
}
