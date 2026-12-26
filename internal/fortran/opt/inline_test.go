package opt

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/fortran/codegen"
	"github.com/tucats/govax/internal/fortran/ir"
	"github.com/tucats/govax/internal/fortran/sema"
	"github.com/tucats/govax/internal/macgen"
)

// fixedLines makes fixed-form lines of statements: each indented to column
// 7, or with its label ("10:CONTINUE") in columns 1 to 5.
func fixedLines(lines []string) []string {
	full := make([]string, len(lines))

	for i, line := range lines {
		label, rest, found := strings.Cut(line, ":")
		if _, err := strconv.Atoi(label); found && err == nil {
			full[i] = strings.Repeat(" ", 5-len(label)) + label + " " + rest
		} else {
			full[i] = "      " + line
		}
	}

	return full
}

// expandedFile is a fixed-form file's routines, by name, as lowered and with
// the calls of its small procedures expanded in line: each checked.
func expandedFile(t *testing.T, lines ...string) map[string]*ir.Routine {
	t.Helper()

	routines, ok := lowered("TEST", fixedLines(lines))
	if !ok {
		t.Fatalf("the program doesn't compile:\n%s", strings.Join(lines, "\n"))
	}

	return inlined(t, routines)
}

// expandedFile90 is the same for a free-form file.
func expandedFile90(t *testing.T, lines ...string) map[string]*ir.Routine {
	t.Helper()

	var list []*ir.Routine

	// The routines in the order the file has them, which lowered90's map
	// loses: by their blocks, that is all Inline looks at, any order does.
	for _, r := range lowered90(t, lines...) {
		list = append(list, r)
	}

	return inlined(t, list)
}

// inlined runs Inline on a file's routines and checks each afterwards.
func inlined(t *testing.T, routines []*ir.Routine) map[string]*ir.Routine {
	t.Helper()

	Inline(routines)

	byName := map[string]*ir.Routine{}

	for _, r := range routines {
		if err := ir.Check(r); err != nil {
			t.Fatalf("after inline: %v", err)
		}

		byName[r.Name] = r
	}

	return byName
}

// expandedMacro is the MACRO of a fixed-form file compiled /OPTIMIZE: calls
// expanded, every pass run, the instruction passes too.
func expandedMacro(t *testing.T, lines ...string) string {
	t.Helper()

	routines, ok := lowered("TEST", fixedLines(lines))
	if !ok {
		t.Fatalf("the program doesn't compile:\n%s", strings.Join(lines, "\n"))
	}

	Optimize(routines, true)

	var w macgen.Writer

	codegen.Generate(&w, routines, nil, codegen.Options{Improve: Improve})

	return strings.Join(w.Lines(), "\n")
}

// whyNot is why calls of the routine named name, of a fixed-form file, aren't
// expanded: "" if they are.
func whyNot(t *testing.T, name string, lines ...string) string {
	t.Helper()

	routines, ok := lowered("TEST", fixedLines(lines))
	if !ok {
		t.Fatalf("the program doesn't compile:\n%s", strings.Join(lines, "\n"))
	}

	for _, r := range routines {
		if r.Name == name {
			return fits(r, &shape{written: map[*ir.Param]bool{}})
		}
	}

	t.Fatalf("no routine %s", name)

	return ""
}

// squares is a program whose calls are all expanded: a function of one
// argument called with a variable, an expression's value, an array element,
// and a constant; a subroutine with a DO loop; and one that changes a
// variable in a common block.
var squares = []string{
	"PROGRAM P",
	"INTEGER A(10), S",
	"COMMON /BLK/ KOUNT",
	"S = 0",
	"DO 10 I = 1, 4",
	"10:S = S + ISQ(I) + ISQ(I + 1) + ISQ(A(I)) + ISQ(7)",
	"CALL BUMP(S, A)",
	"CALL NOTE",
	"PRINT *, S, KOUNT",
	"END",
	"INTEGER FUNCTION ISQ(N)",
	"ISQ = N * N",
	"END",
	"SUBROUTINE BUMP(K, V)",
	"INTEGER K, V(3)",
	"DO 10 I = 1, 3",
	"10:K = K + V(I)",
	"END",
	"SUBROUTINE NOTE",
	"COMMON /BLK/ KOUNT",
	"KOUNT = KOUNT + 1",
	"END",
}

