package opt

import (
	"strings"

	"github.com/tucats/govax/internal/macgen"
)

// Tests: instructions that only repeat what the machine already knows.
//
// This is a pass over a routine's instructions, after the code generator
// has chosen them (macgen.Code), like macgen's own Peephole and Branches,
// which the FORTRAN compiler shares. It is PL/I's alone, so that FORTRAN's
// code, and the images built from it, stay as they are.
//
// # Condition codes, for a reader new to the VAX
//
// Nearly every VAX instruction that produces a value also records two
// facts about it in the processor's condition codes: N, the value is
// negative, and Z, it is zero. A conditional branch (BEQL, BLSS, BGTR,
// ...) looks only at those. TSTL X does nothing but set N and Z from X,
// for a branch to use. So in
//
//	SUBL3   R0,T.A(FP),R7       R7 = A - R0, and N and Z say so
//	TSTL    R7                  N and Z from R7 again
//	BLSS    T.$4
//
// the TSTL tells the branch nothing the SUBL3 hadn't, and it goes. The
// code generator writes such tests because it compiles "compute a value"
// and "branch on a value" separately, each without knowing what the other
// wrote.
//
// # The rules
//
//   - TSTx A goes if the instruction before it (not counting conditional
//     branches, which leave the codes alone) set N and Z from that same
//     value: it stored its result in A, or it was a move from A, or it
//     was itself TSTx A. PL/I's ABS(X), which lowering writes as "T = X;
//     if X < 0 then T = -X", is MOVG X,T and TSTG X: one read of X in
//     place of two.
//   - ADDL2 #-1,X is DECL X (and SUBL2 #-1,X is INCL X), which the
//     shared passes then join with a branch into SOBGEQ or SOBGTR, the
//     VAX's count-down loop instructions.
//   - BBS #0,Rn and BBC #0,Rn, a branch on a register's lowest bit, are
//     BLBS Rn and BLBC Rn, a byte shorter.
//   - MOVL Rn,Rn, a register moved to itself, goes. (The register
//     allocator leaves these where it gave a value and its copy one
//     register.)
//   - PUSHL #0 twice is CLRQ -(SP): two zero longwords pushed by one
//     instruction and one memory reference. PLIGRTL's stream output
//     calls take several zero arguments.
//
// # What makes removing a test safe
//
// Three things, checked for each:
//
//   - The two instructions agree only on N and Z. The other two codes, V
//     (overflow) and C (carry), differ: a TSTL clears them, an ADDL sets
//     them by its sum. So the branches that follow must be ones that read
//     only N and Z, the signed ones and BEQL and BNEQ (onlyNZ). An
//     unsigned branch (BLSSU, ...) reads C, and keeps its test.
//   - Nothing else can reach the test. A label between the two
//     instructions means some other path arrives at the TSTL with the
//     codes set by something else.
//   - The value hasn't changed in between, and reading it once instead
//     of twice is allowed. A register or a variable of the routine's own
//     frame can't change under the routine. Anything else in memory (a
//     parameter, a STATIC variable) could be changed by an AST routine;
//     the author's rule for such storage (answer 3 of
//     docs/planning/PHASE-131 - PLI optimizer.md) lets one statement
//     read it once, so for those the two instructions must belong to one
//     source statement: no source line's comment lies between them.

// Tests is the pass.
func Tests(c *macgen.Code) {
	t := &tester{c: c, labels: map[string]int{}}

	for i, it := range c.Items {
		if it.Kind == macgen.Label {
			t.labels[it.Name] = i
		}
	}

	for i, it := range c.Items {
		if it == nil || it.Kind != macgen.Instruction {
			continue
		}

		t.improve(i)
	}

	// The instructions taken out were set to nil, so that the places of
	// the others stayed good while the pass ran.
	kept := c.Items[:0]

	for _, it := range c.Items {
		if it != nil {
			kept = append(kept, it)
		}
	}

	c.Items = kept
}

// tester is the pass's state for one routine.
type tester struct {
	c      *macgen.Code
	labels map[string]int // each label's place in c.Items
}

