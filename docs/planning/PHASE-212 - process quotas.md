# Phase 212 — Process quotas charged

**Status:** planned 2026-12-29, at the author's request, from PLAN.md's
candidate phase "Process quotas charged" (found by Phase 211). The
author answered the plan's questions the same day ("The author's
answers" below): run from subtask to subtask, stop at the probe's run
and the hands-on check. All eleven subtasks were done 2026-12-29, and
the author's hands-on check passed 2026-12-30 ("The author's hands-on
check" below), which finished the phase.

## Goal

A program that runs in the VAX space of govax uses up its process's
quotas as it would on VMS, gets the status VMS returns when one runs
out, and reads what is left through `$GETJPI`.

1. **Every quota reviewed.** Each quota a VMS process has is in the
   survey's table, with where VMS charges it, what govax does today, and
   what this phase does about it.
2. **The key quotas charged.** ASTLM, TQELM, BIOLM, DIOLM, BYTLM, and
   FILLM are charged where a system service or an RMS service uses the
   resource, returned where it is released, and refused with VMS's
   status when none is left. CPULM ends any process that passes it, not
   only a batch job's. A job's logical name table has its JTQUOTA.
3. **The counts reported.** `$GETJPI` answers JPI$_BIOCNT, DIOCNT,
   BYTCNT, FILCNT, and TQCNT (it answers none of them today), and
   JPI$_BYTLM is the limit as a temporary mailbox lowers it.
   F$GETJPI, LIB$GETJPI, and SHOW PROCESS/QUOTAS show the same numbers:
   SHOW PROCESS/QUOTAS shows what is left, as VMS does, where it shows
   five limits today.
4. **The differences written down.** Where govax charges otherwise than
   VMS, or not at all, `docs/VAX-VMS-INTERNALS.md` says so in a section
   of its own and DEVIATIONS.md lists it.

**Fidelity.** The author's rule for this phase (2026-12-29): the charges
need not match VMS's exactly. govax completes most requests inside the
service call, has no nonpaged pool, and runs DCL and its utilities as
Go, so a count taken at a given moment can differ. What must hold is
that a VAX program which uses a resource sees its quota go down, sees
it come back, and is refused at the limit.

## Non-goals

- **Byte-for-byte BYTCNT.** VMS charges the sizes of its own control
  blocks (IRP, UCB, WCB, message block). govax charges model sizes, the
  probe's where it gives one.
- **Quotas of Go commands.** A DCL utility that is Go (COPY, DIRECTORY,
  the compilers) opens its files without RMS services from VAX code,
  and they are not counted while it runs. That is candidate phase "Go
  commands on an image's footing". Files that outlive the command (DCL's
  OPEN, a procedure's file, SYS$OUTPUT's log) are counted: they are in
  the process's file table.
- **PGFLQUOTA with paging off.** Phase 64's rule stays: charged only
  with paging on.
- **SHRFILLM, DECnet's buffer charges, shared-memory mailboxes.** govax
  has no DECnet and no multiport memory.
- **New PQL_M keys.** The minimums stay the simh VAX's, in `quotaRules`.

## Survey (2026-12-29)

### What VMS does

Sources: *VAX/VMS Internals and Data Structures* (cited "IDS" with its
section), the VSI system services text ("Required Quota" and the
condition values of each service), and the captures in `testdata`.

Each quota has a limit and an active count. The count starts at the
limit and goes down; 0 is nothing left (IDS table 20-3). ASTLM, BIOLM,
and DIOLM are the process's (PCB). BYTLM, FILLM, PGFLQUOTA, PRCLM,
TQELM, and ENQLM are the job's (JIB), shared by its processes.

| Quota | Count | Charged by | Returned at | Status when out |
|---|---|---|---|---|
| ASTLM | PCB$W_ASTCNT | `$DCLAST`; a request with an `astadr` (`$QIO`, `$SETIMR`, `$ENQ`, `$GETJPI`/`DVI`/`SYI`/`LKI`/`QUI`, `$SNDJBC`, `$UPDSEC`, `$BRKTHRU`); an attention or out-of-band AST (IO$_SETMODE: Ctrl/C, Ctrl/Y, a mailbox's READATTN and WRTATTN); `$SETPRA` (1); `$SCHDWK` (the TQE, IDS 11.4.2) | delivery of the AST (the ACB's ACB$V_QUOTA says it was charged, IDS 7.2); `$CANTIM`, `$CANWAK`, `$CANCEL`, the attention list flushed | `SS$_EXQUOTA` (`$DCLAST`, `$QIO`, `$SETIMR`, `$SCHDWK`, `$SETPRA`, `$UPDSEC`); `SS$_EXASTLM` (`$GETDVI`, `$GETSYI`, `$GETQUI`, `$SNDJBC`); `$ENQ`'s unconfirmed |
| TQELM | JIB$W_TQCNT | `$SETIMR` (IDS 11.4.1); a temporary common event flag cluster (`$ASCEFC`) | the timer's expiry, `$CANTIM`; the cluster's last disassociation | `SS$_EXQUOTA` |
| BIOLM | PCB$W_BIOCNT | a buffered `$QIO` outstanding; `$CANCEL` on a channel with a file open | I/O completion (IDS 18.3.3.2) | `SS$_EXQUOTA` with resource wait off; else the process waits |
| DIOLM | PCB$W_DIOCNT | a direct `$QIO` outstanding; `$UPDSEC` | I/O completion (IDS 18.3.3.1) | the same |
| BYTLM | JIB$L_BYTCNT | a buffered request's system buffer, while outstanding; a temporary mailbox: `bufquo`, the UCB, and the logical name, taken from the count *and the limit* (IDS 18.5.1); `$BRKTHRU`'s message; a file's window when `$CRMPSC` extends it (IDS 16.3.1); `$GETJPI` of another process (IDS, the `$GETJPI` service) | completion; the mailbox's deletion; the file's close | `SS$_EXBYTLM` (`$CREMBX`, `$ASSIGN`, `$CRMPSC`); `SS$_EXQUOTA` (`$QIO`, `$BRKTHRU` with resource wait off) |
| FILLM | JIB$W_FILCNT | a file opened (the ACP's access function) | the file's close (deaccess) | RMS's status with `SS$_EXQUOTA` in the STV (unconfirmed) |
| ENQLM | JIB$W_ENQCNT | a lock | `$DEQ` | `SS$_EXENQLM` |
| PRCLM | JIB$W_PRCCNT | a subprocess | its deletion | `SS$_EXQUOTA` |
| PGFLQUOTA | JIB$L_PGFLCNT | a page with page file backing, when created | the page's deletion | `SS$_EXQUOTA` |
| CPULM | PHD$L_CPULIM | deductible: a subprocess's comes out of its creator's | the unused part, at its deletion | the process ended with `SS$_EXCPUTIM` |
| WSDEFAULT, WSQUOTA, WSEXTENT | the working set list | the pager | | `SS$_INSFWSL` |
| JTQUOTA | the job table's quota | a name or a table in LNM$JOB | its deletion | `SS$_EXLNMQUOTA` |
| MAXJOBS, MAXACCTJOBS, MAXDETACH | the UAF's | a login, a detached process | | a refused login, `SS$_EXPRCLM` |

**Resource wait.** A process waits for a resource it lacks (state
MWAIT, the resource in PCB$L_EFWM: RSN$_ASTWAIT, RSN$_MAILBOX, ...)
unless `$SETRWM` or `PRC$M_SSRWAIT` turned the wait off, and then the
service returns the status (IDS 10.1.3.2.3). The manual ties the wait to
`$QIO`'s BIOLM, DIOLM, and BYTLM and to `$BRKTHRU`. `$DCLAST`, `$SETIMR`,
and `$CREMBX` return their status either way.

**What the captures already show** (VMS 7.1; SHOW PROCESS/QUOTAS and
F$GETJPI of a quiet DCL process):

| Capture | Process | AST | TQ | Files | BYTLM and BYTCNT under the account's (SYSTEM's taken as 32768) |
|---|---|---|---|---|---|
| `lib59`, `pg67` | SYSTEM at the console, in a procedure | 48 of 50 | 30 of 30 | 298 of 300 | 512 |
| `uaf95` interactive | UAF95, in a procedure | 39 of 40 | 40 of 40 | 298 of 300 | 512 |
| `uaf95` batch | UAF95's batch job | 39 of 40 | 39 of 40 | 296 of 300 | 896 |
| `bat98` | SYSTEM's batch job | 49 of 50 | 29 of 30 | 298 of 300 | 512 |
| `run174` L01 | RUN/DETACHED LOGINOUT, PQL defaults | 23 of 24 | 7 of 8 | 14 of 16 | 512 |
| `run174` DETINFO | RUN/DETACHED of an image | | | | 384 |

