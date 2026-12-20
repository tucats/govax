package dclcmd_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/sysvol"
)

// TestSetFileAttributes: SET FILE/ATTRIBUTES writes a file's record
// attributes, says MODIFIED as VMS 7.1 did with its status, refuses a
// number too large before changing anything, and leaves a keyword that
// isn't one to DCL (testdata/bck196's A cases; docs/planning/PHASE-196 -
// save sets from elsewhere.md, Decision 1).
func TestSetFileAttributes(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)

	// A file of 1024 bytes as an image's blocks: undefined, 512.
	s.WriteFile("[000000]A196.BIN", make([]byte, 1024), sysvol.Binary)

	attr := func(item string) string {
		t.Helper()

		return strings.TrimSpace(s.Run(`WRITE SYS$OUTPUT F$FILE_ATTRIBUTES("SYS$DISK:[000000]A196.BIN","` + item + `")`))
	}

	status := func() string {
		t.Helper()

		return strings.TrimSpace(s.Run(`WRITE SYS$OUTPUT F$FAO("!XL",$STATUS)`))
	}

	s.Quietly("SET DEFAULT SYS$SYSDEVICE:[000000]")

	// A01: the repair, and MODIFIED as the command's status.
	got := s.Run("SET FILE/ATTRIBUTE=(RFM:FIX,LRL:256,MRS:256)/LOG A196.BIN")
	if !strings.HasPrefix(got, "%SET-I-MODIFIED, ") || !strings.HasSuffix(got, "[000000]A196.BIN;1 modified\n") {
		t.Errorf("SET FILE/ATTRIBUTE/LOG: %q", got)
	}

	if st := status(); st != "107781AB" {
		t.Errorf("$STATUS after MODIFIED = %s, want 107781AB", st)
	}

	for item, want := range map[string]string{"RFM": "FIX", "LRL": "256", "MRS": "256", "ORG": "SEQ"} {
		if got := attr(item); got != want {
			t.Errorf("after the repair, %s = %q, want %q", item, got, want)
		}
	}

	// Every numeric keyword, ORG, and RAT, quietly without /LOG.
	s.Quietly("SET FILE/ATTRIBUTES=(BKS:3,DEQ:7,FSZ:2,GBC:5,RAT:(CR,BLK),RFM:VFC,ORG:REL) A196.BIN")

	for item, want := range map[string]string{
		"BKS": "3", "DEQ": "7", "FSZ": "2", "GBC": "5", "RAT": "CR", "RFM": "VFC", "ORG": "REL",
	} {
		if got := attr(item); got != want {
			t.Errorf("%s = %q, want %q", item, got, want)
		}
	}

	// RAT:NONE takes the record attributes away; ORG:SEQ puts the
	// organization back without touching the record format.
	s.Quietly("SET FILE/ATTRIBUTES=(RAT:NONE,ORG:SEQ) A196.BIN")

	for item, want := range map[string]string{"RAT": "", "RFM": "VFC", "ORG": "SEQ"} {
		if got := attr(item); got != want {
			t.Errorf("after RAT:NONE, %s = %q, want %q", item, got, want)
		}
	}

	// A03: too large for its word, SET-E-SYNTAX, %X107710FA, and nothing
	// changed, the RFM before it in the list included.
	if got := s.Run("SET FILE/ATTRIBUTES=(RFM:FIX,LRL:70000) A196.BIN"); got != "%SET-E-SYNTAX, error parsing '70000'\n" {
		t.Errorf("LRL:70000: %q", got)
	}

	if st := status(); st != "107710FA" {
		t.Errorf("$STATUS after SYNTAX = %s, want 107710FA", st)
	}

	if got := attr("RFM"); got != "VFC" {
		t.Errorf("after the refusal, RFM = %q, want VFC (unchanged)", got)
	}

	// A byte field's largest, and one past it; a number that isn't one.
	s.Quietly("SET FILE/ATTRIBUTES=BKS:255 A196.BIN")

	for _, bad := range []string{"BKS:256", "DEQ:X1", "EBK:-1"} {
		_, value, _ := strings.Cut(bad, ":")
		if got := s.Run("SET FILE/ATTRIBUTES=" + bad + " A196.BIN"); got != "%SET-E-SYNTAX, error parsing '"+value+"'\n" {
			t.Errorf("%s: %q", bad, got)
		}
	}

	// A02: a keyword that isn't one, DCL's IVKEYW.
	for line, segment := range map[string]string{
		"SET FILE/ATTRIBUTE=(RFM:XYZ) A196.BIN": `\XYZ\`,
		"SET FILE/ATTRIBUTE=(QQQ:1) A196.BIN":   `\QQQ\`,
	} {
		if got := s.Run(line); !strings.Contains(got, "IVKEYW") || !strings.Contains(got, segment) {
			t.Errorf("%s: %q", line, got)
		}
	}

	// A04: one keyword without parentheses, /ATTRIBUTES spelled out.
	if got := s.Run("SET FILE/ATTRIBUTES=ORG:SEQ/LOG A196.BIN"); !strings.Contains(got, "modified") {
		t.Errorf("ORG:SEQ/LOG: %q", got)
	}
}
