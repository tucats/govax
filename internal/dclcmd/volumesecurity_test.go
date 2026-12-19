package dclcmd_test

import (
	"strings"
	"testing"

	"github.com/tucats/ods2/ondisk"
)

// TestVolumeSecurity: SET SECURITY/CLASS=VOLUME changes a volume's
// owner, protection, and ACL, written to its home block and to
// SECURITY.SYS, and SHOW SECURITY shows them, as VMS 7.1 did
// (testdata/vol194's G01; docs/planning/PHASE-194 - SET VOLUME.md,
// Decision 8). The ACL survives a dismount; /ACL/DELETE takes it away.
func TestVolumeSecurity(t *testing.T) {
	t.Parallel()

	s := labelSystem(t)
	s.Run("MOUNT/SYSTEM DUA2: SCR191")

	show := func() string {
		t.Helper()

		return s.Run("SHOW SECURITY/CLASS=VOLUME DUA2:")
	}

	// Success is silent.
	if got := s.Run("SET SECURITY/CLASS=VOLUME/PROTECTION=(W:RW) DUA2:"); got != "" {
		t.Errorf("/PROTECTION said %q", got)
	}

	if got := s.Run("SHOW SYMBOL $STATUS"); !strings.Contains(got, `"%X00000001"`) {
		t.Errorf("$STATUS after SET SECURITY: %s", got)
	}

	s.Quietly("SET SECURITY/CLASS=VOLUME/OWNER=[200,201] DUA2:",
		"SET SECURITY/CLASS=VOLUME/ACL=(IDENTIFIER=[200,202],ACCESS=CONTROL) DUA2:")

	want := "\nSCR191 object of class VOLUME\n" +
		"     Owner: [200,201]\n" +
		"     Protection: (System: RWCD, Owner: RWCD, Group: RWCD, World: RW)\n" +
		"     Access Control List:\n" +
		"          (IDENTIFIER=[200,202],ACCESS=CONTROL)\n"
	if got := show(); got != want {
		t.Errorf("SHOW SECURITY:\n%q\nwant\n%q", got, want)
	}

	// The home block has the owner and protection; SECURITY.SYS has
	// them and the ACE, before the label (G01's dump).
	home, err := s.Console.Mounts.VolumeHomeBlock("DUA2")
	if err != nil {
		t.Fatal(err)
	}

	if home.VolumeOwner != (ondisk.Uic{Group: 0o200, Member: 0o201}) || home.Protection != 0xC000 {
		t.Errorf("home block: owner %v, protection %#x", home.VolumeOwner, home.Protection)
	}

	p, ok, err := s.Console.Mounts.VolumeSecurity("DUA2")
	if err != nil || !ok {
		t.Fatalf("VolumeSecurity: %v, %v", ok, err)
	}

	if owner, _ := p.Owner(); owner != (ondisk.Uic{Group: 0o200, Member: 0o201}) {
		t.Errorf("profile's owner %v", owner)
	}

	wantACE := []byte{0x0C, 0x01, 0x00, 0x00, 0x10, 0x00, 0x00, 0x00, 0x82, 0x00, 0x80, 0x00}
	if acl := p.ACL(); string(acl) != string(wantACE) {
		t.Errorf("profile's ACL % X, want % X", acl, wantACE)
	}

	last := p.Items[len(p.Items)-1].Type
	if last != ondisk.ProfileLabel {
		t.Errorf("the profile's last item is %#x, not the label", last)
	}

	// The ACL is the volume's: it is there at the next mount.
	s.Run("DISMOUNT/NOUNLOAD DUA2:")
	s.Run("MOUNT/SYSTEM DUA2: SCR191")

	if got := show(); got != want {
		t.Errorf("SHOW SECURITY after a new mount:\n%q\nwant\n%q", got, want)
	}

	s.Quietly("SET SECURITY/CLASS=VOLUME/ACL/DELETE DUA2:")

	if got := show(); !strings.Contains(got, "Access Control List: <empty>") {
		t.Errorf("after /ACL/DELETE:\n%s", got)
	}

	// /LOG names the volume by its label; a SET VOLUME/LABEL shows at
	// once (H01).
	s.Quietly("SET VOLUME/LABEL=NEWLBL DUA2:")

	if got := s.Run("SET SECURITY/CLASS=VOLUME/PROTECTION=(G:R)/LOG DUA2:"); got != "%SET-I-MODIFIED, NEWLBL modified\n" {
		t.Errorf("/LOG: %q", got)
	}

	if got := show(); !strings.HasPrefix(got, "\nNEWLBL object of class VOLUME\n") {
		t.Errorf("SHOW SECURITY after SET VOLUME/LABEL:\n%s", got)
	}

	// E is a file's letter, not a volume's.
	if got := s.Run("SET SECURITY/CLASS=VOLUME/PROTECTION=(W:E) DUA2:"); !strings.Contains(got, "-F-") && !strings.Contains(got, "-E-") {
		t.Errorf("W:E taken: %q", got)
	}

	if got := s.Run("SET SECURITY/CLASS=VOLUME/PROTECTION=(W:R) DUA3:"); !strings.Contains(got, "NOSUCHDEV") {
		t.Errorf("DUA3, nothing mounted: %q", got)
	}
}

// TestVolumeSecurityMountOverride: a mount's own /PROTECTION is checked
// while it lasts and never written to the volume: an ACL changed meanwhile
// leaves the volume's protection as it was (Decision 3).
func TestVolumeSecurityMountOverride(t *testing.T) {
	t.Parallel()

	s := labelSystem(t)
	s.Run("MOUNT/SYSTEM/PROTECTION=(W:R) DUA2: SCR191")
	s.Quietly("SET SECURITY/CLASS=VOLUME/ACL=(IDENTIFIER=[200,202],ACCESS=READ) DUA2:")

	home, err := s.Console.Mounts.VolumeHomeBlock("DUA2")
	if err != nil {
		t.Fatal(err)
	}

	if home.Protection != 0 {
		t.Errorf("the volume's protection became %#x", home.Protection)
	}

	s.Run("DISMOUNT/NOUNLOAD DUA2:")
	s.Run("MOUNT/SYSTEM DUA2: SCR191")

	got := s.Run("SHOW SECURITY/CLASS=VOLUME DUA2:")
	if !strings.Contains(got, "World: RWCD)") || !strings.Contains(got, "(IDENTIFIER=[200,202],ACCESS=READ)") {
		t.Errorf("at the next mount:\n%s", got)
	}
}
