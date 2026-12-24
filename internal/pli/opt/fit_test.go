package opt

import (
	"strings"
	"testing"
)

// TestRegistersFit compiles, with and without /OPTIMIZE, statements whose
// operands each keep registers while the others are made, more of them
// than the classic count of an expression's registers supposes (codegen's
// fit.go): the code generator must compute parts of them beforehand
// rather than run out of registers, which is a panic. Every compilation
// these tests run also checks the count against what the code generator
// does (verify_test.go), so a case here that the count gets wrong fails
// too.
//
// The programs are compiled, not run: internal/console's random programs
// (deep, in plirandom_test.go) run expressions like these both ways.
func TestRegistersFit(t *testing.T) {
	t.Parallel()

	// tree is a balanced tree of sums and differences of the leaf, levels
	// deep.
	var tree func(leaf func(int) string, levels, at int) string

	tree = func(leaf func(int) string, levels, at int) string {
		if levels == 0 {
			return leaf(at)
		}

		return "(" + tree(leaf, levels-1, 2*at) + []string{" + ", " - "}[at%2] + tree(leaf, levels-1, 2*at+1) + ")"
	}

	programs := map[string][]string{
		// Elements of arrays in the enclosing block: under /OPTIMIZE each
		// keeps two registers, that block's frame address and an index.
		// (The first statement this panicked on.)
		"elements up-level": {
			"T: PROCEDURE OPTIONS(MAIN);",
			"    DECLARE (A, B, C)(10) BIT(8) ALIGNED, (X, Y, Z)(10) FIXED BINARY(31);",
			"    CALL P;",
			"P:  PROCEDURE;",
			"    DECLARE (I, J, K) FIXED BINARY(31);",
			"    GET LIST(I, J, K);",
			"    A(I) = B(J) & C(K);",
			"    X(I) = (X(J) + Y(K)) * (Z(I + J) - X(J + K)) + (Y(I) * Z(K) - X(K) * Y(J));",
			"    X(J) = " + tree(func(n int) string {
				return []string{"X", "Y", "Z"}[n%3] + "(" + []string{"I", "J", "K", "I + J"}[n%4] + ")"
			}, 6, 1) + ";",
			"END P;",
			"END T;",
		},

		// A subscript that is an element with a subscript that is an
		// element, seven deep, each in the enclosing block: every level
		// holds a register while the next is computed.
		"subscripts of subscripts": {
			"T: PROCEDURE OPTIONS(MAIN);",
			"    DECLARE (A, B, C, D, E, F, G)(10) FIXED BINARY(31);",
			"    CALL P;",
			"P:  PROCEDURE;",
			"    DECLARE I FIXED BINARY(31);",
			"    GET LIST(I);",
			"    A(I) = A(B(C(D(E(F(G(I + 1)))))));",
			"    A(B(C(D(E(F(G(I + 1))))))) = A(B(C(D(E(F(G(I + 2))))))) + A(G(F(E(D(C(B(I + 3)))))));",
			"END P;",
			"END T;",
		},

		// Members of a structure a pointer addresses, each read through
		// the pointer in a register that the classic count leaves out.
		"members through a pointer": {
			"T: PROCEDURE OPTIONS(MAIN);",
			"    DECLARE 1 S BASED(P), 2 (M0, M1, M2, M3) FIXED BINARY(31), 2 V(10) FIXED BINARY(31);",
			"    DECLARE (P, Q) POINTER, (I, R) FIXED BINARY(31);",
			"    ALLOCATE S; Q = P;",
			"    GET LIST(I);",
			"    R = " + tree(func(n int) string {
				return []string{"P", "Q"}[n%2] + "->" + []string{"M1", "M2", "M3", "V(I)"}[n%4]
			}, 7, 1) + ";",
			"    Q->V(P->V(Q->V(P->V(I)))) = " + tree(func(n int) string {
				return []string{"P", "Q"}[n%2] + "->V(" + []string{"P", "Q"}[n%3%2] + "->M" + []string{"1", "2", "3"}[n%3] + ")"
			}, 6, 1) + ";",
			"    PUT LIST(R);",
			"END T;",
		},

		// A string instruction with four memory operands (MOVC5: two
		// strings and two lengths read from memory), each an element in
		// the enclosing block reached through a pointer; and bit fields
		// whose position and place are both up-level.
		"strings and bits": {
			"T: PROCEDURE OPTIONS(MAIN);",
			"    DECLARE 1 R(10) BASED(P), 2 N FIXED BINARY(31), 2 NAME CHARACTER(20) VARYING, 2 FLAGS(32) BIT(1);",
			"    DECLARE (P, Q) POINTER, (I, J) FIXED BINARY(31), W(10) CHARACTER(12);",
			"    ALLOCATE R; Q = P;",
			"    CALL U;",
			"U:  PROCEDURE;",
			"    DECLARE (K, L) FIXED BINARY(31);",
			"    GET LIST(K, L);",
			"    Q->R(K + I).NAME = P->R(L + J).NAME;",
			"    W(K + I) = P->R(L + J).NAME;",
			"    IF Q->R(K).NAME < P->R(L).NAME THEN L = K;",
			"    Q->R(K + I).FLAGS(L + J) = P->R(L + J).FLAGS(K + I) & Q->R(I).FLAGS(J);",
			"    IF P->R(P->R(K).N + I).FLAGS(Q->R(L).N + J) THEN K = L;",
			"END U;",
			"END T;",
		},
	}

	for name, lines := range programs {
		for _, optimize := range []bool{false, true} {
			prog := lowerWith(t, optimize, lines...)

			if optimize {
				Optimize(prog.Program)
			}

			if code := generate(t, prog, optimize); len(code) == 0 {
				t.Errorf("%s, optimize %v: no code", name, optimize)
			}
		}
	}

	// The deepest of them has parts computed beforehand, into spill slots.
	prog := lowerWith(t, true, programs["elements up-level"]...)
	Optimize(prog.Program)

	if code := strings.Join(generate(t, prog, true), "\n"); !strings.Contains(code, "$X1") {
		t.Errorf("no spill slot in the code of a tree of 64 up-level elements:\n%s", code)
	}
}
