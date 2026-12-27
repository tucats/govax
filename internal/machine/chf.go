package machine

import (
	"github.com/tucats/govax/internal/cpu"
	"github.com/tucats/govax/internal/registers"
)

// This file is Condition Handling Facility frame search and format
// capability -- see docs/planning/PHASE-20 - shims and exceptions.md.
//
// Both only ever run for a fault whose SCB vector is kernel.asm's own
// "console$handler" sentinel (0xFFFFFFFF): a real vector switches stack/
// mode and resumes at a real handler address inside Engine.HandleFault
// itself, with none of this involved. Unlike that case, chf/format_exception
// never touch the mode stack at all -- they operate directly on whatever
// stack/mode was live when the fault happened, matching the C source's own
// registers.SP-relative pushes with no set_mode_stack call anywhere in either
// routine.
//
// This lives in internal/console, not internal/cpu, because invoking a
// condition handler found on the frame chain means making a nested call and
// running it to completion -- exactly Console.Call's own job (built for
// Phase 13's LIB$INITIALIZE/main-image transfer, reused here for the same
// "call an entry point, run until it returns via RET" primitive), which
// internal/cpu deliberately doesn't provide on its own (see
// docs/planning/PHASE-13 - image activation.md's "Key finding").

// maxCHFDepth is the frame-chase bail-out count, so a corrupt or cyclic
// FP chain can't hang the search forever.
const maxCHFDepth = 4096

// handleConsoleFault is the Go port of format_exception(): try the
// Condition Handling Facility frame search first (matching format_exception's
// own `if (chf() == VAX_OK) return VAX_OK`), and if no installed handler
// wanted the exception, print a %GOVAX-E-CONHANDLER-style diagnostic and halt
// the machine cleanly -- never returning an error, since both outcomes are
// this port's own definition of "handled" (a real condition handler ran, or
// the console's own reporting did).
func (m *Machine) handleConsoleFault(f *cpu.ConsoleHandlerFault) error {
	handled, err := m.chf(f)
	if err != nil {
		return err
	}

	if handled {
		return nil
	}

	return m.formatException(f)
}

// chf walks the call-frame chain from the live FP looking for a VMS
// condition handler (frame offset 0, invoking the first one
// found (invokeHandler) and, if it declines, continuing the search from
// that frame's own caller. Returns true once some handler continues.
func (m *Machine) chf(f *cpu.ConsoleHandlerFault) (bool, error) {
	fp := m.CPU.GPR(registers.FP)
	ap := m.CPU.GPR(registers.AP)

	if fp == 0 || ap == 0 {
		return false, nil
	}

	for count := 0; count < maxCHFDepth; count++ {
		handler, err := m.Mem.LoadLongword(m.CPU, fp)
		if err != nil {
			return false, err
		}

		if handler != 0 {
			handled, err := m.invokeHandler(f, handler, fp, count+1)
			if err != nil {
				return false, err
			}

			if handled {
				return true, nil
			}
		}

		// Skip the mask longword, saved AP, and saved-register area, purely
		// to advance addr past them and detect a corrupt frame.
		maskWord, err := m.Mem.LoadLongword(m.CPU, fp+4)
		if err != nil {
			return false, err
		}

		if _, err := m.Mem.LoadLongword(m.CPU, fp+8); err != nil { // saved AP
			return false, err
		}

		newFP, err := m.Mem.LoadLongword(m.CPU, fp+12)
		if err != nil {
			return false, err
		}

		addr := fp + 16
		mask := (maskWord >> 16) & 0x0FFF

		for n := uint(0); n <= 11; n++ {
			if mask&(1<<n) == 0 {
				continue
			}

			if _, err := m.Mem.LoadLongword(m.CPU, addr); err != nil {
				return false, err
			}

			addr += 4
		}

		fp = newFP

		if fp == 0 || fp == cpu.SentinelReturn {
			break
		}
	}

	return false, nil
}

