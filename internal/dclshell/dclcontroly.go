package dclshell

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/cpu"
	"github.com/tucats/govax/internal/dcl"
	"github.com/tucats/govax/internal/machine"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// STOP and Ctrl/Y in command procedures (docs/planning/PHASE-50 - DCL command
// procedures.md, subtask 18), by the OpenVMS User's Manual's rules (13.7,
// 13.8.1, 13.11 to 13.13) and the DCL Dictionary's (STOP, CONTINUE, EXIT,
// SET CONTROL).
//
// STOP in a command procedure ends every procedure: "all command levels
// are unstacked and control returns to command level 0". Each level's
// loop (runLevel) sees Console.stopping after its line and ends, and so
// does each level outside it, without taking its ON action.
//
// Ctrl/Y, typed while a procedure runs, is DCL's (unless the image
// running has a Ctrl/Y AST, or SET NOCONTROL=Y is in effect). What it
// does depends on the innermost level:
//
//   - With an ON CONTROL_Y command, the image running, if any, is forced
//     to exit, and the command runs at that level, as ON's other commands
//     do; it stays in effect (13.12).
//   - Without one, a procedure nested inside another exits to the level
//     above, which goes on (13.8.1's table, Figure 13-3).
//   - Without one, at command level 1, the procedure is interrupted, and
//     DCL reads commands from the terminal at the Ctrl/Y level
//     (controlYLevel). CONTINUE resumes the procedure, and the image if
//     one was interrupted; EXIT and STOP end the procedure; a command
//     that runs an image (or a procedure) ends it too, and then runs at
//     level 0 (13.11.1).
//
// A command DCL performs itself completes before the Ctrl/Y is acted on;
// an image is interrupted where it is (HandleAttention, on the engine's
// Step loop). Ctrl/C, with no Ctrl/C AST to take it, acts as Ctrl/Y in a
// procedure (CONTINUE resumes what "was interrupted by pressing Ctrl/Y or
// Ctrl/C"). At the terminal, outside a procedure, the keys keep govax's
// meanings (cmd/govax/attention.go): Ctrl/C interrupts, Ctrl/Y ends
// govax.
//
// The keys go to the process the terminal is attached to (Phase 51,
// subtask 3): process 1, the subprocess a SPAWN without /NOWAIT gave it
// to, or the process an ATTACH gave it to (corevms's Attached and
// attach.go; the DCL Dictionary, SPAWN and ATTACH). A subprocess's DCL follows the same rules in
// its procedures. An image it runs is interrupted by an AST of DCL's
// (subcli.go's "Ctrl/Y"), with the image paused while DCL acts:
// CONTINUE at the Ctrl/Y level lets it go on. Outside a procedure, a
// subprocess's or a session's Ctrl/Y or Ctrl/C interrupts the image it
// runs, and its DCL reads the Ctrl/Y level at command level 0, as VMS's
// DCL prompts with the image paused (and as for LIB$PAUSE, dclpause.go):
// CONTINUE lets the image go on; EXIT lets it exit, its exit handlers
// called with SS$_CLIFRCEXT, and a command that runs an image does that
// first; STOP ends it with none called; DEBUG brings it under the
// process's debugger (dbgprocess.go). It doesn't end govax. Process 1's
// keys at the console, outside a procedure, keep govax's meanings.

// errLeaveControlY is what a command typed at the Ctrl/Y level returns
// instead of running when it would run an image or a command procedure:
// the interrupted procedure ends first, and the command runs at level 0
// (controlYLevel).
var errLeaveControlY = errors.New("command ends the interrupted procedure")

// controlYPrompt is the Ctrl/Y level while DCL reads it: resume is set
// by CONTINUE, and end by EXIT or STOP at command level 0, where only
// LIB$PAUSE reads it (dclpause.go). pause is set for LIB$PAUSE's.
type controlYPrompt struct {
	resume, end, pause bool

	// image is set when the Ctrl/Y interrupted an image, which the level
	// holds stopped in the middle of its run.
	image bool

	// stop is set when STOP ended the level: the image that the Ctrl/Y
	// interrupted ends with none of its exit handlers called. Any other
	// way out of the level but CONTINUE (EXIT, a command that runs an
	// image) lets the image exit, its handlers called (the DCL
	// Dictionary, EXIT and STOP).
	stop bool

	// attention is set for process 1's Ctrl/Y at command level 0, whose
	// image DEBUG may take (interruptProcessOne).
	attention bool

	// depth is the number of command levels when the Ctrl/Y level began:
	// a command at that depth was typed at the terminal.
	depth int
}

// controlKeys are a process's SET [NO]CONTROL settings (Shell.control):
// noY is set while Ctrl/Y is disabled, t while Ctrl/T is enabled. A
// spawned subprocess's DCL starts with its parent's settings (VMS V7.1,
// testdata/lib57; cliHost.InheritSymbols), but not its ON CONTROL_Y; a
// LOGINOUT process's starts with Ctrl/Y on and Ctrl/T off.
type controlKeys struct {
	noY bool
	t   bool
}

// setControl enables (on) or disables the keys SET [NO]CONTROL names: T
// for Ctrl/T and Y for Ctrl/Y. Disabling Ctrl/Y also cancels the current
// command level's ON CONTROL_Y (the User's Manual, 13.13.1).
func (s *Shell) setControl(t, y, on bool) {
	if t {
		s.control.t = on
	}

	if y {
		s.control.noY = !on

		if level := s.currentLevel(); level != nil && !on {
			level.on.controlY = ""
		}
	}
}

// ControlYEnabled reports whether Ctrl/Y does anything: false after SET
// NOCONTROL=Y in the DCL of the process the terminal is attached to,
// when the key is echoed and ignored (the DCL Dictionary, SET CONTROL).
// Safe to call from any goroutine; cmd/govax asks it for each Ctrl/Y
// typed. It reads the copy noteControlKeys keeps.
func (c *Interpreter) ControlYEnabled() bool { return !c.terminalNoY.Load() }

// terminalShell is the DCL of the process the terminal is attached to:
// a subprocess's (attachedCLI), or process 1's.
func (c *Interpreter) terminalShell() *Shell {
	if cli := c.attachedCLI(); cli != nil {
		return cli.shell
	}

	return c.home
}