// calls are the routines a routine's code still calls, FTNRTL's left out.
func calls(r *ir.Routine) []string {
	var names []string

	for _, b := range r.Blocks {
		for _, st := range b.Stmts {
			if call, ok := st.(*ir.Call); ok && !strings.HasPrefix(call.Routine, "FTN$") {
				names = append(names, call.Routine)
			}
		}
	}

	return names
}

// TestInline checks what each kind of argument becomes when a call is
// expanded, and that the callee's variables, its loop, and its common block
// become the caller's.
func TestInline(t *testing.T) {
	p := expandedFile(t, squares...)["P"]

	if left := calls(p); len(left) != 0 {
		t.Errorf("still calls %v", left)
	}

	expect(t, p, []string{
		// A variable: the dummy is the variable. The value goes straight to
		// the temporary the call named.
		"assign $T1 = mul.L(I, I)",

		// An expression's value, in a temporary: the dummy is the temporary.
		"assign $T3 = add.L(I, 1)",
		"assign $T2 = mul.L($T3, $T3)",

		// An array element: its address computed once, as the call would.
		"assign $X3.A1 = addr(A-4[I])",
		"assign $T4 = mul.L(@($X3.A1), @($X3.A1))",

		// A constant: its value.
		"assign $T5 = mul.L(7, 7)",

		// BUMP's K is S and its V is A, and its I and its loop's count are new
		// cells of P's.
		"assign $X5.I = 1",
		"assign S = add.L(S, A-4[$X5.I])",
		"branch gt.L($X5.$C1, 0) X11 X12",

		// NOTE's KOUNT is P's.
		"assign KOUNT = add.L(KOUNT, 1)",
	}, []string{"assign $T1 = $T1"})

	// One cell for the common block's variable, and the address temporary
	// says where it points.
	common := 0

	for _, c := range p.Cells {
		if c.Common != nil {
			common++
		}

		if c.Name == "$X3.A1" && (c.Points == nil || c.Points.Cell == nil || c.Points.Cell.Name != "A" || c.Points.Index != nil) {
			t.Errorf("$X3.A1 points at %v", c.Points)
		}
	}

	if common != 1 {
		t.Errorf("%d cells in COMMON, want 1", common)
	}

	// The loop's record came too, so that it closes with AOBLEQ as BUMP's
	// own does: P's DO 10, BUMP's expanded, and BUMP's.
	if text := expandedMacro(t, squares...); strings.Count(text, "AOBLEQ") != 3 {
		t.Errorf("%d AOBLEQs, want 3, in:\n%s", strings.Count(text, "AOBLEQ"), text)
	}
}

