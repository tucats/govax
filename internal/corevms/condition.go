package corevms

import (
	"errors"
	"fmt"
	"math/bits"

	"github.com/tucats/govax/internal/cpu"
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/vmsdef"
)

// Condition handling (docs/planning/PHASE-26 - more system services.md subtasks
// 31-34): how VMS reports an exception or a software error to the program's
// condition handlers.
//
// # Conditions and handlers
//
// When something goes wrong in a VMS program — the hardware detects an
// access violation, a divide by zero, a reserved operand; or software
// decides to report an error by calling LIB$SIGNAL — VMS *signals a
// condition*. A condition is described by a condition value (SS$_ACCVIO,
// SS$_INTDIV, or a program's own code: the same kind of value a service
// returns in R0) plus a few longwords of detail.
//
// A program can supply *condition handlers*: procedures VMS calls when a
// condition is signaled, which decide what to do about it. Most handlers
// are attached to a call frame. The first longword of every VAX call
// frame (at 0(FP)) is reserved for the address of a handler; CALLS and
// CALLG set it to 0, and a procedure that wants a handler stores its
// address there (MOVAB handler, (FP), or LIB$ESTABLISH). A handler then
// covers everything that happens while its procedure is active,
// including inside the procedures it calls.
//
// # The search
//
// VMS looks for a handler by walking the chain of call frames, starting
// with the frame of the procedure that was running when the condition
// happened and moving to its caller, its caller's caller, and so on
// (each frame's saved FP, at 12(FP), is its caller's frame). Each handler
// found is called with two arguments:
//
//	signal array:     n, condition value, detail..., PC, PSL
//	mechanism array:  4, frame, depth, R0, R1
//
// The signal array describes the condition: n counts the longwords after
// it, PC is where execution would continue, and PSL is the processor
// status at the time. The mechanism array describes the search: frame is
// the frame that established the handler being called, depth how many
// frames the search has moved up from where the condition happened (0
// for that frame itself), and R0/R1 the registers when it happened.
//
// The handler returns one of two answers in R0:
//
//   - SS$_RESIGNAL (or any value with the low bit clear): "not mine" —
//     the search goes on to the next frame.
//   - SS$_CONTINUE (or any value with the low bit set): "dealt with" —
//     the program continues where the condition happened, with R0 and R1
//     taken from the mechanism array, which the handler may have changed.
//
// A third answer is to unwind the stack with $UNWIND (unwind.go).
//
// An image linked with traceback (LINK's default) is called from a frame
// whose handler is the traceback handler (traceback.go): it takes every
// warning, error, and severe condition the program's own handlers pass
// on, writing its message, and resignals the rest.
//
// If every handler resignals, VMS's *catch-all* handler — established by
// the system in the program's outermost frame — prints the condition's
// message (%SYSTEM-F-ACCVIO, access violation, ...) and, if the
// condition's severity is SEVERE (F), ends the image through $EXIT;
// otherwise the program continues. The catch-all is a frame's handler,
// so it is found when the frames run out; the last-chance vector is
// searched only when the frames can't be read (Internals book, 4.5.2;
// testdata/tb70's S18 and V never call the program's last-chance
// handler).
//
// # An error in the search
//
// The search runs in the program's own mode, on the program's own
// stack, reading frames the program may have written over. The book's
// rule (4.3.2.3) is that the last chance handler "is also called in the
// event that any errors occur while searching the stack", and VMS 7.1
// shows what that covers (testdata/cond209):
//
//   - a frame that can't be read ends the walk, and the last chance
//     handler gets the condition being searched for (F1);
//   - a handler that can't be called (its address can't be read) is an
//     access violation in the search itself, and the last chance handler
//     gets that access violation, not the first condition. No frame is
//     searched for it, so the handlers further out never hear of either
//     condition (H1, H3, H4, H6);
//   - the same for a program that jumps to SYS$SRCHANDLER with nothing
//     being dispatched (S01, S02).
//
// In each case the catch-all's action follows: the message, the
// "improperly handled condition" dump, and the image's end, its exit
// handlers run. A handler that can be called and then faults is another
// matter: its fault is a condition raised in a handler, searched for in
// the usual way (pastSearchedFrames; H2, H5). searchFailure is the
// second and third cases.
//
// # How govax does it
//
// On VMS, the kernel's exception code copies the arrays onto the stack of
// the mode the condition happened in and "returns" to SYS$SRCHANDLER, a
// system service vector entry reached by a jump (it has no argument list
// of its own), which does the search in that mode. govax does the same:
//
//  1. Something starts a dispatch. For a hardware exception it's the
//     engine: kernel.asm's SCB points the exceptions programs can handle
//     (ACCVIO, reserved operand, arithmetic, ...) at console$handler, and
//     the engine hands those to DispatchException (below). For software
//     it's LIB$SIGNAL or LIB$STOP (signal.go). Either way the RTL pushes
//     the signal array, the mechanism array, and a two-argument list
//     pointing at them onto the current stack, records a
//     conditionDispatch, and sets PC to SYS$SRCHANDLER.
//  2. SYS$SRCHANDLER's XFC runs serviceSysSrchandler, which finds the next
//     handler and returns a *CallRequest for it. The engine calls the
//     handler with the XFC as its return address — the same mechanism
//     $EXIT uses for exit handlers.
//  3. The handler's RET lands on the XFC again, so the service runs again
//     and looks at the handler's answer: resignal means back to step 2
//     for the next handler; continue means restoring the registers and
//     resuming the program; no handlers left means the catch-all.
//
// A handler may itself cause a condition (or signal one); that starts a
// dispatch of its own, stacked on top of the first, which is why the
// dispatches in progress are a stack (Process.conditions), each
// identified by the stack pointer its handlers return with.
//
// Phase 20's console-side search (internal/machine/chf.go) remains as a
// fallback for an exception the RTL can't dispatch: one it has no
// condition value for, one taken on the interrupt stack, or one whose
// stack can't be written.

// signalKind is how a condition was signaled, which decides how the
// program continues after a handler says so.
type signalKind int

const (
	// kindException is a hardware exception: continuing resumes at the
	// signal array's PC with its PSL's condition codes, as REI would.
	kindException signalKind = iota

	// kindSignal is LIB$SIGNAL: continuing returns from LIB$SIGNAL.
	kindSignal

	// kindStop is LIB$STOP, which can't be continued: if a handler tries,
	// the image exits with the condition's message and status.
	kindStop
)

// searchStage is where a dispatch's search has got to.
type searchStage int