// terminalControlY reports whether Ctrl/Y is enabled in the DCL of the
// process the terminal is attached to, as ControlYEnabled does, but
// from the processes themselves: for the engine's goroutine.
func (c *Interpreter) terminalControlY() bool { return !c.terminalShell().control.noY }

// noteControlKeys updates ControlYEnabled's copy of the attached
// process's Ctrl/Y setting. It is called wherever that may change: a
// setting changed (SET CONTROL, LIB$DISABLE_CTRL and LIB$ENABLE_CTRL), a
// subprocess's DCL starting (it may be attached by a waiting SPAWN), and
// a process deleted (the terminal returns to the one that spawned it),
// and an ATTACH (shellCLI's Attach).
func (c *Interpreter) noteControlKeys() {
	c.terminalNoY.Store(!c.terminalControlY())
}

// isAttentionKey reports whether key is Ctrl/C or Ctrl/Y.
func isAttentionKey(key byte) bool {
	return key == cpu.AttentionCtrlY || key == cpu.AttentionCtrlC
}

// dclTakesAttention reports whether an attention key, which no AST took,
// is the DCL running now's to act on (dclTakesControlY).
func (c *Interpreter) dclTakesAttention(key byte) bool {
	return isAttentionKey(key) && c.dclTakesControlY()
}

// dclTakesControlY reports whether a Ctrl/Y is the DCL running now's to
// act on: the terminal is attached to its process, a DCL command
// procedure is running (not a debugger command procedure, or a debugger
// session), Ctrl/Y is enabled, and DCL isn't already reading the Ctrl/Y
// level or ending every level.
func (c *Interpreter) dclTakesControlY() bool {
	level := c.currentLevel()

	return level != nil && !level.source.plain && c.terminalCLI() == c.subCLI &&
		!c.machine.InDebugger() && !c.control.noY && c.controlYLevelActive == nil && !c.stopping
}

// terminalCLI is the CLI of the process the terminal of the DCL running
// now is attached to: for a session's DCL, or a subprocess of a
// session's, its own terminal's (attachedCLIAt); otherwise the console's
// (attachedCLI). Nil for process 1.
func (c *Interpreter) terminalCLI() *subprocessCLI {
	if cli := c.subCLI; cli != nil {
		if t := cli.env.Terminal(); t != nil && !c.isConsoleTerminal(t) {
			return c.attachedCLIAt(t)
		}
	}

	return c.attachedCLI()
}

// isConsoleTerminal reports whether t is the console's terminal, which
// process 1's DCL reads. A multiuser system's console is not: process 1,
// its job controller, has given it up, and the console's session is a
// session like any other.
func (c *Interpreter) isConsoleTerminal(t *corevms.Terminal) bool {
	one := c.machine.ProcessOne()
	if one == nil {
		return true
	}

	if one.IsJobController() {
		return false
	}

	return t == one.System.ConsoleTerminal() || t == one.Terminal()
}

// attachedCLIAt is the CLI of the process t, a session's terminal, is
// attached to (corevms's Terminal.Attached): its master's, or the
// subprocess's a SPAWN or ATTACH gave it to. Nil when it is attached to
// no process with a CLI.
func (c *Interpreter) attachedCLIAt(t *corevms.Terminal) *subprocessCLI {
	one := c.machine.ProcessOne()
	if one == nil || t == nil {
		return nil
	}

	env := t.Attached(one.System)
	if env == nil || env == one {
		return nil
	}

	return c.clis[env]
}

// attachedCLI is the CLI of the subprocess the terminal is attached to,
// or nil when that is process 1 (corevms's Attached).
func (c *Interpreter) attachedCLI() *subprocessCLI {
	one := c.machine.ProcessOne()
	if one == nil {
		return nil
	}

	if env := one.Attached(); env != one {
		return c.clis[env]
	}

	return nil
}

// HandleAttention is the machine's Hooks.HandleAttention: an attention
// key typed at the terminal t. One typed at the console while a program
// runs is offered first to the Ctrl/C and Ctrl/Y ASTs enabled on
// channels to the console, the running process's first
// (docs/planning/PHASE-26 - more system services.md, subtask 27). One typed at
// a session's terminal goes to its ASTs, then to the DCL of the process the
// terminal is attached to (sessionAttention).
// Otherwise, with SET NOCONTROL=Y in effect, the key is ignored; in a
// command procedure, it is DCL's Ctrl/Y: with no ON CONTROL_Y at any
// level, the Ctrl/Y level is read now, with the image paused, and
// CONTINUE lets it go on; anything else stops the image, and the
// procedure's loop takes the action when the command has returned
// (takeControlY).
func (c *Interpreter) HandleAttention(t *corevms.Terminal, key byte) bool {
	if c.machine.AttentionASTs(t, key) {
		return true
	}

	c.abortSharedInput(t, key)

	if t != nil && !c.isConsoleTerminal(t) {
		return c.sessionAttention(t, key)
	}

	if !c.terminalControlY() {
		c.forgetAttention()

		return true
	}

	if cli := c.attachedCLI(); cli != nil && isAttentionKey(key) {
		return c.subprocessAttention(cli)
	}

	if key == cpu.AttentionCtrlY && c.interruptsProcessOne() {
		return c.interruptProcessOne()
	}

	// A Ctrl/C while process 1's debugger runs its image (GO, STEP,
	// CALL) is the debugger's own, as in a session (sessionAttention):
	// the terminal echoes a new line, not Interrupt, and the run stops
	// with no message, the prompt next (VMS V7.1, testdata/dcl211's D01).
	if key == cpu.AttentionCtrlC && t != nil && c.machine.DebuggingImage() {
		t.InterruptQuietly()
	}

	if !c.dclTakesAttention(key) {
		return false
	}

	c.forgetAttention()

	if c.controlYHandler() == nil {
		// The level is read with the image stopped in the middle of its
		// run, so what ends the image is decided here, not by the level
		// (readControlY's runDown).
		prompt := &controlYPrompt{image: true, depth: len(c.levels)}

		c.interruptingImage = true
		resumed := c.readControlY(prompt, c.currentLevel())
		c.interruptingImage = false

		if resumed {
			return true
		}

		c.controlYTaken = true

		// STOP ends the image with none of its exit handlers called. It
		// stops (ErrAttention) and is run down here.
		if prompt.stop || !c.exitInterruptedImage() {
			c.RunDownAbandonedImage()

			return false
		}

		return true
	}

	// The procedure acts when RUN returns. The image exits first, its
	// exit handlers called. One that can't be made to exit stops
	// (ErrAttention), and the procedure's action runs it down.
	c.controlYTaken = true

	return c.exitInterruptedImage()
}

