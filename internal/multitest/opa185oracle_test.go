package multitest_test

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/termscript"
	"github.com/tucats/govax/internal/testproc"
	"github.com/tucats/govax/internal/uaf"
)

// TestOPA185Oracle holds the console with its login dialog
// (Options.ConsoleDialog) to testdata/opa185, VMS 7.1's console between
// and around logins (docs/planning/PHASE-185 - console logins.md,
// subtask 10). Each case after S00 is replayed at govax piece by piece,
// as webline's oracle replays web180: a piece's keys typed, the system
// run until the console reads again, and govax's answer held to the
// bytes VMS sent after them.
//
// What the probe did through its helper, OPA185.COM, and its batch jobs
// is done here by stand-ins, and those pieces aren't compared:
//
//   - S00's setup is the System's: the accounts O185, O185N (open), and
//     H185 (every privilege) with the probe's passwords, and the simh
//     VAX's SYS$ANNOUNCE.
//   - A job's REPLY/ALL, REQUEST, or STOP (OPA185 LATER) is typed by H185
//     at another terminal at the moment the record shows it arriving
//     (opa185Events); OPA185 CLEAR, FLAGS, and LOGINS are done in Go or
//     typed at the console; the GUARD, CALLOFF, a WAIT, and the jobs'
//     logs are passed over.
//
// In a session, only the commands whose output is the question are
// compared (opa185Compared); the rest of a session's output (VMS's
// LOGIN messages, its welcome and terminal inquiries against govax's
// own, the commands of the helper) is passed over, a login's piece held
// to its first line feed. The pieces' timings aren't kept, and a piece's
// output is compared with the others of its case joined, since VMS's
// record splits output where the script typed, not where the output
// ends.
func TestOPA185Oracle(t *testing.T) {
	testproc.Parallel(t)

	record, err := termscript.ReadRecord(filepath.Join(opa185Dir, "vax", "opa185.capture"))
	if err != nil {
		t.Fatal(err)
	}

	var ids []string

	for _, c := range record.Cases {
		if c.ID != "S00" {
			ids = append(ids, c.ID)
		}
	}

	if len(ids) != 13 {
		t.Fatalf("VMS's record has %d cases after S00, want 13: %v", len(ids), ids)
	}

	for _, c := range record.Cases {
		if c.ID == "S00" {
			continue
		}

		t.Run(c.ID, func(t *testing.T) {
			if testproc.Isolate(t) {
				return
			}

			got, want := replayOPA185(t, c)

			reason, differs := opa185Differences[c.ID]

			switch {
			case got == want && differs:
				t.Errorf("%s is listed as differing (%s), but govax now matches VMS: take it off the list", c.ID, reason)
			case got != want && !differs:
				t.Errorf("%s differs from VMS's record:\n%s", c.ID, opa185Diff(got, want))
			}
		})
	}
}

// opa185Dir is the probe's directory.
var opa185Dir = filepath.Join("..", "..", "testdata", "opa185")

// opa185Differences are the cases where govax differs from VMS's record
// by design, with why: each is checked for staleness.
var opa185Differences = map[string]string{
	"B04": "two OPCOM messages in a row in a session: VMS ends each message's last line with a bare LF and " +
		"starts the next with the LF its record owes; govax ends it CR LF, CR LF, and starts the next on a row " +
		"of its own with a CR (corevms's opcom.go), the same rows on the screen",
}

// opa185Passwords are the probe's accounts' passwords, made up for it.
var opa185Passwords = map[string]string{"O185": "O185K3VX7M", "H185": "H185T9WQ4P"}

// opa185Announcement is the simh VAX's SYS$ANNOUNCE.
const opa185Announcement = "        Welcome to OpenVMS (TM) VAX Operating System, Version V7.1    "

// opa185Event is what a batch job of the probe did, done at govax by H185
// at another terminal, after a case's piece.
type opa185Event struct {
	piece    int
	commands []string
	stop     bool // STOP/IDENTIFICATION of the console's process
}

// opa185Events are the jobs' deeds, at the pieces whose output shows
// them on VMS (K01's STOP shows nothing: it came after the login's
// prompt, before the next Return).
var opa185Events = map[string]opa185Event{
	"B01": {piece: 4, commands: []string{`REPLY/ALL/BELL "PROBE 185: REPLY/ALL TO EVERY TERMINAL"`}},
	"B02": {piece: 6, commands: []string{`REPLY/ALL/BELL "PROBE 185: REPLY/ALL TO EVERY TERMINAL"`}},
	"B03": {piece: 7, commands: []string{`REPLY/ALL/BELL "PROBE 185: REPLY/ALL TO EVERY TERMINAL"`}},
	"B04": {piece: 5, commands: []string{`REQUEST "PROBE 185: A REQUEST TO THE CENTRAL OPERATOR"`}},
	"K01": {piece: 7, stop: true},
}

