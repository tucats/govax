// Package containerlist reads containers.json, the list of the container files
// that an operator may attach to a drive by name.
//
// A container is a host file that holds a disk volume or a tape reel. To
// attach one, a user normally types its host path, which requires access to
// the host's files. The administrator of a multiuser system may want an
// operator to change disks and tapes without that access. The administrator
// lists the permitted containers in this file, and the operator then uses only
// the names in the list.
//
// # Effect of the list
//
// The file is in the root directory of the profile (~/.govax/PROFILE_root by
// default). Its presence changes what the VMS commands that attach a container
// accept, namely the SYSMAN command CONTAINER ATTACH and MOUNT/CONTAINER:
//
//   - Without the file, the commands accept a host path, and the user needs
//     host access.
//   - With the file, the commands accept only a name in the list. The user
//     needs the VMS privilege OPER, but no host access.
//
// The options --attach and --mount of the govax command line do not consult
// the list, because the person who types them already has the host account.
//
// This package only reads the list. The decision about who may attach what is
// in one place, internal/dclcmd/containers.go, and new code must ask there.
//
// # Format of the file
//
// The file is a JSON object that maps names to entries:
//
//	{
//	    "mydata.dsk": "disks/mydata.dsk",
//	    "reference":  {"path": "/srv/vms/ref.dsk", "write": false},
//	    "weekly":     {"path": "tapes/weekly.tap", "class": "tape"}
//	}
//
// An entry is either a path or an object with these fields:
//
//   - "path" is the host path. It is relative to the root unless it is
//     absolute or starts with "~/".
//   - "write", when false, makes the container write-locked every time it is
//     attached.
//   - "class" is "disk" or "tape", and limits the container to that kind of
//     drive (internal/containerkind).
//
// Names are compared without regard to case, because DCL converts an unquoted
// parameter to upper case.
//
// # Failure rule
//
// The list is a security control, so it fails closed. [Load] returns nil with
// no error only when there is no file. Every defect is an [*Error]: a file
// that cannot be read or is not a regular file, invalid JSON, an unknown
// field, an unknown class, one name listed twice in any case, or a file that
// another host account may write. The caller must then refuse every name. It
// must never treat a defective list as a missing one, which would restore the
// use of host paths. TestLoad_failsClosed holds the cases, and a new check
// belongs there too.
//
// The list is read again at each use, so a change by the administrator takes
// effect at once.
//
// The package imports only internal/hfs, for the rule about relative paths,
// and internal/containerkind. For the design, see Decision 6 in
// docs/planning/PHASE-191 - containers and devices.md. The administrator's
// view is in docs/SECURITY.md.
package containerlist
