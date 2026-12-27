package io

import (
	"sort"
	"strconv"
	"strings"

	"github.com/tucats/govax/internal/vmsdef"
)

// DeviceClass identifies a device's VMS device class (DVI$_DEVCLASS), a
// DC$_ code (DeviceClassCode).
type DeviceClass int32

// Device classes govax's own code names; every other class number
// (DEFINE/DEVICE's dev_class keywords give VMS's others, e.g. TAPE=2,
// WORKSTATION=70) is legal to set but has no display name of its own.
//
// DeviceClassMailbox (DC$_MAILBOX) was added for the mailboxes $CREMBX
// creates (docs/planning/PHASE-26 - more system services.md subtask 29), and
// DeviceClassLP (DC$_LP) for the line printers LPA0: to LPA7:
// (docs/planning/PHASE-161
// - print queues.md, Decision 3), and DeviceClassTape (DC$_TAPE) for the
// tape drives MUA0: to MUA3: (docs/planning/PHASE-197 - tapes plan and
// containers.md, Decision 4).
const (
	DeviceClassNone    DeviceClass = 0
	DeviceClassDisk    DeviceClass = 1
	DeviceClassTape    DeviceClass = 2
	DeviceClassTT      DeviceClass = 66
	DeviceClassLP      DeviceClass = 67
	DeviceClassMailbox DeviceClass = 160
)

var deviceClassNames = map[DeviceClass]string{
	DeviceClassTT:      "terminal",
	DeviceClassDisk:    "disk",
	DeviceClassTape:    "tape",
	DeviceClassLP:      "printer",
	DeviceClassMailbox: "mailbox",
	DeviceClassNone:    "none",
}

// DeviceClassName returns class's display name, or "<unknown>" for any
// class not in the small table above — matching get_dev_class_name's own
// fallback, minus its bug: the C function loops "for (n = 0; n < 100; n++)"
// over dev_class_map's 3 actual entries, reading 97 elements past the end
// of the array. That's a plain out-of-bounds loop bound, not an ISA
// judgment call (this file is RTL tooling, not emulated VAX behavior — see
// doc.go), so it's fixed here rather than replicated.
func DeviceClassName(class DeviceClass) string {
	if name, ok := deviceClassNames[class]; ok {
		return name
	}

	return "<unknown>"
}

// Device types are numbered within each device class on VMS (DT$_RA92
// and the terminal type DT$_VT52 are both 64), so a type's name is
// looked up by class. The names are those DEFINE/DEVICE's dev_type
// keywords take, and each one's number is VMS's DT$_ code (vmsdef), so
// DVI$_DEVTYPE and SHOW DEVICE/FULL's "device type RA81" agree with VMS
// (docs/planning/PHASE-142 - DCL API support.md, A.3: the numbers were
// once eVAX's own, 14 of them wrong).
var (
	diskTypeNames = []string{
		"RK06", "RK07", "RP04", "RP05", "RP06", "RM03", "RP07", "RP07HT",
		"RL01", "RL02", "RX02", "RX04", "RM80", "TU58", "RM05", "RX01",
		"ML11", "RB02", "RB80", "RA80", "RA81", "RA60", "RZ01", "RD51",
		"RX50", "RX33", "RD31", "RD52", "RD32", "RD33", "RD53", "RD54",
		"RA70", "RA82", "RA71", "RA72", "RA90", "RA92", "RA73", "RAM_DISK",
	}
	terminalTypeNames = []string{"VT100"}

	// A printer's types are $LPDEF's LP$_ codes, which are the DT$_
	// codes of the same names: SET PRINTER's /LP11, /LA11, and /LA180.
	printerTypeNames = []string{"LP11", "LA11", "LA180"}

	// A tape's types are $DCDEF's tape DT$_ codes. govax's drives are
	// TU81s (Phase 197, Decision 4); the others name what a DEFINE/DEVICE
	// may set. Two pairs share a code in VMS's table (RV20 and RV80,
	// TF30 and TF85), and only the first of each is listed, so that a
	// code has one name.
	tapeTypeNames = []string{
		"TE16", "TU45", "TU77", "TS11", "TU78", "TA78", "TU80", "TU81",
		"TA81", "TK50", "MR_TU70", "MR_TU72", "MW_TSU05", "MW_TSV05",
		"TK70", "RV20", "TK60", "GENERIC_TU", "TA79", "TAPE9", "TA90",
		"TF30", "TF70", "TZ30",
	}

	deviceTypeNames = map[DeviceClass]map[uint32]string{
		DeviceClassDisk: typeCodes(diskTypeNames),
		DeviceClassTape: typeCodes(tapeTypeNames),
		DeviceClassTT:   typeCodes(terminalTypeNames),
		DeviceClassLP:   typeCodes(printerTypeNames),
	}
)

