package codegen

import (
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/macgen"
	"github.com/tucats/govax/internal/pli/ir"
)

// This file is what the code generator and /OPTIMIZE's register allocator
// (internal/pli/opt's registers.go) tell each other about the scratch
// registers, R0 to R5.
//
// # Two users of six registers
//
// The code generator computes each statement's expressions in R0 to R5,
// taking the lowest free one for each value it must hold (alloc) and
// giving it back when the value is used. Between statements they hold
// nothing of its own. So the allocator may keep a variable there too, for
// as long as it likes, if two things are settled:
//
//   - The allocator must know what each statement does to those
//     registers by itself. Some instructions change registers as a side
//     effect, whatever their operands: CALLS leaves a function's value in
//     R0 and R1 and the routine called may change both; MOVC3 and MOVC5
//     use R0 to R5 as their working registers; CMPC3 and the packed
//     decimal instructions use R0 to R3. A variable can't live in a
//     register across a statement that changes it so. And each statement
//     needs some number of registers for its own values; a variable can't
//     have one of the six if that leaves the statement short.
//   - The code generator must know which registers hold variables while
//     each statement runs, and keep its own values out of them.
//
// # The first: Survey
//
// Rather than describe every statement's code a second time, the
// allocator asks the code generator to write the routine's code once,
// before it gives any register out, and note for each statement what
// that code used (Survey). The code is thrown away. What is kept is, for
// each statement and each block's terminator:
//
//   - Need: the most registers the statement's own values held at once;
//   - Fixed: the registers its instructions change by themselves, noted
//     where the instruction is written (clobber).
//
// # The second: ir.Routine.Held
//
// The allocator leaves, for each statement, the set of scratch registers
// that hold register cells there (ir.Hold.Busy). As a statement's code
// begins, those are marked in use (begin), so alloc passes over them.
//
// # The check
//
// A mistake on either side would be a variable's value silently changed,
// in some programs and not others. So under VerifyRegisters (every test's
// compilations) each statement's instructions are read back as they were
// written, and one that changes a register the allocator said must
// survive the statement (ir.Hold.Kept) is a panic (checkKept). The
// table of what each instruction changes (changes) is for that check
// only.

// Scratch is what one statement's or terminator's code does with the
// scratch registers, as Survey found it.
type Scratch struct {
	// Need is the most registers the code generator's own values held
	// at once in the statement's code.
	Need int

	// Fixed are the registers (bit n for Rn) the statement's
	// instructions change whatever their operands are: R0 and R1 for a
	// call, R0 to R5 for a MOVC3.
	Fixed uint8
}

// Survey writes a routine's code as /OPTIMIZE would, throws it away, and
// returns what each statement and each block's terminator did with the
// scratch registers, by the statement or terminator. The routine is not
// changed. (A source line's marker, ir.Line, has no code and no entry.)
func Survey(r *ir.Routine) map[any]Scratch {
	var names macgen.Names

	g := newRoutineGen(r, &names, nil)
	g.opts = Options{Optimize: true}
	g.survey = map[any]Scratch{}
	g.generate()

	return g.survey
}

// clobber notes registers that an instruction just written, or about to
// be, changes whatever its operands are: for the entry mask, as uses
// does, and for Survey.
func (g *routineGen) clobber(regs ...int) {
	g.uses(regs...)

	for _, r := range regs {
		g.fixed |= 1 << r
	}
}

// begin starts the code of a statement or a terminator (at, the key of
// its entries in ir.Routine.Held and in Survey's result): the scratch
// registers that hold register cells there are marked in use, and the
// rest free.
func (g *routineGen) begin(at ...any) {
	busy := uint8(0)
	for _, x := range at {
		busy |= g.r.Held[x].Busy
	}

	for i := range numRegisters {
		g.inUse[i] = busy&(1<<i) != 0
	}

	g.held = numRegisters - g.room()
	g.high = g.held
	g.fixed = 0
	g.mark = len(g.code.Items)
}

// finish ends what begin started: Survey's note of the statement, and
// the check of its code against what the allocator said it must leave
// alone.
func (g *routineGen) finish(at ...any) {
	if g.survey != nil {
		for _, x := range at {
			g.survey[x] = Scratch{Need: g.high - g.held, Fixed: g.fixed}
		}
	}

	if VerifyRegisters {
		// What must come through the code unchanged: for the code of two
		// things at once (a loop's step and its test), what both keep,
		// since what the first stores the second sees as kept.
		kept := ^uint8(0)
		for _, x := range at {
			kept &= g.r.Held[x].Kept
		}

		g.checkKept(kept)
	}
}

