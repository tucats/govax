package dclshell

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/dclcmd"
	"github.com/tucats/govax/internal/lnm"
	"github.com/tucats/govax/internal/machine"
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// The subprocess CLI (docs/planning/PHASE-48 - LIB_SPAWN.md, Decision 8 in
// docs/planning/PHASE-43 - processes.md; since docs/planning/PHASE-50's subtask
// 19, the console's whole DCL).
//
// A process LIB$SPAWN creates, or $CREPRC creates to run LOGINOUT.EXE,
// runs a command interpreter rather than one image. On VMS that is DCL;
// in govax it is the console's own DCL: the same grammar, the same
// commands, command procedures with their levels, symbols, statuses, IF
// and GOTO, OPEN and READ, and so on, each process with its own DCL
// state (its symbols, $STATUS, command levels, default directory,
// logical names, open files). Only the commands that work the machine
// itself (DEBUG, ASM, INITIALIZE/VAX, VMINIT, ...) are process 1's
// (processOneCommands). A line may start with "$"; with LOGOUT, EXIT
// at its command level 0, or the end of its input, the process logs out.
//
// # How it runs
//
// The CLI is Go, but it runs in the process, from a few instructions in
// S0 (the "CLI stub"), which the process's startup enters in supervisor
// mode on the supervisor stack, as VMS's DCL runs
// (docs/planning/PHASE-210 - DCL in supervisor mode.md):
//
//	stub:   .WORD   0
//	loop:   MOVL    #cliShimCode, R0
//	        XFC     #XFC$SHIM           ; EXE$CLI_COMMAND: the CLI, in Go
//	        PUSHL   R0                  ; the CLI's final status
//	        CALLS   #1, @#SYS$EXIT      ; logs out: deletes the process
//	        RET
//	args:   .LONG   0                   ; an empty argument list
//	ctrly:  .WORD   0                   ; the Ctrl/Y AST's entry mask
//	        MOVL    #cliShimCode, R0
//	        XFC     #XFC$SHIM           ; EXE$CLI_COMMAND, in the AST
//	        RET                         ; to the AST exit
//	term:   .WORD   0                   ; the termination handler's
//	        MOVL    #cliShimCode, R0
//	        XFC     #XFC$SHIM           ; EXE$CLI_COMMAND: the image ended
//	        RET                         ; (not reached)
//	chms:   MOVL    #cliShimCode, R0    ; the change mode handler: a trap
//	        XFC     #XFC$SHIM           ; EXE$CLI_COMMAND: a CHMS
//	        ADDL2   #4, SP              ; the change mode code
//	        REI                         ; to the image
//
// The loop has no call frame: it runs with FP 0 and the stack pointer at
// a value the CLI knows (cliStackBase), so nothing has to be kept for it
// while an image runs and nothing put back afterwards. The shim does
// nothing for an XFC in any mode but supervisor, which only the stub's
// own instructions run in: an image can execute the same two
// instructions, and gets SS$_NOPRIV.
//
// The interpreter itself runs on a goroutine of its own (runInterpreter),
// which takes turns with the engine: the shim hands it the CPU (resume),
// and waits until it hands it back (a cliYield), so only one of the two
// ever runs. While the interpreter runs, the console's Shell is the
// process's (run), and the engine is stopped in the shim. The
// interpreter hands the CPU back when it must wait (for a command line
// that hasn't come yet, from the terminal or a mailbox, or a WAIT's
// time: the shim returns corevms.ErrWait, the process waits in the
// scheduler, and the XFC runs again later), when a command is done (the
// shim yields, so the other processes have their turn; dcllend.go), when
// a command runs an image, and when it logs out.
//
// An image a command runs (RUN, MCR, a foreign command; subprocessRun)
// is activated in the process's P0. The shim declares the CLI's
// termination handler, a supervisor-mode exit handler whose routine is
// the stub's term (declareTermination), and asks the engine to start the
// image (corevms.CallRequest's Image): the CPU goes to user mode on the
// user stack with a new PSL, and the image's IMAGE$INIT driver is called
// there. The CLI's stack pointer stays in SSP. Nothing of the CLI is on
// the image's stack or in its registers.
//
// The image ends by $EXIT, its own or the driver's. $EXIT calls the
// image's exit handlers in user mode, then finds the CLI's in supervisor
// mode's list, changes to supervisor mode, and calls term there
// (corevms's exit.go). Its shim says that the image has ended
// (corevms.ErrExit, with the status), and StepMachine hands the process
// back to the CLI (endCLIImage): the image is run down, as DCL runs one
// down, and the CPU is put at the loop's MOVL in supervisor mode with a
// new PSL and the CLI's stack pointer, so the shim runs again and
// resumes the interpreter with the image's status, in the middle of the
// command (or command procedure) that ran it. An image ended some other
// way (a Ctrl/Y's STOP, the debugger, a failure of govax's own) reaches
// endCLIImage without the handler, which is then cancelled. When the
// interpreter has logged out, the shim returns its final status, and the
// stub logs out with it: a $EXIT from supervisor mode with no handler
// declared, which ends the process.
//
// # Ctrl/Y
//
// The terminal's Ctrl/Y (or Ctrl/C) goes to the process the terminal is
// attached to (corevms's Attached; dclcontroly.go). When that is a
// subprocess running an image, DCL interrupts the image as VMS's DCL
// does, with an AST of its own: HandleAttention queues the command
// interpreter's AST, a supervisor-mode AST, which the image can't hold
// back, to the stub's ctrly routine (corevms.QueueCLIAST), and when the
// process takes it, on the supervisor stack, the shim hands the interpreter the CPU with
// resumeControlY, in the middle of the command that ran the image
// (handBack). The interpreter acts on the Ctrl/Y there, by the rules a
// procedure in process 1 follows (imageInterrupted), the image paused
// beneath the AST meanwhile; it may hand the CPU back to wait, as at any
// other time. While it does, the AST is set aside
// (corevms.SetAsideCLIAST): its frame stays on the supervisor stack, but
// the process has no supervisor-mode AST active, as VMS 7.1 shows none at
// DCL's Ctrl/Y prompt (testdata/mode210's Y1). The command that ends the
// Ctrl/Y level says what becomes of the image:
//
//   - CONTINUE returns from the AST, and the image goes on
//     (yieldContinue). DEBUG returns from it too, the image going on
//     under the process's debugger (dbgprocess.go's armResumedImage).
//   - EXIT, or a command that runs another image, returns from the AST
//     too, but to the image's exit and not to where it was stopped
//     (yieldExitImage, corevms.ExitFromCLIAST): the image calls $EXIT in
//     user mode with SS$_CLIFRCEXT, so its exit handlers are called, and
//     the search comes inward to the CLI's termination handler as for
//     any exit.
//   - STOP ends the image at once, with no exit handler called
//     (yieldEndImage: ErrExit from the AST's shim).
//
// # A CHMS
//
// A CHMS is the architecture's way from user mode into supervisor mode,
// and on VMS it is how an image's callbacks reach DCL: DCL declares a
// change mode handler for supervisor mode, and the trap brings the
// image's PC and PSL to it on the supervisor stack. The stub declares
// one here too (chms; corevms.SetChangeModeHandler), so a CHMS that an
// image executes comes to the shim in supervisor mode, with the trap's
// frame (the change mode code, the PC, the PSL) on the supervisor stack
// and nothing of the interpreter's on the image's.
//
// One request arrives this way, LIB$PAUSE's (dclpause.go): the
// interpreter reads commands at the Ctrl/Y level with the image stopped
// beneath the trap, as it does in the Ctrl/Y AST, and the same three
// ends apply, the handler's REI in place of the AST's return. Any other
// CHMS is answered by its code as VMS 7.1's DCL answered it
// (unrequested): CLI$_INVREQTYP in R0 for most, and the handler returns
// to the image (changeModeRequest). The callbacks that only read or
// change DCL's own state (symbols, the control keys, the command to chain
// to) stay Go in the image's own mode. They use no stack, and they read
// and write the caller's memory by the caller's mode. The rule that
// keeps the handler safe is that it reads nothing an image supplied but
// the trap's code, which the CPU wrote on the supervisor stack and which
// is only compared with constants: not a register, not memory.
//
// Either way the command that ran the image goes on as for any image
// that ended. A Ctrl/Y typed while the interpreter runs one of DCL's own
// commands (WAIT, say) is noted (interrupted), and acted on when the
// command is done.
//
// What the interpreter writes goes to the process's SYS$OUTPUT (the
// terminal, a mailbox, NL:, a file), a line at a time (cliOutput); a
// line a full mailbox can't take yet is kept, and written before the
// interpreter runs again.
//
// The CLI's DCL symbols are its own, a copy of its parent's when
// LIB$SPAWN copies them (InheritSymbols); its $STATUS is the status of
// the last command, which becomes the process's final status.
//
// LOGINOUT's CLI (a $CREPRC of LOGINOUT.EXE; corevms.CLIStartup's Login)
// logs a job in, and does two things a spawned one doesn't, as VMS's
// DCL did in testdata/mp/probe4's run: reading its commands from a file
// or a mailbox, it echoes each line as it reads it (DCL's verify, on in
// a job that isn't interactive); and when it logs out, it writes
// LOGOUT's report (corevms's LogoutReport).

// cliShimCode is the XFC$SHIM code of EXE$CLI_COMMAND, the CLI's shim.
// It's govax's own, so it takes a code no LIBRTL routine or kernel.asm
// shim uses.
const cliShimCode = 64

// The CLI stub's layout (see above): the MOVL that starts the loop, the
// empty argument list each image's driver is called with, the Ctrl/Y
// AST's routine, and the termination handler's.
const (
	cliStubLoop       = 2
	cliStubArgList    = 24
	cliStubControlY   = 28
	cliStubTerminate  = 40
	cliStubChangeMode = 52
)

// The stub's four XFC instructions, the only places the shim is entered
// from: the loop's, after its seven-byte MOVL, the Ctrl/Y routine's and
// the termination handler's, each after its entry mask and MOVL, and the
// change mode handler's, which has no entry mask.
const (
	cliStubLoopXFC       = cliStubLoop + 7
	cliStubControlYXFC   = cliStubControlY + 2 + 7
	cliStubTerminateXFC  = cliStubTerminate + 2 + 7
	cliStubChangeModeXFC = cliStubChangeMode + 7
)

// cliPauseCode is the change mode code of the CHMS that LIB$PAUSE enters
// the CLI by. The code is govax's own, and it isn't what makes a CHMS a
// pause: the handler acts only on a trap that LIB$PAUSE's own Go routine
// asked for (subprocessCLI.pauseRequested), so an image that executes a
// CHMS with this code gets the answer that any other code gets.
const cliPauseCode = 0x50

