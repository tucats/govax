package corevms

import (
	"fmt"

	"github.com/tucats/govax/internal/cpu"

	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/vmsdef"
)

// AST delivery: the RTL's half (docs/planning/PHASE-26 - more system
// services.md subtask 15).
//
// # ASTs in brief
//
// An AST (asynchronous system trap) is a procedure call VMS makes on a
// program's behalf, *interrupting* it, when something it asked about
// happens: a timer expires ($SETIMR's astadr), a request completes
// ($GETJPI's), or the program simply asks for one ($DCLAST). The
// program continues afterwards as if nothing had happened. It's how VMS
// programs do asynchronous work without threads: start an operation,
// get on with something else (or $HIBER), and let an AST routine handle
// the completion.
//
// An AST belongs to an *access mode* (kernel 0, executive 1, supervisor
// 2, user 3): it runs in that mode. Each mode has its own queue of
// pending ASTs, its own "ASTs enabled" switch ($SETAST), and at most one
// AST running at a time — an AST routine is never interrupted by
// another AST of its own mode, so it needn't be reentrant.
//
// # When an AST is delivered
//
// Between any two instructions, the engine asks NextAST whether an AST
// can run now. VMS keeps a process's ASTs in one queue ordered by mode,
// kernel's first, oldest first within a mode, and its AST delivery
// interrupt looks only at the queue's first AST (*VAX/VMS Internals and
// Data Structures*, 7.2.2 and 7.3.1). That AST, of mode m, runs only if
// all of these hold:
//
//   - The CPU is running in mode m or a less privileged one. A user-mode
//     AST never interrupts kernel code, but a kernel-mode AST does
//     interrupt user code: the CPU is switched into kernel mode to run it
//     (see "Changing mode" below).
//   - IPL is below 2 (IPL$_ASTDEL) and the CPU isn't on the interrupt
//     stack. So an interrupt handler, or kernel code that raised IPL to
//     protect itself, is never interrupted by an AST.
//   - ASTs are enabled for mode m ($SETAST).
//   - No AST of mode m is already running.
//
// If it can't run, no AST runs: the ASTs behind it wait for it.
//
// Because waiting services ($WAITFR, $HIBER) wait by re-executing their
// XFC instruction every step (see ErrWait), each retry is an instruction
// boundary where an AST can be delivered. The AST's saved PC is the XFC,
// so when the routine returns the wait resumes — VMS's "the wait is
// interrupted by the AST, then re-executed" — and if the routine called
// $WAKE or $SETEF, the re-executed wait is now satisfied.
//
// # The AST's stack frame
//
// NextAST pushes six longwords on the current stack, which together are
// both the routine's argument list and the saved state to restore:
//
//	SP+0   5          argument count
//	SP+4   astprm     the request's parameter
//	SP+8   R0         the interrupted program's registers ...
//	SP+12  R1
//	SP+16  PC         ... where it was ...
//	SP+20  PSL        ... and its processor status.
//
// (R0 and R1 are saved because the calling standard lets a procedure
// change them without saving them; every other register the routine
// changes is saved and restored by the call frame, from its entry mask.)
// The engine then calls the routine as CALLG (SP), routine would, with
// the return address set to the AST exit below.
//
// # How an AST returns
//
// The return address is the P1-vector entry SYS$CLRAST, plus 2: past
// the entry's (unused) procedure entry mask, at its XFC instruction. On
// VMS, SYS$CLRAST is the (undocumented) system service AST delivery
// returns through; govax uses its vector entry the same way. So the
// routine's RET lands on that XFC, which calls serviceSysClrast, which
// pops the six longwords and puts back R0, R1, PC, and PSL. Execution
// continues at the interrupted instruction.
//
// On VMS the routine's return address is EXE$ASTRET, the AST return
// point in the executive (the Internals book's 4.4.7 and 7.3), in
// system space, and a traceback dump shows that PC as the AST frame's
// saved PC. govax has an EXE$ASTRET too, in S0 (ASTExitStub): the
// machine places it with the shim stubs and installs its address as the
// System's ASTExit, and it jumps to the SYS$CLRAST entry's XFC. Until
// then (or in a test with no stubs) the routine returns straight to
// that XFC.
//
// This needs the P1 vector's stubs in memory (assembled by .P1VECTOR, as
// any program calling system services has). NextAST checks the XFC is
// there before delivering.
//
// # Changing mode
//
// Each access mode has its own stack. When the AST's mode is more
// privileged than the CPU's (docs/planning/PHASE-26 - more system services.md
// subtask 22), NextAST first switches the CPU into it, as VMS does: the current
// stack pointer is saved in the current mode's stack-pointer register (USP,
// SSP, ESP), PSL<CUR_MOD> becomes the AST's mode, PSL<PRV_MOD> the interrupted
// one, and SP the AST mode's saved stack pointer (KSP, ...). The frame then
// goes on that stack, holding the interrupted, less privileged PSL. The AST
// exit sees that PSL's mode and switches back the same way, the
// equivalent of REI. An AST exit never switches to a *more* privileged
// mode than the AST's: a routine that forges its frame can't gain
// privilege.
//
// # The command interpreter's AST
//
// DCL interrupts the image that its process runs with an AST of its own
// when the terminal's Ctrl/Y is typed (internal/dclshell's subcli.go).
// On VMS that AST is a supervisor-mode one, since DCL is supervisor-mode
// code: nothing that a user-mode image does holds it back, neither
// $SETAST's switch, which is the caller's mode's alone, nor a user-mode
// AST routine that never returns. A user can always stop their own
// program.
//
// govax's DCL is Go, reached from a stub that runs in user mode on the
// user stack, so its AST runs in user mode too. It is still the command
// interpreter's and not the image's (astRequest.cli): it is delivered
// whatever user mode's switch says and whether or not a user-mode AST
// runs, it is ahead of every user-mode AST in the queue, as a
// supervisor-mode one is, and it has an active flag and a frame of its
// own (cliActive, cliFrame), so it nests inside a user-mode AST it
// interrupted. While it runs no user-mode AST is delivered: the image
// is stopped beneath it, as it is beneath VMS's.

