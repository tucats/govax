package cpu

import (
	"fmt"

	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/vaxfloat"
	"github.com/tucats/govax/internal/vm"
)

// OperandKind says where a decoded Operand's value lives.
type OperandKind uint8

const (
	// OperandRegister: the value lives in a general register (Reg).
	OperandRegister OperandKind = iota
	// OperandMemory: the value lives at a VAX virtual address (Addr). For
	// AccessAddress/AccessBranch/AccessVarField operands, Addr is the
	// operand's value itself (used directly, never dereferenced) rather
	// than a location to load from — matching the C source's VAXaddr[n]
	// serving both purposes depending on the instruction's own access mode.
	OperandMemory
	// OperandImmediate: the value was resolved at decode time (Value) and
	// has no register or memory location of its own — a short literal, a
	// mode-8/PC "Immediate" operand, or an OP_IM implicit-immediate
	// operand. Writing to an OperandImmediate operand is a reserved-
	// addressing-mode fault.
	OperandImmediate
)

// Operand is one decoded instruction operand. See
// docs/planning/PHASE-03 - instruction decode.md's design notes for why this is
// value-based rather than the C source's pointer/
// scratch-register mechanism (struct OPCODE's address[]/VAXaddr[]/regnum[]
// fields).
//
// Its fields are as narrow as their values allow, and ordered so that Go
// packs them without padding: four bytes, then Addr, then the two
// quadwords, 24 bytes in all. Decode fills six of these per instruction and
// handlers pass them by value to Load and Store, so their size is on the
// emulator's hot path (docs/PERFORMANCE.md, Study 1, R2; TestOperandSize).
type Operand struct {
	Access AccessKind
	Kind   OperandKind
	Reg    registers.Reg
	// Size is the operand's size in bytes: 1, 2, 4, 8, or 16. Convert it
	// with int(op.Size) where a size is passed on as an int.
	Size  uint8
	Addr  uint32
	Value uint64
	// High is the high-order 64 bits of a 16-byte immediate (an octaword
	// or H_floating I^# operand), whose low-order 64 bits are in Value.
	// It is zero for every other operand. See LoadOctaword.
	High uint64
}

// loadSized reads a size-byte (1, 2, or 4) data value at addr, through
// the ordinary data path (mem.LoadByte and friends).
func loadSized(cpu *registers.CPU, mem *vm.Memory, addr uint32, size int) (uint32, error) {
	switch size {
	case 1:
		b, err := mem.LoadByte(cpu, addr)

		return uint32(b), err

	case 2:
		w, err := mem.LoadWord(cpu, addr)

		return uint32(w), err

	case 4:
		return mem.LoadLongword(cpu, addr)

	default:
		panic(fmt.Sprintf("cpu: unsupported operand size %d", size))
	}
}

// fetchSized is loadSized for the instruction stream: it reads a size-byte
// (1, 2, or 4) value that is part of the instruction itself (a branch
// displacement, or an implicit or I^# immediate) through the memory's
// instruction-fetch window (vm.Memory.FetchByte and friends; see
// internal/vm/fetch.go and docs/PERFORMANCE.md, Study 1, R4). It returns
// exactly what loadSized would, and faults where loadSized would; the
// window only makes the common case faster.
//
// The decoder reads every byte of the instruction stream through a Fetch
// method, and reads data (the pointer a deferred mode follows) through a
// Load method, never the reverse: data accesses must not disturb the
// window, and the window must only ever hold the page the PC is in.
func fetchSized(cpu *registers.CPU, mem *vm.Memory, addr uint32, size int) (uint32, error) {
	switch size {
	case 1:
		b, err := mem.FetchByte(cpu, addr)

		return uint32(b), err

	case 2:
		w, err := mem.FetchWord(cpu, addr)

		return uint32(w), err

	case 4:
		return mem.FetchLongword(cpu, addr)

	default:
		panic(fmt.Sprintf("cpu: unsupported operand size %d", size))
	}
}

// signExtend32 sign-extends a size-byte (1, 2, or 4) value read from the
// instruction stream to a full 32 bits, matching the C source's SEXT macro.
func signExtend32(raw uint32, size int) int32 {
	switch size {
	case 1:
		return int32(int8(raw))

	case 2:
		return int32(int16(raw))

	default:
		return int32(raw)
	}
}

