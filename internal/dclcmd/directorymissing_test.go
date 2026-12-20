package dclcmd_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
)

// TestDirectoryMissingElement: an element of DIRECTORY's list whose
// directory doesn't exist, [dir...] included, is OPENIN with RMS$_DNF in
// its place, after the directory before it, and the listing goes on, as
// VMS 7.1's DIRECTORY [VB69CRC...],[VHOST...] showed it (testdata/
// backup69's round 2). A name alone is the command's failure.
func TestDirectoryMissingElement(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)

	got := s.Run("DIRECTORY SYS$SYSDEVICE:[000000]INDEXF.SYS,[NOSUCH196...],[000000]BITMAP.SYS")

	for _, want := range []string{
		"\nTotal of 1 file.\n%DIRECT-E-OPENIN, error opening SYS$SYSDEVICE:[NOSUCH196...]*.*;* as input\n" +
			"-RMS-E-DNF, directory not found\n-SYSTEM-W-NOSUCHFILE, no such file\n",
		"BITMAP.SYS;1",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("listing lacks %q:\n%s", want, got)
		}
	}

	got = s.Run("DIRECTORY SYS$SYSDEVICE:[NOSUCH196...]")
	if want := "%DIRECT-E-OPENIN, error opening SYS$SYSDEVICE:[NOSUCH196...]*.*;* as input\n" +
		"-RMS-E-DNF, directory not found\n-SYSTEM-W-NOSUCHFILE, no such file\n"; got != want {
		t.Errorf("a missing tree alone:\n%s\nwant\n%s", got, want)
	}
}
