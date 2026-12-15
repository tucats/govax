package logindialog

import (
	"testing"
)

// The console's cases (docs/planning/PHASE-185 - console logins.md):
// each expected output is the bytes VMS 7.1 wrote at OPA0: for the same
// keys and messages (testdata/opa185's capture, its README's "What the
// run found"), the announcement the simh VAX's.

// reply is a REPLY/ALL's message as govax's REPLY gives it to a
// terminal (corevms's reply.go: a newline, the header and text, two
// newlines), at the time stamp.
func reply(stamp string) string {
	return "\n\aReply received on SIMVAX from user H185 at SIMVAX Batch   " + stamp +
		"\nPROBE 185: REPLY/ALL TO EVERY TERMINAL\n\n"
}

// replyShown is reply(stamp) as VMS showed it, between the line feed
// that starts it and the carriage return that ends it.
func replyShown(stamp string) string {
	return "\r\n\aReply received on SIMVAX from user H185 at SIMVAX Batch   " + stamp +
		"\r\nPROBE 185: REPLY/ALL TO EVERY TERMINAL\r\n"
}

// TestMessageIdle is opa185's B01: a REPLY/ALL at a console with no one
// logged in and no dialog, the cursor at the start of a row after the
// LOGOUT report's carriage return; then Return starts a dialog as ever.
func TestMessageIdle(t *testing.T) {
	r := newDriver(t, Config{})
	r.take(r.d.Message(reply("13:25:48")))
	r.expect("\n" + replyShown("13:25:48") + "\r")

	if r.d.State() != Idle {
		t.Errorf("state %v after the message, want Idle", r.d.State())
	}

	r.keys("\r")
	r.expect(opening)
}

// TestMessageAtUsername is opa185's B02: the message during "Username: "
// with H18 typed, then the prompt and the letters again; the username's
// last letter and Return finish it.
func TestMessageAtUsername(t *testing.T) {
	r := newDriver(t, Config{})
	r.keys("\r")
	r.output()
	r.keys("H18")
	r.expect("H18")
	r.take(r.d.Message(reply("13:26:50")))
	r.expect("\r\n" + replyShown("13:26:50") + "\r\n\rUsername: H18")
	r.keys("5\r")
	r.expect("5\r\n\rPassword: ")
}

// TestMessageAtPassword is opa185's B03: the message during "Password: "
// with H185T typed, unechoed: nothing is written again, and the letters
// are kept, the rest finishing the password.
func TestMessageAtPassword(t *testing.T) {
	r := newDriver(t, Config{})
	r.keys("\rH185\rH185T")
	r.output()
	r.take(r.d.Message(reply("13:27:50")))
	r.expect("\r\n" + replyShown("13:27:50") + "\r")
	r.keys("9WQ4P\r")

	if n := len(r.checks); n != 1 || r.checks[0].Username != "H185" || r.checks[0].Password != "H185T9WQ4P" {
		t.Errorf("checks %+v, want H185 with H185T9WQ4P", r.checks)
	}
}

// TestMessageNoText: an empty message writes nothing.
func TestMessageNoText(t *testing.T) {
	r := newDriver(t, Config{})
	r.take(r.d.Message("\n"))
	r.expect("")
}

// TestStartMidRow is opa185's K01: after the console's process was
// stopped at its prompt, the next Return's dialog starts with the bell,
// a carriage return, and a line feed.
func TestStartMidRow(t *testing.T) {
	r := newDriver(t, Config{})
	r.d.SetLineStart(false)
	r.keys("\r")
	r.expect("\a\r" + opening[1:])
}

// TestLineStart: the dialog says where its output left the cursor, for
// the next dialog at the same terminal.
func TestLineStart(t *testing.T) {
	r := newDriver(t, Config{})

	if !r.d.LineStart() {
		t.Error("a new dialog isn't at a row's start")
	}

	r.keys("\rW1")

	if r.d.LineStart() {
		t.Error("after W1 typed, the dialog says the cursor is at a row's start")
	}

	r.keys(ctrlZ)

	if !r.d.LineStart() {
		t.Error("after Ctrl/Z's end, the dialog says the cursor is after text")
	}
}

// TestOpenAccount is opa185's N01: an account with no password is asked
// none; its username's Return is checked at once, with no password.
func TestOpenAccount(t *testing.T) {
	open := func(username string) bool { return username != "O185N" }

	r := newDriver(t, Config{NeedsPassword: open})
	r.hold = true
	r.keys("\r")
	r.output()
	r.keys("o185n\r")
	r.expect("o185n\r\n")

	if n := len(r.checks); n != 1 || r.checks[0].Username != "O185N" || r.checks[0].Password != "" {
		t.Fatalf("checks %+v, want O185N with no password", r.checks)
	}

	if r.d.State() != Checking {
		t.Errorf("state %v, want Checking", r.d.State())
	}

	r.take(r.d.Verdict(true, r.now))

	if !r.loggedIn || r.d.Username() != "O185N" {
		t.Errorf("logged in %v as %q", r.loggedIn, r.d.Username())
	}
}

// TestOpenAccountOthersAsked: with NeedsPassword, any other username
// (an unknown one among them) is asked its password as ever.
func TestOpenAccountOthersAsked(t *testing.T) {
	r := newDriver(t, Config{NeedsPassword: func(string) bool { return true }})
	r.keys("\rNOSUCH\r")
	r.expect(opening + "NOSUCH\r\n\rPassword: ")
}

// TestRefuse is opa185's I01: with interactive logins off, the login is
// refused after its password with the caller's text, and the dialog
// ends, not as a failure.
func TestRefuse(t *testing.T) {
	r := newDriver(t, Config{})
	r.hold = true
	r.keys("\rO185\rO185K3VX7M\r")
	r.output()
	r.take(r.d.Refuse("Logins are currently disabled; try again later", r.now))
	r.expect("Logins are currently disabled; try again later\r")

	if r.ended != EndRefused || r.d.State() != Ended || r.loggedIn {
		t.Errorf("ended %v, state %v, logged in %v; want refused, Ended, false", r.ended, r.d.State(), r.loggedIn)
	}

	if !r.d.LineStart() {
		t.Error("the refusal's carriage return left the cursor after text")
	}
}

// TestRefuseNotChecking: Refuse outside a check does nothing.
func TestRefuseNotChecking(t *testing.T) {
	r := newDriver(t, Config{})
	r.keys("\r")
	r.output()
	r.take(r.d.Refuse("no", r.now))
	r.expect("")

	if r.d.State() != AtUsername {
		t.Errorf("state %v, want AtUsername", r.d.State())
	}
}
