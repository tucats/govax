package opt

import (
	"fmt"
	"io"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/pli/ir"
	"github.com/tucats/govax/internal/pli/source"
)

// Inlining: a call of a procedure replaced by the procedure's own code
// (docs/planning/PHASE-205 - PLI performance.md, subtask 9).
//
// # Background, for a reader new to this
//
// A call is expensive on a VAX. For
//
//	S = S + SQ(I);
//	...
//	SQ: PROCEDURE(N) RETURNS(FIXED BINARY(31));
//	    DECLARE N FIXED BINARY(31);
//	    RETURN(N * N);
//	END SQ;
//
// the caller pushes I's address, puts its frame pointer in R1 for SQ to
// find the caller's variables with, and executes CALLS, which pushes a
// frame of five longwords or more (the saved registers, the old AP, FP,
// and PC) onto the stack; SQ makes room for its own variables, reads N
// through the address it was given, puts its value where the caller can
// find it, and executes RET, which pops all of that again. That is some
// twenty reads and writes of memory around one multiplication. Worse, a
// variable whose address was passed has to live in memory: the caller
// can't keep I in a register, since SQ might read or change it through
// the address at any time.
//
// Inlining (also "inline expansion", or "expanding a call in line") puts
// a copy of SQ's statements where the call was:
//
//	as lowered                       with the call expanded
//
//	B3:  $T1 = call SQ(addr(I))      B3:  jump B7
//	     S = S + $T1                 B7:  $T1 = I * I       ; SQ's code
//	                                      jump B8
//	                                 B8:  S = S + $T1
//
// No call, no frame, no argument list. N has become I itself, so I can
// stay in a register, and every later pass sees SQ's statements as part
// of the caller: the loop SQ is called in can have its constants hoisted,
// its values shared, its variables given registers, across what used to
// be a call.
//
// The cost is size: each call expanded is another copy of the procedure.
// So this pass expands a procedure everywhere only if it is small, and a
// larger one only where it is called from a single place (when the copy
// replaces the original, which is then taken out of the program).
//
// # How a call is expanded
//
// The words: the "caller" is the routine the call is in, the "callee" the
// routine called. A "routine" is a procedure or a begin block as the
// compiler sees one: its frame's slots (ir.Slot: variables and
// temporaries), its constant data (ir.Datum), and its code as basic
// blocks (ir.Block: statements that run one after another, then a jump, a
// branch, or a return).
//
//  1. Every slot of the callee gets a new slot in the caller's frame,
//     every block a new block, and every constant a copy among the
//     caller's (a copy made once however many calls are expanded). The
//     callee's statements are copied with those in place of the
//     callee's (the copier, below).
//
//  2. The callee's entry code is what ties it to its caller, and each
//     piece of it is replaced by what the caller gave:
//
//     - "$LINK = R1" saves the static link, the frame pointer of the
//     block the callee is declared in, through which it reaches that
//     block's variables. The copy has no such statement: wherever the
//     callee read $LINK, the copy has the value the call passed. When
//     the caller is that block, the value is its own frame pointer, and
//     the outer variable is simply one of the caller's own.
//
//     - "N = arg1" copies an argument's address from the argument list
//     to the parameter's slot. The copy stores the argument the call
//     gave: "N' = addr(I)". Then, where it is safe (below), the slot is
//     done away with: every "the longword N' points at" becomes "I", and
//     the store is taken out.
//
//  3. Each RETURN of the callee becomes a jump to the statement after the
//     call. A function's value needs no copy when the place the caller
//     wanted it in can stand for the callee's own result slot, which is
//     so unless an argument names that place; otherwise it is copied at
//     each return.
//
//  4. The caller's block is split at the call: what came before it, then
//     the new blocks, then a new block with what came after.
//
// # Why a parameter can become the argument itself
//
// PL/I passes arguments by reference: the callee has the address of the
// caller's variable, and "N" in the callee means "what that address
// points at". If the address is that of a variable at a fixed place (one
// of the caller's slots, or a STATIC variable, with no subscript to
// evaluate), then "what it points at" is that variable, always, and the
// copy can name it directly. This is done only when
//
//   - the parameter's slot is stored once, by the entry code, and its
//     own address is never taken, so it holds the argument's address for
//     the whole call (fixedArgs);
//   - the argument's address needs nothing computed that could change
//     while the callee runs. A(I)'s address depends on I, which the
//     callee might change; the address is then computed once, into the
//     parameter's new slot, as a call would have computed it, and the
//     copy reaches the element through the slot.
//   - the callee is an internal procedure. The compiler checks an
//     internal procedure's arguments against its parameters, and passes a
//     copy of the right type when they differ. An external procedure in
//     the same file is called by the caller's own declaration of it,
//     which may not agree with the procedure; its parameters stay
//     addresses in slots, which is exactly what a call does.
//
// When the argument is the caller's own parameter passed on (its address
// is in one of the caller's slots that never changes), the callee's
// parameter becomes the caller's.
//
// # What isn't expanded
//
// A callee is left a call (shapeOf's reasons) if it
//
//   - is the main procedure, an ON-unit, or has ENTRY statements;
//   - has ON statements: its frame is where its ON-units are established,
//     and where a condition raised in it is looked for;
//   - still has blocks or procedures of its own that weren't expanded
//     into it: they reach its variables through its frame;
//   - makes room on the stack that it doesn't give back itself (an
//     array with computed bounds, a string of a length computed when the
//     block is entered): its RET is what gives that room back. Room a
//     statement makes for its own strings and gives back at its end is
//     no reason (stackBalanced);
//   - makes or uses LABEL values, or leaves by a GOTO to an outer block:
//     those name an activation's frame;
//   - is compiled with OPTIONS(UNDERFLOW) when the caller isn't, or the
//     other way: the setting is the frame's.
//
// A call through an ENTRY variable isn't expanded (which routine it calls
// isn't known), nor one that would be recursion: a routine is never
// expanded into itself, directly or through others, though a recursive
// routine's first call from outside may be.
//
// Nothing is expanded under /DEBUG. The debugger knows a variable by its
// routine's frame, and steps by routines; a program compiled for it keeps
// every routine whole.
//
// And nothing is expanded in a program that can see frames (seesFrames):
//
//   - one that uses ONARGSLIST. The argument list it gives an ON-unit
//     has VMS's mechanism array, whose depth is the number of calls
//     between the block that established the ON-unit and the code that
//     raised the condition. Expanding a call takes one from that number.
//   - one that calls LIB$ESTABLISH or LIB$REVERT, which set and clear
//     the condition handler of the frame they are called from: in a
//     begin block expanded into its procedure that would be the
//     procedure's frame, and the handler it replaced the one that runs
//     the procedure's ON-units. Such a program's handler is given the
//     mechanism array too.
//
// A handler in another module (a MACRO or FORTRAN caller's, say) that
// looks at the depth of a condition raised in this one can still see the
// difference; the PL/I manual says so.
//
// # Why this is safe
//
// The copy runs the callee's statements, in order, on the same values.
// What differs is where the callee's own variables are: in the caller's
// frame, not in a frame of their own. PL/I gives an AUTOMATIC variable no
// value at its block's entry (an INITIAL attribute's assignment is among
// the copied statements), so a variable that keeps its storage from one
// "call" to the next changes nothing a program can rely on. And a routine
// that calls itself is never its own caller here, so no two activations
// share the storage.
//
// As a last guard, each expansion is checked (ir.Check, the rules every
// pass relies on) and undone if it left the caller incorrect: tried again
// the plain way, every parameter an address in a slot and the result
// copied, and, if that fails too, left a call.
//
// # Tracebacks
//
// A traceback lists the routines on the stack, one row for each call.
// Code expanded in line has no call, so its row would be lost, and a
// program's traceback would differ with /OPTIMIZE. Each new block
// therefore says whose code it is (ir.Block.Inline: the callee's name and
// the line of the call, and the same for the block the call was in, if
// that was expanded too), which the code generator writes into the MACRO
// file, the assembler into the image's traceback records, and the
// traceback reads back: one row for the place in the callee, then one for
// the call, as if the call had been made. Every source-line mark in the
// copy is flagged (ir.Line.Inlined) so that the listing's lines are shown
// once, where the routine itself is.
//
// # Where it runs
//
// After rotate and flatten, which leave every routine's tests at the ends
// of blocks (a call inside a comparison is a statement of a block of its
// own by then), and before every other pass, so that they all see the
// expanded code. Routines are taken callees first ("bottom up"): by the
// time a routine is expanded anywhere, the calls inside it have been
// dealt with, and its size is what it will be.

