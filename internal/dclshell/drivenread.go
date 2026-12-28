package dclshell

import (
	"errors"
	"sync/atomic"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/cpu"
)

// Process 1's reads of a driven console terminal (docs/planning/PHASE-152 -
// one footing.md).
//
// In single-user govax the console's terminal is driven, as a multiuser
// system's terminals are: govax is its terminal driver, editing and
// echoing each line with internal/ttline (corevms's driven.go). Every
// read of it goes through the driver: a program's, a subprocess's DCL's,
// and process 1's own, at the $, DBG>, and ASM> prompts and for INQUIRE,
// READ SYS$COMMAND, and SET PASSWORD.
//
// A process's read of its terminal waits in the scheduler until its line
// is typed, its shim called again then. Process 1's DCL runs no
// instructions of its own, so it waits for its read itself (readDriven),
// as its WAIT waits for the time: it lends the CPU to the other processes
// until the line is there, and when none of them wants it, it waits in
// the host for the System's wake-up, which a key raises. Each time round
// it lets the System look at its terminals (PollEvents), which offers the
// keys the driver noted: the echo of a Ctrl/C or Ctrl/Y, and the read
// started again.
//
// The console's Ctrl/C and Ctrl/Y go to the engine the moment they are
// typed (consoleKeyRoute), as they always have in single-user govax, so a
// running image and DCL's own commands see them at once and the machine
// offers them (HandleAttention). At a prompt there is nothing for them to
// stop: the driver echoes Interrupt and starts the line again, and the key
// goes no further, as at a session's prompt.

// drivenConsole is process 1's part in reading a driven console: whether
// its DCL waits at a prompt, for consoleKeyRoute on the line's goroutine.
type drivenConsole struct {
	atPrompt atomic.Bool
}

// SetForceExit gives the function called, on the console line's
// goroutine, for a second Ctrl/Y typed while the first still waits to be
// taken: govax is stuck in its own code, and the front end ends it
// (cmd/govax). Single-user govax's alone (the phase doc's question 6).
func (c *Interpreter) SetForceExit(exit func()) { c.forceExit = exit }

// consoleDriven reports whether process 1's terminal is driven.
func (c *Interpreter) consoleDriven() bool {
	if c.RTL == nil {
		return false
	}

	t := c.RTL.Terminal()

	return t != nil && t.Driven()
}

// consoleKeyRoute is the driven console terminal's InterruptRoute in
// single-user govax (this file's opening comment). It runs on the line's
// goroutine, under the driver's lock: it reads only atomics, and gives
// the key to the engine, whose AttentionKey is safe from any goroutine.
func (c *Interpreter) consoleKeyRoute(key byte) bool {
	// SET NOCONTROL=Y: the key is ignored, unechoed (noteControlKeys
	// keeps the copy this goroutine may read).
	if key == corevms.AttentionCtrlY && c.terminalNoY.Load() {
		return false
	}

	// At a prompt, its read armed, the driver's part is all: the echo,
	// and the line started again. A key typed once the line has ended
	// is the command's, which hasn't started yet: the engine keeps it.
	if c.driven.atPrompt.Load() && c.RTL != nil && c.RTL.Terminal() != nil && c.RTL.Terminal().KeyAtRead() {
		return true
	}

	e := c.machine.Engine
	if e == nil {
		return true
	}

	// A second Ctrl/Y while the first waits to be taken: govax is stuck
	// in its own code.
	if key == corevms.AttentionCtrlY && e.PendingAttention() == cpu.AttentionCtrlY && c.forceExit != nil {
		c.forceExit()
	}

	// Held, so that a Ctrl/C typed after the command's Return and before
	// its image begins stops the image as it begins, in place of being
	// forgotten there as a Ctrl/C typed while nothing ran is.
	e.HoldAttentionKey(key)

	return true
}

// ReadPrompt reads a line at one of process 1's prompts on its driven
// terminal: DCL's ($ and its continuation), the debugger's, the
// interactive assembler's, or a question of the front end's. recall is
// the prompt's recall buffer, oldest first, and initial the line's
// starting text (a command RECALL put back). kind says how the prompt
// is written (corevms.TerminalReadOptions): PromptCommand for DCL's,
// PromptPlain for the debugger's, PromptLine for any other. ok is false
// at Ctrl/Z, and when the terminal has hung up (TerminalHungUp tells
// which).
func (c *Interpreter) ReadPrompt(prompt string, recall []string, initial string, kind PromptKind) (line string, ok bool) {
	c.driven.atPrompt.Store(true)
	defer c.driven.atPrompt.Store(false)

	opts := corevms.TerminalReadOptions{
		Recall: recall, Initial: initial,
		Command: kind == PromptCommand, PlainPrompt: kind == PromptPlain,
	}

	line, ok, _ = c.readDriven(prompt, opts, true)

	return line, ok
}

