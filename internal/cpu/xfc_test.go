package cpu

import (
	"errors"
	"testing"

	"github.com/tucats/govax/internal/registers"
)

// fakeServices is a test double for SystemServices, recording its inputs and
// returning canned outputs.
type fakeServices struct {
	writtenByte byte
	readByte    byte
	written     []byte // everything XFC$CONSOLE_PUT wrote
	writeCalls  int    // how many ConsoleWrite calls there were

	consoleCmd string
	consoleRC  uint32


	servicePC      uint32
	serviceRC      uint32
	serviceHandled bool
	serviceErr     error

	shimCode    uint32
	shimRC      uint32
	shimHandled bool
	shimErr     error

	jsbCode uint32
	jsbRun  func() // what a JSB shim does to the registers

	rtlKey    uint32 // the key XFC$RTLSHIM or XFC$RTLJSB passed
	rtlJSBKey uint32

	quitRequested bool
}

func (f *fakeServices) ConsoleWriteByte(b byte) { f.writtenByte = b }
func (f *fakeServices) ConsoleReadByte() byte   { return f.readByte }

func (f *fakeServices) ConsoleWrite(p []byte) {
	f.written = append(f.written, p...)
	f.writeCalls++
}

func (f *fakeServices) ConsoleCommand(cmd string) uint32 {
	f.consoleCmd = cmd

	return f.consoleRC
}

func (f *fakeServices) SystemService(pc uint32) (uint32, bool, error) {
	f.servicePC = pc

	return f.serviceRC, f.serviceHandled, f.serviceErr
}

func (f *fakeServices) Shim(code uint32) (uint32, bool, error) {
	f.shimCode = code

	return f.shimRC, f.shimHandled, f.shimErr
}

func (f *fakeServices) JSBShim(code uint32) (bool, error) {
	f.jsbCode = code

	if f.jsbRun != nil && f.shimHandled {
		f.jsbRun()
	}

	return f.shimHandled, f.shimErr
}

// RTLShim is Shim by key: the same canned answer, the key recorded.
func (f *fakeServices) RTLShim(key uint32) (uint32, bool, error) {
	f.rtlKey = key

	return f.shimRC, f.shimHandled, f.shimErr
}

// RTLJSBShim is JSBShim by key.
func (f *fakeServices) RTLJSBShim(key uint32) (bool, error) {
	f.rtlJSBKey = key

	if f.jsbRun != nil && f.shimHandled {
		f.jsbRun()
	}

	return f.shimHandled, f.shimErr
}

func (f *fakeServices) RequestQuit() { f.quitRequested = true }

// xfcEngine returns an Engine with fakeServices installed as its hooks.
func xfcEngine() (*Engine, *fakeServices) {
	cpu, mem := fixture()
	e := NewEngine(cpu, mem)
	f := &fakeServices{}
	e.SetSystemServices(f)

	return e, f
}

func TestEmulXfcConsoleWrite(t *testing.T) {
	e, f := xfcEngine()
	e.cpu.SetGPR(registers.R0, 0xFFFFFF41) // 'A', with garbage in the high bytes
	stepInstruction(t, e, 0xFC, xfcConsoleWrite)

	if f.writtenByte != 'A' {
		t.Errorf("writtenByte = %#x, want 'A'", f.writtenByte)
	}
}

// putDescriptor stores a VMS string descriptor at dsc for text stored at
// addr: a word of length, two class/type bytes (left zero), and the text's
// address.
func putDescriptor(t *testing.T, e *Engine, dsc, addr uint32, text string) {
	t.Helper()

	if err := e.mem.StoreWord(e.cpu, dsc, uint16(len(text))); err != nil {
		t.Fatal(err)
	}

	if err := e.mem.StoreLongword(e.cpu, dsc+4, addr); err != nil {
		t.Fatal(err)
	}

	if text != "" {
		if err := e.mem.Store(e.cpu, addr, []byte(text)); err != nil {
			t.Fatal(err)
		}
	}
}

