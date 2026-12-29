package dclcmd

import (
	"strings"

	"github.com/tucats/govax/internal/security"

	"github.com/tucats/govax/internal/lnm"
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmserrors"
)

// This file is MOUNT's kinds of volume: /SYSTEM, /GROUP, /SHARE, and the
// private default (docs/planning/PHASE-148 - volumes among users.md,
// Decisions 2 and 3). internal/rms's mountkind.go explains the four
// kinds; here is how MOUNT chooses one, who may ask for it, and what it
// does to the device.
//
// # The device's allocation, for a reader new to VMS
//
// A private volume is one job's because MOUNT allocates its device to
// that job's master process, as the ALLOCATE command (and $ALLOC) would:
// the device record is marked allocated, with the owner's PID, and no
// other process may assign a channel to it. MOUNT's allocation is made
// in executive mode, an ALLOCATE command's in supervisor mode, so
// DISMOUNT can tell its own allocation, which it undoes, from the user's,
// which it leaves. /SHARE, /GROUP, and /SYSTEM deallocate a device the
// user had allocated, "because the purpose of these qualifiers is to make
// the volume shareable" (the DCL Dictionary's MOUNT).

// MountQualifiers are MOUNT's qualifiers, as the console's grammar gives
// them.
type MountQualifiers struct {
	// Write is false for /NOWRITE, and Log false for /NOLOG.
	Write, Log bool

	// System, Group, and Share are /SYSTEM, /GROUP, and /SHARE, which the
	// grammar refuses two of together (%DCL-E-BADQUALIFIERCOMBO). NoShare is
	// /NOSHARE: a private volume, in a single-user session too.
	System, Group, Share, NoShare bool

	// Quota is /QUOTA, and NoQuota /NOQUOTA: a volume's disk quotas stay
	// off for this mount (docs/planning/PHASE-164 - disk quotas.md,
	// Decision 5). Neither is the default, which turns them on when the
	// volume has a quota file.
	Quota, NoQuota bool

	// Override is /OVERRIDE's keywords, by their full names
	// (IDENTIFICATION, LOCK, ...).
	Override []string

	// Container is /CONTAINER's container, a name in containers.json or
	// a host path, attached for this mount; "" for none.
	Container string

	// Assist is /ASSIST, VMS's default: a mount that fails for want of
	// the volume asks the operators for it and waits (assist.go).
	// Message is /MESSAGE, also the default: the requester is shown the
	// request's messages. Comment is /COMMENT's line for the request.
	Assist, Message bool
	Comment         string

	// Owner and Protection are the volume's owner and protection for
	// this mount, in place of its home block's, when HasOwner and
	// HasProtection ($MOUNT's MNT$_OWNER and MNT$_VPROT; docs/planning/
	// PHASE-193 - mount services.md, Decision 4). Protection is a VMS
	// protection mask, set bits denying.
	Owner         security.UIC
	HasOwner      bool
	Protection    uint16
	HasProtection bool

	// Processor is $MOUNT's MNT$_PROCESSOR, which needs OPER and changes
	// nothing; OperItems is any of MNT$_WINDOW, EXTENT, FILEID, and
	// QUOTA, which need OPER too, checked after the device's protection,
	// and change nothing on govax's disks (Decisions 4 and 5).
	Processor, OperItems bool

	// Foreign is /FOREIGN (MNT$M_FOREIGN): a tape mounted for a program
	// to read and write block by block, with no volume of VMS's on it
	// (docs/planning/PHASE-198 - magtape driver.md, Decision 8).
	// NoUnload is /NOUNLOAD (MNT$M_NOUNLOAD): DISMOUNT leaves the reel in
	// the drive.
	Foreign, NoUnload bool

	// BlockSize is /BLOCKSIZE (MNT$_BLOCKSIZE), a tape's default block
	// size, 0 for none given (512 foreign, 2048 labeled). Density is /DENSITY
	// (MNT$_DENSITY) in bits per inch, 0 for DEFAULT, when HasDensity.
	BlockSize  uint32
	Density    uint32
	HasDensity bool

	// RecordSize is /RECORDSIZE (MNT$_RECORDSIZ), the record size of a
	// labeled tape's files, 0 for none given (the block size). NoHDR3 is
	// /NOHDR3 (MNT$M_NOHDR3): the files written get no HDR3 label
	// (docs/planning/PHASE-199 - ANSI tape volumes.md, subtask 3).
	RecordSize uint32
	NoHDR3     bool

	// Labels are a tape volume set's labels, in the order of their
	// relative volume numbers, when MOUNT was given more than one (the
	// first is MountRequest.Label too); nil for one label.
	// InitializeContinuation is /INITIALIZE=CONTINUATION
	// (MNT$M_INIT_CONT): a volume added to the set past the labels
	// given gets a label derived from the first (docs/planning/PHASE-200
	// - RMS and DCL on tape.md, "Volume sets: the design").
	Labels                 []string
	InitializeContinuation bool
}