// decodeOperand parses one operand specifier from the instruction stream at
// *pc, advancing *pc past it (and past any addressing-mode-specific
// displacement/immediate data). cpu's general registers are read and, for
// addressing modes that compute a new register value (autoincrement/
// autodecrement, indexed-mode base resolution), written — same timing as
// decode_operand.c: register side effects happen during decode, exactly
// once per operand specifier evaluated.
//
// dtype is the operand's data type (Instruction.DataType): a short
// literal on a floating operand is a floating literal, encoded in that
// operand's format; on any other operand it's an integer.
//
// indexed is true only for the recursive call resolving Indexed mode's base
// operand specifier, to reject Indexed mode nested inside itself (see
// docs/DEVIATIONS.md).
//
// The operand is written to *op, which is reset first: decode fills an
// Operand in place, in the caller's Decoded, rather than returning one by
// value (docs/PERFORMANCE.md, Study 1, O3). On an error *op holds what was
// decoded so far, as the returned Operand used to.
//
// This is the Go port of decode_operand.c.
func decodeOperand(cpu *registers.CPU, mem *vm.Memory, pc *uint32, access AccessKind, size int, dtype DataType, indexed bool, op *Operand) error {
	*op = Operand{Access: access, Size: uint8(size)}

	// Branch and implicit-immediate operands are encoded directly in the
	// instruction stream with no addressing-mode byte at all — decode_
	// operand.c's `access >= OP_BR` fast path, checked before anything else
	// reads from the instruction stream.
	switch access {
	case AccessImmediate:
		raw, err := fetchSized(cpu, mem, *pc, size)
		if err != nil {
			return err
		}

		op.Kind = OperandImmediate
		op.Value = uint64(uint32(signExtend32(raw, size)))
		*pc += uint32(size)

		return nil

	case AccessBranch:
		raw, err := fetchSized(cpu, mem, *pc, size)
		if err != nil {
			return err
		}

		disp := signExtend32(raw, size)
		*pc += uint32(size)
		op.Kind = OperandMemory
		op.Addr = uint32(int32(*pc) + disp)

		return nil
	}

	// The operand specifier byte: TryFetchByte reads it with no function
	// call when it's in the memory's instruction-fetch window, as it nearly
	// always is, and FetchByte handles the rest (see fetchOpcode).
	optype, ok := mem.TryFetchByte(*pc)
	if !ok {
		var err error

		if optype, err = mem.FetchByte(cpu, *pc); err != nil {
			return err
		}
	}

	*pc++

	mode := optype >> 4
	reg := registers.Reg(optype & 0x0F)

	switch {
	case mode == 5: // Register direct: Rn. Fast path, matching the C
		// source's empirically-justified early special case for the most
		// common addressing mode.
		op.Kind = OperandRegister
		op.Reg = reg

		// An octaword (or H_floating) value in registers spans four of
		// them, Rn through Rn+3; starting past R11 would run into the
		// PC. See octawordRegisterLimit.
		if size == 16 && reg > octawordRegisterLimit {
			return &Fault{Code: ExcReservedAddr}
		}
		// A register has no VAX address, so an OP_AD/OP_VA operand (e.g.
		// MOVAL/PUSHAL's destination, a bitfield base) resolving to
		// Register mode has no address to report here -- but, per
		// decode_operand.c itself, decode does NOT fault this generically:
		// only a few individual handlers work around it themselves
		// (emul_mova.c and half of emul_push.c self-check and fault;
		// emul_call.c's CALLG/CALLS arglist operand instead uses the
		// register's own value as the address). A Phase 04 change made
		// this fault here, uniformly, for every OP_AD/OP_VA consumer at
		// once -- but Phase 12's first real end-to-end run of kernel.asm
		// (this project's own hand-written microkernel) found that its
		// CHMK dispatcher's `callg ap, (r0)` genuinely depends on the
		// old, per-handler behavior (reusing the caller's AP register
		// value as the new arglist address, a real tail-call idiom), and
		// bitfield.go's loadField/storeField already implement the
		// analogous OperandRegister case for a register-mode bitfield
		// base (a real, defined VAX feature -- the field spans adjacent
		// registers rather than memory) that this fault made unreachable.
		// Reverted per user direction (2026-09-15) rather than narrowed to
		// just CALLG, since neither of those other two consumers ever had
		// this check in the C source either. See docs/DEVIATIONS.md.
		return nil

	case mode < 4: // Short literal: S^#n (integer) or S^#f (float).
		op.Kind = OperandImmediate

		if dtype.IsFloat() {
			// A floating literal: its value (0.5 to 120) in the
			// operand's own format, as bits, as though read from memory.
			bits, _ := vaxfloat.Pack(floatFormat(dtype), vaxfloat.ShortLiteral(optype))
			op.Value, op.High = bits.Lo, bits.Hi
		} else {
			op.Value = uint64(optype)
		}

		if access != AccessRead {
			// A short literal has no address to write to — reserved
			// addressing mode fault, matching decode_operand.c. The
			// operand is still returned, same as the C source (which sets
			// decode_rc but keeps building the operand rather than
			// returning early).
			return &Fault{Code: ExcReservedAddr}
		}

		return nil

	case mode >= 8 && reg == registers.PC:
		return decodePCRelative(cpu, mem, pc, access, size, dtype, mode, op)

	default:
		return decodeGeneral(cpu, mem, pc, size, dtype, mode, reg, indexed, op)
	}
}

