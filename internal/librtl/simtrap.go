package librtl

import (
	"errors"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/disasm"
	"github.com/tucats/govax/internal/vmsdef"
)

// LIB$SIM_TRAP (LIBRTL2):
//
//	LIB$SIM_TRAP signal-args ,mechanism-args
//
// The first VAXes reported floating overflow, underflow, and divide by
// zero as traps: the instruction finished, with a result, and the PC
// pointed past it. Later ones, govax's among them, report them as faults:
// the instruction does nothing, and the PC still points at it. A program
// written for the traps establishes this routine as a condition handler, or
// calls it from one, to have them back.
//
// Given SS$_FLTDIV_F, FLTOVF_F, or FLTUND_F from an instruction, it
// finishes the instruction as the trap would have: the destination gets
// the reserved operand (^X8000 in its first word, zero in the rest) with
// the condition codes N and Z set and V and C clear, or for an underflow
// (which faults only with the PSL's FU set) zero with only Z set, and the
// instruction's autoincrements and autodecrements are made. Then it
// signals the trap, SS$_FLTDIV, FLTOVF, or FLTUND, with the PC past the
// instruction, from the frame the fault happened in: the handlers are
// searched again from that frame's, and one that continues goes on after
// the instruction. It doesn't return to its caller. Established as the
// faulting routine's own handler it is called again with the trap, which
// isn't a fault, and resignals it to the next handler (testdata/lib158's
// LIB158D T01 to T11 and LIB158E's T09; docs/planning/PHASE-158, V.17,
// V.29, and D.11).
//
// Anything else is SS$_RESIGNAL, returned: another condition, a
// condition LIB$SIGNAL signaled, or fewer than two arguments. The
// destination of an instruction with more than one result (EMODx) is its
// last floating one; VMS's choice there is unconfirmed.

// simTraps maps each floating fault's condition to its trap's.
var simTraps = map[uint32]uint32{
	vmsdef.Symbols["SS$_FLTDIV_F"] & condIDMask: vmsdef.Symbols["SS$_FLTDIV"],
	vmsdef.Symbols["SS$_FLTOVF_F"] & condIDMask: vmsdef.Symbols["SS$_FLTOVF"],
	vmsdef.Symbols["SS$_FLTUND_F"] & condIDMask: vmsdef.Symbols["SS$_FLTUND"],
}

// ssFltUndF is SS$_FLTUND_F, whose result is zero.
var ssFltUndF = vmsdef.Symbols["SS$_FLTUND_F"]

// The PSL's condition codes.
const (
	pslN = 8
	pslZ = 4
	pslV = 2
	pslC = 1
)

func libSimTrap(env *corevms.Environment, argv []uint32) (uint32, error) {
	if len(argv) < 2 {
		return ssResignal, nil
	}

	mem, c := env.Memory(), env.CPU()

	count, err1 := mem.LoadLongword(c, argv[0])
	cond, err2 := mem.LoadLongword(c, argv[0]+4)

	if err := errors.Join(err1, err2); err != nil {
		return memoryFault(env, err)
	}

	trap, ok := simTraps[cond&condIDMask]
	if !ok || count < 3 {
		return ssResignal, nil
	}

	f, ok := env.FaultContext(argv[0])
	if !ok {
		return ssResignal, nil
	}

	regs, err1 := f.Registers()
	psl, err2 := f.PSL()

	if err := errors.Join(err1, err2); err != nil {
		return memoryFault(env, err)
	}

	inst, err := disasm.Disassemble(streamReader{env}, regs[15])
	if err != nil {
		return ssResignal, nil
	}

	e := operandEval{env: env, regs: regs}

	// The destination: the last operand written, preferring a floating
	// one. Every specifier is worked through, for its register changes.
	var (
		dest     disasm.Operand
		destAddr uint32
		found    bool
	)

	for _, op := range inst.Operands {
		var addr uint32

		if inMemory(op) {
			if addr, err = e.address(op); err != nil {
				return memoryFault(env, err)
			}
		}

		if !writes(op.Access) || op.Mode == disasm.ModeLiteral || op.Mode == disasm.ModeImmediate {
			continue
		}

		if !found || op.Type.IsFloat() || !dest.Type.IsFloat() {
			dest, destAddr, found = op, addr, true
		}
	}

	if !found {
		return ssResignal, nil
	}

	// The result: the reserved operand, or zero for an underflow.
	value := make([]byte, max(dest.Size, 4))
	codes := uint32(pslZ)

	if cond&condIDMask != ssFltUndF&condIDMask {
		value[1] = 0x80
		codes |= pslN
	}

	if dest.Mode == disasm.ModeRegister {
		for i := 0; i < len(value); i += 4 {
			if n := dest.Register + i/4; n < 15 {
				e.regs[n] = uint32(value[i]) | uint32(value[i+1])<<8 | uint32(value[i+2])<<16 | uint32(value[i+3])<<24
			}
		}
	} else {
		for i, b := range value[:dest.Size] {
			if err := mem.StoreByte(c, destAddr+uint32(i), b); err != nil {
				return memoryFault(env, err)
			}
		}
	}

	e.regs[15] = regs[15] + inst.Length
	psl = psl&^(pslN|pslZ|pslV|pslC) | codes

	return 0, f.Signal([]uint32{trap}, e.regs, psl)
}
