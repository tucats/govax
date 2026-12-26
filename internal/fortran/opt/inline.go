package opt

import (
	"slices"
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/fortran/ast"
	"github.com/tucats/govax/internal/fortran/ir"
	"github.com/tucats/govax/internal/fortran/sema"
)

// Inlining: a call of a small procedure replaced by the procedure's own code
// (docs/planning/PHASE-206 - FORTRAN performance.md, subtask 11).
//
// # Background, for a reader new to this
//
// A call is expensive on a VAX. For
//
//	S = S + SQ(I)
//	...
//	INTEGER FUNCTION SQ(N)
//	SQ = N * N
//	END
//
// the caller pushes I's address and executes CALLS, which pushes a frame of
// five longwords or more (the saved registers, the old AP, FP, and PC); SQ
// reads N through the address it was given, twice, leaves its value in R0,
// and executes RET, which pops all of that again. That is some twenty reads
// and writes of memory around one multiplication. Worse, a variable whose
// address is passed has to live in memory, since SQ might read or change it
// through the address.
//
// Inlining (also "inline expansion", or "expanding a call in line") puts a
// copy of SQ's statements where the call was:
//
//	as lowered                       with the call expanded
//
//	B4:  call SQ(ref I) -> $T1       B4:  jump X2
//	     S = S + $T1                 X2:  $T1 = I * I       ; SQ's code
//	                                      jump X1
//	                                 X1:  S = S + $T1
//
// No call, no frame, no argument list. N has become I itself, so I can stay
// in a register, and every later pass sees SQ's statements as part of the
// caller: forward carries constants into them, dead code takes out the
// copies, and the allocator gives their values registers.
//
// The cost is size: each call expanded is another copy of the procedure. So
// only a small procedure is expanded (inlineSize), and a caller grows by no
// more than inlineGrowth.
//
// This runs before the passes, on every routine as lowering left it but for
// what Results did to its calls (BeforeInline, opt.go), and it is the only
// step that looks at more than one routine at a time.
//
// # How a call is expanded
//
// The words: the "caller" is the routine the call is in, the "callee" the
// routine called. Only a callee in the same source file can be expanded,
// since that is all the compiler has the code of: a module's procedures
// called from the module's own file, internal procedures, and FORTRAN 77's
// subprograms that share a file with their callers. (FCALC's modules are a
// file each, so its calls from one module to another stay calls.)
//
//  1. The caller's block is split at the call: what came before it stays,
//     and what came after goes to a new block (the "continuation").
//
//  2. Every block of the callee gets a copy, put between the two, and the
//     statements are copied with the callee's places replaced by the
//     caller's (the copier, below):
//
//     - a cell of the callee's (a variable, a temporary, a loop's count)
//     becomes a new cell of the caller's, named $Xn.NAME for the caller's
//     nth expansion;
//     - a variable in a common block or a module is the same storage
//     whoever names it, and becomes the caller's cell for that storage;
//     - a constant in the callee's read-only data gets a copy in the
//     caller's;
//     - a dummy argument becomes the actual argument (below).
//
//  3. Each RETURN of the callee becomes a jump to the continuation, after
//     storing the function's value where the call wanted it (or with the
//     value there already: shareResult).
//
// # Dummy arguments
//
// FORTRAN passes every argument by reference: the callee has the address of
// the caller's variable, and N in the callee means "what that address
// points at". The call "SQ(ref I)" names the place, I, and when that place
// is at a fixed address (a cell, a constant, the caller's own dummy
// argument, with no subscript to evaluate) then every "@N" of the callee is
// simply that place, at whatever offset the callee reached into it.
//
// When the place takes computing, A(J) or a pointer's target, its address
// is computed once, into a new temporary, as the call would have computed
// it, and the callee's statements reach the argument through the temporary
// ("@$X1.A1"). J may change while the callee runs; the element passed
// doesn't. The temporary's cell says where its address points (ir.Cell's
// Points), so that the other passes know what a store through it can
// change.
//
// The optimizer takes two different dummy arguments never to be the same
// storage, the language's rule (places.go). The copy doesn't lean on that:
// its places are the caller's real ones, and overlap when they do.
//
// # A callee's variables
//
// VAX FORTRAN keeps a subprogram's variables in static storage, so a
// program may find a variable's value from the last call (Decision 2 of the
// phase). A copy's variables are the caller's, a different cell for each
// call expanded, so a callee is expanded only if none of its variables can
// be read before it is assigned on some path from its entry
// (usedUnassigned), none has SAVE, STATIC, DATA, or shares storage by
// EQUIVALENCE. Such a variable holds nothing from one call to the next that
// the program can see.
//
// # What isn't expanded
//
// A callee stays a call (fits's reasons) if it is over the size limit; has
// ENTRY statements, alternate returns, internal procedures of its own, or
// variable format expressions; is RECURSIVE or has AUTOMATIC variables; has
// a dummy argument that is CHARACTER, assumed-shape, adjustable, OPTIONAL,
// a POINTER, a TARGET, or a procedure; has I/O statements, FORMATs, or
// anything else that needs a descriptor or a block of FTNRTL's; makes room
// on the stack; or is compiled with different /CHECK options than its
// caller, since overflow and underflow checking belong to a routine's
// entry mask.
//
// A call stays a call if its arguments don't number the callee's dummies,
// if one is passed by value or is a procedure, or if the caller takes the
// function's value as another type than the function returns.
//
// Nothing is expanded in a file that calls LIB$ESTABLISH or LIB$REVERT: a
// condition handler belongs to a routine's frame, and code moved to
// another frame would run under another routine's handler.
//
// # Tracebacks
//
// A traceback has a row for each call on the stack. Code expanded in line
// has no call, so each copied block says which expansion it belongs to
// (ir.Block's Inline), the code generator brackets each stretch with
// comments, and MACRO and the traceback make the missing rows from them
// (internal/dbgtable's InlineBegin), as Phase 205 arranged for PL/I.
//
// With /DEBUG's symbols nothing is expanded (Optimize): the debugger steps
// by calls, a breakpoint at a routine must stop every call of it, and
// MACRO's line table, the only one a module has then, knows nothing of
// these comments.

