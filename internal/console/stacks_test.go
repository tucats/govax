package console

import (
	"io"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/cpu"
	"github.com/tucats/govax/internal/machine"
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/testproc"
	"github.com/tucats/govax/internal/vm"
)

// s0Protection returns the protection code of the S0 page holding va.
func s0Protection(t *testing.T, c *Console, va uint32) vm.Protection {
	t.Helper()

	_, _, pte, err := c.Mem.LookupPTE(c.CPU, va)
	if err != nil {
		t.Fatalf("LookupPTE(%08X): %v", va, err)
	}

	return pte.Protection()
}

// TestBuildStacks lays out a new process's kernel and executive stacks
// after STARTUP.COM, with STARTUP.COM's sizes, and checks MODE-STACKS.md's
// layout and protections, the stack pointers, and the PCB page. The
// supervisor stack is in the process's P1, made with its address space
// (TestSupervisorStackInP1).
func TestBuildStacks(t *testing.T) {
	t.Parallel()
	c := bootedConsole(t)
	sys := c.RTL.System
	free := sys.S0Pool().FreePages()

	st, err := sys.BuildStacks(0x302, 20, 8)
	if err != nil {
		t.Fatalf("BuildStacks: %v", err)
	}

	if used := free - sys.S0Pool().FreePages(); used != 29+1 {
		t.Errorf("stacks and PCB took %d pool pages, want 30", used)
	}

	b := st.Base
	if st.KSP != b+20*512-4 || st.ESP != b+29*512-4 || st.SSP != corevms.SupervisorStackTop || st.USP != corevms.UserStackTop {
		t.Errorf("pointers KSP %08X ESP %08X SSP %08X USP %08X, base %08X", st.KSP, st.ESP, st.SSP, st.USP, b)
	}

	want := []struct {
		page uint32
		prot vm.Protection
	}{
		{0, vm.ProtKW}, {19, vm.ProtKW}, // kernel stack: kernel-only
		{20, vm.ProtNA},                  // guard
		{21, vm.ProtEW}, {28, vm.ProtEW}, // executive stack
	}

	for _, w := range want {
		if got := s0Protection(t, c, b+w.page*512); got != w.prot {
			t.Errorf("stack page %d: protection %v, want %v", w.page, got, w.prot)
		}
	}

	// User mode can't read the kernel stack, nor any other process's.
	if s0Protection(t, c, st.KSP).Allows(registers.User, vm.AccessRead) {
		t.Error("user mode can read a new process's kernel stack")
	}

	// Executive mode may push on its stack but not past its bottom.
	if !s0Protection(t, c, st.ESP).Allows(registers.Executive, vm.AccessWrite) ||
		s0Protection(t, c, st.ESP-8*512).Allows(registers.Executive, vm.AccessWrite) {
		t.Error("the executive stack or its guard page has the wrong access")
	}

	// The PCB: a kernel-only page, at a physical address S0's table
	// gives.
	if got := s0Protection(t, c, st.PCB); got != vm.ProtKW {
		t.Errorf("PCB page protection %v, want KW", got)
	}

	if pa, err := c.Mem.TranslateIn(c.CPU, vm.AddressSpace{}, st.PCB, vm.AccessRead); err != nil || pa != st.PCBB {
		t.Errorf("PCB %08X -> %#x (%v), PCBB %#x", st.PCB, pa, err, st.PCBB)
	}

	// Freed and allocated again, the pages are back to S0's default.
	sys.S0Pool().FreeProcess(0x302)

	again, err := sys.AllocateS0(30, 0x303, "x")
	if err != nil || again != b {
		t.Fatalf("AllocateS0 = %08X, %v; want %08X", again, err, b)
	}

	for page := range uint32(30) {
		if got := s0Protection(t, c, b+page*512); got != vm.ProtURKW {
			t.Errorf("reallocated page %d: protection %v, want URKW", page, got)
		}
	}

	if _, err := sys.BuildStacks(0x302, 0, 8); err == nil {
		t.Error("BuildStacks with no kernel stack succeeded")
	}
}

