# The Phase 211 DCL probe: rules that govax chose without VMS's

This probe is subtask 12 of `docs/planning/PHASE-211 - deviations
round.md`. `docs/DEVIATIONS.md` lists rules of DCL that govax follows by
its own choice, because no manual and no record of VMS settled them.
The probe asks VMS 7.1 each of them on the author's simh VAX, in DCL:
most cases are a command procedure that shows its own commands (SET
VERIFY), each followed by `SHOW SYMBOL $STATUS`.

| File | What it holds |
| ---- | ------------- |
| `dcl211.probe` | The probe: its script, the files it sends, the two blank disks it makes for DUA2: and DUA3:, its capture |
| `dcl211.script` | The cases, in the script language: S00 runs DCL211.COM, then a case for each procedure or command |
| `dcl211.com` | The VMS side's setup, run by S00 in the probe's directory: the terminal, the symbol `ST` (SHOW SYMBOL $STATUS), D211 assembled and linked twice, and the foreign commands `D2` and `D2D` |
| `d211.mar` | D211, what DCL can't do for itself: `D2 L` writes LOOPING and never ends, `D2 C` creates the permanent mailbox `D211_MBX`, and `D2 D` marks it for deletion. D211D is the same program linked with the debugger |
| `d211e.com` | E01: expressions with more than one fault |
| `d211x.com` | X01: lexical functions' keywords, fields, and specifications in error |
| `d211c.com` | X03: F$PID's context symbol and F$CONTEXT |
| `d211d.com` | X04: F$DEVICE |
| `d211f.com` | X05: F$FILE_ATTRIBUTES |
| `d211p1.com`, `d211p2.com` | P01 and P02: a procedure's data lines and parameters |
| `d211l1.com` to `d211l9.com`, `d211la.com` to `d211lc.com` | L01 to L12: labels, IF blocks, GOSUB, and CALL, a rule to a file, so that what one does to its procedure doesn't reach the next |
| `d211i.com` | I02: COPY and APPEND of SYS$INPUT in a procedure |
| `d211mr.com` | M01: the mailbox's reader, run in a subprocess |
| `d211y.com` | Y01 to Y05: the procedure that a Ctrl/Y interrupts |
| `vax/dcl211.capture` | VMS's session, the capture `govax probe` writes |

## What the cases ask

Each group names the DEVIATIONS.md entry, or the subtask of Phase 211,
whose question it is.

