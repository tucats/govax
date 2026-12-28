package cpu

import (
	"errors"
	"fmt"

	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/vm"
)

// XFC (opcode 0xFC) selector codes, matching emul_xfc.c's case labels. Not a
// real VAX ISA instruction — eVAX's own escape hatch into console I/O, DCL
// parsing, and RTL system-service/shim dispatch. Deferred entirely by Phase
// 07 (docs/planning/PHASE-07 - calls and prv instructions.md's open questions);
// implemented here per Phase 10's own scope note.
const (
	xfcConsoleWrite = 0x01
	xfcConsoleRead  = 0x02
	xfcConsoleCmd   = 0x03
	xfcConsolePut   = 0x04 // govax's own; not in eVAX (docs/PERFORMANCE.md, Study 1 R1)
	xfcJSBShim      = 0x05 // govax's own: a shim reached by JSB (docs/planning/PHASE-54)
	xfcRTLShim      = 0x06 // govax's own: a run-time library image's routine by key (Phase 175)
	xfcRTLJSB       = 0x07 // govax's own: the same, reached by JSB (Phase 175)
	xfcQuitEmulator = 0x78
	xfcP1Vector     = 0x7A
	xfcHaltSilent   = 0x7B
	xfcHalt         = 0x7C
	xfcShim         = 0x7D
	xfcVMW          = 0x7E
	xfcVMR          = 0x7F
)

// ssNormal is VMS's "normal successful completion" status, SS$_NORMAL. A
// VMS status is a longword whose low bit set means success, and 1 is the
// plain success code. (internal/cpu doesn't import internal/vmsdef, which
// holds VMS's symbol tables, for this one value.)
const ssNormal = 1

func init() {
	instructionTable.SetHandler(instructionTable.Lookup(Opcode{Function: 0xFC}), emulXfc)
}

// emulXfc is XFC: the selector's routine runs (emulXfcSelector), and a
// change mode trap that it asks for is taken (ChangeModeTrap).
func emulXfc(e *Engine, d *Decoded) error {
	err := emulXfcSelector(e, d)

	var trap *ChangeModeTrap
	if errors.As(err, &trap) {
		return e.changeModeTrap(trap)
	}

	return err
}

// ChangeModeTrap is the error a service or shim returns to have its XFC
// end as a change mode instruction ends: with the trap of CHMK, CHME,
// CHMS, or CHMU (Mode says which) and the change mode code Code. The
// PC that the trap saves is the instruction after the XFC, so the
// handler's REI goes on from there, with whatever the handler left in
// R0.
//
// It is how Go code that runs for a program in one mode reaches code of
// an inner mode by the architecture's own door. LIB$PAUSE, a Go routine
// behind an XFC in user mode, enters the command interpreter this way: a
// CHMS, which goes to the supervisor-mode change mode handler that the
// interpreter declared (internal/dclshell's subcli.go). Nothing is
// passed but the code: the handler gets a trap that any CHMS instruction
// could have made, and must not trust it further than that.
type ChangeModeTrap struct {
	Mode registers.AccessMode
	Code uint32
}

func (t *ChangeModeTrap) Error() string {
	return fmt.Sprintf("cpu: a change mode trap to mode %d, code %#x, was not taken", t.Mode, t.Code)
}

// changeModeTrap is the end of an XFC whose routine asked for a change
// mode trap: emulChmx's last steps, with the trap's mode and code from
// t in place of an instruction's.
func (e *Engine) changeModeTrap(t *ChangeModeTrap) error {
	if e.cpu.PSL().IS() {
		return ErrHalted // "illegal from I stack", as for CHMx
	}

	// The trap's PC is the instruction after the XFC, whose operand has
	// been read.
	e.instructionPC = e.cpu.GPR(registers.PC)

	return &Fault{Code: ExcChangeModeK + Exception(uint32(t.Mode&3)*4), Args: []uint32{t.Code}, Trap: true}
}

