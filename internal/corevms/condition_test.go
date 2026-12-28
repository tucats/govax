package corevms

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/cpu"
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/vmsdef"
)

// Addresses the condition tests lay things out at, inside the fixture's
// 1MB of memory.
const (
	condStub   = 0x8000  // stands in for SYS$SRCHANDLER
	condSP     = 0x20000 // the stack pointer when the condition happens
	condFrameA = 0x10000 // the innermost call frame
	condFrameB = 0x11000 // its caller's frame
	condH1     = 0x5000  // frame A's handler
	condH2     = 0x5100  // frame B's handler
)

// conditionFixture returns an Environment with a SYS$SRCHANDLER stub at
// condStub and a two-frame call chain: frame A (handler condH1) called
// from frame B (handler condH2), which the console's call frame called.
// Either handler can be removed by storing 0 over it.
func conditionFixture(t *testing.T) *Environment {
	t.Helper()

	env, _ := fixture()

	saved := srchandlerAddr
	srchandlerAddr = condStub

	t.Cleanup(func() { srchandlerAddr = saved })

	if err := env.mem.StoreWord(env.cpu, condStub, xfcP1VectorWord); err != nil {
		t.Fatal(err)
	}

	putLongword(t, env, condFrameA, condH1)
	putLongword(t, env, condFrameA+12, condFrameB)
	putLongword(t, env, condFrameB, condH2)
	putLongword(t, env, condFrameB+12, consoleCallSentinel)

	env.cpu.SetGPR(registers.SP, condSP)
	env.cpu.SetGPR(registers.FP, condFrameA)
	env.cpu.SetGPR(registers.R0, 0xAAAA)
	env.cpu.SetGPR(registers.R1, 0xBBBB)

	return env
}

// longwordsAt reads n longwords starting at addr.
func longwordsAt(t *testing.T, env *Environment, addr uint32, n int) []uint32 {
	t.Helper()

	out := make([]uint32, n)

	for i := range out {
		v, err := env.mem.LoadLongword(env.cpu, addr+uint32(4*i))
		if err != nil {
			t.Fatalf("LoadLongword(%#x): %v", addr+uint32(4*i), err)
		}

		out[i] = v
	}

	return out
}

// expectHandlerCall checks that a SYS$SRCHANDLER step asked for handler
// to be called with the dispatch's argument list, and that the mechanism
// array says frame and depth.
func expectHandlerCall(t *testing.T, env *Environment, r0 uint32, err error, handler, frame uint32, depth int32) {
	t.Helper()

	call, ok := err.(*CallRequest)
	if !ok || call.Routine != handler {
		t.Fatalf("SYS$SRCHANDLER = %#x, %v; want a call of %#x", r0, err, handler)
	}

	d := env.Process.conditions[len(env.Process.conditions)-1]
	if call.ArgList != d.argList {
		t.Errorf("argument list %#x, want %#x", call.ArgList, d.argList)
	}

	mech := longwordsAt(t, env, d.mech, 3)
	if mech[1] != frame || int32(mech[2]) != depth {
		t.Errorf("mechanism frame %#x depth %d; want %#x, %d", mech[1], int32(mech[2]), frame, depth)
	}
}

func TestExceptionCondition(t *testing.T) {
	cases := []struct {
		name   string
		code   uint32
		params []uint32
		cond   uint32
		detail []uint32
	}{
		{"access violation", scbAccessViol, []uint32{0x1234, 4}, 0x0C, []uint32{4, 0x1234}},
		{"translation not valid", scbTranslationNV, []uint32{0x200, 0}, 0x0C, []uint32{0, 0x200}},
		{"reserved operand", scbReservedOp, nil, 0x454, nil},
		{"reserved addressing mode", scbReservedAddr, nil, 0x44C, nil},
		{"privileged instruction", scbPrivileged, nil, 0x43C, nil},
		{"customer instruction", scbCustomer, nil, 0x434, nil},
		{"trace fault", scbTracePending, nil, 0x464, nil},
		{"breakpoint", scbBreakpoint, nil, 0x414, nil},
		{"CHMS", scbChangeModeS, []uint32{3}, 0x41C, []uint32{3}},
		{"CHMU", scbChangeModeU, []uint32{0xFFFFFFFF}, 0x424, []uint32{0xFFFFFFFF}},
		{"integer divide", scbArithmetic, []uint32{2}, 0x484, nil},
		{"subscript range", scbArithmetic, []uint32{7}, 0x4AC, nil},
		{"floating underflow fault", scbArithmetic, []uint32{10}, 0x4C4, nil},
		{"unknown arithmetic type", scbArithmetic, []uint32{99}, 0x474, nil},
	}

	for _, tc := range cases {
		cond, detail, ok := exceptionCondition(tc.code, tc.params)
		if !ok || cond != tc.cond || len(detail) != len(tc.detail) {
			t.Errorf("%s: %#x %v %v; want %#x %v", tc.name, cond, detail, ok, tc.cond, tc.detail)

			continue
		}

		for i := range detail {
			if detail[i] != tc.detail[i] {
				t.Errorf("%s: detail %v, want %v", tc.name, detail, tc.detail)
			}
		}
	}

	// Machine checks, compatibility mode, and the like aren't signaled.
	for _, code := range []uint32{0x04, 0x30, 0x40} {
		if _, _, ok := exceptionCondition(code, nil); ok {
			t.Errorf("exception %#x was given a condition", code)
		}
	}
}

