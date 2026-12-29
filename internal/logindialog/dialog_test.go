package logindialog

import (
	"strings"
	"testing"
	"time"
)

// The tests' cases are the probes' (testdata/web180 and testdata/web180b,
// their READMEs' "What VMS answered"): each expected output is the bytes
// VMS 7.1 wrote for the same keys, but for the announcement, which is
// the simh VAX's SYS$ANNOUNCE as it appeared at the terminal.

const announcement = "        Welcome to OpenVMS (TM) VAX Operating System, Version V7.1    "

// opening is what starting a dialog writes (web180's D01).
const opening = "\a\n\r\n" + announcement + "\r\n\r\n\rUsername: "

// The made-up account the probes used, and its password.
const (
	goodUser     = "W180"
	goodPassword = "W180Q4XJ9P"
)

// t0 is the tests' clock's start.
var t0 = time.Date(2026, 12, 14, 15, 0, 0, 0, time.UTC)

// driver runs a dialog: keys typed one at a time, each check answered by
// the made-up account, the output and the steps kept.
type driver struct {
	t      *testing.T
	d      *Dialog
	now    time.Time
	out    strings.Builder
	checks []Attempt

	loggedIn  bool
	typeAhead string
	ended     Ending

	// hold, when set, leaves a check unanswered until answer is called.
	hold    bool
	pending *Attempt
}

func newDriver(t *testing.T, cfg Config) *driver {
	t.Helper()

	if cfg.Announcement == "" {
		cfg.Announcement = announcement
	}

	return &driver{t: t, d: New(cfg), now: t0}
}

// take records a step.
func (r *driver) take(s Step) {
	r.out.Write(s.Output)

	if s.LoggedIn {
		r.loggedIn, r.typeAhead = true, string(s.TypeAhead)
	}

	if s.Ended != NotEnded {
		r.ended = s.Ended
	}

	if s.Check != nil {
		r.checks = append(r.checks, *s.Check)
		r.pending = s.Check

		if !r.hold {
			r.answer()
		}
	}
}

// answer gives the verdict on the check waiting.
func (r *driver) answer() {
	a := r.pending
	r.pending = nil
	ok := a.Username == goodUser && a.Password == goodPassword
	r.take(r.d.Verdict(ok, r.now))
}

// keys types each byte of s, a tenth of a second apart.
func (r *driver) keys(s string) *driver {
	for i := range len(s) {
		r.now = r.now.Add(100 * time.Millisecond)
		r.take(r.d.Key(s[i], r.now))
	}

	return r
}

// wait lets time pass, ticking the dialog.
func (r *driver) wait(d time.Duration) *driver {
	r.now = r.now.Add(d)
	r.take(r.d.Tick(r.now))

	return r
}

// output is everything written so far, and forgets it.
func (r *driver) output() string {
	s := r.out.String()
	r.out.Reset()

	return s
}

// expect checks the output since the last expect.
func (r *driver) expect(want string) {
	r.t.Helper()

	if got := r.output(); got != want {
		r.t.Errorf("output\n got %q\nwant %q", got, want)
	}
}

const (
	ctrlC = "\x03"
	ctrlR = "\x12"
	ctrlU = "\x15"
	ctrlY = "\x19"
	ctrlZ = "\x1a"
	del   = "\x7f"
)

func TestGoodLogin(t *testing.T) {
	// web180's D01: Return, two empty usernames, then W180's login.
	r := newDriver(t, Config{})
	r.keys("\r")
	r.expect(opening)
	r.keys("\r\r")
	r.expect("\r\n\rUsername: \r\n\rUsername: ")
	r.keys(goodUser + "\r")
	r.expect("W180\r\n\rPassword: ")
	r.keys(goodPassword + "\r")
	r.expect("\r\n")

	if !r.loggedIn || r.d.Username() != goodUser || r.d.State() != LoggedIn {
		t.Errorf("logged in %v as %q, state %v", r.loggedIn, r.d.Username(), r.d.State())
	}

	if !r.d.Deadline().IsZero() {
		t.Errorf("a deadline after the login: %v", r.d.Deadline())
	}
}