| Case | Question | From |
| ---- | -------- | ---- |
| E01 | Thirty-four expressions with a symbol that isn't defined and a fault of syntax, in each order: two items with no operator, an operator with nothing after it, a parenthesis left open, an operator that DCL doesn't have, a list's commas, and the same in an assignment, an IF, and a lexical function's argument. The first two are the lines on record, where VMS said UNDSYM and govax EXPSYN. Which fault does DCL report? | [Phase 151] The multiuser close-out; [Phase 161] Print queues |
| X01 | F$MESSAGE with a second argument. F$ENVIRONMENT's CAPTIVE, RESTRICTED, DISIMAGE, CONTROL, and NOCONTROL. The message for a keyword that a function doesn't have, fourteen calls of twelve functions. Too many arguments, too few, and a function that DCL doesn't have. F$CVSI's and F$CVUI's fields outside the string. F$PARSE of a specification in error (a device, a directory, a name), whole, by one field, and with SYNTAX_ONLY. F$IDENTIFIER of names and numbers that the rights database has and doesn't have | subtask 2's list; [Phase 50] Lexical functions; [Phase 51] F$CONTEXT, F$DEVICE, F$FILE_ATTRIBUTES, F$IDENTIFIER |
| X02 | F$ENVIRONMENT's CONTROL and NOCONTROL in a subprocess, with Ctrl/T on and off in its parent | subtask 2's list |
| X03 | F$PID's context symbol before the first process, among them, and after the last, and the call after that. F$CONTEXT: the symbol's type, a criterion added after F$PID used the context, CANCEL and CANCEL again, a symbol that names no context, an item, a qualifier, and a privilege that it doesn't know, a value or a qualifier left out, a UIC in brackets and by an identifier's name, a list | subtask 2's list; [Phase 51] |
| X04 | F$DEVICE: the disks and then every device, in its order, with each one's class and type; a class and a type that it doesn't know; a type with no class | [Phase 51] |
| X05 | F$FILE_ATTRIBUTES: every item for a file that was created and never written, ten for a file of two records, and a name with no type, a wildcard, a file, a directory, and a device that aren't there | [Phase 51] |
| P01 | Data lines that nothing reads: one warning for a run of them, or one for each? An indented dollar sign: a command, or data? | [Phase 50] Command procedure rules |
| P02 | A blank before `/OUTPUT` (a parameter?), and `/OUTPUT=name` with no file type (`.LIS`?) | the same |
| L01, L02, L03 | GOTO, GOSUB, and CALL to a label that isn't there: the message, whether the procedure goes on, and `$STATUS` afterward | [Phase 50] Labels, IF blocks, GOSUB, and CALL |
| L04, L05 | `IF 1 THEN` with nothing after it; IF with something other than THEN after its expression, on its line and on the next | the same |
| L06, L07, L08 | THEN, ELSE, and ENDIF with no IF | the same |
| L09 | `$STATUS` after a label, THEN, ENDIF, GOSUB, RETURN, and `RETURN 44`, each after a command that failed | the same |
| L10, L11, L12 | A SUBROUTINE with no ENDSUBROUTINE, called and reached line by line; CALL of a plain label; a stray ENDSUBROUTINE | the same |
| L20, L21 | A label, GOTO, GOSUB, RETURN, CALL, SUBROUTINE, and ENDSUBROUTINE typed at the terminal, and a block IF there | the same |
| I01, I02, I03 | `COPY/LOG SYS$INPUT file` and `APPEND/LOG` at the terminal and in a procedure, and `COPY/LOG TT: file`: how the message names the input | subtask 6 |
| S01, S02, S03, S04 | `$STATUS` after COPY from and to NL:, RENAME of a terminal, REPLY to a terminal that isn't there, to NLA0:, and to no request, ALLOCATE twice, DEALLOCATE twice, and ALLOCATE of a mounted disk. Phase 151's probe showed these statuses wrongly | [Phase 151] The multiuser close-out; [Phase 116] F$FAO's !XL of a string |
| M01 | A subprocess reads the mailbox. The session opens it to write, writes a record, and closes it, three times. Does each CLOSE give the reader an end of file? | subtask 4 |
| V00 | The two disks initialized with one label, D211TWIN | subtask 8 |
| V01 to V12 | The two mounted in twelve pairs of `/SYSTEM`, `/GROUP`, `/SHARE`, and `/NOSHARE`: which second mount VMS refuses, with which message and status, and where each `DISK$D211TWIN` is | subtask 8; [Phase 148] |
| C01 to C17 | Seventeen commands with qualifiers that their definitions don't allow together, some in both orders, one with a value: MOUNT, DEFINE, DEASSIGN, SHOW SYMBOL, DIRECTORY, LIBRARY, OPEN, SET ENTRY, BACKUP, STOP/QUEUE. Which does VMS refuse, and which element does `%DCL-W-CONFLICT` name? C99 takes back what a command that VMS allowed left | [Phase 148], [Phase 150]; Decision 10 |
| Y01, Y02, Y03 | A procedure runs an image; Ctrl/Y; then STOP, or EXIT, or CONTINUE, Ctrl/Y, and STOP. The procedure's first command failed, so `$STATUS` wasn't a success: what is it at the Ctrl/Y prompt, and afterward? | [Phase 210] DCL in supervisor mode: choices without a probe |
| Y04, Y05 | The same with the procedure in DCL's WAIT, no image | the same |
| D01 | Ctrl/C at the debugger's GO, then EXIT: `$STATUS` | [Phase 151] |
| D02, D03, D04 | Ctrl/Y at the debugger's GO, then EXIT, or STOP, or DEBUG and EXIT | the same |
| Z99 | The session goes on, and the disks are unloaded | |

**Not asked here.** SET PASSWORD's statuses, which Phase 151's probe
also lost, need an account whose password may be played with: they wait
for the terminal bytes probe (subtask 18), with TESTER made again. The
rest of [Phase 50]'s entries (verification, SYS$INPUT from a procedure,
the subprocess's DCL) were settled by that phase's own probes or need
more than one terminal.

## What the run changes on the VAX

- The exchange volume, which govax builds for the run and deletes once
  the capture is back, is mounted `/SYSTEM` as DUA1: and dismounted at
  the end. The probe's directory on it, `[DCL211]`, gets the objects,
  the two images, and the cases' files.
