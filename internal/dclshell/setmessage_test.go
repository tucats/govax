package dclshell_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
)

// TestSetMessage checks SET MESSAGE's field qualifiers against what VMS
// 7.1 showed (testdata/msg214b's Q01 to Q09): each qualifier changes its
// own field and keeps the others, and F$ENVIRONMENT("MESSAGE") and
// F$GETJPI's MSGMASK report the result.
func TestSetMessage(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)

	for _, step := range []struct {
		command    string
		mask       uint32
		qualifiers string
	}{
		{"", 15, "/FACILITY/SEVERITY/IDENTIFICATION/TEXT"},
		{"SET MESSAGE/NOFACILITY", 7, "/NOFACILITY/SEVERITY/IDENTIFICATION/TEXT"},
		{"SET MESSAGE/NOTEXT", 6, "/NOFACILITY/SEVERITY/IDENTIFICATION/NOTEXT"},
		{"SET MESSAGE/FACILITY", 14, "/FACILITY/SEVERITY/IDENTIFICATION/NOTEXT"},
		{"SET MESSAGE", 14, "/FACILITY/SEVERITY/IDENTIFICATION/NOTEXT"},
		{"SET MESSAGE/FACILITY/SEVERITY/IDENTIFICATION/TEXT", 15, "/FACILITY/SEVERITY/IDENTIFICATION/TEXT"},
		{"SET MESSAGE/NOSEVERITY", 11, "/FACILITY/NOSEVERITY/IDENTIFICATION/TEXT"},
		{"SET MESSAGE/SEVERITY/NOIDENTIFICATION", 13, "/FACILITY/SEVERITY/NOIDENTIFICATION/TEXT"},
		{"SET MESSAGE/NOFACILITY/NOSEVERITY/NOIDENTIFICATION/NOTEXT", 0, "/NOFACILITY/NOSEVERITY/NOIDENTIFICATION/NOTEXT"},
		{"SET MESSAGE/TEXT", 1, "/NOFACILITY/NOSEVERITY/NOIDENTIFICATION/TEXT"},
		{"SET MESS/FAC/SEV/IDENT", 15, "/FACILITY/SEVERITY/IDENTIFICATION/TEXT"},
	} {
		if step.command != "" {
			s.Quietly(step.command)
		}

		if got := s.Console.RTL.MessageMask(); got != step.mask {
			t.Errorf("after %q the mask is %d, want %d", step.command, got, step.mask)
		}

		got := strings.TrimSpace(s.Run(`WRITE SYS$OUTPUT F$ENVIRONMENT("MESSAGE"), " ", F$GETJPI("","MSGMASK")`))
		if want := fmt.Sprintf("%s %d", step.qualifiers, step.mask); got != want {
			t.Errorf("after %q DCL shows %q, want %q", step.command, got, want)
		}
	}
}