// The CLI's part of the supervisor stack. Its highest five longwords are
// the CLI's own: the exit control block of its termination handler (a
// forward link, the handler's address, an argument count of 1, and the
// address of the longword that follows, where $EXIT stores the image's
// status), which the CLI declares before each image it runs
// (declareTermination). cliStackBase, just below them, is the stack
// pointer the stub's loop runs with, the known state that VMS's DCL
// puts its stack pointer back to when an image has ended. The block is
// in memory that supervisor mode owns: an image can read it, and can't
// change it.
const (
	cliExitBlock  = corevms.SupervisorStackTop - 20
	cliExitStatus = corevms.SupervisorStackTop - 4
	cliStackBase  = cliExitBlock
)

// ssUnsupported is SS$_UNSUPPORTED, the shim's status in a process that
// has no CLI (an XFC that isn't the stub's gets SS$_NOPRIV, cliCommand); ssControlY is SS$_CONTROLY, the status of an image a
// Ctrl/Y ended at command level 0 (dclcontroly.go); cliStatusImageFNF is CLI$_IMAGEFNF, RUN's for an image
// that isn't there.
var (
	ssUnsupported     = vmsdef.Symbols["SS$_UNSUPPORTED"]
	ssControlY        = vmsdef.Symbols["SS$_CONTROLY"]
	ssCLIForcedExit   = vmsdef.Symbols["SS$_CLIFRCEXT"]
	ssAccVio          = vmsdef.Symbols["SS$_ACCVIO"]
	cliInvReqTyp      = vmsdef.LibrarySymbols["CLI$_INVREQTYP"]
	cliStatusImageFNF = vmsdef.LibrarySymbols["CLI$_IMAGEFNF"]

	// cliStatusNoTransfer is CLI$_NOTFR, RUN's for an image with no
	// transfer address, ssIdentMismatch SS$_SHRIDMISMAT, for a
	// shareable image whose ident doesn't match, and ssPrivInstall
	// SS$_PRIVINSTALL, for one a privileged image can't use.
	cliStatusNoTransfer = vmsdef.LibrarySymbols["CLI$_NOTFR"]
	ssIdentMismatch     = vmsdef.Symbols["SS$_SHRIDMISMAT"]
	ssPrivInstall       = vmsdef.Symbols["SS$_PRIVINSTALL"]
)

// processOneCommands are the console commands, by the grammar's name for
// the syntax that runs them (dcl.Result.Active), that work the machine
// itself or process 1's own session: a subprocess's DCL refuses them
// (GOVAX_NOTSUBPROC), and so does every session of a multiuser system
// (GOVAX_NOTMULTI). (SPAWN was among them until a subprocess's DCL
// could wait for its own subprocess: Phase 51's subtask 2; DEBUG until
// every process had a debugger of its own: Phase 149's subtask 4.)
var processOneCommands = map[string]bool{
	"ASM": true, "ASSEMBLE": true,
	"INITIALIZE_MEMORY": true, "INITIALIZE_VAX": true,
	"SET_QUANTUM": true,
}

// useShell makes s the console's Shell, the DCL whose commands run now,
// and returns the call that puts the one before it back.
func (c *Interpreter) useShell(s *Shell) (restore func()) {
	saved := c.Shell
	c.Shell = s

	return func() { c.Shell = saved }
}

// inSubprocess reports whether the DCL running now is a subprocess's.
func (c *Interpreter) inSubprocess() bool { return c.subCLI != nil }

// ProcessOneOnly is GOVAX_NOTSUBPROC for what (a command, or a way of
// running the machine) in a subprocess's DCL, and nil in process 1's. In
// a multiuser system it is GOVAX_NOTMULTI in every session, the operator's
// included (docs/planning/PHASE-145 - the system loop.md, Decision 6):
// each of these works the machine from a session's goroutine, which
// would stop every other user, or makes the system again, which would
// delete them.
func (c *Interpreter) ProcessOneOnly(what string) error {
	if c.Multiuser() {
		return vmserrors.New(vmserrors.GOVAX_NOTMULTI, what)
	}

	if c.inSubprocess() {
		return vmserrors.New(vmserrors.GOVAX_NOTSUBPROC, what)
	}

	return nil
}

// Multiuser reports whether the system is a multiuser one: process 1 is
// its job controller (console.BecomeJobController).
func (c *Interpreter) Multiuser() bool {
	p1 := c.machine.ProcessOne()

	return p1 != nil && p1.IsJobController()
}

// The ways the interpreter hands the CPU back to the shim (cliYield's
// kind).
const (
	yieldWait      = iota // its input isn't there yet (err): run again later
	yieldImage            // a command runs an image: call driver
	yieldLogout           // it has logged out, with status
	yieldCommand          // a command is done: let the others run (dcllend.go)
	yieldTimer            // WAIT: wait until over, due by deadline (dclwait.go)
	yieldContinue         // the Ctrl/Y AST returns: the image goes on
	yieldEndImage         // the Ctrl/Y AST ends the image, with status (STOP)
	yieldExitImage        // the Ctrl/Y AST returns to the image's exit (EXIT)
	yieldHold             // the system shuts down: wait to be deleted (shutdown.go)
	yieldOffload          // a command's work runs offloaded: wait until over (offload.go)
	yieldDebugStep        // a debugger session runs the image's next instruction (dbgprocess.go)
)

// The ways the shim hands the interpreter the CPU (its resume's kind).
type resumeKind int

const (
	resumeGo       resumeKind = iota // go on from where it handed the CPU back
	resumeAbort                      // its process has been deleted: unwind
	resumeControlY                   // the Ctrl/Y AST: act on a Ctrl/Y
)

// The states of a CLI's Ctrl/Y AST (subprocessCLI.controlYAST).
const (
	astNone    = iota // none queued
	astQueued         // queued, not yet taken by the process
	astRunning        // the process is in it
)

// cliYield is what the interpreter asks of the shim when it hands the
// CPU back.
type cliYield struct {
	kind     int
	err      error
	driver   uint32
	status   uint32
	over     func() bool
	deadline uint64

	// timer says a yieldTimer is the WAIT command's own wait, which
	// holds a timer queue entry of the job's (corevms's TimerWait).
	timer bool
}

// errCLIAborted is the panic that unwinds an interpreter whose process
// was deleted while it waited for its turn.
var errCLIAborted = errors.New("command interpreter's process deleted")

// subprocessCLI is one process's CLI.
type subprocessCLI struct {
	c   *Interpreter
	env *corevms.Environment

	// shell is its DCL (shell.go), the console's while its interpreter
	// runs.
	shell *Shell

	// command is the one command LIB$SPAWN gave it to run before it
	// logs out, if hasCommand; commandDone is set once it has been read.
	command                 string
	hasCommand, commandDone bool

	// prompt is written before each command read from the terminal.
	prompt string

	// task, if set, is what the CLI does in place of reading commands:
	// SHUTDOWN NODE's countdown (nodeshutdown.go). The process logs out
	// when it returns.
	task func(cli *subprocessCLI)

	// continued is the command so far, while it goes on in the next line read
	// (nextLine).
	continued string

	// login is set for LOGINOUT's CLI (see this file's opening comment);
	// reported is set once it has written LOGOUT's report; logoutCommand
	// once a LOGOUT command has logged it out.
	login, reported, logoutCommand bool

	// logoutForm is the LOGOUT command's /BRIEF or /FULL, once
	// logoutCommand is set.
	logoutForm logoutForm

	// batch is the batch job a batch job's CLI runs (dclbatch.go).
	batch *corevms.BatchJob

	// interactive is the interactive login the CLI starts, nil for none
	// (dclsession.go).
	interactive *corevms.InteractiveLogin

	// authorized is the home and login procedure of a RUN/AUTHORIZE
	// login (corevms.CLIStartup's Authorized), nil for none; loginFile
	// is set once the CLI has run its input file as a procedure
	// (runLoginFile).
	authorized *corevms.InteractiveLogin
	loginFile  bool

	// input is its SYS$INPUT, opened at the first read.
	input corevms.CommandInput

	// stub is the address of its CLI stub.
	stub uint32

	// status is its final status, once it has logged out.
	status uint32

	// output are lines it has still to write to SYS$OUTPUT; partial is
	// the start of a line that has no newline yet.
	output  []string
	partial string

	// errPartial is the start of a line for SYS$ERROR (cliErrorOutput)
	// that has no newline yet.
	errPartial string

	// started is set once its interpreter's goroutine has started, and
	// finished once it has logged out. resume hands the goroutine the
	// CPU, and yield hands it back; yielded is the last request, not yet
	// acted on.
	started, finished bool
	resume            chan resumeKind
	yield             chan cliYield
	yielded           *cliYield

	// tooLong names the parent's symbols SPAWN didn't copy, their values
	// too long (InheritSymbols), for spawnNotice to name.
	tooLong []string

	// controlYAST is the state of its Ctrl/Y AST (astNone, astQueued,
	// astRunning; astRunning too while the interpreter reads at
	// LIB$PAUSE's prompt); abandoned is set when the AST, or a pause,
	// has ended the image.
	// interrupted says a Ctrl/Y came while one of DCL's own commands
	// ran, not yet acted on (dclcontroly.go). keyAhead says that key was
	// typed after the Return of a command line DCL hadn't read yet: it
	// is that command's, and reading the line doesn't forget it
	// (noteInterrupt, nextLine).
	controlYAST int
	abandoned   bool
	interrupted bool
	keyAhead    bool

	// astFrame is the Ctrl/Y AST's frame on the supervisor stack, set
	// aside while the interpreter acts on the Ctrl/Y
	// (corevms.SetAsideCLIAST); imageDriver is the driver of the image
	// that runs, whose last instructions an image made to exit returns
	// to.
	astFrame    uint32
	imageDriver uint32

	// pauseRequested is set by LIB$PAUSE's routine as it asks for the
	// CHMS that enters the CLI (pause), and taken by the change mode
	// handler's shim: a CHMS with no request behind it is an image's own
	// instruction, and no pause. trapFrame is the trap's frame on the
	// supervisor stack (the change mode code, the PC, the PSL) while the
	// interpreter reads commands at a pause, 0 otherwise. pauseEnded is
	// set when EXIT or STOP at a pause's prompt ended the image.
	pauseRequested bool
	trapFrame      uint32
	pauseEnded     bool

	// loginRead says the login reads a password (readLoginSecret), which
	// a Ctrl/Y ends, quietly (sessionAttention).
	loginRead bool

	// secretRead says SET PASSWORD reads a password (readSecret), which
	// a Ctrl/Y ends, the command with it, as the key interrupts VMS's
	// image (sessionAttention, subprocessAttention).
	secretRead bool

	// pausing is set for LIB$PAUSE's trap (changeModeRequest): the
	// interpreter's turn at the Ctrl/Y level is a pause, not a Ctrl/Y
	// typed.
	pausing bool

	// imageActive is set while an image a command started runs;
	// imageExit is the image's status, for the command that ran it.
	imageActive bool
	imageExit   uint32

	// commandWaiting is set while a command that stands for an image
	// waits (CommandWait); forced, when STOP/QUEUE/ENTRY has ended the
	// wait as it would end the image, with forcedStatus (StopJobImage).
	commandWaiting bool
	forced         bool
	forcedStatus   uint32

	// jobStopped is set once STOP/QUEUE/ENTRY has stopped the batch
	// job's image (StopJobImage): its logout writes no report.
	jobStopped bool

	// stopAfterImage is set by STOP/EXIT=USER_MODE (dclcontroly.go):
	// once the image it forced to exit has ended, the CLI logs out, its
	// procedures ended, with the final status SS$_ABORT.
	stopAfterImage bool

	// The process's debugger (dbgprocess.go). debug is its session, made
	// the first time; debugging is set while an image runs under it, and
	// debugState says what the session wants at the process's next
	// instruction boundary. stepResult is a step's result, handed to the
	// session with its turn; debugEnded and debugStatus say the image has
	// ended, and with what status; debugCommand is RUN's status, once
	// the session has set it (debugCommandSet). debugInterrupt is a
	// Ctrl/C typed while the image ran, which ends the step.
	// debugContext is what the session's command running now has set of
	// the machine, kept across the interpreter's turns (run).
	// inDebugSession is set while a session reads its commands
	// (debugCLIImage), whose terminal reads recall debugRecall, the
	// session's own commands, not DCL's.
	debug                     machine.Debugger
	debugging                 bool
	debugState                int
	stepResult                error
	debugEnded                bool
	debugStatus, debugCommand uint32
	debugCommandSet           bool
	debugInterrupt            bool

	// debugLead is what the session's next DBG> prompt is written
	// after, in place of a carriage return: CR LF for the session's
	// first prompt (debuggerFirstLead). readDebugLine clears it once
	// the line is read.
	debugLead string

	debugContext              machine.DebugContext
	inDebugSession            bool
	debugRecall               memoryRecall

	// debugResume is set by DEBUG at the Ctrl/Y level: when the Ctrl/Y
	// AST returns, the image it interrupted is brought under the
	// process's debugger (armResumedImage).
	debugResume bool

	// sysDebugging is set while the console session's SYSDEBUG waits for
	// its session to end (sysdebug.go): a Ctrl/C or Ctrl/Y typed at its
	// terminal then interrupts the session's run.
	sysDebugging bool
}

