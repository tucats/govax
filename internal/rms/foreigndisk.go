package rms

import (
	"errors"
	"fmt"
	"strings"
)

// A disk mounted foreign (docs/planning/PHASE-202 - image and
// incremental backup.md, subtask 9): MOUNT/FOREIGN of a disk drive
// holding a container. Nothing reads the pack as a Files-11 volume while
// it is mounted foreign; it's the drive's blocks, for a program that
// reads and writes them itself. BACKUP/IMAGE and BACKUP/PHYSICAL write
// their output to a disk mounted that way.
//
// A foreign disk's mount is kept apart from the volumes' (t.mounts), so
// nothing that expects an open Files-11 volume ever finds one that has
// none. What a mount refuses (Attach, Detach) refuses either kind.

// ForeignDisk is a disk's foreign mount.
type ForeignDisk struct {
	// Writable says the mount may write: not mounted /NOWRITE, and the
	// drive not write-locked when it was mounted.
	Writable bool

	// Owner is the mount's kind and who made it, as a volume's.
	Owner Ownership

	// Label is the volume's name: the label MOUNT was given, else the
	// one in the pack's home block, as VMS 7.1's MOUNT/FOREIGN of a
	// Files-11 pack said "OTHER mounted on _SIMVAX$DUA3:"
	// (testdata/inc202's R03); "" for neither.
	Label string

	// LogicalName is the logical name MOUNT defined for the disk (its
	// third parameter), in LogicalTable; "" for none.
	LogicalName, LogicalTable string
}

// ErrForeignMounted is a foreign disk's refusal of what needs its drive
// free or its volume mounted Files-11.
var ErrForeignMounted = errors.New("the disk is mounted foreign")

// MountForeignDisk records m as the foreign mount of device's drive,
// which holds a disk's container. It fails with a *NoMediumError for an
// empty drive, a *VolumeMountedError for one with a volume mounted (as
// a volume or foreign), and ErrNoJob for a private or shared mount
// without a job. A write-locked drive's mount can't write.
func (t *MountTable) MountForeignDisk(device string, m ForeignDisk) error {
	key := normalizeDeviceName(device)

	a, ok := t.attached[key]
	if !ok || a.tape != nil {
		return &NoMediumError{Device: key}
	}

	if _, mounted := t.mounts[key]; mounted {
		return &VolumeMountedError{Device: key}
	}

	if _, mounted := t.foreignDisks[key]; mounted {
		return &VolumeMountedError{Device: key}
	}

	owner, err := checkOwnership(m.Owner)
	if err != nil {
		return fmt.Errorf("rms: mounting %s: %w", key, err)
	}

	m.Owner = owner

	if a.WriteLocked {
		m.Writable = false
	}

	if strings.TrimSpace(m.Label) == "" {
		if id, known := t.AttachedIdentity(key); known {
			m.Label = strings.TrimRight(id.Label, " ")
		}
	}

	if t.foreignDisks == nil {
		t.foreignDisks = map[string]*ForeignDisk{}
	}

	t.foreignDisks[key] = &m
	t.markUsed(key)

	return nil
}

// ForeignDiskMounted is the foreign mount of device's drive, and whether
// it has one.
func (t *MountTable) ForeignDiskMounted(device string) (ForeignDisk, bool) {
	if t == nil {
		return ForeignDisk{}, false
	}

	m, ok := t.foreignDisks[normalizeDeviceName(device)]
	if !ok {
		return ForeignDisk{}, false
	}

	return *m, true
}

// SetForeignDiskName records the logical name MOUNT defined in table for
// device's foreign mount, for its DISMOUNT to delete; it does nothing
// for a drive without one.
func (t *MountTable) SetForeignDiskName(device, table, name string) {
	if m, ok := t.foreignDisks[normalizeDeviceName(device)]; ok {
		m.LogicalTable, m.LogicalName = table, name
	}
}

// DismountForeignDisk ends device's foreign mount, the container left in
// the drive unless it is the mount's own (MOUNT/CONTAINER's), which goes
// with it. It fails for a drive without one.
func (t *MountTable) DismountForeignDisk(device string) error {
	key := normalizeDeviceName(device)

	if _, ok := t.foreignDisks[key]; !ok {
		return fmt.Errorf("rms: %s: not mounted foreign", key)
	}

	delete(t.foreignDisks, key)

	return t.endMount(key)
}
