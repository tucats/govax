# Phase 166 — EDT: the plan, the survey, and the editor's core

**Status:** planned 2026-12-11, from the author's request below, and
reviewed by the author the same day: the answers to "Questions for the
review" are written into Part B ("The review"). Subtask 1, the detailed
survey, is the first work of the phase. The program continues in Phases 167 to 172, each with its own
doc.

The author's request (2026-12-11): a new command, EDIT/EDT, that runs an
emulation of VMS's EDT editor. The existing EDIT, which runs an editor on
the host, stays (for now). EDT's line mode and its full-screen CHANGE
mode are both wanted. EDT worked only on a 24 × 80 VT100 screen; govax's
EDT is to work at whatever size the process's terminal (TT) is set to.
Phase 165's terminal scripts are to drive the testing, both of govax's
EDT and of `EDIT/EDT` on the simh VAX (where EDT uses only the 24 × 80
part of the window). The *OpenVMS EDT Reference Manual*
(`OVMS_EDT_REF.pdf`) describes what EDT does.

The author's answers before the plan was written (2026-12-11):

- **EDT is a Go package**, an engine that knows nothing of the machine,
  run by DCL in place of `SYS$SYSTEM:EDT.EXE` (Decision 1). Not a PL/I
  image.
- **The screen is the terminal's size, VMS's limits lifted**: EDT starts
  at the terminal's width and page length; SET SCREEN, SET LINES, and
  SET CURSOR take any value the terminal could have. At 24 × 80 the
  screens match VMS's where the probes can check them (Decision 6).
- **In scope**: the journal and `/RECOVER`, and hardcopy change mode.
  **Out of scope**: VT52 terminals and the LK201's extra keys (Find,
  Insert Here, Remove, Select, Prev and Next Screen, Help, Do, F6 to
  F20).

## Goal

