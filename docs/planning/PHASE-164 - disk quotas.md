# Phase 164 — disk quotas

**Status:** planned 2026-12-11, from the author's request below. Part A
(the survey), Part B (decisions), and Part C (subtasks) written
2026-12-11, and confirmed by the author the same day. The probe (subtask
2) is prepared and waits for the author's simh run; its answers (subtask
3) may change Part B. "Where things stand", after the progress
log, is the follow-up list.

The author's request (2026-12-11): a new phase, "disk quotas". It
implements ODS-2's QUOTA.SYS file and disk quotas as VMS has them. The
quota file must have VMS's format, and govax must track and enforce
disk usage on volumes that have one. Add the SYSMAN utility and its
commands for managing disk quotas on devices. Start with a phase
document laying out the plan, with a full survey as subtask 1, and a
probe of the simh VMS system as needed.

## Goal

A volume with `[000000]QUOTA.SYS;1` has disk quotas, as on VMS. Each
UIC (or resource identifier) that owns files on it has an entry giving
its usage, its permanent quota, and its overdraft. govax keeps the
usage as files are created, extended, truncated, deleted, and given to
another owner, and refuses an allocation over the limit with
`SS$_EXDISKQUOTA`. The quota file has VMS's format, byte for byte, so
VMS can read and enforce a quota file govax wrote, and govax can read
and enforce one VMS wrote. SYSMAN's DISKQUOTA commands (CREATE, ADD,
MODIFY, REMOVE/DELETE, SHOW, ENABLE, DISABLE, REBUILD) manage it. Along
with these come SHOW QUOTA, MOUNT's `/QUOTA` and `/NOQUOTA`, the file
system's `IO$_ACPCONTROL` quota functions for VAX programs, and
ANALYZE/DISK_STRUCTURE's quota stages (2 and 7, INCQUOTA), which today
only report OPENQUOTA.

## Part A — the survey (2026-12-11)

### A.1 The references

- *HP OpenVMS System Management Utilities Reference Manual: M–Z*
  (`~/Documents/Technical Doc/VMS/VMS SYSAdmin II.pdf`), chapter 7,
  SYSMAN: the utility's description, its usage summary (`RUN
  SYS$SYSTEM:SYSMAN`, the `SYSMAN>` prompt, EXIT or Ctrl/Z, OPER
  required, SYSMANINI), table 7–1 (every command), and the nine
  DISKQUOTA commands, each with its access rule, qualifiers, and
  example (A.2).
- The same manual's *A–L* volume (`VMS SYSAdmin I.pdf`), appendix D:
  ANALYZE/DISK_STRUCTURE's stage 2 (QUOTA.SYS read into memory and a
  new one begun) and stage 7 (each UIC's usage compared, INCQUOTA, the
  file corrected with /REPAIR), with an annotated run's three INCQUOTA
  lines. Chapter 3 says a scan needs write access to QUOTA.SYS "only if
  the volume is running disk quotas".
- *OpenVMS DCL Dictionary* 7.3-1 (`OVMS_731_dcl_dictionary-*.txt`):
  SHOW QUOTA (`/DISK`, `/USER`, three examples with exact texts);
  MOUNT's `/QUOTA` (the default) and `/NOQUOTA` (VOLPRO or the
  volume's owner), `/CACHE=QUOTA[=n]`/`NOQUOTA`, and the rebuild
  (`REBLDREQD`, "diskquota usage stale"); EXQUOTA, "may exceed disk
  quota"; SHOW DEVICES/FILES/SYSTEM, which lists QUOTA.SYS among the
  files the system has open.
- *HP OpenVMS I/O User's Reference Manual* (OpenVMS 8.3, AA-PV6SG-TK,
  from the same archived set as Phase 163's messages manuals,
  `https://www.digiater.nl/openvms/doc/alpha-v8.3/83final/aa_pv6sg_tk/aa_pv6sg_tk.PDF`;
  not committed; used with the author's leave, 2026-12-11). Chapter 1, the ACP-QIO interface, section 1.6.8.4,
  "Disk Quotas", has the quota file's place (the MFD of relative volume
  1, `QUOTA.SYS;1`), the six `IO$_ACPCONTROL` functions (A.3), the
  wildcard and modify flags, `FIB$L_WCC` as the search context, the P2,
  P3, and P4 arguments, and Figure 1-7, the **quota file transfer
  block**, "the same format as a record in the quota file":

  ```
  DQF$L_FLAGS       flags longword
  DQF$L_UIC         user identification code
  DQF$L_USAGE       current usage
  DQF$L_PERMQUOTA   permanent quota
  DQF$L_OVERDRAFT   overdraft limit
  (reserved for future use)
  ```

  Section 1.6.8.3 has `FIB$C_LOCK_VOL` and `FIB$C_UNLK_VOL`, which a
  usage change needs. Appendix A lists the quota returns:
  `SS$_BADQFILE`, `DUPDSKQUOTA`, `EXDISKQUOTA`, `NODISKQUOTA`,
  `OVRDSKQUOTA`, `QFACTIVE`, `QFNOTACT`.
