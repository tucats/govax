package cpu

import (
	"errors"
	"fmt"

	"github.com/tucats/govax/internal/registers"
)

// The engine's half of image exit (docs/planning/PHASE-26 - more system
// services.md subtask 19).
//
// When a VMS program calls $EXIT, VMS first calls each *exit handler*
// the program declared ($DCLEXH), then ends the image, returning to the
// command interpreter; $EXIT never returns to its caller. In govax the
// RTL keeps the handler lists and decides what happens next. It asks the
// engine for the two things only the engine can do:
//
//   - Call a handler: SystemService returns a *ServiceCall, and
//     callForService builds the call frame, exactly as CALLG would, with
//     the XFC as the return address. The handler's RET lands back on
//     $EXIT's XFC, which calls the service again for the next handler.
//   - End the image: SystemService returns ErrImageExit, and exitImage
//     reports ErrConsoleCallReturned to whoever steps the engine, the
//     usual end of a RUN, which runs the image down. For a program that
//     the console called on a frame of its own (Engine.CallEntry: the
//     console's CALL, and its RUN from kernel mode) the stack is first
//     unwound to that frame, which is returned from, as if the program's
//     main routine had returned. An image that a command interpreter
//     started, the console's DCL among them, or a process's one image,
//     has no such frame (StartImage), and nothing of its stack is looked
//     at.

// maxUnwindFrames bounds exitImage's walk up the frame chain, so a
// corrupted chain that loops back on itself stops the machine instead
// of hanging it. Only steps that don't go up the stack count: a caller's
// frame is normally at a higher address than its callee's (stacks grow
// down), and a chain that keeps climbing can't loop, however long it is
// (a runaway recursion fills a stack with hundreds of thousands of
// frames).
const maxUnwindFrames = 100_000

// callForService calls call.Routine with the argument list call.ArgList,
// as the instruction CALLG call.ArgList, call.Routine would if it were
// the XFC now executing: the saved return address is the XFC itself
// (instructionPC), so the routine's RET executes the XFC again. A tail
// call (call.Tail) saves the next instruction's address, and an image's
// call (call.Image) is an image's start (StartImage).
//
// A fault building the frame (an unreadable entry mask) is returned for
// Step to raise at the XFC.
func (e *Engine) callForService(call *ServiceCall) error {
	if call.Image {
		return e.StartImage(call.Routine, call.ArgList, call.Stack, call.Return)
	}

	// CALLG's own steps (emulCall): remember SP, align it to a longword,
	// and build the frame. calls=false: RET won't pop the argument list,
	// which the caller owns.
	savedSP := e.cpu.GPR(registers.SP)
	e.cpu.SetGPR(registers.SP, savedSP&^3)

	returnPC, returnFP := e.instructionPC, e.cpu.GPR(registers.FP)

	if call.Tail {
		returnPC = e.cpu.GPR(registers.PC) // the XFC's operand is read: PC is past it
	}

	return e.buildCallFrame(call.ArgList, call.Routine, savedSP, returnPC, returnFP, false)
}

// imageStartPSL is the PSL an image starts with: current and previous
// mode user, interrupt priority level 0, and every flag clear. VMS 7.1
// showed 03C00000 at an image's first instruction (testdata/mode210's
// T2). Nothing of the PSL that ran before reaches the image, and nothing
// of one image's PSL reaches the next.
const imageStartPSL = registers.PSL(uint32(registers.User)<<24 | uint32(registers.User)<<22)

// StartImage starts an image: the CPU leaves the mode it is in for user
// mode, as an REI would leave it, and routine, the image's first
// procedure, is called there with the argument list argList.
//
// VMS's command interpreter does this for each image it runs (VAX/VMS
// Internals and Data Structures, 23.3.3): it goes to user mode, clears
// FP, which ends the chain of call frames, and calls the image on the
// user stack; the instruction after that call calls $EXIT with the
// image's R0. So here:
//
//   - The stack pointer of the mode the CPU is leaving is kept in that
//     mode's register (SSP for a command interpreter in supervisor
//     mode), where the image can't reach it.
//   - The PSL is new (imageStartPSL).
//   - SP is stack, the user stack's high end, and FP is 0. AP is
//     argList, or, when that is 0, an empty argument list pushed first.
//   - The routine's frame saves an FP of 0, and its return address is
//     returnPC, the instructions that call $EXIT with R0. The image may
//     write over the frame as it likes: nothing that ends the image
//     reads it.
//
// If the frame can't be built (the entry mask can't be read, or the
// stack can't be written), the CPU is left as it was, and the error is
// returned. It is not a fault for the image to handle, since the image
// hasn't begun.
func (e *Engine) StartImage(routine, argList, stack, returnPC uint32) error {
	c := e.cpu
	oldPSL, oldSP, oldFP, oldAP := c.PSL(), c.GPR(registers.SP), c.GPR(registers.FP), c.GPR(registers.AP)

	if !oldPSL.IS() {
		c.SetPR(registers.PrivReg(oldPSL.CurMod()), oldSP)
	}

	c.SetPSL(imageStartPSL)
	c.SetPR(registers.IPL, 0)
	e.mem.InvalidateProtection()

	c.SetGPR(registers.SP, stack&^3)
	c.SetGPR(registers.FP, 0)
	c.SetGPR(registers.AP, 0)

	err := error(nil)

	// With no argument list given, the routine gets an empty one, a
	// count of 0 at the stack's high end.
	if argList == 0 {
		stack = stack&^3 - 4
		argList = stack

		c.SetGPR(registers.SP, stack)
		err = e.mem.StoreLongword(c, stack, 0)
	}

	if err == nil {
		err = e.buildCallFrame(argList, routine, stack, returnPC, 0, false)
	}

	if err != nil {
		c.SetPSL(oldPSL)
		c.SetPR(registers.IPL, oldPSL.IPL())
		e.mem.InvalidateProtection()

		c.SetGPR(registers.SP, oldSP)
		c.SetGPR(registers.FP, oldFP)
		c.SetGPR(registers.AP, oldAP)

		return fmt.Errorf("cpu: can't start an image at %08X on the stack at %08X: %v", routine, stack, err)
	}

	if e.cpu.DebugEnabled(registers.DebugCHM) && oldPSL.CurMod() != registers.User {
		fmt.Fprintf(e.cpu.DebugWriter(), "DEBUG(CHM): CHANGE MODE FROM %s TO USER AT %08X\n",
			accessModeNames[oldPSL.CurMod()], e.instructionPC)
	}

	return nil
}

