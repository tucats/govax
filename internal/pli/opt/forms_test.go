package opt

import (
	"slices"
	"strings"
	"testing"
)

// formsProgram has one statement for each of /OPTIMIZE's shorter forms
// (codegen's optforms.go, and lowering's fillBits and appendInPlace).
const formsProgram = `FORMS: PROCEDURE OPTIONS(MAIN);
    DECLARE F(0:20) BIT(1), B BIT(1), C CHARACTER(1), L CHARACTER(9);
    DECLARE S CHARACTER(9) VARYING, (I, K) FIXED BINARY(31);
    DECLARE 1 NODE BASED(P), 2 V FIXED BINARY(31), 2 NEXT POINTER;
    DECLARE P POINTER;
    F = '1'B;
    IF B THEN I = 1;
    B = '1'B;
    IF C = 'x' THEN I = 2;
    C = SUBSTR(L, I, 1);
    S = S || C;
    K = MOD(I, 13);
    ALLOCATE NODE;
    P = P->NEXT;
END FORMS;`

// formsCode is formsProgram's code, /OPTIMIZE's or not.
func formsCode(t *testing.T, optimize bool) []string {
	t.Helper()

	prog := lowerWith(t, optimize, strings.Split(formsProgram, "\n")...)

	return generate(t, prog, optimize)
}

// TestOptimizeForms: each form is in /OPTIMIZE's code, and none in
// /NOOPTIMIZE's, which stays what it was.
func TestOptimizeForms(t *testing.T) {
	t.Parallel()

	optimized, plain := formsCode(t, true), formsCode(t, false)

	for _, c := range []struct{ what, prefix string }{
		{"the bit array filled by bytes, a short one by a store that changes no register", "MOVW #-1,FORMS.F(FP)"},
		{"and its last bits by one INSV", "INSV #31,#0,#5,FORMS.F+2(FP)"},
		{"a bit tested where it is", "BBC #0,FORMS.B(FP),"},
		{"a constant bit stored by its mask", "BISB2 #1,FORMS.B(FP)"},
		{"one character compared by CMPB", "CMPB FORMS.C(FP),#120"},
		{"one character moved from an element by MOVB", "MOVB FORMS.L(FP)[R0],FORMS.C(FP)"},
		{"a character appended where S ends", "MOVB FORMS.C(FP),FORMS.S+2(FP)[R0]"},
		{"a based member at its offset", "MOVL 4(R0),FORMS.P(FP)"},
	} {
		has := func(code []string) bool {
			return slices.ContainsFunc(code, func(s string) bool { return strings.HasPrefix(s, c.prefix) })
		}

		if !has(optimized) {
			t.Errorf("%s: no %q in\n%s", c.what, c.prefix, strings.Join(optimized, "\n"))
		}

		if has(plain) {
			t.Errorf("%s: %q without /OPTIMIZE", c.what, c.prefix)
		}
	}

	// MOD by a constant tests the divisor's sign, which /OPTIMIZE settles.
	if slices.Contains(optimized, "TSTL #13") || !slices.Contains(plain, "TSTL #13") {
		t.Error("TSTL #13 isn't settled by /OPTIMIZE alone")
	}
}