- *OpenVMS System Messages and Recovery Procedures Reference Manual*,
  A–L and M–Z (8.3's archived set, as Phase 163 used): SYSTEM's
  EXDISKQUOTA, OVRDSKQUOTA, QFACTIVE, QFNOTACT, BADQFILE, NODISKQUOTA,
  DUPDSKQUOTA; MOUNT's QUOTAFNF ("quota file not found on volume") and
  QUOTAFAIL ("failed to activate quota file; volume locked"); SYSMAN's
  (facility SMI) INVOVERQUOTA, INVPERMQUOTA, INVUIC, DQCLUS, NOOPER,
  INVDEVICE, ENV, OUTPUT; BACKUP's QUOTAFILE ("quota file is too small
  - use DISKQUOTA to rebuild"); the rebuild's ACCQFILE and QUOTARERR;
  ANALDISK's INCQUOTA and OPENQUOTA.
- *OpenVMS VAX Guide to System Security* (6.0), 4.8.4 and 5.4.2.5:
  disk space is charged to the file's **owner**; a file owned by a
  general identifier with the Resource attribute is charged to that
  identifier; creation needs "sufficient disk quota (assuming quotas
  are enabled)"; the rules for changing a file's owner.
- *VAX/VMS Internals and Data Structures*: DISKQUOTA.EXE in its list of
  images (the old Disk Quota utility, before SYSMAN), and the quota
  cache's PMS counters. Nothing on the file's records.
- The author's web summary (2026-12-11): one record per UIC, **sixteen
  records to a 512-byte block** (so 32 bytes a record: Figure 1-7's
  five longwords and three reserved), [0,0] the template for the
  defaults, usage counted "including index file overhead" (the file
  headers; the probe will say). The author suggests confirming the
  format from a real QUOTA.SYS, which the probe does (A.6).
- `vmsdef`'s generated tables (from the licensed definition files,
  through `internal/vmsdef/gen`) have `FIB$C_EXA_QUOTA` (12),
  `FIB$L_CNTRLVAL`, `FIB$L_WCC`, `IO$_ACPCONTROL`, the SS$ and
  `RMS$_OVRDSKQUOTA` values, and `PRV$V_EXQUOTA`. They lack
  `FIB$W_CNTRLFUNC`'s other quota codes, the `FIB$V_ALL_MEM`,
  `ALL_GRP`, `MOD_PERM`, `MOD_OVER`, and `MOD_USE` bits, and `DQF$`:
  the generator adds them (subtask 4).

### A.2 What VMS does

**The quota file.** At most one per volume (or volume set), always
`[000000]QUOTA.SYS;1`, an ordinary file in the MFD, not one of the nine
reserved file numbers. It has one 32-byte record per owner. [0,0]'s
record holds the defaults that ADD and REBUILD give a new entry; it
can't be removed. While quotas are on, the file system holds the file
open itself, with no ACP channel (SHOW DEVICES/FILES/SYSTEM lists it).

