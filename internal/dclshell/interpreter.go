package dclshell

import (
	"errors"
	"fmt"
	"io"
	"os/exec"
	"sync/atomic"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/dcl"
	"github.com/tucats/govax/internal/dclcmd"
	"github.com/tucats/govax/internal/help"
	"github.com/tucats/govax/internal/machine"
	"github.com/tucats/govax/internal/vmserrors"
)

// Interpreter is the console's DCL, every process's: each process that
// runs DCL has a Shell of its own (process 1's is home, the others'
// their CLIs'), and the one whose commands run now is embedded, so its
// fields read as the interpreter's (c.Out, c.levels). Console embeds the
// Interpreter.
type Interpreter struct {
	// Shell is the DCL whose commands run now (shell.go): process 1's
	// (home), or a subprocess's while its interpreter runs.
	*Shell

	// machine is the machine DCL runs on: its processes, CPU, and
	// images.
	machine *machine.Machine

	// LendTerminal is how a command runs a host program at the terminal
	// (EDIT's and SPAWN/HOST's): cmd/govax's, which knows the terminal.
	// It leaves alone any of the program's standard files already set,
	// and it's nil when there's no terminal to lend, as in tests.
	LendTerminal func(cmd *exec.Cmd) error

	// TerminalEcho turns the host terminal's echo off (on false) for one
	// of DCL's terminal reads while SET TERMINAL/NOECHO is in effect, and
	// returns what turns it back on: cmd/govax's, which knows the terminal.
	// It's nil when there's no terminal, as in tests, and a read then
	// echoes as the host does.
	TerminalEcho func(on bool) (restore func())

	// AuthorizeHelp opens AUTHORIZE's help library for its HELP command
	// (authorize.go): the console's, SYS$HELP:UAFHELP.HLB or govax's own
	// copy. Nil, as in DCL's own tests, AUTHORIZE has no HELP.
	AuthorizeHelp func() (help.Library, error)

	// SysmanHelp opens SYSMAN's help library for its HELP command
	// (sysman.go): SYS$HELP:SYSMANHELP.HLB or govax's own copy. Nil,
	// SYSMAN has no HELP.
	SysmanHelp func() (help.Library, error)

	// DiskquotaHelp opens DISKQUOTA's: SYS$HELP:DISKQUOTAHELP.HLB or
	// govax's own copy.
	DiskquotaHelp func() (help.Library, error)

	// CommandContext is the context the utility commands work on, for this DCL
	// (the console's cmd): SYSMAN's CONTAINER commands go through it.
	// Nil, they have none.
	CommandContext func() *dclcmd.Context

	// OffloadAlways offloads a command's work with the instruction-count
	// clock too (offload.go), for a test that holds the work at
	// OffloadGate, which, when set, the work's goroutine calls first.
	OffloadAlways bool
	OffloadGate   func()

	// homePrompt is process 1's own prompt, set by SET PROMPT without
	// /PERMANENT (prompt.go); "" for the configured one. A subprocess's
	// or a session's DCL keeps its own on its CLI.
	homePrompt string

	// hostJobs are the SPAWN/HOST/NOWAIT programs not yet finished up
	// (spawnhost.go), whichever process's DCL started them.
	hostJobs []*hostJob

	// Grammar is the console's command grammar (console.dcl), which DCL
	// parses each command with (dispatchParsed): DCL's own verbs, bound
	// by bindDCL, and the console's. Nil until the console's first
	// Dispatcher is made.
	Grammar *dcl.Grammar

	// route sends a command line where the console sends one: to the
	// debugger or the interactive assembler when one is reading, else to
	// DCL (DispatchConsole). A procedure's lines and a CALL's go through
	// it, so a procedure can drive the debugger. The console's
	// Dispatcher sets it; until then it is DispatchConsole.
	route func(line string) error

	// line is the command line being dispatched, for a handler that
	// records it (MACRO's SRC header, SET VERIFY).
	line string

	// In is the terminal's byte-level input, from which DCL reads a
	// reply (readReply): INQUIRE, READ SYS$COMMAND, the Ctrl/Y level. It
	// also backs XFC$CONSOLE_READ and (shared with RTL) DECC$GETS/
	// EXE$INPUT/EXE$READ's fid-0 case. It is optional (nil is a legal "no
	// interactive input source" console, matching every Out-only
	// caller/test) -- reads against a nil In report EOF rather than
	// panic.
	In io.Reader

	// HostLine is the host terminal's line, when govax reads its commands
	// from a terminal (cmd/govax), else nil: the console Terminal's size,
	// type, hang-up, and wake-up (consoleLine). Its keys and output are
	// still In's and Out's, which a test may replace.
	HostLine corevms.Line

	// terminalNoY is set while Ctrl/Y is disabled (SET NOCONTROL=Y) in
	// the DCL of the process the terminal is attached to: a copy of that
	// Shell's setting for cmd/govax's key goroutine, which may not look
	// at the processes (noteControlKeys, dclcontroly.go).
	terminalNoY atomic.Bool

	// home is process 1's DCL: the Shell embedded here, but for the while
	// a subprocess's DCL runs, when that is the subprocess's (subcli.go).
	home *Shell

	// clis are the command interpreters of the processes that run one
	// (subcli.go: LIB$SPAWN's, and $CREPRC's of LOGINOUT), by process.
	clis map[*corevms.Environment]*subprocessCLI

	// spawnPage is the S0 pool page SPAWN writes its call to LIB$SPAWN
	// in (spawncmd.go), allocated on first use on each machine.
	spawnPage uint32

	// lending is set while process 1 lends the CPU to the other
	// processes between its DCL commands, and consoleCommands counts the
	// XFC$CONSOLE_CMD calls in progress, during which the machine is
	// mid-instruction and can't run others (dcllend.go).
	lending         bool
	consoleCommands int

	// loggedOut is set when a LOGOUT command in process 1 ends the
	// session, with its /BRIEF or /FULL in logoutForm, for the report the
	// session's end writes (WriteLogoutReport).
	loggedOut  bool
	logoutForm logoutForm

	// SystemDebugger runs a multiuser system's SYSDEBUG session on process
	// 1, the machine stopped, at operator's terminal (sysdebug.go): the
	// console's, which has the debugger. sysDebug is the console
	// session's request for it, waiting for the system loop.
	SystemDebugger func(operator *corevms.Environment)
	sysDebug       *sysDebugRequest

	// driven is process 1's part in reading a driven console terminal,
	// and forceExit the front end's way out for a second Ctrl/Y there
	// (drivenread.go).
	driven    drivenConsole
	forceExit func()
}

