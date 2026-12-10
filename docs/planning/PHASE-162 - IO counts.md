# Phase 162 — I/O counts

**Status:** planned 2026-12-10, from the author's report below. Subtask
1 (Ctrl/T's line) done 2026-12-10. Subtask 2 (the probe) written
2026-12-10, to be run on the simh VAX.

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

## Part B — decisions

1. **Ctrl/T's line counts one buffered I/O** for the process it is
   about, when the terminal shows it; the `IO=` shown is the count from
   before it. A line the terminal refuses counts nothing until the probe
   says otherwise (A.3).
2. **Process 1's terminal output is counted where DCL writes it**, on
   DCL's own output path, a line a buffered I/O, as a session's DCL
   already counts through `PutOutput`; not on the terminal's stream,
   which a program's `$QIO`s also reach and already count. The rule
   for paged output and messages from the probe.
3. **`$BRKTHRU` counts one buffered I/O for the sender** for each
   terminal it writes, as each would be a `$QIO` of its own; the rule
   for a refused terminal from the probe.

## Part C — subtasks

1. Ctrl/T's line counts (Decision 1), with a test (done 2026-12-10).
2. The probe, `testdata/io162`: the script, run on the simh VAX, its
   answers recorded here (A.4).
3. Process 1's DCL and Go commands' terminal output counted (Decision
   2), held to the probe's numbers.
4. `$BRKTHRU`'s writes counted (Decision 3).
5. Docs: `corevms/iocount.go`'s list, `docs/VAX-VMS-INTERNALS.md` where
   it describes the counts.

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
