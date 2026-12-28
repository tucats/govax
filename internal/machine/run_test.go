package machine

import (
	"bytes"
	"errors"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/vmserrors"
)

// TestRun_noExecuteLoadsAndFixesUpOnly exercises Console.Run's actual
// public signature end-to-end (load, fixup, driver build) without running
// the CPU at all, matching /NOEXECUTE.
func TestRun_noExecuteLoadsAndFixesUpOnly(t *testing.T) {
	c := newRunnableMachine(t)

	if _, _, err := c.Assemble(kernelPath(t)); err != nil {
		t.Fatalf("Assemble(kernel.asm): %v", err)
	}

	if err := c.Run(exeFixturePath(t, "simple.exe"), RunOptions{NoExecute: true}); err != nil {
		t.Fatalf("Run: %v", err)
	}

	if len(c.images().ICBList) == 0 {
		t.Fatal("expected Run to have loaded at least the main image")
	}

	if c.images().ICBList[0].Flags&icbFixed == 0 {
		t.Error("expected the main image to be fixed up")
	}
}

// TestRun_everyMilestoneFixture is Phase 12/13's own named milestone check
// (docs/planning/PHASE-13 - image activation.md's Deliverables): put.exe, putc.exe,
// cli.exe, sieve.exe, and simple.exe must load and run "to whatever extent
// their actual code paths are covered by Phase 10's RTL surface -- a program
// calling an unregistered SHIM$/SYS$ entry is expected to report that clearly,
// not silently misbehave" -- so this doesn't demand a clean exit from every
// fixture, only that Run reaches a definite, reported outcome (a clean
// return/HALT, or a clear error) rather than hanging or panicking.
func TestRun_everyMilestoneFixture(t *testing.T) {
	for _, name := range []string{"put.exe", "putc.exe", "cli.exe", "sieve.exe", "simple.exe"} {
		t.Run(name, func(t *testing.T) {
			c := newBootableMachine(t)

			if _, _, err := c.Assemble(kernelPath(t)); err != nil {
				t.Fatalf("Assemble(kernel.asm): %v", err)
			}

			runKernelInitialize(t, c)

			if err := c.EnsureShims(); err != nil {
				t.Fatalf("ensureShims: %v", err)
			}

			mainICB, err := c.imageLoad(exeFixturePath(t, name), icbMain)
			if err != nil {
				t.Fatalf("imageLoad(%s): %v", name, err)
			}

			for _, dep := range c.images().ICBList {
				if err := c.imageFixup(dep); err != nil {
					t.Fatalf("imageFixup(%s dependency %s): %v", name, dep.Name, err)
				}
			}

			driverAddr, ok, err := c.BuildImageInitDriver(mainICB, false)
			if err != nil {
				t.Fatalf("BuildImageInitDriver(%s): %v", name, err)
			}

			if !ok {
				t.Fatalf("%s: no usable transfer address", name)
			}

			// sieve.exe is a genuine CPU-bound benchmark (sieve of
			// Eratosthenes up to 100,000) now that it actually runs its
			// real code (see docs/planning/PHASE-20 - shims and exceptions.md's
			// progress log) rather than faulting immediately as it did before
			// that fix -- it needs far more steps than the other,
			// effectively-instant fixtures, so it gets its own, much larger
			// budget rather than raising every fixture's cap to match.
			maxSteps := 2_000_000
			if name == "sieve.exe" {
				maxSteps = 60_000_000
			}

			runErr, hitCap := callBounded(t, c, driverAddr, maxSteps)
			if hitCap {
				t.Errorf("%s: did not reach a HALT/return within %d steps", name, maxSteps)
			}

			t.Logf("%s: terminating outcome: %v", name, runErr)
		})
	}
}

// TestRun_driverCallsExitHandlers: RUN's image driver calls $EXIT with
// the status main returns, as VMS's image activator does, so an image
// that just returns still has its exit handlers called
// (docs/planning/PHASE-26 - more system services.md subtask 19).
func TestRun_driverCallsExitHandlers(t *testing.T) {
	c := newBootableMachine(t)

	addr, _, err := c.Assemble(asmFixturePath(t, "exit_on_return.asm"))
	if err != nil {
		t.Fatalf("Assemble(exit_on_return.asm): %v", err)
	}

	driver, ok, err := c.BuildImageInitDriver(&ICB{Name: "EXITRET", Transfer: [4]uint32{addr}}, false)
	if err != nil || !ok {
		t.Fatalf("BuildImageInitDriver: ok=%v err=%v", ok, err)
	}

	c.Engine.SetModeStack(registers.User, false)

	if runErr, hitCap := callBounded(t, c, driver, 100_000); runErr != nil || hitCap {
		t.Fatalf("running the driver: err=%v hitCap=%v", runErr, hitCap)
	}

	if got := c.CPU.GPR(registers.R0); got != 7 {
		t.Errorf("R0 = %d, want main's status 7", got)
	}

	seen, ok := c.Symbols.Get("SEEN")
	if !ok {
		t.Fatal("no SEEN symbol")
	}

	if got, err := c.Mem.LoadLongword(c.CPU, seen); err != nil || got != 7 {
		t.Errorf("the exit handler saw status %d (%v), want 7: it wasn't called", got, err)
	}
}

