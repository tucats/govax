# Phase 193: The `$MOUNT` and `$DISMOU` services

## Goal

A program mounts and dismounts volumes as VMS's programs do, by calling
`SYS$MOUNT` with an item list and `SYS$DISMOU` with a device and flags,
under the same rules, privileges, protections, and messages as DCL's
MOUNT and DISMOUNT. Phases 148, 191, and 192 gave the commands VMS's
behaviour: kinds of volume, labels, drives and containers, the
operator-assisted mount, the drive's protection, alarms. The services
are what Phase 191 left (its Decision 15 and follow-up list). Today a
program that calls either one doesn't even link: govax has neither.

1. **MOUNTSHR.EXE.** VMS doesn't put these two services in the system
   image. They live in MOUNTSHR.EXE, a privileged shareable image in
   SYS$SHARE (*VAX/VMS Internals and Data Structures*, 21.1.1, "system
   service procedures that are not part of the system image (for
   example, $MOUNT and $DISMOU)"). govax builds it as Phase 175 built
   SECURESHR, with VMS's transfer vector and GSMATCH, so that a program
   linked on VMS runs on govax and one linked on govax runs on VMS.
2. **One mount, two callers.** The work DCL's MOUNT and DISMOUNT do now
   becomes the services' own code. The commands become callers of the
   services, as VMS's MOUNT and DISMOUNT commands are. A volume is
   mounted one way, and every rule is checked in one place.
3. **`$MOUNT`'s item list.** Every item code of VMS 7.1's `$MNTDEF` is
   read. The ones govax can carry out are carried out. The others are
   checked for their privileges and then either ignored, if they only
   tune a cache, or refused with VMS's status.
4. **`$DISMOU`'s flags**, and a volume marked for dismount: open files
   keep it until the last one closes, as on VMS.
5. **The definitions.** `$MNTDEF`, `$DMTDEF`, and MOUNT's condition
   values for MACRO, FORTRAN, and PL/I, and starlet's `$MOUNT_S`,
   `$MOUNT_G`, `$DISMOU_S`, and `$DISMOU_G` macros.

A probe of VMS 7.1 on the author's simh VAX (`testdata/mnt193`) settles
what the manuals leave open: the statuses a program gets back, which
messages the service writes itself, and the order of the checks.

## Survey

### What govax does today

- **No services.** Neither `SYS$MOUNT` nor `SYS$DISMOU` is anywhere in
  govax: not in the P1 vector (`vmsdef/p1vector.go`), not in a
  shareable image, not in vmsdef's symbols. LINK can't resolve either.
  No `MNT$`, `MNT2$`, or `DMT$` symbol is in vmsdef. starlet.mar has no
  `$MOUNT_S` or `$DISMOU_S`. DEVIATIONS.md's Phase 94 entry lists
  "`$MOUNT`'s MOUNT" among the services govax doesn't have.
- **That is VMS's layout too.** The P1 vector has no entry for either
  service on VMS: the Internals book's table 1-1 has VMOUNT.EXE and
  DISMOUNT.EXE as images installed with privilege, linked with SYS.STB,
  and 21.1.1 places `$MOUNT` and `$DISMOU` in a privileged shareable
  image. VMS 7.1's INSTALL LIST (`testdata/legacy72/vax/global.lis`,
  line 157) shows `SYS$LIBRARY:MOUNTSHR.EXE` installed with five
  sections, ident `01000001`. A program reaches the services through
  MOUNTSHR's transfer vector, and VMS's LINK finds it through
  IMAGELIB.