// typeCodes maps each name's DT$_ code to the name.
func typeCodes(names []string) map[uint32]string {
	codes := make(map[uint32]string, len(names))

	for _, name := range names {
		if code, ok := vmsdef.Symbols["DT$_"+name]; ok {
			codes[code] = name
		}
	}

	return codes
}

// DeviceTypeName returns the name of the device type t of class, and
// true, or "", false if t isn't one of the class's known types. Unlike
// DeviceClassName, there's no "<unknown>" fallback string: a caller like
// SHOW DEVICE/FULL wants to omit an unknown device type's clause entirely
// rather than print a placeholder, since — unlike device class, which
// every device genuinely has — most devices this emulator creates (in
// particular, MOUNT's own auto-created disk devices) never have a DevType
// set at all.
func DeviceTypeName(class DeviceClass, t uint32) (string, bool) {
	name, ok := deviceTypeNames[class][t]

	return name, ok
}

// DeviceClassCode returns the device class VMS numbers DC$_name (name in
// any case: "disk", "TERM"), and true, or 0, false for a name VMS
// doesn't have: DEFINE/DEVICE/DEVCLASS's keyword.
func DeviceClassCode(name string) (DeviceClass, bool) {
	code, ok := vmsdef.Symbols["DC$_"+strings.ToUpper(name)]

	return DeviceClass(code), ok
}

// DeviceTypeCode returns the device type VMS numbers DT$_name (name in
// any case: "rd54", "VT100", "NULL"), and true, or 0, false for a name
// VMS doesn't have: DEFINE/DEVICE/DEVTYPE's keyword.
func DeviceTypeCode(name string) (uint32, bool) {
	code, ok := vmsdef.Symbols["DT$_"+strings.ToUpper(name)]

	return code, ok
}

// Device is one DEFINE/DEVICE-created device record, the Go equivalent of
// devices.c's struct DEVICE. Field names follow the qualifier names in
// testdata/dcl/evax.dcl's define_device syntax rather than the C struct's
// exact spelling (e.g. DevBufSize not devbufsiz) — this is the emulator's
// own RTL bookkeeping data, not emulated VAX ISA state, so there's no
// fidelity reason to keep the C spelling. PID/OwnUIC are left for a caller
// to fill in (define_device.c reads OwnUIC from a qualifier and otherwise
// leaves PID at 0 until SYS$ASSIGN or SYS$ALLOC sets it from the calling
// process, internal/corevms's emulated Process — docs/planning/PHASE-26 - more
// system services.md).
type Device struct {
	Name string

	ACPPID     uint32
	Cluster    uint32
	Cylinders  uint32
	DevBufSize uint32
	DevChar    uint32
	DevChar2   uint32
	DevClass   DeviceClass
	DevDepend  uint32
	DevDepend2 uint32
	DevSts     uint32
	DevType    uint32
	ErrCnt     uint32
	FreeBlocks uint32
	LockID     uint32
	MaxBlock   uint32
	MaxFiles   uint32
	MountCount uint32
	OpCnt      uint32
	OwnUIC     uint32
	PID        uint32
	RecSize    uint32
	RefCnt     uint32
	Sectors    uint32
	Serial     uint32
	STS        uint32

	// Holder is the name shown as the owner of a device allocated to no
	// process: a started printer queue's symbiont, "SYMBIONT_1", holds
	// its printer so (docs/planning/PHASE-161 - print queues.md,
	// Decision 11). "" for none.
	Holder string

	VolName     string
	MediaName   string
	MediaType   string
	RootDevName string

	// AllocMode is the access mode an explicit allocation ($ALLOC) was
	// made in (UCB$B_AMOD): only that mode or a more privileged one may
	// deallocate the device, and image rundown deallocates user-mode
	// allocations. Meaningful only while Allocated().
	AllocMode uint32

	// Security is the device's security profile: who owns it, its
	// protection, its ACL. The system gives every device one when the
	// table makes it (DeviceTable.Made), from its class's template
	// (docs/planning/PHASE-192 - device security.md, Decision 1).
	Security SecurityProfile

	// Permanent is a terminal's permanent characteristics, which VMS
	// keeps in the UCB apart from the current ones (DevType, DevBufSize,
	// DevDepend, DevDepend2 above): the set IO$_SETCHAR and SET
	// TERMINAL/PERMANENT change, and a terminal returns to when its
	// session ends. internal/corevms's termchars.go keeps it.
	Permanent TerminalChars
}

