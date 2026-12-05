# Phase 143 — Multiuser: the terminal driver's line editing

**Status:** planned 2026-12-05. Subtask 1, the survey, written 2026-12-05;
the author's review is pending.

This phase is part of the multiuser program (Phases 141 and 143–151). The
program's plan, survey, and decisions are in
[Phase 141](PHASE-141%20-%20multiuser.md); this doc refines that plan's
entry for Phase 143 ("Later phases — the subtasks as now seen"). Where the
two differ, this doc wins, and its progress log says why. The program's
"Rules for every commit" (Phase 141, Part C) apply to every subtask here.

Subtask 1 is a survey. It takes the code as it stands when the phase
begins, checks each requirement against it and against the manuals,
settles the open questions, and rewrites the requirements and subtasks as
the phase's decisions before any other work starts. Part A below is the
survey; Part B, the decisions, replaces the proposed requirements.

## Goal

govax becomes its own terminal driver for every terminal that is not the
single-user console. A read of such a terminal, whether DCL's prompt, an
image's `$QIO`, an RMS `$GET`, or LIB$GET_INPUT, is edited as VMS edits it:
echo, the line-editing keys, insert and overstrike, and command recall.
What is written to the terminal goes through an output queue that never
blocks the machine, with Ctrl/S, Ctrl/Q, and Ctrl/O obeyed. All of it is
tested on virtual lines, key by key.

Without `--multiuser`, nothing an oracle sees moves: the single-user
console keeps readline (Phase 141, Question 7). The Windows console's
program reads are the first real user of the new editor.

## Starting point

What Phase 141 left, and what this phase builds on:

- **Terminals on lines.** `corevms.Terminal` (`termobj.go`) talks to a
  `corevms.Line` (`line.go`): keys, output, size, type, hang-up, and a
  wake-up. `VirtualLine` is the scripted line for tests. Each Terminal has
  its own input buffer and read queue (`terminal.go`).
- **Output is still a direct write.** `Terminal.write` writes to the line
  at once. A slow or held line would hold the machine (Phase 141, A.3
  finding 5).
- **Nothing reads a line's size or type yet.**
- **SET TERMINAL exists** (`internal/dclcmd/terminal.go`,
  `corevms/ttsettings.go`), with qualifiers for `/ECHO`, `/WIDTH`,
  `/PAGE`, `/LINE_EDITING`, `/INSERT`, and the rest of the
  characteristics, kept in the device record. Nothing obeys them when a
  line is read.
- **There is no RECALL command.** The console's recall is readline's,
  saved per account in a history file (`cmd/govax/history.go`; finding
  17).
- **A partial line discipline exists** for the Windows console
  (`cmd/govax/linediscipline.go`): echo, DEL, Ctrl/U, Ctrl/Z, Ctrl/C, and
  Ctrl/Y.

## Governing decisions (Phase 141)

- **Decision 8, govax's own line editor, `internal/ttline`.** A leaf
  package: a state machine from keys to an edited line and the bytes to
  echo, with no goroutines and no I/O. The Terminal runs it under its own
  lock, on the connection's goroutine, only while a read is active. Keys
  typed with no read wait in the type-ahead unechoed and are edited when a
  read takes them. Ctrl/C, Ctrl/Y, Ctrl/O, Ctrl/S, Ctrl/Q, and Ctrl/T act
  at once, read or no read. DCL's recall buffer is the session's own, in
  memory.
- **Decision 2, the mode.** Groundwork is tested on virtual lines, on the
  instruction-count clock.
- **The rule for connection goroutines** (Part C): a connection's
  goroutine touches a Terminal's queues, under its lock, and raises the
  wake-up. It calls nothing else. `go test -race` runs on every package
  that has such goroutines.

## Sources

- The *OpenVMS User's Manual* (`OVMS_731_USERS.pdf`, 7.3-1): section 2.7
  (recalling commands), 2.8 (editing the command line), and 2.10 with
  tables 2–1 to 2–5 (the key sequences). Read for this survey.
- The OpenVMS 7.3-1 *DCL Dictionary* (`OVMS_731_dcl_dictionary-n-z.txt`):
  RECALL (DCLII–47) and SET TERMINAL. Read for this survey.
- *VAX/VMS Internals and Data Structures*, section 19.4: the terminal
  driver, full-duplex writes during a read (19.4.1), and the type-ahead
  buffer (19.4.3). Read for this survey.
- Phase 141, section A.6, the list of keys that the plan started from.
- **Not in the library:** the *OpenVMS I/O User's Reference Manual*, whose
  terminal driver chapter defines the read modifiers, the terminator masks,
  and "read all". The plan named it as a source, but no copy is in
  `~/Documents/Technical Doc/VMS/`. The rules in Decision 8 that depend on
  it are marked unconfirmed until a copy is found or the probe settles them
  (Question 1 for the review).

# Part A — The survey

## A.1 The read paths as they stand

Every read of a terminal by a process other than process 1's DCL already
goes through the Terminal, in four paths:

