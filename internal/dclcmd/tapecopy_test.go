package dclcmd_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
)

// TestTapeCopy: COPY to and from a labeled tape (docs/planning/PHASE-200 -
// RMS and DCL on tape.md, subtask 4): /LOG counts records and names the
// tape file "MUA0:[]NAME.TYPE;version", the input's version where the
// output takes its name and ";0" where it names the file, as VMS 7.1's
// COPY did (testdata/tp197's F01); a copy back makes a disk file of the
// tape file's records and format; a wildcard copies every file; an
// input not on the tape is OPENIN over RMS$_FNF.
func TestTapeCopy(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	initializedReel(t, s, "MUA0", "RMS001", "")

	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[R200]")
	s.WriteText("[R200]T.TXT", "first line", "second line", "", "fourth")
	s.Quietly("SET DEFAULT SYS$SYSDEVICE:[R200]")

	if got := s.Run("MOUNT/NOASSIST MUA0: RMS001"); !strings.Contains(got, "MOUNTED") {
		t.Fatalf("MOUNT\n%s", got)
	}

	for _, c := range []struct{ cmd, want string }{
		{"COPY/LOG T.TXT MUA0:", "%COPY-S-COPIED, SYS$SYSDEVICE:[R200]T.TXT;1 copied to MUA0:[]T.TXT;1 (4 records)\n"},
		{"COPY/LOG T.TXT MUA0:OTHER.DAT", "%COPY-S-COPIED, SYS$SYSDEVICE:[R200]T.TXT;1 copied to MUA0:[]OTHER.DAT;0 (4 records)\n"},
		{"COPY/LOG MUA0:T.TXT BACK.TXT", "%COPY-S-COPIED, MUA0:[]T.TXT;1 copied to SYS$SYSDEVICE:[R200]BACK.TXT;1 (4 records)\n"},
		{"TYPE BACK.TXT", "first line\nsecond line\n\nfourth\n"},
		// The search starts at the file after T.TXT, which the copy
		// before read (testdata/rms200's C02).
		{"COPY/LOG MUA0:*.* *.NEW", "%COPY-S-COPIED, MUA0:[]OTHER.DAT;1 copied to SYS$SYSDEVICE:[R200]OTHER.NEW;1 (4 records)\n" +
			"%COPY-S-COPIED, MUA0:[]T.TXT;1 copied to SYS$SYSDEVICE:[R200]T.NEW;1 (4 records)\n" +
			"%COPY-S-NEWFILES, 2 files created\n"},
		{"TYPE OTHER.NEW", "first line\nsecond line\n\nfourth\n"},
	} {
		if got := s.Run(c.cmd); got != c.want {
			t.Errorf("%s\n%s\nwant\n%s", c.cmd, got, c.want)
		}
	}

	if got := s.Run("DIRECTORY/FULL BACK.TXT"); !strings.Contains(got, "Variable length, maximum 0 bytes, longest 11 bytes\n") {
		t.Errorf("DIRECTORY/FULL BACK.TXT\n%s", got)
	}

	// Named with "[]" and the version as given (testdata/rms200's C03).
	if got := s.Run("COPY MUA0:NOSUCH.TXT X.X"); got != "%COPY-E-OPENIN, error opening MUA0:[]NOSUCH.TXT; as input\n-RMS-E-FNF, file not found\n" {
		t.Errorf("COPY MUA0:NOSUCH.TXT X.X\n%s", got)
	}
}