// cliOf returns env's CLI, made empty the first time.
func (c *Interpreter) cliOf(env *corevms.Environment) *subprocessCLI {
	if c.clis == nil {
		c.clis = map[*corevms.Environment]*subprocessCLI{}
	}

	cli := c.clis[env]
	if cli == nil {
		cli = &subprocessCLI{c: c, env: env}
		cli.shell = &Shell{RTL: env, Logicals: env.Logicals, ContainerSession: env.Session, Out: cliOutput{cli}, subCLI: cli}
		c.clis[env] = cli
	}

	return cli
}

// cliHost makes the console the System's corevms.CommandInterpreter.
type cliHost struct{ c *Interpreter }

// maxCopiedValue is the longest symbol value SPAWN copies to a
// subprocess: VMS V7.1 copied a value of 256 characters but not one of
// 1024, which it named in %DCL-W-SYMTOOLNG (testdata/lib57); where
// between it stops is unconfirmed, and govax takes DCL's 1024-byte
// command buffer, full, as too long.
const maxCopiedValue = 1023

// InheritSymbols gives child a copy of parent's DCL symbols (process
// 1's for process 1, otherwise parent's CLI's), but those whose values
// are too long to copy (maxCopiedValue), which spawnNotice names; and,
// with them, parent's SET CONTROL settings, as VMS V7.1's subprocess had
// (testdata/lib57; not its ON CONTROL_Y).
func (h cliHost) InheritSymbols(parent, child *corevms.Environment) {
	var (
		from    *dclSymbolTable
		control controlKeys
	)

	if parent == h.c.machine.ProcessOne() {
		from, control = &h.c.home.dclSymbols, h.c.home.control
	} else if cli := h.c.clis[parent]; cli != nil {
		from, control = &cli.shell.dclSymbols, cli.shell.control
	} else {
		from = &dclSymbolTable{}
	}

	cli := h.c.cliOf(child)
	symbols := from.clone()
	cli.tooLong = symbols.dropLong(maxCopiedValue)
	cli.shell.dclSymbols = symbols
	cli.shell.control = control
}

// dropLong deletes t's symbols whose values are longer than limit, and
// returns their names, in order.
func (t *dclSymbolTable) dropLong(limit int) []string {
	var names []string

	for _, table := range append([]dclSymbols{t.global}, t.levels...) {
		for name, sym := range table {
			if len(sym.value) > limit {
				names = append(names, name)
				delete(table, name)
			}
		}
	}

	slices.Sort(names)

	return names
}

// Start starts env's CLI (corevms.CommandInterpreter): it writes the
// CLI stub in a pool page of the process's own, and puts the CPU at the
// stub's loop in supervisor mode on the supervisor stack, where the
// process runs from.
func (h cliHost) Start(env *corevms.Environment, start *corevms.CLIStartup) error {
	c := h.c

	if err := c.machine.EnsureShims(); err != nil {
		return err
	}

	cli := c.cliOf(env)
	env.CLI = shellCLI{c: c, shell: cli.shell, cli: cli}
	cli.command, cli.hasCommand = start.Command, start.Command != ""
	cli.prompt = start.Prompt
	cli.login = start.Login
	cli.batch = start.Batch
	cli.interactive = start.Interactive
	cli.authorized = start.Authorized

	if cli.prompt == "" {
		cli.prompt = "$ "
	}

	// A spawned subprocess's DCL starts with its parent's verification
	// (VMS 7.3 showed a spawned procedure's lines after the parent's SET
	// VERIFY, testdata/dcl50's round 5).
	if !cli.login {
		cli.inheritVerify(env.Process.Owner)
	}

	// A waiting SPAWN has attached the terminal to it.
	c.noteControlKeys()

	exit, ok := c.machine.P1Stub(env, "SYS$EXIT")
	if !ok {
		return fmt.Errorf("console: no SYS$EXIT stub for a command interpreter")
	}

	page, err := env.AllocateS0(1, env.Process.PID, "CLI")
	if err != nil {
		return err
	}

	code := []byte{
		0x00, 0x00, // entry mask
		0xD0, 0x8F, // MOVL I^#cliShimCode, R0
		byte(cliShimCode), byte(cliShimCode >> 8), byte(cliShimCode >> 16), byte(cliShimCode >> 24),
		0x50,
		0xFC, 0x7D, // XFC #XFC$SHIM
		0xDD, 0x50, // PUSHL R0
	}
	code = append(code, machine.EncodeCalls(1, exit)...)
	code = append(code, 0x04) // RET

	for len(code) < cliStubArgList+4 {
		code = append(code, 0) // ... and the empty argument list
	}

	// The Ctrl/Y AST's routine, and then the termination handler's: for
	// each, an entry mask, the shim, and RET.
	for range 2 {
		code = append(code,
			0x00, 0x00,
			0xD0, 0x8F,
			byte(cliShimCode), byte(cliShimCode>>8), byte(cliShimCode>>16), byte(cliShimCode>>24),
			0x50,
			0xFC, 0x7D,
			0x04)
	}

	// The change mode handler: a trap enters it, so it has no entry
	// mask. The shim's answer is in R0. The handler removes the change
	// mode code from the stack and returns with REI.
	code = append(code,
		0xD0, 0x8F,
		byte(cliShimCode), byte(cliShimCode>>8), byte(cliShimCode>>16), byte(cliShimCode>>24),
		0x50,
		0xFC, 0x7D,
		0xC0, 0x04, 0x5E, // ADDL2 #4, SP
		0x02) // REI

	if err := c.machine.StoreBytesIn(env, page, code); err != nil {
		return err
	}

	cli.stub = page

	// A CHMS that an image executes comes to the CLI, as it comes to
	// VMS's DCL: the supervisor-mode change mode handler is the stub's.
	env.SetChangeModeHandler(registers.Supervisor, page+cliStubChangeMode)

	env.ResumeInterpreter(page+cliStubLoop, cliStackBase, page+cliStubArgList)

	return nil
}

// declareTermination declares the CLI's termination handler for the
// image it is about to run: a supervisor-mode exit handler, the stub's
// term routine, which the image's $EXIT calls once the image's own
// handlers have run (corevms's exit.go). VMS's DCL declares its handler
// again for each image, since a handler is used once (VAX/VMS Internals
// and Data Structures, 23.3.3). The exit control block is written anew
// each time, at the high end of the supervisor stack (cliExitBlock).
// Called in the shim, in supervisor mode.
func (cli *subprocessCLI) declareTermination() error {
	env := cli.env

	env.CancelExitHandlers(registers.Supervisor)

	block := []uint32{0, cli.stub + cliStubTerminate, 1, cliExitStatus, 0}

	for i, v := range block {
		if err := cli.c.machine.Mem.StoreLongword(cli.c.machine.CPU, cliExitBlock+uint32(4*i), v); err != nil {
			return fmt.Errorf("console: the command interpreter's exit control block can't be written at %08X: %v", cliExitBlock, err)
		}
	}

	if st := env.DeclareExitHandler(cliExitBlock); st&1 == 0 {
		return fmt.Errorf("console: the command interpreter's termination handler can't be declared: status %08X", st)
	}

	return nil
}

// inheritVerify gives the CLI the verification of its parent, the
// process whose PID is owner: process 1's (the console's own) or another
// CLI's.
func (cli *subprocessCLI) inheritVerify(owner uint32) {
	c := cli.c

	var from *Shell

	switch parent := c.clis[c.findEnvironment(owner)]; {
	case c.machine.ProcessOne() != nil && owner == c.machine.ProcessOne().Process.PID:
		from = c.home
	case parent != nil:
		from = parent.shell
	default:
		return
	}

	cli.shell.Verify, cli.shell.verifyImage, cli.shell.verifyPrefix = from.Verify, from.verifyImage, from.verifyPrefix
}

// findEnvironment returns the process whose PID is pid, nil if there is
// none.
func (c *Interpreter) findEnvironment(pid uint32) *corevms.Environment {
	if c.machine.ProcessOne() == nil {
		return nil
	}

	env, _ := c.machine.ProcessOne().FindProcess(pid)

	return env
}

