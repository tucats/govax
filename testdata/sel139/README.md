# The Phase 139 probe: the file selection qualifiers

These fixtures are `docs/planning/PHASE-139 - file selection
qualifiers.md`'s subtask 9. They ask VMS 7.1 what the DCL Dictionary and the
phase's decisions leave open about `/BACKUP`, `/BEFORE`, `/BY_OWNER`,
`/CREATED`, `/EXCLUDE`, `/EXPIRED`, `/MODIFIED`, `/SINCE`, and `/CONFIRM`:

- **DIRECTORY** (D01–D71): each qualifier alone and together; the time
  words (TODAY, TOMORROW, YESTERDAY, BOOT, LOGIN) and combination times;
  `/BACKUP` and `/EXPIRED` on files with no such date; `/BY_OWNER` with a
  UIC, none, wildcards, an identifier; `/EXCLUDE` with versions (`;2`, none,
  `;-1`, `;0`), a device, a directory, and with no directory under
  `[...]` (Decision 4); two date kinds together and bad values (the
  messages); `/VERSIONS` with a selection (does it count the versions left
  out?); lists with nothing selected in one element or all; one file named
  without a wildcard.
- **TYPE** (T01–T08), **SHOW SECURITY** (S01–S05): the same, briefly.
- **DELETE** (X01–X12), **PURGE** (P01–P08, among them whether `/KEEP`
  counts the versions the selection left out), **COPY** (C01–C11, among
  them several selected files to one output name), **RENAME** (N01–N05),
  **SET FILE** and **SET SECURITY** (F01–F10, SET FILE/EXPIRED refused?),
  **SUBMIT** (Q01–Q05, on a queue of the probe's own, never started).
- **UNREADABLE** (U01–U08): a date or owner test on a file the process may
  not read, HIDE.TXT, protection `(S,O,G,W)` with SYSTEM's privileges off.
- **SEARCH, APPEND, SET DIRECTORY** (E01–E14), subtasks 10–12's
  commands, which govax doesn't have yet.
- **The terminal** (K01–K18, `sel139t.com`, by hand): `/CONFIRM` on each
  command that takes it: each answer, abbreviations, RETURN, a bad answer,
  QUIT, ALL, and Ctrl/Z across a list, the question after the selection,
  SUBMIT with every file passed over.

| File | What it holds |
| ---- | ------------- |
| `gen.go` | Writes everything below but this README: `go run testdata/sel139/gen.go` from the repository root |
| `sel139.com` | The run: 157 cases in sections, each followed by its `$STATUS` and message |
| `sel139b.com` | Makes the files the cases work on, from nothing; run before each case that changes them |
| `sel139t.com` | The `/CONFIRM` cases, run by hand at a terminal |
| `exchange.cmd`, `copyout.cmd` | The govax console scripts that build the exchange volume and bring the log back |
| `vax/` | VMS 7.1's answers: `sel139.log`, and `terminal.log` (the terminal's text) |

Each case in the log starts with a `#### CASE id: title` line, then its
command (the procedure runs with SET VERIFY), what it wrote, a `STATUS
%Xnnnnnnnn message` line, and whatever the case shows after (a DIRECTORY
of what is left, SHOW QUEUE, ...).

## The files and the marks

VMS 7.1 can't set a file's creation, revision, or backup date by command,
so SEL139B.COM makes the files during the run, a WAIT apart (half a second;
the global symbol `SEL_WAIT` changes it), and keeps the time between groups
in global symbols, the **marks** `TA` to `TD`, which the cases give
`/SINCE` and `/BEFORE` (`/SINCE="''TA'"`):

| When | Files (in `[SEL139W]` unless said) |
| ---- | ---------------------------------- |
| Before TA (group A) | `A1.TXT;1` (owner `[355,1]`), `A2.DAT;1`, `A3.LIS;1`, `V.TXT;1`, `V.TXT;2`, `J1.COM;1`, `[.SUB]A4.LIS;1` (`[355,1]`), `[.SUB]A5.TXT;1` |
| TA to TB (group B) | `B1.TXT;1`, `B2.LIS;1` (`[355,1]`), `V.TXT;3`, `V.TXT;4`, `J2.COM;1`, `[.SUB]B3.TXT;1` |
| TB to TC | `A2.DAT` written to: its revision date |
| TC to TD | `BACKUP/RECORD` of `A1.TXT` and `B1.TXT`: their backup dates |
| After TD | `SET FILE/EXPIRATION_DATE`: `A3.LIS` 1-JAN-1990, `B2.LIS` 1-JAN-2030 |

