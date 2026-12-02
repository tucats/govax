package pli

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/dbgtable"
)

// TestDebugTable checks /DEBUG's table in the MACRO file: .ENABLE DEBUG,
// a block's R line with its parent and static link, each variable's type
// and place (a frame slot, a parameter's address in the frame or, under
// /OPTIMIZE, in the argument list, a STATIC symbol, a BASED variable's
// pointer, a CONTROLLED one's anchor, a DEFINED one's base, a * bounds
// parameter's descriptor in the argument list), an array's bounds and
// strides, and a structure's members; and /DEBUG=NOTRACEBACK's directive, without the
// traceback marker.
func TestDebugTable(t *testing.T) {
	t.Parallel()

	program := []string{
		"M: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE A(2:4) FIXED BINARY(15), D FIXED DECIMAL(7,2), F FLOAT BINARY(53);",
		"    DECLARE 1 S STATIC, 2 X FIXED BINARY(31), 2 Y CHARACTER(5) VARYING;",
		"    DECLARE P POINTER, B FIXED BINARY(31) BASED(P), C FIXED BINARY(31) CONTROLLED;",
		"    DECLARE E FIXED BINARY(15) DEFINED(A(3)), H CHARACTER(9), G CHARACTER(2) DEFINED(H) POSITION(4);",
		"    E = 1; G = 'ab';",
		"    CALL INNER('hello', 3, A);",
		"INNER: PROCEDURE(T, N, V);",
		"    DECLARE T CHARACTER(*), N FIXED BINARY(31), V(*) FIXED BINARY(15);",
		"    A(2) = LENGTH(T) + N + V(3);",
		"END INNER;",
		"END M;",
	}

	for _, optimize := range []bool{false, true} {
		result := Compile(Options{Version: "1.0", Compiled: fixed, Optimize: optimize, Debug: dbgtable.Debug{Symbols: true}},
			[]File{{Spec: "M.PLI", Name: "M", Lines: program}})
		if result.MACRO == nil {
			t.Fatalf("didn't compile: %v", result.Messages)
		}

		assemble(t, result.MACRO)

		text := strings.Join(result.MACRO, "\n")
		if !strings.Contains(text, "\t.ENABLE\tDEBUG") || !strings.Contains(text, dbgtable.PLIMarker) {
			t.Errorf("no .ENABLE DEBUG or marker:\n%s", text)
		}

		table := dbgtable.ParsePLI(result.MACRO)
		m, inner := table.Routines["M"], table.Routines["M.INNER"]

		if m == nil || inner == nil || inner.Parent != "M" || inner.PLIName != "INNER" || inner.Line != 8 {
			t.Fatalf("routines %+v", table.Routines)
		}

		check := func(r *dbgtable.PLIBlock, name, typ string, place string) *dbgtable.PLIVar {
			t.Helper()

			v := r.Vars[name]
			got := "-"

			if v != nil && v.Reachable {
				got = v.Place.String()
			}

			if v == nil || v.Type != typ || got != place && place != "*" {
				t.Errorf("optimize %v: %s is %+v, want %s at %s", optimize, name, v, typ, place)
			}

			return v
		}

		if a := check(m, "A", "FB2", "*"); a != nil && (len(a.Bounds) != 1 || a.Bounds[0].Lower != 2 || a.Strides[0] != 2) {
			t.Errorf("A's bounds %v, strides %v", a.Bounds, a.Strides)
		}

		check(m, "D", "FD7,2", "*")
		check(m, "F", "FLD", "*")
		check(m, "P", "P", "*")
		check(m, "B", "FB4", "B:P")
		check(m, "C", "FB4", "C:M.C")
		check(m, "E", "FB2", "E:0:-:A(3)")
		check(m, "G", "C2", "E:24:-:H")

		if v := check(inner, "V", "FB2", "H:3"); v != nil && (len(v.Bounds) != 1 || v.Bounds[0].Known) {
			t.Errorf("V's bounds %v", v.Bounds)
		}

		if s := check(m, "S", "S", "S:M.S"); s != nil && (len(s.Members) != 2 || s.Members[1].Path != "S.Y" ||
			s.Members[1].Offset != 32 || s.Members[1].Type != "CV5") {
			t.Errorf("S's members %+v", s.Members)
		}

		// A string parameter's slot holds its length after the address,
		// so it stays in the frame; a scalar's address is read from the
		// argument list under /OPTIMIZE.
		check(inner, "T", "C*", "P:-12")

		want := "P:-20"
		if optimize {
			want = "A:2"
		}

		check(inner, "N", "FB4", want)
	}

	result := Compile(Options{Version: "1.0", Compiled: fixed, Debug: dbgtable.Debug{NoTraceback: true}},
		[]File{{Spec: "M.PLI", Name: "M", Lines: program}})
	text := strings.Join(result.MACRO, "\n")

	if !strings.Contains(text, ".DISABLE TRACEBACK") || strings.Contains(text, dbgtable.PLIMarker) || strings.Contains(text, dbgtable.Prefix) {
		t.Errorf("/DEBUG=NOTRACEBACK's MACRO:\n%s", text)
	}
}

// TestDebugTableFileBlock: the declarations outside every procedure are a
// block of their own, dbgtable.PLIFileBlock, written once, the block
// around each external procedure; a procedure's own structure, whose
// member has a file-level member's name, is the procedure's alone.
func TestDebugTableFileBlock(t *testing.T) {
	t.Parallel()

	program := []string{
		"DECLARE 1 FS STATIC, 2 E FIXED BINARY(31), 2 FONLY FIXED BINARY(31);",
		"DECLARE FPTR POINTER STATIC, FB FIXED BINARY(31) BASED(FPTR);",
		"M: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE 1 PS, 2 E FIXED BINARY(31);",
		"    PS.E = FS.E + FB;",
		"END M;",
		"N: PROCEDURE;",
		"    FS.FONLY = 1;",
		"END N;",
	}

	result := Compile(Options{Version: "1.0", Compiled: fixed, Debug: dbgtable.Debug{Symbols: true}},
		[]File{{Spec: "M.PLI", Name: "M", Lines: program}})
	if result.MACRO == nil {
		t.Fatalf("didn't compile: %v", result.Messages)
	}

	assemble(t, result.MACRO)

	text := strings.Join(result.MACRO, "\n")
	if n := strings.Count(text, " R "+dbgtable.PLIFileBlock+" "); n != 1 {
		t.Errorf("%d file blocks:\n%s", n, text)
	}

	table := dbgtable.ParsePLI(result.MACRO)
	file, m, n := table.Routines[dbgtable.PLIFileBlock], table.Routines["M"], table.Routines["N"]

	if file == nil || m == nil || n == nil || !file.IsFile() || m.Parent != dbgtable.PLIFileBlock || n.Parent != dbgtable.PLIFileBlock {
		t.Fatalf("routines %+v", table.Routines)
	}

	if len(file.Order) != 3 || file.Vars["FS"] == nil || file.Vars["FPTR"] == nil || file.Vars["FB"] == nil {
		t.Errorf("the file's variables %+v", file.Order)
	}

	if len(m.Order) != 1 || m.Vars["PS"] == nil || len(n.Order) != 0 {
		t.Errorf("M's %+v, N's %+v", m.Order, n.Order)
	}
}
