# Phase 148 — Multiuser: volumes and devices among users

**Status:** planned 2026-12-05. Done 2026-12-06: subtasks 1 to 12,
the probe run on VMS 7.1 and replayed, and the author's hands-on check
passed (progress log).

This phase is part of the multiuser program (Phases 141 and 143–151). The
program's plan, survey, and decisions are in
[Phase 141](PHASE-141%20-%20multiuser.md); this doc refines that plan's
entry for Phase 148 ("Later phases — the subtasks as now seen"). Where the
two differ, this doc wins, and its progress log says why. The program's
"Rules for every commit" (Phase 141, Part C) apply to every subtask here.

Subtask 1 is a survey. It takes the code as it stands when the phase
begins, checks each requirement below against it and against the DCL
Dictionary, settles the open questions, and rewrites the requirements and
subtasks as the phase's decisions before any other work starts.

This phase needs the multiuser mode of Phase 145. It does not depend on
Phases 149 or 150.

## Goal

Volumes are mounted as VMS mounts them among several users. MOUNT's
default is a private volume, which belongs to the user who mounted it and
is dismounted when that user logs out. `/SHARE` lets other users mount
the volume too, and it stays until the last of them dismounts or logs
out. `/GROUP` and `/SYSTEM` make a volume the group's or everyone's, with
the privileges VMS requires. ALLOCATE and DEALLOCATE reserve devices. An
ordinary user may create RAM disks within a quota.

## Starting point

- **Every mount is the system's.** MOUNT has `/WRITE` and `/LOG`, needs
  SYSNAM, and nothing owns a mounted volume. Every volume is dismounted
  when govax ends (`Mounts.DismountAll`; finding 7).
- **The mount table** is `rms.MountTable` (`internal/rms/mount.go`); the
  command is `internal/dclcmd/mount.go`; the grammar is in `console.dcl`.
- **There is no ALLOCATE or DEALLOCATE.**
- **RAM disks** (Phase 96) and **host container files** (Phase 97's host
  gate).
- **Interactive processes, logout, and hang-up** (Phase 144), so a
  process's end can dismount what it owns.

## Governing decisions (Phase 141)

- **Decision 10, VMS's four kinds of volume.** MOUNT gains `/SYSTEM`
  (SYSNAM), `/GROUP` (GRPNAM), and `/SHARE`, and its default becomes a
  private volume, which needs no privilege: the device is allocated to
  the mounting process, the label's logical name goes in its job's table,
  and the volume is dismounted when the process is deleted. A shared
  volume counts its mounters. A system volume's owner is the system
  (process 1); a group volume's is the group. DISMOUNT needs SYSNAM or
  GRPNAM for those. What govax mounts itself (the system volume,
  `--mount`, the default volume, STARTUP.COM's) is `/SYSTEM`, and in
  single-user sessions MOUNT's default stays system-wide, so existing
  procedures see no change. Mounting a host container file stays a host
  access (SYSPRV in multiuser mode), so an ordinary user's private
  volumes are RAM disks.

## Sources

- The OpenVMS 7.3-1 *DCL Dictionary*: MOUNT, DISMOUNT, ALLOCATE,
  DEALLOCATE, SHOW DEVICE.
- *VAX/VMS Internals and Data Structures*, for device ownership and
  allocation.
- Phase 141, section A.1, which quotes the Dictionary's rules.

## Requirements (Part B settles each)

1. **The mount's owner and kind** in `rms.MountTable`.
2. **The qualifiers** `/SYSTEM`, `/GROUP`, and `/SHARE`, and the private
   default in multiuser mode, in the grammar and in MOUNT.
3. **Access.** Only the owner's job reaches a private volume; others
   receive the status that VMS returns.
4. **The label's logical name** in the job, group, or system table, by
   kind.
5. **DISMOUNT**: its rules and privileges, and a shared volume's count.
6. **Dismount at process deletion and at hang-up**, including with files
   open.
7. **ALLOCATE and DEALLOCATE**, and SHOW DEVICE's states for allocated
   and mounted devices.
8. **RAM disks for ordinary users**, within a quota.

# Part A — The survey

Taken 2026-12-06, at commit `dd1994a5`.

## A.1 The mount table

`rms.MountTable` (`internal/rms/mount.go`) maps a normalized device name
to a `mountedVolume`: the ods2 volume, `Writable`, the open files'
bookkeeping (`openers`, `doomed`, `pageFiles`), the host lock (`hold`),
and `memory` for a RAM disk. It also records which device holds the
system volume (`SetSystem`), and the RAM disks (`ramDisks`). Nothing
records who mounted a volume, how, or how many have. The table has no
lock and needs none: the engine and the system loop are one goroutine.

## A.2 MOUNT and DISMOUNT

- **The grammar** (`console.dcl`, `verb mount`): a device, a `file`
  parameter, `/WRITE`, and `/LOG`. The second parameter is the container
  file, or, for an MD device, the volume label. VMS's second parameter is
  always the label, and its third is a logical name. govax has no third
  parameter.
- **The command** (`dclcmd/mount.go`): `MountCommand` asks the gate for
  `MOUNT` (`corevms/commandrules.go`; SYSNAM, `ruleMountVolume`), then,
  for a container file, the host gate (`hostCommandPrivilege`; SYSPRV in
  multiuser mode, Decision 11). `Mount` defines `DISK$label`, concealed
  and terminal, in executive mode, in the system table.
- **DISMOUNT** asks the gate for `DISMOUNT` (SYSNAM). It refuses the
  system volume, and a volume with files open, with VMS's
  `CANNOTDMT`/`INSWPGFIL`/`USERFILES` messages. It deletes `DISK$label`
  if the name still names the device.
- **govax's own mounts:** the system volume (`dclcmd/sysvolume.go`), the
  default volume (`dclcmd/defvolume.go`), `--mount`, and STARTUP.COM's
  MOUNTs, which run before INITIALIZE/MEMORY creates process 1, so the
  gate is not asked.
- **The end of a session:** `cmd/govax` calls `Mounts.DismountAll` and
  then `Mounts.ReleaseMemory`.

## A.3 Device allocation already exists

- `io.Device` has `Allocated()` (DEV$M_ALL in DEVCHAR), `PID`, and
  `AllocMode` (`internal/io/device.go`).
- `$ALLOC` and `$DALLOC` (`corevms/devices.go`) are complete: the
  generic flag, `SS$_DEVALRALLOC`, `SS$_DEVALLOC`, `SS$_DEVMOUNT` for a
  mounted device, and the access-mode rule. Image rundown deallocates
  user-mode allocations, and process rundown deallocates all of them
  (`processRundown`).
- `$ASSIGN` refuses a device that another PID has allocated, with
  `SS$_DEVALLOC`. The Internals book (18.1.1.1, step 1) excepts a
  subprocess of the process that allocated it. govax does not.
- `$DALLOC` does not refuse a mounted device. The book (18.2.2) requires
  DEV$V_MNT clear.
- `DVI$_MOUNTCNT` reads `Device.MountCount`, which nothing sets.
- There is no DCL ALLOCATE or DEALLOCATE.

## A.4 Where volumes are reached

There are 46 calls of `Mounts.Lookup` (or a `MountTable` method that
looks a device up), most of them in `internal/rms`, on a `Session`.
Others are in `corevms` (the disk driver's ACP functions, reached
through a channel; `$GETDVI`; the page file) and `dclcmd` (MOUNT, SHOW
DEVICE, units). A `Session` carries the process's `Credentials`
(Phase 93) and `HostAccess` (Phase 97), but nothing that names the
process's job or UIC group for a volume check. The ACP path goes through
a channel, so `$ASSIGN`'s allocation check already applies to it.

## A.5 RAM disks

DEFINE/DEVICE of an MD device (`dclcmd/ramdisk.go`) needs CMKRNL
(`ruleDefineRAMDisk`). Its size is `/MAXBLOCK`, `vax.ramdisk.size`, or
65,536 blocks. All RAM disks together may not exceed `vax.ramdisk.limit`
(512,000 blocks). A disk keeps its contents across DISMOUNT and lasts
until govax ends (`ReleaseMemory`). Nothing owns a RAM disk.

## A.6 The end of a process

- `processRundown` (`corevms/delete.go`) closes the process-permanent
  files, releases every channel, deallocates every device, and releases
  locks. Image rundown has already closed the image's RMS files.
- `endJob` deletes the job's logical name table when its master ends.
- A hang-up deletes the process (Phase 144, `corevms/hangup.go`), so
  whatever process deletion does, a hang-up does too.
- The Internals book (chapter 22, process deletion) dismounts "all
  process private volumes" in step 7, before step 8 deallocates the
  devices.
- dclcmd does not know whether the system is multiuser. DCL asks
  `ProcessOne().IsJobController()` (`dclshell/subcli.go`).

## A.7 What the manuals say

From the DCL Dictionary (MOUNT, DISMOUNT, ALLOCATE, DEALLOCATE) and the
Internals book (3.3, 18.1, 18.2, 22):

- **MOUNT allocates the device** for a private volume. `/SHARE`,
  `/GROUP`, and `/SYSTEM` deallocate it, "because the purpose of these
  qualifiers is to make the volume shareable". If the user had
  ALLOCATEd the device, a private mount leaves it allocated after
  DISMOUNT. An implicit allocation by MOUNT is undone by DISMOUNT.
- **The job.** "Any subprocess in the process tree can mount or dismount
  a volume for the job." A private mount by a subprocess makes the
  job's master process the device's owner, unless the subprocess had
  ALLOCATEd the device itself. Then the subprocess keeps it, and "only
  subprocesses with SHARE privilege have access to the device".
- **Privileges.** `/GROUP` needs GRPNAM. `/SYSTEM` needs SYSNAM.
  Mounting needs read or control access to the device. `/SHARE`,
  `/GROUP`, and `/SYSTEM` are mutually exclusive.
- **Joining.** "If another user has already mounted the volume
  shareable, and you request it to be mounted with the /SHARE
  qualifier, any other qualifiers you enter are ignored."
- **The logical name.** MOUNT "places the name in the process logical
  name table, unless you specify /GROUP or /SYSTEM". Decision 10 says
  the job's table. The job reading fits the rest of the text: a
  subprocess mounts for the job, and a name in its process table would
  go when it does. The Dictionary also says a name in a process-private
  table is not deleted at dismount, which DISMOUNT's own description
  contradicts. Only a probe settles both.
- **Labels** must be unique within a domain (the system, a group, a
  job).
- **DISMOUNT** of a shared volume decrements the mount count, deletes
  the issuer's logical name, and denies the issuer access. At zero, the
  volume is dismounted. A group or system volume "is dismounted even if
  other users are currently accessing it", with GRPNAM or SYSNAM.
  `/ABORT` needs ownership or VOLPRO, and SHARE for another process's
  private volume.
- **ALLOCATE** `device-name[,...] [logical-name]`, `/GENERIC`,
  `/[NO]LOG`. It reports `%DCL-I-ALLOC, _MTB2: allocated`, defines the
  logical name in the process table, and reports
  `%DCL-I-SUPERSEDE, previous value of WORK has been superseded`. A
  device name without a controller or unit is generic. In a list, the
  first available device is allocated.
- **DEALLOCATE** `device-name` or `/ALL`. It does not deallocate a
  device in use, and it does not deassign the logical name.
- **Process deletion** dismounts private volumes (step 7), then
  deallocates devices (step 8). Private volumes' mount list entries are
  in the process allocation region; shared ones are in paged pool.

## A.8 What one login can probe

Phase 141 put every rule between users on the manuals, because the
author's simh VAX permits one login. A batch job is a second job,
though, and `bat98` ran batch jobs on that system. A job submitted by the
console's user (and, with `SUBMIT/USER`, as another account in another
UIC group) can try another job's private and shared volumes, DISMOUNT
them, and MOUNT/SHARE a private one. A subprocess that ALLOCATEs a
device and mounts it privately shows what its parent receives. Only a
second *interactive* user, and what a terminal displays to them, remain
for the manuals.