// cliCommand is EXE$CLI_COMMAND, the CLI stub's shim (see this file's
// opening comment): it lets the interpreter run until it hands the CPU
// back, then does what it asks: wait, call an image, or end, returning
// the CLI's final status for the stub to log out with.
func (c *Interpreter) cliCommand(env *corevms.Environment, _ []uint32) (uint32, error) {
	cli := c.clis[env]
	if cli == nil || cli.stub == 0 {
		return ssUnsupported, nil // not a CLI's process
	}

	// The shim is the command interpreter's door, and it opens only for
	// the interpreter: its stub's instructions, in supervisor mode
	// (fromStub).
	entry, ok := cli.fromStub(c.machine.CPU.PSL(), c.machine.Engine.InstructionPC())
	if !ok {
		return ssNoPriv, nil
	}

	// The termination handler: the image's $EXIT has called it, the
	// image's own exit handlers done. The image has ended, with the
	// status $EXIT was given, and whoever steps the machine hands the
	// process back to the CLI (endCLIImage) or to the session that
	// debugs the image. Nothing returns to $EXIT.
	if entry == cliStubTerminateXFC {
		if !cli.imageActive {
			return ssNormal, nil
		}

		return env.Process.ExitStatus, corevms.ErrExit
	}

	// The change mode handler: an image's CHMS. Only LIB$PAUSE's is a
	// request (changeModeRequest); any other is answered at once, and the
	// handler returns to the image.
	paused := false

	if entry == cliStubChangeModeXFC && cli.trapFrame == 0 {
		answer, pause := cli.changeModeRequest()
		if !pause {
			return answer, nil
		}

		paused = true
	}

	for {
		// What the interpreter wrote goes out first, so its messages
		// come before the image it starts; a full mailbox makes the
		// shim wait here and come back.
		if err := cli.flush(); err != nil {
			return 0, err
		}

		y := cli.yielded
		if y == nil {
			// The Ctrl/Y AST, taken, or LIB$PAUSE's trap: the
			// interpreter acts on it (handBack). Its XFC run again
			// after a wait goes on.
			kind := resumeGo

			switch {
			case paused:
				kind, paused = resumeControlY, false

			case entry == cliStubControlYXFC && cli.controlYAST == astQueued && cli.imageActive:
				kind, cli.controlYAST = resumeControlY, astRunning

				// The AST is over as far as the process shows, while
				// DCL acts on the Ctrl/Y with the image set aside.
				cli.astFrame = env.SetAsideCLIAST()
			}

			// The interpreter is Go, so what it does until it hands
			// the CPU back (a command, a wait for a host program) is
			// not charged to the process: an image it runs is called
			// from here, after the pause.
			resume := c.machine.Engine.PauseBusy()
			y = cli.run(kind)

			resume()

			cli.yielded = y

			continue
		}

		switch y.kind {
		case yieldWait:
			cli.yielded = nil

			return 0, y.err

		case yieldCommand:
			cli.yielded = nil

			return 0, cli.env.Yield()

		case yieldTimer:
			cli.yielded = nil

			if y.timer {
				return 0, cli.env.TimerWait(y.over, y.deadline)
			}

			return 0, cli.env.WaitUntil(y.over, y.deadline)

		case yieldHold:
			// Nothing ends this wait: the shutdown deletes the process.
			cli.yielded = nil

			return 0, cli.env.WaitFor(func() bool { return false }, 0)

		case yieldOffload:
			// The work's end and its calls for the baton are the host's
			// doing: the wait is for the host, which raises the wake-up.
			cli.yielded = nil

			return 0, cli.env.WaitUntil(y.over, 0)

		case yieldImage:
			cli.yielded = nil

			if err := cli.declareTermination(); err != nil {
				return 0, err
			}

			cli.imageActive = true
			cli.imageDriver = y.driver

			// A Ctrl/C or Ctrl/Y typed since the command's line was
			// read, while DCL was still getting the image ready, was
			// only noted (sessionAttention, subprocessAttention: there
			// was no image yet to interrupt). It is the image's: the
			// terminal has echoed Interrupt for it, and the image must
			// not run on as if nothing had been typed. Its Ctrl/Y AST
			// is queued now, as it is for a key typed once the image
			// runs, and the image takes it before its first instruction.
			if cli.interrupted && cli.controlYAST == astNone {
				cli.interrupted = false
				cli.controlYAST = astQueued
				cli.env.QueueCLIAST(cli.stub + cliStubControlY)
			}

			// The image starts in user mode, on the user stack, with a
			// PSL of its own (cpu.Engine.StartImage). The CLI's stack
			// pointer stays behind, in SSP.
			return 0, &corevms.CallRequest{
				Routine: y.driver, ArgList: cli.stub + cliStubArgList,
				Image: true, Return: y.driver + corevms.ImageDriverReturn,
			}

		case yieldContinue:
			// The AST returns, by its frame, to the image where it was
			// stopped. A pause's change mode handler returns by its REI
			// to LIB$PAUSE, whose status is SS$_NORMAL.
			cli.yielded = nil
			cli.controlYAST = astNone

			if cli.trapFrame != 0 {
				cli.trapFrame = 0

				return ssNormal, nil
			}

			env.ResumeCLIAST(cli.astFrame)

			return ssNormal, nil

		case yieldExitImage:
			// The AST returns to user mode at the image driver's call
			// of $EXIT, with SS$_CLIFRCEXT: the image exits as any image
			// does, its exit handlers called, and the CLI's termination
			// handler last. Should the frame be past writing, the image
			// ends here instead, as for STOP.
			cli.yielded = nil
			cli.controlYAST = astNone
			cli.abandoned = true

			exit := cli.imageDriver + corevms.ImageDriverReturn

			// At a pause, it is the change mode handler's REI that
			// returns there, and the status is the shim's own R0.
			if frame := cli.trapFrame; frame != 0 {
				cli.trapFrame = 0

				if err := env.ExitFromChangeMode(frame, exit); err != nil {
					return y.status, corevms.ErrExit
				}

				return ssCLIForcedExit, nil
			}

			if err := env.ExitFromCLIAST(cli.astFrame, exit, ssCLIForcedExit); err != nil {
				return y.status, corevms.ErrExit
			}

			return ssNormal, nil

		case yieldEndImage:
			// The image ends here, in the AST (corevms.ErrExit, with no
			// exit handler called); StepMachine then hands the process
			// back to the CLI (endCLIImage), which abandons the AST's
			// frame on the supervisor stack with the image.
			cli.yielded = nil
			cli.controlYAST = astNone
			cli.abandoned = true
			cli.trapFrame = 0

			return y.status, corevms.ErrExit
		}

		// Logged out: LOGINOUT's report, or a spawned process's one line
		// for LOGOUT (VMS 7.3, testdata/mp/probe4 and probe5), then the
		// final status.
		switch {
		// A batch job STOP/QUEUE/ENTRY stopped, its image made to exit
		// and its procedure gone on to its end, writes no report: VMS
		// 7.1's log ended at the procedure's EXIT (testdata/mnt191's
		// H02 and H07), as a job deleted at its DCL ends where it was
		// (testdata/bat98's case 178).
		case cli.login && !cli.reported && cli.batch != nil && cli.jobStopped:
			cli.reported = true

			continue
		case cli.login && !cli.reported && cli.batch != nil:
			cli.reported = true
			cli.output = append(cli.output, cli.env.LogoutReport(false, cli.logoutForm.full(false))...)

			continue

		// An input file run as a procedure ends with the report in a
		// detached process, at its end or a LOGOUT, and in a subprocess
		// only at a LOGOUT: VMS 7.1's RUN subprocess of LOGINOUT wrote
		// none at its file's end (the phase 174 probe's L05), its $CREPRC
		// subprocess one after LOGOUT (testdata/mp/probe4).
		case cli.login && !cli.reported && cli.loginFile && (cli.env.Process.Owner == 0 || cli.logoutCommand):
			cli.reported = true
			cli.output = append(cli.output, cli.env.LogoutReport(false, cli.logoutForm.full(false))...)

			continue

		case cli.login && !cli.reported && cli.input != nil:
			cli.reported = true
			interactive := cli.input.Interactive()
			cli.output = append(cli.output, cli.env.LogoutReport(interactive, cli.logoutForm.full(interactive))...)

			continue

		case !cli.login && cli.logoutCommand && !cli.reported:
			cli.reported = true
			cli.output = append(cli.output, cli.env.SubprocessLogout(cli.logoutForm == logoutFull)...)

			continue
		}

		return y.status, nil
	}
}

// fromStub reports whether the XFC that entered the shim, at pc with the
// CPU's PSL psl, is the CLI stub's own, and which of its four it is, as
// an offset in the stub (cliStubLoopXFC and the others).
//
// The shim is the command interpreter's door, and it must open only for
// the interpreter. An XFC with the shim's code in R0 is two instructions
// that any program can execute. An image that did so was once taken for
// the stub: the shim handed the interpreter the CPU, the interpreter,
// which was waiting for its image to end, concluded that it had, and DCL
// carried out the next command with the image still active and never run
// down (docs/planning/PHASE-210 - DCL in supervisor mode.md, F1).
//
// The PSL says who executed it. The stub runs in supervisor mode, and
// nothing that an image does puts its own code there: a mode is entered
// from outside only through that mode's own handlers (CHMS, an AST),
// which are the interpreter's. So an XFC in any other mode is refused,
// with SS$_NOPRIV, and nothing of the interpreter's changes. The address
// is asked as well, since it says which of the stub's entries this is;
// the stub's page is S0's, which no mode but kernel can write.
func (cli *subprocessCLI) fromStub(psl registers.PSL, pc uint32) (entry uint32, ok bool) {
	if psl.CurMod() != registers.Supervisor || psl.IS() {
		return 0, false
	}

	switch entry = pc - cli.stub; entry {
	case cliStubLoopXFC, cliStubControlYXFC, cliStubTerminateXFC, cliStubChangeModeXFC:
		return entry, true
	}

	return 0, false
}

// changeModeRequest is the first thing the change mode handler's shim
// does with a CHMS: it says whether the trap is LIB$PAUSE's, and so a
// pause for the interpreter to act on, or gives the answer that the
// handler returns to the image with.
//
// On VMS, a CHMS from an image reaches DCL's change mode handler, which
// takes the trap for a request of the callback routines. VMS 7.1
// answered a CHMS that a program executed with CLI$_INVREQTYP in R0,
// "invalid request type", and the program went on at its next
// instruction (testdata/mode210's C1 and C4). Here the one request is
// LIB$PAUSE's, and what marks it is not in the image's reach: its Go
// routine sets pauseRequested in the same instruction that takes the
// trap. Any other CHMS gets VMS's answer for its code (unrequested).
// Nothing that the image has in its registers or its memory is read.
func (cli *subprocessCLI) changeModeRequest() (answer uint32, pause bool) {
	requested := cli.pauseRequested
	cli.pauseRequested = false

	switch {
	case !requested:
		return cli.unrequested(), false

	case !cli.imageActive, cli.controlYAST != astNone:
		// A Ctrl/Y came between LIB$PAUSE's instruction and this one:
		// its AST reads the Ctrl/Y level itself, once the process takes
		// it, and the pause does nothing.
		return ssNormal, false
	}

	cli.controlYAST = astRunning
	cli.pausing = true
	cli.trapFrame = cli.c.machine.CPU.GPR(registers.SP)

	return 0, true
}

