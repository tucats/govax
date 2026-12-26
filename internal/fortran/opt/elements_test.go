package opt

import (
	"slices"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/fortran/ir"
	"github.com/tucats/govax/internal/fortran/sema"
)

// heldElements are the elements a routine's loops hold in temporaries, as
// the dump writes them, in order: each is the place a statement stores an
// element's temporary back into.
func heldElements(r *ir.Routine) []string {
	var list []string

	for _, b := range r.Blocks {
		for _, st := range b.Stmts {
			a, ok := st.(*ir.Assign)
			if !ok || isElementTemporary(a.Dst) {
				continue
			}

			if l, ok := a.Src.(*ir.Load); ok && isElementTemporary(l.Mem) {
				list = append(list, ir.MemText(a.Dst))
			}
		}
	}

	slices.Sort(list)

	return slices.Compact(list)
}

// elementLoop puts the statements in a subroutine with arrays of each kind
// the pass knows, and subscripts no earlier pass can know: J and K are locals
// set from COMMON.
//
//	L, M      local INTEGER arrays, whose addresses go nowhere
//	T         a local INTEGER array a routine was given the address of
//	W         a local INTEGER array of two dimensions
//	D, E      dummy arguments, INTEGER and REAL
//	CA        an INTEGER array in COMMON
//	X, Q, QQ  local REAL, REAL*8, and REAL*16 arrays
//	H, B, Z   local INTEGER*2, LOGICAL*1, and COMPLEX arrays
//	V         a local VOLATILE array
func elementLoop(lines ...string) []string {
	all := []string{
		"SUBROUTINE S(D, N, E)",
		"INTEGER N, I, J, K, L(10), M(10), T(10), W(10,10)",
		"INTEGER D(10), CA(10), IV(3), V(10)",
		"INTEGER*2 H(10)",
		"LOGICAL*1 B(10)",
		"REAL X(10), E(10), Y",
		"DOUBLE PRECISION Q(10)",
		"REAL*16 QQ(4)",
		"COMPLEX Z(5)",
		"COMMON /C/ IV, CA",
		"VOLATILE V",
		"CALL FILL(T)",
		"J = IV(1)",
		"K = IV(2)",
		"Y = IV(3)",
	}

	return append(append(all, lines...), "END")
}

