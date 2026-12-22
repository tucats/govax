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
2. **One engine, in `dclcmd`, reached through the System** (revised
   2026-12-19, at subtask 5). The work in `dclcmd`'s `mount.go`,
   `mountkind.go`, `assist.go`, and `volumealarm.go` stays in `dclcmd`,
   where the device checks, the containers' one place
   (`containers.go`), the alarms, and the RAM disk it uses already are,
   but becomes an engine whose request is the item list as a Go value
   (devices, labels, logical name, the flags, comment, owner,
   protection) rather than MOUNT's qualifiers, run on a `Context` made
   from the calling process's `Environment` (its logical names, the
   System's mount and device tables, its SYS$OUTPUT). It returns a
   condition value and writes only what the service writes
   (Decision 6). `corevms.System` carries it as an interface,
   `VolumeServices`, which the console sets through the machine's
   `Hooks`, as the machine's other hooks are set, so that `mountrtl` (and through it
   `machine`) never imports `dclcmd` and its compilers. `SYS$MOUNT` and
   `SYS$DISMOU` are its only callers from VAX code; the mounts govax
   makes itself (the system volume at boot, `vax.default.volume.*`,
   `--attach`) call it directly, so that their tables and rules are the
   same. Moving the engine into `mountrtl`, as first planned, would have
   pulled most of `dclcmd`'s helpers with it.
3. **`/CONTAINER` stays out of the item list.** No item code reaches a
   host file, so a program's `$MOUNT` can't reach the host, which keeps
   Phase 186's lock simple. MOUNT/CONTAINER puts the container in the
   drive first, through a govax routine, then calls `SYS$MOUNT` for the
   drive. The routine, `GOVAX$MOUNT_CONTAINER`, is MOUNTSHR's, at an
   offset of govax's own after VMS's slots (as LIB$GET_LOGICAL is
   LIBRTL's). It asks exactly what SYSMAN's CONTAINER ATTACH asks, in
   `dclcmd/containers.go`'s one place: OPER, then the container list or
   the host gate. *(Revised in subtask 10, 2026-12-19: no attachment
   is held between two calls.)* The routine takes `$MOUNT`'s item list
   and the container's name, `GOVAX$MOUNT_CONTAINER(itmlst, container)`,
   and does the whole mount: the engine attaches the container for the
   mount, which makes it the mount's own (Phase 191's rule: the
   container goes out with the mount), and a refused mount leaves the
   drive empty. That needs no `GOVAX$DISMOUNT_CONTAINER` and no
   attachment for a rundown to clear. The item list is checked as
   `$MOUNT` checks it, except that no label is needed. VMOUNT.EXE finds
   the routine with LIB$FIND_IMAGE_SYMBOL, and only when `/CONTAINER` is
   given, so that the image links without it (Decision 12).