// TestEmulXfcConsolePut checks that XFC$CONSOLE_PUT writes the whole string
// a descriptor points at, in one ConsoleWrite, and leaves SS$_NORMAL in R0.
func TestEmulXfcConsolePut(t *testing.T) {
	e, f := xfcEngine()
	putDescriptor(t, e, 0x2000, 0x2100, "Hello, VAX\r\n")

	e.cpu.SetGPR(registers.R0, 0x2000)
	stepInstruction(t, e, 0xFC, xfcConsolePut)

	if string(f.written) != "Hello, VAX\r\n" || f.writeCalls != 1 {
		t.Errorf("written = %q in %d calls, want %q in 1", f.written, f.writeCalls, "Hello, VAX\r\n")
	}

	if got := e.cpu.GPR(registers.R0); got != ssNormal {
		t.Errorf("R0 = %#x, want SS$_NORMAL", got)
	}
}

// TestEmulXfcConsolePutEmpty checks that a zero-length string writes nothing
// but still succeeds.
func TestEmulXfcConsolePutEmpty(t *testing.T) {
	e, f := xfcEngine()
	putDescriptor(t, e, 0x2000, 0x2100, "")

	e.cpu.SetGPR(registers.R0, 0x2000)
	stepInstruction(t, e, 0xFC, xfcConsolePut)

	if f.writeCalls != 0 {
		t.Errorf("ConsoleWrite called %d times, want 0 for an empty string", f.writeCalls)
	}

	if got := e.cpu.GPR(registers.R0); got != ssNormal {
		t.Errorf("R0 = %#x, want SS$_NORMAL", got)
	}
}

func TestEmulXfcConsoleRead(t *testing.T) {
	e, f := xfcEngine()
	f.readByte = 'Z'

	e.cpu.SetGPR(registers.R0, 0xAABBCC11)
	stepInstruction(t, e, 0xFC, xfcConsoleRead)

	if got := e.cpu.GPR(registers.R0); got != 0xAABBCC5A {
		t.Errorf("R0 = %#x, want 0xaabbcc5a (only low byte replaced)", got)
	}
}

func TestEmulXfcConsoleCmd(t *testing.T) {
	e, f := xfcEngine()
	f.consoleRC = 42

	cmdAddr := uint32(0x2000)
	cmd := "SHOW VERSION"

	if err := e.mem.StoreWord(e.cpu, cmdAddr, uint16(len(cmd))); err != nil {
		t.Fatal(err)
	}

	if err := e.mem.Store(e.cpu, cmdAddr+2, []byte(cmd)); err != nil {
		t.Fatal(err)
	}

	e.cpu.SetGPR(registers.R0, cmdAddr)
	stepInstruction(t, e, 0xFC, xfcConsoleCmd)

	if f.consoleCmd != cmd {
		t.Errorf("consoleCmd = %q, want %q", f.consoleCmd, cmd)
	}

	if got := e.cpu.GPR(registers.R0); got != 42 {
		t.Errorf("R0 = %d, want 42", got)
	}
}

func TestEmulXfcConsoleCmdEmptyLengthIgnored(t *testing.T) {
	e, f := xfcEngine()
	cmdAddr := uint32(0x2000)

	if err := e.mem.StoreWord(e.cpu, cmdAddr, 0); err != nil {
		t.Fatal(err)
	}

	e.cpu.SetGPR(registers.R0, cmdAddr)
	stepInstruction(t, e, 0xFC, xfcConsoleCmd)

	if f.consoleCmd != "" {
		t.Errorf("consoleCmd = %q, want dispatch skipped for zero length", f.consoleCmd)
	}
}

func TestEmulXfcQuitEmulator(t *testing.T) {
	e, f := xfcEngine()
	psl := e.cpu.PSL()
	psl.SetCurMod(registers.Kernel)
	e.cpu.SetPSL(psl)

	e.cpu.SetGPR(registers.PC, base)
	putBytes(t, e.cpu, e.mem, base, 0xFC, xfcQuitEmulator)

	if err := e.Step(); !errors.Is(err, ErrHalted) {
		t.Errorf("Step() = %v, want ErrHalted", err)
	}

	if !f.quitRequested {
		t.Error("RequestQuit was not called, want the console asked to stop entirely")
	}
}

