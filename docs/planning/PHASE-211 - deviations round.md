# Phase 211 — A deviations round

**Status:** planned 2026-12-28, at the author's request, from a reading of
all of `docs/DEVIATIONS.md` against the code. The author answered the
plan's questions the same day ("The author's answers" below): run from
subtask to subtask, stop at the probes' runs.

## Goal

`docs/DEVIATIONS.md` is shorter and truer at the end of the phase than at
its start. Three kinds of work do that:

- **Cleanup.** Entries that later phases overtook are marked resolved
  where they were written, and an entry with every bullet resolved moves
  to `DEVIATIONS-RESOLVED.md`.
- **Fixes.** Where VMS's answer is already in a probe's record or a
  manual, govax is changed to give that answer.
- **Probes.** Where one console session on the simh VAX can settle a
  rule, a probe asks, an oracle holds govax to the answer, and govax is
  fixed where it differed.

The measure at the start: DEVIATIONS.md has 4,864 lines and 140 entries.
The close-out records both figures again.

## Non-goals

- **Rules that need two interactive logins.** The author's simh VAX runs
  VMS without a license and permits one login. The list in the Phase 151
  entry ("For a probe round with several logins") stays as it is.
- **Entries that are govax's own design.** SSH and the web terminal, the
  job controller and the symbiont as Go code, CPU time measured rather
  than sampled, RAM disks beside a DECram that the VAX doesn't have.
  No probe would change them. Subtask 19's restructuring puts them in
  a part of their own.
- **The phase-sized items.** Four items found by the reading are each a
  phase: see "Candidate phases" below. They go to PLAN.md, not into this
  phase.
- **EDT's and the accounts' leftover rules** (Phases 153 and 166 to 171).
  Both can be probed, and both pay least for the effort; the accounts
  round also needs TESTER made again on the rebuilt VAX.

## Survey (2026-12-28)

The whole of DEVIATIONS.md was read, and the entries that looked stale
were checked against the code. What follows is what the reading found,
by kind. An item marked *checked* was confirmed in the code on
2026-12-28. An item marked *by the entry* rests on the entry's own text
and is checked again when its subtask starts.

### Stale entries

These entries describe a govax that no longer exists. Each was written
before the phase that changed its subject.

| Entry | What it says | What is there now |
|---|---|---|
| [Phase 22] `FAB$C_UDF` | `$CREATE` refuses RFM 0 with `RMS$_RFM` | *Checked*: `rms/create.go` accepts undefined records for a sequential file, from `testdata/idx88`. The whole entry moves. |
| [Phase 25] No job or cluster tables | no `LNM$JOB`, quotas and protection ignored | *Checked*: `LNM$JOB` (Phase 45), table profiles (Phase 94), `lnm/quota.go`. Left: the job table's quota in SHOW LOGICAL/FULL (the Phase 184 entry). |
| [Phase 25] Smaller simplifications | "govax has no `SYS$EXIT`" | `$EXIT` runs an image down since Phase 210. The bullets on govax's own commands are candidate phase 1's. |
| [Phase 26], about twelve entries | one process, no scheduler, no paging, one operator terminal, no rights database, only terminal and mailbox drivers | Phases 43 to 49 (processes, the scheduler, waits, deadlocks), 63 to 67 (paging), 93 to 95 (protection, privileges, the rights list), 150 (OPCOM, REPLY, the operator log), 162 (I/O counts), 198 (the tape driver). Each bullet is checked one at a time. |
| [Phase 47] Lock rules | record-lock deadlocks wait forever | *Checked*: `lck/deadlock.go`, and `rms/recordlock.go` asks `Deadlocked()` (Phase 49). |
| [Phases 43–48] Multiprocessing rules | no SYS$SYSTEM for MCR, no `$STATUS` for SPAWN, LOGOUT's zero I/O counts | The system volume has SYS$SYSTEM, the console's DCL keeps `$STATUS`, and Phase 162 counts I/O. *By the entry*. |
| [Phase 49] Rules chosen | `IO$M_TIMED` with a limit waits without one | Resolved in Phase 143, as the Phase 26 terminal entry already says. |
| [Phase 51] Ctrl/Y in a subprocess | "No ATTACH" | *Checked*: `console.dcl` has the verb. |
| [Phase 95] Accounts | `$GETJPI` by code refuses the account items "until a probe gives their `$JPIDEF` codes" | *Checked*: the codes are in `vmsdef` (`JPI$_LAST_LOGIN_I` is ^X213). `LAST_LOGIN_I` is answered by code already; `LOGIN_FAILURES` and `LOGIN_FLAGS` are in the by-name table only. A few lines move them. |
| [Phase 155] Library updates | SHOW PROCESS/SUBPROCESSES is IVQUAL | *Checked*: the qualifier is in `console.dcl` (Phase 174). |
| [2026-10-06] The control keys | "check the unconfirmed items on simh" | Nearly every bullet carries a "Resolved in Phase 149" or "152" mark. What is left is read against the present console. |
| [Phase 50] Lexical functions | "the DCL Dictionary, their reference, isn't among the project's manuals" | The 7.3-1 Dictionary's text is in the VMS documents now, so each choice can be checked by reading. Subtask 2. |

One entry looked stale and isn't: [Phase 27]'s `.ENABLE TRUNCATION`.
`asm/macrodir.go` knows the option's name and still answers
`GOVAX_IGNORED`.

### Fixes with VMS's answer in hand

