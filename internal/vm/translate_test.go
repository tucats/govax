package vm

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/registers"
)

// Fixture layout for the P0/S0 translation tests below:
//
//   - sysPTBase (physical): the S0 system page table itself. SBR points
//     here directly — S0 PTEs are read without a recursive translation.
//   - System virtual page 1 (address sysBase+pageSize) is mapped by
//     sysPTBase's PTE index 1 onto p0PTPhys, where P0's own page table
//     lives — exercising the real C source behavior that a process page
//     table is itself found via a (here, one-level) system-space
//     translation.
//   - P0BR is set to that system virtual address, so P0 page N's PTE is
//     found at p0PTPhys + N*4.
//   - Each valid P0 PTE maps its page onto physical page ptBase/pageSize+N.
const (
	sysPTBase = 0x2000     // physical: S0's own page table
	p0PTPhys  = 0x3000     // physical: P0's page table entries
	ptBase    = 0x1000     // physical: P0's mapped data pages
	sysBase   = 0x80000000 // virtual base of S0 space (region bits == 2)
)

func newTranslateFixture(t *testing.T, npages int) (*registers.CPU, *Memory) {
	t.Helper()

	cpu := registers.New()
	mem := NewMemory(1 << 20) // 1MB of RAM

	cpu.SetPR(registers.MAPEN, 1)

	cpu.SetPR(registers.SBR, sysPTBase)
	cpu.SetPR(registers.SLR, uint32(npages))

	var s0pte PTE

	s0pte.SetValid(true)
	s0pte.SetProtection(ProtUW)
	s0pte.SetPFN(p0PTPhys >> 9)

	if err := mem.writePhysLongword(sysPTBase+1*4, uint32(s0pte)); err != nil {
		t.Fatalf("seed S0 PTE: %v", err)
	}

	cpu.SetPR(registers.P0BR, sysBase+pageSize) // system virtual page 1
	cpu.SetPR(registers.P0LR, uint32(npages))

	for i := 0; i < npages; i++ {
		var pte PTE

		pte.SetValid(true)
		pte.SetProtection(ProtUW) // wide open, so tests can focus on one thing
		pte.SetPFN((ptBase >> 9) + uint32(i))

		if err := mem.writePhysLongword(p0PTPhys+uint32(i)*4, uint32(pte)); err != nil {
			t.Fatalf("seed P0 PTE %d: %v", i, err)
		}
	}

	return cpu, mem
}

func TestTranslateMAPENDisabledIsIdentity(t *testing.T) {
	cpu := registers.New() // MAPEN == 0
	mem := NewMemory(1 << 16)

	got, err := mem.Translate(cpu, 0xDEADBE00, AccessRead)
	if err != nil {
		t.Fatalf("Translate: %v", err)
	}

	if got != 0xDEADBE00 {
		t.Errorf("Translate() = %#08x, want identity 0xDEADBE00", got)
	}
}

func TestTranslateP0RoundTrip(t *testing.T) {
	cpu, mem := newTranslateFixture(t, 4)

	// P0 page 2, virtual address region 0, page 2, byte 0x10.
	vaddr := uint32(2*pageSize) + 0x10

	got, err := mem.Translate(cpu, vaddr, AccessRead)
	if err != nil {
		t.Fatalf("Translate: %v", err)
	}

	wantPhys := uint32(ptBase+2*pageSize) + 0x10
	if got != wantPhys {
		t.Errorf("Translate(%#08x) = %#08x, want %#08x", vaddr, got, wantPhys)
	}
}