// TestProcessOneStacksAndPCB: process 1 adopts VMINIT's stacks, and gets
// a PCB page the first time one is needed, and the same one after.
func TestProcessOneStacksAndPCB(t *testing.T) {
	t.Parallel()
	c := bootedConsole(t)
	st := c.RTL.Stacks

	if st == nil || st.KSP != c.CPU.PR(registers.KSP) || st.USP != corevms.UserStackTop || st.Base != 0 || st.PCB != 0 {
		t.Fatalf("process 1's stacks %+v", st)
	}

	pcbb, err := c.RTL.EnsurePCB(c.RTL)
	if err != nil || pcbb == 0 || pcbb != st.PCBB {
		t.Fatalf("EnsurePCB = %#x, %v (stacks %+v)", pcbb, err, st)
	}

	if again, _ := c.RTL.EnsurePCB(c.RTL); again != pcbb {
		t.Errorf("second EnsurePCB = %#x, want %#x", again, pcbb)
	}
}

// TestInitialPCB: a new process's first PCB holds its stacks and address
// space, round-trips through memory, and has no AST pending.
func TestInitialPCB(t *testing.T) {
	t.Parallel()
	c := bootedConsole(t)
	sys := c.RTL.System

	space, err := sys.BuildAddressSpace(0x302, 64, 64)
	if err != nil {
		t.Fatal(err)
	}

	st, err := sys.BuildStacks(0x302, 4, 2)
	if err != nil {
		t.Fatal(err)
	}

	var psl registers.PSL

	psl.SetCurMod(registers.User)
	psl.SetPrvMod(registers.User)

	p := corevms.InitialPCB(space, st, 0x200, psl)

	if err := cpu.WritePCB(c.Mem, st.PCBB, &p); err != nil {
		t.Fatal(err)
	}

	back, err := cpu.ReadPCB(c.Mem, st.PCBB)
	if err != nil || back != p {
		t.Errorf("PCB read back %+v (%v), want %+v", back, err, p)
	}

	if p.AddressSpace() != space.AddressSpace || p.SP[registers.Kernel] != st.KSP || p.SP[registers.Supervisor] != corevms.SupervisorStackTop ||
		p.SP[registers.User] != corevms.UserStackTop || p.ASTLVL != 4 {
		t.Errorf("initial PCB %+v", p)
	}
}

