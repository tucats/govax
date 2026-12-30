package dclcmd

import (
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"

	"github.com/tucats/govax/internal/corevms"
	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/lnm"
	"github.com/tucats/govax/internal/respath"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmserrors"
)

// Context is what the console's utility commands (DIRECTORY, TYPE,
// COPY, MOUNT, DEFINE, MACRO, LINK, ...) work on: the DCL running the
// command (its output, default directory, logical names, and process),
// the machine's devices and mounted volumes, and where govax finds its
// files. The console's Console.cmd makes one for each command.
type Context struct {
	// Out is the DCL's output.
	Out io.Writer

	// queueToFile says SHOW QUEUE's display is going to /OUTPUT's file,
	// not to the terminal, so the terminal's width doesn't wrap it
	// (showqueue.go).
	queueToFile bool

	// typeOutput is the running TYPE's /OUTPUT, and typeSink the text
	// for its file (type.go).
	typeOutput TypeOutput
	typeSink   *strings.Builder

	// ContainerSession is the DCL's default directory and file lookup
	// (Shell.ContainerSession), Logicals its process's logical names,
	// and RTL its process (nil before INIT).
	ContainerSession *rms.Session
	Logicals         *lnm.Database
	RTL              *corevms.Environment

	// Mounts and Devices are the machine's mounted volumes and devices.
	Mounts  *rms.MountTable
	Devices *iodev.DeviceTable

	// Paths is govax's search path for its own files, and HostLibrary
	// the host directory LINK and MACRO look in for VMS's libraries
	// (syslib.go).
	Paths       *respath.Resolver
	HostLibrary string

	// HostRoot is the profile's root directory (docs/planning/PHASE-173 -
	// profile roots.md), from which a relative host path a configuration
	// key gives is taken (vax.editor.scratch); "" takes it from the
	// working directory.
	HostRoot string

	// ShimLinks are the routines govax's shims stand in for, which LINK
	// takes as symbols (GovaxSymbols).
	ShimLinks []corevms.ShimLink

	// ScreenSize, when set, gives the screen's height and width for
	// paged output (page.go), instead of asking the terminal.
	ScreenSize func() (height, width int)

	// Verbose is SET VERBOSE's: whether MOUNT reports what it did.
	Verbose bool

	// Running says the DCL hasn't been told to quit, for a command that
	// reads its input until the end (CREATE).
	Running func() bool

	// SetStatus makes status the command's $STATUS (DEASSIGN, SHOW
	// LOGICAL).
	SetStatus func(status uint32)

	// ReadInput, when set, reads a line of SYS$INPUT, at most maxLen
	// bytes, for a command that reads its input (CREATE, LINK's
	// SYS$INPUT options): a session's DCL waits for a line typed without
	// holding up the other processes. Without it, the command reads the
	// process's input itself (RTL.ReadLine). ok is false at its end.
	ReadInput func(maxLen int) (line string, ok bool)

	// CommandIO, when set, is the terminal I/O of a command that stands
	// for an image that talks with its user (EDIT/EDT): its prompted reads
	// of SYS$INPUT and its Ctrl/C. Nil where DCL has none to give (a
	// test's console), when the command reads with ReadInput.
	CommandIO *CommandIO

	// ReadReply reads a line typed at the terminal (paging's "press
	// RETURN"); ok is false at its end.
	ReadReply func() (line string, ok bool)

	// AskReply, when set, is used instead of ReadReply: it writes prompt
	// at a session's terminal and reads the reply there, the terminal
	// echoing its end; ok is false at its end of file (Ctrl/Z).
	AskReply func(prompt string) (line string, ok bool)

	// AskParameter asks at the terminal for a parameter a command was
	// given without, as DCL asks for a required one: it shows prompt and
	// reads the reply, ok false at the terminal's end of file (Ctrl/Z). It
	// is nil when the command wasn't typed at the terminal (a procedure's,
	// or a test's with no input), which DCL never prompts for (MOUNT's
	// container file).
	AskParameter func(prompt string) (reply string, ok bool)

	// Service is true when the context serves a system service ($MOUNT,
	// $DISMOU) rather than a command: what the command would have DCL
	// ask for, or report as a missing parameter, is the service's bad
	// parameter instead (docs/planning/PHASE-193 - mount services.md).
	Service bool

	// overrideChecks is the dismount's DMT$M_OVR_CHECKS
	// (DismountVolume): a volume in use is marked for dismount.
	overrideChecks bool

	// noUnload is the dismount's DMT$M_NOUNLOAD (DismountVolume), which
	// a volume marked for dismount keeps.
	noUnload bool

	// unload is set while a dismount that unloads its disk runs: no
	// /NOUNLOAD on the dismount or the mount (unloadDisk).
	unload bool

	// AskConfirm asks /CONFIRM's question about one file (confirm.go): it
	// shows prompt at the terminal and reads the reply, ok false at the
	// terminal's end of file (Ctrl/Z). Unlike AskParameter, it asks in a
	// command procedure too, as VMS's /CONFIRM reads SYS$COMMAND; nil
	// when there is no terminal to ask at.
	AskConfirm func(prompt string) (reply string, ok bool)

	// TypeDCL types spec if it names something only DCL has (SYS$INPUT
	// in a procedure, a file DCL's OPEN opened), reporting whether it
	// did.
	TypeDCL func(spec string) (handled bool, err error)

	// InputStream reports whether spec names SYS$INPUT, itself or
	// through logical names (LINK's SYS$INPUT/OPTIONS).
	InputStream func(spec string) bool

	// ParseTime reads a time as DCL takes one in a qualifier's value: an
	// absolute time, TODAY, TOMORROW, or YESTERDAY, or a combination with
	// a delta (BACKUP's /SINCE and /BEFORE). ok is false for text that
	// isn't one.
	ParseTime func(text string) (uint64, bool)

	// VerifyImage reports whether image verification is on, when a
	// utility shows the lines it reads from a file (LINK's options
	// files).
	VerifyImage func() bool

	// LendTerminal runs a host program at the terminal, nothing else reading
	// the keys while it does (EDIT). Without one (a session not at the
	// console's line, whose terminal the host's isn't), a program has the
	// DCL's output and no input.
	LendTerminal func(cmd *exec.Cmd) error

	// Remote says the command was typed at a terminal that isn't the
	// console's line, whose keyboard the host's isn't: EDIT, which runs a
	// host editor at the host's terminal, is refused there.
	Remote bool

	// Yield is a yield point of a long command (dclshell's cmdyield.go):
	// called between two whole RMS operations, it may give the machine up
	// to the other processes, reporting whether it did. Nil, as in tests,
	// it never does.
	Yield func() bool

	// Wait waits, the machine given to the other processes, until ready
	// reports true, or limit has passed, or an attention key (Ctrl/Y,
	// Ctrl/C) is typed (dclshell's CommandWait). waited is false where the
	// command can't wait, nothing else running meanwhile; interrupted
	// says a key ended the wait, which DCL acts on when the command is
	// done, so the command stops. ready is called while the process
	// waits, and must change nothing. Nil, as in tests, nothing waits.
	Wait func(ready func() bool, limit time.Duration) (waited, interrupted bool)

	// ForcedExit takes a forced exit (STOP/QUEUE/ENTRY of the batch job)
	// that ended Wait, reporting its status, or false if none did
	// (dclshell's TakeCommandForcedExit). Nil, as in tests, none does.
	ForcedExit func() (uint32, bool)

	// KeepStatus says the command leaves $STATUS as it was, as one a
	// Ctrl/Y ended does (an operator-assisted MOUNT; dclshell's
	// KeepCommandStatus). Nil, as in tests, $STATUS is set as usual.
	KeepStatus func()

	// Offload runs work, a command's computation, on a goroutine of its own
	// while the command's process waits and the machine runs the others
	// (dclshell's offload.go), and returns when work has. work is given its
	// baton, which runs a call of its own where RMS may be used; a nil call
	// reports at once whether the command's process has been deleted. Nil,
	// as in tests, work runs at once.
	Offload func(work func(baton func(call func()) error))

	// inWork is the baton of the offloaded work running now, nil when none
	// is; batonHeld is set while a call of the work's runs with it
	// (withBaton).
	inWork    func(call func()) error
	batonHeld bool
}

