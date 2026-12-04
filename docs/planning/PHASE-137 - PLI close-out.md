# Phase 137 — the PL/I close-out and the VMS round

**Status:** done 2026-12-03. Planned 2026-11-29, as Phase 134; Phase 135
from 2026-12-01; Phase 137 from 2026-12-02, when the errata became Phase
135 and COMPLEX Phase 136. Needs Phase 136 (and so 135, 134, and 133). Part of the PL/I
program laid out in `PHASE-119 - PLI support.md` (Decisions 3, 20, 23).

## Goal

The PL/I program finished and checked on a real VAX:

- **the VMS round** (`testdata/pli137`): a volume of PLIGRTL's sources,
  every corpus program's `.MAR` files (both optimizer settings), and
  PCALC's, made by a generator; a procedure that has VMS 7.1's MACRO and
  LINK build PLIGRTL, link every program against it, and run each,
  logging the output; run on the simh VAX; `TestPLI137Oracle` holds
  govax's run of the same procedure to VMS's log, with every difference
  listed and explained. As FORTRAN's rounds did (`testdata/ftn86`,
  `testdata/f90r`), it checks govax's MACRO, LINK, CPU, and RMS as much as
  the compiler;
- **the documents finished**: PLI-MANUAL.md as a complete manual (every chapter,
  "Differences from VAX-11 PL/I", the PLIGRTL entry table, the ENVIRONMENT
  table, PCALC), PLI-INTERNALS.md complete (a map of the source at the
  end), HELP PLI, MANUAL.md's pointer section, VAX-VMS-INTERNALS.md where
  PL/I touches its mechanisms;
- **the test suite's shape**: `tools/testtimes` over every PL/I test, none
  over 30 seconds on the development machine;
- **the follow-up list**: "Where things stand", what the program left.

## Non-goals

- New language features.

## What exists

- The whole program; FORTRAN's VMS rounds as the model.

## What must be created

- `testdata/pli137` (generator, procedures, exchange and copy-out
  scripts, `vax/` logs) and its oracle test.

## What must be carried forward

- The follow-up list, less what Phases 135 (the errata) and 136 (COMPLEX)
  settle.

## Subtasks

1. **The VMS round's generator and procedure**, rehearsed on govax
   (`TestPLI137Procedure`) (done 2026-12-02).
2. **The round on the simh VAX**; the oracle; fixes for what it finds
   (round 1, done 2026-12-02).
2b. **Round 2**: the fixes checked on the simh VAX, `pli137AwaitingVMS`
   emptied. Split from subtask 2 at its end. (Round 2 run and its fixes
   done 2026-12-02; round 3, done 2026-12-03.)
3. **PLI-MANUAL.md finished.** (done 2026-12-02)
4. **PLI-INTERNALS.md finished.** (done 2026-12-02)
5. **The test suite's timing check** (done 2026-12-02). Split from the
   old subtask 5 at its start.
6. **PLAN.md's summary; the close-out.** (done 2026-12-03)

## Progress log

- **2026-11-29:** Planned with Phase 119.
- **2026-12-02:** Renumbered 136, then 137 the same day (`testdata/pli137`,
  `TestPLI137Oracle`), the errata (PHASE-135) and COMPLEX (PHASE-136) coming
  first. Its follow-up list is the errata's
  Part A where that phase settles an item; what the errata leaves stays
  for this phase's list.