// astDeliveryIPL is IPL$_ASTDEL: ASTs are delivered only below it.
const astDeliveryIPL = 2

// astArgCount is the number of arguments an AST routine receives
// (astprm, R0, R1, PC, PSL); astFrameSize the bytes NextAST pushes
// (those plus the count).
const (
	astArgCount  = 5
	astFrameSize = (astArgCount + 1) * 4
)

// astExitAddr is where an AST routine returns to: the XFC instruction in
// the SYS$CLRAST P1-vector entry (the entry address plus its 2-byte
// procedure entry mask). xfcP1VectorWord is that XFC as a little-endian
// word: opcode 0xFC, then selector 0x7A (XFC$P1VECTOR).
var astExitAddr = func() uint32 {
	for _, e := range vmsdef.P1VectorTable {
		if e.Name == "SYS$CLRAST" {
			return e.Addr + 2
		}
	}

	panic("rtl: SYS$CLRAST missing from the P1 vector table")
}()

const xfcP1VectorWord = 0x7AFC

// ASTExitStubSize is the length in bytes of the EXE$ASTRET stub
// (ASTExitStub): a shim stub's, so it fits in a stub's slot.
const ASTExitStubSize = ShimStubSize

// ASTExitStub returns EXE$ASTRET's code, the system-space AST exit an
// AST routine's RET lands on (see "How an AST returns" above):
// JMP @#addr (opcode 17, then the absolute mode's specifier 9F and the
// address), addr being the SYS$CLRAST entry's XFC, padded with NOPs to
// ASTExitStubSize. A JMP leaves SP at the AST frame, as the exit wants.
func ASTExitStub() []byte {
	a := astExitAddr

	return []byte{
		0x17, 0x9F, // JMP @#...
		byte(a), byte(a >> 8), byte(a >> 16), byte(a >> 24),
		0x01, 0x01, 0x01, 0x01, 0x01, 0x01, // NOP, never reached
	}
}

