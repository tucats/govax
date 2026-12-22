package corevms

import (
	"fmt"
	"strconv"
	"strings"

	iodev "github.com/tucats/govax/internal/io"
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/sched"
	"github.com/tucats/govax/internal/vmsdef"
)

// $GETDVI and $GETDVIW (docs/planning/PHASE-26.md subtask 28): information about a
// device.
//
// It is the $GETJPI/$GETSYI pattern (getjpi.go, getsyi.go) for a device:
// the program names the device by a channel or by name, and an item list
// says what to return — its name, class, characteristics, owner, and so
// on. The request completes during the call (event flag, IOSB, AST), so
// $GETDVI and $GETDVIW are the same service.
//
// Everything comes from the device's record (iodev.Device, the stand-in
// for VMS's unit control block, UCB) plus, for a disk, the volume mounted
// on it: its label, size, and free space come from the mounted ODS-2
// volume when there is one, as SHOW DEVICE/FULL reports them.
//
// This replaces eVAX's $GETDVIW, which knew three items (DEVCLASS,
// DEVTYPE, DEVBUFSIZ) and wrote them with the wrong sizes.

// dviItemFunc returns one item's value for device d.
type dviItemFunc func(env *Environment, d *iodev.Device) itemValue

// dviLong and dviString make the two common kinds of item: a longword
// field and a string.
func dviLong(field func(d *iodev.Device) uint32) dviItemFunc {
	return func(_ *Environment, d *iodev.Device) itemValue { return itemLong(field(d)) }
}

func dviString(field func(env *Environment, d *iodev.Device) string) dviItemFunc {
	return func(env *Environment, d *iodev.Device) itemValue { return itemString(field(env, d)) }
}

