package dclcmd_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
)

// TestDiskForeignMount: MOUNT/FOREIGN of a disk (docs/planning/PHASE-202
// - image and incremental backup.md, subtask 9). The pack's label names
// the mount, as VMS 7.1's "OTHER mounted on _SIMVAX$DUA3:" did
// (testdata/inc202's R03); the drive is mounted, foreign, and its
// job's; nothing reaches its files; a second mount of either kind is
// DEVMOUNT, and the container stays in the drive. DISMOUNT ends it, and
// the pack mounts Files-11 again. /NOWRITE makes it write-locked, and a
// container MOUNT/CONTAINER put in the drive goes with the mount.
func TestDiskForeignMount(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	path := inc202Disk(t, "source.dsk")
	attachDisk(t, s, "DUA3", path)

	if got, want := s.Run(`MOUNT/FOREIGN DUA3:`), "%MOUNT-I-MOUNTED, INC202 mounted on _GOVAX$DUA3:\n"; got != want {
		t.Errorf("MOUNT/FOREIGN: %q, want %q", got, want)
	}

	dvi := func() string {
		return strings.TrimSpace(s.Run(`WRITE SYS$OUTPUT F$GETDVI("DUA3:","MNT")," ",F$GETDVI("DUA3:","FOR")," ",F$GETDVI("DUA3:","SWL")," ",F$GETDVI("DUA3:","VOLNAM")`))
	}

	if got, want := dvi(), "TRUE TRUE FALSE INC202"; got != want {
		t.Errorf("F$GETDVI: %q, want %q", got, want)
	}

	show := s.Run(`SHOW DEVICE DUA3:`)
	if !strings.Contains(show, "Mounted alloc") || !strings.Contains(show, "INC202") || !strings.Contains(show, "foreign") {
		t.Errorf("SHOW DEVICE:\n%s", show)
	}

	if got := s.Run(`DIRECTORY DUA3:[000000]`); !strings.Contains(got, "-RMS-E-DNR") {
		t.Errorf("DIRECTORY: %q", got)
	}

	for _, command := range []string{`MOUNT/FOREIGN DUA3:`, `MOUNT DUA3: INC202`} {
		if got := s.Run(command); got != "%MOUNT-F-DEVMOUNT, device is already mounted\n" {
			t.Errorf("%s: %q", command, got)
		}
	}

	if err := s.Console.RTL.Mounts.Detach("DUA3"); err == nil {
		t.Error("Detach of a disk mounted foreign succeeded")
	}

	if got := s.Run(`DISMOUNT/NOUNLOAD DUA3:`); got != "" {
		t.Errorf("DISMOUNT: %q", got)
	}

	if got, want := dvi(), "FALSE FALSE FALSE"; got != want {
		t.Errorf("F$GETDVI after DISMOUNT: %q, want %q", got, want)
	}

	if got := s.Run(`MOUNT DUA3: INC202`); !strings.Contains(got, "INC202 mounted") {
		t.Errorf("MOUNT after DISMOUNT: %q", got)
	}

	s.Quietly(`DISMOUNT/NOUNLOAD DUA3:`)

	if got := s.Run(`MOUNT/FOREIGN/NOWRITE DUA3:`); !strings.Contains(got, "mounted") {
		t.Errorf("MOUNT/FOREIGN/NOWRITE: %q", got)
	}

	if got, want := dvi(), "TRUE TRUE TRUE INC202"; got != want {
		t.Errorf("F$GETDVI, /NOWRITE: %q, want %q", got, want)
	}

	s.Quietly(`DISMOUNT/NOUNLOAD DUA3:`)

	if err := s.Console.RTL.Mounts.Detach("DUA3"); err != nil {
		t.Fatal(err)
	}

	if got := s.Run(`MOUNT/FOREIGN/CONTAINER="` + path + `" DUA3:`); !strings.Contains(got, "INC202 mounted") {
		t.Errorf("MOUNT/FOREIGN/CONTAINER: %q", got)
	}

	s.Quietly(`DISMOUNT/NOUNLOAD DUA3:`)

	if _, attached := s.Console.RTL.Mounts.AttachmentOf("DUA3"); attached {
		t.Error("MOUNT/CONTAINER's container is still in the drive after DISMOUNT")
	}
}
