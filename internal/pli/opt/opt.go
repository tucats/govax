package opt

import (
	"fmt"

	"github.com/tucats/govax/internal/macgen"
	"github.com/tucats/govax/internal/pli/ir"
)

// Pass is one optimization: its name, for the MACRO file's header and for a
// message if it breaks a routine, and the function that improves a routine,
// given what the routine's analyses know of storage (Storage, with the
// program's Summary).
type Pass struct {
	Name string
	Run  func(*ir.Routine, *Storage)
}

// Passes are the optimizer's passes over the IR, in the order they run.
// Each pass's file opens with a PL/I example and the code before and
// after; in a line each:
//
//   - rotate (rotate.go): a loop's test moved from its top to its bottom,
//     so each trip takes one branch, not two;
//
//   - flatten (flatten.go): the tests lowering writes inside a statement
//     or a comparison (ABS, MAX, MIN, MOD; the right side of & and |)
//     made blocks and branches, so that every pass after it sees all of a
//     routine's paths;
//
//   - constant sets (constsets.go; not in the list, since it works on
//     the whole program: Optimize runs it here): a STATIC string that
//     nothing in the compilation changes, used as TRANSLATE's, SEARCH's,
//     or VERIFY's set, taken for a constant, so that the function's
//     table is made when compiling;
//
//   - inline (inline.go; not in the list, since it works on the whole
//     program and not a routine at a time: Optimize runs it here): a call
//     of a small procedure, or of one called from a single place,
//     replaced by the procedure's own code;
//
//   - words (words.go): a FIXED BINARY(15) or (7) variable that only
//     whole reads and stores touch made a longword, so that it can be
//     held in a register and the passes below, which work on longwords,
//     see it;
//
//   - forward (forward.go, deadcode.go): constants and copies carried from
//     where they're stored to where they're read, across blocks for a
//     slot stored once, branches they settle made jumps, the blocks that
//     leaves unreachable taken out, a temporary read once given its value
//     there, and stores into temporaries nothing reads taken out.
//
//   - simplify (simplify.go, ranges.go): arithmetic on constants done when
//     compiling, the constants of a sum gathered where that changes no
//     overflow, a subscript's constant part moved into its element's
//     displacement, and tests settled by what is known of their operands'
//     ranges;
//
//   - linkage (linkage.go): parameters read through the argument list,
//     the static link saved and passed only where something reads it, and
//     a longword function's value returned straight in R0.
//
//   - moves (moves.go): a short string or structure whose source and
//     target can't overlap marked to be copied by MOVQ and MOVL, which
//     change no register, and a character constant padded when
//     compiling;
//
//   - common subexpressions (cse.go): a value a block computes twice
//     computed once, into a temporary;
//
//   - common values (commonvalues.go): a value one block computes and
//     a later one computes again, nothing it reads having changed on any
//     way between them, computed once, into a temporary;
//
//   - loop invariants (invariant.go): what every trip of a loop computes
//     the same computed once, before the loop;
//
//   - strength reduction (strength.go): a packed or character element's
//     byte offset stepped with its loop rather than multiplied on each
//     reference;
//
//   - loop elements (elements.go): an array element a loop reads or adds
//     into on every trip, its subscript fixed there, held in a temporary
//     for the loop, loaded before it and stored after;
//
//   - registers (registers.go): each value's separate lives given
//     registers, R0 to R11, where that saves more than it costs:
//     longwords, floating values, parameters' addresses, the static link.
//
// Forward runs again after linkage, for what the returns leave, and after
// each round of loop invariants: a computation hoisted leaves a copy of
// its temporary where it was ($C1 = $H1), which forward takes out, so
// that what read the copy is seen to be invariant in the next round. Rotate
// comes first, so that the copy of a loop's test it puts on the
// way in is there for forward to settle.
var Passes = []Pass{
	{"rotate", func(r *ir.Routine, _ *Storage) { Rotate(r) }},
	{"flatten", Flatten},
	{"words", Words},
	{"forward", Forward},
	{"simplify", Simplify},
	{"forward", Forward},
	{"linkage", Linkage},
	{"forward", Forward},
	{"simplify", Simplify},
	{"forward", Forward},
	{"moves", Moves},
	{"common subexpressions", CommonSubexpressions},
	{"common values", CommonValues},
	{"loop invariants", LoopInvariants},
	{"forward", Forward},
	{"loop invariants", LoopInvariants},
	{"forward", Forward},
	{"strength reduction", StrengthReduction},
	{"loop elements", LoopElements},
	{"registers", Registers},
}

