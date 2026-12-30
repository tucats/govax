package corevms

import (
	"errors"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/cpu"
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/vmsdef"
)

// astFixture returns an Environment ready to deliver ASTs: the CPU in
// mode at IPL 0 with a stack at 0x9000, and a SYS$CLRAST stub (the XFC
// an AST routine returns to) at a low address, since the test memory
// doesn't reach the real P1 vector at 0x7FFE....
func astFixture(t *testing.T, mode registers.AccessMode) *Environment {
	t.Helper()

	env, _ := fixture()

	saved := astExitAddr
	astExitAddr = 0x8000

	t.Cleanup(func() { astExitAddr = saved })

	if err := env.mem.StoreWord(env.cpu, astExitAddr, xfcP1VectorWord); err != nil {
		t.Fatal(err)
	}

	env.cpu.SetPSL(modePSL(mode))
	env.cpu.SetGPR(registers.SP, 0x9000)

	return env
}

// modePSL is a PSL of all zeros but its current mode and its previous
// mode, the same one: a PSL that REI would restore.
func modePSL(mode registers.AccessMode) registers.PSL {
	var psl registers.PSL

	psl.SetCurMod(mode)
	psl.SetPrvMod(mode)

	return psl
}

// wantNoAST checks NextAST declines to deliver anything.
func wantNoAST(t *testing.T, env *Environment, why string) {
	t.Helper()

	if _, _, _, ok, err := env.NextAST(); ok || err != nil {
		t.Errorf("%s: NextAST delivered (ok=%v, err=%v), want nothing", why, ok, err)
	}
}

func TestServiceSysDclastQueues(t *testing.T) {
	env := astFixture(t, registers.Supervisor)

	// acmode is maximized with the caller's mode: kernel (0) becomes
	// supervisor; user (3) stays user.
	wantR0(t, callLNM(t, env, serviceSysDclast, 0x1000, 7, 0), ssNormal)
	wantR0(t, callLNM(t, env, serviceSysDclast, 0x2000, 8, 3), ssNormal)
	wantR0(t, callLNM(t, env, serviceSysDclast, 0x3000), ssNormal) // astprm and acmode omitted

	want := []astRequest{{routine: 0x1000, param: 7, mode: 2, charged: true}, {routine: 0x2000, param: 8, mode: 3, charged: true}, {routine: 0x3000, mode: 2, charged: true}}
	for i, w := range want {
		if got := env.Process.ast.queue[i]; got != w {
			t.Errorf("queue[%d] = %+v, want %+v", i, got, w)
		}
	}
}

// TestNextASTDelivers: NextAST pushes the AST frame, marks the AST
// active, and returns the routine, argument list, and exit address.
func TestNextASTDelivers(t *testing.T) {
	env := astFixture(t, registers.User)
	c := env.cpu

	c.SetGPR(registers.R0, 0xAAAA)
	c.SetGPR(registers.R1, 0xBBBB)
	c.SetGPR(registers.PC, 0x4321)

	psl := c.PSL()
	psl.SetZ(true)
	c.SetPSL(psl)

	env.queueAST(0x1000, 0x55, uint32(registers.User))

	routine, argList, returnPC, ok, err := env.NextAST()
	if err != nil || !ok {
		t.Fatalf("NextAST: ok=%v err=%v, want an AST", ok, err)
	}

	if routine != 0x1000 || returnPC != astExitAddr {
		t.Errorf("routine=%#x returnPC=%#x, want 0x1000 and %#x", routine, returnPC, astExitAddr)
	}

	if argList != 0x9000-astFrameSize || c.GPR(registers.SP) != argList {
		t.Errorf("argList=%#x SP=%#x, want both %#x", argList, c.GPR(registers.SP), 0x9000-astFrameSize)
	}

	// count, astprm, R0, R1, PC, PSL.
	for i, want := range []uint32{5, 0x55, 0xAAAA, 0xBBBB, 0x4321, uint32(psl)} {
		got, _ := env.mem.LoadLongword(c, argList+uint32(i)*4)
		if got != want {
			t.Errorf("frame[%d] = %#x, want %#x", i, got, want)
		}
	}

	if env.PendingASTs() != 0 || !env.Process.ast.active[registers.User] {
		t.Errorf("after delivery: %d queued, active=%v; want 0 and active", env.PendingASTs(), env.Process.ast.active[registers.User])
	}

	// A second AST of the same mode waits for the first to finish.
	env.queueAST(0x2000, 0, uint32(registers.User))
	wantNoAST(t, env, "an AST already active in this mode")
}

// TestServiceSysClrastRestores: the AST exit puts back what NextAST
// saved, as the routine's RET would reach it: SP at the frame.
func TestServiceSysClrastRestores(t *testing.T) {
	env := astFixture(t, registers.User)
	c := env.cpu

	c.SetGPR(registers.R0, 0xAAAA)
	c.SetGPR(registers.R1, 0xBBBB)
	c.SetGPR(registers.PC, 0x4321)

	psl := c.PSL()
	psl.SetN(true)
	c.SetPSL(psl)

	env.queueAST(0x1000, 0, uint32(registers.User))

	if _, _, _, ok, _ := env.NextAST(); !ok {
		t.Fatal("NextAST delivered nothing")
	}

	// The AST routine runs and clobbers everything.
	c.SetGPR(registers.R0, 1)
	c.SetGPR(registers.R1, 2)
	c.SetGPR(registers.PC, astExitAddr+2)
	c.SetPSL(modePSL(registers.User))

	r0 := callLNM(t, env, serviceSysClrast)

	if r0 != 0xAAAA || c.GPR(registers.R1) != 0xBBBB || c.GPR(registers.PC) != 0x4321 || c.PSL() != psl {
		t.Errorf("restored R0=%#x R1=%#x PC=%#x PSL=%#x; want 0xAAAA 0xBBBB 0x4321 %#x",
			r0, c.GPR(registers.R1), c.GPR(registers.PC), uint32(c.PSL()), uint32(psl))
	}

	if c.GPR(registers.SP) != 0x9000 {
		t.Errorf("SP = %#x, want 0x9000: the frame removed", c.GPR(registers.SP))
	}

	if env.Process.ast.active[registers.User] {
		t.Error("the AST is still active after its exit")
	}
}

