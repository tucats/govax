package opt

import (
	"fmt"

	"github.com/tucats/govax/internal/fortran/ir"
	"github.com/tucats/govax/internal/macgen"
)

// Pass is one optimization: its name, for the MACRO file's header and for a
// message if it breaks a routine, and the function that improves a routine.
type Pass struct {
	Name string
	Run  func(*ir.Routine)
}

// Passes are the optimizer's passes, in the order they run (docs/planning/PHASE-84 -
// FORTRAN optimizer.md), on each routine, after the calls of a file's small
// procedures have been expanded in line (inline.go; Optimize). Each pass's file
// opens with a FORTRAN example and the code before and after; in a line each:
//
//   - do limits (dolimit.go): a DO loop ended by comparing its variable with
//     the limit (AOBLEQ) rather than by counting trips down as well;
//   - one character (onechar.go): a one-character string's move or
//     comparison made a byte's, MOVB or CMPB, not MOVC3 or CMPC3;
//   - temporaries (webs.go): each separate use lowering makes of one of
//     its temporaries given a temporary of its own, so that one passed by
//     reference in one statement doesn't keep another statement's value in
//     memory;
//   - results (results.go): a function's value of a derived type built in
//     the variable it is assigned to, not in a temporary and copied;
//   - forward (forward.go): constants carried from where they're stored to
//     where they're used, even across blocks, and branches whose outcome
//     that settles made jumps;
//   - unreachable (unreachable.go): blocks nothing can reach taken out;
//   - temporaries again: a branch forward settled may have parted two of
//     a temporary's uses, one of which dead code can then take out;
//   - dead code (deadcode.go): stores whose value nothing reads taken out;
//   - ranges (ranges.go): what follows from knowing between which numbers
//     an integer lies: MOD by a power of two made a mask, a test that can
//     only come out one way made a jump, a subscript check that can't fail
//     taken away;
//   - loop elements (elements.go): an array element or a record's field
//     that a loop keeps using, its address the same on every iteration,
//     held in a temporary for the loop, which the allocator gives a
//     register;
//   - moves (moves.go): a record or a string of a known length moved a
//     quadword at a time, MOVQ, where MOVC3's care for overlapping places
//     isn't needed;
//   - deferred indexes (deferred.go): an adjustable array's element reached
//     through its address in memory, @X[R1], without loading it first;
//   - loop invariants (invariant.go): what every trip of a loop computes the
//     same moved to before the loop;
//   - common subexpressions (cse.go): a value a block computes twice computed
//     once;
//   - call values (callvalues.go): a function's value read from R0, where
//     the call left it, by the statement right after the call, or stored
//     straight into the variable it is assigned to;
//   - webs (webs.go): each separate life of a variable that needs no home
//     in memory given a cell of its own, so that each can have its own
//     register;
//   - registers (registers.go): variables and the compiler's cells kept in
//     R6 to R11 rather than memory;
//   - rotate (rotate.go): a loop's test moved from its top to its bottom, so
//     each trip takes one branch, not two.
//
// The order matters: earlier passes simplify what later ones look at (do
// limits must see lowering's loops as written; temporaries comes before
// every pass that follows a temporary's value; results comes before dead
// code, which takes out the temporaries it leaves unused; moves comes after
// forward, which makes lengths constants; ranges comes after forward and
// dead code, whose constants it reads, and runs them again where it finds
// something; loop elements comes there too, for the same reason: an
// element in a temporary is a value forward and ranges can follow;
// registers comes after the
// passes that recognize places by their form in memory, which a place
// moved to a register no longer has).
var Passes = []Pass{
	{"do limits", DoLimits},
	{"one character", OneCharacter},
	{"temporaries", Temporaries},
	{"results", Results},
	{"forward", Forward},
	{"unreachable", Unreachable},
	{"temporaries again", Temporaries},
	{"dead code", DeadCode},
	{"loop elements", LoopElements},
	{"ranges", Ranges},
	{"moves", Moves},
	{"deferred indexes", DeferredIndexes},
	{"loop invariants", LoopInvariants},
	{"common subexpressions", CommonSubexpressions},
	{"call values", CallValues},
	{"webs", Webs},
	{"registers", Registers},
	{"rotate", Rotate},
}