// LineRead says how a CommandIO read ended.
type LineRead int

const (
	// LineReadText is a line read.
	LineReadText LineRead = iota

	// LineReadEnd is the input's end: Ctrl/Z at the terminal, the end of a
	// procedure's data lines.
	LineReadEnd

	// LineReadCancelled is a read a Ctrl/C ended, while the command takes
	// Ctrl/C (CommandIO.TakeCtrlC).
	LineReadCancelled

	// LineReadResumed is a read a Ctrl/Y ended, after which DCL's Ctrl/Y
	// level was left by CONTINUE: the command goes on.
	LineReadResumed

	// LineReadStopped is a read after which the command ends at once: a
	// Ctrl/Y after which DCL's Ctrl/Y level was left any other way (EXIT,
	// STOP, a command that runs an image), or a hang-up.
	LineReadStopped
)

// CommandIO is the terminal I/O of a command DCL does in Go where VMS
// runs an image that talks with its user (EDIT/EDT; docs/planning/PHASE-166
// - EDT plan and core.md, subtask 2). Its reads wait as an image's do, the
// CPU given to the other processes, and a Ctrl/Y typed meanwhile
// interrupts the command as it would the image: DCL's Ctrl/Y level is read
// at once, the command paused, and CONTINUE lets it go on.
type CommandIO struct {
	// ReadLine reads a line of SYS$INPUT, at most maxLen bytes: at the
	// terminal, after prompt; otherwise a procedure's next data line, with
	// no prompt written.
	ReadLine func(prompt string, maxLen int) (line string, how LineRead)

	// ReadKey reads one key at the terminal, as a screen editor reads
	// (EDT's screen): unechoed, its bytes a character, a control
	// character, or a whole escape sequence. How it ends is as ReadLine's;
	// a terminal that reads no keys (KeyReads) gives LineReadEnd.
	ReadKey func() (key string, how LineRead)

	// KeyReads reports whether the terminal reads a key at a time
	// (ReadKey): whether govax drives it.
	KeyReads func() bool

	// InputIsTerminal reports whether SYS$INPUT is the terminal.
	InputIsTerminal func() bool
	// OutputIsTerminal reports whether SYS$OUTPUT is the terminal.
	OutputIsTerminal func() bool

	// TakeCtrlC says whether the command takes Ctrl/C, as an image does
	// with a Ctrl/C AST: while it does, a Ctrl/C ends a read as
	// LineReadCancelled, and one typed between reads is noted (Cancelled).
	TakeCtrlC func(on bool)

	// Cancelled reports whether a Ctrl/C the command takes was typed
	// since it last asked or read, and forgets it.
	Cancelled func() bool

	// WriteTerminal writes text to the terminal as it is, each "\n" a CR
	// LF, after what DCL has written: for a command that writes what
	// isn't whole lines (EDT's CRs and escape sequences), which the
	// command's output, a record per line, would hold back. Like an
	// image's write it waits while the terminal's output queue is full
	// or Ctrl/S stops it, the other processes running, so that a Ctrl/C
	// typed as a long output scrolls comes while the command still writes.
	WriteTerminal func(text string)

	// WriteTerminalRaw is WriteTerminal unformatted, as IO$M_NOFORMAT:
	// the driver neither wraps a row at the width nor expands a tab
	// (EDT's screen, whose escape sequences move the cursor). Nil where
	// WriteTerminal is all there is.
	WriteTerminalRaw func(text string)
}

