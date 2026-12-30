package multitest_test

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/jsonrtl"
	"github.com/tucats/govax/internal/multitest"
	"github.com/tucats/govax/internal/testproc"
)

// TestJSONTerminal213 types a JSON text at a terminal to a program that
// reads it with JSON$PARSE_FILE (docs/planning/PHASE-213 - JSON
// library.md, "After the hands-on check"): the sample program JSONDEMO,
// with its file's name, SAMPLE, a logical name for the terminal. The
// lines typed are SAMPLE.JSON's, and Ctrl/Z ends them, so the program
// prints its usual report. VMS 7.1 ran this at the author's simh VAX.
//
// A terminal has no blocks to read. RMS's $OPEN of one stores a record
// format of variable-length records and the device's characteristics
// (testdata/rms213), and the library reads a record-oriented device by
// records.
func TestJSONTerminal213(t *testing.T) {
	if testproc.Isolate(t) {
		return
	}

	sample, err := fs.ReadFile(jsonrtl.Files, jsonrtl.ExampleDir+"/sample.json")
	if err != nil {
		t.Fatal(err)
	}

	s := multitest.New(t, multitest.Options{SystemVolume: true, Homes: true, Accounts: []corevms.UserAccount{alice}})

	l, err := s.Login("ALICE")
	if err != nil {
		t.Fatal(err)
	}

	l.Type(
		"COPY SYS$SYSROOT:[SYSHLP.EXAMPLES.JSON]JSONDEMO.MAR []",
		"MACRO JSONDEMO",
		"LINK JSONDEMO",
		"DEFINE/USER_MODE SAMPLE TT:",
		"RUN JSONDEMO",
	)
	l.Type(strings.Split(strings.TrimSuffix(string(sample), "\n"), "\n")...)
	l.Type("\x1a", "LOGOUT")

	if err := s.Run(); err != nil {
		t.Fatalf("%v\n%s", err, l.Transcript())
	}

	got := l.Transcript()
	for _, want := range []string{
		"\nSite: Computer Center, updated 1985-06-01\n",
		"\nMicroVAX II   1985  0.9 MIPS  standalone      disks: RD53\n",
		"\nTotal: 6.1 MIPS\n",
		"\nA text in the program: [10, 20, 12] adds up to 42\n",
		"\n%JSON-E-WRONGTYPE, JSON item is not of the requested type\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the session lacks %q:\n%s", strings.TrimSpace(want), got)
		}
	}

	// The program's last step displays JSON$_WRONGTYPE on purpose. Any
	// other message of RMS's or the library's is an error.
	rest := strings.Replace(got, "%JSON-E-WRONGTYPE, JSON item is not of the requested type", "", 1)
	if strings.Contains(rest, "%RMS-") || strings.Contains(rest, "%JSON-") {
		t.Errorf("the session has an error:\n%s", got)
	}
}
