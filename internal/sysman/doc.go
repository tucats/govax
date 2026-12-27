// Package sysman implements SYSMAN, the VMS System Management utility, and
// the older DISKQUOTA utility.
//
// A system manager uses SYSMAN to limit the disk space of each user, to load
// disks and tapes into drives, and to shut the system down. Commands are
// typed at the "SYSMAN>" prompt, given one at a time after MCR SYSMAN, or
// read from a command procedure with "@". internal/dclshell (sysman.go) runs
// this package in place of a VMS image, as it runs internal/authorize.
//
// # Command groups
//
//   - DISKQUOTA manages the quota file of a volume (diskquota.go).
//   - CONTAINER ATTACH, DETACH, and SHOW put a container in a drive, remove
//     it, and list the drives (container.go). A container is a host file that
//     holds a disk volume or a tape reel. Real VMS has no such command.
//     With /STEP, the reel is the first of a series, and the drive loads the
//     others in turn.
//   - SHUTDOWN NODE warns the users, counts down, and stops the system
//     (shutdown.go).
//   - SET and SHOW ENVIRONMENT, SET and SHOW PROFILE, DO, SPAWN, ATTACH, and
//     the other session commands are in frame.go. SYSMAN on VMS can send its
//     commands to a set of cluster nodes, its management environment. govax
//     is one node, so its environment is always the local node.
//
// The other command groups of VMS, such as LICENSE, PARAMETERS, and STARTUP,
// are not supported.
//
// DISKQUOTA was a separate utility before VMS 7.1 and is still available as
// one. [Utility.RunDiskquota] runs it at the "DISKQ>" prompt (diskq.go), over
// the same functions as the SYSMAN group.
//
// # Disk quotas
//
// A volume with quotas has a file, [000000]QUOTA.SYS, with an entry for each
// owner. An owner is a UIC or a resource identifier. The entry holds the
// blocks that the owner's files use, the permanent quota, and the overdraft.
// While quotas are enabled, the file system charges the blocks of each file,
// and one block for its header, to the owner. It refuses an operation that
// would exceed the owner's limits. REBUILD counts the usage of every owner
// again from the file headers of the volume.
//
// The charging rules are in internal/rms (quota.go). This package calls the
// quota API of that package (quotaentry.go), and so do the quota functions of
// the IO$_ACPCONTROL request. SYSMAN and a VAX program therefore always
// agree.
//
// # Structure
//
// A [Utility] is one run. It knows nothing of DCL. Its function fields supply
// what it needs from the process, such as the next command line, the work of
// SPAWN, and the shutdown countdown. A nil Shutdown or ContainerAttach means
// that the caller does not support that command. The grammars are
// internal/bootdata/files/sysman.dcl and diskquota.dcl.
//
// # Access
//
// Running SYSMAN requires OPER privilege, and running DISKQUOTA does not. The
// quota functions of internal/rms check the credentials for each volume.
//
// For CONTAINER, internal/dclcmd (containers.go) alone decides who may attach
// which host file, and a refusal returns here as a [ContainerFailure]. Do not
// add a second check of host files here.
//
// # Testing
//
// The tests run sessions on real containers. The DISKQUOTA messages and
// reports follow output recorded on VMS 7.1 (testdata/dq164), and those of
// SHUTDOWN NODE follow testdata/fit184. The message texts are in
// internal/vmsdef (sysmanmessages.go).
//
// See also "docs/planning/PHASE-164 - disk quotas.md" and
// "docs/planning/PHASE-191 - containers and devices.md".
package sysman
