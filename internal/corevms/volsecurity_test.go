package corevms

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/security"
	"github.com/tucats/govax/internal/vmsdef"
)

// volumeSecurityFixture is alarmFixture's system with a volume, TESTVOL,
// mounted on DUA0 from a fresh container, and env given an RMS session.
func volumeSecurityFixture(t *testing.T) (*Environment, *strings.Builder) {
	t.Helper()

	env, out, _ := alarmFixture(t)
	image := filepath.Join(t.TempDir(), "disk.dsk")

	if err := rms.InitializeContainer(image, 2000, "TESTVOL", 1, "RA81"); err != nil {
		t.Fatalf("InitializeContainer: %v", err)
	}

	if err := env.Mounts.Mount("DUA0", image, true); err != nil {
		t.Fatalf("Mount: %v", err)
	}

	env.UseSession(rms.NewSession(env.Mounts))

	return env, out
}

// TestVolumeObject: $GET_SECURITY's and $SET_SECURITY's VOLUME class
// reach the mounted volume's profile (docs/planning/PHASE-194 - SET
// VOLUME.md, Decision 8): its label is the object's name, an owner and
// protection set are the home block's and SECURITY.SYS's, and an ACL set
// is SECURITY.SYS's. A process without control is refused, and with
// ACCESS alarms for the VOLUME class enabled the refusal raises one.
func TestVolumeObject(t *testing.T) {
	env, out := volumeSecurityFixture(t)

	o, name, st := findVolumeObject(env, "DUA0:")
	if st != ssNormal || name != "TESTVOL" {
		t.Fatalf("findVolumeObject: %q, %#x", name, st)
	}

	if !o.MayChange() {
		t.Fatal("SYSTEM may not change the volume's profile")
	}

	owner, protection := security.UIC(uic(0o200, 0o201)), security.Protection(0xC000)
	if err := o.SetOwnerProtection(owner, protection); err != nil {
		t.Fatalf("SetOwnerProtection: %v", err)
	}

	ace := []byte{0x0C, 0x01, 0x00, 0x00, 0x10, 0x00, 0x00, 0x00, 0x82, 0x00, 0x80, 0x00}
	if err := o.SetACL(ace); err != nil {
		t.Fatalf("SetACL: %v", err)
	}

	got, err := env.Session.VolumeObject("DUA0:")
	if err != nil {
		t.Fatal(err)
	}

	if got.Profile.Owner != owner || got.Profile.Protection != protection || len(got.Profile.ACL) != 1 {
		t.Errorf("the volume's profile: %+v", got.Profile)
	}

	home, err := env.Mounts.VolumeHomeBlock("DUA0")
	if err != nil {
		t.Fatal(err)
	}

	if home.VolumeOwner.Group != 0o200 || home.VolumeOwner.Member != 0o201 || home.Protection != 0xC000 {
		t.Errorf("the home block: owner %v, protection %#x", home.VolumeOwner, home.Protection)
	}

	if string(o.ACL()) != string(ace) {
		t.Errorf("ACL % X, want % X", o.ACL(), ace)
	}

	// An empty ACL takes the entries away.
	if err := o.SetACL(nil); err != nil || len(o.ACL()) != 0 {
		t.Errorf("SetACL(nil): %v, left % X", err, o.ACL())
	}

	// A process in the volume's owner's group but not its owner: the
	// group's RWCD gives no control, which is the system's and the
	// owner's, so it is refused, and alarmed.
	user := stranger(t, env)
	user.Process.UIC = uic(0o200, 0o202)
	user.UseSession(rms.NewSession(env.Mounts))

	enableAlarms(t, env, "VOLUME", true, "ACCESS=FAILURE")
	out.Reset()

	uo, _, _ := findVolumeObject(user, "DUA0:")
	if uo.MayChange() {
		t.Error("a process without control may change the volume's profile")
	}

	found := alarms(out.String())
	if len(found) != 1 {
		t.Fatalf("%d alarms, want 1:\n%s", len(found), out.String())
	}

	wantFields(t, found[0],
		"Event information:        object security profile modification request ($SET_SECURITY)",
		"Object class name:        VOLUME",
		"Object name:              TESTVOL",
		"Object protection:        SYSTEM:RWCD, OWNER:RWCD, GROUP:RWCD, WORLD:RW",
		"Access requested:         CONTROL")

	if st := securityError(&rms.VolumeWriteLockedError{Device: "DUA0"}); st != vmsdef.Symbols["SS$_WRITLCK"] {
		t.Errorf("a write-locked volume's status %#x", st)
	}
}
