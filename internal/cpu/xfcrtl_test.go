package cpu

import (
	"testing"

	"github.com/tucats/govax/internal/registers"
)

// The XFC selectors a run-time library image's routines use
// (docs/planning/PHASE-175 - RTL images.md, B.4): XFC$RTLSHIM and
// XFC$RTLJSB pass a key, the image's number in the high word and the
// routine's vector offset in the low word, to the services' RTLShim and
// RTLJSBShim. Everything after the lookup is XFC$SHIM's and
// XFC$JSBSHIM's, so these tests check what reaches the services and
// that the result handling is shared.

// rtlKey is a key as the images write it: LIBRTL (image 1), offset
// ^X0478, LIB$PUT_OUTPUT's entry.
const rtlKey = 1<<16 | 0x0478

// TestEmulXfcRTLShim: XFC$RTLSHIM hands R0, the key, to RTLShim, not
// Shim, and leaves the routine's result in R0.
func TestEmulXfcRTLShim(t *testing.T) {
	t.Parallel()

	e, f := xfcEngine()
	f.shimHandled = true
	f.shimRC = 0xAB

	e.cpu.SetGPR(registers.R0, rtlKey)
	stepInstruction(t, e, 0xFC, xfcRTLShim)

	if f.rtlKey != rtlKey || f.shimCode != 0 {
		t.Errorf("RTLShim's key = %#x, Shim's code = %d; want %#x and no call of Shim", f.rtlKey, f.shimCode, rtlKey)
	}

	if got := e.cpu.GPR(registers.R0); got != 0xAB {
		t.Errorf("R0 = %#x, want 0xab", got)
	}
}

// TestEmulXfcRTLShimWait: a routine that waits runs again, with R0
// still its key, as XFC$SHIM's does.
func TestEmulXfcRTLShimWait(t *testing.T) {
	t.Parallel()

	e, f := xfcEngine()
	f.shimHandled = true
	f.shimErr = ErrServiceWait

	e.cpu.SetGPR(registers.R0, rtlKey)
	e.cpu.SetGPR(registers.PC, base)
	putBytes(t, e.cpu, e.mem, base, 0xFC, xfcRTLShim, 0x01) // then NOP

	for i := range 2 {
		if err := e.Step(); err != nil {
			t.Fatalf("Step %d: %v", i, err)
		}

		if pc, r0 := e.cpu.GPR(registers.PC), e.cpu.GPR(registers.R0); pc != base || r0 != rtlKey {
			t.Fatalf("after a waiting routine: PC %#x, R0 %#x; want %#x and the key", pc, r0, base)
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

// TestEmulXfcRTLShimUnhandledFaults: a key of no library is a reserved
// operand fault, as an unknown shim code is.
func TestEmulXfcRTLShimUnhandledFaults(t *testing.T) {
	t.Parallel()

	e := newEngine()
	e.cpu.SetGPR(registers.SP, 0x7000)
	e.cpu.SetPR(registers.KSP, 0x7000)
	e.SetSystemServices(&fakeServices{shimHandled: false})
	putVector(t, e, ExcReservedOp, 0x300, 0)

	e.cpu.SetGPR(registers.R0, 0xFFFF0000)
	stepInstruction(t, e, 0xFC, xfcRTLShim)

	if got := e.cpu.GPR(registers.PC); got != 0x300 {
		t.Errorf("PC = %#x, want 0x300 (reserved-operand fault vector)", got)
	}
}

// TestEmulXfcRTLJSB: a JSB routine's stub (PUSHL #key, XFC #XFC$RTLJSB,
// RSB) pops the key, so the routine sees the JSB's return address on
// top of the stack, and RSB returns to the caller.
func TestEmulXfcRTLJSB(t *testing.T) {
	t.Parallel()

	e, f := xfcEngine()
	f.shimHandled = true
	f.jsbRun = func() {
		ret, _ := e.mem.LoadLongword(e.cpu, e.cpu.GPR(registers.SP))
		e.cpu.SetGPR(registers.R1, ret)
	}

	stub := jsbStub(rtlKey)
	stub[7] = xfcRTLJSB

	e.cpu.SetGPR(registers.SP, 0x7000)
	e.cpu.SetGPR(registers.PC, base)
	putBytes(t, e.cpu, e.mem, base, 0x16, 0x9F, 0x00, 0x20, 0x00, 0x00, 0x01) // JSB @#^X2000; NOP
	putBytes(t, e.cpu, e.mem, 0x2000, stub...)

	for i := range 4 { // JSB, PUSHL, XFC, RSB
		if err := e.Step(); err != nil {
			t.Fatalf("Step %d: %v", i, err)
		}
	}

	if f.rtlJSBKey != rtlKey || f.jsbCode != 0 {
		t.Errorf("RTLJSBShim's key = %#x, JSBShim's code = %d; want %#x and no call of JSBShim", f.rtlJSBKey, f.jsbCode, rtlKey)
	}

	if r1 := e.cpu.GPR(registers.R1); r1 != base+6 {
		t.Errorf("the routine saw %#x on top of the stack, want the return address %#x", r1, base+6)
	}

	if pc, sp := e.cpu.GPR(registers.PC), e.cpu.GPR(registers.SP); pc != base+6 || sp != 0x7000 {
		t.Errorf("after RSB PC = %#x, SP = %#x; want %#x and 0x7000", pc, sp, base+6)
	}
}
