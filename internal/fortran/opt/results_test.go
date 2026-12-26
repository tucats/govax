package opt

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/fortran/codegen"
	"github.com/tucats/govax/internal/fortran/diag"
	"github.com/tucats/govax/internal/fortran/ir"
	"github.com/tucats/govax/internal/fortran/lex"
	"github.com/tucats/govax/internal/fortran/parse"
	"github.com/tucats/govax/internal/fortran/sema"
	"github.com/tucats/govax/internal/fortran/source"
	"github.com/tucats/govax/internal/macgen"
)

// lowered90 lowers a free-form Fortran 90 file's routines, by name. Derived
// types and modules need Fortran 90's reading of the source, which the
// package's other helpers (lowered, routineOf) don't ask for.
func lowered90(t *testing.T, lines ...string) map[string]*ir.Routine {
	t.Helper()

	var messages diag.List

	program := source.Read(source.Form{F90: true}, &source.File{Spec: "TEST.F90", Lines: lines, Free: true}, definitions{}, &messages)
	tree := parse.Parse(lex.Lex(program.Statements, &messages), &messages)
	prog := sema.Analyze(tree, "T$MAIN", sema.Options{F90: true}, &messages)

	for _, m := range messages.Messages() {
		t.Error(m)
	}

	if messages.Failed() {
		t.FailNow()
	}

	routines := map[string]*ir.Routine{}
	for _, r := range ir.Lower(prog) {
		routines[r.Name] = r
	}

	return routines
}

// macro90 is the MACRO of a free-form file's routines, every pass run on
// each.
func macro90(t *testing.T, lines ...string) string {
	t.Helper()

	var messages diag.List

	program := source.Read(source.Form{F90: true}, &source.File{Spec: "TEST.F90", Lines: lines, Free: true}, definitions{}, &messages)
	tree := parse.Parse(lex.Lex(program.Statements, &messages), &messages)
	prog := sema.Analyze(tree, "T$MAIN", sema.Options{F90: true}, &messages)

	for _, m := range messages.Messages() {
		t.Error(m)
	}

	if messages.Failed() {
		t.FailNow()
	}

	routines := ir.Lower(prog)
	run(routines, Passes)

	var w macgen.Writer

	codegen.Generate(&w, routines, nil, codegen.Options{Improve: Improve})

	return strings.Join(w.Lines(), "\n")
}

// resultsModule is a module with a function F of a derived type, a
// COMPLEX*16 function ZF, and a function S whose body is the statements
// given: its variables are a local A, an array C, a dummy argument D, a
// TARGET G, a VOLATILE V, its own value S, a module variable B, and a local
// H that an internal procedure reaches.
func resultsModule(statements ...string) []string {
	lines := []string{
		"module m",
		"  type p",
		"    integer :: n(5)",
		"  end type",
		"  type(p) :: b",
		"contains",
		"  function f(q)",
		"    type(p) :: f, q",
		"    f = q",
		"  end function",
		"  function zf(x)",
		"    complex(8) :: zf",
		"    real(8) :: x",
		"    zf = cmplx(x, x, 8)",
		"  end function",
		"  function s(d, i)",
		"    type(p) :: a, c(4), d, s, h",
		"    type(p), target :: g",
		"    type(p), volatile :: v",
		"    integer :: i, k",
		"    complex(8) :: z",
		"    real(8) :: x",
		"    k = 2",
		"    x = 1",
	}

	for _, st := range statements {
		lines = append(lines, "    "+st)
	}

	return append(lines,
		"    call touch",
		"  contains",
		"    subroutine touch",
		"      h%n(1) = 1",
		"    end subroutine",
		"  end function",
		"end module")
}

