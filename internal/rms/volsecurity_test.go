package rms

import (
	"errors"
	"testing"

	"github.com/tucats/govax/internal/security"
	"github.com/tucats/ods2/ondisk"
)

// TestChangeVolumeSecurity: a change names only what it changes, so an
// ACL alone leaves the home block's owner and protection, and an owner
// alone the ACL; a damaged ACL and a /NOWRITE volume change nothing.
func TestChangeVolumeSecurity(t *testing.T) {
	t.Parallel()

	mt := NewMountTable()
	if err := mt.Mount("DUA0:", newTestVolumeFile(t, "VSEC"), true); err != nil {
		t.Fatalf("Mount: %v", err)
	}

	s := NewSession(mt)
	ace := []byte{0x0C, 0x01, 0x00, 0x00, 0x10, 0x00, 0x00, 0x00, 0x82, 0x00, 0x80, 0x00}

	if err := s.ChangeVolumeSecurity("DUA0:", VolumeSecurityChange{ACL: ace}); err != nil {
		t.Fatalf("an ACL: %v", err)
	}

	owner := security.UIC(0o200<<16 | 0o201)
	if err := s.ChangeVolumeSecurity("DUA0:", VolumeSecurityChange{Owner: &owner}); err != nil {
		t.Fatalf("an owner: %v", err)
	}

	o, err := s.VolumeObject("DUA0:")
	if err != nil {
		t.Fatal(err)
	}

	if o.Label != "VSEC" || o.Profile.Owner != owner || o.Profile.Protection != 0 || len(o.Profile.ACL) != 1 {
		t.Errorf("the volume's profile: %+v", o)
	}

	home, _ := mt.VolumeHomeBlock("DUA0")
	if home.VolumeOwner != (ondisk.Uic{Group: 0o200, Member: 0o201}) || home.Protection != 0 {
		t.Errorf("the home block: owner %v, protection %#x", home.VolumeOwner, home.Protection)
	}

	// An entry longer than the list is refused before anything is
	// written.
	bad := []byte{0x20, 0x01, 0x00, 0x00}
	if err := s.ChangeVolumeSecurity("DUA0:", VolumeSecurityChange{Owner: new(security.UIC), ACL: bad}); err == nil {
		t.Error("a damaged ACL was taken")
	}

	if o, _ := s.VolumeObject("DUA0:"); o.Profile.Owner != owner || len(o.Profile.ACL) != 1 {
		t.Errorf("a refused change changed the profile: %+v", o.Profile)
	}

	if err := mt.Mount("DUA1:", newTestVolumeFile(t, "RO"), false); err != nil {
		t.Fatalf("Mount: %v", err)
	}

	var locked *VolumeWriteLockedError
	if err := s.ChangeVolumeSecurity("DUA1:", VolumeSecurityChange{ACL: ace}); !errors.As(err, &locked) {
		t.Errorf("a /NOWRITE volume: %v", err)
	}

	var notMounted *NotMountedError
	if _, err := s.VolumeObject("DUA2:"); !errors.As(err, &notMounted) {
		t.Errorf("nothing mounted: %v", err)
	}
}