## A.9 What the probe settled (2026-12-06)

`testdata/vol148/vax/` holds VMS 7.1's answers (the console job as
SYSTEM, a batch job as SYSTEM, which has every privilege, and a batch
job as TESTER, [200,201], with none of SYSNAM, GRPNAM, CMKRNL). Where
Part B guessed otherwise, the probe wins, and the decision is marked
"(revised, A.9)".

- **Reach.** Only a *private* volume is kept from other jobs. TESTER's
  DIRECTORY of the console job's private volume is `%DIRECT-E-OPENIN`
  and `-RMS-E-DNR` ($STATUS `%X10018272`), OPEN `%DCL-E-OPENIN` and
  `-RMS-E-DNR`, F$SEARCH "" (J01, J04, J05). The SYSTEM batch job reads
  it (J01, J04, J05): the SHARE privilege, which lets a process assign
  a channel to a device another has allocated, lets it reach the
  volume. A *shared* volume the job hasn't mounted (J03), and a *group*
  volume of another group (TESTER's K01), are read by anyone: what they
  keep to the jobs or the group is their DISK$ name, not the volume.
- **The mount count counts mounts, not jobs.** A second MOUNT/SHARE by
  the job that has the volume mounted succeeds, `%MOUNT-I-MOUNTED` again,
  and the count goes to 2 (M03); each DISMOUNT takes one of the job's
  mounts away (D01, then D04), and the DISK$ name stays until the job's
  last. MOUNT/SHARE of a *group* or *system* volume, by any job, mounts
  it again the same way (M13, K04, K05), and that job's DISMOUNT takes
  its own away with no privilege (TESTER's K06, K07). A job's end takes
  away every mount it made ("Mounted volumes: 0" in each batch job's
  accounting; the counts after B20 and B60). The /GROUP or /SYSTEM mount
  itself is one of the count (D11 left the group volume mounted once
  more; A13 ended it).
- **MOUNT's refusals are MOUNT's**: `%MOUNT-F-DEVALLOC, device already
  allocated to another user` ($STATUS `%X10720844`, J07, J08) and
  `%MOUNT-F-DEVMOUNT, device is already mounted` (`%X1072006C`, M04,
  A11), facility MOUNT (114) over SYSTEM's message, severe. MOUNT/SHARE
  of a mounted shareable volume with another label is DEVMOUNT, not a
  label error (J13).
- **DISMOUNT's refusals.** Of a shared volume the job hasn't mounted,
  and of another job's private volume by a process with SHARE:
  `%DISM-W-CANNOTDMT, DUA3: cannot be dismounted` then
  `%SYSTEM-F-DEVNOTMOUNT, device is not mounted`, $STATUS `%X0000007C`
  (J11, J09 as SYSTEM). Of another job's private volume without SHARE:
  `%SYSTEM-W-DEVALLOC` (J09 as TESTER). Of a device with nothing
  mounted: `%SYSTEM-F-DEVNOTMOUNT, device is not mounted` (D03; no
  device name in the text). DISMOUNT/ABORT of a system volume without
  SYSNAM: `%SYSTEM-F-NOSYSNAM` (K08).
- **Statuses.** MOUNT, DISMOUNT, ALLOCATE, and DEALLOCATE leave $STATUS
  `%X00000001` (SS$_NORMAL) when they succeed. ALLOCATE of a device the
  process has already (A04), or after a name in its list doesn't exist
  (A08), leaves `%X00030001`.
- **The DISK$ names**: a private or shared volume's in the job table,
  a group volume's in the group table, both in *supervisor* mode; a
  system volume's in the system table in executive mode (M01, M02, M11,
  M12). A subprocess's mount puts it in the job table too (T12).
- **The subprocess's volume.** A subprocess's ALLOCATE and private
  MOUNT make it the owner ("VOL148_S2", T12); when it ends, the volume
  stays mounted, and the device passes to the job's master, "deallocate
  on dismount" (S12); the master's DISMOUNT then deallocates it (S13).
  A subprocess reaches its parent's private volume (T01).
- **$GETDVI.** SHR is set for every disk, mounted or not, private too
  (DEVCHAR `%X1CCD4108` for a private volume: ALL and SHR). MOUNTCNT is
  the mount count; PID the allocating process, "" if none; REFCNT 2
  for a private volume's device, 1 for another mounted one; TRANSCNT 1
  while mounted (more for open files); LOGVOLNAM "DISK$label" while
  mounted, "" otherwise. For a shared or private volume LOGVOLNAM was
  "" to a job with no mount of it, and to the job that had mounted it
  twice (M03, B30), "DISK$label" to a job with one (J12, D01); why is
  unexplained, and govax follows that rule.
- **SHOW DEVICE.** "Mounted alloc" for a private volume's device, Mnt
  Cnt the mount count. /FULL says "allocated, deallocate on dismount"
  for MOUNT's own allocation, "allocated" alone for ALLOCATE's, and
  "Mount status Process", "Group", or "System". /FULL of a device
  another process has allocated is `%SYSTEM-W-DEVALLOC` for TESTER
  (J06), shown in full to SYSTEM (SHARE).
- **ALLOCATE and DEALLOCATE.** ALLOCATE of a mounted volume's device is
  `%SYSTEM-F-DEVMOUNT` (A01, A09); /GENERIC RD53 takes the first free
  RD53 (A06); a controller's name the first free unit (A07); the
  logical name is the process table's, supervisor mode, "_SIMVAX$DUA3:"
  (A03). DEALLOCATE of a device not allocated is
  `%SYSTEM-W-DEVNOTALLOC` (A12, A16); DEALLOCATE/ALL with a device is
  `%DCL-W-MAXPARM`, the device the segment (A17).
- **LOGOUT** dismounts the job's private and shared volumes and
  deallocates the device; a new login finds them gone and DISMOUNT says
  DEVNOTMOUNT (terminal.log).
- Not settled: whether a private volume's device, allocated by ALLOCATE
  before MOUNT, stays allocated after DISMOUNT (A13 found the group
  volume still mounted, from D11), and what a plain DISMOUNT of a
  system or group volume without SYSNAM or GRPNAM says when the job
  has no mount of its own on it.

# Part B — Decisions

Proposed; each is the author's to change. "D.n" names decision n.
"Unconfirmed" marks a rule that no manual or probe settles yet; each
becomes an entry in DEVIATIONS.md when its subtask lands, and the probe
(D.10) is to settle as many as it can. "govax's choice" marks a rule
that VMS has no counterpart for.

1. **The kind and the owner** (requirement 1; A.1). `rms` gains
   `MountKind`: `System`, `Group`, `Shared`, and `Private`. A
   `mountedVolume` records its kind, the UIC group (for `Group`), the
   owning PID (for `Private`), and the jobs that mounted it, each named
   by its master's PID (one for `Private`, one or more for `Shared`, none
   for the others). The mount count is the number of jobs for `Shared`,
   and 1 otherwise. `rms` stores plain numbers and decides nothing about
   processes: `corevms` and `dclcmd` do. The table gains `Kind`,
   `Join`, `Leave` (returning the jobs left), and `MountsOf(job)`. The
   existing `Mount(device, path, writable)` still mounts a `System`
   volume, so govax's own mounts need no change.
   *(Revised, A.9.)* The mount count counts mounts: `Jobs` has an entry
   for each MOUNT a job made (the first, and each MOUNT/SHARE, of any
   kind but private), and a system or group volume's own mount counts
   one until DISMOUNT takes it (`BaseGone`, `DropBase`). `Join` takes
   any volume but a private one, again by the same job; `Leave` takes
   one mount, `LeaveAll` a job's every one; `SetOwner` passes a private
   volume on.