// exitInterruptedImage makes process 1's image, which a Ctrl/Y
// interrupted in the middle of its run, exit with SS$_CLIFRCEXT, its
// exit handlers called, and reports whether the image now goes on to
// that exit (machine.Machine's ForceImageExit). The status that such an
// exit leaves isn't the command's (forcedExit).
func (c *Interpreter) exitInterruptedImage() bool {
	if c.inSubprocess() || !c.machine.ForceImageExit(ssCLIForcedExit) {
		return false
	}

	c.home.forcedExit = true

	return true
}

// abortSharedInput is an interrupt key typed at t, which no AST took,
// aborting the subprocesses spawned /NOWAIT that read t as their input
// (corevms's AbortSharedInput): each command interpreter reading the
// terminal is interrupted, as the DCL Dictionary's SPAWN says, unless
// SET NOCONTROL=Y in the DCL of the process t is attached to makes the
// key nothing. For process 1's console, t is the console's terminal.
func (c *Interpreter) abortSharedInput(t *corevms.Terminal, key byte) {
	if c.RTL == nil || !isAttentionKey(key) {
		return
	}

	if t == nil {
		t = c.RTL.System.ConsoleTerminal()
	}

	if t == nil {
		return
	}

	if cli := c.attachedCLIAt(t); cli != nil && !c.isConsoleTerminal(t) {
		if cli.shell.control.noY {
			return
		}
	} else if !c.terminalControlY() {
		return
	}

	c.RTL.System.AbortSharedInput(t)
}

// sessionAttention is HandleAttention for key typed at t, a session's
// terminal (docs/planning/PHASE-144 - interactive processes.md, Decision
// 7), that no AST took: the DCL of the process t is attached to takes it,
// as a subprocess's takes the console's (subprocessAttention), unless
// that DCL has Ctrl/Y disabled, when the key is ignored. One no DCL can
// take (a process attached that runs no CLI) is left pending on t.
func (c *Interpreter) sessionAttention(t *corevms.Terminal, key byte) bool {
	cli := c.attachedCLIAt(t)
	if cli == nil || !isAttentionKey(key) {
		return false
	}

	if cli.shell.control.noY {
		t.IgnoreInterrupt()

		return true
	}

	switch {
	case cli.sysDebugging:
		// SYSDEBUG's GO, STEP, or CALL is running the machine: the key
		// stops it, as the console's Ctrl/C stops a run.
		c.machine.Engine.Attention()

	case cli.debugging:
		// A Ctrl/C during GO is the debugger's own: the terminal echoes a
		// new line, not Interrupt, and the prompt comes back (VMS V7.1,
		// testdata/mu151's D02).
		if key == corevms.AttentionCtrlC && cli.debugState == debugStep {
			t.InterruptQuietly()
		}

		cli.debuggerAttention()

	case cli.loginRead:
		// The login's read of a password ends, dropped now so that the
		// driver doesn't prompt for it again; the driver ends the row,
		// and the login says *INTERRUPT* (readLoginSecret).
		cli.env.TerminalDone()
		t.InterruptQuietly()

		cli.interrupted = true

	case cli.secretRead:
		cli.endSecretRead()

	case cli.controlYAST == astQueued:
		return false

	case cli.imageActive && cli.controlYAST == astNone:
		cli.controlYAST = astQueued
		cli.env.QueueCLIAST(cli.stub + cliStubControlY)

	default:
		cli.noteInterrupt(t)
	}

	return true
}

// endSecretRead ends SET PASSWORD's read of a password at a Ctrl/Y or
// Ctrl/C (readSecret). VMS's SET PASSWORD is an image, which the key
// interrupts: the terminal echoes Interrupt, and DCL's prompt comes. So
// the read is dropped now, before the driver starts its line again and
// writes its prompt a second time, and the command ends with nothing
// changed.
func (cli *subprocessCLI) endSecretRead() {
	cli.env.TerminalDone()

	cli.interrupted = true
}

// subprocessAttention is HandleAttention for cli, the subprocess the
// terminal is attached to: its DCL takes the key, however deep its
// command level. An image it runs is interrupted by its Ctrl/Y AST
// (subcli.go), which its DCL acts on (imageInterrupted); otherwise its
// DCL is in a command of its own, which it notes (interrupted) and acts
// on when the command is done. A second key while the AST is still
// queued, not taken (the image is in an inner mode, say; its own
// disabling of ASTs doesn't hold DCL's back, corevms/ast.go), isn't
// taken: the machine stops, as it would for a key no DCL takes.
func (c *Interpreter) subprocessAttention(cli *subprocessCLI) bool {
	switch {
	case cli.debugging:
		cli.debuggerAttention()

	case cli.secretRead:
		cli.endSecretRead()

	case cli.controlYAST == astQueued:
		return false

	case cli.imageActive && cli.controlYAST == astNone:
		cli.controlYAST = astQueued
		cli.env.QueueCLIAST(cli.stub + cliStubControlY)

	default:
		cli.noteInterrupt(cli.env.Terminal())
	}

	c.forgetAttention()

	return true
}