// TestServiceSysClrastNotAnAST: reached with no AST active, or with SP
// somewhere other than the AST's frame, the exit changes nothing.
func TestServiceSysClrastNotAnAST(t *testing.T) {
	env := astFixture(t, registers.User)
	c := env.cpu

	c.SetGPR(registers.R1, 0x77)
	wantR0(t, callLNM(t, env, serviceSysClrast), ssNormal)

	env.queueAST(0x1000, 0, uint32(registers.User))
	env.NextAST()
	c.SetGPR(registers.SP, c.GPR(registers.SP)-4) // unbalanced stack

	wantR0(t, callLNM(t, env, serviceSysClrast), ssNormal)

	if c.GPR(registers.R1) != 0x77 || !env.Process.ast.active[registers.User] {
		t.Errorf("R1=%#x active=%v; want nothing restored and the AST still active", c.GPR(registers.R1), env.Process.ast.active[registers.User])
	}
}

// TestServiceSysClrastRefusesPSL: the AST exit goes back to the PSL in
// the AST's frame, which is on the AST's own stack and so the program's
// to write. A PSL that REI wouldn't restore is a reserved operand fault,
// as VMS's REI makes it, and nothing of it reaches the CPU: not a more
// privileged mode, and not an interrupt priority level above 0, which in
// a user's process shut out its ASTs and stopped the system when the
// scheduler next loaded the process (docs/planning/PHASE-209 - a
// process's failure.md, subtask 5).
func TestServiceSysClrastRefusesPSL(t *testing.T) {
	user := modePSL(registers.User)

	raised := user
	raised.SetIPL(31)

	previous := user
	previous.SetPrvMod(registers.Kernel)

	cases := []struct {
		name string
		psl  registers.PSL
	}{
		{"kernel mode", modePSL(registers.Kernel)},
		{"IPL 31", raised},
		{"a previous mode more privileged than the current", previous},
		{"must-be-zero bits", user | 0x3000FF00},
		{"what the random test found", 0x3BDFFFFC},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := astFixture(t, registers.User)
			c := env.cpu

			c.SetGPR(registers.R0, 0xAAAA)
			c.SetGPR(registers.R1, 0xBBBB)
			env.queueAST(0x1000, 0, uint32(registers.User))

			_, argList, _, _, _ := env.NextAST() //nolint:dogsled

			c.SetGPR(registers.R0, 1)
			c.SetGPR(registers.R1, 2)
			putLongword(t, env, argList+20, uint32(tc.psl))

			before := c.PSL()
			_, err := serviceSysClrast(env, nil)

			var fault *cpu.Fault
			if !errors.As(err, &fault) || fault.Code != cpu.ExcReservedOp {
				t.Fatalf("the AST exit returned %v, want a reserved operand fault", err)
			}

			if c.PSL() != before {
				t.Errorf("PSL = %#x, want it unchanged, %#x", uint32(c.PSL()), uint32(before))
			}

			// The AST is over; R0 and R1 are the interrupted code's; the
			// frame's PC and PSL are left on the stack.
			if env.Process.ast.active[registers.User] {
				t.Error("the AST is still active")
			}

			if c.GPR(registers.R0) != 0xAAAA || c.GPR(registers.R1) != 0xBBBB || c.GPR(registers.SP) != argList+16 {
				t.Errorf("R0=%#x R1=%#x SP=%#x; want 0xAAAA, 0xBBBB, and SP at the frame's PC, %#x",
					c.GPR(registers.R0), c.GPR(registers.R1), c.GPR(registers.SP), argList+16)
			}
		})
	}
}

// TestClrastReachedWithoutArgumentList: SystemService doesn't read an
// argument list for SYS$CLRAST — AP is the interrupted code's, and may
// point anywhere.
func TestClrastReachedWithoutArgumentList(t *testing.T) {
	env := astFixture(t, registers.User)
	env.cpu.SetGPR(registers.AP, 0x7FFFFFF0) // unreadable

	var clrast uint32

	for _, e := range vmsdef.P1VectorTable {
		if e.Name == "SYS$CLRAST" {
			clrast = e.Addr
		}
	}

	r0, handled, err := env.SystemService(clrast)
	if !handled || err != nil || r0 != ssNormal {
		t.Errorf("SystemService(SYS$CLRAST) = %#x, %v, %v; want SS$_NORMAL, handled, no error", r0, handled, err)
	}
}

func TestNextASTConditions(t *testing.T) {
	env := astFixture(t, registers.Supervisor)
	c := env.cpu
	p := env.Process

	wantNoAST(t, env, "nothing queued")

	// Queued for a less privileged mode: a user AST doesn't run in
	// supervisor mode. (A more privileged mode's does, by switching mode:
	// TestNextASTSwitchesMode.)
	env.queueAST(0x1000, 0, uint32(registers.User))
	wantNoAST(t, env, "only a less privileged mode's AST queued")

	env.queueAST(0x2000, 0, uint32(registers.Supervisor))

	// IPL 2 or above.
	psl := c.PSL()
	psl.SetIPL(2)
	c.SetPSL(psl)
	wantNoAST(t, env, "IPL 2")

	// On the interrupt stack.
	psl.SetIPL(0)
	psl.SetIS(true)
	c.SetPSL(psl)
	wantNoAST(t, env, "on the interrupt stack")

	psl.SetIS(false)
	c.SetPSL(psl)

	// Disabled in this mode.
	p.ast.enabled[registers.Supervisor] = false

	wantNoAST(t, env, "ASTs disabled in supervisor mode")

	p.ast.enabled[registers.Supervisor] = true

	// A more privileged mode disabled, with nothing queued for it, holds
	// nothing back (TestNextASTQueueHead has the cases where it does).
	p.ast.enabled[registers.Executive] = false

	// Now it goes: the supervisor AST, the queue's head in mode order,
	// though the user AST was queued first.
	routine, _, _, ok, err := env.NextAST()
	if !ok || err != nil || routine != 0x2000 {
		t.Fatalf("NextAST = %#x, %v, %v; want the supervisor AST", routine, ok, err)
	}

	if env.PendingASTs() != 1 {
		t.Errorf("%d ASTs left, want the user one", env.PendingASTs())
	}
}

