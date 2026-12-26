package console

import (
	"fmt"
	"math/rand/v2"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/testproc"
)

// Programs written at random, each compiled with /NOOPTIMIZE and with
// /OPTIMIZE, which must print the same (docs/planning/PHASE-206 - FORTRAN
// performance.md, Decision 6). The corpora hold the compiler to FORTRAN's
// rules; this holds the optimizer to the compiler, over combinations of
// loops, subscripts, dummy arguments, module and host variables, derived
// types, and CHARACTER values that no one would write by hand.
//
// A program (ftnWriter) is a module and a main program, in free form. The
// module has variables, a few subroutines and functions that take
// arguments by reference and use the module's variables too, and one
// recursive function. The main program has variables of each type the
// optimizer has forms for, internal procedures that change them by host
// association, and statements over all of it.
//
// Two things keep a program's output the same however it is compiled, so
// that a difference is the optimizer's mistake:
//
//   - Values stay small. The writer keeps a bound on the size of every
//     value, wrapping one that could grow with MOD, so nothing overflows
//     and no divisor is zero.
//   - The program keeps the standard's rules for arguments, which the
//     optimizer relies on (Phase 84's answer 1): no variable is passed to
//     two dummy arguments of one call if either is changed, and none is
//     passed to a procedure that also reaches it by another name (a
//     module's variable to a module procedure, a host's variable to an
//     internal procedure).
//
// What a program does on purpose is rely on VAX FORTRAN's static storage:
// a procedure's local variable that one call leaves is read by the next
// (the "carried" variables below), which both ways of compiling must keep.
//
// GOVAX_FTN_RANDOM=n runs n programs rather than ftnRandomPrograms, and
// GOVAX_FTN_SEED=s starts at program s: a program is its number, so a
// failure's number writes it again. GOVAX_FTN_KEEP=dir keeps each program
// and what it printed.

// ftnRandomPrograms is how many programs a plain go test runs.
const ftnRandomPrograms = 64

// TestFortranOptimizerRandom runs random programs both ways, in shards.
func TestFortranOptimizerRandom(t *testing.T) {
	testproc.Parallel(t)

	count, first := ftnRandomPrograms, 1
	if n, err := strconv.Atoi(os.Getenv("GOVAX_FTN_RANDOM")); err == nil {
		count = n
	}

	if n, err := strconv.Atoi(os.Getenv("GOVAX_FTN_SEED")); err == nil {
		first = n
	}

	// More programs make longer shards, not more processes than 16.
	size := max(8, (count+15)/16)

	for at := first; at < first+count; at += size {
		last := min(at+size, first+count) - 1

		t.Run(fmt.Sprintf("%d-%d", at, last), func(t *testing.T) {
			if testproc.Isolate(t) {
				return
			}

			d, c, buf := shareFindConsole(t, false)

			for n := at; n <= last; n++ {
				source := writeFortranProgram(uint64(n))
				name := "RND" + strconv.Itoa(n)

				if dir := os.Getenv("GOVAX_FTN_KEEP"); dir != "" {
					_ = os.WriteFile(dir+"/"+strings.ToLower(name)+".f90", []byte(source), 0o644)
				}

				var printed [2]string

				for i, mode := range optimizerModes {
					if _, err := c.ContainerSession.CreateRecordFile(rms.FileLocation{Name: "DUA1:[000000]" + name + ".F90"},
						rms.TextRecords, splitSource(source)); err != nil {
						t.Fatal(err)
					}

					buf.Reset()

					for _, command := range []string{"FORTRAN" + mode.qualifier + " ", "LINK "} {
						// A command that fails has written its messages, and
						// its error is only that it did.
						if err := d.Dispatch(command + name); err != nil {
							t.Fatalf("%s%s failed (%v):\n%s\nof:\n%s", command, name, err, buf.String(), source)
						}

						if out := buf.String(); out != "" {
							t.Fatalf("%s%s said:\n%s\nof:\n%s", command, name, out, source)
						}
					}

					printed[i], _ = countedRun(t, d, c, buf, name)

					// The volume has no room for a shard's files at once: the
					// program's, and its module's (MODn.F90$MOD).
					shareFindRun(t, d, "DELETE "+name+".*;*")
					shareFindRun(t, d, "DELETE MOD"+strconv.Itoa(n)+".*;*")
				}

				if dir := os.Getenv("GOVAX_FTN_KEEP"); dir != "" {
					_ = os.WriteFile(dir+"/"+strings.ToLower(name)+".out", []byte(printed[0]), 0o644)
				}

				if maskCodeAddresses(printed[0]) != maskCodeAddresses(printed[1]) {
					t.Errorf("program %d printed, with /OPTIMIZE:\n%s\nand without it:\n%s\n%s", n, printed[1], printed[0], source)
				}

				if !strings.Contains(printed[0], "THE END") {
					t.Errorf("program %d didn't reach its end:\n%s\n%s", n, printed[0], source)
				}
			}
		})
	}
}

// ftnKind is a type of the writer's variables.
type ftnKind int

const (
	ftnInt     ftnKind = iota // INTEGER
	ftnWord                   // INTEGER(2)
	ftnReal                   // REAL
	ftnDouble                 // REAL(8)
	ftnLogical                // LOGICAL
	ftnChar                   // CHARACTER(6)
	ftnRec                    // TYPE(REC)
	ftnKinds
)

var ftnTypes = [...]string{"integer", "integer(2)", "real", "real(8)", "logical", "character(len=6)", "type(rec)"}

// The bounds a variable's value is kept in, and the most an expression's
// value may be (a longword's largest, with room to spare).
const (
	ftnIntBound   = 100_000
	ftnWordBound  = 9_000
	ftnFloatBound = 10_000
	ftnMost       = 2_000_000_000
)

// ftnVar is a variable a program may use.
type ftnVar struct {
	name  string
	kind  ftnKind
	dims  []int // an array's bounds, each from 1
	fixed bool  // read only here: a DO variable, an INTENT(IN) dummy argument
	bound int64 // of a DO variable: it is from 1 to bound

	// noPass says the variable can't be an actual argument a procedure may
	// change: the procedure could reach it by another name too (a module's
	// variable, a pointer, one of two names that share storage).
	noPass bool
}

// ftnProc is a procedure the code being written may call.
type ftnProc struct {
	name     string
	params   []ftnVar // the dummy arguments; fixed is INTENT(IN)
	returns  ftnKind
	isFunc   bool
	internal bool // an internal procedure: its arguments are expressions
	cost     int  // about how many statements a call runs
}

