package machine

import (
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/cpu"
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/vm"
	"github.com/tucats/govax/internal/vmserrors"
)

// vmRegion is one entry of Machine.Regions, what SHOW MEMORY reports of
// a region VMINIT laid out: its size in pages, the pages its page table
// fills (pteCount), the virtual addresses it covers, and physical
// addresses: S0's own (S0 page n is frame n), and for P0 and P1 their
// page tables', which with paging off are at fixed frames in S0. A P0 or
// P1 page has no fixed frame: it gets one when first touched.
type vmRegion struct {
	name           string
	size, pteCount uint32
	vStart, vEnd   uint32
	pStart, pEnd   uint32
}

// maxP1 and spP1: the top of the P1 virtual address region, and the
// fixed initial user stack pointer within it.
const (
	maxP1 = 0x80000000
	spP1  = corevms.UserStackTop
	// p1TotalSlots is the total number of P1-region page slots (the region
	// is 1GB, 0x40000000 bytes), matching P1LR's "pages NOT on the list"
	// convention (see internal/vm/translate.go's P1 handling).
	p1TotalSlots = 0x40000000 >> 9
)

// VMInit implements the VMINIT command: builds P0/P1/S0 page tables and
// turns on virtual memory, with VMS paging on or off as
// vax.sysgen.paging.enable says (VMInitPaging).
func (m *Machine) VMInit(p0Pages, p1Pages, s0Pages, kspPages, espPages, sspPages, ispPages, stringPoolPages uint32) error {
	return m.VMInitPaging(pagingDefault(), p0Pages, p1Pages, s0Pages, kspPages, espPages, sspPages, ispPages, stringPoolPages)
}