| Item | Entry | Evidence |
|---|---|---|
| The new PSL of an exception | [Phase 210], "a suspected difference from the VAX architecture" | *Checked*: `cpu/handlefault.go` clears T and TP only. Section 6.8 of the architecture manual (May 1982) clears N, Z, V, and C and says "The PSL is initialized to a canonical state". |
| DISALLOW's refusal | [Phase 148], [Phase 150] | `testdata/vol148`'s M05: `%DCL-W-CONFLICT, illegal combination of command elements - check documentation`, then ` \SYSTEM\`, `$STATUS` %X00038258. govax says `%DCL-E-BADQUALIFIERCOMBO`. |
| DCL's OPEN of a mailbox | [Phase 151], open | *Checked*: OPEN takes a printer as a record device (`dclshell/dclfile.go`'s `printerStream`) and NL:, nothing else. RMS opens a mailbox for a program (`rms/recdevice.go`). |
| A Go utility's `/OUTPUT` to a printer | [Phase 161], open | `DIRECTORY/OUTPUT=LPA0:` is `RMS$_DNR`. *By the entry*. |
| The trailer page's Qualifiers line | [Phase 161], P63 | VMS's bytes are in `testdata/prt161`; govax wraps at the word. |
| `COPY SYS$INPUT file` in a procedure | [Phase 174], "found, not fixed" | `%DCL-E-AMBIGUOUS` at any level. *By the entry*. |
| A login's working set | [Phase 174], open | VMS 7.1's login raised TESTER's WSQUOTA, WSEXTENT, and WSDEFAULT to PQL_M's minimums (`testdata/run174`'s T01). *Checked*: `Sysgen.LoginQuotas` gives the account's values. |
| A second volume with a mounted label | [Phase 148] | "VMS refuses it"; govax's logical name supersedes the first. *By the entry*; VMS's message is to be found in the manuals or asked in the services probe's procedure. |
| NULs before a prompt | [Phase 177] | `testdata/tt143`: three NULs before a recalled prompt. `testdata/mu151`: CR LF and eight NULs before `DBG> `. govax writes one and none. |

### Rules that a probe can settle

Each needs one console session and SYSTEM alone. The entries name the
probe they want, often in so many words ("settle each with a fixture",
"open; check on VMS", "a probe would send ...").

- **MACRO fixtures.** [Phase 27] "Object encoding choices no fixture
  confirms" (a byte displacement left to the linker, a binary operation
  on constants in an expression left to the linker, a negative constant,
  `. =` backward, an unnamed or absolute `.PSECT` first); [Phase 27]'s
  undefined local label and where MACRO lists it; [Phase 28]'s `;`
  inside `<...>` and the output of `.ERROR` and `.WARN`.
- **Services.** [Phase 26] `$ASCTIM`'s hundredths and `$BINTIM`'s
  `--1989`; [Phase 26] a mailbox request's status at `$DASSGN` and
  `$CANCEL`; [Phase 94] a temporary page-file section after its last
  mapping; [2026-10-06] a FAB that asks for no access, and
  LIB$GET_INPUT; [Phase 175] DCL's `$STATUS` after an exit status of -1;
  [Phase 210] a CHMS with other codes, `$CANEXH` during `$EXIT`, and
  `$FORCEX` of a process that runs no image.
- **DCL.** [Phase 151] and [Phase 161] which check comes first in an
  expression (UNDSYM before EXPSYN); [Phase 50]'s leftover choices;
  [Phase 51]'s F$CONTEXT, F$DEVICE, F$FILE_ATTRIBUTES, and F$IDENTIFIER
  where the Dictionary is silent; [Phase 210] STOP at the Ctrl/Y level
  of a procedure; the statuses that mu151 lost to `F$FAO("!XL",
  $STATUS)`.
- **Files.** [Phase 117] a Stream_LF file's carriage control after COPY
  and OPEN/APPEND; [Phase 137] TYPE of a print file to a log; [Phase
  139] a directory file's revision count and APPEND/NEW_VERSION's;
  [Phase 113] where VMS puts a file.
- **Terminal bytes.** [Phase 143] Ctrl/O's Output on; [Phase 177]
  INQUIRE's and READ/PROMPT's prompts, `_$ `, and a `$QIO` write after a
  line read; [Phase 151] SET PASSWORD's time limit and the order of its
  checks; [Phase 180]'s login dialog rules; [Survey 6] control
  characters in an OPCOM message.

## Decisions

1. **One phase, a subtask to a fix.** Each small fix is a subtask and a
   commit of its own, with its tests, its DEVIATIONS.md mark, and any
   document that the change touches.
2. **A bullet goes on evidence.** A stale bullet is marked resolved only
   when a test shows the present behavior. If no test does, the subtask
   adds one. The mark names the phase that did the work, as CLAUDE.md
   asks: "*(Resolved in Phase N.)*". Where the work is this phase's, the
   mark says Phase 211.
3. **Nothing is deleted from DEVIATIONS.md.** A resolved bullet keeps its
   text and gains its mark. An entry with every bullet resolved moves
   whole to `DEVIATIONS-RESOLVED.md`.
4. **VMS wins.** Where a probe or the DCL Dictionary shows that govax
   differs with no reason to, govax changes, in the subtask that found
   it.
5. **The probes are `govax probe` probes** (Phase 178): a `NAME.probe`,
   its script, and its sources in `testdata/NAME`, run by the author at
   the simh VAX and by an oracle test at govax. Each has a README. The
   VAX was rebuilt on 2026-12-20, so each probe's SETUP creates what it
   needs and presumes nothing.
6. **The first probes need no second user.** The MACRO fixtures, the
   services program, and the DCL probe run as SYSTEM. The files and
   terminal probes are planned only after those are in (subtask 16).
7. **Clean room.** The MACRO fixtures call no system macro, so their
   listings show no expansion from the VMS macro library. The objects,
   their ANALYZE/OBJECT reports, and those listings are real MACRO's
   output, which the barrier allows.
8. **A fix that turns out phase-sized stops.** If a subtask finds that
   its fix needs a design of its own (the exception PSL changing what
   the microkernel's handlers rely on, say), the subtask records what it
   found, leaves the entry open with the finding, and the item goes to
   PLAN.md's candidates.

## Candidate phases

The reading found four items that are each too large for a subtask. They
are added to PLAN.md's candidate phases with this phase.

1. **Go commands on an image's footing.** Three entries describe one
   gap. User-mode logical names aren't run down after a command that is
   Go code ([Phase 25]). `DEFINE/USER SYS$OUTPUT` is followed by
   DIFFERENCES alone among the Go utilities ([Phase 113]). A successful
   DELETE, DUMP, or SHOW PROCESS leaves DCL's `%X00030001` where the VMS
   image leaves `%X10000001` ([Phase 25], [Phase 117], [Phase 174]).
   The records are `testdata/pg66`, `err113`, `sum117`, and `run174`.
2. **The node in device names.** VMS writes `SIMVAX$DUA1:` where govax
   writes `_DUA1:`: a DISK$ name's equivalence ([Phase 148], [Phase
   191]), JPI$_IMAGNAME ([Phase 159], open), IMGNAME's device ([Phase
   155]), the operator log's name ([Phase 150]). RMS must first accept
   the form as a device name. Phase 188 gave the node its name.
3. **Process quotas charged.** ASTLM, TQELM, FILLM, BYTLM, BIOLM, and
   DIOLM are recorded and reported, and mostly not charged: eight
   [Phase 26] entries say "no quota", and [Phase 95] and [Phase 174]
   show the limit where VMS shows what is left. `testdata/run174` has
   VMS's numbers (the QLOW process, L01's TQ 7 of 8).
4. **A debugger round.** A break on an unhandled exception is taken in
   the condition dispatcher, not at the fault ([Phase 42], [Phase 73],
   [Phase 175]); the rest of [Phase 42]'s list (WHEN's `.LABEL`, CALL's
   `%REF` and `%DESCR`, EXAMINE with two type qualifiers, `%LINE` with
   no code, SHOW CALLS in a handler, SET MODE NOLINE); the keypad and
   character set sequences at the debugger's start and EXIT ([Phase
   151]). VMS's logs for all of it are in `testdata`.

## The author's answers (2026-12-28)

The plan asked five questions. The answers:

1. **Pace.** Run from subtask to subtask, a commit each, and stop at the
   probes' runs.
2. **The probes' runs.** Whatever schedule works. So the probes are
   written together and run in one sitting (Decision 9).
3. **DISALLOW.** VMS's `%DCL-W-CONFLICT` names one of the two elements
   (` \SYSTEM\`), and which one is known from one case. The author would
   wait for the DCL probe if the fix depends on it at all. It does, so
   the fix follows the probe (Decision 10).
4. **By-design entries.** Yes, and more: DEVIATIONS.md began as a
   chronological log and is hard to follow, so restructure it (Decision
   11).
5. **The later probes.** No change asked. The DCL probe moves up, since
   DISALLOW needs it; the files and terminal probes stay held for the
   review.

Decisions that follow from the answers:

9. **One sitting for the first probes.** The MACRO fixtures, the
   services program, and the DCL probe are all written before any is
   run, and the phase stops once for the three runs.
10. **DISALLOW after the DCL probe.** The probe asks which element the
    segment names for several kinds of DISALLOW clause (two qualifiers,
    a qualifier and a parameter, `ANY2`, a negated qualifier), and the
    fix follows its answers.
11. **DEVIATIONS.md is restructured at the close-out**, by subject and
    not by phase, with what is open first. The outline is written into
    this doc before the rewrite, so that the author can change it.
    Nothing is deleted (Decision 3): each bullet keeps its text, its
    phase, and its marks, and the entries that are resolved whole are in
    DEVIATIONS-RESOLVED.md already.

## Subtasks

1. **The cleanup.** Every entry in the survey's "Stale entries" table,
   and each bullet of the [Phase 26] entries: checked against the code,
   held by a test, marked or moved (Decisions 2 and 3). The two `$GETJPI`
   account items answered by code ([Phase 95]). The baseline figures
   taken again. (done 2026-12-28)
2. **The lexical functions against the DCL Dictionary.** Each choice in
   "[Phase 50] Lexical functions: choices without the DCL Dictionary"
   and in [Phase 51]'s lexical entry, read against the 7.3-1 Dictionary:
   confirmed, fixed, or left for the DCL probe with the reason. (done
   2026-12-28)
3. **The new PSL of an exception.** The architecture manual's exception
   sequence read in full (the May 1982 text, and the 1987 manual for the
   fields); `cpu.HandleFault` changed to give an exception's handler the
   canonical PSL; a test for each field; the microkernel's handlers and
   the condition oracles rechecked (Decision 8 if they object). (done
   2026-12-28)
4. **DCL's OPEN of a mailbox**: OPEN, READ, WRITE, and CLOSE on a
   mailbox as a record device, over `rms/recdevice.go`. What READ does
   at an empty mailbox is asked in the DCL probe if no manual says.
   (done 2026-12-28)
5. **Printers.** A Go utility's `/OUTPUT` to a printer (done
   2026-12-28); the trailer page's Qualifiers line as P63 has it (not
   done then: one case doesn't give the rule, so it went to the
   printing probe, subtask 18a; done 2026-12-29 with that probe's
   answers, subtask 18b).
6. **`COPY SYS$INPUT file` in a procedure.** (done 2026-12-28)
7. **A login's working set** raised to PQL_M's minimums, as `$CREPRC`
   raises a quota below them. The tests and documents that show a
   login's working set updated. (done 2026-12-28)
8. **A second volume with a mounted label**, refused as VMS refuses it.
   (done 2026-12-28)
9. **NULs before a prompt**: three before a recalled prompt, CR LF and
   eight before `DBG> `. The oracles that mask them unmasked. (done
   2026-12-28)
10. **The MACRO fixtures probe written**, `testdata/mar211`: about ten
    small sources, each asking one rule of the survey's list; the
    procedure that assembles them and writes each object's
    ANALYZE/OBJECT report. (done 2026-12-28)
11. **The services probe written**, `testdata/svc211`: one MACRO program
    of numbered cases and a procedure around it, asking the survey's
    services list. (done 2026-12-28)
12. **The DCL probe written**, `testdata/dcl211`: the survey's DCL list,
    DISALLOW's segment (Decision 10), and whatever subtasks 2 to 9 left
    for it. **The phase stops here for the author's three runs.** (done
    2026-12-28)
13. **The MACRO fixtures' answers**: an oracle in `internal/asm`, govax
    fixed where it differs. (done 2026-12-28)
14. **The services probe's answers**: a multitest oracle, govax fixed
    where it differs. (done 2026-12-28)
15. **The DCL probe's answers**: an oracle, govax fixed where it
    differs, and DISALLOW's refusal as VMS words it, `%DCL-W-CONFLICT`
    with its segment and `CLI$_CONFLICT`'s status, for every DISALLOW in
    the grammars. Tests, USERS-GUIDE.md, and help updated.
    (done 2026-12-28)
16. **Review.** What the three probes settled, what they left, and
    whether the files and terminal probes go ahead. (done 2026-12-28:
    "The review" below; they go ahead, with two more, and subtasks 17a,
    18a, and 18b are added)
17. **The files probe**, `testdata/fil211` (held until subtask 16).
    (done 2026-12-28: written and run at govax; the VAX's run is the
    second sitting's)
    17a. **The DCL probe's second round**, `testdata/dcl211b`: what the
    first left unconfirmed that one console can ask. (done 2026-12-28:
    written and run at govax; the VAX's run is the second sitting's)
18. **The terminal bytes probe**, `testdata/tty211` (held until subtask
    16). (done 2026-12-28: written and run at govax; the VAX's run is
    the second sitting's)
    18a. **The printing probe**, `testdata/prt211`: trailer pages on
    forms of several widths. The phase stops here for the author's runs
    of the four probes, at one sitting. (done 2026-12-28: written and
    run at govax; the VAX's run is the second sitting's)
    18b. **The second sitting's answers**: an oracle for each probe,
    govax fixed where it differs. (done 2026-12-29)
19. **DEVIATIONS.md restructured** (Decision 11): the outline first, in
    this doc; then the rewrite, checked mechanically (every bullet of
    the old file is in the new one or in DEVIATIONS-RESOLVED.md).
    (done 2026-12-29)
20. **The close-out**: DEVIATIONS.md's figures, PLAN.md's summary,
    CLAUDE.md, and the documents that the fixes touched. (done
    2026-12-29)

## The review (subtask 16, 2026-12-28)

**What the first sitting settled.** The three probes asked what the
survey's "Rules that a probe can settle" listed under MACRO fixtures,
services, and DCL, and every question got an answer.

- `testdata/mar211`: ten fixtures. Seven encodings were confirmed and
  three differed, all fixed (subtask 13). [Phase 27]'s object encoding
  entry is resolved and moved.
- `testdata/svc211`: fifty-nine cases. Thirty-one agreed and seven
  rules differed, all fixed (subtask 14). The 2026-10-06 entry is
  resolved and moved.
- `testdata/dcl211`: seventy-two cases. About half of the groups
  agreed. The rest are fixed (subtask 15), among them the last line of
  two older oracles' difference lists (mu151's T04, vol148's M05), and
  DISALLOW's message for every command.

**What it left.** Three kinds of thing.

- *Differences that are kept, with a reason.* `$GETMSG` of
  `%X08000004` (one value, no rule; *resolved in Phase 214*). CALL of
  a plain label, where VMS
  7.1 and VMS 7.3 differ and govax follows 7.3. The FAB's STV after an
  open (govax's RMS assigns no channel). F$DEVICE's order.
- *Work for candidate phases.* The node in a `DISK$` name. The
  debugger's keypad sequences, EXIT at the Ctrl/Y level of a debugged
  image, and a session's Ctrl/Y during GO (a debugger round).
- *Choices that are still unconfirmed*, each small. "Where things
  stand" lists them by subtask. Most can be asked at one console, and
  they are the second round of the DCL probe below. A few can't: a
  group volume of another UIC group (two users), a CHMS with code 1
  (nothing to see), HW_MODEL's and STS's keywords (no manual names
  them), `testdata/priv94`'s section (the two probes differ in what the
  program did first, and svc211's answer stands).

**The second sitting.** The author's answer to the plan's second
question was that probes can be run on whatever schedule works. So the
held probes go ahead, and two are added. All four are written before
any is run, as the first three were, and the phase stops once.

1. **`testdata/fil211`, files** (subtask 17). From the survey's list:
   - [Phase 117] A Stream_LF file with no carriage control, after COPY
     alone and after OPEN/APPEND alone: which one gives it carriage
     return carriage control.
   - [Phase 137] TYPE of a print file into `@.../OUTPUT=file`, a file
     for each kind of record control (a line before, a line after, a
     bare carriage return, a page), and DUMP/RECORDS of the log, so
     that the rule for the records shows and not only the text.
   - [Phase 139] A new directory's revision count after each file made,
     renamed, and deleted in it, and after SET DIRECTORY.
   - [Phase 113] Where VMS puts a file: 8-block files made one at a
     time on the probe's own blank disk, each one's first block shown,
     until some gaps appear. This gathers data. If the rule turns out
     to be the file system's extent cache, the fix is not this phase's
     (Decision 8), and the entry gets the finding.
   - From subtask 13: where MACRO's summary goes when SYS$ERROR and
     SYS$OUTPUT name different files.
   - No probe is needed for [Phase 139]'s APPEND/NEW_VERSION: VMS's
     output file was revised once (sel139's A02 and A03), and govax's
     is fixed in the subtask.
2. **`testdata/dcl211b`, DCL's second round** (subtask 17a). What
   subtask 15 left unconfirmed:
   - Two private volumes of one label in one job, and MOUNT/SHARE and
     MOUNT/SYSTEM of a label that a system or a shared volume has,
     which V04 and V11 meant to ask and didn't, since each began with
     the volume that the case before had left mounted. A volume marked
     for dismount (a file open on it), and a second volume of its label.
   - Which of two qualifiers counts where VMS allows both, each with
     something there to act on: LIBRARY/INSERT/REPLACE of a module that
     the library has, SET ENTRY/HOLD/RELEASE of a held job in both
     orders, BACKUP/LIST/FULL/BRIEF of a save set in both orders, SHOW
     SYMBOL/LOCAL/GLOBAL and /GLOBAL/LOCAL of a name that is both.
   - CONFLICT's segment for other shapes of DISALLOW: a qualifier with
     a negated one, three qualifiers, a qualifier with a parameter, and
     the same pair in both orders, in the commands whose DISALLOWs
     govax kept.
   - A mailbox closed by its writer with no reader: whether CLOSE
     waits, and what a reader that comes later reads.
   - REPLY/TERMINAL to the session's own terminal: `$STATUS`.
   - `@file /NOSUCH`, `@file X /OUTPUT=F`: a qualifier after a blank
     that isn't `/OUTPUT`, and `/OUTPUT` after a parameter.
   - A stray ENDSUBROUTINE in a procedure, and L12 again after a
     command that succeeded, to see which status the search leaves.
   - F$FILE_ATTRIBUTES of a file on a drive with no volume mounted.
   - `IF 1 DEFINED1 THEN ...`: what follows an expression that is a
     defined symbol and not THEN.
3. **`testdata/tty211`, terminal bytes** (subtask 18). From the
   survey's list and from subtasks 9 and 14:
   - [Phase 143] Ctrl/O's `Output on`.
   - [Phase 177] The bytes of INQUIRE's and READ/PROMPT's prompts, of
     DCL's continuation prompt, and of a `$QIO` write with no carriage
     control after a line read; the debugger's prompt written again for
     a recalled line.
   - [Phase 26] and subtask 14: the status of a terminal read that
     `$CANCEL` ends.
   - [Phase 151] SET PASSWORD: the time limit of its reads, the order
     of its checks, and the statuses that mu151 lost. This needs an
     account whose password may be changed, so the probe creates
     TESTER, logs in as TESTER at the console for these cases, and
     removes the account at its end.
   - [Phase 180] The login dialog's unconfirmed rules, at the console's
     dialog: a username of 33 characters, control keys at `Username:`,
     DEL at an empty line, Ctrl/Z after DEL, Ctrl/R at `Password:`.
   - [Survey 6] A REPLY whose text holds control characters, as an
     operator's terminal receives it. govax replaces them, a security
     choice (S6-1) that stays whatever VMS does; the case records the
     difference.
4. **`testdata/prt211`, printing** (subtask 18a). [Phase 161]'s P63:
   one job's trailer page on forms of 40, 60, 80, 100, and 132 columns,
   with a short and a long list of qualifiers, so that the rule that
   fills the Qualifiers lines can be read from several widths.

**Not asked.** The form feed's carriage return and a vertical tab's
line feeds ([Phase 178], [Phase 203]): two probes' records fit no rule,
and the screen is the same. The login dialog's break-in counts and its
timeouts ([Phase 180]): each needs minutes of waiting or a locked-out
console. What needs two users logged in at once stays in [Phase 151]'s
list for a VMS that allows it.

## The outline for DEVIATIONS.md (subtask 19, for the author's review)

This is the plan for the rewrite (Decision 11), written before it so
that the author can change it. The rewrite itself is the last step of
subtask 19, after the second sitting's answers are marked.

*(Carried out 2026-12-29, as written here but for two things. [Phase
32]'s RMS store macros moved to DEVIATIONS-RESOLVED.md, which leaves
135 entries and four in section 12. "Open items" has three parts, not
two: the candidate phases, the features that are missing, and the
known differences. The progress log has the check's figures.)*

**The rules of the rewrite:**

- An entry stays whole. Its heading, its phase tag, its bullets, and
  its marks keep their text, and its bullets keep their order. Only the
  entry's place in the file changes. The headings keep their anchors,
  so that links from other documents hold.
- The entries are grouped by subject, a `##` section for each. The
  phase is in each entry's heading, as it is now.
- Within a section, the entries are in three groups, in this order:
  the entries with a known difference, where VMS's answer is on record
  and govax differs without meaning to, so that a fix would close it;
  the entries whose open items are unconfirmed choices, which a probe
  would settle; the entries that are kept by choice. An entry that
  mixes the kinds goes by the first of them that it has. (A first
  draft of this rule split the groups by whether the one-login VAX
  could probe an item. The reading of 2026-12-29 showed that nearly
  every unconfirmed item can be probed there, so that rule separated
  nothing.)
- The entries that are govax's own design, which no probe would change,
  are a last section of their own (the Non-goals' second item).
- A new first section, "Open items", is the answer to "what could be
  worked next?". It leads with PLAN.md's candidate phases that came
  from this file, each with the entries that it would close (Go
  commands on an image's footing, the node in device names, process
  quotas charged, a debugger round, key definitions, security
  auditing). After them it lists the known differences that are small,
  one line each, by subject, with a link to the entry. It is the only
  new text beside the introduction.
- The introduction keeps the policy, explains the three groups, and
  holds the template for a new entry (the old "[Phase NN] Short title").
  The three paragraphs that introduce the old Phase 25, 26, and 27
  groups move to the heads of the sections that their entries go to.
- `[Phase 77]` and `[Phase 82]`, which are `##` headings now, become
  `###` entries like the others.
- A script does the moves from a table of headings (the table below),
  and checks the result: every line of the old file's entries is in the
  new file, once, and every entry is in exactly one section.

**The sections, and the entries in each** (136 entries; the number in
parentheses is the count):

1. **Open items** (new: the index).
2. **The processor** (4): [Phase 35]'s three (an octaword in R12 or
   above, DIVP's invalid digit, EDITPC's aborts), and [Phase 83]'s INSV
   address.
3. **Memory and paging** (4): [Phase 26]'s `$ADJSTK`, working-set
   limits, and virtual address space; [Phase 94]'s temporary page-file
   section.
4. **System services** (23): the other twenty [Phase 26] service
   entries (`$ALLOC`, `$ASCEFC`, `$GETJPI`, event-flag waits, `$SETIMR`,
   `$GETTIM`, `$ASCTIM`, hibernation, ASTs, exit handlers, `$GETSYI`,
   `$FAO`, `$GETMSG`, `$CMKRNL`, `$GETDVI`, mailboxes, process control,
   privileges, the rights database, disk `$QIO`); [Phase 94]'s
   privileges; [Phase 127]'s shared messages; [Phase 157]'s messages.
5. **Conditions, access modes, and image exit** (6): [Phase 26]'s
   condition dispatch; [Phase 94]'s inner-mode handler search; [Phase
   209]'s two; [Phase 210]'s DCL in supervisor mode; [Phase 82]'s VEC
   section.