// TestEmulXfcQuitEmulatorFaultsOutsideKernelMode calls emulXfc directly,
// rather than through Engine.Step, for the same reason as
// TestEmulMtprRequiresKernelMode (procreg_test.go): raising the fault from
// User mode would drive HandleFault's User->Kernel mode switch, which sets
// MAPEN = 1 as a side effect (docs/DEVIATIONS.md), needing a page table this
// test doesn't otherwise care about.
func TestEmulXfcQuitEmulatorFaultsOutsideKernelMode(t *testing.T) {
	var f *Fault

	cpu, mem := fixture()
	psl := cpu.PSL()
	psl.SetCurMod(registers.User)
	cpu.SetPSL(psl)

	d := &Decoded{Operands: [6]Operand{
		{Kind: OperandImmediate, Value: xfcQuitEmulator, Size: 1},
	}}

	err := emulXfc(NewEngine(cpu, mem), d)
	if !errors.As(err, &f) {
		t.Fatalf("emulXfc err = %v, want *Fault", err)
	}

	if f.Code != ExcPrivileged {
		t.Errorf("fault code = %#x, want ExcPrivileged", f.Code)
	}
}

func TestEmulXfcHaltAndHaltSilent(t *testing.T) {
	{
		e, f := xfcEngine()

		e.cpu.SetGPR(registers.PC, base)
		putBytes(t, e.cpu, e.mem, base, 0xFC, xfcHaltSilent)

		err := e.Step()

		text := err.Error()
		if text != ErrHaltedSilent.Error() {
			t.Errorf("code %#x: Step() = %v, want ErrHaltedSilent", xfcHaltSilent, text)
		}

		if f.quitRequested {
			t.Errorf("code %#x: RequestQuit was called, want only XFC$QUIT_EMULATION to stop the console", xfcHaltSilent)
		}
	}

	{
		e, f := xfcEngine()

		e.cpu.SetGPR(registers.PC, base)
		putBytes(t, e.cpu, e.mem, base, 0xFC, xfcHalt)

		err := e.Step()
		if !errors.Is(err, ErrHalted) {
			t.Errorf("code %#x: Step() = %v, want ErrHaltedSilent", xfcHalt, err)
		}

		if f.quitRequested {
			t.Errorf("code %#x: RequestQuit was called, want only XFC$QUIT_EMULATION to stop the console", xfcHalt)
		}
	}
}

func TestEmulXfcP1Vector(t *testing.T) {
	e, f := xfcEngine()
	f.serviceHandled = true
	f.serviceRC = 0x12345678

	// Model a real CALLS-reached P1-vector entry (p1_vector.c's p1_init): a
	// 2-byte zero procedure-entry mask at the vector's own address,
	// immediately followed by the 2-byte XFC instruction -- CALLS's own
	// frame-build logic is what actually reads and skips a mask during a
	// full dispatch (buildCallFrame), so this test starts PC just past it,
	// at the XFC itself, since it only exercises XFC's own handler.
	putBytes(t, e.cpu, e.mem, base, 0x00, 0x00)
	e.cpu.SetGPR(registers.PC, base+2)
	putBytes(t, e.cpu, e.mem, base+2, 0xFC, xfcP1Vector)

	if err := e.Step(); err != nil {
		t.Fatalf("Step: %v", err)
	}

	if f.servicePC != base {
		t.Errorf("SystemService called with pc=%#x, want %#x (the CALLS target -- the mask word's own address)", f.servicePC, base)
	}

	if got := e.cpu.GPR(registers.R0); got != 0x12345678 {
		t.Errorf("R0 = %#x, want 0x12345678", got)
	}
}

func TestEmulXfcP1VectorUnhandledFaults(t *testing.T) {
	e := newEngine()
	e.cpu.SetGPR(registers.SP, 0x7000)
	e.cpu.SetPR(registers.KSP, 0x7000)

	f := &fakeServices{serviceHandled: false}
	e.SetSystemServices(f)
	putVector(t, e, ExcReservedOp, 0x300, 0)

	stepInstruction(t, e, 0xFC, xfcP1Vector)

	if got := e.cpu.GPR(registers.PC); got != 0x300 {
		t.Errorf("PC = %#x, want 0x300 (reserved-operand fault vector)", got)
	}
}