// dviItemsByName is the item-code registry, keyed by $DVIDEF name. init
// adds the Boolean items for each DEVCHAR bit and each terminal
// characteristic. Items not here are SS$_BADPARAM.
var dviItemsByName = map[string]dviItemFunc{
	// Device class, type, and characteristics.
	"DVI$_DEVCLASS":   dviLong(func(d *iodev.Device) uint32 { return uint32(d.DevClass) }),
	"DVI$_DEVTYPE":    dviLong(func(d *iodev.Device) uint32 { return d.DevType }),
	"DVI$_DEVBUFSIZ":  dviLong(func(d *iodev.Device) uint32 { return d.DevBufSize }),
	"DVI$_DEVCHAR":    func(env *Environment, d *iodev.Device) itemValue { return itemLong(env.devChar(d)) },
	"DVI$_DEVCHAR2":   func(env *Environment, d *iodev.Device) itemValue { return itemLong(devChar2(d)) },
	"DVI$_DEVDEPEND":  func(env *Environment, d *iodev.Device) itemValue { return itemLong(env.devDepend(d)) },
	"DVI$_DEVDEPEND2": dviLong(func(d *iodev.Device) uint32 { return d.DevDepend2 }),
	"DVI$_DEVSTS":     func(env *Environment, d *iodev.Device) itemValue { return itemLong(env.devSts(d)) },
	"DVI$_STS":        func(env *Environment, d *iodev.Device) itemValue { return itemLong(env.unitStatus(d)) },
	"DVI$_UNIT":       dviLong(unitNumber),

	// Ownership and use.
	"DVI$_PID":       func(env *Environment, d *iodev.Device) itemValue { return itemLong(env.deviceOwner(d).pid) },
	"DVI$_OWNUIC":    func(env *Environment, d *iodev.Device) itemValue { return itemLong(env.deviceOwner(d).uic) },
	"DVI$_REFCNT":    func(env *Environment, d *iodev.Device) itemValue { return itemLong(env.refCount(d)) },
	"DVI$_ERRCNT":    dviLong(func(d *iodev.Device) uint32 { return d.ErrCnt }),
	"DVI$_OPCNT":     func(env *Environment, d *iodev.Device) itemValue { return itemLong(env.operationCount(d)) },
	"DVI$_ACPPID":    dviLong(func(d *iodev.Device) uint32 { return d.ACPPID }),
	"DVI$_ACPTYPE":   func(env *Environment, d *iodev.Device) itemValue { return itemLong(env.acpType(d)) },
	"DVI$_LOCKID":    dviLong(func(d *iodev.Device) uint32 { return d.LockID }),
	"DVI$_RECSIZ":    dviLong(func(d *iodev.Device) uint32 { return d.RecSize }),
	"DVI$_SERIALNUM": dviLong(func(d *iodev.Device) uint32 { return d.Serial }),
	"DVI$_VPROT":     func(env *Environment, d *iodev.Device) itemValue { return itemLong(env.deviceProtection(d)) },

	// Names. A device name is written as VMS writes a physical one: a
	// leading "_" (so it isn't translated as a logical name) and a
	// trailing ":". The full and allocation-class names add the node.
	"DVI$_DEVNAM":     dviString(func(_ *Environment, d *iodev.Device) string { return physicalName(d) }),
	"DVI$_FULLDEVNAM": dviString(nodeDeviceName),
	"DVI$_ALLDEVNAM":  dviString(nodeDeviceName),
	"DVI$_ROOTDEVNAM": dviString(func(_ *Environment, d *iodev.Device) string { return d.RootDevName }),
	"DVI$_MEDIA_NAME": dviString(func(_ *Environment, d *iodev.Device) string { return d.MediaName }),
	"DVI$_MEDIA_TYPE": dviString(func(_ *Environment, d *iodev.Device) string { return d.MediaType }),
	"DVI$_MEDIA_ID":   dviLong(mediaID),

	// The device's lock name: its full name, which F$GETDVI writes as
	// the hexadecimal digits of its bytes, last byte first (VMS 7.1's
	// MUA0: said 3A3041554D245841564D49535F, "_SIMVAX$MUA0:" backwards;
	// testdata/tp197's D01). That a disk's is the same is unconfirmed.
	"DVI$_DEVLOCKNAM": dviString(nodeDeviceName),
	"DVI$_TT_PHYDEVNAM": dviString(func(_ *Environment, d *iodev.Device) string {
		if d.DevClass == iodev.DeviceClassTT {
			return physicalName(d)
		}

		return ""
	}),

	// Disk geometry and the mounted volume (volumeInfo).
	"DVI$_CYLINDERS": dviLong(func(d *iodev.Device) uint32 { return d.Cylinders }),
	"DVI$_SECTORS":   dviLong(func(d *iodev.Device) uint32 { return d.Sectors }),
	"DVI$_MOUNTCNT":  func(env *Environment, d *iodev.Device) itemValue { return itemLong(env.mountCount(d)) },
	"DVI$_VOLNAM":    func(env *Environment, d *iodev.Device) itemValue { return itemString(env.volumeInfo(d).label) },
	"DVI$_LOGVOLNAM": func(env *Environment, d *iodev.Device) itemValue { return itemString(env.logicalVolumeName(d)) },
	"DVI$_TRANSCNT":  func(env *Environment, d *iodev.Device) itemValue { return itemLong(env.transactionCount(d)) },
	"DVI$_MAXBLOCK":  func(env *Environment, d *iodev.Device) itemValue { return itemLong(env.volumeInfo(d).maxBlock) },
	"DVI$_FREEBLOCKS": func(env *Environment, d *iodev.Device) itemValue {
		return itemLong(env.volumeInfo(d).freeBlocks)
	},
	"DVI$_CLUSTER":  func(env *Environment, d *iodev.Device) itemValue { return itemLong(env.volumeInfo(d).cluster) },
	"DVI$_MAXFILES": func(env *Environment, d *iodev.Device) itemValue { return itemLong(env.volumeInfo(d).maxFiles) },

	// A volume's place in its volume set, and the set's size: 0 and 0
	// for a drive with nothing mounted, as VMS 7.1's tape drives said
	// (testdata/tp197's D01), a mounted disk, a set of one, 0 and 1
	// (SHOW DEVICE/FULL's "Relative volume number 0"; the count
	// unconfirmed), and a tape mounted foreign 1 and 0 (tp197's D03).
	"DVI$_VOLNUMBER": func(env *Environment, d *iodev.Device) itemValue { return itemLong(env.volumeNumber(d)) },
	"DVI$_VOLCOUNT":  func(env *Environment, d *iodev.Device) itemValue { return itemLong(env.volumeCount(d)) },

	// Clusters: a single node, serving its own devices.
	"DVI$_ALLOCLASS":     func(*Environment, *iodev.Device) itemValue { return itemLong(0) },
	"DVI$_REMOTE_DEVICE": func(*Environment, *iodev.Device) itemValue { return itemLong(0) },
	"DVI$_SERVED_DEVICE": func(*Environment, *iodev.Device) itemValue { return itemLong(0) },
	"DVI$_VOLSETMEM":     func(*Environment, *iodev.Device) itemValue { return itemLong(0) },

	// FALSE for every name VMS 7.1 was asked about, concealed or not
	// (testdata/lnm91).
	"DVI$_CONCEALED": func(*Environment, *iodev.Device) itemValue { return itemLong(0) },

	// The terminal's page length: the high byte of DEVDEPEND.
	"DVI$_TT_PAGE": dviLong(func(d *iodev.Device) uint32 { return d.DevDepend >> 24 }),
}

// dviDevCharItems are the Boolean items for DEVCHAR bits: DVI$_x is 1
// when the device has DEV$M_x.
var dviDevCharItems = []string{
	"REC", "CCL", "TRM", "DIR", "SDI", "SQD", "SPL", "OPR", "RCT", "NET",
	"FOD", "DUA", "SHR", "GEN", "AVL", "MNT", "MBX", "DMT", "ELG", "ALL",
	"FOR", "SWL", "IDV", "ODV", "RND", "RTM", "RCK", "WCK",
}

