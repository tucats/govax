package dclcmd_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/anldisk/damage"
	"github.com/tucats/govax/internal/console/consoletest"
	"github.com/tucats/govax/internal/security"
)

// TestACPQuotaProgram runs the probe's MACRO program, ACPQ164.MAR
// (testdata/dq164, round 2's A.6 question 10), against a volume with a
// quota file: IO$_ACPCONTROL's quota functions and LOCK_VOL and UNLK_VOL
// from a VAX program, each request's IOSB and what came back.
func TestACPQuotaProgram(t *testing.T) {
	t.Parallel()

	source, err := os.ReadFile(consoletest.RepoPath(t, "testdata", "dq164", "acpq164.mar"))
	if err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(t.TempDir(), "sample.dsk")
	if err := damage.BuildSample(path, "SAMPLE"); err != nil {
		t.Fatal(err)
	}

	s := consoletest.NewSystem(t, nil)
	s.Run(fmt.Sprintf(`MOUNT DUA1: "%s"`, path))

	if err := s.Console.Mounts.CreateQuotaFile(security.SystemCredentials(), "DUA1"); err != nil {
		t.Fatal(err)
	}

	s.Quietly("CREATE/DIRECTORY SYS$SYSDEVICE:[TEST]", "SET DEFAULT SYS$SYSDEVICE:[TEST]",
		"DEFINE DQ$DISK DUA1:")
	s.WriteText("[TEST]ACPQ164.MAR", strings.Split(strings.TrimRight(string(source), "\n"), "\n")...)

	for _, command := range []string{"MACRO ACPQ164", "LINK ACPQ164"} {
		if out := s.Run(command); out != "" {
			t.Fatalf("%s:\n%s", command, out)
		}
	}

	got := s.Run("RUN ACPQ164")
	if got != acpQuotaWant {
		t.Errorf("RUN ACPQ164:\n%s", got)
	}
}

// acpQuotaWant is govax's output, checked by hand against the manual's
// rules (the walk's contexts are govax's own form, a slot number plus
// one); round 2 of the probe brings VMS's.
const acpQuotaWant = `ADD [300,11]: 00000001 len 0 wcc 00000000
ADD [300,12]: 00000001 len 0 wcc 00000000
ADD [300,13]: 00000001 len 0 wcc 00000000
ADD [300,11] again: 000003DC len 0 wcc 00000000
ADD [300,14] usage 7: 00000001 len 0 wcc 00000000
EXA [300,14]: 00000001 len 32 wcc 00000000
    flags 00000001 uic 012C000E usage 0 perm 144 over 14
REM [300,14]: 00000001 len 32 wcc 00000000
    flags 00000001 uic 012C000E usage 0 perm 144 over 14
EXA [300,12]: 00000001 len 32 wcc 00000000
    flags 00000001 uic 012C000C usage 0 perm 122 over 12
EXA [300,99]: 000003E4 len 0 wcc 00000000
walk [300,*]
  EXA [300,*]: 00000001 len 32 wcc 00000002
    flags 00000001 uic 012C000B usage 0 perm 111 over 11
  EXA [300,*]: 00000001 len 32 wcc 00000003
    flags 00000001 uic 012C000C usage 0 perm 122 over 12
  EXA [300,*]: 00000001 len 32 wcc 00000004
    flags 00000001 uic 012C000D usage 0 perm 133 over 13
  EXA [300,*]: 000003E4 len 0 wcc 00000004
walk [*,12]
  EXA [*,12]: 00000001 len 32 wcc 00000003
    flags 00000001 uic 012C000C usage 0 perm 122 over 12
  EXA [*,12]: 000003E4 len 0 wcc 00000003
MOD [300,11] MOD_PERM 211: 00000001 len 32 wcc 00000000
    flags 00000001 uic 012C000B usage 0 perm 211 over 11
MOD [300,11] MOD_OVER 21: 00000001 len 32 wcc 00000000
    flags 00000001 uic 012C000B usage 0 perm 211 over 21
MOD [300,11] MOD_USE 5 unlocked: 00000014 len 0 wcc 00000000
LOCK_VOL: 00000001 len 0 wcc 00000000
LOCK_VOL again: 00000001 len 0 wcc 00000000
MOD [300,11] MOD_USE 5 locked: 00000001 len 32 wcc 00000000
    flags 00000001 uic 012C000B usage 5 perm 211 over 21
UNLK_VOL: 00000001 len 0 wcc 00000000
UNLK_VOL again: 00000001 len 0 wcc 00000000
MOD [300,11] no flags: 00000001 len 32 wcc 00000000
    flags 00000001 uic 012C000B usage 5 perm 211 over 21
MOD [300,*] MOD_PERM 300: 00000001 len 32 wcc 00000002
    flags 00000001 uic 012C000B usage 5 perm 300 over 21
MOD [300,*] again: 00000001 len 32 wcc 00000003
    flags 00000001 uic 012C000C usage 0 perm 300 over 12
REM [300,13]: 00000001 len 32 wcc 00000000
    flags 00000001 uic 012C000D usage 0 perm 133 over 13
REM [300,13] again: 000003E4 len 0 wcc 00000000
DSA: 00000001 len 0 wcc 00000000
EXA [300,11] disabled: 000003D4 len 0 wcc 00000000
DSA again: 000003D4 len 0 wcc 00000000
ENA: 00000001 len 0 wcc 00000000
ENA again: 000003CC len 0 wcc 00000000
EXA [300,11] enabled: 00000001 len 32 wcc 00000000
    flags 00000001 uic 012C000B usage 5 perm 300 over 21
REM [300,11]: 00000001 len 32 wcc 00000000
    flags 00000001 uic 012C000B usage 5 perm 300 over 21
REM [300,12]: 00000001 len 32 wcc 00000000
    flags 00000001 uic 012C000C usage 0 perm 300 over 12
`
