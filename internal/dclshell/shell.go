package dclshell

import (
	"io"
	"time"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/dcl"
	"github.com/tucats/govax/internal/lnm"
	"github.com/tucats/govax/internal/rms"
)

// Shell is one process's DCL: the process its commands act for, and the
// state DCL keeps for it (symbols, command levels, $STATUS, open files,
// ...). Process 1's is the console's own (Console.home); each process
// that runs a CLI has one of its own (subcli.go). Console embeds the one
// whose commands run now, so its fields read as the console's: c.RTL,
// c.Out, c.levels.
type Shell struct {
	// batchBase is the command levels a batch job's DCL doesn't count:
	// 1 while one of the job's files runs, at a level of its own that is
	// the job's level 0 (dclbatch.go); 0 otherwise.
	batchBase int

	// RTL is the process the commands act for: Phase 10's SYS$/LIB$
	// calling-convention environment, which also backs the console's
	// cpu.SystemServices (services.go). Process 1's is created fresh
	// alongside the Engine on every Init/Zero/VMINIT (init_vax.go), since
	// it's addressed through the same CPU/Memory pair.
	RTL *corevms.Environment

	// Logicals is the process's logical-name database (internal/lnm,
	// Phase 25). Process 1's is built once, in New, with the standard VMS
	// tables and the process-permanent terminal names, the way a VMS
	// process gets them at login rather than per-INIT, and survives
	// ZERO.
	Logicals *lnm.Database

	// ContainerSession is docs/planning/PHASE-23 - Files-11 console cmds.md's
	// operator-console state for working with an already-mounted ODS-2
	// container's files: the current default device/directory (SET DEFAULT/SHOW
	// DEFAULT) a partial file spec typed at the console resolves against, plus
	// (via its own Mounts field, set to the console's *rms.MountTable -- see
	// NewSession's own doc comment) the shared lookup helper
	// DIRECTORY/DELETE/PURGE/COPY/TYPE all need. Named "ContainerSession"
	// rather than "Files" to avoid reading as a collision with
	// internal/rms.Context.Files -- that's a running VAX *program*'s own
	// open-file table (Phase 22), not this default-directory state.
	// Process 1's is built once, in New, and survives an address-space
	// wipe.
	ContainerSession *rms.Session

	// Out is where the commands' output goes: for process 1, the
	// console's terminal stream, which also backs XFC$CONSOLE_WRITE and
	// every other console output path; for another process, its
	// SYS$OUTPUT (subcli.go's cliOutput).
	Out io.Writer

	// command is the last command this DCL parsed, kept with the
	// questions its image has asked about it (the CLI$ routines,
	// Environment.CLI's Command; docs/planning/PHASE-142 - DCL API
	// support.md, Decision 4). Each command DCL parses replaces it.
	command *dcl.Query

	// spawnNoLog is SPAWN/NOLOG's while the SPAWN runs: DCL's messages
	// about the subprocess are left out (spawncmd.go).
	spawnNoLog bool

	// commands is the process's own command table, the verbs SET COMMAND
	// added or deleted over the system's grammar (setcommand.go); nil
	// until SET COMMAND changes it.
	commands *commandTable

	// subCLI is the process's CLI, nil in process 1's DCL.
	subCLI *subprocessCLI

	// sliceStart is when the command running now started or last gave the
	// CPU up at a yield point, and yieldPoints the yield points it has
	// passed since (cmdyield.go).
	sliceStart  time.Time
	yieldPoints int

	// verbose is SET VERBOSE's for a session of a multiuser system, its
	// own (operator.go); verboseSet says it has one yet. Process 1's DCL,
	// and every DCL of a single-user govax, use the Machine's.
	verbose    bool
	verboseSet bool

	// recall is the session's recall buffer (recall.go): nil until first
	// used, unless the console gave process 1 its own. recalled is the
	// command RECALL put back to be the next command line ("" for none),
	// and recallRan says the command typed at the terminal just now was
	// RECALL, which isn't stored.
	recall    CommandRecall
	recalled  string
	recallRan bool

	// quit is set by EXIT at the terminal and by LOGOUT (Quit); read
	// via Console.Running.
	quit bool

	// Verify is DCL's procedure verification, SET VERIFY's: whether a
	// command procedure's lines are shown as they're read; verifyImage
	// is image verification, whether its data lines are (dclverify.go).
	// verifyPrefix is SET PREFIX's control string, and echo the line a
	// procedure is about to run, until it is shown.
	Verify       bool
	verifyImage  bool
	verifyPrefix string
	echo         *pendingEcho

	// dclSymbols are the DCL symbols assignments at the prompt define
	// (dclsym.go): foreign commands and command abbreviations, global
	// and local.
	dclSymbols dclSymbolTable

	// levels is the input stack (procedure.go): the command levels above
	// the terminal, one for each command procedure being run, innermost
	// last. Each has its own local symbol table in dclSymbols.
	levels []*commandLevel

	// procedureInput is the process-permanent file the levels' SYS$INPUT
	// names while a command procedure runs, nil at level 0 (dclppf.go).
	procedureInput *rms.PermanentEntry

	// imageRan says the command a procedure just ran was one VMS runs as
	// an image, not one DCL performs itself (dclinput.go): the data lines
	// after it that nothing read are skipped (SKPDAT), where after one of
	// DCL's own commands a data line is read as a command.
	imageRan bool

	// chained is what the image a command ran left for DCL to run next
	// (LIB$DO_COMMAND, LIB$RUN_PROGRAM; dclchain.go), nil for nothing.
	chained *chainedCommand

	// pauseContinued is set when CONTINUE resumes an image LIB$PAUSE
	// paused at command level 0, whose end then leaves $STATUS
	// (dclpause.go).
	pauseContinued bool

	// pauseExited is set when EXIT at LIB$PAUSE's prompt lets process
	// 1's image exit, its exit handlers called: $STATUS is then
	// SS$_NORMAL, whatever status the image exits with (dclpause.go).
	// forcedExit is set when a Ctrl/Y made process 1's image exit
	// (exitInterruptedImage): $STATUS stays as it was.
	// interruptingImage is set while the Ctrl/Y level is read for a
	// procedure with process 1's image stopped in the middle of its run
	// (HandleAttention).
	pauseExited       bool
	forcedExit        bool
	interruptingImage bool

	// controlYLevelActive is set while DCL reads the Ctrl/Y level
	// (dclcontroly.go); controlYTaken says a Ctrl/Y stopped the image a
	// procedure's line ran, for the procedure to act on. stopping is set
	// by STOP until every command level has ended, and afterStop is the
	// command typed at the Ctrl/Y level that runs once they have.
	controlYLevelActive *controlYPrompt
	controlYTaken       bool

	// interruptEnd is what process 1's Ctrl/Y level at command level 0
	// decided for the image it interrupted, once the run it stopped is
	// over (FinishInterrupt): the debugger, or the image's end.
	interruptEnd interruptAction

	// interruptStatus is $STATUS, and the error it came from, as the
	// Ctrl/Y level left it when it ended the image: FinishInterrupt
	// gives it back once the run is over, as VMS's DCL keeps $STATUS
	// after Ctrl/Y and EXIT (testdata/mnt191's F01).
	interruptStatus    uint32
	interruptStatusErr error

	stopping       bool
	stopExit       procedureExit
	controlYUnwind *commandLevel
	afterStop      func() error

	// control is the process's SET [NO]CONTROL settings (dclcontroly.go),
	// which LIB$DISABLE_CTRL and LIB$ENABLE_CTRL change too (libcli.go).
	control controlKeys

	// terminalFlow is the terminal's IF blocks (dclif.go): command level
	// 0's, whose lines cmd/govax's prompt reads.
	terminalFlow flowState

	// status is $STATUS, the last command's condition value, and
	// commandStatus what the command being dispatched says about it
	// (dclstatus.go). statusSet is set each time a command sets $STATUS,
	// for the procedure loop's ON check, and statusHandled when the
	// command acted on it already (branchStatus). statusErr is the error
	// $STATUS came from, if any.
	status        uint32
	statusErr     error
	commandStatus commandStatus
	statusSet     bool
	statusHandled bool

	// ownStatus is the status of the last command itself, which a
	// command that leaves $STATUS alone still has: SS$_NORMAL. RETURN
	// gives it to $STATUS (dclcall.go).
	ownStatus uint32

	// endStatus is the status a procedure that ends now (EXIT with no
	// status, or its end of file) ends with, and endStatusErr its error:
	// $STATUS's, except after an /ERROR or /END_OF_FILE branch, which
	// leaves $STATUS the failure's and endStatus CLI$_NORMAL
	// (dclstatus.go).
	endStatus    uint32
	endStatusErr error

	// dclFiles are the files DCL's OPEN has open (dclfile.go), by their
	// process-permanent files, those whose logical names are gone too.
	dclFiles map[*rms.PermanentEntry]*dclOpenFile

	// searchStreams are F$SEARCH's streams (dcllexfile.go), by stream
	// id: where each search has got to.
	searchStreams map[int32]*searchStream

	// deviceStreams are F$DEVICE's streams (dcllexfile.go), by stream
	// id, 0 for the one used without an id.
	deviceStreams map[int32]*deviceStream

	// processContexts are F$CONTEXT's contexts (dcllexcontext.go), by
	// number, and lastContext the last number given one.
	processContexts map[int32]*processContext
	lastContext     int32
}