// TestResults checks which calls of a function build its value where it is
// assigned, and which keep the temporary and the copy.
func TestResults(t *testing.T) {
	cases := []struct {
		statement string
		has       string // a line the routine has after the pass
		copied    bool   // whether a copy from a temporary is still there
	}{
		// A local variable, a dummy argument, and the routine's own value.
		{"a = f(d)", "call M.F(ref A, ref @D)", false},
		{"d = f(a)", "call M.F(ref @D, ref A)", false},
		{"s = f(a)", "call M.F(ref @S, ref A)", false},

		// An element, its subscript a local no call can change.
		{"c(k) = f(a)", "call M.F(ref C-20[mul.L(K, 20)], ref A)", false},

		// A COMPLEX*16 value, which is loaded and stored, not moved as bytes.
		{"z = zf(x)", "call M.ZF(ref Z, ref X)", false},

		// A function's value given to a function: the inner one's goes in a
		// temporary, the outer one's in the variable.
		{"a = f(f(d))", "call M.F(ref A, ref $T2)", false},

		// The variable is the function's own argument, or a part of one.
		{"a = f(a)", "call M.F(ref $T1, ref A)", true},
		{"c(k) = f(c(1))", "call M.F(ref $T1, ref C)", true},

		// The function could reach the variable by another road: a module's
		// variable, a TARGET, one an internal procedure reaches.
		{"b = f(a)", "call M.F(ref $T1, ref A)", true},
		{"g = f(a)", "call M.F(ref $T1, ref A)", true},
		{"h = f(a)", "call M.F(ref $T1, ref A)", true},

		// VOLATILE: nothing about it changes.
		{"v = f(a)", "call M.F(ref $T1, ref A)", true},

		// The subscript is a dummy argument, which the call might change:
		// the element is found after the call, as it was.
		{"c(i) = f(a)", "call M.F(ref $T1, ref A)", true},
	}

	for _, c := range cases {
		r := lowered90(t, resultsModule(c.statement)...)["M.S"]
		run([]*ir.Routine{r}, []Pass{{"results", Results}})

		text := codeText(r)

		if !strings.Contains(text+"\n", c.has+"\n") {
			t.Errorf("%s: no %q in:\n%s", c.statement, c.has, text)
		}

		if copied := strings.Contains(text, "= $T1("); copied != c.copied {
			t.Errorf("%s: a copy from the temporary: %v, want %v:\n%s", c.statement, copied, c.copied, text)
		}
	}
}

// TestResultsRecursive checks that a RECURSIVE unit's static variable keeps
// its temporary, since the function may call the unit again and name the
// variable, and that a variable in its frame doesn't.
func TestResultsRecursive(t *testing.T) {
	r := lowered90(t,
		"module m",
		"  type p",
		"    integer :: n(5)",
		"  end type",
		"contains",
		"  recursive function f(q) result(r)",
		"    type(p) :: r, q",
		"    type(p) :: mine",
		"    type(p), save :: kept",
		"    mine = f(q)",
		"    kept = f(q)",
		"    r = mine",
		"  end function",
		"end module")["M.F"]
	run([]*ir.Routine{r}, []Pass{{"results", Results}})

	text := codeText(r)

	for _, want := range []string{"call local M.F(ref MINE, ref @Q)", "move KEPT(20) = $T1(20)"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in:\n%s", want, text)
		}
	}
}

// TestResultsCode checks the instructions: the variable's address pushed as
// the hidden argument, and no MOVC3 after the call.
func TestResultsCode(t *testing.T) {
	text := macro90(t, resultsModule("a = f(d)")...)
	s := text[strings.Index(text, ".ENTRY\tM.S"):]

	if !strings.Contains(s, "PUSHAB\tM.S.A\n\tCALLS\t#2,G^M.F\n") || strings.Contains(s, "MOVC3") {
		t.Errorf("F's value isn't built in A:\n%s", s)
	}
}

// TestElementStoreKillsNothing checks that a store to an element a subscript
// chooses isn't taken to overwrite the whole of the record or array it is in.
// Its place is "somewhere in Q", all of Q's bytes, and liveness once read that
// as "Q is overwritten here", so that the store to Q%A before the loop had
// nothing to read it and was taken out: H%A came out 0.
func TestElementStoreKillsNothing(t *testing.T) {
	p := lowered90(t,
		"program p",
		"  type t",
		"    integer :: a, m(3)",
		"  end type",
		"  type(t) :: q, h",
		"  integer :: i",
		"  q%a = 7",
		"  do i = 1, 3",
		"    q%m(i) = i",
		"  end do",
		"  h = q",
		"  print *, h%a, h%m(2)",
		"end")["P"]

	run([]*ir.Routine{p}, beforeRegisters())
	expect(t, p, []string{"assign Q = 7", "assign Q[I] = I"}, nil)
}

// TestSubstringStoreKillsNothing is the same for a substring of a length
// known only when the program runs: C(1:N) = ... has all of C for its place,
// and stores N characters of it. The character stored before it stays.
func TestSubstringStoreKillsNothing(t *testing.T) {
	s := improved(t, "S",
		"SUBROUTINE S(N)",
		"CHARACTER*10 C, D",
		"C(9:9) = 'Z'",
		"C(1:N) = 'ABCDEFGHIJ'",
		"D = C",
		"CALL OUT(D)",
		"END")

	found := false

	for _, line := range strings.Split(codeText(s), "\n") {
		found = found || strings.HasPrefix(line, "assign C+8 = ")
	}

	if !found {
		t.Errorf("the store to C(9:9) is gone:\n%s", codeText(s))
	}
}