func TestUsernameEditing(t *testing.T) {
	// web180's D02: Ctrl/U, DEL, and Ctrl/R, then lowercase with blanks.
	r := newDriver(t, Config{})
	r.keys("\r")
	r.output()
	r.keys("JUNK" + ctrlU)
	r.expect("JUNK\r\n\rUsername: ")
	r.keys("W18X" + del)
	r.expect(`W18X\X`)
	r.keys(ctrlR)
	r.expect("\\\r\n\rUsername: W18")
	r.keys("0\r")
	r.expect("0\r\n\rPassword: ")
	r.keys(goodPassword + "\r")

	if !r.loggedIn {
		t.Fatal("not logged in")
	}

	r = newDriver(t, Config{})
	r.keys("\r  w180  \r")
	r.expect(opening + "  w180  \r\n\rPassword: ")

	if r.d.Username() != goodUser {
		t.Errorf("username %q, want W180", r.d.Username())
	}
}

func TestHardcopyErasure(t *testing.T) {
	// web180b's B05: each key's echo alone.
	r := newDriver(t, Config{})
	r.keys("\r")
	r.output()

	for _, step := range []struct{ keys, echo string }{
		{"ABC", "ABC"},
		{del, `\C`},
		{del, "B"},
		{"X", `\X`},
		{del, `\X`},
		{ctrlU, "\\\r\n\rUsername: "},
		{"NOBODY18X", "NOBODY18X"},
		{del, `\X`},
		{"0", `\0`},
		{del, `\0`},
		{"\r", "\\\r\n\rPassword: "},
	} {
		r.keys(step.keys)
		r.expect(step.echo)
	}

	if r.d.Username() != "NOBODY18" {
		t.Errorf("username %q, want NOBODY18", r.d.Username())
	}
}

func TestFailureAndRetry(t *testing.T) {
	// web180's D03: a wrong password, Return 10 seconds later, then the
	// right one.
	r := newDriver(t, Config{})
	r.keys("\r")
	r.output()
	r.keys("W180\rWRONGPW180\r")
	r.expect("W180\r\n\rPassword: \r\nUser authorization failure\r")

	if r.d.State() != AtRetry {
		t.Fatalf("state %v after a failure, want AtRetry", r.d.State())
	}

	r.wait(10 * time.Second)
	r.expect("")
	r.keys("\r")
	r.expect("\n\rUsername: ")
	r.keys(goodUser + "\r" + goodPassword + "\r")

	if !r.loggedIn {
		t.Error("not logged in after the retry")
	}
}

func TestRetryLimit(t *testing.T) {
	// web180's D04: three failures in a row end the dialog.
	r := newDriver(t, Config{})
	r.keys("\r")
	r.output()

	for i := range 3 {
		if i > 0 {
			r.keys("\r")
			r.expect("\n\rUsername: ")
		}

		r.keys("NOBODY180\rANYTHING1\r")
		r.expect("NOBODY180\r\n\rPassword: \r\nUser authorization failure\r")
	}

	if r.ended != EndRetries || r.d.State() != Ended {
		t.Fatalf("ended %v, state %v; want too many failures", r.ended, r.d.State())
	}

	r.keys("\r")
	r.expect("")

	// LGI_RETRY_LIM 1: the first failure ends it.
	r = newDriver(t, Config{RetryLimit: 1})
	r.keys("\rNOBODY180\rANYTHING1\r")

	if r.ended != EndRetries {
		t.Errorf("RetryLimit 1: ended %v", r.ended)
	}
}

func TestLongUsername(t *testing.T) {
	// web180's D05: 26 characters, no truncation.
	r := newDriver(t, Config{})
	r.keys("\rABCDEFGHIJKLMNOPQRSTUVWXYZ\r")
	r.expect(opening + "ABCDEFGHIJKLMNOPQRSTUVWXYZ\r\n\rPassword: ")

	// web180b's B06: 70, "Truncation", and the prompt without its CR.
	long := "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ01234567"
	r = newDriver(t, Config{})
	r.keys("\r" + long + "\r")
	r.expect(opening + long + "\r\n\rTruncation\r\nPassword: ")

	if r.d.Username() != long[:32] {
		t.Errorf("username %q, want the first 32 characters", r.d.Username())
	}

	// The line takes at most 255; more are dropped, unechoed. (Typed a
	// tenth of a second apart, they take 30 seconds.)
	r = newDriver(t, Config{RetryTimeout: time.Hour})
	r.keys("\r")
	r.output()
	r.keys(strings.Repeat("A", 300))

	if got := r.output(); len(got) != maxLine {
		t.Errorf("%d characters echoed, want %d", len(got), maxLine)
	}
}