// emulXfcSelector is XFC's routine by its selector, port of emul_xfc.c's
// emul_xfc. code is the instruction's implicit immediate byte operand.
func emulXfcSelector(e *Engine, d *Decoded) error {
	raw, err := d.Operands[0].Load(e.cpu, e.mem)
	if err != nil {
		return err
	}

	code := uint32(raw)

	if f := e.consoleRefusal(code); f != nil {
		return f
	}

	switch code {
	case xfcConsoleWrite:
		if e.services == nil {
			return &Fault{Code: ExcPrivileged}
		}

		e.services.ConsoleWriteByte(byte(e.cpu.GPR(registers.R0)))

		return nil

	case xfcConsoleRead:
		if e.services == nil {
			return &Fault{Code: ExcPrivileged}
		}

		ch := e.services.ConsoleReadByte()
		e.cpu.SetGPR(registers.R0, (e.cpu.GPR(registers.R0)&0xFFFFFF00)|uint32(ch))

		return nil

	case xfcConsoleCmd:
		return emulXfcConsoleCmd(e)

	case xfcConsolePut:
		return emulXfcConsolePut(e)

	case xfcQuitEmulator:
		if e.cpu.PSL().CurMod() != registers.Kernel {
			return &Fault{Code: ExcPrivileged}
		}

		// Matches emul_xfc.c's own vax.halted = VAX_USERHALT plus
		// vax.console.running = 0: this opcode stops the entire
		// emulator (driver.c's main() loop exits), not just the
		// running VAX program -- unlike xfcHalt/xfcHaltSilent below,
		// which only halt the CPU and return control to the console
		// prompt. RequestQuit carries the "stop the console too" half
		// up through Engine's SystemServices hook rather than an
		// os.Exit call here, which used to tear down the whole host
		// process from inside the emulation layer and made this path
		// untestable.
		if e.services != nil {
			e.services.RequestQuit()
		}

		return ErrHalted

	case xfcP1Vector:
		return emulXfcP1Vector(e)

	case xfcHaltSilent:
		return ErrHaltedSilent

	case xfcHalt:
		return ErrHalted

	case xfcRTLShim:
		return emulXfcRTLShim(e)
	case xfcRTLJSB:
		return emulXfcRTLJSB(e)
	case xfcShim:
		return emulXfcShim(e)

	case xfcJSBShim:
		return emulXfcJSBShim(e)

	case xfcVMW, xfcVMR:
		return emulXfcVM(e, code)

	default:
		// A selector govax doesn't define is an XFC with nothing behind
		// it, which on a VAX takes the opcode-reserved-to-customers fault
		// (the VAX Architecture Reference Manual suggests that vector for
		// "an unrecognized second byte of the instruction").
		return &Fault{Code: ExcCustomer}
	}
}

// ConsoleGuard is implemented by services whose console belongs to an
// operator rather than to every program: a multiuser system's, where the
// console is the operator's terminal (or the headless system's log) and
// its command line runs as the system's own process. While
// ConsoleClosed reports true, XFC's console selectors are the
// operator's, not a user's (docs/SECURITY.md, audit 1, findings S1-1,
// S1-2, and S1-5):
//
//   - XFC$CONSOLE_CMD is refused in every mode. It would run a command
//     line as the system's process, with every privilege, outside the
//     host lock; nothing in a multiuser system needs it.
//   - XFC$CONSOLE_WRITE, XFC$CONSOLE_READ, XFC$CONSOLE_PUT, XFC$HALT,
//     and XFC$HALT_SILENT are privileged, as HALT and MTPR are: kernel
//     mode only. From any other mode one would write to the operator's
//     terminal (or forge lines in the headless log) or halt every
//     user's system.
//   - XFC$VMR and XFC$VMW, which translate any virtual address to its
//     physical one, are kernel mode only too (finding S1-12): no VAX
//     code uses them, and from user mode they tell where every page of
//     system space lies in memory.
//
// Either refusal is the privileged-instruction fault, which a process
// sees as SS$_OPCDEC, as for HALT. A single-user console (no
// ConsoleGuard, or ConsoleClosed false) keeps every selector, which
// the microkernel's own code uses from user mode at boot.
type ConsoleGuard interface {
	ConsoleClosed() bool
}

