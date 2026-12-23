package dclcmd

import (
	"errors"
	"strconv"
	"strings"

	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/lnm"
	"github.com/tucats/govax/internal/corevms"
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
// dismount. A foreign mount is always private, the job's own: /SYSTEM,
// /GROUP, and /SHARE are ILLOPT (testdata/drv198's G01). MOUNT writes
//
//	%MOUNT-I-MOUNTED, SCRTCH mounted on _SIMVAX$MUA0:
//
// the label MOUNT was given, if any, between the two spaces, which the
// mount keeps as the volume's name without reading one from the tape
// (drv198's M01), with %MOUNT-I-WRITELOCK first for a reel without its
// write ring. MOUNT defines a logical name for the tape in the job's
// table: its third parameter, or TAPE$ without one (M01). Without
// /FOREIGN, the mount is a labeled tape's (tapelabeled.go).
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
// D03). /BLOCKSIZE takes any size up to 65,535 bytes, though SZTOOBIG's
// text says 65,534: VMS 7.1 took 10, below the Dictionary's range for a
// program's I/O, refused 70,000 with SZTOOBIG (testdata/drv198's G02),
// and mounted a labeled tape with 65,535 (testdata/ans199's M02; a
// foreign tape's 65,535 unconfirmed).
const (
	foreignBlockSize = 512
	maxTapeBlockSize = 65535
)

// labeledBlockSize is a labeled tape's default block size, by the DCL
// Dictionary's MOUNT/BLOCKSIZE, as VMS 7.1's DEVBUFSIZ showed it
// (testdata/tp197's I01 and I02).
const labeledBlockSize = 2048

// foreignMountOperations are the operations VMS 7.1's MOUNT counted on a
// TU81 in a foreign mount (testdata/drv198's M01: OPCNT from %X16 to
// %X22), and labeledMountOperations those of a labeled mount refused
// (tp197's D03 and W01 showed 24 for the two together).
// refusedMountOperations are those of a foreign mount refused for its
// /SYSTEM, /GROUP, or /SHARE (G01: 2 each), oversizeMountOperations
// those of one refused for its /BLOCKSIZE (G02: the one count G01's last
// reading and L01's first left over, unconfirmed), and dismountOperations those
// of DISMOUNT/NOUNLOAD (M01: 2), one more when it unloads the reel (O06:
// 3, the reel unloaded already by a program's IO$_UNLOAD).
const (
	foreignMountOperations  = 12
	labeledMountOperations  = 12
	refusedMountOperations  = 2
	oversizeMountOperations = 1
	dismountOperations      = 2
)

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

// waitForReel follows mountTape's try at mounting the tape drive d,
// named physical, which failed with failure, or succeeded with failure
// nil. A foreign mount of an empty drive waits for a reel, and mounts it
// when an operator attaches one (CONTAINER ATTACH), as VMS 7.1's MOUNT
// waited on simh, silently, the operators asked nothing (testdata/
// drv198's Y02). Ctrl/Y gives the mount up, as it gives up an
// operator-assisted mount, $STATUS left as it was. The mount doesn't
// wait, and fails with MEDOFL, in these cases:
//
//   - /NOASSIST (unconfirmed: drv198 mounted only with /ASSIST, the
//     default);
//   - the console of a single-user system, where nothing else runs to
//     attach a reel while MOUNT waits, as an empty disk drive's assisted
//     mount fails there;
//
// A labeled tape's mount waits as a foreign one does (unconfirmed:
// testdata/tp197 mounted a labeled tape only /NOASSIST).
//
// A batch job's mount waits, as an interactive one does (unconfirmed),
// until STOP/QUEUE/ENTRY ends it.
//
// need is what the mount needs, for the vault (corevms's vaultneed.go):
// MOUNT's, the label and nothing else, or BACKUP's.
func (c *Context) waitForReel(d *iodev.Device, physical, label, logical string, q MountQualifiers, kind rms.MountKind, failure error, need *corevms.VaultNeed) error {
	switch {
	case failure == nil, troubleOf(failure) != troubleEmpty, !q.Assist,
		c.RTL == nil, c.Wait == nil && !c.Service,
		!c.RTL.Multiuser() && c.interactive() && !c.RTL.VaultServes(need):
		return failure
	}

	m := &MountWait{
		a:        &assistance{c: c, q: q, label: label, need: need},
		c:        c,
		physical: physical, label: label, logical: logical,
		q: q, kind: kind, failure: failure, tape: d,
	}

	if done, err := m.prepare(); done {
		return err
	}

	return c.waitMount(m)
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

	if err := c.mayUseDevice(physical, vmserrors.MOUNT_NOPRIV); err != nil {
		return err
	}

	// An empty drive is MEDOFL, which a mount waits out (waitForReel)
	// once its qualifiers have passed the checks below.
	_, loaded := c.Mounts.Tape(physical)

	if !q.Foreign {
		return c.mountLabeledTape(d, physical, label, logical, q, kind, loaded)
	}

	// /QUOTA and /PROCESSOR are a volume's, which /FOREIGN refuses: DCL
	// refuses the command line (CONSOLE.DCL's disallow), and $MOUNT the
	// item list (unconfirmed: VMS's $MOUNT's status).
	if q.Quota || q.Processor {
		return mountFailure(vmserrors.MOUNT_CONFQUAL)
	}

	// A foreign tape is the job's own (G01). MOUNT has asked the drive
	// twice by the time it finds that out.
	if q.System || q.Group || q.Share {
		d.OpCnt += refusedMountOperations
		return mountFailure(vmserrors.MOUNT_ILLOPT)
	}

	if q.BlockSize > maxTapeBlockSize || q.RecordSize > maxTapeBlockSize {
		d.OpCnt += oversizeMountOperations
		return mountFailure(vmserrors.MOUNT_SZTOOBIG)
	}

	// /RECORDSIZE, the records' size within a block, no larger than the
	// block (the System Services manual's MNT$_RECORDSIZ; BADPARAM and
	// the drive's RECSIZ unconfirmed).
	blockSize := uint32(foreignBlockSize)
	if q.BlockSize != 0 {
		blockSize = q.BlockSize
	}

	if q.RecordSize > blockSize {
		return mountFailure(vmserrors.MOUNT_BADPARAM)
	}

	// Any density MOUNT/DENSITY names is taken, 800 too, which a TU81
	// doesn't record: the drive reports GCR 6250 after the mount
	// whatever was asked (testdata/drv198's M01; rms.TapeDensity).
	if _, known := tapeDensityCodes[q.Density]; q.HasDensity && !known {
		return mountFailure(vmserrors.MOUNT_BADPARAM)
	}

	if !loaded {
		return mountFailure(vmserrors.MOUNT_MEDOFL)
	}

	// With no label given, a labeled tape keeps its own: VMS 7.1 mounted
	// a tape INITIALIZE had labeled SCR002 /FOREIGN as SCR002, TAPE$SCR002
	// its logical name (testdata/ans199's M03).
	if strings.TrimSpace(label) == "" {
		if labels, err := c.Mounts.ReadTapeLabels(physical); err == nil && labels.Volume != nil {
			label = labels.Volume.ID
		}
	}

	o := c.mountOwnership(kind, physical)
	if c.RTL != nil && (o.Kind == rms.MountPrivate || o.Kind == rms.MountShared) && o.Job == 0 {
		o.Job = c.RTL.JobMaster()
	}

	m := rms.TapeMount{Writable: q.Write, NoUnload: q.NoUnload, Owner: o, Label: strings.ToUpper(label)}

	// /OWNER_UIC (MNT$_OWNER) is the volume's owner while it is mounted,
	// foreign too: VMS 7.1 gave OWNUIC [200,201] for the foreign mount of
	// a BACKUP/BY_OWNER=[200,201] to tape (testdata/bck201's W05).
	if q.HasOwner {
		m.VolumeOwner = uint32(q.Owner)
	}

	if err := c.Mounts.MountTapeForeign(physical, m); err != nil {
		var none *rms.NoMediumError
		if errors.As(err, &none) {
			return mountFailure(vmserrors.MOUNT_MEDOFL)
		}

		return mountFailure(vmserrors.MOUNT_DEVMOUNT)
	}

	m, _ = c.Mounts.TapeMounted(physical)

	d.DevChar = d.DevChar&^(devCharDirectory|devCharSDI|devCharSWL) | devCharRecord | devCharMounted | devCharForeign
	if !m.Writable {
		d.DevChar |= devCharSWL
	}

	d.DevBufSize = blockSize
	d.RecSize = q.RecordSize

	d.OpCnt += foreignMountOperations
	d.VolName = m.Label

	c.settleTapeAllocation(d, m.Owner)

	if c.RTL != nil {
		c.RTL.UpdateTapeDevice(physical)
	}

	if strings.TrimSpace(logical) == "" && m.Label != "" {
		logical = "TAPE$" + m.Label
	}

	c.defineTapeName(physical, logical, m.Owner)
	c.countMount()

	if q.Log {
		if q.Write && !m.Writable {
			c.info(vmserrors.New(vmserrors.MOUNT_WRITELOCK))
		}

		c.info(vmserrors.New(vmserrors.MOUNT_MOUNTED, m.Label, c.driveName(physical)))
	}

	return nil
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
// mounted on physical, or TAPE$ without one, in the table a disk volume
// of the mount's kind would have its name in (volumeNameTable), and
// records it on the mount for DISMOUNT to delete; $GETDVI's
// DVI$_LOGVOLNAM gives it (corevms's logicalVolumeName). Its value is
// the drive's full name without the underscore (tapeNameValue), as VMS
// 7.1 defined both names (testdata/drv198's M01).
func (c *Context) defineTapeName(physical, logical string, o rms.Ownership) {
	name := strings.ToUpper(strings.TrimSpace(logical))
	if name == "" {
		name = "TAPE$"
	}

	if c.Logicals == nil {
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

	eqv := []lnm.Equivalence{{Value: c.tapeNameValue(physical), Attrs: lnm.AttrConcealed | lnm.AttrTerminal}}
	if _, err := c.Logicals.Define(table, name, volumeNameMode(table), 0, eqv); err == nil {
		c.Mounts.SetTapeMountName(physical, table, name)
	}
}

// deleteTapeName deletes the logical name MOUNT defined in table for the
// tape mounted on physical (defineTapeName), if it is still MOUNT's: in
// MOUNT's mode, its value the drive's.
func (c *Context) deleteTapeName(table, name, physical string) {
	mode := volumeNameMode(table)

	e, err := c.Logicals.Translate(table, name, mode, 0)
	if err != nil || e.Mode != mode || e.Equivalences[0].Value != c.tapeNameValue(physical) {
		return
	}

	_, _ = c.Logicals.Delete(table, name, mode)
}

// tapeNameValue is the value of the logical name MOUNT defines for the
// tape mounted on physical: the drive's full name, with its node, without
// the underscore (SIMVAX$MUA0:).
func (c *Context) tapeNameValue(physical string) string {
	return strings.TrimPrefix(c.driveName(physical), "_")
}

// dismountTape is DISMOUNT of the tape drive d, named physical: the
// mount ended, if the caller may end it, and the reel unloaded unless
// noUnload (DISMOUNT/NOUNLOAD) or the mount's /NOUNLOAD says to leave it
// in the drive, rewound. A private mount is its job's to end: to
// another job the tape isn't mounted (SS$_DEVNOTMOUNT), whatever its
// privileges, as VMS 7.1 refused a detached process of SYSTEM's
// (testdata/drv198's G03). A system mount (made with no process) needs
// SYSNAM, and a group mount GRPNAM (SYSNAM for another group's), as a
// disk volume's do.
func (c *Context) dismountTape(d *iodev.Device, physical string, noUnload bool) error {
	m, mounted := c.Mounts.TapeMounted(physical)
	if !mounted {
		return vmserrors.New(vmserrors.SS_DEVNOTMOUNT)
	}

	if c.RTL != nil && m.Owner.MountsBy(c.RTL.JobMaster()) == 0 {
		switch m.Owner.Kind {
		case rms.MountPrivate, rms.MountShared:
			return vmserrors.New(vmserrors.SS_DEVNOTMOUNT)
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
		d.OpCnt += dismountOperations
	} else {
		_, _ = unit.Unload()
		d.OpCnt += dismountOperations + 1
	}

	d.DevChar &^= devCharMounted | devCharForeign | devCharSWL
	d.VolName = ""

	if d.Allocated() && d.AllocMode == mountAllocationMode {
		d.Deallocate()
	}

	if m.LogicalName != "" && c.Logicals != nil {
		c.deleteTapeName(m.LogicalTable, m.LogicalName, physical)
	}

	if c.RTL != nil {
		c.RTL.UpdateTapeDevice(physical)
	}

	return nil
}
