# Phase 128 — PL/I stream I/O

**Status:** done 2026-12-01. Subtask 1, the survey (Part A), written
2026-12-01, its recommendations accepted under the author's standing
instruction ("The review"); subtasks 2 to 12 done 2026-12-01. "Where
things stand", after the progress log, is the follow-up list. Needs Phases 124 and
127. Part of the PL/I
program laid out in `PHASE-119 - PLI support.md` (Decision 12).

## Goal

PL/I's stream input and output as the 1983 manual's chapters 16 and 17
describe them:

- **files**: FILE constants and variables, the file description
  attributes (STREAM, INPUT, OUTPUT, PRINT, ...), OPEN with TITLE,
  LINESIZE, PAGESIZE, and the implied attributes (Tables 16-1 and 16-2),
  CLOSE, implicit opening, SYSIN and SYSPRINT and their logical names
  (Table 16-3);
- **PUT** LIST, EDIT, SKIP, LINE, PAGE, and STRING; **GET** LIST, EDIT,
  SKIP, and STRING;
- **every format item** of Table 17-1: A, B and B1 to B4, COLUMN, E, F,
  LINE, P, PAGE, R, SKIP, TAB, X, with widths that are expressions, and
  repetition of format lists; **FORMAT** statements;
- **print files**: lines and pages, LINENO, PAGENO, ENDPAGE and its
  default action, TAB stops;
- **conditions**: ENDFILE, UNDEFINEDFILE, and ERROR for conversions
  (`PLI$_CNVERR`), through Phase 127's machinery;
- the stream file's record structure and positioning (17.2), on the
  terminal, sequential files on volumes, and host files.

## Non-goals

- Record I/O and ENVIRONMENT (Phase 129): a stream file's ENVIRONMENT
  options are recorded, and applied there, but for IGNORE_LINE_MARKS and
  DEFAULT_FILE_NAME, which GET and TITLE need (A.18, question 9).
- PUT DATA and GET DATA: full PL/I, not VAX-11 PL/I.

## What exists

- Phase 120's minimal SYSPRINT LIST output; Phase 124's conversion
  routines; RMS's sequential files and the terminal; FTNRTL's units,
  records, and formats as a model.

## What must be created

- GOVAX$PLIRTL's file control block and file modules (`plirtl_file.mar`:
  open, close, implicit open, the TITLE and default name rules),
  `plirtl_stream.mar` reworked (PUT LIST), `plirtl_getlist.mar`,
  `plirtl_edit.mar` (format items), `plirtl_print.mar` (pages, lines,
  ENDPAGE) (A.17);
- the compiler's file declarations, I/O statement lowering (begin, item,
  end calls), and format lists as tables in `$PDATA`.

## What must be carried forward

- The FCB's layout, which Phase 129 extends for record files and
  ENVIRONMENT and which DISPLAY reports.
- LIST's layout settled here for every type, unconfirmed where the manual
  doesn't show it.

## Design notes

- **The FCB** holds the file's attributes, its RMS FAB and RAB, its
  record buffer and position, its line and page counts, and its ON-unit
  identity for ONFILE.
- **Format items with expressions**: the compiled table holds an item's
  kind and either constant numbers or a flag that the item call supplies
  them; the generated code evaluates the expressions in the statement.
- **GET LIST**: items separated by blanks or commas, character constants
  in quotes, `B` bit constants; the survey settles the rest.

## Open questions

- PUT LIST's tab positions on a print file and on a non-print file.
  *(Answered by the survey, A.7: a print file's tab stops are Phase
  120's; a non-print file's items are separated by one blank, strings
  in apostrophes.)*