// TestDispatchException_layout checks what DispatchException leaves on the
// stack and in the registers.
func TestDispatchException_layout(t *testing.T) {
	env := conditionFixture(t)
	c := env.cpu
	psl := c.PSL()

	ok, err := env.DispatchException(scbAccessViol, []uint32{0x1234, 4}, 0x3000, psl)
	if !ok || err != nil {
		t.Fatalf("DispatchException = %v, %v; want dispatched", ok, err)
	}

	d := env.Process.conditions[0]

	if c.GPR(registers.PC) != condStub || c.GPR(registers.SP) != d.sp {
		t.Errorf("PC %#x SP %#x; want SYS$SRCHANDLER %#x and SP %#x", c.GPR(registers.PC), c.GPR(registers.SP), condStub, d.sp)
	}

	// From the top of the stack: the argument list, the mechanism array,
	// then the signal array, ending just below the old SP.
	got := longwordsAt(t, env, d.sp, 15)
	want := []uint32{
		2, d.sig, d.mech,
		4, 0, 0, 0xAAAA, 0xBBBB,
		5, 0x0C, 4, 0x1234, 0x3000, uint32(psl),
	}

	for i, w := range want {
		if got[i] != w {
			t.Errorf("stack longword %d = %#x, want %#x", i, got[i], w)
		}
	}

	if d.sig+4*6 != condSP {
		t.Errorf("the signal array ends at %#x, want the old SP %#x", d.sig+4*6, condSP)
	}
}

// TestDispatchException_declines checks the exceptions DispatchException
// leaves to the console, changing nothing.
func TestDispatchException_declines(t *testing.T) {
	cases := []struct {
		name  string
		code  uint32
		setup func(env *Environment) registers.PSL
	}{
		{"no condition value", 0x30, func(env *Environment) registers.PSL { return env.cpu.PSL() }},
		{"interrupt stack", scbReservedOp, func(env *Environment) registers.PSL {
			psl := env.cpu.PSL()
			psl.SetIS(true)

			return psl
		}},
		{"no SYS$SRCHANDLER stub", scbReservedOp, func(env *Environment) registers.PSL {
			putLongword(t, env, condStub, 0)

			return env.cpu.PSL()
		}},
		{"stack not writable", scbReservedOp, func(env *Environment) registers.PSL {
			env.cpu.SetGPR(registers.SP, 0x7FFF0000)

			return env.cpu.PSL()
		}},
	}

	for _, tc := range cases {
		env := conditionFixture(t)
		psl := tc.setup(env)
		sp, pc := env.cpu.GPR(registers.SP), env.cpu.GPR(registers.PC)

		ok, err := env.DispatchException(tc.code, nil, 0x3000, psl)
		if ok || err != nil {
			t.Errorf("%s: DispatchException = %v, %v; want declined", tc.name, ok, err)
		}

		if env.cpu.GPR(registers.SP) != sp || env.cpu.GPR(registers.PC) != pc || len(env.Process.conditions) != 0 {
			t.Errorf("%s: SP %#x PC %#x, %d dispatches; want nothing changed", tc.name,
				env.cpu.GPR(registers.SP), env.cpu.GPR(registers.PC), len(env.Process.conditions))
		}
	}
}

// TestDispatchException_noUserStack checks the book's rule for a
// user-mode exception whose arrays the stack can't take, with paging off
// as in created space: no search, the image's end (cpu.ErrImageExit)
// with the condition, marked STS$M_INHIB_MSG, as its status.
func TestDispatchException_noUserStack(t *testing.T) {
	env := conditionFixture(t)

	if env.createdSpace() {
		t.Fatal("the fixture is in created space; the test is for paging off")
	}

	psl := env.cpu.PSL()
	psl.SetCurMod(registers.User)
	env.cpu.SetGPR(registers.SP, 0x7FFF0000)

	ok, err := env.DispatchException(scbReservedOp, nil, 0x3000, psl)
	if ok || !errors.Is(err, cpu.ErrImageExit) {
		t.Fatalf("DispatchException = %v, %v; want the image's end", ok, err)
	}

	want := vmsdef.Symbols["SS$_ROPRAND"] | stsInhibitMsg
	if env.Process.ExitStatus != want || env.cpu.GPR(registers.R0) != want {
		t.Errorf("exit status %#x, R0 %#x; want %#x", env.Process.ExitStatus, env.cpu.GPR(registers.R0), want)
	}

	if len(env.Process.conditions) != 0 {
		t.Errorf("%d dispatches; want none", len(env.Process.conditions))
	}
}

