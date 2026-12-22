package dclcmd_test

import (
	"strings"
	"testing"

	"github.com/tucats/ods2/ondisk"
)

// TestInitializeDiskParameters: INITIALIZE's disk qualifiers give the
// volume its parameters, which the home block keeps and SHOW DEVICE/FULL
// shows (docs/planning/PHASE-202 - image and incremental backup.md,
// subtask 16).
func TestInitializeDiskParameters(t *testing.T) {
	t.Parallel()

	s := labelSystem(t)
	mounts := s.Console.Commands().Mounts

	init := "INITIALIZE/CLUSTER_SIZE=2/WINDOWS=20/EXTENSION=9/MAXIMUM_FILES=300/HEADERS=40" +
		"/DIRECTORIES=64/NOHIGHWATER/DATA_CHECK/USER_NAME=PROBE/OWNER_UIC=[200,201]" +
		"/PROTECTION=(G:R,W)/INDEX=BEGINNING DUA2: NEWVOL"

	for _, line := range []string{init, "MOUNT/NOASSIST/NOLOG DUA2: NEWVOL"} {
		if got := s.Run(line); got != "" {
			t.Fatalf("%s: %q", line, got)
		}
	}

	show := s.Run("SHOW DEVICE/FULL DUA2:")
	for _, want := range []string{
		"data check on writes",
		"Cluster size                   2",
		"Maximum files allowed               300",
		"Extend quantity                9",
		"Volume owner UIC       [200,201]    Vol Prot            S:RWCD,O:RWCD,G:R,W",
	} {
		if !strings.Contains(show, want) {
			t.Errorf("SHOW DEVICE/FULL has no %q:\n%s", want, show)
		}
	}

	home, _ := mounts.Home("DUA2")
	if want := uint16(ondisk.VchWriteCheck | ondisk.VchNoHighWater); home.Characteristics != want {
		t.Errorf("characteristics = %04X, want %04X", home.Characteristics, want)
	}
}

// TestInitializeDiskOwnership: /GROUP, /NOSHARE, and /SYSTEM give the
// volume their owners and protections, and /PROTECTION fills the
// categories it leaves out from the process's default protection, by the
// DCL Dictionary's INITIALIZE.
func TestInitializeDiskOwnership(t *testing.T) {
	t.Parallel()

	s := labelSystem(t)

	if got := s.Run("SET PROTECTION=(S:RWED,O:RWED,G:RE,W)/DEFAULT"); got != "" {
		t.Fatalf("SET PROTECTION/DEFAULT: %q", got)
	}

	for _, c := range []struct{ qualifiers, owner, protection string }{
		{"", "[SYSTEM]", "S:RWCD,O:RWCD,G:RWCD,W:RWCD"},
		{"/SHARE", "[SYSTEM]", "S:RWCD,O:RWCD,G:RWCD,W:RWCD"},
		{"/NOSHARE", "[SYSTEM]", "S:RWCD,O:RWCD,G,W"},
		{"/GROUP/NOSHARE", "[1,0]", "S:RWCD,O:RWCD,G:RWCD,W"},
		{"/SYSTEM", "[1,1]", "S:RWCD,O:RWCD,G:RWCD,W:RWCD"},
		{"/PROTECTION=(W:R)", "[SYSTEM]", "S:RWCD,O:RWCD,G:RC,W:R"},
		{"/PROTECTION=(G:RWE)/OWNER_UIC=[300,1]", "[300,1]", "S:RWCD,O:RWCD,G:RWC,W"},
		{"/GROUP/OWNER_UIC=[300,1]", "[300,1]", "S:RWCD,O:RWCD,G:RWCD,W"},
	} {
		line := "INITIALIZE" + c.qualifiers + " DUA2: OWNED"
		if got := s.Run(line); got != "" {
			t.Errorf("%s: %q", line, got)

			continue
		}

		s.Run("MOUNT/NOASSIST/NOLOG DUA2: OWNED")

		show := strings.Join(strings.Fields(s.Run("SHOW DEVICE/FULL DUA2:")), " ")
		if !strings.Contains(show, "Volume owner UIC "+c.owner+" Vol Prot "+c.protection+" ") {
			t.Errorf("%s: want owner %s and protection %s:\n%s", line, c.owner, c.protection, show)
		}

		s.Run("DISMOUNT/NOUNLOAD DUA2:")
	}
}