- **DUA2: and DUA3: are loaded with the run's own disks**, two blank
  files of 2400 blocks that govax makes and deletes. The connection's
  DISK_LOAD puts them in simh's RQ2 and RQ3 as RX33s, so whatever was
  attached there is detached; nothing of yours is written. V00
  initializes both with the label D211TWIN, the V cases mount and
  dismount them, and Z99 unloads them.
- The process's symbols `ST`, `D2`, and `D2D`, and its terminal's
  width, 132, until it logs out. X02 turns Ctrl/T on and off again.
- A permanent mailbox, `D211_MBX` in the system's logical name table,
  from M01's start to its end, when `D2 D` deletes it. If the case
  fails halfway, the mailbox stays until the system shuts down, at the
  run's end.
- Subprocesses: two for X02, one for M01 (`D211RDR`, which M01 stops if
  it is still reading). Each ends by itself or is stopped.
- S03's three REPLY commands may write an OPCOM message at the console.
- The C cases are commands that should be refused. One that VMS runs
  instead does little: a logical name `D211LNM` (C99 deassigns it), a
  listing of D211.MAR, a library or a queue that isn't there.

Nothing on the system disk changes, and SYSTEM's own privileges are
enough.

## Running it

From the repository root, through your simh connection:

    go run ./cmd/govax probe --connection simh testdata/dcl211

govax asks SYSTEM's password, builds the exchange volume and the two
disks, boots, runs the cases, shuts down, and brings back the session
as `vax/dcl211.capture`. `govax probe --check testdata/dcl211` loads it
all without running anything. The connection must define DISK_LOAD and
DISK_UNLOAD, as the built-in `simh` and `manual` connections do
(`docs/SCRIPTING.md`, "Disks").

The run takes about fifteen minutes: seventy-two cases, among them
twenty-four mounts. It is one of three that Phase 211 asks for at one
sitting, with `testdata/mar211` and `testdata/svc211`.

## govax's dry run (2026-12-28, before the VAX run)

The probe ran at govax (build 1.3-1932) through a test in multitest:
all seventy-two cases passed. What govax answered, by group, to compare
with VMS:

- **E01**: the first fault from the left wins. A symbol that isn't
  defined was UNDSYM where it came first (`UNDEF1 "A"`, `UNDEF1 +`,
  `(UNDEF1`); a string or a number followed by anything with no operator
  was EXPSYN, whatever followed. Both lines on record were EXPSYN, where
  VMS said UNDSYM. An operator that DCL doesn't have was IVOPER after a
  number and UNDSYM after an undefined symbol. In F$LENGTH's argument,
  two strings were SYMDEL.
- **X01**: F$MESSAGE with a second argument was SYMDEL, whatever the
  argument. CAPTIVE, RESTRICTED, and DISIMAGE were FALSE. Every keyword
  that a function doesn't have was IVKEYW with the keyword as its
  segment. F$MODE with an argument was SYMDEL, F$LENGTH with none
  ARGREQ, and F$NOSUCH IVFNAM. A field of F$CVSI or F$CVUI that reaches
  outside the string, or has a negative position or width, was
  INVRANGE; a width of 0 gave 0. F$PARSE of a device or a directory
  that isn't there gave "" whole and the field when a field was asked
  for, and the specification with SYNTAX_ONLY; a name with three dots
  gave "" every way. F$IDENTIFIER gave 0 and "" for what the rights
  database doesn't have, and 0 for `[1,4]` as a name.
- **X02**: the subprocess had its parent's control keys, `T,Y` and then
  `Y`.
- **X03**: the context symbol was an integer while the search went on
  and "" after the last process, and the call after that began again.
  A context of F$CONTEXT's had the type PROCESS_CONTEXT. A criterion
  after F$PID was FRZNCTX, a second CANCEL and a symbol that names no
  context NOTCTX.
- **X04**: the names came with the node's, `_GOVAX$DUA0:`, by class and
  then by name. A class or a type that it doesn't know was IVKEYW, and
  a type with no class SS$_BADPARAM.
- **X05**: for the empty file, dates never set were `17-NOV-1858
  00:00:00.00`, VERLIMIT 32767, and the record format VFC with PRN, as
  DCL's OPEN/WRITE makes a file. A name with no type was RMS$_FNF, a
  wildcard RMS$_WLD.
