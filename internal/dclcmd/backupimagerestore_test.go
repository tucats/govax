package dclcmd_test

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/rms"
)

// attachDisk puts the container at path in drive's disk drive, as
// SYSMAN's CONTAINER ATTACH would.
func attachDisk(t *testing.T, s *consoletest.System, drive, path string) {
	t.Helper()

	if _, err := s.Console.RTL.Mounts.Attach(drive, rms.AttachOptions{Name: path, Path: path, Kind: rms.AttachStanding}); err != nil {
		t.Fatal(err)
	}
}

// fullSaveSet is VMS 7.1's image save of the probe's volume, as a host
// path BACKUP's input names.
func fullSaveSet(t *testing.T) string {
	t.Helper()

	path, err := filepath.Abs(filepath.Join(inc202, "vax", "full.bck"))
	if err != nil {
		t.Fatal(err)
	}

	return path
}

// directoryLine is a DIRECTORY/FILE_ID/SIZE=ALL/OWNER/PROTECTION line,
// which govax's narrower terminal wraps before the protection.
var directoryLine = regexp.MustCompile(`(?m)^([A-Z0-9$_]+\.[A-Z0-9$_]*;\d+)\s+(\(\d+,\d+,\d+\))\s+(\d+/\d+)\s+(\[[0-9,A-Z]+\])\s+(\([RWED,]*\))`)

// volumeFiles are the files a DIRECTORY/FILE_ID/SIZE=ALL/OWNER/PROTECTION
// of every directory showed, each a line of its name, file ID, sizes,
// owner, and protection, by directory and name.
func volumeFiles(out string) map[string]string {
	files := map[string]string{}
	dir := ""

	for _, block := range strings.Split(out, "\nDirectory ") {
		if d, _, ok := strings.Cut(block, "\n"); ok {
			dir = strings.TrimSpace(d)
		}

		for _, m := range directoryLine.FindAllStringSubmatch(block, -1) {
			files[dir+m[1]] = strings.Join(m[2:], " ")
		}
	}

	return files
}

// volumeFields are the fields of SHOW DEVICE/FULL that an image restore
// sets.
var volumeFields = []*regexp.Regexp{
	regexp.MustCompile(`Volume label\s+"[A-Z0-9]*"`),
	regexp.MustCompile(`Cluster size\s+\d+`),
	regexp.MustCompile(`Free blocks\s+\d+`),
	regexp.MustCompile(`Maximum files allowed\s+\d+`),
	regexp.MustCompile(`Extend quantity\s+\d+`),
	regexp.MustCompile(`Volume owner UIC\s+\S+`),
	regexp.MustCompile(`Vol Prot\s+\S+`),
}

// compareVolume holds govax's look at the restored volume on DUA3: up
// to VMS's INC202V in case id: the volume's fields and every file's
// line, but for the files in known, which differ.
func compareVolume(t *testing.T, s *consoletest.System, id string, known map[string]bool) {
	t.Helper()

	vms := inc202Output(t, id, "@INC202V DUA3:")

	show := s.Run(`SHOW DEVICE/FULL DUA3:`)
	for _, field := range volumeFields {
		if got, want := field.FindString(show), field.FindString(vms); got != want || want == "" {
			t.Errorf("SHOW DEVICE/FULL: %q, VMS's %q", got, want)
		}
	}

	got := volumeFiles(s.Run(`DIRECTORY/FILE_ID/SIZE=ALL/OWNER/PROTECTION DUA3:[000000...]*.*;*`))
	want := volumeFiles(vms)

	if len(want) < 20 {
		t.Fatalf("VMS's listing has %d files", len(want))
	}

	for name, line := range want {
		switch {
		case known[name]:
			if got[name] == line {
				t.Errorf("%s: no longer differs, %s", name, line)
			}
		case got[name] != line:
			t.Errorf("%s: %q, VMS's %q", name, got[name], line)
		}
	}

	for name := range got {
		if _, ok := want[name]; !ok {
			t.Errorf("%s: not on VMS's volume", name)
		}
	}
}