// unrequested is the answer to a CHMS that a program executed itself: the
// status that the handler returns to the program with in R0. It goes by
// the trap's code, as VMS 7.1's DCL answered nine codes
// (testdata/svc211's C cases, each in a subprocess):
//
//   - Codes 2, 3, and 4 came back with SS$_ACCVIO in R0. They look like
//     requests that DCL knows and that take an argument, which the probe
//     didn't supply.
//   - Code 1 didn't come back: the program wrote nothing more, nothing
//     was reported, and the subprocess went on to its end. Here the
//     image exits with SS$_NORMAL, the handler's REI returning to the
//     image driver's call of $EXIT as it does for EXIT at a pause.
//     Unconfirmed: that VMS's image exited (and its exit handlers were
//     called) and wasn't simply ended, and its status.
//   - Any other code (0, ^X1234, ^X7FFF, ^X8000, ^XFFFF) came back with
//     CLI$_INVREQTYP.
//
// The code is the longword at the top of the supervisor stack, which
// the CHMS instruction put there, its operand's low word with the sign
// extended. It is compared with constants and used for nothing else;
// what the image has in its registers and its memory is still not read.
func (cli *subprocessCLI) unrequested() uint32 {
	env := cli.env
	frame := cli.c.machine.CPU.GPR(registers.SP)

	code, err := env.Memory().LoadLongword(env.CPU(), frame)
	if err != nil {
		return cliInvReqTyp
	}

	switch {
	case code == 1 && cli.imageActive:
		if env.ExitFromChangeMode(frame, cli.imageDriver+corevms.ImageDriverReturn) != nil {
			return cliInvReqTyp
		}

		return ssNormal

	case code >= 2 && code <= 4:
		return ssAccVio
	}

	return cliInvReqTyp
}

// run hands the interpreter the CPU (kind says why), starting it the
// first time, with the process's Shell the console's, and returns what it
// asks for when it hands the CPU back.
func (cli *subprocessCLI) run(kind resumeKind) *cliYield {
	c := cli.c

	if cli.finished {
		return &cliYield{kind: yieldLogout, status: cli.status}
	}

	defer c.useShell(cli.shell)()

	// What a debugger command of this process's set of the machine is
	// this process's alone (machine.DebugContext).
	prev := c.machine.SwapDebugContext(cli.debugContext)
	defer func() { cli.debugContext = c.machine.SwapDebugContext(prev) }()

	if !cli.started {
		cli.started = true
		cli.resume = make(chan resumeKind)
		cli.yield = make(chan cliYield)

		go cli.runInterpreter()
	}

	cli.resume <- kind
	y := <-cli.yield

	return &y
}

// handBack hands the CPU back to the shim with y, and waits for its next
// turn; it unwinds the interpreter (errCLIAborted) if the process has
// been deleted meanwhile. A turn that is the Ctrl/Y AST, which comes
// only while an image runs (y is yieldImage), is the interpreter's to
// act on here (imageInterrupted), after which the AST ends, and handBack
// waits again, for the image's end. Called on the interpreter's
// goroutine.
func (cli *subprocessCLI) handBack(y cliYield) {
	for {
		cli.yield <- y

		switch <-cli.resume {
		case resumeAbort:
			panic(errCLIAborted)

		case resumeControlY:
			y = cli.c.imageInterrupted(cli)

			// DEBUG at the Ctrl/Y level: the image goes on under the
			// process's debugger (dbgprocess.go).
			if y.kind == yieldContinue && cli.debugResume {
				cli.c.armResumedImage(cli)
			}

			continue
		}

		return
	}
}

// abort ends the interpreter of a process being deleted while it waits
// for its turn: it unwinds, with the process's Shell the console's, so
// that what it leaves behind (command levels, /OUTPUT files) is its own.
func (cli *subprocessCLI) abort() {
	if !cli.started || cli.finished {
		return
	}

	defer cli.c.useShell(cli.shell)()

	cli.resume <- resumeAbort
	<-cli.yield
}

// runInterpreter is the interpreter's goroutine: DCL's command level 0
// for the process, reading command lines (nextCommand) and dispatching
// each as the console's own are dispatched, until the process logs out.
func (cli *subprocessCLI) runInterpreter() {
	c := cli.c

	defer func() {
		if r := recover(); r != nil && r != errCLIAborted { //nolint:errorlint // the sentinel itself
			panic(r)
		}

		// The host programs it started end with the process.
		c.endShellHostJobs(cli.shell)

		cli.finished = true
		cli.yield <- cliYield{kind: yieldLogout, status: cli.status}
	}()

	<-cli.resume

	c.setStatus(ssNormal, nil)

	if cli.task != nil {
		cli.task(cli)

		return
	}

	if cli.batch != nil {
		cli.runBatch()
	}

	if cli.interactive != nil && !cli.startInteractive() {
		return
	}

	if cli.login && cli.batch == nil && cli.interactive == nil {
		cli.runLoginFile()
	}

	for c.Running() && cli.batch == nil && !cli.loginFile {
		line, ok := cli.nextCommand()
		if !ok {
			break
		}

		// A job that isn't interactive has DCL's verify on: each line
		// is shown as it is read, and a procedure's lines too.
		if cli.login && !cli.input.Interactive() {
			c.Verify = true

			fmt.Fprintln(c.Out, line)
		}

		line = TypedCommand(line)

		var err error

		if c.Grammar == nil {
			err = vmserrors.New(vmserrors.CLI_NEEDRTL, "DCL")
		} else {
			// A panic in the command ends it alone, in a multiuser
			// system (panicguard.go).
			err = cli.dispatchGuarded(line)
		}

		// A command typed at the terminal goes into the recall buffer
		// (recall.go).
		if cli.input != nil && cli.input.Interactive() {
			cli.shell.recordCommand(line)
		}

		if err != nil && !vmserrors.MessageInhibited(err) {
			fmt.Fprint(c.Out, c.FailureText(err))
		}

		// A Ctrl/Y during one of DCL's own commands at level 0 has
		// done what it does: ended a WAIT (dclwait.go).
		cli.interrupted = false

		// The command is done: the other processes have their turn. At a
		// terminal they have it while DCL reads the next command, which
		// waits for the user, as VMS's DCL goes straight on to its read.
		// Yielding first would count as a quantum's end: a user whose
		// read had just raised their priority would lose it, and go
		// behind a computing process of the same priority before even
		// seeing the prompt (docs/planning/PHASE-151 - multiuser
		// close-out.md, subtask 2).
		if cli.input != nil && cli.input.Interactive() {
			c.pollHostJobs()

			continue
		}

		c.commandBoundary()
	}

	c.CloseDCLFiles()

	if cli.status == 0 {
		cli.status = c.status
	}
}

// nextCommand is the CLI's next command line, waiting for it (handing
// the CPU back) while it hasn't come; ok is false at the end of the
// input, when the CLI logs out (a SYS$INPUT that can't be opened has no
// lines, and its status becomes the CLI's).
func (cli *subprocessCLI) nextCommand() (string, bool) {
	for {
		line, ok, err := cli.nextLine()
		if err == nil {
			return line, ok
		}

		cli.handBack(cliYield{kind: yieldWait, err: err})
	}
}

// nextLine is the CLI's next command: LIB$SPAWN's one command, after
// which there are no more; otherwise the next line of SYS$INPUT, opened
// the first time.
func (cli *subprocessCLI) nextLine() (string, bool, error) {
	if cli.hasCommand {
		if cli.commandDone {
			return "", false, nil
		}

		cli.commandDone = true

		return cli.command, true, nil
	}

	if cli.input == nil {
		in, st := cli.env.OpenCommandInput()
		if in == nil {
			cli.status = st

			return "", false, nil
		}

		cli.input = in
	}

	if !cli.input.Interactive() {
		return cli.input.ReadLine("")
	}

	// What the last command wrote goes out before the prompt. Lines a
	// full output queue kept waiting in the CLI (flush) would otherwise
	// come after the prompt, in the middle of a long listing; the process
	// waits here instead (ErrWait), and the read comes again.
	if err := cli.flush(); err != nil {
		return "", false, err
	}

	// A line ending in a hyphen goes on in the next, as at process 1's prompt
	// (Dispatcher.Dispatch). What's held waits in the CLI, since a read can come
	// back to wait for its line, and is read again.
	for {
		prompt := cli.prompt
		if cli.continued != "" {
			prompt = "_" + prompt
		}

		// The read recalls from DCL's recall buffer, and starts with a
		// command RECALL put back, which is kept until a line comes
		// (corevms.TerminalReadOptions).
		line, ok, err := cli.readCommand(prompt, cli.continued != "")

		// The read is over (it no longer waits): a key noted as typed
		// after its line is this line's, and no later one's.
		ahead := cli.keyAhead
		if !errors.Is(err, corevms.ErrWait) {
			cli.keyAhead = false
		}

		// Ctrl/Z at a session's prompt is DCL's EXIT, which at command
		// level 0 does nothing: the prompt comes again (testdata/tt143's
		// case A21). Only a hang-up ends a session's input.
		if err == nil && !ok && cli.interactive != nil && !cli.hungUp() {
			cli.continued = ""

			continue
		}

		// A session whose line has hung up is deleted by the System, with
		// no LOGOUT report (corevms's hangup.go): its DCL waits for that.
		// The console session's hang-up shuts the system down, which
		// deletes it last (shutdown.go).
		if err == nil && !ok && cli.interactive != nil && cli.env.SessionHungUp() {
			if cli.env.IsConsoleSession() {
				cli.holdForShutdown()
			}

			return "", false, corevms.ErrWait
		}

		if err != nil || !ok {
			return line, ok, err
		}

		cli.shell.recalled = ""

		// A Ctrl/Y typed at the prompt has done what it does there (the
		// line started again); it isn't the next command's. One typed
		// after this line's Return, before DCL read the line, is this
		// command's: it stays noted, and the command (a WAIT, say) or
		// the image it runs (handBack's yieldImage) is interrupted.
		if !ahead {
			cli.interrupted = false
		}

		text, complete := JoinContinued(cli.continued, line)
		if complete {
			cli.continued = ""

			return text, true, nil
		}

		cli.continued = text
	}
}

// hungUp reports whether the CLI's terminal has hung up.
func (cli *subprocessCLI) hungUp() bool {
	t := cli.env.Terminal()

	return t != nil && t.HungUp()
}

// readTerminal is the CLI's read of a line from its terminal
// (SYS$COMMAND: INQUIRE, READ SYS$COMMAND, the Ctrl/Y level), not a
// procedure's data lines, read as its commands are read from the
// terminal, handing the CPU back while no line has come; prompt is
// written first. ok is false at its end of file.
func (cli *subprocessCLI) readTerminal(prompt string) (string, bool) {
	return cli.readTerminalAs(prompt, PromptLine)
}