// astReturn is where an AST routine returns to: the System's EXE$ASTRET
// when the machine has placed it, else the SYS$CLRAST entry's XFC.
func (env *Environment) astReturn() uint32 {
	if env.ASTExit != nil {
		if a := env.ASTExit(); a != 0 {
			return a
		}
	}

	return astExitAddr
}

// astRequest is one queued AST (a VMS AST control block, ACB).
type astRequest struct {
	routine uint32 // the AST routine's entry mask address (astadr)
	param   uint32 // astprm, passed as its first argument
	mode    uint32 // the access mode it runs in

	// cli marks the command interpreter's AST (see "The command
	// interpreter's AST" above): it runs in user mode, but by a
	// supervisor-mode AST's rules.
	cli bool
}

// rank is a's place in the queue's order: a more privileged mode's AST
// first, and the command interpreter's between supervisor mode's and
// user mode's.
func (a astRequest) rank() uint32 {
	if a.cli {
		return 2*a.mode - 1
	}

	return 2 * a.mode
}

// astState is the process's AST bookkeeping, part of Process.
type astState struct {
	// queue holds the pending ASTs of every mode, oldest first (VMS
	// keeps one queue ordered by mode, PCB$L_ASTQFL; within a mode the
	// order is the same).
	queue []astRequest

	// enabled is each mode's $SETAST switch (PCB$B_ASTEN). All start
	// enabled.
	enabled [4]bool

	// active marks a mode whose AST is running (PCB$B_ASTACT), and
	// frame is where its six-longword frame (see above) starts: the AST
	// exit checks SP is back there before restoring from it.
	active [4]bool
	frame  [4]uint32

	// cliActive and cliFrame are the same for the command interpreter's
	// AST, which may run inside a user-mode AST it interrupted.
	cliActive bool
	cliFrame  uint32
}

// newASTState returns a process's initial AST state: nothing queued or
// running, and ASTs enabled in every mode.
func newASTState() astState {
	return astState{enabled: [4]bool{true, true, true, true}}
}

// queueAST adds an AST for routine, with parameter param, to run in mode.
// It runs at the first instruction boundary where NextAST's conditions
// hold. The services that take an optional astadr call this when their
// event happens, if astadr isn't 0 ("no AST").
func (env *Environment) queueAST(routine, param, mode uint32) {
	p := env.Process
	p.ast.queue = append(p.ast.queue, astRequest{routine: routine, param: param, mode: mode & 3})
}

// QueueCLIAST queues the command interpreter's AST to routine (see "The
// command interpreter's AST" above): how DCL interrupts an image its
// process runs when the terminal's Ctrl/Y is DCL's (the console's
// subprocess CLI, internal/dclshell's subcli.go). As for $FORCEX's AST,
// a process waiting where it can take the AST becomes computable at the
// scheduler's next choice (waits.go), which is asked for at once.
func (env *Environment) QueueCLIAST(routine uint32) {
	p := env.Process
	p.ast.queue = append(p.ast.queue, astRequest{routine: routine, mode: uint32(registers.User), cli: true})

	env.requestReschedule()
}

// CLIASTActive reports whether the command interpreter's AST is running
// in the process: its frame is on the stack, and the image beneath it
// waits for its return.
func (env *Environment) CLIASTActive() bool { return env.Process.ast.cliActive }

// PendingASTs reports how many ASTs are queued, in every mode.
func (env *Environment) PendingASTs() int { return len(env.Process.ast.queue) }