// TestSrchandler_resignalThenContinue walks a search: frame A's handler
// resignals, frame B's changes the PC and saved R0 and continues.
func TestSrchandler_resignalThenContinue(t *testing.T) {
	env := conditionFixture(t)
	c := env.cpu
	psl := c.PSL()
	psl.SetZ(true)

	if ok, _ := env.DispatchException(scbReservedOp, nil, 0x3000, psl); !ok {
		t.Fatal("not dispatched")
	}

	d := env.Process.conditions[0]

	r0, err := serviceSysSrchandler(env, nil)
	expectHandlerCall(t, env, r0, err, condH1, condFrameA, 0)

	// Frame A's handler returns SS$_RESIGNAL, having clobbered R1.
	c.SetGPR(registers.R0, ssResignal)
	c.SetGPR(registers.R1, 0xDEAD)

	r0, err = serviceSysSrchandler(env, nil)
	expectHandlerCall(t, env, r0, err, condH2, condFrameB, 1)

	// Frame B's handler moves the PC on, sets the Z bit's neighbor N in
	// the signal array's PSL, returns 0x77 through the mechanism array,
	// and continues.
	putLongword(t, env, d.sig+4*2, 0x3004)
	putLongword(t, env, d.sig+4*3, uint32(psl)|0x08)
	putLongword(t, env, d.mech+12, 0x77)
	c.SetGPR(registers.R0, 1)

	r0, err = serviceSysSrchandler(env, nil)
	if err != nil || r0 != 0x77 {
		t.Fatalf("continue = %#x, %v; want R0 0x77", r0, err)
	}

	if c.GPR(registers.PC) != 0x3004 || c.GPR(registers.SP) != condSP || c.GPR(registers.FP) != condFrameA {
		t.Errorf("PC %#x SP %#x FP %#x; want 0x3004, %#x, %#x", c.GPR(registers.PC), c.GPR(registers.SP), c.GPR(registers.FP), condSP, condFrameA)
	}

	if c.GPR(registers.R1) != 0xBBBB {
		t.Errorf("R1 = %#x, want the saved 0xBBBB", c.GPR(registers.R1))
	}

	if got := c.PSL(); !got.N() || !got.Z() || got.CurMod() != psl.CurMod() {
		t.Errorf("PSL %#x; want N and Z set, mode unchanged", uint32(got))
	}

	if len(env.Process.conditions) != 0 {
		t.Errorf("%d dispatches left", len(env.Process.conditions))
	}
}

// TestSrchandler_psl checks that a continue takes only the signal array
// PSL's low byte: a handler can't change the mode.
func TestSrchandler_psl(t *testing.T) {
	env := conditionFixture(t)
	c := env.cpu
	psl := c.PSL()

	if ok, _ := env.DispatchException(scbReservedOp, nil, 0x3000, psl); !ok {
		t.Fatal("not dispatched")
	}

	d := env.Process.conditions[0]
	_, _ = serviceSysSrchandler(env, nil)

	putLongword(t, env, d.sig+4*3, 0x03C0000F) // user mode, N Z V C
	c.SetGPR(registers.R0, 1)

	if _, err := serviceSysSrchandler(env, nil); err != nil {
		t.Fatal(err)
	}

	if got := c.PSL(); uint32(got) != uint32(psl)&^0xFF|0x0F {
		t.Errorf("PSL %#x, want %#x", uint32(got), uint32(psl)&^0xFF|0x0F)
	}
}

// TestSrchandler_catchAll checks the end of a search nobody continued: a
// severe condition is reported and the image exits through SYS$EXIT.
func TestSrchandler_catchAll(t *testing.T) {
	env := conditionFixture(t)
	out := &strings.Builder{}
	env.setConsoleOut(out)
	c := env.cpu

	putLongword(t, env, condFrameA, 0) // no handlers at all
	putLongword(t, env, condFrameB, 0)

	psl := registers.PSL(0x0000001B)
	if ok, _ := env.DispatchException(scbAccessViol, []uint32{0x1234, 4}, 0x3000, psl); !ok {
		t.Fatal("not dispatched")
	}

	d := env.Process.conditions[0]

	r0, err := serviceSysSrchandler(env, nil)

	call, ok := err.(*CallRequest)
	if !ok || call.Routine != exitEntryAddr {
		t.Fatalf("SYS$SRCHANDLER = %#x, %v; want a call of SYS$EXIT", r0, err)
	}

	if args := longwordsAt(t, env, call.ArgList, 2); args[0] != 1 || args[1] != 0x1000000C {
		t.Errorf("$EXIT's arguments %#x, want 1, 0x1000000C (ACCVIO, message inhibited)", args)
	}

	if call.ArgList >= d.sp || c.GPR(registers.SP) != call.ArgList {
		t.Errorf("$EXIT's argument list %#x, SP %#x; want both below the dispatch's %#x", call.ArgList, c.GPR(registers.SP), d.sp)
	}

	want := "%SYSTEM-F-ACCVIO, access violation, reason mask=04, virtual address=00001234, PC=00003000, PSL=0000001B\n"
	if got, _, _ := strings.Cut(out.String(), "\n\n  Improperly handled condition"); got+"\n" != want {
		t.Errorf("output %q\nwant   %q", out.String(), want)
	}

	if len(env.Process.conditions) != 0 {
		t.Errorf("%d dispatches left", len(env.Process.conditions))
	}
}

