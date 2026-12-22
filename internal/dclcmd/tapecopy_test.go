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

	// The variable-length copy back is marked to be erased; the
	// Stream_LF one is not (testdata/rms200's
	// C03 and F01: VAR, VFC, and Stream_CR are, the rest not).
	full := s.Run("DIRECTORY/FULL BACK.TXT")
	if !strings.Contains(full, "Variable length, maximum 0 bytes, longest 11 bytes\n") ||
		!strings.Contains(full, "No version limit, Erase before deletion\n") {
		t.Errorf("DIRECTORY/FULL BACK.TXT\n%s", full)
	}

	s.WriteText("[R200]LF.FDL", "RECORD", "  FORMAT STREAM_LF", "  CARRIAGE_CONTROL CARRIAGE_RETURN")
	s.Quietly("CREATE/FDL=LF.FDL LF.TXT")
	s.Quietly("COPY LF.TXT MUA0:", "COPY MUA0:LF.TXT LFBACK.TXT")

	if full := s.Run("DIRECTORY/FULL LFBACK.TXT"); !strings.Contains(full, "Stream_LF") || strings.Contains(full, "Erase") {
		t.Errorf("DIRECTORY/FULL LFBACK.TXT\n%s", full)
	}

	// Named with "[]" and the version as given (testdata/rms200's C03).
	if got := s.Run("COPY MUA0:NOSUCH.TXT X.X"); got != "%COPY-E-OPENIN, error opening MUA0:[]NOSUCH.TXT; as input\n-RMS-E-FNF, file not found\n" {
		t.Errorf("COPY MUA0:NOSUCH.TXT X.X\n%s", got)
	}

	// A tape mounted write locked refuses the output at the create,
	// named with the default directory (testdata/rms200's F01).
	s.Quietly("DISMOUNT/NOUNLOAD MUA0:")

	if got := s.Run("MOUNT/NOASSIST/NOWRITE MUA0: RMS001"); !strings.Contains(got, "MOUNTED") {
		t.Fatalf("MOUNT/NOWRITE\n%s", got)
	}

	want := "%COPY-E-OPENOUT, error opening MUA0:[R200]T.TXT;1 as output\n" +
		"-RMS-E-WLK, device currently write locked\n" +
		"%COPY-W-NOTCOPIED, SYS$SYSDEVICE:[R200]T.TXT;1 not copied\n"
	if got := s.Run("COPY T.TXT MUA0:"); got != want {
		t.Errorf("COPY T.TXT MUA0: (write locked)\n%s\nwant\n%s", got, want)
	}

}

// TestTapeCopyRecordTooLong: a file whose longest record and its count
// pass the tape's block is refused at the create, OPENOUT naming the
// output with the default directory, over RMS$_CRE and SS$_BADATTRIB,
// then NOTCOPIED, $STATUS %X106710A2; one that fills the block is
// copied (VMS 7.1, testdata/rms200's C01: 2045 and 2044 bytes in blocks
// of 2048).
func TestTapeCopyRecordTooLong(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	initializedReel(t, s, "MUA0", "RMS001", "")

	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[R200]")
	s.WriteText("[R200]N.TXT", strings.Repeat("N", 2044))
	s.WriteText("[R200]M.TXT", strings.Repeat("M", 2045))
	s.Quietly("SET DEFAULT SYS$SYSDEVICE:[R200]")

	if got := s.Run("MOUNT/NOASSIST MUA0: RMS001"); !strings.Contains(got, "MOUNTED") {
		t.Fatalf("MOUNT\n%s", got)
	}

	if got := s.Run("COPY/LOG N.TXT MUA0:"); got != "%COPY-S-COPIED, SYS$SYSDEVICE:[R200]N.TXT;1 copied to MUA0:[]N.TXT;1 (1 record)\n" {
		t.Errorf("COPY/LOG N.TXT MUA0:\n%s", got)
	}

	want := "%COPY-E-OPENOUT, error opening MUA0:[R200]M.TXT;1 as output\n" +
		"-RMS-E-CRE, ACP file create failed\n" +
		"-SYSTEM-F-BADATTRIB, bad attribute control list\n" +
		"%COPY-W-NOTCOPIED, SYS$SYSDEVICE:[R200]M.TXT;1 not copied\n"
	if got := s.Run("COPY M.TXT MUA0:"); got != want {
		t.Errorf("COPY M.TXT MUA0:\n%s\nwant\n%s", got, want)
	}

	if got := s.Run("SHOW SYMBOL $STATUS"); got != "  $STATUS == \"%X106710A2\"\n" {
		t.Errorf("$STATUS %s", got)
	}

	if got := s.Run("DIRECTORY MUA0:"); !strings.Contains(got, "N.TXT;1") || strings.Contains(got, "M.TXT") {
		t.Errorf("DIRECTORY MUA0:\n%s", got)
	}
}

// TestTapeCopyEmpty: a wildcard COPY from a labeled tape with no files
// is SEARCHFAIL naming the tape's file, MUA0:[]*.*;, over RMS$_FNF, as
// TYPE's is, not a disk's name over RMS$_DNR.
func TestTapeCopyEmpty(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	initializedReel(t, s, "MUA0", "EMPTY1", "")
	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[R203]", "SET DEFAULT SYS$SYSDEVICE:[R203]")

	if got := s.Run("MOUNT/NOASSIST MUA0: EMPTY1"); !strings.Contains(got, "MOUNTED") {
		t.Fatalf("MOUNT\n%s", got)
	}

	want := "%COPY-E-SEARCHFAIL, error searching for MUA0:[]*.*;\n-RMS-E-FNF, file not found\n"
	if got := s.Run("COPY MUA0:*.* []"); got != want {
		t.Errorf("COPY MUA0:*.* []\n%s\nwant\n%s", got, want)
	}
}