// decodeImmediate reads an immediate mode (I^#) operand's size bytes of
// data from the instruction stream into op. A quadword's (MOVQ, EDIV's
// dividend, a D_floating or G_floating operand) are read whole;
// decode_operand.c's loadSized only knew 1, 2, and 4 bytes, and the port
// panicked on 8. A floating immediate stays as its raw bits, in its own
// format, as a short literal's are (see fpu.go); a reserved one faults
// when the instruction loads it, as a reserved operand in memory does.
//
// Immediate mode is autoincrement on the PC, (PC)+, so for an address or
// field operand (PUSHAL I^#5, a field base) the operand is the data's own
// address in the instruction stream: a memory operand there. This port
// used to give it no address at all (PUSHAL I^#5 pushed zero).
func decodeImmediate(cpu *registers.CPU, mem *vm.Memory, pc *uint32, size int, dtype DataType, op *Operand) error {
	_ = dtype

	if op.Access == AccessAddress || op.Access == AccessVarField {
		op.Kind = OperandMemory
		op.Addr = *pc
		*pc += uint32(size)

		return nil
	}

	var raw uint64

	if size == 16 {
		// An octaword or H_floating immediate: 16 bytes of data in the
		// instruction stream, low-order quadword first. Go has no 128-bit
		// integer, so the low half goes in Value and the high half in
		// High (see LoadOctaword). An H_floating immediate stays as its
		// raw bits here; the floating code interprets them.
		//
		// These are read through the data path rather than the
		// instruction-fetch window (see fetchSized): 16-byte immediates
		// are rare, and an instruction-stream read through the data path
		// gets the same answer, just more slowly.
		lo, err := mem.LoadQuadword(cpu, *pc)
		if err != nil {
			return err
		}

		hi, err := mem.LoadQuadword(cpu, *pc+8)
		if err != nil {
			return err
		}

		*pc += 16
		op.Kind = OperandImmediate
		op.Value, op.High = lo, hi

		return nil
	}

	if size == 8 {
		lo, err := mem.FetchLongword(cpu, *pc)
		if err != nil {
			return err
		}

		hi, err := mem.FetchLongword(cpu, *pc+4)
		if err != nil {
			return err
		}

		raw = uint64(lo) | uint64(hi)<<32
	} else {
		v, err := fetchSized(cpu, mem, *pc, size)
		if err != nil {
			return err
		}

		// Zero-extended, as Load returns every other operand: an
		// instruction that wants the sign (CVTWL) extends it itself, and
		// MOVZWL #^XFFFF,R0 must leave 65535.
		raw = uint64(v)
	}

	*pc += uint32(size)
	op.Kind = OperandImmediate
	op.Value = raw

	return nil
}

// decodePCRelative handles the PC-relative addressing modes: Immediate,
// Absolute, and Byte/Word/Long Relative (direct and deferred) — the mode
// 0x08-0x0F forms selected by using the PC as the addressing-mode byte's
// register field.
func decodePCRelative(cpu *registers.CPU, mem *vm.Memory, pc *uint32, access AccessKind, size int, dtype DataType, mode byte, op *Operand) error {
	switch mode {
	case 0x08: // Immediate: I^#n
		if err := decodeImmediate(cpu, mem, pc, size, dtype, op); err != nil {
			return err
		}

		if access == AccessModify || access == AccessWrite {
			return &Fault{Code: ExcReservedAddr}
		}

		return nil

	case 0x09: // Absolute: @#addr
		addr, err := mem.FetchLongword(cpu, *pc)
		if err != nil {
			return err
		}

		*pc += 4
		op.Kind = OperandMemory
		op.Addr = addr

		return nil

	case 0x0A, 0x0B: // Byte relative [deferred]
		raw, err := mem.FetchByte(cpu, *pc)
		if err != nil {
			return err
		}

		*pc++

		return pcRelativeTarget(cpu, mem, pc, mode == 0x0B, int32(int8(raw)), op)

	case 0x0C, 0x0D: // Word relative [deferred]
		raw, err := mem.FetchWord(cpu, *pc)
		if err != nil {
			return err
		}

		*pc += 2

		return pcRelativeTarget(cpu, mem, pc, mode == 0x0D, int32(int16(raw)), op)

	case 0x0E, 0x0F: // Long relative [deferred]
		raw, err := mem.FetchLongword(cpu, *pc)
		if err != nil {
			return err
		}

		*pc += 4

		return pcRelativeTarget(cpu, mem, pc, mode == 0x0F, int32(raw), op)
	}

	panic("cpu: unreachable PC-relative mode")
}

