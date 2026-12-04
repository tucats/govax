# Phase 134 — PL/I GET DATA and PUT DATA

**Status:** done 2026-12-02 ("Where things stand" is the follow-up
list). Planned 2026-12-01, at the author's request, between the
milestone (Phase 133) and the close-out (renumbered Phase 135 the same
day, Phase 136 on 2026-12-02, and Phase 137 the same day). Subtask 1, the survey (Part A), written 2026-12-01 and reviewed
by the author the same day ("The review"): because this phase adds an
IBM feature to a dialect whose Decision 1 says the IBM manual "never adds
a feature", the author reviewed whether it still fits (A.10) before any
implementation, and accepted it as an exception, with the default lists,
silently (no message at each use). Needs Phases 128 and 133 (and,
for its interaction with `/OPTIMIZE`, 131). Part of the PL/I program laid
out in `PHASE-119 - PLI support.md` (Decisions 1, 11, 12, 16).

## Goal

PL/I's third kind of stream transmission, **data-directed**, as IBM's
*Enterprise PL/I for z/OS Language Reference* (V5.3, SC27-8940-02,
chapter 12, book pages 295–303, and the NAME condition and DATAFIELD)
describes it, fitted to VAX-11 PL/I's types, files, conditions, and
GOVAX$PLIRTL:

- **PUT DATA** `[(items)]`: each element written as an assignment,
  `name = value`, separated by blanks, the statement ended by `;`; to a
  file (print or not) or a string; arrays and structures by element with
  their subscripts and full qualification; a repetitive item;
- **GET DATA** `[(items)]`: a stream of such assignments, in any order,
  up to a semicolon, assigned to the variables the list names (or, with
  no list, any the block can see); a name that the list doesn't have
  raises **NAME**;
- **the NAME condition** (`ON NAME(f)`, VMS's own `PLI$_NAME`), its
  implicit action (a message, and the GET goes on), and **DATAFIELD**,
  the field that raised it;
- **PLI-MANUAL.md** says what is govax's extension, and the compiler's LEFTOUT
  for DATA goes.

## Non-goals

- IBM's other stream features VAX-11 PL/I lacks: COPY, DBCS and GRAPHIC
  names, COMPLEX values (VAX-11 PL/I has no COMPLEX), typed structures,
  `HEX`-shaped (`'...'BX`) output of non-computational items, named
  constants (`VALUE`) in PUT DATA.
- Any other full-PL/I feature. This phase is the one exception it names
  (A.2), not a door for the rest of PHASE-119's left-out list.
- A real VAX-11 PL/I to confirm against: none had DATA. The VMS round
  (Phase 137) runs this phase's corpus programs from govax's MACRO, which
  checks MACRO, LINK, and GOVAX$PLIRTL on VMS, not the language rules.

## What exists

- Phase 128's stream I/O: the FCB, the statement's state in the frame,
  `PLIG$IO_BEGIN`/`_PUT`/`_GET`/`_END`, GET LIST's fields
  (`plirtl_getlist.mar`) with conversion done by compiled code
  (`ir/lowerstream.go`'s `getTargets`), PUT LIST's layout, STRING.
- Phase 127's conditions (the ON-unit table, `PLIG$HANDLER`,
  `PLIG$MAIN_HANDLER`'s default actions, ONFILE from the signal) and
  `vmsdef/plimessages.go`, which already holds VMS 7.1's `PLI$_NAME`
  (0x001E832C) and `PLI$_ONSOURCE`.
- Phase 121's parser, which reads `GET/PUT ... DATA[(list)]` and reports
  `%PLIG-E-LEFTOUT` (`parse/io.go`); sema's qualified-name resolution
  and inherited dimensions (`sema/refs.go`).

## What must be created

- parse: DATA kept as an option; sema: its checks, the name table, the
  default list, NAME, DATAFIELD; ir: GET DATA's dispatch and PUT DATA's
  element walk; GOVAX$PLIRTL: `plirtl_data.mar` and the NAME condition
  in `plirtl_condition.mar`; the corpus and documents (A.11).

## What must be carried forward

- The output layout of PUT DATA, govax's (unconfirmed by any VAX), into
  PLI-MANUAL.md's "Differences from VAX-11 PL/I".
- PLI-MANUAL.md's new section, "What govax PL/I has that VAX-11 PL/I doesn't"
  (the review's answer 2), which later extensions, if any, join.

## Design notes

- **The RTL knows no types**, as for GET LIST: it scans a name and a
  field; the compiled code finds the variable and converts (A.8).
- **Names at run time come from the compiler**, a table per statement in
  `$PDATA`; nothing depends on `/DEBUG`'s symbol records.

## Open questions

- Is this a good fit for govax's VAX-11 PL/I at all? *(A.10 makes the
  case and the alternatives. Answered by the review: yes, as the one
  exception to Decision 1, GET and PUT DATA fully, the forms with no list
  included.)*

## Subtasks

Proposed by the survey (A.13, question 14) and accepted by the review.

1. **Survey** (done 2026-12-01): IBM's chapter 12 data-directed
   sections, the NAME condition, DATAFIELD; the VAX-11 manuals' silence;
   PLIMSG's values; govax's stream machinery; written as Part A.
2. **The front end** (done 2026-12-02): DATA as an option in the parser (LEFTOUT gone,
   `leftout.pli`'s golden changed); sema's checks of A.2 and A.3
   (subscripts allowed in PUT DATA and refused in GET DATA, locators, repetitive items in GET, non-computational
   items, DEFINED and BASED restrictions, STRING with NAME); the
   statement's name table (full qualification, dimensions, the element
   each names); NAME as a file condition in ON, REVERT, and SIGNAL;
   DATAFIELD; goldens.
3. **PUT DATA** (done 2026-12-02): `PLIG$IO_PUT_NAME` and the data flag on
   `PLIG$IO_PUT`; names with subscripts, a subscripted item written
   with its subscripts' values (`A(3)= ...`), arrays in row-major order,
   structures fully qualified, the closing semicolon; print and non-print
   files, the terminal, STRING; repetitive items.
4. **GET DATA with a list** (done 2026-12-02): `plirtl_data.mar`'s scanner (names,
   qualifiers, subscripts, `=`, the value field, the separators, the
   semicolon, ENDFILE), the compiled dispatch with its bounds checks;
   whole arrays and structures in the list, elements in the stream.
5. **The NAME condition** (done 2026-12-02): `PLI$_NAME` signaled with its file and the
   field, ONFILE and DATAFIELD, the main handler's implicit action (a
   message, then on), GET STRING DATA's ERROR in its place.