// The limits.
const (
	// inlineSize is the largest callee expanded: its statements and blocks,
	// counted after its own calls were expanded. Measured on FCALC: its
	// memory references fall as the limit rises to 48 and no further (64
	// saves nothing more), while its image grows all the way, by a fifth at
	// 48.
	inlineSize = 48

	// inlineGrowth is the most a caller may grow by, in the same measure.
	inlineGrowth = 400
)

// The states of a routine while calls are expanded.
const (
	unseen = iota
	expanding
	expanded
)

// inliner is the pass's state for one source file.
type inliner struct {
	// byName are the routines a call can name: every subroutine and
	// function of the file, by its entry's name.
	byName map[string]*ir.Routine

	// state is how far each routine's own calls have been looked at. A
	// callee's calls are expanded before it is copied anywhere, so that a
	// copy has them already; a routine met again while its own calls are
	// being expanded (a cycle of calls) is left a call.
	state map[*ir.Routine]int

	// shapes are what's known of each routine as a callee.
	shapes map[*ir.Routine]*shape

	// expansions counts each caller's expansions, for its new cells' names,
	// blocks its new blocks, temps its new $T temporaries, constants its
	// new constants, and grown how much it has grown.
	expansions, blocks, constants, grown map[*ir.Routine]int

	// data is each caller's copy of a callee's constant, made once however
	// many calls are expanded.
	data map[*ir.Routine]map[*ir.Datum]*ir.Datum
}

// Inline expands the calls of small procedures in the routines of one source
// file, in place.
func Inline(routines []*ir.Routine) {
	in := &inliner{
		byName:     map[string]*ir.Routine{},
		state:      map[*ir.Routine]int{},
		shapes:     map[*ir.Routine]*shape{},
		expansions: map[*ir.Routine]int{},
		blocks:     map[*ir.Routine]int{},
		constants:  map[*ir.Routine]int{},
		grown:      map[*ir.Routine]int{},
		data:       map[*ir.Routine]map[*ir.Datum]*ir.Datum{},
	}

	for _, r := range routines {
		if establishesHandlers(r) {
			return
		}

		if r.Kind == ir.Subroutine || r.Kind == ir.Function {
			in.byName[r.Name] = r
		}
	}

	for _, r := range routines {
		in.expand(r)
	}
}

// establishesHandlers reports whether r calls LIB$ESTABLISH or LIB$REVERT.
func establishesHandlers(r *ir.Routine) bool {
	for _, b := range r.Blocks {
		for _, st := range b.Stmts {
			if call, ok := st.(*ir.Call); ok && (call.Routine == "LIB$ESTABLISH" || call.Routine == "LIB$REVERT") {
				return true
			}
		}
	}

	return false
}

// expand expands the calls in r that can be.
func (in *inliner) expand(r *ir.Routine) {
	if in.state[r] != unseen {
		return
	}

	in.state[r] = expanding

	// The blocks change as calls are expanded: after one, the rest of its
	// block is in the continuation, which comes after the copies. The
	// copies themselves need no look: their calls were looked at when the
	// callee's were.
	for at := 0; at < len(r.Blocks); at++ {
		b := r.Blocks[at]

		for i, st := range b.Stmts {
			call, ok := st.(*ir.Call)
			if !ok {
				continue
			}

			if callee := in.callee(r, call); callee != nil {
				in.expandAt(r, at, i, call, callee)

				// The continuation is the block after the copies.
				at += len(callee.Blocks)

				break
			}
		}
	}

	in.state[r] = expanded
}

// callee is the routine the call in r names, if the call can be expanded;
// nil otherwise.
func (in *inliner) callee(r *ir.Routine, call *ir.Call) *ir.Routine {
	if call.Through != nil || call.Routine == "" {
		return nil
	}

	// A routine met while its own calls are being expanded is r itself, or
	// one that calls r: a cycle, which has no end to expand to.
	callee := in.byName[call.Routine]
	if callee == nil || in.state[callee] == expanding {
		return nil
	}

	// The callee's own calls first, so that its size counts them.
	in.expand(callee)

	sh := in.shapeOf(callee)
	if sh.why != "" || in.grown[r]+sh.size > inlineGrowth {
		return nil
	}

	// Overflow and underflow checking are the entry mask's, one routine's.
	if r.Checks != callee.Checks {
		return nil
	}

	// The arguments must be the dummies, one for one, each a place. A unit
	// may call an external procedure of its file with any arguments at
	// all, right or wrong; a call does what it does, and this doesn't
	// guess.
	if len(call.Args) != len(callee.Params) {
		return nil
	}

	for _, a := range call.Args {
		if a.Ref == nil {
			return nil
		}
	}

	// The function's value must be of the type the caller takes it as.
	switch {
	case callee.Result == ir.None:
		if call.Result != nil {
			return nil
		}
	case call.Result != nil && call.Result.T != callee.Result:
		return nil
	}

	// A host's cell that the callee reaches must be one the caller reaches
	// too: so it is when the caller is the host or another of its internal
	// procedures, and nothing else can call an internal procedure, so this
	// refuses nothing today. It is here because the copy would be wrong
	// without it: a new cell where the host's own was meant. A module's or a
	// common block's is anyone's.
	for _, c := range sh.foreign {
		if c.Common == nil && !mayName(r, c) {
			return nil
		}
	}

	return callee
}

