package rms

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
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
//     too, and it stays mounted until the last of those mounts is
//     dismounted, or its job ends. The number of mounts is the volume's
//     mount count.
//   - Plain MOUNT makes it private: the device is allocated to one job,
//     and only that job uses it.
//
// A system or group volume may be mounted again with MOUNT/SHARE, as a
// shared one is: VMS 7.1 counted each such mount, and a job's own
// DISMOUNT took its own away (testdata/vol148, the phase doc's A.9).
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

	// Jobs has an entry for each mount a job made, in the order they were
	// made: a MountShared volume's first MOUNT/SHARE and every later one,
	// the one job of a MountPrivate volume, and a system or group
	// volume's MOUNT/SHAREs. A job appears once for each of its mounts.
	// Ownership (the method) fills it; MountAs ignores it.
	Jobs []uint32

	// BaseGone is set for a system or group volume whose own /SYSTEM or
	// /GROUP mount has been dismounted while jobs' MOUNT/SHAREs keep it
	// mounted. The zero value, false, is a mount that still counts.
	BaseGone bool
}

// hasBase reports whether o's /SYSTEM or /GROUP mount is one of its
// mounts: a system or group volume's, until DropBase.
func (o Ownership) hasBase() bool {
	return (o.Kind == MountSystem || o.Kind == MountGroup) && !o.BaseGone
}

// MountCount is the volume's mount count, as SHOW DEVICE and
// DVI$_MOUNTCNT give it: every mount a job made (Jobs), and a system or
// group volume's own mount while it counts.
func (o Ownership) MountCount() int {
	n := len(o.Jobs)
	if o.hasBase() {
		n++
	}

	return n
}

// MountsBy returns how many of the volume's mounts job made.
func (o Ownership) MountsBy(job uint32) int {
	n := 0

	for _, j := range o.Jobs {
		if j == job {
			n++
		}
	}

	return n
}

