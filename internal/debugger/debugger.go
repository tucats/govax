package debugger

import (
	"io"
	"slices"
	"strings"

	"github.com/tucats/govax/internal/cpu"
	"github.com/tucats/govax/internal/dbgsym"
	"github.com/tucats/govax/internal/dcl"
	shareddbg "github.com/tucats/govax/internal/dbgtable"
	"github.com/tucats/govax/internal/fortran/dbgtable"
	"github.com/tucats/govax/internal/help"
	"github.com/tucats/govax/internal/machine"
)

// Prompt is what the front end shows while a debugger session is active,
// as the VMS debugger shows "DBG> ". SysDebugPrompt is SYSDEBUG's, so
// that the operator can see that the machine's commands are there.
const (
	Prompt         = "DBG> "
	SysDebugPrompt = "SYSDBG> "
)

// Debugger is one debugger session: the state of a session and the
// commands that act on it, working on its target (target.go). It works on
// a Console's machine, and implements machine.Debugger so that the
// console can start it and route command lines to it.
type Debugger struct {
	// Machine is the machine this debugger works on. Its output (the
	// console's) is the debugger's too.
	Machine *machine.Machine

	// target is what the session's commands work on: the machine, or one
	// process (target.go).
	target Target

	// Console is the console the debugger is installed in.
	Console Console

	// fortranTables are the tables of the FORTRAN programs' modules, each read from its
	// MACRO file once, nil for a module that has none (fortran.go).
	fortranTables map[*dbgsym.Module]*dbgtable.Table

	// pliTables are the PL/I programs' modules' tables, each read from its
	// MACRO file once (pli.go); subscripting is set while a PL/I
	// subscript is evaluated, so that a name in it is its value.
	pliTables    map[*dbgsym.Module]*shareddbg.PLITable
	subscripting bool

	// evaluating is set while EVALUATE (not EVALUATE/ADDRESS) reads its expression, in
	// which a name stands for what it holds (fortran.go).
	evaluating bool

	// imageName is the image SET IMAGE named, "" for the main image (program.go).
	imageName string

	// namedPlace, when set, is what locationName calls the location being shown: a
	// FORTRAN variable, whose address alone wouldn't say which (fortran.go).
	namedPlace string

	// Dispatcher parses and runs the debugger's commands.
	Dispatcher *Dispatcher

	// Breakpoints is the list of address breakpoints, user-set and the
	// one-shot ones a STEP arms for itself (runcontrol.go).
	Breakpoints []*Breakpoint

	// Tracepoints are the tracepoints SET TRACE made (tracepoint.go). They
	// are Breakpoint values, reached by the same rules, but the program
	// goes on after one is reported.
	Tracepoints []*Breakpoint

	// Watchpoints are the locations SET WATCH watches (watch.go).
	Watchpoints []*Watchpoint

	// shown remembers, while the program runs, which pc's source line the
	// last report showed, so that two reports at one pc show it once
	// (showSource). active is true only inside runLoop.
	shown struct {
		pc     uint32
		ok     bool
		active bool
	}

	// lastSource is the source line last shown, by a stop, a step,
	// EXAMINE/SOURCE, or TYPE: TYPE with no line shows the one after it
	// (testdata/dbg89).
	lastSource struct {
		module *dbgsym.Module
		line   int
	}

	// InstructionBreakpoints holds every opcode currently flagged to break
	// on execution — SET BREAK/INSTRUCTION, the Go equivalent of vax.c's
	// own instruction[n].debugdata & OP_DBG_BREAK flag. Kept separate from
	// Breakpoints because the C source itself never folds this into its
	// breakpoint_list either (instbreak.go).
	InstructionBreakpoints map[*cpu.Instruction]bool

	// StepMode is what STEP does about routine calls by default (SET STEP
	// INTO, OVER, or RETURN). New sets it to the VMS default, StepOver.
	StepMode StepMode

	// stepDefaults are SET STEP's other defaults: the unit (line or
	// instruction), silent, and source (step.go).
	stepDefaults stepSettings

	// pendingReturns are the STEP/RETURNs still waiting for the RETs they
	// were given for (step.go), innermost frame last: a second one given in
	// a deeper frame waits beside the first (VMS 7.1's DBG113N).
	pendingReturns []*pendingReturn

	// lastBreak is the breakpoint that last stopped a run (breakpointHit).
	lastBreak *Breakpoint

	// leaving says EXIT or QUIT ended the @ procedure being read; quietExit
	// that EXIT is running the image's exit handlers (dbginput.go).
	leaving, quietExit bool

	// openCalls are the CALLs that have started and not yet returned,
	// innermost last: a routine returning while one is open is a CALL's
	// (reportStop).
	openCalls []openCall

	// stepTrace is set for a run that gives the program the trace pending
	// before a STEP's instruction, and traceDone when that run has done so;
	// ownsNext says the program is stopped at a breakpoint or a step, so
	// the next instruction it runs is the debugger's own (traced.go).
	stepTrace, traceDone bool
	ownsNext             bool

	// output is SET OUTPUT's and SET LOG's (dbglog.go); procDepth counts
	// the @ procedures being read (dbginput.go), whose lines aren't the
	// debugger's input.
	output    outputSettings
	procDepth int

	// pendingEcho is the VERIFY echo of the @ procedure line being run,
	// until the command's first output shows it (dbginput.go).
	pendingEcho string

	// severeHeld says the program is stopped at a break on an unhandled
	// severe condition, which it continues when it goes on (image.go's
	// confromexc).
	severeHeld bool

	// running counts the runs in progress. It is more than one when a run
	// starts another from inside itself: the console's condition handling
	// calls a VMS condition handler while the faulting program's run is
	// still going. Only the outermost run opens or closes the session.
	running int

	// interrupted is set when Ctrl-C (cpu.ErrAttention) stopped the
	// outermost run in progress (reportStop). Start then opens no session
	// for a run the console started.
	interrupted bool

	// imageDebug is true while an image RUN loaded is running under the
	// debugger (startImage) and hasn't exited. It is what makes the
	// debugger break on an unhandled condition and report the image's
	// exit; a plain GO of other code does neither.
	imageDebug bool

	// imageExited is true once that image has exited: GO and STEP then
	// have no program to run (requireProgram) until the next RUN.
	imageExited bool

	// unhandled is a condition no handler continued, set by onUnhandled
	// while the machine runs and taken by the run loop at the next
	// instruction boundary (unhandledBreak).
	unhandled *machine.UnhandledException

	// signalled is a condition just signaled that SET BREAK/EXCEPTION
	// wants to stop at, and signalBP the breakpoint that wants it; the run
	// loop takes them at the next instruction boundary (signalBreak).
	signalled *machine.UnhandledException
	signalBP  *Breakpoint

	// pendingDo is the DO clause of the breakpoint that just stopped the
	// program. Start runs it once the debugger is at its prompt.
	pendingDo string

	// symbolic and operands are SET MODE's display modes for
	// EXAMINE/INSTRUCTION: whether names come from the debug symbols, and
	// whether each operand gets an explanation. inputRadix and outputRadix
	// are SET RADIX's: the radix numbers without a prefix are typed in,
	// and the one the offsets in names are shown in. The debugger's own
	// radix is separate from the console's (Decision 8). languageRadix is
	// the radix the image's language starts them at, which CANCEL RADIX
	// goes back to (languageRadixOf).
	symbolic      bool
	modes         displayModes
	operands      machine.OperandsMode
	inputRadix    int
	outputRadix   int
	languageRadix int

	// language is what SET LANGUAGE set, "" if it hasn't been.
	language string

	// defaultType is SET TYPE's type for locations the program's symbols
	// don't type, nil for the default, a longword; overrideType is SET
	// TYPE/OVERRIDE's type for every location, nil for none (types.go).
	defaultType  *dataType
	overrideType *dataType

	// curval is %CURVAL, the value last shown or stored, and exception the
	// current exception, the one the program last stopped for, which the
	// %EXC_ symbols describe (builtins.go). A run clears exception.
	curval    currentValue
	exception *machine.UnhandledException

	// numericNames is set while an EXAMINE/NOSYMBOLIC runs: its
	// locations are named by their addresses (data.go).
	numericNames bool

	// examined is where EXAMINE last looked (data.go): what "EXAMINE" with
	// no location, "." and "^" are relative to.
	examined examineState

	// symbolsSet are the modules whose symbols are "set" (SET MODULE,
	// program.go), which SHOW MODULE reports and a SHOW SYMBOL without IN
	// searches. nil until first needed or until an image starts.
	symbolsSet map[*dbgsym.Module]bool

	// inputs are the files of commands being read, innermost last:
	// DBG$INPUT's and @'s (dbginput.go). HELP reads its responses from the
	// innermost, or, when there is none, as the console reads them.
	inputs []*inputSource

	// scope is SET SCOPE's list, or the default list and its current
	// level (scope.go).
	scope scopeState

	// active is true while a session is in progress, which is whether
	// the prompt is "DBG> " and command lines come here.
	active bool

	// sysDebug is true while the session is SYSDEBUG's, the machine
	// debugger's: its machine commands are taken, its HELP is the
	// library's SYSDEBUG module, and its prompt is SYSDBG>. Set as a
	// session opens (start), from the activation.
	sysDebug bool
}

