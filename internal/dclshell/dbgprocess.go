package dclshell

import (
	"errors"
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/cpu"
	"github.com/tucats/govax/internal/machine"
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/vmserrors"
)

// The debugger in a process with a command interpreter
// (docs/planning/PHASE-149 - debugger in any process.md, subtask 4).
//
// RUN/DEBUG in a subprocess, a session, or a batch job (and RUN of an
// image linked /DEBUG) runs the image under a debugger session of the
// process's own: its eventpoints, its modes, its symbols, the program's
// commands only (internal/debugger's process target). The session runs
// here, on the interpreter's goroutine, inside the RUN command, and reads
// its DBG> commands as the interpreter reads its own (debugCLIImage).
//
// The session drives the image as a coroutine of the process (machine's
// processdebug.go). To run the image's next instruction, it hands the
// CPU back to the engine (yieldDebugStep), which runs the instruction
// when the scheduler gives the process the CPU, the other processes
// running meanwhile, and hands the CPU back to the interpreter once the
// process is again at an instruction boundary in user mode
// (AfterInstruction). Waiting for a DBG> line, the interpreter hands the
// CPU back to wait, as it does at its own prompt; the process waits in
// the scheduler with the image stopped where it was, and the check at
// that boundary hands the CPU back to the interpreter when the process
// next runs (BeforeInstruction), and the read is tried again.
//
// Each of these turns is a turn of the interpreter's like the shim's
// (subprocessCLI.run), entered at an instruction boundary of the image
// rather than from the CLI stub's XFC. When the session has ended (EXIT,
// QUIT), the image is ended and the interpreter's registers put back
// (EndImage), so that the next request the interpreter makes (its next
// command's) is left for the shim to act on (cliCommand), which the
// process reaches at once.

// What a process's session wants at its next instruction boundary
// (subprocessCLI.debugState).
const (
	debugNone     = iota // no session runs the image
	debugBoundary        // a turn before the next instruction
	debugStep            // the instruction run, then a turn
	debugResumed         // a turn once the image runs again (armResumedImage)
)

// cliDebugHost is a process's command interpreter as the process's
// debugger session sees it (machine.ProcessDebugHost).
type cliDebugHost struct{ cli *subprocessCLI }

func (h cliDebugHost) Process() *corevms.Environment { return h.cli.env }

// StartImage hands the CPU back with the image's call, as RUN does
// (yieldImage), and returns at the driver's first instruction.
func (h cliDebugHost) StartImage(driver uint32) error {
	cli := h.cli

	cli.debugging = true
	cli.debugEnded = false
	cli.debugState = debugBoundary
	cli.c.machine.SetDebugged(cli.env, true)

	cli.handBack(cliYield{kind: yieldImage, driver: driver})

	return cli.stepResult
}

// Step hands the CPU back for the image's next instruction, and returns
// its result.
func (h cliDebugHost) Step() error {
	cli := h.cli

	cli.handBack(cliYield{kind: yieldDebugStep})

	return cli.stepResult
}

func (h cliDebugHost) ImageActive() bool {
	cli := h.cli

	return cli.debugging && cli.imageActive && !cli.debugEnded
}

func (h cliDebugHost) ImageEnded(status uint32) {
	h.cli.debugEnded, h.cli.debugStatus = true, status
}

func (h cliDebugHost) ImageStatus() (uint32, bool) { return h.cli.debugStatus, h.cli.debugEnded }

// EndImage ends the image when its session ends: one still running is
// unwound to its outermost frame, whose return ends it, as $EXIT's does.
// It is run down, and the interpreter's registers are put back, as for
// any image a command ran (endCLIImage).
func (h cliDebugHost) EndImage(running bool) error {
	cli := h.cli
	c := cli.c

	if !cli.debugging {
		return nil
	}

	if running {
		if err := c.machine.Engine.EndImage(); err != nil && !errors.Is(err, cpu.ErrConsoleCallReturned) {
			return err
		}
	}

	c.endCLIImage(cli)

	cli.debugging, cli.debugEnded = false, false
	cli.debugState = debugNone
	c.machine.SetDebugged(cli.env, false)

	return nil
}

func (h cliDebugHost) CommandStatus(status uint32) error {
	h.cli.debugCommand, h.cli.debugCommandSet = status, true

	return nil
}