// consoleRefusal is the fault that refuses XFC selector code in the
// current mode, by ConsoleGuard's rules, or nil when it may run.
func (e *Engine) consoleRefusal(code uint32) *Fault {
	switch code {
	case xfcConsoleWrite, xfcConsoleRead, xfcConsoleCmd, xfcConsolePut, xfcHalt, xfcHaltSilent, xfcVMR, xfcVMW:
	default:
		return nil
	}

	g, ok := e.services.(ConsoleGuard)
	if !ok || !g.ConsoleClosed() {
		return nil
	}

	if code == xfcConsoleCmd || e.cpu.PSL().CurMod() != registers.Kernel {
		return &Fault{Code: ExcPrivileged}
	}

	return nil
}

// emulXfcConsoleCmd is XFC$CONSOLE_CMD: R0 addresses a counted string (a
// signed 16-bit length, then that many bytes, no terminator) to dispatch as a
// console command line. A non-positive length is silently ignored, matching
// emul_xfc.c's own "if (slen <= 0) break" guard against an empty or
// malformed string.
func emulXfcConsoleCmd(e *Engine) error {
	if e.services == nil {
		return &Fault{Code: ExcPrivileged}
	}

	addr := e.cpu.GPR(registers.R0)

	rawLen, err := e.mem.LoadWord(e.cpu, addr)
	if err != nil {
		return err
	}

	slen := int16(rawLen)
	if slen <= 0 {
		return nil
	}

	buf := make([]byte, slen)
	if err := e.mem.Load(e.cpu, addr+2, buf); err != nil {
		return err
	}

	e.cpu.SetGPR(registers.R0, e.services.ConsoleCommand(string(buf)))

	return nil
}

// emulXfcConsolePut is XFC$CONSOLE_PUT: write a whole string to the
// console in one exit to the emulator. R0 holds the address of a VMS string
// descriptor, the standard way VAX/VMS code passes a string: a 16-bit
// length (bytes 0-1), two type/class bytes this ignores (bytes 2-3), and the
// 32-bit address of the text (bytes 4-7). On return R0 is SS$_NORMAL (1).
//
// This replaced the microkernel's original console output, which emulated
// the console terminal's hardware one character at a time: a CHMK into
// kernel mode per character, an MTPR to the transmit data register (TXDB),
// and then a spin until the "transmitter ready" interrupt arrived and set a
// flag again. That interrupt could only be admitted on an interval-clock
// tick when another interrupt was in the way, so console output depended on
// the clock running. One XFC per string has no such dependency, and no
// privilege is needed: like XFC$CONSOLE_WRITE it can be used from any mode.
//
// The descriptor and the text are read with the current mode's access
// checks, so a program can only print memory it could read itself; a
// failed read is the ordinary access-violation fault. A zero length writes
// nothing.
func emulXfcConsolePut(e *Engine) error {
	if e.services == nil {
		return &Fault{Code: ExcPrivileged}
	}

	dsc := e.cpu.GPR(registers.R0)

	length, err := e.mem.LoadWord(e.cpu, dsc)
	if err != nil {
		return err
	}

	addr, err := e.mem.LoadLongword(e.cpu, dsc+4)
	if err != nil {
		return err
	}

	if length > 0 {
		buf := make([]byte, length)
		if err := e.mem.Load(e.cpu, addr, buf); err != nil {
			return err
		}

		e.services.ConsoleWrite(buf)
	}

	e.cpu.SetGPR(registers.R0, ssNormal)

	return nil
}