// The sizes inlining goes by, in statements: a routine's statements and
// its blocks' ends (source-line marks don't count).
const (
	// smallRoutine is the largest routine expanded at every call of it.
	// A call costs about as much as a dozen simple statements, so a
	// routine of this size is a few calls' worth of code.
	smallRoutine = 64

	// loneRoutine is the largest routine expanded at the one place that
	// calls it. The program gets no bigger (the original is taken out),
	// so the limit is only there to keep a routine from growing past
	// what the later passes handle well.
	loneRoutine = 600

	// largestCaller is the size past which nothing more is expanded into
	// a routine.
	largestCaller = 4000
)

// inlineLog, if it isn't nil, is told what Inline did with each call it
// looked at, and why: for tests, and for tuning the sizes above.
var inlineLog io.Writer

// Inline expands calls of the program's own routines in line, and takes
// out the routines that leaves uncalled.
func Inline(prog *ir.Program) {
	// A program compiled for the debugger keeps its routines whole, and
	// so does one that can tell whether a frame is there.
	if prog.DebugSymbols || seesFrames(prog) {
		return
	}

	in := newInliner(prog)

	for _, r := range slices.Clone(prog.Routines) {
		in.visit(r)
	}
}

// seesFrames reports whether the program can tell which activation's
// frame is which: it uses ONARGSLIST (ir.Program.SeesFrames), or calls
// LIB$ESTABLISH or LIB$REVERT (the file's opening comment says why
// those).
func seesFrames(prog *ir.Program) bool {
	if prog.SeesFrames {
		return true
	}

	for _, r := range prog.Routines {
		for _, b := range r.Blocks {
			for _, st := range b.Stmts {
				if call, ok := st.(*ir.Call); ok && (call.Routine == "LIB$ESTABLISH" || call.Routine == "LIB$REVERT") {
					return true
				}
			}
		}
	}

	return false
}

// A routine's state as the inliner goes through the program.
const (
	untouched = iota // not looked at yet
	visiting         // its callees are being dealt with, or its calls expanded
	done             // its calls are expanded: it is what it will be
)

// inliner is the work of one compilation.
type inliner struct {
	prog   *ir.Program
	byName map[string]*ir.Routine
	state  map[*ir.Routine]int

	// calls are how many statements call each routine by name, in the
	// program as it stands; others, how many other things name it: an
	// ENTRY value made of it, its address taken. A routine with neither
	// can't be reached, and is taken out if expansion is what left it so.
	calls, others map[string]int

	// children are how many routines are nested directly in each (a
	// procedure's internal procedures and begin blocks, still in the
	// program).
	children map[*ir.Routine]int

	// foreign are the slots some routine other than their own names
	// directly: an outer block's variable stored, or its address taken,
	// from a nested block.
	foreign map[*ir.Slot]bool

	// shapes are what is known of each routine as a callee, found once.
	shapes map[*ir.Routine]*shape

	// expanded are how many calls of each routine were expanded; gone,
	// the routines taken out of the program.
	expanded map[*ir.Routine]int
	gone     map[*ir.Routine]bool

	// data are the copies made of callees' constants, for each caller:
	// one copy however many calls are expanded into it.
	data map[*ir.Routine]map[*ir.Datum]*ir.Datum
}

// newInliner counts what the program's routines name.
func newInliner(prog *ir.Program) *inliner {
	in := &inliner{
		prog:     prog,
		byName:   map[string]*ir.Routine{},
		state:    map[*ir.Routine]int{},
		calls:    map[string]int{},
		others:   map[string]int{},
		children: map[*ir.Routine]int{},
		foreign:  map[*ir.Slot]bool{},
		shapes:   map[*ir.Routine]*shape{},
		expanded: map[*ir.Routine]int{},
		gone:     map[*ir.Routine]bool{},
		data:     map[*ir.Routine]map[*ir.Datum]*ir.Datum{},
	}

	for _, r := range prog.Routines {
		in.byName[r.Name] = r

		if r.Parent != nil {
			in.children[r.Parent]++
		}
	}

	for _, r := range prog.Routines {
		in.tally(r.Blocks, 1, nil)
		in.findForeign(r)
	}

	// A STATIC variable's initial value may be a symbol the linker
	// gives the value of, which could be a routine's.
	for _, s := range prog.Statics {
		for _, p := range s.Pieces {
			if in.byName[p.Symbol] != nil {
				in.others[p.Symbol]++
			}
		}
	}

	return in
}

// say writes a line to the log, if there is one.
func (in *inliner) say(format string, args ...any) {
	if inlineLog != nil {
		fmt.Fprintf(inlineLog, format+"\n", args...)
	}
}

// visit expands the calls in routine r, after those in every routine it
// calls. A routine reached again while it is still being visited is one
// that calls itself, directly or through others: its calls are left for
// the visit already going on, and it isn't expanded into the routine that
// reached it, since it isn't finished (expandCalls asks for done).
func (in *inliner) visit(r *ir.Routine) {
	if in.state[r] != untouched || in.gone[r] {
		return
	}

	in.state[r] = visiting

	for _, c := range in.callees(r) {
		in.visit(c)
	}

	in.expandCalls(r)
	in.state[r] = done
}

