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

1. **MOUNTSHR.EXE and DISMNTSHR.EXE.** VMS doesn't put these two
   services in the system image. They live in privileged shareable
   images in SYS$SHARE (*VAX/VMS Internals and Data Structures*,
   21.1.1, "system service procedures that are not part of the system
   image (for example, $MOUNT and $DISMOU)"): `$MOUNT` in MOUNTSHR.EXE,
   `$DISMOU` in DISMNTSHR.EXE (VMS 7.1's images, A.1 below). govax
   builds both as Phase 175 built SECURESHR, with VMS's transfer vectors
   and GSMATCH, so that a program linked on VMS runs on govax and one
   linked on govax runs on VMS.
2. **The commands are images that call the services.** The work DCL's
   MOUNT and DISMOUNT do now in Go becomes the services' own code. The
   commands become VAX programs, SYS$SYSTEM:VMOUNT.EXE and
   SYS$SYSTEM:DISMOUNT.EXE as on VMS, written in PL/I, that read their
   qualifiers and call `SYS$MOUNT` and `SYS$DISMOU`. Every MOUNT and
   DISMOUNT typed then tests the services. A volume is mounted one way,
   and every rule is checked in one place.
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
messages the service writes itself, the order of the checks, and where
a program's `$MOUNT` and the MOUNT command differ.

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
  lines 157 and 198) shows `SYS$LIBRARY:MOUNTSHR.EXE` installed with
  five global sections and `DISMNTSHR.EXE` with eleven, ident
  `01000001` both. A program reaches each service through its image's
  transfer vector, and VMS's LINK finds the images through IMAGELIB
  (A.1 below; the probe's map checks it).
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
  library<<16|offset (`corevms/rtlkey.go`). MOUNTSHR and DISMNTSHR
  would be images 10 and 11 in `RTLImages`. SECURESHR's offsets came from its global symbol table,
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

### A.1 What VMS 7.1's images showed (2026-12-19)

With the author's leave (Question 1), the images were copied from the
VMS 7.1 system disk (`testdata/disks/rq0-ra92.dsk`, `[VMS$COMMON.SYSLIB]`
and `[VMS$COMMON.SYSEXE]`, linked 24-NOV-1996) to the session's scratch
directory, never the tree, with ods2's own `copy /binary`. They were
read with `govax analyze --image`: header, sections, global symbol
table, fixup section. Each vector slot's form was taken from its first
bytes only, as in Phase 175's A.6. No routine's code was read.

| Image | Ident, file ident | Sections | GST | Vector | Uses |
| --- | --- | --- | --- | --- | --- |
| MOUNTSHR | 1,1 LEQUAL, `X-1` | 10, every one protected; 5 shared (159 pages of code); a vector page at `^X200` | 2: `SYS$MOUNT`, an entry point at `^X0`, mask `^M<R2,R3,R4,R5,R6,R7>`; `SYS$VMOUNT`, a plain symbol at `^X8` | `^X0` a C slot (mask, `JMP`); `^X8` an inner-mode dispatch (mask, `CHMK`) | none |
| DISMNTSHR | 1,1 LEQUAL, `X-2` | 14, every one protected; vector pages at `^X200`, `^X1000`, `^X1200` | 1: `SYS$DISMOU`, an entry point at `^X0`, mask `^M<R2,...,R11>` | `^X0` an inner-mode dispatch | none |
| VMOUNT (the MOUNT command) | an executable, `X-2` | — | — | — | LIBRTL (13 references), MOUNTSHR (one) |
| DISMOUNT (the DISMOUNT command) | an executable, `X-4` | — | — | — | LIBRTL (7), DISMNTSHR (one) |
| INIT$SHR (INITIALIZE's) | 1,1 LEQUAL, `X-2` | 13 | 3: `SYS$INIT_VOL` at `^X0`, `$INIT_VOL_EXEC` at `^X8`, `$INIT_VOL_CLEANUP` at `^X10` | — | none |

What this settles or changes:

- **`$DISMOU` is not MOUNTSHR's.** It is DISMNTSHR.EXE's, its only
  universal symbol. So govax builds two images, and `RTLImages` gains
  two entries.
- **MOUNTSHR has a second entry, `SYS$VMOUNT`,** which no manual names.
  VMS's MOUNT command, VMOUNT.EXE, makes one reference to MOUNTSHR, and
  `SYS$VMOUNT` is presumably the entry it calls, the command's own way
  in. govax's VMOUNT.EXE calls the documented `SYS$MOUNT` instead
  (Decision 12), so govax's `SYS$VMOUNT` is a NOTIMPL entry at VMS's
  offset, its symbol in the GST as VMS's is (a plain symbol).
- **Both images are installed protected,** every section with
  ISD$V_PROTECT: VMS's inner-mode code runs in the shareable image
  itself. govax's run in Go behind an XFC, so its images need only the
  vector and the GSMATCH. They are still installed `/PROTECTED`, as
  SECURESHRP is, so that SHOW and INSTALL LIST show what VMS shows.
- **The GSMATCH is 1,1 LEQUAL for both.** A program linked on VMS 7.1
  against either image activates against govax's.
- **VMS's commands are images over the services,** as the DCL
  Dictionary says of DISMOUNT ("which invokes the $DISMOU system
  service"). That is the model for Decision 12.
- **`$INIT_VOL` is INIT$SHR's,** for the candidate phase (Question 6).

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

1. *(Settled by the images, A.1.)* The transfer vectors, the GSMATCH,
   the sections, and the universal symbols. The probe still keeps a
   map of a program linked against both, to see that a plain LINK finds
   them through IMAGELIB.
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
13. Where a program's `$MOUNT` and the MOUNT command differ, case by
    case, since govax's command will be a caller of `$MOUNT` (Decision
    12): the prompts, the messages, the defaults (MNT$M_MESSAGE), and
    `$STATUS`.
14. Which of DISMOUNT's refusals and messages (CANNOTDMT, USERFILES,
    INSWPGFIL, the installed-image and spooled-device checks) are
    `$DISMOU`'s, and which the DISMOUNT command's own.
15. What `$DISMOU` with no flags does to the drive (DMT$M_UNLOAD and
    DMT$M_NOUNLOAD both exist), and how each kind of mount counts in
    `$GETJPI`'s VOLUMES.

## Decisions (2026-12-19, after the author's review)

1. **Two images, MOUNTSHR.EXE and DISMNTSHR.EXE, in SYS$SHARE** (A.1).
   `internal/rtlimage` gets each one's vector, shims, options (VMS
   7.1's GSMATCH, `LEQUAL,1,1`, and its image name), and build
   procedure: `mnt_vector.mar`, `mnt_shims.mar`, `mountshr.opt`,
   `buildmountshr.com`, and the same four for DISMNTSHR. MOUNTSHR's
   vector is VMS's: `SYS$MOUNT` at `^X0`, an entry point, and
   `SYS$VMOUNT` at `^X8`, a plain symbol whose slot is a NOTIMPL entry.
   DISMNTSHR's is `SYS$DISMOU` at `^X0`. `RTLImages` gains both at its
   end. `vmsdef`'s `KnownImages` and `SharedImageSections` describe
   them, and `mountrtl.Links()` joins `machine.ShimTable`, so a plain
   `LINK` resolves both services as it resolves SECURESHR's.
   STARTUP.COM installs both `/OPEN/HEADER_RESIDENT/SHARED/PROTECTED`.
   The P1 vector is left alone, as VMS's is. The Go routines are a new
   package, `internal/mountrtl`, registered by `machine` as `securertl`
   is.
2. **One engine, in `mountrtl`.** The work in `dclcmd`'s `mount.go`,
   `mountkind.go`, `assist.go`, and `volumealarm.go` moves to
   `mountrtl`, where it runs on an `Environment` alone (its logical
   names, the System's mount and device tables). It takes a request,
   the item list as a Go value (devices, labels, logical name, flags,
   comment, owner, protection), and returns a condition value; what it
   writes goes to the process's SYS$OUTPUT. `SYS$MOUNT` and
   `SYS$DISMOU` are its only callers from VAX code. The mounts govax
   makes itself (the system volume at boot, `vax.default.volume.*`,
   `--attach`) call its Go entry, so that their tables and rules are
   the same. `mountrtl` imports `corevms` and `rms`, and no import cycle
   arises.
3. **`/CONTAINER` stays out of the item list.** No item code reaches a
   host file, so a program's `$MOUNT` can't reach the host, which keeps
   Phase 186's lock simple. MOUNT/CONTAINER puts the container in the
   drive first, through a govax routine, then calls `SYS$MOUNT` for the
   drive. The routine, `GOVAX$MOUNT_CONTAINER`, is MOUNTSHR's, at an
   offset of govax's own after VMS's slots (as LIB$GET_LOGICAL is
   LIBRTL's). It asks exactly what SYSMAN's CONTAINER ATTACH asks, in
   `dclcmd/containers.go`'s one place: OPER, then the container list or
   the host gate. The attachment is held for the caller's next
   `$MOUNT` of that drive, which makes it the mount's own (Phase 191's
   rule: the container goes out with the mount). If no mount takes it
   up, `GOVAX$DISMOUNT_CONTAINER` or the image's rundown takes it out
   again. VMOUNT.EXE finds the routine with LIB$FIND_IMAGE_SYMBOL, and
   only when `/CONTAINER` is given, so that the image links without it
   (Decision 12).
4. **The item list.** Every item code of VMS 7.1's `$MNTDEF` is known.
   - **Carried out**: DEVNAM, VOLNAM, LOGNAM, FLAGS (SYSTEM, GROUP,
     SHARE, NOWRITE, NOASSIST, MESSAGE, NODISKQ and MNT2$M_DISKQ,
     OVR_IDENT, NOUNLOAD), COMMENT, and OWNER and VPROT (Answer 2): the
     mount's owner and protection override the home block's for the
     mount, so RMS's volume checks use them. They need VOLPRO or the
     volume's ownership. DCL's MOUNT gains `/OWNER_UIC` and
     `/PROTECTION`.
   - **Checked for their privilege, then without effect**: govax's
     disks have no caches or ACPs to tune. These are ACCESSED, EXTENT,
     FILEID, QUOTA, WINDOW, and PROCESSOR (OPER), EXTENSION and LIMIT,
     the flags NOCACHE, NOREBUILD, WRITETHRU, READCHECK, WRITECHECK,
     NOMNTVER, and OVR_LOCK, and CLUSTER (no cluster).
   - **Refused, with VMS 7.1's status for a disk (the probe)**: the
     tape items, the shadow-set items, VOLSET and a second DEVNAM (no
     volume sets in ods2), and FOREIGN and NOLABEL (Answer 3: foreign
     mounts are a candidate phase).
   A buffer too short is truncated, as the manual says.
5. **The rules, in VMS's order.** The checks move from command rules
   to the engine's own rules in `privrules.go`, named for the service
   ("$MOUNT MNT$M_SYSTEM", "$DISMOU of a system volume"), so that
   SHOW's privilege tables and the gate name what VMS names. The
   statuses are what the probe shows the service returning. If they are
   MOUNT's facility codes, the command's messages stay exactly as they
   are now.
6. **Messages.** What the probe shows the service writing (MOUNTED,
   WRITELOCK, QUOTAFNF, the operator-request lines under MESSAGE) is
   written by the engine to the process's SYS$OUTPUT, through its RMS
   output stream. What the probe shows only the command writing,
   VMOUNT.EXE and DISMOUNT.EXE write themselves, and each exits with the
   service's status, so that DCL's message for a failure and `$STATUS`
   are VMS's.
7. **The operator-assisted mount as a service wait.** The engine's
   assisted mount becomes a value that is started, tested, and taken
   up again (`Begin`, `Ready`, `Next`) instead of a Go loop. `SYS$MOUNT`
   keeps it on the `Environment` and returns `ErrWait` with its `Ready`
   as the wait's test. The process waits in the state the probe shows,
   other processes run, ASTs are delivered, and the XFC takes the
   assistance up again. Ctrl/Y interrupts the image as any wait is
   interrupted. Image rundown, `$FORCEX`, and process deletion cancel
   an outstanding request (OPRQSTCAN), as `withdrawMountRequests` does
   today for a deleted process. TMPMBX or PRMMBX is checked for an
   assisted mount. With the commands images (Decision 12), this is the
   only path, and DCL's `CommandWait` for MOUNT goes.
8. **`$DISMOU`.** The flags are ABORT, NOUNLOAD and UNLOAD (accepted,
   changing nothing, as DCL's are), UNIT (no volume sets, so the
   same), OVR_CHECKS, and CLUSTER (no effect). FORCE and the MINICOPY
   flags get the probe's status. The rules are Phase 148's A.9, now the
   engine's. Statuses are SS$ codes, as the manual lists. The checks the
   probe shows to be the command's (CANNOTDMT, USERFILES, INSWPGFIL)
   are DISMOUNT.EXE's to write. How the image learns of them (the
   service's status and messages, or `$GETDVI`) is for the probe to
   show. DISMOUNT gains `/OVERRIDE=CHECKS`.
9. **Marked for dismount** (Answer 5: in this phase).
   `rms.MountTable` gets a volume marked for dismount. Its last mount is
   gone and its logical names deleted, but files are still open on it.
   `$GETDVI` sets DEV$M_DMT, and F$GETDVI's DMT is TRUE. A new open on
   it is refused with the probe's status, and a new channel may still
   be assigned. The close of its last file dismounts it and does what a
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
    the shareable images (MOUNTSHR's, DISMNTSHR's, and SECURESHR's), a
    gap found in this survey. The probe's `MN193 DEFS` writes the values
    VMS's MACRO gave it, to check the merge against.
11. **Alarms and accounting** move with the engine. A program's mount
    raises the MOUNT alarm and counts in `$GETJPI`'s VOLUMES, as the
    command's does, unless the probe shows otherwise.
12. **The commands are images** (Answer 4). MOUNT runs
    SYS$SYSTEM:VMOUNT.EXE and DISMOUNT runs SYS$SYSTEM:DISMOUNT.EXE, as
    on VMS: CONSOLE.DCL's verbs name them (`/image=`, as TYPE's does).
    - **PL/I**, as TYPE.EXE and WHAT.EXE are: a reader can follow the
      qualifiers to the item list, and the compiler gets more use. The
      two shareable images stay MACRO-32, the stubs every library image
      in `rtlimage` is made of.
    - **A new package, `internal/mountcmd`**, laid out as
      `internal/what`: `src/vmount.pli`, `src/dismount.pli`, a build
      procedure, the committed images, `go generate`, and a
      `TestCommittedImage`. The images are on the system volume and
      built into govax (`builtinimage`), so that MOUNT works before any
      volume is mounted.
    - **What they do**: read the parameters and qualifiers with
      CLI$PRESENT and CLI$GET_VALUE; ask "_Label:" and "_Log name:"
      with LIB$GET_INPUT where mnt191's B08 and B10 show VMS asking;
      build the item list; call the service; write what the probe shows
      the command writing; and exit with the service's status. A
      single-user govax's default of `/SYSTEM` comes from a govax
      `$GETSYI` item, `SYI$_MULTIUSER` (`govaxdefs.go`). On VMS that
      item is BADPARAM, which VMOUNT takes as a multiuser system, VMS's
      default of a private volume.
    - **Only what VMS 7.1 has**, as WHAT.EXE: built on VMS from the
      MACRO govax's compiler makes, VMOUNT.EXE and DISMOUNT.EXE run
      against VMS's own services. That is a cross-check of the images
      apart from govax's services, for a later probe round.
    - **Not installed with privileges**: every check is the service's,
      so nothing is gained by privileging the command.
    - **No Go fallback.** `dclcmd`'s MOUNT and DISMOUNT go once the
      images carry `TestMNT191Oracle`. A second parser of MOUNT's
      qualifiers in Go would drift from the image's. The subtask
      measures what running an image for each MOUNT costs the console
      suite.

## Answers (the author, 2026-12-19)

1. **MOUNTSHR's facts.** Inspect the local MOUNTSHR.EXE: symbolic
   values and structure may be derived by inspection, but none of VMS's
   code is used. Done (A.1), which found DISMNTSHR.EXE as well.
2. **MNT$_OWNER and MNT$_VPROT** are carried out, with DCL's
   `/OWNER_UIC` and `/PROTECTION` (Decision 4).
3. **Foreign mounts** are refused and left to a candidate phase.
4. **The commands as images**: yes, MOUNT and DISMOUNT become images,
   "to verify the functionality of the services" (Decision 12). The
   language is left to me: PL/I for the commands, MACRO-32 for the
   shareable images.
5. **Marked for dismount** is in this phase (Decision 9).
6. **`$INIT_VOL`** is a candidate phase.

## The probe (`testdata/mnt193`)

Run with `govax probe` on VMS 7.1 on the author's simh VAX, set up as
for `testdata/dev192` (no printer needed): SYSTEM at OPA0:, enabled as
an operator; TESTER (UIC [200,201], no privileges) as batch jobs; the
scratch volume SCR191 on DUA2:, DUA3: empty. MN193.MAR, a foreign
command, makes one service call a run, its arguments named:

    MN MOUNT DEV=DUA2: VOL=SCR191 LOG=WORK193 SYSTEM NOASSIST ...
    MN DISMOU DUA2: NOUNLOAD ...
    MN ASSIGN DUA2:
    MN DEFS

It writes R0 and the message `$GETMSG` gives for it. Each name is
looked up in tables built from `$MNTDEF` and `$DMTDEF` with `.IF DF`, so
a name VMS 7.1 doesn't define is reported, not assembled as zero.
MNT193D.COM writes F$GETDVI's items for a drive (MNT, DMT, MOUNTCNT,
OWNUIC, PID, ...) and F$GETJPI's VOLUMES.

- **S, A. The start and the images.** The version, the drives, the
  operator; `MN DEFS`; MN193's map searched for the two images and
  services; INSTALL LIST/FULL of both images; IMAGELIB's modules.
- **C. Item lists.** No list; an unreadable list; no DEVNAM; a zero
  length; an unknown code; an unreadable buffer; VOLNAM truncated, too
  long, missing, with and without OVR_IDENT; OVR_IDENT with SHARE and
  SYSTEM; two DEVNAMs and VOLNAMs; tape, shadow-set, and VOLSET items;
  FOREIGN and NOLABEL; FLAGS four bytes long; DEVNAM a logical name, a
  terminal, the null device, a drive the VAX hasn't, and a bad name.
- **D. Kinds and privileges.** SYSTEM: no flags, SHARE, GROUP, SYSTEM,
  NOWRITE, NODISKQ, OWNER and VPROT, each beside the MOUNT command's
  equivalent, with MNT193D and SHOW DEVICE/FULL. TESTER: each kind,
  the OPER items, OWNER and VPROT, and refusals with two problems at
  once (privilege and device, privilege and label), under the drive's
  default protection and under W:RWPL.
- **E. Messages.** A mount and a refused mount with and without
  MNT$M_MESSAGE; NOWRITE; MNT2$M_DISKQ on a volume without a quota
  file.
- **F. Names.** LOGNAM for a private, shared, group, and system
  volume: SHOW LOGICAL/FULL after the mount and after the dismount. A
  mount from a subprocess (SPAWN), and from one that allocated the
  drive itself.
- **G. Operator assistance.** At OPA0: Ctrl/Y and REPLY/STATUS, then
  EXIT. From a batch job: SHOW SYSTEM's state of the waiting process,
  REPLY/ABORT, REPLY/TO "SUBSTITUTE DUA2", with and without
  MNT$M_MESSAGE, the job stopped while it waits, and no operator.
  TESTER without TMPMBX.
- **H. `$DISMOU`.** Each flag; the drive's errors (DUA9, a bad name, a
  terminal, the null device, an empty drive, an unreadable name);
  TESTER's dismount of SYSTEM's system, group, private, and shared
  volumes, with and without ABORT; a volume shared by two jobs, the
  mount count at each step, and a job ending with its mount.
- **I. Open files.** A file held open by a batch job: `$DISMOU`
  without and with OVR_CHECKS, F$GETDVI's DMT, SHOW DEVICE, an open on
  the volume, a new channel, the job stopped, SHOW DEVICE again. The
  same with DISMOUNT and DISMOUNT/OVERRIDE=CHECKS; an installed image
  on the volume.
- **J. Alarms.** SET AUDIT/ALARM/ENABLE=MOUNT: a program's mount and
  dismount, and the commands', as OPA0 shows them.
- **Z. The unload.** `$DISMOU` with no flags, then MOUNT: what the
  drive is left as (last, since it may need the operator).

multitest's `TestMNT193Oracle` runs the probe at govax, as
`TestMNT191Oracle` does, and holds it to VMS's capture.

## Subtasks

1. **The plan**: this doc, the PLAN.md row, CLAUDE.md, and Phase 191's
   follow-up pointed here. (done 2026-12-18)
2. **The probe**: `testdata/mnt193`'s probe, script, program,
   procedures, and README; the author's run; the findings folded into
   the decisions.
3. **The definitions** (Decision 10): the generated symbols (the
   author's run of gen), `DefinitionFamilies`, starlet's macros,
   `$SYSSRVNAM`; tests in vmsdef, asm, fortran, and pli; MN193.MAR
   assembles on govax and its DEFS match VMS's.
4. **MOUNTSHR.EXE and DISMNTSHR.EXE** (Decision 1): the sources, the
   vectors, the options, the builds, `RTLImages`, LINK's descriptions,
   and STARTUP.COM; a program calling `SYS$MOUNT` and `SYS$DISMOU`
   links and reaches the stubs (NOTIMPL until subtasks 6 and 8);
   `TestCommittedImage`.
5. **The engine** (Decision 2): `internal/mountrtl` with the code
   moved out of `dclcmd`, `dclcmd`'s MOUNT and DISMOUNT its callers for
   now, and nothing changed in what they do. The full suite and
   `TestMNT191Oracle` stay green.
6. **`$MOUNT`** (Decisions 4 to 6, 11): the item list, each item's
   rule, OWNER and VPROT, the statuses, the messages, alarms, and
   accounting; tests in `mountrtl` and a MACRO program run in console
   tests.
7. **The assisted mount as a service wait** (Decision 7): `Begin`,
   `Ready`, and `Next`; ErrWait; Ctrl/Y, rundown, `$FORCEX`, and
   deletion; multitest tests with an operator at another terminal.
8. **`$DISMOU`** (Decision 8): the flags, rules, and statuses; the
   command's checks; tests.
9. **Marked for dismount** (Decision 9): rms's state, DEV$M_DMT, opens
   refused, the last close's dismount; tests in rms and corevms.
10. **VMOUNT.EXE and DISMOUNT.EXE** (Decisions 3 and 12):
    `internal/mountcmd`, the PL/I sources, the builds, the system
    volume and `builtinimage`, CONSOLE.DCL's `/image=`, `/OWNER_UIC`,
    `/PROTECTION`, and `/OVERRIDE=CHECKS`, `GOVAX$MOUNT_CONTAINER`,
    `SYI$_MULTIUSER`; `dclcmd`'s MOUNT and DISMOUNT removed; the full
    suite, `TestMNT191Oracle`, and `TestDEV192Oracle` green with the
    images; the suite's time measured.
11. **The oracle**: `TestMNT193Oracle`.
12. **The security review**: a program's `$MOUNT` and `$DISMOU` at a
    remote terminal under the host lock; no host file reached through
    the services, and `GOVAX$MOUNT_CONTAINER` refused as CONTAINER
    ATTACH is; each privilege refused; an operator-request flood from a
    program looping on `$MOUNT`; a marked volume and another job's
    files. SECURITY.md updated.
13. **The documents**: USERS-GUIDE.md (MOUNT and DISMOUNT as images,
    `/OWNER_UIC`, `/PROTECTION`, `/OVERRIDE=CHECKS`, a program's
    mounts), MACRO32-MANUAL.md (the macros), FORTRAN-MANUAL.md and
    PLI-MANUAL.md (the modules), VAX-VMS-INTERNALS.md (services in
    privileged shareable images, commands as images over them), HELP,
    DEVIATIONS.md (Phase 94's bullet), CLAUDE.md.
14. **The author's hands-on check**: a checklist.
15. **The close-out**: PLAN.md's summary and "Where things stand";
    candidate phases for foreign mounts and `$INIT_VOL`.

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

### 2026-12-19

- The author's review (Answers): the local MOUNTSHR.EXE may be read
  for its structure and values; OWNER and VPROT carried out; foreign
  mounts and `$INIT_VOL` left to candidate phases; marked for dismount
  in this phase; and MOUNT and DISMOUNT made images that call the
  services, so that every MOUNT typed tests them. The language is left
  to me: PL/I for the commands, MACRO-32 for the shareable images.
- A.1: the images read. `$DISMOU` is DISMNTSHR.EXE's, not MOUNTSHR's,
  and MOUNTSHR has a second, undocumented entry, `SYS$VMOUNT`, which
  VMS's MOUNT command presumably calls. Both images are 1,1 LEQUAL and
  installed protected. Decisions 1, 2, 3, 7, 8, and 12 revised to
  match; Decision 12 is new.
- Subtask 2 begun: the probe written (`testdata/mnt193`), for the
  author to run with mnt191's connection: MN193.MAR, one service call a
  run, its item list from named tokens looked up in tables built from
  `$MNTDEF` and `$DMTDEF` with `.IF DF` (a name VMS 7.1 lacks is
  reported, not assembled as zero); MNT193J.COM, the batch jobs and a
  subprocess; MNT193D.COM, a drive's F$GETDVI items; MNT193H.COM, a
  job holding a file open; 57 cases, S00 to Z01. `govax probe --check`
  and `govax script --check` (both targets) pass. MN193's token
  parsing was tried at govax with stand-in definitions and a stub
  `SYS$MOUNT` that printed the item list (scratch only): items, flags,
  TRUNC, ITEM, ZERO, BADBUF, NOLIST, BADLIST, an undefined name, and
  a bad token each came out as meant. It can't run at govax for real
  until subtasks 3 and 4.

## Where things stand

The decisions are revised after the author's review. The probe is
written and waits for the author's run on the simh VAX.
