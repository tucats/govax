package multitest_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// TestShowTerminal: SHOW TERMINAL of each kind of terminal, and a unit's
// permanent characteristics across sessions (docs/planning/PHASE-150 -
// operators and users.md, Decisions 10 and 15).
//
// DAVE, with LOG_IO, sets the unit's permanent characteristics
// (NOBROADCAST, 100 columns), which makes the current set a copy of the
// permanent one, the idle unit's type and all, as VMS V7.1's SET
// TERMINAL/PERMANENT did (testdata/mu151, case O09); then the current
// ones alone (NOWRAP, for the session). ALICE may not see the permanent set, sees DAVE's
// terminal without its speeds or size, and an idle unit as VMS 7.1 showed
// one. When DAVE logs out, the unit's characteristics are its permanent
// set, owned by no one; DAVE's next login there starts from it: No
// Broadcast and Wrap, a VT100 the line's size.
func TestShowTerminal(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	logIO, ok := corevms.PrivilegeMask("LOG_IO")
	if !ok {
		t.Fatal("no LOG_IO privilege")
	}

	dave := corevms.UserAccount{Name: "DAVE", UIC: 0o200<<16 | 0o4, Privileges: logIO}
	s := multitest.New(t, multitest.Options{System: true, Accounts: []corevms.UserAccount{alice, dave}})

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	a, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	d, err := s.Login("DAVE")
	if err != nil {
		t.Fatal(err)
	}

	unit := d.Terminal().Device()

	d.Type("SET PROCESS/PRIVILEGE=LOG_IO",
		"SET TERMINAL/PERMANENT/NOBROADCAST/WIDTH=100",
		"SET TERMINAL/NOWRAP",
		"SHOW TERMINAL/BRIEF",
		"SHOW TERMINAL/PERMANENT/BRIEF")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, d.Transcript())
	}

	a.Type("SHOW TERMINAL/PERMANENT", "SHOW TERMINAL "+unit+":", "SHOW TERMINAL TTA5:", "SHOW TERMINAL NLA0:")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, a.Transcript())
	}

	d.Type("LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, d.Transcript())
	}

	op.Type("SHOW TERMINAL/BRIEF " + unit + ":")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	again, err := s.Login("DAVE")
	if err != nil {
		t.Fatal(err)
	}

	if again.Terminal().Device() != unit {
		t.Fatalf("DAVE's next login is at %s, not %s", again.Terminal().Device(), unit)
	}

	again.Type("SHOW TERMINAL/BRIEF", "LOGOUT")
	a.Type("LOGOUT")
	op.Type("LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, again.Transcript())
	}

	ds, as, ops, agains := d.Transcript(), a.Transcript(), op.Transcript(), again.Transcript()
	name := "_" + unit + ":"

	for _, want := range []string{
		// The current set: the permanent one /PERMANENT made, with
		// NOWRAP.
		"$ SHOW TERMINAL/BRIEF\nTerminal: " + name + "      Device_Type: Unknown       Owner: DAVE\n\n" +
			"Terminal Characteristics:\n   Speed:   9600      Page:  24          Width:100\n" +
			"   No Remote          No Hostsync        TTsync\n   No Modem           No Broadcast       No Wrap\n",
		// The permanent set: the idle unit's, with NOBROADCAST and 100.
		"$ SHOW TERMINAL/PERMANENT/BRIEF\nTerminal: " + name + "      Device_Type: Unknown       Owner: DAVE\n\n" +
			"Terminal Characteristics:\n   Speed:   9600      Page:  24          Width:100\n" +
			"   No Remote          No Hostsync        TTsync\n   No Modem           No Broadcast       Wrap\n",
	} {
		if !strings.Contains(ds, want) {
			t.Errorf("DAVE's terminal: want %q in\n%s", want, ds)
		}
	}

	for _, want := range []string{
		"$ SHOW TERMINAL/PERMANENT\n%SYSTEM-F-NOPRIV, insufficient privilege or object protection violation\n",
		"Terminal: " + name + "      Device_Type: Unknown       Owner: DAVE\n\nTerminal Characteristics:\n",
		"Terminal: _TTA5:      Device_Type: Unknown       Owner: No Owner\n\n   Input:    9600     LFfill:  0      Width:  80      Parity: None\n",
		"   No Modem           No Local_echo      Autobaud           No Hangup\n",
		"$ SHOW TERMINAL NLA0:\n%SYSTEM-F-IVDEVNAM, invalid device name\n",
	} {
		if !strings.Contains(as, want) {
			t.Errorf("ALICE's terminal: want %q in\n%s", want, as)
		}
	}

	want := "Terminal: " + name + "      Device_Type: Unknown       Owner: No Owner\n\n" +
		"Terminal Characteristics:\n   Speed:   9600      Page:  24          Width:100\n" +
		"   No Remote          No Hostsync        TTsync\n   No Modem           No Broadcast       Wrap\n"
	if !strings.Contains(ops, want) {
		t.Errorf("the idle unit after DAVE's logout: want %q in\n%s", want, ops)
	}

	want = "Terminal: " + name + "      Device_Type: VT100         Owner: DAVE\n\n" +
		"Terminal Characteristics:\n   Speed:   9600      Page:  24          Width: 80\n" +
		"   No Remote          No Hostsync        TTsync\n   No Modem           No Broadcast       Wrap\n"
	if !strings.Contains(agains, want) {
		t.Errorf("DAVE's next session: want %q in\n%s", want, agains)
	}
}
