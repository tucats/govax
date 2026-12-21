package dclcmd_test

import (
	"strings"
	"testing"

	"github.com/tucats/govax/internal/console/consoletest"
)

// initializedReel puts a blank reel in drive and initializes it with
// label and INITIALIZE's qualifiers, failing the test if INITIALIZE says
// anything. It returns the reel's path.
func initializedReel(t *testing.T, s *consoletest.System, drive, label, qualifiers string) string {
	t.Helper()

	path := loadReel(t, s, drive, false)

	if got := s.Run("INITIALIZE" + qualifiers + " " + drive + ": " + label); got != "" {
		t.Fatalf("INITIALIZE%s %s: %s\n%s", qualifiers, drive, label, got)
	}

	return path
}

// TestTapeMountLabeledVolume: MOUNT of a labeled tape by its label, as
// VMS 7.1's in testdata/tp197's I02: MOUNTED, the drive's record
// (mounted, allocated, directory-structured, its buffer size 2048, the
// volume's protection all access, VOLNAM the label, TAPE$label, the
// first volume, 13 operations), SHOW DEVICE brief and /FULL; DISMOUNT
// /NOUNLOAD leaves it directory-structured; a wrong label is
// INCVOLLABEL, and /OVERRIDE=IDENTIFICATION takes the volume with none
// (docs/planning/PHASE-199 - ANSI tape volumes.md, subtask 3).
func TestTapeMountLabeledVolume(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	initializedReel(t, s, "MUA0", "FIRST1", "")

	if got := s.Run("MOUNT/NOASSIST MUA0: FIRST1"); got != "%MOUNT-I-MOUNTED, FIRST1 mounted on _GOVAX$MUA0:\n" {
		t.Errorf("MOUNT/NOASSIST MUA0: FIRST1\n%s", got)
	}

	for _, c := range []struct{ item, want string }{
		{"DEVCHAR", "%X0CCC4038"},
		{"DEVBUFSIZ", "%X00000800"},
		{"STS", "%X00001C10"},
		{"MNT", "TRUE"},
		{"FOR", "FALSE"},
		{"DIR", "TRUE"},
		{"ALL", "TRUE"},
		{"OPCNT", "%X0000001F"}, // INITIALIZE's 18 and the mount's 13
		{"REFCNT", "%X00000002"},
		{"TRANSCNT", "%X00000001"},
		{"MOUNTCNT", "%X00000001"},
		{"VPROT", "SYSTEM=RWED, OWNER=RWED, GROUP=RWED, WORLD=RWED"},
		{"RECSIZ", "%X00000000"},
		{"VOLNAM", "FIRST1"},
		{"LOGVOLNAM", "TAPE$FIRST1"},
		{"VOLNUMBER", "%X00000001"},
		{"VOLCOUNT", "%X00000000"},
	} {
		if got := tapeDVI(s, "MUA0:", c.item); got != c.want {
			t.Errorf("mounted: F$GETDVI(MUA0:, %s) = %q, want %q", c.item, got, c.want)
		}
	}

	full := s.Run("SHOW DEVICE/FULL MUA0:")
	for _, want := range []string{
		"Magtape GOVAX$MUA0:, device type TU81, is online, allocated, deallocate on\n" +
			"    dismount, mounted, file-oriented device, available to cluster, error logging\n" +
			"    is enabled.\n",
		"    Owner process ID        ",
		"    Dev Prot    S:RWPL,O:RWPL,G:RWPL,W:RWPL\n",
		"    Reference count                2    Default buffer size                2048\n\n" +
			"    Volume label            \"FIRST1\"    Relative volume no.                   1\n" +
			"    Record size                    0    Transaction count                     1\n" +
			"    Mount status             Process    Mount count                           1\n" +
			"    ACP process name      \"MUA0AACP\"\n",
		"  Volume status:  beginning-of-tape, subject to mount verification, odd parity.\n",
	} {
		if !strings.Contains(full, want) {
			t.Errorf("SHOW DEVICE/FULL MUA0: lacks\n%s\nin\n%s", want, full)
		}
	}

	if got := s.Run("SHOW LOGICAL TAPE$FIRST1"); !strings.Contains(got, `"TAPE$FIRST1" = "GOVAX$MUA0:" (LNM$JOB_`) {
		t.Errorf("SHOW LOGICAL TAPE$FIRST1:\n%s", got)
	}

	if got := s.Run("DISMOUNT/NOUNLOAD MUA0:"); got != "" {
		t.Errorf("DISMOUNT/NOUNLOAD MUA0:\n%s", got)
	}

	for _, c := range []struct{ item, want string }{
		{"DEVCHAR", "%X0C444038"},
		{"DEVBUFSIZ", "%X00000800"},
		{"VOLNAM", ""},
		{"LOGVOLNAM", ""},
	} {
		if got := tapeDVI(s, "MUA0:", c.item); got != c.want {
			t.Errorf("dismounted: F$GETDVI(MUA0:, %s) = %q, want %q", c.item, got, c.want)
		}
	}

	if got := s.Run("MOUNT/NOASSIST MUA0: WRONG1"); got != "%MOUNT-F-INCVOLLABEL, incorrect volume label\n" {
		t.Errorf("MOUNT/NOASSIST MUA0: WRONG1\n%s", got)
	}

	if got := s.Run("MOUNT/NOASSIST/OVERRIDE=IDENTIFICATION MUA0:"); got != "%MOUNT-I-MOUNTED, FIRST1 mounted on _GOVAX$MUA0:\n" {
		t.Errorf("MOUNT/NOASSIST/OVERRIDE=IDENTIFICATION MUA0:\n%s", got)
	}

	want := "GOVAX$MUA0:             Mounted alloc        0     FIRST1            0     1   1\n"
	if got := s.Run("SHOW DEVICE MUA0:"); !strings.HasSuffix(got, want) {
		t.Errorf("SHOW DEVICE MUA0:\n%s\nwant it to end\n%s", got, want)
	}

	if got := s.Run("DISMOUNT MUA0:"); got != "" {
		t.Errorf("DISMOUNT MUA0:\n%s", got)
	}

	if _, loaded := s.Console.RTL.Mounts.Tape("MUA0"); loaded {
		t.Error("the reel is in the drive after DISMOUNT, which unloads it")
	}
}