- **The precedent is SECURESHR.** `SYS$CHECK_ACCESS`, `SYS$ADD_IDENT`,
  and SECURESHR's other services are already built that way, the ones
  govax lacks (`SYS$GETUAI`) signalling NOTIMPL
  (`internal/rtlimage`, `sec_vector.mar`, `sec_shims.mar`,
  `secureshr.opt` with VMS 7.1's GSMATCH; the Go routines in
  `internal/securertl`, registered by `machine`; LINK's description of
  the image in `vmsdef/images.go`'s `KnownImages`, taken from VMS's
  link maps, and its entries in `machine.ShimTable` through
  `securertl.Links()`, which is how govax's LINK resolves them;
  STARTUP.COM installs it). Each stub's XFC passes the key
  library<<16|offset (`corevms/rtlkey.go`). MOUNTSHR would be image 10
  in `RTLImages`. SECURESHR's offsets came from its global symbol table,
  which Phase 175 was allowed to read.
- **DCL's MOUNT** is Go, in `dclcmd`: `mount.go` (1,357 lines),
  `mountkind.go` (the kinds of volume, the device's allocation,
  joining a shared volume), `assist.go` (the operator-assisted mount),
  `volumealarm.go`, and `containers.go` (`/CONTAINER`, OPER, the
  container list). It runs on a `dclcmd.Context`: the process's
  logical names, the mount and device tables, its `corevms.Environment`
  (`RTL`), and the console's callbacks. The callbacks are the output
  (`Printf`), the label and log-name prompts (`AskParameter`), the
  long wait (`Wait`, DCL's `CommandWait`: other processes run, Ctrl/Y
  acted on), and `ForcedExit`. The privilege checks are command rules
  (`corevms/commandrules.go`: MOUNT/SYSTEM, MOUNT/GROUP,
  MOUNT/OVERRIDE, DISMOUNT/SYSTEM, DISMOUNT/GROUP).
- **What MOUNT does today**, in order (`mountCommand`): `/OVERRIDE=
  IDENTIFICATION` with `/SYSTEM`, `/GROUP`, or `/SHARE` is CONFQUAL;
  the kind of volume and its privilege (SYSNAM, GRPNAM); the device
  resolved (a controller alone gives its first free unit), IVDEVNAM and
  NOSUCHDEV; then from the drive: the label asked for if missing,
  joining a shared volume (`/SHARE`), DEVALLOC and DEVMOUNT, the
  drive's R or C access (Phase 191, Decision 17; NOPRIV), MEDOFL for an
  empty drive, INCVOLLABEL and VOLIDENT, `/OVERRIDE`'s and `/QUOTA`'s
  VOLPRO or ownership, the mount, its DISK$label name and logical name
  (system, group, or job table), the private volume's allocation, the
  quotas, the accounting count, the MOUNT alarm (Phase 192), and
  MOUNTED. A failure for want of the volume asks the operators
  (`/ASSIST`).
- **A single-user govax's MOUNT** with no kind qualifier makes a system
  volume and needs SYSNAM, as it always has. A multiuser one makes a
  private volume, as VMS does.
