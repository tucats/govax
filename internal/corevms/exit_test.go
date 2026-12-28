package corevms

import (
	"errors"
	"testing"

	"github.com/tucats/govax/internal/registers"
)

// exitBlock lays out an exit control block for handler with the given
// argument count, the first argument being the address of a status
// longword. It returns the block's address and the status longword's.
func exitBlock(a *arena, handler uint32, argCount byte) (desblk, statusAdr uint32) {
	desblk, statusAdr = a.alloc(20), a.alloc(4)

	putLongword(a.t, a.env, desblk+exhLink, 0xDEADBEEF)
	putLongword(a.t, a.env, desblk+exhHandler, handler)
	putLongword(a.t, a.env, desblk+exhArgList, uint32(argCount))
	putLongword(a.t, a.env, desblk+exhStatusAdr, statusAdr)
	putLongword(a.t, a.env, statusAdr, 0)

	return desblk, statusAdr
}

func TestServiceSysDclexh(t *testing.T) {
	env, _ := fixture()
	a := newArena(t, env)
	first, _ := exitBlock(a, 0x4000, 1)
	second, _ := exitBlock(a, 0x5000, 1)

	// Kernel mode has no exit handlers.
	wantR0(t, callLNM(t, env, serviceSysDclexh, first), ssIvSsRq)

	setCurMod(env, registers.User)
	wantR0(t, callLNM(t, env, serviceSysDclexh), ssNoHandler)
	wantR0(t, callLNM(t, env, serviceSysDclexh, first), ssNormal)
	wantR0(t, callLNM(t, env, serviceSysDclexh, second), ssNormal)

	// Each block links to the one declared before it; the first to 0.
	if got := a.readLong(first + exhLink); got != 0 {
		t.Errorf("first block's link = %#x, want 0", got)
	}

	if got := a.readLong(second + exhLink); got != first {
		t.Errorf("second block's link = %#x, want the first block %#x", got, first)
	}

	if env.ExitHandlers(registers.User) != 2 || env.ExitHandlers(registers.Supervisor) != 0 {
		t.Errorf("handlers: user %d, supervisor %d; want 2 and 0", env.ExitHandlers(registers.User), env.ExitHandlers(registers.Supervisor))
	}

	wantR0(t, callLNM(t, env, serviceSysDclexh, badAddr), ssAccVio)

	if env.ExitHandlers(registers.User) != 2 {
		t.Error("an unwritable block was declared anyway")
	}
}

func TestServiceSysCanexh(t *testing.T) {
	env, _ := fixture()
	a := newArena(t, env)
	b1, _ := exitBlock(a, 0x4000, 1)
	b2, _ := exitBlock(a, 0x5000, 1)
	b3, _ := exitBlock(a, 0x6000, 1)

	wantR0(t, callLNM(t, env, serviceSysCanexh, b1), ssIvSsRq) // kernel mode

	setCurMod(env, registers.User)

	for _, b := range []uint32{b1, b2, b3} {
		wantR0(t, callLNM(t, env, serviceSysDclexh, b), ssNormal)
	}

	// Removing the middle block relinks the newer one past it.
	wantR0(t, callLNM(t, env, serviceSysCanexh, b2), ssNormal)

	if got := a.readLong(b3 + exhLink); got != b1 {
		t.Errorf("after cancelling the middle block, the newest links to %#x, want %#x", got, b1)
	}

	wantR0(t, callLNM(t, env, serviceSysCanexh, b2), ssNoHandler) // already gone

	// The newest block has no newer one to relink.
	wantR0(t, callLNM(t, env, serviceSysCanexh, b3), ssNormal)

	if env.ExitHandlers(registers.User) != 1 {
		t.Errorf("%d handlers left, want 1", env.ExitHandlers(registers.User))
	}

	// A newer block whose link can't be written.
	env.Process.exitHandlers[registers.User] = []uint32{b1, badAddr}
	wantR0(t, callLNM(t, env, serviceSysCanexh, b1), ssAccVio)

	// No block: all of the mode's are cancelled.
	wantR0(t, callLNM(t, env, serviceSysCanexh), ssNormal)

	if env.ExitHandlers(registers.User) != 0 {
		t.Errorf("%d handlers left after cancelling all, want 0", env.ExitHandlers(registers.User))
	}
}