// noteInterrupt notes a Ctrl/C or Ctrl/Y typed at t while cli's DCL runs
// no image: DCL is in a command of its own, or between commands, or at
// its prompt. The command that is running acts on it (a WAIT ends), and
// the note is forgotten when the command is done.
//
// A key typed at the prompt is forgotten when the line is read: the
// terminal driver has started the line again, which is all the key does
// there. But a key typed after the line's Return, when the driver had no
// read armed any more (KeyAtRead false) and DCL had not yet taken the
// line (TerminalLineTyped), is meant for the command on that line. The
// terminal echoes Interrupt for it. It is marked (keyAhead) so that
// reading the line keeps it.
func (cli *subprocessCLI) noteInterrupt(t *corevms.Terminal) {
	cli.interrupted = true

	if t != nil && !t.KeyAtRead() && cli.env.TerminalLineTyped() {
		cli.keyAhead = true
	}
}

// imageInterrupted acts on a Ctrl/Y in cli's DCL that its AST
// interrupted an image for (subcli.go), and returns how the AST ends: in
// a procedure, by the rules HandleAttention follows in process 1, with
// the Ctrl/Y level read while the image is paused, and CONTINUE letting
// it go on (yieldContinue); otherwise the image ends, and the procedure
// acts when the command that ran it has returned (takeControlY). Outside
// a procedure, the Ctrl/Y level is read at command level 0, as for
// LIB$PAUSE. Called on the interpreter's goroutine, with its Shell the
// console's.
//
// An image that ends exits (yieldExitImage): its exit handlers are
// called with SS$_CLIFRCEXT, as VMS 7.1 called them for EXIT
// (testdata/mode210's Y3), and as the DCL Dictionary says of a command
// that runs another image. STOP alone ends it with no handler called
// (yieldEndImage), and so does any end while a debugger session holds
// the image, whose end the session reports.
func (c *Interpreter) imageInterrupted(cli *subprocessCLI) cliYield {
	stopped := cliYield{kind: yieldEndImage, status: ssControlY}

	ended := cliYield{kind: yieldExitImage, status: ssControlY}
	if cli.debugging {
		ended = stopped
	}

	// read reads the Ctrl/Y level for level, and returns how the AST
	// ends.
	read := func(level *commandLevel, pause bool) cliYield {
		prompt := &controlYPrompt{pause: pause, image: true, depth: len(c.levels)}

		switch {
		case c.readControlY(prompt, level):
			return cliYield{kind: yieldContinue}
		case prompt.stop:
			return stopped
		}

		return ended
	}

	// LIB$PAUSE's trap reads the Ctrl/Y level at any command level
	// (dclpause.go). CONTINUE at command level 0 is remembered for the
	// image's end, and EXIT or STOP for the status that they leave.
	if cli.pausing {
		cli.pausing = false

		level := c.currentLevel()

		y := read(level, true)
		if y.kind == yieldContinue {
			c.pauseContinued = level == nil
		} else {
			c.pauseContinued = false
			cli.pauseEnded = true
		}

		return y
	}

	// Outside a procedure, DCL reads the Ctrl/Y level at command level
	// 0, the image paused beneath the AST, as LIB$PAUSE's is read: VMS's
	// DCL prompts, and CONTINUE resumes the image, EXIT and STOP end it, a
	// command that runs an image lets it exit first, and DEBUG brings it under
	// the process's debugger (docs/planning/PHASE-149 - debugger in any
	// process.md, subtask 7).
	if c.currentLevel() == nil && c.controlYLevelActive == nil && !c.stopping {
		return read(nil, true)
	}

	if !c.dclTakesControlY() {
		return ended
	}

	if c.controlYHandler() == nil {
		y := read(c.currentLevel(), false)
		if y.kind != yieldContinue {
			c.controlYTaken = true
		}

		return y
	}

	c.controlYTaken = true

	return ended
}

// The actions process 1's Ctrl/Y level at command level 0 leaves for
// when the run it stopped is over (Shell.interruptEnd).
type interruptAction int

const (
	interruptNone  interruptAction = iota
	interruptDebug                 // DEBUG: the debugger takes the image
	interruptEnd                   // EXIT, STOP, or a command that runs an image: the image ends
)

// interruptsProcessOne reports whether a Ctrl/Y at the console is process
// 1's Ctrl/Y at command level 0: no procedure runs, process 1's image
// does, and holds the CPU, and DCL isn't already reading the Ctrl/Y level.
func (c *Interpreter) interruptsProcessOne() bool {
	return c.subCLI == nil && c.currentLevel() == nil && c.controlYLevelActive == nil &&
		!c.stopping && c.machine.ImageActive() && c.machine.RunningProcessOne()
}

// interruptProcessOne is process 1's Ctrl/Y at command level 0, while an
// image runs (the debugger's GO, STEP, or CALL among them): DCL reads the
// Ctrl/Y level with the image paused, as VMS's DCL does and as a
// session's does (imageInterrupted), here and now, on the engine's
// goroutine, the machine standing still. CONTINUE lets the image go on
// (true). DEBUG, and EXIT, STOP, or a command that runs an image, stop
// the run quietly (false, with controlYTaken), and what they decided is
// done once it is over (FinishInterrupt).
func (c *Interpreter) interruptProcessOne() bool {
	c.forgetAttention()

	prompt := &controlYPrompt{pause: true, attention: true}
	if c.readControlY(prompt, nil) {
		if c.interruptEnd == interruptNone {
			return true
		}
	} else {
		c.interruptEnd = interruptEnd
	}

	// $STATUS as the Ctrl/Y level leaves it, for FinishInterrupt: the
	// RUN line the image ran from sets its own when the run stops.
	c.interruptStatus, c.interruptStatusErr = c.status, c.statusErr

	// EXIT, or a command that runs an image: the image exits, its exit
	// handlers called with SS$_CLIFRCEXT, as VMS 7.1 called them
	// (testdata/mode210's Y3), and the run goes on to that exit. STOP
	// ends the image with none called.
	if c.interruptEnd == interruptEnd && !prompt.stop && c.exitInterruptedImage() {
		return true
	}

	c.controlYTaken = true

	return false
}

