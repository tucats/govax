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

// labelSystem is a govax with a container labeled SCR191 attached to
// DUA2, as the probe testdata/mnt191 had one in its drive (an RX33,
// where the probe's was an RD53).
func labelSystem(t *testing.T) *consoletest.System {
	t.Helper()

	path := filepath.Join(t.TempDir(), "scr191.dsk")
	if err := damage.BuildSample(path, "SCR191"); err != nil {
		t.Fatal(err)
	}

	s := consoletest.NewSystem(t, nil)

	req := dclcmd.ContainerRequest{Device: "DUA2", Name: path, Kind: rms.AttachStanding, Trusted: true}
	if _, err := s.Console.Commands().AttachContainer(req); err != nil {
		t.Fatalf("Attach DUA2: %v", err)
	}

	return s
}

// TestMountLabel: MOUNT's second parameter is the volume's label,
// compared exactly, trailing blanks ignored; a wrong one is VMS 7.1's
// INCVOLLABEL with VOLIDENT under it (testdata/mnt191's B01 to B07),
// and a label that can't be one a line naming /CONTAINER.
func TestMountLabel(t *testing.T) {
	t.Parallel()

	s := labelSystem(t)

	for _, label := range []string{`"scr191"`, "WRONG", `"scr191.dsk"`, "SCR191ABCDEFGHI"} {
		got := s.Run("MOUNT/NOASSIST DUA2: " + label)

		if !strings.HasPrefix(got, "%MOUNT-F-INCVOLLABEL, incorrect volume label\n"+
			"-MOUNT-I-VOLIDENT, label = 'SCR191      ', owner = '") ||
			!strings.Contains(got, "format = 'DECFILE11B  '") {
			t.Errorf("MOUNT DUA2: %s:\n%s", label, got)
		}

		// What govax's MOUNT once took for a container file says how one
		// is mounted now (Decision 13).
		hint := strings.Contains(got, "\n-GOVAX-I-REASON, a container file is named by /CONTAINER: ")
		if want := strings.Contains(label, ".") || len(label) > 12; hint != want {
			t.Errorf("MOUNT DUA2: %s: the /CONTAINER line %v, want %v:\n%s", label, hint, want, got)
		}

		if status := s.Run("SHOW SYMBOL $STATUS"); !strings.Contains(status, `"%X1072010C"`) {
			t.Errorf("MOUNT DUA2: %s: %s", label, status)
		}

		if _, mounted := s.Console.Mounts.Lookup("DUA2"); mounted {
			t.Fatalf("MOUNT DUA2: %s mounted the volume", label)
		}
	}

	got := s.Run(`MOUNT/NOASSIST DUA2: "SCR191 "`)
	if !strings.Contains(got, "%MOUNT-I-MOUNTED, SCR191 mounted on _") {
		t.Errorf(`MOUNT DUA2: "SCR191 ":%s`, got)
	}

	if status := s.Run("SHOW SYMBOL $STATUS"); !strings.Contains(status, `"%X00000001"`) {
		t.Errorf(`MOUNT DUA2: "SCR191 ": %s`, status)
	}

	// The attachment stays when the volume is dismounted.
	s.Quietly("DISMOUNT/NOUNLOAD DUA2:")

	if _, attached := s.Console.Mounts.AttachmentOf("DUA2"); !attached {
		t.Errorf("DUA2's container went with DISMOUNT")
	}
}

// TestMountLogicalName: MOUNT's third parameter is defined beside
// DISK$label, in its table and mode, and goes with DISMOUNT
// (testdata/mnt191's C01 and C02).
func TestMountLogicalName(t *testing.T) {
	t.Parallel()

	s := labelSystem(t)

	s.Quietly("MOUNT/NOLOG/SYSTEM DUA2: SCR191 WORK191")

	got := s.Run("SHOW LOGICAL/FULL WORK191")
	if !strings.Contains(got, `"WORK191" [exec] = "`) || !strings.Contains(got, `DUA2:" [concealed,terminal] (LNM$SYSTEM_TABLE)`) {
		t.Errorf("SHOW LOGICAL/FULL WORK191:\n%s", got)
	}

	s.Quietly("DISMOUNT/NOUNLOAD DUA2:")

	if got := s.Run("SHOW LOGICAL/FULL WORK191"); !strings.Contains(got, "NOTRAN") {
		t.Errorf("WORK191 after DISMOUNT:\n%s", got)
	}

	if got := s.Run("SHOW LOGICAL/FULL DISK$SCR191"); !strings.Contains(got, "NOTRAN") {
		t.Errorf("DISK$SCR191 after DISMOUNT:\n%s", got)
	}
}

