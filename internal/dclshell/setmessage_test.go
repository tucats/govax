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

// TestSetMessageFile checks SET MESSAGE with a file, on message files
// that govax's own MESSAGE and LINK make, by what VMS 7.1 did with its
// own (testdata/msg214b's M01 to M08 and Q11; multitest's
// TestMsg214bOracle holds govax to that capture itself, with VMS's
// files too).
func TestSetMessageFile(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)

	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[M214F]", "SET DEFAULT SYS$SYSDEVICE:[M214F]")

	// Two files of facility MSGA, 1001, whose first message is
	// %X0BE9800A, and one that gives RMS$_FNF a text of its own.
	s.WriteText("[M214F]FA.MSG",
		"\t.TITLE\tFA",
		"\t.FACILITY\tMSGA,1001 /PREFIX=MSGA_",
		"\t.SEVERITY\tERROR",
		"ONE\t<the first message>",
		"TWO\t<the second message, with !AS and !UL>/FAO_COUNT=2",
		"\t.END")
	s.WriteText("[M214F]FB.MSG",
		"\t.TITLE\tFB",
		"\t.FACILITY\tMSGA,1001 /PREFIX=MSGA_",
		"\t.SEVERITY\tERROR",
		"ONE\t<the first message, as FB has it>",
		"\t.END")
	s.WriteText("[M214F]FO.MSG",
		"\t.TITLE\tFO",
		"\t.FACILITY\tRMS,1 /SYSTEM /PREFIX=MSGO_",
		"\t.SEVERITY\tERROR",
		"\t.BASE\t82",
		"FNF\t<file not found, as the test says it>",
		"\t.END")
	s.Quietly(
		"MESSAGE FA", "LINK/SHAREABLE=FAFILE.EXE FA",
		"MESSAGE FB", "LINK/SHAREABLE=FBFILE.EXE FB",
		"MESSAGE FO", "LINK/SHAREABLE=FOFILE.EXE FO")

	const (
		one     = "WRITE SYS$OUTPUT F$MESSAGE(%X0BE9800A)"
		two     = "WRITE SYS$OUTPUT F$MESSAGE(%X0BE98012)"
		status  = "WRITE SYS$OUTPUT $STATUS"
		unknown = "%NONAME-E-NOMSG, Message number 0BE9800A\n"
	)

	// check runs command and compares what it writes, then $STATUS.
	check := func(command, want, wantStatus string) {
		t.Helper()

		if got := s.Run(command); got != want {
			t.Errorf("%s:\n got %q\nwant %q", command, got, want)
		}

		if wantStatus != "" {
			if got := strings.TrimSpace(s.Run(status)); got != wantStatus {
				t.Errorf("%s: $STATUS is %s, want %s", command, got, wantStatus)
			}
		}
	}

	check(one, unknown, "")

	// The file's messages are the process's, the file found in the
	// default directory with the type EXE (M01).
	check("SET MESSAGE FAFILE", "", "%X10000001")
	check(one, "%MSGA-E-ONE, the first message\n", "")
	check(two, "%MSGA-E-TWO, the second message, with !AS and !UL\n", "")

	// A second file replaces the first (M02).
	check("SET MESSAGE FBFILE.EXE", "", "%X10000001")
	check(one, "%MSGA-E-ONE, the first message, as FB has it\n", "")
	check(two, "%NONAME-E-NOMSG, Message number 0BE98012\n", "")

	// /DELETE takes the file away, and succeeds with none (M03).
	check("SET MESSAGE/DELETE", "", "%X10000001")
	check(one, unknown, "")
	check("SET MESSAGE/DELETE", "", "%X10000001")

	// A file can replace a system message's text, for an image and for
	// DCL (M04).
	check("SET MESSAGE FOFILE", "", "%X10000001")
	check("WRITE SYS$OUTPUT F$MESSAGE(%X18292)", "%RMS-E-FNF, file not found, as the test says it\n", "")
	check("TYPE NOSUCH.FILE",
		"%TYPE-W-SEARCHFAIL, error searching for SYS$SYSDEVICE:[M214F]NOSUCH.FILE;\n"+
			"-RMS-E-FNF, file not found, as the test says it\n", "")
	check("SET MESSAGE/DELETE", "", "")
	check("WRITE SYS$OUTPUT F$MESSAGE(%X18292)", "%RMS-E-FNF, file not found\n", "")

	// A file that is not there: the condition alone, and the file that
	// was in effect is gone (M05).
	check("SET MESSAGE FAFILE", "", "")
	check("SET MESSAGE NOSUCH214", "%RMS-E-FNF, file not found\n", "%X10018292")
	check(one, unknown, "")

	// A file that is not a message file (M06).
	const refused = "%SYSTEM-F-IVSECIDCTL, invalid section identification match control\n"

	check("SET MESSAGE FAFILE", "", "")
	check("SET MESSAGE FA.MSG", refused, "%X100002E4")
	check(one, unknown, "")
	check("SET MESSAGE FA.OBJ", refused, "%X100002E4")
	check("SET MESSAGE SYS$SHARE:LIBRTL", refused, "%X100002E4")

	// /DELETE with a file changes nothing, and a wildcard is refused.
	check("SET MESSAGE FAFILE", "", "")
	check("SET MESSAGE/DELETE FAFILE", "%CLI-E-CONFQUAL, conflicting qualifiers\n", "%X10038802")
	check(one, "%MSGA-E-ONE, the first message\n", "")
	check("SET MESSAGE *.EXE", "%RMS-F-WLD, invalid wildcard operation\n", "%X10018744")

	// A subprocess starts with no message file (M07), and the creator
	// keeps its own.
	check("SET MESSAGE FAFILE", "", "")

	if got := s.Run("SPAWN " + one); !strings.Contains(got, strings.TrimSpace(unknown)) {
		t.Errorf("a subprocess shows %q, want %q in it", got, strings.TrimSpace(unknown))
	}

	check(one, "%MSGA-E-ONE, the first message\n", "")

	// The file with a device and a directory (M08), and a file with a
	// field qualifier in one command (Q11).
	check("SET MESSAGE/DELETE", "", "")
	check("SET MESSAGE/NOIDENTIFICATION SYS$SYSDEVICE:[M214F]FAFILE", "", "")
	check(one, "%MSGA-E-ONE, the first message\n", "")
	check(`WRITE SYS$OUTPUT F$ENVIRONMENT("MESSAGE")`, "/FACILITY/SEVERITY/NOIDENTIFICATION/TEXT\n", "")
	check("SET MESSAGE/IDENTIFICATION", "", "%X10000001")
	check(one, "%MSGA-E-ONE, the first message\n", "")

	// SYS$MESSAGE is a directory of the system volume, where a message
	// file can be kept.
	check("COPY FAFILE.EXE SYS$MESSAGE:", "", "")
	check("SET MESSAGE SYS$MESSAGE:FAFILE", "", "%X10000001")
	check(one, "%MSGA-E-ONE, the first message\n", "")

	// A file that the process may not read is refused, and its messages
	// are not the process's.
	s.Quietly("SET MESSAGE/DELETE", "SET PROTECTION=(S,O,G,W) FBFILE.EXE", "SET PROCESS/PRIVILEGES=(NOALL,TMPMBX,NETMBX)")
	check("SET MESSAGE FBFILE", "%RMS-E-PRV, insufficient privilege or file protection violation\n", "%X1001829A")
	check(one, unknown, "")
}