// emulXfcP1Vector is XFC$P1VECTOR: invokes a SYS$ system service, matching
// emul_xfc.c's `return call_service(registers.PC - 4)`. A real P1-vector entry
// reached via CALLS (p1_vector.c's p1_init: every entry except the one
// Jmp-style SYS$SRCHANDLER) is a genuine tiny procedure at its well-known
// address: a 2-byte zero procedure-entry mask (which CALLS's own frame-build
// logic reads and skips, landing PC two bytes past the entry address) then
// the 2-byte XFC instruction itself. By the time this Handler runs, PC has
// advanced past that whole 4-byte run (2-byte mask-skip + 2-byte XFC fetch),
// so the entry address call_service (and p1VectorByMatchAddr, built to match
// it -- see that table's own doc comment on the Jmp case's "Addr-2") expects
// is PC-4, not merely "PC minus the XFC instruction's own 2 bytes": that
// would land on the XFC opcode's address, not the CALLS target's, off by the
// mask's own 2 bytes for every non-Jmp entry.
//
// A handled call always sets R0 before returning, even when it also reports
// an error (e.g. a service that requests a halt) — except ErrServiceWait,
// which re-executes the XFC instead of completing, and a *ServiceCall,
// which calls a procedure that returns to the XFC (see exit.go); an
// ErrImageExit sets R0 and then ends the image — matching call_service's
// own "registers.R0 = rc" happening unconditionally after the native handler
// returns, before the caller's fetch loop next checks vax.halted.
func emulXfcP1Vector(e *Engine) error {
	if e.services == nil {
		return &Fault{Code: ExcPrivileged}
	}

	pc := e.cpu.GPR(registers.PC) - 4

	r0, handled, err := e.services.SystemService(pc)
	if !handled {
		if err != nil {
			return err
		}

		return &Fault{Code: ExcReservedOp}
	}

	if errors.Is(err, ErrServiceWait) {
		e.cpu.SetGPR(registers.PC, e.instructionPC) // run this XFC again next Step

		return nil
	}

	// The service needs a procedure called first ($EXIT's exit handlers):
	// call it, returning to this XFC. R0 is left alone.
	var call *ServiceCall
	if errors.As(err, &call) {
		return e.callForService(call)
	}

	e.cpu.SetGPR(registers.R0, r0)

	// The image has exited ($EXIT): r0 is its exit status.
	if errors.Is(err, ErrImageExit) {
		return e.exitImage()
	}

	return err
}

// emulXfcShim is XFC$SHIM: R0 selects a LIB$/CRTL shim routine by numeric
// code, matching emul_xfc.c's `return shim()`. See emulXfcP1Vector's doc
// comment on setting R0 even when a handled call also reports an error.
// A shim that waits (ErrServiceWait: LIB$PUT_OUTPUT to a full mailbox,
// docs/planning/PHASE-46 - interprocess comm.md) runs again: the XFC is
// re-executed, with R0 still selecting it. A shim may also ask for a procedure
// to be called (a *ServiceCall), as a service may: an image's call, after which
// the shim's caller puts its own registers back (the subprocess CLI,
// docs/planning/PHASE-48 - LIB_SPAWN.md); a tail call, which returns past the
// XFC (LIB$SHOW_TIMER's action routine, docs/planning/PHASE-55); or a plain
// call, which returns to this XFC with the procedure's R0, where the services
// find the shim waiting for it by its frame rather than by R0 (a LIB$
// routine's callback, docs/planning/PHASE-58; corevms's callback.go). And a
// shim may end the image, as $EXIT does (ErrImageExit, with r0 its
// status): the subprocess CLI's Ctrl/Y AST does (docs/planning/PHASE-51).
func emulXfcShim(e *Engine) error {
	if e.services == nil {
		return &Fault{Code: ExcPrivileged}
	}

	return runShim(e, e.services.Shim)
}

// emulXfcRTLShim is XFC$RTLSHIM: R0 holds a key naming a routine of a
// run-time library image (LIBRTL.EXE, MTHRTL.EXE, ...) by the image's
// number and the routine's transfer vector offset, rather than a shim
// code (docs/planning/PHASE-175 - RTL images.md, B.4). An image's code
// then depends only on its own vector offsets, which never change; the
// services find the Go routine behind the key. Everything after the
// lookup is XFC$SHIM's.
func emulXfcRTLShim(e *Engine) error {
	if e.services == nil {
		return &Fault{Code: ExcPrivileged}
	}

	return runShim(e, e.services.RTLShim)
}

// runShim runs a CALL routine's shim through dispatch (Shim or RTLShim),
// which is given R0, and carries out what it asks: run the XFC again,
// call a procedure, end the image, or return its R0.
func runShim(e *Engine, dispatch func(uint32) (uint32, bool, error)) error {
	r0, handled, err := dispatch(e.cpu.GPR(registers.R0))
	if !handled {
		if err != nil {
			return err
		}

		return &Fault{Code: ExcReservedOp}
	}

	if errors.Is(err, ErrServiceWait) {
		e.cpu.SetGPR(registers.PC, e.instructionPC) // run this XFC again next Step

		return nil
	}

	var call *ServiceCall
	if errors.As(err, &call) {
		return e.callForService(call)
	}

	e.cpu.SetGPR(registers.R0, r0)

	if errors.Is(err, ErrImageExit) {
		return e.exitImage()
	}

	return err
}

