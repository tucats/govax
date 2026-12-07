package console

import (
	"strings"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/dcl"
	"github.com/tucats/govax/internal/dclshell"
	"github.com/tucats/govax/internal/machine"
	"github.com/tucats/govax/internal/vmserrors"
)

const (
	timeTOKEN  = "TIME"
	printTOKEN = "PRINT"
	helpTOKEN  = "HELP"
	ifTOKEN    = "IF"
	asmTOKEN   = "ASM"
	runTOKEN   = "RUN"
)

// bindConsoleCommands binds the console's former fixed commands, which
// docs/planning/PHASE-37.md moved onto the DCL grammar (console.dcl's Phase 37
// block). The grammar divides each command line into its qualifiers and
// parameters; an $expression parameter arrives as text, and its handler
// evaluates it with the console's expression evaluator.
func (d *Dispatcher) bindConsoleCommands() {
	g := d.Grammar

	g.Bind(timeTOKEN, func(r *dcl.Result) error {
		return d.Console.Time(r.String("COMMAND"), d.Dispatch)
	})

	// PRINT is silent with SET NOVERBOSE: the machine's, or in a session
	// of a multiuser system, the session's own.
	g.Bind(printTOKEN, func(r *dcl.Result) error {
		if !d.Console.CommandVerbose() {
			return nil
		}

		return d.Console.PrintItems(r.List("ITEMS"))
	})

	g.Bind(helpTOKEN, func(r *dcl.Result) error {
		return d.Console.HelpCommand(r)
	})

	g.Bind(runTOKEN, d.runCommand)
	g.Bind("AUTHORIZE", func(r *dcl.Result) error { return d.Console.Authorize(r.String("COMMAND")) })

	g.Bind(asmTOKEN, d.asmCommand)

	d.bindSetCommands()
}

// asmCommand implements ASM: the batch "ASM file" form (Console.Assemble)
// when a file is named, or AssembleBegin's interactive mode
// (docs/planning/PHASE-19.md) for a bare "ASM".
func (d *Dispatcher) asmCommand(r *dcl.Result) error {
	// Once the microkernel is in place ASM is the debugger's command.
	if d.Console.KernelPlaced() {
		return vmserrors.NewSegment(vmserrors.CLI_IVVERB, "ASM")
	}

	if !r.Present("FILE") {
		return d.Console.AssembleBegin()
	}

	entryAddr, hasEntry, err := d.Console.Assemble(r.String("FILE"))
	if err != nil {
		return err
	}

	if hasEntry {
		// An .END-named entry address auto-invokes "CALL __ENTRY"
		// (no arguments) once the file finishes assembling.
		return d.Console.Call(entryAddr, false)
	}

	return nil
}

// runOptions applies RUN's qualifiers to defaults, whose RunInits is
// Console.DefaultRunInits, which /INIT or /NOINIT overrides.
func runOptions(r *dcl.Result, defaultRunInits bool) machine.RunOptions {
	opts := machine.RunOptions{RunInits: defaultRunInits}

	if r.Present("INIT") {
		opts.RunInits = !r.Negated("INIT")
	}

	if r.Present("DEBUG") {
		opts.Debug = machine.DebugOn

		if r.Negated("DEBUG") {
			opts.Debug = machine.DebugOff
		}
	}

	opts.NoExecute = r.Present("EXECUTE") && r.Negated("EXECUTE")
	opts.Host = r.ParamPresent("FILE", "HOST")

	return opts
}

// runCommand implements RUN (Console.Run): activates a VMS image.
func (d *Dispatcher) runCommand(r *dcl.Result) error {
	opts := runOptions(r, d.Console.DefaultRunInits())

	// The one-shot command's RUN gives its image the rest of govax's
	// command line (RunCommandLine).
	opts.CommandLine, d.Console.runCommandLine = d.Console.runCommandLine, ""

	return d.Console.Run(r.String("FILE"), opts)
}

// notImplemented is the handler of a verb the console doesn't implement
// yet: it reports what the verb is waiting on.
func notImplemented(name, dependency string) dcl.Handler {
	return func(r *dcl.Result) error {
		return vmserrors.New(vmserrors.CLI_NEEDDEP, name, dependency)
	}
}

// ShowRegions prints the P0/P1/S0 image-activation region limits.
func (c *Console) ShowRegions() error {
	if err := c.RequireInit(); err != nil {
		return err
	}

	return c.ShowRegionsOf(c.RTL)
}

// StartDebugger is the console's DEBUG command: it starts a debugger
// session on the machine as it stands. From here until the debugger's
// EXIT, command lines go to the debugger's grammar, not the console's
// (Dispatcher.Dispatch routes them).
func (c *Console) StartDebugger() error {
	// In a process with a command interpreter, DEBUG is the process's
	// (dclshell's CLIDebug).
	if handled, err := c.CLIDebug(); handled {
		return err
	}

	return c.startMachineDebugger(false)
}