// TestBackupImageRestore: an image restore from VMS 7.1's image save of
// the probe's volume, initialized from the save set (testdata/inc202's
// R01): the files made, CREATED for each but the reserved files saved as
// headers only; the volume's label, cluster size, owner, protection,
// extension, and INITIALIZE's maximum files; every file at its file ID
// with its sizes, owner, and protection; ANALYZE/DISK_STRUCTURE's
// findings; and a silent image compare, as VMS's. BADBLK.SYS differs:
// govax's INITIALIZE gives it two blocks where VMS's gives it none.
func TestBackupImageRestore(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	attachDisk(t, s, "DUA3", inc202Disk(t, "target.dsk"))
	set := fullSaveSet(t)

	if got := s.Run(`MOUNT/FOREIGN DUA3:`); !strings.Contains(got, "mounted on _GOVAX$DUA3:") {
		t.Fatalf("MOUNT/FOREIGN:\n%s", got)
	}

	got := s.Run(`BACKUP/IMAGE/LOG "` + set + `"/SAVE_SET DUA3:`)
	if want := inc202Output(t, "R01", "BACKUP/IMAGE/LOG/NOASSIST MUA1:FULL.BCK/REWIND DUA3:"); got != want {
		t.Errorf("the restore:\n%s\nVMS's:\n%s", got, want)
	}

	if got := strings.TrimSpace(s.Run(`SHOW SYMBOL $STATUS`)); got != `$STATUS == "%X10000001"` {
		t.Errorf("$STATUS: %s", got)
	}

	// The foreign mount's volume is named for the label restored.
	if got := s.Run(`SHOW DEVICE DUA3:`); !strings.Contains(got, "INC202") || !strings.Contains(got, "foreign") {
		t.Errorf("SHOW DEVICE:\n%s", got)
	}

	s.Quietly(`DISMOUNT DUA3:`)
	s.Run(`MOUNT/OVERRIDE=IDENTIFICATION DUA3:`)
	compareVolume(t, s, "R01", map[string]bool{"DUA3:[000000]BADBLK.SYS;1": true})

	analyze := s.Run(`ANALYZE/DISK_STRUCTURE DUA3:`)
	for _, want := range []string{"BADHIGHWATER, file (24,1,1) NOBAK.TXT;1", "LOSTHEADER, file (25,1,1) LOST.TXT;1"} {
		if !strings.Contains(analyze, want) {
			t.Errorf("ANALYZE/DISK_STRUCTURE has no %q:\n%s", want, analyze)
		}
	}

	if n := strings.Count(analyze, "%ANALDISK-"); n != 3 {
		t.Errorf("ANALYZE/DISK_STRUCTURE has %d findings, VMS's 3:\n%s", n, analyze)
	}

	if got := s.Run(`BACKUP/IMAGE/COMPARE "` + set + `"/SAVE_SET DUA3:`); got != "" {
		t.Errorf("the compare:\n%s", got)
	}

	if got := strings.TrimSpace(s.Run(`SHOW SYMBOL $STATUS`)); got != `$STATUS == "%X10000001"` {
		t.Errorf("the compare's $STATUS: %s", got)
	}

	// A changed file is a compare's VERIFYERR.
	s.Quietly(`OPEN/APPEND OUT DUA3:[A]A1.TXT`, `WRITE OUT "a line more"`, `CLOSE OUT`)

	if got := s.Run(`BACKUP/IMAGE/COMPARE "` + set + `"/SAVE_SET DUA3:`); !strings.Contains(got, "VERIFYERR, verification error for block 1 of DUA3:[A]A1.TXT;1") {
		t.Errorf("the compare after a change:\n%s", got)
	}
}

