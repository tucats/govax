# Phase 211 — A deviations round

**Status:** planned 2026-12-28, at the author's request, from a reading of
all of `docs/DEVIATIONS.md` against the code. No subtask is started. The
questions for the author are at "Questions for the author" below.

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
  No probe would change them. (Question 4 asks whether they should move
  to a part of their own.)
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
6. **The first two probes need no second user.** The MACRO fixtures and
   the services program run as SYSTEM. The other three are planned only
   after those two are in (subtask 13).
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

## Questions for the author

1. **Pace.** Stop for review after each subtask, or run from subtask to
   subtask with a commit each, and stop only at the probes' runs and the
   phase's end? The recent phases ran through.
2. **The probes' runs.** Subtasks 11 and 12 each end with a run at the
   simh VAX, which is yours. Both can be written before either is run,
   so that one sitting does both. Is that the order you want?
3. **DISALLOW (subtask 4)** changes the message of every refused
   combination in govax, about 56 places in tests, documents, and help.
   VMS's form names one of the two elements (` \SYSTEM\`). Which one it
   names for each DISALLOW clause is known from one case; the others
   follow it, unconfirmed. Acceptable, or wait for the DCL probe?
4. **By-design entries.** Many entries are "kept, govax's own design".
   At the close-out, should DEVIATIONS.md gain two parts, the open
   entries first and the kept ones after, so that the open list is what
   a reader sees?
5. **The later probes (subtasks 14 to 16)** are held until subtask 13's
   review. Say now if any of the three should be dropped or moved up.

## Subtasks

1. **The cleanup.** Every entry in the survey's "Stale entries" table,
   and each bullet of the [Phase 26] entries: checked against the code,
   held by a test, marked or moved (Decisions 2 and 3). The two `$GETJPI`
   account items answered by code ([Phase 95]). The baseline figures
   taken again.
2. **The lexical functions against the DCL Dictionary.** Each choice in
   "[Phase 50] Lexical functions: choices without the DCL Dictionary"
   and in [Phase 51]'s lexical entry, read against the 7.3-1 Dictionary:
   confirmed, fixed, or left for the DCL probe with the reason.
3. **The new PSL of an exception.** The architecture manual's exception
   sequence read in full (the May 1982 text, and the 1987 manual for the
   fields); `cpu.HandleFault` changed to give an exception's handler the
   canonical PSL; a test for each field; the microkernel's handlers and
   the condition oracles rechecked (Decision 8 if they object).
4. **DISALLOW's refusal as VMS words it**: `%DCL-W-CONFLICT` with its
   segment, `CLI$_CONFLICT`'s status, for every DISALLOW in the
   grammars. Tests, USERS-GUIDE.md, and help updated.
5. **DCL's OPEN of a mailbox**: OPEN, READ, WRITE, and CLOSE on a
   mailbox as a record device, over `rms/recdevice.go`. What READ does
   at an empty mailbox is asked in the DCL probe if no manual says.
6. **Printers.** A Go utility's `/OUTPUT` to a printer; the trailer
   page's Qualifiers line as P63 has it.
7. **`COPY SYS$INPUT file` in a procedure.**
8. **A login's working set** raised to PQL_M's minimums, as `$CREPRC`
   raises a quota below them. The tests and documents that show a
   login's working set updated.
9. **A second volume with a mounted label**, refused as VMS refuses it.
10. **NULs before a prompt**: three before a recalled prompt, CR LF and
    eight before `DBG> `. The oracles that mask them unmasked.
11. **The MACRO fixtures probe**, `testdata/mar211`: about ten small
    sources, each asking one rule of the survey's list; the procedure
    that assembles them and writes each object's ANALYZE/OBJECT report.
    Written, run by the author, held by an oracle in `internal/asm`,
    govax fixed where it differs.
12. **The services probe**, `testdata/svc211`: one MACRO program of
    numbered cases and a procedure around it, asking the survey's
    services list. Written, run by the author, held by a multitest
    oracle, govax fixed where it differs.
13. **Review.** What the two probes settled, what they left, and whether
    the three later probes go ahead (Question 5).
14. **The DCL probe**, `testdata/dcl211` (held until subtask 13).
15. **The files probe**, `testdata/fil211` (held until subtask 13).
16. **The terminal bytes probe**, `testdata/tty211` (held until subtask
    13).
17. **The close-out**: DEVIATIONS.md's figures, Question 4's two parts if
    accepted, PLAN.md's summary, CLAUDE.md, and the documents that the
    fixes touched.

## Tests

Each fix has a test in the package that it changes, and each probe an
oracle that lists its known differences with their reasons and fails
when a listed difference comes to match. The full suite runs before the
close-out; a test that fails there and passes alone goes in
FLAKY-TESTS.md.

## Documents updated

To be filled in as subtasks finish. Expected: DEVIATIONS.md and
DEVIATIONS-RESOLVED.md in every subtask; USERS-GUIDE.md and the help
library for subtasks 4 to 9; VAX-VMS-INTERNALS.md for subtask 3, if it
describes an exception's new PSL, and for subtask 8.

## Progress log

- **2026-12-28.** The phase planned. DEVIATIONS.md read whole (4,864
  lines, 140 entries) and the stale candidates checked against the code;
  this doc written, with the four candidate phases added to PLAN.md.

## Where things stand

- Planned; no subtask started. The author's answers to the five
  questions come first.
