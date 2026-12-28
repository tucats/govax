package corevms

import (
	"fmt"

	"github.com/tucats/govax/internal/cpu"
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/vm"
)

// A process's stacks and hardware PCB (Phase 43).
//
// A VAX keeps one stack per access mode (kernel, executive, supervisor,
// user), and the CPU switches between them when the mode changes: a
// system service called from user mode runs on the kernel or executive
// stack, never on the user's. Each process needs all four, because a
// process that is switched out in the middle of a service leaves its
// frames on its own kernel stack, to be resumed later. Only the interrupt
// stack is shared: interrupts belong to no process.
//
// docs/MODE-STACKS.md describes process 1's layout, which VMINIT lays out
// in S0 below CONSOLE$SCRATCH. A new process gets the same layout in one
// run of S0 pool pages:
//
//	kernel stack       kernel pages, KW
//	guard page         NA
//	executive stack    executive pages, EW
//
// The other two stacks are in the process's own P1, as VMS has them:
// the supervisor stack a little below the P1 vector (regions.go's "The
// supervisor stack"), made with the address space, and the user stack
// below UserStackTop. Each is at the same address in every process
// (0x7FFED800 and 0x7FE00000 are their high ends), as each P1 is
// private. The supervisor stack is the command interpreter's, and S0 is
// every process's: in S0, one process's supervisor-mode code could reach
// another's stack.
//
// The kernel stack is kernel-only, as VMS's is. S0 is every process's, so
// a kernel stack any mode could read would show one process's kernel
// frames (its saved registers, a service's arguments) to every other.
// Process 1's kernel stack is the exception, URKW: the console builds
// the frame that CALLs a program on it, and a program that drops to user
// mode reads that frame with its last RET (MODE-STACKS.md). No other
// process does that: each image starts from its user stack.
//
// The hardware PCB, the 96 bytes LDPCTX loads a process's registers from
// and SVPCTX saves them to (internal/cpu/context.go), gets a pool page of
// its own, kernel-only (KW). VMS keeps it in the process header, beside
// the process's page tables; a page apart is simpler and costs one page
// per process. PCBB holds its *physical* address: LDPCTX and SVPCTX run
// with the old process's mapping or none, so the PCB is never looked up
// through a page table.

// UserStackTop is every process's initial user stack pointer, in its P1.
const UserStackTop = 0x7FE00000

// ProcessStacks is a process's privileged stacks and hardware PCB.
type ProcessStacks struct {
	// KSP and ESP are the initial kernel and executive stack pointers
	// (each its stack's last longword); SSP and USP the supervisor's and
	// the user's (each its stack's high end, in P1).
	KSP, ESP, SSP, USP uint32

	// Base is the S0 address of the pool run holding the kernel and
	// executive stacks; zero for process 1, whose stacks are VMINIT's.
	Base uint32

	// PCB is the S0 address of the hardware PCB's page, and PCBB its
	// physical address (what the PCBB register holds while the process
	// is current). Zero until the process has one (EnsurePCB).
	PCB, PCBB uint32
}

// AdoptStacks returns process 1's stacks: VMINIT's, as the CPU's stack
// registers describe them. Process 1 has no PCB until EnsurePCB gives it
// one: VMINIT's layout has no room for it, and the pool's first pages
// are the microkernel's, claimed as ASM deposits it.
func AdoptStacks(c *registers.CPU) *ProcessStacks {
	return &ProcessStacks{
		KSP: c.PR(registers.KSP), ESP: c.PR(registers.ESP), SSP: c.PR(registers.SSP), USP: c.PR(registers.USP),
	}
}

// BuildStacks allocates a new process's kernel and executive stacks
// (with kernel and executive pages; each at least 1) and its PCB page
// from the S0 pool, charged to pid, with the layout and protections
// above. The supervisor stack needs no allocation: its pages are part of
// the process's address space (BuildAddressSpace), and its pointer starts
// at SupervisorStackTop.
func (sys *System) BuildStacks(pid, kernel, executive uint32) (*ProcessStacks, error) {
	if kernel == 0 || executive == 0 {
		return nil, fmt.Errorf("every stack needs at least a page (%d, %d asked for)", kernel, executive)
	}

	pages := kernel + 1 + executive

	base, err := sys.AllocateS0(pages, pid, "privileged stacks")
	if err != nil {
		return nil, err
	}

	st := &ProcessStacks{Base: base, SSP: SupervisorStackTop, USP: UserStackTop}

	// Lay the run out from the bottom: each stack's pointer starts at its
	// last longword, and its guard page is just below it.
	err = sys.SetS0Protection(base, kernel, vm.ProtKW)

	va := base + kernel*pageSize
	st.KSP = va - 4

	type part struct {
		pages uint32
		prot  vm.Protection
		sp    *uint32
	}

	for _, p := range []part{{executive, vm.ProtEW, &st.ESP}} {
		if err != nil {
			break
		}

		if err = sys.SetS0Protection(va, 1, vm.ProtNA); err != nil {
			break
		}

		va += pageSize

		if err = sys.SetS0Protection(va, p.pages, p.prot); err != nil {
			break
		}

		va += p.pages * pageSize
		*p.sp = va - 4
	}

	if err == nil {
		err = sys.allocatePCB(pid, st)
	}

	if err != nil {
		sys.FreeS0(base)

		return nil, err
	}

	return st, nil
}

// EnsurePCB gives env's process a hardware PCB page if it has none yet
// (process 1 starts without one; see AdoptStacks), and returns the PCB's
// physical address.
func (sys *System) EnsurePCB(env *Environment) (uint32, error) {
	if env.Stacks == nil {
		return 0, fmt.Errorf("process %08X has no stacks (VMINIT has not been run)", env.Process.PID)
	}

	if env.Stacks.PCB == 0 {
		if err := sys.allocatePCB(env.Process.PID, env.Stacks); err != nil {
			return 0, err
		}
	}

	return env.Stacks.PCBB, nil
}

// allocatePCB allocates st's PCB page, kernel-only, and finds its physical
// address.
func (sys *System) allocatePCB(pid uint32, st *ProcessStacks) error {
	va, err := sys.AllocateS0(1, pid, "hardware PCB")
	if err != nil {
		return err
	}

	pa, err := sys.mem.TranslateIn(sys.cpu, vm.AddressSpace{}, va, vm.AccessRead)
	if err == nil {
		err = sys.SetS0Protection(va, 1, vm.ProtKW)
	}

	if err != nil {
		sys.FreeS0(va)

		return err
	}

	st.PCB, st.PCBB = va, pa

	return nil
}

// InitialPCB is the hardware PCB a new process starts from: its stacks'
// initial pointers, its address space's registers, zeroed general
// registers, and pc and psl to start at. ASTLVL is 4, "no AST pending in
// any mode" (an AST is delivered when the current mode is at or below
// ASTLVL, and mode 4 doesn't exist). The first LDPCTX and REI for the
// process (or the Go switcher's LoadContext) load it.
func InitialPCB(space *ProcessSpace, st *ProcessStacks, pc uint32, psl registers.PSL) cpu.PCB {
	return cpu.PCB{
		SP:   [4]uint32{st.KSP, st.ESP, st.SSP, st.USP},
		PC:   pc,
		PSL:  psl,
		P0BR: space.P0BR, P0LR: space.P0LR,
		P1BR: space.P1BR, P1LR: space.P1LR,
		ASTLVL: 4,
	}
}