// mayName reports whether routine r may name the cell c: its own, or one of
// a routine it is inside.
func mayName(r *ir.Routine, c *ir.Cell) bool {
	for h := r; h != nil; h = h.Host {
		if slices.Contains(h.Cells, c) {
			return true
		}
	}

	return false
}

// shape is what's known of a routine as a callee.
type shape struct {
	// why says why the routine's calls can't be expanded, "" if they can.
	why string

	// size is its statements and blocks.
	size int

	// written are the dummy arguments it stores through. Such a dummy
	// can't become a constant the caller passed.
	written map[*ir.Param]bool

	// foreign are the cells it names that aren't its own: its host's, or
	// its module's.
	foreign []*ir.Cell
}

// shapeOf is r's shape, worked out once.
func (in *inliner) shapeOf(r *ir.Routine) *shape {
	if sh, ok := in.shapes[r]; ok {
		return sh
	}

	sh := &shape{written: map[*ir.Param]bool{}}
	in.shapes[r] = sh
	sh.why = fits(r, sh)

	return sh
}

// fits says why calls of r can't be expanded (see "What isn't expanded"
// above), or "" if they can, and fills in the rest of its shape. The reasons
// are for the tests, and for anyone asking why a call stayed a call.
func fits(r *ir.Routine, sh *shape) string {
	if (r.Kind != ir.Subroutine && r.Kind != ir.Function) || len(r.Blocks) == 0 || r.Unit == nil {
		return "not a procedure with code"
	}

	for _, b := range r.Blocks {
		sh.size += len(b.Stmts) + 1
	}

	if sh.size > inlineSize {
		return "too large"
	}

	// What ties a routine to a frame or an argument list of its own.
	switch {
	case len(r.Entries) > 0:
		return "ENTRY statements"
	case len(r.VFEs) > 0:
		return "variable format expressions"
	case r.Reentrant:
		return "RECURSIVE"
	case r.FrameSize > 0:
		return "AUTOMATIC variables"
	case r.HostFP != nil || r.HostFrame:
		return "its host's frame"
	case len(r.Unit.Contains) > 0:
		return "internal procedures"
	case r.Selector != nil:
		return "entry points of several types"
	}

	// Values the program may ask to find again at the next call.
	if r.Unit.SaveAll || len(r.Initials) > 0 {
		return "saved or initialized variables"
	}

	// Read-only data that is more than a value: descriptors and FTNRTL's
	// blocks hold addresses of the routine's cells.
	for _, d := range r.Data {
		if d.Kind != ir.ConstantDatum && d.Kind != ir.TextDatum && d.Kind != ir.ArrayDatum {
			return "a descriptor or an I/O block, " + d.Name
		}
	}

	for _, p := range r.Params {
		if p.Through != nil || p.Sym == nil || p.Sym.Optional || p.Sym.Pointer || p.Sym.Target ||
			p.Sym.Allocatable || p.Sym.Volatile {
			return "the dummy argument " + p.Name
		}
	}

	own := map[*ir.Cell]bool{}

	var variables, local []*ir.Cell

	for _, c := range r.Cells {
		own[c] = true

		if c.Located() || c.Register != 0 || c.Frame {
			return "the cell " + c.Name
		}

		if c.Common != nil {
			continue
		}

		switch c.Kind {
		// The compiler's cells that hold a value for a statement or a loop:
		// each is set before it is read.
		case ir.TempCell, ir.CountCell, ir.LimitCell, ir.StepCell, ir.IndexCell, ir.TextCell, ir.ArrayTempCell:
			if c.Sym != nil {
				return "the cell " + c.Name
			}

		case ir.VariableCell, ir.ArrayCell, ir.ResultCell:
			if c.Sym == nil || c.Sym.AsksStatic() || c.Sym.Volatile || c.Sym.Target || c.Sym.Pointer || c.Sym.Allocatable {
				return "the variable " + c.Name
			}

			variables = append(variables, c)

		// Descriptors, a FORMAT's parsed form, and the rest: storage with a
		// meaning that a copy wouldn't have.
		default:
			return "the cell " + c.Name
		}

		local = append(local, c)
	}

	// Two cells sharing storage (EQUIVALENCE) would be two separate cells
	// once copied.
	for i, c := range local {
		for _, o := range local[:i] {
			if c.Offset < o.Offset+o.Size && o.Offset < c.Offset+c.Size {
				return "variables sharing storage"
			}
		}
	}

	// The code: a copier that copies nothing looks at every statement, as
	// the copy will.
	look := &copier{callee: r, own: own, scan: sh}

	for _, b := range r.Blocks {
		for _, st := range b.Stmts {
			look.stmt(st)
		}

		look.terminator(b.End, nil, nil)
	}

	if look.bad != "" {
		return look.bad
	}

	if v := usedUnassigned(r, variables); v != nil {
		return "the variable " + v.Name + ", used before it is assigned"
	}

	return ""
}

