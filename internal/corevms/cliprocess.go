package corevms

import (
	"strings"

	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/lnm"
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmserrors"
)

// Processes that run a command interpreter
// (docs/planning/PHASE-48 - LIB_SPAWN.md).
//
// On VMS, an interactive or spawned process doesn't run one image and
// end: it runs a command language interpreter (CLI), normally DCL, which
// reads commands and runs an image for each, one after another, in the
// same process, until it logs out. LIB$SPAWN creates such a process to
// run one command (or the commands it reads from its SYS$INPUT), and
// $CREPRC creates one when the image it's given is LOGINOUT.EXE, the
// image that logs a process in and starts its CLI.
//
// govax's CLI for these processes is the console's own DCL, run for the
// process (internal/dclshell's subcli.go; Decision 8 in
// docs/planning/PHASE-43 - processes.md). It belongs to the console, as DCL's
// symbols and image activation do, so corevms reaches it through the
// CommandInterpreter the console installs on the System.
// Everything else about the process (its creation, its SYS$ names, its
// deletion when the CLI logs out) is the same as for a process created
// to run an image.

// CommandInterpreter is the subprocess CLI, as the System sees it. The
// console provides it (System.Interpreter).
type CommandInterpreter interface {
	// Start sets up the CLI in env, a new process the scheduler has just
	// given the CPU, as cli asks, and leaves the CPU at the CLI's first
	// instruction, in supervisor mode on the supervisor stack
	// (ResumeInterpreter): the process runs from there. The CLI's code
	// ends with a $EXIT of its final status when it logs out, which
	// deletes the process. It sets env.CLI.
	Start(env *Environment, cli *CLIStartup) error

	// InheritSymbols gives child, a process LIB$SPAWN is creating,
	// copies of parent's CLI symbols.
	InheritSymbols(parent, child *Environment)
}

// CLIStartup is what a process's command interpreter is to do first.
type CLIStartup struct {
	// Command is the one command the CLI runs before it logs out, as
	// LIB$SPAWN's command-string gives it. Empty: the CLI reads its
	// commands from SYS$INPUT until the end of the input or LOGOUT.
	Command string

	// Prompt is the prompt the CLI writes before reading a command from
	// the terminal; empty for DCL's "$ ".
	Prompt string

	// Login is set for LOGINOUT's CLI, which logs a job in rather than
	// running a spawned command: reading a file or a mailbox, it echoes
	// each command (DCL's verify, on in a job that isn't interactive),
	// and it ends with LOGOUT's report (LogoutReport).
	Login bool

	// Batch, when set, is the batch job a LOGINOUT CLI runs (batch.go):
	// the login procedures, then the job's files, each at command level
	// 0, and LOGOUT's report.
	Batch *BatchJob

	// Interactive, when set, is the interactive login a LOGINOUT CLI
	// starts (interactive.go): the welcome and the last logins written,
	// the home and the login procedures, then commands from the terminal.
	Interactive *InteractiveLogin

	// Authorized, when set, is the home and login procedure of a detached
	// LOGINOUT process RUN/AUTHORIZE logged in (authorizeLogin): its DCL
	// sets the home and runs the login procedures, as a batch job's
	// does, then reads its input.
	Authorized *InteractiveLogin
}

// InteractiveLogin is what an interactive login's CLI does first
// (CLIStartup.Interactive): the account's home and login procedure.
type InteractiveLogin struct {
	// LGICMD is the account's login procedure, "" for
	// SYS$LOGIN:LOGIN.COM; Device and Directory its home, SYS$LOGIN.
	LGICMD            string
	Device, Directory string
}

