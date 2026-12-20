package dclcmd_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
)

// TestBackupTapeQualifiers: on a disk save set the tape qualifiers change
// nothing, /RELEASE_TAPE is BADQUAL, and /BUFFER_COUNT is BUFFQUAL,
// leaving success (testdata/bck196's F01 to F16; docs/planning/
// PHASE-196 - save sets from elsewhere.md, Decision 6).
func TestBackupTapeQualifiers(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)

	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[T196]")
	s.WriteText("[T196]A.TXT", "alpha")
	s.Quietly("SET DEFAULT SYS$SYSDEVICE:[T196]")

	status := func() string {
		return strings.TrimSpace(s.Run(`WRITE SYS$OUTPUT F$FAO("!XL",$STATUS)`))
	}

	for _, line := range []string{
		"BACKUP A.TXT F1.BCK/SAVE_SET/LABEL=(BLISS)",
		"BACKUP/NOASSIST/IGNORE=LABEL A.TXT/REWIND F2.BCK/SAVE_SET",
		"BACKUP A.TXT F3.BCK/SAVE_SET/DENSITY=1600/TAPE_EXPIRATION=1-JAN-2030/MEDIA_FORMAT=COMPACTION/INITIALIZE/NOREWIND/EXACT_ORDER",
	} {
		if got := s.Run(line); got != "" {
			t.Errorf("%s:\n%s", line, got)
		}

		if st := status(); st != "10000001" {
			t.Errorf("%s: $STATUS %s", line, st)
		}
	}

	if got := s.Run("BACKUP/RELEASE_TAPE A.TXT F7.BCK/SAVE_SET"); got != "%BACKUP-F-BADQUAL, qualifier /RELEASE_TAPE is inconsistent with the operation type\n" {
		t.Errorf("/RELEASE_TAPE:\n%s", got)
	}

	if st := status(); st != "10A380EC" {
		t.Errorf("/RELEASE_TAPE: $STATUS %s", st)
	}

	if got := s.Run("DIRECTORY/NOHEAD/NOTRAIL F7.BCK"); !strings.Contains(got, "no files found") && !strings.Contains(got, "FNF") {
		t.Errorf("/RELEASE_TAPE wrote a save set:\n%s", got)
	}

	if got := s.Run("BACKUP/BUFFER_COUNT=3 A.TXT F8.BCK/SAVE_SET"); got != "%BACKUP-I-BUFFQUAL, /BUFFER_COUNT qualifier obsolete - ignored\n" {
		t.Errorf("/BUFFER_COUNT:\n%s", got)
	}

	if st := status(); st != "10000001" {
		t.Errorf("/BUFFER_COUNT: $STATUS %s", st)
	}

	if got := s.Run("BACKUP/LIST/BRIEF F8.BCK/SAVE_SET"); !strings.Contains(got, "A.TXT;1") {
		t.Errorf("/BUFFER_COUNT's save set:\n%s", got)
	}
}