// callees are the program's routines that r calls by name, each once, in
// the order of their first calls.
func (in *inliner) callees(r *ir.Routine) []*ir.Routine {
	var list []*ir.Routine

	in.tally(r.Blocks, 0, func(c *ir.Routine) {
		if !slices.Contains(list, c) {
			list = append(list, c)
		}
	})

	return list
}

// expandCalls expands the calls in routine r that can be and are worth
// it.
func (in *inliner) expandCalls(r *ir.Routine) {
	if len(r.Blocks) == 0 || !flat(r) {
		return
	}

	var (
		fixed = in.fixedArgs(r)
		size  = routineSize(r)
		next  = nextBlockNumber(r)

		// copied are the blocks expansion made: the calls in them were
		// judged in the routine they came from, and aren't looked at
		// again (which is also what keeps a routine that calls itself
		// from being expanded without end).
		copied = map[*ir.Block]bool{}

		// pos is the source line of the statement being looked at: the
		// last line mark before it in the layout, as a traceback finds
		// an instruction's line.
		pos source.Pos
	)

	// The layout grows as calls are expanded: the new blocks go in
	// right after the block the call was in, and the loop comes to them
	// next.
	for bi := 0; bi < len(r.Blocks); bi++ {
		b := r.Blocks[bi]
		if copied[b] {
			continue
		}

		for si, st := range b.Stmts {
			if line, ok := st.(*ir.Line); ok {
				pos = line.Pos

				continue
			}

			call, ok := st.(*ir.Call)
			if !ok || call.Via != nil {
				continue
			}

			c := in.byName[call.Routine]
			if c == nil || in.gone[c] {
				continue
			}

			if why := in.refusal(r, c, call, size); why != "" {
				in.say("%s: %s not expanded: %s", r.Name, c.Name, why)

				continue
			}

			x := &expansion{in: in, r: r, c: c, sh: in.shapeOf(c), at: b, index: si, call: call, pos: pos, fixed: fixed, next: &next}
			if !x.run() {
				in.say("%s: %s not expanded: the expansion didn't pass the check", r.Name, c.Name)

				continue
			}

			in.say("%s: %s expanded (%d statements)", r.Name, c.Name, x.sh.size)

			size += x.sh.size

			// (The last block made is the one after the copy: the
			// caller's own statements, still to be looked at, and
			// counted already.)
			copies := x.made[:len(x.made)-1]

			for _, made := range copies {
				copied[made] = true
			}

			// The copy's own calls and names are the program's now,
			// and this call is gone.
			in.tally(copies, 1, nil)
			in.calls[c.Name]--
			in.expanded[c]++
			in.retire(c)

			// The rest of this block's statements are in the block
			// after the copy, which the loop comes to.
			break
		}
	}
}

// refusal is why the call of c in routine r, which is size statements
// long, isn't expanded; "" if it is to be.
func (in *inliner) refusal(r, c *ir.Routine, call *ir.Call, size int) string {
	// A routine reached while its own calls are still being expanded
	// is one that calls itself, directly or through others.
	if c == r || in.state[c] != done {
		return "it is being called by itself, directly or through another routine"
	}

	sh := in.shapeOf(c)

	switch {
	case sh.why != "":
		return sh.why
	case in.children[c] > 0:
		return "it has blocks or procedures of its own"
	case c.Underflow != r.Underflow:
		return "one of the two has OPTIONS(UNDERFLOW)"
	case sh.args > len(call.Args):
		return "the call passes fewer arguments than it reads"
	case c.Link != nil && call.Link == nil:
		return "the call passes no static link"
	case size+sh.size > largestCaller:
		return "the caller is large enough"
	case sh.size <= smallRoutine:
		return ""
	case c.Parent != nil && in.calls[c.Name] == 1 && sh.size <= loneRoutine:
		return ""
	}

	return fmt.Sprintf("it is %d statements long and called from %d places", sh.size, in.calls[c.Name])
}

// retire takes routine c out of the program if nothing can reach it any
// more and expansion is what left it so: an internal routine whose every
// call was expanded. (An external procedure stays, since another module
// may call it; so does a routine nothing called to begin with, which is
// the program's business.) What c itself called is then called from one
// place fewer, which may retire that in turn.
func (in *inliner) retire(c *ir.Routine) {
	if c.Parent == nil || c.Main || c.OnUnit || in.gone[c] || in.state[c] != done ||
		in.expanded[c] == 0 || in.calls[c.Name] > 0 || in.others[c.Name] > 0 || in.children[c] > 0 {
		return
	}

	in.say("%s taken out: every call of it was expanded", c.Name)

	in.gone[c] = true
	in.prog.Routines = slices.DeleteFunc(in.prog.Routines, func(r *ir.Routine) bool { return r == c })
	in.children[c.Parent]--

	// Its STATIC variables are still the program's: the storage map of
	// the block it was declared in lists them now.
	c.Parent.Statics = append(c.Parent.Statics, c.Statics...)

	var freed []*ir.Routine

	in.tally(c.Blocks, -1, func(called *ir.Routine) { freed = append(freed, called) })

	for _, f := range freed {
		in.retire(f)
	}
}

// tally adds by to the counts of what the blocks' statements name (calls
// and others), and gives each of the program's routines they call by name
// to called, if it isn't nil.
func (in *inliner) tally(blocks []*ir.Block, by int, called func(*ir.Routine)) {
	note := func(name string, isCall bool) {
		r := in.byName[name]
		if r == nil {
			return
		}

		if isCall {
			in.calls[name] += by

			if called != nil {
				called(r)
			}
		} else {
			in.others[name] += by
		}
	}

	for _, b := range blocks {
		for _, st := range b.Stmts {
			in.names(reflect.ValueOf(&st).Elem(), note)
		}

		in.names(reflect.ValueOf(&b.End).Elem(), note)
	}
}

// names gives f every routine name in a piece of code: the routine a Call
// statement calls (called set), and any other string or routine a
// statement holds (an ENTRY value's routine, a code address's). A string
// that only happens to spell a routine's name counts too, which errs on
// the side of keeping the routine.
//
// It walks the code by reflection, as the copier does and for its
// reason: a statement type added to the IR is covered without a line
// here.
func (in *inliner) names(v reflect.Value, f func(name string, called bool)) {
	switch v.Kind() {
	case reflect.Interface:
		if !v.IsNil() {
			in.names(v.Elem(), f)
		}
	case reflect.Pointer:
		if v.IsNil() {
			return
		}

		switch p := v.Interface().(type) {
		case *ir.Routine:
			f(p.Name, false)

			return
		case *ir.Call:
			if p.Via == nil {
				f(p.Routine, true)
			}
		}

		if isNode(v.Type().Elem()) {
			in.names(v.Elem(), f)
		}
	case reflect.Struct:
		t := v.Type()
		if t.PkgPath() != irPackage {
			return
		}

		for i := range t.NumField() {
			// (The called routine's name was given above.)
			if field := t.Field(i); field.IsExported() && !(t == callType && field.Name == "Routine") {
				in.names(v.Field(i), f)
			}
		}
	case reflect.Slice:
		for i := range v.Len() {
			in.names(v.Index(i), f)
		}
	case reflect.String:
		f(v.String(), false)
	}
}