6. **The default data list** (done 2026-12-02): GET DATA and PUT DATA with no list, every
   eligible variable the block can see (A.6), parameters, CONTROLLED and
   BASED cases; the optimizer told (A.9).
7. **End to end** (done 2026-12-02): IBM's examples (A.12) and the corpus programs; a
   program that writes with PUT DATA and reads its own output back with
   GET DATA, through a file and through STRING.
8. **Close-out** (done 2026-12-02): PLI-MANUAL.md's section on data-directed I/O (in chapter
   10); a new PLI-MANUAL.md section, "What govax PL/I has that VAX-11 PL/I
   doesn't", with GET DATA and PUT DATA (and NAME and DATAFIELD) as its
   first entry; PUT DATA's layout choices in "Differences from VAX-11
   PL/I"; PLI-INTERNALS.md's section 18, HELP
   PLI's topic; PHASE-119's Decision 1 note updated; PLAN.md's summary.

## Progress log

- **2026-12-01:** Planned at the author's request, as an IBM feature
  adapted to VAX-11 PL/I, before the close-out, which became Phase 135
  (its doc renamed, `testdata/pli134` in its plan now `pli135`, and the
  forward references in Phases 119 to 129 and 133 changed). The survey
  (Part A) written, and reviewed by the author the same day: every
  recommendation accepted, but no informational message at each use
  (a PLI-MANUAL.md section of govax's extensions instead), and subscripted
  items allowed in PUT DATA, not GET DATA ("The review"). Subtask 1
  done; implementation waits for the author's go-ahead.
- **2026-12-02:** Subtask 2, the front end. The parser keeps `DATA` and
  `DATA(list)` as an `ast.Option` (`Items` nil with no list); its LEFTOUT
  and `parse/doc.go`'s mention go, `leftout.ast` shows the two statements
  accepted, and `statements.pli` has DATA's forms and `ON NAME(f)`. Sema
  (`sema/datadirected.go`): DATA in GET's and PUT's option tables, a
  statement's `Mode` `DataMode`, its items, and its name table
  (`Stream.Names`, a `DataName` per element variable: the symbol, its
  fully qualified name in capitals, its subscripts' count with inherited
  dimensions; each once, in the order the items first name them; the
  dump writes it `NAMES(X(*,*), IN.PRICE.RETAIL, ...)`). New messages:
  DATAITEM (an expression, a function's value, a constant), DATATYPE,
  DATASUBSCRIPT (GET), DATAELEMENT (a subscripted PUT item that isn't one
  element of an array of scalars), DATALOCATOR (`->` anywhere in the
  item), DATAREPEAT (GET), DATADEFINED, DATABASED (an OFFSET locator, or a
  chain through a DEFINED variable or a BASED one that fails in turn),
  and STREAMMODE, two of LIST, EDIT, and DATA in one statement (which
  also catches LIST with EDIT, until now taken silently, both lists'
  items run together under the last one's mode). NAME is a file condition (`CondName`, 13, signaling
  `PLI$_NAME`) in ON, REVERT, and SIGNAL; GOVAX$PLIRTL learns its number
  in subtask 5 (until then an ON NAME cell matches nothing, and an
  unhandled SIGNAL NAME is a fatal condition). DATAFIELD() is a built-in
  (`FnDatafield`), CHARACTER VARYING of at most 255 characters (govax's
  choice, a longer field cut short), the null string outside an ON-unit,
  as ONFILE. Golden `sema/testdata/datadirected.pli`. Choices made here,
  unconfirmed: a structure item's non-computational leaves are left out
  of it (`PUT DATA(S)` with a POINTER member writes the rest), DATATYPE
  only when no leaf is computational, matching the default list's rule
  (A.6); a subscripted PUT DATA item that is an element of an array of
  structures (`ROWS(1)`) is DATAELEMENT for now; a cross section is
  already LEFTOUT. Until subtasks 3 to 6 bring the code, a DATA
  statement stands analyzed in the tree and is reported NOTIMPL ("PUT
  DATA's code", "GET DATA's code"), as are DATA with no list (subtask 6)
  and DATAFIELD in an ON-unit (subtask 5), so nothing half-built reaches
  the IR. "STRING with NAME" needs nothing of sema: GET STRING DATA's
  ERROR in NAME's place is the run time's (subtask 5).
- **2026-12-02:** Subtask 3, PUT DATA. GOVAX$PLIRTL: a new module,
  `plirtl_data.mar`, with `PLIG$IO_PUT_NAME(state, name, n, s1, ...,
  sn)` (vector offset 464; GSMATCH 1,34), which keeps the name's
  descriptor and up to eight subscripts in the statement's state (EDIT's
  group words, which a DATA statement doesn't use), and
  `PLIG$$DATA_NAME`, which writes `NAME(s1,...,sn)=` with its subscripts
  in decimal. `plirtl_stream.mar`: `CTL_DATA` (bit 7); PLIG$IO_PUT,
  BIT_ITEM, and QUOTED_ITEM now place their characters through a new
  PLACE, which for DATA puts the name before them as one item, made on
  the stack; a string is always quoted under DATA; PUT_TEXT takes an
  optional count of columns kept after an item, PLACE keeping one for the
  semicolon; PLIG$IO_END's DATA_END writes the semicolon in that column,
  or as an item of its own when the statement wrote nothing (or when an
  item longer than a line left no column). The name is passed as a class
  S descriptor rather than A.8's counted string, as every other text the
  compiler hands GOVAX$PLIRTL is. The module is in the options file,
  BUILDPLIRTL.COM, PLI-MANUAL.md's build listing and routine table, and the
  system volume's test; PCALC.EXE relinked. The IR (`ir/lowerdata.go`):
  `ctlData`, and for each PUT DATA item, `PLIG$IO_PUT_NAME` then
  `PLIG$IO_PUT` per scalar, in PUT LIST's order: a whole array of
  scalars is one loop over its elements' numbers, each subscript found
  from the number by division by the later dimensions' extents
  (constants, or for an array whose bounds are computed what LBOUND and
  DIMENSION read now); a structure or an array of structures is walk's
  walk keeping each loop's subscript, inherited ones first
  (`R.V(2,1)=`), a non-computational member left out; an element's
  subscripts are each computed once (`sema.Shared`), for the name and
  the address both, so `A(NEXT())` calls NEXT once. Sema's NOTIMPL for
  PUT DATA's code is gone. The corpus program `testdata/pli/dataput.pli`
  (`.out` worked by hand, `.type` for the non-print file) passes,
  optimized and not; the rest of the corpus unchanged. Settled here,
  unconfirmed: the value follows the `=` with nothing between, as IBM's
  stated form `name=value-of-variable` (302) has it, a number keeping its
  conversion's leading blanks (so a FIXED BINARY(31) is
  `I=            22`, 14 characters after the `=`: A.5's example, with
  13, miscounted FIXED DECIMAL(11)'s p+3) and a string none
  (`C='it''s'`, not IBM's typeset `Z= 'ABC'`); a kept column moves to the
  next line an item that would have ended exactly at the line's end.

- **2026-12-02:** Subtask 4, GET DATA with a list. GOVAX$PLIRTL
  (GSMATCH 1,36): `PLIG$IO_GET_NAME(state, table, subscripts)` (472)
  reads the next assignment's name, qualified, with its subscripts and
  its `=`, past blanks, commas, and line ends (an empty line too), and
  finds it in the statement's table, giving back its entry's number and
  the subscripts, or 0 at the semicolon (read) or the input's end; the
  table is a string, each entry its subscripts' count as a digit and its
  name (`0I 1A 0S.C`), rather than A.8's counted strings, so that it reads
  in the MACRO file. `PLIG$IO_DATA_NAME(state)` (480) passes over the
  value of an assignment whose subscript the compiled check found out of
  bounds. A bad name, one with the wrong number of subscripts, or bad
  syntax, is passed over (to its value's end once its `=` is read; else to
  the next separator outside apostrophes) and the scanner reads on: what
  subtask 5's NAME does on its implicit action, without the signal yet
  (`RAISE` is an empty routine until then). `plirtl_getlist.mar`'s field,
  under `CTL_DATA`: a semicolon ends an unquoted field and is a null field
  where one would start, and an empty line is white space. The file's end
  before a name is ENDFILE (READ_RECORD's), after one a quiet read that
  ends the statement (the next GET's read signals it, F_EOF set); a
  string's end ends the statement. The IR (`ir/lowerdata.go`'s
  `getData`): the table as a class S descriptor, then the loop around
  `PLIG$IO_GET_NAME` and a `Switch` (CASEL) on its answer; each entry's
  code checks each subscript against its dimension's bounds (constants,
  or LBOUND and HBOUND now), calling `PLIG$IO_DATA_NAME` and going back
  to the loop if one is out, then reads and assigns the element's field
  with GET LIST's code (`getScalar`, split out of `getTargets`), the
  element's reference built with the vector's slots as `sema.Held` values
  (`HeldSubscript`+n, the IR's own parts). `DataName` keeps the item's
  locator, so a BASED variable is reached through its declared pointer's
  value at each assignment. Sema's NOTIMPL for GET DATA's code is gone
  (`datadirected.sema`); IR golden `getdata.pli`; corpus program
  `testdata/pli/dataget.pli` with `dataget.dat` (`.out` laid out by hand
  from A.5's rules) passes, optimized and not. Choices, unconfirmed: a
  name with more than eight subscripts is bad syntax; a value's field
  may start on the line after its `=`; `A=,` is a null field (A kept).

- **2026-12-02:** Subtask 5, the NAME condition. GOVAX$PLIRTL (GSMATCH
  1,37): `PLIRTL_CONDITION` has NAME as condition 13 (sema's CondName),
  `PLI$_NAME` in its map, a file's condition in CLASSIFY (so `ON NAME(F)`
  matches F's cell); `PLIG$DATAFIELD` (488), read as ONKEY is. The signal
  is a file's condition's, through `PLIG$$SIGNAL_FILE`, which takes an
  optional key: `PLI$_NAME, 4, file name, cell, flags 0, field`, the bad
  assignment's descriptor where KEY's key goes, rather than A.7's
  `PLI$_IOERROR` and `PLI$_ONSOURCE` arguments, so that the handler's
  existing file matching serves; ONKEY in a NAME ON-unit is the null
  string, ONFILE the file. The main handler's implicit action
  (`NAME_MESSAGE`): `%PLI-W-NAME` (`PLI$_NAME` is severity F, shown as a
  warning), `-PLI-I-FILENAME, file name F` with the file's name as ONFILE
  gives it, and `-PLI-I-ONSOURCE, the source string was Q=7`, then
  `SS$_CONTINUE`, and the GET reads on. GET STRING DATA signals
  `PLI$_ERROR, 0, PLI$_NAME, 0, PLI$_ONSOURCE, 1, field`: ONCODE gives
  `PLI$_NAME` (the ERROR-with-cause rule) and DATAFIELD the field; with no
  ERROR ON-unit it is fatal, as every ERROR of severity F. The text
  (`plirtl_data.mar`): kept while an assignment is scanned (STEP adds each
  character, a line's end a blank) in the last 260 bytes of the file's
  field buffer, so it outlives PLIG$IO_GET_NAME for PLIG$IO_DATA_NAME,
  which adds the value's characters (SKIP_FIELD: the blanks before it,
  then the line from the value's start to where PLIG$IO_GET left off, or
  from a later line's start), trailing blanks and commas taken off; at
  most 255 characters. Sema's NOTIMPL for DATAFIELD in an ON-unit is gone
  (`datadirected.sema`). Corpus program `testdata/pli/dataname.pli` with
  `dataname.dat` passes. Choices, unconfirmed: the message's shape; the
  file's identifier, not its specification, as FILENAME's argument; a bad
  syntax's text runs from the name to the next separator after the point
  the scanner stopped (`X(2 3)=1`; `A B=9` would be one bad assignment);
  a value's part before a line's end, when it goes on to the next line,
  is left out of the text.

- **2026-12-02:** Subtask 6, the default data list. Sema
  (`defaultData`): the statement's block and each around it, innermost
  first, each name taken once (so an inner block's name, of any class,
  hides an outer variable); each variable, a major structure included, is
  then analyzed as if the list had named it (`dataDirectedItem` on a made
  `ast.Name`), quietly (`quietly`: the messages, and the record of what
  was reported, swapped for scratch ones), and left out if that reported
  an error; the survivors in A.6's order, the outermost block's first.
  So a READONLY variable (TARGET's error) is in PUT's list and not GET's,
  a GLOBALREF VALUE constant in neither, a BASED variable only with a
  declared POINTER chain (a declared locator analyzed then, as at a first
  reference), a DEFINED one by IBM's rules. A parameter of a procedure
  with ENTRY statements is left out (govax's choice: the entry used may
  not have it). The IR: a CONTROLLED variable (or a member of one) is
  written by PUT DATA only if ALLOCATION says it has a generation, and
  GET DATA's entry for it is NAME (`PLIG$IO_DATA_NAME`) when it has none,
  with a list or without. An empty name table (a default list with
  nothing in it) has no CASEL, only the loop (a CASEL with no targets had
  looped for ever: found by `datadef.pli` before sema's table was filled
  in); IR golden `getempty.pli`. The optimizer needed nothing (A.9's
  concern): a DATA statement's reads and stores are each variable's own
  loads and stores in the IR, as with a list, so `/OPTIMIZE` sees them;
  the corpus agrees both ways. `datadirected.sema`'s NOTIMPL for no list
  is gone; corpus program `testdata/pli/datadef.pli` passes.

- **2026-12-02:** Subtask 7, end to end. A.12's examples: 302's GET is
  `dataname.pli`'s first statement (subtask 5) and 302's array
  `dataget.pli`'s and `dataibm.pli`'s; `dataibm.pli` has 302's structure
  (one assignment, `IN.PRICE.RETAIL=1.23;`, admitted by each of the seven
  lists `IN`, `PRICE`, `IN.PRICE`, `RETAIL`, `PRICE.RETAIL`, `IN.RETAIL`,
  `IN.PRICE.RETAIL`), 303's Example 1 (seven elements of B over two
  lines, A computed from them and written: a DO loop, VAX-11 PL/I having
  no array arithmetic), and Example 2 (`A.B=             2 A.C.D=
  17;`, through PUT STRING), each in a procedure of its own since both
  name A and B. `dataround.pli`: every computational type written by PUT
  DATA to a stream file and to a string, cleared, read back by GET DATA,
  and written again: the same values, FLOAT ones exactly (the written
  digits are enough to give back the same F, D, and G values for these).
  The expected output of all three worked from A.5's layout and the
  conversion rules (PLI-MANUAL.md's 3), not copied from a run. Nothing in the
  compiler or GOVAX$PLIRTL needed changing.

- **2026-12-02:** Subtask 8, the close-out. PLI-MANUAL.md: section 10.10,
  "Data-directed input and output: GET DATA and PUT DATA" (marked govax's
  extension; the list's rules, the default list, PUT DATA's layout, GET
  DATA's syntax, NAME and its message, GET STRING's ERROR); NAME(file) in
  9.2's table (five file conditions now), DATAFIELD in 9.3's, NAME's
  default in 9.6's; a chapter 17 entry for the layout and GET DATA's
  choices; and a new chapter 19, "What govax PL/I has that VAX-11 PL/I
  doesn't", data-directed I/O its first entry (a new chapter at the end,
  so PCALC's chapter 18 and its links keep their number). PLI-INTERNALS.md
  section 18 (the items and table, PUT DATA's name calls, GET DATA's
  table and dispatch, NAME and DATAFIELD, why the optimizer needed
  nothing). HELP PLI: NAME and DATAFIELD under Conditions, a paragraph
  under Stream_IO (helplib.hlb regenerated). PHASE-119's Decision 1 note,
  its "Left out" note, and its phase table marked done; PLAN.md's phase
  table and the PL/I program's summary.

## Where things stand

Done 2026-12-02. GET DATA and PUT DATA, with a data list and without,
compile and run on files, the terminal, and strings, with the NAME
condition, ONFILE, ONCODE `PLI$_NAME`, DATAFIELD, and NAME's implicit
action; six corpus programs (`dataput`, `dataget`, `dataname`, `datadef`,
`dataibm`, `dataround`) and IR goldens `getdata` and `getempty`.

Follow-ups, none blocking:

- **Unconfirmed choices** (each in its subtask's log entry and PLI-MANUAL.md's
  chapter 17): PUT DATA's spacing; DATAFIELD's text for a value that goes
  on to a later line (its first line's part is lost) and for bad syntax
  (`A B=9` is one bad assignment); NAME's message shape and FILENAME
  naming the file's identifier; parameters of procedures with ENTRY
  statements left out of the default list.
- **Not tested against a real IBM compiler**: no probe is possible on
  VMS, which has no data-directed I/O; the expected outputs are worked
  from IBM's manual and govax's stated rules.
- **A CASEL with no targets** looped in subtask 6; GET DATA
  no longer makes one, and nothing else can (a label array has at least
  one element), but `codegen` could refuse an empty `Switch` outright.
  *(Resolved in Phase 135, subtask 3: written as its default's BRW.)*
- **Phase 137**'s VMS round can't build these programs with VAX-11 PL/I;
  the corpus's `data*.pli` are govax-only and stay out of that round.

# Part A — the survey (2026-12-01)

What data-directed transmission must do, from IBM's *Enterprise PL/I for
z/OS Language Reference*, V5.3 (2019; `IBM_PL1_Language_Standard.pdf`
and its OCR text), cited by its book page: "Data specification options"
(295), "Data-directed data specification", its restrictions, syntax, GET
and PUT (300–303), the NAME condition (354), DATAFIELD (420). Neither VAX
manual has it: *Programming in VAX-11 PL/I* (1983) and the 1980 User's
Guide name only LIST and EDIT (17.1), and Table 15-1 has no NAME. So
every rule here is IBM's, fitted to VAX-11 PL/I where the two differ,
each fitting marked **govax**; there is nothing on VMS to probe but
PLIMSG's condition values, which Phase 127's probe already read.

## A.1 Where govax stands

- **The parser** reads `DATA` and `DATA(list)` in GET and PUT so the
  statement's end is found, and reports `%PLIG-E-LEFTOUT` ("no part of
  VAX-11 PL/I"), dropping the option (`parse/io.go`'s `ioOption`; Phase
  121's review). `parse/doc.go` and `parse/testdata/leftout.pli` say so.
- **PHASE-119's Decision 1** and Part A's "Left out" list name PUT DATA
  among full PL/I's features left out for good; both now carry a note
  pointing here.
- **PLIMSG** (VMS 7.1, Phase 127's probe) defines **`PLI$_NAME`**,
  0x001E832C, severity F, "PL/I NAME condition" in govax's text, beside
  the other full-PL/I conditions (CONVERSION, SIZE, STRINGRANGE, ...)
  that VAX-11 PL/I's manuals don't have. DIGITAL's library reserved the
  value; whether a later DEC PL/I used it is unknown and doesn't matter:
  **NAME's ONCODE is VMS's own value**, as Decision 16 wants.
- **Stream I/O** (Phase 128) gives everything a data-directed statement
  stands on: files, the FCB, the statement state, the field scanner, the
  conversions, print-file tab stops, STRING, ENDFILE, CNVERR.

## A.2 The language, and how the exception is bounded (295, 300)

`GET [FILE(f) | STRING(s)] DATA [(items)] [SKIP...] ;` and
`PUT [FILE(f) | STRING(s)] DATA [(items)] [SKIP|PAGE|LINE...] ;`, the
options in any order, as LIST's and EDIT's are.

- **A data-list item** is an element, array, or structure variable
  (major or minor structure, or member), qualified as much as resolves
  it (partial qualification as any reference). **Not** subscripted (GET;
  for PUT see question 6), **not** locator-qualified (`P->X`): the name
  written must be the name that is written to or read from the stream.
- **PUT** may have a repetitive item, `((A(I) DO I = 1 TO N))`; **GET**
  may not.
- **Types**: computational ones (VAX-11 PL/I's FIXED BINARY and DECIMAL,
  FLOAT BINARY and DECIMAL, PICTURE, CHARACTER and VARYING, BIT). IBM
  writes non-computational items (POINTER, ...) in hexadecimal `'...'BX`,
  a form VAX-11 PL/I has no constant for: **govax** makes a
  non-computational item in a list an error (`%PLIG-E-DATATYPE`, a new
  message), and leaves such variables out of the default list (A.6).
- **No list** means every computational variable the statement's block
  "could name in a data-directed statement" (300): A.6.
- **IBM's restrictions** (300), kept: a BASED variable only through its
  declared pointer (`BASED(P)`; a pointer chain ending in a variable
  neither BASED nor DEFINED); not based on an OFFSET; a DEFINED variable
  only a picture or character string not defined on a CONTROLLED
  variable, an array's element or cross section, or with a non-constant
  POSITION. Typed structures don't exist in VAX-11 PL/I.
- **The bound**: the exception is data-directed transmission and what
  exists only to serve it (NAME and DATAFIELD). Nothing else of IBM's
  stream I/O (COPY, ONSOURCE, ONCHAR, CONVERSION) comes with it.

## A.3 The stream's syntax (301)

`element-variable = value`, separated by a blank or a comma, the
statement's transmission ended by a semicolon:

```text
A=2.5, B= .0047, D= 125, Z= 'ABC';
Y.A.B(2,3,8)= 8.72
```

- **The name** is fully qualified (`IN.PRICE.RETAIL`), subscripts after
  the whole qualified name only (no interleaving: `Y.A.B(2,3,8)`, never
  `Y(2,3).A(8).B`), each an optionally signed integer of up to 10
  digits. Blanks may surround the periods, the parentheses, the commas
  in the subscript list, and `=`. **govax**: names are compared
  ignoring case, as PL/I's identifiers are, and may hold `$` and `_`
  (VAX-11 PL/I's identifiers, 3.2).
- **The value** has a GET LIST field's syntax (Phase 128's A.8): a
  quoted string with `''` for an apostrophe, a bit string
  (`'101'B`, `'7'B3`, `'1F'B4`), or an unquoted token; it is converted to
  the variable's type by Appendix A, as GET LIST's field is.
- **The semicolon** not inside quotes ends the statement's transmission;
  so does the end of the file or string.
- **Line ends** separate as a blank does (a name, its `=`, and its value
  may be on different lines; **govax**, unconfirmed); a value's field
  ends at a line's end as GET LIST's does, and a quoted string goes on
  across one as GET LIST's does. IGNORE_LINE_MARKS applies as for LIST.
  An empty line is only white space: GET LIST's null-record rule (17.1.1.3)
  does not apply to DATA (**govax**: a null record has no name to give a
  value to).

## A.4 GET DATA (301–302)

- **Matching**: each name in the stream must name an element of a
  variable in the list (or in scope, with no list), with exactly that
  variable's number of subscripts (its inherited dimensions included).
  The list may name variables the stream doesn't: they keep their
  values. The stream's order is free.
- **Arrays**: `DATA(X)` admits `X(1,1)=` ... in the stream; only the
  elements that appear are assigned. A missing subscript, the wrong
  number, or one outside the current bounds is NAME.
- **Structures**: `DATA(IN)`, `DATA(PRICE)`, `DATA(IN.RETAIL)` all admit
  `IN.PRICE.RETAIL=`; the stream's name must be fully qualified (a
  partly qualified name in the stream is NAME).
- **NAME** (A.7) for a name that matches nothing, a bad subscript list,
  or bad syntax; on normal return from the ON-unit (or the implicit
  action) the GET goes on with the next name in the stream.
- **ENDFILE**: an end of file before any name is ENDFILE, as GET LIST's
  (kept until CLOSE). An end after at least one assignment and before
  the semicolon ends the statement normally (301: "the recognition of
  the semicolon or end-of-file determines the number of element
  assignments") — **govax**'s reading, so ENDFILE comes on the *next*
  GET.
- **Conversion errors**: a value that won't convert is ERROR with
  `PLI$_CNVERR`, as GET LIST's (Phase 128's A.14).
- **SKIP**: before the transmission, as for LIST.
- **STRING**: `GET STRING(s) DATA(...)` reads the string; where a file
  would raise NAME, a string raises **ERROR** (298), govax's cause
  `PLI$_NAME`. No semicolon before the string's end is not an error: the
  end ends the statement, as on a file.

## A.5 PUT DATA (303)

- **Each element** is written `name= value`, the name fully qualified,
  an array element with its subscripts (`A(1)= 3`), a structure's in its
  order with every member qualified (`A.B= 2 A.C.D= 17`), arrays in
  row-major order; an array of structures by its leaves, each leaf's
  elements in turn (IBM's order: the structure's members, each over all
  its subscripts, as PUT LIST walks it — **govax**, unconfirmed).
- **The value** as PUT LIST converts it ("the length ... is the same as
  that for list-directed output", 301), the conversion's own blanks kept
  (so a FIXED BINARY(31) is `I=           22`); a character string
  **always** in apostrophes with apostrophes doubled, even on a print
  file (303: unlike PUT LIST's print rule); a bit string `'101'B`; a
  picture its characters, unquoted (303's note).
- **Separators**: one blank between items on a non-print file and a
  string; each item at the next tab stop on a print file (303, Phase
  120's stops 1, 9, 17, ...); the whole `name= value` is one item for
  fitting and splitting (Phase 128's A.7).
- **The semicolon** follows the last item, with no blank before it
  (303's examples), as part of that item (**govax**: so it never starts a
  line alone). A PUT DATA with nothing to write (an empty default list)
  writes just `;`.
- **SKIP, PAGE, LINE**, the terminal flush, ENDPAGE: as for LIST.

## A.6 The default data list (300)

"All computational variables that could be named in a data-directed
statement": **govax** takes every variable whose name is *known* at the
statement (its own block's and every containing block's declarations,
less those hidden by an inner one of the same name), that is
computational (or a structure of which some leaf is) and passes A.2's
restrictions, including:

- AUTOMATIC, STATIC, EXTERNAL, GLOBALDEF and GLOBALREF variables, and
  parameters;
- CONTROLLED variables, their current generation (one not allocated is
  skipped by PUT, and NAME for GET: **govax**);
- BASED variables with a declared pointer (`BASED(P)`), through P's
  value now; a BASED variable with no pointer is out;
- structure leaves, never the structure's non-computational members;
- in the order of declaration (block by block, innermost last:
  **govax**).

A UNION's members overlay each other (Phase 126); **govax** writes
every computational member (each is a variable) and admits each in GET
(question 7). The default list makes the statement's table and dispatch
as large as the block's variables; for a big block that is a long but
plain table (A.8).

## A.7 The NAME condition and DATAFIELD (354, 420)

- **NAME(f)**: a file condition, always enabled, written with its file
  in ON, REVERT, and SIGNAL like ENDFILE (sema's `CondCode` and its
  table; GOVAX$PLIRTL's condition numbers). Raised only by GET DATA from
  a file. Its value `PLI$_NAME`; ONCODE gives it; ONFILE gives the file.
- **The signal** (**govax**, as Phase 128's ERROR causes are built):
  `PLI$_NAME, 0, PLI$_IOERROR, 1, file name, PLI$_ONSOURCE, 1, the
  field`, so an unhandled NAME reports the file and the bad text in
  VMS's form.
- **Implicit action** (354): "the incorrect data field is ignored, a
  message is printed, and execution of the GET statement continues". In
  `PLIG$MAIN_HANDLER`, as UNDERFLOW's: the message with its severity
  shown as a warning (`PLI$_NAME` is severity F, which VMS's catch-all
  would take as fatal), and `SS$_CONTINUE`. A NAME in a procedure with
  no ON-unit for it reaches the main procedure's handler as any condition
  does.
- **Normal return** from an ON-unit: the GET goes on with the next name
  in the stream (past the bad field's value, found by the stream's
  syntax: the next separator outside quotes).
- **DATAFIELD()**: CHARACTER VARYING, the text that raised NAME (from
  the name's first character to the end of the bad part: **govax**, IBM
  says only "the string"), in a NAME ON-unit or anything it calls; a null
  string elsewhere. A new built-in, the first of the extension's two
  names in the built-in table (`sema/builtins.go`, with ONFILE's
  mechanism: GOVAX$PLIRTL reads the field from the signal it is
  handling).

## A.8 How the statements compile (Decision 12)

**PUT DATA** is PUT LIST with a name before each element:

- for each element (compiled loops over arrays, as `streamItems` does
  now), `PLIG$IO_PUT_NAME(state, name, n, s1, ..., sn)`: the fully
  qualified name, an ASCIC string in `$PDATA`, and the element's
  subscripts as longwords, which the RTL writes as `name(s1,...,sn)=`
  into the pending item; then `PLIG$IO_PUT(state, descriptor)` as now,
  with a new control bit, `CTL_DATA`, that makes it quote character
  strings on any file and join the name to the value as one item;
  `PLIG$IO_END` writes the `;`.

**GET DATA** keeps GET LIST's rule that the RTL knows no types:

- the statement's **name table** in `$PDATA`: for each admissible
  element variable (the list's items expanded to their leaves, or A.6's
  list), its full name (counted string, upper case) and its number of
  subscripts;
- the compiled statement is a **loop around a dispatch**:
  `k = PLIG$IO_GET_NAME(state, table, subscripts)` reads the next
  `name(...)=` from the stream, finds it in the table, stores up to eight
  subscripts (the most VAX-11 PL/I's arrays have, 10.1.1) in the state,
  and returns its entry's number, or 0 at the semicolon or the end;
  a name not in the table, or the wrong number of subscripts, it raises
  NAME itself and reads on;
- a **CASEL** on k goes to the entry's code, which checks each subscript
  against the variable's bounds now (compile-time or run-time, so the
  check is the compiled code's) — out of range calls
  `PLIG$IO_DATA_NAME(state)`, which raises NAME for the field — then
  computes the element's address as any subscripted reference, calls
  `PLIG$IO_GET` for the value's field, and assigns it with the
  conversion `getTargets` uses now (`storeHeld`); back to the loop;
- the loop ends at 0, and `PLIG$IO_END` as now.

So `plirtl_data.mar` (new) holds the name scanner, the table search,
`PUT_NAME`, and NAME's signal; `plirtl_getlist.mar` lends its field
scanner; `plirtl_stream.mar` learns `CTL_DATA`; `plirtl_condition.mar`
learns NAME. GSMATCH's minor id is raised with the new entries.

## A.9 What else it touches

- **The optimizer** (Phase 131, done by then): a GET DATA may store any
  variable in its table, a PUT DATA reads every one — with no list,
  every variable visible; the optimizer treats them as it treats a call
  that can reach those variables (no value kept in a register across
  them, no store removed before them). A DATA statement with no list
  makes every visible variable "address-taken" for that block.
- **Listings and cross references** (Phase 132): a name in a DATA list
  is a reference (GET's a store); the default list adds none.
- **The debugger, `/CHECK`**: nothing new; the bounds checks of A.8 are
  always made (they are NAME, not `/CHECK`'s SUBRANGE).
- **PCALC** (Phase 133) doesn't use DATA: it is written in VAX-11 PL/I.

## A.10 Is it a good fit? (for the review)

**For:**

- It sits wholly on Phase 128's machinery: the FCB, the state, the field
  scanner, PUT LIST's conversions and layout, the condition dispatch.
  The new run-time code is a name scanner and a table search; the new
  compiled code is a table and a CASEL.
- VMS itself reserved the condition: `PLI$_NAME` is in VMS 7.1's PLIMSG,
  so NAME's ONCODE, `$GETMSG`, and a program's test of `PLI$_NAME` all
  agree with VMS with no value invented.
- It is a classic PL/I feature, often wanted for debugging output (`PUT
  DATA(X, Y, Z);` is the PL/I programmer's print statement) and for
  self-describing input files, much as FORTRAN's NAMELIST is (and govax's
  FORTRAN has NAMELIST, Phases 80 and 109).
- It is additive: no VAX-11 PL/I program changes meaning, since DATA is
  an error today.

**Against, and the cost:**

- It breaks Decision 1's rule that the IBM manual never adds a feature.
  Bounded as A.2 says, it is one named exception, but it is the first,
  and others (CHECK, SUBSCRIPTRANGE, ...) could be argued the same way.
- There is no VAX-11 PL/I to hold it to: every layout choice (A.5) is
  IBM's text read for VAX-11 PL/I's types, unconfirmed for good; a
  program using it compiles on no real VAX.
- The default list (A.6) is the costly part: a table of every visible
  variable per statement, and the optimizer's pessimism (A.9). Leaving
  it out would make the phase smaller (subtask 6 gone) at the price of
  IBM's most-used form for debugging (`PUT DATA;`).

**Alternatives:**

1. **As proposed**: always accepted, documented as a govax extension in
   PLI-MANUAL.md's "Differences".
2. **Behind a qualifier** (say `PLI/EXTEND=DATA`, govax's own), so the
   default compiler stays strictly VAX-11 PL/I and DATA stays LEFTOUT
   without it. VAX-11 PL/I had no `/STANDARD`-like qualifier to borrow.
3. **Accepted with an informational message** (`%PLIG-I-EXTENSION`)
   at each DATA statement, so a program's use is visible in its listing
   without being refused; `/WARNINGS=NOINFORMATIONALS` silences it.
4. **PUT DATA only**: the debugging use at a fraction of the cost (no
   NAME, DATAFIELD, scanner, or dispatch); GET DATA stays LEFTOUT.

The survey recommends **1 with 3's message**: the feature is useful,
self-contained, and additive; the message keeps the dialect's line
visible. It recommends keeping the default list. *(The review chose 1
without the message, the default lists kept; PLI-MANUAL.md's section of
govax's extensions keeps the line visible instead.)*

## A.11 New pieces

- **parse**: `DATA` and `DATA(list)` kept as an `ast.Option` like LIST's
  (`Items`, possibly none); the LEFTOUT case and its doc comment gone;
  `leftout.pli` and `statements.pli` goldens.
- **sema**: DATA in the GET and PUT option table (one of LIST, EDIT,
  DATA); A.2's item checks and restrictions; the name table (each leaf's
  full name, dimensions, and reference); A.6's default list; CondName;
  DATAFIELD; new messages (DATATYPE, DATASUBSCRIPT, DATALOCATOR,
  DATAREPEAT, DATADEFINED; no EXTENSION message, by the review).
- **ir/codegen**: PUT DATA's name calls and `CTL_DATA`; GET DATA's
  table, loop, CASEL, bounds checks, and stores; the optimizer's view
  (A.9).
- **GOVAX$PLIRTL**: `plirtl_data.mar` (`PLIG$IO_PUT_NAME`,
  `PLIG$IO_GET_NAME`, `PLIG$IO_DATA_NAME`, `PLIG$DATAFIELD`), NAME in
  `plirtl_condition.mar`'s tables and the main handler's default,
  `CTL_DATA` in `plirtl_stream.mar`; GSMATCH's minor id raised;
  `go generate ./internal/plirtl` and `TestCommittedImage`.
- **Documents**: PLI-MANUAL.md's "Data-directed input and output" in chapter
  10, marked as govax's extension, with an entry in chapter 17;
  PLI-INTERNALS.md's section 18 (the table and the dispatch, for a
  reader learning how a compiler hands names to a run-time library);
  HELP PLI's topic; PHASE-119's note.
- **Tests**: sema and IR goldens in `internal/pli/...`; GOVAX$PLIRTL's
  routines through `internal/dclcmd`'s fast path; corpus programs in
  `testdata/pli` (`data*.pli`, with `.in` for terminal input and `.out`
  expected output worked by hand from A.3–A.7, never copied from a run),
  each subtest under 30 seconds.

## A.12 The examples to hold it to

IBM's own (302–303). Their declarations mean something else in VAX-11
PL/I: a bare FIXED is IBM's FIXED DECIMAL(5) but VAX-11 PL/I's FIXED
BINARY(31) (the 1983 manual's note on %DECLARE, chapter 20), so the corpus declares
FIXED DECIMAL(5) where IBM's output's width matters, and the bare form
too, to show VAX-11 PL/I's:

- **302's GET**: `DATA(B, A, C, D)` with `A= 2.5, B= .0047, D= 125,
  Z= 'ABC';` — C unchanged, NAME for Z (DATAFIELD `Z= 'ABC'` or `Z`, by
  question 9's rule), the rest assigned.
- **302's array**: `DATA(X)` with three elements in the stream, the rest
  unchanged; an out-of-range subscript, NAME.
- **302's structure**: each of the seven data lists admitting
  `IN.PRICE.RETAIL=1.23;`.
- **303's Example 1**: `GET DATA(B)` of seven elements over two lines,
  then `PUT DATA(A)`: IBM shows `A(1)= 3 A(2)= 5 ...` typeset, which
  A.5's conversion-blanks rule writes with its declared type's blanks; the
  expected output is worked by hand from govax's rule, not IBM's
  typesetting.
- **303's Example 2**: `A.B= 2 A.C.D= 17;`.
- **Round trip**: a program's PUT DATA read back by its GET DATA, every
  type, through a file and through STRING.

## A.13 Questions for the review

1. **The fit** (A.10): add data-directed I/O as govax's one exception
   to Decision 1, bounded as A.2 says? Or one of A.10's alternatives
   (behind a qualifier; PUT DATA only; not at all)?
2. **Visibility**: an informational `%PLIG-I-EXTENSION` at each DATA
   statement (A.10's 3), or silent acceptance with only PLI-MANUAL.md's note?
3. **The default list** kept (A.6), with the optimizer's pessimism for
   blocks that use it (A.9)?
4. **NAME's ONCODE** VMS's `PLI$_NAME`, its implicit action a warning
   and on (A.7), the signal carrying the file and the field?
5. **DATAFIELD** added as a built-in, the extension's only new one (A.7)?
6. **Subscripted items in PUT DATA** (`PUT DATA(A(I))`): IBM's general
   rule (295) forbids subscripts in any DATA list, while its PUT section
   (303) is silent; recommend allowing them in PUT (written with the
   subscripts' values) and repetitive items, forbidding them in GET?
7. **UNION members** each written and admitted (A.6)?
8. **Non-computational items** an error in a list and left out of the
   default list, rather than IBM's hexadecimal form (A.2)?
9. **DATAFIELD's text**: the bad name and everything to the next
   separator after its value (`Z= 'ABC'`), or only the name (`Z`)?
   Recommend the whole assignment, so an ON-unit can report it.
10. **PUT DATA's layout** (A.5): the conversion's blanks kept, strings
    always quoted, the semicolon joined to the last item?
11. **ENDFILE** only when the file ends before a GET DATA's first name;
    an end after some assignments ends the statement (A.4)?
12. **Line ends and empty lines** are white space in GET DATA (A.3), not
    GET LIST's null record?
13. **GET STRING DATA's NAME** is ERROR with cause `PLI$_NAME` (A.4)?
14. **The subtasks** as proposed (the list above)?

## The review (2026-12-01)

The author's answers:

1. **The fit**: yes. GET DATA and PUT DATA are supported fully, the
   forms with no data list included, as an acceptable exception to
   Decision 1's rule against IBM-only features.
2. **Visibility**: no message at each use. PLI-MANUAL.md says the feature is an
   extension, in a new section, "What govax PL/I has that VAX-11 PL/I
   doesn't", with at least a bullet for GET DATA and PUT DATA, ready for
   any later extensions.
3. **The default list**: kept (answer 1), with the optimizer's
   pessimism of A.9.
4. to 5. **NAME and DATAFIELD**: as recommended.
6. **Subscripts**: allowed in PUT DATA, the element written with its
   subscripts' values; refused in GET DATA. Repetitive items in PUT
   only.
7. to 14. As recommended: UNION members each written and admitted;
   non-computational items an error in a list and left out of the
   default list; DATAFIELD the whole bad assignment; PUT DATA's layout
   of A.5; ENDFILE only before a GET DATA's first name; line ends and
   empty lines white space; GET STRING DATA's NAME as ERROR with cause
   `PLI$_NAME`; the subtasks as listed.

And on A.12: VAX-11 PL/I's default for a bare FIXED (FIXED BINARY(31))
stands, not IBM's FIXED DECIMAL(5); the corpus's expected output follows
it.