// usedUnassigned looks for one of the variables (cells of r) that isn't
// assigned, the whole of it, before anything else is done with it, on every
// path from r's entry, and returns it; nil if there is none, when no
// variable's value from an earlier call is ever seen.
//
// This is a "must" analysis: for each block, the set of variables that are
// certainly assigned when control reaches it, which is those assigned at the
// end of every block that can come before it. It starts by supposing a block
// not yet reached has everything assigned, and takes away what some way in
// doesn't assign, until nothing changes; sets only shrink, so a use found
// unassigned at any time stays so.
func usedUnassigned(r *ir.Routine, variables []*ir.Cell) *ir.Cell {
	if len(variables) == 0 {
		return nil
	}

	index := map[*ir.Cell]int{}
	for i, c := range variables {
		index[c] = i
	}

	// whole reports whether storing size bytes at m assigns the whole of
	// one of the variables.
	whole := func(m *ir.Mem, size int) bool {
		if m == nil || m.Cell == nil || m.Offset != 0 || m.Index != nil || m.Ptr != nil {
			return false
		}

		_, ok := index[m.Cell]

		return ok && size == m.Cell.Size
	}

	entry := r.Blocks[0]
	atStart := map[*ir.Block][]bool{entry: make([]bool, len(variables))}
	work := []*ir.Block{entry}

	for len(work) > 0 {
		b := work[len(work)-1]
		work = work[:len(work)-1]
		assigned := slices.Clone(atStart[b])

		var unassigned *ir.Cell

		// use looks at every place st touches but the one it assigns.
		use := memWalker{}

		var assigns *ir.Mem

		use.visit = func(m *ir.Mem, _ memRole, _ bool) {
			if m == assigns || m.Cell == nil {
				return
			}

			if i, is := index[m.Cell]; is && !assigned[i] {
				unassigned = m.Cell
			}
		}

		for _, st := range b.Stmts {
			assigns = nil

			switch st := st.(type) {
			case *ir.Assign:
				if whole(st.Dst, st.Dst.T.Size()) {
					assigns = st.Dst
				}

			case *ir.CharMove:
				if n, is := st.Dst.Len.(*ir.Const); is && whole(st.Dst.Mem, int(n.Int())) {
					assigns = st.Dst.Mem
				}

			case *ir.Call:
				switch {
				case st.Result != nil && whole(st.Result, st.Result.T.Size()):
					assigns = st.Result

				// A function gives the place its hidden argument names a
				// value, all of it: that is what the argument is for.
				case st.Hidden && len(st.Args) > 0 && st.Args[0].Ref != nil && st.Args[0].Ref.Cell != nil &&
					whole(st.Args[0].Ref, st.Args[0].Ref.Cell.Size):
					assigns = st.Args[0].Ref
				}
			}

			use.stmt(st)

			if assigns != nil {
				assigned[index[assigns.Cell]] = true
			}
		}

		assigns = nil
		use.terminator(b.End)

		if unassigned != nil {
			return unassigned
		}

		for _, next := range successors(b.End) {
			was, seen := atStart[next]

			switch {
			case !seen:
				atStart[next] = slices.Clone(assigned)
				work = append(work, next)

			default:
				changed := false

				for i := range was {
					if was[i] && !assigned[i] {
						was[i], changed = false, true
					}
				}

				if changed {
					work = append(work, next)
				}
			}
		}
	}

	return nil
}

// successors are the blocks t can go to. (An assigned GO TO's aren't known
// from the statement alone; no callee has one.)
func successors(t ir.Terminator) []*ir.Block {
	switch t := t.(type) {
	case *ir.Jump:
		return []*ir.Block{t.To}
	case *ir.Branch:
		return []*ir.Block{t.True, t.False}
	case *ir.Switch:
		return append(slices.Clone(t.Targets), t.Else)
	case *ir.Sign:
		return []*ir.Block{t.Neg, t.Zero, t.Pos}
	}

	return nil
}

// expandAt expands the call that is statement i of r's block at, a call of
// callee.
func (in *inliner) expandAt(r *ir.Routine, at, i int, call *ir.Call, callee *ir.Routine) {
	sh := in.shapes[callee]
	b := r.Blocks[at]

	in.expansions[r]++
	in.grown[r] += sh.size

	c := &copier{
		in:       in,
		caller:   r,
		callee:   callee,
		own:      map[*ir.Cell]bool{},
		number:   in.expansions[r],
		cells:    map[*ir.Cell]*ir.Cell{},
		blocks:   map[*ir.Block]*ir.Block{},
		binds:    map[*ir.Param]*binding{},
		assigns:  map[*ir.Assign]*ir.Assign{},
		branches: map[*ir.Branch]*ir.Branch{},
		scopes:   map[*ir.Inline]*ir.Inline{},
		scope:    &ir.Inline{Routine: entryName(callee), Call: call.Source()},
	}

	for _, cell := range callee.Cells {
		c.own[cell] = true
	}

	// The continuation: what came after the call, and the block's end. (The
	// block is the routine's own code, never a copy: expand passes over the
	// copies. So neither it nor the continuation is inside an expansion,
	// and this one has no parent.)
	rest := &ir.Block{Name: in.blockName(r), Stmts: slices.Clone(b.Stmts[i+1:]), End: b.End}
	b.Stmts = b.Stmts[:i:i]

	// The arguments, in order, as a call computes them.
	for n, p := range callee.Params {
		c.bind(p, call.Args[n].Ref, sh.written[p], call.Source(), b)
	}

	c.shareResult(call)

	// A copy of each block first, so that a branch can name any of them.
	copies := make([]*ir.Block, len(callee.Blocks))

	for n, from := range callee.Blocks {
		copies[n] = &ir.Block{Name: in.blockName(r), Note: from.Note, Inline: c.scopeOf(from.Inline)}
		c.blocks[from] = copies[n]
	}

	copies[0].Note = callee.Unit.Path() + ", expanded in line"

	for n, from := range callee.Blocks {
		to := copies[n]

		for _, st := range from.Stmts {
			to.Stmts = append(to.Stmts, c.stmt(st))
		}

		value, end := c.terminator(from.End, rest, call.Result)
		to.Stmts = append(to.Stmts, value...)
		to.End = end
	}

	b.End = ir.NewJump(call.Source(), copies[0])
	r.Blocks = slices.Insert(r.Blocks, at+1, append(copies, rest)...)

	// The callee's DO loops are the caller's now, for do limits to find.
	for _, loop := range callee.Counted {
		if l := c.counted(loop); l != nil {
			r.Counted = append(r.Counted, l)
		}
	}
}

