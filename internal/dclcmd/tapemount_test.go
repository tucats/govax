package dclcmd_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/dclcmd"
	"github.com/tucats/govax/internal/rms"
)

// loadReel puts a blank reel (a new, empty file) in drive, write-locked
// as locked says, as SYSMAN's CONTAINER ATTACH/CREATE would, and returns
// its path.
func loadReel(t *testing.T, s *consoletest.System, drive string, locked bool) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "reel.tap")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := s.Console.RTL.Mounts.Attach(drive, rms.AttachOptions{Name: path, Path: path, Tape: true,
		WriteLocked: locked, Kind: rms.AttachStanding}); err != nil {
		t.Fatal(err)
	}

	return path
}

// TestTapeForeignMount: MOUNT/FOREIGN of a tape and DISMOUNT
// (docs/planning/PHASE-198 - magtape driver.md, subtask 7). A single-user
// govax's mount is a system mount: the drive isn't allocated, and its
// unit status has VALID and UNLOAD. DISMOUNT unloads the reel, leaving
// the drive empty, record-oriented, and its buffer size the mount's, as
// VMS 7.1's after tp197's U01; a second MOUNT is then MEDOFL.
func TestTapeForeignMount(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	loadReel(t, s, "MUA0", false)

	if got := s.Run("MOUNT/FOREIGN MUA0:"); got != "%MOUNT-I-MOUNTED,  mounted on _GOVAX$MUA0:\n" {
		t.Errorf("MOUNT/FOREIGN MUA0:\n%s", got)
	}

	if got := s.Run("MOUNT/FOREIGN MUA0:"); !strings.Contains(got, "DEVMOUNT") {
		t.Errorf("a second MOUNT/FOREIGN MUA0:\n%s", got)
	}

	for _, c := range []struct{ item, want string }{
		{"DEVCHAR", "%X0D4C4021"}, // no DEV$M_ALL: a system mount
		{"DEVBUFSIZ", "%X00000200"},
		{"DEVDEPEND", "%X008105C0"},
		{"STS", "%X00001810"},
		{"MNT", "TRUE"},
		{"FOR", "TRUE"},
		{"MOUNTCNT", "%X00000001"},
		{"LOGVOLNAM", "TAPE$"},
	} {
		if got := tapeDVI(s, "MUA0:", c.item); got != c.want {
			t.Errorf("mounted: F$GETDVI(MUA0:, %s) = %q, want %q", c.item, got, c.want)
		}
	}

	if got := s.Run("SHOW DEVICE MUA0:"); !strings.Contains(got, "GOVAX$MUA0:             Mounted              0                       0     1   1\n") {
		t.Errorf("SHOW DEVICE MUA0: of a foreign tape:\n%s", got)
	}

	if got := s.Run("SHOW DEVICE/FULL MUA0:"); !strings.Contains(got, "    Mount status              System    Mount count                           1\n") ||
		!strings.Contains(got, "  Volume status:  beginning-of-tape, odd parity.\n") {
		t.Errorf("SHOW DEVICE/FULL MUA0: of a foreign tape:\n%s", got)
	}

	if got := s.Run("DISMOUNT MUA0:"); got != "" {
		t.Errorf("DISMOUNT MUA0:\n%s", got)
	}

	if _, loaded := s.Console.RTL.Mounts.Tape("MUA0"); loaded {
		t.Error("the reel is in the drive after DISMOUNT, which unloads it")
	}

	for _, c := range []struct{ item, want string }{
		{"DEVCHAR", "%X0C444021"},
		{"DEVBUFSIZ", "%X00000200"},
		{"DEVDEPEND", "%X008004C0"},
		{"DEVSTS", "%X00000018"},
		{"STS", "%X00000010"},
		{"MNT", "FALSE"},
		{"LOGVOLNAM", ""},
	} {
		if got := tapeDVI(s, "MUA0:", c.item); got != c.want {
			t.Errorf("after DISMOUNT: F$GETDVI(MUA0:, %s) = %q, want %q", c.item, got, c.want)
		}
	}

	if got := s.Run("MOUNT/FOREIGN MUA0:"); !strings.Contains(got, "%MOUNT-F-MEDOFL") {
		t.Errorf("MOUNT/FOREIGN of the empty drive:\n%s", got)
	}

	if got := s.Run("DISMOUNT MUA0:"); !strings.Contains(got, "DEVNOTMOUNT") {
		t.Errorf("DISMOUNT of the empty drive:\n%s", got)
	}
}