// ftnWriter writes one program.
type ftnWriter struct {
	r      *rand.Rand
	out    strings.Builder
	indent int

	scope []ftnVar  // what the code being written can name
	procs []ftnProc // what it can call
	next  int       // numbers names
	label int       // numbers statement labels

	loops  int  // how deep in loops of any kind
	dos    int  // how deep in DO constructs, which EXIT and CYCLE need
	trips  int  // about how many times the code being written runs
	work   int  // about how many statements the unit being written runs
	inProc bool // in a procedure: RETURN is a way out
	calls  bool // a statement or an expression may call
	budget int  // how many more compound statements this unit may have
	boxes  bool // the unit has the BOX variables BX1 and BX2

	// subs is how deep in subscripts the expression being written is: a
	// subscript's own subscripts are constants past the second level, so
	// that a line stays within free form's 132 columns.
	subs int

	// args says an actual argument is being written: it names no variable
	// the procedure called could reach by another name (noPass), which a
	// dummy argument must not be associated with if either name changes it.
	args    bool
	recFunc bool // the recursive function RFN may be called
}

func (w *ftnWriter) n(n int) int          { return w.r.IntN(n) }
func (w *ftnWriter) one(in int) bool      { return w.r.IntN(in) == 0 }
func (w *ftnWriter) name(p string) string { w.next++; return p + strconv.Itoa(w.next) }

// line writes a line, continued with & at a blank where it would be long
// (free form allows 132 columns).
func (w *ftnWriter) line(format string, args ...any) {
	text := strings.Repeat("  ", min(w.indent, 8)) + fmt.Sprintf(format, args...)

	for len(text) > 110 {
		at := strings.LastIndexByte(text[:110], ' ')

		// Never break inside a character constant: the blank would be lost.
		for at > 0 && strings.Count(text[:at], "'")%2 == 1 {
			at = strings.LastIndexByte(text[:at], ' ')
		}

		if at <= 0 || strings.TrimSpace(text[:at]) == "" {
			break
		}

		w.out.WriteString(text[:at] + " &\n")
		text = "      " + text[at+1:]
	}

	w.out.WriteString(text + "\n")
}

// writeFortranProgram is program number seed.
func writeFortranProgram(seed uint64) string {
	w := &ftnWriter{r: rand.New(rand.NewPCG(seed, 206)), trips: 1, calls: true}
	number := strconv.FormatUint(seed, 10)

	// The module: two derived types, variables, and procedures.
	w.line("module mod%s", number)
	w.indent = 1
	w.line("implicit none")
	w.line("type rec")
	w.line("  integer :: n")
	w.line("  real(8) :: x")
	w.line("  character(len=6) :: c")
	w.line("  integer :: m(3)")
	w.line("end type rec")
	w.line("type box")
	w.line("  type(rec) :: r(3)")
	w.line("  integer :: tag")
	w.line("end type box")
	w.line("integer :: gi1 = 3, gi2 = 0, gi3 = 7")
	w.line("real(8) :: gd1 = 1.5d0")
	w.line("character(len=6) :: gc1 = 'GLOBAL'")
	w.line("type(rec) :: gt1")
	w.line("integer :: ga(8), priv(4)")

	module := []ftnVar{
		{name: "gi1", kind: ftnInt, noPass: true}, {name: "gi2", kind: ftnInt, noPass: true}, {name: "gi3", kind: ftnInt, noPass: true},
		{name: "gd1", kind: ftnDouble, noPass: true}, {name: "gc1", kind: ftnChar, noPass: true},
		{name: "gt1", kind: ftnRec, noPass: true}, {name: "ga", kind: ftnInt, dims: []int{8}, noPass: true},
	}

	w.indent = 0
	w.line("contains")
	w.indent = 1
	w.line("subroutine setup")
	w.line("  integer :: i")
	w.line("  gt1 = rec(4, 2.5d0, 'RECORD', (/ 1, 2, 3 /))")
	w.line("  do i = 1, 8")
	w.line("    ga(i) = i * 7 - 3")
	w.line("  end do")
	w.line("  priv = 0")
	w.line("end subroutine setup")
	w.line("subroutine show")
	w.line("  print *, 'G', gi1, gi2, gi3, gd1, gc1")
	w.line("  print *, 'GT', gt1%%n, gt1%%x, gt1%%c, gt1%%m")
	w.line("  print *, 'GA', ga")
	w.line("  print *, 'PRIV', priv")
	w.line("end subroutine show")

	// One recursive function, its variables in its frame: each is set before
	// it is read, since a frame's first contents are whatever was there.
	a, b := 2+w.n(5), 1+w.n(9)
	w.line("recursive function rfn(n, x) result(r)")
	w.line("  integer, intent(in) :: n, x")
	w.line("  integer :: r, t")
	w.line("  t = mod(x * %d + n + %d, 1000)", a, b)
	w.line("  if (n <= 0) then")
	w.line("    r = t")
	w.line("  else")
	w.line("    r = mod(rfn(n - 1, t) + rfn(n - 2, t + 1) + t, 100000)")
	w.line("  end if")
	w.line("  priv(1) = priv(1) + 1")
	w.line("end function rfn")
	w.recFunc = true

	for range 2 + w.n(4) {
		w.procedure(module, false)
	}

	w.indent = 0
	w.line("end module mod%s", number)
	w.line("")

	// The main program's variables.
	w.line("program rnd%s", number)
	w.indent = 1
	w.line("use mod%s", number)
	w.line("implicit none")
	w.scope = append([]ftnVar(nil), module...)

	for k := range ftnKinds {
		for range 1 + w.n(3) {
			w.declare(k, nil)
		}
	}

	for _, k := range []ftnKind{ftnInt, ftnInt, ftnDouble, ftnReal, ftnWord, ftnChar, ftnRec} {
		if k == ftnInt || k == ftnRec || w.one(2) {
			w.declare(k, []int{8})
		}

		if w.one(3) && k != ftnRec && k != ftnChar {
			w.declare(k, []int{6, 7})
		}
	}

	// A pointer and its target, two arrays that share storage, a scalar that
	// is also an array's element, and two records of records.
	w.line("integer, target :: it1")
	w.line("integer, pointer :: ip1")
	w.line("type(rec), target :: tt1")
	w.line("type(rec), pointer :: tp1")
	w.line("integer :: e1(8), e2(8)")
	w.line("equivalence (e1(3), e2(1))")
	w.line("integer :: es1, es2(2)")
	w.line("equivalence (es1, es2(2))")
	w.line("type(box) :: bx1, bx2")

	// A record nothing ever takes the address of: its values leave it only
	// by a copy of the whole of it (recordStatement). The optimizer may
	// drop its stores that nothing reads, and must keep the rest.
	w.line("type(rec) :: hd1, hd2")
	w.line("integer :: zi1, zi2, zi3, zk1, zk2, zk3, zi, zj")
	w.scope = append(w.scope,
		ftnVar{name: "it1", kind: ftnInt, noPass: true}, ftnVar{name: "ip1", kind: ftnInt, noPass: true},
		ftnVar{name: "tt1", kind: ftnRec, noPass: true}, ftnVar{name: "tp1", kind: ftnRec, noPass: true},
		ftnVar{name: "e1", kind: ftnInt, dims: []int{8}, noPass: true}, ftnVar{name: "e2", kind: ftnInt, dims: []int{8}, noPass: true},
		ftnVar{name: "es1", kind: ftnInt, noPass: true}, ftnVar{name: "es2", kind: ftnInt, dims: []int{2}, noPass: true})
	w.boxes = true
	globals := append([]ftnVar(nil), w.scope...)

	// The main program's statements are written before its internal
	// procedures and put out after them, since they call them.
	declarations := w.out.String()
	w.out.Reset()

	w.line("call setup")
	w.line("ip1 => it1")
	w.line("tp1 => tt1")
	w.initialize(globals[len(module):])
	w.line("do zi = 1, 3")
	w.line("  bx1%%r(zi) = rec(zi, zi * 1.5d0, 'BOXREC', (/ zi, 2, 1 /))")
	w.line("end do")
	w.line("bx1%%tag = 5")
	w.line("bx2 = bx1")
	w.line("hd1 = rec(4, 2.5d0, 'HIDDEN', (/ 9, 8, 7 /))")
	w.line("hd2 = hd1")

	// Every program has this once: a field stored, then an element a
	// subscript chooses, then the record copied. (Liveness once took the
	// second store to overwrite the whole record, and dropped the first.)
	w.line("hd1%%n = hd2%%n + gi1")
	w.line("hd1%%m(mod(gi1, 3) + 1) = hd2%%m(2) + 1")
	w.line("hd2 = hd1")
	opening := w.out.String()
	w.out.Reset()

	// The internal procedures, which reach the main program's variables by
	// host association (but not its loop variables, which no call may
	// change while its loop runs).
	w.indent = 1

	for range 1 + w.n(3) {
		w.procedure(globals, true)
	}

	internals := w.out.String()
	w.out.Reset()

	w.scope, w.inProc, w.indent = globals, false, 1
	w.trips, w.work, w.budget = 1, 0, 50
	w.block(14 + w.n(12))

	w.show(globals[len(module):])
	w.line("print *, 'BX', bx1%%tag, bx2%%tag, bx1%%r(2)%%n, bx2%%r(3)%%x, bx2%%r(1)%%c, bx1%%r(3)%%m")
	w.line("hd2 = hd1")
	w.line("print *, 'HD', hd2%%n, hd2%%x, hd2%%c, hd2%%m")
	w.line("call show")
	w.line("print *, 'THE END'")
	body := w.out.String()

	return declarations + opening + body + "contains\n" + internals + "end program rnd" + number + "\n"
}