// NextAST is the engine's per-instruction question: can an AST run now?
// (cpu.ASTSource, reached through the console.) See this file's opening
// comment for the conditions. When one can, NextAST pushes its frame on
// the current stack, marks the mode's AST active, removes it from the
// queue, and returns what the engine needs to call it: the routine, its
// argument list (the new SP), and the address it returns to.
//
// Due timers are expired first, whatever the IPL, so a timer's event
// flag or wakeup (and its AST, subtask 16) happens on the tick it's due,
// not only when the program next calls a service.
//
// An error means the AST can't be delivered at all: the P1-vector stub
// it would return through isn't in memory, or its frame can't be
// pushed. It stops the engine; VMS would delete the process.
func (env *Environment) NextAST() (routine, argList, returnPC uint32, ok bool, err error) {
	env.expireTimers()

	p := env.Process
	if len(p.ast.queue) == 0 {
		return 0, 0, 0, false, nil
	}

	mode, i := p.deliverableAST(env.cpu.PSL())
	if i < 0 {
		return 0, 0, 0, false, nil
	}

	if w, err := env.mem.LoadWord(env.cpu, astExitAddr); err != nil || w != xfcP1VectorWord {
		return 0, 0, 0, false, fmt.Errorf("rtl: can't deliver an AST: no SYS$CLRAST stub at %08X to return through (the program needs .P1VECTOR)", astExitAddr)
	}

	a := p.ast.queue[i]

	sp, err := env.enterASTMode(registers.AccessMode(mode), a.param)
	if err != nil {
		return 0, 0, 0, false, err
	}

	p.ast.queue = append(p.ast.queue[:i], p.ast.queue[i+1:]...)

	if a.cli {
		p.ast.cliActive, p.ast.cliFrame = true, sp
	} else {
		p.ast.active[mode], p.ast.frame[mode] = true, sp
	}

	return a.routine, sp, env.astReturn(), true, nil
}

// deliverableAST finds the AST the process would take next if the CPU
// were at psl (see this file's opening comment for the conditions): its
// mode, and its index in the queue, or -1 if none can run. It changes
// nothing, so it can be asked about a process that isn't running.
func (p *Process) deliverableAST(psl registers.PSL) (mode uint32, index int) {
	if psl.IPL() >= astDeliveryIPL || psl.IS() {
		return 0, -1
	}

	// The queue's head, in VMS's order: the most privileged mode with an
	// AST queued, and that mode's oldest. (govax appends every AST to one
	// list; VMS inserts each in mode order, so its head is this one.)
	// The command interpreter's AST is ahead of user mode's (rank).
	head := -1

	for n, a := range p.ast.queue {
		if head < 0 || a.rank() < p.ast.queue[head].rank() {
			head = n
		}
	}

	if head < 0 {
		return 0, -1
	}

	// Only the head is considered, as SCH$ASTDEL takes only the first
	// AST: if it can't run (its mode is less privileged than the CPU's,
	// disabled, or already running one), nothing runs, not even a less
	// privileged AST behind it. A mode with nothing queued holds nothing
	// back, whether its ASTs are enabled or not.
	m := p.ast.queue[head].mode
	if m > uint32(psl.CurMod()) {
		return 0, -1
	}

	// The command interpreter's AST asks only that it isn't running
	// already. User mode's switch and a user-mode AST that runs are the
	// image's, and don't hold it back.
	if p.ast.queue[head].cli {
		if p.ast.cliActive {
			return 0, -1
		}

		return m, head
	}

	if !p.ast.enabled[m] || p.ast.active[m] {
		return 0, -1
	}

	// The image is stopped beneath the command interpreter's AST, its
	// own ASTs with it.
	if m == uint32(registers.User) && p.ast.cliActive {
		return 0, -1
	}

	return m, head
}

