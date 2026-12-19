package rms

import (
	"strings"

	"github.com/tucats/govax/internal/security"
	"github.com/tucats/ods2/ondisk"
)

// A mounted volume as a security object: what SHOW SECURITY/CLASS=VOLUME
// shows and SET SECURITY/CLASS=VOLUME changes, and $GET_SECURITY's and
// $SET_SECURITY's VOLUME class (docs/planning/PHASE-194 - SET VOLUME.md,
// Decision 8). A volume's profile is kept in two places, and both are
// read and written: the home block's owner and protection, which the
// file system checks, and SECURITY.SYS's profile, which holds them again
// with the volume's ACL (testdata/vol194's G01: VMS 7.1 wrote VOLOWNER
// and PROTECT in the home block and the owner, protection, and ACL items
// in SECURITY.SYS).

// VolumeObject is a mounted volume's security profile.
type VolumeObject struct {
	// Device is the device the volume is mounted on, DUA2.
	Device string

	// Label is the volume's label as it is now, a label SET VOLUME gave
	// it included (testdata/vol194's H01: SHOW SECURITY named the new
	// one), without its trailing blanks.
	Label string

	// Profile is the owner and protection the mount checks access with
	// (the mount's /OWNER_UIC and /PROTECTION included) and the ACL from
	// SECURITY.SYS, named by Label.
	Profile security.Profile
}

// VolumeObject is the security profile of the volume on spec's device
// (a device name or a logical name for one). A device with nothing
// mounted, or one the process may not reach, is a *NotMountedError.
func (s *Session) VolumeObject(spec string) (VolumeObject, error) {
	device, entry, err := s.volumeEntry(spec)
	if err != nil {
		return VolumeObject{}, err
	}

	label, _ := s.Mounts.CurrentLabel(device)
	label = strings.TrimRight(label, " ")

	p := entry.volumeObjectProfile(true)
	p.Name = label

	return VolumeObject{Device: device, Label: label, Profile: p}, nil
}

// MayControlVolume reports whether the session's process has control of
// the volume on spec's device, as SET SECURITY/CLASS=VOLUME needs (the
// MountTable's MayControlVolume, with the session's credentials).
func (s *Session) MayControlVolume(spec string) (bool, error) {
	device, _, err := s.volumeEntry(spec)
	if err != nil {
		return false, err
	}

	return s.Mounts.MayControlVolume(s.Identity(), device)
}

// VolumeSecurityChange is a change to a volume's profile: each part
// given (not nil) replaces the volume's.
type VolumeSecurityChange struct {
	Owner      *security.UIC
	Protection *security.Protection

	// ACL, when not nil, is the volume's new ACL: its entries' bytes, one
	// after another, as security.DecodeACL reads them (an empty slice
	// for none).
	ACL []byte
}

// ChangeVolumeSecurity makes change to the volume on spec's device: an
// owner or protection given goes in the home block's VOLOWNER or PROTECT
// on every copy, and in SECURITY.SYS's owner or protection item; an ACL
// given becomes SECURITY.SYS's ACL items. The caller has checked the
// process's right to (MayControlVolume). A volume mounted /NOWRITE is a
// *VolumeWriteLockedError, and nothing is changed; a bad ACL is
// security.DecodeACL's error.
//
// The mount sees a new owner or protection at once: it replaces a
// mount's own /OWNER_UIC or /PROTECTION (unconfirmed: the probe's G
// cases changed a volume mounted without them). A part not given is left
// as the volume has it, so a mount's own owner or protection is never
// written to the volume.
func (s *Session) ChangeVolumeSecurity(spec string, change VolumeSecurityChange) error {
	device, entry, err := s.volumeEntry(spec)
	if err != nil {
		return err
	}

	if !entry.Writable {
		return &VolumeWriteLockedError{Device: device}
	}

	var aces [][]byte

	if change.ACL != nil {
		if aces, err = splitACL(change.ACL); err != nil {
			return err
		}
	}

	var uic ondisk.Uic
	if change.Owner != nil {
		uic = ondisk.Uic{Group: uint16(uint32(*change.Owner) >> 16), Member: uint16(*change.Owner)}
	}

	if change.Owner != nil || change.Protection != nil {
		if err := s.Mounts.SetVolume(device, func(h *ondisk.HomeBlock) {
			if change.Owner != nil {
				h.VolumeOwner = uic
			}

			if change.Protection != nil {
				h.Protection = uint16(*change.Protection)
			}
		}); err != nil {
			return err
		}
	}

	return s.Mounts.SetVolumeProfile(device, func(p *ondisk.VolumeProfile) {
		if change.Owner != nil {
			p.SetOwner(uic)
		}

		if change.Protection != nil {
			p.SetProtection(uint16(*change.Protection))
		}

		if change.ACL != nil {
			p.SetACL(aces)
		}
	})
}

// volumeEntry is the device spec names, normalized, and the volume
// mounted there.
func (s *Session) volumeEntry(spec string) (string, *mountedVolume, error) {
	_, r, err := s.resolveVolume(spec)
	if err != nil {
		return "", nil, err
	}

	device := normalizeDeviceName(r.Device)

	entry, ok := s.Mounts.mounts[device]
	if !ok {
		return "", nil, &NotMountedError{Device: r.Device}
	}

	return device, entry, nil
}

// splitACL is acl's entries, each its own bytes (security.DecodeACL's
// reading: an ACE's first byte is its length, and a zero length ends the
// list). An entry whose length runs past the end, or is too short to be
// an ACE, is DecodeACL's error.
func splitACL(acl []byte) ([][]byte, error) {
	decoded, err := security.DecodeACL(acl)
	if err != nil {
		return nil, err
	}

	aces := make([][]byte, 0, len(decoded))
	for _, a := range decoded {
		aces = append(aces, a.Data)
	}

	return aces, nil
}