// TestEndAbandonedImage_restoresStack: an image that never exited (here
// stopped deep in its stack) gets the stack back at its rundown, so the
// next image starts where RUN called this one: SP when the CPU is in the
// image's mode, else that mode's stack pointer register.
func TestEndAbandonedImage_restoresStack(t *testing.T) {
	c := newBootableMachine(t)

	if c.ProcessOne() == nil {
		t.Fatal("no process 1")
	}

	const base, deep = 0x7FDFFFD0, 0x7F400600

	mode := c.CPU.PSL().CurMod()

	c.imageActive, c.imageSP, c.imageMode = true, base, mode
	c.CPU.SetGPR(registers.SP, deep)
	c.EndAbandonedImage()

	if sp := c.CPU.GPR(registers.SP); sp != base || c.ImageActive() {
		t.Errorf("same mode: SP %#x, active %v; want %#x, not active", sp, c.ImageActive(), uint32(base))
	}

	other := registers.User
	if mode == registers.User {
		other = registers.Kernel
	}

	c.imageActive, c.imageMode = true, other
	c.CPU.SetPR(registers.PrivReg(other), deep)
	c.CPU.SetGPR(registers.SP, 0x1234)
	c.EndAbandonedImage()

	if got := c.CPU.PR(registers.PrivReg(other)); got != base || c.CPU.GPR(registers.SP) != 0x1234 {
		t.Errorf("other mode: its stack pointer %#x, SP %#x; want %#x, SP unchanged", got, c.CPU.GPR(registers.SP), uint32(base))
	}
}

// TestRun_driverInP1: RUN's image driver is in the driver's page of the
// process's P1 (corevms.ImageDriverPage), and nowhere in S0: not at
// CONSOLE$SCRATCH, where process 1's once was. A P1 whose table doesn't
// reach the page has no place for a driver, and RUN refuses the image,
// CLI_P1TOOSMALL.
func TestRun_driverInP1(t *testing.T) {
	c := newBootableMachine(t)

	scratch, ok := c.Symbols.Get("CONSOLE$SCRATCH")
	if !ok {
		t.Fatal("no CONSOLE$SCRATCH symbol")
	}

	before := make([]byte, 512)
	if err := c.Mem.Load(c.CPU, scratch, before); err != nil {
		t.Fatal(err)
	}

	driver, ok, err := c.BuildImageInitDriver(&ICB{Name: "X", Transfer: [4]uint32{0x200}}, false)
	if err != nil || !ok {
		t.Fatalf("BuildImageInitDriver: ok=%v err=%v", ok, err)
	}

	if driver != corevms.ImageDriverPage {
		t.Errorf("the driver is at %08X, want %08X", driver, uint32(corevms.ImageDriverPage))
	}

	// The driver starts with its entry mask, which saves no registers,
	// and the instructions that follow aren't zeros.
	code := make([]byte, 8)
	if err := c.Mem.Load(c.CPU, driver, code); err != nil {
		t.Fatal(err)
	}

	if code[0] != 0 || code[1] != 0 || bytes.Equal(code[2:], make([]byte, 6)) {
		t.Errorf("the driver's page starts with % x", code)
	}

	after := make([]byte, 512)
	if err := c.Mem.Load(c.CPU, scratch, after); err != nil || !bytes.Equal(before, after) {
		t.Errorf("building a driver changed CONSOLE$SCRATCH (%v)", err)
	}

	// A machine with 20 pages of P1: the table ends far above the page.
	small := NewMachine(&bytes.Buffer{})
	if err := small.Init(128 * 512); err != nil {
		t.Fatalf("Init: %v", err)
	}

	if err := small.VMInit(20, 20, 0, 2, 2, 2, 2, 8); err != nil {
		t.Fatalf("VMInit: %v", err)
	}

	_, _, err = small.BuildImageInitDriver(&ICB{Name: "X", Transfer: [4]uint32{0x200}}, false)

	var vmsErr vmserrors.VMSError
	if !errors.As(err, &vmsErr) || vmsErr.Status != vmserrors.CLI_P1TOOSMALL {
		t.Errorf("a driver in a P1 of 20 pages: %v, want CLI_P1TOOSMALL", err)
	}
}
