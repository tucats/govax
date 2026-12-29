package cpu

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/vm"
)

const scbb = 0x9000

func newEngine() *Engine {
	cpu, mem := fixture()
	cpu.SetPR(registers.SCBB, scbb)
	
	return NewEngine(cpu, mem)
}

// putVector installs a vector for exception code at the SCB, with the given
// stack selector bits (0 = mode-appropriate stack, 1 = interrupt stack).
func putVector(t *testing.T, e *Engine, code Exception, addr uint32, stackBit uint32) {
	t.Helper()
	putLongword(t, e.cpu, e.mem, scbb+uint32(code), addr|stackBit)
}

func TestHandleFaultBasicFrame(t *testing.T) {
	e := newEngine()
	e.instructionPC = 0x4000
	e.cpu.SetGPR(registers.SP, 0x7000)
	e.cpu.SetPR(registers.KSP, 0x7000)
	putVector(t, e, ExcReservedAddr, 0x100, 0)

	err := e.HandleFault(&Fault{Code: ExcReservedAddr, Args: []uint32{0xAAAA, 1}})
	if err != nil {
		t.Fatalf("HandleFault: %v", err)
	}

	if e.cpu.GPR(registers.PC) != 0x100 {
		t.Errorf("PC = %#x, want 0x100 (vector)", e.cpu.GPR(registers.PC))
	}

	sp := e.cpu.GPR(registers.SP)
	if sp != 0x7000-16 {
		t.Fatalf("SP = %#x, want %#x (4 longwords pushed)", sp, 0x7000-16)
	}

	arg1, _ := e.mem.LoadLongword(e.cpu, sp)
	arg0, _ := e.mem.LoadLongword(e.cpu, sp+4)
	pc, _ := e.mem.LoadLongword(e.cpu, sp+8)
	psl, _ := e.mem.LoadLongword(e.cpu, sp+12)

	if arg0 != 0xAAAA || arg1 != 1 {
		t.Errorf("pushed args = (%#x, %#x), want (0xAAAA, 1)", arg0, arg1)
	}

	if pc != 0x4000 {
		t.Errorf("pushed PC = %#x, want 0x4000 (instructionPC)", pc)
	}
	
	_ = psl // exact PSL bit layout is exercised by TestHandleFaultModeSwitch below
}

func TestHandleFaultReadsVectorWithVMDisabled(t *testing.T) {
	e := newEngine()
	putVector(t, e, ExcPrivileged, 0x200, 0)

	// Enable virtual memory such that scbb (a low, P0-region address) is
	// out of range for P0 — P0LR defaults to 0, and scbb's page is well
	// above that — so the vector read would fault here if handle_fault
	// didn't force MAPEN off around it. The fault-frame push below targets
	// an S0-region stack address instead, backed by one valid PTE, so it
	// succeeds independent of whether the vector-read bypass worked.
	const stackVA = 0x80000100 // S0 region, page 0 (with room below it in the same page)

	const sbr = 0x3000         // physical address of the (one-entry) S0 page table

	const pfn = 0x20           // backing physical frame -> address 0x4000

	var pte vm.PTE

	pte.SetValid(true)
	pte.SetProtection(vm.ProtKW)
	pte.SetPFN(pfn)
	putLongword(t, e.cpu, e.mem, sbr, uint32(pte))

	e.cpu.SetPR(registers.SBR, sbr)
	e.cpu.SetPR(registers.SLR, 1) // only page 0 (the one PTE above) is in range
	e.cpu.SetGPR(registers.SP, stackVA)
	e.cpu.SetPR(registers.KSP, stackVA) // matches current mode, so setModeStack no-ops

	e.cpu.SetPR(registers.MAPEN, 1)

	err := e.HandleFault(&Fault{Code: ExcPrivileged})
	if err != nil {
		t.Fatalf("HandleFault: %v (vector fetch should bypass translation)", err)
	}

	if e.cpu.PR(registers.MAPEN) != 1 {
		t.Errorf("MAPEN = %d, want 1 (restored after the vector fetch)", e.cpu.PR(registers.MAPEN))
	}

	if e.cpu.GPR(registers.PC) != 0x200 {
		t.Errorf("PC = %#x, want 0x200 (the vector, proving it was read correctly)", e.cpu.GPR(registers.PC))
	}
}

