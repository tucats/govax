package dclcmd_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/anldisk/damage"
	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/dclcmd"
	"github.com/tucats/govax/internal/rms"
)

// mountSameLabel is VMS's refusal of a volume whose label a mounted
// volume of the same domain has, as the DCL Dictionary quotes it (SET
// VOLUME/LABEL's note).
const mountSameLabel = "%MOUNT-F-VOLALRMNT, another volume of same label already mounted"

// TestMountSameLabel: two packs with one label, TWIN, in the drives
// DUA2 and DUA3 of a single-user govax, whose plain MOUNT makes a system
// volume (docs/planning/PHASE-211 - deviations round.md, subtask 8).
//
//   - The second pack's mount is %MOUNT-F-VOLALRMNT, $STATUS
//     %X107280B4, and nothing is mounted: the first volume keeps its
//     DISK$TWIN name, which the second once took from it.
//   - /NOSHARE mounts the second pack privately, as VMS's users mount a
//     copy of a disk, and so does /OVERRIDE=IDENTIFICATION. A private
//     volume is in no domain.
//   - With the first dismounted, the second mounts as a system volume.
func TestMountSameLabel(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	s := consoletest.NewSystem(t, nil)

	for _, device := range []string{"DUA2", "DUA3"} {
		path := filepath.Join(dir, strings.ToLower(device)+".dsk")
		if err := damage.BuildSample(path, "TWIN"); err != nil {
			t.Fatal(err)
		}

		req := dclcmd.ContainerRequest{Device: device, Name: path, Kind: rms.AttachStanding, Trusted: true}
		if _, err := s.Console.Commands().AttachContainer(req); err != nil {
			t.Fatalf("Attach %s: %v", device, err)
		}
	}

	if got := s.Run("MOUNT/NOASSIST DUA2: TWIN"); !strings.Contains(got, "%MOUNT-I-MOUNTED, TWIN mounted on _") {
		t.Fatalf("MOUNT DUA2: TWIN:\n%s", got)
	}

	// The same label, the same domain.
	for _, cmd := range []string{"MOUNT/NOASSIST DUA3: TWIN", "MOUNT/NOASSIST/SYSTEM DUA3: TWIN"} {
		if got := s.Run(cmd); strings.TrimSpace(got) != mountSameLabel {
			t.Errorf("%s:\n%s\nwant %s", cmd, got, mountSameLabel)
		}

		if status := s.Run("SHOW SYMBOL $STATUS"); !strings.Contains(status, `"%X107280B4"`) {
			t.Errorf("%s: %s", cmd, status)
		}

		if _, mounted := s.Console.Mounts.Lookup("DUA3"); mounted {
			t.Fatalf("%s mounted the volume", cmd)
		}
	}

	if got := s.Run("SHOW LOGICAL DISK$TWIN"); !strings.Contains(got, "DUA2:") {
		t.Errorf("DISK$TWIN after the refusals:\n%s", got)
	}

	// A private volume may have any label.
	for _, cmd := range []string{"MOUNT/NOASSIST/NOSHARE DUA3: TWIN", "MOUNT/NOASSIST/OVERRIDE=IDENTIFICATION DUA3:"} {
		if got := s.Run(cmd); !strings.Contains(got, "%MOUNT-I-MOUNTED, TWIN mounted on _") {
			t.Errorf("%s:\n%s", cmd, got)
		}

		if o, _ := s.Console.Mounts.Ownership("DUA3"); o.Kind != rms.MountPrivate {
			t.Errorf("%s: DUA3 is %v, want a private volume", cmd, o.Kind)
		}

		// Each volume has its DISK$TWIN, the private one's in the job's
		// table and the system one's in the system's.
		names := s.Run("SHOW LOGICAL/FULL DISK$TWIN")
		if !strings.Contains(names, `"_DUA3:" [concealed,terminal] (LNM$JOB_`) ||
			!strings.Contains(names, `"_DUA2:" [concealed,terminal] (LNM$SYSTEM_TABLE)`) {
			t.Errorf("%s: DISK$TWIN:\n%s", cmd, names)
		}

		s.Quietly("DISMOUNT/NOUNLOAD DUA3:")

		if names := s.Run("SHOW LOGICAL/FULL DISK$TWIN"); strings.Contains(names, "DUA3") || !strings.Contains(names, "_DUA2:") {
			t.Errorf("%s: DISK$TWIN after DISMOUNT DUA3:\n%s", cmd, names)
		}
	}

	// The label is free again once its volume is dismounted.
	s.Quietly("DISMOUNT/NOUNLOAD DUA2:")

	if got := s.Run("MOUNT/NOASSIST DUA3: TWIN"); !strings.Contains(got, "%MOUNT-I-MOUNTED, TWIN mounted on _") {
		t.Errorf("MOUNT DUA3: TWIN, with DUA2 dismounted:\n%s", got)
	}
}

// twinDrives is a single-user govax with two packs of one label, TWIN,
// in the drives DUA2 and DUA3, neither mounted.
func twinDrives(t *testing.T) *consoletest.System {
	t.Helper()

	dir := t.TempDir()
	s := consoletest.NewSystem(t, nil)

	for _, device := range []string{"DUA2", "DUA3"} {
		path := filepath.Join(dir, strings.ToLower(device)+".dsk")
		if err := damage.BuildSample(path, "TWIN"); err != nil {
			t.Fatal(err)
		}

		req := dclcmd.ContainerRequest{Device: device, Name: path, Kind: rms.AttachStanding, Trusted: true}
		if _, err := s.Console.Commands().AttachContainer(req); err != nil {
			t.Fatalf("Attach %s: %v", device, err)
		}
	}

	return s
}

