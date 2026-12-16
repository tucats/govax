package multitest_test

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/breakin"
	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// TestIntrusionCommands: SHOW INTRUSION and DELETE/INTRUSION_RECORD over
// a break-in database with failures in it, as VMS 7.1 answered
// testdata/fit184's I01 to I03: the records by class and source, /TYPE,
// /OUTPUT, /OLD, no /NODE, SHOW-F-NOINTRUDERS; DELETE by the source as
// SHOW writes it, silent when it deletes, SECSRV's messages when it
// can't, $STATUS success either way; and both refused without SECURITY.
func TestIntrusionCommands(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true, Homes: true, Accounts: []corevms.UserAccount{alice}})

	checker, err := breakin.New(breakin.Config{
		Delay: time.Millisecond,
		Authenticate: func(username, password string) breakin.Result {
			if username == "ALICE" || username == "BOB" {
				return breakin.WrongPassword
			}

			return breakin.UnknownUser
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	s.C.RTL.System.SetIntrusionDatabase(checker)

	// A suspect (one failure for ALICE), an IPv6 suspect for BOB (counted
	// by its /64 network, written as the network's address), and an
	// intruder: six usernames with no account from one address, more than
	// LGI_BRK_LIM's 5.
	checker.Check("ALICE", "192.0.2.7", "wrong")
	checker.Check("BOB", "2001:db8::1", "wrong")

	for range 6 {
		checker.Check("NOBODY", "192.0.2.9", "wrong")
	}

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	a.Type(
		"SHOW INTRUSION",
		"SHOW SYMBOL $STATUS",
		"DELETE/INTRUSION_RECORD 192.0.2.7::ALICE",
		"SHOW SYMBOL $STATUS",
		"LOGOUT",
	)

	// ALICE's commands run first, while the records are there.
	if err := s.RunUntil(func() bool { return strings.Contains(a.Transcript(), "logged out at") }); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	op.Type(
		"SHOW INTRUSION",
		"SHOW INTRUSION/TYPE=SUSPECT",
		"SHOW INTRUSION/TYPE=INTRUDER",
		"SHOW INTRUSION/OLD",
		"SHOW INTRUSION/NODE",
		"SHOW SYMBOL $STATUS",
		"SHOW INTRUSION/OUTPUT=DUA1:[ALICE]INTR184.LIS",
		"TYPE DUA1:[ALICE]INTR184.LIS",
		"DELETE/INTRUSION_RECORD NOSUCH::",
		"SHOW SYMBOL $STATUS",
		"DELETE/INTRUSION_RECORD 192.0.2.7::ALICE",
		"DELETE/INTRUSION_RECORD [2001:DB8::]::BOB",
		"SHOW INTRUSION/TYPE=SUSPECT",
		"SHOW SYMBOL $STATUS",
		"DELETE/INTRUSION_RECORD 192.0.2.9::",
		"DELETE/INTRUSION_RECORD 192.0.2.9::",
		"SHOW SYMBOL $STATUS",
		"SHOW INTRUSION",
		`WRITE SYS$OUTPUT "LGI_BRK_DISUSER=", F$GETSYI("LGI_BRK_DISUSER")`,
		"LOGOUT",
	)

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	times := regexp.MustCompile(`[ \d]\d-[A-Z]{3}-\d{4} \d\d:\d\d:\d\d\.\d\d`)
	got := times.ReplaceAllString(op.Transcript(), "TIME")

	const (
		heading  = "Intrusion       Type       Count        Expiration         Source\n--------------  ---------  -----  -----------------------  --------------------\n"
		intruder = "   NETWORK      INTRUDER      6   TIME  192.0.2.9::\n"
		suspects = "   NETWORK      SUSPECT       1   TIME  192.0.2.7::ALICE\n" +
			"   NETWORK      SUSPECT       1   TIME  [2001:DB8::]::BOB\n"
		noIntruders = "%SHOW-F-NOINTRUDERS, no intrusion records match specification\n"
	)

	for _, want := range []string{
		// By class and then source: "192.0.2.7::ALICE" < "192.0.2.9::" <
		// "[2001...".
		"$ SHOW INTRUSION\n" + heading +
			"   NETWORK      SUSPECT       1   TIME  192.0.2.7::ALICE\n" + intruder +
			"   NETWORK      SUSPECT       1   TIME  [2001:DB8::]::BOB\n$ ",
		"$ SHOW INTRUSION/TYPE=SUSPECT\n" + heading + suspects + "$ ",
		"$ SHOW INTRUSION/TYPE=INTRUDER\n" + heading + intruder + "$ ",
		"$ SHOW INTRUSION/OLD\n" + heading,
		"$ SHOW INTRUSION/NODE\n%DCL-W-IVQUAL, unrecognized qualifier - check validity, spelling, and placement\n \\NODE\\\n" +
			"$ SHOW SYMBOL $STATUS\n  $STATUS == \"%X00038240\"\n",
		"$ SHOW INTRUSION/OUTPUT=DUA1:[ALICE]INTR184.LIS\n$ TYPE DUA1:[ALICE]INTR184.LIS\n" + heading,
		"$ DELETE/INTRUSION_RECORD NOSUCH::\n%SECSRV-E-NOSUCHINTRUDER, no intruder or suspect matches your specification\n" +
			"$ SHOW SYMBOL $STATUS\n  $STATUS == \"%X00000001\"\n",
		"$ DELETE/INTRUSION_RECORD 192.0.2.7::ALICE\n$ DELETE/INTRUSION_RECORD [2001:DB8::]::BOB\n" +
			"$ SHOW INTRUSION/TYPE=SUSPECT\n" + noIntruders + "$ SHOW SYMBOL $STATUS\n  $STATUS == \"%X107880BC\"\n",
		"$ DELETE/INTRUSION_RECORD 192.0.2.9::\n$ DELETE/INTRUSION_RECORD 192.0.2.9::\n" +
			"%SECSRV-E-CIADBEMPTY, no intruders or suspects currently exist\n$ SHOW SYMBOL $STATUS\n  $STATUS == \"%X00000001\"\n",
		"$ SHOW INTRUSION\n" + noIntruders,
		"\nLGI_BRK_DISUSER=0\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the operator's session has no\n%s\nin\n%s", want, got)
		}
	}

	noSecurity := "%SYSTEM-F-NOSECURITY, operation requires SECURITY privilege\n$ SHOW SYMBOL $STATUS\n  $STATUS == \"%X10002934\"\n"
	for _, command := range []string{"SHOW INTRUSION", "DELETE/INTRUSION_RECORD 192.0.2.7::ALICE"} {
		if want := "$ " + command + "\n" + noSecurity; !strings.Contains(a.Transcript(), want) {
			t.Errorf("ALICE's session has no\n%s\nin\n%s", want, a.Transcript())
		}
	}
}
