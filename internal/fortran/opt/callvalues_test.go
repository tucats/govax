package opt

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/fortran/ir"
)

// called is a subroutine's routine after the passes up to and including
// call values. Its functions: LF is LOGICAL, KF INTEGER, DF REAL*8.
func called(t *testing.T, lines ...string) *ir.Routine {
	t.Helper()

	all := append([]string{
		"SUBROUTINE S(N, R, D)",
		"INTEGER R, KF",
		"LOGICAL LF",
		"DOUBLE PRECISION D, DF, X",
		"COMMON /C/ KC",
	}, lines...)

	r := routineOf(t, "S", append(all, "END")...)
	at := 0

	for i, p := range Passes {
		if p.Name == "call values" {
			at = i
		}
	}

	run([]*ir.Routine{r}, Passes[:at+1])

	return r
}

// TestCallValues checks each form in which a function's value is used where
// the call left it: read from R0 by the next statement, or stored by the call
// into the variable itself.
func TestCallValues(t *testing.T) {
	cases := []struct {
		name  string
		lines []string
		has   []string
	}{
		{"a LOGICAL function tested", []string{"IF (LF(N)) R = 1"},
			[]string{"call LF(ref @N)", "branch R0 B2 B3"}},
		{"its opposite tested", []string{"IF (.NOT. LF(N)) R = 1"},
			[]string{"call LF(ref @N)", "branch not.L(R0) B2 B3"}},
		{"compared with a constant", []string{"IF (KF(N) .GT. 5) R = 1"},
			[]string{"call KF(ref @N)", "branch gt.L(R0, 5) B2 B3"}},
		{"compared with a variable", []string{"IF (KF(N) .EQ. KC) R = 1"},
			[]string{"call KF(ref @N)", "branch eq.L(R0, KC) B2 B3"}},
		{"the first test of an .AND.", []string{"IF (LF(N) .AND. KC .GT. 2) R = 1"},
			[]string{"call LF(ref @N)", "branch and.L(R0, gt.L(KC, 2)) B2 B3"}},
		{"a REAL*8 value compared", []string{"IF (DF(N) .LT. D) R = 1"},
			[]string{"call DF(ref @N)", "branch lt.D(R0, @D) B2 B3"}},
		{"assigned", []string{"KC = KF(N)"},
			[]string{"call KF(ref @N) -> KC"}},
		{"assigned to a dummy argument", []string{"D = DF(N)"},
			[]string{"call DF(ref @N) -> @D"}},
		{"added to a variable", []string{"KC = KC + KF(N)"},
			[]string{"call KF(ref @N)", "assign KC = add.L(KC, R0)"}},
		{"converted", []string{"D = KF(N)"},
			[]string{"call KF(ref @N)", "assign @D = cvt.LD(R0)"}},
	}

	for _, c := range cases {
		r := called(t, c.lines...)
		text := "\n" + codeText(r) + "\n"

		for _, want := range c.has {
			if !strings.Contains(text, "\n"+want+"\n") {
				t.Errorf("%s: no line %q in:%s", c.name, want, text)
			}
		}

		if strings.Contains(text, "$T") {
			t.Errorf("%s: a temporary is left:%s", c.name, text)
		}
	}
}

// TestCallValuesKept checks the uses that keep the temporary: a value used
// twice, a value that isn't the first thing its statement's code reads (the
// second test of an .AND., an operand beside one that needs a register), and
// a value used after another statement.
func TestCallValuesKept(t *testing.T) {
	cases := []struct {
		name  string
		lines []string
	}{
		{"used twice", []string{"K = KF(N)", "KC = K*K"}},
		{"used twice in one test", []string{"K = KF(N)", "IF (K .GT. 2 .AND. K .LT. 9) R = 1"}},
		{"the second test of an .AND.", []string{"K = KF(N)", "IF (KC .GT. 2 .AND. K .GT. 3) R = 1"}},
		{"beside a subscripted operand", []string{"INTEGER A(10)", "COMMON /B/ A", "KC = KF(N) + A(R)"}},
		{"stored into a subscripted place", []string{"INTEGER A(10)", "COMMON /B/ A", "A(R) = KF(N) + 1"}},
		{"after another statement", []string{"K = KF(N)", "KC = 4", "IF (K .GT. 3) R = 1"}},
		{"read again later", []string{"K = KF(N)", "R = K + 1", "KC = K"}},
	}

	for _, c := range cases {
		r := called(t, c.lines...)

		if text := codeText(r); strings.Contains(text, "R0") {
			t.Errorf("%s: the value is read from R0:\n%s", c.name, text)
		}
	}
}