// VMInitPaging is VMINIT with its paging mode given: /PAGING or
// /NOPAGING (docs/planning/PHASE-62 - VMS paging.md, Decision 1). The mode lasts
// until the next VMINIT, INIT, or ZERO, since VMINIT is when physical
// memory is wiped and the page tables built.
func (m *Machine) VMInitPaging(paging bool, p0Pages, p1Pages, s0Pages, kspPages, espPages, sspPages, ispPages, stringPoolPages uint32) error {
	if err := m.requireInit(); err != nil {
		return err
	}

	if err := m.requireKernelMode(); err != nil {
		return err
	}

	physPages := m.Mem.Size() >> 9

	if espPages == 0 {
		espPages = defaultModeStackPages
	}

	// The supervisor stack is in P1 (corevms's regions.go, "The
	// supervisor stack"), in the room between the user stack's top and
	// the P1 vector.
	if sspPages == 0 {
		sspPages = corevms.SupervisorStackPages
	}

	if sspPages > corevms.MaxSupervisorStackPages {
		return vmserrors.New(vmserrors.CLI_P1TOOSMALL)
	}

	var size [3]uint32
	if paging {
		size = pagingSizes(p0Pages, p1Pages, s0Pages)
	} else {
		size = physicalSizes(physPages, p0Pages, p1Pages, s0Pages)
	}

	// layout is how many S0 pages VMINIT's own structures fill, from S0's
	// first page: the system page table, process 1's P0 and P1 tables, the
	// kernel, executive, and interrupt stacks, the scratch, shim, and SCB
	// pages, and the string pool. With
	// paging on only these pages get frames (each S0 page the frame of
	// its own number, so what the processor reads by physical address,
	// the system page table at SBR and the SCB at SCBB, is where its S0
	// address says); the rest of S0 is the pool, backed page by page as it's
	// handed out. With paging off all of S0 is mapped that way, so it
	// can't be bigger than physical memory.
	layout := layoutPages(size, kspPages, espPages, ispPages, stringPoolPages)

	if paging {
		if size[1] < corevms.MinPagingP1Pages {
			return vmserrors.New(vmserrors.CLI_P1TOOSMALL)
		}

		if size[2] > maxS0Pages || layout > physPages {
			return vmserrors.New(vmserrors.CLI_VMTOOLARGE)
		}

		if layout+32 > size[2] {
			return vmserrors.New(vmserrors.CLI_S0TOOSMALL)
		}
	} else {
		if size[2] > physPages {
			return vmserrors.New(vmserrors.CLI_VMTOOLARGE)
		}

		page := legacyVectorPages
		for _, s := range size {
			page += pageTablePages(s)
		}

		if page+32 > size[2] {
			return vmserrors.New(vmserrors.CLI_S0TOOSMALL)
		}
	}

	// Wipe physical memory: we're about to overwrite it all with fresh
	// page tables, matching console_vminit_dcl's own initial zero pass.
	m.EndOtherProcesses()

	m.Mem = vm.NewMemory(m.Mem.Size())
	m.Mem.SetPaging(paging) // the PFN database, or the bitmap without paging
	m.Engine = cpu.NewEngine(m.CPU, m.Mem)
	m.paging = paging
	m.newRTL()

	m.Engine.SetSystemServices(m)
	m.CPU.SetPR(registers.MAPEN, 0)

	// S0 starts with VMS V1's system service vector (legacyvector.go),
	// and the system page table follows it.
	sbr := legacyVectorPages * 512
	paddr := sbr
	page := uint32(0)

	mapped := size[2]
	if paging {
		mapped = layout
	}

	// S0 system region: an identity-style page table, S0 page n mapping
	// frame n, from the vector's first page at physical 0. With paging off
	// every S0 page is mapped now; with it on only the first `mapped`
	// pages, VMINIT's layout, and every other S0 page keeps the all-zero
	// PTE memory was just cleared to (no frame, no access) until the pool
	// hands it out.
	m.CPU.SetPR(registers.SBR, sbr)
	m.CPU.SetPR(registers.SLR, size[2])

	for i := uint32(0); i < size[2]; i++ {
		if i >= mapped {
			page++
			paddr += 4

			continue
		}

		var pte vm.PTE

		pte.SetValid(true)
		pte.SetProtection(vm.ProtURKW)
		pte.SetPFN(page)
		m.Mem.ReservePage(page)

		page++

		if err := m.Mem.StoreLongword(m.CPU, paddr, uint32(pte)); err != nil {
			return err
		}

		paddr += 4
	}

	if err := m.writeLegacyVector(); err != nil {
		return err
	}

	m.Regions[2] = vmRegion{
		name: "S0", size: size[2], pteCount: pageTablePages(size[2]),
		vStart: 0x80000000, vEnd: 0x80000000 + size[2]<<9,
		pStart: 0, pEnd: size[2] << 9,
	}

	// P0 region: grows up from virtual address 0. Each PTE is
	// corevms.ProcessPTE's, as every process's are: invalid (no physical
	// page assigned; demand-paged on first touch by
	// internal/vm.Memory.Translate/AllocatePage), owned by user mode (a
	// PTE's owner field, bits 23-24, names the access mode a page belongs
	// to, which $CRETVA/$DELTVA check before replacing or deleting it;
	// docs/planning/PHASE-26 - more system services.md subtask 35), and, but
	// for page 0, a no-access guard, open to every mode.
	paddr = roundUpPage(paddr)
	p0br := paddr

	// With paging on, P0 starts with no pages and P1 with its permanent
	// part, the rest of each table zero, into which the regions grow
	// (corevms's regions.go); with it off, every page of both exists.
	p0lr, p1Length := corevms.InitialLengths(size[0], size[1], paging)

	m.CPU.SetPR(registers.P0LR, p0lr)

	for i := uint32(0); i < size[0]; i++ {
		pte := corevms.InitialPTE(false, i, p1Length, paging)

		if err := m.Mem.StoreLongword(m.CPU, paddr, uint32(pte)); err != nil {
			return err
		}

		paddr += 4
	}

	m.CPU.SetPR(registers.P0BR, p0br+0x80000000)

	m.Regions[0] = vmRegion{
		name: "P0", size: size[0], pteCount: pageTablePages(size[0]),
		vStart: 0, vEnd: size[0] << 9,
		pStart: p0br, pEnd: p0br + size[0]*4,
	}

	// P1 region: grows down towards virtual address maxP1. Demand-paged on
	// first touch, same as P0 above. The supervisor stack's pages and
	// their guard are among its entries, sspPages of them for process 1. With paging on the two tables are
	// one table area (corevms.ProcessSpace), P0's growing up from its
	// bottom and P1's down from its top, so P1's table ends at the end of
	// its last page rather than starting at its first.
	paddr = roundUpPage(paddr)
	p1TableEnd := roundUpPage(paddr + size[1]*4)

	if paging {
		paddr = p1TableEnd - size[1]*4
	}

	p1lr := uint32(p1TotalSlots) - size[1]
	p1Base := maxP1 - size[1]*512
	p1Table := paddr

	m.CPU.SetPR(registers.P1LR, p1Length)
	m.CPU.SetPR(registers.P1BR, (paddr+0x80000000)-p1lr*4)

	for i := uint32(0); i < size[1]; i++ {
		pte := corevms.InitialPTEFor(true, p1lr+i, p1Length, paging, sspPages)

		if err := m.Mem.StoreLongword(m.CPU, paddr, uint32(pte)); err != nil {
			return err
		}

		paddr += 4
	}

	m.Regions[1] = vmRegion{
		name: "P1", size: size[1], pteCount: pageTablePages(size[1]),
		vStart: p1Base, vEnd: p1Base + size[1]<<9,
		pStart: p1Table, pEnd: p1Table + size[1]*4,
	}

	// The kernel, executive, and interrupt stacks, allocated in S0 space
	// after the page tables (docs/MODE-STACKS.md). Each stack pointer
	// starts at its region's last longword; stacks grow down.
	//
	//	kernel stack       kspPages, URKW (as S0's other pages)
	//	guard page         NA
	//	executive stack    espPages (default 8), EW
	//	interrupt stack    ispPages, URKW
	//
	// The supervisor stack is in P1, written with P1's table above, and
	// its pointer starts at its high end.
	//
	// The kernel stack keeps S0's URKW, where VMS's is kernel-only: when
	// the console CALLs code in kernel mode, the frame is built on this
	// stack, and code that drops to user mode with REI (as many test
	// programs do, testdata/asm/cmkrnl.asm among them) reads it with its
	// final RET. RUN, after the microkernel's initialization has left the
	// processor in user mode, builds its frame on the user stack instead.
	paddr = roundUpPage(paddr)

	m.CPU.SetGPR(registers.SP, spP1) // USP, set below via SetPR too

	ksp := 0x80000000 + paddr + kspPages*512 - 4
	paddr += kspPages * 512

	esp, err := m.modeStack(&paddr, espPages, vm.ProtEW)
	if err != nil {
		return err
	}

	// The interrupt stack is mapped like the others: S0 pages, ISP their
	// virtual address. (It belongs to no process, and S0 is the same in
	// every process, so whichever process is current when an event takes
	// the interrupt stack, ISP names the same pages.)
	isp := 0x80000000 + paddr + ispPages*512 - 4
	paddr += ispPages * 512

	m.CPU.SetPR(registers.KSP, ksp)
	m.CPU.SetPR(registers.ESP, esp)
	m.CPU.SetPR(registers.SSP, corevms.SupervisorStackTop)
	m.CPU.SetPR(registers.ISP, isp)
	m.CPU.SetPR(registers.USP, spP1)

	m.CPU.SetGPR(registers.SP, ksp)
	m.CPU.SetGPR(registers.FP, 0)
	m.CPU.SetGPR(registers.AP, 0)

	psl := m.CPU.PSL()
	psl.SetCurMod(registers.Kernel)
	psl.SetPrvMod(registers.User)
	m.CPU.SetPSL(psl)

	// The console scratch page: a single S0 page reserved for synthesizing
	// small code sequences directly (no assembler needed -- see Phase 13's
	// RUN command, which builds its IMAGE$INIT driver procedure here),
	// matching console_vminit_dcl's own CONSOLE$SCRATCH symbol -- ported
	// now that Phase 13 gives it a real consumer (see this file's earlier
	// doc comment on why it wasn't ported at Phase 08).
	scratch := 0x80000000 + paddr
	m.Symbols.Set("CONSOLE$SCRATCH", scratch, SymbolSystem)

	paddr += 512

	// A second, dedicated page for Phase 13's synthesized SHIM$ stubs
	// (shim.go's ensureShims): unlike CONSOLE$SCRATCH, which RUN reuses
	// and overwrites on every invocation for its transient IMAGE$INIT
	// driver, these stubs must stay valid for the life of the process once
	// a G^ fixup resolves to one -- matching the real system's kernel.asm
	// boot assembly writing its `.shim` table into the running microkernel
	// image itself, not into the interactive scratch area. Tracked
	// internally (shimBase) rather than as a named VAX symbol: nothing in
	// the on-disk image format ever references this area directly, only
	// the individual SHIM$<name>_<offset> symbols pointing into it.
	m.shimBase = 0x80000000 + paddr
	m.shimsReady = false
	paddr += shimPageBytes

	m.CPU.SetPR(registers.SCBB, paddr)

	// Reserve a dedicated page for the SCB itself -- matching
	// console_vminit_dcl's own treatment (a full page, mirrored by its
	// SCBB$BASE convenience symbol), and, more importantly, unlike
	// CONSOLE$SCRATCH/the shim page above, this address was previously
	// never actually advanced past: SCBB pointed at "whatever comes next"
	// with nothing reserving it. That was harmless before Phase 12 (nothing
	// yet computed "the first free S0 address" from it), but a live ASM
	// session depositing kernel.asm's own code starting exactly there would
	// silently overwrite the .SCB vector table it had just written a few
	// bytes into the same page.
	paddr += 512

	// The string pool area, used by expr.go's quoted-string literal support
	// to build VAX string descriptors on the fly -- matching
	// console_vminit_dcl's own "after the SCB and such" placement.
	// CONSOLE$STRINGPOOL is the bump-allocated insertion point (initially
	// == CONSOLE$STRINGPOOL_BASE); the head-of-chain longword ShowString
	// walks (via CONSOLE$STRINGPOOL_BASE) starts zeroed, matching the C
	// source's own initial `store_memory(stringpool, &zero, 4)`. Zeroed via
	// the physical address (paddr), not the virtual one (stringPoolBase):
	// MAPEN is still off here (it isn't set until below), so translation is
	// a no-op passthrough and a virtual S0 address would be read as a raw
	// physical one instead -- unlike the C source, which turns MAPEN on
	// earlier and so can use its virtual `stringpool` address directly for
	// this same write.
	stringPoolSize := stringPoolPages * 512
	stringPoolBase := 0x80000000 + paddr

	m.Symbols.Set("CONSOLE$STRINGPOOL", stringPoolBase, SymbolSystem)
	m.Symbols.Set("CONSOLE$STRINGPOOL_BASE", stringPoolBase, SymbolSystem)
	m.Symbols.Set("CONSOLE$STRINGPOOL_SIZE", stringPoolSize, SymbolSystem)

	// Widen the pool's pages from the rest of S0's default protection
	// (ProtURKW: every mode may read, only kernel may write) to PTE$K_ALL
	// (every mode may read AND write), matching console_vminit_dcl's own
	// `setpte_multiple("... PROT=PTE$K_ALL")` call over this exact address
	// range. Without this, user-mode code building a string descriptor
	// here (expr.go's parseQuotedString, or a running program's own RTL
	// calls) takes a protection-violation page fault -- the S0 loop above
	// leaves every page it creates, this range included, at ProtURKW.
	// Read-modify-write via each page's raw physical PTE address (S0
	// page N's PTE lives at physical address SBR+N*4) rather than
	// StorePTE/LookupPTE, which both require MAPEN already on -- not yet
	// true this early in VMInit.
	for off := uint32(0); off < stringPoolSize; off += 512 {
		pteAddr := sbr + ((paddr+off)>>9)*4

		raw, err := m.Mem.LoadLongword(m.CPU, pteAddr)
		if err != nil {
			return err
		}

		pte := vm.PTE(raw)
		pte.SetProtection(vm.ProtUW)

		if err := m.Mem.StoreLongword(m.CPU, pteAddr, uint32(pte)); err != nil {
			return err
		}
	}

	if err := m.Mem.StoreLongword(m.CPU, paddr, 0); err != nil {
		return err
	}

	paddr += stringPoolSize

	// The first S0 virtual address past every VMINIT-reserved region (page
	// tables, privileged stacks, CONSOLE$SCRATCH, the SHIM$ stub page, and
	// the SCB) -- where a live ASM session's own S0 content must start
	// (see asmSession's doc comment and asm.go's Assemble): the assembler's
	// own default S0 origin (0x80000000) is really only valid for a
	// standalone assembly with no live page table backing it, since that
	// literal address is where this VM's S0 page table itself lives.
	m.s0Free = 0x80000000 + paddr

	// The rest of S0 is the pool new processes' page tables, stacks, and
	// PCBs come from (corevms/s0pool.go). The microkernel, which ASM puts
	// at s0Free, claims its pages from the pool's bottom as it's
	// deposited (depositAsmImage).
	m.processOne.SetS0Pool(corevms.NewS0Pool(m.s0Free, 0x80000000+size[2]<<9))

	// These P0 and P1 tables are process 1's address space; a new
	// process gets tables of its own from the pool (BuildAddressSpace).
	m.processOne.Space = corevms.AdoptAddressSpace(m.CPU, size[0], size[1])
	m.processOne.Stacks = corevms.AdoptStacks(m.CPU)

	// VIRTUALPAGECNT, every new process's table area, is process 1's
	// unless the configuration says otherwise.
	if m.processOne.Sysgen.VirtualPageCount == 0 {
		m.processOne.Sysgen.VirtualPageCount = size[0] + size[1]
	}

	m.DepositAddr = 0x200
	m.CPU.SetPR(registers.MAPEN, 1)
	m.VMInitValid = true
	m.Mem.SetVMValid(true) // let Translate demand-page invalid P0/P1 PTEs from here on

	// A pool a multiuser system closed stays closed (stringpool.go).
	if m.stringPoolClosed {
		if err := m.CloseStringPool(); err != nil {
			return err
		}
	}

	// With paging on, the pages of process 1's table area that hold no
	// entry of a page that exists give their frames back, to be backed
	// again as its regions grow (corevms's tablearea.go).
	m.processOne.TrimTableArea(m.processOne.Space)

	// Invalidate_tb() plus a reset of its tries/hits/pflushes
	// counters (tb_flush itself and the STC's own counters are left
	// alone, same asymmetry as CLEAR TB — see docs/planning/PHASE-21 - TB and
	// STC.md).
	m.Mem.InvalidateTB()
	m.Mem.ResetTBCounters()
	m.asmSession = nil // a fresh address space invalidates any prior ASM session's state
	m.assemblerMode = false
	m.kernelPlaced = false

	return nil
}

