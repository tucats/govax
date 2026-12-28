package cpu

import (
	"errors"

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
//     unwinds the stack to the call frame the console built to start
//     the program (Engine.CallEntry), then returns from it, as if the
//     program's main routine had returned. The console sees
//     ErrConsoleCallReturned, the usual end of a RUN, and runs image
//     rundown.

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
// (instructionPC), so the routine's RET executes the XFC again. An
// image's call (call.Image) saves SentinelReturn instead, and a tail
// call (call.Tail) the next instruction's address (ServiceCall).
//
// A fault building the frame (an unreadable entry mask) is returned for
// Step to raise at the XFC.
func (e *Engine) callForService(call *ServiceCall) error {
	// CALLG's own steps (emulCall): remember SP, align it to a longword,
	// and build the frame. calls=false: RET won't pop the argument list,
	// which the caller owns.
	savedSP := e.cpu.GPR(registers.SP)
	e.cpu.SetGPR(registers.SP, savedSP&^3)

	returnPC, returnFP := e.instructionPC, e.cpu.GPR(registers.FP)

	switch {
	case call.Image:
		returnPC, returnFP = SentinelReturn, SentinelReturn
	case call.Tail:
		returnPC = e.cpu.GPR(registers.PC) // the XFC's operand is read: PC is past it
	}

	return e.buildCallFrame(call.ArgList, call.Routine, savedSP, returnPC, returnFP, false)
}

// ImageEnder is implemented by SystemServices that can end an image
// whose outermost call frame is gone.
//
// An image's call frames are on its own stack, which it may write as it
// likes: a program that stores through a pointer it never set, one that
// happens to hold an address in the stack, writes over its frames, the
// one its image was called on among them. VMS's $EXIT never looks at the
// stack: it runs the image down and the command interpreter goes on,
// whatever the image did to its own memory. So when exitImage finds no
// frame to return from, it asks EndImageWithoutFrame whether an image is
// running that whoever started it can end all the same: one whose
// starter keeps what it needs afterwards (the stack pointer, for one)
// and doesn't rely on the frame for it. True ends the image as its
// frame's RET would have (ErrConsoleCallReturned); false, or services
// that aren't an ImageEnder, leaves the machine to halt, as it does for
// a program nothing started as an image.
type ImageEnder interface {
	EndImageWithoutFrame() bool
}

// exitImage ends the running program: it follows the chain of call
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
	if fp, ok := e.imageFrame(); ok {
		e.cpu.SetGPR(registers.FP, fp)

		if err := emulRet(e, nil); errors.Is(err, ErrConsoleCallReturned) {
			return err
		}
	}

	if ender, ok := e.services.(ImageEnder); ok && ender.EndImageWithoutFrame() {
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
