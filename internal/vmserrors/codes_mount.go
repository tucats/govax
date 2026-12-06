package vmserrors

// MOUNT facility message IDs -- the console's MOUNT command and the
// default volume govax mounts at startup (internal/dclcmd/defvolume.go).
// Private: only the composite MOUNT_* codes below are part of this
// package's public API.
const (
	mountMounted uint32 = iota + 1
	mountWriteLock
	mountCreated
	mountNoDefault
	mountNoDir
	mountNoSysVol
	mountSysReadOnly
	mountSysInit
	mountSysFiles
	mountSysKept
	mountSysUpdated
	mountIncVolLabel
)

// MOUNT facility status codes.
const (
	// MOUNT_MOUNTED reports a volume mounted on a device, worded as VMS's
	// MOUNT reports it: "WORK mounted on _DUA0:".
	MOUNT_MOUNTED = MOUNTFacility<<FacilityPosition | mountMounted<<MessagePosition | StatusInfo
	// MOUNT_WRITELOCK reports, before MOUNT_MOUNTED, a volume that could
	// only be mounted read-only.
	MOUNT_WRITELOCK = MOUNTFacility<<FacilityPosition | mountWriteLock<<MessagePosition | StatusInfo
	// MOUNT_CREATED reports a container govax created and initialized for
	// the default volume because it didn't exist yet (govax's own).
	MOUNT_CREATED = MOUNTFacility<<FacilityPosition | mountCreated<<MessagePosition | StatusInfo
	// MOUNT_NODEFAULT reports a configured default volume that can't be
	// used; its cause says why. Startup goes on without it.
	MOUNT_NODEFAULT = MOUNTFacility<<FacilityPosition | mountNoDefault<<MessagePosition | StatusWarning
	// MOUNT_NODIR reports a default volume's configured directory that
	// isn't on the volume; the default directory is the MFD instead.
	MOUNT_NODIR = MOUNTFacility<<FacilityPosition | mountNoDir<<MessagePosition | StatusWarning
	// MOUNT_NOSYSVOL reports a system volume that can't be used
	// (docs/planning/PHASE-87 - system volume.md, Decision 1); its cause says why.
	// govax starts from its built-in files instead.
	MOUNT_NOSYSVOL = MOUNTFacility<<FacilityPosition | mountNoSysVol<<MessagePosition | StatusWarning
	// MOUNT_SYSREADONLY reports a system volume another govax session
	// holds, mounted read-only (Decision 7).
	MOUNT_SYSREADONLY = MOUNTFacility<<FacilityPosition | mountSysReadOnly<<MessagePosition | StatusInfo
	// MOUNT_SYSINIT reports a system volume made again by
	// --system-initialize, and where the old one went (Decision 10).
	MOUNT_SYSINIT = MOUNTFacility<<FacilityPosition | mountSysInit<<MessagePosition | StatusInfo
	// MOUNT_SYSFILES reports a system volume that couldn't be filled or
	// refreshed (Decision 3): a file that couldn't be read or written, or a
	// damaged manifest; its cause says which. The volume stays mounted.
	MOUNT_SYSFILES = MOUNTFacility<<FacilityPosition | mountSysFiles<<MessagePosition | StatusWarning
	// MOUNT_SYSKEPT reports a file on the system volume the user changed,
	// which a newer copy in this govax didn't replace (Decision 3); said
	// once for each new copy.
	MOUNT_SYSKEPT = MOUNTFacility<<FacilityPosition | mountSysKept<<MessagePosition | StatusInfo
	// MOUNT_SYSUPDATED reports the files the refresh wrote on a system
	// volume that was there already: newer copies, and missing files.
	MOUNT_SYSUPDATED = MOUNTFacility<<FacilityPosition | mountSysUpdated<<MessagePosition | StatusInfo
	// MOUNT_INCVOLLABEL reports a MOUNT whose label isn't the volume's,
	// with SS$_INCVOLLABEL's text: a RAM disk mounted again under another
	// label (docs/planning/PHASE-96 - RAM disk.md, Decision 6).
	MOUNT_INCVOLLABEL = MOUNTFacility<<FacilityPosition | mountIncVolLabel<<MessagePosition | StatusSevere

	// MOUNT_DEVALLOC and MOUNT_DEVMOUNT are VMS's own: MOUNT's refusals of
	// a device another job has allocated, and of one with a volume mounted
	// already. Each is a system message (SS$_DEVALLOC, SS$_DEVMOUNT) at
	// severity F under MOUNT's facility number, 114, as VMS 7.1 gave them
	// (%X10720844 and %X1072006C: testdata/vol148's J07 and M04).
	//
	// They are VMS's layout, the facility in bits 16 to 27, not govax's
	// own (FacilityPosition), so that $STATUS and F$MESSAGE agree with
	// VMS's.
	MOUNT_DEVALLOC = vmsMountFacility<<16 | 0x0844
	MOUNT_DEVMOUNT = vmsMountFacility<<16 | 0x006C
)

// vmsMountFacility is VMS's number for MOUNT's facility, which its
// shared-message statuses carry; govax's own MOUNT messages use
// MOUNTFacility.
const vmsMountFacility = 114

func init() {
	DefineMessage(MOUNT_MOUNTED, MOUNTFacility, "MOUNTED", "!S mounted on !S")
	DefineMessage(MOUNT_WRITELOCK, MOUNTFacility, "WRITELOCK", "volume is write locked")
	DefineMessage(MOUNT_CREATED, MOUNTFacility, "CREATED", "container !S created as an !S volume labeled !S")
	DefineMessage(MOUNT_NODEFAULT, MOUNTFacility, "NODEFAULT", "default volume !S not mounted")
	DefineMessage(MOUNT_NODIR, MOUNTFacility, "NODIR", "directory !S not found on !S; using [000000]")
	DefineMessage(MOUNT_NOSYSVOL, MOUNTFacility, "NOSYSVOL", "system volume !S not mounted")
	DefineMessage(MOUNT_SYSREADONLY, MOUNTFacility, "SYSREADONLY",
		"system volume !S is in use by another govax session; mounted read-only")
	DefineMessage(MOUNT_SYSINIT, MOUNTFacility, "SYSINIT", "system volume !S initialized again; the old one is !S")
	DefineMessage(MOUNT_SYSFILES, MOUNTFacility, "SYSFILES", "system volume !S could not be brought up to date")
	DefineMessage(MOUNT_SYSKEPT, MOUNTFacility, "SYSKEPT", "!S was changed, govax's new version not installed")
	DefineMessage(MOUNT_INCVOLLABEL, MOUNTFacility, "INCVOLLABEL", "incorrect volume label")
	DefineMessage(MOUNT_DEVALLOC, MOUNTFacility, "DEVALLOC", "device already allocated to another user")
	DefineMessage(MOUNT_DEVMOUNT, MOUNTFacility, "DEVMOUNT", "device is already mounted")
	DefineMessage(MOUNT_SYSUPDATED, MOUNTFacility, "SYSUPDATED", "!S on system volume !S updated by this govax")
}
