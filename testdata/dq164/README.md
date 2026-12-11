# The Phase 164 probe: disk quotas

These fixtures are subtask 2 ("The probe, round 1") of
`docs/planning/PHASE-164 - disk quotas.md`. On a scratch volume that VMS
initializes itself, VMS 7.1 is asked how it keeps disk quotas: the bytes
of the QUOTA.SYS it writes, what SYSMAN's DISKQUOTA commands say, SHOW
QUOTA's text, what each kind of file is charged, where the limit stops a
user without privileges (TESTER, in a batch job), MOUNT `/QUOTA` and
`/NOQUOTA`, and ANALYZE/DISK_STRUCTURE's INCQUOTA. The phase doc's A.6
lists the questions; this round asks questions 1 to 9. Questions 10 (the
`IO$_ACPCONTROL` functions from a MACRO program) and 11 (a quota file
govax wrote, on VMS) are round 2's, subtask 10.

| File | What it holds |
| ---- | ------------- |
| `probelib.py` | The statements both scripts are made of |
| `genscript.py` | Writes `dq164.script`, the first pass; run it after changing it |
| `dq164.script` | The first pass's cases, typed by Phase 143's driver, `testdata/tt143/ttprobe.py` |
| `vax/dq164.raw` | VMS's bytes, the log of the first pass (2026-12-11) |
| `genscriptb.py` | Writes `dq164b.script`, the second pass |
| `dq164b.script` | The second pass's cases |
| `vax/dq164b.raw` | The second pass's log (2026-12-11) |
| `genscriptc.py`, `dq164c.script`, `vax/dq164c.raw` | The third pass, its script, and its log (2026-12-11) |
| `vax/quota-pass1.bin` to `quota-pass3.bin` | QUOTA.SYS's blocks after each of the first three passes |
| `genscriptd.py`, `dq164d.script` | The fourth pass: `$FIBDEF` and `$DQFDEF` assembled with GLOBAL (`vax/dq164d.raw`) |
| `genvol/`, `volume2.txt` | Round 2's volume: `go run ./testdata/dq164/genvol` makes `testdata/disks/dq164-r2.dsk` (and `.orig`), and says in `volume2.txt` what it did |
| `genscripte.py`, `dq164e.script` | Round 2's script (`vax/dq164e.raw` when it has run) |
| `acpq164.mar` | Round 2's program (A.6's question 10): each `IO$_ACPCONTROL` quota function, LOCK_VOL, and UNLK_VOL on DQ$DISK, each IOSB and entry returned |
| `copyout.cmd`, `decode.go` | Bring the fourth pass's objects back (`vax/def_*.obj`) and turn them into `defined.txt`, names and values only |

## The volume

