package mountrtl

import (
	"encoding/binary"
	"strings"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// SYS$MOUNT (docs/planning/PHASE-193 - mount services.md, Decisions 4
// to 6): the item list read and checked here, the rest of the mount the
// engine's (corevms.VolumeServices), in the order VMS 7.1's service
// checked them (the probe, testdata/mnt193's C and D cases):
//
//  1. the item list: ACCVIO, BADPARAM, CONFQUAL, the counts of devices
//     and labels, the items and flags no disk takes (this file);
//  2. the volume's kind's privilege, SYSNAM or GRPNAM;
//  3. MNT$_PROCESSOR's OPER;
//  4. the device, and its protection;
//  5. the OPER items, WINDOW, EXTENT, FILEID, and QUOTA;
//  6. the medium, and the label (2 to 6 the engine's).
//
// Every status is MOUNT's (facility 114): a system condition at severity
// F under MOUNT's facility, as VMS returns them. With MNT$M_MESSAGE the
// service writes a failure's message to the process's SYS$OUTPUT and
// returns the status with its inhibit bit set (report).

// itemCode is the value of $MNTDEF's MNT$_name.
func itemCode(name string) uint16 { return uint16(vmsdef.ProbedDefinitions["MNT$_"+name]) }

// mountFlag is the value of $MNTDEF's MNT$M_name.
func mountFlag(name string) uint32 { return vmsdef.ProbedDefinitions["MNT$M_"+name] }

// stsInhibitMsg is STS$M_INHIB_MSG: the message is shown already.
const stsInhibitMsg = 0x10000000

// mountItemRule is what $MOUNT does with one item code.
type mountItemRule int

const (
	// itemTaken: the item is carried out (decodeItem).
	itemTaken mountItemRule = iota

	// itemIgnored: taken, and changes nothing on govax's disks, which
	// have no caches or ACPs to tune (ACCESSED, EXTENSION, LIMIT).
	itemIgnored

	// itemOper: the OPER items (WINDOW, EXTENT, FILEID, QUOTA), which
	// the engine checks after the device and which change nothing.
	itemOper

	// itemShadow: a shadow set's items; govax has no shadow sets.
	itemShadow

	// itemTape: a tape's items, MOUNT's ILLOPT for a disk.
	itemTape

	// itemIllQual: MNT$_DENSITY, and codes $MNTDEF leaves unnamed that
	// VMS 7.1 refused the same way: MOUNT's ILLQUAL for a disk.
	itemIllQual

	// itemConfQual: codes $MNTDEF leaves unnamed that VMS 7.1 refused
	// with MOUNT's CONFQUAL.
	itemConfQual
)

// mountItemRules are $MNTDEF's item codes, VMS 7.1's (the probe's B01),
// and what $MOUNT does with each. A code not here is BADPARAM, as an
// unknown code was (C03). The numbers $MNTDEF leaves unnamed are what
// VMS 7.1's $MOUNT did with each, given a longword of 0 (testdata/
// mnt193b's N01): ILLQUAL, CONFQUAL, or ILLOPT; 13, 15 to 17, 1D, and 27
// were BADPARAM, and aren't here. What another value does is
// unconfirmed.
var mountItemRules = map[uint16]mountItemRule{
	itemCode("DEVNAM"):        itemTaken,
	itemCode("VOLNAM"):        itemTaken,
	itemCode("LOGNAM"):        itemTaken,
	itemCode("FLAGS"):         itemTaken,
	itemCode("COMMENT"):       itemTaken,
	itemCode("OWNER"):         itemTaken,
	itemCode("VPROT"):         itemTaken,
	itemCode("PROCESSOR"):     itemTaken,
	itemCode("VOLSET"):        itemTaken,
	itemCode("ACCESSED"):      itemIgnored,
	itemCode("EXTENSION"):     itemIgnored,
	itemCode("LIMIT"):         itemIgnored,
	itemCode("WINDOW"):        itemOper,
	itemCode("EXTENT"):        itemOper,
	itemCode("FILEID"):        itemOper,
	itemCode("QUOTA"):         itemOper,
	itemCode("SHANAM"):        itemShadow,
	itemCode("SHAMEM"):        itemShadow,
	itemCode("SHAMEM_MGCOPY"): itemShadow,
	itemCode("SHAMEM_COPY"):   itemShadow,
	itemCode("BLOCKSIZE"):     itemTape,
	itemCode("RECORDSIZ"):     itemTape,
	itemCode("UCS"):           itemTape,
	itemCode("DENSITY"):       itemIllQual,

	0x18: itemIllQual,
	0x1F: itemIllQual,
	0x20: itemIllQual,
	0x21: itemIllQual,
	0x23: itemIllQual,
	0x1E: itemConfQual,
	0x22: itemConfQual,
	0x25: itemConfQual,
	0x26: itemConfQual,
	0x24: itemTape,
	0x28: itemTape,
	0x2A: itemTape,
}

// mountState is the image's $MOUNT waiting for an operator, if one is
// (ImageData): the call is made again when the wait is over (the XFC
// runs again), and takes it up. Image rundown, a Ctrl/Y's EXIT, a forced
// exit, or the process's deletion, gives it up (Rundown): OPRQSTCAN, and
// the request canceled, as VMS 7.1's MOUNT image gave it up
// (testdata/mnt193's G cases).
type mountState struct {
	pending corevms.MountPending
}

// mountStateKey is mountState's ImageData key.
type mountStateKey struct{}

// Rundown gives up the mount waiting, if any.
func (s *mountState) Rundown() {
	if s.pending != nil {
		s.pending.Cancel()
		s.pending = nil
	}
}

// mount is SYS$MOUNT(itmlst): the item list at argv[0] decoded and
// checked, then the engine's mount. An operator-assisted mount waits in
// the calling process, in LEF as VMS 7.1's batch job did, the other
// processes running (docs/planning/PHASE-193 - mount services.md,
// Decision 7).
func mount(env *corevms.Environment, argv []uint32) (uint32, error) {
	st := env.ImageData(mountStateKey{}, func() any { return &mountState{} }).(*mountState)

	if st.pending != nil {
		return st.next(env)
	}

	var list uint32
	if len(argv) > 0 {
		list = argv[0]
	}

	if env.System == nil || env.System.Volumes == nil {
		return report(env, 0, vmserrors.MOUNT_BADPARAM), nil
	}

	items, status := decodeMountItems(env, list)
	if status == 0 {
		status = checkMountItems(items, labelNeeded(env, items), onTape(env, items))
	}

	if status != 0 {
		return report(env, items.Flags, status), nil
	}

	status, pending := env.System.Volumes.Mount(env, items)
	if pending != nil {
		st.pending = pending

		return 0, env.WaitFor(pending.Ready, 0)
	}

	return status, nil
}

// next is the call made again while the mount waits: still waiting
// unless the wait's test is met, then the mount taken up, which ends it
// or waits again.
func (s *mountState) next(env *corevms.Environment) (uint32, error) {
	if !s.pending.Ready() {
		return 0, env.WaitFor(s.pending.Ready, 0)
	}

	status, done := s.pending.Next()
	if !done {
		return 0, env.WaitFor(s.pending.Ready, 0)
	}

	s.pending = nil

	return status, nil
}

// decodeMountItems reads the item list at list into MountItems: each
// string item's text, MNT$_FLAGS' two longwords (a FLAGS item of four
// bytes gives the first alone, as VMS 7.1 took one, the probe's C07),
// OWNER's UIC and VPROT's mask. A list or buffer it can't read is
// ACCVIO; a length of 0, a code of 0, or a code $MNTDEF doesn't have is
// BADPARAM (C02 to C04). Items is every code, in order, for
// checkMountItems and the engine.
func decodeMountItems(env *corevms.Environment, list uint32) (corevms.MountItems, uint32) {
	var items corevms.MountItems

	raw, status := env.ReadInputItems(list)
	if status != 0 {
		return items, mountStatus(status)
	}

	// The flags first, so that a refusal later in the list is reported
	// as MNT$M_MESSAGE asks.
	for _, it := range raw {
		if it.Code == itemCode("FLAGS") && len(it.Data) > 0 {
			items.Flags = littleEndian(it.Data, 0)
			items.Flags2 = littleEndian(it.Data, 4)
		}
	}

	for _, it := range raw {
		if _, known := mountItemRules[it.Code]; !known || len(it.Data) == 0 {
			return items, vmserrors.MOUNT_BADPARAM
		}

		items.Items = append(items.Items, it.Code)
		text := string(it.Data)

		switch it.Code {
		case itemCode("DEVNAM"):
			items.Devices = append(items.Devices, text)
		case itemCode("VOLNAM"):
			items.Labels = append(items.Labels, text)
		case itemCode("VOLSET"):
			items.VolumeSet = text
		case itemCode("LOGNAM"):
			items.LogicalName = text
		case itemCode("COMMENT"):
			items.Comment = text
		case itemCode("OWNER"):
			items.Owner, items.HasOwner = littleEndian(it.Data, 0), true
		case itemCode("VPROT"):
			items.Protection, items.HasProtection = uint16(littleEndian(it.Data[:min(len(it.Data), 2)], 0)), true
		case itemCode("BLOCKSIZE"):
			items.BlockSize = littleEndian(it.Data, 0)
		case itemCode("RECORDSIZ"):
			items.RecordSize = littleEndian(it.Data, 0)
		case itemCode("DENSITY"):
			items.Density, items.HasDensity = littleEndian(it.Data, 0), true
		}
	}

	return items, 0
}

// littleEndian is the longword at data[at:], as many of its bytes as data
// holds (none: 0).
func littleEndian(data []byte, at int) uint32 {
	var b [4]byte

	if at < len(data) {
		copy(b[:], data[at:])
	}

	return binary.LittleEndian.Uint32(b[:])
}

// checkMountItems is the rest of the item list's step: what the items
// and flags ask for together, in VMS 7.1's statuses (the probe's C and D
// cases). Its choices where the probe has no case are unconfirmed:
// SHANAM alone BADPARAM, as SHAMEM alone was; one disk drive and two
// labels NOTVOLSET, as two of each were (a tape drive takes a volume
// set's labels, docs/planning/PHASE-200 - RMS and DCL on tape.md); VOLSET naming no label it is given
// ILLOPT (govax has no volume sets), with its own label DUPVOLNAM; UCS
// ILLOPT, a tape's. needLabel is false for a mount that may leave the
// label out (labelNeeded).
//
// tapeDrive says the device is a tape drive (docs/planning/PHASE-198 -
// magtape driver.md, subtask 7): its mount takes MNT$_BLOCKSIZE,
// MNT$_RECORDSIZ, and MNT$_DENSITY, which the engine checks, and a
// mount of one needs no label when it is foreign (docs/planning/
// PHASE-199 - ANSI tape volumes.md, subtask 3). A tape's other items
// (UCS) are ILLOPT.
func checkMountItems(items corevms.MountItems, needLabel, tapeDrive bool) uint32 {
	flag := func(name string) bool { return items.Flags&mountFlag(name) != 0 }

	var shadowName, shadowMember, tape, illQual, confQual bool

	if tapeDrive && flag("FOREIGN") {
		needLabel = false
	}

	for _, code := range items.Items {
		if tapeDrive && (code == itemCode("BLOCKSIZE") || code == itemCode("RECORDSIZ") || code == itemCode("DENSITY")) {
			continue
		}

		switch mountItemRules[code] {
		case itemShadow:
			if code == itemCode("SHANAM") {
				shadowName = true
			} else {
				shadowMember = true
			}
		case itemTape:
			tape = true
		case itemIllQual:
			illQual = true
		case itemConfQual:
			confQual = true
		}
	}

	switch {
	case len(items.Devices) == 0:
		return vmserrors.MOUNT_BADPARAM
	case shadowName && shadowMember:
		return vmserrors.MOUNT_DEVCOUNT
	case shadowName || shadowMember:
		return vmserrors.MOUNT_BADPARAM
	case len(items.Labels) == 0 && !flag("OVR_IDENT") && needLabel:
		return vmserrors.MOUNT_BADPARAM
	case flag("OVR_IDENT") && (flag("SHARE") || flag("SYSTEM") || flag("GROUP")), confQual:
		return vmserrors.MOUNT_CONFQUAL
	case len(items.Devices) > 1 && len(items.Labels) == 1:
		return vmserrors.MOUNT_DEVCOUNT
	case len(items.Devices) > 1 || (len(items.Labels) > 1 && !tapeDrive):
		// A tape drive takes a volume set's labels, the volumes loaded
		// in turn (docs/planning/PHASE-200 - RMS and DCL on tape.md,
		// subtask 9b); several drives for one set aren't yet supported.
		return vmserrors.MOUNT_NOTVOLSET
	case items.VolumeSet != "" && labelGiven(items, items.VolumeSet):
		return vmserrors.MOUNT_DUPVOLNAM
	case items.VolumeSet != "":
		return vmserrors.MOUNT_ILLOPT
	case tape || flag("NOLABEL"):
		return vmserrors.MOUNT_ILLOPT
	case illQual:
		return vmserrors.MOUNT_ILLQUAL
	case flag("FOREIGN") && !tapeDrive:
		// VMS 7.1 mounts a disk foreign; govax refuses it (the author's
		// answer 3: a candidate phase), a deviation in DEVIATIONS.md.
		return vmserrors.MOUNT_ILLOPT
	}

	return 0
}

// labelNeeded reports whether items' mount must name a label: not for a
// container's (GOVAX$MOUNT_CONTAINER, whose volume is mounted whatever
// its label) nor a RAM disk's (VolumeServices.NeedsLabel).
func labelNeeded(env *corevms.Environment, items corevms.MountItems) bool {
	if items.Container != "" {
		return false
	}

	if len(items.Devices) == 0 {
		return true
	}

	return env.System.Volumes.NeedsLabel(env, items.Devices[0])
}

// onTape reports whether items' mount is of a tape drive
// (VolumeServices.TapeDrive).
func onTape(env *corevms.Environment, items corevms.MountItems) bool {
	if len(items.Devices) == 0 {
		return false
	}

	return env.System.Volumes.TapeDrive(env, items.Devices[0])
}

// labelGiven reports whether name, its trailing blanks dropped, is one
// of items' labels.
func labelGiven(items corevms.MountItems, name string) bool {
	name = strings.TrimRight(name, " ")

	for _, label := range items.Labels {
		if strings.TrimRight(label, " ") == name {
			return true
		}
	}

	return false
}

// mountStatus is a system condition as $MOUNT returns it: its message
// number under MOUNT's facility, at severity F (the probe: SS$_ACCVIO is
// %X0072000C, SS$_NOSUCHDEV %X0072090C).
func mountStatus(status uint32) uint32 {
	return vmserrors.MOUNT_BADPARAM&0x0FFF0000 | status&0xFFF8 | 4
}

// report is status as $MOUNT returns it: with MNT$M_MESSAGE in flags,
// its message written to the process's SYS$OUTPUT and its inhibit bit
// set; without, status alone.
func report(env *corevms.Environment, flags, status uint32) uint32 {
	if flags&mountFlag("MESSAGE") == 0 {
		return status
	}

	_, _ = env.PutOutput("%" + vmserrors.New(status).Error())

	return status | stsInhibitMsg
}