6. **Terminals** (8): [Phase 26]'s terminal `$QIO` and its Ctrl/C and
   Ctrl/Y ASTs; [2026-10-06]'s control keys; [Phase 141]; [Phase 143];
   [Phase 177]; [Phase 178]; [Phase 203].
7. **Logical names** (2): [Phase 25]'s tables; [Phase 184]'s SHOW
   LOGICAL/FULL headers.
8. **Files and RMS** (8): [Phase 25]'s smaller simplifications; [Phase
   34]'s two; [Phase 47]; [Phase 71]; [Phase 93]; [Phase 113]'s file
   placement; [Phase 139].
9. **Volumes, devices, and their security** (6): [Phase 148]; [Phase
   164]; [Phase 191]; [Phase 192]; [Phase 193]; [Phase 194].
10. **DCL** (19): [Phase 50]'s eleven; [Phase 51]'s four; [Phase 142];
    [Phase 113]'s user-mode SYS$OUTPUT; [Phase 116]'s F$FAO; [Phase
    211]'s commands and qualifiers.
11. **Commands and utilities** (8): [Phase 116]'s two for DIFFERENCES;
    [Phase 117]'s two; [Phase 137]; [Phase 155]; [Phase 159]; [Phase
    111]'s LBR$OUTPUT_HELP.
12. **MACRO, the linker, and the librarian** (5): [Phase 27]; [Phase
    28]; [Phase 32]'s two; [Phase 111]'s MACRO byte.
13. **The debugger** (4): [Phase 42]'s two; [Phase 73]; [Phase 149].
14. **Run-time libraries and compilers** (6): [Phase 77]; [Phase 113]'s
    STR$ routines; [Phase 158]; [Phase 175]; [Phase 83]'s gone
    statement; [Phase 110].
15. **Processes, users, and operators** (14): [Phases 43–48]; [Phase
    49]; [Phase 95]; [Phase 144]; [Phase 150]; [Phase 151]; [Phase 153];
    [Phase 174]; [Phase 184]'s three (login failures, the intrusion
    database, SHUTDOWN NODE); [Phase 185]; [Phase 26]'s operator and
    broadcast; [Survey 6].
16. **Queues, batch jobs, and printing** (2): [Phase 98]; [Phase 161].
17. **EDT** (7): [Phase 166] to [Phase 172].
18. **The design of govax** (10): [Phase 96]'s RAM disks; [Phase
    140]'s CPU time, measured and not sampled; [Phase 145]'s system loop
    and shutdown; [Phase 146]'s commands in Go; [Phase 147]'s SSH
    logins; [Phase 179] to [Phase 183], the web terminal.

**What the reading of 2026-12-29 found for the rewrite to correct**,
each to be checked against the code and marked on a test's evidence, as
subtask 1 did:

- [Phase 157]'s Status still names PRINT as open, which Phase 161
  resolved.
- [Phase 32]'s RMS store macros has every item fixed, and may move
  whole to DEVIATIONS-RESOLVED.md.
- Four [Phase 26] bullets look stale: working-set limits ("govax has no
  paging or working set"), `$GETMSG`'s six facilities and no SET
  MESSAGE, `$FAO`'s `!%I` with no rights database, and an image that
  ends by an unhandled exception calling no exit handlers.
- [Phase 25]'s "govax has no `SYS$EXIT`", which the survey had noted.

**What the author may want to change:** the sections and their order;
whether an entry that mixes open items with kept ones should be split
between two groups (the plan keeps it whole and places it by its most
open item); whether the "Open items" index is wanted, since it is text
that has to be kept up when an item closes.

## Tests

Each fix has a test in the package that it changes, and each probe an
oracle that lists its known differences with their reasons and fails
when a listed difference comes to match. The full suite runs before the
close-out; a test that fails there and passes alone goes in
FLAKY-TESTS.md.

## Documents updated

- `docs/DEVIATIONS.md` and `planning/DEVIATIONS-RESOLVED.md`, in every
  subtask, and DEVIATIONS.md rewritten in sections by subject (subtask
  19).
- `docs/USERS-GUIDE.md`: OPEN and READ of a mailbox, `/OUTPUT` to a
  printer, COPY from SYS$INPUT and `/ALLOCATION`, the working set that
  a login gets, MOUNT's refusal of a second volume with a mounted
  label, DISALLOW's message, the lexical functions, DUMP's pages, SET
  PASSWORD's checks, and the separation pages of a print job.
- The help library (`internal/bootdata/files/help`): eleven topics,
  the same commands.
- `docs/VAX-VMS-INTERNALS.md`: an exception's new PSL, and a login's
  working set.
- `docs/MACRO32-MANUAL.md`: the encodings that `testdata/mar211`
  settled.
- `docs/SCRIPTING.md`: a probe's PRINTER line, a host file for the
  pages that a line printer is sent, and what else the probes needed
  of `govax probe`.
- `docs/SECURITY.md`: the password checks beside VMS's, and DCL's
  answers to a change mode trap that it didn't ask for.
- `planning/PLAN.md`: the index, the summary, and six candidate
  phases.
- `CLAUDE.md`: the phase, the candidates, and the kept volumes of the
  Phase 163 probe.
- Each probe's `README.md`, with the run at the VAX and its answers.

## Progress log

- **2026-12-28.** The phase planned. DEVIATIONS.md read whole (4,864
  lines, 140 entries) and the stale candidates checked against the code;
  this doc written, with the four candidate phases added to PLAN.md.
  The author answered the five questions the same day; the subtasks
  were renumbered for the answers (the DCL probe before DISALLOW, the
  restructuring of DEVIATIONS.md a subtask of its own).

- **2026-12-28, subtask 1: the cleanup.** Each stale bullet was checked
  against the code and given a mark that names the phase and, where one
  holds it, the test. What was done:
  - **Moved whole**: [Phase 22] `FAB$C_UDF`, to DEVIATIONS-RESOLVED.md.
    A new test, rms's `TestSysCreate_undefinedRFM`, holds both halves
    (a sequential file is created; a relative file is `RMS$_RFM`).
  - **Code**: `$GETJPI` answers `JPI$_UAF_FLAGS`, `LOGIN_FAILURES`, and
    `LOGIN_FLAGS` by code. `getjpi.go` said that VMS 7.3's `$JPIDEF` had
    no codes for them; vmsdef's tables have all three (^X20D, ^X215,
    ^X216). `jpiNamedItems` is gone, and `TestJPIItemsRegistry` holds
    the three.
  - **Marked in place**, 30 bullets in these entries: [Phase 25] job
    tables; [Phase 26] `$GETJPI`, event-flag waits, hibernation, the
    terminal `$QIO`'s drivers, `$GETSYI`, `$GETDVI`, mailboxes, process
    control, the operator, the rights database, the disk `$QIO`, and the
    catch-all's traceback; [Phase 34] DIRECTORY/OWNER; [Phase 47] record
    deadlocks; [Phases 43–48] MCR, LOGOUT's counts, and `$STATUS`;
    [Phase 49] the timed read; [Phase 51] ATTACH; [Phase 95] the account
    items; [Phase 155] SHOW PROCESS/SUBPROCESSES; the control keys'
    status line.
  - **Left unmarked**, because no test or code settled them in this
    round: [Phase 25]'s user-mode names at an image's `$EXIT` or fatal
    end (where they are run down wasn't found by reading); the table
    that MOUNT's `DISK$label` goes in; `JPI$_EFWM`; `$GETDVI`'s host,
    shadow-set, `NEXTDEVNAM`, and `TRACKS` items; the disk ACP's wildcard
    lookups; the layout of DIRECTORY/OWNER's columns. Each mark says so.
  - **Not as the survey had it**: the disk `$QIO`'s later functions were
    Phase 26's own subtasks 43 to 45, not a later phase's; the entry was
    never updated. ATTACH is Phase 57's.
  - **The figures**: 4,918 lines and 139 entries. The file is longer,
    since Decision 3 keeps every bullet and adds its mark. The lines
    come out at subtask 19, when the resolved bullets are gathered.

- **2026-12-28, subtask 2.** The lexical functions read against the DCL
  Dictionary (7.3-1), section by section, beside the two entries.
  - **Confirmed by the Dictionary**, each bullet marked where it is
    written: F$EDIT (quoted text never edited, UPCASE over LOWERCASE);
    F$ENVIRONMENT's CONTROL, NOCONTROL, and ON_SEVERITY's NONE; F$VERIFY
    with one argument; F$GETJPI's types; F$PARSE's null string; F$CVTIME's
    defaults and the day with no leading blank; F$IDENTIFIER's 0 and "".
  - **Already settled by round 5** of testdata/dcl50 and never marked in
    the older entry: full keyword spellings, F$TYPE of a non-name,
    F$EXTRACT's and F$ELEMENT's ranges, F$LOCATE of "", F$TYPE's
    integers, F$SEARCH without wildcards. The Dictionary agrees with each
    answer, and the marks cite both.
  - **Fixed**: the Dictionary lists F$ENVIRONMENT's DISIMAGE and
    RESTRICTED, which govax didn't have. Both are added, and CAPTIVE,
    which always said FALSE, answers with them from the flags of the
    account that the process logged in to (`accountFlag`,
    `uaf.FlagCAPTIVE`, `FlagRESTRICTED`, `FlagDISIMAGE`;
    `TestLexicalEnvironmentAccountFlags`). govax still doesn't hold an
    account to the three flags. HELP's F$ENVIRONMENT table has the two
    items, and OUTPUT_RATE, which it had left out.
  - **Where the Dictionary and VMS 7.3 differ**, VMS's output wins
    (Decision 4). The Dictionary has F$CVTIME's OFYEAR fields, which the
    VAX refused in round 5, and writes a delta with a hyphen after the
    days where the VAX wrote a blank. So the 7.3-1 Dictionary describes a
    later DCL in places, and F$MESSAGE's second argument, which it
    documents and govax lacks, isn't added on its word.
  - **For the DCL probe** (subtask 12): F$MESSAGE's second argument;
    F$ENVIRONMENT's DISIMAGE and RESTRICTED on the VAX, and CONTROL and
    NOCONTROL for a new process; the message for a keyword that a
    function doesn't have, and for F$CVSI's and F$CVUI's field out of
    range; F$PID's context symbol after the last PID; F$PARSE with a
    field name, and with SYNTAX_ONLY, on a specification in error; and
    the choices of [Phase 51]'s entry (F$CONTEXT's messages, F$DEVICE's
    names and order, F$FILE_ATTRIBUTES' values for a file never written,
    F$IDENTIFIER of a UIC). F$FAO given the wrong kind of value stays a
    difference: the VAX wrote garbage, which govax doesn't copy.

- **2026-12-28, subtask 3.** The new PSL of an exception. The May 1982
  text's page is damaged in the OCR, so the 1987 manual was read
  (`EY-3459E-DP`, "Initiate Exception or Interrupt", pages 248 to 250).
  Its operation gives each kind of event a new PSL in which CM, TP, FPD,
  DV, FU, IV, T, N, Z, V, and C are 0. An exception's and a CHMx's
  previous mode is the old current mode, and an interrupt's two mode
  fields are both 0.
  - **Code**: `cpu.HandleFault` clears those fields for every event that
    it delivers through a vector (`exceptionCleared`, which replaces
    `changeModeCleared`, the mask that only a declared change mode
    handler had). An interrupt's new PSL has kernel mode as its previous
    mode; it had the interrupted mode.
  - **Tests**: cpu's `TestHandleFaultNewPSL` tries each field alone and
    all together for an exception, a CHMK, and an interrupt, and checks
    that the saved PSL keeps them. `TestEmulDivByZeroTraps` read the
    instruction's V from the handler's PSL; it reads the saved PSL now.
  - **Nothing objected** (Decision 8): cpu, machine, corevms, dclshell,
    debugger, console, multitest, sshline, and webline all pass, the
    condition and mode oracles among them. The microkernel's handlers
    depended on none of the flags.
  - **Documents**: VAX-VMS-INTERNALS.md's account of `HandleFault`;
    DEVIATIONS.md's [Phase 210] bullet marked.

- **2026-12-28, subtask 4.** DCL's OPEN of a mailbox.
  - **Code**: `corevms/mailboxfile.go` (`OpenMailboxFile`,
    `MailboxFile`) opens the mailbox through the record device that a
    program's RMS uses, so the protection check, the channel, and the
    rules of a read and a write are the same ones. The record device
    answers ErrWait for a service to be run again; DCL's READ and WRITE
    are Go that can't be run again, so `MailboxFile` reports waiting and
    gives the tests to wait on (`Readable`, `PutReady`). dclshell's
    `mailboxStream` waits with `syncInterrupted`, SYNCHRONIZE's wait,
    which serves process 1 and a session's DCL alike and ends at a
    Ctrl/Y.
  - **The rules** are RMS's, which Phase 46's probe set for a program:
    a READ of an empty mailbox waits, an end-of-file message is
    RMS$_EOF, and a WRITE finishes when its message has been read. No
    manual says otherwise for DCL, whose READ and WRITE are `$GET` and
    `$PUT`.
  - **Tests**: multitest's `TestDCLMailbox211` (ALICE's WRITE waits
    with no reader; BOB's procedure reads to the end-of-file message;
    CAROL, outside the group, gets RMS$_PRV) and console's
    `TestDCLOpenMailbox` (process 1 of a single-user govax).
  - **Chosen without VMS**: a Ctrl/Y during a waiting READ leaves it at
    its end of file, and during a waiting WRITE gives up the wait.
    CLOSE sends no end-of-file message.
  - **Documents**: USERS-GUIDE.md's "File I/O", HELP OPEN,
    DEVIATIONS.md's [Phase 151] bullet marked.