// SecurityProfile is a device's security profile, as VMS keeps it in the
// device's object rights block: its owner's UIC, its protection mask
// (four 4-bit fields, system's lowest, a set bit denying that access:
// read, write, physical, logical), and its ACL in the form $SET_SECURITY
// takes (each ACE's bytes, one after another). Given says the system has
// given the device its profile.
//
// The owner here is the security owner. It isn't always the device's
// OwnUIC: a channel assigned to a terminal makes the assigner its OwnUIC
// (the implicit allocation) without making it the owner its protection
// is checked against, as VMS 7.1 showed (testdata/dev192's C01).
type SecurityProfile struct {
	Owner      uint32
	Protection uint32
	ACL        []byte
	Given      bool
}

// Copy is p with an ACL of its own, so that changing one doesn't change
// the other.
func (p SecurityProfile) Copy() SecurityProfile {
	p.ACL = append([]byte(nil), p.ACL...)

	return p
}

// TerminalChars is a terminal's set of characteristics, laid out as the
// device record's own: the terminal type, the page width, the TT$M_ bits
// with the page length in the high byte, and the TT2$M_ bits.
type TerminalChars struct {
	Type, BufSize, Depend, Depend2 uint32

	// Kept says the set has been taken from the current one: until then
	// the permanent characteristics are the current ones. Changed says
	// IO$_SETCHAR or SET TERMINAL/PERMANENT has set them since.
	Kept, Changed bool
}

// StatusOnline is UCB$M_ONLINE, the bit of a device's status (DVI$_STS)
// that says it is online: VMS 7.1 gave LPA0:'s STS as 16, this bit alone
// (testdata/prt161's D03).
const StatusOnline = 0x10

// devAllocated is DEV$M_ALL, the DEVCHAR bit VMS sets on an allocated
// device.
var devAllocated = vmsdef.Symbols["DEV$M_ALL"]

// Allocated reports whether d is allocated to a process (DEV$M_ALL in
// DevChar); d.PID then names the owner.
func (d *Device) Allocated() bool { return d.DevChar&devAllocated != 0 }

// nullDevice is the null device's name, which its generic name NL
// finds.
const nullDevice = "NLA0"

// devFOD is DEV$M_FOD, the DEVCHAR bit of a file-oriented device.
var devFOD = vmsdef.Symbols["DEV$M_FOD"]

// FileStructured reports whether d holds files: a disk, or a device whose
// DEVCHAR has DEV$M_FOD. The null device, a mailbox, and a terminal
// don't; VMS 7.1's DIRECTORY of NLA0: or MBA1: was SS$_NOTFILEDEV, and
// TYPE NL: typed nothing. (A disk is file-structured whatever its
// DEVCHAR, as a device DEFINE/DEVICE made may not have set it.)
func (d *Device) FileStructured() bool {
	return d.DevClass == DeviceClassDisk || d.DevChar&devFOD != 0
}

