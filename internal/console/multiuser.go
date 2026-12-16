package console

import (
	"fmt"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/uaf"
)

// A multiuser system's console (docs/planning/PHASE-145 - the system
// loop.md, Decisions 3 and 4). Once it has booted, process 1 becomes the
// job controller, JOB_CONTROL, and gives up the console terminal; the
// operator's session is then an interactive process on the console's
// device, OPA0:, like any other user's, and the system loop (RunSystem)
// steps the machine.

// jobControllerName is process 1's name in a multiuser system, as VMS
// names the job controller.
const jobControllerName = "JOB_CONTROL"

// BecomeJobController makes process 1 a multiuser system's job
// controller, after boot (docs/planning/PHASE-145 - the system loop.md,
// Decision 3): it is renamed JOB_CONTROL and gives up the console
// terminal, which the operator's session takes. It keeps the identity
// boot gave it, SYSTEM's, with no login recorded: a login would be
// counted in SYSTEM's account, whose own last-login lines the operator
// then reads. It still owns what is the system's (the batch jobs it
// starts, the interactive processes it creates, the mounts, the page
// file). The system loop (RunSystem) then parks it. The host's gate,
// SYSPRV, is turned on. SET DEBUG's trace goes to the console from now
// on, through its terminal's driver when someone is logged in there
// (corevms's ConsoleMessages), on rows of its own, as the raw host
// terminal needs: installed once, here, not at each login at the console
// (docs/planning/PHASE-185 - console logins.md, D.12).
func (c *Console) BecomeJobController() error {
	if c.RTL == nil {
		return fmt.Errorf("there is no system to control")
	}

	if st := c.RTL.BecomeJobController(jobControllerName); st&1 == 0 {
		return fmt.Errorf("process 1 can't be named %s: %s", jobControllerName, c.RTL.StatusText(st))
	}

	// With several users, the host is the operator's: a host program, an
	// editor, or a host file needs SYSPRV, whatever vax.sysprv.host says
	// (docs/planning/PHASE-146 - commands in Go.md, Decision 6). The
	// configuration itself is left as it is.
	c.RTL.System.HostRequiresSYSPRV = true

	// The console's string pool, shared by every process, is closed
	// (internal/machine's stringpool.go; docs/SECURITY.md, finding S1-12).
	if err := c.CloseStringPool(); err != nil {
		return fmt.Errorf("the string pool can't be closed: %w", err)
	}

	c.CPU.SetDebugWriter(c.RTL.System.ConsoleMessages(c.CPU.DebugWriter()))

	return nil
}

// StartConsoleSession starts the operator's session on line, at the
// console's device: username's login (BeginLogin; its password was
// checked before boot), its home chosen as LogIn chooses process 1's in
// single-user govax (systemHome, the configured default volume's
// directory, for SYSTEM; else SYSTEM's own home when it is there, else
// the default volume's directory, else none), and its process created
// by the job controller (corevms's StartConsoleSession). Nothing runs
// until the system loop does. A multiuser system's console may log in
// any number of times (docs/planning/PHASE-185 - console logins.md):
// on the machine's goroutine, at boot or through
// corevms.System.PostConsoleLogin. The login at boot looks at no limit;
// a login at the console's dialog is LoginAtConsole.
func (c *Console) StartConsoleSession(line corevms.Line, username, systemHome string) (*corevms.Environment, error) {
	return c.startConsoleSession(line, username, systemHome, false)
}

// LoginAtConsole is StartConsoleSession for a login at the console's
// dialog, which is held to the interactive limit, MAXJOBS, and
// MAXACCTJOBS as any terminal's is (D.15; opa185's I01): a refusal is a
// corevms.LoginError, and nothing is started.
func (c *Console) LoginAtConsole(line corevms.Line, username, systemHome string) (*corevms.Environment, error) {
	return c.startConsoleSession(line, username, systemHome, true)
}

// startConsoleSession is StartConsoleSession's and LoginAtConsole's.
func (c *Console) startConsoleSession(line corevms.Line, username, systemHome string, limits bool) (*corevms.Environment, error) {
	if c.RTL == nil {
		return nil, fmt.Errorf("there is no system to log in to")
	}

	sys := c.RTL.System

	l, err := sys.BeginConsoleLogin(username, true)
	if err != nil {
		return nil, err
	}

	if limits {
		if err := sys.CheckLoginLimits(l); err != nil {
			return nil, err
		}
	}

	var home *corevms.InteractiveLogin

	if l.Record.Username == uaf.SystemRecord().Username {
		device, directory := l.Record.Device, l.Record.Directory

		if systemHome != "" {
			device, directory = splitHome(systemHome)
		}

		if !c.HomeExists(device, directory) {
			var ok bool
			if device, directory, ok = c.VolumeDefault(); !ok {
				device, directory = "", "" // no home, as LogIn leaves the host's directory
			}
		}

		home = &corevms.InteractiveLogin{LGICMD: l.Record.LGICMD, Device: device, Directory: directory}
	}

	return sys.StartConsoleSession(line, l, home)
}
