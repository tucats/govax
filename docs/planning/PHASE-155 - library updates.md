# Phase 155 — Library updates

**Status:** planned 2026-12-08; subtasks 1 to 4 done 2026-12-08; subtask 5's probe written 2026-12-08, awaiting its run on the simh VAX.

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
   capitals. Subtask 1's first form, a name hold for volume files too,
   took no part in LBR$OPEN's holds and was replaced.
2. **A rewrite doesn't yield.** `RewriteRecordFile` suspends the
   session's yield point for its four steps, so a reader sees the file
   before or after, never between. Readers take no hold and never wait.
   Libraries are small; the cost is the machine held for one write.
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
   XFC$CONSOLE_CMD runs) it fails with RMS$_FLK at once.

Unconfirmed: how long VMS's LIBRARIAN waits for a held library, and its
message when it gives up; and whether a LINK or a MACRO reading a library
another process is changing waits on VMS (they open it with LBRSHR, so
likely yes), where govax's reads the library as it was. Subtask 4 is a
probe.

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
   and 5's unconfirmed rules and decision 2's readers. (written
   2026-12-08; the run is the author's)
6. The oracle test from the probe's log, and DEVIATIONS.md's Phase 155
   entry settled by it; any change to govax the log calls for.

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

## Where things stand

- Subtask 5's run on the simh VAX (the author), then subtask 6.
- The author's hands-on checks: two SSH users' LIBRARY of one library at
  once (both changes kept); a program holding a library (LBR90X 12, 90
  seconds) while a user's LIBRARY waits, then goes on when it ends; a
  Ctrl/Y typed during such a wait, in an SSH session and at the console.
- A new file still yields while it's written (`CreateRecordFile` and
  COPY, for every command), so a reader may find a new version half
  written: LIBRARY/CREATE's and `/DATA`'s new library, and every other
  output file. On VMS the creator has the file open and a reader gets
  RMS$_FLK. Not this phase's; noted for a later one.