- **P01**: each data line was a command to the session's DCL,
  `%DCL-W-IVVERB` with `\DATA\`, and the indented dollar sign too, with
  `\$\`. DEVIATIONS.md says one SKPDAT warning for a run, which is the
  console's DCL; the session's differs.
- **P02**: a blank before `/OUTPUT` made it P1. `/OUTPUT=D211P2B` made
  D211P2B.LIS.
- **L01 to L03**: USGOTO with the label as its segment, USGOSUB, and
  USCALL with the label in its text; the procedure ended at each, and
  `$STATUS` was `%X10038148`. **L04**: `IF 1 THEN` did nothing and said
  nothing. **L05**: NOTHEN on the line; an IF alone on its line, with a
  command after it, passed over the rest of the procedure and ended
  with INVIFNEST. **L06 to L08**: INVIFNEST, and the procedure went on.
  **L09**: `$STATUS` was kept after a label, THEN, ENDIF, and GOSUB;
  after RETURN it was `%X10000001`, where DEVIATIONS.md says that it is
  kept; `RETURN 44` showed `%SYSTEM-F-ABORT`. **L10**: MSNGENDS, and
  the procedure went on.
- **L20**: NOLBLS, nothing for GOTO (`%X10038148`), INVGOSUB, nothing
  for RETURN, and INVCALL for CALL, SUBROUTINE, and ENDSUBROUTINE.
  **L21**: the block IF ran its THEN.
- **I01 and I02**: `%COPY-S-COPIED, SYS$INPUT: copied to ...` and
  `%APPEND-S-APPENDED, SYS$INPUT: appended to ...`. **I03**: govax
  refused `COPY TT: file` (`%COPY-E-OPENOUT`, RMS$_DNR), so the line
  typed for it went to DCL. A gap to close once VMS's answer is here.
- **S01 to S04**: COPY from NL: made a file of 0 blocks, `%X00000001`.
  RENAME of TT: was `%RENAME-E-OPENIN` with RMS$_FNF. REPLY to TTA99
  was SS$_NOSUCHDEV, to NLA0: silent, and `/TO=9999` an OPCOM message,
  "No such request". The second ALLOCATE said ALLOC again, the second
  DEALLOCATE DEVNOTALLOC, and the mounted disk DEVMOUNT.
- **M01**: the reader read ONE, TWO, and STOP and no end of file, and
  was still reading when the case stopped it: govax's CLOSE gives the
  reader nothing.
- **V01 to V12**: the second mount was refused, VOLALRMNT
  (`%X107280B4`), for `/SYSTEM` with `/SYSTEM`, `/GROUP` with `/GROUP`,
  and `/SHARE` with `/SHARE`. Every other pair mounted both, with a
  `DISK$D211TWIN` in each one's table.
- **C01 to C17**: `%DCL-E-BADQUALIFIERCOMBO` naming both qualifiers,
  except OPEN's `/WRITE/APPEND`, which was already `%DCL-W-CONFLICT`
  with `\WRITE\`, and DIRECTORY's `/BRIEF/FULL`, which govax allows: the
  later qualifier won.
- **Y01 to Y03**: at the Ctrl/Y prompt `$STATUS` was the failed
  command's, `%X00038090`, and STOP kept it; EXIT left `%X10038090`.
  **Y04 and Y05**: `%X00010001` at the prompt and after STOP.
- **D01, D02, D04**: `%X00030001` after the debugger's EXIT. **D03**:
  `%X00000001` after STOP.

Two more gaps showed, neither a case's question: govax's SHOW DEVICE
shows only the first of two names (`SHOW DEVICE DUA2:,DUA3:`), so the
script names one drive to a command; and F$FILE_ATTRIBUTES of a device
that isn't there shows `%RMS-F-DEV` and leaves `%X0000002C` in
`$STATUS`.

## What VMS answered (2026-12-28)

The author ran the probe on the simh VAX, VMS 7.1. Seventy of the
seventy-two cases passed and two were recovered, C12 and D02: both are
answers, not faults of the run. VMS agreed with govax's dry run except
where a group below says "replaced". govax does VMS's in each of those
now, unless the group says otherwise.

- **E01, replaced.** DCL reads the operand that follows an expression
  before it finds that the operator between them is missing. A symbol
  there that isn't defined is the fault, UNDSYM: `"A" UNDEF1`,
  `1 UNDEF1`, `DEFINED1 UNDEF1`, and both lines on record. With nothing
  undefined the fault is EXPSYN: `"A" "B"`, `1 2`, `DEFINED1 DEFINED1`.
  The rest was the dry run's: the first fault from the left, IVOPER
  after a number, UNDSYM after an undefined symbol. `F$LENGTH("A" "B")`
  is EXPSYN, where govax said SYMDEL.
- **X01.** F$MESSAGE takes a second argument, replaced:
  `F$MESSAGE(%X1C,"TEXT")` is `process quota exceeded`,
  `"FACILITY,SEVERITY,IDENT"` is `%SYSTEM-F-EXQUOTA`, and `"NOSUCH"` is
  IVKEYW. Everything else was the dry run's: the account's flags, IVKEYW
  with the keyword for all fourteen calls, SYMDEL, ARGREQ, and IVFNAM
  (its segment `\F$NOSUCH(\`), INVRANGE for the fields, F$PARSE's three
  kinds of answer, and F$IDENTIFIER's 0 and "".
- **X02.** The subprocess had its parent's control keys.
- **X03, replaced in part.** The context symbol is of F$TYPE's
  PROCESS_CONTEXT, F$PID's too while it steps through the processes.
  After the last process it is the integer 0. CANCEL deletes the symbol
  (a reference to it is then UNDSYM), and a second CANCEL is NOTCTX. A
  symbol with any value is made a context. An integer value that isn't
  one is `%DCL-W-NUMBER` with the value. HW_NAME is taken; HW_MODEL and
  STS refused their value, `1`, with IVKEYW. FRZNCTX, NOTCTX, IVKEYW,
  and ARGREQ were as in the dry run, FRZNCTX and NOTCTX with the
  symbol's name as the segment. VMS wrote `%DCL-S-NORMAL` when a UIC was
  given by an identifier's name, which govax doesn't copy.
- **X04, replaced in part.** A type with no class is `%DCL-W-ARGREQ`.
  The name is compared with the whole name that F$DEVICE returns:
  `F$DEVICE("OPA0:")` was "". The names have the node's, and a class or
  a type that it doesn't know is IVKEYW. VMS's order is its I/O
  database's (DUA, OPA0, the mailboxes, NLA0, the other controllers),
  which govax doesn't copy.
- **X05, replaced in part.** VMS 7.1 has no FILE_LENGTH_HINT and no
  VERLIMIT (IVKEYW); govax keeps both, from the Dictionary of 7.3-1.
  Every other item agreed. A failure is its condition with the
  specification as the segment: `%SYSTEM-W-NOSUCHFILE` for a file or a
  directory that isn't there (and for `D211E`, with no type),
  `%SYSTEM-F-IVDEVNAM` for a device, `%RMS-F-WLD` for a wildcard.
- **P01.** Each data line was IVVERB with `\DATA\`, as in the dry run.
  Replaced: the indented dollar sign's line ran as a command.
- **P02, replaced.** `@D211P2 /OUTPUT=D211P2A X` wrote D211P2A.LIS with
  X as P1: `/OUTPUT` counts after a blank. `.LIS` was confirmed.
- **L01 to L04, L06, L08.** As in the dry run. **L05, replaced in
  part**: `IF 1 WRITE SYS$OUTPUT "no THEN"` is UNDSYM with `\WRITE\`;
  the IF alone on its line was as in the dry run. **L07, replaced**: an
  ELSE with no IF is INVIFNEST and ends the procedure, SET NOON or not.
  **L09, replaced in part**: RETURN leaves the status of the command
  before it, marked as shown (`%X10038090`); `RETURN 44` left
  `%X0000002C`. **L10, replaced**: the subroutine ran to the end of the
  file and returned, with no message. **L12, replaced**: reached line
  by line, it is USGOTO with no segment, and the procedure ends with
  `%X10038942`.
- **L11, different and kept.** VMS 7.1 showed INVCALL at the CALL, ran
  the lines from the label, showed INVCALL twice at their EXIT, and
  ended the procedure. VMS 7.3 (`testdata/dcl50`'s round 6) showed
  nothing at the CALL and INVCALL once. govax follows 7.3.
- **L20.** As in the dry run; NOLBLS's segment is the label with its
  colon. **L21, replaced**: at the terminal the IF, the THEN, the ELSE,
  and the ENDIF were each INVIFNEST.
- **I01, I02.** As in the dry run. **I03, replaced**: `COPY/LOG TT:`
  read the terminal, `%COPY-S-COPIED, _SIMVAX$OPA0: copied to ...`.
- **S01, S02, S04.** As in the dry run. **S03, replaced**: `$STATUS` is
  `%X1000090C` after TTA99 and `%X00050001` after NLA0:.
- **M01, replaced.** Each CLOSE gave the reader an end of file: ONE,
  end of file, TWO, end of file, STOP, end of file.
- **V01 to V12, replaced.** `/SYSTEM` and `/GROUP` are one domain of
  labels: each refused the other (V07, V08), and its own kind (V01,
  V02), with VOLALRMNT. `/SHARE` of a label that a shared or a group
  volume had mounted that volume again, on its own drive, whichever
  drive the command named (V03, V10), and defined the job's
  `DISK$D211TWIN`. `/NOSHARE` mounted beside anything (V05, V06, V09).
  Three cases began with a volume that the one before had left mounted,
  because the probe dismounted once what it had mounted twice: V04's
  first mount was DEVMOUNT, V11's `/SHARE` joined V10's group volume
  and its `/SYSTEM` was refused for that volume, and V12's `/GROUP` of
  the same drive was VOLALRMNT. So `/SHARE` beside `/SYSTEM` was not
  asked. A `DISK$` name's value has the node's, `SIMVAX$DUA2:`, where
  govax's is `_DUA2:`.
- **C01 to C17, replaced.** VMS refused four pairs, each with
  `%DCL-W-CONFLICT` and one element as the segment: MOUNT's `/SYSTEM`
  with `/GROUP` or `/SHARE` (`\SYSTEM\` in every order), OPEN's
  `/WRITE/APPEND` (`\WRITE\`), and STOP/QUEUE's `/NEXT/RESET`
  (`\NEXT\`). It allowed the rest. DEFINE and DEASSIGN with two tables
  or two modes use the last one typed. SHOW SYMBOL/LOCAL/GLOBAL showed
  the global symbol. DIRECTORY was full with `/BRIEF/FULL` and with
  `/FULL/BRIEF`. LIBRARY/MACRO/OBJECT with no input file prompted
  `_File:` (C12). LIBRARY/INSERT/REPLACE, SET ENTRY/HOLD/RELEASE, and
  BACKUP/LIST/FULL/BRIEF failed for other reasons: there was no
  library, no job, and no save set.
- **Y01 to Y05, replaced in part.** At the Ctrl/Y prompt `$STATUS` was
  the last command's. STOP left `%X00000001` when an image had been
  interrupted (Y01, Y03) and kept `$STATUS` when the procedure was in
  WAIT (Y04). EXIT kept it, marked as shown (Y02, Y05).
- **D01, D04, replaced.** `$STATUS` after the debugger's EXIT is
  `%X10028009`. Ctrl/C at GO says nothing. **D03**: as in the dry run.
  **D02, different and kept**: EXIT at the Ctrl/Y level went back to
  the debugger, which said `%DEBUG-I-EXITSTATUS, is '%SYSTEM-W-CLIFRCEXT,
  CLI forced exit'` and prompted again. govax ends the image and the
  session.

Of the dry run's two gaps, one is closed: `F$FILE_ATTRIBUTES` of a
device that isn't there is X05's IVDEVNAM. The other is not a gap. The
DCL Dictionary gives SHOW DEVICES one device name, not a list, and no
case asked VMS about two.

## The oracle

multitest's `TestDcl211Oracle` runs the probe at a single-user govax
and compares each case with `vax/dcl211.capture`, command for command
and line for line. It starts govax's queue manager first, since VMS's
was running. Before it compares, it takes out what belongs to each
system:

- the node's name, the time of day, a job's logical name table, and a
  mailbox's unit;
- the node in a `DISK$` name's value (`_DUA2:` and `SIMVAX$DUA2:`);
- X01's control keys, X03's processes and context numbers, X04's two
  lists of devices and its first tape and mailbox, and X05's two items
  that VMS 7.1 doesn't have;
- the escape sequences that VMS's debugger writes for its keypad (D01
  to D04);
- the data lines that image verification showed in I02, and the lines
  that verification shows in every case after L11, because VMS's L11
  ended before its SET NOVERIFY.

Three cases are listed as different, each with its reason, and the test
fails if one of them comes to match:

| Case | Why |
| ---- | --- |
| L11 | VMS 7.1 and 7.3 differ; govax follows 7.3 |
| C12 | Both prompt `_File:`. VMS's run was then recovered; at govax the script's next line is taken as the file's name |
| D02 | VMS's debugger takes the forced exit and prompts again; govax ends the session |

dclcmd's `TestLibraryAsksForFile` holds C12's prompt by itself.
