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

// pliTwinSource has two procedures, A and B, each with an internal
// procedure X, and a begin block in B's X.
const pliTwinSource = `TWIN: PROCEDURE OPTIONS(MAIN);
    CALL A;
    CALL B;
A: PROCEDURE;
    CALL X;
X: PROCEDURE;
    PUT SKIP LIST('A.X');
END X;
END A;
B: PROCEDURE;
    CALL X;
X: PROCEDURE;
    PUT SKIP LIST('B.X');
    BEGIN;
        PUT SKIP LIST('B.X.BEGIN');
    END;
END X;
END B;
END TWIN;
`

// TestPLIBreakAtRoutineName: under SET LANGUAGE PLI, SET BREAK takes a PL/I
// routine by its PL/I name (B, BEGIN%14), by a path of backslashes or
// periods (TWIN\A\X, B.X), and a name two blocks have by PL/I's scope
// rule from where the program is: stopped in B, X is B's own. CANCEL BREAK
// takes the same names.
func TestPLIBreakAtRoutineName(t *testing.T) {
	c, _ := runImage(t, pliDebugImageOf(t, pliTwinSource, "/NOOPTIMIZE"), machine.RunOptions{Debug: machine.DebugOn})
	noUserStep(c)
	dispatch(t, c, "SET LANGUAGE PLI")
	dispatch(t, c, "SET BREAK B")

	if out := say(t, c, "GO"); !strings.Contains(out, "break at routine DBGP\\TWIN.B") || !strings.Contains(out, "PL/I line 11: CALL X;") {
		t.Fatalf("GO to B:\n%s", out)
	}

	dispatch(t, c, "SET BREAK X")
	dispatch(t, c, "SET BREAK BEGIN%14")

	// TWIN\A\X and A.X are A's, whose call is over: the break is set and
	// never reached, and cancelled by the other form of its name.
	dispatch(t, c, `SET BREAK TWIN\A\X`)

	if out := say(t, c, "SHOW BREAK"); !strings.Contains(out, "TWIN.A.X") || !strings.Contains(out, "TWIN.B.X") || !strings.Contains(out, "BEGIN$14") {
		t.Errorf("SHOW BREAK:\n%s", out)
	}

	dispatch(t, c, "CANCEL BREAK A.X")

	if out := say(t, c, "SHOW BREAK"); strings.Contains(out, "TWIN.A.X\n") || strings.Contains(out, "TWIN.A.X ") {
		t.Errorf("CANCEL BREAK A.X left it:\n%s", out)
	}

	if out := say(t, c, "GO"); !strings.Contains(out, "break at routine DBGP\\TWIN.B.X") || !strings.Contains(out, "PL/I line 13: PUT SKIP LIST('B.X');") {
		t.Errorf("GO to B's X:\n%s", out)
	}

	if out := say(t, c, "GO"); !strings.Contains(out, "TWIN.B.X.BEGIN$14") || !strings.Contains(out, "PL/I line 15:") {
		t.Errorf("GO to the begin block:\n%s", out)
	}

	// A name no block has is still the evaluator's error.
	if _, err := sayErr(c, "SET BREAK NOSUCH"); err == nil {
		t.Error("SET BREAK NOSUCH succeeded")
	}
}

// pliFileSource declares a structure, a pointer, and a based variable
// outside every procedure, the structure with a member, E, the main
// procedure's own structure has too.
const pliFileSource = `DECLARE 1 FS STATIC, 2 E FIXED BINARY(31) INITIAL(1),
    2 FONLY FIXED BINARY(31) INITIAL(5);
DECLARE FPTR POINTER STATIC;
DECLARE FB FIXED BINARY(31) BASED(FPTR);
FILEV: PROCEDURE OPTIONS(MAIN);
    DECLARE 1 PS, 2 E FIXED BINARY(31);
    PS.E = 2;
    ALLOCATE FB;
    FB = 9;
    CALL INNER;
INNER: PROCEDURE;
    PUT SKIP LIST(E, FONLY, FB);
END INNER;
END FILEV;
`

