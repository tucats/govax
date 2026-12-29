package dclshell

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/uaf"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// A password's expiry at an interactive login (docs/planning/PHASE-153 -
// password expiration.md, Decision 3), as VMS 7.1 did it in the phase's
// probe (testdata/pwd153). After the welcome and the last logins' lines,
// and before the login procedures:
//
//   - A password that has expired (pre-expired with a lifetime, or past
//     its lifetime; uaf's PasswordExpired) must be changed before the
//     login goes on: "New password:", "Verification:", the new one held
//     to SET PASSWORD's rules (uaf's newpassword.go), each refusal said
//     and asked again, until a good one is given or Ctrl/Y abandons the
//     login. No old password is asked: the user has just given it (and
//     at govax's console, where none is asked, whoever started govax is
//     trusted to be the account). An abandoned login changes nothing:
//     its time isn't kept as the last login (the probe's X01).
//   - With DISFORCE_PWD_CHANGE, there is no change asked, but one last
//     warning, and the PWD_EXPIRED flag is set, which refuses the next
//     login unless the user changes the password first (B01, B02).
//   - With LOCKPWD the user can't change it: the login ends (L01).
//   - A password within five days of its expiry is warned of, at every
//     login (E01, E02).
//
// For readers new to VMS: "\a" is the bell, which VMS rings two or three
// times before each of these messages.

// expiryWarningPeriod is how long before a password expires each login
// warns of it: five days (the probe's E01 and E02, a day either side).
const expiryWarningPeriod = 5 * 24 * time.Hour

// The forced change's lines, as VMS 7.1 wrote them.
const (
	forcedChangeNotice  = "\a\a\aYour password has expired; you must set a new password to log in"
	forcedChangeAgain   = "Please try again or press <CTRL/Y> to abort login"
	forcedChangeNoMatch = "New password verification error; please try again"
	lastWarning         = "\a\a\aWARNING - Your password has expired; update immediately with SET PASSWORD!"
	interruptNotice     = "*INTERRUPT*"
)

// secretRead is how a read of a password at login ended.
type secretRead int

const (
	secretLine        secretRead = iota // a line was read
	secretEnd                           // Ctrl/Z: asked again
	secretInterrupted                   // Ctrl/Y: the login is abandoned
	secretGone                          // the input has ended (a hang-up, or a host file's end)
)

// errLoginAbandoned is a login the user abandoned at the forced change,
// or one its LOCKPWD ended: the process goes, with no logout report.
var errLoginAbandoned = errors.New("login abandoned")

// loginPassword is the password's part of an interactive login for env's
// account (see above), read reads a password at the terminal, unechoed,
// ending its row. It returns errLoginAbandoned when the login ends here.
func (c *Interpreter) loginPassword(env *corevms.Environment, read func(prompt string) (string, secretRead)) error {
	sys := env.System
	username := env.Process.Username

	f, err := sys.Authorization()
	if err != nil {
		return err
	}

	rec, ok := f.Find(username)
	if !ok {
		return nil
	}

	now := sys.Now()

	switch {
	case rec.PasswordExpired(now) && rec.Flags&uaf.FlagLOCKPWD != 0:
		c.Printf("%s\n", corevms.PasswordExpiredRefusal)
		env.UndoLogin()

		return errLoginAbandoned

	case rec.PasswordExpired(now) && rec.Flags&uaf.FlagDISFORCE_PWD_CHANGE != 0:
		c.Printf("%s\n", lastWarning)

		return sys.UpdateAuthorization(func(f *uaf.File) error {
			if r, ok := f.Find(username); ok {
				r.Flags |= uaf.FlagPWD_EXPIRED
			}

			return nil
		})

	case rec.PasswordExpired(now):
		return c.forcedPasswordChange(env, rec, read)
	}

	if when, ok := rec.PasswordExpires(); ok && !now.Before(when.Add(-expiryWarningPeriod)) {
		c.Printf("\a\aWARNING - Your password expires on %s\n", warningTime(when))
	}

	return nil
}

// warningTime is when a password expires as the warning says it,
// "Saturday, 12-DEC-2026 13:14", the day of one digit padded with a
// space as the last logins' lines have it (unconfirmed for the warning).
func warningTime(when time.Time) string {
	t := vmsdef.GoTime(vmsdef.Time(when))

	return t.Format("Monday, ") + strings.ToUpper(t.Format("_2-Jan-2006 15:04"))
}