// exitCall calls $EXIT, returning what it asked the engine to do: call
// a handler, or end the image with a status.
func exitCall(t *testing.T, env *Environment, argv ...uint32) (call *CallRequest, status uint32, exited bool) {
	t.Helper()

	r0, err := serviceSysExit(env, argv)

	switch {
	case errors.As(err, &call):
		return call, 0, false
	case errors.Is(err, ErrExit):
		return nil, r0, true
	}

	t.Fatalf("$EXIT = %#x, %v; want a CallRequest or ErrExit", r0, err)

	return nil, 0, false
}

func TestServiceSysExit(t *testing.T) {
	env, _ := fixture()
	a := newArena(t, env)
	b1, s1 := exitBlock(a, 0x4000, 1)
	b2, s2 := exitBlock(a, 0x5000, 0) // no arguments: no status stored

	setCurMod(env, registers.User)

	for _, b := range []uint32{b1, b2} {
		wantR0(t, callLNM(t, env, serviceSysDclexh, b), ssNormal)
	}

	// Newest first, each called as CALLG desblk+8, handler.
	call, _, _ := exitCall(t, env, 0x2C)
	if call == nil || call.Routine != 0x5000 || call.ArgList != b2+exhArgList {
		t.Fatalf("first $EXIT call = %+v, want the second block's handler 0x5000 with its argument list", call)
	}

	if got := a.readLong(s2); got != 0 {
		t.Errorf("a handler with no arguments had the status stored: %#x", got)
	}

	// The handler returns to $EXIT's XFC: the next call moves on.
	call, _, _ = exitCall(t, env, 0x2C)
	if call == nil || call.Routine != 0x4000 || call.ArgList != b1+exhArgList {
		t.Fatalf("second $EXIT call = %+v, want the first block's handler 0x4000", call)
	}

	if got := a.readLong(s1); got != 0x2C {
		t.Errorf("status passed to the handler = %#x, want 0x2C", got)
	}

	// No handlers left: the image ends with the status.
	if _, status, exited := exitCall(t, env, 0x2C); !exited || status != 0x2C {
		t.Errorf("last $EXIT: exited=%v status=%#x, want an exit with 0x2C", exited, status)
	}

	if env.Process.ExitStatus != 0x2C {
		t.Errorf("ExitStatus = %#x, want 0x2C", env.Process.ExitStatus)
	}

	// With no argument list at all, the status is SS$_NORMAL.
	if _, status, exited := exitCall(t, env); !exited || status != ssNormal {
		t.Errorf("$EXIT with no arguments: exited=%v status=%#x, want SS$_NORMAL", exited, status)
	}
}

func TestServiceSysExit_skipsUnreadableBlock(t *testing.T) {
	env, _ := fixture()
	a := newArena(t, env)
	b1, _ := exitBlock(a, 0x4000, 1)

	setCurMod(env, registers.User)
	env.Process.exitHandlers[registers.User] = []uint32{b1, badAddr}

	if call, _, _ := exitCall(t, env, 1); call == nil || call.Routine != 0x4000 {
		t.Errorf("$EXIT = %+v, want the readable block's handler, the unreadable one skipped", call)
	}
}

func TestServiceSysExit_onlyCallersMode(t *testing.T) {
	env, _ := fixture()
	a := newArena(t, env)
	b1, _ := exitBlock(a, 0x4000, 1)

	setCurMod(env, registers.User)
	wantR0(t, callLNM(t, env, serviceSysDclexh, b1), ssNormal)

	// From kernel mode there are no handlers: the image ends at once,
	// and the user-mode handler is still declared.
	setCurMod(env, registers.Kernel)

	if _, status, exited := exitCall(t, env, 3); !exited || status != 3 {
		t.Errorf("kernel $EXIT: exited=%v status=%d, want an immediate exit with 3", exited, status)
	}

	if env.ExitHandlers(registers.User) != 1 {
		t.Error("a kernel-mode $EXIT consumed a user-mode handler")
	}
}

