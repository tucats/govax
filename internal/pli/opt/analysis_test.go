package opt

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/pli/diag"
	"github.com/tucats/govax/internal/pli/ir"
	"github.com/tucats/govax/internal/pli/parse"
	"github.com/tucats/govax/internal/pli/prep"
	"github.com/tucats/govax/internal/pli/sema"
	"github.com/tucats/govax/internal/pli/source"
)

// routineNamed is the program's routine of that name.
func routineNamed(t *testing.T, prog compiled, name string) *ir.Routine {
	t.Helper()

	for _, r := range prog.Routines {
		if r.Name == name || strings.HasSuffix(r.Name, "."+name) {
			return r
		}
	}

	t.Fatalf("no routine %s", name)

	return nil
}

// slotNamed is a routine's slot of that name.
func slotNamed(t *testing.T, r *ir.Routine, name string) *ir.Slot {
	t.Helper()

	for _, s := range r.Slots {
		if s.Name == name {
			return s
		}
	}

	t.Fatalf("%s has no slot %s", r.Name, name)

	return nil
}

const nestedProgram = `OUTER: PROCEDURE OPTIONS(MAIN);
    DECLARE (I, SUM, STEP, LIMIT, J) FIXED BINARY(31), TABLE(10) FIXED BINARY(31);
    DECLARE (SEEN, QUIET, OUT) FIXED BINARY(31);
    DECLARE ELSEWHERE ENTRY(FIXED BINARY(31));
    ON ENDFILE(SYSIN) SEEN = 1;
    STEP = 3; LIMIT = 10; SUM = 0; QUIET = 0; OUT = 0;
    CALL ELSEWHERE(OUT);
    DO I = 1 TO LIMIT;
        CALL FILL(I);
        SUM = SUM + LARGER(TABLE(I), I);
    END;
    PUT SKIP LIST(SUM, QUIET);
FILL: PROCEDURE(K);
    DECLARE K FIXED BINARY(31);
    TABLE(K) = MOD(K * STEP, LIMIT - 1);
    DO J = 1 TO 3; TABLE(K) = TABLE(K) + J; END;
END FILL;
LARGER: PROCEDURE(X, Y) RETURNS(FIXED BINARY(31));
    DECLARE (X, Y) FIXED BINARY(31);
    IF X > Y THEN RETURN(X);
    RETURN(Y);
END LARGER;
END OUTER;`

// TestSummary: what each nested routine reaches of its parent's
// variables, what an ON-unit makes ON-visible, and what is address-taken.
func TestSummary(t *testing.T) {
	t.Parallel()

	prog := lower(t, strings.Split(nestedProgram, "\n")...)
	sum := Summarize(prog.Program)

	outer := routineNamed(t, prog, "OUTER")
	fill, larger := routineNamed(t, prog, "FILL"), routineNamed(t, prog, "LARGER")
	s := NewStorage(outer, sum)

	slot := func(name string) Place { return whole(slotNamed(t, outer, name)) }

	for _, c := range []struct {
		callee *ir.Routine
		name   string
		want   bool
	}{
		{fill, "STEP", true}, {fill, "LIMIT", true}, {fill, "J", true}, {fill, "TABLE", true},
		{fill, "SUM", false}, {fill, "QUIET", false},
		{larger, "SUM", false}, {larger, "STEP", false},
		{larger, "I", true},     // passed by reference, to a procedure that reads it
		{larger, "TABLE", true}, // an element passed by reference
		{larger, "OUT", true},   // its address went to an external procedure: anyone has it
		{fill, "SEEN", true},    // the ON-unit sets it, and any callee may raise
		{nil, "QUIET", false},   // nothing that escapes reaches it
		{nil, "STEP", false},    // FILL reaches it, but FILL's address doesn't go out
	} {
		if c.callee == nil && c.name == "SUM" {
			continue
		}

		name := "PLIRTL"
		if c.callee != nil {
			name = c.callee.Name
		}

		if got := s.CallTouches(Callee{Routine: c.callee, Name: name}, slot(c.name)); got != c.want {
			t.Errorf("a call of %s touches %s: %v, want %v", name, c.name, got, c.want)
		}
	}

	if !s.OnVisible(slot("SEEN")) || s.OnVisible(slot("SUM")) {
		t.Errorf("ON-visible: SEEN %v, SUM %v; want true and false", s.OnVisible(slot("SEEN")), s.OnVisible(slot("SUM")))
	}

	// PUT LIST's descriptors give SUM's address only to PLIGRTL,
	// whose calls touch it and no other's.
	if !s.CallTouches(Callee{Name: "PLIG$IO_PUT"}, slot("SUM")) || s.CallTouches(Callee{Name: "LIB$WAIT"}, slot("SUM")) {
		t.Error("SUM, written by PUT LIST, isn't PLIGRTL's alone")
	}

	// OUT's address went to a procedure the compilation doesn't have. I's
	// went only to FILL and LARGER, which read through their parameters
	// and keep nothing: it is confined to their calls (confined.go).
	if !s.Escaping(slot("OUT")) || s.Escaping(slot("I")) || s.Escaping(slot("SUM")) {
		t.Errorf("escaping: OUT %v, I %v, SUM %v; want true, false, and false",
			s.Escaping(slot("OUT")), s.Escaping(slot("I")), s.Escaping(slot("SUM")))
	}

	i := slotNamed(t, outer, "I")
	if sum.confined[i][fill] != confinedRead || sum.confined[i][larger] != confinedRead || sum.givenWritten(i) {
		t.Errorf("I is confined to FILL as %d and to LARGER as %d, want read for both", sum.confined[i][fill], sum.confined[i][larger])
	}
}

