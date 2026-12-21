package dclcmd_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
)

// TestTapeRefusals: what DCL's commands can't do to a tape's files, each
// refused as VMS 7.1 refused it, $STATUS too (testdata/rms200's C06,
// whose messages these are, the names this test's), and what they can:
// APPEND from a tape, CREATE of a file on one, DIRECTORY with the
// default on one.
func TestTapeRefusals(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	initializedReel(t, s, "MUA0", "RMS001", "")

	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[R200]")
	s.WriteText("[R200]T.TXT", "first line", "second line")
	s.WriteText("[R200]V.TXT", "a variable line")
	s.WriteText("[R200]MAKE.COM", "$ CREATE MUA0:NEW.TXT", "typed one", "typed two", "$ EXIT")
	s.Quietly("SET DEFAULT SYS$SYSDEVICE:[R200]")

	if got := s.Run("MOUNT/NOASSIST MUA0: RMS001"); !strings.Contains(got, "MOUNTED") {
		t.Fatalf("MOUNT\n%s", got)
	}

	s.WriteText("[R200]LF.FDL", "RECORD", "  FORMAT STREAM_LF", "  CARRIAGE_CONTROL CARRIAGE_RETURN")
	s.Quietly("CREATE/FDL=LF.FDL LF.TXT")
	s.Quietly("COPY T.TXT MUA0:", "COPY V.TXT MUA0:", "COPY V.TXT MUA0:", "COPY LF.TXT MUA0:")

	const iop = "-RMS-F-IOP, operation invalid for file organization or device\n"

	for _, c := range []struct{ cmd, want, status string }{
		{"DELETE MUA0:T.TXT;1", "%DELETE-W-FILNOTDEL, error deleting MUA0:[]T.TXT;1\n" + iop, "%X109311F0"},
		// Of two V.TXT;1, one is kept.
		{"PURGE MUA0:", "%PURGE-W-FILNOTPUR, error deleting MUA0:[]V.TXT;1\n" + iop, "%X10931230"},
		{"RENAME MUA0:T.TXT MUA0:U.TXT", "%RENAME-E-OPENIN, error opening MUA0:[R200]T.TXT;1 as input\n" + iop, "%X1090109A"},
		{"RENAME T.TXT MUA0:", "%RENAME-E-NOTRENAMED, SYS$SYSDEVICE:[R200]T.TXT;1 not renamed\n" +
			"-RENAME-E-NOTSAMEDEV, Cannot RENAME to a different device\n", "%X1090800A"},
		{"SET FILE/PROTECTION=W:R MUA0:T.TXT;1", "%SET-E-PRONOTCHG, protection on MUA0:[]T.TXT;1 not changed\n" +
			"-LIB-F-INVFILSPE, invalid file specification\n" +
			"%SET-E-PROERR, error protecting MUA0:[]T.TXT;1\n" +
			"-LIB-F-INVFILSPE, invalid file specification\n", "%X10778062"},
		{"SET SECURITY/PROTECTION=W:R MUA0:T.TXT;1", "%SET-F-WRITEERR, error writing MUA0:[]T.TXT;1\n" +
			"-SYSTEM-W-NOSUCHFILE, no such file\n", "%X107710D4"},
		{"CREATE/DIRECTORY MUA0:[X]", "%CREATE-E-DIRNOTCRE, MUA0:[X] directory file not created\n" +
			"-LIB-F-INVFILSPE, invalid file specification\n", "%X109112C2"},
		// A tape's files append, and a Stream_LF one with carriage
		// return to a variable one with carriage return says nothing.
		{"APPEND MUA0:T.TXT V.TXT", "", "%X00000001"},
		{"APPEND MUA0:LF.TXT V.TXT", "", "%X00000001"},
		// A procedure's CREATE, its lines the data after it ($STATUS
		// the procedure's).
		{"@MAKE", "", ""},
	} {
		if got := s.Run(c.cmd); got != c.want {
			t.Errorf("%s\n%s\nwant\n%s", c.cmd, got, c.want)
		}

		if got := strings.TrimSpace(s.Run("WRITE SYS$OUTPUT $STATUS")); c.status != "" && got != c.status {
			t.Errorf("%s: $STATUS %s, want %s", c.cmd, got, c.status)
		}
	}

	if got, want := s.Run("TYPE V.TXT"), "a variable line\nfirst line\nsecond line\n"; got != want {
		t.Errorf("TYPE V.TXT after APPEND\n%s\nwant\n%s", got, want)
	}

	if got, want := s.Run("TYPE MUA0:NEW.TXT"), "typed one\ntyped two\n"; got != want {
		t.Errorf("TYPE MUA0:NEW.TXT\n%s\nwant\n%s", got, want)
	}

	// With the default on the tape, a name without a device is its.
	s.Quietly("SET DEFAULT MUA0:[]")

	got := s.Run("DIRECTORY")
	if !strings.Contains(got, "Directory MUA0:[]\n") || !strings.Contains(got, "NEW.TXT;1") || !strings.Contains(got, "Total of 5 files.") {
		t.Errorf("DIRECTORY with the default on the tape\n%s", got)
	}
}