func TestImageRundown_forgetsUserExitHandlers(t *testing.T) {
	env, _ := fixture()
	a := newArena(t, env)
	b1, _ := exitBlock(a, 0x4000, 1)
	b2, _ := exitBlock(a, 0x5000, 1)

	setCurMod(env, registers.User)
	wantR0(t, callLNM(t, env, serviceSysDclexh, b1), ssNormal)
	setCurMod(env, registers.Supervisor)
	wantR0(t, callLNM(t, env, serviceSysDclexh, b2), ssNormal)

	env.ImageRundown()

	if env.ExitHandlers(registers.User) != 0 || env.ExitHandlers(registers.Supervisor) != 1 {
		t.Errorf("after rundown: user %d, supervisor %d; want 0 and 1", env.ExitHandlers(registers.User), env.ExitHandlers(registers.Supervisor))
	}
}

// TestServiceSysExit_searchesInward: when the caller's mode has no exit
// handler left, $EXIT goes on to the next more privileged mode that has
// one, and calls it in that mode on that mode's stack (VAX/VMS Internals
// and Data Structures, 21.2). This is how an image's end reaches the
// command interpreter, whose handler is supervisor mode's: nothing of
// the image's stack or registers is used to get there.
func TestServiceSysExit_searchesInward(t *testing.T) {
	env, _ := fixture()
	a := newArena(t, env)
	c := env.cpu

	user1, _ := exitBlock(a, 0x4000, 1)
	user2, _ := exitBlock(a, 0x5000, 1)
	inner, innerStatus := exitBlock(a, 0x6000, 1)

	const (
		supervisorSP = 0xA000
		userSP       = 0x9000
	)

	// The command interpreter declares its handler in supervisor mode,
	// then starts an image in user mode, which declares two.
	c.SetPSL(modePSL(registers.Supervisor))
	c.SetGPR(registers.SP, supervisorSP)
	wantR0(t, callLNM(t, env, serviceSysDclexh, inner), ssNormal)

	c.SetPR(registers.SSP, supervisorSP)
	c.SetPSL(modePSL(registers.User))
	c.SetGPR(registers.SP, userSP)

	for _, b := range []uint32{user1, user2} {
		wantR0(t, callLNM(t, env, serviceSysDclexh, b), ssNormal)
	}

	// The image's handlers first, newest first, in user mode.
	for _, want := range []uint32{0x5000, 0x4000} {
		call, _, _ := exitCall(t, env, 0x2C)
		if call == nil || call.Routine != want || c.PSL().CurMod() != registers.User || c.GPR(registers.SP) != userSP {
			t.Fatalf("$EXIT call = %+v in mode %d at SP %#x, want handler %#x in user mode on the user stack",
				call, c.PSL().CurMod(), c.GPR(registers.SP), want)
		}
	}

	if got := a.readLong(innerStatus); got != 0 {
		t.Errorf("the inner mode's handler had its status stored before its turn: %#x", got)
	}

	// Then the interpreter's, in supervisor mode on the supervisor stack,
	// the image's stack pointer left in USP.
	call, _, _ := exitCall(t, env, 0x2C)
	if call == nil || call.Routine != 0x6000 || call.ArgList != inner+exhArgList {
		t.Fatalf("third $EXIT call = %+v, want the supervisor-mode handler 0x6000", call)
	}

	if psl := c.PSL(); psl.CurMod() != registers.Supervisor || psl.PrvMod() != registers.Supervisor {
		t.Errorf("the supervisor-mode handler's PSL = %08X, want current and previous mode supervisor", uint32(psl))
	}

	if c.GPR(registers.SP) != supervisorSP || c.PR(registers.USP) != userSP {
		t.Errorf("SP = %#x, USP = %#x; want the supervisor stack pointer %#x and the image's kept, %#x",
			c.GPR(registers.SP), c.PR(registers.USP), uint32(supervisorSP), uint32(userSP))
	}

	if got := a.readLong(innerStatus); got != 0x2C {
		t.Errorf("status passed to the supervisor-mode handler = %#x, want 0x2C", got)
	}

	// A handler that returned would find none left in any mode.
	if _, status, exited := exitCall(t, env, 0x2C); !exited || status != 0x2C {
		t.Errorf("last $EXIT: exited=%v status=%#x, want an exit with 0x2C", exited, status)
	}
}

