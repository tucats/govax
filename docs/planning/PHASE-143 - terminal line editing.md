# Phase 143 — Multiuser: the terminal driver's line editing

**Status:** done 2026-12-05. Subtask 1, the survey, was reviewed by the
author on 2026-12-05; subtasks 2 to 9 followed the same day.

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
- VSI's *OpenVMS I/O User's Reference Manual*
  (`vsi-openvms-io-user-s-reference-manual.pdf`), chapter 5, the terminal
  driver: the control keys, type-ahead, terminators, the read and write
  modifiers. It describes VMS 8.x and later; no DIGITAL edition was to be
  had (the review, question 1). Added after the first draft of this
  survey; A.8 is what it adds.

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

Phase 141's Decision 8 needs the opposite for a remote line: the line's own goroutine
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
  The Windows discipline today treats 0x08 as an erase (accepted on
  review: Decision 14).
- **Ctrl/W is an application's.** The screen it refreshes belongs to a
  screen program (SMG, EVE). With line editing on, the driver ignores it
  (A.8).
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
and a carriage return after it. govax's terminal is written a line and
then a newline (`terminalText`, `rms.PrintTerminalText`). On a host
terminal the host's driver turns each newline into CR LF. A driven line
has no host driver beneath it, so its output must make that translation
itself. RETURN, which ends a read, echoes CR LF on VMS (A.8). The bytes
around a line end can therefore differ from VMS's in order, not in effect.
The probe's oracle compares each key's echo byte for byte, and the bytes
around a line end only after both sides are reduced to the same
convention.

## A.8 What the I/O User's Reference Manual adds

The author added VSI's edition (`vsi-openvms-io-user-s-reference-manual.pdf`,
read through a text copy), with the caveat that it describes VMS 8.x and
later. Its chapter 5, the terminal driver, settles most of what A.3 to A.6
left open. Each rule below is one that the 7.3-1 User's Manual or the
Internals book also implies, or one long-standing in the driver; none is
marked in the manual as Alpha's, Itanium's, or x86's. Where the 8.x text
may differ from 7.3, the decision says so and the probe checks it.

- **Recall in the driver is one line** (5.1.1.1). "Command recall,
  initiated by Ctrl/B or the up arrow, returns the last line entered to the
  command-line buffer." DCL keeps its own buffer and turns the driver's
  recall off (`TRM$M_TM_NORECALL`, an item-list read).
- **With line editing on, only three things end a read** (5.1.1.6,
  5.3.1.2): "If line editing is enabled, the only terminators are CR,
  Ctrl/Z, or an escape sequence. Control keys that do not have an editing
  function are nonfunctioning keys." 5.1.1.1 says the same: "Any control
  key that is not defined by line editing is ignored." So Ctrl/K, Ctrl/L,
  and Ctrl/W are ignored with line editing on.
- **The default terminator set** is the control characters 0 to 31 except
  LF, VT, FF, TAB, and BS, and also DEL, the 8-bit controls 128 to 159, and
  255 (5.3.1.2). govax's `defaultTerminators` lacks the last three; DEL
  matters only when it is not an edit (`IO$M_NOFILTR`).
- **"Certain control keys will not act as terminators** unless
  IO$M_NOFILTR is specified or the line has the TT2$M_PASTHRU
  characteristic" (5.3.1.2): the editing keys act first.
- **The read modifiers** (table 5.6): `IO$M_NOECHO` echoes nothing and
  "also disables line editing". `IO$M_NOFILTR`: "The terminal does not
  interpret Ctrl/U, Ctrl/R, or DEL. They are passed to the user.
  IO$M_NOFILTR explicitly disables line editing." `IO$M_TRMNOECHO`: the
  terminator is not echoed. `IO$M_PURGE` empties the type-ahead before the
  read. `IO$M_CVTLOW` converts to uppercase both what is stored and what is
  echoed. `IO$M_TIMED`'s p3 is "the maximum time (seconds) that can elapse
  between characters", the timer starting when the prompt starts, restarted
  when a write interrupts the read; at the timeout the characters received
  are returned with SS$_TIMEOUT. A zero p3 reads the type-ahead only, as
  govax does now.
- **Escape sequences** (5.1.1.4). With `TT$M_ESCAPE` or `IO$M_ESCAPE`, the
  driver checks a sequence's syntax; a complete sequence always ends the
  read and is returned in the buffer, the IOSB giving its position and its
  size (5.4); a bad one is SS$_BADESCAPE, and one that does not fit is
  SS$_PARTESCAPE. "Escape sequences are never echoed."
