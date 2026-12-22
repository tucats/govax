package corevms

import (
	"fmt"
	"strings"

	"github.com/tucats/govax/internal/lnm"
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
)

// What MOUNT and DISMOUNT ask of a process, to decide whose a volume is,
// and who may reach a volume once it is mounted
// (docs/planning/PHASE-148 - volumes among users.md, Decisions 2 to 4).
// The mount table (internal/rms) records plain numbers: a job is named
// by its master's PID, a group by its UIC group number. These are where
// those numbers come from, and VolumeReach is the one rule that reads
// them back.
//
// # Jobs and process trees, for a reader new to VMS
//
// A job is a detached process, its master (an interactive login's
// process, a batch job's), and the subprocesses it creates, and theirs,
// at any depth: a tree whose root is the master. Each process records
// its creator's PID (Process.Owner, 0 for a detached process), so the
// way up the tree from any process ends at its master.

// JobMaster returns the PID of the master process of env's job, the root
// of its process tree: the PID MOUNT names a shared or private volume's
// job by. A process with no job record (some tests' processes) is its
// own master.
func (env *Environment) JobMaster() uint32 {
	if j := env.Process.Job; j != nil && j.MasterPID != 0 {
		return j.MasterPID
	}

	return env.Process.PID
}

// UICGroup returns the group number of env's UIC, the group a
// MOUNT/GROUP volume is mounted for.
func (env *Environment) UICGroup() uint16 {
	return uint16(env.Process.UICGroup())
}

// InTreeOf reports whether env is the process pid or one of its
// subprocesses, at any depth: following each process's creator up from
// env reaches pid. The Internals book lets such a process use a device
// pid has allocated (section 18.1.1.1).
func (env *Environment) InTreeOf(pid uint32) bool {
	if pid == 0 {
		return false
	}

	// A tree is shallow, but a loop in the Owner fields must not hang
	// the walk: no process table has more than a few thousand slots.
	p := env
	for range len(env.procs.slots) + 1 {
		if p.Process.PID == pid {
			return true
		}

		owner := p.Process.Owner
		if owner == 0 {
			return false
		}

		next, ok := env.FindProcess(owner)
		if !ok {
			return false
		}

		p = next
	}

	return false
}

// Multiuser reports whether env's system is a multiuser one: whether its
// process 1 is the job controller (BecomeJobController). A single-user
// session's MOUNT keeps mounting system volumes (Decision 3).
func (env *Environment) Multiuser() bool {
	jc := env.jobController()

	return jc != nil && jc.IsJobController()
}

// ssDevAllocated is the status of VolumeReach's refusal.
var ssDevAllocated = vmsdef.Symbols["SS$_DEVALLOC"]

// VolumeReach is the rule of who reaches a mounted volume (Decision 4,
// as VMS 7.1 settled it: the phase doc's A.9): 0 if env's process may
// use the volume on device, or the status that refuses it. Only a
// private volume is kept from anyone: it is its owner's and its owner's
// subprocesses', at any depth (the Internals book's exception for a
// subprocess, section 18.1.1.1), and a process with SHARE privilege's.
// Another's is SS$_DEVALLOC, as its device is allocated, which RMS
// gives as RMS$_DNR. A shared volume the caller's job hasn't mounted,
// and another group's group volume, are reached as a system volume is
// (testdata/vol148's J03 and K01). A device with nothing mounted is 0:
// what the caller does with an unmounted device is its own affair.
//
// A tape's mount is ruled the same way: a tape mounted privately is its
// mounter's, and another job's RMS doesn't find it (docs/SECURITY.md,
// S3-1).
//
// Volume and file protection apply after this, to the processes it lets
// through. Every RMS lookup of a volume asks it (internal/rms's
// Session.VolumeReach, set by UseSession), and so does the disk driver.
func (env *Environment) VolumeReach(device string) uint32 {
	if env.Mounts == nil {
		return 0
	}

	o, mounted := env.Mounts.Ownership(device)
	if !mounted {
		if m, tape := env.Mounts.TapeMounted(device); tape {
			o, mounted = m.Owner, true
		}
	}
	if !mounted || o.Kind != rms.MountPrivate || env.InTreeOf(o.Owner) {
		return 0
	}

	if !env.holdsPrivilege(ruleShareDevice) {
		return ssDevAllocated
	}

	return 0
}

// MayShareDevice reports whether the process holds SHARE privilege, asked
// from supervisor mode, DCL's: DISMOUNT's answer for another job's
// private volume turns on it (testdata/vol148's J09).
func (env *Environment) MayShareDevice() bool {
	return env.privilegeGranted(ruleShareDevice, dclMode)
}

// MayDoLogicalIO reports whether the process holds LOG_IO or PHY_IO,
// asked by BACKUP/PHYSICAL of an input disk that isn't mounted foreign,
// as the System Management Utilities manual's /PHYSICAL requires.
func (env *Environment) MayDoLogicalIO() bool {
	return env.privilegeGranted(ruleDiskLogical, dclMode)
}