// The paging-mode sizes of the regions VMINIT is given 0 for, in pages.
// With paging on, P0, P1, and S0 cost virtual space, not frames (a page
// gets a frame only when it's created, a table page when a region's
// length reaches it, a pool page when it's allocated), so the defaults
// are sized for what processes need rather than shares of physical
// memory (docs/planning/PHASE-67 - address space under paging.md, subtask 8):
//
//   - P1 holds the 4096 pages from the user stack's top (UserStackTop)
//     to the P1 vector, which exist in P1's length but have no pages,
//     plus 1024 for the user stack and P1 expansions below it.
//   - P0 is the rest of a 24576-page table area, which is also every new
//     process's VIRTUALPAGECNT unless vax.sysgen.virtualpagecnt says
//     otherwise.
//   - S0 is mostly the pool new processes' table areas, stacks, and PCBs
//     come from: about 230 pages each at the default VIRTUALPAGECNT, so
//     16384 pages hold some 65 processes at once. Its cost in frames is
//     the system page table's, a page per 128 S0 pages.
const (
	pagingP1Default = 5120
	pagingP0Default = 24576 - pagingP1Default
	pagingS0Default = 16384
)

// maxS0Pages is S0's size in pages: 1 GB.
const maxS0Pages = 0x40000000 >> 9