// TestSupervisorStackInP1: every process's supervisor stack is in its
// own P1 where VMS 7.1 has it, the 32 pages that end at 7FFED800
// (docs/planning/PHASE-210 - DCL in supervisor mode.md, Decision 12), with
// paging on and off. The stack's pages belong to supervisor mode, which
// alone of the outer two modes may write them; the page below is a guard
// that kernel mode owns; process 1's stack and a new process's are
// different pages at the same addresses; and $SETPRT, $CRETVA, and
// $DELTVA asked for user mode refuse the stack and its guard,
// SS$_PAGOWNVIO, as VMS 7.1 refused them (testdata/mode210's case S1).
//
// The image driver's page, just below the P1 vector
// (corevms.ImageDriverPage), is tested with it: a page of each process's
// own that every mode may read, that kernel mode alone may write, and
// that the same services refuse, since kernel mode owns it.
func TestSupervisorStackInP1(t *testing.T) {
	testproc.Parallel(t)

	for _, paging := range []bool{false, true} {
		t.Run(map[bool]string{false: "paging off", true: "paging on"}[paging], func(t *testing.T) {
			if testproc.Isolate(t) {
				return
			}

			withSettings(t, map[string]string{machine.PagingSetting: strconv.FormatBool(paging)})

			c := newServiceConsole(t)
			sys := c.RTL.System

			env, err := corevms.NewEnvironment(sys, c.Logicals, nil, io.Discard)
			if err != nil {
				t.Fatal(err)
			}

			if env.Space, err = sys.BuildAddressSpace(env.Process.PID, 64, 8192); err != nil {
				t.Fatal(err)
			}

			const top = corevms.SupervisorStackTop

			low := uint32(top) - corevms.SupervisorStackPages*512
			guard := low - 512

			if c.CPU.PR(registers.SSP) != top || c.RTL.Stacks.SSP != top {
				t.Errorf("process 1's SSP is %08X (its stacks' %08X), want %08X", c.CPU.PR(registers.SSP), c.RTL.Stacks.SSP, uint32(top))
			}

			spaces := map[string]vm.AddressSpace{
				"process 1":     vm.CurrentAddressSpace(c.CPU),
				"a new process": env.Space.AddressSpace,
			}

			for name, space := range spaces {
				entry := func(addr uint32) vm.PTE {
					t.Helper()

					pte, err := c.Mem.LookupPTEIn(c.CPU, space, addr)
					if err != nil {
						t.Fatalf("%s: the PTE of %08X: %v", name, addr, err)
					}

					return pte
				}

				for addr := low; addr < top; addr += 512 {
					if pte := entry(addr); pte.Valid() || pte.Protection() != vm.ProtURSW || pte.Owner() != uint8(registers.Supervisor) {
						t.Errorf("%s: stack page %08X has the PTE %08X, want demand-zero, URSW, supervisor's", name, addr, uint32(pte))
					}
				}

				if pte := entry(guard); pte.Valid() || pte.Protection() != vm.ProtKR || pte.Owner() != uint8(registers.Kernel) {
					t.Errorf("%s: the guard page has the PTE %08X, want KR, kernel's", name, uint32(pte))
				}

				const driver = corevms.ImageDriverPage

				if pte := entry(driver); pte.Valid() || pte.Protection() != vm.ProtURKW || pte.Owner() != uint8(registers.Kernel) {
					t.Errorf("%s: the image driver's page has the PTE %08X, want demand-zero, URKW, kernel's", name, uint32(pte))
				}

				// On either side of the stack, and between it and the
				// driver's page: no page at all with paging on, and a
				// process's ordinary page with it off.
				for _, addr := range []uint32{guard - 512, top, driver - 512} {
					want := vm.PTE(0)
					if !paging {
						want = corevms.ProcessPTE(true, (addr-0x40000000)/512)
					}

					if pte := entry(addr); pte != want {
						t.Errorf("%s: the page at %08X beside the stack has the PTE %08X, want %08X", name, addr, uint32(pte), uint32(want))
					}
				}
			}

			// The two stacks are two pages: what one process pushes, the
			// other doesn't see.
			if err := c.Mem.StoreLongwordIn(c.CPU, spaces["process 1"], top-4, 0x11111111); err != nil {
				t.Fatalf("a store to process 1's stack: %v", err)
			}

			if err := c.Mem.StoreLongwordIn(c.CPU, spaces["a new process"], top-4, 0x22222222); err != nil {
				t.Fatalf("a store to the new process's stack: %v", err)
			}

			for name, want := range map[string]uint32{"process 1": 0x11111111, "a new process": 0x22222222} {
				if got, err := c.Mem.LoadLongwordIn(c.CPU, spaces[name], top-4); err != nil || got != want {
					t.Errorf("%s: the stack's last longword is %08X (%v), want %08X", name, got, err, want)
				}
			}

			// Nor do two processes share a driver's page.
			for name, value := range map[string]uint32{"process 1": 0x33333333, "a new process": 0x44444444} {
				if err := c.Mem.StoreLongwordIn(c.CPU, spaces[name], corevms.ImageDriverPage, value); err != nil {
					t.Fatalf("a store to the driver's page of %s: %v", name, err)
				}
			}

			for name, want := range map[string]uint32{"process 1": 0x33333333, "a new process": 0x44444444} {
				if got, err := c.Mem.LoadLongwordIn(c.CPU, spaces[name], corevms.ImageDriverPage); err != nil || got != want {
					t.Errorf("%s: the driver's page holds %08X (%v), want %08X", name, got, err, want)
				}
			}

			// Each mode's access, in process 1: supervisor mode pushes and
			// user mode only reads, and neither touches the guard. The
			// driver's page is read by every mode and written by kernel
			// mode alone.
			access := func(mode registers.AccessMode, addr uint32, kind vm.AccessType) bool {
				psl := c.CPU.PSL()
				old := psl

				psl.SetCurMod(mode)
				c.CPU.SetPSL(psl)
				c.Mem.InvalidateProtection()

				_, err := c.Mem.Translate(c.CPU, addr, kind)

				c.CPU.SetPSL(old)
				c.Mem.InvalidateProtection()

				return err == nil
			}

			for _, tc := range []struct {
				mode registers.AccessMode
				addr uint32
				kind vm.AccessType
				ok   bool
			}{
				{registers.Supervisor, top - 4, vm.AccessWrite, true},
				{registers.Supervisor, low, vm.AccessWrite, true},
				{registers.User, top - 4, vm.AccessRead, true},
				{registers.User, top - 4, vm.AccessWrite, false},
				{registers.Supervisor, guard + 508, vm.AccessWrite, false},
				{registers.Supervisor, guard + 508, vm.AccessRead, false},
				{registers.User, guard + 508, vm.AccessRead, false},
				{registers.User, corevms.ImageDriverPage, vm.AccessRead, true},
				{registers.User, corevms.ImageDriverPage, vm.AccessWrite, false},
				{registers.Supervisor, corevms.ImageDriverPage, vm.AccessWrite, false},
				{registers.Executive, corevms.ImageDriverPage + 508, vm.AccessWrite, false},
				{registers.Kernel, corevms.ImageDriverPage, vm.AccessWrite, true},
			} {
				if got := access(tc.mode, tc.addr, tc.kind); got != tc.ok {
					t.Errorf("mode %d, access %d at %08X: allowed %v, want %v", tc.mode, tc.kind, tc.addr, got, tc.ok)
				}
			}

			// User mode may change none of it: the stack's highest and
			// lowest pages, the guard, and the driver's page.
			for _, addr := range []uint32{top - 512, low, guard, corevms.ImageDriverPage} {
				before := pteAt(t, c, addr)

				putRange(t, c, vaInadr, addr, addr+511)

				for _, call := range []struct {
					name string
					args []uint32
				}{
					{"SYS$SETPRT", []uint32{vaInadr, 0, 3, uint32(vm.ProtUW), 0}},
					{"SYS$CRETVA", []uint32{vaInadr, 0, 3}},
					{"SYS$DELTVA", []uint32{vaInadr, 0, 3}},
				} {
					if got := callService(t, c, call.name, call.args...); got != ssPagOwnVio {
						t.Errorf("%s of %08X for user mode = %#x, want SS$_PAGOWNVIO", call.name, addr, got)
					}
				}

				if after := pteAt(t, c, addr); after != before {
					t.Errorf("the PTE of %08X is %08X after the services, was %08X", addr, uint32(after), uint32(before))
				}
			}
		})
	}
}

