package multitest_test

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
	"github.com/tucats/govax/internal/uaf"
)

// The console with VMS's login dialog (Options.ConsoleDialog;
// docs/planning/PHASE-185 - console logins.md, subtask 9): no one logged
// in at the start, users logging in and out there in turn, a STOP of the
// console's process, SYSTEM let in though disabled and an intruder
// elsewhere, and SHUTDOWN NODE with no one at the console.

// dialogConsole is a System whose console has its login dialog, with
// accounts, and its Console.
func dialogConsole(t *testing.T, accounts ...corevms.UserAccount) (*multitest.System, *multitest.Console) {
	t.Helper()

	s := multitest.New(t, multitest.Options{System: true, ConsoleDialog: true, Accounts: accounts})

	return s, s.Console()
}

// await runs the system until the console reads with want in its text
// after since bytes of it.
func await(t *testing.T, con *multitest.Console, since int, want string) {
	t.Helper()

	if err := con.RunUntil(func() bool { return strings.Contains(con.Text()[since:], want) }); err != nil {
		t.Fatalf("%v: no %q\n%s", err, want, con.Text())
	}
}

// logInAtConsole types a Return and username (and password, if not "")
// at an idle console, and waits for DCL's prompt.
func logInAtConsole(t *testing.T, con *multitest.Console, username, password string) {
	t.Helper()

	since := len(con.Text())

	con.Type("\r")
	await(t, con, since, "Username: ")
	con.Type(username + "\r")

	if password != "" {
		await(t, con, since, "Password: ")
		con.Type(password + "\r")
	}

	await(t, con, since, "$ ")
}

// TestConsoleDialogLogins: with no one logged in at boot, a Return starts
// the dialog; SYSTEM, an open account, logs in with no Password:, logs
// out, and ALICE logs in after it at OPA0: and out again; the system
// stays up throughout.
func TestConsoleDialogLogins(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s, con := dialogConsole(t, alice)
	sys := s.C.RTL.System

	if err := con.RunUntil(func() bool { return true }); err != nil {
		t.Fatal(err)
	}

	if con.Output() != "" {
		t.Errorf("the waiting console was written %q", con.Output())
	}

	logInAtConsole(t, con, "SYSTEM", "")

	since := len(con.Text())
	con.Type("LOGOUT\r")
	await(t, con, since, "SYSTEM       logged out at ")

	logInAtConsole(t, con, "ALICE", "")

	since = len(con.Text())
	con.Type(`WRITE SYS$OUTPUT F$GETJPI("","TERMINAL"), " ", F$GETJPI("","USERNAME")` + "\r")
	await(t, con, since, "OPA0: ALICE")
	con.Type("LOGOUT\r")
	await(t, con, since, "ALICE        logged out at ")

	if sys.ShutdownRequested() || strings.Contains(con.Text(), "Password:") {
		t.Errorf("a shutdown asked for, or an open account asked its password:\n%s", con.Text())
	}

	// LOGOUT at OPA0: wrote its report and nothing more, its line feed
	// owed; the next dialog began on its row with the bell and a line
	// feed (opa185's L01).
	if !strings.Contains(con.Output(), "logged out at ") || !strings.Contains(con.Output(), "\r\a\n") {
		t.Errorf("the dialog after LOGOUT:\n%q", con.Output())
	}

	if err := s.ShutDown(nil); err != nil {
		t.Fatal(err)
	}
}