// checkKept panics if an instruction written since begin changes one of
// the registers in kept.
func (g *routineGen) checkKept(kept uint8) {
	if kept == 0 {
		return
	}

	for _, it := range g.code.Items[g.mark:] {
		if it.Kind != macgen.Instruction {
			continue
		}

		if hit := changes(it) & kept; hit != 0 {
			panic(fmt.Sprintf("codegen: %s: %s %s changes a register that holds a value wanted later (R0 to R5 as bits: %06b)",
				g.r.Name, it.Opcode, strings.Join(it.Operands, ","), hit))
		}
	}
}

// changes is the scratch registers (bit n for Rn) an instruction changes:
// the register that is the operand it writes, and those it changes by
// itself. It knows the instructions this code generator writes; one it
// doesn't know is taken to write its last operand.
func changes(it *macgen.Item) uint8 {
	op, ops := it.Opcode, it.Operands

	// A register moved to itself changes nothing (and the instruction
	// passes take the instruction out): what a copy between two cells
	// that share a register is.
	if strings.HasPrefix(op, "MOV") && len(ops) == 2 && ops[0] == ops[1] {
		return 0
	}

	// The instructions that change registers whatever their operands.
	switch {
	case op == "CALLS" || op == "CALLG":
		return 0b000011
	case strings.HasPrefix(op, "MOVC") || op == "MOVTC" || op == "MOVTUC" || op == "EDITPC",
		op == "ADDP6" || op == "SUBP6" || op == "MULP" || op == "DIVP":
		return 0b111111
	case strings.HasPrefix(op, "CMPC") || strings.HasPrefix(op, "CMPP"),
		op == "ADDP4" || op == "SUBP4" || op == "MOVP" || op == "ASHP" || op == "CVTLP" || op == "CVTPL",
		op == "CVTPS" || op == "CVTSP" || op == "CVTPT" || op == "CVTTP",
		op == "SCANC" || op == "SPANC" || op == "MATCHC":
		// (CVTPL also writes its last operand, which the allocator keeps
		// out of R0 to R3; if it were one of them it would be in kept.)
		mask := uint8(0b001111)
		if op == "CVTPL" && len(ops) > 0 {
			mask |= registerBits(ops[len(ops)-1], 4)
		}

		return mask
	case op == "LOCC" || op == "SKPC":
		return 0b000011
	}

	// The instructions that write nothing, or nothing but memory.
	switch {
	case strings.HasPrefix(op, "TST"), strings.HasPrefix(op, "CMP"), strings.HasPrefix(op, "BIT"),
		strings.HasPrefix(op, "PUSH"), strings.HasPrefix(op, "CASE"), strings.HasPrefix(op, "."),
		op == "RET", op == "JMP", op == "JSB", op == "BISPSW", op == "BICPSW",
		strings.HasPrefix(op, "B") && !strings.HasPrefix(op, "BIS") && !strings.HasPrefix(op, "BIC"):
		return 0
	}

	if len(ops) == 0 {
		return 0
	}

	switch {
	case op == "EDIV":
		// The quotient and the remainder.
		return registerBits(ops[2], 4) | registerBits(ops[3], 4)
	case op == "ACBL":
		return registerBits(ops[2], 4)
	case strings.HasPrefix(op, "AOB"):
		return registerBits(ops[1], 4)
	case strings.HasPrefix(op, "SOB"):
		return registerBits(ops[0], 4)
	}

	// Everything else writes its last operand, of the size its name
	// says: a quadword or a D or G floating value in a register is in
	// that register and the next.
	size := 4

	switch name := strings.TrimRight(op, "23"); {
	case op == "EMUL", op == "ASHQ", strings.HasSuffix(name, "Q") && !strings.HasPrefix(name, "MOVA"),
		strings.HasSuffix(name, "D"), strings.HasSuffix(name, "G"):
		size = 8
	case strings.HasSuffix(name, "H"), strings.HasSuffix(name, "O") && !strings.HasPrefix(name, "MOVA"):
		size = 16
	}

	return registerBits(ops[len(ops)-1], size)
}

// registerBits is the scratch registers an operand of size bytes is, if
// it is a register by itself (R3; R3 and R4 for eight bytes): 0 for any
// other operand, and for a register past R5.
func registerBits(operand string, size int) uint8 {
	if len(operand) != 2 || operand[0] != 'R' || operand[1] < '0' || operand[1] > '5' {
		return 0
	}

	bits := uint8(0)

	for n := int(operand[1] - '0'); n < numRegisters && size > 0; n, size = n+1, size-4 {
		bits |= 1 << n
	}

	return bits
}
