package corevms

import (
	"errors"
	"fmt"

	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/vmsdef"
)

// Image exit and exit handlers (docs/planning/PHASE-26 - more system
// services.md subtask 19): $EXIT, $DCLEXH, and $CANEXH.
//
// # Exit handlers
//
// A program can ask VMS to call a procedure of its own when its image
// exits, to tidy up — flush a buffer, close a file, restore a terminal
// setting — however the exit happens. It describes the procedure in an
// *exit control block* in its own memory and passes that block's
// address to $DCLEXH:
//
//	desblk+0    forward link (VMS's; the program leaves it alone)
//	desblk+4    the exit handler's address (its entry mask)
//	desblk+8    the argument count, in the low byte (the rest must be 0)
//	desblk+12   the first argument: the address of a longword that VMS
//	            fills with the exit status before calling the handler
//	desblk+16   further arguments, if the count says so
//
// From desblk+8 on, the block is an ordinary VAX argument list, so VMS
// calls the handler as CALLG desblk+8, handler.
//
// VMS keeps one list of blocks per access mode, chained through their
// forward links, newest first; govax keeps the same lists as Go slices
// (Process.exitHandlers) and also maintains the links in memory, as the
// program may look at them. $CANEXH takes a block off its list.
//
// # $EXIT
//
// $EXIT never returns. It calls the handlers the caller's mode declared,
// newest first, each once, then those of each more privileged mode in
// turn, each in its own mode, and then ends the image (VAX/VMS Internals
// and Data Structures, 21.2). The engine does the calling: $EXIT returns
// a *CallRequest for one handler, the engine calls it with $EXIT's own
// XFC instruction as the return address, and when the handler returns
// the XFC runs $EXIT again, for the next handler. When none are left in
// any mode, $EXIT returns ErrExit, and the engine ends the image, with R0
// holding the exit status (see internal/cpu/exit.go).
//
// A mode's list is taken as it stands when $EXIT comes to it: the
// handlers on it are called, and only then is the list looked at again.
// So a handler that one of them declares is called after all of them
// (VMS 7.1: testdata/mode210's E2), and one that $EXIT has already taken
// is no longer on the list for $CANEXH to find (unconfirmed).
//
// A handler that itself calls $EXIT ends its mode's part there, with that
// status: VMS 7.1 runs no more of the mode's handlers (testdata/ftn86's
// EXITMORE). The two ways in are told apart by the stack: the XFC a
// handler's return lands on has SP where $EXIT had it when it came to
// the mode, and a handler's own call has it lower.
//
// # The trace bit
//
// $EXIT clears the PSL's T bit, and a trace trap that was pending. An
// image that exits with T set (BISPSW, or a debugger's single step that
// the image took over) has its exit handlers called untraced, as VMS 7.1
// called them (testdata/mode210's T1: seven trace traps in all, fewer
// than one exit handler's instructions; which instruction of VMS's $EXIT
// clears the bit, the probe doesn't show, and VMS's count, of
// instructions in its own $EXIT, isn't govax's). The bit never reaches
// the inner modes' handlers either, which run with a PSL made for them:
// a T bit carried into the command interpreter's handler would be a
// trace trap in supervisor mode, with no image left to end.
//
// # The search inward
//
// When the caller's mode has no handler left, $EXIT goes on to the next
// more privileged mode that has one: the CPU changes to that mode, on
// that mode's stack, and the handler is called there. This is how an
// image's end reaches the command interpreter. DCL declares a
// supervisor-mode handler before each image it runs (internal/dclshell's
// subcli.go), and the image's $EXIT, from user mode, calls it once the
// image's own handlers have run. That handler never returns to $EXIT: it
// runs the image down and goes back to DCL's command loop. So an image's
// end depends on nothing that user mode can write: no call frame is
// looked for, and the image's stack isn't read.
//
// With no handler in any mode, the process has nothing to go on with: a
// process with one image ends here, and so does a command interpreter's
// process when it logs out, by calling $EXIT from supervisor mode with no
// handler declared. Whoever steps the engine deletes the process
// (internal/machine's StepMachine). Process 1 of a single-user govax is
// the exception. Its command interpreter is the console, which is Go and
// declares no handler: the console takes the CPU back when its image
// ends, in its own mode and on its own stack (internal/machine's
// EndImageWithoutFrame). A program that the console called on a frame of
// its own (CALL, and RUN from kernel mode) returns from that frame
// (cpu's exitImage).
//
// VMS images normally end by returning from their main routine, not by
// calling $EXIT; VMS's image activator then calls $EXIT with the value
// main returned. RUN's image driver (internal/console) does the same.