// TestInlineRecords checks a record dummy's fields: of a variable, of an
// array's element (through its address), and of the caller's own record
// dummy passed on, one expansion inside another.
func TestInlineRecords(t *testing.T) {
	routines := expandedFile90(t,
		"module m",
		"  type pair",
		"    integer :: a, b",
		"  end type",
		"contains",
		"  integer function second(p)",
		"    type(pair) :: p",
		"    second = p%b",
		"  end function",
		"  integer function via(q)",
		"    type(pair) :: q",
		"    via = second(q)",
		"  end function",
		"  subroutine set(p, n)",
		"    type(pair) :: p",
		"    integer :: n",
		"    p%b = n",
		"  end subroutine",
		"  integer function sq(n)",
		"    integer :: n",
		"    sq = n * n",
		"  end function",
		"  integer function field(q)",
		"    type(pair) :: q",
		"    field = sq(q%b)",
		"  end function",
		"  integer function user(r, k, j)",
		"    type(pair) :: r(3), loc",
		"    integer :: k, j",
		"    call set(loc, 5)",
		"    call set(r(k), 6)",
		"    user = second(loc) + via(r(2)) + j",
		"  end function",
		"end module")

	user := routines["M.USER"]

	if left := calls(user); len(left) != 0 {
		t.Errorf("still calls %v", left)
	}

	expect(t, user, []string{
		"assign LOC+4 = 5",
		"assign $X2.A1 = addr(@R-8[mul.L(@K, 8)])",
		"assign @($X2.A1)+4 = 6",
		"assign $T1 = LOC+4",

		// VIA's Q is R(2), and SECOND's P is VIA's Q.
		"assign $T2 = @R+12",
	}, nil)

	// SECOND's value is assigned straight to VIA's own name.
	expect(t, routines["M.VIA"], []string{"assign VIA = @Q+4"}, nil)

	// A field of the caller's own record dummy is a place at a fixed
	// address too: SQ's N is Q's B.
	expect(t, routines["M.FIELD"], []string{"assign FIELD = mul.L(@(arg Q)+4, @(arg Q)+4)"}, nil)

	// The blocks of SECOND inside VIA inside USER say so, for the traceback.
	found := false

	for _, b := range user.Blocks {
		if in := b.Inline; in != nil && in.Routine == "M.SECOND" && in.Parent != nil {
			found = true

			if in.Parent.Routine != "M.VIA" || in.Parent.Parent != nil {
				t.Errorf("SECOND's expansion is inside %+v", in.Parent)
			}
		}
	}

	if !found {
		t.Error("no block of SECOND's inside another expansion")
	}
}

// TestInlineResult checks where a function's value goes: straight to a plain
// variable of the caller's, but through the callee's own cell when the
// callee could read the variable meanwhile.
func TestInlineResult(t *testing.T) {
	function := []string{
		"INTEGER FUNCTION ISQ(N)",
		"COMMON /BLK/ KOM",
		"ISQ = N * N",
		"ISQ = ISQ + KOM",
		"END",
	}

	for _, tc := range []struct {
		name   string
		caller []string
		has    string
	}{
		{"a variable", []string{"SUBROUTINE S(M)", "K = ISQ(M)", "M = K", "END"}, "assign K = mul.L(@M, @M)"},
		{"in COMMON", []string{"SUBROUTINE S(M)", "COMMON /BLK/ KOM", "KOM = ISQ(M)", "END"}, "assign $X1.ISQ = mul.L(@M, @M)"},
		{"an argument too", []string{"SUBROUTINE S(M)", "K = M", "K = ISQ(K)", "M = K", "END"}, "assign $X1.ISQ = mul.L(K, K)"},
		{"VOLATILE", []string{"SUBROUTINE S(M)", "VOLATILE K", "K = ISQ(M)", "M = K", "END"}, "assign $X1.ISQ = mul.L(@M, @M)"},
		{"sharing storage", []string{"SUBROUTINE S(M)", "EQUIVALENCE (K, L)", "L = M", "K = ISQ(L)", "M = K", "END"},
			"assign $X1.ISQ = mul.L(L, L)"},
		{"a dummy argument", []string{"SUBROUTINE S(M)", "M = ISQ(M)", "END"}, "assign $X1.ISQ = mul.L(@M, @M)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := expandedFile(t, append(tc.caller, function...)...)["S"]

			if left := calls(s); len(left) != 0 {
				t.Errorf("still calls %v", left)
			}

			expect(t, s, []string{tc.has}, nil)
		})
	}
}