A blank RX33 container (2,400 blocks), `testdata/disks/dq164.dsk`, local
only like every container. The script attaches it to RQ1, and VMS
initializes it (`INITIALIZE/CLUSTER=1/HEADERS=100 DUA1: DQ164`, owner
SYSTEM's UIC, [1,4]). A cluster of 1 makes every allocation exact. Its
directories are made before the quota file is, so that DISKQUOTA CREATE
meets a volume that already has files:

| Directory | Owner | What |
| --------- | ----- | ---- |
| `[FDL]` | [1,4], W:RE | DQ5, DQ20, DQ90, DQ100.FDL: sequential files of 5, 20, 90, 100 blocks (FILE ALLOCATION) |
| `[TESTER]` | [200,201] | TESTER's files in U5A |
| `[Q]` | [1,4] | SYSTEM's files in U4A and R7A, some given to other owners |

The quota entries M3A makes (the numbers are chosen so each shows up in
a dump):

| Owner | Quota | Overdraft |
| ----- | ----- | --------- |
| [0,0] | 1000 | 100 (M2A) |
| [200,201] (TESTER) | 200 | 50 |
| [200,202] | [0,0]'s | [0,0]'s |
| [300,1] | 10 | 0, then 7 |
| [300,2] | 22 | 2, then removed |
| [300,3] | 33 | 3 |
| [300,4] | 55 / 5, removed, then 66 / 6 | |
| DQ164ID (a resource identifier, S00) | 44 | 4 |
| [1,4] | 1, then 1000 / 100 (U4A) | |

## What the cases do

| Case | What |
| ---- | ---- |
| S00 | The symbol MK (writes `ENDMARK`, which each DCL step waits for), the terminal 132 wide, the version and node name, SYSTEM's privileges, whether SYS$SYSTEM has SYSMAN.EXE and the old DISKQUOTA.EXE, SHOW QUOTA on the system disk, and the identifier DQ164ID made with AUTHORIZE (from SYS$SYSTEM) |
| D0A | The blank container attached to RQ1 and initialized by VMS; MOUNT/QUOTA with no quota file (QUOTAFNF?), then MOUNT/SYSTEM; SHOW DEVICE/FULL, SHOW QUOTA (QFNOTACT?); the directories and FDL files |
| M1A | SYSMAN's frame: SHOW ENVIRONMENT, PROFILE, TIMEOUT; unknown commands; every DISKQUOTA command before there is a quota file, and on devices that aren't the volume; DO; SET PROFILE/DEFAULT; SET ENVIRONMENT/NODE to a node that doesn't exist; HELP DISKQUOTA SHOW; Ctrl/Z |
| M2A | DISKQUOTA CREATE (twice), SHOW of the new file, MODIFY [0,0], REBUILD; SHOW DEVICE; SHOW QUOTA; QUOTA.SYS dumped (DIRECTORY/FULL, DUMP/HEADER, DUMP, DUMP/RECORD) |
| M3A | ADD, MODIFY, REMOVE, DELETE, each also in error (a duplicate, [0,0], no entry, a bad UIC, a bad name, bad numbers); SHOW `*`, `[300,*]`, `[*,201]`, by name, by identifier, with no owner, /OUTPUT; ENABLE and DISABLE twice; the file dumped with quotas on and off (does a removed entry leave a hole that ADD reuses?) |
| U4A | What is charged, as SYSTEM: a directory (and one of 10 blocks), a file SYSTEM makes in TESTER's directory, a file of 5 blocks, one of no blocks, SET FILE/TRUNCATE; SET FILE/OWNER_UIC to an owner without room, one with room, one with no entry, and the identifier; SYSTEM held to a quota of 1 with EXQUOTA and without it (and COPY without it) |
| U5A | The limit, in a batch job as TESTER (quota 200, overdraft 50): files of 0, 100, 90, then 20 blocks (the last crossing 200 but not 250); then an open file appended a block at a time until VMS refuses (does the extend of an open file get the overdraft?); creates and COPY when over; a DELETE; SHOW QUOTA of another user's entry; SYSMAN without OPER |
| U6A | MODIFY to a quota below the usage (its warning), and SHOW QUOTA's OVERDRAWN line |
| R7A | Files created and given to owners while quotas are off, one to an owner with no entry; ENABLE; ANALYZE/DISK_STRUCTURE (INCQUOTA), /REPAIR, again; more stale usage, then REBUILD (does it add the missing owner?) |
| F8A | QUOTA.SYS dumped with usage in it, quotas on and off |
| T9A | SHOW QUOTA's forms (the default disk, /USER by name and identifier, /DISK with no value); DISMOUNT and MOUNT (quotas on again after DISABLE?), MOUNT/NOQUOTA, ENABLE on a /NOQUOTA mount, MOUNT/QUOTA; SHOW DEVICE/FULL and /FILES/SYSTEM; then a host copy of the container (simh's `!`) and DELETE of QUOTA.SYS while quotas are on |
| Z99 | RQ1 detached, the identifier removed, the terminal's width put back, the files deleted |

Some SYSMAN commands might ask something (a password for SET
ENVIRONMENT/NODE, a confirmation for REMOVE [0,0] or a quota below the
usage). Those steps type a Return if the prompt hasn't come back in 20
seconds. If a step stops at its timeout anyway, answer by hand, get back
to the prompt the case expects (`SYSMAN> ` or `$ `), then press Ctrl/\ to
go on with the next case.