// readTerminalAs is readTerminal with kind saying how the prompt is
// written (PromptKind; Interpreter.readTerminalAs).
func (cli *subprocessCLI) readTerminalAs(prompt string, kind PromptKind) (string, bool) {
	// What the CLI wrote before goes out first, the process waiting
	// while the terminal can't take it yet. A read loop that never goes
	// back to the shim (a debugger session's DBG> lines) must wait here:
	// left queued, the output would stay queued behind the wait the
	// failed write began, and every later line with it.
	for {
		err := cli.flush()
		if err == nil {
			break
		}

		cli.handBack(cliYield{kind: yieldWait, err: err})
	}

	for {
		opts := cli.terminalOptions(false)
		opts.Command = kind == PromptCommand
		opts.PlainPrompt = opts.PlainPrompt || kind == PromptPlain

		// The debugger's own prompt, with the lead that its session has
		// asked for (readDebugLine). The session's other reads (HELP's
		// questions) stay as terminalOptions gave them.
		if kind == PromptDebugger {
			opts.Debugger, opts.PlainPrompt, opts.Lead = true, false, cli.debugLead
		}

		line, ok, err := cli.env.ReadCommandLineWith(prompt, maxTerminalLine, opts)
		if err == nil {
			return line, ok
		}

		cli.handBack(cliYield{kind: yieldWait, err: err})
	}
}

// readTerminalTimed is READ's read of the terminal, its prompt written
// as it is, with a time limit: READ/TIME_OUT's
// seconds from the prompt to the first key, and then between keys
// (corevms.TerminalReadOptions.Timed). timedOut says the time ran out,
// line then being what was typed. The process waits as for any read,
// the time running out ending its wait.
func (cli *subprocessCLI) readTerminalTimed(prompt string, seconds int) (line string, ok, timedOut bool) {
	for {
		err := cli.flush()
		if err == nil {
			break
		}

		cli.handBack(cliYield{kind: yieldWait, err: err})
	}

	for {
		opts := cli.terminalOptions(false)
		opts.Timed, opts.TimeLimit, opts.PlainPrompt = true, seconds, true

		line, ok, err := cli.env.ReadCommandLineWith(prompt, maxTerminalLine, opts)

		switch {
		case err == nil:
			return line, ok, false
		case errors.Is(err, corevms.ErrReadTimeout):
			return line, true, true
		}

		cli.handBack(cliYield{kind: yieldWait, err: err})
	}
}

// readInput is a line of SYS$INPUT for a command DCL does in Go that
// reads its input (CREATE, TYPE SYS$INPUT, LINK's SYS$INPUT options): a
// procedure's data line or a file's record, or a line typed at the
// terminal, with no prompt, as RMS's $GET reads one. A read of the
// terminal hands the CPU back while no line has come, so that the other
// processes run meanwhile. ok is false at the input's end (Ctrl/Z at the
// terminal), and when a Ctrl/Y interrupts the read, as it interrupts the
// image that reads on VMS: the read is dropped, and the key is left
// noted for DCL to act on once the command is done
// (subprocessAttention), as for WAIT. A hang-up ends the input too.
func (cli *subprocessCLI) readInput(maxLen int) (string, bool) {
	cli.drain()

	env := cli.env

	for {
		line, ok, err := env.ReadInputLine("", maxLen)

		switch {
		case err == nil:
			return line, ok
		case !errors.Is(err, corevms.ErrWait):
			cli.handBack(cliYield{kind: yieldWait, err: err})

			continue
		}

		// The read waits for its line, or for a Ctrl/Y, which drops it,
		// as readLoginSecret's does.
		env.ClearPendingWait()

		over := func() bool { return env.TerminalReadReady() || cli.interrupted || cli.hungUp() }
		for !over() {
			cli.handBack(cliYield{kind: yieldTimer, over: over})
		}

		if cli.interrupted || cli.hungUp() {
			env.TerminalDone()

			return "", false
		}
	}
}

// readCommand reads a command line from the CLI's input, the terminal,
// with its recall buffer and a recalled command's text; continued says
// it goes on from a line that ended in a hyphen.
func (cli *subprocessCLI) readCommand(prompt string, continued bool) (string, bool, error) {
	if in, ok := cli.input.(corevms.RecallInput); ok {
		opts := cli.terminalOptions(true)

		// A continued line's "_$ " is written without the NUL DCL's
		// prompt has (VMS 7.1: testdata/bck196's E01).
		if continued {
			opts.Command = false
		}

		return in.ReadLineWith(prompt, opts)
	}

	return cli.input.ReadLine(prompt)
}

// terminalOptions are a read of the terminal's options: DCL's recall
// buffer, oldest first, and for a command line (command), the command
// RECALL put back and DCL's prompt (corevms.TerminalReadOptions.Command).
// While a debugger session reads the terminal (its DBG> lines, HELP's
// responses), the recall buffer is the session's own, and the prompt is
// written as it is. The DBG> prompt itself is then given VMS's carriage
// control and fill (readTerminalAs's PromptDebugger).
func (cli *subprocessCLI) terminalOptions(command bool) corevms.TerminalReadOptions {
	if cli.inDebugSession {
		// A slice that isn't nil, even empty: the read recalls these
		// lines and no others (corevms.TerminalReadOptions).
		return corevms.TerminalReadOptions{Recall: append([]string{}, cli.debugRecall.Lines()...), PlainPrompt: true}
	}

	lines := cli.shell.RecallLines()
	recall := make([]string, len(lines))

	for i, line := range lines {
		recall[len(lines)-1-i] = line
	}

	opts := corevms.TerminalReadOptions{Recall: recall}
	if command {
		opts.Initial, opts.Command = cli.shell.recalled, true
	}

	return opts
}

// maxTerminalLine is the longest line the CLI reads from its terminal,
// as for a command line.
const maxTerminalLine = 1024

// cliOutput is a subprocess's DCL output (its Shell's Out): its
// SYS$OUTPUT, a line at a time.
type cliOutput struct{ cli *subprocessCLI }

func (o cliOutput) Write(p []byte) (int, error) {
	o.cli.printf("%s", p)

	// Written at once where it can be, so it comes before a prompt the
	// next read writes; what a full mailbox can't take waits for the
	// shim.
	_ = o.cli.flush()

	return len(p), nil
}

// cliErrorOutput is a session's terminal as DCL's second copy of a
// message reaches it while a procedure's /OUTPUT file is SYS$OUTPUT
// (commandLevel.sysCommand): SYS$ERROR, written a line at a time. Its
// SYS$OUTPUT, cliOutput, names the file then, so it can't serve.
type cliErrorOutput struct{ cli *subprocessCLI }

func (o cliErrorOutput) Write(p []byte) (int, error) {
	cli := o.cli

	// What is queued for SYS$OUTPUT goes first, in the order written.
	_ = cli.flush()

	text := cli.errPartial + string(p)

	for {
		line, rest, found := strings.Cut(text, "\n")
		if !found {
			cli.errPartial = text

			return len(p), nil
		}

		_, _ = cli.env.PutError(line)
		text = rest
	}
}

// printf queues text for SYS$OUTPUT a line at a time, keeping the start
// of a line that has no newline yet.
func (cli *subprocessCLI) printf(format string, args ...any) {
	text := cli.partial + fmt.Sprintf(format, args...)

	for {
		line, rest, found := strings.Cut(text, "\n")
		if !found {
			cli.partial = text

			return
		}

		cli.output = append(cli.output, line)
		text = rest
	}
}

// flush writes the lines queued for SYS$OUTPUT (corevms's PutOutput:
// the terminal, a mailbox, or NL:), returning ErrWait, with the rest
// kept, while a mailbox is full.
func (cli *subprocessCLI) flush() error {
	for len(cli.output) > 0 {
		if _, err := cli.env.PutOutput(cli.output[0]); err != nil {
			return err
		}

		cli.output = cli.output[1:]
	}

	return nil
}

// subprocessRun is RUN (and MCR, and a foreign command) in a
// subprocess's DCL: the image is activated in the process, and the
// interpreter hands the CPU back for the engine to run it, getting it
// back when the image has ended (endCLIImage). The image's status is the
// command's; a failure's message is shown unless the image showed it
// (STS$M_INHIB_MSG).
//
// An image RUN/DEBUG names, or one linked /DEBUG, runs under the
// process's debugger (dbgprocess.go), as process 1's runs under the
// machine's. Of RUN's options, the command line, /[NO]DEBUG, and /HOST
// after the file name are carried out here.
func (c *Interpreter) subprocessRun(cli *subprocessCLI, image string, opts machine.RunOptions) error {
	debug := opts.Debug

	driver, status := c.cliActivate(cli, image, opts.CommandLine, opts.Host)
	if driver == 0 {
		c.SetCommandStatus(status, nil)

		return vmserrors.InhibitMessage(c.statusFailure(status))
	}

	if a, ok := c.machine.ProcessImageDebug(cli.env, driver, debug); ok {
		return c.debugCLIImage(cli, a)
	}

	// An image that was to run under the debugger, and whose debug
	// symbols can't be read, runs without it: the user is told.
	if err := c.machine.ProcessImageWarning(cli.env, debug); err != nil {
		c.Printf("%%%s\n", err)
	}

	cli.handBack(cliYield{kind: yieldImage, driver: driver})

	// The image's rundown, once its status is shown (endCLIImage): last
	// of all, whatever this command does with the image's end.
	defer cli.env.FinishImageRundown()

	// DEBUG at the Ctrl/Y level: the image runs on under the process's
	// debugger, whose session this command's turn is now
	// (armResumedImage).
	if cli.debugging {
		return c.debugCLIImage(cli, machine.Activation{Kind: machine.ActivateResume})
	}

	// A Ctrl/Y ended the image (imageInterrupted): $STATUS stays as it
	// was, in a procedure, which acts on the Ctrl/Y, and at command level
	// 0, where VMS 7.1 left it so after Ctrl/Y and EXIT of MOUNT's image
	// (testdata/mnt191's F01 and G01), a failure marked as shown
	// (keptStatus; docs/planning/PHASE-193 - mount services.md).
	if cli.abandoned {
		cli.abandoned = false

		switch {
		case cli.pauseEnded && len(c.levels) == 0:
			// EXIT or STOP at LIB$PAUSE's prompt: $STATUS is
			// SS$_NORMAL (VMS V7.1, testdata/lib57's I2 and I3).
			c.SetCommandStatus(ssNormal, nil)
		case len(c.levels) > 0:
			c.keepStatus()
		default:
			c.SetCommandStatus(keptStatus(c.status), c.statusErr)
		}

		cli.pauseEnded = false

		return nil
	}

	status = cli.imageExit

	// An image that LIB$PAUSE paused at level 0 and CONTINUE resumed
	// leaves $STATUS as it was when it succeeds (VMS V7.1,
	// testdata/lib57's I1; dclpause.go).
	continued := c.pauseContinued
	c.pauseContinued = false

	if continued && status&1 != 0 && !cli.stopAfterImage {
		c.keepStatus()

		return nil
	}

	// $STATUS is DCL's reading of the status (imageStatus); the
	// message, below, is the status's own.
	c.SetCommandStatus(imageStatus(status), nil)

	if cli.stopAfterImage {
		cli.stopAfterImage = false
		cli.status = ssAbort
		c.stopProcedures(procedureExit{status: ssAbort})
		c.quit = true

		return nil
	}

	if status&1 != 0 {
		return nil
	}

	// A failure's message is shown now, before the image's rundown
	// finishes, as VMS's DCL shows it (EndImageRundown).
	err := c.statusFailure(status)
	c.showError(err)

	return vmserrors.InhibitMessage(err)
}

