package sema

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/pli/diag"
	"github.com/tucats/govax/internal/pli/parse"
	"github.com/tucats/govax/internal/pli/prep"
	"github.com/tucats/govax/internal/pli/source"
	"github.com/tucats/govax/internal/vaxfloat"
)

// TestArithResult holds the result-type table (arith.go) to Phase 123's
// A.4, a row per rule and each worked example.
func TestArithResult(t *testing.T) {
	t.Parallel()

	bin := func(p, q int) Type { return Fixed(FixedBinary, p, q) }
	dec := func(p, q int) Type { return Fixed(FixedDecimal, p, q) }
	fbin := func(p int) Type { return Float(FloatBinary, p, false) }
	fdec := func(p int) Type { return Float(FloatDecimal, p, false) }

	tests := []struct {
		op          Op
		left, right Type
		gFloat      bool
		want        string // the type, or the message's identification
	}{
		// Unscaled FIXED (Table 26, Phase 120's).
		{Add, bin(15, 0), dec(1, 0), false, "FIXED BINARY(16)"},
		{Mul, bin(15, 0), bin(15, 0), false, "FIXED BINARY(31)"},
		{Div, bin(15, 0), bin(7, 0), false, "FIXED BINARY(31)"},
		{Add, dec(5, 0), dec(3, 0), false, "FIXED DECIMAL(6)"},
		{Mul, dec(5, 0), dec(3, 0), false, "FIXED DECIMAL(9)"},
		{Div, dec(1, 0), dec(1, 0), false, "FIXED DECIMAL(31,30)"},
		// Scaled FIXED DECIMAL (Table 27), A.4's worked examples.
		{Add, dec(5, 2), dec(3, 1), false, "FIXED DECIMAL(6,2)"},
		{Sub, dec(5, 2), dec(3, 1), false, "FIXED DECIMAL(6,2)"},
		{Mul, dec(5, 2), dec(3, 1), false, "FIXED DECIMAL(9,3)"},
		{Div, dec(5, 2), dec(3, 1), false, "FIXED DECIMAL(31,27)"},
		{Add, dec(2, 0), dec(31, 30), false, "FIXED DECIMAL(31,30)"},
		// A negative division scale is 0; a capped product's scale at most p.
		{Div, dec(31, 0), dec(5, 5), false, "FIXED DECIMAL(31)"},
		{Mul, dec(31, 20), dec(5, 15), false, "FIXED DECIMAL(31,31)"},
		// Scaled FIXED BINARY (Table 28).
		{Add, bin(15, 4), bin(15, 0), false, "FIXED BINARY(20,4)"},
		{Mul, bin(15, 4), bin(15, 8), false, "FIXED BINARY(31,12)"},
		{Div, bin(15, 4), bin(15, 4), false, "FIXED BINARY(31,16)"},
		{Div, bin(15, 4), bin(15, 0), false, "FIXED BINARY(31,20)"},
		{Add, bin(10, -3), dec(2, 0), false, "FIXED BINARY(14)"},
		{Mul, bin(20, -20), bin(20, -20), false, "FIXED BINARY(31,-31)"},
		// A scaled decimal meeting binary (8.2.2.3).
		{Add, dec(5, 2), bin(15, 0), false, "MIXEDSCALE"},
		{Mul, bin(15, 4), dec(3, 1), false, "MIXEDSCALE"},
		// FLOAT (Table 25).
		{Add, bin(31, 0), fbin(24), false, "FLOAT BINARY(31)"},
		{Add, dec(1, 0), fbin(24), false, "FLOAT BINARY(24)"},
		{Mul, fdec(7), fbin(24), false, "FLOAT BINARY(24)"},
		{Mul, fdec(8), fbin(24), false, "FLOAT BINARY(27)"},
		{Div, fdec(7), dec(5, 2), false, "FLOAT DECIMAL(7)"},
		{Add, fdec(15), fdec(3), false, "FLOAT DECIMAL(15)"},
		{Add, dec(31, 0), fbin(24), false, "FLOAT BINARY(53)"},
		{Add, dec(31, 0), fbin(24), true, "FLOAT BINARY(103)"},
		{Add, dec(5, 2), fbin(24), false, "FLOAT BINARY(24)"},
	}

	for _, tt := range tests {
		got, problem := arithResult(tt.op, tt.left, tt.right, tt.gFloat)
		if problem == "" {
			problem = got.String()
		}

		if problem != tt.want {
			t.Errorf("%s %s %s: got %s, want %s", tt.left, tt.op, tt.right, problem, tt.want)
		}
	}
}

