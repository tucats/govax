// Package mountrtl implements the $MOUNT and $DISMOU services, which mount and
// dismount disk and tape volumes for a program.
//
// Mounting opens the disk or reel in a drive as a file system that programs can
// use. VMS keeps these two services in shareable images, not in the system
// service vector. $MOUNT is in MOUNTSHR.EXE, and $DISMOU is in DISMNTSHR.EXE.
// A program calls them as it calls any service, but its image refers to one
// of those images and an offset in its transfer vector.
//
// internal/rtlimage builds both images from its MACRO-32 sources
// (src/mnt_*.mar and src/dmt_*.mar). Behind each entry is a stub whose XFC
// instruction runs a Go routine from this package. [Register] installs those
// routines.
//
// # Entries
//
//   - SYS$MOUNT (mount.go) reads an item list that names the devices, labels,
//     and options. It checks every item before it mounts anything.
//   - SYS$DISMOU (dismount.go) dismounts a volume, or marks it for dismount
//     while its files are open.
//   - GOVAX$MOUNT_CONTAINER (container.go) is an entry that only govax has. It
//     attaches a host file to a drive for one mount, for the MOUNT/CONTAINER
//     command.
//   - SYS$VMOUNT is an entry that no manual describes. It signals the NOTIMPL
//     message.
//
// # The mount engine
//
// This package only converts arguments and statuses. The work is done by
// MountVolume and DismountVolume in internal/dclcmd, reached through the
// corevms.VolumeServices interface that the machine installs. The MOUNT and
// DISMOUNT commands are PL/I programs that call these services
// (internal/mountcmd), so a command and a program follow the same rules.
//
// A mount may wait for an operator to load the volume. The service is then
// called again from its beginning, as every waiting service is, and finds the
// state of its mount in the image's data. That state is canceled if the image
// ends first.
//
// # Security
//
// SYS$MOUNT never opens a host file. Only GOVAX$MOUNT_CONTAINER can, and
// internal/dclcmd (containers.go) decides whether the process may attach that
// file. Keep the two entries separate.
//
// # Testing
//
// The unit tests cover the item list and each service. TestMNT193Oracle and
// TestMNT193bOracle in internal/multitest compare them with output recorded
// on VMS (testdata/mnt193 and testdata/mnt193b). To add an item code, add its
// rule to mountItemRules in mount.go. See also
// "docs/planning/PHASE-193 - mount services.md".
package mountrtl