// offload runs work as an offloaded computation (Offload): what it reads
// through RMS it reads by withBaton. Nothing that work does may write to
// the command's output.
func (c *Context) offload(work func()) {
	if c.Offload == nil {
		work()

		return
	}

	c.Offload(func(baton func(call func()) error) {
		c.inWork = baton

		defer func() { c.inWork = nil }()

		work()
	})
}

// withBaton runs call, which uses RMS, where RMS may run: at once, on the
// command's own goroutine; from offloaded work, by its baton (offload). Its
// error is the baton's: the command's process has been deleted, and call
// didn't run.
func (c *Context) withBaton(call func()) error {
	if c.inWork == nil || c.batonHeld {
		call()

		return nil
	}

	return c.inWork(func() {
		c.batonHeld = true

		defer func() { c.batonHeld = false }()

		call()
	})
}

// yielding makes the command's RMS session take the command's yield point
// (Yield) in its own loops over files and blocks (rms's yield.go), until
// the call it returns. A long command starts with
//
//	defer c.yielding()()
func (c *Context) yielding() (restore func()) {
	if c.Yield == nil || c.ContainerSession == nil {
		return func() {}
	}

	return c.ContainerSession.Yielding(c.Yield)
}

// yieldPoint is a yield point of the command's own loop (Yield): it
// reports whether the machine was given up.
func (c *Context) yieldPoint() bool {
	return c.Yield != nil && c.Yield()
}

// yieldRecords is how many records, lines, or blocks a command's loop
// handles between two of its yield points.
const yieldRecords = 128

// recordYield is a yield point every yieldRecords iterations of a loop: n
// counts them from 0.
func (c *Context) recordYield(n int) {
	if n > 0 && n%yieldRecords == 0 {
		c.yieldPoint()
	}
}

// Printf writes to the DCL's output.
//
// A format that begins with "%%" writes a message, such as
// "%%COPY-S-COPIED, ...". Its lines are written with the fields of the
// process's message mask, which SET MESSAGE changes, as VMS's utilities
// write theirs through $PUTMSG: after SET MESSAGE with only the text on,
// VMS 7.1's DIRECTORY wrote "No files found" (testdata/msg214b's Q12).
// Nothing else that a command writes is changed, and nothing at all for
// a process that shows all four fields.
func (c *Context) Printf(format string, args ...any) {
	if c.RTL != nil && strings.HasPrefix(format, "%%") && c.RTL.MessageMask() != vmserrors.AllFields {
		fmt.Fprint(c.Out, c.RTL.ShapeMessage(fmt.Sprintf(format, args...)))

		return
	}

	fmt.Fprintf(c.Out, format, args...)
}