// Printf writes to the output of the DCL running now.
//
// A format that begins with "%%" writes a message, such as
// "%%DCL-W-IVVERB, ...". Its lines are written with the fields of the
// process's message mask, which SET MESSAGE changes (shapedMessage).
func (c *Interpreter) Printf(format string, args ...any) {
	if text, ok := c.shapedMessage(format, args); ok {
		fmt.Fprint(c.Out, text)

		return
	}

	fmt.Fprintf(c.Out, format, args...)
}

// RunDownAbandonedImage is Machine.endAbandonedImage in process 1's
// DCL. In a subprocess's it does nothing: the abandoned image is
// process 1's, and its own images are run down by its CLI (subcli.go).
func (c *Interpreter) RunDownAbandonedImage() {
	if c.inSubprocess() {
		return
	}

	c.machine.EndAbandonedImage()
}

// ReadReply reads one line from the console's input, a byte at a time so
// that nothing past the line is taken from a reader shared with the
// command line. What the processes' shared terminal buffer has already
// taken from the input (a subprocess's read ahead, while it had the
// terminal; corevms's TerminalBuffer) is read first. ok is false at the
// end of the input with nothing read, or at a Ctrl/Z typed first (the
// terminal's end of file); a Ctrl/Z after text ends the line.
func (c *Interpreter) ReadReply() (line string, ok bool) {
	if c.In == nil {
		return "", false
	}

	var (
		buf  [1]byte
		text []byte
	)

	read := c.In.Read

	if one := c.machine.ProcessOne(); one != nil {
		if shared := one.TerminalBuffer(); shared != nil {
			read = func(p []byte) (int, error) {
				if shared.Buffered() > 0 {
					return shared.Read(p)
				}

				return c.In.Read(p)
			}
		}
	}

	for {
		n, err := read(buf[:])
		if n == 1 {
			switch buf[0] {
			case '\n', '\r':
				return string(text), true
			case ctrlZ:
				return string(text), len(text) > 0
			}

			text = append(text, buf[0])
		}

		if err != nil {
			return string(text), len(text) > 0
		}
	}
}