// Console is what the debugger needs of the console it is installed in
// (internal/console's Console): the machine it debugs, and the console's
// command line, for @file's lines and for naming a console command typed
// at DBG>.
type Console interface {
	// DebugMachine is the machine the debugger works on.
	DebugMachine() *machine.Machine

	// ConsoleDispatch is the console's routing of a command line to
	// whichever grammar is current (the debugger's, or the console's once
	// a line ends the session), or nil when the console has none.
	ConsoleDispatch() func(line string) error

	// IsConsoleVerb reports whether word is one of the console's verbs.
	IsConsoleVerb(word string) bool

	// ReadDebuggerFile reads a debugger command file (@file, DBG$INPUT's
	// file), found as DCL finds a command procedure, and returns its full
	// name and lines.
	ReadDebuggerFile(file string) (string, []string, error)

	// DebuggerInput is the file the logical name DBG$INPUT names, and
	// false when it names none (or a terminal).
	DebuggerInput() (string, bool)

	// CreateDebuggerLog creates SET LOG's file, a text file, and returns
	// it with its full name.
	CreateDebuggerLog(file string) (io.WriteCloser, string, error)

	// DebuggerHelp is the help library HELP reads: the file the logical
	// name DBG$HELP names, else SYS$HELP:DBG$HELP.HLB, or govax's own copy
	// of it.
	DebuggerHelp() (help.Library, error)

	// ReadDebuggerReply reads a response to one of HELP's prompts when no
	// file of the debugger's own is being read: SYS$INPUT's next record (a
	// command procedure's data line), or a line typed at the terminal
	// after the prompt. ok is false at the end of the input or a Ctrl/Z.
	ReadDebuggerReply(prompt string) (line string, ok bool)
}