// BeforeInline is what runs on each routine before calls are expanded in
// line: Results, which runs again in its place in Passes afterwards.
//
// Results makes a function build a record's value in the variable it is
// assigned to, by passing the variable's address where lowering passed a
// temporary's, and it knows the function by its call. Once the call is
// expanded there is no call to find: the function's statements store into the
// temporary, and the temporary is copied, 96 bytes in FCALC's commonest case,
// and copied again for each expansion the function was itself inside. Run
// first, it has the call pass the variable, and the expansion then stores
// straight into it.
//
// It runs here without Temporaries before it, which finds it more to do in
// Passes: Temporaries renames cells that a DO loop's record (ir.CountedLoop)
// still names, so it can't come before DoLimits, which reads those records;
// and DoLimits does better after the expansion, when a loop's variable is no
// longer passed to a call (it then ends the loop on the variable's limit).
var BeforeInline = []Pass{
	{"results", Results},
}

// CodePass is one optimization of a routine's instructions, after the code
// generator has chosen them and before they are written: its name, for the same
// purposes, and the function that improves them.
type CodePass struct {
	Name string
	Run  func(*macgen.Code)
}

// CodePasses are the instruction passes, in the order they run, both in
// internal/macgen, which the PL/I compiler shares: peephole (macgen.Peephole),
// single instructions made shorter (MOVL #0,R0 is CLRL R0); and branches
// (macgen.Branches), short branch forms where the target is near,
// jumps to jumps threaded, and loops closed with SOBGTR, AOBLEQ, or ACBL.
var CodePasses = []CodePass{
	{"peephole", macgen.Peephole},
	{"branches", macgen.Branches},
}

// Improve runs every instruction pass on a routine's code: what the code generator
// is given to call under /OPTIMIZE.
func Improve(c *macgen.Code) {
	improve(c, CodePasses)
}

// improve runs the given passes on a routine's code, checking it after each, as
// run does a routine's IR.
func improve(c *macgen.Code, passes []CodePass) {
	for _, p := range passes {
		p.Run(c)

		if err := c.Check(); err != nil {
			panic(fmt.Sprintf("opt: after %s: %v", p.Name, err))
		}
	}
}

// Optimize improves the routines of one source file: calls of its small
// procedures are expanded in line first (inline.go), which looks at all the
// routines together, and then every pass runs on each routine.
//
// expand is false for a file compiled with /DEBUG's symbols, and then no call
// is expanded: the debugger steps by calls, and a breakpoint at a routine
// must stop each call of it (Decision 11 of docs/planning/PHASE-206 -
// FORTRAN performance.md, as Phase 205's Decision 7 for PL/I).
func Optimize(routines []*ir.Routine, expand bool) {
	if expand {
		// One pass first, while the calls are still calls (BeforeInline).
		run(routines, BeforeInline)
		Inline(routines)

		for _, r := range routines {
			check(r, "inline")
		}
	}

	run(routines, Passes)
}

// run runs the given passes on each routine, checking the routine first and
// after each pass. A routine that fails the check is a mistake of the compiler's
// and can't be compiled, so that is a panic, as it is in the code generator: a
// message naming the pass is better than a program that silently goes wrong.
func run(routines []*ir.Routine, passes []Pass) {
	for _, r := range routines {
		check(r, "lowering")

		for _, p := range passes {
			p.Run(r)
			check(r, p.Name)
		}
	}
}

// check panics if routine r isn't correct after the step named by.
func check(r *ir.Routine, by string) {
	if err := ir.Check(r); err != nil {
		panic(fmt.Sprintf("opt: %s: after %s: %v", r.Name, by, err))
	}
}

// InlineName is what the MACRO file's header calls the expansion of calls
// in line, which is no Pass: it works on a file's routines together.
const InlineName = "calls in line"

// Names are the names of the passes that run, in order: for a file whose
// calls are expanded in line (Optimize's expand), that first.
func Names(expand bool) []string {
	names := make([]string, 0, len(Passes)+len(CodePasses)+1)

	if expand {
		names = append(names, InlineName)
	}

	for _, p := range Passes {
		names = append(names, p.Name)
	}

	for _, p := range CodePasses {
		names = append(names, p.Name)
	}

	return names
}