// init adds the generated Boolean items, then builds dviItems:
//
//   - each DEVCHAR bit in dviDevCharItems (DVI$_MNT: is it mounted?);
//   - each terminal characteristic, DVI$_TT_x, which is TT$M_x in the
//     terminal's DEVDEPEND or, if $TTDEF has no TT$M_x, TT2$M_x in its
//     DEVDEPEND2. (DVI$_TT_PAGE and DVI$_TT_PHYDEVNAM aren't bits and are
//     in the registry already.)
func init() {
	for _, name := range dviDevCharItems {
		mask, ok := vmsdef.Symbols["DEV$M_"+name]
		if !ok {
			panic("rtl: no $DEVDEF bit DEV$M_" + name)
		}

		dviItemsByName["DVI$_"+name] = func(env *Environment, d *iodev.Device) itemValue {
			return itemLong(b01(env.devChar(d)&mask != 0))
		}
	}

	for name := range vmsdef.Symbols {
		bit, ok := strings.CutPrefix(name, "DVI$_TT_")
		if !ok || dviItemsByName[name] != nil {
			continue
		}

		if mask, ok := vmsdef.Symbols["TT$M_"+bit]; ok {
			dviItemsByName[name] = dviLong(func(d *iodev.Device) uint32 { return b01(d.DevDepend&mask != 0) })
		} else if mask, ok := vmsdef.Symbols["TT2$M_"+bit]; ok {
			dviItemsByName[name] = dviLong(func(d *iodev.Device) uint32 { return b01(d.DevDepend2&mask != 0) })
		}
	}

	for name, fn := range dviItemsByName {
		code, ok := vmsdef.Symbols[name]
		if !ok {
			panic("rtl: no $DVIDEF item code " + name)
		}

		dviItems[uint16(code)] = fn
	}
}

// b01 is 1 for true, 0 for false.
func b01(b bool) uint32 {
	if b {
		return 1
	}

	return 0
}

// dviItems is dviItemsByName keyed by item code (built by init).
var dviItems = map[uint16]dviItemFunc{}

// dviItemFlags are the item-code bits that aren't part of the code:
// DVI$M_SECONDARY (bit 0, "the secondary device") and DVI$M_NOREDIRECT
// (bit 15).
var dviItemFlags = uint16(vmsdef.Symbols["DVI$M_SECONDARY"] | vmsdef.Symbols["DVI$M_NOREDIRECT"])

// dviItem returns the item for code, ignoring dviItemFlags: a govax
// device has no separate secondary device (VMS's is for spooled
// devices), and no redirection.
func dviItem(code uint16) (dviItemFunc, bool) {
	fn, ok := dviItems[code&^dviItemFlags]

	return fn, ok
}

// physicalName is d's name as VMS writes a physical device name:
// "_TTA0:".
func physicalName(d *iodev.Device) string { return "_" + d.Name + ":" }

// devNNM is DEV$M_NNM, the DEVCHAR2 bit that says a device's full name
// has the node's in front.
var devNNM = vmsdef.Symbols["DEV$M_NNM"]

// devChar2 is d's DEVCHAR2 as $GETDVI reports it: with DEV$M_NNM for
// every device but the null device, whose full name has no node's
// (nodeDeviceName), as VMS 7.1's were (testdata/dev192's A02: a
// terminal, a mailbox, a printer, and a tape had %X00000200, NLA0:
// none).
func devChar2(d *iodev.Device) uint32 {
	if d.Name == nullDeviceName {
		return d.DevChar2
	}

	return d.DevChar2 | devNNM
}

// nodeDeviceName is d's name with the node's: "_GOVAX$TTA0:"; the null
// device's has none, "_NLA0:", as VMS 7.1's DVI$_FULLDEVNAM had none
// (testdata/ppf71's subprocess; a mailbox's is unconfirmed).
func nodeDeviceName(env *Environment, d *iodev.Device) string {
	if d.Name == nullDeviceName {
		return "_" + d.Name + ":"
	}

	return "_" + env.NodeName + "$" + d.Name + ":"
}

// mediaID is d's DVI$_MEDIA_ID, its media name and type packed in a
// longword as DIGITAL packs them: the name's number in bits 0 to 6, up to
// three letters of the name before it in the 5-bit fields at bits 17, 12,
// and 7 (first letter highest), and the type's two letters at bits 27 and
// 22, each letter its place in the alphabet (A is 1) and a missing one 0.
// A TU81 drive of type MU is %X6D695051: 81, then T, U, none, then M, U,
// as VMS 7.1's MUA0: said (testdata/tp197's D01). A name or type that
// isn't letters and a number gives what it can: a character that isn't a
// letter counts as none.
func mediaID(d *iodev.Device) uint32 {
	name := strings.ToUpper(d.MediaName)

	// The name's letters are its leading non-digits; its number the
	// digits after them.
	i := 0
	for i < len(name) && (name[i] < '0' || name[i] > '9') {
		i++
	}

	letters, number := name[:i], name[i:]

	n, _ := strconv.ParseUint(number, 10, 32)
	id := uint32(n) & 0x7F

	for k, shift := range []uint{17, 12, 7} {
		id |= mediaLetter(letters, k) << shift
	}

	mediaType := strings.ToUpper(d.MediaType)
	for k, shift := range []uint{27, 22} {
		id |= mediaLetter(mediaType, k) << shift
	}

	return id
}