// TestInitializeDiskRefusals: a value out of the DCL Dictionary's range
// or of the wrong kind is BADPARAM (unconfirmed), and /STRUCTURE=1 and
// /BADBLOCKS are not yet supported; nothing is written.
func TestInitializeDiskRefusals(t *testing.T) {
	t.Parallel()

	s := labelSystem(t)
	mounts := s.Console.Commands().Mounts

	const badParam = "%SYSTEM-F-BADPARAM, bad parameter value\n"

	for _, c := range []struct{ qualifiers, want string }{
		{"/WINDOWS=6", badParam},
		{"/WINDOWS=81", badParam},
		{"/EXTENSION=65536", badParam},
		{"/DIRECTORIES=15", badParam},
		{"/DIRECTORIES=16001", badParam},
		{"/HEADERS=15", badParam},
		{"/USER_NAME=THIRTEENCHARS", badParam},
		{"/USER_NAME=\"A B\"", badParam},
		{"/INDEX=SIDEWAYS", badParam},
		{"/INDEX=BLOCK:X", badParam},
		{"/STRUCTURE=5", badParam},
		{"/DENSITY=1600", badParam},
		{"/DENSITY=TRIPLE", badParam},
		{"/STRUCTURE=1", "%GOVAX-E-NOTYET, INITIALIZE/STRUCTURE=1 is not yet supported\n"},
		{"/BADBLOCKS=(10)", "%GOVAX-E-NOTYET, INITIALIZE/BADBLOCKS is not yet supported\n"},
	} {
		line := "INITIALIZE" + c.qualifiers + " DUA2: NEWVOL"
		if got := s.Run(line); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", line, got, c.want)
		}
	}

	if label, _ := mounts.AttachedLabel("DUA2"); label != "SCR191" {
		t.Errorf("the volume's label is %q after the refusals", label)
	}

	// A diskette's density, /VERIFIED, and /ACCESSED change nothing.
	if got := s.Run("INITIALIZE/DENSITY=HD/VERIFIED/ACCESSED=3/STRUCTURE=2 DUA2: NEWVOL"); got != "" {
		t.Errorf("INITIALIZE/DENSITY=HD: %q", got)
	}
}

// TestInitializeDiskErase: /ERASE writes zeros over the drive before the
// volume and sets the volume's ERASE attribute.
func TestInitializeDiskErase(t *testing.T) {
	t.Parallel()

	s := labelSystem(t)
	mounts := s.Console.Commands().Mounts

	for _, line := range []string{"INITIALIZE/ERASE DUA2: ERASED", "MOUNT/NOASSIST/NOLOG DUA2: ERASED"} {
		if got := s.Run(line); got != "" {
			t.Fatalf("%s: %q", line, got)
		}
	}

	if home, _ := mounts.Home("DUA2"); home.Characteristics&ondisk.VchErase == 0 {
		t.Errorf("characteristics = %04X, want ERASE", home.Characteristics)
	}
}

// TestInitializeDiskSystem: /SYSTEM needs a system UIC or SYSPRV.
func TestInitializeDiskSystem(t *testing.T) {
	t.Parallel()

	s := labelSystem(t)

	for _, step := range []struct{ line, want string }{
		{"SET UIC [300,1]", ""},
		{"SET PROCESS/PRIVILEGES=NOSYSPRV", ""},
		{"INITIALIZE/SYSTEM DUA2: SYSVOL", "%INIT-F-NOPRIV, insufficient privilege or object protection violation\n"},
		{"SET PROCESS/PRIVILEGES=SYSPRV", ""},
		{"INITIALIZE/SYSTEM DUA2: SYSVOL", ""},
	} {
		if got := s.Run(step.line); got != step.want {
			t.Errorf("%s:\n got %q\nwant %q", step.line, got, step.want)
		}
	}
}