// isLoginout reports whether image names LOGINOUT.EXE, the image
// $CREPRC is given to start a process with a CLI (on VMS,
// SYS$SYSTEM:LOGINOUT.EXE). Only the name counts: govax has no
// LOGINOUT.EXE to find, its CLI being Go.
func isLoginout(image string) bool {
	name := strings.ToUpper(image)

	if i := strings.LastIndexAny(name, ":]>"); i >= 0 {
		name = name[i+1:]
	}

	name, _, _ = strings.Cut(name, ";")
	name = strings.TrimSuffix(name, ".")

	return name == "LOGINOUT" || name == "LOGINOUT.EXE"
}

// LoginCommandFile is the file a LOGINOUT process's DCL reads its
// commands from, when its SYS$INPUT is a process-permanent file on a
// volume or the host, not a terminal, mailbox, or NL:: the input's name
// as the process was given it, and true. DCL runs such a file as a
// command procedure at level 0, its labels and GOTO working and its
// lines continued, as VMS 7.1's DCL ran RUN/DETACHED LOGINOUT's input
// (docs/planning/PHASE-174 - RUN process.md, A.7, 6).
func (env *Environment) LoginCommandFile() (string, bool) {
	if env.startupInput == "" {
		return "", false
	}

	entry, ok := env.permanentEntry("SYS$INPUT")
	if !ok || entry.IsTerminal() || entry.Handle().IsRecordDevice() {
		return "", false
	}

	return env.startupInput, true
}

// IsLoginout reports whether image names LOGINOUT.EXE (isLoginout), for
// RUN (Process), which looks for an image before creating the process
// but has no LOGINOUT.EXE to find.
func IsLoginout(image string) bool { return isLoginout(image) }

// startInterpreter is process startup's step for a process that runs a
// CLI (see prepareImage): the System's interpreter is started in it,
// and gives the process its CLI (Environment.CLI). cli nil is LOGINOUT's
// CLI, which reads SYS$INPUT. SS$_UNSUPPORTED if the console installed
// no interpreter. The CPU is left in the CLI's code, in supervisor mode.
func (env *Environment) startInterpreter(cli *CLIStartup) error {
	if env.Interpreter == nil {
		return vmserrors.New(ssUnsupported)
	}

	if cli == nil {
		cli = &CLIStartup{Login: true}
	}

	// DCL's own SYS$OUTPUT, at command level 0 (ppfdcl.go).
	if err := env.DefineCLIOutput(); err != nil {
		return err
	}

	return env.Interpreter.Start(env, cli)
}

// interpreterPSL is the PSL a command interpreter's code runs with:
// current and previous mode supervisor, interrupt priority level 0, and
// every flag clear.
const interpreterPSL = registers.PSL(uint32(registers.Supervisor)<<24 | uint32(registers.Supervisor)<<22)

// ResumeInterpreter puts the CPU, which holds env's context, in the
// command interpreter's code: in supervisor mode, at pc, with the
// supervisor stack pointer sp and the argument pointer ap, whatever mode
// and stack it was in (docs/planning/PHASE-210 - DCL in supervisor
// mode.md, Decisions 2 and 6).
//
// The interpreter's process begins this way, and so does every return to
// the interpreter when an image has ended. VMS's DCL, in its termination
// handler, restores the supervisor stack pointer to a known state and
// goes to the beginning of its main command loop (VAX/VMS Internals and
// Data Structures, 23.3.4): what the image left in its registers, its PSL,
// and its stack counts for nothing, and neither does anything that an
// AST or a change of mode left on the supervisor stack above sp. So:
//
//   - The PSL is new (interpreterPSL). A T bit or a trap enable that the
//     image set ends with the image.
//   - SP is sp, FP is 0, which ends the chain of call frames, and AP is
//     ap.
//   - The user stack pointer goes back to the user stack's high end, for
//     the next image, and for rundown, which deletes the image's stack
//     from there down.
//   - The kernel and executive stack pointers go back to where the
//     process began with them. An image that ended while a routine of
//     its own ran in one of those modes ($CMKRNL, $CMEXEC) left that
//     routine's frames there, and nothing returns to them. Without this,
//     each such end would cost the process part of a stack that no
//     rundown gives back.
func (env *Environment) ResumeInterpreter(pc, sp, ap uint32) {
	env.ResumeIn(registers.Supervisor, pc, sp, ap)
}

