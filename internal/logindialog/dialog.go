package logindialog

import (
	"strings"
	"time"
	"unicode/utf8"
)

// The texts the dialog writes, as VMS 7.1 wrote them (S.6). Each prompt
// starts with a lone carriage return.
const (
	promptUsername = "\rUsername: "
	promptPassword = "\rPassword: "

	textFailure   = "User authorization failure\r"
	textTimeout   = "\r\nError reading command input\r\nTimeout period expired\r"
	textEOF       = "*EXIT*\r\n\r" + textPasswordEOF
	textTruncated = "\rTruncation\r\n"

	// textPasswordEOF is Ctrl/Z's text at "Password: " with nothing
	// typed, where no "*EXIT*" is echoed.
	textPasswordEOF = "Error reading command input\r\nEnd of file detected\r"

	textQualifier = "\rUnrecognized qualifier - check validity, spelling, and placement\r\n"
)

// Defaults for Config's zero fields: VMS's LGI_RETRY_LIM and
// LGI_RETRY_TMO.
const (
	DefaultRetryLimit   = 3
	DefaultRetryTimeout = 20 * time.Second
)

// maxUsername is the longest username kept: the authorization file's
// field. A longer one is cut to it, and "Truncation" written (Decision 9,
// unconfirmed where between web180's 26 and web180b's 70 VMS starts).
const maxUsername = 32

// maxPassword is the most bytes of a password kept; more are dropped.
const maxPassword = 255

// Config is a dialog's settings.
type Config struct {
	// Announcement is SYS$ANNOUNCE's text, shown when the dialog starts;
	// "" for none.
	Announcement string

	// RetryLimit is how many failures in a row end the dialog
	// (LGI_RETRY_LIM); 0 is DefaultRetryLimit.
	RetryLimit int

	// RetryTimeout is how long each prompt, and each failure's wait for
	// Return, is left before the dialog ends (LGI_RETRY_TMO); 0 is
	// DefaultRetryTimeout.
	RetryTimeout time.Duration

	// NeedsPassword, when not nil, is asked at the username's Return
	// whether the username is asked its password: false for an open
	// account, which a console lets in with none (the Guide to System
	// Security, 3.3; testdata/opa185's N01), the dialog then asking the
	// caller to check it at once with an empty password. Nil asks every
	// username its password, as a remote line does. An unknown username
	// should be asked one, so that the dialog doesn't tell which accounts
	// exist.
	NeedsPassword func(username string) bool
}

// State is where a dialog is.
type State int

const (
	// Idle: no dialog yet. Return, Ctrl/C, Ctrl/Y, or Ctrl/Z starts one.
	Idle State = iota

	// AtUsername: "Username: " asked.
	AtUsername

	// AtPassword: "Password: " asked.
	AtPassword

	// Checking: the caller is checking a username and password
	// (Step.Check); Verdict ends it.
	Checking

	// AtRetry: a failure is waiting for Return.
	AtRetry

	// LoggedIn: a check succeeded. The dialog is over.
	LoggedIn

	// Ended: the dialog ended without a login (Step.Ended says why).
	Ended
)

// Ending is why a dialog ended without a login.
type Ending int

const (
	// NotEnded: it hasn't.
	NotEnded Ending = iota

	// EndRetries: RetryLimit failures in a row.
	EndRetries

	// EndTimeout: a prompt left RetryTimeout ("Timeout period expired").
	EndTimeout

	// EndRetryWait: a failure's wait for Return left RetryTimeout.
	EndRetryWait

	// EndExit: Ctrl/Z ("End of file detected" at Username:, and at
	// Password: with nothing typed; a failure at Password: after
	// letters).
	EndExit

	// EndRefused: the caller refused the login with a text of its own
	// (Refuse), as VMS refuses one when logins are off.
	EndRefused
)

// String is the ending's name, for messages and tests.
func (e Ending) String() string {
	return [...]string{"not ended", "too many failures", "timeout", "no retry", "Ctrl/Z", "refused"}[e]
}

// Attempt is a username and password for the caller to check.
type Attempt struct {
	Username string
	Password string

	// Abandoned says the password was ended by Ctrl/C, Ctrl/Y, or Ctrl/Z,
	// not Return: VMS counts it a failure, whatever was typed. The
	// caller counts it so too (its Password is "": Decision 10), and the
	// dialog takes it as a failure whatever the verdict.
	Abandoned bool
}

