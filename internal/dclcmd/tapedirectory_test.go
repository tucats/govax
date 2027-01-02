package dclcmd_test

import (
	"strings"
	"testing"
	"time"

	"github.com/tucats/govax/internal/console/consoletest"
)

// TestTapeDirectory: DIRECTORY of a labeled tape as VMS 7.1 listed one
// (testdata/rms200's C02): "Directory MUA0:[]", the files in the
// tape's order from the file it is at, /FULL with no revision date and
// a version limit of 0, sizes the blocks on the tape (an empty file
// 0/0), the dates' columns broken at 80 with the owner and protection on
// a line of their own, the file ID two spaces after the name, a
// directory given ignored, and NOFILES for nothing found.
func TestTapeDirectory(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	initializedReel(t, s, "MUA0", "RMS001", "")

	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[R200]")
	s.WriteText("[R200]T.TXT", "first line", "second line", "", "fourth")
	s.WriteText("[R200]V.TXT", "vee")
	s.Quietly("SET DEFAULT SYS$SYSDEVICE:[R200]", "COPY NL: E.TXT")

	if got := s.Run("MOUNT/NOASSIST MUA0: RMS001"); !strings.Contains(got, "MOUNTED") {
		t.Fatalf("MOUNT\n%s", got)
	}

	s.Quietly("COPY T.TXT MUA0:", "COPY V.TXT MUA0:", "COPY E.TXT MUA0:")

	brief := "\nDirectory MUA0:[]\n\n" +
		"T.TXT;1             V.TXT;1             E.TXT;1             \n\n" +
		"Total of 3 files.\n"

	// A tape file is dated at 00:00 of the day it was written, a one-digit
	// day padded with a blank, as VMS writes it.
	today := strings.ToUpper(time.Now().Format("_2-Jan-2006"))

	dates := "   1/1        " + today + " 00:00:00.00   <None specified>\n" +
		"   <None specified>   <No backup recorded>   <None specified>   <None specified>\n" +
		"  [SYSTEM]                         (RWED,RWED,RWED,RWED)\n"

	for _, c := range []struct{ cmd, want string }{
		{"DIRECTORY MUA0:", brief},
		{"DIRECTORY MUA0:[FOO]*.*", brief},
		{"DIRECTORY/FILE_ID/SECURITY MUA0:V.TXT", "\nDirectory MUA0:[]\n\n" +
			"V.TXT;1              (2,1,1)              [SYSTEM]                         (RWED,RWED,RWED,RWED)\n\n" +
			"Total of 1 file.\n"},
		// The lookup without a wildcard leaves the tape at V.TXT, where
		// the next search starts.
		{"DIRECTORY MUA0:V.TXT;0", "\nDirectory MUA0:[]\n\nV.TXT;1             \n\nTotal of 1 file.\n"},
		{"DIRECTORY MUA0:%.TXT", "\nDirectory MUA0:[]\n\n" +
			"V.TXT;1             E.TXT;1             T.TXT;1             \n\n" +
			"Total of 3 files.\n"},
		{"DIRECTORY MUA0:NOSUCH.TXT", "%DIRECT-W-NOFILES, no files found\n"},
	} {
		if got := s.Run(c.cmd); got != c.want {
			t.Errorf("%s\n%q\nwant\n%q", c.cmd, got, c.want)
		}
	}

	full := s.Run("DIRECTORY/FULL MUA0:E.TXT")
	for _, want := range []string{
		"E.TXT;1                       File ID:  (3,1,1)",
		"Size:            0/0          Owner:    [SYSTEM]\n",
		"Revised:   <None specified>\n",
		"File attributes:    Allocation: 0, Extend: 0, Global buffer count: 0\n                    Version limit: 0\n",
		"Record attributes:  Carriage return carriage control, Non-spanned\n",
		"File protection:    System:RWED, Owner:RWED, Group:RWED, World:RWED\n",
	} {
		if !strings.Contains(full, want) {
			t.Errorf("DIRECTORY/FULL lacks %q\n%s", want, full)
		}
	}

	if got := s.Run("DIRECTORY/SIZE=ALL/DATE=ALL/OWNER/PROTECTION MUA0:T.TXT"); !strings.Contains(got, "T.TXT;1                 "+dates) {
		t.Errorf("/DATE=ALL\n%s", got)
	}
}
