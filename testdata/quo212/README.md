# The Phase 212 quota probe: what VMS charges against a process's quotas

This probe is subtask 2 of `docs/planning/PHASE-212 - process
quotas.md`. Phase 212 makes govax charge a process's quotas where a
system service uses the resource, and refuse the service when the quota
is used up. The manuals and the *Internals* book name the quota for
most services, but not the amounts, and they disagree on a few. QU212,
one MACRO-32 program of cases, asks VMS 7.1 on the author's simh VAX.
It shows the process's counts, as `$GETJPI` returns them, after each
step.

govax does not have to match every number (the phase doc's "Non-goals").
The probe settles which quota a service charges, which status it
returns at the limit, and what a quiet DCL process holds.

| File | Contents |
| ---- | -------- |
| `quo212.probe` | The probe: its script, the files that it sends, the files that it brings back (QU212.EXE, QU212.MAP), and its capture |
| `quo212.script` | The cases, in the script language. S00 runs QUO212.COM, then there is a case for each run |
| `quo212.com` | The setup on VMS, run by S00 in the probe's directory: the terminal, the symbol `ST`, QU212 assembled and linked, the foreign command `QU`, QU212.DAT, the symbols `JQ1` to `JQ3`, and the system logical name `QU212_DIR` |
| `qu212j.com` | The counts of a DCL process, each with its limit, and SHOW PROCESS/QUOTAS. The script runs it as a procedure, in a subprocess, in a detached process, and as a batch job |
| `qu212x.com` | The limit cases, for a detached process that RUN gives small quotas |
| `qu212.mar` | QU212, the probe program: a foreign command, `QU case`. Its opening comment lists the cases and the lines of its output |
| `vax/quo212.capture` | The VMS session, the capture that `govax probe` writes |
| `vax/qu212.exe`, `vax/qu212.map` | The image of QU212 that the VMS linker made, and its full map |

## The lines of a case

QU212 writes one line for each step:

    SETIMR AST: st 00000001 AST 49 BIO 40 DIO 40 BYT 27392 LIM 27392 FIL 300 TQ 28 ENQ 200

The line holds the step's name, the status that its service returned,
and the values of `JPI$_ASTCNT`, `BIOCNT`, `DIOCNT`, `BYTCNT`, `BYTLM`,
`FILCNT`, `TQCNT`, and `ENQCNT` after the step. A count is the amount
of the quota that remains, so a charge shows as a smaller number than
on the line before. `ST`, after each run, shows `$STATUS`.

## The questions

The first group shows what each step charges.

| Case | Question |
| ---- | -------- |
| AA | The counts when an image starts, to compare with the counts at DCL's prompt (D1) |
| TM | `$SETIMR` without an AST and with one: does each charge TQELM, and does the second charge ASTLM too? `$CANTIM` of each. `$SCHDWK` twice: the *Internals* book says that a scheduled wakeup charges ASTLM, and the system services manual says TQELM. `$CANWAK` |
| AS | `$DCLAST` twice while ASTs are disabled, then ASTs enabled: one of ASTLM for each, returned at delivery |
| MB | A temporary mailbox with a buffer quota of 1000, one of 2000 with a logical name, and one with the default: what each takes from BYTCNT, and from BYTLM. A read left waiting with an AST and one without: BIOLM, ASTLM, and bytes. `$CANCEL`. A write attention AST set and cleared. A message written with IO$M_NOW, and a write left waiting. `$DASSGN` of each mailbox: is everything returned? A permanent mailbox, which should charge nothing |
| EF | `$ASCEFC` of a temporary common event flag cluster (the book says that it charges TQELM) and of a permanent one |
| FI | `$OPEN`, `$CONNECT`, a second `$OPEN` of the same file, the `$CLOSE`s, a `$CREATE`, and `$ASSIGN` of a channel to the disk: FILLM for each open file, and what an open file takes from BYTCNT |
| LK | `$ENQW` with a blocking AST, and `$ENQ` with a completion AST: ENQLM, and ASTLM while a blocking AST is armed |
| TT | The terminal's Ctrl/C AST, Ctrl/Y AST, and out-of-band AST enabled: does each hold one of ASTLM until `$CANCEL`? |

The second group runs a service until VMS refuses it. Resource wait
mode is disabled first (`$SETRWM`), so that the service returns a
status. Each case releases what it holds before it writes anything.
Its lines are the counts at the limit, the number of calls that
succeeded with the status of the call that failed, and the counts
afterward.

| Case | Question |
| ---- | -------- |
| LA | `$DCLAST` with ASTs disabled, to the limit: the status (SS$_EXQUOTA?), and whether ASTCNT reaches 0. Then, with no AST left: the statuses of `$SETIMR` with an AST, `$GETJPI` with an AST (SS$_EXASTLM?), and `$SCHDWK` |
| LT | `$SETIMR` without an AST, to the limit of TQELM |
| LW | `$SCHDWK`, to its limit: which count goes down? |
| LM | `$CREMBX`, a buffer quota of 4000 each: SS$_EXBYTLM, or SS$_EXQUOTA? |
| LB | Reads of 16 bytes left waiting on a mailbox: BIOLM is the limit |
| LQ | Reads of 2000 bytes left waiting: BYTLM is the limit, if a waiting read holds its buffer's bytes |
| LF | `$OPEN` of one file, at most 40 times. With SYSTEM's FILLM of 300, none fails. In the detached process of D8, with a FILLM of 12, one does: the status in the FAB's STS and STV |
| RW | Resource wait mode enabled. Reads are left waiting until BIOCNT is 0, then one more `$QIO` is queued. A timer's AST cancels the reads after 5 seconds. The line shows how long the last `$QIO` took: about 500 ticks if the process waited for the quota, none if the service returned a status. The case runs in a subprocess, and SHOW SYSTEM, 2 seconds in, shows the subprocess's state (RWAST, if it waits) |

The last group shows the counts of DCL processes, by the `F$GETJPI`
lexical function and SHOW PROCESS/QUOTAS.

| Case | Question |
| ---- | -------- |
| D1 | The counts at DCL's prompt |
| D2 | DCL's OPEN of a file, of a second, and the CLOSEs: FILLM, and bytes |
| D3 | In a command procedure, and in one that it calls: does each level hold an open file? |
| D4 | In a procedure whose output is a file |
| D5 | In a subprocess: which counts are the job's, shared with its parent? |
| D6 | The parent's counts while a subprocess runs (PRCCNT, and what the subprocess's files and mailbox cost the job) |
| D7 | In a detached process that runs LOGINOUT, with RUN's default quotas |
| D8 | The limit cases in a detached process with small quotas: ASTLM 16, TQELM 6, FILLM 12, BYTLM 8192, BIOLM 10, DIOLM 10. With these, every limit case reaches its limit |
| D9 | In a batch job |
| DA | The quota of the job logical name table, as SHOW LOGICAL/FULL shows it, before and after a name is defined in the table |
| Z99 | The cleanup, and the session continues |