func TestEmulXfcP1VectorPropagatesError(t *testing.T) {
	e, f := xfcEngine()
	wantErr := errors.New("boom")
	f.serviceErr = wantErr

	e.cpu.SetGPR(registers.PC, base)
	putBytes(t, e.cpu, e.mem, base, 0xFC, xfcP1Vector)

	if err := e.Step(); !errors.Is(err, wantErr) {
		t.Errorf("Step() = %v, want %v", err, wantErr)
	}
}

// TestEmulXfcP1VectorSetsR0EvenWhenHandledCallErrors matches call_service's
// own "registers.R0 = rc" happening unconditionally right after the native handler
// returns, before the caller's fetch loop next checks vax.halted -- a
// handled call that also requests a halt (e.g. an unrecognized SYS$CLI
// request) still leaves its status in R0.
func TestEmulXfcP1VectorSetsR0EvenWhenHandledCallErrors(t *testing.T) {
	e, f := xfcEngine()
	wantErr := errors.New("halt requested")
	f.serviceHandled = true
	f.serviceRC = 0xDEAD
	f.serviceErr = wantErr

	e.cpu.SetGPR(registers.PC, base)
	putBytes(t, e.cpu, e.mem, base, 0xFC, xfcP1Vector)

	if err := e.Step(); !errors.Is(err, wantErr) {
		t.Errorf("Step() = %v, want %v", err, wantErr)
	}

	if got := e.cpu.GPR(registers.R0); got != 0xDEAD {
		t.Errorf("R0 = %#x, want 0xdead (set before the error propagated)", got)
	}
}

// TestEmulXfcP1VectorWait: a service reporting ErrServiceWait leaves R0
// alone and PC on the XFC, so the next Step calls it again; once it
// completes, execution continues past the XFC.
func TestEmulXfcP1VectorWait(t *testing.T) {
	e, f := xfcEngine()
	f.serviceHandled = true
	f.serviceErr = ErrServiceWait
	f.serviceRC = 0xBAD

	e.cpu.SetGPR(registers.R0, 0x1234)
	e.cpu.SetGPR(registers.PC, base)
	putBytes(t, e.cpu, e.mem, base, 0xFC, xfcP1Vector, 0x01) // then NOP

	for i := 0; i < 3; i++ {
		if err := e.Step(); err != nil {
			t.Fatalf("Step %d: %v", i, err)
		}

		if got := e.cpu.GPR(registers.PC); got != base {
			t.Fatalf("PC = %#x after a waiting call, want the XFC's own %#x", got, base)
		}

		if got := e.cpu.GPR(registers.R0); got != 0x1234 {
			t.Fatalf("R0 = %#x after a waiting call, want it untouched", got)
		}
	}

	f.serviceErr, f.serviceRC = nil, 1

	if err := e.Step(); err != nil {
		t.Fatalf("Step: %v", err)
	}

	if got, r0 := e.cpu.GPR(registers.PC), e.cpu.GPR(registers.R0); got != base+2 || r0 != 1 {
		t.Errorf("after completion PC = %#x, R0 = %#x, want %#x and 1", got, r0, base+2)
	}
}

func TestEmulXfcShim(t *testing.T) {
	e, f := xfcEngine()
	f.shimHandled = true
	f.shimRC = 0xAB

	e.cpu.SetGPR(registers.R0, 14) // decc$gets, arbitrary code
	stepInstruction(t, e, 0xFC, xfcShim)

	if f.shimCode != 14 {
		t.Errorf("Shim called with code=%d, want 14", f.shimCode)
	}

	if got := e.cpu.GPR(registers.R0); got != 0xAB {
		t.Errorf("R0 = %#x, want 0xab", got)
	}
}

