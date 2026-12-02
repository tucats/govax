package debugger_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console"
	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/machine"
)

// pliDebugSource is a PL/I program with a variable of each kind the
// debugger shows, and an internal procedure with a parameter of * length
// and a begin block, stopped in by the tests below (docs/planning/PHASE-132
// - PLI compiler usability.md, subtasks 10 and 11).
const pliDebugSource = `DBGP: PROCEDURE OPTIONS(MAIN);
    DECLARE I FIXED BINARY(31), H FIXED BINARY(15), D FIXED DECIMAL(7,2);
    DECLARE F FLOAT BINARY(24), S CHARACTER(5), V CHARACTER(10) VARYING;
    DECLARE B BIT(4), A(2:4) FIXED BINARY(31);
    DECLARE 1 PT STATIC, 2 X FIXED BINARY(31), 2 Y FIXED BINARY(31);
    DECLARE P POINTER, BV FIXED BINARY(31) BASED(P);
    I = 7; H = -3; D = 12.5; F = 1.5; S = 'ab'; V = 'hello'; B = '1010'B;
    A(2) = 20; A(3) = 30; A(4) = 40; PT.X = 1; PT.Y = 2;
    P = ADDR(I);
    CALL INNER(S);
    PUT SKIP LIST(I, A(3));
INNER: PROCEDURE(T);
    DECLARE T CHARACTER(*);
    DECLARE K FIXED BINARY(31);
    K = 99;
    BEGIN;
        K = K + 1;
    END;
    I = K;
END INNER;
END DBGP;
`

// pliDebugImage compiles pliDebugSource with PLI/DEBUG and the qualifiers
// given, links it /DEBUG, and returns the image's path.
func pliDebugImage(t *testing.T, qualifiers string) string {
	t.Helper()

	return pliDebugImageOf(t, pliDebugSource, qualifiers)
}