// TestServiceSysExit_declaredDuringExit: an exit handler that a handler
// declares is called after the handlers that were declared when $EXIT
// came to the mode, not next: $EXIT takes the list as it stands, calls
// those, and looks again (VMS 7.1, testdata/mode210's E2: EXH1, the
// handler declared before it, then the one EXH1 declared).
func TestServiceSysExit_declaredDuringExit(t *testing.T) {
	env, _ := fixture()
	a := newArena(t, env)
	first, _ := exitBlock(a, 0x4000, 1)
	second, _ := exitBlock(a, 0x5000, 1)
	late, _ := exitBlock(a, 0x7000, 1)

	setCurMod(env, registers.User)

	for _, b := range []uint32{first, second} {
		wantR0(t, callLNM(t, env, serviceSysDclexh, b), ssNormal)
	}

	if call, _, _ := exitCall(t, env, 1); call == nil || call.Routine != 0x5000 {
		t.Fatalf("first $EXIT call = %+v, want the newest handler, 0x5000", call)
	}

	// That handler declares another. The list was taken, so the new
	// block is alone on it.
	wantR0(t, callLNM(t, env, serviceSysDclexh, late), ssNormal)

	if got := a.readLong(late + exhLink); got != 0 {
		t.Errorf("the new block's link = %#x, want 0: the list was empty", got)
	}

	// A handler already taken is no longer there to cancel.
	wantR0(t, callLNM(t, env, serviceSysCanexh, first), ssNoHandler)

	for _, want := range []uint32{0x4000, 0x7000} {
		if call, _, _ := exitCall(t, env, 1); call == nil || call.Routine != want {
			t.Fatalf("$EXIT call = %+v, want handler %#x", call, want)
		}
	}

	if _, status, exited := exitCall(t, env, 1); !exited || status != 1 {
		t.Errorf("last $EXIT: exited=%v status=%#x, want an exit with 1", exited, status)
	}
}

// TestServiceSysExit_handlerExits: an exit handler that calls $EXIT
// itself ends its mode's handlers there (VMS 7.1 ran no more of them,
// testdata/ftn86's EXITMORE), with the new status, and $EXIT goes on to
// the inner mode's: the command interpreter still hears of the image's
// end.
func TestServiceSysExit_handlerExits(t *testing.T) {
	env, _ := fixture()
	a := newArena(t, env)
	c := env.cpu

	user1, _ := exitBlock(a, 0x4000, 1)
	user2, _ := exitBlock(a, 0x5000, 1)
	inner, innerStatus := exitBlock(a, 0x6000, 1)

	c.SetPSL(modePSL(registers.Supervisor))
	c.SetGPR(registers.SP, 0xA000)
	wantR0(t, callLNM(t, env, serviceSysDclexh, inner), ssNormal)

	c.SetPR(registers.SSP, 0xA000)
	c.SetPSL(modePSL(registers.User))
	c.SetGPR(registers.SP, 0x9000)

	for _, b := range []uint32{user1, user2} {
		wantR0(t, callLNM(t, env, serviceSysDclexh, b), ssNormal)
	}

	if call, _, _ := exitCall(t, env, 1); call == nil || call.Routine != 0x5000 {
		t.Fatalf("first $EXIT call = %+v, want handler 0x5000", call)
	}

	// The handler's own call of $EXIT, deeper on the stack.
	c.SetGPR(registers.SP, 0x8F00)

	call, _, _ := exitCall(t, env, 0x44)
	if call == nil || call.Routine != 0x6000 || c.PSL().CurMod() != registers.Supervisor {
		t.Fatalf("$EXIT from the handler: call = %+v in mode %d, want the supervisor-mode handler, the other user-mode one passed over",
			call, c.PSL().CurMod())
	}

	if got := a.readLong(innerStatus); got != 0x44 {
		t.Errorf("status passed on = %#x, want the handler's, 0x44", got)
	}

	if env.ExitHandlers(registers.User) != 0 {
		t.Error("a user-mode handler is still declared after its mode's exit ended")
	}
}