// BeforeInstruction is machine.ProcessStepper's check before env's next
// instruction: the session's turn, if it wants one there.
func (c *Interpreter) BeforeInstruction(env *corevms.Environment) (bool, error) {
	cli := c.clis[env]
	if cli == nil || cli.debugState == debugNone {
		c.machine.SetDebugged(env, false)

		return false, nil
	}

	if cli.debugState == debugStep {
		return false, nil
	}

	if cli.debugState == debugResumed {
		if !c.backInImage(env) {
			return false, nil
		}

		cli.debugState = debugBoundary
	}

	return c.debugTurn(cli, nil), nil
}

// armResumedImage is DEBUG at the Ctrl/Y level (CLIDebug), once the
// Ctrl/Y level has ended with it: the image the Ctrl/Y interrupted goes
// on under the process's debugger. The Ctrl/Y AST returns first; at the
// image's next instruction boundary (backInImage), the session's turn
// comes, in the RUN command that ran the image (subprocessRun), which
// opens the session there with the image stopped where it was
// (machine.ActivateResume). The image's registers are then its own, put
// back from beneath the AST as it returned.
func (c *Interpreter) armResumedImage(cli *subprocessCLI) {
	cli.debugResume = false
	cli.debugging = true
	cli.debugEnded = false
	cli.debugState = debugResumed
	c.machine.SetDebugged(cli.env, true)
}

// backInImage reports whether env, whose image a Ctrl/Y interrupted, is
// back in the image: at a boundary in user mode, out of the Ctrl/Y AST
// (the command interpreter's AST no longer active) and out of the CLI's
// stub, in system space, whose change mode handler a LIB$PAUSE returns
// through.
func (c *Interpreter) backInImage(env *corevms.Environment) bool {
	return c.machine.AtUserBoundary() && !env.CLIASTActive() &&
		c.machine.CPU.GPR(registers.PC) < systemSpace
}

// systemSpace is S0's first address: the CLI's stub is there.
const systemSpace = 0x80000000

// AfterInstruction is machine.ProcessStepper's notice that env ran an
// instruction: a step the session asked for is over once env is back at
// a boundary in user mode, or the instruction ended the run (the image's
// return, a CALL's, a HALT). A Ctrl/C typed while the image ran ends the
// step there too.
func (c *Interpreter) AfterInstruction(env *corevms.Environment, err error) bool {
	cli := c.clis[env]
	if cli == nil || cli.debugState != debugStep {
		return false
	}

	if err == nil && !c.machine.AtUserBoundary() {
		return false
	}

	if err == nil && cli.debugInterrupt {
		err = cpu.ErrAttention
	}

	cli.debugInterrupt = false
	c.debugTurn(cli, err)

	return true
}

// debugTurn hands the interpreter the CPU with result, a step's, and acts
// on what it asks for when it hands the CPU back (takeDebugYield),
// reporting whether the process is now held, waiting.
func (c *Interpreter) debugTurn(cli *subprocessCLI, result error) bool {
	cli.stepResult = result

	// As at the shim, the interpreter's Go isn't charged to the process.
	resume := c.machine.Engine.PauseBusy()
	y := cli.run(resumeGo)

	resume()

	return c.takeDebugYield(cli, y)
}

// takeDebugYield acts on y, what the interpreter asked for at the end of
// a debugger's turn: the image's next instruction, or a wait for a DBG>
// line, which holds the process; anything else is the interpreter's own,
// its session over, which the shim acts on (cliCommand) when the process
// reaches the CLI stub's XFC, as it does next.
func (c *Interpreter) takeDebugYield(cli *subprocessCLI, y *cliYield) bool {
	switch {
	case y.kind == yieldDebugStep:
		cli.debugState = debugStep

		return false

	case cli.debugging && y.kind == yieldWait:
		cli.debugState = debugBoundary
		cli.env.WaitAt(y.err)

		return true
	}

	cli.debugState = debugNone
	c.machine.SetDebugged(cli.env, false)
	cli.yielded = y

	return false
}

// debugSession is cli's process's debugger session, made the first time.
func (cli *subprocessCLI) debugSession() (machine.Debugger, error) {
	if cli.debug == nil {
		newSession := cli.c.machine.NewProcessDebugger
		if newSession == nil {
			return nil, vmserrors.New(vmserrors.DBG_NOTAVAILABLE)
		}

		cli.debug = newSession(cliDebugHost{cli})
	}

	return cli.debug, nil
}