- **2026-12-02, subtask 1:** `testdata/pli137` written: `gen.go` writes
  `exchange.cmd`, `pli137.com`, and `copyout.cmd`, as `testdata/f90r`'s
  does. The volume holds PLIGRTL's 19 sources; the corpus's sources and
  include files in `[PLI]`, each of its 159 programs and the 5 kernels
  compiled by govax into `[NAME]` (`/OPTIMIZE`) and `[NAMEN]`
  (`/NOOPTIMIZE`), with the files each reads (named for it, or named in its
  source: MANSEQ's RECFILE.DAT), its `.IN` and `.FDL`; the 6 programs of
  several modules both ways (their FORTRAN modules by govax's FORTRAN,
  which call no FTNRTL routine, so FTNRTL isn't built), each linked in
  every order of its `links.txt`, VMSINFO's library made first; the 24
  builds of `variants/builds.txt`, `[V_NAMEn]`; and PCALC both ways,
  `/G_FLOAT`, with fcalc's scripts and files. The procedure builds PLIGRTL
  (LINK without `/NOSYSLIB`, IMAGELIB giving LIBRTL), then PCALC (each
  script, the saved files by RECORDS, ONESHOT with `CALC$IMAGE`), then
  the corpus, modules, and variants. The volume is made quietly: a program
  PLI warns of, and every variant, is compiled `/NOWARNINGS/SHOW=NOTERMINAL`.
  Making it takes under 3 seconds; the whole procedure runs on govax in 16,
  so `TestPLI137Procedure` runs it whole, not in f90r's shards.

  The rehearsal: PLIGRTL builds with no message; PCALC in both builds
  prints every script's lines, the saved files, and ONESHOT as
  `TestPcalcMilestone` does; and 277 of the 364 corpus runs print their
  `name.out`. The 87 others (42 programs, both ways, and three variants) are
  a log file's differences from a terminal, three kinds, each in
  `pli137FileDifferences` with what must still hold: SYSPRINT 132 columns
  writing a file, not the test terminal's 80 (the same text but for its
  blanks and line ends); the line a condition interrupts written at image
  exit, after the condition's messages (the same lines, in another order);
  and ASKING's and MANREL's prompts, not written to a file.
- **2026-12-02, subtask 3:** PLI-MANUAL.md finished. The status note says what
  the compiler is, not what it will be; chapter 2's list of what compiled
  "so far" is a pointer to the chapters. Chapter 14's entry table has
  every entry of PLIGRTL's vector, 0 to 688 (it had skipped 56 to 304,
  the bits, conversion, picture, string, storage, condition, and GOTO
  routines, from the routines' own headers). Chapter 17 is introduced as
  the finished list, and gathers what is still NOTIMPL (Phase 135's
  follow-up list, each item probed: an array parameter of `CHARACTER(*)
  VARYING`, and an ENTRY whose RETURNS differs, still are) under "Not yet
  compiled"; chapter 19's COMPLEX entry has Phase 136's open choices.
  Three stale sentences, each probed first and now wrong: computed
  extents "not yet compiled" (5.2), nested procedures and begin blocks
  "not yet compiled" (5.3), a GOTO out of a begin block "still to come"
  (7.4), and `CHARACTER(x, n)`'s n "a constant for now" (6.10). The
  ENVIRONMENT table was already complete (every option sema knows). HELP
  PLI's opening, MANUAL.md's PL/I passages ("being built"), and
  VAX-VMS-INTERNALS.md (PLIGRTL beside FTNRTL: the libraries' table, the
  system volume, the locator's built-in images, the source map) brought
  up to date. Chapter 17's note on the VMS round waits for subtask 2.
- **2026-12-02, subtask 4:** PLI-INTERNALS.md finished: the status note
  says the program is done; the contents list section 20 (COMPLEX, which
  it had missed) and two new ones; section 2's transfer vector is its 87
  entries, 0 to 688 (it said "forty-eight so far" and stopped at 376), and
  its build diagram names every module. Section 21, "On a real VAX",
  describes the round, its volume, procedure, and rehearsal (its results
  wait for subtask 2); section 22 is the map of the source: the compiler's
  packages and their main files, what it shares with FORTRAN, PLIGRTL,
  the command, the debugger's part, PCALC, and the tests.
- **2026-12-02, subtask 5:** `tools/testtimes` over every PL/I test
  (`internal/pli/...`, `plirtl`, `pcalc`, `debugger`, and `dclcmd`'s and
  `internal/console`'s PL/I and PCALC tests, 666 in all): none over 30
  seconds run alone, the slowest `TestPLI137Procedure` at 17.8. In the
  whole suite (`go test ./...`, every test passing) it took 31.7, over the
  rule, so it now runs in three shards as TestF90RProcedure does
  (`pli137Shards`: the units dealt in turn, PCALC's two builds to the first
  two), each with the volume and PLIGRTL's build: 8.6, 9.3, and 3.5
  seconds alone, the check after them 0.04. Subtask 1's "runs it whole"
  no longer holds. The old subtask 5 split: the summary and close-out are
  subtask 6, after the round.
- **2026-12-02, subtask 2 (round 1):** the author ran the round on VMS 7.1
  (`vax/round1`). PLIGRTL assembled and linked with no message, every
  program built, and the procedure reached its end. `TestPLI137Oracle`
  compares a PL/I message by its identification (the texts are PLIMSG's on
  VMS) and drops the frames VMS's traceback shows in shareable images. It
  found three defects of govax's and one of govax's VMS:
  - **A GOTO out of an ON-unit ran off the stack** (`%SYSTEM-W-UNWIND`, an
    empty traceback, then OPCDEC or ACCVIO) in 21 programs and PCALC's
    scripts that leave an ON-unit by GOTO. PLIG$GOTO signals a condition
    and unwinds from its handler by a depth counted along every frame; but
    that condition is raised inside the ON-unit's handler, and VMS's
    `$UNWIND` doesn't count the frames from that handler's frame to its
    establisher (the Internals book, 4.4.5: "the loop stops counting while
    the skipped frames are being modified"), so the unwind overshot; and no
    explicit depth can stop in the establisher (4.4.6), where an ON-unit's
    label usually is. Fixed both ways: govax's `$UNWIND` counts as VMS's
    (`requestUnwind`, `handlerEstablisher`; `TestUnwind_multiplyActive`,
    the book's example), which made the old PLIGRTL fail on govax as on
    VMS; and PLIGRTL unwinds in two steps, PLIG$$UNWIND_TO: the ON-unit's
    frames back to CALL_UNIT (no handler frame between, the case that
    worked), then from CALL_UNIT, still inside the first handler, that
    condition's frames, its depth the mechanism array's establisher's plus
    the frames out to the label; an outer ON-unit's CALL_UNIT on the way
    goes on the same way. CALL_UNIT takes a fourth argument, the handler's
    mechanism array (0 for FINISH outside a handler, which falls back to a
    fresh PLIG$GOTO). GSMATCH 1,44. The `$UNWIND` change also has VMS's own
    FORRTL stop at `testdata/for80`'s case #853 as it did on VMS (round 1
    of Phase 80), where govax had run past it: `TestFor80RunsOnFORRTL`
    now expects that.
  - **A file's name in a message** was garbage or `'!AD'`: VMS's PLIMSG
    texts take it as `!AD`, a length and an address (UNDFILE, FILENAME,
    ONSOURCE seen; ENDPAGE, ENDFILE, KEY, IOERROR, CONDITION, CONVFILE,
    RECLOCOPT taken to be the same, unconfirmed). PLIGRTL passes the length
    and address; a file condition's signal is now its name's length and
    address, then the descriptor, cell, flags, and key ($FAO count 6;
    PLIRTL_CONDITION's S_ fields, ONCODE's, ONFILE's, and DATAFIELD's
    offsets), as is a compiled SIGNAL statement's (`ir.fileSignalArgs`);
    govax's texts take `!AD`.
  - **ALLOCATE with an OFFSET to set** stored the heap address in the
    offset unconverted (SIZEDSTRUCT's ACCVIO on VMS; govax's memory
    happened to be writable at the wrong address). The offset now gets the
    address less its area's (`Allocate.SetArea`), as an assignment would
    convert it; PLI-MANUAL.md's 8.2 says so.
  - **TYPE of a print file into a batch log** keeps the records' carriage
    control on VMS (DEVIATIONS.md, open; FILES, PAYROLL, PAGES, PUTLIST).

  The other differences are `pli137VMSDifferences`'s: FTN$SECNDS and
  GOVAX-I-NOGENERATION, govax's own; the traceback's routine names
  (govax's MACRO takes the compiler's, VMS's the labels); a PC in PLIGRTL;
  OTS$POWHJ_R3's and MTH$HSQRT's last bits, within Phase 77's Decision 4
  (mth77 holds POWHJ_R3(3,-5) within 3 bits; the exact value of VMS's
  rounds to ...225 at 34 digits, as VMS printed). PCALC.SESSION's missing
  results followed from the unwind failure earlier in the STATE script.
  The sections round 1 made with what changed are `pli137AwaitingVMS`,
  for round 2: `testdata/disks/pli137-exchange.dsk` rebuilt (round 1's
  kept as `-round1`), results to `vax/round2`. The whole suite passes;
  no PL/I test is over 30 seconds (TestErr113BProcedure, FORTRAN's, took
  34.7 in the whole run).
- **2026-12-02, subtask 2b (round 2):** the author ran round 2 on VMS 7.1.
  Every section before RECID matches VMS's (but `pli137VMSDifferences`'s):
  round 1's awaiting sections before it (BIFS, CNVGET, CONVERSION,
  CPLXARITH, DATANAME, ERRCODES, EVALUATE, KEYERR, MANPART, NONLOCAL,
  OPTLOOPS, RECERR: the GOTOs out of ON-units and the `!AD` messages),
  and PCALC's scripts in both builds. Then RECID's `READ` of a `BLOCK_IO` file was ERROR
  (neither RECID nor FXCSIZ; this entry first said ENDFILE, from a later
  pass's traceback; round 3 below has why), where govax reads the first
  block; the ERROR ON-unit's `GOTO RESUME` went back to L2, so the program ran on,
  four new file versions a pass, until the author stopped it, and the
  versions filled the index file (IDXFILEFULL): RECIDN and every section
  after it, the M_ and V_ builds too, failed to build. Findings and fixes:
  - **The block read.** PLIGRTL's `$READ` has RAB$L_BKT 0, RAB$W_USZ 512,
    RAB$L_ROP 0, FAC GET and BIO, SHR GET, straight after `$CONNECT`, of a
    file three `$PUT`s wrote (its end of file 20 bytes into block 1, on
    the returned volume as govax would write it). The RMS manual (B.3.12)
    has the next block pointer at the file's start after `$CONNECT`;
    BIFS's block reads, after a `$SPACE`, of a file `$WRITE` made, worked.
    Not settled: `testdata/pli137/blk137.mar`, run first in round 3, reads
    such files nine ways (BKT 0 and 1, shared and not, BIO alone, `$SPACE`
    first, a file ending in block 3, one `$WRITE` made, fewer bytes than
    the end's, two blocks at once); `blk137.out` is govax's, from the
    manual, which `TestPLI137Procedure` holds.
  - **RECID** sets RESUME past that READ, so a failure there goes on.
  - **ENDPAGE in an ON-unit.** RECID's ON-unit filled SYSPRINT's page and
    VMS's last-chance handler reported ENDPAGE, a warning with a
    traceback: a condition raised in an ON-unit skips the frames the first
    condition's search passed, the main procedure's among them when it
    established the ON-unit, and with it PLIG$MAIN_HANDLER's implicit
    actions. govax did the same. NESTED_HANDLER now does the ones that go
    on (ENDPAGE's new page, FINISH, NAME's message) when the establisher
    is the main procedure's frame and no ON-unit takes the condition; for
    an inner block's ON-unit VMS goes on to the frames outside, as before.
    UNDERFLOW's implicit action isn't done there (unconfirmed what VMS's
    VAX-11 PL/I does; its default handler reports it). `testdata/pli/onpage.pli`.
  - **PLIMSG's texts** are now seen for ERROR (`PL/I ERROR condition.`),
    ENDFILE, ENDPAGE, KEY, and UNDFILE (`PL/I ENDFILE condition on file
    'B'.`), and NAME (`PL/I compiler/run-time error. Please submit an
    SPR.`); govax's are its own (Phase 119's Decision 16), and the oracle
    compares a message by its identification. Left for a later phase.

  The oracle now reads round 2 (its log cut: 405,075 lines of RECID's
  later passes, marked); `pli137AwaitingVMS` is a rule, RECID and every
  section after it, BLK137, and ONPAGE. Round 3's volume is built (round
  2's kept as `-round2`), results to `vax/round3`. The whole suite passes.
- **2026-12-03, subtask 2b (round 3):** the author ran round 3 on VMS 7.1,
  with nothing looping. BLK137 answered the block read: VMS's `$READ`
  transfers whole blocks, as far as the one holding the end of file, but
  RAB$W_RSZ counts only the bytes before the end of file (RECID.DAT's
  block: 20; a file ending 506 bytes into block 3: 512, 512, 506). So
  RECID's READ of 20 bytes into a `CHARACTER(512)` was PL/I's ERROR for a
  record of the wrong size (a block is a record, the user's manual's 6.2.4),
  and PLIGRTL was right; govax's RMS returned 512. BLK137 showed two more
  rules: a read at the end of file leaves the RFA naming the block it
  tried (2 after block 1), and `$OPEN` with FAC=BIO alone has no read
  access (`$READ` is RMS$_FAC). `$CREATE` with BIO alone still writes
  (for81's SHORT.DAT, on VMS), so only `$OPEN`'s implied GET is withheld.
  govax's RMS (`blockio.go`, `fab.go`'s `facAccess`) now does all three. The
  whole-block transfer is idx88's dumps' rule: they show the zeros past
  the end of file, and a short transfer broke `TestIdx88Oracle` until the
  clipping was moved to RSZ alone. `blk137.out` is now VMS's output;
  `TestBlockIO` reads with GET and checks BIO alone. RECID's expected
  output has the ERROR line, worked from the rule (the program unchanged
  but its comments). RECID and ONPAGE differ from VMS only in TYPE of a
  print file to a batch log, FILES's known difference, and are listed in
  `pli137VMSDifferences`; every other section from RECID on, the M_ and V_
  builds included, matches VMS. The oracle reads round 3, the whole log;
  `pli137AwaitingVMS` is gone. The whole suite passes.
- **2026-12-03, subtask 6:** the close-out. PLAN.md has the phase's
  summary and its index row; the PL/I program's "will compile" is
  "compiles". PLI-INTERNALS.md's section 21 has what the round found, and
  PLI-MANUAL.md's chapter 17 what a real VAX checked and the message texts that
  still differ. CLAUDE.md no longer calls the PL/I compiler in progress.

## Where things stand

The PL/I program is done. What it leaves, with the follow-up lists of
the phases before it (PLI-INTERNALS.md's 19.13, the errata's; Phase 136's
"Where things stand" and PLI-INTERNALS.md's 20.6, COMPLEX's):

- **PLIMSG's texts.** VMS's run-time messages read `PL/I ENDFILE
  condition on file 'B'.`, `PL/I ERROR condition.`, and for NAME `PL/I
  compiler/run-time error. Please submit an SPR.`; govax's are its own
  (Phase 119's Decision 16), and the oracle compares a message by its
  identification. Taking VMS's texts would change about 25 corpus `.out`
  files and `vmsdef/plimessages.go`; the rest of PLIMSG's texts would need
  a probe that signals each value and logs its message.
- **UNDERFLOW in an ON-unit the main procedure established.**
  NESTED_HANDLER does ENDPAGE's, FINISH's, and NAME's defaults there, not
  UNDERFLOW's zero; what VAX-11 PL/I does there is unconfirmed, and VMS's
  default handler reports it.
- **TYPE of a print file into a batch log** keeps the records' carriage
  control on VMS (DEVIATIONS.md, open): FILES, PAYROLL, PAGES, PUTLIST,
  RECID, ONPAGE.
- **The traceback's routine names**: govax's MACRO takes the compiler's
  (`BEGIN%12`, `OUTER`), VMS's MACRO the labels (`BLKTRACE.OUTER.BEGIN$12`).
  Which is right for the debug records PL/I's compiler would write is
  unconfirmed.
- **The objects.** `copyout.cmd` brings back PLIGRTL's and PCALC's
  objects as VMS's MACRO made them (`vax/round3`); a test comparing them
  record by record with govax's MACRO's, past the header's dates and
  versions, is still to write.
- **RMS's block I/O**, unconfirmed: whether `$READ` at the end of file
  moves the next block pointer (govax's doesn't), and FAC=BRO alone's
  access, taken to be BIO's.
