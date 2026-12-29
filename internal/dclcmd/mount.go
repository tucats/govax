package dclcmd

import (
	"errors"
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/corevms"
	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/lnm"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// This file implements the console MOUNT/DISMOUNT commands
// (docs/planning/PHASE-22 - ODS2.md, subtask 12) — the operator-facing half of
// "attach a disk-image container file to a device name". The interesting work
// (actually opening the container and reading its ODS-2 volume structure)
// already lives in the sibling internal/rms package's MountTable
// (mount.go, built in subtask 4); this file is a thin, console-specific
// layer on top of it that adds two things MountTable deliberately doesn't
// know about: auto-creating an internal/io Device record for a device
// name nobody has DEFINE/DEVICE'd yet, and translating internal/rms's
// plain Go errors into the real, numbered VMS status codes an operator
// would see from a genuine MOUNT/DISMOUNT command
// (internal/vmserrors's SS_DEVMOUNT/SS_DEVNOTMOUNT/SS_NOMOUNT).
//
// # A note for a reader new to Go
//
// Both methods below have the receiver "(c *Context)", meaning they're
// called as c.Mount(...)/c.Dismount(...) on a *Context value — see
// context.go's Context type for what state they read and write
// (c.Mounts, c.Devices). Returning a plain "error" (Go's built-in error
// interface) is this whole codebase's convention for "something went
// wrong describe it to the caller"; internal/vmserrors.VMSError (what
// vmserrors.New/vmserrors.Wrap actually construct) implements that
// interface, so it can be returned here exactly like any other error.

// Mount attaches the disk-image container file at path to device, making
// it available to internal/rms's SYS$CREATE/SYS$OPEN handlers the way a
// real VMS operator's MOUNT command makes a physical (or, here, emulated)
// disk available to RMS. write selects read/write vs. read-only access,
// matching MOUNT's own /WRITE (default here) and /NOWRITE — see this
// package's DCL grammar file (internal/bootdata/files/console.dcl)'s "verb
// mount" for how the console command line maps onto these two arguments.
//
// Two things distinguish this from calling c.Mounts.Mount directly:
//
//  1. If device isn't already a known device (internal/io.DeviceTable,
//     normally populated by an explicit DEFINE/DEVICE command), Mount
//     auto-creates one classed as a disk, matching real VMS's own
//     "MOUNT is how a lot of operators first make a device exist at all"
//     workflow — see docs/planning/PHASE-22 - ODS2.md's "Device model" design decision.
//     This only happens after the mount itself succeeds, so a failed
//     MOUNT (bad path, corrupt volume, ...) never leaves a phantom disk
//     device behind for a device name nothing is actually attached to.
//  2. Failures are translated from internal/rms's plain Go errors into
//     the real, literal VMS status codes an actual MOUNT command reports
//     (SS_DEVMOUNT for "already mounted", SS_NOMOUNT for everything
//     else — see vmserrors/codes_sys.go's own doc comment on why these
//     particular numbers were chosen), rather than a generic wrapped
//     string a calling program or operator script would have no reliable
//     way to recognize.
//
// Mount checks "is anything already mounted on device" itself (via
// c.Mounts.Lookup) before ever calling c.Mounts.Mount, rather than trying
// to distinguish MountTable.Mount's "already mounted" failure from every
// other kind of failure by inspecting its error text afterward — a plain
// Go error's text is not a stable, checkable contract the way a real VMS
// status code is, so this reads the same state MountTable.Mount would
// have consulted internally, and reports the precise, correct status
// itself instead of guessing from a string.
//
// device may be a logical name ("DISK:") and is translated first; a
// leading "_" suppresses that (docs/planning/PHASE-25 - logical names.md). Once
// mounted, the volume's label is defined as the logical name DISK$label, as
// VMS's MOUNT does, so DISK$label:[DIR]FILE reaches it: in the system table for
// a system volume, as Mount's are (volumeNameTable).
func (c *Context) Mount(device, path string, write bool) error {
	return c.mountAs(device, path, write, rms.Ownership{})
}

// mountAs is Mount, for a volume of the kind and owner o (mountkind.go).
func (c *Context) mountAs(device, path string, write bool, o rms.Ownership) error {
	device, err := c.mountDevice(device)
	if err != nil {
		return err
	}

	if _, alreadyMounted := c.Mounts.Lookup(device); alreadyMounted {
		return mountFailure(vmserrors.MOUNT_DEVMOUNT)
	}

	if err := c.Mounts.MountAs(device, path, write, o); err != nil {
		return c.mountOpenFailure(err, path, device)
	}

	if _, found := c.Devices.Find(device); !found {
		c.Devices.Define(device, c.mountedDiskOptions(device))
	}

	c.defineVolumeName(device)

	return nil
}

// mountOpenFailure is MOUNT's message for err, the failure of the
// container file path to mount on device (docs/planning/PHASE-157 -
// normalized messages.md, D.6):
//
//   - a file that can't be opened is MOUNT's OPENIN, the path in quotes
//     (D.3), over RMS's condition for the host's error:
//     %MOUNT-F-OPENIN, error opening "NOSUCH.DSK" as input, -RMS-E-FNF;
//   - a file that holds no volume (its size isn't a whole number of
//     blocks, or it has no home block) is %MOUNT-F-BADHOMBLK, VMS's
//     message for a disk whose home block is bad.
//
// VMS has no container files, so both are govax's choice of VMS's
// messages.
func (c *Context) mountOpenFailure(err error, path, device string) error {
	var (
		open   *rms.ContainerOpenError
		notVol *rms.NotVolumeError
		busy   *rms.ContainerBusyError
	)

	switch {
	case errors.As(err, &busy):
		return vmserrors.New(vmserrors.MountContainerCodes["BUSY"], rms.QuoteHost(path))
	case errors.As(err, &open):
		return fileConditionMessage("MOUNT-F", "OPENIN", c.hostFileCondition(open.Err, path, false))
	case errors.As(err, &notVol):
		return mountFailure(vmserrors.MOUNT_BADHOMBLK)
	}

	return vmserrors.Wrap(vmserrors.SS_NOMOUNT, rms.ExplainOwn(err, false), device)
}

// mountedDiskOptions is the device record MOUNT makes for device, a disk
// with no record yet: of the well-known type whose size the container's
// volume has, with its geometry and its type's name as the media name
// (DVI$_MEDIA_NAME, which ALLOCATE/GENERIC looks for), or a plain disk
// for a container of another size.
func (c *Context) mountedDiskOptions(device string) iodev.DeviceOptions {
	opts := iodev.DeviceOptions{DevClass: iodev.DeviceClassDisk}

	if stats, mounted, err := c.Mounts.VolumeSpace(device); mounted && err == nil {
		if name, ok := iodev.DiskTypeForBlocks(stats.TotalBlocks); ok {
			if known, ok := iodev.DiskTypeOptions(name); ok {
				opts = known
				opts.MediaName = name
			}
		}
	}

	opts.DevChar = diskDevChar

	return opts
}

// diskDevChar is the DEVCHAR of a disk MOUNT makes, VMS 7.1's for its
// scratch volumes' RD53s with nothing mounted (%X1C454108:
// testdata/vol148's D02): random access, input and output, error
// logging, available, shareable, file-oriented, directory-structured,
// and RCT. $GETDVI adds DEV$M_MNT and DEV$M_ALL while they apply. A
// drive has RCT (a replacement and caching table, read from the pack)
// from its first mount on: VMS 7.1's drives never mounted since boot
// lacked it (testdata/mnt191's A02), and kept it after a DISMOUNT
// (vol148's D02), so an attached drive starts without it
// (attachedDiskOptions) and a mount gives it (mountInDrive), with the
// volume's size, which $GETDVI's MAXBLOCK gives only once RCT is there
// (Z01).
var diskDevChar = vmsdef.Symbols["DEV$M_RND"] | vmsdef.Symbols["DEV$M_ODV"] | vmsdef.Symbols["DEV$M_IDV"] |
	vmsdef.Symbols["DEV$M_ELG"] | vmsdef.Symbols["DEV$M_AVL"] | vmsdef.Symbols["DEV$M_SHR"] |
	vmsdef.Symbols["DEV$M_FOD"] | vmsdef.Symbols["DEV$M_RCT"] | vmsdef.Symbols["DEV$M_DIR"]

// devRCT is DEV$M_RCT.
var devRCT = vmsdef.Symbols["DEV$M_RCT"]

// defineVolumeName defines DISK$label for the volume just mounted on
// device, as VMS's MOUNT does, in the table its kind calls for
// (volumeNameTable). A label that isn't a usable name just goes without
// one; the mount itself has already succeeded.
func (c *Context) defineVolumeName(device string) {
	if name, ok := c.volumeLogicalName(device); ok {
		table := c.volumeNameTable(device)
		eqv := []lnm.Equivalence{{Value: "_" + device + ":", Attrs: lnm.AttrConcealed | lnm.AttrTerminal}}
		_, _ = c.Logicals.Define(table, name, volumeNameMode(table), 0, eqv)
	}
}

// defineJobVolumeName defines DISK$label, for the volume on device, in
// the caller's job's table: a MOUNT/SHARE that joins the volume
// (joinShared).
func (c *Context) defineJobVolumeName(device string) {
	table := c.Logicals.JobTableName
	if table == "" {
		return
	}

	if name, ok := c.volumeLogicalName(device); ok {
		eqv := []lnm.Equivalence{{Value: "_" + device + ":", Attrs: lnm.AttrConcealed | lnm.AttrTerminal}}
		_, _ = c.Logicals.Define(table, name, volumeNameMode(table), 0, eqv)
	}
}

// volumeNameMode is the access mode of a DISK$label name in table:
// executive in the system table, supervisor in a job's or group's, as
// VMS 7.1's MOUNT defined them (testdata/vol148's M01, M11, M12).
func volumeNameMode(table string) lnm.Mode {
	if table == lnm.SystemTableName {
		return lnm.Executive
	}

	return lnm.Supervisor
}

// volumeNameTable is the logical name table of the DISK$label name of
// the volume mounted on device (docs/planning/PHASE-148 - volumes among
// users.md, Decision 5): the system table for a system volume, the
// caller's group table for a group volume (the caller is of its group,
// as MOUNT/GROUP made it and DISMOUNT requires), and the caller's job
// table for a shared or private volume, so that every process of the
// job finds it, and it goes when the job does. The Dictionary names the
// process table for these; the job's is unconfirmed. A process without a
// group or job table (a test's) uses the system table.
func (c *Context) volumeNameTable(device string) string {
	o, _ := c.Mounts.Ownership(device)

	table := ""

	switch o.Kind {
	case rms.MountGroup:
		table = c.Logicals.GroupTableName
	case rms.MountShared, rms.MountPrivate:
		table = c.Logicals.JobTableName
	}

	if table == "" {
		return lnm.SystemTableName
	}

	return table
}

// MountCommand is the console's MOUNT command: Mount, then, when q.Log
// is true (no /NOLOG) and the console is verbose, VMS's message saying
// what was mounted where:
//
//	%MOUNT-I-MOUNTED, WORK mounted on _GOVAX$DUA0:
//
// /NOLOG silences only that message; a failed mount is still reported.
//
// A device given as a controller alone (MOUNT/CONTAINER="foo.dsk" DUA) is that
// controller's lowest unit with nothing mounted on it, and allocated to
// no other process (ResolveUnit), and the message names the unit chosen.
//
// # Kinds of volume
//
// q chooses the volume's kind (mountkind.go; docs/planning/PHASE-148 -
// volumes among users.md, Decision 3): /SYSTEM, a volume every process
// knows, needs SYSNAM; /GROUP, the caller's UIC group's, needs GRPNAM;
// /SHARE, and a private volume, need nothing. With none of them, a
// multiuser system's MOUNT makes a private volume, and a single-user
// session's a system one, needing SYSNAM, as it always has; /NOSHARE is
// private in both. Without SYSNAM or GRPNAM, MOUNT says
// %SYSTEM-F-NOPRIV. A private volume's device is allocated to the job
// (settleAllocation).
//
// MOUNT/SHARE of a device with a shareable volume on it already joins it
// (joinShared). Otherwise a device allocated to another process, as
// another job's private volume's is, is %SYSTEM-W-DEVALLOC, and one with
// a volume mounted %SYSTEM-F-DEVMOUNT.
//
// MOUNT mounts the volume in the drive (docs/planning/PHASE-191 -
// containers and devices.md): the container attached to it, by SYSMAN's
// CONTAINER ATTACH, the command line, or the configuration. Mounting it
// asks only VMS's privileges for the kind of volume. /CONTAINER puts a
// container in the drive for this mount, which needs OPER, and the
// container list or the host gate (mountContainer). STARTUP.COM's
// mounts, before INITIALIZE/MEMORY makes process 1, aren't checked, and
// make system volumes.
//
// The label is checked against the volume in the drive before it is
// mounted (INCVOLLABEL), and a missing one asked for at the terminal
// (askLabel). A drive with nothing in it is MEDOFL, or, with /ASSIST,
// the operators' (assist.go). A label that can't be one, as govax's
// MOUNT once took a container file there, gets a line naming /CONTAINER
// (containerHint). For an MD device, a RAM disk, the label names the
// volume, and there is no container (mountRAMDisk; docs/planning/
// PHASE-96 - RAM disk.md, Decision 6).
func (c *Context) MountCommand(req MountRequest) error {
	err := c.mountCommand(req)

	// An operator-assisted mount a Ctrl/Y ended leaves $STATUS as it was
	// (testdata/mnt191's F01 and G01).
	if errors.Is(err, errMountCanceled) {
		if c.KeepStatus != nil {
			c.KeepStatus()
		}

		return nil
	}

	return c.normalStatus(err)
}

// MountRequest is a MOUNT command: VMS's parameters, the device, the
// volume label, and a logical name for the volume (docs/planning/
// PHASE-191 - containers and devices.md, Decision 2), and the
// qualifiers.
type MountRequest struct {
	Device, Label, LogicalName string
	Qualifiers                 MountQualifiers
}

// normalStatus makes $STATUS SS$_NORMAL when err is nil: VMS 7.1's
// MOUNT, DISMOUNT, ALLOCATE, and DEALLOCATE left it so
// (testdata/vol148), rather than DCL's CLI$_NORMAL. It returns err.
func (c *Context) normalStatus(err error) error {
	if err == nil && c.SetStatus != nil {
		c.SetStatus(ssNormal)
	}

	return err
}

// MountVolume is the mount engine (docs/planning/PHASE-193 - mount
// services.md, Decision 2): MountCommand's work, which $MOUNT calls too,
// without what is the command's own ($STATUS, and a Ctrl/Y's end of an
// assisted mount). A service's Context (Service true) asks nothing: a
// drive's mount with no label is MOUNT's BADPARAM, as $MOUNT without
// MNT$_VOLNAM is.
func (c *Context) MountVolume(req MountRequest) error { return c.mountCommand(req) }

// MountNeedsLabel reports whether a $MOUNT of device must name the
// volume's label: a mount from a disk drive the system has, which isn't
// a RAM disk, or from a tape drive (unless the mount is foreign, which
// $MOUNT's item check knows). A RAM disk's label is its DEFINE/DEVICE label or its
// unit's name when none is given (mountRAMDisk), a govax device VMS
// hasn't. A device that isn't there, or isn't a disk, gets its own
// refusal (NOSUCHDEV, NOTFILEDEV, ...) rather than BADPARAM
// (unconfirmed: VMS 7.1's probe gave no case of both), and VMOUNT.EXE
// asks for a label by the same rule.
func (c *Context) MountNeedsLabel(device string) bool {
	physical, err := c.mountDevice(c.ResolveUnit(device))
	if err != nil || !deviceNameValid(physical) {
		return false
	}

	if _, ramDisk := RAMDiskName(physical); ramDisk {
		return false
	}

	if _, tape := c.tapeDrive(physical); tape {
		return true
	}

	return c.driveExists(physical) && !c.notDisk(physical)
}

// mountCommand is MountCommand's work.
func (c *Context) mountCommand(req MountRequest) error {
	q := req.Qualifiers
	anyLabel := q.overrides("IDENTIFICATION")

	// /OVERRIDE=IDENTIFICATION mounts a private volume only (the probe's
	// D04 to D07).
	if anyLabel && (q.System || q.Group || q.Share) {
		return mountFailure(vmserrors.MOUNT_CONFQUAL)
	}

	kind := c.mountKind(q)

	if err := c.mountPrivilege(kind); err != nil {
		return err
	}

	if q.Processor {
		if err := c.operPrivilege("MOUNT/PROCESSOR", vmserrors.MOUNT_NOOPER); err != nil {
			return err
		}
	}

	device := c.ResolveUnit(req.Device)

	// A name that isn't a device's is MOUNT's IVDEVNAM, and one that can't
	// be a device's MOUNT's NOSUCHDEV (deviceNameValid).
	physical, err := c.mountDevice(device)
	if err != nil {
		var cond vmserrors.ConditionError
		if errors.As(err, &cond) && cond.Status == ssIvDevNam {
			return mountFailure(vmserrors.MOUNT_IVDEVNAM)
		}

		if errors.Is(err, vmserrors.New(vmserrors.SS_NONLOCAL)) {
			return mountFailure(vmserrors.MOUNT_NONLOCAL)
		}

		return err
	}

	// A tape drive's mount (tapemount.go).
	if d, tape := c.tapeDrive(physical); tape {
		label, logical := strings.TrimRight(req.Label, " "), req.LogicalName

		// A tape is the job's own unless MOUNT says otherwise, in a
		// single-user session too, as a foreign one is (mountKind).
		if kind == rms.MountSystem && !q.System && c.RTL != nil {
			kind = rms.MountPrivate
		}

		// A labeled tape's mount needs a label, as a disk's does
		// (mountFromDrive), unless /OVERRIDE=IDENTIFICATION.
		if label == "" && !q.Foreign && !anyLabel {
			if c.Service {
				return mountFailure(vmserrors.MOUNT_BADPARAM)
			}

			asked, name, ok, err := c.askLabel(logical)
			if err != nil || !ok {
				return err
			}

			label, logical = asked, name
		}

		err := c.mountTape(d, physical, label, logical, q, kind)

		return c.waitForReel(d, physical, label, logical, q, kind, err,
			&corevms.VaultNeed{Kind: corevms.VaultMount, Device: physical, Label: label})
	}

	// A device the system has that holds no volume: NOTFILEDEV for a
	// terminal, and DEVALLOC for NL:, as VMS 7.1's $MOUNT returned them
	// (testdata/mnt193's D cases).
	if c.notDisk(physical) {
		if strings.HasPrefix(physical, "NL") {
			return mountFailure(vmserrors.MOUNT_DEVALLOC)
		}

		return mountFailure(vmserrors.MOUNT_NOTFILEDEV)
	}

	if !deviceNameValid(physical) {
		return mountFailure(vmserrors.MOUNT_NOSUCHDEV)
	}

	// The label as typed, its trailing blanks dropped: a label is
	// blank-padded to 12 characters (the probe's B07).
	label := strings.TrimRight(req.Label, " ")

	// A volume in the drive, the usual case; then /CONTAINER, and a RAM
	// disk.
	_, ramDisk := RAMDiskName(physical)
	if q.Container == "" && !ramDisk {
		return c.mountFromDrive(physical, label, req.LogicalName, anyLabel, q, kind)
	}

	// A /SHARE that joins a volume mounted there already: the label, or
	// else /CONTAINER's container, must name it.
	if q.Share {
		name := label
		if name == "" {
			name = q.Container
		}

		if joined, err := c.joinShared(physical, name, req.LogicalName, q.Log); joined {
			return err
		}

		if joined, err := c.joinSharedLabel(physical, label, req.LogicalName, anyLabel, q.Log); joined {
			return err
		}
	}

	if err := c.driveRefusal(physical, label, kind); err != nil {
		return err
	}

	if q.OperItems {
		if err := c.operPrivilege("MOUNT/OPER_ITEMS", vmserrors.MOUNT_NOPRIV); err != nil {
			return err
		}
	}

	o := c.mountOwnership(kind, physical)

	if q.Container != "" {
		return c.mountContainer(physical, label, req.LogicalName, q, o)
	}

	if unit, ok := RAMDiskName(physical); ok {
		// A RAM disk's volume is the device's memory, never mounted
		// foreign (govax's own; RAM disks are).
		if q.Foreign {
			return mountFailure(vmserrors.MOUNT_ILLOPT)
		}

		if err := c.mayOverride(q, o.Kind, nil); err != nil {
			return err
		}

		if anyLabel {
			label = ""
		}

		if err := c.mountRAMDisk(unit, label, q.Write, q.Log, o); err != nil {
			return err
		}

		c.settleAllocation(physical, o)
		c.Mounts.SetVolumeHome(physical, q.Owner, q.HasOwner, q.Protection, q.HasProtection)
		c.defineMountName(physical, req.LogicalName)
		c.countMount()
		c.raiseMountAlarm(physical, q)

		return nil
	}

	return nil
}

// mountFromDrive mounts the volume that physical's drive holds, the
// label asked for at the terminal when none is given (askLabel), as VMS
// asks before MOUNT runs. A mount that fails for want of the volume asks
// the operators for it, unless /NOASSIST (assistedMount).
func (c *Context) mountFromDrive(physical, label, logical string, anyLabel bool, q MountQualifiers, kind rms.MountKind) error {
	// A foreign mount asks for no label (foreigndisk.go).
	if label == "" && !anyLabel && !q.Foreign {
		// A service's mount names no label for a drive the system
		// hasn't: the drive's NOSUCHDEV, as VMOUNT.EXE asks for a label
		// only for a drive there is (MountNeedsLabel).
		if c.Service {
			if !c.driveExists(physical) {
				return mountFailure(vmserrors.MOUNT_NOSUCHDEV)
			}

			return mountFailure(vmserrors.MOUNT_BADPARAM)
		}

		asked, name, ok, err := c.askLabel(logical)
		if err != nil || !ok {
			return err
		}

		label, logical = asked, name
	}

	if !c.driveExists(physical) {
		return mountFailure(vmserrors.MOUNT_NOSUCHDEV)
	}

	err := c.mountDrive(physical, label, logical, anyLabel, q, kind)

	switch {
	case err == nil:
		return nil
	case notALabel(label) && !c.Service:
		// What govax's MOUNT once took for a container file: VMS's
		// refusal, with no operator asked, and a line naming /CONTAINER.
		return containerHint(err)
	case !q.Assist:
		return err
	}

	return c.assistedMount(physical, label, logical, anyLabel, q, kind, err)
}

// mountDrive is one try at mounting the volume in physical's drive:
// joining a shareable volume mounted there (/SHARE), else the refusals
// (another job's device, a volume mounted already), an empty drive
// (MEDOFL), and mountInDrive.
func (c *Context) mountDrive(physical, label, logical string, anyLabel bool, q MountQualifiers, kind rms.MountKind) error {
	if q.Share {
		if joined, err := c.joinShared(physical, label, logical, q.Log); joined {
			return err
		}

		if joined, err := c.joinSharedLabel(physical, label, logical, anyLabel, q.Log); joined {
			return err
		}
	}

	if err := c.driveRefusal(physical, label, kind); err != nil {
		return err
	}

	// A new mount needs read or control access to the drive, under its
	// protection (Decision 17), as VMS 7.1 refused TESTER's
	// (testdata/mnt191's O01); a /SHARE that joins one doesn't (above).
	if err := c.mayUseDevice(physical, vmserrors.MOUNT_NOPRIV); err != nil {
		return err
	}

	// $MOUNT's OPER items, after the drive's protection and before its
	// medium (testdata/mnt193's D08).
	if q.OperItems {
		if err := c.operPrivilege("MOUNT/OPER_ITEMS", vmserrors.MOUNT_NOPRIV); err != nil {
			return err
		}
	}

	o := c.mountOwnership(kind, physical)

	if _, attached := c.Mounts.AttachmentOf(physical); !attached {
		return mountFailure(vmserrors.MOUNT_MEDOFL)
	}

	if q.Foreign {
		return c.mountForeignDisk(physical, label, logical, q, o)
	}

	return c.mountInDrive(physical, label, logical, anyLabel, q, o)
}

// mountInDrive mounts the volume in physical's drive, which holds a
// container: label checked against it unless anyLabel, the /OVERRIDE
// keywords' privilege, then the mount, its device, and its names.
func (c *Context) mountInDrive(physical, label, logical string, anyLabel bool, q MountQualifiers, o rms.Ownership) error {
	// The volume's identity, read from its home block before anything is
	// mounted. A container whose home block can't be read that way is
	// left to the mount itself, which says why (BADHOMBLK and the rest),
	// and its label checked once it is mounted.
	id, known := c.Mounts.AttachedIdentity(physical)

	// A mount that has read the pack gives its drive RCT, whatever it
	// finds: VMS 7.1's drive had it after a $MOUNT refused with
	// INCVOLLABEL, and not after one refused before the read
	// (testdata/mnt193's C05 and C06).
	if known {
		c.driveRead(physical)
	}

	if known && !anyLabel && strings.TrimRight(id.Label, " ") != label {
		return incorrectLabel(id)
	}

	if err := c.mayOverride(q, o.Kind, ifKnown(id, known)); err != nil {
		return err
	}

	// A label that a volume of the same domain has already is refused
	// (labelTaken), before the mount when the label is known.
	if known {
		if err := c.labelTaken(id.Label, o, physical); err != nil {
			return err
		}
	}

	a, _ := c.Mounts.AttachmentOf(physical)

	if err := c.Mounts.MountAttachedAs(physical, q.Write, o); err != nil {
		return c.mountOpenFailure(err, a.Path, physical)
	}

	if !known {
		have, _ := c.Mounts.VolumeLabel(physical)

		if !anyLabel && strings.TrimRight(have, " ") != label {
			_ = c.Mounts.Dismount(physical)

			return incorrectLabel(rms.VolumeIdentity{Label: fmt.Sprintf("%-12.12s", have), Owner: strings.Repeat(" ", 12),
				Format: strings.Repeat(" ", 12)})
		}

		if err := c.labelTaken(have, o, physical); err != nil {
			_ = c.Mounts.Dismount(physical)

			return err
		}
	}

	c.driveMounted(physical)
	c.defineVolumeName(physical)

	return c.mounted(physical, logical, q, o, a.WriteLocked && q.Write)
}

// labelTaken refuses a mount, of ownership o on physical, of a volume
// whose label a mounted volume of the same domain has: VMS's
// %MOUNT-F-VOLALRMNT. A disk's label must be unique within a domain (the
// system's volumes, a group's, the shared ones: rms's SameLabel), since
// MOUNT names the volume DISK$label there. A private volume may have any
// label, so plain MOUNT in a session, or /NOSHARE, mounts a second pack
// of a label; /OVERRIDE=IDENTIFICATION mounts privately too.
func (c *Context) labelTaken(label string, o rms.Ownership, physical string) error {
	if _, taken := c.Mounts.SameLabel(label, o, physical); taken {
		return mountFailure(vmserrors.MOUNT_VOLALRMNT)
	}

	return nil
}

// driveRead gives physical's drive, whose pack a mount has read, the RCT
// a drive learns then (diskDevChar), if the drive has a device.
func (c *Context) driveRead(physical string) {
	if d, found := c.Devices.Find(physical); found {
		d.DevChar |= devRCT
	}
}

// driveMounted gives physical's drive, whose volume was just mounted,
// its device if it has none, or what a drive learns at its first mount,
// its RCT and its size (diskDevChar).
func (c *Context) driveMounted(physical string) {
	d, found := c.Devices.Find(physical)
	if !found {
		c.Devices.Define(physical, c.mountedDiskOptions(physical))

		return
	}

	d.DevChar |= devRCT

	if stats, mounted, err := c.Mounts.VolumeSpace(physical); mounted && err == nil {
		d.MaxBlock = stats.TotalBlocks
	}
}

// AttachStanding is --attach and --attach-nowrite (docs/planning/
// PHASE-191 - containers and devices.md, Decision 9): the container at
// path put in device's drive as a standing attachment, quietly, nothing
// checked but the drive and the file, write-locked unless write asks
// (and the file allows), and nothing mounted, as simh's attach puts a
// pack in a drive. A refusal is MOUNT's message, as MOUNT/CONTAINER's.
// create is --attach-create's: a tape drive's reel made, empty, if its
// file doesn't exist.
func (c *Context) AttachStanding(device, path string, write, create bool) error {
	return c.AttachStandingWith(device, path, StandingAttach{Write: write, Create: create})
}

// StandingAttach is a command line attach's choices: for writing,
// creating a reel that doesn't exist, and stepping (--attach-step,
// docs/planning/PHASE-203 - tapes milestone.md, Decision 3).
type StandingAttach struct {
	Write, Create, Step bool
}

// AttachStandingWith is AttachStanding with o's choices.
func (c *Context) AttachStandingWith(device, path string, o StandingAttach) error {
	req := ContainerRequest{Device: device, Name: path, WriteLocked: !o.Write, Kind: rms.AttachStanding, Trusted: true,
		Create: o.Create, Step: o.Step}
	if _, err := c.AttachContainer(req); err != nil {
		return c.mountContainerFailure(err)
	}

	return nil
}

// MountStanding is Mount for the command line's and the configuration's
// containers (--mount, the default volume, the system volume;
// docs/planning/PHASE-191 - containers and devices.md, Decision 9): the
// container is put in the drive as a standing attachment, which DISMOUNT
// leaves there, unless it is there already, quietly and with nothing
// checked but the drive and the file (ContainerRequest.Trusted), then
// its volume is mounted, for writing when write asks and the file
// allows. It reports whether the volume was mounted for writing. A mount
// that fails takes out the container it attached.
func (c *Context) MountStanding(device, path string, write bool) (writable bool, err error) {
	return c.mountStanding(device, path, write, false)
}

// mountStanding is MountStanding; besideWriter mounts the volume
// read-only although another session writes it (the system volume's).
func (c *Context) mountStanding(device, path string, write, besideWriter bool) (writable bool, err error) {
	physical, err := c.mountDevice(device)
	if err != nil {
		return false, err
	}

	if _, mounted := c.Mounts.Lookup(physical); mounted {
		return false, mountFailure(vmserrors.MOUNT_DEVMOUNT)
	}

	attached := false

	if _, ok := c.Mounts.AttachmentOf(physical); !ok {
		req := ContainerRequest{Device: physical, Name: path, WriteLocked: !write, Kind: rms.AttachStanding, Trusted: true,
			BesideWriter: besideWriter}
		if _, err := c.AttachContainer(req); err != nil {
			return false, c.mountContainerFailure(err)
		}

		attached = true
	}

	a, _ := c.Mounts.AttachmentOf(physical)

	if err := c.mountAs(physical, path, write && !a.WriteLocked, rms.Ownership{}); err != nil {
		if attached {
			_ = c.Mounts.Detach(physical)
		}

		return false, err
	}

	c.driveMounted(physical)

	return write && !a.WriteLocked, nil
}

// ifKnown is &id when known, else nil.
func ifKnown(id rms.VolumeIdentity, known bool) *rms.VolumeIdentity {
	if !known {
		return nil
	}

	return &id
}

// mountContainer is MOUNT/CONTAINER: the container attached to
// physical's drive for this mount (AttachContainer: OPER, and the
// container list or the host gate; a drive that holds one refused), then
// its volume mounted, the label checked only when one is given
// (docs/planning/PHASE-191 - containers and devices.md, Decision 3 and
// Question 1). A failed mount takes the container out again.
func (c *Context) mountContainer(physical, label, logical string, q MountQualifiers, o rms.Ownership) error {
	// The drive's protection is asked once OPER is known to be there, and
	// before the container is put in the drive, so that a refused mount
	// leaves the operators nothing to hear of (Decision 17).
	if c.mayOperate(physical) == nil {
		if err := c.mayUseDevice(physical, vmserrors.MOUNT_NOPRIV); err != nil {
			return err
		}
	}

	// /NOWRITE write-locks the drive for this mount, so that other
	// sessions may read the container too.
	if _, err := c.AttachContainer(ContainerRequest{Device: physical, Name: q.Container, WriteLocked: !q.Write,
		Kind: rms.AttachForMount}); err != nil {
		return c.mountContainerFailure(err)
	}

	anyLabel := label == "" || q.overrides("IDENTIFICATION")

	// A container mounted foreign (foreigndisk.go) goes with its mount.
	if q.Foreign {
		err := c.mountForeignDisk(physical, label, logical, q, o)
		if _, mounted := c.Mounts.ForeignDiskMounted(physical); err != nil && !mounted {
			_ = c.Mounts.Detach(physical)
		}

		return err
	}

	if err := c.mountInDrive(physical, label, logical, anyLabel, q, o); err != nil {
		if _, mounted := c.Mounts.Lookup(physical); !mounted {
			_ = c.Mounts.Detach(physical)
		}

		return err
	}

	return nil
}

// mountContainerFailure is a refusal of AttachContainer as MOUNT gives
// it: the container message under MOUNT's facility, with its second
// lines, or a system condition (the host gate's NOPRIV) under MOUNT's,
// as VMS's MOUNT gives one.
func (c *Context) mountContainerFailure(err error) error {
	m, ok := c.ExplainContainer(err)
	if !ok {
		return err
	}

	var head string

	status := m.Status

	if m.Ident != "" {
		status = vmserrors.MountContainerCodes[m.Ident]
		args := make([]any, len(m.Args))

		for i, a := range m.Args {
			args[i] = a
		}

		head = vmserrors.New(status, args...).Error()
	} else {
		if status == ssNOPRIV {
			status = vmserrors.MOUNT_NOPRIV
		}

		head = vmserrors.New(status).Error()
		if _, own := vmserrors.Messages[status]; !own {
			head = ConditionLine(status)[1:]
		}
	}

	text := head
	for _, line := range m.Lines {
		text += "\n" + line
	}

	return vmserrors.ConditionError{Status: status | stsInhibitMsg, Text: text}
}

// mounted finishes a mount of the volume on physical: the logical name
// given, the private volume's allocation, the disk quotas, and the
// MOUNTED message (after WRITELOCK when the drive is write-locked and
// /WRITE was asked for).
func (c *Context) mounted(physical, logical string, q MountQualifiers, o rms.Ownership, writeLocked bool) error {
	c.defineMountName(physical, logical)
	c.settleAllocation(physical, o)
	c.Mounts.SetVolumeHome(physical, q.Owner, q.HasOwner, q.Protection, q.HasProtection)
	c.mountQuotas(physical, q)
	c.countMount()
	c.raiseMountAlarm(physical, q)

	if q.Log {
		c.reportMounted(physical, writeLocked)
	}

	return nil
}

// countMount counts a volume the process has mounted, for its
// accounting's "Mounted volumes".
func (c *Context) countMount() {
	if c.RTL != nil && c.RTL.Process != nil {
		c.RTL.Process.VolumesMounted++
	}
}

// mayOverride checks what of q needs VOLPRO or the volume's ownership:
// the /OVERRIDE keywords that do (volproOverrides), and /QUOTA,
// /NOQUOTA, or an owner or protection for the mount ($MOUNT's MNT$_OWNER
// and MNT$_VPROT), of a volume of kind others share, system, group, or
// shared (docs/planning/PHASE-191 - containers and devices.md, Decision
// 7). A private mount asks nothing: VMS 7.1 let TESTER mount SCR191
// privately with NODISKQ, DISKQ, OWNER, VPROT, and OVR_LOCK, neither
// holding VOLPRO nor owning the volume, the world without control access
// to it (testdata/mnt193b's V01, and mnt193's O02 for the quotas); the
// other overrides V01 didn't try are taken to be the same (unconfirmed).
// It is nil when nothing needs it, the process's UIC is the owner's in
// id, or the process holds VOLPRO, else MOUNT's NOPRIV. A nil id (a RAM
// disk, whose owner isn't known before it is mounted) asks for VOLPRO
// alone.
func (c *Context) mayOverride(q MountQualifiers, kind rms.MountKind, id *rms.VolumeIdentity) error {
	wanted := q.Quota || q.NoQuota || q.HasOwner || q.HasProtection

	for _, k := range volproOverrides {
		wanted = wanted || q.overrides(k)
	}

	wanted = wanted && kind != rms.MountPrivate

	if !wanted || c.RTL == nil {
		return nil
	}

	if id != nil && c.processUIC() == id.OwnerUIC {
		return nil
	}

	if c.RTL.CommandPrivilege("MOUNT/OVERRIDE") != 0 {
		return mountFailure(vmserrors.MOUNT_NOPRIV)
	}

	return nil
}

// incorrectLabel is MOUNT's refusal of a volume whose label isn't the
// one given: INCVOLLABEL, and under it VOLIDENT, the volume in the
// drive, as VMS 7.1 gave them (the probe's B03):
//
//	%MOUNT-F-INCVOLLABEL, incorrect volume label
//	-MOUNT-I-VOLIDENT, label = 'SCR191      ', owner = '            ', format = 'DECFILE11B  '
func incorrectLabel(id rms.VolumeIdentity) error {
	head := vmserrors.New(vmserrors.MOUNT_INCVOLLABEL).Error()
	ident := vmserrors.New(vmserrors.MOUNT_VOLIDENT, id.Label, id.Owner, id.Format).Error()

	return vmserrors.ConditionError{
		Status: vmserrors.MOUNT_INCVOLLABEL | stsInhibitMsg,
		Text:   head + "\n-" + ident,
	}
}

// notALabel reports whether label, MOUNT's second parameter, can't be a
// volume's label as govax writes one, and looks like the container file
// govax's MOUNT once took there (docs/planning/PHASE-191 - containers and
// devices.md, Decision 13): longer than 12 characters, or with a ".",
// "/", "\\", "[", or ":" in it.
func notALabel(label string) bool {
	return len(label) > 12 || strings.ContainsAny(label, "./\\[:")
}

// containerHint is err, MOUNT's refusal of a label that is notALabel,
// with a line saying how a container file is mounted.
func containerHint(err error) error {
	const hint = "\n-GOVAX-I-REASON, a container file is named by /CONTAINER: MOUNT/CONTAINER=\"file\" device"

	var cond vmserrors.ConditionError
	if errors.As(err, &cond) {
		cond.Text += hint

		return cond
	}

	return err
}

// askLabel asks for MOUNT's label at the terminal, again while the reply
// is empty, then for a logical name unless logical was given (an empty
// reply giving none), as VMS 7.1's MOUNT asked (the probe's B08 and
// B10): "_Label: " and "_Log name: ". ok is false when Ctrl/Z ends a
// prompt, which drops the command with $STATUS SS$_NORMAL, shown, as DCL
// does. With no terminal to ask, the parameter is missing:
// %DCL-W-INSFPRM (the probe's B09).
func (c *Context) askLabel(logical string) (label, name string, ok bool, err error) {
	if c.AskParameter == nil {
		return "", "", false, vmserrors.New(vmserrors.CLI_INSFPRM)
	}

	canceled := func() (string, string, bool, error) {
		if c.SetStatus != nil {
			c.SetStatus(ssNormal | stsInhibitMsg)
		}

		return "", "", false, nil
	}

	for label == "" {
		reply, more := c.AskParameter("_Label: ")
		if !more {
			return canceled()
		}

		label = strings.TrimRight(parameterText(strings.TrimSpace(reply)), " ")
	}

	if logical != "" {
		return label, logical, true, nil
	}

	reply, more := c.AskParameter("_Log name: ")
	if !more {
		return canceled()
	}

	if reply = strings.TrimSpace(reply); reply != "" {
		name = strings.ToUpper(reply)
	}

	return label, name, true, nil
}

// defineMountName defines name, MOUNT's third parameter, for the volume
// just mounted on physical, beside its DISK$label name: in the same
// table, in the same mode, translating to the device the same way (the
// probe's C01 to C04), and records it so that DISMOUNT deletes it. ""
// defines none.
func (c *Context) defineMountName(physical, name string) {
	name = strings.ToUpper(strings.TrimSpace(name))
	if name == "" || c.Logicals == nil {
		return
	}

	table := c.volumeNameTable(physical)
	eqv := []lnm.Equivalence{{Value: "_" + physical + ":", Attrs: lnm.AttrConcealed | lnm.AttrTerminal}}

	if _, err := c.Logicals.Define(table, name, volumeNameMode(table), 0, eqv); err != nil {
		return
	}

	c.Mounts.SetMountName(physical, c.mountNameJob(physical), name)
}

// mountNameJob is the job a logical name MOUNT defines for the volume on
// physical is recorded for: the caller's job for a shared or private
// volume (its job table's), 0 for a system or group volume.
func (c *Context) mountNameJob(physical string) uint32 {
	o, _ := c.Mounts.Ownership(physical)
	if c.RTL == nil || o.Kind == rms.MountSystem || o.Kind == rms.MountGroup {
		return 0
	}

	return c.RTL.JobMaster()
}

// mountQuotas settles the disk quotas of the volume just mounted on
// device (docs/planning/PHASE-164 - disk quotas.md, Decision 5). The
// mount turned them on if the volume has a quota file; /NOQUOTA turns
// them off again, for this mount (VOLPRO or the volume's ownership for a
// volume others share, mayOverride). /QUOTA on a volume without a quota file is VMS 7.1's
// warning, QUOTAFNF over SS$_NOSUCHFILE, and the mount stands
// (testdata/dq164's D0A).
func (c *Context) mountQuotas(device string, q MountQualifiers) {
	switch {
	case q.NoQuota:
		_ = c.Mounts.DisableQuotas(device)
	case q.Quota && !c.Mounts.QuotasOn(device):
		c.Printf("%%%s\n", vmserrors.Wrap(vmserrors.MOUNT_QUOTAFNF, vmserrors.New(ssNoSuchFile)))
	}
}

// parameterText is a reply to a parameter prompt as the grammar reads a
// $string parameter typed on the line: a quoted string without its quotes
// (and "" in it one "), anything else uppercased.
func parameterText(reply string) string {
	if len(reply) >= 2 && reply[0] == '"' && reply[len(reply)-1] == '"' {
		return strings.ReplaceAll(reply[1:len(reply)-1], `""`, `"`)
	}

	return strings.ToUpper(reply)
}

// reportMounted shows, when the console is verbose, the MOUNTED message
// for the volume mounted on device (a name Mount accepted, so its
// translation can't fail), preceded by WRITELOCK when writeLocked says
// the volume could only be mounted read-only.
func (c *Context) reportMounted(device string, writeLocked bool) {
	physical, err := c.mountDevice(device)
	if err != nil {
		return
	}

	label, _ := c.Mounts.VolumeLabel(physical)
	label = strings.ToUpper(strings.TrimSpace(label))

	if writeLocked {
		c.info(vmserrors.New(vmserrors.MOUNT_WRITELOCK))
	}

	// The device by its full name, with the node (testdata/mnt191's B01).
	c.info(vmserrors.New(vmserrors.MOUNT_MOUNTED, label, c.driveName(physical)))
}

// mountDevice translates a MOUNT/DISMOUNT device argument into the
// physical device it names.
func (c *Context) mountDevice(text string) (string, error) {
	// A device on another node ("DUA2::X") is no device of this system's:
	// VMS 7.1's $MOUNT and $DISMOU said NONLOCAL (testdata/mnt193's D and
	// H cases).
	if strings.Contains(text, "::") {
		return "", vmserrors.New(vmserrors.SS_NONLOCAL)
	}

	device, err := rms.PhysicalDevice(c.Logicals, text)
	if err != nil {
		if lnmErr := logicalNameFailure(err); lnmErr != nil {
			return "", lnmErr
		}

		return "", statusFailure(ssIvDevNam)
	}

	return device, nil
}

// volumeLogicalName returns DISK$label for the volume mounted on device,
// or false when it has no label.
func (c *Context) volumeLogicalName(device string) (string, bool) {
	label, ok := c.Mounts.VolumeLabel(device)
	label = strings.TrimSpace(label)

	if !ok || label == "" {
		return "", false
	}

	return "DISK$" + strings.ToUpper(label), true
}

// commandPrivilege asks the privilege gate about one of govax's own
// commands (corevms.Environment.CommandPrivilege): nil, or the refusal's
// status as the command's error. Without a process (before
// INITIALIZE/MEMORY) there's nothing to ask, and nothing is refused.
func (c *Context) commandPrivilege(command string) error {
	if c.RTL == nil {
		return nil
	}

	if st := c.RTL.CommandPrivilege(command); st != 0 {
		// A status govax has no message of its own for (SS$_NOSYSNAM)
		// takes VMS's.
		if _, own := vmserrors.Messages[st]; !own {
			return statusFailure(st)
		}

		return vmserrors.New(st)
	}

	return nil
}

// hostCommandPrivilege asks the gate about a command that reaches a host
// file of its own, a container file (corevms.Environment.HostCommandAllowed;
// docs/planning/PHASE-97 - host file access.md, Decision 2): nil, or
// %SYSTEM-F-NOPRIV when vax.sysprv.host is on and the process lacks
// SYSPRV. Without a process nothing is refused.
func (c *Context) hostCommandPrivilege() error {
	if c.RTL == nil {
		return nil
	}

	if st := c.RTL.HostCommandAllowed(); st != 0 {
		return vmserrors.New(st)
	}

	return nil
}

// DismountCommand is the console's DISMOUNT command. It takes away one
// mount of the volume (docs/planning/PHASE-148 - volumes among users.md,
// Decision 6, as VMS 7.1 settled it: the phase doc's A.9):
//
//   - if the caller's job has mounted the volume, one of its mounts
//     (leaveVolume): a private volume, a shared one, or its MOUNT/SHARE
//     of a group or system volume, which needs no privilege;
//   - otherwise, a system volume's own /SYSTEM mount, with SYSNAM
//     (%SYSTEM-F-NOSYSNAM without), or a group volume's /GROUP mount,
//     with GRPNAM and the caller of its group (dropBase);
//   - otherwise nothing: a shared volume the job hasn't mounted, or
//     another job's private volume to a process with SHARE privilege, is
//     %DISM-W-CANNOTDMT and %SYSTEM-F-DEVNOTMOUNT; another job's private
//     volume to one without SHARE is %SYSTEM-W-DEVALLOC.
//
// The volume is dismounted when no mount is left. Before
// INITIALIZE/MEMORY there is no process to ask about, and any volume is
// dismounted.
//
// With abort (/ABORT), every mount of the volume goes at once, as the
// Dictionary says, for a caller that may take one away: a system volume
// needs SYSNAM even when the job has a mount of its own (VMS 7.1 refused
// TESTER with %SYSTEM-F-NOSYSNAM: testdata/vol148's K08), and a group
// volume GRPNAM (unconfirmed).
//
// A DISMOUNT that succeeds raises the volume's dismount alarm
// (volumealarm.go); noUnload is /NOUNLOAD, which the alarm names, and
// overrideChecks /OVERRIDE=CHECKS (DismountVolume).
func (c *Context) DismountCommand(device string, abort, noUnload, overrideChecks bool) error {
	return c.normalStatus(c.DismountVolume(device, abort, noUnload, overrideChecks))
}

// DismountVolume is the mount engine's dismount (docs/planning/PHASE-193
// - mount services.md, Decision 2): DismountCommand's work, which $DISMOU
// calls too, without what is the command's own ($STATUS). overrideChecks
// is DMT$M_OVR_CHECKS (DISMOUNT/OVERRIDE=CHECKS): a volume with files
// open, or images installed from it, is marked for dismount instead of
// refused (Decision 9). A volume marked is a dismount too, for the alarm.
func (c *Context) DismountVolume(device string, abort, noUnload, overrideChecks bool) error {
	var (
		volume  corevms.VolumeAlarm
		mounted bool
	)

	keep := noUnload

	if physical, err := c.mountDevice(device); err == nil {
		volume, mounted = c.mountedVolumeOn(physical)

		if state, ok := c.Mounts.MountState(physical); ok && state.NoUnload {
			keep = true
		}
	}

	c.overrideChecks, c.noUnload, c.unload = overrideChecks, noUnload, !keep
	defer func() { c.unload = false }()

	err := c.dismountCommand(device, abort)

	var marked markedForDismount
	if (err == nil || errors.As(err, &marked)) && mounted {
		volume.Flags = dismountFlags(abort, noUnload)
		c.RTL.RaiseVolumeAlarm(true, volume)
	}

	return err
}

// dismountCommand is DismountCommand's work.
func (c *Context) dismountCommand(device string, abort bool) error {
	if c.RTL == nil {
		return c.Dismount(device)
	}

	// A volume marked for dismount has no mounts left to take away: any
	// dismount of it, ABORT and OVR_CHECKS too, is DEVNOTMOUNT, with no
	// message of DISMOUNT's (testdata/mnt193b's K01).
	if physical, err := c.mountDevice(device); err == nil && c.Mounts.MarkedForDismount(physical) {
		return vmserrors.New(vmserrors.SS_DEVNOTMOUNT)
	}

	// A tape drive's dismount (tapemount.go), /ABORT or not.
	if physical, err := c.mountDevice(device); err == nil {
		if d, tape := c.tapeDrive(physical); tape {
			return c.dismountTape(d, physical, c.noUnload)
		}
	}

	// A disk mounted foreign (foreigndisk.go), /ABORT or not.
	if physical, err := c.mountDevice(device); err == nil {
		if _, foreign := c.Mounts.ForeignDiskMounted(physical); foreign {
			return c.dismountForeignDisk(physical)
		}
	}

	if abort {
		return c.abortVolume(device)
	}

	physical, err := c.mountDevice(device)
	if err != nil {
		return err
	}

	o, mounted := c.Mounts.Ownership(physical)
	if !mounted {
		return c.notMounted(physical)
	}

	if o.MountsBy(c.RTL.JobMaster()) > 0 {
		return c.leaveVolume(physical, o)
	}

	switch o.Kind {
	case rms.MountPrivate:
		if !c.RTL.MayShareDevice() {
			return vmserrors.New(vmserrors.SS_DEVALLOC)
		}
	case rms.MountGroup:
		if err := c.groupVolumePrivilege(o); err != nil {
			return err
		}

		if !o.BaseGone {
			return c.dropBase(physical, o)
		}
	case rms.MountSystem:
		if err := c.commandPrivilege("DISMOUNT/SYSTEM"); err != nil {
			return err
		}

		if !o.BaseGone {
			return c.dropBase(physical, o)
		}
	}

	return c.cannotDismount(physical)
}

// abortVolume is DISMOUNT/ABORT of device: the volume's every mount goes,
// if the caller may take it: with SYSNAM for a system volume, GRPNAM for
// its own group's volume and SYSNAM for another's (groupVolumePrivilege),
// and for a shared or private volume a mount of the job's own; else
// another's private volume is DEVALLOC, and another's shared volume
// needs VOLPRO or the volume's ownership, NOVOLPRO without (VMS 7.1:
// testdata/mnt193's H cases). Files open, and images installed, refuse
// it as they refuse any dismount that ends a volume (endingChecks).
func (c *Context) abortVolume(device string) error {
	physical, err := c.mountDevice(device)
	if err != nil {
		return err
	}

	o, mounted := c.Mounts.Ownership(physical)
	if !mounted {
		return c.notMounted(physical)
	}

	switch o.Kind {
	case rms.MountSystem:
		if err := c.commandPrivilege("DISMOUNT/SYSTEM"); err != nil {
			return err
		}
	case rms.MountGroup:
		if err := c.groupVolumePrivilege(o); err != nil {
			return err
		}
	default:
		if o.MountsBy(c.RTL.JobMaster()) == 0 {
			if o.Kind == rms.MountPrivate && !c.RTL.MayShareDevice() {
				return vmserrors.New(vmserrors.SS_DEVALLOC)
			}

			if o.Kind == rms.MountShared && !c.ownsVolume(physical) {
				if err := c.commandPrivilege("DISMOUNT/ABORT"); err != nil {
					return err
				}
			}
		}
	}

	if c.Mounts.IsSystem(physical) {
		return c.Dismount(physical)
	}

	name, labeled := c.volumeLogicalName(physical)
	base, _ := c.Mounts.MountName(physical, 0)

	mark, err := c.endingChecks(physical)
	if err != nil {
		return err
	}

	if mark {
		return c.markVolume(physical, o, name, labeled, base)
	}

	if err := c.Dismount(physical); err != nil {
		return err
	}

	c.volumeGone(physical, o, name, labeled, base)

	return nil
}

// groupVolumePrivilege is what a dismount of the group volume o asks:
// GRPNAM for a volume of the caller's own UIC group, SYSNAM for another
// group's (VMS 7.1 refused TESTER's with NOSYSNAM: testdata/mnt193's H
// cases).
func (c *Context) groupVolumePrivilege(o rms.Ownership) error {
	if c.RTL.UICGroup() != o.Group {
		return c.commandPrivilege("DISMOUNT/SYSTEM")
	}

	return c.commandPrivilege("DISMOUNT/GROUP")
}

// notDisk reports whether physical is a device the system has that
// isn't a disk.
func (c *Context) notDisk(physical string) bool {
	if c.Devices == nil {
		return false
	}

	d, found := c.Devices.Find(physical)

	return found && d.DevClass != iodev.DeviceClassDisk
}

// ownsVolume reports whether the caller's UIC is the owner of the volume
// mounted on physical.
func (c *Context) ownsVolume(physical string) bool {
	home, ok := c.Mounts.Home(physical)

	return ok && uint32(home.Owner) == c.processUIC()
}

// notMounted is DISMOUNT's answer for physical, a device with no volume:
// %SYSTEM-W-NOSUCHDEV for a device the system hasn't (%X00000908, VMS
// 7.3: testdata/msg157's K08), %SYSTEM-F-DEVNOTMOUNT for one it has.
func (c *Context) notMounted(physical string) error {
	// An empty drive is a device the system has (DEVNOTMOUNT, VMS 7.1's
	// for DUA3: in testdata/mnt193's H cases), as MOUNT's MEDOFL says.
	if !c.driveExists(physical) {
		return vmserrors.New(vmserrors.SS_NOSUCHDEV)
	}

	// A device that holds no volume, a terminal or NL: (VMS 7.1's
	// NOTFILEDEV: testdata/mnt193's H cases).
	if c.notDisk(physical) {
		return vmserrors.New(vmserrors.SS_NOTFILEDEV)
	}

	return vmserrors.New(vmserrors.SS_DEVNOTMOUNT)
}

// cannotDismount is DISMOUNT's answer for a volume the caller has no
// mount of to take away, as VMS 7.1 gave it (testdata/vol148's J09 and
// J11):
//
//	%DISM-W-CANNOTDMT, DUA3: cannot be dismounted
//	%SYSTEM-F-DEVNOTMOUNT, device is not mounted
//
// The first line is shown here; the second is the command's status.
func (c *Context) cannotDismount(physical string) error {
	c.Printf("%%DISM-W-CANNOTDMT, %s: cannot be dismounted\n", physical)

	return vmserrors.New(vmserrors.SS_DEVNOTMOUNT)
}

// leaveVolume takes one of the caller's job's mounts of the volume o on
// physical away (MountTable.Leave), and dismounts the volume if no mount
// is left. Files open refuse only the dismount that ends the volume,
// with dismountRefusal's messages; a mount that leaves others needs none
// closed.
//
// The DISK$label name in the job's table goes with the job's last mount
// (VMS 7.1 kept it while the job had another: testdata/vol148's D01). A
// system or group volume's name goes with the volume.
//
// A private volume's device, once dismounted, is deallocated if MOUNT
// allocated it; one the owner had allocated itself (with ALLOCATE, in
// supervisor mode) stays allocated, as the Dictionary says.
func (c *Context) leaveVolume(physical string, o rms.Ownership) error {
	job := c.RTL.JobMaster()
	name, labeled := c.volumeLogicalName(physical)
	own, named := c.Mounts.MountName(physical, job)
	base, _ := c.Mounts.MountName(physical, 0)

	// The job's last mount, and nothing else's: the dismount ends the
	// volume, if nothing keeps it in use.
	mark := false

	if o.MountCount() == 1 {
		var err error
		if mark, err = c.endingChecks(physical); err != nil {
			return err
		}
	}

	dismounted := false

	if !mark {
		var err error
		if dismounted, err = c.Mounts.Leave(physical, job, false); err != nil {
			var open *rms.FilesOpenError
			if errors.As(err, &open) {
				return c.dismountRefusal(physical, open, 0)
			}

			return vmserrors.Wrap(vmserrors.SS_NOMOUNT, rms.ExplainOwn(err, false), physical)
		}
	}

	if o.MountsBy(job) == 1 && c.Logicals.JobTableName != "" {
		if labeled {
			c.deleteVolumeLogicalName(c.Logicals.JobTableName, name, physical)
		}

		// The logical name MOUNT gave the job's mount goes with it (the
		// probe's C01 and C04).
		if named {
			c.deleteVolumeLogicalName(c.Logicals.JobTableName, own, physical)
			c.Mounts.SetMountName(physical, job, "")
		}
	}

	if mark {
		return c.markVolume(physical, o, name, labeled, base)
	}

	if dismounted {
		c.volumeGone(physical, o, name, labeled, base)
	}

	return nil
}

// dropBase takes the /SYSTEM or /GROUP mount of the volume o on physical
// away (MountTable.DropBase), and dismounts the volume if no job's
// MOUNT/SHARE is left (VMS 7.1: testdata/vol148's A13). The system
// volume, govax's own, isn't dismounted (Dismount's rule).
func (c *Context) dropBase(physical string, o rms.Ownership) error {
	if c.Mounts.IsSystem(physical) && o.MountCount() == 1 {
		return c.Dismount(physical)
	}

	name, labeled := c.volumeLogicalName(physical)
	base, _ := c.Mounts.MountName(physical, 0)

	if o.MountCount() == 1 {
		mark, err := c.endingChecks(physical)
		if err != nil {
			return err
		}

		if mark {
			return c.markVolume(physical, o, name, labeled, base)
		}
	}

	dismounted, err := c.Mounts.DropBase(physical, false)
	if err != nil {
		var open *rms.FilesOpenError
		if errors.As(err, &open) {
			return c.dismountRefusal(physical, open, 0)
		}

		return vmserrors.Wrap(vmserrors.SS_NOMOUNT, rms.ExplainOwn(err, false), physical)
	}

	if dismounted {
		c.volumeGone(physical, o, name, labeled, base)
	}

	return nil
}

// volumeGone tidies after the volume o on physical has been dismounted,
// its last mount gone: its names go (forgetVolumeNames), and its device
// is released (releaseDevice).
func (c *Context) volumeGone(physical string, o rms.Ownership, name string, labeled bool, base string) {
	c.forgetVolumeNames(o, physical, name, labeled, base)
	c.releaseDevice(physical, o)

	if c.unload {
		c.unloadDisk(physical)
	}
}

// unloadDisk is a dismount's unload of the disk in physical's drive, its
// volume dismounted: a removable medium's container leaves the drive
// (iodev.RemovableMedia), as simh let go of the RX33's file when VMS
// 7.1's DISMOUNT unloaded it, and the drive answers MEDOFL until a
// container is attached again (testdata/inc202's U01). A fixed disk
// stays in its drive (testdata/mnt191's Z01: an RD53 mounted again after
// DISMOUNT). A mount's own container is gone already (rms's endMount).
func (c *Context) unloadDisk(physical string) {
	a, ok := c.Mounts.AttachmentOf(physical)
	if !ok || a.Tape {
		return
	}

	if name, known := iodev.DiskTypeForBlocks(a.Blocks); !known || !iodev.RemovableMedia(name) {
		return
	}

	_ = c.Mounts.Detach(physical) // a volume mounted again meanwhile keeps its container
}

// forgetVolumeNames deletes the names of the volume o on physical whose
// last mount is gone: a system or group volume's DISK$label name from
// its table, and base, the logical name its own mount gave it, with it.
func (c *Context) forgetVolumeNames(o rms.Ownership, physical, name string, labeled bool, base string) {
	table := ""

	switch o.Kind {
	case rms.MountSystem:
		table = lnm.SystemTableName
	case rms.MountGroup:
		table = fmt.Sprintf("LNM$GROUP_%06o", o.Group)
	}

	if table != "" {
		if labeled {
			c.deleteVolumeLogicalName(table, name, physical)
		}

		if base != "" {
			c.deleteVolumeLogicalName(table, base, physical)
		}
	}
}

// releaseDevice is what the dismount of the volume o on physical does to
// its device: a private volume's device is deallocated if MOUNT
// allocated it, and a user's RAM disk whose owner's job has ended goes.
func (c *Context) releaseDevice(physical string, o rms.Ownership) {
	if o.Kind == rms.MountPrivate && c.Devices != nil {
		if d, found := c.Devices.Find(physical); found && d.Allocated() && d.AllocMode == mountAllocationMode {
			d.Deallocate()
		}
	}

	// A user's RAM disk whose owner's job has ended goes with its last
	// mount (rms.MountTable.ReleaseEndedMemory), and so does its record.
	if c.Mounts.ReleaseEndedMemory(physical) && c.Devices != nil {
		if d, found := c.Devices.Find(physical); found && d.RefCnt == 0 {
			c.Devices.Remove(d)
		}
	}
}

// Dismount detaches whatever container is currently mounted on device,
// flushing any pending writes and closing the underlying container file
// (internal/rms.MountTable.Dismount's own job — see that method's doc
// comment). Like Mount, it checks device's current mount state itself
// first, so a "nothing mounted here" DISMOUNT is reported as the real
// SS_DEVNOTMOUNT status rather than whatever plain error text
// MountTable.Dismount happens to return for the same condition.
//
// Dismount deliberately leaves device's internal/io.Device record (if
// Mount auto-created one, or an operator DEFINE/DEVICE'd it explicitly)
// in place — matching real VMS, where DISMOUNT makes a device unmounted,
// not undefined; the device name is still "known", just with nothing
// attached to it, exactly the state it would be in before the first ever
// MOUNT.
//
// Like Mount, it translates device first, and it deletes the DISK$label
// logical name Mount defined for the volume.
//
// A volume with files open isn't dismounted, and the messages say why,
// as VMS's DISMOUNT words them (dismountRefusal).
func (c *Context) Dismount(device string) error {
	device, err := c.mountDevice(device)
	if err != nil {
		return err
	}

	if _, mounted := c.Mounts.Lookup(device); !mounted {
		return c.notMounted(device)
	}

	// The system volume stays mounted for the whole session, as VMS's
	// system disk does (docs/planning/PHASE-87 - system volume.md), with
	// VMS's DISMOUNT messages for it (testdata/mnt193b's M01). That the
	// refusal is CANNOTDMT, then SYSDEV, SYSDEV the status as USERFILES
	// is for open files, is unconfirmed.
	if c.Mounts.IsSystem(device) {
		c.Printf("%%%s\n", vmserrors.New(vmserrors.DISM_CANNOTDMT, device+":"))

		err := vmserrors.New(vmserrors.DISM_SYSDEV)
		c.Printf("%%%s\n", err)

		return vmserrors.InhibitMessage(err)
	}

	name, labeled := c.volumeLogicalName(device)
	table := c.volumeNameTable(device)
	own, named := c.Mounts.MountName(device, c.mountNameJob(device))

	if err := c.Mounts.Dismount(device); err != nil {
		var open *rms.FilesOpenError
		if errors.As(err, &open) {
			return c.dismountRefusal(device, open, 0)
		}

		return vmserrors.Wrap(vmserrors.SS_NOMOUNT, rms.ExplainOwn(err, false), device)
	}

	if labeled {
		c.deleteVolumeLogicalName(table, name, device)
	}

	if named {
		c.deleteVolumeLogicalName(table, own, device)
	}

	return nil
}

// dismountRefusal shows why the volume on physical, with files open
// (open, which may be nil) or images installed from it, can't be
// dismounted, a message for each, as VMS 7.1 wrote them
// (testdata/mnt193's I cases) and the DCL Dictionary's DISMOUNT example
// shows VMS's:
//
//	%DISM-W-CANNOTDMT, DUA1: cannot be dismounted
//	%DISM-W-INSWPGFIL, 1 swap or page file installed on volume
//	%DISM-W-USERFILES, 2 user files open on volume
//	%DISM-W-INSTIMAGE, 1 image installed on volume
//
// ("1 user file" for one: VMS's text counts with FAO's !%S; the swap
// and page files' text, the DCL Dictionary's, doesn't.)
// It returns the last message's status as the failure, the messages
// shown (%X10739030 for USERFILES). VMS 7.1's USERFILES counted the
// open files less the installed images, and showed 65535 for an image
// installed with no file open; govax counts the files, and shows none
// then (a deviation by choice).
func (c *Context) dismountRefusal(physical string, open *rms.FilesOpenError, images int) error {
	var messages []uint32

	say := func(status uint32, args ...any) {
		c.Printf("%%%s\n", vmserrors.New(status, args...))
		messages = append(messages, status)
	}

	say(vmserrors.DISM_CANNOTDMT, physical+":")

	if open != nil && open.PageFiles > 0 {
		say(vmserrors.DISM_INSWPGFIL, open.PageFiles)
	}

	if open != nil && open.UserFiles > 0 {
		say(vmserrors.DISM_USERFILES, open.UserFiles)
	}

	if images > 0 {
		say(vmserrors.DISM_INSTIMAGE, images)
	}

	last := messages[len(messages)-1]

	return vmserrors.InhibitMessage(vmserrors.ConditionError{Status: last | stsInhibitMsg, Text: vmserrors.New(last).Error()})
}

// endingChecks are a dismount's checks of what keeps the volume on
// physical in use when the dismount would end it: files open, and images
// installed from it (docs/planning/PHASE-193 - mount services.md,
// Decision 8). With nothing in use, mark is false and err nil: the
// dismount goes ahead. Otherwise, without DMT$M_OVR_CHECKS, err is the
// refusal (dismountRefusal); with it, the files' messages are written as
// information and mark is true: the caller marks the volume for
// dismount (markVolume). The system volume is never marked.
func (c *Context) endingChecks(physical string) (mark bool, err error) {
	open := c.Mounts.FilesOpen(physical)

	images := 0
	if c.RTL != nil && c.RTL.System != nil {
		images = c.RTL.System.KnownFiles.ImagesInstalledOn(physical)
	}

	if open == nil && images == 0 {
		return false, nil
	}

	if !c.overrideChecks || c.Mounts.IsSystem(physical) {
		return false, c.dismountRefusal(physical, open, images)
	}

	if open != nil && open.UserFiles > 0 {
		c.Printf("%%%s\n", vmserrors.New(vmserrors.DISM_USERFILESI, open.UserFiles))
	}

	return true, nil
}

// markedForDismount is the result of a dismount that marked its volume
// for dismount: MARKEDDMT, shown (%X1073A003, testdata/mnt193's I
// cases). A success, which the dismount alarm counts.
type markedForDismount struct{ vmserrors.ConditionError }

// Unwrap is the condition, for errors.As.
func (m markedForDismount) Unwrap() error { return m.ConditionError }

// markVolume marks the volume o on physical for dismount (rms's
// marked.go): its mounts go, and with them its names, as a dismount's
// do (name, labeled, and base are volumeGone's); the device's release
// waits for the dismount itself, at the last file's close. It writes
// MARKEDDMT and returns it.
func (c *Context) markVolume(physical string, o rms.Ownership, name string, labeled bool, base string) error {
	unload := c.unload

	c.Mounts.MarkForDismount(physical, c.noUnload, func() {
		c.releaseDevice(physical, o)

		if unload {
			c.unloadDisk(physical)
		}
	})
	c.forgetVolumeNames(o, physical, name, labeled, base)

	text := vmserrors.New(vmserrors.DISM_MARKEDDMT, physical+":").Error()
	c.Printf("%%%s\n", text)

	return vmserrors.InhibitMessage(markedForDismount{vmserrors.ConditionError{Status: vmserrors.DISM_MARKEDDMT | stsInhibitMsg, Text: text}})
}

// deleteVolumeLogicalName deletes name from table (volumeNameTable's) if
// it still names device (another volume with the same label may have
// replaced it since).
func (c *Context) deleteVolumeLogicalName(table, name, device string) {
	mode := volumeNameMode(table)

	e, err := c.Logicals.Translate(table, name, mode, 0)
	if err != nil || e.Mode != mode || e.Equivalences[0].Value != "_"+device+":" {
		return
	}

	_, _ = c.Logicals.Delete(table, name, mode)
}
