package dclcmd_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
)

// TestBackupInterchange: /INTERCHANGE leaves a file's ACL out of a save
// and out of a restore, and gives the directories a restore creates the
// process's default protection less delete (testdata/bck196's D02, D09;
// docs/planning/PHASE-196 - save sets from elsewhere.md, Decisions 4
// and 12).
func TestBackupInterchange(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)

	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[I196]")
	s.WriteText("[I196]A.TXT", "alpha")
	s.Quietly("SET DEFAULT SYS$SYSDEVICE:[000000]")
	s.Quietly("SET PROTECTION=(S:RWED,O:RWED,G:RE,W)/DEFAULT")
	s.Quietly("SET SECURITY/ACL=(IDENTIFIER=[1,4],ACCESS=READ) [I196]A.TXT")

	hasACL := func(listing string) bool { return strings.Contains(listing, "(IDENTIFIER=") }

	// A save without /INTERCHANGE keeps the ACL; one with it doesn't,
	// as a plain restore of each shows (a listing shows no ACL, VMS's
	// included).
	s.Quietly("BACKUP [I196]A.TXT KEEP.BCK/SAVE_SET")
	s.Quietly("BACKUP/INTERCHANGE [I196]A.TXT BARE.BCK/SAVE_SET")
	s.Quietly("BACKUP BARE.BCK/SAVE_SET [R3...]")

	if got := s.Run("DIRECTORY/SECURITY [R3.I196]A.TXT"); hasACL(got) {
		t.Errorf("a save with /INTERCHANGE kept the ACL:\n%s", got)
	}

	// A restore of KEEP.BCK: with the ACL, then under /INTERCHANGE
	// without it, its directories (RWE,RWE,RE,).
	s.Quietly("BACKUP KEEP.BCK/SAVE_SET [R1...]")
	s.Quietly("BACKUP/INTERCHANGE KEEP.BCK/SAVE_SET [R2...]")

	if got := s.Run("DIRECTORY/SECURITY [R1.I196]A.TXT"); !hasACL(got) {
		t.Errorf("a restore without /INTERCHANGE lost the ACL:\n%s", got)
	}

	if got := s.Run("DIRECTORY/SECURITY [R2.I196]A.TXT"); hasACL(got) {
		t.Errorf("a restore with /INTERCHANGE kept the ACL:\n%s", got)
	}

	for _, dir := range []string{"[000000]R2.DIR", "[R2]I196.DIR"} {
		got := s.Run("DIRECTORY/PROTECTION " + dir)
		if !strings.Contains(got, "(RWE,RWE,RE,)") {
			t.Errorf("%s under /INTERCHANGE:\n%s", dir, got)
		}
	}

	// On a listing it changes nothing.
	if got, want := s.Run("BACKUP/INTERCHANGE/LIST/FULL KEEP.BCK/SAVE_SET"), s.Run("BACKUP/LIST/FULL KEEP.BCK/SAVE_SET"); got != want {
		t.Errorf("/INTERCHANGE/LIST:\n%s\nwant:\n%s", got, want)
	}
}