// Errors of the ownership methods.
var (
	// ErrNoJob: a shared or private mount, or Join or Leave, with no job.
	ErrNoJob = errors.New("a shared or private mount needs a job")

	// ErrNotShared: Join of a private volume, which can't be shared.
	ErrNotShared = errors.New("volume is not mounted shareable")

	// ErrNotJoined: Leave by a job that has no mount of the volume.
	ErrNotJoined = errors.New("job does not have the volume mounted")

	// ErrNoBase: DropBase of a volume whose own /SYSTEM or /GROUP mount
	// is gone, or that is shared or private.
	ErrNoBase = errors.New("volume has no system or group mount")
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

// Join is a MOUNT/SHARE of the volume on device by job: one more mount,
// job's. A shared, group, or system volume may be joined, by any job,
// and by a job that has it mounted already (VMS 7.1 counted that one
// too: testdata/vol148's M03). It fails if nothing is mounted there, or
// if the volume is private (ErrNotShared).
func (t *MountTable) Join(device string, job uint32) error {
	key := normalizeDeviceName(device)

	entry, ok := t.mounts[key]

	switch {
	case !ok:
		return fmt.Errorf("rms: %s: not mounted", key)
	case job == 0:
		return fmt.Errorf("rms: %s: %w", key, ErrNoJob)
	case entry.owner.Kind == MountPrivate:
		return fmt.Errorf("rms: %s: %w", key, ErrNotShared)
	}

	entry.owner.Jobs = append(entry.owner.Jobs, job)

	return nil
}

// Leave takes one of job's mounts of the volume on device away, and
// dismounts the volume if no mount is left: DISMOUNT by a job that has
// the volume mounted (Decisions 6 and 7). It reports whether the volume
// was dismounted.
//
// A volume that would be dismounted with files open isn't, and the mount
// stays: the error is Dismount's *FilesOpenError. With force, it is
// dismounted anyway, as DismountAll does. Taking a mount away that leaves
// others always succeeds, whatever is open (Decision 6).
//
// It fails if nothing is mounted on device, or if job has no mount of
// the volume (ErrNotJoined).
func (t *MountTable) Leave(device string, job uint32, force bool) (bool, error) {
	return t.leave(device, job, force, false)
}

// LeaveAll is Leave of every one of job's mounts of the volume on device
// at once: the end of the job (Decision 7).
func (t *MountTable) LeaveAll(device string, job uint32, force bool) (bool, error) {
	return t.leave(device, job, force, true)
}

// leave is Leave, and with all LeaveAll.
func (t *MountTable) leave(device string, job uint32, force, all bool) (bool, error) {
	key := normalizeDeviceName(device)

	entry, ok := t.mounts[key]
	if !ok {
		return false, fmt.Errorf("rms: %s: not mounted", key)
	}

	i := slices.Index(entry.owner.Jobs, job)
	if job == 0 || i < 0 {
		return false, fmt.Errorf("rms: %s: %w", key, ErrNotJoined)
	}

	left := slices.Clone(entry.owner.Jobs)
	if all {
		left = slices.DeleteFunc(left, func(j uint32) bool { return j == job })
	} else {
		left = slices.Delete(left, i, i+1)
	}

	return t.settle(key, entry, left, entry.owner.BaseGone, force)
}

// DropBase takes a system or group volume's own /SYSTEM or /GROUP mount
// away, and dismounts the volume if no mount is left: DISMOUNT by a
// process with the privilege, when its job has no mount of its own. It
// reports whether the volume was dismounted. It fails if nothing is
// mounted on device, or if the volume has no such mount (ErrNoBase);
// files open refuse it as they do Leave.
func (t *MountTable) DropBase(device string, force bool) (bool, error) {
	key := normalizeDeviceName(device)

	entry, ok := t.mounts[key]
	if !ok {
		return false, fmt.Errorf("rms: %s: not mounted", key)
	}

	if !entry.owner.hasBase() {
		return false, fmt.Errorf("rms: %s: %w", key, ErrNoBase)
	}

	return t.settle(key, entry, entry.owner.Jobs, true, force)
}

// settle gives the volume on key the mounts jobs and baseGone, or, if
// that leaves none, dismounts it; nothing changes if the dismount fails.
func (t *MountTable) settle(key string, entry *mountedVolume, jobs []uint32, baseGone, force bool) (bool, error) {
	next := entry.owner
	next.Jobs, next.BaseGone = jobs, baseGone

	if next.MountCount() > 0 {
		entry.owner = next

		return false, nil
	}

	if err := t.dismount(key, force); err != nil {
		return false, err
	}

	return true, nil
}

// SetOwner makes pid the owner of the private volume on device: a
// subprocess's volume passes to its job's master when it ends (VMS 7.1:
// testdata/vol148's S12). It does nothing to a volume that isn't
// private.
func (t *MountTable) SetOwner(device string, pid uint32) {
	if entry, ok := t.mounts[normalizeDeviceName(device)]; ok && entry.owner.Kind == MountPrivate {
		entry.owner.Owner = pid
	}
}

// SameLabel finds a mounted volume that keeps a new mount from using
// label: one with the same label, in the same domain as a mount of
// ownership o would be. VMS requires a disk's label to be unique within
// a domain (the DCL Dictionary's MOUNT, "Parameters"): MOUNT defines
// DISK$label for the volume, and two volumes of one domain would claim
// the one name. It returns the other volume's device, without a colon,
// and true; except, the device being mounted, is not looked at.
//
// The domain is every volume that isn't private: the system volumes,
// the group volumes, and the shared ones, whichever jobs mounted them.
//
//   - A /SYSTEM or /GROUP mount is refused a label that any of them
//     has. VMS 7.1 refused a /GROUP mount of a label that a system
//     volume had, and a /SYSTEM mount of one that a group volume had
//     (testdata/dcl211's V07 and V08), and both of a label that a
//     shared volume had (testdata/dcl211b's V22 and V24). Two group
//     volumes clash only within one UIC group, which is the
//     Dictionary's example ("disks mounted by different members of the
//     same group using the /GROUP qualifier must be unique"); whether a
//     system volume clashes with another group's volume is unconfirmed,
//     and here it does.
//   - A MOUNT/SHARE of a label that one of them has joins that volume
//     instead (ShareableLabel), so a shared mount is refused only what
//     it can't join.
//
// A volume marked for dismount keeps its label from a /SYSTEM or /GROUP
// mount until it is gone, though its DISK$label name is gone already:
// VMS 7.1's /SYSTEM mount of a second volume with a marked system
// volume's label said VOLALRMNT (testdata/dcl211b's V28). A shared
// mount doesn't join a marked volume, and isn't refused by one
// (unconfirmed). The marked volume's own drive is another matter: a
// mount of it says DEVMOUNT (testdata/mnt193b's K01, dcl211b's V28).
//
// A private volume is in no domain, and may have any label: VMS 7.1
// mounted two private volumes of one label in one job, and a private
// volume beside a group or a shared one of its label, either first
// (testdata/dcl211b's V21 and V25 to V27). Labels are compared as the
// home block holds them, 12 characters, without their trailing blanks.
func (t *MountTable) SameLabel(label string, o Ownership, except string) (string, bool) {
	if o.Kind == MountPrivate {
		return "", false
	}

	label = strings.TrimRight(label, " ")
	skip := normalizeDeviceName(except)

	var found []string

	for key, entry := range t.mounts {
		if key == skip || entry.Volume == nil || len(entry.Volume.Devices) == 0 {
			continue
		}

		// A marked volume refuses only a system or group mount.
		if entry.marked && o.Kind == MountShared {
			continue
		}

		if !sameLabelDomain(entry.owner, o) {
			continue
		}

		if strings.TrimRight(entry.Volume.Devices[0].Home.VolumeName, " ") == label {
			found = append(found, key)
		}
	}

	if len(found) == 0 {
		return "", false
	}

	// The first in name order, so that the answer doesn't depend on a
	// map's order.
	sort.Strings(found)

	return found[0], true
}

// sameLabelDomain reports whether a volume mounted with ownership have
// and a new mount of ownership o are in one domain of labels
// (SameLabel).
func sameLabelDomain(have, o Ownership) bool {
	public := func(k MountKind) bool { return k == MountSystem || k == MountGroup }

	switch {
	case have.Kind == MountPrivate || o.Kind == MountPrivate:
		return false
	case public(have.Kind) && public(o.Kind):
		return have.Kind != MountGroup || o.Kind != MountGroup || have.Group == o.Group
	}

	// A shared volume and any other that isn't private.
	return true
}

// ShareableLabel finds a mounted volume that a MOUNT/SHARE of label
// joins: a shared, group, or system volume with that label, on a device
// other than except. VMS 7.1's MOUNT/SHARE DUA3: of a label that the
// shared volume on DUA2: had said "mounted on _DUA2:" and raised that
// volume's mount count, the pack in DUA3: left alone (testdata/dcl211's
// V03, and V10 for a group volume). It returns the device, without a
// colon, the first in name order.
func (t *MountTable) ShareableLabel(label, except string) (string, bool) {
	label = strings.TrimRight(label, " ")
	skip := normalizeDeviceName(except)

	var found []string

	for key, entry := range t.mounts {
		if key == skip || entry.marked || entry.Volume == nil || len(entry.Volume.Devices) == 0 ||
			entry.owner.Kind == MountPrivate {
			continue
		}

		if strings.TrimRight(entry.Volume.Devices[0].Home.VolumeName, " ") == label {
			found = append(found, key)
		}
	}

	if len(found) == 0 {
		return "", false
	}

	sort.Strings(found)

	return found[0], true
}

// MountsOf returns the devices, without colons and in name order, of the
// volumes job has a mount of: what the end of the job leaves (Decision
// 7).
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

// ContainerPaths returns the host paths of every container file mounted
// or attached to a drive (attach.go), as they were given, in device
// order: no RAM disk's. A multiuser system's start checks their modes
// (docs/SECURITY.md, finding S1-11).
func (t *MountTable) ContainerPaths() []string {
	byDevice := map[string]string{}

	for key, entry := range t.mounts {
		if entry.path != "" {
			byDevice[key] = entry.path
		}
	}

	for key, a := range t.attached {
		byDevice[key] = a.Path
	}

	devices := make([]string, 0, len(byDevice))
	for key := range byDevice {
		devices = append(devices, key)
	}

	sort.Strings(devices)

	paths := make([]string, len(devices))
	for i, device := range devices {
		paths[i] = byDevice[device]
	}

	return paths
}

// SameContainer reports whether path names the container file mounted on
// device: by the file's identity when the drive has it attached
// (attach.go), else the same path once both are made absolute and clean.
// A second MOUNT/SHARE may name the volume by its container (Phase 148's
// Decision 3).
func (t *MountTable) SameContainer(device, path string) bool {
	if path == "" {
		return false
	}

	if a, ok := t.attached[normalizeDeviceName(device)]; ok {
		info, err := os.Stat(path)

		return err == nil && os.SameFile(info, a.info)
	}

	have, ok := t.ContainerPath(device)
	if !ok {
		return false
	}

	a, errA := filepath.Abs(have)
	b, errB := filepath.Abs(path)

	return errA == nil && errB == nil && a == b
}
