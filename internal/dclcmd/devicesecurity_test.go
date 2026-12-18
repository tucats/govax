package dclcmd_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/anldisk/damage"
)

// TestDeviceSecurity: SHOW SECURITY/CLASS=DEVICE shows a drive's owner,
// protection, and ACL as VMS 7.1 showed DUA2's (testdata/mnt191's O02),
// VMS's default for a disk until SET SECURITY/CLASS=DEVICE changes it;
// the protection's letters are a device's, RWPL, and SHOW DEVICE/FULL's
// Owner UIC and Dev Prot follow the profile. /DEFAULT puts VMS's back. A
// drive nothing has made yet has a profile too, and asking for it
// doesn't make the drive: a container attached afterwards still chooses
// its type. A drive the system hasn't is NOSUCHDEV.
func TestDeviceSecurity(t *testing.T) {
	t.Parallel()

	s := labelSystem(t)

	show := func(device string) string {
		t.Helper()

		return s.Run("SHOW SECURITY/CLASS=DEVICE " + device)
	}

	want := "\n_GOVAX$DUA2: object of class DEVICE\n" +
		"     Owner: [SYSTEM]\n" +
		"     Protection: (System: RWPL, Owner: RWPL, Group: R, World)\n" +
		"     Access Control List: <empty>\n"
	if got := show("DUA2:"); got != want {
		t.Errorf("SHOW SECURITY of DUA2:\n%q\nwant\n%q", got, want)
	}

	s.Quietly("SET SECURITY/CLASS=DEVICE/PROTECTION=(W:RWPL) DUA2:")

	if got := show("DUA2:"); !strings.Contains(got, "Protection: (System: RWPL, Owner: RWPL, Group: R, World: RWPL)\n") {
		t.Errorf("after W:RWPL:\n%s", got)
	}

	s.Quietly("SET SECURITY/CLASS=DEVICE/OWNER=[200,201] DUA2:",
		"SET SECURITY/CLASS=DEVICE/ACL=(IDENTIFIER=[200,202],ACCESS=READ+PHYSICAL) DUA2:")

	got := show("DUA2:")
	for _, line := range []string{
		"     Owner: [200,201]\n",
		"     Access Control List:\n          (IDENTIFIER=[200,202],ACCESS=READ+PHYSICAL)\n",
	} {
		if !strings.Contains(got, line) {
			t.Errorf("after /OWNER and /ACL, no %q:\n%s", line, got)
		}
	}

	full := s.Run("SHOW DEVICE/FULL DUA2:")
	for _, field := range []string{"[200,201]", "S:RWPL,O:RWPL,G:R,W:RWPL"} {
		if !strings.Contains(full, field) {
			t.Errorf("SHOW DEVICE/FULL: no %q:\n%s", field, full)
		}
	}

	// /LOG names the device as SET SECURITY's MODIFIED does.
	if got := s.Run("SET SECURITY/CLASS=DEVICE/DEFAULT/LOG DUA2:"); !strings.Contains(got, "%SET-I-MODIFIED, _GOVAX$DUA2: modified") {
		t.Errorf("/DEFAULT/LOG: %q", got)
	}

	if got := show("DUA2:"); got != want {
		t.Errorf("after /DEFAULT:\n%q\nwant\n%q", got, want)
	}

	// E is a file's letter, not a device's.
	if got := s.Run("SET SECURITY/CLASS=DEVICE/PROTECTION=(W:E) DUA2:"); !strings.Contains(got, "-F-") && !strings.Contains(got, "-E-") {
		t.Errorf("W:E taken: %q", got)
	}

	if got := show("DUA9:"); !strings.Contains(got, "%SYSTEM-W-NOSUCHDEV") {
		t.Errorf("DUA9: %q", got)
	}

	// DUA5 is one of the drives a controller has from the start.
	if got := show("DUA5:"); !strings.Contains(got, "_GOVAX$DUA5: object of class DEVICE") {
		t.Errorf("DUA5: %q", got)
	}

	other := filepath.Join(t.TempDir(), "other.dsk")
	if err := damage.BuildSample(other, "OTHER"); err != nil {
		t.Fatal(err)
	}

	s.Quietly(`MOUNT/NOLOG/CONTAINER="` + other + `" DUA5:`)

	// A drive with a volume mounted on it shows the volume's profile
	// after its own, as VMS 7.1's did (testdata/dev192's A02, D01).
	if got := show("DUA5:"); !strings.Contains(got, "_GOVAX$DUA5: object of class DEVICE\n") ||
		!strings.Contains(got, "\nOTHER object of class VOLUME\n") ||
		!strings.Contains(got, "     Protection: (System: RWCD,") ||
		strings.Index(got, "class VOLUME") < strings.Index(got, "class DEVICE") {
		t.Errorf("DUA5: mounted: %q", got)
	}

	s.Quietly("DISMOUNT DUA5:")

	if got := show("DUA5:"); strings.Contains(got, "class VOLUME") {
		t.Errorf("DUA5: dismounted still shows a volume: %q", got)
	}

	if got := dvi(t, s, "DUA5"); !strings.Contains(strings.Join(got, "\n"), "MEDIA_NAME = RX33") {
		t.Errorf("DUA5's type after a profile was asked for:\n%s", strings.Join(got, "\n"))
	}
}