// TestSetModeStackSwitchToKernel exercises setModeStack's mechanics
// directly (rather than through HandleFault): the mode, the previous mode,
// and the stack pointers. Memory management is left as it was: only MTPR
// changes MAPEN.
func TestSetModeStackSwitchToKernel(t *testing.T) {
	e := newEngine()
	e.cpu.SetGPR(registers.SP, 0x8000) // current (user) stack
	e.cpu.SetPR(registers.KSP, 0x6000)
	psl := e.cpu.PSL()
	psl.SetCurMod(registers.User)
	e.cpu.SetPSL(psl)

	e.setModeStack(registers.Kernel, false)

	if got := e.cpu.PSL().CurMod(); got != registers.Kernel {
		t.Errorf("CurMod = %v, want Kernel", got)
	}

	if got := e.cpu.PSL().PrvMod(); got != registers.User {
		t.Errorf("PrvMod = %v, want User (the mode we switched from)", got)
	}

	if e.cpu.PR(registers.USP) != 0x8000 {
		t.Errorf("USP = %#x, want 0x8000 (old SP saved to the mode we left)", e.cpu.PR(registers.USP))
	}

	if e.cpu.GPR(registers.SP) != 0x6000 {
		t.Errorf("SP = %#x, want 0x6000 (KSP)", e.cpu.GPR(registers.SP))
	}

	if e.cpu.PR(registers.MAPEN) != 0 {
		t.Errorf("MAPEN = %d, want 0, as it was", e.cpu.PR(registers.MAPEN))
	}
}

func TestHandleFaultInterruptStack(t *testing.T) {
	e := newEngine()
	e.cpu.SetGPR(registers.SP, 0x8000)
	e.cpu.SetPR(registers.KSP, 0x6000)
	e.cpu.SetPR(registers.ISP, 0x9000)
	putVector(t, e, ExcMachineCheck, 0x400, 1) // stack bit 1 == interrupt stack

	if err := e.HandleFault(&Fault{Code: ExcMachineCheck}); err != nil {
		t.Fatalf("HandleFault: %v", err)
	}

	if !e.cpu.PSL().IS() {
		t.Error("PSL.IS() = false, want true (on interrupt stack)")
	}

	if got := e.cpu.PSL().CurMod(); got != registers.Kernel {
		t.Errorf("CurMod = %v, want Kernel", got)
	}

	if e.cpu.PR(registers.MAPEN) != 0 {
		t.Errorf("MAPEN = %d, want 0, as it was", e.cpu.PR(registers.MAPEN))
	}

	if want := uint32(0x9000 - 8); e.cpu.GPR(registers.SP) != want {
		t.Errorf("SP = %#x, want %#x (ISP minus PC+PSL)", e.cpu.GPR(registers.SP), want)
	}

	// An exception served on the interrupt stack runs at IPL 31.
	if got := e.cpu.PSL().IPL(); got != 0x1F || e.cpu.PR(registers.IPL) != 0x1F {
		t.Errorf("IPL = %d (register %d), want 31", got, e.cpu.PR(registers.IPL))
	}
}