// declare declares a variable and puts it in scope.
func (w *ftnWriter) declare(k ftnKind, dims []int) ftnVar {
	v := ftnVar{name: w.name([...]string{"l", "w", "f", "d", "b", "c", "t"}[k]), kind: k, dims: dims}
	bounds := ""

	if len(dims) > 0 {
		var list []string
		for _, d := range dims {
			list = append(list, strconv.Itoa(d))
		}

		bounds = "(" + strings.Join(list, ", ") + ")"
	}

	w.line("%s :: %s%s", ftnTypes[k], v.name, bounds)
	w.scope = append(w.scope, v)

	return v
}

// initialize gives every variable a value.
func (w *ftnWriter) initialize(vars []ftnVar) {
	for _, v := range vars {
		if v.name == "ip1" || v.name == "tp1" || v.name == "e2" || v.name == "es1" {
			continue // set through what it points at or shares storage with
		}

		switch len(v.dims) {
		case 0:
			w.line("%s = %s", v.name, w.constant(v.kind))
		case 1:
			w.line("do zi = 1, %d", v.dims[0])
			w.line("  %s(zi) = %s", v.name, w.indexed(v.kind, "zi"))
			w.line("end do")
		case 2:
			w.line("do zi = 1, %d", v.dims[0])
			w.line("  do zj = 1, %d", v.dims[1])
			w.line("    %s(zi, zj) = %s", v.name, w.indexed(v.kind, "(zi * 10 + zj)"))
			w.line("  end do")
			w.line("end do")
		}
	}
}

// indexed is an array element's first value, from its subscript.
func (w *ftnWriter) indexed(k ftnKind, i string) string {
	switch k {
	case ftnLogical:
		return "mod(" + i + ", 3) == 1"
	case ftnChar:
		return w.constant(k)
	case ftnRec:
		return "rec(" + i + " * 3, " + i + " * 0.5d0, " + w.constant(ftnChar) + ", (/ " + i + ", 7, 9 /))"
	}

	return i + " * " + strconv.Itoa(1+w.n(20)) + " - " + strconv.Itoa(w.n(50))
}

// constant is a constant of a type, small.
func (w *ftnWriter) constant(k ftnKind) string {
	switch k {
	case ftnLogical:
		return [...]string{".false.", ".true."}[w.n(2)]
	case ftnChar:
		return "'" + "ABCAABXYZQ ACB"[w.n(6):][:1+w.n(6)] + "'"
	case ftnRec:
		return "rec(" + strconv.Itoa(w.n(90)) + ", " + [...]string{"0.5d0", "2.0d0", "-3.25d0"}[w.n(3)] + ", " + w.constant(ftnChar) + ", (/ 3, 1, 2 /))"
	case ftnReal:
		return [...]string{"0.0", "1.0", "0.5", "2.25", "-3.0", "0.1", "100.0"}[w.n(7)]
	case ftnDouble:
		return [...]string{"0.0d0", "1.0d0", "0.5d0", "2.25d0", "-3.0d0", "0.1d0", "100.0d0"}[w.n(7)]
	}

	return [...]string{"0", "1", "2", "3", "8", "-1", "7", "64", "100", "255", "1000"}[w.n(11)]
}

// show prints variables, arrays whole and records by their parts.
func (w *ftnWriter) show(vars []ftnVar) {
	for _, v := range vars {
		switch {
		case v.kind == ftnRec && len(v.dims) > 0:
			w.line("do zi = 1, %d", v.dims[0])
			w.line("  print *, '%s', %s(zi)%%n, %s(zi)%%x, %s(zi)%%c, %s(zi)%%m", v.name, v.name, v.name, v.name, v.name)
			w.line("end do")
		case v.kind == ftnRec:
			w.line("print *, '%s', %s%%n, %s%%x, %s%%c, %s%%m", v.name, v.name, v.name, v.name, v.name)
		default:
			w.line("print *, '%s', %s", v.name, v.name)
		}
	}
}

// pick is a variable in scope of a type that ok accepts, nil if none.
func (w *ftnWriter) pick(k ftnKind, ok func(ftnVar) bool) *ftnVar {
	var list []ftnVar

	for _, v := range w.scope {
		if v.kind == k && ok(v) && !(w.args && v.noPass) {
			list = append(list, v)
		}
	}

	if len(list) == 0 {
		return nil
	}

	// The latest declared more often: a procedure's own.
	if len(list) > 3 && w.one(2) {
		list = list[len(list)-3:]
	}

	return &list[w.n(len(list))]
}