// TestSrchandler_catchAllBeforeLastChance checks that the end of the
// frames is the catch-all's, with the last-chance vector set: it is
// searched only for a stack that can't be read (testdata/tb70's S18 and
// V never call the program's last-chance handler).
func TestSrchandler_catchAllBeforeLastChance(t *testing.T) {
	env := conditionFixture(t)
	env.setConsoleOut(&strings.Builder{})
	c := env.cpu
	env.Process.exceptionVectors[c.PSL().CurMod()][vectorLastChance] = 0x5400

	putLongword(t, env, condFrameA, 0)
	putLongword(t, env, condFrameB, 0)

	if ok, _ := env.DispatchException(scbReservedOp, nil, 0x3000, c.PSL()); !ok {
		t.Fatal("not dispatched")
	}

	if _, err := serviceSysSrchandler(env, nil); err == nil {
		t.Fatal("expected the catch-all's $EXIT call")
	} else if call, ok := err.(*CallRequest); !ok || call.Routine != exitEntryAddr {
		t.Errorf("SYS$SRCHANDLER = %v; want the catch-all's $EXIT call, not the last-chance handler", err)
	}
}

// TestSrchandler_catchAllInhibited checks that the catch-all shows no
// message for a condition marked STS$M_INHIB_MSG (testdata/tb70's S5),
// and still acts on it.
func TestSrchandler_catchAllInhibited(t *testing.T) {
	env := conditionFixture(t)
	out := &strings.Builder{}
	env.setConsoleOut(out)
	c := env.cpu

	putLongword(t, env, condFrameA, 0)
	putLongword(t, env, condFrameB, 0)

	if ok, _ := env.DispatchException(scbReservedOp, nil, 0x3000, c.PSL()); !ok {
		t.Fatal("not dispatched")
	}

	d := env.Process.conditions[0]
	putLongword(t, env, d.sig+4, 0x10000870) // SS$_ENDOFFILE, a warning, inhibited

	if _, err := serviceSysSrchandler(env, nil); err != nil || c.GPR(registers.PC) != 0x3000 {
		t.Errorf("catch-all: %v, PC %#x; want the warning continued", err, c.GPR(registers.PC))
	}

	if out.Len() != 0 {
		t.Errorf("output %q, want none", out.String())
	}
}

// TestSrchandler_unreadableFrame checks that a frame that can't be read
// ends the walk, like the end of the chain.
func TestSrchandler_unreadableFrame(t *testing.T) {
	env := conditionFixture(t)
	env.setConsoleOut(&strings.Builder{})

	putLongword(t, env, condFrameA, 0)
	putLongword(t, env, condFrameA+12, 0x7FFF0000) // beyond memory

	if ok, _ := env.DispatchException(scbReservedOp, nil, 0x3000, env.cpu.PSL()); !ok {
		t.Fatal("not dispatched")
	}

	if _, err := serviceSysSrchandler(env, nil); err == nil {
		t.Fatal("expected the catch-all's $EXIT call")
	} else if call, ok := err.(*CallRequest); !ok || call.Routine != exitEntryAddr {
		t.Errorf("SYS$SRCHANDLER = %v; want the catch-all's $EXIT call", err)
	}
}

// TestSrchandler_nested checks that a condition in a handler is
// dispatched on its own, and the first dispatch resumes after it.
func TestSrchandler_nested(t *testing.T) {
	env := conditionFixture(t)
	c := env.cpu

	if ok, _ := env.DispatchException(scbReservedOp, nil, 0x3000, c.PSL()); !ok {
		t.Fatal("not dispatched")
	}

	outer := env.Process.conditions[0]
	_, _ = serviceSysSrchandler(env, nil) // calls condH1

	// Inside condH1 (a new frame, below the outer dispatch's stack), a
	// reserved operand; the handler's own frame has no handler, and its
	// caller is frame B.
	const handlerFrame = 0x12000

	putLongword(t, env, handlerFrame, 0)
	putLongword(t, env, handlerFrame+12, condFrameB)
	c.SetGPR(registers.FP, handlerFrame)
	c.SetGPR(registers.SP, outer.sp-0x100)

	if ok, _ := env.DispatchException(scbReservedAddr, nil, 0x5010, c.PSL()); !ok {
		t.Fatal("inner not dispatched")
	}

	r0, err := serviceSysSrchandler(env, nil)
	expectHandlerCall(t, env, r0, err, condH2, condFrameB, 1)

	c.SetGPR(registers.R0, 1)

	if _, err := serviceSysSrchandler(env, nil); err != nil {
		t.Fatal(err)
	}

	if c.GPR(registers.PC) != 0x5010 || c.GPR(registers.SP) != outer.sp-0x100 || len(env.Process.conditions) != 1 {
		t.Fatalf("after the inner continue: PC %#x SP %#x, %d dispatches", c.GPR(registers.PC), c.GPR(registers.SP), len(env.Process.conditions))
	}

	// condH1 returns to the outer dispatch and continues.
	c.SetGPR(registers.SP, outer.sp)
	c.SetGPR(registers.FP, condFrameA)
	c.SetGPR(registers.R0, 1)

	if _, err := serviceSysSrchandler(env, nil); err != nil || c.GPR(registers.PC) != 0x3000 {
		t.Errorf("outer continue: %v, PC %#x; want PC 0x3000", err, c.GPR(registers.PC))
	}
}

