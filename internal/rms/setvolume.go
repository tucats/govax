package rms

import (
	"errors"
	"fmt"

	"github.com/tucats/govax/internal/security"
	"github.com/tucats/ods2/ondisk"
	"github.com/tucats/ods2/volume"
)

// SET VOLUME and SET SECURITY/CLASS=VOLUME change what a mounted volume
// says of itself (docs/planning/PHASE-194 - SET VOLUME.md, Decision 3).
// Two places hold it:
//
//   - the home block, every copy rewritten through ods2's
//     Device.UpdateHome: the volume's label, owner, protection, the
//     default file protection, the extend quantity, and the rest;
//   - SECURITY.SYS's first block, the volume's security profile (owner,
//     protection, ACL, label), which VMS reads when it mounts the volume.
//     It is read here at each mount (mountContainer) and kept with the
//     mount.
//
// The mounted device's own copy of the home block (Device.Home) is the
// mount's view of the volume, which a mount's /OWNER_UIC and /PROTECTION
// change for that mount only (SetVolumeHome). UpdateHome starts from the
// home block on the volume, never from that view, so a mount's overrides
// never become permanent; and it applies the change to the view
// afterwards, so what SET VOLUME set takes effect at once. The label is
// the exception: the mount keeps the label it was mounted with, since the
// record locks of files open on the volume, its DISK$ logical name, and
// the mount table's lookups are built from it. The new label is the next
// mount's.

// VolumeWriteLockedError is a change to a volume mounted /NOWRITE (SET
// VOLUME's SS$_WRITLCK).
type VolumeWriteLockedError struct {
	Device string
}

func (e *VolumeWriteLockedError) Error() string {
	return fmt.Sprintf("rms: volume on %s is write locked", e.Device)
}

// SetVolume changes the home block of device's mounted volume: change is
// applied to the home block as the volume holds it, the result written to
// every copy, and then applied to the mount's view of it, but for the
// label (see above). change may be called more than once, so it should
// set fields, not toggle them. A device with nothing mounted is a
// *NotMountedError, a volume mounted /NOWRITE a *VolumeWriteLockedError.
func (t *MountTable) SetVolume(device string, change func(h *ondisk.HomeBlock)) error {
	entry, ok := t.mounts[normalizeDeviceName(device)]
	if !ok {
		return &NotMountedError{Device: device}
	}

	if !entry.Writable {
		return &VolumeWriteLockedError{Device: device}
	}

	for _, dev := range entry.Volume.Devices {
		label := dev.Home.VolumeName

		if err := dev.UpdateHome(change); err != nil {
			if errors.Is(err, volume.ErrNotWritable) {
				return &VolumeWriteLockedError{Device: device}
			}

			return fmt.Errorf("rms: setting the volume on %s: %w", device, err)
		}

		dev.Home.VolumeName = label
	}

	return nil
}

// VolumeHomeBlock is the home block of device's mounted volume as the
// volume holds it now: a label SetVolume gave it, which the mount's view
// doesn't show, and none of the mount's overrides.
func (t *MountTable) VolumeHomeBlock(device string) (ondisk.HomeBlock, error) {
	entry, ok := t.mounts[normalizeDeviceName(device)]
	if !ok {
		return ondisk.HomeBlock{}, &NotMountedError{Device: device}
	}

	dev := entry.Volume.Devices[0]
	buf := make([]byte, ondisk.BlockSize)

	if err := dev.Container.ReadBlock(dev.Home.HomeLBN, buf); err != nil {
		return ondisk.HomeBlock{}, fmt.Errorf("rms: reading the home block on %s: %w", device, err)
	}

	h, err := ondisk.DecodeHomeBlock(buf)
	if err != nil {
		return ondisk.HomeBlock{}, fmt.Errorf("rms: the home block on %s: %w", device, err)
	}

	return h, nil
}

// VolumeSecurity is device's mounted volume's security profile, as
// SECURITY.SYS held it when the volume was mounted or as
// SetVolumeProfile last wrote it, and whether there is one: a volume
// whose SECURITY.SYS couldn't be read as a profile has none, and its home
// block's owner and protection are its profile. A device with nothing
// mounted is a *NotMountedError.
func (t *MountTable) VolumeSecurity(device string) (ondisk.VolumeProfile, bool, error) {
	entry, ok := t.mounts[normalizeDeviceName(device)]
	if !ok {
		return ondisk.VolumeProfile{}, false, &NotMountedError{Device: device}
	}

	return entry.profile, entry.hasProfile, nil
}

// SetVolumeProfile changes device's mounted volume's security profile:
// change is applied to it (a profile INITIALIZE would write, from the
// home block's owner, protection, and label, if SECURITY.SYS held none
// that could be read), and the result written to SECURITY.SYS and kept
// with the mount. The errors are SetVolume's.
func (t *MountTable) SetVolumeProfile(device string, change func(p *ondisk.VolumeProfile)) error {
	entry, ok := t.mounts[normalizeDeviceName(device)]
	if !ok {
		return &NotMountedError{Device: device}
	}

	if !entry.Writable {
		return &VolumeWriteLockedError{Device: device}
	}

	p := entry.profile
	if !entry.hasProfile {
		home := entry.Volume.Devices[0].Home
		p = ondisk.NewVolumeProfile(home.VolumeOwner, home.Protection, home.VolumeName)
	}

	// The change is made to a copy, so a failed write leaves the
	// mount's profile as it was.
	p.Items = append([]ondisk.ProfileItem(nil), p.Items...)
	change(&p)

	if err := entry.Volume.SetProfile(p); err != nil {
		if errors.Is(err, volume.ErrNotWritable) {
			return &VolumeWriteLockedError{Device: device}
		}

		return fmt.Errorf("rms: setting the volume's profile on %s: %w", device, err)
	}

	entry.profile, entry.hasProfile = p, true

	return nil
}

// readVolumeProfile reads a newly mounted volume's profile from
// SECURITY.SYS into entry (see VolumeSecurity).
func (entry *mountedVolume) readVolumeProfile() {
	if p, err := entry.Volume.Profile(); err == nil {
		entry.profile, entry.hasProfile = p, true
	}
}

// volumeObjectProfile is the volume's security profile as an access check
// reads it: the owner and protection of the mount's view of the home
// block (which a mount's /OWNER_UIC and /PROTECTION set), named by the
// volume's label.
func (entry *mountedVolume) volumeObjectProfile() security.Profile {
	home := entry.Volume.Devices[0].Home

	return security.Profile{
		Owner:      uicOf(home.VolumeOwner),
		Protection: security.Protection(home.Protection),
		Name:       home.VolumeName,
	}
}

// MayControlVolume reports whether creds may change device's mounted
// volume (SET VOLUME, SET SECURITY/CLASS=VOLUME): the Guide to System
// Security's rule for the volume class (4.8.10, A.38). Control is the
// owner's and a system user's, as for any object; and VOLPRO's, always,
// but over a volume mounted /SYSTEM only with SYSNAM too. A device with
// nothing mounted is a *NotMountedError.
func (t *MountTable) MayControlVolume(creds security.Credentials, device string) (bool, error) {
	entry, ok := t.mounts[normalizeDeviceName(device)]
	if !ok {
		return false, &NotMountedError{Device: device}
	}

	if creds.Has(security.PrivVOLPRO) &&
		(entry.owner.Kind != MountSystem || creds.Has(security.PrivSYSNAM)) {
		return true, nil
	}

	return security.Check(creds, entry.volumeObjectProfile(), security.Control).Granted, nil
}