// TestTapeForeignMountQualifiers: MOUNT/NOUNLOAD leaves the reel in the
// drive at the dismount, rewound, and so does DISMOUNT/NOUNLOAD;
// /BLOCKSIZE sets the drive's buffer size and /DENSITY its density, a
// density the TU81 hasn't, or a block size out of range, refusing the
// mount; MOUNT's logical name is defined for the mount and deleted at the
// dismount; and /NOWRITE mounts the tape software write-locked.
func TestTapeForeignMountQualifiers(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	loadReel(t, s, "MUA1", false)

	s.Run("MOUNT/FOREIGN/NOUNLOAD/BLOCKSIZE=4096/DENSITY=1600/NOWRITE MUA1: \"\" SCRATCH")

	for _, c := range []struct{ item, want string }{
		{"DEVBUFSIZ", "%X00001000"},
		{"DEVDEPEND", "%X008104C0"},
		{"STS", "%X00000810"}, // VALID, no UNLOAD
		{"SWL", "TRUE"},
	} {
		if got := tapeDVI(s, "MUA1:", c.item); got != c.want {
			t.Errorf("mounted: F$GETDVI(MUA1:, %s) = %q, want %q", c.item, got, c.want)
		}
	}

	if got := s.Run("SHOW LOGICAL SCRATCH"); !strings.Contains(got, `"SCRATCH" = "_MUA1:"`) {
		t.Errorf("SHOW LOGICAL SCRATCH:\n%s", got)
	}

	// The sentence unwrapped, to find its phrases.
	if got := strings.ReplaceAll(s.Run("SHOW DEVICE/FULL MUA1:"), "\n    ", " "); !strings.Contains(got, "mounted foreign, software write-locked,") ||
		!strings.Contains(got, "  Volume status:  no-unload on dismount, beginning-of-tape, odd parity.\n") {
		t.Errorf("SHOW DEVICE/FULL MUA1: mounted /NOUNLOAD/NOWRITE:\n%s", got)
	}

	s.Run("DISMOUNT MUA1:")

	if _, loaded := s.Console.RTL.Mounts.Tape("MUA1"); !loaded {
		t.Error("MOUNT/NOUNLOAD's reel is gone after DISMOUNT")
	}

	if got := s.Run("SHOW LOGICAL SCRATCH"); !strings.Contains(got, "no translation") {
		t.Errorf("SCRATCH after DISMOUNT:\n%s", got)
	}

	// DISMOUNT/NOUNLOAD of a mount made without it.
	s.Run("MOUNT/FOREIGN MUA1:")
	s.Run("DISMOUNT/NOUNLOAD MUA1:")

	if _, loaded := s.Console.RTL.Mounts.Tape("MUA1"); !loaded {
		t.Error("DISMOUNT/NOUNLOAD's reel is gone")
	}

	for _, line := range []string{
		"MOUNT/FOREIGN/DENSITY=800 MUA1:",
		"MOUNT/FOREIGN/DENSITY=556 MUA1:",
		"MOUNT/FOREIGN/BLOCKSIZE=10 MUA1:",
		"MOUNT/FOREIGN/BLOCKSIZE=70000 MUA1:",
	} {
		if got := s.Run(line); !strings.Contains(got, "BADPARAM") {
			t.Errorf("%s:\n%s", line, got)
		}

		if got := tapeDVI(s, "MUA1:", "MNT"); got != "FALSE" {
			t.Errorf("after %s, the tape is mounted", line)
		}
	}
}

// TestTapeLabeledMount: MOUNT of a tape without /FOREIGN looks for a VOL1
// label: a blank reel, or one whose first block is something else, is
// NOTLABELMT, as VMS 7.1 said (testdata/tp197's D03 and W01).
func TestTapeLabeledMount(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	loadReel(t, s, "MUA2", true)

	if got := s.Run("MOUNT MUA2: FIRST1"); got != "%MOUNT-F-NOTLABELMT, tape is not labeled\n" {
		t.Errorf("MOUNT MUA2: FIRST1 of a blank reel:\n%s", got)
	}

	// A write-locked reel mounted foreign: WRITELOCK, then MOUNTED.
	want := "%MOUNT-I-WRITELOCK, volume is write locked\n%MOUNT-I-MOUNTED,  mounted on _GOVAX$MUA2:\n"
	if got := s.Run("MOUNT/FOREIGN MUA2:"); got != want {
		t.Errorf("MOUNT/FOREIGN of a write-locked reel:\n%s\nwant\n%s", got, want)
	}
}

// TestParseTapeDensity: MOUNT/DENSITY takes DEFAULT and a TU drive's
// densities in bits per inch.
func TestParseTapeDensity(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		text string
		want uint32
		ok   bool
	}{
		{"DEFAULT", 0, true},
		{"default", 0, true},
		{"1600", 1600, true},
		{"6250", 6250, true},
		{"800", 800, true},
		{"556", 0, false},
		{"TK50", 0, false},
	} {
		got, ok := dclcmd.ParseTapeDensity(c.text)
		if got != c.want || ok != c.ok {
			t.Errorf("ParseTapeDensity(%q) = %d, %v; want %d, %v", c.text, got, ok, c.want, c.ok)
		}
	}
}
