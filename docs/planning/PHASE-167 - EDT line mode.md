# Phase 167 — EDT: line mode

**Status:** planned 2026-12-11; done 2026-12-11.

This phase is part of the EDT program (Phases 166 to 172). The program's
plan, survey, and decisions are in
[Phase 166](PHASE-166%20-%20EDT%20plan%20and%20core.md); this doc
refines that plan's entry for Phase 167. Where the two differ, this doc
wins, and its progress log says why. The program's "Rules for every
commit" apply to every subtask here.

Subtask 1 is a survey. It takes the code as it stands when the phase
begins, including what Phase 166 delivered, checks each requirement
below against it, against the manual, and against a probe of EDT on the
simh VAX, and rewrites the subtasks before any other work starts.

## Goal

Every line-mode command of the manual's Part III works as VMS 7.x's
EDT does it, with the same output and messages: a user can do all their
editing at the `*` prompt. At the end of this phase only CHANGE is
missing (it says so), and the help (Phase 171).

## What line mode has (the manual, Part III)

- **Specifiers**: range (`.`, numbers with fractions, `THRU` and `:`,
  `WHOLE`, `BEGIN`, `END`, `BEFORE`, `REST`, `SELECT`, `"string"` and
  `-"string"`, `+n`, `-n`, combinations such as `"Dear Sir:"+1`, `%` in
  front of a word in the implied TYPE); buffer (`=name`, `BUFFER name`,
  a bare name for CLEAR); string (either quote; `/s1/s2/` with any
  delimiter but `%` and `_`).
- **Qualifiers**: `/BRIEF[:n]`, `/DUPLICATE:n`, `/NOTYPE`, `/QUERY`
  (Y, N, A, Q), `/SAVE`, `/SEQUENCE[:initial[:increment]]`, `/STAY`.
- **Commands**: CHANGE (until Phase 169: a message), CLEAR, COPY,
  DEFINE KEY (stored for Phase 170), DEFINE MACRO (Phase 171), DELETE,
  EXIT, FILL, FIND, HELP (Phase 171), INCLUDE, INSERT, MOVE, NEXT, the
  implied TYPE, PRINT, QUIT, REPLACE, RESEQUENCE, SUBSTITUTE,
  SUBSTITUTE NEXT, TAB ADJUST, TYPE, WRITE.
- **SET and SHOW**: AUTOREPEAT, CASE, COMMAND, CURSOR, ENTITY, FNF,
  HELP, KEYPAD, LINES, MODE, NUMBERS, PARAGRAPH, PROMPT, QUIET, REPEAT,
  SCREEN, SEARCH, SUMMARY, TAB, TERMINAL, TEXT, TRUNCATE, VERIFY, WORD,
  WRAP; SHOW BUFFER, FILES, KEY, VERSION. The screen's settings are
  stored and shown here and take effect in Phase 169.
- **Search** (SET SEARCH): GENERAL, EXACT, WPS, CASE INSENSITIVE,
  DIACRITICAL INSENSITIVE over the DEC Multinational Character Set;
  BOUNDED at page markers. Shared with the other modes.
- **Display**: line numbers right-aligned before a tab; SET NONUMBERS;
  SET CASE's apostrophe flags; long lines wrapped at the screen width;
  `[EOB]`; the control-character symbols of Appendix A.

## Subtasks (rewritten 2026-12-11, from the run)