// pagingSizes are the region sizes VMINIT uses with paging on: each one
// given, and the paging-mode default (pagingP0Default, ...) for each
// given as 0. Physical memory doesn't enter into it.
func pagingSizes(p0Pages, p1Pages, s0Pages uint32) [3]uint32 {
	size := [3]uint32{p0Pages, p1Pages, s0Pages}
	defaults := [3]uint32{pagingP0Default, pagingP1Default, pagingS0Default}

	for i := range size {
		if size[i] == 0 {
			size[i] = defaults[i]
		}
	}

	return size
}

// physicalSizes are the region sizes VMINIT uses with paging off, where
// every S0 page has a frame: the regions given 0 share what physical
// memory the others leave, and any physical pages still left over are
// folded into S0.
func physicalSizes(physPages, p0Pages, p1Pages, s0Pages uint32) [3]uint32 {
	size := [3]uint32{p0Pages, p1Pages, s0Pages}
	explicitTotal := size[0] + size[1] + size[2]

	zcount := uint32(0)

	for _, s := range size {
		if s == 0 {
			zcount++
		}
	}

	var share uint32

	if zcount > 0 && physPages > explicitTotal {
		share = (physPages - explicitTotal) / zcount
	}

	for i := range size {
		if size[i] == 0 {
			size[i] = share
		}
	}

	// P0 and P1 are virtual page counts and may together exceed physical
	// memory (sparse address spaces are intentional), so the leftover is
	// folded in only when there really is one: subtracting in uint32
	// regardless would wrap S0's size around to billions of pages.
	if total := size[0] + size[1] + size[2]; physPages > total {
		size[2] += physPages - total
	}

	return size
}

