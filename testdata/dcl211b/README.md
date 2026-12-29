# The Phase 211 DCL probe, second round

This probe is subtask 17a of `docs/planning/PHASE-211 - deviations
round.md`. The first round, `testdata/dcl211`, answered most of what
`docs/DEVIATIONS.md` listed under DCL. It left some choices unconfirmed:
commands that VMS refused for another reason before the question was
reached, cases that began in the wrong state, and questions that its
answers raised. This round asks them of VMS 7.1 on the author's simh
VAX, at one console.

| File | What it holds |
| ---- | ------------- |
| `dcl211b.probe` | The probe: its script, the files it sends, the two blank disks it makes for DUA2: and DUA3:, its capture |
| `dcl211b.script` | The cases, in the script language |
| `dcl211b.com` | The VMS side's setup, run by S00 in the probe's directory: the terminal, the symbol `ST` (SHOW SYMBOL $STATUS), D211 assembled and linked, and the foreign command `D2` |
| `d211.mar` | D211, the first round's program, unchanged: `D2 C` creates the permanent mailbox `D211_MBX`, and `D2 D` marks it for deletion |
| `d211bp.com` | P11: a procedure that shows its parameters |
| `d211bl1.com`, `d211bl2.com`, `d211bl3.com` | L21 to L24: an ENDSUBROUTINE with no SUBROUTINE, and a SUBROUTINE with no ENDSUBROUTINE |
| `d211bi.com` | I11: IF with something other than THEN after its expression |
| `d211bj.com` | Q02: the batch job that is held and released. It never runs |
| `d211bmr.com` | M12 and M14: the mailbox's reader, run in a subprocess |
| `d211bu.com` | The two disks dismounted, each as many times as it was mounted |
| `vax/dcl211b-1.capture` | VMS's session of 2026-12-29, S00 to M13, where the run was ended ("The run at the VAX") |
| `vax/dcl211b.capture` | VMS's session of the cases that were left, the capture `govax probe` writes |

## What the cases ask

| Case | Question | What the first round left |
| ---- | -------- | ------------------------- |
| S00 | The starting point: D211 built, the queue manager's state, the two drives | |
| P11 | `@file /NOSUCH`, `@file/NOSUCH`, `@file X /OUTPUT=F`, `@file X/OUTPUT=F`, and `@file /OUTPUT=F /NOSUCH`: is a qualifier that follows a blank and isn't `/OUTPUT` a parameter? Does `/OUTPUT` count after a parameter? | P02 showed that `/OUTPUT` counts after a blank |
| L21, L22 | An ENDSUBROUTINE with no SUBROUTINE, after a command that succeeded and after one that failed: the message, whether the procedure goes on, and `$STATUS` | L11 ended before it reached its stray ENDSUBROUTINE |
| L23, L24 | A SUBROUTINE with no ENDSUBROUTINE, reached line by line, with `$STATUS` a success before the procedure and then a failure: is the final `%X10038942` the search's own? | L12's final status was also the status before it |
| I11 | `IF 1 SYMBOL THEN`, `IF SYMBOL SYMBOL THEN`, `IF 0 SYMBOL THEN`, `IF 1 "TEXT" THEN`, `IF 1 2 THEN`: what DCL says when a defined symbol, a string, or a number stands where THEN belongs | L05 asked only an undefined name (UNDSYM) |
| R11 | REPLY/TERMINAL to the terminal that the command is typed at: what the terminal shows, and `$STATUS` | S03 reached no terminal |
| Q01 | LIBRARY/INSERT/REPLACE and /REPLACE/INSERT of a module that the library has: which one counts? | C13 had no library |
| Q02 | SET ENTRY/HOLD/RELEASE and /RELEASE/HOLD of a held job and of a released one | C15 had no job |
| Q03 | BACKUP/LIST/FULL/BRIEF and /BRIEF/FULL of a save set | C16 had no save set |
| Q04 | SHOW SYMBOL and DELETE/SYMBOL with /LOCAL/GLOBAL and /GLOBAL/LOCAL, of a name that is a local and a global symbol | C09's symbol was only global |
| K01, K02 | OPEN/APPEND/WRITE and STOP/QUEUE/RESET/NEXT: the two pairs that VMS refused, in the other order. Does `%DCL-W-CONFLICT` name the same element? | C14 and C17 |
| K03 to K27 | Twenty-five more combinations that the DCL Dictionary calls incompatible, in the shapes that the first round didn't ask: a pair in both orders (DUMP's /BLOCKS and /RECORDS, DIRECTORY's /CREATED and /MODIFIED), three or four of a set (DUMP's radixes and sizes, DIRECTORY's four dates), one qualifier against several (DIRECTORY/COLUMNS, DUMP/ALLOCATED, DUMP/PRINTER), a negated qualifier and a qualifier with a value (INITIALIZE/QUEUE, DEFINE/KEY, MOUNT/FOREIGN, MOUNT/GROUP/OVERRIDE), and a qualifier against a parameter (DEALLOCATE/ALL, DELETE/KEY/ALL, DELETE/SYMBOL/ALL, ATTACH/IDENTIFICATION). Which does VMS refuse, and which element does the message name? | Decision 10: one rule for CONFLICT's segment |
| K99 | What the commands that VMS allowed left: a key, a symbol, a queue, a file, a mounted disk | |
| M11 | A mailbox opened to write and closed, with no reader: does CLOSE wait? | M01's reader was always there |
| M12 | The reader that comes later: does it read an end of file first? | |
| M13 | Two records written with no reader: does WRITE wait? Run at govax only since VMS answered it ("The run at the VAX") | |
| M14 | The reader that comes later, and the mailbox deleted | |
| V20 | The two disks initialized with one label, D211TWIN | |
| V21 to V27 | The two mounted in the seven pairs that the first round didn't ask or spoiled: two private volumes; `/SHARE` then `/SYSTEM`, and the reverse; `/SHARE` then `/GROUP`; `/GROUP` then `/NOSHARE`; `/NOSHARE` then `/SHARE`, and then `/GROUP`. Each case ends with both drives dismounted as many times as they were mounted | V04, V11, and V12 began with a volume still mounted |
| V28 | A system volume with a file open: DISMOUNT, DISMOUNT/OVERRIDE=CHECKS, the drive's state, and its `DISK$` name. Then a second volume of its label mounted `/SYSTEM`, and the marked volume mounted again | [Phase 148], a volume marked for dismount |
| X21 | F$FILE_ATTRIBUTES, F$SEARCH, and F$PARSE of a file on a drive whose volume isn't mounted | X05 asked a device that isn't there |
| Z99 | The disks unloaded, and F$FILE_ATTRIBUTES of a file on a drive with no disk | |