// TestTapeMountLabeledQualifiers: a labeled tape's MOUNT qualifiers.
// /BLOCKSIZE sets the drive's buffer size, and is ILLANSIBS under 18
// and SZTOOBIG over 65,534; /RECORDSIZE over the block size is
// BADPARAM; /NOWRITE mounts it write-locked; a third parameter names
// it; /SYSTEM is ILLOPT; and a reel written by INITIALIZE/LABEL=
// VOLUME_ACCESSIBILITY needs /OVERRIDE=ACCESSIBILITY (FILACCERR).
func TestTapeMountLabeledQualifiers(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	initializedReel(t, s, "MUA0", "VOL001", "")

	for _, c := range []struct{ line, want string }{
		{"MOUNT/NOASSIST/BLOCKSIZE=10 MUA0: VOL001", "%MOUNT-F-ILLANSIBS, ANSI magnetic tape block size must be at least 18 characters\n"},
		{"MOUNT/NOASSIST/BLOCKSIZE=70000 MUA0: VOL001", "%MOUNT-F-SZTOOBIG, record size or block size greater than 65534\n"},
		{"MOUNT/NOASSIST/RECORDSIZE=4000 MUA0: VOL001", "%MOUNT-F-BADPARAM, bad parameter value\n"},
		{"MOUNT/NOASSIST/SYSTEM MUA0: VOL001", "%MOUNT-F-ILLOPT, qualifier(s) not appropriate to this device\n"},
	} {
		if got := s.Run(c.line); got != c.want {
			t.Errorf("%s\n%s\nwant\n%s", c.line, got, c.want)
		}
	}

	if got := tapeDVI(s, "MUA0:", "MNT"); got != "FALSE" {
		t.Fatal("a refused MOUNT mounted the tape")
	}

	// /NOWRITE asked for it, so no WRITELOCK.
	if got := s.Run("MOUNT/NOASSIST/NOWRITE/BLOCKSIZE=8192/RECORDSIZE=80 MUA0: vol001 MYTAPE"); got != "%MOUNT-I-MOUNTED, VOL001 mounted on _GOVAX$MUA0:\n" {
		t.Errorf("MOUNT/NOWRITE/BLOCKSIZE=8192:\n%s", got)
	}

	for _, c := range []struct{ item, want string }{
		{"DEVBUFSIZ", "%X00002000"},
		{"RECSIZ", "%X00000050"},
		{"SWL", "TRUE"},
		{"LOGVOLNAM", "MYTAPE"},
	} {
		if got := tapeDVI(s, "MUA0:", c.item); got != c.want {
			t.Errorf("F$GETDVI(MUA0:, %s) = %q, want %q", c.item, got, c.want)
		}
	}

	if got := s.Run("SHOW DEVICE MUA0:"); !strings.Contains(got, "\n                        wrtlck          \n") {
		t.Errorf("SHOW DEVICE MUA0: of a write-locked mount:\n%s", got)
	}

	if got := s.Run("DISMOUNT MUA0:"); got != "" {
		t.Errorf("DISMOUNT MUA0:\n%s", got)
	}

	initializedReel(t, s, "MUA1", "LOCKED", "/LABEL=VOLUME_ACCESSIBILITY:\"X\"")

	if got := s.Run("MOUNT/NOASSIST MUA1: LOCKED"); got != "%MOUNT-F-FILACCERR, magnetic tape file access is nonblank\n" {
		t.Errorf("MOUNT of a volume with an accessibility character:\n%s", got)
	}

	if got := s.Run("MOUNT/NOASSIST/OVERRIDE=ACCESSIBILITY MUA1: LOCKED"); got != "%MOUNT-I-MOUNTED, LOCKED mounted on _GOVAX$MUA1:\n" {
		t.Errorf("MOUNT/OVERRIDE=ACCESSIBILITY:\n%s", got)
	}
}