// opa185TypeAhead are the pieces typed at once after the one before,
// with no wait for the console to read (L02's keys after LOGOUT).
var opa185TypeAhead = map[string]int{"L02": 4}

// opa185Compared reports whether a session's command's output is
// compared.
func opa185Compared(command string) bool {
	for _, prefix := range []string{"LOGOUT", "SHOW INTRUSION", "REPLY/", "SET LOGINS/INTERACTIVE=0", "WRITE "} {
		if strings.HasPrefix(command, prefix) {
			return true
		}
	}

	return false
}

// replayOPA185 replays case c at a new System, and returns govax's
// output and VMS's, each the case's compared pieces joined, normalized.
func replayOPA185(t *testing.T, c *termscript.RecordCase) (got, want string) {
	t.Helper()

	all := uaf.AllPrivileges

	s := multitest.New(t, multitest.Options{System: true, ConsoleDialog: true, Accounts: []corevms.UserAccount{
		{Name: "O185", UIC: 0o177<<16 | 1},
		{Name: "O185N", UIC: 0o177<<16 | 2},
		{Name: "H185", UIC: 0o177<<16 | 3, Privileges: uint64(all)},
	}})
	sys := s.C.RTL.System
	con := s.Console()

	s.SetPassword("O185", opa185Passwords["O185"])
	s.SetPassword("H185", opa185Passwords["H185"])

	if err := sys.UpdateAuthorization(func(f *uaf.File) error {
		r, _ := f.Find("H185")
		r.DefaultPrivileges = all

		return nil
	}); err != nil {
		t.Fatal(err)
	}

	// The simh VAX's announcement, defined by H185 at another terminal.
	elsewhere(t, s, `DEFINE/SYSTEM/EXECUTIVE SYS$ANNOUNCE "`+opa185Announcement+`"`)

	settle := func() {
		t.Helper()

		if err := con.RunUntil(func() bool { return true }); err != nil {
			t.Fatalf("%s: %v\n%q", c.ID, err, con.Output())
		}
	}

	settle()

	// S00's end: OPCOM's classes disabled at the console, by a session
	// there (REPLY/DISABLE), so that no message but the case's reaches
	// it. The case then starts at a waiting console, as on VMS.
	con.Type("\rH185\r" + opa185Passwords["H185"] + "\r")
	settle()
	con.Type("REPLY/DISABLE\r")
	settle()
	con.Type("LOGOUT\r")
	settle()

	var gotB, wantB strings.Builder

	event, hasEvent := opa185Events[c.ID]

	for i, p := range c.Pieces {
		keys := p.Keys
		if p.Sent == "KEY CTRL/Z" {
			keys = "\x1a"
		}

		command := strings.TrimSuffix(keys, "\r")

		// A session is logged in at the console now (govax's line says),
		// unless these keys were typed ahead of its LOGOUT, for the
		// dialog after it.
		inSession := con.Line().Session() != nil && opa185TypeAhead[c.ID] != i

		switch {
		case inSession && opa185StandIn(t, s, command):
			gotB.WriteString("<passed over>")
			wantB.WriteString("<passed over>")

			continue

		case inSession && !opa185Compared(command):
			con.Type(keys)
			settle()
			gotB.WriteString("<passed over>")
			wantB.WriteString("<passed over>")

			continue
		}

		before := len(con.Output())
		con.Type(keys)

		if opa185TypeAhead[c.ID] != i+1 {
			settle()
		}

		if hasEvent && event.piece == i {
			opa185Do(t, s, event)
			settle()
		}

		out := con.Output()[before:]
		vms := string(p.Output)

		// A login's piece: the dialog's part, to its first line feed;
		// the session's start (VMS's LOGIN messages, its welcome and
		// terminal inquiries; govax's welcome) is passed over.
		if !inSession && (strings.Contains(vms, "%LOGIN-S-LOGOPRCON") || strings.Contains(vms, "\x00$ ")) {
			out, vms = toLineFeed(out)+"<session>", toLineFeed(vms)+"<session>"
		}

		gotB.WriteString(out)
		wantB.WriteString(vms)
	}

	return opa185Normalize(gotB.String(), s.C.RTL.NodeName), opa185Normalize(wantB.String(), "SIMVAX")
}

// toLineFeed is text up to and including its first line feed.
func toLineFeed(text string) string {
	if i := strings.IndexByte(text, '\n'); i >= 0 {
		return text[:i+1]
	}

	return text
}