// TestTranslateDebugVMAndTBTrace matches vm.c's own DBG_VM/DBG_TB behavior
// now that Translate has a real translation-buffer cache (docs/planning/PHASE-21 - TB
// and STC.md): DBG_VM traces every full page-table walk (a cold TB miss);
// DBG_TB traces only an actual TB cache *hit*, never a miss -- vm.c's own
// DBG_TB printf only exists on the tb_hit path, there is no equivalent trace on
// a miss.
func TestTranslateDebugVMAndTBTrace(t *testing.T) {
	cpu, mem := newTranslateFixture(t, 4)

	var buf bytes.Buffer

	cpu.SetDebugWriter(&buf)
	cpu.SetDebug(registers.DebugVM | registers.DebugTB)

	addrA := uint32(2*pageSize) + 0x10 // VA=00000410
	addrB := uint32(3*pageSize) + 0x20 // VA=00000620, a different TB slot

	if _, err := mem.Translate(cpu, addrA, AccessRead); err != nil {
		t.Fatalf("Translate A: %v", err)
	}

	if _, err := mem.Translate(cpu, addrB, AccessRead); err != nil {
		t.Fatalf("Translate B: %v", err)
	}

	out := buf.String()
	if !strings.Contains(out, "DEBUG(VM): VA=00000410") {
		t.Errorf("output = %q, want a DEBUG(VM) line naming VA=00000410", out)
	}

	if !strings.Contains(out, "DEBUG(VM): VA=00000620") {
		t.Errorf("output = %q, want a DEBUG(VM) line naming VA=00000620", out)
	}

	// Not asserting the absence of DEBUG(TB) here: this fixture's P0 page
	// table lives entirely within one system page (newTranslateFixture's
	// own doc comment), so B's own recursive PTE-address lookup
	// legitimately hits the TB slot A's own recursive lookup populated
	// moments earlier -- a real, faithful TB hit, not a test artifact.

	buf.Reset()

	// The STC's one slot now points at B, so re-translating A misses the
	// STC but should hit A's still-cached 128-entry TB slot.
	if _, err := mem.Translate(cpu, addrA, AccessRead); err != nil {
		t.Fatalf("Translate A again: %v", err)
	}

	out = buf.String()
	if !strings.Contains(out, "DEBUG(TB):  TB CACHE HIT") || !strings.Contains(out, "VA=00000410") {
		t.Errorf("output = %q, want a DEBUG(TB) cache-hit line naming VA=00000410", out)
	}

	if strings.Contains(out, "DEBUG(VM)") {
		t.Errorf("output = %q, want no DEBUG(VM) line on a TB cache hit -- no full walk happens", out)
	}
}

func TestTranslateNoDebugTraceWhenFlagsClear(t *testing.T) {
	cpu, mem := newTranslateFixture(t, 4)

	var buf bytes.Buffer

	cpu.SetDebugWriter(&buf)
	cpu.SetDebug(0)

	vaddr := uint32(2*pageSize) + 0x10
	if _, err := mem.Translate(cpu, vaddr, AccessRead); err != nil {
		t.Fatalf("Translate: %v", err)
	}

	if buf.Len() != 0 {
		t.Errorf("output = %q, want no trace output with VM/TB flags clear", buf.String())
	}
}

func TestTranslateP0LengthViolation(t *testing.T) {
	cpu, mem := newTranslateFixture(t, 4)

	// Page 4 is beyond P0LR == 4 (the last page is 3).
	vaddr := uint32(4 * pageSize)
	_, err := mem.Translate(cpu, vaddr, AccessRead)

	assertAccessViolation(t, err, vaddr)
}

func TestLookupPTEP0RoundTrip(t *testing.T) {
	cpu, mem := newTranslateFixture(t, 4)

	vaddr := uint32(2*pageSize) + 0x10

	region, pteAddr, pte, err := mem.LookupPTE(cpu, vaddr)
	if err != nil {
		t.Fatalf("LookupPTE: %v", err)
	}

	if region != 0 {
		t.Errorf("region = %d, want 0 (P0)", region)
	}

	wantPTEAddr := cpu.PR(registers.P0BR) + 2*4
	if pteAddr != wantPTEAddr {
		t.Errorf("pteAddr = %#08x, want %#08x", pteAddr, wantPTEAddr)
	}

	if !pte.Valid() {
		t.Error("expected the PTE to be valid")
	}

	wantPFN := uint32(ptBase>>9) + 2
	if pte.PFN() != wantPFN {
		t.Errorf("PFN = %#x, want %#x", pte.PFN(), wantPFN)
	}
}

// LookupPTE must report an invalid or protection-denying PTE's raw
// contents rather than erroring, unlike Translate -- SHOW PAGE's whole
// point is to inspect pages Translate itself would refuse to use.
func TestLookupPTEReportsInvalidPageWithoutError(t *testing.T) {
	cpu, mem := newTranslateFixture(t, 4)

	vaddr := uint32(1 * pageSize)
	pteAddr := uint32(p0PTPhys) + 1*4 // physical: see newTranslateFixture's layout comment

	raw, err := mem.readPhysLongword(pteAddr)
	if err != nil {
		t.Fatalf("readPhysLongword: %v", err)
	}

	pte := PTE(raw)
	pte.SetValid(false)

	if err := mem.writePhysLongword(pteAddr, uint32(pte)); err != nil {
		t.Fatalf("writePhysLongword: %v", err)
	}

	_, _, got, err := mem.LookupPTE(cpu, vaddr)
	if err != nil {
		t.Fatalf("LookupPTE: %v", err)
	}

	if got.Valid() {
		t.Error("expected LookupPTE to report the invalid bit as-is")
	}
}

