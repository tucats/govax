package corevms

import (
	"fmt"

	"github.com/tucats/govax/internal/registers"
)

// Software conditions (docs/planning/PHASE-26 - more system services.md subtask
// 33): the machinery behind LIB$SIGNAL, LIB$STOP, LIB$ESTABLISH, and
// LIB$REVERT, whose routines are in internal/librtl
// (docs/planning/PHASE-34 - CREATE DIR.md, subtask 10) and reach this file
// through Signal and SetCallerHandler (export.go).
//
// # Signaling from software
//
// Hardware exceptions aren't the only conditions. A routine that finds
// an error can *signal* it, instead of (or as well as) returning an error
// status, by calling LIB$SIGNAL:
//
//	LIB$SIGNAL condition-value [,number-of-arguments] [,FAO-argument...]
//
// Its argument list becomes the signal array, with the PC and PSL of the
// call appended; then the condition goes through the same search a
// hardware exception does (condition.go): exception vectors, call-frame
// handlers, the catch-all. If a handler continues, LIB$SIGNAL returns to
// its caller, with R0 and R1 from the mechanism array. If none does and
// the condition isn't SEVERE, the catch-all prints its message and
// LIB$SIGNAL returns too; a SEVERE one ends the image.
//
// LIB$STOP is LIB$SIGNAL for errors the caller can't go on from: it
// forces the condition's severity to SEVERE, and it never returns. If a
// handler continues it the condition's own message is shown and the image
// exits with it as the status, as VMS 7.1 does (testdata/for83's part C,
// which never shows the manual's LIB$_ATTCONSTO); the only way on is
// $UNWIND.
//
// The search starts with LIB$SIGNAL's caller's frame, at depth 0: the
// LIB manual says "the call to LIB$SIGNAL or LIB$STOP is not included in
// the depth", so that a software condition looks just like a hardware
// one that happened in the caller.
//
// # How govax does it
//
// The routines are shims: a program's CALLS lands on a small stub
// (entry mask; MOVL #code, R0; XFC; RET) whose XFC runs the Go function
// registered for the code. LIB$SIGNAL's shim starts a dispatch the way
// DispatchException does, recording that continuing means "return from
// LIB$SIGNAL": resume at the stub's RET, which is where PC points while
// the shim runs, with the stub's FP and SP.
//
// A handler that continues sees LIB$SIGNAL return R0 and R1 as they were
// at the call, unless it changed them in the mechanism array. Their stubs
// (CallerR0Stub) push the caller's R0 before the code replaces it, so it is
// on top of the stack while the shim runs.
//
// LIB$ESTABLISH and LIB$REVERT set and clear the handler of the *calling*
// procedure's frame. The stub's own frame is LIB$ESTABLISH's; its saved
// FP (at 12(FP)) is the caller's frame.

// Offsets in a call frame (see buildCallFrame in internal/cpu): the
// condition handler, the saved PSW (the low word of the mask longword),
// the saved FP, and the saved PC (the return address).
const (
	frameHandler = 0
	frameMaskPSW = 4
	frameSavedAP = 8
	frameSavedFP = 12
	frameSavedPC = 16

	// frameSavedRegs is where a frame's saved registers begin.
	frameSavedRegs = 20
)

// xfcLength is the length of an XFC instruction with its selector byte,
// as the libraries' stubs write it (RTLSHIM.MAR's .BYTE ^XFC,selector).
const xfcLength = 2