- **The control keys** (table 5.1):
  - Ctrl/C goes to a Ctrl/C AST if one is enabled; otherwise it becomes
    Ctrl/Y. Ctrl/Y is "ignored (and not echoed) if the process is not
    enabled for the AST". Either empties the type-ahead, resets Ctrl/S and
    Ctrl/O, and completes the reads and writes in progress, with
    SS$_CONTROLC or SS$_CONTROLY. The echo is CR LF, the word, CR LF;
    govax's `*Interrupt*` stays as confirmed on simh.
  - Ctrl/O discards output "until the next read operation, the next write
    operation with a IO$M_CANCTRLO modifier, or the receipt of the next
    Ctrl/O". The writes discarded complete with SS$_CONTROLO. It echoes
    OUTPUT OFF and OUTPUT ON (the echo strings can be changed systemwide;
    the probe records VMS 7.3's). Ctrl/C, Ctrl/Y, and Ctrl/T cancel it.
  - Ctrl/R echoes CR LF, then the prompt (in a read with prompt) and the
    line; it does nothing with NOECHO. In a read with prompt, Ctrl/U and
    Ctrl/X without line editing write the prompt again and drop the line
    (5.3.1).
  - Ctrl/X empties the type-ahead "and performs a Ctrl/U operation".
  - Ctrl/J deletes the word before the cursor. "Word terminators are all
    control characters, space, comma, dash, period", and the punctuation
    `! " # $ & ' ( ) + @ [ \ ] ^ { | } ~ / : ; = ?`.
  - Ctrl/S and Ctrl/Q act only with TTSYNC (or READSYNC), at once, with no
    echo.
  - Ctrl/T is an out-of-band character that DCL enables to learn that it
    was typed (5.1.6).
  - Tab: the driver assumes stops every 8 columns and, without
    `TT$M_MECHTAB`, writes spaces up to the next.
  - RETURN echoes CR LF. DEL on a scope erases the character; on a
    hardcopy it echoes the character between backslashes.
  - F6 is Ctrl/C (the User's Manual groups it with Ctrl/Y and Ctrl/C).
- **Limits of the editing** (5.1.1.1): the cursor cannot move to a
  previous line after a wrap; a character cannot be inserted if the insert
  would force a wrap, or if a tab follows the cursor; a word at the start
  of a wrapped line cannot be deleted.
- **Type-ahead** (5.1.1.5): keys typed with no read wait unechoed, and are
  echoed when a read takes them; typed during a read, they are echoed at
  once. When the buffer fills, without HOSTSYNC, the driver sends BEL, and
  once the buffer is emptied the read returns SS$_DATAOVERUN. Its size,
  TTY_TYPAHDSZ, can be 0 to 32,767. The defaults are not given.
- **Writes and reads** (5.1.2.1), as the Internals book has it: a read is
  *started* when its first character is moved into its buffer; until then
  writes go ahead of it; once started, writes wait until it completes. A
  read with NOECHO does not hold writes back. `IO$M_BREAKTHRU` is never
  held. A read does not start while writes are outstanding.
- **The write modifiers** (table 5.8): `IO$M_CANCTRLO` turns Ctrl/O off
  first; `IO$M_NOFORMAT` writes without formatting (wrap, tab expansion,
  uppercase), as PASTHRU does; `IO$M_REFRESH` shows the read's line again
  after the write interrupts it. A read with prompt has its prompt shown
  again after a broadcast, except in PASTHRU (5.3.1).
- **Wrap** (table 5.4): with `TT$M_WRAP`, "a carriage-return/line-feed
  combination should be inserted if the cursor moves beyond the right
  margin."
- **Silent points.** The manual does not give a status for a read ended by
  a hang-up; its list of terminal statuses (appendix A) has no
  SS$_HANGUP. It does not describe `IO$_TTYREADALL` or Ctrl/V.

# Part B — Decisions

Reviewed by the author on 2026-12-05 (see "The review"), then revised
with the I/O User's Reference Manual (A.8). "Unconfirmed" marks a rule
that no manual at hand settles. Each becomes an entry in DEVIATIONS.md
when the subtask that implements it lands, and the probe (subtask 8)
checks it where one console session can.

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
   default mode, "no filter", escape sequences as terminators, uppercase
   conversion, the width and the column where the prompt starts, and a
   recall source. `Key` takes one byte and returns the bytes to echo and,
   when the line ends, the line, its terminator (one character or an
   escape sequence), and why it ended. It keeps the line as bytes, as VMS
   does, but moves the cursor and erases over a whole UTF-8 character, so
   that the screen and the line agree on a terminal that sends UTF-8
   (govax's choice). The echo of each key is a table in the package, so
   that the probe's bytes can be matched without changing the editor's
   logic. It obeys A.8's limits of the editing at a wrap and before a tab.

3. **Line editing on.** With `TT2$M_EDITING`, and neither NOECHO nor
   NOFILTR, the editor handles every key in the "With line editing" column
   of A.3's table, with A.8's word terminators for Ctrl/J. Only Return,
   Ctrl/Z, and an escape sequence that is not an editing key end the line;
   every other control key is ignored (A.8). When the read gives its own
   terminator mask, a key in the mask that is not an editing key ends the
   line too (unconfirmed: A.8's "only CR, Ctrl/Z, or an escape sequence"
   may mean that a mask is set aside while line editing is on; the probe
   checks).

4. **Line editing off** (NOLINE_EDITING, or a read with NOECHO). DEL
   erases the last character, Ctrl/U cancels the line, Ctrl/R redisplays,
   Ctrl/X empties the type-ahead and cancels the line, and Tab is data. In
   a read with prompt, Ctrl/U and Ctrl/X write the prompt again. Every
   other character is tested against the read's terminator set: the
   default set (A.8, DEL and the 8-bit controls added) or its mask. With
   NOFILTR, DEL, Ctrl/U, and Ctrl/R are data too, and are tested against
   the set. Ctrl/X keeps its meaning under NOFILTR (the manual names only
   the other three).

5. **Escape sequences.** The editor parses `ESC [`, `ESC O`, and the other
   forms of A.8. The arrows and F12 to F14 are editing keys when line
   editing is on; F6 is Ctrl/C and F10 is Ctrl/Z (unconfirmed that the
   driver, not DCL, maps them). Any other complete sequence ends the read
   when line editing is on, or the read has `IO$M_ESCAPE`, or the terminal
   has `TT$M_ESCAPE`. The whole sequence is the terminator, stored in the
   buffer and reported in the IOSB by its position and size. A sequence is
   never echoed. With ESCAPE, a bad one ends the read with SS$_BADESCAPE,
   and one that does not fit in the buffer with SS$_PARTESCAPE. In a read
   with neither line editing nor ESCAPE, a sequence is dropped, as
   `lineDiscipline` drops it now (unconfirmed).

6. **Recall.** The editor's recall walks a list that its caller supplies,
   from the newest line back; Down walks forward, and past the newest
   gives an empty line (unconfirmed). Its position starts afresh at each
   read. DCL's reads supply the session's recall buffer: 20 lines (A.3),
   kept in memory, RECALL never stored in it, and INQUIRE's replies stored
   (A.5). Every other read of a driven terminal recalls from the
   terminal's own buffer of one line, the last line read (A.8).

7. **RECALL.** `RECALL [n | text]`, `/ALL [text]`, `/ERASE`,
   `/INPUT=file`, `/OUTPUT=file`, and `/PAGE`, by the Dictionary's rules
   (A.5), in `console.dcl` and HELP, in both modes. The recalled command
   becomes the next command line, shown after the prompt to be edited or
   entered. In a driven session it is the editor's starting text. On the
   single-user console it is readline's default text
   (`ReadLineWithDefault`), and the buffer is the console's DCL history
   (`modeHistories`): RECALL numbers its latest 20 lines, although Up
   still reaches all 500 kept, and `/ERASE` empties the history file as
   well as the memory, since the manual advises erasing after typing a
   password. The messages for a number out of range and for no match are
   the probe's to record.

8. **The active read on a driven Terminal.** When a read reaches the head
   of the Terminal's queue (where `promptHead` writes the prompt today),
   the machine's side arms the editor with the read's parameters and
   prompt, under the Terminal's lock. Ctrl/O is cancelled (A.8). The
   prompt and the editor's echo go out once the writes queued before the
   read have gone (A.8, "a read does not start while writes are
   outstanding"). The editor takes the type-ahead first. The line's
   goroutine hands each key to the Terminal: the keys of Decision 10
   first; then the editor, if a read is armed; otherwise the type-ahead,
   unechoed. A finished line, with its terminator, goes into the buffer
   that the four read paths already read (A.1), the read is disarmed, and
   the wake-up is raised. `lineReady` on a driven Terminal means "a
   finished line is there". A read that reaches its most characters ends
   with no terminator, as `readQIOLine` already treats it. A hang-up ends
   the armed read: a `$QIO` read completes with SS$_ABORT, which is in the
   manual's list of terminal statuses, and the other paths see the end of
   the input (unconfirmed; Phase 144 deletes the process anyway).
   *(Resolved in Phase 144: SS$_HANGUP, the I/O manual's 5.1.3.1, for
   reads and writes.)*

9. **The `$QIO` modifiers** (A.6, A.8), on a driven Terminal:

   | Modifier | Effect |
   |---|---|
   | `IO$M_NOECHO` | Nothing of the line is echoed; line editing is off (Decision 4). Ctrl/R does nothing. |
   | `IO$M_TRMNOECHO` | The terminator is not echoed. |
   | `IO$M_NOFILTR` | DEL, Ctrl/U, and Ctrl/R are data; line editing is off (Decision 4). |
   | `IO$M_PURGE` | The type-ahead is emptied when the read is armed. |
   | `IO$M_TIMED` | p3 seconds between characters, the timer starting with the prompt and restarted by a write that interrupts the read; at the timeout, SS$_TIMEOUT with what was typed. 0 reads the type-ahead only, as now. |
   | `IO$M_ESCAPE` | Decision 5. |
   | `IO$M_CVTLOW` | Uppercase in the buffer and in the echo. |
   | Terminator mask | Decisions 3 and 4. The default set gains DEL, 128 to 159, and 255. |
   | `IO$_TTYREADALL`, `IO$_TTYREADPALL` | No editing: every key but a terminator is data (unconfirmed; not in the 8.x manual). |
   | `IO$M_REFRESH`, `IO$M_DSABLMBX` on a read | No effect, as now. |
   | Write: `IO$M_CANCTRLO` | Cancels Ctrl/O before the write. |
   | Write: `IO$M_BREAKTHRU` | Never held by a read (Decision 12). |
   | Write: `IO$M_REFRESH` | The read's prompt and line are shown again after the write. |
   | Write: `IO$M_NOFORMAT` | No line-end translation, wrap, tab expansion, or uppercase. |

   A timed read with a nonzero limit is implemented for every terminal,
   the host-edited console too, where it now waits forever; there the
   limit can only be the whole read's, since the host delivers whole
   lines. That is the phase's one change to single-user behavior, logged
   when it lands. Item-list reads (`IO$M_EXTEND`) stay unsupported.

10. **Keys that act at once** on a driven Terminal, read or no read:

    - Ctrl/C: offered as a Ctrl/C AST if one is enabled, otherwise as
      Ctrl/Y; Phase 141's `Terminal.Interrupt` and `offerInterrupts`.
    - Ctrl/Y: offered, and ignored with no echo if nobody takes it (A.8).
      When taken, either key empties the type-ahead, cancels the line
      being edited, resets Ctrl/S and Ctrl/O, completes the `$QIO` reads
      in progress with SS$_CONTROLC or SS$_CONTROLY, and echoes
      `*Interrupt*` (confirmed). Phase 141's handling of who takes it
      stays.
    - Ctrl/O: output off or on, echoed as VMS 7.3 echoes it (the probe;
      "OUTPUT OFF" and "OUTPUT ON" until then).
    - Ctrl/S and Ctrl/Q: hold and release the output queue, with TTSYNC.
      Nothing is echoed.
    - Ctrl/T: if the attached process's DCL has CONTROL=T, it cancels
      Ctrl/O and calls a hook that Phase 150 fills with the status line.
      Otherwise it is an ordinary key: ignored with line editing on, a
      terminator in the default set with it off (A.8).
    - Ctrl/X: empties the type-ahead, and acts as Ctrl/U on a read that
      is armed.

11. **Type-ahead.** A driven Terminal holds 4,096 characters (govax's
    choice, the author's on review: VMS's small default buys nothing
    here, and a larger one keeps pasted text). `/ALTYPEAHD` is accepted
    and changes nothing. A key that finds the type-ahead full is dropped
    and BEL is echoed; the next read that empties it returns
    SS$_DATAOVERUN (A.8). No XOFF is sent: neither a virtual line nor SSH
    needs it. With NOTYPEAHD a key typed while no read is armed is
    dropped (A.5).

12. **The output queue.** A driven Terminal's writes go into a queue,
    which a goroutine per Terminal drains to the line: a connection
    goroutine under Part C's rule. On the way, a newline becomes CR LF,
    tabs become spaces to the next column of 8 (without MECHTAB), lowercase
    becomes uppercase with NOLOWERCASE, and CR LF is inserted when the
    cursor passes the width with WRAP (A.8), all unless NOFORMAT or
    PASTHRU. The column is tracked for these and for the column where a
    read's prompt starts. Once an armed read has a character in its line,
    the queue is not drained until the read ends, except for breakthrough
    writes and unless the read has NOECHO (A.8). After a breakthrough the
    read's prompt and line are shown again, except in PASTHRU (A.8,
    5.3.1). The writer waits in the scheduler while the queue is above its
    high-water mark, as a subprocess's DCL waits for a full mailbox, until
    it drains below the low-water mark: proposed 4,096 and 1,024 bytes,
    measured in subtask 5 and logged as govax's choice. Ctrl/S holds the
    drain, echo included; Ctrl/Q releases it. Ctrl/O discards writes, not
    echo, each completing with SS$_CONTROLO, until the next read, a write
    with `IO$M_CANCTRLO`, Ctrl/O again, or Ctrl/C, Ctrl/Y, or Ctrl/T. The
    host-edited console keeps its direct writes and `promptOutput`.

13. **Characteristics obeyed** on a driven Terminal, read from the device
    record when a read is armed: NOECHO, EDITING, INSERT, NOTYPEAHD, the
    width and page, WRAP, LOWERCASE (NOLOWERCASE makes input uppercase, as
    CVTLOW does), MECHTAB, TTSYNC, ESCAPE, and PASTHRU (no editing, no
    filtering, no formatting). A new driven terminal starts with the
    characteristics of A.5's SHOW TERMINAL example, type VT100, 80 by 24,
    unless its line reports a size. A line that reports a new size (a
    resized window) sets the width and page again (govax's choice: VMS has
    no resize). SHOW TERMINAL is Phase 150's. Hardcopy (NOSCOPE) echo is
    out of scope: a driven terminal is a scope.

14. **The Windows console.** `lineDiscipline` keeps its place beneath the
    pump, giving it cooked lines, and hands its editing to `ttline`: a
    read with no length limit, line editing on, and the one-line recall of
    Decision 6. The visible changes are the keys gained, and Ctrl/H, which
    moves to the start of the line instead of erasing (accepted on
    review).

15. **The Unix console** keeps the host's cooked mode for programs' reads
    and readline for the prompt (open question 4).

16. **The probe's comparison** (A.7). The oracle replays the probe's keys
    on a driven virtual line and compares each key's echo byte for byte.
    Around a line end, both sides are first reduced to one convention.

17. **Ctrl/V** (A.3): the next key loses its editing meaning. A
    terminator then ends the line; Ctrl/U, Ctrl/X, and DEL keep their
    meanings; another control key is ignored. It is in the 7.3-1 User's
    Manual but not in the 8.x I/O manual (unconfirmed; the probe checks it
    on 7.3).

## Answers to the open questions

1. **The recall buffer's size.** 20 lines on a VAX: the User's Manual
   says so twice (section 2.7 and table 2–3). The DCL Dictionary's 254
   lines and 4 KB, and the I/O manual's 254 (5.1.1.1), are Alpha's. The
   probe confirms it on the author's VAX (25 commands, then RECALL/ALL).
   The driver's own recall, for a program's reads, is one line (A.8).
2. **The type-ahead.** One buffer per terminal, every key passing through
   it (Internals 19.4.3); when it fills, BEL, then SS$_DATAOVERUN (A.8).
   govax's is 4,096 characters, larger than VMS's, at the author's choice
   (Decision 11).
3. **The output queue's water marks.** 4,096 and 1,024 bytes, proposed;
   measured in subtask 5 and logged as govax's choice (Decision 12).
4. **The editor on the Unix console's program reads.** No: only on
   Windows, where a discipline already runs (Decisions 14 and 15). The
   close-out decides Phase 141's Question 7.
5. **Ctrl/T's status line.** Phase 150 writes it. This phase routes the
   key, and only when the attached process's DCL has SET CONTROL=T, as
   VMS's DCL enables it as an out-of-band character (A.8; Decision 10).

## The review (2026-12-05)

The author answered the five questions:

1. **The I/O User's Reference Manual.** No DIGITAL edition is to be had.
   VSI's public edition may be used, with the caveat that it is for VMS
   8.x and later. A feature that may be unique to Alpha, Itanium, or x86
   is to be discussed before it is adopted. The author added the PDF to
   the library; A.8 is what it adds.
2. **RECALL on the single-user console**: yes, as proposed (Decision 7).
3. **The type-ahead's size**: govax may, and should, have a bigger one;
   no user counts on a small one (Decision 11).
4. **Wrapping program output**: wrap as VMS does (Decision 12).
5. **Ctrl/H on the Windows console**: accepted (Decision 14).

## Subtasks

1. **Survey.** Read the terminal code as it stands, check each key against
   the User's Manual and each `$QIO` modifier against the manuals at hand,
   settle the open questions, and rewrite the requirements as decisions,
   with the unconfirmed rules marked. The author reviews the result.
   (done 2026-12-05)
2. **`internal/ttline`, the editor** (Decisions 2–5 and 17): the state
   machine, line editing on and off, NOFILTR, insert and overstrike, the
   cursor, erasing, Ctrl/V, Ctrl/R, escape sequences, wrapping at the
   width, and the echo table. A table-driven test for each key: the line before, the key, the
   line after, and the echo, in both modes, at the end and in the middle of
   a line. No goroutines, no I/O. (done 2026-12-05)
3. **Recall and RECALL** (Decisions 6 and 7): the editor's recall over a
   supplied list; the session's buffer in DCL; the RECALL command in the
   grammar, in HELP, and on the single-user console over its history. (done 2026-12-05)
4. **The driven Terminal and its active read** (Decisions 1, 8–11):
   `KeyLine` and a driven virtual line; the Terminal's lock and
   type-ahead; arming the head read; the four read paths over finished
   lines; the `$QIO` modifiers but a timed read's limit; a hang-up;
   the keys that act at once, but those of the output (Ctrl/O, Ctrl/S,
   Ctrl/Q: subtask 5). `go test -race` on corevms. (done 2026-12-05)
4b. **Timed reads** (Decision 9, split from subtask 4 on 2026-12-05):
   `IO$M_TIMED` with a nonzero limit, on every terminal: on a driven one
   the time between characters, restarted by a write that interrupts the
   read; on the host-edited console the whole read's. SS$_TIMEOUT with
   what was typed. (done 2026-12-05)
5. **The output queue and flow control** (Decision 12): the queue and its
   drain, CR LF, tabs, wrap and the column, writes held during a read,
   breakthrough and refresh,
   the water marks measured and the writer's wait, Ctrl/S and Ctrl/Q,
   Ctrl/O and `IO$M_CANCTRLO`. (done 2026-12-05)
6. **Characteristics obeyed** (Decision 13): read at each arm; a driven
   terminal's default characteristics; the width and page from the line
   and on a resize. SHOW TERMINAL stays in Phase 150. (done 2026-12-05)
7. **The Windows console** (Decision 14): `lineDiscipline` over `ttline`.
   Its tests stay; the Windows build is checked by cross-compiling.
   (done 2026-12-05)
8. **Probe.** A console session on the author's VAX, captured as the bytes
   that the terminal receives, not the screen they produce, with the
   cases below. Its output is replayed on a driven virtual line as an
   oracle test (Decision 16). One console session is enough, so the
   one-login limit of the author's simh VAX (Phase 141, "Probes") does
   not affect it. (done 2026-12-05)
9. **Documents.** VAX-VMS-INTERNALS.md (the terminal driver's editing and
   output queue), USERS-GUIDE.md (the line-editing keys, RECALL, the SET
   TERMINAL qualifiers that now take effect), and HELP, each following
   `docs/planning/STYLE-GUIDE.md`; the DEVIATIONS.md entries still open.
   (done 2026-12-05)

## Probe cases (subtask 8)

At the DCL prompt, with the bytes captured:

- Each key of A.3's table, in overstrike and insert mode, at the end and
  in the middle of a line, with line editing on; then DEL, Ctrl/U, and
  Ctrl/R with SET TERMINAL/NOLINE_EDITING.
- RETURN's echo, and Ctrl/Z's on an empty line and after text.
- Ctrl/V followed by Ctrl/D, by Ctrl/H, and by Ctrl/U.
- An unknown escape sequence (PF1) at the prompt, and Ctrl/K, Ctrl/L,
  and Ctrl/W with line editing on.
- Recall: 25 commands, RECALL/ALL; Up past the oldest and Down past the
  newest; RECALL n, RECALL text, RECALL with a number out of range and
  with no match; RECALL/ERASE.
- Ctrl/O during a long TYPE: its echo, and the next prompt cancelling it.
- Ctrl/T with SET CONTROL=T and with SET NOCONTROL=T.
- Ctrl/X with keys typed ahead during `WAIT 00:00:05`.
- A subprocess (SPAWN/NOWAIT) writing while a line is half typed.
- `MCR SYSGEN SHOW TTY_DEFCHAR` and `TTY_DEFCHAR2`; SHOW TERMINAL at the
  console.

From a small MACRO program's `$QIOW` reads: Up and Ctrl/B in a program's
read after a line was read; `IO$M_NOECHO`, `IO$M_TRMNOECHO`,
`IO$M_NOFILTR` with DEL and Ctrl/U, `IO$M_ESCAPE` with an arrow key,
`IO$M_TIMED` with a 5-second limit and part of a line typed,
`IO$_TTYREADALL`, a terminator mask that names Ctrl/D with line editing
on and off, and a read ended by a hang-up, if the console can be made to
drop (otherwise from the manuals).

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
- The Windows console's program reads after `lineDiscipline` is replaced (subtask 7), which this machine cannot run. The author has a Windows system that runs what is pushed (2026-12-05), so subtask 7 is checked there once pushed.
- Wrapping at the width, where the emulator wraps too (the review, question 4).

A driven terminal at a real emulator needs a way to put the host's
terminal on a driven Terminal before Phase 145 makes the multiuser
console one. Subtask 6 adds a test hook for it, not a user feature: it
needs subtask 5's output (CR LF) to be usable at a real emulator (moved
from subtask 4 on 2026-12-05).

## Out of scope

- Broadcast messages arriving in the middle of a line (Phase 150), beyond
  the breakthrough write and the redisplay of the line after it.
- The single-user console's prompt, which keeps readline.
- An editor for files (future work, Phase 141).
- Item-list reads (`IO$M_EXTEND`, `TRM$_`), DEFINE/KEY, hardcopy echo,
  and the HOSTSYNC XOFF.

## Where things stand

The phase is done. Its subtasks gave the survey; `internal/ttline`, the editor;
recall, with RECALL in process 1's DCL over the console's history and in a
subprocess's DCL over a buffer of its own; driven terminals
(`internal/corevms/driven.go`), which edit each key as it comes and give
the read paths finished lines; timed reads; the output queue
(`internal/corevms/outq.go`), with Ctrl/S, Ctrl/Q, and Ctrl/O; and the
characteristics obeyed (`internal/corevms/termchars.go`). No terminal in
govax is driven yet but in tests and in `tools/ttdriven`, the hook for the
author's hands-on checks at a real emulator, which the author ran with
everything as a VMS terminal behaves (2026-12-05). The Windows
console's programs' reads are edited by `ttline` too (subtask 7),
checked by the author on Windows with FCALC (2026-12-05). The probe ran
on the author's simh VAX (OpenVMS V7.1), its log `testdata/tt143/vax/tt143.raw`,
and `internal/corevms/probe143_test.go` replays it on driven lines, the
editor now echoing as VMS does (subtask 8). Left for DCL on a driven
terminal (Phase 145), from the probe: the re-prompt after an escape
sequence that is no editing key, recall with line editing off, and
RECALL's no-match message (DEVIATIONS.md). The documents describe it
(subtask 9). DCL's SET CONTROL=T reaches a driven terminal's
Ctrl/T (`Terminal.SetControlT`) once DCL runs on one (Phase 145).

Carried forward:

- **To Phase 145**: DCL on a driven terminal, and with it the four
  probe findings DEVIATIONS.md lists as "left for DCL on a driven
  terminal", and SET CONTROL=T reaching `Terminal.SetControlT`. When the
  multiuser console is driven, USERS-GUIDE.md's "Line editing" and SET
  TERMINAL, and HELP KEYS and SET TERMINAL, say that its terminals edit
  as VMS does, in place of "the planned multiuser system".
  *(Resolved in Phase 144: DCL on a driven terminal, the four probe
  findings (its D.8, subtask 6), and SET CONTROL=T (subtask 7). The
  documents' wording is Phase 145's subtask 10.)*
- **To Phase 147**: the output queue's water marks measured on a slow
  line (SSH), as subtask 5 could not.
- **To Phase 150**: Ctrl/T's status line (`System.TerminalStatus`),
  broadcasts in the middle of a line, and SHOW TERMINAL.
- **Unconfirmed rules** stay in DEVIATIONS.md's Phase 143 entry, for the
  multiuser probe round (Phase 151).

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
- **2026-12-05** — The author's review (see "The review"): the VSI I/O
  manual may be used, with 8.x-only features discussed first; RECALL on
  the single-user console; a larger type-ahead; output wrapped as VMS
  does; Ctrl/H's change on Windows accepted. The VSI manual's chapter 5
  read (A.8). What it changed: with line editing on only Return, Ctrl/Z,
  and escape sequences end a read and other control keys are ignored
  (Decision 3, settling Ctrl/W); NOECHO and NOFILTR turn line editing off
  (Decision 4); an escape sequence ends an edited read (Decision 5); the
  driver's own recall is one line (Decision 6); Ctrl/O ends at every read
  and Ctrl/Y is ignored when nobody takes it (Decisions 10 and 12); a
  timed read's limit is between characters; the default terminators gain
  DEL and the 8-bit controls; a full type-ahead returns SS$_DATAOVERUN;
  output formatting covers tabs and uppercase too; RETURN echoes CR LF.
  Decisions renumbered (Ctrl/V is Decision 17). Subtask 1 done.
- **2026-12-05** — Subtask 2: `internal/ttline`, a leaf package (std only).
  `New(Params)` starts a line from a read's parameters and returns the
  prompt's echo; `Key(b)` returns each key's echo and whether the line
  ended; `Result` is the line, its terminator (a character or a whole
  escape sequence), and the reason (terminated, full, bad or partial
  escape, F6's interrupt). Line editing on and off, NOFILTR, NOECHO,
  TRMNOECHO, PASTHRU, ESCAPE, CVTLOW, MECHTAB, the default terminator set
  (with DEL and the 8-bit controls), an explicit mask, Ctrl/V, recall over
  a caller's list, starting text (for RECALL), and `Redisplay` (for after a
  broadcast). The screen model keeps the cursor on the line's last row, so
  every edit redraws the end of one row; an insert that would wrap the row,
  or that has a tab after it, is refused with a bell, and DEL crosses back
  over a wrap. The echo bytes are one table (`echo.go`), for the probe to
  correct. 115 tests and table cases, 97.5% coverage, `-race` clean. A finding while
  testing: `ESC ;` introduces a sequence (the manual's third form), not a
  two-byte one. The rules no manual settles are listed in DEVIATIONS.md,
  "[Phase 143] The terminal driver's line editing".
- **2026-12-05** — Subtask 3: recall and RECALL. The editor's recall over a
  caller's list was subtask 2's (`Params.Recall`, `Params.Initial`). DCL's
  side is `internal/dclshell/recall.go`: each session's recall buffer (a
  `CommandRecall`), of which RECALL numbers the newest 20; the commands
  typed at level 0 are stored after they run (the console's Dispatcher for
  process 1, the CLI's loop for a subprocess), joined if continued, and an
  INQUIRE's reply too. RECALL is never stored: DCL marks a line whose verb
  is RECALL before parsing it (`dcl.Grammar.VerbName`), so a refused
  RECALL isn't stored either. RECALL [n | text], /ALL [text], /PAGE (TYPE's
  pager), /ERASE, /INPUT, and /OUTPUT (.LIS by default, oldest first, as
  the DCL Dictionary's examples 3 and 4 show), in `console.dcl` with its
  DISALLOWs, and in HELP (RECALL, and a line in KEYS). Not found is
  `CLI$_CMDNOTFND`, a warning, from VMS's message table. On the single-user
  console, process 1's buffer is the prompt's DCL history (`cmd/govax`'s
  `consoleRecall`): readline no longer saves lines itself; DCL's go into
  its history through the buffer, the debugger's and the assembler's from
  the prompt loop; RECALL's text is readline's default for the next line;
  /ERASE empties the history file too. With no history store (a script)
  the histories are kept in memory. A subprocess on the host-edited
  console writes a recalled command after its prompt and adds what is
  typed to it (logged in DEVIATIONS.md with RECALL's unconfirmed rules).
  Tests: `dclshell`'s `TestRecall_*`, `cmd/govax`'s `TestRecallAtConsole`,
  and the console's `TestRecall_subprocess`.
- **2026-12-05** — The author checked RECALL by hand at the console against
  simh's VMS 7.3: all as expected, but for two rules that VMS showed.
  With the buffer empty, RECALL n does nothing and says nothing (govax
  gave CMDNOTFND); RECALL text still gives CMDNOTFND, as govax did. With
  commands in the buffer, a number past its end recalls the oldest (VMS's
  RECALL 55 with eight commands recalled command 8). Both now as VMS does;
  RECALL with no specifier is taken as RECALL 1. The same session confirmed
  RECALL/ALL's layout, a number right-aligned in three columns.
- **2026-12-05** — Subtask 4: driven terminals, `internal/corevms/driven.go`.
  A Line with `SetKeys` (`KeyLine`) makes its Terminal driven:
  `NewTerminalOn` gives it a driver (`drivenState`), whose lock covers what
  the line's goroutine touches (the type-ahead, the editor, the finished
  lines); the queue of reads stays the machine's. `DrivenVirtualLine`
  pushes the keys fed to it. Each key: Ctrl/C and Ctrl/Y are noted as
  interrupts; Ctrl/X empties the type-ahead and goes on to the editor;
  Ctrl/T with `SetControlT` is noted for `System.TerminalStatus` (Phase
  150's hook); Ctrl/O, Ctrl/S, and Ctrl/Q do nothing until subtask 5;
  others go to the editor, or into the type-ahead (4,096 keys; a full one
  drops the key with BEL, and the next `$QIO` read returns
  SS$_DATAOVERUN). A read is armed where `promptHead` wrote its prompt:
  the editor echoes the prompt and takes the type-ahead first. A line
  read's finished line goes into the bytes its path already reads
  (`drivenInput`): the text and a newline, or Ctrl/Z, so the four read
  paths are unchanged. A `$QIO` read's goes to the request
  (`drivenQIORead`, `drivenReadStatus`), since an escape sequence can be its
  terminator: the IOSB has the terminator's first character and its size,
  and SS$_BADESCAPE or SS$_PARTESCAPE. The modifiers are the editor's
  parameters (NOECHO, TRMNOECHO, NOFILTR, ESCAPE, CVTLOW, PURGE at the arm,
  a terminator mask, TTYREADALL as PassAll, TIMED with 0 the type-ahead
  alone); `IO$M_TYPEAHDCNT` counts the driver's type-ahead. A hang-up ends
  the line reads (the end of the input) and the `$QIO` reads (SS$_ABORT).
  A Ctrl/C or Ctrl/Y taken (or left pending for DCL) echoes `*Interrupt*`,
  empties the type-ahead, completes the `$QIO` reads with SS$_CONTROLC or
  SS$_CONTROLY, and starts a line read being edited again; one at a
  terminal nobody is attached to, with no AST, is ignored. DCL's reads
  (a subprocess's commands and INQUIRE) give their recall buffer and a
  recalled command through `TerminalReadOptions`
  (`ReadCommandLineWith`, `RecallInput`); the host-edited fallback for a
  recalled command moved from DCL into corevms. Other reads recall the
  terminal's last line. With the scheduler off, a read waits in the
  terminal's input stream. Plan changes: a timed read's limit became
  subtask 4b, as it needs a timer path the rest doesn't; the hands-on test
  hook moved to subtask 6, as a real emulator needs subtask 5's CR LF.
  Tests: `driven_test.go`, 13 of them, one a race test; corevms passes
  under `-race`.

**2026-12-05 — subtask 4b, timed reads.** `IO$M_TIMED` with a nonzero
limit (p3 seconds, `timedLimit`) gives the read a deadline, set when it
reaches the head of its terminal's queue (`promptHead`). On a driven
terminal a key typed into the armed read starts the limit again
(`drivenState.keyed`, taken at each service pass by `takeKeyed`), so the
limit is the time between characters; when it runs out, `expire` ends the
edit and the read gets what was typed with SS$_TIMEOUT. On a terminal the
host edits, the limit is the whole read's: at the deadline the read takes
what has come, as a poll does (`readQIOLine`'s poll path), with
SS$_TIMEOUT. The scheduler's next timer counts the reading terminals'
deadlines (`nextTerminalDeadline`), and a timed read is a wait for the
host's time (`hostTimedWaiter`), so an idle machine sleeps to the deadline
in real time instead of jumping its clock there. With the scheduler off a
read has no limit. Unconfirmed, in DEVIATIONS.md: the restart is per
service pass, not per key, and a write breaking through the read doesn't
restart it yet (subtask 5). Tests: `timedread_test.go` (driven, in time,
host-edited).

**2026-12-05 — subtask 5, the output queue.** `internal/corevms/outq.go`.
Everything a driven terminal sends, echo and writes, goes into one queue
of chunks that a goroutine drains to the line, outside the driver's lock,
started only while there is something to send. Writes are formatted as
they are queued (`format`): a newline becomes CR LF (a line feed after a
carriage return stays one), a tab becomes spaces to the next stop, a
character past the width starts a new row, unless `IO$M_NOFORMAT` (or
`IO$_WRITEPBLK`); escape sequences and the rest of a UTF-8 character take
no column. The cursor's column is kept across the echo too (the editor's
new `Column`), so a read's prompt is formatted from where the cursor is
and the editor knows its start column. A read is *started* when a key
goes into its line (or it starts with RECALL's text); from then, a write
waits until it ends, unless it breaks through or the read echoes nothing.
A write that goes out over a read's shown line is put on its own row and
the prompt and line are shown again; a timed read's time starts again.
Who waits: a `$QIO` write is left pending in the terminal's queue of
writes (`serviceWrites`, before the reads at each pass, and a read is not
armed while writes made before it wait); RMS's `$PUT` to the terminal
(a new `rms.Context.AwaitTerminalOutput` hook, which covers `PutOutput`
too), DECC$PRINTF, and EXE$WRITE wait in LEF first
(`awaitTerminalOutput`), a wait for the host's time; any other write is
held in the driver and queued when the read ends. The water marks are
4,096 and 1,024 bytes, as proposed: a virtual line or host terminal takes
4 KB at once, so a writer is held back only by a slow line or Ctrl/S, and
the measurement the plan asked for has nothing to measure until a slow
line (SSH, Phase 145) exists. Ctrl/S stops the drain, echo included;
Ctrl/Q starts it. Ctrl/O throws away the queued writes (not the echo) and
later ones, a `$QIO` write completing with SS$_CONTROLO, until Ctrl/O
again, a write with `IO$M_CANCTRLO`, the next read, Ctrl/T taken, or
Ctrl/C or Ctrl/Y taken (which reset Ctrl/S too). Its echo is
`*Output off*` and `*Output on*`, unconfirmed, by analogy with `*Exit*`.
A hang-up throws the queue away. `DrivenVirtualLine`'s `Output` and
`TakeOutput` wait for the queue to drain first. Not done: form feeds to
the page's end (MECHFORM), NOLOWERCASE's output conversion (subtask 6).
The unconfirmed rules are in DEVIATIONS.md. Tests: `outq_test.go`, 10 of
them, one with two terminals and keys typed on a goroutine of their own;
`ttline`'s `TestColumn`; corevms passes under `-race`.

**2026-12-05 — subtask 6, characteristics obeyed.**
`internal/corevms/termchars.go`. A driven terminal reads its device
record (`refreshChars`) when a read is armed, when it is polled, at each
write, and when it enters a System's table, and keeps what it read,
decoded, for the line's goroutine. Obeyed: NOECHO, LINE_EDITING, INSERT,
NOTYPE_AHEAD (a key with no read armed is dropped), the width, WRAP,
LOWERCASE (NOLOWERCASE makes input and output uppercase), TAB (MECHTAB),
TTSYNC (without it Ctrl/S and Ctrl/Q are ordinary keys), ESCAPE, and
PASTHRU (no editing, filtering, or formatting, and no redisplay after a
breakthrough; the read's terminators still end it, Ctrl/U being one of
the default set, as the I/O manual has it). A driven terminal with no
record gets one, and a record with no characteristics (STARTUP.COM's
TTA0: has none) is given a new driven terminal's: those of the User's
Manual's SHOW TERMINAL example, a VT100, 80 by 24 unless the line
reports a size. A line that reports a new size sets the record's width
and page at the next look, keeping a SET TERMINAL/WIDTH until the window
changes. The page length is recorded but nothing uses it yet. The hands-on
hook is `tools/ttdriven` (in `tools/README.md`): the host's terminal in
raw mode as a driven Terminal's KeyLine, with no machine running, a "$ "
prompt read as DCL's are (recall of the last 20 lines), and commands
that write a long paced listing (TYPE), a wide line, tabs, and change and
show the characteristics; `Terminal.OutputHeld` lets it pace its writes
as the scheduler paces a process's. Smoke-tested under a pseudo-terminal
from Python (editing, insert, recall, wrapping, SHOW). Tests:
`termchars_test.go`, 5 of them; corevms passes under `-race`.

**2026-12-05 — the author's hands-on checks** of subtasks 2 to 6, with
`tools/ttdriven` at a real terminal emulator, from the checklist given
with subtask 6: the editing keys in overstrike and insert mode, recall,
Ctrl/S and Ctrl/Q holding and releasing a long TYPE, Ctrl/O discarding
it, wrapping at the width and after a resize, type-ahead during WAIT and
with NOTYPE_AHEAD, and NOECHO, NOLINE_EDITING, and NOLOWERCASE.
"Everything behaved exactly as I expected for a VMS terminal." Verified,
but for the Windows console (subtask 7), which is checked when pushed.

**2026-12-05 — subtask 7, the Windows console.** `cmd/govax/linediscipline.go`
keeps its place beneath the pump and its contract (the reads a cooked Unix
terminal gives), but each line is now a `ttline.Editor`: line editing on,
no length limit, no prompt (the program wrote its own), MECHTAB (the
console expands tabs), and the one-line recall of Decision 6. Ctrl/C and
Ctrl/Y still go to the pump before the editor; F6 is Ctrl/C. The editor's
`*Exit*` for Ctrl/Z is dropped, since the pump echoes it. With the echo
off the line isn't edited (VMS's NOECHO), Return's new line is still
echoed, and a default terminator ends the line with a newline. A new
`ttline.Params.DropSequences` drops an escape sequence that is no editing
key, which with line editing on would end the line: a cooked line can't
end in one. The editor doesn't wrap: the discipline knows neither the
width nor the prompt's column. The visible changes, as Decision 14 has
them: the editing keys gained, Ctrl/H moving to the line's start (the
Backspace key stays DEL, `consolekeys.go`), erasing with `ESC [ K`, and
control keys that edit nothing ignored rather than kept. `ESC x` is now
one sequence, dropped whole. The tests changed with it, and new ones
cover the editing keys, recall, F6, and NOECHO's terminators; the
Windows-only test's echo was updated, and the Windows build and its tests
compile (`GOOS=windows go test -c`). USERS-GUIDE.md's control keys and
VAX-VMS-INTERNALS.md's console paragraph say so.

**2026-12-05 — the author's check on Windows** of subtask 7: FCALC's
reads at the Windows console, typing and editing within the line,
"worked perfectly". Verified. Every hands-on check the phase listed is
now done.

**2026-12-05 — subtask 8, the probe's materials.** `testdata/tt143/`.
The author's simh VAX runs in a macOS Terminal window, with no telnet
line, so the probe is a driver between the two: `ttprobe.py` runs the
simh command on a pseudo-terminal, passes keys through for the boot, the
login, and the setup, and on Ctrl/\ types `tt143.script`'s 66 cases, a key
every 50 ms (an escape sequence as one key), waiting for each prompt, and
logs every byte received with a marker before each case and each run of
keys (`vax/tt143.raw`). A case whose wait times out stops the script and
hands the keys back. Every case of "Probe cases (subtask 8)" is there
but the hang-up, which the console can't be made to do. The DCL cases type
a WRITE whose quoted text the keys edit, so the line DCL got follows its
echo. `ttqio.mar` makes TTQIO's 20 `$QIO` reads (R01–R20), one per
modifier case, each followed by a line with its statuses, terminator, and
bytes; three of them also write during the read (held, breakthrough, and
before a key). `tt143.com` sets the terminal up and builds TTQIO;
`exchange.cmd` builds the exchange volume. Case A06 types Ctrl/E, simh's
default stop key, so it is skipped unless the author moves that key
(`--ctrl-e`). A dry run against govax's own console checked the driver,
the script, the setup, and TTQIO (which assembles, links, and reads as
designed); govax's console isn't driven, so its echoes there mean nothing.
It found `SET TERMINAL/OVERSTRIKE` missing: the DCL Dictionary's opposite
of /INSERT, now in `dclcmd.TerminalSwitches`, the grammar, and HELP, and
in the SET TERMINAL test.

**2026-12-05 — the probe's first run** on the author's simh VAX, which
runs OpenVMS V7.1 (not 7.3). Cases S00 to H02 and R01 to R05 ran clean
(A06 skipped: Ctrl/E). In R05, an `IO$M_NOFILTR` read ended at DEL (its
terminator DEL), so the rest of R05's keys went to R06's read, and each
later case's keys to the read after its own, until the script stopped at
R06. Two findings from it already: an `IO$M_ESCAPE` read with line
editing on took Left as an editing key, not a terminator; and
`IO$_TTYREADALL` took Ctrl/Y as data, echoed `^Y`. TTQIO (V1.1) now
waits a second before each case and takes the keys left over, logged as
`#X` lines, so a key taken otherwise than expected stays in its case;
the program's cases are to be run again (`--start I00`), the log
appended. The first run's log stays in `vax/tt143.raw` with the second.

**2026-12-05 — the probe's second run**: the program's cases, I00 to
R20, ran to the end with TTQIO V1.1. In R05 the keys after DEL came out
as two `#X` lines (`c` ended by Ctrl/U, then `d` ended by Return: a
`IO$_TTYREADALL` read with no mask ends at a control key), and every
later case kept in step. The log, both runs, is
`testdata/tt143/vax/tt143.raw`. A first look at its findings, to be
settled by the oracle test (read with a tool that keeps NUL bytes: VMS
writes one before DCL's `$ `, and awk cuts its lines there): Ctrl/V
before Ctrl/D echoed the byte itself and ended the line without it
(Decision 17's terminator); Ctrl/V before Ctrl/H was dropped, and before
Ctrl/U still erased; an escape sequence that is no editing key (PF1,
`CSI 31~`) was dropped and the line shown again on a new line (CR LF,
prompt, line); Ctrl/U and Ctrl/R redraw in place with CR, `ESC [K`, CR,
then the prompt and the line; insert mode rewrites the line's tail, then
`ESC [K` and backspaces to the cursor; `IO$M_ESCAPE` with line editing
on took Left as an editing key, and a bad sequence ended the read with
`%X003C` (SS$_BADESCAPE), the sequence's bytes the terminator; a write
during a started read waited for its end (E=0); a breakthrough write did
not (E=1), and the line wasn't shown again after it.

**2026-12-05 — subtask 8, the oracle test and the fixes.**
`internal/corevms/probe143_test.go` reads `vax/tt143.raw` (NUL bytes
dropped; a run of CR and LF with a LF in it is one line end; VMS's
"CR `ESC [K` CR" is "CR `ESC [K`") and replays it on driven lines.
`TestProbe143_dcl` types each DCL case's keys at a read with DCL's prompt
and compares the echo after every SEND: 33 of the A, B, and C cases (the
rest are DCL's own work: escape sequences that end DCL's read, the
`_From:`/`_To:` prompts, Ctrl/T's status line, Ctrl/O during a TYPE, the
subprocess). `TestProbe143_qio` makes each of TTQIO's reads with its
function and modifiers, its leftover drain first, and compares the
`#R`/`#T`/`#X` lines and the echo; `TestProbe143_readAllCtrlY` holds the
first run's `^Y`. What govax changed to match:
- DEL echoes BS SPACE BS; overstrike in the middle the character alone;
  insert, DEL, and Ctrl/J in the middle rewrite the tail (a tab as
  spaces), then `ESC [K`, then move back, 10 columns or more as
  `CSI nnn D` (govax's threshold, unconfirmed).
- Ctrl/H is CR and the prompt (CR alone on a wrapped row). With line
  editing on, Ctrl/U, Ctrl/X, and Ctrl/R redraw in place; off, Ctrl/U
  and Ctrl/X write CR LF, the prompt, and `ESC [K`.
- Recall draws in place: the driver's own as CR `ESC [K` prompt
  `ESC [K` line; DCL's as Ctrl/B (for Up and Ctrl/B), then CR `ESC [K`
  prompt line, and Down past the newest redraws an empty line at each
  press. DCL's buffer holds 254 commands (VMS V7.1 listed 25; the DCL
  Dictionary says 254): answer 1's 20 is replaced, and HELP RECALL says so.
- Exit, Interrupt, and Output off are ` word ` in reverse video between
  save- and restore-cursor on an ANSI terminal (`ttline.Notice`),
  `*word*` on others. A terminator other than Return and Ctrl/Z is
  echoed as itself.
- A write that interrupts a read isn't followed by the prompt and line
  again, unless `IO$M_REFRESH`.
- Inside an escape sequence, a control character is passed over, but
  Return (the sequence's bad last byte) and ESC.
- A `IO$_TTYREADALL` read takes every control key as data but Ctrl/S and
  Ctrl/Q.
The tests that held govax's old echoes (`ttline`, corevms's driven and
output-queue tests, `cmd/govax`'s line discipline) now hold VMS's.
DEVIATIONS.md's Phase 143 entry marks each rule the probe confirmed and
lists the ones still govax's choice. Subtask 8 done.

**2026-12-05 — subtask 9, the documents.** USERS-GUIDE.md: a new "Line
editing" section in section 3 (who edits a line at the prompt, in a
program's read on Unix, and on Windows; the VMS line-editing keys with
line editing on and off), the control keys pointing to it; SET TERMINAL
saying which characteristics take effect at the console (NOECHO) and
which a driven terminal obeys; a new section 6.11, "Recalling commands",
for RECALL, its example run on govax; and the prompt's paragraph in
section 2 naming RECALL. HELP KEYS lists the line-editing keys, and HELP
SET TERMINAL says which characteristics take effect (helplib.hlb
regenerated). VAX-VMS-INTERNALS.md: 7.12's lines name `KeyLine`; 8.5's
terminal driver describes the two kinds of terminal and gains "Driven
terminals" (the editor, the active read, the keys that act at once, the
output queue, the characteristics); a host-edited terminal's timed read
is corrected (the whole read's limit since subtask 4b); 8.9's terminal
bullet and 12.1's map follow. DEVIATIONS.md: the Phase 26 terminal
entry's bullets that this phase resolved are marked in place, and the
Phase 143 entry's status says what stays open and where. At the author's
request, the live references to MANUAL.md now name USERS-GUIDE.md (and
PLI.md, PLI-MANUAL.md), in CLAUDE.md, PLAN.md, STYLE-GUIDE.md, the
unfinished multiuser phase docs, the user documents, HELP GOVAX, and code
comments; finished phase docs keep the old name as history, and CLAUDE.md
says how to read it. PLAN.md has the phase's summary. Phase done.
