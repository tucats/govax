# Phase 155 — Library updates

**Status:** subtasks 1 to 6 done 2026-12-08 (the probe run on the simh VAX, and its oracle); subtask 7 (the survey of new files and whole-file readers) done 2026-12-08; subtask 8 (the second probe, `testdata/shr155`, run on the simh VAX) done 2026-12-08; subtask 9 (the creator's hold on a new file) done 2026-12-08; subtask 10 (whole-file readers as openers) done 2026-12-08; subtask 11 (the second oracle, the documents) done 2026-12-08. The phase is done.

The author's request (2026-12-08): early in the multiuser work, govax
noted that LIBRARY builds the library it changes in memory, so two users
changing one library at once could collide and one change be lost
([Phase 146](PHASE-146%20-%20commands%20in%20Go.md), Phase 151's
follow-up list: "LIBRARY takes no claim on the library it rewrites, so
another user's LIBRARY in between is lost"). Investigate, and if the risk
is real, serialize updates to library files.

## Goal

Two processes changing one library never lose a change. A second
updater waits its turn or fails cleanly, and a reader never sees a
library partly rewritten.

## Survey (2026-12-08)

### S.1 How LIBRARY changes a library

`dclcmd`'s `Library` reads the whole library (`rms.Session.ReadRawFile`),
changes its copy in memory (`lbr.Edit`, `lbr.OpenUpdater`), reads each
input file, and writes the library back at its own name and version
(`rms.Session.RewriteRecordFile`). It runs as a long command (Phase 146),
so it gives the machine up at yield points: in RMS's loops over records
and blocks (reading each input file, writing the files) and in its own
loops. Another process runs at each of them.

### S.2 The race is real

`internal/dclcmd/libraryrace_test.go` was first written to show it: user
A's `LIBRARY/TEXT T.TLB ONE.TXT`, with user B's `LIBRARY/TEXT T.TLB
TWO.TXT` run at A's first yield point. Both succeeded with no message,
and the library held ONE alone: B's insert was lost.

### S.3 Two more windows

- **The rewrite.** `RewriteRecordFile` writes the new contents to
  `GOVAX$REWRITE.TMP`, deletes the old version, writes the file again,
  and deletes the temporary file. Its writes yield, so in between another
  process could find the library missing (a `LINK` gets RMS$_FNF), or
  read it half written.
- **The LBR$ routines** (`internal/lbrrtl`). A program's LBR$OPEN for
  update reads the library and LBR$CLOSE writes it back, over a window
  as long as the program likes. *(Corrected at subtask 2: Phase 90
  already holds a library LBR$OPEN opens, `lbrrtl`'s `hold.go`, an ACP
  access through `rms.Session.HoldFile`, held to VMS 7.1's LBRSHR by
  `testdata/help90`'s LBR90X: to update, no one else may read or write
  it; to read, no one may write it. A conflicting LBR$OPEN waits up to
  120 seconds, VMS 7.1's, then RMS$_FLK. Two programs never raced. A
  host library wasn't held, and LIBRARY took no part.)*

### S.4 What the machinery offers

- RMS's opener arbitration (`sharing.go`, `claimOpen`) is keyed by file
  ID. A rewrite gives the file a new ID, and `deleteVersion` doesn't
  consult openers, so a claim would have to be moved across the rewrite.
- One `rms.MountTable` is shared by every process's session: system
  state, run by one goroutine at a time, needing no locking.
- A command that yields can't be interrupted while it waits: a Ctrl/Y
  is acted on when the command ends (dclshell's `cmdyield.go`).

### S.5 New files, and readers that take no part (2026-12-08)

The author asked (2026-12-08, after subtask 6) to close the gap the
follow-up list named: a new file is written in steps that yield. The
file is in its directory from its first block: `CreateRecordFile`'s
`putRecords` and COPY's `copyRawToVolume` reach a yield point every
`yieldBlocks` records or blocks (`rms/yield.go`), so another process
may find the new version, the highest, half written. On VMS its
creator has it open, and another's open of it gets RMS$_FLK.

The gap is wider than new files. RMS's opens (`sharing.go`,
`claimOpen`) and ACP accesses (`acp.go`, `HoldFile`) arbitrate with
each other, but the whole-file reads DCL's commands in Go use
(`ReadRawFile`, `ReadRecordFile`: TYPE's fallback, COPY, LINK's
objects, MACRO's sources, DIFFERENCES, SEARCH, ...) consult neither. So
they read a file a program has open to write with no sharing, where
VMS's utilities would get RMS$_FLK. Subtask 6 made a library's readers
wait (`ReadShared`); the rest don't look.

### S.6 Writers, readers, and what arbitrates them (subtask 7, 2026-12-08)

**Two arbiters, one file system.** RMS's opens arbitrate in two layers,
and both exist already:

- The *opener table* (`sharing.go`, `MountTable.claimOpen`): each RMS
  opener's FAC and SHR, by the File Applications guide's per-operation
  rules (Tables 7-3, 7-4); a conflict is RMS$_FLK.
- The *file system's accesses* (ods2's `volume.Access`, govax's
  `ACPAccessWith` and `HoldFile`): whether an accessor writes, and whether
  it lets others read or write. Every RMS open takes one (`open.go`), as
  LBR$OPEN's hold does. While a file is accessed, every accessor shares
  one copy of its header (VMS's FCB), and a file deleted while accessed
  loses its directory entry at once but keeps its blocks until its last
  accessor lets go (ods2's "marked for delete"; `acpdelete.go`'s
  `Deferred`).

**Writers that make a volume file in steps that yield.** Each writes the
file after `CreateFileVersionWith` has put it in its directory, reaching
a yield point every `yieldBlocks` records or blocks, with no opener claim
and no access:

- `createVolumeRecordsAllocated` (`putRecords`), behind
  `CreateRecordFile`, `CreateRecordFileAs`, `CreateVFCFile`,
  `CreateRecordFileAllocated`, and `RewriteRecordFile`'s write step (which
  doesn't yield, subtask 1, but also takes no access). Their callers
  are every command in Go that writes a file whole: MACRO's object and
  listing (FORTRAN's and PLI's too, through MACRO), LINK's image, map,
  and symbol table, FORTRAN's .MOD files and listings, PLI's listings,
  LIBRARY/CREATE, /EXTRACT's output and /DATA's new library, CREATE,
  EDIT/SUM, DIFFERENCES' and SEARCH's /OUTPUT, ANALYZE's output, DCL's
  own (three in `dclshell`), LBR$'s new libraries (`lbrrtl`), and
  `cmd/govax`'s host-side subcommands.
- COPY's `createVersion` with `copyRawToVolume`, and its record copy.

The author's case is the plainest: user A's FORTRAN (through MACRO)
writes PROG.OBJ;n+1 in pieces while user B's LINK PROG reads the highest
version, half written. LINK fails ("not an object module") when the end
of module record is missing, and B gets no hint why. LINK's PROG.EXE is
the worse case: another's RUN of a half-written image.

Writers that are already RMS openers, holding a claim and an access
while they write, need nothing: DCL's OPEN/WRITE and APPEND's output
(`dclfile.go`), CONVERT's output, `$CREATE` (`create.go`), FDL's
CREATE/FDL, and BACKUP's save sets. BACKUP's restore checks `Accessed`
already.

**Readers that read a volume file whole.** `readRaw` (`ReadRawFile`,
`ReadImageFile`, `ReadShared`) and `readVolumeRecords` (`ReadRecordFile`,
`ReadProcedure`, COPY's input) take neither a claim nor an access:
LINK's objects, options files and libraries, MACRO's sources and
libraries, FORTRAN's and PLI's sources and INCLUDE files, HELP's
libraries, ANALYZE, DCL's @ procedures, the image activator's RUN
(paging off): 49 call sites outside `rms`. Some readers are openers
already: TYPE's and SEARCH's `typeMatch` and `ReadSelectedFiles` (a
claim with `typeSharing`, every operation shared), and CONVERT's input.
A reader that yields mid-file (`readVolumeRecords` does, every
`yieldBlocks` records) is also open to a DELETE, PURGE, or rewrite of the
file meanwhile: with no access, the blocks it hasn't read yet may be
freed and reused.

**What VMS does** (the File Applications guide, chapter 7; dcl50's F9,
VMS 7.3): a file DCL's OPEN/WRITE has open keeps out a reader, a /SHARE
reader, and TYPE, with RMS$_FLK; a creator's open with no SHR shares
nothing (the guide's "SHARING NONE"). VMS's utilities don't wait for a
locked file: they fail at once (only LBR$OPEN retries, subtask 6). What
sharing each utility's open asks for (TYPE's, LINK's, MACRO's, the
image activator's), and so which writers' shared opens they get past, is
the probe's (subtask 8).

## Decisions

1. **A hold for update** (`rms.Session.HoldForUpdate`, `UpdateHold`).
   An updater reads the file and takes a hold on it in one step (neither
   yields), and keeps it until just before it writes the file; another
   process's conflicting hold is a `*rms.LockedError`. *(Revised at
   subtask 2.)* A volume file's hold is the ACP access LBR$OPEN to update
   takes (`HoldFile`), so LIBRARY, the LBR$ routines, and RMS opens all
   arbitrate against one another. It is on the file's ID, which the
   rewrite changes, so the holder lets it go just before the rewrite, as
   LBR$CLOSE does; nothing between yields. It is on one version: LIBRARY
   keeps a hold for each file it opens to change (`/DATA`'s library and
   its new version). A host file has no access, so its hold is by name in
   the shared `MountTable` (`HoldHostFile`): its absolute path, in
   capitals. *(Changed in Phase 156, subtask 7: a claim among the host
   file openers, the mount table's `hfs.Openers`, which programs' opens
   see too.)* Subtask 1's first form, a name hold for volume files too,
   took no part in LBR$OPEN's holds and was replaced.
2. **A rewrite doesn't yield.** `RewriteRecordFile` suspends the
   session's yield point for its four steps, so a reader sees the file
   before or after, never between. Readers take no hold and never wait.
   Libraries are small; the cost is the machine held for one write.
   *(Revised at subtask 6: VMS 7.1's LINK waited for a library held to
   update, so a reader of a library, LINK or LIBRARY/LIST and /EXTRACT,
   now waits too, `rms.Session.ReadShared`; it still takes no hold.)*
3. **A second LIBRARY waits, then fails** (the author's choice,
   2026-12-08, of three: wait briefly then FLK; FLK at once, as VMS is
   believed to do; wait without limit). *(The choice was offered before
   subtask 2 found that VMS 7.1's LBR$OPEN waited 120 seconds; LIBRARIAN
   on VMS calls LBRSHR, so it likely waits as long. Raised again with the
   author at subtask 2, who chose VMS's wait, made interruptible: decision
   5.)* It gives the machine up and
   tries again for up to five seconds (`libraryWait`), then fails with
   `%LIBRAR-F-OPENIN` over `-RMS-E-FLK`, the library named without its
   version, as OPENIN names one its process may not read. A command that
   can't give the machine up (no `Yield`) fails at once. The wait is
   bounded because a program may hold a library between LBR$OPEN and
   LBR$CLOSE for any time, and a waiting command is beyond Ctrl/Y.
4. **LBR$OPEN keeps Phase 90's wait.** *(Revised at subtask 2; it was
   "fails at once".)* A program's LBR$OPEN of a library a LIBRARY command
   holds waits up to 120 seconds, as for another program's hold. One to
   update a host library now holds it by name (`HoldHostFile`), and
   LBR$FLUSH takes it again after writing, as it does a volume hold.

5. **LIBRARY waits as LBR$OPEN does, and Ctrl/Y ends it** (the author,
   2026-12-08). The wait is 120 seconds, VMS 7.1's LBR$OPEN's, and a real
   wait: the command's process isn't computable, the others run, and a
   Ctrl/Y or Ctrl/C ends it (dclshell's `CommandWait`, WAIT's loop made
   general, through `dclcmd.Context.Wait`). The command then ends with
   no message, the library unchanged, its holds let go, and $STATUS
   SS$_CONTROLY with the inhibit bit (unconfirmed for VMS's LIBRARIAN);
   DCL acts on the key as after any of its commands. Where the command
   can't wait (no other processes, or a command an image's
   XFC$CONSOLE_CMD runs) it fails with RMS$_FLK at once. *(Revised at
   subtask 6: VMS 7.1's Ctrl/Y interrupted LIBRARIAN's wait, DCL's
   commands ran at the Ctrl/Y level, and CONTINUE resumed the wait (H03).
   `CommandWait` now reads the Ctrl/Y level at once, the command paused,
   as for an image: CONTINUE resumes the wait, its paused time not
   counted, and anything else ends the command as before. Process 1's
   Ctrl/C at the console's level 0 keeps govax's meaning, ending the
   command.)*

6. **The probe's answers** (subtask 6, from `testdata/lbr155`'s log).
   LIBRARY's and LINK's failure after the wait is OPENIN over RMS$_FLK,
   `$STATUS` OPENIN with the inhibit bit (%X1086109C, %X1064109C).
   LIBRARY names a library held to update without its version and one
   held to read with it; LINK names one with it. A Ctrl/Y or Ctrl/C also
   aborts each `/NOWAIT` subprocess that reads the same terminal (the DCL
   Dictionary's SPAWN; H03's holder was deleted by it), through
   `corevms.System.AbortSharedInput`. Two more things the log showed,
   beside the holds: the `$STATUS` of `SPAWN/NOWAIT` is SS$_NORMAL, and
   LIBRARY/LIST/HISTORY without /FULL lists the history's lines alone in
   place of the modules.

7. **A new file is open to its creator while it is written** (subtask
   9). The whole-file writers (S.6) take an opener claim (FAC=PUT, SHR
   none, as a creator's RMS open) and a file system access (Write,
   NoRead, NoWrite) on the new file from just after its creation to its
   last block and attributes, and let both go when it is written or the
   command unwinds (a deferred release, so a deleted process's command
   lets go). The records are written through the access's File, the
   one copy every accessor shares, so the header the last deaccess
   writes back is the one written. Meanwhile an RMS open of the file, an
   LBR$OPEN, a `HoldFile`, and (decision 8) a whole-file reader find it
   locked. A host file has no accesses and is left as it is.
8. **A whole-file reader is an opener while it reads** (subtask 10).
   `readRaw` and `readVolumeRecords` take a claim (FAC=GET) and an
   access (read) for the read, let go when it ends. *(Revised 2026-12-08
   from subtask 8's log.)* The claim's sharing is the command's, as VMS
   7.1's showed it:
   - TYPE and SEARCH share readers and writers (SHR=GET+PUT+UPD+DEL, as
     TYPE's open asks today): they read a file held
     OPEN/WRITE/SHARE=READ or =WRITE (W2, W3; SEARCH's NULLFILE in W2)
     and a file held to read (R1).
   - COPY's input shares readers only (SHR=GET): it was refused a file
     held /SHARE=READ and /SHARE=WRITE (W2, W3), whose writer it doesn't
     share.
   - DIFFERENCES, LIBRARY's input, MACRO, LINK, `@`, and RUN were
     probed only against a writer that shares nothing (W1, M1, L1, X1,
     C1), which refused them all; they take COPY's sharing,
     *unconfirmed*.
   - APPEND's output (an existing file opened to write, FAC=PUT)
     doesn't share writers: it was refused a file held /SHARE=WRITE
     (W3). It was refused one held to read too (R1), whose reader
     shares no writers.
   A reader is refused a file whose opener keeps readers out (a creator,
   OPEN/WRITE, OPEN/READ/WRITE, an LBR$OPEN to update), and one with a
   writer it doesn't share.
9. **A refused reader fails at once with RMS$_FLK**, in its command's
   own message (TYPE's and the others' OPENIN, LINK-F-OPENIN, MACRO's,
   DCL's for @, the activator's for RUN), as VMS's utilities fail;
   subtask 8's log gives each command's text and `$STATUS`. Libraries
   keep subtask 6's two-minute wait (`ReadShared` and `waitForLibrary`
   become a claim and an access like decision 8's, held for the read).
   The log's messages, each over `-RMS-E-FLK, file currently locked by
   another user`, the file named with its version unless noted:

   | Command | Message | `$STATUS` |
   | ------- | ------- | --------- |
   | TYPE | `%TYPE-W-OPENIN, error opening ... as input` | %X10951098 |
   | COPY (input) | `%COPY-E-OPENIN` | %X1067109A |
   | APPEND (output) | `%APPEND-E-OPENOUT, error opening ...NEWW.TXT; as output` (no version) | %X107110A2 |
   | SEARCH | `%SEARCH-W-OPENIN`, then `%SEARCH-I-NOMATCHES` | %X08D78053 |
   | DIFFERENCES | `%DIFF-F-OPENIN` | %X106C109C |
   | LIBRARY's input | `%LIBRAR-W-OPENIN` | %X10861098 |
   | MACRO | `%MACRO-E-OPENIN` | %X1003109A |
   | LINK | `%LINK-F-OPENIN` | %X1064109C |
   | RUN | `%DCL-W-ACTIMAGE, error activating image S155X`, `-CLI-E-IMGNAME, image file SIMVAX$DUA0:[S155]S155X.EXE;` (the physical device, no version) | %X1001828A (RMS$_FLK) |
   | `@` | `%DCL-E-OPENIN, error opening ...S155C.COM; as input` (no version) | %X1001828A (RMS$_FLK) |
   | DELETE | `%DELETE-W-FILNOTDEL, error deleting ...` | %X109311F0 |
   | PURGE | `%PURGE-W-FILNOTPUR, error deleting ...` | %X10931230 |

   No command waited. LIBRARY's insert of a locked file left the library
   without the module but with its revision date moved on (Z99).
10. **The same process is another opener.** A command reading a file its
    own process has open to write with no sharing (DCL's OPEN/WRITE,
    then TYPE) is refused, as VMS 7.3's TYPE was in dcl50's F9: RMS
    arbitrates streams, not processes. Tests that rely on otherwise are
    changed to VMS's behavior.
11. **A file a writer has open isn't deleted; one only read is, at
    its close.** *(Revised 2026-12-08 from subtask 8's log; it was
    delete-on-close for both.)* DELETE and PURGE of a file another
    process has open to write, shared or not (W1's new file, W2's
    /SHARE=READ, U1's OPEN/READ/WRITE), are refused, FILNOTDEL or
    FILNOTPUR over RMS$_FLK, and the file stays. PURGE of a version
    another process has open only to read (R1) is done, `$STATUS`
    success, the entry gone from the next DIRECTORY at once; ods2's
    delete-on-close takes its blocks at the reader's close. A creator
    (decision 7) is a writer. A new version above a held file is made
    at once (COPY in W1, U1, R1), as govax makes it today.
12. **The order**: the probe (subtask 8) is written next and run by the
    author; subtasks 9 and 10 needn't wait for it, as they follow VMS's
    documented rules, and take its answers for each command's message
    and sharing when it comes.

Unconfirmed before the probe: how long VMS's LIBRARIAN waits for a held
library, and its message when it gives up; and whether a LINK or a MACRO
reading a library another process is changing waits on VMS. *(Settled by
subtask 6 for LIBRARIAN and LINK: decision 6. MACRO and HELP weren't
probed, and still don't wait: DEVIATIONS.md.)*

## Subtasks

1. The hold and LIBRARY: `rms.Session.HoldForUpdate`, `UpdateHold`
   (`internal/rms/updatehold.go`); `RewriteRecordFile` without yields;
   LIBRARY's `holdLibrary`, its wait, and its FLK failure; tests in
   `rms` and `dclcmd`; USERS-GUIDE.md's chapter 10. (done 2026-12-08)
2. The LBR$ routines and LIBRARY on one hold: LIBRARY's volume hold
   becomes LBR$OPEN's ACP access, and LBR$OPEN to update a host library
   takes LIBRARY's host hold (decisions 1 and 4). (done 2026-12-08)
3. LIBRARY's wait as VMS's, interruptible (decision 5): `CommandWait`
   and `Context.Wait`, `rms.Session.HoldFree` for the wait's test, and
   `libraryWait` 120 seconds. (done 2026-12-08)
4. Documents: VAX-VMS-INTERNALS.md if it describes a library's update or
   a command's yield points; DEVIATIONS.md's entry for decision 2's
   readers and decision 5's status; PLAN.md's summary. (done 2026-12-08)
5. A probe on the simh VAX (scripted, `ttprobe.py`): `testdata/lbr155`.
   A holder program (LBR155H, LBR$OPEN to update or read, then LIB$WAIT)
   in a subprocess, and in the foreground LIBRARIAN, LINK, and
   LIBRARY/LIST against the held library; a Ctrl/Y during LIBRARIAN's
   wait; an RMS open with no sharing as the holder. Settles decisions 3
   and 5's unconfirmed rules and decision 2's readers. (done 2026-12-08;
   run by the author the same day)
6. The oracle test from the probe's log, and DEVIATIONS.md's Phase 155
   entry settled by it; any change to govax the log calls for. (done
   2026-12-08)
7. Survey and decisions for S.5 (S.6, decisions 7 to 12; done
   2026-12-08). Which commands create a volume file in
   steps that yield (CREATE, COPY, LIBRARY/CREATE and /DATA, BACKUP's
   restore, CONVERT, EDIT/SUM, SORT, DIFFERENCES' and SEARCH's /OUTPUT,
   the compilers' and MACRO's and LINK's outputs, ...). Which read a
   file whole, and with what access and sharing VMS's utility opens it
   (the File Applications guide's sharing rules; FAC=GET with SHR=GET
   is the usual). Which of them fail at once with RMS$_FLK, as VMS's
   utilities do, and which wait (libraries: subtask 6). Each command's
   message.
8. A probe on the simh VAX (scripted, `ttprobe.py`): a subprocess holds a
   file open (DCL's OPEN/WRITE of a new file, OPEN/WRITE/SHARE=READ and
   =WRITE, and OPEN/READ/WRITE of an existing one), while the foreground
   TYPEs, COPYs, APPENDs to, SEARCHes, DIFFERENCES, and DIRECTORY/FULLs
   it, MACROs a held .MAR, LINKs a held .OBJ, RUNs a held .EXE, @s a
   held .COM, LIBRARY/INSERTs a held text file, DELETEs and PURGEs it,
   and creates a version above it: each message and `$STATUS` (decisions
   9 and 11). Written for the author to run, as subtask 5's was.
   (done 2026-12-08: written, run by the author, `testdata/shr155/vax/s155.raw`)
9. The creator's access: a new volume file is accessed by the process
   writing it, as an RMS open to write with no sharing would access it,
   from its directory entry to its last block, and let go when it is
   written or the command unwinds (`createVolumeRecordsAllocated`,
   COPY's `createBinaryFile`, and the others subtask 7 finds), so that
   RMS opens, LBR$OPEN, and `HoldFile` find it locked meanwhile. Tests
   in `rms`. (done 2026-12-08)
10. Whole-file readers take part: `ReadRawFile` and `ReadRecordFile`
    (and the readers subtask 7 finds) check the file's accesses and RMS
    openers as the utility's open would, and a file another process has
    to write without sharing reading is a `*rms.LockedError`; each
    command reports it with its own message (FileFailure's RMS$_FLK),
    at once, as subtask 8's log says. Libraries keep subtask 6's wait.
    Tests in `rms` and `dclcmd`. (done 2026-12-08)
11. The oracle from subtask 8's log (`internal/multitest`), and the
    documents: USERS-GUIDE.md, VAX-VMS-INTERNALS.md 7.11's yield rules,
    DEVIATIONS.md's Phase 155 entry ("A new file is still written in
    steps that yield" resolved), PLAN.md. (done 2026-12-08)

## Progress log

### 2026-12-08 — survey and subtask 1

The race reproduced (S.2). Decisions 1–3 made; the author chose
decision 3's wait. `HoldForUpdate` added, with its hold table in
`MountTable.updates`; `RewriteRecordFile` defers `s.Yielding(nil)()`.
LIBRARY holds an existing library it changes (inserts, replaces, deletes,
`/DATA`) from its `open` to the end of the command, released by a defer
in `Library`, so a process deleted while it yields lets the hold go as
its command unwinds. `/CREATE`, `/LIST`, and `/EXTRACT` take none.

Tests: `TestLibraryConcurrentInsertWaits` runs two users' LIBRARY as two
goroutines passing the machine at each yield point, as the scheduler
does: B waits for A, and the library has both modules.
`TestLibraryConcurrentInsertLocked` gives B no yield point: OPENIN/FLK,
nothing changed, and B's LIBRARY works once A's is done.
`TestHoldForUpdate` (any version, another file free, the hold outliving
a rewrite), `TestHoldForUpdateHost`, and `TestRewriteDoesNotYield`.

### 2026-12-08 — subtask 2

Reading `lbrrtl` found Phase 90's hold (S.3, corrected): LBR$OPEN held
a library with an ACP access, and waited up to 120 seconds for another's,
both held to VMS 7.1. Subtask 1's name hold was a second mechanism
neither side saw, so a program and a LIBRARY could still lose each
other's change. `HoldForUpdate` now takes `HoldFile`'s update access for a
volume file and `HoldHostFile`'s name hold for a host one; LIBRARY lets
the hold on a library go just before it writes it (`releaseHolds`) and
keeps a list, one per file it changes, with its own hold read through
(`holdsFile`: `/DATA` given a version, reading the library again).
`lbrrtl`'s `holdLibrary` holds a host library opened to update with
`HoldHostFile`; `control.release` and LBR$FLUSH handle it.

Tests: `TestHoldForUpdate` rewritten for the version hold (another version
free, `HoldFile` to read or update refused, the hold let go for the
rewrite); `TestLibraryWaitsForProgram` (a program's hold: FLK without a
yield point, then a wait until the program lets go). The full suite
passes. Not tested by code: LBR$OPEN of a host library a LIBRARY holds,
and a LIBRARY against LBR90X's real 90-second hold in a console, where
how far the emulated clock gets in LIBRARY's five host seconds depends
on the clock; both for the author's hands-on checks.

### 2026-12-08 — subtask 3

The author chose VMS's wait, 120 seconds, made interruptible (decision
5). WAIT's loop became `waitUntil(ready, deadline)`, which reports a
Ctrl/Y or Ctrl/C (a session's or subprocess's `cli.interrupted`, process
1's pending attention) and leaves it for DCL; WAIT and the new
`CommandWait` both use it. `dclcmd.Context.Wait` is wired to it in
`console.cmd`. LIBRARY's `holdLibrary` waits with it, its test
`rms.Session.HoldFree` (take the hold and let it go, or the host name's
entry), until the time is up, then tries again; an interruption is
`libraryInterrupted`. Subtask 1's spin on `Yield` is gone.

Tests: the `dclcmd` tests drive `Wait` (the baton pair's B gives the
machine to A until the library is free; a program's hold let go during
the wait; `TestLibraryWaitInterrupted`). In the console,
`TestLibraryWaitsForOpenLibrary` has a subprocess hold T.TLB with DCL's
OPEN/READ/WRITE for 0.6 seconds while process 1's LIBRARY waits for it
and then inserts; `TestLibraryWaitCtrlC` presses Ctrl/C during a wait
for a 30-second hold: the command ends at once, SS$_CONTROLY, no
message, nothing inserted. The full suite passes.

### 2026-12-08 — subtask 4

VAX-VMS-INTERNALS.md's 7.11: a fourth rule of a safe yield, "A file
updated whole is held" (the hold, the rewrite that doesn't yield,
readers), and "A Ctrl/Y waits, except in a wait" (`CommandWait`). Its
7.13 describes images' interruption and needed nothing. DEVIATIONS.md:
the Phase 155 entry (LIBRARY's wait and message, the Ctrl/Y's end,
readers that don't wait, host libraries, new files still written in
yielding steps). PLAN.md: the phase's summary. USERS-GUIDE.md was kept
current by subtasks 1 to 3.

### 2026-12-08 — subtask 5, the probe written

`testdata/lbr155`: the holder LBR155H (`HOLD Mnnnn name`: LBR$OPEN to
update or read, a wait, LBR$CLOSE, each with its status and the time),
L155.COM's setup, the cases H01 to H07 and Z99 in `lbr155.script`, and
the README with the steps. A subprocess holds the library, since the
VAX permits one login and VMS arbitrates sharing between processes.

A dry run on govax (the setup, then H01, H05, H06 with short holds) found
the holder wouldn't assemble: three byte branches to its usage message
were out of range, and a named label between two `20$` uses split the
local-label block. Both fixed (`BADARG`, a `BRW` before START, and named
labels), and the dry run then went as govax's design says: LIBRARY
waited for a 4-second update hold and inserted, LIBRARY/LIST ran at once
under a read hold, and LINK didn't wait under an update hold. The
README records govax's answers to every case before the run.

### 2026-12-08 — the probe's run, and subtask 6

The author ran the probe on the simh VAX (VMS 7.1):
`testdata/lbr155/vax/lbr155.raw`. What VMS did, case by case:

- **H01**: LIBRARIAN waited for a 20-second update hold and inserted TWO
  0.8 seconds after the holder's LBR$CLOSE. `$STATUS` %X10000001.
- **H02**: against a half-hour hold it gave up after 122 seconds, with
  `%LIBRAR-F-OPENIN, error opening SYS$SYSDEVICE:[L155]L155.TLB; as
  input` over `-RMS-E-FLK`, `$STATUS` %X1086109C.
- **H03**: a Ctrl/Y ten seconds into the wait echoed Interrupt and gave
  DCL's prompt; TS ran there, `$STATUS` unchanged. CONTINUE resumed the
  wait, and LIBRARIAN inserted THREE at once: the Ctrl/Y had also deleted
  the holder, a `SPAWN/NOWAIT` with no /INPUT, which shares the terminal
  (the DCL Dictionary's SPAWN says so). The second Ctrl/Y came at the
  prompt, and EXIT did nothing.
- **H04**: so LIBRARY/LIST ran with no holder (`STOP L155H2`: NONEXPR),
  and didn't test a reader against an update hold. H05 did.
- **H05**: LINK waited 122 seconds for an object library held to update,
  then gave `%LINK-F-OPENIN, error opening SYS$SYSDEVICE:[L155]L155O.OLB;1
  as input` over `-RMS-E-FLK`, `$STATUS` %X1064109C.
- **H06**: under a read hold, LIBRARY/LIST ran at once, and an insert
  waited 122 seconds and gave up with OPENIN naming `L155.TLB;1`.
- **H07**: LIBRARIAN waited for DCL's OPEN/READ/WRITE and inserted FOUR
  0.9 seconds after the CLOSE.
- **Z99**: LIBRARY/LIST/HISTORY listed the header and the three history
  lines, with no modules and no heading; SHOW PROCESS/SUBPROCESSES showed
  the job alone. Each SPAWN/NOWAIT had left `$STATUS` %X00000001.

govax changed to match (decision 6, and decisions 2 and 5 revised). The
waits moved to `dclcmd/libwait.go` (`waitForLibrary`, `readLibrary`,
`libraryOpenFailure`, `SetLibraryWait`), used by LIBRARY's updaters and
readers and by LINK's libraries (`linkLibrary`, `userLibrary`), with
`rms.Session.ReadShared` and `ReadFree`. `CommandWait` reads the Ctrl/Y
level (`commandInterrupted`). `corevms.System.AbortSharedInput` is called
from `HandleAttention` and `commandInterrupted`. Also `spawnedNoWait`,
and `lbr`'s `historyLines` without /FULL.

`internal/multitest`'s `TestLbr155Oracle` replays the script at a
multiuser govax's console with the times shortened (the commands' wait 3
seconds, by `dclcmd.SetLibraryWait`; the holds and WAITs fractions of a
second, masked back to VMS's), in 17 seconds. Every piece matches VMS's
but three: Z99's DIRECTORY (the VAX's COPY brought the exchange volume's
own files), H05's library named `DUA1:` where VMS kept the concealed
`SYS$SYSDEVICE:`, and SHOW PROCESS/SUBPROCESSES, which govax lacks. The
last two are DEVIATIONS.md's. `dclcmd`'s `TestLibraryReadersWait` holds
the readers and the versions in the names, and
`TestLibraryConcurrentInsertLocked` the status. The full suite passes
(one run had `cmd/govax`'s `TestConsoleTerminalKeys` time out waiting for
a prompt under the suite's load; it passed 20 times on its own beside a
FORTRAN suite's run, as the suite's known load flakes do).

### 2026-12-08 — subtask 7

The survey (S.6). Both of RMS's arbiters exist, the opener table and
ods2's accesses, and ods2 already defers a deletion to the last
deaccess; what's missing is that the whole-file writers and readers
take part. The writers are `createVolumeRecordsAllocated` (everything
behind `CreateRecordFile` and its kin) and COPY's block copy; the
readers are `readRaw` and `readVolumeRecords`, 49 call sites. TYPE,
SEARCH, CONVERT, and DCL's OPEN take part already. The author's case,
FORTRAN's PROG.OBJ read by another user's LINK as it is written, is the
plainest; LINK's image read by another's RUN is the worst. Decisions 7
to 12: the creator holds a claim and an access while it writes; a
reader holds one while it reads, and fails at once with RMS$_FLK in its
command's message; deletion follows ods2's delete-on-close; the same
process is another opener; the probe is written next, and subtasks 9
and 10 take its answers when it is run.

### 2026-12-08 — subtask 8, the second probe written

`testdata/shr155`: the holder S155H.COM (`@S155H mode file`: DCL's
OPEN/WRITE, /SHARE=READ, /SHARE=WRITE, OPEN/READ/WRITE, or OPEN/READ,
held half an hour until the case STOPs it), S155.COM's setup (S155M
assembled and linked, its object and image copied to S155L.OBJ and
S155X.EXE, S155.TLB, the symbol TS), and the cases in `s155.script`: W1
to W3 (a new file written, sharing nothing, reading, or writing), U1
(an existing file opened to update), R1 (one opened to read), M1, L1,
X1, C1 (MACRO, LINK, RUN, and `@` of a new version being written), and
Z99. Each holder is spawned `/INPUT=NL:`, so it shares no terminal.

A dry run on govax (the setup from the exchange volume, then every
case, with a scratch volume as SYS$SYSDEVICE) went through without a
script fault. Its answers, in the README, are the gap S.5 described:
TYPE and DIFFERENCES refuse at once with RMS$_FLK; COPY, SEARCH,
LIBRARY/INSERT, MACRO, LINK, RUN, and `@` read a new version that
hasn't been closed; DELETE and PURGE of a held file remove it at once.
One more is a fault of its own: APPEND to any held file says RMS$_FNF
where the file is there (it works with no holder), for subtask 10 to
put right with the rest.

### 2026-12-08 — the second probe's run

The author ran `testdata/shr155` on the simh VAX
(`testdata/shr155/vax/s155.raw`, the README's "What VMS did"). VMS
refused at once, with RMS$_FLK in each command's own message, every
reader of a file a writer keeps them from: TYPE, COPY, SEARCH,
DIFFERENCES, LIBRARY's input, MACRO, LINK, RUN, and `@` of a new version
another process was writing (the author's FORTRAN-then-LINK case is
L1's `%LINK-F-OPENIN`). Nothing waited. Decisions 8, 9, and 11 are
revised from it:

- **Sharing is the command's.** TYPE and SEARCH share writers (they read
  a file held /SHARE=READ or =WRITE); COPY's input doesn't. APPEND's
  output doesn't share writers, and a reader keeps it out.
- **Messages.** Decision 9's table holds each command's message and
  `$STATUS`. RUN and `@` end with `$STATUS` RMS$_FLK itself.
- **Deletion.** DELETE and PURGE of a file a writer has open are
  refused (FILNOTDEL, FILNOTPUR over RMS$_FLK); PURGE of one only read
  is done at once.

Two more things the log showed, which govax needn't follow now: a
writer's file DIRECTORY/SIZE showed 0 blocks used while open, and the
records of the /SHARE writers that STOP ended were lost (SHRR.TXT and
SHRW.TXT 0 blocks; NEWW.TXT, unshared, kept its record).

### 2026-12-08 — subtask 9

`rms/newfile.go`: the creator's hold, `MountTable.holdNewFile`, an
`ACPFile` with an access (`accessMode(FAC=PUT, SHR=NIL)`: Write,
NoRead, NoWrite) taken with `AccessFile` on the File just made, so the
records go through the one shared copy, and an opener claim of the same
FAC and SHR when the volume is in the mount table (found by its
`*volume.Volume`). `releaseNewFile` deaccesses it: the header written
back, the bitmaps flushed, the claim released, and a file marked for
delete meanwhile freed (ods2's delete-on-close). The writers that take
it:

- `createVolumeRecordsAllocated` (everything behind `CreateRecordFile`
  and its kin, `RewriteRecordFile`'s two writes among them), with a
  deferred release.
- `createVersion`, which now returns the hold with the file; its
  callers release it, in a defer: COPY's `createTextFile`,
  `createBinaryFile` (whose file deleted for want of room goes at the
  release), `createRecordFileFromHost`, `createBinaryFileFromHost`, and
  `createLaidOutFile`; EDIT's `writeNewVersion` and BACKUP's restore
  (released before a failed file is deleted, the defer as a safety net);
  BACKUP's save set, held from `CreateSaveSet` to `Finish`, with
  `SaveSetOutput.Release` deferred in `dclcmd`'s `backupSave` for a
  command unwound before it.
- `creator` carries the session's or context's `Mounts` for the claim.

Not changed: `$CREATE` and DCL's OPEN/WRITE (openers already), the ACP's
IO$_CREATE (the program's own access), and host files (no accesses).
Whole-file readers still read a file being written: subtask 10.

Tests (`rms/newfile_test.go`): `TestNewRecordFileHeldWhileWritten` (a
new highest version, checked at each of its three yield points: another
session's RMS open to read sharing everything, IO$_ACCESS, and
`HoldFile` to read and to update are refused; after, nothing is
accessed, both are let in, and the records read back whole),
`TestCopiedFileHeldWhileWritten` (COPY's block copy of a 200-block
file, likewise), and `TestNewFileReleasedOnUnwind` (a yield point that
panics, as a deleted process's command unwinds: the half-written file
is let go). Without the hold the first two fail at every yield point.
The full suite passes.

### 2026-12-08 — subtask 10

`rms/readhold.go`: a whole-file reader's hold, `holdToRead`, an opener
claim (FAC=GET) and an `ACPAccessWith` access with the reader's sharing,
an `ACPFile` whose `Deaccess` lets both go; a conflict is a
`*LockedError` naming the file found (`shownFile`, the concealed name
kept), and `ReadRawFile` and `ReadRecordFile` return the location found
with it. The sharing is `ReaderSharing`: `ShareReaders` (SHR=GET) for
`readRaw` and `readRecords` (every `ReadRawFile`, `ReadRecordFile`,
`ReadProcedure`, `ReadImageFile` caller), `ShareAll` for TYPE's and
SEARCH's openers, which took a claim alone before and now an access too
(so an LBR$OPEN's hold, an access with no claim, keeps them out), and
for `ReadRecordFileWith`. Each reads through the hold's File and lets it
go when done, a reader that yields mid-file holding it throughout. Taking
part:

- **COPY's input** (`inputHold`, `readCopyInput`): held from its open to
  the next input's or the copy's end; refused, an `*InputOpenError` over
  RMS$_FLK, `COPY-E-OPENIN` with $STATUS %X1067109A.
- **APPEND's output**: an `OpenDCLFile` failure was taken as "not
  there" (subtask 8's RMS$_FNF); RMS$_FLK is now `APPEND-E-OPENOUT` over
  it.
- **SEARCH**: a locked file is `SEARCH-W-OPENIN` over RMS$_FLK and counts
  as searched, so the command ends NOMATCHES, as VMS 7.1's did; it was
  `searchFailure`'s RMS$_FNF and NOFILE.
- **DIFFERENCES** opens through RMS already. A file found but refused
  (RMS$_FLK) is now named as a search finds it, with its version, as VMS
  7.1's DIFF named it (`openBlocks`, `Session.Search`). `$OPEN` itself
  leaves the resultant name empty on RMS$_FLK: a first try that filled
  it broke `TestFTN86Oracle`, where VMS 7.1's FORRTL named a locked file
  without its version (testdata/ftn86's DIALOG), so DIFF finds its
  version another way, likely a `$SEARCH` (unconfirmed).
- **MACRO, LINK, FORTRAN, PLI, ANALYZE, CREATE** (`openFailure`):
  `FileFailure` makes a `*LockedError` a `*LockedFailure`, and
  `openFailure` shows it as the utility's OPENIN over RMS$_FLK, named
  with its version, `$STATUS` the facility's OPENIN at the prefix's
  severity (`utilityStatus`: MACRO, LINK, COPY, DIFF, APPEND, LIBRAR,
  TYPE, from the log); FORT, PLIG, ANALYZE, and CREATE, which the probe
  didn't run, leave RMS$_FLK (unconfirmed).
- **LIBRARY's input**: `LIBRAR-W-OPENIN`, with the version
  (`libraryInputFailure`). Its own hold, which now keeps its own read
  out too (decision 10), is read through (`UpdateHold.Read`,
  `library.readHeld`: `/DATA` reading its library again). The log's
  revision date moved on by a refused insert (Z99) isn't followed.
- **LBR$OPEN** reads the library before it holds it: a locked read now
  goes to `holdLibrary`'s wait or RMS$_FLK, where it was RMS$_FNF
  (`foundOr` keeps the file found).
- **`@`**: `Session.LockedFileError`, OPENIN naming the file expanded
  with no version, $STATUS RMS$_FLK.
- **RUN**: `activationFailure` shows IMGNAME (`imageFileSpec`) over
  RMS$_FLK for a `*LockedError` (paging off) or `ErrACPAccessConflict`
  (`AccessImage`, paging on); $STATUS RMS$_FLK.
- **DELETE and PURGE** (decision 11): `writerHas`, an access that reads
  and keeps writers out, as `$ERASE`'s test: a file it can't join stays,
  in the `NotDeletedError`'s new `Locked`, and `notDeletedFailure` shows
  RMS$_FLK under it. A file only read is deleted, its blocks going at the
  reader's close (ods2). A reader that shares nothing (NoRead, no
  write) is refused too (unconfirmed). PURGE's FILNOTPUR is now in
  DELETE's facility, 147, %X10931230 as the log showed.
- TYPE's and SEARCH's refusals name the file by `shownFile` (the
  concealed SYS$SYSDEVICE: the log showed) where they named the physical
  device; `fullSpec`, no longer used, is gone.

Console tests that looked at a file a program still had open to write
(`TestAbandonedImage_*`, the working set and global section paging
tests' PAGES.DAT) read it with `peekRecords` (`console/peek_test.go`),
straight from ods2, as a check from outside the machine.

Tests: `rms/readhold_test.go` (`TestReadersAndHolders`, five holders by
each reader's sharing; `TestReaderHoldsWhileReading`;
`TestCopyInputLocked`; `TestDeleteHeldFile`; `TestUpdateHoldRead`),
`dclcmd/sharelock_test.go` (each utility's message and `$STATUS`:
MACRO, LINK, COPY, LIBRARY's input, DIFFERENCES, APPEND, SEARCH, DELETE,
PURGE), and `console`'s `TestDCLFile_lockedProcedure`. A draft of
subtask 11's replay of `s155.script` matched VMS's log in every refusal
but RUN's IMGNAME device (`DUA1:` for the VAX's `SIMVAX$DUA0:`); what
else differs is subtask 11's to mask or record (block counts of a file
open to write, a shared writer's records unflushed, OPCOM's
interleaving, SHOW PROCESS/SUBPROCESSES).

The full suite passes (`cmd/govax`'s `TestConsoleTerminalKeys` timed out
waiting for a prompt in one full run, the known load flake, and passed
on its own).

### 2026-12-08 — subtask 11

`multitest/shr155oracle_test.go`: `TestShr155Oracle` sets a multiuser
govax up as `s155.com` set the VAX up (the probe's files written to
SYS$SYSDEVICE:[S155], a concealed DUA1:, then MACRO, LINK, the COPYs,
and the text library typed at the console) and replays `s155.script`
through `oracleReplay`, its WAITs of three seconds half a second (masked
back), and compares each SEND's piece with VMS's log by `oracleRules`:
lbr155's masks (DECdtss's OPCOM events, the librarian's name, the
times), and `shr155Differences`, each with its reason. Every refusal
matches VMS's: each command's message, the file's name and version,
and `$STATUS`. The pieces that differ:

- **The run's**: VMS's log echoed U1#7's line in parts around an OPCOM
  message; and after four WAIT commands (U1#16, R1#2, R1#14, M1#6) the
  driver's WAIT for "$ " took the prompt before the WAIT's, so its next
  SEND went early and VMS's log has each SEND's output a piece or two
  later (U1#17 to R1#4, R1#15 to M1#4, M1#7 and 8). The text joined is
  govax's.
- **govax's** (DEVIATIONS.md's Phase 155 entry): a file open to write
  is 0/6 blocks on VMS and a file DCL's OPEN/WRITE made 1/6 (W1#3,
  W1#27, W2#15, Z99#1); a shared writer's record stays in its RMS buffer
  on VMS, so TYPE and SEARCH find no records (W2#3, W2#7, W2#8, W3#3);
  IMGNAME names the device with its node on VMS (X1#3, whose device is
  the run's too: the VAX's system disk was DUA0); SHOW
  PROCESS/SUBPROCESSES (Z99#3, #4).

Documents: USERS-GUIDE.md's "Files another process has open" (after
"Long commands", its example the replay's own output); VAX-VMS-INTERNALS.md
7.11's fifth yield rule, a file being written or read is open;
DEVIATIONS.md's Phase 155 entry, the new file's item resolved and the
second probe's open and unconfirmed items added (block counts,
records written through, IMGNAME's node, a refused insert's revision
date, which moved on VMS, and the unprobed utilities' statuses); PLAN.md
and CLAUDE.md.

The phase is done.

## Where things stand

- The author's hands-on checks: two SSH users' LIBRARY of one library at
  once (both changes kept); a program holding a library (LBR90X 12, 90
  seconds) while a user's LIBRARY or LINK waits, then goes on when it
  ends; a Ctrl/Y typed during such a wait, then CONTINUE, and again, then
  EXIT, in an SSH session; a `SPAWN/NOWAIT` subprocess aborted by a
  Ctrl/Y, and one with `/INPUT=NL:` that isn't.
- DEVIATIONS.md's Phase 155 entry, from the first probe: the retry's pace; MACRO and HELP
  readers; LINK's related name for a concealed device; SHOW
  PROCESS/SUBPROCESSES; an aborted subprocess's final status.
- DEVIATIONS.md's Phase 155 entry, from the second probe: the block
  counts of a file open to write; a shared writer's records written
  through; IMGNAME's node; a refused LIBRARY insert's revision date; the
  statuses of FORTRAN, PLI, ANALYZE, and CREATE, which the probe didn't
  run.
