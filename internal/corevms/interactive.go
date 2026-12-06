package corevms

import (
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// Interactive logins (docs/planning/PHASE-144 - interactive processes.md,
// Decision 1).
//
// On VMS, a user who presses Return at an idle terminal gets a process:
// the terminal driver asks the job controller for one, and the job
// controller creates a detached process on the terminal running
// LOGINOUT.EXE, with PRC$M_INTER. LOGINOUT asks for the username and
// password, logs the process in to the account, and starts DCL, which
// reads its commands from the terminal until the user logs out
// (*VAX/VMS Internals and Data Structures*, section 23.2).
//
// govax's job controller is Go code in process 1 (batch.go), and so is
// this. A front end that has a terminal line and a Login (BeginLogin's,
// the username and password having been checked) calls StartInteractive,
// which creates the process from the job controller, on the terminal,
// logged in, with DCL as its CLI. The terminal is the process's own:
// its job owns it, so the terminal's interrupt keys go to the job, and
// the process's SYS$INPUT, SYS$OUTPUT, and SYS$ERROR are the terminal.

// prcINTER is PRC$M_INTER, the flag the job controller creates an
// interactive login's process with (CREPRC_FLAGS %X400, VMS 7.1's,
// testdata/usr144).
var prcINTER = vmsdef.Symbols["PRC$M_INTER"]

// StartInteractive logs l in on t: a detached process on t, made by the
// job controller, logged in to l's account, whose CLI is DCL reading
// from t. t must be in the System's table (AddTerminal) and owned by no
// job. It returns the new process, or an error: $CREPRC's status as a
// vmserrors.VMSError, or SS$_NOSLOT with no job controller.
func (sys *System) StartInteractive(t *Terminal, l *Login) (*Environment, error) {
	jc := sys.jobController()
	if jc == nil {
		return nil, vmserrors.New(ssNoSlot)
	}

	device := "_" + t.device + ":"

	child, st := jc.CreateProcess(CreateRequest{
		Image: "LOGINOUT", Input: device, Output: device, Error: device,
		UIC: uint32(l.Record.UIC), Flags: prcINTER,
		jobController: true, terminal: t,
	})
	if st != ssNormal {
		return nil, vmserrors.New(st)
	}

	child.LogIn(l)
	child.Process.CreateFlags = prcINTER
	child.Startup.CLI = &CLIStartup{Login: true}

	return child, nil
}