// opa185StandIn does what a session's helper command did on VMS, and
// reports whether command was one.
func opa185StandIn(t *testing.T, s *multitest.System, command string) bool {
	t.Helper()

	const helper = "@SYS$SYSDEVICE:[O185]OPA185 "

	switch {
	case strings.HasPrefix(command, helper+"LATER"), strings.HasPrefix(command, helper+"CALLOFF"),
		strings.HasPrefix(command, "TYPE SYS$SYSDEVICE:[O185]"), strings.HasPrefix(command, "WAIT "):
		// A job (done by opa185Events), its log, or the guard's.
	case strings.HasPrefix(command, helper+"CLEAR"):
		// The console's break-in records deleted, O185's DISUSER cleared.
		s.Checker().Delete("_OPA0:", "O185")
		s.Checker().Delete("_OPA0:", "")

		setFlag(t, s, "O185", uaf.FlagDISUSER, false)
	case strings.HasPrefix(command, helper+"FLAGS O185 DISUSER"):
		setFlag(t, s, "O185", uaf.FlagDISUSER, true)
	case strings.HasPrefix(command, helper+"LOGINS"), command == "SET LOGINS":
		// The interactive limit set back.
		elsewhere(t, s, "SET LOGINS/INTERACTIVE=64")
	default:
		return false
	}

	return true
}

// setFlag sets or clears flag in account's record.
func setFlag(t *testing.T, s *multitest.System, account string, flag uaf.Flags, on bool) {
	t.Helper()

	if err := s.C.RTL.System.UpdateAuthorization(func(f *uaf.File) error {
		r, ok := f.Find(account)
		if !ok {
			return fmt.Errorf("no account %s", account)
		}

		if on {
			r.Flags |= flag
		} else {
			r.Flags &^= flag
		}

		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// elsewhere has H185 log in at another terminal, type commands, and log
// out.
func elsewhere(t *testing.T, s *multitest.System, commands ...string) {
	t.Helper()

	l, err := s.Login("H185")
	if err != nil {
		t.Fatal(err)
	}

	l.Type(append(commands, "LOGOUT")...)

	if err := s.RunUntil(func() bool { return strings.Contains(l.Transcript(), "logged out at") }); err != nil {
		t.Fatalf("%v\n%s", err, l.Transcript())
	}
}

// opa185Do does a job's deed (opa185Event).
func opa185Do(t *testing.T, s *multitest.System, e opa185Event) {
	t.Helper()

	commands := e.commands

	if e.stop {
		env := s.C.RTL.System.ConsoleSession()
		if env == nil {
			t.Fatal("no one is logged in at the console to STOP")
		}

		commands = []string{fmt.Sprintf("STOP/IDENTIFICATION=%08X", env.Process.PID)}
	}

	elsewhere(t, s, commands...)
}

// opa185Times are a record's times: dates and times of day, and a
// broadcast's sender and time.
var (
	opa185Date   = regexp.MustCompile(`\d{1,2}-[A-Z]{3}-\d{4} \d\d:\d\d(:\d\d(\.\d\d)?)?`)
	opa185Sender = regexp.MustCompile(`(Reply received on \S+ from user \S+ at ).*?\d\d:\d\d:\d\d`)
	opa185Proc   = regexp.MustCompile(`\n[^\r\n]*, (PROBE 185: )`)
	opa185BareLF = regexp.MustCompile(`([^\r\a])\n\r`)
	opa185Usage  = regexp.MustCompile(`(?s)  Accounting information:.*?Elapsed time:[^\r]*\r(\n[^\r\n]*\r)?`)
)

// opa185Normalize is a case's text with what can't match taken out: the
// node's name, the times, LOGOUT/FULL's accounting (its counts govax's
// own, the last line wrapped at 80 columns on VMS), a broadcast's sender (a batch job on VMS, a
// terminal here), a request's process name, and OPCOM's bare line feeds
// (VMS ends an OPCOM message's last line with LF alone before the CR
// that ends it; govax with CR LF, the phase doc's subtask 4). A bell's
// LF, the dialog's start, is left alone.
func opa185Normalize(text, node string) string {
	text = strings.ReplaceAll(text, node, "NODE")
	text = opa185Date.ReplaceAllString(text, "<TIME>")
	text = opa185Sender.ReplaceAllString(text, "${1}<SENDER>")
	text = opa185Proc.ReplaceAllString(text, "\n<PROCESS>, ${1}")

	text = opa185BareLF.ReplaceAllString(text, "$1\r\n\r")
	text = opa185Usage.ReplaceAllString(text, "<ACCOUNTING>\r")

	return text
}

// opa185Diff shows where got and want part.
func opa185Diff(got, want string) string {
	i := 0
	for i < len(got) && i < len(want) && got[i] == want[i] {
		i++
	}

	from := max(i-120, 0)

	return fmt.Sprintf("they part at byte %d:\ngot:  %q\nwant: %q", i, got[from:min(len(got), i+200)], want[from:min(len(want), i+200)])
}