// improve tries each rule on the instruction at item i.
func (t *tester) improve(i int) {
	it := t.c.Items[i]
	ops := it.Operands

	switch {
	case (it.Opcode == "ADDL2" || it.Opcode == "SUBL2") && ops[0] == "#-1" && t.onlyNZ(i+1, nil):
		// DECL and INCL set N and Z as the addition does; only C differs.
		it.Opcode, it.Operands = map[string]string{"ADDL2": "DECL", "SUBL2": "INCL"}[it.Opcode], ops[1:]

	case (it.Opcode == "BBS" || it.Opcode == "BBC") && ops[0] == "#0" && isRegister(ops[1]):
		it.Opcode, it.Operands = map[string]string{"BBS": "BLBS", "BBC": "BLBC"}[it.Opcode], ops[1:]

	case (it.Opcode == "MOVL" || it.Opcode == "MOVQ") && isRegister(ops[0]) && ops[0] == ops[1] && t.unread(i+1):
		t.c.Items[i] = nil

	case len(it.Opcode) == 4 && strings.HasPrefix(it.Opcode, "MOV") && strings.Contains("FDG", it.Opcode[3:]) &&
		isRegister(ops[0]) && ops[0] == ops[1] && t.unread(i+1) && t.floatJustMade(i, ops[0]):
		// A floating value moved to its own register: nothing, when the
		// instruction before it is the floating one that put the value
		// there. (After anything else the move stays: it faults on bits
		// that are no floating number, and the program as written moves
		// them from one variable to another.)
		t.c.Items[i] = nil

	case it.Opcode == "PUSHL" && ops[0] == "#0":
		// The next item, if it is another PUSHL #0 (a label or a source
		// line's comment between them leaves them two).
		if i+1 < len(t.c.Items) {
			if next := t.c.Items[i+1]; next != nil && next.Kind == macgen.Instruction && next.Opcode == "PUSHL" && next.Operands[0] == "#0" {
				it.Opcode, it.Operands = "CLRQ", []string{"-(SP)"}
				t.c.Items[i+1] = nil
			}
		}

	case strings.HasPrefix(it.Opcode, "TST") && len(it.Opcode) == 4:
		if t.known(i) && t.onlyNZ(i+1, nil) {
			t.c.Items[i] = nil
		}
	}
}

// known reports whether the TSTx at item i sets N and Z as they already
// are: the instruction before it set them from the same value.
func (t *tester) known(i int) bool {
	test := t.c.Items[i]
	letter, operand := test.Opcode[3:], test.Operands[0]

	if !steady(operand) {
		return false
	}

	// Back to the instruction before, over conditional branches (which
	// change no code) and source lines' comments. A label ends the
	// search: another path joins there.
	comments := false
	p := i - 1

	for ; p >= 0; p-- {
		prev := t.c.Items[p]

		switch {
		case prev == nil:
			continue
		case prev.Kind == macgen.Text:
			comments = true

			continue
		case prev.Kind == macgen.Label:
			return false
		case macgen.IsConditional(prev.Opcode):
			continue
		}

		break
	}

	if p < 0 {
		return false
	}

	// Storage something else could change is read once only within one
	// statement.
	if comments && !isRegister(operand) && t.c.Variables[operand] == nil {
		return false
	}

	prev := t.c.Items[p]
	result, source, ok := flagsFrom(prev, letter)

	switch {
	case !ok:
		return false
	case result == operand:
		// The instruction's own result, tested again.
		return true
	case source == operand:
		// A move's source, tested after the move. Storing the result must
		// not have changed the source or where it is: the result is a
		// register the source's operand doesn't use, or a variable of
		// this frame, which nothing else of the routine's is part of.
		if isRegister(result) {
			return !mentions(operand, result)
		}

		return t.c.Variables[result] != nil && t.c.Variables[operand] == nil
	}

	return false
}

// flagsFrom reports what value an instruction leaves N and Z set from, if
// it is a value of the type a TST of the letter given tests: the operand
// its result goes to, and for a plain move or a sign-extending
// conversion, the operand it came from (which has the same sign and is
// zero when the result is). ok is false for an instruction that doesn't
// set them that way.
func flagsFrom(it *macgen.Item, letter string) (result, source string, ok bool) {
	op, ops := it.Opcode, it.Operands
	if len(ops) == 0 {
		return "", "", false
	}

	last := ops[len(ops)-1]

	switch {
	case op == "TST"+letter:
		return ops[0], "", true

	case op == "MOV"+letter && len(ops) == 2:
		return last, ops[0], true

	case len(op) == 5 && strings.HasPrefix(op, "CVT") && len(ops) == 2:
		// CVTxy sets N and Z from its result, of type y. A conversion to
		// a wider integer keeps the source's sign and zero, so a test of
		// the source, of type x, says the same.
		from, to := op[3:4], op[4:5]

		if to == letter {
			return last, "", true
		}

		if from == letter && (op == "CVTBW" || op == "CVTBL" || op == "CVTWL") {
			return "", ops[0], true
		}

	case len(op) == 5 && (op[4] == '2' || op[4] == '3') && op[3:4] == letter:
		// The two- and three-operand arithmetic and logical instructions:
		// ADDL2, SUBL3, MULF2, BISL3, ...
		switch op[:3] {
		case "ADD", "SUB", "MUL", "DIV", "BIS", "BIC", "XOR":
			return last, "", true
		}

	case len(op) == 4 && op[3:] == letter:
		switch op[:3] {
		case "INC", "DEC", "CLR":
			return ops[0], "", true
		}

	case len(op) == 5 && op[4:] == letter && (op[:4] == "MNEG" || op[:4] == "MCOM"):
		return last, "", true

	case letter == "L" && (op == "ASHL" || op == "EXTZV" || op == "EXTV" || op == "MOVZBL" || op == "MOVZWL"):
		return last, "", true
	}

	return "", "", false
}