| Path | Code | How it waits | How it reads |
|---|---|---|---|
| LIB$GET_INPUT, a subprocess's DCL commands and INQUIRE | `export.go` `readTerminalInput` (`ReadInputLine`, `ReadCommandLine`) | `awaitTerminal`, ending at `lineEnd` (CR, LF, Ctrl/Z) | `readTerminalLine` |
| RMS `$GET` of the terminal | `rms.Context.AwaitTerminal` and `TerminalDone` | `awaitTerminal` | RMS reads `ConsoleIn`, the Terminal's buffer |
| DECC$GETS and the EXE input shims | `input.go` `readSharedConsoleLine` | `awaitTerminal`, ending at a newline | `readConsoleLine` |
| A `$QIO` read | `ttdriver.go` `terminalRead` | `queueTerminalRead`; the request pends and `serviceTerminal` completes it | `readQIOLine`, ending at the read's terminator set |

All four read through one `bufio.Reader` per Terminal (`Terminal.reader`),
which pulls bytes from the Line. All four ask `lineReady` whether a whole
line is in that buffer. The prompt is written when the read reaches the
head of the queue (`promptHead`).

Process 1's DCL is the exception. Its prompt is readline's, and INQUIRE,
READ, and the other prompts read the console's input directly
(`Interpreter.ReadReply`), with the echo turned off at the host for
`SET TERMINAL/NOECHO` (`TerminalEcho`). A subprocess's DCL reads through
`ReadCommandLine` and ignores NOECHO.

**Finding.** The four paths need not change shape. If the bytes that the
Terminal's buffer holds are *finished lines*, already edited, each with its
terminator, then `lineReady` and the four readers work as they do now.
What changes is where the buffer's bytes come from: from the editor, not
straight from the Line.

## A.2 Two kinds of terminal

Today every Line is *pulled*: the machine reads it through the Terminal's
buffer, and the editing (if any) was done by the host before govax saw
the bytes. On the Unix console the host's terminal driver cooks a
program's read; readline edits the prompt. On the Windows console
`lineDiscipline` cooks the keys beneath the pump.

Decision 8 needs the opposite for a remote line: the line's own goroutine
*pushes* each key into the Terminal, which edits and echoes it at once,
whether or not the machine is running. So there are two kinds of
Terminal:

- **Host-edited**: the single-user console. The host (or readline, or the
  Windows discipline) edits; the Terminal pulls finished lines. Nothing
  changes here, by the rule that no oracle moves.
- **Driven**: govax is the terminal driver. The Line pushes raw keys. The
  Terminal has a lock, type-ahead, the editor, and an output queue. The
  virtual lines of this phase's tests are the first; the multiuser
  console (Phase 145) and SSH lines (Phase 147) follow.

`VirtualLine` as Phase 141 made it is a pulled line, and Phase 141's tests
feed it whole lines. It stays as it is; a driven virtual line is new.

## A.3 The keys, checked against the User's Manual

The 7.3-1 User's Manual's tables 2–1 to 2–5 and sections 2.7 and 2.8 list
more keys than A.6 did, and add three rules that A.6 lacked:

- **Line editing is a characteristic** (`SET TERMINAL/LINE_EDITING`,
  `TT2$M_EDITING`). Without it, only the old keys work: DEL, Ctrl/U
  ("cancel an entire line"), Ctrl/R, Ctrl/X, and Tab. The cursor keys,
  insert mode, Ctrl/J, and recall need it.
- **The mode resets at each line.** Ctrl/A switches between insert and
  overstrike "for a single command line"; "the default mode (as set with
  the SET TERMINAL/LINE_EDITING command) is reset at the beginning of each
  line." SET TERMINAL/INSERT and /OVERSTRIKE set the default, and
  overstrike is the default's default.
- **Recall holds 20 lines on a VAX.** "On OpenVMS VAX systems, the recall
  buffer holds up to 20 previously entered commands. On OpenVMS Alpha
  systems ... up to 254" (2.7; table 2–3 says the same). The DCL
  Dictionary's 254 lines and 4 KB are Alpha's.

The keys, as the manual gives them, and how this plan reads each:

| Key | Sends | With line editing | Without | Source |
|---|---|---|---|---|
| Delete (`<X]`) | DEL, 0x7F | Erases the character left of the cursor | Erases the last character | 2.8.2 ("Backspace", the key a VT keyboard marks `<X]`) |
| Ctrl/A, F14 | 0x01, `CSI 26~` | Insert or overstrike, for this line | A control character | Table 2–4 |
| Ctrl/B, Up | 0x02, `CSI A`, `SS3 A` | The previous line in the recall buffer | A control character | 2.7.1, table 2–3 |
| Down | `CSI B`, `SS3 B` | The next line in the recall buffer | — | 2.7.2 |
| Ctrl/D, Left | 0x04, `CSI D`, `SS3 D` | Cursor left | A control character | Table 2–4 |
| Ctrl/E | 0x05 | Cursor to the end of the line | A control character | Table 2–4 |
| Ctrl/F, Right | 0x06, `CSI C`, `SS3 C` | Cursor right | A control character | Table 2–4 |
| Ctrl/H, F12 | 0x08, `CSI 24~` | Cursor to the start of the line | Data | Table 2–4 |
| Ctrl/I, Tab | 0x09 | A tab, data, to the next stop of 8 | The same | Table 2–4 |
| Ctrl/J, F13 | 0x0A, `CSI 25~` | Erases the word left of the cursor | Data (a line feed) | Table 2–4 |
| Ctrl/K | 0x0B | Data (a vertical tab) | The same | Table 2–4 |
| Ctrl/L | 0x0C | Ignored | Data (a form feed) | Table 2–4 |
| Ctrl/R | 0x12 | Redisplays the line, the cursor where it was | Redisplays the line | Table 2–4 |
| Ctrl/U | 0x15 | Erases from the start of the line to the cursor | Cancels the line | 2.8.2, table 2–4 |
| Ctrl/V | 0x16 | The next key loses its editing meaning | — | Table 2–4 |
| Ctrl/X | 0x18 | Cancels the line and empties the type-ahead | The same | Table 2–4 |
| Return | 0x0D | Ends the line | The same | Table 2–1 |
| Ctrl/Z, F10 | 0x1A, `CSI 21~` | Ends the input | The same | Table 2–1 |
| Ctrl/C, Ctrl/Y, F6 | 0x03, 0x19, `CSI 17~` | Interrupt | The same | Table 2–2 |
| Ctrl/O | 0x0F | Output off and on, echoed "Output off" and "Output on" | The same | Table 2–5 |
| Ctrl/S, Ctrl/Q | 0x13, 0x11 | Hold and release output | The same | Table 2–5 |
| Ctrl/T | 0x14 | A status line, only after SET CONTROL=T | The same | Table 2–2 |
| Ctrl/W | 0x17 | "Refreshes the screen display" | — | Table 2–5 |

What the table changes in A.6's list:

- **New keys**: Ctrl/I, Ctrl/K, Ctrl/L, Ctrl/V, Ctrl/W, and the function
  keys F6, F10, F12, F13, and F14. On a VT220 in VT200 mode and in xterm,
  F6 sends `CSI 17~`, F10 `CSI 21~`, F12 `CSI 24~`, F13 `CSI 25~`, and F14
  `CSI 26~`.
- **Ctrl/J is a line feed.** Today a host line feed is RETURN
  (`readTerminalByte`), because a host's cooked input ends its lines with
  one. On a driven line, Return sends CR and a line feed is Ctrl/J, the
  word erase. Tests of driven lines therefore type `"\r"`.