// TestPLIFileLevelScope: the file's declarations are a block around the
// external procedure's, so in INNER, E is FILEV's PS.E, which hides the
// file's FS.E as PL/I's scope rule has it, while FONLY, FS.E, and the
// based FB (through a file-level pointer) are the file's; SHOW SYMBOL
// names a file-level member MODULE\NAME.
func TestPLIFileLevelScope(t *testing.T) {
	for _, qualifiers := range []string{"/NOOPTIMIZE", "/OPTIMIZE"} {
		t.Run(qualifiers, func(t *testing.T) {
			c, _ := runImage(t, pliDebugImageOf(t, pliFileSource, qualifiers), machine.RunOptions{Debug: machine.DebugOn})
			dispatch(t, c, "SET LANGUAGE PLI")
			dispatch(t, c, "SET BREAK INNER")
			dispatch(t, c, "GO")

			for command, want := range map[string]string{
				"EXAMINE E":     `E:   2`,
				"EXAMINE PS.E":  `PS.E:        2`,
				"EXAMINE FS.E":  `FS.E:        1`,
				"EXAMINE FONLY": `FONLY:       5`,
				"EXAMINE FB":    `FB:  9`,
			} {
				got := strings.TrimSpace(say(t, c, command))
				if strings.Join(strings.Fields(got), " ") != strings.Join(strings.Fields(want), " ") {
					t.Errorf("%s: got %q, want %q", command, got, want)
				}
			}

			if out := say(t, c, "SHOW SYMBOL FONLY"); !strings.Contains(out, `data DBGP\FS.FONLY`) {
				t.Errorf("SHOW SYMBOL FONLY:\n%s", out)
			}

			dispatch(t, c, "DEPOSIT E = 7")

			if got := strings.TrimSpace(say(t, c, "EXAMINE FS.E")); !strings.HasSuffix(got, " 1") {
				t.Errorf("DEPOSIT E changed FS.E: %q", got)
			}
		})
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

// pliReachSource has a variable of each kind whose place the program
// works out as it runs (docs/planning/PHASE-135 - Errata.md, subtask 14):
// CONTROLLED ones (a scalar of two generations, an array and a string of
// computed extents, one never allocated), DEFINED ones (POSITION on a
// string, an overlay array, an array of computed bounds), a string and an
// array of strings of computed length, a structure whose members' sizes
// are found at its block's entry, a PICTURE, and a parameter with *
// bounds. Under /OPTIMIZE, I, M, and T are kept in registers in REACH,
// which WORK uses for its own, so their values from WORK are the ones
// WORK's call saved.
const pliReachSource = `REACH: PROCEDURE OPTIONS(MAIN);
    DECLARE N FIXED BINARY(31) INITIAL(3);
    DECLARE C FIXED BINARY(31) CONTROLLED, NONE FIXED BINARY(31) CONTROLLED;
    DECLARE CA(N) FIXED BINARY(31) CONTROLLED, CS CHARACTER(N) CONTROLLED;
    DECLARE BASE CHARACTER(10) INITIAL('abcdefghij');
    DECLARE DS CHARACTER(4) DEFINED(BASE) POSITION(3);
    DECLARE NUMS(6) FIXED BINARY(31), DA(6) FIXED BINARY(31) DEFINED(NUMS);
    DECLARE PIC9 PICTURE '999V99', (I, M, T) FIXED BINARY(31);
    ALLOCATE C; C = 5; ALLOCATE C; C = 6;
    ALLOCATE CA; ALLOCATE CS;
    DO I = 1 TO 6; NUMS(I) = I * 10; END;
    DO I = 1 TO N; CA(I) = I * 100; END;
    T = 0; DO I = 1 TO 3; DO M = 1 TO 3; T = T + I; END; END;
    CS = 'pqr'; PIC9 = 12.34;
    CALL WORK;
    CALL STAR(NUMS, BASE);
    PUT SKIP LIST(DS, DA(2), C, CA(1), CS, PIC9, I);
WORK: PROCEDURE;
    DECLARE DD(N) FIXED BINARY(31) DEFINED(NUMS);
    DECLARE RS CHARACTER(N), SA(2) CHARACTER(N);
    DECLARE 1 SZ, 2 HEAD FIXED BINARY(31), 2 MID(N) FIXED BINARY(15),
              2 TAIL CHARACTER(2), 2 NAME CHARACTER(N), 2 LAST FIXED BINARY(15);
    DECLARE (J, K) FIXED BINARY(31);
    RS = 'xyz'; SA(1) = 'abc'; SA(2) = 'def';
    SZ.HEAD = 1; SZ.TAIL = 'tt'; SZ.NAME = 'nam'; SZ.LAST = 9;
    DO J = 1 TO N; SZ.MID(J) = J + 70; END;
    K = 0;
    DO J = 1 TO 10; K = K + J; END;
    PUT SKIP LIST(DD(3), RS, SZ.TAIL, K);
END WORK;
STAR: PROCEDURE(A, S);
    DECLARE A(*) FIXED BINARY(31), S CHARACTER(*);
    PUT SKIP LIST(A(1), S);
END STAR;
END REACH;
`

// TestPLIReach: the debugger finds each of pliReachSource's names whose
// place is worked out as the program runs, in both optimizer modes, from
// WORK (line 29, after its loops) and from STAR (line 33); a DEPOSIT through a
// CONTROLLED generation, a DEFINED name, a sized member, and a PICTURE
// reads back; a CONTROLLED variable with no generation is NOTALLOC.
func TestPLIReach(t *testing.T) {
	for _, qualifiers := range []string{"/NOOPTIMIZE", "/OPTIMIZE"} {
		t.Run(qualifiers, func(t *testing.T) {
			c, _ := runImage(t, pliDebugImageOf(t, pliReachSource, qualifiers), machine.RunOptions{Debug: machine.DebugOn})
			dispatch(t, c, "SET LANGUAGE PLI")
			dispatch(t, c, "SET BREAK %LINE 29")
			dispatch(t, c, "GO")

			same := func(command, want string) {
				t.Helper()

				got := strings.TrimSpace(say(t, c, command))
				if strings.Join(strings.Fields(got), " ") != strings.Join(strings.Fields(want), " ") {
					t.Errorf("%s: got %q, want %q", command, got, want)
				}
			}

			for _, check := range [][2]string{
				{"EXAMINE C", `C: 6`},
				{"EXAMINE CA(2)", `CA(2): 200`},
				{"EXAMINE CS", `CS: 'pqr'`},
				{"EXAMINE DS", `DS: 'cdef'`},
				{"EXAMINE DA(4)", `DA(4): 40`},
				{"EXAMINE DD(3)", `DD(3): 30`},
				{"EXAMINE RS", `RS: 'xyz'`},
				{"EXAMINE SA(2)", `SA(2): 'def'`},
				{"EXAMINE SZ.HEAD", `SZ.HEAD: 1`},
				{"EXAMINE SZ.MID(3)", `SZ.MID(3): 73`},
				{"EXAMINE SZ.TAIL", `SZ.TAIL: 'tt'`},
				{"EXAMINE SZ.NAME", `SZ.NAME: 'nam'`},
				{"EXAMINE SZ.LAST", `SZ.LAST: 9`},
				{"EXAMINE PIC9", `PIC9: '01234'`},
				{"EXAMINE I", `I: 4`},
				{"EXAMINE M", `M: 4`},
				{"EXAMINE T", `T: 18`},
				{"EXAMINE K", `K: 55`},
			} {
				same(check[0], check[1])
			}

			if got := say(t, c, "EXAMINE CA"); strings.Count(got, "\n") != 3 || !strings.Contains(got, "CA(3):") {
				t.Errorf("EXAMINE CA: %q", got)
			}

			if got := say(t, c, "EXAMINE SZ"); !strings.Contains(got, "SZ.MID(2):") || !strings.Contains(got, "SZ.NAME:") ||
				!strings.Contains(got, "SZ.LAST:") || strings.Count(got, "\n") != 7 {
				t.Errorf("EXAMINE SZ: %q", got)
			}

			if _, err := sayErr(c, "EXAMINE NONE"); err == nil || !strings.Contains(err.Error(), "NOTALLOC") {
				t.Errorf("EXAMINE NONE, with no generation: %v", err)
			}

			dispatch(t, c, "DEPOSIT C = 16")
			dispatch(t, c, "DEPOSIT DS = 'WXYZ'")
			dispatch(t, c, "DEPOSIT SZ.LAST = -2")
			dispatch(t, c, "DEPOSIT PIC9 = 7.5")

			for _, check := range [][2]string{
				{"EVALUATE C", "16"},
				{"EVALUATE BASE", "'abWXYZghij'"},
				{"EVALUATE SZ.LAST", "-2"},
				{"EVALUATE PIC9", "'00750'"},
			} {
				same(check[0], check[1])
			}

			if _, err := sayErr(c, "DEPOSIT PIC9 = 1234"); err == nil || !strings.Contains(err.Error(), "IVALOUTBNDS") {
				t.Errorf("DEPOSIT PIC9 = 1234, too many digits: %v", err)
			}

			if got := say(t, c, "SHOW SYMBOL/ADDRESS DS"); !strings.Contains(got, "defined on BASE, 16 bits on") {
				t.Errorf("SHOW SYMBOL/ADDRESS DS: %q", got)
			}

			dispatch(t, c, "SET BREAK %LINE 33")
			dispatch(t, c, "GO")

			same("EXAMINE A(5)", `A(5): 50`)
			same("EXAMINE S", `S: 'abWXYZghij'`) // DS's DEPOSIT, through BASE

			if got := say(t, c, "EXAMINE A"); strings.Count(got, "\n") != 6 || !strings.Contains(got, "A(6):") {
				t.Errorf("EXAMINE A: %q", got)
			}
		})
	}
}

// TestPLIColumnMajorArgument: a FORTRAN array, stored by columns, given
// to a PL/I M(*,*) by %DESCR, is FL_COLUMN in its descriptor, and the
// debugger walks it as the program does: M(I,J) is IA(I,J), and M whole
// is its elements in PL/I's row-major order.
func TestPLIColumnMajorArgument(t *testing.T) {
	const pli = `COLM: PROCEDURE OPTIONS(MAIN);
    DECLARE FTNCALL ENTRY;
    CALL FTNCALL;
END COLM;
SHOWPL: PROCEDURE(M);
    DECLARE M(*,*) FIXED BINARY(31);
    PUT SKIP LIST(M(3,2));
END SHOWPL;
`

	const ftn = `      SUBROUTINE FTNCALL
      INTEGER IA(2:3,4), I, J
      DO 20 J = 1, 4
         DO 10 I = 2, 3
            IA(I,J) = 10*I + J
   10    CONTINUE
   20 CONTINUE
      CALL SHOWPL(%DESCR(IA))
      RETURN
      END
`

	c := newRunnableConsole(t)
	d := console.NewDispatcher(c, consoletest.ConsoleGrammar(t))

	dir := t.TempDir()
	t.Chdir(dir)

	file := func(name string) string { return filepath.Join(dir, name) }

	for name, text := range map[string]string{"colm.pli": pli, "ftn.for": ftn} {
		if err := os.WriteFile(file(name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	for _, command := range []string{
		`PLI "` + file("colm.pli") + `"/HOST/DEBUG/OBJECT="` + file("colm.obj") + `"/MACRO="` + file("colm.mar") + `"`,
		`FORTRAN "` + file("ftn.for") + `"/HOST/NOOPTIMIZE/OBJECT="` + file("ftn.obj") + `"`,
		`LINK "` + file("colm.obj") + `","` + file("ftn.obj") + `"/HOST/DEBUG/EXECUTABLE="` + file("colm.exe") + `"`,
	} {
		if err := d.Dispatch(command); err != nil {
			t.Fatalf("%s: %v", command, err)
		}
	}

	run, _ := runImage(t, file("colm.exe"), machine.RunOptions{Debug: machine.DebugOn})
	dispatch(t, run, "SET LANGUAGE PLI")
	dispatch(t, run, "SET BREAK %LINE 7")
	dispatch(t, run, "GO")

	for command, want := range map[string]string{
		"EXAMINE M(3,2)": `M(3,2): 32`,
		"EXAMINE M(2,4)": `M(2,4): 24`,
	} {
		got := strings.TrimSpace(say(t, run, command))
		if strings.Join(strings.Fields(got), " ") != strings.Join(strings.Fields(want), " ") {
			t.Errorf("%s: got %q, want %q", command, got, want)
		}
	}

	got := strings.Join(strings.Fields(say(t, run, "EXAMINE M")), " ")
	if want := "M(2,1): 21 M(2,2): 22 M(2,3): 23 M(2,4): 24 M(3,1): 31 M(3,2): 32 M(3,3): 33 M(3,4): 34"; got != want {
		t.Errorf("EXAMINE M: got %q, want %q", got, want)
	}
}

// pliComplexSource has a complex variable of each base and scale (IBM's
// COMPLEX, a govax extension: docs/planning/PHASE-136 - PLI COMPLEX.md,
// subtask 8).
const pliComplexSource = `DBGC: PROCEDURE OPTIONS(MAIN);
    DECLARE Z COMPLEX FLOAT BINARY(53), W COMPLEX FLOAT BINARY(24);
    DECLARE K COMPLEX FIXED BINARY(15), D COMPLEX FIXED DECIMAL(7,2);
    DECLARE A(2) COMPLEX FIXED BINARY(31);
    Z = 1.5+2I;
    W = -0.25-4I;
    K = 7-3I;
    D = 12.5I;
    A(1) = 1+1I;
    A(2) = -5+6I;
    CALL DONE;
    PUT SKIP LIST(Z, W, K, D, A);
DONE: PROCEDURE;
END DONE;
END DBGC;
`

// TestPLIComplexVariables: EXAMINE shows a complex variable in PL/I's
// form, the real part as its type shows it, the imaginary part signed,
// then I; DEPOSIT reads that form, an imaginary part alone, and a real
// part alone.
func TestPLIComplexVariables(t *testing.T) {
	for _, qualifiers := range []string{"/NOOPTIMIZE", "/OPTIMIZE"} {
		t.Run(qualifiers, func(t *testing.T) {
			c, _ := runImage(t, pliDebugImageOf(t, pliComplexSource, qualifiers), machine.RunOptions{Debug: machine.DebugOn})
			dispatch(t, c, "SET BREAK DBGC.DONE")
			dispatch(t, c, "GO")
			dispatch(t, c, "SET LANGUAGE PLI")

			for command, want := range map[string]string{
				"EXAMINE DBGC\\Z":    `DBGC\Z: 1.500000000000000+2.000000000000000I`,
				"EXAMINE DBGC\\W":    `DBGC\W: -0.2500000-4.000000I`,
				"EXAMINE DBGC\\K":    `DBGC\K: 7-3I`,
				"EXAMINE DBGC\\D":    `DBGC\D: 0.00+12.50I`,
				"EXAMINE DBGC\\A(2)": `DBGC\A(2): -5+6I`,
			} {
				got := strings.TrimSpace(say(t, c, command))
				if strings.Join(strings.Fields(got), " ") != want {
					t.Errorf("%s: got %q, want %q", command, got, want)
				}
			}

			dispatch(t, c, "DEPOSIT DBGC\\Z = -3.5+0.125I")
			dispatch(t, c, "DEPOSIT DBGC\\K = -9I")
			dispatch(t, c, "DEPOSIT DBGC\\D = 4.25")
			dispatch(t, c, "DEPOSIT DBGC\\A(1) = 2-10I")

			for command, want := range map[string]string{
				"EVALUATE DBGC\\Z":    "-3.500000000000000+0.1250000000000000I",
				"EVALUATE DBGC\\K":    "0-9I",
				"EVALUATE DBGC\\D":    "4.25+0.00I",
				"EVALUATE DBGC\\A(1)": "2-10I",
			} {
				if got := strings.TrimSpace(say(t, c, command)); got != want {
					t.Errorf("%s: got %q, want %q", command, got, want)
				}
			}
		})
	}
}