// layoutPages is how many S0 pages VMINIT's layout fills, from S0's first
// page, for regions of size's pages and the stacks given: VMS V1's system
// service vector, the system page table, P0's and P1's tables (one table area with paging on, the same
// pages), the kernel stack, a guard page and the executive stack, the
// interrupt stack, CONSOLE$SCRATCH, the shim stub page, the SCB page,
// and the string pool. VMInitPaging lays them out in that order; the
// pool begins after them. (The supervisor stack is in P1.)
func layoutPages(size [3]uint32, kspPages, espPages, ispPages, stringPoolPages uint32) uint32 {
	tables := pageTablePages(size[2]) + pageTablePages(size[0]) + pageTablePages(size[1])
	stacks := kspPages + 1 + espPages + ispPages
	fixed := uint32(1) + shimPageBytes/512 + 1

	return legacyVectorPages + tables + stacks + fixed + stringPoolPages
}

// VMInitSizes returns the P0 and P1 sizes, in pages, the last VMINIT
// gave process 1's page tables (/P0 and /P1): with paging off its
// regions' sizes, with it on its table area's split.
func (m *Machine) VMInitSizes() (p0, p1 uint32) {
	return m.Regions[0].size, m.Regions[1].size
}

// defaultModeStackPages is the size of the executive stack when VMINIT
// isn't given one (docs/MODE-STACKS.md). The supervisor stack's is
// corevms.SupervisorStackPages.
const defaultModeStackPages = 8