// ref is a reference to a variable, its subscripts written.
func (w *ftnWriter) ref(v *ftnVar) string {
	if len(v.dims) == 0 {
		return v.name
	}

	var subs []string
	for _, d := range v.dims {
		subs = append(subs, w.subscript(d))
	}

	return v.name + "(" + strings.Join(subs, ", ") + ")"
}

// subscript is an expression from 1 to n.
func (w *ftnWriter) subscript(n int) string {
	w.subs++

	defer func() { w.subs-- }()

	if w.subs > 2 {
		return strconv.Itoa(1 + w.n(n))
	}

	if v := w.pick(ftnInt, func(v ftnVar) bool { return v.fixed && v.bound > 0 && v.bound <= int64(n) }); v != nil && !w.one(4) {
		// A DO variable, alone or moved by a constant, kept in bounds.
		switch {
		case w.one(3) && v.bound < int64(n):
			return v.name + " + " + strconv.Itoa(1+w.n(n-int(v.bound)))
		case w.one(4):
			return strconv.Itoa(n+1) + " - " + v.name
		}

		return v.name
	}

	if w.one(3) {
		return strconv.Itoa(1 + w.n(n))
	}

	e, _ := w.integer(1)

	return "mod(abs(" + e + "), " + strconv.Itoa(n) + ") + 1"
}

// place is a reference a statement may store a value of type k in: a
// variable, an array's element, or a record's component; "" if there is
// none.
func (w *ftnWriter) place(k ftnKind) string {
	if (k == ftnInt || k == ftnDouble || k == ftnChar) && w.one(5) {
		if v := w.pick(ftnRec, func(v ftnVar) bool { return !v.fixed }); v != nil {
			return w.ref(v) + w.component(k)
		}
	}

	if v := w.pick(k, func(v ftnVar) bool { return !v.fixed }); v != nil {
		return w.ref(v)
	}

	return ""
}

// component is a record's component of type k, with its percent sign.
func (w *ftnWriter) component(k ftnKind) string {
	switch k {
	case ftnDouble:
		return "%x"
	case ftnChar:
		return "%c"
	}

	if w.one(2) {
		return "%m(" + w.subscript(3) + ")"
	}

	return "%n"
}

// integer is an INTEGER expression and a bound on its size and every
// intermediate's.
func (w *ftnWriter) integer(depth int) (string, int64) {
	if depth <= 0 || w.one(5) {
		switch w.n(10) {
		case 0, 1:
			k := []int64{0, 1, 2, 3, 4, 7, 8, 10, 16, 40, 100, 1000}[w.n(12)]

			return strconv.FormatInt(k, 10), k
		case 2:
			// INT, so that the expression is an INTEGER wherever it goes
			// (an actual argument's type must be its dummy's).
			if v := w.pick(ftnWord, func(ftnVar) bool { return true }); v != nil {
				return "int(" + w.ref(v) + ")", ftnWordBound
			}
		case 3, 4, 5:
			if v := w.pick(ftnInt, func(v ftnVar) bool { return v.fixed && v.bound > 0 }); v != nil {
				return v.name, v.bound
			}
		case 6:
			if v := w.pick(ftnRec, func(ftnVar) bool { return true }); v != nil {
				return w.ref(v) + w.component(ftnInt), ftnIntBound
			}
		}

		v := w.pick(ftnInt, func(v ftnVar) bool { return v.bound == 0 && (len(v.dims) == 0 || depth > 0) })
		if v == nil {
			return "5", 5
		}

		return w.ref(v), ftnIntBound
	}

	a, x := w.integer(depth - 1)
	wrap := func(e string, b int64) (string, int64) {
		if b < ftnMost {
			return e, b
		}

		return "", 0
	}

	switch w.n(18) {
	case 0, 1, 2:
		b, y := w.integer(depth - 1)
		if e, n := wrap("("+a+" + "+b+")", x+y); e != "" {
			return e, n
		}
	case 3, 4:
		b, y := w.integer(depth - 1)
		if e, n := wrap("("+a+" - "+b+")", x+y); e != "" {
			return e, n
		}
	case 5, 6:
		k := int64([]int{1, 2, 3, 4, 8, 10, 0}[w.n(7)])
		if e, n := wrap("("+a+" * "+strconv.FormatInt(k, 10)+")", x*max(k, 1)); e != "" {
			return e, n
		}
	case 7:
		b, y := w.integer(depth - 1)
		if e, n := wrap("("+a+" * "+b+")", x*max(y, 1)); e != "" {
			return e, n
		}
	case 8, 9:
		k := []int{2, 3, 8, 10, 16, 31, 64}[w.n(7)]

		return "mod(" + a + ", " + strconv.Itoa(k) + ")", max(x, int64(k))
	case 10:
		return "(" + a + " / " + [...]string{"1", "2", "3", "4", "16", "(-5)"}[w.n(6)] + ")", x
	case 11:
		return [...]string{"abs", "-"}[w.n(2)] + "(" + a + ")", x
	case 12:
		b, y := w.integer(depth - 1)

		return [...]string{"max", "min"}[w.n(2)] + "(" + a + ", " + b + ")", max(x, y)
	case 13:
		if e := w.function(ftnInt); e != "" {
			return e, ftnIntBound
		}
	case 14:
		if w.one(2) {
			return "iand(" + a + ", 255)", 255
		}

		return "ishft(iand(" + a + ", 255), 2)", 1020
	case 15:
		d, y := w.float(depth-1, ftnDouble)
		if y < 1e9 {
			return "int(" + d + ")", int64(y) + 1
		}
	case 16:
		if v := w.pick(ftnChar, func(v ftnVar) bool { return len(v.dims) == 0 }); v != nil {
			k := strconv.Itoa(1 + w.n(6))
			if w.one(2) {
				return "ichar(" + v.name + "(" + k + ":" + k + "))", 255
			}

			return "index(" + v.name + ", " + w.constant(ftnChar) + ")", 6
		}
	case 17:
		if w.recFunc && w.calls && w.trips*40 < 3000 {
			w.work += 40 * w.trips

			return "rfn(mod(abs(" + a + "), 5), 3)", ftnIntBound
		}
	}

	return a, x
}