// TestFloatFormat holds FloatFormat to Table 8-3 at every boundary.
func TestFloatFormat(t *testing.T) {
	t.Parallel()

	tests := []struct {
		binary bool
		p      int
		gFloat bool
		want   vaxfloat.Format
	}{
		{true, 1, false, vaxfloat.F}, {true, 24, false, vaxfloat.F},
		{true, 25, false, vaxfloat.D}, {true, 53, false, vaxfloat.D},
		{true, 25, true, vaxfloat.G}, {true, 53, true, vaxfloat.G},
		{true, 54, true, vaxfloat.H}, {true, 113, true, vaxfloat.H},
		{false, 7, false, vaxfloat.F}, {false, 8, false, vaxfloat.D},
		{false, 15, true, vaxfloat.G}, {false, 16, true, vaxfloat.H},
		{false, 34, true, vaxfloat.H},
	}

	for _, tt := range tests {
		if got := FloatFormat(tt.binary, tt.p, tt.gFloat); got != tt.want {
			t.Errorf("FloatFormat(%v, %d, %v) = %s, want %s", tt.binary, tt.p, tt.gFloat, got, tt.want)
		}
	}
}

// constExpr analyzes an expression of constants alone, outside any
// block, and returns it as the dump writes it and the messages'
// identifications.
func constExpr(text string, gFloat bool) (string, []string) {
	var messages diag.List

	out := prep.Process([]*source.File{{Spec: "T.PLI", Lines: []string{text}}}, prep.Options{}, &messages)
	e, _, ok := parse.Expression(out.Tokens, &messages)

	got := "(no expression)"

	if ok {
		a := &analyzer{messages: &messages, reported: map[string]bool{}, gFloat: gFloat}
		got = Expression(a.expr(e))
	}

	var idents []string
	for _, m := range messages.Messages() {
		idents = append(idents, m.Ident)
	}

	return got, idents
}

// TestConstants types and folds constants of every form (A.3): their
// types, the exact FIXED results truncated to their scale, FLOAT results
// rounded in their format, and the compiler's conditions.
func TestConstants(t *testing.T) {
	t.Parallel()

	tests := []struct {
		text   string
		gFloat bool
		want   string
		idents string
	}{
		{"3.25", false, "3.25:DEC(3,2)", ""},
		{".0004", false, "0.0004:DEC(4,4)", ""},
		{"007", false, "7:DEC(3)", ""},
		{"2E10", false, "2E+10:FLT DEC(1) F", ""},
		{"32E-8", false, "3.2E-07:FLT DEC(2) F", ""},
		{"1.5 + 2.25", false, "3.75:DEC(4,2)", ""},
		{"1.5 * 2.25", false, "3.375:DEC(6,3)", ""},
		{"-1.5 * 2.25", false, "-3.375:DEC(6,3)", ""},
		// 1/3 truncated to 30 digits; 25+1/3 IBM's FIXEDOVERFLOW.
		{"1/3", false, "0.333333333333333333333333333333:DEC(31,30)", ""},
		{"-2/3", false, "-0.666666666666666666666666666666:DEC(31,30)", ""},
		{"25 + 1/3", false, "?", "CONSTOVERFLOW"},
		{"1/0", false, "?", "CONSTZERODIV"},
		{"1.0E0/0", false, "?", "CONSTZERODIV"},
		// FLOAT folded in its format: F unless a precision needs more.
		{"1E0 + 2", false, "3E+00:FLT DEC(1) F", ""},
		{"1.0000000000E0 / 3", false, "3.3333333333E-01:FLT DEC(11) D", ""},
		{"1.0000000000E0 / 3", true, "3.3333333333E-01:FLT DEC(11) G", ""},
		{"1.00000000000000000000E0 / 3", true, "3.33333333333333333333E-01:FLT DEC(21) H", ""},
		// Without /G_FLOAT a long mantissa is D (A.2).
		{"1.00000000000000000000E0 / 3", false, "3.33333333333333E-01:FLT DEC(15) D", ""},
		{"1E39", false, "?", "CONSTOVERFLOW"},
		{"1.00000000000000E39", false, "?", "CONSTOVERFLOW"},
		{"1.00000000000000E39", true, "1.00000000000000E+39:FLT DEC(15) G", ""},
		{"1E-30 * 1E-30", false, "0E+00:FLT DEC(1) F", "CONSTUNDERFLOW"},
		{"1.5 < 2E0", false, "'1'B", ""},
		{"1.5 = 1.50", false, "'1'B", ""},
		{"1" + strings.Repeat("0", 35) + "E0", false, "?", "FLOATDIGITS"},
		{"1E123456", false, "?", "FLOATEXP"},
	}

	for _, tt := range tests {
		got, idents := constExpr(tt.text, tt.gFloat)
		if got != tt.want || strings.Join(idents, " ") != tt.idents {
			t.Errorf("%s (G %v): got %s %v, want %s [%s]", tt.text, tt.gFloat, got, idents, tt.want, tt.idents)
		}
	}
}