// signal starts dispatching the condition described by argv, the
// argument list of a LIB$SIGNAL or LIB$STOP call, whose stub is running.
// It returns 0 for R0: the XFC handler stores that before execution goes
// on at SYS$SRCHANDLER, which leaves R0 to the handlers.
//
// The signal array is the argument list plus the PC the call returns to
// (the stub frame's saved PC) and the caller's PSL (the current PSL with
// the PSW the call saved in the frame). With no arguments the condition
// is LIB$_SIGNO_ARG. The mechanism array's R1 is the caller's, and its R0
// is r0: what the call returns if a handler continues the condition, for
// LIB$SIGNAL the caller's own R0 (Signal), and for a routine that signals
// its own failure its status.
//
// failure says the routine signals its own failure (SignalFailure), as
// VMS's routine's own instruction would fault. When its library's image
// reached it (Environment.inLibrary), the condition is raised in the
// library, as VMS raises it in its own library's code
// (docs/planning/PHASE-175 - RTL images.md, B.12): the signal array's PC
// is the stub's XFC, and a routine called with CALLS or CALLG has its
// stub's frame for the condition's, one below its caller's, so the
// caller's handler sees depth 1. A routine reached by JSB has no frame:
// the condition is its caller's frame's, at depth 0, the PC still the
// library's. LIB$SIGNAL's own condition, and a failure of a routine
// reached through govax's stubs in system space, are the caller's, as
// above.
func (env *Environment) signal(kind signalKind, argv []uint32, r0 uint32, failure bool) (uint32, error) {
	c := env.cpu
	name := "LIB$SIGNAL"

	if kind == kindStop {
		name = "LIB$STOP"
	}

	if len(argv) == 0 {
		argv = []uint32{libSigNoArg}
	}

	fp := c.GPR(registers.FP)
	resumeSP := c.GPR(registers.SP)

	callerFP, returnPC, maskPSW, err := env.callerState()
	if err != nil {
		// A routine entered without a call (a jump past its entry mask,
		// FP anything): the fault is the program's access violation.
		return 0, fmt.Errorf("rtl: %s can't read its call frame at %08X: %w", name, fp, err)
	}

	// A handler's SS$_CONTINUE resumes a routine reached by JSB with SP as
	// the JSB left it, so the stub's RSB returns (whatever the routine put
	// below it).
	if env.jsbCall {
		resumeSP = env.jsbSP
	}

	sig := append([]uint32(nil), argv...)
	if kind == kindStop {
		sig[0] = sig[0]&^7 | severitySevere
	}

	psl := c.PSL()&^0xFFFF | registers.PSL(maskPSW&0xFFFF)
	conditionSP := env.spAfterReturn(fp, maskPSW, resumeSP)

	inLibrary := failure && env.inLibrary
	if inLibrary {
		// The condition happened at the stub's XFC, two bytes before
		// the instruction PC points to (the stub's RET or RSB), with
		// the stack as it is there.
		returnPC, psl, conditionSP = c.GPR(registers.PC)-xfcLength, c.PSL(), c.GPR(registers.SP)
	}

	sig = append(sig, returnPC, uint32(psl))

	d := &conditionDispatch{
		kind:        kind,
		inLibrary:   inLibrary,
		resumeSP:    resumeSP,
		resumeFP:    fp,
		resumePC:    c.GPR(registers.PC),
		resumePSL:   c.PSL(),
		conditionSP: conditionSP,
	}

	if !env.startDispatch(d, sig, r0, c.GPR(registers.R1)) {
		// No stack left for the arrays: VMS's LIB$SIGNAL takes an access
		// violation building them, which there is no stack to report
		// either, and the image ends with that status (lastChanceExit;
		// the Internals book's 16.2.1.3).
		if env.noStackToReport(c.PSL()) {
			return 0, env.lastChanceExit([]uint32{ssAccVioCond})
		}

		return 0, fmt.Errorf("rtl: %s can't signal: no SYS$SRCHANDLER stub (the program needs .P1VECTOR), or the stack at %08X can't be written", name, c.GPR(registers.SP))
	}

	// Search from the caller's frame, not LIB$SIGNAL's own. A shim the
	// dispatcher called as a condition handler (a LIBRTL routine
	// established as one) has no caller of its own: its frame's saved PC is
	// SYS$SRCHANDLER's. Its search starts at that frame, so nextHandler
	// passes over the frames the earlier condition's search looked at, as
	// it does for a handler that calls LIB$SIGNAL. Starting at the frame
	// above would find the shim again, as the handler of the frame the
	// earlier condition happened in, and call it for its own condition
	// until the stack ran out.
	d.startFP, d.fp = callerFP, callerFP
	if !env.jsbCall && (inLibrary || returnPC == srchandlerAddr) {
		d.startFP, d.fp = fp, fp
	}

	if c.PSL().T() {
		return env.tracedSignal(d, sig)
	}

	if c.DebugEnabled(registers.DebugExceptions) {
		fmt.Fprintf(c.DebugWriter(), "DEBUG(EXCEPTION): %s, CONDITION=%08X  PC=%08X  SIGNAL=%08X\n", name, sig[0], returnPC, d.sig)
	}

	return 0, nil
}

