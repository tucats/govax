package dclcmd

import (
	"errors"
	"strconv"
	"strings"

	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/lnm"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// MOUNT/FOREIGN and DISMOUNT of a tape (docs/planning/PHASE-198 -
// magtape driver.md, subtask 7, Decision 8).
//
// A tape mounted foreign holds nothing VMS reads: the mount says that the
// reel in the drive is a program's, to read and write block by block
// through the magtape driver. MOUNT acknowledges the reel (the driver's
// IO$_PACKACK), records the mount in rms's mount table, and changes the
// drive's record as VMS 7.1's MOUNT changed its TU81's (testdata/tp197's
// D03 and W01): the device is mounted foreign (DEV$M_MNT and DEV$M_FOR in
// its characteristics, DEV$M_SWL when it can't be written), and a
// record-oriented device, no longer directory-structured; its default
// buffer size becomes the mount's block size, 512 unless /BLOCKSIZE gives
// another; and a private mount allocates it, to be deallocated at the
// dismount. MOUNT writes
//
//	%MOUNT-I-MOUNTED,  mounted on _SIMVAX$MUA0:
//
// (the volume's label, which a foreign tape hasn't, between the two
// spaces), with %MOUNT-I-WRITELOCK first for a reel without its write
// ring. Without /FOREIGN, MOUNT looks for a VOL1 label in the reel's
// first block: a reel without one, blank or not, is NOTLABELMT; a
// labeled tape's mount is Phase 199's.
//
// DISMOUNT unloads the reel, which leaves the drive empty (Decision 5),
// unless DISMOUNT/NOUNLOAD or MOUNT/NOUNLOAD says to leave it, rewound,
// in the drive. The drive keeps its record-oriented characteristics and
// its buffer size afterwards, as VMS 7.1's did (tp197's U01).

// The DEVCHAR bits a foreign mount changes.
var (
	devCharMounted   = vmsdef.Symbols["DEV$M_MNT"]
	devCharForeign   = vmsdef.Symbols["DEV$M_FOR"]
	devCharSWL       = vmsdef.Symbols["DEV$M_SWL"]
	devCharRecord    = vmsdef.Symbols["DEV$M_REC"]
	devCharDirectory = vmsdef.Symbols["DEV$M_DIR"]
	devCharSDI       = vmsdef.Symbols["DEV$M_SDI"]
)

// foreignBlockSize is a foreign tape's default block size, by the DCL
// Dictionary's MOUNT/BLOCKSIZE, as VMS 7.1's DEVBUFSIZ showed it (tp197's
// D03). /BLOCKSIZE takes 18 to 65,534 bytes, by the Dictionary's range
// for a program's I/O.
const (
	foreignBlockSize = 512
	minTapeBlockSize = 18
	maxTapeBlockSize = 65534
)

// foreignMountOperations are the operations VMS 7.1's MOUNT counted on a
// TU81 in a labeled mount refused and a foreign mount after it (tp197's
// D03 and W01 each showed 24). How the two share them is unconfirmed:
// govax counts them all at the foreign mount.
const foreignMountOperations = 24

// tapeDensityCodes are MOUNT/DENSITY's densities, in bits per inch, as
// the MT$K_ codes the driver sets: 0 is the drive's default.
var tapeDensityCodes = map[uint32]uint32{
	0:    vmsdef.ProbedDefinitions["MT$K_DEFAULT"],
	800:  vmsdef.ProbedDefinitions["MT$K_NRZI_800"],
	1600: vmsdef.ProbedDefinitions["MT$K_PE_1600"],
	6250: vmsdef.ProbedDefinitions["MT$K_GCR_6250"],
}

// ParseTapeDensity is MOUNT/DENSITY's value as bits per inch: DEFAULT
// (0), 800, 1600, or 6250, the densities the DCL Dictionary lists for a
// TU drive before VMS 7.2. It reports false for any other.
func ParseTapeDensity(text string) (uint32, bool) {
	text = strings.ToUpper(strings.TrimSpace(text))
	if text == "DEFAULT" {
		return 0, true
	}

	for bpi := range tapeDensityCodes {
		if bpi != 0 && text == strconv.Itoa(int(bpi)) {
			return bpi, true
		}
	}

	return 0, false
}

// MountsTape reports whether device names a tape drive, for $MOUNT's
// checks of a tape's flags and items (MNT$M_FOREIGN, MNT$_BLOCKSIZE,
// MNT$_DENSITY).
func (c *Context) MountsTape(device string) bool {
	physical, err := c.mountDevice(c.ResolveUnit(device))
	if err != nil {
		return false
	}

	_, tape := c.tapeDrive(physical)

	return tape
}

// tapeDrive is physical's device record, when it is a tape drive.
func (c *Context) tapeDrive(physical string) (*iodev.Device, bool) {
	if c.Devices == nil {
		return nil, false
	}

	d, found := c.Devices.Find(physical)
	if !found || d.DevClass != iodev.DeviceClassTape {
		return nil, false
	}

	return d, true
}

// mountTape is MOUNT of the tape drive d, named physical, as this file's
// comment describes.
func (c *Context) mountTape(d *iodev.Device, physical, label, logical string, q MountQualifiers, kind rms.MountKind) error {
	if err := c.mountRefusal(physical); err != nil {
		return err
	}

	if _, mounted := c.Mounts.TapeMounted(physical); mounted {
		return mountFailure(vmserrors.MOUNT_DEVMOUNT)
	}

	// An empty drive refuses a mount at once (Decision 9; how long VMS
	// waits is the probe drv198's question).
	if _, loaded := c.Mounts.Tape(physical); !loaded {
		return mountFailure(vmserrors.MOUNT_MEDOFL)
	}

	if err := c.mayUseDevice(physical, vmserrors.MOUNT_NOPRIV); err != nil {
		return err
	}

	if !q.Foreign {
		return c.labeledTape(physical)
	}

	// /QUOTA and /PROCESSOR are a disk's, which /FOREIGN refuses (the
	// Dictionary's list; the status unconfirmed).
	if q.Quota || q.Processor {
		return mountFailure(vmserrors.MOUNT_CONFQUAL)
	}

	if q.BlockSize != 0 && (q.BlockSize < minTapeBlockSize || q.BlockSize > maxTapeBlockSize) {
		return mountFailure(vmserrors.MOUNT_BADPARAM)
	}

	density, known := tapeDensityCodes[q.Density]
	if q.HasDensity && !known {
		return mountFailure(vmserrors.MOUNT_BADPARAM)
	}

	o := c.mountOwnership(kind, physical)
	if c.RTL != nil && (o.Kind == rms.MountPrivate || o.Kind == rms.MountShared) && o.Job == 0 {
		o.Job = c.RTL.JobMaster()
	}

	if err := c.Mounts.MountTapeForeign(physical, rms.TapeMount{Writable: q.Write, NoUnload: q.NoUnload, Owner: o}); err != nil {
		var none *rms.NoMediumError
		if errors.As(err, &none) {
			return mountFailure(vmserrors.MOUNT_MEDOFL)
		}

		return mountFailure(vmserrors.MOUNT_DEVMOUNT)
	}

	// The density a TU81 doesn't have (800) is refused, the tape left
	// unmounted (unconfirmed: the probe drv198's question).
	unit := c.Mounts.TapeUnit(physical)
	if q.HasDensity {
		if density == vmsdef.ProbedDefinitions["MT$K_NRZI_800"] {
			c.Mounts.DismountTape(physical)

			return mountFailure(vmserrors.MOUNT_BADPARAM)
		}

		unit.SetDensity(density)
	}

	m, _ := c.Mounts.TapeMounted(physical)

	d.DevChar = d.DevChar&^(devCharDirectory|devCharSDI|devCharSWL) | devCharRecord | devCharMounted | devCharForeign
	if !m.Writable {
		d.DevChar |= devCharSWL
	}

	d.DevBufSize = foreignBlockSize
	if q.BlockSize != 0 {
		d.DevBufSize = q.BlockSize
	}

	d.OpCnt += foreignMountOperations

	c.settleTapeAllocation(d, m.Owner)

	if c.RTL != nil {
		c.RTL.UpdateTapeDevice(physical)
	}

	c.defineTapeName(physical, logical, m.Owner)
	c.countMount()

	if q.Log {
		if q.Write && !m.Writable {
			c.info(vmserrors.New(vmserrors.MOUNT_WRITELOCK))
		}

		c.info(vmserrors.New(vmserrors.MOUNT_MOUNTED, "", c.driveName(physical)))
	}

	return nil
}

// labeledTape is MOUNT of the tape in physical's drive without /FOREIGN:
// the reel's first block read, as MOUNT reads it for the volume's VOL1
// label, and the tape rewound. A reel without one, blank (the read meets
// the end of the data) or holding other records, is NOTLABELMT, as VMS
// 7.1 said of both (tp197's D03 and W01). A labeled tape's mount is Phase
// 199's; until then it is refused as an option govax hasn't (ILLOPT).
func (c *Context) labeledTape(physical string) error {
	unit := c.Mounts.TapeUnit(physical)
	unit.PackAck()

	r, _ := unit.Read(false, rms.MaxTapeRead)
	unit.Rewind()

	if c.RTL != nil {
		c.RTL.UpdateTapeDevice(physical)
	}

	if r.Outcome != rms.TapeOK || len(r.Data) < 80 || string(r.Data[:4]) != "VOL1" {
		return mountFailure(vmserrors.MOUNT_NOTLABELMT)
	}

	return mountFailure(vmserrors.MOUNT_ILLOPT)
}

// settleTapeAllocation allocates the drive d to the owner of a private
// (or shared) foreign mount o, if no one has allocated it, as MOUNT
// allocates a private volume's device, to be deallocated at the dismount
// ("deallocate on dismount", tp197's D03). A system or group mount
// leaves the drive as it is (unconfirmed).
func (c *Context) settleTapeAllocation(d *iodev.Device, o rms.Ownership) {
	if o.Kind != rms.MountPrivate && o.Kind != rms.MountShared {
		return
	}

	if !d.Allocated() {
		owner := o.Owner
		if owner == 0 && len(o.Jobs) > 0 {
			owner = o.Jobs[0]
		}

		d.Allocate(owner, mountAllocationMode)
	}
}

// defineTapeName defines logical, MOUNT's third parameter, for the tape
// mounted on physical, in the table a disk volume of the mount's kind
// would have its name in (volumeNameTable), and records it on the mount
// for DISMOUNT to delete. A foreign tape has no label, so no DISK$label
// name; $GETDVI's DVI$_LOGVOLNAM gives TAPE$ (corevms's
// logicalVolumeName).
func (c *Context) defineTapeName(physical, logical string, o rms.Ownership) {
	name := strings.ToUpper(strings.TrimSpace(logical))
	if name == "" || c.Logicals == nil {
		return
	}

	table := ""

	switch o.Kind {
	case rms.MountGroup:
		table = c.Logicals.GroupTableName
	case rms.MountShared, rms.MountPrivate:
		table = c.Logicals.JobTableName
	}

	if table == "" {
		table = lnm.SystemTableName
	}

	eqv := []lnm.Equivalence{{Value: "_" + physical + ":", Attrs: lnm.AttrConcealed | lnm.AttrTerminal}}
	if _, err := c.Logicals.Define(table, name, volumeNameMode(table), 0, eqv); err == nil {
		c.Mounts.SetTapeMountName(physical, table, name)
	}
}

// dismountTape is DISMOUNT of the tape drive d, named physical: the
// mount ended, if the caller may end it, and the reel unloaded unless
// noUnload (DISMOUNT/NOUNLOAD) or the mount's /NOUNLOAD says to leave it
// in the drive, rewound. A private mount is its job's to end; a system
// mount needs SYSNAM, and a group mount GRPNAM (SYSNAM for another
// group's), as a disk volume's do.
func (c *Context) dismountTape(d *iodev.Device, physical string, noUnload bool) error {
	m, mounted := c.Mounts.TapeMounted(physical)
	if !mounted {
		return vmserrors.New(vmserrors.SS_DEVNOTMOUNT)
	}

	if c.RTL != nil && m.Owner.MountsBy(c.RTL.JobMaster()) == 0 {
		switch m.Owner.Kind {
		case rms.MountPrivate, rms.MountShared:
			if !c.RTL.MayShareDevice() {
				return vmserrors.New(vmserrors.SS_DEVALLOC)
			}
		case rms.MountGroup:
			if err := c.groupVolumePrivilege(m.Owner); err != nil {
				return err
			}
		case rms.MountSystem:
			if err := c.commandPrivilege("DISMOUNT/SYSTEM"); err != nil {
				return err
			}
		}
	}

	c.Mounts.DismountTape(physical)

	unit := c.Mounts.TapeUnit(physical)
	if noUnload || m.NoUnload {
		unit.Rewind()
	} else {
		_, _ = unit.Unload()
	}

	d.DevChar &^= devCharMounted | devCharForeign | devCharSWL

	if d.Allocated() && d.AllocMode == mountAllocationMode {
		d.Deallocate()
	}

	if m.LogicalName != "" && c.Logicals != nil {
		c.deleteVolumeLogicalName(m.LogicalTable, m.LogicalName, physical)
	}

	if c.RTL != nil {
		c.RTL.UpdateTapeDevice(physical)
	}

	return nil
}