- **What DISMOUNT does today** (`DismountCommand`, Phase 148's A.9):
  one of the job's mounts goes, else a system or group volume's base
  mount with SYSNAM or GRPNAM, else CANNOTDMT and DEVNOTMOUNT, or
  DEVALLOC for another job's private volume without SHARE. `/ABORT`
  takes every mount. Open files refuse the dismount that would end
  the volume (CANNOTDMT, USERFILES, INSWPGFIL). The system volume is
  never dismounted. `/UNLOAD` and `/NOUNLOAD` change nothing.
- **No volume is ever marked for dismount.** `rms.MountTable` has no
  such state, and `$GETDVI` never sets DEV$M_DMT. A dismount either
  happens at once or is refused.
- **Item lists** are read by `corevms/itemlist.go` (`walkItemList`),
  as `$GETDVI`'s and `$GETJPI`'s are.
- **Long waits in a service** return `ErrWait` (`corevms/waits.go`):
  the XFC runs again when the wait's test says it's over, other
  processes run meanwhile, and ASTs are delivered. A service that
  waits keeps its own state across the retries. DCL's MOUNT waits in
  Go instead, through `CommandWait`.
- **MOUNT's condition values** are in `vmserrors/codes_mount.go`, VMS's
  facility 114 (`%X1072xxxx`) as VMS 7.1 showed them: DEVALLOC,
  DEVMOUNT, NOSUCHDEV, IVDEVNAM, INCVOLLABEL, MEDOFL, CONFQUAL, NOPRIV,
  NOSYSNAM, NOGRPNAM, OPRABORT, BATCHNOOPR, and the rest. That DCL's
  `%MOUNT-F-NOSYSNAM` is `%X10722814` and not SS$_NOSYSNAM suggests
  the service itself returns MOUNT's facility codes. The probe checks.
- **The definition modules.** FORTRAN's `INCLUDE '($xxxDEF)'` and
  PL/I's `%INCLUDE $xxxDEF` come from `vmsdef.DefinitionFamilies`, so a
  family added there reaches both. FORTRAN's `$SYSSRVNAM` lists the P1
  vector's services only, so it lacks SECURESHR's too.

### What VMS does (VSI's system services text, `$MOUNT` and `$DISMOU`; the DCL Dictionary's MOUNT and DISMOUNT)

- **`$MOUNT itmlst`**, an item_list_3 list, its return length field
  unused. A buffer shorter than the item needs is truncated. The list
  must have at least one MNT$_DEVNAM. BADPARAM covers a zero length
  with a nonzero item code, an unknown item code, and a missing device.
  ACCVIO covers an item list or buffer that can't be read.
- **The items**: DEVNAM (1 to 64 characters, a logical name
  translated, more than one for a volume set); VOLNAM (1 to 12
  characters for a disk, one per DEVNAM); LOGNAM (equated to the first
  device, in the process table unless GROUP or SYSTEM); FLAGS (a
  quadword: MNT$M_ in the first longword, MNT2$M_ in the second);
  COMMENT (78 characters, for the operator's request); OWNER and VPROT
  (VOLPRO or the volume's owner); ACCESSED, EXTENT, FILEID, QUOTA,
  WINDOW, and PROCESSOR (OPER; caches and ACPs); EXTENSION and LIMIT;
  VOLSET (binding); the tape items BLOCKSIZE, RECORDSIZ, and DENSITY;
  and the shadow-set items SHANAM and SHAMEM. VMS 7.1's list is what
  the definitions give; VSI's adds items VMS 7.1 lacks.
- **The flags that matter on govax's disks**: SYSTEM (SYSNAM), GROUP
  (GRPNAM), SHARE (joins a volume already mounted shared, every other
  option then ignored; a device the caller allocated is deallocated),
  NOWRITE, NOASSIST, MESSAGE ("messages will be sent to the caller's
  SYS$OUTPUT device"), NODISKQ (VOLPRO or owner), OVR_IDENT (no VOLNAM
  needed; not with CLUSTER, GROUP, SHARE, or SYSTEM), OVR_LOCK,
  NOUNLOAD, NOCACHE, NOREBUILD, WRITETHRU, CLUSTER (no effect outside
  a cluster), and FOREIGN and NOLABEL (a foreign volume, VOLPRO or
  owner). MNT2$M_DISKQ, OVR_SECURITY, and SUBSYSTEM (SECURITY
  privilege) are in the second longword. The tape and shadowing flags
  don't apply to a disk.
- **Access**: "To mount a volume on a device, you must have read or
  control access to that device." An operator-assisted mount needs
  TMPMBX or PRMMBX.
- **Ownership**: a subprocess's private mount makes the job's master
  process the device's owner, unless the subprocess allocated the
  device itself.
- **Names**: DISK$label is always made. A LOGNAM that differs from it
  makes two names. "If the logical name of a volume is in a
  process-private table, then the name is not deleted when the volume
  is dismounted."
- **Statuses** listed: NORMAL, ACCVIO, BADPARAM, NOGRPNAM, NOHOMEBLK,
  NOOPER, NOPRIV, NOSUCHDEV, NOSYSNAM, "and a condition value that is
  specific to the Mount utility" (`$MOUNDEF`).
- **`$DISMOU devnam, [flags]`**: ABORT (every mount; GRPNAM for a
  group volume, SYSNAM for a system one, else ownership or VOLPRO),
  CLUSTER, NOUNLOAD and UNLOAD, OVR_CHECKS ("without checking for open
  files, spooled devices, installed images, or installed swap and page
  files"), UNIT (one volume of a set), and FORCE and the MINICOPY
  flags (shadowing). A private volume needs its owner. One mount is
  taken away and the logical name deleted; at a count of zero the
  volume is **marked for dismounting** and dismounted once idle. "When a
  Files-11 volume has been marked for dismount, new channels can be
  assigned to the volume, but no new files can be opened." NORMAL
  means only that one of these steps was done; `$GETDVI`'s DEV$V_MNT
  and DEV$M_DMT tell which. Statuses: ACCVIO, DEVALLOC, DEVOFFLINE,
  DEVNOTMOUNT, IVDEVNAM, IVLOGNAM, NOGRPNAM, NOIOCHAN, NONLOCAL,
  NOSUCHDEV, NOSYSNAM, NOTFILEDEV.
- **DCL's DISMOUNT** "(which invokes the $DISMOU system service)"
  checks for installed page and swap files, installed images, spooled
  devices, and open files, and with any of them reports CANNOTDMT and
  a message for each. `/OVERRIDE=CHECKS` marks the volume anyway.
  `/ABORT` without GROUP or SYSTEM needs ownership or VOLPRO, plus
  SHARE for another process's private volume.
- **DCL's MOUNT** `/MESSAGE` (the default) "causes mount request
  messages to be sent to your current SYS$OUTPUT device", which is
  MNT$M_MESSAGE. "Normally, MOUNT allocates the device to the user who
  enters the command."

### What the manuals leave open (for the probe)

1. MOUNTSHR's transfer vector: `SYS$MOUNT`'s and `SYS$DISMOU`'s
   offsets, the GSMATCH, the image sections, and the other universal
   symbols, if there are any.
2. The values of `$MNTDEF`, `$DMTDEF`, and `$MOUNDEF` in VMS 7.1.
3. Whether `$MOUNT` writes MOUNTED, and the operator-request messages,
   itself (with and without MNT$M_MESSAGE), or whether VMS's MOUNT
   command writes them.
4. What `$MOUNT` returns for each refusal DCL's MOUNT showed:
   MOUNT's facility codes or SS$ codes.
5. The order of the checks for an item list with several problems
   (privilege before the device, the device before the label).
6. A missing VOLNAM without OVR_IDENT (DCL asks for it; a program
   can't be asked).
7. Which table a private or shared volume's names go in, the process's
   (the manual) or the job's (govax's choice since Phase 148,
   unconfirmed), and whether they outlive the dismount.
8. What happens to two DEVNAMs and two VOLNAMs of volumes that aren't
   bound into a set.
9. What VMS 7.1 says to a disk's tape items, to the shadowing items,
   and to OPER's cache items without OPER.
10. Whether `$DISMOU` without OVR_CHECKS refuses a volume with files
    open, and with which status, or marks it. What a marked volume's
    `$GETDVI` says, and what an open of a file on it returns.
11. An operator-assisted `$MOUNT` from an image: the process's state
    while it waits, what Ctrl/Y and EXIT do to the request, and
    `$FORCEX`.
12. Whether a program's `$MOUNT` raises the same MOUNT alarm as the
    command.

## Decisions (proposed, for the author's review)

1. **MOUNTSHR.EXE, an image in SYS$SHARE.** `internal/rtlimage` gets
   `mnt_vector.mar`, `mnt_shims.mar`, `mountshr.opt` (VMS 7.1's
   GSMATCH and IDENTIFICATION), and `buildmountshr.com`. `RTLImages`
   gains MOUNTSHR at its end. `vmsdef`'s `KnownImages`,
   `SharedImageSections` describe it from the probe's link map, and
   `mountrtl.Links()` joins `machine.ShimTable`, so a plain `LINK`
   resolves `SYS$MOUNT` as it resolves SECURESHR's services. STARTUP.COM installs it `/OPEN/HEADER_RESIDENT/SHARED/
   PROTECTED`. The P1 vector is left alone, as VMS's is. The Go
   routines are a new package, `internal/mountrtl`, registered by
   `machine` as `securertl` is.
2. **One engine.** The work in `dclcmd`'s `mount.go`, `mountkind.go`,
   `assist.go`, and `volumealarm.go` moves to `mountrtl`. There it runs
   on an `Environment` alone (its logical names, the System's mount and
   device tables), with its output given by the caller. `mountrtl` takes
   a request: the item list as a Go value (devices, labels, logical
   name, flags, comment, owner, protection). It returns a condition
   value and the messages written. `SYS$MOUNT` reads the item list into
   that request. DCL's MOUNT builds the same request from its
   parameters and qualifiers and calls `mountrtl` directly, as VMS's
   MOUNT command calls the service. `dclcmd` imports `mountrtl`, and
   `mountrtl` imports `corevms` and `rms`, so there is no import cycle
   and no hook. What stays DCL's is what happens before the service:
   the grammar, the "_Label:" and "_Log name:" prompts, a single-user
   session's default of `/SYSTEM` (the command sets MNT$M_SYSTEM; the
   service's default is private, as on VMS), and `/CONTAINER` (below).
3. **`/CONTAINER` stays a command's.** MOUNT/CONTAINER attaches the
   container to the drive (OPER, the container list or the host gate,
   as now), calls the engine to mount what's in the drive, and takes
   the container out again if that fails. No item code reaches a host
   file, so a program's `$MOUNT` can't reach the host. That keeps
   Phase 186's lock simple.
4. **The item list.** Every item code of VMS 7.1's `$MNTDEF` is known.
   - **Carried out**: DEVNAM, VOLNAM, LOGNAM, FLAGS (SYSTEM, GROUP,
     SHARE, NOWRITE, NOASSIST, MESSAGE, NODISKQ and MNT2$M_DISKQ,
     OVR_IDENT, NOUNLOAD), and COMMENT.
   - **Checked for their privilege, then without effect**: govax's
     disks have no caches or ACPs to tune. These are ACCESSED, EXTENT,
     FILEID, QUOTA, WINDOW, and PROCESSOR (OPER), EXTENSION and LIMIT,
     the flags NOCACHE, NOREBUILD, WRITETHRU, READCHECK, WRITECHECK,
     NOMNTVER, and OVR_LOCK, and CLUSTER (no cluster).
   - **Refused, with VMS 7.1's status for a disk (the probe)**: the
     tape items, the shadow-set items, VOLSET and a second DEVNAM (no
     volume sets in ods2), and FOREIGN and NOLABEL (Question 3).
   - **OWNER and VPROT** depend on Question 2.
   A buffer too short is truncated, as the manual says.
5. **The rules, in VMS's order.** The checks move from command rules
   to the engine's own rules in `privrules.go`, named for the service
   ("$MOUNT MNT$M_SYSTEM", "$DISMOU of a system volume"), so that
   SHOW's privilege tables and the gate name what VMS names. Both
   callers ask them alike. The statuses are what the probe shows the
   service returning. If they are MOUNT's facility codes, DCL's
   messages stay exactly as they are now.
6. **Messages.** What the probe shows the service writing (MOUNTED,
   WRITELOCK, QUOTAFNF, the operator-request lines under MESSAGE) is
   written by the engine to SYS$OUTPUT: the process's, through its RMS
   output stream, for a program, and the console's `Out` for DCL. What
   VMS's command writes stays in `dclcmd`.
7. **The operator-assisted mount as a service wait.** The engine's
   assisted mount becomes a value that is started, tested, and taken
   up again (`Begin`, `Ready`, `Next`) instead of a Go loop. DCL's
   MOUNT drives it with `CommandWait`, as it waits today. `SYS$MOUNT`
   keeps it on the `Environment` and returns `ErrWait` with its `Ready`
   as the wait's test. The process waits in the state the probe shows,
   other processes run, ASTs are delivered, and the XFC takes the
   assistance up again. Image rundown, `$FORCEX`, and process deletion
   cancel an outstanding request (OPRQSTCAN), as
   `withdrawMountRequests` does today for a deleted process.
   TMPMBX or PRMMBX is checked for an assisted mount.
8. **`$DISMOU`.** The flags are ABORT, NOUNLOAD and UNLOAD (accepted,
   changing nothing, as DCL's are), UNIT (no volume sets, so the
   same), OVR_CHECKS, and CLUSTER (no effect). FORCE and the MINICOPY
   flags get the probe's status. The rules are Phase 148's A.9, now the
   engine's. Statuses are SS$ codes, as the manual lists. DCL's
   DISMOUNT calls the engine, and keeps its CANNOTDMT, USERFILES, and
   INSWPGFIL messages, from the checks the probe shows to be the
   command's. It gains `/OVERRIDE=CHECKS`.
9. **Marked for dismount.** `rms.MountTable` gets a volume marked for
   dismount. Its last mount is gone and its logical names deleted, but
   files are still open on it. `$GETDVI` sets DEV$M_DMT. A new open on
   it is refused with the probe's status. A new channel may still be
   assigned. The close of its last file dismounts it and does what a
   dismount does then: the private device deallocated, the memory
   disk's release, the dismount alarm. Marking happens only where the
   probe shows VMS marking: `$DISMOU` with OVR_CHECKS, DISMOUNT
   /OVERRIDE=CHECKS, and perhaps a plain `$DISMOU`. The system volume
   is never marked.
10. **The definitions.** `$MNTDEF` (MNT$_, MNT$M_, MNT$V_, MNT2$),
    `$DMTDEF` (DMT$), and `$MOUNDEF` (MOUNT$_) are merged into vmsdef
    by `go run ./internal/vmsdef/gen` from the author's local
    definition files. The clean-room hook refuses a command that names
    them, so the author runs it. `DefinitionFamilies` gains the three
    modules, which gives FORTRAN and PL/I theirs. starlet.mar gains
    `$MOUNT_S`, `$MOUNT_G`, `$DISMOU_S`, and `$DISMOU_G`, written from
    the manual's argument lists. `$SYSSRVNAM` gains the services of
    the shareable images (MOUNTSHR's and SECURESHR's), a gap found in
    this survey.
11. **Alarms and accounting** move with the engine. A program's mount
    raises the MOUNT alarm and counts in "Mounted volumes", as the
    command's does, unless the probe shows otherwise.

## Questions for the author's review

1. **MOUNTSHR's facts.** The probe's `LINK/MAP/FULL` of a program that
   calls both services gives their offsets, MOUNTSHR's sections, and
   its GSMATCH, which is all LINK needs (as SECURESHR's came from a
   map). Is that enough, or may your local copy of VMS's MOUNTSHR.EXE
   be read for its structure (its global symbol table, not its code),
   as Phase 175 allowed for the RTLs? That would show any other
   universal symbols it has.
2. **MNT$_OWNER and MNT$_VPROT** (and DCL's `/OWNER_UIC` and
   `/PROTECTION`, which Phase 191's Decision 15 left out). Should they
   be carried out (the mount's owner and protection override the home
   block's for the mount, so RMS's volume checks use them), or checked
   for VOLPRO and then refused? I recommend carrying them out in both
   callers. It is small once the engine is one, and it completes MOUNT.
3. **Foreign mounts** (MNT$M_FOREIGN, `/FOREIGN`): a volume mounted for
   logical I/O only, which BACKUP's image save sets and disk utilities
   use. They are outside this phase as I see it. I'd refuse them with
   VMS's status for a feature not there and add a candidate phase. Do
   you want them here instead?
4. **The commands as images.** VMS's MOUNT and DISMOUNT run VMOUNT.EXE
   and DISMOUNT.EXE, which call the services. govax could do the same
   in PL/I or MACRO, as TYPE.EXE was done in Phase 154. I recommend
   keeping them as Go commands that call the engine: the behaviour is
   identical, and the prompts and `/CONTAINER` stay simple.
5. **Marked for dismount** (Decision 9) is RMS work, beyond the
   services themselves. Is it in this phase? I recommend it, because
   `$DISMOU`'s meaning depends on it.
6. **`$INIT_VOL`** (INITIALIZE's service) is related, and is in a
   shareable image of its own. Should it be in this phase or a candidate
   phase? I recommend a candidate phase.

## The probe (`testdata/mnt193`)

Run with `govax probe` on VMS 7.1 on the author's simh VAX. SYSTEM is
at OPA0:, enabled as an operator for DISKS and SECURITY. TESTER (UIC
[200,201], no privileges) runs as a batch job, as in `testdata/mnt191`
and `dev192`. The scratch volumes are on DUA2: and DUA3:, initialized
in SETUP. MN193.MAR, a foreign command, does one call per run:
`MN193 MOUNT device [label] [logname] /flags /items...` or
`MN193 DISMOU device flags`. It writes R0 in hex, then `$GETDVI`'s
DEVCHAR, MOUNTCNT, and OWNUIC for the device. Each case ends with the
volume dismounted, and everything changed is put back.

- **A. MOUNTSHR.** `LINK/MAP/FULL` of MN193 (the map kept), ANALYZE
  /IMAGE of SYS$SHARE:MOUNTSHR.EXE, and `INSTALL LIST/FULL` of it.
- **B. The definitions.** A MACRO listing of `$MNTDEF`, `$DMTDEF`, and
  `$MOUNDEF`'s symbol table (`/LIST/CROSS`), the values only.
- **C. Item lists.** No DEVNAM; a zero length; an unknown code; an
  unreadable list and buffer; a short VOLNAM; a missing VOLNAM, with
  and without OVR_IDENT; OVR_IDENT with SHARE; two DEVNAMs and
  VOLNAMs of unbound volumes; a tape item and a shadow item on a disk;
  FOREIGN.
- **D. Kinds and privileges** (SYSTEM, then TESTER): no flags, SHARE,
  GROUP, SYSTEM; NODISKQ, OWNER, and VPROT; ACCESSED, WINDOW, and
  PROCESSOR without OPER; a drive with `(W)` protection. The order of
  the refusals when an item list has several problems.
- **E. Messages.** A mount with and without MNT$M_MESSAGE, a
  write-locked volume, and QUOTAFNF: what SYS$OUTPUT shows.
- **F. Names.** LOGNAM, then SHOW LOGICAL/FULL of the label and the
  name in each table, after the mount and after the dismount, for a
  private, shared, group, and system volume, mounted by a subprocess
  (SPAWN) and by the master process.
- **G. Operator assistance.** An empty drive without NOASSIST: OPA0:'s
  request, SHOW SYSTEM's state of the waiting process, REPLY/ABORT,
  REPLY/TO "SUBSTITUTE DUA3"; Ctrl/Y and EXIT in the middle; TESTER's
  batch job (BATCHNOOPR?).
- **H. `$DISMOU`.** Each flag; a volume another job mounted shared, a
  system volume without SYSNAM, another job's private volume (with and
  without SHARE); NOSUCHDEV, IVDEVNAM, a terminal (NOTFILEDEV).
- **I. Open files.** A file held open by a detached process, then
  `$DISMOU` without and with OVR_CHECKS: the status, `$GETDVI`'s
  DEVCHAR (DMT), SHOW DEVICE, an open of another file on the volume,
  a new channel, then the hold released and SHOW DEVICE again.
- **J. Alarms.** SET AUDIT/ALARM/ENABLE=MOUNT, and a program's mount
  and dismount at OPA0:.

multitest's `TestMNT193Oracle` runs the probe at govax, as
`TestMNT191Oracle` does, and holds it to VMS's capture. Case A's map is
held to govax's LINK of the same program.

## Subtasks

1. **The plan**: this doc, the PLAN.md row, CLAUDE.md, and Phase 191's
   follow-up pointed here. (done 2026-12-18)
2. **The probe**: `testdata/mnt193`'s probe, scripts, program, and
   README; the author's run; the findings folded into the decisions.
3. **The definitions** (Decision 10): the generated symbols (the
   author's run of gen), `DefinitionFamilies`, starlet's macros,
   `$SYSSRVNAM`; tests in vmsdef, asm, fortran, and pli.
4. **MOUNTSHR.EXE** (Decision 1): the sources, the vector, the
   options, the build, `RTLImages`, LINK's description, IMAGELIB, and
   STARTUP.COM; a program calling `SYS$MOUNT` links and reaches the
   stub (NOTIMPL until subtask 6); `TestCommittedImage`.
5. **The engine** (Decision 2): `internal/mountrtl` with the code
   moved out of `dclcmd`, DCL's MOUNT and DISMOUNT its callers, and
   nothing changed in what they do. The full suite and
   `TestMNT191Oracle` stay green.
6. **`$MOUNT`** (Decisions 4 to 6, 11): the item list, each item's
   rule, the statuses, the messages, alarms, and accounting; tests in
   `mountrtl` and a MACRO program run in console tests.
7. **The assisted mount as a service wait** (Decision 7): `Begin`,
   `Ready`, and `Next`; ErrWait; rundown, `$FORCEX`, and deletion;
   multitest tests with an operator at another terminal.
8. **`$DISMOU`** (Decision 8): the flags, rules, and statuses;
   DISMOUNT `/OVERRIDE=CHECKS`; tests.
9. **Marked for dismount** (Decision 9): rms's state, DEV$M_DMT, opens
   refused, the last close's dismount; tests in rms and corevms.
10. **The oracle**: `TestMNT193Oracle`.
11. **The security review**: a program's `$MOUNT` and `$DISMOU` at a
    remote terminal under the host lock; no host file reached through
    the services; each privilege refused; an operator-request flood
    from a program looping on `$MOUNT`; a marked volume and another
    job's files. SECURITY.md updated.
12. **The documents**: USERS-GUIDE.md (MOUNT, DISMOUNT
    `/OVERRIDE=CHECKS`, a program's mounts), MACRO32-MANUAL.md (the
    macros), FORTRAN-MANUAL.md and PLI-MANUAL.md (the modules),
    VAX-VMS-INTERNALS.md (services in a privileged shareable image),
    HELP, DEVIATIONS.md (Phase 94's bullet), CLAUDE.md.
13. **The author's hands-on check**: a checklist.
14. **The close-out**: PLAN.md's summary and "Where things stand".

## Progress log

### 2026-12-18

- Planned at the author's request, after Phases 191 and 192 reshaped
  MOUNT and DISMOUNT. The survey read `dclcmd`'s mount code,
  `corevms`'s services, item lists, waits, mount requests, and
  privilege rules, `rtlimage` and `securertl` as the model for a
  services image, VSI's `$MOUNT` and `$DISMOU`, the DCL Dictionary's
  MOUNT and DISMOUNT, and the Internals book (table 1-1, 21.1.1), which
  places the two services in MOUNTSHR.EXE rather than the system image.
  VMS 7.1's INSTALL LIST in `testdata/legacy72` gives MOUNTSHR's five
  sections and ident. Waiting for the author's review of the decisions
  and questions before the probe is written.

## Where things stand

Planned; the decisions and questions are waiting for the author's
review.
