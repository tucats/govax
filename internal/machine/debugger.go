package machine

// The console and the debugger are two front ends to one machine
// (docs/planning/PHASE-42 - debugger package.md). The console is the VMS command
// line (SET DEFAULT, MACRO, LINK, RUN, ...); the debugger, in
// internal/debugger, is the machine debugger modeled on the VMS debugger
// (EXAMINE, STEP, SET BREAK, ...), with its own grammar and its own "DBG> "
// prompt.
//
// The debugger imports this package (it needs the engine, the memory, the
// symbol tables, and the expression evaluator), so this package can't
// import it back. Instead the console holds the debugger through the
// small interface below, and cmd/govax installs the real one.

// ActivationKind says what is starting a debugger session.
type ActivationKind int

const (
	// ActivateAttach starts a session on the machine as it stands, with
	// nothing running: the console's DEBUG command. It is the counterpart
	// of typing Ctrl/Y and then DEBUG at a VMS process.
	ActivateAttach ActivationKind = iota

	// ActivateGo runs the program from Activation.Addr (or the current PC):
	// the console's GO and EXECUTE.
	ActivateGo

	// ActivateCall runs the routine at Activation.Addr with Args: the
	// console's CALL, and the console's own internal calls (RUN's
	// IMAGE$INIT driver, a VMS condition handler).
	ActivateCall

	// ActivateStep executes one STEP from Activation.Addr (or the current
	// PC) in Activation.StepMode.
	ActivateStep

	// ActivateImage runs an image RUN has loaded, under the debugger:
	// Activation.Addr is the driver that calls the image (and its shareable
	// images' initialization routines), and the debugger stops the program
	// at Activation.StopAt, the first instruction of the image's main
	// routine, before any of it runs. It is RUN/DEBUG, and RUN of an image
	// linked /DEBUG.
	ActivateImage

	// ActivateResume brings an image already running under the session:
	// a process's image that a Ctrl/Y interrupted, which DEBUG at the
	// Ctrl/Y level hands to the process's debugger (DEBUG/RESUME in the
	// DCL Dictionary). Nothing runs; the session opens with the image
	// stopped where it was, at its PC.
	ActivateResume
)

// Activation describes what is starting a debugger session. Later
// subtasks of docs/planning/PHASE-42 - debugger package.md add the other ways
// in (RUN of a debug image) and what each needs.
type Activation struct {
	Kind ActivationKind

	// SysDebug, on an ActivateAttach, opens the machine debugger's
	// session, SYSDEBUG's (docs/planning/PHASE-149 - debugger in any
	// process.md): the machine's commands, their help, and the SYSDBG>
	// prompt. Every other session is DEBUG's, the VMS debugger's
	// commands alone, in single-user govax too.
	SysDebug bool

	// Addr is where a GO or STEP starts (nil: at the current PC), or the
	// routine a CALL invokes.
	Addr *uint32

	// Args are a CALL's arguments, in order.
	Args []uint32

	// Step, on a CALL, runs only the routine's first instruction and stops
	// (CALL/STEP).
	Step bool

	// Command, on a CALL, says it is the debugger's CALL command, which
	// says what the routine returned (not RUN's driver, a condition
	// handler, or the call SPAWN and ATTACH make).
	Command bool

	// StepMode is a STEP's mode word (INTO, OVER, or RETURN); empty means
	// the debugger's own default (SET STEP).
	StepMode string

	// The rest of a STEP's request (the debugger's STEP command; the
	// console's own STEP leaves them zero). Each empty or nil value means
	// "the debugger's default" (SET STEP).
	//
	// StepUnit is "LINE" or "INSTRUCTION": how far one step goes. StepClass
	// is "BRANCH" or "CALL": step to the next instruction of that class
	// instead. StepSilent and StepSource turn the report and the source
	// line on or off for this STEP. Count is how many steps to take (zero
	// is one).
	StepUnit, StepClass string
	StepSilent          *bool
	StepSource          *bool
	Count               int

	// StopAt is where an ActivateImage run first stops: the main routine's
	// first instruction after its entry mask (a VAX routine begins with a
	// 16-bit mask saying which registers it saves, which isn't code).
	StopAt *uint32

	// Module and Language name the module the image's main routine is in,
	// and its source language, for the debugger's start-up message
	// (%DEBUG-I-INITIAL).
	Module, Language string
}

// UnhandledException describes a condition that no condition handler
// continued, at the moment VMS's catch-all handler is about to deal with it
// (ending the image, for a severe one). The debugger is told so that it can
// stop the program there, as the VMS debugger does.
type UnhandledException struct {
	// Condition is the condition value, such as SS$_ACCVIO.
	Condition uint32

	// PC is where the condition happened. Preceding says that PC is the
	// instruction *after* the one that signaled it (a call of LIB$SIGNAL),
	// not the one that raised it (a hardware fault).
	PC        uint32
	Preceding bool

	// Stop is true for a LIB$STOP, which can't be continued.
	Stop bool

	// Message is the condition's message, a line for each message in its
	// signal array, with the $FAO parameters filled in, as the catch-all
	// shows it.
	Message []string
}

// Debugger is what the console asks of the debugger. internal/debugger
// implements it and cmd/govax installs it in Console.Debugger.
type Debugger interface {
	// Start begins a session, or runs the program the activation names
	// under the debugger. It returns when the run has ended, or when the
	// debugger has stopped it and is waiting for commands. A run that ended
	// by itself (a HALT, a CALLed routine's return) closes the session it
	// opened; a stop leaves the session open, and the prompt "DBG> ".
	Start(a Activation) error

	// Active reports whether a session is in progress, which is whether
	// the prompt is "DBG> " and command lines go to Dispatch.
	Active() bool

	// Dispatch runs one line of debugger command.
	Dispatch(line string) error

	// NewImage is RUN's notice that a new image is about to start. On VMS
	// each image gets a debugger of its own, so nothing an earlier
	// session set (breakpoints, tracepoints, watchpoints, SET STEP's
	// defaults, a STEP or exception it was waiting on) may change how
	// the new image runs; the debugger forgets it all here.
	NewImage()
}

// DebuggerPrompt is the prompt of the debugger session in progress:
// "SYSDBG> " for SYSDEBUG's, else the VMS debugger's "DBG> ".
func (m *Machine) DebuggerPrompt() string {
	if p, ok := m.Debugger.(interface{ Prompt() string }); ok {
		return p.Prompt()
	}

	return "DBG> "
}

// InDebugger reports whether a debugger session is in progress, for the
// front end's choice of prompt and grammar.
func (m *Machine) InDebugger() bool {
	return m.Debugger != nil && m.Debugger.Active()
}

// DebuggingImage reports whether a debugger session is in progress with
// process 1's image under it: RUN/DEBUG's session, or one that DEBUG at
// the Ctrl/Y level began.
func (m *Machine) DebuggingImage() bool {
	return m.InDebugger() && m.ImageActive()
}