// mediaLetter is the kth character of s as a media ID's 5-bit letter:
// 1 for A to 26 for Z, and 0 past the end of s or for anything else.
func mediaLetter(s string, k int) uint32 {
	if k >= len(s) || s[k] < 'A' || s[k] > 'Z' {
		return 0
	}

	return uint32(s[k]-'A') + 1
}

// unitNumber is the unit number in d's name: the digits it ends with
// (TTA0 is unit 0, DUA12 unit 12).
func unitNumber(d *iodev.Device) uint32 {
	i := len(d.Name)
	for i > 0 && d.Name[i-1] >= '0' && d.Name[i-1] <= '9' {
		i--
	}

	n, _ := strconv.ParseUint(d.Name[i:], 10, 32)

	return uint32(n)
}

// devChar is d's DEVCHAR, with DEV$M_MNT set while a volume is mounted
// on it, DEV$M_SWL (software write-locked) when that mount is read
// only, and DEV$M_DMT when the volume is marked for dismount: MOUNT (internal/rms's MountTable) doesn't set them on the record.
// A mounted volume's device is shareable (DEV$M_SHR), whatever its kind:
// VMS 7.1 set it for a private volume too (testdata/vol148's M01).
func (env *Environment) devChar(d *iodev.Device) uint32 {
	c := d.DevChar

	if env.Mounts != nil {
		if _, mounted := env.Mounts.Ownership(d.Name); mounted {
			c |= devMounted | devShareable

			if !env.Mounts.Writable(d.Name) {
				c |= vmsdef.Symbols["DEV$M_SWL"]
			}

			// A volume marked for dismount (testdata/mnt193's I cases:
			// MNT and DMT both TRUE).
			if env.Mounts.MarkedForDismount(d.Name) {
				c |= vmsdef.Symbols["DEV$M_DMT"]
			}
		}
	}

	return c
}

// The bits of a unit's status, UCB$L_STS, that a disk's DVI$_STS shows
// (*VAX/VMS Internals and Data Structures*, the UCB's layout).
const (
	ucbOnline   = 1 << 4  // UCB$V_ONLINE: the unit is on line
	ucbDeadmo   = 1 << 10 // UCB$V_DEADMO: deallocate the device at dismount
	ucbValid    = 1 << 11 // UCB$V_VALID: the volume is valid (mounted)
	ucbUnload   = 1 << 12 // UCB$V_UNLOAD: unload the volume at dismount
	ucbLclValid = 1 << 17 // UCB$V_LCL_VALID: the volume is valid on this node
)

// unitStatus is d's DVI$_STS. A disk drive is on line whether or not it
// holds a volume, and a mounted volume's adds VALID, LCL_VALID, and
// UNLOAD, and DEADMO for a private volume, whose device MOUNT
// allocated, as VMS 7.1's showed: %X10 for a loaded drive and an empty
// one, %X21C10 for a private volume (testdata/mnt191's A02 and B01; a
// system or group volume's, without DEADMO, unconfirmed).
//
// A tape drive is on line too, loaded or empty: VMS 7.1's MUA0:, with a
// reel, and MUA1:, without one, both said %X10 (testdata/tp197's D01);
// a tape mounted foreign adds its mount's bits (tapeMountStatus).
func (env *Environment) unitStatus(d *iodev.Device) uint32 {
	sts := d.STS
	if d.DevClass == iodev.DeviceClassTape {
		return sts | ucbOnline | env.tapeMountStatus(d)
	}

	if d.DevClass != iodev.DeviceClassDisk {
		return sts
	}

	sts |= ucbOnline

	if env.Mounts != nil {
		if o, mounted := env.Mounts.Ownership(d.Name); mounted {
			sts |= ucbValid | ucbLclValid | ucbUnload

			if o.Kind == rms.MountPrivate {
				sts |= ucbDeadmo
			}
		}
	}

	return sts
}

// devSts is d's DVI$_DEVSTS: for a DU disk, an MSCP disk, bit 2 is set,
// mounted or not, as VMS 7.1's DUA drives showed (testdata/mnt191's
// A02 and B01; what the bit means is unconfirmed).
func (env *Environment) devSts(d *iodev.Device) uint32 {
	sts := d.DevSts

	if d.DevClass == iodev.DeviceClassDisk && strings.HasPrefix(strings.TrimPrefix(d.Name, "_"), "DU") {
		sts |= 1 << 2
	}

	return sts
}

