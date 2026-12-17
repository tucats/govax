package dclcmd_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/anldisk/damage"
)

// dviItems are the items testdata/mnt191's DVI191.COM shows of a drive.
var dviItems = []string{"EXISTS", "AVL", "MNT", "ALL", "SWL", "DEVSTS", "STS", "DEVCHAR", "VOLNAM", "MAXBLOCK",
	"MEDIA_NAME", "DEVTYPE", "DEVCLASS"}

// dvi is F$GETDVI's answer for each of dviItems of device, as DVI191.COM
// writes it: an integer in hex, "?" for a refusal.
func dvi(t *testing.T, s interface{ Run(string) string }, device string) []string {
	t.Helper()

	var got []string

	for _, item := range dviItems {
		out := s.Run(fmt.Sprintf(`WRITE SYS$OUTPUT F$GETDVI("%s","%s")`, device, item))
		out = strings.TrimRight(out, "\n")

		switch {
		case strings.HasPrefix(out, "%"):
			out = "?"
		case !strings.Contains(out, "\n") && isNumber(out):
			var n int64

			_, _ = fmt.Sscan(out, &n)
			out = fmt.Sprintf("%%X%08X", uint32(n))
		}

		got = append(got, item+" = "+out)
	}

	return got
}

// isNumber reports whether text is a decimal integer, as WRITE shows an
// integer.
func isNumber(text string) bool {
	if strings.HasPrefix(text, "-") {
		text = text[1:]
	}

	if text == "" {
		return false
	}

	for _, r := range text {
		if r < '0' || r > '9' {
			return false
		}
	}

	return true
}

// TestEmptyDrive: a loaded drive and an empty one look alike until a
// volume is mounted, as VMS 7.1's did (testdata/mnt191's A01, A02, and
// B01): on line, no volume, DEV$M_RCT and the size from the first
// mount (Z01); and
// a drive the system hasn't is NOSUCHDEV. A MOUNT of an empty drive is
// MEDOFL, and of a drive the system hasn't, which VMS 7.1 called
// NOSUCHDEV, MEDOFL too (Decision 11, a deviation: an operator-assisted
// mount must reach a drive nothing was ever attached to).
func TestEmptyDrive(t *testing.T) {
	t.Parallel()

	s := labelSystem(t)

	// DUA3 is a drive whose container was taken out.
	other := filepath.Join(t.TempDir(), "other.dsk")
	if err := damage.BuildSample(other, "OTHER"); err != nil {
		t.Fatal(err)
	}

	s.Quietly(`MOUNT/NOLOG/CONTAINER="`+other+`" DUA3:`, "DISMOUNT DUA3:")

	// DEV$M_RCT comes with a drive's first mount and stays (VMS 7.1's
	// vol148, D02): DUA3 has had a volume mounted, DUA2 not.
	// So does its size (Z01).
	unmounted := func(devChar, maxBlock string) []string {
		return []string{"EXISTS = TRUE", "AVL = TRUE", "MNT = FALSE", "ALL = FALSE", "SWL = FALSE",
			"DEVSTS = %X00000004", "STS = %X00000010", "DEVCHAR = " + devChar, "VOLNAM = ", "MAXBLOCK = " + maxBlock,
			"MEDIA_NAME = RX33", "DEVTYPE = %X00000024", "DEVCLASS = %X00000001"}
	}

	for _, c := range []struct {
		device string
		want   []string
	}{
		{"DUA2", unmounted("%X1C454008", "%X00000000")},
		{"DUA3", unmounted("%X1C454108", "%X00000960")},
	} {
		if got := dvi(t, s, c.device); strings.Join(got, "\n") != strings.Join(c.want, "\n") {
			t.Errorf("F$GETDVI of %s:\n%s\nwant\n%s", c.device, strings.Join(got, "\n"), strings.Join(c.want, "\n"))
		}

		got := s.Run("SHOW DEVICE " + c.device + ":")
		if !strings.Contains(got, c.device+":                   Online               0\n") {
			t.Errorf("SHOW DEVICE %s:\n%s", c.device, got)
		}
	}

	for _, line := range dvi(t, s, "DUA9") {
		if line != "EXISTS = FALSE" && !strings.HasSuffix(line, " = ?") {
			t.Errorf("F$GETDVI of DUA9: %s", line)
		}
	}

	if got := s.Run("SHOW DEVICE DUA9:"); got != "%SYSTEM-W-NOSUCHDEV, no such device available\n" {
		t.Errorf("SHOW DEVICE DUA9:\n%s", got)
	}

	for _, device := range []string{"DUA3", "DUA9"} {
		if got := s.Run("MOUNT/NOASSIST " + device + ": SCR191"); got != "%MOUNT-F-MEDOFL, medium is offline\n" {
			t.Errorf("MOUNT/NOASSIST %s:\n%s", device, got)
		}
	}

	// Mounted (privately, as B01's was), the drive has its volume (B01's
	// an RD53, these RX33s).
	s.Quietly("MOUNT/NOLOG/NOSHARE DUA2: SCR191")

	want := []string{"EXISTS = TRUE", "AVL = TRUE", "MNT = TRUE", "ALL = TRUE", "SWL = FALSE",
		"DEVSTS = %X00000004", "STS = %X00021C10", "DEVCHAR = %X1CCD4108", "VOLNAM = SCR191", "MAXBLOCK = %X00000960",
		"MEDIA_NAME = RX33", "DEVTYPE = %X00000024", "DEVCLASS = %X00000001"}

	if got := dvi(t, s, "DUA2"); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("F$GETDVI of the mounted DUA2:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
