package corevms

import (
	"errors"
	"fmt"

	"github.com/tucats/govax/internal/registers"
)

// FaultContext is a hardware exception seen from a routine its condition
// handler calls, which ends the handler in a way the handler's own return
// can't: LIB$SIM_TRAP, which signals a trap in the fault's place, and
// LIB$DECODE_FAULT, which lets an action routine finish the instruction
// and then continues the program, restarts the instruction, resignals the
// fault, or signals another condition (docs/planning/PHASE-158, D.11 and
// D.15).
//
// Each way out first takes away what the handler put on the stack: the
// handler's call frame, the frames of the routines it called (the routine
// asking included), and any condition dispatched while they ran. Their
// saved registers don't matter: the caller gives every register R0 to R11
// the program is to have. What happens next is one of three things:
//
//   - Resume: the condition is over, and the program goes on in the frame
//     it happened in, as a handler's SS$_CONTINUE would let it, but at a
//     PC and with registers of the caller's choosing.
//   - Resignal: the search goes on to the next handler, as though the
//     handler had returned SS$_RESIGNAL.
//   - Signal: the condition is over, and another is signaled in its
//     place from the frame it happened in, as the hardware would signal an
//     exception there: the search starts again with that frame's handler.
type FaultContext struct {
	env  *Environment
	d    *conditionDispatch
	regs *ConditionRegisters
}

// FaultContext returns the hardware exception whose signal array is at sig,
// for the handler now running, as ConditionRegisters finds it. ok is false
// if sig isn't such an exception's.
func (env *Environment) FaultContext(sig uint32) (f *FaultContext, ok bool) {
	regs, ok := env.ConditionRegisters(sig)
	if !ok {
		return nil, false
	}

	return &FaultContext{env: env, d: regs.d, regs: regs}, true
}

// pcAddr is where the signal array holds the exception's PC; its PSL
// follows.
func (f *FaultContext) pcAddr() uint32 {
	return f.d.sig + 4*(f.d.sigCount-1)
}

// Registers returns R0 to R15 as they were when the exception happened:
// AP, FP, and SP the frame's it happened in, and PC the signal array's,
// which for a fault is the instruction's own address.
func (f *FaultContext) Registers() ([16]uint32, error) {
	var regs [16]uint32

	for n := range 15 {
		v, err := f.regs.Get(n)
		if err != nil {
			return regs, err
		}

		regs[n] = v
	}

	pc, err := f.env.mem.LoadLongword(f.env.cpu, f.pcAddr())
	regs[15] = pc

	return regs, err
}

// PSL returns the signal array's PSL, the processor status the exception
// left.
func (f *FaultContext) PSL() (uint32, error) {
	return f.env.mem.LoadLongword(f.env.cpu, f.pcAddr()+4)
}

// leave takes away the handler's frames and everything above them on the
// stack (see FaultContext). A routine that calls back and is waiting in
// those frames for its callback is abandoned; the one asking, which may
// be such a routine, is running and isn't.
func (f *FaultContext) leave() {
	p := f.env.Process

	for i, d := range p.conditions {
		if d == f.d {
			p.conditions = p.conditions[:i+1]

			break
		}
	}

	mode := f.env.cpu.PSL().CurMod()

	for n := len(p.shimCalls); n > 0; n-- {
		call := p.shimCalls[n-1]
		if call == p.runningShim {
			continue
		}

		if call.mode != mode || call.sp >= f.d.sp {
			break
		}

		f.env.abandonShimCall(call)
	}
}

// setRegisters loads R2 to R11 from regs, and AP: the registers a handler's
// RET would have put back. R0 and R1 are each caller's to place.
func (f *FaultContext) setRegisters(regs [16]uint32) {
	c := f.env.cpu

	for n := 2; n <= 11; n++ {
		c.SetGPR(registers.Reg(n), regs[n])
	}

	c.SetGPR(registers.AP, f.regs.ap)
}

// keptPSL are the PSL bits a continue takes from the signal array's PSL,
// as continueCondition's: the condition codes, trap enables, and T (the
// low byte), and TP.
const keptPSL = 0xFF | 1<<30

// Resume ends the condition, and the program goes on in the frame it
// happened in at regs[15], with R0 to R11 from regs and psl's condition
// codes, trap enables, T, and TP; its AP, FP, and SP are the frame's. It
// returns R0, which the asking routine is to return: a routine's result
// is the R0 the program gets.
func (f *FaultContext) Resume(regs [16]uint32, psl uint32) uint32 {
	c, d := f.env.cpu, f.d

	f.leave()
	f.env.endDispatch()
	f.setRegisters(regs)
	c.SetGPR(registers.R1, regs[1])
	c.SetGPR(registers.SP, d.resumeSP)
	c.SetGPR(registers.FP, d.resumeFP)
	c.SetGPR(registers.PC, regs[15])
	c.SetPSL(d.resumePSL&^keptPSL | registers.PSL(psl&keptPSL))

	return regs[0]
}

// Resignal goes on with the search past the handler, as though it had
// returned SS$_RESIGNAL: the mechanism array's R0 and R1 are regs[0] and
// regs[1], the signal array's PC and PSL regs[15] and psl, and R2 to R11
// regs'. It returns the R0 the asking routine is to return, which
// SYS$SRCHANDLER reads as the handler's answer.
func (f *FaultContext) Resignal(regs [16]uint32, psl uint32) (uint32, error) {
	c, d, mem := f.env.cpu, f.d, f.env.mem

	err := errors.Join(
		mem.StoreLongword(c, d.mech+12, regs[0]),
		mem.StoreLongword(c, d.mech+16, regs[1]),
		mem.StoreLongword(c, f.pcAddr(), regs[15]),
		mem.StoreLongword(c, f.pcAddr()+4, psl),
	)
	if err != nil {
		return 0, fmt.Errorf("rtl: can't update the condition's arrays at %08X: %w", d.sig, err)
	}

	f.leave()
	f.setRegisters(regs)
	c.SetGPR(registers.SP, d.sp)
	c.SetGPR(registers.FP, f.regs.fp)
	c.SetGPR(registers.PC, srchandlerAddr)
	d.calling = true

	return ssResignal, nil
}

// Signal ends the condition and signals another in its place from the frame
// it happened in: words is the new signal array's condition and arguments,
// without the count, PC, or PSL; the PC is regs[15] and the PSL psl, and R0
// to R11 are regs'. The search starts again at the frame's handler, as for
// an exception the hardware raised there.
func (f *FaultContext) Signal(words []uint32, regs [16]uint32, psl uint32) error {
	c, d := f.env.cpu, f.d

	f.leave()
	f.env.endDispatch()
	f.setRegisters(regs)
	c.SetGPR(registers.SP, d.resumeSP)
	c.SetGPR(registers.FP, d.resumeFP)

	next := &conditionDispatch{
		kind:        kindException,
		resumeSP:    d.resumeSP,
		resumeFP:    d.resumeFP,
		resumePSL:   d.resumePSL&^keptPSL | registers.PSL(psl&keptPSL),
		conditionSP: d.resumeSP,
	}

	sig := append(append([]uint32(nil), words...), regs[15], psl)

	if !f.env.startDispatch(next, sig, regs[0], regs[1]) {
		return fmt.Errorf("rtl: can't signal %08X: the stack at %08X can't be written", words[0], d.resumeSP)
	}

	return nil
}
