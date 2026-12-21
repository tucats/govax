package dclcmd

import (
	"errors"
	"strings"

	"github.com/tucats/govax/internal/ansilabel"
	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/security"
	"github.com/tucats/govax/internal/vmserrors"
)

// MOUNT of a labeled tape (docs/planning/PHASE-199 - ANSI tape
// volumes.md, subtask 3, Decision 5).
//
// Without /FOREIGN, MOUNT reads the labels at the start of the reel: the
// volume's VOL1, a VOL2 if VMS wrote one (the volume's owner and
// protection), and the first file's HDR1. A reel without a VOL1 is
// NOTLABELMT, as VMS 7.1 said of a blank reel and of one holding other
// records (testdata/tp197's D03 and W01). Then MOUNT checks, in this
// order (the order unconfirmed):
//
//   - the label: the one given must be VOL1's, or MOUNT says
//     INCVOLLABEL (tp197's I02); /OVERRIDE=IDENTIFICATION takes the
//     volume whatever its label, and with none given;
//   - the overrides that need VOLPRO or the volume's ownership, by the
//     DCL Dictionary's MOUNT: /OVERRIDE=EXPIRATION, /OWNER_UIC, and
//     /PROTECTION (NOPRIV, as VMS 7.1 refused a stranger's
//     /PROTECTION, testdata/ans199's P02);
//   - VOL1's accessibility character, an ANSI version 3 volume's any
//     character but a space (the System Services manual's
//     MNT$M_OVR_ACCESS), which only /OVERRIDE=ACCESSIBILITY passes:
//     VMS 7.1 said FILACCERR, and took the override from a user without
//     privileges (ans199's C01);
//   - VOL2's protection: the caller needs read access (NOPRIV, as VMS
//     7.1 refused a stranger, ans199's P02), and a mount without write
//     access is write-locked, as a reel without its ring is (WRITELOCK,
//     as VMS 7.1 wrote for a member of the owner's group with G:RE,
//     ans199's P03); the owner and VOLPRO pass.
//
// VOL1's owner identifier is never checked, so /OVERRIDE=
// OWNER_IDENTIFIER changes nothing (ans199's C01).
//
// While the volume is mounted, the drive's owner UIC is the volume's
// owner, /OWNER_UIC's or VOL2's, and its protection the volume's,
// /PROTECTION's as given, or VOL2's with execute and delete (logical
// and physical I/O, to a device) granted to everyone, as VMS 7.1 showed
// [200,200] and S:RWPL,O:RWPL,G:RPL,W:PL for a volume initialized
// /PROTECTION=(S:RWED,O:RWED,G:RE,W) (ans199's P01 and P03). A volume
// without either is the mounter's, open to everyone (testdata/tp197's
// I02).
//
// The mount changes the drive's record as VMS 7.1's labeled mount did
// (tp197's I02): mounted and allocated, a directory-structured device and
// not record-oriented, whatever a foreign mount left; its default buffer
// size the mount's block size, 2048 unless /BLOCKSIZE gives another; the
// volume's name VOL1's label; and 13 operations. MOUNT defines TAPE$label
// in the job's table, or its third parameter, and writes
//
//	%MOUNT-I-MOUNTED, FIRST1 mounted on _SIMVAX$MUA0:
//
// A labeled tape is the job's own, as a foreign one is: /SYSTEM, /GROUP,
// and /SHARE are ILLOPT (unconfirmed: the System Services manual says
// MNT$M_SYSTEM and MNT$M_SHARE apply only to disks).

// labeledMountedOperations are the operations VMS 7.1's MOUNT counted
// on a TU81 in a labeled mount (testdata/tp197's I02: OPCNT from %X2C
// to %X39).
const labeledMountedOperations = 13

// minANSIBlockSize is the smallest block an ANSI volume's files may have
// (MOUNT's ILLANSIBS: "at least 18 characters").
const minANSIBlockSize = 18

