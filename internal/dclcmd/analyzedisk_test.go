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

	s, _ := analyzeDiskVolume(t, harm)

	return s
}

// analyzeDiskVolume is analyzeDiskSystem, with the volume's container.
func analyzeDiskVolume(t *testing.T, harm func(*damage.Volume) error) (*consoletest.System, string) {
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
	if got := s.Run(fmt.Sprintf(`MOUNT/CONTAINER="%s" DUA1:`, path)); !strings.Contains(got, "MOUNTED") {
		t.Fatalf("MOUNT:\n%s", got)
	}

	return s, path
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

	// /LIST to SYS$OUTPUT, as VMS 7.1 wrote it (the Phase 163 probe,
	// V0D): the title, naming no file, and the time; the messages; then
	// the rows.
	got = s.Run("ANALYZE/DISK_STRUCTURE/LIST DUA1:")
	title, rest, _ := strings.Cut(got, "\n\n")

	if !regexp.MustCompile(`^Listing of index file on \n[ \d]\d-[A-Z]{3}-\d{4} [\d:.]{11}$`).MatchString(title) ||
		!strings.HasPrefix(rest, want+"(00000001,00001,001)  INDEXF.SYS;1 ") {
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

	// /NOOUTPUT: the messages without the start line (V0C).
	if got := s.Run("ANALYZE/DISK_STRUCTURE/NOOUTPUT DUA1:"); got != want {
		t.Errorf("/NOOUTPUT:\n%s\nwant\n%s", got, want)
	}
}

// TestAnalyzeDiskStructureDevice: the devices the command can't analyze,
// with VMS 7.1's messages and $STATUS (the Phase 163 probe, V0A): one
// not mounted, a device that isn't a disk, a file, a device that doesn't
// exist.
func TestAnalyzeDiskStructureDevice(t *testing.T) {
	t.Parallel()

	s := analyzeDiskSystem(t, func(*damage.Volume) error { return nil })
	s.Quietly("DISMOUNT DUA1:")

	for _, tc := range []struct{ device, want, status string }{
		{"DUA1:", "%ANALDISK-F-OPENINDEX, error opening INDEXF.SYS, RVN 1\n-SYSTEM-F-DEVNOTMOUNT, device is not mounted\n", "%X10A58054"},
		{"NL:", "%ANALDISK-F-INVDEVICE, invalid device NL:\n", "%X10A5803C"},
		{"DUA1:[000000]INDEXF.SYS", "%ANALDISK-F-INVDEVICE, invalid device DUA1:[000000]INDEXF.SYS\n", "%X10A5803C"},
		{"DUA9:", "%ANALDISK-F-GETDVI, error getting device characteristics, RVN 1\n-SYSTEM-W-NOSUCHDEV, no such device available\n", "%X10A58034"},
	} {
		if got := s.Run("ANALYZE/DISK_STRUCTURE " + tc.device); got != tc.want {
			t.Errorf("%s:\n%s\nwant\n%s", tc.device, got, tc.want)
		}

		want := fmt.Sprintf("  $STATUS == \"%s\"\n", tc.status)
		if got := s.Run("SHOW SYMBOL $STATUS"); got != want {
			t.Errorf("%s: $STATUS is %q, want %q", tc.device, got, want)
		}
	}
}

// repairStart is a /REPAIR run's first line on govax's DUA1: (the Phase
// 163 probe, V0F).
var repairStart = regexp.MustCompile(`^Analyze/Disk_Structure/Repair for _GOVAX\$DUA1: started on [ 0-9]\d-[A-Z]{3}-\d{4} \d\d:\d\d:\d\d\.\d\d$`)

// TestAnalyzeDiskStructureRepair: /REPAIR of a volume with a lost file
// reports it as a scan does, after its own start line, and enters it in
// [SYSLOST], where DIRECTORY finds it, the volume still mounted; the next
// scan is clean. A volume mounted /NOWRITE isn't repaired: NOREPAIR, then
// the scan.
func TestAnalyzeDiskStructureRepair(t *testing.T) {
	t.Parallel()

	s, container := analyzeDiskVolume(t, func(v *damage.Volume) error { return v.RemoveEntry(damage.SampleSmall1) })

	lost := "%ANALDISK-I-OPENQUOTA, error opening QUOTA.SYS\n" +
		"-SYSTEM-W-NOSUCHFILE, no such file\n" +
		"%ANALDISK-W-LOSTHEADER, file (15,1,1) SMALL.TXT;1\n" +
		"\tnot found in a directory\n"

	s.Quietly("DISMOUNT DUA1:")

	got := s.Run(fmt.Sprintf(`MOUNT/CONTAINER="%s"/NOWRITE DUA1:`, container))
	if !strings.Contains(got, "MOUNTED") {
		t.Fatalf("MOUNT/NOWRITE:\n%s", got)
	}

	got = s.Run("ANALYZE/DISK_STRUCTURE/REPAIR DUA1:")
	start, rest, _ := strings.Cut(got, "\n\n")
	noRepair := "%ANALDISK-E-NOREPAIR, one or more volumes write locked - /REPAIR cancelled\n"

	if !repairStart.MatchString(start) || rest != noRepair+lost {
		t.Errorf("/REPAIR of a volume mounted /NOWRITE:\n%s", got)
	}

	s.Quietly("DISMOUNT DUA1:")
	s.Run(fmt.Sprintf(`MOUNT/CONTAINER="%s" DUA1:`, container))

	got = s.Run("ANALYZE/DISK_STRUCTURE/REPAIR DUA1:")
	start, rest, _ = strings.Cut(got, "\n\n")

	if !repairStart.MatchString(start) || rest != lost {
		t.Errorf("/REPAIR:\n%s\nwant a start line, then\n%s", got, lost)
	}

	if got := s.Run("DIRECTORY/NOHEAD/NOTRAIL DUA1:[SYSLOST]"); got != "DUA1:[SYSLOST]SMALL.TXT;1\n" {
		t.Errorf("[SYSLOST] holds:\n%s", got)
	}

	if got := s.Run("ANALYZE/DISK_STRUCTURE/NOOUTPUT DUA1:"); got != lost[:strings.Index(lost, "%ANALDISK-W")] {
		t.Errorf("after the repair:\n%s", got)
	}
}

// TestAnalyzeDiskStructureQualifiers runs the qualifiers VMS 7.1 took on a
// clean volume (the Phase 163 probe, V0C and V0E): /USAGE's file, with
// VMS's attributes, named or USAGE.DAT; /HOMEBLOCKS's two messages after
// the run's; /READ_CHECK and /RECORD_ATTRIBUTES, which add nothing there.
func TestAnalyzeDiskStructureQualifiers(t *testing.T) {
	t.Parallel()

	s := analyzeDiskSystem(t, func(*damage.Volume) error { return nil })

	quota := "%ANALDISK-I-OPENQUOTA, error opening QUOTA.SYS\n-SYSTEM-W-NOSUCHFILE, no such file\n"

	for _, tc := range []struct{ qualifiers, want string }{
		{"/USAGE=DUA0:[000000]ANA", quota},
		{"/READ_CHECK", quota},
		{"/RECORD_ATTRIBUTES", quota},
		{"/HOMEBLOCKS", quota + "%ANALDISK-I-STARTHMSCAN, starting home block scan RVN 1\n" +
			"%ANALDISK-I-ENDHMSCAN, home block scan completed RVN 1\n"},
	} {
		got := s.Run("ANALYZE/DISK_STRUCTURE DUA1:" + tc.qualifiers)
		if start, rest, _ := strings.Cut(got, "\n\n"); !startLine.MatchString(start) || rest != tc.want {
			t.Errorf("%s:\n%s\nwant a start line, then\n%s", tc.qualifiers, got, tc.want)
		}
	}

	// VMS 7.1's file: variable-length records, carriage return carriage
	// control, the identification record (61 bytes) the longest.
	for item, want := range map[string]string{"RFM": "VAR", "RAT": "CR", "LRL": "61"} {
		if got := s.Run(`WRITE SYS$OUTPUT F$FILE_ATTRIBUTES("DUA0:[000000]ANA.DAT","` + item + `")`); got != want+"\n" {
			t.Errorf("the usage file's %s is %q, want %q", item, got, want)
		}
	}

	s.Quietly("SET DEFAULT DUA0:[000000]")
	s.Run("ANALYZE/DISK_STRUCTURE/USAGE/NOOUTPUT DUA1:")

	if got := s.Run("DIRECTORY/NOHEAD/NOTRAIL USAGE.DAT"); got != "DUA0:[000000]USAGE.DAT;1\n" {
		t.Errorf("/USAGE with no file made\n%s", got)
	}
}