// findForeign notes the slots of other routines that r's code names
// directly, not through an address they hold: an outer block's variable
// it stores into or takes the address of. Reading such a slot's longword
// (an outer block's parameter's address, its static link) is not noted:
// that changes nothing.
func (in *inliner) findForeign(r *ir.Routine) {
	var scan *copier

	scan = &copier{
		value: func(v ir.Value) ir.Value {
			l, ok := v.(*ir.Load)
			if !ok || l.W != ir.Long || l.From.Slot == nil || l.From.Deferred ||
				l.From.Index != nil || l.From.Bit != nil || l.From.Offset != 0 {
				return nil
			}

			// A plain read: look only at what finds its frame.
			scan.val(l.From.Frame)

			return v
		},
		place: func(m ir.Mem) ir.Mem {
			if m.Slot != nil && m.Slot.Routine != r && !m.Deferred {
				in.foreign[m.Slot] = true
			}

			return m
		},
	}

	for _, b := range r.Blocks {
		for _, st := range b.Stmts {
			scan.stmt(st)
		}

		scan.term(b.End)
	}
}

// routineSize is a routine's size as the limits count it: its statements,
// without the source-line marks, and one for each block's end.
func routineSize(r *ir.Routine) int {
	n := 0

	for _, b := range r.Blocks {
		n++

		for _, st := range b.Stmts {
			if _, ok := st.(*ir.Line); !ok {
				n++
			}
		}
	}

	return n
}

// shape is what the inliner knows of a routine as a callee.
type shape struct {
	// why is the reason it can't be expanded anywhere, "" if it can be.
	why string

	// size is its size (routineSize).
	size int

	// args is the highest argument number its entry code reads.
	args int

	// result is the slot a function's RETURNs load its value from, nil
	// for a routine that returns none in the registers.
	result *ir.Slot

	// fixed are its parameters' slots that hold their arguments'
	// addresses unchanged for the whole call (fixedArgs).
	fixed map[*ir.Slot]int
}

// shapeOf is routine c's shape, found the first time it is asked for:
// when c's own calls have been expanded, so the shape is of the code that
// will be copied.
func (in *inliner) shapeOf(c *ir.Routine) *shape {
	if sh := in.shapes[c]; sh != nil {
		return sh
	}

	sh := &shape{}
	in.shapes[c] = sh
	sh.why = in.examine(c, sh)

	return sh
}

// examine fills in routine c's shape, and returns the reason c can't be
// expanded, "" if it can be.
func (in *inliner) examine(c *ir.Routine, sh *shape) string {
	switch {
	case c.Main:
		return "it is the main procedure"
	case c.OnUnit:
		return "it is an ON-unit"
	case len(c.Entries) > 0:
		return "it has ENTRY statements"
	case c.OnTable != nil || c.ArgList != nil:
		return "it has ON statements"
	case len(c.Blocks) == 0 || !flat(c):
		return "its tests aren't all at the ends of blocks"
	case len(c.Params) > 0 || len(c.Registers) > 0:
		return "it has been through the later passes"
	}

	sh.size = routineSize(c)

	// What the walk over c's values finds: a reason to refuse it, and
	// whether the statement being walked reads an argument.
	var (
		why      string
		readsArg bool
	)

	scan := &copier{
		value: func(v ir.Value) ir.Value {
			switch v := v.(type) {
			case *ir.CodeAddr:
				why = "it uses the address of a statement"
			case *ir.Register:
				// (The entry code's save of R1 isn't walked.)
				why = "it uses a register's value"
			case *ir.Arg:
				readsArg = true
				sh.args = max(sh.args, v.N)
			case *ir.Load:
				// Reading the static link is what the copy replaces.
				if c.Link != nil && v.W == ir.Long && plainSlot(v.From) && v.From.Slot == c.Link {
					return v
				}
			}

			return nil
		},
		place: func(m ir.Mem) ir.Mem {
			if c.Link != nil && m.Slot == c.Link {
				why = "it uses its static link other than by reading it"
			}

			return m
		},
	}

	// Whether every way out of c has given back the room c made on the
	// stack.
	balanced := stackBalanced(c)

	// lastArg is the last statement of the entry block that reads an
	// argument.
	lastArg := -1

	for bi, b := range c.Blocks {
		if b.Exported {
			return "a nested block jumps into it"
		}

		for si, st := range b.Stmts {
			switch s := st.(type) {
			case *ir.Line:
				continue
			case *ir.SetHandler:
				return "it sets a condition handler"
			case *ir.SaveSP, *ir.RestoreSP, *ir.StackAlloc:
				if !balanced {
					return "it makes room on the stack as it runs"
				}
			case *ir.SetLabel:
				return "it makes a LABEL value"
			case *ir.Assign:
				if bi == 0 && isLinkSave(c, s) {
					continue
				}
			}

			readsArg = false

			scan.stmt(st)

			switch {
			case readsArg && bi > 0:
				return "it reads its argument list after its entry"
			case readsArg:
				lastArg = si
			}
		}

		switch t := b.End.(type) {
		case *ir.JumpVia:
			return "it jumps through a LABEL value"
		case *ir.Return:
			if t.Result == nil {
				readsArg = false

				scan.val(t.Status)

				if readsArg {
					return "it reads its argument list after its entry"
				}

				break
			}

			slot := t.Result.Slot
			if !plainSlot(*t.Result) || slot.Routine != c || slot == c.Link || (sh.result != nil && sh.result != slot) {
				return "its value isn't returned from one slot of its own"
			}

			sh.result = slot
		default:
			readsArg = false

			scan.term(t)

			if readsArg {
				return "it reads its argument list after its entry"
			}
		}

		if why != "" {
			return why
		}
	}

	// The copy reads an argument where the entry code read the argument
	// list, not at the call. That is the same value only if nothing has
	// happened in between that the argument could depend on: so
	// everything up to the last such read must be a store into one of
	// the callee's own slots, which no argument can name. (A
	// CHARACTER(*) parameter's entry code stores twice, the string's
	// address and its length, both read from the argument's descriptor.)
	for _, st := range c.Blocks[0].Stmts[:lastArg+1] {
		switch s := st.(type) {
		case *ir.Line:
		case *ir.Assign:
			to := s.To
			if to.Slot == nil || to.Slot.Routine != c || to.Deferred || to.Index != nil || to.Bit != nil || to.Frame != nil {
				return "its entry code does more than save its arguments"
			}
		default:
			return "its entry code does more than save its arguments"
		}
	}

	sh.fixed = in.fixedArgs(c)

	return ""
}