// float is a REAL (k is ftnReal) or REAL(8) expression and a bound on its
// size.
func (w *ftnWriter) float(depth int, k ftnKind) (string, float64) {
	exponent, convert := "", "real"
	if k == ftnDouble {
		exponent, convert = "d0", "dble"
	}

	if depth <= 0 || w.one(5) {
		switch w.n(7) {
		case 0, 1:
			c := [...]string{"0.5", "1.0", "2.0", "0.25", "3.0", "10.0", "-1.5"}[w.n(7)]
			v, _ := strconv.ParseFloat(c, 64)

			return c + exponent, max(v, -v)
		case 2:
			e, b := w.integer(0)

			return convert + "(" + e + ")", float64(b)
		case 3:
			other := ftnDouble + ftnReal - k
			if v := w.pick(other, func(ftnVar) bool { return true }); v != nil {
				return convert + "(" + w.ref(v) + ")", ftnFloatBound
			}
		case 4:
			if v := w.pick(ftnRec, func(ftnVar) bool { return true }); v != nil && k == ftnDouble {
				return w.ref(v) + "%x", ftnFloatBound
			}
		}

		v := w.pick(k, func(v ftnVar) bool { return len(v.dims) == 0 || depth > 0 })
		if v == nil {
			return "1.5" + exponent, 1.5
		}

		return w.ref(v), ftnFloatBound
	}

	a, x := w.float(depth-1, k)

	switch w.n(12) {
	case 0, 1, 2:
		b, y := w.float(depth-1, k)

		return "(" + a + " + " + b + ")", x + y
	case 3, 4:
		b, y := w.float(depth-1, k)

		return "(" + a + " - " + b + ")", x + y
	case 5, 6:
		c := [...]string{"0.5", "2.0", "-1.0", "0.25", "3.0"}[w.n(5)]

		return "(" + a + " * " + c + exponent + ")", x * 3
	case 7:
		b, y := w.float(depth-1, k)
		if x*y < 1e12 {
			return "(" + a + " * " + b + ")", x * y
		}
	case 8:
		b, _ := w.float(depth-1, k)

		return "(" + a + " / (abs(" + b + ") + 1.0" + exponent + "))", x
	case 9:
		return [...]string{"abs", "-"}[w.n(2)] + "(" + a + ")", x
	case 10:
		b, y := w.float(depth-1, k)

		return [...]string{"max", "min"}[w.n(2)] + "(" + a + ", " + b + ")", max(x, y)
	case 11:
		if e := w.function(k); e != "" {
			return e, ftnFloatBound
		}
	}

	return a, x
}

// logical is a LOGICAL expression.
func (w *ftnWriter) logical(depth int) string {
	if depth > 0 && w.one(3) {
		switch w.n(3) {
		case 0:
			return "(" + w.logical(depth-1) + " .and. " + w.logical(depth-1) + ")"
		case 1:
			return "(" + w.logical(depth-1) + " .or. " + w.logical(depth-1) + ")"
		}

		return "(.not. " + w.logical(depth-1) + ")"
	}

	switch w.n(9) {
	case 7:
		// Whether a number, of either sign, is even, odd, or a multiple of a
		// power of two: tests the optimizer makes of the number's low bits
		// (opt's ranges.go), and must make only where they say the same.
		a, _ := w.integer(1)

		return [...]string{
			"mod(" + a + ", 2) == 0", "mod(" + a + ", 2) /= 0", "mod(" + a + ", 2) == 1", "mod(" + a + ", 2) /= 1",
			"mod(" + a + ", 8) == 0", "mod(" + a + ", 16) /= 0", "mod(abs(" + a + "), 2) == 1", "mod(" + a + ", -4) == 0",
			"iand(" + a + ", 1) == 1", "iand(" + a + ", 1) /= 0", "mod(" + a + ", 2) == -1", "mod(abs(" + a + "), 64) < 32",
		}[w.n(12)]
	case 0, 1, 2:
		a, _ := w.integer(1)
		b, _ := w.integer(1)

		return a + " " + [...]string{"==", "/=", "<", "<=", ">", ">="}[w.n(6)] + " " + b
	case 3:
		a, _ := w.float(1, ftnDouble)
		b, _ := w.float(1, ftnDouble)

		return a + " " + [...]string{"<", "<=", ">", ">="}[w.n(4)] + " " + b
	case 4:
		a, _ := w.float(1, ftnReal)
		b, _ := w.float(0, ftnReal)

		return a + " " + [...]string{"<", ">"}[w.n(2)] + " " + b
	case 5:
		return w.character(1) + " " + [...]string{"==", "/=", "<", ">"}[w.n(4)] + " " + w.character(0)
	case 6:
		if e := w.function(ftnLogical); e != "" {
			return e
		}
	}

	if v := w.pick(ftnLogical, func(ftnVar) bool { return true }); v != nil {
		return w.ref(v)
	}

	return ".true."
}

// character is a CHARACTER expression, of any length.
func (w *ftnWriter) character(depth int) string {
	if depth > 0 && w.one(2) {
		switch w.n(3) {
		case 0:
			return w.character(depth-1) + " // " + w.character(depth-1)
		case 1:
			e, _ := w.integer(1)

			return "char(65 + mod(abs(" + e + "), 26))"
		case 2:
			if e := w.function(ftnChar); e != "" {
				return e
			}
		}
	}

	if w.one(4) {
		return w.constant(ftnChar)
	}

	if w.one(5) {
		if v := w.pick(ftnRec, func(ftnVar) bool { return true }); v != nil {
			return w.ref(v) + "%c"
		}
	}

	v := w.pick(ftnChar, func(ftnVar) bool { return true })
	if v == nil {
		return w.constant(ftnChar)
	}

	if w.one(3) {
		a := 1 + w.n(6)

		return w.ref(v) + "(" + strconv.Itoa(a) + ":" + strconv.Itoa(a+w.n(7-a)) + ")"
	}

	return w.ref(v)
}

// record is a TYPE(REC) expression: a variable, a constructor, or a
// function's value.
func (w *ftnWriter) record() string {
	switch w.n(5) {
	case 0:
		i, x := w.integer(1)
		d, y := w.float(1, ftnDouble)

		return "rec(" + w.bounded(ftnInt, i, float64(x)) + ", " + w.bounded(ftnDouble, d, y) + ", 'ABCDEF', (/ 1, " + strconv.Itoa(w.n(9)) + ", 3 /))"
	case 1, 2:
		if e := w.function(ftnRec); e != "" {
			return e
		}
	}

	if v := w.pick(ftnRec, func(ftnVar) bool { return true }); v != nil {
		return w.ref(v)
	}

	return w.constant(ftnRec)
}

// bounded is expression e of type k, whose size may be up to bound,
// brought within what a variable of the type is kept in.
func (w *ftnWriter) bounded(k ftnKind, e string, bound float64) string {
	switch {
	case k == ftnInt && bound >= ftnIntBound:
		return "mod(" + e + ", 100000)"
	case k == ftnWord && bound >= ftnWordBound:
		return "mod(" + e + ", 9000)"
	case k == ftnReal && bound >= ftnFloatBound:
		return "mod(" + e + ", 1.0e4)"
	case k == ftnDouble && bound >= ftnFloatBound:
		return "mod(" + e + ", 1.0d4)"
	}

	return e
}

