package multitest_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// docs/SECURITY.md's sixth survey (2026-12-27) was a reading of the guide
// against the code: none of its findings had a probe. Each test here is
// a finding's probe, written when the finding was worked, and held to
// the behavior the fix gave.

// TestSecurity6ShowEditor is finding S6-4: SHOW EDITOR showed every user
// the host editor's command line and its scratch directory, a host path,
// though F$CONFIG, the other way to the same configuration, needs SYSPRV
// in a multiuser system (S1-10). An unprivileged remote user is now
// shown which editor EDIT runs and no more; the operator, with SYSPRV,
// is shown all three lines, and so is every user when vax.sysprv.fconfig
// is false, the operator's own choice to open the configuration.
func TestSecurity6ShowEditor(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	for _, c := range []struct {
		name     string
		settings map[string]string
		open     bool
	}{
		{"by default", nil, false},
		{"vax.sysprv.fconfig false", map[string]string{"vax.sysprv.fconfig": "false"}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			if testproc.Isolate(t) {
				return
			}

			s := multitest.New(t, multitest.Options{
				System: true, Accounts: []corevms.UserAccount{alice}, Settings: c.settings,
			})

			op, err := s.LoginConsole("SYSTEM")
			if err != nil {
				t.Fatal(err)
			}

			remote, err := s.Login("ALICE")
			if err != nil {
				t.Fatal(err)
			}

			remote.Type("SHOW EDITOR", "LOGOUT")
			op.Type("SHOW EDITOR", "LOGOUT")

			if err := s.Run(); err != nil {
				t.Fatalf("%v\n%s\n%s", err, op.Transcript(), remote.Transcript())
			}

			const host = "Editor command:"

			user := security1Output(remote.Transcript(), "SHOW EDITOR")
			if !strings.Contains(user, "Default editor:     EDT") {
				t.Errorf("ALICE isn't shown the default editor:\n%s", user)
			}

			if shown := strings.Contains(user, host) && strings.Contains(user, "Scratch directory:"); shown != c.open {
				t.Errorf("ALICE is shown the host's lines: %v, want %v:\n%s", shown, c.open, user)
			}

			if !c.open && strings.Count(user, "\n") != 0 {
				t.Errorf("ALICE is shown more than the one line:\n%s", user)
			}

			system := security1Output(op.Transcript(), "SHOW EDITOR")
			if !strings.Contains(system, host) || !strings.Contains(system, "Scratch directory:") {
				t.Errorf("the operator isn't shown the host's lines:\n%s", system)
			}
		})
	}
}

// security6Forged is the line that S6-1's probe tries to put in a
// headless system's log: an event in the log's own form, for a rule on
// the host that blocks the address a failed login came from.
const security6Forged = "28-DEC-2026 01:00:00 authentication failed for SYSTEM from 10.0.0.9"

// security6Operator writes XOPR.MAR, the probe of finding S6-1: a
// program with no privilege that sends the operators a message with
// $SNDOPR. Its text holds an escape sequence that sets the window's
// title, one that clears the screen, one begun with the 8-bit CSI, a
// tab, and a line break before a line in the form of the log's own.
func security6Operator(s *multitest.System) {
	security1Program(s, "XOPR",
		[]string{
			// OPC$_RQ_RQST, to the operators of class CENTRAL, request id 7.
			"MSG:\t.BYTE\t3,1,0,0",
			"\t.LONG\t7",
			"\t.ASCII\t<27>/]0;OWNED/<7><27>/[2J/<155>/31m/<9>/tabbed/<13><10>",
			"\t.ASCII\t/" + security6Forged + "/",
			"MSGEND:",
			"MSGD:\t.LONG\tMSGEND-MSG",
			"\t.ADDRESS\tMSG",
		},
		"\t$SNDOPR_S\tMSGBUF=MSGD")
}

// security6Clean is the probe's message as the operators are to see it:
// each control character a "?", the tab a space, the line break kept.
const security6Clean = "?]0;OWNED??[2J?31m tabbed"