// ctrlZ is CTRL/Z, the character a terminal user types to end input.
const ctrlZ = 0x1A

// Run is RUN in the DCL running now: process 1's runs the image on the
// machine (Machine.Run); a subprocess's DCL runs it in its process
// (subcli.go).
func (c *Interpreter) Run(fn string, opts machine.RunOptions) error {
	if err := c.machine.RequireInit(); err != nil {
		return err
	}

	// RUN SYS$SYSTEM:AUTHORIZE is govax's AUTHORIZE, in Go (authorize.go),
	// and so are SYSMAN and DISKQUOTA (sysman.go).
	if name := builtinUtility(fn, false); name != "" {
		return c.runBuiltinUtility(name, opts.CommandLine)
	}

	// Whatever an earlier image left to chain and nobody ran (one run
	// outside DCL's command loop) is forgotten (dclchain.go).
	c.chained = nil

	if cli := c.subCLI; cli != nil {
		return c.subprocessRun(cli, fn, opts)
	}

	err := c.machine.Run(fn, opts)

	// An image with no transfer address: DCL's NOTFR is the command's
	// status (testdata/link68's E7, RUN of a shareable image).
	if errors.Is(err, machine.ErrNoTransfer) {
		c.SetCommandStatus(cliStatusNoTransfer, nil)

		return c.statusFailure(cliStatusNoTransfer)
	}

	// An image that can't be activated: DCL's messages, as a
	// subprocess's RUN shows them (activationFailure).
	var ve vmserrors.VMSError
	if errors.As(err, &ve) && ve.Status == vmserrors.CLI_ACTIVATE && c.RTL != nil {
		status := c.activationFailure(c.RTL, fn, err)
		c.SetCommandStatus(status, nil)

		return c.statusFailure(status)
	}

	return err
}

// Running reports whether the console should keep reading commands,
// matching vax.console.running (cleared by EXIT and LOGOUT).
func (c *Interpreter) Running() bool { return !c.quit }

// Quit ends the session for EXIT at the terminal and LOGOUT: it stops
// the command loop.
func (c *Interpreter) Quit() error {
	if err := c.machine.RequireInit(); err != nil {
		return err
	}

	c.quit = true

	return nil
}

// Line is the command line being dispatched, for a handler that records
// it (MACRO's SRC header).
func (c *Interpreter) Line() string { return c.line }

// SetRoute makes route where a procedure's lines and a CALL's are sent:
// the console's routing, to the debugger or the interactive assembler
// when one is reading, else to DCL (DispatchConsole).
func (c *Interpreter) SetRoute(route func(line string) error) { c.route = route }

// Finish ends the session after the command running now: Running
// reports false from then on.
func (c *Interpreter) Finish() { c.quit = true }

// Resume undoes an end the user took back: EXIT or LOGOUT at the prompt
// with batch jobs executing, answered No (cmd/govax; docs/planning/
// PHASE-98 - batch queues.md, Decision 11). The console reads commands
// again.
func (c *Interpreter) Resume() {
	c.quit = false
	c.loggedOut = false
}