// TestInlineResult90 checks two more places a function's value can't go
// early: a TARGET, which a pointer of the callee's module may point at, and
// a host's variable an internal procedure assigns, which the callee may be
// another internal procedure reading.
func TestInlineResult90(t *testing.T) {
	routines := expandedFile90(t,
		"module m",
		"contains",
		"  integer function sq(n)",
		"    integer :: n",
		"    sq = n * n",
		"  end function",
		"end module",
		"subroutine s(m1)",
		"  use m",
		"  integer, target :: k",
		"  integer :: m1, h",
		"  k = sq(m1)",
		"  h = 1",
		"  call inner",
		"  m1 = k + h",
		"contains",
		"  subroutine inner",
		"    h = sq(m1)",
		"  end subroutine",
		"end subroutine")

	expect(t, routines["S"], []string{"assign $X1.SQ = mul.L(@M1, @M1)", "assign K = $X1.SQ"}, nil)

	inner := routines["S.INNER"]
	if left := calls(inner); len(left) != 0 {
		t.Fatalf("INNER still calls %v", left)
	}

	expect(t, inner, nil, []string{"assign H = mul.L(@($A1), @($A1))"})

	for _, line := range strings.Split(codeText(inner), "\n") {
		if strings.HasPrefix(line, "assign H = ") && !strings.HasPrefix(line, "assign H = $X1.SQ") {
			t.Errorf("H is assigned early: %s", line)
		}
	}
}

// TestInlineRefused checks each reason a routine's calls stay calls.
func TestInlineRefused(t *testing.T) {
	large := []string{"SUBROUTINE S(K)"}
	for i := 0; i < inlineSize; i++ {
		large = append(large, "K = K + "+strconv.Itoa(i+1))
	}

	for _, tc := range []struct {
		name string
		why  string
		body []string
	}{
		{"small", "", []string{"SUBROUTINE S(K)", "N = K + 1", "K = N", "END"}},
		{"just small enough", "", append(large[:len(large)-1:len(large)-1], "END")},
		{"large", "too large", append(large, "END")},
		{"ENTRY", "ENTRY statements", []string{"SUBROUTINE S(K)", "K = 1", "RETURN", "ENTRY T(K)", "K = 2", "END"}},
		{"alternate return", "a RETURN with a value of another type, or an alternate return",
			[]string{"SUBROUTINE S(K, *)", "IF (K .GT. 0) RETURN 1", "END"}},
		{"AUTOMATIC", "AUTOMATIC variables", []string{"SUBROUTINE S(K)", "AUTOMATIC N", "N = K", "K = N + 1", "END"}},
		{"SAVE", "saved or initialized variables", []string{"SUBROUTINE S(K)", "SAVE", "N = K", "K = N + 1", "END"}},
		{"SAVE of one", "the variable N", []string{"SUBROUTINE S(K)", "SAVE N", "N = K", "K = N + 1", "END"}},
		{"DATA", "saved or initialized variables", []string{"SUBROUTINE S(K)", "DATA N /3/", "K = N", "END"}},
		{"kept from the last call", "the variable N, used before it is assigned",
			[]string{"SUBROUTINE S(K)", "N = N + 1", "K = N", "END"}},
		{"assigned on one path", "the variable N, used before it is assigned",
			[]string{"SUBROUTINE S(K)", "IF (K .GT. 0) N = 1", "K = N", "END"}},
		{"assigned on the other path", "the variable N, used before it is assigned",
			[]string{"SUBROUTINE S(K)", "IF (K .GT. 0) GO TO 10", "N = 1", "10:K = N", "END"}},
		{"assigned on one branch, another variable on the other", "the variable N, used before it is assigned",
			[]string{"SUBROUTINE S(K)", "M = 0", "IF (K .GT. 0) THEN", "M = 2", "ELSE", "N = 1", "END IF", "K = N + M", "END"}},
		{"the branches the other way round", "the variable N, used before it is assigned",
			[]string{"SUBROUTINE S(K)", "M = 0", "IF (K .GT. 0) THEN", "N = 1", "ELSE", "M = 2", "END IF", "K = N + M", "END"}},
		{"assigned on both paths", "", []string{"SUBROUTINE S(K)", "IF (K .GT. 0) THEN", "N = 1", "ELSE", "N = 2", "END IF", "K = N", "END"}},
		{"an array filled in pieces", "the variable A, used before it is assigned",
			[]string{"SUBROUTINE S(K)", "INTEGER A(2)", "A(1) = K", "K = A(1)", "END"}},
		{"its address given away first", "the variable N, used before it is assigned",
			[]string{"SUBROUTINE S(K)", "CALL OTHER(N)", "N = 1", "K = N", "END"}},
		{"EQUIVALENCE", "variables sharing storage",
			[]string{"SUBROUTINE S(K)", "EQUIVALENCE (N, M)", "N = K", "K = M", "END"}},
		{"VOLATILE dummy", "the dummy argument K", []string{"SUBROUTINE S(K)", "VOLATILE K", "K = 1", "END"}},
		{"CHARACTER dummy", "a dummy argument with a descriptor, C",
			[]string{"SUBROUTINE S(C, K)", "CHARACTER*(*) C", "K = ICHAR(C(1:1))", "END"}},
		{"adjustable array", "the cell $B1", []string{"SUBROUTINE S(A, N)", "INTEGER A(N)", "A(1) = 0", "END"}},
		{"I/O", "a descriptor or an I/O block, $IO1", []string{"SUBROUTINE S(K)", "PRINT *, K", "END"}},
		{"dummy procedure", "a call through a dummy procedure, of an internal procedure, or of itself",
			[]string{"SUBROUTINE S(F, K)", "EXTERNAL F", "CALL F(K)", "END"}},
		{"assigned GO TO", "an expression of its own frame, a label, or R0",
			[]string{"SUBROUTINE S(K)", "ASSIGN 10 TO L", "GO TO L", "10:K = 1", "END"}},
		{"main program", "not a procedure with code", []string{"PROGRAM S", "K = 1", "END"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if why := whyNot(t, "S", tc.body...); why != tc.why {
				t.Errorf("%q, want %q", why, tc.why)
			}
		})
	}
}