4. **The item list.** Every item code of VMS 7.1's `$MNTDEF` is known.
   - **Carried out**: DEVNAM, VOLNAM, LOGNAM, FLAGS (SYSTEM, GROUP,
     SHARE, NOWRITE, NOASSIST, MESSAGE, NODISKQ and MNT2$M_DISKQ,
     OVR_IDENT, NOUNLOAD), COMMENT, and OWNER and VPROT (Answer 2): the
     mount's owner and protection override the home block's for the
     mount, so RMS's volume checks use them. They need VOLPRO or the
     volume's ownership by the manual; VMS 7.1 let TESTER give them
     with neither (D09), and V01 showed why: a private mount asks no
     privilege for them (revised 2026-12-19; a shared, group, or system
     volume's still need it, unconfirmed). DCL's
     MOUNT gains `/OWNER_UIC` and `/PROTECTION`.
   - **Checked for their privilege, then without effect**: govax's
     disks have no caches or ACPs to tune. These are EXTENT, FILEID,
     QUOTA, and WINDOW (OPER, refused NOPRIV), PROCESSOR (OPER, refused
     NOOPER, earlier), ACCESSED (no check in 7.1), EXTENSION and LIMIT,
     the flags NOCACHE, NOREBUILD, WRITETHRU, READCHECK, WRITECHECK,
     NOMNTVER, and OVR_LOCK, and CLUSTER (no cluster).
   - **Refused, with VMS 7.1's status for a disk (the probe)**: the
     tape items (BLOCKSIZE and RECORDSIZ ILLOPT, DENSITY ILLQUAL), the
     shadow-set items (SHAMEM alone BADPARAM, with SHANAM DEVCOUNT),
     VOLSET (DUPVOLNAM) and a second DEVNAM (NOTVOLSET or DEVCOUNT: no
     volume sets in ods2), NOLABEL (ILLOPT), and FOREIGN. VMS mounts a
     disk foreign; govax refuses it (Answer 3: foreign mounts are a
     candidate phase) with ILLOPT, a deviation in DEVIATIONS.md.
     *(Resolved in Phase 202: a disk mounts foreign.)*
   - The codes `$MNTDEF` doesn't name get what mnt193b's N01 shows.
   A buffer too short is truncated, as the manual says. A FLAGS item of
   four bytes is taken.
5. **The rules, in VMS's order.** The checks move from command rules
   to the engine's own rules in `privrules.go`, named for the service
   ("$MOUNT MNT$M_SYSTEM", "$DISMOU of a system volume"), so that
   SHOW's privilege tables and the gate name what VMS names. The order
   is the probe's: the item list, the kind's privilege, PROCESSOR's
   OPER, the device and its protection, the OPER items, the medium,
   the label. The statuses are MOUNT's facility codes, a system
   condition recast with MOUNT's facility and a fatal severity, as the
   table in "What the probe showed" lists, so the command's messages
   stay as they are now.
6. **Messages** (revised after the probe). The service writes every
   message, the command none. Under MNT$M_MESSAGE, `$MOUNT` writes
   MOUNTED, WRITELOCK, QUOTAFNF and its NOSUCHFILE, a failure's message
   (and VOLIDENT after INCVOLLABEL), OPRQST, OPREPLY, and OPRQSTCAN, to
   the process's SYS$OUTPUT through its RMS output stream, and sets the
   inhibit bit of a failure's status. Without it, nothing. `$DISMOU`
   writes its DISM messages always (Decision 8). VMOUNT.EXE sets
   MESSAGE and exits with the service's status; DISMOUNT.EXE exits with
   `$DISMOU`'s. DCL then writes nothing more (the inhibit bit), and
   `$STATUS` is VMS's.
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
8. **`$DISMOU`** (revised after the probe). The flags are ABORT,
   NOUNLOAD and UNLOAD (accepted, changing nothing, as DCL's are), UNIT
   (no volume sets, so the same), OVR_CHECKS, and CLUSTER (no effect).
   VMS 7.1 has no FORCE or MINICOPY flags, and a bit it doesn't define
   is ignored (unconfirmed). The rules are Phase 148's A.9, now the
   engine's, with the probe's statuses: SS$ codes (NOSYSNAM for another's
   system volume and another group's group volume, DEVALLOC for
   another's private one, NOVOLPRO for ABORT of another's shared one).
   The checks are the service's, and it writes their messages itself:
   CANNOTDMT and USERFILES (`%X10739030`, the volume left mounted),
   INSTIMAGE (`%X10739028`), INSWPGFIL, and CANNOTDMT then DEVNOTMOUNT
   for a shared volume the caller hasn't mounted; with OVR_CHECKS,
   USERFILES as information and MARKEDDMT (`%X1073A003`). The returned
   status is the last message's, inhibited. The DISMOUNT facility (115)
   and its codes come from mnt193b's M01. DISMOUNT gains
   `/OVERRIDE=CHECKS`. USERFILES counts the open files less the
   installed images, as VMS's does, but never below zero: VMS's 65535
   is an underflow, not a rule (a deviation by choice).
9. **Marked for dismount** (Answer 5: in this phase).
   `rms.MountTable` gets a volume marked for dismount. Its last mount is
   gone and its logical names deleted, but files are still open on it.
   `$GETDVI` sets DEV$M_DMT, and F$GETDVI's DMT is TRUE, MNT TRUE,
   and MOUNTCNT 0; SHOW DEVICE shows "Mounted dismount". A new open on
   it is refused with RMS$_DNR, while a new channel may still be
   assigned and a directory search still lists its files. The close of
   its last file dismounts it and does what a dismount does then: the
   private device deallocated, the memory disk's release, the dismount
   alarm. Marking happens only with OVR_CHECKS (`$DISMOU`, DISMOUNT
   /OVERRIDE=CHECKS); a plain `$DISMOU` refuses. What a `$MOUNT` or a
   second `$DISMOU` of a marked volume does, and when its names go, is
   mnt193b's K01 and K02. The system volume is never marked.
10. **The definitions** (revised after the probe). `$MNTDEF` (MNT$_,
    MNT$M_, MNT$V_, MNT2$) and `$DMTDEF` (DMT$) come from
    `testdata/mnt193/defined.txt`, the values VMS 7.1's MACRO gave MN193
    (B01), as `$TRMDEF`'s came from Phase 190's probe: vmsdef's
    `ProbedDefinitions` holds them, and `mkdefs` makes the two macros
    from the list. Each `V_` is its `M_`'s bit. No licensed file is
    needed, so no run of vmsdef's gen. `DefinitionFamilies` gains the
    modules, which gives FORTRAN and PL/I theirs, and LINK's table has
    the names. MOUNT's (114) and DISMOUNT's (115) condition values and
    texts come from the probes (mnt193's statuses, mnt193b's M01 and
    M02), merged into `Messages` when mnt193b has run; their symbols are
    `MOUNT$_name` and `DISM$_name`, each name its message's (unconfirmed
    for DISM: no probe shows a symbol's name but by its message's).
    starlet.mar gains `$MOUNT_S`, `$MOUNT_G`, `$DISMOU_S`, and
    `$DISMOU_G`, written from the manual's argument lists.
    `vmsdef.ImageServices` lists the services VMS puts in shareable
    images (SECURESHR's, `$MOUNT`, `$DISMOU`), which FORTRAN's
    `$SYSSRVNAM` and PL/I's service modules declare with the vector's,
    a gap found in this survey. MN193 assembled at govax gives B01's
    values.
11. **Alarms and accounting** move with the engine. A program's mount
    raises the MOUNT alarm and counts in `$GETJPI`'s VOLUMES, as the
    command's does (the probe, J01 and D). VOLUMES counts mounts and is
    never decremented by a dismount.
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
      `TestCommittedImage`. The images are on the system volume.
      *(Revised in subtask 10: not built into govax. Where the image
      isn't found, the command's Go handler runs, as TYPE's does.)*
    - **What they do**: read the parameters and qualifiers with
      CLI$PRESENT and CLI$GET_VALUE; ask "_Label:" and "_Log name:"
      with LIB$GET_INPUT where mnt191's B08 and B10 show VMS asking;
      build the item list, with MNT$M_MESSAGE; call the service; and
      exit with its status. The service writes every message
      (Decision 6). A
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
    - **The Go handler as the fallback** *(revised in subtask 10,
      2026-12-19; the plan was no Go fallback)*. Process 1 of a
      multiuser system, the job controller, runs no image
      (`ProcessOneOnly`'s CALL, GOVAX_NOTMULTI), and it runs
      SYSHUTDWN.COM, whose seeded example is `$ dismount dua1:`. So
      `dclcmd`'s MOUNT and DISMOUNT stay, bound to the verbs, and run
      where the image can't: there, and where SYS$SYSTEM has no image
      (Phase 154's D.1, as TYPE). Everyone else's MOUNT and DISMOUNT is
      the image. The two paths share the engine, so only the reading
      of the qualifiers is doubled; the handler reads `/OWNER_UIC`,
      `/PROTECTION`, and `/OVERRIDE=CHECKS` too.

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

## What the probe showed (2026-12-19)

The author ran `testdata/mnt193` on VMS 7.1 at the simh VAX on
2026-12-19, every case passing (`vax/mnt193.capture`). G08 wasn't
valid (its job ran a copy of MN193 TESTER couldn't activate) and is run
again in `testdata/mnt193b`, the second probe (below).

**The definitions (B01).** MN193's tables give VMS 7.1's values, the
check for subtask 3's merge:

- MNT$_ items: DEVNAM 1, VOLNAM 2, LOGNAM 3, FLAGS 4, ACCESSED 5,
  PROCESSOR 6, VOLSET 7, BLOCKSIZE 8, DENSITY 9, EXTENT `^XA`, FILEID
  `^XB`, LIMIT `^XC`, OWNER `^XD`, VPROT `^XE`, QUOTA `^XF`, RECORDSIZ
  `^X10`, WINDOW `^X11`, EXTENSION `^X12`, COMMENT `^X14`, SHANAM
  `^X19`, SHAMEM `^X1A`, SHAMEM_MGCOPY `^X1B`, SHAMEM_COPY `^X1C`, UCS
  `^X29`. The codes between them that MN193 doesn't name are mnt193b's
  N01.
- MNT$M_ flags: FOREIGN 1, GROUP 2, NOASSIST 4, NODISKQ 8, NOHDR3
  `^X10`, NOLABEL `^X20`, NOWRITE `^X40`, OVR_ACCESS `^X80`, OVR_EXP
  `^X100`, OVR_IDENT `^X200`, OVR_SETID `^X400`, READCHECK `^X800`,
  SHARE `^X1000`, MESSAGE `^X2000`, SYSTEM `^X4000`, WRITECHECK
  `^X8000`, WRITETHRU `^X10000`, NOCACHE `^X20000`, OVR_LOCK
  `^X40000`, NOMNTVER `^X80000`, NOUNLOAD `^X100000`, TAPE_DATA_WRITE
  `^X200000`, NOCOPY `^X400000`, NOAUTO `^X800000`, INIT_CONT
  `^X2000000`, OVR_VOLO `^X4000000`, CLUSTER `^X10000000`, NOREBUILD
  `^X20000000`, OVR_SHAMEM `^X40000000`, MULTI_VOL `^X80000000`. VMS
  7.1 has no EXTENT, INCLUDE, MINICOPY_OPTIONAL, QUOTA,
  REQUIRE_MEMBERS, or VERIFY_LABEL flag.
- MNT2$M_: DISKQ 1, COMPACTION 2, OVR_NOFE `^X10`, CDROM `^X40`, XAR
  `^X80`, SUBSYSTEM `^X200`, NOCOMPACTION `^X400`, OVR_SECURITY `^X800`.
- DMT$M_: NOUNLOAD 1, UNIT 2, ABORT 4, CLUSTER 8, UNLOAD `^X10`,
  OVR_CHECKS `^X20`. VMS 7.1 has no FORCE or MINICOPY flags.

**`$MOUNT`'s statuses** are the MOUNT facility's (114, `^X72`), never
SS$ codes, except SS$_NORMAL for success. A system condition is
recast as MOUNT's, its severity fatal, its text the system's: NOSUCHDEV
is `%X0072090C`, "%MOUNT-F-NOSUCHDEV, no such device available".
What each case returned:

| Status | Code | When |
| ------ | ---- | ---- |
| ACCVIO | `0072000C` | no list, an unreadable list, an unreadable buffer |
| BADPARAM | `00720014` | no DEVNAM; a length of zero; an unknown code or 0; no VOLNAM without OVR_IDENT; SHAMEM alone |
| INCVOLLABEL | `0072010C` | VOLNAM truncated, 15 characters, lower case, or wrong |
| CONFQUAL | `0072802C` | OVR_IDENT with SHARE, SYSTEM, or GROUP |
| NOTVOLSET | `0072099C` | two DEVNAMs, two VOLNAMs |
| DEVCOUNT | `0072818C` | two DEVNAMs, one VOLNAM; SHANAM with SHAMEM |
| ILLOPT | `00728034` | BLOCKSIZE, RECORDSIZ, NOLABEL on a disk |
| ILLQUAL | `0072812C` | DENSITY on a disk |
| DUPVOLNAM | `007281AC` | VOLSET with the volume's own label |
| NOTFILEDEV | `007201CC` | OPA0: |
| DEVALLOC | `00720844` | NLA0: |
| NOSUCHDEV | `0072090C` | DUA9: |
| NONLOCAL | `007208F4` | "DUA2::X" |
| MEDOFL | `007201A4` | the empty drive, NOASSIST |
| NOPRIV | `00720024` | the drive's protection; an OPER item without OPER; TESTER's SHARE, OVR_IDENT, ... under the drive's default protection |
| NOGRPNAM | `0072281C` | GROUP without GRPNAM |
| NOSYSNAM | `00722814` | SYSTEM without SYSNAM |
| NOOPER | `00722894` | PROCESSOR without OPER |
| OPRABORT | `007281F4` | REPLY/ABORT of the request |
| BATCHNOOPR | `007281FC` | a batch job's assisted mount, no operator |

FOREIGN mounts succeed on VMS 7.1, with or without a label: govax
refuses them (Answer 3), a deviation logged in DEVIATIONS.md. A FLAGS
item four bytes long, and one with no flag set, are taken. A DEVNAM
that is a logical name is translated.

**The order of the checks** (C, D08, D09). First the item list (ACCVIO,
BADPARAM, CONFQUAL, the device counts, ILLOPT and ILLQUAL, an
unreadable label); then the kind's privilege (SYSNAM for SYSTEM even on
DUA9: or with a wrong label, GRPNAM for GROUP; "DEV=DUA2: GROUP" with
no label is BADPARAM, not NOGRPNAM); then PROCESSOR's OPER; then the
device (NOSUCHDEV, NOTFILEDEV, NONLOCAL, DEVALLOC, and the drive's
protection, NOPRIV, which comes before MEDOFL); then the OPER items
WINDOW, EXTENT, FILEID, and QUOTA (NOPRIV, not NOOPER); then the medium
(MEDOFL) and the label (INCVOLLABEL).

**What TESTER may do with the drive open to the world (D09).** A
private mount, SHARE, OVR_IDENT, NODISKQ, DISKQ, OWNER, VPROT,
ACCESSED, EXTENSION, NOCACHE, and OVR_LOCK all succeed, though the
manual gives NODISKQ, DISKQ, OWNER, VPROT, and OVR_IDENT to VOLPRO or
the volume's owner. SCR191's own protection gives the world control
access (`W:RWCD`), which may be why: mnt193b's V01 runs them again with
it taken away. *(It wasn't: V01's mounts succeeded without it.)* ACCESSED is not an OPER item in 7.1. With the drive's
default protection (D08, `W` none) every one of them is NOPRIV.

**Messages (E).** Without MNT$M_MESSAGE `$MOUNT` writes nothing. With
it, the service writes MOUNTED ("%MOUNT-I-MOUNTED, SCR191 mounted on
_SIMVAX$DUA2:"), WRITELOCK, QUOTAFNF ("%MOUNT-W-QUOTAFNF, quota file
not found on volume" and "-SYSTEM-W-NOSUCHFILE, no such file", the
call still returning 1), and a failure's message, followed for a wrong
label by "-MOUNT-I-VOLIDENT, label = 'SCR191      ', owner =
'            ', format = 'DECFILE11B  '", and then returns the status
with the inhibit bit (`^X10000000`) set: `%X1072010C`, `%X107201A4`.
The MOUNT command's output is the same, line for line, and its
`$STATUS` the inhibited code: VMOUNT.EXE is `$MOUNT` with MESSAGE
(J01's alarm shows "Mount flags: /NOASSIST/MESSAGE" for the command,
"/NOASSIST" for MN193).

**Kinds and names (D, F).** A private volume is allocated to the
process (owner PID the process's, or a subprocess's master process
in F05), its DISK$label in the job table in supervisor mode. A shared
volume is not allocated and has no owner PID, its name in the job
table too ("Mount status Process"). GROUP's name is in the group
table, supervisor mode; SYSTEM's in the system table, executive mode.
LOGNAM goes in the same table and mode as DISK$label, and both are
deleted at the dismount. NOWRITE sets SWL ("software write-locked").
OWNER and VPROT show in SHOW DEVICE/FULL ("Volume owner UIC
[PROT93,TESTER]", "Vol Prot S:RWCD,O:RWCD,G:RC,W"). A private volume's
dismount deallocates the drive. F06: a subprocess that allocated the
drive and mounted it privately, then ended, leaves the volume "Mounted
alloc", and the master process's `$DISMOU` takes it down.
F$GETJPI's VOLUMES counts mounts and is never decremented, `$MOUNT`'s
and the command's alike.

**Operator assistance (G).** At OPA0: without MESSAGE the request
reaches OPCOM ("Request 1, from user SYSTEM on SIMVAX", "Please mount
volume SCR191 in device _SIMVAX$DUA3:", the comment) and the requester
sees nothing; Ctrl/Y and EXIT cancel it ("Request 1 was canceled",
`$STATUS` `%X10000858`). With MESSAGE the requester sees
"%MOUNT-I-OPRQST, Please mount volume SCR191 in device _SIMVAX$DUA3:"
and the comment, and an EXIT after Ctrl/Y writes "%MOUNT-I-OPRQSTCAN,
operator request canceled" (the image's status 1). A batch job waits
in LEF. REPLY/ABORT returns OPRABORT, and with MESSAGE the log has
"%MOUNT-I-OPREPLY, " and the reply's text, then "%MOUNT-F-OPRABORT,
mount aborted by operator", the status inhibited. REPLY/TO "SUBSTITUTE
DUA2" mounts DUA2 instead. A job stopped while it waits cancels the
request. With no operator, BATCHNOOPR.

**`$DISMOU` (H).** Its statuses are SS$ codes: NOSUCHDEV `^X908`,
NONLOCAL `^X8F0`, NOTFILEDEV `^X1CC` (OPA0:, NLA0:), DEVNOTMOUNT `^X7C`
(the empty drive, a drive not mounted), ACCVIO `^XC`. Every flag
dismounts SYSTEM's private volume. TESTER's `$DISMOU` of SYSTEM's
system volume is NOSYSNAM, plain or ABORT, and of a group volume in
another group NOSYSNAM too; of a private volume DEVALLOC `^X840`. Of a
shared volume TESTER hasn't mounted, the service writes
"%DISM-W-CANNOTDMT, DUA2: cannot be dismounted" and returns DEVNOTMOUNT;
with ABORT, NOVOLPRO `^X28AC`. A shared volume's MOUNTCNT counts the
jobs that mounted it; each one's `$DISMOU` takes its own mount, a job
ending takes its mount with it, and the last one's dismounts the volume.

**Open files (I).** A plain `$DISMOU` of a volume with a file open,
another job's or the caller's, writes "%DISM-W-CANNOTDMT, DUA2: cannot
be dismounted" and "%DISM-W-USERFILES, 1 user file open on volume",
leaves the volume mounted, and returns USERFILES inhibited,
`%X10739030` (the DISMOUNT facility, 115). With OVR_CHECKS it writes
"%DISM-I-USERFILES, 1 user file open on volume" and "%DISM-I-MARKEDDMT,
DUA2: has been marked for dismount" and returns `%X1073A003`: MNT and
DMT TRUE, MOUNTCNT 0, SHOW DEVICE "Mounted dismount". A new open is
refused with RMS$_DNR ("device not ready, not mounted, or
unavailable"), a channel is still assigned, and a directory search
still lists the volume's files. When the holder's file closes (its job
stopped), the volume is dismounted. The DISMOUNT command and
/OVERRIDE=CHECKS write the same lines and leave the same `$STATUS`:
DISMOUNT.EXE is `$DISMOU` and nothing more. An installed image on the
volume adds "%DISM-W-INSTIMAGE, 1 image installed on volume" and
returns `%X10739028`, the status the last message's; USERFILES then
reads 65535, VMS's open count less the installed images underflowing.
Z01: a `$DISMOU` with no flags leaves the simh drive online.

**Alarms (J).** `$MOUNT` and `$DISMOU` raise the "Volume mount" and
"Volume dismount" alarms as the commands do, "Image name" the
program's (VMOUNT.EXE, DISMOUNT.EXE for the commands), the mount's
"Mount flags", the dismount's "Logical name: DISK$SCR191" and
"Dismount flags: /NOUNLOAD".

### The second probe (`testdata/mnt193b`)

What the first left open, for the author's run:

- **M01, M02**: every message of the DISMOUNT (115) and MOUNT (114)
  facilities F$MESSAGE knows, with its number, so that CANNOTDMT,
  INSWPGFIL, and the rest the services write have VMS's codes.
- **N01**: the item codes between `$MNTDEF`'s named ones (`^X13`,
  `^X15` to `^X18`, `^X1D` to `^X28`, `^X2A`), BADPARAM or taken.
- **G08**: TESTER's assisted mount without TMPMBX, again.
- **K01, K02**: a volume marked for dismount: its DISK$ name; a
  `$MOUNT` of each kind and a `$DISMOU` plain, OVR_CHECKS, and ABORT
  while it is marked; a private volume marked with its own file open,
  and the drive's allocation after the close.
- **V01**: TESTER's NODISKQ, DISKQ, OWNER, VPROT, OVR_IDENT, and the
  rest of D09 with the world's control access to SCR191 taken away.

### What the second probe showed (2026-12-19)

The author's run, every case passing (`testdata/mnt193b/vax`).

- **M01, M02: the messages.** F$MESSAGE knows the facilities' shared
  part (numbers 0 to 1,023, the system messages under MOUNT's and DISM's
  names) and their own messages: MOUNT's 106 from `%X00728008` (BADDATCHK)
  to `%X00728370` (SHADUNSTABLE), DISMOUNT's 16 from `%X00738008`
  (MAXDEV) to `%X0073A010` (RMTDMTSUCC). DISMOUNT's: SYSDEV
  `%X00738010` ("The system device cannot be dismounted"), CANNOTDMT
  `%X00739010`, INSWPGFIL `%X00739018` ("!UW swap or page file!%S
  installed on volume": with `!%S`, not the Dictionary's plural),
  SPOOLEDEV `%X00739020`, INSTIMAGE `%X00739028`, USERFILES
  `%X00739030`, FILESOPEN `%X00739038`, MARKEDDMT `%X0073A000`. govax's
  numbers for CANNOTDMT (`9018`) and INSWPGFIL (`9020`) were wrong.
  Every facility-114 code govax had matches. MOUNT's UNKDEV is
  `%X00728048` and BADREPLY `%X00728300`; MOUNTED, WRITELOCK, OPRQST,
  OPREPLY, NOOPR, OPRQSTCAN, RQSTDON, VOLIDENT, QUOTAFNF, and BADHOMBLK
  aren't in the ranges listed, so their numbers stay govax's. MOUNT
  also has DEVDMT ("device is marked for dismount"), which K01 shows
  `$MOUNT` doesn't return for a marked volume.
- **N01: the unnamed item codes**, each with a longword of 0: 13, 15,
  16, 17, 1D, and 27 BADPARAM (as an unknown code); 18, 1F, 20, 21, and
  23 ILLQUAL; 1E, 22, 25, and 26 CONFQUAL; 24, 28, and 2A ILLOPT.
- **G08: TMPMBX.** TESTER without TMPMBX and PRMMBX: `$MOUNT` of the
  empty drive, assisted, is MOUNT's NOPRIV (`%X00720024`), and no
  request reaches the operators.
- **K01: a system volume marked**, another job's file open. Its
  DISK$SCR191 goes at once. F$GETDVI: MNT and DMT true, MOUNTCNT 0,
  REFCNT and TRANSCNT 2, VOLNAM SCR191, DEVCHAR with DEV$M_DMT; SHOW
  DEVICE/FULL "volume is marked for dismount", "Mount count 0". A
  `$MOUNT` of every kind (SYSTEM, SHARE, private) is DEVMOUNT; a
  `$DISMOU` plain, OVR_CHECKS, or ABORT is SS$_DEVNOTMOUNT (`%X7C`),
  no message written. The job's end dismounts it.
- **K02: a private volume marked**, its own file open. Its LOGNAM
  (WORK193) and DISK$SCR191 go at once; the device stays allocated (ALL
  true, PID the owner's), SHOW DEVICE "Mounted dismount", and "alloc" on
  the next line under it, padded to the status's 16 columns. The CLOSE
  dismounts it and deallocates the device.
- **V01: VOLPRO or owner.** With the world's control access to SCR191
  taken away (W:RWD), TESTER's private mounts with NODISKQ, DISKQ,
  OWNER, VPROT (which took effect), OVR_IDENT, OVR_LOCK, NOCACHE, and
  ACCESSED all succeed. Control access wasn't the reason D09 passed:
  VMS 7.1's `$MOUNT` asks no privilege for these on a private mount.

## Subtasks

1. **The plan**: this doc, the PLAN.md row, CLAUDE.md, and Phase 191's
   follow-up pointed here. (done 2026-12-18)
2. **The probe**: `testdata/mnt193`'s probe, script, program,
   procedures, and README; the author's run; the findings folded into
   the decisions; `testdata/mnt193b`, the second probe, for what the
   first left open, and its findings. (done 2026-12-19)
3. **The definitions** (Decision 10): the probe's values in
   `ProbedDefinitions` and the macros, `DefinitionFamilies`, starlet's
   macros, `ImageServices` in `$SYSSRVNAM` and PL/I's modules; tests in
   vmsdef, asm, fortran, and pli; MN193.MAR assembles on govax with
   B01's values. The MOUNT and DISM messages wait for mnt193b and go
   with subtasks 6 and 8. (done 2026-12-19)
4. **MOUNTSHR.EXE and DISMNTSHR.EXE** (Decision 1): the sources, the
   vectors, the options, the builds, `RTLImages`, LINK's descriptions,
   and STARTUP.COM; a program calling `SYS$MOUNT` and `SYS$DISMOU`
   links and reaches the stubs (NOTIMPL until subtasks 6 and 8);
   `TestCommittedImage`. (done 2026-12-19)
5. **The engine** (Decision 2): `dclcmd`'s mount code as an engine
   over the item list, `corevms.VolumeServices` and the console setting
   it (through the machine's `Hooks`), MOUNT and DISMOUNT its callers for now, and nothing changed in
   what they do. The full suite and `TestMNT191Oracle` stay green.
   (done 2026-12-19)
6. **`$MOUNT`** (Decisions 4 to 6, 11): MOUNT's messages and codes
   (mnt193b's M02), the item list, each item's
   rule, OWNER and VPROT, the statuses, the messages, alarms, and
   accounting; tests in `mountrtl` and a MACRO program run in console
   tests. (done 2026-12-19; M02's codes, N01, and V01 to fold in when
   mnt193b has run)
7. **The assisted mount as a service wait** (Decision 7): `Begin`,
   `Ready`, and `Next`; ErrWait; Ctrl/Y, rundown, `$FORCEX`, and
   deletion; multitest tests with an operator at another terminal.
   (done 2026-12-19; the TMPMBX check with subtask 2's mnt193b, the same day)
8. **`$DISMOU`** (Decision 8): the DISMOUNT facility's messages and
   codes (mnt193b's M01); the flags, rules, and statuses; the checks
   and their messages; tests. (done 2026-12-19; M01's codes to fold in)
9. **Marked for dismount** (Decision 9): rms's state, DEV$M_DMT, opens
   refused, the last close's dismount; tests in rms and corevms.
   (done 2026-12-19, with subtask 8; K01 and K02 to fold in)
10. **VMOUNT.EXE and DISMOUNT.EXE** (Decisions 3 and 12):
    `internal/mountcmd`, the PL/I sources, the builds, the system
    volume, CONSOLE.DCL's `/image=`, `/OWNER_UIC`,
    `/PROTECTION`, and `/OVERRIDE=CHECKS`, `GOVAX$MOUNT_CONTAINER`,
    `SYI$_MULTIUSER`; `dclcmd`'s MOUNT and DISMOUNT the fallback
    (revised); the full suite, `TestMNT191Oracle`, and
    `TestDEV192Oracle` green with the images; the time an image costs
    measured. (done 2026-12-19)
11. **The oracle**: `TestMNT193Oracle` and `TestMNT193bOracle`, each
    probe run at govax and compared case by case; what the comparison
    found fixed, or listed as a difference with its reason. (done
    2026-12-19)
12. **The security review**: a program's `$MOUNT` and `$DISMOU` at a
    remote terminal under the host lock; no host file reached through
    the services, and `GOVAX$MOUNT_CONTAINER` refused as CONTAINER
    ATTACH is; each privilege refused; an operator-request flood from a
    program looping on `$MOUNT`; a marked volume and another job's
    files. SECURITY.md updated. (done 2026-12-19)
13. **The documents**: USERS-GUIDE.md (MOUNT and DISMOUNT as images,
    `/OWNER_UIC`, `/PROTECTION`, `/OVERRIDE=CHECKS`, a program's
    mounts), MACRO32-MANUAL.md (the macros), FORTRAN-MANUAL.md and
    PLI-MANUAL.md (the modules), VAX-VMS-INTERNALS.md (services in
    privileged shareable images, commands as images over them), HELP,
    DEVIATIONS.md (Phase 94's bullet), CLAUDE.md. (done 2026-12-19)
14. **The author's hands-on check**: a checklist. (done 2026-12-19)
15. **The close-out**: PLAN.md's summary and "Where things stand";
    candidate phases for foreign mounts and `$INIT_VOL`. (done
    2026-12-19)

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

- The author's run of mnt193 (`vax/mnt193.capture`, every case
  passing), read case by case: "What the probe showed". The MOUNT
  command is `$MOUNT` with MNT$M_MESSAGE, and DISMOUNT is `$DISMOU`,
  line for line and status for status: the services write every
  message, DISM's included, so the images do no more than build the
  item list and exit with the status. Decisions 4, 5, 6, 8, 9, 11, and
  12 revised. FOREIGN, which VMS mounts, and USERFILES' wrapped count
  logged in DEVIATIONS.md. G08 ran the wrong copy of MNT193J.COM
  (REQUEST fixed). The second probe, `testdata/mnt193b`, written for
  what is left: the DISMOUNT and MOUNT facilities' messages and codes,
  the unnamed item codes, G08, a marked volume's names and mounts, and
  TESTER's VOLPRO options with SCR191's world control access taken
  away (MNT193J.COM's new case V). `govax probe --check` passes both.

- Subtask 3: the definitions, from the probe's values rather than VMS's
  definition files (Decision 10 revised): `testdata/mnt193/defined.txt`
  from B01's lines (each `V_` its `M_`'s bit), vmsdef's
  `ProbedDefinitions` and `DefinitionFamilies` (`$MNTDEF`, `$DMTDEF`),
  `mkdefs`' macros; starlet's `$MOUNT` and `$DISMOU` in their three
  forms; `vmsdef.ImageServices`, SECURESHR's, MOUNTSHR's, and
  DISMNTSHR's services, now in FORTRAN's `$SYSSRVNAM` and PL/I's modules
  (PL/I's gen rerun, which also brought in the LIB$ routines added
  since its last run, LIB$FIND_IMAGE_SYMBOL among them). asm's
  `TestMN193Assembles` assembles the probe's program with govax's
  library and holds every name to the list. Found on the way: asm's
  golden `process_services` was stale since Phase 192's fixture change
  (a full device name six bytes longer), rewritten.

- Subtask 4: MOUNTSHR.EXE and DISMNTSHR.EXE. `internal/mountrtl`
  (entries, `Register`, `Links`, codes 8000 and 8500 on), images 10 and
  11 in `RTLImages`, `rtlimage`'s `mnt_*.mar` and `dmt_*.mar`, the
  options (`PROTECT=YES`, VMS 7.1's GSMATCH and idents, SYS$VMOUNT a
  plain symbol), the build procedures, and the committed images; LINK's
  descriptions from VMS's images (`KnownImages`,
  `SharedImageSections`); STARTUP.COM installs both protected,
  DISMNTSHR `/NOPURGE`. INSTALL LIST had no Nopurg column (a gap): its
  place is VMS's from A01, 15 columns after Lnkbl, Exe moved after it.
  mountrtl's tests link a program calling both services, whose map
  names both images and whose calls reach the stubs (NOTIMPL for now).

- Subtask 5: the engine. Decision 2 revised: the engine stays in
  `dclcmd` (moving it would have pulled most of `dclcmd`'s helpers
  along) as `MountVolume` and `DismountVolume`, MountCommand's and
  DismountCommand's work without what is the command's own ($STATUS, a
  Ctrl/Y's end of an assisted mount). With no terminal to ask at, a
  drive's mount without a label is MOUNT's BADPARAM (`MOUNT_BADPARAM`,
  `%X00720014`), as `$MOUNT` without MNT$_VOLNAM is. `corevms`'s
  `MountItems` (the item list decoded) and `VolumeServices`, the
  System's `Volumes`, which the machine takes from `Hooks.Volumes`,
  set by the console to `volumeServices` (`console/volumeservices.go`):
  a context made from the calling process (its logical names, session,
  and SYS$OUTPUT a record a line), the item list turned into a MOUNT
  request for now (subtask 6 gives each item its rule), and the
  condition value without the inhibit bit. The console sets the hook
  rather than `dclshell`, as first written: the console has the
  machine's tables at hand. mountrtl's `TestEngineThroughSystem` calls
  it as the services will. The full suite found that a procedure's
  MOUNT has no AskParameter either (TestMountPrompt, mnt191's B09:
  INSFPRM), so a service's context is marked by `Context.Service`
  instead.

- Subtask 6: `$MOUNT`. `SYS$MOUNT` (`mountrtl/mount.go`) reads the item
  list through corevms's new `ReadInputItems` (ACCVIO for a list or
  buffer it can't read, BADPARAM past 1,024 entries) and checks it as
  VMS 7.1 did: a length or code of 0 or a code `$MNTDEF` hasn't
  BADPARAM; no DEVNAM, or no VOLNAM without OVR_IDENT, BADPARAM (before
  the kind's privilege, as "DEV=DUA2: GROUP" was); CONFQUAL; DEVCOUNT
  and NOTVOLSET; SHAMEM alone BADPARAM and with SHANAM DEVCOUNT;
  BLOCKSIZE, RECORDSIZ, and NOLABEL ILLOPT, DENSITY ILLQUAL; VOLSET
  with a label it's given DUPVOLNAM; FOREIGN ILLOPT (the deviation).
  Unconfirmed choices, where the probe has no case: SHANAM alone
  BADPARAM, one device with two labels NOTVOLSET, VOLSET naming another
  label ILLOPT, UCS ILLOPT; the codes between `$MNTDEF`'s named ones
  BADPARAM until mnt193b's N01. The engine gets the rest in the probe's
  order: MNT$_PROCESSOR's OPER (NOOPER) after the kind's privilege,
  the OPER items' (NOPRIV) after the drive's protection and before its
  medium, a RAM disk's after its refusals; two command rules,
  `MOUNT/PROCESSOR` and `MOUNT/OPER_ITEMS`. The statuses are MOUNT's,
  with VMS's texts from the capture (`MOUNT_ACCVIO`, `NOTVOLSET`,
  `DEVCOUNT`, `ILLOPT`, `ILLQUAL`, `DUPVOLNAM`, `NOTFILEDEV`, `NONLOCAL`,
  `NOOPER`). With MNT$M_MESSAGE the service writes MOUNTED, WRITELOCK,
  QUOTAFNF, and a failure's message, and returns the status inhibited;
  without it the engine's output goes nowhere. A volume name longer
  than 12 characters gets no /CONTAINER hint from the service.
  MNT$_OWNER and MNT$_VPROT: `rms.MountTable.SetVolumeHome` puts them in
  the home block's copy read at the mount, which the access checks and
  SHOW DEVICE read (ods2 writes a home block only when it initializes a
  volume, so the next mount reads the volume's own); they need VOLPRO
  or the volume's ownership for a volume others share, as /QUOTA does
  (unconfirmed: V01). The volume's protection is shown and decides
  nothing, Phase 93's deviation. Gaps found and closed: a RAM disk's
  later mount compared its label ignoring case (VMS's INCVOLLABEL for
  a lower-case VOLNAM); its mount wasn't counted in VOLUMES; and
  `$GETJPI` and F$GETJPI had no JPI$_VOLUMES. mountrtl's
  `TestCheckMountItems` and `TestMountStatus`, and `TestMountService`
  and `TestMountServicePrivileges`, a MACRO program's calls on a RAM
  disk, cover them. MOUNT's message codes of govax's own numbering
  (OPRQST and the rest) wait for mnt193b's M02.

- Subtask 7: the assisted mount as a service wait. `dclcmd`'s
  assisted mount is now a value, `MountWait`: `assistedMount` makes it
  and readies the first wait (`prepare`: the request asked, the drive's
  state noted); `Ready` is the wait's test (an answer, or the drive
  changed); `Next` takes the answers, tries the mount again, and ends it
  or readies the next wait; `Cancel` gives it up (OPRQSTCAN, the
  request canceled). The command waits on it in `Context.Wait`'s loop
  as before; a service's context returns it as the mount's error.
  `VolumeServices.Mount` returns it as a `corevms.MountPending`, its
  condition values made as the finished mount's are (MNT$M_MESSAGE's
  messages and the inhibit bit). `SYS$MOUNT` keeps it in the image's
  data (`ImageData`) and waits with `WaitFor` (LEF, no deadline, as a
  lock's wait); the call made again takes it up. Image rundown (a
  Ctrl/Y's EXIT, a forced exit, the process's deletion) cancels it
  through the data's `Rundown`. A service's output kept no empty
  records, which lost the blank line VMS writes after an operator's
  reply (mnt191's H01): `processOutput` writes them now. multitest's
  `TestMountServiceAttach193`, `TestMountServiceAbort193` (with and
  without MNT$M_MESSAGE), and `TestMountServiceCancel193` run ALICE's
  MACRO program against CAROL, an operator, as Phase 191's tests run
  the command.

- Subtasks 8 and 9, together (OVR_CHECKS needs the marked state):
  `$DISMOU` and a volume marked for dismount. rms (`marked.go`):
  `MarkForDismount` takes every mount away and keeps the volume, with
  a `done` for its dismount; `MarkedForDismount`; `DismountMarked`
  dismounts each marked volume with no file open and nothing holding
  it (`SetDismountHold`: corevms's known file list, an installed image
  from the volume), asked by RMS's `$CLOSE`, a process-permanent file's
  close (DCL's CLOSE, `ClosePermanentFile`), and before each scheduling
  choice (`pollEvents`) for the rest; `FilesOpen`, the open files'
  refusal before a dismount asks for it. A new open of a file on a
  marked volume (`$OPEN`, `$CREATE`, an open by file ID, DCL's OPEN:
  `lookupVolumeToOpen`) is RMS$_DNR, STV SS$_DEVNOTMOUNT (unconfirmed);
  a lookup, so a directory search, still finds it. `$GETDVI` sets
  DEV$M_DMT; SHOW DEVICE shows "Mounted dismount". The engine
  (`DismountVolume` gains `overrideChecks`): a dismount that would end
  a volume first checks what keeps it in use (`endingChecks`: files
  open, images installed); refused, it writes CANNOTDMT, INSWPGFIL,
  USERFILES, and INSTIMAGE and returns the last one's status
  inhibited (`%X10739030`, `%X10739028`), and with OVR_CHECKS writes
  the informational USERFILES and MARKEDDMT, marks the volume, deletes
  its names, and leaves the device's release (deallocation, a RAM
  disk's end) to the dismount; the alarm is raised when it is marked
  (unconfirmed). The DISMOUNT facility, `vmserrors.DISMFacility`
  (`codes_dism.go`): the probe's USERFILES, INSTIMAGE, and MARKEDDMT,
  and govax's numbers for CANNOTDMT, INSWPGFIL, and the informational
  USERFILES until M01; the messages count with FAO's `!%S`, which
  vmserrors gains ("1 user file", "2 user files"). The statuses: a
  device on another node ("DUA2::X") is NONLOCAL (`$MOUNT`'s
  MOUNT_NONLOCAL), a terminal or NL: NOTFILEDEV (`$MOUNT` of NL:
  DEVALLOC, as VMS 7.1's), another group's group volume needs SYSNAM
  (NOSYSNAM), and ABORT of another's shared volume VOLPRO or the
  volume's ownership (NOVOLPRO, a new command rule `DISMOUNT/ABORT`);
  `SS_NONLOCAL` and `SS_NOTFILEDEV` join vmserrors. `SYS$DISMOU`
  (`mountrtl/dismount.go`) reads the device's descriptor (ACCVIO
  unreadable) and calls the engine; the service writes the DISM
  messages always, and returns the status of a refusal it wrote
  inhibited and any other condition as it is. mountrtl's
  `TestDismountService` (a program's calls, a file held open by DCL's
  OPEN, marked, a new open refused, the directory still listed, the
  close dismounting it) and `TestDismountInstalledImage`; rms's
  `TestMarkForDismount`. Older tests held to the probe: multitest's
  `TestDismountKinds` (another group's group volume NOSYSNAM, not
  NOGRPNAM; "1 user file") and console's page file tests; DISMOUNT's
  HELP and USERS-GUIDE.md's rules (another group's volume, ABORT of a
  shared one) with them. The full suite: only the known timing flakes
  (`TestMix184`'s shutdown warnings, `TestWeb180Oracle`'s P0Z), each
  passing three runs alone.
- **Subtask 10, VMOUNT.EXE and DISMOUNT.EXE.** `internal/mountcmd`,
  laid out as `internal/what`: `src/vmount.pli` and `src/dismount.pli`,
  `src/buildmount.com`, `build` (`/NOTRACEBACK`), `mkmount`, the
  committed images (8192 and 2048 bytes), `TestCommittedImages` and
  `TestImageShape` (each image's shareable images: PLIGRTL, and
  MOUNTSHR or DISMNTSHR), embedzip's target, and the system volume
  (SYS$SYSTEM, the sources in `[SYSHLP.EXAMPLES.MOUNT]`). CONSOLE.DCL's
  MOUNT and DISMOUNT name the images (`/image=`), with `/OWNER_UIC`
  (`$uic`), `/PROTECTION` (`$protection`), and `/OVERRIDE=CHECKS`
  (`dismount_override`), which the Go handlers read too.
  - **VMOUNT** reads the command with CLI$PRESENT and CLI$GET_VALUE,
    asks "_Label: " and "_Log name: " with LIB$GET_INPUT where mnt191
    shows VMS asking (an existing disk drive, not a RAM disk, with no
    label, `/CONTAINER`, or `/OVERRIDE=IDENTIFICATION`), ends with
    CLI's INSFPRM when SYS$INPUT isn't a terminal (mnt191's B09) and
    with `%X10000001` at Ctrl/Z, builds the item list (DEVNAM, VOLNAM,
    LOGNAM, FLAGS, COMMENT, OWNER, VPROT), and exits with the service's
    status. The owner is read as octal `[g,m]`, the protection with
    LIB$PARSE_SOGW_PROT; either unreadable is MOUNT's BADPARAM. A
    single-user govax's default `/SYSTEM` comes from `SYI$_MULTIUSER`
    (`%X7002`, a byte, `govaxdefs.go`, F$GETSYI's MULTIUSER, LEXICALS
    help); a failed `$GETSYI` is taken as a multiuser system.
    `/CONTAINER` calls `GOVAX$MOUNT_CONTAINER` (MOUNTSHR's offset
    `%X10`, `mountrtl/container.go`) through LIB$FIND_IMAGE_SYMBOL and
    LIB$CALLG, Decision 3 as revised. After INCVOLLABEL for a label
    that can't be one (longer than 12, or with `.`, `/`, `\`, `[`, `:`),
    VMOUNT writes Phase 191's `-GOVAX-I-REASON` line naming
    `/CONTAINER`, which dclcmd's handler writes in its own path.
  - **DISMOUNT** maps `/ABORT`, `/[NO]UNLOAD`, and `/OVERRIDE=CHECKS`
    to `$DISMOU`'s flags and exits with its status.
  - **The label rule moves to the engine** (`dclcmd.MountNeedsLabel`,
    `VolumeServices.NeedsLabel`): a label is needed only for an
    existing disk drive that isn't a RAM disk. A device that isn't
    there gives NOSUCHDEV, not BADPARAM, and a container takes any
    label. DISMOUNT of an empty drive is DEVNOTMOUNT (`driveExists`),
    as mnt191's H cases show.
  - **The Go handler as the fallback** (Decision 12 revised): DCL's
    image verbs run the handler where the image isn't found and in
    process 1 of a multiuser system (`imageThere`), which multitest's
    `Dispatch` and SYSHUTDWN.COM use.
  - **What running MOUNT as an image showed in DCL.** (1) After Ctrl/Y
    ends an image, `$STATUS` is kept, at every level and in every
    process (mnt191's F01, where E02's `%X1072090C` survives Ctrl/Y and
    EXIT, and G01). DCL had set SS$_CONTROLY at command level 0, Phase
    149's unconfirmed choice, now marked resolved there: a session's or
    subprocess's DCL keeps the status (`subprocessRun`), and
    single-user process 1 gives back the status the Ctrl/Y level left
    (`interruptStatus`, set in `interruptProcessOne`, given back by
    `FinishInterrupt`). The Ctrl/Y tests are held to it
    (`TestControlY_levelZero`, `TestSubprocessControlY_levelZero`,
    multitest's `TestSessionControlYLevel`). (2) An image's failing
    status is shown before its rundown's messages (mnt191's H02:
    JOBABORT, then OPRQSTCAN). The rundown is now in two parts,
    `EndImageRundown` (the image's state ended, its data kept aside)
    and `FinishImageRundown` (the `ImageRundowner`s), with the status's
    message between them; `ImageRundown` is both. (3) A status of the
    MOUNT or DISMOUNT facility an image exits with is shown with its
    text (`corevms/message.go`'s `volumeMessage`, from vmserrors),
    where DCL had written NOMSG; M02 replaces it with VMS's messages.
  - **HELP.** MOUNT's `/OWNER_UIC` and `/PROTECTION`, DISMOUNT's
    `/OVERRIDE=CHECKS`, its refusal of a volume with open files (the
    probe's CANNOTDMT and USERFILES), and `/ABORT`'s NOVOLPRO
    (`TestEveryQualifierHasHelp`). USERS-GUIDE.md waits for subtask 13.
  - **The time an image costs.** A MOUNT and DISMOUNT of a RAM disk
    take 2.1 ms as the images and 50 µs through the Go handlers (a
    scratch test, twenty pairs each way). The console suite's few
    MOUNTs don't notice it.
  - **Tests.** `internal/mountcmd`'s `TestImagesRun` (MOUNT/CONTAINER,
    DISMOUNT, INSFPRM in a procedure, `/OWNER_UIC` and `/PROTECTION`
    shown by SHOW DEVICE/FULL, an unreadable owner). mountrtl's tests
    name an existing empty drive (DUA7:) for a missing label;
    `TestImageServices` counts only VMS's `SYS$` entries. The `$SYIDEF`
    counts in the compilers' sysdef tests go to 447.
  - **Unconfirmed choices.** `/NOMESSAGE` or `/NOLOG` leaves out
    MNT$M_MESSAGE, so MOUNTED isn't shown either. MOUNT asks for the
    label before the service checks privileges. A protection category
    left out gets no access (the DCL Dictionary's rule for
    `/PROTECTION`). LIB$PARSE_SOGW_PROT on VMS 7.1 is unchecked, for
    the cross-check of the images on VMS. Ctrl/Y STOP keeps `$STATUS`
    as EXIT does. The rundown's order is every image's, not MOUNT's
    alone.
- **Subtask 2 finished: mnt193b's findings** ("What the second probe
  showed").
  - **Messages.** `vmsdef/mntmessages.go`: MOUNT's and DISMOUNT's own
    messages, every one M01 and M02 listed, in `LookupMessage`, and
    DISMOUNT's facility named (`otherFacilities`), so F$MESSAGE and
    `$GETMSG` give VMS's text. corevms's `volumeMessage` fallback goes;
    vmserrors's `TestVolumeCodesAreVMSs` holds every MOUNT and DISMOUNT
    code govax returns to one VMS has, by name. `codes_dism.go`:
    CANNOTDMT and INSWPGFIL VMS's numbers, INSWPGFIL's `!%S`, and SYSDEV,
    which DISMOUNT of the system volume now writes after CANNOTDMT,
    returning it inhibited (in place of govax's own "SYSDISK, device is
    the system volume"; the status unconfirmed). MOUNT's UNKDEV and
    BADREPLY take VMS's numbers (their severity F unconfirmed).
  - **Item codes** (`mountItemRules`): N01's codes ILLQUAL, CONFQUAL,
    and ILLOPT; the BADPARAM ones stay out of the table. What another
    value does is unconfirmed. `TestUnnamedItemCodes`.
  - **TMPMBX** (`MOUNT/ASSIST`, `ruleMountAssist`, TMPMBX or PRMMBX):
    asked when an assisted mount would make its request, MOUNT's NOPRIV
    without (whether VMS asks for every mount without NOASSIST is
    unconfirmed). `TestImagesRun`'s case.
  - **Marked volumes.** A marked volume takes no MOUNT/SHARE join
    (DEVMOUNT, `joinShared`), and any `$DISMOU` of it is DEVNOTMOUNT
    with no message (`dismountCommand`). SHOW DEVICE's marked private
    volume puts "alloc" on a line of its own. mountrtl's
    `TestDismountService` gains K01's calls; `TestMarkedPrivateVolume`
    is K02.
  - **VOLPRO or owner** (`mayOverride`): a private mount asks nothing,
    /OVERRIDE's ACCESSIBILITY, EXPIRATION, LOCK, SECURITY, and
    SHADOW_MEMBERSHIP included (LOCK V01's; the rest unconfirmed); a
    shared, group, or system volume's still need VOLPRO or ownership
    (unconfirmed). multitest's `TestMountOverride191` moves its refusal
    to MOUNT/SHARE/OVERRIDE=LOCK; MOUNT's HELP says so.

- **Subtask 11 finished: the oracles.** multitest's
  `mnt193oracle_test.go`: `TestMNT193Oracle` and `TestMNT193bOracle` run
  each probe at govax (`RunProbeSelecting`, on mnt191's system, with
  PROT93 named in the rights database as on the VAX) and compare each
  case with VMS's capture after mnt191's masks and `mnt193Masks` (PIDs,
  an alarm's system id and image, the batch jobs' names, the system and
  probes' disks, SHOW SYSTEM's counts, accounting, VOLUMES, INSTALL's
  screen setup). `TestMNT193Diff` writes the cases' texts for diff
  (`MNT193_GOT`, `MNT193_OUT`). Each probe takes three minutes and one.
  What the comparison found, fixed:
  - **`$STATUS` after Ctrl/Y and EXIT** at command level 0 keeps the
    last status with STS$M_INHIB_MSG set when it's a failure
    (DEALLOCATE's %X00000858 became %X10000858; a success stays as it
    was: G01, G02); dclshell's `keptStatus`, for a session's process
    and process 1, STOP too (unconfirmed).
  - **DVI$_LOGVOLNAM** is the mount's own logical name when it gave one
    (WORK193, F05), and "" for a volume marked for dismount (I01).
    **DVI$_VPROT** of a private volume is 0 to a job that hasn't mounted
    it (H06; a shared one's is its own, H07; why, unconfirmed).
  - **RCT** comes to a drive once a mount has read its pack, a refused
    one too (INCVOLLABEL, C06; not BADBUF, C05): `driveRead`.
  - **SHOW DEVICE/FULL** names an owner with its group's identifier
    ("[PROT93,TESTER]", D07; `uicText` over `OwnerText`), and a volume
    marked for dismount as K01 showed one: "volume is marked for
    dismount", Mount status Process, Volume Status "do not unload on
    dismount" for a NOUNLOAD mark (without, unconfirmed), wrapped as
    VMS wraps it (`wrapVolumeStatus`; rms's `MarkedNoUnload`).
  - **SHOW SYSTEM**'s qualifiers (G03 ran SHOW SYSTEM/BATCH): /BATCH,
    /INTERACTIVE, /NETWORK, /SUBPROCESS and their negatives,
    /PROCESS, /IDENTIFICATION, /OWNER_UIC, /STATE, /NOHEADING; a batch
    job's process marked B. corevms's `SelectedSystemReport`,
    dclcmd's `systemSelection`; multitest's `TestShowSystemQualifiers`.
    /FULL, /CLUSTER, /NODE, /OUTPUT, and /PAGE are left out.
  - **SHOW DEVICE/FILES** (I01): a volume's open files, the index file
    first with no process, then each RMS opener with its process's name
    and PID. rms's openers carry their PID (`claimOpen`, the Session's
    `PID` set by `UseSession`), `OpenFileList` names their files by
    their back links. A file opened by no RMS open (an image's
    sections) isn't listed. multitest's `TestShowDeviceFiles`.
  - **REPLY/ABORT=0** (and /TO, /PENDING) is OPCOM's "No such request",
    not DCL's VALREQ (mnt193b's G08; `ReplyOptions.HasAnswer`).
  - **Shared messages under another facility's name**: VMS 7.1 on a
    VAX's texts for the 51 whose words differ from the message file
    govax's tables were made from ("PC=!XL, PSL=!XL" for the Alpha's
    "PC=!XH, PS=!XL", three identifiers cut to 15 characters;
    `vaxMessages`), and none for the 117 numbers VMS 7.1 hadn't
    (`laterSharedMessages`; M01, M02).
  - The differences, each checked to still differ: A01 (the LINK map's
    line for a shareable image, which on VMS names its ident, file,
    link date, and linker, and SEARCH's matches in bold at a terminal),
    C11 (FOREIGN, Answer 3), mnt193's G08 (the probe corrected after
    that run; mnt193b's G08 is the corrected one), I04 (USERFILES'
    65535), and mnt193b's V01 (SET VOLUME, which govax hasn't:
    DEVIATIONS.md's Phase 148 entry).

**Subtask 12 finished: the security review.** multitest's
`mountsec193_test.go`, every user at a remote line with the host lock
on, each running a MACRO-32 program of its own (`mountSecProgram`: a
list of `SYS$MOUNT` and `GOVAX$MOUNT_CONTAINER` calls, the routine
found in MOUNTSHR by LIB$FIND_IMAGE_SYMBOL, each call's status
written):
- `TestMountSecurity193Host`: SYSTEM with every privilege calls
  `GOVAX$MOUNT_CONTAINER` with a host path, a /SYSTEM mount too:
  %X00720024 (MOUNT-F-NOPRIV, as CONTAINER ATTACH), the drive left
  empty; a path to no file is refused the same, so the refusal says
  nothing of the host. `$MOUNT` with a DEVNAM that is a host path, a
  file's name, or `~/one.dsk`: %X0072090C (NOSUCHDEV). The host user's
  own call is mountcmd's `TestImagesRun`.
- `TestMountSecurity193List`: with `containers.json`, CAROL (OPER)
  mounts a listed name and is refused a path and a missing name
  (govax's NOTLISTED under MOUNT's facility); ALICE, without OPER,
  NOOPER.
- `TestMountSecurity193Flood`: a program looping on an assisted
  `$MOUNT` 50 times: one request, the call waiting for the reply while
  the system runs on; REPLY/ABORT returns OPRABORT (%X007281F4) and the
  next call asks again; the hang-up cancels the request.
- `TestMountSecurity193Marked`: ALICE, without SYSNAM, is refused
  DISMOUNT and DISMOUNT/OVERRIDE=CHECKS of a system volume (NOSYSNAM),
  which stays mounted and unmarked; the operator's
  DISMOUNT/OVERRIDE=CHECKS marks it while ALICE has a file open, which
  she reads on; her new open is OPENIN and her mount DEVMOUNT; her
  close dismounts it.
- Held elsewhere: the services' privileges by mountrtl's
  `TestMountServicePrivileges` (SYSNAM, GRPNAM, OPER's items, the
  window items) and `TestDismountService`, the images' by the oracles
  (mnt193's C, H, and I cases, vol148's K08); TMPMBX for an assisted
  mount by mountcmd's `TestImagesRun`; MOUNT/CONTAINER at a remote line
  (VMOUNT.EXE over `GOVAX$MOUNT_CONTAINER`) by containersec191's tests.
The review found no hole. SECURITY.md: section 1.3 (a program's own
calls, `GOVAX$MOUNT_CONTAINER` asking what CONTAINER ATTACH asks),
2.2 (mounting and dismounting, marked volumes, the assisted mount's one
request at a time), 2.3 (OPER's `$MOUNT` items).

**Subtask 13 finished: the documents.**
- USERS-GUIDE.md's MOUNT and DISMOUNT: the commands as programs over the
  services, with the inhibited `$STATUS`; the whole syntax (`/COMMENT`,
  `/NOMESSAGE`, `/OVERRIDE`'s keywords, `/OWNER_UIC`, `/PROTECTION`,
  `/[NO]UNLOAD`, DISMOUNT's `/OVERRIDE=CHECKS`); TMPMBX for an assisted
  mount; `/OWNER_UIC` and `/PROTECTION` free on a private volume, VOLPRO
  or ownership on the others; USERFILES and the volume marked for
  dismount. A new section in chapter 11, "Mounting a volume from a
  program": the images, the item list, the definition modules, an
  example (WORK.MAR, run at govax), what is carried out, ignored, and
  refused, the assisted wait, and `GOVAX$MOUNT_CONTAINER`. The
  privileges table: SYSNAM, GRPNAM, TMPMBX, OPER, and VOLPRO's mount
  rules. Found while writing: the guide said a MOUNT with no operator
  enabled fails; it waits for the drive (a batch job's fails with
  BATCHNOOPR), as HELP and `assist.go` say. Fixed in the guide.
- MACRO32-MANUAL.md (the services in shareable images, LINK finding
  them), FORTRAN-MANUAL.md and PLI-MANUAL.md (`$MNTDEF`, `$DMTDEF`).
- VAX-VMS-INTERNALS.md's 9.2: the services and the engine, the
  assisted mount as a service wait, marked volumes; 10's commands as
  images names MOUNT and DISMOUNT.
- HELP: MOUNT and DISMOUNT as programs over the services, TMPMBX under
  /ASSIST; helplib.hlb regenerated.
- DEVIATIONS.md: Phase 26's `$MOUNT` bullet and Phase 94's messages
  bullet marked resolved; the phase's unconfirmed rules listed in its
  own entry.
- CLAUDE.md: `internal/mountcmd` on the map and in `go generate`'s list,
  and the phase's status.

**Subtask 14: the checklist for the author's hands-on check.** A fresh
multiuser profile (`--profile`), the console's SYSTEM as the operator, and
two remote users (SSH or the web terminal), ALICE unprivileged:
1. As SYSTEM: attach a container to DUA2 (`SYSMAN CONTAINER ATTACH`),
   open the drive (`SET SECURITY/CLASS=DEVICE/PROTECTION=(W:RWPL) DUA2:`),
   and `REPLY/ENABLE=DISKS`.
2. As ALICE: `MOUNT/SYSTEM DUA2: label` is refused with one message,
   and `SHOW SYMBOL $STATUS` has the inhibit bit (`%X1...`). Then
   `MOUNT DUA2: label`, `SHOW DEVICES DUA2` (Mounted alloc), and
   `DISMOUNT DUA2:`.
3. As ALICE: `MOUNT DUA3: NOSUCH` on an empty drive: SYSTEM's console
   shows the request; answer it with `REPLY/ABORT=n`; mount again and
   press Ctrl/Y and EXIT: the console shows the request canceled.
4. As ALICE: `MOUNT/CONTAINER="/tmp/x.dsk" DUA4:` is refused
   (`%MOUNT-F-NOPRIV`), the drive left empty.
5. Marked volume: SYSTEM mounts DUA2 `/SYSTEM`; ALICE `OPEN/READ F
   DUA2:[dir]file`; SYSTEM's `DISMOUNT DUA2:` is CANNOTDMT and USERFILES,
   `DISMOUNT/OVERRIDE=CHECKS DUA2:` marks it; `SHOW DEVICES DUA2`, `SHOW
   DEVICE/FULL DUA2`, `SHOW DEVICE/FILES DUA2`; ALICE reads on, a second
   OPEN fails; ALICE closes, and the volume is gone.
6. The guide's WORK.MAR ("Mounting a volume from a program") as ALICE,
   at a RAM disk: the MOUNTED message, then DEVMOUNT the second time.
7. `HELP MOUNT` and `HELP DISMOUNT` read well; `SHOW SYSTEM/BATCH`,
   `/INTERACTIVE`, `/NOHEADING` with a batch job running.
8. Add `$ DISMOUNT DUA2:` to `SYS$MANAGER:SYSHUTDWN.COM`, mount DUA2
   `/SYSTEM`, and shut the system down: the DISMOUNT (process 1's, the
   Go fallback) runs without an error.

**Subtask 14 done: the author's hands-on check** passed, every item of
the checklist above.

**Subtask 15 done: the close-out.** PLAN.md: the phase index's row
brought up to date (the engine `dclcmd`'s, `internal/mountcmd`, the
second probe, the security review; `$MOUNDEF`, never made, dropped), a
summary, "The mount services", and three candidate phases: foreign
mounts, `$INIT_VOL`, and SET VOLUME (new `ods2` API first). CLAUDE.md's
status. Phase 193 done 2026-12-19: every subtask, with the author's
hands-on check.

## Where things stand

Phase 193 is done. `$MOUNT` and `$DISMOU` are services in MOUNTSHR.EXE
and DISMNTSHR.EXE, MOUNT and DISMOUNT are VMOUNT.EXE and DISMOUNT.EXE
over them, and both probes are held by their oracles. Follow-ups:

- **Candidate phases** (PLAN.md): foreign mounts (Answer 3, refused
  today with ILLOPT), `$INIT_VOL` and INITIALIZE as an image (Answer 6),
  and SET VOLUME, which writes a volume's home block and needs new
  `ods2` API (mnt193b's V01).
- The LINK map's synopsis line for a shareable image: its ident, file,
  link date, and linker read from the image (A01).
- SEARCH's highlighting: VMS 7.1 bolded the matches at a terminal,
  though the DCL Dictionary gives /NOHIGHLIGHT as the default (A01).
- SHOW SYSTEM's /FULL, /OUTPUT, /PAGE, and /CLUSTER.
- The unconfirmed rules DEVIATIONS.md's Phase 193 entry lists, for a
  later probe round; and VMOUNT.EXE and DISMOUNT.EXE built on VMS from
  govax's MACRO and run against VMS's own services (Decision 12), a
  cross-check of the images apart from govax's services.