// TestBackupImageNoInitialize: an image restore with /NOINITIALIZE onto
// a pack INITIALIZE made with another cluster size and maximum files
// (testdata/inc202's R03): the pack keeps its parameters, the index file
// grown first (EXTINDEXF), and each file is at its file ID, its
// allocation the pack's clusters.
func TestBackupImageNoInitialize(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	attachDisk(t, s, "DUA3", inc202Disk(t, "target.dsk"))
	set := fullSaveSet(t)

	s.Quietly(`INITIALIZE/CLUSTER_SIZE=3/MAXIMUM_FILES=100 DUA3: OTHER`)

	if got, want := s.Run(`MOUNT/FOREIGN DUA3:`), "%MOUNT-I-MOUNTED, OTHER mounted on _GOVAX$DUA3:\n"; got != want {
		t.Errorf("MOUNT/FOREIGN: %q, want %q", got, want)
	}

	// VMS's output began with the tape's MOUNTED.
	want := inc202Output(t, "R03", "BACKUP/IMAGE/NOINITIALIZE/LOG/NOASSIST MUA1:FULL.BCK/REWIND DUA3:")
	want = want[strings.Index(want, "%BACKUP-I-EXTINDEXF"):]

	if got := s.Run(`BACKUP/IMAGE/NOINITIALIZE/LOG "` + set + `"/SAVE_SET DUA3:`); got != want {
		t.Errorf("the restore:\n%s\nVMS's:\n%s", got, want)
	}

	s.Quietly(`DISMOUNT DUA3:`)
	s.Run(`MOUNT/OVERRIDE=IDENTIFICATION DUA3:`)

	vms := inc202Output(t, "R03", "SHOW DEVICE/FULL DUA3:")
	show := s.Run(`SHOW DEVICE/FULL DUA3:`)

	for _, field := range volumeFields {
		if got, want := field.FindString(show), field.FindString(vms); got != want || want == "" {
			t.Errorf("SHOW DEVICE/FULL: %q, VMS's %q", got, want)
		}
	}

	files := volumeFiles(s.Run(`DIRECTORY/FILE_ID/SIZE=ALL/OWNER/PROTECTION DUA3:[000000...]*.*;*`))
	for name, want := range map[string]string{
		"DUA3:[000000]INDEXF.SYS;1": "(1,1,0) 74/75 [200,201] (RWED,RWED,RE,)",
		"DUA3:[A]BIG.DAT;1":         "(20,1,0) 60/60 [200,201] (RWED,RWED,RE,)",
		"DUA3:[A]A1.TXT;1":          "(14,1,0) 1/3 [200,201] (RWED,RWED,RE,)",
		"DUA3:[000000]A.DIR;1":      "(11,1,0) 1/3 [200,201] (RWE,RWE,RE,E)",
	} {
		if files[name] != want {
			t.Errorf("%s: %q, want %q", name, files[name], want)
		}
	}
}

// TestBackupImageRestoreRefusals: an image restore's output must be a
// disk mounted foreign: one with nothing mounted ends the command as an
// image copy's does, naming the save set's volume, and one mounted
// Files-11 is MOUNTFOR (unconfirmed); a compare's output mounted
// foreign is MOUNTF11 (testdata/inc202's C01). A save set that isn't an
// image save's is NOTIMGSET (govax's).
func TestBackupImageRestoreRefusals(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	attachDisk(t, s, "DUA3", inc202Disk(t, "target.dsk"))
	set := fullSaveSet(t)

	for _, c := range []struct{ setup, command, want string }{
		{"", `BACKUP/IMAGE "` + set + `"/SAVE_SET DUA3:`,
			"%BACKUP-F-PARSE, error opening DUA3:[INC202].;\n-RMS-E-DNR, device not ready, not mounted, or unavailable\n"},
		{`MOUNT/OVERRIDE=IDENTIFICATION DUA3:`, `BACKUP/IMAGE "` + set + `"/SAVE_SET DUA3:`,
			"%BACKUP-F-MOUNTFOR, DUA3: must be mounted /FOREIGN\n"},
		{`DISMOUNT DUA3:`, ``, ``},
		{`MOUNT/FOREIGN DUA3:`, `BACKUP/IMAGE/COMPARE "` + set + `"/SAVE_SET DUA3:`,
			"%BACKUP-F-MOUNTF11, DUA3:[INC202]*.*;* must be mounted Files-11\n"},
	} {
		if c.setup != "" {
			s.Run(c.setup)
		}

		if c.command == "" {
			continue
		}

		if got := s.Run(c.command); got != c.want {
			t.Errorf("%s: %q, want %q", c.command, got, c.want)
		}
	}

	// A save set of files, not of a volume.
	plain := filepath.Join(t.TempDir(), "PLAIN.BCK")
	s.Quietly(`CREATE/DIRECTORY SYS$SYSDEVICE:[R202]`)
	s.WriteText("[R202]PLAIN.TXT", "plain")
	s.Quietly(`BACKUP SYS$SYSDEVICE:[R202]PLAIN.TXT "` + plain + `"/SAVE_SET`)

	if got := s.Run(`BACKUP/IMAGE "` + plain + `"/SAVE_SET DUA3:`); !strings.Contains(got, "NOTIMGSET") {
		t.Errorf("a save set of files: %q", got)
	}
}
