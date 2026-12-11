# Phase 167 — EDT: line mode

**Status:** planned 2026-12-11; begun 2026-12-11 (subtask 1: the survey
written, the probe `testdata/edt167` ready for the author's run).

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

## Subtasks (as now seen)

1. **The survey and its probe** (`testdata/edt167`): each command's
   output and messages, abbreviations and their minimums, every range
   form, `/QUERY`'s prompts and answers, the numbers given to copied
   and inserted lines, RESEQUENCE's report, FILL's breaks, the
   diacritical rules of each SET SEARCH form, SHOW's texts, and the
   errors (a bad range, a line not found, a null string, "No
   substitutions"). Rewrite subtasks 2 to 10. *(From Phase 166's runs,
   A.5 and A.6: also the numbers INSERT gives once 0.01 has no room; a
   `VFC` file EDT didn't write (a batch log) and a stream file read;
   SHOW BUFFER's `*` while MAIN is unread, which Phase 166 found VMS
   shows; V01's SHOW texts, which were read one command late.)*
2. **The range specifier**, complete, parsed and resolved against the
   buffer model, with the current line's movement after each command.
3. **Buffers**: the buffer specifier in every command, FIND (lines and
   strings, `FIND =MAIN .` and its position memory), CLEAR, SHOW
   BUFFER (with MAIN's `*` count while unread, if govax reads lazily;
   the survey decides).
4. **Copying and deleting**: COPY, MOVE, DELETE, REPLACE (both forms),
   `/QUERY`, `/DUPLICATE`, and their reports.
5. **Search and substitution**: the search state shared with the other
   modes, SET and SHOW SEARCH, SUBSTITUTE with `/BRIEF`, `/NOTYPE`, and
   `/QUERY`, SUBSTITUTE NEXT and NEXT with omitted strings.
6. **Files and numbering**: RESEQUENCE, `/SEQUENCE` on EXIT and WRITE,
   INCLUDE, WRITE, PRINT (its form feeds and numbered lines).
7. **Formatting**: FILL with SET WRAP and the screen width, TAB ADJUST
   with SET TAB.
8. **SET and SHOW**: the rest of the list above, each stored where the
   later phases will read it.
9. **The oracle**: `edt167`'s logs replayed; the engine's own tests.
10. **Documents**: USERS-GUIDE.md's line-mode section, doc.go.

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

## Where things stand

Subtask 1 is under way: the survey is written and the probe is ready
for the author's run on the simh VAX. Its findings, and subtasks 2 to
10 rewritten from them, come next.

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