## What the run changes on the VAX

- The exchange volume, which govax builds for the run and deletes once
  the files are back, is mounted `/SYSTEM` as DUA1: and dismounted at
  the end. The probe's directory on it, `[QUO212]`, receives the
  object, the image, its map, QU212.DAT, QU212F.TMP, and the logs of
  the subprocesses, the detached processes, and the batch job.
- The process's symbols `ST`, `QU`, `JQ1`, `JQ2`, and `JQ3`, and its
  terminal's width, 132, until it logs out.
- The system logical name `QU212_DIR`, which Z99 deassigns.
- The queue manager is started if it is not running, and its database
  is created if there is none. A batch queue, `QUO212`, is created for
  the run and deleted in Z99.
- Subprocesses `QU212W` and `QU212H`, and detached processes `QU212D`
  and `QU212X`. Each ends by itself; the script stops `QU212W` in case
  it waits.

Nothing on the system disk changes but the queue database. The program
needs no privilege that SYSTEM doesn't have (TMPMBX for the mailboxes,
PRMMBX and PRMCEB for the permanent mailbox and cluster, DETACH for the
detached processes).

**If a limit case stalls.** Every limit case disables resource wait
mode, so a service at its limit returns a status. If one waits anyway,
the script's timeout types Ctrl/Y and continues with the next case.

