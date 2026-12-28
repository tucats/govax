package machine

import (
	"github.com/tucats/govax/internal/registers"
)

// A routine called while process 1's image is stopped.
//
// An image that RUN started can be stopped in the middle of its run: at
// a breakpoint or after a STEP, with the debugger's prompt showing, or
// at DCL's Ctrl/Y level. A command typed there may call a routine: the
// debugger's CALL, and DCL's SPAWN and ATTACH, which call the library's
// routines.
//
// The routine runs where the image stopped, in the image's mode and on
// the image's stack, beneath whatever the image has there. Its frame is
// one of the console's (cpu.Engine.CallEntry), so its RET ends the run.
// That return is the routine's, not the image's. The image must be left
// exactly as it stopped, so that GO, STEP, or CONTINUE takes it on from
// there. The VMS debugger's CALL works the same way: "value returned
// is", and the program is where it was (testdata/dbgcmd's call.dlg).
//
// So the image's registers are saved before the call, and the routine's
// return puts them back. R0 and R1 are left as the routine set them:
// they are its value, which whoever called it reads (SPAWN its status,
// the CALL command the value it displays, after which the debugger puts
// the image's own R0 and R1 back).
//
// The routine may call $EXIT. That is the image's exit: its exit
// handlers run, and the image ends where it is, with nothing returned
// to. An image that RUN called from kernel mode, on a frame of the
// console's own, ends otherwise by returning from that frame
// (cpu.ImageEnder's ImageOnFrame). While a routine called this way is
// running, the nearest frame of the console's is the routine's, not the
// image's, so the image isn't on a frame then: it ends as an image in
// user mode does, and the console takes its stack pointer back
// (EndImageWithoutFrame).

// imageCall is what the image had in its general registers and its PSL
// when a routine was called while it was stopped.
type imageCall struct {
	gpr [16]uint32
	psl registers.PSL
}

// inStoppedImage reports whether a routine that is called now is called
// in the middle of process 1's image: one that RUN started, that hasn't
// ended, and whose process has the CPU. The image's own start is the
// first routine entered after RUN (imageStarting), and is no such call.
func (m *Machine) inStoppedImage() bool {
	return m.imageActive && !m.imageStarting && m.RunningProcess() == m.processOne
}

// callInImage calls the routine at addr, with args, where process 1's
// image stopped, and remembers the image's registers for the routine's
// return (returnToImage).
func (m *Machine) callInImage(addr uint32, args ...uint32) error {
	var saved imageCall

	for i := range saved.gpr {
		saved.gpr[i] = m.CPU.GPR(registers.Reg(i))
	}

	saved.psl = m.CPU.PSL()

	// A call that can't be made (no entry mask at addr, no room on the
	// image's stack) has changed nothing that needs putting back.
	if err := m.Engine.CallEntry(addr, args...); err != nil {
		return err
	}

	m.imageCalls = append(m.imageCalls, saved)

	return nil
}

// returnToImage is the return of a routine that was called while
// process 1's image was stopped: the image has its registers and its PSL
// again, but for R0 and R1, the routine's value. It reports false, and
// changes nothing, when no such call is open: the return is then the
// image's own end, or a routine's that was called with no image.
func (m *Machine) returnToImage() bool {
	n := len(m.imageCalls)
	if n == 0 || m.RunningProcess() != m.processOne {
		return false
	}

	saved := m.imageCalls[n-1]
	m.imageCalls = m.imageCalls[:n-1]

	for r := registers.R2; r <= registers.PC; r++ {
		m.CPU.SetGPR(r, saved.gpr[r])
	}

	// The PSL carries the access mode that memory's protection checks
	// are made for, so what the memory cached for the routine goes.
	m.CPU.SetPSL(saved.psl)
	m.Mem.InvalidateProtection()

	return true
}

// InImageCall reports whether a routine that was called while process
// 1's image was stopped hasn't returned yet. A return to the console now
// is that routine's, not the image's end.
func (m *Machine) InImageCall() bool { return len(m.imageCalls) > 0 }

// forgetImageCalls is the end of process 1's image, however it ends: a
// routine that was called while the image was stopped has no image left
// to return to. The routine's own call of $EXIT ends the image so.
func (m *Machine) forgetImageCalls() { m.imageCalls = nil }
