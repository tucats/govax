package corevms

import (
	"slices"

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

// The statuses of VolumeReach's refusals.
var (
	ssDevAllocated  = vmsdef.Symbols["SS$_DEVALLOC"]
	ssDevNotMounted = vmsdef.Symbols["SS$_DEVNOTMOUNT"]
)

// VolumeReach is the rule of who reaches a mounted volume (Decision 4):
// 0 if env's process may use the volume on device, or the status that
// refuses it. A system volume is every process's; a group volume, the
// processes' of its UIC group; a shared volume, the processes' of the
// jobs that mounted it; and a private volume, its owner's and its
// owner's subprocesses', at any depth (the Internals book's exception
// for a subprocess, section 18.1.1.1). Another's private volume is
// SS$_DEVALLOC, as its device is allocated; another's group or shared
// volume is SS$_DEVNOTMOUNT, as it isn't mounted for the caller (both
// unconfirmed). A device with nothing mounted is 0: what the caller does
// with an unmounted device is its own affair.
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
		return 0
	}

	switch o.Kind {
	case rms.MountGroup:
		if env.UICGroup() != o.Group {
			return ssDevNotMounted
		}
	case rms.MountShared:
		if !slices.Contains(o.Jobs, env.JobMaster()) {
			return ssDevNotMounted
		}
	case rms.MountPrivate:
		if !env.InTreeOf(o.Owner) {
			return ssDevAllocated
		}
	}

	return 0
}