// value is an expression of type k fit to store in a variable of the type.
func (w *ftnWriter) value(k ftnKind) string {
	switch k {
	case ftnInt, ftnWord:
		e, b := w.integer(1 + w.n(3))

		return w.bounded(k, e, float64(b))
	case ftnReal, ftnDouble:
		e, b := w.float(1+w.n(3), k)

		return w.bounded(k, e, b)
	case ftnLogical:
		return w.logical(2)
	case ftnChar:
		return w.character(2)
	}

	return w.record()
}

// function is a call of a function of a type, "" if there is none to call
// here.
func (w *ftnWriter) function(k ftnKind) string {
	if !w.calls {
		return ""
	}

	var list []ftnProc

	for _, p := range w.procs {
		if p.isFunc && p.returns == k && p.cost*w.trips < 3000 {
			list = append(list, p)
		}
	}

	if len(list) == 0 {
		return ""
	}

	p := list[w.n(len(list))]

	args := w.arguments(p)
	if args == "" {
		return ""
	}

	w.work += p.cost * w.trips

	return p.name + "(" + args + ")"
}

// arguments are a call's actual arguments. An argument the procedure may
// change is a variable no other argument names and that the procedure
// can't reach by another name; any other is an expression, and for an
// internal procedure one that can't be a variable (a variable would be
// passed by reference, and the procedure reaches its host's variables by
// name too).
func (w *ftnWriter) arguments(p ftnProc) string {
	args := make([]string, len(p.params))

	// No call within an argument: a function there could change what
	// another argument names.
	was := w.calls
	w.calls, w.args = false, true

	defer func() { w.calls, w.args = was, false }()

	// The expressions first, so that the variables can keep clear of them.
	for i, param := range p.params {
		if !param.fixed {
			continue
		}

		switch {
		case len(param.dims) > 0:
			if v := w.pick(param.kind, func(v ftnVar) bool { return len(v.dims) == 1 && v.dims[0] == param.dims[0] }); v != nil {
				args[i] = v.name
			}
		case p.internal && param.kind == ftnInt:
			e, _ := w.integer(1)
			args[i] = "mod(" + e + ", 1000) + " + strconv.Itoa(1+w.n(9))
		case p.internal:
			e, _ := w.float(1, ftnDouble)
			args[i] = "mod(" + e + ", 1.0d3) + 0.5d0"
		case param.kind == ftnWord:
			args[i] = "int(" + w.value(ftnWord) + ", 2)"
		case param.kind == ftnChar:
			// At least as long as the dummy argument, as the standard asks.
			args[i] = w.character(1) + " // 'PADDED'"
		default:
			args[i] = w.value(param.kind)
		}

		if args[i] == "" {
			return ""
		}
	}

	used := strings.Join(args, " ")

	for i, param := range p.params {
		if param.fixed {
			continue
		}

		v := w.pick(param.kind, func(v ftnVar) bool {
			if v.fixed || v.noPass || strings.Contains(used, v.name) {
				return false
			}

			if len(param.dims) > 0 {
				return len(v.dims) == 1 && v.dims[0] == param.dims[0]
			}

			return true
		})
		if v == nil {
			return ""
		}

		args[i] = v.name
		if len(param.dims) == 0 {
			args[i] = w.ref(v)
		}

		used += " " + v.name
	}

	return strings.Join(args, ", ")
}

// procedure writes a subroutine or a function: of the module (outer is the
// module's variables), or internal to the main program (outer is all the
// main program can name).
func (w *ftnWriter) procedure(outer []ftnVar, internal bool) {
	p := ftnProc{name: w.name("p"), isFunc: w.one(2), internal: internal}
	if p.isFunc {
		p.returns = ftnKind(w.n(int(ftnKinds)))
	}

	// The dummy arguments. A function's are INTENT(IN), so a call of one in
	// an expression changes nothing the expression names; an internal
	// procedure's are numbers passed by value.
	for range 1 + w.n(4) {
		k := ftnKind(w.n(int(ftnKinds)))
		v := ftnVar{name: w.name("a"), kind: k, fixed: p.isFunc || internal || w.one(3)}

		switch {
		case internal:
			v.kind = [...]ftnKind{ftnInt, ftnDouble}[w.n(2)]
		case (k == ftnInt || k == ftnDouble) && w.one(4):
			v.dims = []int{8}
		}

		p.params = append(p.params, v)
	}

	var names []string
	for _, v := range p.params {
		names = append(names, v.name)
	}

	kind, result := "subroutine", ""
	if p.isFunc {
		kind, result = "function", " result(fr)"
	}

	w.line("%s %s(%s)%s", kind, p.name, strings.Join(names, ", "), result)

	// The caller's state, put back when the procedure is written.
	scope, indent, inProc, trips, work, budget, loops, dos := w.scope, w.indent, w.inProc, w.trips, w.work, w.budget, w.loops, w.dos

	w.indent++
	w.scope = append([]ftnVar(nil), outer...)

	for _, v := range p.params {
		intent, bounds := "intent(inout)", ""
		if v.fixed {
			intent = "intent(in)"
		}

		if len(v.dims) > 0 {
			bounds = "(" + strconv.Itoa(v.dims[0]) + ")"
		}

		w.line("%s, %s :: %s%s", ftnTypes[v.kind], intent, v.name, bounds)
		w.scope = append(w.scope, v)
	}

	if p.isFunc {
		w.line("%s :: fr", ftnTypes[p.returns])
	}

	// The procedure's own variables: some set at each call, one counting
	// the calls (its initial value makes it SAVE'd), and two "carried",
	// which a call may read before setting, so that they hold what an
	// earlier call left: static storage, which starts as zeros.
	mark := len(w.scope)

	for range 2 + w.n(4) {
		w.declare(ftnKind(w.n(int(ftnRec)+1)), nil)
	}

	if w.one(2) {
		w.declare(ftnInt, []int{8})
	}

	locals := append([]ftnVar(nil), w.scope[mark:]...)

	w.line("integer :: ks = 0")
	w.line("integer :: lk1, lk2")
	w.line("integer :: zi1, zi2, zi3, zk1, zk2, zk3, zi, zj")
	w.scope = append(w.scope, ftnVar{name: "ks", kind: ftnInt}, ftnVar{name: "lk1", kind: ftnInt}, ftnVar{name: "lk2", kind: ftnInt})

	w.initialize(locals)
	w.line("ks = mod(ks + 1, 1000)")

	if p.isFunc {
		w.line("fr = %s", w.constant(p.returns))
	}

	// One carried variable is set only on some calls before the code reads
	// it; the other is only ever stepped.
	w.line("if (%s) lk1 = %s", w.logical(1), w.value(ftnInt))
	w.line("lk2 = mod(lk2 + lk1 + 1, 1000)")

	w.inProc, w.trips, w.work, w.budget = true, 1, 0, 12
	w.loops, w.dos = 0, 0
	w.block(3 + w.n(6))

	if p.isFunc {
		w.line("fr = %s", w.value(p.returns))
		w.line("priv(2) = mod(priv(2) + ks, 100000)")
	}

	w.indent--
	w.line("end %s %s", kind, p.name)

	p.cost = w.work + 10

	// Back to the caller's state, with one more procedure to call.
	w.scope, w.indent, w.inProc, w.trips, w.work, w.budget, w.loops, w.dos = scope, indent, inProc, trips, work, budget, loops, dos
	w.procs = append(w.procs, p)
}