// mountLabeledTape is MOUNT of the labeled tape in the drive d, named
// physical, without /FOREIGN, as this file's comment describes. The
// caller has checked the drive's protection and that nothing is mounted.
func (c *Context) mountLabeledTape(d *iodev.Device, physical, label, logical string, q MountQualifiers, kind rms.MountKind, loaded bool) error {
	if q.Processor {
		return mountFailure(vmserrors.MOUNT_CONFQUAL)
	}

	// /QUOTA is a disk's: VMS 7.1 refused it on a tape as it refused
	// /SYSTEM, /GROUP, and /SHARE, with ILLOPT (testdata/ans199's M03).
	if q.Quota {
		return mountFailure(vmserrors.MOUNT_ILLOPT)
	}

	if q.System || q.Group || q.Share {
		d.OpCnt += refusedMountOperations
		return mountFailure(vmserrors.MOUNT_ILLOPT)
	}

	switch {
	case q.BlockSize > maxTapeBlockSize || q.RecordSize > maxTapeBlockSize:
		d.OpCnt += oversizeMountOperations
		return mountFailure(vmserrors.MOUNT_SZTOOBIG)
	case q.BlockSize != 0 && q.BlockSize < minANSIBlockSize:
		return mountFailure(vmserrors.MOUNT_ILLANSIBS)
	}

	blockSize := uint32(labeledBlockSize)
	if q.BlockSize != 0 {
		blockSize = q.BlockSize
	}

	// A record can't be longer than its block (the System Services
	// manual's MNT$_RECORDSIZ; BADPARAM unconfirmed).
	if q.RecordSize > blockSize {
		return mountFailure(vmserrors.MOUNT_BADPARAM)
	}

	if _, known := tapeDensityCodes[q.Density]; q.HasDensity && !known {
		return mountFailure(vmserrors.MOUNT_BADPARAM)
	}

	if !loaded {
		return mountFailure(vmserrors.MOUNT_MEDOFL)
	}

	labels, err := c.Mounts.ReadTapeLabels(physical)

	d.OpCnt += labeledMountOperations

	if c.RTL != nil {
		c.RTL.UpdateTapeDevice(physical)
	}

	switch {
	case errors.Is(err, rms.ErrTapeNotLoaded):
		return mountFailure(vmserrors.MOUNT_MEDOFL)
	case err != nil:
		return vmserrors.Wrap(vmserrors.MOUNT_NOTLABELMT, err)
	case !labels.Labeled():
		return mountFailure(vmserrors.MOUNT_NOTLABELMT)
	}

	vol1 := *labels.Volume

	// The comparison is exact, as a disk's is (DCL has made a label
	// that isn't quoted upper case).
	if !q.overrides("IDENTIFICATION") && strings.TrimSpace(label) != vol1.ID {
		return mountFailure(vmserrors.MOUNT_INCVOLLABEL)
	}

	if err := c.mayOverrideTape(q, labels.Protection); err != nil {
		return err
	}

	if vol1.Accessibility != 0 && !q.overrides("ACCESSIBILITY") {
		return mountFailure(vmserrors.MOUNT_FILACCERR)
	}

	writable := q.Write

	if vol2 := labels.Protection; vol2 != nil && !c.ownsTapeVolume(vol2) {
		if !c.tapeVolumeAllows(vol2, security.Read) {
			return mountFailure(vmserrors.MOUNT_NOPRIV)
		}

		if !c.tapeVolumeAllows(vol2, security.Write) {
			writable = false
		}
	}

	o := c.mountOwnership(kind, physical)
	if c.RTL != nil && (o.Kind == rms.MountPrivate || o.Kind == rms.MountShared) && o.Job == 0 {
		o.Job = c.RTL.JobMaster()
	}

	m := rms.TapeMount{
		Writable: writable, NoUnload: q.NoUnload, Owner: o, Label: vol1.ID,
		Volume: vol1, BlockSize: blockSize, RecordSize: q.RecordSize,
		NoHDR3: q.NoHDR3, OverrideExpiration: q.overrides("EXPIRATION"),
	}

	if vol2 := labels.Protection; vol2 != nil {
		m.Protection, m.VolumeOwner = vol2.Protection&^volumeAlwaysGranted, vol2.Owner
	}

	if q.HasProtection {
		m.Protection = q.Protection
	}

	if q.HasOwner {
		m.VolumeOwner = uint32(q.Owner)
	}

	if err := c.Mounts.MountTapeLabeled(physical, m); err != nil {
		var none *rms.NoMediumError
		if errors.As(err, &none) {
			return mountFailure(vmserrors.MOUNT_MEDOFL)
		}

		return mountFailure(vmserrors.MOUNT_DEVMOUNT)
	}

	m, _ = c.Mounts.TapeMounted(physical)

	d.DevChar = d.DevChar&^(devCharRecord|devCharForeign|devCharSWL) | devCharDirectory | devCharSDI | devCharMounted
	if !m.Writable {
		d.DevChar |= devCharSWL
	}

	d.DevBufSize = blockSize
	d.RecSize = q.RecordSize
	d.OpCnt += labeledMountedOperations - labeledMountOperations
	d.VolName = vol1.ID

	c.settleTapeAllocation(d, m.Owner)

	if c.RTL != nil {
		c.RTL.UpdateTapeDevice(physical)
	}

	if strings.TrimSpace(logical) == "" {
		logical = "TAPE$" + vol1.ID
	}

	c.defineTapeName(physical, logical, m.Owner)
	c.countMount()

	if q.Log {
		if q.Write && !m.Writable {
			c.info(vmserrors.New(vmserrors.MOUNT_WRITELOCK))
		}

		c.info(vmserrors.New(vmserrors.MOUNT_MOUNTED, vol1.ID, c.driveName(physical)))
	}

	return nil
}