// CallRequest is the error a service returns to have the engine call a
// guest procedure before the service continues: Routine is the entry
// mask's address and ArgList the argument list, as for CALLG. The
// procedure returns to the service's XFC, calling the service again. The
// console turns it into a cpu.ServiceCall. $EXIT uses it to call exit
// handlers.
//
// Image makes the call an image's start and not a procedure call that
// returns to the service: a command interpreter runs each command's image
// this way (internal/dclshell's subcli.go). The CPU goes to user mode on
// the user stack, with a new PSL, and the routine, the image's driver, is
// called there (cpu.Engine.StartImage). Return is where the driver's
// frame returns to, the instructions that call $EXIT with R0
// (ImageDriverReturn).
//
// Tail makes it the service's last act instead: the procedure returns
// to the instruction after the XFC, so its R0 is the service's result
// and the service doesn't run again. A shim whose status is a
// procedure's (LIB$SHOW_TIMER's action routine, docs/planning/PHASE-55) calls it
// this way; its stub's RET then takes the procedure's arguments, which
// the shim put below SP, off the stack with the stub's frame.
type CallRequest struct {
	Routine uint32
	ArgList uint32
	Image   bool
	Tail    bool
	Return  uint32
}

// ImageDriverReturn is where an image's first frame returns to, as an
// offset from the image driver's address: the instructions that call
// $EXIT with R0, which the machine writes at the end of the driver's page
// (internal/machine's buildDriver). On VMS they are the instructions
// after the command interpreter's call of the image (the book's 23.3.3,
// step 10): an image that returns from its first procedure has exited
// with the status in R0. The driver's own last instructions do the same,
// so the return address is used only by a program that returns from the
// driver's frame itself.
const ImageDriverReturn = 496

func (r *CallRequest) Error() string {
	return fmt.Sprintf("rtl: service calls %08X", r.Routine)
}

// ErrExit is what $EXIT returns once the image has finished exiting,
// with the exit status as its R0. The console turns it into
// cpu.ErrImageExit, which ends the image.
var ErrExit = errors.New("rtl: image exit")

// Status codes the exit services return.
var (
	ssIvSsRq    = vmsdef.Symbols["SS$_IVSSRQ"]
	ssNoHandler = vmsdef.Symbols["SS$_NOHANDLER"]
)

// Offsets in an exit control block (see this file's opening comment).
const (
	exhLink      = 0
	exhHandler   = 4
	exhArgList   = 8
	exhStatusAdr = 12
)

// serviceSysDclexh is SYS$DCLEXH:
//
//	SYS$DCLEXH desblk
//
// It adds the exit control block at desblk to the front of the caller's
// access mode's list, writing the previous front block's address (0 if
// none) to its forward link. Kernel mode has no exit handlers
// (SS$_IVSSRQ). desblk of 0 is SS$_NOHANDLER, and an unwritable forward
// link SS$_ACCVIO.
func serviceSysDclexh(env *Environment, argv []uint32) (uint32, error) {
	desblk := optArg(argv, 0)
	mode := env.callerMode()

	if mode == registers.Kernel {
		return ssIvSsRq, nil
	}

	if desblk == 0 {
		return ssNoHandler, nil
	}

	list := &env.Process.exitHandlers[mode]

	next := uint32(0)
	if n := len(*list); n > 0 {
		next = (*list)[n-1]
	}

	if err := env.mem.StoreLongword(env.cpu, desblk+exhLink, next); err != nil {
		return ssAccVio, nil
	}

	*list = append(*list, desblk)

	return ssNormal, nil
}

// serviceSysCanexh is SYS$CANEXH:
//
//	SYS$CANEXH [desblk]
//
// It removes the exit control block at desblk from the caller's access
// mode's list, so its handler won't be called. The block declared just
// after it, whose forward link points to it, is relinked past it
// (SS$_ACCVIO if the links can't be read or written). A block that isn't
// on the list is SS$_NOHANDLER. With desblk omitted or 0, every block
// for the mode is removed. Kernel mode is SS$_IVSSRQ, as for $DCLEXH.
func serviceSysCanexh(env *Environment, argv []uint32) (uint32, error) {
	desblk := optArg(argv, 0)
	mode := env.callerMode()

	if mode == registers.Kernel {
		return ssIvSsRq, nil
	}

	list := &env.Process.exitHandlers[mode]

	if desblk == 0 {
		*list = nil

		return ssNormal, nil
	}

	i := -1

	for n, b := range *list {
		if b == desblk {
			i = n
		}
	}

	if i < 0 {
		return ssNoHandler, nil
	}

	// The list is oldest first, so the block declared after this one —
	// the one whose forward link points here — is the next entry.
	if i+1 < len(*list) {
		link, err := env.mem.LoadLongword(env.cpu, desblk+exhLink)
		if err != nil {
			return ssAccVio, nil
		}

		if err := env.mem.StoreLongword(env.cpu, (*list)[i+1]+exhLink, link); err != nil {
			return ssAccVio, nil
		}
	}

	*list = append((*list)[:i], (*list)[i+1:]...)

	return ssNormal, nil
}

