# Phase 166 — EDT: the plan, the survey, and the editor's core

**Status:** done 2026-12-11. Planned 2026-12-11, from the author's
request below, and reviewed by the author the same day: the answers to
"Questions for the review" are written into Part B ("The review"). The
program continues in Phases 167 to 172, each with its own doc; "Where
things stand" is the follow-up list.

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

## A.5 The probe's first run (2026-12-11)

The author ran `edt166.script` on the simh VAX (VMS 7.1, EDT
V3.12-03); the capture is `testdata/edt166/vax/edt166.capture`. 11
WAITs failed, each noted in the capture where it happened (`# FAILED at
line N`). None was the engine's: four were EDT's answers the script
didn't expect (below), and the rest the commands typed while the script
was one prompt behind. Every case's output is still readable; the
cases it spoiled are run again in `edt166b.script`. A.6 settles what this
section leaves to the later runs.

**What the script got wrong.** `QUI` isn't QUIT (EDT: "Unrecognized
command"), so C01 ran in T03's session, on LONG.TXT. EXIT with no file
under `/NOOUTPUT` or `/READ_ONLY` doesn't end the session: "File
specification required". `EXIT/SAVE SAVED.TXT` is refused ("Unexpected
characters after end of command", the caret under the file): EXIT's
qualifiers follow the file. `WAIT "*"` was met by SHOW BUFFER's
`=MAIN   1*`, so V01's outputs are each one command late (read them
shifted). And the "QUIT if EDT is still there" trick left DCL's IVVERB
in `$STATUS`, so X04's and Q04's `$STATUS` are DCL's, not EDT's.

