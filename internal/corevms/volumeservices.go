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
}

// VolumeServices is the mount engine as the volume services call it.
// Mount carries out a $MOUNT of items for env's process, and Dismount a
// $DISMOU of device with DMT$M_ flags; each returns the service's
// condition value, having written what the service writes to the
// process's SYS$OUTPUT.
type VolumeServices interface {
	Mount(env *Environment, items MountItems) uint32
	Dismount(env *Environment, device string, flags uint32) uint32
}
