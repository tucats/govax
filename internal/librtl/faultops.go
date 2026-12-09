package librtl

import (
	"encoding/binary"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/cpu"
	"github.com/tucats/govax/internal/disasm"
	"github.com/tucats/govax/internal/vaxfloat"
)

// The operands of an instruction that faulted, for LIB$SIM_TRAP and
// LIB$DECODE_FAULT (simtrap.go, decodefault.go).
//
// A fault leaves the registers as they were before the instruction began:
// the hardware undoes what its operand specifiers did to them, so the
// instruction can run again from the start. To finish the instruction
// instead, these routines work through its specifiers again, as the
// hardware does, on a copy of the registers: each (Rn)+ adds the operand's
// size to Rn and each -(Rn) subtracts it, in order, so a later specifier
// that names the same register sees the change.

// operandEval works through one instruction's specifiers. regs is R0 to
// R15 as the specifiers so far leave them; R15 isn't used, since a
// PC-relative operand's address is the disassembler's (Operand.Target).
type operandEval struct {
	env  *corevms.Environment
	regs [16]uint32
}

// inMemory reports whether op names memory, whose address address
// gives: not a register, a literal, an immediate, a branch's displacement,
// or an inline value.
func inMemory(op disasm.Operand) bool {
	switch op.Mode {
	case disasm.ModeRegister, disasm.ModeLiteral, disasm.ModeImmediate,
		disasm.ModeBranch, disasm.ModeInline:
		return false
	}

	return true
}

// address is a memory operand's address, with its specifier's change to
// its register made, and for an indexed one the index added (the index
// register times the operand's size).
func (e *operandEval) address(op disasm.Operand) (uint32, error) {
	addr, err := e.base(op)
	if err != nil {
		return 0, err
	}

	if op.Indexed() {
		addr += e.regs[op.Index] * uint32(op.Size)
	}

	return addr, nil
}

func (e *operandEval) base(op disasm.Operand) (uint32, error) {
	mem, c := e.env.Memory(), e.env.CPU()

	// deferred follows a deferred mode's pointer: @disp(Rn) and @rel.
	deferred := func(addr uint32) (uint32, error) {
		if !op.Deferred {
			return addr, nil
		}

		return mem.LoadLongword(c, addr)
	}

	switch op.Mode {
	case disasm.ModeAbsolute:
		return op.Target, nil

	case disasm.ModeRelative:
		return deferred(op.Target)
	}

	n := op.Register
	v := e.regs[n]

	switch op.Mode {
	case disasm.ModeRegisterDeferred:
		return v, nil

	case disasm.ModeAutoincrement:
		e.regs[n] = v + uint32(op.Size)

		return v, nil

	case disasm.ModeAutodecrement:
		v -= uint32(op.Size)
		e.regs[n] = v

		return v, nil

	case disasm.ModeAutoincrementDeferred:
		e.regs[n] = v + 4

		return mem.LoadLongword(c, v)
	}

	return deferred(v + uint32(op.Displacement))
}

// inRegisters reads the value a register operand holds: Rn, and Rn+1 up
// for a type longer than a longword, low register first, as memory would
// hold it. A register past R15 reads as 0.
func (e *operandEval) inRegisters(op disasm.Operand) []byte {
	size := max(op.Size, 4)
	data := make([]byte, 0, size+3)

	for i := 0; i < size; i += 4 {
		var v uint32
		if n := op.Register + i/4; n < len(e.regs) {
			v = e.regs[n]
		}

		data = binary.LittleEndian.AppendUint32(data, v)
	}

	return data[:size]
}

// literalValue is a short literal's value as an operand of op's type: the
// six bits themselves for an integer, or for a floating type the value
// they encode (a small number of eighths and powers of two), in that
// format.
func literalValue(op disasm.Operand) []byte {
	size := max(op.Size, 4)
	data := make([]byte, 16)

	if !op.Type.IsFloat() {
		binary.LittleEndian.PutUint32(data, op.Value)

		return data[:size]
	}

	bits, err := vaxfloat.Pack(op.Type.FloatFormat(), vaxfloat.ShortLiteral(byte(op.Value)))
	if err == nil {
		binary.LittleEndian.PutUint64(data, bits.Lo)
		binary.LittleEndian.PutUint64(data[8:], bits.Hi)
	}

	return data[:size]
}

// reads and writes report whether an operand's access reads its value or
// writes one.
func reads(a cpu.AccessKind) bool  { return a == cpu.AccessRead || a == cpu.AccessModify }
func writes(a cpu.AccessKind) bool { return a == cpu.AccessWrite || a == cpu.AccessModify }
