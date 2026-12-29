package cpu

import (
	"errors"
	"fmt"

	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/vmserrors"
)

// stackNames matches interrupt.c:216's stackname[] -- the mode-stack names
// handle_fault's own DBG_EXCEPTIONS trace reports.
var stackNames = [4]string{"KSP", "ESP", "SSP", "USP"}

// ErrNoExceptionHandler is returned by Engine.HandleFault when the SCB
// vector for the faulting exception is 0xFFFFFFFF -- kernel.asm's own
// "console$handler" convention (not a VAX architectural value) for "no
// vector installed, let the console handle it": run the VMS Condition
// Handling Facility frame search and, failing that, format+report the
// exception natively and halt, matching interrupt.c's own handle_fault
// calling format_exception() in that case. HandleFault always wraps this in
// a *ConsoleHandlerFault (see below) rather than returning the bare
// sentinel, so errors.Is(err, ErrNoExceptionHandler) still matches (via
// ConsoleHandlerFault.Unwrap) while a caller that wants to actually run
// that search (internal/console, the only place with the "invoke a nested
// call and run it to completion" primitive that requires -- see
// docs/planning/PHASE-20 - shims and exceptions.md) can errors.As for the richer
// type. No state is changed when this is returned -- matching handle_fault's
// own early return before any stack frame is pushed or mode/stack switch is
// made.
var ErrNoExceptionHandler = vmserrors.New(vmserrors.GOVAX_NOHANDLER)

// ConsoleHandlerFault is Engine.HandleFault's error when the SCB vector is
// the console-handler sentinel: it carries everything
// docs/planning/PHASE-20 - shims and exceptions.md's Condition Handling
// Facility port needs that HandleFault alone has access to (the faulting
// instruction's own PC, distinct from the live PC which decode has already
// advanced past the faulting instruction -- see emulXfcP1Vector's doc comment
// on the same distinction; and the PSL/R0/R1 values as they stood at fault
// time). Reading live CPU state instead would also work here (nothing executes
// between a fault being raised and HandleFault running), but capturing it
// explicitly matches interrupt.c's own set_fault snapshot
// (vax.fault.pc/psl/r0/r1) and documents exactly what the C source's
// chf()/format_exception() actually consume.
type ConsoleHandlerFault struct {
	*Fault
	PC  uint32
	PSL registers.PSL
	R0  uint32
	R1  uint32
}

// Unwrap makes errors.Is(err, ErrNoExceptionHandler) match a
// *ConsoleHandlerFault, preserving every existing caller/test that checks
// for the sentinel without knowing about this richer type.
func (f *ConsoleHandlerFault) Unwrap() error { return ErrNoExceptionHandler }

// ExceptionDispatcher is implemented by SystemServices that can hand an
// exception to the running program's VMS condition handlers
// (docs/planning/PHASE-26 - more system services.md subtask 31): the RTL,
// through the console. When the SCB vector is the console-handler sentinel,
// HandleFault offers the exception to DispatchException before falling back to
// a *ConsoleHandlerFault. code is the exception's SCB offset, params its
// parameters (Fault.Args), pc the PC the exception frame would hold (the
// faulting instruction's), and psl the PSL at the time.
//
// A dispatcher that accepts the exception (dispatched true) has already
// changed the machine state, stack and PC, to run the program's
// condition-handler search; one that declines has changed nothing.
type ExceptionDispatcher interface {
	DispatchException(code uint32, params []uint32, pc uint32, psl registers.PSL) (dispatched bool, err error)
}

// ChangeModeDispatcher is implemented by SystemServices that keep the
// running process's change mode handlers ($DCLCMH): ChangeModeHandler
// returns the address of the handler for CHMS (mode supervisor) or CHMU
// (mode user), or 0 if there is none. When the SCB sends a CHMS or CHMU
// to the console-handler sentinel, HandleFault asks first, and delivers
// the trap to a handler it names as to an ordinary vector: in the trap's
// mode, on its stack, with the code, PC, and PSL pushed. The handler
// removes the code and returns with REI.
type ChangeModeDispatcher interface {
	ChangeModeHandler(mode registers.AccessMode) uint32
}