// shareResult lets the temporary the call wanted the function's value in
// stand for the callee's own cell for its value, where it can, so that no
// copy from one to the other is needed at each RETURN:
//
//	$X1.SQ = I * I             $T1 = I * I
//	$T1 = $X1.SQ        not
//
// The value is then stored early, where the callee assigns its function's
// name, and perhaps more than once. So it can only when nothing the callee
// does could read the place meanwhile: the place is the whole of a
// temporary or a plain variable of the caller's own (not in COMMON, where
// the callee may name it; not one an internal procedure reaches; not
// VOLATILE or a TARGET), sharing storage with no other cell, and no
// argument names it.
func (c *copier) shareResult(call *ir.Call) {
	to := call.Result
	if to == nil || to.Cell == nil || !exact(to, to.Cell.T) {
		return
	}

	cell := to.Cell

	if cell.Sym != nil && cell.Sym.Target {
		return
	}

	// Reached covers a host's cell too, when the caller is an internal
	// procedure: its naming the cell is what makes the cell reached.
	if cell.Common != nil || cell.Register != 0 || cell.Reached || to.Volatile || cell.Located() {
		return
	}

	for _, o := range c.caller.Cells {
		if o != cell && o.Common == nil && o.Register == 0 && o.Frame == cell.Frame &&
			o.Offset < cell.Offset+cell.Size && cell.Offset < o.Offset+o.Size {
			return
		}
	}

	// The callee's cell for its value: one, of the same type and size.
	var value *ir.Cell

	for _, cell := range c.callee.Cells {
		if cell.Kind == ir.ResultCell {
			if value != nil {
				return
			}

			value = cell
		}
	}

	// (A record of eight bytes or fewer comes back in R0 and R1, a quadword,
	// from a cell that isn't one: such a value is copied.)
	if value == nil || value.T != to.T {
		return
	}

	// No argument may be the temporary, or be found through it.
	for _, a := range call.Args {
		named := false

		w := memWalker{visit: func(m *ir.Mem, _ memRole, _ bool) {
			named = named || m.Cell == to.Cell
		}}
		w.use(a.Ref, roleAddress)

		if named {
			return
		}
	}

	c.cells[value] = to.Cell
	c.shared = value
}

// entryName is the name a traceback knows r's code by: its own entry's, or
// for an internal procedure, which has no global entry, that of the routine
// it is in.
func entryName(r *ir.Routine) string {
	for !r.Global() {
		r = r.Host
	}

	return r.Name
}

// blockName is a new block's name in r: X1, X2, ..., which no other pass
// uses.
func (in *inliner) blockName(r *ir.Routine) string {
	in.blocks[r]++

	return "X" + strconv.Itoa(in.blocks[r])
}

// binding is what a dummy argument of the callee is in one expansion: the
// place the call passed, and, if that place's address had to be computed,
// the temporary holding it.
type binding struct {
	arg  *ir.Mem
	temp *ir.Cell
}

// copier copies a callee's statements for one expansion, each of the
// callee's places replaced by the caller's (see "How a call is expanded"
// above). With scan set it copies nothing into any routine: it only looks,
// for fits, noting in the shape what it finds and setting bad at what can't
// be copied. One type switch then serves both, so that what is checked is
// what is copied.
type copier struct {
	in             *inliner
	caller, callee *ir.Routine

	// own are the callee's own cells.
	own map[*ir.Cell]bool

	// number is which of the caller's expansions this is, for names.
	number int

	// What has a copy already: cells, blocks, the dummies' bindings, and the
	// statements a DO loop's record names.
	cells    map[*ir.Cell]*ir.Cell
	blocks   map[*ir.Block]*ir.Block
	binds    map[*ir.Param]*binding
	assigns  map[*ir.Assign]*ir.Assign
	branches map[*ir.Branch]*ir.Branch

	// scope is this expansion, and scopes the copies of the expansions the
	// callee already had in it, which are inside this one now.
	scope  *ir.Inline
	scopes map[*ir.Inline]*ir.Inline

	// shared is the callee's cell for its function's value, when the
	// caller's temporary for the value stands for it (shareResult).
	shared *ir.Cell

	// scan, bad: see above. inPointer counts the computed addresses the
	// copier is inside.
	scan      *shape
	bad       string
	inPointer int

	// keep says to copy a place as it is, changing nothing: a copy of one
	// of the caller's own places.
	keep bool
}

// bind decides what the dummy argument p is in this expansion, given the
// place arg the call passed; written says the callee stores through p. If
// the place's address takes computing, the statement that computes it is
// added to block b, for the statement from.
func (c *copier) bind(p *ir.Param, arg *ir.Mem, written bool, from ast.Stmt, b *ir.Block) {
	// A place at a fixed address is the dummy, wherever the callee names
	// it. A constant can't be stored into, so a dummy the callee stores
	// through is left an address: the program is wrong if the store ever
	// runs, and wrong the way it was.
	//
	// The caller's own record dummy passed on is such a place too: what its
	// argument list's longword points at (ir.ArgPointer).
	_, ownDummy := arg.Ptr.(*ir.ArgPointer)

	if arg.Index == nil && (arg.Ptr == nil || ownDummy) && !(arg.Datum != nil && written) {
		c.binds[p] = &binding{arg: arg}

		return
	}

	temp := c.caller.NewCell(c.name("A"+strconv.Itoa(p.Index)), ir.TempCell, ir.Long, ir.Long.Size())
	temp.From = c.callee.Unit.Path()
	temp.Of = p.Name + "'s address"

	// Where the address points, for the passes that ask what a store
	// through it can change (places.go): somewhere in the variable or the
	// array the place is part of.
	points := *arg
	points.Index = nil
	temp.Points = &points

	b.Stmts = append(b.Stmts, ir.NewAssign(from, &ir.Mem{Cell: temp, T: ir.Long}, &ir.Addr{Mem: arg}))
	c.binds[p] = &binding{arg: arg, temp: temp}
}