// Allocate marks d allocated to process pid in access mode mode, as
// $ALLOC does.
func (d *Device) Allocate(pid, mode uint32) {
	d.DevChar |= devAllocated
	d.PID = pid
	d.AllocMode = mode
}

// Deallocate clears d's allocation. SYS$ASSIGN also stamps d.PID, so
// it isn't only an allocation's owner: while a channel still holds the
// device (RefCnt), d.PID stays; with none, the device has no owner left,
// and d.PID is cleared. A PID left behind would outlive its process and
// keep others from the device (testdata/dev192's B04: TESTER's DEALLOCATE
// of TTA1:, then SS$_DEVALLOC for every later $ASSIGN of it).
func (d *Device) Deallocate() {
	d.DevChar &^= devAllocated
	d.AllocMode = 0

	if d.RefCnt == 0 {
		d.PID = 0
	}
}

// DeviceOptions carries define_device's own settable fields — everything
// define_device.c's GET_INT_FIELD/GET_STR_FIELD macros read from a DCL
// qualifier, each defaulting to zero/empty when the qualifier is absent
// (matching those macros' own else-branch). A plain data struct so this
// package doesn't need to know anything about internal/dcl —
// internal/dclcmd/device.go (this phase's console wiring) builds one from
// a dcl.Result.
type DeviceOptions struct {
	Cluster, Cylinders, DevBufSize, DevChar, DevChar2 uint32
	DevClass                                          DeviceClass
	DevDepend, DevDepend2                             uint32
	DevType                                           uint32
	FreeBlocks, LockID, MaxBlock, MaxFiles, OwnUIC    uint32
	RecSize, Sectors, Serial                          uint32
	VolName, MediaName, MediaType, RootDevName        string
}

// DeviceTypeNull is the device type of the null device NLA0:, which
// VMS 7.1 gave class DC$_MAILBOX and type 3 (testdata/mp/probe2).
const DeviceTypeNull = 3

// DeviceTypeRAMDisk is DT$_RAM_DISK, the device type of a RAM disk, an MD
// device (docs/planning/PHASE-96 - RAM disk.md).
const DeviceTypeRAMDisk = 58

// DeviceTable is the Go equivalent of devices.c's devices linked list.
type DeviceTable struct {
	// devices holds Defined devices most-recent-first, matching
	// find_device's own traversal order (new devices are prepended to the
	// C source's linked list, so a name defined twice resolves to its
	// most recent definition).
	devices []*Device

	// Made, when set, is called with each device Define makes, after it
	// is in the table: the system gives it its security profile there
	// (internal/corevms's devprofile.go). Redefine of a device already in
	// the table keeps its profile and doesn't call it.
	Made func(*Device)
}

// DiskTypeOptions returns the DeviceOptions for a disk of the well-known
// type typeName (such as "RD54"): its geometry from KnownDeviceOptions and
// its DevType number, so SHOW DEVICE names the type. It's false for a
// type KnownDeviceOptions doesn't list.
func DiskTypeOptions(typeName string) (DeviceOptions, bool) {
	typeName = strings.ToUpper(typeName)

	opts, ok := KnownDeviceOptions[typeName]
	if !ok {
		return DeviceOptions{}, false
	}

	opts.DevType, _ = DeviceTypeCode(typeName)

	return opts, true
}

// DiskTypeForBlocks returns the name of the well-known disk type whose
// volume has exactly blocks blocks (138672 is an RD53), and true, or ""
// and false when no type in KnownDeviceOptions has that size. MOUNT
// names a container's device by it, so that ALLOCATE/GENERIC RD53 finds
// it as VMS's found its scratch volumes' (docs/planning/PHASE-148 -
// volumes among users.md, A.9).
func DiskTypeForBlocks(blocks uint32) (string, bool) {
	for _, name := range diskTypeNames {
		if opts, ok := KnownDeviceOptions[name]; ok && opts.MaxBlock == blocks {
			return name, true
		}
	}

	return "", false
}