const (
	// stagePrimary and stageSecondary are the access mode's primary and
	// secondary exception vectors ($SETEXV), searched before the frames.
	stagePrimary searchStage = iota
	stageSecondary

	// stageFrames is the call-frame walk.
	stageFrames

	// stageLastChance is the last-chance exception vector, searched when
	// a frame can't be read: the stack is invalid.
	stageLastChance

	// stageCatchAll is the end: no handler continued, so the catch-all
	// handler's action applies.
	stageCatchAll
)

// Mechanism-array depths VMS reports for the three exception vectors
// (LIB$ manual, section 4.1.3.2).
const (
	depthPrimary    = -2
	depthSecondary  = -1
	depthLastChance = -3
)

// conditionDispatch is one condition being dispatched: the arrays on
// the stack, how far the search has got, and how to resume.
type conditionDispatch struct {
	kind signalKind

	// inLibrary says a run-time library routine carried out in Go raised
	// the condition inside its library's image (signal's inLibrary): the
	// signal array's PC is the library's, where the debugger stops.
	inLibrary bool

	// mode is the access mode the condition happened in, whose vectors
	// are searched.
	mode registers.AccessMode

	// sp is the stack pointer while the search runs: just below the
	// argument list, which is below the mechanism array, which is below
	// the signal array. A handler returns with SP here again, which is how
	// serviceSysSrchandler knows which dispatch it's continuing.
	sp uint32

	// sig, mech, and argList are the addresses of the signal array, the
	// mechanism array, and the handlers' two-argument list.
	sig, mech, argList uint32

	// sigCount is the signal array's first longword as the dispatcher
	// built it: the PC and PSL are its last two entries.
	sigCount uint32

	// stage and fp are the search's progress: fp is the next call frame
	// to look at, and depth its depth.
	stage searchStage
	fp    uint32
	depth int32

	// startFP is the frame the condition happened in, reported as the
	// mechanism array's frame for a vectored handler.
	startFP uint32

	// calling is true while a handler this dispatch called is running.
	calling bool

	// reported is true once the catch-all has written the condition's
	// message and offered the condition to the debugger (OnUnhandled), so
	// that running the catch-all again, after the debugger has let the
	// program continue, doesn't show the message twice.
	reported bool

	// stopped says LIB$SIG_TO_STOP was given this dispatch's signal array:
	// whatever its kind, it can't be continued now, as a LIB$STOP can't.
	stopped bool

	// debuggerHeld says a debugger stopped the program for the condition
	// (OnUnhandled said so), so a severe one continues when the program
	// goes on (catchAll).
	debuggerHeld bool

	// searchFailed says the condition is an error in the search for
	// another condition's handler (searchFailure): it went straight to
	// the last chance handler, whose answer is ignored.
	searchFailed bool

	// unwind is the $UNWIND a handler asked for, carried out when the
	// handler returns (unwind.go); nil if none.
	unwind *unwindRequest

	// resumeSP, resumeFP, and resumePC are where execution resumes when
	// a handler continues: for an exception, the stack as it was before
	// the arrays were pushed (the PC comes from the signal array); for
	// LIB$SIGNAL, the RET that ends LIB$SIGNAL's stub. resumePSL is the
	// PSL at the time, whose mode and IPL a continue keeps.
	resumeSP, resumeFP, resumePC uint32
	resumePSL                    registers.PSL

	// conditionSP is the program's SP as the condition leaves it, which
	// the "improperly handled condition" dump shows (excmsg.go): for an
	// exception, the SP when it happened; for LIB$SIGNAL and LIB$STOP,
	// the SP their caller has once the call returns.
	conditionSP uint32
}

// Status values the condition dispatcher uses.
var (
	ssAccVioCond = vmsdef.Symbols["SS$_ACCVIO"]
	ssResignal   = vmsdef.Symbols["SS$_RESIGNAL"]
	ssNoSignal   = vmsdef.Symbols["SS$_NOSIGNAL"]
)

// stsInhibitMsg is STS$M_INHIB_MSG, bit 28 of a condition value: "the
// message has already been shown". The catch-all sets it in the status
// it exits with, so whatever reports the image's exit status doesn't
// show the message a second time.
const stsInhibitMsg = 0x10000000

// severitySevere is a condition value's severity field (bits 0-2) for
// SEVERE (F) conditions, the ones the catch-all exits for.
const severitySevere = 4

// libSigNoArg is LIB$_SIGNO_ARG, the condition LIB$SIGNAL and LIB$STOP
// signal when they're called with no arguments.
var libSigNoArg = vmsdef.Symbols["LIB$_SIGNO_ARG"]

// consoleCallSentinel is the saved FP and PC of the call frame the
// console builds to start a program (cpu.SentinelReturn): the bottom of
// the program's call stack, where the frame search stops.
const consoleCallSentinel = 0xFFFFDEAF

// SCB offsets of the exceptions DispatchException turns into condition
// values (cpu.Exc*: the offset of each exception's vector in the system
// control block, which is how the engine identifies an exception).
const (
	scbPrivileged    = 0x10 // privileged or reserved instruction
	scbCustomer      = 0x14 // customer-reserved instruction
	scbReservedOp    = 0x18 // reserved operand
	scbReservedAddr  = 0x1C // reserved addressing mode
	scbAccessViol    = 0x20 // access control violation
	scbTranslationNV = 0x24 // translation not valid
	scbTracePending  = 0x28 // trace fault (PSL<TP>; cpu/trace.go)
	scbBreakpoint    = 0x2C // breakpoint fault (BPT)
	scbArithmetic    = 0x34 // arithmetic trap or fault
	scbChangeModeS   = 0x48 // CHMS, with no change mode handler (changemode.go)
	scbChangeModeU   = 0x4C // CHMU, the same
)

// changeModeConditions are the conditions of a CHMS and a CHMU no change
// mode handler took, whose one detail longword is the change mode code
// (the book's Table 4-2).
var changeModeConditions = map[uint32]uint32{
	scbChangeModeS: vmsdef.Symbols["SS$_CMODSUPR"],
	scbChangeModeU: vmsdef.Symbols["SS$_CMODUSER"],
}

// simpleExceptions are the exceptions whose condition value depends on
// nothing else, and which have no detail longwords.
var simpleExceptions = map[uint32]uint32{
	scbPrivileged:   vmsdef.Symbols["SS$_OPCDEC"],
	scbCustomer:     vmsdef.Symbols["SS$_OPCCUS"],
	scbReservedOp:   vmsdef.Symbols["SS$_ROPRAND"],
	scbReservedAddr: vmsdef.Symbols["SS$_RADRMOD"],

	// The trace fault is SS$_TBIT, "T-bit pending trap", with no
	// detail (Internals book, Table 4-2): a program tracing itself
	// takes it in a handler after each instruction. Its severity is F,
	// so unhandled it ends the image.
	scbTracePending: vmsdef.Symbols["SS$_TBIT"],

	// BPT's fault is SS$_BREAK, "break instruction trap" (Internals
	// book, Table 4-2), also severe: a program not run under a debugger
	// that executes one ends there unless a handler takes it.
	scbBreakpoint: vmsdef.Symbols["SS$_BREAK"],
}