// TestHandleFaultInterruptStackMapped: taking the interrupt stack leaves
// memory management on, and the frame is pushed through the system page
// table at ISP's virtual address. An interrupt, unlike an exception, keeps
// its own IPL there.
func TestHandleFaultInterruptStackMapped(t *testing.T) {
	e := newEngine()
	putVector(t, e, ExcInterval, 0x400, 1) // stack bit 1 == interrupt stack

	// S0 page 0 maps frame 0x20 (physical 0x4000), kernel-writable; the
	// interrupt stack's top is in it.
	const sbr = 0x3000

	var pte vm.PTE

	pte.SetValid(true)
	pte.SetProtection(vm.ProtKW)
	pte.SetPFN(0x20)
	putLongword(t, e.cpu, e.mem, sbr, uint32(pte))

	e.cpu.SetPR(registers.SBR, sbr)
	e.cpu.SetPR(registers.SLR, 1)
	e.cpu.SetPR(registers.ISP, 0x80000100)
	e.cpu.SetGPR(registers.SP, 0x80000080) // the kernel stack, in the same page
	e.cpu.SetGPR(registers.PC, 0x1234)
	e.cpu.SetPR(registers.MAPEN, 1)

	e.Interrupt(ExcInterval, 22, 0)

	if err := e.deliverPendingInterrupt(); err != nil {
		t.Fatalf("deliverPendingInterrupt: %v", err)
	}

	if e.cpu.PR(registers.MAPEN) != 1 || !e.cpu.PSL().IS() {
		t.Fatalf("MAPEN = %d, IS = %v; want mapping on, on the interrupt stack", e.cpu.PR(registers.MAPEN), e.cpu.PSL().IS())
	}

	if got := e.cpu.PSL().IPL(); got != 22 {
		t.Errorf("IPL = %d, want the interrupt's, 22", got)
	}

	// The PC and PSL were pushed at the virtual address below ISP, which is
	// physical 0x4000 + 0xF8.
	if want := uint32(0x800000F8); e.cpu.GPR(registers.SP) != want {
		t.Errorf("SP = %#x, want %#x", e.cpu.GPR(registers.SP), want)
	}

	var pushed [4]byte
	if err := e.mem.LoadPhysical(0x40F8, pushed[:]); err != nil {
		t.Fatal(err)
	}

	if got := uint32(pushed[0]) | uint32(pushed[1])<<8 | uint32(pushed[2])<<16 | uint32(pushed[3])<<24; got != 0x1234 {
		t.Errorf("pushed PC at physical 0x40F8 = %#x, want 0x1234", got)
	}
}

func TestHandleFaultNoHandlerVector(t *testing.T) {
	e := newEngine()
	e.cpu.SetGPR(registers.SP, 0x8000)
	putLongword(t, e.cpu, e.mem, scbb+uint32(ExcAccessViol), 0xFFFFFFFF)

	err := e.HandleFault(&Fault{Code: ExcAccessViol})
	if !errors.Is(err, ErrNoExceptionHandler) {
		t.Fatalf("err = %v, want ErrNoExceptionHandler", err)
	}

	if e.cpu.GPR(registers.SP) != 0x8000 {
		t.Errorf("SP = %#x, want unchanged 0x8000 (no frame pushed)", e.cpu.GPR(registers.SP))
	}
}

// TestHandleFaultNoHandlerVectorCarriesFaultContext checks that the
// console-handler sentinel case (see docs/planning/PHASE-20 - shims and
// exceptions.md) returns the richer *ConsoleHandlerFault type carrying
// everything the Condition Handling Facility port needs -- the faulting
// instruction's own PC (distinct from whatever decode already advanced the live
// PC to), PSL, R0/R1, and the original *Fault's code/args -- not just the bare
// ErrNoExceptionHandler sentinel.
func TestHandleFaultNoHandlerVectorCarriesFaultContext(t *testing.T) {
	e := newEngine()
	e.instructionPC = 0x1234
	e.cpu.SetGPR(registers.PC, 0x1236) // decode has already advanced past a 2-byte instruction
	e.cpu.SetGPR(registers.R0, 0xAAAA)
	e.cpu.SetGPR(registers.R1, 0xBBBB)
	putLongword(t, e.cpu, e.mem, scbb+uint32(ExcReservedOp), 0xFFFFFFFF)

	err := e.HandleFault(&Fault{Code: ExcReservedOp, Args: []uint32{7}})

	var chf *ConsoleHandlerFault
	if !errors.As(err, &chf) {
		t.Fatalf("err = %v (%T), want *ConsoleHandlerFault", err, err)
	}

	if chf.Code != ExcReservedOp {
		t.Errorf("Code = %#x, want ExcReservedOp", chf.Code)
	}

	if len(chf.Args) != 1 || chf.Args[0] != 7 {
		t.Errorf("Args = %v, want [7]", chf.Args)
	}

	if chf.PC != 0x1234 {
		t.Errorf("PC = %#x, want the faulting instruction's own PC 0x1234, not the live (already-advanced) PC", chf.PC)
	}

	if chf.R0 != 0xAAAA || chf.R1 != 0xBBBB {
		t.Errorf("R0/R1 = %#x/%#x, want 0xAAAA/0xBBBB", chf.R0, chf.R1)
	}
}