// mountCount is d's DVI$_MOUNTCNT: the volume's mounts (every job's, and
// a system or group volume's own), and the device record's (0) with
// nothing mounted (Decision 9, as VMS 7.1 counted: the phase doc's A.9).
func (env *Environment) mountCount(d *iodev.Device) uint32 {
	if _, mounted := env.tapeMount(d); mounted {
		return 1
	}

	if env.Mounts != nil {
		if o, mounted := env.Mounts.Ownership(d.Name); mounted {
			return uint32(o.MountCount())
		}
	}

	return d.MountCount
}

// refCount is d's DVI$_REFCNT: the channels assigned to it, one for an
// allocation, and, for a disk, one more for a volume mounted on it and
// one for each file open on the volume (each a channel on VMS), as VMS
// 7.1 counted (testdata/vol148: 2 for a private volume's device, 1 for
// an allocated device with nothing mounted, 3 for the exchange volume
// with two files open; dev192's B05: 1 for a terminal allocated). An
// allocation is a reference (the Internals book, 18.2.1, step 4), though
// govax's record counts channels only.
func (env *Environment) refCount(d *iodev.Device) uint32 {
	n := d.RefCnt

	if d.Allocated() {
		n++
	}

	// A tape mounted foreign is referred to by its mount, as a disk's
	// volume is (VMS 7.1's REFCNT 2 for one allocated by its mount:
	// testdata/tp197's D03).
	if _, mounted := env.tapeMount(d); mounted {
		return n + 1
	}

	if d.DevClass != iodev.DeviceClassDisk {
		return n
	}

	if env.Mounts != nil {
		if _, mounted := env.Mounts.Lookup(d.Name); mounted {
			n += 1 + uint32(env.Mounts.OpenFiles(d.Name))
		}
	}

	return n
}

// ReferenceCount is d's reference count as $GETDVI's DVI$_REFCNT gives
// it (refCount), for SHOW DEVICE/FULL.
func (env *Environment) ReferenceCount(d *iodev.Device) uint32 { return env.refCount(d) }

// transactionCount is d's DVI$_TRANSCNT: for a mounted volume, one, and
// one more for each file open on it; 0 with nothing mounted (VMS 7.1's
// scratch volumes showed 1).
func (env *Environment) transactionCount(d *iodev.Device) uint32 {
	if env.Mounts == nil {
		return 0
	}

	// A tape mounted foreign: 1, as VMS 7.1's (testdata/tp197's D03).
	if _, mounted := env.tapeMount(d); mounted {
		return 1
	}

	if _, mounted := env.Mounts.Lookup(d.Name); !mounted {
		return 0
	}

	return uint32(1 + env.Mounts.OpenFiles(d.Name))
}

// logicalVolumeName is d's DVI$_LOGVOLNAM: the logical name MOUNT's
// third parameter (MNT$_LOGNAM) gave the volume, as VMS 7.1 gave WORK193
// for a subprocess's private mount (testdata/mnt193's F05), else the
// DISK$label name MOUNT gave it; "" with nothing mounted. A system or
// group volume's own name is taken the same way (unconfirmed). VMS 7.1
// gave it for a system or group volume to every process, and for a
// shared or private one only to a job with one mount of it: "" to
// another job, and "" to a job that had mounted it twice
// (testdata/vol148's M03, J12, J14, D01). govax follows that rule; why
// VMS has it is unconfirmed.
func (env *Environment) logicalVolumeName(d *iodev.Device) string {
	if env.Mounts == nil {
		return ""
	}

	// A tape mounted foreign: the logical name MOUNT defined for it,
	// its third parameter or TAPE$ (testdata/tp197's D03,
	// testdata/drv198's M01).
	if m, mounted := env.tapeMount(d); mounted {
		return m.LogicalName
	}

	o, mounted := env.Mounts.Ownership(d.Name)
	if !mounted {
		return ""
	}

	label, _ := env.Mounts.VolumeLabel(d.Name)
	if label = strings.ToUpper(strings.TrimSpace(label)); label == "" {
		return ""
	}

	// A volume marked for dismount has lost its names, as VMS 7.1 gave
	// one "" (testdata/mnt193's I01).
	if env.Mounts.MarkedForDismount(d.Name) {
		return ""
	}

	job := uint32(0)

	if o.Kind == rms.MountShared || o.Kind == rms.MountPrivate {
		if o.MountsBy(env.JobMaster()) != 1 {
			return ""
		}

		job = env.JobMaster()
	}

	if name, ok := env.Mounts.MountName(d.Name, job); ok && name != "" {
		return name
	}

	return "DISK$" + label
}

// devDepend is d's DEVDEPEND: for a mailbox, the number of messages
// waiting in it, in the low word (as the I/O User's Reference Manual
// describes a mailbox's device-dependent information; unconfirmed on
// VMS), and otherwise the device record's.
func (env *Environment) devDepend(d *iodev.Device) uint32 {
	if m, ok := env.Mailboxes.For(d); ok {
		return d.DevDepend&^0xFFFF | uint32(min(m.Messages(), 0xFFFF))
	}

	return d.DevDepend
}