- **Ctrl/H is not Backspace.** On VMS, 0x08 moves to the start of the line.
  A PC keyboard's Backspace key sends DEL in every terminal emulator that
  this plan expects (macOS Terminal, iTerm2, xterm, and the Windows
  console's translation in `consolekeys.go`), so Backspace still erases.
  The Windows discipline today treats 0x08 as an erase (Question 5).
- **Ctrl/W is an application's.** The screen it refreshes belongs to a
  screen program (SMG, EVE). The plan reads it as an ordinary control
  character, a terminator in the default set (unconfirmed).
- **Ctrl/T needs SET CONTROL=T**, which govax's DCL already keeps
  (`dclcontroly.go`, `ControlTEnabled`).

The echoes that the DEVIATIONS entry "The control keys" records as
confirmed on simh (2026-10-06) stand: Ctrl/C and Ctrl/Y echo
`*Interrupt*`, and Ctrl/Z on an empty line echoes `*Exit*`. The bytes that
each editing key echoes are not in any manual; the probe (subtask 8)
records them.

## A.4 What the Internals book adds

Section 19.4 of *VAX/VMS Internals and Data Structures* settles two rules
that the plan had left open:

- **Type-ahead** (19.4.3). "A type-ahead buffer is allocated from nonpaged
  pool for each terminal. The size of the type-ahead buffer is determined
  by the SYSBOOT parameter TTY_TYPAHDSZ. Every character typed is placed
  into the buffer, even if a read request is active." With HOSTSYNC, the
  driver sends XOFF when the buffer is within 8 characters (or
  TTY_ALTALARM) of full, and XON when it is empty. The defaults of
  TTY_TYPAHDSZ, TTY_ALTYPAHD, and TTY_ALTALARM are in no manual at hand.
- **Writes during a read** (19.4.1). A write to a full-duplex terminal is
  queued if a write is in progress. If a read is in progress, the write
  starts "if the buffer header specifies write breakthrough" or "if no
  read data has echoed yet"; otherwise it is queued. So a program's
  output never lands in the middle of a line being typed: it waits until
  the line is ended, unless it is a breakthrough write (a broadcast).

The second rule is simpler than what the console does now
(`promptOutput`, which redraws readline's line around each write), and it
is VMS's. It governs driven terminals.

## A.5 The DCL Dictionary: RECALL and SET TERMINAL

**RECALL** (7.3-1): `RECALL [command-specifier]`, with `/ALL
[command-specifier]`, `/ERASE`, `/INPUT=filespec`, `/OUTPUT=filespec`, and
`/PAGE`. A number recalls that command, 1 being the most recent; leading
characters recall the most recent command that begins with them. The
command "is displayed but not processed": it becomes the next command
line, to be edited or entered. RECALL itself is never stored. "Input to
the INQUIRE command in command procedures is also placed in the recall
buffer." `/INPUT` and `/OUTPUT` default the type to `.LIS`. `/ERASE` with
`/INPUT` erases first; with `/OUTPUT`, after. `/INPUT` and `/OUTPUT` are
incompatible with `/ALL` and `/PAGE`. Whether VMS 7.1 had `/INPUT`,
`/OUTPUT`, and `/PAGE` is not known.

**SET TERMINAL**, the qualifiers that bear on this phase:

| Qualifier | The Dictionary's rule |
|---|---|
| `/ECHO` (default) | The terminal displays the input it receives. |
| `/LINE_EDITING` | "Advanced line-editing features": Return and Ctrl/Z are terminators, "as are escape sequences". |
| `/INSERT`, `/OVERSTRIKE` (default) | The default editing mode; Ctrl/A switches. |
| `/TYPE_AHEAD` (default) | With `/NOTYPE_AHEAD` the terminal "accepts input only when a program or the system issues a read". |
| `/ALTYPEAHD` | A type-ahead buffer of TTY_ALTYPAHD characters. Needs `/TYPE_AHEAD`; takes effect at the next login. |
| `/WIDTH`, `/WRAP` (default) | With WRAP, "a carriage return and line feed are generated when the value of the /WIDTH qualifier is reached." |
| `/TTSYNC` (default) | Ctrl/S stops output, Ctrl/Q resumes it. |
| `/HOSTSYNC` | The driver sends Ctrl/S and Ctrl/Q when its input buffer fills and empties. |
| `/ESCAPE` | Escape sequences are validated. |
| `/LOWERCASE` | With `/NOLOWERCASE`, input is translated to uppercase. |
| `/PASTHRU` | Everything typed is passed to the program as data. |

The User's Manual's SHOW TERMINAL example (2.8) shows a terminal's usual
characteristics: Echo, Type_ahead, Lowercase, Tab, Wrap, Scope, Broadcast,
Hostsync, TTsync, Eightbit, Line Editing, Overstrike editing, ANSI_CRT,
Advanced_video, DEC_CRT, DEC_CRT2, Edit_mode.

## A.6 The `$QIO` read modifiers as they stand

`ttdriver.go` acts on `IO$M_CVTLOW`, `IO$M_PURGE`, and `IO$M_TIMED` with a
zero time limit. It accepts `IO$M_NOECHO`, `IO$M_TRMNOECHO`,
`IO$M_NOFILTR`, `IO$M_REFRESH`, `IO$M_ESCAPE`, and `IO$M_DSABLMBX` and
ignores them (DEVIATIONS, "Terminal `$QIO` simplifications"). A nonzero
time limit waits with no limit. `IO$_TTYREADALL`, `IO$_READLBLK`, and
`IO$_READPBLK` are read as `IO$_READVBLK`. On writes, `IO$M_CANCTRLO`,
`IO$M_NOFORMAT`, and `IO$M_BREAKTHRU` are accepted and ignored. There is
no item-list read (`IO$M_EXTEND`, the `TRM$_` items); `vmsdef` has no
`TRM$` symbols.

## A.7 Line ends, and what the probe can compare

VMS and govax end lines differently. VMS writes a line feed before a line
and a carriage return after it, and the RETURN that ends a read echoes as
a carriage return. govax's terminal is written a line and then a newline
(`terminalText`, `rms.PrintTerminalText`). On a host terminal the host's
driver turns each newline into CR LF. A driven line has no host driver
beneath it, so its output must make that translation itself. The bytes
around a line end therefore differ from VMS's in order, not in effect.
The probe's oracle compares each key's echo byte for byte, and the bytes
around a line end only after both sides are reduced to the same
convention.

# Part B — Decisions

Proposed; each is the author's to change. "Unconfirmed" marks a rule that
no manual at hand settles. Each becomes an entry in DEVIATIONS.md when the
subtask that implements it lands, and the probe (subtask 8) checks it
where one console session can.

1. **Two kinds of terminal** (A.2). A Terminal is *driven* when its Line
   pushes keys: a new interface, `KeyLine` (working name), whose
   `SetKeys(func([]byte))` gives the line the Terminal's key handler, to
   call on the line's own goroutine. Only a driven Terminal has the lock,
   type-ahead, the editor, and the output queue. The single-user console
   stays host-edited and unchanged. `VirtualLine` stays a pulled line;
   `NewDrivenVirtualLine` (working name) makes one that pushes.

2. **`internal/ttline`, the editor.** A leaf package. `Begin` starts a line
   with the read's parameters: the prompt, the most characters it takes,
   its terminator test, echo on or off, line editing on or off, the
   default mode, "no filter", escape sequences as terminators, the width
   and the column where the prompt starts, and a recall source. `Key`
   takes one byte and returns the bytes to echo and, when the line ends,
   the line, its terminator, and why it ended. It handles the keys of
   A.3's table, both columns. It keeps the line as bytes, as VMS does, but
   moves the cursor and erases over a whole UTF-8 character, so that the
   screen and the line agree on a terminal that sends UTF-8 (govax's
   choice). The echo of each key is a table in the package, so that the
   probe's bytes can be matched without changing the editor's logic.

3. **Line editing on and off.** With `TT2$M_EDITING` the editor handles
   every key of A.3's table. Without it, only the "Without" column: DEL,
   Ctrl/U (which cancels the line), Ctrl/R, Ctrl/X, and Tab; other control
   characters are data or terminators by the read's terminator set.

4. **Escape sequences.** The editor parses `CSI` (`ESC [`) and `SS3`
   (`ESC O`) sequences. The arrows and F12 to F14 are editing keys; F6 is
   Ctrl/Y and F10 is Ctrl/Z (unconfirmed that the driver, not DCL, maps
   them). Any other sequence ends the read when the read has
   `IO$M_ESCAPE` or the terminal has `TT$M_ESCAPE`, the whole sequence its
   terminator; otherwise it is dropped, as `lineDiscipline` drops it now
   (unconfirmed).

5. **Recall.** The editor's recall walks a list that its caller supplies,
   from the newest line back; Down walks forward, and past the newest
   gives an empty line (unconfirmed). Its position starts afresh at each
   read. DCL's reads supply the session's recall buffer: 20 lines (A.3),
   kept in memory, RECALL never stored in it, and INQUIRE's replies stored
   (A.5). Every other read of a driven terminal recalls from the
   terminal's own buffer of one line, the last line read (unconfirmed:
   the probe checks whether a program's read on VMS recalls at all, and
   how far).

6. **RECALL.** `RECALL [n | text]`, `/ALL [text]`, `/ERASE`,
   `/INPUT=file`, `/OUTPUT=file`, and `/PAGE`, by the Dictionary's rules
   (A.5), in `console.dcl` and HELP. The recalled command becomes the next
   command line, shown after the prompt to be edited or entered. In a
   driven session it is the editor's starting text. On the single-user
   console it is readline's default text (`ReadLineWithDefault`), the
   buffer being the console's history (Question 2). The messages for a
   number out of range and for no match are the probe's to record.

7. **The active read on a driven Terminal.** When a read reaches the head
   of the Terminal's queue (where `promptHead` writes the prompt today),
   the machine's side arms the editor with the read's parameters and
   prompt, under the Terminal's lock, and the editor takes the type-ahead
   first. The line's goroutine hands each key to the Terminal: the keys
   of Decision 9 first; then the editor, if a read is armed; otherwise
   the type-ahead, unechoed. A finished line, with its terminator, goes
   into the buffer that the four read paths already read (A.1), the read
   is disarmed, and the wake-up is raised. `lineReady` on a driven
   Terminal means "a finished line is there". A read that reaches its
   most characters ends with no terminator, as `readQIOLine` already
   treats it. A hang-up ends the armed read: a `$QIO` read completes with
   SS$_HANGUP and the other paths see the end of the input (unconfirmed).

8. **The `$QIO` modifiers** (A.6), on a driven Terminal:

   | Modifier | Effect |
   |---|---|
   | `IO$M_NOECHO` | Nothing of the line is echoed. |
   | `IO$M_TRMNOECHO` | The terminator is not echoed. |
   | `IO$M_NOFILTR` | DEL, Ctrl/U, Ctrl/R, and Ctrl/X are data, not edits (unconfirmed). |
   | `IO$M_PURGE` | The type-ahead is emptied when the read is armed. |
   | `IO$M_TIMED` | p3 seconds; when they pass, SS$_TIMEOUT with what was typed. 0 reads the type-ahead only, as now. |
   | `IO$M_ESCAPE` | Decision 4. |
   | `IO$M_CVTLOW` | As now. |
   | Terminator mask | As now. The editing keys act before the mask; a key after Ctrl/V goes to the mask (unconfirmed). |
   | `IO$_TTYREADALL`, `IO$_TTYREADPALL` | No editing: every key but a terminator is data (unconfirmed). |
   | `IO$M_REFRESH`, `IO$M_DSABLMBX` | No effect, as now. |
   | Write: `IO$M_CANCTRLO` | Cancels Ctrl/O before the write (Decision 11). |
   | Write: `IO$M_BREAKTHRU` | Goes out ahead of a read's echo; the line being typed is shown again after it (Decision 11). |
   | Write: `IO$M_NOFORMAT` | No line-end translation and no wrap. |

   A timed read with a nonzero limit is implemented for every terminal,
   the host-edited console too, where it now waits forever. That is the
   phase's one change to single-user behavior, logged when it lands.
   Item-list reads (`IO$M_EXTEND`) stay unsupported.

9. **Keys that act at once** on a driven Terminal, read or no read:

   - Ctrl/C and Ctrl/Y: Phase 141's `Terminal.Interrupt`. They also cancel
     the line being edited and empty the type-ahead, and echo
     `*Interrupt*` (confirmed).
   - Ctrl/O: output off or on, echoed as the User's Manual gives it
     ("Output off", "Output on"; the probe records the bytes).
   - Ctrl/S and Ctrl/Q: hold and release the output queue, with TTSYNC.
     Nothing is echoed.
   - Ctrl/T: if the attached process's DCL has CONTROL=T, a hook that
     Phase 150 fills with the status line; otherwise an ordinary
     character (unconfirmed).
   - Ctrl/X: empties the type-ahead, and cancels the line if a read is
     armed.

10. **Type-ahead.** A driven Terminal holds TTY_TYPAHDSZ characters, or
    TTY_ALTYPAHD with ALTYPEAHD. The defaults are VMS's, read from SYSGEN
    by the probe; until then 78 and 200 (unconfirmed). A key that finds
    the type-ahead full is dropped and BEL is echoed (unconfirmed; no XOFF
    is sent, since neither a virtual line nor SSH needs it). With
    NOTYPEAHD a key typed while no read is armed is dropped (A.5).
    Question 3 asks whether govax should be more generous.

11. **The output queue.** A driven Terminal's writes go into a queue,
    which a goroutine per Terminal drains to the line: a connection
    goroutine under Part C's rule. On the way, a newline becomes CR LF
    (unless NOFORMAT), and the column is tracked, for WRAP and for the
    column where a read's prompt starts. While an armed read has echoed
    something, the queue is not drained, except for breakthrough writes,
    after which the line being typed is shown again (A.4). The writer
    waits in the scheduler while the queue is above its high-water mark,
    as a subprocess's DCL waits for a full mailbox, until it drains below
    the low-water mark. Proposed marks: 4,096 and 1,024 bytes, measured in
    subtask 5 and logged as govax's choice. Ctrl/S holds the drain, echo
    included; Ctrl/Q releases it. Ctrl/O discards writes, not echo, until
    Ctrl/O is typed again or a write has `IO$M_CANCTRLO`. A DCL prompt
    cancels Ctrl/O (unconfirmed). The host-edited console keeps its direct
    writes and `promptOutput`.

12. **Characteristics obeyed** on a driven Terminal, read from the device
    record when a read is armed: NOECHO, EDITING, INSERT, NOTYPEAHD,
    ALTYPEAHD, the width and page, WRAP (for echo and for output: CR LF
    at the width), LOWERCASE (NOLOWERCASE makes input uppercase), TTSYNC,
    and ESCAPE. A new driven terminal starts with the characteristics of
    A.5's SHOW TERMINAL example, type VT100, 80 by 24, unless its line
    reports a size. A line that reports a new size (a resized window)
    sets the width and page again (govax's choice: VMS has no resize).
    SHOW TERMINAL is Phase 150's. Hardcopy (NOSCOPE) echo is out of
    scope: a driven terminal is a scope.

13. **The Windows console.** `lineDiscipline` keeps its place beneath the
    pump, giving it cooked lines, and hands its editing to `ttline`: a
    read with no length limit, the terminators Return and Ctrl/Z, line
    editing on, and the one-line recall of Decision 5. The visible changes
    are the keys gained, and Ctrl/H, which moves to the start of the line
    instead of erasing (Question 5).

14. **The Unix console** keeps the host's cooked mode for programs' reads
    and readline for the prompt (open question 4).

15. **The probe's comparison** (A.7). The oracle replays the probe's keys
    on a driven virtual line and compares each key's echo byte for byte.
    Around a line end, both sides are first reduced to one convention.

## Answers to the open questions

1. **The recall buffer's size.** 20 lines on a VAX: the User's Manual
   says so twice (section 2.7 and table 2–3). The DCL Dictionary's 254
   lines and 4 KB are Alpha's. The probe confirms it on the author's VAX
   (25 commands, then RECALL/ALL).
2. **The type-ahead.** One buffer per terminal, TTY_TYPAHDSZ characters,
   every key passing through it (Internals 19.4.3). When it is full, VMS
   sends XOFF with HOSTSYNC; what happens to a key that still comes is not
   stated. Decision 10 takes the sizes from the probe's SYSGEN SHOW and
   drops the extra keys with a bell (unconfirmed).
3. **The output queue's water marks.** 4,096 and 1,024 bytes, proposed;
   measured in subtask 5 and logged as govax's choice (Decision 11).
4. **The editor on the Unix console's program reads.** No: only on
   Windows, where a discipline already runs (Decisions 13 and 14). The
   close-out decides Phase 141's Question 7.
5. **Ctrl/T's status line.** Phase 150 writes it. This phase routes the
   key, and only when the attached process's DCL has SET CONTROL=T
   (Decision 9).

## Questions for the review

1. **The I/O User's Reference Manual.** It is not in the library. Should
   the author add DIGITAL's 7.3 edition, or may the survey use VSI's
   public online edition, as it uses VSI's LIB$ and system services
   pages? Until one is read, Decision 8's rules for `IO$M_NOFILTR`,
   "read all", the terminator mask against the editing keys, and
   SS$_HANGUP are unconfirmed.
2. **RECALL on the single-user console.** Proposed: RECALL works there
   too, over the console's DCL history (`modeHistories`). It numbers the
   latest 20 lines, as a VAX does, although Up still reaches all 500
   lines kept. `/ERASE` empties the history file as well as the memory,
   because the manual advises erasing after typing a password. Or should
   RECALL exist in driven sessions only?
3. **The type-ahead's size.** VMS's 78 characters mean that text pasted
   into a session while a command runs is cut at 78 characters, as on
   VMS. Proposed: keep VMS's sizes, with SET TERMINAL/ALTYPEAHD for more,
   and say so in MANUAL.md. Or should govax default to a larger buffer?
4. **Wrapping program output.** VMS's driver breaks output at the width
   when WRAP is set (A.5). Proposed: a driven terminal does the same,
   since it tracks the column anyway; the author checks it in a real
   terminal emulator, where the emulator also wraps.
5. **Ctrl/H on the Windows console.** With `ttline`, Ctrl/H moves to the
   start of the line, as on VMS, instead of erasing. The Backspace key
   sends DEL and still erases. Is the change acceptable?

## Subtasks

1. **Survey.** Read the terminal code as it stands, check each key against
   the User's Manual and each `$QIO` modifier against the manuals at hand,
   settle the open questions, and rewrite the requirements as decisions,
   with the unconfirmed rules marked. The author reviews the result.
   (Written 2026-12-05; review pending.)
2. **`internal/ttline`, the editor** (Decisions 2–4): the state machine,
   both columns of A.3's table, insert and overstrike, the cursor, erasing,
   Ctrl/V, Ctrl/R, escape sequences, wrapping at the width, and the echo
   table. A table-driven test for each key: the line before, the key, the
   line after, and the echo, in both modes, at the end and in the middle of
   a line. No goroutines, no I/O.
3. **Recall and RECALL** (Decisions 5 and 6): the editor's recall over a
   supplied list; the session's buffer in DCL; the RECALL command in the
   grammar, in HELP, and on the single-user console as Question 2 decides.
4. **The driven Terminal and its active read** (Decisions 1, 7–10):
   `KeyLine` and a driven virtual line; the Terminal's lock and
   type-ahead; arming the head read; the four read paths over finished
   lines; the `$QIO` modifiers, timed reads on every terminal; a hang-up;
   the keys that act at once. `go test -race` on corevms.
5. **The output queue and flow control** (Decision 11): the queue and its
   drain, CR LF and the column, writes held during a read, breakthrough,
   the water marks measured and the writer's wait, Ctrl/S and Ctrl/Q,
   Ctrl/O and `IO$M_CANCTRLO`.
6. **Characteristics obeyed** (Decision 12): read at each arm; a driven
   terminal's default characteristics; the width and page from the line
   and on a resize. SHOW TERMINAL stays in Phase 150.
7. **The Windows console** (Decision 13): `lineDiscipline` over `ttline`.
   Its tests stay; the Windows build is checked by cross-compiling.
8. **Probe.** A console session on the author's VAX, captured as the bytes
   that the terminal receives, not the screen they produce, with the
   cases below. Its output is replayed on a driven virtual line as an
   oracle test (Decision 15). One console session is enough, so the
   one-login limit of the author's simh VAX (Phase 141, "Probes") does
   not affect it.
9. **Documents.** VAX-VMS-INTERNALS.md (the terminal driver's editing and
   output queue), MANUAL.md (the line-editing keys, RECALL, the SET
   TERMINAL qualifiers that now take effect), and HELP, each following
   `docs/planning/STYLE-GUIDE.md`; the DEVIATIONS.md entries still open.

## Probe cases (subtask 8)

At the DCL prompt, with the bytes captured:

- Each key of A.3's table, in overstrike and insert mode, at the end and
  in the middle of a line, with line editing on; then DEL, Ctrl/U, and
  Ctrl/R with SET TERMINAL/NOLINE_EDITING.
- RETURN's echo, and Ctrl/Z's on an empty line and after text.
- Ctrl/V followed by Ctrl/D, by Ctrl/H, and by Ctrl/U.
- An unknown escape sequence (PF1) at the prompt.
- Recall: 25 commands, RECALL/ALL; Up past the oldest and Down past the
  newest; RECALL n, RECALL text, RECALL with a number out of range and
  with no match; RECALL/ERASE.
- Ctrl/O during a long TYPE, and whether the next prompt cancels it.
- Ctrl/T with SET CONTROL=T and with SET NOCONTROL=T.
- Ctrl/X with keys typed ahead during `WAIT 00:00:05`.
- Type-ahead overflow: 100 characters typed during `WAIT 00:00:10`.
- A subprocess (SPAWN/NOWAIT) writing while a line is half typed.
- `MCR SYSGEN SHOW TTY_TYPAHDSZ`, `TTY_ALTYPAHD`, `TTY_ALTALARM`,
  `TTY_DEFCHAR`, and `TTY_DEFCHAR2`; SHOW TERMINAL at the console.

From a small MACRO program's `$QIOW` reads: Up and Ctrl/B in a program's
read after a line was read; `IO$M_NOECHO`, `IO$M_TRMNOECHO`,
`IO$M_NOFILTR` with DEL and Ctrl/U, `IO$M_ESCAPE` with an arrow key,
`IO$M_TIMED` with a 5-second limit and part of a line typed,
`IO$_TTYREADALL`, and a terminator mask that names Ctrl/D.

## Tests

- Every key, in both modes and with line editing on and off, by table
  (subtask 2).
- Reads on driven virtual lines: type-ahead taken first, a terminator
  mask, a timed read, a no-echo read, a purge, a hang-up in the middle of
  a line, a full type-ahead.
- Two terminals at once: an edited read on one while the other's output
  is held by Ctrl/S, the machine running meanwhile.
- A write held during a read with echoed characters, released when the
  read ends; a breakthrough write that is not held.
- `go test -race` on corevms and on every package that feeds a line.

## Hands-on checks by the author

The author offered (2026-12-05) to test as an end user what automated
tests cannot confirm. When a subtask below reaches one of these, it is
tested as far as code can test it, the author receives a short checklist
(what to run, what to look for), and the result is recorded in the
progress log. A behavior is not marked verified until the author reports
it.

- Line editing at a real terminal emulator (macOS Terminal, iTerm2, or xterm): each key's effect on screen in insert and overstrike mode, the arrow keys, and recall.
- Ctrl/S and Ctrl/Q holding and releasing a long TYPE, and Ctrl/O discarding it.
- The Windows console's program reads after `lineDiscipline` is replaced (subtask 7), which this machine cannot run.
- Wrapping at the width, where the emulator wraps too (Question 4).

A driven terminal at a real emulator needs a way to put the host's
terminal on a driven Terminal before Phase 145 makes the multiuser
console one. Subtask 4 adds a test hook for it, not a user feature.

## Out of scope

- Broadcast messages arriving in the middle of a line (Phase 150), beyond
  the breakthrough write and the redisplay of the line after it.
- The single-user console's prompt, which keeps readline.
- An editor for files (future work, Phase 141).
- Item-list reads (`IO$M_EXTEND`, `TRM$_`), DEFINE/KEY, hardcopy echo,
  and the HOSTSYNC XOFF.

## Where things stand

The survey (subtask 1) is written and waits for the author's review of
Part B and the five questions. Next: subtask 2, `internal/ttline`, once
the review is in.

## Progress log

- **2026-12-05** — Planned from Phase 141's entry for this phase, at the
  author's request, with subtask 1 a survey that brings the plan up to
  date and settles its requirements.
- **2026-12-05** — The probe (subtask 8) needs only the console, so the
  one-login limit of the author's simh VAX (Phase 141, "Probes") does not
  affect it.
- **2026-12-05** — "Hands-on checks by the author" added: what the
  author, who offered to test as an end user, is to confirm where
  automated tests cannot.
- **2026-12-05** — Subtask 1, the survey, written. Read `termobj.go`,
  `line.go`, `terminal.go`, `ttdriver.go`, `input.go`, `export.go`,
  `ttsettings.go`, `dclcmd/terminal.go`, `dclshell`'s terminal reads, and
  `cmd/govax`'s `hostline.go`, `attention.go`, `promptout.go`,
  `linediscipline.go`, `consolekeys.go`, and `history.go`; the User's
  Manual's sections 2.7 to 2.10, the DCL Dictionary's RECALL and SET
  TERMINAL, and the Internals book's section 19.4. Findings that change
  the plan: two kinds of terminal (A.2), so that the single-user console
  is untouched and the four read paths keep their shape (A.1); keys that
  A.6 lacked, and line editing as a characteristic (A.3); a VAX recall
  buffer of 20 lines, not 254; the Internals book's rule that a write
  waits for a read with echoed characters (A.4), which replaces a redraw;
  Ctrl/J as a line feed on a driven line; and the line-end convention
  that the probe's comparison must allow for (A.7). The proposed
  requirements are replaced by Part B's decisions, and the subtasks and
  tests are revised to match. The I/O User's Reference Manual, named as a
  source, is not in the library (Question 1).