func TestQualifier(t *testing.T) {
	// web180's D06: asked again, not a failure.
	r := newDriver(t, Config{})
	r.keys("\r")
	r.output()
	r.keys("NOBODY180/BOGUS\r")
	r.expect("NOBODY180/BOGUS\r\n" +
		"\rUnrecognized qualifier - check validity, spelling, and placement\r\n" +
		" \\BOGUS\\\r\n\rUsername: ")

	if r.d.State() != AtUsername || len(r.checks) != 0 {
		t.Errorf("state %v, %d checks; want AtUsername, none", r.d.State(), len(r.checks))
	}

	r.keys("nobody/disk=x\r")
	r.expect("nobody/disk=x\r\n" + textQualifier + " \\DISK\\\r\n\rUsername: ")
}

func TestControlKeysAtUsername(t *testing.T) {
	// web180's U0C and U0Y: nothing, and the letters stay.
	for _, key := range []string{ctrlC, ctrlY, "\x01", "\x1b"} {
		r := newDriver(t, Config{})
		r.keys("\r")
		r.output()
		r.keys("NOB" + key)
		r.expect("NOB")
		r.keys("\r")
		r.expect("\r\n\rPassword: ")
	}

	// U0Z: Ctrl/Z ends the dialog, not a failure.
	r := newDriver(t, Config{})
	r.keys("\r")
	r.output()
	r.keys("NOB" + ctrlZ)
	r.expect("NOB*EXIT*\r\n\rError reading command input\r\nEnd of file detected\r")

	if r.ended != EndExit || len(r.checks) != 0 {
		t.Errorf("ended %v with %d checks; want Ctrl/Z, none", r.ended, len(r.checks))
	}
}