// name is a new cell's name in the caller: $Xn. and the callee's name for
// it, n being the expansion. A FORTRAN name has no period, and the
// compiler's own begin with other letters, so it is no other cell's.
func (c *copier) name(base string) string {
	return "$X" + strconv.Itoa(c.number) + "." + base
}

// scopeOf is the copy's expansion for a block of the callee's in the
// expansion s: this one for the callee's own code, and inside it a copy of
// each expansion the callee had.
func (c *copier) scopeOf(s *ir.Inline) *ir.Inline {
	if s == nil {
		return c.scope
	}

	if n, ok := c.scopes[s]; ok {
		return n
	}

	n := &ir.Inline{Routine: s.Routine, Call: s.Call, Parent: c.scopeOf(s.Parent)}
	c.scopes[s] = n

	return n
}

// stmt is the copy of st.
func (c *copier) stmt(st ir.Stmt) ir.Stmt {
	switch st := st.(type) {
	case *ir.Assign:
		c.stores(st.Dst)

		n := ir.NewAssign(st.Source(), c.mem(st.Dst), c.expr(st.Src))
		n.InPlace, n.Moved, n.Steps = st.InPlace, st.Moved, st.Steps

		if c.assigns != nil {
			c.assigns[st] = n
		}

		return n

	case *ir.CharMove:
		c.stores(st.Dst.Mem)

		n := *st
		n.Dst, n.Src = c.text(st.Dst), c.text(st.Src)

		return &n

	case *ir.Call:
		// A dummy procedure's call goes through the argument list; an
		// internal procedure's may pass its host's frame; and a routine
		// that calls itself isn't one to copy into anything.
		if st.Through != nil || st.Local || (c.scan != nil && st.Routine == c.callee.Name) {
			c.refuse("a call through a dummy procedure, of an internal procedure, or of itself")
		}

		c.stores(st.Result)

		n := *st
		n.Args = make([]ir.Arg, len(st.Args))

		for i, a := range st.Args {
			n.Args[i] = ir.Arg{Ref: c.mem(a.Ref), Value: c.expr(a.Value), Routine: a.Routine}
		}

		n.Result, n.Through = c.mem(st.Result), c.mem(st.Through)

		return &n
	}

	// StackAllocate and its kind: room on the stack that RET gives back.
	c.refuse("storage made on the stack")

	return st
}

// refuse notes why the callee can't be copied: the first reason found.
func (c *copier) refuse(why string) {
	if c.bad == "" {
		c.bad = why
	}
}

// stores notes, when only looking, that the callee stores at m.
func (c *copier) stores(m *ir.Mem) {
	if c.scan != nil && m != nil && m.Param != nil {
		c.scan.written[m.Param] = true
	}
}

// terminator is the copy of the callee's terminator t. A RETURN becomes a
// jump to rest, the continuation, after the statements returned first: the
// function's value stored at result, where the call wanted it (nil if it
// wanted none).
func (c *copier) terminator(t ir.Terminator, rest *ir.Block, result *ir.Mem) ([]ir.Stmt, ir.Terminator) {
	switch t := t.(type) {
	case *ir.Jump:
		n := *t
		n.To = c.blocks[t.To]

		return nil, &n

	case *ir.Branch:
		n := *t
		n.Cond, n.True, n.False = c.expr(t.Cond), c.blocks[t.True], c.blocks[t.False]

		if c.branches != nil {
			c.branches[t] = &n
		}

		return nil, &n

	case *ir.Switch:
		n := *t
		n.Index, n.Else = c.expr(t.Index), c.blocks[t.Else]
		n.Targets = make([]*ir.Block, len(t.Targets))

		for i, to := range t.Targets {
			n.Targets[i] = c.blocks[to]
		}

		return nil, &n

	case *ir.Sign:
		n := *t
		n.Value, n.Neg, n.Zero, n.Pos = c.expr(t.Value), c.blocks[t.Neg], c.blocks[t.Zero], c.blocks[t.Pos]

		return nil, &n

	case *ir.NoReturn:
		n := *t

		return nil, &n

	case *ir.Return:
		if c.scan != nil {
			// A function's value in R0 must be of the function's type; a
			// subroutine's value is an alternate return's number, which
			// the caller branches on.
			valued := c.callee.Result != ir.None

			if t.VFE || valued != (t.Value != nil) || (valued && t.Value.Type() != c.callee.Result) {
				c.refuse("a RETURN with a value of another type, or an alternate return")
			}

			c.expr(t.Value)

			return nil, t
		}

		var value []ir.Stmt

		// No copy if the value is in the place already (shareResult).
		if load, ok := t.Value.(*ir.Load); ok && c.shared != nil && load.Mem.Cell == c.shared && exact(load.Mem, c.shared.T) {
			return nil, ir.NewJump(t.Source(), rest)
		}

		if t.Value != nil && result != nil {
			value = []ir.Stmt{ir.NewAssign(t.Source(), (&copier{keep: true}).mem(result), c.expr(t.Value))}
		}

		return value, ir.NewJump(t.Source(), rest)
	}

	// An assigned GO TO.
	c.refuse("an assigned GO TO")

	return nil, t
}