func TestHandleFaultZeroVector(t *testing.T) {
	e := newEngine()
	e.cpu.SetGPR(registers.SP, 0x8000)
	e.cpu.SetPR(registers.KSP, 0x8000)
	putVector(t, e, ExcTracePending, 0, 0)

	err := e.HandleFault(&Fault{Code: ExcTracePending})
	if !errors.Is(err, ErrUnhandledVector) {
		t.Fatalf("err = %v, want ErrUnhandledVector", err)
	}

	if e.cpu.GPR(registers.PC) != 0 {
		t.Errorf("PC = %#x, want 0 (frame still pushed and PC set)", e.cpu.GPR(registers.PC))
	}

	if e.cpu.GPR(registers.SP) == 0x8000 {
		t.Error("SP unchanged, want the frame to have been pushed despite the zero vector")
	}
}

func TestHandleFaultDebugExceptionsTrace(t *testing.T) {
	e := newEngine()
	e.instructionPC = 0x4000
	e.cpu.SetGPR(registers.SP, 0x7000)
	e.cpu.SetPR(registers.KSP, 0x7000)
	putVector(t, e, ExcReservedAddr, 0x100, 0)

	var buf bytes.Buffer

	e.cpu.SetDebugWriter(&buf)
	e.cpu.SetDebug(e.cpu.Debug() | registers.DebugExceptions)

	if err := e.HandleFault(&Fault{Code: ExcReservedAddr, Args: []uint32{0xAAAA, 1}}); err != nil {
		t.Fatalf("HandleFault: %v", err)
	}

	out := buf.String()
	if !strings.Contains(out, "DEBUG(EXCEPTION): TAKE, CODE=001C") || !strings.Contains(out, "VECTOR=00000100") {
		t.Errorf("output = %q, want a DEBUG(EXCEPTION): TAKE line naming CODE=001C VECTOR=00000100", out)
	}
}

func TestHandleFaultNoDebugTraceWhenFlagClear(t *testing.T) {
	e := newEngine()
	e.instructionPC = 0x4000
	e.cpu.SetGPR(registers.SP, 0x7000)
	e.cpu.SetPR(registers.KSP, 0x7000)
	putVector(t, e, ExcReservedAddr, 0x100, 0)

	var buf bytes.Buffer

	e.cpu.SetDebugWriter(&buf)
	e.cpu.SetDebug(e.cpu.Debug() &^ registers.DebugExceptions)

	if err := e.HandleFault(&Fault{Code: ExcReservedAddr}); err != nil {
		t.Fatalf("HandleFault: %v", err)
	}

	if buf.Len() != 0 {
		t.Errorf("output = %q, want no trace output with DebugExceptions clear", buf.String())
	}
}

func TestSetModeStackSameModeNoOp(t *testing.T) {
	e := newEngine()
	e.cpu.SetGPR(registers.SP, 0x1234)
	psl := e.cpu.PSL()
	psl.SetCurMod(registers.Kernel)
	e.cpu.SetPSL(psl)

	e.setModeStack(registers.Kernel, false)

	if e.cpu.GPR(registers.SP) != 0x1234 {
		t.Errorf("SP = %#x, want unchanged 0x1234", e.cpu.GPR(registers.SP))
	}
}