// Step is what one call does: the bytes to write, and what happened.
type Step struct {
	// Output is the bytes to write to the terminal, in order.
	Output []byte

	// Check, when not nil, is a username and password the caller must
	// check, then call Verdict.
	Check *Attempt

	// LoggedIn says a check succeeded: the dialog is over, the user
	// logged in as Username (Dialog.Username). TypeAhead is the keys
	// typed during the check, for the session.
	LoggedIn  bool
	TypeAhead []byte

	// Ended is why the dialog ended without a login, or NotEnded.
	Ended Ending
}

// Dialog is one terminal's login dialog.
type Dialog struct {
	cfg   Config
	state State

	// edit is the username being typed; password the password.
	edit     hardcopy
	password []byte

	// username is the username asked about, once its line ends.
	username string

	// abandoned says the password being checked was ended by a control
	// key; exit, by Ctrl/Z.
	abandoned, exit bool

	// ending is why the dialog ended, once it has.
	ending Ending

	// failures is the failures in a row.
	failures int

	// deadline is when the prompt, or the failure's wait, times out; zero
	// for none.
	deadline time.Time

	// held is the keys typed while a check is under way.
	held []byte

	// midRow says the last byte written left the cursor after text on its
	// row, not at the row's start (SetLineStart, write).
	midRow bool

	// out is the step being built.
	out Step
}

// New makes a dialog, with no dialog started yet (Idle).
func New(cfg Config) *Dialog {
	if cfg.RetryLimit <= 0 {
		cfg.RetryLimit = DefaultRetryLimit
	}

	if cfg.RetryTimeout <= 0 {
		cfg.RetryTimeout = DefaultRetryTimeout
	}

	return &Dialog{cfg: cfg, edit: hardcopy{prompt: promptUsername}}
}

// State is where the dialog is.
func (d *Dialog) State() State { return d.state }

// Ending is why the dialog ended without a login, or NotEnded.
func (d *Dialog) Ending() Ending { return d.ending }

// Username is the username the dialog asked about last (uppercased, as
// checked): the one logged in, once LoggedIn.
func (d *Dialog) Username() string { return d.username }

// Deadline is when the dialog next times out, or the zero time if
// nothing it waits for has a limit (no dialog, a check, the end).
func (d *Dialog) Deadline() time.Time {
	switch d.state {
	case AtUsername, AtPassword, AtRetry:
		return d.deadline
	}

	return time.Time{}
}

// SetLineStart tells the dialog where the terminal's cursor is before it
// has written anything: at the start of a row (the default), or after
// text on it, as when a console session was stopped at its prompt. A
// dialog started there begins with a carriage return (testdata/opa185's
// K01), and a message there starts with one.
func (d *Dialog) SetLineStart(atStart bool) { d.midRow = !atStart }

// LineStart reports whether the last byte the dialog wrote left the
// cursor at the start of a row, for the dialog that follows it on the
// same terminal (SetLineStart).
func (d *Dialog) LineStart() bool { return !d.midRow }

// Start starts the dialog, as Return at a terminal with no dialog does:
// for a caller that has had its Return already. It does nothing once a
// dialog has started.
func (d *Dialog) Start(now time.Time) Step {
	if d.state == Idle {
		d.start(now)
	}

	return d.take()
}

// Key takes one key, typed at now.
func (d *Dialog) Key(b byte, now time.Time) Step {
	if d.timedOut(now) {
		return d.take()
	}

	switch d.state {
	case Idle:
		switch b {
		case keyCR, keyCtrlC, keyCtrlY, keyCtrlZ:
			d.start(now)
		}
	case AtUsername:
		d.usernameKey(b, now)
	case AtPassword:
		d.passwordKey(b)
	case Checking:
		d.held = append(d.held, b)
	case AtRetry:
		// Only Return counts; other keys are dropped (web180b's B04).
		if b == keyCR {
			d.write("\n")
			d.askUsername(now)
		}
	}

	return d.take()
}

// Tick tells the dialog the time: past its deadline, it times out.
func (d *Dialog) Tick(now time.Time) Step {
	d.timedOut(now)

	return d.take()
}

// Refuse ends the dialog after a check, the caller refusing the login
// with text, a line of its own: "Logins are currently disabled; try
// again later" when the interactive limit is 0 (testdata/opa185's I01).
// The text is written, ended by a carriage return, and the dialog ends
// (EndRefused), not counted a failure.
func (d *Dialog) Refuse(text string, now time.Time) Step {
	if d.state != Checking {
		return d.take()
	}

	d.held = nil
	d.write(text + "\r")
	d.end(EndRefused)

	return d.take()
}

