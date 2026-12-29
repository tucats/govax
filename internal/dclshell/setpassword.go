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
// asked for again. Then the new password is checked (its length, its
// characters, then that it isn't made from the username or in the
// dictionary), then the old one, then that the two differ and that the
// new one isn't in the history list, and the password is changed in the
// authorization file. Each refusal leaves the password as it was, and
// most say so ("; password not changed").
//
// The order is VMS 7.1's (testdata/tty211's P01 to P03, testdata/pwd211's
// Q02 and Q07): with a wrong old password, a new one that was short,
// misspelled, made from the username, or in the dictionary was refused
// for itself, and a short one with a character that a password can't have
// was refused for its length; a new one that was the present password, or
// one in the history list, was refused for the old password
// (PWDNOTVAL). A refusal's $STATUS has the bit that says its message has
// been shown (STS$M_INHIB_MSG), since SET PASSWORD shows it itself, and
// so has a change's: VMS 7.1 left %X10000001 (pwd211's Q01).
//
// Each of the three reads waits 30 seconds for its line: VMS's ended
// with %RMS-F-TMO, $STATUS %X100181B4, about 30 seconds after the prompt
// (the probe's P05 to P07), and nothing was changed.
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
// and 153): the condition value of the refusal that no probe saw
// (PWDLOCKED); a dictionary of govax's own (uaf's dictionary.go;
// docs/SECURITY.md, finding S1-9), unless the account has DISPWDDIC; and
// no /GENERATE, /SECONDARY, or /SYSTEM.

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
	old, how := c.readSetPassword("Old password: ")
	if how != nil {
		return how.err
	}

	newPassword, how := c.readSetPassword("New password: ")
	if how != nil {
		return how.err
	}

	for {
		verification, how := c.readSetPassword("Verification: ")
		if how != nil {
			return how.err
		}

		if passwordText(verification) == passwordText(newPassword) {
			break
		}

		fmt.Fprintln(c.terminalOut(), "%SET-I-PWDNOTVER, new password verification error; please try again")
	}

	if err := setPasswordRefusal(rec, rec.CheckPasswordForm(newPassword)); err != nil {
		return err
	}

	if err := setPasswordRefusal(rec, rec.CheckPasswordGuess(newPassword)); err != nil {
		return err
	}

	if !oldPasswordValid(rec.Password, old) {
		return setPasswordError("CLI$_PWDNOTVAL", "PWDNOTVAL, old password validation error"+notChanged)
	}

	now, limits := env.System.Now(), env.PasswordHistoryLimits()

	if err := setPasswordRefusal(rec, rec.CheckPasswordReuse(newPassword, now, limits)); err != nil {
		return err
	}

	err = env.System.UpdateAuthorization(func(f *uaf.File) error {
		r, ok := f.Find(username)
		if !ok {
			return setPasswordError("CLI$_PWDNOTVAL", "PWDNOTVAL, old password validation error"+notChanged)
		}

		return r.ChangePassword(passwordText(newPassword), now, limits)
	})
	if err != nil {
		return err
	}

	// A change leaves SS$_NORMAL with the bit that says there is no
	// message to show (the opening comment).
	c.SetCommandStatus(ssNormal|stsInhibitMsg, nil)

	return nil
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
		// No "; password not changed" (testdata/tty211's P01).
		return "CLI$_PWDSYNTAX", "illegal password syntax", true
	case uaf.RefusedNotDifferent:
		// No "; password not changed" (testdata/pwd153's K01,
		// testdata/pwd211's Q02).
		return "SS$_PWDNOTDIF", "new password must be different from current password", true
	case uaf.RefusedInHistory:
		return "SS$_PWDINHIS", "password found in history list; please choose a new password", true
	case uaf.RefusedInDictionary:
		// The system service's message, as PWDINHIS's (testdata/tty211's
		// P03).
		return "SS$_PWDINDIC", "password found in system dictionary; please choose another string", true
	case uaf.RefusedWeak:
		return "SS$_PWDWEAK", "password is too easy to guess; please choose another string", true
	}

	return "", "", false
}

// setPasswordRefusal is SET PASSWORD's error for a refusal, nil for none.
// The history list's, the dictionary's, and a weak password's are the
// system service's own conditions, %SYSTEM-F-, not SET's, with the
// severity shown, fatal, in place of the symbol's own: VMS 7.1's
// $STATUS was %X10000E7C for PWDWEAK and %X10000E6C for PWDINDIC
// (testdata/tty211's P01 and P03; PWDINHIS's text is testdata/pwd153's
// K01, its status made the same way).
func setPasswordRefusal(rec *uaf.Record, why uaf.Refusal) error {
	symbol, text, ok := passwordRefusal(rec, why)
	if !ok {
		return nil
	}

	name := strings.TrimPrefix(strings.TrimPrefix(symbol, "SS$_"), "CLI$_")

	if why == uaf.RefusedInHistory || why == uaf.RefusedInDictionary || why == uaf.RefusedWeak {
		return vmserrors.ConditionError{
			Status: vmsdef.Symbols[symbol]&^7 | severityFatal | stsInhibitMsg,
			Text:   "SYSTEM-F-" + name + ", " + text,
		}
	}

	return setPasswordError(symbol, name+", "+text)
}

// setFacility is the SET utility's facility number, and severityFatal a
// condition value's severity field for a fatal error.
const (
	setFacility   = 119
	severityFatal = 4
)