// TestElementsHeld checks which elements a loop holds, by the rules at the
// top of elements.go. Each case is a loop's statements and the elements
// held, as the dump writes them.
func TestElementsHeld(t *testing.T) {
	cases := []struct {
		name  string
		lines []string
		want  []string
	}{
		// What is held.
		{"a local array's element", []string{"DO 10 I = 1, N", "L(J) = L(J) + D(I)", "10:CONTINUE"}, []string{"L-4[J]"}},
		{"a constant subscript", []string{"DO 10 I = 1, N", "L(3) = L(3) + D(I)", "10:CONTINUE"}, []string{"L+8"}},
		{"two dimensions", []string{"DO 10 I = 1, N", "W(J,K) = W(J,K) + D(I)", "10:CONTINUE"}, []string{"W-44[add.L(J, mul.L(K, 10))]"}},
		{"a dummy argument's element", []string{"DO 10 I = 1, N", "D(J) = D(J) + L(I)", "10:CONTINUE"}, []string{"@D-4[J]"}},
		{"an element in COMMON", []string{"DO 10 I = 1, N", "CA(J) = CA(J) + L(I)", "10:CONTINUE"}, []string{"CA-4[J]"}},
		{"a REAL element", []string{"DO 10 I = 1, N", "X(J) = X(J) + E(I)", "10:CONTINUE"}, []string{"X-4[J]"}},
		{"a REAL*8 element", []string{"DO 10 I = 1, N", "Q(J) = Q(J) + E(I)", "10:CONTINUE"}, []string{"Q-8[J]"}},
		{"an INTEGER*2 element", []string{"DO 10 I = 1, N", "H(J) = H(J) + I", "10:CONTINUE"}, []string{"H-2[J]"}},
		{"a LOGICAL*1 element", []string{"DO 10 I = 1, N", "B(J) = B(J) .NEQV. (D(I) .GT. 0)", "10:CONTINUE"}, []string{"B-1[J]"}},
		{"only stored, an integer", []string{"DO 10 I = 1, N", "L(J) = D(I)", "10:CONTINUE"}, []string{"L-4[J]"}},
		{"two arrays", []string{"DO 10 I = 1, N", "L(J) = L(J) + D(I)", "M(K) = M(K) + L(J)", "10:CONTINUE"}, []string{"L-4[J]", "M-4[K]"}},
		{"a GO TO loop", []string{"I = 0", "10:I = I + 1", "L(J) = L(J) + D(I)", "IF (I .LT. N) GO TO 10"}, []string{"L-4[J]"}},
		{"a test of the element",
			[]string{"DO 10 I = 1, N", "IF (D(I) .GT. L(J)) L(J) = D(I)", "10:CONTINUE"}, []string{"L-4[J]"}},

		// Another element of the same array may be the same element.
		{"another element, by a variable", []string{"DO 10 I = 1, N", "L(J) = L(J) + L(K)", "10:CONTINUE"}, nil},
		{"another element, by the loop's variable", []string{"DO 10 I = 1, N", "L(J) = L(J) + L(I)", "10:CONTINUE"}, nil},
		{"another element, by a constant", []string{"DO 10 I = 1, N", "L(J) = L(J) + L(1)", "10:CONTINUE"}, nil},
		{"two constant subscripts",
			[]string{"DO 10 I = 1, N", "L(1) = L(1) + D(I)", "L(2) = L(2) + L(1)", "10:CONTINUE"}, []string{"L", "L+4"}},
		{"subscripts a constant apart",
			[]string{"DO 10 I = 1, N", "L(J) = L(J) + D(I)", "L(J+1) = L(J+1) + L(J)", "10:CONTINUE"}, []string{"L-4[J]", "L[J]"}},
		{"a COMPLEX element's halves",
			[]string{"DO 10 I = 1, N", "Z(J) = Z(J) + Z(J)", "10:CONTINUE"}, []string{"Z-4[mul.L(J, 2)]", "Z-8[mul.L(J, 2)]"}},

		// The subscript must not change.
		{"the subscript stepped", []string{"DO 10 I = 1, N", "L(J) = L(J) + D(I)", "J = J + 1", "10:CONTINUE"}, nil},
		{"the subscript the loop's variable", []string{"DO 10 I = 1, N", "L(I) = L(I) + D(I)", "10:CONTINUE"}, nil},
		{"the subscript in COMMON, and a call",
			[]string{"DO 10 I = 1, N", "L(IV(1)) = L(IV(1)) + D(I)", "CALL NEXT", "10:CONTINUE"}, nil},
		{"the subscript an element the loop stores",
			[]string{"DO 10 I = 1, N", "L(M(1)) = L(M(1)) + D(I)", "M(1) = I", "10:CONTINUE"}, []string{"M"}},

		// Calls.
		{"a local array through a call", []string{"DO 10 I = 1, N", "L(J) = L(J) + D(I)", "CALL NEXT", "10:CONTINUE"}, []string{"L-4[J]"}},
		{"an array a routine has the address of, and a call",
			[]string{"DO 10 I = 1, N", "T(J) = T(J) + I", "CALL NEXT", "10:CONTINUE"}, nil},
		{"an array a routine has the address of, and no call",
			[]string{"DO 10 I = 1, N", "T(J) = T(J) + I", "10:CONTINUE"}, []string{"T-4[J]"}},
		{"COMMON and a call", []string{"DO 10 I = 1, N", "CA(J) = CA(J) + I", "CALL NEXT", "10:CONTINUE"}, nil},
		{"a dummy argument and a call", []string{"DO 10 I = 1, N", "D(J) = D(J) + I", "CALL NEXT", "10:CONTINUE"}, nil},
		{"the element passed", []string{"DO 10 I = 1, N", "L(J) = L(J) + I", "CALL NEXT(L(J))", "10:CONTINUE"}, nil},
		{"the array passed", []string{"DO 10 I = 1, N", "M(J) = M(J) + I", "CALL NEXT(M)", "10:CONTINUE"}, nil},

		// The first iteration must be sure to use it.
		{"under a test", []string{"DO 10 I = 1, N", "IF (D(I) .GT. 0) L(J) = L(J) + 1", "10:CONTINUE"}, nil},
		{"in a test's second operand",
			[]string{"DO 10 I = 1, N", "IF (D(I) .GT. 0 .AND. L(J) .LT. 9) K = K + 1", "IF (I .GT. K) L(J) = 0", "10:CONTINUE"}, nil},
		{"after a call", []string{"DO 10 I = 1, N", "CALL NEXT", "L(J) = L(J) + I", "10:CONTINUE"}, nil},
		{"a function's value, stored when the call comes back",
			[]string{"DO 10 I = 1, N", "L(J) = NEXTV(I)", "10:CONTINUE"}, nil},
		{"after a way out", []string{"DO 10 I = 1, N", "IF (D(I) .EQ. 0) GO TO 20", "L(J) = L(J) + I", "10:CONTINUE", "20:CONTINUE"}, nil},
		{"read for sure, stored under a test",
			[]string{"DO 10 I = 1, N", "IF (D(I) .GT. L(J)) L(J) = D(I)", "10:CONTINUE"}, []string{"L-4[J]"}},

		// A floating element is read by a floating move.
		{"a REAL element only stored", []string{"DO 10 I = 1, N", "X(J) = E(I)", "10:CONTINUE"}, nil},
		{"a REAL element read under a test",
			[]string{"DO 10 I = 1, N", "IF (I .GT. K) Y = Y + X(J)", "X(J) = E(I)", "10:CONTINUE"}, nil},
		{"a REAL element read for sure, stored under a test",
			[]string{"DO 10 I = 1, N", "IF (E(I) .GT. X(J)) X(J) = E(I)", "10:CONTINUE"}, []string{"X-4[J]"}},

		// Storage that may be read-only must be sure to be stored into.
		{"a dummy's element stored under a test",
			[]string{"DO 10 I = 1, N", "IF (L(I) .GT. D(J)) D(J) = L(I)", "10:CONTINUE"}, nil},
		{"COMMON stored under a test",
			[]string{"DO 10 I = 1, N", "IF (L(I) .GT. CA(J)) CA(J) = L(I)", "10:CONTINUE"}, []string{"CA-4[J]"}},

		// What isn't held at all.
		{"a VOLATILE array", []string{"DO 10 I = 1, N", "V(J) = V(J) + D(I)", "10:CONTINUE"}, nil},
		{"a REAL*16 element", []string{"DO 10 I = 1, N", "QQ(J) = QQ(J) + E(I)", "10:CONTINUE"}, nil},
		{"only read", []string{"DO 10 I = 1, N", "K = K + L(J) + D(I)", "10:CONTINUE"}, nil},
		{"a scalar, the allocator's", []string{"DO 10 I = 1, N", "K = K + D(I)", "10:CONTINUE"}, nil},
		{"an assigned GO TO in the loop",
			[]string{"ASSIGN 5 TO K", "DO 10 I = 1, N", "L(J) = L(J) + D(I)", "GO TO K, (5)", "5:CONTINUE", "10:CONTINUE"}, nil},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := improved(t, "S", elementLoop(c.lines...)...)

			if got := heldElements(r); !slices.Equal(got, c.want) {
				t.Errorf("held %q, want %q:\n%s", got, c.want, codeText(r))
			}

			if err := ir.Check(r); err != nil {
				t.Error(err)
			}
		})
	}
}