// exceptionCleared are the PSL's bits that the handler of an exception
// or an interrupt starts without. The VAX Architecture Reference Manual's
// "Initiate Exception or Interrupt" builds a new PSL for the handler, and
// in it these fields are zero whatever the interrupted code had in them:
//
//	bit 31     CM, compatibility mode
//	bit 30     TP, trace pending
//	bit 27     FPD, first part done
//	bits 7:5   DV, FU, and IV, the three trap enables
//	bit 4      T, the trace enable
//	bits 3:0   N, Z, V, and C, the condition codes
//
// The interrupted code's own values are in the PSL that is pushed on the
// handler's stack, and REI restores them. So a handler never inherits,
// say, an integer overflow trap enable from the program that it was
// called for.
const exceptionCleared = 0xC80000FF

// ssIllSer is SS$_ILLSER, "illegal system service": VMS's answer, in R0,
// to a CHMK or CHME code that no service is behind.
const ssIllSer = 0x104

// changeModeIllser answers a CHMK or CHME in a system whose console is
// closed (ConsoleGuard: a multiuser one) as VMS answers a change mode
// code it has no service for: SS$_ILLSER in R0, and the program goes on
// at the instruction after the CHMx (the Internals book, 9.4.3). VMS's
// services in govax never use CHMK or CHME (they are XFC$P1VECTOR), so
// the only thing behind those vectors is the microkernel's own
// dispatcher, the single-user console's: its routines (halt, quit the
// emulator, the console's I/O, and EXE$READ and EXE$WRITE run in kernel
// mode on the caller's own argument list) are no user's
// (docs/SECURITY.md, audit 1, finding S1-3). It reports whether it
// answered f.
func (e *Engine) changeModeIllser(f *Fault) bool {
	if f.Code != ExcChangeModeK && f.Code != ExcChangeModeE {
		return false
	}

	g, ok := e.services.(ConsoleGuard)
	if !ok || !g.ConsoleClosed() {
		return false
	}

	e.cpu.SetGPR(registers.R0, ssIllSer)

	return true
}

// ErrUnhandledVector is returned by Engine.HandleFault when the SCB vector
// is zero. Unlike ErrNoExceptionHandler, the C source (and this port) still
// builds and pushes the full exception stack frame and sets PC to the
// (zero) vector before reporting this — matching interrupt.c's handle_fault
// returning GOVAX_UNHANDLED only after doing so.
var ErrUnhandledVector = vmserrors.New(vmserrors.GOVAX_UNHANDLED)

