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
	mountBadHomBlk
	mountUnkDev
	mountQuotaFNF
	mountVolIdent
	mountNoOper
	mountNotListed
	mountBadList
	mountDriveFull
	mountInUse
	mountNotRegular
	mountNotBlocks
	mountOpenIn
	mountNoDisk
	mountRAMDisk
	mountOprqst
	mountOpreply
	mountNoOpr
	mountOprqstCan
	mountRqstDon
	mountBadReply

	// Phase 197: CREATEDISK, an attach asked to make a disk drive's
	// container (dclcmd's containers.go).
	mountCreateDisk

	// ISTAPE and ISDISK, a container attached to the wrong kind of
	// drive (rms's WrongKindError).
	mountIsTape
	mountIsDisk

	// Phase 203: STEPDISK and NOSERIES, a stepping attach of a disk
	// drive or of a name with no number (dclcmd's containers.go).
	mountStepDisk
	mountNoSeries

	// Phase 207: BUSY, a container another govax process has.
	mountBusy
)

// MountContainerCodes are MOUNT/CONTAINER's refusals, by ident, the same
// idents as SYSMAN's CONTAINER ATTACH (dclcmd's ContainerMessage), with
// govax's numbers under MOUNT's facility at severity F.
var MountContainerCodes = map[string]uint32{
	"NOOPER":     MOUNTFacility<<FacilityPosition | mountNoOper<<MessagePosition | StatusSevere,
	"NOTLISTED":  MOUNTFacility<<FacilityPosition | mountNotListed<<MessagePosition | StatusSevere,
	"BADLIST":    MOUNTFacility<<FacilityPosition | mountBadList<<MessagePosition | StatusSevere,
	"DRIVEFULL":  MOUNTFacility<<FacilityPosition | mountDriveFull<<MessagePosition | StatusSevere,
	"INUSE":      MOUNTFacility<<FacilityPosition | mountInUse<<MessagePosition | StatusSevere,
	"BUSY":       MOUNTFacility<<FacilityPosition | mountBusy<<MessagePosition | StatusSevere,
	"NOTREGULAR": MOUNTFacility<<FacilityPosition | mountNotRegular<<MessagePosition | StatusSevere,
	"NOTBLOCKS":  MOUNTFacility<<FacilityPosition | mountNotBlocks<<MessagePosition | StatusSevere,
	"OPENIN":     MOUNTFacility<<FacilityPosition | mountOpenIn<<MessagePosition | StatusSevere,
	"NODISK":     MOUNTFacility<<FacilityPosition | mountNoDisk<<MessagePosition | StatusSevere,
	"RAMDISK":    MOUNTFacility<<FacilityPosition | mountRAMDisk<<MessagePosition | StatusSevere,
	"CREATEDISK": MOUNTFacility<<FacilityPosition | mountCreateDisk<<MessagePosition | StatusSevere,
	"ISTAPE":     MOUNTFacility<<FacilityPosition | mountIsTape<<MessagePosition | StatusSevere,
	"ISDISK":     MOUNTFacility<<FacilityPosition | mountIsDisk<<MessagePosition | StatusSevere,
	"STEPDISK":   MOUNTFacility<<FacilityPosition | mountStepDisk<<MessagePosition | StatusSevere,
	"NOSERIES":   MOUNTFacility<<FacilityPosition | mountNoSeries<<MessagePosition | StatusSevere,
}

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
	// MOUNT_VOLIDENT follows INCVOLLABEL, naming the volume that is in
	// the drive, each field blank-padded to 12 characters, as VMS 7.1
	// showed it (testdata/mnt191's B03). Its number is govax's.
	MOUNT_VOLIDENT = MOUNTFacility<<FacilityPosition | mountVolIdent<<MessagePosition | StatusInfo

	// MOUNT_BADHOMBLK reports a container file that holds no ODS-2
	// volume: VMS's MOUNT message for a disk whose home block is bad,
	// "bad home block encountered on volume" (its HELP/MESSAGE list,
	// testdata/msg157). Its number is govax's; VMS's is unconfirmed.
	MOUNT_BADHOMBLK = MOUNTFacility<<FacilityPosition | mountBadHomBlk<<MessagePosition | StatusSevere

	// MOUNT_UNKDEV reports a default or system volume configured with a
	// device type govax doesn't have: VMS's MOUNT message "unknown device
	// type", VMS 7.1's number (testdata/mnt193b's M02). Its severity, F,
	// is govax's choice.
	MOUNT_UNKDEV = vmsMountFacility<<16 | 0x804C

	// MOUNT_QUOTAFNF reports MOUNT/QUOTA of a volume without a quota
	// file, a warning over SS$_NOSUCHFILE, after which the volume is
	// mounted all the same (VMS 7.1: testdata/dq164's D0A, $STATUS
	// SS$_NORMAL after it). Its number is govax's; VMS's is unconfirmed.
	MOUNT_QUOTAFNF = MOUNTFacility<<FacilityPosition | mountQuotaFNF<<MessagePosition | StatusWarning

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

	// MOUNT_NOSUCHDEV is MOUNT's refusal of a device the system hasn't,
	// SS$_NOSUCHDEV at severity F under MOUNT's facility, as VMS 7.3 gave
	// it (%X1072090C: testdata/msg157's K08); MOUNT_IVDEVNAM, of a name
	// that isn't a device's, SS$_IVDEVNAM the same way (unconfirmed).
	MOUNT_NOSUCHDEV = vmsMountFacility<<16 | 0x090C
	MOUNT_IVDEVNAM  = vmsMountFacility<<16 | 0x0144

	// MOUNT_INCVOLLABEL reports a MOUNT whose label isn't the volume's,
	// SS$_INCVOLLABEL at severity F under MOUNT's facility, as VMS 7.1
	// gave it (%X1072010C: testdata/mnt191's B03), and for a RAM disk or a
	// default volume whose label isn't the one asked for.
	MOUNT_INCVOLLABEL = vmsMountFacility<<16 | 0x010C

	// MOUNT_MEDOFL is MOUNT's refusal of an empty drive, SS$_MEDOFL at
	// severity F under MOUNT's facility (%X107201A4: testdata/mnt191's
	// E01).
	MOUNT_MEDOFL = vmsMountFacility<<16 | 0x01A4

	// MOUNT_NOTLABELMT is MOUNT's refusal, without /FOREIGN, of a tape
	// that has no VOL1 label, SS$_NOTLABELMT at severity F under MOUNT's
	// facility, as VMS 7.1 wrote it for a blank reel and one of records
	// (testdata/tp197's D03 and W01; the value, by MEDOFL's rule, is
	// unconfirmed).
	MOUNT_NOTLABELMT = vmsMountFacility<<16 | 0x01DC

	// MOUNT_VOLINV is what BACKUP's mount of a save set's next volume
	// said of the drive it had just unloaded, SS$_VOLINV at severity F
	// under MOUNT's facility, as VMS 7.1 wrote it (testdata/bck201's M01
	// to M03; the value, by MEDOFL's rule, is unconfirmed).
	MOUNT_VOLINV = vmsMountFacility<<16 | 0x0254

	// MOUNT_CONFQUAL is /OVERRIDE=IDENTIFICATION with /SYSTEM, /GROUP, or
	// /SHARE (%X1072802C: testdata/mnt191's D04 to D06).
	MOUNT_CONFQUAL = vmsMountFacility<<16 | 0x802C

	// MOUNT_VOLALRMNT is a mount of a volume whose label another volume
	// of the same domain has (rms.MountTable.SameLabel): "another volume
	// of same label already mounted", at severity F, as the DCL
	// Dictionary quotes it (SET VOLUME/LABEL's note). The value is
	// MOUNT's message file's (%X007280B0, testdata/mnt193b's capture)
	// with the severity's bits.
	MOUNT_VOLALRMNT = vmsMountFacility<<16 | 0x80B4

	// MOUNT_SZTOOBIG is MOUNT/BLOCKSIZE over 65,534 bytes, at severity F,
	// as VMS 7.1 wrote it (testdata/drv198's G02; the value MOUNT's
	// message file gives, %X00728178, with the severity's bits).
	MOUNT_SZTOOBIG = vmsMountFacility<<16 | 0x817C

	// MOUNT_ILLANSIBS is a labeled tape's /BLOCKSIZE under 18 bytes
	// (docs/planning/PHASE-199 - ANSI tape volumes.md, subtask 3); its
	// value is MOUNT's message file's (%X007280D8) at severity F; that
	// VMS 7.1 gave it, at that severity, is unconfirmed.
	MOUNT_ILLANSIBS = vmsMountFacility<<16 | 0x80DC

	// MOUNT_FILACCERR is SS$_FILACCERR under MOUNT's facility, a labeled
	// tape whose VOL1 has an accessibility character, without
	// /OVERRIDE=ACCESSIBILITY, as VMS 7.1 said (testdata/ans199's C01;
	// the value unconfirmed).
	MOUNT_FILACCERR = vmsMountFacility<<16 | 0x009C

	// MOUNT_BADPARAM is SS$_BADPARAM under MOUNT's facility (%X00720014:
	// testdata/mnt193's C cases), $MOUNT's refusal of an item list it
	// can't take: no MNT$_DEVNAM, an unknown item code, no MNT$_VOLNAM
	// without MNT$M_OVR_IDENT.
	MOUNT_BADPARAM = vmsMountFacility<<16 | 0x0014

	// MOUNT_NOPRIV is SS$_NOPRIV under MOUNT's facility (%X10720024: the
	// probe's device protection cases), for a mount the device's
	// protection refuses, and for an /OVERRIDE keyword without VOLPRO or
	// the volume's ownership (unconfirmed there).
	MOUNT_NOPRIV = vmsMountFacility<<16 | 0x0024

	// MOUNT_NOSYSNAM and MOUNT_NOGRPNAM are SS$_NOSYSNAM and SS$_NOGRPNAM
	// under MOUNT's facility: /SYSTEM without SYSNAM (%X10722814) and
	// /GROUP without GRPNAM (%X1072281C), testdata/mnt191's O01.
	MOUNT_NOSYSNAM = vmsMountFacility<<16 | 0x2814
	MOUNT_NOGRPNAM = vmsMountFacility<<16 | 0x281C

	// $MOUNT's other refusals, as VMS 7.1 returned them
	// (testdata/mnt193's C and D cases, their texts its $GETMSG's): an
	// item list it can't read (ACCVIO), two devices or labels where
	// govax has no volume sets (NOTVOLSET, DEVCOUNT, DUPVOLNAM), an item
	// or flag no disk takes (ILLOPT, ILLQUAL), a device that holds no
	// volume (NOTFILEDEV) or isn't this system's (NONLOCAL), and
	// MNT$_PROCESSOR without OPER (NOOPER). The system conditions are
	// SS$ codes at severity F under MOUNT's facility; the rest are
	// MOUNT's own.
	MOUNT_ACCVIO     = vmsMountFacility<<16 | 0x000C
	MOUNT_NOTVOLSET  = vmsMountFacility<<16 | 0x099C
	MOUNT_DEVCOUNT   = vmsMountFacility<<16 | 0x818C
	MOUNT_ILLOPT     = vmsMountFacility<<16 | 0x8034
	MOUNT_ILLQUAL    = vmsMountFacility<<16 | 0x812C
	MOUNT_DUPVOLNAM  = vmsMountFacility<<16 | 0x81AC
	MOUNT_NOTFILEDEV = vmsMountFacility<<16 | 0x01CC
	MOUNT_NONLOCAL   = vmsMountFacility<<16 | 0x08F4
	MOUNT_NOOPER     = vmsMountFacility<<16 | 0x2894

	// MOUNT_OPRABORT and MOUNT_BATCHNOOPR end an operator-assisted mount:
	// the operator's REPLY/ABORT (%X107281F4: testdata/mnt191's H01), and
	// a batch job's request that no operator was enabled for (%X107281FC:
	// N01).
	MOUNT_OPRABORT   = vmsMountFacility<<16 | 0x81F4
	MOUNT_BATCHNOOPR = vmsMountFacility<<16 | 0x81FC

	// The messages of an operator-assisted mount as it goes (testdata/
	// mnt191's F01 to P01): OPRQST, the request made (or the volume's
	// trouble told); OPREPLY, an operator's answer; NOOPR, no operator to
	// make it to; OPRQSTCAN, the request given up; RQSTDON, the mount made
	// without an answer; BADREPLY, an answer MOUNT can't use. BADREPLY's
	// number is VMS 7.1's (testdata/mnt193b's M02), its severity F
	// govax's choice; the others' numbers are govax's, outside the
	// ranges M02 listed (unconfirmed).
	MOUNT_OPRQST    = MOUNTFacility<<FacilityPosition | mountOprqst<<MessagePosition | StatusInfo
	MOUNT_OPREPLY   = MOUNTFacility<<FacilityPosition | mountOpreply<<MessagePosition | StatusInfo
	MOUNT_NOOPR     = MOUNTFacility<<FacilityPosition | mountNoOpr<<MessagePosition | StatusInfo
	MOUNT_OPRQSTCAN = MOUNTFacility<<FacilityPosition | mountOprqstCan<<MessagePosition | StatusInfo
	MOUNT_RQSTDON   = MOUNTFacility<<FacilityPosition | mountRqstDon<<MessagePosition | StatusInfo
	MOUNT_BADREPLY  = vmsMountFacility<<16 | 0x8304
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
	DefineMessage(MOUNT_NODIR, MOUNTFacility, "NODIR", "directory !S not found on !S - using [000000]")
	DefineMessage(MOUNT_NOSYSVOL, MOUNTFacility, "NOSYSVOL", "system volume !S not mounted")
	DefineMessage(MOUNT_SYSREADONLY, MOUNTFacility, "SYSREADONLY", "system volume !S in use by another govax session, mounted read-only")
	DefineMessage(MOUNT_SYSINIT, MOUNTFacility, "SYSINIT", "system volume !S initialized again, the old one kept as !S")
	DefineMessage(MOUNT_SYSFILES, MOUNTFacility, "SYSFILES", "system volume !S could not be brought up to date")
	DefineMessage(MOUNT_SYSKEPT, MOUNTFacility, "SYSKEPT", "!S was changed - the new version from this govax was not installed")
	DefineMessage(MOUNT_INCVOLLABEL, MOUNTFacility, "INCVOLLABEL", "incorrect volume label")
	DefineMessage(MOUNT_MEDOFL, MOUNTFacility, "MEDOFL", "medium is offline")
	DefineMessage(MOUNT_NOTLABELMT, MOUNTFacility, "NOTLABELMT", "tape is not labeled")
	DefineMessage(MOUNT_VOLINV, MOUNTFacility, "VOLINV", "volume is not software enabled")

	for ident, text := range map[string]string{
		"NOOPER":     "/CONTAINER requires OPER privilege",
		"NOTLISTED":  "no container called !S is in the container list",
		"BADLIST":    "the container list can't be used",
		"DRIVEFULL":  "!S holds container !S - use CONTAINER DETACH first",
		"INUSE":      "container !S is attached to !S",
		"BUSY":       "container !S is in use by another govax session",
		"NOTREGULAR": "container !S is not a regular file",
		"NOTBLOCKS":  "container !S is not a whole number of blocks",
		"OPENIN":     "error opening !S as input",
		"NODISK":     "!S is not a disk or tape drive",
		"RAMDISK":    "!S is a RAM disk, which holds no container",
		"CREATEDISK": "!S is not a tape drive - omit /CREATE",
		"ISTAPE":     "container !S is a tape reel, not a disk",
		"ISDISK":     "container !S is a disk, not a tape reel",
		"STEPDISK":   "!S is not a tape drive - omit /STEP",
		"NOSERIES":   "container !S has no number to step to the next reel",
	} {
		DefineMessage(MountContainerCodes[ident], MOUNTFacility, ident, text)
	}
	DefineMessage(MOUNT_CONFQUAL, MOUNTFacility, "CONFQUAL", "conflicting qualifiers")
	DefineMessage(MOUNT_VOLALRMNT, MOUNTFacility, "VOLALRMNT", "another volume of same label already mounted")
	DefineMessage(MOUNT_BADPARAM, MOUNTFacility, "BADPARAM", "bad parameter value")
	DefineMessage(MOUNT_NOPRIV, MOUNTFacility, "NOPRIV", "insufficient privilege or object protection violation")
	DefineMessage(MOUNT_NOSYSNAM, MOUNTFacility, "NOSYSNAM", "operation requires SYSNAM privilege")
	DefineMessage(MOUNT_NOGRPNAM, MOUNTFacility, "NOGRPNAM", "operation requires GRPNAM privilege")
	DefineMessage(MOUNT_VOLIDENT, MOUNTFacility, "VOLIDENT", "label = '!S', owner = '!S', format = '!S'")
	DefineMessage(MOUNT_DEVALLOC, MOUNTFacility, "DEVALLOC", "device already allocated to another user")
	DefineMessage(MOUNT_DEVMOUNT, MOUNTFacility, "DEVMOUNT", "device is already mounted")
	DefineMessage(MOUNT_NOSUCHDEV, MOUNTFacility, "NOSUCHDEV", "no such device available")
	DefineMessage(MOUNT_IVDEVNAM, MOUNTFacility, "IVDEVNAM", "invalid device name")
	DefineMessage(MOUNT_UNKDEV, MOUNTFacility, "UNKDEV", "unknown device type")
	DefineMessage(MOUNT_BADHOMBLK, MOUNTFacility, "BADHOMBLK", "bad home block encountered on volume")
	DefineMessage(MOUNT_QUOTAFNF, MOUNTFacility, "QUOTAFNF", "quota file not found on volume")
	DefineMessage(MOUNT_ACCVIO, MOUNTFacility, "ACCVIO", "access violation, reason mask=!XB, virtual address=!XL, PC=!XL, PSL=!XL")
	DefineMessage(MOUNT_NOTVOLSET, MOUNTFacility, "NOTVOLSET", "volume is not part of a volume set")
	DefineMessage(MOUNT_DEVCOUNT, MOUNTFacility, "DEVCOUNT", "number of devices must match number of volumes")
	DefineMessage(MOUNT_ILLOPT, MOUNTFacility, "ILLOPT", "qualifier(s) not appropriate to this device")
	DefineMessage(MOUNT_SZTOOBIG, MOUNTFacility, "SZTOOBIG", "record size or block size greater than 65534")
	DefineMessage(MOUNT_ILLANSIBS, MOUNTFacility, "ILLANSIBS", "ANSI magnetic tape block size must be at least 18 characters")
	DefineMessage(MOUNT_FILACCERR, MOUNTFacility, "FILACCERR", "magnetic tape file access is nonblank")
	DefineMessage(MOUNT_ILLQUAL, MOUNTFacility, "ILLQUAL", "invalid qualifier")
	DefineMessage(MOUNT_DUPVOLNAM, MOUNTFacility, "DUPVOLNAM", "volume label already present in set")
	DefineMessage(MOUNT_NOTFILEDEV, MOUNTFacility, "NOTFILEDEV", "device is not file structured")
	DefineMessage(MOUNT_NONLOCAL, MOUNTFacility, "NONLOCAL", "device is not a local device")
	DefineMessage(MOUNT_NOOPER, MOUNTFacility, "NOOPER", "operation requires OPER privilege")
	DefineMessage(MOUNT_OPRABORT, MOUNTFacility, "OPRABORT", "mount aborted by operator")
	DefineMessage(MOUNT_BATCHNOOPR, MOUNTFacility, "BATCHNOOPR", "no operator available to service batch request")
	DefineMessage(MOUNT_OPRQST, MOUNTFacility, "OPRQST", "!S")
	DefineMessage(MOUNT_OPREPLY, MOUNTFacility, "OPREPLY", "!S")
	DefineMessage(MOUNT_NOOPR, MOUNTFacility, "NOOPR", "no operator available to service request")
	DefineMessage(MOUNT_OPRQSTCAN, MOUNTFacility, "OPRQSTCAN", "operator request canceled")
	DefineMessage(MOUNT_RQSTDON, MOUNTFacility, "RQSTDON", "operator request canceled; mount completed successfully")
	DefineMessage(MOUNT_BADREPLY, MOUNTFacility, "BADREPLY", "invalid operator reply message")
	DefineMessage(MOUNT_SYSUPDATED, MOUNTFacility, "SYSUPDATED", "!S on system volume !S updated by this govax")
}