// enterASTMode prepares the CPU to run an AST of mode (which is the
// CPU's current mode or a more privileged one), with parameter param: it
// switches into mode if it isn't already there (see "Changing mode"
// above), then pushes the six-longword AST frame (count, astprm, R0, R1,
// PC, PSL; see this file's opening comment) holding the interrupted
// state, and returns the frame's address, the new SP.
//
// If the frame can't be pushed, everything is put back as it was and the
// error is returned.
func (env *Environment) enterASTMode(mode registers.AccessMode, param uint32) (uint32, error) {
	c := env.cpu
	old, oldSP := c.PSL(), c.GPR(registers.SP)
	frame := [6]uint32{astArgCount, param, c.GPR(registers.R0), c.GPR(registers.R1), c.GPR(registers.PC), uint32(old)}

	if mode != old.CurMod() {
		env.switchMode(old.CurMod(), mode)

		psl := c.PSL()
		psl.SetPrvMod(old.CurMod())
		c.SetPSL(psl)
	}

	sp := c.GPR(registers.SP) - astFrameSize

	for i, v := range frame {
		if err := env.mem.StoreLongword(c, sp+uint32(i)*4, v); err != nil {
			stackSP := c.GPR(registers.SP)

			if mode != old.CurMod() {
				env.switchMode(mode, old.CurMod())
			}

			c.SetPSL(old)
			c.SetGPR(registers.SP, oldSP)

			return 0, fmt.Errorf("rtl: can't deliver an AST: its frame can't be pushed at SP=%08X: %w", stackSP, err)
		}
	}

	c.SetGPR(registers.SP, sp)

	return sp, nil
}

// switchMode moves the CPU from access mode from to access mode to, the
// way the VAX does when it changes mode: SP is saved in from's
// stack-pointer register and loaded from to's (KSP, ESP, SSP, and USP are
// processor registers 0-3, numbered like the modes), and PSL<CUR_MOD>
// changes. The memory system's cached access checks are discarded, since
// they were for the old mode. Nothing else in the PSL changes.
func (env *Environment) switchMode(from, to registers.AccessMode) {
	c := env.cpu

	c.SetPR(registers.PrivReg(from), c.GPR(registers.SP))
	c.SetGPR(registers.SP, c.PR(registers.PrivReg(to)))

	psl := c.PSL()
	psl.SetCurMod(to)
	c.SetPSL(psl)

	env.mem.InvalidateProtection()
}

// serviceSysClrast is SYS$CLRAST, the AST exit. An AST routine's RET
// returns here (see "How an AST returns" above) with SP at the AST
// frame NextAST pushed. It restores R1, PC, and PSL from the frame,
// removes the frame, ends the mode's active AST, and returns the saved R0
// — which the XFC handler then puts in R0, the last register restored.
//
// It is registered with RegisterNoArgs: it isn't reached by CALLS, so AP
// is still the interrupted program's, not an argument list.
//
// Reached any other way (a program calling SYS$CLRAST, or an AST routine
// that left its stack unbalanced), SP isn't at the active AST's frame;
// then nothing is restored and it returns SS$_NORMAL.
//
// When the saved PSL's mode is less privileged than the AST's — the AST
// interrupted an outer mode — the CPU switches back to it, stacks and all
// (see "Changing mode" above).
//
// The saved PSL is the program's to write: the frame is on the AST's own
// stack, where the AST routine, or a program that stores through a stray
// pointer, may put anything. A PSL from the stack must never be able to
// raise the program's privilege. VMS goes back with an REI, which
// refuses a PSL that the mode may not have (a mode more privileged than
// the AST's, the interrupt stack, an interrupt priority level above 0
// outside kernel mode, a must-be-zero bit, a previous mode more
// privileged than the current one): a reserved operand fault, the
// program's own condition. So does govax (cpu.REIAllows). A PSL taken as
// it came would let a user's program raise its interrupt priority level
// to 31, shutting out its own ASTs, and then stop the system at its next
// turn, when the scheduler's LDPCTX found a PSL that it may not load.
// The AST is over either way, and the frame's PC and PSL are left on the
// stack, as a refused REI leaves them. (Where VMS's fault is reported,
// and what it leaves, is unconfirmed.)
func serviceSysClrast(env *Environment, _ []uint32) (uint32, error) {
	c := env.cpu
	p := env.Process
	cur := c.PSL()
	mode := uint32(cur.CurMod())
	sp := c.GPR(registers.SP)

	// Which AST ends: the command interpreter's, when SP is at its
	// frame, else the mode's own. (The interpreter's is the inner one
	// when both run, so its frame is the one SP comes back to first.)
	active := &p.ast.active[mode]

	switch {
	case mode == uint32(registers.User) && p.ast.cliActive && sp == p.ast.cliFrame:
		active = &p.ast.cliActive
	case !*active || sp != p.ast.frame[mode]:
		return ssNormal, nil
	}

	var frame [6]uint32

	for i := range frame {
		v, err := env.mem.LoadLongword(c, sp+uint32(i)*4)
		if err != nil {
			return ssNormal, nil
		}

		frame[i] = v
	}

	if frame[0] != astArgCount {
		return ssNormal, nil
	}

	psl := registers.PSL(frame[5])

	if !cpu.REIAllows(cur, psl) {
		*active = false

		c.SetGPR(registers.R0, frame[2])
		c.SetGPR(registers.R1, frame[3])
		c.SetGPR(registers.SP, sp+astFrameSize-8)

		return 0, &cpu.Fault{Code: cpu.ExcReservedOp}
	}

	// REI's rules have refused a mode more privileged than the AST's and
	// an interrupt stack the CPU isn't on; the two lines that follow
	// would hold all the same if the rules changed.
	back := max(psl.CurMod(), cur.CurMod())

	c.SetGPR(registers.R1, frame[3])
	c.SetGPR(registers.PC, frame[4])
	c.SetGPR(registers.SP, sp+astFrameSize)

	if back != cur.CurMod() {
		env.switchMode(cur.CurMod(), back)
	}

	psl.SetCurMod(back)
	psl.SetIS(cur.IS())
	c.SetPSL(psl)

	*active = false

	return frame[2], nil
}

