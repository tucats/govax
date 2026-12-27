// Package rms implements the file system of govax: Record Management Services
// (RMS), which VMS programs call to use files, and the operations on disks,
// tapes, and files that the DCL commands perform.
//
// The package is large. This text explains the subject, then the main
// mechanisms, and ends with a map of the source files. Section 9 of
// docs/VAX-VMS-INTERNALS.md covers the same ground at more length.
//
// # RMS and ODS-2
//
// Two layers handle files on VMS:
//
//   - ODS-2 (Files-11 On-Disk Structure Level 2) is the format of a disk. It
//     defines volumes, directories, file headers, and blocks of 512 bytes. A
//     file at this level is a numbered sequence of virtual blocks. Its
//     identity is its file identification (FID), not its name.
//   - RMS is above ODS-2. A program does not see blocks. It sees records, and
//     the header of a file tells RMS how the bytes form records.
//
// RMS supports three file organizations. A sequential file holds records one
// after another. A relative file holds one record in each numbered cell. An
// indexed file finds a record by a key in its content (internal/isam).
//
// A name is a file specification, such as
//
//	DUA1:[SMITH.WORK]NOTES.TXT;3
//	device directory  name  type version
//
// Its parts may be logical names, which RMS translates, and missing parts are
// completed from defaults. Every change to a file by an editor creates a new
// version.
//
// # Control blocks
//
// A program describes its request in control blocks in its own memory, and it
// calls a service with the address of a block:
//
//	FAB (file access block)     the file: name, organization, sharing
//	RAB (record access block)   a stream of records from an open file
//	NAM (name block)            the results of name processing, optional
//	XAB (extended attributes)   dates, protection, keys, optional
//
//	SYS$OPEN(fab)  SYS$CONNECT(rab)  SYS$GET(rab) ...  SYS$CLOSE(fab)
//
// fab.go, rab.go, nam.go, and xab.go define the offsets of the fields.
//
// # The path from a program to a handler
//
// The rmsServices table in internal/corevms/rms.go maps each service to its
// handler here ([SysOpen], [SysGet], and so on). Every handler has the same
// form:
//
//	func SysGet(ctx *Context, argv []uint32) (uint32, error)
//
// The first result is the VMS condition value for R0. The handler has also
// stored it in the control block. The error result is different. It reports an
// address that the program may not use, or a call that has to wait.
//
// When a call has to wait, for a terminal or a record lock, for example, the
// process stops running, and the same call is repeated from the start later. A
// handler must therefore not change anything that is visible to the program
// before a point where it may wait.
//
// The [Context] holds what a handler needs: the memory of the process, its
// open files, its logical names, and the mounted volumes. This package cannot
// import internal/corevms, which imports it. The Context therefore also has
// function fields through which RMS reads a terminal, waits for a lock, or
// queries the privileges of the process.
//
// To add a service, write its handler, add it to rmsServices, decide what it
// does for a file on tape (rmstape.go), and test it.
//
// # Sessions
//
// The DCL commands and other Go code do not use control blocks. They call the
// methods of a [Session], for example [Session.Directory] and [Session.Copy].
// A Session holds the mounted volumes, the logical names, the default
// directory, and the identity of the user on whose behalf it works. The
// ContainerSession method in internal/dclcmd creates the Session of a command.
//
// # The place of a file
//
// A file that a DCL command names may be on a disk volume, on a labeled tape,
// or on the host. [Session.Locate] decides which (location.go), and it returns a
// [FileLocation]. The rules, in order:
//
//  1. With the qualifier /HOST, the name is a host path.
//  2. A name with "/" or "\" is a host path. So is one with a drive letter,
//     such as "C:NOTES.TXT", unless the letter is a logical name.
//  3. A name with a bracketed directory or a device name is on a volume. It is
//     on a tape if a labeled tape is mounted in that drive. If nothing is
//     mounted there, the command fails. It never falls back to the host.
//  4. Any other name is in the default directory if the default is on a
//     volume, and otherwise on the host.
//
// A name that is a logical name is translated before these rules apply. Locate
// also asks whether the user may use the host. [Session.Side] classifies a name
// without asking.
//
// The RMS services of a program never open a host file. They reach volumes,
// tapes, terminals, mailboxes, and the null device. A program that needs a host
// file calls HFSRTL (internal/hfsrtl).
//
// # Mounted volumes
//
// The [MountTable] is shared by the whole system (mount.go). It maps a device
// name to the volume on it. A volume is stored in a container, a host file that
// holds the blocks of the disk. The sibling module github.com/tucats/ods2 reads
// and writes the ODS-2 structures. This is the only package of govax that reads
// or writes a volume through ods2. A few others import only its types.
//
// Attaching and mounting are separate steps, as on a real drive:
//
//   - A container is attached to a drive as a disk pack is put in one
//     (attach.go). One file may be in only one drive, and a tape image is
//     refused in a disk drive. internal/dclcmd/containers.go decides who may
//     attach a container. The attachment holds a lock on the host file
//     (internal/hostlock), so that no other govax writes the container.
//   - The volume is then mounted. The mount has a kind, which is system, group,
//     shared, or private (mountkind.go), and the kind determines which
//     processes reach the volume (reach.go).
//
// A dismount while files are open marks the volume for dismount (marked.go).
// The dismount is completed when the last file is closed.
//
// The MountTable has no lock. One goroutine at a time runs the VMS system, and
// only that goroutine may use the table. A long command lets other processes run
// at its yield points (yield.go). After one, an open directory may be out of
// date, and a loop must open it again.
//
// # Sharing and record locks
//
// Two openers of one file are checked at two levels (sharing.go). RMS compares
// the operations that each one performs (FAB$B_FAC) with those that the other
// permits (FAB$B_SHR). A conflict is RMS$_FLK. Below RMS, ods2 checks reading
// and writing for every access to the file, including access by $QIO. All
// openers of a file share one copy of its header, so that each sees when another
// extends the file.
//
// DCL commands take part too. A command that writes a file, reads a whole file,
// or updates a library is one of the openers meanwhile (newfile.go, readhold.go,
// updatehold.go, and hold.go).
//
// When an opener lets others write, RMS also locks each record that it reads
// (recordlock.go). The locks are in the lock database of the system
// (internal/lck). Each is named by the record file address (RFA), the position
// of the record in the file.
//
// # Access checks
//
// Every use of a volume must be checked against the identity of the process:
//
//   - The volume is checked first (volaccess.go), for its owner and protection.
//   - The directories and the file are checked next (access.go for the RMS
//     services, utilaccess.go for the commands). The rules for protection
//     codes and access control lists are in internal/security.
//   - The result is never kept for a later call, because a protection may
//     change between two calls.
//
// Three tests scan the source for calls that bypass the checks:
//
//   - TestNoUncheckedAccess finds functions that use the unchecked operations of
//     ods2, such as OpenFID, Glob, and UpdateHeader.
//   - TestNoUncheckedVolumes finds functions that reach a volume without the
//     check of reach.go.
//   - TestNoUncheckedHostAccess, in internal/corevms, finds functions that open
//     host files without internal/hfs.
//
// Each test has a list of permitted functions with the reason for each. If a
// new function fails one of them, use the checked operation. Add the function to
// the list only if its caller has already made the check, and state that.
//
// # Volume attributes
//
// SET VOLUME changes the home block, which identifies the volume and holds its
// owner, protection, and defaults (setvolume.go). It writes every copy of the
// block through ods2. The security profile of the volume is also in the file
// SECURITY.SYS (volsecurity.go). A mount may override some attributes for that
// mount only, and SET VOLUME must not make such an override permanent.
//
// Some attributes affect later operations. The retention period gives files an
// expiration date (retention.go). Erase on delete makes ods2 write zeros over the
// blocks of a deleted file (erase.go). Disk quotas limit the blocks that an
// owner may use (quota.go). ods2 calls this package for each allocation.
//
// # Tapes
//
// A tape drive holds a reel, a tape image that internal/tapeimage reads and
// writes. The layers are:
//
//	tapeunit.go     the drive: its reel, position, and status
//	tapevolume.go   a labeled volume, and INITIALIZE
//	tapemount.go    MOUNT, for labeled and foreign tapes
//	tapeacp.go      files between their labels
//	tapestream.go   records in the blocks of a file
//	rmstape.go      the RMS services of a program
//
// A tape has one position, so only one of its files can be open at a time. A
// file may continue on another reel (tapeset.go). An operation that needs the
// next reel returns [*TapeVolumeNeeded] before it has any effect. Its caller asks
// the operator for the reel, calls [MountTable.TapeNextVolume], and repeats the
// operation.
//
// # Map of the source files
//
// Services for programs:
//
//   - Common parts: context.go, status.go, fab.go, rab.go, nam.go, xab.go,
//     trace.go (SET DEBUG RMS), and iocount.go (the I/O counts of a process).
//   - Names: name.go, logicals.go, parse.go, search.go, namopen.go, and
//     namfid.go.
//   - Files: open.go, create.go, connect.go, close.go, display.go, extend.go,
//     erase.go, rename.go, flush.go, wait.go, fop.go (options such as delete on
//     close), and ufo.go (open without records).
//   - Open files: ifi.go, and ppf.go, ppfaccess.go, and ppfstream.go for the
//     process-permanent files, such as SYS$OUTPUT.
//   - Records: get.go, put.go, stream.go, recordops.go, keyed.go, keyedput.go,
//     relative.go, and blockio.go.
//   - Indexed files: indexed.go, indexedrecords.go, and indexedxab.go.
//   - Sharing: sharing.go, recordlock.go, hold.go, newfile.go, readhold.go, and
//     updatehold.go.
//   - Devices: terminal.go, termrecord.go, eto.go (extended terminal options),
//     ftncc.go (FORTRAN carriage control), and recdevice.go (mailboxes and the
//     null device).
//
// The disk functions of $QIO, which VMS performs in its ancillary control
// process (ACP): acp.go, acpattr.go, acpcreate.go, acpdelete.go, acpfilespec.go,
// and acplogical.go.
//
// Volumes:
//
//   - Containers and mounts: attach.go, attach_unix.go, attach_other.go,
//     mount.go, mountkind.go, reach.go, marked.go, initialize.go, ramdisk.go,
//     and foreigndisk.go.
//   - Attributes: setvolume.go, volsecurity.go, retention.go, volclock.go (the
//     dates of files), and volumelock.go (the allocation lock).
//   - Access: access.go, utilaccess.go, volaccess.go, secobject.go, and
//     profile.go (the owner and protection of a new file).
//   - Quotas: quota.go and quotaentry.go.
//   - Verification: diskstructure.go and diskrepair.go
//     (ANALYZE/DISK_STRUCTURE, over internal/anldisk), and verify.go.
//   - The page file: pagefile.go.
//
// Operations for commands and other Go code:
//
//   - Common parts: session.go, location.go, speclist.go, selection.go (file
//     selection qualifiers), defaulttype.go, savedefault.go, yield.go,
//     autoextend.go, and the errors in condition.go, causelines.go, and
//     devicefull.go.
//   - Whole files: recordfile.go, records.go, hostfile.go, and appendbytes.go.
//   - Files for DCL itself: dclfile.go, dclkeyed.go, dcltape.go, and lexical.go
//     (F$PARSE and F$SEARCH).
//   - Commands: directory.go, copy.go, copyformat.go, delete.go, purge.go,
//     renamecmd.go, type.go, searchcmd.go, dump.go, createdir.go, fileattr.go,
//     recattr.go, and fileentry.go (SET FILE), convert.go, fdlcreate.go,
//     analyze.go, edit.go, and edtfile.go.
//   - Jobs: jobfiles.go (SUBMIT) and printfile.go (PRINT).
//   - Images: imagefile.go and shareable.go.
//   - BACKUP: save.go, saveset.go, restore.go, compare.go, image.go,
//     imagerestore.go, increstore.go, and physicaldisk.go.
//
// Tapes: the files listed above, and tapeattach.go, reelstep.go (a drive that
// loads the next reel by itself), tapecontrol.go, tapeset.go, tapesaveset.go
// (BACKUP), and, for the commands, tapefiles.go, tapecopy.go, tapedirectory.go,
// tapetype.go, and taperefuse.go.
//
// # Testing
//
// The unit tests create small volumes in temporary directories with
// [InitializeContainer]. The behavior of VMS is held in the output of probe
// programs that ran on VMS, in directories under testdata with a README each.
// The oracle tests that replay them are mostly outside this package:
//
//   - internal/console: TestIdx88Oracle for indexed files.
//   - internal/multitest: TestVol148Oracle for mounts among users,
//     TestGet190Oracle for terminals, TestMNT191Oracle for containers and
//     drives, TestVOL194Oracle for SET VOLUME, TestANS199Oracle and
//     TestRMS200Oracle for tapes, and TestBCK201Oracle and TestINC202Oracle for
//     BACKUP.
//
// Run the matching oracle after a change to one of these subjects.
//
// # Further reading
//
// The DIGITAL manuals are the OpenVMS Record Management Services Reference
// Manual, which defines every field and option, and the Guide to OpenVMS File
// Applications, which explains sharing, locking, and tuning.
//
// In docs, see RMS-MACROS.md for the macros of a MACRO program,
// DISK-DEVICES.md, USING-TAPES.md, and SECURITY.md. In docs/planning, the design
// of each area is in these documents:
//
//   - PHASE-22 - ODS2.md and PHASE-24 - RAB and FAB.md for the foundations
//   - PHASE-47 - RMS and processes.md for sharing
//   - PHASE-49 - record updates and locks.md
//   - PHASE-88 - keyed index files.md
//   - PHASE-93 - file protection.md
//   - PHASE-148 - volumes among users.md
//   - PHASE-191 - containers and devices.md
//   - PHASE-194 - SET VOLUME.md
//   - PHASE-197 - tapes plan and containers.md, and the documents of
//     Phases 198 to 203
package rms