// Message shows text, a message of one or more lines separated by
// newlines (a broadcast, an operator's message), on rows of its own, as
// VMS's terminal driver showed one at a terminal with no session
// (testdata/opa185's B01 to B04): a line feed, or a carriage return and
// a line feed when the cursor is after text on its row; the text, its
// newlines as carriage returns and line feeds; then a carriage return.
// At "Username: " the prompt and the letters typed are written again on
// the next row; at "Password: " nothing is, and the letters typed are
// kept.
func (d *Dialog) Message(text string) Step {
	text = strings.TrimSuffix(text, "\n")
	if text == "" {
		return d.take()
	}

	if d.midRow {
		d.write("\r\n")
	} else {
		d.write("\n")
	}

	var b strings.Builder

	for i := range len(text) {
		if text[i] == '\n' && (i == 0 || text[i-1] != '\r') {
			b.WriteByte('\r')
		}

		b.WriteByte(text[i])
	}

	d.write(b.String() + "\r")

	if d.state == AtUsername {
		d.edit.erasing = false
		d.write("\n" + d.edit.shown())
	}

	return d.take()
}

// Verdict takes the caller's verdict on the Step.Check it was given:
// ok if the username and password may log in.
func (d *Dialog) Verdict(ok bool, now time.Time) Step {
	if d.state != Checking {
		return d.take()
	}

	held := d.held
	d.held = nil

	if ok && !d.abandoned {
		d.state = LoggedIn
		d.out.LoggedIn, d.out.TypeAhead = true, held

		return d.take()
	}

	// A failure. Keys typed during the check are dropped.
	d.failures++
	d.write(textFailure)

	switch {
	case d.exit:
		d.end(EndExit)
	case d.failures >= d.cfg.RetryLimit:
		d.end(EndRetries)
	default:
		d.state = AtRetry
		d.deadline = now.Add(d.cfg.RetryTimeout)
	}

	return d.take()
}

// start begins a dialog: a bell, the announcement between blank lines,
// and "Username: " (S.6; with no announcement, Decision 10). With the
// cursor after text on its row, the bell is followed by a carriage
// return too (testdata/opa185's K01).
func (d *Dialog) start(now time.Time) {
	if d.midRow {
		d.write("\a\r\n")
	} else {
		d.write("\a\n")
	}

	// SYS$ANNOUNCE's text as the system keeps it ends with a line feed,
	// and a file's has one between lines: each line is ended here, CR
	// LF, the last as the others.
	if text := strings.TrimRight(d.cfg.Announcement, "\r\n"); text != "" {
		text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\n", "\r\n")
		d.write("\r\n" + text + "\r\n")
	}

	d.write("\r\n")
	d.askUsername(now)
}

// askUsername asks "Username: " with an empty line, and starts its
// timer.
func (d *Dialog) askUsername(now time.Time) {
	d.state = AtUsername
	d.edit = hardcopy{prompt: promptUsername}
	d.deadline = now.Add(d.cfg.RetryTimeout)
	d.write(promptUsername)
}

// usernameKey takes a key at "Username: " (hardcopy.go has the keys and
// their echoes).
func (d *Dialog) usernameKey(b byte, now time.Time) {
	if echo, taken := d.edit.escaped(b); taken {
		d.write(echo)

		return
	}

	switch {
	case b == keyCR:
		d.write(d.edit.end())
		d.usernameDone(now)
	case b == keyDEL:
		d.write(d.edit.erase())
	case b == keyCtrlU, b == keyCtrlX:
		d.write(d.edit.cancel())
	case b == keyCtrlR:
		d.write(d.edit.retype())
	case b == keyCtrlZ:
		d.write(d.edit.close() + textEOF)
		d.end(EndExit)
	case b == keyCtrlA:
		d.edit.insert = !d.edit.insert
	case b == keyCtrlD:
		d.write(d.edit.left())
	case b == keyCtrlF:
		d.write(d.edit.right())
	case b == keyCtrlH:
		d.write(d.edit.home())
	case b == keyCtrlE:
		d.write(d.edit.toEnd())
	case b == keyLF:
		d.write(d.edit.word())
	case b == keyTab, b >= ' ' && b < keyDEL:
		d.write(d.edit.char(b))
	}

	// Ctrl/C, Ctrl/Y, every other control key, and bytes past ASCII do
	// nothing (Decision 8; testdata/tty211's U03 to U06 for Ctrl/B,
	// Ctrl/K, Ctrl/L, Ctrl/N, Ctrl/O, Ctrl/T, Ctrl/V, and Ctrl/W).
}