**Not asked here.** A group volume of another UIC group needs two
users. The debugger's CONFLICT needs a debugger round. HW_MODEL's and
STS's keywords are in no manual.

## What the run changes on the VAX

- The exchange volume, which govax builds for the run and deletes once
  the capture is back, is mounted `/SYSTEM` as DUA1: and dismounted at
  the end. The probe's directory on it, `[DCL211B]`, gets D211's object
  and image and the cases' files.
- **DUA2: and DUA3: are loaded with the run's own disks**, two blank
  files of 2400 blocks that govax makes and deletes. The connection's
  DISK_LOAD puts them in simh's RQ2 and RQ3 as RX33s, so whatever was
  attached there is detached; nothing of yours is written. V20
  initializes both with the label D211TWIN, the V cases mount and
  dismount them, and Z99 unloads them. If VMS allows K21 or K22, DUA2:
  is mounted foreign until K99 dismounts it.
- A batch queue, `D211B$Q`, from Q02's start to its end. It is never
  started, so its one job never runs; Q02 deletes the job and the
  queue. If VMS allows K17, K18, or K19, a queue `D211B$KQ` is made,
  and K99 deletes it. The queue manager must be running, as it was for
  the first round; S00 shows its state.
- A permanent mailbox, `D211_MBX` in the system's logical name table,
  from M11's start to M14's end, when `D2 D` deletes it. If a case
  fails halfway, the mailbox stays until the system shuts down, at the
  run's end.
- A subprocess, `D211BRDR`, for M12 and again for M14. Each ends by
  itself or is stopped.
- R11 writes two REPLY messages at the console, the second with a
  bell.
- The process's symbols `ST` and `D2`, its terminal's width, 132, and,
  if VMS allows K20, a definition of the key PF4, until it logs out.
  If VMS allows K26, the process's local symbols are deleted; the
  script uses none.

Nothing on the system disk changes, and SYSTEM's own privileges are
enough.

## Running it

From the repository root, through your simh connection:

    go run ./cmd/govax probe --connection simh testdata/dcl211b

govax asks SYSTEM's password, builds the exchange volume and the two
disks, boots, runs the cases, shuts down, and brings back the session
as `vax/dcl211b.capture`. `govax probe --check testdata/dcl211b` loads
it all without running anything.

The run takes about fifteen minutes: fifty-four cases at VMS, among
them twenty-one mounts. A case that ends "recovered" is an answer too.
It is one of four that Phase 211 asks for at its second sitting, with
`testdata/fil211`, `testdata/tty211`, and `testdata/prt211`.

## The run at the VAX (2026-12-29)

The first run stopped at M13. `WRITE MW "ONE"`, to a mailbox that no
process was reading, never came back. The case's recovery typed Ctrl/Y,
and the terminal echoed Interrupt, but DCL didn't prompt: not then, and
not for the twelve Ctrl/Ys that the author typed after the script
handed over the keyboard. The VAX permits one login, so nothing could
read the mailbox, and the author ended the run. Its capture, S00 to
M13, is `vax/dcl211b-1.capture`. M14 was begun as the run ended and
shows nothing.