2. **The job** (A.7). A process's job is its master process's PID. A
   private mount by any process of a job belongs to the job: the device
   is allocated to the master, in executive mode, as MOUNT's own
   allocation. The exception is a process that had ALLOCATEd the device
   itself: it keeps the device, and the volume is its own (the
   Dictionary).

3. **MOUNT's qualifiers** (requirement 2).
   - `/SYSTEM` needs SYSNAM. `/GROUP` needs GRPNAM. `/SHARE` and a
     private mount need no privilege. Two of them together are
     `%CLI-F-CONFLICT`. The gate's single `MOUNT` rule becomes one rule
     for each kind.
   - **The default** is a private volume in multiuser mode. In a
     single-user session it stays system-wide, with SYSNAM, as now
     (Decision 10). An explicit `/NOSHARE` is private in both modes
     (govax's choice: nothing uses it today).
   - **The host gate** still applies to a container file, so an ordinary
     user's private volumes are RAM disks (Decision 10).
   - **Joining.** MOUNT/SHARE of a device already mounted `/SHARE` adds
     the caller's job. The `file` parameter is optional; if present, it
     must be the volume's label or the container file already mounted
     (`%MOUNT-F-INCVOLLABEL` otherwise). Other qualifiers are ignored.
     Joining opens no host file, so it does not ask the host gate
     (govax's choice). *(Revised, A.9.)* MOUNT/SHARE joins a group or
     system volume too, and a job may join a volume it has mounted
     already: each is one more mount. A label that isn't the volume's is
     `%MOUNT-F-DEVMOUNT`.
   - **Refusals.** A device allocated to another process, or privately
     mounted by another job, is `%SYSTEM-F-DEVALLOC` (unconfirmed;
     Answer 2). A device mounted any other way (system, group, or
     shared without `/SHARE`) is `%SYSTEM-F-DEVMOUNT`, as now.
     *(Revised, A.9.)* They are MOUNT's own, `%MOUNT-F-DEVALLOC`
     (`%X10720844`) and `%MOUNT-F-DEVMOUNT` (`%X1072006C`), shown with
     their $STATUS's STS$M_INHIB_MSG set.
   - **An ALLOCATEd device.** A private mount of a device that the
     caller ALLOCATEd leaves it allocated after DISMOUNT. `/SHARE`,
     `/GROUP`, and `/SYSTEM` deallocate it.
   - **Labels.** A second volume with the same label in one domain is
     not refused: as now, the later mount's logical name supersedes the
     earlier one's. VMS refuses it; the message is unconfirmed, and
     DEVIATIONS.md lists the difference.
   - dclcmd learns the mode from its `RTL` interface (process 1 is the
     job controller), as DCL does.

4. **Who reaches a volume** (requirement 3; A.4).
   - `System`: every process. `Group`: every process whose UIC group is
     the volume's. `Shared`: every process of a job that mounted it.
     `Private`: the owning process and its subprocesses, at any depth
     (the Internals book's exception for a subprocess, 18.1.1.1).
     Volume and file protection then apply, as now.
   - **Refusals.** A private volume: `SS$_DEVALLOC`. A group or shared
     volume that is not the caller's: `SS$_DEVNOTMOUNT`. RMS reports
     these as `RMS$_DEV` with `SS$_DEVALLOC`, and `RMS$_DNR` with
     `SS$_DEVNOTMOUNT`, in the STV (both unconfirmed until the probe).
   - **One check.** `corevms` decides (`Environment.VolumeReach`); a
     `Session` is given it as a function, as it is given `HostAccess`.
     Every `Session` lookup goes through one helper, and a test like
     `TestNoUncheckedAccess` keeps it that way. The disk driver's ACP
     functions ask the same rule. `$ASSIGN` gains the subprocess
     exception. `$GETDVI`, SHOW DEVICE, and MOUNT itself are not
     refused: they report devices, not files.
   - In a single-user session every volume is `System` unless a command
     asks otherwise, so nothing that runs today is refused.
   - *(Revised, A.9.)* Only a private volume is kept from anyone: a
     process outside its owner's tree, without SHARE, gets
     `SS$_DEVALLOC`, which RMS gives as `RMS$_DNR` (STV `SS$_DEVALLOC`,
     unconfirmed), DIRECTORY as OPENIN with `-RMS-E-DNR`, OPEN the
     same. A shared volume the job hasn't mounted, and another group's
     group volume, are reached as a system volume is. `$ASSIGN` to a
     device another process has allocated needs SHARE
     (`ruleShareDevice`).

5. **The label's logical name** (requirement 4). `DISK$label`,
   concealed and terminal, in executive mode, goes in the system table
   for `System`, the group's table for `Group`, and the job's table for
   `Shared` and `Private` (Decision 10; unconfirmed, A.7, until the
   probe shows the table). Each job that joins a shared volume receives
   its own name. DISMOUNT deletes the caller's name. *(Revised, A.9.)*
   The job's and the group's names are in supervisor mode; the system
   table's stays executive. A job's name goes with its last mount. A
   join of a system or group volume defines no name of its own
   (unconfirmed).

6. **DISMOUNT** (requirement 5).
   - `System` needs SYSNAM; `Group` needs GRPNAM and the caller's group
     (another group's volume: `SS$_NOPRIV`, unconfirmed). Either is
     dismounted for everyone.
   - `Shared`: the caller's job must have mounted it
     (`SS$_DEVNOTMOUNT` otherwise; unconfirmed). Its job leaves, and its
     name goes. When no job is left, the volume is dismounted.
   - `Private`: only the owning job (`SS$_DEVALLOC` otherwise;
     unconfirmed). DISMOUNT deallocates the device unless the owner had
     ALLOCATEd it.
   - **Open files** refuse only a dismount that would end the volume,
     with today's messages. Leaving a shared volume that others keep
     mounted always succeeds (govax's choice; VMS checks the caller's
     own files, a rule govax cannot yet separate by job).
   - The system volume is refused, as now. `/ABORT`, `/OVERRIDE`, and
     `/UNIT` are out of scope.
   - *(Revised, A.9.)* DISMOUNT takes one mount. If the caller's job has
     one, it goes, with no privilege, whatever the kind. Otherwise a
     system volume's own mount goes with SYSNAM (`%SYSTEM-F-NOSYSNAM`
     without), a group volume's with GRPNAM and the group
     (`%SYSTEM-F-NOGRPNAM`, unconfirmed); a shared volume, or another
     job's private one to a process with SHARE, is `%DISM-W-CANNOTDMT`
     and `%SYSTEM-F-DEVNOTMOUNT`; another job's private volume without
     SHARE is `%SYSTEM-W-DEVALLOC`. `/ABORT` is in: every mount at
     once, SYSNAM or GRPNAM needed even with a mount of the job's own.

7. **The end of a job** (requirement 6; A.6). When a job's master is
   deleted (LOGOUT, a hang-up, STOP, the idle timeout), after its files
   are closed and before its devices are deallocated (the book's steps 7
   and 8):
   - each private volume that the job owns is dismounted, past any file
     still open (ods2 writes the headers first, as `DismountAll` does);
   - the job leaves each shared volume it mounted, which is dismounted
     the same way if no job is left;
   - group and system volumes are not touched.
   A subprocess's deletion dismounts a private volume on a device that
   it ALLOCATEd itself. *(Revised, A.9.)* The job's end takes every
   mount it made, its joins of system and group volumes too. A
   subprocess's own private volume isn't dismounted: it and its device
   pass to the master, the device allocated in executive mode, so that
   DISMOUNT deallocates it. The names in the job's table go with the table
   (`endJob`). In a single-user session nothing changes: the console's
   process ends with the session, and `DismountAll` follows.

8. **ALLOCATE and DEALLOCATE** (requirement 7).
   - Commands in dclcmd over `$ALLOC`'s and `$DALLOC`'s logic, in
     supervisor mode, so image rundown keeps the allocation. No
     privilege.
   - ALLOCATE `device[,...] [logical-name]`, `/GENERIC`, `/[NO]LOG`:
     `%DCL-I-ALLOC, _DUA1: allocated`; the logical name in the process
     table, in supervisor mode, and `%DCL-I-SUPERSEDE` when it replaces
     one. A name without a unit (`DUA`, `MD`) is generic: the lowest
     available unit.
   - DEALLOCATE `device` or `/ALL`. Refusals are the services' statuses.
   - `$DALLOC` refuses a mounted device (the book, 18.2.2); the status
     is unconfirmed until the probe.

9. **SHOW DEVICE and `$GETDVI`** (requirement 7).
   - The brief display's status reads `Mounted alloc` for a private
     volume, `Online alloc` for an allocated device with nothing
     mounted, and `Mounted` otherwise (the layout is unconfirmed until
     the probe). The Mnt Cnt column is the mount count (D.1).
   - SHOW DEVICE/FULL of a disk adds the owner lines that record
     devices already show (owner process, UIC, and PID), and "allocated"
     where it applies.
   - A device allocated to another user looks the same as one's own: the
     owner's process name, UIC, and PID are shown to anyone (Answer 3;
     unconfirmed).
   - `$GETDVI`: `DVI$_MOUNTCNT` is the mount count, `DVI$_PID` the
     owner, and DEVCHAR's ALL and SHR bits follow the kind.
   - *(Revised, A.9.)* SHR is set for every mounted volume. A disk MOUNT
     makes has VMS's DEVCHAR and its type by its container's size
     (`DiskTypeForBlocks`; the media name too, for `/GENERIC`).
     REFCNT counts the mount, each open file, and an allocation;
     TRANSCNT and LOGVOLNAM are new (A.9). SHOW DEVICE/FULL says
     "deallocate on dismount", the mount status, and the mount count,
     and stops at `%SYSTEM-W-DEVALLOC` for a device another job has
     allocated, to a process without SHARE. A disk's PID is "" unless
     it is allocated, and its owner UIC [1,4] unless it has one.

10. **RAM disks for ordinary users** (requirement 8; A.5). In multiuser
    mode, DEFINE/DEVICE of an MD device without CMKRNL defines a
    *user's* RAM disk. It is allocated to the job, as a private mount
    is. It counts against `vax.ramdisk.user`, the blocks one username
    may hold over all of its jobs (default 65,536, one disk of the
    default size; at least 100), and against `vax.ramdisk.limit` as
    every disk does. When the job ends, the disk is dismounted (D.7) and
    its memory released: its contents are lost. *(Revised after the
    author's hands-on check: a disk another job still has mounted stays
    until its last mount goes, counting against its owner's quota until
    then; `MountTable.ReleaseEndedMemory`.)* A disk that another job
    owns cannot be defined again (`%SYSTEM-F-DEVALLOC`). With CMKRNL,
    DEFINE/DEVICE works as now: a system RAM disk that lasts until govax
    ends. A single-user session is unchanged. All of this is govax's
    choice: VMS has no such quota.

11. **The probe** (subtask 11; A.8). One login, plus batch jobs as the
    second job: the console user's own jobs, and one submitted with
    `SUBMIT/USER` as an account in another UIC group. Steps:
    - a private, `/SHARE`, `/GROUP`, and `/SYSTEM` mount: the messages,
      SHOW DEVICE and SHOW DEVICE/FULL, `SHOW LOGICAL/FULL DISK$*`,
      `F$GETDVI` of MOUNTCNT, PID, ALL, and SHR;
    - a batch job's DIRECTORY of each, its MOUNT/SHARE of the private
      one (Answer 2), its DISMOUNT of each, and its SHOW DEVICE of the
      private one (Answer 3);
    - a subprocess that ALLOCATEs a device and mounts it privately, and
      its parent's DIRECTORY of it;
    - ALLOCATE (generic and with a logical name), DEALLOCATE of a mounted
      device, DEALLOCATE/ALL;
    - DISMOUNT of each kind, then LOGOUT with each mounted, and a new
      login's SHOW DEVICE.
    What still needs a second interactive user rests on the manuals,
    marked "from the manuals' examples" and listed in DEVIATIONS.md.

## Answers to the open questions

1. **The RAM disk quota** is `vax.ramdisk.user`, a configuration key,
   counted by username over all of that user's jobs (D.10). VMS has no
   such account field, and a key keeps AUTHORIZE unchanged.
2. **MOUNT/SHARE of another job's private volume** fails with
   `%SYSTEM-F-DEVALLOC`: MOUNT allocated the device to that job
   (unconfirmed until the probe's batch job tries it; D.3).
   *(Revised, A.9: `%MOUNT-F-DEVALLOC`.)*
3. **SHOW DEVICE of a device allocated to another user** shows it as it
   shows one's own, with the owner's process name, UIC, and PID
   (unconfirmed until the probe's batch job shows it; D.9).
   *(Revised, A.9: the owner is shown, then `%SYSTEM-W-DEVALLOC` stops
   the volume's details, to a process without SHARE.)*

## Questions for the review

Answered at the review (2026-12-06); see "The review" below.

1. **The logical name's table** (D.5): the job's, as Decision 10 says,
   rather than the process table that the Dictionary names, until the
   probe shows which. Agreed?
2. **An explicit `/NOSHARE` in a single-user session** (D.3) makes a
   private volume, while the default stays system-wide. Agreed, or
   should a single-user session ignore it?
3. **Users' RAM disks** (D.10): `vax.ramdisk.user`, 65,536 blocks by
   default, per username, and the disk freed (its contents lost) when
   its job ends. Agreed?
4. **Batch jobs in the probe** (D.11) as the second job, so that more
   rules rest on VMS than Phase 141 expected. Does the simh VAX have a
   second account in another UIC group for `SUBMIT/USER`?
5. **Joining a shared container volume** (D.3) without SYSPRV, since
   joining opens no host file. Agreed?
6. **Open files at DISMOUNT** (D.6): checked only when the dismount
   would end the volume. Agreed?

## The review (2026-12-06)

The author agreed to all six proposals: the job's table for a private
or shared volume's name until the probe shows VMS's (D.5); an explicit
`/NOSHARE` private in a single-user session (D.3); `vax.ramdisk.user`
as proposed (D.10); joining a shared container volume without SYSPRV
(D.3); and open files checked only at a dismount that ends the volume
(D.6).

For the probe (D.11), the simh VAX has a second account, `TESTER`, UIC
`[200,201]` (another group from SYSTEM's), with its home directory
`SYS$SYSDEVICE:[TESTER]`. The batch job submitted with `SUBMIT/USER=TESTER`
is the other user in another group.

## Subtasks

Rewritten by the survey (2026-12-06) and confirmed by the review
(2026-12-06). "D.n" is Part B's
decision n. Each is one commit, tested, with the docs that it touches.

1. **Survey.** Read the mount table, MOUNT, DISMOUNT, and the RAM disk
   code, and what Phases 144 to 146 left. Settle the open questions.
   Rewrite the requirements as decisions. The author reviews the result.
   (done 2026-12-06)
2. **The kind and the owner in the mount table** (D.1). `MountKind`,
   the owner, the jobs, `Join`, `Leave`, `MountsOf`; tests in `rms`.
   (done 2026-12-06)
3. **MOUNT's qualifiers and the private default** (D.2, D.3). The
   grammar, a gate rule for each kind, the mode in dclcmd, the device's
   allocation, joining, and the refusals. Tests in dclcmd and
   `multitest`. (done 2026-12-06)
4. **Who reaches a volume** (D.4). `VolumeReach`, the `Session`
   helper and its check, the ACP functions, and `$ASSIGN`'s subprocess
   exception. (done 2026-12-06)
5. **The label's logical name by kind** (D.5). (done 2026-12-06)
6. **DISMOUNT and shared counts** (D.6). (done 2026-12-06)
7. **The end of a job** (D.7): logout, hang-up, STOP, and the idle
   timeout, with files open. (done 2026-12-06)
8. **ALLOCATE and DEALLOCATE** (D.8), and `$DALLOC`'s refusal of a
   mounted device. (done 2026-12-06)
9. **SHOW DEVICE and `$GETDVI`** (D.9). (done 2026-12-06)
10. **RAM disks for ordinary users** (D.10). `vax.ramdisk.user`, its
    audit entry and HELP. (done 2026-12-06)
11. **Probe** (D.11). Its output becomes an oracle test. What it does
    not settle is marked "from the manuals' examples" and listed in
    DEVIATIONS.md. (done 2026-12-06)
12. **Documents.** USERS-GUIDE.md (MOUNT, DISMOUNT, ALLOCATE,
    DEALLOCATE, SHOW DEVICE, RAM disks), VAX-VMS-INTERNALS.md (volumes
    among users), HELP, and DEVIATIONS.md. Each follows
    `docs/planning/STYLE-GUIDE.md`. (done 2026-12-06)

## Tests

- Each kind of mount, by two users on virtual lines (`multitest`), with
  the access and DISMOUNT rules of each.
- A shared volume joined by two jobs, left by one, and dismounted when
  the other leaves or logs out.
- A private volume with an open file when its owner's line hangs up.
- A subprocess's private mount owned by its job, and one on a device
  the subprocess ALLOCATEd.
- A user's RAM disk over the quota, and freed at logout.
- Single-user MOUNT unchanged: every existing oracle and procedure.
- The probe's replay, `TestVol148Oracle` (`internal/multitest`): every
  case's answers held to VMS 7.1's log, and the terminal's LOGOUT.

## Hands-on checks by the author

The author offered (2026-12-05) to test as an end user what automated
tests cannot confirm. When a subtask below reaches one of these, it is
tested as far as code can test it, the author receives a short checklist
(what to run, what to look for), and the result is recorded in the
progress log. A behavior is not marked verified until the author reports
it.

- Private, shared, group, and system mounts by two SSH sessions as different accounts, as the USERS-GUIDE.md examples describe them. *(Verified 2026-12-06.)*

## Out of scope

- Mounting host container files by ordinary users (refused by Decision
  10).
- Tape and other device classes govax does not have.
- MOUNT's third parameter (a logical name of the user's choice), and
  DISMOUNT's `/OVERRIDE` and `/UNIT`.
- Refusing a duplicate label within a domain (D.3).

## Where things stand

The phase is done (2026-12-06), the author's hands-on check passed. MOUNT makes each kind of
volume, allocates a private volume's device, and counts each mount;
MOUNT/SHARE joins any volume but a private one. Only a private volume
is kept from other jobs. DISMOUNT takes one mount away, the volume
ending with the last; a job's end takes all of its own. ALLOCATE and
DEALLOCATE reserve devices, and SHOW DEVICE and `$GETDVI` show who has
what, as VMS 7.1 showed it. An ordinary user may define RAM disks of
their own, within `vax.ramdisk.user`, which their job's end releases.
The probe's replay, `TestVol148Oracle`, holds govax to VMS's answers.
USERS-GUIDE.md, VAX-VMS-INTERNALS.md, and HELP describe it.

Open, for a later phase:

- Two kinds at once (M05) is `%DCL-E-BADQUALIFIERCOMBO`, VMS's
  `%DCL-W-CONFLICT`.
- A DISK$ name's equivalence is `_DUA2:`, VMS's `SIMVAX$DUA2:`.
- `SET VOLUME` is missing (the probe's first command, which VMS ran and
  govax refuses with `%DCL-W-IVKEYW`).
- Unsettled: whether a device ALLOCATEd before a private MOUNT stays
  allocated after DISMOUNT; a plain DISMOUNT of a system or group
  volume without the privilege, by a job with no mount of it. *(The
  first resolved in Phase 151, from the probe's V01: it stays
  allocated. The second needs a second job: DEVIATIONS.md's Phase 151
  list.)*

## Progress log

- **2026-12-05** — Planned from Phase 141's entry for this phase, at the
  author's request, with subtask 1 a survey that brings the plan up to
  date and settles its requirements.
- **2026-12-05** — The probe (subtask 10, now 11) limited to one user at the
  console, since the author's simh VAX permits one login; the rules
  between users rest on the manuals.
- **2026-12-05** — "Hands-on checks by the author" added: what the
  author, who offered to test as an end user, is to confirm where
  automated tests cannot.
- **2026-12-06** — Subtask 1, the survey, drafted (Parts A and B).
  Device allocation already exists (`$ALLOC`, `$DALLOC`, DEV$M_ALL, and
  rundown's deallocation; A.3), so a private mount is an allocation that
  MOUNT makes. What is missing is a kind and an owner for each mount,
  one check of who reaches a volume (46 lookups today; A.4), and the
  job's end dismounting what it owns. The Dictionary puts a private
  volume's logical name in the process table, against Decision 10's job
  table (A.7); the probe is to settle it. A batch job is a second job
  even with one login (A.8), so the probe (D.11) can settle on VMS most
  of the rules between jobs that Phase 141 left to the manuals. The
  open questions are answered, the requirements are settled by
  Part B, and the subtasks are rewritten: SHOW DEVICE and `$GETDVI` are
  a subtask of their own (9), so there are twelve.
- **2026-12-06** — Reviewed. The author agreed to every proposal, and
  named the simh VAX's second account for the probe: `TESTER`,
  `[200,201]`, home `SYS$SYSDEVICE:[TESTER]`. "The review" added.
  Subtask 1 is done.
- **2026-12-06** — Subtask 2 done. `internal/rms/mountkind.go`:
  `MountKind` (`MountSystem`, the zero value, `MountGroup`,
  `MountShared`, `MountPrivate`) and `Ownership` (the kind, a group's
  number, a private volume's owner PID, defaulting to its job's master,
  and the jobs, each named by its master's PID), kept in each
  `mountedVolume`. `MountAs` and `MountMemoryAs` mount with an
  `Ownership`; `Mount` and `MountMemory` still make a system volume, so
  nothing that calls them changes. `Ownership` (the method) returns it,
  with `MountCount`. `Join` adds a job to a shared volume. `Leave` takes
  a job off a shared or private volume and dismounts it when no job is
  left: a last `Leave` with files open is refused unless forced, and one
  that leaves other jobs on the volume always succeeds (D.6).
  `MountsOf(job)` lists a job's shared and private volumes, for D.7.
  `Leave` does the dismount itself, so that a refused final dismount
  leaves the job on the volume rather than a volume with no job.
  Tests: `internal/rms/mountkind_test.go`.
- **2026-12-06** — Subtask 3 done. The grammar's MOUNT has `/SYSTEM`,
  `/GROUP`, and `/[NO]SHARE`, two of the three refused by a DISALLOW
  (`%DCL-E-BADQUALIFIERCOMBO`, the grammar's message for every DISALLOW;
  VMS's `%CLI-W-CONFLICT` is listed in DEVIATIONS.md). The gate's `MOUNT`
  rule became `MOUNT/SYSTEM` (SYSNAM) and `MOUNT/GROUP` (GRPNAM); a
  shared or private mount asks no rule, so "a rule for each kind" is
  two. `dclcmd/mountkind.go` chooses the kind (`MountQualifiers`; private
  by default when `Environment.Multiuser`, system otherwise, and always
  system before INITIALIZE/MEMORY), refuses a device allocated outside
  the caller's process tree (`SS$_DEVALLOC`, new in vmserrors) or
  mounted (`SS$_DEVMOUNT`), records the `Ownership`, and settles the
  device's allocation: a private volume's device is allocated to its
  owner in executive mode unless the caller's tree had allocated it,
  and any other kind's is deallocated if the caller's tree had. A
  MOUNT/SHARE of a shareable volume joins it (`joinShared`); its second
  parameter must name the volume's label or its container
  (`MountTable.ContainerPath`, `SameContainer`, new). A controller alone
  skips units allocated elsewhere (`ResolveUnit`). `corevms/volumes.go`
  gives dclcmd `JobMaster`, `UICGroup`, `InTreeOf`, and `Multiuser`.
  The logical name still goes in the system table (subtask 5), and
  DISMOUNT is unchanged (subtask 6). HELP MOUNT describes the kinds.
  Tests: `internal/multitest/mount_test.go` (each kind by two users and
  the operator, a subprocess's private mount, and a single-user
  session's default and `/NOSHARE`). The unconfirmed rules are in
  DEVIATIONS.md's Phase 148 entry.
- **2026-12-06** — Subtask 4 done. `Environment.VolumeReach`
  (`corevms/volumes.go`) is the rule: 0, `SS$_DEVALLOC` for another
  job's private volume (outside its owner's process tree), or
  `SS$_DEVNOTMOUNT` for a group volume of another group or a shared
  volume the caller's job hasn't mounted. `UseSession` gives it to the
  process's `rms.Session` as `VolumeReach`. In `rms`, every lookup of a
  volume for a process is `lookupVolume` (`reach.go`), `Session`'s or
  `Context`'s, which finds a refused volume not mounted: a Session's
  `NotMountedError` carries the refusal (`Refused`), and dclcmd's
  `notMountedFailure` shows `%SYSTEM-W-DEVALLOC` (a warning, as $SSDEF
  has it; subtask 3's severe was corrected) or `%SYSTEM-F-DEVNOTMOUNT`.
  An RMS service's status is `RMS$_DEV` with STV `SS$_DEVALLOC`, or
  `RMS$_DNR` with STV `SS$_DEVNOTMOUNT` (`refusedStatus`,
  `refusedSTV`, `failureSTV`). `TestNoUncheckedVolumes` holds every
  `Mounts.Lookup` in `rms` to `lookupVolume`, but for
  `DefaultOnVolume` (a host-or-volume decision). The disk driver's
  functions but IO$_DEACCESS ask the rule (`reachable`), as does
  LIB$FID_TO_NAME's lookup; `$ASSIGN` lets a subprocess, at any depth,
  assign a device its ancestor allocated. DCL's OPEN of a refused
  volume shows the bare status, as it does for an unmounted device.
  Tests: `TestVolumeReach` in `internal/multitest/mount_test.go`
  (DIRECTORY, OPEN, `$ASSIGN`, and `$OPEN`'s status and STV, by the
  owner, a subprocess, and another user, of private, shared, and group
  volumes).
- **2026-12-06** — Subtask 5 done. `volumeNameTable` (dclcmd's
  `mount.go`) chooses DISK$label's table from the volume's kind: the
  system table, the caller's group table (`Database.GroupTableName`),
  or the caller's job table (`JobTableName`), falling back to the
  system table for a process with none. A job joining a shared volume
  defines its own name in its job table. DISMOUNT deletes the name from
  the same table. The job's table rather than the process table the
  Dictionary names stays unconfirmed until the probe (D.5). HELP MOUNT
  says where the name goes. Tests: `TestVolumeNames` in
  `internal/multitest/mount_test.go`.
- **2026-12-06** — Subtask 6 done. `DismountCommand` follows the kind:
  a system volume asks the gate's `DISMOUNT/SYSTEM` (SYSNAM; the old
  `DISMOUNT` rule renamed), a group volume `DISMOUNT/GROUP` (GRPNAM)
  and the caller's group (`SS$_NOPRIV` otherwise), and either goes
  through `Dismount` as before. A shared or private volume goes through
  `leaveVolume`: another job's private volume is `SS$_DEVALLOC` (the
  operator's DISMOUNT too), a shared volume the caller's job hasn't
  mounted `SS$_DEVNOTMOUNT`; `MountTable.Leave` takes the job off and
  dismounts the volume when none is left, a refusal for files open
  coming only then; the caller's DISK$label name goes from its job's
  table; and a private volume's device is deallocated if MOUNT's
  allocation (executive mode) made it. A device with nothing mounted is
  `SS$_DEVNOTMOUNT` before any privilege is asked. HELP DISMOUNT
  describes the kinds. Tests: `TestDismountKinds` in
  `internal/multitest/mount_test.go`.
- **2026-12-06** — Subtask 7 done. `processRundown` calls
  `dismountJobVolumes` (`corevms/volumes.go`) after the process's
  files and channels are closed and before its devices are deallocated
  (the book's steps 7 and 8). A job's master leaves every shared or
  private volume of its job (`MountsOf`, `Leave` forced, so a file
  still open doesn't stop it); a subprocess leaves only a private
  volume it owns, one on a device it had allocated itself. A private
  volume's device loses MOUNT's allocation, and the DISK$label name
  goes from the job's table. Logout, a hang-up, STOP, and the idle
  timeout (a hang-up) all delete the process, so all take this path.
  Tests: `TestJobEndVolumes` in `internal/multitest/mount_test.go`
  (LOGOUT with a file open, a hang-up of a shared volume's last job,
  and the operator's STOP); the subprocess's case waits for ALLOCATE
  (subtask 8).
- **2026-12-06** — Subtask 8 done. `$ALLOC`'s and `$DALLOC`'s work is
  `allocateDevice` and `deallocateDevice` (`corevms/devices.go`), and
  DCL reaches it through `AllocateDevice`, `DeallocateDevice`, and
  `DeallocateAllDevices`, from supervisor mode. `$DALLOC` (and so
  DEALLOCATE) refuses a device with a volume mounted, `SS$_DEVMOUNT`
  (the book's 18.2.2; the status unconfirmed); `deallocateAll` skips
  one too, but at process deletion. `dclcmd/allocate.go` is ALLOCATE
  (a list of names tried in turn; a name with no unit is the first free
  device whose name begins with it, `AllocatableDevices`; `/GENERIC`;
  the logical name in the process table, supervisor mode, with
  `%DCL-I-SUPERSEDE`; `%DCL-I-ALLOC` unless `/NOLOG`; a device already
  the caller's reported again, `$STATUS` `SS$_DEVALRALLOC`) and
  DEALLOCATE (a device, or `/ALL`). The grammar has both verbs, and
  HELP has an entry for each. Tests: `TestAllocate` and
  `TestSubprocessAllocatedVolume` (subtask 7's subprocess case) in
  `internal/multitest/mount_test.go`; the multitest helper `wantAfter`
  now finds the commands in order.
- **2026-12-06** — Subtask 9 done. SHOW DEVICE's brief line puts
  " alloc" after an allocated device's status ("Mounted alloc",
  "Online alloc"), the status and the error count sharing their 22
  columns as before, and Mnt Cnt is `Ownership.MountCount`. /FULL of an
  allocated disk adds its owner (`showDiskOwner`: process name, UIC,
  PID), shown to any user. `$GETDVI`'s `DVI$_MOUNTCNT` is the mount
  count (`mountCount`), and DEVCHAR's `DEV$M_SHR` is clear for a
  private volume and set for any other mounted volume (`devChar`);
  `DVI$_PID` and DEV$M_ALL already followed the allocation. HELP SHOW
  DEVICES describes them. Tests: `TestShowDeviceKinds` in
  `internal/multitest/mount_test.go`. A full run of the suites once
  timed out in `internal/sshline` (a host-editor relay, Phase 147's,
  left waiting under load); it passed alone five times running.
- **2026-12-06** — Subtask 10 done. A RAM disk has an owner
  (`rms.MemoryOwner`: the username and the job), zero for a system
  disk. `DefineMemoryFor` holds a user's disks to a quota as well as the
  limit, counting every disk of the username, in any job, the disk
  being defined at its new size (`*MemoryQuotaError`); `MemoryOwnerOf`
  and `ReleaseMemoryOf` (the job's disks, dismounted if need be and
  freed) are new. In a multiuser system, DEFINE/DEVICE of an MD device
  without CMKRNL defines the user's disk (`dclcmd/ramdisk.go`): another
  job's disk, or a device allocated outside the caller's tree, is
  `%SYSTEM-W-DEVALLOC`, and redefining a system disk still needs CMKRNL.
  The disk's device is allocated to the job's master in *kernel* mode
  (`ramDiskAllocationMode`), so neither DEALLOCATE nor DISMOUNT (which
  undoes only MOUNT's executive-mode allocation) gives it up; a
  `/SHARE`, `/GROUP`, or `/SYSTEM` mount gives it up, as for any
  device, and the disk stays the job's: MOUNT of another job's disk is
  `%SYSTEM-W-DEVALLOC` (`mountRAMDisk`). Over the quota is
  `%VAX-E-RAMQUOTA` with `-VAX-I-RAMKEY` naming `vax.ramdisk.user`
  (default 65,536 blocks, `RAMDiskKeys`, so cmd/govax's audit checks
  it). The master's rundown releases the job's disks
  (`releaseJobRAMDisks` in `corevms/volumes.go`, after the job's
  volumes): one still mounted is dismounted for everyone, a system or
  group DISK$ name is deleted (a joining job's own name stays, naming
  an unmounted device), and the device record goes, so the unit can be
  defined again. HELP DEFINE /DEVICE and HELP CONFIGURATION KEYS
  describe it. Tests: `TestRAMDiskUserQuota` and `TestRAMDiskReleaseOf`
  (`internal/rms`), `TestUserRAMDisks` (`internal/multitest`).
- **2026-12-06** — Subtask 11's probe written: `testdata/vol148`
  (`vol148.com`, its batch job `vol148b.com` and subprocess
  `vol148s.com`, the exchange and copy-out scripts, and README.md with
  the steps). One login, so the other jobs are batch jobs as SYSTEM and
  as TESTER ([200,201]), each round waited for with SYNCHRONIZE: the
  private and shared volumes (round 1), the group and system ones
  (round 2), DISMOUNT of each kind, ALLOCATE and DEALLOCATE, a
  subprocess's reach of its parent's private volume and its own
  allocated one, and at the terminal LOGOUT with volumes mounted.
  Rehearsed on govax in a multiuser system (`internal/multitest`,
  system mode, a throwaway harness): all 93 cases ran. Two govax
  defects it showed are fixed: a session's procedure run with
  `/OUTPUT` wrote each message twice to the file and never to the
  terminal, because the session's terminal output is its SYS$OUTPUT,
  which the file names then (now its SYS$ERROR, `cliErrorOutput` and
  `Environment.PutError`; `TestSessionProcedureOutputMessages`); and
  `notMountedFailure` showed RMS's error text after
  `%SYSTEM-F-DEVNOTMOUNT` (a defect since Phase 23). The README lists
  what govax lacks for the replay: `F$GETDVI`'s TRANSCNT and LOGVOLNAM,
  DISMOUNT/ABORT, and `F$MESSAGE` of two govax-own statuses.
- **2026-12-06** — The probe's first VAX run stopped at case M04: VMS's
  MOUNT defaults to `/ASSIST`, so the refused second mount of the
  private volume sent an OPCOM request (`%MOUNT-I-OPRQST, device
  _SIMVAX$DUA2: is not available for mounting`) and waited for the
  operator, who was the console running the probe. Every MOUNT in the
  probe is now `/NOASSIST`, and govax's MOUNT accepts `/ASSIST` and
  `/NOASSIST`, changing nothing (it never asks an operator; HELP MOUNT
  says so). Before it stopped, the run answered M01 to M03: case M03,
  a second MOUNT/SHARE by the job that has the volume mounted,
  *succeeded* on VMS (`%MOUNT-I-MOUNTED` again), where govax says
  `%SYSTEM-F-DEVMOUNT`: for the replay to settle with the full log.
- **2026-12-06** — Subtask 11 done: the probe ran on the VAX (VMS 7.1,
  `testdata/vol148/vax/`), and A.9 records what it settled. The replay
  changed govax where VMS differed, marking each decision "(revised,
  A.9)". The mount count counts mounts (`rms.Ownership.Jobs` an entry a
  mount, `BaseGone` and `DropBase` for a system or group volume's own,
  `LeaveAll`, `SetOwner`); MOUNT/SHARE joins any volume but a private
  one. Only a private volume is kept from other jobs (`VolumeReach`),
  and SHARE privilege reaches it (`ruleShareDevice`, also `$ASSIGN`'s);
  RMS's refusal is `RMS$_DNR`, which DIRECTORY and OPEN show with
  OPENIN, and DIRECTORY of a device that doesn't exist is OPENIN with
  `RMS$_DEV`. MOUNT's refusals are VMS's `%MOUNT-F-DEVALLOC` and
  `%MOUNT-F-DEVMOUNT` (`vmserrors.MOUNT_DEVALLOC`, `MOUNT_DEVMOUNT`,
  facility 114, the `vmsdef` facility name added). DISMOUNT takes one
  mount, as A.9 says, with `%DISM-W-CANNOTDMT`, `%SYSTEM-F-NOSYSNAM`
  and `-NOGRPNAM` (the rules' statuses), and `/ABORT`. SYSTEM-F-DEVMOUNT
  and -DEVNOTMOUNT have VMS's text, without a device name. MOUNT,
  DISMOUNT, and DEALLOCATE leave SS$_NORMAL; ALLOCATE leaves CLI$_NORMAL
  but where its logical name is new (DefineLogicalName's SS$_NORMAL),
  as VMS 7.1 did. DISK$ names in the job and group tables are
  supervisor mode. A job's end leaves every mount it made; a
  subprocess's private volume passes to the master
  (`passVolumesToMaster`). `$GETDVI`: SHR always, REFCNT, TRANSCNT,
  LOGVOLNAM, a disk's PID and owner UIC; a disk MOUNT makes has VMS's
  DEVCHAR, and its type and media name by its size (`DiskTypeForBlocks`),
  so ALLOCATE/GENERIC RD53 finds it. SHOW DEVICE's transaction count is
  one and the open files; /FULL adds "deallocate on dismount", the mount
  status and count, and `%SYSTEM-W-DEVALLOC` for another job's device
  without SHARE. DEALLOCATE/ALL with a device is `%DCL-W-MAXPARM`. HELP
  MOUNT, DISMOUNT, DEALLOCATE, and SHOW DEVICES say so. The replay,
  `TestVol148Oracle`, runs VOL148.COM on a multiuser govax (built from
  the rehearsal) and compares every case's messages, statuses, CALL DVI
  lines, and DISK$ names with the VAX's log, then LOGOUT with a private
  and a shared volume mounted; one case differs, listed (M05). The
  multiuser tests that held the old guesses now hold A.9's answers.
- **2026-12-06** — Subtask 12 done, and with it the phase.
  USERS-GUIDE.md: MOUNT and DISMOUNT rewritten for the four kinds
  (a table of them, mounting again, dismounting, a job's end, and an
  example of two users sharing a RAM disk, run on govax), a new
  "ALLOCATE and DEALLOCATE", SHOW DEVICES' columns and /FULL, "RAM disks
  on a multiuser system", and `vax.ramdisk.user` in the RAM disk
  settings. VAX-VMS-INTERNALS.md: 9.2's "Volumes among users"
  (`rms.Ownership`, reach, allocation, refusals, DISMOUNT, the job's
  end), 8.1's MOUNT-made disks, `$GETDVI`'s new items, and SHARE's
  `$ASSIGN`, and 9.14's differences. HELP GOVAX MULTIUSER names the
  kinds; HELP MOUNT, DISMOUNT, ALLOCATE, DEALLOCATE, SHOW DEVICES, and
  DEFINE /DEVICE were brought up to date with the replay (subtask 11).
  DEVIATIONS.md's Phase 148 entry lists what remains. Writing the
  example found a user's RAM disk's DEALLOCATE refused with
  `%SYSTEM-F-NOPRIV` (its allocation is in kernel mode, Decision 10),
  which the guide states as "remains allocated after DISMOUNT".
- **2026-12-06** — The author's hands-on check, first pass, two
  findings. JONES's `MOUNT/SHARE MDA2: project:` was `%MOUNT-F-DEVMOUNT`:
  the colon makes `PROJECT:` another label (the Dictionary's format
  gives the label no colon, and VMS 7.1 answered a wrong label so,
  J13); right as it is. But a RAM disk's first mount took `OTHER:` as a
  new volume's label, and defined `DISK$OTHER:`: now such a label is
  `%VAX-E-RAMLABEL`, which asks for 1 to 12 letters, digits, `$`, `_`, or
  `-` (govax's choice; `validVolumeLabel`, `TestRAMDisk`). And JONES
  [300,301] listing `MDA5:[000000]` of SMITH's group volume was
  `-RMS-E-PRV`: a new volume's MFD is (RWED,RWED,RE,E), so another
  group's user may look up names in it but not list it, as VMS's
  INITIALIZE leaves it; the checklist was wrong, not govax. The author
  restarts the check on a fresh system with the corrected checklist.
- **2026-12-06** — `COPY NL: file`, found in the hands-on check
  (`%SYSTEM-F-DEVNOTMOUNT`: COPY looked NL: up as a volume), fixed at
  the author's request. COPY's input or output may be the null device:
  `COPY NL: file` makes an empty file, variable-length records with
  carriage-return carriage control (`rms.Session.CopyFromNull`), and
  `COPY file NL:` reads its input, checking read access, and throws it
  away (`CopyToNull`), with /LOG, /TEST, /CONFIRM, and /PROTECTION as
  any copy has them. `TestCopyNull` (`internal/dclcmd`); HELP COPY,
  USERS-GUIDE.md's COPY, and DEVIATIONS.md (the attributes unconfirmed).
- **2026-12-06** — The author's hands-on check, second pass, on a fresh
  system with the corrected checklist: "everything worked as expected"
  (private, shared, group, and system mounts by SMITH [200,201] and
  JONES [300,301] over SSH, and LOGOUT). Its one rough edge, by design
  until now: SMITH's logout released his RAM disk MDA2 while JONES had
  it mounted, leaving her DISK$PROJECT naming nothing. At the author's
  decision, Decision 10 is revised: a user's RAM disk still mounted when
  its owner's job ends stays (`rms` marks it ended) until its last mount
  goes, by DISMOUNT (`volumeGone`) or another job's end
  (`dismountJobVolumes`), counting against the owner's quota until
  then (`MountTable.ReleaseEndedMemory`). `TestRAMDiskReleaseOf` and
  `TestUserRAMDisks` hold the new rule; HELP DEFINE, USERS-GUIDE.md,
  VAX-VMS-INTERNALS.md 9.14, PLAN.md, and DEVIATIONS.md say so.
- **2026-12-06** — Found by the author on the way: SET PROMPT in a
  single-user session, a LOGIN.COM's say, changed the configuration's
  `vax.console.prompt`, where a multiuser session's changed its own
  prompt alone. At the author's request, SET PROMPT now changes the
  process's prompt alone everywhere (process 1's kept in
  `Interpreter.homePrompt`), and govax's own `/PERMANENT` writes the
  configuration too, with SYSPRV in either mode (`rulePermanentPrompt`,
  `CommandPrivilege("SET PROMPT/PERMANENT")`). `TestSetPrompt`
  (console) and `TestSessionStart` (a session's refusal) hold it; HELP
  SET PROMPT and CONFIGURATION, USERS-GUIDE.md, and CLAUDE.md's note on
  tests that change shared settings say so.