// StorePTE is LookupPTE's write-side counterpart (SET PTE/SET PAGE) — this
// checks a round trip through a recursively-translated P0 PTE actually
// lands at the same physical PTE address LookupPTE itself reports.
func TestStorePTEP0RoundTrip(t *testing.T) {
	cpu, mem := newTranslateFixture(t, 4)

	vaddr := uint32(2*pageSize) + 0x10

	_, _, pte, err := mem.LookupPTE(cpu, vaddr)
	if err != nil {
		t.Fatalf("LookupPTE: %v", err)
	}

	pte.SetProtection(ProtKR)
	pte.SetPFN(0x77)

	if err := mem.StorePTE(cpu, vaddr, pte); err != nil {
		t.Fatalf("StorePTE: %v", err)
	}

	_, _, got, err := mem.LookupPTE(cpu, vaddr)
	if err != nil {
		t.Fatalf("LookupPTE after StorePTE: %v", err)
	}

	if got.Protection() != ProtKR {
		t.Errorf("Protection() = %s, want KR", got.Protection())
	}

	if got.PFN() != 0x77 {
		t.Errorf("PFN() = %#x, want 0x77", got.PFN())
	}
}

func TestStorePTES0RoundTrip(t *testing.T) {
	cpu, mem := newTranslateFixture(t, 4)

	vaddr := uint32(sysBase) // region 2 (S0), page 0 -- within SLR (npages == 4)

	_, _, pte, err := mem.LookupPTE(cpu, vaddr)
	if err != nil {
		t.Fatalf("LookupPTE: %v", err)
	}

	pte.SetValid(true)
	pte.SetPFN(0x55)

	if err := mem.StorePTE(cpu, vaddr, pte); err != nil {
		t.Fatalf("StorePTE: %v", err)
	}

	_, _, got, err := mem.LookupPTE(cpu, vaddr)
	if err != nil {
		t.Fatalf("LookupPTE after StorePTE: %v", err)
	}

	if got.PFN() != 0x55 {
		t.Errorf("PFN() = %#x, want 0x55", got.PFN())
	}
}

func TestStorePTEMAPENDisabledFaults(t *testing.T) {
	cpu, mem := newTranslateFixture(t, 4)
	cpu.SetPR(registers.MAPEN, 0)

	err := mem.StorePTE(cpu, 0x1000, PTE(0))
	assertAccessViolation(t, err, 0x1000)
}

func TestStorePTELengthViolation(t *testing.T) {
	cpu, mem := newTranslateFixture(t, 4)

	vaddr := uint32(4 * pageSize) // beyond P0LR == 4 (the last page is 3)
	err := mem.StorePTE(cpu, vaddr, PTE(0))
	assertAccessViolation(t, err, vaddr)
}

func TestLookupPTEMAPENDisabledFaults(t *testing.T) {
	cpu, mem := newTranslateFixture(t, 4)
	cpu.SetPR(registers.MAPEN, 0)

	_, _, _, err := mem.LookupPTE(cpu, 0x1000) //nolint:dogsled
	assertAccessViolation(t, err, 0x1000)
}

func TestLookupPTELengthViolation(t *testing.T) {
	cpu, mem := newTranslateFixture(t, 4)

	vaddr := uint32(4 * pageSize) // beyond P0LR == 4 (the last page is 3)
	_, _, _, err := mem.LookupPTE(cpu, vaddr) //nolint:dogsled
	assertAccessViolation(t, err, vaddr)
}

func TestTranslateP1LengthViolation(t *testing.T) {
	cpu, mem := newTranslateFixture(t, 4)

	// P1 space is region 1 (top bits 01); P1LR semantics are inverted: a
	// page exists only if page >= P1LR (P1 grows down from its top). With
	// P1LR at 2, pages 0 and 1 must fault.
	cpu.SetPR(registers.P1LR, 2)

	for _, page := range []uint32{0, 1} {
		vaddr := uint32(1)<<30 | page*pageSize // region 1
		_, err := mem.Translate(cpu, vaddr, AccessRead)
		assertAccessViolation(t, err, vaddr)
	}
}