// cliActivate activates image in the CLI's process, with commandLine as
// what LIB$GET_FOREIGN returns, and returns its IMAGE$INIT driver's
// address; or 0 and the failure's status, its messages shown as VMS's
// DCL shows them.
func (c *Interpreter) cliActivate(cli *subprocessCLI, image, commandLine string, host bool) (uint32, uint32) {
	env := cli.env

	driver, err := c.machine.ActivateRunImage(env, image, host)
	if err != nil {
		c.traceCLI(cli, "can't run %s: %v", image, err)

		return 0, c.activationFailure(env, image, err)
	}

	env.CommandLine = commandLine
	c.traceCLI(cli, "runs %s", image)

	return driver, 0
}

// logoutForm is what LOGOUT's report holds: what the process's kind
// gives (logoutDefault), the first line alone (/BRIEF), or the
// accounting information too (/FULL).
type logoutForm int

const (
	logoutDefault logoutForm = iota
	logoutBrief
	logoutFull
)

// full says whether the report has its accounting information: by
// default an interactive process's doesn't (VMS's /BRIEF) and any other's
// does.
func (f logoutForm) full(interactive bool) bool {
	if f == logoutDefault {
		return !interactive
	}

	return f == logoutFull
}

// logoutCommand is LOGOUT: in a multiuser system's console session, it
// asks to shut the system down (consoleLogout), or with /SHUTDOWN does so
// without asking; either needs the configuration's leave
// (LogoutShutsDown; GOVAX-E-USESYSMAN otherwise, the operator sent to
// SYSMAN's SHUTDOWN NODE) and SYSPRV among the process's current
// privileges (GOVAX-E-SHUTPRIV otherwise), both looked at before any
// question, the session not logged out if either is missing. In a
// system whose console is a terminal like the others
// (corevms.System.ConsoleReturns; docs/planning/PHASE-185 - console
// logins.md, D.1), the console session's LOGOUT logs it out as any
// session's does, and LOGOUT/SHUTDOWN is GOVAX-E-USESYSMAN. /SHUTDOWN in any other session of a
// multiuser system is refused
// (GOVAX-E-NOTOPER), the session not logged out, and in single-user govax
// it changes nothing. In a subprocess, it logs
// the process out, which says so (corevms's LogoutReport or
// SubprocessLogout, in form); in process 1 it ends govax, the report written as the session ends
// (WriteLogoutReport), once it's sure to (an end with batch jobs
// executing may be taken back, Resume). It leaves $STATUS as it was, the
// process's final status.
func (c *Interpreter) logoutCommand(form logoutForm, shutdown bool) error {
	if shutdown {
		if err := c.OperatorOnly("LOGOUT/SHUTDOWN"); err != nil {
			return err
		}
	}

	if cli := c.subCLI; cli != nil && c.consoleShutsDown(cli, shutdown) {
		if !LogoutShutsDown() || cli.env.System.ConsoleReturns {
			return vmserrors.Wrap(vmserrors.GOVAX_USESYSMAN,
				vmserrors.Reason(LogoutShutdownSetting+" isn't true"))
		}

		if cli.env.CommandPrivilege("SHUTDOWN") != 0 {
			return vmserrors.New(vmserrors.GOVAX_SHUTPRIV)
		}
	}

	c.keepStatus()

	if cli := c.subCLI; cli != nil {
		// The console session's LOGOUT is the system's shutdown, if the
		// operator says so (shutdown.go).
		if c.consoleShutsDown(cli, shutdown) {
			c.consoleLogout(cli, shutdown)

			return nil
		}

		cli.logoutCommand = true
		cli.logoutForm = form
		c.quit = true

		return nil
	}

	if err := c.Quit(); err != nil {
		return err
	}

	c.loggedOut, c.logoutForm = true, form

	return nil
}

// consoleShutsDown reports whether LOGOUT (with /SHUTDOWN if shutdown)
// in cli's session is the system's shutdown: it is the console session,
// and the console is Phase 184's (its LOGOUT the shutdown), or /SHUTDOWN
// was given, which is refused in one whose console is a terminal like
// the others.
func (c *Interpreter) consoleShutsDown(cli *subprocessCLI, shutdown bool) bool {
	return cli.env.IsConsoleSession() && (shutdown || !cli.env.System.ConsoleReturns)
}

// WriteLogoutReport writes process 1's LOGOUT report, if a LOGOUT
// command is ending the session: by default the one line ("SYSTEM
// logged out at ..."), process 1 being interactive, or with /FULL the
// accounting information too. EXIT, end of input, and Ctrl/Y end the
// session silently. It writes the report once.
func (c *Interpreter) WriteLogoutReport() {
	if !c.loggedOut {
		return
	}

	c.loggedOut = false

	env := c.home.RTL
	if env == nil || env.Process == nil {
		return
	}

	for _, line := range env.LogoutReport(true, c.logoutForm.full(true)) {
		fmt.Fprintln(c.home.Out, line)
	}
}

// endCLIImage ends the image a CLI's command ran (see this file's
// opening comment): its status, in R0, is kept for the command, the CPU
// goes back to the CLI's stub, and the image is run down.
//
// It is reached when the image's $EXIT has called the CLI's termination
// handler, and when an image is ended without one (a Ctrl/Y's STOP, a
// debugger session's end, a failure of govax's own). Either way the CPU
// may be in any mode, on any stack, with whatever the image left in its
// registers and its PSL. None of it is used: VMS's DCL, at this point,
// restores the supervisor stack pointer to a known state and goes to the
// beginning of its main command loop (VAX/VMS Internals and Data
// Structures, 23.3.4), and so does this.
func (c *Interpreter) endCLIImage(cli *subprocessCLI) {
	env := cli.env
	status := c.machine.CPU.GPR(registers.R0)

	cli.imageActive = false
	cli.imageExit = status

	// A Ctrl/Y AST the image ended before it took (discarded below) is
	// a Ctrl/Y typed after the command, which the procedure acts on
	// (takeControlY).
	if cli.controlYAST == astQueued {
		cli.controlYAST = astNone
		cli.interrupted = true
	}

	// A pause that the image asked for and never reached, and a trap's
	// frame on the supervisor stack, end with the image.
	cli.pauseRequested, cli.trapFrame = false, 0

	c.traceCLI(cli, "image ends, status %08X", status)

	// The stub's loop, in supervisor mode with a PSL of its own, at the
	// CLI's stack pointer: what a supervisor-mode AST left on the
	// supervisor stack (a Ctrl/Y's, whose STOP ended the image) is
	// abandoned with the image. The user stack pointer goes back to the
	// user stack's high end, so the rundown that follows deletes the
	// image's stack, all of it.
	env.ResumeInterpreter(cli.stub+cliStubLoop, cliStackBase, cli.stub+cliStubArgList)

	// The termination handler, if $EXIT didn't call it, isn't the next
	// image's, and neither is an AST of the CLI's still queued or marked
	// as running.
	env.CancelExitHandlers(registers.Supervisor)
	env.EndCLIASTs()

	// Image rundown, as for process 1's images (ImageRundown): the
	// user-mode logical names in the process table, then everything
	// corevms keeps per image, but for the RTL packages' own rundown,
	// which subprocessRun finishes once it has shown the image's status
	// (EndImageRundown).
	_, _ = env.Logicals.Delete(lnm.ProcessTableName, "", lnm.User)
	env.EndImageRundown()
	env.CommandLine = ""
}

// rmsFNF is RMS$_FNF, the status corevms gives an image that isn't
// there.
var rmsFNF = vmsdef.Symbols["RMS$_FNF"]

// rmsPRV is RMS$_PRV: an image the process may not run.
var rmsPRV = vmsdef.Symbols["RMS$_PRV"]

// rmsFLK is RMS$_FLK, "file currently locked by another user".
var rmsFLK = vmsdef.Symbols["RMS$_FLK"]

// ssEndOfFile is SS$_ENDOFFILE: an image file with no blocks.
var ssEndOfFile = vmsdef.Symbols["SS$_ENDOFFILE"]

// ssNoSuchFile is SS$_NOSUCHFILE, RMS$_DNF's secondary condition.
var ssNoSuchFile = vmsdef.Symbols["SS$_NOSUCHFILE"]

// rmsDNF, rmsDEV, and rmsDNR are RMS$_DNF, RMS$_DEV, and RMS$_DNR: an
// image's directory or device not there (imagePlaceMissing).
var (
	rmsDNF = vmsdef.Symbols["RMS$_DNF"]
	rmsDEV = vmsdef.Symbols["RMS$_DEV"]
	rmsDNR = vmsdef.Symbols["RMS$_DNR"]
)

// fixupFailed reports whether an activation failed fixing up an image
// that loaded (vmserrors.CLI_FIXUP), rather than loading it.
func fixupFailed(err error) bool {
	for e := err; e != nil; e = errors.Unwrap(e) {
		if ve, ok := e.(vmserrors.VMSError); ok && ve.Status == vmserrors.CLI_FIXUP {
			return true
		}
	}

	return false
}

// imgactBadHdr is IMGACT$_BADHDR, the image activator's status for a
// file whose image header is wrong (VMS 7.3's, %X004D8C84; govax's
// tables have no IMGACT$ facility).
const imgactBadHdr = 0x004D8C84

// foundImageFile is the full name, version and all, of the volume file
// RUN image found (with the default type .EXE), and true; or false when
// there is none or it's a host file.
func (c *Interpreter) foundImageFile(env *corevms.Environment, image string) (string, bool) {
	s := env.Session
	if s == nil {
		return "", false
	}

	// Side: only a volume file is read here. A host file is only looked
	// for, in any case, as activation looks for one.
	loc, err := s.Side(image, false)
	if err != nil {
		return "", false
	}

	if loc.Host {
		return foundHostImage(env, image)
	}

	_, found, err := s.ReadRawFile(s.ImageLocation(loc))
	if err != nil {
		return "", false
	}

	return found.Name, true
}

// foundHostImage is foundImageFile for image, a host path: the path with
// the default type .exe if it has none, in quotes, and true, if there is
// a file of that name.
func foundHostImage(env *corevms.Environment, image string) (string, bool) {
	path, ok := hostImagePath(env, image)
	if !ok {
		return "", false
	}

	name := path
	if folded, ok := rms.FoldHostPath(path); ok {
		name = folded
	}

	if info, err := os.Stat(name); err != nil || info.IsDir() {
		return "", false
	}

	return rms.QuoteHost(path), true
}