// arithmeticConditions maps an arithmetic exception's type code (its one
// parameter, VAX Architecture Reference Manual table 5-2) to its
// condition value. Types 1-7 are traps, 8-10 the faults of the same
// names.
var arithmeticConditions = map[uint32]uint32{
	1:  vmsdef.Symbols["SS$_INTOVF"],
	2:  vmsdef.Symbols["SS$_INTDIV"],
	3:  vmsdef.Symbols["SS$_FLTOVF"],
	4:  vmsdef.Symbols["SS$_FLTDIV"],
	5:  vmsdef.Symbols["SS$_FLTUND"],
	6:  vmsdef.Symbols["SS$_DECOVF"],
	7:  vmsdef.Symbols["SS$_SUBRNG"],
	8:  vmsdef.Symbols["SS$_FLTOVF_F"],
	9:  vmsdef.Symbols["SS$_FLTDIV_F"],
	10: vmsdef.Symbols["SS$_FLTUND_F"],
}

// ssArtRes is SS$_ARTRES, "reserved arithmetic trap": an arithmetic
// exception with a type code the table doesn't have.
var ssArtRes = vmsdef.Symbols["SS$_ARTRES"]

// exceptionCondition returns the condition value and signal-array detail
// longwords for the hardware exception with SCB offset code and
// parameters params, as the engine pushes them (the first parameter
// deepest on the stack). ok is false for an exception that isn't
// signaled to handlers.
//
// An access violation's parameters are the virtual address and the
// reason mask; in the signal array (as in the exception frame, read from
// the top of the stack) the mask comes first. VMS turns a page fault on
// a page that can't be made valid into an access violation too, so a
// translation-not-valid exception becomes SS$_ACCVIO with its parameters.
func exceptionCondition(code uint32, params []uint32) (cond uint32, detail []uint32, ok bool) {
	if cond, ok := simpleExceptions[code]; ok {
		return cond, nil, true
	}

	switch code {
	case scbAccessViol, scbTranslationNV:
		va, mask := uint32(0), uint32(0)

		if len(params) > 0 {
			va = params[0]
		}

		if len(params) > 1 {
			mask = params[1]
		}

		return ssAccVioCond, []uint32{mask, va}, true

	case scbChangeModeS, scbChangeModeU:
		chm := uint32(0) // the instruction's change mode code
		if len(params) > 0 {
			chm = params[0]
		}

		return changeModeConditions[code], []uint32{chm}, true

	case scbArithmetic:
		if len(params) > 0 {
			if cond, ok := arithmeticConditions[params[0]]; ok {
				return cond, nil, true
			}
		}

		return ssArtRes, nil, true
	}

	return 0, nil, false
}

// srchandlerAddr is the SYS$SRCHANDLER P1-vector entry, where a dispatch
// begins: an XFC at the entry address itself (it's reached by a jump, so
// there's no entry mask before it).
var srchandlerAddr = p1VectorAddr("SYS$SRCHANDLER")

// p1VectorAddr returns the address of the P1-vector entry name, which
// must exist.
func p1VectorAddr(name string) uint32 {
	for _, e := range vmsdef.P1VectorTable {
		if e.Name == name {
			return e.Addr
		}
	}

	panic("rtl: " + name + " missing from the P1 vector table")
}

// DispatchException starts dispatching a hardware exception to the
// program's condition handlers (step 1 of this file's opening comment).
// code is the exception's SCB offset and params its parameters, as the
// engine has them; pc is the PC to report and resume at, and psl the PSL
// when it happened.
//
// It reports false, having changed nothing, for an exception it can't
// dispatch: one with no condition value, one on the interrupt stack (VMS
// treats those as fatal system errors, not conditions), a program without
// the SYS$SRCHANDLER stub (no .P1VECTOR), or a stack it can't write. The
// engine then falls back to the console's own report.
func (env *Environment) DispatchException(code uint32, params []uint32, pc uint32, psl registers.PSL) (bool, error) {
	cond, detail, ok := exceptionCondition(code, params)
	if !ok || psl.IS() {
		return false, nil
	}

	c := env.cpu
	d := &conditionDispatch{
		kind:        kindException,
		resumeSP:    c.GPR(registers.SP),
		resumeFP:    c.GPR(registers.FP),
		resumePSL:   psl,
		conditionSP: c.GPR(registers.SP),
	}

	sig := append(append([]uint32{cond}, detail...), pc, uint32(psl))

	// An exception at SYS$SRCHANDLER itself happened in the search for
	// another condition's handler: the call of a handler whose entry
	// mask can't be read. It isn't searched for (searchFailure).
	failed := pc == srchandlerAddr
	stage := env.searchFailureStage()

	if !env.startDispatch(d, sig, c.GPR(registers.R0), c.GPR(registers.R1)) {
		if env.noStackToReport(psl) {
			return false, env.lastChanceExit(sig)
		}

		return false, nil
	}

	if failed {
		d.searchFailed, d.stage = true, stage
	}

	// The handlers run untraced, as an exception's handler does when the
	// hardware delivers it (cpu.Engine.HandleFault): T and TP are cleared
	// in the live PSL, so a trace handler doesn't trace itself. The
	// signal array keeps the exception's PSL, and continuing brings T
	// back from it (continueCondition), TP from resumePSL.
	live := c.PSL()
	live.SetT(false)
	live.SetTP(false)
	c.SetPSL(live)

	if c.DebugEnabled(registers.DebugExceptions) {
		fmt.Fprintf(c.DebugWriter(), "DEBUG(EXCEPTION): DISPATCH, CONDITION=%08X  PC=%08X  SIGNAL=%08X\n", cond, pc, d.sig)
	}

	return true, nil
}

// noStackToReport reports whether an exception in mode psl's couldn't be
// reported because the user stack has no room for its arrays: a
// user-mode exception whose dispatch failed with SYS$SRCHANDLER in place,
// which only a stack that can't be written can cause. In created space
// (regions.go) that's the stack's expansion failing (the paging file
// quota, or the table area's room); with paging off, whose user stack
// is a fixed size, a program that has used all of it (a runaway
// recursion), or an SP the program set somewhere else. The book's
// 16.2.1.3: "If there is not enough user stack to report the exception,
// the normal condition handler search is bypassed and the exception is
// reported directly to the last chance handler," which by default ends
// the image.
func (env *Environment) noStackToReport(psl registers.PSL) bool {
	if psl.CurMod() != registers.User {
		return false
	}

	w, err := env.mem.LoadWord(env.cpu, srchandlerAddr)

	return err == nil && w == xfcP1VectorWord
}