// overrides reports whether q's /OVERRIDE has keyword.
func (q MountQualifiers) overrides(keyword string) bool {
	for _, k := range q.Override {
		if k == keyword {
			return true
		}
	}

	return false
}

// volproOverrides are /OVERRIDE's keywords that need VOLPRO or the
// volume's ownership (the DCL Dictionary's MOUNT).
var volproOverrides = []string{"ACCESSIBILITY", "EXPIRATION", "LOCK", "SECURITY", "SHADOW_MEMBERSHIP"}

// mountAllocationMode is the access mode MOUNT allocates a private
// volume's device in: executive, more privileged than an ALLOCATE
// command's supervisor mode, so that DISMOUNT knows the allocation is
// its own.
const mountAllocationMode = uint32(registers.Executive)

// mountKind is the kind of volume q asks for. Without a process (before
// INITIALIZE/MEMORY) every volume is a system one: there is no job or
// group to give it to. With no qualifier, a multiuser system's MOUNT
// makes a private volume, and a single-user session's a system one, as
// it always has (Decision 3). /OVERRIDE=IDENTIFICATION makes a private
// volume in either (Phase 191, Decision 4), VMS's rule, and so does
// /FOREIGN: VMS 7.1 mounted a foreign tape for the job only
// (testdata/drv198's G01).
func (c *Context) mountKind(q MountQualifiers) rms.MountKind {
	switch {
	case c.RTL == nil || q.System:
		return rms.MountSystem
	case q.Group:
		return rms.MountGroup
	case q.Share:
		return rms.MountShared
	case q.NoShare || c.RTL.Multiuser() || q.overrides("IDENTIFICATION") || q.Foreign:
		return rms.MountPrivate
	default:
		return rms.MountSystem
	}
}

// mountPrivilege asks the gate for the privilege kind needs: SYSNAM for
// a system volume, GRPNAM for a group's. A shared or private volume needs
// none. A refusal is MOUNT's NOSYSNAM or NOGRPNAM, as VMS 7.1's MOUNT
// gave them (testdata/mnt191's O01).
func (c *Context) mountPrivilege(kind rms.MountKind) error {
	command, refusal := "", uint32(0)

	switch kind {
	case rms.MountSystem:
		command, refusal = "MOUNT/SYSTEM", vmserrors.MOUNT_NOSYSNAM
	case rms.MountGroup:
		command, refusal = "MOUNT/GROUP", vmserrors.MOUNT_NOGRPNAM
	default:
		return nil
	}

	if err := c.commandPrivilege(command); err != nil {
		return mountFailure(refusal)
	}

	return nil
}

// operPrivilege is $MOUNT's OPER: refusal (MOUNT's NOOPER for
// MNT$_PROCESSOR, NOPRIV for the OPER items, as VMS 7.1 returned them,
// testdata/mnt193's D cases) unless the process holds it.
func (c *Context) operPrivilege(command string, refusal uint32) error {
	if err := c.commandPrivilege(command); err != nil {
		return mountFailure(refusal)
	}

	return nil
}

// mountRefusal says why the device physical can't be mounted now (nil if
// it can): %MOUNT-F-DEVALLOC if it is allocated to a process outside the
// caller's process tree (a private volume's device is allocated to its
// job's master), and %MOUNT-F-DEVMOUNT if anything else is mounted on it,
// as VMS 7.1 refused them (testdata/vol148's J08 and M04). A device
// allocated to the caller, or to a process the caller descends from, may
// be mounted. SHARE privilege doesn't help: VMS's SYSTEM batch job was
// refused too.
func (c *Context) mountRefusal(physical string) error {
	if c.RTL != nil && c.Devices != nil {
		if d, found := c.Devices.Find(physical); found && d.Allocated() && !c.RTL.InTreeOf(d.PID) {
			return mountFailure(vmserrors.MOUNT_DEVALLOC)
		}
	}

	if _, mounted := c.Mounts.Lookup(physical); mounted {
		return mountFailure(vmserrors.MOUNT_DEVMOUNT)
	}

	if _, mounted := c.Mounts.ForeignDiskMounted(physical); mounted {
		return mountFailure(vmserrors.MOUNT_DEVMOUNT)
	}

	return nil
}