// TestInlineCallKept checks the calls that stay calls though the routine
// called could be expanded: the arguments aren't its dummies one for one, or
// the caller takes its value as another type. The compiler itself refuses
// most such calls of a routine in the same file, so the test makes them from
// a right one, as lowered.
func TestInlineCallKept(t *testing.T) {
	for _, tc := range []struct {
		name   string
		caller []string
		change func(call *ir.Call)
		kept   bool
	}{
		{"as declared", []string{"SUBROUTINE S(M)", "M = ISQ(M)", "END"}, nil, false},
		{"by value", []string{"SUBROUTINE S(M)", "M = ISQ(%VAL(M))", "END"}, nil, true},
		{"a handler in the file", []string{"SUBROUTINE S(M)", "EXTERNAL H", "CALL LIB$ESTABLISH(H)", "M = ISQ(M)", "END"}, nil, true},
		{"too many arguments", []string{"SUBROUTINE S(M)", "M = ISQ(M)", "END"},
			func(call *ir.Call) { call.Args = append(call.Args, call.Args[0]) }, true},
		{"too few", []string{"SUBROUTINE S(M)", "M = ISQ(M)", "END"},
			func(call *ir.Call) { call.Args = nil }, true},
		{"as another type", []string{"SUBROUTINE S(M)", "M = ISQ(M)", "END"},
			func(call *ir.Call) { call.Result = &ir.Mem{Param: call.Result.Param, T: ir.Word} }, true},
		{"other checks", []string{"SUBROUTINE S(M)", "M = ISQ(M)", "END"}, nil, true},
		{"through a dummy procedure", []string{"SUBROUTINE S(M)", "M = ISQ(M)", "END"},
			func(call *ir.Call) { call.Through = call.Args[0].Ref }, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			routines, ok := lowered("TEST", fixedLines(append(tc.caller, "INTEGER FUNCTION ISQ(N)", "ISQ = N * N", "END")))
			if !ok {
				t.Fatal("the program doesn't compile")
			}

			// /CHECK=OVERFLOW for the caller alone.
			if tc.name == "other checks" {
				routines[0].Checks.Overflow = true
			}

			if tc.change != nil {
				for _, r := range routines {
					for _, b := range r.Blocks {
						for _, st := range b.Stmts {
							if call, ok := st.(*ir.Call); ok && call.Routine == "ISQ" {
								tc.change(call)
							}
						}
					}
				}
			}

			// A call changed so is no longer right to the checker; Inline
			// alone is what is asked.
			Inline(routines)

			for _, r := range routines {
				if r.Name != "S" {
					continue
				}

				if kept := slices.Contains(calls(r), "ISQ"); kept != tc.kept {
					t.Errorf("the call kept: %v, want %v, in:\n%s", kept, tc.kept, codeText(r))
				}
			}
		})
	}
}