// lastChanceExit is the last chance handler's default for an exception
// there's no user stack to report (noStackToReport): the image's end,
// with the condition from sig (the condition, its detail, PC, and PSL),
// marked STS$M_INHIB_MSG, as its status. No handler runs, exit handlers
// included: there's no stack to call them on (image rundown forgets the
// user-mode ones). Nor is the condition's message written: VMS 7.1's
// detached process ended so with nothing in its output
// (testdata/pg67's part Q; its final status SS$_ACCVIO). The engine
// ends the image (cpu.ErrImageExit), as for $EXIT.
func (env *Environment) lastChanceExit(sig []uint32) error {
	status := sig[0] | stsInhibitMsg
	env.Process.ExitStatus = status
	env.cpu.SetGPR(registers.R0, status)

	return cpu.ErrImageExit
}

// startDispatch lays out a dispatch's arrays on the current stack and
// sends execution to SYS$SRCHANDLER. sig is the signal array's contents
// after its count (the condition value, detail, PC, and PSL), and r0/r1
// the registers for the mechanism array. d's kind and resume fields are
// already set; the rest are filled in here.
//
// It reports false, having changed nothing, if the SYS$SRCHANDLER stub
// isn't there or the stack can't be written.
func (env *Environment) startDispatch(d *conditionDispatch, sig []uint32, r0, r1 uint32) bool {
	c := env.cpu

	if w, err := env.mem.LoadWord(c, srchandlerAddr); err != nil || w != xfcP1VectorWord {
		return false
	}

	// The layout, from the top of the stack (lowest address) up:
	//
	//	argList:  2, sig, mech
	//	mech:     4, frame, depth, R0, R1
	//	sig:      n, condition, detail..., PC, PSL
	sigBytes := uint32(4 * (len(sig) + 1))
	sp := c.GPR(registers.SP) &^ 3
	d.sig = sp - sigBytes
	d.mech = d.sig - 20
	d.argList = d.mech - 12
	d.sp = d.argList
	d.sigCount = uint32(len(sig))

	words := []uint32{2, d.sig, d.mech, 4, 0, 0, r0, r1, d.sigCount}
	words = append(words, sig...)

	for i, w := range words {
		if err := env.mem.StoreLongword(c, d.argList+uint32(4*i), w); err != nil {
			return false
		}
	}

	d.mode = c.PSL().CurMod()
	d.startFP = c.GPR(registers.FP)
	d.fp = d.startFP
	d.stage = stagePrimary

	env.Process.conditions = append(env.Process.conditions, d)

	c.SetGPR(registers.SP, d.sp)
	c.SetGPR(registers.PC, srchandlerAddr)

	if env.OnSignal != nil {
		env.OnSignal(env.unhandledCondition(d, sig[0]))
	}

	return true
}

// currentDispatch returns the innermost dispatch in progress if SP is
// where its handlers return to (so this is its SYS$SRCHANDLER step), or
// nil.
func (env *Environment) currentDispatch() *conditionDispatch {
	n := len(env.Process.conditions)
	if n == 0 {
		return nil
	}

	d := env.Process.conditions[n-1]
	if d.sp != env.cpu.GPR(registers.SP) {
		return nil
	}

	return d
}

// endDispatch removes the innermost dispatch, which is finishing.
func (env *Environment) endDispatch() {
	p := env.Process
	p.conditions = p.conditions[:len(p.conditions)-1]
}

// serviceSysSrchandler is SYS$SRCHANDLER, the condition dispatcher's
// search (steps 2 and 3 of this file's opening comment). It isn't called
// with an argument list: execution jumps to it, with SP at the dispatch's
// arrays, and each handler returns to it.
//
// If a handler has just returned, its answer is acted on first; then the
// next handler is called, or, when there are none left, the catch-all
// acts.
func serviceSysSrchandler(env *Environment, _ []uint32) (uint32, error) {
	d := env.currentDispatch()
	if d == nil {
		d = env.adoptDispatch()
	}

	if d == nil {
		return env.searchFailure()
	}

	if d.calling {
		d.calling = false

		// A handler that called $UNWIND has its answer ignored: the
		// unwind happens instead (unwind.go).
		if d.unwind != nil {
			return env.continueUnwind(d)
		}

		// The last chance handler's answer for an error in the search
		// is ignored too (the book's 4.3.2.3: "its status is ignored"):
		// there is nowhere to continue.
		if env.cpu.GPR(registers.R0)&1 != 0 && !d.searchFailed {
			return env.continueCondition(d)
		}
	}

	return env.nextHandler(d)
}

// searchFailure is SYS$SRCHANDLER reached with no condition being
// dispatched at the stack pointer: a program that jumped there, or one
// whose handler came back with the stack pointer somewhere else. VMS's
// search reads its argument list and arrays from whatever the stack
// holds and takes an access violation doing it, which goes to the last
// chance handler as any error in the search does (this file's opening
// comment; testdata/cond209's S01 and S02). govax signals the same
// condition: SS$_ACCVIO, a read, at SYS$SRCHANDLER.
//
// The address VMS reports is whatever its search read from the stack;
// it was 0 both times the probe asked, with the stack as an image's
// start leaves it and with zeros on it, and govax's is always 0.
func (env *Environment) searchFailure() (uint32, error) {
	c := env.cpu
	psl := c.PSL()
	d := &conditionDispatch{
		kind:        kindException,
		resumeSP:    c.GPR(registers.SP),
		resumeFP:    c.GPR(registers.FP),
		resumePSL:   psl,
		conditionSP: c.GPR(registers.SP),
	}

	sig := []uint32{ssAccVioCond, 0, 0, srchandlerAddr, uint32(psl)}
	stage := env.searchFailureStage()

	if !env.startDispatch(d, sig, c.GPR(registers.R0), c.GPR(registers.R1)) {
		// No stack to report it on: the image ends with the condition
		// as its status and nothing said (lastChanceExit).
		return 0, env.lastChanceExit(sig)
	}

	d.searchFailed, d.stage = true, stage

	return env.nextHandler(d)
}

// unusableSignal is the catch-all finding d's signal array with a count
// that can't be a signal array's: fewer than three longwords (a
// condition, a PC, and a PSL at the least) or more than maxSignalCount.
// Only a handler can have made it so. The catch-all has no condition to
// report, nor a status to end the image with, so d is dropped and the
// case is an error in the search (searchFailure). What VMS's catch-all
// does with such an array is unconfirmed.
func (env *Environment) unusableSignal(d *conditionDispatch) (uint32, error) {
	// The new dispatch is laid out below d's arrays, where the stack
	// pointer is, and d would never be found by it again.
	if env.currentDispatch() == d {
		env.endDispatch()
	}

	return env.searchFailure()
}