// New returns the machine debugger for the console c's machine, with its
// commands bound to grammar g (parsed from debug.dcl).
func New(front Console, g *dcl.Grammar) *Debugger {
	return NewSession(front, g, MachineTarget(front.DebugMachine()))
}

// NewSession returns a debugger session on target t, with its commands
// bound to a copy of grammar g of its own (so that another session's
// bindings don't replace its), and its hooks the machine's for t's
// process.
func NewSession(front Console, g *dcl.Grammar, t Target) *Debugger {
	c := front.DebugMachine()
	d := &Debugger{
		Machine: c, Console: front, target: t, StepMode: StepOver,
		symbolic: machine.SymbolicDefault(), inputRadix: 16, outputRadix: 16,
		languageRadix: 16, modes: defaultDisplayModes(),
	}
	d.Dispatcher = newDispatcher(d, g.WithOwnHandlers())
	d.output.terminal = true
	d.installOutput()
	c.SetDebugHooks(t.Process(), &machine.DebugHooks{
		OnUnhandled: d.onUnhandled,
		OnSignal:    d.onSignal,
		Builtins:    d.builtinSymbol,
		Register:    d.scopeRegister,
		Scoped:      d.scopedName,
		Names:       d.compilerName,
		Image:       func() string { return d.imageName },
	})

	return d
}