// invokeHandler builds the VMS signal-argument and mechanism-argument
// vectors on the current stack (matching chf's own push sequence exactly:
// PSL, PC, each signal argument high-to-low, the condition code, then the
// signal-array length; then R1, R0, the frame-chase depth, the live FP, and
// the mechanism-array length) and calls handler(sigargs, mechargs) via
// Console.Call, restoring SP afterward regardless of outcome -- matching
// chf's own saved_sp restore, which happens whether or not the handler
// continued.
//
// On return, R0/R1 are always restored to their pre-call values first
// (matching chf's own unconditional `registers.R0 = saved_r0; registers.R1 = saved_r1`
// right after reading the handler's return code) -- a handler that declines
// must not leave register corruption behind for the *next* frame's handler
// to inherit. Only if the handler's R0 return code has bit 0 set does it
// additionally reload R0, R1, and PC from the mechanism/signal arrays'
// own R0/R1/PC slots -- exactly VMS's own resignal/continue protocol,
// where a handler communicates where to resume (ordinarily the original
// fault PC, but a handler may have overwritten that slot to redirect
// execution, e.g. to skip the faulting instruction) by writing directly
// into those stack slots rather than through its own return value.
func (m *Machine) invokeHandler(f *cpu.ConsoleHandlerFault, handler, frameFP uint32, depth int) (bool, error) {
	savedSP := m.CPU.GPR(registers.SP)
	savedHalted := m.Engine.Halted()
	savedR0 := m.CPU.GPR(registers.R0)
	savedR1 := m.CPU.GPR(registers.R1)

	push := func(v uint32) (uint32, error) {
		sp := m.CPU.GPR(registers.SP) - 4
		m.CPU.SetGPR(registers.SP, sp)

		return sp, m.Mem.StoreLongword(m.CPU, sp, v)
	}

	restore := func() {
		m.CPU.SetGPR(registers.SP, savedSP)

		if !savedHalted {
			// Console.Call's own step loop may have halted the machine
			// running the handler (an explicit HALT inside it, however
			// unusual) -- matching chf's own `vax.halted = saved_halt`
			// unconditional restore.
			m.Engine.ClearHalted()
		}
	}

	if _, err := push(uint32(f.PSL)); err != nil {
		return false, err
	}

	argPC, err := push(f.PC)
	if err != nil {
		restore()

		return false, err
	}

	for i := len(f.Args) - 1; i >= 0; i-- {
		if _, err := push(f.Args[i]); err != nil {
			restore()

			return false, err
		}
	}

	if _, err := push(uint32(f.Code)); err != nil {
		restore()

		return false, err
	}

	sigargs := m.CPU.GPR(registers.SP) - 4

	if _, err := push(uint32(3 + len(f.Args))); err != nil {
		restore()

		return false, err
	}

	mechR1, err := push(f.R1)
	if err != nil {
		restore()

		return false, err
	}

	mechR0, err := push(f.R0)
	if err != nil {
		restore()

		return false, err
	}

	if _, err := push(uint32(depth)); err != nil {
		restore()

		return false, err
	}

	if _, err := push(frameFP); err != nil {
		restore()

		return false, err
	}

	mechargs := m.CPU.GPR(registers.SP) - 4

	if _, err := push(4); err != nil {
		restore()

		return false, err
	}

	if m.CPU.DebugEnabled(registers.DebugExceptions) {
		m.Printf("DEBUG: condition handler executing CALL %08X ( %08X, %08X )\n", handler, sigargs, mechargs)
	}

	// The handler's run is nested inside the program's: it must run in
	// this process and come back to it, so no other process may run
	// meanwhile (docs/planning/PHASE-43 - processes.md, bug 7;
	// docs/planning/PHASE-44 - scheduler.md, subtask 8).
	unfreeze := m.Engine.FreezeScheduling()
	callErr := m.Call(handler, false, sigargs, mechargs)

	unfreeze()

	restore()

	if callErr != nil {
		return false, callErr
	}

	rc := m.CPU.GPR(registers.R0)

	if m.CPU.DebugEnabled(registers.DebugExceptions) {
		m.Printf("DEBUG: condition handler returns %08X\n", rc)
	}

	m.CPU.SetGPR(registers.R0, savedR0)
	m.CPU.SetGPR(registers.R1, savedR1)

	if rc&1 == 0 {
		return false, nil
	}

	r0, err := m.Mem.LoadLongword(m.CPU, mechR0)
	if err != nil {
		return false, err
	}

	r1, err := m.Mem.LoadLongword(m.CPU, mechR1)
	if err != nil {
		return false, err
	}

	pc, err := m.Mem.LoadLongword(m.CPU, argPC)
	if err != nil {
		return false, err
	}

	m.CPU.SetGPR(registers.R0, r0)
	m.CPU.SetGPR(registers.R1, r1)
	m.CPU.SetGPR(registers.PC, pc)

	return true, nil
}

// formatException is the Go port of format_exception's own fallback
// reporting (once chf found no handler that wanted the exception): print a
// %GOVAX-E-CONHANDLER-style diagnostic naming the exception and its signal
// arguments, then halt. Uses exceptionName's short SCB-style names (RESOP,
// ACCVIO, ...).
func (m *Machine) formatException(f *cpu.ConsoleHandlerFault) error {
	m.Printf("%%GOVAX-E-CONHANDLER, %s, PC=%08X  PSL=%08X\n", exceptionName(f.Code), f.PC, uint32(f.PSL))

	if len(f.Args) > 0 {
		m.Printf("-GOVAX-E-CONSIGARG, There are %d signal arguments,\n       ", len(f.Args))

		for i, a := range f.Args {
			if i > 0 {
				m.Printf(", ")
			}

			m.Printf("%08X", a)
		}

		m.Printf("\n")
	}

	m.Engine.Halt()

	return nil
}