// TestElementsShape checks what the pass writes: the element loaded once
// before the loop, used from its temporary in it, and stored on the way out.
func TestElementsShape(t *testing.T) {
	r := improved(t, "S", elementLoop(
		"DO 10 I = 1, N",
		"L(J) = L(J) + D(I)",
		"10:CONTINUE")...)

	expectCount(t, r, "assign $E1 = L-4[J]", 1)
	expectCount(t, r, "assign L-4[J] = $E1", 1)
	expect(t, r, []string{"assign $E1 = add.L($E1, @D-4[I])"}, nil)

	// The load is outside the loop, and so is the store.
	g := NewGraph(r)

	for _, b := range r.Blocks {
		for _, st := range b.Stmts {
			if text := ir.StmtText(st); strings.Contains(text, "L-4[J]") && g.LoopOf(b) != nil {
				t.Errorf("%q is in a loop", text)
			}
		}
	}
}

// TestElementsStoredFirst checks that an element the loop stores into before
// reading it isn't loaded: nothing would read the value.
func TestElementsStoredFirst(t *testing.T) {
	r := improved(t, "S", elementLoop(
		"DO 10 I = 1, N",
		"L(J) = D(I)",
		"M(K) = M(K) + L(J)",
		"10:CONTINUE")...)

	expectCount(t, r, "assign L-4[J] = $E1", 1)
	expectCount(t, r, "assign $E1 = L-4[J]", 0)
	expectCount(t, r, "assign $E2 = M-4[K]", 1)
}