// TestResumeInterpreter: the CPU goes to the command interpreter's code
// in supervisor mode from whatever mode and state an image left it in:
// a PSL made anew, the stack pointer and argument pointer the
// interpreter names, no call frame, and the user stack pointer at the
// user stack's high end.
func TestResumeInterpreter(t *testing.T) {
	env, _ := fixture()
	c := env.cpu

	// An image's leavings: user mode, the T bit and the trap enables
	// set, registers of its own, and a supervisor stack pointer that an
	// AST moved.
	psl := modePSL(registers.User) | 0xFF | 1<<27 | 1<<30
	c.SetPSL(psl)
	c.SetGPR(registers.SP, 4)
	c.SetGPR(registers.FP, 0x7F7F7F7F)
	c.SetGPR(registers.AP, 0x7F7F7F7F)
	c.SetPR(registers.SSP, 0x7FFED000)

	env.ResumeInterpreter(0x80040002, SupervisorStackTop-20, 0x80040018)

	if got := c.PSL(); got != interpreterPSL || uint32(got) != 0x02800000 {
		t.Errorf("PSL = %08X, want 02800000: supervisor mode from supervisor mode, every flag clear", uint32(got))
	}

	for reg, want := range map[registers.Reg]uint32{
		registers.SP: SupervisorStackTop - 20, registers.FP: 0, registers.AP: 0x80040018, registers.PC: 0x80040002,
	} {
		if got := c.GPR(reg); got != want {
			t.Errorf("register %d = %08X, want %08X", reg, got, want)
		}
	}

	if got := c.PR(registers.USP); got != UserStackTop {
		t.Errorf("USP = %08X, want the user stack's high end, %08X", got, uint32(UserStackTop))
	}

	// From supervisor mode itself (an AST's frame abandoned), the same.
	c.SetGPR(registers.SP, 0x7FFED000)
	c.SetGPR(registers.FP, 0x7FFED010)
	env.ResumeInterpreter(0x80040002, SupervisorStackTop-20, 0x80040018)

	if c.GPR(registers.SP) != SupervisorStackTop-20 || c.GPR(registers.FP) != 0 || c.PSL() != interpreterPSL {
		t.Errorf("from supervisor mode: SP %08X FP %08X PSL %08X", c.GPR(registers.SP), c.GPR(registers.FP), uint32(c.PSL()))
	}
}

// TestResumeIn: a command interpreter in another mode than supervisor
// (process 1's console, which is in whatever mode the operator left the
// CPU in) gets the CPU back in that mode. From user mode, the stack
// pointer it names is the user stack pointer, which isn't set to the
// user stack's high end beneath it. From kernel mode, the image's own
// stack pointer is kept in its register, as a change of mode keeps it.
func TestResumeIn(t *testing.T) {
	env, _ := fixture()
	c := env.cpu

	// An image ended in user mode, and its starter was in user mode too.
	c.SetPSL(modePSL(registers.User) | 0x1F)
	c.SetGPR(registers.SP, 4)
	c.SetGPR(registers.FP, 0x7F7F7F7F)

	env.ResumeIn(registers.User, 0x80040002, UserStackTop-64, 0)

	if got := uint32(c.PSL()); got != 0x03C00000 {
		t.Errorf("PSL = %08X, want 03C00000: user mode from user mode, every flag clear", got)
	}

	if sp, fp, pc := c.GPR(registers.SP), c.GPR(registers.FP), c.GPR(registers.PC); sp != UserStackTop-64 || fp != 0 || pc != 0x80040002 {
		t.Errorf("SP %08X FP %08X PC %08X; want %08X, 0, 80040002", sp, fp, pc, uint32(UserStackTop-64))
	}

	// An image ended in user mode, and its starter was in kernel mode.
	c.SetPSL(modePSL(registers.User) | 0x1F)
	c.SetGPR(registers.SP, 0x7FDFF000)
	c.SetPR(registers.KSP, 0x80021F00)

	env.ResumeIn(registers.Kernel, 0x80040002, 0x80021FFC, 0)

	if got := uint32(c.PSL()); got != 0 {
		t.Errorf("PSL = %08X, want 00000000: kernel mode from kernel mode", got)
	}

	if sp, usp := c.GPR(registers.SP), c.PR(registers.USP); sp != 0x80021FFC || usp != UserStackTop {
		t.Errorf("SP %08X USP %08X; want 80021FFC and the user stack's high end, %08X", sp, usp, uint32(UserStackTop))
	}
}