// usernameDone takes the username's line, ended by Return.
func (d *Dialog) usernameDone(now time.Time) {
	text := strings.ToUpper(strings.TrimSpace(string(d.edit.line)))

	if i := strings.IndexByte(text, '/'); i >= 0 {
		qualifier := text[i+1:]
		if j := strings.IndexAny(qualifier, "/ \t="); j >= 0 {
			qualifier = qualifier[:j]
		}

		d.write(textQualifier + ` \` + qualifier + `\` + "\r\n")
		d.askUsername(now)

		return
	}

	if text == "" {
		d.askUsername(now)

		return
	}

	// An open account is asked no password (Config.NeedsPassword): the
	// username's Return is followed at once by the check.
	if len(text) <= maxUsername && d.cfg.NeedsPassword != nil && !d.cfg.NeedsPassword(text) {
		d.username = text
		d.password = nil
		d.check(false, false)

		return
	}

	prompt := promptPassword
	if len(text) > maxUsername {
		text = text[:maxUsername]
		d.write(textTruncated)

		// After "Truncation", VMS wrote the prompt without its CR
		// (web180b's B06).
		prompt = prompt[1:]
	}

	d.username = text
	d.password = nil
	d.state = AtPassword
	d.deadline = now.Add(d.cfg.RetryTimeout)
	d.write(prompt)
}

// passwordKey takes a key at "Password: ", where nothing is echoed.
func (d *Dialog) passwordKey(b byte) {
	switch {
	case b == keyCR:
		// After a message at "Password: " the cursor is at the start of
		// a row, and the Return moves down one, a line feed alone
		// (testdata/opa185's B03).
		if d.midRow {
			d.write("\r\n")
		} else {
			d.write("\n")
		}

		d.check(false, false)
	case b == keyCtrlC, b == keyCtrlY:
		d.write("\r\n")
		d.check(true, false)
	case b == keyCtrlZ && len(d.password) == 0:
		// Ctrl/Z with nothing typed is the end of the file, as it is
		// at "Username: ", with no "*EXIT*" where nothing is echoed,
		// and no failure (testdata/tty211's U01, U02, and U99).
		d.write("\r\n" + textPasswordEOF)
		d.end(EndExit)
	case b == keyCtrlZ:
		// After letters, it ends the password, a failure, and then the
		// dialog (testdata/web180's P0Z).
		d.write("\r\n")
		d.check(true, true)
	case b == keyDEL:
		// The last character goes, whole if it is UTF-8's.
		if len(d.password) > 0 {
			_, n := utf8.DecodeLastRune(d.password)
			d.password = d.password[:len(d.password)-n]
		}
	case b == keyCtrlU, b == keyCtrlX:
		// The letters typed are dropped, and nothing is written
		// (testdata/tty211's U08; Ctrl/X unconfirmed).
		clear(d.password)
		d.password = nil
	case b == keyCtrlR:
		// With no echo there is nothing to show again: VMS 7.1 wrote
		// nothing (testdata/tty211's U08).
	case b < ' ':
		// Other control keys do nothing.
	case len(d.password) < maxPassword:
		d.password = append(d.password, b)
	}
}

// check hands the username and password to the caller.
func (d *Dialog) check(abandoned, exit bool) {
	a := &Attempt{Username: d.username, Password: string(d.password), Abandoned: abandoned}
	if abandoned {
		a.Password = ""
	}

	clear(d.password)
	d.password = nil
	d.abandoned, d.exit = abandoned, exit
	d.state = Checking
	d.out.Check = a
}

// timedOut ends the dialog if its deadline has passed at now, and
// reports whether it did.
func (d *Dialog) timedOut(now time.Time) bool {
	deadline := d.Deadline()
	if deadline.IsZero() || now.Before(deadline) {
		return false
	}

	if d.state == AtRetry {
		d.end(EndRetryWait)

		return true
	}

	clear(d.password)
	d.password = nil
	d.write(textTimeout)
	d.end(EndTimeout)

	return true
}

// end ends the dialog without a login.
func (d *Dialog) end(why Ending) {
	d.state = Ended
	d.ending = why
	d.out.Ended = why
}

// write adds s to the step's output, and notes where it leaves the
// cursor: at a row's start after a carriage return or a line feed, after
// text after anything else that moves it (a bell doesn't).
func (d *Dialog) write(s string) {
	d.out.Output = append(d.out.Output, s...)

	for i := len(s) - 1; i >= 0; i-- {
		switch c := s[i]; {
		case c == '\r' || c == '\n':
			d.midRow = false
		case c == '\a' || c == 0:
			continue
		default:
			d.midRow = true
		}

		return
	}
}

// take returns the step built, and starts the next.
func (d *Dialog) take() Step {
	s := d.out
	d.out = Step{}

	return s
}