// TestElementsEveryWayOut checks that each edge out of the loop stores the
// element, and that the ways out still go where they went.
func TestElementsEveryWayOut(t *testing.T) {
	r := improved(t, "S", elementLoop(
		"DO 10 I = 1, N",
		"L(J) = L(J) + D(I)",
		"IF (L(J) .GT. 100) GO TO 20",
		"IF (D(I) .LT. 0) RETURN",
		"10:CONTINUE",
		"D(2) = 1",
		"20:CONTINUE",
		"D(1) = L(J)")...)

	// The loop's end, the GO TO, and the RETURN.
	expectCount(t, r, "assign L-4[J] = $E1", 3)
	expectCount(t, r, "assign $E1 = L-4[J]", 1)

	if text := codeText(r); !strings.Contains(text, "assign @D = L-4[J]") {
		t.Errorf("the use after the loop doesn't read the element:\n%s", text)
	}
}

// TestElementsWhichLoop checks where an element is held in a nest of loops:
// in the smallest loop that has all of its uses, when its subscript is fixed
// in the loops around too, and in the outer loop when that has a use of its
// own.
func TestElementsWhichLoop(t *testing.T) {
	inner := improved(t, "S", elementLoop(
		"DO 20 K = 1, N",
		"DO 10 I = 1, N",
		"L(J) = L(J) + D(I)",
		"10:CONTINUE",
		"20:CONTINUE")...)

	depth := func(r *ir.Routine, line string) int {
		g := NewGraph(r)

		for _, b := range r.Blocks {
			for _, st := range b.Stmts {
				if ir.StmtText(st) == line {
					if l := g.LoopOf(b); l != nil {
						return l.Depth
					}

					return 0
				}
			}
		}

		t.Fatalf("no %q in:\n%s", line, codeText(r))

		return 0
	}

	// Loaded before the inner loop, which is in the outer one.
	if d := depth(inner, "assign $E1 = L-4[J]"); d != 1 {
		t.Errorf("the load is %d loops down, want 1:\n%s", d, codeText(inner))
	}

	if got := heldElements(inner); !slices.Equal(got, []string{"L-4[J]"}) {
		t.Errorf("held %q", got)
	}

	outer := improved(t, "S", elementLoop(
		"DO 20 K = 1, N",
		"L(J) = L(J) + 1",
		"DO 10 I = 1, N",
		"L(J) = L(J) + D(I)",
		"10:CONTINUE",
		"20:CONTINUE")...)

	if d := depth(outer, "assign $E1 = L-4[J]"); d != 0 {
		t.Errorf("the load is %d loops down, want 0:\n%s", d, codeText(outer))
	}

	expectCount(t, outer, "assign L-4[J] = $E1", 1)

	// The subscript fixed only in the inner loop: held there, each time.
	each := improved(t, "S", elementLoop(
		"DO 20 K = 1, N",
		"DO 10 I = 1, N",
		"L(K) = L(K) + D(I)",
		"10:CONTINUE",
		"20:CONTINUE")...)

	if d := depth(each, "assign $E1 = L-4[K]"); d != 1 {
		t.Errorf("the load is %d loops down, want 1:\n%s", d, codeText(each))
	}
}

// TestElementsShared checks an element that shares storage: a store through
// the other name could change it, so a loop that uses both holds neither,
// and a loop that uses one holds it.
func TestElementsShared(t *testing.T) {
	program := func(lines ...string) []string {
		all := []string{
			"SUBROUTINE S(D, N)",
			"INTEGER N, I, J, L(10), M(10), D(10), IV(3)",
			"EQUIVALENCE (L(3), M(1))",
			"COMMON /C/ IV",
			"J = IV(1)",
		}

		return append(append(all, lines...), "END")
	}

	both := improved(t, "S", program("DO 10 I = 1, N", "L(J) = L(J) + M(I)", "10:CONTINUE")...)
	if got := heldElements(both); got != nil {
		t.Errorf("held %q with the other name used:\n%s", got, codeText(both))
	}

	// M(J-2) is L(J): the same subscript at two offsets, but from two
	// names, whose own offsets differ too.
	same := improved(t, "S", program("DO 10 I = 1, N", "L(J) = L(J) + D(I)", "M(J-2) = M(J-2) + 1", "10:CONTINUE")...)
	if got := heldElements(same); got != nil {
		t.Errorf("held %q, one element by two names:\n%s", got, codeText(same))
	}

	one := improved(t, "S", program("DO 10 I = 1, N", "L(J) = L(J) + D(I)", "10:CONTINUE")...)
	if got := heldElements(one); !slices.Equal(got, []string{"L-4[J]"}) {
		t.Errorf("held %q:\n%s", got, codeText(one))
	}
}