// HandleFault runs the VAX exception-delivery sequence for f: fetch the
// handler vector from the System Control Block (at SCBB + f.Code, read with
// virtual memory disabled — the SCB is addressed physically, matching
// handle_fault's temporary registers.MAPEN = 0), switch to the appropriate stack
// and access mode, push the old PSL/PC/signal-args, and set the CPU's PC to
// the vector.
//
// This is the Go port of interrupt.c's handle_fault and set_mode_stack,
// minus the parts that are console or device-interrupt concerns interleaved
// with them in the C source (breakpoint-on-fault checking in execute_vax,
// the DBG_EXCEPTIONS trace printf, format_exception's console fallback) —
// see docs/planning/PHASE-03 - instruction decode.md's design notes.
func (e *Engine) HandleFault(f *Fault) error {
	if e.changeModeIllser(f) {
		return nil
	}

	scbb := e.cpu.PR(registers.SCBB)

	savedMAPEN := e.cpu.PR(registers.MAPEN)
	e.cpu.SetPR(registers.MAPEN, 0)
	rawVector, err := e.mem.LoadLongword(e.cpu, scbb+uint32(f.Code))
	e.cpu.SetPR(registers.MAPEN, savedMAPEN)

	if err != nil {
		return err
	}

	// A CHMS or CHMU the console's vector would report goes to the
	// change mode handler the process declared for it, if it has one
	// ($DCLCMH): the trap is delivered to the handler as to a vector
	// naming the mode's own stack, at the handler's exact address, which
	// VMS jumps to rather than taking from the SCB (handler, below).
	var handler uint32

	if rawVector == 0xFFFFFFFF && (f.Code == ExcChangeModeS || f.Code == ExcChangeModeU) {
		if d, ok := e.services.(ChangeModeDispatcher); ok {
			if handler = d.ChangeModeHandler(registers.AccessMode((f.Code & 0x0F) >> 2)); handler != 0 {
				rawVector = 0
			}
		}
	}

	if rawVector == 0xFFFFFFFF {
		// The program's own condition handlers get the first look, if
		// the services behind this engine can dispatch conditions (see
		// ExceptionDispatcher). The dispatcher sets up the stack and PC
		// itself, so a dispatched exception is simply done here.
		if d, ok := e.services.(ExceptionDispatcher); ok {
			dispatched, err := d.DispatchException(uint32(f.Code), f.Args, e.instructionPC, e.cpu.PSL())

			// The dispatcher may end the image instead (an exception
			// there's no user stack to report), R0 its exit status set,
			// as $EXIT's XFC does.
			if errors.Is(err, ErrImageExit) {
				return e.exitImage()
			}

			if err != nil || dispatched {
				return err
			}
		}

		return &ConsoleHandlerFault{
			Fault: f,
			PC:    e.instructionPC,
			PSL:   e.cpu.PSL(),
			R0:    e.cpu.GPR(registers.R0),
			R1:    e.cpu.GPR(registers.R1),
		}
	}

	stack := rawVector & 0x3
	// The service routine's address is the vector's bits 31:2 (the VAX
	// Architecture Reference Manual's exception and interrupt sequence).
	vector := rawVector &^ 0x3
	if handler != 0 {
		vector = handler
	}

	// A change-mode trap goes to the instruction's mode or the current
	// one, whichever is more privileged: CHMx never moves outward (the
	// VAX Architecture Reference Manual's CHM, "maximize privilege"), so
	// a CHMS from kernel mode stays in kernel mode, on the kernel stack,
	// though it is dispatched through CHMS's vector.
	newMode := registers.Kernel
	if f.Code >= ExcChangeModeK && f.Code <= ExcChangeModeU {
		newMode = min(registers.AccessMode((f.Code&0x0F)>>2), e.cpu.PSL().CurMod())
	}

	// Capture the PSL to push onto the new stack before anything below
	// changes it (the access-mode switch, or the IPL update just after).
	savedPSL := e.cpu.PSL()

	// The IPL privileged register holds the new IPL to take, set when an
	// interrupt is admitted (interrupt.go); for a
	// pure exception/fault raised by decode or an instruction handler it's
	// already in sync with the current PSL's IPL, making this a no-op.
	// The handler starts with none of the interrupted code's flags
	// (exceptionCleared): untraced, with no trap enabled and the
	// condition codes clear. The saved PSL keeps them for the REI
	// (trace.go).
	//
	// An exception whose vector names the interrupt stack (code 1) is
	// taken at IPL 31, so that nothing interrupts its handler before it
	// has looked at what happened (the VAX Architecture Reference
	// Manual's SCB vectors: "if this event is an exception, the IPL is
	// raised to 1F"). An interrupt keeps the IPL it was taken at.
	if stack == 1 && !f.Interrupt {
		e.cpu.SetPR(registers.IPL, 0x1F)
	}

	psl := registers.PSL(uint32(e.cpu.PSL()) &^ exceptionCleared)
	psl.SetIPL(e.cpu.PR(registers.IPL))

	e.cpu.SetPSL(psl)

	switch stack {
	case 0:
		e.setModeStack(newMode, false)
	case 1:
		e.setModeStack(registers.Kernel, true)
	}

	// An exception's new PSL has the old current mode as its previous
	// mode, whether or not the mode changed (the architecture's exception
	// sequence: "previous mode is loaded with the old value of current
	// mode"). An interrupt's has kernel mode there: the sequence clears
	// both mode fields for an interrupt, which is no doing of the code
	// that it interrupted. The handler finds that code's mode in the
	// saved PSL.
	psl = e.cpu.PSL()
	if f.Interrupt {
		psl.SetPrvMod(registers.Kernel)
	} else {
		psl.SetPrvMod(savedPSL.CurMod())
	}

	e.cpu.SetPSL(psl)

	sp := e.cpu.GPR(registers.SP)

	if e.cpu.DebugEnabled(registers.DebugExceptions) {
		stackDesc := "ISP"
		if stack == 0 {
			stackDesc = stackNames[newMode]
		}

		fmt.Fprintf(e.cpu.DebugWriter(), "DEBUG(EXCEPTION): TAKE, CODE=%04X  VECTOR=%08X  STACK=%08X [%s]\n",
			f.Code, vector, sp, stackDesc)
	}

	sp -= 4
	if err := e.mem.StoreLongword(e.cpu, sp, uint32(savedPSL)); err != nil {
		return err
	}

	sp -= 4
	if err := e.mem.StoreLongword(e.cpu, sp, e.instructionPC); err != nil {
		return err
	}
	// Only the first two signal arguments are ever pushed, matching
	// set_fault/handle_fault exactly — every exception this port raises
	// carries at most two (e.g. EXC_ACCVIO's faulting address and
	// read/write code), consistent with the VAX architecture reference's
	// exception parameter lists, so this isn't a truncation in practice.
	for i := 0; i < len(f.Args) && i < 2; i++ {
		sp -= 4
		if err := e.mem.StoreLongword(e.cpu, sp, f.Args[i]); err != nil {
			return err
		}
	}

	e.cpu.SetGPR(registers.SP, sp)
	e.cpu.SetGPR(registers.PC, vector)

	if vector == 0 {
		return ErrUnhandledVector
	}

	return nil
}