// CodePass is one optimization of a routine's instructions, after the code
// generator has chosen them and before they are written.
type CodePass struct {
	Name string
	Run  func(*macgen.Code)
}

// CodePasses are the instruction passes, in the order they run. Peephole
// (macgen.Peephole), single instructions made shorter (MOVL #0,R0 is CLRL
// R0), and branches (macgen.Branches), short branch forms where the
// target is near, jumps to jumps threaded, and loops closed with SOBGTR,
// AOBLEQ, or ACBL, are in internal/macgen, which the FORTRAN compiler
// shares. Tests (tests.go), between them, is PL/I's own: a test of what
// the condition codes already say taken out, and a few shorter forms. It
// comes before branches because it leaves DECL and a branch side by side,
// which branches makes one SOBGEQ. What they know of PL/I's variables is
// the code generator's facts, by PL/I's rules (codegen's
// describeVariables).
var CodePasses = []CodePass{
	{"peephole", macgen.Peephole},
	{"tests", Tests},
	{"branches", macgen.Branches},
}

// Improve runs every instruction pass on a routine's code: what the code
// generator is given to call under /OPTIMIZE.
func Improve(c *macgen.Code) {
	improve(c, CodePasses)
}

// improve runs the given passes on a routine's code, checking it after
// each, as run does a routine's IR.
func improve(c *macgen.Code, passes []CodePass) {
	for _, p := range passes {
		p.Run(c)

		if err := c.Check(); err != nil {
			panic(fmt.Sprintf("opt: after %s: %v", p.Name, err))
		}
	}
}

// Optimize runs every pass on each routine of the program, and between
// two of them the one step that works on the program as a whole: calls
// expanded in line (Inline, inline.go). That comes after flatten, which
// leaves every call a statement of a block where it can be replaced, and
// before the rest, which then improve the expanded code as part of the
// routine it is in.
func Optimize(prog *ir.Program) {
	split := inlineAfter()

	// The passes change values in place, which is only right if no two
	// statements hold the same one (unshare.go).
	for _, r := range prog.Routines {
		unshare(r)
	}

	run(prog, Passes[:split])

	// On the code as lowering wrote it, with every statement a
	// statement of a block (constsets.go).
	ConstantSets(prog)

	Inline(prog)
	run(prog, Passes[split:])
}

// inlineAfter is how many of Passes run before calls are expanded in
// line: those up to flatten.
func inlineAfter() int {
	for i, p := range Passes {
		if p.Name == "flatten" {
			return i + 1
		}
	}

	return 0
}

// run runs the given passes on each routine, checking each routine first
// (what lowering made, or what Inline left) and after each pass. A routine that fails the check is a mistake of the
// compiler's and can't be compiled, so that is a panic, which the driver
// reports as COMPILERBUG: a message naming the pass is better than a
// program that silently goes wrong. Each pass runs on every routine before
// the next, with the program's Summary found afresh, since a pass may
// change what a routine reaches.
func run(prog *ir.Program, passes []Pass) {
	for _, r := range prog.Routines {
		check(r, "lowering or inlining")
	}

	for _, p := range passes {
		sum := Summarize(prog)

		for _, r := range prog.Routines {
			p.Run(r, NewStorage(r, sum))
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

// Names are the names of the passes that run, in order.
func Names() []string {
	names := make([]string, 0, len(Passes)+len(CodePasses)+2)

	for i, p := range Passes {
		if i == inlineAfter() {
			names = append(names, "constant sets", "inline")
		}

		names = append(names, p.Name)
	}

	for _, p := range CodePasses {
		names = append(names, p.Name)
	}

	return names
}