// debugCLIImage runs the image RUN activated in cli's process (its driver
// at a.Addr) under the process's debugger session, and returns RUN's
// result when the session ends: the image's status if it exited, else
// the debugger's (internal/debugger's exitSession).
func (c *Interpreter) debugCLIImage(cli *subprocessCLI, a machine.Activation) error {
	s, err := cli.debugSession()
	if err != nil {
		return err
	}

	s.NewImage()

	cli.debugCommand, cli.debugCommandSet = 0, false

	// The session's terminal reads recall its own commands (readDebugLine).
	cli.debugRecall.Erase()
	cli.inDebugSession = true

	defer func() { cli.inDebugSession = false }()

	if err := s.Start(a); err != nil {
		c.showError(err)
	}

	// The first prompt comes after a blank row.
	cli.debugLead = debuggerFirstLead

	for s.Active() {
		line, ok := cli.readDebugLine()
		if !ok {
			// The end of the input is the debugger's EXIT, as Ctrl/Z is.
			line = "EXIT"
		}

		if err := s.Dispatch(line); err != nil {
			c.showError(err)
		}
	}

	// The run ended without a session (the image ended before its main
	// routine): it is ended as any image is.
	if cli.debugging {
		status, ended := cliDebugHost{cli}.ImageStatus()

		if err := (cliDebugHost{cli}).EndImage(!ended); err != nil {
			return err
		}

		if ended && !cli.debugCommandSet {
			cli.debugCommand, cli.debugCommandSet = status, true
		}
	}

	if !cli.debugCommandSet {
		return nil
	}

	c.SetCommandStatus(cli.debugCommand, nil)

	if cli.debugCommand&1 != 0 {
		return nil
	}

	return c.statusFailure(cli.debugCommand)
}

// showError shows err as the interpreter shows a command's failure,
// unless it has been shown.
func (c *Interpreter) showError(err error) {
	if !vmserrors.MessageInhibited(err) {
		fmt.Fprint(c.Out, c.FailureText(err))
	}
}

// debuggerPrompt is the session's prompt, the VMS debugger's.
const debuggerPrompt = "DBG> "

// readDebugLine reads the session's next command. In a process at a
// terminal it is read from the terminal after the prompt, waiting for it
// as the interpreter waits for its own commands, even in a procedure: VMS
// V7.1's debugger read the terminal there, not the procedure's data
// lines, which DCL then skipped (SKPDAT; testdata/mu151, case D01). With
// no terminal (a batch job) it is read from SYS$INPUT, the job's file, as
// an image reads it. ok is false at the end of the input.
//
// A line typed at the terminal joins the session's recall buffer, which
// the terminal's recall keys (Ctrl/B, the up arrow) go through at DBG>:
// the debugger's commands, not DCL's. The buffer is the session's, made
// empty when the session starts, as VMS's debugger, mapped again for
// each image it runs, starts with none (unconfirmed).
func (cli *subprocessCLI) readDebugLine() (string, bool) {
	if cli.input == nil || !cli.input.Interactive() {
		if line, ok, handled := cli.env.ReadInputRecord(maxTerminalLine); handled {
			return line, ok
		}
	}

	line, ok := cli.readTerminalAs(debuggerPrompt, PromptDebugger)
	cli.debugLead = ""

	if ok && strings.TrimSpace(line) != "" {
		cli.debugRecall.Add(line)
	}

	return line, ok
}

// CLIDebug is DEBUG at the prompt of a process with a command
// interpreter (Decision 11), the DCL Dictionary's DEBUG/RESUME: at the
// Ctrl/Y level of an image a Ctrl/Y (or LIB$PAUSE) interrupted, the image
// goes on under the process's debugger, as CONTINUE would let it go on
// (armResumedImage); with no image interrupted, no action occurs.
// $STATUS is left as it was. handled is false in process 1's DCL, whose
// DEBUG is the machine debugger's, but at its Ctrl/Y level at command
// level 0, where the machine debugger takes the interrupted image.
func (c *Interpreter) CLIDebug() (handled bool, err error) {
	cli := c.subCLI
	if cli == nil {
		// Process 1's Ctrl/Y level at command level 0: the machine
		// debugger takes the image (interruptProcessOne).
		if prompt := c.controlYLevelActive; prompt != nil && prompt.attention {
			c.interruptEnd = interruptDebug
			prompt.resume = true
			c.keepStatus()

			return true, nil
		}

		return false, nil
	}

	prompt := c.controlYLevelActive
	if prompt != nil && cli.imageActive && cli.controlYAST == astRunning && !cli.debugging {
		cli.debugResume = true
		prompt.resume = true
	}

	c.keepStatus()

	return true, nil
}