// block writes n statements.
func (w *ftnWriter) block(n int) {
	for range n {
		w.statement()
	}
}

// statement writes one statement, simple or compound.
func (w *ftnWriter) statement() {
	w.work += w.trips

	compound := w.budget > 0 && w.loops < 3

	switch c := w.n(40); {
	case c < 3 && compound:
		w.doLoop()
	case c < 5 && compound:
		w.whileLoop()
	case c < 9 && compound:
		w.budget--
		w.line("if (%s) then", w.logical(2))
		w.nested(1 + w.n(3))

		if w.one(2) {
			w.line("else")
			w.nested(1 + w.n(3))
		}

		w.line("end if")
	case c < 10 && compound:
		w.budget--
		e, _ := w.integer(1)
		w.line("select case (mod(abs(%s), 5))", e)
		w.line("case (0)")
		w.nested(1 + w.n(2))
		w.line("case (1:2)")
		w.nested(1 + w.n(2))
		w.line("case default")
		w.nested(1 + w.n(2))
		w.line("end select")
	case c < 15:
		w.call()
	case c < 18:
		w.recordStatement()
	case c < 20:
		w.arrayStatement()
	case c < 21:
		w.characterStatement()
	case c < 22 && w.dos > 0:
		w.line("if (%s) %s", w.logical(1), [...]string{"exit", "cycle"}[w.n(2)])
	case c < 23 && w.inProc:
		w.line("if (%s) return", w.logical(1))
	case c < 24 && w.trips <= 4 && !w.inProc:
		i, _ := w.integer(1)
		d, _ := w.float(1, ftnDouble)
		w.line("print *, 'M', %s, %s, %s", i, d, w.character(0))
	default:
		w.assign()
	}
}

// nested writes n statements one level in.
func (w *ftnWriter) nested(n int) {
	w.indent++
	w.block(n)
	w.indent--
}

// assign writes an assignment to a variable, an element, or a component.
func (w *ftnWriter) assign() {
	k := [...]ftnKind{ftnInt, ftnInt, ftnInt, ftnInt, ftnWord, ftnReal, ftnDouble, ftnDouble, ftnLogical, ftnChar, ftnRec}[w.n(11)]

	dst := w.place(k)
	if dst == "" {
		return
	}

	// Often a place's own value stepped: what a loop does to an element.
	if (k == ftnInt || k == ftnDouble) && w.one(4) {
		if k == ftnInt {
			e, b := w.integer(1)
			w.line("%s = %s", dst, w.bounded(k, "("+dst+" + "+e+")", float64(b)+ftnIntBound))
		} else {
			e, b := w.float(1, k)
			w.line("%s = %s", dst, w.bounded(k, "("+dst+" + "+e+")", b+ftnFloatBound))
		}

		return
	}

	w.line("%s = %s", dst, w.value(k))
}

// doLoop writes a DO loop of a few trips, its variable read only inside.
func (w *ftnWriter) doLoop() {
	count := 2 + w.n(7)
	if w.trips*count > 400 {
		return
	}

	w.budget--
	v := ftnVar{name: "zi" + strconv.Itoa(w.loops+1), kind: ftnInt, fixed: true, bound: int64(count)}

	switch w.n(5) {
	case 0:
		w.line("do %s = %d, 1, -1", v.name, count)
	case 1:
		e, _ := w.integer(1)
		w.line("do %s = 1, min(%d, 1 + mod(abs(%s), %d))", v.name, count, e, count)
	case 2:
		v.bound = int64(2*count - 1)
		w.line("do %s = 1, %d, 2", v.name, 2*count-1)
	default:
		w.line("do %s = 1, %d", v.name, count)
	}

	scope, trips := w.scope, w.trips
	w.scope = append(append([]ftnVar(nil), scope...), v)
	w.trips *= count
	w.loops++
	w.dos++
	w.indent++

	if w.one(2) {
		w.elementStep(v.name)
	}

	w.block(1 + w.n(4))

	if w.one(4) {
		w.elementStep(v.name)
	}

	w.indent--
	w.dos--
	w.loops--
	w.scope, w.trips = scope, trips
	w.line("end do")
}

// elementStep writes, in a loop, a statement that steps one element of an
// array, its subscripts things the loop doesn't change: constants, and the
// variables of the DO loops around this one (current is this loop's own
// variable, "" if it has none). That is the element the optimizer holds in a
// register through the loop (opt's elements.go), when nothing else in the
// loop could be the same element. The statements around it are the writer's
// usual ones, which name the same arrays with subscripts of every kind, so
// some programs have an element that may be held and some one that may not;
// now and then a second statement here steps an element of the same array
// by a subscript that is computed, and so may or may not be the first.
func (w *ftnWriter) elementStep(current string) {
	k := [...]ftnKind{ftnInt, ftnInt, ftnInt, ftnDouble, ftnDouble, ftnReal, ftnWord}[w.n(7)]

	v := w.pick(k, func(v ftnVar) bool { return !v.fixed && len(v.dims) > 0 })
	if v == nil {
		return
	}

	var subs []string

	for _, d := range v.dims {
		outer := w.pick(ftnInt, func(o ftnVar) bool { return o.fixed && o.name != current && o.bound > 0 && o.bound <= int64(d) })

		if outer != nil && w.one(2) {
			subs = append(subs, outer.name)
		} else {
			subs = append(subs, strconv.Itoa(1+w.n(d)))
		}
	}

	step := func(dst string) {
		w.work += w.trips

		test := ""
		if w.one(5) {
			test = "if (" + w.logical(1) + ") "
		}

		if k == ftnInt || k == ftnWord {
			e, b := w.integer(1)
			w.line("%s%s = %s", test, dst, w.bounded(k, "("+dst+" + "+e+")", float64(b)+ftnIntBound))
		} else {
			e, b := w.float(1, k)
			w.line("%s%s = %s", test, dst, w.bounded(k, "("+dst+" + "+e+")", b+ftnFloatBound))
		}
	}

	step(v.name + "(" + strings.Join(subs, ", ") + ")")

	if w.one(4) {
		step(w.ref(v))
	}
}