// TestTranslateLengthBoundaries pins the architecture's length rule
// (VAX Architecture Reference Manual, chapter 4): a P0 or S0 page number
// must be less than P0LR or SLR, and a P1 page number at least P1LR. The
// page exactly at each limit is the boundary case.
func TestTranslateLengthBoundaries(t *testing.T) {
	cpu, mem := newTranslateFixture(t, 4)

	// P0: page 3 (P0LR-1) exists, page 4 (P0LR) doesn't.
	if _, err := mem.Translate(cpu, 3*pageSize, AccessRead); err != nil {
		t.Errorf("P0 page P0LR-1: %v", err)
	}

	assertAccessViolation(t, func() error { _, err := mem.Translate(cpu, 4*pageSize, AccessRead); return err }(), 4*pageSize)

	// S0: page 4 (SLR) doesn't exist; LookupPTE and StorePTE agree.
	s0 := uint32(sysBase + 4*pageSize)

	_, _, _, err := mem.LookupPTE(cpu, s0) //nolint:dogsled
	assertAccessViolation(t, err, s0)
	assertAccessViolation(t, mem.StorePTE(cpu, s0, 0), s0)

	// P1: with P1LR = 5, page 5's PTE is P1BR+5*4. Point P1BR so that PTE
	// is P0's page-table entry 0 (a valid page), and page 5 translates,
	// while page 4 is a length violation.
	cpu.SetPR(registers.P1LR, 5)
	cpu.SetPR(registers.P1BR, sysBase+pageSize-5*4)

	p1 := uint32(1)<<30 | 5*pageSize

	if _, err := mem.Translate(cpu, p1, AccessRead); err != nil {
		t.Errorf("P1 page P1LR: %v", err)
	}

	assertAccessViolation(t, func() error { _, err := mem.Translate(cpu, p1-pageSize, AccessRead); return err }(), p1-pageSize)
}

func TestTranslateS1AlwaysFaults(t *testing.T) {
	cpu, mem := newTranslateFixture(t, 4)

	vaddr := uint32(3) << 30 // region 3 (S1), unsupported
	_, err := mem.Translate(cpu, vaddr, AccessRead)
	assertAccessViolation(t, err, vaddr)
}

func TestTranslateS0LengthViolation(t *testing.T) {
	cpu, mem := newTranslateFixture(t, 4)

	vaddr := (uint32(2) << 30) | (4 * pageSize) // S0 page 4, beyond SLR == 4
	_, err := mem.Translate(cpu, vaddr, AccessRead)
	assertAccessViolation(t, err, vaddr)
}

func TestTranslateProtectionViolation(t *testing.T) {
	cpu, mem := newTranslateFixture(t, 4)

	// Narrow P0 page 1's protection to kernel-only, then access it from
	// user mode.
	var pte PTE

	pte.SetValid(true)
	pte.SetProtection(ProtKW)
	pte.SetPFN(ptBase >> 9)

	if err := mem.writePhysLongword(p0PTPhys+1*4, uint32(pte)); err != nil {
		t.Fatalf("seed PTE: %v", err)
	}

	psl := cpu.PSL()
	psl.SetCurMod(registers.User)
	cpu.SetPSL(psl)

	vaddr := uint32(1 * pageSize)
	_, err := mem.Translate(cpu, vaddr, AccessRead)

	var tf *TranslationFault

	if !errors.As(err, &tf) {
		t.Fatalf("error = %v (%T), want *TranslationFault", err, err)
	}

	if tf.Kind != ProtectionViolation {
		t.Errorf("Kind = %v, want ProtectionViolation (not AccessViolation -- see docs/DEVIATIONS.md's now-resolved length-vs-protection subcode finding)", tf.Kind)
	}

	if tf.Addr != vaddr {
		t.Errorf("Addr = %#08x, want %#08x", tf.Addr, vaddr)
	}
}