// TestNextASTSwitchesMode: a kernel AST interrupts user-mode code by
// switching the CPU into kernel mode, on the kernel stack, with the
// user-mode PSL in the frame; the AST exit switches back.
func TestNextASTSwitchesMode(t *testing.T) {
	env := astFixture(t, registers.User) // SP 0x9000
	c := env.cpu

	const ksp = 0x7000

	c.SetPR(registers.KSP, ksp)
	c.SetGPR(registers.PC, 0x4321)

	userPSL := c.PSL()
	userPSL.SetN(true)
	userPSL.SetPrvMod(registers.User)
	c.SetPSL(userPSL)

	env.queueAST(0x1000, 0x42, uint32(registers.Kernel))

	routine, argList, _, ok, err := env.NextAST()
	if !ok || err != nil || routine != 0x1000 {
		t.Fatalf("NextAST = %#x, %v, %v; want the kernel AST", routine, ok, err)
	}

	psl := c.PSL()
	if psl.CurMod() != registers.Kernel || psl.PrvMod() != registers.User {
		t.Errorf("during the AST: mode %v, previous mode %v; want kernel, user", psl.CurMod(), psl.PrvMod())
	}

	if c.PR(registers.USP) != 0x9000 || argList != ksp-astFrameSize || c.GPR(registers.SP) != argList {
		t.Errorf("USP=%#x, SP=%#x, frame at %#x; want USP 0x9000 and the frame on the kernel stack at %#x",
			c.PR(registers.USP), c.GPR(registers.SP), argList, ksp-astFrameSize)
	}

	if got, _ := env.mem.LoadLongword(c, argList+20); registers.PSL(got) != userPSL {
		t.Errorf("frame's PSL = %#x, want the interrupted user PSL %#x", got, uint32(userPSL))
	}

	// The routine runs in kernel mode, then returns through the AST exit.
	c.SetGPR(registers.PC, astExitAddr+2)
	c.SetGPR(registers.R1, 0)
	callLNM(t, env, serviceSysClrast)

	if c.PSL() != userPSL || c.GPR(registers.PC) != 0x4321 || c.GPR(registers.SP) != 0x9000 {
		t.Errorf("after the AST: PSL=%#x PC=%#x SP=%#x; want %#x, 0x4321, 0x9000",
			uint32(c.PSL()), c.GPR(registers.PC), c.GPR(registers.SP), uint32(userPSL))
	}

	if c.PR(registers.KSP) != ksp {
		t.Errorf("KSP = %#x, want %#x: the kernel stack back where it was", c.PR(registers.KSP), ksp)
	}

	if env.Process.ast.active[registers.Kernel] {
		t.Error("the kernel AST is still active")
	}
}

// TestNextASTMostPrivilegedFirst: of the ASTs that can run, the most
// privileged mode's goes first, even if it was queued later.
func TestNextASTMostPrivilegedFirst(t *testing.T) {
	env := astFixture(t, registers.User)
	env.cpu.SetPR(registers.ESP, 0x7000)

	env.queueAST(0x1000, 0, uint32(registers.User))
	env.queueAST(0x2000, 0, uint32(registers.Executive))

	if routine, _, _, ok, _ := env.NextAST(); !ok || routine != 0x2000 || env.cpu.PSL().CurMod() != registers.Executive {
		t.Errorf("NextAST = %#x (ok=%v) in mode %v, want the executive AST first", routine, ok, env.cpu.PSL().CurMod())
	}

	// The user AST can't interrupt the executive-mode AST routine.
	wantNoAST(t, env, "a user AST while an executive AST runs")
}

// TestNextASTQueueHead: only the queue's first AST, in mode order, is
// looked at (VAX/VMS Internals and Data Structures, 7.3.1, step 3): one
// that can't run holds back the less privileged ASTs behind it, and a
// mode with nothing queued holds back nothing, its ASTs enabled or not.
func TestNextASTQueueHead(t *testing.T) {
	env := astFixture(t, registers.User)
	p := env.Process

	// Supervisor ASTs disabled, none queued: the user AST runs.
	p.ast.enabled[registers.Supervisor] = false

	env.queueAST(0x1000, 0, uint32(registers.User))

	if routine, _, _, ok, _ := env.NextAST(); !ok || routine != 0x1000 {
		t.Fatalf("NextAST = %#x (ok=%v), want the user AST: supervisor mode has nothing queued", routine, ok)
	}

	p.ast.active[registers.User] = false
	env.cpu.SetGPR(registers.SP, 0x9000)

	// A supervisor AST queued while its mode is disabled is the head, and
	// keeps the user AST queued after it from running.
	env.queueAST(0x2000, 0, uint32(registers.User))
	env.queueAST(0x3000, 0, uint32(registers.Supervisor))
	wantNoAST(t, env, "the head, a supervisor AST, disabled")

	// Enabled, the supervisor AST runs first, and while it's active the
	// user AST still waits behind nothing that can run.
	p.ast.enabled[registers.Supervisor] = true
	env.cpu.SetPR(registers.SSP, 0x7000)

	if routine, _, _, ok, _ := env.NextAST(); !ok || routine != 0x3000 {
		t.Fatalf("NextAST = %#x (ok=%v), want the supervisor AST", routine, ok)
	}

	// An AST of a mode already running one is the head and can't run:
	// another supervisor AST, queued before a user one, in user mode
	// (the supervisor routine having dropped to user mode, say).
	env.queueAST(0x4000, 0, uint32(registers.Supervisor))
	env.cpu.SetPSL(modePSL(registers.User))
	wantNoAST(t, env, "the head's mode has an AST running")
}

