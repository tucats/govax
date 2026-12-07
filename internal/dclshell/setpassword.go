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

// SET PASSWORD (docs/planning/PHASE-151 - multiuser close-out.md, subtask
// 4): a user changes their own account's password, as the DCL
// Dictionary's SET PASSWORD describes. It asks for the old password, the
// new one, and the new one again ("Old password:", "New password:",
// "Verification:"), none of them echoed, and changes the password in the
// authorization file if the old one is right, the two new ones match, and
// the new one is a valid password. Otherwise it shows why and leaves the
// password as it was.
//
// For readers new to VMS: a password is up to 32 letters, digits, dollar
// signs, and underscores. Case doesn't matter, and blanks typed in it are
// ignored ("MY PASSWORD" is MYPASSWORD), as in govax's logins (uaf's
// HashPassword). An account with no password (SYSTEM's and DEFAULT's,
// until the administrator gives them one) takes an empty old password:
// that is how SYSTEM gets its first password, at the console.
//
// govax's choices, unconfirmed by a probe (DEVIATIONS.md, Phase 151): the
// old password is checked as soon as it is typed, before the new one is
// asked for; the minimum length is 6, VMS's default PWDMINIMUM, which
// govax's accounts don't record; there is no password dictionary or
// history; the messages from the system service facility show as SYSTEM's
// and CLI's as SET's; and /GENERATE, /SECONDARY, and /SYSTEM are not
// provided.

// passwordMinimum and passwordMaximum are the shortest and longest
// passwords SET PASSWORD takes.
const (
	passwordMinimum = 6
	passwordMaximum = 32
)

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

	// The passwords are typed at the terminal: a batch job has none.
	if cli := c.subCLI; cli != nil && (cli.input == nil || !cli.input.Interactive()) {
		return vmserrors.ConditionError{
			Status: setFacility<<16 | vmsdef.LibrarySymbols["SHR$_NOTTERM"]&^7 | severityFatal,
			Text:   "SET-F-NOTTERM, input device is not a terminal",
		}
	}

	username := env.Process.Username

	f, err := env.System.Authorization()
	if err != nil {
		return err
	}

	rec, ok := f.Find(username)
	if !ok {
		return setPasswordError("CLI$_PWDNOTVAL", "SET-E-PWDNOTVAL, old password validation error - password unchanged")
	}

	if rec.Flags&uaf.FlagLOCKPWD != 0 {
		return setPasswordError("CLI$_PWDLOCKED", "SET-E-PWDLOCKED, password was locked to prevent change")
	}

	old, ok := c.readSecret("Old password: ")
	if !ok {
		return nil
	}

	if !oldPasswordValid(rec.Password, old) {
		return setPasswordError("CLI$_PWDNOTVAL", "SET-E-PWDNOTVAL, old password validation error - password unchanged")
	}

	newPassword, ok := c.readSecret("New password: ")
	if !ok {
		return nil
	}

	verification, ok := c.readSecret("Verification: ")
	if !ok {
		return nil
	}

	if passwordText(newPassword) != passwordText(verification) {
		return setPasswordError("CLI$_PWDNOTVER", "SET-E-PWDNOTVER, new password verification error - password unchanged")
	}

	if err := checkNewPassword(rec.Password, newPassword); err != nil {
		return err
	}

	hash, err := uaf.HashPassword(passwordText(newPassword))
	if err != nil {
		return err
	}

	return env.System.UpdateAuthorization(func(f *uaf.File) error {
		r, ok := f.Find(username)
		if !ok {
			return setPasswordError("CLI$_PWDNOTVAL", "SET-E-PWDNOTVAL, old password validation error - password unchanged")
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

// checkNewPassword checks a new password against the rules: only letters,
// digits, "$", and "_"; from passwordMinimum to passwordMaximum characters;
// and not the password it replaces.
func checkNewPassword(oldHash, typed string) error {
	text := passwordText(typed)

	for _, r := range text {
		if (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '$' && r != '_' {
			return setPasswordError("CLI$_PWDSYNTAX", "SET-E-PWDSYNTAX, illegal password syntax")
		}
	}

	if n := len(text); n < passwordMinimum || n > passwordMaximum {
		return setPasswordError("SS$_INVPWDLEN",
			fmt.Sprintf("SYSTEM-F-INVPWDLEN, password length must be between %d and %d characters", passwordMinimum, passwordMaximum))
	}

	if oldHash != "" {
		if same, err := uaf.CheckPassword(oldHash, text); err == nil && same {
			return setPasswordError("SS$_PWDNOTDIF", "SYSTEM-F-PWDNOTDIF, new password must be different from current password")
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

// setPasswordError is one of SET PASSWORD's failures: the condition
// value the symbol names, and the message that DCL shows.
func setPasswordError(symbol, text string) error {
	return vmserrors.ConditionError{Status: vmsdef.Symbols[symbol], Text: text}
}

// readSecret shows prompt at the process's terminal and reads a line
// without echoing it, as a password is read, so that the next prompt or
// message starts on the next row, as VMS's do. ok is false at the
// terminal's end of file (Ctrl/Z).
//
// Who ends the row differs. A session's terminal echoes nothing of a
// no-echo read, its Return included, so SET PASSWORD writes the new line
// itself. Process 1's host terminal, with its echo turned off, still
// echoes the Return (the Unix terminal driver's ECHONL, the Windows
// console's line discipline), so nothing more is written there.
func (c *Interpreter) readSecret(prompt string) (string, bool) {
	if cli := c.subCLI; cli != nil {
		line, ok := cli.readSecret(prompt)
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

// readSecret is the subprocess CLI's half of Interpreter.readSecret: a
// read of the terminal that echoes nothing and recalls nothing.
func (cli *subprocessCLI) readSecret(prompt string) (string, bool) {
	for {
		err := cli.flush()
		if err == nil {
			break
		}

		cli.handBack(cliYield{kind: yieldWait, err: err})
	}

	// An empty recall list, not nil: Up recalls nothing, where a nil one
	// would recall the terminal's own last line.
	opts := corevms.TerminalReadOptions{Recall: []string{}, NoEcho: true}

	for {
		line, ok, err := cli.env.ReadCommandLineWith(prompt, maxTerminalLine, opts)
		if err == nil {
			return line, ok
		}

		cli.handBack(cliYield{kind: yieldWait, err: err})
	}
}