// pcRelativeTarget resolves a PC-relative displacement (already read, with
// *pc already advanced past it) to a memory operand: pc+disp directly, or,
// deferred, the longword pointed to by pc+disp — one dereference, done at
// decode time, matching decode_operand.c's byte/word/long relative deferred
// cases.
func pcRelativeTarget(cpu *registers.CPU, mem *vm.Memory, pc *uint32, deferred bool, disp int32, op *Operand) error {
	target := uint32(int32(*pc) + disp)
	op.Kind = OperandMemory

	if !deferred {
		op.Addr = target

		return nil
	}

	addr, err := mem.LoadLongword(cpu, target)
	if err != nil {
		return err
	}

	op.Addr = addr

	return nil
}

// decodeGeneral handles the general-register addressing modes: Indexed,
// Register deferred, Autodecrement, Autoincrement [deferred], and Byte/
// Word/Long displacement (direct and deferred).
func decodeGeneral(cpu *registers.CPU, mem *vm.Memory, pc *uint32, size int, dtype DataType, mode byte, reg registers.Reg, indexed bool, op *Operand) error {
	switch mode {
	case 0x04: // Indexed: base[Rx]
		if indexed {
			// Index mode may not be used as the base of another Index
			// mode operand specifier — reserved addressing mode fault.
			// decode_operand.c detects this (`if (idx) return
			// VAX_ILLADDRFAULT`) but with a sentinel that bypasses the
			// normal set_fault/vax.fault mechanism entirely, so the
			// caller ends up handling a stale or mismatched fault instead
			// of this one; see docs/DEVIATIONS.md.
			return &Fault{Code: ExcReservedAddr}
		}

		index := cpu.GPR(reg)

		var base Operand
		if err := decodeOperand(cpu, mem, pc, op.Access, size, dtype, true, &base); err != nil {
			return err
		}

		op.Kind = OperandMemory
		op.Addr = base.Addr + index*uint32(size)

		return nil

	case 0x06: // Register deferred: (Rn)
		op.Kind = OperandMemory
		op.Addr = cpu.GPR(reg)

		return nil

	case 0x07: // Autodecrement: -(Rn)
		cpu.NoteOperandRegister(reg)

		v := cpu.GPR(reg) - uint32(size)
		cpu.SetGPR(reg, v)

		op.Kind = OperandMemory
		op.Addr = v

		return nil

	case 0x08: // Autoincrement: (Rn)+
		cpu.NoteOperandRegister(reg)

		v := cpu.GPR(reg)
		cpu.SetGPR(reg, v+uint32(size))

		op.Kind = OperandMemory
		op.Addr = v

		return nil

	case 0x09: // Autoincrement deferred: @(Rn)+
		// Rn holds the address of a longword containing the operand's
		// address; Rn is then advanced by 4 (always a longword pointer,
		// regardless of the operand's own size). One dereference resolves
		// the operand's address, left for later Operand.Load/Store to read
		// or write through — see docs/DEVIATIONS.md for how this departs
		// from decode_operand.c, which eagerly loads the operand's value
		// during decode instead, silently breaking write access through
		// this mode.
		cpu.NoteOperandRegister(reg)

		ptr := cpu.GPR(reg)
		cpu.SetGPR(reg, ptr+4)

		addr, err := mem.LoadLongword(cpu, ptr)
		if err != nil {
			return err
		}

		op.Kind = OperandMemory
		op.Addr = addr

		return nil

	case 0x0A, 0x0B: // Byte displacement [deferred]: B^n(Rn) / @B^n(Rn)
		raw, err := mem.FetchByte(cpu, *pc)
		if err != nil {
			return err
		}

		*pc++

		return displacementTarget(cpu, mem, reg, mode == 0x0B, int32(int8(raw)), op)

	case 0x0C, 0x0D: // Word displacement [deferred]
		raw, err := mem.FetchWord(cpu, *pc)
		if err != nil {
			return err
		}

		*pc += 2

		return displacementTarget(cpu, mem, reg, mode == 0x0D, int32(int16(raw)), op)

	case 0x0E, 0x0F: // Long displacement [deferred]
		raw, err := mem.FetchLongword(cpu, *pc)
		if err != nil {
			return err
		}

		*pc += 4

		return displacementTarget(cpu, mem, reg, mode == 0x0F, int32(raw), op)
	}

	panic("cpu: unreachable addressing mode")
}

// displacementTarget resolves Rn+disp to a memory operand: that address
// directly, or, deferred, the longword pointed to by it.
func displacementTarget(cpu *registers.CPU, mem *vm.Memory, reg registers.Reg, deferred bool, disp int32, op *Operand) error {
	target := uint32(int32(cpu.GPR(reg)) + disp)
	op.Kind = OperandMemory

	if !deferred {
		op.Addr = target

		return nil
	}

	addr, err := mem.LoadLongword(cpu, target)
	if err != nil {
		return err
	}

	op.Addr = addr

	return nil
}