// emulXfcVM is XFC$VMW/XFC$VMR: translates the virtual address in R0 to a
// physical address (forcing MAPEN on regardless of its current state,
// matching emul_xfc.c's saved/restored registers.MAPEN dance), leaving the result
// in R0 on success or setting PSL<V> on a translation failure — no real
// fault either way, matching the C source's own VM_NOSIGNAL-style handling
// (see emulProbe's doc comment in misc.go for the same pattern).
func emulXfcVM(e *Engine, code uint32) error {
	access := vm.AccessRead
	if code == xfcVMW {
		access = vm.AccessWrite
	}

	addr := e.cpu.GPR(registers.R0)
	savedMapen := e.cpu.PR(registers.MAPEN)
	e.cpu.SetPR(registers.MAPEN, 1)
	paddr, err := e.mem.Translate(e.cpu, addr, access)
	e.cpu.SetPR(registers.MAPEN, savedMapen)

	psl := e.cpu.PSL()

	if err != nil {
		psl.SetV(true)
	} else {
		e.cpu.SetGPR(registers.R0, paddr)
	}

	e.cpu.SetPSL(psl)

	return nil
}

// emulXfcJSBShim is XFC$JSBSHIM: the shim of a routine reached by JSB,
// whose arguments are in R0, R1, R2, ... rather than an argument list
// (docs/planning/PHASE-54, "The JSB entry points"). R0 holds the first argument,
// so the stub can't pass the shim's code there as a CALL stub does:
//
//	PUSHL  #code
//	XFC    #XFC$JSBSHIM
//	RSB
//
// The code is on top of the stack, above the JSB's return address. The
// XFC pops it, so the stack is the caller's again (a signal from the
// routine sees the return address on top, and RSB returns), and asks
// the services to run the shim, which reads and writes the registers
// itself. A shim that waits runs again: the code is pushed back and the
// XFC re-executed. A shim can't ask for a procedure call (there's no
// frame for one to return through).
func emulXfcJSBShim(e *Engine) error {
	if e.services == nil {
		return &Fault{Code: ExcPrivileged}
	}

	return runJSBShim(e, e.services.JSBShim)
}

// emulXfcRTLJSB is XFC$RTLJSB: XFC$JSBSHIM for a run-time library
// image's routine reached by JSB, the key on the stack in place of the
// shim code (emulXfcRTLShim):
//
//	PUSHL  #key
//	XFC    #XFC$RTLJSB
//	RSB
func emulXfcRTLJSB(e *Engine) error {
	if e.services == nil {
		return &Fault{Code: ExcPrivileged}
	}

	return runJSBShim(e, e.services.RTLJSBShim)
}

// runJSBShim pops the code (or key) a JSB stub pushed and runs its
// routine through dispatch (JSBShim or RTLJSBShim).
func runJSBShim(e *Engine, dispatch func(uint32) (bool, error)) error {
	sp := e.cpu.GPR(registers.SP)

	code, err := e.mem.LoadLongword(e.cpu, sp)
	if err != nil {
		return err
	}

	e.cpu.SetGPR(registers.SP, sp+4)

	handled, err := dispatch(code)
	if !handled {
		if err != nil {
			return err
		}

		return &Fault{Code: ExcReservedOp}
	}

	if errors.Is(err, ErrServiceWait) {
		e.cpu.SetGPR(registers.SP, sp) // the code is still there: run this XFC again next Step
		e.cpu.SetGPR(registers.PC, e.instructionPC)

		return nil
	}

	var call *ServiceCall
	if errors.As(err, &call) {
		return fmt.Errorf("cpu: a JSB shim (code %d) can't call a procedure", code)
	}

	if errors.Is(err, ErrImageExit) {
		return e.exitImage()
	}

	return err
}
