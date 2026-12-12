# Phase 168 — EDT: nokeypad commands and hardcopy change mode

**Status:** done 2026-12-11 (`edt168d.script`, a short fourth part, waits for its run).

This phase is part of the EDT program (Phases 166 to 172). The program's
plan, survey, and decisions are in
[Phase 166](PHASE-166%20-%20EDT%20plan%20and%20core.md); this doc
refines that plan's entry for Phase 168. Where the two differ, this doc
wins, and its progress log says why. The program's "Rules for every
commit" apply to every subtask here.

Subtask 1 is a survey. It takes the code as it stands when the phase
begins, checks each requirement below against it, the manual, and a
probe, and rewrites the subtasks before any other work starts.

## Goal

The nokeypad command language of the manual's Part IV runs against the
buffer model with a cursor: every verb, entity, count, sign, string, and
buffer specifier, and the commands run together on one line. It is the
engine under both screen modes: a keypad key is a nokeypad string
(Decision 4). This phase tests it without a screen, through hardcopy
change mode (SET TERMINAL HCPY, CHANGE), which prints the current line
with the cursor's character in brackets at a `C*` prompt.

## What the language has (the manual, Part IV)

- **Form**: `[+|-][count] VERB [+|-][count]entity[=buffer]`; no spaces
  within a command, spaces optional between commands; `n(...)` repeats;
  a final `.` (in key definitions) runs the commands.
- **Entities**: C, L, BL, EL, NL, W, BW, EW, SEN, BSEN, ESEN, PAR, BPAR,
  EPAR, PAGE, BPAGE, EPAGE, BR, ER, SR, V, `"string"`, and SET ENTITY's
  delimiters, SET WORD [NO]DELIMITER, SET PARAGRAPH [NO]WPS.
- **Verbs**: the move command (an entity alone), ADV, BACK, APPEND, ASC,
  BELL, CHGC, CHGL, CHGU, `^c`, CLSS, CUT, D, DATE, DEFK, DESEL, DLWC,
  DMOV, DUPC, EX, EXT, FILL, HELP, I (both forms), KS, PASTE, QUIT, R,
  REF, RESET, S, SEL, SHL, SHR, SN, SSEL, TAB, TADJ, TC, TD, TGSEL, TI,
  TOP, UNDC, UNDL, UNDW, XLATE; the prompt `?'text'`; GOLD and RESET as
  key-definition words.
- **State**: the direction (ADV, BACK), the select range, the delete
  character, word, and line buffers (with `<CR>` for a line terminator),
  the search and substitute buffers, the PASTE buffer's partial lines,
  the default case of DLWC, DUPC, DMOV, the tab size and level.

XLATE has no calling program at a terminal; the survey decides what it
does there (VMS's message, from a probe). REF, TOP, SHL, and SHR do
nothing visible in hardcopy change mode and are finished in Phase 169.

## Subtasks (rewritten from the run, 2026-12-11)

1. **The survey and its probe** (`testdata/edt168`, in hardcopy change
   mode on the simh VAX, where the cursor shows as text). (done
   2026-12-11; `edt168d.script`, a fourth part, waits for its run)
2. **The parser** (Decision 3): a reader that gives one command at a
   time. (done 2026-12-11)
   - The command's parts: the sign (the last one wins), the count (0 to
     32767, else "Numeric value illegal"), the verb, the entity's sign
     and count, and `=buffer` on CUT, APPEND, and PASTE.
   - Strings: `"` and `'`, unclosed to the line's end, no doubling;
     `""` for the search string again.
   - The text forms: I's text to `^Z` or the end; `^c`; `nASC`; S's
     delimiters (not a letter; a digit allowed).
   - Repeat groups read whole, the sign before them ignored.
   - Blanks, lowercase, the trailing blank's error.
   - "Invalid subcommand", "Invalid entity", "Parenthesis mismatch",
     "Numeric value illegal", in P01's cases.
   - The prompt form and GOLD refused, but kept in the grammar for
     Phase 170's key definitions.
   - Tests: P01 and P02, command by command.
3. **The cursor and the entities** (Decisions 2, 4, 5). (done 2026-12-11)
   - The cursor in each buffer, and the direction.
   - The entity table from M01 to M07 and Y01 and Y02: C, L, V (with
     its column kept), BL, EL, NL, W, BW, EW, SEN, BSEN, ESEN, PAR,
     BPAR, EPAR, PAGE, BPAGE, EPAGE, BR, ER, and strings (BEGIN and END,
     counts, the search state shared with line mode, ADV and BACK after
     a string).
   - SET ENTITY, SET WORD, SET PARAGRAPH WPS. "Advance past bottom of
     buffer" and "Backup past top of buffer" with the cursor at the end
     it reached.
   - DLWC, DUPC, DMOV's change of the letters passed over.
   - The cursor across line mode (Y03).
