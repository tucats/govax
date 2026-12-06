package dclcmd

import (
	"strings"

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
}

// mountAllocationMode is the access mode MOUNT allocates a private
// volume's device in: executive, more privileged than an ALLOCATE
// command's supervisor mode, so that DISMOUNT knows the allocation is
// its own.
const mountAllocationMode = uint32(registers.Executive)

// mountKind is the kind of volume q asks for. Without a process (before
// INITIALIZE/MEMORY) every volume is a system one: there is no job or
// group to give it to. With no qualifier, a multiuser system's MOUNT
// makes a private volume, and a single-user session's a system one, as
// it always has (Decision 3).
func (c *Context) mountKind(q MountQualifiers) rms.MountKind {
	switch {
	case c.RTL == nil || q.System:
		return rms.MountSystem
	case q.Group:
		return rms.MountGroup
	case q.Share:
		return rms.MountShared
	case q.NoShare || c.RTL.Multiuser():
		return rms.MountPrivate
	default:
		return rms.MountSystem
	}
}

// mountPrivilege asks the gate for the privilege kind needs: SYSNAM for
// a system volume, GRPNAM for a group's. A shared or private volume needs
// none.
func (c *Context) mountPrivilege(kind rms.MountKind) error {
	switch kind {
	case rms.MountSystem:
		return c.commandPrivilege("MOUNT/SYSTEM")
	case rms.MountGroup:
		return c.commandPrivilege("MOUNT/GROUP")
	default:
		return nil
	}
}

// mountRefusal says why the device physical can't be mounted now (nil if
// it can): %SYSTEM-W-DEVALLOC if it is allocated to a process outside
// the caller's process tree (a private volume's device is allocated to
// its job's master), and %SYSTEM-F-DEVMOUNT if anything else is mounted
// on it. A device allocated to the caller, or to a process the caller
// descends from, may be mounted.
func (c *Context) mountRefusal(physical string) error {
	if c.RTL != nil && c.Devices != nil {
		if d, found := c.Devices.Find(physical); found && d.Allocated() && !c.RTL.InTreeOf(d.PID) {
			return vmserrors.New(vmserrors.SS_DEVALLOC)
		}
	}

	if _, mounted := c.Mounts.Lookup(physical); mounted {
		return vmserrors.New(vmserrors.SS_DEVMOUNT, physical)
	}

	return nil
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

// joinShared is a MOUNT/SHARE of physical, when a shareable volume is
// mounted there already: the caller's job joins it, and the volume's
// mount count goes up (Decision 3). It reports false, doing nothing, when
// physical has no shareable volume, for MOUNT to go on as for any other
// device.
//
// file, if given, must name the volume: its label, or the container file
// it is mounted from (%MOUNT-F-INCVOLLABEL otherwise). The other
// qualifiers are ignored, as the Dictionary says. A job that has the
// volume mounted already is %SYSTEM-F-DEVMOUNT (unconfirmed). Joining
// opens no host file, so the host gate isn't asked.
func (c *Context) joinShared(physical, file string, log bool) (bool, error) {
	o, mounted := c.Mounts.Ownership(physical)
	if !mounted || o.Kind != rms.MountShared || c.RTL == nil {
		return false, nil
	}

	if file = strings.TrimSpace(file); file != "" && !c.namesVolume(physical, file) {
		return true, vmserrors.New(vmserrors.MOUNT_INCVOLLABEL)
	}

	if err := c.Mounts.Join(physical, c.RTL.JobMaster()); err != nil {
		return true, vmserrors.New(vmserrors.SS_DEVMOUNT, physical)
	}

	c.defineVolumeName(physical)

	if log {
		c.reportMounted(physical, false)
	}

	return true, nil
}

// namesVolume reports whether MOUNT's second parameter, file, names the
// volume mounted on physical: its label, in any case, or its container
// file.
func (c *Context) namesVolume(physical, file string) bool {
	label, _ := c.Mounts.VolumeLabel(physical)
	if strings.EqualFold(strings.TrimSpace(label), file) {
		return true
	}

	return c.Mounts.SameContainer(physical, file)
}

// notMountedFailure is the error a command reports for nm, a file
// specification's device with no volume the process may use: SS$_DEVALLOC
// for another job's private volume (internal/rms's reach.go), and
// SS$_DEVNOTMOUNT for anything else, a device with nothing mounted or a
// group or shared volume not mounted for the process
// (docs/planning/PHASE-148 - volumes among users.md, Decision 4).
//
// Neither wraps err: a wrapped error's text would follow the message,
// and RMS's own wording ("rms: DUA3: not mounted") is no part of VMS's.
func notMountedFailure(nm *rms.NotMountedError) error {
	if nm.Refused == vmserrors.SS_DEVALLOC {
		return vmserrors.New(vmserrors.SS_DEVALLOC)
	}

	return vmserrors.New(vmserrors.SS_DEVNOTMOUNT, nm.Device)
}