// Target is what the session works on.
func (d *Debugger) Target() Target { return d.target }

// system reports whether the session's target is the machine, whose
// commands only it has.
func (d *Debugger) system() bool { return d.target.System() }

// Install creates a debugger for front, as New does, and makes it the one
// the console starts. cmd/govax calls it once at start-up. The debugger
// is returned for the caller that wants it (a test).
//
// It also makes the machine's maker of process debuggers
// (machine.Machine.NewProcessDebugger): each process with a command
// interpreter gets a session of its own on a process target, bound to
// the same grammar.
func Install(front Console, g *dcl.Grammar) *Debugger {
	d := New(front, g)
	d.Machine.Debugger = d
	d.Machine.NewProcessDebugger = func(host machine.ProcessDebugHost) machine.Debugger {
		return NewSession(front, g, ProcessTarget(d.Machine, host))
	}

	return d
}

// Active reports whether a session is in progress.
func (d *Debugger) Active() bool { return d.active }

// SysDebug reports whether the session is SYSDEBUG's, the machine
// debugger's, with the machine's commands (classes.go).
func (d *Debugger) SysDebug() bool { return d.sysDebug }

// Prompt is the session's prompt: SYSDBG> for SYSDEBUG's, else DBG>.
func (d *Debugger) Prompt() string {
	if d.sysDebug {
		return SysDebugPrompt
	}

	return Prompt
}

// Start begins a session, or runs what the activation names under the
// debugger (docs/planning/PHASE-42 - debugger package.md, Decision 2).
//
//   - ActivateAttach just opens the session: the DBG> prompt on the
//     machine as it stands.
//   - GO, CALL, and STEP run the program. A run the debugger *stopped* (a
//     breakpoint, a completed STEP) opens a session if there was none,
//     and the DBG> prompt appears. A run that *ended* (a HALT, the
//     CALLed routine's return) leaves no session behind if it opened none,
//     so GO at the console that halts returns to VAX>. Ctrl-C returns to
//     the command line that started the run: a run the console started
//     (RUN, GO) opens no session, as VMS's DCL takes the CTRL/C and its
//     prompt comes back. A session that was open when the run started
//     stays open either way, until EXIT.
func (d *Debugger) Start(a machine.Activation) error {
	// The names its expressions know, and the images it reports, are this
	// session's.
	defer d.Machine.FocusDebugger(d.target.Process())()

	err := d.start(a)

	// An image's session reads DBG$INPUT's commands, if it names a file,
	// before RUN is over (dbginput.go); once the run that opened the
	// session is over, so that a GO among them is a run of its own.
	if err == nil && a.Kind == machine.ActivateImage && d.active && d.running == 0 {
		if name, ok := d.Console.DebuggerInput(); ok {
			d.readInput(name)
		}
	}

	return err
}