// FinishInterrupt does what process 1's Ctrl/Y level at command level 0
// decided (interruptProcessOne), once the run it stopped is over: the
// console calls it after each line. DEBUG opens the machine debugger on
// the image where it stopped (machine.ActivateResume), unless a session
// is open, whose DBG> prompt comes back. The image's end ends a session
// too, runs the image down, and gives $STATUS back as the Ctrl/Y level
// left it (interruptStatus, keptStatus): VMS's DCL keeps it after Ctrl/Y
// and EXIT (testdata/mnt191's F01 and G01), and STOP has made it
// SS$_NORMAL (stopCommand). EXIT, and a command that runs an image, have
// let the image exit, its exit handlers called (interruptProcessOne).
// STOP's image is run down here with none called, and so is one that
// runs under a debugger's session, whichever command ended it.
func (c *Interpreter) FinishInterrupt() {
	// A command typed at the Ctrl/Y level is done, not the run.
	action := c.interruptEnd
	if action == interruptNone || c.controlYLevelActive != nil {
		return
	}

	c.interruptEnd = interruptNone
	c.controlYTaken = false
	c.forgetAttention()

	dbg := c.machine.Debugger

	if action == interruptDebug {
		if dbg != nil && !dbg.Active() {
			if err := dbg.Start(machine.Activation{Kind: machine.ActivateResume}); err != nil {
				fmt.Fprint(c.Out, c.FailureText(err))
			}
		}

		return
	}

	if dbg != nil && dbg.Active() {
		_ = dbg.Dispatch("QUIT")
	}

	// The line's own status has been set: this one is set after it. An
	// image that was made to exit has ended by now, and one that STOP
	// ended, or that couldn't be made to exit, is run down here.
	c.home.forcedExit = false

	c.RunDownAbandonedImage()
	c.setStatus(keptStatus(c.interruptStatus), c.interruptStatusErr)
}

// keptStatus is the $STATUS an image Ctrl/Y interrupted leaves at command
// level 0 when EXIT, or a command that runs an image, ends it: the status
// the last command left, with STS$M_INHIB_MSG set when it's a failure.
// VMS 7.1 left a DEALLOCATE's %X00000858 as %X10000858 and a success as
// it was (testdata/mnt193's G01 and G02); why it sets the bit is
// unconfirmed. STOP leaves SS$_NORMAL instead (stopCommand).
func keptStatus(v uint32) uint32 {
	if v&1 == 0 {
		return v | stsInhibitMsg
	}

	return v
}

// forgetAttention forgets the attention key typed, and the one that
// stopped the last run: DCL has dealt with it, so cmd/govax doesn't take
// it for its own (a Ctrl/Y that ends govax).
func (c *Interpreter) forgetAttention() {
	if c.machine.Engine != nil {
		c.machine.Engine.ClearAttention()
	}
}

// takeControlY reports, once, whether a Ctrl/Y (or Ctrl/C) is DCL's to
// act on after the command a procedure just ran: one that interrupted
// an image (HandleAttention), or one typed while DCL ran a command of
// its own, still pending.
func (c *Interpreter) takeControlY() bool {
	if c.controlYTaken {
		c.controlYTaken = false
		c.forgetAttention()

		return true
	}

	// A subprocess's Ctrl/Y, noted while one of DCL's own commands ran
	// (subprocessAttention).
	if cli := c.subCLI; cli != nil && cli.interrupted {
		cli.interrupted = false

		return c.dclTakesControlY()
	}

	if c.machine.Engine == nil || !c.dclTakesAttention(c.machine.Engine.PendingAttention()) {
		return false
	}

	c.forgetAttention()

	return true
}

// controlYHandler returns the innermost command level with an ON
// CONTROL_Y, nil for none.
func (c *Interpreter) controlYHandler() *commandLevel {
	for i := len(c.levels) - 1; i >= 0; i-- {
		if c.levels[i].on.controlY != "" {
			return c.levels[i]
		}
	}

	return nil
}

// controlYAction is what a Ctrl/Y does to level, the innermost command
// level, once its command has returned, as VMS 7.3 did it
// (testdata/dcl50's round 5): with an ON CONTROL_Y of its own, its
// command runs (next); with one at a level outside it, the levels inside
// that one end (stop, with $STATUS marked as shown), and that level goes
// on at the line after its @ or CALL, its own action not taken (the
// User's Manual's Figure 13-3); with none at any level, DCL reads the
// Ctrl/Y level, whatever the depth. An image the Ctrl/Y stopped is run
// down first, as one forced to exit.
func (c *Interpreter) controlYAction(level *commandLevel) (exit procedureExit, stop bool, next func() error) {
	switch handler := c.controlYHandler(); {
	case handler == level:
		c.RunDownAbandonedImage()

		command := level.on.controlY

		return procedureExit{}, false, func() error { return level.dispatch(command) }

	case handler != nil:
		c.RunDownAbandonedImage()
		c.controlYUnwind = handler

		return c.unwindExit(), true, nil
	}

	c.controlYLevel(level)

	return procedureExit{}, false, nil
}

// unwindExit is how a level that a Ctrl/Y unwinds ends: with $STATUS,
// marked as shown (VMS 7.3 gave %X10010001 after a WRITE's
// %X00010001).
func (c *Interpreter) unwindExit() procedureExit {
	return procedureExit{status: c.status | stsInhibitMsg, cause: c.statusErr}
}

// controlYLevel reads commands from the terminal at the Ctrl/Y level,
// for level, the procedure Ctrl/Y interrupted, and reports whether the
// procedure goes on (CONTINUE). The commands are read in the
// procedure's context (its symbols; 13.11.1's note), with the
// terminal's IF blocks. EXIT and STOP end every procedure ("both the
// EXIT and STOP command return you to the DCL level", 13.7.1), as does
// a command that would run an image or a procedure, which then runs at
// level 0 (Console.afterStop). Ctrl/Y typed at the prompt gives a new
// prompt; Ctrl/Z, or the end of the input, is EXIT. A line ending in a
// hyphen goes on in the next, as at the terminal's level 0.
func (c *Interpreter) controlYLevel(level *commandLevel) bool {
	return c.readControlYLevel(level, false)
}

// readControlYLevel is controlYLevel, and LIB$PAUSE's Ctrl/Y level too
// (pause set; dclpause.go), which may be read at command level 0 (level
// nil). There, EXIT and STOP end the image, as they end the procedure
// above (controlYPrompt.end), and a command that would run an image or a
// procedure runs once the image has ended, after the command that ran
// it, as a command LIB$DO_COMMAND leaves does (dclchain.go). A pause's
// image isn't run down here: LIB$PAUSE's shim ends it, as the Ctrl/Y
// AST's does in a subprocess.
func (c *Interpreter) readControlYLevel(level *commandLevel, pause bool) bool {
	return c.readControlY(&controlYPrompt{pause: pause, depth: len(c.levels)}, level)
}