// driveRefusal is mountRefusal for a mount of kind that asks for label.
// A /SYSTEM or /GROUP mount of a drive whose volume is a system or group
// volume with that label is refused for the label, not for the drive:
// VMS 7.1's MOUNT/GROUP of a group volume's own drive said VOLALRMNT
// (testdata/dcl211's V12), where a private mount of a mounted drive says
// DEVMOUNT (V04, and testdata/vol148's M04), and so does any mount of a
// drive whose volume is marked for dismount (testdata/mnt193b's K01).
func (c *Context) driveRefusal(physical, label string, kind rms.MountKind) error {
	err := c.mountRefusal(physical)
	if err == nil {
		return nil
	}

	public := func(k rms.MountKind) bool { return k == rms.MountSystem || k == rms.MountGroup }

	if o, mounted := c.Mounts.Ownership(physical); mounted && public(kind) && public(o.Kind) &&
		!c.Mounts.MarkedForDismount(physical) && label != "" && c.namesVolume(physical, label) {
		return mountFailure(vmserrors.MOUNT_VOLALRMNT)
	}

	return err
}

// joinSharedLabel is a MOUNT/SHARE of physical that asks for label, when
// a shareable volume with that label is mounted on another drive: that
// volume is the one that the command means, whatever the drive named
// holds, and the caller's job joins it (joinShared). VMS 7.1's
// MOUNT/SHARE DUA3: of the label of the shared volume on DUA2: said
// "mounted on _DUA2:" and raised that volume's mount count, the pack in
// DUA3: left alone (testdata/dcl211's V03; V10 for a group volume). It
// reports false, doing nothing, when there is no such volume, or the
// command names no label (/OVERRIDE=IDENTIFICATION, anyLabel).
func (c *Context) joinSharedLabel(physical, label, logical string, anyLabel, log bool) (bool, error) {
	if label == "" || anyLabel {
		return false, nil
	}

	other, found := c.Mounts.ShareableLabel(label, physical)
	if !found {
		return false, nil
	}

	return c.joinShared(other, label, logical, log)
}

// mountOwnership is the Ownership a new volume of kind on physical is
// mounted with: a group volume is the caller's group's; a shared one the
// caller's job's; a private one its job's, owned by the master process,
// unless the device is allocated already to the caller or a process it
// descends from (mountRefusal let nothing else through), which keeps it
// (Decision 2).
func (c *Context) mountOwnership(kind rms.MountKind, physical string) rms.Ownership {
	o := rms.Ownership{Kind: kind}
	if c.RTL == nil {
		return o
	}

	switch kind {
	case rms.MountGroup:
		o.Group = c.RTL.UICGroup()
	case rms.MountShared:
		o.Job = c.RTL.JobMaster()
	case rms.MountPrivate:
		o.Job = c.RTL.JobMaster()

		if d, found := c.Devices.Find(physical); found && d.Allocated() {
			o.Owner = d.PID
		}
	}

	return o
}

// settleAllocation gives the device of the volume just mounted on
// physical the allocation its kind calls for: a private volume's device
// is allocated to its owner, if it isn't already (MOUNT's own
// allocation, in executive mode); any other kind's device is deallocated
// if the caller's process tree had allocated it.
func (c *Context) settleAllocation(physical string, o rms.Ownership) {
	if c.RTL == nil || c.Devices == nil {
		return
	}

	d, found := c.Devices.Find(physical)
	if !found {
		return
	}

	if o.Kind == rms.MountPrivate {
		if !d.Allocated() {
			o, _ = c.Mounts.Ownership(physical)
			d.Allocate(o.Owner, mountAllocationMode)
		}

		return
	}

	if d.Allocated() && c.RTL.InTreeOf(d.PID) {
		d.Deallocate()
	}
}