// TestElementsChecked checks an element whose subscript /CHECK=BOUNDS tests:
// it is held, the test made before the loop and on the way out, where the
// subscript is what it was.
func TestElementsChecked(t *testing.T) {
	r := improvedWith(t, sema.Checks{Bounds: true}, "S", elementLoop(
		"DO 10 I = 1, N",
		"L(J) = L(J) + D(I)",
		"10:CONTINUE")...)

	if got := heldElements(r); len(got) != 1 {
		t.Errorf("held %q:\n%s", got, codeText(r))
	}
}

// TestElementsRecursive checks a RECURSIVE routine: an activation's frame is
// its own, so an array there is held through a call; a static array is every
// activation's, and isn't.
func TestElementsRecursive(t *testing.T) {
	routines := lowered90(t,
		"recursive subroutine s(d, n)",
		"  integer :: n, i, j, d(10)",
		"  integer :: l(10)",
		"  integer, save :: m(10)",
		"  integer :: iv(3)",
		"  common /c/ iv",
		"  j = iv(1)",
		"  do i = 1, n",
		"    l(j) = l(j) + i",
		"    m(j) = m(j) + i",
		"    call next",
		"  end do",
		"  if (n > 1) call s(d, n - 1)",
		"end subroutine s")

	r := routines["S"]
	run([]*ir.Routine{r}, beforeRegisters())

	if got := heldElements(r); !slices.Equal(got, []string{"L-4[J]"}) {
		t.Errorf("held %q:\n%s", got, codeText(r))
	}
}

// TestElementsFortran90 checks the places Fortran 90 adds: a component of a
// record, of a record dummy argument, and of what a pointer points at; an
// allocatable array's element; and an assumed-shape dummy argument's.
func TestElementsFortran90(t *testing.T) {
	routines := lowered90(t,
		"module m",
		"  type rec",
		"    integer :: count",
		"    real(8) :: total",
		"  end type rec",
		"contains",
		"  subroutine field(p, d, n)",
		"    type(rec) :: p, q",
		"    integer :: n, i, d(10)",
		"    q%count = 0",
		"    do i = 1, n",
		"      p%count = p%count + d(i)",
		"      q%count = q%count + d(i)",
		"    end do",
		"    d(1) = q%count",
		"  end subroutine field",
		"  subroutine target(p, d, n)",
		"    type(rec), pointer :: p",
		"    integer :: n, i, d(10)",
		"    do i = 1, n",
		"      p%count = p%count + d(i)",
		"    end do",
		"  end subroutine target",
		"  subroutine shaped(a, d, n, j)",
		"    integer :: a(:), n, i, j, d(10)",
		"    do i = 1, n",
		"      a(j) = a(j) + d(i)",
		"    end do",
		"  end subroutine shaped",
		"  subroutine made(d, n, j)",
		"    integer, allocatable :: a(:)",
		"    integer :: n, i, j, d(10)",
		"    allocate (a(10))",
		"    a = 0",
		"    do i = 1, n",
		"      a(j) = a(j) + d(i)",
		"    end do",
		"    d(1) = a(j)",
		"  end subroutine made",
		"end module m")

	for name, want := range map[string]int{"M.FIELD": 2, "M.TARGET": 1, "M.SHAPED": 1, "M.MADE": 1} {
		r := routines[name]
		if r == nil {
			t.Fatalf("no routine %s", name)
		}

		run([]*ir.Routine{r}, beforeRegisters())

		if got := heldElements(r); len(got) != want {
			t.Errorf("%s held %q, want %d:\n%s", name, got, want, codeText(r))
		}

		if err := ir.Check(r); err != nil {
			t.Error(err)
		}
	}
}

// TestElementsPointers checks that a pointer keeps an element in memory: a
// store through a pointer may change any TARGET of its type, so a TARGET
// array's element isn't held in a loop that stores through one, and an array
// without TARGET is.
func TestElementsPointers(t *testing.T) {
	routines := lowered90(t,
		"subroutine s(p, d, n, j)",
		"  integer, pointer :: p",
		"  integer :: n, i, j, d(10)",
		"  integer, target :: a(10)",
		"  integer :: b(10)",
		"  a = 0",
		"  b = 0",
		"  do i = 1, n",
		"    a(j) = a(j) + d(i)",
		"    b(j) = b(j) + d(i)",
		"    p = p + 1",
		"  end do",
		"  d(1) = a(j) + b(j)",
		"end subroutine s")

	r := routines["S"]
	run([]*ir.Routine{r}, beforeRegisters())

	if got := heldElements(r); !slices.Equal(got, []string{"B-4[@J]"}) {
		t.Errorf("held %q:\n%s", got, codeText(r))
	}
}

