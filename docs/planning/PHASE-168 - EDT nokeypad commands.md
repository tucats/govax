# Phase 168 — EDT: nokeypad commands and hardcopy change mode

**Status:** planned 2026-12-11; subtask 1 done 2026-12-11 (`edt168c.script` waits for its run); subtask 2 next.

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
   2026-12-11; `edt168c.script`, the third part, waits for its run)
2. **The parser** (Decision 3): a reader that gives one command at a
   time.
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
3. **The cursor and the entities** (Decisions 2, 4, 5).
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
4. **The editing verbs** on the buffer model.
   - D with every entity, the cursor after it.
   - I and the circumflex (Y06's `^` alone), ASC, DATE (Decision 10).
   - R as D (Decision 7).
   - CHGC, CHGL, CHGU with entities and CHNGCASE's chart for SR with no
     range.
   - Splitting and joining lines at a column, numbered by Decision 6.
   - Tests: D01, I01, R01, C01, C02.
5. **The delete buffers.**
   - The character, word, and line buffers, filled by D and R by their
     entity.
   - The terminator stored as `<CR>` and put back as a break.
   - UNDC, UNDW, UNDL with counts, the cursor by the last delete's
     direction.
   - Tests: U01, and D01's buffers.
6. **Select ranges and buffers.**
   - SEL, DESEL, TGSEL, SSEL (both ways, `""`), SR in every verb, the
     range's end after a verb, and EXT TYPE SELECT.
   - CUT, APPEND, PASTE with buffers, made when named, and their
     messages.
   - CUT's numbering (Decision 6), with APPEND's and PASTE's from Y04.
   - KS from Y05.
   - S and SN (counts, signs, strings left out, an empty search string,
     not found), CLSS.
   - Tests: S01, B01, B02.
7. **Tabs and FILL.**
   - TAB (NOTAB's tab characters, SET TAB's indent at column 0).
   - TC's display column and its error; TD and TI with counts.
   - The tab level in Settings and in SHOW TAB.
   - TADJ's level and entity counts over `fill.go`'s `adjustIndent`.
   - FILL with any entity over `fill.go`'s filler, the cursor after,
     the numbers by `FillNumber`.
   - Tests: T01, F01.
8. **Hardcopy change mode.**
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
9. **The oracle.** `TestEDT168Oracle` replays the three scripts as
   `TestEDT167Oracle` does, through `runEDTOracle`, DATE's text
   normalized. The cases govax doesn't match are listed with their
   reasons.
10. **Documents**: USERS-GUIDE.md's nokeypad section and hardcopy change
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
  `^Z` after a `^z` command; `edt168c`'s Y06 asks why.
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
- **HELP** wasn't seen (DEFK took it); `edt168c`'s Y06 asks.

### The third part: `edt168c.script` (written 2026-12-11)

It runs after the first two, in the same directory:

- **Y01, Y02**: every entity from a mid-line place, with ADV, `-`,
  BACK, and BACK with `+`; the B and E entities from a line's start
  and from its terminator; W, EW, BW, SEN, and PAR from a blank between
  sentences.
- **Y03**: the cursor across EX, CHANGE, EXT FIND and TYPE, and changes
  of buffer (`=MAIN` and `=MAIN .`).
- **Y04**: the line numbers in MAIN, PASTE, and a named buffer after
  each CUT, APPEND, and PASTE.
- **Y05**: PASTEKS and KS both ways on a plain line; PASTE with a count.
- **Y06**: the circumflex alone (first, after C, after `^A`), HELP
  followed by Return, R alone, XLATE alone.
- **Y07**: SET TEXT END in the line shown; an 8-bit character and a tab
  under the cursor with EIGHTBIT and NOEIGHTBIT; a long line broken at
  SET SCREEN 80 and 40, with the cursor near the break.

It parses (626 statements).

## Decisions (from the run)

1. **One engine, two loops.** The nokeypad engine (parser, cursor,
   entities, verbs, the session's state) is plain Go in `internal/edt`,
   with no screen. Hardcopy change mode is a loop over it that prints
   the line after each command. Phase 169's screen modes drive the same
   engine.
2. **The cursor is a place in a buffer**: a line index, and a column in
   that line's text, the column equal to the text's length being the
   terminator. `[EOB]` is the index `Len()`, column 0.
   - Each buffer keeps its cursor, as it keeps its current line.
   - The current line line mode sees is the cursor's line.
   - A line command that sets the current line puts the column at 0.
   - What Y03 shows of `=MAIN` versus `=MAIN .` is subtask 3's.
3. **Run as read.** A command line is read one command at a time and
   each runs before the next is read. A repeat group is read whole (to
   its `)`) first. The first error stops the line: BEL, the message,
   then the line shown.
4. **Movement errs at the end it reaches.** An entity that runs past
   either end leaves the cursor at that end and errs. A verb whose
   entity errs changes nothing, but the cursor still moves (D01's
   `-DW`).
5. **Entities by table.** Each entity is a row: its forward motion, its
   backward motion, and whether it follows the direction and the sign.
   The run shows that B entities (but BL's sign, unconfirmed) go back
   and E entities but EL go forward regardless. Y01 and Y02 fill the
   table; until then the rows hold what the run shows.
6. **Line numbers come from the buffer model's rules.**
   - A line split by I, UNDC, UNDL, or PASTE, a line from CUT, and a
     filled line are numbered by `buffer.Numbering` (INSERT's) or
     `buffer.FillNumber` (FILL's).
   - CUT inserts before the target buffer's old lines and then drops
     them (the run's chain, above).
   - APPEND's and PASTE's rule is subtask 6's, from Y04.
7. **R is D in hardcopy change mode**, filling the delete buffers. I
   inserts its line's text to `^Z` or the end, and nothing alone. Phase
   169 gives both their insert state on the screen.
8. **HCPY has no keypad definitions.** SHOW KEY under SET TERMINAL HCPY
   says "No definition" for a preset key, as on VMS. The definitions
   come back with SET TERMINAL VT100 (unconfirmed: whether they come
   back as the defaults or as they were).
9. **DEFK reads a key** in hardcopy change mode, as on VMS: a read of
   one character at the terminal, "That key is not definable" for a
   plain key. Defining one is Phase 170's.
10. **DATE's text** is a blank, `$ASCTIM`'s date and time without the
    hundredths, and a blank, from the session's clock. The oracle
    replaces it with a fixed text on both sides.

## Where things stand

Subtask 1 is done: the survey, the probe's first two runs, the
decisions, and subtasks 2 to 10 rewritten. `edt168c.script` waits for
the author's run. Its answers go into "The probe's run" and settle the
entity table (subtask 3), the cursor across modes (subtasks 3 and 8),
and APPEND's and PASTE's numbers (subtask 6).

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