Every other file is owned by the process (SYSTEM). `SUB.DIR` is made once,
before the first build. Each build writes `MARK name time` lines and then
every file's owner and four dates (`FILE`, `CDT`, `RDT`, `EDT`, `BDT`
lines), so the log says which dates SET FILE, BACKUP/RECORD, and the
others left on each file, and a replay can map VMS's times onto its own.
A `LEFTOVER` line means a case left a file the build didn't delete: a
mistake in the probe.

## What the run changes on the VAX

Nothing outside the exchange volume but a batch queue, `SEL139_Q`, which
it makes, never starts, and deletes at its end (SEL139T.COM makes and
deletes it again). It defines three process logical names, `SEL$TOP`,
`SEL$W`, and `SEL$C`, and leaves the default directory on the volume. The
owner `[355,1]` needs no account; if the VAX has an identifier for that
UIC, the log shows its name instead, which is fine. The UNREADABLE section
turns SYSTEM's privileges off but TMPMBX and NETMBX, and gives them back
(`F$SETPRV`) after U08.

## The VAX run

1. **Build the exchange volume**, from the repository root on the host:

       go run testdata/sel139/gen.go
       rm -f testdata/disks/sel139-exchange.dsk
       go run ./cmd/govax --profile tbprobe --system-file none console < testdata/sel139/exchange.cmd

   This makes `testdata/disks/sel139-exchange.dsk` (RD53, label SEL139,
   gitignored). Check that `%MOUNT-I-MOUNTED` names SEL139.

2. **Attach it** to the simh VAX on a free disk unit, at the `sim>`
   prompt:

       attach rq1 testdata/disks/sel139-exchange.dsk

   The steps below say `DUA1:`; use the unit you attached.

3. **As SYSTEM**, with the queue manager running (`SHOW QUEUE/MANAGER`;
   `START/QUEUE/MANAGER` if not), mount the volume and run the probe:

       $ MOUNT DUA1: SEL139
       $ @DUA1:[000000]SEL139

   It writes one line to the terminal when it ends; its log is
   `DUA1:[SEL139LOG]SEL139.LOG`, whose last line is `SEL139 FINISHED`. It
   takes a few minutes, most of it the builds' waits.

4. **The terminal**, as SYSTEM, at a terminal (not a batch job), keeping
   everything the terminal shows from the first command to the last:

       $ @DUA1:[000000]SEL139T

   Before each command it writes `ANSWER:` and what to type at each
   question, in order. If a command asks fewer questions than the line
   lists, the rest are not needed; if it asks more, answer NO. Paste the
   terminal's text into `testdata/sel139/vax/terminal.log` on the host. Its
   last line is `SEL139T FINISHED`.

5. **Dismount** and detach:

       $ DISMOUNT DUA1:

       sim> detach rq1

6. **Bring the log back**, from the repository root:

       mkdir -p testdata/sel139/vax
       go run ./cmd/govax --profile tbprobe --system-file none console < testdata/sel139/copyout.cmd

If a run stops partway, run it again as it is: the builds start from
nothing. If `SEL139_Q` is left over, delete it first (`DELETE/ENTRY` any
job it holds, then `DELETE/QUEUE SEL139_Q`).

## The rehearsal and the oracle

`TestSel139Probe` (`internal/console/sel139_test.go`) runs SEL139.COM and
SEL139T.COM to their ends on govax: every case runs and writes its
status, every mark is set, and no undefined symbol, missing label, or
leftover file appears (the rehearsal, before the VAX run). Then it holds
each case to VMS 7.1's (`sel139oracle_test.go`): the logs cut into cases,
the builds' output left out, a mark's time, a STATUS line's hex (F$FAO's
`!XL` of a string, on VMS), and a job's entry number and time made alike.
SEL139T's `/CONFIRM` questions are answered with what the author typed
(`terminal.log`), a Ctrl/Z as QUIT. `sel139Known` lists the cases govax
still answers otherwise, each with its reason (`docs/DEVIATIONS.md`'s
Phase 139 entry, or a command not yet written); `SEL139_ALL=1` shows
their differences too. `SEL139_DUMP=file` writes govax's log for
reading. It runs on the host's clock (`vax.hardware.clock`): on govax's deterministic clock F$TIME
stands still during WAIT while RMS dates files by the host's time, so the
marks wouldn't fall between the groups.

govax lacks some of what the probe uses, which are messages in the
rehearsal: `DIRECTORY/DATE=ALL` and `/DATE=MODIFIED`, and, until
subtasks 10–12, SEARCH, APPEND, and SET DIRECTORY. (`BACKUP/RECORD` and
`SET FILE/EXPIRATION_DATE` came in subtask 9d.)
With no terminal to ask, its `/CONFIRM` questions take nothing.

