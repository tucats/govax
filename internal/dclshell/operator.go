package dclshell

import "github.com/tucats/govax/internal/vmserrors"

// The operator's commands (docs/planning/PHASE-146 - commands in Go.md,
// Decisions 7 and 8). In a multiuser system a few commands change govax
// itself, or show what belongs to every user, not to the one who types
// them: they are the operator's, given only in the console session (the
// one logged in at OPA0:), and refused with GOVAX-E-NOTOPER in every other
// session. In single-user govax there is one user, the operator, and
// nothing is refused. At a console anyone may log in at (corevms's
// System.ConsoleReturns), the session needs SYSPRV as well, refused with
// GOVAX-E-OPERPRIV without it (docs/planning/PHASE-185 - console
// logins.md, D.11).

// operatorCommands are the operator's commands, by their grammar names,
// each with the name its refusal gives:
//
//   - SET DEBUG (SET DBG) sets the CPU's trace flags, which trace every
//     process, onto the console.
//   - SET RADIX is the console's radix, the machine's, which EXAMINE and
//     DEPOSIT read and write.
//   - SET EDITOR writes govax's configuration.
var operatorCommands = map[string]string{
	"SET_DEBUG":  "SET DEBUG",
	"SET_RADIX":  "SET RADIX",
	"SET_EDITOR": "SET EDITOR",
}

// isOperator reports whether the DCL running now is the operator's: in a
// multiuser system, process 1's own, or the console session's; in a
// single-user govax, every DCL.
func (c *Interpreter) isOperator() bool {
	cli := c.subCLI
	if cli == nil || !c.Multiuser() {
		return true
	}

	return cli.env.IsConsoleSession()
}

// OperatorOnly is GOVAX_NOTOPER for what, an operator's command, in a
// session that isn't the operator's, GOVAX_OPERPRIV at a returning
// console without SYSPRV, and nil where it may be given.
func (c *Interpreter) OperatorOnly(what string) error {
	if !c.isOperator() {
		return vmserrors.New(vmserrors.GOVAX_NOTOPER, what)
	}

	// The privilege is current, asked from DCL's mode, as a host file's
	// is (corevms's CommandPrivilege).
	if cli := c.subCLI; cli != nil && c.Multiuser() && cli.env.System.ConsoleReturns {
		if cli.env.CommandPrivilege("OPERATOR") != 0 {
			return vmserrors.New(vmserrors.GOVAX_OPERPRIV, what)
		}
	}

	return nil
}

// sessionVerbose reports whether the DCL running now has a SET VERBOSE of
// its own: a session's, in a multiuser system.
func (c *Interpreter) sessionVerbose() bool {
	return c.subCLI != nil && c.Multiuser()
}

// CommandVerbose is SET VERBOSE's setting for the DCL running now
// (dclcmd.Context.Verbose): a session's own in a multiuser system, which
// starts as the machine's, and otherwise the machine's.
func (c *Interpreter) CommandVerbose() bool {
	if c.sessionVerbose() && c.Shell.verboseSet {
		return c.Shell.verbose
	}

	return c.machine.Verbose
}

// SetSessionVerbose is SET VERBOSE (on) or SET NOVERBOSE in a session of a
// multiuser system, which sets the session's own; handled is false
// elsewhere, where SET VERBOSE is the machine's.
func (c *Interpreter) SetSessionVerbose(on bool) (handled bool) {
	if !c.sessionVerbose() {
		return false
	}

	c.Shell.verbose, c.Shell.verboseSet = on, true

	return true
}