// TestConsoleDialogStop: a STOP of the console's process by another
// user writes nothing at OPA0:, and the next Return's dialog begins
// with the bell, a carriage return, and a line feed, the cursor having
// been after DCL's prompt (opa185's K01).
func TestConsoleDialogStop(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s, con := dialogConsole(t)

	logInAtConsole(t, con, "SYSTEM", "")

	since := len(con.Text())
	con.Type(`WRITE SYS$OUTPUT "PID=", F$GETJPI("","PID")` + "\r")
	await(t, con, since, "$ ")

	m := regexp.MustCompile(`PID=([0-9A-F]{8})`).FindStringSubmatch(con.Text()[since:])
	if m == nil {
		t.Fatalf("no PID:\n%s", con.Text())
	}

	other, err := s.Login("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	before := len(con.Output())
	other.Type("STOP/IDENTIFICATION="+m[1], `WRITE SYS$OUTPUT "STOPPED"`)

	if err := s.RunUntil(func() bool {
		n, _ := con.Line().Released()

		return n == 1 && strings.Contains(other.Transcript(), "\nSTOPPED\n")
	}); err != nil {
		t.Fatalf("%v\n%s", err, other.Transcript())
	}

	if got := con.Output()[before:]; got != "" {
		t.Errorf("the STOP wrote %q at OPA0:", got)
	}

	// Where the output stands is taken before the Return is typed: the
	// dialog answers on a goroutine of its own, and may have written its
	// prompt by the time the next statement runs.
	since = len(con.Text())

	con.Type("\r")
	await(t, con, since, "Username: ")

	if got := con.Output()[before:]; !strings.HasPrefix(got, "\a\r\n") {
		t.Errorf("the dialog after the STOP began %q, want BEL CR LF", got)
	}

	if err := s.ShutDown(nil); err != nil {
		t.Fatal(err)
	}
}

// TestConsoleDialogDisabledSystem: SYSTEM, made an intruder by a
// guesser's tries over the network and disabled (as LGI_BRK_DISUSER
// disables it), is refused there with its right password, and logs in
// at OPA0: with it, told it is disabled (D.5, D.6).
func TestConsoleDialogDisabledSystem(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s, con := dialogConsole(t)
	sys := s.C.RTL.System
	checker := s.Checker()

	s.SetPassword("SYSTEM", "SECRET185")

	const guesser = "192.0.2.7"

	for range 6 {
		checker.Check("SYSTEM", guesser, "WRONG")
	}

	if err := sys.UpdateAuthorization(func(f *uaf.File) error {
		r, _ := f.Find("SYSTEM")
		r.Flags |= uaf.FlagDISUSER

		return nil
	}); err != nil {
		t.Fatal(err)
	}

	if checker.Check("SYSTEM", guesser, "SECRET185") {
		t.Fatal("SYSTEM let in from the guesser's address")
	}

	logInAtConsole(t, con, "SYSTEM", "SECRET185")

	if !strings.Contains(con.Text(), "%GOVAX-W-DISUSER, SYSTEM is disabled and may log in only at the console\n") {
		t.Errorf("no warning:\n%s", con.Text())
	}

	if err := s.ShutDown(nil); err != nil {
		t.Fatal(err)
	}
}

// TestConsoleDialogShutdownNode: SHUTDOWN NODE with no one logged in at
// the console: its OPCOM messages and the last line go to the idle
// console, through the dialog.
func TestConsoleDialogShutdownNode(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s, con := dialogConsole(t)
	sys := s.C.RTL.System
	sys.SetShutdownMinute(shutdownMinute)

	op, err := s.Login("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	op.Type("MCR SYSMAN SHUTDOWN NODE/MINUTES_TO_SHUTDOWN=1")

	if err := s.RunUntil(sys.ShutdownRequested); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	if err := s.ShutDown(nil); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(con.Text(), corevms.ShutdownComplete) && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}

	got := con.Text()

	for _, want := range []string{"%%%%%%%%%%%  OPCOM", corevms.ShutdownComplete} {
		if !strings.Contains(got, want) {
			t.Errorf("the idle console has no %q:\n%s", want, got)
		}
	}
}

// TestConsoleDialogScript: a terminal script at the console's dialog:
// LOGIN runs the library's login dialog, WAIT INPUT waits for DCL's read
// in the session logged in, and LOGOUT logs out, leaving the dialog to
// wait again; twice, as two accounts.
func TestConsoleDialogScript(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s, con := dialogConsole(t, alice)
	s.SetPassword("SYSTEM", "SECRET185")
	s.SetPassword("ALICE", "ALICE185X")

	res := con.RunScript(`LOGIN SYSTEM
TYPE "SHOW PROCESS"
WAIT INPUT
LOGOUT
LOGIN ALICE
TYPE "SHOW PROCESS"
WAIT INPUT
LOGOUT
`, passwordMap{"SYSTEM": "SECRET185", "ALICE": "ALICE185X"})

	if len(res.Failures) > 0 {
		t.Fatalf("%v\n%s", res.Failures, con.Text())
	}

	got := con.Text()

	for _, want := range []string{"User: SYSTEM ", "User: ALICE ", "SYSTEM       logged out at ", "ALICE        logged out at "} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q:\n%s", want, got)
		}
	}

	if err := s.ShutDown(nil); err != nil {
		t.Fatal(err)
	}
}

// TestConsoleDialogReports: a report for the operator (the web
// listener's, with --verbose; corevms's report.go) goes to the idle
// console on rows of its own while no one is logged in there, and as an
// OPCOM message to the console's session once someone is.
func TestConsoleDialogReports(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s, con := dialogConsole(t)
	sys := s.C.RTL.System
	report := []string{`%GOVAX-W-WEBHOST, web request for unknown host "x" from 192.0.2.7`, "-GOVAX-I-REASON, the host is not in vax.web.hosts"}
	fallback := func(lines []string) { t.Errorf("fell back with a console: %q", lines) }

	if err := con.RunUntil(func() bool { return true }); err != nil {
		t.Fatal(err)
	}

	sys.PostOperatorReport(report, fallback)
	await(t, con, 0, "vax.web.hosts")

	// On rows of their own: a line feed before, CR LF between (the last
	// line's LF owed, as a record's).
	if want := "\n" + strings.Join(report, "\r\n") + "\r"; !strings.Contains(con.Output(), want) {
		t.Errorf("at the idle console: %q, want %q", con.Output(), want)
	}

	logInAtConsole(t, con, "SYSTEM", "")

	since := len(con.Text())
	sys.PostOperatorReport(report, fallback)
	await(t, con, since, "vax.web.hosts")

	if text := con.Text()[since:]; !strings.Contains(text, "OPCOM") || !strings.Contains(text, report[0]) {
		t.Errorf("at the console's session: %q", text)
	}

	if err := s.ShutDown(nil); err != nil {
		t.Fatal(err)
	}
}