`EDIT/EDT MEMO.TXT` at any govax terminal (the console, a session over
SSH, a test's virtual line) starts EDT as VMS 7.x starts it: the file's
first line and the `*` prompt, or "Input file does not exist" and
`[EOB]`. Every line-mode command of the manual's Part III works, with
its ranges, qualifiers, and messages. CHANGE enters keypad mode on a
screen of the terminal's size, with the VT100 keypad of figure 1-1,
GOLD, repeat counts, the select range, cut and paste, and key
definitions; SET NOKEYPAD and CHANGE enter nokeypad mode, with the whole
command language of Part IV; a hardcopy terminal gets hardcopy change
mode. Startup files (`EDTSYS`, `EDTINI`), macros, HELP (EDT's own
library and the keypad diagram), and the journal with `/RECOVER` work.
EXIT writes a new version of the file with the input's attributes.

Other users keep running while one edits: EDT waits for keys as any
program waiting at its terminal does, with the CPU given to others
(Phase 146's rule).

### The milestone (when the program is done)

1. A scripted session (`testdata/edt172`) edits a source file in keypad
   mode, at 24 × 80, with every keypad function, GOLD repeat counts, a
   select range cut and pasted, FIND and FNDNXT, a substitution, a key
   defined with Ctrl/K, a line-mode command through GOLD COMMAND, and
   EXIT. Its capture's screens match the same script's run against EDT
   on the simh VAX, screen for screen (`EXPECT SCREEN` on both).
2. The same session at 132 × 50 and at 100 × 30 gives the screens worked
   out by hand for those sizes.
3. A line-mode session of every Part III command matches VMS's output
   line for line.
4. An editing session killed partway (the line hung up) is recovered by
   `EDIT/EDT/RECOVER`, giving the same file as the session would have.
5. Two users edit at once over SSH, and a third user's commands are not
   held up.
6. The author edits real files with it at a real terminal and finds it
   comfortable (Phase 165's keyboard recipe in USERS-GUIDE.md).

## Sources

- **The *OpenVMS EDT Reference Manual*** (AA-PS6KA-TE, May 1993, for
  OpenVMS VAX 6.0), `~/Documents/Technical Doc/VMS/OVMS_EDT_REF.pdf`.
  The specification: Part I (the modes, the journal, startup files,
  defining keys, macros), Part II (keypad functions, with the VT100
  keys and the nokeypad definition of each), Part III (line commands,
  the range and buffer specifiers, SET and SHOW), Part IV (nokeypad
  commands, the entity and count specifiers), Appendix A (the DEC
  Multinational Character Set and EDT's symbol for each character).
- **The *OpenVMS DCL Dictionary***, EDIT/EDT (`OVMS_731_dcl_dictionary-
  a-m.txt`, DCLI-213 to 216): the qualifiers `/COMMAND`, `/CREATE`,
  `/JOURNAL`, `/OUTPUT`, `/READ_ONLY`, `/RECOVER`, the startup files'
  search order (`EDTSYS`, `SYS$LIBRARY:EDTSYS.EDT`, `EDTINI`,
  `EDTINI.EDT`), and the default file types (`.EDT`, `.JOU`).
- **The *OpenVMS User's Manual*** (`OVMS_731_USERS.pdf`,
  `AA-PV5JF-TK-OpenVMS-User_s_Manual.pdf`), its EDT chapter, which the
  reference manual names as the tutorial. To be read in subtask 1.
  *(Subtask 1 found no such chapter: A.4.)*
- **DEC's *VT100 User Guide*** and the programming reference card
  (fetched in Phase 165): the codes the keypad sends, and the sequences
  EDT's screen uses.
- **EDT on the simh VAX** (VMS 7.1 and 7.3), driven by `govax script
  --command` (Phase 165, Decision 12). The oracle for every message,
  line-mode output, and 24 × 80 screen. Black-box output only.
- **Not used**: EDT's sources, listings, and help library source in the
  VMS source archive. The project is clean room (CLAUDE.md); EDT's help
  is written in govax's own words from the manual (Decision 11).

# Part A — The survey (first pass, 2026-12-11)

Subtask 1 of each phase surveys again in detail. This first pass is what
the plan rests on.

## A.1 What EDT is, briefly

EDT edits text in buffers. A session starts with MAIN, holding the input
file's lines, and PASTE; other buffers are made by naming them. Each
line has an EDT line number: the input's lines are 1, 2, 3, ... (or the
file's sequence numbers), and lines inserted between them get fractions
(0.1, 6.1 to 6.4, 13.5). RESEQUENCE renumbers. Line numbers are shown in
line mode and used in its ranges; they are not part of the text unless
EXIT or WRITE is given `/SEQUENCE`.

The three modes share one buffer model and one search state:

- **Line mode**: a `*` prompt, commands with ranges (`TYPE 6 THRU 8`,
  `DELETE "afternoon"`, `SUBSTITUTE/a/b/ WHOLE /QUERY`), SET and SHOW.
- **Nokeypad mode**: a screen, and a command line at its foot. Commands
  are terse and run together (`CUT2PAR=EXTRA`, `3(V D+EL)`), built from
  verbs, counts, signs, entities, strings, and buffers.
- **Keypad mode**: the same screen, driven by keys. Each key's meaning
  is a string of nokeypad commands, which DEFINE KEY and Ctrl/K change.
  So keypad mode is nokeypad mode's language behind a key table, and the
  two are built once.
- **Hardcopy change mode**: nokeypad commands at a `C*` prompt, the
  current line printed with the cursor's character bracketed
  (`[.]FILL.JUSTIFY`). For terminals that are not screens.

## A.2 What govax has to build on

- **DCL's EDIT** (`console.dcl`'s `verb edit`, `dclcmd/edit.go`): the
  host editor on a copy of the file, with `/SUM` and `/SLP` dispatched
  to SUMSLP's syntax. EDIT/EDT can be added the same way (`qualifier
  edt/syntax=edit_edt`). The host EDIT is refused at terminals other
  than the console (`%VAX-E-NOTREMOTE`); EDT needs no host access and
  is not.
- **Commands in Go** (Phase 146): a session's command reads its own
  terminal (`dclshell/sessionio.go`, `ReplyPrompter`, `InputReader`),
  and the CPU runs other processes while it waits. What it lacks for
  EDT is a read of single keys without echo, with escape sequences
  assembled into keys. The terminal driver has the pieces for `$QIO`
  (`corevms/ttdriver.go`: no echo, no filter, escape termination), and
  Phase 165's KEYPAD.MAR used them with no gap found.
- **Utilities run in place of images**: AUTHORIZE, SYSMAN, DISKQUOTA.
  Phase 159's WHAT shows the image a Go command stands for, so EDT can
  show `SYS$SYSTEM:EDT.EXE`.
- **RMS** (`internal/rms`): files on volumes and the host, record
  formats and attributes, new versions, `$PARSE` defaults. SUMSLP and
  DIFFERENCES read and write text files through it already.
- **Terminal characteristics**: each terminal has a width and page
  length (SET TERMINAL/WIDTH/PAGE, `$GETDVI`), and a device type.
- **Phase 165's tools**: `internal/vtscreen` (a VT100 screen of any
  size, `vtscreen.New(columns, rows)`), `internal/termscript` (scripts,
  captures, `EXPECT SCREEN`), multitest's `RunScript` and `Drive`, and
  `govax script --command` for the simh VAX. Its follow-up list names
  EDT's key names (GOLD and the rest) and sizes other than 80 × 24 set
  from a script as work for this program.
- **HELP libraries** (`internal/help`, `bootdata/files/help`, built by
  `go generate`): EDT's library can be one more.

## A.3 Hard parts, as now seen

- **The screen's bytes.** Matching VMS's screens *as pictures* at
  24 × 80 is achievable: a screen manager draws a window of the buffer,
  and vtscreen shows what a VT100 would. Matching VMS's *bytes* (which
  scrolls, which line redraws, where the cursor travels) means matching
  EDT's update strategy, which only the probes can reveal. Decision 7.
- **The command languages.** Nokeypad commands have no spaces inside a
  command, counts, signs, entities, quoted strings, prompts (`?'...'`),
  control-character escapes (`^Z`), and parenthesized repeats. Line
  commands have abbreviations, ranges with THRU and `:`, relative
  numbers, strings in either quote, and several commands on a line.
- **Entities.** WORD, SENTENCE, PARAGRAPH, and PAGE, each with its
  delimiters (SET ENTITY), SET WORD [NO]DELIMITER, SET PARAGRAPH WPS,
  and the directions; the manual's examples are the specification, the
  probes the judge.
- **Search.** GENERAL, EXACT, WPS, CASE INSENSITIVE, and DIACRITICAL
  INSENSITIVE over the DEC Multinational Character Set; BEGIN and END;
  BOUNDED at page markers.
- **The keypad's subtleties.** GOLD repeat counts and GOLD minus; the
  CHNGCASE table; the vertical column kept across UP and DOWN; partial
  lines in the PASTE buffer; SUBS's cursor; SPECINS; a definition
  without a period waiting for the next key.
- **Sizes.** Every rule written for 22 lines (SET CURSOR's 7:14, TOP's
  21 lines, PAGETOP's 22, SECT's 16, SET LINES 1 to 22) is to be
  restated for a page of any length, keeping VMS's values at 24 lines.

## A.4 The detailed survey (subtask 1, 2026-12-11)

### The manuals

- **The User's Manual has no EDT chapter.** Both copies in the folder
  (`OVMS_731_USERS.pdf` and `AA-PV5JF-TK-...pdf`, the same 7.3-1 text)
  only say "For information about EDT, refer to the OpenVMS EDT
  Reference Manual" (and show `$ EDIT :== EDIT/EDT`), while the DCL
  Dictionary's EDIT/EDT refers to the User's Manual. The EDT Reference
  Manual is the one manual; the Sources list's third entry is dropped.
- **Starting.** Line mode is the default. An existing file shows its
  first line (`1       June 4, 1988`) and `*`; a new one "Input file does
  not exist", `[EOB]`, `*`. `/NOCREATE` on a missing file gives the same
  message and returns to DCL. No default file type; the file must be a
  disk file; `*` and `%` refused in every file specification.
- **The journal** (1.5, DCL Dictionary): named for the input file, type
  `.JOU`, in the *default* directory unless `/JOURNAL` names one;
  deleted at EXIT or QUIT unless `/SAVE`; three Ctrl/Z in a row are
  QUIT/SAVE; `/NOOUTPUT` keeps the journal, `/READ_ONLY` is
  `/NOJOURNAL/NOOUTPUT`.
- **Startup files** (1.6, DCL Dictionary): line-mode commands only;
  `/COMMAND=file` (type `.EDT`), else EDTSYS (logical), else
  `SYS$LIBRARY:EDTSYS.EDT`, else EDTINI (logical), else `EDTINI.EDT` in
  the default directory. In a startup file or a macro only INSERT's
  `;text` form works.
- **Line mode** (Part III): a command's minimum abbreviation is
  underlined in the manual, which the text copy loses, so abbreviations
  are the probe's to show (T03) and Phase 167's to complete. TYPE alone
  is the current line; `<null>` (Return, a range) is the implied TYPE,
  its word ranges written `%WHOLE`, `%BEGIN`, ..., and it leaves the
  current line at the range's *first* line; Return alone shows the next
  line. INSERT puts text above the range's line (the current line by
  default); `;` is needed for the one-line form. A buffer specifier moves
  to that buffer.
- **Line numbers in the examples**: lines inserted between 2 and 3 get
  2.1, 2.2, ...; `/DUPLICATE:5` between 13 and 14 gives 13.1 to 13.5;
  RESEQUENCE and `/SEQUENCE` give whole numbers. What comes after 2.9,
  and between 2.1 and 2.2, is the probe's (I02).
- **EXIT** writes MAIN to a new file: a file spec given to EXIT replaces
  `/OUTPUT`'s; a part left out comes from the input's name or type; the
  directory must exist. The input's attributes are applied; if a line
  breaks them (a fixed record too long), the file service's error is
  shown and EXIT stops, EDT still running (the probe's F02). WRITE
  always uses EDT's default attributes. The summary is the file's full
  name and its line count, `DISK$USER:[SMITH:STATUS]WKREP25.RNO;2 63
  lines` (chapter 1's examples leave the version out; EXIT's have it).

### The code

- **DCL's EDIT** (`console.dcl`'s `verb edit`, `dclcmd/edit.go`): one
  parameter, `/HOST`, `/READONLY`, and `/SUM` and `/SLP` dispatched to
  `edit_sum`. EDIT/EDT is a `qualifier edt/syntax=edit_edt` the same
  way. One clash: the host editor's `/READONLY` and EDT's `/READ_ONLY`
  can't both be the bare verb's qualifiers once `vax.editor.default`
  chooses EDT (`/READ` would be ambiguous). Question 1 in "Where things stand".
- **The host editor's gates** (`c.Remote && c.LendTerminal == nil`,
  `hostCommandPrivilege`) belong to EDIT/HOST alone; EDT needs neither.
- **Files** (`rms/edit.go`): `OpenForEdit` already turns a sequential
  file's records into lines (fixed records lose their trailing blanks,
  VFC control bytes are kept aside), refuses what isn't text with a
  reason (`NotTextError`: a directory, not sequential, undefined
  records, a null byte, a line feed, a trailing carriage return), and
  `SaveEdit` writes a new version with the input's attributes and
  protection, or a host file. EDT's file system can be built on it, with
  three additions: the lines as lines rather than one host text, a
  record's sequence number where the file has them (by what the probe's
  N01 shows they are), and a new file with EDT's defaults for WRITE and
  an `/OUTPUT` or EXIT that names another file.
- **The image name** (`dclshell/imagname.go`): a Go command gets the
  name of the image VMS runs; EDIT/EDT's syntax `EDIT_EDT` maps to
  `EDT` in `vmsImageOf`, with a version or without by whether VMS
  installs EDT.EXE (the probe's S01). The plain `EDIT` entry, `TPU`,
  stays for the host editor.
- **Reading the terminal.** Since Phase 152 every terminal, the console
  included, is driven by govax's driver (`corevms/driven.go`,
  `ttline`). A Go command reads lines through `Context.ReadInput`
  (SYS$INPUT, no prompt; `dclshell/sessionio.go`'s `InputReader`) and
  `AskReply` (a prompt, the terminal). Line mode wants a third: a prompt
  (`*`) and a line of SYS$INPUT, which is the terminal at a terminal and
  the procedure in a procedure (the probe's P01). The screen modes want
  single keys with escape sequences assembled: the `$QIO` path has it
  (`drivenQIORead`'s `readSpec`: `maxLen`, `noEcho`, `noFilter`,
  `escape`, `passAll`, terminators), and `TerminalReadOptions` (Go's
  path) has only `Recall`, `Initial`, `NoEcho`. Phase 169 gives the Go
  path the `$QIO` path's options; this phase needs only the line read.
- **Ctrl/Y and CONTINUE for a Go command** exist already
  (`dclshell/dclwait.go`'s `commandInterrupted`): a long command's wait
  ended by Ctrl/Y reads the Ctrl/Y level, CONTINUE lets the command go
  on, and EXIT, STOP, or a command that runs an image ends it. EDT's
  reads are to wait the same way (Decision 5).
- **Messages**: the host editor's are `%EDIT-` messages in
  `vmserrors` (`EDIT_NOTTEXT`, ...). EDT's own messages are bare text
  ("Input file does not exist"); which are bare and which have a
  facility is the probe's to show.

### The probe

`testdata/edt166` (its README lists the cases): `edt166.script`, run by
`govax script --command` against the simh VAX, every file made by the
script itself. Its parts that are DCL alone (CREATE, ATTR.COM) were
tried on govax. The questions it is to settle, for the decisions and
for subtasks 2 to 7:

1. Each message's text and form (bare or `%EDT-`), and `$STATUS` after
   EXIT, QUIT, `/NOCREATE`, Ctrl/Y and a command, and an error at the
   start.
2. How the `*` prompt and the line numbers are laid out (the column,
   tabs or spaces), and how `[EOB]` and a long line show.
3. The numbers INSERT gives (I02), and where the current line is after
   TYPE, the implied TYPE, INSERT, and each error.
4. The summary's form, with `/OUTPUT`, EXIT naming a file, SET
   NOSUMMARY, and a file with no records.
5. The attributes EXIT keeps and WRITE gives, and how sequence numbers
   are stored (N01).
6. Whether EDT stays after an EXIT that fails (X02, F02), and what it
   says of a file that isn't text (F03).
7. Whether EDT.EXE is installed, the journal while a session runs and
   after one is killed (C04, Q03), and EDT in a command procedure (P01).

# Part B — Decisions

1. **EDT is a Go package, `internal/edt`** (the author's answer). The
   engine knows nothing of the machine or DCL: it is given a `Terminal`
   (read a key, read a line with a prompt, write, the size and type,
   the interrupt), a file system (read and write files by RMS's rules,
   through an interface that dclcmd fills), and its options. It is a
   leaf like `sumslp` and `diff`, apart from `vmsdef` for message
   values. DCL runs it in place of `SYS$SYSTEM:EDT.EXE`; SHOW PROCESS
   and WHAT show that image. Packages under it as needed: the buffer
   model, the line-mode parser, the nokeypad parser, the screen
   manager, the key table.
2. **The command** is `EDIT/EDT file` with the DCL Dictionary's
   qualifiers: `/[NO]COMMAND[=file]`, `/[NO]CREATE`,
   `/[NO]JOURNAL[=file]`, `/[NO]OUTPUT[=file]`, `/[NO]READ_ONLY`,
   `/[NO]RECOVER`. A bare EDIT stays the host editor (the author). EDT
   runs at any terminal, remote sessions included, and in a batch job
   or a procedure in line mode, reading SYS$INPUT (the Dictionary's
   example: `ASSIGN/USER_MODE SYS$COMMAND: SYS$INPUT` before EDIT/EDT).
   Which editor a bare EDIT runs is Decision 14.
3. **Files go through RMS.** Volume files as VMS; host files too,
   through RMS's host branch, as govax's own extension (the
   author). A host file is named as RMS's rules name one (a quoted host
   path, or a name not on a volume). EXIT writes a new version with the input's record
   format and attributes; WRITE and a new file get EDT's defaults
   (variable length, carriage-return carriage control: to be confirmed
   by a probe). Wildcards are refused as the Dictionary says.
4. **One buffer model, three languages.** Line commands and nokeypad
   commands both compile to operations on the buffer model; a keypad
   key is a stored nokeypad string, so keypad mode adds a key table and
   no editing logic of its own (manual, 1.7 and CTRL/K). Hardcopy
   change mode is nokeypad's language with a printed line for a screen.
5. **Reading the terminal.** Line mode reads lines with the prompt (`*`,
   the insert prompt, `?` for /QUERY) as INQUIRE does. The screen modes
   read one key at a time without echo, the escape sequences of the
   cursor keys and the application keypad assembled into keys. Both
   reads give the CPU to other processes while they wait. Ctrl/C is
   EDT's ("Aborted by CTRL/C", "CTRL/C ignored"), Ctrl/T is the
   terminal's, and Ctrl/Y interrupts EDT as VMS 7.x interrupts the
   image (the author): DCL's prompt, CONTINUE resuming the session, and
   another command ending it as an image's exit would (the probe
   settles the details).
6. **The screen is the terminal's size** (the author). EDT starts at
   the terminal's width and page length; the text window is the page
   less two lines (22 at 24, as VMS). SET SCREEN takes widths from 1 to
   255 (the author); SET LINES takes 1 to the page less
   two; SET CURSOR's bounds are the window's; the defaults that VMS
   gives for 22 lines (SET CURSOR 7:14, TOP's 21 lines, PAGETOP's 22)
   are scaled by rules written in Phase 169 so that they are VMS's
   values at 24 lines. SET TERMINAL takes VT100 and HCPY; VT52 is
   refused with `%EDT-E-UNSUPPORTED, VT52 mode not supported` (the
   author's text; the facility is EDT, unless the survey finds EDT's
   other messages in another). The LK201's extra keys are not decoded;
   DEFINE KEY FUNCTION is accepted and SHOW KEY shows it, but no key
   reaches it (logged as unconfirmed).
7. **What "matches VMS" means for the screen**: at 24 × 80, after each
   key a probe script checks, the *screen* (vtscreen's picture, the
   cursor, the renditions) is VMS's. The bytes that draw it need not be,
   unless matching them is cheap or a real terminal shows the
   difference (the author). Line-mode output is matched byte for
   byte.
8. **The journal is govax's own format** (the author): the keys and
   lines the session read, as text records, written as they are read
   and flushed at each wait for input. `/RECOVER` replays only govax's
   journals; a VMS journal is refused. Its file name and the
   `/SAVE`, `/NOJOURNAL`, and `/READ_ONLY` rules are VMS's.
9. **Characters**: lines are bytes in the DEC Multinational Character
   Set. EDT's display symbols (`<FF>`, `^G`, `<ESC>`, `<X80>`, and the
   rest, Appendix A) are used on the screen and in line mode;
   SET TERMINAL [NO]EIGHTBIT from the terminal's characteristic.
10. **Testing**: the engine's tests run in `internal/edt` against a fake
    Terminal feeding a vtscreen, in milliseconds, with no machine. A
    few tests drive EDT through DCL (multitest's `RunScript`, a session
    and the console). Probe scripts against the simh VAX live in
    `testdata/edtNNN`, one per phase, each with a README and the oracle
    test that replays its log. termscript gains EDT's key names (GOLD,
    and the keypad functions by name) and a terminal size set from the
    script.
11. **HELP**: `SYS$HELP:EDTHELP.HLB`, built by `go generate` from
    sources in `bootdata` written from the manual in govax's words,
    never from VMS's help text. Its topics follow the manual's HELP
    examples (`HELP CHANGE SUBCOMMANDS`, `HELP DEFINE KEY VT100`). The
    keypad diagram for PF2 is drawn for the terminal's width.
12. **Messages** are VMS 7.x's texts as the probes show them ("Input
    file does not exist", "String was not found", "No select range
    active", the summary line `DISK$USER:[SMITH]LETTER.DAT;2 50 lines`),
    and `$STATUS` after EDT as VMS leaves it. A text no probe has shown
    is written from the manual and logged as unconfirmed.
13. **SHOW VERSION** shows `V<version> EDIT/EDT, EMULATED BY GOVAX`,
    where `<version>` is govax's version string (the author).
14. **Choosing the editor** (the author). `EDIT/EDT` always runs EDT,
    and `EDIT/HOST` always runs the host editor. A bare EDIT runs the
    one the configuration key `vax.editor.default` names, `EDT` or
    `HOST` (in any case). Its default is `HOST` until EDT is complete,
    and then `EDT`, VMS's default (Phase 172). EDIT/HOST keeps the host
    editor's gate: SYSPRV on a multiuser system or when
    `vax.sysprv.host` is set, and NOTREMOTE where no terminal can be
    lent. **EDIT/HOST's meaning changes**: today it says the file is a
    host file (as TYPE/HOST does); from Phase 166 it chooses the host
    editor, and both editors find a host file by RMS's rules (the
    author, asked after the review). The key, its audit entry and help
    (`configuration.hlp`), SET and SHOW EDITOR, HELP EDIT, and
    USERS-GUIDE.md change with it. `EDIT/SUM` and `EDIT/SLP` are
    unchanged.

# Part C — The phases

| Phase | Topic | What it delivers |
|---|---|---|
| 166 | The plan; the editor's core | This plan; the survey; EDIT/EDT; the buffer model; files in and out; line mode's frame with TYPE, INSERT, EXIT, QUIT |
| 167 | Line mode | Every Part III command, the range and buffer specifiers, the qualifiers, SET and SHOW, search, /QUERY |
| 168 | Nokeypad commands and hardcopy change mode | The nokeypad language: verbs, entities, counts, strings, buffers; the cursor model; hardcopy change mode |
| 169 | The screen | Key reads; the screen manager at any size; nokeypad mode on a screen; SET SCREEN, LINES, CURSOR, TRUNCATE, WRAP; termscript's sizes |
| 170 | Keypad mode | The key table and its defaults; GOLD and repeats; DEFINE KEY, Ctrl/K, SHOW KEY; FIND, COMMAND, SPECINS; the keypad HELP diagram |
| 171 | Startup files, macros, the journal, HELP | EDTSYS and EDTINI; SET COMMAND; DEFINE MACRO; the journal and /RECOVER; EDTHELP.HLB |
| 172 | The milestone and close-out | The milestone; the probe round; USERS-GUIDE.md's EDT chapter and keyboard recipe; DEVIATIONS.md |

Each later phase has its own doc, planned 2026-12-11, which refines its
entry below and begins with a survey of the code as it then is:
[167](PHASE-167%20-%20EDT%20line%20mode.md),
[168](PHASE-168%20-%20EDT%20nokeypad%20commands.md),
[169](PHASE-169%20-%20EDT%20screen.md),
[170](PHASE-170%20-%20EDT%20keypad%20mode.md),
[171](PHASE-171%20-%20EDT%20startup%20macros%20journal%20help.md),
[172](PHASE-172%20-%20EDT%20milestone.md). The order is by need: line
mode is usable on its own and is the oracle-friendliest part; nokeypad's
language is the engine under both screen modes, testable without a
screen through hardcopy change mode; the screen comes before the keys
that drive it.

## Rules for every commit

- The host EDIT doesn't change, and nothing an existing oracle sees
  moves. A subtask that must change other behavior says so in its log.
- Each subtask is complete and tested, is one commit, and is marked
  "(done DATE)" in its phase's doc.
- EDT's tests run in `internal/edt` (and its packages) wherever they
  can, not in the console suite. Tests that need DCL follow the console
  suite's rules (`t.Parallel()` or `testproc.Isolate`).
- A probe's log is recorded as the probe's `vax/` output and replayed
  by an oracle test; expected output not from a probe is worked by hand.
- A rule chosen without the manual or a probe is logged as unconfirmed
  in the phase's doc and listed in DEVIATIONS.md.
- What no automated test can confirm (a real terminal's display, the
  Mac's keypad, timing as a person sees it) goes to the author, with a
  short checklist; the results are logged in the phase doc.

## Phase 166 — subtasks (this phase)

1. **The survey.** Read the manual's Part I and Part III's front matter,
   the User's Manual's EDT chapter, and the DCL Dictionary's entry;
   survey the code A.2 names (DCL's EDIT, sessionio, the terminal
   driver's reads, RMS's text-file paths, WHAT's image names). Write and
   run the first probe on the simh VAX (`testdata/edt166`): the start
   of a session on a file that exists and one that doesn't, the line
   numbers of a file with and without sequence numbers, TYPE's forms,
   INSERT both ways, EXIT and QUIT with their summaries and `$STATUS`,
   `/OUTPUT`, `/NOOUTPUT`, `/READ_ONLY`, `/NOCREATE`, a file that isn't
   standard text, an unknown command's message, and the attributes of
   the files EXIT and WRITE make (DUMP/HEADER). Settle the decisions
   the probe raises with the author, and rewrite subtasks 2 to 7.
2. **The command.** `edit_edt` in `console.dcl`, the dclcmd handler that
   builds the engine's Terminal and file system from the session and
   runs it, the image name for WHAT, HELP EDIT's `/EDT` subtopic, and a
   skeleton `internal/edt` with its doc.go. Decision 14's choice of
   editor: EDIT/HOST's new meaning, `vax.editor.default` (default
   `HOST`) with its audit entry, help, and SET and SHOW EDITOR, and the
   tests and examples that used EDIT/HOST for a host file.
3. **The buffer model.** Buffers by name (MAIN and PASTE always there),
   lines with EDT line numbers (integers, fractions, the numbers given
   to inserted lines, the limits), the current line, and the operations
   every mode needs: insert, delete, copy, and move ranges of lines,
   and characters within a line. Table-driven tests from the manual's
   numbering examples.
4. **Files in and out.** The input file read through the file-system
   interface (records to lines; sequence numbers; "not standard text
   file format"; a missing file and `/NOCREATE`); EXIT's new version
   with the input's attributes; `/OUTPUT`, `/NOOUTPUT`, `/READ_ONLY`;
   the summary line; SET [NO]SUMMARY's default.
5. **Line mode's frame.** The `*` loop, line reads with Ctrl/Z and
   Ctrl/C, the command parser's frame (abbreviations, several commands
   with `;`, the error messages), and the first commands: TYPE and the
   implied TYPE with simple ranges, INSERT (one line and many), EXIT,
   QUIT.
6. **The oracle.** `testdata/edt166`'s logs replayed through DCL
   (`EDIT/EDT` in a session), and the engine's own tests of the same
   cases.
7. **Documents.** `internal/edt`'s doc.go, CLAUDE.md's map, PLAN.md's
   index, USERS-GUIDE.md's EDT section begun, HELP EDIT.

## Later phases — the subtasks as now seen

Each list is refined by its phase's subtask 1.

**Phase 167 — line mode.** (1) The survey and its probe. (2) The range
specifier complete. (3) The buffer specifier and buffer commands (FIND,
CLEAR, SHOW BUFFER). (4) COPY, MOVE, DELETE, REPLACE with `/QUERY` and
`/DUPLICATE`. (5) Search and SUBSTITUTE, SUBSTITUTE NEXT, SET and SHOW
SEARCH. (6) RESEQUENCE, `/SEQUENCE`, INCLUDE, WRITE, PRINT. (7) FILL and
TAB ADJUST. (8) The SET and SHOW commands not yet done. (9) The oracle.
(10) Documents.

**Phase 168 — nokeypad commands.** (1) The survey and its probe (in
hardcopy change mode, which shows the cursor as text). (2) The parser.
(3) The cursor model and the entities. (4) The editing verbs. (5) The
delete buffers and undelete. (6) Select ranges and CUT, APPEND, PASTE.
(7) Case and tab commands. (8) Hardcopy change mode. (9) The oracle.
(10) Documents.

**Phase 169 — the screen.** (1) The survey and its probe (the screens
of nokeypad mode at 24 × 80). (2) Key reads at the terminal. (3)
termscript's sizes. (4) The screen manager. (5) Nokeypad mode on the
screen. (6) The screen's SET commands at any size. (7) Messages,
prompts, and refresh. (8) The oracle. (9) Documents and a hands-on
check.

**Phase 170 — keypad mode.** (1) The survey and its probe. (2) The key
table and the default definitions. (3) GOLD, repeat counts, and the
pending definition. (4) The keypad functions' special cases. (5) DEFINE
KEY, Ctrl/K, SHOW KEY. (6) FIND, COMMAND, and their prompts; SPECINS.
(7) The keypad HELP diagram. (8) termscript's EDT key names. (9) The
oracle. (10) Documents and a hands-on check.

**Phase 171 — startup files, macros, the journal, HELP.** (1) The
survey and its probe. (2) Startup files and SET COMMAND, SET VERIFY,
SHOW COMMAND. (3) DEFINE MACRO. (4) The journal. (5) `/RECOVER`. (6)
EDTHELP.HLB and line mode's HELP. (7) The oracle. (8) Documents.

**Phase 172 — the milestone.** (1) The survey of what remains. (2) The
milestone scripts. (3) The probe round. (4) Concurrency and the
multiuser check. (5) USERS-GUIDE.md's chapter and the keyboard recipe.
(6) VAX-VMS-INTERNALS.md, DEVIATIONS.md, PLAN.md. (7) The author's
hands-on check.

## Probes

Each phase's probe is a directory `testdata/edtNNN` with a README (what
it probes, how it was run, the oracle test that replays it), its
scripts, and the logs in `vax/`. The scripts are termscript scripts run
by `govax script --command` against the simh VAX, as Phase 165 ran
`tt143`. On the VAX:

- The terminal is 24 × 80, so every probe of the screen is at that
  size. Larger sizes are worked by hand from the rules of Decision 6.
- Only one login is possible; a second user, if a probe needs one, is a
  batch job (memory: simh's one login).
- The probe's files are made by the script itself (CREATE, or EDT's own
  INSERT), so no file is copied to the VAX beforehand where avoidable.
- EDT's own output is what the probe records. HELP's text is looked at
  only for its topic names and layout, never copied (Decision 11).

## Questions for the review

1. Decision 3: may EDIT/EDT edit host files through RMS's host branch,
   as TYPE and COPY can, or should it take volume files only, as VMS?
2. Decision 5: Ctrl/Y at EDT on VMS interrupts the image. Should govax
   do the same for the Go engine?
3. Decision 6: the bounds of SET SCREEN (1 to 255?) and SET TERMINAL
   VT52's refusal.
4. Decision 7: are matched screens enough, with the bytes matched only
   where cheap?
5. Decision 8: is govax's own journal format acceptable (no VMS
   journals recovered)?
6. Decision 13: SHOW VERSION's text.
7. Should a bare EDIT be able to run EDT (VMS's default) once EDT is
   complete?

## The review (2026-12-11)

The author's answers, written into Part B:

1. Host files as well as volume files (Decision 3).
2. Yes: Ctrl/Y interrupts EDT as it does the image on VMS (Decision 5).
3. SET SCREEN 1 to 255; VT52 refused with `%EDT-E-UNSUPPORTED, VT52
   mode not supported`, with another facility only if it lines up
   better with EDT's other messages (Decision 6).
4. Yes (Decision 7).
5. Yes (Decision 8).
6. `V<govax-version-string> EDIT/EDT, EMULATED BY GOVAX` (Decision 13).
7. Yes: EDIT/HOST always means the host editor, and
   `vax.editor.default` (`EDT` or `HOST`, in any case) chooses for a
   bare EDIT; `HOST` until EDT works, then `EDT`. EDIT/HOST keeps
   requiring SYSPRV on a multiuser system or when `vax.sysprv.host` is
   set (Decision 14). Asked afterwards, since EDIT/HOST already meant
   "the file is a host file": /HOST takes the new meaning, and the
   file's place follows RMS's rules.

## Where things stand

Subtask 1 is under way: the survey is written (A.4) and the probe,
`testdata/edt166`, is ready to run on the simh VAX. Once its capture is
in, its findings go into A.4 and the decisions, and subtasks 2 to 7 are
rewritten. Open for the author:

1. **`/READONLY` and `/READ_ONLY`.** The host editor's EDIT has
   `/READONLY`; EDT's is `/READ_ONLY`. When a bare EDIT can run either
   (Decision 14), the verb can't have both (`/READ` is ambiguous). The
   proposal: EDIT takes VMS's `/READ_ONLY` for both editors, and
   `/READONLY` is kept as a synonym of it that HELP doesn't list, so
   that a procedure using it goes on working.

## Progress log

### 2026-12-11

- Planned from the author's request, with the author's answers to three
  questions asked first (Go package; the terminal's size with VMS's
  limits lifted; the journal and hardcopy change mode in, VT52 and the
  LK201 keys out). The first survey read the EDT Reference Manual, the
  DCL Dictionary's EDIT/EDT, DCL's EDIT (`console.dcl`,
  `dclcmd/edit.go`), `dclshell/sessionio.go`, `corevms`'s terminal read
  options, and Phase 165's doc, vtscreen, and termscript. Docs written
  for Phases 166 to 172.
- The author reviewed the plan and answered its seven questions ("The
  review"); the answers are in Decisions 3, 5, 6, 7, 8, 13, and the new
  14 (choosing the editor: EDIT/HOST, EDIT/EDT, and
  `vax.editor.default`). Phase 172's doc gained the default's change to
  EDT.
- Subtask 1 begun. Read the EDT Reference Manual's Part I and Part
  III's front matter and the commands this phase builds (TYPE,
  `<null>`, INSERT, EXIT, QUIT, the range specifier, WRITE), the DCL
  Dictionary's EDIT/EDT, and the User's Manuals (no EDT chapter).
  Surveyed DCL's EDIT, `rms/edit.go`, `dclshell/sessionio.go` and
  `drivenread.go`, the driver's `$QIO` read, `dclwait.go`'s Ctrl/Y
  level for a Go command, and `imagname.go`. Wrote A.4 and the probe
  `testdata/edt166` (`edt166.script`, 30 cases, and its README); the
  script parses, and its DCL-only part (CREATE, ATTR.COM) ran on govax.
  Waiting for the author's run on the simh VAX.
