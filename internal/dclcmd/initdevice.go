package dclcmd

import (
	"regexp"
	"strings"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/rms"
	"github.com/tucats/govax/internal/vmsdef"
	"github.com/tucats/govax/internal/vmserrors"
)

// This file holds the device checks MOUNT, DISMOUNT, and INITIALIZE make
// before they look at a volume, and INITIALIZE device label, VMS's form
// of the command, carried out on the container attached to the drive
// (docs/planning/PHASE-191 - containers and devices.md, Decision 16).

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
// (deviceExists), one with a container attached, or one it has from the
// start (corevms.StartingDrive). A higher unit nothing has made is
// NOSUCHDEV, as VMS 7.1's DUA9 was (testdata/mnt191's E02).
func (c *Context) driveExists(physical string) bool {
	if c.deviceExists(physical) {
		return true
	}

	if _, attached := c.Mounts.AttachmentOf(physical); attached {
		return true
	}

	return corevms.StartingDrive(physical)
}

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

// InitializeDevice is INITIALIZE device label, VMS's form: a new, empty
// volume labeled label is written over the container attached to the
// device's drive, which keeps its size (docs/planning/PHASE-191 -
// containers and devices.md, Decision 16; rms's InitializeAttached), owned
// by the caller's UIC, as VMS's default /OWNER_UIC is. VMS 7.1 said
// nothing and left $STATUS SS$_NORMAL (testdata/mnt191's Q03). A label
// not given is asked for, "_Label: ", as DCL asks for a missing
// parameter. The refusals, in order:
//
//   - a name that isn't a device's, %SYSTEM-F-IVDEVNAM, and a device the
//     system hasn't, %SYSTEM-W-NOSUCHDEV (%X00000908, VMS 7.3:
//     testdata/msg157's K08);
//   - a device with a volume mounted, %SYSTEM-F-DEVMOUNT (Q01);
//   - an empty drive, %INIT-F-MEDOFL (%X107501A4, Q02), and an empty tape
//     drive %SYSTEM-F-MEDOFL (testdata/drv198's Y03);
//   - a volume another owns, without VOLPRO, %INIT-F-NOVOLPRO
//     (%X107528AC, O01; the DCL Dictionary: a blank disk, or one the
//     caller's UIC or [0,0] owns, needs nothing);
//   - a drive whose protection gives the caller neither read nor control
//     access, %INIT-F-NOPRIV (Decision 17; its place unconfirmed: only a
//     privileged user reached it on VMS);
//   - a write-locked drive, %INIT-F-WRITLCK (unconfirmed).
//
// INIT's statuses carry STS$M_INHIB_MSG, the message shown, as MOUNT's do.
//
// A disk's volume takes o's disk qualifiers (initdisk.go); a tape
// drive's reel gets an ANSI volume instead (tapeinit.go), with o's
// tape qualifiers.
func (c *Context) InitializeDevice(device, label string, o InitializeOptions) error {
	label = strings.ToUpper(strings.TrimSpace(label))
	for label == "" {
		if c.AskParameter == nil {
			return vmserrors.New(vmserrors.CLI_INSFPRM)
		}

		reply, more := c.AskParameter("_Label: ")
		if !more {
			c.setStatus(ssNormal | stsInhibitMsg)

			return nil
		}

		label = strings.ToUpper(strings.TrimSpace(parameterText(strings.TrimSpace(reply))))
	}

	physical, err := c.mountDevice(device)
	if err != nil {
		return err
	}

	_, tapeMounted := c.Mounts.TapeMounted(physical)

	switch _, mounted := c.Mounts.Lookup(physical); {
	case !c.driveExists(physical):
		return vmserrors.New(vmserrors.SS_NOSUCHDEV)
	case mounted, tapeMounted:
		return statusFailure(ssDevMount)
	}

	tape, isTape := c.tapeDrive(physical)

	attachment, attached := c.Mounts.AttachmentOf(physical)
	if !attached {
		if isTape {
			return statusFailure(ssMedOfl)
		}

		return mountFailure(vmserrors.INIT_MEDOFL)
	}

	if isTape {
		return c.initializeTape(tape, physical, label, o)
	}

	if id, volume := c.Mounts.AttachedIdentity(physical); volume && id.OwnerUIC != 0 &&
		id.OwnerUIC != c.processUIC() && c.RTL != nil && c.RTL.CommandPrivilege("INITIALIZE") != 0 {
		return mountFailure(vmserrors.INIT_NOVOLPRO)
	}

	if err := c.mayUseDevice(physical, vmserrors.INIT_NOPRIV); err != nil {
		return err
	}

	if attachment.WriteLocked {
		return mountFailure(vmserrors.INIT_WRITLCK)
	}

	in, err := c.diskInit(label, o)
	if err != nil {
		return err
	}

	if err := c.Mounts.InitializeAttachedWith(physical, in); err != nil {
		return vmserrors.Wrap(vmserrors.CLI_INITFAIL, rms.ExplainOwn(err, true), device)
	}

	return c.normalStatus(nil)
}