// TestNextASTModeSwitchFailure: if the frame can't be pushed on the
// inner mode's stack, delivery fails and the CPU is left in its own mode
// on its own stack.
func TestNextASTModeSwitchFailure(t *testing.T) {
	env := astFixture(t, registers.User)
	c := env.cpu
	c.SetPR(registers.KSP, badAddr)

	before := c.PSL()

	env.queueAST(0x1000, 0, uint32(registers.Kernel))

	if _, _, _, ok, err := env.NextAST(); ok || err == nil {
		t.Fatalf("NextAST: ok=%v err=%v, want an error", ok, err)
	}

	if c.PSL() != before || c.GPR(registers.SP) != 0x9000 || c.PR(registers.KSP) != badAddr {
		t.Errorf("after the failure: PSL=%#x SP=%#x KSP=%#x; want %#x, 0x9000, KSP unchanged",
			uint32(c.PSL()), c.GPR(registers.SP), c.PR(registers.KSP), uint32(before))
	}

	if env.PendingASTs() != 1 || env.Process.ast.active[registers.Kernel] {
		t.Error("the undelivered AST should still be queued and not active")
	}
}

// TestServiceSysClrastLowersButNeverRaises: an inner mode's AST exit goes
// back to the less privileged mode it interrupted (lowering privilege is
// harmless, as with REI), but a forged frame asking for a mode more
// privileged than the AST's is refused.
func TestServiceSysClrastLowersButNeverRaises(t *testing.T) {
	env := astFixture(t, registers.Supervisor)
	c := env.cpu
	c.SetPR(registers.ESP, 0x7000)

	env.queueAST(0x1000, 0, uint32(registers.Executive))

	_, argList, _, _, _ := env.NextAST() //nolint:dogsled

	putLongword(t, env, argList+20, uint32(modePSL(registers.Kernel))) // forged

	var fault *cpu.Fault
	if _, err := serviceSysClrast(env, nil); !errors.As(err, &fault) || fault.Code != cpu.ExcReservedOp {
		t.Fatalf("the AST exit returned %v, want a reserved operand fault", err)
	}

	if c.PSL().CurMod() != registers.Executive {
		t.Errorf("mode after a forged kernel PSL = %v, want executive (the AST's)", c.PSL().CurMod())
	}

	// The same AST with the frame as it was pushed goes back to
	// supervisor mode.
	env = astFixture(t, registers.Supervisor)
	c = env.cpu
	c.SetPR(registers.ESP, 0x7000)

	env.queueAST(0x1000, 0, uint32(registers.Executive))
	env.NextAST()
	callLNM(t, env, serviceSysClrast)

	if c.PSL().CurMod() != registers.Supervisor {
		t.Errorf("mode after the AST exit = %v, want supervisor (the interrupted mode)", c.PSL().CurMod())
	}
}

func TestNextASTInOrder(t *testing.T) {
	env := astFixture(t, registers.User)

	for _, r := range []uint32{0x1000, 0x2000, 0x3000} {
		env.queueAST(r, 0, uint32(registers.User))
	}

	for _, want := range []uint32{0x1000, 0x2000, 0x3000} {
		routine, _, _, ok, _ := env.NextAST()
		if !ok || routine != want {
			t.Fatalf("NextAST = %#x (ok=%v), want %#x", routine, ok, want)
		}

		callLNM(t, env, serviceSysClrast) // the routine returns
	}
}

func TestNextASTErrors(t *testing.T) {
	// No stub to return through.
	env := astFixture(t, registers.User)
	putLongword(t, env, astExitAddr, 0)
	env.queueAST(0x1000, 0, uint32(registers.User))

	if _, _, _, ok, err := env.NextAST(); ok || err == nil || !strings.Contains(err.Error(), ".P1VECTOR") {
		t.Errorf("NextAST without the stub: ok=%v err=%v, want a .P1VECTOR error", ok, err)
	}

	// A stack that can't take the frame: SP is left alone.
	env = astFixture(t, registers.User)
	env.cpu.SetGPR(registers.SP, 0x7FFFFFF0)
	env.queueAST(0x1000, 0, uint32(registers.User))

	if _, _, _, ok, err := env.NextAST(); ok || err == nil {
		t.Errorf("NextAST with a bad stack: ok=%v err=%v, want an error", ok, err)
	}

	if env.cpu.GPR(registers.SP) != 0x7FFFFFF0 {
		t.Errorf("SP = %#x after a failed push, want it unchanged", env.cpu.GPR(registers.SP))
	}
}

func TestServiceSysSetast(t *testing.T) {
	env := astFixture(t, registers.User)
	p := env.Process

	// Enabled to start with; each call reports the previous state.
	wantR0(t, callLNM(t, env, serviceSysSetast, 0), ssWasSet)
	wantR0(t, callLNM(t, env, serviceSysSetast, 0), ssWasClr)

	env.queueAST(0x1000, 0, uint32(registers.User))
	wantNoAST(t, env, "ASTs disabled")

	// Only the low byte counts: 0x100 disables.
	wantR0(t, callLNM(t, env, serviceSysSetast, 0x100), ssWasClr)
	wantR0(t, callLNM(t, env, serviceSysSetast, 1), ssWasClr)

	if _, _, _, ok, _ := env.NextAST(); !ok {
		t.Error("the queued AST wasn't delivered once ASTs were enabled again")
	}

	// Only the caller's mode is affected.
	for m, on := range p.ast.enabled {
		if !on {
			t.Errorf("mode %d disabled, want only user mode touched and re-enabled", m)
		}
	}
}