// acpType is d's DVI$_ACPTYPE, the kind of ancillary control process
// that manages its volume: Files-11 structure level 2 (DVI$C_ACP_F11V2)
// while an ODS-2 volume is mounted on it, as every volume govax mounts
// is, and 0 (none) otherwise.
func (env *Environment) acpType(d *iodev.Device) uint32 {
	if env.Mounts != nil {
		if _, mounted := env.Mounts.Lookup(d.Name); mounted {
			return vmsdef.Symbols["DVI$C_ACP_F11V2"]
		}
	}

	return 0
}

// owner is a device's owner: the process that has it (DVI$_PID) and the
// owner's UIC (DVI$_OWNUIC).
type owner struct{ pid, uic uint32 }

// systemUIC is [1,4], SYSTEM's UIC.
const systemUIC = 0o1<<16 | 0o4

// deviceOwner is d's owner: the device record's, unless it has none and
// a volume is mounted on it. A volume mounted privately belongs to the
// process that mounted it, so VMS 7.1 reported the mounting process's
// PID and UIC for the probe's exchange volume (testdata/lib55); govax's
// MOUNT is the console's, so the mounter is process 1, the first in the
// table.
func (env *Environment) deviceOwner(d *iodev.Device) owner {
	o := owner{d.PID, d.OwnUIC}

	// A tape's owner UIC is its volume's while it is mounted, when the
	// volume has an owner (VOL2's, or MOUNT/OWNER_UIC's), as VMS 7.1 gave
	// [200,200] (testdata/ans199's P01); a foreign mount's only from
	// /OWNER_UIC, BACKUP/BY_OWNER's [200,201] (testdata/bck201's W05).
	if m, mounted := env.tapeMount(d); mounted && m.VolumeOwner != 0 {
		o.uic = m.VolumeOwner
	}

	// A disk's owner process is the one it is allocated to: VMS 7.1 gave
	// none for a deallocated scratch volume's device, nor for a shared
	// one's (testdata/vol148's M02, D02).
	if d.DevClass == iodev.DeviceClassDisk && !d.Allocated() && env.Multiuser() {
		o.pid = 0
	}

	// A mailbox no channel holds has no owner process, though govax's
	// record keeps its creator's: VMS 7.1 gave none for its permanent
	// mailboxes once their creator's image had exited (testdata/dev192's
	// A02 and E01).
	if _, isMailbox := env.Mailboxes.For(d); isMailbox && d.RefCnt == 0 {
		o.pid = 0
	}

	// A device with no owner UIC of its own has its profile's owner:
	// VMS 7.1 gave [SYSTEM] for its scratch volumes' devices, mounted or
	// not (testdata/vol148), and for its tapes (dev192's A02), each its
	// class's template's owner.
	if o.uic == 0 && env.Multiuser() {
		env.giveProfile(d)

		if o.uic = d.Security.Owner; o.uic == 0 && d.DevClass == iodev.DeviceClassDisk {
			o.uic = systemUIC
		}
	}

	if o.pid != 0 || o.uic != 0 || env.Mounts == nil || env.Multiuser() {
		return o
	}

	if _, mounted := env.Mounts.Lookup(d.Name); !mounted {
		return o
	}

	if procs := env.Processes(); len(procs) > 0 {
		return owner{procs[0].Process.PID, procs[0].Process.UIC}
	}

	return o
}

// deviceProtection is d's protection mask (DVI$_VPROT): its profile's
// (devprofile.go), but a mounted disk's is its volume's. VMS 7.1 gave
// DUA0:, mounted, its volume's (S:RWCD,O:RWCD,G:RWCD,W:RWCD), and DUA2:,
// not mounted, its device's (S:RWPL,O:RWPL,G:R,W) (testdata/dev192's A02).
// A private volume's is 0 to a job that hasn't mounted it, as VMS 7.1
// gave TESTER's batch job for SYSTEM's private volume, where it gave the
// volume's own for a shared one (testdata/mnt193's H06 and H07); why is
// unconfirmed. A labeled tape's is its volume's too (docs/planning/
// PHASE-199 - ANSI tape volumes.md, Decision 5).
func (env *Environment) deviceProtection(d *iodev.Device) uint32 {
	// A labeled tape's is its volume's while it is mounted (testdata/
	// tp197's I02: all access for a volume without a VOL2).
	if m, mounted := env.tapeMount(d); mounted && m.Labeled() {
		return uint32(m.Protection)
	}

	if d.DevClass == iodev.DeviceClassDisk && env.Mounts != nil && env.Session != nil {
		if _, mounted := env.Mounts.Lookup(d.Name); mounted {
			if o, ok := env.Mounts.Ownership(d.Name); ok && o.Kind == rms.MountPrivate && o.MountsBy(env.JobMaster()) == 0 {
				return 0
			}

			if _, _, protection, err := env.Session.VolumeProfile(d.Name + ":"); err == nil {
				return uint32(protection)
			}
		}
	}

	env.giveProfile(d)

	return d.Security.Protection
}