// counted is the copy of a DO loop's record, or nil if the loop is one the
// copy doesn't describe: its variable or its count isn't a cell of the
// callee's own, or a statement it names wasn't copied.
func (c *copier) counted(l *ir.CountedLoop) *ir.CountedLoop {
	if l.Var.Cell == nil || !c.own[l.Var.Cell] || l.Count.Cell == nil || !c.own[l.Count.Cell] {
		return nil
	}

	n := &ir.CountedLoop{
		Var:     c.mem(l.Var),
		Limit:   c.expr(l.Limit),
		Step:    l.Step,
		Count:   c.mem(l.Count),
		Set:     c.assigns[l.Set],
		Advance: c.assigns[l.Advance],
		Less:    c.assigns[l.Less],
		Close:   c.branches[l.Close],
		Body:    c.blocks[l.Body],
	}

	if l.Test != nil {
		if n.Test = c.branches[l.Test]; n.Test == nil {
			return nil
		}
	}

	if n.Set == nil || n.Advance == nil || n.Less == nil || n.Close == nil || n.Body == nil {
		return nil
	}

	return n
}

// text is the copy of a CHARACTER value's place.
func (c *copier) text(t ir.Text) ir.Text {
	return ir.Text{Mem: c.mem(t.Mem), Len: c.expr(t.Len)}
}

// mem is the copy of the place m: the same offset, index, and type, at the
// caller's cell, constant, or argument for the callee's.
func (c *copier) mem(m *ir.Mem) *ir.Mem {
	if m == nil {
		return nil
	}

	n := *m

	if m.Index != nil {
		n.Index = c.expr(m.Index)
	}

	// A record dummy's field is reached from the address in the argument
	// list (ir.ArgPointer): the dummy's place by another name.
	if through, ok := m.Ptr.(*ir.ArgPointer); ok && !c.keep {
		n.Ptr = nil
		c.param(&n, through.Param)

		return &n
	}

	if m.Ptr != nil {
		c.inPointer++
		n.Ptr = c.expr(m.Ptr)
		c.inPointer--
	}

	if c.keep {
		return &n
	}

	switch {
	case m.Cell != nil:
		n.Cell = c.cell(m.Cell)
	case m.Datum != nil:
		n.Datum = c.datum(m.Datum)
	case m.Param != nil:
		c.param(&n, m.Param)
	}

	return &n
}

// param makes n, a copy of a place whose base is the callee's dummy
// argument p, the place in the caller: the argument itself, n's offset
// further into it, or what the temporary holding its address points at.
func (c *copier) param(n *ir.Mem, p *ir.Param) {
	if c.scan != nil {
		// A dummy whose address is found by reading through it is one
		// with a descriptor: CHARACTER, or an assumed-shape array.
		if c.inPointer > 0 || !slices.Contains(c.callee.Params, p) {
			c.refuse("a dummy argument with a descriptor, " + p.Name)
		}

		return
	}

	bound := c.binds[p]
	n.Param = nil
	n.Volatile = n.Volatile || bound.arg.Volatile

	if bound.temp != nil {
		n.Ptr = &ir.Load{Mem: &ir.Mem{Cell: bound.temp, T: ir.Long}}
		n.Pointee = bound.arg.Pointee

		return
	}

	n.Cell, n.Datum, n.Param = bound.arg.Cell, bound.arg.Datum, bound.arg.Param
	n.Offset += bound.arg.Offset

	// The caller's own record dummy (bind).
	if own, ok := bound.arg.Ptr.(*ir.ArgPointer); ok {
		n.Ptr = &ir.ArgPointer{Param: own.Param}
	}

	// A place named by a dummy argument is @n(AP), which has no room for an
	// offset: the code generator makes the offset part of the index, and
	// can only if it is a whole number of the place's elements. A callee
	// that takes the bytes of the caller's dummy another way (a field, or
	// one type passed as another) may reach where no index does; such a
	// place is found from the address in the argument list instead, as a
	// record dummy's fields are.
	if n.Param != nil && n.Offset%n.T.Size() != 0 {
		n.Ptr, n.Param = &ir.ArgPointer{Param: n.Param}, nil
	}
}

// address is the address the callee's dummy argument p holds, as an
// expression of the caller's: the argument's address.
func (c *copier) address(p *ir.Param) ir.Expr {
	if c.scan != nil {
		if c.inPointer > 0 || !slices.Contains(c.callee.Params, p) {
			c.refuse("a dummy argument with a descriptor, " + p.Name)
		}

		return &ir.ArgPointer{Param: p}
	}

	bound := c.binds[p]
	if bound.temp != nil {
		return &ir.Load{Mem: &ir.Mem{Cell: bound.temp, T: ir.Long}}
	}

	return &ir.Addr{Mem: (&copier{keep: true}).mem(bound.arg)}
}

// cell is the caller's cell for the callee's cell old.
func (c *copier) cell(old *ir.Cell) *ir.Cell {
	if c.scan != nil {
		if !c.own[old] && !slices.Contains(c.scan.foreign, old) {
			c.scan.foreign = append(c.scan.foreign, old)
		}

		return old
	}

	if n, ok := c.cells[old]; ok {
		return n
	}

	var n *ir.Cell

	switch {
	// The callee's host's cell, which the caller reaches by the same name.
	case !c.own[old] && mayName(c.caller, old):
		n = old

	case old.Common != nil:
		n = c.common(old)

	default:
		n = c.local(old)
	}

	c.cells[old] = n

	return n
}