// searchFailureStage returns where the dispatch of an error in the
// search starts: at the last chance vector's handler, or, if that is the
// handler whose call just failed (the innermost dispatch was calling
// it), past it, so that a last chance handler that can't be called isn't
// called again for each failure to call it.
func (env *Environment) searchFailureStage() searchStage {
	if n := len(env.Process.conditions); n > 0 {
		if prev := env.Process.conditions[n-1]; prev.calling && prev.stage == stageCatchAll {
			return stageCatchAll
		}
	}

	return stageLastChance
}

// adoptDispatch takes up a condition that code of the program's own laid
// out and jumped to SYS$SRCHANDLER with, as VMS's LIB$SIGNAL and LIB$STOP
// do: they remove their call frame, build the signal and mechanism arrays
// and the argument list naming them on their caller's stack, and use the
// executive's search (VAX/VMS Internals and Data Structures, 4.2.2.2 and
// Figure 4-3), which is how VMS's own LIBRTL.EXE signals on govax
// (docs/planning/PHASE-113 - Fortran errata.md, subtask 10). The stack is
// read as startDispatch lays it out, from SP up: the argument list (2, sig,
// mech), the mechanism array (4, frame, depth, R0, R1), and the signal
// array (n, condition, detail..., PC, PSL), but for a gap of up to
// maxArrayGap bytes between the arrays: VMS 7.1's LIB$SIGNAL leaves a
// longword there (its value 2 in the case seen), whose meaning no source
// gives. It returns nil, starting nothing, if the stack doesn't hold them
// so. The mechanism array's depth and frame are the search's to fill in.
//
// The search starts at the current frame, the signaling routine's caller's,
// at depth 0, as for an exception, and a continue resumes as an exception's
// does: at the signal array's PC and PSL, with SP just past the signal
// array and R0 and R1 from the mechanism array.
func (env *Environment) adoptDispatch() *conditionDispatch {
	const maxArrayGap = 16

	c := env.cpu
	sp := c.GPR(registers.SP)

	load := func(addr uint32) (uint32, bool) {
		w, err := env.mem.LoadLongword(c, addr)

		return w, err == nil
	}

	count, ok1 := load(sp)
	sig, ok2 := load(sp + 4)
	mech, ok3 := load(sp + 8)
	mechCount, ok4 := load(mech)
	n, ok5 := load(sig)

	if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 || count != 2 || mech != sp+12 || mechCount != 4 ||
		sig < mech+20 || sig > mech+20+maxArrayGap || sig&3 != 0 || n < 3 || n > 256 {
		return nil
	}

	psl, ok := load(sig + 4*n)
	if !ok {
		return nil
	}

	d := &conditionDispatch{
		kind:        kindException,
		mode:        c.PSL().CurMod(),
		sp:          sp,
		sig:         sig,
		mech:        mech,
		argList:     sp,
		sigCount:    n,
		stage:       stagePrimary,
		startFP:     c.GPR(registers.FP),
		fp:          c.GPR(registers.FP),
		resumeSP:    sig + 4*(n+1),
		resumeFP:    c.GPR(registers.FP),
		resumePSL:   c.PSL()&^0xFF | registers.PSL(psl&0xFF),
		conditionSP: sig + 4*(n+1),
	}

	env.Process.conditions = append(env.Process.conditions, d)

	if c.DebugEnabled(registers.DebugExceptions) {
		cond, _ := load(sig + 4)
		pc, _ := load(sig + 4*(n-1))
		fmt.Fprintf(c.DebugWriter(), "DEBUG(EXCEPTION): SYS$SRCHANDLER, CONDITION=%08X  PC=%08X  SIGNAL=%08X\n", cond, pc, sig)
	}

	return d
}

// nextHandler moves d's search on to the next handler and calls it, or,
// when there are none, applies the catch-all.
func (env *Environment) nextHandler(d *conditionDispatch) (uint32, error) {
	// passed counts the frames this call has looked at and found no
	// handler in (searchSlice).
	passed := 0

	for {
		switch d.stage {
		case stagePrimary:
			d.stage = stageSecondary

			if h := env.Process.exceptionVectors[d.mode][vectorPrimary]; h != 0 {
				return env.callConditionHandler(d, h, d.startFP, depthPrimary)
			}

		case stageSecondary:
			d.stage = stageFrames

			if h := env.Process.exceptionVectors[d.mode][vectorSecondary]; h != 0 {
				return env.callConditionHandler(d, h, d.startFP, depthSecondary)
			}

		case stageFrames:
			// The bottom of the stack: the catch-all is the outermost
			// frame's handler.
			frame, depth := d.fp, d.depth
			if frame == 0 || frame == consoleCallSentinel || d.leftStack(frame) {
				d.stage = stageCatchAll

				continue
			}

			// A frame that can't be read ends the walk: VMS calls the
			// last-chance handler when "the stack is invalid".
			handler, err1 := env.mem.LoadLongword(env.cpu, frame)
			caller, err2 := env.mem.LoadLongword(env.cpu, frame+12)
			savedPC, err3 := env.mem.LoadLongword(env.cpu, frame+16)

			if err1 != nil || err2 != nil || err3 != nil {
				d.stage = stageLastChance

				continue
			}

			// A condition handler's own frame (the dispatcher called it,
			// so its saved PC is SYS$SRCHANDLER's) is searched, but the
			// frames above it aren't: the earlier condition's search
			// has looked at them already.
			if savedPC == srchandlerAddr {
				if next, ok := env.pastSearchedFrames(frame); ok {
					caller = next
				}
			}

			d.fp, d.depth = caller, depth+1

			if handler != 0 {
				return env.callConditionHandler(d, handler, frame, depth)
			}

			// The search takes its turns like anything else the
			// process does (searchSlice): it goes on from d.fp when
			// SYS$SRCHANDLER's XFC runs again.
			if passed++; passed >= searchSlice {
				return 0, env.Again()
			}

		case stageLastChance:
			d.stage = stageCatchAll

			if h := env.Process.exceptionVectors[d.mode][vectorLastChance]; h != 0 {
				return env.callConditionHandler(d, h, d.startFP, depthLastChance)
			}

		default:
			return env.catchAll(d)
		}
	}
}