// stackBalanced reports whether routine c gives back, before each of its
// returns, all the room it makes on the stack.
//
// A statement that builds a string whose length is known only when the
// program runs (A || B of VARYING strings, say) makes room for it on the
// stack, and gives the room back when it is done:
//
//	savesp  $T1              where the stack was
//	alloc   $T2 = n bytes    room for the string
//	...                      the statement's work
//	restoresp $T1            and the stack is where it was
//
// A procedure that does only that leaves the stack as it found it, and
// can be expanded in line like any other: the caller's stack is where it
// was when the copy is done. One that makes room and keeps it (an array
// whose bounds are computed when its block is entered) counts on its RET
// to give the room back, and a copy of it in a caller has no RET: called
// in a loop, it would use more stack on every trip.
//
// The check follows the routine's paths. On each it keeps whether room
// is outstanding (made and not yet given back), and which slots hold a
// stack pointer saved while none was outstanding; restoring from such a
// slot gives everything back. Where paths meet, the worse of the two is
// taken: room outstanding if it is on either, a slot good only if it is
// on both. It repeats until nothing changes (a loop's bottom leads back
// to its top), and then every return must have nothing outstanding.
func stackBalanced(c *ir.Routine) bool {
	type state struct {
		reached     bool
		outstanding bool
		saved       map[*ir.Slot]bool
	}

	in := map[*ir.Block]*state{}

	for _, b := range c.Blocks {
		in[b] = &state{}
	}

	if len(c.Blocks) == 0 {
		return true
	}

	in[c.Blocks[0]] = &state{reached: true, saved: map[*ir.Slot]bool{}}

	// through takes a state from a block's top to its bottom.
	through := func(b *ir.Block, at state) state {
		saved := maps.Clone(at.saved)

		for _, st := range b.Stmts {
			switch x := st.(type) {
			case *ir.SaveSP:
				if plainSlot(x.To) {
					saved[x.To.Slot] = !at.outstanding
				}
			case *ir.StackAlloc:
				at.outstanding = true
			case *ir.RestoreSP:
				if plainSlot(x.From) && saved[x.From.Slot] {
					at.outstanding = false
				}
			case *ir.Assign:
				// (A slot that held a saved stack pointer and is given
				// something else holds one no longer.)
				if x.To.Slot != nil && !x.To.Deferred {
					delete(saved, x.To.Slot)
				}
			}
		}

		at.saved = saved

		return at
	}

	for changed := true; changed; {
		changed = false

		for _, b := range c.Blocks {
			if !in[b].reached {
				continue
			}

			out := through(b, *in[b])

			for _, next := range ir.Successors(b.End) {
				to := in[next]
				if to == nil {
					return false
				}

				switch {
				case !to.reached:
					*to = state{reached: true, outstanding: out.outstanding, saved: maps.Clone(out.saved)}
					changed = true
				default:
					if out.outstanding && !to.outstanding {
						to.outstanding = true
						changed = true
					}

					for slot, good := range to.saved {
						if good && !out.saved[slot] {
							to.saved[slot] = false
							changed = true
						}
					}
				}
			}
		}
	}

	for _, b := range c.Blocks {
		if !in[b].reached {
			continue
		}

		if _, returns := b.End.(*ir.Return); returns && through(b, *in[b]).outstanding {
			return false
		}
	}

	return true
}

// isLinkSave reports whether s is routine c's entry code's save of its
// static link: $LINK = R1.
func isLinkSave(c *ir.Routine, s *ir.Assign) bool {
	reg, ok := s.Value.(*ir.Register)

	return ok && reg.N == ir.R1 && c.Link != nil && plainSlot(s.To) && s.To.Slot == c.Link
}

// fixedArgs are the slots of routine r that hold an argument's address
// and nothing else, for as long as r runs, each with its argument's
// number: a parameter's slot that the entry code stores once from the
// argument list ("N = arg1"), that nothing else stores into, and whose
// own address is never taken. Every other use of such a slot is a read
// of the address, or a use of what the address points at.
func (in *inliner) fixedArgs(r *ir.Routine) map[*ir.Slot]int {
	var (
		fixed   = map[*ir.Slot]int{}
		spoiled = map[*ir.Slot]bool{}
		saves   = map[ir.Stmt]bool{}
	)

	for _, st := range r.Blocks[0].Stmts {
		a, ok := st.(*ir.Assign)
		if !ok || !plainSlot(a.To) {
			continue
		}

		arg, ok := a.Value.(*ir.Arg)
		if !ok {
			continue
		}

		slot := a.To.Slot
		if _, twice := fixed[slot]; twice || slot.Size != 4 || slot.Routine != r || in.foreign[slot] {
			spoiled[slot] = true
		}

		fixed[slot] = arg.N
		saves[st] = true
	}

	scan := &copier{
		value: func(v ir.Value) ir.Value {
			// A read of the address is no harm, and isn't looked into.
			if l, ok := v.(*ir.Load); ok && l.W == ir.Long && plainSlot(l.From) {
				if _, ok := fixed[l.From.Slot]; ok {
					return v
				}
			}

			return nil
		},
		place: func(m ir.Mem) ir.Mem {
			// Any other direct use: a store, the slot's own address
			// taken, a read of part of it.
			if _, ok := fixed[m.Slot]; ok && (!m.Deferred || m.Frame != nil) {
				spoiled[m.Slot] = true
			}

			return m
		},
	}

	for _, b := range r.Blocks {
		for _, st := range b.Stmts {
			if !saves[st] {
				scan.stmt(st)
			}
		}

		scan.term(b.End)
	}

	for slot := range spoiled {
		delete(fixed, slot)
	}

	return fixed
}

// expansion is one call being expanded.
type expansion struct {
	in *inliner

	// r is the caller, c the callee and sh its shape; the call is
	// statement index of block at, on the source line pos.
	r, c  *ir.Routine
	sh    *shape
	at    *ir.Block
	index int
	call  *ir.Call
	pos   source.Pos

	// fixed are the caller's slots that hold an argument's address
	// unchanged (fixedArgs); next, the number of the caller's next new
	// block.
	fixed map[*ir.Slot]int
	next  *int

	// slots and blocks are the callee's slots and blocks, each with what
	// stands for it in the caller.
	slots  map[*ir.Slot]*ir.Slot
	blocks map[*ir.Block]*ir.Block

	// through are the parameters' new slots that needn't exist, each
	// with the place its argument's address is of: a use of what such a
	// slot points at is a use of that place. kept are those of them the
	// copy turned out to need as slots after all.
	through map[*ir.Slot]ir.Mem
	kept    map[*ir.Slot]bool

	// copies is the copier of the callee's code; shared is whether the
	// place the call wanted the callee's value in stands for the
	// callee's result slot.
	copies *copier
	shared bool

	// made are the blocks the expansion added to the caller: the copy,
	// then the block after it.
	made []*ir.Block

	// cached are the callee's constants this expansion copied.
	cached []*ir.Datum
}