// volumeFacts are a disk's volume items.
type volumeFacts struct {
	label                                   string
	maxBlock, freeBlocks, cluster, maxFiles uint32
}

// volumeCount is d's DVI$_VOLCOUNT: 1 for a mounted disk, a volume set
// of one, and 0 for anything else (volume sets and tapes' mounts are
// later work).
func (env *Environment) volumeCount(d *iodev.Device) uint32 {
	if env.Mounts == nil || d.DevClass != iodev.DeviceClassDisk {
		return 0
	}

	if _, mounted := env.Mounts.Ownership(d.Name); mounted {
		return 1
	}

	return 0
}

// volumeInfo returns d's volume items: from the volume mounted on it, if
// there is one and it can be read, as SHOW DEVICE/FULL does, and
// otherwise from the device record's fields.
func (env *Environment) volumeInfo(d *iodev.Device) volumeFacts {
	v := volumeFacts{label: d.VolName, maxBlock: d.MaxBlock, freeBlocks: d.FreeBlocks, cluster: d.Cluster, maxFiles: d.MaxFiles}

	if env.Mounts == nil {
		return v
	}

	stats, mounted, err := env.Mounts.VolumeSpace(d.Name)
	if !mounted || err != nil {
		// A drive learns its size, as it does its RCT, at its first
		// mount, and keeps it after DISMOUNT: VMS 7.1's DUA drives said
		// MAXBLOCK 0 before any mount (testdata/mnt191's A02) and the
		// volume's size after one (Z01). A drive without DEV$M_RCT has
		// had no volume mounted (dclcmd's diskDevChar). A RAM disk keeps
		// its own size.
		if !mounted && d.DevClass == iodev.DeviceClassDisk && d.DevChar&vmsdef.Symbols["DEV$M_RCT"] == 0 &&
			!strings.HasPrefix(strings.TrimPrefix(d.Name, "_"), "MD") {
			v.maxBlock = 0
		}

		return v
	}

	v.maxBlock, v.freeBlocks = stats.TotalBlocks, stats.FreeBlocks
	v.cluster, v.maxFiles = uint32(stats.ClusterSize), stats.MaxFiles

	if label, ok := env.Mounts.CurrentLabel(d.Name); ok {
		v.label = label
	}

	return v
}

// serviceSysGetdvi is SYS$GETDVI and SYS$GETDVIW:
//
//	SYS$GETDVI[W] [efn] ,[chan] ,[devnam] ,itmlst [,iosb] [,astadr] [,astprm] [,nullarg]
//
// The device is the one channel chan (its low word) is assigned to, or,
// with chan 0, the one devnam names (see dviTarget). As for $GETJPI, the
// request completes at once: event flag efn (default 0) is cleared and
// then set, the IOSB gets the final status, and if astadr isn't 0 an AST
// is queued with astprm in the caller's mode. A request rejected before
// it starts (too few arguments, a bad event flag, an unwritable IOSB, no
// such device) completes nothing, but for a device name that can't be
// one (SS$_IVDEVNAM), whose status goes to the IOSB too. An item code not in the registry ends
// the item list with SS$_BADPARAM, and the request still completes with
// that status.
//
// Not implemented: the ASTLM quota (SS$_EXASTLM); other nodes' devices
// (SS$_NONLOCAL); secondary devices.
func serviceSysGetdvi(env *Environment, argv []uint32) (uint32, error) {
	if len(argv) < 4 {
		return ssInsfArg, nil
	}

	efn, chanNum, devnam, itmlst := argv[0], argv[1]&0xFFFF, argv[2], argv[3]
	iosb, astadr, astprm := optArg(argv, 4), optArg(argv, 5), optArg(argv, 6)

	flags, bit, st := env.eventFlagWord(efn)
	if st != 0 {
		return st, nil
	}

	*flags &^= 1 << bit

	if iosb != 0 && !env.storeQuad(iosb, 0) {
		return ssAccVio, nil
	}

	d, st := env.dviTarget(chanNum, devnam)
	if st == ssIvDevNam && devnam != 0 {
		// A name that can't be a device's completes the request with
		// that status in the IOSB, as VMS 7.1's did (testdata/ppf71's
		// D2: iosb 0144).
		if iosb != 0 {
			if err := env.mem.StoreLongword(env.cpu, iosb, st); err != nil {
				return ssAccVio, nil
			}
		}

		env.postFlag(efn, sched.ClassIOCompletion)

		return st, nil
	}

	if st != 0 {
		return st, nil
	}

	if env.cpu.DebugEnabled(registers.DebugDevices) {
		fmt.Fprintf(env.cpu.DebugWriter(), "DEBUG: SYS$GETDVI looks up device %s\n", d.Name)
	}

	status := env.walkItemList(itmlst, func(e itemListEntry) uint32 {
		item, ok := dviItem(e.ItemCode)
		if !ok {
			return ssBadParam
		}

		return env.storeItem(e, item(env, d))
	})
	if status == 0 {
		status = ssNormal
	}

	if iosb != 0 {
		if err := env.mem.StoreLongword(env.cpu, iosb, status); err != nil {
			return ssAccVio, nil
		}
	}

	env.postFlag(efn, sched.ClassIOCompletion)

	if astadr != 0 {
		env.queueAST(astadr, astprm, uint32(env.cpu.PSL().CurMod()))
	}

	return status, nil
}