## Running it

From the repository root, through your simh connection:

    go run ./cmd/govax probe --connection simh testdata/quo212

govax asks for SYSTEM's password, builds the exchange volume, boots,
runs the cases, shuts down, and brings back QU212.EXE and QU212.MAP
into `vax/`. The session is `vax/quo212.capture`. `govax probe --check
testdata/quo212` loads everything without running anything. Through
the built-in `manual` connection, you start and leave VMS yourself, as
`testdata/exit175/README.md` describes.

The run takes about five minutes. The waits of the cases RW and D6 to
D8 take two of them.

## The answers from VMS (2026-12-29)

The author ran the probe on the simh VAX (VMS 7.1): 28 cases, no
failures. SYSTEM's limits there are ASTLM 50, BIOLM 40, DIOLM 40, BYTLM
32768, FILLM 300, TQELM 30, and ENQLM 200.

**What each step charges.**

| Step | AST | TQ | BIO | Files | BYTCNT and BYTLM |
| ---- | --- | -- | --- | ----- | ---------------- |
| `$SETIMR` | | 1 | | | |
| `$SETIMR` with an AST | 1 | 1 | | | |
| `$SCHDWK` | 1 | 1 | | | |
| `$DCLAST` | 1, until delivery | | | | |
| `$CREMBX`, temporary, `bufquo` 16 | | | | | 256 from each |
| the same, `bufquo` 1000 | | | | | 1216 |
| the same, the default `bufquo` (1056) | | | | | 1280 |
| the same, `bufquo` 2000, with a logical name or without | | | | | 2240 |
| the same, `bufquo` 4000 | | | | | 4224 |
| `$CREMBX`, permanent | | | | | none |
| a read or a write left waiting on a mailbox | 1 with an AST | | 1 | | none |
| a mailbox's write attention AST | 1, until cancelled | | | | |
| `$ASCEFC`, temporary | | 1, until `$DACEFC` | | | |
| `$ASCEFC`, permanent | | none | | | |
| `$OPEN` or `$CREATE` of a file | | | | 1 | 192 from each |
| `$CONNECT`; `$ASSIGN` to the disk | | | | none | none |
| a lock with a blocking AST, granted | none | | | | |
| a lock with a completion AST | none after delivery | | | | |
| a Ctrl/C AST, a Ctrl/Y AST, an out-of-band AST | 1 each | | | | |

A mailbox's charge fits `bufquo` plus about 200 bytes, rounded up to a
multiple of 64. It comes out of the limit as well as the count, and so
does an open file's 192 bytes, so `JPI$_BYTLM` equals `JPI$_BYTCNT` in
every row. `$DASSGN` of a temporary mailbox returns its charge, and
`$CLOSE` a file's.

`$CANCEL` on the terminal channel returned one of the two ASTs that the
Ctrl/C and the Ctrl/Y requests held. `$DASSGN` returned the other.

**The statuses at the limit**, with resource wait mode disabled:

| Service | Limit | Status |
| ------- | ----- | ------ |
| `$DCLAST` | ASTLM (ASTCNT reached 0) | SS$_EXQUOTA |
| `$SETIMR` with an AST, no AST left | ASTLM | SS$_EXQUOTA |
| `$GETJPI` with an AST, no AST left | ASTLM | SS$_EXASTLM |
| `$SCHDWK`, no AST left | ASTLM | SS$_EXQUOTA |
| `$SETIMR` | TQELM | SS$_EXQUOTA |
| `$SCHDWK` | TQELM, reached before ASTLM | SS$_EXQUOTA |
| `$CREMBX` | BYTLM | SS$_EXBYTLM |
| `$QIO`, a read left waiting | BIOLM, for reads of 16 bytes and of 2000 | SS$_EXQUOTA |
| `$OPEN` | FILLM | RMS$_ACC, with SS$_EXQUOTA in the STV |

**Resource wait.** With resource wait mode enabled, the `$QIO` past
BIOLM put the subprocess in the state RWAST, as SHOW SYSTEM showed. The
timer's AST did not end the wait, and STOP could not delete the
process: it was still there, with its files open, when the probe
dismounted the volume. Its log is empty, so the case has no line of its
own. A process in this state on VMS leaves it only when one of its
requests completes.

**The DCL processes.** The counts at DCL's prompt in D1 and the cases
after it include what the stuck subprocess held (its image, its log,
and its mailbox), so the quiet values come from the differences:

| Process | AST | TQ | Files | Bytes below the account's BYTLM |
| ------- | --- | -- | ----- | ------------------------------- |
| An image at the terminal (AA) | 48 of 50 | 30 of 30 | 299 of 300, the image | 192, the image |
| A command procedure | | | 1 more | 192 more |
| A procedure that calls itself (D3) | | | no more than one level's | |
| A procedure with `/OUTPUT=file` | | | 1 more | 192 more |
| A subprocess (D5) | 48 of 50, the creator's limits | the job's | the job's | the job's |
| A detached LOGINOUT (D7) | 23 of 24 | 7 of 8 | 14 of 16 | 512 |
| A batch job (D9) | 49 of 50 | 29 of 30 | 298 of 300 | 512 |

OPEN and CLOSE in DCL charge as `$OPEN` and `$CLOSE` do. A subprocess
that SPAWN creates has its creator's ASTLM, BIOLM, and DIOLM (50, 40,
40), not the defaults. While a subprocess waited in DCL's WAIT, its
creator showed one timer queue entry fewer: the entry is the job's.

**The job table.** SHOW LOGICAL/FULL of the job table in
LNM$SYSTEM_DIRECTORY shows no quota, before or after a name is defined
(DA).

**SYNCHRONIZE** in D9 answered `%JBC-E-NOSUCHENT`: the job had finished
before the command ran. The log is complete.

## The tests

multitest's `TestQuo212Oracle` runs the probe at govax, as `govax
probe` runs it at VMS, and compares each command's output with the
capture in `vax/`, line for line.

Before the probe runs, the test makes govax's session the VAX's
(`quo212Session`): SYSTEM's BYTLM of 32768, Ctrl/T enabled as well as
Ctrl/Y (DCL holds an AST for each), and a PFCDEFAULT of 64.

Two things are taken out of the comparison:

- What is each system's own (`quo212Normalize`): times, process
  identifications, the node, the paging file quota, a detached
  process's accounting, and the commands that govax's batch job echoes
  in its log (the VAX's login turns verification off).
- What RW left in the VAX's session (`quo212AtVMS`). VMS could not
  delete RW's subprocess, QU212W, which was still in SYSTEM's job when
  D1 to D6 ran. Its charges are the same in every count of those cases:
  two open files, 2176 bytes, a subprocess, and one AST of its
  creator's. The test takes them out of VMS's counts.

The cases that still differ are listed with their reasons
(`quo212Differences`): TT (the out-of-band AST), RW (govax delivers an
AST to a process in RWAST), D5 (256 bytes in a subprocess that a
waiting SPAWN made), and D6 (384 bytes of the creator's terminal read,
seen from its subprocess). A case of the list that comes to match
fails the test.