// run expands the call: as well as it can first, then, if that didn't
// leave the caller correct, the plain way. It reports whether the call
// was expanded; if not, the caller is as it was.
func (x *expansion) run() bool {
	r, at := x.r, x.at

	// What an attempt changes, to put back if it fails. (An attempt
	// replaces the block's statement list and the layout with new ones,
	// and only adds to the slots and the data, so the old slices are
	// still what they were.)
	blocks, stmts, end := r.Blocks, at.Stmts, at.End
	slots, data, frame := r.Slots, r.Data, r.FrameSize

	for _, careful := range []bool{false, true} {
		x.build(careful)

		err := ir.Check(r)
		if err == nil {
			return true
		}

		x.in.say("%s: expanding %s: %v", r.Name, x.c.Name, err)

		r.Blocks, at.Stmts, at.End = blocks, stmts, end
		r.Slots, r.Data, r.FrameSize = slots, data, frame

		for _, d := range x.cached {
			delete(x.in.data[r], d)
		}

		x.cached, x.made = nil, nil
	}

	return false
}

// build makes the copy and puts it in the caller in place of the call.
// With careful set it does only what a call does: every parameter an
// address in a slot, the function's value copied at each return.
func (x *expansion) build(careful bool) {
	r, c, call := x.r, x.c, x.call

	x.slots = map[*ir.Slot]*ir.Slot{}
	x.blocks = map[*ir.Block]*ir.Block{}
	x.through = map[*ir.Slot]ir.Mem{}
	x.kept = map[*ir.Slot]bool{}
	x.copies = &copier{slots: x.slots, blocks: x.blocks, datum: x.datum, value: x.value, place: x.place}

	// The callee's result slot is where its RETURNs leave a function's
	// value for the registers. If the call stores the value in a slot
	// of the caller's that no argument names, the copy can use that
	// slot as the result slot, and nothing need be moved at a return.
	// (An argument that named it would see the value change as the
	// callee computes it, where a call changes it only on return.)
	x.shared = !careful && x.sh.result != nil && call.Result != nil && plainSlot(*call.Result) &&
		call.Result.Slot.Routine == r && !x.argumentsName(call.Result.Slot)

	// A new slot in the caller's frame for each of the callee's, but
	// its static link's, which the copy never stores or reads.
	var fresh []*ir.Slot

	for _, s := range c.Slots {
		switch {
		case s == c.Link:
		case x.shared && s == x.sh.result:
			x.slots[s] = call.Result.Slot
		default:
			note := s.Note
			if !strings.Contains(note, "expanded in line") {
				note = fmt.Sprintf("%s of %s, expanded in line: %s", s.Name, c.Name, s.Note)
			}

			n := &ir.Slot{Kind: s.Kind, Size: s.Size, Note: note, Routine: r, Indirect: s.Indirect}
			x.slots[s] = n
			fresh = append(fresh, n)
		}
	}

	for _, s := range c.Slots {
		if s.Described != nil && slices.Contains(fresh, x.slots[s]) {
			x.slots[s].Described = x.slots[s.Described]
		}
	}

	// The parameters that can be their arguments themselves (the
	// file's opening comment says when).
	saves := map[ir.Stmt]*ir.Assign{}

	if !careful && c.Parent != nil {
		for _, st := range c.Blocks[0].Stmts {
			a, ok := st.(*ir.Assign)
			if !ok || !plainSlot(a.To) {
				continue
			}

			arg, ok := a.Value.(*ir.Arg)
			if _, isFixed := x.sh.fixed[a.To.Slot]; !ok || !isFixed {
				continue
			}

			if place, ok := x.argumentPlace(call.Args[arg.N-1]); ok {
				x.through[x.slots[a.To.Slot]] = place
				saves[st] = nil
			}
		}
	}

	// A new block for each of the callee's, marked as the callee's code
	// expanded at this call; and a block for what follows the call.
	top := &ir.Inline{Routine: c.Name, Parent: x.at.Inline}
	if x.pos.Line != nil {
		top.Line = x.pos.Line.Listing
	}

	// Code that had been expanded into the callee keeps its own marks,
	// inside the new one.
	scopes := map[*ir.Inline]*ir.Inline{nil: top}

	var scope func(*ir.Inline) *ir.Inline

	scope = func(s *ir.Inline) *ir.Inline {
		if to, ok := scopes[s]; ok {
			return to
		}

		to := &ir.Inline{Routine: s.Routine, Line: s.Line, Parent: scope(s.Parent)}
		scopes[s] = to

		return to
	}

	newBlock := func(note string, in *ir.Inline) *ir.Block {
		b := &ir.Block{Name: "B" + strconv.Itoa(*x.next), Note: note, Inline: in}
		*x.next++
		x.made = append(x.made, b)

		return b
	}

	for i, b := range c.Blocks {
		note := b.Note
		if i == 0 {
			note = c.Name + ", expanded in line"
		}

		x.blocks[b] = newBlock(note, scope(b.Inline))
	}

	after := newBlock("after "+c.Name, x.at.Inline)

	// The callee's code, copied.
	for i, b := range c.Blocks {
		to := x.blocks[b]

		for _, st := range b.Stmts {
			switch s := st.(type) {
			case *ir.Line:
				to.Stmts = append(to.Stmts, &ir.Line{Pos: s.Pos, Inlined: true})

				continue
			case *ir.Assign:
				// The static link isn't saved: its readers have
				// the value the call passed (value).
				if i == 0 && isLinkSave(c, s) {
					continue
				}

				// A parameter that is its argument itself: its
				// address is stored here only if something turns
				// out to need it in a slot (below).
				if _, ok := saves[st]; ok {
					save := &ir.Assign{To: ir.Mem{Slot: x.slots[s.To.Slot]}, Value: ir.CloneValue(call.Args[s.Value.(*ir.Arg).N-1])}
					saves[st] = save
					to.Stmts = append(to.Stmts, save)

					continue
				}
			}

			to.Stmts = append(to.Stmts, x.copies.stmt(st))
		}

		// A return goes on to what follows the call, with the value
		// the call wanted where it wanted it.
		if ret, ok := b.End.(*ir.Return); ok {
			to.Stmts = append(to.Stmts, x.returned(ret)...)
			to.End = &ir.Jump{To: after}
		} else {
			to.End = x.copies.term(b.End)
		}
	}

	// The slots that needn't exist after all, and their stores.
	for _, save := range saves {
		if save == nil || x.kept[save.To.Slot] {
			continue
		}

		first := x.blocks[c.Blocks[0]]
		first.Stmts = slices.DeleteFunc(first.Stmts, func(st ir.Stmt) bool { return st == ir.Stmt(save) })
		fresh = slices.DeleteFunc(fresh, func(s *ir.Slot) bool { return s == save.To.Slot })
	}

	// Room in the caller's frame for the new slots, below what is
	// there, each on a longword boundary, and names no slot or STATIC
	// variable of the caller's has.
	taken := map[string]bool{}

	for _, s := range r.Slots {
		taken[s.Name] = true
	}

	for _, s := range r.Statics {
		taken[s.Name] = true
	}

	number := 1

	for _, s := range fresh {
		for taken["$I"+strconv.Itoa(number)] {
			number++
		}

		s.Name = "$I" + strconv.Itoa(number)
		taken[s.Name] = true

		r.FrameSize += max(4, (s.Size+3)&^3)
		s.Offset = -r.FrameSize
		r.Slots = append(r.Slots, s)
	}

	// The caller's block, split at the call: what came before it and a
	// jump to the copy; the copy; and what came after, which starts
	// with the call's own line again, so that a traceback names that
	// line for the code there and not the callee's last.
	if x.pos.Line != nil {
		after.Stmts = append(after.Stmts, &ir.Line{Pos: x.pos, Inlined: true})
	}

	after.Stmts = append(after.Stmts, x.at.Stmts[x.index+1:]...)
	after.End = x.at.End

	x.at.Stmts = slices.Clone(x.at.Stmts[:x.index])
	x.at.End = &ir.Jump{To: x.blocks[c.Blocks[0]]}

	where := slices.Index(r.Blocks, x.at)
	r.Blocks = slices.Concat(r.Blocks[:where+1], x.made, r.Blocks[where+1:])
}

