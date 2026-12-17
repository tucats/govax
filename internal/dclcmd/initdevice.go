package dclcmd

import (
	"regexp"
	"strings"

	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// This file holds the device checks MOUNT, DISMOUNT, and INITIALIZE make
// before they look at a volume, and INITIALIZE device label, VMS's form
// of the command, which govax doesn't carry out: a volume is made by
// INITIALIZE/CONTAINER, in a host file (docs/planning/PHASE-157 -
// normalized messages.md, subtask 7).

// The system's conditions these commands report, besides SS$_NOSUCHDEV
// (vmserrors.SS_NOSUCHDEV): SS$_IVDEVNAM, "invalid device name";
// SS$_DEVMOUNT, "device is already mounted"; and SS$_MEDOFL, "medium is
// offline".
var (
	ssIvDevNam  = vmsdef.Symbols["SS$_IVDEVNAM"]
	ssNoSuchDev = vmsdef.Symbols["SS$_NOSUCHDEV"]
	ssDevMount  = vmsdef.Symbols["SS$_DEVMOUNT"]
	ssMedOfl    = vmsdef.Symbols["SS$_MEDOFL"]
)

// deviceNameForm is a physical device's name, without its colon or an
// allocation class: a device type of two letters, a controller letter,
// and a unit number ("DUA1"), or a generic name that leaves out the unit,
// or the controller and the unit ("DUA", "DU"), which MOUNT completes
// (ResolveUnit).
var deviceNameForm = regexp.MustCompile(`^[A-Z]{2}[A-Z]?[0-9]{0,5}$`)

// deviceNameValid reports whether physical, a device name as mountDevice
// gives it, has a device's form (deviceNameForm), so that MOUNT may make a
// device of that name for a container. One that hasn't is a device the
// system can't have: MOUNT's %MOUNT-F-NOSUCHDEV, as VMS 7.3's MOUNT
// NOSUCHDEV: said it (testdata/msg157's K08).
func deviceNameValid(physical string) bool {
	name := strings.ToUpper(strings.TrimPrefix(physical, "_"))
	if i := strings.LastIndexByte(name, '$'); i >= 0 {
		name = name[i+1:]
	}

	return deviceNameForm.MatchString(name)
}

// driveExists reports whether physical is a disk drive MOUNT may find
// empty and ask the operators to load (docs/planning/PHASE-191 -
// containers and devices.md, Decision 11): one the system has
// (deviceExists), one with a container attached, or one of the first
// eight units of a disk controller, which a govax system has from the
// start, as a VAX has the drives its controllers were built with. A
// higher unit nothing has made is NOSUCHDEV, as VMS 7.1's DUA9 was
// (testdata/mnt191's E02). The eight are govax's choice; VMS's drives
// are the hardware's.
func (c *Context) driveExists(physical string) bool {
	if c.deviceExists(physical) {
		return true
	}

	if _, attached := c.Mounts.AttachmentOf(physical); attached {
		return true
	}

	name := strings.ToUpper(strings.TrimPrefix(physical, "_"))
	if i := strings.LastIndexByte(name, '$'); i >= 0 {
		name = name[i+1:]
	}

	return startingDrive.MatchString(name)
}

// startingDrive is the name of one of the drives a govax system has from
// the start: a disk's device type (D and a letter), a controller letter,
// and a unit from 0 to 7.
var startingDrive = regexp.MustCompile(`^D[A-Z][A-Z][0-7]$`)

// deviceExists reports whether the system has physical, a device name as
// mountDevice gives it: a device with a record (MOUNT made one, or
// DEFINE/DEVICE did), or one with a volume mounted. With no device table
// (a bare Context), every device exists.
func (c *Context) deviceExists(physical string) bool {
	if c.Devices == nil {
		return true
	}

	if _, mounted := c.Mounts.Lookup(physical); mounted {
		return true
	}

	_, found := c.Devices.Find(physical)

	return found
}

// InitializeDevice is INITIALIZE device label, VMS's form, as VMS answers
// it when it can't initialize the device: a device the system hasn't is
// %SYSTEM-W-NOSUCHDEV (%X00000908, VMS 7.3: testdata/msg157's K08), one
// with a volume mounted %SYSTEM-F-DEVMOUNT, and any other
// %SYSTEM-F-MEDOFL, a drive with no medium in it, which is what a govax
// device without a container is (both govax's choice). A name that isn't
// a device's is %SYSTEM-F-IVDEVNAM.
func (c *Context) InitializeDevice(device string) error {
	physical, err := c.mountDevice(device)
	if err != nil {
		return err
	}

	switch _, mounted := c.Mounts.Lookup(physical); {
	case !c.deviceExists(physical):
		return vmserrors.New(vmserrors.SS_NOSUCHDEV)
	case mounted:
		return statusFailure(ssDevMount)
	}

	return statusFailure(ssMedOfl)
}