- **2026-12-28, subtask 5.** Printers.
  - **A utility's `/OUTPUT` to a printer: done.** The entry named
    DIRECTORY; the gap was every Go utility's, since each makes its
    listing file through rms and rms found no volume on LPA0:. A
    printer is now a place that an output file can be in, beside the
    host, a volume, and a tape (`rms/printerloc.go`). `LocateOutput`
    and dclcmd's `outputLocation` give a printer's location for a name
    that leads to a printer the process may write to (`PrinterFor`,
    which COPY already asked), and `CreateRecordFile`, its two kin, and
    `CreateVFCFile` print such a location's records through corevms's
    `PrintRecords`, a direct write. DIFFERENCES wrote its listing by
    rewriting a file that it had made empty, so it carries the place
    too. Tried and printing: DIRECTORY, SHOW USERS, SHOW TERMINAL,
    DUMP, SEARCH, DIFFERENCES, HELP, ANALYZE/RMS_FILE. A file of blocks
    (an object, an image) on a printer still finds no volume and is
    RMS$_DNR. Test: dclcmd's `TestPrintUtilityOutput`.
  - **P63's Qualifiers line: not done.** The oracle's skip was lifted
    to see the bytes. VMS's three lines on the 60-column form are:

    ```text
    QUALIFIERS: /FEED /FLAG /FORM=PRT161_F /LENGTH=20  /LIBRARY=
                SYS$LIBRARY:SYSDEVCTL.TLB /MARGIN=(TOP=1,BOTTOM=
                2,LEFT=3,RIGHT=4) /TRAILER /WIDTH=60 /WRAP
    ```

    Each of the first two is exactly 60 columns. Rules tried against
    this case and the 132-column cases that the oracle already passes:
    a fill of whole columns (needs two blanks before `/LIBRARY=`, and
    VMS wrote one on the wide form, where it also moved `/WIDTH=132`
    whole though 131 columns fit in 132); a wrap at the word with a
    split after `=` (gives 59 columns, one blank); the same with the
    line padded to the width (pads the wide form's line too, which VMS
    didn't). None gives both. The survey's "VMS's bytes are on record"
    was true and not enough: the bytes are one case. A rule written to
    fit it would be a guess that the oracle then called confirmed, so
    the skip stays and the question goes to a probe: trailer pages on
    forms of 40, 50, 60, 70, 80, and 100 columns, with and without
    margins. That needs the printer set up on the simh VAX as
    testdata/prt161's README has it, so it is with the held probes.
  - **Documents**: USERS-GUIDE.md's "Other ways to print";
    DEVIATIONS.md's [Phase 161] bullets marked.

- **2026-12-28, subtask 6.** `COPY SYS$INPUT file`. Reproduced first:
  `%DCL-E-AMBIGUOUS, ambiguous file specification "SYS$INPUT"`, and the
  data lines then SKPDAT. COPY resolved the name as a file's; TYPE and
  CREATE ask DCL whether a name is the process's input
  (`Context.InputStream`) and read its lines. COPY now asks the same,
  finds its output first, and makes the file of the lines
  (`rms.Session.CopyFromInput`, beside `CopyFromNull`). The output may
  be a volume file, a host file, or, since subtask 5, a printer.
  - **APPEND had the fault too**, found by trying it: `APPEND SYS$INPUT
    file` appended every file of the default directory, since the name
    translated to a directory with no file name. It reads the input now,
    and `/NEW_VERSION` makes the file as COPY would
    (`appendCreateFromInput`).
  - **Test**: dclcmd's `TestCopySysInput`: the name with and without
    its colon, a logical name that leads to it, APPEND, APPEND
    /NEW_VERSION, and /LOG.
  - **Chosen without VMS**: /LOG names the input `SYS$INPUT:`.
  - **Documents**: USERS-GUIDE.md's COPY, HELP COPY and HELP APPEND,
    DEVIATIONS.md's [Phase 174] bullet marked.

- **2026-12-28, subtask 7.** A login's working set. `Sysgen.LoginQuotas`
  raises an account's WSDEFAULT, WSQUOTA, and WSEXTENT to the minimums
  that `quotaRules` holds for `$CREPRC` (512, 1024, 16400: the simh
  VAX's PQL_M values).
  - **A configured PQL_D key is not raised.** `vax.sysgen.pql_dwsdefault`
    and its two fellows replace the account's value at a login, as
    before, and about fifteen paging tests use them to give process 1 a
    working set of 100 or 200 pages. govax has no PQL_M keys, so the
    minimums are fixed; raising a configured value to them would leave
    no way to ask for a small working set. govax's choice.
  - **What changed**: an account that AUTHORIZE's ADD makes (256, 512,
    1024) logs in with 512, 1024, and 16400. SYSTEM's values were at the
    minimums already.
  - **Tests**: corevms's `TestLoginQuotasMinimums`. The run174 oracle's
    T01 pieces (TESTER's batch job and the processes that it made) now
    show VMS's working-set lines; the pieces stay in the oracle's list
    for their other differences (the priority boost, BYTLM, TQLM), and
    their reasons no longer name the working set. The console,
    multitest, sshline, webline, dclcmd, and cmd suites pass.
  - **Documents**: USERS-GUIDE.md's SYSGEN keys, HELP CONFIGURATION
    KEYS, DEVIATIONS.md's [Phase 174] bullet marked.

- **2026-12-28, subtask 8.** A second volume with a mounted label.
  - **VMS's rule and message**, from the manuals: the 7.3-1 DCL
    Dictionary's MOUNT ("OpenVMS requires disk volume labels to be
    unique in the first 12 characters within a given domain. For
    example, disks mounted by different members of the same group using
    the /GROUP qualifier must be unique. However, disks mounted in
    different domains, such as one mounted using the /GROUP qualifier
    and one mounted privately, can use the same volume label") and its
    SET VOLUME/LABEL note, which quotes `%MOUNT-F-VOLALRMNT, another
    volume of same label already mounted`. The message's value is in
    MOUNT's message file as the probe `testdata/mnt193b` listed it,
    `%X007280B0`; with severity F, `%X007280B4`.
  - **The domains** (`rms.MountTable.SameLabel`): the system volumes;
    the group volumes of one UIC group; the shared volumes, whichever
    jobs mounted them. A private volume is in no domain. The first two
    are the Dictionary's. The last two are choices, unconfirmed: the
    Dictionary names no domain for `/SHARE`, and says of a private
    volume only that it may have a group volume's label.
  - **Where it is asked** (dclcmd's `labelTaken`): for a pack in a
    drive, before the mount, once the home block's label is known and
    INCVOLLABEL and the `/OVERRIDE` checks have passed; for a RAM disk's
    first mount, before the volume is made. A volume whose label can
    only be read once it is mounted is dismounted again. `$MOUNT`
    returns the same status, through the one engine.
  - **In a single-user session**, plain MOUNT makes a system volume, so
    a copy of a mounted container is now refused there. `/NOSHARE` and
    `/OVERRIDE=IDENTIFICATION` mount it privately, each volume with a
    `DISK$label` of its own (the job's table and the system's).
  - **Tests**: dclcmd's `TestMountSameLabel` (two packs labeled TWIN in
    DUA2 and DUA3) and multitest's `TestMountSameLabel211` (seven RAM
    disks, four users, each domain).
  - **Documents**: USERS-GUIDE.md's "Labels" paragraph, HELP MOUNT's
    volume-label, DEVIATIONS.md's [Phase 148] bullet marked.
  - **For the DCL probe**: two scratch drives (DUA2: and DUA3:)
    initialized with one label, mounted `/SYSTEM` and `/SYSTEM`,
    `/GROUP` and `/GROUP`, `/SHARE` and `/SHARE` (by one job; a second
    job needs a batch job), private and private, and `/SYSTEM` and
    private, each pair's messages and `$STATUS`.

- **2026-12-28, subtask 9.** NULs before a prompt. The two records were
  read again, byte by byte, before anything was changed, and each says
  more than the entry did.
  - **DCL's prompt written again** (`testdata/tt143`). VMS wrote
    `\r ESC[K \0\0\0$ ` for a line recalled by Up, Down, or Ctrl/B (the
    C cases; `testdata/mu151`'s T05), and `\r\n \0\0\0$ ESC[K` for
    Ctrl/X with line editing off (B04), where Ctrl/U wrote `\r\n
    \r\0$ ESC[K` (B01). govax wrote one NUL in the first, and the same
    bytes for Ctrl/X as for Ctrl/U. `ttline`'s `redrawnPrompt` now gives
    DCL's prompt its three NULs in those two places. Why three is not
    known; no other prompt was seen written again so.
  - **The debugger's prompt** (`testdata/mu151`'s D cases). VMS wrote
    eight NULs before `DBG> ` every time. Before them it wrote a
    carriage return after a command's output (D03) and after a Ctrl/C
    that stopped GO (D02), and CR LF only before a session's first
    prompt (D01), after the modes that its debugger sets (`ESC ) 0`,
    `ESC =`). The entry's "CR LF and eight" was that first prompt.
    - A first reading took D02's bytes for LF CR and the fill: the line
      feed is the image's last record's, which reached the terminal
      after the key was sent. A lead for it was written and taken out
      again.
    - `corevms.TerminalReadOptions` has `Debugger` and `Lead`;
      `promptText` writes the fill, after the lead or by a line read's
      rules. dclshell's session debugger and the console's loop ask for
      it (`PromptDebugger`, `PromptDebuggerFirst`). govax writes the
      blank row that VMS's first prompt left, and not the modes: its
      debugger has no keypad.
  - **Found beside it**: after Ctrl/Z at SET PASSWORD's prompt VMS wrote
    nothing, and DCL's prompt came as on any open row, `\r\n\0$ `
    (mu151's P05 and P06). govax ended the row itself and then wrote
    `\r\0$ `, one carriage return more. `readSecret` now ends the row
    only for a line that was read.
  - **The oracles.** corevms's tt143 oracle no longer drops NULs, nor
    the carriage return after `CR ESC[K`: its DCL reads are made as
    DCL's are (`Command`), and every case passes. multitest's mu151
    oracle keeps its masks (they are every oracle's, and take out each
    NUL and carriage return) and has a second comparison,
    `mu151CompareFill`: for each piece, each prompt of DCL's and the
    debugger's with the NULs and the carriage control before it. The
    mask that hid VMS's blank row before the first `DBG> ` is gone.
  - **Tests**: ttline's `TestRedrawnPrompt`, corevms's
    `TestDriven_promptText` (three cases added), multitest's
    `TestDebuggerAsVMS151` (the prompts' bytes).
  - **The full run** found three expectations of the old bytes:
    multitest's `TestDebugRecall` and `TestDebugAfterControlY` (the
    blank row before a session's first `DBG> `) and cmd/govax's
    `TestScriptExamples` (`testdata/script165/session.capture`, a
    recalled prompt's three NULs). Each was changed to the new bytes.
  - **Documents**: VAX-VMS-INTERNALS.md's paragraph on a prompt's
    bytes; DEVIATIONS.md's [Phase 177] bullets marked.
  - **Unconfirmed**: how VMS's debugger writes its prompt again for a
    recalled line or for Ctrl/U (govax writes it with its eight NULs).
    A question for the terminal bytes probe (subtask 18).
- **2026-12-28, subtask 10.** The MACRO fixtures probe, `testdata/mar211`
  (its README has each fixture's question and the entry that asks it).
  - **Ten fixtures**, `ma211a.mar` to `ma211j.mar`: a displacement of
    each size with an external symbol; constants inside an expression
    the linker finishes; negative constants in one; the location counter
    set backward; an unnamed `.PSECT` first; an ABS psect first; local
    labels never defined; a semicolon inside angle brackets; `.PRINT`,
    `.WARN`, and `.ERROR`; a field stored twice. None calls a system
    macro (Decision 7); H's one macro is its own.
  - **The procedure**, `mar211.com`: `@MAR211 letter` assembles one
    fixture with a listing, shows MACRO's status, writes the object's
    ANALYZE/OBJECT report, and shows that status. The probe brings back
    every `.OBJ`, `.LIS`, and `.ANL`.
  - **A dry run at govax** (through a test in multitest, kept out of the
    commits until the three probes are written): every case passed and
    the thirty files came back. The README records govax's answers.
  - **Found in the dry run**: govax already takes the semicolon of
    `<E;F>` as part of the argument, where DEVIATIONS.md's [Phase 28]
    bullet says that it ends the statement. The bullet is stale on
    govax's side; it is left until VMS's listing says which is right
    (subtask 13).
- **2026-12-28, subtask 11.** The services probe, `testdata/svc211`
  (its README has each case's question, the entry that asks it, and
  what the run changes on the VAX).
  - **SV211**, one MACRO program run as a foreign command, `SV case
    [argument]`, with a table of twenty-seven cases: times (T1 to T3),
    a mailbox's held request (M1 to M5), a temporary global section
    (G1, GC, GK, GM), a FAB that asks for no access (F1 to F4),
    LIB$GET_INPUT (LI), an exit status (XS), a CHMS (CS), `$CANEXH`
    (E0 to E4), and `$FORCEX` (FO, FW, HI). It calls the services at
    their entry points, and is assembled with no listing.
  - **The script** runs fifty-nine cases. Some need more than one
    image: a section left by one image for the next, or by a
    subprocess that is gone (G2 to G4); a subprocess forced to exit
    while it runs an image, and while it waits in DCL with none (FX1
    and FX2, `sv211w.com`). Twenty-two exit statuses look for DCL's
    rule after `-1`. The nine CHMS cases are last, each in a subprocess,
    so that a command interpreter that doesn't go on is not the
    session's.
  - **A dry run at govax**: every case passed. The README records
    govax's answers. Two differ from what DEVIATIONS.md says of govax:
    `$ASCTIM` of a time past 9999 returns SS$_NORMAL with `****` for
    the year, where [Phase 26] says SS$_IVTIME; and LIB$GET_INPUT reads
    a file that SYS$INPUT names, where [2026-10-06] says the terminal.
    Both bullets wait for VMS's answer (subtask 14).
- **2026-12-28, subtask 12.** The DCL probe, `testdata/dcl211` (its
  README has each case's question, where it comes from, and what the
  run changes on the VAX).
  - **Seventy-two cases**, most of them a command procedure that shows
    its own commands, each followed by `SHOW SYMBOL $STATUS`:
    expressions with two faults (E01); lexical functions (X01 to X05:
    subtask 2's list and [Phase 51]'s choices); a procedure's data
    lines and parameters (P01, P02); labels, IF blocks, GOSUB, and
    CALL, a rule to a file (L01 to L12), and the same commands at the
    terminal (L20, L21); COPY and APPEND of SYS$INPUT (I01 to I03);
    statuses that Phase 151's probe showed wrongly (S01 to S04, D01 to
    D04); a mailbox closed by its writer (M01); two volumes with one
    label in twelve pairs (V00 to V12); seventeen refused combinations
    of qualifiers (C01 to C17); Ctrl/Y in a procedure (Y01 to Y05).
  - **D211**, a small MACRO program, for what DCL can't do itself: an
    image that never ends, and a permanent mailbox made and deleted.
  - **The two disks** are the run's own (`DISK` lines), put in DUA2:
    and DUA3: by the connection, so no volume of the author's is
    written.
  - **Left out**: SET PASSWORD's lost statuses, which need an account
    whose password may be played with; they go to the terminal bytes
    probe (subtask 18).
  - **A dry run at govax**: all seventy-two passed, once D211's own
    fault was fixed (a `BRB` out of range, which the first dry run
    found). The README records govax's answers. What the dry run showed
    of govax beyond the cases' questions, for subtask 15:
    - `COPY TT: file` is refused (`%COPY-E-OPENOUT`, RMS$_DNR).
    - SHOW DEVICE shows only the first of two names.
    - In a session, a procedure's unread data lines are run as
      commands (IVVERB), where the console's DCL says SKPDAT.
    - RETURN with no status leaves `%X10000001`, where DEVIATIONS.md
      says that `$STATUS` is kept.
    - DIRECTORY's `/BRIEF/FULL` isn't refused.
    - F$FILE_ATTRIBUTES of a device that isn't there shows `%RMS-F-DEV`
      and leaves `%X0000002C`.
- **2026-12-28, the runs.** The author ran `mar211` and `svc211` at the
  simh VAX while the DCL probe was being written: no failures in
  either. Their files are in each probe's `vax/`.
- **2026-12-28, subtask 13: the MACRO fixtures' answers.** VMS 7.1's
  MACRO assembled the ten fixtures. Six of govax's by-analogy choices
  were right as they stood (A, B, C, D, H, J: the objects matched
  record for record before any change). Four differed, and are fixed:
  - **E, an unnamed `.PSECT` first.** Real MACRO defines `. BLANK .`
    and sets the location in it twice; it never sets the location in
    `.  ABS  .`, as it does before a named `.PSECT`. Its listing shows
    that directive with the location alone. `object.go`'s `blankStart`
    and `listpage.go`'s `showsPsectLocation`.
  - **F, an absolute psect.** A module whose last `.PSECT` names an
    absolute psect has no closing traceback record
    (`endsInAbsolutePsect`). The rule is drawn from one fixture: F ends
    in its absolute psect, and the older `psects.obj`, which has one
    and ends in a relocatable psect, has the record.
  - **G, a local label never defined.** Real MACRO reports it on each
    line that uses it, once for each use, where govax reported it once
    on the statement that ended the block. `symbol.go`'s `loseLocals`
    puts each error on its line through the fixup's own record of
    where it was queued. The object leaves the field to the linker
    under a six-byte name that isn't text (`lostLocalName`: the block's
    number, counted from 1, and the label's), and the listing shows the
    field as if the label's value were its number. govax writes all of
    it the same way. Three older tests held the old line and were
    changed (`localblock_test.go`).
  - **I, `.WARN` and `.ERROR`.** The texts were VMS's already. One
    blank was missing: the one after the expression's value when no
    comment follows (`message.go`).
  - **The summary at the terminal.** VMS's MACRO ended what it showed
    with the summary and the command line although there was a
    listing, which govax did only without one. Phase 113's log, written
    through `@ERR113/OUTPUT=file`, has no summary after `MACRO/LIST`.
    Both hold with one rule: the summary goes to the terminal, and to a
    file that takes the output only when no listing holds it. A command
    now learns whether SYS$OUTPUT is the terminal
    (`corevms.Environment.OutputIsTerminal`,
    `dclcmd.CommandIO.OutputIsTerminal`). Whether VMS's rule is
    SYS$ERROR's isn't confirmed: nothing in govax's commands tells
    SYS$ERROR from SYS$OUTPUT.
  - **The oracles**: `internal/asm`'s `TestMar211Objects` (ten objects,
    record for record, G's and I's among them) and `TestMar211Listings`
    (ten listings, line for line), and multitest's `TestMar211Oracle`
    (the probe run at govax, each fixture's terminal output held to
    VMS's capture). `objectLike` no longer fails an object for what
    `obj.Check` also finds in VMS's own (G's names that no symbol record
    holds).
  - **DEVIATIONS.md**: [Phase 27] "Object encoding choices no fixture
    confirms" is resolved and moved to DEVIATIONS-RESOLVED.md; the
    local label bullet of [Phase 27]'s MACRO entry and three bullets of
    [Phase 28]'s (the `;`, `.ERROR`/`.WARN`, the field stored twice) are
    marked. MACRO32-MANUAL.md says where an undefined local label is
    reported and when the summary is shown.
- **2026-12-28, subtask 14: the services probe's answers.** VMS 7.1
  agreed with govax in thirty-one of the fifty-nine cases as they stood
  (the hundredths cut, the years past 9999, the global section gone with
  its last mapping, the exit handlers, both `$FORCEX` cases). Seven
  things differed, and are fixed:
  - **`$BINTIM` of a time alone.** `12:00` is SS$_IVTIME: a delta time
    needs its day count, which the manual says and govax's parser
    didn't ask (`parseVMSTime`). A test's `"05"`, read as five hours,
    was the manual's `0 5` with its blank lost; a day count alone is
    now that many days (unconfirmed).
  - **A canceled mailbox request** ends with SS$_ABORT, by `$CANCEL`
    and by `$DASSGN` (`cancelIO`). Other devices' requests keep
    SS$_CANCEL: no probe has asked about a terminal's.
  - **`$CREATE` implies PUT** whatever the FAB asks for (`SysCreate`,
    `armForFAC`): a FAB with FAC GET alone creates the file and puts
    records.
  - **LIB$GET_INPUT at the end of its input** makes the string empty
    and the length 0 (`getLine`; LIB$GET_COMMAND with it, unconfirmed).
  - **`$STATUS` after an exit status with bit 31 set** is `%X00038000`
    with the status, negated and multiplied by four, set in it
    (dclshell's `imageStatus`, both where process 1's image and a
    session's image end). The nine values of the probe with that bit
    fit, and so does Phase 175's E11, which comes off
    `TestExit175Oracle`'s differences.
  - **A CHMS by its code.** VMS answered 2, 3, and 4 with SS$_ACCVIO,
    and after 1 the program did not go on. Both of govax's handlers now
    read the trap's code from the supervisor stack and compare it with
    constants: a session's shim (`unrequested`) and process 1's, which
    is VAX code (`consoleChangeMode`). For 1 the image exits with
    SS$_NORMAL, the trap's frame changed as EXIT at a pause changes it.
    That VMS's image exited is not confirmed. The handlers' rule was
    "reads nothing that the image supplied"; it is now "nothing but
    the code, compared with constants", and SECURITY.md's S8-7,
    VAX-VMS-INTERNALS.md, and CLAUDE.md say so.
  - **Left different**: `%X08000004`'s message (VMS's `$GETMSG` says
    NORMAL, govax NOMSG; one value, no rule), listed in the oracle
    *(Resolved in Phase 214.)*; and
    the FAB's STV after an open, VMS's channel and govax's 0, which the
    oracle doesn't compare (govax's RMS assigns no channel).
  - **The global section.** The four G cases agree with govax, which
    contradicts what `testdata/priv94`'s cases 106 and 108 saw of the
    same section. The difference between the probes is that priv94
    never touched the pages and called `$DGBLSC` straight after
    `$DELTVA`. Nothing is changed; the entry stays open for those two.
  - **The oracle**: multitest's `TestSvc211Oracle`, the probe run at
    govax and held to VMS's capture, with T3's clock fields checked by
    a table that VMS's capture is held to first. console's
    `TestConsoleCHMSCodes211` and dclshell's `TestImageStatus` hold the
    two rules alone.
  - **DEVIATIONS.md**: the 2026-10-06 entry (a FAB asking for no
    access, LIB$GET_INPUT) is resolved and moved; bullets of [Phase 26]
    (times, mailboxes), [Phase 94], [Phase 175], and [Phase 210] are
    marked.
- **2026-12-28, the DCL probe's run.** The author ran `dcl211`:
  seventy of seventy-two cases passed and two recovered, both of them
  answers. C12, `LIBRARY/MACRO/OBJECT`, isn't refused: VMS prompted
  `_File:`. D02, EXIT at the Ctrl/Y level of an image under the
  debugger, went back to the debugger, which reported
  `%DEBUG-I-EXITSTATUS, is '%SYSTEM-W-CLIFRCEXT, CLI forced exit'` and
  prompted again.
- **2026-12-28, subtask 15: the DCL probe's answers.** VMS 7.1 agreed
  with govax's dry run in about half of the groups. `testdata/dcl211`'s
  README has every answer ("What VMS answered"); what changed in govax:
  - **Expressions** (E01). DCL reads the operand that follows before it
    finds that an operator is missing, so an undefined symbol there is
    UNDSYM and anything else EXPSYN (`dclexpr.go`'s `noOperator`). The
    same holds in a lexical function's argument and after IF's
    expression: `IF 1 WRITE ...` is UNDSYM with `\WRITE\`. Both lines on
    record, mu151's T04 and prt161's J74, now match.
  - **Lexical functions** (X01 to X05). F$MESSAGE takes its list of
    components (`messageParts`). A context symbol is a PROCESS_CONTEXT,
    the integer 0 after F$PID's last process, and deleted by CANCEL; a
    value that isn't an integer is CLI$_NUMBER. F$DEVICE compares its
    name with the whole name that it returns, and a type with no class
    is ARGREQ. F$FILE_ATTRIBUTES shows a failure as its condition with
    the specification as the segment, NOSUCHFILE and IVDEVNAM where
    govax showed RMS's.
  - **Procedures** (P01, P02, L01 to L21). A record whose `$` follows
    blanks runs as a command when DCL reads it as one. `/OUTPUT` counts
    after blanks. An ELSE with no block ends the procedure. RETURN with
    no status leaves the status of the command before it, marked as
    shown, for which each command's own status is kept
    (`Interpreter.ownStatus`). A subroutine with no ENDSUBROUTINE runs
    to the end of the file when called, and is USGOTO when reached line
    by line. At the terminal a block IF is INVIFNEST, line for line,
    and NOLBLS's segment has the label's colon.
  - **DISALLOW** (C01 to C17). Every DISALLOW of CONSOLE.DCL and
    DEBUG.DCL answers `%DCL-W-CONFLICT` with one element, as typed, as
    its segment: the first element of the expression that the command
    gave (`dcl/disallow.go`). `%DCL-E-BADQUALIFIERCOMBO` and the
    `/conflict` switch are gone. Eleven DISALLOWs that VMS's commands
    don't have came out of CONSOLE.DCL: the tables and the access modes
    of DEFINE, ASSIGN, and DEASSIGN, where the last one typed now
    counts (`dcl.Result.Last`); SHOW SYMBOL's /LOCAL with /GLOBAL;
    BACKUP's /FULL with /BRIEF; LIBRARY's /MACRO with /OBJECT and
    /INSERT with /REPLACE; SET ENTRY's /HOLD with /RELEASE. DIRECTORY's
    /FULL wins over /BRIEF in either order. LIBRARY with no input file
    prompts `_File:` at the terminal.
  - **COPY of the terminal** (I03). `COPY TT: file` reads the lines
    typed, and /LOG names the terminal, `_NODE$OPA0:`
    (`corevms.Environment.TerminalFor`, `rms.CopyFromStream`).
  - **REPLY/TERMINAL's statuses** (S03): `%X1000090C` and `%X00050001`.
  - **A mailbox's CLOSE** (M01). A record device that was opened to
    write sends an end-of-file message when it is closed
    (`corevms/recdevice.go`), for DCL's CLOSE and a program's `$CLOSE`.
  - **Labels** (V01 to V12). The system and group volumes are one
    domain of labels. MOUNT/SHARE joins a mounted shared, group, or
    system volume by its label, whichever drive it names, and a join
    defines the job's `DISK$label` (`rms.MountTable.ShareableLabel`,
    `sameLabelDomain`; dclcmd's `joinSharedLabel`, `driveRefusal`,
    `defineJobVolumeName`). Subtask 8's rule, three domains, is
    replaced, and `TestMountSameLabel211` rewritten.
  - **Ctrl/Y in a procedure** (Y01 to Y05). STOP at the Ctrl/Y level
    leaves SS$_NORMAL when an image was interrupted (`stopCommand`).
  - **The debugger at process 1** (D01, D04). Ctrl/C at GO with an
    image says nothing (`Machine.DebuggingImage`); the debugger's EXIT
    leaves `%X10028009` (`Interpreter.DebuggerStatus`).
  - **Left different**, listed in the oracle: L11 (CALL of a plain
    label, where VMS 7.1 and 7.3 differ, and govax keeps 7.3's); C12
    (both prompt; the script goes on differently); D02 (EXIT at the
    Ctrl/Y level of a debugged image, which VMS's debugger survives).
    D02 and a session's Ctrl/Y during GO are added to PLAN.md's
    debugger round. A `DISK$` name's node stays PLAN.md's candidate,
    the node in device names. SHOW DEVICE with two names, which the
    dry run noted, is not a gap: the Dictionary gives it one name.
  - **The oracle**: multitest's `TestDcl211Oracle`. Beside it, dcl's
    `TestDisallowConflict` and `TestResultLast`, dclcmd's
    `TestLibraryAsksForFile`, and the tests that held the old rules,
    changed: console's logical name, symbol, COPY, BACKUP, lexical, and
    flow tests; multitest's `TestMountSameLabel211`, `TestMountKinds`,
    `TestOperatorAsVMS151`, `TestTapeSecurity203Private`, and
    `TestDCLMailbox211`. Two oracles lost listed differences that now
    match: `TestVol148Oracle` (M05) and `TestMu151Oracle` (T04's line).
    The full suite passed.
  - **Documents**: DEVIATIONS.md's entries for Phases 50, 51, 148, 149,
    150, 151, 161, and 210 are marked, and the Phase 149 entry has the
    debugger's Ctrl/Y as a new open bullet. USERS-GUIDE.md (DIRECTORY,
    MOUNT's labels, block IF and labels at the terminal, a mailbox's
    CLOSE, the lexical functions' table, DEFINE's tables, COPY TT:,
    `@`'s /OUTPUT, LIBRARY's prompt, the debugger's notes),
    MACRO32-MANUAL.md (LIBRARY's prompt), VAX-VMS-INTERNALS.md (a
    mailbox's close, the label rules), and the help for the same
    commands and for F$CONTEXT, F$DEVICE, and F$MESSAGE.

- **2026-12-28, subtask 17: the files probe.** `testdata/fil211`,
  eighteen cases (its README has the table): a Stream_LF file's
  attributes after each command that copies or writes it (A), TYPE of a
  print file at the terminal, into a procedure's log, and into a file
  (T), what revises a directory file and a file (R), MACRO's lines with
  SYS$OUTPUT and SYS$ERROR files (M), and where four hundred 8-block
  files go on a blank volume, with the index file growing and not (W).
  The disk is the run's own, 21600 blocks, in DUA2:.
  - **F211P**, a MACRO program, makes the print file: fourteen VFC
    records, one for each pair of control bytes asked about.
  - **The oracle** is `TestFil211Oracle`, over a helper that the second
    sitting's four probes share (`probe211_test.go`): the probe run at
    a single-user govax, each case compared with VMS's when the capture
    is here, and until then a check that every case runs.
    `GOVAX_PROBE211_CAPTURE=DIR` keeps govax's capture.
  - **The dry run found a gap**: govax's DUMP took one file and no
    wildcards, where the Dictionary gives it a list and wildcards.
    `dclcmd.DumpList` over `rms.Session.EachDump` dumps each file in
    turn, an element taking the defaults of the one before it; one that
    can't be opened is told of and the list goes on; /OUTPUT's one file
    holds them all (`TestDumpListAndWildcards`). How VMS lays several
    files out is unconfirmed until W01's run. HELP DUMP and
    USERS-GUIDE.md's DUMP say so.
  - **APPEND/NEW_VERSION's revision count**, which the review said
    needs no probe: the file that the command makes by COPY and opens
    again to append is at revision 1, as VMS 7.1's was
    (`rms.DCLAccess.Continued`). DEVIATIONS.md's [Phase 139] bullet is
    marked, and A02 and A03 are off `TestSel139Round2`'s list.
  - **What govax answered** is in the README's "govax's dry run". Its
    MACRO ignores a SYS$OUTPUT or SYS$ERROR that is a file (M02 to
    M04): PLAN.md's candidate, Go commands on an image's footing.

- **2026-12-28, subtask 17a: the DCL probe's second round.**
  `testdata/dcl211b`, fifty-five cases (its README has the table, and
  beside each group what the first round left): a qualifier after a
  blank in `@` and `/OUTPUT` after a parameter (P11); a stray
  ENDSUBROUTINE, and the status that the search for one leaves (L21 to
  L24); what DCL says when something other than THEN follows an IF's
  expression (I11); REPLY to the session's own terminal (R11); which of
  two qualifiers counts, each with something there to act on (Q01 to
  Q04: a library with the module, a held job, a save set, a name that
  is a local and a global symbol); CONFLICT's element for twenty-seven
  combinations in the shapes that the first round didn't ask (K01 to
  K27), chosen from what the DCL Dictionary calls incompatible; a
  mailbox closed and written with no reader (M11 to M14); the pairs of
  mounts that the first round didn't ask or spoiled, each ended by a
  procedure that dismounts a drive as often as it was mounted (V21 to
  V27); a volume marked for dismount and a second of its label (V28);
  and a file on a drive with no volume mounted, and with no disk (X21,
  Z99).
  - **The oracle** is `TestDcl211bOracle`, over `probe211`.
  - **The dry run** found two faults where the Dictionary has the
    answer. DELETE/SYMBOL with /LOCAL and /GLOBAL was CLI$_EXPSYN, and
    "only the last specified qualifier is accepted": it is now
    (`parseSymbolCommand`; console's `TestDCLSymbols_localAndGlobal`).
    `$ENTRY` was an integer, and "the value of $ENTRY is a string": it
    is now (`Console.setEntrySymbol`, `TestEntrySymbolIsString`). HELP
    DELETE /SYMBOL, SUBMIT, and PRINT, and USERS-GUIDE.md, say so.
  - **What govax answered** is in the README's "govax's dry run". It
    lacks some of what the K cases name (DUMP's radix and size
    qualifiers, /ALLOCATED, and /PRINTER; INITIALIZE/QUEUE/DEVICE;
    MOUNT's /EXTENSION and /WINDOWS; DEFINE/KEY): those are features,
    not this phase's, and the cases still show VMS's rule for the
    message.

- **2026-12-28, subtask 18: the terminal bytes probe.**
  `testdata/tty211`, thirty-one cases (its README has the table, and
  beside each case the entry that asks it): Ctrl/O (O01 to O03); the
  bytes of INQUIRE's, READ's, and DCL's continuation prompts (I01 to
  I03); a `$QIO` write with no carriage control after a line read
  (W01); a terminal read that `$CANCEL` ends, with nothing typed and
  with three characters typed (X01, X02); the debugger's prompt for a
  recalled line (D01); a REPLY with control characters (R01); a Ctrl/Y
  at a command's own read (Y01, Y02); the login dialog's keys (U01 to
  U08); and SET PASSWORD's checks, statuses, history, and time limits
  (P01 to P08).
  - **Two scratch accounts**, not TESTER as "The review" had it: T211,
    an ordinary user whose password the P cases change, and H211, with
    every privilege, which does the manager's part. SYSTEM is logged in
    only in S00 and the cleanup, as `testdata/opa185` had it, so
    nothing but its password is ever typed at its prompt. Every other
    case starts at a console with no one logged in.
  - **The oracle** is `TestTty211Oracle`. The probe logs out and in, so
    it runs at a multiuser govax whose console has the login dialog,
    through the govax connection without its `LOGGED IN`
    (`probe211.dialog`); multitest's `System.ProbePasswords` gives a
    probe's LOGIN its password there. The probe's waits are host time
    (a quarter of an hour in all), so the test runs it in seven parts
    at once, each at a govax of its own (`probe211.cases`,
    `RunProbeSelectingWith`): two minutes. The part with the three
    time limits, ten minutes of waiting, runs only with
    `GOVAX_TTY211_LIMITS` set.
  - **The dry run** found one fault. A Ctrl/Y at one of SET PASSWORD's
    prompts in a session wrote Interrupt and the prompt again, and the
    read went on: only Ctrl/Z ended the command. VMS's SET PASSWORD is
    an image, which the key interrupts. Now the key ends the read and
    the command, nothing changed (`subprocessCLI.readSecret`,
    `endSecretRead`; multitest's `TestSetPasswordControlY`). HELP SET
    PASSWORD and USERS-GUIDE.md say so. Y02 asks VMS for the bytes, and
    Y01 whether INQUIRE and READ end the same way: govax asks again.
  - **What govax answered** is in the README's "govax's dry run".

- **2026-12-28, subtask 18a: the printing probe.** `testdata/prt211`,
  seventy-two cases: one trailer page a case, each on a form of its
  own, defined and deleted by the case.
  - **The design.** "The review" asked for five widths and two lists.
    P63's three lines fit no rule that I could read from them (two
    lines are the form's full width, two words break after an equals
    sign, two blanks stand before `/LIBRARY=`), so the probe moves the
    breaks a column at a time instead. A form's name is in the
    Qualifiers text. Names of 5 to 16 characters on P63's form at 60
    columns (N01 to N12; N04 has P63's length), on a form with no left
    or right margin (M01 to M12), and at 80 columns (E01 to E12); one
    text at twenty-four widths from 40 to 132 (W01 to W24); the text at
    130 to 134 columns on a form of 132 (B01 to B05); and a long list
    at five widths (L01 to L05).
  - **Every form has the stock DEFAULT**, so the queue prints each job
    with DEFAULT mounted and is never stopped. SETUP checks that with
    one job; if it waits, each case mounts its form.
  - **The printer's bytes** reach no terminal. `testdata/prt161`'s
    came back because the author attached a file to simh's printer by
    hand. Now a probe file has a `PRINTER name AS "file"` line: a host
    file, empty at the start, its path `<$PRINTER_name>` to the script,
    brought back to AS as a reel is (`termscript`'s `ProbePrinter`,
    `MakeReels`, `FetchReels`). The connection gives it to the printer:
    `PRINTER_LOAD file` and `PRINTER_UNLOAD`, which the simh connection
    carries out at `sim>` (`ATTACH LPT`, `DETACH LPT`), the manual one
    asks for, and the govax one only notes, since govax's printers
    print through a host command. SCRIPTING.md's section 13 has "The
    printer". The author's own `simh.connection` has the two
    procedures too, the file it was kept beside it as
    `simh.connection.pre211`.
  - **The oracles.** `TestPrt211Oracle` runs the probe at govax for the
    terminal's side. The pages are for a test in `internal/symbiont`,
    which is subtask 18b's: the rule it holds govax to is what the
    printer file shows.
  - **The dry run**: all seventy-two cases passed at govax, in two and
    a half minutes, once the helper's system had a budget longer than
    a minute.
- **2026-12-29, subtask 18b, the files probe's answers.** The author
  ran `testdata/fil211` at the VAX (2026-12-29, all eighteen cases
  passed) and went on to the other three; this is the first probe's
  part, done while they ran. `TestFil211Oracle` holds govax to the
  capture, the times, the node's name, and SEARCH's bold normalized,
  and its list of differences is R01, M02 to M04, W01, and W02.
  - **A Stream_LF file's carriage control (A01 to A03).** Neither COPY
    nor OPEN/APPEND gives it. RMS reports a stream file whose header
    has no carriage control as one with carriage return: the FAB after
    `$OPEN`, F$FILE_ATTRIBUTES. DIRECTORY/FULL, which reads the header,
    says "None" until something has opened the file for writing. govax's
    RMS does the same now (`rms/streamcc.go`: `streamAttributes` in the
    FAB, F$FILE_ATTRIBUTES, COPY, APPEND's comparison, and `$CREATE`;
    `holdStreamAttributes` for a file open for writing). Two older
    masks were this rule unseen and are gone: `sum117Known`'s D01 and
    `TestPPF71Oracle`'s RAT of a procedure's file. [Phase 117]'s entry
    moved to DEVIATIONS-RESOLVED.md. Stream and Stream_CR follow the
    rule too, unconfirmed.
  - **Revisions (A01, R01).** COPY of several inputs into one output is
    one revision on VMS, and govax counted one for each input; fixed
    (`dclcmd/copy.go`'s `concatenate`, `DCLAccess.Continued`). A
    directory file isn't revised by what is entered in it or removed
    from it, as govax had it; [Phase 139]'s bullet is marked.
  - **TYPE of a print file (T01 to T05).** VMS's TYPE gives its output
    the record format and attributes of the file that it types, and
    each record of a print file the two control bytes that it had; with
    no `/OUTPUT`, it opens SYS$OUTPUT as a print file. TYPE.EXE does
    the same now: `OPEN_OUTPUT` makes the output when the first file is
    open, `PUT_PRINT` is a `$PUT` with a record header buffer, and RMS
    takes an indirect accessor's own control bytes at `$PUT`
    (`printAccessorControl`). At a terminal, a record that begins with
    no line feed while the line before it is closed overprints that
    line, as T01's bytes show (`rms.Overprints`, the driven terminal's
    `writeOpts.overprint`). `TestPLI137Oracle` runs its round with
    TYPE.EXE and its six sections that typed print files match VMS's
    log; a line that COPY left glued to the next after a bare carriage
    return is broken there first (`pli137Unglued`). `TestPLI137Procedure`
    compares those sections' records with the corpus's
    (`pli137PrintRecords`). [Phase 137]'s entry is resolved for
    TYPE.EXE; the TYPE in Go, the fallback, still writes lines.
  - **My own fault on the way**: TYPE.EXE's heading first went out with
    the control byte `BYTE(141)`, which is the character 13, since BYTE
    takes its argument modulo 128 (PLI-MANUAL.md's 19.2), and a heading
    came after thirteen line feeds. The byte is taken from COLLATE()
    now.
  - **MACRO's two streams (M01 to M04).** A line with an error goes to
    SYS$OUTPUT, and to SYS$ERROR too when SYS$ERROR is a terminal and
    SYS$OUTPUT isn't; the summary and the command line go to SYS$ERROR
    alone. govax's MACRO, a Go command, has one stream. Not fixed
    (Decision 8): it is part of PLAN.md's candidate "Go commands on an
    image's footing", which has it now; `dclcmd/macro.go`'s comment
    states VMS's rule.
  - **A directory file's blocks (R01).** Thirty entries took 3 more
    blocks of the directory file on VMS and 5 on govax. A new bullet in
    DEVIATIONS.md; the rule is `testdata/fil211b`'s to show, and the
    fix is ods2's.
  - **Placement (W01, W02): the probe's fault.** VMS 7.1's DUMP/OUTPUT
    makes a version of its output for each file of a wildcard, so the
    probe's SEARCH showed only the 400th file's place, 6 blocks and 5
    blocks later than govax's; and VMS 7.1 refuses a list of files in
    DUMP (`%DCL-W-NOLIST`), which lost the directory's and the
    template's places. `testdata/fil211b` asks again.
  - **`testdata/fil211b`**, the follow-up, written and checked
    (`govax probe --check`): D01 to D04, a directory's blocks after
    entries made in order, in the opposite order, into the middle of
    full blocks, and deleted; W01 and W02 again, every version of the
    dump searched. It is the third sitting's.
  - **A test's fault found by the date**: `TestSvc211Oracle` failed on
    the 29th. T3's `-FEB- 0:0:0.0` takes its day and year from the
    clock, and no February of 2026 has a 29th, so govax answered
    SS$_IVTIME where VMS's capture, made on the 28th, has a time. The
    oracle now expects SS$_IVTIME of a string that today's date gives a
    day no month has, and leaves its lines out of the comparison
    (`svc211NoSuchDay`). VMS's answer for that form is unconfirmed; a
    string that names every field (`29-FEB-1989`) is refused the same
    way in the capture.
- **2026-12-29, subtask 18b, the DCL probe's second round, as far as
  VMS's capture goes.** The author's run of `testdata/dcl211b` wrote
  its capture as far as M12, the second mailbox case, and then nothing
  more for an hour. The forty-one cases before it are VMS's answers
  whatever became of the rest, so they were worked while it stood.
  `TestDcl211bOracle` has its normalizer (`dcl211bNormalize`) and its
  list of differences, and with the partial capture in place it fails
  only at M12. The capture isn't committed until it is whole.
  - **`@`'s qualifiers (P11).** Before the first parameter, a qualifier
    other than `/OUTPUT` is `%DCL-W-IVQUAL`, with a blank before it or
    none, and nothing is made or run; after the first parameter,
    `/OUTPUT=F` is a parameter. govax took `/NOSUCH` after a blank for
    P1; fixed (`parseProcedureCommand`). HELP's `@` topic still said
    that a qualifier after a blank is a parameter, which subtask 15 had
    already changed; corrected.
  - **An operand where THEN belongs (I11).** A defined symbol, a
    string, or a number is `%DCL-W-EXPSYN` with `\THEN\`, the word
    after it. govax said NOTHEN; fixed (`evaluateDCLCondition`).
  - **Procedures (L21 to L24)** and **REPLY/TERMINAL (R11)**: govax
    answered as VMS did. A stray ENDSUBROUTINE is INVCALL and the
    procedure goes on; the search's `%X10038942` is its own;
    REPLY/TERMINAL that reaches a terminal leaves `%X00050001`.
  - **Which of two qualifiers counts (Q01 to Q04).** LIBRARY's
    /REPLACE over /INSERT and SET ENTRY's /HOLD over /RELEASE, in
    either order: govax followed the last one typed, and is fixed.
    BACKUP's /FULL over /BRIEF and the last of SHOW SYMBOL's /LOCAL and
    /GLOBAL were right. LIBRARY/INSERT of a module that an object
    library has is `%LIBRAR-W-DUPMODULE`, and the command ends with its
    status; govax wrote a warning of its own and ended with success.
  - **Refused combinations (K01 to K27).** CONFLICT names the same
    element in either order, which the rule that govax has, the first
    true element in the DISALLOW's order, gives once each DISALLOW is
    written in VMS's order. Fixed or added: DUMP's /BLOCKS with
    /RECORDS (the qualifier is `/RECORDS` now, as VMS names it);
    DIRECTORY's `%CLI-F-CONFQUAL`, whose value is the shared message's
    under CLI's number, `%X100312E4`; DIRECTORY/COLUMNS with /FULL or
    /SECURITY, which VMS takes; INITIALIZE/QUEUE's /DEVICE, refused
    with /BATCH by the queue manager; MAXPARM with the parameter's name
    for DELETE/SYMBOL/ALL and ATTACH/IDENTIFICATION. Ten cases stay on
    the oracle's list, each for a command or a qualifier that govax
    hasn't: key definitions (K20, K25, K99), DUMP's radix and unit
    qualifiers, /ALLOCATED, and /PRINTER (K07 to K09, K15, K16), and
    MOUNT's /EXTENSION and /WINDOWS (K21, K22). DEVIATIONS.md has them
    in a new entry, [Phase 211], and PLAN.md has "Key definitions" as a
    candidate phase (Decision 8).
  - **The mailbox cases, and the end of the run.** The run had not
    hung: M13 had failed, its recovery had failed, and the script had
    handed the keyboard to the author, who found that VMS answered
    nothing typed and ended the run. The capture, S00 to M13, is
    `vax/dcl211b-1.capture`. M12 is govax's to the line: CLOSE doesn't
    wait, and its end of file stays in the mailbox for a reader that
    comes later. M13 is the finding. A WRITE to a mailbox with no
    reader waits, at VMS as at govax, and while VMS's DCL waits there
    it takes no Ctrl/Y. The terminal echoed Interrupt thirteen times
    and never prompted, and the VAX, with its one login, had to be
    restarted. govax's WRITE gives up the wait at a Ctrl/Y. That
    difference is kept on purpose (DEVIATIONS.md's [Phase 151] mark),
    as [Phase 158] keeps a routine that never returns on VMS, and M13
    is on the oracle's list with that reason.
  - **A capture in parts.** `probe211` reads `vax/NAME-1.capture` and
    so on, and then `vax/NAME.capture`, and a case that several have is
    the last run's (`vmsRecord`). M13 is inside `IF TARGET GOVAX` in
    the script now, so that no run at a VAX meets it again, and M14,
    which was begun as the run ended, isn't compared. The cases that
    are left, V20 to V28, X21, and Z99, run on their own with S00,
    which was tried at govax.
  - **The lesson for a probe.** A case that asks whether something
    waits must keep the terminal out of the wait: at the simh VAX the
    terminal is the only login, and DCL's own file I/O can't be
    interrupted. The writer and the reader belong in subprocesses or
    batch jobs, with the terminal only starting them and typing their
    logs. The probe's README has the form.
- **2026-12-29, subtask 18b, the DCL probe's volume cases.** The author
  ran the eleven cases that were left (V20 to V28, X21, Z99, with S00):
  twelve passed, and `vax/dcl211b.capture` joins the first part. The
  oracle differed in five cases, each a rule that govax had wrong.
  - **A shared volume's label is taken.** With one volume of a label
    mounted `/SHARE`, VMS refuses a `/SYSTEM` mount and a `/GROUP`
    mount of a second, VOLALRMNT (V22, V24). govax had the shared
    volumes as a domain of their own and mounted both. The domain is
    now every volume that isn't private (`rms`'s `sameLabelDomain`).
  - **A marked volume's label is taken too.** A system volume that is
    marked for dismount, a file on it still open, has lost its
    `DISK$label` name, and a `/SYSTEM` mount of a second volume of its
    label is still VOLALRMNT (V28). govax left a marked volume out of
    the check. `SameLabel` now counts it for a system or group mount.
    What a `/SHARE` mount does beside a marked volume is unconfirmed,
    and stays as it was: it mounts.
  - **Confirmed** (V21, V23, V25 to V27): two private volumes of one
    label in one job, the job's `DISK$label` the second's; a private
    volume beside a group or shared one, either first; `/SHARE` after
    `/SYSTEM` joining. Two of the label rules' unconfirmed notes are
    settled, and four are left (DEVIATIONS.md's [Phase 148] mark).
  - **F$PARSE of a drive with nothing mounted** is "" on VMS (X21),
    where govax gave the name back, as for a terminal.
    `rms.Session.Parse` asks whether the device holds files.
  - **F$FILE_ATTRIBUTES there** is `%SYSTEM-F-DEVNOTMOUNT`, and the
    same with the disk out of the drive (X21, Z99); govax said
    IVDEVNAM. `lexFileAttributes` took its status from a condition
    worked out with no session, which can't tell a drive from a name
    that no device has; it asks the process's session now.
  - **The oracle** drops what the simh connection types at the
    simulator's prompt (`probe211AtVMS`), since Z99 unloads its disks
    inside the case. `dcl211bDifferences` gained nothing: the five
    cases match now.
  - Tests: dclcmd's `TestMountSameLabelShared` and
    `TestLexicalsNotMounted`. USERS-GUIDE.md, VAX-VMS-INTERNALS.md, and
    HELP MOUNT state the label rule as it is.
- **2026-12-29, subtask 18b, the terminal probe's answers.** The
  author ran `testdata/tty211`: thirty-one cases, all passed. The
  README's "The run at the VAX" has VMS's answer to each, and
  `TestTty211Oracle` now holds govax to all of them, with no case
  listed as differing. What changed at govax:
  - **SET PASSWORD** checks the new password before the old one, as VMS
    does: its length, its characters, then whether it is easy to guess
    or in the dictionary (`uaf.CheckPasswordGuess`, a third check
    between the form's and the reuse's). PWDSYNTAX's text and the
    statuses are VMS's, each with the bit that keeps a message from
    being shown twice. Each prompt waits 30 seconds, then `%RMS-F-TMO`.
    A password that begins with the username is PWDWEAK: the probe's
    passwords all did, which VMS answered so every time. That cost the
    probe its questions about PWDNOTVAL's status, PWDNOTDIF, and the
    history, which keep `mu151`'s and `pwd153`'s answers.
  - **A Ctrl/Y at INQUIRE's and READ's prompt** ends the command.
    INQUIRE leaves its symbol alone, and READ gives its symbol what was
    typed (`readTerminalCut`; the terminal keeps the line as the key
    cut it, `Terminal.InterruptedLine`). A Ctrl/Y or Ctrl/C at SET
    PASSWORD leaves `$STATUS` as it was.
  - **WRITE under Ctrl/O** leaves `%X10010609`, RMS$_CONTROLO.
  - **A terminal read that `$CANCEL` ends** is SS$_ABORT, with what was
    typed stored and counted, and its row ended (`cancelledRead`,
    `drivenState.abort`). Subtask 14's "SS$_CANCEL still" is settled.
  - **REPLY** sends a period for the control characters that VMS did,
    and ends its text at a null (`replyShown`).
  - **The login dialog** edits the username's line as VMS's read does:
    a cursor, insertion, and nine more keys, each with the echo of a
    terminal that can't erase (`logindialog/hardcopy.go`, rewritten).
    At `Password:`, Ctrl/R writes nothing, and Ctrl/Z with nothing
    typed is the end of the file and no failure, so break-in detection
    counts none.
  - **DCL keeps a symbol's null** in a command line. It marked a
    continued command's joins with a null, and made a symbol's null a
    blank with them. The oracle's R01 found it.
  - **The oracle** learned two things. It compared a command at a
    time, which left out every key that isn't a command's: the login
    dialog's cases were hardly compared at all. `probe211.whole` now
    compares such a case's every byte. And X02 types while its program
    waits on a timer, which the quantum clock skips while the system is
    idle: that part runs by the host's clock (`probe211.hostClock`).
  - Tests: logindialog's `TestLineEditingAtUsername` (the probe's keys
    and VMS's bytes) and `TestControlKeysAtPassword`; uaf's
    `TestTooEasy` and `TestCheckPasswordDictionary`; corevms's
    `TestReplyShown`; dclcmd's `TestSymbolNullKept`; multitest's SET
    PASSWORD tests, whose passwords began with their usernames.
    USERS-GUIDE.md (SET PASSWORD's table and time limit, the dialog's
    keys, REPLY, INQUIRE and READ), HELP SET PASSWORD, REPLY, INQUIRE,
    and READ, and VAX-VMS-INTERNALS.md's `$CANCEL` say what is so now.
- **2026-12-29, subtask 18b, the printing probe's answers.** The author
  ran `testdata/prt211`: seventy-two cases, all passed, and the printer's
  file came back with all 71 jobs. The README's "The run at the VAX" has
  what VMS showed.
  - **The fill rule (P63).** A model in Python was fitted to the file's
    272 paragraphs first, and then written in Go (`wrapWords`,
    `qualifierLines`): break at blanks with every line shorter than the
    width; if that takes more lines than the text needs at the full
    width, cut every width columns. The Qualifiers text has two blanks
    after the qualifiers that fit in the first line's columns but two.
    P63 is no longer skipped.
  - **The pages.** `TestSymbiontPrt211` prints all 71 jobs and compares
    every byte. With the fill rule alone, 60 of them differed: govax
    had seen pages only at 60 and 132 columns, and had guessed the
    rest. Now none differ. A page is the fewest of the form's pages
    that hold its fixed parts, and the block letters and the Qualifiers
    lines are added while there is room (`room`, `flagBody`,
    `trailerPage`). A border's middle line has the banner written over
    it (`bannerOver`), with a shorter banner for a narrow form
    (`Printer.ShortBanner`, which govax's own banner has none of).
    "END OF FILE" is "EOF" below 132 columns. A trailer page's file
    name is cut where it doesn't fit (`nameBlock`). The burst bars are
    `(W−18)/9`. The /HEADER line has the file's time, centered, or none
    (`headingFor`).
  - **A job's form becomes the mounted form.** Every case's DELETE/FORM
    was refused at VMS, JBC$_REFERENCED, because the queue showed the
    job's form as mounted. govax's does now (`jobqueue`'s
    `mountJobForm`).
  - **The queue displays wrap at the terminal's width**, 80 columns in
    this run, where govax wrapped at `testdata/prt161`'s 132
    (`showQueueWidth`, `writeHeading`, `withinWidth`; SHOW
    QUEUE/FORM/FULL's attributes through `writeWrapped`). dclcmd's
    print oracles, which replay a session of 132 columns, set their
    terminal to 132 as the probe did.
  - **The oracles.** `TestPrt211Oracle` holds the terminal's side with
    no case listed as differing; it leaves out the node's name and the
    printer's "Lowercase".
  - Unconfirmed, each with govax's choice in DEVIATIONS.md's [Phase
    161] mark: the count that a longer file name is cut to; the
    double-size name on a flag page of less than 132 columns; where the
    shorter banner begins; a page's length on forms of other than 17
    and 60 lines; "END OF JOB"'s width; the job pages' fitting. A
    second printing probe could settle them: a long file name, flag
    pages on 66-line forms of several widths, forms of other lengths,
    and job pages.
  - Tests: symbiont's `TestSymbiontPrt211`; jobqueue's
    `TestJobFormMounted`; dclcmd's `TestQueueDisplaysAtEightyColumns`.
    USERS-GUIDE.md (the pages' fitting, the /HEADER line, the mounted
    form, the displays' width, two examples at 80 columns), HELP SHOW
    QUEUE, DEFINE/FORM, SET QUEUE, and PRINT, VAX-VMS-INTERNALS.md's
    printing.
- **2026-12-29, the third sitting: a password probe.** The author
  offered more runs, so the third sitting grows. `testdata/pwd211`
  asks what `tty211`'s passwords hid by beginning with the username: a
  wrong old password with a good new one (PWDNOTVAL's status), a new
  password that is the old one, the username at each place in a
  password, the history with and without a wrong old password, and a
  word with digits beside it. Its account is Q211, and no password of
  its script begins so. It sends no files. `TestPwd211Oracle` ran it
  at govax, eleven cases, all passed; the README has govax's answers.
- **2026-12-29, the third sitting: a second printing probe.**
  `testdata/prt211b`, 106 cases, prints the pages that tell apart the
  rules that `prt211`'s pages fit without pinning down: a file name of
  26 characters on a trailer page at 34 widths (how many characters are
  shown, and the border's middle line at every column from 50 to 60),
  flag pages on full-length forms narrower than 132 columns, pages of
  10 to 50 lines, the burst page's bars at each multiple of nine
  columns with a `/HEADER` line at each width, a heading whose name is
  too long, the job's own pages (the queue set `/SEPARATE`), and the
  block letters that no probe has printed. A case leaves its form, since
  VMS mounts a job's form and refuses to delete it; END deletes the
  queue and then the forms. `TestPrt211bOracle` ran it at govax: all
  passed. **A gap found and closed:** govax's SHOW QUEUE had no
  `/OUTPUT`, which the probe's last case uses to ask whether a display
  in a file wraps at the terminal's width. SHOW QUEUE has
  `/OUTPUT[=file]` and `/NOOUTPUT` now (`showQueueListing`,
  `TestShowQueueOutput`); a file's lines wrap at 132 columns,
  unconfirmed until the probe answers.
- **2026-12-29, subtask 19: DEVIATIONS.md restructured.** First the
  stale items that the reading had found, each checked against the code
  and marked on a test's evidence. An image that ends by a fatal
  exception or by HALT is run down, and its exit handlers are called:
  [Phase 25]'s and [Phase 26]'s bullets said otherwise, and no test
  held the two together, so `internal/dclshell`'s
  `TestRundownAfterFatalException` is new. A command that VMS runs as an
  image ends a user-mode name (`TestUserModeNameEndsWithUtility`).
  [Phase 26]'s working-set limits are enforced with paging on
  (`TestAdjwslWorkingSet`), `$FAO`'s `!%I` reads the rights database
  (`TestFAO_directives`), `$PUTMSG` writes to SYS$ERROR and SYS$OUTPUT
  (`TestTB70Output`), and more facilities are known than six. [Phase
  157]'s Status no longer names PRINT. [Phase 32]'s RMS store macros,
  with every choice settled since 2026-10-01, moved to
  DEVIATIONS-RESOLVED.md. Still true, and left: no message sections, no
  SET MESSAGE, and `$PUTMSG` from kernel mode.
  **Then the rewrite**, by a script from the outline's table. The 135
  entries are in seventeen sections by subject, each entry whole.
  [Phase 77] and [Phase 82] are `###` entries like the others. The
  three old group introductions are at the heads of the sections that
  their entries went to. **The check:** every non-blank line of the old
  file's entries and group introductions, 5,196 of them, is in the new
  file as many times as it was. The lines of the old file that the new
  one doesn't have are fourteen: the old title and its paragraph, the
  three group headings, the template's comment marks, and the two `##`
  headings that are `###` now. No other document links to a heading of
  the file. **The new text** is the introduction ("Organization",
  "Entries", the policy as it was, "New entries" with the template) and
  "Open items": the six candidate phases with the entries that each
  would close, eighteen lines of features that are missing, and
  twenty-four known differences by subject, each line a link to its
  entry (75 links, each checked against a heading). Each line was
  checked against its entry's present text; the lines that the second
  sitting had settled (SET PASSWORD's read time limit, P63) are not
  there. An unconfirmed choice has no line, by the index's own rule.
- **2026-12-29, the third sitting: `fil211b`'s answers.** All eight
  cases passed at the VAX. **A regression that the full run found
  first:** TYPE.EXE's DCL_READ_SELECTION still signaled CLI's own
  CONFQUAL, %X00038804, for two date qualifiers, where subtask 18b had
  given Go's TYPE VMS's %X100312E4; `internal/dclshr`'s
  `TestTypeSelection` holds the two together, and the image has the
  shared message's value now. **DUMP's pages:** VMS began a page for
  every block of a directory file at 132 columns, where three fit in 60
  lines; govax's DUMP gives each block a page of its own
  (`dumpPager.block`). **A directory file's blocks:** an entry that fits
  in its block goes there, and a full block is split in half, as ods2
  does both. The directory's last block is the exception: it is kept to
  eight of the probe's 52-byte entries, where nine fit, by an entry made
  after every other (D01) and by a split (D02's first, eight and two).
  A block that a deletion leaves with one entry stays. The limit is
  between 418 and 469 bytes used, and one size of entry can't say which.
  **Where each file goes:** VMS's extent cache, to the block. It left
  three runs of free blocks (3, 3, and 5) that govax's files take, and
  each is what was left of a cache of a tenth of the volume's free
  blocks: 2,156 of 21,563, then 1,931 of 19,314, and 2,057 of 20,579.
  The request that the cache can't meet comes from the bitmap, and the
  cache is filled after it. The README has the arithmetic, and
  DEVIATIONS.md's [Phase 113] and [Phase 139] have the rules.
  `TestFil211bOracle` lists the six cases as differing, each with its
  reason. Both rules are ods2's to follow. Each has a part that the
  probe didn't ask (the limit's size; a file that needn't be
  contiguous, a deleted file's blocks, a dismount), so a fourth probe,
  `testdata/fil211c`, comes before the ods2 change.
- **2026-12-29, the third sitting: `pwd211`'s answers.** All eleven
  cases passed at the VAX. The order of SET PASSWORD's checks was
  already VMS's: the old password comes after the new one's length,
  characters, and guessability, and before the comparison with the
  present password and the history (Q02 and Q07, a wrong old password
  with each: PWDNOTVAL). **Fixed:** PWDNOTVAL's status, `%X107780D4`,
  and PWDNOTDIF's, `%X1077810C` (`setMessages`); a change leaves
  `%X10000001`, where govax left DCL's `%X00030001`; PWDWEAK is for a
  password that has the username anywhere in it (Q03 to Q05), where
  govax's rule was "begins with" (`uaf.TooEasy`). A password that
  begins with the username backwards passes (Q06), as it did here.
  **Kept, by design:** VMS took `COMPUTER42`, having refused
  `COMPUTER`, so its dictionary is searched for the password whole;
  govax's short list still refuses a listed word with digits after it
  (SECURITY.md, finding S1-9), and the oracle lists Q08 as differing.
  The oracle takes out VMS's security alarms for each change of the
  authorization file, which govax doesn't write (DEVIATIONS.md's
  "Security auditing"), and the two fields that an added account takes
  from the VAX's own DEFAULT record. DEVIATIONS.md's [Phase 151] and
  [Phase 153] have the marks. Unconfirmed still: PWDLOCKED's status;
  which of PWDWEAK and PWDINDIC is first; a shortest username for
  PWDWEAK; the username backwards and nothing more.
- **2026-12-29, the third sitting: a third files probe.**
  `testdata/fil211c` asks what `fil211b` left of its two rules, before
  ods2 is changed to follow them. **The last block's limit:** entries
  of seven sizes, 18 to 94 bytes, made in order (D11 to D17), whose
  counts in a block tell a limit of 418 bytes from three quarters of a
  block and from every limit between; three sizes made in the opposite
  order, for the last block's split (D21 to D23); an entry that grows
  by versions in a block that is at the limit (D31, D32); a middle
  block emptied (D41). The procedure dumps the directory whenever its
  end of file moves, so each split is seen as it was made. **The extent
  cache:** files that needn't be contiguous through a cache's end, by
  CREATE/FDL (W03) and by COPY (W04); clusters of 3 blocks (W05);
  files deleted and then files of each kind made, and the same after a
  dismount (W06). The dry run at govax passed all twenty cases, and
  found a gap: govax's COPY had no `/ALLOCATION`, which it has now
  (`rms.CopyOptions.Allocation`, console's
  `TestConsoleCopy_allocation`). `TestFil211cOracle` skips until
  VMS's capture is here.
- **2026-12-29, the third sitting: `prt211b`'s answers.** All 106
  cases ran at the VAX. The terminal's side matches govax in every
  case (`TestPrt211bOracle`; Z99's listing, typed at an 80-column
  terminal, is longer than 80 columns a line on both systems, so the
  oracle joins what the terminal wrapped). The pages are
  `internal/symbiont`'s `TestSymbiontPrt211b`: 104 jobs printed and
  compared with `vax/prt211b.lpt` byte for byte. Forty-eight differed at
  first, and the symbiont follows VMS in each now but one:
  - **The block letters.** C, G, and U weren't VMS's; the other 38
    glyphs that the run printed were.
  - **The border's banner.** The shorter banner is for 51 columns and
    less, and 52 to 55 have the full banner cut.
  - **A trailer page's file name.** govax's count, twice the
    double-size letters that the form holds, is right at all 34
    widths. A name with its type that the count holds is written whole
    with its version, cut at the form's right edge.
  - **A page's length.** A separation page is `k` of the form's pages
    less six lines, whatever the form's margins are, and never less
    than 34 lines: forms of 16 and 18 lines have flag pages of three
    pages.
  - **A flag page's file name.** Four layouts, by the form's width and
    the lines that are free: the double-size name and type; one row of
    the ordinary size with all of it; the name and under it the type
    and version; or the name, the type, and the version, a row each.
  - **The /HEADER line.** The time needs two blanks on either side. A
    name that would touch the page's number loses its device, and one
    still too long its directory.
  - **The job's pages.** The user's name falls back to the ordinary
    size, and "JOB n" to the number alone. The operator's box is alone
    at 60 and 40 columns. "END OF JOB" is for 120 columns and more:
    twelve columns a character, which is "END OF FILE"'s 132 too. A
    page with fewer than eleven lines free has no number.
  - **The paragraphs.** One paragraph (T10) showed that the text that
    is cut every width columns is the text as the breaking at blanks
    left it: a line that began with a blank was moved left over it.
  - **J08**, the one difference: on a form of 80 columns and 26 lines
    VMS wrote the job's number over the trailer page's paragraph and
    border. govax leaves the number out (`prt211bDifferences`, which
    holds the page to VMS's up to that line).

  The bars' count, `(W−18)/9`, and `EOJ` were right as they were.
  DEVIATIONS.md's [Phase 161] has the marks and what is unconfirmed
  still.

- **2026-12-29, the third sitting: `fil211c`'s answers, and ods2's
  directory blocks.** All nineteen cases passed at the VAX.
  - **A directory file's blocks** (D11 to D41). `fil211b`'s reading was
    wrong in one thing. The probes dump the directory when its end of
    file moves, and with entries of seven sizes it moved when a block's
    entries no longer fit: VMS doesn't start a block early. A block
    takes every entry that fits. The directory's last block, when one
    doesn't fit, is split at three quarters: beside the last name's
    record that starts below byte 384, after it when the new entry
    goes after it, and before it otherwise. Any other block is split in
    half. Entries of 18, 24, 26, 38, 52, 60, 70, and 94 bytes made in
    order leave 22, 16, 15, 11, 8, 7, 6, and 5 to a block; made in the
    opposite order, the first split leaves the same; a name given
    versions until its block is full leaves the names whose records
    end below the mark (D31, D32).
  - **ods2** follows it, in v0.1.48, tagged and pushed with the
    author's word: `volume/directory.go`'s
    `splitDirectoryBlockAt`, with tests that hold the blocks to VMS's
    after each file (`TestDirectoryLastBlockInOrder`, `...Split`,
    `...Versions`, `...Front`). govax's blocks are VMS's at every dump
    of `fil211`'s R01, `fil211b`'s D01 to D04, and `fil211c`'s
    thirteen D cases, and the five entries left the oracles' lists of
    differences. The first try, a block started early by a name after
    every other, gave the right blocks at the end and the wrong end of
    file between: the oracle's dumps caught it.
  - **File numbers.** From D12 on, the D cases' files have other
    numbers on VMS: govax gives a new file the lowest free number, and
    VMS, after a case's files were deleted, gave the next case's first
    three files 17 to 19 and the rest 52 and up, through ten cases. A
    cache of deleted files' numbers would explain it. No probe asks, so
    the oracle compares the directory's blocks with the numbers masked
    (`fil211cMaskFileIDs`).
  - **Where each file goes** (W03 to W06). A file that needn't be
    contiguous takes the first free blocks in pieces, by CREATE/FDL or
    by COPY: the 116th of 300 is in two, around the second home block.
    ods2 gives every request the first free run that holds it; W03 and
    W04 are on `fil211cDifferences`. With clusters of 3 blocks the
    cache is a tenth made up to whole clusters, and 260 files are where
    govax's are (W05). A deleted file's blocks are taken by the next
    file that fits, and a dismount changes nothing: W06 is govax's.
  - **The checker's volumes.** The full run found that
    `internal/anldisk`'s oracles rebuilt the Phase 163 probe's volumes
    and held them to VMS's log, which names blocks: with a directory's
    blocks split as VMS's, the holes that MANY.DAT's extents take moved
    by a block. The five volumes that VMS judged are kept now,
    compressed (`testdata/ana163/volumes`, 32 KB), and the three tests
    that the log holds read those (`judgedVolume`).
  - **Decision 8.** The three rules that are left (the kind of request,
    the extent cache, file numbers) each need state or an argument that
    ods2 doesn't have, a sweep of rms's twelve callers of `Extend`, and
    more probes. They are PLAN.md's candidate phase "Where a file
    goes", and DEVIATIONS.md's [Phase 113] has the marks.

- **2026-12-29, subtask 20: the close-out.** The phase is done.
  - **The figures.** DEVIATIONS.md has 136 entries in 5,897 lines,
    where it began with 140 in 4,864; DEVIATIONS-RESOLVED.md has 121
    entries, five more. The file is longer by a fifth: Decision 3
    keeps every item with its mark, and eleven probes' answers are
    marks too. What is shorter is the list of what is open, the 58
    lines of "Open items".
  - **The documents**: PLAN.md's index row and summary, and its
    candidate "Where a file goes"; CLAUDE.md's paragraph, its list of
    candidates, and the kept volumes of the Phase 163 probe;
    "Documents updated" above.
  - **Subtask 5's second half**, the trailer page's Qualifiers line,
    was `prt211`'s to answer, and is marked done with it.
  - **The full suite** ran twice with ods2's change. The first run
    failed in one package, `internal/anldisk`, for the reason above
    (the checker's volumes). The second, with the kept volumes and
    ods2 v0.1.48 pinned, passed in all 134 packages that have tests.
    No test failed that passes alone, so FLAKY-TESTS.md has nothing
    new.

## Where things stand

- The phase is done: subtasks 1 to 20, and the author's three
  sittings at the simh VAX, eleven probes. Each probe has its oracle,
  with its known differences listed, each with its reason.
- DEVIATIONS.md is in sections by subject, and "Open items", its
  first section, is the list of what could be worked next: a line of
  it goes when its item closes. PLAN.md's candidate phases have the
  six items that the phase found too large for a subtask.
- Kept by choice, where VMS differs: a password that is a dictionary
  word with digits before or after it is refused (`pwd211`'s Q08,
  SECURITY.md's S1-9), and `prt211b`'s J08, below.
- A directory's blocks are VMS's since ods2 v0.1.48
  (`splitDirectoryBlockAt`). Where a file goes is PLAN.md's candidate
  phase: `fil211b`'s W01 and W02 and `fil211c`'s W03 and W04 are listed
  as differing, and the D cases' file numbers are masked.
- Unconfirmed after the files probes: the mark of a last block's
  split, above 380 bytes and at 384 or below; that another block's
  mark is half its bytes; a new name that sorts just before the record
  at the mark; the size of the extent cache in extents, a deleted
  file's blocks when the cache is full, and contiguous best try; the
  rule for a new file's number after deletions.
- Unconfirmed after subtask 13: that a module with no closing traceback
  record is one that ends in an absolute psect (one fixture), and that
  MACRO's summary goes to SYS$ERROR.
- Unconfirmed after subtask 14: what VMS's DCL does for a CHMS with the
  code 1 (govax: the image exits); a delta time that is a day count
  alone; `$GETMSG` of
  `%X08000004` *(Resolved in Phase 214.)*; why `testdata/priv94`
  found a section that
  `testdata/svc211` didn't.
- Unconfirmed after the printing probes (DEVIATIONS.md's [Phase 161]
  marks): the free lines at which a flag page has two rows of the
  file's name (17 to 22) and three (37 to 40); whether a separation
  page may be 31 to 33 lines; "END OF JOB" on a form of 101 to 119
  columns; the free lines that a job's number needs (eleven or more);
  a /HEADER line's time with three blanks to share, and a name too long
  without its directory; a paragraph's moved line that ends at a cut
  word. Known to differ: `prt211b`'s J08, a job trailer page on a form
  of 80 columns and 26 lines, where VMS wrote the job's number over the
  paragraph.
- Unconfirmed after the terminal probe (subtask 18b) and the password
  probe: PWDLOCKED's status; which of PWDWEAK and PWDINDIC is first; a
  shortest username for PWDWEAK; REPLY's line feed, which VMS sent
  alone; the dialog's keys that weren't typed (DEL, a line feed, and a
  tab in the middle of a line, Ctrl/E, the arrow keys).
- Unconfirmed after subtask 15 (DEVIATIONS.md's marks have each where
  it belongs): a full mailbox gets no end of file (that a mailbox's
  CLOSE doesn't wait is confirmed since, `dcl211b`'s M11 and M12);
  REPLY/TERMINAL's `%X00050001` when it reaches a terminal; which of a pair of qualifiers counts where VMS's command
  failed for another reason (the last one typed; /FULL over /BRIEF in
  BACKUP; SHOW SYMBOL's /LOCAL and /GLOBAL), and that CONFLICT's
  segment is the first element of the DISALLOW that was given; the
  debugger grammar's CONFLICT; a system volume beside another group's
  group volume, MOUNT/SHARE's join of another job's shared volume, and
  a `/SHARE` mount beside a volume marked for dismount (the join of a
  system volume, and a marked volume against a `/SYSTEM` mount, are
  settled since, `dcl211b`'s V23 and V28); a `/` alone after a blank
  in `@` (a qualifier other than `/OUTPUT` there is settled since,
  `dcl211b`'s P11); HW_MODEL's and STS's keywords;
  F$FILE_ATTRIBUTES of another job's private volume; that a search for
  ENDSUBROUTINE sets INVCALL's status.
- Open after subtask 15: CALL of a plain label (VMS 7.1 and 7.3
  differ); and, for a debugger round, EXIT at the Ctrl/Y level of a
  debugged image and a session's Ctrl/Y during GO.
