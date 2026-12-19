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
// kept apart: SHOW DEVICE and $GETDVI's VOLNAM show a new label at once
// (CurrentLabel), but the volume's DISK$ logical name and LOGVOLNAM keep
// the label it was mounted with, as VMS 7.1 kept them (testdata/vol194's
// H01), and so do the record locks of files open on it, whose names are
// built from it (VolumeLabel). The next mount is under the new label.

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

		if dev.Home.VolumeName != label {
			entry.label = dev.Home.VolumeName
			dev.Home.VolumeName = label
		}
	}

	return nil
}

// CurrentLabel is the label of device's mounted volume as SHOW DEVICE
// and $GETDVI's VOLNAM give it: one SET VOLUME/LABEL gave it since the
// mount, else the label it was mounted with (VolumeLabel). It reports
// whether anything is mounted there.
func (t *MountTable) CurrentLabel(device string) (string, bool) {
	entry, ok := t.mounts[normalizeDeviceName(device)]
	if !ok {
		return "", false
	}

	if entry.label != "" {
		return entry.label, true
	}

	return entry.Volume.Devices[0].Home.VolumeName, true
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
	noteVolumeACL(entry.Volume, p.ACL())

	return nil
}

// readVolumeProfile reads a newly mounted volume's profile from
// SECURITY.SYS into entry (see VolumeSecurity).
func (entry *mountedVolume) readVolumeProfile() {
	if p, err := entry.Volume.Profile(); err == nil {
		entry.profile, entry.hasProfile = p, true
		noteVolumeACL(entry.Volume, p.ACL())
	}
}

// volumeObjectProfile is the volume's security profile as an access check
// reads it: the owner and protection of the mount's view of the home
// block (which a mount's /OWNER_UIC and /PROTECTION set), named by the
// volume's label, and with withACL the ACL from SECURITY.SYS.
func (entry *mountedVolume) volumeObjectProfile(withACL bool) security.Profile {
	home := entry.Volume.Devices[0].Home

	p := security.Profile{
		Owner:      uicOf(home.VolumeOwner),
		Protection: security.Protection(home.Protection),
		Name:       home.VolumeName,
	}

	// The ACL is SECURITY.SYS's ProfileACL items (testdata/vol194's G01).
	if withACL && entry.hasProfile {
		if raw := entry.profile.ACL(); len(raw) > 0 {
			p.ACL, _ = security.DecodeACL(raw)
		}
	}

	return p
}

// MayControlVolume reports whether creds have control of device's
// mounted volume, which SET SECURITY/CLASS=VOLUME needs: the Guide to
// System Security's rule for the volume class (4.8.10, A.38). Control is
// the owner's and a system user's, as for any object, and an ACL's that
// gives CONTROL (testdata/vol194's E03); and VOLPRO's, but over a volume
// mounted /SYSTEM only with SYSNAM too (E04). A device with nothing
// mounted is a *NotMountedError.
func (t *MountTable) MayControlVolume(creds security.Credentials, device string) (bool, error) {
	entry, ok := t.mounts[normalizeDeviceName(device)]
	if !ok {
		return false, &NotMountedError{Device: device}
	}

	if creds.Has(security.PrivVOLPRO) &&
		(entry.owner.Kind != MountSystem || creds.Has(security.PrivSYSNAM)) {
		return true, nil
	}

	return security.Check(creds, entry.volumeObjectProfile(true), security.Control).Granted, nil
}

// MaySetVolume reports whether creds may change device's mounted volume
// with SET VOLUME. VMS 7.1 let the volume's owner and SYSTEM, and refused
// CONTROL by the volume's ACL and VOLPRO, even over a private volume the
// process had mounted itself (testdata/vol194's E01 to E04P), whatever
// HELP SET VOLUME says of control. So control here is the protection
// code's alone, without the ACL or VOLPRO: the owner and a system user
// (a system UIC or SYSPRV, which the probe didn't separate:
// unconfirmed). A device with nothing mounted is a *NotMountedError.
func (t *MountTable) MaySetVolume(creds security.Credentials, device string) (bool, error) {
	entry, ok := t.mounts[normalizeDeviceName(device)]
	if !ok {
		return false, &NotMountedError{Device: device}
	}

	return security.Check(creds, entry.volumeObjectProfile(false), security.Control).Granted, nil
}

// VolumeState is what SET VOLUME sets of a mount rather than of the
// volume: no home block field holds it, and the next mount starts again
// from MOUNT's defaults (testdata/vol194's A01, B13, and D01).
type VolumeState struct {
	// MountVerification is /[NO]MOUNT_VERIFICATION, on at the mount.
	MountVerification bool

	// NoUnload is /NOUNLOAD: DISMOUNT's default becomes /NOUNLOAD.
	NoUnload bool

	// Subsystem is /SUBSYSTEM: protected subsystems' ACEs honored.
	Subsystem bool

	// Writethrough is /WRITETHROUGH: no write-back caching.
	Writethrough bool
}

// MountState is device's mount's VolumeState, and whether anything is
// mounted there.
func (t *MountTable) MountState(device string) (VolumeState, bool) {
	entry, ok := t.mounts[normalizeDeviceName(device)]
	if !ok {
		return VolumeState{}, false
	}

	return entry.state, true
}

// SetMountState changes device's mount's VolumeState. A device with
// nothing mounted is a *NotMountedError; the mount's state changes on a
// volume mounted /NOWRITE too, since nothing is written.
func (t *MountTable) SetMountState(device string, change func(s *VolumeState)) error {
	entry, ok := t.mounts[normalizeDeviceName(device)]
	if !ok {
		return &NotMountedError{Device: device}
	}

	change(&entry.state)

	return nil
}