// tracedSignal is LIB$SIGNAL or LIB$STOP called with PSL<T> set: from
// code that traces itself (CALLS leaves PSL<T> as it was). On VMS 7.1
// the program's handlers then get the traces of LIB$SIGNAL's code and of
// the condition search's, and are never called for the condition: the
// image ends with the condition's message (as $PUTMSG writes it) and the
// condition, marked STS$M_INHIB_MSG, as its status, and its exit
// handlers run (testdata/trace73's round 2, parts G and M). govax's
// LIB$SIGNAL is a shim, with no search code of its own to trace, so the
// image ends here, at the shim. T and TP are cleared first: the exit
// handlers run untraced. LIB$STOP's case is unconfirmed: the probe
// signals only with LIB$SIGNAL.
func (env *Environment) tracedSignal(d *conditionDispatch, sig []uint32) (uint32, error) {
	if sig[0]&stsInhibitMsg == 0 {
		env.putMessage(sig[0], env.signalMessage(sig))
	}

	psl := env.cpu.PSL()
	psl.SetT(false)
	psl.SetTP(false)
	env.cpu.SetPSL(psl)

	return env.exitForCondition(d, sig[0])
}

// callerState reads what the running shim's caller left: its frame
// pointer, the address the call returns to, and the longword holding the
// PSW the call saved (in its low word; the high word is the frame's entry
// mask). A routine reached by JSB has no frame: FP is its caller's, the
// return address is on top of the stack the JSB left, and the PSL is
// still its caller's.
func (env *Environment) callerState() (callerFP, returnPC, maskPSW uint32, err error) {
	c := env.cpu
	fp := c.GPR(registers.FP)

	if env.jsbCall {
		returnPC, err = env.mem.LoadLongword(c, env.jsbSP)

		return fp, returnPC, uint32(c.PSL()) & 0xFFFF, err
	}

	if callerFP, err = env.mem.LoadLongword(c, fp+frameSavedFP); err != nil {
		return 0, 0, 0, err
	}

	if returnPC, err = env.mem.LoadLongword(c, fp+frameSavedPC); err != nil {
		return 0, 0, 0, err
	}

	maskPSW, err = env.mem.LoadLongword(c, fp+frameMaskPSW)

	return callerFP, returnPC, maskPSW, err
}

// callerHandler returns the condition handler of the frame of the
// procedure that called the running shim.
func (env *Environment) callerHandler(name string) (uint32, error) {
	c := env.cpu

	callerFP, err := env.mem.LoadLongword(c, c.GPR(registers.FP)+frameSavedFP)
	if err != nil {
		return 0, fmt.Errorf("rtl: %s can't read its call frame: %w", name, err)
	}

	old, err := env.mem.LoadLongword(c, callerFP+frameHandler)
	if err != nil {
		return 0, fmt.Errorf("rtl: %s can't read its caller's frame at %08X: %w", name, callerFP, err)
	}

	return old, nil
}

// setCallerHandler stores handler in the frame of the procedure that
// called the running shim, returning the previous one.
func (env *Environment) setCallerHandler(name string, handler uint32) (uint32, error) {
	c := env.cpu

	old, err := env.callerHandler(name)
	if err != nil {
		return 0, err
	}

	callerFP, err := env.mem.LoadLongword(c, c.GPR(registers.FP)+frameSavedFP)
	if err != nil {
		return 0, fmt.Errorf("rtl: %s can't read its call frame: %w", name, err)
	}

	if err := env.mem.StoreLongword(c, callerFP+frameHandler, handler); err != nil {
		return 0, fmt.Errorf("rtl: %s can't write its caller's frame at %08X: %w", name, callerFP, err)
	}

	return old, nil
}

// condIDMask is STS$M_COND_ID, bits 3-27 of a condition value: the
// facility and message number, without the severity (bits 0-2) or the
// control bits (28-31), which a handler along the way may have changed.
const condIDMask = 0x0FFFFFF8