// searchSlice is the number of call frames with no handler that the
// search passes in one execution of SYS$SRCHANDLER's XFC, after which it
// goes on in the next (Again).
//
// The frames are the program's memory, and the chain of saved FPs is
// whatever the program left there: a frame whose saved FP is its own
// address, or two that name each other, is a chain with no end. VMS's
// search ends only at a saved FP of 0 (the Internals book's 4.3.2), so
// on VMS such a process searches forever, a compute-bound process like
// any other, which the scheduler preempts and its user stops with Ctrl/Y.
// govax's search is Go, run within one instruction of the process, and a
// search that never came back would stop every process in the system for
// one program's damage to its own stack. So it comes back: the search's
// place is in the dispatch (fp and depth), and each slice is one
// instruction of the process, counted in its quantum. Between slices the
// scheduler may run another process, and an AST (Ctrl/Y's among them) is
// delivered.
//
// A slice is small enough to cost about what a slow instruction costs,
// so the system looks at its terminals as often as it does while any
// program computes; a program deep in recursion that faults pays a few
// hundred instructions for the search.
const searchSlice = 128

// leftStack reports whether frame is past the end of the stack d's
// condition is searched on: a condition raised in an inner mode, on that
// mode's stack in S0, is searched for in its own frames only, and a
// saved FP leading out of S0, to the user stack (as the frame of a
// routine $CMKRNL or $CMEXEC called leads, to its caller's), ends the
// search as a saved FP of 0 does. So a user-mode handler is never called
// in kernel mode for a kernel-mode condition, nor does its unwind take
// the kernel stack's frames away from under it (testdata/priv94's
// rehearsal found the kernel stack left 4 bytes off). The Internals
// book's search (4.3.2) is of "the stack of the access mode" the
// condition is reported to; where VMS ends it is unconfirmed.
//
// Supervisor mode's stack is in P1, between the user stack's high end
// and SupervisorStackTop (regions.go), and its rule is stricter: a frame
// anywhere else is not searched, whatever FP the condition began with.
// A command interpreter's AST routine has the interrupted image's frame
// as its saved FP, and its change mode handler, which a trap enters,
// runs with the image's own FP. A fault in either would otherwise call
// the image's condition handlers in supervisor mode
// (docs/planning/PHASE-210 - DCL in supervisor mode.md, Decision 10).
func (d *conditionDispatch) leftStack(frame uint32) bool {
	if d.mode == registers.Supervisor {
		return frame < UserStackTop || frame >= SupervisorStackTop
	}

	return d.mode < registers.User && d.startFP >= s0Base && frame < s0Base
}

// pastSearchedFrames returns the frame a search goes on to after
// frame, the call frame of a condition handler the dispatcher called,
// for a condition raised while that handler (or a procedure it called)
// was running: "multiply active signals" (Internals book, 4.3.3). The
// frames from the one the earlier condition happened in up to the one
// that established the handler were searched for the earlier condition,
// so they are passed over, and the search goes on with the
// establisher's caller. Without the skip a handler that signals would
// be called again for its own condition, and one that faults would be
// called for its fault until the stack ran out.
//
// The establisher is the earlier condition's mechanism array's frame.
// That array is found from the handler's frame as the book finds it: the
// SP before the handler's call, which the frame's register save mask and
// stack alignment give, is the handler's argument list (handlerArgList),
// whose second longword is the mechanism array's address. ok is false if
// any of it can't be read.
func (env *Environment) pastSearchedFrames(frame uint32) (next uint32, ok bool) {
	establisher, ok := env.handlerEstablisher(frame)
	if !ok {
		return 0, false
	}

	next, err := env.mem.LoadLongword(env.cpu, establisher+12)
	if err != nil {
		return 0, false
	}

	return next, true
}

// handlerEstablisher returns the frame that established the condition
// handler whose call frame is frame: its mechanism array's, found from the
// handler's argument list as pastSearchedFrames finds it. ok is false if
// any of it can't be read.
func (env *Environment) handlerEstablisher(frame uint32) (establisher uint32, ok bool) {
	c := env.cpu

	argList, ok := env.handlerArgList(frame)
	if !ok {
		return 0, false
	}

	mech, err1 := env.mem.LoadLongword(c, argList+8)
	establisher, err2 := env.mem.LoadLongword(c, mech+4)

	if errors.Join(err1, err2) != nil {
		return 0, false
	}

	return establisher, true
}

// handlerArgList returns the address of the argument list frame's
// procedure was called with by CALLG: the SP before the call, just above
// the frame's five longwords, the registers its entry mask saved, and the
// bytes the call's longword alignment dropped. ok is false if the frame
// can't be read.
func (env *Environment) handlerArgList(frame uint32) (argList uint32, ok bool) {
	maskPSW, err := env.mem.LoadLongword(env.cpu, frame+frameMaskPSW)
	if err != nil {
		return 0, false
	}

	// Bits 16-27 are the entry mask's registers, saved after the frame's
	// five longwords; bits 30-31 the bytes CALLG's longword alignment
	// dropped.
	saved := uint32(bits.OnesCount32(maskPSW >> 16 & 0xFFF))

	return frame + frameSavedRegs + 4*saved + maskPSW>>30, true
}

// callConditionHandler calls handler for d with the mechanism array's
// frame and depth set to frame and depth.
func (env *Environment) callConditionHandler(d *conditionDispatch, handler, frame uint32, depth int32) (uint32, error) {
	c := env.cpu

	// A mechanism array that can't be written any more (a handler took
	// its page away) is an access violation in the search, as VMS's
	// would be: the error carries the fault, which the engine raises at
	// SYS$SRCHANDLER (searchFailure's kind).
	if err := errors.Join(env.mem.StoreLongword(c, d.mech+4, frame),
		env.mem.StoreLongword(c, d.mech+8, uint32(depth))); err != nil {
		return 0, fmt.Errorf("rtl: can't update the mechanism array at %08X: %w", d.mech, err)
	}

	d.calling = true

	if c.DebugEnabled(registers.DebugExceptions) {
		fmt.Fprintf(c.DebugWriter(), "DEBUG(EXCEPTION): condition handler %08X, frame %08X, depth %d\n", handler, frame, depth)
	}

	return 0, &CallRequest{Routine: handler, ArgList: d.argList}
}

// maxSignalCount is the most longwords a signal array is read as having
// after its count: more than LIB$SIGNAL's 253 arguments with their PC and
// PSL make.
const maxSignalCount = 256

// sigWords reads d's signal array: the longwords after its count. The
// count is the program's to change, as the whole array is, so one past
// maxSignalCount, which no dispatch builds, reads as no words at all
// (and no error); its callers take fewer than three for an array they
// can't use.
func (env *Environment) sigWords(d *conditionDispatch) ([]uint32, error) {
	n, err := env.mem.LoadLongword(env.cpu, d.sig)
	if err != nil {
		return nil, err
	}

	if n > maxSignalCount {
		return nil, nil
	}

	words := make([]uint32, n)
	for i := range words {
		if words[i], err = env.mem.LoadLongword(env.cpu, d.sig+uint32(4*(i+1))); err != nil {
			return nil, err
		}
	}

	return words, nil
}