// ResumeIn is ResumeInterpreter for a command interpreter in mode. A
// process's interpreter is in supervisor mode (ResumeInterpreter).
// Process 1's is the console, in Go, and its mode is the one that the
// operator's commands left the CPU in: supervisor mode once the system
// has started, and whatever mode a console command set otherwise. The
// console gets the CPU back this way when an image that it started in
// user mode has ended (machine.Machine's Run).
//
// The stack pointers of the modes inside mode go back to where the
// process began with them, and user mode's to the user stack's high end,
// unless mode is one of those: then sp is that mode's pointer.
func (env *Environment) ResumeIn(mode registers.AccessMode, pc, sp, ap uint32) {
	c := env.cpu
	psl := c.PSL()

	// Leaving another mode: its stack pointer goes to its register, as
	// when any mode is left. (User mode's is then set anew.)
	if !psl.IS() && psl.CurMod() != mode {
		c.SetPR(registers.PrivReg(psl.CurMod()), c.GPR(registers.SP))
	}

	c.SetPSL(registers.PSL(uint32(mode)<<24 | uint32(mode)<<22))
	c.SetPR(registers.IPL, 0)
	env.mem.InvalidateProtection()

	if mode != registers.User {
		c.SetPR(registers.USP, UserStackTop)
	}

	// Stacks that BuildStacks made: process 1's are VMINIT's, whose
	// record is of the pointers as they were when it was adopted.
	if st := env.Stacks; st != nil && st.Base != 0 {
		if mode > registers.Kernel {
			c.SetPR(registers.KSP, st.KSP)
		}

		if mode > registers.Executive {
			c.SetPR(registers.ESP, st.ESP)
		}
	}

	c.SetGPR(registers.SP, sp)
	c.SetGPR(registers.FP, 0)
	c.SetGPR(registers.AP, ap)
	c.SetGPR(registers.PC, pc)
}

// CommandInput is where a CLI reads its commands: the process's
// SYS$INPUT (OpenCommandInput).
type CommandInput interface {
	// ReadLine reads the next command line. ok is false at the end of
	// the input. err is ErrWait while the line hasn't come yet (the
	// terminal's next line, a mailbox's next message): the caller, a
	// shim, returns it, and is called again.
	ReadLine(prompt string) (line string, ok bool, err error)

	// Interactive reports whether the input is the terminal, which is
	// prompted for.
	Interactive() bool
}

// RecallInput is a CommandInput that is the terminal, whose reads take a
// CLI's recall buffer and a recalled command's text (TerminalReadOptions).
type RecallInput interface {
	ReadLineWith(prompt string, opts TerminalReadOptions) (line string, ok bool, err error)
}

// maxCommandLength is the longest command line a CLI reads.
const maxCommandLength = 1024