// TestInlineCommon checks that a common block is one block to the caller
// however many routines' records of it the expansions bring: each unit has
// its own (sema.CommonBlock), and the optimizer tells blocks apart by them.
// Here P has none of its own, SETK stores 5 in the block's second longword
// and GETK reads it back as an array's element; were the two expansions'
// cells in different blocks, the passes would not know M is 5.
func TestInlineCommon(t *testing.T) {
	routines, ok := lowered("TEST", fixedLines([]string{
		"SUBROUTINE P(M)",
		"CALL SETK",
		"CALL GETK(M)",
		"END",
		"SUBROUTINE SETK",
		"COMMON /BLK/ K1, K2",
		"K2 = 5",
		"END",
		"SUBROUTINE GETK(M)",
		"INTEGER J(2)",
		"COMMON /BLK/ J",
		"M = J(2)",
		"END",
	}))
	if !ok {
		t.Fatal("the program doesn't compile")
	}

	p := inlined(t, routines)["P"]

	blocks := map[*sema.CommonBlock]bool{}

	for _, c := range p.Cells {
		if c.Common != nil {
			blocks[c.Common] = true
		}
	}

	if len(blocks) != 1 {
		t.Errorf("P's cells are in %d records of the block, want 1", len(blocks))
	}

	run([]*ir.Routine{p}, beforeRegisters())
	expect(t, p, []string{"assign @M = 5"}, nil)

	// And a cell of the caller's stands for the callee's only if it is the
	// same bytes, all of them: SETJ's array J is both of P's variables, and
	// a store to J(I) may be a store to K2, which is then not known to be 5.
	routines, ok = lowered("TEST", fixedLines([]string{
		"SUBROUTINE P(M, I)",
		"COMMON /BLK/ K1, K2",
		"K2 = 5",
		"CALL SETJ(I)",
		"M = K2",
		"END",
		"SUBROUTINE SETJ(I)",
		"INTEGER J(2)",
		"COMMON /BLK/ J",
		"J(I) = 9",
		"END",
	}))
	if !ok {
		t.Fatal("the program doesn't compile")
	}

	p = inlined(t, routines)["P"]

	if left := calls(p); len(left) != 0 {
		t.Errorf("still calls %v", left)
	}

	run([]*ir.Routine{p}, beforeRegisters())
	expect(t, p, []string{"assign @M = K2"}, []string{"assign @M = 5"})
}

// TestInlineVolatile checks that the caller's VOLATILE variable is still
// VOLATILE where the callee's statements name it as their dummy: both stores
// stay.
func TestInlineVolatile(t *testing.T) {
	s := expandedFile(t,
		"SUBROUTINE S",
		"VOLATILE K",
		"CALL SETV(K)",
		"END",
		"SUBROUTINE SETV(N)",
		"N = 1",
		"N = 2",
		"END")["S"]

	run([]*ir.Routine{s}, beforeRegisters())
	expect(t, s, []string{"assign K{volatile} = 1", "assign K{volatile} = 2"}, nil)
}