That is VMS's answer to M13: the WRITE waits for a reader, and DCL
takes no Ctrl/Y while it waits. M13 is now inside `IF TARGET GOVAX` in
the script, so that no later run at a VAX meets it. The cases after the
mailbox's were run on their own, the same day, and all twelve passed
(`vax/dcl211b.capture`):

    go run ./cmd/govax probe --connection simh --case S00,V20-V28,X21,Z99 testdata/dcl211b

VMS's answers to those cases differed from the dry run's in three
rules, and govax follows VMS in each now:

- **V22, V24**: with a volume mounted `/SHARE`, a `/SYSTEM` mount and a
  `/GROUP` mount of the second volume of its label are
  `%MOUNT-F-VOLALRMNT`. The other pairs mount as govax mounted them.
- **V28**: a second volume of a marked volume's label is VOLALRMNT to
  `MOUNT/SYSTEM` too.
- **X21, Z99**: F$FILE_ATTRIBUTES is `%SYSTEM-F-DEVNOTMOUNT`, with the
  disk in the drive and with it out, and F$PARSE is "".

A probe that asks whether something waits must keep the terminal out of
the wait. The form for a later probe: the writer and the reader are
both subprocesses or batch jobs, and the terminal only starts them,
waits, and types their logs.

## govax's dry run (2026-12-28, before the VAX run)

The probe ran at govax through `TestDcl211bOracle`: fifty-four cases
passed and M13 was recovered. What govax answered, to compare with VMS:

- **P11**: `/NOSUCH` after a blank is P1. `@D211BP/NOSUCH` is refused.
  After a parameter, `/OUTPUT=F` is a parameter, with a blank before it
  or with none.
- **L21, L22**: a stray ENDSUBROUTINE is `%DCL-E-INVCALL`, and the
  procedure goes on. **L23, L24**: USGOTO, and `%X10038942` whatever
  `$STATUS` was before.
- **I11**: every one is `%DCL-W-NOTHEN`.
- **R11**: the message is shown, then `Terminal _GOVAX$OPA0: has been
  notified.`, and `$STATUS` is `%X00050001`.
- **Q01 to Q04**: the last qualifier counts in LIBRARY, SET ENTRY, and
  SHOW SYMBOL. BACKUP/LIST is full in both orders.
- **K01, K02**: `\WRITE\` and `\NEXT\`, as in the other order. **K03 to
  K27**: govax refuses DIRECTORY's dates with `%CLI-F-CONFQUAL`,
  DIRECTORY/COLUMNS and ATTACH with CONFLICT and no segment, and
  MOUNT/GROUP/OVERRIDE with `%MOUNT-F-CONFQUAL`. It takes DUMP's
  /BLOCKS with /RECORDS (by records). It doesn't have DUMP's radix
  and size qualifiers, /ALLOCATED, or /PRINTER, INITIALIZE/QUEUE's
  /DEVICE, MOUNT's /EXTENSION and /WINDOWS, or DEFINE/KEY.
- **M11**: CLOSE doesn't wait. **M12**: the reader reads an end of file
  first. **M13**: WRITE waits for a reader, and Ctrl/Y ends the wait;
  the record stays in the mailbox, and M14's reader reads it.
- **V21 to V27**: a private volume mounts beside anything, and so does
  anything beside it. `/SHARE` beside `/SYSTEM` of the other drive
  mounts both; `/SHARE` after `/SYSTEM` joins the system volume.
- **V28**: DISMOUNT is refused, CANNOTDMT with USERFILES.
  /OVERRIDE=CHECKS marks the volume, and its `DISK$` name is gone at
  once. A second volume of the label then mounts `/SYSTEM`. The marked
  volume's drive is DEVMOUNT to another MOUNT, and its files can still
  be read. It is dismounted when the file is closed.
- **X21, Z99**: F$FILE_ATTRIBUTES is `%SYSTEM-F-IVDEVNAM`, F$SEARCH is
  empty, and F$PARSE gives the name.

The dry run found two faults where the DCL Dictionary has the answer,
both fixed before the VAX run:

- DELETE/SYMBOL with both /LOCAL and /GLOBAL was refused. "Only the
  last specified qualifier is accepted", and govax does that now.
- `$ENTRY` was an integer. It is a string.

## The oracle

`internal/multitest`'s `TestDcl211bOracle` runs the probe at a
single-user govax with its queue manager started, and compares each
case's output with VMS's, from both captures: a case that both have is
the later run's. The cases that differ for a reason on record are
listed in the test, each with its reason. M13 is one of them: govax's
WRITE gives up its wait at a Ctrl/Y, on purpose. M14 isn't compared.