func TestASTImageRundown(t *testing.T) {
	env := astFixture(t, registers.User)
	p := env.Process

	env.queueAST(0x1000, 0, uint32(registers.User))
	env.queueAST(0x2000, 0, uint32(registers.Kernel))

	p.ast.enabled[registers.User] = false
	p.ast.active[registers.User] = true

	env.ImageRundown()

	if env.PendingASTs() != 1 || p.ast.queue[0].mode != uint32(registers.Kernel) {
		t.Errorf("queue after rundown = %+v, want just the kernel AST", p.ast.queue)
	}

	if !p.ast.enabled[registers.User] || p.ast.active[registers.User] {
		t.Error("user mode not reset to ASTs enabled, none active")
	}
}

// TestSetimrQueuesAST: an expiring $SETIMR timer with an astadr queues
// an AST for it, in the caller's mode, with reqidt as the parameter —
// as well as setting its event flag.
func TestSetimrQueuesAST(t *testing.T) {
	env := astFixture(t, registers.Supervisor)
	a := newArena(t, env)
	now := fakeClock(env)

	wantR0(t, callLNM(t, env, serviceSysSetimr, 4, a.quad(-10*ms), 0x1000, 42), ssNormal)

	*now += 9 * ms

	env.expireTimers()

	if env.PendingASTs() != 0 {
		t.Fatal("AST queued before the timer expired")
	}

	*now += ms

	env.expireTimers()

	if env.PendingASTs() != 1 || env.Process.ast.queue[0] != (astRequest{routine: 0x1000, param: 42, mode: uint32(registers.Supervisor), charged: true}) {
		t.Fatalf("queue = %+v, want the timer's AST (0x1000, reqidt 42, supervisor)", env.Process.ast.queue)
	}

	if !flagSet(env, 4) {
		t.Error("the timer's event flag isn't set")
	}

	// NextAST also expires timers, without an event-flag service.
	wantR0(t, callLNM(t, env, serviceSysSetimr, 5, a.quad(-10*ms), 0x2000, 43), ssNormal)
	*now += 10 * ms

	env.Process.ast.queue = nil

	if routine, _, _, ok, _ := env.NextAST(); !ok || routine != 0x2000 {
		t.Errorf("NextAST after expiry = %#x (ok=%v), want the timer's AST 0x2000", routine, ok)
	}
}

// TestNoASTForCancelledTimers: a timer cancelled by $CANTIM or by image
// rundown never queues its AST; one without an astadr never does either.
func TestNoASTForCancelledTimers(t *testing.T) {
	env := astFixture(t, registers.User)
	a := newArena(t, env)
	now := fakeClock(env)

	callLNM(t, env, serviceSysSetimr, 1, a.quad(-ms), 0x1000, 7)
	callLNM(t, env, serviceSysCantim, 7)
	callLNM(t, env, serviceSysSetimr, 2, a.quad(-ms), 0x1000, 8)
	env.ImageRundown()
	callLNM(t, env, serviceSysSetimr, 3, a.quad(-ms)) // no astadr

	*now += 10 * ms

	env.expireTimers()

	if env.PendingASTs() != 0 {
		t.Errorf("%d ASTs queued, want none", env.PendingASTs())
	}
}

// TestSetimrASTWithoutCluster: a timer on a flag in a common cluster the
// process has since disassociated sets no flag, but still queues its AST.
func TestSetimrASTWithoutCluster(t *testing.T) {
	env := astFixture(t, registers.User)
	a := newArena(t, env)
	now := fakeClock(env)

	wantR0(t, callLNM(t, env, serviceSysAscefc, 64, a.desc("TIMERS"), 0, 0), ssNormal)
	wantR0(t, callLNM(t, env, serviceSysSetimr, 64, a.quad(-ms), 0x1000, 9), ssNormal)
	wantR0(t, callLNM(t, env, serviceSysDacefc, 64), ssNormal)

	*now += ms

	env.expireTimers()

	if env.PendingASTs() != 1 {
		t.Errorf("%d ASTs queued, want the timer's", env.PendingASTs())
	}
}

// TestHiberInterruptedByTimerAST is the classic VMS pattern, driven by
// hand: $SETIMR with an AST, then $HIBER. The AST is delivered between
// $HIBER's retries, its routine calls $WAKE, and after the AST exit the
// retried $HIBER returns.
func TestHiberInterruptedByTimerAST(t *testing.T) {
	env := astFixture(t, registers.User)
	a := newArena(t, env)
	now := fakeClock(env)
	c := env.cpu

	wantR0(t, callLNM(t, env, serviceSysSetimr, 0, a.quad(-5*ms), 0x1000, 1), ssNormal)

	const hiberXFC = 0x6002

	c.SetGPR(registers.PC, hiberXFC) // parked on $HIBER's XFC

	if hiber(t, env) {
		t.Fatal("$HIBER returned before the timer")
	}

	if _, _, _, ok, _ := env.NextAST(); ok {
		t.Fatal("an AST was delivered before the timer expired")
	}

	*now += 5 * ms

	routine, _, _, ok, err := env.NextAST()
	if !ok || err != nil || routine != 0x1000 {
		t.Fatalf("NextAST = %#x, %v, %v; want the timer's AST", routine, ok, err)
	}

	// The AST routine wakes the process, then returns.
	callLNM(t, env, serviceSysWake)
	c.SetGPR(registers.PC, astExitAddr+2)
	callLNM(t, env, serviceSysClrast)

	if c.GPR(registers.PC) != hiberXFC {
		t.Fatalf("PC after the AST = %#x, want $HIBER's XFC %#x", c.GPR(registers.PC), hiberXFC)
	}

	if !hiber(t, env) {
		t.Error("the retried $HIBER is still waiting after the AST's $WAKE")
	}
}