// SetModeStack is setModeStack exported for non-fault-handling console
// callers (see docs/planning/PHASE-13 - image activation.md's RUN command, which --
// like the C source's own console_run.c -- must run image loading and fixups in
// kernel mode regardless of the mode the console happened to be in, then
// restore it afterward).
func (e *Engine) SetModeStack(newMode registers.AccessMode, interruptStack bool) {
	e.setModeStack(newMode, interruptStack)
}

// setModeStack switches to a new access mode's stack (interruptStack false,
// newMode the target mode) or to the interrupt stack (interruptStack true;
// newMode is unused in that case, matching set_mode_stack's mode-parameter
// value of 4 meaning "interrupt stack" rather than a real access mode).
func (e *Engine) setModeStack(newMode registers.AccessMode, interruptStack bool) {
	psl := e.cpu.PSL()
	curMod := psl.CurMod()

	if !interruptStack && curMod == newMode {
		return
	}

	// CurMod is actually changing value (the interrupt-stack path always
	// forces Kernel, same as below) -- the Go equivalent of registers.c's
	// read_psl_bits/write_psl_bits noticing vax.psl.bit.cur_mod !=
	// vax.pslw.cur_mod and calling invalidate_tb_prot(); this port has no
	// wide/narrow PSL duality to compare, so the check is against the
	// real transition itself. See docs/planning/PHASE-21 - TB and STC.md.
	actualNewMode := newMode
	if interruptStack {
		actualNewMode = registers.Kernel
	}

	if curMod != actualNewMode {
		e.mem.InvalidateProtection()
	}

	// The previous mode is the less privileged of the old and new modes
	// (the higher-numbered: kernel is 0, user 3). Taking an exception
	// into a more privileged mode records the mode it came from;
	// dropping to a less privileged one, as the console does to run an
	// image in user mode (an REI, in effect), leaves the previous mode
	// equal to the new one. Either way PRV >= CUR, which REI requires of
	// every PSL. (An exception that stays in its mode records it too;
	// HandleFault does that, since a console switch within a mode
	// changes nothing.)
	psl.SetPrvMod(max(curMod, actualNewMode))

	var newSP uint32
	if interruptStack {
		newSP = e.cpu.PR(registers.ISP)
	} else {
		newSP = e.cpu.PR(registers.PrivReg(newMode)) // KSP/ESP/SSP/USP == 0/1/2/3, same as AccessMode
	}

	if psl.IS() {
		e.cpu.SetPR(registers.ISP, e.cpu.GPR(registers.SP))
	} else {
		e.cpu.SetPR(registers.PrivReg(curMod), e.cpu.GPR(registers.SP))
	}

	// The switch leaves memory management as it is. The interrupt stack
	// is an ordinary S0 region, mapped like the others (INITIALIZE/MEMORY
	// gives ISP its virtual address); only MTPR changes MAPEN.
	if interruptStack {
		e.cpu.SetGPR(registers.SP, newSP)
		psl.SetIS(true)
		psl.SetCurMod(registers.Kernel)
	} else {
		psl.SetCurMod(newMode)
		e.cpu.SetGPR(registers.SP, newSP)
		psl.SetIS(false)
	}

	e.cpu.SetPSL(psl)
}