They say four things. F$GETJPI's BYTLM equals BYTCNT in each, below the
account's value, so the standing charge comes out of the limit too, as a
temporary mailbox's does. FILCNT is one per open file (the procedure and
its output; a batch job's input and log beside them). BIOCNT and DIOCNT
stand at their limits in a quiet process. And a process at PQL_M's
minimums (`run174`'s QLOW: FILLM 2, BYTLM 1024) could not make its report
file. Why the standing charges are 384 and 512, which AST and which
timer entry a quiet DCL holds, and whether a file's window is charged to
BYTCNT are not in any capture: the probe asks.

### What govax does today

*Checked* in the code on 2026-12-29.

| Quota | Limit kept | Count | Enforced |
|---|---|---|---|
| ASTLM | `Process.ASTLimit` | derived (`remainingASTs`, `getjpi.go`): the AST queue, `$SETIMR` timers with an AST, lock requests with a completion AST to come | only by `$ENQ` and `$GETLKI` (Phase 49) |
| TQELM | `Job.Pooled.TQELM` | none | no |
| BIOLM, DIOLM | `Process.BufferedIOLimit`, `DirectIOLimit` | none (`BufferedIO` and `DirectIO` are the accounting totals) | no |
| BYTLM | `Job.Pooled.BYTLM` | none | no |
| FILLM | `Job.Pooled.FILLM` | none | no |
| ENQLM | `Job.Pooled.ENQLM` | derived (`remainingLocks`) | yes (`lockquota.go`) |
| PRCLM | `Job.SubprocessLimit` | `Job.SubprocessCount` | yes |
| PGFLQUOTA | `Job.Pooled.PGFLQUOTA` | `Job.PageFileCharged` | with paging on |
| CPULM | `Process.CPULimit`, deducted and returned | CPU time | a batch job only (`checkCPULimit`) |
| WS quotas | `Process.WS*` | the pager's | yes |
| JTQUOTA | `Job.Pooled.JTQUOTA` | `lnm`'s tables charge a quota (`lnm/quota.go`), but a job's table is made with none | no |
| MAXJOBS, MAXACCTJOBS, MAXDETACH | the login's | counted | yes (Phases 144, 174) |

**Gaps and bugs found by the survey.** Each is in scope (see the
subtasks).

1. `$GETJPI` has no JPI$_BIOCNT, DIOCNT, BYTCNT, FILCNT, or TQCNT: each
   is `SS$_BADPARAM`, and F$GETJPI refuses the keywords. VMS's F$GETJPI
   answered all five (`uaf95`).
2. SHOW PROCESS/QUOTAS shows the limit for the byte count, timer queue
   entries, open files, and both I/O limits (`showquotas.go`).
3. JPI$_ASTCNT counts ASTs that VMS does not charge. `remainingASTs`
   counts the whole queue, so DCL's Ctrl/Y AST (`QueueCLIAST`),
   `$FORCEX`'s exit AST, and a hang-up's count against the quota. It
   leaves out ASTs that VMS does charge: a pending `$QIO`'s, a mailbox's
   attention ASTs, a terminal's Ctrl/C, Ctrl/Y, and out-of-band ASTs
   (`ctrlast.go`), and `$SCHDWK`'s entries.
4. `$DCLAST` "always succeeds" (`ast.go`): a program that declares ASTs
   in a loop with ASTs disabled grows the queue without limit, inside
   one process's memory. A quota is also govax's bound on it.
5. `$SETIMR` likewise: nothing limits a process's timer queue.
6. A temporary mailbox's `bufquo` is taken from nobody, so a job can
   hold any number of mailboxes of 65,355 bytes each.
7. CPULM is recorded for every process, deducted from a creator, and
   enforced for batch jobs alone. RUN/TIME_LIMIT makes a process that
   runs on.
8. A job's logical name table has no quota, so SHOW LOGICAL/FULL writes
   no `[Quota=(3904,4096)]` (DEVIATIONS.md's Phase 184 entry) and
   LNM$JOB takes names without end.
9. `$ENQ`'s AST shortage is `SS$_EXQUOTA`, unconfirmed since Phase 49.

Twenty-two places queue an AST (`queueAST`'s callers), and each is
looked at in subtask 3. Every service that the table above names exists
in govax but `$SETPRA`, which stays out.

## Design

### Counted, not kept (Decision 1)

A count is **derived**: what is left of a quota is its limit less what
is outstanding now, counted from the objects that hold the resource (the
AST queue, the timer queue, the pending I/O requests, the open file
table, the mailboxes). `remainingASTs` and `remainingLocks` already
work so. One file, `corevms/quotause.go`, has a function per quota, and
every reader (`$GETJPI`, the checks) calls it.

The other way is VMS's: a counter decremented at the charge and
incremented at the return. It needs a matching return on every path
that ends a request: completion, `$CANCEL`, `$DASSGN`, image rundown,
`$DELPRC`, a process's failure (Phase 209's routes), a hang-up. Phase 209
showed how many such paths a program can reach. A derived count has no
return to forget: when the object goes, the charge goes.

Two things a derived count needs:

- **A mark for what was charged.** VMS charges only some ASTs
  (ACB$V_QUOTA). `astRequest` gets a `charged` flag, set by the
  services and clear for the system's own ASTs.
- **An owner for what outlives its creator.** A temporary mailbox
  charges the job that made it until it is deleted, though another
  process holds the last channel: `Mailbox` records the job and the
  amount.

PGFLQUOTA and PRCLM keep the counters they have.

**Cost.** `$QIO` is the hot path (terminal output). A job's byte count
sums over the job's processes. Subtask 6 measures PERFORMANCE.md's
terminal-output case before and after; if it moves by more than 1%, the
job caches the sum and the objects' changes invalidate it.

### One check (Decision 2)

Every service asks through one function per quota, `env.chargeAST()`,
`env.chargeTimer()`, `env.chargeIO(direct, bytes)`, `env.chargeBytes(n)`,
`env.chargeFile()`, each returning 0 or the status. A table,
`quotaCharges` (service name, quotas it uses, status when out), is the
registry the survey's table becomes, as the instruction table and the
JPI item registry are tables. A test holds it: every service in the
table is refused at its limit with the status named
(`TestQuotaChargesRegistry`).

### Resource wait (Decision 3)

`$QIO` waits when BIOLM, DIOLM, or BYTLM is short and resource wait is
on, by the path a full mailbox already uses (`ioResourceWait`,
`mbxdriver.go`): the process is MWAIT, SHOW SYSTEM names the state
RWAST, and the request is tried again when one of its own completes.
With the wait off (`$SETRWM`, `PRC$M_SSRWAIT`, IO$M_NORSWAIT) the
status is `SS$_EXQUOTA`. A request larger than the whole of BYTLM is
`SS$_EXQUOTA` at once: no wait can satisfy it. Every other service
returns its status without waiting.

### Standing charges (Decision 4)

VMS's DCL holds an AST, and a non-interactive one a timer entry; a
login's BYTLM is 512 under the account's. govax's DCL is Go and holds
neither object. A small table by job class (interactive, batch,
detached with a CLI, detached without) gives the standing charge that
the captures show, so a quiet process's SHOW PROCESS/QUOTAS agrees with
VMS's. The probe says what each is for; until it does, the table's
comment marks each number "from the captures, cause unconfirmed".

### Sizes (Decision 5)

| Charge | Model, until the probe says otherwise |
|---|---|
| a temporary mailbox | `bufquo` + 256, and the logical name's length, from BYTCNT and BYTLM |
| a buffered request outstanding | its transfer size (P2) |
| `$BRKTHRU` | the message's length, during the call |
| an open file's window | 0 until the probe shows one (the captures show none: BYTCNT equals BYTLM with two files open) |

### What counts as an open file (Decision 6)

Each entry of the job's processes' RMS file tables that is a file on a
volume, a tape, or the host: an image's `$OPEN` and `$CREATE`, DCL's
OPEN, a command procedure's file, a log that SYS$OUTPUT is, a batch
job's input and log. Not the terminal, a mailbox, or NL:. A file a
program accesses by `$QIO` (IO$_ACCESS on a channel) counts too. The
running image's own file does not (the captures' two files are the
procedure and its output while SHOW PROCESS ran: the image's file was
not a third; the probe confirms). *(The probe said otherwise: an image
of the user's holds a file, an installed one such as SHOW none, and
DCL's procedures hold one file among them. Subtask 7's log entry has
what was built.)*

## The probe (`testdata/quo212`)

One console session, SYSTEM, run by `govax probe` (Phase 178). It does
not hold the phase up: subtasks 1 to 9 work from the manuals and the
captures above, and subtask 10 applies what the probe adds. As built
(subtask 2; `testdata/quo212/README.md` has each case's question):

**QU212.MAR**, one MACRO program of cases, the foreign command `QU
case`. After each step it writes one row: the step's status, then
ASTCNT, BIOCNT, DIOCNT, BYTCNT, BYTLM, FILCNT, TQCNT, and ENQCNT.

| Case | Asks |
|---|---|
| AA | the counts at image start (the image file: FILCNT?) |
| TM | `$SETIMR`, an hour off, without and with an AST; `$CANTIM`; `$SCHDWK` twice: ASTCNT or TQCNT? `$CANWAK` |
| AS | `$DCLAST` twice with ASTs disabled; after `$SETAST` delivers them |
| MB | `$CREMBX`, temporary, `bufquo` 1000, 2000 with a logical name, the default: BYTLM and BYTCNT; a read `$QIO` with and without an AST on the empty mailbox: BIOCNT, BYTCNT, ASTCNT; `$CANCEL`; IO$M_WRTATTN set and cleared; a write with IO$M_NOW and one left waiting; `$DASSGN`; a permanent one |
| EF | `$ASCEFC`, temporary: TQCNT; `$DACEFC`; a permanent one |
| FI | `$OPEN` of one file, `$CONNECT`, a second `$OPEN`, `$CLOSE`, `$CREATE`: FILCNT and BYTCNT; `$ASSIGN` to the disk |
| LK | `$ENQW` with a blocking AST and `$ENQ` with a completion AST: ENQCNT, ASTCNT; `$DEQ` |
| TT | IO$_SETMODE with IO$M_CTRLCAST, CTRLYAST, and OUTBAND on the terminal: ASTCNT; `$CANCEL` |
| LA, LT, LW, LM, LB, LQ, LF | the limits, resource wait off (`$SETRWM`): each runs a service until it fails and writes the counts at the limit, the count of successes, and the failing status. `$DCLAST` with ASTs disabled (then `$SETIMR` with an AST, `$GETJPI` with an AST, and `$SCHDWK` with no AST left), `$SETIMR`, `$SCHDWK`, `$CREMBX`, reads of 16 and of 2000 bytes left waiting on a mailbox (BIOLM, BYTLM), `$OPEN` (the FAB's STS and STV) |
| RW | resource wait on: reads until BIOCNT is 0, then one more `$QIO`, timed. A timer's AST cancels the reads after five seconds. In a subprocess, its state shown by SHOW SYSTEM (RWAST?) |

**The DCL cases** (QU212J.COM shows F$GETJPI's counts beside their
limits, then SHOW PROCESS/QUOTAS): at the prompt (D1), after OPEN and
CLOSE of files (D2), in a procedure and one it calls (D3), with
`/OUTPUT` (D4), in a subprocess (D5), the parent's while a subprocess
runs (D6), in a detached LOGINOUT with RUN's default quotas (D7), in a
batch job in a queue of the probe's own (D9), and SHOW LOGICAL/FULL of
the job table before and after a DEFINE/JOB (DA).

**D8, the limits with small quotas**: QU212X.COM runs the limit cases
in a detached LOGINOUT that RUN gave `/AST_LIMIT=16 /QUEUE_LIMIT=6
/FILE_LIMIT=12 /BUFFER_LIMIT=8192 /IO_BUFFERED=10 /IO_DIRECT=10`, so
that each loop reaches its limit (SYSTEM's own FILLM of 300 is past
LF's 40 opens).

Left out of the plan's first list: `$GETJPI` of another process (its
BYTLM charge lasts only while the service runs, so no row could show
it), IO$_ACCESS on a channel to the disk, and limit loops for `$ASCEFC`
and `$ENQ` with an AST (TM, EF, LK, and LA answer which quota each
charges).

## Subtasks

Each ends built, vetted, tested, and committed, with this doc's log
extended.

1. **The counts in one place** (done 2026-12-29). `corevms/quotause.go`: what is
   outstanding of each quota, derived (Decision 1), with the `charged`
   mark on an AST (gap 3). `$GETJPI`'s BIOCNT, DIOCNT, BYTCNT, FILCNT,
   and TQCNT; JPI$_BYTLM less the mailboxes' charges; F$GETJPI's
   keywords; SHOW PROCESS/QUOTAS shows counts (gaps 1 and 2). Nothing
   refused yet. `TestJPIItemsRegistry` extended; the oracles' quota
   lines rechecked and their lists of differences shortened.
2. **The probe written** (done 2026-12-29). `testdata/quo212`: the program, the
   procedures, the script, the `.probe`, the README. It runs at govax in multitest
   (`TestQuo212Runs`), so the author's run needs no fixing up.
3. **ASTLM** (done 2026-12-29). `chargeAST` in each service of the table; the statuses;
   `$SCHDWK`'s entries; attention and out-of-band ASTs; the system's
   ASTs uncharged (gaps 3, 4, 9 as the manual has it).
4. **TQELM** (done 2026-12-29). `$SETIMR`, `$CANTIM`, temporary common event flag
   clusters, image rundown and deletion (gap 5).
5. **BIOLM, DIOLM, and the wait** (done 2026-12-29). Outstanding requests counted;
   `$CANCEL`'s use; the resource wait and RWAST (Decision 3).
6. **BYTLM** (done 2026-12-29). A temporary mailbox's charge to its job, limit and count
   (gap 6); a pending buffered request's; `$BRKTHRU`'s;
   `SS$_EXBYTLM`; the cost measured (Decision 1).
7. **FILLM** (done 2026-12-29). The open files of a job counted (Decision 6); `$OPEN` and
   `$CREATE` refused at the limit, DCL's OPEN with them; `run174`'s
   QLOW as VMS had it.
8. **CPULM and JTQUOTA.** (done 2026-12-29) Any process past its CPU limit ended with
   `SS$_EXCPUTIM` (gap 7). A job's table made with its JTQUOTA, and
   SHOW LOGICAL/FULL's `[Quota=(left,quota)]` (gap 8).
9. **Nothing leaks, nothing regresses.** (done 2026-12-29) Multitest's
   `TestProcessAbuseRandom209` and `TestCLIAbuseRandom210` check that
   every count is back at its standing value when an image has ended.
   A new random test, `TestQuotaRandom212`: MACRO programs that request
   at random up to and past each limit, in a multiuser system that must
   stay up, other users' counts untouched. Standing charges
   (Decision 4).
10. **The probe's answers.** (done 2026-12-29) After the author's run: `TestQuo212Oracle`
    holds govax to the capture, its known differences listed and
    checked for stale entries (Phase 211's `probe211` pattern); sizes
    and standing charges set from it.
11. **Close-out.** (done 2026-12-29; the author's hands-on check
    passed 2026-12-30) `docs/VAX-VMS-INTERNALS.md`: a section "Process
    quotas" in chapter 7 (each quota, where it is charged, the derived
    counts, the wait) with a table "Where govax differs from VMS";
    6.7 and 8's mailbox text pointing to it. DEVIATIONS.md: the open
    item taken out, Phase 26's eight "no quota" bullets and the Phase
    95, 174, and 184 bullets marked resolved, a [Phase 212] entry for
    the differences that remain. USERS-GUIDE.md's SHOW PROCESS/QUOTAS
    and F$GETJPI, HELP's lexical text, PLAN.md's summary, CLAUDE.md.
    The checklist for the author's hands-on check.

## Differences expected to remain

For subtask 11's table and DEVIATIONS.md, known before any work:

- **A charge's lifetime.** Most govax requests complete inside the
  service call, so BIOCNT, DIOCNT, and BYTCNT drop only for a request
  that pends (a terminal or mailbox read, a tape's). On VMS every
  request holds its charge until I/O completion. A disk `$QIO` never
  holds DIOLM in govax.
- **An AST's charge** lasts from the request to the delivery in both,
  but a synchronous service's AST is queued before the call returns, so
  the window is shorter.
- **Sizes** are govax's model (Decision 5), not VMS's control blocks.
- **Go utilities' files** are not counted while the command runs.
- **Standing charges** are a table (Decision 4), not objects.
- **`$GETJPI` of another process, `$CRMPSC`'s window, `$ASSIGN` of a
  network device** charge nothing.
- **PGFLQUOTA** only with paging on; **SHRFILLM** unused.
- **`$SETPRA`** does not exist in govax.

## Questions for the author's review

1. **Always on?** The plan enforces every quota for every process, with
   no configuration key to turn it off (VMS has none). A process with
   PQL defaults (RUN/DETACHED: ASTLM 24, BIOLM 18, FILLM 16, TQELM 8,
   BYTLM 8192) then lives within them. Agreed, or should a key
   (`vax.quotas.enforce`) exist for a first release?
2. **Derived counts** (Decision 1) over VMS's counters: agreed?
3. **The resource wait** (Decision 3): implement it for `$QIO`, or
   return `SS$_EXQUOTA` always and list the wait as a difference? The
   plan implements it; it is subtask 5's larger half.
4. **Standing charges** (Decision 4): copy the captures' numbers so a
   quiet process shows VMS's counts, or show the plain limits and list
   the difference?
5. **The probe.** Run it when subtask 2 is done (about fifteen minutes
   at the console, plus a batch job), or skip it and keep the model?
   The phase finishes either way.
6. **Stops.** Run from subtask to subtask with a commit each, stopping
   only for the probe's run and the hands-on check?

## The author's answers (2026-12-29)

1. Quotas are enforced always. No key.
2. Derived counts: agreed.
3. The resource wait: as planned, implemented for `$QIO`.
4. Standing charges: the captures' numbers are copied.
5. The probe: the author runs it if it gives better data. It is written
   in subtask 2 and run when ready.
6. Subtask to subtask with a commit each, as in the recent phases.

## Progress log

### 2026-12-29

- The phase planned: the survey above (the Internals book's chapters 7,
  10, 11, 18, 20; the system services text's quota paragraphs and
  condition values for every service govax has; the captures of
  `lib59`, `pg67`, `uaf95`, `bat98`, `run174`; govax's `quotas.go`,
  `job.go`, `getjpi.go`, `lockquota.go`, `ast.go`, `timers.go`,
  `qio.go`, `mailbox.go`, `eventflags.go`, `batch.go`, `lnm/quota.go`,
  `rms/ifi.go`, `dclcmd/showquotas.go`). Nine gaps found, all in scope.
  No code changed.
- The author's answers recorded (above).
- **Subtask 1** done. `corevms/quotause.go` has what is outstanding
  and what is left of ASTLM, BIOLM, DIOLM, TQELM, FILLM, and BYTLM, each
  derived: `outstandingASTs` (charged queue entries, `$SETIMR` timers
  with an AST, lock ASTs to come, pending `$QIO`s with an AST, the
  Ctrl/C and Ctrl/Y ASTs enabled), `outstandingIO` (pending requests,
  buffered or direct by `isDirectIO`), `outstandingTimers` (the job's
  `$SETIMR` entries), `outstandingFiles` (the job's processes' RMS file
  tables, `rms.FileTable.OpenFiles`: an image's files and the
  process-permanent ones, each stream once, not the terminal or a
  record device). The byte count's functions are in place and charge
  nothing until subtask 6. `astRequest.charged` is ACB$V_QUOTA:
  `queueAST` charges, and the new `queueSystemAST` doesn't (DCL's
  Ctrl/Y AST, `$FORCEX`'s and a deletion's exit), which is gap 3's
  first half. `$GETJPI` answers JPI$_BIOCNT, DIOCNT, BYTCNT, FILCNT,
  and TQCNT, and JPI$_BYTLM through `byteLimit`; F$GETJPI has the five
  keywords; SHOW PROCESS/QUOTAS shows the counts (gaps 1 and 2).
  Nothing is refused yet.
  - Tests: corevms's `TestQuotaCounts` and `TestQuotaCountsOfAJob`,
    rms's `TestOpenFiles`. At a live govax, DCL's OPEN and an `@`'s
    `/OUTPUT` file each lowered FILCNT by one.
  - Found: a command procedure's own file is not in the file table
    (DCL reads it as Go), so a procedure shows one file fewer than
    VMS's. Subtask 7 counts DCL's procedure levels.
  - The oracles' lists of differences are unchanged: a quiet govax
    process still shows its limits where VMS's DCL holds an AST and
    files of its own, which the standing charges (subtask 9) and
    subtask 7 answer.

- **Subtask 2** done. `testdata/quo212`: QU212.MAR (23 cases of one
  image), QUO212.COM, QU212J.COM, QU212X.COM, the script (28 cases),
  the `.probe`, and the README. Multitest's `TestQuo212Runs` runs it at
  govax as `govax probe` runs it at VMS (100 s, most of it the script's
  WAITs): every case passes, and `govax probe --check` loads it.
  - The dry run is the phase's "before" picture. Charged already (the
    derived counts of subtask 1): `$SETIMR` (TQ, and AST with an AST),
    `$DCLAST`, a waiting `$QIO` (BIO, and AST), Ctrl/C and Ctrl/Y ASTs,
    an open file, a lock. Charged nothing: `$SCHDWK`, a temporary
    mailbox, a waiting read's bytes, `$ASCEFC`, a blocking AST, a
    write attention AST. Refused nothing: 1,000 `$DCLAST`s, 200
    `$SETIMR`s, 64 mailboxes of 4,000 bytes, 100 waiting reads, and 40
    opens under a FILLM of 12 all succeeded, the counts stopping at 0.
    The `$QIO` past BIOLM returned at once.
  - Found while writing it: VMS wants `$ENQ`'s eleven arguments
    (`argcount.go`, seen on VMS 7.3), so the program passes them. A
    script's run in multitest needs `Options.Budget` past its WAITs
    (the default minute hung the line up in D8), and a queue file for
    the script's own START/QUEUE/MANAGER.
  - Not looked into: the detached process of D8 was charged 23 s of
    CPU for its nine images, about what the same cases took at the
    console (each `QU` run is some seconds in multitest). Subtask 6
    measures.

- **The probe run at VMS** by the author the same day (twice: the
  first run's capture was lost when the directory it was being written
  to was deleted in a cleanup here, the run still going). 28 cases, no
  failures; `testdata/quo212/vax` has the capture, the image, and the
  map, and the README's "The answers from VMS" the tables. What it
  changes in the plan:
  - `$SCHDWK` charges an AST **and** a timer queue entry: the book's
    ASTCNT and the manual's TQELM both. TQELM ran out first (30 against
    48).
  - `$GETJPI` with an AST is refused with SS$_EXASTLM, though the
    manual lists no quota for it.
  - A lock's blocking AST holds nothing while the lock is granted.
    Subtask 3 had charged one for it; taken out.
  - `$CANCEL` on a terminal channel gives back one of a Ctrl/C AST and
    a Ctrl/Y AST, `$DASSGN` the other. govax's `$CANCEL` disarmed both.
  - A temporary mailbox costs `bufquo` and about 200 bytes, rounded up
    to 64, from the limit and the count (Decision 5 had 256 and the
    name's length; the name made no difference). A waiting mailbox
    request holds no bytes, so BIOLM was the limit of the reads of
    2,000 bytes too.
  - An open file costs 192 bytes of BYTLM, limit and count (Decision
    5 had 0 until the probe).
  - `$OPEN` past FILLM is RMS$_ACC with SS$_EXQUOTA in the STV;
    `$CREMBX` past BYTLM is SS$_EXBYTLM.
  - The resource wait is real and hard: RWAST, not ended by an AST, and
    the process can't be deleted. Decision 3 stands, with the wait
    ended only by a request's completion (and, on govax, by the
    process's deletion: a process that STOP can't remove is not worth
    copying).
  - Nested procedures hold one file, not one a level (D3), so subtask 7
    counts one for a process that is in a procedure.
  - SPAWN gives the subprocess its creator's ASTLM, BIOLM, and DIOLM.
    govax gives it the defaults (24, 18, 18): a gap for subtask 9.
  - The quiet charges, for subtask 9: an interactive DCL holds 2 ASTs;
    a detached LOGINOUT and a batch job each hold 1 AST, 1 timer queue
    entry, and 128 bytes beyond their files' 192 each.
  - The job table shows no quota in SHOW LOGICAL/FULL by the command
    the probe used; subtask 8 looks at `fit184`'s capture for the form
    that does.

- **Subtask 3** done: ASTLM charged and refused.
  - `corevms/quotacharge.go`: the registry `quotaCharges` (service,
    quota, status when out) and `chargeAST(service)`, which asks
    `remainingASTs` and returns the row's status. Thirteen rows:
    `$DCLAST`, `$SETIMR`, `$SCHDWK`, `$QIO` (an `astadr`, and the
    terminal's and a mailbox's attention ASTs), `$ENQ`, `$GETLKI`,
    `$UPDSEC`, `$BRKTHRU` (SS$_EXQUOTA); `$GETDVI`, `$GETJPI`,
    `$GETSYI`, `$GETQUI`, `$SNDJBC` (SS$_EXASTLM). `$DCLAST`'s,
    `$SETIMR`'s, `$SCHDWK`'s, and `$GETJPI`'s statuses are the probe's;
    the rest are the manual's.
  - `TestQuotaChargesRegistry` holds the table and the code to each
    other: it reads the package's sources for the checks, and calls
    each service with no AST left and with one.
  - Counted now, beside subtask 1's: a mailbox's attention ASTs
    (`mailboxAttentionASTs`) and scheduled wakeups, charged to the
    process that asked (`timerRequest.requester`, `scheduledWakeups`).
  - By the probe: a lock's blocking AST is queued uncharged and a
    request with a blocking AST alone isn't checked
    (`queueUnchargedAST`); `$CANCEL` on a terminal channel cancels the
    Ctrl/C ASTs and leaves the Ctrl/Y ASTs to `$DASSGN` (which of the
    two VMS keeps is unconfirmed: the probe shows only that one of the
    two charges came back).
  - `$DCLAST` no longer "always succeeds": with ASTs disabled it stops
    at ASTLM (gap 4, `TestDclastStopsAtTheLimit`).
  - Not charged, to list among the differences: a terminal's
    out-of-band AST (govax's driver accepts the request and delivers
    none); a SYNCHRONIZE_JOB request's AST while the job runs; RMS's
    asynchronous completion ASTs and LIB$SPAWN's are charged while
    queued and never refused.

- **Subtask 4** done: TQELM charged and refused.
  - `chargeTimer(service)` and three rows of the registry, each
    SS$_EXQUOTA: `$SETIMR`, `$SCHDWK` (an entry as well as an AST, by
    the probe), and `$ASCEFC` when it creates a temporary cluster.
  - `outstandingTimers` counts the timer requests of the job's
    processes, the wakeups that its processes asked for wherever they
    wait, and the temporary clusters that the job created
    (`EventFlagCluster.creator`), each until it goes: expiry, `$CANTIM`,
    `$CANWAK`, image rundown, the cluster's last disassociation.
  - `TestQuotaChargesRegistry` runs each quota's rows (`quotaLeft`
    brings a quota to 0 or 1 left); `TestTimerChargesHeld` has what
    holds an entry, in a job of two processes, and `$SETIMR` stopping
    at the limit (gap 5).
  - Not refused: a timer that govax's own Go code queues for a process
    (DCL's WAIT, RUN's `/DELAY` wakeup). It is counted, so JPI$_TQCNT
    shows it, as VMS showed a subprocess's WAIT in its creator's count
    (the probe's D6).

- **Subtask 5** done: BIOLM and DIOLM, and the resource wait.
  - `chargeIO(req)`, asked by `queueIO` before the driver: a request
    needs one left of BIOLM (a buffered device) or DIOLM (a disk, a
    tape, the null device). A request that pends holds it
    (`outstandingIO`); one that completes inside the call held none.
  - With none left and resource wait mode on, the process waits:
    `waitOn(MWAIT, ResourceAST)`, the request not queued, `$QIO`'s XFC
    run again when the wait is over (the path a full mailbox's writer
    takes, `ioResourceWait`). SHOW SYSTEM shows RWAST, as VMS's did.
    With `$SETRWM`, PRC$M_SSRWAIT, or a mailbox request's
    IO$M_NORSWAIT: SS$_EXQUOTA, two rows of the registry.
  - **A difference kept on purpose.** On VMS nothing but a completion
    ends the wait: the probe's timer AST wasn't delivered, and STOP
    couldn't delete the process. govax delivers ASTs to the waiting
    process and deletes it when asked, so Ctrl/Y, `$FORCEX`, and STOP
    work on a program that has used up its limit. At govax the probe's
    RW case ends by its timer's AST after five seconds (`WAIT 18 status
    00000001 ticks 439 casts 1`).
  - `$CANCEL` is not charged to BIOLM (the manual's "uses BIOLM"): VMS
    cancelled forty waiting reads with BIOCNT at 0 (the probe's LB).
    `$UPDSEC`'s direct I/O completes inside the call and holds nothing.
  - `TestQIOWaitsForItsLimit`; the registry test's `ioAtLimit`. At
    govax the probe's limit cases now return VMS's statuses but LM
    (BYTLM, subtask 6) and LF (FILLM, subtask 7).

- **Subtask 6** done: BYTLM, the job's.
  - **What takes bytes** (`bytesOffLimit`, `outstandingBytes`):
    - a temporary mailbox, from the limit and the count, until it is
      deleted: `mailboxCharge`, its `bufquo` and 208 bytes rounded up to
      64, which gives each of VMS's five numbers. `Mailbox` records the
      job that created it and the amount, so the job pays though another
      process holds the last channel. A permanent mailbox charges no
      one.
    - an open file, 192 bytes from the limit and the count
      (`openFileBytes`), for each file `outstandingFiles` counts;
    - a pending read of a terminal, its P2, from the count
      (`ioRequest.bytes`). A mailbox's requests hold none, as VMS's
      didn't. *Unconfirmed:* the probe has no terminal read measured
      while it waits; the size is the plan's model.
  - **The checks** (`chargeBytes(service, n, noWait)`, three rows of
    the registry):
    - `$CREMBX` wants the charge and 256 bytes more (the book's
      "overhead in case of process deletion", 18.5.1), else
      SS$_EXBYTLM. With 32,576 bytes it makes seven mailboxes of 4,000,
      as VMS did (`TestCrembxStopsAtTheByteLimit`).
    - `$QIO` of a terminal's read or write wants its P2. Short of it the
      process waits, MWAIT for RSN$_JQUOTA, which SHOW SYSTEM names
      RWQUO (*unconfirmed*: no probe case; the book calls the resource
      "not currently used"), and the request is made again. With
      resource wait mode off, or a transfer larger than the whole
      limit, SS$_EXQUOTA.
    - `$BRKTHRU` wants its message's length, the same way.
  - **Not charged:** RMS's terminal records (Go, not `$QIO`), a
    terminal write's bytes while it is written (it completes inside
    the call), `$ASSIGN`'s and `$CRMPSC`'s SS$_EXBYTLM, `$GETJPI` of
    another process, and VMS's control blocks beyond the two measured.
    A file's 192 bytes are counted, and `$OPEN` asks for them with
    FILLM in subtask 7.
  - **The cost** (Decision 1's 1%). The check ran at every terminal
    write, and as first written it allocated (a list of the job's
    processes, a map of its files): a bare `$QIO` write went from 242
    ns to 573. A job with no subprocess now counts its own table with no
    allocation (`aloneInJob`, `rms.FileTable.CountOpenFiles`): 261 ns,
    18 more. End to end, 200,000 `$QIOW` writes of a line from a MACRO
    program take 0.63 s before and after (about 3 µs each, so the check
    is 0.6%). No cache was needed.
  - `TestByteChargesHeld`, `TestCrembxStopsAtTheByteLimit`,
    `TestQIOWaitsForBytes`; `TestQuotaCounts` has the mailbox's and the
    files' bytes.

- **Subtask 7** done: FILLM, the job's.
  - **What is a file** (`outstandingFiles`), set by VMS's counts:
    - an entry of a process's RMS file table on a volume or a tape, as
      before;
    - **the running image's file**, which Decision 6 had left out. VMS
      showed FIL 299 and 192 bytes gone in a program of the user's at a
      quiet terminal (AA), and nothing held by SHOW, an installed image
      (D3). `StartImage` marks the process (`Process.imageFile`) unless
      the image is on the known file list, and rundown clears it;
    - **one file for DCL's command procedures**, however deep: the
      procedure entry, a stream, counts while an `@` procedure runs
      (`rms.PermanentEntry.SetFile`, dclshell's `noteProcedureFile`),
      and not for a batch job's or a detached process's own input, which
      is a file already. VMS: one file at both levels of D3; three in
      D8's `@` (input, log, procedure);
    - a host file or a tape file that DCL's OPEN opened
      (`PermanentOptions.File`);
    - a file accessed on a channel, on a disk or a tape (`channel.acp`,
      `channel.tape`: IO$_ACCESS and IO$_CREATE with IO$M_ACCESS, RMS's
      user file open), Decision 6's "by `$QIO`".
  - **The check** (`chargeFile(service)`: one file left, and a file's
    192 bytes; five rows of the registry). The disk and tape drivers ask
    before they access a file on a channel, and the status is the
    request's, in the IOSB. RMS asks through `rms.Context.FileQuota`
    before it accesses a file on a volume or a tape (`fileQuota`, in
    `openFID`, `createOnVolume` before anything is made or replaced,
    the tape opens, and DCL's creates), and reports RMS$_ACC with the
    status in the STV: VMS's answer to the probe's LF. DCL's OPEN and a
    process's `/OUTPUT` file pass it (`DCLAccess.FileQuota`); `@` asks
    before the first procedure, and the image activator before a user's
    image. Messages: OPENOUT or OPENIN, `-RMS-E-ACC`, `-SYSTEM-F-EXQUOTA`
    (dclcmd's `secondaryShown` has RMS$_ACC now).
  - *Unconfirmed:* SS$_EXBYTLM in the STV for a job without the 192
    bytes; `@`'s and RUN's messages at the limit; SS$_EXQUOTA as the
    IOSB's status of an IO$_ACCESS.
  - **Not counted:** a file that a utility written in Go opens while it
    runs (the non-goal); HFSRTL's host files; the files of a process's
    start (`ppfstart.go`) are counted and not refused.
  - **`run174`'s QLOW** stays a listed difference. At FILLM 2 and BYTLM
    1024 govax's DETINFO has its image's file and its report's, 384
    bytes, and writes the report. What stopped VMS's is unknown: QLOW
    sets every quota to 1 or 0, the paging file's among them.
  - At govax the probe's file counts now equal VMS's in every case: AA,
    FI, LF (40 opens; 9 in D8's process), D2 to D9.
  - `TestFileChargesHeld` and `TestChannelFileCounts` (corevms),
    console's `TestFileLimitAtDCL`, the registry's `fileAtLimit`.

- **Subtask 8 done: CPULM and JTQUOTA.**
  - **CPULM.** `checkCPULimit` ends any current process that has used
    its limit, not a batch job's alone: SS$_EXCPUTIM its final status,
    the process deleted. Process 1 is left (a single-user govax would
    end with it). A login gives its process the account's `/CPUTIME`
    (`LoginQuotas`; AUTHORIZE kept the value and nothing used it: a gap
    of the survey's that it missed). A batch job on a queue with no
    `/CPUMAXIMUM` has the smaller of its own limit and its account's,
    and the account's when it names none or INFINITE (the DCL
    Dictionary, SUBMIT's `/CPUTIME`; `batchCPULimit`).
    *Unconfirmed:* no probe has an account with a CPU limit. VMS ends a
    process past its limit by an AST that exits each access mode in
    turn, so its exit handlers run; govax deletes the process.
  - **JTQUOTA.** `lnm.Database.SetJobTableQuota` gives a job's table
    the job's JTQUOTA once the quotas are known (a login, a detached
    process's `$CREPRC`), charging the names already there. A name past
    it is SS$_EXLNMQUOTA, lnm's rule for any table with a quota. SHOW
    LOGICAL/FULL writes `[Quota=(left,quota)]` for a table that has
    one.
  - **A name's size** was 32 + name + 8 per equivalence + its text,
    rounded to 16, a guess. It is now 24 + name + 5 per equivalence +
    its text, which fits what the captures show: 192 bytes for a
    login's three names (`[Quota=(3904,4096)]`: fit184, uaf95, mnt193),
    and 64 for each `DISK$label` of a private mount (lnm91, mnt191,
    vol148). lib57's 3792 isn't explained by it (LIB57_B, 7 and 16
    characters, would be 112 bytes if it were the only name added).
    govax's own login leaves a fourth name, a supervisor-mode
    SYS$SCRATCH, so its SYSTEM shows 3840.
  - `TestCPULimitEndsAnyProcess`, `TestLoginCPULimit`,
    `TestJobTableQuota` (corevms). mnt191's oracle still drops the
    quota from both sides, since what is left depends on each system's
    login.

- **Subtask 9 done: standing charges, leak checks, the random test.**
  - **Standing charges** (`corevms/quotastanding.go`, Decision 4). The
    captures, read together, say more than the plan knew:
    - *At a terminal, one AST for each control key enabled.* SYSTEM's
      sessions at the VAX have `CONTROL` "T,Y" (dcl50, dcl211) and
      showed 48 of ASTLM 50, in DCL and in an image (quo212's AA,
      uaf95). UAF95's, a new account whose login starts with Ctrl/Y
      alone, showed 39 of 40 (uaf95's round 3). The probe showed that
      a Ctrl/Y AST and an out-of-band AST enabled on a terminal each
      hold one. So the count is derived here too: the process's CLI is
      asked for its control keys (`CLI.ControlKeys(0, 0)`).
      quo212's D1 to D6 showed 47 at DCL level; the cases before them
      had left that session one short (the RW case's subprocess was
      still there), and no other capture has it.
    - *In a batch job and a detached LOGINOUT, one AST and one timer
      queue entry* (49 of 50 and 29 of 30 in bat98 and quo212's D9, 23
      of 24 and 7 of 8 in run174 and D7, 15 of 16 and 5 of 6 in D8, in
      DCL and in an image). They have no control keys
      (`NOCONTROL = T,Y`, bat98). A timer request with an AST would
      hold just those. A table by job class (`cliStanding`).
    - *128 bytes of BYTLM and BYTCNT while no image of the user's
      runs*: every DCL-level count, by F$GETJPI and by SHOW
      PROCESS/QUOTAS, is 128 under what the open files account for
      (D7: 8192 - 2 x 192 - 128 = 7680; D8, D9, bat98, uaf95, run174),
      and the probe's image run from the same procedure is not (D8's
      image rows: 8192 - 3 x 192 = 7616; AA). Cause unknown.
    - A process with no CLI holds nothing.
  - **SPAWN's limits.** A spawned subprocess has its creator's ASTLM,
    BIOLM, and DIOLM (D5 and D6: 50, 40, 40), where `$CREPRC`'s
    defaults are 24, 18, 18.
  - With these, govax's rows of the probe equal VMS's in D7 and D8
    whole (the limits in a detached process: 15 ASTs, 5 timer entries),
    and in D9 but for the account's BYTLM. What still differs, for
    subtask 10's oracle: the session's Ctrl/T (49 against 48) and
    SYSTEM's BYTLM (27392 against the VAX's 32768), both the
    session's, not a charge's; D1 to D6's pollution on VMS; D5's and
    D6's bytes in a subprocess; RW; the out-of-band AST.
  - **Leak checks.** `TestProcessAbuseRandom209` shows the user's
    counts (a procedure of nine F$GETJPI items, `quotaCountsProcedure`)
    before the first program and after each, and they must be equal;
    `TestCLIAbuseRandom210` before the first and after the last, since
    its programs are left interrupted in between. Neither found a
    leak, nor did 300 more programs of each (`GOVAX_ABUSE_RANDOM`).
  - **`TestQuotaRandom212`** (multitest): 24 MACRO programs, each one
    kind of request made from two short of its quota to three past it
    (`$SETIMR` with an AST and without, `$SCHDWK`, `$DCLAST` with
    delivery off, `$CREMBX`, mailbox reads with ASTs and without,
    `$OPEN`, `$ENQW`), ending by `$EXIT`, RET, or a fault with
    everything outstanding. ALICE's quotas are small. The test knows
    how many requests each quota has room for and the status of the
    next (`random212Kinds`), and each program reports both in its final
    status. A read past BIOLM with resource wait mode on waits (RWAST),
    and the user stops it with Ctrl/Y and STOP. After each program
    ALICE's counts are back, and BOB's never move. 400 more programs
    pass (`GOVAX_QUOTA_RANDOM`, `GOVAX_QUOTA_SEED`).
  - The test's first wider run found its own model wrong, not govax:
    resource wait mode is the process's, and stays off for the next
    image once a program turns it off, as the System Services manual
    says of `$SETRWM` ("until it is explicitly reenabled or until the
    process is deleted"). Each program now sets it.
  - Tests changed for the new counts: console's
    `TestShowProcessRightsAndQuotas` (the AST quota now VMS's 39, one
    difference fewer) and `TestJPIASTState_assembledProgram`;
    mode210's oracle (49 against VMS's 48, the session's Ctrl/T).
    `TestStandingCharges` (corevms); `TestSpawn_rules`' limits (console).

- **Subtask 10 done: `TestQuo212Oracle`.**
  - The probe at govax, each command's output held to VMS's capture
    line for line, through Phase 211's `probe211` (which gained
    `prepare` and `atVMS`). `TestQuo212Runs`, which only ran the probe,
    is gone: the oracle runs it.
  - **The session made the VAX's first** (`quo212Session`): SYSTEM's
    BYTLM 32768, Ctrl/T enabled, PFCDEFAULT 64. With that, the image
    cases AA, TM, AS, MB, EF, FI, LK, LA, LT, LW, LM, LB, LQ, and LF
    equal VMS's with nothing taken out: every count after every
    request, the number of requests each limit had room for, each
    status.
  - **RW's subprocess in VMS's D cases** (`quo212AtVMS`). QU212W was
    still in SYSTEM's job at the VAX when D1 to D6 ran, and its charges
    are a constant in every count there: 2 files, 2176 bytes, 1
    subprocess, 1 AST of its creator's. With them taken out of VMS's
    side, D1 to D4 equal govax's (DCL's OPEN and CLOSE, a procedure, a
    nested one, `/OUTPUT`), which holds subtask 7's rules to VMS line
    by line. D7, D8, D9, and DA match with only each system's own
    things normalized.
  - **Two fixes the oracle asked for.** SHOW PROCESS/QUOTAS's
    "Subprocess quota" is the job's count (JPI$_JOBPRCCNT), not the
    process's own: VMS's subprocess showed 8 of 10 where its own
    PRCCNT was 0 (D5). DCL's WAIT in a subprocess or a session holds a
    timer queue entry of the job's (`TimerWait`): its creator saw 29
    of 30 (D6).
  - **Listed differences**, each with its reason, stale entries
    failing: TT (the out-of-band AST, which govax accepts and doesn't
    keep), RW (govax delivers an AST to a process in RWAST), D5 (256
    bytes in a subprocess that a waiting SPAWN made: a small mailbox
    of DCL's, by its size), D6 (384 bytes of count, the creator's
    terminal read seen from its subprocess).
  - `TestWaitCommandHoldsATimerEntry` (corevms).

- **Subtask 11 done: the close-out.**
  - **VAX-VMS-INTERNALS.md**: section 7.23, "Process quotas" (a limit
    and a count, the derived counts, a table of each quota with what
    govax counts and the status at the limit, the one check a quota
    and its registry, the resource wait, what DCL holds, the CPU limit
    and the job table, where the counts appear, and the table "Where
    govax differs from VMS"); "Differences from VMS" is 7.24 now, with
    a bullet that points back. Stale text fixed: 8.3's "govax charges
    none of the VMS I/O quotas" and its one case of a resource wait,
    8.10's "No I/O quotas"; 6.7 and 7.9 point to 7.23.
  - **DEVIATIONS.md**: the candidate phase's line and the job table
    quota's line out of "Open items", a line in for the differences
    that are left; eighteen old bullets marked resolved where they were
    written (Phase 26's mailbox, `$ASCEFC`, `$GETJPI`, `$SETIMR`,
    hibernation, AST, `$GETSYI`, `$GETDVI`, terminal `$QIO`, and
    Ctrl/C entries; Phases 25, 49, 95, 98, 174, 184, and 210); a [Phase
    212] entry, first in "System services", with the known differences
    and the unconfirmed choices.
  - **HELP**: SHOW PROCESS/QUOTAS (what each amount is, the example's
    numbers), SHOW LOGICAL (the job table's quota, NOTRAN for tables
    with no names), AUTHORIZE (what each quota limits), RUN's
    `/QUEUE_LIMIT`, F$GETJPI's limit and count items. USERS-GUIDE.md's
    list of what DCL uses, and a stale remark about a RUN process's
    BYTLM taken out. PLAN.md's summary and CLAUDE.md.
  - **Three small fixes, found reading the Phase 174 oracle's listed
    differences against what is charged now** (`RUN174_DIFFS`):
    - A detached process whose creator lacks DETACH gets no more timer
      queue entries than its creator has *left*: VMS 7.1 gave 39 of a
      batch job's 40 (its DCL's one) and 28 of a session's 30 (two
      wakeups that RUN/DELAY had scheduled), where govax gave the
      limits (`CreateProcess`). The other quotas showed the creator's
      limits on VMS too. dclshell's `TestRun174Detached` holds D27's
      28 with the two wakeups scheduled, and no longer masks BYTLM,
      which is VMS's in every report since subtask 7 (the quota less
      384: the image's file and the report's).
    - A command interpreter in a process made with no terminal holds
      the batch charge, an AST and a timer queue entry, in a
      terminal's job too: LOGINOUT in a RUN subprocess of a session
      showed 23 of 24 and the job 27 of 30 (run174's L05).
      `cliCharge` asks `noTerminal` first; `TestStandingCharges`.
    - SHOW LOGICAL with no name, of tables that hold no names, writes
      `%SHOW-S-NOTRAN, no translation for logical name *` after the
      headers, as VMS 7.1's SHOW LOGICAL/JOB did in a detached
      LOGINOUT (run174's L01); not a quota, but it was in the same
      piece. console's `TestShowLogical_tableListing` and `TestLogical_jobTable`.
    The oracle's reasons for those pieces were rewritten for what
    still differs: SYSTEM's BYTLM at the VAX, the page fault cluster,
    the paging file quota that VMS's SHOW image had used, JPI$_PRI.
  - **Found and not modelled**: a job with a RUN subprocess showed 64
    bytes fewer of BYTLM on VMS, in four reports (R03, Q04, L05, T04P);
    the cause isn't known, and a waiting SPAWN's 256 doesn't fit the
    same rule. In DEVIATIONS.md's entry.

### 2026-12-30

- **The author's hands-on check passed**, all eight steps of the
  checklist below (the quiet process, a file, the job table, a
  subprocess's WAIT, the probe program by hand, the resource wait, the
  CPU limit in a multiuser login, and everyday work). Nothing to fix;
  the phase is finished.

## The author's hands-on check

**Result (2026-12-30):** the author ran all eight steps, and all eight
passed.

What the tests can't show is how it feels at a terminal. Each step has
the answer that a scratch govax gave 2026-12-29 (SYSTEM's account, a
new profile; an account's numbers differ by its limits).

1. **A quiet process.** `SHOW PROCESS/QUOTAS`: the byte count is 128
   under BYTLM (27264 of SYSTEM's 27392), the AST quota one under
   ASTLM (49 of 50), timer queue entries and open files whole. `SET
   CONTROL=T`, then `WRITE SYS$OUTPUT F$GETJPI("","ASTCNT")`: 48. `SET
   NOCONTROL=T`: 49 again.
2. **A file.** `OPEN/WRITE F1 SYS$LOGIN:X.TMP`, then `WRITE SYS$OUTPUT
   F$GETJPI("","FILCNT"), " ", F$GETJPI("","BYTCNT"), " ",
   F$GETJPI("","BYTLM")`: 299, and both byte values 192 lower (27072).
   `CLOSE F1`: 300 and 27264.
3. **The job table.** `SHOW LOGICAL/JOB/FULL`: the header ends
   `[Quota=(3840,4096)]` (or near it, by the names a login defines).
   `DEFINE/JOB` a name and look again: the first number is lower by 16
   bytes or a few times that. A loop of DEFINE/JOB with long values
   ends in `%SYSTEM-F-EXLNMQUOTA`.
4. **A subprocess's WAIT.** `SPAWN/NOWAIT/OUTPUT=NL: WAIT 00:00:20`,
   then `SHOW PROCESS/QUOTAS` at once: timer queue entries 29 of 30,
   the subprocess quota one lower, the byte count another 128 lower.
   After 20 seconds all three are back.
5. **The probe program.** Copy `testdata/quo212/qu212.mar` and
   `quo212.com` into a directory of a volume (`COPY "/host/path/qu212.mar"
   []`), `@QUO212` there, and run cases with `QU`: `QU TM` (timers: TQ
   and AST drop and come back line by line), `QU MB` (mailboxes: BYT
   and LIM drop by 1216, 2240, and 1280), `QU LT` (30 timers, then
   `0000001C`, SS$_EXQUOTA), `QU LM` (mailboxes until `00002A14`,
   SS$_EXBYTLM), `QU LA` (ASTs to the limit). Each case's last line
   shows every count back where it began.
6. **The resource wait.** `SPAWN/NOWAIT/PROCESS=QU212W/OUTPUT=QU212W.LOG
   QU RW`, `WAIT 00:00:02`, `SHOW SYSTEM`: QU212W is in state `RWAST`.
   Ten seconds later `TYPE QU212W.LOG` shows its three lines (its own
   timer AST ended the wait, which VMS's couldn't: the listed
   difference), and the process is gone.
7. **The CPU limit**, in a multiuser system: `MCR AUTHORIZE MODIFY
   user/CPUTIME=0:00:10`, log in as that user over SSH or the web
   terminal, `SHOW PROCESS/QUOTAS` (the CPU limit shown), and run a
   loop (`$ L: GOTO L` in a procedure). After ten seconds of CPU time
   the session ends. `MODIFY user/CPUTIME=0` afterwards.
8. **Everyday work is unchanged**: compile, link, and run something
   with files open (FCALC, EDIT/EDT, a BACKUP), a batch job (its log's
   SHOW PROCESS/QUOTAS: one timer queue entry and one AST in use), a
   SPAWN and ATTACH, MOUNT and DISMOUNT. Nothing should be refused for
   a quota at an account's default limits; a `%SYSTEM-F-EXQUOTA` or a
   process stuck in `RWAST` or `RWQUO` there is a bug to report.

## Where things stand

All eleven subtasks are done (2026-12-29), the probe was run at VMS,
and the author's hands-on check passed (2026-12-30): the phase is
finished.

Open after the phase, each in DEVIATIONS.md's Phase 212 entry:

- **Known differences**: a process in RWAST or RWQUO takes ASTs and
  can be deleted; a request that completes inside its service holds no
  charge; the out-of-band AST (accepted, not kept); a waiting SPAWN's
  256 bytes, DCL's terminal read's 384, a RUN subprocess's 64; a Go
  utility's files and HFSRTL's host files uncounted; a process at its
  CPU limit deleted without its exit handlers, and process 1 exempt.
- **Unconfirmed**, for a probe some day: RWQUO's name; a terminal
  read's bytes; `$ENQ`'s status with no AST left, and an armed
  blocking AST; SS$_EXBYTLM in an `$OPEN`'s STV and IO$_ACCESS's
  status at FILLM; `@`'s and RUN's messages at FILLM; which enables a
  `$CANCEL` keeps; an account's CPU limit at login; a logical name's
  size (lib57's 3792 doesn't fit); the rule for a detached process's
  timer queue entries; why run174's QLOW couldn't write its report.
- **The causes of what DCL holds** but the control keys' ASTs: the
  batch charge's AST and timer, the 128 bytes.