// volumeAlwaysGranted are the bits of a protection mask, execute and
// delete in each category, that a mounted tape volume's VOL2 protection
// never denies (this file's comment).
const volumeAlwaysGranted = 0xCCCC

// mayOverrideTape checks what of q needs VOLPRO or the ownership of the
// tape volume whose VOL2 is vol2 (nil for none, which no one owns):
// /OVERRIDE=EXPIRATION, /OWNER_UIC, and /PROTECTION, by the DCL
// Dictionary's MOUNT. It is nil when nothing needs it, else MOUNT's
// NOPRIV. /OVERRIDE=ACCESSIBILITY needs nothing (testdata/ans199's C01).
func (c *Context) mayOverrideTape(q MountQualifiers, vol2 *ansilabel.Volume2) error {
	wanted := q.overrides("EXPIRATION") || q.HasOwner || q.HasProtection
	if !wanted || c.RTL == nil || c.ownsTapeVolume(vol2) {
		return nil
	}

	if c.RTL.CommandPrivilege("MOUNT/OVERRIDE") != 0 {
		return mountFailure(vmserrors.MOUNT_NOPRIV)
	}

	return nil
}

// ownsTapeVolume reports whether the caller owns the tape volume whose
// VOL2 is vol2 (nil for none, which no one owns): its UIC is the
// volume's owner's.
func (c *Context) ownsTapeVolume(vol2 *ansilabel.Volume2) bool {
	return vol2 != nil && vol2.Owner == c.processUIC()
}

// tapeVolumeAllows reports whether the caller has access to the tape
// volume whose VOL2 is vol2 by its owner and protection, or by VOLPRO
// (security.Check gives SYSPRV and BYPASS their due). Without a process,
// it does.
func (c *Context) tapeVolumeAllows(vol2 *ansilabel.Volume2, access security.Access) bool {
	if c.RTL == nil {
		return true
	}

	p := security.Profile{Owner: security.UIC(vol2.Owner), Protection: security.Protection(vol2.Protection)}
	if security.Check(c.credentials(), p, access).Granted {
		return true
	}

	return c.RTL.CommandPrivilege("MOUNT/OVERRIDE") == 0
}