// common is the caller's cell for the storage the callee's cell old names in
// a common block or a module's section: one it has already, or a new one.
//
// Each unit has its own record of a common block (sema.CommonBlock), and
// the optimizer tells one block's storage from another's by which record a
// cell names (places.go's CommonRegion). So a new cell names the record the
// caller's other cells for that block name, if it has any: two records in
// one routine for one block would look like two blocks.
func (c *copier) common(old *ir.Cell) *ir.Cell {
	var block *sema.CommonBlock

	for h := c.caller; h != nil; h = h.Host {
		for _, x := range h.Cells {
			if x.Common == nil || x.Common.Psect != old.Common.Psect {
				continue
			}

			if block == nil {
				block = x.Common
			}

			if x.Offset == old.Offset && x.Size == old.Size && x.T == old.T && x.Kind == old.Kind && x.Register == 0 {
				return x
			}
		}
	}

	if block == nil {
		block = old.Common
	}

	n := *old
	n.Name = c.name(old.Name)
	n.Common = block
	n.Reached = false
	c.caller.Cells = append(c.caller.Cells, &n)

	return &n
}

// local is a new cell of the caller's for the callee's own cell old.
//
// A variable's copy is a temporary of the caller's, which is all a variable
// is whose value nothing reads after the callee returns: a longword, a
// REAL*8, or the like a temporary that can die and have a register (a
// TempCell), anything else (a record, an array) plain storage (a TextCell).
func (c *copier) local(old *ir.Cell) *ir.Cell {
	kind, name, of := old.Kind, c.name(old.Name), old.Of

	switch old.Kind {
	case ir.VariableCell, ir.ArrayCell, ir.ResultCell:
		of = old.Sym.Name
		kind = ir.TextCell

		if old.Size == old.T.Size() {
			kind = ir.TempCell
		}

	case ir.TempCell:
		// Lowering's temporaries are known by their names ($T1), to the
		// pass that gives each of one's uses a cell of its own (webs.go).
		if strings.HasPrefix(old.Name, "$T") {
			name = c.temporaryName()
		}
	}

	n := c.caller.NewCell(name, kind, old.T, old.Size)
	n.Loop, n.Of = old.Loop, of

	if n.From = old.From; n.From == "" {
		n.From = c.callee.Unit.Path()
	}

	return n
}

// temporaryName is a name for another of lowering's temporaries in the
// caller: $Tn, n one more than the highest it has.
func (c *copier) temporaryName() string {
	highest := 0

	for _, cell := range c.caller.Cells {
		if rest, ok := strings.CutPrefix(cell.Name, "$T"); ok {
			if n, err := strconv.Atoi(rest); err == nil {
				highest = max(highest, n)
			}
		}
	}

	return "$T" + strconv.Itoa(highest+1)
}

// datum is the caller's copy of the callee's constant old: one copy for all
// the caller's expansions.
func (c *copier) datum(old *ir.Datum) *ir.Datum {
	if c.scan != nil {
		return old
	}

	copies := c.in.data[c.caller]
	if copies == nil {
		copies = map[*ir.Datum]*ir.Datum{}
		c.in.data[c.caller] = copies
	}

	if n, ok := copies[old]; ok {
		return n
	}

	c.in.constants[c.caller]++

	n := *old
	n.Name = "$XK" + strconv.Itoa(c.in.constants[c.caller])
	copies[old] = &n
	c.caller.Data = append(c.caller.Data, &n)

	return &n
}

// expr is the copy of e.
func (c *copier) expr(e ir.Expr) ir.Expr {
	switch e := e.(type) {
	case nil:
		return nil

	case *ir.Const:
		n := *e

		return &n

	case *ir.Load:
		m := c.mem(e.Mem)

		// A dummy that is a constant the caller passed: its value.
		if c.scan == nil && !c.keep && e.Mem.Param != nil && m.Datum != nil && m.Datum.Kind == ir.ConstantDatum &&
			m.Datum.Value != nil && m.Offset == 0 && m.Index == nil && m.T == m.Datum.Value.T {
			n := *m.Datum.Value

			return &n
		}

		return &ir.Load{Mem: m}

	case *ir.Addr:
		return &ir.Addr{Mem: c.mem(e.Mem)}

	case *ir.RoutineAddr:
		n := *e

		return &n

	case *ir.ArgPointer:
		if c.keep {
			return &ir.ArgPointer{Param: e.Param}
		}

		return c.address(e.Param)

	case *ir.Op:
		n := *e
		n.X, n.Y = c.expr(e.X), c.expr(e.Y)

		return &n

	case *ir.Cmp:
		n := *e
		n.X, n.Y = c.expr(e.X), c.expr(e.Y)

		return &n

	case *ir.CharCmp:
		n := *e
		n.X, n.Y = c.text(e.X), c.text(e.Y)

		return &n

	case *ir.Field:
		n := *e
		n.X, n.Pos, n.Size = c.expr(e.X), c.expr(e.Pos), c.expr(e.Size)

		return &n

	case *ir.InRange:
		n := *e
		n.X, n.Low, n.High = c.expr(e.X), c.expr(e.Low), c.expr(e.High)

		return &n

	case *ir.Guard:
		n := *e
		n.X, n.Test = c.expr(e.X), c.expr(e.Test)

		return &n

	case *ir.CharIndex:
		n := *e
		n.X, n.Y, n.Base = c.text(e.X), c.text(e.Y), c.expr(e.Base)

		return &n
	}

	// The frame's own address, a label's, or a call's value in R0: what
	// belongs to the callee's frame or to a statement's place among the
	// others.
	c.refuse("an expression of its own frame, a label, or R0")

	return e
}