// TestConflicts: places conflict by slot and bytes; a UNION's members by
// their offsets; through an address, with what an address can reach,
// and two members through one pointer only where their bytes overlap.
func TestConflicts(t *testing.T) {
	t.Parallel()

	prog := lower(t,
		"P: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE 1 U UNION, 2 L FIXED BINARY(31), 2 W(2) FIXED BINARY(15);",
		"    DECLARE (A, B, C) FIXED BINARY(31), Q POINTER;",
		"    DECLARE 1 NODE BASED(Q), 2 V FIXED BINARY(31), 2 NEXT POINTER;",
		"    Q = ADDR(C);",
		"    A = B + L + W(2);",
		"END P;")
	r := routineNamed(t, prog, "P")
	s := NewStorage(r, Summarize(prog.Program))

	u := slotNamed(t, r, "U")
	l := placeOf(ir.Mem{Slot: u}, 4)
	w1 := placeOf(ir.Mem{Slot: u}, 2)
	w2 := placeOf(ir.Mem{Slot: u, Offset: 2}, 2)
	a, b, c := whole(slotNamed(t, r, "A")), whole(slotNamed(t, r, "B")), whole(slotNamed(t, r, "C"))
	q := slotNamed(t, r, "Q")
	v := placeOf(ir.Mem{Slot: q, Deferred: true}, 4)
	next := placeOf(ir.Mem{Slot: q, Deferred: true, Offset: 4}, 4)

	for _, x := range []struct {
		what string
		a, b Place
		want bool
	}{
		{"a union's longword and its second word", l, w2, true},
		{"its two words", w1, w2, false},
		{"two variables", a, b, false},
		{"a based member and a variable whose address isn't taken", v, a, false},
		{"a based member and one whose is", v, c, true},
		{"two members through one pointer", v, next, false},
		{"a member and itself", v, v, true},
		{"constant data and anything", placeOf(ir.Mem{Datum: &ir.Datum{}}, 4), a, false},
	} {
		if got := s.Conflict(x.a, x.b); got != x.want {
			t.Errorf("%s: conflict %v, want %v", x.what, got, x.want)
		}
	}
}

// TestRaises: what can raise a condition, and what can't.
func TestRaises(t *testing.T) {
	t.Parallel()

	prog := lower(t,
		"P: PROCEDURE OPTIONS(MAIN);",
		"    DECLARE (A, B) FIXED BINARY(31), S CHARACTER(4), D FIXED DECIMAL(5,2);",
		"    A = B;",
		"    S = 'ABCD';",
		"    A = A + 1;",
		"    D = D * 2;",
		"END P;")
	r := routineNamed(t, prog, "P")
	s := NewStorage(r, Summarize(prog.Program))

	var raises []bool

	for _, b := range r.Blocks {
		for _, st := range b.Stmts {
			switch st.(type) {
			case *ir.Line, *ir.SetHandler:
				continue
			}

			if a, ok := st.(*ir.Assign); ok && a.To.Slot == r.OnTable {
				continue
			}

			raises = append(raises, s.StmtEffects(st).Raises)
		}
	}

	if len(raises) < 4 || raises[0] || raises[1] || !raises[2] || !raises[len(raises)-1] {
		t.Errorf("raises = %v; want false for A = B and the move, true for A + 1 and the packed product", raises)
	}
}

// TestAnalysesOnCorpus runs the analyses on every program of the corpus
// and the kernels: each routine's graph has its edges both ways and its
// loops' headers dominating their blocks, and the summary and every
// statement's effects are found without a fault.
func TestAnalysesOnCorpus(t *testing.T) {
	t.Parallel()

	files, err := filepath.Glob("../../../testdata/pli/*.pli")
	if err != nil {
		t.Fatal(err)
	}

	kernels, _ := filepath.Glob("../../../testdata/opt*/kernels/*.pli")
	files = append(files, kernels...)

	programs, routines, loops := 0, 0, 0

	for _, path := range files {
		prog, ok := lowerFile(t, path)
		if !ok {
			continue
		}

		programs++
		sum := Summarize(prog)

		for _, r := range prog.Routines {
			routines++
			g := NewGraph(r)
			s := NewStorage(r, sum)

			for _, b := range g.Order {
				for _, succ := range g.Succs(b) {
					if !slices.Contains(g.Preds(succ), b) {
						t.Errorf("%s: %s isn't a predecessor of %s", r.Name, b.Name, succ.Name)
					}
				}

				for _, st := range b.Stmts {
					s.StmtEffects(st)
				}

				s.TermEffects(b.End)
			}

			for _, l := range g.Loops {
				loops++

				for _, b := range l.Blocks {
					if !g.Dominates(l.Header, b) {
						t.Errorf("%s: loop %s's block %s isn't dominated by it", r.Name, l.Header.Name, b.Name)
					}
				}
			}
		}
	}

	if programs < 100 {
		t.Errorf("only %d programs", programs)
	}

	t.Logf("%d programs, %d routines, %d loops", programs, routines, loops)
}

// lowerFile lowers a PL/I file, false for one the compiler can't do alone
// (an %INCLUDE).
func lowerFile(t *testing.T, path string) (*ir.Program, bool) {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	var messages diag.List

	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	pre := prep.Process([]*source.File{{Spec: path, Lines: lines}}, prep.Options{}, &messages)
	prog := sema.Analyze(parse.Parse(pre.Tokens, &messages), &messages)

	if messages.Failed() {
		return nil, false
	}

	return ir.Lower(prog), true
}