The oracle test that replays VMS's log comes with its results.

## The run

The author ran both procedures on VMS V7.1 (a simh VAX 8600) on
2026-12-03, to their ends: `vax/sel139.log` and `vax/terminal.log`. The
phase doc's Part B has what they settled. Every STATUS line's hex reads
`%X7FFEC964`: `$STATUS` is a string symbol on VMS, so F$FAO's `!XL`
printed its address. Read the message after it instead.

## Round 2

Round 2, `sel139c.com` (150 cases), asks what round 1 left open (the
phase doc's "Where things stand" and DEVIATIONS.md's Phase 139 entry).
`gen.go` writes it beside round 1's files, which don't change.

| Section | Cases | What it asks |
| ------- | ----- | ------------ |
| COPY CONCATENATION | Y01–Y18 | A list, `+`, and a wildcard to one output; `/[NO]CONCATENATE`; every version to `*.*` and `*.*;*`; each with and without a selection qualifier (round 1's C01, C07 to C10) |
| QUALIFIER MATCHING | M01–M21 | Qualifiers, keywords, and verbs with letters past their names or cut at four (round 1's F03); `SE` (SET or SEARCH) |
| REVISIONS | V01–V11 | Which changes revise a file: its revision date and count after SET FILE and SET SECURITY's changes, BACKUP/RECORD, a write, an open alone |
| DIRECTORY DATE | W01–W11 | `/DATE`'s keywords |
| STATUSES | Z01–Z28 | Each command's `$STATUS`, as the string DCL keeps (round 1's hex was F$FAO's of a string), succeeding, finding nothing, and selecting nothing |
| SEARCH OUTPUT | H01–H31 | `/NUMBERS`, `/WINDOW`'s forms and rules, `/REMAINING`, `/HEADING`, `/LOG`, NOMATCHES and NULLFILE, a file not found, `/FORMAT` on control characters, `/OUTPUT`, `/STATISTICS`, `/MATCH=EQV`, `/EXACT` |
| NO FORMS | O01–O12 | The selection qualifiers' NO forms, `/CREATED` alone, a qualifier given twice |
| APPEND | A01–A06 | An output or input not there; the attributes of the output `/NEW_VERSION` makes |
| SET DIRECTORY | G01–G07 | `/LOG`'s line, a directory not there, `/OWNER_UIC` and `/VERSION_LIMIT` with no value or too large |
| BY_OWNER | I01–I05 | A `/BY_OWNER` that names no identifier, on SET, SHOW SECURITY, TYPE, and SEARCH |

Its own files are in `[SEL139S]`: LINES.TXT (twelve records, MATCH in
the 3rd, 9th, and 10th), CTRL.TXT (a record with BEL, ESC, TAB, FF, NUL,
and DEL, made by DCL's bit-field assignment, `CC[8,8] = 7`), EMPTY.TXT,
and VAR.TXT (CREATE's variable-length records). A case that shows a
file's dates and attributes calls SHOWFULL, which SEARCHes the file's
DIRECTORY/FULL for those lines. It makes a queue, SEL139_Q2, which it
never starts and deletes at its end, and puts [SEL139W.SUB]'s owner and
version limit back.

1. **Add it to the volume** (round 1's, or a new one from `exchange.cmd`),
   from the repository root:

       go run testdata/sel139/gen.go
       go run ./cmd/govax --profile tbprobe --system-file none console < testdata/sel139/exchange2.cmd

2. **Attach it** (`attach rq1 testdata/disks/sel139-exchange.dsk`) and,
   **as SYSTEM**, with the queue manager running:

       $ MOUNT DUA1: SEL139
       $ @DUA1:[000000]SEL139C

   It writes one line to the terminal when it ends; its log is
   `[SEL139LOG]SEL139C.LOG`, ending `SEL139C FINISHED`. It takes a few
   minutes. Nothing is asked at the terminal.

3. `DISMOUNT DUA1:` and `det rq1`, then on the host:

       go run ./cmd/govax --profile tbprobe --system-file none console < testdata/sel139/copyout2.cmd

   which brings back `vax/sel139c.log`.

`TestSel139Round2` (`internal/console/sel139_test.go`) rehearses it on
govax to its end (`SEL139C_DUMP=file` writes the log). govax answers
many of its cases otherwise than VMS will, which is what the round asks;
one of its own lines govax can't run: DCL's bit-field assignment
(`CC[8,8] = 7`, IVVERB), so govax's CTRL.TXT has no control characters.

