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
  the generator adds them (subtask 4; moved to subtask 8).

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

### A.7 What the probe settled (2026-12-11)

Three passes on the simh VAX, VMS 7.1 (`testdata/dq164/vax/dq164.raw`,
the first; `dq164b.raw`, the second, which redid what the first lost,
the README says why; `dq164c.raw`, the third, for which files REBUILD
charges, the overdraft, and DISKQUOTA.EXE). VMS's QUOTA.SYS from each
pass's volume is kept, `vax/quota-pass1.bin`, `quota-pass2.bin`, and
`quota-pass3.bin` (two blocks). By A.6's question:

1. **The file.** `[000000]QUOTA.SYS;1` (file (18,1,0) on the probe's
   volume), owner [1,4], `(S:RWED,O:RWED,G:RE,W:)`, sequential, **fixed
   32-byte records** (record size and maximum 32), contiguous,
   allocation 1, extend 0, highest block 1, end of file block 2 byte 0
   (the whole block is records), back link (4,4,0). A record is Figure
   1-7's, little-endian longwords:

   | Offset | Field | Contents |
   | ------ | ----- | -------- |
   | 0 | flags | 1 for an entry in use, 0 for a free slot |
   | 4 | UIC | group in the high word, member in the low ([1,4] is %X00010004); an identifier's value (%X80010005) |
   | 8 | usage | blocks |
   | 12 | permanent quota | blocks |
   | 16 | overdraft | blocks |
   | 20–31 | | zero |

   CREATE writes the file with one entry, [0,0] at **1000/100**, and the
   rest of the block zero. REMOVE zeroes the record (all 32 bytes); the
   next ADD takes the first free slot ([300,4] took [300,2]'s). REBUILD
   and /REPAIR add owners they find in the next free slots, in file
   number order. **Growth**: the 18th entry (REBUILD adding owners, the
   first block full) extended the file by one block, still contiguous
   (allocation 2, highest block 2, end of file block 3 byte 0), the new
   block's records zero but the one written. Removing entries doesn't
   shrink it. A new entry still takes the first free slot (in pass 3,
   [710,1] took slot 11, freed by a REMOVE, ahead of the second block).
   An ADD of an owner with an entry is DUPDSKQUOTA. **REMOVE [0,0] works**
   (the manual says it can't): the slot is freed, and a later ADD [0,0]
   took [0,0]'s defaults from nowhere, 0/0.
2. **Usage is the allocation plus one block for each header**: a
   1-block directory is charged 2, a 10-block one 11, a 100-block file
   101, a file of no blocks 1. The end of file doesn't count. SET
   FILE/TRUNCATE gives the freed blocks back. DELETE gives back all of
   it. **REBUILD skips files 1 to 3** (INDEXF.SYS, BITMAP.SYS,
   BADBLK.SYS): given owners [700,2] and [700,3], BITMAP.SYS (2 blocks)
   and BADBLK.SYS got no entries. Every other reserved file is charged
   as any file: 000000.DIR (2 blocks) 3; CORIMG, VOLSET, CONTIN,
   BACKUP, BADLOG (none) 1 each; SECURITY.SYS (6) 7; QUOTA.SYS itself
   too (a second quota file made SYSTEM's 41 into 43). INDEXF.SYS and
   an open QUOTA.SYS can't be given another owner: `%SET-E-READERR,
   error reading DUA1:[000000]INDEXF.SYS;1` over
   `-SYSTEM-W-ACCONFLICT, file access conflict` (`$STATUS` %X10778072).
3. **The limit.** A create is refused if usage plus its charge would
   pass the permanent quota (TESTER at 195 of 200 could not make a
   20-block file, and at 200 could not make an empty one), and while
   over it (OPEN/WRITE, CREATE/FDL). **The overdraft** (pass 3, [710,1]
   at quota 10, overdraft 20, appending 250-byte records with 5-block
   extends, one OPEN): at 8 blocks, the extend to 13 was refused
   (`%RMS-E-EXT` over EXDISKQUOTA) and the record not written; **the
   next WRITE's extend to 13 was allowed**, and so were the extends to
   18, 23, and 28. From 28 the next extend of 5 got 2 blocks, to 30,
   quota plus overdraft, without an error (the file 27 blocks, the
   records the 2 blocks held written); every extend after that was
   refused. After CLOSE and OPEN/APPEND every extend was refused (at
   30). TESTER, at 198 of 200 in a batch job, was refused the extend to
   203 at the first WRITE, and again at the first WRITE of a new OPEN
   (the loops stopped at the first refusal). So: **an open file's first
   extend past the permanent quota is refused, and once refused, that
   open's later extends may go on to quota plus overdraft; an extend
   past quota plus overdraft is cut to what's left, and refused when
   nothing is.** Each OPEN starts unrefused. Whether the cut is the
   file system's or RMS retrying smaller is not seen (govax cuts in the
   charge, unconfirmed). This is how pass 2's extends stopped at exactly
   the quota (each loop stopped at its first refusal), and it fits A.8's
   "might be able to extend an open file after exceeding the disk
   quota".
   EXQUOTA lifts the limit altogether (SYSTEM at quota 1, overdraft 0,
   made a 5-block file and was charged, "34 OVERDRAWN"). A system UIC
   isn't exempt: SYSTEM without EXQUOTA was refused. The messages:
   `%FDL-F-CREATE` / `-RMS-E-CRE, ACP file create failed` /
   `-SYSTEM-F-EXDISKQUOTA`; `%COPY-E-OPENOUT` with `%COPY-W-NOTCOPIED`;
   `%DCL-E-OPENOUT`; `%RMS-E-EXT, ACP file extend failed` over
   EXDISKQUOTA for an extend (`$STATUS` %X0001C022 from the WRITE).
   **A file SYSTEM creates in another owner's directory is that
   owner's**, and is charged to it.
4. **Change of owner** (`SET FILE/OWNER_UIC`): the old owner is credited
   at once. The new owner is charged only if the file fits its quota;
   with EXQUOTA and no room (an owner over quota, one of quota 0, one
   with no entry) the owner still changes but **nothing is charged**,
   so the usage falls behind the files until REBUILD or /REPAIR.
   Credits stop at 0 (an owner credited more than it was charged shows
   0). Without EXQUOTA, a new owner without room is `%SET-E-NOTSET` over
   EXDISKQUOTA, and the owner doesn't change.
5. **SYSMAN's DISKQUOTA words.** A command that works prints nothing,
   but SHOW. An error is `%SYSMAN-I-NODERR, error returned from node
   SIMVAX` over the cause: `-SYSTEM-F-QFNOTACT` (SHOW, ADD, DISABLE
   with quotas off), `-SYSTEM-F-QFACTIVE` (ENABLE with quotas on),
   `-SYSTEM-W-NOSUCHFILE` (ENABLE or REBUILD with no quota file),
   `-SYSTEM-W-DUPFILENAME` (a second CREATE), `-SYSTEM-F-DUPDSKQUOTA`,
   `-SYSTEM-F-NODISKQUOTA` (REMOVE, SHOW of an owner with none),
   `-SMI-E-INVUIC, invalid UIC specified` (a member that isn't octal,
   [300,9]; a group over 177777; a name that isn't a user; MODIFY of an
   owner with no entry, [999,999]), `-SYSMAN-E-INVPERMQUOTA` (-1),
   `-SYSMAN-E-INVOVERQUOTA` (4294967295), `-SYSTEM-F-ILLIOFUNC` (NLA0:),
   `-SYSTEM-W-NOSUCHDEV` (DUA9:). A value that isn't a number is DCL's
   `%CLI-W-NUMBER` with the value in backslashes. **MODIFY below the
   usage warns of nothing.** SHOW with no owner asks `_UIC: ` again
   until it gets one. SHOW's table:

   ```
   %SYSMAN-I-QUOTA, disk quota statistics on device DUA1: --
   Node SIMVAX
        UIC                  Usage        Permanent Quota   Overdraft Limit
   [0,0]                     0            1000              100
   [SYSTEM]                  29           1000              100
   [PROT93,TESTER]           2            1000              100
   DQ164ID                   0            44                4
   ```

   (owners by name where the UIC is a user's or the identifier's, the
   numbers in columns 27, 40, and 58, each row padded with spaces to
   column 70, then a line of one space). `/OUTPUT=file` writes the same
   text to a .LIS file (variable, carriage return); `/OUTPUT` alone,
   SYSMAN.LIS. `[*,201]` and `[*,*]` work as wildcards.
6. **SYSMAN's frame.** `RUN SYS$SYSTEM:SYSMAN`, the prompt `SYSMAN> `
   (after the terminal is set to keypad mode), no banner. `SHOW
   ENVIRONMENT`: `%SYSMAN-I-ENV, current command environment:` then a
   tab and `Local node only`. `SHOW PROFILE`: `%SYSMAN-I-DEFDIR, default
   directory on node SIMVAX -- SYS$SYSROOT:[SYSMGR]`, then
   `%SYSMAN-I-DEFPRIV, process privileges on node SIMVAX --` and each
   privilege on a line after a tab. `SHOW TIMEOUT`: `%SYSMAN-I-NOTIMEOUT,
   no timeout period set`. An unknown command is `%CLI-W-IVVERB`, an
   unknown DISKQUOTA keyword `%CLI-W-IVKEYW`. `DO` heads its output
   `%SYSMAN-I-OUTPUT, command execution on node SIMVAX`. `SET
   PROFILE/DEFAULT` changes the directory DO's commands run in. `SET
   ENVIRONMENT/NODE=NOSUCH` asked `Remote Password: ` and took the
   empty answer, then showed `Individual nodes: NOSUCH`, `At least one
   node is not in local cluster`, `Username SYSTEM will be used on
   nonlocal nodes`, and `%SYSMAN-I-PROFRESET`. HELP lists its topics
   and asks `Topic? `. Ctrl/Z leaves. TESTER, without OPER:
   `%SYSMAN-F-NOOPER, SYSMAN requires OPER privilege`, `$STATUS`
   %X12A98644. **VMS 7.1 VAX also has `SYS$SYSTEM:DISKQUOTA.EXE`**, the
   old utility (33 blocks); item 10 has what pass 3 found of it. The
   author's session (2026-12-11): run by
   `MCR DISKQUOTA` (`DISKQUOTA` at DCL is `%DCL-W-IVVERB`), the prompt
   `DISKQ>` (no space), EXIT and Ctrl/Z leave, the commands SYSMAN's
   DISKQUOTA words (ADD, CREATE, DISABLE, ENABLE, EXIT, HELP, MODIFY,
   REBUILD, REMOVE, SHOW, USE). With no USE the device is SYS$DISK's.
   HELP opens with "The DISKQUOTA utility allows suitably privileged
   users to limit the amount of space individual users may take on
   public disk volumes ...". Its errors are its own facility, an
   operation line over the cause: `SHOW SYSTEM` with quotas off is
   `%DISKQ-E-EXAMINERR, cannot examine quota file entry` over
   `%SYSTEM-E-QFNOTACT, disk quotas not enabled on this volume` (the
   cause's severity made E, its prefix `%`, not `-`). `SHOW DUA0` takes
   DUA0 for an owner: `%SYSTEM-E-NOSUCHID, unknown rights identifier`. A
   command after `MCR DISKQUOTA` isn't carried out as a one-shot: the
   utility prompts on.
7. **SHOW QUOTA's text**, two lines indented two spaces:

   ```
     User [SYSTEM] has 29 blocks used, 971 available,
     of 1000 authorized and permitted overdraft of 100 blocks on DUA1
   ```

   `n OVERDRAWN` in place of `n available` when the usage is over the
   quota (`21 blocks used, 11 OVERDRAWN,`), `0 available` at it. The
   device is the name without its colon (not the label), the owner by
   name where it has one (`[PROT93,TESTER]`, `DQ164ID`). `$STATUS`
   %X00030001. No entry: `%SYSTEM-F-NODISKQUOTA` (%X000003E4); quotas
   off: `%SYSTEM-F-QFNOTACT` (%X000003D4); TESTER asking for another
   owner's: `%SYSTEM-F-NOPRIV` (%X00000024). `/DISK` with no value and
   no `/DISK` both take SYS$DISK's device.
8. **MOUNT.** `MOUNT/QUOTA` with no quota file: `%MOUNT-W-QUOTAFNF,
   quota file not found on volume` over `-SYSTEM-W-NOSUCHFILE`, then
   `%MOUNT-I-MOUNTED`, `$STATUS` %X00000001. A plain MOUNT of a volume
   with QUOTA.SYS turns quotas on (SHOW DEVICE/FILES/SYSTEM lists
   `[000000]QUOTA.SYS;1` beside INDEXF.SYS; SHOW DEVICE/FULL's "Quota
   cache size" is 230, 0 without quotas), **even after DISABLE**: a
   DISABLE lasts until the dismount. `MOUNT/NOQUOTA`: the file isn't
   opened, SHOW QUOTA is QFNOTACT, and DISKQUOTA ENABLE still turns
   quotas on. DELETE of QUOTA.SYS while quotas are on:
   `%DELETE-W-FILNOTDEL` over `-RMS-E-FLK, file currently locked by
   another user`. (A plain DISMOUNT unloads RQ1, a removable drive, and
   the next MOUNT asks the operator for the volume: the first pass's
   stall.)
9. **ANALYZE/DISK_STRUCTURE** with a quota file gives no OPENQUOTA.
   INCQUOTA is a **warning**, in two lines: `%ANALDISK-W-INCQUOTA,
   QUOTA.SYS indicates 0 blocks used,` / a tab, `actual use is 21
   blocks for [300,1]`, one per owner that differs, in file number
   order. /REPAIR prints the same, corrects the file, and adds an
   owner with no entry, with [0,0]'s defaults. A scan afterwards is
   silent (no start line was printed for the clean scans either; the
   start line came only with the INCQUOTA runs, see the log).

10. **DISKQUOTA.EXE** (pass 3, C3A to C5A). `RUN SYS$SYSTEM:DISKQUOTA`,
    the prompt `DISKQ>`, no banner, no space after the prompt. With no
    USE, the device is SYS$DISK's. `USE dev:` is silent, and so is
    `USE NLA0:` (no ILLIOFUNC until a command uses it);
    `USE DUA9:` is `%SYSTEM-E-NOSUCHDEV, no such device available`.
    The commands are SYSMAN's DISKQUOTA words with no `/DEVICE` and no
    `/OUTPUT`. One that works prints nothing, but SHOW. A failed one
    prints an operation line, then its cause with `%` and severity E:

    | Command | Operation line |
    | ------- | -------------- |
    | SHOW | `%DISKQ-E-EXAMINERR, cannot examine quota file entry` |
    | ADD | `%DISKQ-E-ADDERR, failed to add quota file entry` |
    | MODIFY | `%DISKQ-E-MODIFYERR, failed to modify quota file entry` |
    | REMOVE | `%DISKQ-E-REMOVERR, failed to remove quota file entry` |
    | ENABLE | `%DISKQ-E-ACTERR, failed to enable quota file` |
    | DISABLE | `%DISKQ-E-DACTERR, failed to disable quota file` |
    | CREATE | `%DISKQ-E-CREATERR, error creating quota file` |

    (`%SYSTEM-E-DUPDSKQUOTA`, `-E-NODISKQUOTA`, `-E-QFACTIVE`,
    `-E-QFNOTACT`, `-E-DUPFILENAME`, `-E-NOPRIV` under them.) An owner
    that won't parse has no operation line: `%SYSTEM-E-IVIDENT, invalid
    identifier format` for a UIC whose member isn't octal ([300,9],
    [200,299]); `%SYSTEM-E-NOSUCHID, unknown rights identifier` for a
    name that's neither a user nor an identifier (and for `SHOW DUA0`).
    A command it doesn't know: `%DISKQ-E-INV_CMD, unrecognized command`
    over the command between backslashes, `\FROBNICATE\`. A syntax
    error: `%DISKQ-E-SYNTAX, command syntax error` over the line with the
    token that failed between backslashes: bare `SHOW` is `SHOW\\` (it
    doesn't ask for an owner), and `SHOW */OUTPUT=DQ164D` printed the
    whole table **first**, then `SHOW *\/\OUTPUT=DQ164D`. SHOW's
    table, a heading and rows, no title, no blank line after:

    ```
         UIC          Usage        Permanent Quota   Overdraft Limit
    [0,0]             0            1000              100
    [PROT93,TESTER]   2            200               50
    %X80010005        6            44                4
    ```

    (the numbers in columns 19, 32, and 50, each row padded with spaces
    to column 62; an identifier no longer in RIGHTSLIST in hex). SHOW
    of one owner, no wildcard, is two lines:

    ```
    UIC [PROT93,TESTER] has 2 blocks used
    of 200 authorized, 50 permitted overdraft.
    ```

    A SHOW that fails prints the heading first when the owner is a
    wildcard (QFNOTACT, NOPRIV), not for one owner (NODISKQUOTA).
    Without privilege (TESTER in batch): USE and SHOW of its own entry
    work; `SHOW *` gives the heading, then EXAMINERR over
    `%SYSTEM-E-NOPRIV` at the first entry not its own. HELP prints the
    top level (the text in item 6's session and the eleven topics) and
    goes back to `DISKQ>`, without a `Topic?` prompt. Ctrl/Z or EXIT
    leaves. CREATE makes the file as SYSMAN's does ([0,0] at 1000/100,
    1 block, contiguous; its one retrieval pointer here carried a
    placement-control word, "Specific RVN", three map words, which a
    file govax writes needn't copy), and REBUILD adds the owners in
    file number order with [0,0]'s values, as SYSMAN's does.

Questions 10 and 11 were round 2's (subtask 10), run 2026-12-11
(`vax/dq164e.raw`; the README's "What round 2 found" has it in full):

11. **VMS takes govax's quota file as its own.** On the volume
    `damage.BuildQuotaProbeVolume` makes, VMS 7.1's SHOW QUOTA and
    SYSMAN's SHOW gave govax's numbers, ANALYZE/DISK_STRUCTURE wrote
    nothing, and REBUILD left the file's block as it was. SYSMAN's rows
    are 70 columns, DISKQUOTA's 62: the overdraft column is 13 wide,
    one more than govax had.
12. **`IO$_ACPCONTROL`** (question 10). FIB$L_WCC is the entry's record
    number in QUOTA.SYS, counting from 1; the walk ends with
    `SS$_NODISKQUOTA` and the file's record count in WCC. ADD keeps the
    transfer block's usage. REM of an entry whose usage isn't 0 removes
    it with `SS$_OVRDSKQUOTA`, a success. MOD_USE without LOCK_VOL is
    `SS$_ACCONFLICT`. ENA with no file ID in the FIB is
    `SS$_NOSUCHFILE`. LOCK_VOL and UNLK_VOL, each twice on one channel,
    are `SS$_NORMAL`. Returned entries have flags 1 and length 32; DSA
    again is `SS$_QFNOTACT`; ADD again `SS$_DUPDSKQUOTA`. With the
    quotas off, ANALYZE still reads QUOTA.SYS and says INCQUOTA.

### A.8 What the System Manager's Manual says

*OpenVMS System Manager's Manual* (VMS 7.1, section 8.11, "Managing
Disk Quotas", read 2026-12-11 from a mirror of DIGITAL's 1996 edition,
`https://www.mrynet.com/FTP/os/VMS/docs/ssb71/6015/6017p025.htm`):
usage is "the blocks allocated ... plus at least one block in the index
file for every file owned by the user" (as the probe found); "To create
new files, a user must have disk space usage below quota (not
overdraft)"; "A user with an overdraft might be able to extend an open
file after exceeding the disk quota (for example, during an editing
session)", until "usage exceeds the sum of the quota and the overdraft";
users without entries "are not allowed to create files or allocate
space on the volume unless they have the EXQUOTA privilege"; EXQUOTA
holders' "usage counts are maintained"; [0,0] "should own no files";
"the system does not suspend quotas across disk mounts if the QUOTA.SYS
file is still present"; one block of QUOTA.SYS "for every 16 entries".
The probe's TESTER extends stopped at the quota, which this doesn't
explain. They only ever reached the quota exactly (195 + 5), so an
extend that starts below the quota and would end above it is pass 3's
question.

## Part B — decisions

1. **The quota file is VMS's**: `[000000]QUOTA.SYS;1`, 32-byte records
   of Figure 1-7's layout (`DQF$L_FLAGS`, `UIC`, `USAGE`, `PERMQUOTA`,
   `OVERDRAFT`, three reserved longwords), and the file's attributes,
   order, flags, and growth as the probe's dump shows (A.6's question
   1). Until the probe runs, the record size, the active flag (bit 0),
   and [0,0] as the first record are unconfirmed. A file govax writes
   must pass VMS's checks (the second round). A file VMS wrote, govax
   reads. *(Settled by the probe, A.7's item 1: the file's attributes,
   the record, [0,0] at 1000/100, free slots reused, new owners in file
   number order. Growth past 16 entries is govax's choice until
   seen: one block more, the new records zero.)*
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
   probe. *(Revised by the probe, A.7's items 2 to 4: charged are the
   allocation and one block per header. A create must fit within the
   permanent quota. An extend so far also stopped at the quota; the
   overdraft rule awaits pass 3, and until then govax holds an extend
   of an open file to quota plus overdraft only when usage is below the
   quota when the extend starts (unconfirmed). *(Pass 3 settled it,
   A.7's item 3: per open file, the first extend past the quota is
   refused and marks the open; a marked open extends to quota plus
   overdraft, a last extend cut to fit. rms keeps the mark on the open
   file's access, ods2's charge takes "overdraft allowed" from it.
   REBUILD skips files 1 to 3, item 2.)* EXQUOTA lifts the limit
   and is still charged; a system UIC isn't exempt. A change of owner
   charges the new owner only if the file fits, and with EXQUOTA
   changes the owner uncharged when it doesn't; credits stop at 0. A
   file made in another owner's directory by a privileged process is
   that owner's.)*
5. **Quotas are a mounted volume's state, as on VMS.** MOUNT turns
   them on when the volume has a quota file, unless `/NOQUOTA` is given
   (VOLPRO or the volume's owner). `/QUOTA` with no file is QUOTAFNF.
   DISKQUOTA ENABLE and DISABLE change only the mount. The mount table
   keeps the state, and SHOW DEVICE shows it as the probe shows VMS's.
   QUOTA.SYS is held open by the system while quotas are on, so DELETE
   of it while enabled behaves as on VMS (the probe). *(Confirmed, A.7's
   item 8: DISABLE lasts until the dismount; MOUNT/NOQUOTA leaves the file
   closed and ENABLE can still open it; DELETE while on is RMS-E-FLK.)*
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
   and this scope, 2026-12-11.)* *(The probe, A.7's items 5 and 6, gives
   its texts. SET ENVIRONMENT/NODE naming another node: VMS asks for a
   password and takes any node; govax, with nowhere to send commands,
   refuses with `%SYSMAN-E-...` after the password prompt, its text
   govax's (unconfirmed).)*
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
    held to the file (INCQUOTA, a two-line warning, in file number
    order, A.7's item 9);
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
    groups and remote nodes, and BACKUP's QUOTAFILE (BACKUP copies
    QUOTA.SYS as a file; a restore's files are charged as any others).
14. **DISKQUOTA.EXE too** (the author, 2026-12-11: for those used to
    VMS before 7.1's move to SYSMAN, and for old command procedures that
    use it). VMS 7.1 VAX still has `SYS$SYSTEM:DISKQUOTA.EXE` (A.7's
    item 6). govax's is Go, like SYSMAN and AUTHORIZE, run by `RUN
    SYS$SYSTEM:DISKQUOTA` and `MCR DISKQUOTA` (no DCL verb, as on VMS),
    prompting `DISKQ>`, with a grammar of its own, `%DISKQ-` messages,
    and HELP as A.7 and pass 3 show them.
    Its commands and SYSMAN's DISKQUOTA commands are one engine
    (`internal/sysman`'s quota commands over rms's quota API), so the
    two can't disagree; only the frame differs (DISKQUOTA's USE where
    SYSMAN has `/DEVICE`, its own messages' facility). *(Pass 3 settled
    the frame, A.7's item 10. govax's `SHOW */OUTPUT` reports the
    syntax error after the table, as VMS does; HELP takes topics, which
    VMS's doesn't prompt for, a harmless extra.)*

## Part C — subtasks

1. The plan: this survey, decisions, and subtasks; PLAN.md's index
   (done 2026-12-11).
2. **The probe, round 1**, `testdata/dq164`: a ttprobe script (written
   by `genscript.py`, as Phase 163's was) that initializes a scratch
   volume on RQ1, then asks A.6's questions 1 to 9 at the console and
   in TESTER batch jobs, with a README. Question 10 waits for subtask
   4's constants and runs in round 2. **Needs the author's simh run.**
   (Prepared 2026-12-11; the first and second passes run by the author
   and done 2026-12-11.)
2b. **The probe's third pass**, `dq164c.script`: which files REBUILD
   charges (each reserved file given an owner of its own), the
   overdraft (an extend that starts below the quota and ends past it,
   then extends while over it, at the console and as TESTER), and
   DISKQUOTA.EXE (its prompt, each command, HELP, CREATE). (done
   2026-12-11)
3. **The probe's answers**: A.6 settled in a new A.7, Part B adjusted,
   VMS's QUOTA.SYS bytes kept as a fixture. (done 2026-12-11)
4. **QUOTA.SYS in ods2**: the record in `ondisk`, the quota file in
   `volume` (create, open, the entry operations with wildcards and
   context, rebuild from the headers), tests against the probe's
   bytes; ods2 tagged and pinned. The generator's missing constants
   (`FIB$C_*_QUOTA`, `FIB$V_ALL_*`, `FIB$V_MOD_*`, `FIB$C_LOCK_VOL`,
   `UNLK_VOL`, `DQF$`). (done 2026-12-11, ods2 v0.1.37; the constants
   moved to subtask 8, the log says why)
5. **Charging and enforcement**: ods2's hook in every allocation path,
   rms's policy (Decision 4 as the probe left it), the quota state per
   mount, MOUNT's `/QUOTA` and `/NOQUOTA`, QUOTAFNF, the RMS statuses,
   the owner change, and the test that every path charges. Tests that
   fill a quota through each kind of operation (create, COPY, extend,
   append, CONVERT, BACKUP's restore, the ACP's create and modify). (done 2026-12-11, ods2 v0.1.38)
6. **SHOW QUOTA**, and the SMI and MOUNT messages in vmsdef. (done
   2026-12-11)
7. **SYSMAN**: the utility, its grammar and HELP, the frame (Decision
   6), and the DISKQUOTA commands over rms's quota API, each with its
   access rule; oracle tests on the probe's logs. (done 2026-12-11)
7b. **DISKQUOTA.EXE** (Decision 14): the old utility over the same
   engine, its frame and words as pass 3 shows them; oracle tests.
   (done 2026-12-11)
8. **`IO$_ACPCONTROL`**: the six quota functions and LOCK_VOL/UNLK_VOL
   in the disk driver, with tests from a MACRO program. First, the
   constants subtask 4 left: `FIB$C_ENA_QUOTA` to `REM_QUOTA`,
   `LOCK_VOL`, `UNLK_VOL`, `FIB$V_ALL_MEM`, `ALL_GRP`, `MOD_USE`,
   `MOD_PERM`, `MOD_OVER`, and `DQF$`, merged by `gen -values` from
   real MACRO's output on the simh VAX: the probe's fourth pass
   (`dq164d.script`, the author's choice, 2026-12-11), each macro
   assembled with GLOBAL, its object decoded to `defined.txt`
   (prepared 2026-12-11; the constants merged 2026-12-11).
   (done 2026-12-11)
9. **ANALYZE/DISK_STRUCTURE**: stages 2 and 7, INCQUOTA, /REPAIR's
   correction, the host command; `damage` gains a quota file's errors.
   (done 2026-12-11)
10. **The probe, round 2**: A.6's question 10 (the MACRO program) and
    question 11 (a govax-made quota volume on VMS); oracle tests
    replaying both rounds. (done 2026-12-11)
11. **Docs**: USERS-GUIDE.md (SYSMAN, DISKQUOTA, SHOW QUOTA, MOUNT, the
    "no disk quotas" lines replaced), HELP SYSMAN, HELP DISKQUOTA, HELP SHOW QUOTA, HELP MOUNT,
    VAX-VMS-INTERNALS.md (how a volume charges its owners),
    DEVIATIONS.md (the Phase 147 entry's "No disk quotas" resolved),
    PLAN.md's summary, CLAUDE.md. (done 2026-12-11)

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

- Subtask 2, the second pass (the author's run, 2026-12-11,
  `vax/dq164b.raw`): every case ran. With the first pass, it answers
  A.6's questions 1 to 9 but which files REBUILD charges and when the
  overdraft is used; A.7 has the answers, and A.8 the System Manager's
  Manual's account, which the probe contradicts on the overdraft. The
  QUOTA.SYS block of each pass's volume is kept
  (`vax/quota-pass1.bin`, `quota-pass2.bin`), checked against VMS's
  dumps byte for byte.
- The author asked (2026-12-11) for DISKQUOTA.EXE as well: Decision 14,
  subtask 7b.
- Subtask 2b prepared: `genscriptc.py` writes `dq164c.script` (8
  cases), on the volume the second pass left. It gives each reserved
  file an owner [700,n] and runs REBUILD, to see which files are
  charged. It appends to an open file without EXQUOTA, for [710,1] at
  the console (quota 10, overdraft 20, 5-block extends from 3) and for
  TESTER in a batch job (from 198 by 5, then on while over the quota).
  It runs DISKQUOTA.EXE through each command, its HELP, a bare SHOW,
  `/OUTPUT`, MCR, and CREATE on the volume with its quota file set
  aside (and put back).
- Subtask 3, in part: A.7 (the first two passes' answers) and A.8 (the
  manual); Decisions 1, 4, 5, 6, 10, and 13 revised in place.

- Subtask 2b, the third pass (the author's run, 2026-12-11,
  `vax/dq164c.raw`): every case ran but the end of C4A, which waited for
  a `Topic?` prompt DISKQUOTA's HELP doesn't give (HELP SHOW, the MCR
  line, and the listing of /OUTPUT's files, which /OUTPUT never made,
  were lost). QUOTA.SYS's two blocks kept as `vax/quota-pass3.bin`,
  matching the log's DUMP.
- Subtask 3 done: A.7's items 1 to 3 and 6 extended (growth, the
  reserved files, the overdraft), item 10 (DISKQUOTA.EXE) added;
  Decisions 4 and 14 settled.

- Subtask 4 done (ods2 v0.1.37, pushed and pinned). In `ondisk`,
  `QuotaRecord` (Figure 1-7's 32 bytes, the reserved twelve kept as
  read so a record round-trips), `DecodeQuotaBlock`, `Uic.Value`,
  `UicFromValue`, and `IsIdentifier`. In `volume` (`quota.go`), the
  `QuotaFile`:
  - `CreateQuotaFile` makes `[000000]QUOTA.SYS;1` as DISKQUOTA CREATE
    did in the probe (fixed 32-byte records, one cluster, extend 0,
    contiguous, end of file block 2 byte 0, [0,0] at 1000/100), with
    the owner and protection the caller gives
    (`QuotaFileProtection` is VMS's, `%XFA00`). Charging it is subtask
    5's.
  - `OpenQuotaFile` (by name) and `OpenQuotaFileFid` (for ENA by file
    ID) access the file for write, others denied write (another writer
    gets ACCONFLICT, a reader is let in), and check its record format
    (`ErrBadQuotaFile`, BADQFILE).
  - `Add` (the first free slot; `ErrDuplicateQuota`), `Find`, `Modify`,
    and `Remove` (a `QuotaSelector` with ALL_MEM and ALL_GRP, and a
    context; `ErrNoQuotaEntry` at the end), `AdjustUsage` (credits stop
    at 0), `Defaults` ([0,0]'s, or 0/0 without it), and `Rebuild` over
    `CountOwnerUsage` (blocks plus one per header, extension headers'
    included, charged to the primary's owner; files 1 to 3 skipped; new
    owners added in file number order).
  - Each change writes its record's block before returning. Growth adds
    a block within the allocation if a cluster has room, or else
    extends into the next cluster if it is free, and otherwise moves
    the file to a free run: always one extent, as VMS's grew.
  - **The context's form** (`FIB$L_WCC`) is govax's: a slot number plus
    one (unconfirmed; a program only passes back what it was given).
  - Tested against the probe's three VMS quota files, copied to ods2's
    `testdata/quota` (decoded, re-encoded byte for byte, opened, a new
    entry put in VMS's first free slot, slot 11 of pass 3's file).
  - Found on the way: ods2 gave an **extension header** the volume's
    default owner and protection. It now copies the file's, as VMS's
    headers do. `CountOwnerUsage` charges by the primary header's owner
    anyway, so a file extended before the fix is counted rightly.
  - **The generator's constants moved to subtask 8.** Nothing of
    subtask 4 needs them (ods2 doesn't use `vmsdef`), and the
    definition files `gen` reads are behind the clean-room hook, so
    Claude can't run `gen` on them. `fibdef.txt` gave only
    `FIB$C_EXA_QUOTA` when it was merged, so it probably lacks the
    rest anyway. Subtask 8 gets them from real MACRO's output, or from
    the author's `gen` run.

- The author chose the MACRO probe for the constants (2026-12-11).
  Prepared: `genscriptd.py` writes `dq164d.script`, the probe's fourth
  pass, on `dq164.dsk`. `DEF_FIB.MAR` (`$FIBDEF GLOBAL`) and
  `DEF_DQF.MAR` (`$DQFDEF GLOBAL`) are typed in with CREATE and
  assembled to `DUA1:[DEFS]`. govax copies the objects off the volume
  (`copyout.cmd`), and `decode.go` writes `defined.txt` (names and
  values, as Phase 161's did) for `gen -values`. The script parses with
  the driver; it hasn't run.


- Subtask 5: charging and enforcement (ods2 v0.1.38, pinned).
  - **ods2 charges, rms decides.** A `Device`'s `Quotas`, a
    `QuotaKeeper`, is told of every allocation: a new header
    (`ChargeCreate`, one block), an extend (`ChargeExtend`, cluster
    rounded, a grant cut to whole clusters, the remainder credited), a
    change of owner (`ChargeOwner`), and what can't be refused
    (`ChargeForced`). Delete and truncate credit what they free, to the
    primary header's owner. A refused charge is `volume.ErrDiskQuota`;
    a failure after a charge credits it back. `TestEveryPathCharges`
    checks the books after each path (create, write, extend, truncate,
    delete, a directory's growth, an extension header, an owner
    change, the quota file's own growth) against a recount of the
    headers. ods2's `rms.Writer` undoes a record whose blocks were
    refused, so the file stays as it was.
  - **rms's rules** are `internal/rms/quota.go`'s `quotaKeeper`, A.7's
    items 2 to 4. Who asks is a `QuotaRequester` (the process's
    credentials and, per open, the overdraft mark), the tag each open
    for writing, create, directory create, and restore gives ods2. No
    tag is govax's own work: charged, never refused.
  - **State per mount**: a writable MOUNT opens QUOTA.SYS when there is
    one; `MountTable.EnableQuotas`, `DisableQuotas`, `QuotasOn`, and
    `QuotaFile` are the API SYSMAN will use. DISMOUNT closes the file,
    which doesn't count as a user's open file. DELETE of QUOTA.SYS while
    quotas are on is refused as locked (FLK), as on VMS.
  - **MOUNT's `/QUOTA` and `/NOQUOTA`** in CONSOLE.DCL and HELP MOUNT;
    QUOTAFNF over NOSUCHFILE, the mount standing.
  - **Statuses**: a create RMS$_CRE over SS$_EXDISKQUOTA (OPEN, COPY,
    CREATE, $CREATE), a write or extend RMS$_EXT over SS$_EXDISKQUOTA
    ($PUT, $WRITE, $EXTEND, DCL's WRITE), the ACP SS$_EXDISKQUOTA, SET
    FILE/OWNER_UIC `%SET-E-NOTSET` over EXDISKQUOTA. The probe's
    $STATUS, %X1077808A, gave NOTSET's number, 17: govax had guessed 6
    for SET TERMINAL's.
  - Tests (`rms/quota_test.go`, `dclcmd/mountquota_test.go`) fill a
    quota through create, OPEN/WRITE, OPEN/APPEND, COPY, CONVERT's
    $PUT, BACKUP's restore, and the ACP's create and extend; and check
    the overdraft (refused once per open, then cut at its end),
    EXQUOTA, an owner with no entry, the owner change, and quotas off.
  - Bugs found and fixed on the way: an ACP create whose first
    allocation was refused (quota or device full) left an empty
    header; it's undone now, as a refused owner was (unconfirmed for
    device full). Restore's refused extend lost its cause (always
    DEVICEFULL). A COPY from a host file refused partway left a partial
    output; it's deleted, and reported as a volume file's copy is, at
    its open (a host file has no VMS counterpart).
  - Unconfirmed, govax's choices: a directory's growth is forced
    (charged, never refused); a file several processes have open for
    writing carries the last opener's requester, so the overdraft mark
    is that open's; a quota file that can't be opened at MOUNT leaves
    quotas off, where VMS says QUOTAFAIL and locks the volume
    (not done); QUOTAFNF's message number is govax's until subtask 6
    puts MOUNT's messages in vmsdef.

- The probe's fourth pass ran (the author, `vax/dq164d.raw`).
  `$FIBDEF GLOBAL` gave every constant subtask 8 needs
  (`FIB$C_ENA_QUOTA` 9 to `REM_QUOTA` 14, `LOCK_VOL` 7, `UNLK_VOL` 8,
  `FIB$V_ALL_MEM` 0, `ALL_GRP` 1, `MOD_USE` 2, `MOD_PERM` 3,
  `MOD_OVER` 4); `gen -values testdata/dq164/defined.txt` merged them,
  151 added, the 115 already present unchanged. VMS 7.1's MACRO has no
  `$DQFDEF` (UNRECSTMT): the quota record's layout stays the dumps'
  (A.7's item 1), which is all govax needs.

- Subtask 6: SHOW QUOTA and the utilities' messages.
  - **Messages** (`vmsdef/sysmanmessages.go`): SYSMAN's (NOOPER, NODERR,
    QUOTA, INVPERMQUOTA, INVOVERQUOTA, ENV, DEFDIR, DEFPRIV, NOTIMEOUT,
    OUTPUT, PROFRESET), SMI's INVUIC, and DISKQUOTA.EXE's DISKQ
    messages, every text as the probe's logs show it, found by
    `LookupMessage` (so `F$MESSAGE` and `$GETMSG` know them) and by
    `UtilityCode`. SYSMAN's facility, 681, and NOOPER's number, 200, are
    VMS's (%X12A98644). The SMI and DISKQ facilities' numbers (%XFFB,
    %XFFA) and the other messages' numbers (down from 4095) are govax's,
    unconfirmed. **MOUNT's quota message stays in `vmserrors`**, beside
    MOUNT's others: VMS's QUOTAFNF number isn't seen (MOUNT/QUOTA leaves
    SS$_NORMAL), so there's no number to move. QUOTAFAIL isn't added
    (govax leaves quotas off where VMS would lock the volume; subtask 5).
  - **rms's quota API for callers** (`rms/quotaentry.go`), which can't
    import ods2: `QuotaEntry`, `ExamineQuota` (the process's own entry,
    its UIC's or a held identifier's, without access; another's with read
    access to QUOTA.SYS, else `ErrNoPrivilege`, checked before the
    lookup), and, for SYSMAN next, `CreateQuotaFile` (SYSPRV, a system
    UIC, or the volume's owner, and R+W to the MFD; the file owned by the
    creator's UIC, as the probe's [1,4]; uncharged until REBUILD) and
    `AddQuota` (write access; [0,0]'s defaults for the limits not given;
    usage 0). `ErrNoQuotaEntry`, `ErrDuplicateQuota`, and
    `ErrQuotaFileExists` are ods2's errors under rms's names.
  - **SHOW QUOTA** (`dclcmd/showquota.go`, CONSOLE.DCL, HELP SHOW QUOTA):
    A.7's item 7's two lines, `OVERDRAWN`, the owner by
    `security.IdentifierText` (`[SYSTEM]`, `[PROT93,TESTER]`, an
    identifier's name), `/USER` a UIC or any identifier's name,
    `$STATUS` %X00030001; QFNOTACT, NODISKQUOTA, NOPRIV as the command's
    status. Without a default volume (SYS$DISK untranslated, a host
    default directory) it is QFNOTACT: host files have no quotas
    (govax's). A device not mounted is NOSUCHDEV or DEVNOTMOUNT
    (unconfirmed).
  - Tests: `rms`'s `TestQuotaEntryAPI`, `dclcmd`'s `TestShowQuota`,
    `vmsdef`'s `TestSysmanNOOPER` and `TestUtilityMessages`. Writing the
    test confirmed A.7's item 4 in govax: SYSTEM (EXQUOTA) giving a file
    to an owner without room changes the owner uncharged.

- Subtask 7: SYSMAN (`internal/sysman`, `sysman.dcl`, SYSMANHELP.HLB).
  - **rms's quota API completed** (`quotaentry.go`): `QuotaPattern`
    (FIB$V_ALL_MEM and ALL_GRP), `FindQuota` with a context (the walk
    stops at the first entry not the process's own when it may not read
    the file, as DISKQUOTA.EXE's `SHOW *` did for TESTER),
    `ModifyQuota`, `RemoveQuota`, `RebuildQuotas` (NOSUCHFILE with no
    file; QFNOTACT with the file there and quotas off, unconfirmed),
    `EnableQuotasAs` and `DisableQuotasAs` (SYSPRV, a system UIC, or the
    volume's owner), and `QuotaStatus`, the one map from these errors
    to SS$_ statuses (SHOW QUOTA's now too). `Session.SaveDefault`
    puts a default directory back after DO.
  - **The utility**: run by `RUN SYS$SYSTEM:SYSMAN` and `MCR SYSMAN`
    (dclshell's `builtinUtility` now names which utility), NOOPER and its
    status %X12A98644 without OPER, `SYSMAN> ` until EXIT or Ctrl/Z, a
    command after MCR SYSMAN run alone (govax's). CLI's IVVERB and IVKEYW
    as VMS printed them. Every DISKQUOTA text of A.7's item 5: NODERR
    over the cause, SMI's INVUIC, INVPERMQUOTA and INVOVERQUOTA (a value
    past %X7FFFFFFF, govax's line), DCL's NUMBER, `_UIC: ` asked again,
    SHOW's table to the column (owner 26, usage 13, quota 18, overdraft
    12, then a line of one space), `/OUTPUT` (SYSMAN.LIS, .LIS default),
    wildcards `*`, `[*,*]`, `[g,*]`, `[*,m]`, the device errors
    (NOSUCHDEV, ILLIOFUNC for NLA0:, DEVNOTMOUNT for an unmounted disk,
    unconfirmed). The frame: SHOW ENVIRONMENT, SHOW TIMEOUT, SHOW PROFILE
    (each privilege by name, bit 13 ALTPRI as VMS's SYSMAN named it),
    SET PROFILE/DEFAULT (checked as SET DEFAULT would take it) and
    /PRIVILEGES (NOname, ALL, held to the authorized), DO (OUTPUT, then
    the command in a SPAWN/WAIT/NOLOG subprocess whose default is the
    profile's), SPAWN, ATTACH, `@` (.COM default, EXIT ends the
    procedure), HELP over SYSMANHELP.HLB (on the system volume, its
    source in `[SYSHLP.SOURCES.SYSMAN]`, BUILDHELP.COM builds it).
  - **govax's choices, unconfirmed**: SET ENVIRONMENT/NODE naming
    another node asks `Remote Password: ` as VMS did, then says
    `%SYSMAN-E-NODEUNAVAIL, node NOSUCH is not available` (a govax
    message); `/OUTPUT`'s bare name goes in the profile's directory
    once one is set; a SHOW that fails after some rows prints them, then
    NODERR; owners take wildcards only in SHOW; SET PROFILE/PRIVILEGES
    changes what DISKQUOTA's commands are checked with, not DO's
    subprocess.
  - Tests: `sysman`'s `TestSysmanBeforeCreate` (M1A), `TestSysmanEntries`
    (M2A and M3A), `TestSysmanFrame`, end to end through a command
    procedure; `rms`'s `TestQuotaPatterns`.

- Subtask 7b: DISKQUOTA.EXE (`internal/sysman/diskq.go`,
  `diskquota.dcl`, DISKQUOTAHELP.HLB), run by `RUN SYS$SYSTEM:DISKQUOTA`
  and `MCR DISKQUOTA` (no DCL verb). The same engine as SYSMAN's
  DISKQUOTA commands; its own frame, A.7's item 10: `DISKQ>`, USE
  (NOSUCHDEV at once, NLA0:'s ILLIOFUNC only when used), the DISKQ
  operation lines over a `%`-prefixed cause made severity E, IVIDENT and
  NOSUCHID for an owner without an operation line, INV_CMD over
  `\WORD\`, SYNTAX over the marked line (`SHOW\\`; `SHOW */OUTPUT`'s
  table first, then `SHOW *\/\OUTPUT`), the heading before a wildcard
  SHOW's failure, one owner's two lines of prose, HELP with no `Topic?`.
  A command on MCR DISKQUOTA's line is ignored and the utility prompts
  on, as VMS 7.1's did.
  - DISKQUOTA's help library is govax's (its name, DISKQUOTAHELP.HLB,
    and its text): one module, HELP, whose text and subtopic list are
    what VMS 7.1's HELP showed; `HELP ADD` is the module's subtopic.
    BUILDHELP.COM now builds five libraries and says "The help libraries
    are built in SYS$HELP".
  - govax's, unconfirmed: REBUILD's operation line, REBUILDERR ("failed
    to rebuild quota file"); a bad /PERMQUOTA value as SYNTAX at the
    value; an ADD, MODIFY, or REMOVE with no owner as SYNTAX, as SHOW's.
  - Test: `sysman`'s `TestDiskquota`, the third pass's C4A and C5A.

- Subtask 8: `IO$_ACPCONTROL` in the disk driver
  (`corevms/diskquota.go`), its functions a table by
  `FIB$W_CNTRLFUNC`: ENA, DSA, ADD, EXA, MOD, REM, LOCK_VOL, UNLK_VOL,
  over rms's quota API, so a VAX program and SYSMAN keep one set of
  rules. P2 is the transfer block (the quota record's layout, its
  offsets in the program since VMS 7.1 has no `$DQFDEF`), P3/P4 the
  entry returned (32 bytes, `DQF$V_ACTIVE` set), `FIB$L_CNTRLVAL` the
  wildcard and MOD flags, `FIB$L_WCC` the context, stored back for a
  wildcard only; a walk ends with SS$_NODISKQUOTA.
  - **The allocation lock** (`rms/volumelock.go`) is a state of the
    mount, kept by the volume's keeper (`quota.go`), which a locked
    volume has even with its quotas off: a process's creates and
    extends are refused, a forced charge and govax's own work aren't.
    The disk driver keeps the lock on the channel that set it and lets
    it go at UNLK_VOL or `$DASSGN` (and image rundown); DISMOUNT drops
    it with the mount.
  - govax's mkdefs reads `testdata/dq164/defined.txt` first: `$FIBDEF`
    in govax's macro library now has every name VMS 7.1's defines,
    the quota functions' among them (a superset of the old list, its
    values the same). starletdef.mar's families moved: `$FIBDEF` comes
    first.
  - **govax's choices, unconfirmed** (round 2's program asks each):
    LOCK_VOL needs what ENA does (SYSPRV, a system UIC, or the
    volume's owner); an allocation on a locked volume, and a LOCK_VOL
    of a volume another channel holds, are SS$_WRITLCK; LOCK_VOL again
    on the same channel and UNLK_VOL without a lock succeed; MOD_USE
    without the channel's lock is SS$_BADPARAM; ADD ignores the block's
    usage (0); ENA doesn't look at the file the FIB names (govax's
    quota file is always `[000000]QUOTA.SYS;1`); a function govax
    doesn't have is SS$_BADPARAM.
  - Tests: `corevms`'s `TestDiskACPControlQuotas`,
    `TestDiskACPControlAccess`, and `TestDiskLockVolume`; `dclcmd`'s
    `TestACPQuotaProgram` runs `testdata/dq164/acpq164.mar`, round 2's
    MACRO program (A.6's question 10), its expected output govax's
    until VMS's comes.

- Subtask 9: ANALYZE/DISK_STRUCTURE's quota stages (`anldisk/quota.go`).
  Stage 2 finds QUOTA.SYS in the MFD and reads its records in use from
  the raw blocks (OPENQUOTA over SS$_NOSUCHFILE without one, as before;
  over SS$_BADQFILE for one that doesn't decode, unconfirmed). Stage 7,
  after stage 6, counts each owner's files by ods2's CountOwnerUsage
  rule (blocks mapped plus a block per header, an extension header's
  charged to its primary's owner, files 1 to 3 not counted) and reports
  INCQUOTA, VMS 7.1's two-line warning, for each record whose usage
  differs, in QUOTA.SYS's order, then each owner of files without a
  record, "indicates 0", by first file number (unconfirmed beyond R7A's
  one of each). /REPAIR's repair, SetQuotaUsage, is the last Apply does,
  after every delete, through rms's writer: the mount's open quota file
  while its quotas are on, else the file opened and closed; a missing
  record added with [0,0]'s limits.
  - **The start line waits for the first message.** VMS 7.1's scans of
    the quota volume that found nothing wrote nothing at all (R7A, and
    the third pass), so a clean scan is silent; Phase 163's volumes
    always had OPENQUOTA, which hid that. The host command never had
    the line.
  - The owner is named through the rights database in DCL's command
    ([SYSTEM]), in numbers by the host command and where it has no name
    ([300,1], as VMS showed one): whether VMS's ANALYZE names a UIC that
    has a name is unconfirmed.
  - `damage` gains `GiveQuotas` (a quota file made and counted through
    rms), `SetQuotaUsage`, `RemoveQuotaRecord`, and `SetOwner`, raw.
  - **The Phase 163 bug** (below, as it was) is fixed: the engine sizes
    the volume by its storage control block's volume size where that is
    valid, not the container's blocks. simh's RX33 container holds
    2,401 blocks and VMS's volume on it 2,400; the bit for block 2,400,
    which VMS's INITIALIZE leaves set, was judged ALLOCCLR. govax's
    ANALYZE of the probe's volume is now silent, as VMS's was.
  - HELP ANALYZE /DISK_STRUCTURE says what a quota file adds.
  - Tests: `anldisk`'s `TestQuotaStages` and `TestQuotaRepair` (a
    container and a mounted volume with quotas on); `dclcmd`'s
    `TestAnalyzeDiskQuotas` (silence, the start line and INCQUOTA with
    [SYSTEM], /REPAIR, silence again).

- Subtask 11: the docs. USERS-GUIDE.md gains "Disk quotas" in chapter
  5 (turning quotas on, what is refused, a stale usage and ANALYZE,
  SYSMAN, DISKQUOTA, programs, differences), SHOW QUOTA in 6.2, MOUNT's
  `/[NO]QUOTA`, ANALYZE/DISK_STRUCTURE's quota checks, and the two "no
  disk quotas" lines replaced; its examples were run on govax.
  VAX-VMS-INTERNALS.md gains 9.14, "Disk quotas" (the record, on and
  off, the keeper and its rules, the three ways in, the allocation
  lock), stage 2 and 7 in 9.15, and a 9.16 bullet. DCL's HELP gains
  SYSMAN and DISKQUOTA topics (HELP SHOW QUOTA and HELP MOUNT /QUOTA
  were written with subtasks 5 and 6). DEVIATIONS.md: the Phase 147
  entry's "No disk quotas" resolved, and a Phase 164 entry for the
  unconfirmed choices. PLAN.md's index row and summary; CLAUDE.md's
  phase line and `internal/sysman` in the package map.

- Subtask 10, prepared (not run): the probe's second round
  (`testdata/dq164/README.md`, "Round 2"). `go run
  ./testdata/dq164/genvol` makes `testdata/disks/dq164-r2.dsk` by
  `damage.BuildQuotaProbeVolume`: the sample volume labeled DQ164R2,
  files given to [200,201] and [300,1], a quota file made and counted,
  [300,2] added, TESTER's limits set, two files written with quotas on,
  and `[SRC]ACPQ164.MAR`. `genscripte.py` writes `dq164e.script`: the
  volume attached; SHOW QUOTA, SYSMAN's SHOW, ANALYZE, and the dumps
  (question 11); REBUILD and the same again; ACPQ164 assembled, linked,
  and run on the volume (question 10); SHOW and ANALYZE after it.
  govax's own view of the volume is in the README (ANALYZE silent).

- Subtask 10, done: the author ran round 2 (`vax/dq164e.raw`), and
  A.7 gains items 11 and 12. govax now does what VMS 7.1 did:
  - ods2 (v0.1.39): a quota search that finds nothing returns the
    file's record count as its context, so a walk's end leaves it in
    FIB$L_WCC; the context's comment says it is the record number.
  - rms: `FindQuota`, `ModifyQuota`, and `RemoveQuota` pass that
    context back with `ErrNoQuotaEntry`; `AddQuotaUsage` (ADD with a
    usage); `EnableQuotaFileAs`, ENA by file ID (none, or a file not
    QUOTA.SYS, `ErrACPNoSuchFile`, `SS$_NOSUCHFILE`).
  - corevms's `diskquota.go`: the walk's end stores WCC; ADD passes the
    usage; REM of an entry in use is `SS$_OVRDSKQUOTA`; MOD_USE unlocked
    `SS$_ACCONFLICT`; ENA takes FIB$W_FID.
  - sysman: SYSMAN's and DISKQUOTA's rows a column wider (the overdraft
    13), as round 2's log, and round 1's, show; the tests' row
    functions too, which had been written without the space.
  - Tests: `dclcmd`'s `TestQuotaProbeRound2` (in `acpquota_test.go`,
    replacing `TestACPQuotaProgram`) reads `vax/dq164e.raw` and replays
    Q1A, Q1B, P2A, and P2B on the volume made again, every line held to
    VMS's but DUMP's and DIRECTORY's; `corevms`'s
    `TestDiskACPControlQuotas` checks each rule above.
  - DEVIATIONS.md's Phase 164 entry: the ACPCONTROL items resolved but
    four left unconfirmed (what LOCK_VOL needs, a second channel's
    lock, ENA of another file, whether a single owner's request writes
    WCC).

## Where things stand

- **The phase is done** (2026-12-11): both probe rounds replayed.
- Unseen, govax's choice: whether the overdraft's last cut extend is
  the file system's or RMS's (A.7's item 3); `HELP SHOW` in
  DISKQUOTA.EXE (govax gives HELP's usual topics).
- *(Fixed in subtask 9.)* **A Phase 163 bug, found here**: govax's ANALYZE/DISK_STRUCTURE of the
  probe's VMS-made volume (`govax analyze --disk-structure`) reports
  `ALLOCCLR` for LBN 2400 to 2400 and a `FREESPADRIFT`, where VMS's
  ANALYZE of the same volume was silent. The volume has 2,400 blocks
  (LBN 0 to 2399), so stage 4 is judging a storage bitmap bit past the
  volume's end, which VMS's INITIALIZE sets. To be fixed in subtask 9,
  or before it.