// readControlY is readControlYLevel with its prompt made.
func (c *Interpreter) readControlY(prompt *controlYPrompt, level *commandLevel) bool {
	pause := prompt.pause
	c.controlYLevelActive = prompt

	defer func() { c.controlYLevelActive = nil }()

	dispatch := c.DispatchConsole
	if level != nil {
		dispatch = level.dispatch
	}

	// An image that is stopped in the middle of its run (process 1's,
	// in a procedure) is ended by whoever reads the level, which may let
	// it exit by itself (HandleAttention).
	runDown := func() {
		if !pause && !c.interruptingImage {
			c.RunDownAbandonedImage()
		}
	}

	// held is a command being continued: a line typed here ending in a
	// hyphen goes on in the next, as at level 0's prompt, whose prompt then
	// starts with an underscore (JoinContinued).
	held := ""

	for c.Running() {
		ask, kind := c.commandPrompt(), PromptCommand
		if held != "" {
			// A continued line's prompt has no NUL (PromptLine).
			ask, kind = "_"+ask, PromptLine
		}

		line, ok := c.readTerminalAs(ask, kind)
		if !ok {
			if c.machine.Engine != nil && isAttentionKey(c.machine.Engine.PendingAttention()) {
				c.forgetAttention()

				held = ""

				continue
			}

			// Ctrl/Z at a continuation's prompt drops what's held, as at
			// level 0's (Dispatcher.CancelContinuation); otherwise it's EXIT.
			if held != "" {
				held = ""

				continue
			}

			line = "EXIT"
		}

		text, complete := JoinContinued(held, line)
		if !complete {
			held = text

			continue
		}

		line, held = TypedCommand(text), ""

		// A subprocess's Ctrl/Y typed at this level does nothing more
		// than end a WAIT typed here (subprocessAttention): one typed
		// before the command, or during it, is forgotten. One typed
		// after the command's Return, before the line was read
		// (noteInterrupt's keyAhead), is the command's: it ends the
		// WAIT, and if the command leaves this level to run an image,
		// it stays noted and interrupts that image as it begins.
		cli := c.subCLI

		ahead := false
		if cli != nil {
			ahead, cli.keyAhead = cli.keyAhead, false

			if !ahead {
				cli.interrupted = false
			}
		}

		err := dispatch(line)

		if cli != nil && (!ahead || !errors.Is(err, errLeaveControlY)) {
			cli.interrupted = false
		}

		switch {
		case errors.Is(err, errLeaveControlY) && level == nil:
			c.chained = &chainedCommand{text: line, key: c.heldKey()}

			return false

		case errors.Is(err, errLeaveControlY):
			// A key held for the command goes with it past the
			// procedures' end and the image's rundown (heldKey).
			key := c.heldKey()

			c.afterStop = func() error {
				if key != 0 && c.machine.Engine != nil {
					c.machine.Engine.HoldAttentionKey(key)
				}

				return level.dispatch(line)
			}
			c.stopProcedures(procedureExit{status: c.status, cause: c.statusErr})
			runDown()

			return false

		case err != nil && !vmserrors.MessageInhibited(err):
			if level != nil {
				c.procedureMessage(level, err)
			} else {
				fmt.Fprint(c.Out, c.FailureText(err))
			}
		}

		switch {
		case prompt.resume:
			return true
		case prompt.end:
			return false
		case level != nil && level.exiting && !c.stopping:
			c.stopProcedures(level.exit)
			runDown()

			return false
		case c.stopping:
			runDown()

			return false
		}
	}

	return false
}

// commandPrompt is the prompt of the DCL running now: a subprocess's own
// (SPAWN/PROMPT), or the console's.
func (c *Interpreter) commandPrompt() string {
	if cli := c.subCLI; cli != nil {
		return cli.prompt
	}

	return c.Prompt()
}

// leaveControlY returns errLeaveControlY when DCL is reading the Ctrl/Y
// level and a command that runs an image (own false) would run: the
// interrupted procedure ends before it does.
func (c *Interpreter) leaveControlY(own bool) error {
	if c.controlYLevelActive != nil && !own {
		return errLeaveControlY
	}

	return nil
}

// continueCommand is CONTINUE: at the Ctrl/Y level, it resumes the
// procedure Ctrl/Y interrupted; elsewhere it does nothing (the target of
// an ON or IF, 13.9). It leaves $STATUS as it was.
func (c *Interpreter) continueCommand() error {
	if c.controlYLevelActive != nil {
		c.controlYLevelActive.resume = true
	}

	c.keepStatus()

	return nil
}

// stopProcedures makes every command level end (STOP): each level's loop
// ends after its line, and the levels outside it after theirs, each with
// exit (for STOP, $STATUS as it is: VMS 7.3 left it unchanged,
// testdata/dcl50's round 5). runLevel turns stopping off when the last
// level has gone.
func (c *Interpreter) stopProcedures(exit procedureExit) {
	if len(c.levels) > 0 {
		c.stopping = true
		c.stopExit = exit
	}
}