// KnownDeviceOptions is the default-geometry dictionary Define falls back to for
// well-known disk device types when a DEFINE/DEVICE qualifier didn't
// specify Cylinders/Sectors/MaxBlock explicitly. Values come from
// docs/DISK-DEVICES.md (sec/cyl/LBNs columns -> Sectors/Cylinders/
// MaxBlock); that chart's "surf" column has no equivalent field here.
var KnownDeviceOptions = map[string]DeviceOptions{
	"RX50": {
		Cylinders: 80,
		Sectors:   10,
		MaxBlock:  800,
		DevClass:  DeviceClassDisk,
	},
	"RX33": {
		Sectors:   15,
		Cylinders: 80,
		MaxBlock:  2400,
		DevClass:  DeviceClassDisk,
	},
	"RD51": {
		Sectors:   18,
		Cylinders: 306,
		MaxBlock:  21600,
		DevClass:  DeviceClassDisk,
	},
	"RD31": {
		Sectors:   17,
		Cylinders: 615,
		MaxBlock:  41560,
		DevClass:  DeviceClassDisk,
	},
	"RD52": {
		Sectors:   17,
		Cylinders: 512,
		MaxBlock:  60480,
		DevClass:  DeviceClassDisk,
	},
	"RD32": {
		Sectors:   17,
		Cylinders: 820,
		MaxBlock:  83204,
		DevClass:  DeviceClassDisk,
	},
	"RD33": {
		Sectors:   17,
		Cylinders: 1170,
		MaxBlock:  138565,
		DevClass:  DeviceClassDisk,
	},
	"RD53": {
		Sectors: 17,
		// VMS 7.1's SHOW DEVICE/FULL reports 1020 cylinders
		// (testdata/vol148).
		Cylinders: 1020,
		MaxBlock:  138672,
		DevClass:  DeviceClassDisk,
	},
	"RD54": {
		Sectors:   17,
		Cylinders: 1225,
		MaxBlock:  311200,
		DevClass:  DeviceClassDisk,
	},
	"RA60": {
		Sectors:   42,
		Cylinders: 1600,
		MaxBlock:  400176,
		DevClass:  DeviceClassDisk,
	},
	"RA70": {
		Sectors:   33,
		Cylinders: 1507,
		MaxBlock:  547041,
		DevClass:  DeviceClassDisk,
	},
	"RA80": {
		Sectors:   31,
		Cylinders: 546,
		MaxBlock:  237212,
		DevClass:  DeviceClassDisk,
	},
	"RA81": {
		Sectors:   51,
		Cylinders: 1258,
		MaxBlock:  891072,
		DevClass:  DeviceClassDisk,
	},
	"RA82": {
		Sectors:   57,
		Cylinders: 1435,
		MaxBlock:  1216665,
		DevClass:  DeviceClassDisk,
	},
	"RA71": {
		Sectors:   51,
		Cylinders: 1921,
		MaxBlock:  1367310,
		DevClass:  DeviceClassDisk,
	},
	"RA72": {
		Sectors:   51,
		Cylinders: 1921,
		MaxBlock:  1953300,
		DevClass:  DeviceClassDisk,
	},
	"RA90": {
		Sectors:   69,
		Cylinders: 2656,
		MaxBlock:  2376153,
		DevClass:  DeviceClassDisk,
	},
	"RA92": {
		Sectors:   73,
		Cylinders: 3101,
		MaxBlock:  2940951,
		DevClass:  DeviceClassDisk,
	},
	"RA73": {
		Sectors:   70,
		Cylinders: 2667,
		MaxBlock:  3920490,
		DevClass:  DeviceClassDisk,
	},
}

// NewDeviceTable returns an empty device table (matching devices == 0L).
func NewDeviceTable() *DeviceTable { return &DeviceTable{} }

// normalizeDeviceName upcases name and strips one trailing ':', matching
// find_device's own dname preparation.
func normalizeDeviceName(name string) string {
	return strings.TrimSuffix(strings.ToUpper(name), ":")
}