- How E format rounds and lays out its exponent (the manual's examples
  are the rule; the IBM manual where they don't settle it). *(Answered by
  the survey, A.9 and A.16: PUTE's E(13) and IBM's E(w,d,d+1), rounded
  half away from zero, the exponent as PUT LIST's.)*

## Subtasks

Revised by the survey (A.18, question 14).

1. **Survey** (done 2026-12-01): chapters 16 and 17, Tables 16-1 to
   16-3 and 17-1, chapter 15's file conditions, LINENO and PAGENO; the
   UG's 6.2.24, 9.4, 9.5, Table 18-2, and Appendix B; IBM's chapters 12
   and 13 where they fill gaps; written as Part A.
2. **Files** (done 2026-12-01): file blocks and descriptions, FILE VARIABLE values; OPEN
   and CLOSE; the FCB; the attribute merge, TITLE, DEFAULT_FILE_NAME,
   SYSIN and SYSPRINT and their logical names; implicit opening;
   UNDEFINEDFILE; RMS's VFC records through RAB$L_RHB; print files in PRN
   on volumes; SYSPRINT moved onto an FCB, Phase 120's entries as shims;
   the exit handler over every open file.
3. **PUT LIST** (done 2026-12-01) of every type to any stream file, print and non-print;
   SKIP of any count (SKIP(0) included), LINE, PAGE (without ENDPAGE);
   repetitive items; NOTOUT, NOTSTREAM, NOTPRINT.
4. **GET LIST** (done 2026-12-01) of every type and **GET SKIP**: fields, quotes, bit
   strings, null fields and records, repetitive targets, ENDFILE (kept
   until CLOSE), IGNORE_LINE_MARKS; the terminal: the flush at each PUT's
   end, GET's OPTIONS, PUT's CANCEL_CONTROL_O, NO_ECHO in RMS;
   `TestPLIPrograms` typing `name.in`.
5. **Format items for output** (done 2026-12-01): the format table and its walker, PUT
   EDIT; A, B, B1 to B4, F, E, P, X, COLUMN, SKIP; expression arguments;
   INVFMTPARM.
6. **Format items for input** (done 2026-12-01): GET EDIT with A, B, Bn, F, E, P, X,
   COLUMN, SKIP; line ends ending fields.
7. **Format specifications** (done 2026-12-01): the bare iteration factor in the parser;
   groups, factors, cycling; FORMAT statements and R.
8. **Print files** (done 2026-12-01): pages and lines, the LINE and PAGE format items, TAB,
   ENDPAGE and its default (the main handler's page), PAGESIZE and
   LINESIZE, LINENO, PAGENO, the PAGENO pseudovariable.
9. **PUT STRING and GET STRING** (done 2026-12-01).
10. **Conversion errors and the rest of A.14** (done 2026-12-01): CNVERR with its file,
    the I/O errors' messages, RECURSIO and the state in the frame, an
    ON-unit writing to the file its condition came from.
11. **End to end** (done 2026-12-01): reports with headings and page breaks, programs
    reading terminal input (`name.in`) and files they wrote, the manual's
    examples (PUTE, GETS, GSTR, PUTL).
12. **Close-out** (done 2026-12-01): PLI-INTERNALS.md's section on stream I/O; PLI-MANUAL.md's
    chapter; HELP PLI's topic.

## Progress log

- **2026-11-29:** Planned with Phase 119.
- **2026-12-01:** Subtask 1, the survey, written as Part A: the 1983
  manual's chapters 16 and 17, chapter 15's ENDFILE, ENDPAGE, and
  UNDEFINEDFILE, and the LINENO and PAGENO entries; the UG's 6.2.24,
  9.4, 9.5, Table 18-2, and Appendix B's run-time messages; IBM's
  chapters 12 and 13 for what neither settles. Chapter 17's examples were
  read from the PDF's pages (the OCR mangles them). There is no probe:
  no VAX-11 PL/I to run, and PLIRTL's entry points are off limits, so
  what the manuals leave open is marked unconfirmed. Found: the parser
  lacks 17.3.2's bare iteration factor (`2 F(5,2)`) (A.11); a file value
  must name an unopened file, so it is the file block's address, not the
  FCB's (A.2); a PUT in an ENDPAGE ON-unit writes the file whose PUT
  signaled it, so a statement's state lives in the caller's frame
  (A.4); govax's RMS writes a sequential VFC record without RAB$L_RHB,
  which print files need (A.5); the manual's ENDPAGE text contradicts
  itself, read with IBM (A.6); PUTE's output fixes F, E, A, and P layouts
  and is consistent with Phase 120's first SKIP; GETS's `4.9999999E-06`
  shows both FLOAT conversions round, as Phase 123 chose (A.16); GSTR's
  typeset spacing fits no rule (A.7). Both open questions are answered.
- **2026-12-01:** The review: accepted under the author's standing
  instruction ("The review").
- **2026-12-01:** Subtask 2, files. sema (`files.go`, `stream.go`): the
  FILE value type (`FileValue`, a longword, noncomputational: assigned,
  passed, and compared with `=` and `^=` only, FILEUSE); a file
  constant used as a value (`FileConst`); FILE VARIABLE; the description
  attributes as bits shared with GOVAX$PLIRTL (`FileStream` ...), and a
  declaration's `Description` (with ENVIRONMENT's DEFAULT_FILE_NAME and
  IGNORE_LINE_MARKS, constants in a declaration); OPEN (`Open`: TITLE
  and DEFAULT_FILE_NAME as CHARACTER, LINESIZE and PAGESIZE as integers,
  the statement's own conflicting attributes OPENCONFLICT) and CLOSE;
  any file reference, constant, variable, or expression of type FILE
  (FILEEXPR); PUT is now `Stream` (shared with GET), with FILE of any
  file, SKIP of any count (BADSKIP for a constant out of 0 to 32767),
  LINE, PAGE (NOTPRINTFILE where the declaration rules out PRINT), and
  OPTIONS(CANCEL_CONTROL_O); STRING, EDIT, GET, and repetitive items
  wait for their subtasks. The IR (`lowerstream.go`): a statement's state
  in the frame (`StateSize`, 96 bytes) and `PLIG$IO_BEGIN` with its
  control bits, file, and positioning values, a `PLIG$IO_PUT` per item,
  `PLIG$IO_END`; `PLIG$OPEN` and `PLIG$CLOSE`; Phase 127's file cell is
  now the file block (`fileCell`: the FCB's cell, then the attributes,
  the ENVIRONMENT bits, the name, and DEFAULT_FILE_NAME), in a NOSHR
  section (Table 18-2's footnote 2); Phase 120's PUT control datum is
  gone. GOVAX$PLIRTL: `plirtl_file.mar` (the FCB on a list kept for the
  image's life; OPEN with 16.1.2.2's merge, implications, defaults, and
  checks; SYSIN and SYSPRINT by their logical names or SYS$INPUT and
  SYS$OUTPUT; `.DAT` and DEFAULT_FILE_NAME; input by `$OPEN`, output by
  `$CREATE`, a print file PRN, made again with FTN carriage control on a
  terminal or process-permanent file; line sizes 132, 510, or the
  terminal's; implicit opening, UNDEFINEDFILE (the name, the
  specification tried, the cause) and ERROR when an ON-unit didn't open
  the file; CLOSE; the exit handler closing every open file; a line's
  record with its advance as PRN, FTN, or plain records;
  `PLIG$$FILE_ERROR`'s `%PLI-F-ERROR`, IOERROR, FILENAME, cause, RMS
  status; `PLIG$$SIGNAL_FILE`); `plirtl_stream.mar` over FCBs
  (`PLIG$IO_BEGIN`'s checks NOTSTREAM, NOTOUT, NOTINPUT, RECURSIO,
  NOTPRINT, INVSKIP; LIST's tab stops in a print file and one blank in
  another); `plirtl_print.mar` (LINE, to be finished by subtask 8);
  PLIG$ONCODE gives UNDEFINEDFILE's and a file ERROR's cause (RMS$_FNF in
  an ON-unit). Phase 120's three entries are SYSPRINT shims; five new
  entries, GSMATCH 1,19. RMS: a sequential `$PUT` to a VFC file takes its
  fixed control from RAB$L_RHB and `$GET` gives it back there, when the
  RAB names one (with RHB 0 a record is as before, for DCL's own files and
  the process-permanent files' tests); TYPE shows a PRN file's control as
  the terminal does (`writePrintRecords`; ods2's rendering was right only
  for DCL's `01 8D`, and its test's expectation is corrected). The corpus
  runner types `name.in` and TYPEs the files `name.type` lists; `files`
  (a print file's PRN records, SKIP(2), PAGE's form feed, a non-print
  file, FILE VARIABLEs compared) and `undeff` (an ON-unit taking an
  OPEN's failure with ONFILE and ONCODE = RMS$_FNF; an unhandled
  conflict's report). Goldens: sema's and the IR's `files.pli`; every PUT
  program's MACRO now has SYSPRINT's block. Found: a PUT line still
  appears after an error's messages (the terminal flush is subtask 4's).
- **2026-12-01:** Subtask 3, PUT LIST. Repetitive items (sema's
  `DataDo`, a controlled DO whose body is a `StreamItems` of its items,
  each perhaps repetitive itself; the IR lowers the DO with the
  statement's state at hand, `ioState`). In a file that isn't a print
  file a CHARACTER item is written in apostrophes with each apostrophe
  doubled (`QUOTED_ITEM`); a picture's item is a numeric string
  (DSC$K_DTYPE_NU, `stringItem`, `streamItemAt`) and keeps its characters
  as they are in any file, as PUTL's nonprint line shows `22.33`. SKIP(0),
  LINE, and PAGE came with subtask 2. The corpus's `putlist` (every type
  to both kinds of file; `(A(I), -A(I) DO I = 1 TO 3)` and a nested one;
  an array after a repetitive item; SKIP(0) and LINE(6) in a print file)
  was right at its first run; sema's and the IR's `files.pli` have a
  nested repetitive item.
- **2026-12-01:** Subtask 4, GET LIST. A design choice the survey left
  open: GOVAX$PLIRTL only finds a field and gives the compiled code its
  characters (`PLIG$IO_GET(state, field, kind)`, the field's address and
  count in a slot of the statement's, R0 1, or 0 for a null field or after
  ENDFILE); the compiled code assigns them to the target as a CHARACTER
  value of run-time length, with the conversion its type needs
  (`getTargets`: `storeHeld` of a held text, so every target type,
  arrays and structures included, converts as an assignment does). The
  one thing the library must know is whether the target is arithmetic: a
  bit string field (`'1010'B`, `'17'B3`, `'F'B4`) is then its value in
  decimal, else its bits as 0s and 1s. sema: GET is `Stream` too
  (`inputTarget`: a variable, element, array, or structure of a
  computational type, NOTINPUT; a pseudovariable NOTIMPL), with SKIP and
  OPTIONS(PROMPT, NO_ECHO, NO_FILTER, PURGE_TYPE_AHEAD). GOVAX$PLIRTL's
  `plirtl_getlist.mar` (fields, apostrophes, doubled ones, strings across
  lines, null fields, a null line a null string, IGNORE_LINE_MARKS, the
  position after a field; GET SKIP) and `PLIG$$READ_RECORD` (the prompt
  and terminal options in the RAB; ENDFILE, signaled again at every read
  after it until CLOSE; the statement ended by it, so an ON-unit's normal
  return goes on after the GET; quiet at a field IGNORE_LINE_MARKS runs
  to the file's end). The terminal flush (A.13): at a PUT's end a
  terminal's line is written so far, '$' for its first part and NUL for
  later ones (`PLIG$$FLUSH_LINE`, `FCB_SHOWN`), and a line read at the
  terminal marks such a line ended, its rest on a new line
  (`MARK_REPLIED`). That changed 18 programs' expected output: a PUT's line
  now precedes an error's messages instead of following them (each
  changed only by that line's place, checked mechanically before the
  files were updated). New programs: `getlist` (the manual's GETS data,
  `4.9999999E-06` and `$15000.50` as GETS prints them; bit strings of
  three bases; null fields; SKIP(2); ENDFILE's ON-unit), `getmarks`
  (IGNORE_LINE_MARKS, and a string across lines without it), `asking`
  (`asking.in`: a prompt left open, OPTIONS(PROMPT), a null line as zero,
  ENDFILE for SYSIN). Not done: NO_ECHO, NO_FILTER, PURGE_TYPE_AHEAD, and
  CANCEL_CONTROL_O are set in the RAB but govax's terminal ignores them
  (the echo is the front end's, which has no way to turn it off yet).
- **2026-12-01:** Subtasks 5, 6, and 7, EDIT, in one commit since they
  share every piece. The parser takes 17.3.2's bare iteration factor
  (`2 F(5,2)`, `2(F(7,2),E(8))`). sema (`format.go`): `FormatItem`s
  (kind, arguments as FIXED BINARY(31), a B item's bits per digit, P's
  picture, the factor, a group's items); FORMATARGS; each use checked for
  its statement (FORMATINPUT for LINE, PAGE, and TAB in a GET,
  FORMATWIDTH for A, B, and X without a width in a GET, FORMATSTRING);
  R(label) expanded into its FORMAT statement's items, the statement's
  items analyzed once (where it stands or at the first R) and each use
  rechecked (NOTFORMAT, FORMATBLOCK: the same block, IBM's rule;
  FORMATCYCLE); FORMAT statements no longer NOTIMPL. The IR compiles a
  list into a `FormatDatum` (16-byte entries: kind, flags, B's base, two
  arguments, P's picture block's address or a group's distance to its
  end; a factor makes a group), each computed argument evaluated once,
  in order, before the statement's first item, into a vector in the
  frame (A.11's choice). GOVAX$PLIRTL's `plirtl_edit.mar`: NEXT_ITEM walks
  the table, running control items, repeating groups (a factor of 0 or
  less passes one over), and starting again at the end (a list with no
  data item is ERROR, INVFORMAT); output A, B, B1 to B4, F (rounded half
  away from zero, `TO_PACKED` and `FIXED_TEXT`), E (`PLIG$$EDIT_NUMBER`'s
  FLOAT layout with d+1 digits, a FIXED value made D_floating first), P
  (truncated to the picture's precision, `PLIG$PIC_EDIT`), X, COLUMN,
  SKIP, LINE, PAGE, TAB, strings cut on the right and numbers on the
  left (17.3.1); input A, B (FIELD_BITS, shared with GET LIST), F and E
  (blanks dropped, all blanks 0, a point placed d digits from the
  mantissa's end when there is none), P (the value extracted by the
  picture for an arithmetic target), X, COLUMN, SKIP, a short line's
  field padded with blanks and the next field on the next line. Bugs met
  on the way, all in the new MACRO: MOVC and ASHP change R0 to R5 and R0
  to R3, which three routines had kept values in. rtlbuild now reports
  every LINK message, not the first (an undefined symbol's name was the
  second). New programs: `putedit` (the manual's PUTE line for line, bits
  in each base, rounding, E's digits, a field cut on the left, a
  computed factor, the list used again, a factor of 0, TAB, COLUMN, SKIP,
  R) and `getedit` (every input item, `getedit.dat`), both right at
  their first run; sema's and the IR's `files.pli` have format lists and
  their messages.
- **2026-12-01:** Subtask 8, print files. ENDPAGE (A.6): a move past a
  print file's last line (SKIP, LINE, a full line, an EDIT item), the
  first since the page began, goes to the line after it and signals
  ENDPAGE; the rest of the move is dropped (IBM), so a statement goes on
  where the ON-unit left the file; the line number counts on, and no
  ENDPAGE comes again, until a new page (`PLIG$$NEW_LINE`'s MOVE). A page
  is now a pending form feed beside the advance (F_FF), so a SKIP after a
  PAGE keeps it (it was lost in an ADVANCE of -1 before). The main
  procedure's default for an ENDPAGE the library signaled is a new page
  (`PLIG$$DEFAULT_PAGE`, from `PLIG$MAIN_HANDLER`), a SIGNAL statement's
  none (15). LINENO(f), PAGENO(f), and `PAGENO(f) = n` (sema's
  `printBuiltin`, `FnLineno`, `FnPageno`, the pseudovariable a target;
  GOVAX$PLIRTL's `PLIG$LINENO`, `PLIG$PAGENO`, `PLIG$SET_PAGENO`, three
  entries, GSMATCH 1,23). TAB, LINE, PAGE, PAGESIZE, and LINESIZE came
  with subtasks 2 and 5. New program `pages` (an ON-unit's footing on the
  line after the page's last and the next page's heading, the
  interrupted statement going on there; ENDPAGE's default page; LINENO,
  PAGENO, PAGENO set), right at its first run.
- **2026-12-01:** Subtask 9, PUT STRING and GET STRING. sema: STRING(x),
  for a PUT a CHARACTER variable (fixed or VARYING; CHARACTER(*) and a
  pseudovariable NOTIMPL), for a GET a character expression; FILE, SKIP,
  LINE, PAGE, and OPTIONS with it STRINGOPTION; only X among the control
  format items (FORMATSTRING, subtask 5). The IR passes the string's
  descriptor in the file's place (class VS for a VARYING target).
  GOVAX$PLIRTL gives the string an FCB of its own for the statement
  (`STRING_BEGIN`, LIB$GET_VM, 80 bytes, its buffer the string itself,
  its line size the string's length), so every LIST and EDIT routine
  works on it unchanged; NEW_LINE and READ_RECORD on it are ERROR,
  PLI$_ENDSTRING (`STRING_ERROR`): past a string's end, or a quoted string
  the string ends inside, while a field ended by the string's end is
  good (GSTR, A.12). `STRING_END` sets a VARYING target's length or pads
  a fixed one with blanks, and gives the FCB (and a GET's field buffer)
  back; a GOTO out of an ON-unit during the statement leaves them
  allocated (govax's, unconfirmed). New program `strio` (GSTR; LIST to a
  VARYING string with an apostrophe doubled; EDIT to a fixed one, padded;
  GET STRING EDIT with its last field padded; both ENDSTRINGs), right at
  its first run.
- **2026-12-01:** Subtask 10, conversion errors and positioning. A GET's
  conversion error (the compiled code's conversion of the field the
  library gave, `PLIG$ERROR` code 8) is reported in 16.5.3's form, the
  cause then CONVFILE with the file's name and FILENAME with its
  specification (`PLIG$$FIELD_FILE`: the FCB of the field `PLIG$IO_GET`
  gave last, forgotten at every statement's begin and end; a GET
  STRING's has no file). A.14's "an ERROR ON-unit's normal return goes on
  with the next item" is not done: like every other ERROR the library
  raises (Phase 127's rule), a normal return ends the image; an ON-unit
  that leaves by GOTO goes on. RECURSIO (A.4) was too strict: a GOTO out
  of an ON-unit in the middle of a statement left its file busy, and
  every later statement on it was RECURSIO; now the FCB keeps the busy
  statement's state (`FCB_BUSYSTATE`), and a statement whose state is in
  the new one's caller's frame, or in a frame gone, is one a GOTO left
  (RECURSIO only for one in an outer frame still active: a function an
  item calls writing to the file). New program `cnvget` (a conversion
  error an ON-unit takes, ONCODE PLI$_CNVERR, leaving the GET by GOTO;
  the file's next GET; one with no ON-unit, its report). Positioning was
  each subtask's (SKIP, COLUMN, X, LINE, the field after a separator, a
  line's end ending a field). Also met: the scratch volume a test run
  killed by a timeout left inconsistent (an ad-hoc run's, not the
  corpus's).
- **2026-12-01:** Subtask 11, end to end. `putl`: the 1983 manual's PUTL,
  its input from a file, written to a print file and to a stream file
  that isn't one, matching the manual's two lines (and Phase 120's
  measurement of the first). `payroll`: employees read by GET EDIT from
  fixed columns; a report of 40 columns and 8 lines a page with headings
  (PUT PAGE, COLUMN, PAGENO), an ENDPAGE ON-unit's footing and next
  headings, the interrupted row going on after them, and a total; a
  summary written by PUT LIST, closed, opened for input, and read back by
  GET LIST; ENDFILE ending the loop. Both worked by hand and right at
  their first run. With `getlist` (GETS), `strio` (GSTR), `putedit`
  (PUTE), and `asking` (terminal input, `asking.in`), every example of
  chapter 17 whose output the manual shows is in the corpus.
- **2026-12-01:** Subtask 12, close-out. PLI-MANUAL.md's chapter 10 (files,
  OPEN and CLOSE, GET and PUT, LIST, EDIT and every format item, FORMAT
  and R, print files and ENDPAGE, STRING, the terminal, the conditions),
  its NOTIMPL example now READ's, its listings regenerated, and the
  GOVAX$PLIRTL routine table; PLI-INTERNALS.md's section 12 (the file
  block and FCB, opening and records, the statement calls and state, LIST
  out and in, format tables and the walker, pages and ENDPAGE, STRING,
  the terminal, the tests), section 4's SQUARES excerpts regenerated from
  the current compiler, and the stale PUT_BEGIN mentions corrected; HELP
  PLI Stream_IO, and HELP PLI GOVAX$PLIRTL's routine list; PLAN.md's
  summary; the corpus README's thirteen rows and its `name.in` and
  `name.type`; earlier phase docs' items marked resolved. Found while
  writing: a FILE VARIABLE naming a condition's file (`ON ENDFILE(F)`) was
  lowered as if F were a file constant, a block named F; sema now reports
  it NOTIMPL (`notimpl.pli`).

## Where things stand

The phase is done. Left for later, each where it belongs:

- **Phase 129**: record I/O (READ, WRITE, REWRITE, DELETE), ENVIRONMENT's
  other options and their names' checks (Table 16-4), the KEY condition,
  the FCB extended for record files; a FILE VARIABLE in a condition (ON,
  REVERT, SIGNAL), its file block read when the statement runs.
  *(Resolved in Phase 129.)*
- **The terminal**: GET's NO_ECHO, NO_FILTER, and PURGE_TYPE_AHEAD and
  PUT's CANCEL_CONTROL_O set RMS's RAB bits, which govax's terminal
  ignores (its echo is the front end's).
- **A conversion error's ON-unit**: a normal return from an ERROR ON-unit
  for a GET's conversion ends the image, as every ERROR GOVAX$PLIRTL
  raises does (Phase 127's rule); A.14's going on with the next item is
  not done. *(Resolved in Phase 135, subtask 12, by IBM's CONVERSION
  condition: an ON-unit that fixes the field with ONSOURCE or ONCHAR has
  the GET go on; an ERROR ON-unit's normal return still ends the image.)*
- **STRING's FCB**: a GOTO out of an ON-unit during a PUT STRING or GET
  STRING leaves the statement's FCB (and a GET's field buffer)
  allocated. *(Resolved in Phase 135, subtask 15: the next STRING
  statement gives it back.)*
- **Phase 137's VMS round**, govax's choices unconfirmed: LIST's layout
  where the manual shows none (Phase 120's A.5 and A.7); ENDPAGE's moves
  (the rest of a move dropped, IBM's rule, A.6); the terminal flush's
  carriage control ('$' then NUL, A.13); E format's digits and rounding
  (A.9); a computed format argument evaluated once before the first
  item (A.11); R's FORMAT statement in the same block; RECURSIO's test by
  frames; ENDFILE kept until CLOSE.

# Part A — the survey (2026-12-01)

What PL/I's stream I/O must do, from the 1983 manual (*Programming in
VAX-11 PL/I*: chapter 16, chapter 17, chapter 15's ENDFILE, ENDPAGE, and
UNDEFINEDFILE, and the LINENO and PAGENO entries, cited by section) and
the 1980 *VAX-11 PL/I User's Guide* (UG: 6.2.24, 9.4, 9.5, Table 18-2,
Appendix B's run-time messages), with IBM's *Enterprise PL/I Language
Reference* (chapters 12 and 13) where neither settles a rule, each such
use marked **IBM**. The OCR of chapter 17's examples is poor, so the five
examples whose output matters (GETS, GSTR, PUTE, PUTL, and 17.3.2's
format lists) were read from the PDF's pages rendered at 150 and 300 dpi
(book pages 284, 289, 291, 297, 298). There is no VAX-11 PL/I to run, and
PLIRTL's entry points are off limits (Phase 127's review), so there is no
probe: what the manuals leave open is govax's choice, marked
*unconfirmed*, for the VMS round (Phase 137) to list.

## A.1 Where earlier phases left stream I/O

- **The parser** (Phase 121, `parse/io.go`) reads GET, PUT, OPEN, CLOSE,
  and the record statements as one shape, a keyword and its `Option`s;
  LIST and EDIT data lists with repetitive items (`ast.DataDo`); format
  lists (`ast.FormatItem`: the name, arguments, a P item's picture, a
  group, an iteration factor in parentheses); FORMAT statements. Missing:
  **an iteration factor written as a bare integer**, `2 F(5,2)` and
  `2(F(5,2),E(8))`, which is 17.3.2's own form (A.11): the parser takes
  only `(2) F(5,2)`, and fails on `2` ("a format item").
- **sema** checks each statement's options against a table
  (`sema/statements.go`: BADOPTION, NOARG, ONEARG, DUPOPTION, NOFILE,
  FORMATLABEL, BADSKIP); file attributes are parsed and their conflicts
  checked (Phase 121's attribute sets: `Direction`, `Transmission`,
  `Access`, PRINT, KEYED, ENVIRONMENT, read but unchecked); a FILE
  constant or variable may be declared, and SYSIN and SYSPRINT are file
  constants of the file block on first use (`fileRef`). PUT takes SKIP,
  SKIP(n) for a constant n ≥ 1, LIST, and FILE(SYSPRINT); every other
  PUT option, SKIP(0), a computed SKIP count, a repetitive item, and PUT
  to another file are NOTIMPL. GET, OPEN, CLOSE, and FORMAT are NOTIMPL
  ("the GET statement"); LINENO and PAGENO are known built-in names, not
  compiled.
- **The IR** (`ir/lowerstmt.go`) lowers PUT to Phase 120's three calls:
  `PLIG$PUT_BEGIN(block)` (the block, in `$PDATA`, holds the SKIP
  count), `PLIG$PUT_ITEM(descriptor)` per item (arrays and structures a
  scalar at a time), `PLIG$PUT_END()`. Phase 127 made each named file's
  **cell** (`ir/lowercondition.go`'s `fileCell`): a longword in an
  overlaid program section named for the file, to hold the FCB's address,
  whose address is the file's identity for ON-units and ONFILE.
- **GOVAX$PLIRTL** (`plirtl_stream.mar`) has SYSPRINT only, as static
  state: SYS$OUTPUT opened by `$CREATE` (indirect access to the process-
  permanent file) with FORTRAN carriage control (RAT=FTN), a line buffer,
  tab stops at 1, 9, 17, ..., the line size from `$GETDVI` (the
  terminal's width, else 132), an exit handler that writes the open line;
  every arithmetic type, CHARACTER, BIT, and pictures written by
  `PLIG$$EDIT_NUMBER` (A.3.1's layouts, shared with `PLIG$CVT_TEXT`).
  `plirtl_convert.mar` has `PLIG$CVT_FROM_TEXT` (character to arithmetic,
  Phase 124), the routine GET will read numbers through;
  `plirtl_picture.mar` edits and extracts pictures; `plirtl_condition.mar`
  has `PLIG$SIGNAL_FILE`'s convention (the value, 4, the file's name by
  descriptor, the file's cell, flags, the key) for the file conditions,
  and the main handler's ENDPAGE default, which only continues until this
  phase gives it a page to put (Phase 127's A.10).
- **Phase 120's choices** (its A.5), unconfirmed: an item after another
  starts at a tab stop at least one blank past it; the file starts with no
  current line, so the first output, a SKIP or an item, begins line 1; a
  begun empty line isn't written at exit; `PLIG$PUT_END`'s terminal flush
  waits for this phase.
- **RMS** (`internal/rms`): sequential files on volumes and host files;
  the terminal, with prompts (RAB$V_PMT); process-permanent files with
  indirect access, a print-file PPF's fixed control made from an FTN or
  CR accessor's record (`ppfaccess.go`'s `indirectRecord`). **A gap**: a
  sequential `$PUT` to a VFC file that isn't indirect writes the caller's
  record as it is, so the record's first bytes become its fixed control,
  and no `$GET` of one fills RAB$L_RHB; only relative files use RHB
  (`relative.go`). A print file on a volume needs both (A.5). The
  terminal path renders FTN carriage control only for an indirect
  accessor (`ftncc.go`'s `terminalText`). RAB$V_RNE (no echo), RAB$V_PTA
  (purge type-ahead), and RAB$V_CCO (cancel Ctrl/O) are not looked at.
- **The corpus runner** (`TestPLIPrograms`) copies `name.in` to the volume
  but doesn't type it, as `TestFortranPrograms` does; GET from the
  terminal needs it.

## A.2 Files: declarations, constants, and variables (16.1.1, 16.2)

- A file is declared with FILE and any of Table 16-1's description
  attributes (DIRECT, ENVIRONMENT, INPUT, KEYED, OUTPUT, PRINT, RECORD,
  SEQUENTIAL, STREAM, UPDATE). **A file constant** is FILE without
  VARIABLE, EXTERNAL by default: every external procedure that declares
  it (not INTERNAL) shares "the same physical file, as long as all other
  file attributes match". SYSIN and SYSPRINT need no declaration.
- **A file variable** (FILE VARIABLE) takes a file constant's value by
  assignment, argument, or a function's return; an I/O statement on a
  file variable acts on the constant it holds, whose name is the file's
  name (16.2's `G = F; OPEN FILE(G);` opens F, default title F.DAT).
- **Program sections** (UG Table 18-2, footnote 2): "File constants have
  the same attributes as EXTERNAL STATIC variables, but with the NOSHR
  attribute": a section named for the file, PIC, OVR, REL, GBL, NOSHR,
  NOEXE, RD, WRT. Phase 127's cell is in such a section already.
- **govax's design** (Decision 12, made concrete): the file's section is
  the **file block**, two longwords: the FCB's address (0 until the
  first open), which is Phase 127's cell, unchanged, and the address of
  the declaring module's **file description** in `$PDATA` (the name, the
  declared attributes, the ENVIRONMENT options and their values' kinds).
  Every module that names the file overlays the block, each giving its
  own description's address; since the attributes must match, whichever
  the linker keeps serves. **A file value** (a FILE VARIABLE's longword,
  an argument, a function's result) is the file block's address: a file
  never opened still has its description, so an implicit open through a
  variable works, and the identity ON-units match by (the cell's address)
  is the same. Phase 121's table said "the FCB's address"; that can't
  name an unopened file. An INTERNAL file constant's block is in `$DATA`.
  *govax's own layout.*
- The file's **name**, for ONFILE, messages, and the default title, is
  the constant's identifier (16.2, 16.5.1).

## A.3 Opening and closing (16.1.2, 16.1.3, 16.2)

**OPEN FILE(f) [attributes] [TITLE(e)] [LINESIZE(e)] [PAGESIZE(e)]
[ENVIRONMENT(...)]**: no effect on an open file. Opening (explicit, or
implicit at a GET, PUT, record statement, or file built-in) does, in
order (16.1.2.2):

1. **Merge** the declaration's attributes with the OPEN's, or with the
   context's (GET: STREAM INPUT; PUT: STREAM OUTPUT; 17.1.1.1, 17.1.2.1).
   An attribute given twice is allowed only if it takes no value.
2. **Imply** (Table 16-2: DIRECT gives RECORD KEYED;
   KEYED gives RECORD; PRINT gives STREAM OUTPUT; SEQUENTIAL gives RECORD;
   UPDATE gives RECORD), then **default**: (1) STREAM if neither STREAM
   nor RECORD; (2) INPUT if no INPUT, OUTPUT, or UPDATE; (3) SEQUENTIAL
   for RECORD without SEQUENTIAL or DIRECT; (4) PRINT for SYSPRINT with
   STREAM OUTPUT; (5) LINESIZE needs STREAM OUTPUT, and STREAM OUTPUT
   without it gets the default line size; (6) PAGESIZE needs PRINT, and
   PRINT without it gets the default page size; (7) TITLE(name of the
   file constant) if no TITLE.
3. **Check** the set: a conflict (PRINT with INPUT, STREAM with RECORD,
   KEYED, DIRECT, SEQUENTIAL, or UPDATE; INPUT with OUTPUT; 16.1.2.1, 17)
   is UNDEFINEDFILE with `PLI$_CONATTR`. sema reports a conflict it can
   see in one declaration or one OPEN (Phase 121 does the declaration's),
   and the run-time check catches the merged set's.
4. **The file specification** (16.2.1, 16.2.4): the title; for SYSIN and
   SYSPRINT with no TITLE, the logical name SYSIN or SYSPRINT if it has a
   translation, else SYS$INPUT or SYS$OUTPUT (16.2.3); then RMS's own
   logical name translation, then DEFAULT_FILE_NAME (ENVIRONMENT), then
   the default type `.DAT` and the system defaults (device and directory,
   the newest version for input, a new version for output). As a FAB:
   FNA the title, DNA DEFAULT_FILE_NAME or `.DAT`; for SYSIN and SYSPRINT
   the RTL tests the logical name with `$TRNLNM` (LNM$FILE_DEV) first. A
   title is at most 128 characters (`PLI$_TITLE` past it).
5. **Access or create** (16.1.2.2): INPUT (and UPDATE, Phase 129) access
   an existing file (`$OPEN`); OUTPUT creates one (`$CREATE`), "a new
   version" on a volume, or with ENVIRONMENT(APPEND) accesses the
   existing one at its end. A new stream file is **sequential, variable
   length, maximum record size 510**; a new **print** file is sequential
   VFC with two bytes of fixed control (PRN), its maximum record size the
   line size (16.1.2.2's "Creating a File"; A.5). On a device that isn't
   a volume (the terminal, a mailbox, `NL:`), RMS's open of the device.
6. **Position** the file (17.2): at its start for input; a new file's
   start, or APPEND's end, for output.

Any failure is **UNDEFINEDFILE(f)** (16.1.2.2, 15's UNDEFINEDFILE), its
ONCODE the RMS status (or `PLI$_CONATTR`, `PLI$_TITLE`, `PLI$_LINESIZE`,
`PLI$_PAGESIZE`), unhandled it is reported as `%PLI-F-UNDFILE` with
`-PLI-I-FILENAME` (the expanded name, NAM's ESA or the title) and RMS's
message (UG B's UNDFILE: "followed by one or more messages"). Its
**completion** (15): after an explicit OPEN, the next statement; after an
implicit open, the RTL looks at the file: open (the ON-unit opened it)
and the statement goes on, else ERROR. An explicit OPEN whose ON-unit
didn't open the file leaves it closed, so the next I/O statement's
implicit open signals UNDEFINEDFILE again, then ERROR.

**LINESIZE(e)** (17's preamble): 1 to 32767, else `PLI$_LINESIZE` (UG
B); the default (17.2.1, 17's preamble): a terminal's or other record
device's width, **132 for a print file**, **510 for a non-print file on
a volume**. (The UG's 9.5 says 132 for any stream file; the 1983 manual
is later and wins, as PHASE-119 settled.) **PAGESIZE(e)**: 1 to 32767,
else `PLI$_PAGESIZE`; the default (17.2.2): the logical name
SYS$LP_LINES's value − 6 if it is a number from 30 to 99, else 60.
govax defines no SYS$LP_LINES, so 60.

**CLOSE FILE(f) [ENVIRONMENT(...)]**: no effect on a closed file; else
the open line written (a print file's or stream file's partial line is
a record), then `$CLOSE`. The merged attributes go; the declared ones
stay for the next opening. LINENO after a close is the last value (19's
LINENO), so **the FCB outlives the opening**: a close keeps it (and its
counts), with its cell, and the next open reuses it; only its record
buffer is given back. *govax's own.* Image exit closes every open file
(the exit handler of Phase 120, now over a list of open FCBs), so every
file's last line is written however the program ends. A PAGE as a print
file's first output starts page 1, not 2 (17.2.2: "The first output to a
print file is written to page 1").

## A.4 The file control block and the statement calls (Decision 12)

**The FCB**, made by GOVAX$PLIRTL (LIB$GET_VM) at a file's first open
and kept for the image's life (A.3), holds: the file block's address
(and so the description and the name); the merged attributes for this
opening; flags (open, print, terminal, process-permanent, ENDFILE seen,
ENDPAGE signaled on this page, busy, line begun); the FAB, RAB, and NAM
with the expanded name's buffer; the line size, page size, line number,
page number, and column; the record buffer (the line size for output;
for input the record read, up to 32767, and the position in it); the
ENVIRONMENT values Phase 129 will apply. Its layout is a table of
symbols in one MACRO module (`plirtl_file.mar`), commented for DISPLAY
(Phase 129) and the debugger.

**A statement** is the begin, item, and end calls of Decision 12:

- `PLIG$PUT_BEGIN_F(state, file, control)` / `PLIG$GET_BEGIN_F(...)`:
  the file block's address (or 0 for SYSPRINT or SYSIN, whose blocks the
  RTL then finds by name); `control` the statement's constant part in
  `$PDATA` (LIST or EDIT, the format table, which of SKIP, LINE, PAGE,
  OPTIONS there are); the SKIP, LINE, and PROMPT values as arguments,
  since they are expressions. STRING's forms take the string's
  descriptor in place of the file (`PLIG$PUT_BEGIN_S`, `PLIG$GET_BEGIN_S`).
- `PLIG$PUT_ITEM(state, descriptor)` (LIST), `PLIG$PUT_EDIT(state,
  descriptor)` (EDIT: the next data format item is the RTL's to find,
  A.11), and GET's `PLIG$GET_ITEM` / `PLIG$GET_EDIT`, whose descriptor
  is the target's (the RTL converts into it).
- `PLIG$PUT_END(state)`, `PLIG$GET_END(state)`: the remaining control
  format items run (output: up to the next data item, which never comes,
  so the rest are *not* run: 17.2.1, "if only part of the format list is
  used, the excess items are ignored"), the terminal flush (A.13).

**`state`** is a block in the caller's frame (a few longwords: the FCB
or string, the format cursor, the statement's flags), not static data,
because **a PUT inside an ENDPAGE ON-unit writes the same file while the
PUT that signaled ENDPAGE is still in progress** (15's ENDPAGE example).
UG B's RECURSIO ("an input or output operation was attempted to a file on
which another I/O operation is currently being performed") must not stop
that: govax marks the file busy during a statement and **unmarks it
while the RTL signals a condition from inside the statement** (ENDPAGE,
ENDFILE, ERROR for a conversion), so an ON-unit may write to the file;
RECURSIO is left for a file reached again otherwise (a function called
by an item's expression that writes to the file being written).
*Unconfirmed.*

Phase 120's three entry points stay in the transfer vector as SYSPRINT's
shims (an image linked before this phase still runs, the RTL's GSMATCH
minor id raised); the new entries follow them.

## A.5 The stream file's records (17.2.1, 17.2.2, UG 9.4, 9.5)

- **A stream file** is lines of ASCII text, a line a record: "Sequential
  organization of records. Variable-length records" (UG 9.5), with
  carriage return carriage control (CR, UG 9.4's default) for a new file.
  A line longer than the line size is split ("data items may be split
  across lines", 17.2.1). Input reads any sequential file's records as
  lines; a print file's fixed control is not part of the line.
- **A print file** on a volume is VFC with two bytes of fixed control,
  PRN ("A print file is created with PRN-format carriage control. PRN
  format is efficient for both terminals and line printers because blank
  lines do not require individual records", 17.2.2; UG B's CONPRINTCR: "a
  PL/I file with the PRINT attribute has variable with fixed-length
  control records; the carriage control information is provided by
  PL/I"). Each record's control: its first byte the lines to advance
  before it (1 for a new line, n for SKIP(n), so n−1 blank lines cost no
  records; 0 for SKIP(0), which returns to the line's start), or a form
  feed for a new page; its second byte a carriage return after. The PRN
  encoding is the RMS manual's (`ftncc.go` already decodes it for TYPE).
  *The exact bytes PL/I wrote are unconfirmed*; these are the plainest
  PRN that prints right.
- **On the terminal and other process-permanent files** SYSPRINT keeps
  FORTRAN carriage control (Phase 120's path, which govax renders at a
  terminal and in a batch log): ' ' a new line, '0' a blank line first,
  '1' a new page, '+' overprinting (SKIP(0)), '$' a line left open
  (A.13), and SKIP(n) as n−1 empty records. A print file opened on the
  terminal by TITLE (`TT:`) does the same. *govax's choice*: 17.2.2 says
  PRN for every print file, but a terminal shows the same lines either
  way, and PRN through RMS to a terminal isn't a path govax has.
- **RMS** needs (A.1's gap): a sequential `$PUT` to a VFC file takes the
  fixed control from RAB$L_RHB (zeros if RHB is 0), and `$GET` gives it
  back there and the data alone in the buffer, as the RMS Reference
  Manual describes for VFC records; on volumes and host files. This is
  RMS's behavior, not PL/I's, and fixes the gap for any program.

## A.6 PUT's options and a print file's lines and pages (17.1.2, 17.2.2)

- **Options**: FILE or STRING (not both); PAGE, LINE(e), SKIP[(e)], and
  OPTIONS(CANCEL_CONTROL_O) only with a file; LIST(...) or EDIT(...)(...)
  or neither (`PUT PAGE;`, `PUT LINE(n);`, `PUT SKIP;`). "The PAGE, LINE,
  and SKIP options are always executed, in that order, before any other
  output or file-positioning operations", wherever they're written.
  sema: STRING with FILE, PAGE, LINE, SKIP, or OPTIONS is an error
  (17.1.2.1), PAGE or LINE on a file declared without PRINT (and not
  SYSPRINT) is an error where the declaration shows it, else `PLI$_NOTPRINT`
  (ERROR) at run time.
- **A print file's counts**: the page number (the first output is on page
  1; PAGE, the PAGE format item, and LINE past the page add 1; at most
  32767, `PLI$_PAGOVRFLO`), the line number (1 is the page's first line;
  LINENO), the page size, the line size, the column.
- **PAGE**: ends the line, starts a new page (a form feed), page + 1, line
  1. govax's first output, with no line begun yet (A.1), starts page 1
  with no form feed.
- **SKIP(i)** (17.1.2.1): i ≥ 0 on a print file, ≥ 1 on others (else
  `PLI$_INVSKIP`, ERROR; sema reports a constant out of range, BADSKIP).
  Non-print: i−1 blank lines, the next output at line + i. Print: i = 0
  returns to the line's start (overprinting); i > 0 and (line > page size
  or page size ≥ line + i): i−1 blank lines, then line + i; otherwise the
  rest of the page is filled with blank lines and **ENDPAGE** is
  signaled.
- **LINE(i)** (17.1.2.1, print files only): at the start of line i,
  nothing; before line i with i ≤ page size, blank lines to line i; at or
  past line i but not at its start, the rest of the page blank and
  ENDPAGE. Within an ENDPAGE ON-unit, LINE skips to the next page. i < 1
  is taken as 1 (**IBM**, "if line-number is zero, it defaults to one").
- **ENDPAGE** (15, 17.2.2): signaled when output or positioning would
  pass the page size, **once per page**; when it is signaled the line
  number is page size + 1. The manual's 15 says both "the line number is
  set to 1, and the program continues execution of the PUT statement" and,
  next, "If the ON-unit does not specify a new page, then execution and
  output continue. The current line number can increase indefinitely;
  PL/I does not signal the ENDPAGE condition again". Read together (and
  as **IBM** says outright, "printing can be continued beyond the
  specified PAGESIZE"), an ON-unit that puts a page leaves line 1, and one
  that doesn't leaves the line counting past the page size, ENDPAGE quiet
  until a new page; a LINE(i) with i below the current line then starts a
  new page. Phase 127's A.4 row ("line set to 1") is read this way. The
  statement's own SKIP or LINE that raised it has no further effect after
  the ON-unit (**IBM**). **The default** (no ON-unit, OPTIONS(MAIN), 15):
  PUT PAGE, then the statement goes on; `PLIG$MAIN_HANDLER`'s ENDPAGE case
  calls the file's page routine (the signal carries the file's cell). A
  SIGNAL ENDPAGE puts no page (15). Without a main procedure, an
  unhandled ENDPAGE goes on to VMS as a warning and continues (Phase
  127), with no page.
- **A non-print file's** lines are counted too (LINENO is a print file's,
  19), but it has no pages.

## A.7 PUT LIST of every type (17.1.2.4, 17.2.2, Appendix A)

- Each item is converted to characters as an assignment to CHARACTER
  would (Phase 120's A.5.2, Phase 123's A.11, Phase 124's
  `PLIG$$EDIT_NUMBER`; pictures their edited characters; BIT strings with
  apostrophes and B on any file).
- **Print file**: no apostrophes on character strings; each item at the
  next tab stop (columns 1, 9, 17, ...), at least one blank past the last
  (Phase 120's choice).
- **Non-print file**: "the strings are separated by single spaces"; a
  character string in apostrophes with each apostrophe in it doubled
  (17.1.2.4: "character-string data is output with enclosing
  apostrophes"; the doubling is **IBM**'s, and GET LIST reads it back,
  17.1.1.3). PUTL's nonprint line (17.1.2.4: `'A string  '`, one blank
  between items, two before the FLOAT item, "One of the two spaces
  preceding the second item is the result of conversion") shows it.
  GSTR's line (17.1.1.3) is typeset with five- and six-column gaps that
  fit no rule (measured at 300 dpi); the text's single blank stands.
- **Fitting**: an item that doesn't fit in the rest of a begun line
  starts the next; one longer than the line size is split (Phase 120's
  rule, every file).
- **Repetitive items** `(X(I) DO I = 1 TO N)` (17.1.2.1's form 2 and 3)
  are compiled as DO loops around the item calls, the control variable
  and specifications exactly a DO's (Phase 125's lowering).

## A.8 GET LIST and GET SKIP (17.1.1)

- **Options**: FILE or STRING; SKIP[(e)] and OPTIONS(...) only with a
  file (17.1.1.1). SKIP comes first, wherever written: it reads past the
  rest of the current line and i−1 more (i ≥ 1; GET SKIP of a file
  never read skips i lines, **IBM**'s reading of "advances ... lines";
  *unconfirmed*).
- **Fields** (17.1.1.3): separated by a blank or one comma, blanks
  around a comma ignored, many blanks one separator; a line's end ends a
  field (but not inside a quoted string, or with
  ENVIRONMENT(IGNORE_LINE_MARKS)); end of file or string ends one too.
  A field is a character string unless it has a bit string's form
  (`'101'B`, `'7'B3`, `'1F'B4`), then a bit string; `'...'` with `''` for
  an apostrophe is a string without its quotes; unquoted, it is the
  characters as they stand (`7` is a 1-character string). Each is
  converted to its target's type: character to arithmetic through
  `PLIG$CVT_FROM_TEXT`, to a picture through the picture's extraction,
  bit to the target as an assignment does. A field that can't be
  converted is **ERROR** (`PLI$_CNVERR`, A.14).
- **Null fields**: a line starting with a comma, or two commas with only
  blanks between, leave the target as it was.
- **A null record** (an empty line in a file, a bare Return at the
  terminal) gives its target **a null string or zero** (17.1.1.3:
  "the corresponding input target is nulled (if a string) or assigned a
  value of zero (if arithmetic)"); a BIT target the null bit string
  (*govax's reading*, a bit string being a string). This is VAX-11
  PL/I's, not IBM's (which reads on). With IGNORE_LINE_MARKS, line ends
  are ignored and the GET waits for more.
- **The position** after a GET (**IBM**, the manual silent): just past
  the comma that ended the last field; past the blanks after a field that
  blanks ended; at a line's end, the next GET starts with the next line.
- **ENDFILE(f)** (15, 17.1.1.3): a GET that needs a field at the end of
  the file (or an empty file); "once the ENDFILE condition is signaled,
  it remains in effect until the file is closed", so every later GET
  signals it again. Its completion: the statement after the GET. At the
  terminal, Ctrl/Z is the end of file (15). An end inside a quoted string
  ends the field there (17.2.3 for strings: ERROR).
- **Fields' length**: UG B's STROVFL limits a stream item to 1000
  characters; govax takes any to 32767 (a CHARACTER's limit) and doesn't
  use STROVFL. *govax's own.*

## A.9 Format items for output (Table 17-1, 17.3.1)

Every item's arguments but P's and R's may be expressions (17.3.1's
note); a value out of range (a negative width, F's d past 31) is ERROR
with `PLI$_INVFMTPARM` (UG B). **The general rule** (17.3.1): strings
left-justified, numbers right-justified, "Truncation occurs if the field
is too narrow ... Strings are truncated on the right and numeric data on
the left". *govax follows the manual*, not IBM's SIZE condition; PLIMSG
has `PLI$_FORMATOVFL`, which suggests VMS's PLIRTL may have signaled
something; with no way to see it, the manual's words stand
(*unconfirmed*).

| Item | Output (Table 17-1, with what fills its gaps) |
|---|---|
| A[(w)] | the value as CHARACTER (A.3's conversion), padded on the right with blanks or cut to w; no w: its own length |
| B[(w)], B1–B4[(w)] | the value as BIT, written in base 2, 4, 8, 16 (B is B1): ⌈bits/n⌉ digits, the last group padded with zero bits on the right (**IBM**'s B4 rule, *unconfirmed* for B2 and B3), digits `0-1`, `0-3`, `0-7`, `0-9A-F`; padded or cut on the right to w; no w: its own length |
| F(w[,d]) | the value as FIXED DECIMAL with d fraction digits (d omitted: 0, "only the integral part ... without a decimal point"), **rounded** half away from zero (**IBM**), right-justified, a minus sign before the first digit, a `0` before the point when there's no integral digit (**IBM**); d plus the integral digits at most 31 |
| E(w[,d]) | the value as FLOAT DECIMAL: one digit, a point, d digits (d omitted: "all fractional digits", the value's decimal precision less 1), `E`, the exponent's sign, two exponent digits (three for G, four for H, as PUT LIST's, Phase 123's A.11), **rounded** half away from zero; right-justified, a minus before the digit. IBM's E(w,d,s) with s = d+1, the only form VAX-11 PL/I has |
| P'picture' | the value edited by the picture (Phase 124's routines); its width the picture's |
| X[(n)] | n blanks (n omitted: 1) |
| COLUMN(n) | blanks to column n; if the line is past column n, the line ends and the next is filled to n (**IBM**); n < 1 or past the line size is 1 (**IBM**); files only |
| SKIP[(n)] | as the SKIP option, during the output (17.2.1); files only |
| LINE(n), PAGE | as the LINE and PAGE options; print files only |
| TAB[(n)] | to the nth tab stop past the current position (n omitted: 1); print files only |

**Worked from the manual** (PUTE, 17.1.2.2, rendered at 150 dpi: SOURCE
FIXED DECIMAL(7,2) = 12345.67): F(8,2) → `12345.67`; E(13) → ` 1.234567E+04`
(the value as FLOAT DECIMAL(7), six fraction digits, one blank to fill
13); A → `  12345.67` (A.3.1.1's p+3 = 10 characters); P'ZZ,ZZZV.ZZ' →
`12,345.67`; P'ZZ.ZZZV,ZZ' → `12.345,67`. Each is a corpus case.
PUTE's first line also shows no blank line before a print file's first
SKIP, as Phase 120 chose.

## A.10 Format items for input (Table 17-1, 17.2.1)

- **A(w)**: w characters (w required: sema's error), assigned as
  CHARACTER to the target (converted if it isn't a string); quotes are
  characters.
- **B(w), Bn(w)**: w characters of `0-1` (or Bn's digits), blanks before
  and after ignored (**IBM**), converted to a bit string and assigned;
  any other character is ERROR. No `'...'B` (17.3.1).
- **F(w[,d])**: w characters, a fixed constant with an optional sign,
  blanks around it ignored, all blanks zero (**IBM**); no point: d
  digits are fraction (d omitted: 0); a point overrides d.
- **E(w[,d])**: w characters, a floating or fixed constant ("If d is
  omitted on input, it is assumed to be zero ... If the input value
  contains a decimal point, the value of d is ignored"); all blanks is
  ERROR (**IBM**).
- **P'picture'**: as many characters as the picture, extracted as Phase
  124's picture extraction does, ERROR if they don't fit it.
- **X(n)** skips n characters (n required on input, Table 17-1);
  **COLUMN(n)** moves to column n of the line (if past it, of the next,
  **IBM**); **SKIP[(n)]** as the option. LINE, PAGE, and TAB are output
  items: sema's error in a GET's format list where it can see them, else
  ERROR (`PLI$_INVFORMAT`).
- **A line's end** ends a field: the field is what's left of the line,
  and the next item begins the next line. The UG's 6.2.24 says it ("treat
  an end-of-line on a stream input operation as a field delimiter in a
  GET LIST or GET EDIT statement"); a short last field is padded with
  blanks for A, as FORTRAN's input is (*govax's reading*). With
  IGNORE_LINE_MARKS the fields run on into the next line.
- ENDFILE at the end of the file, as A.8.

## A.11 Format specifications, FORMAT, and R (17.3.2, 17.1.3)

- **The four forms** (17.3.2, read from the page): `format-item`;
  `(replication-factor) 'format-item'` (as printed: presumably IBM's
  `(n) item`, which the parser already takes); `iteration-factor
  format-item`, "separated by a space" (`2 F(5,2)`); and
  `iteration-factor(format-specification, ...)` (`2(F(7,2),E(8))`). The
  manual's example `( 2( F(5,2),2(F(7,2),E(8)) ) )` expands to ten items.
  The factor is "an integer": a constant for the bare form; the
  parenthesized form takes an expression (**IBM**). A factor of 0 or less
  skips its items (**IBM**). The parser must take a number before an
  item or a parenthesis.
- **Matching** (17.3.2): data items in order, arrays row-major, structures
  in declared order, repetitive items expanded; for each data item the
  format items run left to right, control items as they come, until a
  data item takes the data; at the list's end it starts again from the
  left; at the last data item, the statement ends where it is ("those
  items to the right of the termination point are not executed").
  **A list with no data item** given data is ERROR (`PLI$_INVFORMAT`;
  otherwise it would loop forever). *govax's own.*
- **The table**: each format list compiled into `$PDATA` as a vector of
  entries, an entry a kind byte (A, B1–B4, F, E, P, X, COLUMN, SKIP,
  LINE, PAGE, TAB, R, a group's start with its count, a group's end) and
  its arguments, each a constant or "the next value of the statement's
  argument vector"; a P entry the picture's block (Phase 124); an R entry
  its FORMAT's table. The RTL walks it, keeping its place (a small stack
  of group counters) in `state`.
- **Expression arguments**: *govax's choice*: every expression in a
  statement's format list (and in the FORMAT lists its R items reach) is
  evaluated **once, before the first item, left to right**, into a vector
  in the statement's state. IBM evaluates one "each time the format item
  is used"; the difference shows only when an expression's value changes
  during the statement (a GET EDIT reading the width it then uses). The
  manual's example (`GET EDIT (N, (A(I) DO I=1 TO N)) (F(4), SKIP, 100
  F(10,5))`) uses a constant factor for exactly this reason.
- **FORMAT** (17.1.3): `label: FORMAT (format-specification, ...);`, the
  label required (FORMATLABEL, Phase 121); not executable, it is a table
  only. **R(label)** names a FORMAT statement's label constant: in the
  same block (**IBM**'s rule; the manual says nothing, *unconfirmed*), and
  no chain of R items may lead back to itself (sema's error, **IBM**).

## A.12 PUT STRING and GET STRING (17.2.3)

- **PUT STRING(reference)**: the reference is a CHARACTER variable
  (VARYING or not); output starts at its start and goes on; past its
  maximum length is **ERROR** (`PLI$_ENDSTRING`, UG B's "a PUT STRING
  statement attempted to write past the end of the target string"); only
  X among the control items (sema's error for the others where it can
  see them, else ERROR). At the end a VARYING target's length is what was
  written; a fixed one is padded with blanks (**IBM**: the string
  assigned as by an assignment). LIST to a string: items separated by a
  blank, character strings in apostrophes, as a non-print file
  (**IBM**; *unconfirmed*), no line splitting (the string is one line).
- **GET STRING(expression)**: the expression's value is the input, one
  line; LIST and EDIT as on a file but X the only control item; reading
  past its end, an end inside a quoted string, or a null string, is
  **ERROR** (`PLI$_ENDSTRING`: "attempted to read past the end of the
  source string ... most frequently when a LIST option is specified ...
  and the target string does not have either a trailing blank or a
  comma"). That message says a last field *ended by the string's end*
  is a problem, but 17.1.1.3 says "Input fields are also terminated by
  ... end-of-string" and GSTR (`'1,2,3,4,5'` into five targets) works;
  govax follows 17.1.1.3 and GSTR, ENDSTRING only for a field wanted
  past the end.

## A.13 The terminal (17.1.1.1, 17.1.2.1, 17.2.2)

- **The flush**: "If the print file is a terminal, the output is written
  to it at the conclusion of each PUT statement." At `PLIG$PUT_END`, a
  begun line on a terminal is written with FTN's `$` control, left open,
  so a GET that follows reads on the same line (the manual's own idiom,
  18.1.1: `PUT SKIP LIST('State?'); GET LIST(INPUT_NAME);`); the line's
  column is kept, and the rest of the line, when it comes, goes on
  without a new line before it unless the terminal was read meanwhile
  (the reply ended the line). FTNRTL's prompt (`FTN$$UNIT_PROMPT`) and
  `ftncc.go`'s open-line rules are the model.
- **GET OPTIONS** (terminal only, ignored elsewhere): PROMPT(e), 1 to 254
  characters (else `PLI$_PROMPTOBIG`), the RAB's prompt; NO_ECHO
  (RAB$V_RNE); NO_FILTER (RAB$V_RNF); PURGE_TYPE_AHEAD (RAB$V_PTA). **PUT
  OPTIONS(CANCEL_CONTROL_O)** (RAB$V_CCO). RMS ignores RNE, RNF, PTA, and
  CCO now (A.1); NO_ECHO is worth honoring at govax's terminal (a
  password prompt), the others are set in the RAB and do nothing
  (*govax's*).
- **End of file** at the terminal is Ctrl/Z (RMS$_EOF), ENDFILE.
- **SYSIN on a terminal** reads a record per line with RMS's `$GET`, the
  line's length up to 255 (the terminal's).

## A.14 Conditions and messages

All through Phase 127's machinery: `PLIG$SIGNAL_FILE` for the file
conditions, `PLI$_ERROR` with a cause for errors.

| Event | Condition | ONCODE, and the cause after `PLI$_ERROR` |
|---|---|---|
| open fails | UNDEFINEDFILE(f) | the RMS status, or PLI$_CONATTR, TITLE, LINESIZE, PAGESIZE, INVDFNAM; reported with FILENAME |
| GET past the end | ENDFILE(f) | PLI$_ENDFILE |
| print file past its page | ENDPAGE(f) | PLI$_ENDPAGE |
| a field that won't convert | ERROR | PLI$_CNVERR, then CONVFILE (the file) and FILENAME (*govax's pairing*); on a string, CNVERR alone |
| PUT to an INPUT file, GET from an OUTPUT one | ERROR | PLI$_NOTOUT, NOTINPUT, with IOERROR and FILENAME |
| GET or PUT on a RECORD file | ERROR | PLI$_NOTSTREAM |
| PAGE, LINE, TAB on a non-print file | ERROR | PLI$_NOTPRINT |
| SKIP count out of range | ERROR | PLI$_INVSKIP |
| a format argument out of range | ERROR | PLI$_INVFMTPARM |
| page past 32767; line past 32767 | ERROR | PLI$_PAGOVRFLO, LINOVRFLO |
| STRING's end | ERROR | PLI$_ENDSTRING |
| RMS fails on a record | ERROR | PLI$_RMSR (the record) or RMSF (the file), with IOERROR, FILENAME, and RMS's message |
| I/O on a busy file (A.4) | ERROR | PLI$_RECURSIO |

The unhandled report is the 16.5.3 example's shape: `%PLI-F-ERROR, PL/I
ERROR condition`, `-PLI-I-IOERROR, I/O error on file 'F'`,
`-PLI-I-FILENAME, File name: '...'`, then the cause, then the traceback.
Our texts are `vmsdef/plimessages.go`'s (Phase 127); 16.5.3 shows the
order the messages come in. An ERROR ON-unit's normal return after a
conversion error goes on with the next item (the target unchanged), a
documented case of continuing (15's ERROR: "a READ statement whose target
is too small" is its example of the kind); *govax's choice* for stream
conversions.

## A.15 LINENO, PAGENO, and the PAGENO pseudovariable (19, 12.5)

- **LINENO(f)**: FIXED BINARY(15), the print file's current line; a
  closed file's last value; 0 if never opened (19).
- **PAGENO(f)**: FIXED BINARY(15), the current page; "The print file must
  be open". *govax's choice*: a closed file gives its last value and a
  never-opened one 0, as LINENO does, rather than an error.
- **PAGENO(f) = e** (12.5): sets the page number, which
  must not be negative (ERROR, *govax's*), of an open print file.
- Each is a GOVAX$PLIRTL call with the file value (`PLIG$LINENO`,
  `PLIG$PAGENO`, `PLIG$SET_PAGENO`); sema checks the argument is a file.

## A.16 What the manual's examples confirm

- **PUTE** (A.9): F, E with d omitted, A of a FIXED DECIMAL(7,2), and
  pictures, each character as the rules give; no blank line before a
  print file's first SKIP.
- **GETS** (17.1.1.3, read from the page; the OCR has `a,9999999E-OG`):
  a FLOAT (BINARY(24)) target given `5E-6` by GET LIST writes
  `4.9999999E-06` by PUT LIST. The nearest F_floating value to 5E-6 is
  4.99999987369E-06, so **both conversions round**: character to FLOAT to
  the nearest (`OTS$CVT_T_F`'s), and FLOAT to its eight digits half up
  (truncation would give `4.9999998E-06`). Phase 123's FLOAT layout rule
  (rounding, `plirtl_convert.mar`) is the manual's. GETS's line is
  typeset with single blanks between items, which a print file's tab
  stops can't give; the text's tab rule stands (Phase 120 measured PUTL's
  print line, which agrees with it). The SALARY picture
  `'$$$$$$V.$$'` reads `15000.50` and writes `$15000.50`.
- **GSTR**: GET STRING LIST of `'1,2,3,4,5'` into five FIXED variables,
  the last field ended by the string's end (A.12).
- **17.3.2's lists**: the bare iteration factor and the nested group
  (A.11).

## A.17 New pieces

- **parse**: the bare integer iteration factor.
- **sema**: file values (FILE VARIABLE assignment, arguments, function
  results, comparison `=` and `^=` of files, **IBM**); OPEN and CLOSE
  (their options' expressions: TITLE character, LINESIZE and PAGESIZE
  integer, at most one of each); GET and PUT of every option, STRING's
  conflicts, PAGE and LINE on a known non-print file, repetitive items in
  GET (targets must be variables: an expression is an error); FORMAT
  statements and R (the label a FORMAT's, the same block, no cycle); format
  items' argument counts and types (A needs w in GET; LINE, PAGE, TAB not
  in GET; only X with STRING); LINENO, PAGENO, the PAGENO pseudovariable.
  New messages, govax's names where the UG's are lost: NOTPRINTFILE,
  STRINGOPTION, GETNEEDSWIDTH, OUTPUTITEM, STRINGFORMAT, NOTFORMAT,
  FORMATCYCLE, FORMATBLOCK, NOTTARGET.
- **ir/codegen**: file blocks and descriptions in `$PDATA`; the statement
  calls (A.4) with the state in the frame; format tables (A.11); the
  argument vector; repetitive items as loops.
- **GOVAX$PLIRTL**: `plirtl_file.mar` (the FCB, open and close, the
  attribute merge, TITLE, SYSIN and SYSPRINT, UNDEFINEDFILE, the exit
  handler over open files), `plirtl_stream.mar` reworked over FCBs
  (PUT LIST, SKIP, the record writing, print and non-print),
  `plirtl_getlist.mar`, `plirtl_edit.mar` (the format walker and every
  item, both ways), `plirtl_print.mar` (pages, lines, ENDPAGE, LINENO,
  PAGENO), the string forms; the main handler's ENDPAGE page. The
  modules have GOVAX$PLIRTL's `plirtl_` prefix (Phase 120), not the
  `plig_` this doc's plan wrote. GSMATCH's minor id raised with each
  entry.
- **RMS**: VFC sequential records with RAB$L_RHB (A.5); RAB$V_RNE at the
  terminal (A.13).
- **Tests**: sema and IR goldens per subtask; GOVAX$PLIRTL's routines
  through `internal/dclcmd`'s fast path where possible; the corpus
  (`TestPLIPrograms`) with `name.in` typed at the terminal, as
  FORTRAN's runner does; how a program's output files are shown (TYPE
  after RUN, or the program reading them back) is settled in subtask 2,
  the first to write one.

## A.18 Questions for the review

1. **A file value is the file block's address** (A.2): two longwords in
   the file's overlaid section, Phase 127's cell (the FCB's address)
   first and the module's file description's address second, so an
   unopened file reached through a variable can be opened implicitly?
2. **Print files**: PRN (VFC, two bytes of control) on volumes and host
   files, with RMS's sequential `$PUT` and `$GET` taught RAB$L_RHB; FTN
   carriage control on the terminal and other process-permanent files, as
   now (A.5)?
3. **Line sizes**: a terminal's width; 132 for a print file elsewhere;
   510 for a non-print file (the 1983 manual over the UG's 132)?
4. **Format expressions evaluated once per statement**, before its first
   item (A.11), not at each use (IBM)?
5. **F and E round half away from zero** (IBM; the GETS example shows
   FLOAT's output rounding); a value too wide for its field is cut on the
   left as 17.3.1 says, no condition (A.9)?
6. **ENDPAGE** (A.6): the line counts on past the page size unless the
   ON-unit starts a page, ENDPAGE quiet until the next page; Phase 127's
   A.4 row read so?
7. **RECURSIO** (A.4): a file is busy during its statement but not while
   the RTL signals a condition from inside it, so ON-units may write to
   it; the statement's state in the caller's frame?
8. **GET EDIT and line ends** (A.10): a line's end ends a field (UG
   6.2.24), a short A field padded with blanks?
9. **IGNORE_LINE_MARKS and DEFAULT_FILE_NAME** applied here (they shape
   GET and TITLE), the other ENVIRONMENT options recorded for Phase 129?
10. **A null record** gives a null string, zero, or a null bit string
    (A.8), and STROVFL's 1000-character limit isn't kept?
11. **GET STRING's last field** ended by the string's end is good (GSTR),
    ENDSTRING only past it (A.12)?
12. **The terminal flush** with FTN's `$` at each PUT's end, the column
    kept (A.13); NO_ECHO honored at govax's terminal (RMS's RNE), the
    other terminal options accepted and ignored?
13. **Phase 120's entry points** kept as SYSPRINT shims, the new
    interface new entries (A.4)?
14. **The subtasks** as revised (the list above)?

## The review (2026-12-01)

The author's standing instruction, given 2026-11-30, is to accept the
survey's recommendations for each next phase: questions 1 to 14 are
accepted as proposed. None touches an answer the author gave before.