// TestSrchandler_multiplyActive checks VMS's search for a condition
// raised in a handler (the Internals book's "multiply active signals"):
// the handler's own frame is searched, then the frames the first search
// looked at, up to the handler's establisher, are passed over. The
// handler's frame is laid out as the engine's call builds it: below the
// first dispatch's argument list, with two registers saved, its saved PC
// SYS$SRCHANDLER's and its saved FP the frame the first condition
// happened in.
func TestSrchandler_multiplyActive(t *testing.T) {
	env := conditionFixture(t)
	c := env.cpu

	if ok, _ := env.DispatchException(scbReservedOp, nil, 0x3000, c.PSL()); !ok {
		t.Fatal("not dispatched")
	}

	outer := env.Process.conditions[0]
	_, _ = serviceSysSrchandler(env, nil) // calls condH1, established by frame A

	const handlerHH = 0x5200 // the handler condH1 established for itself

	handlerFrame := outer.sp - 8 - 20 // two saved registers, then the frame

	putLongword(t, env, handlerFrame, handlerHH)
	putLongword(t, env, handlerFrame+4, 0x0003<<16)
	putLongword(t, env, handlerFrame+12, condFrameA)
	putLongword(t, env, handlerFrame+16, condStub)
	c.SetGPR(registers.FP, handlerFrame)
	c.SetGPR(registers.SP, handlerFrame-0x40)

	if ok, _ := env.DispatchException(scbReservedAddr, nil, 0x5010, c.PSL()); !ok {
		t.Fatal("inner not dispatched")
	}

	r0, err := serviceSysSrchandler(env, nil)
	expectHandlerCall(t, env, r0, err, handlerHH, handlerFrame, 0)

	// handlerHH resignals: frame A (condH1, which is running) is passed
	// over, and frame B's handler is next, one frame up.
	c.SetGPR(registers.R0, ssResignal)
	c.SetGPR(registers.SP, env.Process.conditions[1].sp)

	r0, err = serviceSysSrchandler(env, nil)
	expectHandlerCall(t, env, r0, err, condH2, condFrameB, 1)
}

// TestSrchandler_shimHandlerSignals checks a condition signaled by a
// shim that is itself the condition handler the dispatcher called (a
// LIB$ routine established as a handler, as LIB$SIM_TRAP may be): the
// search starts at the shim's own frame, passes over the frames the first
// search looked at, and goes on with frame B. Starting at the shim's
// caller would find frame A, whose handler is the shim, again.
func TestSrchandler_shimHandlerSignals(t *testing.T) {
	env := conditionFixture(t)
	c := env.cpu

	if ok, _ := env.DispatchException(scbReservedOp, nil, 0x3000, c.PSL()); !ok {
		t.Fatal("not dispatched")
	}

	outer := env.Process.conditions[0]
	_, _ = serviceSysSrchandler(env, nil) // calls condH1, frame A's handler

	// condH1 is a shim: its stub's frame, no registers saved, lies just
	// below the dispatch's argument list, its saved PC SYS$SRCHANDLER's.
	shimFrame := outer.sp - 20

	putLongword(t, env, shimFrame, 0)
	putLongword(t, env, shimFrame+frameMaskPSW, 0)
	putLongword(t, env, shimFrame+frameSavedFP, condFrameA)
	putLongword(t, env, shimFrame+frameSavedPC, condStub)
	c.SetGPR(registers.FP, shimFrame)
	c.SetGPR(registers.SP, shimFrame-0x40)
	c.SetGPR(registers.PC, condH1+0x10)

	if _, err := env.SignalFailure([]uint32{userWarning}, 0); err != nil {
		t.Fatal(err)
	}

	r0, err := serviceSysSrchandler(env, nil)
	expectHandlerCall(t, env, r0, err, condH2, condFrameB, 1)
}

// TestSrchandler_noDispatch checks that reaching SYS$SRCHANDLER with
// nothing being dispatched is an error in the search, VMS's answer
// (testdata/cond209's S01 and S02): an access violation that no frame's
// handler is offered, reported by the catch-all, which ends the image.
func TestSrchandler_noDispatch(t *testing.T) {
	env := conditionFixture(t)
	out := &strings.Builder{}
	env.setConsoleOut(out)

	_, err := serviceSysSrchandler(env, nil)
	if call, ok := err.(*CallRequest); !ok || call.Routine != exitEntryAddr {
		t.Fatalf("SYS$SRCHANDLER = %v; want the catch-all's $EXIT call", err)
	}

	// The signal array is the six longwords at the top of the stack as
	// the jump found it.
	if got := longwordsAt(t, env, condSP-24, 6); !slices.Equal(got, []uint32{5, ssAccVioCond, 0, 0, condStub, uint32(env.cpu.PSL())}) {
		t.Errorf("the signal array is %08X", got)
	}

	for _, want := range []string{
		"%SYSTEM-F-ACCVIO, access violation, reason mask=00, virtual address=00000000, PC=00008000",
		"Improperly handled condition, image exit forced.",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the output lacks %q:\n%s", want, out.String())
		}
	}
}