func TestTranslateInvalidPageIsTNV(t *testing.T) {
	cpu, mem := newTranslateFixture(t, 4)

	var pte PTE

	pte.SetValid(false)
	pte.SetProtection(ProtUW)

	if err := mem.writePhysLongword(p0PTPhys+1*4, uint32(pte)); err != nil {
		t.Fatalf("seed PTE: %v", err)
	}

	vaddr := uint32(1 * pageSize)
	_, err := mem.Translate(cpu, vaddr, AccessRead)

	var tf *TranslationFault

	if !errors.As(err, &tf) {
		t.Fatalf("Translate error = %v (%T), want *TranslationFault", err, err)
	}

	if tf.Kind != TranslationNotValid {
		t.Errorf("Kind = %v, want TranslationNotValid", tf.Kind)
	}

	if tf.Addr != vaddr {
		t.Errorf("Addr = %#08x, want %#08x", tf.Addr, vaddr)
	}
}

// TestTranslateDemandPagesInvalidPTE covers the DYNVM demand-paging path:
// once SetVMValid(true) has run (VMINIT's own equivalent), Translate no
// longer faults TNV on an invalid-but-in-range, protection-permitted PTE —
// it claims a free physical page via AllocatePage and updates the PTE in
// place, matching vm.c's validate_page as called from its own vm().
func TestTranslateDemandPagesInvalidPTE(t *testing.T) {
	cpu, mem := newTranslateFixture(t, 4)
	mem.SetVMValid(true)

	pteAddr := uint32(p0PTPhys + 1*4)

	var pte PTE

	pte.SetValid(false)
	pte.SetProtection(ProtUW)

	if err := mem.writePhysLongword(pteAddr, uint32(pte)); err != nil {
		t.Fatalf("seed PTE: %v", err)
	}

	vaddr := uint32(1 * pageSize)

	paddr, err := mem.Translate(cpu, vaddr, AccessRead)
	if err != nil {
		t.Fatalf("Translate: want demand paging to succeed, got %v", err)
	}

	raw, err := mem.readPhysLongword(pteAddr)
	if err != nil {
		t.Fatalf("read PTE after demand paging: %v", err)
	}

	got := PTE(raw)
	if !got.Valid() {
		t.Error("PTE not marked valid after demand paging")
	}

	if paddr != got.PFN()<<9 {
		t.Errorf("Translate returned %#08x, want it to match the newly assigned PFN (%#08x)", paddr, got.PFN()<<9)
	}

	if got.PFN() == 0 {
		t.Error("demand paging assigned physical page 0, want it reserved/unallocatable")
	}
}

// TestTranslateDemandPagingExhausted covers AllocatePage returning no free
// page: Translate must still fault TNV, exactly as it did before demand
// paging existed, rather than silently returning a bogus translation.
func TestTranslateDemandPagingExhausted(t *testing.T) {
	cpu, mem := newTranslateFixture(t, 4)
	mem.SetVMValid(true)

	// Claim every physical page this 1MB fixture has, so AllocatePage has
	// nothing left to hand out.
	for {
		if _, ok := mem.AllocatePage(); !ok {
			break
		}
	}

	pteAddr := uint32(p0PTPhys + 1*4)

	var pte PTE

	pte.SetValid(false)
	pte.SetProtection(ProtUW)

	if err := mem.writePhysLongword(pteAddr, uint32(pte)); err != nil {
		t.Fatalf("seed PTE: %v", err)
	}

	vaddr := uint32(1 * pageSize)
	_, err := mem.Translate(cpu, vaddr, AccessRead)

	var tf *TranslationFault
	if !errors.As(err, &tf) {
		t.Fatalf("Translate error = %v (%T), want *TranslationFault", err, err)
	}

	if tf.Kind != TranslationNotValid {
		t.Errorf("Kind = %v, want TranslationNotValid", tf.Kind)
	}
}