## What the run changes on the VAX

- The rights identifier DQ164ID is added to RIGHTSLIST (S00) and removed
  (Z99).
- SYS$BATCH is started (U5A), and left started.
- RQ1 (DUA1:) is detached and set to an RX33 (D0A), attached to
  `dq164.dsk`, and left detached by Z99. If your simh setup attaches
  something else to RQ1, attach it again afterwards.
- In SYS$LOGIN: DQ164S.LIS, SYSMAN.LIS, and DQ164T.COM, deleted by Z99.
  In `SYS$SYSDEVICE:[TESTER]`, the batch job's log, deleted by U5A.
- The global symbol MK, deleted by Z99. The local symbol W0 stays until
  you log out.
- The terminal is set /PAGE=0 and back to its width by Z99, but its page
  length isn't put back.
- SYSTEM's EXQUOTA privilege is turned off and on again in U4A.

Nothing else writes to the system disk. Every quota command names DUA1:,
the scratch volume, so no quota file is made or changed anywhere else.

## Running it

On the Mac, from the repository root (simh must run there too: the
script attaches `testdata/disks/dq164.dsk` by that relative path):

1. Make the blank container, and the directory the log goes in:

        dd if=/dev/zero of=testdata/disks/dq164.dsk bs=512 count=2400
        mkdir -p testdata/dq164/vax

2. Start simh as you always do, behind the driver, with `--ctrl-e` (the
   script stops simh with Ctrl/E to attach the volume), in the same
   Terminal window:

        python3 testdata/tt143/ttprobe.py --ctrl-e --script testdata/dq164/dq164.script --log testdata/dq164/vax/dq164.raw -- vax <your simh .ini>

3. Boot, log in as SYSTEM, make sure DUA1: isn't mounted
   (`SHOW DEVICE DUA1:`), and at the `$ ` prompt press Ctrl/\. The
   script runs every case; it takes several minutes, mostly U5A's batch
   job. The log ends with `#### END`. Log out and leave simh as you
   would.

