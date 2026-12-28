package cpu

import (
	"errors"
	"fmt"
)

// ErrServiceWait is what SystemService returns when the service has put
// the process in a wait state that isn't satisfied yet ($WAITFR on a clear
// event flag, docs/planning/PHASE-26 - more system services.md). The XFC handler
// then leaves R0 alone and backs PC up to the XFC instruction, so the next Step
// calls the service again: the process waits in emulated time (which goes on
// advancing, so its timers expire), and interrupts and ASTs are still delivered
// between attempts, as they would be to a waiting VMS process. Console
// attention and the instruction/time limits still stop it.
var ErrServiceWait = errors.New("cpu: system service waiting")

// SystemServices is the hook interface Engine's XFC handler (opcode 0xFC,
// internal/cpu/xfc.go) delegates to for every selector that needs state
// outside internal/cpu: the console's I/O and commands, the system
// services, and the run-time library routines govax writes in Go (shims).
//
// internal/machine's Machine implements it, answering the console's
// selectors itself and passing the services and shims, through an
// embedded corevms.EngineHooks, to the process the CPU is running. It is
// an interface so that internal/cpu imports neither: the CPU knows
// nothing of the console or of VMS.
type SystemServices interface { //nolint:interfacebloat
	// ConsoleWriteByte/ConsoleReadByte implement XFC$CONSOLE_WRITE (R0's low
	// byte is the byte to write) and XFC$CONSOLE_READ (returns the byte read).
	ConsoleWriteByte(b byte)
	ConsoleReadByte() byte

	// ConsoleWrite implements XFC$CONSOLE_PUT: write a whole string (already
	// read out of emulated memory) to the console in one call.
	ConsoleWrite(p []byte)

	// ConsoleCommand implements XFC$CONSOLE_CMD: dispatch cmd as a console
	// command line, returning its status code.
	ConsoleCommand(cmd string) uint32

	// SystemService implements XFC$P1VECTOR: dispatch a SYS$ system-service
	// call whose calling instruction is at pc (vax.PC - 4, matching
	// call_service's own addressing — the XFC handler passes the P1-vector
	// stub's own address, not the post-XFC PC). Returns the R0 status value
	// this call should leave. handled is false when pc doesn't correspond to
	// any known service, matching call_service's own "non-existent P1
	// vector" halt path — the caller (emulXfc) turns that into a fault
	// rather than halting the machine outright. ErrServiceWait means "not
	// done yet, call again" (see its own doc comment).
	SystemService(pc uint32) (r0 uint32, handled bool, err error)

	// Shim implements XFC$SHIM: dispatch a LIB$/CRTL shim call by numeric
	// code (already in R0 when the XFC executes). handled is false for an
	// unregistered code, matching shim()'s own "Unimplemented SHIM
	// invocation" path.
	Shim(code uint32) (r0 uint32, handled bool, err error)

	// JSBShim implements XFC$JSBSHIM: run the shim of a routine reached
	// by JSB, code having been popped off the stack. The shim reads its
	// arguments from the registers and leaves its results there itself,
	// so nothing comes back but whether code is registered and an error
	// (ErrServiceWait to run it again).
	JSBShim(code uint32) (handled bool, err error)

	// RTLShim implements XFC$RTLSHIM: Shim for a routine of a run-time
	// library image named by key (the image's number in the high word,
	// the routine's transfer vector offset in the low word), not by shim
	// code. A key with no routine behind it runs one that signals
	// NOTIMPL, so handled is false only for a key of no library.
	RTLShim(key uint32) (r0 uint32, handled bool, err error)

	// RTLJSBShim implements XFC$RTLJSB: JSBShim by key.
	RTLJSBShim(key uint32) (handled bool, err error)

	// RequestQuit implements the vax.console.running = 0 half of
	// XFC$QUIT_EMULATION (emul_xfc.c case 0x78) -- the half that reaches
	// past the CPU's own halt into the console's command loop, asking it
	// to stop entirely rather than just fall back to the "VAX>" prompt.
	// The halt itself is reported the ordinary way, via ErrHalted (see
	// xfc.go's emulXfc), matching console_exec.c treating VAX_USERHALT
	// (this opcode's halt reason) identically to a plain VAX_HALT.
	RequestQuit()
}

// ServiceCall is what SystemService returns when the service needs a
// guest procedure called on its behalf before it can go on: $EXIT calling
// an exit handler (docs/planning/PHASE-26 - more system services.md subtask
// 19). The XFC handler calls Routine as CALLG ArgList, Routine would, with the
// XFC itself as the return address. So when the procedure executes RET, the XFC
// runs again, calling the service again, which picks up where it left off
// (the RTL keeps track of how far it got). R0 is left alone.
//
// With Image set, the call starts an image instead, as a command
// interpreter starts one (docs/planning/PHASE-210 - DCL in supervisor
// mode.md, Decision 4): the CPU goes to user mode first, on the user stack
// that Stack names, with a new PSL, and the routine is called there on a
// frame that ends the chain of frames (Engine.StartImage). The caller's own
// stack pointer stays in its mode's register, and nothing of the caller is
// on the image's stack. The image never returns to the caller: it ends by
// $EXIT, and a return from its first frame goes to Return, the
// instructions that call $EXIT with its R0.
//
// With Tail set, the procedure returns to the instruction after the XFC
// rather than to the XFC: the call is the service's last act, and the
// procedure's R0 is its result (a shim's action routine, docs/planning/PHASE-55).
type ServiceCall struct {
	Routine uint32 // the procedure's entry mask address
	ArgList uint32 // its argument list (a count longword, then arguments)
	Image   bool   // the call is an image's start, in user mode (see above)
	Tail    bool   // the procedure returns past the XFC (see above)

	// Stack and Return are an image's (Image): the stack pointer it
	// starts with, the user stack's high end, and the address its first
	// frame returns to.
	Stack  uint32
	Return uint32
}

func (c *ServiceCall) Error() string {
	return fmt.Sprintf("cpu: system service calls %08X", c.Routine)
}

// ErrImageExit is what SystemService returns when the running image has
// finished exiting ($EXIT, after its exit handlers). The XFC handler sets
// R0 to the exit status the service returned, and ends the image by
// returning from the console's own call frame (see exitImage).
var ErrImageExit = errors.New("cpu: image exit")
