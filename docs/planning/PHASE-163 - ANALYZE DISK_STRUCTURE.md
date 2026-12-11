# Phase 163 — ANALYZE/DISK_STRUCTURE

**Status:** planned 2026-12-10, from the author's request below. Part A
(the survey) and Parts B and C written 2026-12-10. "Where things stand",
after the progress log, is the follow-up list.

The author's request (2026-12-10): implement ANALYZE/DISK [/REPAIR] in
govax, comparable to VMS's for ODS-2 volumes. Mostly, a way to validate
and fix INDEXF.SYS and directories' file IDs falling out of step, files
lost from directories, and a storage bitmap that's wrong, especially
after a crash kept it from being written.

## Goal

`ANALYZE/DISK_STRUCTURE device:` checks a mounted ODS-2 volume as VMS's
Analyze/Disk_Structure utility does, reporting each problem with VMS's
message, and with `/REPAIR` fixes what VMS's fixes, the way VMS's fixes
it: the storage bitmap and the index file bitmap rebuilt from the
headers, directory entries naming no file removed, back links set, lost
files entered in `[SYSLOST]`. `/CONFIRM`, `/LIST`, `/OUTPUT`, `/USAGE`,
`/READ_CHECK`, `/STATISTICS`, and `/RECORD_ATTRIBUTES` as on VMS. And a
host command, `govax analyze --disk-structure CONTAINER [--repair]`, for
a container that isn't mounted, the usual state after a crash.

## Part A — the survey (2026-12-10)

### A.1 The references

- *HP OpenVMS System Management Utilities Reference Manual: A–L*
  (`~/Documents/Technical Doc/VMS/VMS SysAdmin I.pdf`; its file name
  hides it): chapter 3, Analyze/Disk_Structure, every qualifier with an
  example; appendix D, the eight stages and an annotated run; appendix
  E, the usage file's records. A DIGITAL/HP manual, usable under the
  clean-room rules.
- *OpenVMS System Messages and Recovery Procedures Reference Manual*,
  A–L and M–Z (OpenVMS 8.3's archived set,
  `https://www.digiater.nl/openvms/doc/alpha-v8.3/ovms_archived/OVMS_MSG_REF_AL.PDF`
  and `..._MZ.PDF`, read with the author's leave, 2026-12-10; not
  committed): every ANALDISK message with its explanation and what the
  utility does about it (A.4).