// stopCommand is STOP [process-name] [/IDENTIFICATION=pid]. With a
// process, it deletes that process (StopProcess). Without one, in a
// command procedure, or at the Ctrl/Y level, it ends every command
// procedure, returning to level 0 (the DCL Dictionary, STOP); an image
// that Ctrl/Y interrupted ends with none of its exit handlers called. At
// the terminal it runs down an image Ctrl/C or Ctrl/Y left stopped.
func (c *Interpreter) stopCommand(r *dcl.Result) error {
	name, pid := r.String("PROCESS_NAME"), r.String("IDENTIFICATION")

	exit := stopExitExecutive
	if r.Negated("EXIT") {
		exit = stopNoExit
	} else if r.Present("EXIT") {
		mode, err := stopExitMode(r.String("EXIT"))
		if err != nil {
			return err
		}

		exit = mode
	}

	if name != "" || pid != "" {
		if r.Present("IMAGE") {
			return c.StopImage(name, pid)
		}

		return c.stopProcess(name, pid, exit)
	}

	prompt := c.controlYLevelActive

	if len(c.levels) == 0 {
		// At the Ctrl/Y level of command level 0 (a Ctrl/Y's, or
		// LIB$PAUSE's), the image set aside ends, with none of its exit
		// handlers called, and $STATUS is SS$_NORMAL: VMS 7.1 left
		// %X00000001 after a command that had left %X00010001
		// (testdata/mode210's Y1, Y2, and Y4).
		if prompt != nil {
			prompt.end, prompt.stop = true, true

			c.SetCommandStatus(ssNormal, nil)

			return nil
		}

		c.keepStatus()
		c.RunDownAbandonedImage()

		return nil
	}

	// In a procedure's Ctrl/Y level too, STOP ends the interrupted image
	// with no exit handler called, and $STATUS is SS$_NORMAL afterwards,
	// as at command level 0: at LIB$PAUSE's level (VMS V7.1,
	// testdata/lib57's I6) and at a Ctrl/Y's (testdata/dcl211's Y01 and
	// Y03, which left %X00000001 after %X00038090). With no image
	// interrupted, STOP leaves $STATUS as it was (Y04).
	if prompt != nil {
		prompt.stop = true

		if prompt.pause || prompt.image {
			c.SetCommandStatus(ssNormal, nil)
			c.stopProcedures(procedureExit{status: ssNormal})

			return nil
		}
	}

	c.keepStatus()
	c.stopProcedures(procedureExit{status: c.status, cause: c.statusErr})

	return nil
}

// setControlCommand is SET [NO]CONTROL[=(T,Y)]: Y, the default, enables
// or disables Ctrl/Y (and Ctrl/C where no AST takes it), and T, Ctrl/T,
// which govax doesn't show. SET NOCONTROL=Y also cancels the current
// level's ON CONTROL_Y (13.13.1). A keyword other than T or Y is
// CLI$_IVKEYW.
func (c *Interpreter) setControlCommand(r *dcl.Result) error {
	negated := r.Negated("WHAT")

	keys := []string{"Y"}
	if list := splitKeywordList(r.List("KEYWORDS")); len(list) > 0 {
		keys = list
	}

	for _, k := range keys {
		if k != "T" && k != "Y" {
			return vmserrors.NewSegment(vmserrors.CLI_IVKEYW, k)
		}
	}

	c.setControl(slices.Contains(keys, "T"), slices.Contains(keys, "Y"), !negated)
	c.noteControlKeys()
	c.noteSessionControlT()

	return nil
}

// noteSessionControlT gives a session's terminal its DCL's Ctrl/T
// setting (corevms's Terminal.SetControlT), so that the driver routes
// Ctrl/T to the status line only after SET CONTROL=T: at a session's
// start, at SET [NO]CONTROL, and when the terminal comes back from a
// subprocess. A multiuser console is a session's terminal like any other
// (docs/planning/PHASE-150 - operators and users.md, Decision 11). So
// is single-user govax's console when its terminal is driven
// (drivenread.go): process 1's terminal gets the setting too. A console
// whose keys the host reads has no Ctrl/T.
func (c *Interpreter) noteSessionControlT() {
	env := c.RTL
	if cli := c.subCLI; cli != nil {
		env = cli.env
	} else if !c.consoleDriven() {
		return
	}

	if t := env.Terminal(); t != nil {
		t.SetControlT(c.control.t)
	}
}

// splitKeywordList splits a keyword list parameter's items, "(A,B)" or
// "A", into its keywords, uppercase.
func splitKeywordList(items []string) []string {
	var keywords []string

	for _, item := range items {
		for _, k := range strings.Split(strings.Trim(item, "()"), ",") {
			if k = strings.ToUpper(strings.TrimSpace(k)); k != "" {
				keywords = append(keywords, k)
			}
		}
	}

	return keywords
}

// controlString is F$ENVIRONMENT's CONTROL (enabled true) or NOCONTROL:
// the control keys SET CONTROL enabled or disabled, "T,Y" or one of them.
func (c *Interpreter) controlString(enabled bool) string {
	var keys []string

	if c.control.t == enabled {
		keys = append(keys, "T")
	}

	if !c.control.noY == enabled {
		keys = append(keys, "Y")
	}

	return strings.Join(keys, ",")
}

// stopExit is STOP's /EXIT or /NOEXIT: which exit handlers run before
// the process is deleted.
type stopExit int

const (
	stopNoExit         stopExit = iota // /NOEXIT
	stopExitKernel                     // /EXIT=KERNEL_MODE
	stopExitExecutive                  // /EXIT=EXECUTIVE_MODE, the default
	stopExitSupervisor                 // /EXIT=SUPERVISOR_MODE
	stopExitUser                       // /EXIT=USER_MODE
)

// stopExitModes are /EXIT's access modes, by keyword.
var stopExitModes = map[string]stopExit{
	"KERNEL_MODE":     stopExitKernel,
	"EXECUTIVE_MODE":  stopExitExecutive,
	"SUPERVISOR_MODE": stopExitSupervisor,
	"USER_MODE":       stopExitUser,
}

// stopExitMode is /EXIT's value as a mode: a keyword or any abbreviation
// of one (each starts with its own letter); another is CLI_IVKEYW.
func stopExitMode(value string) (stopExit, error) {
	key := strings.ToUpper(strings.TrimSpace(value))

	for name, mode := range stopExitModes {
		if key != "" && strings.HasPrefix(name, key) {
			return mode, nil
		}
	}

	return 0, vmserrors.NewSegment(vmserrors.CLI_IVKEYW, key)
}

