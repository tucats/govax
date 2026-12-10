package dclcmd_test

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/anldisk/damage"
	"github.com/tucats/govax/internal/console/consoletest"
)

// startLine is a run's first line on govax's DUA1:.
var startLine = regexp.MustCompile(`^Analyze/Disk_Structure for _GOVAX\$DUA1: started on [ 0-9]\d-[A-Z]{3}-\d{4} \d\d:\d\d:\d\d\.\d\d$`)

// analyzeDiskSystem is a govax with the damage package's sample volume,
// harmed by harm, mounted on DUA1:.
func analyzeDiskSystem(t *testing.T, harm func(*damage.Volume) error) *consoletest.System {
	t.Helper()

	path := filepath.Join(t.TempDir(), "sample.dsk")
	if err := damage.BuildSample(path, "SAMPLE"); err != nil {
		t.Fatal(err)
	}

	v, err := damage.Open(path)
	if err != nil {
		t.Fatal(err)
	}

	if err := harm(v); err != nil {
		t.Fatal(err)
	}

	if err := v.Close(); err != nil {
		t.Fatal(err)
	}

	s := consoletest.NewSystem(t, nil)
	if got := s.Run(fmt.Sprintf(`MOUNT DUA1: "%s"`, path)); !strings.Contains(got, "MOUNTED") {
		t.Fatalf("MOUNT:\n%s", got)
	}

	return s
}

// TestAnalyzeDiskStructure runs the command on a volume with a lost file:
// its messages, its listing, /OUTPUT's and /LIST's files, and $STATUS.
func TestAnalyzeDiskStructure(t *testing.T) {
	t.Parallel()

	s := analyzeDiskSystem(t, func(v *damage.Volume) error { return v.RemoveEntry(damage.SampleSmall1) })

	want := "%ANALDISK-I-OPENQUOTA, error opening QUOTA.SYS\n" +
		"-SYSTEM-W-NOSUCHFILE, no such file\n" +
		"%ANALDISK-W-LOSTHEADER, file (15,1,1) SMALL.TXT;1\n" +
		"\tnot found in a directory\n"

	// Without /LIST, a start line and a blank line come first, as VMS
	// 7.1's did (testdata/backup69/vax/round2/run2.log).
	got := s.Run("ANALYZE/DISK_STRUCTURE DUA1:")
	start, rest, _ := strings.Cut(got, "\n\n")

	if !startLine.MatchString(start) || rest != want {
		t.Errorf("ANALYZE/DISK_STRUCTURE:\n%s\nwant a start line, then\n%s", got, want)
	}

	// SS$_NORMAL, after warnings (Decision 9).
	if got := s.Run("WRITE SYS$OUTPUT $STATUS"); got != "%X00000001\n" {
		t.Errorf("$STATUS is %q", got)
	}

	// /LIST to SYS$OUTPUT: the messages, then the listing, titled with
	// the device.
	got = s.Run("ANALYZE/DISK_STRUCTURE/LIST DUA1:")
	if !strings.HasPrefix(got, want+"Listing of index file on DUA1:\n") ||
		!strings.Contains(got, "\n(00000001,00001,001)  INDEXF.SYS;1 ") {
		t.Errorf("/LIST:\n%s", got)
	}

	// /OUTPUT and /LIST to files: nothing on the terminal, and with /LIST
	// no start line.
	s.Quietly("ANALYZE/DISK_STRUCTURE/OUTPUT=DUA0:[000000]ANA.OUT/LIST=DUA0:[000000]ANA DUA1:")

	if got := s.Run("TYPE DUA0:[000000]ANA.OUT"); got != want {
		t.Errorf("/OUTPUT's file:\n%s", got)
	}

	if got := s.Run("TYPE DUA0:[000000]ANA.LIS"); !strings.HasPrefix(got, "Listing of index file on DUA0:[000000]ANA\n") {
		t.Errorf("/LIST's file:\n%s", got)
	}

	// /NOOUTPUT: nothing at all.
	s.Quietly("ANALYZE/DISK_STRUCTURE/NOOUTPUT DUA1:")
}

// TestAnalyzeDiskStructureDevice: a device that doesn't exist is VMS's
// NOSUCHDEV, and one that does but has no volume mounted DEVNOTMOUNT.
func TestAnalyzeDiskStructureDevice(t *testing.T) {
	t.Parallel()

	s := analyzeDiskSystem(t, func(*damage.Volume) error { return nil })
	s.Quietly("DISMOUNT DUA1:")

	for device, want := range map[string]string{
		"DUA5:": "%SYSTEM-W-NOSUCHDEV, no such device available\n",
		"DUA1:": "%SYSTEM-F-DEVNOTMOUNT, device is not mounted\n",
	} {
		if got := s.Run("ANALYZE/DISK_STRUCTURE " + device); got != want {
			t.Errorf("%s:\n%s\nwant\n%s", device, got, want)
		}
	}
}