func TestTranslateSetsModifyBitOnFirstWrite(t *testing.T) {
	cpu, mem := newTranslateFixture(t, 4)

	pteAddr := uint32(p0PTPhys + 1*4)

	raw, err := mem.readPhysLongword(pteAddr)
	if err != nil {
		t.Fatalf("read PTE: %v", err)
	}

	if PTE(raw).Modified() {
		t.Fatal("fixture PTE already has M set, test needs it clear")
	}

	vaddr := uint32(1 * pageSize)
	if _, err := mem.Translate(cpu, vaddr, AccessWrite); err != nil {
		t.Fatalf("Translate (write): %v", err)
	}

	raw, err = mem.readPhysLongword(pteAddr)
	if err != nil {
		t.Fatalf("read PTE after write: %v", err)
	}

	if !PTE(raw).Modified() {
		t.Error("M bit not set after first write translation")
	}

	// A read should never set the M bit.
	pte := PTE(raw)
	pte.SetModified(false)

	if err := mem.writePhysLongword(pteAddr, uint32(pte)); err != nil {
		t.Fatalf("reset M bit: %v", err)
	}

	if _, err := mem.Translate(cpu, vaddr, AccessRead); err != nil {
		t.Fatalf("Translate (read): %v", err)
	}

	raw, _ = mem.readPhysLongword(pteAddr)
	if PTE(raw).Modified() {
		t.Error("M bit set by a read translation")
	}
}

func TestTranslateFaultErrorMessages(t *testing.T) {
	av := &TranslationFault{Kind: AccessViolation, Addr: 0x1234}
	if av.Error() == "" {
		t.Error("AccessViolation Error() returned an empty string")
	}

	tnv := &TranslationFault{Kind: TranslationNotValid, Addr: 0x1234}
	if tnv.Error() == "" {
		t.Error("TranslationNotValid Error() returned an empty string")
	}

	if av.Error() == tnv.Error() {
		t.Error("AccessViolation and TranslationNotValid produced identical messages")
	}
}

// TestTranslateP0PTEItselfFaults exercises the recursive translation of a
// P0 PTE's own (system-virtual) address failing — here, because P0BR points
// at a system page beyond SLR — and checks that failure propagates out of
// the outer P0 translation rather than being masked.
func TestTranslateP0PTEItselfFaults(t *testing.T) {
	cpu, mem := newTranslateFixture(t, 4)

	// Point P0BR at a system virtual page number beyond SLR (4 pages), so the
	// recursive S0 translation of the PTE address itself faults.
	cpu.SetPR(registers.P0BR, sysBase+10*pageSize)

	vaddr := uint32(0)
	_, err := mem.Translate(cpu, vaddr, AccessRead)

	var tf *TranslationFault
	if !errors.As(err, &tf) {
		t.Fatalf("error = %v (%T), want *TranslationFault", err, err)
	}
	
	if tf.Kind != AccessViolation {
		t.Errorf("Kind = %v, want AccessViolation", tf.Kind)
	}
}

func assertAccessViolation(t *testing.T, err error, wantAddr uint32) {
	t.Helper()

	var tf *TranslationFault

	if !errors.As(err, &tf) {
		t.Fatalf("error = %v (%T), want *TranslationFault", err, err)
	}

	if tf.Kind != AccessViolation {
		t.Errorf("Kind = %v, want AccessViolation", tf.Kind)
	}

	if tf.Addr != wantAddr {
		t.Errorf("Addr = %#08x, want %#08x", tf.Addr, wantAddr)
	}
}

// TestReasonMasks checks each fault's reason mask against the
// architecture's bits (Phase 67): 1 for a length violation, 2 for a fault
// on the process PTE's own reference (reported at the access's address),
// 4 for a write; a read protection violation's mask is 0.
func TestReasonMasks(t *testing.T) {
	type want struct {
		kind FaultKind
		mask byte
	}

	check := func(name string, err error, addr uint32, w want) {
		t.Helper()

		var tf *TranslationFault
		if !errors.As(err, &tf) {
			t.Fatalf("%s: error = %v, want a *TranslationFault", name, err)
		}

		if tf.Kind != w.kind || tf.Mask != w.mask || tf.Addr != addr {
			t.Errorf("%s: fault = %+v, want kind %d, mask %d, address %#x", name, *tf, w.kind, w.mask, addr)
		}
	}

	cpu, mem := newTranslateFixture(t, 4)

	past := uint32(4*pageSize) + 8

	_, err := mem.Translate(cpu, past, AccessRead)
	check("read past P0", err, past, want{AccessViolation, MaskLength})

	_, err = mem.Translate(cpu, past, AccessWrite)
	check("write past P0", err, past, want{AccessViolation, MaskLength | MaskWrite})

	setProtection(t, mem, 1, ProtKW)

	psl := cpu.PSL()
	user := psl
	user.SetCurMod(registers.User)
	cpu.SetPSL(user)

	kw := uint32(pageSize) + 4

	_, err = mem.Translate(cpu, kw, AccessRead)
	check("user read of KW", err, kw, want{ProtectionViolation, 0})

	_, err = mem.Translate(cpu, kw, AccessWrite)
	check("user write of KW", err, kw, want{ProtectionViolation, MaskWrite})

	cpu.SetPSL(psl)

	// P0 page 128's PTE is in S0 page 2, which the fixture's system page
	// table leaves no-access: a protection violation on the PTE's
	// reference. With SLR at 2, S0 page 2 is past the system table: a
	// length violation on the reference.
	cpu.SetPR(registers.P0LR, 256)

	far := uint32(128*pageSize) + 12

	_, err = mem.Translate(cpu, far, AccessWrite)
	check("write, PTE no-access", err, far, want{ProtectionViolation, MaskPTERef | MaskWrite})

	_, err = mem.TranslateIn(cpu, CurrentAddressSpace(cpu), far, AccessRead)
	check("TranslateIn read, PTE no-access", err, far, want{ProtectionViolation, MaskPTERef})

	cpu.SetPR(registers.SLR, 2)

	_, err = mem.Translate(cpu, far, AccessRead)
	check("read, PTE past SLR", err, far, want{AccessViolation, MaskPTERef | MaskLength})
}