// TestMessageMaskDisplays checks what DCL, a Go command, and an image
// show under each setting of SET MESSAGE, by VMS 7.1's rules
// (testdata/msg214b's Q01 to Q12; multitest's TestMsg214bOracle holds
// govax to that capture itself).
func TestMessageMaskDisplays(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)

	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[M214]", "SET DEFAULT SYS$SYSDEVICE:[M214]")

	const all = "SET MESSAGE/FACILITY/SEVERITY/IDENTIFICATION/TEXT"

	for _, tc := range []struct {
		set, command, want string
	}{
		// DCL's own message, whose text has a second line.
		{all, "NOSUCHVERB",
			"%DCL-W-IVVERB, unrecognized command verb - check validity and spelling\n \\NOSUCHVERB\\\n"},
		{"SET MESSAGE/NOFACILITY", "NOSUCHVERB",
			"%W-IVVERB, unrecognized command verb - check validity and spelling\n \\NOSUCHVERB\\\n"},
		{"SET MESSAGE/NOTEXT", "NOSUCHVERB", "%DCL-W-IVVERB\n"},
		{"SET MESSAGE/NOFACILITY/NOSEVERITY/NOIDENTIFICATION", "NOSUCHVERB",
			"Unrecognized command verb - check validity and spelling\n \\NOSUCHVERB\\\n"},
		{"SET MESSAGE/NOFACILITY/NOSEVERITY/NOIDENTIFICATION/NOTEXT", "NOSUCHVERB", ""},

		// A command's two lines: the second begins with "-" only beside
		// its facility.
		{"SET MESSAGE/NOFACILITY", "DIRECTORY NOSUCH.FILE", "%W-NOFILES, no files found\n"},
		{"SET MESSAGE/NOIDENTIFICATION", "COPY NOSUCH.FILE NOWHERE.FILE",
			"%COPY-E, error opening SYS$SYSDEVICE:[M214]NOSUCH.FILE; as input\n-RMS-E, file not found\n"},
		{"SET MESSAGE/NOFACILITY/NOIDENTIFICATION", "COPY NOSUCH.FILE NOWHERE.FILE",
			"%E, error opening SYS$SYSDEVICE:[M214]NOSUCH.FILE; as input\n%E, file not found\n"},
		{"SET MESSAGE/NOFACILITY/NOSEVERITY/NOIDENTIFICATION", "COPY NOSUCH.FILE NOWHERE.FILE",
			"Error opening SYS$SYSDEVICE:[M214]NOSUCH.FILE; as input\nFile not found\n"},
		{"SET MESSAGE/NOFACILITY/NOSEVERITY/NOTEXT", "SHOW SYMBOL NOSUCHSYMBOL", "%UNDSYM\n"},

		// An image's messages, which it writes with $PUTMSG.
		{"SET MESSAGE/NOSEVERITY", "TYPE NOSUCH.FILE",
			"%TYPE-SEARCHFAIL, error searching for SYS$SYSDEVICE:[M214]NOSUCH.FILE;\n-RMS-FNF, file not found\n"},
		{"SET MESSAGE/NOFACILITY/NOSEVERITY/NOIDENTIFICATION", "TYPE NOSUCH.FILE",
			"Error searching for SYS$SYSDEVICE:[M214]NOSUCH.FILE;\nFile not found\n"},

		// What asks for every field is given every field.
		{"SET MESSAGE/NOFACILITY/NOSEVERITY/NOIDENTIFICATION/NOTEXT", "WRITE SYS$OUTPUT F$MESSAGE(%X18292)",
			"%RMS-E-FNF, file not found\n"},

		// What is not a message is never changed.
		{"SET MESSAGE/NOFACILITY", `WRITE SYS$OUTPUT "%RMS-E-FNF, file not found"`,
			"%RMS-E-FNF, file not found\n"},
	} {
		s.Quietly(all, tc.set)

		if got := s.Run(tc.command); got != tc.want {
			t.Errorf("%s, then %s:\n got %q\nwant %q", tc.set, tc.command, got, tc.want)
		}
	}

	// A subprocess starts with its creator's mask.
	s.Quietly(all, "SET MESSAGE/NOIDENTIFICATION")

	got := s.Run(`SPAWN WRITE SYS$OUTPUT F$ENVIRONMENT("MESSAGE")`)
	if want := "/FACILITY/SEVERITY/NOIDENTIFICATION/TEXT"; !strings.Contains(got, want) {
		t.Errorf("a subprocess shows %q, want %q in it", got, want)
	}

	// SPAWN's own message is shaped too.
	if want := "%DCL-S, process "; !strings.Contains(got, want) {
		t.Errorf("SPAWN wrote %q, want %q in it", got, want)
	}

	// The creator's own mask is as it was.
	if got, want := s.Console.RTL.MessageMask(), uint32(13); got != want {
		t.Errorf("after SPAWN the creator's mask is %d, want %d", got, want)
	}
}