// dismountJobVolumes is process deletion's step 7 (the Internals book,
// chapter 22: "all process private volumes" are dismounted), as govax
// keeps volumes by job (Decision 7). It runs after the process's files
// are closed, and before its devices are deallocated.
//
// When the process is its job's master, the job ends, and every mount it
// made goes: its private volumes, its shared volumes' mounts, and its
// MOUNT/SHAREs of system and group volumes (VMS 7.1: testdata/vol148's
// J15 and the terminal's LOGOUT). A volume with no mount left is
// dismounted, and a private one's device deallocated. A file still open
// on a volume that ends (another process's) doesn't stop it: the
// volume's headers are written first, as at govax's end.
//
// A subprocess's private volume, on a device it allocated itself, stays
// mounted: it and its device pass to the job's master, the device to be
// deallocated when the volume is dismounted (VMS 7.1: testdata/vol148's
// S12). Its DISK$label name is in the job's table already.
//
// A volume that ends loses its DISK$label name from the job's table, if
// it names the device still. (A master's job table goes with its job
// anyway.)
func (env *Environment) dismountJobVolumes() {
	if env.Mounts == nil {
		return
	}

	p := env.Process
	job := env.JobMaster()

	if p.Owner != 0 || job != p.PID {
		env.passVolumesToMaster(job)

		return
	}

	for _, device := range env.Mounts.MountsOf(job) {
		o, _ := env.Mounts.Ownership(device)
		label, _ := env.Mounts.VolumeLabel(device)

		dismounted, err := env.Mounts.LeaveAll(device, job, true)
		if err != nil {
			continue
		}

		env.deleteVolumeName(label, device)

		if dismounted {
			switch o.Kind {
			case rms.MountSystem:
				env.deleteVolumeNameIn(lnm.SystemTableName, label, device)
			case rms.MountGroup:
				env.deleteVolumeNameIn(fmt.Sprintf("LNM$GROUP_%06o", o.Group), label, device)
			}
		}

		if dismounted {
			env.releaseEndedRAMDisk(device)
		}

		if dismounted && o.Kind == rms.MountPrivate {
			if d, found := env.Devices.Find(device); found && d.Allocated() && d.AllocMode == uint32(registers.Executive) {
				d.Deallocate()
			}
		}

		if env.cpu != nil && env.cpu.DebugEnabled(registers.DebugProcess) {
			fmt.Fprintf(env.cpu.DebugWriter(), "DEBUG(PROCESS): %08X's rundown left the %s volume on %s (dismounted %t)\n",
				p.PID, o.Kind, device, dismounted)
		}
	}

	env.releaseJobRAMDisks(job)
}

// passVolumesToMaster gives the job's master, master, the private
// volumes the ending subprocess owns, and their devices, allocated in
// executive mode as MOUNT allocates one: DISMOUNT deallocates it.
func (env *Environment) passVolumesToMaster(master uint32) {
	for _, device := range env.Mounts.MountsOf(master) {
		if o, _ := env.Mounts.Ownership(device); o.Kind != rms.MountPrivate || o.Owner != env.Process.PID {
			continue
		}

		env.Mounts.SetOwner(device, master)

		if d, found := env.Devices.Find(device); found {
			d.Allocate(master, uint32(registers.Executive))
		}
	}
}

// releaseJobRAMDisks frees the RAM disks an ordinary user's DEFINE/DEVICE
// made for the job job, which has ended (Decision 10, as the author's
// hands-on check revised it): a disk with nothing mounted is released,
// its contents lost, and its device record goes, so that the unit can be
// defined again. A disk still mounted (by another job that joined it, or
// as a group or system volume) stays until its last mount goes
// (releaseEndedRAMDisk), counting against its owner's quota until then.
func (env *Environment) releaseJobRAMDisks(job uint32) {
	for _, device := range env.Mounts.ReleaseMemoryOf(job) {
		env.removeRAMDiskDevice(device)
	}
}

// releaseEndedRAMDisk frees device's RAM disk, and removes its record, if
// its owner's job has ended and its last mount has just gone.
func (env *Environment) releaseEndedRAMDisk(device string) {
	if env.Mounts.ReleaseEndedMemory(device) {
		env.removeRAMDiskDevice(device)
	}
}

// removeRAMDiskDevice removes a released RAM disk's device record, unless
// a channel is still assigned to it.
func (env *Environment) removeRAMDiskDevice(device string) {
	if d, found := env.Devices.Find(device); found && d.RefCnt == 0 {
		env.Devices.Remove(d)
	}
}

// deleteVolumeName deletes DISK$label from the process's job table if it
// names device: what DISMOUNT of a shared or private volume deletes.
func (env *Environment) deleteVolumeName(label, device string) {
	env.deleteVolumeNameIn(env.Logicals.JobTableName, label, device)
}

// deleteVolumeNameIn deletes DISK$label from table if it names device.
func (env *Environment) deleteVolumeNameIn(table, label, device string) {
	label = strings.ToUpper(strings.TrimSpace(label))

	if label == "" || table == "" {
		return
	}

	name := "DISK$" + label

	// MOUNT defines the name in executive mode in the system table, and
	// in supervisor mode in a job's or group's (VMS 7.1's modes).
	mode := lnm.Supervisor
	if table == lnm.SystemTableName {
		mode = lnm.Executive
	}

	e, err := env.Logicals.Translate(table, name, mode, 0)
	if err != nil || e.Mode != mode || len(e.Equivalences) == 0 || e.Equivalences[0].Value != "_"+device+":" {
		return
	}

	_, _ = env.Logicals.Delete(table, name, mode)
}