// pliDebugImageOf is pliDebugImage of a program's source.
func pliDebugImageOf(t *testing.T, source, qualifiers string) string {
	t.Helper()

	c := newRunnableConsole(t)
	d := console.NewDispatcher(c, consoletest.ConsoleGrammar(t))

	dir := t.TempDir()
	t.Chdir(dir)

	file := func(name string) string { return filepath.Join(dir, name) }

	if err := os.WriteFile(file("dbgp.pli"), []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, command := range []string{
		`PLI "` + file("dbgp.pli") + `"/HOST/DEBUG` + qualifiers + `/OBJECT="` + file("dbgp.obj") + `"/MACRO="` + file("dbgp.mar") + `"`,
		`LINK "` + file("dbgp.obj") + `"/HOST/DEBUG/EXECUTABLE="` + file("dbgp.exe") + `"`,
	} {
		if err := d.Dispatch(command); err != nil {
			t.Fatalf("%s: %v", command, err)
		}
	}

	return file("dbgp.exe")
}

// TestPLIVariables: stopped in INNER (after its prologue, a break at a
// routine stopping at its first statement), EXAMINE shows each kind of
// variable as its PL/I type: INNER's own, its parameter of * length, and
// DBGP's through the static link; a structure member by member, a member
// by its partial name, an array element and a whole array, a based
// variable through its declared pointer and through P->; DEPOSIT and
// EVALUATE read and write them; a path names a block; SET LANGUAGE PLI
// makes the radix decimal.
func TestPLIVariables(t *testing.T) {
	for _, qualifiers := range []string{"/NOOPTIMIZE", "/OPTIMIZE"} {
		t.Run(qualifiers, func(t *testing.T) {
			c, _ := runImage(t, pliDebugImage(t, qualifiers), machine.RunOptions{Debug: machine.DebugOn})
			dispatch(t, c, "SET BREAK DBGP.INNER")
			dispatch(t, c, "GO")

			// The session's language is the module's, MACRO, in
			// hexadecimal; SET LANGUAGE PLI makes it decimal.
			if got := strings.TrimSpace(say(t, c, "EVALUATE A(4)")); got != "00000028" {
				t.Errorf("EVALUATE A(4) in MACRO's radix: %q", got)
			}

			dispatch(t, c, "SET LANGUAGE PLI")

			for command, want := range map[string]string{
				"EXAMINE T":    `T:   'ab   '`,
				"EXAMINE I":    `I:   7`,
				"EXAMINE H":    `H:   -3`,
				"EXAMINE D":    `D:   12.50`,
				"EXAMINE F":    `F:   1.500000`,
				"EXAMINE V":    `V:   'hello'`,
				"EXAMINE B":    `B:   '1010'B`,
				"EXAMINE A(3)": `A(3):        30`,
				"EXAMINE X":    `X:   1`,
				"EXAMINE BV":   `BV:  7`,
				"EXAMINE P->BV": `BV:  7`,
				"EXAMINE DBGP\\I": `DBGP\I:      7`,
			} {
				got := strings.TrimSpace(say(t, c, command))
				if strings.Join(strings.Fields(got), " ") != strings.Join(strings.Fields(want), " ") {
					t.Errorf("%s: got %q, want %q", command, got, want)
				}
			}

			if got := say(t, c, "EXAMINE PT"); !strings.Contains(got, "PT.X:") || !strings.Contains(got, "PT.Y:") {
				t.Errorf("EXAMINE PT: %q", got)
			}

			if got := say(t, c, "EXAMINE A"); strings.Count(got, "\n") != 3 || !strings.Contains(got, "A(4):") {
				t.Errorf("EXAMINE A: %q", got)
			}

			dispatch(t, c, "DEPOSIT D = 3.25")
			dispatch(t, c, "DEPOSIT V = 'bye'")
			dispatch(t, c, "DEPOSIT B = '0110'B")
			dispatch(t, c, "DEPOSIT PT.Y = 5")

			for command, want := range map[string]string{
				"EVALUATE D":    "3.25",
				"EVALUATE V":    "'bye'",
				"EVALUATE B":    "'0110'B",
				"EVALUATE PT.Y": "5",
			} {
				if got := strings.TrimSpace(say(t, c, command)); got != want {
					t.Errorf("%s: got %q, want %q", command, got, want)
				}
			}

			if got := strings.TrimSpace(say(t, c, "EVALUATE A(I-4)")); got != "30" {
				t.Errorf("EVALUATE A(I-4): %q", got)
			}
		})
	}
}

// TestPLILinesAndSteps: a PL/I module's lines are PL/I lines. A stop shows
// the PL/I line above the MACRO line; STEP goes from INNER's first
// statement to its next line, STEP/INTO into the begin block's first
// statement, past its prologue; SHOW CALLS gives each routine's line; TYPE
// shows PL/I lines.
func TestPLILinesAndSteps(t *testing.T) {
	c, _ := runImage(t, pliDebugImage(t, "/NOOPTIMIZE"), machine.RunOptions{Debug: machine.DebugOn})
	noUserStep(c)
	dispatch(t, c, "SET BREAK DBGP.INNER")

	if out := say(t, c, "GO"); !strings.Contains(out, "PL/I line 15: K = 99;") {
		t.Errorf("GO to INNER:\n%s", out)
	}

	if out := say(t, c, "STEP"); !strings.Contains(out, "PL/I line 16: BEGIN;") {
		t.Errorf("STEP:\n%s", out)
	}

	if out := say(t, c, "STEP/INTO"); !strings.Contains(out, `DBGP.INNER.BEGIN$16\%LINE 17`) || !strings.Contains(out, "PL/I line 17: K = K + 1;") {
		t.Errorf("STEP/INTO the begin block:\n%s", out)
	}

	out := say(t, c, "SHOW CALLS")
	for _, want := range []string{"17", "16", "10"} {
		if !strings.Contains(out, want) {
			t.Errorf("SHOW CALLS lacks line %s:\n%s", want, out)
		}
	}

	dispatch(t, c, "SET LANGUAGE PLI")

	// SHOW SYMBOL lists PL/I names, under PLI, with their attributes.
	out = say(t, c, "SHOW SYMBOL/TYPE/ADDRESS K")
	for _, want := range []string{`data DBGP\INNER\K`, "type: FIXED BINARY (4 bytes)", "in the frame, at "} {
		if !strings.Contains(out, want) {
			t.Errorf("SHOW SYMBOL/TYPE/ADDRESS K lacks %q:\n%s", want, out)
		}
	}

	if out := say(t, c, `SHOW SYMBOL/TYPE DBGP\P*`); !strings.Contains(out, `data DBGP\DBGP\PT.X`) || !strings.Contains(out, "type: POINTER") {
		t.Errorf("SHOW SYMBOL/TYPE DBGP\\P*:\n%s", out)
	}

	if out := say(t, c, "TYPE 15"); !strings.Contains(out, "15: ") || !strings.Contains(out, "K = 99;") {
		t.Errorf("TYPE 15:\n%s", out)
	}
}

// TestPLIBreakAtLine: SET BREAK %LINE n counts PL/I lines, a line of a
// begin block's code too, and EXAMINE/SOURCE shows the PL/I line.
func TestPLIBreakAtLine(t *testing.T) {
	c, _ := runImage(t, pliDebugImage(t, "/NOOPTIMIZE"), machine.RunOptions{Debug: machine.DebugOn})
	dispatch(t, c, "SET LANGUAGE PLI")
	dispatch(t, c, "SET BREAK %LINE 17")

	if out := say(t, c, "GO"); !strings.Contains(out, `BEGIN$16\%LINE 17`) || !strings.Contains(out, "PL/I line 17: K = K + 1;") {
		t.Errorf("GO to %%LINE 17:\n%s", out)
	}

	if out := say(t, c, "EVALUATE K"); strings.TrimSpace(out) != "99" {
		t.Errorf("K at line 17 is %q", out)
	}

	if out := say(t, c, "EXAMINE/SOURCE .PC"); !strings.Contains(out, "K = K + 1;") {
		t.Errorf("EXAMINE/SOURCE .PC:\n%s", out)
	}
}

// pliDynamicSource has AUTOMATIC arrays whose bounds are computed when
// their block starts: a two-dimensional array of scalars and an array of
// structures with a member array, reached from a procedure nested in their
// block (docs/planning/PHASE-133 - PLI milestone.md, subtask 3).
const pliDynamicSource = `DYN: PROCEDURE OPTIONS(MAIN);
    CALL WORK(3);
WORK: PROCEDURE(N);
    DECLARE (N, I, J) FIXED BINARY(31);
    DECLARE M(N, 0:N) FIXED BINARY(31);
    DECLARE 1 T(-1:N), 2 ID FIXED BINARY(15), 2 B(2) CHARACTER(2);
    DO I = 1 TO N;
        DO J = 0 TO N;
            M(I, J) = 10 * I + J;
        END;
    END;
    DO I = -1 TO N;
        T(I).ID = I;
        T(I).B(1) = 'x' || TRIM(CHARACTER(I + 1));
        T(I).B(2) = 'y' || TRIM(CHARACTER(I + 1));
    END;
    CALL LOOK;
LOOK: PROCEDURE;
    PUT SKIP LIST(M(N, N));
END LOOK;
END WORK;
END DYN;
`

// TestPLIDynamicArrays: stopped in LOOK, the debugger finds WORK's arrays
// by the class A descriptors WORK's entry made, their bounds the
// descriptor's: an element, a whole row and a whole array, an array of
// structures' element and member, a DEPOSIT read back; SHOW SYMBOL says
// where the array is described.
func TestPLIDynamicArrays(t *testing.T) {
	for _, qualifiers := range []string{"/NOOPTIMIZE", "/OPTIMIZE"} {
		t.Run(qualifiers, func(t *testing.T) {
			c, _ := runImage(t, pliDebugImageOf(t, pliDynamicSource, qualifiers), machine.RunOptions{Debug: machine.DebugOn})
			dispatch(t, c, "SET BREAK DYN.WORK.LOOK")
			dispatch(t, c, "GO")
			dispatch(t, c, "SET LANGUAGE PLI")

			for command, want := range map[string]string{
				"EXAMINE M(2,3)":    `M(2,3):      23`,
				"EXAMINE M(3,0)":    `M(3,0):      30`,
				"EXAMINE T(-1).ID":  `T.ID(-1):    -1`,
				"EXAMINE T(2).B(2)": `T.B(2,2):    'y3'`,
			} {
				got := strings.TrimSpace(say(t, c, command))
				if strings.Join(strings.Fields(got), " ") != strings.Join(strings.Fields(want), " ") {
					t.Errorf("%s: got %q, want %q", command, got, want)
				}
			}

			if got := say(t, c, "EXAMINE M"); strings.Count(got, "\n") != 12 || !strings.Contains(got, "M(3,3):") {
				t.Errorf("EXAMINE M: %q", got)
			}

			if got := say(t, c, "EXAMINE M(2,0:3)"); strings.Count(got, "\n") != 4 || !strings.Contains(got, "M(2,0):") {
				t.Errorf("EXAMINE M(2,0:3): %q", got)
			}

			if got := say(t, c, "EXAMINE T(0)"); !strings.Contains(got, "T(0).ID:") || !strings.Contains(got, "T(0).B(2):") ||
				strings.Contains(got, "T(0)T") {
				t.Errorf("EXAMINE T(0): %q", got)
			}

			dispatch(t, c, "DEPOSIT M(1,2) = 99")

			if got := strings.TrimSpace(say(t, c, "EVALUATE M(1,2)")); got != "99" {
				t.Errorf("EVALUATE M(1,2) after DEPOSIT: %q", got)
			}

			if got := say(t, c, "SHOW SYMBOL/ADDRESS M"); !strings.Contains(got, "described by the class A descriptor at") {
				t.Errorf("SHOW SYMBOL/ADDRESS M: %q", got)
			}
		})
	}
}

// pliOutsideSource declares its list's cell, a BASED template with no
// pointer of its own, and the list's head and count outside every
// procedure (Phase 133, subtask 14): names the debugger finds from any
// procedure of the file, the template through a pointer a reference gives.
const pliOutsideSource = `DECLARE 1 CELL BASED, 2 VAL FIXED BINARY(31), 2 NEXT POINTER;
DECLARE COUNT FIXED BINARY(31) STATIC INITIAL(0), HEAD POINTER STATIC;
LISTP: PROCEDURE OPTIONS(MAIN);
    DECLARE (P, Q) POINTER;
    ALLOCATE CELL SET(P);
    ALLOCATE CELL SET(Q);
    P->CELL.VAL = 10;
    P->CELL.NEXT = Q;
    Q->CELL.VAL = 20;
    Q->CELL.NEXT = NULL();
    HEAD = P;
    COUNT = 2;
    CALL SHOW;
SHOW: PROCEDURE;
    PUT SKIP LIST(COUNT);
END SHOW;
END LISTP;
`

// TestPLIOutsideAndChains examines variables declared outside every
// procedure, from an internal procedure, and a list through a chain of
// pointers: P->CELL.NEXT->CELL.VAL is CELL at the address in P's NEXT. A
// template with no pointer can't be examined alone.
func TestPLIOutsideAndChains(t *testing.T) {
	c, _ := runImage(t, pliDebugImageOf(t, pliOutsideSource, "/NOOPTIMIZE"), machine.RunOptions{Debug: machine.DebugOn})
	dispatch(t, c, "SET BREAK LISTP.SHOW")
	dispatch(t, c, "SET LANGUAGE PLI")
	dispatch(t, c, "GO")

	for command, want := range map[string]string{
		"EXAMINE COUNT":                         `COUNT: 2`,
		"EXAMINE HEAD->CELL.VAL":                `CELL.VAL: 10`,
		"EXAMINE HEAD->CELL.NEXT->CELL.VAL":     `CELL.VAL: 20`,
		"EXAMINE HEAD->CELL.NEXT->CELL.NEXT":    `CELL.NEXT: 00000000`,
		"EXAMINE HEAD -> CELL.NEXT -> CELL.VAL": `CELL.VAL: 20`,
	} {
		got := strings.TrimSpace(say(t, c, command))
		if strings.Join(strings.Fields(got), " ") != strings.Join(strings.Fields(want), " ") {
			t.Errorf("%s: got %q, want %q", command, got, want)
		}
	}

	if _, err := sayErr(c, "EXAMINE CELL"); err == nil || !strings.Contains(err.Error(), "NOSYMBOL") {
		t.Errorf("EXAMINE CELL, a template with no pointer: %v", err)
	}
}