// TestSrchandler_handlerCannotBeCalled checks an exception at
// SYS$SRCHANDLER itself, the engine's fault when the call of a handler
// can't read its entry mask (testdata/cond209's H1, H3, H4, and H6): it
// is an error in the search for the first condition, so no frame's
// handler is offered it, and the catch-all reports it and ends the
// image. Frame A's handler, which was called for the first condition and
// would be called again if the search started over, isn't.
func TestSrchandler_handlerCannotBeCalled(t *testing.T) {
	env := conditionFixture(t)
	out := &strings.Builder{}
	env.setConsoleOut(out)
	c := env.cpu

	putLongword(t, env, condFrameB, 4) // frame B's handler can't be called

	if ok, _ := env.DispatchException(scbReservedOp, nil, 0x3000, c.PSL()); !ok {
		t.Fatal("not dispatched")
	}

	r0, err := serviceSysSrchandler(env, nil)
	expectHandlerCall(t, env, r0, err, condH1, condFrameA, 0)

	c.SetGPR(registers.R0, ssResignal)

	r0, err = serviceSysSrchandler(env, nil)
	expectHandlerCall(t, env, r0, err, 4, condFrameB, 1)

	// The engine's call faults reading address 4, at the stub.
	if ok, err := env.DispatchException(scbAccessViol, []uint32{4, 0}, condStub, c.PSL()); !ok || err != nil {
		t.Fatalf("the search's own fault: dispatched %v, %v", ok, err)
	}

	_, err = serviceSysSrchandler(env, nil)
	if call, ok := err.(*CallRequest); !ok || call.Routine != exitEntryAddr {
		t.Fatalf("SYS$SRCHANDLER = %v; want the catch-all's $EXIT call", err)
	}

	if !strings.Contains(out.String(), "%SYSTEM-F-ACCVIO, access violation, reason mask=00, virtual address=00000004, PC=00008000") ||
		!strings.Contains(out.String(), "Improperly handled condition, image exit forced.") ||
		strings.Contains(out.String(), "ROPRAND") {
		t.Errorf("the output:\n%s", out.String())
	}
}

// TestSrchandler_frameLoop checks the search of a chain of call frames
// that never ends: frame B, with no handler, is its own caller. The
// frames are the program's memory, and VMS's search goes round such a
// chain for ever, a busy process that its user interrupts. govax's
// search is Go, inside one instruction of the process, so it stops every
// searchSlice frames (ErrWait, by Again) and goes on where it was when
// SYS$SRCHANDLER's XFC runs again, the process's next instruction: the
// scheduler has its say between them, and a Ctrl/Y is taken (docs/planning/PHASE-209 - a process's
// failure.md, subtask 5). Before, the first call never came back.
func TestSrchandler_frameLoop(t *testing.T) {
	env := conditionFixture(t)
	env.setConsoleOut(&strings.Builder{})
	c := env.cpu

	putLongword(t, env, condFrameB, 0)
	putLongword(t, env, condFrameB+12, condFrameB)

	if ok, _ := env.DispatchException(scbReservedOp, nil, 0x3000, c.PSL()); !ok {
		t.Fatal("not dispatched")
	}

	r0, err := serviceSysSrchandler(env, nil)
	expectHandlerCall(t, env, r0, err, condH1, condFrameA, 0)

	c.SetGPR(registers.R0, ssResignal)

	d := env.Process.conditions[0]

	for turn := 1; turn <= 3; turn++ {
		if _, err := serviceSysSrchandler(env, nil); !errors.Is(err, ErrWait) {
			t.Fatalf("turn %d of the search: %v, want the XFC run again (ErrWait)", turn, err)
		}

		if env.pendingWait == nil || !env.pendingWait.again {
			t.Fatalf("turn %d: the wait is %+v, want Again's, which keeps the process running", turn, env.pendingWait)
		}

		env.pendingWait = nil // as SystemService's enterWait takes it

		if d.fp != condFrameB || d.depth != int32(1+turn*searchSlice) {
			t.Fatalf("turn %d: the search is at frame %#x, depth %d; want frame B, depth %d",
				turn, d.fp, d.depth, 1+turn*searchSlice)
		}
	}

	// The chain mended, the search comes to its end.
	putLongword(t, env, condFrameB+12, consoleCallSentinel)

	_, err = serviceSysSrchandler(env, nil)
	if call, ok := err.(*CallRequest); !ok || call.Routine != exitEntryAddr {
		t.Fatalf("SYS$SRCHANDLER = %v; want the catch-all's $EXIT call", err)
	}
}