// supervisorASTProgram declares an AST for supervisor mode from kernel
// mode and drops to user mode, where it is delivered. The AST routine
// notes its PSL and its stack pointer, and pushes two pages' worth of the
// stack, which a stack of one page couldn't hold.
const supervisorASTProgram = `
	.microkernel
	.p1vector

	.entry	main, ^m<>
	mtpr	#0, #^X12		; IPL 0: ASTs can be delivered
	pushl	#2			; acmode: supervisor
	pushl	#7			; astprm
	pushal	@#noted			; astadr
	calls	#3, @#sys$dclast
	movl	r0, @#status
	pushl	#^X03C00000		; PSL: current and previous mode user
	pushal	@#inuser
	rei
inuser:	nop				; the AST is delivered here
	movl	#1, r0
	ret

	.entry	noted, ^m<r2>
	movpsl	@#sawpsl
	movl	sp, @#sawsp
	movl	b^4(ap), @#sawprm
	movl	#256, r2		; 1024 bytes of the stack
deeper:	pushl	r2
	sobgtr	r2, deeper
	movl	sp, @#sawlow
	ret

status:	.long	0
sawpsl:	.long	0
sawsp:	.long	0
sawprm:	.long	0
sawlow:	.long	0

	.end	main
`

// TestSupervisorASTOnP1Stack: an AST for supervisor mode runs on the
// supervisor stack in P1, with paging off and on (where the stack's
// pages are faulted in as the AST's frame is pushed), and leaves the
// stack pointer where it was.
func TestSupervisorASTOnP1Stack(t *testing.T) {
	testproc.Parallel(t)

	for _, paging := range []bool{false, true} {
		t.Run(map[bool]string{false: "paging off", true: "paging on"}[paging], func(t *testing.T) {
			if testproc.Isolate(t) {
				return
			}

			withSettings(t, map[string]string{machine.PagingSetting: strconv.FormatBool(paging)})

			c := newBootableConsole(t)

			src := filepath.Join(t.TempDir(), "supast.asm")
			if err := os.WriteFile(src, []byte(supervisorASTProgram), 0o644); err != nil {
				t.Fatal(err)
			}

			addr, hasEntry, err := c.Assemble(src)
			if err != nil || !hasEntry {
				t.Fatalf("Assemble: %v (entry %v)", err, hasEntry)
			}

			if runErr, hitCap := callBounded(t, c, addr, 100_000); runErr != nil || hitCap {
				t.Fatalf("running the program: %v (ran out of steps: %v)", runErr, hitCap)
			}

			value := func(name string) uint32 {
				t.Helper()

				a, ok := c.Symbols.Get(name)
				if !ok {
					t.Fatalf("no %s symbol", name)
				}

				v, err := c.Mem.LoadLongword(c.CPU, a)
				if err != nil {
					t.Fatalf("%s: %v", name, err)
				}

				return v
			}

			if got := value("STATUS"); got != ssNormal {
				t.Fatalf("$DCLAST = %#x", got)
			}

			if got := c.CPU.GPR(registers.R0); got != 1 {
				t.Errorf("R0 = %d, want 1: the program ran to its end", got)
			}

			const top = corevms.SupervisorStackTop

			if psl := registers.PSL(value("SAWPSL")); psl.CurMod() != registers.Supervisor || psl.PrvMod() != registers.User {
				t.Errorf("the AST routine's PSL is %08X, want supervisor mode from user mode", uint32(psl))
			}

			// The AST's frame is six longwords and the routine's call frame
			// a few more: the routine's SP is just below the stack's top.
			if sp := value("SAWSP"); sp >= top || sp < top-128 {
				t.Errorf("the AST routine's SP is %08X, want just below %08X", sp, uint32(top))
			}

			if low := value("SAWLOW"); low >= top-1024 || low < top-corevms.SupervisorStackPages*512 {
				t.Errorf("after 256 pushes SP was %08X, want on the supervisor stack, more than 2 pages below %08X", low, uint32(top))
			}

			if got := value("SAWPRM"); got != 7 {
				t.Errorf("the AST's parameter was %d, want 7", got)
			}

			if got := c.CPU.PR(registers.SSP); got != top {
				t.Errorf("SSP is %08X after the AST, want %08X again", got, uint32(top))
			}

			if n := c.RTL.PendingASTs(); n != 0 {
				t.Errorf("%d ASTs still queued, want 0", n)
			}
		})
	}
}