4. Keep `testdata/disks/dq164.dsk` and, if simh made it,
   `testdata/disks/dq164.vms` (the volume before T9A's DELETE). These are
   VMS's own quota volume, for govax's reading of QUOTA.SYS and its
   ANALYZE to be checked against. Don't run step 1 again before subtask 3
   has read them.

## The first pass (2026-12-11)

`vax/dq164.raw`. S00 to M2A ran, and so did U6A, R7A, F8A, and T9A's
SHOW QUOTA steps. Three things went wrong:

- **M3A stopped** at `DISKQUOTA SHOW/DEVICE=DUA1:`, which has no owner
  and asks `_UIC: `. The script's Return only made it ask again. The rest
  of M3A was lost, and U4A's commands went to SYSMAN until the author got
  back to DCL, so all of U4A was lost too.
- **U5A never reached the limit.** M2A's REBUILD had given TESTER an
  entry with [0,0]'s 1000/100, because TESTER owns `[TESTER]`. M3A's ADD
  of 200/50 was DUPDSKQUOTA, and the append loop's 500-byte symbol was
  too long for a DCL command (`%DCL-W-TKNOVF`). The job's SHOW QUOTA
  lines still show what each file is charged. SYNCHRONIZE came after the
  job had ended (`%JBC-E-NOSUCHENT`), which did no harm.
- **T9A stalled** at its first MOUNT after a DISMOUNT. A plain DISMOUNT
  unloads RQ1, so MOUNT asked the operator for the volume. The run was
  stopped there, before T9A's DELETE of QUOTA.SYS and before Z99, so the
  identifier DQ164ID is still in the VAX's RIGHTSLIST. The author copied
  the container as the pass left it to `testdata/disks/dq164.vms`.

M3A's `REMOVE [0,0]` worked, though the manual says it can't, and the
`ADD [0,0]` after it made [0,0] 0/0. REBUILD and /REPAIR then gave new
entries 0/0.

## The second pass

`dq164b.script` starts from the volume as the first pass left it, and
does what that pass lost:

| Case | What |
| ---- | ---- |
| S00 | MK, the terminal, DQ164ID still in RIGHTSLIST |
| B0A | `dq164.dsk` attached and mounted: are quotas on after a plain MOUNT? |
| B3A | [0,0] put back to 1000/100; SHOW with no owner (answering `_UIC:` with `*`); /OUTPUT; DELETE and ADD of [300,4]; ADD with the defaults; ENABLE while on, DISABLE twice, ADD while off; the file dumped |
| B4A | The first pass's U4A, with owner changes to an owner over its quota ([300,1]) and one whose quota is 0 ([600,1]), and an owner change without EXQUOTA |
| B5A | U5A again: TESTER set to 200/50 by MODIFY; 250-byte records, at most 300; COPY of a file with data; a pause before SYNCHRONIZE |
| B6A | MODIFY below the usage, of an owner with usage ([300,3] after B4A, [300,1]) |
| B8A | The file dumped |
| B9A | T9A's mounts with DISMOUNT/NOUNLOAD; DELETE of QUOTA.SYS while quotas are on, last |
| Z99 | RQ1 detached, DQ164ID removed, the terminal and files put back |

To run it:

1. Don't make the container again: `testdata/disks/dq164.dsk` is the
   volume the first pass left (and `dq164.vms` its copy, which this pass
   doesn't touch).
2. Start simh behind the driver as before, with the new script and log:

        python3 testdata/tt143/ttprobe.py --ctrl-e --script testdata/dq164/dq164b.script --log testdata/dq164/vax/dq164b.raw -- vax <your simh .ini>

3. Log in as SYSTEM, check that DUA1: isn't mounted, and press Ctrl/\ at
   the `$ ` prompt. If a step stops at its timeout, get back to the
   prompt the case expects (`SYSMAN> ` or `$ `) before Ctrl/\. A MOUNT
   asking the operator for the volume means a drive was unloaded: Ctrl/Y,
   then Ctrl/E and `set rq1 online` (or detach and attach it again),
   `continue`.

It changes the VAX as the first pass does, and Z99 removes DQ164ID.
B9A's DELETE may take QUOTA.SYS off `dq164.dsk`; `dq164.vms` keeps the
first pass's volume.

### What the second pass found (2026-12-11)

Every case ran (`vax/dq164b.raw`). Together with the first pass, it
settles A.6's questions 1 to 9 of the phase doc, except two: which files
REBUILD charges, and when the overdraft is used. The phase doc's A.7 has
the answers. B9A's DELETE of QUOTA.SYS was refused (`-RMS-E-FLK`), so the
file is still on `dq164.dsk`.

The QUOTA.SYS block of each pass's volume is kept as a fixture, 512
bytes from LBN 122 (the file's one block): `vax/quota-pass1.bin` from
`dq164.vms`, the first pass's volume, and `vax/quota-pass2.bin` from
`dq164.dsk` after the second. Each matches the DUMP its pass logged.

## The third pass

`genscriptc.py` writes `dq164c.script`, which starts from `dq164.dsk` as
the second pass left it:

| Case | What |
| ---- | ---- |
| S00 | MK, the terminal |
| C0A | `dq164.dsk` attached and mounted; two FDL files |
| C1A | Each reserved file given an owner of its own, [700,1] to [700,22] (octal, by file number), then REBUILD: which are charged, and how much? The owners put back, REBUILD, the [700,*] entries removed |
| C2A | The overdraft at the console, without EXQUOTA: [710,1] at 10/20 appends to an open file in 5-block extends past the quota, then reopens it and makes new files while over |
| C3A | The same as TESTER in a batch job (200/50, from 198 by 5); then DISKQUOTA.EXE without privileges |
| C4A | DISKQUOTA.EXE: every command and its errors, a bare SHOW, /OUTPUT, HELP, Ctrl/Z, MCR with a command |
| C5A | DISKQUOTA.EXE's CREATE and REBUILD, with QUOTA.SYS renamed out of the way and put back; SYSMAN's ENABLE and REBUILD afterwards |
| Z99 | RQ1 detached, the terminal and files put back |

The utility's prompt is `DISKQ>` (the author's session, 2026-12-11);
the script waits for it, and types Return if it doesn't come in 20
seconds.

To run it:

1. Don't make the container again: use `testdata/disks/dq164.dsk` as the
   second pass left it.
2. Start simh behind the driver as before:

        python3 testdata/tt143/ttprobe.py --ctrl-e --script testdata/dq164/dq164c.script --log testdata/dq164/vax/dq164c.raw -- vax <your simh .ini>

3. Log in as SYSTEM, check that DUA1: isn't mounted, and press Ctrl/\ at
   the `$ ` prompt. If a step stops at its timeout, get back to the
   prompt the case expects (`DISKQ>`, `SYSMAN> `, or `$ `) before Ctrl/\.

It changes the VAX as the earlier passes do (TESTER's quota on DUA1:
only, the files it makes are deleted). C5A leaves QUOTA.SYS as it was.

### What the third pass found (2026-12-11)

Every case ran (`vax/dq164c.raw`) but the end of C4A: DISKQUOTA's HELP
gives no `Topic?` prompt, so the wait for one timed out, and HELP SHOW,
Ctrl/Z, the listing of the /OUTPUT files (DISKQUOTA has no /OUTPUT; it
made none), and the MCR line were lost. The phase doc's A.7 has the
answers: REBUILD skips files 1 to 3; an open file's first extend past
the quota is refused, its later extends allowed to quota plus overdraft;
QUOTA.SYS grows a block at a time; DISKQUOTA.EXE's words and messages.
`vax/quota-pass3.bin` is QUOTA.SYS's two blocks (LBN 160) from
`dq164.dsk` after the pass, as the log's DUMP shows them.

## The fourth pass

`genscriptd.py` writes `dq164d.script`, a few minutes on the volume the
third pass left. It asks for the definitions `IO$_ACPCONTROL`'s quota
functions need and govax's tables lack (the phase doc's subtask 8):
`$FIBDEF`'s control function codes and `FIB$L_CNTRLVAL` bits, and
`$DQFDEF`, the quota record. As Phase 161's third run did
(`testdata/prt161`), each macro is called with GLOBAL in a source of its
own, so real MACRO's object holds each name the macro defines, with its
value, and nothing of the macro's text:

| Case | What |
| ---- | ---- |
| S00 | MK, the terminal |
| D0A | `dq164.dsk` attached and mounted; `DUA1:[DEFS]` made |
| D1A | `DEF_FIB.MAR` (`$FIBDEF GLOBAL`) and `DEF_DQF.MAR` (`$DQFDEF GLOBAL`) typed in with CREATE, and assembled to `DUA1:[DEFS]*.OBJ` |
| Z99 | DUA1: dismounted, RQ1 detached, the terminal's width put back |

To run it:

1. Don't make the container again: use `testdata/disks/dq164.dsk` as the
   third pass left it.
2. Start simh behind the driver as before:

        python3 testdata/tt143/ttprobe.py --ctrl-e --script testdata/dq164/dq164d.script --log testdata/dq164/vax/dq164d.raw -- vax <your simh .ini>

3. Log in as SYSTEM, check that DUA1: isn't mounted, and press Ctrl/\ at
   the `$ ` prompt.
4. After simh has stopped, bring the objects back, decode them, and
   merge the values into govax's tables:

        go run ./cmd/govax --profile tbprobe --system-file none console < testdata/dq164/copyout.cmd
        go run testdata/dq164/decode.go
        go run ./internal/vmsdef/gen -values testdata/dq164/defined.txt

The pass adds `DUA1:[DEFS]` and its four files to the probe's volume,
and changes nothing on the system disk. If VMS 7.1 has no `$DQFDEF`
(an unrecognized statement), its object holds no names, and the record's
offsets stay the probe's dumps' (A.7's item 1).

### What the fourth pass found (2026-12-11)

Every case ran (`vax/dq164d.raw`). `$FIBDEF GLOBAL` assembled, and
`defined.txt` has its 266 names, among them every one subtask 8 needs:
`FIB$C_ENA_QUOTA` (9), `DSA_QUOTA` (10), `ADD_QUOTA` (11), `EXA_QUOTA`
(12), `MOD_QUOTA` (13), `REM_QUOTA` (14), `LOCK_VOL` (7), `UNLK_VOL`
(8), `FIB$W_CNTRLFUNC` (22), `FIB$L_CNTRLVAL` (24), and the bits
`FIB$V_ALL_MEM` (0), `ALL_GRP` (1), `MOD_USE` (2), `MOD_PERM` (3),
`MOD_OVER` (4). VMS 7.1's MACRO doesn't know `$DQFDEF`
(`%MACRO-E-UNRECSTMT`), so `def_dqf.obj` holds no names, and the quota
record's offsets stay those of the probe's dumps (A.7's item 1 of the
phase doc). `gen -values` merged the list: 151 names added, the 115
already in `internal/vmsdef` (from the definition files) all the same.

## Round 2 (the fifth pass)

The phase doc's subtask 10 asks A.6's last two questions on a volume
govax made:

- **Question 11**: does VMS 7.1 take govax's quota file as its own?
  `genvol` builds the sample volume of `internal/anldisk/damage`, labeled
  DQ164R2, gives some files to [200,201] (TESTER) and [300,1], makes and
  counts a quota file (DISKQUOTA CREATE and REBUILD), adds [300,2] with
  no files, sets TESTER's quota to 200 and 50, and writes two files with
  the quotas on, charged as they are written. govax's own view of it:

      %SYSMAN-I-QUOTA, disk quota statistics on device DUA2: --
      Node GOVAX
           UIC                  Usage        Permanent Quota   Overdraft Limit
      [0,0]                     0            1000              100
      [SYSTEM]                  230          1000              100
      [200,201]                 2            200               50
      [300,1]                   12           1000              100
      [300,2]                   0            22                2

  and ANALYZE/DISK_STRUCTURE writes nothing. VMS should show the same
  numbers (TESTER by name), find nothing to say, and change nothing with
  REBUILD.
- **Question 10**: `IO$_ACPCONTROL`'s quota functions from a VAX program.
  The volume carries `acpq164.mar` as `[SRC]ACPQ164.MAR`; VMS's MACRO
  and LINK build it, and it runs against the volume. Each request's IOSB,
  P3's length, FIB$L_WCC, and the entry returned are printed: what a
  wildcard walk's context holds and how it ends, MOD with each flag,
  MOD_USE without and with LOCK_VOL, REM's returned entry, DSA and ENA
  twice, ADD with a usage.

| Case | What |
| ---- | ---- |
| S00 | MK, the terminal |
| D0A | `dq164-r2.dsk` attached to RQ1 and mounted; SHOW DEVICE/FULL; the files with their sizes and owners |
| Q1A | SHOW QUOTA for SYSTEM and each owner; SYSMAN's DISKQUOTA SHOW *; ANALYZE/DISK_STRUCTURE; QUOTA.SYS's dumps |
| Q1B | DISKQUOTA REBUILD, SHOW * and ANALYZE again, QUOTA.SYS dumped |
| P2A | ACPQ164 assembled (with a listing), linked (with a map), and run with DQ$DISK defined as DUA1: |
| P2B | SHOW * and ANALYZE after the program |
| Z99 | DUA1: dismounted, RQ1 detached, the terminal's width put back |

To run it:

1. Make the volume: `go run ./testdata/dq164/genvol` (it replaces
   `testdata/disks/dq164-r2.dsk`; `.orig` keeps govax's bytes).
2. Make the script, if `genscripte.py` changed: `python3
   testdata/dq164/genscripte.py`.
3. Start simh behind the driver as before:

        python3 testdata/tt143/ttprobe.py --ctrl-e --script testdata/dq164/dq164e.script --log testdata/dq164/vax/dq164e.raw -- vax <your simh .ini>

4. Log in as SYSTEM, check that DUA1: isn't mounted, and press Ctrl/\ at
   the `$ ` prompt.

The round adds `[SRC]ACPQ164.OBJ`, `.LIS`, `.MAP`, and `.EXE` to the
volume, and the program adds and removes [300,11] to [300,14]; it
changes nothing on the system disk. If the program stops at a request
(a hang, an access violation), note the last line printed and press
Ctrl/\ to go on.

### What round 2 found

The run is `vax/dq164e.raw` (2026-12-11). `dclcmd`'s
`TestQuotaProbeRound2` replays its Q1A, Q1B, P2A, and P2B on the same
volume, made again by `damage.BuildQuotaProbeVolume`, every line held
to VMS's (DUMP and DIRECTORY, which carry the run's dates, aside; the
node's name, ANALYZE's start line, and TESTER's name made the test
system's).

- **Question 11: VMS takes govax's quota file as its own.** SHOW QUOTA
  gave each owner the numbers govax gives (TESTER as [PROT93,TESTER]),
  $STATUS `%X00030001`; SYSMAN's table was govax's; ANALYZE/DISK_STRUCTURE
  wrote nothing, $STATUS `%X00000001`; REBUILD changed nothing, the
  file's block the same byte for byte. One thing govax had wrong: the
  table's rows are 70 columns, the overdraft column 13 wide where govax
  made it 12 (DISKQUOTA's rows, 62 columns, the same). Round 1's logs
  show it too; their tests had been written by hand without the space.
- **Question 10: `IO$_ACPCONTROL`.** The program's UICs were written as
  `^X012C000B` and so on, so "[300,11]" in its labels is group 300
  decimal, [454,13] in VMS's octal (as P2B's ANALYZE named it). VMS's
  answers, where govax differed:
  - **FIB$L_WCC** is the entry's record number in QUOTA.SYS, counting
    from 1: the program's entries were records 6 to 8 (after [0,0],
    [SYSTEM], TESTER, [300,1], and [300,2]), and the walk gave 6, 7, 8.
    The walk's end, `SS$_NODISKQUOTA`, leaves the file's record count
    there (16, its one block's). govax's slot plus one was the record
    number already; the end left the context unchanged.
  - **ADD keeps the transfer block's usage** (7, shown by EXA). govax
    made it 0.
  - **REM of an entry whose usage isn't 0** removes it, the status
    `SS$_OVRDSKQUOTA` (`%X00000669`, a success); with a usage of 0,
    `SS$_NORMAL`.
  - **MOD_USE without LOCK_VOL** is `SS$_ACCONFLICT` (`%X00000800`), not
    govax's `SS$_BADPARAM`.
  - **ENA with no file ID in the FIB** is `SS$_NOSUCHFILE`
    (`%X00000910`), twice; the quotas stayed off, so every request after
    was `SS$_QFNOTACT` and P2B's SYSMAN said so. govax had opened
    QUOTA.SYS whatever the FIB said.
  - The rest was as govax had it: ADD of an owner with an entry
    `SS$_DUPDSKQUOTA`, EXA of none `SS$_NODISKQUOTA`, the returned
    entry's flags 1 and length 32, a single owner's request leaving WCC 0
    (the program cleared it first, so whether VMS writes it there isn't
    shown), MOD with each flag and with none, a wildcard MOD changing one
    entry a request, LOCK_VOL and UNLK_VOL twice each `SS$_NORMAL`, DSA
    and DSA again (`SS$_QFNOTACT`).
- **P2B**: with the quotas off, ANALYZE/DISK_STRUCTURE still read
  QUOTA.SYS and said INCQUOTA for [454,13], 5 blocks where it has none
  (the usage MOD_USE gave), owner by number.