// TestExitRequest: a shim that makes its caller exit has $EXIT called
// with the status on the caller's stack, the argument list written
// below the stack pointer. With no stack to write, the image ends with
// the status and no call.
func TestExitRequest(t *testing.T) {
	env, _ := fixture()
	c := env.cpu

	c.SetGPR(registers.SP, 0x6002) // not longword aligned

	var call *CallRequest

	if err := env.ExitRequest(0x2C); !errors.As(err, &call) {
		t.Fatalf("ExitRequest returned %v, want a call", err)
	}

	count, _ := env.mem.LoadLongword(c, call.ArgList)
	status, _ := env.mem.LoadLongword(c, call.ArgList+4)

	if call.Routine != exitEntryAddr || call.ArgList != 0x5FF8 || c.GPR(registers.SP) != 0x5FF8 || count != 1 || status != 0x2C {
		t.Errorf("the call: routine %08X, arguments at %08X (SP %08X): count %d, status %08X; want $EXIT's, 5FF8, 1, 0000002C",
			call.Routine, call.ArgList, c.GPR(registers.SP), count, status)
	}

	// A stack pointer that names no memory.
	c.SetGPR(registers.SP, 0xFFFFFF00)
	env.Process.ExitStatus = 1

	if err := env.ExitRequest(0x2C); !errors.Is(err, ErrExit) || env.Process.ExitStatus != 0x2C {
		t.Errorf("with no stack: %v, exit status %08X; want ErrExit and 0000002C", err, env.Process.ExitStatus)
	}

	if got := c.GPR(registers.SP); got != 0xFFFFFF00 {
		t.Errorf("with no stack: SP moved to %08X", got)
	}
}

