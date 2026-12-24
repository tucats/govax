package console

import (
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/testproc"
)

// Programs written at random, each compiled with /NOOPTIMIZE and with
// /OPTIMIZE, which must print the same (docs/planning/PHASE-205 - PLI
// performance.md, Decision 6). The corpus holds the compiler to PL/I's
// rules; this holds the optimizer to the compiler, over combinations of
// loops, subscripts, aliased parameters, up-level variables, ON-units, and
// GOTOs that no one would write by hand.
//
// A program (pliWriter) is a main procedure with variables of each type
// the optimizer has forms for, a few internal procedures that take them by
// reference and change them up-level too, and statements over them. The
// writer keeps a bound on the size of every value, wrapping one that could
// grow with MOD, so that nothing overflows but where a program means it
// to: a statement that overflows or divides by zero on some trip, with an
// ON-unit that prints what it can see and goes to a label.
//
// GOVAX_PLI_RANDOM=n runs n programs rather than pliRandomPrograms, and
// GOVAX_PLI_SEED=s starts at program s: a program is its number, so a
// failure's number writes it again. GOVAX_PLI_KEEP=dir keeps each program
// and what it printed.

// pliRandomPrograms is how many programs a plain go test runs.
const pliRandomPrograms = 64

// TestPLIOptimizerRandom runs random programs both ways, in shards.
func TestPLIOptimizerRandom(t *testing.T) {
	testproc.Parallel(t)

	count, first := pliRandomPrograms, 1
	if n, err := strconv.Atoi(os.Getenv("GOVAX_PLI_RANDOM")); err == nil {
		count = n
	}

	if n, err := strconv.Atoi(os.Getenv("GOVAX_PLI_SEED")); err == nil {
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
				source := writePLIProgram(uint64(n))
				name := "RND" + strconv.Itoa(n)

				if dir := os.Getenv("GOVAX_PLI_KEEP"); dir != "" {
					_ = os.WriteFile(dir+"/"+strings.ToLower(name)+".pli", []byte(source), 0o644)
				}

				var printed [2]string

				for i, mode := range optimizerModes {
					if _, err := c.ContainerSession.CreateRecordFile(rms.FileLocation{Name: "DUA1:[000000]" + name + ".PLI"},
						rms.TextRecords, splitSource(source)); err != nil {
						t.Fatal(err)
					}

					buf.Reset()

					for _, command := range []string{"PLI" + mode.qualifier + " ", "LINK "} {
						// A command that fails has written its messages, and
						// its error is only that it did.
						if err := d.Dispatch(command + name); err != nil {
							t.Fatalf("%s%s failed (%v):\n%s", command, name, err, buf.String())
						}

						if out := buf.String(); out != "" {
							t.Fatalf("%s%s said:\n%s\nof:\n%s", command, name, out, source)
						}
					}

					printed[i], _ = countedRun(t, d, c, buf, name)

					// The volume has no room for a shard's files at once.
					shareFindRun(t, d, "DELETE "+name+".*;*")
				}

				if dir := os.Getenv("GOVAX_PLI_KEEP"); dir != "" {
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

// pliKind is a type of the writer's variables.
type pliKind int

const (
	pliLong pliKind = iota // FIXED BINARY(31)
	pliWord                // FIXED BINARY(15)
	pliF                   // FLOAT BINARY(24)
	pliD                   // FLOAT BINARY(53)
	pliBit                 // BIT(1) ALIGNED
	pliChar                // CHARACTER(6)
	pliVary                // CHARACTER(12) VARYING
	pliDec                 // FIXED DECIMAL(9,2)
	pliKinds
)

var pliTypes = [...]string{"FIXED BINARY(31)", "FIXED BINARY(15)", "FLOAT BINARY(24)", "FLOAT BINARY(53)", "BIT(1) ALIGNED", "CHARACTER(6)", "CHARACTER(12) VARYING", "FIXED DECIMAL(9,2)"}

// The bounds a variable's value is kept in.
const (
	pliLongBound  = 100_000
	pliWordBound  = 9_000
	pliFloatBound = 10_000
	pliMost       = 2_000_000_000
)

// pliVar is a variable a program may use: its bounds, if it is an array
// (each from 1), and whether a statement may store in it.
type pliVar struct {
	name  string
	kind  pliKind
	dims  []int
	fixed bool  // a DO variable: read only
	bound int64 // of a DO variable
}

// pliProc is an internal procedure or function.
type pliProc struct {
	name    string
	params  []pliVar
	returns pliKind
	isFunc  bool
	cost    int
}

// pliWriter writes one program.
type pliWriter struct {
	r      *rand.Rand
	out    strings.Builder
	indent int

	scope []pliVar  // what the code being written can name
	procs []pliProc // what it can call
	next  int       // numbers names

	loops  int  // how deep in loops
	trips  int  // about how many times the code being written runs
	inProc bool // in an internal procedure: RETURN is no way out of main
	onUnit bool // the program has an ON-unit, so a statement may raise
	calls  bool // an expression may call a function
	budget int  // how many more statements this procedure may have groups in
	deeps  int  // how many deep expressions (deep) the program has
}

func (w *pliWriter) n(n int) int          { return w.r.IntN(n) }
func (w *pliWriter) one(in int) bool      { return w.r.IntN(in) == 0 }
func (w *pliWriter) name(p string) string { w.next++; return p + strconv.Itoa(w.next) }

// line writes a line, broken at a blank where it would be long.
func (w *pliWriter) line(format string, args ...any) {
	text := strings.Repeat("  ", min(w.indent, 10)) + fmt.Sprintf(format, args...)

	for len(text) > 100 {
		at := strings.LastIndexByte(text[:100], ' ')
		if strings.TrimSpace(text[:max(at, 0)]) == "" {
			break
		}

		w.out.WriteString(text[:at] + "\n")
		text = "    " + text[at+1:]
	}

	w.out.WriteString(text + "\n")
}

// writePLIProgram is program number seed.
func writePLIProgram(seed uint64) string {
	w := &pliWriter{r: rand.New(rand.NewPCG(seed, 205)), trips: 1, calls: true}
	name := "RND" + strconv.FormatUint(seed, 10)
	w.line("%s: PROCEDURE OPTIONS(MAIN);", name)
	w.indent = 1
	w.onUnit = w.one(2)

	// The main procedure's variables.
	for k := range pliKinds {
		for range 1 + w.n(3) {
			w.declare(k, nil, w.one(5))
		}
	}

	for _, k := range []pliKind{pliLong, pliLong, pliWord, pliF, pliD, pliBit, pliChar, pliDec} {
		if k == pliLong || w.one(2) {
			w.declare(k, []int{8}, w.one(4))
		}

		if w.one(3) && k != pliBit {
			w.declare(k, []int{6, 7}, w.one(4))
		}
	}

	w.line("DECLARE 1 REC(8), 2 RL FIXED BINARY(31), 2 RW FIXED BINARY(15), 2 RC CHARACTER(6), 2 RD FLOAT BINARY(53);")
	w.line("DECLARE 1 NODE BASED(P), 2 NL FIXED BINARY(31), 2 NW FIXED BINARY(15), 2 NF FLOAT BINARY(24), 2 NEXT POINTER;")
	w.line("DECLARE (P, Q, PTRS(4)) POINTER;")
	w.line("DECLARE (ZI, ZJ, BIG) FIXED BINARY(31), BIGW FIXED BINARY(15);")
	globals := slices.Clone(w.scope)

	w.initialize(globals)
	w.line("DO ZI = 1 TO 8; REC(ZI).RL = ZI * 11; REC(ZI).RW = ZI; REC(ZI).RC = 'R'; REC(ZI).RD = ZI; END;")
	w.line("DO ZI = 1 TO 4; ALLOCATE NODE SET(P); PTRS(ZI) = P; P->NL = ZI * 5; P->NW = ZI; P->NF = ZI; END;")
	w.line("DO ZI = 1 TO 3; PTRS(ZI)->NEXT = PTRS(ZI + 1); END; PTRS(4)->NEXT = PTRS(1);")
	w.line("P = PTRS(1); Q = PTRS(3); BIG = 1; BIGW = 1;")

	w.scope = append(w.scope,
		pliVar{name: "REC(%).RL", kind: pliLong, dims: []int{8}}, pliVar{name: "REC(%).RW", kind: pliWord, dims: []int{8}},
		pliVar{name: "REC(%).RC", kind: pliChar, dims: []int{8}}, pliVar{name: "REC(%).RD", kind: pliD, dims: []int{8}},
		pliVar{name: "P->NL", kind: pliLong}, pliVar{name: "Q->NL", kind: pliLong}, pliVar{name: "P->NW", kind: pliWord},
		pliVar{name: "P->NEXT->NL", kind: pliLong}, pliVar{name: "Q->NF", kind: pliF}, pliVar{name: "PTRS(%)->NL", kind: pliLong, dims: []int{4}})
	globals2 := slices.Clone(w.scope)

	// The internal procedures, each calling only those before it (and
	// itself, to a depth), written after main's statements.
	main := w.out.String()
	w.out.Reset()

	for range 1 + w.n(4) {
		w.procedure(globals2)
	}

	procedures := w.out.String()
	w.out.Reset()
	w.scope, w.inProc = globals2, false

	if w.onUnit {
		w.line("ON FIXEDOVERFLOW BEGIN; PUT SKIP LIST('OVER', BIG, BIGW, %s); GOTO RECOVER; END;", w.anyScalars(3))
		w.line("ON ZERODIVIDE BEGIN; PUT SKIP LIST('ZERO', %s); GOTO RECOVER; END;", w.anyScalars(3))
	}

	w.budget = 50
	w.block(5 + w.n(8))

	if w.onUnit {
		w.raise()
		w.line("RECOVER:")
		w.line("REVERT FIXEDOVERFLOW; REVERT ZERODIVIDE;")
		w.onUnit, w.budget = false, 10
		w.block(2 + w.n(3))
	}

	w.show(globals)
	w.line("PUT SKIP LIST(BIG, BIGW, P->NL, Q->NL, P->NW, Q->NF);")
	w.line("DO ZI = 1 TO 8; PUT SKIP LIST(REC(ZI).RL, REC(ZI).RW, REC(ZI).RC, REC(ZI).RD); END;")
	w.line("PUT SKIP LIST('THE END');")

	return main + w.out.String() + procedures + "END " + name + ";\n"
}

// declare declares a variable and puts it in scope.
func (w *pliWriter) declare(k pliKind, dims []int, static bool) {
	v := pliVar{name: w.name([...]string{"L", "W", "F", "D", "B", "C", "V", "E"}[k]), kind: k, dims: dims}
	bounds, storage := "", ""

	if len(dims) > 0 {
		var list []string
		for _, d := range dims {
			list = append(list, strconv.Itoa(d))
		}

		bounds = "(" + strings.Join(list, ",") + ")"
	}

	if static {
		storage = " STATIC"
	}

	w.line("DECLARE %s%s %s%s;", v.name, bounds, pliTypes[k], storage)
	w.scope = append(w.scope, v)
}

// initialize gives every variable a value.
func (w *pliWriter) initialize(vars []pliVar) {
	for _, v := range vars {
		value := w.constant(v.kind)

		switch len(v.dims) {
		case 0:
			w.line("%s = %s;", v.name, value)
		case 1:
			w.line("DO ZI = 1 TO %d; %s(ZI) = %s; END;", v.dims[0], v.name, w.indexed(v.kind, "ZI"))
		case 2:
			w.line("DO ZI = 1 TO %d; DO ZJ = 1 TO %d; %s(ZI, ZJ) = %s; END; END;", v.dims[0], v.dims[1], v.name, w.indexed(v.kind, "ZI * 10 + ZJ"))
		}
	}
}

// indexed is an array element's first value, from its subscript.
func (w *pliWriter) indexed(k pliKind, i string) string {
	switch k {
	case pliBit:
		return "(MOD(" + i + ", 3) = 1)"
	case pliChar, pliVary:
		return w.constant(k)
	case pliDec:
		return "DECIMAL(" + i + ", 5) * 1.5"
	}

	return i + " * " + strconv.Itoa(1+w.n(20)) + " - " + strconv.Itoa(w.n(50))
}

// constant is a constant of a type, small.
func (w *pliWriter) constant(k pliKind) string {
	switch k {
	case pliBit:
		return [...]string{"'0'B", "'1'B"}[w.n(2)]
	case pliChar, pliVary:
		return "'" + "ABCAABXYZ  ACB"[w.n(6):][:1+w.n(6)] + "'"
	case pliDec:
		return [...]string{"0", "1.25", "-3.5", "100", "12.34"}[w.n(5)]
	case pliF, pliD:
		return [...]string{"0", "1", "0.5E0", "2.25E0", "-3E0", "0.1E0", "100"}[w.n(7)]
	}

	return [...]string{"0", "1", "2", "3", "8", "-1", "7", "64", "100", "255", "1000"}[w.n(11)]
}

// show prints variables, arrays whole.
func (w *pliWriter) show(vars []pliVar) {
	for _, v := range vars {
		if len(v.dims) == 2 {
			w.line("DO ZI = 1 TO %d; PUT SKIP LIST(%s(ZI, 1), %s(ZI, 3), %s(ZI, 7)); END;", v.dims[0], v.name, v.name, v.name)

			continue
		}

		w.line("PUT SKIP LIST('%s', %s);", v.name, v.name)
	}
}

// anyScalars is a list of n scalars in scope.
func (w *pliWriter) anyScalars(n int) string {
	var list []string

	for range n {
		list = append(list, w.scalar(pliKind(w.n(int(pliKinds)))))
	}

	return strings.Join(list, ", ")
}

// scalar is a scalar variable of a type, or a constant if there is none.
func (w *pliWriter) scalar(k pliKind) string {
	if v := w.pick(k, func(v pliVar) bool { return len(v.dims) == 0 }); v != nil {
		return v.name
	}

	return w.constant(k)
}

// pick is a variable in scope of a type that ok accepts, nil if none.
func (w *pliWriter) pick(k pliKind, ok func(pliVar) bool) *pliVar {
	var list []pliVar

	for _, v := range w.scope {
		if v.kind == k && ok(v) {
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
func (w *pliWriter) ref(v *pliVar) string {
	if len(v.dims) == 0 {
		return v.name
	}

	var subs []string
	for _, d := range v.dims {
		subs = append(subs, w.subscript(d))
	}

	list := strings.Join(subs, ", ")
	if strings.Contains(v.name, "%") {
		return strings.Replace(v.name, "%", list, 1)
	}

	return v.name + "(" + list + ")"
}

// subscript is an expression from 1 to n.
func (w *pliWriter) subscript(n int) string {
	if v := w.pick(pliLong, func(v pliVar) bool { return v.fixed && v.bound <= int64(n) }); v != nil && !w.one(4) {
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

	return "MOD(" + e + ", " + strconv.Itoa(n) + ") + 1"
}

// integer is a FIXED BINARY expression and a bound on its size and every
// intermediate's.
func (w *pliWriter) integer(depth int) (string, int64) {
	if depth <= 0 || w.one(5) {
		switch w.n(8) {
		case 0, 1:
			k := []int64{0, 1, 2, 3, 4, 7, 8, 10, 16, 40, 100, 1000}[w.n(12)]

			return strconv.FormatInt(k, 10), k
		case 2, 3:
			if v := w.pick(pliWord, func(pliVar) bool { return true }); v != nil {
				return w.ref(v), pliWordBound
			}
		case 4, 5:
			if v := w.pick(pliLong, func(v pliVar) bool { return v.fixed }); v != nil {
				return v.name, v.bound
			}
		}

		v := w.pick(pliLong, func(v pliVar) bool { return !v.fixed && (len(v.dims) == 0 || depth > 0) })
		if v == nil {
			return "5", 5
		}

		return w.ref(v), pliLongBound
	}

	a, x := w.integer(depth - 1)
	wrap := func(e string, b int64) (string, int64) {
		if b < pliMost {
			return e, b
		}

		return "", 0
	}

	switch w.n(14) {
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
		k := []int{2, 3, 8, 10, 16, 31}[w.n(6)]

		return "MOD(" + a + ", " + strconv.Itoa(k) + ")", max(x, int64(k))
	case 10:
		return "DIVIDE(" + a + ", " + strconv.Itoa([]int{1, 2, 3, 4, 16, -5}[w.n(6)]) + ", 31)", x
	case 11:
		return [...]string{"ABS", "-"}[w.n(2)] + "(" + a + ")", x
	case 12:
		b, y := w.integer(depth - 1)

		return [...]string{"MAX", "MIN"}[w.n(2)] + "(" + a + ", " + b + ")", max(x, y)
	case 13:
		if e := w.function(pliLong); e != "" {
			return e, pliLongBound
		}
	}

	return a, x
}

// function is a call of a function of a type, "" if there is none to call
// here.
func (w *pliWriter) function(k pliKind) string {
	if !w.calls {
		return ""
	}

	var list []pliProc

	for _, p := range w.procs {
		if p.isFunc && p.returns == k && p.cost*w.trips < 3000 {
			list = append(list, p)
		}
	}

	if len(list) == 0 {
		return ""
	}

	p := list[w.n(len(list))]

	return p.name + "(" + w.arguments(p) + ")"
}

// arguments are a call's: a variable, passed by reference, where there is
// one, or an expression.
func (w *pliWriter) arguments(p pliProc) string {
	var args []string

	was := w.calls
	w.calls = false

	defer func() { w.calls = was }()

	for _, param := range p.params {
		if param.name == "DEEP" {
			args = append(args, strconv.Itoa(w.n(4)))

			continue
		}

		if v := w.pick(param.kind, func(v pliVar) bool {
			return !v.fixed && slices.Equal(v.dims, param.dims) && !strings.Contains(v.name, "%")
		}); v != nil {
			args = append(args, v.name)

			continue
		}

		if v := w.pick(param.kind, func(v pliVar) bool { return !v.fixed && len(param.dims) == 0 }); v != nil && !w.one(3) {
			args = append(args, w.ref(v))

			continue
		}

		// Dummy arguments: a constant of the parameter's type.
		args = append(args, "("+w.scalar(param.kind)+")")
	}

	return strings.Join(args, ", ")
}

// long is an integer expression kept to a variable's bound.
func (w *pliWriter) long(depth int, bound int64) string {
	e, b := w.integer(depth)
	if b > bound {
		return "MOD(" + e + ", " + strconv.FormatInt(bound-1, 10) + ")"
	}

	return e
}

// deep is an integer expression that is a balanced tree of sums and
// differences levels deep, each leaf a small expression of its own, at
// most 1,000: one that holds a value in a register at every level while
// the other side is computed, so that the deepest have more values waiting
// than there are registers and the compiler must compute parts of them
// into the frame first (codegen's fit.go). Its value is at most 64,000.
// A program has two at most (deeps): each is a few hundred instructions,
// and a block of them would be farther across than a branch reaches.
func (w *pliWriter) deep(levels int) string {
	if levels == 0 {
		return w.long(w.n(2), 1000)
	}

	return "(" + w.deep(levels-1) + [...]string{" + ", " - "}[w.n(2)] + w.deep(levels-1) + ")"
}

// float is a floating expression and a bound on it.
func (w *pliWriter) float(k pliKind, depth int) (string, float64) {
	if depth <= 0 || w.one(5) {
		if w.one(3) {
			return w.constant(k), 100
		}

		if v := w.pick(k, func(pliVar) bool { return true }); v != nil {
			return w.ref(v), pliFloatBound
		}

		return "1.5E0", 2
	}

	a, x := w.float(k, depth-1)
	b, y := w.float(k, depth-1)

	switch w.n(9) {
	case 0, 1, 2:
		return "(" + a + " + " + b + ")", x + y
	case 3, 4:
		return "(" + a + " - " + b + ")", x + y
	case 5, 6:
		if x*y < 1e12 {
			return "(" + a + " * " + b + ")", x*y + 1
		}
	case 7:
		return "ABS(" + a + ")", x
	case 8:
		e, n := w.integer(1)

		return "(" + a + " + " + e + ")", x + float64(n)
	}

	return a, x
}

// condition is a test.
func (w *pliWriter) condition(depth int) string {
	rel := func() string { return " " + [...]string{"=", "^=", "<", "<=", ">", ">="}[w.n(6)] + " " }

	if depth > 0 && w.one(3) {
		return "(" + w.condition(depth-1) + [...]string{" & ", " | "}[w.n(2)] + w.condition(depth-1) + ")"
	}

	switch w.n(10) {
	case 6:
		return "(" + w.scalar(pliDec) + rel() + w.constant(pliDec) + ")"
	case 0:
		return w.scalar(pliBit)
	case 1:
		if v := w.pick(pliBit, func(pliVar) bool { return true }); v != nil {
			return "^" + w.ref(v)
		}
	case 2:
		return "(" + w.scalar(pliChar) + rel() + w.constant(pliChar) + ")"
	case 3:
		a, _ := w.float(pliF, 1)
		b, _ := w.float(pliF, 0)

		return "(" + a + rel() + b + ")"
	case 4:
		a, _ := w.float(pliD, 1)

		return "(" + a + rel() + "0)"
	case 5:
		if e := w.function(pliBit); e != "" {
			return e
		}
	}

	a, _ := w.integer(1)
	b, _ := w.integer(w.n(2))

	return "(" + a + rel() + b + ")"
}

// assign is an assignment to a variable of any type.
func (w *pliWriter) assign() {
	k := []pliKind{pliLong, pliLong, pliLong, pliLong, pliWord, pliWord, pliF, pliD, pliD, pliBit, pliChar, pliVary, pliDec}[w.n(13)]

	v := w.pick(k, func(v pliVar) bool { return !v.fixed })
	if v == nil {
		return
	}

	to := w.ref(v)

	switch k {
	case pliLong:
		if w.deeps < 2 && w.one(8) {
			w.deeps++
			w.line("%s = MOD(%s, %d);", to, w.deep(3+w.n(4)), pliLongBound-3)
		} else if w.one(3) {
			w.line("%s = MOD(%s + %s, %d);", to, to, w.long(2, pliLongBound), pliLongBound-3)
		} else {
			w.line("%s = %s;", to, w.long(3, pliLongBound))
		}
	case pliWord:
		if w.one(3) {
			w.line("%s = MOD(%s + %s, %d);", to, to, w.long(1, pliWordBound), pliWordBound-3)
		} else {
			w.line("%s = %s;", to, w.long(2, pliWordBound))
		}
	case pliF, pliD:
		e, b := w.float(k, 2)
		if b > pliFloatBound {
			e += " * " + strconv.FormatFloat(pliFloatBound/b/2, 'E', 3, 64)
		}

		w.line("%s = %s;", to, e)
	case pliBit:
		w.line("%s = %s;", to, w.condition(1))
	case pliChar, pliVary:
		w.text(to, k)
	case pliDec:
		from := w.constant(pliDec)
		if v := w.pick(pliDec, func(pliVar) bool { return true }); v != nil {
			from = w.ref(v)
		}

		if w.one(3) {
			w.line("%s = DECIMAL(%s, 9) + %s;", to, w.long(1, pliLongBound), w.constant(pliDec))
		} else {
			w.line("%s = 0.5 * %s + %s;", to, from, w.constant(pliDec))
		}
	}
}

// text is an assignment to a string.
func (w *pliWriter) text(to string, k pliKind) {
	other := w.scalar([...]pliKind{pliChar, pliVary}[w.n(2)])

	switch w.n(5) {
	case 0:
		w.line("%s = %s;", to, other)
	case 1:
		w.line("%s = SUBSTR(%s, %d, %d);", to, w.scalar(pliChar), 1+w.n(3), 1+w.n(3))
	case 2:
		w.line("%s = SUBSTR(%s, 1, 2) || %s;", to, w.scalar(pliChar), other)
	case 3:
		if k == pliChar {
			w.line("SUBSTR(%s, %s, 1) = BYTE(65 + %s);", to, w.subscript(6), strings.TrimSuffix(w.subscript(9), " + 1"))

			return
		}

		w.line("%s = %s;", to, w.constant(k))
	case 4:
		w.line("%s = TRANSLATE(%s, 'BC', 'AB');", to, w.scalar(pliChar))
	}
}

// block writes n statements.
func (w *pliWriter) block(n int) {
	w.indent++
	for range n {
		w.statement()
	}
	w.indent--
}

// statement writes one.
func (w *pliWriter) statement() {
	w.budget--
	if w.budget < 0 {
		w.assign()

		return
	}

	switch w.n(16) {
	case 0, 1:
		w.line("IF %s THEN DO;", w.condition(2))
		w.block(1 + w.n(3))

		if w.one(2) {
			w.line("END; ELSE DO;")
			w.block(1 + w.n(2))
		}

		w.line("END;")
	case 2, 3, 4, 5:
		if w.loops < 3 && w.trips < 400 {
			w.loop()

			return
		}

		w.assign()
	case 6:
		w.line("SELECT (%s);", w.long(1, pliLongBound))
		for k := range 1 + w.n(3) {
			w.line("WHEN (%d) DO;", k*(1+w.n(3)))
			w.block(1 + w.n(2))
			w.line("END;")
		}
		w.line("OTHERWISE DO;")
		w.block(1)
		w.line("END; END;")
	case 7:
		if w.trips <= 12 {
			w.line("PUT SKIP LIST(%s);", w.anyScalars(1+w.n(3)))

			return
		}

		w.assign()
	case 8, 9:
		for _, i := range w.r.Perm(len(w.procs)) {
			if p := w.procs[i]; !p.isFunc && p.cost*w.trips < 3000 {
				w.line("CALL %s(%s);", p.name, w.arguments(p))

				return
			}
		}

		w.assign()
	case 10:
		// A forward GOTO, round a few statements.
		label := w.name("LAB")
		w.line("IF %s THEN GOTO %s;", w.condition(1), label)
		w.block(1 + w.n(2))
		w.line("%s:;", label)
	case 11:
		if !w.inProc {
			w.line("%s = PTRS(%s);", [...]string{"P", "Q"}[w.n(2)], w.subscript(4))

			return
		}

		w.assign()
	case 12:
		if w.onUnit {
			w.raise()

			return
		}

		w.assign()
	default:
		w.assign()
	}
}

// raise is a loop that overflows or divides by zero on some trip.
func (w *pliWriter) raise() {
	i := w.name("I")
	w.line("DECLARE %s FIXED BINARY(31);", i)
	w.line("DO %s = 1 TO %d;", i, 4+w.n(12))

	was := w.scope
	w.scope = append(slices.Clone(w.scope), pliVar{name: i, kind: pliLong, fixed: true, bound: 16})
	w.loops, w.trips = w.loops+1, w.trips*10
	w.assign()

	switch w.n(3) {
	case 0:
		w.line("BIG = BIG * %d;", 5+w.n(9))
	case 1:
		w.line("BIGW = BIGW * %d;", 2+w.n(5))
	case 2:
		w.line("BIG = DIVIDE(1000, %s - %d, 31);", i, 2+w.n(8))
	}

	w.assign()
	w.loops, w.trips, w.scope = w.loops-1, w.trips/10, was
	w.line("END;")
}

// loop writes a DO group with a variable of its own, or a DO WHILE.
func (w *pliWriter) loop() {
	i := w.name("I")
	was, wasTrips := w.scope, w.trips
	n := []int{4, 5, 6, 6, 7, 8}[w.n(6)]
	kind := pliTypes[pliLong]
	v := pliVar{name: i, kind: pliLong, fixed: true, bound: int64(n)}

	// A word's DO variable reads as a longword's does.
	if w.one(4) {
		kind = pliTypes[pliWord]
	}

	// A begin block now and then, a frame of its own under the loop's.
	begin := w.one(10)
	if begin {
		w.line("BEGIN;")
	}

	w.line("DECLARE %s %s;", i, kind)

	head := ""

	switch w.n(7) {
	case 0:
		head = fmt.Sprintf("DO %s = %d TO 1 BY -1", i, n)
	case 1:
		head = fmt.Sprintf("DO %s = 1 TO %d BY 2", i, n)
	case 2:
		limit := w.name("N")
		w.line("DECLARE %s FIXED BINARY(31); %s = MOD(%s, %d) + 1;", limit, limit, w.long(1, pliLongBound), n)
		head = fmt.Sprintf("DO %s = 1 TO %s", i, limit)
	case 3:
		w.line("%s = 1;", i)
		head = fmt.Sprintf("DO WHILE(%s <= %d)", i, n)
	case 4:
		head = fmt.Sprintf("DO %s = 2 TO %d WHILE(%s)", i, n, w.condition(0))
	default:
		head = fmt.Sprintf("DO %s = 1 TO %d", i, n)
	}

	w.line("%s;", head)
	w.scope = append(slices.Clone(w.scope), v)
	w.loops, w.trips = w.loops+1, w.trips*n
	w.block(1 + w.n(4))

	if strings.HasPrefix(head, "DO WHILE") {
		w.line("%s = %s + 1;", i, i)
	}

	w.loops, w.trips, w.scope = w.loops-1, wasTrips, was
	w.line("END;")

	if begin {
		w.line("END;")
	}
}

// procedure writes an internal procedure or function.
func (w *pliWriter) procedure(globals []pliVar) {
	p := pliProc{name: w.name("PROC"), cost: 40, isFunc: w.one(2)}
	recursive := p.isFunc && w.one(3)

	if p.isFunc {
		p.returns = []pliKind{pliLong, pliLong, pliBit, pliD, pliF, pliWord}[w.n(6)]
	}

	if recursive {
		p.params = append(p.params, pliVar{name: "DEEP", kind: pliLong, fixed: true, bound: 99})
		p.cost *= 4
	}

	for range 1 + w.n(3) {
		k := []pliKind{pliLong, pliLong, pliWord, pliF, pliD, pliChar, pliBit, pliDec}[w.n(8)]
		param := pliVar{name: w.name("A"), kind: k}

		if w.one(3) && w.has(globals, k, []int{8}) {
			param.dims = []int{8}
		} else if w.one(4) && w.has(globals, k, []int{6, 7}) {
			param.dims = []int{6, 7}
		}

		p.params = append(p.params, param)
	}

	var names, returns []string
	for _, a := range p.params {
		names = append(names, a.name)
	}

	if p.isFunc {
		returns = append(returns, " RETURNS("+strings.TrimSuffix(pliTypes[p.returns], " ALIGNED")+")")
	}

	if recursive {
		returns = append(returns, " RECURSIVE")
	}

	w.line("%s: PROCEDURE(%s)%s;", p.name, strings.Join(names, ", "), strings.Join(returns, ""))
	w.indent++
	w.scope, w.inProc = slices.Clone(globals), true

	for _, a := range p.params {
		bounds := ""

		switch len(a.dims) {
		case 1:
			bounds = "(8)"
		case 2:
			bounds = "(6,7)"
		}

		w.line("DECLARE %s%s %s;", a.name, bounds, pliTypes[a.kind])
	}

	before := len(w.scope)
	for range 1 + w.n(4) {
		w.declare([]pliKind{pliLong, pliLong, pliWord, pliF, pliD, pliBit, pliChar, pliDec}[w.n(8)], nil, w.one(8))
	}

	w.line("DECLARE (ZI, ZJ) FIXED BINARY(31);")

	locals := slices.Clone(w.scope[before:])
	w.initialize(locals)
	w.scope = append(w.scope, p.params...)

	was := w.onUnit
	w.onUnit, w.budget = false, 20

	if recursive {
		w.line("IF DEEP > 0 THEN DO;")
		w.calls = false

		to := locals[0].name
		k := locals[0].kind

		var args []string
		for _, a := range p.params {
			if a.name == "DEEP" {
				args = append(args, "DEEP - 1")
			} else {
				args = append(args, a.name)
			}
		}

		if k == p.returns {
			w.line("%s = %s(%s);", to, p.name, strings.Join(args, ", "))
		} else {
			w.line("IF %s(%s) = %s THEN %s = %s;", p.name, strings.Join(args, ", "), w.constant(p.returns), to, w.constant(k))
		}

		w.line("END;")
		w.calls = true
	}

	w.block(2 + w.n(4))

	if p.isFunc && w.one(2) {
		w.line("IF %s THEN RETURN(%s);", w.condition(1), w.result(p.returns))
	}

	w.block(w.n(3))

	if p.isFunc {
		w.line("RETURN(%s);", w.result(p.returns))
	}

	w.onUnit = was
	w.indent--
	w.line("END %s;", p.name)
	w.procs = append(w.procs, p)
}

// has reports whether globals have an array of a type and bounds.
func (w *pliWriter) has(globals []pliVar, k pliKind, dims []int) bool {
	return slices.ContainsFunc(globals, func(v pliVar) bool {
		return v.kind == k && slices.Equal(v.dims, dims) && !strings.Contains(v.name, "%")
	})
}

// result is a function's value.
func (w *pliWriter) result(k pliKind) string {
	switch k {
	case pliLong:
		return w.long(2, pliLongBound)
	case pliWord:
		return w.long(1, pliWordBound)
	case pliBit:
		return w.condition(1)
	}

	e, b := w.float(k, 1)
	if b > pliFloatBound {
		e += " * " + strconv.FormatFloat(pliFloatBound/b/2, 'E', 3, 64)
	}

	return e
}
