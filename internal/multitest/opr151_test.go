package multitest_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// opcomBanner is the start of OPCOM's header line, before its time.
const opcomBanner = "%%%%%%%%%%%  OPCOM  "

// TestOperatorAsVMS151: the operator's commands at the console as VMS
// V7.1's were in Phase 151's probe (testdata/mu151; docs/planning/
// PHASE-151 - multiuser close-out.md, step 6e):
//
//   - O01: REPLY/TERMINAL to no such device is %SYSTEM-F-NOSUCHDEV; to
//     NLA0:, not a terminal, it says nothing;
//   - O03: REPLY/STATUS at a terminal not enabled as an operator is "An
//     illegal operator request was made";
//   - O04: REPLY/TO of a request that isn't outstanding is "No such
//     request";
//   - O06: REPLY/DISABLE without the SECURITY privilege leaves SECURITY
//     enabled, OPCOM answering with the status;
//   - O08: /URGENT with /SHUTDOWN is DCL-W-CONFLICT;
//   - O09: SET TERMINAL/PERMANENT makes the current set the permanent one.
func TestOperatorAsVMS151(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	s := multitest.New(t, multitest.Options{System: true})

	op, err := s.LoginConsole("SYSTEM")
	if err != nil {
		t.Fatal(err)
	}

	op.Type(`REPLY/TERMINAL=TTA99 "o01 no such terminal"`,
		`REPLY/TERMINAL=NLA0 "o01 the null device"`,
		`WRITE SYS$OUTPUT "O01 ", $STATUS`,
		"REPLY/DISABLE", "REPLY/STATUS", "REPLY/ENABLE",
		`REPLY/TO=9999 "o04 nothing outstanding"`,
		"SET PROCESS/PRIVILEGE=NOSECURITY", "REPLY/DISABLE", "REPLY/STATUS",
		"SET PROCESS/PRIVILEGE=SECURITY", "REPLY/ENABLE",
		`REPLY/ALL/URGENT/SHUTDOWN "o08 urgent and shutdown"`,
		"SET TERMINAL/WIDTH=40/DEVICE_TYPE=VT100",
		"SET TERMINAL/PERMANENT/DEVICE_TYPE=LA36",
		"SET TERMINAL/PERMANENT/WIDTH=100",
		"SHOW TERMINAL", "SHOW TERMINAL/PERMANENT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, op.Transcript())
	}

	got := op.Transcript()

	// What follows each command, up to the next prompt.
	after := func(command string) string {
		_, rest, found := strings.Cut(got, "$ "+command+"\n")
		if !found {
			t.Errorf("no %q in:\n%s", command, got)

			return ""
		}

		if strings.HasPrefix(rest, "$ ") {
			return ""
		}

		text, _, _ := strings.Cut(rest, "\n$ ")

		return text
	}

	// The OPCOM message after a command, without its header line.
	opcom := func(command string) string {
		text := after(command)
		if !strings.HasPrefix(strings.TrimLeft(text, "\a\n"), opcomBanner) {
			t.Errorf("%s: no OPCOM message:\n%q", command, text)

			return text
		}

		_, body, _ := strings.Cut(text, "%%%%%%%%%%%\n")

		return strings.TrimRight(body, "\n")
	}

	for _, c := range []struct{ what, got, want string }{
		{"O01 no such device", after(`REPLY/TERMINAL=TTA99 "o01 no such terminal"`), "%SYSTEM-F-NOSUCHDEV, no such device available"},
		{"O01 NLA0", after(`REPLY/TERMINAL=NLA0 "o01 the null device"`), ""},
		// The probe's own status line was garbled (a string given to
		// F$FAO's !XL); VMS 7.1's status is testdata/dcl211's S03.
		{"O01 status", after(`WRITE SYS$OUTPUT "O01 ", $STATUS`), "O01 %X00050001"},
		{"O03 disabled", opcom("REPLY/DISABLE"), "Operator _GOVAX$OPA0: has been disabled, username SYSTEM"},
		{"O03 status when disabled", opcom("REPLY/STATUS"), "An illegal operator request was made"},
		{"O04", opcom(`REPLY/TO=9999 "o04 nothing outstanding"`), "No such request"},
		{"O08", after(`REPLY/ALL/URGENT/SHUTDOWN "o08 urgent and shutdown"`),
			"%DCL-W-CONFLICT, illegal combination of command elements - check documentation\n \\SHUTDOWN\\"},
	} {
		if c.got != c.want {
			t.Errorf("%s: %q, want %q", c.what, c.got, c.want)
		}
	}

	// O06: the second REPLY/DISABLE, and the STATUS after it, show
	// SECURITY still enabled.
	_, o06, _ := strings.Cut(got, "$ SET PROCESS/PRIVILEGE=NOSECURITY\n")
	if want := "Operator status for operator _GOVAX$OPA0:\nSECURITY\n"; strings.Count(o06, want) < 2 {
		t.Errorf("O06: SECURITY not left enabled:\n%s", o06)
	}

	// O09: the current set is the permanent one: LA36, width 100.
	show := after("SHOW TERMINAL")
	if !strings.Contains(show, "Device_Type: LA36") || !strings.Contains(show, "Width: 100") {
		t.Errorf("O09: SHOW TERMINAL:\n%s", show)
	}
}