1. **The survey and its probe** (`testdata/edt167`): each command's
   output and messages, abbreviations and their minimums, every range
   form, `/QUERY`'s prompts and answers, the numbers given to copied
   and inserted lines, RESEQUENCE's report, FILL's breaks, the
   diacritical rules of each SET SEARCH form, SHOW's texts, and the
   errors. Rewrite subtasks 2 to 10. (done 2026-12-11: "The survey",
   "The probe's run" with `edt167c`'s third part, the decisions)
2. **Ranges and the command line** (Decision 2): the whole range
   specifier as a list of lines (FOR, `#`, AND, commas, ALL, LAST as
   X03 shows, SELECT's and ORIGINAL's messages, `%` forms, a string or
   number plus or minus lines, five places cut, numbers past 65535); a
   number naming no line for TYPE and for the others; the current line
   after TYPE; the null command between semicolons; Ctrl/C's "Aborted
   by CTRL/C"; the command and qualifier minimums of "The probe's run",
   10, as table rows. (done 2026-12-11)
3. **Buffers**: `=name` and `BUFFER name` by the name rules, made when
   named; FIND (lines, strings from after the last match, buffers,
   `=MAIN .`); CLEAR and its errors; SHOW BUFFER's order, layout, and
   unread `*` count. (done 2026-12-11)
4. **Numbering, copying, and deleting** (Decision 3): `Numbering`
   without `ErrNoRoom`; COPY, MOVE (X02), DELETE, REPLACE (both forms,
   and nothing deleted), `/DUPLICATE`, `/QUERY` with its prompt,
   answers, and complaint; each report and the line shown after.
   (done 2026-12-11)
5. **Search and substitution** (Decision 4): the session's search
   state; SET and SHOW SEARCH's five matchings over the Multinational
   set, BOUNDED kept; SUBSTITUTE with omitted strings, delimiters,
   `/BRIEF`, `/NOTYPE`, `/QUERY`; SUBSTITUTE NEXT and NEXT.
   (done 2026-12-11)
6. **Files** (Decision 6): WRITE and `/SEQUENCE`'s bytes (X01) on WRITE
   and EXIT; INCLUDE (wildcards as X05 shows) and its errors; PRINT's
   pages; RESEQUENCE (X04) and its refusal; a batch log and stream
   files read and written back. (done 2026-12-11)
7. **Formatting**: FILL with SET WRAP and the screen's width, its
   numbers (X06); TAB ADJUST with SET TAB. (done 2026-12-11)
8. **SET, SHOW, and the display** (Decisions 5 and 7): every SET word
   stored with its bounds and messages, every SHOW text; DEFINE KEY
   stored, DEFINE's errors; HELP's message until Phase 171; Appendix
   A's symbols, EIGHTBIT, SET CASE's flags, SET TEXT, SET NONUMBERS,
   SET SCREEN's width and bytes. (done 2026-12-11)
9. **The oracle**: `edt167`'s three captures replayed by multitest
   (`TestEDT167Oracle`, as `TestEDT166Oracle`); the engine's own tests.
   (done 2026-12-11)
10. **Documents**: USERS-GUIDE.md's line-mode section, `doc.go`, the
    README's run. (done 2026-12-11)

## The survey (subtask 1, 2026-12-11)

### The manual

Part III of the *OpenVMS EDT Reference Manual*, read whole (its text
taken from `OVMS_EDT_REF.pdf` with `pdftotext`; the abbreviations it
underlines are lost, so they are the probe's). What it adds to the list
above, or settles:

- **The range specifier** lists only "the more common" forms: `.`, a
  number, `THRU` and `:`, WHOLE, BEGIN, END, BEFORE, REST, SELECT,
  strings both ways, `+n`, `-n`. Elsewhere it uses more: `ALL "string"`
  (`TYPE ALL "CUT"`, under SET SEARCH), `LAST` (the `<null>` command's
  list of words needing `%`), `"Dear Sir:"+1` and `25 -5 THRU 30`
  (a range plus or minus lines). `FOR`, `#`, `AND`, commas, and
  `ORIGINAL`, which other EDTs have, it never names: the probe tries
  them (R01).
- **Buffers.** Names are letters, digits, and `_`, a letter first,
  "more than 80" characters long; `=name` and `BUFFER name` in every
  command, a bare name only in CLEAR. A buffer named is made and becomes
  current (TYPE `/STAY`, WRITE, and PRINT excepted). `=MAIN .` (or
  `=MAIN.`) returns to the line last current there. CLEAR of the current
  buffer goes back to MAIN's last line; MAIN and PASTE are emptied, not
  removed. SHOW BUFFER: `=` before the current one, `No` for an empty
  one, `*` after MAIN's count while unread (Phase 166's B09).
- **COPY and MOVE** `[=b1] [r1] TO [=b2] [r2]`: r1 defaults to the
  current line, r2 to above the current line (or the top of b2), b2
  becomes current. `/DUPLICATE:n`, 1 to 32767, reports "1 line copied 5
  times". DELETE reports "1 line deleted" / "4 lines deleted" and shows
  the line after. REPLACE says "1 line deleted", then takes the text.
- **`/QUERY`** (COPY, DELETE, MOVE, SUBSTITUTE): the line, then a `?`
  prompt (SET PROMPT's default `<CR><LF>?`), answered Y, N, A, Q. The
  manual's examples show both `? Y` and `?Y`.
- **SUBSTITUTE** `/s1/s2/ [=b] [r] [/BRIEF[:n]] [/QUERY] [/NOTYPE]`: any
  delimiter but `%`, `_`, letters, and digits; no range is the first
  match in the current line, a range every match; it shows each line
  changed and "n substitutions", or "No substitutions"; `S///` is
  "String cannot be null", s1 omitted is the search string, s2 omitted
  deletes. SUBSTITUTE NEXT (NEXT): one substitution, no count, no
  message when not found ("stops at the end of the buffer"); NEXT alone
  repeats both strings; `NEXT///` is "Search string cannot be null".
- **WRITE** `file [=b] [r] [/SEQUENCE]` stays in its buffer, writes
  EDT's defaults. **INCLUDE** `file [=b] [r]`: above the range's line,
  a name or type left out taken from the input file's, sequence numbers
  ignored. **PRINT** `file [=b] [r]`: the line numbers in the text, a
  form feed and two blank lines every 60 lines, control characters
  written as EDT shows them. **RESEQUENCE** `[=b] [r] [/SEQUENCE]`:
  `/SEQUENCE` required for a range unless its first line is at most 1;
  it reports the count it had to renumber, including the lines after
  the range pushed up to keep the numbers rising. EXIT and WRITE
  `/SEQUENCE` with no values keep the numbers, fractions "adjusted".
- **FILL** `[=b] [r]`: to SET WRAP's width, else the screen's less one
  (79 at 80); a blank line (blanks only, too) ends a paragraph; no range
  needs a select range ("No select range active" in the screen modes).
  **TAB ADJUST** `[-]n [=b] [r]`: n times SET TAB's value; needs SET TAB;
  no range needs a select range.
- **SET and SHOW**: the manual's texts for SHOW are lowercase words
  (`autorepeat`, `nowps`, `noquiet`, `nodelimiter`, `nowrap`, `50`,
  `7:14`, `general begin unbounded`, `tab size 10; tab level 1`,
  `VT100 scroll noeightbit noedit`, `Help file name: ...`), and `None`
  for SHOW CASE. SET SCREEN in line mode 1 to 132 (govax: 1 to 255,
  Phase 166's Decision 6); SET LINES 1 to 22; SET CURSOR's top below its
  bottom, 0 to 21; SET PROMPT's types can't be shortened. SET COMMAND
  works only in a startup file; SHOW COMMAND shows nothing at the
  prompt. SET TEXT END and PAGE replace `[EOB]` and `<FF>`.
- **Search** (SET SEARCH): GENERAL ignores case and diacritical marks
  (FUR, FÜR, fur, für all match fur); EXACT matches both; WPS makes only
  the search string's capitals need capitals; CASE INSENSITIVE matches
  marks, DIACRITICAL INSENSITIVE matches case; BOUNDED stops at a page
  (a form feed, or SET ENTITY PAGE's string). Which letters of the DEC
  Multinational set are "the same letter with a mark" is govax's to work
  out from Appendix A's table (the probe checks ü, Ü, ó, è).
- **Ctrl/C** during a long command: "Aborted by CTRL/C"; Ctrl/R
  redisplays the line being typed (the driver's own).

### The code (Phase 166's)

- **The parser** (`internal/edt/line.go`): a `scanner`, a table of
  commands with their shortest forms (`lineCommands`: EXIT, INSERT,
  QUIT, SET, SHOW, TYPE), errors as a caret and a reason (`cmdError`),
  generic qualifiers matched by any unique shortening. The table and the
  `qualifiers` reader carry over; each new command is a row.
- **Ranges** (`rangeSpec`, `single`): WHOLE, REST, BEFORE (with `%`),
  numbers, `.`, `+n`, `-n`, BEGIN, END, strings both ways, `THRU` and
  `:`. Missing: everything R01 and R02 try (FOR, ALL, combinations such
  as `"x"+1`, SELECT, LAST, `%END` and `%BEGIN` as a whole range) and a
  range that is a list of lines rather than a span (ALL's, AND's), which
  every command's loop has to take. `rangeSpec` returns a span of
  indices; it becomes a list of lines (or a span and a filter).
- **Buffers**: `bufferSpec` takes `=name` only, with `$` and a leading
  digit allowed (the manual: letters, digits, `_`, a letter first), not
  `BUFFER name`. `buffer.Set` has Get, Find (makes), Select, All;
  CLEAR's removal is missing. Each `Buffer` keeps its own current line,
  so `=MAIN .` needs only the parser.
- **The buffer model** (`internal/edt/buffer`) has what COPY, MOVE,
  DELETE, and REPLACE need: `Insert`, `Delete`, `CopyTo`, `MoveTo`,
  `Clear`, and the lazy read (`Complete`, `Read`) that SHOW BUFFER's `*`
  wants. `Numbering` gives INSERT's numbers to five places
  (`FractionDigits`, unconfirmed) and fails with `ErrNoRoom`; N01 says
  how far VMS goes and what it says.
- **Search**: `searchSpec` folds ASCII case and finds a whole line, with
  no search state. Missing: the search string kept (SUBSTITUTE with s1
  omitted, NEXT), its place in the line (SUBSTITUTE NEXT goes on from
  it), SET SEARCH's five matchings over the DEC Multinational set, and
  BOUNDED. The state belongs to the session, for the other modes to
  share (Phase 168).
- **Files** (`files.go`): `FileSystem` has Open (the input) and Write
  (with `Sequence`, the `/SEQUENCE` numbers). WRITE is `writeFile` over
  a range; INCLUDE needs a read of another file (Open's records, its
  numbers dropped); PRINT needs EDT's printed form written as text.
  `rms/edtfile.go` reads VFC and stream-CRLF records; V01 says how a
  batch log's print control and the stream formats read.
- **Display** (`output.go`): `showLine` (numbers, `/BRIEF`, tabs to the
  screen's stops, lines broken at the terminal's width). Missing: SET
  NONUMBERS, SET SCREEN's width in place of the terminal's, SET CASE's
  flags, SET TEXT's strings, and Appendix A's symbols for control and
  8-bit characters.
- **Settings**: the session holds only `summary`. The rest go in one
  settings value the later phases read (the screen's, the keypad's).

### The probe

`testdata/edt167` (its README lists the cases and the files):
`edt167.script` and `edt167b.script`, run one after the other by `govax
script --command` against the simh VAX, every file made by the scripts.
Both parse; the command procedures that make SEARCH.TXT and SPECIAL.TXT
ran on govax and wrote the bytes intended. What it is to settle, for
subtasks 2 to 10:

1. Every range form EDT takes, and the current line after each (R01,
   R02); which commands take a list of lines (ALL).
2. Buffer names' rules, CLEAR's, SHOW BUFFER's order and layout (B01,
   B02).
3. The numbers INSERT and `/DUPLICATE` give down to the last place, and
   what EDT says when none are left (N01, N02).
4. COPY's, MOVE's, DELETE's, REPLACE's, RESEQUENCE's, SUBSTITUTE's
   reports and the line shown after each; `/QUERY`'s prompt and its
   answers (C01 to P01, U01 to U03, W02).
5. The five SET SEARCH matchings over the Multinational set, BOUNDED,
   and SUBSTITUTE NEXT's place (H01, U03).
6. The files: WRITE's, PRINT's, and `/SEQUENCE`'s records, INCLUDE's
   numbers, a batch log and stream files read and written (W01 to V01).
7. FILL's breaks and TAB ADJUST's tabs or blanks (L01, A01).
8. Every SHOW text at a session's start and after each SET, the bounds
   each SET refuses, and how (G01, G02, K01).
9. The symbols for each control and 8-bit code, SET CASE's flags, SET
   TEXT, SET SCREEN in line mode (Y01).
10. The shortest form of every command, qualifier, and SET or SHOW word
    (Z01, Z02).

## The probe's run (2026-12-11)

The author ran both scripts on the simh VAX (VMS 7.1, EDT V3.12-03);
neither had a failed wait. The captures are `testdata/edt167/vax/`
`edt167.capture` and `edt167b.capture`. They are the oracle for each
text, caret column, and byte; this section gives the rules they show,
by the survey's ten questions. "Unconfirmed" marks what they don't
settle.

### 1. Ranges and the current line (R01, R02)

- **Forms EDT takes beyond the manual's list**: `r FOR n` and `r # n`
  (n lines from r's first; `FOR 0` is one line, a count past the end
  stops at `[EOB]`, `FOR` with no count "Numeric value required");
  `r1 AND r2` and commas (`1,3,6`), lines in the order given; `ALL
  "s"` (the buffer's lines holding s) and `r ALL "s"` (r's lines
  holding s; `TYPE ALL` alone "Quoted string required", none found
  shows `[EOB]`); `%ALL`, `%LAST`; `LAST`; `SELECT` ("No select range
  active", then the current line: line mode has no select range);
  `ORIGINAL n` ("ORIGINAL line numbers no longer an EDT feature", "No
  such line", then the current line); a string or number plus or minus
  lines; `+` and `-` alone as `+1` and `-1`.
- A **range is a list of lines**, not always a span (ALL, AND, commas).
- **Numbers**: a fraction past five places is cut (`1.1234567` is
  `1.12345`); numbers past 65535 are taken (`TYPE 99999999` is
  `[EOB]`). A single number naming no line is the line after it for
  TYPE (or `[EOB]`) but an empty range for COPY, MOVE, and DELETE ("No
  lines copied"). `2THRU3`, `THR`, and `THROUGH` are "Unexpected
  characters after end of command".
- **Strings**: one not found is "String was not found"; for TYPE the
  current line is shown after it, for COPY and FIND nothing.
- **The current line after a command**: TYPE and SUBSTITUTE, the
  range's first line (after `TYPE ALL "meeting"`, line 1); COPY and
  MOVE, the target line (`[EOB]` for `TO END`), in the target's buffer;
  DELETE, the line after, which it shows; FILL, the line after the
  range; INCLUDE and RESEQUENCE, unchanged. LAST showed 7 after `TYPE
  3`, `TYPE 7`: what it names is the third part's
  X03 (below).
- **The null command**: an empty command between semicolons is Return,
  the next line shown (`TYPE 5;;TYPE 6` shows 5, 6, and 6).
- **Ctrl/C in a long TYPE**: the output stops mid-line; the driver's
  `Cancel` echo, ESC 8, CR LF, "Aborted by CTRL/C", CR LF, the prompt.
  The current line is the range's first.

### 2. Buffers (B01, B02)

- **Names**: a letter, then letters, digits, and `_`, case ignored,
  42 characters seen. `=9Z`, `=_Z`, and `=` alone are "Invalid buffer
  name" (the caret after the `=`); `=A$B` and `=A-B` "Unexpected
  characters after end of command". `TYPE BUFFER` with no name "Invalid
  buffer name".
- A buffer named is made: `FIND =name` silently, then current at its
  first line; `TYPE BUFFER NOSUCH2` shows `[EOB]`. `=MAIN .`, `=MAIN.`,
  and `FIND =MAIN .` return to MAIN's remembered line.
- **SHOW BUFFER**: the newest buffer first, MAIN and PASTE last; each
  row `=` (current) or a blank, the name, blanks to the next multiple
  of 8 columns, the count (`No` for none) and blanks to 8 more, `lines`.
  MAIN's count while unread is what has been read so far, with `*`
  (`1*` at the start, `2*` after `TYPE BUFFER MAIN 2`).
- **CLEAR name** is silent, an unknown name too; CLEAR alone "Invalid
  buffer name" (caret at the end); `CLEAR =PASTE` "Invalid buffer
  name"; `CLEAR BUFFER PASTE` and `CLEAR PASTE MAIN` "Unexpected
  characters". A buffer cleared is removed (MAIN and PASTE emptied);
  clearing the current one goes back to MAIN's remembered line.

### 3. Numbers (N01, N02)

- Lines put between two others take INSERT's numbering: the largest
  step of 1, 0.1, 0.01, ... that fits, counted on from the line before,
  not snapped to a multiple of the step (after 2.11, lines before 3 get
  2.21 and 2.31). `/DUPLICATE:150` between 4 and 5 gives 4.001 to 4.15;
  1200 lines between 1 and 2 give 1.0001 to 1.12. Five places, as
  Phase 166 assumed.
- **When no five-place number is left**, each new line takes the line
  before plus 0.00001, and the lines after are renumbered up by 0.00001
  as needed to keep the numbers rising. No message.

### 4. Reports, the line shown, and `/QUERY` (C01 to P01, U01 to U03, W02)

- **COPY**: "1 line copied", "3 lines copied", "1 line copied 3 times",
  "No lines copied", and "1 line copied No times" (`/DUPLICATE:0`, or
  `/DUPLICATE` with no value); 32768 is taken. `COPY 9` with no TO is
  "Error in range specification" (caret at the end); `COPY 1 TO 3 TO 4`
  "Unexpected characters"; a range as the target means its first line;
  `COPY =EMPTY` makes the buffer and reports "No lines copied".
- **MOVE**: "1 line moved", "n lines moved", "No lines moved"; MOVE
  alone "Error in range specification". The into-itself and `/QUERY`
  cases hit numbers that no longer existed (empty ranges): edt167c's
  X02 asked again (below).
- **DELETE**: "1 line deleted", "n lines deleted", "No lines deleted",
  then the line after (or `[EOB]`). At `[EOB]` it says "1 line deleted"
  and deletes nothing.
- **REPLACE**: "n lines deleted", then the insert state; the one-line
  form shows the line after; new lines numbered as INSERT's. When
  nothing is deleted (`REPLACE END;text`), "No lines deleted", and the
  text after `;` is read as the next command.
- **`/QUERY`**: CR and the line, then the prompt CR `?`. Y, y, YES; N;
  A (the rest, then the count); Q (the count). Anything else, an empty
  line, or Ctrl/Z (its `Exit` echo shown) is "Please answer Y(es),
  N(o), Q(uit), or A(ll)" and the prompt again.

### 5. Search and substitution (H01, U01 to U03)

- **SET SEARCH**: GENERAL ignores case and marks; EXACT matches both;
  WPS: a capital in the string needs a capital, a small letter matches
  either, marks exact; CASE INSENSITIVE ignores case only; DIACRITICAL
  INSENSITIVE ignores marks only. Shortened: `CI`, `DI`, `EX`. `SET
  SEARCH CASE` "Unrecognized command" (caret at the end); `SET SEARCH
  GEN BOUND` "Unexpected characters"; a bad or missing word "Invalid
  value in SET command". **BOUNDED doesn't stop at a form feed in line
  mode.** SHOW SEARCH: `general begin unbounded`, and VMS's own
  `diacriticical insensitive ...`.
- **FIND "s"** searches from after the last match (a second `FIND
  "Lunch"` finds the next).
- **SUBSTITUTE**: each changed line shown, then "1 substitution", "n
  substitutions", or "No substitutions" alone. `S///` "Search string
  cannot be null" (caret at the end); the closing delimiter is
  optional; `S/a` and S alone "Invalid string"; `%` or a digit "String
  delimiter must be non-alphanumeric"; with `_` the word is
  "Unrecognized command"; `"` works. `/NOTYPE` shows only the count;
  `/BRIEF:n` shortens the lines shown. `/QUERY` shows each answer's
  result line, the next match's line when it is another line, then the
  count.
- **SUBSTITUTE NEXT** (`S NEXT`, `S N`, `N`): the changed line, no
  count; not found, silent, the current line at `[EOB]`; `NEXT///`
  "Search string cannot be null"; a range after it "Unexpected
  characters".

### 6. Files (W01 to W03, V01)

- **WRITE**: the summary (`SYS$SYSDEVICE:[EDT167]PART.TXT;1 3 lines`,
  `... No lines`), VAR CR MRS 255; `/SEQUENCE`, VFC with a 2-byte
  field (`:65534:1` and `:0:0` taken). The fields' bytes weren't seen
  (DUMP/RECORD hides them): the third part's X01. WRITE alone "File
  specification required".
- **INCLUDE**: silent, above the current line, numbered as INSERT's
  (0.1, ...), the current line unchanged; `=buf` makes the buffer and
  moves there; a file's sequence numbers ignored; a type left out is
  the input's (`.TXT`). A missing file: "Include file does not exist",
  "File name:" and the name, RMS's FNF; a missing directory: "Include
  file could not be opened" and RMS's and SYSTEM's lines. `INCLUDE
  *.TXT` said nothing: the third part's X05.
- **RESEQUENCE**: "13 lines resequenced", "No lines resequenced"; a
  range whose numbers would clash: "Range specified by /SEQUENCE would
  cause duplicate or non-sequential numbers", nothing changed (the
  lines after are *not* pushed up, as the manual says); a range without
  `/SEQUENCE` is taken when the numbers stay rising; past 65535 taken;
  `/SEQUENCE:5` is 5 by 1. `/SEQUENCE:0:0`: the third part's X04.
- **PRINT**: silent; each page a form feed record, two empty records,
  60 lines as TYPE shows them (number in 12 columns), VAR CR MRS 255.
- **A batch log** (VFC, PRN) reads as text, print control dropped, a CR
  LF inside a record shown as `<CR><LF>`; EXIT writes it VAR CR MRS
  255. **Stream, stream-LF, stream-CR** files read as text; EXIT keeps
  the format, MRS 255.

### 7. FILL and TAB ADJUST (L01, A01)

- **FILL**: silent. Width SET WRAP's, else the screen's less one (79,
  29). A blank line, or one of blanks, ends a paragraph and stays as it
  is; words part at blanks only (a tab is in a word and counts to the
  next 8-column stop); a word longer than the width has a line of its
  own; a paragraph's last line ends in a blank; two blanks after a
  period stay; an indented first line keeps its indent. No range, or
  SELECT: "No select range active". The numbers are odd (1 to 6 became
  0.1, 0.2, 1.2, 2.2, 2.3, 3.3, 4.3): it looks like lines put in one by
  one before the next line not yet used, each used line then removed,
  with INSERT's numbering. The third part's X06 tested that, and the width
  exactly met.
- **TAB ADJUST n**: silent; without SET TAB nothing happens. Each
  line's indent becomes its own plus n times the size, not below 0,
  written as tabs then blanks, empty lines too. No range "No select
  range active", no count "Numeric value required"; `TA A` works;
  `TAB 1 7` "Unrecognized command". SHOW TAB `tab size 4; tab level 1`,
  or `notab` (also after `SET TAB 0`).

### 8. SET and SHOW (G01, G02, K01)

At a session's start, SHOW gives: AUTOREPEAT `autorepeat`, CASE `None`,
COMMAND nothing, CURSOR `7:14`, ENTITY WORD a blank, a tab (to
the next stop), and `<LF><VT><FF><CR>`, SENTENCE `.!?`,
PARAGRAPH `<CR><CR>`, PAGE `<FF>`, FILES `Input  File: LIST.TXT;1` and
`Output File: LIST.TXT;1`, FNF `fnf`, HELP `Help file name:
SYS$COMMON:[SYSHLP]EDTHELP.HLB;1`, KEYPAD `keypad`, LINES `22`, MODE
`Line`, NUMBERS `numbers`, PARAGRAPH `nowps ` (a trailing blank),
PROMPT LINE `<CR><LF>*`, INSERT `<CR><LF>` and 12 blanks, INSERTN
`<CR><LF>`, QUERY `<CR><LF>?`, HCCHANGE `<CR><LF>C*`, KEYPAD and
NOKEYPAD empty, QUIET `noquiet`, REPEAT `repeat`, SCREEN `80`, SUMMARY
`summary`, TAB `notab`, TERMINAL `VT100, scroll, noeightbit, noedit`,
TEXT END `[EOB]`, PAGE `<FF>`, TRUNCATE `truncate`, VERIFY `noverify`,
VERSION `V3.12-03` and the copyright, WORD `delimiter ` (a trailing
blank), WRAP `nowrap`. SHOW KEY: `7` `PAGETOP.`, `GOLD 7` `EXT
?'Command: '.`, `CONTROL A` `TC.`, `DELETE` `D-C.`, `FUNCTION 24`
`BL.`, `21` `.`, `CONTROL N` `No definition`. The errors: SHOW alone,
SHOW and an unknown word, SHOW PROMPT alone, SET alone, SET and an
unknown word "Invalid parameter for SET or SHOW"; SHOW ENTITY alone
"Entity must be WORD, SENTENCE, PARAGRAPH or PAGE"; SHOW KEY alone
"That key is not definable".

- **SET**: values shown as set (ENTITY strings as given, MODE CHANGE
  `Change`, PARAGRAPH WPS `wps `, TERMINAL HCPY `Hardcopy, scroll,
  noeightbit, noedit`, WRAP 0 `0`). Bounds: CURSOR's two numbers 0 to
  the lines less one, top below bottom ("Numeric value illegal", no
  caret), `SET CURSOR 5` "':' required"; SET LINES 1 to 22 (it pulls
  CURSOR in: 0:21 became 0:9 at 10 lines, and stays); SCREEN 1 to 255;
  WRAP to 255; no number "Numeric value required". SET COMMAND in a
  session is silent. SET HELP to a missing library: "Help file could
  not be opened", `File name:` and the name; the old one kept. SET TEXT
  END with no string "Quoted string required".
- **SET SCREEN n** in line mode writes CR LF, `ESC [H`, and `ESC [?3l`
  (n to 80) or `ESC [?3h` (above), then the prompt.
- **DEFINE KEY**: stored and shown by SHOW KEY; CONTROL C and CONTROL
  Y taken silently; key 22 "That key is not definable"; no quotes
  "Quoted string required"; no AS "'AS' required". DEFINE MACRO with no
  name "Invalid buffer name"; DEFINE alone "MACRO or KEY required".
- **HELP** with a topic it lacks: "Sorry, no documentation on /ZZZ",
  then "Additional information available:" and the topics, back at the
  `*` prompt (Phase 171's).

### 9. The display (Y01)

- **Symbols**: C0 codes `^@`, `^A`, `^G`, `^H`, `^_`, but `<LF>`,
  `<VT>`, `<FF>`, `<CR>`, `<ESC>`; `<DEL>`; C1 codes by name (`<CSI>`,
  `<APC>`) or `<X80>`; codes the Multinational set leaves undefined
  `<XA0>`, `<XA4>`, `<XFF>`; letters by Appendix A's symbols (`<A'>`,
  `<OE>`, `<u">`, `<y">`, `<U">`, `<o'>`, `` <e`> ``). With SET TERMINAL
  EIGHTBIT the letters are sent as they are, the rest still symbols. A
  form feed alone on a line shows `<FF>`.
- **SET CASE UPPER** puts `'` before each ASCII capital, LOWER before
  each ASCII small letter. *(Corrected by subtask 9's oracle: Y01's
  `'F<U">'R` shows UPPER marks the 8-bit capitals too.)* **SET NONUMBERS**: no
  number, the text from column 1, the insert prompt CR alone. **SET
  TEXT END** replaces `[EOB]` (`-- end --`).
- **Long lines**: at SET SCREEN 40 a line breaks at 40 columns, the
  number's 12 included, with CR LF; the rest from column 1. At the
  terminal's 80 the break is CR LF CR, as Phase 166 found.

### 10. The shortest forms (Z01, Z02)

- **Commands**: CO, CL, D (DELETE), DEF, F (FIND), FIL, FIN, I, INC, M,
  N (NEXT), NE, P (PRINT), R (REPLACE), RES, S and SU, SE, SH, H, C
  (CHANGE), TA A, WR. `W` is "Unrecognized command"; so are `T3` and
  `TYPE3`. Blanks before a command and lowercase are fine.
- **Qualifiers**: one letter where unique (`/B`, `/D`, `/Q`); `/S` is
  "Unrecognized command option" (SAVE, SEQUENCE, STAY); `/ST`, `/SEQ`,
  `/NOT` work, `/N` doesn't. `/BRIEF` alone is 10; `/BRIEF:0` too.
- **SET and SHOW words** need enough letters to be unique among all of
  them: `SC`, `SE`, `SU`, `BU`, `VE`, `VERI`, `TA`, `TE`, `TR`, `WO`,
  `WR`, `KEYP`, `CA`, `CU`, `FI`, `PA`, `NU`, `NONU`, `NOSU`; `W` is
  WRAP, `C` CURSOR, `H` HELP, `L` LINES, `M` MODE, `Q` QUIET, `V`
  VERIFY. `S`, `B`, `T`, `CO`, `A`, `F`, `FN`, `N`, `P`, `R` are
  "Invalid parameter for SET or SHOW"; `K` is SHOW KEY's "That key is
  not definable". QUIT `/ZZZ` "Unrecognized command option".

### The third part: `edt167c.script` (2026-12-11)

The author ran it the same day (`vax/edt167c.capture`, no failed
waits). It answers what the first run left open:

- **X01, `/SEQUENCE`'s records**: each record's 2-byte field is the
  line number as a binary word, low byte first. `/SEQUENCE:10:5` gives
  10, 15, 20, ...; `:7` gives 7, 8, 9, ...; `/SEQUENCE` with no values
  gives each line's own number with its fraction dropped (2.1 and 2.2
  are both written 2); `:65534:1` gives 65534, then 65535 for every
  line after (capped); `:0:0` gives 0 for every line. **A batch log's
  field** is `01 8D` (one line feed before, a carriage return after)
  on every record, and EDT drops it: the file EXIT wrote (JOBNEW.LOG)
  is VAR with the same text. A CR LF inside a record's text is kept as
  two bytes of text.
- **X02, MOVE into its own range** (`MOVE 2 THRU 4 TO 3`, `TO 4`, `TO
  2`) and **to the line after it** (`TO 5`): "3 lines moved", nothing
  changes, not even the numbers, and the current line is the line after
  the range (5). **MOVE `/QUERY`** asks of each line as COPY does; the
  lines answered Y go to the target and are numbered there (13, 14 at
  END); Q gives the count ("2 lines moved"); the current line is the
  target (`[EOB]` for END). A range of numbers some of which name no
  line asks only of the lines that exist ("1 line moved").
- **X03, LAST** is the line current in the buffer that was current
  before the last change of buffer, and with no change since the
  session began, the current line: after `TYPE 3 THRU 5` it is 3, after
  `FIND 2` it is 2, after `COPY 1 TO 4` it is 4; in OTHER after `FIND
  =OTHER` it is MAIN's 6 (and TYPE goes back to MAIN). After `FIND
  =MAIN` from MAIN, MAIN's first line, as `FIND =MAIN` (without `.`)
  goes to the top. *(Settled by subtask 9's oracle: FIND =MAIN from MAIN
  counts as a change of buffer; the replay of X03 needs it.)* LAST is a whole range: `LAST THRU
  7` is "Unexpected characters after end of command".
- **X04, RESEQUENCE `/SEQUENCE`** takes any numbers, fractions and
  repeats included: `:0:0` numbers every line 0, `:1:0` every line 1,
  `:0:1` 0 to 11, `:0.5:0.25` 0.5, 0.75, 1, ...; each "12 lines
  resequenced". Lines with equal numbers are still distinct lines.
- **X05, INCLUDE of a wildcard**: `P*.TXT` and `S*.TXT;*` are "Include
  file could not be opened", `File name:` and the name as typed, and
  `%RMS-F-FNM, error in file name`. `*.TXT` is no wildcard to EDT: the
  `*` takes the input file's name, so it included LIST.TXT (12 lines
  into W2).
- **X06, FILL**: the width is inclusive (a 40-character line stays at
  SET WRAP 40; 41 breaks). The blanks after a line's last word are
  kept as far as the width allows (`dddddddd. ` at 40, from two blanks
  after a period), and a paragraph's last line ends in one blank. The
  numbers, all of them cases for subtask 7:

  | Case | Lines filled | Lines made | Numbers |
  | ---- | ------------ | ---------- | ------- |
  | PARA, WRAP 40 (L01) | 1–6 | 7 | 0.1, 0.2, 1.2, 2.2, 2.3, 3.3, 4.3 |
  | the same, again, WHOLE (L01) | those 7 | 7 | 0.1, 0.2, 1.2, 1.3, 2.3, 3.3, 4.3 |
  | PARA, WRAP 200 | 1–6 | 2 | 1, 2 |
  | PARA, WRAP 20 | 1–2 | 5 | 0.1, 0.2, 0.3, 0.4, 1.4 |
  | PARA, WRAP 30 | 3 | 2 | 2.1, 2.2 |
  | WIDTH, WRAP 40 | 1–2 | 2 | 0.1, 1.1 |
  | WIDTH, WRAP 40 | 4 | 2 | 3.1, 3.2 |
  | WIDTH, WRAP 40 | 6–11 | 1 | 6 |
  | WIDTH, WRAP 2 | 6–11 | 6 | 5.1, 5.2, 6.2, 7.2, 8.2, 9.2 |

  Each made line is numbered as INSERT numbers a line after the one
  made before it (or the line before the range) and before the first
  old line not yet removed. The old lines go as the filling reads on:
  roughly, a line is removed once the reader has passed the line after
  it, a word longer than the width going out as soon as it is read.
  That rule fits every case but the second (refilling lines already
  filled, where unchanged lines keep their numbers at first) and L01's
  third paragraph (two lines kept at 11 and 12). Subtask 7 finds the
  rule that fits all of them, from these cases; if none does, it
  matches the cases it can and logs the rest as unconfirmed.

## Decisions (from the run)

1. **Match VMS's texts, including its oddities**: "1 line copied No
   times", DELETE at `[EOB]` reporting a line, SHOW SEARCH's
   "diacriticical", the text after REPLACE's `;` read as a command when
   nothing was deleted. SHOW VERSION stays govax's own (Phase 166,
   Decision 13).
2. **A range resolves to a list of line indices** in the buffer's
   order of mention, from one parser shared by every command; a
   command that needs a span (FILL, RESEQUENCE) takes the list's first
   to last line. ORIGINAL is parsed only for its message. SELECT is
   always "No select range active" in line mode; Phase 169 gives the
   select range.
3. **Numbering**: five places (Phase 166's `FractionDigits`,
   confirmed). `buffer.Numbering` never fails: where a step of 0.00001
   doesn't fit, it numbers the new lines on by 0.00001 and returns the
   lines after that must move up; `ErrNoRoom` goes. Line numbers aren't
   capped at 65535.
4. **The search state** (string, the place of the last match, the five
   matchings, BOUNDED) belongs to the session, for Phases 168 to 170.
   BOUNDED is kept and shown but has no effect in line mode, as on VMS.
   The marks are ignored by folding each Multinational letter to its
   base letter as Appendix A's table names it (`<u">` to u); `Æ`, `Œ`,
   `ß`, and `ÿ`, which the probe didn't try, are logged as unconfirmed
   (Æ, Œ, ß kept as letters of their own; ÿ to y).
5. **Settings** live in one `Settings` value in the session, every SET
   word stored as VMS shows it, for the later phases to read; SET
   SCREEN, SET LINES, SET CURSOR keep their bounds' rules now. SET HELP
   checks the library through the `FileSystem` (it has to exist).
6. **Files**: INCLUDE reads through a new `FileSystem.Include` (RMS's
   errors given back for EDT's two messages); PRINT writes through
   `Write` with its lines formatted as TYPE's. A batch log's and a
   stream file's reading is `rms/edtfile.go`'s; EXIT keeps a stream
   format. Phase 166's Decision 16's unconfirmed batch-log rule is
   settled: print control dropped. `/SEQUENCE` writes each number's
   whole part, capped at 65535; RESEQUENCE takes any numbers, equal
   ones too, so the buffer model can't assume numbers are distinct.
   An INCLUDE (or other) file name's `*` alone in a field takes the
   input's field; any other wildcard is RMS's FNM.
7. **The display** gets Appendix A's symbols in `output.go`, one table
   of the 256 codes, with SET TERMINAL EIGHTBIT, SET CASE, SET TEXT,
   SET NONUMBERS, and SET SCREEN's width.

## Where things stand

The phase is done (2026-12-11): line mode has every command of the
manual's Part III but CHANGE, and `TestEDT167Oracle` holds 41 of
`testdata/edt167`'s 45 cases to VMS's, the other four listed with their
reasons. What is left, for later phases or a later probe:

- **CHANGE** says "Unrecognized command" until Phase 169 gives the
  screen (and Phase 168 hardcopy change mode); SET MODE CHANGE stays in
  line mode until then.
- **HELP** says its library can't be opened, and SHOW KEY knows only
  the default definitions G01 and the manual show, until Phases 171 and
  170; DEFINE MACRO checks its name only (Phase 171); the journal is
  Phase 171's (edt166's oracle still lists its cases).
- **SET PROMPT** is kept and shown, but line mode's prompts are still
  the defaults (DEVIATIONS.md).
- **Ctrl/C in a long TYPE** stops after the line being shown, where VMS
  stopped in the middle of one (N01, the one case of edt167's that
  differs for EDT's own sake).
- **The unconfirmed rules** are in DEVIATIONS.md's "[Phase 167] EDT's
  line mode", each a candidate for a later probe.

The author tried these on 2026-12-11, and all three worked as
described. For the author to try, at a govax terminal: `EDIT/EDT` a file of some
thousands of lines, `TYPE WHOLE`, and Ctrl/C while it scrolls. EDT
should stop within a screenful or so, the driver's Cancel shown, then
"Aborted by CTRL/C" and the `*` prompt; `TYPE .` should show the
range's first line. Ctrl/S during the TYPE should stop it, and Ctrl/Q
start it again. Then USERS-GUIDE.md's EDT example, typed as it is
there.

## Progress log

### 2026-12-11

- Planned with the program (Phase 166's doc).
- Subtask 1 begun. Read Part III of the EDT Reference Manual whole
  (its text by `pdftotext`; the scratch copy isn't kept) and surveyed
  Phase 166's `internal/edt` (the parser, ranges, buffers, search,
  files, display). Wrote "The survey" and the probe `testdata/edt167`:
  `edt167.script` (15 cases) and `edt167b.script` (18 cases), with its
  README. Both scripts parse; MKSEARCH.COM and MKSPECIAL.COM ran on
  govax and wrote the bytes intended. Waiting for the author's run on
  the simh VAX.
- The author ran `edt167.script` and `edt167b.script` on the simh VAX
  (captures in `testdata/edt167/vax/`, no failed waits). Read both
  whole and wrote "The probe's run", seven decisions, and subtasks 2 to
  10 rewritten. Wrote `edt167c.script` (X00 to X07) for what the run
  left open: `/SEQUENCE`'s VFC bytes and a batch log's by DUMP/BLOCK,
  MOVE into itself and `/QUERY` on real lines, LAST, RESEQUENCE
  `/SEQUENCE:0:0`, INCLUDE of a wildcard, FILL's numbers and its
  width. It parses (235 statements). Subtask 1 done.
- The author ran `edt167c.script` (`vax/edt167c.capture`, no failed
  waits). Wrote "The third part" into "The probe's run": `/SEQUENCE`'s
  fields (whole part, capped at 65535), a batch log's `01 8D` dropped,
  MOVE into its own range a no-op that still reports, LAST, RESEQUENCE
  with any numbers (equal ones too), INCLUDE's `*` taking the input's
  name, FILL's inclusive width and nine numberings for subtask 7 to fit.
  Decision 6 extended.
- Subtask 2 done. The range specifier is its own file,
  `internal/edt/ranges.go`: a range is a `lineList` (its buffer, the
  indices in the order named, the line the current line becomes, and
  whether it was a number naming no line), from one parser every command
  will share. It has R01's and R02's forms: FOR and `#`, AND and commas,
  ALL after any range or alone, LAST (the session keeps the buffer that
  was current before the last change, `session.previous`, set by
  `selectBuffer`), SELECT's and ORIGINAL's messages with the current line
  shown (`cmdError.current`, which "String was not found" now uses too),
  a line plus or minus lines (`"Lunch"-1`, `END-1`, `25 -5`), `+` and `-`
  alone, a number running into a word refused at the word, a string at
  a range's end searched for from the range's first line, and the
  current line left there when it isn't found. `existing` and `span`
  are what the commands to come take of a range. `buffer.ParseNumber`
  cuts a fraction past five places and takes any whole part.
- The command line: the null command before a `;` is Return, a `;` at
  the end is nothing (Z01); a command's word that runs into a digit or
  `_` is no command. `lineCommands` has a row for every command with
  Z01's least letters (SET is now SE), those not yet done with no `run`,
  refused as "Unrecognized command" as before. Qualifiers have Z02's
  least letters in `qualifierLeast` (`/S` and `/N` name none);
  `/BRIEF:0` is 10.
- Ctrl/C in a long TYPE: a Terminal that is an `Interrupter` says a
  Ctrl/C came while EDT was busy; TYPE stops after the line, writes CR
  LF and "Aborted by CTRL/C". `dclcmd`'s terminal answers from
  `CommandIO.Cancelled`. Logged in DEVIATIONS.md with the unconfirmed
  range rules (BEFORE at the first line for other commands, `+n` at a
  range's end, LAST with ALL or AND, the current line after an ALL that
  finds nothing, `/SA`); Phase 166's entry marks its least-letters and
  BEFORE items resolved.
- Tests: `ranges_test.go` replays R01, R02, X03's LAST (buffers changed
  by TYPE until FIND is done), Z01's and Z02's command-line cases, and
  an aborted TYPE; Phase 166's transcripts and `TestEDT166Oracle` are
  unchanged.
- The author's try of the Ctrl/C (176,900 lines, `TYPE WHOLE`): every
  line came out, and the Ctrl/C was taken only at the next `*` prompt,
  as "CTRL/C ignored". EDT's writes went into the driven terminal's
  output queue without waiting (`CommandIO.WriteTerminal`), so the
  whole TYPE was queued at once and done before the Ctrl/C; the screen
  was only draining the queue. Fixed in `dclshell`'s CommandIO:
  `awaitCommandOutput` makes each write wait, as an image's synchronous
  write does, while the queue is above its high-water mark or Ctrl/S
  stops it, the other processes running (a session's DCL waits in the
  scheduler, process 1's lends the CPU and polls the System), and ends
  the wait for a Ctrl/C the command takes, a Ctrl/Y, or a hang-up. The
  System's look while EDT waits offers the Ctrl/C, which EDT's next
  `Interrupted` takes. multitest's `TestEDTTypeAbortedSession` and
  `TestEDTTypeAbortedConsole` hold the output with Ctrl/S, type Ctrl/C,
  and check that TYPE stopped with "Aborted by CTRL/C" and the range's
  first line current; both fail without the fix. DEVIATIONS.md's entry
  corrected. Waiting for the author's second try.
- Subtask 3 done. Buffer specifiers are `=name` and `BUFFER name`
  (`bufferSpec`), the name by B01's rules (`bufferName`: a letter, then
  letters, digits, `_`; "Invalid buffer name" with the caret where the
  name should start). A buffer named is made only once its command has
  been read whole: `buffer.Set` gained `Lookup` (the buffer, or a new one
  not yet in the set) and `Keep`, so a refused `FIND =A-B` makes no A;
  `Select` takes the buffer, and `Remove` is CLEAR's (MAIN and PASTE
  emptied, another taken out, MAIN current again if it was current).
  New file `internal/edt/buffers.go`: FIND (a buffer alone goes to its
  first line, `=MAIN .` to its remembered line, FIND alone nothing, a
  string not found "String was not found" with no line shown, no
  qualifiers), CLEAR (a bare name, a missing one silent), and SHOW
  BUFFER (newest first, MAIN and PASTE last, columns padded to eights,
  MAIN's lines read so far and `*` while unread). A qualifier EDT knows
  given to a command that doesn't take it is "Invalid option for that
  command", no caret (F01's FIND `/STAY`).
- The search state's first part: the session notes where each string
  search found its string, and FIND keeps that place for the next
  command, whose forward search on that line begins after it (F01's
  FIND "Lunch" twice finds line 8); after any other command a search
  begins at the line's start, as before (`lookAfter`; subtask 5 has the
  rest). Matching folds ASCII case byte by byte, so a match's column is
  the text's own.
- SHOW BUFFER's `*` count needed the ranges to read MAIN's input only as
  far as the line they name: `buffer.Clamp` (was `clamp`) replaces
  `min(i, Len())`, and `existing` and the forward search read line by
  line, so `TYPE BUFFER MAIN 2` leaves `2*` as on VMS.
- Tests: `buffers_test.go` replays B01, B02 (PASTE filled by INSERT until
  COPY is done), and F01; `buffer`'s `TestSet` covers Lookup, Keep, and
  Remove. The unconfirmed rules (BUFFER unshortened, names of any length,
  "Invalid option" for every command, LAST after CLEAR, which commands
  keep a match) are in DEVIATIONS.md's Phase 167 entry; Phase 166's
  entry marks its "string found from the line's start" resolved for
  FIND.
- Subtask 4 done. `buffer.Numbering` never fails: where no step down to
  0.00001 fits, the new lines take 0.00001 steps, and `Insert` numbers
  the lines after them up as far as they must go (`numberUp`), N01's
  numbers exactly; `ErrNoRoom`, `CopyTo`, `MoveTo`, and `ErrOverlap` are
  gone (COPY into its own range is allowed, C01; MOVE into it a no-op,
  X02). `DeleteLines` removes a range's lines that aren't a span.
  `Insert` and `Split` return no error.
- New file `internal/edt/copy.go`: COPY and MOVE (`transfer`: the source,
  `[=b] [range]`, the current line with neither, the buffer with a
  buffer alone; TO and its target, a range's first line or a buffer's
  current line, "Error in range specification" with no TO; the target
  made the current line, its buffer current), `/DUPLICATE` and its "No
  times", DELETE and REPLACE (`removeRange`: the line after the range
  current and shown, the range's first when nothing went; DELETE at
  `[EOB]` says "1 line deleted"; REPLACE with nothing deleted leaves the
  text after `;` as the next command), and `/QUERY` (`query`: the line,
  `?`, Y, N, A, Q, the complaint).
- Two range rules the captures showed: a range running backwards (`2
  THRU 4` with no 2 or 3 and the 4 the line before 4.1) is no lines for
  every command but TYPE (M01, D01), and a `THRU n` end is found by
  reading on to the first line numbered above n (`buffer.After`), so
  SHOW BUFFER's count of lines read is VMS's (P01's `11*`, N01's
  `1370*`).
- Tests: `copy_test.go` replays N01 (but its Ctrl/C'd TYPE WHOLE, which
  reads the whole file), N02, C01, C02, M01, D01, P01, and X02; `buffer`'s tests cover the numbering up and
  `DeleteLines`. The unconfirmed rules are in DEVIATIONS.md's Phase 167
  entry.
- Subtask 5 done. New file `internal/edt/search.go`: the search state
  in the session (the search string, SUBSTITUTE's replacement, and
  `searchSettings`: the matching, BEGIN or END, BOUNDED, kept and shown
  but changing nothing in line mode), the five matchings byte by byte
  over the Multinational set (`lowerMCS` for case, `baseLetter` for the
  marks, Appendix A's letters), which every string search now uses (the
  ranges' `index`, `lastIndex`, `holds`); SET SEARCH, one word to a
  command, with H01's errors; SHOW SEARCH with VMS's "diacriticical".
- SUBSTITUTE: the delimiters and their errors, s1 left out the search
  string (which a string in the same command's range has just set, U01's
  `"e."`), s2 left out deleting, the first match in the current line
  with no range, every match in each line with one (the range's first
  line then current), the lines shown once each, `/BRIEF`, `/NOTYPE`,
  and the count. `/QUERY` asks of each match, the line shown again after
  each answer and the next match's line when it is another; A replaces
  the rest, each line shown once (U02). SUBSTITUTE NEXT and NEXT (S
  NEXT, S N, N): the next match from the current line, after the last
  NEXT's replacement there, the line shown and current; nothing found
  silent with `[EOB]` current; no range. `copy.go`'s `ask` is the one
  `/QUERY` answer reader.
- Tests: `search_test.go` replays H01, U01, U02, and U03 (8-bit letters
  shown as bytes until subtask 8 gives Appendix A's symbols); M01's `N`
  is back in `TestMove`. The unconfirmed rules are in DEVIATIONS.md.
- Subtask 6 done. New file `internal/edt/filecmds.go`: WRITE (the range
  or whole buffer, `/SEQUENCE`, EXIT's summary, EDT staying where it
  was), INCLUDE (above the range's line, numbered as INSERT's, the
  current line kept, a buffer named made current only once the file is
  read; its two messages, "File name:", and RMS's reasons), PRINT (pages
  of 60 lines, each after a form feed record and two empty ones, the
  lines as TYPE shows them), and RESEQUENCE (1 by 1 unless given, any
  numbers including fractions, zeros, and repeats; numbers that wouldn't
  fit between the lines around the range refused, with or without
  `/SEQUENCE`). Qualifier values may have fractions (`qualifier.texts`).
  `/SEQUENCE` for WRITE and EXIT is X01's: each line's whole part with no
  values, capped at 65535 (`Sequence.numbers`, Phase 166's "next whole
  number above" rule gone).
- `FileSystem.Include` and `IncludeError`; `dclcmd`'s `edtFiles.Include`
  takes a name or type from the input's, a `*` field alone as the
  input's, any other wildcard RMS$_FNM with the name as typed, and tells
  a missing file (FNF) from a missing directory (DNF). `rms/edtfile.go`:
  a print file's 2-byte VFC control (a batch log's) is carriage control,
  not a sequence number; a stream file's format (STREAM, STREAM_LF,
  STREAM_CR) is kept by EXIT with CR carriage control and MRS 255.
- Tests: `filecmds_test.go` replays W01, W02, W03, X01's numbers, and
  X04; multitest's `TestEDT167Files` runs WRITE, INCLUDE (its names and
  three errors), PRINT, a print-file log, and the three stream formats
  through DCL and RMS, and checks the files' attributes.
- Subtask 7 done. New file `internal/edt/fill.go`: FILL, TAB ADJUST, and
  SET and SHOW WRAP and TAB (the session's `wrap`, `screen`, `tabSize`;
  `screen` waits for subtask 8's SET SCREEN). FILL's width is SET WRAP's
  or the screen's less one; its text follows L01 (paragraphs, words at
  blanks only, a tab's columns, the trailing blanks, the indent). Its
  numbers were the puzzle the X06 table left: a simulation of candidate
  rules against all thirteen fills seen (L01's six and X06's seven) found
  one that fits every one, with no "unchanged line kept" rule:
  - each line made is numbered prev + the largest power of ten that leaves
    room for one more line at that step before the next line
    (`buffer.FillNumber`: prev + 2*step at most next);
  - the next line is the first old line not yet removed, an old line being
    removed once a word from a line after it is read, all of them at the
    paragraph's end (else the line after the paragraph);
  - a line goes out when the word after it doesn't fit, but at once when it
    is exactly the width wide, and a word wider than the width goes out on
    its own line as soon as it is read. The "lines kept" of the second fill
    and L01's third paragraph fall out of this.
  `buffer.Replace` puts a paragraph's lines in place of the old ones.
  TAB ADJUST moves each line's indent, in columns, by n times SET TAB,
  not below 0, written as tabs then blanks.
- Tests: `fill_test.go`'s `TestFillCases` replays all thirteen fills on the
  buffer (their texts checked against the captures' TYPE WHOLE before the
  table was written), `TestFillCommand` L01's commands and messages,
  `TestTabAdjust` A01 (SET NONUMBERS's TYPE waits for subtask 8). The
  unconfirmed rules are in DEVIATIONS.md.
- Subtask 8 done. New file `internal/edt/settings.go`: the `Settings`
  value (Decision 5) holds every setting, `summary`, `searching`, and
  subtask 7's `wrap`, `screen`, `tabSize` moved into it; `setWords` is the
  one table of SET's and SHOW's words, with the fewest letters Z02 showed
  (W WRAP, C CURSOR, V VERIFY, VE VERSION, P PROMPT, K KEY, NON
  NONUMBERS), flag words generated from `flagWords`. Every G01 SHOW text
  and G02 SET with its bounds and messages: CURSOR ("':' required",
  "Numeric value illegal"), LINES pulling CURSOR in, SCREEN 1 to 255 with
  ESC [H and ESC [?3l or ESC [?3h, ENTITY's strings (a doubled quote for
  itself), HELP checked through a new `HelpLocator` (`dclcmd`'s
  `edtFiles.Locate`), TERMINAL, TEXT, WORD, PARAGRAPH, MODE, CASE.
  `keys.go`: DEFINE KEY kept, SHOW KEY (G01's defaults and the manual's
  examples until Phase 170), DEFINE's errors. HELP says the library can't
  be opened until Phase 171. SHOW VERSION is Decision 13's, govax's version
  from `dclcmd.BuildVersion`.
- The display (`output.go`): Appendix A's 256 symbols (`mcsSymbols`, from
  the EDT Reference Manual's Table A-1, and `mcsGraphics` for SET TERMINAL
  EIGHTBIT's raw letters), SET CASE's quotes, SET NONUMBERS (no number, the
  insert prompt its CR alone), SET TEXT END for `[EOB]`, long lines broken
  at SET SCREEN's width (CR LF CR at the terminal's own width, CR LF at
  40), the terminal's width put back on leaving after SET SCREEN changed
  it (Z02's QUIT). PRINT writes symbols too.
- Tests: `settings_test.go` replays G01, G02, K01, Y01, and Z02's SET and
  SHOW words, Appendix A's table at its edges, and the NONUMBERS insert
  prompt; `search_test.go`'s 8-bit letters are now shown as their
  symbols; multitest's `TestEDT167Files` adds SET HELP of a missing and of
  an existing library. The unconfirmed rules are in DEVIATIONS.md.
- Subtask 9 done. `TestEDT166Oracle`'s replay became `runEDTOracle`
  (`edt166oracle_test.go`), shared with the new `TestEDT167Oracle`
  (`edt167oracle_test.go`), which replays every case of
  `edt167a`, `edt167b`, and `edt167c`. Its `theirs` are N01, V01, Z03,
  and X07 (the session's file names, the batch job's and timing's
  differences); a new `skip` table names steps not replayed, each with
  why: DUMP and SET TERMINAL/DEVICE_TYPE's DCL steps in every case, SHOW
  VERSION and SHOW HELP (Decision 13, and SYS$HELP's translation) in
  G01, G02, and Z02, and HELP in Z01 (Phase 171). *(Resolved in Phase 171
  for Z01's HELP, now compared; SHOW HELP stays out, the VAX's library
  being in its SYS$COMMON.)*
- What the replay found, fixed: SET CASE UPPER marks 8-bit capitals too
  (Y01; LOWER's 8-bit small letters, by the same rule, unconfirmed); a
  qualifier before a command's specifiers (`FILL/NOTYPE`, `INSERT/QUERY`,
  `WRITE/SEQ name`) is read first, as VMS does, for FILL, INSERT,
  INCLUDE, PRINT, REPLACE, and WRITE; CHANGE reads its qualifiers before
  saying it can't be done; FIND `=name` naming the current buffer counts
  as a change for LAST (X03); a version of `*` is part of a file name
  (X05's `INCLUDE S*.TXT;*`).
- Tests: `ranges_test.go`'s `TestRangeLastFind` (X03) and leading
  qualifiers in `TestCommandLine`; `settings_test.go`'s CASE lines with
  8-bit letters; multitest's `TestEDT167Files` adds `INCLUDE S*.TXT;*`
  and SET HELP of a library found. The unconfirmed rules are in
  DEVIATIONS.md.
- Subtask 10 done. USERS-GUIDE.md's EDT section now covers line mode:
  the range forms, every command with its least letters, `/QUERY`, SET
  SEARCH, the settings, and a new example run on govax (a terminal
  script at a scratch directory). `doc.go` names each file's commands;
  `testdata/edt167`'s README its oracle; PLAN.md's index and EDT
  section, and CLAUDE.md, Phase 167's end.
- Writing the oracle's account found edt166's Phase 167 cases matching
  now but three: V01 is SHOW VERSION (Decision 13), Q05 the journal, and
  B03 a bug, fixed: SHOW FILES's output file under `/NOOUTPUT` or
  `/READ_ONLY` is `**Readonly**` (`TestShowFilesOutput`). `edt166Theirs`
  lists no Phase 167 case now.
- The phase is done.
- The author's hands-on test (2026-12-11): Ctrl/C in a long `TYPE
  WHOLE`, Ctrl/S and Ctrl/Q during one, and USERS-GUIDE.md's EDT
  example typed as written all behaved as described.
