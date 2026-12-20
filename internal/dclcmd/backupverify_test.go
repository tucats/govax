package dclcmd_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
)

// TestBackupVerify: /VERIFY's second pass after a save, every file saved
// with its directory files, and after a restore, the files created by
// their saved versions, even with /NEW_VERSION (testdata/bck196's D04 to
// D06; docs/planning/PHASE-196 - save sets from elsewhere.md, Decision 3).
func TestBackupVerify(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)

	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[V196.SUB]")
	s.WriteText("[V196]A.TXT", "alpha")
	s.WriteText("[V196.SUB]B.TXT", "beta", "gamma")
	s.Quietly("SET DEFAULT SYS$SYSDEVICE:[000000]")

	got := s.Run("BACKUP/VERIFY/LOG [V196...]*.*;* V196.BCK/SAVE_SET")

	compared := func(text string) []string {
		var names []string

		for line := range strings.SplitSeq(text, "\n") {
			if name, ok := strings.CutPrefix(line, "%BACKUP-S-COMPARED, compared "); ok {
				names = append(names, name[strings.Index(name, "["):])
			}
		}

		return names
	}

	if !strings.Contains(got, "%BACKUP-I-STARTVERIFY, starting verification pass\n") {
		t.Errorf("the save says no STARTVERIFY:\n%s", got)
	}

	if want := "[V196]A.TXT;1 [V196]SUB.DIR;1 [V196.SUB]B.TXT;1"; strings.Join(compared(got), " ") != want {
		t.Errorf("the save compared %q, want %s:\n%s", compared(got), want, got)
	}

	// The restore compares the files it created, not the directories.
	got = s.Run("BACKUP/VERIFY/LOG V196.BCK/SAVE_SET [R196...]")
	if want := "[R196.V196]A.TXT;1 [R196.V196.SUB]B.TXT;1"; strings.Join(compared(got), " ") != want {
		t.Errorf("the restore compared %q, want %s:\n%s", compared(got), want, got)
	}

	// /NEW_VERSION makes ;2 and compares ;1, the same data, quietly.
	got = s.Run("BACKUP/VERIFY V196.BCK/SAVE_SET [R196...]/NEW_VERSION")
	if got != "%BACKUP-I-STARTVERIFY, starting verification pass\n" {
		t.Errorf("/NEW_VERSION/VERIFY:\n%s", got)
	}

	if st := strings.TrimSpace(s.Run(`WRITE SYS$OUTPUT F$FAO("!XL",$STATUS)`)); st != "10000001" {
		t.Errorf("$STATUS = %s", st)
	}

	// Without /VERIFY, no second pass.
	if got := s.Run("BACKUP V196.BCK/SAVE_SET [R196B...]"); got != "" {
		t.Errorf("a restore without /VERIFY: %q", got)
	}
}
