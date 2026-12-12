# Phase 168 — EDT: nokeypad commands and hardcopy change mode

**Status:** planned 2026-12-11; subtask 1 begun 2026-12-11 (the probe waits for its run).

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

## Subtasks (as now seen)

1. **The survey and its probe** (`testdata/edt168`, in hardcopy change
   mode on the simh VAX, where the cursor shows as text): each entity's
   movement in both directions from chosen positions, at line ends and
   the buffer's ends; each verb's effect and the cursor after it; the
   undelete cases; CHGC's table (the keypad CHNGCASE chart); SUBS's
   definition `CUTSR=DELETE PASTEKS""`; the error texts. Rewrite
   subtasks 2 to 10.
2. **The parser**: commands into a tree, with counts, signs, entities,
   strings (with `^c` and the prompt form), buffers, and repeats; the
   errors.
3. **The cursor model and entities**: a position in the buffer (line and
   column, the line terminator as a position, `[EOB]`), each entity's
   movement in each direction, SET ENTITY, the word and paragraph
   options.
4. **The editing verbs**: D, I, R, CHGC/CHGL/CHGU, DATE, ASC, `^c`, the
   default case.
5. **The delete buffers**: D's three buffers and UNDC, UNDL, UNDW, with
   the cursor after each as the manual gives it.
6. **Select ranges and buffers**: SEL, DESEL, TGSEL, SSEL, SR; CUT,
   APPEND, PASTE (any buffer), KS; S, SN, CLSS.
7. **Tabs**: TAB, TADJ, TC, TD, TI; FILL with entities.
8. **Hardcopy change mode**: the `C*` loop, the printed line, EX, EXT,
   QUIT, and CHANGE from line mode when the terminal is HCPY.
9. **The oracle**: `edt168`'s logs replayed; the engine's tests.
10. **Documents**: USERS-GUIDE.md's nokeypad section, doc.go.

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

## Where things stand

Subtask 1's probe is written and waits for the author's run on the simh
VAX. Subtasks 2 to 10 are rewritten from its captures.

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