- The DCL Dictionary only points to the utilities manual.
- **Real VMS output already in the repository:** Phase 88's VMS round
  ended with `ANALYZE/DISK_STRUCTURE/LIST=DISK.LIS` on a govax-made
  volume (`testdata/vms88/vax/vms88.log`, the end, and `disk.lis`), VMS
  7.1. It shows the facility is **ANALDISK** on 7.1 (the utilities
  manual's examples say VERIFY, a later name), seven messages' exact
  texts and severities, the layout of a two-line message (a tab before
  the second line), the order of the stages' output, `$STATUS`
  `%X00000001` after warnings, and the `/LIST` file's layout:

  ```
  %ANALDISK-I-OPENQUOTA, error opening QUOTA.SYS
  -SYSTEM-W-NOSUCHFILE, no such file
  %ANALDISK-W-FUTCREDAT, file (1,1,1) [000000]INDEXF.SYS;1
  	creation date is in the future
  %ANALDISK-W-ALLOCCLR, blocks incorrectly marked allocated
  	LBN 147561 to 147578, RVN 1
  %ANALDISK-W-BADDIR, directory [ODD] has invalid format
  -ANALDISK-I-BAD_DIRSIZE, directory record has invalid size
  %ANALDISK-W-LOSTHEADER, file (248,1,1) ODD.FDL;1
  	not found in a directory
  %ANALDISK-W-FREESPADRIFT, free block count of 268863 is incorrect (RVN 1);
  	the correct value is 268560
  ```

  (FUTCREDAT and FUTREVDAT for every file: the simh VAX's clock was
  behind the Mac's that day.)
- `tools/odscheck` (2026-11-22, Phase 111): the raw-block checker kept
  as this phase's seed: headers' checksums, numbers, areas and maps; no
  block claimed twice; extension chains; back links; each directory's
  contiguity, records, order and FIDs; BITMAP.SYS against the maps
  (ods2's `volume.AnalyzeDisk`).

### A.2 What VMS's utility does

VMS's ANALYZE/DISK_STRUCTURE (image VERIFY.EXE) works in eight stages,
by appendix D; every message belongs to one, and they print in stage
order:

1. **The volume:** the home block (and the alternate), the storage
   control block (SCB, BITMAP.SYS's VBN 1), VOLSET.SYS for a volume
   set, the index file's primary and alternate headers.
2. **The quota file:** QUOTA.SYS copied, a new one begun. No quota
   file: OPENQUOTA, an informational message (A.1's log).
3. **The headers:** each header INDEXF.SYS holds, its FID, checksum,
   areas, map, dates, extension headers and their sequence; the
   high block and end of file block against the map. It builds the
   maps the later stages use: valid file numbers, lost file numbers
   (every valid file until a directory names it), directories,
   extension links, multiply allocated clusters, allocated clusters,
   the new storage bitmap, back links good and bad.
4. **The storage bitmap:** BITMAP.SYS against stage 3's map:
   ALLOCCLR (marked allocated, no file's), ALLOCSET (marked free, a
   file's); MULTALLOC (a block two files claim); written back with
   /REPAIR.
5. **The directories:** a walk from the MFD: every directory's records
   (BADDIR, with a second message saying how), each entry's FID
   (BADDIRENT: no such file or the wrong sequence; removed), each
   file's back link against the directory that names it (BACKLINK;
   set). Lost directories get a parent if one is found.
6. **Lost files:** each valid file no directory named (LOSTHEADER),
   entered in `[SYSLOST]` with /REPAIR, unless stage 5 found a
   directory error (LOSTSCAN: then none are entered, since a bad
   directory's files would look lost) or a directory couldn't be read
   (NOPRIVDIRSUM).
7. **Quotas:** QUOTA.SYS against what stage 3 counted (INCQUOTA).
8. **Deferred work:** what earlier stages couldn't do in place: lost
   files entered, QUOTA.SYS and VOLSET.SYS updated.

Qualifiers (chapter 3): `/REPAIR` (default /NOREPAIR: nothing written),
`/CONFIRM` (with /REPAIR: "Repair this error? (Y or N): " before each
repair; output forced to SYS$OUTPUT), `/LIST[=file]` (the index file's
listing: FID, name, owner; default SYS$OUTPUT, type .LIS),
`/OUTPUT[=file]` (where the error messages go; /NOOUTPUT none),
`/USAGE[=file]` (the disk usage accounting file, USAGE.DAT: an
identification record, then a record per file; appendix E),
`/READ_CHECK` (every allocated block read twice), `/STATISTICS`
(STATS.DAT: header and name statistics), `/RECORD_ATTRIBUTES` (with
/REPAIR: inconsistent record attribute bits cleared, BAD_RECATTR),
`/HOMEBLOCKS` (with /REPAIR: old home blocks erased), `/LOCK_VOLUME`
(Alpha only), `/SHADOW` (shadow sets). Which of these VMS 7.1 on a VAX
has is a probe question (A.6).

Access: a scan needs read access to every file and write access to
INDEXF.SYS and BITMAP.SYS (to flush their caches); a repair needs
read, write and delete access to every file, and to lock the volume:
a system UIC, SYSPRV, or the volume's owner (LOCKVOL). A repair locks
the volume against changes; a scan doesn't, and may report false
problems on a busy volume. A volume write-locked: NOREPAIR.

Ctrl/C or Ctrl/Y ends it; CONTINUE can't resume it.

### A.3 What govax has

- **ods2** (`github.com/tucats/ods2`, used only through `internal/rms`)
  mounts a container (`volume.Mount`), reads and writes its blocks
  (`Device.Container`, a `diskimage.Container`, writable as a
  `WritableContainer`), and has the write paths a repair needs:
  `Bitmap.MarkAllocated`/`MarkFree`/`Flush`,
  `IndexBitmap.MarkAllocated`/`MarkFree`/`Flush`, `UpdateHeader`,
  `DeleteHeader`, `Directory.Insert`/`Remove`, `CreateDirectory`.
  `volume.AnalyzeDisk` and `RepairDisk` compare and rebuild BITMAP.SYS
  (not used by govax today). `ondisk` decodes and encodes the
  structures: home block, header, retrieval pointers, ident area,
  directory blocks, checksums.
- **Caches.** A device's storage and index bitmaps are cached once
  opened, and govax flushes both after every operation that changes
  them (create, extend, delete, purge, create directory, BACKUP's
  restore); every accessed file's `File` is shared by its accessors
  (`Device.accessed`). So between operations the disk is current, and
  a crash leaves damage only from the operation it interrupted: a
  header written but not yet entered in a directory (a lost file), an
  entry removed but the header not yet freed (a lost file), a header
  freed but its blocks not yet (ALLOCCLR), blocks allocated in the
  map before the bitmap was flushed (ALLOCSET, the dangerous one: the
  blocks could be handed out again).
- **The machine runs one thing at a time** (`VAX-VMS-INTERNALS.md`,
  the system loop): a command done in Go runs while no process steps,
  in single-user and multiuser govax alike, so for its duration
  nothing else touches the volume: the lock VMS takes for /REPAIR,
  for both kinds of run.
- **No disk quotas**: no govax volume has QUOTA.SYS (stages 2 and 7
  have nothing to do but say so).
- **Free space** is counted from the bitmap each time it's asked
  (`volume.Stats`); govax keeps no free count to drift.
- **ods2's INITIALIZE** writes the alternate home block and the
  alternate index file header (stage 1 can check both).
- **One volume, one device**: govax mounts no volume sets (RVN is
  always 1) and no shadow sets; its volumes are ODS-2.
- `cmd/govax`'s `analyze` subcommand does ANALYZE/OBJECT and /IMAGE
  from the host.
- `internal/anl` holds ANALYZE's reports for objects, images, and RMS
  files.

### A.4 The messages

From the messages manual (texts as it gives them, `'n'` an argument),
with what the utility does about each; **bold** where A.1's VMS 7.1 log
has the text and severity. A message naming a file has a second line
(A.1's layout: `file (n,s,r) name`, then the text after a tab).

| Message | Text | Stage | Repair |
| ------- | ---- | ----- | ------ |
| CHKPRIHOME | invalid primary home block, VBN n, RVN n | 1 | rebuilt |
| CHKALTHOME | invalid alternate home block, VBN n, RVN n | 1 | refreshed from the primary |
| FINDHOME | no valid home block, RVN n | 1 | none (fatal) |
| CHKSCB | invalid storage control block, RVN n | 1 | rebuilt |
| BADBITMAP | BITMAP.SYS too small or not contiguous, RVN n | 1 | none |
| PRIIHDBAD | invalid primary index file header, RVN n | 1 | refreshed from the alternate |
| ALTIHDBAD | invalid alternate index file header, RVN n | 1 | refreshed from the primary |
| FINDIHD | no valid index file header, RVN n | 1 | none (fatal) |
| READBOOT, READHOME, READSCB, READIBMAP, READSBMAP | error reading ... | 1 | rewritten (may clear it) |
| **OPENQUOTA** (I) | error opening QUOTA.SYS | 2 | none |
| BADHEADER | file (fid) name / invalid file header | 3 | rewritten as a deleted header |
| — with one of | AC_LSS_MP, BAD_MPOFFSET, RS_LSS_AC (an area's offset out of order), FIDNUM_ZERO, HEADER_DEL, DELHEADER_BUSY ("deleted file header marked busy in index file bitmap"), INVHEADER_BUSY | 3 | |
| MAPAREA | file (fid) name / invalid map area | 3 | none |
| **FUTCREDAT** (W), FUTREVDAT, FUTBAKDAT | ... creation (revision, backup) date is in the future | 3 | set to now |
| DELHEADER | ... marked for delete | 3 | deleted |
| BBLHEADER | ... contains suspected bad blocks | 3 | none |
| LOCKHEADER | ... deaccess locked | 3 | with /CONFIRM, unlock or delete |
| BADEFBLK | ... inconsistent EFBLK and map area | 3 | end of file set to the end of the allocation |
| BADHIBLK | ... inconsistent HIBLK and map area | 3 | high block set to the allocation |
| INVEXTFID | ... invalid extension file header forward link | 3 | none |
| INVEXTHDR | ... invalid extension file header sequence | 3 | the link to it cleared |
| INVEXTBACK | ... invalid extension file header back link | 3 | set to the primary header |
| WRONGOWNER | ... inconsistent extension file header owner UIC | 3 | |
| MULTEXTHDR | ... multiply allocated extension file header | 3 | none |
| LOSTEXTHDR | ... lost extension file header | 3 (5) | deleted, its blocks freed (ALLOCEXT) |
| DIRNAME | directory file name is not named '.DIR;1' | 3 | none |
| BAD_RECATTR | ... record format, inconsistent file attributes | 3 | with /RECORD_ATTRIBUTES, bits cleared |
| **ALLOCCLR** (W) | blocks incorrectly marked allocated / LBN n to n, RVN n | 4 | marked free (no /CONFIRM) |
| ALLOCSET | blocks incorrectly marked free / LBN n to n, RVN n | 4 | marked allocated (no /CONFIRM) |
| ALLOCEXT | blocks allocated to lost extension file header ... | 4 | marked free |
| MULTALLOC | ... multiply allocated blocks VBN n to n LBN n to n, RVN n | 4 | none |
| **BADDIR** (W) | directory dir has invalid format | 5 | none |
| — with one of | **BAD_DIRSIZE** (-I), "directory record has invalid size"; others not in the manual | 5 | |
| BADDIRENT | invalid file identification in directory entry spec | 5 | entry removed |
| BACKLINK | incorrect directory back link spec | 5 | back link set |
| OPENDIR, READDIR | error opening (reading) directory dir | 5 | none |
| NOPRIVDIRSUM | some directories protected against access cannot recover lost files | 5 | none |
| **LOSTHEADER** (W) | ... not found in a directory | 6 | entered in [SYSLOST] (with /CONFIRM: or deleted) |
| LOSTSCAN | due to directory errors, lost files will not be entered | 6 | |
| CREATELOST, ENTERLOST | error creating [SYSLOST], entering the file | 6 | |
| INCQUOTA | QUOTA.SYS indicates n blocks used, actual use is n blocks for [uic] | 7 | |
| **FREESPADRIFT** (W) | free block count of n is incorrect (RVN n); / the correct value is n | 8 | the count corrected |
| LOCKVOL | error locking volume set - /REPAIR canceled | start | |
| NOREPAIR | one or more volumes write locked - /REPAIR canceled | start | |
| INVDEVICE | invalid device name | start | |
| OPENINDEX, OPENBITMAP | error opening INDEXF.SYS (BITMAP.SYS), RVN n | start | |
| READHEADER, WRITEHEADER, READFILE, OPENFILE, REMOVE, DELETE, WRITE... | an I/O error, with the system's message | any | |

Not in either manual: FREESPADRIFT and BAD_DIRSIZE (A.1's log has
both), BADDIR's other second messages, and BAD_FIDSEQ, a forum post's
(a directory entry's sequence number not the header's; the probe will
say).

### A.5 Where govax differs, by necessity

- **ODS-2, one volume, no shadowing**: VOLSET.SYS, RVNs past 1, and
  /SHADOW have nothing to work on.
- **No quotas**: OPENQUOTA every run (as VMS printed for vms88's
  volume), nothing else from stages 2 and 7.
- **No free count to drift**: FREESPADRIFT never appears; SHOW
  DEVICE's free count is always the bitmap's. *(Corrected by the probe,
  A.7: VMS 7.1 gave FREESPADRIFT whenever the bitmap's repairs would
  change the free count, its first number the bitmap's; govax gives it
  so.)*
- **No reading twice**: a container's block reads the same each time,
  so /READ_CHECK finds only blocks a container can't supply (a map
  past its end).

### A.6 What the references leave open (the probe)

1. A clean run's whole output on a govax volume (is OPENQUOTA all?),
   with `$STATUS`; the same with /REPAIR. Whether anything says a stage
   began or the run ended.
2. Severities and second lines of every message a probe volume can
   provoke (A.4's unbolded rows), BADDIR's second messages, and the
   order within a stage (by file number? by LBN?).
3. How a file is named in each message: stage 3's names had the
   directory (`[000000]INDEXF.SYS;1`, from the back link?), LOSTHEADER's
   didn't (`ODD.FDL;1`); the utilities manual shows `[]X.X;1` too.
4. **A valid header whose index file bitmap bit is clear** (a crash
   between writing a header and flushing the bit), and **a set bit
   over a free header slot**: what VMS reports and repairs. This
   decides whether a repair saves or frees a file a crash half made.
5. What /REPAIR does in detail: `[SYSLOST]`'s owner, protection and
   back link; the name and version a lost file is entered under; the
   lost file's back link afterwards; a BADDIRENT entry's removal; the
   repaired bitmap; whether a second run is then clean.
6. /CONFIRM's prompts for each kind of repair (LOSTHEADER's choices).
7. Which qualifiers VMS 7.1 VAX has (/HOMEBLOCKS, /LOCK_VOLUME,
   /SHADOW, /RECORD_ATTRIBUTES, /STATISTICS), and /LIST's first line:
   vms88's said "on DISK.LIS", the list file, where the manual's says
   "on DLA2:".
8. /USAGE's records' bytes (`$USGDEF`'s offsets aren't in govax's
   tables), and /STATISTICS' file, if 7.1 has it.
9. A user without privileges (TESTER, in a batch job): what a scan
   says, and /REPAIR's LOCKVOL.
10. ANALDISK's condition values, if `$STATUS` ever shows one (a fatal
    run: a device that isn't a disk, INVDEVICE).

### A.7 What the probe settled (2026-12-10)

The probe ran on the simh VAX, VMS 7.1 (`testdata/ana163/vax/ana163.raw`;
its first, hung run is `ana163-run1.raw`). The progress log has each
answer in full; in brief, by A.6's question:

1. *A clean run*: the start line (`Analyze/Disk_Structure for
   _SIMVAX$DUA1: started on ...`, then a blank line), OPENQUOTA alone,
   `$STATUS` %X00000001. Nothing marks a stage or the end. /REPAIR's
   start line is `Analyze/Disk_Structure/Repair for ...`; /LIST has
   none, /NOOUTPUT drops only it. `TestProbeOracle`.
2. *Messages*: every one the volumes provoked, with its severity and
   second lines, is in `vmsdef/anldisk.go` (several texts corrected,
   BAD_CHECKSUM, IDLEHEADER_BUSY, BAD_DIRHEADER, BAD_DIRFIDSEQ,
   BADDIRATTR and its reasons added); within a stage, by file number;
   FREESPADRIFT last.
3. *Names*: stage 3's messages name the file with its directory, but
   DELHEADER and BADHIGHWATER (and LOSTHEADER) the name alone; after an
   extension chain, the last header read.
4. *A valid header with its bit clear* is reported by nothing (the file
   is in use); a set bit over a free slot is BADHEADER with
   IDLEHEADER_BUSY or DELHEADER_BUSY, and /REPAIR clears it. govax sets
   the clear bit on /REPAIR (unconfirmed).
5. *What /REPAIR does*: subtask 6's log entry: [SYSLOST] (owner [1,4],
   `(S:RWE,O:RWE,G:RE,W:)`, made in the MFD), each lost file entered
   under its header's name, its back link set to [SYSLOST]; BADDIRENT's
   entry removed; BADDIR's block cut at the bad record; the bitmap
   corrected; deleted headers in two forms. A second scan was clean but
   for what nothing repairs, and on VMS a FREESPADRIFT and a
   FIDNUM_ZERO its own repair left. `TestProbeRepairOracle`.
6. */CONFIRM*: "Repair this error? (Y or N): ", and for a lost file
   that isn't a directory "Repair this error (D to delete)? (D, Y or
   N): "; BADDIR asked before its message; the bitmap's repairs and
   LOSTEXTHDR never asked.
7. *Qualifiers*: VMS 7.1 VAX has /CONFIRM, /HOMEBLOCKS, /LIST, /OUTPUT,
   /READ_CHECK, /RECORD_ATTRIBUTES, /REPAIR, /USAGE; not /LOCK_VOLUME,
   /SHADOW, or /STATISTICS (IVQUAL). /LIST's title names the list file
   as typed, or nothing at the terminal.
8. */USAGE*: the records' bytes, which subtask 7 writes
   (`TestUsageOracle`); /STATISTICS doesn't exist on 7.1.
9. *An unprivileged user*: a scan is OPENINDEX over NOPRIV; /REPAIR
   prints its start line, then LOCKVOL (E, "cancelled") over NOPRIV, then
   the scan's OPENINDEX.
10. *Condition values*: facility 165; GETDVI 6, INVDEVICE 7, OPENINDEX
    10, each fatal with STS$M_INHIB_MSG set in `$STATUS`.

Left open, and logged as unconfirmed where govax chose: the other
messages' numbers; READCHECK; which record attributes are inconsistent;
what /HOMEBLOCKS reports of an old home block; a lost file's directory
in the usage file.

## Part B — decisions

1. **Messages are VMS 7.1's**: facility ANALDISK; texts and severities
   from the 7.1 log where it has them, the messages manual's texts
   otherwise, until the probe; two-line messages as the log lays them
   out (the second line after a tab). Condition values govax's, counted
   down from the top of the facility's range as BACKUP's were
   (`internal/vmsdef/backup.go`), unless the probe shows VMS's
   (unconfirmed until then). In `internal/vmsdef`, a table of its own.
   *(Revised by the probe: facility 165, and VMS's numbers for GETDVI,
   INVDEVICE, and OPENINDEX; A.7.)*
2. **A new package, `internal/anldisk`, is the utility's engine**: the
   stages over a volume's raw blocks, reading through a small
   interface (read a block, the volume's size), decoding with ods2's
   `ondisk`, the one package beside `internal/rms` that uses more of
   ods2 than its leaf types (CLAUDE.md lists it). It knows nothing of
   RMS, DCL, or the machine. Its result is the findings in VMS's order,
   each with its message, arguments, and the repair it calls for, and
   the listing's, usage file's and statistics' data. `tools/odscheck`'s
   checks move into it; odscheck stays, a separate check by separate
   code, its comment pointing to the command.
3. **Repairs go through ods2's write paths**: the engine asks a
   `Repairer` (an interface) for each one, and `internal/rms`
   implements it with `Bitmap`, `IndexBitmap`, `UpdateHeader`,
   `DeleteHeader`, `Directory.Insert`/`Remove`, and `CreateDirectory`,
   so ods2's caches stay true. Stage 1's repairs (home blocks, SCB,
   the index file's headers), which ods2 has no path for and caches
   nothing of but the home block, are written raw, before the rest,
   and the volume is remounted after them. *(As built, subtask 6: the
   engine decides every repair as it reports, `Report.Apply` carries
   them out through a `Writer`, and stage 1's raw writes come before
   ods2 mounts the volume, lazily, so there is no remount.)*
4. **The device must be mounted**, as on VMS (a device not mounted:
   VMS's error, from the probe). First, rms flushes the volume's bitmap
   caches and every open file's header; the command then runs as one
   step of the machine, so a scan is as safe as VMS's locked repair.
   A file open for write is in flux: its end of file isn't checked
   (unconfirmed; VMS checks it, and may report it falsely).
5. **The host command** `govax analyze --disk-structure CONTAINER
   [--repair] [--list] [--usage FILE]` runs the same engine on a container
   no one has mounted, mounting it privately (writable only with
   --repair): the way to check or mend a volume before mounting it
   after a crash, or one govax can't mount.
6. **Access as VMS**: a scan needs read access to INDEXF.SYS and
   BITMAP.SYS and write access to both (as the manual says); a
   directory the user can't read is skipped, and lost files aren't
   entered (NOPRIVDIRSUM). /REPAIR needs a system UIC, SYSPRV, or the
   volume's ownership (else LOCKVOL), and a volume mounted for write
   (else NOREPAIR). The raw reads go through rms's checks
   (`TestNoUncheckedAccess`).
7. **Repairs are the messages manual's** (A.4's last column), with
   /CONFIRM asking before each one the manual doesn't exempt
   (ALLOCCLR, ALLOCSET, ALLOCEXT and LOSTEXTHDR it ignores /CONFIRM
   for).
8. **Lost files and LOSTSCAN as VMS**: a lost file is entered in
   `[SYSLOST]` (made if missing) under its header's name, only when
   stage 5 found no directory error and read every directory.
   *(Revised by the probe: VMS 7.1 entered lost files after a BADDIR
   (ANA3) and never gave LOSTSCAN; only a directory it couldn't read
   (NOPRIVDIRSUM) keeps lost files out. A BACKLINK file is entered in
   [SYSLOST] too.)*
9. **`$STATUS` is SS$_NORMAL** when the run ends, whatever it found
   (A.1: `%X00000001` after warnings); a run that can't start returns
   its error.
10. **/LIST is laid out as `disk.lis`**: a title line, the time, a blank
    line, then per file `(nnnnnnnn,sssss,rrr)`, two spaces, the name and
    version padded to the owner's column, the owner.
11. **Not done**: FREESPADRIFT (A.5; *given after all, A.7*), volume sets, /SHADOW, quotas, and
    MOUNT's rebuild (MOUNT/REBUILD, SET VOLUME/REBUILD, SHOW
    DEVICES/REBUILD_STATUS): govax keeps no allocation caches between
    operations, so a crash leaves no cached space to recover, only the
    damage ANALYZE/DISK_STRUCTURE/REPAIR mends.

## Part C — subtasks

1. The plan: this survey, decisions, and subtasks; PLAN.md's index
   (done 2026-12-10).
2. **Damage** for tests and the probe: a test helper package
   (`internal/anldisk/damage`) that makes a govax volume's known
   problems by editing its raw blocks, one function per problem (a
   header's checksum, an area offset, an index bit cleared or set, a
   bitmap range set or cleared, a block claimed twice, an entry naming
   a free file or the wrong sequence, a removed entry, a wrong back
   link, a future date, an end of file past the map, a file marked for
   delete, an extension chain broken or lost, a bad directory record,
   a directory not named .DIR;1) (done 2026-12-10).
3. **The probe**, `testdata/ana163`: probe volumes made with subtask
   2's helpers (a clean one, and one per kind of damage, so that one
   problem doesn't hide another: headers, the bitmaps, directories,
   lost files), a ttprobe script running ANALYZE/DISK_STRUCTURE on
   each (report, /LIST, /USAGE, the qualifiers tried, /REPAIR, the
   report again, a TESTER batch job), and the README. **Needs the
   author's simh run.** (Prepared 2026-12-10.)
4. **The engine's checks**: stage 1 (home blocks, SCB, index headers),
   stage 3 (headers, maps, dates, extension chains), stage 4
   (bitmaps), stages 5 and 6 (the directory walk, back links, lost
   files), each finding with its message; tests on subtask 2's damage.
   (done 2026-12-10)
5. **The command**: ANALYZE/DISK_STRUCTURE in CONSOLE.DCL, `dclcmd`'s
   Context method, rms's reader (flushes, access checks), the messages
   in vmsdef, /OUTPUT and /LIST; the host command, without --repair.
   (done 2026-12-10)
6. **/REPAIR**: rms's `Repairer`, /CONFIRM, `[SYSLOST]`, LOCKVOL and
   NOREPAIR, stage 1's raw repairs and the remount; the host command's
   --repair; tests that cut an operation short (a crash) and mend it.
   (done 2026-12-10)
7. **/USAGE, /STATISTICS, /READ_CHECK, /RECORD_ATTRIBUTES**, as the
   probe shows them. (/STATISTICS dropped, VMS 7.1 not having it, and
   /HOMEBLOCKS taken; done 2026-12-10)
8. **The probe's answers**: A.6 settled in A.7, the decisions adjusted,
   govax's output on the probe volumes held to VMS's logs by an oracle
   test. (done 2026-12-10)
9. **Docs**: USERS-GUIDE.md, HELP ANALYZE /DISK_STRUCTURE,
   VAX-VMS-INTERNALS.md (how the stages see a volume), odscheck's
   comment, PLAN.md's summary. (done 2026-12-10)

## Progress log

### 2026-12-10

- Subtask 1: the survey (Part A), from the utilities manual's chapter
  3 and appendices D and E, the messages manual's ANALDISK entries,
  Phase 88's VMS run, odscheck, and ods2's volume package; the
  decisions and subtasks.
- Subtask 2: `internal/anldisk/damage`. `Open` edits a container's raw
  blocks (the volume must not be mounted); the edits are a function per
  problem, named for VMS's message (`BadChecksum`, `SetAreaOffsets`,
  `FreeHeader`, `SetSequence`, `SetBacklink`, `SetDate`,
  `SetEndOfFile`, `SetHighBlock`, `SetCharacteristics`,
  `SetExtension`, `SetSegment`, `MoveExtent`, `SetIndexBit`,
  `SetBitmap`, `RemoveEntry`, `SetEntryFid`, `SetFirstRecordSize`), a
  header's checksum set again after each edit but `BadChecksum`'s.
  `BuildSample` makes the volume they're tried on, through govax's RMS:
  an RX33 (2,400 blocks, cluster 1) with `[A]` (two versions of
  SMALL.TXT, NOTES.TXT, and MANY.DAT), `[A.B]`, `[C]` (40 files, a
  directory of two blocks), and `[D]`. MANY.DAT is written into a
  hundred one-block holes left in a full volume, so it's about ninety
  extents and has an extension header (ods2 allocates the largest free
  run first, so the volume's tail is filled before the holes are made).
  odscheck finds the sample clean: 62 headers, 5 directories, 0
  problems.
- Subtask 3, prepared: `testdata/ana163`. `gen` makes five sample
  volumes, ANA0 whole and ANA1 to ANA4 each with one kind of damage
  (headers; bitmaps and allocation; directories; lost files), and
  `volumes.txt`, what it did, by file number. odscheck sees each
  volume's damage but ANA4's lost files and ANA2's lost extension
  header, which it doesn't look for (the engine must). `genscript.py`
  writes `ana163.script`: each volume attached to RQ1 by simh's own
  commands (Ctrl/E, so the run needs `--ctrl-e`), mounted, scanned,
  listed, repaired (with /CONFIRM on two volumes, the answers typed
  ahead), scanned again, its files and some headers shown; on ANA0,
  every qualifier tried, /USAGE dumped, and a batch job as TESTER.

- Subtask 4: `internal/anldisk`. `Analyze(disk, options)` reads a
  volume through a `Disk` (a block reader the caller gives it, so the
  engine needs no rms and tests read a container) and returns a
  `Report`: its findings in VMS's stage order, each with its ANALDISK
  identifier, FAO arguments, second-line reasons, and the `Repair`
  subtask 6 will carry out; and what stage 3 learned of each file,
  which /USAGE will need. The messages are `vmsdef/anldisk.go`'s table
  (facility ANALDISK, govax's own codes), and `vmsdef.FormatMessage`
  now knows `!/` and `!_`, the two-line messages' newline and tab.
  Stage 1 finds the home block (and checks the alternate), both index
  file headers, the index file's map and bitmap, and BITMAP.SYS's SCB;
  stage 2 reports OPENQUOTA (no quota file, as VMS on every govax
  volume); stage 3 judges each header (BADHEADER's reasons), then its
  map, dates, characteristics, end of file, and extension chain, and
  claims each cluster for its file; stage 4 holds BITMAP.SYS to the
  claims (ALLOCCLR, ALLOCSET, MULTALLOC, ALLOCEXT); stage 5 walks from
  the MFD (BADDIR, BADDIRENT, BACKLINK, directory name order), then
  each directory nothing reached; stage 6 names each valid file no
  directory entered (LOSTHEADER) and each extension header no chain
  reached (LOSTEXTHDR). Unconfirmed until the probe: a header whose
  index file bit is clear is taken as free (A.6's question 4), so its
  clusters are ALLOCCLR's (marked allocated, no file's) and its
  directory entries BADDIRENT's; a set bit over a free slot is
  BADHEADER;
  LOSTHEADER follows a BADDIR as VMS 7.1 did in Phase 88's run.
  `TestCleanSample` holds the sample to OPENQUOTA alone; `TestFindings`
  has a case per kind of damage.

- Subtask 5: the command. CONSOLE.DCL's ANALYZE has /DISK_STRUCTURE
  (syntax `analyze_disk_structure`: DEVICE, /OUTPUT[=file],
  /LIST[=file]); `dclcmd`'s `AnalyzeDiskStructure` resolves the device
  as DISMOUNT does (NOSUCHDEV, DEVNOTMOUNT), makes sure of the output
  files first (OPENOUT, ANALDISK-F, unconfirmed), asks rms, and sends
  the messages to SYS$OUTPUT or /OUTPUT's file, then the listing to
  SYS$OUTPUT or /LIST's file (both type .LIS); `$STATUS` SS$_NORMAL. It
  doesn't yield: the scan runs while no process steps (Decision 4).
  `rms.MountTable.AnalyzeDiskStructure` hands the engine the mounted
  container, with the process's access: read and write to INDEXF.SYS
  and BITMAP.SYS (else OPENINDEX or OPENBITMAP with SS$_NOPRIV), and R
  to each directory walked (NOPRIVDIRSUM). A file accessed now isn't
  checked for its end of file: ods2 doesn't say which accessors write,
  so any accessor counts (unconfirmed, and wider than VMS's rule).
  `Report.Listing` is /LIST's text, laid out as VMS 7.1's `disk.lis`
  (FIDs in decimal, the owner in column 111, an extension header's
  line ending "extension n" and its name the ident area's bytes, dots
  for the unprintable, as VMS's listing showed one); its title names
  the list file as the command gave it, or the device when the listing
  goes to SYS$OUTPUT (the manual's example), unconfirmed; `Files` now
  holds extension headers too. The host command `govax analyze
  --disk-structure CONTAINER... [--list]` reads each container
  read-only through `rms.AnalyzeContainer`, with no machine or system
  volume, so it can check the system volume's container after a crash.
  Tests: `dclcmd`'s `TestAnalyzeDiskStructure` (messages, listing,
  files, `$STATUS`, /NOOUTPUT) and `TestAnalyzeDiskStructureDevice`;
  rms's `TestAnalyzeDiskStructureAccess` (an unprivileged user's
  OPENINDEX); cmd/govax's `TestAnalyzeDiskStructure`.
- Subtask 5, more VMS output: `testdata/backup69/vax/round2/run2.log`
  (Phase 69's second round, VMS 7.1) ends with an
  ANALYZE/DISK_STRUCTURE of a volume VMS's own restores filled, which
  the survey missed. It shows (A.1's log, the other kind of run) that a
  run without /LIST begins `Analyze/Disk_Structure for _SIMVAX$DUA1:
  started on 20-OCT-2026 19:22:28.00` and a blank line (Phase 88's,
  with /LIST, had none: govax writes it without /LIST, unconfirmed),
  and a message the survey's manuals lack, `%ANALDISK-I-BADHIGHWATER,
  file (72,1,1) NOBACK.TXT;1` / `inconsistent highwater mark and
  EFBLK`, for each /NOBACKUP file restored as its header alone: a
  header with a high-water mark (not 0) whose end of file's last block
  is at or past it. The engine reports it (no repair, unconfirmed), and
  govax's ANALYZE of its own restores in TestBackup69Round2 now reports
  the same thirteen files VMS's did (twelve, and [VHOST]'s, which VMS
  refused). Those files VMS named without their directories, where
  Phase 88's run named stage 3's with theirs; govax names them with
  them for now (A.6's question 3, the probe's [A.B] files to settle
  it; one guess is that VMS names a directory only one level under
  the MFD).
- **A crash-safety finding.** The first run of that test found
  `ALLOCSET` on govax's volume: RUN2.LOG, the procedure's log, open and
  growing, held a cluster its header mapped and BITMAP.SYS marked
  free. A file open for write that auto-extends (ods2's
  `File.WriteBlock` → `Extend`) changes only the bitmap cache, written
  back when the file is closed; every other operation flushes at once
  (A.3 was wrong to say every one does). The scan now flushes the
  caches first (Decision 4, which subtask 5 had left out), and the
  report is clean. But a crash while a file is open and growing leaves
  exactly the dangerous ALLOCSET (blocks in use marked free, to be
  handed out again). Flushing after each extension is the fix; it
  costs a whole-bitmap write per extension (ods2's `Bitmap.Flush`
  writes every block of a dirty bitmap), so it wants ods2 to write
  only the dirty blocks. Raised with the author.
- **The crash-safety fix, in ods2 (v0.1.36; the author's call: in this
  phase).** Looking for it in govax turned up a second gap: OPEN/WRITE,
  `$CREATE`, COPY's output, and the record writer all leave the file
  open after `CreateHeader`, whose slot bit also waited for the close's
  flush, so a file made and still open had its header in a slot marked
  free (its entry BADDIRENT, the header lost to the next file made). The
  fix is ods2's, so every path is covered, none of govax's changed:
  `Extend` flushes the storage bitmap before any header maps the new
  space, and the index file bitmap before an extension segment is
  written; `CreateHeader` marks and writes the slot before the header.
  A crash can then only leak space or a slot, which /REPAIR reclaims.
  Frees still wait for the caller's flush (a crash leaks what was
  freed). Both bitmaps now track which of their blocks changed, and
  `Flush` writes only those, so an extension costs a block or two.
  `rms`'s `TestOpenFileExtensionOnDisk` grows an open file and scans
  its container from disk with nothing flushed: no ALLOCSET, no
  BADDIRENT (it fails on v0.1.35, the file not even listed). A.3's
  "Caches" paragraph and Q4 stand corrected: a valid header in a slot
  marked free no longer comes from a crash, only from other damage.
  The scan's flush before it reads (Decision 4) stays, for frees.

- **The probe's first run** (`testdata/ana163/vax/ana163-run1.raw`)
  answered S00 to V0F's first step before it hung: SYS$BATCH was
  stopped, so V0F's job stayed pending and SYNCHRONIZE waited; V1A then
  swapped RQ1 under the mounted ANA0, leaving VMS in mount verification.
  The script now starts the queue and dismounts (after a Ctrl/Y) before
  every swap; the author reruns it. What the run settled, and what
  changed in govax:
  - *Q10, condition values.* ANALDISK is facility 165. A device not
    mounted gave `%ANALDISK-F-OPENINDEX, error opening INDEXF.SYS, RVN 1`
    over `-SYSTEM-F-DEVNOTMOUNT` ($STATUS %X10A58054); NL:, TT:, and
    `DUA1:[000000]INDEXF.SYS` gave `%ANALDISK-F-INVDEVICE, invalid device`
    and the text as typed (%X10A5803C); DUA9: gave `%ANALDISK-F-GETDVI,
    error getting device characteristics, RVN 1` over
    `-SYSTEM-W-NOSUCHDEV` (%X10A58034); STS$M_INHIB_MSG set in each.
    `vmsdef`'s table takes VMS's facility and these three message
    numbers (6, 7, 10), GETDVI added; the rest are numbered from 100,
    govax's (unconfirmed). The command gives these four answers as VMS
    did (`TestAnalyzeDiskStructureDevice`), with the inhibit bit.
  - *Q1, a clean run.* The start line, then OPENQUOTA alone; $STATUS
    %X00000001. ANALYZE/DISK is the same command. /REPAIR's start line is
    `Analyze/Disk_Structure/Repair for _SIMVAX$DUA1: started on ...`
    (subtask 6).
  - *Q7, qualifiers.* VMS 7.1 VAX has /CONFIRM (accepted alone, no
    effect on a scan), /HOMEBLOCKS (its run adds `%ANALDISK-I-STARTHMSCAN,
    starting home block scan RVN 1` and `-I-ENDHMSCAN, home block scan
    completed RVN 1` after the messages), /RECORD_ATTRIBUTES,
    /READ_CHECK, /[NO]LIST, /[NO]USAGE, /[NO]REPAIR; not /LOCK_VOLUME,
    /SHADOW, or /STATISTICS (DCL's IVQUAL, %X00038240). Subtask 7 drops
    /STATISTICS and takes /HOMEBLOCKS.
  - */LIST.* No start line. At the terminal the title comes first,
    naming no file (`Listing of index file on ` and a blank), the time,
    a blank line, then the messages, then the rows; to a file, the
    title names it as typed (`on ANA163L`), the messages at the
    terminal. The rows match govax's byte for byte but one: an
    extension header with no ident area shows the 20 bytes at its ident
    offset (its map's), each byte not printable in DEC's multinational
    set a dot (`.@\xD3..@\xD5...`); govax showed blanks. Fixed
    (`rawIdentName`, `TestListing`); the bounds 0x7F to 0xA0 and 0xFF
    unconfirmed. The terminal's layout is the command's now.
  - */NOOUTPUT* keeps the messages at the terminal and drops only the
    start line (govax had dropped everything): fixed. /OUTPUT=file put
    everything in the file (one block), nothing at the terminal.
  - */USAGE=ANA163U* wrote ANA163U.DAT: variable, CR carriage control,
    62 records, the first 61 bytes (the volume label, `DECFILE11B`, a
    time), then one per file, in directory order, each with the file's
    directory and name; the dump is in the log for subtask 7.

- **The probe's run** (`testdata/ana163/vax/ana163.raw`, every case;
  the script's fixes held, Z99's last wait aside, now fixed). Subtask 8's
  first half, the scans: govax's verdict on the five volumes is now VMS's,
  message for message (`TestProbeOracle`, which makes the volumes again
  through `damage.ProbeVolumes`, gen's volumes moved there). What the run
  settled and govax took:
  - *Q4.* A valid header whose bit is clear is reported by nothing: the
    file, its entry, and its blocks count as in use (ANA2's C03.TXT).
    The engine judges every header the index file holds by its content;
    an invalid one is reported only when its bit is set. Such a bit goes
    in `Report.BitsToSet` for /REPAIR to set (unconfirmed: the run can't
    show the bit, but leaving it lets the next file made take the slot).
    So the crash ods2 v0.1.36 guards against reads as no damage at all.
  - *Q9.* TESTER's scan and /LIST: OPENINDEX over NOPRIV, $STATUS
    %X10A58054, no start line. Its /REPAIR: the start line (the
    /Repair form), then `%ANALDISK-E-LOCKVOL, error locking volume set -
    /REPAIR cancelled` over NOPRIV (severity E, "cancelled"; govax's
    table had F and "canceled", left for subtask 6), then OPENINDEX.
  - *Q3, names.* Stage 3's messages name the file with its directory but
    DELHEADER and BADHIGHWATER, which give the name alone (so does
    LOSTHEADER); a BADHEADER names none; after an extension chain is
    followed a message names the last header read (MANY.DAT's BADHIBLK
    and BADEFBLK named its extension, which has no name, so nothing).
    Phase 69's NOBACK.TXT lines were BADHIGHWATER's rule, not the
    directory's depth.
  - *Q2, messages.* Corrected: LOSTEXTHDR's text ("claims to be an
    extension file header"), MULTALLOC's three lines, BADDIRENT's two,
    BACKLINK's (`directory (13,1,1) [000000]C.DIR;1`, then `incorrect
    back link for entry C07.TXT;1`), the _BUSY reasons' second lines,
    READHEADER's severity (W). New: BAD_CHECKSUM, IDLEHEADER_BUSY (a
    never-used header, all zeros, its bit set), BAD_DIRHEADER and
    BAD_DIRFIDSEQ (BADDIRENT's reasons), BADDIRATTR with BAD_DIRCONTIG,
    BAD_DIRNOSPAN, BAD_DIREFBLK (a file marked a directory is walked as
    one whatever its name, `[C.C10]`, after DIRNAME, which moved to stage
    5), and FREESPADRIFT, last of all, whenever the bitmap's repairs
    would change the free count (1951 to 1954 for three ALLOCCLR blocks).
    A header with file number 0 and a good checksum is FIDNUM_ZERO, not
    a deleted header: VMS's and ods2's deleted headers have checksum 0.
    A link past the index file's end is READHEADER over SS$_ENDOFFILE,
    named by the link (`file (590,1,1)`). A lost extension header's
    blocks count as in use: no ALLOCEXT, no ALLOCCLR.
  - The repairs (V1B to V4B, V3C's refused /CONFIRM) are subtask 6's to
    read; the VMS-repaired containers are kept as
    `testdata/disks/ana163-N.vmsrepaired` (local only).

- **Subtask 6, /REPAIR** (done). The engine decides each repair as it
  reports the finding (`Options.Repair`, `Options.Confirm`, which asks,
  and `Options.Emit`, which prints each finding as it is made, for
  /CONFIRM's questions to follow their messages), and changes its own
  picture of the volume to match, so that later stages see the repaired
  volume as VMS's do. The accepted repairs are `Report.Repairs`, each
  with the header's new bytes where it writes one; `Report.Apply` carries
  them out through a `Writer` (rms's `diskRepairer`, over ods2's write
  paths: `UpdateHeader`, the bitmaps, `Directory.Insert`/`Remove`,
  `DeleteHeader`, `CreateDirectory`), the index bits to set first and
  the [SYSLOST] entries last; what fails is a finding of its own. Stage
  1's repairs are raw block writes, made before ods2 mounts the volume
  (it mounts lazily, at the first repair that needs it), so Decision 3's
  remount isn't needed. The DCL command, `MountTable.MayRepair`
  (LOCKVOL, NOREPAIR: printed after the /Repair start line, the run
  going on as a scan, as VMS's did), `RepairDiskStructure`, the host
  command's `--repair` (`rms.RepairContainer`). What VMS 7.1's repairs
  showed (the probe's V1B to V4B and V3C, each container compared with
  the one VMS repaired, block by block), which govax now does:
  - *Messages in a repair run.* DELHEADER isn't printed: the file is
    deleted, and its entry is then BADDIRENT. BADEFBLK's repair comes
    before the high-water check, so no BADHIGHWATER follows it. A lost
    extension header is deleted without asking, its extents then
    ALLOCEXT, one per extent, after the bitmap's runs. FREESPADRIFT's
    first count includes the blocks deleted headers freed.
  - *Deleted headers.* A BAD_CHECKSUM or LOSTEXTHDR header keeps its
    contents, its area offsets reset (28 64 FF FF), file number zero,
    sequence plus one, checksum 0; another BADHEADER gets a fresh
    header (zeros but those offsets, the structure level, the sequence
    plus one); a HEADER_DEL header, or one past the index file's end,
    only has its bit cleared.
  - *The repairs.* Future dates become the run's start time;
    LOCKHEADER's lock is cleared; DIRNAME renames the directory
    NAME.DIR;1 in its header and entry; BADDIRATTR clears the directory
    bit; BADDIR drops the bad record and the rest of its block; BADDIRENT
    removes the entry; each raises the header's revision. A BACKLINK
    file is entered in [SYSLOST], whose entry sets its back link (VMS
    did just this with C07.TXT). A lost file, a directory too, is
    entered in [SYSLOST] (owner [1,4], protection
    `(S:RWE,O:RWE,G:RE,W:)`, made in the MFD at the first), even after
    a BADDIR: VMS 7.1 never gave LOSTSCAN, so Decision 8's condition is
    not VMS's, and the engine doesn't give it.
  - */CONFIRM.* "Repair this error? (Y or N): ", and for a lost file
    that isn't a directory "Repair this error (D to delete)? (D, Y or
    N): "; BADDIR's question comes before its message; ALLOCCLR,
    ALLOCSET, ALLOCEXT and LOSTEXTHDR are never asked (Decision 7).
    Under /CONFIRM the messages go to the terminal as they're found.
  - `TestProbeRepairOracle` holds govax's repair runs to VMS's four
    logs, message for message (FREESPADRIFT's correct value aside,
    below), and the containers govax repairs match VMS's in their
    bitmaps, index bits, directory blocks, back links, and [SYSLOST]
    (FID (61,2), LBN 169). `TestRepairCases` repairs every damage case
    and scans again (stage 1's repairs, which the probe didn't need);
    `TestCrashRepaired` cuts a delete and a create short, as a crash
    would, and mends both; `TestRepairDiskStructureMounted` and
    `TestAnalyzeDiskStructureRepair` the mounted volume and the command.
  - *Where govax differs, on purpose.* FREESPADRIFT's correct value:
    VMS counted each ALLOCEXT extent as one block; govax counts its
    blocks (ANA1 and ANA2: 1963 and 1961 in VMS's log, 1964 and 1962 in
    govax's). A fresh deleted header's sequence is the old one plus
    one; VMS's held what looked like leftover bytes. MANY.DAT
    (INVEXTHDR): govax clears the bad extension link and lowers the
    high-water mark to the blocks left; VMS left the link, which left
    the file unreadable on VMS. A header deleted through ods2
    (`DeleteHeader`, for a lost file answered D) is ods2's form, not
    the keep-contents one. [SYSLOST]'s revision is 0, as ods2's
    `CreateDirectory` makes every directory; VMS's was 1.
  - *Unconfirmed.* VMS's second scans still showed BADHEADER (64,2,1)
    FIDNUM_ZERO (ANA1) and FREESPADRIFT (ANA1, ANA2); govax's are clean
    but ANA2's MULTALLOC, which nothing repairs. Setting a valid
    header's clear index bit (Q4) is govax's choice.
  - LOCKVOL and NOREPAIR are severity E, "cancelled".

- **Subtask 7, the qualifiers** (done).
  - */USAGE[=file]* (default USAGE.DAT, the default directory) writes
    the usage file VMS 7.1 wrote, byte for byte (`TestUsageOracle`
    reads V0E's DUMP/RECORD back and compares all 62 records, the
    identification record's time aside). The offsets, which the
    manual's appendix E names but doesn't give, are in `usage.go`: the
    identification record 61 bytes (type 1, serial number, the volume
    set's name, the volume's, the owner's, the format, the time), a file
    record 17 bytes and its spec (type 2, owner, blocks allocated with
    the headers, blocks used through the end of file block, the
    directory's length, the spec's). The files come in the order the
    directory walk first finds them, under the spec it found them by.
    That order is depth first, a subdirectory walked when its entry is
    met (`[000000]A.DIR;1`, `[A]B.DIR;1`, `[A.B]DEEP.TXT;1`, `[A]MANY.DAT;1`,
    ..., then `[000000]BACKUP.SYS;1`); govax's walk had read a whole
    directory before its subdirectories, and now walks as VMS's did (no
    oracle's messages changed). A lost file is `[]NAME` (the manual
    says "[ ]"; unconfirmed, the probe's volume had none). On a volume
    the file is rms's TextRecords (variable, CR, as VMS's); a host file
    holds the records with their lengths, as a volume file's blocks
    do. The host command's `--usage FILE` writes the same.
  - */HOMEBLOCKS* ends the run with STARTHMSCAN and ENDHMSCAN, as VMS
    7.1's scan did (V0C); with /REPAIR it erases each valid home block
    in a cluster no file claims, after the boot and home blocks, with no
    message (unconfirmed: what VMS reports of one).
  - */RECORD_ATTRIBUTES*: BAD_RECATTR (I) is reported on every run, as
    the manual's example shows it (the file, then `file record format:
    Variable`, then `inconsistent file attributes:` and every bit set,
    named, a bit with no meaning as `Bit 5`); /REPAIR repairs it only
    with /RECORD_ATTRIBUTES, clearing the meaningless bits and keeping
    one carriage control. What is inconsistent (bits 4 to 7, or two
    carriage controls), the format names but Variable, the print file
    bit's name, and which carriage control is kept are unconfirmed.
  - */READ_CHECK* reads each file's blocks twice; a block that fails or
    reads differently is READCHECK, a message of govax's (its text and
    severity unconfirmed). A container reads the same each time, so only
    a host read error gives it (`TestReadCheck` uses a disk that
    doesn't).
  - The host command took `--homeblocks`, `--read-check`, and
    `--record-attributes` too; `rms.AnalyzeContainer` takes the
    engine's Options.

- **Subtask 8, the probe's answers** (done). A.7 answers A.6's ten
  questions; Decisions 1, 3, 5, 8, and 11 carry what the probe changed;
  `testdata/ana163/README.md` says what came back and which tests
  replay it: `TestProbeOracle` (each volume's first scan),
  `TestProbeRepairOracle` (the five /REPAIR runs, two under /CONFIRM),
  `TestUsageOracle` (/USAGE's records), `TestListing` (/LIST's rows,
  V0D), and `dclcmd`'s `TestAnalyzeDiskStructureDevice` (V0A's fatal
  errors and their `$STATUS`).

- **Subtask 9, the docs** (done). USERS-GUIDE.md: ANALYZE/DISK_STRUCTURE
  with the file commands (every qualifier, a scan and a repair, the host
  command), the host command in section 3's table and synopsis, and the
  advice after a killed govax, which had said such a volume couldn't be
  repaired. HELP ANALYZE /DISK_STRUCTURE has every qualifier (subtasks
  6 and 7). VAX-VMS-INTERNALS.md: 9.1's free-space paragraph corrected
  for ods2 v0.1.36 (it still said the bitmaps waited for DISMOUNT), a new
  9.14 on checking and repairing a volume (the stages, the claims, the
  repairs through a Writer), and 9.15's bullet. odscheck's comment points
  to the command; PLAN.md has the phase's summary, and CLAUDE.md the
  phase.

## Where things stand

The phase is done (2026-12-10). Follow-ups:

- The author's hands-on checks: `ANALYZE/DISK_STRUCTURE/REPAIR/CONFIRM`
  at a real terminal (the questions, Y, N, D, Ctrl/Z); `govax analyze
  --disk-structure --repair` on a copy of a volume from a killed govax;
  /USAGE's file read by a program.
- Unconfirmed choices, each logged where it was made: the message
  numbers VMS's run didn't show; READCHECK; BAD_RECATTR's rules and
  names; /HOMEBLOCKS' erasing; a lost file's `[]` in the usage file; a
  valid header's clear bit set by /REPAIR; a record out of order in a
  directory (reported, not repaired).
- MANY.DAT's repair (INVEXTHDR) differs from VMS's on purpose: VMS left
  the file unreadable.
- ods2 makes a directory with revision 0 (`CreateDirectory`); VMS's
  [SYSLOST] had 1. Harmless; an ods2 change if it ever matters.

- ods2 v0.1.36 is pushed and pinned. *(Resolved.)*
- The probe has been run, and A.7 records its answers. *(Resolved.)*
- Decision 8 (LOSTSCAN) is revised. *(Resolved.)*
- ods2 sets an extension header's back link to the header before it in
  the chain; the file structure manual names the primary header. The
  engine checks the manual's rule only where it can't be wrong (an
  extension's FID and segment number), so ods2's volumes are clean;
  the probe's ANA2 shows what VMS reports, and if VMS objects, ods2
  changes.