// dviTarget finds the device a $GETDVI names, or the status saying why it
// can't (0 if it can):
//
//   - chan nonzero: the device the channel is assigned to; SS$_IVCHAN if
//     the channel isn't assigned (VMS 7.1: testdata/lib55), SS$_NOPRIV if
//     it was assigned from a more privileged mode than the caller's.
//   - otherwise devnam, a device name or a logical name for one (a
//     leading "_" suppresses translation, and a colon and anything after
//     it is ignored): SS$_IVLOGNAM if it is empty or longer than 63
//     characters, SS$_NOSUCHDEV if there's no such device.
//   - neither: SS$_IVDEVNAM.
func (env *Environment) dviTarget(chanNum, devnam uint32) (*iodev.Device, uint32) {
	if chanNum != 0 {
		c, found := env.findChannel(chanNum)
		if !found {
			return nil, ssIvChan
		}

		if c.Mode < uint32(env.cpu.PSL().CurMod()) {
			return nil, ssNoPriv
		}

		return c.Device, 0
	}

	if devnam == 0 {
		return nil, ssIvDevNam
	}

	name, ok, err := strGet(env, devnam, maxDeviceNameLength)
	if err != nil {
		return nil, ssAccVio
	}

	if !ok {
		return nil, ssIvLogNam
	}

	return env.dviTargetName(0, name, true)
}

// dviTargetName is dviTarget with the device name already read: name,
// if named (longer than 63 characters is SS$_IVLOGNAM).
func (env *Environment) dviTargetName(chanNum uint32, name string, named bool) (*iodev.Device, uint32) {
	if chanNum != 0 {
		return env.dviTarget(chanNum, 0)
	}

	if !named {
		return nil, ssIvDevNam
	}

	if name == "" || len(name) > maxDeviceNameLength {
		return nil, ssIvLogNam
	}

	device, st := env.deviceName(name)
	if st != 0 {
		return nil, st
	}

	// A drive the system has from the start is found empty (drives.go).
	d, found := env.FindDrive(device)
	if !found {
		return nil, ssNoSuchDev
	}

	return d, 0
}

func registerDVIServices(t *ServiceTable) {
	t.Register("SYS$GETDVI", serviceSysGetdvi)
	t.Register("SYS$GETDVIW", serviceSysGetdvi)
}

// operationCount is DVI$_OPCNT, the operations a device has completed:
// for a disk with a volume mounted, the logical I/O operations (block
// reads and writes) ods2 has counted since the mount, as SHOW
// DEVICE/FULL reports them; otherwise the device record's own count.
func (env *Environment) operationCount(d *iodev.Device) uint32 {
	if d.DevClass == iodev.DeviceClassDisk && env.Mounts != nil {
		if n, ok := env.Mounts.Operations(d.Name); ok {
			return n
		}
	}

	return d.OpCnt
}

// tapeMount is the mount of the tape drive d, if d is one with a tape
// mounted.
func (env *Environment) tapeMount(d *iodev.Device) (rms.TapeMount, bool) {
	if d.DevClass != iodev.DeviceClassTape || env.Mounts == nil {
		return rms.TapeMount{}, false
	}

	return env.Mounts.TapeMounted(d.Name)
}

// tapeMountStatus is the unit status a tape drive's mount adds: VALID
// while the volume is valid, DEADMO for a private mount, whose drive
// MOUNT allocated, and UNLOAD unless the mount was /NOUNLOAD, as VMS
// 7.1's showed %X1C10 for a private foreign mount, and %X1410 once the
// program had unloaded the reel (testdata/tp197's D03 and W01,
// testdata/drv198's T01; the others unconfirmed). A drive with no tape
// mounted adds nothing.
func (env *Environment) tapeMountStatus(d *iodev.Device) uint32 {
	m, mounted := env.tapeMount(d)
	if !mounted {
		return 0
	}

	sts := uint32(0)

	if s := env.Mounts.TapeUnit(d.Name).State(); s.Loaded && s.Valid {
		sts |= ucbValid
	}

	if !m.NoUnload {
		sts |= ucbUnload
	}

	if m.Owner.Kind == rms.MountPrivate || m.Owner.Kind == rms.MountShared {
		sts |= ucbDeadmo
	}

	return sts
}

// volumeNumber is d's DVI$_VOLNUMBER: 1 for a tape mounted, foreign or
// labeled, the first volume of its set (testdata/tp197's D03 and I02),
// and 0 otherwise (the items' comment).
func (env *Environment) volumeNumber(d *iodev.Device) uint32 {
	if _, mounted := env.tapeMount(d); mounted {
		return 1
	}

	return 0
}