// ImageEnder is implemented by SystemServices that can end an image
// with no call frame to return from.
//
// An image's call frames are on its own stack, which it may write as it
// likes: a program that stores through a pointer it never set, one that
// happens to hold an address in the stack, writes over its frames, the
// one its image was called on among them. VMS's $EXIT never looks at the
// stack: it runs the image down and the command interpreter goes on,
// whatever the image did to its own memory.
//
// ImageOnFrame says whether the running program is one that the console
// called on a frame of its own (Engine.CallEntry). False is an image
// that StartImage started: it ends where it is, and exitImage reads
// nothing of its stack. For a program that is on a frame, exitImage
// looks for the frame, and when it finds none to return from, it asks
// EndImageWithoutFrame whether an image is running that whoever started
// it can end all the same: one whose starter keeps what it needs
// afterwards (the stack pointer, for one) and doesn't rely on the frame
// for it. True ends the image as its frame's RET would have
// (ErrConsoleCallReturned); false, or services that aren't an
// ImageEnder, leaves the machine to halt, as it does for a program
// nothing started as an image.
type ImageEnder interface {
	ImageOnFrame() bool
	EndImageWithoutFrame() bool
}

// exitImage ends the running program. An image that StartImage started
// ends where it is (ImageEnder's ImageOnFrame false): ErrConsoleCallReturned,
// with FP and PC SentinelReturn and R0 the exit status, for whoever
// started it to take the CPU back.
//
// A program on a frame of the console's is unwound to it: exitImage
// follows the chain of call
// frames from FP (each frame's saved FP, at FP+12, is its caller's
// frame) to the one Engine.CallEntry built — the frame whose saved PC and
// FP are both SentinelReturn — and executes RET from it. That discards
// every frame in between, restores the registers the console's call
// saved, and reports ErrConsoleCallReturned, just as if the program's
// outermost procedure had returned. R0, the exit status, is untouched.
//
// Frame layout, from FP up: condition handler (+0), entry mask and saved
// PSW (+4), saved AP (+8), saved FP (+12), saved PC (+16).
//
// The frames are the program's own memory, so the walk may find nothing:
// the program wrote over its stack, or set FP itself. Then, and when the
// frame is found but its RET can't be carried out (a saved register
// mask written over, which sends RET past the stack's end), the image
// ends without its frame if the services can end one so (ImageEnder):
// FP and PC are left as the RET would have left them, SentinelReturn,
// and the other registers as the program had them, for whoever started
// the image to put right. The image must end whatever its stack holds:
// in a multiuser system the alternative, halting, stops every user's
// work for one user's bug.
//
// If nothing can end an image so — the program was started with START
// rather than by a console CALL or RUN — there's nowhere to return to, so
// the machine halts (ErrHalted), leaving R0 as the exit status.
func (e *Engine) exitImage() error {
	ender, ends := e.services.(ImageEnder)

	if !ends || ender.ImageOnFrame() {
		if fp, ok := e.imageFrame(); ok {
			e.cpu.SetGPR(registers.FP, fp)

			if err := emulRet(e, nil); errors.Is(err, ErrConsoleCallReturned) {
				return err
			}
		}
	}

	if ends && ender.EndImageWithoutFrame() {
		e.cpu.SetGPR(registers.FP, SentinelReturn)
		e.cpu.SetGPR(registers.PC, SentinelReturn)

		return ErrConsoleCallReturned
	}

	return ErrHalted
}

// imageFrame follows the chain of call frames from FP to the frame an
// image was called on, the one whose saved PC and FP are both
// SentinelReturn, and returns its address. ok is false if the chain
// ends, loops, or can't be read before one is found.
func (e *Engine) imageFrame() (frame uint32, ok bool) {
	fp := e.cpu.GPR(registers.FP)

	for n := 0; n < maxUnwindFrames && fp != 0; {
		savedFP, err := e.mem.LoadLongword(e.cpu, fp+12)
		if err != nil {
			break
		}

		savedPC, err := e.mem.LoadLongword(e.cpu, fp+16)
		if err != nil {
			break
		}

		if savedFP == SentinelReturn && savedPC == SentinelReturn {
			return fp, true
		}

		if savedFP <= fp {
			n++
		}

		fp = savedFP

		// Each frame is an instruction boundary for the pager: the walk
		// keeps nothing it translated, so the reclaimer may run between
		// frames, as between instructions. A long chain on pages paged
		// out would otherwise empty the free list in one step.
		e.mem.BeginInstruction()
	}

	return 0, false
}

// EndImage ends the running program where it stopped, as $EXIT ends it
// once its exit handlers have run: the stack is unwound to the frame that
// started it, and that frame's RET is executed (exitImage). It returns
// ErrConsoleCallReturned when it did so. A process's debugger uses it for
// the image its EXIT or QUIT ends.
func (e *Engine) EndImage() error { return e.exitImage() }