// TestExitDeletesProcess: an exit that finds no handler from executive
// or kernel mode, and $DELPRC of the process itself, end the process
// with its image, in any process but process 1 (ExitDeletesProcess). An
// exit from user or supervisor mode ends the image only: under a command
// interpreter its handler is found first.
func TestExitDeletesProcess(t *testing.T) {
	const otherPID = 0x00010305

	for _, tc := range []struct {
		name string
		mode registers.AccessMode
		pid  uint32
		want bool
	}{
		{"user", registers.User, otherPID, false},
		{"supervisor", registers.Supervisor, otherPID, false},
		{"executive", registers.Executive, otherPID, true},
		{"kernel", registers.Kernel, otherPID, true},
		{"process 1, executive", registers.Executive, 0, false},
		{"process 1, kernel", registers.Kernel, 0, false},
	} {
		t.Run("$EXIT, "+tc.name, func(t *testing.T) {
			env, _ := fixture()
			if tc.pid != 0 {
				env.Process.PID = tc.pid
			}

			setCurMod(env, tc.mode)

			if _, _, exited := exitCall(t, env, 1); !exited {
				t.Fatal("$EXIT with no handler didn't end the image")
			}

			if got := env.ExitDeletesProcess(); got != tc.want {
				t.Errorf("ExitDeletesProcess = %v, want %v", got, tc.want)
			}
		})
	}

	// An executive-mode handler is called first, and the exit that
	// follows it, from executive mode, is the process's end: the book's
	// example (21.2.2, step 4).
	t.Run("after an executive-mode handler", func(t *testing.T) {
		env, _ := fixture()
		env.Process.PID = otherPID
		a := newArena(t, env)
		b, _ := exitBlock(a, 0x4000, 1)

		setCurMod(env, registers.Executive)
		wantR0(t, callLNM(t, env, serviceSysDclexh, b), ssNormal)
		setCurMod(env, registers.User)

		if call, _, _ := exitCall(t, env, 1); call == nil || call.Routine != 0x4000 {
			t.Fatalf("$EXIT = %+v, want the executive-mode handler's call", call)
		}

		if env.ExitDeletesProcess() {
			t.Error("the process is to be deleted with a handler still running")
		}

		if _, _, exited := exitCall(t, env, 1); !exited || !env.ExitDeletesProcess() {
			t.Errorf("the handler's return: exited=%v, deletes=%v; want both", exited, env.ExitDeletesProcess())
		}
	})

	for name, pid := range map[string]uint32{"another process": otherPID, "process 1": 0} {
		t.Run("$DELPRC of itself, "+name, func(t *testing.T) {
			env, _ := fixture()
			if pid != 0 {
				env.Process.PID = pid
			}

			setCurMod(env, registers.User)

			if _, err := serviceSysDelprc(env, nil); !errors.Is(err, ErrExit) {
				t.Fatalf("$DELPRC = %v, want ErrExit", err)
			}

			if got, want := env.ExitDeletesProcess(), pid != 0; got != want {
				t.Errorf("ExitDeletesProcess = %v, want %v", got, want)
			}
		})
	}
}

// TestResumeInterpreter_innerStacks: the kernel and executive stack
// pointers go back to where the process began with them, so that the
// frames of a routine that an image left running in one of those modes
// cost the process nothing. Process 1's, which are VMINIT's, are left.
func TestResumeInterpreter_innerStacks(t *testing.T) {
	env, _ := fixture()
	c := env.cpu

	env.Stacks = &ProcessStacks{KSP: 0x80021FFC, ESP: 0x800233FC, Base: 0x80020000}

	// An image ended inside its $CMKRNL routine, which $CMEXEC's routine
	// had called.
	c.SetPSL(modePSL(registers.Kernel))
	c.SetGPR(registers.SP, 0x80021F40)
	c.SetPR(registers.ESP, 0x80023300)

	env.ResumeInterpreter(0x80040002, SupervisorStackTop-20, 0x80040018)

	if k, e := c.PR(registers.KSP), c.PR(registers.ESP); k != 0x80021FFC || e != 0x800233FC {
		t.Errorf("KSP = %08X, ESP = %08X; want 80021FFC and 800233FC, as the process began", k, e)
	}

	if c.PSL() != interpreterPSL || c.GPR(registers.SP) != SupervisorStackTop-20 {
		t.Errorf("PSL %08X SP %08X: not the interpreter's", uint32(c.PSL()), c.GPR(registers.SP))
	}

	// Process 1's stacks have no pool run (Base 0).
	env.Stacks = &ProcessStacks{KSP: 0x80021FFC, ESP: 0x800233FC}
	c.SetPR(registers.KSP, 0x80021F40)
	c.SetPR(registers.ESP, 0x80023300)

	env.ResumeInterpreter(0x80040002, SupervisorStackTop-20, 0x80040018)

	if k, e := c.PR(registers.KSP), c.PR(registers.ESP); k != 0x80021F40 || e != 0x80023300 {
		t.Errorf("process 1: KSP = %08X, ESP = %08X; want them left", k, e)
	}
}

// TestImageRundown_clearsWakePending: a wakeup that the image never took
// isn't the next image's (VAX/VMS Internals and Data Structures, 21.3.1,
// step 23).
func TestImageRundown_clearsWakePending(t *testing.T) {
	env, _ := fixture()
	env.Process.WakePending = true

	env.ImageRundown()

	if env.Process.WakePending {
		t.Error("the wake pending flag outlived the image")
	}
}