// serviceSysExit is SYS$EXIT:
//
//	SYS$EXIT [code]
//
// It ends the image with completion status code, which is saved in
// Process.ExitStatus. A call with no arguments at all passes SS$_NORMAL,
// as the MACRO-32 $EXIT_S macro does when code is omitted.
//
// Each call either asks the engine to call the next exit handler (a
// *CallRequest; see this file's opening comment), or, when none are left
// in the caller's mode or any more privileged one, reports ErrExit with
// code as R0. Before a handler is called, the status is stored at the
// address in its block's first argument (if it has one and that address
// can be written). A block whose handler address can't be read is
// skipped.
//
// $EXIT from kernel mode has no handlers to call and ends the image at
// once.
//
// When the search ends in executive or kernel mode, the process ends
// with its image (ExitDeletesProcess): the command interpreter's
// handler is supervisor mode's, which a search that begins further in
// never comes to.
func serviceSysExit(env *Environment, argv []uint32) (uint32, error) {
	p := env.Process

	status := uint32(ssNormal)
	if len(argv) > 0 {
		status = argv[0]
	}

	p.ExitStatus = status

	// The image's tracing ends here (see "The trace bit" above).
	psl := env.cpu.PSL()
	psl.SetT(false)
	psl.SetTP(false)
	env.cpu.SetPSL(psl)

	mode := env.callerMode()
	sp := env.cpu.GPR(registers.SP)

	switch {
	// A handler's own call of $EXIT: its mode's other handlers aren't
	// called, those still to come and any declared since.
	case p.exiting && mode == p.exitMode && sp < p.exitSP:
		p.exitPending = nil
		p.exitHandlers[mode] = nil

	// The first call, or the first from this mode: an exit from user
	// mode, say, after one that an inner mode's handler began.
	case !p.exiting || mode != p.exitMode:
		p.exitPending = nil
		p.exitMode, p.exitSP = mode, sp
	}

	p.exiting = true

	for mode != registers.Kernel {
		if req := env.nextExitHandler(mode, status); req != nil {
			return 0, req
		}

		// This mode has none left. The next mode inward that has one is
		// entered, on its own stack, as VMS enters it.
		inner, found := p.innerExitMode(mode)
		if !found {
			break
		}

		// Its PSL is its own: nothing of the outer mode's flags comes
		// with it.
		env.switchMode(mode, inner)
		env.cpu.SetPSL(registers.PSL(uint32(inner)<<24 | uint32(inner)<<22))

		mode = inner
		p.exitMode, p.exitSP = mode, env.cpu.GPR(registers.SP)
	}

	if mode <= registers.Executive && !env.isProcessOne() {
		p.exitDeletes = true
	}

	return status, ErrExit
}

// ExitDeletesProcess reports whether the exit that has just ended env's
// image is the end of its process too, so that a command interpreter
// doesn't get the process back.
//
// VMS's $EXIT deletes the process when it finds no exit handler in the
// caller's mode or a more privileged one (VAX/VMS Internals and Data
// Structures, 21.2.2). An image under DCL ends without that, because
// DCL's supervisor-mode handler is found and never returns. Two exits
// don't come to that handler:
//
//   - $EXIT from executive or kernel mode: from a routine that $CMEXEC or
//     $CMKRNL called, or for a condition raised there that no handler
//     handled (exitForCondition calls $EXIT in the condition's mode). On
//     VMS the second is a bugcheck, which deletes the process if it came
//     from executive mode and stops the system if it came from kernel
//     mode. Here the process is deleted for either.
//   - $DELPRC of the process itself (serviceSysDelprc).
//
// Process 1, the console's own, has no end but the system's: its image
// ends, and the console goes on.
func (env *Environment) ExitDeletesProcess() bool {
	return env.Process.exitDeletes
}