// TestDistinctElements checks which pairs of places are sure to be different
// storage.
func TestDistinctElements(t *testing.T) {
	r := improved(t, "S", elementLoop(
		"L(J) = 1",
		"L(J+1) = 2",
		"L(K) = 3",
		"M(J+1) = 4",
		"H(J+2) = 5",
		"L(3) = 6")...)

	place := func(text string) *ir.Mem {
		for _, b := range r.Blocks {
			for _, st := range b.Stmts {
				if a, ok := st.(*ir.Assign); ok && ir.MemText(a.Dst) == text {
					return a.Dst
				}
			}
		}

		t.Fatalf("no store to %s in:\n%s", text, codeText(r))

		return nil
	}

	lj := place("L-4[J]")

	for _, c := range []struct {
		other string
		want  bool
	}{
		{"L[J]", true},    // a constant apart
		{"L-4[J]", false}, // the element itself
		{"L-4[K]", false}, // another subscript, which may be equal
		{"M[J]", false},   // another array, a constant apart: Conflict's to say
		{"H+2[J]", false}, // another type, whose index counts words
		{"L+8", false},    // no index: its place is exact, and Conflict knows
	} {
		if got := distinctElements(lj, place(c.other)); got != c.want {
			t.Errorf("L(J) and %s: distinct is %v, want %v", c.other, got, c.want)
		}
	}
}

// TestElementsMore checks the rules whose cases need storage or statements
// that elementLoop's subroutine doesn't have.
func TestElementsMore(t *testing.T) {
	cases := []struct {
		name  string
		lines []string
		want  []string
	}{
		// The subscript is VOLATILE: it may change at any moment.
		{"a VOLATILE subscript", []string{"DO 10 I = 1, N", "L(V(1)) = L(V(1)) + D(I)", "10:CONTINUE"}, nil},

		// The element's address is wanted, by no call: a register has none.
		{"the element's address", []string{"DO 10 I = 1, N", "L(J) = L(J) + D(I)", "D(I) = %LOC(L(J))", "10:CONTINUE"}, nil},

		// The address of some other element of the array reaches all of it.
		{"another element's address", []string{"DO 10 I = 1, N", "L(J) = L(J) + D(I)", "D(I) = %LOC(L(1))", "10:CONTINUE"}, nil},

		// A variable format expression reads the element under FTNRTL, in
		// the middle of the WRITE's call.
		{"a variable format expression",
			[]string{"DO 10 I = 1, N", "L(3) = L(3) + 1", "WRITE (*, 900) I", "10:CONTINUE", "900:FORMAT (1X, I<L(3)>)"}, nil},

		// A loop whose top is an ENTRY statement's: nothing can be put
		// before it on the way in from the ENTRY.
		{"an ENTRY at the loop's top",
			[]string{"I = 0", "ENTRY S2(D, N, E)", "10:I = I + 1", "L(J) = L(J) + D(I)", "IF (I .LT. N) GO TO 10"}, nil},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := improved(t, "S", elementLoop(c.lines...)...)

			if got := heldElements(r); !slices.Equal(got, c.want) {
				t.Errorf("held %q, want %q:\n%s", got, c.want, codeText(r))
			}
		})
	}
}

// TestElementsText checks a CHARACTER variable: one character of it is an
// element, a byte, but a statement that moves the variable's text reads
// every byte of it, the held one too.
func TestElementsText(t *testing.T) {
	program := func(lines ...string) []string {
		all := []string{
			"SUBROUTINE S(D, N, OUT)",
			"INTEGER N, I, J, D(10), IV(3)",
			"CHARACTER*10 C, OUT",
			"COMMON /C/ IV",
			"J = IV(1)",
			"C = 'ABCDEFGHIJ'",
		}

		return append(append(all, lines...), "OUT = C", "END")
	}

	alone := improved(t, "S", program("DO 10 I = 1, N", "C(J:J) = CHAR(D(I))", "10:CONTINUE")...)
	if got := heldElements(alone); len(got) != 1 {
		t.Errorf("held %q, want the one character:\n%s", got, codeText(alone))
	}

	moved := improved(t, "S", program("DO 10 I = 1, N", "C(J:J) = CHAR(D(I))", "OUT = C", "10:CONTINUE")...)
	if got := heldElements(moved); got != nil {
		t.Errorf("held %q in a loop that moves the text:\n%s", got, codeText(moved))
	}

	// A move of a length known only when the program runs may reach any
	// character, the eighth among them.
	part := improved(t, "S", program("DO 10 I = 1, N", "C(8:8) = CHAR(D(I))", "OUT = C(1:J)", "10:CONTINUE")...)
	if got := heldElements(part); got != nil {
		t.Errorf("held %q in a loop that moves part of the text:\n%s", got, codeText(part))
	}
}