4. **The editing verbs** on the buffer model. (done 2026-12-11)
   - D with every entity, the cursor after it.
   - I and the circumflex (Y06's `^` alone), ASC, DATE (Decision 10).
   - R as D (Decision 7).
   - CHGC, CHGL, CHGU with entities and CHNGCASE's chart for SR with no
     range.
   - Splitting and joining lines at a column, numbered by Decision 6.
   - Tests: D01, I01, R01, C01, C02.
5. **The delete buffers.** (done 2026-12-11)
   - The character, word, and line buffers, filled by D and R by their
     entity.
   - The terminator stored as `<CR>` and put back as a break.
   - UNDC, UNDW, UNDL with counts, the cursor by the last delete's
     direction.
   - Tests: U01, and D01's buffers.
6. **Select ranges and buffers.** (done 2026-12-11)
   - SEL, DESEL, TGSEL, SSEL (both ways, `""`), SR in every verb, the
     range's end after a verb, and EXT TYPE SELECT.
   - CUT, APPEND, PASTE with buffers, made when named, and their
     messages.
   - CUT's numbering (Decision 6), with APPEND's and PASTE's from Y04.
   - KS from Y05.
   - S and SN (counts, signs, strings left out, an empty search string,
     not found), CLSS.
   - Tests: S01, B01, B02.
7. **Tabs and FILL.** (done 2026-12-11)
   - TAB (NOTAB's tab characters, SET TAB's indent at column 0).
   - TC's display column and its error; TD and TI with counts.
   - The tab level in Settings and in SHOW TAB.
   - TADJ's level and entity counts over `fill.go`'s `adjustIndent`.
   - FILL with any entity over `fill.go`'s filler, the cursor after,
     the numbers by `FillNumber`.
   - Tests: T01, F01.
8. **Hardcopy change mode.** (done 2026-12-11)
   - CHANGE in line mode: range, buffer, `;commands`, the cursor; HCPY
     as the default terminal for one that isn't a VT100 or VT52.
   - The `C*` loop with line mode's frame, and the line shown: the
     brackets, tabs from the output column, Appendix A's symbols, the
     break at the width, `[EOB]`, and SET TEXT and SET SCREEN from Y07.
   - The messages with BEL; the empty line; EXT's frame.
   - EX; Ctrl/Z; the nokeypad QUIT and its `<ESC>>`.
   - BELL, DEFK's key read, REF, TOP, SHL, SHR, HELP, XLATE.
   - SHOW KEY under HCPY (Decision 8); lazy reading in change mode.
   - Tests: E01 to E03, X01.
9. **The oracle.** (done 2026-12-11) `TestEDT168Oracle` replays the three scripts as
   `TestEDT167Oracle` does, through `runEDTOracle`, DATE's text
   normalized. The cases govax doesn't match are listed with their
   reasons.
10. **Documents.** (done 2026-12-11) USERS-GUIDE.md's nokeypad section and hardcopy change
    mode, doc.go, CLAUDE.md's map, DEVIATIONS.md for what stays
    unconfirmed.

## The survey (subtask 1, 2026-12-11)

### The manual

Part IV of the *OpenVMS EDT Reference Manual* was read whole, along with
the parts of Parts I to III it leans on: CHANGE, SET TERMINAL, SET
PROMPT, SET ENTITY, SET PARAGRAPH WPS, SET WORD, and the keypad
CHNGCASE chart. Its text was taken from `OVMS_EDT_REF.pdf` with
`pdftotext`; the scratch copy isn't kept. Below is what it adds to the
list above, or settles.

- **Hardcopy change mode** is CHANGE when SET TERMINAL is HCPY, or when
  VMS gives EDT a terminal that is neither a VT100 nor a VT52 (SET
  MODE's description). Its prompt is SET PROMPT HCCHANGE's
  `<CR><LF>C*`. The only example, CHANGE's Example 6, shows the line
  with the cursor's character in brackets (`[.]FILL.JUSTIFY`), then
  `C*`.
- **Where CHANGE puts the cursor.** CHANGE's range puts the cursor at
  the start of the line it names, or on the character after a string.
  The default is the start of the current line. Nokeypad commands may
  follow after `;` (`CHANGE ;3PAR`) in either change mode.
- **The ways out.** EX goes back to line mode; it is not EXIT. The
  nokeypad QUIT ends EDT without saving and takes no `/SAVE`. EXT runs
  one line of line commands, with `;` between them and `CHANGE
  ;commands` as the last. Ctrl/Z ends the insert state "as in line
  mode". What it does at the `C*` prompt isn't said.
- **The command line.** There are no blanks within a command, and
  blanks between commands are optional (Part I's 1.4). A count may go up
  to 32767. `n(...)` repeats (`5(+V D+W)`, `2(7ASC)`), and a count
  before a verb differs from one before its entity (`5TADJL` is not
  `TADJ5L`). A leading sign reverses the direction for that command
  only. `PASTE=buffer` takes no blank (with one, `=buffer` is read as
  another command). `PASTEKS` takes none either. A key definition's
  final `.` runs the commands.
- **Strings.** A string is in double or single quotes, a quote inside
  it doubled. `""` (and `SSEL""`) is the search string again. The
  string entity is the text from the cursor to the string's start, and
  only the string goes in the search buffer. S's delimiters are any
  nonalphanumeric character; in line mode `%` and `_` are refused (the
  rule here is a probe case). The three delimiters must be the same.
  String-1 left out is the search string, or, if there is none, string-2
  inserted at the cursor. String-2 left out deletes, and `S` alone uses
  both buffers. A count beyond the matches does what it can, then "String
  was not found", the cursor after the last substitution. SN uses the
  search and substitute buffers.
- **Entities** (SET ENTITY):
  - A word ends at a blank, tab, LF, VT, FF, or CR. The default
    delimiters, except the blank, are words themselves unless SET WORD
    NODELIMITER is in effect.
  - A sentence ends at `.`, `?`, or `!` followed by at least one blank
    or a line end.
  - A paragraph is bounded by an empty line (`<CR><CR>`). PAR forward
    lands after the second terminator; SET PARAGRAPH WPS goes on to the
    first character that isn't a line terminator. FILL treats a line of
    blanks as a break; whether PAR does is a probe case.
  - A page is bounded by a form feed or the buffer's ends. A paragraph
    or page string with letters is found under SET SEARCH.
  - The line terminator is a position the cursor can rest on: the LEFT
    arrow from a line's start goes to the previous line's terminator.
- **V** keeps the column across lines, going to the end of a short
  line. The column is forgotten after any other command. UP is `-V.`
  and DOWN is `+V.`.
- **The delete buffers.** D with C, with W, BW, or EW, or with L, BL,
  EL, or NL fills the character, word, or line buffer. A count leaves
  only the last piece deleted. A line terminator is stored as `<CR>` and
  is undeleted as a line break. After UNDC, UNDW, or UNDL, the cursor
  is on the first character put back if the delete went forward. If it
  went backward (`-DC`, `DBW`, `DBL`), the cursor is after the text put
  back. With nothing ever deleted, they insert nothing.
- **CUT, APPEND, PASTE.** CUT replaces the buffer's text; APPEND adds
  below it. A partial line gets a line terminator that PASTE takes off
  again. PASTE leaves the cursor after the text. PASTEKS leaves it on
  the last character put back when going forward, and on the first when
  going backward. CUT and APPEND default to PASTE. The SUBS key is
  `CUTSR=DELETE PASTEKS""`.
- **Select ranges.**
  - SEL marks one end, and the cursor is the other end.
  - DESEL cancels the range, and TGSEL toggles it.
  - SSEL`"string"` searches and selects what it finds.
  - CLSS empties the search buffer.
  - SR with no active range acts on the search string if the cursor is
    at its active end. Otherwise it acts by CHNGCASE's chart: 1a and 1b
    act on the search string, 2a and 2b on one letter, 3a and 3b on a
    count of letters, and each moves the cursor.
  - Line mode's SELECT range needs whole lines.
- **Case commands.** CHGC, CHGL, and CHGU take entities. DLWC and DUPC
  change the letters the cursor passes over in later moves; DMOV ends
  that.
- **Tabs.**
  - TAB under NOTAB moves the cursor's text to EDT's next 8-column
    stop.
  - Under SET TAB, at column 1, TAB indents to the level times the
    size. Elsewhere it goes to the next 8-column stop.
  - TC sets the level from the cursor's column, which must be a multiple
    of the size, or EDT says an error the probe records.
  - TD and TI change the level by a count.
  - TADJ indents whole lines by its level count times the size. Under
    NOTAB it does nothing.
  - TC, TD, and TI do nothing under NOTAB. SHOW TAB shows the level.
- **The other verbs.**
  - I has two forms: `I` and Return, then text until Ctrl/Z, or `Itext^Z`
    on one line, where a blank after I is text. R deletes, then is I.
    The circumflex command (`^c`) inserts a control character, 0 to 31.
    `nASC` inserts code n (0 to 255, none for NUL), so a count needs
    parentheses. DATE inserts the date and time with a blank before and
    after, always to the cursor's left.
  - FILL takes L, SEN, PAR, PAGE, and SR, at SET WRAP or the screen's
    width less one.
  - BELL, DEFK, and HELP are for key definitions. REF, TOP, SHL, and SHR
    only change the screen.
  - XLATE passes text to a calling program; what it does at a terminal
    is a probe case.
- **What the manual doesn't say.** It gives no message text but "String
  was not found", "Aborted by CTRL/C", and "CTRL/C ignored". It doesn't
  say what hardcopy change mode prints after each command, or how it
  shows a cursor on a line terminator or at `[EOB]`. The probe asks.

### The code (Phases 166 and 167)

- **CHANGE** (`line.go`'s `changeCommand`) reads its qualifiers and is
  otherwise "Unrecognized command". It doesn't read a range, a buffer,
  or a `;` with nokeypad commands. EX and the `C*` loop don't exist.
- **The cursor.** A `buffer.Buffer` keeps a current line (`Current`,
  `SetCurrent`) and no column. `ranges.go`'s `place` (buffer, line,
  column) is the search state's, the nearest thing to a cursor. Nothing
  models the line terminator or `[EOB]` as a position. The buffer model
  has what the verbs need on whole lines (`Insert`, `Delete`, `Replace`,
  `SetText`, `InsertText`, `CopyTo`, `MoveTo`, `Clear`). Splitting and
  joining lines at a column (I with a line break, D across a
  terminator, PASTE of partial lines) is new.
- **Search.** `search.go`'s matchings (`searchMode.matchAt`, `index`,
  `lastIndex`) find a string within a line under every SET SEARCH
  mode, with BOUNDED, and the session keeps `searchString` and
  `replacement`, which S, SN, `""`, SSEL, and CLSS share. Line mode
  searches by line. A nokeypad string search moves to a column and
  crosses lines in either direction, so it needs a search from a
  position.
- **Settings** (`settings.go`) hold what the entities read: `Entities`
  (SET ENTITY's four strings), `Delimiter` (SET WORD), `WPS`, `Tab`,
  `Wrap`, `Search` (BEGIN/END for CHNGCASE's chart),
  `Terminal.Kind` (`"Hardcopy"` after SET TERMINAL HCPY), `Keypad`,
  and the prompts (HCCHANGE's `\r\nC*`). There is no tab level: SHOW
  TAB always says `tab level 1`.
- **FILL and TAB ADJUST** (`fill.go`): `filler` fills whole lines, and
  `adjustIndent` shifts a line, both reusable by FILL and TADJ with
  entities. TAB, TC, TD, and TI are new.
- **Display** (`output.go`): `showLine` and `displayed` give a line as
  line mode shows it, with Appendix A's symbols. Hardcopy change mode's
  line with the bracketed cursor is new and builds on `displayed`.
- **Keys** (`keys.go`): DEFINE KEY stores definitions, and
  `defaultKeys` holds those seen so far (`EXT ?'Command: '.`, `SEL.`,
  `RESET`, `TC.`, `DBL.`). These are the strings this phase's parser
  must take.
- **Not there at all**: the nokeypad parser, the direction, the delete
  buffers, the select range, the case default, CUT, APPEND, PASTE, and
  S and SN at the cursor.

### The probe

The probe is `testdata/edt168`; its README lists the cases and the
files. `edt168.script` (14 cases) and `edt168b.script` (12 cases) are
run one after the other by `govax script --command` against the simh
VAX, and the scripts make every file. Both parse (1,145 and 953
statements). MKTEXT.COM ran on govax and wrote the TEXT.TXT intended.
The run is to settle these questions for subtasks 2 to 10:

1. **Hardcopy change mode's frame** (E01 to E03): what is printed on
   entry and after each command; how the cursor shows on a character, a
   line terminator, an empty line, and `[EOB]`; where CHANGE's range
   and `;` put the cursor; what EX, the nokeypad QUIT, Ctrl/Z, and EXT
   do; whether EDT starts on an LA36 as a hardcopy terminal.
2. **Each entity's movement** (M01 to M07), both ways, from inside and
   at the ends: C, L, BL, EL, NL, V, W, BW, EW, SEN, BSEN, ESEN, PAR,
   BPAR, EPAR, PAGE, BPAGE, EPAGE, BR, ER, and strings. Also SET ENTITY,
   SET WORD NODELIMITER, SET PARAGRAPH WPS, and SET SEARCH's effect on
   strings.
3. **The parser** (P01, P02): counts and their bounds, signs, blanks,
   repeats, the final `.`, the prompt form, and every error's text and
   where it stops the line (whether commands before the error are done).
4. **The delete buffers** (D01, U01, R01): the cursor after each D and
   each undelete, both ways, with line terminators.
5. **Insertion** (I01, R01): I's two forms, `^Z` and Ctrl/Z, `^c`, ASC,
   DATE's form.
6. **Case** (C01, C02): CHGC, CHGL, CHGU, DLWC, DUPC, DMOV, and
   CHNGCASE's chart as CHGCSR gives it.
7. **Select ranges, buffers, and substitution** (S01, B01, B02): SEL,
   DESEL, TGSEL, SSEL, CLSS, CUT, APPEND, PASTE, KS, S, SN, and SUBS's
   definition.
8. **Tabs and FILL** (T01, F01): TAB's stops, TC's error, the level SHOW
   TAB shows, TADJ's two counts, FILL's entities.
9. **The rest** (X01): what BELL, DEFK, HELP, REF, TOP, SHL, SHR, KS, and
   XLATE say or do in hardcopy change mode.

## The probe's run (2026-12-11)

The author ran `edt168.script` and `edt168b.script` on the simh VAX
(VMS 7.1, EDT V3.12-03). The captures are `testdata/edt168/vax/`
`edt168.capture` and `edt168b.capture`.

- **The first tries.** The first try of the first half waited for
  `<LF>C*` and timed out at every prompt, because EDT writes LF before
  CR. The waits are now `<CR>C*`.
- **The second half's first try** opened no files: VMS had been booted
  again, and the script never set its directory. It also found that I
  alone starts no insert state. Both were fixed (S03; I and R followed
  by a line ending in `^Z`).
- **The runs kept.** The second tries had no failed wait but one:
  DEFK, which waits for a key (X01, below).

The captures are the oracle for each text, column, and byte. This
section gives the rules they show, by the survey's nine questions.
"Unconfirmed" marks what they don't settle; `edt168c.script` asks about
most of it.

### 1. Hardcopy change mode's frame (E01 to E03)

- **The line shown.** After CHANGE and after every command line, EDT
  shows the current line with the cursor's character in brackets, then
  the prompt `C*`. The frame is line mode's, the prompt being
  `<CR><LF>C*` (SHOW PROMPT HCCHANGE).
  - The line starts with a CR, as line mode's output does after a line
    read.
  - A message comes before the line: BEL, the text, a line end. The
    texts are "Advance past bottom of buffer", "Backup past top of
    buffer", "String was not found", "Invalid subcommand", "Invalid
    entity", "Numeric value illegal", "Parenthesis mismatch", "Invalid
    character code", "No select range active", "Select range is
    already active", "Attempt to PASTE current buffer", "Attempt to CUT
    or APPEND to current buffer", "Could not align tabs with cursor",
    and "That key is not definable".
  - An empty line typed at `C*` shows the line again and moves nothing.
- **How the cursor shows.**
  - On a character: `[A]lpha line one`.
  - On a line's terminator: `Delta[<CR>]`. An empty line is `[<CR>]`.
  - At the buffer's end: `[EOB]`, alone.
  - On a control or 8-bit character: brackets around Appendix A's
    symbol (`[^G]`, `<FF>` before `[<CR>]` on the form-feed line).
  - Tabs are expanded from the output column, the `[` counted: a tab at
    column 0 is `[` and seven blanks and `]`; `This\tis` with the cursor
    on `i` is `This` and four blanks, then `[i]s`.
  - A line longer than the terminal's width is broken at the width.
    The break has no CR here, as the line mode TYPE's has.
  - A line of three blanks with the cursor on the first is `[ ]` and two
    blanks.
- **CHANGE** in line mode, with the terminal HCPY, enters hardcopy
  change mode. SET NOKEYPAD makes no difference.
  - With no range, the cursor is where it was. A Ctrl/Z and CHANGE
    again leave it on the same column, mid-line (I01's
    `ne two[C]harlie`).
  - A line number puts the cursor at that line's start (`CHANGE 3`), and
    a number past the end at `[EOB]`, with no message.
  - A string puts it on the character after the match (`CHANGE "line"`
    gives `line[ ]three`). A string not found is line mode's "String was
    not found", and EDT stays in line mode.
  - `=buffer` goes to that buffer; a new one shows `[EOB]`. `=MAIN`
    went to MAIN's first line, not its last current line (unconfirmed:
    Y03).
  - `;commands` run after the move, with or without a blank before the
    `;` (`CHANGE 2;2W`, `CHANGE;L`). An error there (`;3C` at `[EOB]`)
    is shown, and EDT stays in change mode.
  - A qualifier is "Unrecognized command option". `C` and `CHA` are
    CHANGE.
- **EX** goes back to line mode at the `*` prompt, showing nothing. The
  current line is the cursor's (TYPE . after EX shows it).
- **Ctrl/Z at `C*`** goes back to line mode, as EX does. The reverse
  video `Exit` before it is the terminal driver's echo of Ctrl/Z.
- **The nokeypad QUIT** ends EDT at once: `<ESC>>` (the keypad back to
  numeric, as line mode's QUIT writes at a VT100), then DCL's prompt.
  On an LA36 it writes nothing. `QUIT/SAVE` quit the same way, the rest
  of the line ignored, and wrote no file (X02's directory).
- **EXT** runs its line as line mode's commands, `;` between them.
  - Their output is shown, then an empty line, then the cursor's line
    without a CR before it. With no output there is only the empty line
    and the line.
  - EXT alone is line mode's null command: the next line typed, and the
    cursor at its start.
  - An error is line mode's caret and text.
  - `EXT ...;CHANGE ;2C` runs the nokeypad commands after the line
    commands.
  - A line command that moves the current line (FIND, TYPE) moves the
    cursor to that line's start. TYPE of a range moves it to the
    range's first line.
  - `EXT TYPE =buffer` makes that buffer current, as in line mode.
- **SET TERMINAL HCPY** shows `Hardcopy, scroll, noeightbit, noedit` (as
  `testdata/edt167` found). EDIT/EDT on an LA36 starts as `Hardcopy,
  noscroll, noeightbit, noedit`, SHOW SCREEN 80, and CHANGE goes to
  hardcopy change mode.
- **Keys under HCPY.** SHOW KEY GOLD 7 is "No definition" after SET
  TERMINAL HCPY, where at a VT100 it is `EXT ?'Command: '.` (edt167's
  G01). The keypad's definitions don't exist for a hardcopy terminal.
- **Lazy reading.** MAIN is read lazily, as in line mode: SHOW BUFFER
  in change mode showed `MAIN 1*` and `2*`.

### 2. The entities (M01 to M07)

- **C** goes through line terminators. `-C` from a line's start goes to
  the previous line's terminator. Past either end, the cursor stops at
  the end (`[EOB]`, or the top's first character) and EDT says
  "Advance past bottom of buffer" or "Backup past top of buffer". The
  same is true of every entity and count: `-20C` from column 9 goes to
  the top and errs.
- **L** goes to the start of the next line. `-L` goes to the start of
  the current line, or of the previous one from a line's start. From
  the last line, L goes to `[EOB]`; from `[EOB]`, it errs.
- **EL** goes to the current line's terminator, or the next line's from
  a terminator. `-EL` goes to the previous line's terminator.
- **BL** went backward with no sign under ADV: to the current line's
  start, or the previous line's from a start. So did `-BL`.
- **NL** went forward with `-` too (`-NL` from Charlie to Delta).
- **V** keeps the column across lines: to a short line's terminator, an
  empty line's `[<CR>]`, `[EOB]`, then the column again on longer
  lines. V follows the direction (BACK: up).
- **W** (SET WORD DELIMITER) goes to the next word's start.
  - A word ends at a blank, tab, or terminator; blanks after it are
    skipped.
  - Punctuation is part of the word (`fox.`, `words-and-hyphens;`,
    `(parens)`).
  - A line's terminator is a word of its own, so an empty line's
    `[<CR>]` is one too.
  - `-W` goes to the previous word's start.
  - With SET WORD NODELIMITER, the terminator is no word: W from `[Y]es.`
    goes to the next line's first word.
  - With SET ENTITY WORD `' -,'`, the comma and hyphen are words of
    their own (`line[,]`, `words[-]and`). (SHOW ENTITY needs a name:
    "Entity must be WORD, SENTENCE, PARAGRAPH or PAGE".)
- **BW and EW.** BW went backward to the current word's start, or the
  previous word's from a start, with any sign. EW went forward to where
  W goes (past the trailing blanks) with any sign: `-EW` went forward.
- **SEN** goes to the next sentence's start. A sentence ends at `.`,
  `!`, or `?` followed by a blank or a terminator. The blanks after it
  and one terminator are skipped, so `here.` then an empty line lands
  on the empty line's `[<CR>]`, and `ends.` then a line of blanks lands
  on its first blank. `Mr.` ends a sentence. `-SEN` goes backward to
  sentence starts.
- **BSEN and ESEN.** BSEN went backward (to this sentence's start, or
  the previous one's) with any sign. ESEN went forward to the ending
  punctuation (`fox[.]`) with any sign: `-ESEN` went forward. With SET
  ENTITY SENTENCE `';'`, SEN stops after `;`.
- **PAR** goes to the character after two terminators in a row: a line
  of blanks is no break. From the last paragraph it goes to `[EOB]`;
  then it errs. `-PAR` goes back to paragraph starts.
  - With SET PARAGRAPH WPS, PAR skips the further empty lines (to
    `[F]ourth`). SHOW PARAGRAPH says `wps ` (a trailing blank, as
    `testdata/edt167` found).
  - SET ENTITY PARAGRAPH `'Mr.'` makes PAR stop after the string.
- **BPAR and EPAR.** BPAR went backward; with no boundary before the
  cursor, it went to the top and erred, even from column 3 of the first
  line. EPAR went forward to the terminator where the boundary begins.
  At it, EPAR and `-EPAR` stayed, with no message.
- **PAGE** goes to the character after a form feed: the form-feed
  line's terminator (`<FF>[<CR>]`), then `[EOB]`. `-PAGE` goes back to
  it, then to the top. EPAGE goes to the form feed (`[<FF>]`) and stays
  there with any sign. BPAGE goes to the top, and errs from it. SET
  ENTITY PAGE `'paragraph'` stops after each match, found under SET
  SEARCH GENERAL.
- **BR and ER** go to the first character and `[EOB]`, with any sign or
  count.
- **Strings.** A string search moves the cursor to the match's start
  (SET SEARCH BEGIN) or after it (END).
  - The search begins one character past the cursor, so `"o"` from
    `[f]ox` finds `f[o]x`.
  - `-"o"` searches backward, under the SET SEARCH matching.
  - `""` and `''` search for the search string again.
  - A count finds the nth match. Short of it, the cursor stays on the
    last match found, with "String was not found" (`-2"e"`).
  - Not found: BEL, "String was not found", the cursor unchanged.
  - An unclosed string runs to the line's end.
  - Strings in a row are searched in turn (`"a""b"`).
  - A doubled quote is not an escape: `'it''s'` is `'it'` then `'s'`.
  - `"x"BACK` and `"x"ADV` search that way, and the direction is set
    only if the string is found: after a failed `"Delta"BACK`, C still
    went forward.
- **ADV and BACK** set the direction for C, L, W, V, SEN, and the
  string search. `+` or `-` overrides it for one command. Which way
  each B and E entity goes under BACK and with `+` is `edt168c`'s Y01
  and Y02.

### 3. The parser (P01, P02)

- **Commands run one at a time as they are read**, and the line stops at
  the first error, with the commands before it done:
  - `3C ` (a trailing blank) moves 3, then says "Invalid subcommand";
  - `C=X`, `L=MAIN`, `C.`, `C;L` run C or L, then err;
  - `SEL L` with a range active errs at SEL, and L isn't done;
  - `CHG` is C, then "Invalid subcommand" at `HG`, and the
    `CHANGE` typed at `C*` was C (moved, or "Advance past bottom").
- **Repeats.** A repeat group is read whole before it runs: `3(C` is
  "Parenthesis mismatch" with no move. `3C)` moves 3 and ignores the
  `)`. `()` and `3()` do nothing. Groups nest (`2(2(C))`) and take
  blanks inside. A sign before a group's count is ignored (`-2(C)` went
  forward). `2-(C)` is "Invalid subcommand".
- **Blanks** between commands are optional; a blank at the line's start
  is taken, but one at the end is an error. Lowercase is taken (`bl`,
  `el`, `Cl` is C then L).
- **Signs.** The last sign wins: `-+3C` went forward, `+-C` and `--C`
  backward.
- **Counts.** A count may be 0 (no move) or have leading zeros. 32767 is
  the largest; 32768 and 99999 are "Numeric value illegal", with no
  move.
- **Errors.**
  - "Invalid subcommand": a word that is no verb or entity (`ZZZ`, `3`,
    `-`, `+`, `=`, `.`, `;`, `GOLD`, `?'text'`, `SX`).
  - "Invalid entity": a verb whose entity is wrong (`D`, `DZ`, `D3`,
    `CHGCZ`, `RESET` = R with `ESET`, `D?'What? '`, `SSEL` alone, `SSEL
    'line'`, `CUT=MAIN`).
  - The prompt form `?'text'` and GOLD are refused at `C*` (they are
    key-definition words, Phase 170).
- **S and SN alone.** `S` with no strings and no search string moved the
  cursor to the line's terminator; SN with none did nothing.

### 4. The delete buffers (D01, U01, R01)

- **D with an entity** deletes from the cursor to where the entity goes,
  either way, and leaves the cursor at the deletion's start.
  - `DC` deletes the cursor's character; `-DC` the one before.
  - `DW` deletes the word and its blanks; `DBW` back to the word's start;
    `DEW` (from `fox[.]`) the rest of the word and its blanks.
  - `D2W` deletes two words.
  - `DEL` deletes to the terminator, not including it. `DBL` deletes
    back to the line's start.
  - `DL` deletes the line with its terminator (on an empty line, the
    line). `DNL` deletes to the next line's start. `-DL` from a line's
    start deletes the previous line.
  - `D"str"`, `DSEN`, `DPAR`, `DER`, `DBR` (nothing, at the top).
  - `DC` on the last terminator of a one-line buffer empties it.
  - An entity that errs deletes nothing, but the cursor moves to the
    limit: `-DW` from `fox[I]t` (the line's first word) said "Backup
    past top of buffer" and left the cursor at `[f]oxIt`. `-DC` at the
    top errs and deletes nothing.
- **UNDC, UNDW, UNDL** insert the buffer's text before the cursor.
  - After a forward delete, the cursor is on the first character put
    back. After a backward one, it is after the text: `-DL` then UNDL
    left `[B]ravo`. `-DC` at `[EOB]` then UNDC left the new empty line.
  - A count puts the text back n times, the cursor on the first
    character of all of them.
  - With nothing deleted, they do nothing.
  - A terminator in a buffer goes back as a line break.
  - `DC` on a terminator joins the lines (`Bravo[C]harlie`), and UNDC
    splits them again with the cursor on the terminator.
  - `DW` on a terminator deletes it alone (it is a word).
  - A failed delete leaves the buffer as it was: `-DC` at the top
    errs, and UNDC still put back the `A` of the DC before.
  - `-DC` at `[EOB]` filled the character buffer with the last line's
    terminator, which UNDC put back as an empty line.
- **R** in hardcopy change mode is D: `RW` deleted the word, and what
  followed on the line was read as commands (`RWReplaced^Z` is
  "Invalid entity" at `Replaced`). R fills the delete buffers as D
  does (UNDW after RW, UNDL after RL). The insert state is the screen's
  (Phase 169).

### 5. Insertion (I01)

- **I's text** runs to `^Z` or the line's end, and goes before the
  cursor, which stays on its character.
  - `I second^Z` keeps the leading blank.
  - `I^Z` and `I` alone insert nothing; there is no insert state here.
  - `^` in I's text is a plain character: `Ix^My^Z` inserted `x^My`.
  - A count or a group repeats the insert (`3Icd^Z`, `2(Iab^Z)`).
  - Commands may follow the `^Z` (`Ief^Z3C`).
- **The circumflex.** `^c` inserts the control character, with a count
  (`3^A`). The letter's case doesn't matter (`^z`). `^[` is ESC, and
  `^?` is code 255 (`<XFF>`). `^` alone at the line's end inserted a
  `^Z` after a `^z` command; `edt168c`'s Y06 asks why. *(Y06: the
  read buffer's next byte; Decision 11.)*
- **ASC.** `nASC` inserts code n: none is NUL (`^@`); 7 is `^G`; 13 is a
  CR character, shown `<CR>`, not a line break; 32 is a blank; 255 is
  `<XFF>`. 256 is "Invalid character code". `2(66ASC)` inserts BB.
- **DATE** inserts ` 11-DEC-2026 21:12:13 `: a blank, the date and time
  to the second, a blank. It goes before the cursor, which stays where
  it was, at a line's end too. Whether a day below 10 has a leading
  blank or zero is unconfirmed; VMS's `$ASCTIM` gives a blank.

### 6. Case (C01, C02)

- **CHGC, CHGL, CHGU** change the letters between the cursor and where
  the entity goes.
  - Going forward, the cursor ends after them (`CHGCC`: `m[a]ynard`).
    Going backward, it ends at their start (`-CHGCW`, `CHGL-W`,
    `CHGC-BL`).
  - `3CHGCC` and `CHGC3C` do the same.
  - `CHGUL` and `CHGLL` change the line and move to the next line's
    start.
- **DUPC and DLWC** change every letter the cursor passes over in a
  later move or search, until DMOV:
  - `-L` from a line's start lowered the whole line above;
  - a search from line 1 to line 4 raised everything passed over;
  - a move over only a terminator changes nothing.
- **CHGCSR with no select range** follows CHNGCASE's chart:
  - On the search string's first character just after a search (SET
    SEARCH BEGIN), it changes the whole string, and the cursor ends
    after it (`ALBU[q]uerque`).
  - After the search with SET SEARCH END, the cursor after the string,
    it changes the string, and the cursor ends on its first character
    (`[N]EW`).
  - Otherwise it changes one letter (forward: the cursor's, then one
    right) or the letter to the left (backward: the cursor ends on it).
  - With a count, it changes n letters, the cursor after them forward
    and on the leftmost backward.
  - After CLSS, or with the cursor away from the string, it is the
    one-letter case.
  - A character that is no letter is passed over unchanged.
  - CHGLSR and CHGUSR follow the same chart.

### 7. Select ranges, buffers, and substitution (S01, B01, B02)

- **Select ranges.**
  - SEL marks the cursor, and a verb on SR acts between the mark and
    the cursor, then ends the range: SEL after CHGUSR was taken.
  - A second SEL is "Select range is already active". DESEL with none
    says nothing. TGSEL toggles.
  - DSR or CUTSR with none is "No select range active".
  - A range set backward works (`SEL -BL -L DSR`).
  - EXT TYPE SELECT types the range's whole lines and moves the cursor
    to the first. With no range, it says "No select range active", then
    types the current line (line mode's rule, Phase 167).
- **SSEL"str"** searches and selects the match: forward, the cursor ends
  after it; backward (`-SSEL`), at its start, with the mark at its end
  (a later DSR from `[EOB]` deleted from the string's end).
  - `SSEL""` searches for the search string. After a failed search that
    string is the one not found (`SSEL"zebra"`, then `SSEL""` is not
    found).
  - SSEL alone and `SSEL 'x'` are "Invalid entity".
- **CUT and APPEND.** CUT puts the entity's text in the buffer (PASTE,
  or `=name`, made if new), with a terminator after it. A cut line is
  that line and an empty one; a cut terminator alone is two empty
  lines. APPEND adds after the buffer's text, merging with its last,
  partial line.
- **CUT's line numbers.** CUT's lines are numbered as INSERT's are
  between 0 and the buffer's old first line, before the old lines are
  dropped. The run's chain fits `buffer.Numbering` exactly: 1, 2; then
  0.1, 0.2; then 0.01, 0.02; then 0.001, 0.002. Eleven lines before
  0.0001 gave 0.00001 to 0.00011.
- **APPEND's and PASTE's line numbers** aren't settled: SAVE's 1, 3, 5,
  6 after a CUT and two APPENDs; MAIN's 2.1 for a line pasted between 2
  and 3; 1.4. `edt168c`'s Y04 asks line by line.
- **PASTE** inserts the buffer's text before the cursor, dropping the
  added terminator, and the cursor ends after it.
  - `3PASTE` pastes three times.
  - `PASTE=name` of a buffer not there makes it and pastes nothing.
  - `PASTE =SAVE` is PASTE, then "Invalid subcommand".
  - `PASTE=MAIN` in MAIN is "Attempt to PASTE current buffer".
  - `CUTL=MAIN` is "Attempt to CUT or APPEND to current buffer".
  - A buffer named in a command that fails is still made: SUBS's
    `CUTSR=DELETE`, refused for want of a range, left a buffer DELETE.
- **KS.** PASTEKS forward leaves the cursor on the pasted text's last
  character. Backward it was one before the first. KS alone moved the
  cursor back one. `edt168c`'s Y05 asks both again on a plain line.
  *(Y05: backward, the first; see "The third part".)*
- **S/s1/s2/** replaces the next match from the cursor (forward from one
  past it). Forward, the cursor ends after the replacement. Backward
  (`-S`), it ends at the replacement's start.
  - A count does n substitutions (`9S/e/E/` over two lines). Short of
    n, it is "String was not found", the cursor after the last one.
  - s1 left out is the search string, which any search sets (S///
    deleted the next `e`, the last S's s1). s2 left out deletes. `S`
    alone uses the search string and deletes.
  - With no search string (after CLSS), `S//new/` inserted `new` at the
    line's end, not at the cursor.
  - **Delimiters**: `*`, `!`, `/`, and a digit (`S1x1y1`) are taken; a
    letter is "Invalid subcommand". An unclosed `S/x/y` or `S/x`
    searches for x.
- **SN** repeats with both buffers, in either direction, with a count.
  Not found is "String was not found".
- **CLSS** empties the search string.

### 8. Tabs and FILL (T01, F01)

- **TAB under SET NOTAB** inserts count tab characters before the
  cursor, which stays on its character (column 0 or mid-line).
- **TAB under SET TAB n** at column 0 inserts the level times n columns
  of indent before the cursor: tabs for each 8 columns, then blanks
  (level 6 of size 4: three tabs; level 1: four blanks). Mid-line it
  wasn't tried.
- **TC** sets the level to the cursor's display column divided by the
  size (column 24 at size 4: level 6). A column that isn't a multiple
  is "Could not align tabs with cursor". Under NOTAB, TC, TD, TI, and
  TADJ did nothing and said nothing.
- **TD and TI** change the level by their count; it stops at 0 (`9TD`
  from 9). SHOW TAB shows it: `tab size 4; tab level 9`. govax's
  `tabShown` always says level 1, and the level starts at 1
  (unconfirmed: TAB at level 1 before any TC inserted four blanks).
- **TADJ** shifts whole lines by its level count times the size:
  `TADJL` by one size, `2TADJL` by two. A minus shifts left, stopping
  at column 0. The entity count and sign say which lines: `TADJ2L`,
  `-9TADJ4L` from the top, and `TADJ-L` from `[EOB]` (the last line).
  The cursor goes where the entity goes. The new indent is tabs and
  blanks, as TAB ADJUST's is.
- **FILL** takes any entity, W and C too, not only the manual's five. It
  fills the whole lines the entity touches, and the cursor goes to the
  start of the line after them.
  - With no select range, FILLSR is "No select range active".
  - FILL's breaks and its trailing blanks are line mode's (Phase 167's
    `fill.go`). The leading blank left by two blanks after `!` stays,
    as an indent.
  - The new lines' numbers fit `buffer.FillNumber`'s rule as line
    mode's do (0.1, 0.2, 0.3, 0.4, 1.4; refilled, 0.01, 0.11, 0.21,
    0.31, 1.31): subtask 7 checks it line by line.

### 9. The rest (X01)

- **BELL** writes a BEL, then the line.
- **DEFK** in hardcopy change mode says "Press the key you wish to
  define" and reads one key. The script's next line was taken: H was
  "That key is not definable", and `ELP` ran as commands. That shifted
  the rest of X01 by one line, so each output there belongs to the
  command before.
- **REF, TOP, SHL, `2SHL`, SHR** only show the line again.
- **XLATE** with text (`XLATEdir^Z`) is "Invalid subcommand".
- **HELP** wasn't seen (DEFK took it); `edt168c`'s Y06 asks. *(Y06:
  the keypad's help, read key by key; Decision 12.)*

### The third part: `edt168c.script` (run 2026-12-11)

It ran after the first two, in the same directory, and asked about
what they left open. Its capture is `vax/edt168c.capture`. Four waits
failed, all in Y06: HELP shows the keypad's help and reads keys until
the space bar, so the lines typed after it were taken as help keys
(below). TEXT.TXT's lines, counted from 0, are `The quick...` (0),
`Second line...` (1), an empty line (2), `A new paragraph starts here.
It has two` (3), `lines and ends.` (4), three blanks (5), `Third` and a
tab... (6), `went home.` (7), two empty lines (8, 9), `Fourth...` (10),
the form feed (11), and page two (12, 13).

- **Y01 and Y02: the entity table.** From (3,9), from (3,0), and from
  (3,40), the line's terminator, each entity was tried plain, with `-`,
  under BACK, and under BACK with `+`. Three kinds:
  - **Follow the direction and the sign** (the sign wins: BACK `+C` goes
    forward): C, L, V, W, SEN, PAR, PAGE, and EL. EL forward goes to the
    current line's terminator, or the next line's from a terminator;
    backward, to the previous line's terminator, from anywhere in the
    line.
  - **Always backward**: BL, BW, BSEN, BPAR, BPAGE, BR. Each goes to the
    start of the entity the cursor is in, or the previous one's from a
    start: BL from (3,0) went to (2,0), the empty line; BW from (3,0) to
    (2,0), a terminator being a word; BPAR from (3,0) to the top.
  - **Always forward**: NL, EW, ESEN, EPAR, EPAGE, ER. EW goes where W
    goes: from (3,40), `[l]ines`.
  - **Sentences.** SEN forward finds the next sentence end at or after
    the cursor (`.`, `!`, `?`, then a blank or a terminator) and lands
    past its blanks and one terminator. From (3,28), a blank after
    `here.`, it skipped `It` and went to `ends.`'s next start, the first
    blank of line 5. Backward, it goes to the last sentence start before
    the cursor: from (3,28) and (3,30) both, (2,0), the empty line after
    line 1's `here.`. BSEN from (3,9) went there too.
  - **Paragraphs.** A paragraph starts after two terminators in a row.
    PAR from (3,9) went to (9,0), the second empty line (lines 7 and 8's
    terminators); BPAR and `-PAR` from inside it to (3,0); from (4,3),
    `-PAR` went to (3,0).
  - **Words from a blank**: from (3,28), W and EW went to `[I]t`, `-W`
    and `-BW` to `[h]ere`.
- **Y03: the cursor across line mode.**
  - EX, then CHANGE with no range, left the cursor on its column. So
    did EX, `TYPE .`, CHANGE, and the EXT forms `TYPE .`, `TYPE 1` (the
    same line), and SHOW BUFFER.
  - EX, FIND 5, CHANGE put it at line 5's start: a line command that
    changes the line leaves column 0.
  - CHANGE with a range always starts the line: `CHANGE =MAIN .` from
    `The[ ]quick` gave `[T]he`.
  - `FIND =MAIN` and `CHANGE =MAIN` go to MAIN's first line (the range
    `=MAIN` is the whole buffer), not to where MAIN's cursor was.
    `=MAIN .` is MAIN's current line. Whether each buffer keeps a column
    isn't seen (unconfirmed).
  - EXT FIND and TYPE of another buffer make it current, the cursor at
    its range's first line (`EXT TYPE =PASTE WHOLE` then showed
    `[B]ravo`, PASTE's first line); the script came back by `EXT FIND
    =MAIN`.
  - `EXT INSERT;other line` at `[EOB]` of an empty buffer printed
    `[EOB]` before the frame's empty line (line mode's INSERT;text shows
    the current line after it, as Phase 167 has it).
- **Y04: CUT, APPEND, and PASTE's line numbers.** Line by line:
  - CUT into an empty buffer gives 1, 2 (`Bravo` and the empty partial
    line after it); into one with lines, numbers between 0 and the old
    first line, the old lines then dropped (0.1, 0.2, 0.3; then 0.01).
  - PASTE of `Bravo` and its break at Delta's start (between 3 and 4)
    made `3.1 Bravo`; Delta kept 4.
  - PASTE of `BravoDelta`, a break, and `Ec` into `ho| final line`
    (line 6): `5.1 hoBravoDelta`, `6 Ec final line`. The pasted whole
    lines go before the cursor's line, numbered between it and the line
    before; the text before the cursor goes to the start of the first;
    the cursor's line keeps its number, with the last partial line at
    its start.
  - APPEND numbers its lines after the buffer's last line (from 0.01:
    1.01, 2.01; from 2.01: 3.01; from 0.2: 1.2, 2.2). The buffer's
    partial last line joins the first new line, which keeps the new
    number: `0.01 Bravo` and APPENDL of `Delta` gave `1.01 BravoDelta`,
    `2.01` (empty).
  - PASTE at `[EOB]`: the whole line was numbered after the last (7);
    the partial line `Ec` became a line numbered `1159131213.58095`, the
    number's field overflowing TYPE's column. As a 48-bit value it is
    the bytes `0F 'a' 'l' ' ' 'l' 'i'`, a piece of `Echo final line`:
    EDT left the field unset and read old memory. govax numbers that
    line after the last instead (DEVIATIONS.md; the oracle lists it).
  - **`BR 3C CUTW` cut all of `Bravo`**, not the `vo` from the cursor,
    and left the line empty. D01's `DEW` from `fox[.]` deleted from the
    cursor. Unexplained; `edt168d`'s Z01 and Z02 ask again.
- **Y05: KS.** The manual's rule holds: PASTEKS forward leaves the
  cursor on the pasted text's last character (`Alph[a]`), backward on
  its first (`Alp[h]a`). KS not right after a PASTE moves back one
  character either way, through a terminator (`BR L KS` gave `Alpha line
  one[<CR>]`). edt168b's BACK PASTEKS of `vo` and a break went one
  further back than the text's first character, as if the break counted
  two; Z03 asks. `3PASTE` and `2PASTE` of lines number them all at once
  (0.1, 0.2).
- **Y06: the circumflex alone, HELP, XLATE.**
  - **`^` at the line's end takes the next byte of the terminal's read
    buffer**, left there by an earlier, longer read: `^` right after
    `CHANGE` was typed at `*` inserted `^H` (`H`, CHANGE's second
    letter); `C ^` then `^N`, and `^A ^` then `^G` (its fourth and fifth).
    edt168b's `^` after `^z` gave `^Z`. The byte goes through `^c`'s
    rule (its low five bits). Line mode's reads and change mode's share
    the buffer. What is there before anything was typed that far is
    unconfirmed (Z05 asks).
  - **HELP** shows the keypad diagram (cleared and drawn with VT52
    sequences: `<ESC>H<ESC>J`), "*** For help on a key, press the
    key." and "*** To exit, press the spacebar.", then reads one key at a
    time. Return draws the diagram again; a letter shows its GOLD key's
    page (`E`: TAB INCREASE (GOLD E); `R`, `W`: REFRESH; `A`, `a`: TAB
    COMPUTE; `T`: TAB ADJUST; `Z`: EXIT) or "No help available for that
    key"; `3` is "That key is not definable". Each page ends "To return
    to the keypad diagram, press the return key", "To exit from HELP,
    press the spacebar", "For help on any other keypad key, press the
    key". The space bar ends it: `<SI><ESC>G`, then the line shown and
    `C*`. The text is EDT's help library's (Phase 171).
  - So the script's `""`, `3HELP`, `R`, `RW`, `RWIabc^Z`, and `EXT TYPE`
    were help keys until the blank in `EXT TYPE 1`, after which `TYPE
    1` was a command: "Invalid subcommand". R wasn't tried (Z06 asks).
  - UNDW with an empty word buffer showed the line, no message.
  - **XLATE** alone, `XLATEabc`, and `XLATE^Z` are all "Invalid
    subcommand".
- **Y07: the line shown.**
  - With SET TEXT END `'The End'`, the cursor at the end shows `The End`
    with no brackets: the brackets of `[EOB]` are the default text's.
  - Code 252 under NOEIGHTBIT shows as `<u">` (Appendix A), and a tab
    after it is expanded from column 4: `<u">` and four blanks, then
    `[A]lpha`. Under EIGHTBIT, the byte itself, and the tab from column
    1. The cursor on the tab brackets its expansion: `<FC>[` six blanks
    `]Alpha`, the `[` taking a column.
  - The break comes at the terminal's width (80), counting the brackets,
    not at SET SCREEN's: a line of 83 broke after 80 at SET SCREEN 40
    too, and the cursor on column 79 split its brackets (`...F[` then
    `G]HIJ`).

### The fourth part: `edt168d.script` (written 2026-12-11)

237 statements, for what the third run left open: CUTW and DW from inside
a word (Z01) and Y04's path again (Z02); KS after a paste that ends in a
break, and `PASTE KS` with a blank (Z03); the numbers when UNDL, UNDC,
UNDW, and PASTE split a line, and PASTE at `[EOB]` again (Z04); `^` past
anything typed (Z05); HELP left by the space bar, and R (Z06). The phase
went on without it, what it would settle marked unconfirmed.

### The fourth run (2026-12-12)

The author ran `edt168d.script` on 2026-12-12; no wait failed. Every
case answers its question:

- **Z01, Z02: D and CUT take a whole word.** `BR L 3C CUTW` from
  `Bra[v]o` cut `Bravo` and left the line empty, on the line read from
  the file and on a pasted one (`De[l]ta` cut `Delta`), and Z02 cut it
  again with the move and the cut on separate lines. `3C DW` from
  `Cha[r]lie line` left `[l]ine three`. `2C DEW` from `li[n]e three`
  left `li[t]hree`, from the cursor, as D01's DEW did, and edt168b's
  CHGCW from `m[A]ynard` kept the `m`. So W going forward, for the
  verbs that take text out, starts at the word's first letter; EW, and
  W for the other verbs, start at the cursor. `-CUTW` from an empty
  line's start cut the terminator before it, two empty lines in PASTE.
- **Z03: KS backward.** BACK PASTEKS of `vo` and a break went back
  four, onto the `a` before the text, as edt168b's; of two whole lines
  (19 characters and two breaks) it went back 22, onto the terminator
  before the text, not the 23 that counting each break two gives. With
  Y05's `ha` (two), the distance is the text's length, a break one,
  and one more when the text has a break. `PASTE KS` with a blank is
  PASTEKS.
- **Z04: the numbers of a split line.** UNDL at `Alp[h]a line one`
  (line 1) made `1 AlpBravo` and `2 ha line one`: inside a line, UNDL is
  numbered as UNDC and UNDW (`1 AlpBr`, `2 avoha line one`; `3 Ch`,
  `4 arlie ...`), the line keeping its number for its first part. PASTE
  at `Al[p]Br` (line 1) of two lines made `0.1 Alavoha line one`, `0.2
  Ch`, `1 pBr`: PASTE's rule holds, the line keeping its number for its
  last part. PASTE of `vo` at `[EOB]` showed `0.00002 vo`, another
  number VMS left unset.
- **Z05: `^` past what was read** inserted `<A`>`, code 192, at column
  41 and again at 42: NUL less 64. `^?` is 255 and `^z` 26 by the same
  rule, a small letter made a capital first.
- **Z06: HELP and R.** Each HELP showed the keypad diagram and was left
  by the space bar, `3HELP` once; leaving it wrote `<LF><SI><ESC>G<ESC>H
  <SI><ESC>G<CR><LF>` before the line. HELP then `A` showed GOLD A's
  page. R, RW, `RWIabc^Z`, UNDW, `3R`, and `RIx^Z` all matched govax.

## Decisions (from the run)

1. **One engine, two loops.** The nokeypad engine (parser, cursor,
   entities, verbs, the session's state) is plain Go in `internal/edt`,
   with no screen. Hardcopy change mode is a loop over it that prints
   the line after each command. Phase 169's screen modes drive the same
   engine.
2. **The cursor is a place in a buffer**: a line index, and a column in
   that line's text, the column equal to the text's length being the
   terminator. `[EOB]` is the index `Len()`, column 0.
   - Each buffer keeps its cursor, as it keeps its current line (its
     column unconfirmed).
   - The current line line mode sees is the cursor's line.
   - Back from line mode (EX then CHANGE, or EXT), the column is kept if
     the current line is still the cursor's line, else it is 0 (Y03).
     A line mode range that reached the buffer's end sends it to 0 too:
     EXT TYPE WHOLE did, on the same line, where EXT TYPE 1 THRU 2 kept
     it (edt168b's U01, I01, R01).
   - CHANGE with a range starts its first line, column 0; `=MAIN` is
     the whole buffer, so its first line.
3. **Run as read.** A command line is read one command at a time and
   each runs before the next is read. A repeat group is read whole (to
   its `)`) first. The first error stops the line: BEL, the message,
   then the line shown.
4. **Movement errs at the end it reaches.** (A W rule added from the
   fourth run: D, R, CUT, and APPEND with W going forward from inside a
   word take the whole word, edt168d's Z01; other verbs, and EW, start
   at the cursor.) An entity that runs past
   either end leaves the cursor at that end and errs. A verb whose
   entity errs changes nothing, but the cursor still moves (D01's
   `-DW`).
5. **Entities by table.** Each entity is a row: its forward motion, its
   backward motion, and whether it follows the direction and the sign.
   Y01 and Y02 settle the table: C, L, V, W, SEN, PAR, PAGE, and EL
   follow the direction and the sign; BL, BW, BSEN, BPAR, BPAGE, and BR
   always go back; NL, EW, ESEN, EPAR, EPAGE, and ER always go forward.
6. **Line numbers come from the buffer model's rules.**
   - A line split by I, UNDC, UNDL, or PASTE, a line from CUT, and a
     filled line are numbered by `buffer.Numbering` (INSERT's) or
     `buffer.FillNumber` (FILL's).
   - CUT inserts before the target buffer's old lines and then drops
     them (the run's chain, above).
   - APPEND numbers after the buffer's last line, its partial last line
     joining the first new one, which keeps the new number.
   - PASTE inserts its whole lines before the cursor's line, numbered
     between it and the one before as one block of all its pieces, the
     partial last one counted (B01: PASTE of `Bravo` and a break between
     1 and 2.1 gave 1.1); the cursor's line keeps its number. UNDL
     counts only its whole lines (U01: between 0 and 2, 1).
     At `[EOB]`, the last partial line is numbered after the last, where
     VMS left the number unset (DEVIATIONS.md).
   - D across a terminator keeps the first line's number (edt168b's
     `1 ...line oneBravo`), unless it began at a line's start: then the
     line it ends in keeps its own (DL of line 1 left `2 Bravo`).
   - UNDC, UNDW, and UNDL inside a line keep the line's number for its
     first part and number the rest as INSERT would after it (Z04); UNDL
     at a line's start puts whole lines before, as U01.
7. **R is D in hardcopy change mode**, filling the delete buffers. I
   inserts its line's text to `^Z` or the end, and nothing alone. Phase
   169 gives both their insert state on the screen.
8. **HCPY has no keypad definitions.** SHOW KEY under SET TERMINAL HCPY
   says "No definition" for a preset key, as on VMS. The definitions
   come back with SET TERMINAL VT100 (unconfirmed: whether they come
   back as the defaults or as they were).
9. **DEFK reads a key** in hardcopy change mode, as on VMS: a read of
   one character at the terminal, "That key is not definable" for a
   plain key. Defining one is Phase 170's. Until Phase 169 gives the
   terminal key reads, DEFK and HELP read a line and take its
   characters as keys, Return its end, the rest typed ahead for the
   next C* read, shown after the prompt as the driver echoes it: what
   VMS did with the probe's typed-ahead lines (X01's DEFK took HELP's H,
   and `C*ELP` followed). *(Resolved in Phase 169: a driven terminal
   reads keys; the line read stands in only where none can.)*
10. **DATE's text** is a blank, `$ASCTIM`'s date and time without the
    hundredths, and a blank, from the session's clock. The oracle
    replaces it with a fixed text on both sides.
11. **The read buffer.** The session keeps the bytes of the terminal's
    command reads (line mode's and change mode's), each read writing
    over the start. `^` at a line's end takes the byte after the line,
    as VMS's EDT does; past anything ever read it is a NUL. `^c` is c,
    a small letter made a capital, less 64, wrapping: so `^` past the
    read is code 192 (Z05).
12. **HELP in change mode** reads keys as VMS's does, until the space
    bar: Return, a letter, and any other key each get their page.
    Until Phase 171 gives it the help library, its pages are line mode
    HELP's message, and the oracle leaves Y06 out after HELP. (Z06:
    the space bar ends it, and govax's line read takes it as the key.)
    *(Resolved in Phase 171: the pages are EDTHELP.HLB's, laid out as
    Y06's and Z06's; the oracle still leaves Y06 and Z06 out, their text
    being govax's.)*
13. **XLATE** is "Invalid subcommand" at a terminal, with or without
    text (there is no calling program).
14. **KS** going forward moves back one character: after a PASTE, onto
    the pasted text's last character. Going back, it moves back as far
    as the last PASTE's text is long, a break counting one, and one more
    when the text has a break: after the PASTE, onto its first
    character, or with a break the one before; anywhere else just as
    far (Y05's BACK KS went back two, the last PASTE being `ha`; Z03's
    two lines, 22). With no PASTE before, one (unconfirmed). Whether
    the one more is for any break or for ending in one is unconfirmed.

## Where things stand

The phase is done: every subtask, 2026-12-11, and the fourth run's
answers folded in on 2026-12-12. EDT's nokeypad language runs in
hardcopy change mode, and every EDT case of the four captures matches
VMS byte for byte but three: X01's DEFK key read *(Resolved in Phase
169: X01 matches from DEFK on, compared joined)*, and HELP's pages in
Y06 and Z06. Y04 and Z04 match but for a line number VMS left unset
(DEVIATIONS.md). What's left:

- Phase 169: the screen, change mode at a VT100 and VT52 (CHANGE there
  is "Unrecognized command" until then), and key reads for DEFK and
  HELP *(key reads resolved in Phase 169, subtask 2)*.
- Phase 170: key definitions (DEFK defines nothing yet; SHOW KEY's
  table). Phase 171: the help library for HELP's pages, and the
  journal. *(Resolved in Phase 171.)*

## Progress log

### 2026-12-11

- Planned with the program (Phase 166's doc).
- Subtask 1 begun.
  - Read Part IV of the EDT Reference Manual whole, with the line-mode
    and keypad pages it refers to (its text by `pdftotext`; the scratch
    copy isn't kept).
  - Surveyed Phases 166 and 167's `internal/edt` for what the nokeypad
    language can use: search, settings, FILL, TAB ADJUST, the display,
    and the keys.
  - Wrote "The survey" and the probe `testdata/edt168`: `edt168.script`
    (14 cases) and `edt168b.script` (12 cases), with its README.
  - Both scripts parse. MKTEXT.COM ran on govax and wrote TEXT.TXT's
    tab, blank line, and form feed as intended.
  - Waiting for the author's run on the simh VAX.
- The author ran the probe.
  - The first try of `edt168.script` waited for `<LF>C*`, but EDT ends
    a line with LF, then CR, so the waits became `<CR>C*`.
  - The first try of `edt168b.script` found no files (VMS booted again,
    and no SET DEFAULT), and that I alone starts no insert state, so
    Ctrl/Z after it went to line mode. S03 now sets the directory, and
    I and R are typed in their one-line form.
  - The second tries ran: `vax/edt168.capture` with no failed wait,
    `vax/edt168b.capture` with one (DEFK waits for a key).
- Read both captures whole. Wrote "The probe's run" by the survey's nine
  questions, ten decisions, and subtasks 2 to 10 rewritten.
  - CUT's line numbers fit `buffer.Numbering` between 0 and the old first
    line, checked against the run's chain.
- Wrote `edt168c.script` (S04, Y01 to Y07) for what the run left open:
  the B and E entities' directions, the cursor across modes, APPEND's
  and PASTE's numbers, KS, `^` alone, HELP, and the line shown under SET
  TEXT, SET SCREEN, and EIGHTBIT. It parses (626 statements).
- Subtask 1 done.
- The author ran `edt168c.script`: `vax/edt168c.capture`, four failed
  waits, all after HELP, which read the next lines as help keys until
  the blank in `EXT TYPE 1`.
- Read it whole and wrote "The third part": the entity table (three
  kinds), the cursor across line mode, CUT's, APPEND's, and PASTE's
  numbers (and VMS's unset number for a partial line pasted at
  `[EOB]`), KS by the manual's rule, `^` alone as the read buffer's next
  byte, HELP's key loop, XLATE, and the line shown under SET TEXT, the
  width, and EIGHTBIT. Decisions 2, 5, and 6 revised; 11 to 14 added.
- `BR 3C CUTW` cut a whole word, which nothing explains. Wrote
  `edt168d.script` (S05, Z01 to Z06; 237 statements) to ask that and the
  rest again; the phase doesn't wait for it.
- Subtask 2 done: `nokeypad.go`'s `nkReader` gives a line's commands one
  at a time (sign, count, verb or entity by the longest word, the
  entity's sign and count, `=buffer`, strings, I's text to `^Z`, S's
  delimiters, `^c`, repeat groups read whole, EXT's and QUIT's rest of
  the line), with P01's and P02's errors. The session keeps the read
  buffer (Decision 11), which `^` at a line's end reads.
  `TestNKReader` holds P01, P02, and every other case's command forms.
  - A top-level `)` ends the line (P01's `3C)`; what follows it is
    unconfirmed). An error inside a repeat group stops the group before
    any of it runs (unconfirmed). A bad name after `=` is "Invalid
    subcommand" (unconfirmed). GOLD, RESET, and `?'text'` are refused
    here; Phase 170 reads them in key definitions.
- Subtask 3 done.
  - `cursor.go`: the cursor as a place (`pos`) in the stream of lines
    and terminators, and the entity table, each row an entity's motions
    and its way (the direction, or always forward or back). `nkrun.go`:
    the engine's state, the verb table (ADV, BACK, DLWC, DUPC, DMOV so
    far), the move command, counts, V's kept column, string searches,
    the letters passed over under DLWC and DUPC, and the cursor across
    line mode (`fromLineMode`, `nkLeave`, `nkEnter`). `output.go`'s
    `cursorText` is the line with the bracketed cursor.
  - `probe_test.go` replays the captures' change-mode steps against the
    engine, the message and line after each: M01 to M07, P01 (to its S),
    P02, Y01, Y02, and Y03 (to CHANGE with a range) all match VMS.
  - **Backward to the top.** A backward word, sentence, or paragraph
    motion that finds no start before the cursor goes to the top, and
    errs only if no boundary lies at or before the cursor: `-DW` from
    `fox[I]t` erred and DBW from `quick [f]ox` didn't (D01); BPAR from
    column 3 of the first line erred, from the first paragraph's
    terminator and the second's start it didn't (M05, Y02). The top
    bounds a page, so BPAGE errs only from the top. Unconfirmed beyond
    those cases.
  - **`"x"BACK` and `"x"ADV`** are one command: the search goes that
    way, and the direction is set only if the string is found (M02's and
    M07's failed `"Delta"BACK` and `"paragraph"BACK`, after which C and
    `""` went forward).
  - Unconfirmed, as no case shows them: V's column counts characters,
    not display columns; EL from the last terminator goes to `[EOB]`;
    under SET SEARCH END a forward search begins one past the cursor as
    under BEGIN, and a backward one finds a match ending before it.
- Subtask 4 done: the editing verbs (`verbs.go`).
  - D and R (R is D here, Decision 7), I, `^c`, ASC, DATE, CHGC, CHGL,
    CHGU, and CHNGCASE's chart for SR with no select range; the
    undeletes and CLSS, which C02 needs, with them. A count repeats the
    verb one entity at a time.
  - `deleteRange`, `insertSplit`, `insertLines`, and `insertAtEnd` split
    and join lines by Decision 6. The run showed one rule more: a
    delete from a line's start keeps the number of the line it ends in
    (U01's DL of line 1 left `2 Bravo`).
  - A line mode range that reaches the buffer's end costs change mode
    its column (Decision 2): EXT TYPE WHOLE put the cursor at its line's
    start, EXT TYPE 1 THRU 2 kept it (unconfirmed beyond TYPE; a guess
    at why, not a rule VMS states). The check asks the buffer for the
    range's last line, not its length, so it reads no more of the input.
  - `cursorShown` breaks the shown line at the terminal's width;
    `probe_test.go` compares wrapped lines and EXT's frame, and replays
    D01, U01, I01, R01, C01, and C02, which all match VMS. Ctrl/Z leaves
    change mode in the replay as EX does; its ` Exit ` is subtask 8's.
- Subtask 5 done: the delete buffers, written with subtask 4's verbs
  (`fillDeleted`, `undeleteVerb`) and replayed in U01, D01, and R01.
  `verbs_test.go`'s `TestDeleteBuffers` walks the manual's rules in one
  session: nothing deleted puts nothing back, a count keeps the last
  piece, `D"one"` fills no buffer, a terminator goes back as a break,
  UNDL's count, and the lines' numbers after each split and paste. The
  replay compares the cursor's line, not EXT TYPE's numbers; subtask
  9's oracle compares the whole output.
- Subtask 6 done: select ranges and buffers (`select.go`).
  - SEL, DESEL, TGSEL, SSEL (the mark at the string's start going
    forward, its end going back), SR in D, R, CHGC, CHGL, CHGU, CUT, and
    APPEND, and line mode's SELECT range (`selectRange`: the lines the
    range touches, one ending at a line's start left out; the range
    stays active, unconfirmed).
  - CUT, APPEND, and PASTE with buffers, made when named even if the
    command fails, and their messages. A buffer's lines are the text's
    pieces: the terminator CUT adds is what makes the last a line.
  - The numbering rules, settled by the replay: PASTE numbers its
    pieces as one block, the partial last counted (Decision 6). APPEND
    and CUT as Decision 6 had them. KS (Decision 14, revised: BACK KS
    goes back the last PASTE's length anywhere).
  - S and SN: s1 left out is the search string, s2 left out deletes; S
    alone deletes the search string; with no search string the empty
    string is found at the line's end (B02, unconfirmed beyond it).
    Each search starts one past the cursor, a count's repeats too
    (unconfirmed).
  - `probe_test.go` replays S01, B01, B02, Y04 (to `BR 3C CUTW`, which
    waits for edt168d's Z01), and Y05, and P01 whole. It now compares
    each EXT command's line mode output with VMS's too, so every TYPE's
    line numbers are checked; MAIN reads its lines as needed, as a
    session's does, so SHOW BUFFER's counts match. Five EXT outputs are
    subtask 8's (`probeLineKnown`): SHOW KEY under HCPY, the caret of an
    EXT error, which counts the `EXT ` VMS echoed, and the bell before
    an EXT message.
  - `TestCutAppendNumbers` follows Y04's later steps (APPEND, CUT into
    a buffer with lines, PASTE at `[EOB]`) on its own.
- Subtask 7 done: tabs and FILL (`tabs.go`).
  - TAB: a tab character under NOTAB; under SET TAB, at a line's start,
    the level times the size as tabs, then blanks, elsewhere a tab. A
    count repeats it (unconfirmed under SET TAB).
  - TC, TD, TI over `Settings.TabLevel`, which starts at 1, and SHOW
    TAB shows it now (it always said level 1). Under NOTAB they do
    nothing.
  - TADJ and FILL act on the whole lines the entity touches, an end at
    a line's start left out (`entityLines`), and leave the cursor at
    the start of the line after them: the run showed TADJ does too
    (`TADJ-L` from `[EOB]` shifted the last line and stayed at
    `[EOB]`), not where the entity goes, as the survey had it. TADJ's
    minus is the shift's, its entity going its own way.
  - FILL found a rule line mode's filler lacked: after a line filled to
    the width, the blanks before the next word less one stay as that
    line's indent (F01's ` Over`). `fill.go` has it now; edt167's
    oracles still pass.
  - `probe_test.go` replays T01 and F01, every line number with them.
- Subtask 8 done: hardcopy change mode (`change.go`).
  - CHANGE in line mode: its range (a line's start, a string just after
    the match, a buffer alone its first line), `;commands`, and the
    loop at `C*`, in line mode's frame. At a VT100 or VT52 it is still
    "Unrecognized command" until Phase 169's screen. Run by EXT, CHANGE
    moves and runs its commands in place (`settleCursor` gives the
    cursor its column after the line commands before them).
  - EX and Ctrl/Z back to line mode; the nokeypad QUIT's lone `<ESC>>`,
    nothing at a hardcopy terminal; EXT's output, then an empty line
    with no CR before it if EXT wrote nothing (E02's `EXT FIND 4`); an
    EXT error's caret counting the `EXT ` (`commandLineAt`); a message
    line mode says without a caret coming after a BEL under EXT (S01).
  - BELL, DEFK, HELP (Decision 9's interim key reads; HELP's pages line
    mode HELP's message until Phase 171), REF, TOP, SHL, SHR, XLATE.
  - SHOW KEY under HCPY says "No definition" for a preset key
    (Decision 8). SET SCREEN under HCPY writes no VT100 sequence (Y07;
    unconfirmed in line mode).
  - `Options.Terminal`: EDIT/EDT gives EDT its terminal's kind
    (`dclcmd`'s `edtTerminalKind`: a VT52 or VT55 is VT52, an ANSI CRT
    VT100, any other Hardcopy), so an LA36 starts as `Hardcopy,
    noscroll` (E03). Leaving EDT at a hardcopy terminal writes no VT100
    sequence (unconfirmed).
  - `session_probe_test.go`'s `TestProbeSessions` replays every EDT
    case of the three captures through `Run`, at a terminal that echoes
    as VMS's driver does, and compares every byte of every step: all
    match but three, listed with their reasons (DEFK's key read, HELP's
    pages, and Y04's CUTW). It checks each session ends where VMS's did.
    It replaces subtask 3's cursor-only replay (`TestProbeMovement`),
    and holds Y03 whole.
  - `change_test.go` covers DEFK's and HELP's key reads with type-ahead
    and CHANGE at a VT100 and a VT52.
- Subtask 9 done: `multitest`'s `TestEDT168Oracle` types the three
  scripts at govax's driven console and compares case by case
  (`runEDTOracle`). DATE's text is normalized by the oracles' time
  pattern, its hundredths now optional. DUMP and SET
  TERMINAL/DEVICE_TYPE steps are left out, as in edt167's oracle. The
  cases listed as differing: the setup (S01, S03, S04), X01 (DEFK's
  key read), Y06 (HELP's pages), and Y04 (from its CUTW on). Every
  other case matches VMS.
  - Two fixes it found. The nokeypad QUIT writes a CR after `<ESC>>`,
    and alone at a hardcopy terminal: VMS's DCL prompt followed one,
    and govax's DCL writes none at a line's start. SET
    TERMINAL/DEVICE_TYPE=LA36 keeps a VT100's characteristics, so
    `edtTerminalKind` goes by the type's name first, and E03's LA36
    starts EDT hardcopy, as on VMS.
- Subtask 10 done: the documents. USERS-GUIDE.md's EDT section gains
  hardcopy change mode (CHANGE, the `C*` prompt, the nokeypad commands
  by kind, EXT, EX and QUIT) with an example run on govax; HELP EDIT
  /EDT (`edit.hlp`, `helplib.hlb` rebuilt) describes CHANGE;
  `internal/edt/doc.go` describes the nokeypad engine and the change
  loop; CLAUDE.md's map names edt168 and its oracles; DEVIATIONS.md has
  a Phase 168 entry (PASTE at `[EOB]`'s number, Y04's CUTW, DEFK and
  HELP's line reads, and the unconfirmed rules). Phase 168 is done.

### 2026-12-12

- The author ran `edt168d.script` (no failed wait); "The fourth run"
  has what it shows. Its answers folded in:
  - D, R, CUT, and APPEND with W going forward from inside a word take
    the whole word (`takeRange`; Z01, Z02), which also makes Y04's CUTW
    match. CHGCW and DEW stay at the cursor (C01, D01).
  - UNDL inside a line is numbered as UNDC and UNDW, the line keeping
    its number for its first part (Z04).
  - KS backward goes back the paste's length, a break one, and one more
    when it has a break (`pasteLength`; Z03).
  - `^c` is c, a small letter made a capital, less 64, wrapping, so `^`
    past the read gives code 192 (Z05); `^?` and `^z` come out as before.
  - Decisions 4, 6, 11, 12, and 14 revised.
- `TestProbeSessions` and `TestEDT168Oracle` replay edt168d too. The
  KEY SPACE steps are a key read without echo. Both tests put govax's
  number in place of the one VMS left unset on a PASTE's last line at
  `[EOB]` (Y04, Z04) and compare the rest, so Y04 is held whole now.
  Every case matches but X01, Y06, and Z06 (HELP's pages and its
  leaving sequence, Phase 171's).
