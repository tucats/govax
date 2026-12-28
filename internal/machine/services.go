package machine

import (
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/cpu"
)

// This file makes Machine implement cpu.SystemServices (internal/cpu/
// services.go), the hook Engine's XFC opcode handler delegates to. SYS$/
// LIB$ dispatch, ASTs, and exceptions are the running process's, through
// the embedded corevms.EngineHooks; the console I/O and command selectors
// are here, reaching the terminal and the console's command line through
// the machine's Hooks.
//
// See the comment on Console.Dispatcher (internal/console/console.go) for why
// XFC$CONSOLE_CMD can report "unavailable" even on a fully initialized
// Console.

var (
	_ cpu.SystemServices       = (*Machine)(nil)
	_ cpu.ASTSource            = (*Machine)(nil)
	_ cpu.ExceptionDispatcher  = (*Machine)(nil)
	_ cpu.ChangeModeDispatcher = (*Machine)(nil)
	_ cpu.AttentionHandler     = (*Machine)(nil)
	_ cpu.ConsoleGuard         = (*Machine)(nil)
	_ cpu.ImageEnder           = (*Machine)(nil)
)

// ImageOnFrame makes Machine a cpu.ImageEnder: a program that the
// console called on a frame of its own (CALL, and RUN from kernel mode)
// ends by returning from that frame. That is process 1's alone. An image
// that was started in user mode with no such frame
// (cpu.Engine.StartImage) ends where it is, and nothing of its stack is
// read: every other process's image, started by its command interpreter
// or by the process's startup, and process 1's when RUN started it from
// any mode but kernel (startsInUserMode).
//
// Nor is an image on a frame while a routine that was called with the
// image stopped is running (imagecall.go): the nearest frame of the
// console's is then that routine's, and an exit isn't its return.
func (m *Machine) ImageOnFrame() bool {
	return m.RunningProcess() == m.processOne && !m.imageInUserMode && !m.InImageCall()
}

// EndImageWithoutFrame is cpu.ImageEnder's: an image that exits with no
// frame to return from ends all the same, as VMS ends one ($EXIT doesn't
// look at the user stack).
//
// In any process but process 1 that is always so. Whoever steps the
// machine sees the image's end (StepMachine) and either hands the
// process back to its command interpreter, which goes back to its own
// mode, stack, and command loop (dclshell's endCLIImage), or deletes the
// process, whose registers then matter to no one.
//
// In process 1 it is so for an image RUN started (imageActive): the
// console gets back its mode and its stack pointer, as for an image
// that stopped and never exited (restoreConsole). Any other program
// there, one START ran with no image's frame beneath it, has nothing to
// return to, and the machine halts as it always has.
func (m *Machine) EndImageWithoutFrame() bool {
	if m.RunningProcess() != m.processOne {
		return true
	}

	if !m.imageActive {
		return false
	}

	// A routine that was called while the image was stopped, and that
	// called $EXIT itself, has ended the image: its return isn't owed.
	m.forgetImageCalls()
	m.restoreConsole()

	return true
}

// ConsoleClosed makes Machine a cpu.ConsoleGuard: a multiuser system's
// console is the operator's, so XFC's console selectors are refused to
// its processes' outer modes, and its command line to every mode
// (docs/SECURITY.md, audit 1). A system is a multiuser one once process
// 1 has become its job controller.
func (m *Machine) ConsoleClosed() bool {
	return m.processOne != nil && m.processOne.IsJobController()
}

// ConsoleWriteByte is XFC$CONSOLE_WRITE.
func (m *Machine) ConsoleWriteByte(b byte) {
	if out := m.Hooks.Output(); out != nil {
		_, _ = out.Write([]byte{b})
	}
}

// ConsoleWrite is XFC$CONSOLE_PUT: writes a whole string to the output, in one
// Write, so a line of microkernel output reaches the terminal at once
// instead of a character at a time. Does nothing if no output is configured.
func (m *Machine) ConsoleWrite(p []byte) {
	if out := m.Hooks.Output(); out != nil {
		_, _ = out.Write(p)
	}
}

// ConsoleReadByte is XFC$CONSOLE_READ. Reads one byte from the terminal's
// input (Hooks.Input), or reports 0 if no input source is configured or
// it's exhausted, as getchar() at its end returns a value its caller
// doesn't check. A console on a driven terminal (cmd/govax at a terminal)
// has no such input, its keys going to the terminal driver: there it
// reads nothing, and the microkernel's console read with it
// (docs/planning/PHASE-152 - one footing.md).
func (m *Machine) ConsoleReadByte() byte {
	var buf [1]byte

	in := m.Hooks.Input()
	if in == nil {
		return 0
	}

	// Waiting for a key is no process's CPU time.
	defer m.Engine.PauseBusy()()

	if _, err := in.Read(buf[:]); err != nil {
		return 0
	}

	return buf[0]
}

// ConsoleCommand is XFC$CONSOLE_CMD: has the console run cmd as a
// command line (Hooks.ConsoleCommand). Returns 0 on success, 1 on any
// error, or when there's no console to run it.
//
// The command is Go's work, not the image's instructions, so the
// busy-time meter is paused over it and the image's process isn't
// charged for it (docs/planning/PHASE-140 - process accounting.md,
// decision 4). An image the command runs is a run of its own, which
// the meter counts (cpu.Engine.PauseBusy).
func (m *Machine) ConsoleCommand(cmdLine string) uint32 {
	if m.Hooks.ConsoleCommand == nil {
		return 1
	}

	defer m.Engine.PauseBusy()()

	return m.Hooks.ConsoleCommand(cmdLine)
}

// RequestQuit is XFC$QUIT_EMULATION's "stop the console entirely" half
// (see cpu.SystemServices' own doc comment): the same effect as QUIT,
// reached here from a running VAX program instead of a typed command
// (Hooks.RequestQuit).
func (m *Machine) RequestQuit() {
	if m.Hooks.RequestQuit != nil {
		m.Hooks.RequestQuit()
	}
}

// HandleAttention makes Machine a cpu.AttentionHandler: an attention key
// typed while the machine runs goes to Hooks.HandleAttention. The
// engine's key is the console's (cmd/govax reads the console), so it's
// offered as typed at the console's Terminal.
func (m *Machine) HandleAttention(key byte) bool {
	var t *corevms.Terminal
	if m.processOne != nil {
		t = m.processOne.System.ConsoleTerminal()
	}

	return m.Hooks.HandleAttention(t, key)
}