// nextExitHandler takes mode's next exit handler to call, and returns
// the call, the status stored for it; nil when the mode has none. The
// mode's list is taken whole when the handlers taken before have all
// been called (exitPending), so a handler declared meanwhile waits for
// the next taking (see "$EXIT" above).
func (env *Environment) nextExitHandler(mode registers.AccessMode, status uint32) *CallRequest {
	p := env.Process

	for {
		if len(p.exitPending) == 0 {
			p.exitPending, p.exitHandlers[mode] = p.exitHandlers[mode], nil
		}

		n := len(p.exitPending)
		if n == 0 {
			return nil
		}

		desblk := p.exitPending[n-1]
		p.exitPending = p.exitPending[:n-1]

		handler, err := env.mem.LoadLongword(env.cpu, desblk+exhHandler)
		if err != nil {
			continue
		}

		if count, err := env.mem.LoadByte(env.cpu, desblk+exhArgList); err == nil && count >= 1 {
			if addr, err := env.mem.LoadLongword(env.cpu, desblk+exhStatusAdr); err == nil {
				_ = env.mem.StoreLongword(env.cpu, addr, status)
			}
		}

		return &CallRequest{Routine: handler, ArgList: desblk + exhArgList}
	}
}

// innerExitMode is the access mode that $EXIT goes on to from mode: the
// nearest more privileged mode that has an exit handler declared. Kernel
// mode has none.
func (p *Process) innerExitMode(mode registers.AccessMode) (registers.AccessMode, bool) {
	for m := mode; m > registers.Executive; {
		m--

		if len(p.exitHandlers[m]) > 0 {
			return m, true
		}
	}

	return 0, false
}

// ExitRequest is what a shim returns to make the image that called it
// exit with status, as if the image had called $EXIT there: the engine
// calls $EXIT on the caller's stack, in the caller's mode, with an
// argument list that is written below the stack pointer. The image's
// exit handlers are called, and the exit goes on inward as any exit does.
// When the stack has no room for the argument list, the image ends with
// no exit handler called (ErrExit), with status as its exit status.
//
// Process 1's LIB$PAUSE uses it for DCL's EXIT at the pause's prompt
// (internal/dclshell's dclpause.go).
func (env *Environment) ExitRequest(status uint32) error {
	c := env.cpu
	argList := c.GPR(registers.SP)&^3 - 8

	if env.mem.StoreLongword(c, argList, 1) != nil || env.mem.StoreLongword(c, argList+4, status) != nil {
		env.Process.ExitStatus = status

		return ErrExit
	}

	c.SetGPR(registers.SP, argList)

	return &CallRequest{Routine: exitEntryAddr, ArgList: argList}
}

// DeclareExitHandler is $DCLEXH for the command interpreter's Go: the
// exit control block at desblk joins the list of the mode that the CPU
// is in, as the service adds one. It returns the service's status.
func (env *Environment) DeclareExitHandler(desblk uint32) uint32 {
	st, _ := serviceSysDclexh(env, []uint32{desblk})

	return st
}

// CancelExitHandlers forgets the exit handlers that mode declared, as
// $CANEXH with no block does: a command interpreter's own, when the
// image it declared one for has ended some other way than by $EXIT.
func (env *Environment) CancelExitHandlers(mode registers.AccessMode) {
	env.Process.exitHandlers[mode] = nil
}

// ExitFromShim ends the image as $EXIT with status would, from a shim
// (LIB$DO_COMMAND's and LIB$RUN_PROGRAM's): it returns a tail call
// (CallRequest's Tail) of the SYS$EXIT vector entry, with the argument
// list (1, status) put below SP. A shim can't call $EXIT itself
// (serviceSysExit): each exit handler returns to the XFC that called
// $EXIT, and a shim's XFC chooses its routine by R0, which the handler's
// RET leaves as the handler's status; the vector entry's XFC chooses by
// its address. The shim returns ExitFromShim's results as its own.
func (env *Environment) ExitFromShim(status uint32) (uint32, error) {
	argList := env.cpu.GPR(registers.SP) - 8

	for i, v := range []uint32{1, status} {
		if err := env.mem.StoreLongword(env.cpu, argList+uint32(4*i), v); err != nil {
			return ssAccVio, nil
		}
	}

	env.cpu.SetGPR(registers.SP, argList)

	return 0, &CallRequest{Routine: exitEntryAddr, ArgList: argList, Tail: true}
}

// ExitHandlers reports how many exit handlers mode has declared.
func (env *Environment) ExitHandlers(mode registers.AccessMode) int {
	return len(env.Process.exitHandlers[mode])
}

// cancelUserExitHandlers is image rundown's exit-handler step: user-mode
// exit control blocks live in the image's memory, so any the image left
// declared (it ended without $EXIT, or they were declared after it
// began) are forgotten, and the image is no longer exiting.
func (env *Environment) cancelUserExitHandlers() {
	env.Process.exitHandlers[registers.User] = nil
	env.Process.exitPending = nil
	env.Process.exiting = false
}

func registerExitServices(t *ServiceTable) {
	t.Register("SYS$DCLEXH", serviceSysDclexh)
	t.Register("SYS$CANEXH", serviceSysCanexh)
	t.Register("SYS$EXIT", serviceSysExit)
}