// imageFileSpec is image as RMS expands it with the default type .EXE and
// no concealed name, for DCL's IMAGEFNF message
// ("_DUA1:[USERS.][SUB]NOSUCH.EXE;"); as typed, with .EXE;, when it
// doesn't name a volume file.
func (c *Interpreter) imageFileSpec(env *corevms.Environment, image string) string {
	if path, ok := hostImagePath(env, image); ok {
		return rms.QuoteHost(path)
	}

	name := strings.ToUpper(image)

	if s := env.Session; s != nil {
		if loc, err := s.Side(image, false); err == nil && !loc.Host {
			if spec, err := s.PhysicalName(s.ImageLocation(loc).Name); err == nil {
				return spec
			}
		}
	}

	if !strings.Contains(name[strings.LastIndexAny(name, ":]>")+1:], ".") {
		name += ".EXE"
	}

	return name + ";"
}

// hostImagePath is image's host path, with the default type .exe when
// its last part has none, and true, when image is a host path
// ("./prog"); false when it isn't. A message names it in double quotes,
// as given (docs/planning/PHASE-157 - normalized messages.md, D.3).
func hostImagePath(env *corevms.Environment, image string) (string, bool) {
	path := strings.Trim(image, `"`)
	if env.Session == nil || !env.Session.HostPath(path) {
		return "", false
	}

	if !strings.Contains(path[strings.LastIndexAny(path, `/\`)+1:], ".") {
		path += ".exe"
	}

	return path, true
}

// shownImage is image as DCL's ACTIMAGE names it: uppercased, or a host
// path as given, in double quotes.
func shownImage(env *corevms.Environment, image string) string {
	if _, ok := hostImagePath(env, image); ok {
		return rms.QuoteHost(strings.Trim(image, `"`))
	}

	return strings.ToUpper(image)
}

// imagePlaceMissing is RMS's condition for image, which activation
// couldn't find (status RMS$_FNF) or reach (err a NotMountedError), when
// its directory or device isn't there: RMS$_DNF, RMS$_DEV, or RMS$_DNR,
// with the name as $PARSE expanded it with the default type .EXE. ok is
// false for a file that is simply missing, and for any other failure.
func imagePlaceMissing(env *corevms.Environment, image string, err error, status uint32) (rms.FileCondition, bool) {
	s := env.Session
	if s == nil {
		return rms.FileCondition{}, false
	}

	// A host image whose directory isn't there: RMS$_DNF, the path in
	// quotes.
	if path, ok := hostImagePath(env, image); ok {
		if missing := s.NotFound(path); status == rmsFNF && missing.Status == rmsDNF {
			return rms.FileCondition{Name: missing.Name, Host: true, Status: missing.Status, STV: missing.STV}, true
		}

		return rms.FileCondition{}, false
	}

	var cond rms.FileCondition

	switch {
	case errors.As(err, new(*rms.NotMountedError)):
		cond = s.Condition(err, image, ".EXE", false)
	case status == rmsFNF:
		cond = s.Condition(&rms.NotFoundError{Spec: image}, image, ".EXE", false)
	default:
		return rms.FileCondition{}, false
	}

	switch cond.Status {
	case rmsDNF, rmsDEV, rmsDNR:
		return cond, true
	}

	return rms.FileCondition{}, false
}

// traceCLI writes a DEBUG(PROCESS) line about cli's process, when that
// debug flag is on.
func (c *Interpreter) traceCLI(cli *subprocessCLI, format string, args ...any) {
	if c.machine.CPU.DebugEnabled(registers.DebugProcess) {
		fmt.Fprintf(c.machine.CPU.DebugWriter(), "DEBUG(PROCESS): %08X CLI %s\n", cli.env.Process.PID, fmt.Sprintf(format, args...))
	}
}

// cliImageEnded is StepMachine's step when env, a process other than
// process 1, has returned from its outermost call: if that was an image
// its CLI ran, the CLI goes on (true); otherwise the process has ended.
func (c *Interpreter) cliImageEnded(env *corevms.Environment) bool {
	cli := c.clis[env]
	if cli == nil || !cli.imageActive {
		return false
	}

	c.endCLIImage(cli)

	return true
}

// activationFailure shows DCL's messages for an image of env's that
// image activation refused (err), as VMS's DCL shows them, and returns
// the status, STS$M_INHIB_MSG set since its message has been shown, as
// VMS's DCL returned it (testdata/mp/probe4). A subprocess's RUN and
// process 1's (Run) share it: VMS V7.1 showed the same messages for an
// image process 1's LIB$RUN_PROGRAM named (testdata/lib57).
func (c *Interpreter) activationFailure(env *corevms.Environment, image string, err error) uint32 {
	// Each line is a message, written with the fields of the process's
	// message mask (dclstatus.go's "DCL's displays and the message mask").
	say := func(format string, args ...any) {
		fmt.Fprint(c.Out, c.shapeMessage(fmt.Sprintf(format+"\n", args...)))
	}

	// A shareable image the image uses that isn't there: DCL names it,
	// and the file RMS looked for it as (testdata/link68's R2 and R3).
	var shareable *rms.ImageNotFoundError
	if errors.As(err, &shareable) {
		say("%%DCL-W-ACTIMAGE, error activating image %s", shareable.Image)
		say("-CLI-E-IMAGEFNF, image file not found %s", shareable.Spec)

		return cliStatusImageFNF | stsInhibitMsg
	}

	// A shareable image whose ident doesn't match the one the image was
	// linked against: DCL names it and its file (testdata/link68's R5).
	var mismatch *machine.IdentMismatchError
	if errors.As(err, &mismatch) {
		say("%%DCL-W-ACTIMAGE, error activating image %s", mismatch.Image)
		say("-CLI-E-IMGNAME, image file %s", mismatch.File)
		say("-%s", strings.TrimPrefix(env.StatusText(ssIdentMismatch), "%"))

		return ssIdentMismatch | stsInhibitMsg
	}

	// A shareable image a privileged image can't use, not being
	// installed: DCL names it and its file (docs/planning/PHASE-159 -
	// WHAT utility.md, V.9).
	var uninstalled *machine.PrivInstallError
	if errors.As(err, &uninstalled) {
		say("%%DCL-W-ACTIMAGE, error activating image %s", uninstalled.Image)
		say("-CLI-E-IMGNAME, image file %s", uninstalled.File)
		say("-%s", strings.TrimPrefix(env.StatusText(ssPrivInstall), "%"))

		return ssPrivInstall | stsInhibitMsg
	}

	// An image with no transfer address: the command's status is NOTFR,
	// its message DCL's (a subprocess's RUN keeps it, though the message
	// has been shown).
	if errors.Is(err, machine.ErrNoTransfer) {
		say("%%%s", c.statusText(cliStatusNoTransfer))

		return cliStatusNoTransfer
	}

	// A file whose header's code word says it is an RSX-11M task (a
	// text file, an object, or a directory file, as VMS 7.1's activator
	// read theirs): its executive, RSX, which govax hasn't, is the image
	// not found (testdata/msg157, K05).
	var compat *machine.CompatibilityImageError
	if errors.As(err, &compat) {
		physical := strings.ToUpper("SYS$SYSTEM:" + compat.AME + ".EXE;")
		if s := env.Session; s != nil && s.SystemDirectoryDefined() {
			if _, p, err := s.FindSystemImage(compat.AME); err != nil && p != "" {
				physical = p
			}
		}

		say("%%DCL-W-ACTIMAGE, error activating image %s", compat.AME)
		say("-CLI-E-IMAGEFNF, image file not found %s", physical)

		return cliStatusImageFNF | stsInhibitMsg
	}

	say("%%DCL-W-ACTIMAGE, error activating image %s", shownImage(env, image))

	// A file with no blocks: DCL names it, and the header's read failed
	// at the end of the file, SS$_ENDOFFILE, the command's status
	// (testdata/msg157, K05).
	if errors.Is(err, machine.ErrEmptyImage) {
		found, ok := c.foundImageFile(env, image)
		if !ok {
			found = c.imageFileSpec(env, image)
		}

		say("-CLI-E-IMGNAME, image file %s", found)
		say("-%s", strings.TrimPrefix(env.StatusText(ssEndOfFile), "%"))

		return ssEndOfFile | stsInhibitMsg
	}

	// An image the process's protection refuses: DCL names its file, and
	// RMS's PRV (VMS 7.1: the probe's accounts running PROT93.EXE, round
	// 1, and HELLON.EXE).
	if errors.Is(err, rms.ErrNoPrivilege) {
		say("-CLI-E-IMGNAME, image file %s", c.imageFileSpec(env, image))
		say("-%s", strings.TrimPrefix(env.StatusText(rmsPRV), "%"))

		return rmsPRV | stsInhibitMsg
	}

	// An image another process has open to write (a LINK still writing
	// it): DCL names its file, with its physical device and no version,
	// and RMS's FLK, which is the command's status (VMS 7.1:
	// testdata/shr155's X1).
	var locked *rms.LockedError
	if errors.As(err, &locked) || errors.Is(err, rms.ErrACPAccessConflict) {
		say("-CLI-E-IMGNAME, image file %s", c.imageFileSpec(env, image))
		say("-%s", strings.TrimPrefix(env.StatusText(rmsFLK), "%"))

		return rmsFLK | stsInhibitMsg
	}

	status := corevms.StartupStatus(err)

	// A directory or device that isn't there: DCL names the file, then
	// RMS's condition, which is the command's status, as VMS 7.1's did
	// (testdata/msg157, F22):
	//
	//	-CLI-E-IMGNAME, image file DUA1:[MSG157.NOSUCHDIR]NOSUCH.EXE;
	//	-RMS-E-DNF, directory not found
	//	-SYSTEM-W-NOSUCHFILE, no such file
	if cond, ok := imagePlaceMissing(env, image, err, status); ok {
		say("-CLI-E-IMGNAME, image file %s", cond.Name)
		say("%s", dclcmd.StatusLines(cond.Status, cond.STV))

		return cond.Status | stsInhibitMsg
	}

	switch found, ok := c.foundImageFile(env, image); {
	case status == rmsFNF:
		status = cliStatusImageFNF
		say("-CLI-E-IMAGEFNF, image file not found %s", c.imageFileSpec(env, image))

	case ok && !fixupFailed(err):
		// The file is there but isn't an image: VMS 7.3 named it and
		// blamed its header (testdata/mp/probe5/vax, step 11).
		status = imgactBadHdr
		say("-CLI-E-IMGNAME, image file %s", found)
		say("-IMGACT-F-BADHDR, an error was discovered in the image header")

	default:
		say("-%s", strings.TrimPrefix(env.StatusText(status), "%"))
	}

	return status | stsInhibitMsg
}