// TestEmulXfcShimWait: a shim reporting ErrServiceWait leaves R0 (its
// selector) alone and PC on the XFC, so the next Step calls the same
// shim again; once it completes, R0 is its result.
func TestEmulXfcShimWait(t *testing.T) {
	e, f := xfcEngine()
	f.shimHandled = true
	f.shimErr = ErrServiceWait
	f.shimRC = 0xBAD

	e.cpu.SetGPR(registers.R0, 14)
	e.cpu.SetGPR(registers.PC, base)
	putBytes(t, e.cpu, e.mem, base, 0xFC, xfcShim, 0x01) // then NOP

	for i := 0; i < 3; i++ {
		if err := e.Step(); err != nil {
			t.Fatalf("Step %d: %v", i, err)
		}

		if pc, r0 := e.cpu.GPR(registers.PC), e.cpu.GPR(registers.R0); pc != base || r0 != 14 || f.shimCode != 14 {
			t.Fatalf("after a waiting shim: PC %#x, R0 %#x, code %d; want %#x, 14, 14", pc, r0, f.shimCode, base)
		}
	}

	f.shimErr, f.shimRC = nil, 1

	if err := e.Step(); err != nil {
		t.Fatalf("Step: %v", err)
	}

	if pc, r0 := e.cpu.GPR(registers.PC), e.cpu.GPR(registers.R0); pc != base+2 || r0 != 1 {
		t.Errorf("after completion PC = %#x, R0 = %#x, want %#x and 1", pc, r0, base+2)
	}
}

// jsbStub is a JSB stub (docs/planning/PHASE-54): PUSHL #code, XFC #XFC$JSBSHIM,
// RSB.
func jsbStub(code uint32) []byte {
	return []byte{0xDD, 0x8F, byte(code), byte(code >> 8), byte(code >> 16), byte(code >> 24), 0xFC, xfcJSBShim, 0x05}
}

// runJSBStub calls a JSB stub for code at 0x2000 from base (JSB @#^X2000,
// then NOP), stepping the JSB, the PUSHL, and the XFC.
func runJSBStub(t *testing.T, e *Engine, code uint32) {
	t.Helper()

	e.cpu.SetGPR(registers.SP, 0x7000)
	e.cpu.SetGPR(registers.PC, base)
	putBytes(t, e.cpu, e.mem, base, 0x16, 0x9F, 0x00, 0x20, 0x00, 0x00, 0x01) // JSB @#^X2000; NOP
	putBytes(t, e.cpu, e.mem, 0x2000, jsbStub(code)...)

	for i := range 3 {
		if err := e.Step(); err != nil {
			t.Fatalf("Step %d: %v", i, err)
		}
	}
}

// TestEmulXfcJSBShim: a JSB stub's XFC pops the code and runs the shim,
// which works on the registers; RSB then returns to the caller with the
// stack as it was.
func TestEmulXfcJSBShim(t *testing.T) {
	e, f := xfcEngine()
	f.shimHandled = true
	f.jsbRun = func() {
		// The shim sees the JSB's return address on top of the stack.
		ret, _ := e.mem.LoadLongword(e.cpu, e.cpu.GPR(registers.SP))
		e.cpu.SetGPR(registers.R1, ret)
		e.cpu.SetGPR(registers.R0, e.cpu.GPR(registers.R0)+1)
	}

	e.cpu.SetGPR(registers.R0, 41)
	runJSBStub(t, e, 1234)

	if f.jsbCode != 1234 {
		t.Errorf("JSBShim called with code %d, want 1234", f.jsbCode)
	}

	if r0, r1 := e.cpu.GPR(registers.R0), e.cpu.GPR(registers.R1); r0 != 42 || r1 != base+6 {
		t.Errorf("R0, R1 = %d, %#x; want 42 and the return address %#x", r0, r1, base+6)
	}

	if err := e.Step(); err != nil { // RSB
		t.Fatalf("RSB: %v", err)
	}

	if pc, sp := e.cpu.GPR(registers.PC), e.cpu.GPR(registers.SP); pc != base+6 || sp != 0x7000 {
		t.Errorf("after RSB PC = %#x, SP = %#x; want %#x and 0x7000", pc, sp, base+6)
	}
}