// serviceSysDclast is SYS$DCLAST:
//
//	SYS$DCLAST astadr ,[astprm] ,[acmode]
//
// It queues an AST for routine astadr with parameter astprm, in acmode
// maximized with the caller's mode — so a program can queue an AST for
// its own mode or a less privileged one. It always succeeds: as the
// manual says, astadr isn't checked, and a bad one faults when the AST
// is delivered. An AST for the caller's own mode is typically delivered
// right after the call returns, before the next instruction.
//
// Not implemented: the ASTLM quota (SS$_EXQUOTA); SS$_INSFMEM can't
// happen.
func serviceSysDclast(env *Environment, argv []uint32) (uint32, error) {
	astadr, astprm := optArg(argv, 0), optArg(argv, 1)
	mode := max(optArg(argv, 2)&3, uint32(env.cpu.PSL().CurMod()))

	env.queueAST(astadr, astprm, mode)

	return ssNormal, nil
}

// serviceSysSetast is SYS$SETAST:
//
//	SYS$SETAST enbflg
//
// It enables (enbflg's low byte nonzero) or disables AST delivery for the
// caller's access mode, returning SS$_WASSET if they were enabled before
// and SS$_WASCLR if not. Queued ASTs stay queued while disabled, and are
// delivered once ASTs are enabled again. Disabling ASTs is how a program
// protects a critical section — code that shares data with its AST
// routines — from being interrupted.
func serviceSysSetast(env *Environment, argv []uint32) (uint32, error) {
	mode := env.cpu.PSL().CurMod()
	p := env.Process

	was := p.ast.enabled[mode]
	p.ast.enabled[mode] = byte(optArg(argv, 0)) != 0

	if was {
		return ssWasSet, nil
	}

	return ssWasClr, nil
}

// flushUserASTs is image rundown's AST step: user-mode ASTs belong to
// the image that exits, so any still queued are discarded, and user
// mode starts the next image with ASTs enabled and none running.
func (env *Environment) flushUserASTs() {
	p := env.Process
	remaining := p.ast.queue[:0]

	for _, a := range p.ast.queue {
		if a.mode != uint32(registers.User) {
			remaining = append(remaining, a)
		}
	}

	p.ast.queue = remaining
	p.ast.enabled[registers.User] = true
	p.ast.active[registers.User] = false
	p.ast.cliActive = false
}

func registerASTServices(t *ServiceTable) {
	t.Register("SYS$DCLAST", serviceSysDclast)
	t.Register("SYS$SETAST", serviceSysSetast)
	t.RegisterNoArgs("SYS$CLRAST", serviceSysClrast)
}
