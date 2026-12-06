package rms

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"sort"
)

// This file records how each volume was mounted and by whom
// (docs/planning/PHASE-148 - volumes among users.md, Decisions 1 and 2).
//
// # VMS's four kinds of volume, for a reader new to VMS
//
// On VMS a volume isn't simply "mounted": MOUNT says for whom.
//
//   - MOUNT/SYSTEM makes it public, a volume every process may use.
//   - MOUNT/GROUP makes it the volume of one UIC group: the processes
//     whose UIC has that group number.
//   - MOUNT/SHARE makes it shareable: each job that wants it mounts it
//     too, and it stays mounted until the last of those jobs dismounts
//     it or ends. The number of jobs is the volume's mount count.
//   - Plain MOUNT makes it private: the device is allocated to one job,
//     and only that job uses it.
//
// A job is a tree of processes: a detached process (its master: an
// interactive login's process, a batch job's, ...) and its
// subprocesses. This package names a job by its master's PID, and keeps
// only those numbers. Which process belongs to which job, which group a
// process is in, and who may do what, are internal/corevms's to decide;
// the mount table only remembers.
//
// govax's own mounts (the system volume, the default volume, --mount,
// STARTUP.COM's) are system volumes: Mount and MountMemory, which take
// no Ownership, make one.

// MountKind is how a volume was mounted: which of VMS's four kinds it is.
type MountKind int

// The four kinds. The zero value is MountSystem, so a mountedVolume that
// no one has given a kind is a system volume, as every volume was before
// kinds existed.
const (
	// MountSystem is MOUNT/SYSTEM's public volume.
	MountSystem MountKind = iota

	// MountGroup is MOUNT/GROUP's volume, for one UIC group.
	MountGroup

	// MountShared is MOUNT/SHARE's volume, for the jobs that mounted it.
	MountShared

	// MountPrivate is plain MOUNT's volume, for one job.
	MountPrivate
)

// String returns the kind's name as MOUNT's qualifier spells it, or
// "PRIVATE" for plain MOUNT's kind, which has no qualifier.
func (k MountKind) String() string {
	switch k {
	case MountSystem:
		return "SYSTEM"
	case MountGroup:
		return "GROUP"
	case MountShared:
		return "SHARE"
	case MountPrivate:
		return "PRIVATE"
	default:
		return fmt.Sprintf("MountKind(%d)", int(k))
	}
}

// Ownership is how a volume was mounted and by whom: what MountAs and
// MountMemoryAs record, and what Ownership (the method) returns.
type Ownership struct {
	// Kind is the volume's kind.
	Kind MountKind

	// Group is the UIC group number of a MountGroup volume, 0 otherwise.
	Group uint16

	// Owner is the PID of the process a MountPrivate volume's device is
	// allocated to: the job's master, or a subprocess that had allocated
	// the device itself (Decision 2). 0 for the other kinds. MountAs
	// takes 0 to mean the job's master, Job.
	Owner uint32

	// Job is the job that mounted a MountShared or MountPrivate volume,
	// named by its master's PID. MountAs reads it; Ownership (the method)
	// returns the first of Jobs here.
	Job uint32

	// Jobs is every job that has a MountShared volume mounted, in the
	// order they mounted it, or the one job of a MountPrivate volume.
	// Ownership (the method) fills it; MountAs ignores it.
	Jobs []uint32
}

// MountCount is the volume's mount count, as SHOW DEVICE and
// DVI$_MOUNTCNT give it: the number of jobs that mounted a shared
// volume, and 1 for any other.
func (o Ownership) MountCount() int {
	if o.Kind == MountShared {
		return len(o.Jobs)
	}

	return 1
}

// Errors of the ownership methods.
var (
	// ErrNoJob: a shared or private mount, or Join or Leave, with no job.
	ErrNoJob = errors.New("a shared or private mount needs a job")

	// ErrNotShared: Join of a volume that isn't MountShared.
	ErrNotShared = errors.New("volume is not mounted shareable")

	// ErrJoined: Join by a job that has the volume mounted already.
	ErrJoined = errors.New("job has the volume mounted already")

	// ErrNotJoined: Leave by a job that doesn't have the volume mounted,
	// or of a system or group volume, which no job has.
	ErrNotJoined = errors.New("job does not have the volume mounted")
)

// checkOwnership checks o for MountAs and returns it as it is to be
// kept: a private volume's Owner defaulted to its job, and Jobs set.
func checkOwnership(o Ownership) (Ownership, error) {
	switch o.Kind {
	case MountSystem:
		return Ownership{Kind: MountSystem}, nil
	case MountGroup:
		return Ownership{Kind: MountGroup, Group: o.Group}, nil
	case MountShared, MountPrivate:
		if o.Job == 0 {
			return Ownership{}, ErrNoJob
		}

		kept := Ownership{Kind: o.Kind, Jobs: []uint32{o.Job}}
		if o.Kind == MountPrivate {
			kept.Owner = o.Owner
			if kept.Owner == 0 {
				kept.Owner = o.Job
			}
		}

		return kept, nil
	default:
		return Ownership{}, fmt.Errorf("rms: unknown mount kind %d", int(o.Kind))
	}
}