// TestMountSameLabelShared: a shared volume's label is taken too, and a
// marked volume's (testdata/dcl211b's V22, V24, and V28; subtask 18b).
//
//   - With TWIN mounted /SHARE, a /SYSTEM or /GROUP mount of the second
//     pack is %MOUNT-F-VOLALRMNT; /NOSHARE mounts it.
//   - With TWIN mounted /SYSTEM and marked for dismount, a file on it
//     being open, a /SYSTEM mount of the second pack is still
//     VOLALRMNT, though DISK$TWIN is gone. When the file is closed the
//     volume goes, and the second pack mounts.
func TestMountSameLabelShared(t *testing.T) {
	t.Parallel()

	s := twinDrives(t)

	const mounted = "%MOUNT-I-MOUNTED, TWIN mounted on _"

	if got := s.Run("MOUNT/NOASSIST/SHARE DUA2: TWIN"); !strings.Contains(got, mounted) {
		t.Fatalf("MOUNT/SHARE DUA2: TWIN:\n%s", got)
	}

	for _, cmd := range []string{"MOUNT/NOASSIST/SYSTEM DUA3: TWIN", "MOUNT/NOASSIST/GROUP DUA3: TWIN"} {
		if got := s.Run(cmd); strings.TrimSpace(got) != mountSameLabel {
			t.Errorf("%s, beside a shared volume:\n%s\nwant %s", cmd, got, mountSameLabel)
		}

		if _, there := s.Console.Mounts.Lookup("DUA3"); there {
			t.Fatalf("%s mounted the volume", cmd)
		}
	}

	if got := s.Run("MOUNT/NOASSIST/NOSHARE DUA3: TWIN"); !strings.Contains(got, mounted) {
		t.Errorf("MOUNT/NOSHARE DUA3: TWIN, beside a shared volume:\n%s", got)
	}

	s.Quietly("DISMOUNT/NOUNLOAD DUA3:")
	s.Quietly("DISMOUNT/NOUNLOAD DUA2:")

	// A system volume, marked for dismount with a file open.
	if got := s.Run("MOUNT/NOASSIST/SYSTEM DUA2: TWIN"); !strings.Contains(got, mounted) {
		t.Fatalf("MOUNT/SYSTEM DUA2: TWIN:\n%s", got)
	}

	s.Quietly("OPEN/READ TWINF DUA2:[000000]000000.DIR")

	if got := s.Run("DISMOUNT/NOUNLOAD/OVERRIDE=CHECKS DUA2:"); !strings.Contains(got, "%DISM-I-MARKEDDMT") {
		t.Fatalf("DISMOUNT/OVERRIDE=CHECKS DUA2:\n%s", got)
	}

	if got := s.Run("SHOW LOGICAL DISK$TWIN"); !strings.Contains(got, "%SHOW-S-NOTRAN") {
		t.Errorf("DISK$TWIN, its volume marked for dismount:\n%s", got)
	}

	if got := s.Run("MOUNT/NOASSIST/SYSTEM DUA3: TWIN"); strings.TrimSpace(got) != mountSameLabel {
		t.Errorf("MOUNT/SYSTEM DUA3: TWIN, beside a marked volume:\n%s\nwant %s", got, mountSameLabel)
	}

	s.Quietly("CLOSE TWINF")

	if got := s.Run("MOUNT/NOASSIST/SYSTEM DUA3: TWIN"); !strings.Contains(got, mounted) {
		t.Errorf("MOUNT/SYSTEM DUA3: TWIN, the marked volume gone:\n%s", got)
	}
}

// TestLexicalsNotMounted: a file on a drive whose volume isn't mounted,
// as VMS 7.1's lexical functions answered (testdata/dcl211b's X21):
// F$FILE_ATTRIBUTES is SS$_DEVNOTMOUNT with the specification as its
// segment, and F$SEARCH and F$PARSE are "", though F$PARSE's
// SYNTAX_ONLY still gives the name. A name that no device has stays
// SS$_IVDEVNAM (testdata/dcl211's X05).
func TestLexicalsNotMounted(t *testing.T) {
	t.Parallel()

	s := twinDrives(t)

	got := s.Run(`WRITE SYS$OUTPUT F$FILE_ATTRIBUTES("DUA3:[000000]000000.DIR","EOF")`)
	if want := "%SYSTEM-F-DEVNOTMOUNT, device is not mounted\n \\DUA3:[000000]000000.DIR\\"; strings.TrimSpace(got) != want {
		t.Errorf("F$FILE_ATTRIBUTES of an unmounted drive's file:\n%s\nwant %s", got, want)
	}

	if status := s.Run("SHOW SYMBOL $STATUS"); !strings.Contains(status, `"%X0000007C"`) {
		t.Errorf("$STATUS after it: %s", status)
	}

	for _, c := range [][2]string{
		{`F$SEARCH("DUA3:[000000]000000.DIR")`, "><"},
		{`F$PARSE("DUA3:[000000]000000.DIR")`, "><"},
		{`F$PARSE("DUA3:[000000]000000.DIR",,,,"SYNTAX_ONLY")`, ">DUA3:[000000]000000.DIR;<"},
	} {
		if got := strings.TrimSpace(s.Run(`WRITE SYS$OUTPUT ">",` + c[0] + `,"<"`)); got != c[1] {
			t.Errorf("%s is %s, want %s", c[0], got, c[1])
		}
	}

	got = s.Run(`WRITE SYS$OUTPUT F$FILE_ATTRIBUTES("NOSUCH9:[000000]000000.DIR","EOF")`)
	if !strings.HasPrefix(strings.TrimSpace(got), "%SYSTEM-F-IVDEVNAM, invalid device name") {
		t.Errorf("F$FILE_ATTRIBUTES of a device that isn't there:\n%s", got)
	}
}
