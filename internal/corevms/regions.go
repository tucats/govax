package corevms

import (
	"errors"

	"github.com/tucats/govax/internal/cpu"
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/vm"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// Created space (docs/planning/PHASE-67 - address space under paging.md, subtask
// 2).
//
// With VMS paging on, a process's P0 and P1 length registers describe
// the pages that exist, as VMS's do (the book's 14.1.1 and 16.2): P0LR is
// the number of P0 pages, from page 0 up, and P1LR the number of the
// lowest P1 page that exists (P1 grows down from the top). A page beyond
// P0's end, or below P1's low end, doesn't exist, and touching it is a
// length violation, an access violation whose reason mask has its length
// bit set. The services that create pages ($CRETVA, $EXPREG, $CRMPSC,
// the image activator, the heap's page pool) lengthen a region to cover
// each page before writing its PTE, and those that delete pages at a
// region's end ($DELTVA, $CNTREG, image rundown) shorten it after. Pages
// inside a region that nothing created (a $CRETVA beyond the end skips
// over some, a $DELTVA in the middle deletes some) have the all-zero PTE:
// no access.
//
// The page tables are one table area per process (ProcessSpace: P0's
// from its bottom up, P1's from its top down), made when the process is
// (VMINIT, BuildAddressSpace), and every entry past a region's length is
// zero, so a region grows into entries that describe no page. The area's
// size is how far the two regions can grow together: past it is
// SS$_VASFULL. Only the area's pages holding entries inside the regions'
// lengths have frames (tablearea.go).
//
// A region's length lives in three places, kept together by
// setRegionLength: the process's ProcessSpace, the CPU's length register
// while the process is current, and its hardware PCB's (which the next
// LDPCTX loads) while it isn't. Environment.RegionSize[0] and [1] are
// their byte forms: P0's end and P1's low end.
//
// With paging off nothing here applies: every page of the tables exists
// from the start, the length registers never move, and RegionSize is a
// high-water mark of its own.
//
// P1's permanent part is the supervisor stack, a little below the P1
// vector (supervisorStackPTE), and the P1 vector's pages, from p1VectorPage up
// (every process maps the vector; the pages above it come along). The
// user stack is an image's: activation creates it below UserStackTop
// (CreateUserStack), a user-mode access below P1's low end expands it a
// page at a time (expandStack), and rundown deletes it with the image's
// other P1 pages (userstack.go). So a new space's P1 length register is
// UserStackTop's page, and the pages between the stack's top and the
// supervisor stack's guard page are inside P1's length but don't exist:
// the all-zero PTE.

// errVasFull is storePTE's error for a page its region's page table
// can't reach.
var errVasFull = errors.New("the page table doesn't reach the page")

// userStackBottom is the bottom of the user stack's reserve with paging
// off, below which P1 expansions grow.
const userStackBottom = UserStackTop - userStackPages*pageSize

// userStackTopPage is UserStackTop's P1 page number: in created space,
// the P1 length register a space starts with, and the page the user stack
// grows down from.
const userStackTopPage = (UserStackTop - p1Base) / pageSize

// p1VectorPage is the P1 page number of the P1 vector's lowest page:
// in created space the pages from it up exist from the start, and those
// from UserStackTop to below it don't.
var p1VectorPage = func() uint32 {
	low := uint32(s0Base)
	for _, e := range vmsdef.P1VectorTable {
		low = min(low, e.Addr)
	}

	return (low - p1Base) / pageSize
}()

// The supervisor stack (docs/planning/PHASE-210 - DCL in supervisor
// mode.md, Decision 12).
//
// Each process's supervisor stack is in its own P1, where VMS 7.1 has
// it: the 32 pages from 7FFE9800 to 7FFED800 (testdata/mode210's case
// P1; VAX/VMS Internals and Data Structures' table 26-4 has an older
// VMS's 16 pages). Supervisor mode may write them and every mode may
// read them (URSW), and supervisor mode owns them, so the services that
// change pages for user mode ($CRETVA, $DELTVA, $SETPRT, and a section
// mapped over them) refuse them, SS$_PAGOWNVIO: a program can read its
// command interpreter's stack but can neither change it nor take it
// away. P1 is private, so no other process can reach the stack at all.
//
// The pages are part of the address space from the start (InitialPTE),
// like the P1 vector's, and outlive every image: image rundown deletes
// P1 below UserStackTop and nothing above it. They are demand-zero
// pages, which cost no memory until the stack is used, and they are not
// charged against the paging file quota, as no page of P1's permanent
// part is.
//
// The page below the stack is its guard: a page that only kernel mode
// may read, owned by kernel mode. A push past the stack's low end is an
// access violation. On VMS the page there is the executive stack's,
// which supervisor mode can't write either. The guard is a page that
// exists, and not the all-zero PTE of a page that doesn't, so that
// $CRETVA from an outer mode can't put a writable page under the stack.
//
// The three pages between the stack and the P1 vector are something of
// VMS's own. govax uses the highest of them, the page just below the
// vector, for the process's image driver (ImageDriverPage). The other
// two it has no use for: with paging on they are no pages, and with
// paging off, where every page of P1's table exists, ordinary ones.
//
// The stack pointer starts at the stack's high end, SupervisorStackTop,
// as VMS's CTL$AL_STACK holds it: a push decrements first, so the first
// longword pushed is the stack's last.

// SupervisorStackTop is the supervisor stack's high end, and every
// process's first supervisor stack pointer: VMS 7.1's.
const SupervisorStackTop = 0x7FFED800

// SupervisorStackPages is the size of a process's supervisor stack, in
// pages: VMS 7.1's.
const SupervisorStackPages = 32

// supervisorStackTopPage is the P1 page number of the page just above
// the supervisor stack.
const supervisorStackTopPage = (SupervisorStackTop - p1Base) / pageSize

// MaxSupervisorStackPages is the largest supervisor stack that P1 has
// room for: the pages between UserStackTop and SupervisorStackTop, less
// the stack's guard page.
const MaxSupervisorStackPages = supervisorStackTopPage - userStackTopPage - 1

// The image driver's page.
//
// RUN doesn't call an image's main routine itself. It writes a few
// instructions, the image driver, that call each image's initialization
// and the main routine and then $EXIT with what the routine returned,
// and starts the image at them (machine's buildDriver). The driver
// stays in use for as long as the image runs: the image's first frame
// returns into it. So each process needs a driver of its own, and each
// has one at the same address, in its own P1: ImageDriverPage, the page
// just below the P1 vector.
//
// P1 is private, so no process can reach another's driver, and the page
// goes with the address space when the process is deleted. Every mode
// may read the page, since the image runs the driver in user mode, and
// only kernel mode may write it (URKW). Kernel mode owns it, so the
// services that change pages for an outer mode refuse it, as they
// refuse the supervisor stack and the vector: a program can't write
// over its own driver, take the page away, or map something else there.
// The page is part of the address space from the start (InitialPTE), a
// demand-zero page that costs no memory until the process's first RUN,
// and it outlives every image, as everything above UserStackTop does.
//
// VMS has no such page. Its command interpreter, whose code is in P1
// too, calls the image, and the image's first frame returns there.

// ImageDriverPage is the address of the page that holds a process's
// image driver: the same in every process, each in its own P1.
const ImageDriverPage = 0x7FFEDC00

// imageDriverPageNumber is ImageDriverPage's P1 page number.
const imageDriverPageNumber = (ImageDriverPage - p1Base) / pageSize

// imageDriverPTE is the PTE that the image driver's page starts with: no
// frame yet, readable by every mode, writable by kernel mode, and owned
// by kernel mode.
func imageDriverPTE() vm.PTE {
	var pte vm.PTE

	pte.SetProtection(vm.ProtURKW)
	pte.SetOwner(uint8(registers.Kernel))

	return pte
}

// supervisorStackPTE is the PTE that P1 page number page starts with if
// it is a page of a supervisor stack of stackPages pages, or the guard
// page below it; ok is false for any other page.
func supervisorStackPTE(page, stackPages uint32) (pte vm.PTE, ok bool) {
	// The stack's pages and its guard are the stackPages+1 pages below
	// the stack's top.
	if page >= supervisorStackTopPage || page+stackPages+1 < supervisorStackTopPage {
		return 0, false
	}

	if page+stackPages+1 == supervisorStackTopPage {
		pte.SetProtection(vm.ProtKR)
		pte.SetOwner(uint8(registers.Kernel))

		return pte, true
	}

	pte.SetProtection(vm.ProtURSW)
	pte.SetOwner(uint8(registers.Supervisor))

	return pte, true
}

// createdSpace reports whether env's P0 and P1 are created space: VMS
// paging on, memory mapping enabled, and an address space of the
// process's own (an environment without one, in tests, keeps the
// registers as they are).
func (env *Environment) createdSpace() bool {
	return env.mem != nil && env.mem.Paging() != nil && env.cpu != nil &&
		env.cpu.PR(registers.MAPEN) != 0 && env.Space != nil
}

// initialP1Length is the P1 length register a new address space starts
// with, for a P1 table of p1Pages entries: with paging on, UserStackTop's
// page, or as much of P1 as the table reaches; with paging off, the whole
// table.
func initialP1Length(p1Pages uint32, paging bool) uint32 {
	low := uint32(regionPages - p1Pages)
	if paging {
		low = max(low, userStackTopPage)
	}

	return low
}

// InitialLengths is the P0 and P1 length registers a new address space
// with tables of p0Pages and p1Pages entries starts with, with paging on
// or off: with paging on, no P0 pages and P1 from UserStackTop up; with
// it off, both tables whole. VMINIT and BuildAddressSpace use it, and
// InitialPTE says what each entry starts as.
func InitialLengths(p0Pages, p1Pages uint32, paging bool) (p0lr, p1lr uint32) {
	if paging {
		return 0, initialP1Length(p1Pages, true)
	}

	return p0Pages, initialP1Length(p1Pages, false)
}

// InitialPTE is the PTE a new address space's P0 (p1 false) or P1 entry
// for page number page starts with, with paging on or off: the
// supervisor stack's pages and its guard (supervisorStackPTE), the image
// driver's page (imageDriverPTE),
// ProcessPTE's demand-zero page for a page of the P1 vector's part of P1
// (with paging off, for every other page), and the all-zero PTE, no
// page, for an entry beyond the initial lengths (InitialLengths), into
// which a region grows, or between the user stack's top and the
// supervisor stack's guard.
func InitialPTE(p1 bool, page, p1lr uint32, paging bool) vm.PTE {
	return InitialPTEFor(p1, page, p1lr, paging, SupervisorStackPages)
}

// InitialPTEFor is InitialPTE for an address space whose supervisor
// stack has supervisorPages pages: process 1's, which INITIALIZE/MEMORY's
// /SSP sizes. Every other process has SupervisorStackPages.
func InitialPTEFor(p1 bool, page, p1lr uint32, paging bool, supervisorPages uint32) vm.PTE {
	if p1 && page >= p1lr {
		if pte, ok := supervisorStackPTE(page, supervisorPages); ok {
			return pte
		}

		if page == imageDriverPageNumber {
			return imageDriverPTE()
		}
	}

	if paging && (!p1 || page < p1lr || page < p1VectorPage) {
		return 0
	}

	return ProcessPTE(p1, page)
}

// p0Capacity is how many P0 pages env's table area can describe, and
// p1Floor the lowest P1 page number it can: how far each region can grow,
// with the other as long as it is now (ProcessSpace's P0Capacity and
// P1Floor). With paging off neither region moves, and they're the
// regions' own sizes.
func (env *Environment) p0Capacity() uint32 {
	if env.Space != nil {
		return env.Space.P0Capacity()
	}

	return env.cpu.PR(registers.P0LR)
}

func (env *Environment) p1Floor() uint32 {
	if env.Space != nil {
		return env.Space.P1Floor()
	}

	return env.cpu.PR(registers.P1LR)
}

// coverPage, in created space, lengthens the region the P0 or P1 page at
// addr is in so that the page exists, if it doesn't: P0 up to and
// including it, P1 down to it. It reports false if the table area can't
// reach the page (SS$_VASFULL, for the caller), or physical memory has no
// frame for a table page the region needs (govax's choice: VMS's tables
// are in the process header, whose pages come from the working set, and
// would be SS$_INSFWSL). Outside created space it does nothing.
func (env *Environment) coverPage(addr uint32) bool {
	if !env.createdSpace() || addr >= s0Base {
		return true
	}

	page := (addr &^ p1Base) / pageSize
	sp := env.Space

	if addr < p1Base {
		if page < sp.P0LR {
			return true
		}

		if page >= sp.P0Capacity() {
			return false
		}

		return env.setRegionLength(regionP0, page+1)
	}

	if page >= sp.P1LR {
		return true
	}

	if page < env.p1Floor() {
		return false
	}

	return env.setRegionLength(regionP1, page)
}

// spaceHolds reports whether env's table area can describe every P1
// page of r: in created space, P1 reaching down to r's lowest P1 page
// with P0 as long as it is, within the area's entries (FREPTECNT's
// room). A P1 creation the area can't hold fails at once, SS$_VASFULL,
// with nothing created, so that a stray reference far below the user
// stack (the book's 16.2.1.3: the expansion is a $CRETVA) can't spend
// the room P0 needs on pages it reaches only part of the way to. VMS 7.1
// answered so (testdata/pg67's A12 and A13: $CRETVA of more P1 pages
// than FREPTECNT made none, and so did a read that far below), where the
// same request in P0 made its pages one at a time until the paging file
// quota stopped it; P0's pages aren't checked here, and createPage's own
// check (coverPage) stops them at the area's end. Outside created space
// every page of the tables exists, and createPage's check is the one
// that applies.
func (env *Environment) spaceHolds(r pageRange) bool {
	lo, hi := min(r.first, r.last), max(r.first, r.last)
	if !env.createdSpace() || hi < p1Base || hi >= s0Base {
		return true
	}

	sp := env.Space
	p1 := max(uint64(regionPages-sp.P1LR), uint64(regionPages-(max(lo, p1Base)-p1Base)/pageSize))

	return uint64(sp.P0LR)+p1 <= uint64(sp.Entries)
}

// setRegionLength sets env's P0 length register (region 0) or P1 length
// register (region 1) to lr: in its ProcessSpace, in the CPU if the
// process is current, in its hardware PCB if it isn't, and as
// RegionSize's byte form. A region is shortened only after the pages
// leaving it are deleted: the translation buffer, which a page's
// deletion empties, is consulted before the length check.
//
// The table area's pages the new length reaches get frames first, and
// those it leaves give theirs back after (tablearea.go). It reports false,
// the lengths left as they were, if a page the region needs can't have a
// frame.
func (env *Environment) setRegionLength(region int, lr uint32) bool {
	sp := env.Space
	current := vm.CurrentAddressSpace(env.cpu).Same(sp.AddressSpace)

	old, p0lr, p1lr := sp.P0LR, lr, sp.P1LR
	if region == regionP1 {
		old, p0lr, p1lr = sp.P1LR, sp.P0LR, lr
	}

	first, last, changed := sp.changedTablePages(region, old, lr)
	if changed && !env.backTablePages(sp, first, last, p0lr, p1lr) {
		return false
	}

	if region == regionP0 {
		sp.P0LR = lr
		env.RegionSize[0] = lr * pageSize

		if current {
			env.cpu.SetPR(registers.P0LR, lr)
		}
	} else {
		sp.P1LR = lr
		env.RegionSize[1] = p1Base + lr*pageSize

		if current {
			env.cpu.SetPR(registers.P1LR, lr)
		}
	}

	if !current && env.Stacks != nil && env.Stacks.PCBB != 0 {
		_ = cpu.WritePCBLengths(env.mem, env.Stacks.PCBB, sp.P0LR, sp.P1LR)
	}

	if env.Process != nil {
		env.Process.VirtualPeak = max(env.Process.VirtualPeak, env.virtualPages())
	}

	if changed {
		env.unbackTablePages(sp, first, last, p0lr, p1lr)
	}

	return true
}

// lookupPTE returns the PTE of the P0 or P1 page at addr for a service
// about to create or replace the page: in created space, through the
// process's own tables, a page beyond its region's length (but within
// the table) being the all-zero PTE it will be covered with; otherwise
// through the CPU's. An error is a page the tables can't reach.
func (env *Environment) lookupPTE(addr uint32) (vm.PTE, error) {
	if !env.createdSpace() {
		_, _, pte, err := env.mem.LookupPTE(env.cpu, addr)

		return pte, err
	}

	if addr < s0Base && !env.inRegion(addr) {
		page := (addr &^ p1Base) / pageSize

		if addr < p1Base && page < env.p0Capacity() || addr >= p1Base && page >= env.p1Floor() {
			return 0, nil
		}
	}

	return env.mem.LookupPTEIn(env.cpu, env.Space.AddressSpace, addr)
}

// storePTE writes pte as the PTE of the P0 or P1 page at addr, covering
// the page first in created space (coverPage); SS$_VASFULL's error if the
// page table can't reach it.
func (env *Environment) storePTE(addr uint32, pte vm.PTE) error {
	if !env.createdSpace() {
		return env.mem.StorePTE(env.cpu, addr, pte)
	}

	if !env.coverPage(addr) {
		return errVasFull
	}

	return env.mem.StorePTEIn(env.cpu, env.Space.AddressSpace, addr, pte)
}

// inRegion reports whether the P0 or P1 page at addr is within its
// region's length, in created space.
func (env *Environment) inRegion(addr uint32) bool {
	page := (addr &^ p1Base) / pageSize

	if addr < p1Base {
		return page < env.Space.P0LR
	}

	return page >= env.Space.P1LR
}

// contractRegions, in created space, shortens P0 past the nonexistent
// pages at its end and P1 past those at its low end, as a deletion that
// reached a region's end leaves them. $CNTREG's pages go to the same
// deletion routine as $DELTVA's (the book's 16.2.2.3), so both contract a
// region they delete the end of (unconfirmed for $DELTVA: a probe case).
// P1 never shrinks above UserStackTop.
func (env *Environment) contractRegions() {
	if !env.createdSpace() {
		return
	}

	sp := env.Space

	p0 := sp.P0LR
	for p0 > 0 && !env.pageAt((p0-1)*pageSize) {
		p0--
	}

	if p0 != sp.P0LR {
		env.setRegionLength(regionP0, p0)
	}

	p1 := sp.P1LR
	for p1 < userStackTopPage && !env.pageAt(p1Base+p1*pageSize) {
		p1++
	}

	if p1 != sp.P1LR {
		env.setRegionLength(regionP1, p1)
	}
}

// pageAt reports whether env's space has a page at addr: its PTE isn't
// the all-zero one deletion leaves. (A page made no-access by $SETPRT
// still exists, and may hold a section's reference.)
func (env *Environment) pageAt(addr uint32) bool {
	pte, err := env.mem.LookupPTEIn(env.cpu, env.Space.AddressSpace, addr)

	return err == nil && pte != 0
}

// virtualPages is how many P0 and P1 pages env's process has: in created
// space, the two regions' lengths; with paging off, P0 up to its
// high-water mark and P1 from its low end up.
func (env *Environment) virtualPages() uint32 {
	if env.createdSpace() {
		return env.Space.P0LR + regionPages - env.Space.P1LR
	}

	return (env.RegionSize[0]+pageMask)/pageSize + (s0Base-env.p1Low())/pageSize
}

// FreeP0VA is JPI$_FREP0VA: the address of the first page past P0's end,
// where P0 grows (the book's 14.1.1, PHD$L_FREP0VA: P0's table maps 0 to
// FREP0VA-1).
func (env *Environment) FreeP0VA() uint32 {
	if env.createdSpace() {
		return env.Space.P0LR * pageSize
	}

	return (env.RegionSize[0] + pageMask) &^ pageMask
}

// FreeP1VA is JPI$_FREP1VA: the address of the page just below P1's low
// end, the next P1 grows into (PHD$L_FREP1VA: P1's table maps FREP1VA+200
// to 7FFFFFFF). Whether $GETJPI returns this address or the PTE's is
// unconfirmed: the probe's question.
func (env *Environment) FreeP1VA() uint32 {
	return env.p1Low() - pageSize
}

// FreePTECount is JPI$_FREPTECNT: how many more pages the process's page
// tables can describe, P0's and P1's together (PHD$L_FREPTECNT): in
// created space the room between the two regions' tables in the table
// area; with paging off each region's room below its fixed size, past
// its high-water mark.
func (env *Environment) FreePTECount() uint32 {
	if env.createdSpace() {
		sp := env.Space

		return sp.Entries - min(sp.P0LR+sp.P1Pages(), sp.Entries)
	}

	p0 := env.p0Capacity() - min(env.FreeP0VA()/pageSize, env.p0Capacity())
	p1 := (env.p1Low()-p1Base)/pageSize - min(env.p1Floor(), (env.p1Low()-p1Base)/pageSize)

	return p0 + p1
}

// VirtualPeak is JPI$_VIRTPEAK: the most P0 and P1 pages the process has
// had at once (with paging off, only what it has now is known beside the
// changes made with paging on).
func (env *Environment) VirtualPeak() uint32 {
	peak := env.virtualPages()
	if env.Process != nil {
		peak = max(peak, env.Process.VirtualPeak)
	}

	return peak
}

// EnsurePages makes sure the P0 or P1 pages holding the length bytes at
// addr exist, for Go code about to write them into the process's memory
// (a test's program, the console's own writes): in created space each
// page that doesn't exist is created as $CRETVA creates one for user
// mode (demand-zero, read/write, charged against the paging file quota),
// its region growing to cover it; a page that exists is left as it is.
// With paging off every page of the tables exists, and it does nothing.
func (env *Environment) EnsurePages(addr, length uint32) error {
	if !env.createdSpace() || length == 0 {
		return nil
	}

	for page := addr &^ pageMask; page <= (addr+length-1)&^pageMask; page += pageSize {
		if env.inRegion(page) && env.pageAt(page) {
			continue
		}

		if st := env.createPage(page, registers.User); st != ssNormal {
			return vmserrors.New(st)
		}
	}

	return nil
}
