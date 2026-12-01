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
//   - forward (forward.go, deadcode.go): constants and copies carried from
//     where they're stored to where they're read, across blocks for a
//     slot stored once, branches they settle made jumps, the blocks that
//     leaves unreachable taken out, a temporary read once given its value
//     there, and stores into temporaries nothing reads taken out.
//
//   - linkage (linkage.go): parameters read through the argument list,
//     the static link saved and passed only where something reads it, and
//     a longword function's value returned straight in R0.
//   - common subexpressions (cse.go): a value a block computes twice
//     computed once, into a temporary;
//   - loop invariants (invariant.go): what every trip of a loop computes
//     the same computed once, before the loop;
//   - strength reduction (strength.go): a packed or character element's
//     byte offset stepped with its loop rather than multiplied on each
//     reference;
//   - registers (registers.go): the longwords used most kept in R6 to R11.
//
// Forward runs again after linkage, for what the returns leave, and after
// each round of loop invariants: a computation hoisted leaves a copy of
// its temporary where it was ($C1 = $H1), which forward takes out, so
// that what read the copy is seen to be invariant in the next round. Rotate
// comes first, so that the copy of a loop's test it puts on the
// way in is there for forward to settle.
var Passes = []Pass{
	{"rotate", func(r *ir.Routine, _ *Storage) { Rotate(r) }},
	{"forward", Forward},
	{"linkage", Linkage},
	{"forward", Forward},
	{"common subexpressions", CommonSubexpressions},
	{"loop invariants", LoopInvariants},
	{"forward", Forward},
	{"loop invariants", LoopInvariants},
	{"forward", Forward},
	{"strength reduction", StrengthReduction},
	{"registers", Registers},
}

// CodePass is one optimization of a routine's instructions, after the code
// generator has chosen them and before they are written.
type CodePass struct {
	Name string
	Run  func(*macgen.Code)
}

// CodePasses are the instruction passes, in the order they run, both in
// internal/macgen, which the FORTRAN compiler shares: peephole
// (macgen.Peephole), single instructions made shorter (MOVL #0,R0 is CLRL
// R0); and branches (macgen.Branches), short branch forms where the
// target is near, jumps to jumps threaded, and loops closed with SOBGTR,
// AOBLEQ, or ACBL. What they know of PL/I's variables is the code
// generator's facts, by PL/I's rules (codegen's describeVariables).
var CodePasses = []CodePass{
	{"peephole", macgen.Peephole},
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

// Optimize runs every pass on each routine of the program.
func Optimize(prog *ir.Program) {
	run(prog, Passes)
}

// run runs the given passes on each routine, checking each routine first
// and after each pass. A routine that fails the check is a mistake of the
// compiler's and can't be compiled, so that is a panic, which the driver
// reports as COMPILERBUG: a message naming the pass is better than a
// program that silently goes wrong. Each pass runs on every routine before
// the next, with the program's Summary found afresh, since a pass may
// change what a routine reaches.
func run(prog *ir.Program, passes []Pass) {
	for _, r := range prog.Routines {
		check(r, "lowering")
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
	names := make([]string, 0, len(Passes)+len(CodePasses))

	for _, p := range Passes {
		names = append(names, p.Name)
	}

	for _, p := range CodePasses {
		names = append(names, p.Name)
	}

	return names
}