// joinShared is a MOUNT/SHARE of physical, when a volume that isn't
// private is mounted there already: the caller's job mounts it too, and
// the volume's mount count goes up (Decision 3, as VMS 7.1 settled it:
// the phase doc's A.9). A shared volume, a group volume (of any group),
// and a system volume may be joined, by any job, and again by a job
// that has it mounted already (testdata/vol148's J12, K04, K05, M03).
// It reports false, doing nothing, when physical has no such volume, for
// MOUNT to go on as for any other device.
//
// file, if given, must name the volume: its label, or the container file
// it is mounted from; any other is %MOUNT-F-DEVMOUNT, as VMS 7.1 had it
// (J13). The other qualifiers are ignored, as the Dictionary says.
// Joining opens no host file, so the host gate isn't asked.
//
// The volume's DISK$label name goes in the job's table, as a shared
// volume's first MOUNT put it. A system or group volume's is in the
// system or group table already, and the join defines the job's beside
// it: VMS 7.1 showed both after MOUNT/SHARE of a group volume
// (testdata/dcl211's V10). The job's name goes with the job's last mount
// (leaveVolume).
func (c *Context) joinShared(physical, label, logical string, log bool) (bool, error) {
	o, mounted := c.Mounts.Ownership(physical)
	if !mounted || o.Kind == rms.MountPrivate || c.RTL == nil {
		return false, nil
	}

	// A volume marked for dismount takes no new mount (testdata/mnt193b's
	// K01: DEVMOUNT for /SHARE as for any other).
	if c.Mounts.MarkedForDismount(physical) {
		return true, mountFailure(vmserrors.MOUNT_DEVMOUNT)
	}

	if label = strings.TrimSpace(label); label != "" && !c.namesVolume(physical, label) {
		return true, mountFailure(vmserrors.MOUNT_DEVMOUNT)
	}

	if err := c.Mounts.Join(physical, c.RTL.JobMaster()); err != nil {
		return true, mountFailure(vmserrors.MOUNT_DEVMOUNT)
	}

	c.defineJobVolumeName(physical)

	// A logical name the join gives goes in the job's table, as a shared
	// volume's DISK$label does (unconfirmed for a system or group
	// volume's join).
	if name := strings.ToUpper(strings.TrimSpace(logical)); name != "" && c.Logicals.JobTableName != "" {
		eqv := []lnm.Equivalence{{Value: "_" + physical + ":", Attrs: lnm.AttrConcealed | lnm.AttrTerminal}}
		if _, err := c.Logicals.Define(c.Logicals.JobTableName, name, lnm.Supervisor, 0, eqv); err == nil {
			c.Mounts.SetMountName(physical, c.RTL.JobMaster(), name)
		}
	}

	c.countMount()

	if log {
		c.reportMounted(physical, false)
	}

	return true, nil
}

// namesVolume reports whether MOUNT's second parameter, file, names the
// volume mounted on physical: its label, exactly, as VMS compares one
// (docs/planning/PHASE-191 - containers and devices.md, the probe's B03),
// or, in the old form, its container file.
func (c *Context) namesVolume(physical, file string) bool {
	label, _ := c.Mounts.VolumeLabel(physical)
	if strings.TrimRight(label, " ") == file {
		return true
	}

	return c.Mounts.SameContainer(physical, file)
}

// notMountedFailure is the error a command reports for nm, a file
// specification's device with no volume the process may use:
// SS$_DEVNOTMOUNT, both for a device with nothing mounted and for
// another job's private volume (internal/rms's reach.go), which VMS
// shows a process outside its job as not there for it
// (docs/planning/PHASE-148 - volumes among users.md, A.9).
//
// It doesn't wrap an error: a wrapped error's text would follow the
// message, and RMS's own wording ("rms: DUA3: not mounted") is no part
// of VMS's.
func notMountedFailure(*rms.NotMountedError) error {
	return vmserrors.New(vmserrors.SS_DEVNOTMOUNT)
}

// mountFailure is MOUNT's refusal status, one of VMS's own
// (vmserrors.MOUNT_DEVALLOC, MOUNT_DEVMOUNT), as the command's error: its
// message shown, and $STATUS the status with STS$M_INHIB_MSG set, as
// VMS 7.1's MOUNT left it, having shown the message itself
// (%X10720844: testdata/vol148's J07).
func mountFailure(status uint32, args ...any) error {
	return vmserrors.ConditionError{Status: status | stsInhibitMsg, Text: vmserrors.New(status, args...).Error()}
}