// PromptKind is how ReadPrompt's prompt is written on a driven terminal.
type PromptKind int

const (
	// PromptLine is a line read's prompt, after a carriage return: the
	// interactive assembler's, a question of the front end's.
	PromptLine PromptKind = iota

	// PromptCommand is DCL's, with a NUL before it as VMS's DCL writes it.
	PromptCommand

	// PromptPlain is written as it is: the debugger's.
	PromptPlain
)

// TerminalHungUp reports whether process 1's terminal has hung up: the
// end of the host's input.
func (c *Interpreter) TerminalHungUp() bool {
	if c.RTL == nil {
		return true
	}

	t := c.RTL.Terminal()

	return t == nil || t.HungUp()
}

// readDriven reads a line from process 1's driven terminal, with opts,
// waiting for it as this file's opening comment says. At a prompt
// (prompt true) only the line, its end of file, or a hang-up ends the
// wait. Otherwise (INQUIRE, READ SYS$COMMAND) a Ctrl/C or Ctrl/Y ends it
// too, the read dropped and interrupted true, for DCL to act on the key.
func (c *Interpreter) readDriven(text string, opts corevms.TerminalReadOptions, prompt bool) (line string, ok, interrupted bool) {
	return c.readDrivenUntil(text, opts, prompt, nil)
}

// readDrivenUntil is readDriven, whose wait also ends, the read dropped
// and interrupted true, when stop (if not nil) reports true: a Ctrl/C a
// command takes (commandio.go).
func (c *Interpreter) readDrivenUntil(text string, opts corevms.TerminalReadOptions, prompt bool, stop func() bool) (line string, ok, interrupted bool) {
	return c.readDrivenWith(func() (string, bool, error) {
		return c.RTL.ReadCommandLineWith(text, maxTerminalLine, opts)
	}, prompt, stop)
}

// readDrivenWith is readDrivenUntil with read for the read it makes: a
// line read, or a key read (commandio.go's readConsoleCommandKey), which
// returns corevms.ErrWait while it must wait.
func (c *Interpreter) readDrivenWith(read func() (string, bool, error), prompt bool, stop func() bool) (line string, ok, interrupted bool) {
	env := c.RTL
	armed := false

	// A read of process 1's already in the terminal's queue isn't this
	// one's, which is begun below: it is an image's (LIB$GET_INPUT, RMS's
	// $GET), left there when a Ctrl/Y or Ctrl/C stopped the image as it
	// waited. Left, this read would take its place, the image's prompt
	// and all. CONTINUE's image begins its read again.
	env.TerminalDone()

	for {
		line, ok, err := read()
		if err == nil {
			return line, ok, false
		}

		if !errors.Is(err, corevms.ErrWait) {
			return "", false, false
		}

		env.ClearPendingWait()

		// A key left from the last command, or typed before the prompt's
		// read was armed, isn't the next command's (consoleKeyRoute
		// keeps those typed at the read from the engine).
		if prompt && !armed {
			armed = true

			if e := c.machine.Engine; e != nil {
				e.ForgetAttention()
			}
		}

		if !c.awaitDriven(prompt, stop) {
			env.TerminalDone()

			return "", false, true
		}
	}
}

// awaitDriven waits until process 1's read of its driven terminal can be
// read (corevms's TerminalReadReady), the other processes running
// meanwhile. Away from a prompt it returns false when an interrupt key
// is waiting for the machine instead, or when stop (if not nil) reports
// true.
func (c *Interpreter) awaitDriven(prompt bool, stop func() bool) bool {
	env := c.RTL
	sys := env.System

	interrupted := func() bool { return !prompt && c.attentionPending() || stop != nil && stop() }

	for {
		// The System looks at its terminals: a key noted is echoed, and
		// a line read whose turn has come is armed.
		sys.PollEvents()

		if env.TerminalReadReady() {
			return true
		}

		if interrupted() || !c.Running() {
			return false
		}

		if c.canLend() {
			ran, stopped := c.lendCPU(func() bool { return env.TerminalReadReady() || interrupted() }, 0)
			if ran && !stopped {
				continue
			}
		}

		// Nothing else runs: the host waits for the System's wake-up
		// (a key, a line's hang-up), or a while, for the job controller
		// and a timer.
		if e := c.machine.Engine; e != nil {
			c.RTL.HostIdle(e, sys.IdleWait)
		} else {
			sys.IdleWait()
		}

		c.pollHostJobs()
	}
}