// returned are the statements that leave the callee's value where the
// call wanted it, at one of the callee's returns.
func (x *expansion) returned(ret *ir.Return) []ir.Stmt {
	result := x.call.Result

	switch {
	case result == nil:
		// The call wanted no value.
		return nil
	case ret.Result == nil:
		// What a routine that isn't a function leaves in R0: a begin
		// block's word on how it ended, or a procedure's status.
		return []ir.Stmt{&ir.Assign{To: ir.CloneMem(*result), Value: x.copies.val(ret.Status)}}
	case x.shared:
		// The value is already there.
		return nil
	}

	from := ir.Mem{Slot: x.slots[ret.Result.Slot]}

	// R0 and R1, a quadword, or R0 alone.
	if x.call.Quad {
		return []ir.Stmt{&ir.Move{
			To:    ir.Text{At: ir.CloneMem(*result), Length: 8},
			From:  ir.Text{At: from, Length: 8},
			Apart: true,
		}}
	}

	return []ir.Stmt{&ir.Assign{To: ir.CloneMem(*result), Value: &ir.Load{From: from, W: ir.Long}}}
}

// argumentsName reports whether any of the call's arguments, or its
// static link, names slot.
func (x *expansion) argumentsName(slot *ir.Slot) bool {
	found := false

	scan := &copier{place: func(m ir.Mem) ir.Mem {
		if m.Slot == slot {
			found = true
		}

		return m
	}}

	for _, a := range x.call.Args {
		scan.val(a)
	}

	scan.val(x.call.Link)

	return found
}

// argumentPlace is the place an argument's address is of, if it is one
// that stays where it is and what it is for as long as the callee runs:
//
//   - addr(V), V a variable or temporary of the caller's, or a STATIC
//     variable, or a variable of an outer block's (reached through
//     static links, which never change), with no subscript or bit
//     position to compute;
//   - addr(what P points at), or P's own value, P one of the caller's
//     slots that holds an argument's address unchanged: the caller's own
//     parameter, passed on.
//
// A use of what the parameter points at, at some offset and index, is
// then a use of this place at that offset and index (place).
func (x *expansion) argumentPlace(arg ir.Value) (ir.Mem, bool) {
	switch a := arg.(type) {
	case *ir.Addr:
		m := a.Of

		switch {
		case m.Index != nil || m.Bit != nil:
		case m.Deferred:
			if _, ok := x.fixed[m.Slot]; ok && m.Frame == nil {
				return m, true
			}
		case (m.Slot != nil || m.Static != nil) && m.Datum == nil && steadyFrame(m.Frame):
			return m, true
		}
	case *ir.Load:
		if _, ok := x.fixed[a.From.Slot]; ok && a.W == ir.Long && plainSlot(a.From) {
			return ir.Mem{Slot: a.From.Slot, Deferred: true}, true
		}
	}

	return ir.Mem{}, false
}

// steadyFrame reports whether a place's frame is found the same way for
// as long as a routine runs: the routine's own (nil), or reached by
// reading static links, each a slot its routine stores only at entry.
func steadyFrame(frame ir.Value) bool {
	if frame == nil {
		return true
	}

	l, ok := frame.(*ir.Load)
	if !ok || l.W != ir.Long {
		return false
	}

	m := l.From

	return m.Slot != nil && m.Slot.Routine != nil && m.Slot.Routine.Link == m.Slot &&
		!m.Deferred && m.Index == nil && m.Bit == nil && m.Offset == 0 && steadyFrame(m.Frame)
}

// value is the copier's hook for values: what stands in the copy for a
// value of the callee's that only a call can give. nil is "copy it as it
// is".
func (x *expansion) value(v ir.Value) ir.Value {
	switch v := v.(type) {
	case *ir.Arg:
		// The argument list's longword: the argument itself.
		return ir.CloneValue(x.call.Args[v.N-1])
	case *ir.Load:
		if v.W != ir.Long || !plainSlot(v.From) {
			return nil
		}

		// The static link, read: the link the call passed.
		if x.c.Link != nil && v.From.Slot == x.c.Link {
			return ir.CloneValue(x.call.Link)
		}

		// A parameter's address, read (to pass it on, say): the
		// address of the place it is.
		if at, ok := x.through[x.slots[v.From.Slot]]; ok {
			if at.Deferred && at.Offset == 0 {
				return &ir.Load{From: ir.Mem{Slot: at.Slot}, W: ir.Long}
			}

			return &ir.Addr{Of: ir.CloneMem(at)}
		}
	}

	return nil
}