// modeStack lays out one mode's stack at the physical S0 address *paddr:
// a no-access guard page, then `pages` pages with protection prot. It
// advances *paddr past them and returns the stack's initial pointer (the
// virtual address of its last longword). A push past the stack's bottom
// lands on the guard page and faults.
func (m *Machine) modeStack(paddr *uint32, pages uint32, prot vm.Protection) (uint32, error) {
	if err := m.setS0Protection(*paddr, 1, vm.ProtNA); err != nil {
		return 0, err
	}

	*paddr += 512

	if err := m.setS0Protection(*paddr, pages, prot); err != nil {
		return 0, err
	}

	*paddr += pages * 512

	return 0x80000000 + *paddr - 4, nil
}

// setS0Protection sets the protection of the pages S0 pages starting at
// physical (and S0-offset) address paddr. It edits the PTEs through their
// physical addresses (S0 page N's PTE is at SBR+N*4), since VMINIT runs
// this before turning MAPEN on.
func (m *Machine) setS0Protection(paddr, pages uint32, prot vm.Protection) error {
	sbr := m.CPU.PR(registers.SBR)

	for i := uint32(0); i < pages; i++ {
		pteAddr := sbr + (paddr>>9+i)*4

		raw, err := m.Mem.LoadLongword(m.CPU, pteAddr)
		if err != nil {
			return err
		}

		pte := vm.PTE(raw)
		pte.SetProtection(prot)

		if err := m.Mem.StoreLongword(m.CPU, pteAddr, uint32(pte)); err != nil {
			return err
		}
	}

	return nil
}

// roundUpPage rounds addr up to the next page boundary; an address
// already on one is unchanged.
func roundUpPage(addr uint32) uint32 {
	return (addr + 511) &^ 511
}

// pageTablePages is how many pages a page table of n entries (4 bytes
// each, 128 to a page) fills.
func pageTablePages(n uint32) uint32 {
	return (n*4 + 511) / 512
}