// continueCondition ends d with execution continuing where the condition
// happened (a handler returned SS$_CONTINUE, or the catch-all decided the
// condition wasn't severe). R0 and R1 come from the mechanism array; the
// returned value is R0, which the XFC handler stores.
//
// For an exception, PC is the signal array's PC — a handler may have
// changed it, to skip the faulting instruction say — and the PSL's
// condition codes, T, and trap enables (its low byte) and TP come from
// the signal array's PSL; its mode, IPL, and the rest stay as they were,
// as REI would insist. TP is the signal array's as VMS 7.1's is: a
// handler that sets it gets a trace before the instruction it continues
// at, and it is already set there for a trap taken while tracing, clear
// for a fault (testdata/trace73, parts I, B, and K). For LIB$SIGNAL,
// execution returns from LIB$SIGNAL. A LIB$STOP can't be continued: the
// image exits instead.
func (env *Environment) continueCondition(d *conditionDispatch) (uint32, error) {
	c := env.cpu

	if d.stops() {
		return env.attemptToContinueFromStop(d)
	}

	r0, err1 := env.mem.LoadLongword(c, d.mech+12)
	r1, err2 := env.mem.LoadLongword(c, d.mech+16)
	pcAdr := d.sig + 4*(d.sigCount-1)
	pc, err3 := env.mem.LoadLongword(c, pcAdr)
	psl, err4 := env.mem.LoadLongword(c, pcAdr+4)

	if err := errors.Join(err1, err2, err3, err4); err != nil {
		return 0, fmt.Errorf("rtl: can't read the condition's arrays at %08X: %w", d.sig, err)
	}

	env.endDispatch()
	c.SetGPR(registers.R1, r1)
	c.SetGPR(registers.SP, d.resumeSP)
	c.SetGPR(registers.FP, d.resumeFP)

	switch d.kind {
	case kindException:
		c.SetGPR(registers.PC, pc)
		const kept = 0xFF | 1<<30 // the low byte, and TP

		c.SetPSL(d.resumePSL&^kept | registers.PSL(psl&kept))

	default:
		c.SetGPR(registers.PC, d.resumePC)
	}

	return r0, nil
}

// catchAll is what happens when no handler continued (the search's
// stageCatchAll): VMS's catch-all handler. It writes the condition's
// message where $PUTMSG would (msgout.go; unless STS$M_INHIB_MSG says
// not to), and for an exception's condition that ends the image the
// "improperly handled condition" dump (excmsg.go), then either continues the program (a
// condition that isn't SEVERE, signaled by LIB$SIGNAL or the hardware)
// or ends the image through $EXIT with the condition value as the status
// (a SEVERE one, or any LIB$STOP), marked STS$M_INHIB_MSG because the
// message has been shown.
//
// The message is formatted from the signal array the handlers leave
// (signalMessage).
func (env *Environment) catchAll(d *conditionDispatch) (uint32, error) {
	words, err := env.sigWords(d)
	if err != nil {
		// The fault is raised at SYS$SRCHANDLER: an error in the search.
		return 0, fmt.Errorf("rtl: can't read the condition's signal array at %08X: %w", d.sig, err)
	}

	if len(words) < 3 {
		return env.unusableSignal(d)
	}

	cond := words[0]
	exiting := d.stops() || cond&7 == severitySevere

	// An exception's condition that ends the image gets EXE$EXCMSG's
	// dump after its message.
	var dump func() []string
	if exiting && exceptionConditions[cond&condIDMask] {
		dump = func() []string { return env.improperlyHandledDump(d, words) }
	}

	if env.reportCondition(d, words, dump) {
		return 0, ErrWait
	}

	// A severe condition the debugger stopped for goes on when the user
	// lets the program go on, as under VMS 7.1's debugger, which says
	// %DEBUG-I-CONFROMEXC (testdata/trace73's TRUNH). A LIB$STOP still
	// ends the image (unconfirmed).
	if exiting && d.debuggerHeld && !d.stops() {
		return env.continueCondition(d)
	}

	if exiting {
		return env.exitForCondition(d, cond)
	}

	return env.continueCondition(d)
}

// reportCondition offers d's condition, whose signal array words holds
// (sigWords), to a debugger, which shows its message, or else writes the
// message itself, once for d: the catch-all's first step, and the traceback handler's.
// A condition marked STS$M_INHIB_MSG has no message (testdata/tb70's
// S5). It reports true if the debugger wants to look at the program
// first (the VMS debugger's "break on unhandled exception"): the caller
// is then to wait (ErrWait), so its XFC runs again on the next
// instruction, finds the message already shown, and carries on with
// its action, and letting the program continue is just running it.
//
// The message goes where $PUTMSG writes it (msgout.go). after, if not
// nil, returns what follows it when no debugger takes the condition, a
// dump, written to the same place. Under the VMS
// debugger an unhandled condition gets its message and the debugger's
// break, and never a dump, even when the program goes on
// (testdata/dbgcmd's except.dlg).
func (env *Environment) reportCondition(d *conditionDispatch, words []uint32, after func() []string) bool {
	if d.reported {
		return false
	}

	d.reported = true

	inhibited := words[0]&stsInhibitMsg != 0

	// A debugger that takes the condition shows its message itself, so
	// that it is part of the debugger's output, and its log, as VMS's is
	// (testdata/trace73's TRUNH).
	if env.OnUnhandled != nil {
		u := env.unhandledCondition(d, words[0])
		if inhibited {
			u.Message = nil
		}

		if env.OnUnhandled(u) {
			d.debuggerHeld = true

			return true
		}
	}

	if !inhibited {
		env.putMessage(words[0], env.signalMessage(words))
	}

	if after != nil {
		env.putMessage(words[0], after())
	}

	return false
}

// signalMessage formats the message of a condition whose signal array
// words holds (sigWords: the condition, its detail, then PC and PSL), as
// VMS's catch-all does: the PC and PSL are left off the vector but are
// the last message's trailing $FAO parameters (see formatMessageVector),
// which is where the system exception messages take theirs from. The
// fields are those of the process's message mask, as they are for any
// $PUTMSG that gives no flags: after SET MESSAGE/NOFACILITY, VMS 7.1
// showed a signal as "%W-THREE, the third message" (testdata/msg214b's
// Q01).
func (env *Environment) signalMessage(words []uint32) []string {
	body, tail := words[:len(words)-2], words[len(words)-2:]

	return env.formatMessageVector(body, tail, nil, env.MessageMask(), "")
}