// TestSrchandler_searchErrorLastChance checks the last chance vector's
// handler for an error in the search: it is called, at depth -3, and its
// answer is ignored (the Internals book's 4.3.2.3), so a handler that
// says "continue" doesn't send the program back into the search. A last
// chance handler that can't itself be called isn't called again for the
// failure to call it.
func TestSrchandler_searchErrorLastChance(t *testing.T) {
	env := conditionFixture(t)
	env.setConsoleOut(&strings.Builder{})
	c := env.cpu
	env.Process.exceptionVectors[c.PSL().CurMod()][vectorLastChance] = 0x5400

	r0, err := serviceSysSrchandler(env, nil)
	expectHandlerCall(t, env, r0, err, 0x5400, condFrameA, depthLastChance)

	c.SetGPR(registers.R0, 1) // "continue"

	_, err = serviceSysSrchandler(env, nil)
	if call, ok := err.(*CallRequest); !ok || call.Routine != exitEntryAddr {
		t.Fatalf("after the last chance handler: %v; want the catch-all's $EXIT call", err)
	}

	// Again, the handler's call failing this time.
	env = conditionFixture(t)
	env.setConsoleOut(&strings.Builder{})
	c = env.cpu
	env.Process.exceptionVectors[c.PSL().CurMod()][vectorLastChance] = 4

	r0, err = serviceSysSrchandler(env, nil)
	expectHandlerCall(t, env, r0, err, 4, condFrameA, depthLastChance)

	if ok, err := env.DispatchException(scbAccessViol, []uint32{4, 0}, condStub, c.PSL()); !ok || err != nil {
		t.Fatalf("the search's own fault: dispatched %v, %v", ok, err)
	}

	_, err = serviceSysSrchandler(env, nil)
	if call, ok := err.(*CallRequest); !ok || call.Routine != exitEntryAddr {
		t.Fatalf("after the last chance handler's call failed: %v; want the catch-all's $EXIT call", err)
	}
}

// TestImageRundown_conditions checks that rundown forgets dispatches.
func TestImageRundown_conditions(t *testing.T) {
	env := conditionFixture(t)

	if ok, _ := env.DispatchException(scbReservedOp, nil, 0x3000, env.cpu.PSL()); !ok {
		t.Fatal("not dispatched")
	}

	env.ImageRundown()

	if len(env.Process.conditions) != 0 {
		t.Errorf("%d dispatches left", len(env.Process.conditions))
	}
}

func TestSetexv(t *testing.T) {
	env := conditionFixture(t)
	setMode(env, registers.Supervisor, registers.Supervisor, condSP)

	const prvhnd = 0x6000

	putLongword(t, env, prvhnd, 0xFFFF)

	// Set supervisor's secondary vector (acmode kernel is maximized to
	// the caller's supervisor), then replace it.
	wantR0(t, callLNM(t, env, serviceSysSetexv, 1, 0x5200, 0, prvhnd), ssNormal)

	if got := env.Process.exceptionVectors[registers.Supervisor][vectorSecondary]; got != 0x5200 {
		t.Fatalf("supervisor secondary = %#x, want 0x5200", got)
	}

	if longwordsAt(t, env, prvhnd, 1)[0] != 0 {
		t.Error("prvhnd should hold the previous (empty) vector")
	}

	wantR0(t, callLNM(t, env, serviceSysSetexv, 1, 0x5300, 2, prvhnd), ssNormal)

	if longwordsAt(t, env, prvhnd, 1)[0] != 0x5200 {
		t.Error("prvhnd should hold the replaced handler 0x5200")
	}

	// Omitted address: clear the (default, primary) vector of user mode.
	wantR0(t, callLNM(t, env, serviceSysSetexv, 0, 0x5400, 3), ssNormal)
	wantR0(t, callLNM(t, env, serviceSysSetexv, 0, 0, 3, prvhnd), ssNormal)

	if env.Process.exceptionVectors[registers.User][vectorPrimary] != 0 || longwordsAt(t, env, prvhnd, 1)[0] != 0x5400 {
		t.Error("clearing user's primary vector")
	}

	// Errors change nothing.
	wantR0(t, callLNM(t, env, serviceSysSetexv, 3, 0x5500), ssBadParam)
	wantR0(t, callLNM(t, env, serviceSysSetexv, 1, 0x5500, 2, 0x7FFF0000), ssAccVio)

	if got := env.Process.exceptionVectors[registers.Supervisor][vectorSecondary]; got != 0x5300 {
		t.Errorf("supervisor secondary = %#x after errors, want 0x5300", got)
	}
}

