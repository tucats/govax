package dclshell

import (
	"errors"
	"fmt"
	"strings"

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
// The new password must meet the account's rules (uaf's newpassword.go;
// docs/planning/PHASE-153 - password expiration.md, Decision 5): at least
// the account's minimum length (AUTHORIZE's /PWDMINIMUM) and at most 32,
// only those characters, not the password the account has now, and not
// one in its history list, unless the account has DISPWDHIS. The change
// a login forces on an expired password applies the same rules, and says
// a refusal in the same words (passwordRefusal). A change made clears the
// password's pre-expiry and the PWD_EXPIRED flag, and remembers the new
// password in the history list.
//
// govax's choices, unconfirmed by the probes (DEVIATIONS.md, Phases 151
// and 153): where the characters' check comes, and its message's text,
// made like the ones the probe saw; no time limit on the reads, which
// VMS's had (%RMS-F-TMO); a dictionary of govax's own (uaf's
// dictionary.go; docs/SECURITY.md, finding S1-9), checked last, unless
// the account has DISPWDDIC; and no /GENERATE, /SECONDARY, or /SYSTEM.

// notChanged ends most refusals' messages, as VMS's do.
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

	if err := setPasswordRefusal(rec, rec.CheckPasswordForm(newPassword)); err != nil {
		return err
	}

	if !oldPasswordValid(rec.Password, old) {
		return setPasswordError("CLI$_PWDNOTVAL", "PWDNOTVAL, old password validation error"+notChanged)
	}

	now, limits := env.System.Now(), env.PasswordHistoryLimits()

	if err := setPasswordRefusal(rec, rec.CheckPasswordReuse(newPassword, now, limits)); err != nil {
		return err
	}

	return env.System.UpdateAuthorization(func(f *uaf.File) error {
		r, ok := f.Find(username)
		if !ok {
			return setPasswordError("CLI$_PWDNOTVAL", "PWDNOTVAL, old password validation error"+notChanged)
		}

		return r.ChangePassword(passwordText(newPassword), now, limits)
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

// passwordRefusal is how a refusal of a new password reads, as VMS 7.1
// wrote it (testdata/pwd153): the condition's symbol, and its message's
// text after the "%FACILITY-F-" prefix, in lowercase as SET PASSWORD shows
// it; the forced change at login shows it capitalized, with no prefix.
// ok is false for uaf.RefusedNone.
func passwordRefusal(rec *uaf.Record, why uaf.Refusal) (symbol, text string, ok bool) {
	switch why {
	case uaf.RefusedLength:
		return "SS$_INVPWDLEN", fmt.Sprintf("password length must be between %d and %d characters%s",
			rec.PasswordMinimum, uaf.MaxPasswordLength, notChanged), true
	case uaf.RefusedSyntax:
		return "CLI$_PWDSYNTAX", "illegal password syntax" + notChanged, true
	case uaf.RefusedNotDifferent:
		// No "; password not changed" (the probe's K01).
		return "SS$_PWDNOTDIF", "new password must be different from current password", true
	case uaf.RefusedInHistory:
		return "SS$_PWDINHIS", "password found in history list; please choose a new password", true
	case uaf.RefusedInDictionary:
		// The system service's message, as PWDINHIS's (govax's choice:
		// no probe saw it).
		return "SS$_PWDINDIC", "password found in system dictionary; please choose another string", true
	case uaf.RefusedWeak:
		return "SS$_PWDWEAK", "password is too easy to guess; please choose another string", true
	}

	return "", "", false
}

// setPasswordRefusal is SET PASSWORD's error for a refusal, nil for none.
// The history list's is the system service's own condition,
// %SYSTEM-F-PWDINHIS, not SET's (VMS 7.1, the probe's K01); its status is
// govax's choice (none was seen).
func setPasswordRefusal(rec *uaf.Record, why uaf.Refusal) error {
	symbol, text, ok := passwordRefusal(rec, why)
	if !ok {
		return nil
	}

	name := strings.TrimPrefix(strings.TrimPrefix(symbol, "SS$_"), "CLI$_")

	if why == uaf.RefusedInHistory || why == uaf.RefusedInDictionary || why == uaf.RefusedWeak {
		// The severity shown, fatal, not the symbol's own (error); the
		// dictionary's as the history list's (govax's choice).
		return vmserrors.ConditionError{Status: vmsdef.Symbols[symbol]&^7 | severityFatal, Text: "SYSTEM-F-" + name + ", " + text}
	}

	return setPasswordError(symbol, name+", "+text)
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
// itself: for a line that was read, and not at Ctrl/Z, where VMS wrote
// nothing and DCL's prompt came after CR LF, as on any open row
// (testdata/mu151's P05 and P06). Process 1's host terminal, with its echo turned off, still
// echoes the Return (the Unix terminal driver's ECHONL, the Windows
// console's line discipline), so nothing more is written there.
func (c *Interpreter) readSecret(prompt string) (string, bool) {
	if cli := c.subCLI; cli != nil {
		if cli.input == nil || !cli.input.Interactive() {
			return c.dataLine()
		}

		line, ok := cli.readSecret(prompt)
		if ok {
			fmt.Fprintln(c.terminalOut())
		}

		return line, ok
	}

	// A driven console echoes nothing of a no-echo read, as a session's
	// terminal doesn't (drivenread.go).
	if c.consoleDriven() {
		line, ok, _ := c.readDriven(prompt, corevms.TerminalReadOptions{NoEcho: true, PlainPrompt: true}, false)
		if ok {
			fmt.Fprintln(c.terminalOut())
		}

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
// password:" on VMS, the probe's P06). A Ctrl/Y ends the read and the
// command, as it interrupts VMS's image (endSecretRead): ok is false,
// as for Ctrl/Z, and nothing is changed.
func (cli *subprocessCLI) readSecret(prompt string) (string, bool) {
	cli.drain()

	cli.interrupted, cli.secretRead = false, true
	defer func() { cli.secretRead = false }()

	env := cli.env
	opts := corevms.TerminalReadOptions{NoEcho: true, PlainPrompt: true}

	for {
		line, ok, err := env.ReadCommandLineWith(prompt, maxTerminalLine, opts)

		switch {
		case err == nil:
			return line, ok
		case !errors.Is(err, corevms.ErrWait):
			cli.handBack(cliYield{kind: yieldWait, err: err})

			continue
		}

		// The read waits for its line, or for a Ctrl/Y, which has
		// dropped it.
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