// UnhandledCondition describes a condition no handler continued, as the
// catch-all is about to act on it. It is what a debugger is told
// (Environment.OnUnhandled).
type UnhandledCondition struct {
	// Condition is the condition value (SS$_ACCVIO, or a program's own).
	Condition uint32

	// PC is where the program was when the condition happened: for a
	// hardware exception, the instruction that raised it; for LIB$SIGNAL
	// or LIB$STOP, the instruction after the CALLS that signaled it.
	PC uint32

	// Preceding is true when PC is the instruction *after* the one that
	// signaled the condition (a LIB$SIGNAL or LIB$STOP call), which the
	// VMS debugger words as "preceding".
	Preceding bool

	// Stop is true for LIB$STOP, which can't be continued.
	Stop bool

	// Message is the condition's message, formatted from its signal array
	// as the catch-all formats it (signalMessage): a line for each
	// message, the system exception messages' $FAO parameters filled in
	// ("T-bit pending trap at PC=00000205, PSL=03C00010"). Empty when the
	// signal array can't be read.
	Message []string
}

// unhandledCondition builds d's UnhandledCondition. A hardware exception's
// PC is in the signal array; a software signal's is the return address in
// the call frame of the LIB$SIGNAL or LIB$STOP stub, which resumeFP is.
func (env *Environment) unhandledCondition(d *conditionDispatch, cond uint32) UnhandledCondition {
	u := UnhandledCondition{Condition: cond, Stop: d.stops()}

	if words, err := env.sigWords(d); err == nil && len(words) >= 3 {
		u.Message = env.signalMessage(words)
	}

	if d.kind == kindException {
		u.PC, _ = env.mem.LoadLongword(env.cpu, d.sig+4*(d.sigCount-1))

		return u
	}

	// A library routine's own failure, raised in its library, happened
	// at the signal array's PC, in the library. One a VAX instruction
	// would raise (SS$_ACCVIO) stands for the library's instruction
	// faulting there, which VMS's debugger words "at" (testdata/rtl175's
	// D01: "break on exception at SHARE$LIBRTL+11EDE"); any other is the
	// library signaling it, "preceding".
	if d.inLibrary {
		u.PC, _ = env.mem.LoadLongword(env.cpu, d.sig+4*(d.sigCount-1))
		u.Preceding = !exceptionConditions[cond&condIDMask]

		return u
	}

	u.PC, _ = env.mem.LoadLongword(env.cpu, d.resumeFP+16)
	u.Preceding = true

	return u
}

// stops reports whether d's condition can't be continued: a LIB$STOP, or
// one LIB$SIG_TO_STOP was given.
func (d *conditionDispatch) stops() bool {
	return d.kind == kindStop || d.stopped
}

// attemptToContinueFromStop is a handler continuing a LIB$STOP. On VMS 7.1
// the image ends with the condition's message, as its handlers left it,
// and its status, with no traceback and no other handler called
// (testdata/for83's part C, cases 15, 18, and 19; part B's case 1).
func (env *Environment) attemptToContinueFromStop(d *conditionDispatch) (uint32, error) {
	words, err := env.sigWords(d)
	if err != nil {
		return 0, fmt.Errorf("rtl: can't read the condition's signal array at %08X: %w", d.sig, err)
	}

	if len(words) < 3 {
		return env.unusableSignal(d)
	}

	if words[0]&stsInhibitMsg == 0 {
		env.putMessage(words[0], env.signalMessage(words))
	}

	return env.exitForCondition(d, words[0])
}

// exitForCondition ends d by ending the image: it calls the SYS$EXIT
// entry, as a program would, with cond (marked STS$M_INHIB_MSG) as the
// status, so exit handlers run as for any $EXIT. $EXIT's argument list
// goes on the stack below the dispatch's, if the stack has room for it.
func (env *Environment) exitForCondition(d *conditionDispatch, cond uint32) (uint32, error) {
	c := env.cpu
	argList := d.sp - 8

	// No room on the stack for the call: the image ends with the same
	// status and no exit handler run, as it does when there is no stack
	// to report a condition on (lastChanceExit). The message has been
	// shown.
	if env.mem.StoreLongword(c, argList, 1) != nil ||
		env.mem.StoreLongword(c, argList+4, cond|stsInhibitMsg) != nil {
		return 0, env.lastChanceExit([]uint32{cond})
	}

	env.endDispatch()
	c.SetGPR(registers.SP, argList)

	return 0, &CallRequest{Routine: exitEntryAddr, ArgList: argList}
}

// serviceSysSetexv is SYS$SETEXV (docs/planning/PHASE-26 - more system
// services.md subtask 32):
//
//	SYS$SETEXV [vector] ,[address] ,[acmode] ,[prvhnd]
//
// Each access mode has three *exception vectors*, condition handlers
// that don't belong to any call frame: the primary vector, searched
// first; the secondary, searched next; and the last-chance vector,
// searched after every call frame's handler has resignaled. Debuggers and
// performance monitors use them to see conditions before (or after) the
// program's own handlers do.
//
// $SETEXV sets vector (0 primary, 1 secondary, 2 last chance; 0 by
// default) of access mode acmode to the handler at address, or clears it
// if address is 0 or omitted, storing the handler it replaces at prvhnd
// if prvhnd isn't 0. acmode is maximized with the caller's mode: a
// program can't change a more privileged mode's vectors.
//
// It returns SS$_NORMAL, SS$_ACCVIO if prvhnd can't be written (nothing
// is changed), or SS$_BADPARAM for a vector number other than 0-2.
func serviceSysSetexv(env *Environment, argv []uint32) (uint32, error) {
	vector, address, prvhnd := optArg(argv, 0), optArg(argv, 1), optArg(argv, 3)
	mode := max(registers.AccessMode(optArg(argv, 2)&3), env.callerMode())

	if vector > vectorLastChance {
		return ssBadParam, nil
	}

	slot := &env.Process.exceptionVectors[mode][vector]

	if prvhnd != 0 {
		if err := env.mem.StoreLongword(env.cpu, prvhnd, *slot); err != nil {
			return ssAccVio, nil
		}
	}

	*slot = address

	return ssNormal, nil
}

// cancelConditions is image rundown's condition step: dispatches the
// image never finished (it exited from a handler) are forgotten, and, as
// the manual says, the user-mode exception vectors are cleared.
func (env *Environment) cancelConditions() {
	env.Process.conditions = nil
	env.Process.exceptionVectors[registers.User] = [3]uint32{}
}

func registerConditionServices(t *ServiceTable) {
	t.RegisterNoArgs("SYS$SRCHANDLER", serviceSysSrchandler)
	t.Register("SYS$SETEXV", serviceSysSetexv)
	t.Register("SYS$UNWIND", serviceSysUnwind)
}