// MountAs is Mount, for the volume's kind and owner o: a shared or
// private volume needs o.Job. It fails, and mounts nothing, for an o
// that isn't valid.
func (t *MountTable) MountAs(device, path string, writable bool, o Ownership) error {
	kept, err := checkOwnership(o)
	if err != nil {
		return fmt.Errorf("rms: mounting %s: %w", normalizeDeviceName(device), err)
	}

	if err := t.Mount(device, path, writable); err != nil {
		return err
	}

	t.mounts[normalizeDeviceName(device)].owner = kept

	return nil
}

// MountMemoryAs is MountMemory, for the volume's kind and owner o, as
// MountAs is Mount.
func (t *MountTable) MountMemoryAs(device string, writable bool, opts MemoryVolume, o Ownership) error {
	kept, err := checkOwnership(o)
	if err != nil {
		return fmt.Errorf("rms: mounting %s: %w", normalizeDeviceName(device), err)
	}

	if err := t.MountMemory(device, writable, opts); err != nil {
		return err
	}

	t.mounts[normalizeDeviceName(device)].owner = kept

	return nil
}

// Ownership returns how the volume on device was mounted and by whom,
// and whether anything is mounted there. Its Jobs is a copy, which the
// caller may keep.
func (t *MountTable) Ownership(device string) (Ownership, bool) {
	entry, ok := t.mounts[normalizeDeviceName(device)]
	if !ok {
		return Ownership{}, false
	}

	o := entry.owner
	o.Jobs = slices.Clone(o.Jobs)

	if len(o.Jobs) > 0 {
		o.Job = o.Jobs[0]
	}

	return o, true
}

// Join adds job to the jobs that have the shared volume on device
// mounted: a second MOUNT/SHARE. It fails if nothing is mounted there,
// if the volume isn't MountShared (ErrNotShared), or if job has it
// mounted already (ErrJoined).
func (t *MountTable) Join(device string, job uint32) error {
	key := normalizeDeviceName(device)

	entry, ok := t.mounts[key]

	switch {
	case !ok:
		return fmt.Errorf("rms: %s: not mounted", key)
	case job == 0:
		return fmt.Errorf("rms: %s: %w", key, ErrNoJob)
	case entry.owner.Kind != MountShared:
		return fmt.Errorf("rms: %s: %w", key, ErrNotShared)
	case slices.Contains(entry.owner.Jobs, job):
		return fmt.Errorf("rms: %s: %w", key, ErrJoined)
	}

	entry.owner.Jobs = append(entry.owner.Jobs, job)

	return nil
}

// Leave takes job off the jobs that have the shared or private volume on
// device mounted, and dismounts the volume if no job is left: DISMOUNT
// of a shared or private volume, and the end of a job (Decisions 6 and
// 7). It reports whether the volume was dismounted.
//
// A volume that would be dismounted with files open isn't, and job stays
// on it: the error is Dismount's *FilesOpenError. With force, it is
// dismounted anyway, as DismountAll does. Leaving a shared volume that
// other jobs keep mounted always succeeds, whatever is open (Decision 6).
//
// It fails if nothing is mounted on device, or if job doesn't have the
// volume mounted (ErrNotJoined), which is always so of a system or group
// volume.
func (t *MountTable) Leave(device string, job uint32, force bool) (bool, error) {
	key := normalizeDeviceName(device)

	entry, ok := t.mounts[key]
	if !ok {
		return false, fmt.Errorf("rms: %s: not mounted", key)
	}

	i := slices.Index(entry.owner.Jobs, job)
	if job == 0 || i < 0 {
		return false, fmt.Errorf("rms: %s: %w", key, ErrNotJoined)
	}

	if len(entry.owner.Jobs) > 1 {
		entry.owner.Jobs = slices.Delete(entry.owner.Jobs, i, i+1)

		return false, nil
	}

	if err := t.dismount(key, force); err != nil {
		return false, err
	}

	return true, nil
}

// MountsOf returns the devices, without colons and in name order, whose
// shared or private volumes job has mounted: what the end of the job
// leaves (Decision 7).
func (t *MountTable) MountsOf(job uint32) []string {
	var devices []string

	if job == 0 {
		return nil
	}

	for key, entry := range t.mounts {
		if slices.Contains(entry.owner.Jobs, job) {
			devices = append(devices, key)
		}
	}

	sort.Strings(devices)

	return devices
}

// ContainerPath returns the host path of the container file mounted on
// device, as Mount was given it, and whether a container is mounted
// there: false for a RAM disk's volume, or nothing mounted.
func (t *MountTable) ContainerPath(device string) (string, bool) {
	entry, ok := t.mounts[normalizeDeviceName(device)]
	if !ok || entry.path == "" {
		return "", false
	}

	return entry.path, true
}

// SameContainer reports whether path names the container file mounted on
// device: the same file once both are made absolute and clean. A second
// MOUNT/SHARE may name the volume by its container (Decision 3).
func (t *MountTable) SameContainer(device, path string) bool {
	have, ok := t.ContainerPath(device)
	if !ok || path == "" {
		return false
	}

	a, errA := filepath.Abs(have)
	b, errB := filepath.Abs(path)

	return errA == nil && errB == nil && a == b
}