// Define creates and registers a new device named name, matching
// define_device — which always succeeds once its (C) allocation succeeds;
// a Go allocation always does, so this never fails. define_device.c's
// "fill in stuff we know without being told" fields (pid/devsts/errcnt/
// acppid/refcnt/mountcount/opcnt/sts) all start at 0, which is already
// this struct's zero value, so there's nothing to set explicitly for them.
func (t *DeviceTable) Define(name string, opts DeviceOptions) *Device {
	d := &Device{
		Name:        strings.ToUpper(name),
		Cluster:     opts.Cluster,
		Cylinders:   opts.Cylinders,
		DevBufSize:  opts.DevBufSize,
		DevChar:     opts.DevChar,
		DevChar2:    opts.DevChar2,
		DevClass:    opts.DevClass,
		DevDepend:   opts.DevDepend,
		DevDepend2:  opts.DevDepend2,
		DevType:     opts.DevType,
		FreeBlocks:  opts.FreeBlocks,
		LockID:      opts.LockID,
		MaxBlock:    opts.MaxBlock,
		MaxFiles:    opts.MaxFiles,
		OwnUIC:      opts.OwnUIC,
		RecSize:     opts.RecSize,
		Sectors:     opts.Sectors,
		Serial:      opts.Serial,
		VolName:     opts.VolName,
		MediaName:   opts.MediaName,
		MediaType:   opts.MediaType,
		RootDevName: opts.RootDevName,
	}

	knownDefaults(d)
	classDefaults(d)

	t.devices = append([]*Device{d}, t.devices...)

	if t.Made != nil {
		t.Made(d)
	}

	return d
}

// knownDefaults gives d, if its name is a well-known device's
// (KnownDeviceOptions), that device's class and geometry wherever d's
// definition left them zero.
func knownDefaults(d *Device) {
	defs, ok := KnownDeviceOptions[d.Name]
	if !ok {
		return
	}

	if d.DevClass == 0 {
		d.DevClass = defs.DevClass
	}

	if d.Cylinders == 0 {
		d.Cylinders = defs.Cylinders
	}

	if d.MaxBlock == 0 {
		d.MaxBlock = defs.MaxBlock
	}

	if d.Sectors == 0 {
		d.Sectors = defs.Sectors
	}
}

// Redefine gives the device named name opts' settings, as Define does,
// but changes a device already in the table in place rather than adding
// a second record that hides it: what the system has counted on it (its
// reference count, operations, allocation, owner) is kept. A device not
// in the table is Defined. It is how an MD device (a RAM disk) defined
// again gets its new size (docs/planning/PHASE-96 - RAM disk.md,
// Decision 5), and how DEFINE/DEVICE of any device already in the table
// changes it, so the table never holds two records of one name.
func (t *DeviceTable) Redefine(name string, opts DeviceOptions) *Device {
	d, ok := t.Find(name)
	if !ok {
		return t.Define(name, opts)
	}

	allocated := d.DevChar & devAllocated

	d.Cluster, d.Cylinders, d.DevBufSize = opts.Cluster, opts.Cylinders, opts.DevBufSize
	d.DevChar, d.DevChar2 = opts.DevChar|allocated, opts.DevChar2
	d.DevClass, d.DevType = opts.DevClass, opts.DevType
	d.DevDepend, d.DevDepend2 = opts.DevDepend, opts.DevDepend2
	d.FreeBlocks, d.LockID, d.MaxBlock, d.MaxFiles = opts.FreeBlocks, opts.LockID, opts.MaxBlock, opts.MaxFiles
	d.RecSize, d.Sectors, d.Serial = opts.RecSize, opts.Sectors, opts.Serial
	d.VolName, d.MediaName, d.MediaType, d.RootDevName = opts.VolName, opts.MediaName, opts.MediaType, opts.RootDevName

	if opts.OwnUIC != 0 {
		d.OwnUIC = opts.OwnUIC
	}

	knownDefaults(d)
	classDefaults(d)

	return d
}

// classDefaults gives d what every device of its class has: a printer is
// online (StatusOnline), as LPA0: was on VMS 7.1, which a definition
// can't say, DEFINE/DEVICE having no qualifier for a device's status.
func classDefaults(d *Device) {
	if d.DevClass == DeviceClassLP {
		d.STS |= StatusOnline
	}
}