// start is Start but for DBG$INPUT.
func (d *Debugger) start(a machine.Activation) error {
	// A procedure's GO, STEP, or CALL is echoed before the program runs,
	// so the echo precedes the program's own output.
	d.flushEcho()

	// A session that DEBUG, RUN/DEBUG, or DEBUG after Ctrl/Y opens is
	// the VMS debugger's, and one SYSDEBUG opens the machine debugger's.
	// A session a run's stop opens is the VMS debugger's too: End made it
	// so when the last session ended.
	if !d.active && (a.Kind == machine.ActivateAttach || a.Kind == machine.ActivateImage ||
		a.Kind == machine.ActivateResume) {
		d.sysDebug = a.SysDebug
	}

	switch a.Kind {
	case machine.ActivateAttach:
		d.active = true

		return nil

	case machine.ActivateResume:
		d.resumeImage()

		return nil
	}

	nested := d.running > 0

	// A run stopped in another process left the CPU there; the session
	// runs its own (Target.TakeCPU). A nested run is in whatever process
	// its outer run is.
	if !nested {
		if err := d.target.TakeCPU(); err != nil {
			return err
		}
	}

	d.running++

	if !nested {
		d.interrupted = false

		// The current exception is the last one the program stopped for,
		// until it runs again.
		d.exception = nil
	}

	defer func() { d.running-- }()

	var (
		outcome runOutcome
		err     error
	)

	switch a.Kind {
	case machine.ActivateGo:
		outcome, err = d.goRun(a.Addr)

	case machine.ActivateCall:
		outcome, err = d.callRun(*a.Addr, a.Step, a.Args, a.Command)

	case machine.ActivateImage:
		outcome, err = d.startImage(a)

	case machine.ActivateStep:
		var req stepRequest

		if req, err = d.buildStepRequest(a); err != nil {
			return err
		}

		outcome, err = d.stepRun(a.Addr, req)
	}

	// A run started inside another one (a condition handler) is a
	// subroutine of that run; only the outermost one decides whether the
	// session opens.
	if !nested && outcome == runStopped && err == nil && !(d.interrupted && !d.active) {
		d.active = true

		d.runDo()
	}

	return err
}

// Dispatch parses and runs one line of debugger command, as the console's
// Dispatch does for the console's.
func (d *Debugger) Dispatch(line string) error {
	// A command read from the debugger's input, not an @ procedure's, is
	// logged as it was read (dbglog.go).
	if d.procDepth == 0 {
		d.logInput(line)
	}

	// The names its expressions know are this session's.
	defer d.Machine.FocusDebugger(d.target.Process())()

	return d.Dispatcher.Dispatch(line)
}

// End ends the session: the prompt and the command lines go back to the
// console. EXIT and QUIT call it.
func (d *Debugger) End() { d.active, d.sysDebug = false, false }

// NewImage forgets what the debugger kept from the image before, when RUN
// starts another (machine.Debugger). A VMS image gets a debugger of its
// own, so an earlier session's eventpoints (breakpoints of every kind,
// SET BREAK/FAULT's in the engine, tracepoints, watchpoints), SET STEP's
// defaults, a STEP/RETURN or condition it was waiting on, and the
// modules and locations it was looking at all go. What only changes how
// things are shown (SET MODE, SET RADIX, SET TYPE) stays.
func (d *Debugger) NewImage() {
	if d.running > 0 {
		// RUN from inside a run (a program's XFC$CONSOLE_CMD): a STEP in
		// progress keeps the breakpoints it armed for itself, as CANCEL
		// BREAK/ALL does.
		d.Breakpoints = slices.DeleteFunc(d.Breakpoints, func(bp *Breakpoint) bool { return !bp.Step && !bp.Quiet })
	} else {
		d.Breakpoints = nil
	}

	d.Tracepoints = nil
	d.Watchpoints = nil
	d.InstructionBreakpoints = nil
	d.openCalls = nil

	// SET BREAK/FAULT's are the engine's, the machine debugger's alone.
	if d.system() {
		d.Machine.Engine.ClearFaultBreakpoints()
	}

	d.StepMode = StepOver
	d.stepDefaults = stepSettings{}
	d.pendingReturns = nil

	d.imageDebug = false
	d.imageExited = false
	d.unhandled = nil
	d.severeHeld, d.ownsNext = false, false
	d.closeLog()
	d.output = outputSettings{terminal: true}
	d.signalled, d.signalBP = nil, nil
	d.pendingDo = ""
	d.exception = nil

	d.symbolsSet = nil
	d.scope = scopeState{}
	d.lastSource.module = nil
	d.examined = examineState{}
	d.curval = currentValue{}
}

// firstWord returns the first word of a command line, the part up to a
// blank or a qualifier's slash.
func firstWord(line string) string {
	line = strings.TrimSpace(line)
	if i := strings.IndexAny(line, " \t/"); i >= 0 {
		return line[:i]
	}

	return line
}