// TestLineEditingAtUsername types what testdata/tty211's U03, U04, U06,
// and U07 typed at "Username: ", and expects what VMS 7.1 wrote: each
// group is the probe's AB, a key, C, Ctrl/R, and Ctrl/U, all in one
// read, so that what one group leaves in the line the next begins with.
func TestLineEditingAtUsername(t *testing.T) {
	const (
		ctrlR  = "\x12"
		ctrlU  = "\x15"
		prompt = "\rUsername: "
		row    = "\r\n" + prompt
	)

	type step struct{ keys, want string }

	cases := []struct {
		name  string
		steps []step
	}{
		{"U03: Ctrl/A, Ctrl/B, Ctrl/D, Ctrl/F", []step{
			// Ctrl/A turns insertion on, for the rest of the read.
			{"AB\x01C" + ctrlR, "ABC" + row + "ABC"},
			{ctrlU, row},
			{"AB\x02C" + ctrlR, "ABC" + row + "ABC"},
			{ctrlU, row},
			// Ctrl/D moves left: C goes in before B.
			{"AB\x04C" + ctrlR, "AB\bCB\b" + row + "ACB\b"},
			// Ctrl/U drops what is before the cursor, and B stays.
			{ctrlU, row + "B\b"},
			// A and B go in before that B, and Ctrl/F passes over it.
			{"AB\x06C" + ctrlR, "AB\bBB\bBC" + row + "ABBC"},
			{ctrlU, row},
		}},
		{"U04: backspace, tab, line feed, Ctrl/K", []step{
			// Ctrl/H moves to the start, where C replaces A.
			{"AB\bC" + ctrlR, "AB" + prompt + "C" + row + "CB\b"},
			{ctrlU, row + "B\b"},
			// A replaces the B that stayed; the tab is four blanks.
			{"AB\tC" + ctrlR, "AB    C" + row + "AB    C"},
			{ctrlU, row},
			// A line feed drops the word.
			{"AB\nC" + ctrlR, "AB\b\bC" + row + "C"},
			{ctrlU, row},
			{"AB\x0bC" + ctrlR, "ABC" + row + "ABC"},
			{ctrlU, row},
		}},
		{"U06: Ctrl/V, Ctrl/W, Ctrl/X, escape", []step{
			{"AB\x16C" + ctrlR, "ABC" + row + "ABC"},
			{ctrlU, row},
			{"AB\x17C" + ctrlR, "ABC" + row + "ABC"},
			{ctrlU, row},
			// Ctrl/X drops the line as Ctrl/U does.
			{"AB\x18C" + ctrlR, "AB" + row + "C" + row + "C"},
			{ctrlU, row},
			// ESC and C are an escape sequence, which does nothing.
			{"AB\x1bC" + ctrlR, "AB" + row + "AB"},
			{ctrlU, row},
		}},
		{"U07: DEL at an empty line", []step{
			{"\x7f\x7fA\x7f\x7f" + ctrlR, `A\A\` + row},
			{"AB\x7f" + ctrlZ, `AB\B\` + textEOF},
		}},
		{"the arrow keys, and Ctrl/E", []step{
			{"ABC\x1b[D\x1b[D", "ABC\b\b"},
			{"\x1b[C", "B"},
			{"\x1bOD\x05", "\bBC"},
			{"\x1b[A\x1b[B\x1b[23~D" + ctrlR, "D" + row + "ABCD"},
		}},
		{"DEL, a line feed, and a tab before the line's end", []step{
			{"AB CD\x04\x7f" + ctrlR, "AB CD\b\bD\b" + row + "AB D\b"},
			{"\n" + ctrlR, "\b\b\bD\b" + row + "D\b"},
			{"\x01\tX" + ctrlR, "      D\b" + "XD\b" + row + "      XD\b"},
			{"\x04\x04", "\b\b\b\b\b\b\b"},
		}},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newDriver(t, Config{RetryTimeout: time.Hour})
			r.keys("\r")
			r.output()

			for _, s := range c.steps {
				r.keys(s.keys)
				r.expect(s.want)
			}
		})
	}
}

func TestControlKeysAtPassword(t *testing.T) {
	// tty211's U08: Ctrl/R writes nothing, and Ctrl/U drops the letters
	// typed and writes nothing.
	r := newDriver(t, Config{})
	r.keys("\r" + goodUser + "\r")
	r.output()
	r.keys("XY\x12\x15")
	r.expect("")
	r.keys(goodPassword + "\r")

	if len(r.checks) != 1 || r.checks[0].Password != goodPassword {
		t.Errorf("checks %+v; want one, of the password typed after Ctrl/U", r.checks)
	}

	// tty211's U01 and U02: Ctrl/Z with nothing typed ends the dialog
	// as the end of the file, with no check and so no failure.
	r = newDriver(t, Config{})
	r.keys("\rNOBODY180\r")
	r.output()
	r.keys(ctrlZ)
	r.expect("\r\nError reading command input\r\nEnd of file detected\r")

	if r.ended != EndExit || len(r.checks) != 0 {
		t.Errorf("ended %v with %d checks; want Ctrl/Z, none", r.ended, len(r.checks))
	}


	// web180's P0C, P0Y: a failure, a check of no password, then the
	// wait for Return.
	for _, key := range []string{ctrlC, ctrlY} {
		r := newDriver(t, Config{})
		r.keys("\rNOBODY180\r")
		r.output()
		r.keys("ANY" + key)
		r.expect("\r\nUser authorization failure\r")

		if len(r.checks) != 1 || !r.checks[0].Abandoned || r.checks[0].Password != "" {
			t.Errorf("checks %+v; want one abandoned, with no password", r.checks)
		}

		r.keys("\r")
		r.expect("\n\rUsername: ")
	}

	// P0Z: after letters, the failure, and the dialog ends.
	r = newDriver(t, Config{})
	r.keys("\rNOBODY180\rANY" + ctrlZ)
	r.output()

	if r.ended != EndExit || len(r.checks) != 1 {
		t.Errorf("ended %v with %d checks; want Ctrl/Z after one", r.ended, len(r.checks))
	}

	// The right password abandoned is a failure all the same.
	r = newDriver(t, Config{})
	r.keys("\r" + goodUser + "\r")
	r.output()
	r.hold = true
	r.keys(goodPassword + ctrlC)
	r.pending.Password = goodPassword // a caller that checked it anyway
	r.answer()

	if r.loggedIn {
		t.Error("logged in by a password ended with Ctrl/C")
	}
}

func TestPasswordEditing(t *testing.T) {
	// DEL and Ctrl/U at Password: edit silently (as govax's terminal
	// driver does with no echo).
	r := newDriver(t, Config{})
	r.keys("\r" + goodUser + "\r")
	r.output()
	r.keys("JUNK" + ctrlU + "W180Q4XJ9X" + del + "P\r")
	r.expect("\r\n")

	if !r.loggedIn {
		t.Errorf("not logged in; checked %+v", r.checks)
	}
}

func TestStartingKeys(t *testing.T) {
	// web180's K01: a letter starts nothing and isn't kept.
	r := newDriver(t, Config{})
	r.keys("X")
	r.expect("")

	if r.d.State() != Idle {
		t.Fatalf("state %v after a letter", r.d.State())
	}

	r.keys("\r\r")
	r.expect(opening + "\r\n\rUsername: ")

	// K02 to K04: Ctrl/C, Ctrl/Y, Ctrl/Z each start one.
	for _, key := range []string{ctrlC, ctrlY, ctrlZ} {
		r := newDriver(t, Config{})
		r.keys(key)
		r.expect(opening)
	}

	// Start, for a caller that had the Return.
	r = newDriver(t, Config{})
	r.take(r.d.Start(r.now))
	r.expect(opening)
	r.take(r.d.Start(r.now))
	r.expect("")

	// With no announcement (Decision 10).
	r = &driver{t: t, d: New(Config{}), now: t0}
	r.keys("\r")
	r.expect("\a\n\r\n\rUsername: ")
}

func TestTimeouts(t *testing.T) {
	// web180's T01 and web180b's B01: Username: left RetryTimeout.
	r := newDriver(t, Config{RetryTimeout: 45 * time.Second})
	r.keys("\r")
	r.output()

	if want := r.now.Add(45 * time.Second); !r.d.Deadline().Equal(want) {
		t.Errorf("deadline %v, want %v", r.d.Deadline(), want)
	}

	r.wait(44 * time.Second)
	r.expect("")
	r.wait(time.Second)
	r.expect("\r\nError reading command input\r\nTimeout period expired\r")

	if r.ended != EndTimeout {
		t.Errorf("ended %v, want timeout", r.ended)
	}

	// The default, LGI_RETRY_TMO's 20 seconds; a new prompt starts it
	// again, but a key typed doesn't.
	r = newDriver(t, Config{})
	r.keys("\r")
	r.wait(15 * time.Second)
	r.keys("\r") // an empty username: asked again
	r.wait(15 * time.Second)
	r.keys("NOB")
	r.wait(4 * time.Second) // 19.7 seconds after the prompt

	if r.ended != NotEnded {
		t.Fatalf("ended %v before 20 seconds at the prompt", r.ended)
	}

	r.output()
	r.now = r.now.Add(time.Second)
	r.keys("O") // past the deadline: the key times it out, unechoed
	r.expect(textTimeout)

	// T02 and B02: Password: the same.
	r = newDriver(t, Config{})
	r.keys("\rNOBODY180\rANY")
	r.output()
	r.wait(20 * time.Second)
	r.expect(textTimeout)

	if r.ended != EndTimeout || len(r.checks) != 0 {
		t.Errorf("ended %v with %d checks; want timeout, none", r.ended, len(r.checks))
	}
}

func TestRetryWait(t *testing.T) {
	// web180b's B03: a failure's wait left unanswered ends silently.
	r := newDriver(t, Config{})
	r.keys("\rNOBODY180\rANYTHING1\r")
	r.output()
	r.wait(20 * time.Second)
	r.expect("")

	if r.ended != EndRetryWait {
		t.Errorf("ended %v, want no retry", r.ended)
	}

	// B04: letters while it waits are dropped.
	r = newDriver(t, Config{})
	r.keys("\rNOBODY180\rANYTHING1\r")
	r.output()
	r.keys("ABC")
	r.expect("")
	r.keys("\r")
	r.expect("\n\rUsername: ")
	r.keys("\r")
	r.expect("\r\n\rUsername: ")
}

func TestTypeAhead(t *testing.T) {
	// Keys typed while a check is under way go to the session after a
	// login, and are dropped after a failure.
	r := newDriver(t, Config{})
	r.hold = true
	r.keys("\r" + goodUser + "\r" + goodPassword + "\rSHOW TIME\r")
	r.output()

	if r.d.State() != Checking || !r.d.Deadline().IsZero() {
		t.Fatalf("state %v, deadline %v during a check", r.d.State(), r.d.Deadline())
	}

	r.answer()

	if !r.loggedIn || r.typeAhead != "SHOW TIME\r" {
		t.Errorf("logged in %v, type-ahead %q", r.loggedIn, r.typeAhead)
	}

	r = newDriver(t, Config{})
	r.hold = true
	r.keys("\rNOBODY180\rX\r\r")
	r.answer()
	r.output()

	if r.d.State() != AtRetry {
		t.Errorf("state %v: the held Return was taken as the retry's", r.d.State())
	}
}

func TestVerdictOutOfTurn(t *testing.T) {
	// A verdict with no check waiting changes nothing.
	r := newDriver(t, Config{})
	r.keys("\r")
	r.output()
	r.take(r.d.Verdict(true, r.now))

	if r.loggedIn || r.d.State() != AtUsername || r.output() != "" {
		t.Error("a verdict out of turn did something")
	}
}