// forcedPasswordChange asks for a new password until one meets the
// account's rules, and makes it the password (see above).
func (c *Interpreter) forcedPasswordChange(env *corevms.Environment, rec *uaf.Record, read func(string) (string, secretRead)) error {
	abandon := func() error {
		env.UndoLogin()

		return errLoginAbandoned
	}

	c.Printf("\n%s\n\n\n", forcedChangeNotice)

	limits := env.PasswordHistoryLimits()

	for {
		newPassword, how := read("New password: ")

		switch how {
		case secretInterrupted:
			c.Printf("%s\n", interruptNotice)

			return abandon()
		case secretGone:
			return abandon()
		case secretEnd:
			c.Printf("%s\n\n\n", forcedChangeAgain)

			continue
		}

		switch c.verifyLoginPassword(newPassword, read) {
		case secretInterrupted:
			c.Printf("%s\n", interruptNotice)

			return abandon()
		case secretGone:
			return abandon()
		case secretEnd:
			// Ctrl/Z at "Verification:" asks again from the start, as at
			// "New password:" (unconfirmed).
			c.Printf("%s\n\n\n", forcedChangeAgain)

			continue
		}

		now := env.System.Now()

		why := rec.CheckPasswordForm(newPassword)
		if why == uaf.RefusedNone {
			why = rec.CheckPasswordGuess(newPassword)
		}

		if why == uaf.RefusedNone {
			why = rec.CheckPasswordReuse(newPassword, now, limits)
		}

		if _, text, refused := passwordRefusal(rec, why); refused {
			c.Printf("%s\n%s\n\n\n", strings.ToUpper(text[:1])+text[1:], forcedChangeAgain)

			continue
		}

		// A blank line follows the change made (the probe's A06, K03,
		// and G01).
		c.Printf("\n")

		return env.System.UpdateAuthorization(func(f *uaf.File) error {
			r, ok := f.Find(env.Process.Username)
			if !ok {
				return nil
			}

			return r.ChangePassword(passwordText(newPassword), now, limits)
		})
	}
}

// verifyLoginPassword asks for the new password again until what is
// typed matches it, as SET PASSWORD does, and returns how the last read
// ended: secretLine once it matches.
func (c *Interpreter) verifyLoginPassword(newPassword string, read func(string) (string, secretRead)) secretRead {
	for {
		verification, how := read("Verification: ")
		if how != secretLine {
			return how
		}

		if passwordText(verification) == passwordText(newPassword) {
			return secretLine
		}

		c.Printf("%s\n", forcedChangeNoMatch)
	}
}

// ConsoleLoginPassword is the password's part of process 1's login at
// the console in single-user govax (see above), after the banner's last
// logins' lines. An abandoned login is an error already shown, which
// makes govax exit with status 1, as a refused login does.
func (c *Interpreter) ConsoleLoginPassword() error {
	env := c.RTL
	if env == nil || env.System == nil {
		return nil
	}

	err := c.loginPassword(env, c.readConsoleSecret)
	if errors.Is(err, errLoginAbandoned) {
		return vmserrors.InhibitMessage(err)
	}

	return err
}

// readConsoleSecret reads a password at process 1's terminal for the
// login, unechoed, its row ended. At a driven terminal Ctrl/Y ends it
// (secretInterrupted) and Ctrl/Z asks again; at the host's input read a
// line at a time, its end is the end (secretGone), since nothing more
// can come.
func (c *Interpreter) readConsoleSecret(prompt string) (string, secretRead) {
	if !c.consoleDriven() {
		line, ok := c.readSecret(prompt)
		if !ok {
			return "", secretGone
		}

		return line, secretLine
	}

	line, ok, interrupted := c.readDriven(prompt, corevms.TerminalReadOptions{NoEcho: true, PlainPrompt: true}, false)

	switch {
	case interrupted:
		return "", secretInterrupted
	case !ok && c.TerminalHungUp():
		return "", secretGone
	}

	fmt.Fprintln(c.terminalOut())

	if !ok {
		return "", secretEnd
	}

	return line, secretLine
}