// Find looks up a device by name, matching find_device: case-insensitive,
// with one trailing ':' stripped if present (so "TTA0" and "TTA0:" both
// resolve the same device). NL is the null device's generic name, NLA0.
func (t *DeviceTable) Find(name string) (*Device, bool) {
	name = normalizeDeviceName(name)
	if name == "NL" {
		name = nullDevice
	}
	for _, d := range t.devices {
		if d.Name == name {
			return d, true
		}
	}

	return nil, false
}

// Remove takes d out of the table, reporting whether it was there. It is
// how a deleted mailbox (docs/planning/PHASE-26 - more system services.md
// subtask 29) stops being a device; nothing removes the devices DEFINE/DEVICE
// creates.
func (t *DeviceTable) Remove(d *Device) bool {
	for i, e := range t.devices {
		if e == d {
			t.devices = append(t.devices[:i], t.devices[i+1:]...)

			return true
		}
	}

	return false
}

// All returns every defined device, most-recently-Defined first (matching
// Find's own traversal order) — the enumeration show_device (SHOW DEVICE)
// walks.
func (t *DeviceTable) All() []*Device {
	out := make([]*Device, len(t.devices))
	copy(out, t.devices)

	return out
}

// Sorted returns every defined device in the order VMS's SHOW DEVICE
// lists them: grouped by device class, the name's first two letters ("DU",
// "MB", "TT"), the groups in alphabetical order, and within a group by
// controller letter and then by unit number, compared as a number so that
// DUA2 comes before DUA10.
func (t *DeviceTable) Sorted() []*Device {
	out := t.All()

	sort.SliceStable(out, func(i, j int) bool {
		return deviceNameLess(out[i].Name, out[j].Name)
	})

	return out
}

// deviceNameLess orders two device names: by the letters before the unit
// number (the class and controller, "DUA"), then by the unit number's
// value, then, for names that are otherwise equal, by their text.
func deviceNameLess(a, b string) bool {
	aLetters, aUnit, aNumbered := splitDeviceName(a)
	bLetters, bUnit, bNumbered := splitDeviceName(b)

	if aLetters != bLetters {
		return aLetters < bLetters
	}

	if aNumbered && bNumbered && aUnit != bUnit {
		return aUnit < bUnit
	}

	if aNumbered != bNumbered {
		return !aNumbered // a name with no unit number first
	}

	return a < b
}

// splitDeviceName splits a device name such as "DUA12" into the text
// before its trailing digits ("DUA") and the unit number those digits
// make (12). numbered is false when the name doesn't end in digits, or
// when they are too many to be a unit number.
func splitDeviceName(name string) (letters string, unit uint64, numbered bool) {
	end := len(name)
	for end > 0 && name[end-1] >= '0' && name[end-1] <= '9' {
		end--
	}

	if end == len(name) {
		return name, 0, false
	}

	n, err := strconv.ParseUint(name[end:], 10, 64)
	if err != nil {
		return name, 0, false
	}

	return name[:end], n, true
}

// removableMedia are the disk types whose medium leaves the drive: the
// diskettes and DECtape II, and the removable packs and cartridges.
var removableMedia = map[string]bool{
	"RX01": true, "RX02": true, "RX04": true, "RX33": true, "RX50": true, "TU58": true,
	"RK06": true, "RK07": true, "RL01": true, "RL02": true, "RP04": true, "RP05": true,
	"RP06": true, "RM03": true, "RM05": true, "RA60": true,
}

// RemovableMedia reports whether a disk of type name (DiskTypeForBlocks's
// names) has a removable medium, one that a dismount unloads: VMS 7.1's
// DISMOUNT left an RX33's drive empty and an RD53's disk in its drive
// (govax's testdata/inc202, U01, and testdata/mnt191, Z01). The other
// types are DEC's catalog, unconfirmed.
func RemovableMedia(name string) bool {
	return removableMedia[strings.ToUpper(name)]
}
