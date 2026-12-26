package opt

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/fortran/ir"
)

// webbed is a subroutine's routine after the passes up to and including
// webs, the allocator's first step.
func webbed(t *testing.T, lines ...string) *ir.Routine {
	t.Helper()

	r := routineOf(t, "S", append(lines, "END")...)
	run([]*ir.Routine{r}, Passes[:registersAt()+1])

	return r
}

// cellsNamed are the names of a routine's cells that an optimizer made for
// a variable's separate lives, each with the variable's name.
func cellsNamed(r *ir.Routine) []string {
	var list []string

	for _, c := range r.Cells {
		if c.Of != "" {
			list = append(list, c.Name+":"+c.Of)
		}
	}

	return list
}

// TestWebs checks the example at the top of webs.go: two sums in one
// variable, each with its own loop variable's life, become two cells each,
// and every statement names the cell of the life it belongs to.
func TestWebs(t *testing.T) {
	r := webbed(t,
		"SUBROUTINE S(A, N, M, R1, R2)",
		"INTEGER A(N), R1, R2, SUM",
		"SUM = 0",
		"DO 10 I = 1, N",
		"10:SUM = SUM + A(I)",
		"R1 = SUM",
		"SUM = 0",
		"DO 20 I = 1, M",
		"20:SUM = SUM + A(I)*2",
		"R2 = SUM",
	)

	if got := strings.Join(cellsNamed(r), " "); got != "$W1:SUM $W2:I" {
		t.Errorf("the lives' cells are %q, want one more for SUM and one for I:\n%s", got, codeText(r))
	}

	// The first life keeps the variable's cell, the second has the new one.
	expect(t, r, []string{"assign SUM = 0", "assign @R1 = SUM", "assign $W1 = 0", "assign @R2 = $W1"}, nil)
}

// TestWebsChain checks a life that starts from the one before: K = K + 1
// reads one life's cell and stores into another's, and is no longer an
// operation on its own place.
func TestWebsChain(t *testing.T) {
	r := webbed(t,
		"SUBROUTINE S(N, R1, R2)",
		"INTEGER R1, R2",
		"K = N",
		"R1 = K",
		"K = K*N",
		"R2 = K",
	)

	expect(t, r, []string{"assign K = @N", "assign @R1 = K", "assign $W1 = mul.L(K, @N)", "assign @R2 = $W1"}, nil)
}

// TestWebsJoined checks that stores a read can't tell apart stay one cell:
// K is set on two paths that meet at its read.
func TestWebsJoined(t *testing.T) {
	r := webbed(t,
		"SUBROUTINE S(N, R1)",
		"INTEGER R1",
		"IF (N .GT. 0) THEN",
		"K = N",
		"ELSE",
		"K = -N",
		"END IF",
		"R1 = K",
	)

	if got := cellsNamed(r); len(got) != 0 {
		t.Errorf("K's two stores reach one read, yet it has the cells %v:\n%s", got, codeText(r))
	}
}

// TestWebsLeftAlone checks the variables the pass doesn't touch: one a
// later call may read (it has one home), one that shares storage with
// another, one whose address is given away, and one that is VOLATILE.
func TestWebsLeftAlone(t *testing.T) {
	cases := []struct {
		name  string
		lines []string
	}{
		{"read before it is set", []string{"IF (N .GT. 0) R1 = K", "K = 1", "R1 = R1 + K", "K = 2", "R2 = K"}},
		{"shares storage", []string{"INTEGER B(2)", "EQUIVALENCE (K, B(2))", "K = N", "R1 = K", "K = N*2", "R2 = K + B(2)"}},
		{"passed to a routine", []string{"K = 1", "CALL T(K)", "K = 2", "R2 = K"}},
		{"VOLATILE", []string{"VOLATILE K", "K = 1", "R1 = K", "K = 2", "R2 = K"}},
		{"named in SAVE", []string{"SAVE K", "K = 1", "R1 = K", "K = 2", "R2 = K"}},
	}

	for _, c := range cases {
		lines := append([]string{"SUBROUTINE S(N, R1, R2)", "INTEGER R1, R2"}, c.lines...)

		if got := cellsNamed(webbed(t, lines...)); len(got) != 0 {
			t.Errorf("%s: K has the cells %v", c.name, got)
		}
	}
}
