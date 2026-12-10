# Phase 162 — I/O counts

**Status:** planned 2026-12-10, from the author's report below. Subtask
1 (Ctrl/T's line) done 2026-12-10. Subtask 2 (the probe) done
2026-12-10: run on the simh VAX, its answers A.4, Part B adjusted.
Subtask 3 (process 1's terminal output) done 2026-12-10. Subtask 2b
(`$BRKTHRU`, a second run) done 2026-12-10, its answers A.5. Subtask 4
(`$BRKTHRU` counted) and subtask 5 (docs) done 2026-12-10: the phase
is done. "Where things stand", after the progress log, is the
follow-up list.

The author's report (2026-12-10): Ctrl/T pressed again and again at the
`$ ` prompt shows `IO=` going up by one each time on VMS, and not at all
on govax; the same during HELP/PAGE's output. Are the I/O counts kept as
VMS keeps them, at least for the terminal?

## Goal

A process's buffered and direct I/O counts (`JPI$_BUFIO`, `JPI$_DIRIO`;
Ctrl/T's `IO=`, SHOW SYSTEM's I/O, LOGOUT's report, the accounting
record) count what VMS's count for the same work, starting with
everything written to and read from a terminal.

## Part A — the survey (2026-12-10)

### A.1 What VMS does

*VAX/VMS Internals and Data Structures*, section 18.3.3: a process's
`PHD$L_BIOCNT` or `PHD$L_DIOCNT` goes up by one as each of its I/O
requests completes, in I/O postprocessing, by the driver's kind
(Phase 49, subtask 11; `corevms/iocount.go`). A terminal's requests are
buffered I/O. DCL and the utilities write to the terminal through RMS,
each record a `$QIO`. Ctrl/T is DCL's: the key delivers an out-of-band
AST to the process's DCL, which writes the status line to the terminal
as a broadcast (`$BRKTHRU`), a terminal write of its own process.

### A.2 What govax counts today

Counted, one I/O each:

- every `$QIO` that completes, by its device (`completeIO`);
- a record RMS writes to or reads from a terminal, mailbox, or NL:
  (`recdevice.go`), LIB$GET_INPUT's and LIB$PUT_OUTPUT's lines;
- RMS's I/O on volume files, by `internal/rms`'s model;
- each line DCL reads at its prompt (`readTerminalInput`), process 1's
  and a session's;
- a session's or subprocess's DCL output, a line each
  (`subprocessCLI.flush` → `PutOutput`).

Not counted:

1. Ctrl/T's line (`showStatus` writes it to the driver). *(Resolved:
   subtask 1.)*
2. Everything process 1's DCL, and every command govax does in Go
   (SHOW, HELP, DIRECTORY, ...), writes at the single-user console:
   `Shell.Out` is the terminal's stream itself. A govax run measured it:
   `WRITE SYS$OUTPUT`, SHOW TIME, and SHOW SYMBOL each added 0.
3. `$BRKTHRU`'s writes (REPLY, and a program's broadcast): none counted
   for the sender.

### A.3 What the references leave open

- How many I/Os a line of DCL's output is: one per record is the
  model; a line longer than the terminal, and a message of two lines
  ($PUTMSG), to see.
- HELP/PAGE and TYPE/PAGE: whether a screen is a write per line or
  fewer (a screen built and written at once).
- Whether a broadcast the terminal refuses (NOBROADCAST, SET
  BROADCAST=NODCL) still counts a write: for Ctrl/T's line, and for
  REPLY's `$BRKTHRU`.
- What INQUIRE's prompt and read are: one I/O (a read with a prompt) or
  two.

The probe (subtask 2) asks each of these.

### A.4 What the probe showed (2026-12-10)