// place is the copier's hook for places, given each after its parts were
// copied.
func (x *expansion) place(m ir.Mem) ir.Mem {
	// A variable of the block the callee is declared in, reached
	// through the static link, when that block is the caller: the link
	// the call passed is the caller's own frame pointer, and the
	// variable is one of its own.
	if reg, ok := m.Frame.(*ir.Register); ok && reg.N == ir.FP && m.Slot != nil && m.Slot.Routine == x.r {
		m.Frame = nil
	}

	at, ok := x.through[m.Slot]
	if !ok {
		return m
	}

	// What a parameter points at, at an offset and index: the place
	// its argument is, at that offset and index.
	if m.Deferred && m.Frame == nil {
		at = ir.CloneMem(at)
		at.Offset += m.Offset
		at.Index, at.Scale, at.Bit = m.Index, m.Scale, m.Bit

		return at
	}

	// Any other use needs the address in the slot.
	x.kept[m.Slot] = true

	return m
}

// datum is the copier's hook for constants: the caller's copy of one of
// the callee's, made the first time.
func (x *expansion) datum(d *ir.Datum) *ir.Datum {
	if !slices.Contains(x.c.Data, d) {
		return d
	}

	copies := x.in.data[x.r]
	if copies == nil {
		copies = map[*ir.Datum]*ir.Datum{}
		x.in.data[x.r] = copies
	}

	if to, ok := copies[d]; ok {
		return to
	}

	to := *d

	// A descriptor may point at another constant, and a format list at
	// its pictures.
	if d.Descriptor != nil {
		desc := *d.Descriptor
		if desc.Points != nil {
			desc.Points = x.datum(desc.Points)
		}

		to.Descriptor = &desc
	}

	to.Entries = slices.Clone(d.Entries)

	for i := range to.Entries {
		if p := to.Entries[i].Picture; p != nil {
			to.Entries[i].Picture = x.datum(p)
		}
	}

	to.Name = newDatumName(x.r)
	x.r.Data = append(x.r.Data, &to)
	copies[d] = &to
	x.cached = append(x.cached, d)

	return &to
}

// copier makes a copy of statements, terminators, and values that shares
// no node with the original, with other slots, blocks, and constants in
// place of the original's where it is told to. It is also how this file
// looks through code: a copier with hooks and no replacements visits
// every value and place, and the copy is thrown away.
//
// It works by reflection (package reflect: code that examines values of
// any type as the program runs), where the rest of the optimizer has a
// switch with a case for each kind of statement. The switches are right
// for passes that must understand each statement. A copy must only be
// complete, and a copy that missed one field of one statement type would
// leave the copied code storing into the original routine's frame: by
// reflection every field of every statement is copied, including those
// of statement types added after this was written.
type copier struct {
	// slots and blocks give what replaces a slot or a block; one that
	// isn't there stays (an outer block's variable, say).
	slots  map[*ir.Slot]*ir.Slot
	blocks map[*ir.Block]*ir.Block

	// datum, if it isn't nil, gives what replaces a constant.
	datum func(*ir.Datum) *ir.Datum

	// value, if it isn't nil, is given each value before it is copied:
	// what it returns goes in the copy as it is, nil meaning the value
	// is to be copied in the usual way.
	value func(ir.Value) ir.Value

	// place, if it isn't nil, is given each place (ir.Mem) after its
	// slot, index, and the rest were copied, and returns the place the
	// copy is to have.
	place func(ir.Mem) ir.Mem
}

// The types the copier and the walk for names tell apart.
var (
	valueType = reflect.TypeFor[ir.Value]()
	memType   = reflect.TypeFor[ir.Mem]()
	callType  = reflect.TypeFor[ir.Call]()
	irPackage = memType.PkgPath()
)

// isNode reports whether a pointer to type t points at a node of a
// routine's code, which a copy must have its own of: a statement, a
// value, a condition, a place. The package's other structures are what
// code refers to, not code: a copy refers to the same routine, STATIC
// variable, or descriptor (and to slots, blocks, and constants as the
// copier is told).
func isNode(t reflect.Type) bool {
	if t.Kind() != reflect.Struct || t.PkgPath() != irPackage {
		return false
	}

	switch t.Name() {
	case "Routine", "Program", "Entry", "Static", "Descriptor", "Inline", "DebugSlots", "GlobalValue",
		"Slot", "Block", "Datum":
		return false
	}

	return true
}

// stmt, term, and val are a copy of a statement, a terminator, and a
// value.
func (c *copier) stmt(s ir.Stmt) ir.Stmt {
	return c.copy(reflect.ValueOf(&s).Elem()).Interface().(ir.Stmt)
}

func (c *copier) term(t ir.Terminator) ir.Terminator {
	return c.copy(reflect.ValueOf(&t).Elem()).Interface().(ir.Terminator)
}

func (c *copier) val(v ir.Value) ir.Value {
	if v == nil {
		return nil
	}

	return c.copy(reflect.ValueOf(&v).Elem()).Interface().(ir.Value)
}

// copy is a copy of v, which may be anything a statement is made of.
func (c *copier) copy(v reflect.Value) reflect.Value {
	switch v.Kind() {
	case reflect.Interface:
		// A field that holds a statement, a value, a condition.
		if v.IsNil() {
			return v
		}

		if v.Type() == valueType && c.value != nil {
			if to := c.value(v.Interface().(ir.Value)); to != nil {
				return reflect.ValueOf(&to).Elem()
			}
		}

		to := reflect.New(v.Type()).Elem()
		to.Set(c.copy(v.Elem()))

		return to
	case reflect.Pointer:
		if v.IsNil() {
			return v
		}

		switch p := v.Interface().(type) {
		case *ir.Slot:
			if to, ok := c.slots[p]; ok {
				return reflect.ValueOf(to)
			}

			return v
		case *ir.Block:
			if to, ok := c.blocks[p]; ok {
				return reflect.ValueOf(to)
			}

			return v
		case *ir.Datum:
			if c.datum != nil {
				return reflect.ValueOf(c.datum(p))
			}

			return v
		}

		if !isNode(v.Type().Elem()) {
			return v
		}

		to := reflect.New(v.Type().Elem())
		to.Elem().Set(c.copy(v.Elem()))

		return to
	case reflect.Struct:
		// A structure of another package's (a source position, a
		// floating value) is a value: the copy has the same.
		t := v.Type()
		if t.PkgPath() != irPackage {
			return v
		}

		to := reflect.New(t).Elem()
		to.Set(v)

		for i := range t.NumField() {
			if t.Field(i).IsExported() {
				to.Field(i).Set(c.copy(v.Field(i)))
			}
		}

		if t == memType && c.place != nil {
			to.Set(reflect.ValueOf(c.place(to.Interface().(ir.Mem))))
		}

		return to
	case reflect.Slice:
		if v.IsNil() {
			return v
		}

		to := reflect.MakeSlice(v.Type(), v.Len(), v.Len())
		for i := range v.Len() {
			to.Index(i).Set(c.copy(v.Index(i)))
		}

		return to
	}

	// A number, a string, a flag.
	return v
}