**The session's bytes.** Every output EDT writes after a line is read
begins with CR, its lines end CR LF, and the prompt is CR `*`:
`EDIT/EDT LETTER.TXT` CR LF (DCL's echo), then `\r    1       Dear
Pat,\r\n`, then `\r*`. A command's output: the echo's CR LF, then
`\r` and the lines. On leaving (QUIT, EXIT, at a terminal), EDT writes
`\x1b[m\x1b)B\x1b[;r\x1b[24H\r\x1b>` even in line mode, after
`\r\n` (QUIT), the summary's line (EXIT), or `\r` (EXIT under SET
NOSUMMARY); in a procedure it writes none of it. The first line's form:

- **The line number** fills 12 columns: the whole part right-aligned in
  5, the fraction (".1", ".11", ".01") after it, then blanks to column
  12; the text starts in column 13 (`    1       `, `    2.11    `,
  `  100       `, `    4.01    `). An empty line is the 12 columns
  alone, blanks and all.
- **`[EOB]`** is alone on its line, at column 1.
- **A line longer than the terminal** is broken by EDT at the width (80):
  `...shows a\r\n\r line longer than the screen 100`, the rest at
  column 1.
- **A tab** showed as one blank (`Tab between`): whether LONG.TXT holds
  a tab is edt166b's B08.
- **INSERT's insert state** prompts with CR and 12 blanks, the text
  column, for each line; Ctrl/Z ends it (the driver's ` Exit ` echo),
  and EDT shows the current line.

**Starting.** An existing file shows its first line; a missing one
"Input file does not exist" and `[EOB]`; a file with no records only
`[EOB]`. `EDIT/EDT` alone is DCL's `_File: ` prompt. Errors at the start
end EDT with a DCL-style message: `%EDT-F-OPENIN, error opening
SYS$SYSDEVICE:[NOSUCHDIR]X.TXT; as input` with RMS's `-RMS-E-DNF` and
`-SYSTEM-W-NOSUCHFILE`; a wildcard `-RMS-F-WLD, invalid wildcard
operation`; a list is DCL's NOLIST. `/NOCREATE` on a missing file:
"Input file does not exist" and `%EDT-W-INPFILNEX, Input file does not
exist`. A sequential file of fixed records, even empty, and an indexed
file: "Input file does not have standard text file format", then
`[EOB]` and the prompt (the session goes on, with nothing read).

**TYPE and the current line.** TYPE alone is the current line; TYPE
with a range shows it and leaves the current line at the range's first
line (`TYPE 2 THRU 4`, then TYPE: 2). `TYPE 5 THRU 2` shows 5 alone.
`TYPE 9` past the end, END, `TYPE +1` at the end: `[EOB]`. `TYPE 0`
is line 1; `TYPE 2.5` is line 3 (the first line at or after it); `TYPE 2
THRU 99` shows 2 to 6 without `[EOB]`; WHOLE and REST end with
`[EOB]`, BEFORE doesn't. A string is searched from the current line
(`TYPE 'meeting'` from line 5: "String was not found", then the current
line shown again); `-"..."` searches backwards; the current line moves
to the match. `/BRIEF` is 10 characters, `/BRIEF:4` four; `/STAY`
leaves the current line. A string not closed (`TYPE "unclosed`) is a
search for the rest of the line.

**The implied TYPE.** Return shows the next line and moves to it, `[EOB]`
past the end, again and again. A number or range is TYPE's. `WHOLE`
without `%` is "Unrecognized command" with a caret under its first
character (` ^`). `=MAIN` shows the whole buffer; `=PASTE`, empty,
`[EOB]`; `=MAIN 2` line 2.

**Errors.** Each is a caret line and a message, both under the CR:
the caret in the column of the bad character counting the `*` as column
1 (`FROB`: ` ^`; `TYPE /XYZ`: caret under the `/`; `TYPE 2 3`: under
the `3`; `INSERT 3 abc`: under the `a`), then the text: "Unrecognized
command", "Unrecognized command option", "Unexpected characters after
end of command", "Invalid string" (`S` alone, SUBSTITUTE's), "Invalid
parameter for SET or SHOW". `TYPE 2 THRU` is `TYPE 2`. `TYPE =NOSUCH`
makes the buffer and moves to it (`[EOB]`). The message for an error
EDT found in a file is the operation, `File name:` and the name (no
blank after the colon), then RMS's message: "Output file could not be
created", "Error writing to output file" with "No output file written".

**Abbreviations.** T, TY, TYP are TYPE; lowercase is taken; `TYPE 1;
TYPE 3` and `TYPE 2;TYPE 3` are two commands. QUIT can't be shortened
to QUI (B02 tries QU, Q, EX, EXI).

**INSERT's numbers.** Lines inserted before line n get the numbers
after the line before it, in the largest step of 1, 0.1, or 0.01 that
leaves them all below n: three lines between 2 and 3 are 2.1 to 2.3;
twelve between 4 and 5 are 4.01 to 4.12 (4.09, 4.1, 4.11: a number is
shown without trailing zeros); one between 2.1 and 2.2 is 2.11, and the
next 2.12; between 100 and 110, 101; before line 1, 0.1 and 0.2; after
the last line (6), 7 and 8. The current line stays the line inserted
before. INSERT `;text` shows the current line after; an empty INSERT
changes nothing.

**EXIT and its files.** The summary is the full name with version and
the count: `SYS$SYSDEVICE:[EDT166]LETTER.TXT;2 27 lines`, `1 line`,
`No lines` (a file of nothing is still written). EXIT naming a file
replaces `/OUTPUT`; a name alone (`EXIT OTHER`) takes the input's type,
a type alone (`EXIT .DOC`) its name. A file with no type is `NOTYPE.;1`.
Every file EXIT or WRITE wrote from a variable file was `ORG=SEQ RFM=VAR
RAT=CR MRS=255` (the input's MRS was 0). With `/SEQUENCE` the file is
`RFM=VFC FSZ=2` (the number in the two bytes, B08 to confirm), and EDT
reads the numbers back as line numbers; `EXIT /SEQUENCE` alone keeps
them (101 stays 101); a file without them is numbered 1, 2, 3 again.
For a fixed-record file EXIT writes `FIXED.TMP` and fails at a short
record with `%RMS-F-RSZ, invalid record size`: EDT doesn't pad (B07
tries records of exactly 20). WRITE shows the same summary line as
EXIT and stays; its file has EDT's defaults (VAR, CR, MRS 255).
`$STATUS` after EXIT and QUIT is `%X00000001`, also after an EXIT that
failed and a QUIT.

**The journal, Ctrl/C, Ctrl/Y.** A session's journal, `LETTER.JOU`, is
there while it runs (C03), stays when Ctrl/Y and another command end
the session (C04: DIRECTORY ran the image down), isn't made under
`/READ_ONLY` (Q03), and QUIT/SAVE keeps it. Ctrl/C at the prompt: the
driver's ` Cancel ` echo, then the next line shown as Return would
(the read taken as an empty line), then "CTRL/C ignored" and the prompt.
Ctrl/Y: ` Interrupt `, DCL's prompt with `$STATUS` unchanged; CONTINUE
shows the next line (the read again taken as Return) and the prompt.
One Ctrl/Z at the prompt: the ` Exit ` echo and the prompt again,
nothing else (three are B05). Ctrl/T is the driver's status line,
naming the image `EDT`.

**The image** is installed (`INSTALL LIST`: `EDT;1 Open Hdr Shar`), so
its JPI$_IMAGNAME has no version.

**SHOW at the start** (V01, read shifted): SHOW VERSION `V3.12-03` and
DIGITAL's copyright; SHOW FILES `Input  File: LETTER.TXT;1` and `Output
File: LETTER.TXT;1` (name, type, version only); SHOW BUFFER `=MAIN   1*
lines` and ` PASTE  No      lines` (the `*` perhaps "more not yet read":
B09); SHOW TERMINAL `VT100, scroll, noeightbit, noedit`; SHOW SCREEN
`80`; SHOW LINES `22`; SHOW NUMBERS `numbers`; SHOW MODE `Line`; SHOW
KEYPAD `keypad`; SHOW CURSOR `7:14`; SHOW TEXT "Invalid parameter for
SET or SHOW" (B09 again); SHOW FNF `fnf`; SHOW SUMMARY `summary`,
`nosummary`.

**In a procedure** (P01) EDT reads its commands from SYS$INPUT, the
procedure's lines, with no prompt written and no escape sequences at
the end; it still shows what it would at a terminal (the first line or
"Input file does not exist" and `[EOB]`, the current line after each
INSERT, the summary). With DCL's SET VERIFY each command it reads is
written before its output.

## A.6 The second and third runs (2026-12-11)

`edt166b.script` and `edt166c.script`, captured as
`vax/edt166b.capture` and `vax/edt166c.capture`. edt166b's B01 to B09
and B10's first half ran with no failure; at B10 a Ctrl/C in the insert
state didn't end it, and the rest of edt166b was typed as text until
the author ended it by hand (its 11 failures). edt166c ran B10, B12, and
B11 again with no failure. What they settle of A.5:

- **Abbreviations**: `EX` and `EXI` are EXIT (each wrote a new
  version); `Q`, `QU`, `QUI` are "Unrecognized command": QUIT is only
  QUIT.
- **EXIT with no file** under `/NOOUTPUT` and `/READ_ONLY`: "File
  specification required", the session going on; SHOW FILES then gives
  `Output File: **Readonly**`; `EXIT RO.TXT` writes. With `/OUTPUT=
  OUT3.TXT`, SHOW FILES gives `Output File: OUT3.TXT` as typed. `$STATUS`
  after QUIT in each: `%X00000001`.
- **EXIT file /SAVE** with `/JOURNAL=MYJOURNAL` keeps `MYJOURNAL.JOU`.
- **Three Ctrl/Z** at the prompt: the first two only the ` Exit ` echo
  and the prompt; the third ends EDT as QUIT does (CR LF, then the
  reset sequence) and keeps `LETTER.JOU`: QUIT/SAVE, as the manual
  says.
- **Ctrl/Y, then STOP or EXIT** ends EDT with no output; `$STATUS` stays
  `%X00000001`, and the journal is left (`LETTER.JOU;1` and `;2`).
- **Fixed records of exactly their size**: EXIT writes `FIXED.DAT;2 2
  lines`, `RFM=FIX MRS=20`, each record its 20 bytes. Opening it again
  says "Input file does not have standard text file format" and then
  reads it: its first line is shown, TYPE WHOLE shows both. So a fixed
  file is read, with the warning, and written unpadded; an indexed file
  (A.5) has the warning and nothing read.
- **Sequence numbers** (DUMP/BLOCK): each record of a `/SEQUENCE` file is
  RMS's count, the two VFC bytes holding the line number as a word, low
  byte first (100 is `64 00`, 101 `65 00`), then the text.
- **A tab** is in LONG.TXT as a tab (`09`). Line mode wrote `Tab
  between`, one blank: EDT expands a tab to the next 8-column stop of
  the *screen* (the text starts in column 13, `Tab` takes 13 to 15, the
  tab fills 16), not the text.
- **SHOW BUFFER**: `=MAIN   1*      lines` before the input is all read,
  `=MAIN   6       lines` after `TYPE END` read it; `=` marks the
  current buffer, ` PASTE  No      lines` an empty one. So EDT reads its
  input as it goes, and `*` means "at least"; Phase 167 keeps a mark of
  the lines read. SHOW TEXT is "Invalid parameter for SET or SHOW" on
  V3.12-03 (the caret in column 11).
- **Ctrl/C in the insert state** doesn't end it: the ` Cancel ` echo,
  CR LF, and the 12 blanks of the next line's prompt (no CR). The
  cancelled read is an empty line, inserted (0.2 between `kept?` and
  the next line typed); Ctrl/Z then ends the insert state, the current
  line is shown, and "CTRL/C ignored" comes after it. Ctrl/C at the
  prompt on `[EOB]`: `[EOB]` shown again and "CTRL/C ignored".
- **INSERT with no range at line 1** inserts before it: 0.1, 0.2, 0.3.
- **`$STATUS` when EDT ends at its start**: `/NOCREATE` on a missing
  file `%X00858148` (facility 133, EDT; warning; INPFILNEX), and
  OPENIN, for a directory that isn't there or a wildcard, `%X1085109C`
  (EDT's facility with the shared OPENIN message, fatal, with the
  inhibit-message bit, EDT having written it).
- **A one-line file**: `ONE.TXT;1 1 line`, and WRITE's summary the same.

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
   *(Refined in Phase 171, Decision 6: VMS's journal proved to be the
   same text records, so govax writes that form and accepts VMS's
   journals.)*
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
    unchanged. The host editor's `/READONLY` becomes VMS's
    `/READ_ONLY`, the qualifier of both editors, `/READONLY` kept as a
    synonym HELP doesn't list (the author, 2026-12-11, subtask 1).
15. **Line mode's bytes are VMS's** (Decision 7, from A.5 and A.6).
    Each output after a line is read begins with CR and its lines end
    CR LF; the prompt is CR `*`, and the insert state's CR and 12
    blanks. A line number fills 12 columns (the whole part right in 5,
    the fraction after it). EDT breaks a line longer than the terminal
    at its width, the rest from column 1, and expands a tab to the next
    8-column stop of the screen. Leaving EDT at a terminal writes the
    reset sequence, its cursor address at the terminal's page length
    (VMS's `ESC [24H` at 24 lines). Where SYS$INPUT isn't a terminal (a
    procedure, a batch job), EDT writes no prompt and no reset, and
    with DCL's verification on writes each command it reads.
16. **Files as VMS's EDT makes them** (A.5, A.6). EXIT of a variable or
    VFC input writes `RFM=VAR RAT=CR MRS=255`; a fixed input keeps its
    format and size, its records not padded, so a line of another
    length fails: "Error writing to output file", `File name:` and the
    name with type `.TMP`, RMS's RSZ, "No output file written", the
    session going on. govax writes the new file under that `.TMP` name
    and renames it once written (what the message shows; the rest
    unconfirmed). WRITE writes `VAR`, `CR`, MRS 255; `/SEQUENCE` makes
    it `VFC` with a 2-byte control field holding the line number. A
    `VFC` file with a 2-byte field is read with those numbers as line
    numbers (unconfirmed for a file EDT didn't write, a batch log's
    print control: Phase 167's probe). A fixed file is read with the
    warning "Input file does not have standard text file format"; a
    relative or indexed one gets the warning and nothing is read
    (stream files: read as variable, unconfirmed). A name EXIT or
    `/OUTPUT` gives takes what it leaves out from the input's.
17. **`$STATUS`** (A.6): `%X00000001` after EXIT and QUIT (an EXIT that
    failed, then QUIT, too), after three Ctrl/Z, and after STOP or EXIT
    at the Ctrl/Y level; `%X00858148` (EDT's INPFILNEX, a warning) after
    `/NOCREATE` on a missing file; `%X1085109C` (EDT's OPENIN, fatal,
    message inhibited) when the input can't be opened. EDT's facility
    is 133; its values go in `vmsdef`'s `govaxdefs.go`, from the probe.
18. **A read cancelled** by Ctrl/C, or by Ctrl/Y and then CONTINUE, is
    an empty line to EDT: at the prompt the next line is shown (as
    Return), in the insert state an empty line is inserted. After a
    Ctrl/C, "CTRL/C ignored" is written once EDT is back at the prompt.
    Three Ctrl/Z in a row at the prompt are QUIT/SAVE.
19. **No journal before Phase 171.** Until then EDT writes none:
    `/JOURNAL` and `/NOJOURNAL` are accepted and do nothing, `/SAVE` is
    accepted, and `/RECOVER` is refused with govax's own message
    (`%EDT-E-NORECOVER`, unconfirmed text) until Phase 171. Logged in
    DEVIATIONS.md, resolved there. *(Resolved in Phase 171: the journal
    is written and `/RECOVER` replays it; NORECOVER is gone.)*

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
   (done 2026-12-11: A.4 to A.6, Decisions 14 to 19, three runs)
2. **The command.** `edit_edt` in `console.dcl` (one file, no list:
   DCL's NOLIST; `/COMMAND`, `/CREATE`, `/JOURNAL`, `/OUTPUT`,
   `/READ_ONLY`, `/RECOVER`), the dclcmd handler that builds the
   engine's Terminal and file system from the session and runs it, and
   a skeleton `internal/edt` with its doc.go. `EDIT_EDT` → `EDT` in
   `imagname.go`, installed (no version). Decision 14: EDIT/HOST's new
   meaning, `/READONLY` → `/READ_ONLY` (the old name a hidden synonym),
   `vax.editor.default` (default `HOST`) with its audit entry, help, and
   SET and SHOW EDITOR, HELP EDIT's `/EDT` subtopic, and the tests and
   examples that used EDIT/HOST for a host file. The Terminal's line
   read: a prompt and a line of SYS$INPUT (the terminal, or a
   procedure's lines with no prompt written), Ctrl/Z its end, a Ctrl/C
   or a Ctrl/Y and CONTINUE an empty line (Decision 18), waiting in
   `CommandWait`'s way so other processes run and DCL's Ctrl/Y level
   works; whether SYS$INPUT is a terminal, DCL's verification, and the
   page length and width. (done 2026-12-11)
3. **The buffer model.** Buffers by name (MAIN and PASTE always there,
   others made by naming them), lines with EDT line numbers as exact
   decimals (whole and fraction), the numbers INSERT gives (A.5: the
   largest step of 1, 0.1, 0.01 that keeps them all below the next
   line; past 0.01, a smaller step, unconfirmed), their 12-column form,
   the current line, the lines of the input read so far (SHOW BUFFER's
   `*`, used in Phase 167), and the operations every mode needs:
   insert, delete, copy, and move ranges of lines, and characters
   within a line. Table-driven tests from A.5's and the manual's
   numbers.
4. **Files in and out** (Decision 16). The input read through the file
   system: records to lines, a VFC file's numbers, a fixed file's
   warning, a relative or indexed file's, a file with no records, a
   missing file ("Input file does not exist", `/NOCREATE`'s
   INPFILNEX), OPENIN's messages; volume and host files by RMS's rules
   (rms/edit.go's path widened). EXIT's new file: the attributes, the
   `.TMP` and rename, a name from EXIT or `/OUTPUT` with the input's
   parts, `/NOOUTPUT` and `/READ_ONLY`'s "File specification
   required", the summary (`1 line`, `No lines`), SET [NO]SUMMARY,
   `/SEQUENCE[:initial[:increment]]`, the errors ("Output file could
   not be created", "Error writing to output file", "No output file
   written") with RMS's messages; `$STATUS` (Decision 17). (done
   2026-12-11)
5. **Line mode's frame** (Decision 15). The `*` loop with its bytes, the
   leaving sequence, procedures and verification; the parser's frame:
   words and their abbreviations (T, TY, TYP; EX, EXI; QUIT whole), `;`
   between commands, the caret and the texts of A.5's errors; the
   ranges edt166 uses (numbers, fractions, `.`, `+n`, `-n`, BEGIN, END,
   WHOLE, REST, BEFORE, THRU and `:`, strings in both quotes and
   backwards, `=buffer`, `%` before a word range in the implied TYPE);
   TYPE with `/BRIEF[:n]` and `/STAY`, the implied TYPE, INSERT (`;text`
   and the insert state), EXIT, QUIT [/SAVE], three Ctrl/Z, Ctrl/C's
   "CTRL/C ignored"; long lines and tabs as line mode shows them. The
   rest of Part III answers "Unrecognized command" until Phase 167.
   (done 2026-12-11)
6. **The oracle.** The three captures replayed: each script run against
   govax (multitest's `RunScript`, a system with `SYS$SYSDEVICE`, the
   INTERACT skipped), its capture split at the `CASE` notes and
   compared with VMS's case by case, as `TestTT143Compare` does, the
   dates, file IDs, and Ctrl/T's line read as any. The cases of later
   phases (WRITE, SHOW, DUMP's VFC bytes aside) are listed as theirs and
   only reported. The engine's own tests of the same cases in
   `internal/edt`, with a fake terminal. (done 2026-12-11)
7. **Documents.** `internal/edt`'s doc.go, CLAUDE.md's map, PLAN.md's
   index, USERS-GUIDE.md's EDT section begun (and EDIT/HOST,
   `/READ_ONLY`, `vax.editor.default`), HELP EDIT, DEVIATIONS.md
   (Decision 19's journal, and each rule logged as unconfirmed).
   (done 2026-12-11)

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

Subtasks 1 to 5 are done: the survey and its probe, the command with
its terminal (EDIT/EDT reaches `internal/edt`), the buffer model
(`internal/edt/buffer`), files in and out (the start, EXIT, and their
messages), and line mode's frame (the parser, ranges, TYPE, the implied
TYPE, INSERT, EXIT, QUIT, with VMS's bytes), and the oracle
(`TestEDT166Oracle`: 26 of the probe's 48 cases match VMS, the other 22
listed as later phases' or not EDT's), and the documents. The phase is
done (2026-12-11); Phase 167, line mode, is next.
Follow-ups: the 22 cases `edt166Theirs` lists, each with the phase that
makes it match; SHOW TEXT's caret after the word (Phase 167's SET and
SHOW); DCL's prompt without VMS's CR LF (DEVIATIONS.md's Phase 166
entry, DCL's); the piped console (`govax console < file`), where EDT's
output starts with stray CRs, to look at with Phase 172's milestone.
Unconfirmed so far, for Phase 167's probe or DEVIATIONS.md: the numbers
INSERT gives past 0.01, and five fraction digits as the limit (what EDT
does with no number left between two lines); numbers from a line with
more places than the step (2.15, then 2.25); which half of a split line
keeps its number (Phase 168); a range moved or copied into itself; a `VFC` file EDT didn't write (a batch log);
stream files; the `.TMP` and rename beyond its message; `/RECOVER`'s
refusal text; subtask 4's and 5's choices (their logs); and subtask 2's choices (its log): EDT's qualifiers
refused by a bare EDIT that runs the host editor, the Cancel echo kept
to a Ctrl/C a Go command takes, and the end of a procedure's lines
ending EDT.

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
- The author ran `edt166.script` on the simh VAX: 11 WAITs failed, four
  of them EDT's real answers (QUI isn't QUIT; EXIT under `/NOOUTPUT` and
  `/READ_ONLY` asks for a file; EXIT's qualifiers follow its file), one
  SHOW BUFFER's `*` meeting `WAIT "*"`, the rest the script one prompt
  behind. Findings in A.5. Wrote `edt166b.script`, the second run: its
  waits are `<CR>*` and `<NUL>$ `, which nothing else meets. The author
  agreed `/READ_ONLY` for both editors (Decision 14).
- The author ran `edt166b.script` and `edt166c.script` (captures in
  `vax/`). edt166b went out of step at B10, where Ctrl/C didn't end the
  insert state (a finding: the cancelled read is an empty line
  inserted); edt166c ran B10, B12, and B11 again with no failure.
  Findings in A.6. With them, Decisions 15 to 19 (line mode's bytes,
  files, `$STATUS`, cancelled reads, no journal before Phase 171),
  taken by the rule "match VMS by default" where the runs show VMS, and
  subtasks 2 to 7 rewritten. Subtask 1 done.
- Subtask 2 done: the command. `console.dcl`'s EDIT has three syntaxes:
  `edit_edt` (the Dictionary's qualifiers, one file, `$file/single`),
  `edit_host` (the host editor, `/READ_ONLY`), and the bare verb with
  both editors' qualifiers, which runs the editor `vax.editor.default`
  names (`dclcmd.DefaultEditor`; default HOST; audit entry, HELP
  CONFIGURATION KEYS, SET EDITOR/DEFAULT, SHOW EDITOR's new first line).
  EDIT/HOST's file is found by RMS's rules now (`Edit` lost its `host`
  argument). `/READONLY` needed no synonym: DCL's four-letter rule
  (`fourLetterMatch`) takes it as `/READ_ONLY`, so the old name works
  and HELP doesn't list it. HELP EDIT is rewritten around `/EDT` and
  `/HOST`; USERS-GUIDE.md's EDIT section and the host-file rules say
  what `/HOST` means for EDIT. `imagname.go` maps `EDIT_EDT` to EDT
  (installed, no version) and `EDIT_HOST` to TPU, and a bare EDIT to
  EDT when that is the default.
- The engine, `internal/edt` (doc.go): `Terminal` (`ReadLine` with a
  prompt, `Write`, `Interactive`, `Verify`, `Size`), `Options`, and
  `Run`, whose line-mode loop answers "Unrecognized command" to all but
  QUIT, ends at three Ctrl/Z in a row, says "CTRL/C ignored" after a
  Ctrl/C, and in a procedure writes each line it reads under SET VERIFY.
  The five ways a read ends are `InputKind`: a line, the end, cancelled
  (Ctrl/C), resumed (Ctrl/Y and CONTINUE; EDT says nothing, as A.5's C03
  shows), and stopped (Ctrl/Y and another way out, or a hang-up).
- The terminal (`dclcmd.CommandIO`, `dclshell/commandio.go`): a prompted
  read of SYS$INPUT (`ReadInputLine`: the terminal with the prompt, a
  procedure's data line without), waiting as `readInput` and
  `readDriven` wait, the other processes running. A Ctrl/Y ends the
  wait and is acted on at once by `commandInterrupted` (CommandWait's
  rules): CONTINUE resumes, anything else stops. Ctrl/C is new to the
  driver: `Terminal.SetCommandCtrlC` says a command in Go takes it, as
  an image does with a Ctrl/C AST, so the key skips the console's route
  to the engine, is echoed " Cancel " (A.5's C02), ends the read, and is
  noted (`TakeCancel`). While it is set no interrupt re-arms the
  command's read, so its prompt isn't written again before DCL's `$ `
  or EDT's answer. `corevms.Environment.InputIsTerminal` says whether
  SYS$INPUT is the terminal. `$STATUS` is EDT's status, set after it
  ends, so STOP at the Ctrl/Y level leaves `%X00000001` (Decision 17).
- Messages: the EDT facility (`vmserrors/codes_edt.go`, VMS's number
  133, govax's own message numbers from the top of its range), with
  `%EDT-E-NORECOVER, journal recovery is not supported` for `/RECOVER`
  (Decision 19). Decision 17 named `vmsdef`'s `govaxdefs.go` for EDT's
  values; they went to `vmserrors`, where every message govax shows is
  defined (as MOUNT's VMS-numbered ones are).
- Choices no probe settled, logged as unconfirmed: a bare EDIT that
  runs the host editor refuses EDT's qualifiers but `/READ_ONLY` with
  `%DCL-W-IVQUAL`; the " Cancel " echo is kept to a Ctrl/C a Go command
  takes (VMS's driver may echo it for every Ctrl/C an AST takes, but a
  VAX program's is still echoed " Interrupt ", so no oracle moves); the
  end of a procedure's lines ends EDT as QUIT does (Phase 167's probe).
- Tests: `internal/edt`'s `TestLineModeFrame` (a fake Terminal);
  multitest's `edt166_test.go`: the keys at a session's terminal and at
  the driven console (Ctrl/C's Cancel and "CTRL/C ignored", Ctrl/Y and
  the image `EDT` at the Ctrl/Y level, CONTINUE, three Ctrl/Z, STOP and
  `$STATUS`, no prompt written again after a key), EDT in a procedure
  with and without SET VERIFY, and the editor's choice (IVQUAL,
  NORECOVER, SET and SHOW EDITOR, IVKEYW); `imagname_test.go`'s new
  entries.
- Subtask 3 done: the buffer model, `internal/edt/buffer`, a leaf.
  `Number` is a line number as an exact decimal (hundred-thousandths, so
  five fraction digits), `ParseNumber` reads one as a range writes it,
  and `Column` is line mode's 12 columns (A.5). `Numbering` is INSERT's
  rule: the numbers after the line before in the largest step of 1, 0.1,
  0.01, ... down to 0.00001 that keeps them below the line after, step 1
  at the end, `ErrNoRoom` when none fits. A `Buffer` holds its lines and
  current line (an index, its length the end, `[EOB]`) and reads its
  input from a `Source` only as far as an operation reaches, so `Read`
  and `Complete` give SHOW BUFFER's count and its `*`; `AtOrAfter` finds
  a line by number (TYPE 2.5 is line 3, TYPE 0 line 1). The operations:
  `Insert` (numbered, the current line staying the line it was),
  `Append` (numbers as given), `Delete` (the current line, if removed,
  the line after), `CopyTo` and `MoveTo` (within a buffer or between
  two, renumbered for the new place; `ErrOverlap` into the range itself;
  a move with no numbers left moves nothing), `Clear`, and within a line
  `SetText`, `InsertText`, `DeleteText`, `Split` (the first part keeps
  the number, unconfirmed), and `Join`. A `Set` is the session's buffers:
  MAIN (current) and PASTE at the start, others made by naming them, in
  the order made, names in capitals. Tests: A.5's numbers and the
  manual's (/DUPLICATE:5's 13.1 to 13.5), the column form, reading as
  needed, and each operation's lines and current line (95% of
  statements).
- Subtask 4 done: files in and out. `internal/edt/files.go`: the
  engine's `FileSystem` (`Open`, `Write`), `InputFile` (the name, missing,
  not standard text, the lines, their sequence numbers, and what EXIT
  keeps of the file, opaque to EDT), `WriteRequest`, and the three
  failures (`OpenError`, ending EDT with its text and `$STATUS`;
  `CreateError` and `WriteError`, EDT staying). The start reads the input
  into MAIN through a `Source` and shows its first line, or "Input file
  does not exist" and `[EOB]`, or the not-standard-text warning; with
  `/NOCREATE` a missing file is INPFILNEX, `%X00858148`. EXIT writes MAIN
  to EXIT's file, `/OUTPUT`'s, or the input's name (a new version), "File
  specification required" under `/NOOUTPUT` and `/READ_ONLY`, the summary
  (`No lines`, `1 line`, `n lines`) unless SET NOSUMMARY, and
  `/SEQUENCE[:initial[:increment]]`. A file's rising 2-byte VFC numbers
  are its lines' numbers.
- RMS's side, `rms/edtfile.go`: `ReadEDTInput` (a sequential file's
  records as lines, a VFC record's control bytes aside and two of them a
  sequence number; a fixed file read with the warning and its format
  kept; a relative or indexed file, a directory, or undefined records the
  warning and nothing read) and `WriteEDTFile` (EDT's `VAR`, `CR`, MRS
  255; `VFC` with a 2-byte field; a fixed input's format, its records
  unpadded; written as `NAME.TMP` and renamed, a record of the wrong size
  `RMS$_RSZ` with the `.TMP` file deleted and named). `RMS$_RSZ` is new to
  `status.go`.
- DCL's side, `dclcmd/edtfiles.go`: OPENIN as the utilities show it
  (`EDT` is facility 133 in `utilityFacilities`, so `$STATUS` is
  `%X1085109C`), a wildcard `RMS$_WLD`, a missing directory `RMS$_DNF`
  (`Session.NotFound`); the output's name by `$PARSE` with the input's
  name (no version) as the default; "File name:" the name as EXIT gave it,
  and RMS's reasons with `%` on the first.
- Until subtask 5's parser, line mode's commands are a stand-in: QUIT,
  EX/EXI/EXIT with a file, `/SEQUENCE`, and `/SAVE` (each a word of its
  own), and SET [NO]SUMMARY.
- Choices no probe settled, logged as unconfirmed: a line longer than 255
  makes EDT's file's MRS that length (VMS's EDT may refuse it); the new
  file is made as `.TMP` and renamed, so its protection is the default's,
  not the old version's; `/SEQUENCE` with no values makes a fraction's
  number the next whole number above the line before's, and a number past
  65535 is 65535; sequence numbers that don't rise (or start at 0) are
  numbered 1, 2, 3; a directory and undefined records are read as an
  indexed file is; a host input's output takes its directory and type for
  a bare name, and a host file keeps neither sequence numbers nor a fixed
  format.
- Tests: `internal/edt`'s `TestStart`, `TestInputSource`, `TestExit`,
  `TestSequenceNumbers` (a fake FileSystem); multitest's `TestEDTFiles`, a
  procedure through DCL and RMS (EXIT's names and versions, its failures,
  the start's messages and `$STATUS`, sequence numbers written and read
  back, a fixed file, host files, the directory after). A line a fixed
  file can't take needs INSERT: subtask 5. The existing
  `TestEditChoosesEditor` now sees "Input file does not exist" first.
- Subtask 5 done: line mode's frame. `internal/edt/line.go`: a line's
  commands, each after a ";"; a command word shortened to its least
  letters (T TYPE, I INSERT, EX EXIT, SH SHOW, SET, and QUIT whole); a
  line starting with a range the implied TYPE, an empty line the next
  line; the caret under where a command went wrong (the "*" column 1) and
  the probe's texts ("Unrecognized command", "Unrecognized command
  option", "Unexpected characters after end of command", "Invalid
  parameter for SET or SHOW"), and "String was not found" with the current
  line shown. Ranges: numbers and fractions (the first line at or after;
  as a range's end the last at or before, so `2 THRU 99` stops at the
  last line), `.`, `+n`, `-n`, BEGIN, END, WHOLE, REST, BEFORE, THRU and
  `:` (a range backwards its first line, `2 THRU` line 2), strings in
  either quote forward from the current line and `-"..."` backward (an
  unclosed one the rest of the line; case ignored, SET SEARCH GENERAL),
  `=buffer` (made if need be, made current, alone the whole buffer), and
  `%` before a word range. TYPE `/BRIEF[:n]` (10) and `/STAY`; INSERT
  `;text` and the insert state, its lines numbered together at its end
  (4.01 to 4.12), a Ctrl/C's line an empty one; EXIT's file and
  qualifiers after it; QUIT `/SAVE`.
- `internal/edt/output.go`, Decision 15's bytes: a CR before what EDT
  writes after a read and before its prompts (`\r*`, `\r` and twelve
  blanks), CR LF after a Ctrl/C's read; a line broken at the terminal's
  width with `\n\r` before the rest; a tab to the screen's next 8-column
  stop; the leaving sequence after QUIT's CR LF, EXIT's summary, or EXIT's
  lone CR under SET NOSUMMARY, and after three Ctrl/Z; none of it in a
  procedure, where QUIT writes nothing.
- Two fixes found on the way. DCL already shows each data line an image
  reads under SET VERIFY (image verification), so subtask 2's own echo
  doubled them (its test's substring check hid it): the engine's echo and
  `Terminal.Verify` are gone. And a session's DCL output is a record per
  line, which held back EDT's leaving sequence (it ends no line):
  `CommandIO.WriteTerminal` writes EDT's output straight to the terminal,
  after what DCL has queued, each `\n` a CR LF.
- Choices no probe settled, logged as unconfirmed: the least letters of
  INSERT, SET, SHOW, and THRU, and of every qualifier (any shortening
  that names one); a word that isn't a range keyword in a range, and a
  line starting with a character that starts nothing, "Unexpected
  characters" (as `@ATTR` was); BEFORE at the first line shows nothing;
  `/STAY` with a buffer leaves the current buffer as it was; a string
  found on the current line from its start (Phase 167 keeps where in the
  line the last one was); `/BRIEF` counts a tab as one character;
  INSERT's "No room for the lines inserted" when no numbers are left
  (govax's text); a line broken at the width in a procedure too; a
  procedure's insert state ends at the input's end.
- Tests: `internal/edt`'s `TestTypeForms`, `TestImpliedType`,
  `TestAbbreviationsAndLongLines`, `TestInsert`, `TestInsertPrompts`,
  `TestExitLeaves` (the probe's T01 to T03, C01, I01, I02, B10, X03 as
  transcripts, byte for byte) and `TestLineModeFrame` rewritten for the
  bytes; multitest's `TestEDTLineModeBytes` (a session's terminal: the
  long line with no break of the driver's, the tab, the insert state, the
  summary and leaving sequence), `TestEDTFiles` now with a line a fixed
  file can't take (RSZ, EDT staying, no `.TMP` left), and the keys and
  procedure tests' expectations for the new bytes.
- Subtask 6 done: the oracle. multitest's `TestEDT166Oracle` types the
  three scripts' keys at a driven console with `SYS$SYSDEVICE` as one
  script (the console's session ends with a script), each key after a
  WAIT INPUT, each `CASE` note after one too, the probe's WAITs and
  SLEEPs dropped; a `NOTE "SCRIPT name"` marks where each part begins.
  Each case is compared whole, its steps' output joined (where an echo's
  line ends falls before or after the next key, as DCL's and CREATE's
  reads prompt), NULs dropped and each CR/LF run holding an LF made one
  (as `TestTT143Compare`), a newline before DCL's `$ ` dropped, the
  dates, file IDs, and Ctrl/T's line read as any. Line mode's own bytes
  stay held exactly by `internal/edt`'s transcripts and
  `TestEDTLineModeBytes`. Before edt166c, a Ctrl/Z and QUIT end the
  insert state edt166b's B10 left (the VAX began edt166c at a new login).
  `GOVAX_EDT166_DUMP=dir` writes both sides of each case that differs.
- 26 cases match. The 22 that don't are listed in `edt166Theirs`, each
  checked whole: Phase 167's commands (S as SUBSTITUTE's "Invalid
  string", DELETE at EDT's prompt, WRITE, SHOW, SHOW TEXT's caret after
  the word), the journal (Phase 171: LETTER.JOU in DIRECTORY and
  F$SEARCH), DUMP's layout and a file's allocation (the VAX's cluster of
  3), CREATE/FDL's indexed file's EOF, the VAX's own setup (S01), and
  edt166b's B11, spoiled on the VAX and run again as edt166c's.
- Three fixes found on the way. EXIT's summary and its `.TMP` named the
  device `DUA0:`; VMS keeps the concealed `SYS$SYSDEVICE:` the name was
  given with, as RMS's resultant name does (`edtFiles.shownName`, the
  input's name too). A script's WAIT INPUT just after a key could be met
  by the wait the key ended (the machine's idle flag set before the key):
  `ScriptTerminal.Feed` clears it first, so a Ctrl/C at a read that stays
  armed is acted on before the next key (C02 typed Ctrl/C, Ctrl/T, and
  Ctrl/Z in the wrong order without it). And VMS's DCL prompt begins with
  CR LF, so after EDT's leaving sequence the prompt is a line down;
  govax's prompt has no CR LF of its own: DCL's, for DEVIATIONS.md
  (subtask 7).
- Subtask 7 done: the documents. `internal/edt`'s doc.go; CLAUDE.md's
  map (`internal/edt`, `internal/edt/buffer`) and the program's line;
  PLAN.md's index row and the EDT section's summary; USERS-GUIDE.md's
  EDIT section with an EDT subsection (the commands, ranges, EXIT's
  files, the keys, what isn't there yet; its example run on govax with a
  script) and EDIT/HOST's own heading; HELP EDIT's /EDT (the commands,
  the parameter, EXIT's file, two examples run on govax); DEVIATIONS.md's
  Phase 166 entry (the journal, each subtask's unconfirmed rules, DCL's
  prompt); testdata/edt166's README names the oracle test.