// TestCallValuesCode checks the instructions: the branch tests R0, with no
// move between the call and it.
func TestCallValuesCode(t *testing.T) {
	text := optimizedMacro(t,
		"SUBROUTINE S(N, R)",
		"INTEGER R",
		"LOGICAL LF",
		"IF (LF(N)) R = 1",
		"IF (KF(N) .GT. 5) R = 2",
		"END")

	for _, want := range []string{"CALLS\t#1,G^LF\n\tBLBC\tR0,", "CALLS\t#1,G^KF\n\tCMPL\tR0,#5\n"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in:\n%s", want, text)
		}
	}
}

// TestTemporaries checks the example at the top of Temporaries: a
// temporary that holds a function's value in one statement and is passed by
// reference in another becomes two, so the function's value can be read
// from R0; and one passed to FTNRTL by a descriptor keeps its cell for that.
func TestTemporaries(t *testing.T) {
	r := called(t,
		"IF (LF(N)) R = 1",
		"CALL SHOW(R + 1)",
		"IF (LF(N)) R = 2",
		"PRINT *, R + 2",
	)

	text := codeText(r)

	// The tests read R0; the argument and the list item keep temporaries.
	if n := strings.Count(text, "branch R0 "); n != 2 {
		t.Errorf("%d branches on R0, want 2:\n%s", n, text)
	}

	for _, want := range []string{"call SHOW(ref $T", "call FTN$IO_ITEM(ref $D1)"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in:\n%s", want, text)
		}
	}
}

// TestTemporariesJoined checks that a temporary a routine is given, and may
// store into, is one cell before and after the call: MAX's temporary, set,
// passed by reference, and read afterwards.
func TestTemporariesJoined(t *testing.T) {
	r := routineOf(t, "S",
		"SUBROUTINE S(N, R)",
		"INTEGER R",
		"R = KF(N + 1) + KF(N + 2)",
		"END")
	run([]*ir.Routine{r}, []Pass{{"temporaries", Temporaries}})

	// Each argument's temporary is the one its own call is given.
	text := codeText(r)

	for _, st := range strings.Split(text, "\n") {
		if name, ok := strings.CutPrefix(st, "assign $T"); ok {
			cell := "$T" + name[:strings.IndexByte(name, ' ')]

			if !strings.Contains(text, "call KF(ref "+cell+")") {
				t.Errorf("%s is set and never passed:\n%s", cell, text)
			}
		}
	}
}

// TestTemporariesDescribed checks that every use of a temporary through a
// descriptor in the read-only data stays in the cell the descriptor names:
// two PRINT statements' items share one temporary and one descriptor, and
// though neither reads what the other stored, both keep the cell.
func TestTemporariesDescribed(t *testing.T) {
	r := routineOf(t, "S",
		"SUBROUTINE S(R)",
		"INTEGER R",
		"PRINT *, R + 2",
		"PRINT *, R + 3",
		"END")
	run([]*ir.Routine{r}, []Pass{{"temporaries", Temporaries}})

	text := codeText(r)

	if n := strings.Count(text, "assign $T1 = "); n != 2 {
		t.Errorf("%d stores into $T1, the cell the items' descriptor names, want 2:\n%s", n, text)
	}
}