// StartSysDebug is SYSDEBUG (docs/planning/PHASE-149 - debugger in any
// process.md, Decision 8): the machine debugger, as DEBUG starts it in
// single-user process 1. It needs CMKRNL, and is given only where the
// machine is the operator's (dclshell's SysDebugAllowed). At a multiuser
// system's console, the system loop runs the session (dclshell's
// CLISysDebug and runSysDebug), with the machine frozen at its prompt.
func (c *Console) StartSysDebug() error {
	if err := c.SysDebugAllowed(); err != nil {
		return err
	}

	if handled, err := c.CLISysDebug(); handled {
		return err
	}

	return c.startMachineDebugger(true)
}

// startMachineDebugger opens a debugger session on the machine as it
// stands: SYSDEBUG's, with the machine's commands, if sysDebug is set,
// else DEBUG's.
func (c *Console) startMachineDebugger(sysDebug bool) error {
	if c.Debugger == nil {
		return vmserrors.New(vmserrors.DBG_NOTAVAILABLE)
	}

	if err := c.RequireInit(); err != nil {
		return err
	}

	// Already in a session (DEBUG from a command file the debugger is
	// reading): nothing to start.
	if c.Debugger.Active() {
		return nil
	}

	return c.Debugger.Start(machine.Activation{Kind: machine.ActivateAttach, SysDebug: sysDebug})
}

// runSystemDebugger is the system loop's SYSDEBUG session
// (dclshell.Interpreter.SystemDebugger), made on process 1 with the
// machine stopped: the machine debugger, its output and its DBG> lines at
// the operator's terminal, until EXIT or QUIT. Between its commands the
// machine stands still; its GO, STEP, and CALL run it.
func (c *Console) runSystemDebugger(operator *corevms.Environment) {
	term := operator.Terminal()
	if term == nil {
		return
	}

	defer c.UseOutput(term.Output())()

	// The debugger's other reads (HELP's responses) are the operator's
	// terminal's too (ReadDebuggerReply); its recall keys recall the
	// session's own lines, made empty as it starts.
	c.sysDebugTerminal, c.sysDebugRecall = operator, []string{}

	defer func() { c.sysDebugTerminal, c.sysDebugRecall = nil, nil }()

	if err := c.startMachineDebugger(true); err != nil {
		c.showFailure(err)

		return
	}

	for c.Debugger.Active() {
		line, ok := operator.ReadLineFrozen(c.DebuggerPrompt(), maxSysDebugLine, c.sysDebugRecall)
		if !ok {
			// The end of the input is the debugger's EXIT, as Ctrl/Z is.
			line = "EXIT"
		}

		if strings.TrimSpace(line) != "" {
			c.sysDebugRecall = append(c.sysDebugRecall, line)
			if n := len(c.sysDebugRecall); n > dclshell.RecallLimit {
				c.sysDebugRecall = c.sysDebugRecall[n-dclshell.RecallLimit:]
			}
		}

		if err := c.Dispatcher.Dispatch(line); err != nil {
			c.showFailure(err)
		}
	}
}

// maxSysDebugLine is the longest DBG> line SYSDEBUG reads, a DCL
// command line's length.
const maxSysDebugLine = 1024

// showFailure shows a command's failure as the console shows it at its
// prompt, unless its message has been shown.
func (c *Console) showFailure(err error) {
	if !vmserrors.MessageInhibited(err) {
		c.Printf("%%%s\n", err)
	}
}

// The console is internal/debugger's Console: the machine it debugs, and
// the console's command line.

// DebugMachine is the machine the debugger works on.
func (c *Console) DebugMachine() *machine.Machine { return c.Machine }

// ConsoleDispatch is the console's Dispatcher.Dispatch, which routes a
// line to the debugger's grammar or the console's; nil before there is a
// Dispatcher.
func (c *Console) ConsoleDispatch() func(line string) error {
	if c.Dispatcher == nil {
		return nil
	}

	return c.Dispatcher.Dispatch
}

// IsConsoleVerb reports whether word is a verb of the console's grammar.
func (c *Console) IsConsoleVerb(word string) bool {
	return c.Dispatcher != nil && c.Dispatcher.Grammar.HasVerb(word)
}

// Run is RUN (Interpreter.Run): in a subprocess's DCL it runs the image
// in that process, in process 1's on the machine.
func (c *Console) Run(fn string, opts machine.RunOptions) error {
	return c.Interpreter.Run(fn, opts)
}