// TestSrchandler_vectors walks a search through all three vectors: the
// primary and secondary before the frames, the last chance when a frame
// can't be read.
func TestSrchandler_vectors(t *testing.T) {
	env := conditionFixture(t)
	c := env.cpu
	mode := c.PSL().CurMod()
	v := &env.Process.exceptionVectors[mode]
	v[vectorPrimary], v[vectorSecondary], v[vectorLastChance] = 0x5200, 0x5300, 0x5400

	// Another mode's vectors are never searched.
	env.Process.exceptionVectors[(mode+1)&3] = [3]uint32{0x6200, 0x6300, 0x6400}

	// Frame B's caller is beyond memory.
	putLongword(t, env, condFrameB+12, 0x7FFF0000)

	if ok, _ := env.DispatchException(scbReservedOp, nil, 0x3000, c.PSL()); !ok {
		t.Fatal("not dispatched")
	}

	steps := []struct {
		handler, frame uint32
		depth          int32
	}{
		{0x5200, condFrameA, depthPrimary},
		{0x5300, condFrameA, depthSecondary},
		{condH1, condFrameA, 0},
		{condH2, condFrameB, 1},
		{0x5400, condFrameA, depthLastChance},
	}

	for i, st := range steps {
		if i > 0 {
			c.SetGPR(registers.R0, ssResignal)
		}

		r0, err := serviceSysSrchandler(env, nil)
		expectHandlerCall(t, env, r0, err, st.handler, st.frame, st.depth)
	}

	// The last-chance handler continues.
	c.SetGPR(registers.R0, 1)

	if _, err := serviceSysSrchandler(env, nil); err != nil || c.GPR(registers.PC) != 0x3000 {
		t.Errorf("continue: %v, PC %#x", err, c.GPR(registers.PC))
	}
}

// TestImageRundown_exceptionVectors checks that rundown clears only the
// user-mode vectors.
func TestImageRundown_exceptionVectors(t *testing.T) {
	env, _ := fixture()
	env.Process.exceptionVectors[registers.User] = [3]uint32{1, 2, 3}
	env.Process.exceptionVectors[registers.Supervisor] = [3]uint32{4, 5, 6}

	env.ImageRundown()

	if env.Process.exceptionVectors[registers.User] != [3]uint32{} || env.Process.exceptionVectors[registers.Supervisor] != [3]uint32{4, 5, 6} {
		t.Errorf("vectors after rundown: %v", env.Process.exceptionVectors)
	}
}

// TestLeftStack: the frames that a search for a condition handler may
// look at, by the mode that the condition was raised in.
func TestLeftStack(t *testing.T) {
	const (
		user  = UserStackTop - 0x100       // a frame on the user stack
		super = SupervisorStackTop - 0x100 // one on the supervisor stack
		s0    = s0Base + 0x4000            // one on a stack in S0
	)

	for _, tc := range []struct {
		name    string
		mode    registers.AccessMode
		startFP uint32
		frame   uint32
		want    bool
	}{
		{"user mode searches any frame", registers.User, user, user, false},
		{"user mode, a frame in S0", registers.User, user, s0, false},

		// Supervisor mode: its own stack in P1, and nothing else,
		// wherever FP was when the condition was raised.
		{"supervisor mode, its own stack", registers.Supervisor, super, super, false},
		{"supervisor mode, the stack's last longword", registers.Supervisor, super, SupervisorStackTop - 4, false},
		{"supervisor mode, the user stack", registers.Supervisor, super, user, true},
		{"supervisor mode, FP on the user stack from the start", registers.Supervisor, user, user, true},
		{"supervisor mode, the image's P0", registers.Supervisor, 0x1000, 0x1000, true},
		{"supervisor mode, above its stack", registers.Supervisor, super, SupervisorStackTop, true},
		{"supervisor mode, S0", registers.Supervisor, super, s0, true},

		// Kernel and executive mode: a search that began in S0 stays
		// there.
		{"kernel mode, its own stack", registers.Kernel, s0, s0 + 0x40, false},
		{"kernel mode, the caller's user frame", registers.Kernel, s0, user, true},
		{"executive mode, the caller's user frame", registers.Executive, s0, user, true},
		{"kernel mode on a low stack", registers.Kernel, 0x9000, 0x9100, false},
	} {
		d := &conditionDispatch{mode: tc.mode, startFP: tc.startFP}
		if got := d.leftStack(tc.frame); got != tc.want {
			t.Errorf("%s: leftStack(%#x) = %v, want %v", tc.name, tc.frame, got, tc.want)
		}
	}
}

// TestSrchandler_supervisorModeLeavesUserFrames: a condition raised in
// supervisor mode with FP in a user-mode frame (as a command
// interpreter's change mode handler runs, entered by a trap) is offered
// to no handler in that frame or above it. The search ends at once, and
// the catch-all ends the image.
func TestSrchandler_supervisorModeLeavesUserFrames(t *testing.T) {
	env := conditionFixture(t)
	env.setConsoleOut(&strings.Builder{})
	c := env.cpu

	// The fixture's frames, A and B, have handlers, and are not on the
	// supervisor stack.
	psl := modePSL(registers.Supervisor)
	psl.SetPrvMod(registers.User)
	c.SetPSL(psl)

	if ok, err := env.DispatchException(scbReservedOp, nil, 0x3000, c.PSL()); !ok || err != nil {
		t.Fatalf("DispatchException = %v, %v; want dispatched", ok, err)
	}

	_, err := serviceSysSrchandler(env, nil)

	call, ok := err.(*CallRequest)
	if !ok || call.Routine == condH1 || call.Routine == condH2 {
		t.Fatalf("SYS$SRCHANDLER = %v; want the catch-all, and no call of the user frames' handlers", err)
	}

	if call.Routine != exitEntryAddr {
		t.Errorf("SYS$SRCHANDLER calls %#x, want the catch-all's $EXIT at %#x", call.Routine, exitEntryAddr)
	}
}
