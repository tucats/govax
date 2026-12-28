package corevms

import (
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/vm"
	"github.com/tucats/govax/internal/vmserrors"
)

// The user stack (docs/planning/PHASE-67 - address space under paging.md,
// subtask 3; docs/planning/PHASE-210 - DCL in supervisor mode.md, Decision
// 7).
//
// The user stack is part of the image, as VMS's is (VAX/VMS Internals
// and Data Structures, 16.2.1.3 and 21.1.1.3): it begins with the image
// and ends with it, and the next image finds a stack of zeros, whatever
// the last one wrote there, deleted, or protected (VMS 7.1:
// testdata/mode210's K1 to K3). Nothing else is on it. A process's
// command interpreter runs on the supervisor stack, and starts each image
// at the user stack's top (cpu.Engine.StartImage).
//
// With VMS paging on, the pages themselves come and go with the image:
//
//   - Image activation creates them (CreateUserStack): the pages just
//     below UserStackTop, as many as the image's user stack ISD says
//     (LINK's STACK= option, 20 pages by default), demand-zero, owned by
//     user mode, and charged against the paging file quota like any page
//     $CRETVA creates. P1 expansions ($EXPREG of region 1, SEC$M_EXPREG)
//     then grow directly below it.
//   - When a program needs more stack than that, it grows by itself
//     (expandStack, EXE$EXPANDSTK): a user-mode access below P1's low end
//     is a length violation, which vm hands to the System
//     (vm.Memory.SetStackExpander) before it becomes an access violation,
//     and the pages from P1's low end down to the address are created,
//     typically one at a time. As the book says of VMS, nothing limits
//     this but the page table's end (SS$_VASFULL) and the paging file
//     quota (SS$_EXQUOTA): a stray user-mode reference anywhere below the
//     stack creates pages rather than failing. When creation fails, the
//     access is the access violation it would have been. $ADJSTK of the
//     user stack expands it the same way, returning creation's status.
//   - Image rundown deletes them with the image's other P1 pages
//     (deleteImageP1).
//
// A process with no image (process 1 at the console, before or between
// RUNs) has no user stack pages until it pushes something, and then
// expansion makes them.
//
// With paging off P1's page table is whole from the start, the stack's
// reserve (userStackPages below its top) stays with the process, and P1
// expansions begin below it. There image rundown gives every page of the
// reserve the form it began with, a demand-zero page that user mode may
// read and write (resetUserStack), which is a new stack as far as an
// image can tell.
//
// Process 1's image has such a stack too, once the system has started:
// the console's DCL is in supervisor mode, and RUN starts the image in
// user mode at the stack's top (internal/machine's Run). Before that,
// in kernel mode, RUN calls the image on the kernel stack, and the user
// stack isn't used at all.

// defaultUserStackPages is the user stack's size for an image without a
// user stack ISD: LINK's default STACK= (the book's 21.1.1.3).
const defaultUserStackPages = 20

// CreateUserStack creates the user stack for the image being activated in
// env's process, pages pages just below UserStackTop (0 for LINK's
// default), each page that doesn't exist created as $CRETVA creates one
// for user mode. A page that exists (one that process 1 wrote with no
// image running, when its console was in user mode) is left as it is.
// The pages are created
// from the top down, P1 lengthening as each is; a failure partway (the
// paging file quota, SS$_EXQUOTA) keeps those already created, and is
// returned. Outside created space it does nothing.
func (env *Environment) CreateUserStack(pages uint32) error {
	if !env.createdSpace() {
		return nil
	}

	if pages == 0 {
		pages = defaultUserStackPages
	}

	for n := range pages {
		addr := uint32(UserStackTop) - (n+1)*pageSize

		if env.inRegion(addr) && env.pageAt(addr) {
			continue
		}

		if st := env.createPage(addr, registers.User); st != ssNormal {
			return vmserrors.New(st)
		}
	}

	return nil
}

// expandStack is EXE$EXPANDSTK (the book's 16.2.1.3): in created space,
// it creates the pages from P1's low end down to the one holding addr, a
// page at a time, each as $CRETVA creates one for user mode, P1
// lengthening as each is. It returns SS$_NORMAL when the page at addr
// exists afterward (an address already inside P1, or outside P1
// altogether, needs nothing), or creation's status where it stopped (the
// pages created before it are kept). Outside created space, where P1's
// table is whole, there's nothing to create.
func (env *Environment) expandStack(addr uint32) uint32 {
	if addr < p1Base || addr >= s0Base || !env.createdSpace() {
		return ssNormal
	}

	target := addr &^ pageMask

	// The table area must hold the whole expansion, or nothing is created
	// (spaceHolds).
	if !env.spaceHolds(pageRange{first: target, last: env.p1Low() - pageSize}) {
		return ssVasFull
	}

	for low := env.p1Low(); low > target; low -= pageSize {
		if st := env.createPage(low-pageSize, registers.User); st != ssNormal {
			return st
		}
	}

	return ssNormal
}

// expandUserStack is the System's stack expander (vm.Memory's
// SetStackExpander): a user-mode access to addr below P1's low end in the
// address space space, the current process's. It reports whether the
// process's stack now reaches addr.
func (sys *System) expandUserStack(space vm.AddressSpace, addr uint32) bool {
	env := sys.processForSpace(space)
	if env == nil || !env.createdSpace() {
		return false
	}

	return env.expandStack(addr) == ssNormal
}

// resetUserStack is image rundown's last word on the user stack: the
// image's stack ends with the image.
//
// In created space the pages below the stack's top are gone already
// (deleteImageP1), and the next image's activation creates its stack
// anew. With paging off, where P1's table is whole and the reserve stays,
// each page of the reserve that isn't as a new address space has it gets
// that form again (ProcessPTE: demand-zero, read/write, user mode's), its
// frame and page file block released. That covers a page that the image
// wrote, one that it deleted ($DELTVA), one that it protected or gave
// another owner ($SETPRT, $CRETVA), and one that is paged out: the next
// image finds zeros, as on VMS.
//
// The pages are user mode's own, so an image may do any of that, and then
// it faults with no stack to report the fault on: that is the image's
// business, and it ends (noStackToReport). The damage ends there, because
// nothing but the image is on the stack.
func (env *Environment) resetUserStack() {
	if env.createdSpace() {
		return
	}

	space := env.pageSpace()

	for addr := uint32(userStackBottom); addr < UserStackTop; addr += pageSize {
		env.resetPage(space, addr, ProcessPTE(true, (addr-p1Base)/pageSize))
	}
}