// whileLoop writes a loop that counts its own trips: a DO WHILE, or a loop
// made with IF and GO TO. The counter steps at the top, so that a CYCLE
// can't keep the loop from ending.
func (w *ftnWriter) whileLoop() {
	count := 2 + w.n(5)
	if w.trips*count > 400 {
		return
	}

	w.budget--
	k := "zk" + strconv.Itoa(w.loops+1)
	trips := w.trips
	w.trips *= count
	w.loops++
	w.line("%s = 0", k)

	if w.one(2) {
		w.line("do while (%s < %d .and. %s)", k, count, w.logical(1))
		w.line("  %s = %s + 1", k, k)
		w.dos++
		w.indent++

		if w.one(2) {
			w.elementStep("")
		}

		w.block(1 + w.n(3))
		w.indent--
		w.dos--
		w.line("end do")
	} else {
		// EXIT and CYCLE here would be of a DO loop around this one, which
		// is allowed, and leaves this loop as it leaves that one's trip.
		w.label += 10
		label := w.label
		w.out.WriteString(strconv.Itoa(label) + " continue\n")
		w.line("%s = %s + 1", k, k)
		w.indent++

		if w.one(2) {
			w.elementStep("")
		}

		w.block(1 + w.n(3))
		w.indent--
		w.line("if (%s < %d) go to %d", k, count, label)
	}

	w.loops--
	w.trips = trips
}

// call writes a CALL of a subroutine.
func (w *ftnWriter) call() {
	if !w.calls {
		w.assign()

		return
	}

	var list []ftnProc

	for _, p := range w.procs {
		if !p.isFunc && p.cost*w.trips < 3000 {
			list = append(list, p)
		}
	}

	if len(list) == 0 {
		w.assign()

		return
	}

	p := list[w.n(len(list))]

	args := w.arguments(p)
	if args == "" {
		w.assign()

		return
	}

	w.work += p.cost * w.trips
	w.line("call %s(%s)", p.name, args)
}

// recordStatement writes an assignment of a whole record: a variable's, an
// element's, a function's value (sometimes to one of the function's own
// arguments), or a record of records'.
func (w *ftnWriter) recordStatement() {
	dst := w.place(ftnRec)
	if dst == "" {
		w.assign()

		return
	}

	switch w.n(6) {
	case 0:
		if w.boxes {
			s := w.subscript(3)

			switch w.n(7) {
			case 0:
				w.line("bx1%%r(%s) = %s", s, w.record())
			case 1:
				w.line("%s = bx2%%r(%s)", dst, s)
			case 2:
				w.line("bx2 = bx1")
			case 3:
				// A field of the hidden record, then an element of its
				// array chosen by a subscript, with no read of the record
				// between: the second store changes one element, and the
				// first must still be there.
				w.line("hd1%%n = mod(hd2%%n + %d, 1000)", 1+w.n(9))
				w.line("hd1%%m(%s) = hd2%%m(1) + %d", s, w.n(5))
			case 4:
				w.line("hd1%%x = hd2%%x + 0.5d0")
				w.line("hd1%%m(%s) = mod(hd2%%m(%s) + %d, 1000)", s, w.subscript(3), 1+w.n(9))
			case 5:
				w.line("hd2 = hd1")
				w.line("hd1%%c(%d:%d) = 'Q'", 1+w.n(6), 6)
				w.line("hd1%%m(%s) = hd2%%n", s)
			default:
				w.line("bx1%%r(%s) = bx2%%r(%s)", s, w.subscript(3))
			}

			return
		}
	case 1:
		// A function's value assigned to what the function is given: a
		// variable the function can't reach by another name.
		if v := w.pick(ftnRec, func(v ftnVar) bool { return !v.fixed && !v.noPass }); v != nil {
			dst = w.ref(v)
		} else {
			break
		}

		for _, p := range w.procs {
			if p.isFunc && p.returns == ftnRec && p.cost*w.trips < 3000 && len(p.params) > 0 && p.params[0].kind == ftnRec && w.calls {
				args := w.arguments(p)
				if args == "" || strings.Contains(args, dst) {
					break
				}

				rest := ""
				if at := w.topComma(args); at >= 0 {
					rest = args[at:]
				}

				w.work += p.cost * w.trips
				w.line("%s = %s(%s%s)", dst, p.name, dst, rest)

				return
			}
		}
	}

	w.line("%s = %s", dst, w.record())
}

// topComma is where the first argument of a list ends: its first comma
// outside parentheses, -1 if it has one argument.
func (w *ftnWriter) topComma(args string) int {
	depth := 0

	for i, c := range args {
		switch c {
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				return i
			}
		}
	}

	return -1
}

// arrayStatement writes a statement on a whole array or its sections.
func (w *ftnWriter) arrayStatement() {
	k := [...]ftnKind{ftnInt, ftnInt, ftnDouble}[w.n(3)]
	whole := func(v ftnVar) bool { return len(v.dims) == 1 && !v.fixed }

	a := w.pick(k, whole)
	if a == nil {
		w.assign()

		return
	}

	b := w.pick(k, func(v ftnVar) bool { return len(v.dims) == 1 && v.dims[0] == a.dims[0] })
	n := a.dims[0]
	wrap, one := "100000", strconv.Itoa(1+w.n(9))

	if k == ftnDouble {
		wrap, one = "1.0d4", [...]string{"0.5d0", "1.0d0", "2.5d0"}[w.n(3)]
	}

	switch w.n(7) {
	case 0:
		w.line("%s = mod(%s + %s, %s)", a.name, a.name, one, wrap)
	case 1:
		// A section assigned from one of the same array that overlaps it.
		if w.one(2) {
			w.line("%s(2:%d) = %s(1:%d)", a.name, n, a.name, n-1)
		} else {
			w.line("%s(1:%d) = %s(2:%d)", a.name, n-1, a.name, n)
		}
	case 2:
		h := n / 2
		w.line("%s(1:%d) = mod(%s(%d:%d) + %s, %s)", a.name, h, b.name, h+1, 2*h, one, wrap)
	case 3:
		w.line("where (%s > %s) %s = %s - %s", a.name, one, a.name, a.name, one)
	case 4:
		if dst := w.place(k); dst != "" {
			w.line("%s = mod(sum(%s), %s)", dst, b.name, wrap)
		}
	case 5:
		if dst := w.place(k); dst != "" {
			w.line("%s = %s(%s)", dst, [...]string{"maxval", "minval"}[w.n(2)], b.name)
		}
	default:
		if dst := w.place(ftnInt); dst != "" {
			w.line("%s = count(%s > %s)", dst, b.name, one)
		}
	}
}

// characterStatement writes an assignment to a substring, sometimes from
// the same variable's characters beside it.
func (w *ftnWriter) characterStatement() {
	v := w.pick(ftnChar, func(v ftnVar) bool { return !v.fixed && len(v.dims) == 0 })
	if v == nil {
		w.assign()

		return
	}

	switch w.n(3) {
	case 0:
		w.line("%s(2:5) = %s(1:4)", v.name, v.name)
	case 1:
		w.line("%s(1:3) = %s(3:5)", v.name, v.name)
	default:
		a := 1 + w.n(6)
		w.line("%s(%d:%d) = %s", v.name, a, a+w.n(7-a), w.character(1))
	}
}