// stopTarget is the process STOP names, by name (in the process's own
// UIC group) or by /IDENTIFICATION (hexadecimal; the PID wins if both are
// given): SS$_IVIDENT for a PID that can't be read, SS$_NONEXPR for a
// process that isn't there, and SS$_NOPRIV for one the process may not
// affect ($DELPRC's and $FORCEX's rule: GROUP for another process in its
// group, WORLD for any; corevms.Environment.MayAffect). VMS 7.1's STOP
// said %SYSTEM-F-NOPRIV alone (testdata/priv94's STOP sections), and by
// name found only its own group's processes.
func (c *Interpreter) stopTarget(name, pid string) (*corevms.Environment, error) {
	var (
		env   *corevms.Environment
		found bool
	)

	if pid != "" {
		v, err := strconv.ParseUint(strings.TrimSpace(pid), 16, 32)
		if err != nil {
			return nil, vmserrors.New(vmserrors.SS_IVIDENT)
		}

		env, found = c.RTL.FindProcess(uint32(v))
	} else {
		env, found = c.RTL.FindProcessName(c.RTL.Process.UICGroup(), name)
	}

	if !found {
		return nil, vmserrors.New(vmserrors.SS_NONEXPR)
	}

	if st := c.RTL.MayAffect(env); st != 0 {
		return nil, vmserrors.New(st)
	}

	return env, nil
}

// ssForcedExit is the status STOP/IMAGE's forced exit gives the image
// (unconfirmed against VMS: the Dictionary says only that it calls
// $FORCEX).
var ssForcedExit = vmsdef.Symbols["SS$_FORCEDEXIT"]

// StopImage is STOP/IMAGE with a process: the image the process runs is
// made to exit ($FORCEX, corevms.Environment.ForceExit), its user-mode
// exit handlers called, with the status SS$_FORCEDEXIT, and the process
// isn't deleted (the DCL Dictionary). A subprocess's DCL then goes on
// with its next command; a process that runs only an image (one $CREPRC
// made) ends with it, as when its image ends any other way. A subprocess
// at its DCL, running no image, has nothing to stop. Process 1's own
// image, one Ctrl/C or Ctrl/Y left stopped, is run down, as STOP alone
// runs it down.
func (c *Interpreter) StopImage(name, pid string) error {
	if err := c.machine.RequireInit(); err != nil {
		return err
	}

	env, err := c.stopTarget(name, pid)
	if err != nil {
		return err
	}

	switch cli := c.clis[env]; {
	case env == c.RTL:
		c.RunDownAbandonedImage()
	case cli == nil || cli.imageActive:
		c.RTL.ForceExit(env, ssForcedExit)
	}

	return nil
}

// stopProcess is STOP of a process, with /EXIT's mode or /NOEXIT. govax
// runs exit handlers only in the mode that calls $EXIT, and images
// declare them only in user mode, so only /EXIT=USER_MODE has any to
// run: the process's image is made to exit first, as STOP/IMAGE makes
// it, its exit handlers called, with the status SS$_ABORT, and the
// process deleted when it has ended (a subprocess's DCL then logs out,
// its procedures ended, stopAfterImage). A process running no image is
// deleted at once. Every other mode, and /NOEXIT, deletes the process at
// once (StopProcess).
//
// Its status is RMS$_NORMAL, %X00010001, as VMS 7.1's STOP BATCH_56 left
// it (testdata/bat98's case 183).
func (c *Interpreter) stopProcess(name, pid string, exit stopExit) error {
	if exit != stopExitUser {
		if err := c.StopProcess(name, pid); err != nil {
			return err
		}

		c.SetCommandStatus(rmsNormal, nil)

		return nil
	}

	if err := c.machine.RequireInit(); err != nil {
		return err
	}

	env, err := c.stopTarget(name, pid)
	if err != nil {
		return err
	}

	switch cli := c.clis[env]; {
	case env == c.RTL:
		return vmserrors.New(vmserrors.SS_NOPRIV)
	case cli == nil:
		c.RTL.ForceExit(env, ssAbort)
	case cli.imageActive:
		cli.stopAfterImage = true
		c.RTL.ForceExit(env, ssAbort)
	default:
		return c.StopProcess(name, pid)
	}

	return nil
}

// StopProcess is STOP: it deletes a process and its subprocesses at once,
// if the process running STOP may affect it (stopTarget). The process is
// named, as for SHOW PROCESS, by name (in the process's own UIC group) or
// by /IDENTIFICATION (hexadecimal; the PID wins if both are given). A
// process that isn't there is %SYSTEM-W-NONEXPR. Process 1 is the console's own, so STOP
// of it is refused (%SYSTEM-F-NOPRIV): govax has no logging out, and
// EXIT ends the session. (STOP with neither a name nor an
// identification ends command procedures instead: stopCommand.)
//
// The deleted process's files are closed, and its termination message
// goes to its termination mailbox if it had one, with the final status
// SS$_ABORT. If the CPU was in the process (a run stopped there), it is
// returned to process 1. In a session's or a subprocess's DCL (a
// multiuser system's every session), the process is only marked for
// deletion, which the scheduler finishes; process 1 is refused there.
func (c *Interpreter) StopProcess(name, pid string) error {
	if err := c.machine.RequireInit(); err != nil {
		return err
	}

	env, err := c.stopTarget(name, pid)
	if err != nil {
		return err
	}

	if env == c.RTL {
		return vmserrors.New(vmserrors.SS_NOPRIV)
	}

	// In a session's or a subprocess's DCL, the CPU is in that process,
	// stopped in its CLI's shim: the process is marked for deletion, as
	// $DELPRC marks it, and the scheduler deletes it when it next runs
	// it. Process 1 (JOB_CONTROL in a multiuser system) isn't stopped.
	if c.inSubprocess() {
		if env == c.machine.ProcessOne() {
			return vmserrors.New(vmserrors.SS_NOPRIV)
		}

		c.RTL.MarkForDeletion(env)

		return nil
	}

	c.RTL.DeleteNow(env)

	return c.machine.ReturnToProcessOne()
}

// debuggerAttention is Ctrl/C or Ctrl/Y typed while cli's process
// debugger has an image: while the image runs, it stops at its next
// instruction boundary and the session's prompt comes back, as the VMS
// debugger's Ctrl/C does (Decision 6); at the prompt, it does nothing.
func (cli *subprocessCLI) debuggerAttention() {
	if cli.debugState == debugStep {
		cli.debugInterrupt = true
	}
}