// TestTapeMountLabeledProtection: a volume INITIALIZE gave a protection
// (VOL2) has it while mounted, as the drive's VPROT, execute and delete
// granted to all, its owner the drive's owner UIC; a mount /PROTECTION
// and /OWNER_UIC give others, the protection as given.
func TestTapeMountLabeledProtection(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	initializedReel(t, s, "MUA0", "PROT1", "/PROTECTION=(S,O,G:R,W)")

	if got := s.Run("MOUNT/NOASSIST MUA0: PROT1"); got != "%MOUNT-I-MOUNTED, PROT1 mounted on _GOVAX$MUA0:\n" {
		t.Errorf("MOUNT of a protected volume:\n%s", got)
	}

	if got := tapeDVI(s, "MUA0:", "VPROT"); got != "SYSTEM=RWED, OWNER=RWED, GROUP=RED, WORLD=ED" {
		t.Errorf("VPROT of a protected volume = %q", got)
	}

	s.Run("DISMOUNT/NOUNLOAD MUA0:")

	if got := s.Run("MOUNT/NOASSIST/PROTECTION=(S:RW,O:RW,G:RW,W:RW)/OWNER_UIC=[300,300] MUA0: PROT1"); !strings.Contains(got, "MOUNTED") {
		t.Errorf("MOUNT/PROTECTION:\n%s", got)
	}

	if got := tapeDVI(s, "MUA0:", "VPROT"); got != "SYSTEM=RW, OWNER=RW, GROUP=RW, WORLD=RW" {
		t.Errorf("VPROT with MOUNT/PROTECTION = %q", got)
	}

	if got := tapeDVI(s, "MUA0:", "OWNUIC"); got != "[300,300]" {
		t.Errorf("OWNUIC with MOUNT/OWNER_UIC = %q", got)
	}
}

// TestTapeMountVolumeSet: MOUNT of a tape volume set (docs/planning/
// PHASE-200 - RMS and DCL on tape.md, subtask 9b), as testdata/rms200b's
// jobs mount theirs: the labels a list, the reel loaded checked against
// the first alone, which names the mount; a first label that isn't the
// reel's is INCVOLLABEL; /INITIALIZE=CONTINUATION is taken; a disk drive
// refuses two labels.
func TestTapeMountVolumeSet(t *testing.T) {
	t.Parallel()

	s := consoletest.NewSystem(t, nil)
	initializedReel(t, s, "MUA1", "RMS201", "")

	if got := s.Run("MOUNT/NOASSIST MUA1: RMS202,RMS201"); !strings.Contains(got, "%MOUNT-F-INCVOLLABEL, incorrect volume label") {
		t.Errorf("MOUNT MUA1: RMS202,RMS201 (the wrong first)\n%s", got)
	}

	if got := s.Run("MOUNT/NOASSIST MUA1: RMS201,RMS202"); got != "%MOUNT-I-MOUNTED, RMS201 mounted on _GOVAX$MUA1:\n" {
		t.Errorf("MOUNT MUA1: RMS201,RMS202\n%s", got)
	}

	for _, c := range []struct{ item, want string }{
		{"VOLNAM", "RMS201"},
		{"LOGVOLNAM", "TAPE$RMS201"},
		{"VOLNUMBER", "%X00000001"},
	} {
		if got := tapeDVI(s, "MUA1:", c.item); got != c.want {
			t.Errorf("F$GETDVI(MUA1:, %s) = %q, want %q", c.item, got, c.want)
		}
	}

	s.Run("DISMOUNT/NOUNLOAD MUA1:")

	if got := s.Run("MOUNT/NOASSIST/INITIALIZE=CONTINUATION MUA1: RMS201"); got != "%MOUNT-I-MOUNTED, RMS201 mounted on _GOVAX$MUA1:\n" {
		t.Errorf("MOUNT/INITIALIZE=CONTINUATION MUA1: RMS201\n%s", got)
	}

	s.Run("DISMOUNT/NOUNLOAD MUA1:")

	if got := s.Run("MOUNT/NOASSIST DUA2: A,B"); !strings.Contains(got, "NOTVOLSET") {
		t.Errorf("MOUNT DUA2: A,B\n%s", got)
	}
}
