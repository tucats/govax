package rms

import (
	"encoding/binary"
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

// damagedProfile is a SECURITY.SYS first block: a header with total
// length total and the items given (each its type, length word, and
// value), its check computed when check is set, so that the damage is
// in what follows the check.
func damagedProfile(total uint32, check bool, items ...[]byte) []byte {
	b := make([]byte, ondisk.BlockSize)
	binary.LittleEndian.PutUint32(b[8:], total)
	binary.LittleEndian.PutUint16(b[12:], uint16(len(items)))

	off := 24
	for _, item := range items {
		off += copy(b[off:], item)
	}

	if check {
		var x uint32

		for i := 4; i+4 <= int(min(total, ondisk.BlockSize)); i += 4 {
			x ^= binary.LittleEndian.Uint32(b[i:])
		}

		binary.LittleEndian.PutUint32(b, x)
	}

	return b
}

// TestVolumeProfileDamaged: a SECURITY.SYS whose first block is damaged
// (the security review, docs/planning/PHASE-194 - SET VOLUME.md) mounts
// as a volume with no profile: no panic and no read past the block; the
// home block's owner and protection decide who controls it; and SET
// SECURITY/CLASS=VOLUME writes a whole new profile. An ACL entry that
// can't be decoded is no ACL, so a damaged block can drop an entry that
// denied: SECURITY.SYS is the system's to write (SECURITY.md).
func TestVolumeProfileDamaged(t *testing.T) {
	t.Parallel()

	item := func(typ, length uint16, value ...byte) []byte {
		b := binary.LittleEndian.AppendUint16(nil, typ)
		b = binary.LittleEndian.AppendUint16(b, length)

		return append(b, value...)
	}

	ones := make([]byte, ondisk.BlockSize)
	for i := range ones {
		ones[i] = 0xFF
	}

	for _, tc := range []struct {
		name       string
		block      []byte
		hasProfile bool
	}{
		{"zeros", make([]byte, ondisk.BlockSize), false},
		{"ones", ones, false},
		{"a bad check", damagedProfile(32, false, item(0x0C, 8, 1, 0, 1, 0)), false},
		{"a total past the block", damagedProfile(600, true), false},
		{"a total inside the header", damagedProfile(12, true), false},
		{"an item shorter than its header", damagedProfile(32, true, item(0x0C, 2, 1, 0, 1, 0)), false},
		{"an item past the total", damagedProfile(32, true, item(0x0C, 200, 1, 0, 1, 0)), false},
		{"an ACE of garbage", damagedProfile(40, true, item(ondisk.ProfileACL, 16, 0xFF, 0xFF, 0xFF, 0xFF, 0, 0, 0, 0, 0, 0, 0, 0)), true},
		{"an ACE of length 0", damagedProfile(40, true, item(ondisk.ProfileACL, 16, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0)), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			path := newTestVolumeFile(t, "DMG")
			mt := NewMountTable()

			if err := mt.Mount("DUA1:", path, true); err != nil {
				t.Fatalf("Mount: %v", err)
			}

			vol, _ := mt.Lookup("DUA1:")

			f, err := vol.OpenFID(ondisk.SecurityFileFid)
			if err != nil {
				t.Fatal(err)
			}

			if err := mt.WriteLogical("DUA1:", f.Extents[0].StartLBN, tc.block); err != nil {
				t.Fatal(err)
			}

			if err := mt.Dismount("DUA1:"); err != nil {
				t.Fatal(err)
			}

			if err := mt.Mount("DUA1:", path, true); err != nil {
				t.Fatalf("Mount after the damage: %v", err)
			}

			if _, has, _ := mt.VolumeSecurity("DUA1:"); has != tc.hasProfile {
				t.Errorf("a profile after the damage: %v, want %v", has, tc.hasProfile)
			}

			home, _ := mt.VolumeHomeBlock("DUA1:")
			owner := security.Credentials{UIC: uicOf(home.VolumeOwner)}
			stranger := security.Credentials{UIC: security.NewUIC(0o300, 7)}

			if ok, err := mt.MayControlVolume(owner, "DUA1:"); err != nil || !ok {
				t.Errorf("the owner's control: %v, %v", ok, err)
			}

			if ok, err := mt.MayControlVolume(stranger, "DUA1:"); err != nil || ok {
				t.Errorf("a stranger's control: %v, %v", ok, err)
			}

			s := NewSession(mt)
			protection := security.Protection(0x0F00)

			if err := s.ChangeVolumeSecurity("DUA1:", VolumeSecurityChange{Protection: &protection}); err != nil {
				t.Fatalf("SET SECURITY/CLASS=VOLUME after the damage: %v", err)
			}

			vol, _ = mt.Lookup("DUA1:")

			p, err := vol.Profile()
			if err != nil {
				t.Fatalf("the profile written: %v", err)
			}

			if got, ok := p.Protection(); !ok || got != uint16(protection) {
				t.Errorf("the profile's protection: %#04x, %v", got, ok)
			}
		})
	}
}