// TestSecurity6OperatorText is finding S6-1: the text of an operator
// request went as its sender wrote it to the operators' terminals, the
// console among them (a terminal of the host), and to OPERATOR.LOG. The
// probe's escape sequences reached the console. A message's control
// characters are now replaced wherever OPCOM sends it.
func TestSecurity6OperatorText(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: []corevms.UserAccount{alice}})
	security6Operator(s)

	_, operator, out := security1Sessions(t, s, []string{"XOPR"})

	// The console's session is asked for the log after ALICE is done.
	_, message, ok := strings.Cut(operator, "Message from user ALICE on ")
	if !ok {
		t.Fatalf("the operator wasn't sent the message:\n%q", operator)
	}

	if !strings.Contains(message, "\n"+security6Clean+"\n"+security6Forged+"\n") {
		t.Errorf("the message at the console, want %q in it:\n%q", security6Clean, message)
	}

	for _, where := range []struct{ name, text string }{{"the operator's terminal", operator}, {"the console's output", out}} {
		if strings.Contains(where.text, "\x1b") || strings.Contains(where.text, "\x9b") {
			t.Errorf("%s was sent an escape sequence:\n%q", where.name, where.text)
		}
	}
}

// TestSecurity6OperatorLog is S6-1's other half: OPERATOR.LOG holds the
// message with its control characters replaced, each line a record, so
// typing the log sends the terminal nothing either.
func TestSecurity6OperatorLog(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	// A system volume, for SYS$MANAGER, where OPCOM keeps the log.
	s := multitest.New(t, multitest.Options{
		System: true, SystemVolume: true, Homes: true, Accounts: []corevms.UserAccount{alice},
	})
	security6Operator(s)

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	remote, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	remote.Type("MACRO XOPR", "LINK XOPR", "RUN XOPR", "LOGOUT")
	op.TypeWhen(func() bool { return strings.Contains(op.Transcript(), "OWNED") }, "TYPE SYS$MANAGER:OPERATOR.LOG")
	op.Type("LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s\n%s", err, op.Transcript(), remote.Transcript())
	}

	log := security1Output(op.Transcript(), "TYPE SYS$MANAGER:OPERATOR.LOG")
	if !strings.Contains(log, "\n"+security6Clean+"\n"+security6Forged) || strings.ContainsAny(log, "\x1b\t") || strings.Contains(log, "\x9b") {
		t.Errorf("OPERATOR.LOG:\n%q", log)
	}
}

// TestSecurity6HeadlessLog is S6-1 on a headless system, where OPCOM's
// messages for the console go to the log on standard output. The probe's
// line break began a line of the log with text in the log's own form.
// Each line of a message after the first is now indented, and no text of
// a message's can break a line.
func TestSecurity6HeadlessLog(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: []corevms.UserAccount{alice}})
	security6Operator(s)

	// No one at the console: what OPCOM has for it is logged, as
	// cmd/govax's headless system logs it.
	var logged []string

	s.C.RTL.System.ConsoleLog = func(text string) { logged = append(logged, text) }

	remote, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	remote.Type("MACRO XOPR", "LINK XOPR", "RUN XOPR", "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, remote.Transcript())
	}

	found := false

	for _, text := range logged {
		if !strings.Contains(text, "OWNED") {
			continue
		}

		found = true

		if want := "\n    " + security6Clean + "\n    " + security6Forged; !strings.HasSuffix(text, want) {
			t.Errorf("the message in the log:\n%q\nwant it to end\n%q", text, want)
		}

		for i, line := range strings.Split(text, "\n") {
			if i > 0 && !strings.HasPrefix(line, "    ") {
				t.Errorf("line %d of the message begins a line of the log: %q", i+1, line)
			}

			if strings.ContainsFunc(line, func(c rune) bool { return c < ' ' || c == 0x7F }) {
				t.Errorf("line %d of the message has a control character: %q", i+1, line)
			}
		}
	}

	if !found {
		t.Errorf("the message wasn't logged:\n%q\n%s", logged, remote.Transcript())
	}
}