// TestEmulXfcJSBShimWait: a JSB shim that waits leaves the code on the
// stack and PC on the XFC, so it runs again.
func TestEmulXfcJSBShimWait(t *testing.T) {
	e, f := xfcEngine()
	f.shimHandled = true
	f.shimErr = ErrServiceWait

	runJSBStub(t, e, 77)

	xfc := uint32(0x2006)

	for i := range 2 {
		if pc, sp := e.cpu.GPR(registers.PC), e.cpu.GPR(registers.SP); pc != xfc || sp != 0x7000-8 {
			t.Fatalf("pass %d: PC = %#x, SP = %#x; want %#x and %#x", i, pc, sp, xfc, 0x7000-8)
		}

		if err := e.Step(); err != nil {
			t.Fatalf("Step: %v", err)
		}
	}

	f.shimErr = nil

	if err := e.Step(); err != nil {
		t.Fatalf("Step: %v", err)
	}

	if pc, sp := e.cpu.GPR(registers.PC), e.cpu.GPR(registers.SP); pc != xfc+2 || sp != 0x7000-4 {
		t.Errorf("after completion PC = %#x, SP = %#x; want %#x and %#x", pc, sp, xfc+2, 0x7000-4)
	}
}

func TestEmulXfcShimUnhandledFaults(t *testing.T) {
	e := newEngine()
	e.cpu.SetGPR(registers.SP, 0x7000)
	e.cpu.SetPR(registers.KSP, 0x7000)
	e.SetSystemServices(&fakeServices{shimHandled: false})
	putVector(t, e, ExcReservedOp, 0x300, 0)

	e.cpu.SetGPR(registers.R0, 250) // no such shim code
	stepInstruction(t, e, 0xFC, xfcShim)

	if got := e.cpu.GPR(registers.PC); got != 0x300 {
		t.Errorf("PC = %#x, want 0x300 (reserved-operand fault vector)", got)
	}
}

func TestEmulXfcVMProbeTranslationFailureSetsV(t *testing.T) {
	e, _ := xfcEngine()
	e.cpu.SetPR(registers.MAPEN, 0) // starting state to verify restoration below
	e.cpu.SetGPR(registers.R0, 0x1000)

	stepInstruction(t, e, 0xFC, xfcVMR)

	if !e.cpu.PSL().V() {
		t.Error("PSL<V> not set, want set for a failed translation (no page tables configured)")
	}

	if got := e.cpu.GPR(registers.R0); got != 0x1000 {
		t.Errorf("R0 = %#x, want unchanged (0x1000)", got)
	}

	if got := e.cpu.PR(registers.MAPEN); got != 0 {
		t.Errorf("MAPEN = %d, want restored to 0", got)
	}
}

func TestEmulXfcVMProbeWriteRestoresMapen(t *testing.T) {
	e, _ := xfcEngine()
	e.cpu.SetPR(registers.MAPEN, 0)
	// A zero-length P0 region (P0LR=0) makes page 8 (address 0x1000) out of
	// range, so forcing MAPEN=1 for the probe fails cleanly without needing
	// a real page table -- this only checks MAPEN is restored either way,
	// for the XFC$VMW selector specifically (XFC$VMR is covered above).
	e.cpu.SetGPR(registers.R0, 0x1000)

	stepInstruction(t, e, 0xFC, xfcVMW)

	if got := e.cpu.PR(registers.MAPEN); got != 0 {
		t.Errorf("MAPEN = %d, want restored to 0", got)
	}
}

func TestEmulXfcUnknownSelectorFaults(t *testing.T) {
	e := newEngine()
	e.cpu.SetGPR(registers.SP, 0x7000)
	e.cpu.SetPR(registers.KSP, 0x7000)
	putVector(t, e, ExcCustomer, 0x300, 0)

	stepInstruction(t, e, 0xFC, 0x55) // no such XFC selector

	if got := e.cpu.GPR(registers.PC); got != 0x300 {
		t.Errorf("PC = %#x, want 0x300 (the customer-reserved instruction fault vector)", got)
	}
}

func TestEmulXfcFaultsWithoutServicesInstalled(t *testing.T) {
	e := newEngine()
	e.cpu.SetGPR(registers.SP, 0x7000)
	e.cpu.SetPR(registers.KSP, 0x7000)
	putVector(t, e, ExcPrivileged, 0x300, 0)

	stepInstruction(t, e, 0xFC, xfcConsoleWrite)

	if got := e.cpu.GPR(registers.PC); got != 0x300 {
		t.Errorf("PC = %#x, want 0x300 (privileged-instruction fault vector, no services installed)", got)
	}
}