// TestInlinePointer checks an argument reached through an address the
// program computes, a pointer's target: the address is taken once, and the
// callee's statements go through it.
func TestInlinePointer(t *testing.T) {
	s := expandedFile90(t,
		"module m",
		"contains",
		"  integer function sq(n)",
		"    integer :: n",
		"    sq = n * n",
		"  end function",
		"end module",
		"subroutine s(k, ip)",
		"  use m",
		"  integer :: k",
		"  integer, pointer :: ip",
		"  k = sq(ip)",
		"end subroutine")["S"]

	if left := calls(s); len(left) != 0 {
		t.Fatalf("still calls %v", left)
	}

	found := false

	for _, line := range strings.Split(codeText(s), "\n") {
		if strings.HasPrefix(line, "assign $X1.A1 = addr(") {
			found = true
		}
	}

	if !found {
		t.Errorf("no address taken in:\n%s", codeText(s))
	}

	// The place is still known as a pointer's target, of the pointer's type.
	expect(t, s, []string{"assign $X1.SQ = mul.L(@($X1.A1){=>INTEGER}, @($X1.A1){=>INTEGER})"}, nil)
}

// TestInlineTemporaries checks that a callee's temporary of lowering's is
// one of the caller's by name, $Tn, which the pass that gives each of a
// temporary's uses its own cell goes by (webs.go).
func TestInlineTemporaries(t *testing.T) {
	s := expandedFile(t,
		"SUBROUTINE S(M)",
		"CALL C(M + 1)",
		"CALL C(M + 2)",
		"END",
		"SUBROUTINE C(N)",
		"CALL OTHER(N * 2)",
		"END")["S"]

	expect(t, s, []string{
		"assign $T2 = mul.L($T1, 2)",
		"call OTHER(ref $T2)",
		"assign $T3 = mul.L($T1, 2)",
		"call OTHER(ref $T3)",
	}, nil)
}

// TestInlineGrowth checks that a caller stops growing: of many calls of a
// routine near the size limit, the first are expanded and the rest stay.
func TestInlineGrowth(t *testing.T) {
	program := []string{"SUBROUTINE S(K)"}
	for i := 0; i < 20; i++ {
		program = append(program, "CALL BIG(K)")
	}

	program = append(program, "END", "SUBROUTINE BIG(K)")
	for i := 0; i < inlineSize-8; i++ {
		program = append(program, "K = K + "+strconv.Itoa(i+1))
	}

	s := expandedFile(t, append(program, "END")...)["S"]

	if left := len(calls(s)); left == 0 || left == 20 {
		t.Errorf("%d of 20 calls stayed calls, want some", left)
	}

	size := 0
	for _, b := range s.Blocks {
		size += len(b.Stmts) + 1
	}

	// It began at 21 statements and a block.
	if size > 22+inlineGrowth+2*20 {
		t.Errorf("S is %d statements and blocks, having grown by more than %d", size, inlineGrowth)
	}
}

// TestInlineKeepsOrder checks that an argument's address is the one the
// call would have passed, though the callee changes what the subscript was
// computed from: A(J)'s address is taken before BUMP's code runs.
func TestInlineKeepsOrder(t *testing.T) {
	s := expandedFile(t,
		"SUBROUTINE S(A, J)",
		"INTEGER A(10)",
		"CALL BUMP(A(J), J)",
		"END",
		"SUBROUTINE BUMP(K, J)",
		"J = J + 1",
		"K = J",
		"END")["S"]

	expect(t, s, []string{
		"assign $X1.A1 = addr(@A-4[@J])",
		"assign @J = add.L(@J, 1)",
		"assign @($X1.A1) = @J",
	}, nil)
}

// TestInlineConstantWritten checks a dummy the callee stores through when
// the caller passes a constant: the store goes through the constant's
// address, as the call's would (a wrong program, wrong the same way), not to
// a constant named as a destination.
func TestInlineConstantWritten(t *testing.T) {
	s := expandedFile(t,
		"SUBROUTINE S",
		"CALL SET(3)",
		"END",
		"SUBROUTINE SET(K)",
		"K = K + 1",
		"END")["S"]

	expect(t, s, []string{
		"assign $X1.A1 = addr($K1)",
		"assign @($X1.A1) = add.L(@($X1.A1), 1)",
	}, nil)
}

