package sema

import (
	"math/big"
	"testing"

	"github.com/tucats/govax/internal/vaxfloat"
)

// TestTextForm holds the characters a number converts to (convert.go) to
// the 1983 manual's A.3.1 and 19.2 examples and the survey's worked ones.
func TestTextForm(t *testing.T) {
	t.Parallel()

	fixed := func(kind Kind, p, q int, v int64) *Const {
		return &Const{T: Fixed(kind, p, q), Value: big.NewInt(v)}
	}
	float := func(kind Kind, p int, r *big.Rat) *Const {
		typ := Float(kind, p, false)
		v, _ := vaxfloat.Round(typ.Format, vaxfloat.FromRat(r))

		return &Const{T: typ, Float: v}
	}

	tests := []struct {
		c    *Const
		want string
	}{
		{fixed(FixedDecimal, 7, 5, 1234567), "  12.34567"}, // 19.2's CHARACTER(EXPRES)
		{fixed(FixedDecimal, 6, 3, 283472), "  283.472"},   // A.3.1.1
		{fixed(FixedDecimal, 6, 6, -3344), "-0.003344"},    // A.3.1.1
		{fixed(FixedDecimal, 5, 2, -500), "   -5.00"},
		{fixed(FixedDecimal, 1, 0, 5), "   5"},
		{fixed(FixedDecimal, 3, 0, -999), "  -999"},
		{fixed(FixedDecimal, 3, 0, 0), "     0"},
		{fixed(FixedBinary, 15, 0, -42), "      -42"}, // FIXED DECIMAL(6)
		{fixed(FixedBinary, 31, 0, 2147483647), "    2147483647"},
		{fixed(FixedBinary, 15, 4, 27), "     1.68"}, // 1.6875, truncated to 2 places
		{fixed(FixedBinary, 3, 0, 100), "   100"},    // past p', widened as PUT LIST does
		{float(FloatDecimal, 2, new(big.Rat).SetInt(new(big.Int).Mul(big.NewInt(25), new(big.Int).Exp(big.NewInt(10), big.NewInt(25), nil)))), " 2.5E+26"}, // A.3.1.2
		{float(FloatBinary, 24, big.NewRat(-5, 32)), "-1.5625000E-01"},
		{float(FloatDecimal, 2, big.NewRat(0, 1)), " 0.0E+00"},
		{float(FloatDecimal, 1, big.NewRat(2e10, 1)), " 2.E+10"},
		{float(FloatDecimal, 3, big.NewRat(9996, 1000)), " 1.00E+01"}, // rounding carries into the exponent
	}

	for _, tt := range tests {
		got := TextForm(tt.c)
		if got != tt.want {
			t.Errorf("TextForm(%s %s) = %q, want %q", tt.c.T, tt.c.Literal(), got, tt.want)
		}

		if len(got) != TextLength(tt.c.T) && tt.c.T.Kind != FixedBinary {
			t.Errorf("TextForm(%s) is %d characters, TextLength says %d", tt.c.T, len(got), TextLength(tt.c.T))
		}
	}
}

// TestParseNumber holds a string's reading as an arithmetic constant
// (A.1.4) to its rules: blanks only at the ends, one sign, one point, an
// exponent with digits.
func TestParseNumber(t *testing.T) {
	t.Parallel()

	tests := []struct {
		text  string
		ok    bool
		value string // the exact value, as a rational
	}{
		{"", true, "0/1"},
		{"    ", true, "0/1"},
		{"1.5", true, "3/2"},
		{" -1.5E1 ", true, "-15/1"},
		{"+123", true, "123/1"},
		{".5", true, "1/2"},
		{"5.", true, "5/1"},
		{"0.005", true, "1/200"},
		{"1e-3", true, "1/1000"},
		{"2.5E+2", true, "250/1"},
		{"1 5", false, ""},
		{"- 1", false, ""},
		{"1.2.3", false, ""},
		{"E5", false, ""},
		{".", false, ""},
		{"1E", false, ""},
		{"1E+", false, ""},
		{"ABC", false, ""},
		{"1D5", false, ""},
		{"++1", false, ""},
	}

	for _, tt := range tests {
		v, scale, ok := ParseNumber(tt.text)
		if ok != tt.ok {
			t.Errorf("ParseNumber(%q) ok = %v, want %v", tt.text, ok, tt.ok)

			continue
		}

		if !ok {
			continue
		}

		r := new(big.Rat).SetFrac(v, new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(scale)), nil))
		if r.String() != tt.value {
			t.Errorf("ParseNumber(%q) = %s, want %s", tt.text, r, tt.value)
		}
	}
}