// TestElementsNoWrite checks a common block the program made read-only
// (CDEC$ PSECT ... NOWRT): a store into it faults, and the loop's own may be
// one it never makes.
func TestElementsNoWrite(t *testing.T) {
	program := func(directive string) *ir.Routine {
		lines := []string{
			"      SUBROUTINE S(D, N)",
			"      INTEGER N, I, J, D(10), CA(10), IV(3)",
			"      COMMON /C/ IV",
			"      COMMON /RO/ CA",
			directive,
			"      J = IV(1)",
			"      DO 10 I = 1, N",
			"      IF (D(I) .GT. CA(J)) CA(J) = D(I)",
			"   10 CONTINUE",
			"      END",
		}

		routines, ok := lowered("TEST", lines)
		if !ok {
			t.Fatalf("the program doesn't compile:\n%s", strings.Join(lines, "\n"))
		}

		run(routines[:1], beforeRegisters())

		return routines[0]
	}

	if r := program("C"); len(heldElements(r)) != 1 {
		t.Errorf("nothing held in a block that can be written:\n%s", codeText(r))
	}

	if r := program("CDEC$ PSECT /RO/ NOWRT"); heldElements(r) != nil {
		t.Errorf("held %q in a NOWRT block:\n%s", heldElements(r), codeText(r))
	}
}

// TestElementsOnce checks an element that two loops, one inside the other,
// could each hold: it is held once, in the inner loop, which has every use.
// The load and the store written there are uses of the element in the outer
// loop, and by themselves no reason to hold it there as well.
func TestElementsOnce(t *testing.T) {
	// The inner loop is a GO TO loop, so that every iteration of the outer
	// one is sure to run it (a DO loop's first test comes between).
	r := improved(t, "S", elementLoop(
		"DO 20 K = 1, N",
		"I = 0",
		"10:I = I + 1",
		"L(J) = L(J) + D(I)",
		"IF (I .LT. N) GO TO 10",
		"20:CONTINUE")...)

	expectCount(t, r, "assign $E1 = L-4[J]", 1)
	expectCount(t, r, "assign L-4[J] = $E1", 1)

	if text := codeText(r); strings.Contains(text, "$E2") {
		t.Errorf("held twice:\n%s", text)
	}

	g := NewGraph(r)

	for _, b := range r.Blocks {
		for _, st := range b.Stmts {
			if ir.StmtText(st) != "assign $E1 = L-4[J]" {
				continue
			}

			if l := g.LoopOf(b); l == nil || l.Depth != 1 {
				t.Errorf("the load isn't in the outer loop only:\n%s", codeText(r))
			}
		}
	}
}

// TestElementsDescriptors checks what Fortran 90's pointers keep in memory.
// An array pointer's descriptor is the compiler's own cell, whose fields
// places.go knows by their form. A record's pointer component is a part of a
// variable, but its value is an address, and the place found through it is
// known by the form of that too.
func TestElementsDescriptors(t *testing.T) {
	routines := lowered90(t,
		"module m",
		"  type rec",
		"    integer, pointer :: at",
		"    integer :: count",
		"  end type rec",
		"contains",
		"  subroutine whole(d, n)",
		"    integer, pointer :: p(:)",
		"    integer, target :: a(10)",
		"    integer :: n, i, d(10)",
		"    a = 0",
		"    do i = 1, n",
		"      p => a",
		"      d(i) = p(2)",
		"    end do",
		"  end subroutine whole",
		"  subroutine part(d, n, j)",
		"    type(rec) :: r",
		"    integer, target :: a(10)",
		"    integer :: n, i, j, d(10)",
		"    a = 0",
		"    do i = 1, n",
		"      r%at => a(j)",
		"      d(i) = r%at",
		"    end do",
		"    d(1) = r%at",
		"  end subroutine part",
		"end module m")

	for _, name := range []string{"M.WHOLE", "M.PART"} {
		r := routines[name]
		if r == nil {
			t.Fatalf("no routine %s", name)
		}

		run([]*ir.Routine{r}, beforeRegisters())

		if got := heldElements(r); got != nil {
			t.Errorf("%s held %q:\n%s", name, got, codeText(r))
		}
	}
}