// onlyNZ reports whether everything that reads the condition codes as
// they are at item i reads only N and Z. From i it follows the code: a
// signed conditional branch reads only those, and what it goes to, and
// what follows it, are looked at in turn; a jump is followed; any other
// instruction sets the codes itself (or, a return, ends the routine), and
// the search ends there.
func (t *tester) onlyNZ(i int, seen map[int]bool) bool {
	if seen == nil {
		seen = map[int]bool{}
	}

	for ; i < len(t.c.Items); i++ {
		it := t.c.Items[i]
		if it == nil || it.Kind != macgen.Instruction {
			continue
		}

		if seen[i] {
			return true
		}

		seen[i] = true

		switch it.Opcode {
		case "BEQL", "BNEQ", "BLSS", "BLEQ", "BGTR", "BGEQ":
			at, ok := t.labels[it.Target()]
			if !ok || !t.onlyNZ(at, seen) {
				return false
			}

			continue

		case "BRB", "BRW":
			at, ok := t.labels[it.Target()]

			return ok && t.onlyNZ(at, seen)

		case "BLSSU", "BLEQU", "BGTRU", "BGEQU", "BVS", "BVC", "BCS", "BCC", "ADWC", "SBWC", "MOVPSL":
			// Readers of C or V, or of the whole status.
			return false

		case "JMP", ".WORD":
			// A jump through an address, or a CASEL's table: where it
			// goes isn't followed, so nothing is promised.
			return false
		}

		return true
	}

	return true
}

// unread reports whether nothing reads the condition codes as they are at
// item i: the next instruction isn't a conditional branch or another
// reader. (For taking out an instruction that set them and did nothing
// else.)
func (t *tester) unread(i int) bool {
	for ; i < len(t.c.Items); i++ {
		it := t.c.Items[i]
		if it == nil || it.Kind != macgen.Instruction {
			continue
		}

		switch it.Opcode {
		case "ADWC", "SBWC", "MOVPSL", "BRB", "BRW", "JMP", ".WORD":
			return false
		}

		return !macgen.IsConditional(it.Opcode)
	}

	return true
}

// floatJustMade reports whether the instruction before item i, with no
// label between, is a floating instruction of two or three operands that
// wrote the register: an operation's result or a moved value, which is a
// floating number or the instruction would have faulted.
func (t *tester) floatJustMade(i int, reg string) bool {
	for k := i - 1; k >= 0; k-- {
		before := t.c.Items[k]

		switch {
		case before == nil || before.Kind == macgen.Text:
			continue
		case before.Kind != macgen.Instruction || len(before.Operands) < 2 || before.Operands[len(before.Operands)-1] != reg:
			return false
		}

		name := strings.TrimRight(before.Opcode, "23")
		last := name[len(name)-1:]

		for _, op := range []string{"ADD", "SUB", "MUL", "DIV", "MOV", "MNEG", "CVT"} {
			if strings.HasPrefix(name, op) && strings.Contains("FDG", last) && !strings.HasPrefix(name, "MOVA") {
				return true
			}
		}

		return false
	}

	return false
}

// isRegister reports whether an operand is a general register by itself:
// R0 to R11.
func isRegister(operand string) bool {
	if len(operand) < 2 || len(operand) > 3 || operand[0] != 'R' {
		return false
	}

	for _, ch := range operand[1:] {
		if ch < '0' || ch > '9' {
			return false
		}
	}

	return true
}

// steady reports whether reading an operand changes nothing: it isn't one
// of the modes that step a register as they use it, (Rn)+ and -(Rn), or a
// constant.
func steady(operand string) bool {
	return !strings.HasSuffix(operand, ")+") && !strings.HasPrefix(operand, "-(") &&
		!strings.HasPrefix(operand, "@(") && !strings.HasPrefix(operand, "#")
}

// mentions reports whether an operand uses the register named: as itself,
// a base, or an index.
func mentions(operand, reg string) bool {
	for at := 0; ; {
		k := strings.Index(operand[at:], reg)
		if k < 0 {
			return false
		}

		end := at + k + len(reg)

		// R1 isn't in R10.
		if end == len(operand) || operand[end] < '0' || operand[end] > '9' {
			return true
		}

		at = end
	}
}
