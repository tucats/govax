package dclcmd_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
)

// TestListingToNL: a listing written to the null device is taken and
// kept nowhere, BACKUP's messages still shown: BACKUP/LIST=NL: (VMS 7.1:
// testdata/bck196's A01 and B cases), and DIRECTORY's and SEARCH's
// /OUTPUT=NL:, which share its writer (docs/planning/PHASE-196 - save
// sets from elsewhere.md, subtask 11).
func TestListingToNL(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)

	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[N196]")
	s.WriteText("[N196]A.TXT", "alpha")
	s.Quietly("SET DEFAULT SYS$SYSDEVICE:[N196]")
	s.Quietly("BACKUP A.TXT A.BCK/SAVE_SET")

	status := func() string {
		return strings.TrimSpace(s.Run(`WRITE SYS$OUTPUT F$FAO("!XL",$STATUS)`))
	}

	for _, line := range []string{
		"BACKUP/LIST=NL: A.BCK/SAVE_SET",
		"BACKUP/LIST=_NLA0:/FULL A.BCK/SAVE_SET",
		"DIRECTORY/OUTPUT=NL: A.TXT",
		"SEARCH/OUTPUT=NL: A.TXT alpha",
	} {
		if got := s.Run(line); got != "" {
			t.Errorf("%s:\n%s", line, got)
		}

		if st := status(); !strings.HasSuffix(st, "1") {
			t.Errorf("%s: $STATUS %s", line, st)
		}
	}

	// A file that isn't a save set: the listing goes nowhere, the
	// message to SYS$OUTPUT.
	got := s.Run("BACKUP/LIST=NL: A.TXT/SAVE_SET")
	if !strings.Contains(got, "%BACKUP-") || strings.Contains(got, "Listing of save set") {
		t.Errorf("BACKUP/LIST=NL: of a text file:\n%s", got)
	}

	if got := s.Run("DIRECTORY/NOHEAD/NOTRAIL NL*.LIS"); strings.Contains(got, "NL") {
		t.Errorf("a listing file was made:\n%s", got)
	}
}