func TestGetjpiQueuesAST(t *testing.T) {
	env := astFixture(t, registers.Executive)
	a := newArena(t, env)
	buf := a.alloc(4)
	itmlst := a.items(item{code: jpiCode(t, "JPI$_PID"), buflen: 4, buf: buf})

	wantR0(t, callLNM(t, env, serviceSysGetjpi, 0, 0, 0, itmlst, 0, 0x1000, 0x55), ssNormal)

	if env.PendingASTs() != 1 || env.Process.ast.queue[0] != (astRequest{routine: 0x1000, param: 0x55, mode: uint32(registers.Executive), charged: true}) {
		t.Fatalf("queue = %+v, want (0x1000, astprm 0x55, executive)", env.Process.ast.queue)
	}

	// A request that fails in its items still completes, with its AST.
	bad := a.items(item{code: 0xFFFF, buflen: 4, buf: buf})
	wantR0(t, callLNM(t, env, serviceSysGetjpi, 0, 0, 0, bad, 0, 0x1000, 0x56), ssBadParam)

	if env.PendingASTs() != 2 {
		t.Errorf("%d ASTs after a BADPARAM request, want 2", env.PendingASTs())
	}

	// One rejected before it starts doesn't; nor does one without astadr.
	wantR0(t, callLNM(t, env, serviceSysGetjpi, 200, 0, 0, itmlst, 0, 0x1000, 0x57), ssIllEfc)
	wantR0(t, callLNM(t, env, serviceSysGetjpi, 0, a.long(env.Process.PID+1), 0, itmlst, 0, 0x1000, 0x58), ssNonExpr)
	wantR0(t, callLNM(t, env, serviceSysGetjpi, 0, 0, 0, itmlst, 0, 0, 0x59), ssNormal)

	if env.PendingASTs() != 2 {
		t.Errorf("%d ASTs, want still 2", env.PendingASTs())
	}
}

// TestNextASTReturnsToASTExit: with the System's EXE$ASTRET in place, an
// AST routine returns there rather than to the SYS$CLRAST entry, and the
// stub jumps on to that entry's XFC; while it isn't (0), to the entry.
func TestNextASTReturnsToASTExit(t *testing.T) {
	env := astFixture(t, registers.User)
	exit := uint32(0)
	env.ASTExit = func() uint32 { return exit }

	env.queueAST(0x1000, 0, uint32(registers.User))

	if _, _, returnPC, ok, err := env.NextAST(); !ok || err != nil || returnPC != astExitAddr {
		t.Errorf("without EXE$ASTRET: returnPC=%#x ok=%v err=%v, want %#x", returnPC, ok, err, astExitAddr)
	}

	env.Process.ast.active[registers.User] = false
	exit = 0x8100

	env.queueAST(0x1000, 0, uint32(registers.User))

	if _, _, returnPC, ok, err := env.NextAST(); !ok || err != nil || returnPC != exit {
		t.Errorf("with EXE$ASTRET: returnPC=%#x ok=%v err=%v, want %#x", returnPC, ok, err, exit)
	}

	stub := ASTExitStub()
	if len(stub) != ASTExitStubSize || stub[0] != 0x17 || stub[1] != 0x9F {
		t.Fatalf("ASTExitStub() = % X, want JMP @#... in %d bytes", stub, ASTExitStubSize)
	}

	if target := uint32(stub[2]) | uint32(stub[3])<<8 | uint32(stub[4])<<16 | uint32(stub[5])<<24; target != astExitAddr {
		t.Errorf("ASTExitStub jumps to %#x, want the SYS$CLRAST entry's XFC, %#x", target, astExitAddr)
	}
}

