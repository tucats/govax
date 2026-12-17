package dclcmd_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tucats/govax/internal/anldisk/damage"
	"github.com/tucats/govax/internal/dclcmd"
	"github.com/tucats/govax/internal/rms"
)

// TestInitializeDevice: INITIALIZE device label writes a new volume over
// the container attached to the drive, which keeps its size, as VMS 7.1
// initialized the pack in its drive, saying nothing (testdata/mnt191's
// Q03); a device with a volume mounted is DEVMOUNT (Q01), an empty drive
// INIT's MEDOFL (Q02), a unit the system can't have NOSUCHDEV, and a
// write-locked drive INIT's WRITLCK (docs/planning/PHASE-191 - containers
// and devices.md, Decision 16).
func TestInitializeDevice(t *testing.T) {
	t.Parallel()

	s := labelSystem(t)
	mounts := s.Console.Commands().Mounts

	before, _ := mounts.AttachmentOf("DUA2")

	for _, step := range []struct{ line, want string }{
		{"MOUNT/NOASSIST DUA2: SCR191", "%MOUNT-I-MOUNTED, SCR191 mounted on _GOVAX$DUA2:\n"},
		{"INITIALIZE DUA2: NEWVOL", "%SYSTEM-F-DEVMOUNT, device is already mounted\n"},
		{"DISMOUNT/NOUNLOAD DUA2:", ""},
		{"INITIALIZE DUA2: newvol", ""},
		{`WRITE SYS$OUTPUT $STATUS`, "%X00000001\n"},
		{"MOUNT/NOASSIST/NOLOG DUA2: NEWVOL", ""},
		{"DIRECTORY/NOHEADING/NOTRAILING DUA2:[000000]000000.DIR", "DUA2:[000000]000000.DIR;1\n"},
		{"DISMOUNT/NOUNLOAD DUA2:", ""},
		{"INITIALIZE DUA3: X191", "%INIT-F-MEDOFL, medium is offline\n"},
		{`WRITE SYS$OUTPUT $STATUS`, "%X107501A4\n"},
		{"INITIALIZE DUA9: X191", "%SYSTEM-W-NOSUCHDEV, no such device available\n"},
	} {
		if got := s.Run(step.line); got != step.want {
			t.Errorf("%s:\n got %q\nwant %q", step.line, got, step.want)
		}
	}

	if after, _ := mounts.AttachmentOf("DUA2"); after.Blocks != before.Blocks {
		t.Errorf("the container's size went from %d to %d blocks", before.Blocks, after.Blocks)
	}

	// A write-locked drive is refused, its volume as it was.
	locked := filepath.Join(t.TempDir(), "locked.dsk")
	if err := damage.BuildSample(locked, "LOCKED"); err != nil {
		t.Fatal(err)
	}

	req := dclcmd.ContainerRequest{Device: "DUA4", Name: locked, Kind: rms.AttachStanding, Trusted: true, WriteLocked: true}
	if _, err := s.Console.Commands().AttachContainer(req); err != nil {
		t.Fatalf("Attach DUA4: %v", err)
	}

	if got, want := s.Run("INITIALIZE DUA4: OTHER"), "%INIT-F-WRITLCK, write lock error\n"; got != want {
		t.Errorf("INITIALIZE of a write-locked drive:\n got %q\nwant %q", got, want)
	}

	if label, _ := mounts.AttachedLabel("DUA4"); label != "LOCKED" {
		t.Errorf("the write-locked drive's label is %q", label)
	}
}

// TestInitializeDeviceOwner: without VOLPRO, INITIALIZE writes over only
// a volume the caller's UIC or [0,0] owns, or a blank disk; another's is
// INIT's NOVOLPRO, as VMS 7.1 refused TESTER (testdata/mnt191's O01, the
// DCL Dictionary's rule).
func TestInitializeDeviceOwner(t *testing.T) {
	t.Parallel()

	s := labelSystem(t)
	mounts := s.Console.Commands().Mounts

	owned := func(owner uint32) {
		t.Helper()

		if err := mounts.InitializeAttached("DUA2", "OWNED", owner); err != nil {
			t.Fatal(err)
		}
	}

	if got := s.Run("SET PROCESS/PRIVILEGES=NOVOLPRO"); got != "" {
		t.Fatalf("SET PROCESS: %s", got)
	}

	owned(0o200<<16 | 0o201)

	if got, want := s.Run("INITIALIZE DUA2: MINE"), "%INIT-F-NOVOLPRO, operation requires VOLPRO privilege\n"; got != want {
		t.Errorf("another's volume:\n got %q\nwant %q", got, want)
	}

	if got, want := s.Run("WRITE SYS$OUTPUT $STATUS"), "%X107528AC\n"; got != want {
		t.Errorf("NOVOLPRO's status = %q, want %q", got, want)
	}

	for _, owner := range []uint32{0, 1<<16 | 4} {
		owned(owner)

		if got := s.Run("INITIALIZE DUA2: MINE"); got != "" {
			t.Errorf("a volume owned by %08X: %q", owner, got)
		}
	}

	// A blank disk: a container with no volume in it.
	blank := filepath.Join(t.TempDir(), "blank.dsk")
	if err := os.WriteFile(blank, make([]byte, 2000*512), 0o600); err != nil {
		t.Fatal(err)
	}

	req := dclcmd.ContainerRequest{Device: "DUA4", Name: blank, Kind: rms.AttachStanding, Trusted: true}
	if _, err := s.Console.Commands().AttachContainer(req); err != nil {
		t.Fatalf("Attach DUA4: %v", err)
	}

	if got := s.Run("INITIALIZE DUA4: BLANK"); got != "" {
		t.Errorf("a blank disk: %q", got)
	}

	if label, _ := mounts.AttachedLabel("DUA4"); label != "BLANK" {
		t.Errorf("DUA4's label is %q, want BLANK", label)
	}

	// VOLPRO writes over another's.
	owned(0o200<<16 | 0o201)

	if got := s.Run("SET PROCESS/PRIVILEGES=VOLPRO"); got != "" {
		t.Fatalf("SET PROCESS: %s", got)
	}

	if got := s.Run("INITIALIZE DUA2: MINE"); got != "" {
		t.Errorf("with VOLPRO: %q", got)
	}

	if label, _ := mounts.AttachedLabel("DUA2"); label != "MINE" {
		t.Errorf("DUA2's label is %q, want MINE", label)
	}
}
