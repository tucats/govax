package rms

import "fmt"

// Tapes mounted foreign (docs/planning/PHASE-198 - magtape driver.md,
// Decision 8).
//
// A tape mounted foreign holds no volume that govax reads: VMS's MOUNT
// /FOREIGN only says that the drive's reel is in a program's hands, to
// read and write block by block through the magtape driver ($QIO's
// logical functions, which a foreign tape lets any process with access
// to the drive issue without LOG_IO). So the mount is a record of who
// mounted the reel and how, kept here beside the disks' mounts but apart
// from them: a disk's mount is a Files-11 volume, which nothing here
// has. (A labeled tape's mount, an ANSI volume, is Phase 199's.)

// TapeMount is a tape drive's mount.
type TapeMount struct {
	// Foreign says the tape is mounted foreign (the only kind so far).
	Foreign bool

	// Writable says the mount may write: not mounted /NOWRITE, and the
	// reel not write-locked when it was mounted.
	Writable bool

	// NoUnload says DISMOUNT leaves the reel in the drive (MOUNT
	// /NOUNLOAD).
	NoUnload bool

	// Owner is the mount's kind and who made it, as a disk volume's.
	Owner Ownership

	// Label is the label MOUNT was given (its second parameter), which a
	// foreign mount keeps as the volume's name without reading one from
	// the tape (testdata/drv198's M01); "" for none.
	Label string

	// LogicalName is the logical name MOUNT defined for the tape (its
	// third parameter), in LogicalTable; "" for none.
	LogicalName, LogicalTable string
}

// TapeMountedError is a tape mount of a drive that has one already.
type TapeMountedError struct {
	Device string
}

func (e *TapeMountedError) Error() string {
	return fmt.Sprintf("rms: %s: a tape is mounted already", e.Device)
}

// MountTapeForeign records m as device's mount, its reel acknowledged
// (PackAck) as a mount's first step and its first block read, as MOUNT
// reads it for a label, which sets the density (TapeDensity). It fails with a *NoMediumError for
// an empty drive, a *TapeMountedError for one mounted already, and
// ErrNoJob for a private or shared mount without a job.
func (t *MountTable) MountTapeForeign(device string, m TapeMount) error {
	key := normalizeDeviceName(device)

	if _, mounted := t.tapeMounts[key]; mounted {
		return &TapeMountedError{Device: key}
	}

	u := t.TapeUnit(key)
	if r := u.PackAck(); r.Outcome == TapeNoReel {
		return &NoMediumError{Device: key}
	}

	u.labelRead()

	if tape, ok := t.Tape(key); ok && tape.WriteLocked() {
		m.Writable = false
	}

	m.Foreign = true

	// The mount's owner kept as a disk volume's is: a private mount's
	// owner its job's master unless given, and its jobs listed.
	owner, err := checkOwnership(m.Owner)
	if err != nil {
		return err
	}

	m.Owner = owner

	if t.tapeMounts == nil {
		t.tapeMounts = map[string]*TapeMount{}
	}

	t.tapeMounts[key] = &m

	return nil
}

// TapeMounted is device's tape mount, and whether it has one.
func (t *MountTable) TapeMounted(device string) (TapeMount, bool) {
	m, ok := t.tapeMounts[normalizeDeviceName(device)]
	if !ok {
		return TapeMount{}, false
	}

	return *m, true
}

// SetTapeMountName records the logical name MOUNT defined, in table,
// for device's tape mount, for DISMOUNT to delete.
func (t *MountTable) SetTapeMountName(device, table, name string) {
	if m, ok := t.tapeMounts[normalizeDeviceName(device)]; ok {
		m.LogicalTable, m.LogicalName = table, name
	}
}

// DismountTape ends device's tape mount, leaving the reel where it is
// (the caller unloads it, TapeUnit.Unload, unless the mount said
// NoUnload). A drive with no tape mounted is a no-op.
func (t *MountTable) DismountTape(device string) {
	delete(t.tapeMounts, normalizeDeviceName(device))
}