// TestPTEReferenceIsKernelRead: the VAX reads a process page table entry
// as kernel mode, whatever mode the access is made in (translatePTE). A
// user-mode program's access to its own P0 page goes through even when the
// S0 page holding its page table is kernel-only, and only a system PTE
// that gives kernel mode no access stops it, as a protection violation on
// the PTE's reference. The kernel-mode reference mustn't leave the STC
// letting user mode read the page-table page itself.
func TestPTEReferenceIsKernelRead(t *testing.T) {
	cpu, mem := newTranslateFixture(t, 4)

	// S0 page 1 holds P0's page table: make it kernel-only.
	setS0Protection := func(prot Protection) {
		t.Helper()

		raw, err := mem.readPhysLongword(sysPTBase + 1*4)
		if err != nil {
			t.Fatal(err)
		}

		pte := PTE(raw)
		pte.SetProtection(prot)

		if err := mem.writePhysLongword(sysPTBase+1*4, uint32(pte)); err != nil {
			t.Fatal(err)
		}

		mem.InvalidateTB()
	}

	setS0Protection(ProtKW)

	psl := cpu.PSL()
	psl.SetCurMod(registers.User)
	psl.SetPrvMod(registers.User)
	cpu.SetPSL(psl)

	addr := uint32(2*pageSize) + 16

	for _, access := range []AccessType{AccessRead, AccessWrite} {
		got, err := mem.Translate(cpu, addr, access)
		if err != nil {
			t.Fatalf("user access %d to P0 with a KW page table: %v, want it allowed", access, err)
		}

		if want := uint32(ptBase + 2*pageSize + 16); got != want {
			t.Errorf("Translate = %#x, want %#x", got, want)
		}
	}

	// The page table's page, read by user mode directly, is still a
	// protection violation: the reference above didn't fill the STC (or the
	// TB) with kernel mode's grant.
	table := uint32(sysBase + pageSize)

	if _, err := mem.Translate(cpu, table, AccessRead); err == nil {
		t.Errorf("user read of the KW page-table page at %#x succeeded, want a protection violation", table)
	}

	// The access again, after the page table's own read failed: still fine.
	if _, err := mem.Translate(cpu, addr, AccessRead); err != nil {
		t.Errorf("user read of P0 after the failed table read: %v", err)
	}

	// No access at all, even for kernel mode: the reference itself is a
	// protection violation, reported at the P0 address with the PTE
	// reference bit.
	setS0Protection(ProtNA)

	_, err := mem.Translate(cpu, addr, AccessWrite)

	var tf *TranslationFault
	if !errors.As(err, &tf) || tf.Kind != ProtectionViolation || tf.Addr != addr || tf.Mask != MaskPTERef|MaskWrite {
		t.Errorf("user write through an NA page table = %v, want a protection violation at %#x, mask %d", err, addr, MaskPTERef|MaskWrite)
	}

	// LookupPTE and StorePTE reach the entry the same way.
	setS0Protection(ProtKW)

	if _, _, _, err := mem.LookupPTE(cpu, addr); err != nil {
		t.Errorf("LookupPTE in user mode with a KW page table: %v", err)
	}
}
