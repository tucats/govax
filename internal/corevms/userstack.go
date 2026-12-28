package corevms

import (
	"github.com/tucats/govax/internal/cpu"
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
// Process 1 of a single-user govax is the one exception: the console
// calls its image from a frame on the user stack (docs/planning/PHASE-210,
// subtask 9), so the part of the stack from that frame up is kept, and
// repaired (imageP1Top, keepLiveStack).

// defaultUserStackPages is the user stack's size for an image without a
// user stack ISD: LINK's default STACK= (the book's 21.1.1.3).
const defaultUserStackPages = 20

// CreateUserStack creates the user stack for the image being activated in
// env's process, pages pages just below UserStackTop (0 for LINK's
// default), each page that doesn't exist created as $CRETVA creates one
// for user mode. A page that exists (process 1's, with the console's
// frames, kept through the last rundown) is left as it is. The pages are created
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
// In created space the pages below imageP1Top are gone already
// (deleteImageP1), and the next image's activation creates its stack
// anew. With paging off, where P1's table is whole and the reserve stays,
// each page of the reserve below imageP1Top that isn't as a new address
// space has it gets that form again (ProcessPTE: demand-zero, read/write,
// user mode's), its frame and page file block released. That covers a
// page that the image wrote, one that it deleted ($DELTVA), one that it
// protected or gave another owner ($SETPRT, $CRETVA), and one that is
// paged out: the next image finds zeros, as on VMS.
//
// The pages are user mode's own, so an image may do any of that, and then
// it faults with no stack to report the fault on: that is the image's
// business, and it ends (noStackToReport). The damage ends there, because
// nothing but the image is on the stack.
func (env *Environment) resetUserStack() {
	top := env.imageP1Top()

	if !env.createdSpace() {
		space := env.pageSpace()

		for addr := uint32(userStackBottom); addr < top; addr += pageSize {
			env.resetPage(space, addr, ProcessPTE(true, (addr-p1Base)/pageSize))
		}
	}

	env.keepLiveStack(top)
}

// keepLiveStack repairs the part of the user stack that rundown keeps,
// from top up: process 1's alone, the frames that the console called the
// image from (imageP1Top). Each page there is once more a page that user
// mode may read and write: one that is gone comes back as a new
// demand-zero page, and one whose protection or owner was changed gets
// them back, and keeps its contents. The console depends on nothing those
// contents hold (cpu.ImageEnder), so a page that comes back zeroed costs
// it nothing: a frame of zeros has no handler and ends the search of the
// stack.
func (env *Environment) keepLiveStack(top uint32) {
	created := env.createdSpace()
	space := env.pageSpace()

	for addr := top; addr < UserStackTop; addr += pageSize {
		fresh := ProcessPTE(true, (addr-p1Base)/pageSize)

		pte, err := env.mem.LookupPTEIn(env.cpu, space, addr)

		switch {
		case err != nil && !created:
			// No entry to repair.

		case err != nil || !pageExists(pte):
			// Deleted. In created space the page is created as $CRETVA
			// creates one, charged to the paging file quota; should the
			// quota refuse it, the next image's activation tries again
			// (CreateUserStack).
			if created {
				_ = env.createPage(addr, registers.User)
			} else {
				env.resetPage(space, addr, fresh)
			}

		case pte.Protection() != fresh.Protection() || pte.Owner() != fresh.Owner():
			pte.SetProtection(fresh.Protection())
			pte.SetOwner(fresh.Owner())

			_ = env.mem.StorePTEIn(env.cpu, space, addr, pte)
		}
	}
}

// imageP1Top is where the image's part of P1 ends, and with it what
// image rundown deletes or resets (deleteImageP1, resetUserStack):
// UserStackTop, the whole stack, in every process whose image was started
// at the stack's top with nothing above it. In process 1, whose image the
// console calls from a frame on the user stack, it is the page that the
// user stack pointer is in when that pointer is below the top: that page
// and those above it hold what called the image. Process 1's user stack
// pointer is usually back at UserStackTop when an image ends, and then
// the whole stack goes there too.
func (env *Environment) imageP1Top() uint32 {
	if !env.isProcessOne() {
		return UserStackTop
	}

	usp := env.userStackPointer()
	if usp >= p1Base && usp < UserStackTop {
		return max(usp&^pageMask, env.p1Low())
	}

	return UserStackTop
}

// userStackPointer is the user stack pointer of env's process: SP when
// the process is current and running in user mode (not on the interrupt
// stack), its USP register when it's current in another mode, and its
// hardware PCB's copy when it isn't current.
func (env *Environment) userStackPointer() uint32 {
	c := env.cpu

	if env.Space == nil || vm.CurrentAddressSpace(c).Same(env.Space.AddressSpace) {
		if psl := c.PSL(); psl.CurMod() == registers.User && !psl.IS() {
			return c.GPR(registers.SP)
		}

		return c.PR(registers.USP)
	}

	if env.Stacks == nil || env.Stacks.PCBB == 0 {
		return UserStackTop
	}

	pcb, err := cpu.ReadPCB(env.mem, env.Stacks.PCBB)
	if err != nil {
		return UserStackTop
	}

	return pcb.SP[registers.User]
}