// TestCLIASTNotHeldBack: the command interpreter's AST (DCL's Ctrl/Y),
// a supervisor-mode AST, is delivered to a user-mode image that has
// disabled its ASTs and that is in an AST routine of its own, ahead of
// the image's queued ASTs. It runs in supervisor mode on the supervisor
// stack, with nothing of it on the image's. It ends through the same
// exit, back in user mode in the AST routine it interrupted, whose own
// exit still works. While it runs, the image's ASTs wait.
func TestCLIASTNotHeldBack(t *testing.T) {
	env := astFixture(t, registers.User)
	c := env.cpu
	p := env.Process

	const supervisorStack = 0xA000

	c.SetPR(registers.SSP, supervisorStack)

	// The image's own AST, running.
	env.queueAST(0x1000, 1, uint32(registers.User))

	_, own, _, ok, err := env.NextAST()
	if err != nil || !ok {
		t.Fatalf("the image's AST: ok=%v err=%v", ok, err)
	}

	// The image turns its ASTs off inside it, and has another queued.
	if st, _ := serviceSysSetast(env, []uint32{0}); st != ssWasSet {
		t.Fatalf("$SETAST 0 = %#x, want SS$_WASSET", st)
	}

	env.queueAST(0x2000, 2, uint32(registers.User))
	wantNoAST(t, env, "user-mode ASTs disabled, and one running")

	c.SetGPR(registers.PC, 0x1234)
	env.QueueCLIAST(0x3000)

	routine, frame, _, ok, err := env.NextAST()
	if err != nil || !ok || routine != 0x3000 {
		t.Fatalf("the interpreter's AST: routine=%#x ok=%v err=%v, want 0x3000 delivered", routine, ok, err)
	}

	if psl := c.PSL(); psl.CurMod() != registers.Supervisor || psl.PrvMod() != registers.User {
		t.Errorf("in the interpreter's AST: PSL %08X, want supervisor mode from user mode", uint32(psl))
	}

	if frame != supervisorStack-astFrameSize || c.PR(registers.USP) != own {
		t.Errorf("the interpreter's frame at %#x, USP %#x; want the frame on the supervisor stack, at %#x, and the image's stack pointer kept, %#x",
			frame, c.PR(registers.USP), uint32(supervisorStack-astFrameSize), own)
	}

	if !env.CLIASTActive() || !p.ast.active[registers.User] || p.ast.frame[registers.User] != own {
		t.Errorf("active: interpreter's %v, image's %v at %#x; want both, the image's still at %#x",
			env.CLIASTActive(), p.ast.active[registers.User], p.ast.frame[registers.User], own)
	}

	// The image is stopped beneath it: its ASTs wait even when enabled,
	// and a second Ctrl/Y's AST waits for the first.
	p.ast.enabled[registers.User] = true
	p.ast.active[registers.User] = false

	wantNoAST(t, env, "the interpreter's AST running")

	env.QueueCLIAST(0x3000)
	wantNoAST(t, env, "the interpreter's AST running, another queued")

	p.ast.queue = p.ast.queue[:1] // the image's second AST alone
	p.ast.active[registers.User] = true

	// CONTINUE: the interpreter's AST returns, to where it interrupted.
	c.SetGPR(registers.SP, frame)

	if _, err := serviceSysClrast(env, nil); err != nil {
		t.Fatal(err)
	}

	if env.CLIASTActive() || !p.ast.active[registers.User] || c.GPR(registers.PC) != 0x1234 || c.GPR(registers.SP) != own ||
		c.PSL().CurMod() != registers.User || c.PR(registers.SSP) != supervisorStack {
		t.Errorf("after its exit: interpreter's active %v, image's %v, PC=%#x SP=%#x mode %d SSP=%#x; want false, true, 0x1234, %#x, user mode, %#x",
			env.CLIASTActive(), p.ast.active[registers.User], c.GPR(registers.PC), c.GPR(registers.SP),
			c.PSL().CurMod(), c.PR(registers.SSP), own, uint32(supervisorStack))
	}

	// The image's AST returns in its turn, and the queued one follows.
	if _, err := serviceSysClrast(env, nil); err != nil {
		t.Fatal(err)
	}

	if p.ast.active[registers.User] || c.GPR(registers.SP) != 0x9000 {
		t.Errorf("after the image's exit: active %v, SP=%#x; want false and 0x9000", p.ast.active[registers.User], c.GPR(registers.SP))
	}

	if routine, _, _, ok, _ := env.NextAST(); !ok || routine != 0x2000 {
		t.Errorf("next AST: routine=%#x ok=%v, want the image's second, 0x2000", routine, ok)
	}
}

// TestCLIASTOrder: the command interpreter's AST is behind an AST of a
// more privileged mode and ahead of a user-mode one, whenever each was
// queued, and it is not delivered to code in a more privileged mode.
// The interpreter's part of rundown discards it (EndCLIASTs) and leaves
// the image's, which image rundown discards.
func TestCLIASTOrder(t *testing.T) {
	env := astFixture(t, registers.User)
	p := env.Process

	env.queueAST(0x1000, 0, uint32(registers.User))
	env.QueueCLIAST(0x3000)
	env.queueAST(0x2000, 0, uint32(registers.Executive))

	if mode, i := p.deliverableAST(modePSL(registers.User)); i != 2 || mode != uint32(registers.Executive) {
		t.Errorf("in user mode: index %d mode %d, want 2, the executive-mode AST", i, mode)
	}

	p.ast.queue = p.ast.queue[:2]

	if _, i := p.deliverableAST(modePSL(registers.Executive)); i != -1 {
		t.Errorf("in executive mode, the interpreter's AST first: index %d, want none", i)
	}

	for _, from := range []registers.AccessMode{registers.User, registers.Supervisor} {
		if mode, i := p.deliverableAST(modePSL(from)); i != 1 || mode != uint32(registers.Supervisor) {
			t.Errorf("in mode %d: index %d mode %d, want 1, the interpreter's, in supervisor mode", from, i, mode)
		}
	}

	p.ast.active[registers.Supervisor] = true

	env.EndCLIASTs()

	if env.PendingASTs() != 1 || env.CLIASTActive() {
		t.Errorf("after the interpreter's rundown: %d queued, interpreter's active %v; want the image's one, and false", env.PendingASTs(), env.CLIASTActive())
	}

	env.ImageRundown()

	if env.PendingASTs() != 0 {
		t.Errorf("after image rundown: %d queued, want none", env.PendingASTs())
	}
}

// TestNextASTNewPSL: an inner mode entered for an AST starts with a PSL
// of its own. The interrupted code's condition codes, its trap enables,
// and its T bit stay in the frame: an image that runs traced doesn't
// trace the command interpreter's AST.
func TestNextASTNewPSL(t *testing.T) {
	env := astFixture(t, registers.User)
	c := env.cpu

	c.SetPR(registers.SSP, 0x7000)
	c.SetGPR(registers.PC, 0x4321)

	userPSL := c.PSL()
	userPSL.SetT(true)
	userPSL.SetN(true)
	userPSL.SetC(true)
	userPSL.SetIV(true)
	userPSL.SetDV(true)
	c.SetPSL(userPSL)

	env.QueueCLIAST(0x1000)

	_, argList, _, ok, err := env.NextAST()
	if !ok || err != nil {
		t.Fatalf("NextAST: %v, %v; want the supervisor AST", ok, err)
	}

	want := uint32(registers.Supervisor)<<24 | uint32(registers.User)<<22
	if got := uint32(c.PSL()); got != want {
		t.Errorf("the AST's PSL is %08X, want %08X: supervisor mode from user mode, and nothing else", got, want)
	}

	if got, _ := env.mem.LoadLongword(c, argList+20); registers.PSL(got) != userPSL {
		t.Errorf("the frame's PSL is %08X, want the interrupted one, %08X", got, uint32(userPSL))
	}

	// The AST's return gives the interrupted PSL back.
	c.SetGPR(registers.PC, astExitAddr+2)
	callLNM(t, env, serviceSysClrast)

	if c.PSL() != userPSL || c.GPR(registers.PC) != 0x4321 {
		t.Errorf("after the AST: PSL %08X PC %08X, want %08X and 00004321",
			uint32(c.PSL()), c.GPR(registers.PC), uint32(userPSL))
	}
}

