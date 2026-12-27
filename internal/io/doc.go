// Package io implements the govax device table, which records every device that
// VMS can name: disks, tape drives, terminals, line printers, and mailboxes. Other
// packages import it as iodev, because its name is also that of a package in the
// Go standard library.
//
// Despite its name, the package transfers no data. It holds the description of
// each device, and other packages do the work of a driver. It imports only
// internal/vmsdef, which supplies the VMS names and codes of device types.
//
// # Background
//
// VMS keeps a data structure in memory for each device, the unit control block
// (UCB). A program names the device by a name such as DUA0:, in which DU is the
// kind of device, A is the controller, and 0 is the unit number. The program calls
// $GETDVI to ask about a device, and $ASSIGN to open a channel to it. The [Device]
// type is the govax form of a UCB. It holds the values that $GETDVI reports,
// together with the state that changes while the system runs, such as the process
// that allocated the device and the number of channels open to it.
//
// VMS classifies devices by two numbers. The class is the general kind (DC$_DISK,
// DC$_TERM), and the type is the exact model within that class (DT$_RD54). The
// functions [DeviceClassName], [DeviceClassCode], [DeviceTypeName], and
// [DeviceTypeCode] translate between these numbers and their names.
//
// # Code organization
//
// The package has two source files:
//
//   - device.go contains [Device], [DeviceTable], and the table of known disk
//     types with their geometry ([DiskTypeOptions], [DiskTypeForBlocks]).
//   - mediaid.go contains [MediaID], which packs a device name and media type into
//     the longword that the DVI$_MEDIA_ID item of $GETDVI returns.
//
// [DeviceTable.Define] adds a device, [DeviceTable.Redefine] changes one in place,
// and [DeviceTable.Find] looks one up by name. Find ignores case and a trailing
// colon. [DeviceTable.Sorted] returns the devices in the order that SHOW DEVICE
// uses.
//
// # Users of the table
//
// Each machine has one table, which internal/machine creates and every process
// shares. An INIT of the machine does not clear it. The other packages use it as
// follows:
//
//   - internal/corevms contains the drivers, $GETDVI, $ASSIGN, $ALLOC, and the
//     check of who may use a device.
//   - internal/dclcmd contains the commands that define and show devices, such as
//     DEFINE/DEVICE, SHOW DEVICE, and MOUNT.
//   - internal/rms reads the disk geometry when it initializes a volume. Its own
//     mount table records which container is in each drive.
//
// Logical names are not devices. Package internal/lnm translates them.
//
// # Rules for maintainers
//
// The following rules apply to changes:
//
//   - Two fields name an owner, and they have different meanings. OwnUIC belongs to
//     the process that allocated the device. The Security field holds the security
//     profile, whose owner decides access to the device.
//   - The Made field of DeviceTable is a function that runs for each new device.
//     Package corevms sets it, so that every device receives a security profile
//     from the template for its class. Add devices only through Define.
//   - Do not add an access check here. The check is in devprofile.go in
//     internal/corevms, and TestNoUncheckedDeviceAccess enforces its use.
//   - To add a disk type, add its geometry to the table in device.go, and describe
//     the type in docs/DISK-DEVICES.md.
//
// # Further reading
//
// See docs/VAX-VMS-INTERNALS.md for devices and drivers as a whole,
// docs/DISK-DEVICES.md for the disk types, and docs/planning/PHASE-192 - device
// security.md for the security profiles.
package io