// loopOf is the routine's one loop, with what its code does, as the pass
// sees them.
func loopOf(t *testing.T, r *ir.Routine) (*elementHolder, *loopUses) {
	t.Helper()

	h := &elementHolder{r: r, mover: newMover(r, nil), g: NewGraph(r), s: NewStorage(r), loaded: map[*Loop]*loopUses{}}
	if len(h.g.Loops) != 1 {
		t.Fatalf("%d loops", len(h.g.Loops))
	}

	return h, h.usesOf(h.g.Loops[0])
}

// TestElementsOtherStorage checks storage that isn't the program's to
// change: a CHARACTER dummy argument's descriptor, which the caller made. No
// statement lowering writes stores into one, so the store is made here by
// hand, as a pass's mistake might.
func TestElementsOtherStorage(t *testing.T) {
	r := routineOf(t, "S",
		"SUBROUTINE S(C, D, N)",
		"CHARACTER*(*) C",
		"INTEGER N, I, D(10), K",
		"K = 0",
		"DO 10 I = 1, N",
		"K = K + LEN(C)",
		"10:CONTINUE",
		"D(1) = K",
		"END")

	run([]*ir.Routine{r}, Passes[:slices.IndexFunc(Passes, func(p Pass) bool { return p.Name == "loop elements" })])

	// The descriptor's length, where the loop reads it; a store of it into
	// itself goes in before.
	var length *ir.Mem

	g := NewGraph(r)

	for _, b := range r.Blocks {
		if g.LoopOf(b) == nil {
			continue
		}

		w := memWalker{visit: func(m *ir.Mem, _ memRole, _ bool) {
			if _, ok := m.Ptr.(*ir.ArgPointer); ok && length == nil {
				length = m
			}
		}}

		for i, st := range b.Stmts {
			w.stmt(st)

			if length != nil {
				store := ir.NewAssign(st.Source(), length, &ir.Load{Mem: length})
				b.Stmts = slices.Insert(b.Stmts, i, ir.Stmt(store))

				break
			}
		}
	}

	if length == nil {
		t.Fatalf("the loop doesn't read the descriptor:\n%s", codeText(r))
	}

	h, lu := loopOf(t, r)

	if p := h.s.Place(length); p.Region != DescriptorRegion {
		t.Fatalf("the length's region is %d", p.Region)
	}

	if !h.holdable(length) {
		t.Errorf("the length isn't a place the pass looks at")
	}

	if h.examine(lu, memKey(length)) != nil {
		t.Errorf("held a field of a descriptor the caller made")
	}
}

// TestElementsAgreeWithEffects checks, for every element that a loop of the
// corpus could hold, that the pass and effects.go agree on what the loop's
// code touches. The pass finds an element's uses with the walker that it
// rewrites them with; effects.go is what every other pass asks what a
// statement reads and writes. If a statement touched the element in a way
// the walker doesn't show, the pass would leave that use reading memory
// while the value was in a temporary: so the two counts must be equal.
func TestElementsAgreeWithEffects(t *testing.T) {
	before := Passes[:slices.IndexFunc(Passes, func(p Pass) bool { return p.Name == "loop elements" })]
	asked := 0

	for _, r := range corpus(t) {
		run([]*ir.Routine{r}, before)

		if len(r.Blocks) == 0 {
			continue
		}

		h := &elementHolder{r: r, mover: newMover(r, nil), g: NewGraph(r), s: NewStorage(r), loaded: map[*Loop]*loopUses{}}

		for _, l := range h.g.Loops {
			lu := h.usesOf(l)

			for _, key := range h.eligible(l) {
				e := h.examine(lu, key)
				asked++

				touched := 0

				for _, effects := range lu.effects {
					for _, list := range [][]Place{effects.Reads, effects.Writes, effects.Addressed} {
						for _, p := range list {
							if Conflict(p, e.self) {
								touched++
							}
						}
					}
				}

				if touched != e.own+e.distant {
					t.Errorf("%s, the loop at %s: %s is used %d times and %d other elements, but the loop's statements touch its storage %d times",
						r.Name, l.Header.Name, ir.MemText(e.at), e.own, e.distant, touched)
				}
			}
		}
	}

	if asked < 15 {
		t.Errorf("only %d elements to ask about", asked)
	}

	t.Logf("%d elements", asked)
}