**Enabling.** MOUNT turns quotas on whenever the volume has a quota
file. It doesn't need `/QUOTA`, the default, unless `/NOQUOTA` is given
(VOLPRO or the volume's owner). `/QUOTA` with no quota file is MOUNT's
QUOTAFNF; a quota file that can't be enabled is QUOTAFAIL, with the
volume locked against allocation. DISKQUOTA DISABLE turns quotas off
until the next mount, and DISABLE then DELETE QUOTA.SYS turns them off
for good. After a quota file has been off, or was made on a volume
that already had files, the usage is stale until DISKQUOTA REBUILD.

**Charging.** Space is charged to the file's owner (a UIC, or a general
identifier with the Resource attribute). Creating or extending a file
over the owner's quota fails with EXDISKQUOTA ("disk quota exceeded")
"while attempting to create or extend a file". The overdraft is a
margin above the permanent quota, for "an absolute limit of" quota plus
overdraft (DISKQUOTA ADD's example). The manuals don't say when the
margin may be used. A user whose usage is over the quota "can still log
in and out, but cannot create files" (MODIFY), and with no entry at all
"any attempt to create or extend files will fail" (REMOVE). EXQUOTA
lets a process exceed its quota. SHOW QUOTA shows usage over the quota
as `n OVERDRAWN`.

**The file system's functions** (`IO$_ACPCONTROL`, `FIB$W_CNTRLFUNC`):

| Function | What it does | Access |
| -------- | ------------ | ------ |
| `FIB$C_ENA_QUOTA` | enable: the quota file named by `FIB$W_FID`, or looked up by name in `FIB$W_DID` (4,4,0, "QUOTA.SYS;1") | system UIC, SYSPRV, or the volume's owner |
| `FIB$C_DSA_QUOTA` | disable: the file deaccessed, enforcement off | the same |
| `FIB$C_ADD_QUOTA` | add the P2 block's entry | write to the quota file |
| `FIB$C_EXA_QUOTA` | examine the P2 block's UIC's entry into P4, its length in P3; `FIB$V_ALL_MEM`, `ALL_GRP` in `FIB$L_CNTRLVAL` for wildcards, `FIB$L_WCC` the context (0 to start) | read to the quota file, for an entry not the caller's |
| `FIB$C_MOD_QUOTA` | modify per `FIB$V_MOD_PERM`, `MOD_OVER`, `MOD_USE` (usage only with the volume locked, `FIB$C_LOCK_VOL`); wildcards as EXA; the result in P3/P4 | write to the quota file |
| `FIB$C_REM_QUOTA` | remove the entry; wildcards as EXA; the removed entry in P3/P4 | write to the quota file |

**SYSMAN** (chapter 7). `RUN SYS$SYSTEM:SYSMAN`, the prompt `SYSMAN>`,
and DCL's syntax for its commands; it needs OPER (NOOPER otherwise). It
manages a "management environment", by default the local node, and
runs its commands on each node in it (`SET ENVIRONMENT/NODE`,
`/CLUSTER`). `DO` runs a DCL command on each node, its output headed
`%SYSMAN-I-OUTPUT, command execution on node X`. `SET PROFILE` sets
the default device, directory, and privileges SYSMAN's commands use.
SYSMANINI (default `SYS$LOGIN:SYSMANINI.INI`) is read at startup.
Besides DISKQUOTA it has ALF, CLASS_SCHEDULE, CONFIGURATION, LICENSE,
PARAMETERS, STARTUP, SYS_LOADABLE, SHUTDOWN NODE, and on Alpha, IO and
the rest.

The DISKQUOTA commands, each with `/DEVICE=device` (default: SET
PROFILE's device, else the current default device):

| Command | What it does | Access |
| ------- | ------------ | ------ |
| `CREATE` | creates and enables the quota file on a volume without one | W to the MFD, and SYSPRV, a system UIC, or the volume's owner |
| `ADD owner [/PERMQUOTA=n] [/OVERDRAFT=n]` | an entry, usage 0, defaults from [0,0]; the file must exist and be enabled | W to the quota file |
| `MODIFY owner [/PERMQUOTA=n] [/OVERDRAFT=n]` | changes an entry; a quota below the usage gets a warning first | W to the quota file |
| `REMOVE owner` (`DELETE` is the same) | removes an entry; [0,0] can't be removed | W to the quota file |
| `SHOW owner [/OUTPUT[=file]]` | quotas, overdrafts, usage; `owner` may be `*`, `[g,*]`; /OUTPUT defaults to SYSMAN.LIS | none for one's own entry; R to the quota file otherwise |
| `ENABLE` | resumes enforcement | SYSPRV, a system UIC, or the volume's owner |
| `DISABLE` | suspends it until the next mount | the same |
| `REBUILD` | recounts every owner's usage from the headers, adds missing entries with [0,0]'s defaults; the volume frozen meanwhile | W to the quota file, and SYSPRV, a system UIC, or the volume's owner |

`owner` is a UIC (numeric or named) or a rights identifier.

**SHOW QUOTA** `[/DISK[=device]] [/USER=uic]`: the default device and
the current user by default. R to the quota file for another user's
entry. Its display (the DCL Dictionary's examples):

```
User [360,010] has 2780 blocks used, 7220 available,
of 10000 authorized and permitted overdraft of 500 blocks on DISK$
```

```
User [360,111] has 27305 blocks used, 2305 OVERDRAWN,
of 25000 authorized and permitted overdraft of 4000 blocks on DISK$
```

`%SYSTEM-F-NODISKQUOTA` for no entry and `%SYSTEM-F-QFNOTACT` for a
volume without quotas (SYSMAN's DISABLE example). The examples' indent
and `DISK$` (the volume's logical name? its label?) are probe
questions.

**ANALYZE/DISK_STRUCTURE.** Stage 2 reads QUOTA.SYS and begins a new
count; stage 3 adds each file's blocks to its owner's count; stage 7
compares, reports `%ANALDISK-I-INCQUOTA, QUOTA.SYS indicates n blocks
used, actual use is n blocks for [uic]` for each owner that differs,
and with /REPAIR corrects the file (stage 8). The manual's run gives
INCQUOTA for an owner with no entry ("indicates 0 blocks").

**Caching** (VMS's, not needed by govax). MOUNT's quota cache, and the
rebuild after a crash with a cache in use ("diskquota usage stale").

### A.3 What govax has

- **No quotas anywhere.** USERS-GUIDE.md says so twice (822, 1824),
  DEVIATIONS.md's Phase 147 entry logs it ("No disk quotas", the
  security review), and ANALYZE/DISK_STRUCTURE's stage 2 reports
  OPENQUOTA on every volume (`internal/anldisk/stage1.go`).
- **Allocation goes through ods2.** Every allocation and free on a
  volume is one of ods2's write paths: `CreateHeader` (a header slot),
  `volume.Extend` (blocks; `allocateExtents`), `Truncate`,
  `freeFileStorage` (under `DeleteFile`, `DeleteHeader`,
  `PurgeVersions`), and `CreateDirectory`. govax reaches them from
  about thirty call sites in `internal/rms` (create, copy, convert,
  extend, auto extend, close's truncate, restore, the ACP's create and
  modify, purge, erase, delete). Each header records its owner
  (`FH2$L_FILEOWNER`).
- **ods2 knows nothing of QUOTA.SYS.** Its INITIALIZE makes the nine
  reserved files, as VMS's does. No volume govax has made or mounted
  has a quota file.
- **Owners and identifiers.** `internal/security` has general
  identifiers with the Resource attribute (`HoldsAsResource`) and the
  rules for changing an owner (`check.go`). `uaf` and `authorize` keep
  identifiers. EXQUOTA is a known privilege (`PRV$V_EXQUOTA`).
- **MOUNT** (`dclcmd/mount.go`, `rms/mount.go`, `mountkind.go`) has
  no `/QUOTA`, `/NOQUOTA`, or `/CACHE`. A mount's state (kind, owner,
  write lock) lives in rms's mount table.
- **The disk driver** (`corevms/diskdriver.go`) does `IO$_ACCESS`,
  `CREATE`, `DELETE`, `MODIFY`, `DEACCESS`, and the virtual reads and
  writes; it has no `IO$_ACPCONTROL`.
- **Utilities in Go with a prompt**: AUTHORIZE (`internal/authorize`,
  run by `dclshell/authorize.go` for the AUTHORIZE verb and for RUN and
  MCR of `SYS$SYSTEM:AUTHORIZE`, `dclshell/sysimage.go`), with its own
  grammar and HELP library. That is the pattern SYSMAN follows (B.6).
- **One thing at a time.** A command done in Go runs while no process
  steps (VAX-VMS-INTERNALS.md, the system loop), so a REBUILD "freezes"
  the volume by running, and govax needs no lock between the usage it
  reads and the one it writes.
- **The RAM disk's quota** (Phase 148) is `vax.ramdisk.user`, a
  configuration key that limits how big a RAM disk a user may make. It
  isn't a disk quota. A RAM disk is an ODS-2 volume, so it can have a
  quota file like any other.
- **Messages.** The SYSTEM messages are in `messages_generated.go`.
  MOUNT's, SMI's, and the old DISKQUOTA facility's aren't in govax.

### A.4 Where govax may differ, by necessity or by choice

- **No caching.** govax writes QUOTA.SYS after each change, as it
  flushes the bitmaps after each operation (Phase 163's A.3). There is
  no cache to lose in a crash and nothing for MOUNT to rebuild.
  `/CACHE=QUOTA` has nothing to do (B.9).
- **One node.** SYSMAN's environment is always the local node: `SET
  ENVIRONMENT/NODE` naming another node, and `/CLUSTER`, have nowhere
  to go (B.6).
- **One volume, one device.** There are no volume sets, so the quota
  file is always on the volume itself.
- **Host files have no quotas.** A file in a host directory (`vax.host.*`,
  `HOST$`) is the host's.

### A.5 Messages to be added

The SMI facility (SYSMAN) and MOUNT's quota messages, as tables in
`vmsdef` like ANALDISK's. Their texts come from the messages manual.
The probe gives their severities and, where `$STATUS` shows one, their
numbers. The SYSTEM facility's quota messages are in govax already.

### A.6 What the references leave open (the probe)

The probe (subtask 2) runs on the author's simh VAX, VMS 7.1, as a
ttprobe script. It uses a scratch volume VMS initializes itself on RQ1,
so that the quota file and every count are VMS's own, plus a TESTER
batch job ([200,201], no privileges) for a user held to a quota.

1. **The file's bytes.** After `DISKQUOTA CREATE`, `MODIFY [0,0]`, and
   a few `ADD`s, `DUMP/HEADER` and `DUMP` of QUOTA.SYS (DUMP/BLOCK of
   its LBNs if VMS won't open the file while it's enabled), to check:
   the record size (32?); `DQF$L_FLAGS`'s bits (`DQF$V_ACTIVE` for an
   entry in use?); what the reserved longwords hold; the record order
   (the order added? sorted? hashed?); what a removed entry leaves (a
   hole that ADD reuses?); [0,0]'s place and what CREATE writes in it;
   the file's record format, attributes, protection, owner, file
   number, size as created, and how it grows; and whether ADD of an
   existing owner fails with DUPDSKQUOTA.
2. **What counts as usage.** For files of known allocation, and after
   REBUILD, does an owner's usage include each file's header, its
   extension headers, and its directory files? Is it the allocation or
   the end of file? Is the quota file charged, and to whom ([1,1]?
   [0,0]?)? Are the reserved files charged?
3. **The limit.** As TESTER with a quota of n and an overdraft of m:
   does creating a file whose allocation passes n fail, or only one
   that passes n+m? Does extending an open file (a DCL `OPEN/APPEND`
   loop, COPY of a file bigger than the room left) use the overdraft
   when creating doesn't? Is a failed create's or extend's RMS status
   `RMS$_CRE` or `RMS$_EXT`, with `SS$_EXDISKQUOTA` as its STV, and
   which message does DCL show? With no entry, does create fail with
   `EXDISKQUOTA` or `NODISKQUOTA`? Does EXQUOTA let SYSTEM past the
   limit, its usage still counted? Is a system UIC exempt?
4. **Change of owner.** `SET FILE/OWNER_UIC`: is the usage moved, and
   does it fail if the new owner has no room or no entry? Does `COPY`
   or `RENAME` across directories change anything?
5. **SYSMAN's own words.** Each DISKQUOTA command's messages, as typed
   and in error: no quota file (QFNOTACT? SMI's?), a second CREATE
   (QFACTIVE?), removing [0,0], an invalid UIC, ADD of an owner that
   has an entry, a quota below the usage (MODIFY's warning text), each
   command without privilege (TESTER), `SHOW *`'s and `SHOW [g,*]`'s
   layout (columns, headings, identifiers shown by name), `/OUTPUT`,
   ENABLE and DISABLE when already so. Whether CREATE prints anything,
   and whether SYSMAN without OPER gives NOOPER.
6. **SYSMAN's frame.** The banner (if any), `SHOW ENVIRONMENT`, `SHOW
   PROFILE`, `SET PROFILE/DEFAULT`, `/PRIVILEGES`, `DO` (its OUTPUT
   heading on a one-node system), `HELP`'s top-level topics, an unknown
   command, `EXIT`, and Ctrl/Z. Whether `SYS$SYSTEM:DISKQUOTA.EXE` (the
   old utility) still exists on VMS 7.1 VAX.
7. **SHOW QUOTA's text:** its indent, the device it names (`DISK$`
   in the manual), each of the three cases, `/USER` by name and by
   identifier, TESTER asking for another user's entry.
8. **MOUNT:** `/QUOTA` and `/NOQUOTA` on a volume with and without a
   quota file (QUOTAFNF), `/NOQUOTA` without VOLPRO; whether a volume
   with QUOTA.SYS has quotas on after a plain MOUNT; whether DISMOUNT
   and a MOUNT turn a disabled file back on; `SHOW DEVICE/FULL` and
   `SHOW DEVICE/FILES/SYSTEM` with quotas on.
9. **ANALYZE/DISK_STRUCTURE** with a quota file: no OPENQUOTA; INCQUOTA
   after a usage made wrong (DISKQUOTA DISABLE, files made, ENABLE
   without REBUILD), its order and severity; /REPAIR's correction; an
   owner with files and no entry.
10. **`IO$_ACPCONTROL`**, from a small MACRO program (constants from
    subtask 4's generated tables): EXA of one entry and a wildcard walk
    (P3's length, what WCC holds, the status at the end, `SS$_NOMOREFILES`?),
    ADD, MOD with each flag, MOD_USE without the volume locked, REM,
    ENA, and DSA, each IOSB.
11. **A govax-made quota file on VMS** (the second round, subtask 10):
    a volume govax gave a quota file and charged, mounted on VMS: SHOW
    QUOTA, SYSMAN's SHOW, ANALYZE/DISK_STRUCTURE (no INCQUOTA), and
    REBUILD changing nothing.

## Part B — decisions

1. **The quota file is VMS's**: `[000000]QUOTA.SYS;1`, 32-byte records
   of Figure 1-7's layout (`DQF$L_FLAGS`, `UIC`, `USAGE`, `PERMQUOTA`,
   `OVERDRAFT`, three reserved longwords), and the file's attributes,
   order, flags, and growth as the probe's dump shows (A.6's question
   1). Until the probe runs, the record size, the active flag (bit 0),
   and [0,0] as the first record are unconfirmed. A file govax writes
   must pass VMS's checks (the second round). A file VMS wrote, govax
   reads.
2. **The format lives in ods2, beside the rest of ODS-2's structures**:
   `ondisk` decodes and encodes a record, and a `volume` type opens a
   volume's quota file and does what the six `IO$_ACPCONTROL` functions
   do (create, enable, disable, add, examine with wildcards and a
   context, modify by flags, remove, rebuild from the headers). ods2 is
   tagged and pinned as CLAUDE.md says. `internal/rms` stays the only
   govax package that reaches a volume through ods2.
3. **Charging is in ods2's write paths, enforcement in rms.** ods2's
   allocation paths (`CreateHeader`, `Extend`, `Truncate`,
   `freeFileStorage`, `CreateDirectory`, and an owner change through
   `UpdateHeader`) report each change in an owner's blocks to a hook
   the device holds while its quotas are on. No path can then allocate
   uncharged, however many rms call sites reach it. rms supplies the
   hook. It decides with the credentials of the operation it is
   carrying out (EXQUOTA, the overdraft rule) and can refuse a charge,
   in which case ods2 allocates nothing. Subtask 5 settles how the
   requester reaches the hook: a field rms sets around each operation
   (enough, since the machine runs one operation at a time) or a
   parameter ods2's paths take. A test in the spirit of
   `TestNoUncheckedAccess` holds every allocation path to the hook.
4. **What's charged, and when the limit holds, are the probe's**
   (questions 2 and 3). Until then the plan is: a file's allocated
   blocks plus one block for each of its headers, charged to its owner
   (a UIC, or a general identifier with the Resource attribute). A
   create or an extend that would take the usage past the permanent
   quota fails, unless it is the extend of a file already open (then
   past quota plus overdraft). EXQUOTA lets the operation through and
   still counts the blocks. An owner with no entry can't allocate.
   Failures are `SS$_EXDISKQUOTA`, an RMS operation's STV under its
   `RMS$_CRE` or `RMS$_EXT`. Each of these is unconfirmed until the
   probe.
5. **Quotas are a mounted volume's state, as on VMS.** MOUNT turns
   them on when the volume has a quota file, unless `/NOQUOTA` is given
   (VOLPRO or the volume's owner). `/QUOTA` with no file is QUOTAFNF.
   DISKQUOTA ENABLE and DISABLE change only the mount. The mount table
   keeps the state, and SHOW DEVICE shows it as the probe shows VMS's.
   QUOTA.SYS is held open by the system while quotas are on, so DELETE
   of it while enabled behaves as on VMS (the probe).
6. **SYSMAN is a Go utility like AUTHORIZE**: `internal/sysman`, with
   its grammar (`sysman.dcl` in `bootdata`) and help library, run by
   `RUN SYS$SYSTEM:SYSMAN` and `MCR SYSMAN` as AUTHORIZE is. It needs
   OPER and reads SYSMANINI. It has the DISKQUOTA commands, and the
   frame a DISKQUOTA session needs: EXIT, HELP, `@`, DO (the command
   run by the process's DCL in a subprocess, its output headed by
   OUTPUT for the local node), SET and SHOW ENVIRONMENT (the local node
   only; another node is an error, from the probe or the manual), SET
   and SHOW PROFILE (`/DEFAULT`, `/PRIVILEGES`), SPAWN, and ATTACH.
   SYSMAN's other command groups (ALF, CLASS_SCHEDULE, CONFIGURATION,
   LICENSE, PARAMETERS, STARTUP, SYS_LOADABLE, SHUTDOWN NODE) are left
   for later: SYSMAN refuses them as it refuses a command it doesn't
   know, and "Where things stand" lists them. The DISKQUOTA commands
   call the same rms API the ACP functions use (Decision 7), so SYSMAN
   and a VAX program can't disagree. *(A PL/I SYSMAN over
   `IO$_ACPCONTROL`, as TYPE and WHAT are, is the alternative. It is
   rejected because SYSMAN's frame (environments, DO, profiles) is
   mostly process machinery Go already has. The author confirmed Go,
   and this scope, 2026-12-11.)*
7. **`IO$_ACPCONTROL`'s quota functions** in the disk driver, over
   rms's quota API: ENA, DSA, ADD, EXA, MOD, and REM, with
   `FIB$V_ALL_MEM`, `ALL_GRP`, `MOD_*`, `FIB$L_WCC`, P2–P4, and the
   access rules of A.2's table. `FIB$C_LOCK_VOL` and `UNLK_VOL` are
   added too (MOD_USE needs them; govax's lock is a mount state that
   refuses allocation). The constants come from the generator.
8. **SHOW QUOTA** in CONSOLE.DCL and `dclcmd`, its text the probe's.
9. **No quota cache.** QUOTA.SYS is written after each change (A.4).
   `/CACHE=QUOTA` isn't added unless MOUNT's `/CACHE` comes for other
   reasons. REBLDREQD never happens.
10. **ANALYZE/DISK_STRUCTURE's stages 2 and 7**: a volume with a quota
    file gives no OPENQUOTA; stage 3's counts (by Decision 4's rule) are
    held to the file (INCQUOTA, in owner order as the probe shows);
    /REPAIR corrects it through the quota API; `govax analyze
    --disk-structure` does the same for an unmounted container.
11. **Messages**: SMI's and MOUNT's quota messages as `vmsdef` tables
    (A.5), with condition values from the probe where `$STATUS` gives
    them and govax's own otherwise, counted down from the top of the
    facility's range as BACKUP's and ANALDISK's were (unconfirmed).
12. **No volume gets quotas unasked.** INITIALIZE makes no quota file,
    as on VMS, and the system volume has none. The manual advises
    against quotas on the system disk unless users create files there.
    The author may create one with SYSMAN.
13. **Not done**: volume sets, quota caching, SYSMAN's other command
    groups and remote nodes, the old DISKQUOTA.EXE (unless the probe
    finds VMS 7.1 still has it), and BACKUP's QUOTAFILE (BACKUP copies
    QUOTA.SYS as a file; a restore's files are charged as any others).

## Part C — subtasks

1. The plan: this survey, decisions, and subtasks; PLAN.md's index
   (done 2026-12-11).
2. **The probe, round 1**, `testdata/dq164`: a ttprobe script (written
   by `genscript.py`, as Phase 163's was) that initializes a scratch
   volume on RQ1, then asks A.6's questions 1 to 9 at the console and
   in TESTER batch jobs, with a README. Question 10 waits for subtask
   4's constants and runs in round 2. **Needs the author's simh run.**
   (Prepared 2026-12-11.)
3. **The probe's answers**: A.6 settled in a new A.7, Part B adjusted,
   VMS's QUOTA.SYS bytes kept as a fixture.
4. **QUOTA.SYS in ods2**: the record in `ondisk`, the quota file in
   `volume` (create, open, the entry operations with wildcards and
   context, rebuild from the headers), tests against the probe's
   bytes; ods2 tagged and pinned. The generator's missing constants
   (`FIB$C_*_QUOTA`, `FIB$V_ALL_*`, `FIB$V_MOD_*`, `FIB$C_LOCK_VOL`,
   `UNLK_VOL`, `DQF$`).
5. **Charging and enforcement**: ods2's hook in every allocation path,
   rms's policy (Decision 4 as the probe left it), the quota state per
   mount, MOUNT's `/QUOTA` and `/NOQUOTA`, QUOTAFNF, the RMS statuses,
   the owner change, and the test that every path charges. Tests that
   fill a quota through each kind of operation (create, COPY, extend,
   append, CONVERT, BACKUP's restore, the ACP's create and modify).
6. **SHOW QUOTA**, and the SMI and MOUNT messages in vmsdef.
7. **SYSMAN**: the utility, its grammar and HELP, the frame (Decision
   6), and the DISKQUOTA commands over rms's quota API, each with its
   access rule; oracle tests on the probe's logs.
8. **`IO$_ACPCONTROL`**: the six quota functions and LOCK_VOL/UNLK_VOL
   in the disk driver, with tests from a MACRO program.
9. **ANALYZE/DISK_STRUCTURE**: stages 2 and 7, INCQUOTA, /REPAIR's
   correction, the host command; `damage` gains a quota file's errors.
10. **The probe, round 2**: A.6's question 10 (the MACRO program) and
    question 11 (a govax-made quota volume on VMS); oracle tests
    replaying both rounds.
11. **Docs**: USERS-GUIDE.md (SYSMAN, SHOW QUOTA, MOUNT, the "no disk
    quotas" lines replaced), HELP SYSMAN, HELP SHOW QUOTA, HELP MOUNT,
    VAX-VMS-INTERNALS.md (how a volume charges its owners),
    DEVIATIONS.md (the Phase 147 entry's "No disk quotas" resolved),
    PLAN.md's summary, CLAUDE.md.

## Progress log

### 2026-12-11

- Subtask 1: the survey (Part A), from the system management manual's
  SYSMAN chapter and ANALYZE appendix, the DCL Dictionary, the I/O
  User's Reference Manual's ACP-QIO quota functions and transfer
  block, the messages manuals, the security guide's charging rules,
  the author's summary of the file's layout, and a look at what govax
  has (ods2's write paths, rms's call sites, MOUNT, the disk driver,
  AUTHORIZE's pattern). The decisions and subtasks. The I/O User's
  Reference Manual is HP's (the 8.3 archive Phase 163's messages
  manuals came from); it is used under the same leave, which the
  author is asked to confirm.
- The author confirmed the plan (2026-12-11): the I/O User's Reference
  Manual may be used, SYSMAN is Go like AUTHORIZE, and SYSMAN's scope
  is Decision 6's (DISKQUOTA and the frame around it).
- Subtask 2, prepared: `testdata/dq164`. `genscript.py` writes
  `dq164.script` (12 cases), for Phase 143's driver with `--ctrl-e`.
  A blank RX33 container is attached to RQ1 and initialized by VMS, so
  every count and every byte of QUOTA.SYS is VMS's own. Directories
  and FDL files (sequential files of 5, 20, 90, and 100 blocks, FILE
  ALLOCATION, cluster 1 so allocations are exact) are made before the
  quota file. The cases ask A.6's questions 1 to 9:
  - SYSMAN's frame and every DISKQUOTA command before the file exists
    (M1A).
  - CREATE, [0,0], REBUILD, and the file dumped (M2A).
  - Entries added, changed, and removed, each command also in error,
    SHOW's forms, and dumps with quotas on and off, to see where a
    removed entry goes (M3A).
  - What a directory, a header, a file, a truncation, and an owner
    change are charged, and EXQUOTA (U4A).
  - TESTER's limit in a batch job: a create that crosses the quota but
    not the overdraft, then an open file appended until VMS refuses
    (U5A).
  - MODIFY below the usage and SHOW QUOTA's OVERDRAWN (U6A).
  - Stale usage, ANALYZE/DISK_STRUCTURE's INCQUOTA and /REPAIR, and
    REBUILD (R7A).
  - Final dumps (F8A).
  - MOUNT /QUOTA and /NOQUOTA, SHOW QUOTA's forms, and DELETE of
    QUOTA.SYS while quotas are on, after a host copy of the container
    by simh's `!` (T9A).

  A resource identifier, DQ164ID, is made with AUTHORIZE for the run
  and removed at its end. Steps where SYSMAN might ask something type a
  Return after 20 seconds. The script parses with the driver; it hasn't
  run.

- Subtask 2, the first pass (the author's run, 2026-12-11,
  `testdata/dq164/vax/dq164.raw`). M3A stopped at a `_UIC:` prompt the
  script didn't answer, which lost M3A's end and all of U4A. U5A never
  reached TESTER's limit: REBUILD had already given TESTER [0,0]'s
  1000/100, so the ADD of 200/50 was DUPDSKQUOTA, and the append loop's
  symbol was too long for DCL. T9A stalled because a plain DISMOUNT
  unloads RQ1. The author copied the volume as left
  (`testdata/disks/dq164.vms`). What the pass settled already (subtask 3
  will write it up in A.7):
  - **QUOTA.SYS**: `[000000]QUOTA.SYS;1`, file (18,1,0) here, owner
    [1,4], `(S:RWED,O:RWED,G:RE,W:)`, sequential, **fixed 32-byte
    records**, contiguous, allocation 1, extend 0, end of file block 2
    (the whole block), back link the MFD. A record is Figure 1-7's: flags
    (1 for an entry in use), UIC, usage, quota, overdraft, then three
    zero longwords. CREATE writes [0,0] with **1000/100**. A removed
    entry is zeroed and the next ADD takes its slot. REBUILD and
    /REPAIR append the owners they find. An identifier's entry holds its
    value (%X80010005).
  - **Usage counts the header**: a directory of 1 block is charged 2,
    and a file of 100 blocks 101. The file's allocation is charged, not
    its end of file. A file of no blocks is charged 1.
  - **The commands' words**: SYSMAN's errors are `%SYSMAN-I-NODERR,
    error returned from node SIMVAX` with the cause on a second line
    (`-SYSTEM-F-DUPDSKQUOTA`, `-SYSTEM-F-NODISKQUOTA`,
    `-SYSTEM-F-QFNOTACT`, `-SYSTEM-W-NOSUCHFILE`, `-SYSTEM-W-DUPFILENAME`
    for a second CREATE, `-SMI-E-INVUIC`, `-SYSMAN-E-INVPERMQUOTA`).
    SHOW's table has a heading line and names UICs as `[PROT93,TESTER]`.
    SHOW QUOTA's two lines are indented two spaces and end `on DUA1`,
    with `$STATUS` %X00030001. MOUNT/QUOTA with no file is
    `%MOUNT-W-QUOTAFNF` over `-SYSTEM-W-NOSUCHFILE`, and the volume still
    mounts. ANALYZE's INCQUOTA is a **warning** in two lines.
    `REMOVE [0,0]` worked.
  - **VMS 7.1 VAX still has `SYS$SYSTEM:DISKQUOTA.EXE`** (33 blocks), the
    old utility, beside SYSMAN.EXE.
- Subtask 2, the second pass prepared: `genscriptb.py` writes
  `dq164b.script` (9 cases) from the volume the first pass left. It
  redoes M3A's end, U4A, U5A (TESTER set by MODIFY, 250-byte records),
  and T9A's mounts with DISMOUNT/NOUNLOAD. The helpers moved to
  `probelib.py`; `genscript.py` still writes the first pass's script
  byte for byte.

## Where things stand

- Subtask 2's second pass is the author's to run:
  `testdata/dq164/README.md`, "The second pass". Subtask 3 reads both
  logs and `testdata/disks/dq164.vms`.
- Whether govax should also supply DISKQUOTA.EXE (Decision 13 left it
  out "unless the probe finds VMS 7.1 still has it", and it does) is
  for the author to decide.