// setMessages are the message numbers, with the bit that says a
// facility's own message, of SET's conditions that VMS 7.1 showed:
// $STATUS was %X10778114 after INVPWDLEN and %X107780EC after PWDSYNTAX
// (testdata/tty211's P01 and P02), %X107780D4 after PWDNOTVAL and
// %X1077810C after PWDNOTDIF (testdata/pwd211's Q01 and Q02).
var setMessages = map[string]uint32{
	"SS$_INVPWDLEN":  0x8110,
	"SS$_PWDNOTDIF":  0x8108,
	"CLI$_PWDSYNTAX": 0x80E8,
	"CLI$_PWDNOTVAL": 0x80D0,
}

// setPasswordError is one of SET PASSWORD's refusals, which VMS shows as
// SET's fatal errors (%SET-F-): the condition value is SET's, with its
// own message number where a probe showed it (setMessages), and
// otherwise the number of the condition that the symbol names (govax's
// choice: no status was seen). text is the message after "SET-F-".
func setPasswordError(symbol, text string) error {
	number, known := setMessages[symbol]
	if !known {
		number = vmsdef.Symbols[symbol] & 0xFFF8
	}

	return vmserrors.ConditionError{
		Status: setFacility<<16 | number | severityFatal | stsInhibitMsg,
		Text:   "SET-F-" + text,
	}
}

// secretTimeLimit is the seconds that SET PASSWORD waits at each of its
// prompts.
const secretTimeLimit = 30

// setPasswordEnd is why SET PASSWORD ended at one of its reads, with the
// error it ends with: nil at Ctrl/Z, a Ctrl/Y, or a batch job's missing
// data line, where nothing is said and $STATUS stays as it was (VMS
// 7.1's after a Ctrl/Y or Ctrl/C at any of the prompts was the status
// from before the command, testdata/tty211's Y02).
type setPasswordEnd struct{ err error }

// readSetPassword is one of SET PASSWORD's three reads. end is nil for a
// line that was read.
func (c *Interpreter) readSetPassword(prompt string) (line string, end *setPasswordEnd) {
	line, ok, timedOut := c.readSecretWithin(prompt, secretTimeLimit)

	switch {
	case timedOut:
		// RMS's condition, shown as a fatal error (%RMS-F-TMO, where
		// the condition's own severity is a warning's). The row of the
		// prompt is ended first, as VMS's was.
		tmo := vmsdef.Symbols["RMS$_TMO"]&^7 | severityFatal

		fmt.Fprintln(c.terminalOut())

		return "", &setPasswordEnd{err: vmserrors.ConditionError{
			Status: tmo | stsInhibitMsg,
			Text:   c.statusText(tmo),
		}}
	case !ok:
		// $STATUS stays as it was.
		c.keepStatus()

		return "", &setPasswordEnd{}
	}

	return line, nil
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
	line, ok, _ := c.readSecretWithin(prompt, 0)

	return line, ok
}

// readSecretWithin is readSecret with a time limit, if seconds is not 0:
// that long may pass from the prompt to the first key, and then between
// keys, before the read ends with timedOut true (and ok false). A
// terminal that the host reads for DCL has no limit, and a batch job's
// data line none.
func (c *Interpreter) readSecretWithin(prompt string, seconds int) (line string, ok, timedOut bool) {
	if cli := c.subCLI; cli != nil {
		if cli.input == nil || !cli.input.Interactive() {
			line, ok = c.dataLine()

			return line, ok, false
		}

		line, ok, timedOut = cli.readSecret(prompt, seconds)
		if ok {
			fmt.Fprintln(c.terminalOut())
		}

		return line, ok, timedOut
	}

	// A driven console echoes nothing of a no-echo read, as a session's
	// terminal doesn't (drivenread.go).
	if c.consoleDriven() {
		opts := corevms.TerminalReadOptions{NoEcho: true, PlainPrompt: true, Timed: seconds != 0, TimeLimit: seconds}

		line, ok, _ = c.readDrivenWith(func() (string, bool, error) {
			line, ok, err := c.RTL.ReadCommandLineWith(prompt, maxTerminalLine, opts)
			if errors.Is(err, corevms.ErrReadTimeout) {
				timedOut = true

				return "", false, nil
			}

			return line, ok, err
		}, false, nil)
		if ok {
			fmt.Fprintln(c.terminalOut())
		}

		return line, ok, timedOut
	}

	if out := c.terminalOut(); out != nil {
		fmt.Fprint(out, prompt)
	}

	if c.TerminalEcho != nil {
		defer c.TerminalEcho(false)()
	}

	line, ok = c.ReadReply()

	return line, ok, false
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
//
// With seconds not 0 the read has that time limit (readSecretWithin):
// timedOut is true, and ok false, when it runs out.
func (cli *subprocessCLI) readSecret(prompt string, seconds int) (line string, ok, timedOut bool) {
	cli.drain()

	cli.interrupted, cli.secretRead = false, true
	defer func() { cli.secretRead = false }()

	env := cli.env
	opts := corevms.TerminalReadOptions{NoEcho: true, PlainPrompt: true, Timed: seconds != 0, TimeLimit: seconds}

	for {
		line, ok, err := env.ReadCommandLineWith(prompt, maxTerminalLine, opts)

		switch {
		case err == nil:
			return line, ok, false
		case errors.Is(err, corevms.ErrReadTimeout):
			return "", false, true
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

			return "", false, false
		}
	}
}