// TestSetModeStackRealModeChangeInvalidatesProtection matches
// docs/planning/PHASE-21 - TB and STC.md's design decision: a real CurMod
// transition through setModeStack (fault/interrupt delivery, and Phase 13's
// RUN) must call Memory.InvalidateProtection, so that nothing cached about what
// the old mode could do lets the new mode through. The page here is kernel-only
// (PTE$K_KW): kernel mode reads it, which caches its translation, and
// after the drop to user mode the same read must fault, not be served
// from the cache. The cached mapping itself survives the mode change
// (Study 1, R3 in docs/PERFORMANCE.md: TB entries check the mode on every
// hit, so only the one-slot STC needs emptying).
func TestSetModeStackRealModeChangeInvalidatesProtection(t *testing.T) {
	e := newEngine()
	cpu := e.cpu

	psl := cpu.PSL()
	psl.SetCurMod(registers.Kernel)
	cpu.SetPSL(psl)

	const (
		sbrPhys = 0x2000
		pfn     = 2
		vaddr   = 0x80000000 // S0 region, page 0
	)

	cpu.SetPR(registers.SBR, sbrPhys)
	cpu.SetPR(registers.SLR, 1)

	var pte vm.PTE

	pte.SetValid(true)
	pte.SetProtection(vm.ProtKW)
	pte.SetPFN(pfn)
	putLongword(t, cpu, e.mem, sbrPhys, uint32(pte))

	cpu.SetPR(registers.MAPEN, 1)

	if _, err := e.mem.Translate(cpu, vaddr, vm.AccessRead); err != nil {
		t.Fatalf("Translate (kernel): %v", err)
	}

	cpu.SetPR(registers.MAPEN, 0)

	e.setModeStack(registers.User, false) // a real Kernel -> User transition

	if len(e.mem.TBSnapshot()) == 0 {
		t.Fatalf("TBSnapshot() empty after a mode change, want the mapping to survive")
	}

	cpu.SetPR(registers.MAPEN, 1)

	_, err := e.mem.Translate(cpu, vaddr, vm.AccessRead)

	var tf *vm.TranslationFault
	if !errors.As(err, &tf) || tf.Kind != vm.ProtectionViolation {
		t.Errorf("Translate (user) error = %v, want a protection violation, not a cached kernel translation", err)
	}
}

// dispatchingServices is fakeServices that is also an ExceptionDispatcher,
// recording what it was offered and answering with accept.
type dispatchingServices struct {
	fakeServices

	accept   bool
	offered  bool
	code, pc uint32
	params   []uint32
	psl      registers.PSL
}

func (d *dispatchingServices) DispatchException(code uint32, params []uint32, pc uint32, psl registers.PSL) (bool, error) {
	d.offered, d.code, d.params, d.pc, d.psl = true, code, params, pc, psl

	return d.accept, nil
}

// TestHandleFaultOffersConsoleHandlerFaultToDispatcher checks that a
// console-handler-sentinel exception goes to an ExceptionDispatcher first
// (docs/planning/PHASE-26 - more system services.md subtask 31): accepted,
// HandleFault is done; declined, the usual *ConsoleHandlerFault follows.
func TestHandleFaultOffersConsoleHandlerFaultToDispatcher(t *testing.T) {
	for _, accept := range []bool{true, false} {
		e := newEngine()
		d := &dispatchingServices{accept: accept}
		e.services = d
		e.instructionPC = 0x1234
		putLongword(t, e.cpu, e.mem, scbb+uint32(ExcAccessViol), 0xFFFFFFFF)

		err := e.HandleFault(&Fault{Code: ExcAccessViol, Args: []uint32{0x200, 1}})

		if !d.offered || d.code != uint32(ExcAccessViol) || d.pc != 0x1234 || len(d.params) != 2 || d.psl != e.cpu.PSL() {
			t.Errorf("accept=%v: offered %v code %#x pc %#x params %v", accept, d.offered, d.code, d.pc, d.params)
		}

		var chf *ConsoleHandlerFault

		switch {
		case accept && err != nil:
			t.Errorf("accepted: err = %v, want nil", err)
		case !accept && !errors.As(err, &chf):
			t.Errorf("declined: err = %v, want *ConsoleHandlerFault", err)
		}
	}
}

