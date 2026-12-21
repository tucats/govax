package corevms

// The volume services, $MOUNT and $DISMOU (docs/planning/PHASE-193 -
// mount services.md, Decision 2). VMS keeps them in shareable images,
// MOUNTSHR.EXE and DISMNTSHR.EXE, whose routines are internal/mountrtl's;
// the work itself, the mount engine, is internal/dclcmd's, where the
// device checks, the containers, and the alarms it uses are. The System
// carries the engine as VolumeServices, set by the console when it makes
// the machine, so that the images' routines reach it without importing
// dclcmd.

// MountItems is a $MOUNT call's item list, decoded: what each item code
// gave, as Go values. Items lists every item code the list held, in its
// order, for the rules about the ones that change nothing on govax.
type MountItems struct {
	// Devices are the MNT$_DEVNAM items, Labels the MNT$_VOLNAM items.
	Devices, Labels []string

	// LogicalName is MNT$_LOGNAM's, Comment MNT$_COMMENT's, and
	// VolumeSet MNT$_VOLSET's.
	LogicalName, Comment, VolumeSet string

	// Flags is MNT$_FLAGS' first longword (MNT$M_), Flags2 its second
	// (MNT2$M_), zero when the item is shorter.
	Flags, Flags2 uint32

	// Owner is MNT$_OWNER's UIC, when HasOwner; Protection MNT$_VPROT's
	// mask, when HasProtection.
	Owner         uint32
	HasOwner      bool
	Protection    uint16
	HasProtection bool

	// Items are the item codes, in the list's order.
	Items []uint16

	// BlockSize is MNT$_BLOCKSIZE's value, 0 when the list has none;
	// Density MNT$_DENSITY's, in bits per inch, when HasDensity.
	BlockSize  uint32
	Density    uint32
	HasDensity bool

	// RecordSize is MNT$_RECORDSIZ's value, 0 when the list has none.
	RecordSize uint32

	// Container is the container GOVAX$MOUNT_CONTAINER puts in the drive
	// for the mount (internal/mountrtl's container.go); no item code
	// gives one, so a $MOUNT never reaches a host file.
	Container string
}

// VolumeServices is the mount engine as the volume services call it.
// Mount carries out a $MOUNT of items for env's process, and Dismount a
// $DISMOU of device with DMT$M_ flags; each returns the service's
// condition value, having written what the service writes to the
// process's SYS$OUTPUT. A mount that waits for an operator returns a
// MountPending instead of a value.
type VolumeServices interface {
	// NeedsLabel reports whether a $MOUNT of device must name the
	// volume's label (MNT$_VOLNAM): a RAM disk, govax's own, needn't.
	NeedsLabel(env *Environment, device string) bool

	// TapeDrive reports whether device is a tape drive, whose mount
	// may be foreign (MNT$M_FOREIGN) and take a tape's items.
	TapeDrive(env *Environment, device string) bool

	Mount(env *Environment, items MountItems) (uint32, MountPending)
	Dismount(env *Environment, device string, flags uint32) uint32
}

// MountPending is an operator-assisted mount waiting for an operator's
// answer or a change in the drive (docs/planning/PHASE-193 - mount
// services.md, Decision 7). $MOUNT waits in the calling process until
// Ready reports true, then calls Next, which takes the mount up again:
// done with the service's condition value, or waiting again. Cancel
// gives it up, as image rundown does (OPRQSTCAN, the request canceled).
type MountPending interface {
	Ready() bool
	Next() (status uint32, done bool)
	Cancel()
}