// OpenCommandInput opens env's SYS$INPUT for its CLI to read commands
// from, as DCL opens SYS$INPUT when a process logs in:
//
//   - the process-permanent file process startup opened (ppfstart.go):
//     the terminal, prompted for, or a file, mailbox, or NL:, read a
//     record at a time through the entry;
//   - otherwise (a name startup couldn't open, or one defined as given)
//     the terminal, when SYS$INPUT isn't defined in the process table
//     (the process shares its creator's terminal) or names a terminal;
//   - a mailbox or NL:, read a message at a time, as RMS reads one
//     (recdevice.go); NL: is at its end at once;
//   - otherwise a file, whose records are the lines, read whole when
//     it's opened.
//
// It returns the input and SS$_NORMAL, or nil and the failure's status
// (RMS$_FNF for a file that isn't there, or the device's).
func (env *Environment) OpenCommandInput() (CommandInput, uint32) {
	if entry, ok := env.permanentEntry("SYS$INPUT"); ok {
		if entry.IsTerminal() {
			return terminalInput{env}, ssNormal
		}

		return entryInput{env, entry}, ssNormal
	}

	e, err := env.Logicals.Translate(lnm.ProcessTableName, "SYS$INPUT", lnm.User, 0)
	if err != nil || len(e.Equivalences) == 0 {
		return terminalInput{env}, ssNormal
	}

	if device, st := env.deviceName("SYS$INPUT"); st == 0 {
		if d, found := env.Devices.Find(device); found {
			switch d.DevClass {
			case iodev.DeviceClassTT:
				return terminalInput{env}, ssNormal
			case iodev.DeviceClassMailbox:
				dev, _, st := env.OpenRecordDevice(device, fabFACGet)
				if st != ssNormal {
					return nil, st
				}

				return recordInput{dev.(*recordDevice)}, ssNormal
			}
		}
	}

	name := e.Equivalences[0].Value

	if env.Session == nil {
		return nil, rmsFNF
	}

	loc, err := env.Session.Locate(name, false)
	if denied, ok := rms.IsDenied(err); ok && denied != nil && denied.Host {
		return nil, rmsPRV // a host file it may not use (vax.sysprv.host)
	}

	if err != nil {
		return nil, rmsFNF
	}

	records, _, err := env.Session.ReadRecordFile(loc, rms.TextRecords)
	if err != nil {
		return nil, rmsFNF
	}

	lines := make([]string, len(records))
	for i, r := range records {
		lines[i] = string(r)
	}

	return &fileInput{lines: lines}, ssNormal
}

// entryInput reads command lines from a process-permanent file that isn't
// the terminal (a subprocess's input file, mailbox, or NL:; ppfstart.go),
// a record each, through its entry's one stream.
type entryInput struct {
	env   *Environment
	entry *rms.PermanentEntry
}

func (in entryInput) ReadLine(string) (string, bool, error) {
	record, sts, err := in.env.rmsContext().GetPermanent(in.entry)
	if err != nil {
		return "", false, err
	}

	if sts&1 == 0 {
		return "", false, nil
	}

	return string(record), true, nil
}

func (entryInput) Interactive() bool { return false }

// terminalInput reads command lines from the terminal
// (readTerminalInput), prompting for each.
type terminalInput struct{ env *Environment }

func (t terminalInput) ReadLine(prompt string) (string, bool, error) {
	return t.env.readTerminalInput(prompt, maxCommandLength, TerminalReadOptions{})
}

// ReadLineWith is ReadLine with the CLI's recall buffer and starting text
// (RecallInput).
func (t terminalInput) ReadLineWith(prompt string, opts TerminalReadOptions) (string, bool, error) {
	return t.env.readTerminalInput(prompt, maxCommandLength, opts)
}

func (terminalInput) Interactive() bool { return true }

// recordInput reads command lines from a mailbox or NL:, a message each.
type recordInput struct{ dev *recordDevice }

func (r recordInput) ReadLine(string) (string, bool, error) {
	data, st, err := r.dev.Get()
	if err != nil {
		return "", false, err
	}

	if st != ssNormal {
		return "", false, nil
	}

	return string(data), true, nil
}

func (recordInput) Interactive() bool { return false }

// fileInput reads command lines from a file's records, read when it was
// opened.
type fileInput struct {
	lines []string
	next  int
}

func (f *fileInput) ReadLine(string) (string, bool, error) {
	if f.next >= len(f.lines) {
		return "", false, nil
	}

	f.next++

	return f.lines[f.next-1], true, nil
}

func (*fileInput) Interactive() bool { return false }

// StartupStatus is the status a command that couldn't activate its image
// ends with, as a process whose image can't be activated is deleted with
// it (startupStatus): RMS$_FNF for an image that isn't there, a system
// or RMS status the error carries, or SS$_ABORT.
func StartupStatus(err error) uint32 { return startupStatus(err) }