`testdata/io162/vax/io162.raw`, VMS 7.1 on the simh VAX, SYSTEM at
OPA0:, the page length set to 24. Each case's two `IO` lines differ by
what `IO` adds (C01: 2, its own line and the next `IO`'s read) plus
what the case did; the figures below are what the case did, in buffered
I/Os. DIRIO moved only where an image or file was first touched.

| Case | What | Adds |
| ---- | ---- | ---- |
| C02 | an empty line at the prompt (the prompt and the read) | 1 |
| C03 | SHOW TIME: its read and one line | 2 |
| C04 | WRITE SYS$OUTPUT: a line; a line of 108 characters on an 80-column terminal | 2; 2 |
| C05 | SHOW LOGICAL/PROCESS: 10 records (a blank, the table's name, a blank, 7 names) | 13 |
| C06 | SHOW NOSUCHTHING: DCL's message, 2 lines (`%DCL-W-IVKEYW`, then `\NOSUCHTHING\` indented a space) | 3 |
| C07 | INQUIRE: its read, its prompt and the reply read | 2 (DIRIO 1) |
| C08 | TYPE of 10, 20, and 10 lines | 17, 27, 17 |
| C09 | TYPE/PAGE of 10 lines (SMG's screen set up, the lines, the region reset) | 31 (DIRIO 2) |
| C10 | TYPE/PAGE of 60 lines, 3 screens, 2 Returns, 4 Ctrl/Ts | 93 |
| C11 | two Ctrl/Ts at the prompt (`IO=473`, then `IO=474`) | 2 |
| C12 | two Ctrl/Ts at a terminal set NOBROADCAST, nothing shown | 0 |
| C13 | two Ctrl/Ts after SET BROADCAST=NODCL, nothing shown | 0 |
| C14 | REPLY/TERMINAL to OPA0, shown; then refused (NOBROADCAST) | 4; 4 |
| C15 | REPLY/TERMINAL to OPA0, twice | 4, 4 |
| C16 | HELP/NOPAGE SHOW TIME twice, SHOW DEFAULT twice (18 lines each) | 36, 34, 34, 34 |
| C17 | HELP/PAGE SHOW TIME (one screen) | 40 |
| C18 | HELP/PAGE TYPE (one screen; then 2 Ctrl/Ts, a Return, a Ctrl/T, a Ctrl/Z at DCL) | 47 |

What it settles:

- **A line DCL writes is one buffered I/O**, whatever its length (C03,
  C04): a record, one `$QIO`. A message is a write per line (C06):
  its two lines are 2. Written once, though SYS$OUTPUT and SYS$ERROR
  are the same terminal.
- **A read with its prompt is one** (C02, C07): DCL's prompt, and
  INQUIRE's, are the read's own prompt, not a write of their own.
- **An image's line is one too** (C08: 10 more lines, 10 more I/Os).
  An image adds a fixed cost besides: TYPE 6 (its activation, the
  file's open and close), SHOW (SHOW.EXE on VMS) 2 (C05: 10 records,
  12), HELP about 15 (C16: 18 lines, 33; its library's open and
  reads), REPLY 3. SMG's paging adds its screen's setup and the
  prompts (C09, C10).
- **Ctrl/T's line is one when shown, nothing when refused** (C11–C13),
  and counts while an image runs (C10: `IO=411`, `IO=412`). Decision 1
  as it was.
- **`$BRKTHRU` isn't settled.** REPLY added 3 whether its message was
  shown (with its own line, "Terminal ... has been notified.") or
  refused (with none): REPLY's own I/O hides the broadcast's. A
  program calling `$BRKTHRUW` itself, measuring with `$GETJPI` before
  and after, would settle it (a second run, subtask 2b).

govax, the same script before subtask 3 (a dry run): every DCL line
added 0 (C03, C04, C06: only the reads counted), INQUIRE 1, HELP and
REPLY 0, Ctrl/T 1 when shown and 0 when refused.

### A.5 What the second run showed (2026-12-10)

`testdata/io162/vax/io162b.raw`, VMS 7.1, SYSTEM at OPA0:. BRK162's
counts' increases, measured with `$GETJPIW` around its own calls, the
same in B01 and B04 (BROADCAST) and in B02 and B03 (NOBROADCAST, SET
BROADCAST=NOGENERAL):

| Interval | Shown | Refused |
| -------- | ----- | ------- |
| nothing | BUFIO 0 | BUFIO 0 |
| one `$BRKTHRUW` to the terminal (BRK$C_DEVICE) | BUFIO 1, IOSB `0001` 1 0 0 | BUFIO 0, IOSB `0084` 0 0 1 |
| two | BUFIO 2 | BUFIO 0 |
| one to the user SYSTEM (BRK$C_USERNAME) | BUFIO 1, IOSB `0001` 1 0 0 | BUFIO 0, IOSB `0084` 0 0 1 |

DIRIO never moved, and every call's status was SS$_NORMAL. What it
settles:

- **Each terminal `$BRKTHRU` writes is one buffered I/O of the
  caller's**; a terminal that refuses the message, for NOBROADCAST or
  for its class, is none.
- **Sent to no terminal, the IOSB's status is SS$_DEVOFFLINE**
  (`0084`), not SS$_NORMAL: govax gave SS$_DEVOFFLINE only for a user
  with no terminal (priv94's case 259), and SS$_NORMAL for a refused
  one. A fidelity bug, fixed with subtask 4.

## Part B — decisions

1. **Ctrl/T's line counts one buffered I/O** for the process it is
   about, when the terminal shows it; the `IO=` shown is the count from
   before it. A line the terminal refuses counts nothing (A.4: C12,
   C13).
2. **Process 1's terminal output is counted where DCL writes it**, on
   DCL's own output path, a line a buffered I/O, as a session's DCL
   already counts through `PutOutput`; not on the terminal's stream,
   which a program's `$QIO`s also reach and already count. A message
   of several lines is a write per line (A.4: C06). A prompt is part
   of its read, not a write of its own (C02, C07).
3. **`$BRKTHRU` counts one buffered I/O for the caller for each
   terminal it writes** (A.5), none for one that refuses it; an idle
   unit, counted as sent, counts as written (unconfirmed). Its IOSB's
   status is SS$_DEVOFFLINE when it was sent to none, SS$_NORMAL
   otherwise (some sent and some refused: unconfirmed). govax's REPLY,
   which writes the terminals itself as VMS's REPLY does with
   `$BRKTHRU`, counts the same, and each notice it writes ("Terminal
   ... has been notified.") one more.
4. **An image's fixed cost isn't modeled.** A command govax does in Go
   where VMS runs an image (SHOW LOGICAL, HELP, REPLY) counts its lines
   only, not the image's activation and file I/O (A.4: 2 for SHOW, 3
   for REPLY, about 15 for HELP), which depend on what VMS's image does
   inside. A known difference, small beside a session's count.

## Part C — subtasks

1. Ctrl/T's line counts (Decision 1), with a test (done 2026-12-10).
2. The probe, `testdata/io162`: the script, run on the simh VAX, its
   answers recorded here (A.4) (done 2026-12-10).
2b. A second run for `$BRKTHRU` (A.4): a program calling `$BRKTHRUW`
   to its own terminal, shown and refused, its BUFIO and DIRIO from
   `$GETJPI` before and after; Decision 3 from it (done 2026-12-10).
3. Process 1's DCL and Go commands' terminal output counted (Decision
   2), held to the probe's numbers (done 2026-12-10).
4. `$BRKTHRU`'s writes counted as subtask 2b finds (Decision 3)
   (done 2026-12-10).
5. Docs: `corevms/iocount.go`'s list, `docs/VAX-VMS-INTERNALS.md` where
   it describes the counts (done 2026-12-10, with subtasks 3 and 4;
   USERS-GUIDE.md's Ctrl/T section too).

## Progress log

### 2026-12-10

- Subtask 1. `showStatus` counts one buffered I/O when `notice` shows
  the line. `multitest`'s `TestControlT_countsIO` types two Ctrl/Ts in
  the middle of a line and expects `IO=` one apart; it failed before
  (2 and 2).
- Subtask 2. `testdata/io162/io162.script`, run as Phase 150's probe
  was, with no exchange volume: S00 makes its files with CREATE.
  Dry-run on govax to check the script.
- Found by the dry run, and fixed: CREATE at the single-user console
  read the host's stream behind the terminal driver, so it echoed
  nothing and Ctrl/Z didn't end it (process 1's `InputReader` was nil).
  At a driven console it now reads SYS$INPUT as process 1's prompts and
  INQUIRE do (`dclshell`'s `readDrivenInput`); a procedure's data lines
  are read as before. `TestDrivenConsoleCreate`.
- Subtask 2 run by the author on the simh VAX (VMS 7.1), every case to
  `#### END`; `vax/io162.raw`. A.4 has its numbers: a line a buffered
  I/O, a read with its prompt one, a message a write per line, Ctrl/T
  one when shown and none when refused; `$BRKTHRU` hidden by REPLY's
  own I/O (subtask 2b). Decisions 1 and 2 confirmed, 3 deferred to 2b,
  4 added (an image's fixed cost not modeled). The first run printed a
  Python SyntaxWarning per `WAITRE` (`"\d"` in a plain string): harmless,
  the pattern unchanged; the script's backslashes escaped since.
- Subtask 3. Each line written through `console.TerminalOutput`, the
  single-user console's output at a driven terminal (process 1's DCL,
  the commands govax does in Go, the machine's own messages), counts a
  buffered I/O of process 1's (`corevms`'s `CountBufferedIO`); a
  program's output goes to the terminal's driver, not through it, and is
  counted where it is written, so nothing counts twice. Counted there,
  not by wrapping DCL's `Out`: some 30 tests read `Out` as the
  `*bytes.Buffer` they gave it. A console reading piped input (no
  driven terminal) counts nothing, a terminal VMS has no match for.
  `TestDrivenConsoleIOCounts` replays the probe's DCL cases (C01–C04,
  C06, C07) at a driven console and expects A.4's differences; before
  the change every one was short (SHOW TIME 2, want 4; the message 2,
  want 5). The probe's script on govax after it: WRITE, the message,
  INQUIRE, and Ctrl/T as VMS's; TYPE a line a line (10 more lines, 10
  more I/Os) without VMS's 6 for the image; SHOW LOGICAL, HELP, and
  REPLY their lines alone (Decision 4). USERS-GUIDE.md's Ctrl/T section
  and VAX-VMS-INTERNALS.md's 8.4 say what the count holds.
- Subtask 2b's script. BRK162 (`testdata/io162/brk162.mar`) measures
  with `$GETJPIW` around nothing, one `$BRKTHRUW` to its terminal
  (BRK$C_DEVICE, the name from `$GETDVIW` of TT), two, and one to the
  user SYSTEM (BRK$C_USERNAME), then reports each interval's deltas
  with the `$BRKTHRUW`'s status and IOSB. `io162b.script` types it with
  CREATE (no exchange volume), assembles, links, and runs it with the
  terminal BROADCAST, NOBROADCAST, SET BROADCAST=NOGENERAL, and
  BROADCAST again; `genscript.py` writes the script from the source, so
  they can't differ, and that no typed line wraps or trips a WAIT.
  govax's own system macros had everything it uses (`$BRKTHRUW_S`,
  `$GETJPIW_S`, `$GETDVIW_S`, `$FAO_S`, `$BRKDEF`, `$JPIDEF`,
  `$DVIDEF`). The first dry run named the image by a foreign command
  set from `F$PARSE`, which with no volume mounted gave govax
  `[000000]BRK162.EXE;`, no device, which RUN couldn't activate (a host
  default directory's corner, not VMS's); the program finds its
  terminal itself now, and the cases RUN it.
- Subtask 2b run by the author on the simh VAX, every case to
  `#### END`; `vax/io162b.raw`, its numbers A.5: one buffered I/O a
  terminal written, none refused, and the IOSB's status SS$_DEVOFFLINE
  when sent to none.
- Subtask 4. `$BRKTHRU` counts one buffered I/O for each terminal it
  counts as sent, and its IOSB's status is SS$_DEVOFFLINE when it sent
  to none (operator.go); REPLY counts each terminal written and each
  notice (reply.go). `TestBroadcast_ioCounts` replays A.5 (one, two,
  refused by class, refused by NOBROADCAST); before the change every
  check failed (+0 for each sent, `0001` for the refused). The wider
  suites unchanged. Still uncounted: SHUTDOWN's broadcasts and OPCOM's
  messages, which govax sends as the system, not as a process.

## Where things stand

Done 2026-12-10. What a process's terminal I/O adds to its counts
matches VMS 7.1's for DCL's reads and lines, messages, INQUIRE, Ctrl/T,
a program's lines, and `$BRKTHRU`; along the way, CREATE at the
single-user console reads its lines through the terminal driver, and
`$BRKTHRU`'s IOSB says SS$_DEVOFFLINE when no terminal took the message.

Follow-ups, none urgent:

- **An image's fixed cost** (Decision 4): a command VMS runs as an image
  and govax does in Go counts its lines only, not VMS's few I/Os for the
  image (A.4: SHOW 2, REPLY 3, TYPE 6 with its file, HELP about 15).
  TYPE.EXE, a real image in govax, counts its lines but not those 6.
- **SHUTDOWN's broadcasts and OPCOM's messages** are sent by govax as
  the system, counted for no process; on VMS, SHUTDOWN.COM's REPLY
  counts for the process running it, and OPCOM's for OPCOM.
- **Unconfirmed**: an idle terminal unit `$BRKTHRU` or REPLY counts as
  sent is counted as written; a `$BRKTHRU` that some terminals took and
  others refused gives SS$_NORMAL.
- **A console reading piped input** (no driven terminal) counts none of
  its DCL's lines: not an interactive terminal VMS has a match for.
- **F$PARSE with a host default directory** (no volume mounted) gives
  `[000000]NAME.TYPE;`, no device, which RUN can't activate (found in
  subtask 2b's first dry run; a corner of host files, not VMS's).
