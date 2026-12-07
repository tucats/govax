package dclshell

import (
	"fmt"
	"strings"
	"time"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/uaf"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// SET PASSWORD (docs/planning/PHASE-151 - multiuser close-out.md, subtasks
// 4 and 6a): a user changes their own account's password, as the DCL
// Dictionary's SET PASSWORD describes and as VMS V7.1 did in the phase's
// probe (testdata/mu151, cases P01 to P07). It asks for the old password,
// the new one, and the new one again ("Old password:", "New password:",
// "Verification:"), none of them echoed, before it checks anything, so
// that a wrong old password can't be told from a bad new one by when the
// refusal comes. A verification that differs from the new password is
// asked for again. Then the new password is checked (its length, then its
// characters), then the old one, then that the two differ, and the
// password is changed in the authorization file. Each refusal leaves the
// password as it was and says so ("; password not changed").
//
// For readers new to VMS: a password is up to 32 letters, digits, dollar
// signs, and underscores. Case doesn't matter, and blanks typed in it are
// ignored ("MY PASSWORD" is MYPASSWORD), as in govax's logins (uaf's
// HashPassword). An account with no password (SYSTEM's and DEFAULT's,
// until the administrator gives them one) takes an empty old password:
// that is how SYSTEM gets its first password, at the console.
//
// A batch job has no terminal: SET PASSWORD reads the passwords from the
// job's data lines, the lines after it that don't start with "$", and
// with none there it does nothing, as VMS's did.
//
// govax's choices, unconfirmed by the probe (DEVIATIONS.md, Phase 151):
// where the characters' check and the "not different" check come, and
// their messages' text, made like the ones the probe saw; the minimum
// length 8 for every account, which VMS showed for SYSTEM's (govax's
// accounts don't record a minimum); no time limit on the reads, which
// VMS's had (%RMS-F-TMO); no password dictionary or history; and no
// /GENERATE, /SECONDARY, or /SYSTEM.

// passwordMinimum and passwordMaximum are the shortest and longest
// passwords SET PASSWORD takes.
const (
	passwordMinimum = 8
	passwordMaximum = 32
)

// notChanged ends each refusal's message, as VMS's do.
const notChanged = "; password not changed"

// SetPassword is SET PASSWORD for the account of the process whose DCL
// runs it.
func (c *Interpreter) SetPassword() error {
	if err := c.machine.RequireInit(); err != nil {
		return err
	}

	env := c.RTL
	if env == nil || env.System == nil {
		return vmserrors.New(vmserrors.CLI_NOVAX)
	}

	username := env.Process.Username

	f, err := env.System.Authorization()
	if err != nil {
		return err
	}

	rec, ok := f.Find(username)
	if !ok {
		return setPasswordError("CLI$_PWDNOTVAL", "PWDNOTVAL, old password validation error"+notChanged)
	}

	if rec.Flags&uaf.FlagLOCKPWD != 0 {
		return setPasswordError("CLI$_PWDLOCKED", "PWDLOCKED, password was locked to prevent change")
	}

	// The three passwords, the verification again until it matches.
	old, ok := c.readSecret("Old password: ")
	if !ok {
		return nil
	}

	newPassword, ok := c.readSecret("New password: ")
	if !ok {
		return nil
	}

	for {
		verification, ok := c.readSecret("Verification: ")
		if !ok {
			return nil
		}

		if passwordText(verification) == passwordText(newPassword) {
			break
		}

		fmt.Fprintln(c.terminalOut(), "%SET-I-PWDNOTVER, new password verification error; please try again")
	}

	if err := checkNewPassword(newPassword); err != nil {
		return err
	}

	if !oldPasswordValid(rec.Password, old) {
		return setPasswordError("CLI$_PWDNOTVAL", "PWDNOTVAL, old password validation error"+notChanged)
	}

	if rec.Password != "" && passwordText(old) == passwordText(newPassword) {
		return setPasswordError("SS$_PWDNOTDIF", "PWDNOTDIF, new password must be different from current password"+notChanged)
	}

	hash, err := uaf.HashPassword(passwordText(newPassword))
	if err != nil {
		return err
	}

	return env.System.UpdateAuthorization(func(f *uaf.File) error {
		r, ok := f.Find(username)
		if !ok {
			return setPasswordError("CLI$_PWDNOTVAL", "PWDNOTVAL, old password validation error"+notChanged)
		}

		r.Password, r.PasswordChanged = hash, time.Now()

		return nil
	})
}

// passwordText is a password as typed, the way it is kept: uppercase,
// with every blank taken out.
func passwordText(typed string) string {
	return strings.ToUpper(strings.Join(strings.Fields(typed), ""))
}

// oldPasswordValid reports whether typed is the password hash was made
// from; for an account with no password, whether typed is empty.
func oldPasswordValid(hash, typed string) bool {
	if hash == "" {
		return passwordText(typed) == ""
	}

	valid, err := uaf.CheckPassword(hash, passwordText(typed))

	return err == nil && valid
}

// checkNewPassword checks a new password against the rules, its length
// first (VMS checked it before the old password, the probe's P02), then
// its characters: only letters, digits, "$", and "_".
func checkNewPassword(typed string) error {
	text := passwordText(typed)

	if n := len(text); n < passwordMinimum || n > passwordMaximum {
		return setPasswordError("SS$_INVPWDLEN",
			fmt.Sprintf("INVPWDLEN, password length must be between %d and %d characters%s",
				passwordMinimum, passwordMaximum, notChanged))
	}

	for _, r := range text {
		if (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '$' && r != '_' {
			return setPasswordError("CLI$_PWDSYNTAX", "PWDSYNTAX, illegal password syntax"+notChanged)
		}
	}

	return nil
}

// setFacility is the SET utility's facility number, and severityFatal a
// condition value's severity field for a fatal error.
const (
	setFacility   = 119
	severityFatal = 4
)

// setPasswordError is one of SET PASSWORD's refusals, which VMS showed as
// SET's fatal errors (%SET-F-), the reason from CLI's or the system
// services' message: the condition value is SET's, with the message
// number of the condition the symbol names (govax's choice: no status
// was seen). text is the message after "SET-F-".
func setPasswordError(symbol, text string) error {
	number := vmsdef.Symbols[symbol] & 0xFFF8

	return vmserrors.ConditionError{Status: setFacility<<16 | number | severityFatal, Text: "SET-F-" + text}
}

// readSecret reads a password: at a terminal it shows prompt and reads a
// line without echoing it, so that the next prompt or message starts on
// the next row, as VMS's do; in a batch job it takes the procedure's
// next data line. ok is false at the terminal's end of file (Ctrl/Z), or
// with no data line.
//
// Who ends the row differs. A session's terminal echoes nothing of a
// no-echo read, its Return included, so SET PASSWORD writes the new line
// itself. Process 1's host terminal, with its echo turned off, still
// echoes the Return (the Unix terminal driver's ECHONL, the Windows
// console's line discipline), so nothing more is written there.
func (c *Interpreter) readSecret(prompt string) (string, bool) {
	if cli := c.subCLI; cli != nil {
		if cli.input == nil || !cli.input.Interactive() {
			return c.dataLine()
		}

		line, ok := cli.readSecret(prompt)
		fmt.Fprintln(c.terminalOut())

		return line, ok
	}

	// A driven console echoes nothing of a no-echo read, as a session's
	// terminal doesn't (drivenread.go).
	if c.consoleDriven() {
		line, ok, _ := c.readDriven(prompt, corevms.TerminalReadOptions{NoEcho: true}, false)
		fmt.Fprintln(c.terminalOut())

		return line, ok
	}

	if out := c.terminalOut(); out != nil {
		fmt.Fprint(out, prompt)
	}

	if c.TerminalEcho != nil {
		defer c.TerminalEcho(false)()
	}

	return c.ReadReply()
}

// dataLine is the current procedure's next data line, shown as image
// verification shows one; ok is false when the next line is a command,
// or there is no procedure.
func (c *Interpreter) dataLine() (string, bool) {
	level := c.currentLevel()
	if level == nil || level.source.plain {
		return "", false
	}

	record, ok := level.source.readData()
	if ok {
		c.showData(record)
	}

	return record, ok
}

// readSecret is the subprocess CLI's half of Interpreter.readSecret: a
// read of the terminal that echoes nothing and recalls nothing; Up and
// Down end it as Return does (Up at "Old password:" went on to "New
// password:" on VMS, the probe's P06).
func (cli *subprocessCLI) readSecret(prompt string) (string, bool) {
	for {
		err := cli.flush()
		if err == nil {
			break
		}

		cli.handBack(cliYield{kind: yieldWait, err: err})
	}

	opts := corevms.TerminalReadOptions{NoEcho: true}

	for {
		line, ok, err := cli.env.ReadCommandLineWith(prompt, maxTerminalLine, opts)
		if err == nil {
			return line, ok
		}

		cli.handBack(cliYield{kind: yieldWait, err: err})
	}
}