// TestSetAsideCLIAST: the command interpreter sets its AST aside while it
// reads commands, and then either resumes it, so its return goes back to
// the image, or makes its return the image's exit.
func TestSetAsideCLIAST(t *testing.T) {
	// deliver puts a process in its command interpreter's AST, set aside:
	// a user-mode image at 0x4321 with R0 7, interrupted.
	deliver := func(t *testing.T) (*Environment, uint32) {
		t.Helper()

		env := astFixture(t, registers.User)
		c := env.cpu

		c.SetPR(registers.SSP, 0x7000)
		c.SetGPR(registers.PC, 0x4321)
		c.SetGPR(registers.R0, 7)

		env.QueueCLIAST(0x1000)

		if _, _, _, ok, err := env.NextAST(); !ok || err != nil {
			t.Fatalf("NextAST: %v, %v; want the supervisor AST", ok, err)
		}

		if !env.CLIASTActive() {
			t.Fatal("the AST isn't active once delivered")
		}

		frame := env.SetAsideCLIAST()
		if frame != 0x7000-astFrameSize || env.CLIASTActive() {
			t.Fatalf("set aside: frame %#x, active %v; want %#x and not active",
				frame, env.CLIASTActive(), 0x7000-astFrameSize)
		}

		return env, frame
	}

	t.Run("set aside", func(t *testing.T) {
		env, _ := deliver(t)
		c := env.cpu

		// While it is set aside, the AST exit isn't the AST's return: a
		// call of SYS$CLRAST from supervisor mode changes nothing.
		c.SetGPR(registers.PC, astExitAddr+2)
		callLNM(t, env, serviceSysClrast)

		if c.PSL().CurMod() != registers.Supervisor || c.GPR(registers.SP) != 0x7000-astFrameSize {
			t.Errorf("SYS$CLRAST with the AST set aside: mode %v, SP %#x; want supervisor mode and the frame kept",
				c.PSL().CurMod(), c.GPR(registers.SP))
		}

		// A user-mode AST isn't delivered to supervisor mode meanwhile.
		env.queueAST(0x2000, 0, uint32(registers.User))
		wantNoAST(t, env, "a user AST while the interpreter reads in supervisor mode")
	})

	t.Run("resume", func(t *testing.T) {
		env, frame := deliver(t)
		c := env.cpu

		env.ResumeCLIAST(frame)

		if !env.CLIASTActive() {
			t.Fatal("the AST isn't active once resumed")
		}

		c.SetGPR(registers.PC, astExitAddr+2)
		c.SetGPR(registers.R0, 1)
		callLNM(t, env, serviceSysClrast)

		if c.PSL() != modePSL(registers.User) || c.GPR(registers.PC) != 0x4321 || c.GPR(registers.SP) != 0x9000 {
			t.Errorf("after CONTINUE: PSL %08X PC %#x SP %#x; want the image where it was",
				uint32(c.PSL()), c.GPR(registers.PC), c.GPR(registers.SP))
		}

		if c.PR(registers.SSP) != 0x7000 || env.CLIASTActive() {
			t.Errorf("SSP %#x, active %v; want the supervisor stack empty and no AST", c.PR(registers.SSP), env.CLIASTActive())
		}
	})

	t.Run("exit", func(t *testing.T) {
		env, frame := deliver(t)
		c := env.cpu

		// The image's PSL has flags set, which its exit doesn't keep.
		if err := env.mem.StoreLongword(c, frame+20, uint32(modePSL(registers.User))|0x1F); err != nil {
			t.Fatal(err)
		}

		const forced = 0x980

		if err := env.ExitFromCLIAST(frame, 0x5000, forced); err != nil {
			t.Fatal(err)
		}

		c.SetGPR(registers.PC, astExitAddr+2)

		status, err := serviceSysClrast(env, nil)
		if err != nil {
			t.Fatal(err)
		}

		// The AST exit returns the frame's R0, which becomes the image's.
		if status != forced {
			t.Errorf("the AST exit returns %#x, want %#x for R0", status, forced)
		}

		if c.PSL() != modePSL(registers.User) || c.GPR(registers.PC) != 0x5000 || c.GPR(registers.SP) != 0x9000 {
			t.Errorf("after EXIT: PSL %08X PC %#x SP %#x; want user mode at 0x5000 on the image's stack",
				uint32(c.PSL()), c.GPR(registers.PC), c.GPR(registers.SP))
		}

		if c.PR(registers.SSP) != 0x7000 || env.CLIASTActive() {
			t.Errorf("SSP %#x, active %v; want the supervisor stack empty and no AST", c.PR(registers.SSP), env.CLIASTActive())
		}
	})

	t.Run("no frame", func(t *testing.T) {
		env, _ := deliver(t)

		// A frame that can't be written is an error, and the AST stays
		// set aside.
		if err := env.ExitFromCLIAST(0xFFFFFF00, 0x5000, 1); err == nil || env.CLIASTActive() {
			t.Errorf("ExitFromCLIAST at no memory: %v, active %v; want an error and the AST still aside", err, env.CLIASTActive())
		}
	})
}