// TestMountEmptyDrive: MOUNT of a drive with nothing attached is
// MEDOFL (testdata/mnt191's E01).
func TestMountEmptyDrive(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)

	got := s.Run("MOUNT/NOASSIST DUA3: SCR191")
	if !strings.HasPrefix(got, "%MOUNT-F-MEDOFL, medium is offline") {
		t.Errorf("MOUNT DUA3:\n%s", got)
	}

	if status := s.Run("SHOW SYMBOL $STATUS"); !strings.Contains(status, `"%X107201A4"`) {
		t.Errorf("MOUNT DUA3: %s", status)
	}
}

// TestMountAssistSingleUser: in a single-user system, no one can answer
// the console's own request, so an assisted MOUNT of an empty drive says
// OPRQST and NOOPR, then fails as /NOASSIST does (docs/planning/
// PHASE-191 - containers and devices.md, Question 4).
func TestMountAssistSingleUser(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)

	got := s.Run(`MOUNT DUA3: SCR191 /COMMENT="a comment"`)
	want := "%MOUNT-I-OPRQST, Please mount volume SCR191 in device _GOVAX$DUA3:\na comment\n" +
		"%MOUNT-I-NOOPR, no operator available to service request\n" +
		"%MOUNT-F-MEDOFL, medium is offline"

	if !strings.HasPrefix(got, want) {
		t.Errorf("MOUNT DUA3:\n%s\nwant\n%s", got, want)
	}

	if status := s.Run("SHOW SYMBOL $STATUS"); !strings.Contains(status, `"%X107201A4"`) {
		t.Errorf("MOUNT DUA3: %s", status)
	}

	if got := s.Run("MOUNT/NOMESSAGE DUA3: SCR191"); !strings.HasPrefix(got, "%MOUNT-F-MEDOFL, medium is offline") {
		t.Errorf("MOUNT/NOMESSAGE DUA3:\n%s", got)
	}
}

// TestMountOverrideIdentification: /OVERRIDE=IDENTIFICATION mounts the
// volume whatever the label, given or not, as a private volume; a label
// position holds a logical name's place; /SYSTEM, /GROUP, and /SHARE
// conflict with it (testdata/mnt191's D01 to D07).
func TestMountOverrideIdentification(t *testing.T) {
	t.Parallel()

	s := labelSystem(t)

	for _, line := range []string{
		"MOUNT/NOASSIST/OVERRIDE=IDENTIFICATION DUA2:",
		"MOUNT/NOASSIST/OVERRIDE=ID DUA2: WRONG",
		"MOUNT/NOASSIST/OVERRIDE=IDENTIFICATION/NOSHARE DUA2:",
	} {
		got := s.Run(line)
		if !strings.Contains(got, "%MOUNT-I-MOUNTED, SCR191 mounted on _") {
			t.Errorf("%s:\n%s", line, got)
		}

		if o, _ := s.Console.Mounts.Ownership("DUA2"); o.Kind != rms.MountPrivate {
			t.Errorf("%s: a %v volume, want private", line, o.Kind)
		}

		if got := s.Run("SHOW LOGICAL/FULL DISK$SCR191"); !strings.Contains(got, "(LNM$JOB_") {
			t.Errorf("%s: DISK$SCR191:\n%s", line, got)
		}

		s.Quietly("DISMOUNT/NOUNLOAD DUA2:")
	}

	got := s.Run("MOUNT/NOASSIST/OVERRIDE=IDENTIFICATION DUA2: X WORK191")
	if !strings.Contains(got, "MOUNTED") {
		t.Errorf("MOUNT/OVERRIDE=IDENTIFICATION DUA2: X WORK191:\n%s", got)
	}

	if got := s.Run("SHOW LOGICAL/FULL WORK191"); !strings.Contains(got, `"WORK191" [super] = "`) || !strings.Contains(got, "(LNM$JOB_") {
		t.Errorf("SHOW LOGICAL/FULL WORK191:\n%s", got)
	}

	s.Quietly("DISMOUNT/NOUNLOAD DUA2:")

	for _, kind := range []string{"SYSTEM", "GROUP", "SHARE"} {
		line := "MOUNT/NOASSIST/OVERRIDE=IDENTIFICATION/" + kind + " DUA2:"
		if got := s.Run(line); got != "%MOUNT-F-CONFQUAL, conflicting qualifiers\n" {
			t.Errorf("%s:\n%s", line, got)
		}

		if status := s.Run("SHOW SYMBOL $STATUS"); !strings.Contains(status, `"%X1072802C"`) {
			t.Errorf("%s: %s", line, status)
		}
	}
}

// TestMountOverrideKeywords: /OVERRIDE's other keywords are taken, and
// SYSTEM, who holds VOLPRO, may give the ones that need it.
func TestMountOverrideKeywords(t *testing.T) {
	t.Parallel()

	s := labelSystem(t)

	got := s.Run("MOUNT/NOASSIST/OVERRIDE=(LOCK,SECURITY,LIMITED_SEARCH,NO_FORCED_ERROR) DUA2: SCR191")
	if !strings.Contains(got, "MOUNTED") {
		t.Errorf("MOUNT/OVERRIDE=(LOCK,...):\n%s", got)
	}
}
