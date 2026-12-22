package dclcmd_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/dclcmd"
	"github.com/tucats/govax/internal/rms"
)

// TestDismountUnloads: a plain DISMOUNT unloads a removable disk, as VMS
// 7.1's did an RX33 (testdata/inc202's U01): the drive is on line and
// available, its volume not mounted, and INITIALIZE and MOUNT are MEDOFL
// until a container is attached again. DISMOUNT/NOUNLOAD leaves it in the
// drive, and so does a plain DISMOUNT of a fixed disk, as VMS 7.1 mounted
// an RD53 again (testdata/mnt191's Z01).
func TestDismountUnloads(t *testing.T) {
	t.Parallel()

	s := labelSystem(t) // DUA2 holds an RX33, SCR191

	attached := func(device string) bool {
		_, ok := s.Console.RTL.Mounts.AttachmentOf(device)

		return ok
	}

	// /NOUNLOAD keeps the diskette in the drive.
	s.Quietly("MOUNT/NOLOG DUA2: SCR191", "DISMOUNT/NOUNLOAD DUA2:")

	if !attached("DUA2") {
		t.Fatal("DISMOUNT/NOUNLOAD took DUA2's container out")
	}

	// A plain DISMOUNT unloads it.
	s.Quietly("MOUNT/NOLOG DUA2: SCR191")

	if got := s.Run("DISMOUNT DUA2:"); got != "" {
		t.Errorf("DISMOUNT: %q", got)
	}

	if attached("DUA2") {
		t.Fatal("DISMOUNT left DUA2's container in the drive")
	}

	if got := s.Run(`WRITE SYS$OUTPUT F$GETDVI("DUA2:","AVL"), " ", F$GETDVI("DUA2:","MNT")`); got != "TRUE FALSE\n" {
		t.Errorf("AVL and MNT after the unload: %q", got)
	}

	if got := s.Run("SHOW DEVICE DUA2:"); !strings.Contains(got, "GOVAX$DUA2:             Online               0\n") {
		t.Errorf("SHOW DEVICE after the unload:\n%s", got)
	}

	for line, want := range map[string]string{
		"INITIALIZE DUA2: GONE":     "%INIT-F-MEDOFL, medium is offline\n",
		"MOUNT/NOASSIST DUA2: GONE": "%MOUNT-F-MEDOFL, medium is offline\n",
	} {
		if got := s.Run(line); got != want {
			t.Errorf("%s: %q, want %q", line, got, want)
		}
	}

	// The disk put back mounts again.
	path := filepath.Join(t.TempDir(), "scr191.dsk")
	if err := s.Console.Commands().InitializeContainer(path, 2400, "SCR191", 0, ""); err != nil {
		t.Fatal(err)
	}

	req := dclcmd.ContainerRequest{Device: "DUA2", Name: path, Kind: rms.AttachStanding, Trusted: true}
	if _, err := s.Console.Commands().AttachContainer(req); err != nil {
		t.Fatal(err)
	}

	if got := s.Run("MOUNT/NOASSIST DUA2: SCR191"); !strings.Contains(got, "MOUNTED, SCR191 mounted") {
		t.Errorf("MOUNT of the disk put back: %q", got)
	}

	// A fixed disk, an RD53, stays in its drive.
	fixed := filepath.Join(t.TempDir(), "rd53.dsk")
	if err := s.Console.Commands().InitializeContainer(fixed, 138672, "FIXED", 0, ""); err != nil {
		t.Fatal(err)
	}

	req = dclcmd.ContainerRequest{Device: "DUA3", Name: fixed, Kind: rms.AttachStanding, Trusted: true}
	if _, err := s.Console.Commands().AttachContainer(req); err != nil {
		t.Fatal(err)
	}

	s.Quietly("MOUNT/NOLOG DUA3: FIXED", "DISMOUNT DUA3:")

	if !attached("DUA3") {
		t.Error("DISMOUNT took the RD53's container out")
	}

	if got := s.Run("MOUNT/NOASSIST DUA3: FIXED"); !strings.Contains(got, "MOUNTED, FIXED mounted") {
		t.Errorf("MOUNT of the RD53 again: %q", got)
	}
}