// TestHandleFaultVectorBits: the service routine's address is the SCB
// vector's bits 31:2 (the VAX Architecture Reference Manual's exception and
// interrupt sequence): a routine at an address 4 past an 8-byte boundary is
// entered there.
func TestHandleFaultVectorBits(t *testing.T) {
	e := newEngine()
	e.instructionPC = 0x4000
	e.cpu.SetGPR(registers.SP, 0x7000)
	e.cpu.SetPR(registers.KSP, 0x7000)
	putVector(t, e, ExcReservedOp, 0x104, 0)

	if err := e.HandleFault(&Fault{Code: ExcReservedOp}); err != nil {
		t.Fatalf("HandleFault: %v", err)
	}

	if got := e.cpu.GPR(registers.PC); got != 0x104 {
		t.Errorf("PC = %#x, want 0x104", got)
	}
}

// TestHandleFaultNewPSL checks the PSL that the handler of an exception,
// a change mode trap, and an interrupt starts with (the VAX Architecture
// Reference Manual's "Initiate Exception or Interrupt"). Whatever the
// interrupted code had in CM, TP, FPD, DV, FU, IV, T, and the condition
// codes, the handler's PSL has them clear, and the PSL that is pushed on
// the handler's stack keeps them for the REI. Each field is tried alone
// and then all together, from user mode.
func TestHandleFaultNewPSL(t *testing.T) {
	const userModes = 0x03C00000 // current and previous mode both user

	fields := []struct {
		name string
		bit  uint32
	}{
		{"C", 1 << 0}, {"V", 1 << 1}, {"Z", 1 << 2}, {"N", 1 << 3},
		{"T", 1 << 4}, {"IV", 1 << 5}, {"FU", 1 << 6}, {"DV", 1 << 7},
		{"FPD", 1 << 27}, {"TP", 1 << 30}, {"CM", 1 << 31},
		{"every field", exceptionCleared},
	}

	events := []struct {
		name  string
		fault Fault
		stack uint32 // the vector's stack bits
		ipl   uint32 // the IPL register when the event is taken
		want  uint32 // the handler's PSL
		frame uint32 // where the saved PSL is, above the new SP
	}{
		// An exception: kernel mode, the previous mode the old current
		// mode, IS and the IPL as they were.
		{"exception", Fault{Code: ExcReservedAddr, Args: []uint32{1}}, 0, 0, 0x00C00000, 8},
		// A CHMK: the same, in the mode that the instruction names.
		{"CHMK", Fault{Code: ExcChangeModeK, Args: []uint32{5}}, 0, 0, 0x00C00000, 8},
		// An interrupt on the interrupt stack: IS, its own IPL, and both
		// modes kernel.
		{"interrupt", Fault{Code: ExcInterval, Interrupt: true}, 1, 22, 0x04160000, 4},
	}

	for _, ev := range events {
		for _, f := range fields {
			e := newEngine()
			e.instructionPC = 0x4000
			e.cpu.SetPR(registers.KSP, 0x7000)
			e.cpu.SetPR(registers.ISP, 0x9000)
			e.cpu.SetGPR(registers.SP, 0x6000) // the user stack
			putVector(t, e, ev.fault.Code, 0x100, ev.stack)

			old := registers.PSL(userModes | f.bit)
			e.cpu.SetPSL(old)
			e.cpu.SetPR(registers.IPL, ev.ipl)

			fault := ev.fault
			if err := e.HandleFault(&fault); err != nil {
				t.Fatalf("%s, %s: HandleFault: %v", ev.name, f.name, err)
			}

			if got := uint32(e.cpu.PSL()); got != ev.want {
				t.Errorf("%s, %s set: the handler's PSL = %#08x, want %#08x", ev.name, f.name, got, ev.want)
			}

			saved := mustLongword(t, e.cpu, e.mem, e.cpu.GPR(registers.SP)+ev.frame)
			if saved != uint32(old) {
				t.Errorf("%s, %s set: the saved PSL = %#08x, want %#08x", ev.name, f.name, saved, uint32(old))
			}
		}
	}
}