// TestInlineMarks checks the comments that bracket code expanded in line in
// the MACRO file, one expansion inside another.
func TestInlineMarks(t *testing.T) {
	program := []string{
		"SUBROUTINE OUTER(N)",
		"CALL MIDDLE(N)",
		"END",
		"SUBROUTINE MIDDLE(N)",
		"N = N + 1",
		"CALL INNER(N)",
		"END",
		"SUBROUTINE INNER(N)",
		"N = N * 2",
		"END",
	}

	text := expandedMacro(t, program...)
	outer := text[strings.Index(text, ".ENTRY\tOUTER"):strings.Index(text, ".ENTRY\tMIDDLE")]

	var marks []string

	for _, line := range strings.Split(outer, "\n") {
		if strings.HasPrefix(line, "; TBT$ INLINE") {
			marks = append(marks, line)
		}
	}

	want := []string{"; TBT$ INLINE MIDDLE 0", "; TBT$ INLINE INNER 0", "; TBT$ INLINE END", "; TBT$ INLINE END"}
	if !slices.Equal(marks, want) {
		t.Errorf("the marks are %q, want %q, in:\n%s", marks, want, outer)
	}

	if strings.Contains(outer, "CALLS") {
		t.Errorf("OUTER still calls:\n%s", outer)
	}

}

// TestInlineRecordInPlace checks that a function's record value is built
// where it is assigned though the function's call is expanded: Results runs
// before the expansion (BeforeInline), has the call pass the variable's
// address, and the function's statements then store into the variable. Run
// only afterwards, as it once was, it finds no call, and the value is built
// in a temporary and copied, once for each expansion.
func TestInlineRecordInPlace(t *testing.T) {
	var routines []*ir.Routine

	for _, r := range lowered90(t,
		"module m",
		"  type big",
		"    integer :: n(24)",
		"  end type",
		"contains",
		"  function inner(k) result(v)",
		"    integer :: k",
		"    type(big) :: v",
		"    v%n(1) = k",
		"    v%n(24) = k + 1",
		"  end function",
		"  function outer(k) result(v)",
		"    integer :: k",
		"    type(big) :: v",
		"    v = inner(k)",
		"  end function",
		"  subroutine s(d, k)",
		"    type(big) :: d",
		"    integer :: k",
		"    d = outer(k)",
		"  end subroutine",
		"end module") {
		routines = append(routines, r)
	}

	Optimize(routines, true)

	for _, r := range routines {
		if r.Name != "M.S" {
			continue
		}

		if left := calls(r); len(left) != 0 {
			t.Errorf("still calls %v", left)
		}

		for _, b := range r.Blocks {
			for _, st := range b.Stmts {
				if _, moves := st.(*ir.CharMove); moves {
					t.Errorf("a record is copied: %s, in:\n%s", ir.StmtText(st), codeText(r))
				}
			}
		}
	}
}

// TestInlineNotForDebugger checks that Optimize expands nothing when told
// the file is compiled with /DEBUG's symbols.
func TestInlineNotForDebugger(t *testing.T) {
	routines, ok := lowered("TEST", fixedLines(squares))
	if !ok {
		t.Fatal("the program doesn't compile")
	}

	Optimize(routines, false)

	for _, r := range routines {
		for _, b := range r.Blocks {
			if b.Inline != nil {
				t.Fatalf("%s has code expanded in line", r.Name)
			}
		}
	}
}

// TestInlineOnCorpus expands the calls in every file to hand and runs every
// pass on what comes of it, each routine checked after each: no block is
// left that can't run, and some calls were expanded.
func TestInlineOnCorpus(t *testing.T) {
	expansions := 0

	for _, routines := range corpusFiles(t) {
		Optimize(routines, true)

		for _, r := range routines {
			g := NewGraph(r)

			for _, b := range r.Blocks {
				if !g.Reachable(b) {
					t.Errorf("%s: %s can't run", r.Name, b.Name)
				}

				if b.Inline != nil && strings.HasSuffix(b.Note, "expanded in line") {
					expansions++
				}
			}
		}
	}

	t.Logf("%d calls expanded", expansions)

	if expansions < 100 {
		t.Errorf("only %d calls expanded", expansions)
	}
}
