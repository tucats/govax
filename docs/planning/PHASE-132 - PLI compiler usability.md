# Phase 132 — PL/I compiler usability: listings, checks, and the debugger

**Status:** done 2026-12-01. Subtask 1, the survey (Part A), written and
reviewed by the author on 2026-12-01; their answers follow Part A's
questions. Planned 2026-11-29. Needs Phase
128 (and runs after 131).
Part of the PL/I program laid out in `PHASE-119 - PLI support.md`
(Decisions 3, 17, 19).

## Goal

The PLI command's remaining qualifiers (the 1983 manual's 3.2 and Table
3-1) and the debugger on PL/I programs:

- **`/LIST` and `/SHOW`** (SOURCE, INCLUDE, MAP, EXPANSION, TRACE,
  STATISTICS, TERMINAL), with the preprocessor's listing controls and
  Table 3-2's notation characters; the storage map (external entries,
  variables' sizes and attributes, psects, the procedure definition map);
- **`/CROSS_REFERENCE`**, structure members listed with their structure;
- **`/CHECK`** (bounds of subscripts and SUBSTR's positions), raising
  ERROR with the manual's condition;
- **`/WARNINGS`** and **`/ERROR_LIMIT`**;
- **`/MACHINE_CODE`**: the listing shows the generated MACRO beside the
  source (our MACRO file's lines, interspersed);
- **`/OBJECT`**: runs MACRO on the file written (opt-in);
- **`/DEBUG`** and the debugger: a table of comments in the MACRO file
  (as FORTRAN's `dbgtable`) read by the debugger, so EXAMINE and DEPOSIT
  take PL/I names (structure members `A.B.C`, subscripts, based
  references through pointers, AUTOMATIC variables at a scope's frame),
  STEP goes by PL/I line, SET LANGUAGE PLI, SHOW SYMBOL;
- **traceback by PL/I line**: the module, routine (`BEGIN%n` as VAX-11
  PL/I shows it; the plan's `BEGIN$n` is the MACRO symbol, see Part A),
  and PL/I line in the dump.

## Non-goals

- Real DST records of the PL/I source (future work).
- An object writer that doesn't go through MACRO (future work; Part A's
  A.6: `/OBJECT` runs govax's MACRO in-process instead).

## What exists

- FORTRAN's listing package, `dbgtable`, `debugger/fortran.go`, the
  traceback line records (`internal/asm/fortranline.go`,
  `machine/traceline.go`) as models; the debugger's SET SCOPE.

## What must be created

- `internal/pli/listing`, the cross reference, `/CHECK`'s code,
  `/MACHINE_CODE`, the debugger's PL/I support (`debugger/pli.go`), the
  table's PL/I forms.

## What must be carried forward

- What the debugger reads is a format documented in PLI-INTERNALS.md;
  FORTRAN's and PL/I's tables share a reader where the forms agree.

## Design notes

- The listing's layout follows the User's Guide's Appendix A figures
  where they are legible, ours elsewhere (Decision 2).

## Open questions

- Whether `dbgtable` generalizes to both languages or PL/I gets its own
  (the survey decides, FORTRAN's debugger tests unchanged). *(Part A's
  Decision 7: a shared leaf for the grammar, PL/I's records its own.)*

## Where things stand

Done: every qualifier of the goal (`/LIST`, `/SHOW` and its options,
`/CROSS_REFERENCE`, `/CHECK`, `/WARNINGS`, `/ERROR_LIMIT`,
`/MACHINE_CODE`, `/OBJECT` by default, `/DEBUG`), traceback by PL/I line,
and the debugger on PL/I programs (names, types, scopes, lines, STEP,
breaks). The follow-up list:

- **The debugger** doesn't reach CONTROLLED or DEFINED variables, a
  string or array with an extent or bounds computed at block entry, or an
  array parameter with `*` bounds (the table marks them unplaced); nor a
  register value at an outer call level; DEPOSIT of a PICTURE is refused.
  *(Resolved in Phase 135, subtask 14; SET BREAK, below, is its subtask 15.)*
  `SET BREAK` by a PL/I routine's own name (`INNER`, `BEGIN%16`) under
  `SET LANGUAGE PLI` would want the routine names in the debugger's
  symbol lookup; today it is the MACRO name before `SET LANGUAGE PLI`, or
  `%LINE n`. *(Resolved in Phase 135, subtask 15.)*
- **`/CHECK`**: the optimizer keeps every check, even one it could prove
  holds (A.5 allowed removing those).
- **The listing's layout** is govax's where the User's Guide's figures
  are missing (the source listing's page, the T and E lines, the cross
  reference's), each choice noted in its subtask's entry; a VMS listing
  would settle them.
- **`/SHOW=DICTIONARY`** does nothing (no CDD), as planned.
- **Future work** (the non-goals): real DST records of the PL/I source,
  and an object writer that doesn't go through MACRO.
- **A flaky test seen in passing** (not this phase's):
  `TestLinkAgainstGovaxShareableImages` once found MAIN2.EXE's header
  differing from VMS's at 0xA8, just past the link-time bytes it masks; it
  passed on every rerun. *(Resolved in Phase 135, subtask 15: two tests
  running beside it set the build version, so the linker ID, which the
  mask covered only in part.)*

## Subtasks

From Part A's A.9, as reviewed.

1. **Survey**: the qualifiers, the listing figures, the debugger's
   commands a PL/I programmer uses. (done 2026-12-01; Part A)
2. **Lines in their routines, and traceback by PL/I line** (Decisions 1
   and 2): the code generator's line marks, the PL/I marker, MACRO's
   PL/I traceback table and names (ON-units as `BEGIN%n` too),
   `machine/traceline.go`. (done 2026-12-01)
3. **`/OBJECT` by default and `/MACRO` on request** (Decision 3):
   in-process assembly; `/DEBUG` writes the `.MAR` file too; the command,
   `govax pli`, HELP PLI, the tests and examples that expect a `.MAR`
   file; Phase 119's Decisions 3 and 17 marked. (done 2026-12-01; `/DEBUG`'s `.MAR` file comes with `/DEBUG`, subtask 9)
4. **`/LIST` and `/SHOW`**: `internal/pli/listing`, the headings, level
   and notation columns, the listing controls, INCLUDE, SOURCE, TERMINAL,
   DICTIONARY, STATISTICS; `/LIST` the default in batch. (done 2026-12-01)
5. **`/SHOW=TRACE` and `EXPANSION`**: the preprocessor's replacement lines. (done 2026-12-01)
6. **The storage map and `/CROSS_REFERENCE`** (Decision 6). (done 2026-12-01)
7. **`/CHECK`** (Decision 4; ONCODE `PLI$_SUBRANGEn`). (done 2026-12-01)
8. **`/WARNINGS`, `/ERROR_LIMIT`, `/MACHINE_CODE`.** (done 2026-12-01)
9. **`/DEBUG`'s table** (Decision 7): the shared leaf, PL/I's records,
   written under /DEBUG. (done 2026-12-01)
10. **The debugger's PL/I names and types**: EXAMINE, DEPOSIT, EVALUATE,
    paths and scopes, SET LANGUAGE PLI, SHOW SYMBOL. (done 2026-12-01)
11. **STEP, breaks, and SHOW CALLS by PL/I line**, and the debugger's
    source view. (done 2026-12-01; with subtask 10, one commit, since each
    one's tests need the other)
12. **Close-out**: PLI-MANUAL.md's chapter 16 (and 3, 13), PLI-INTERNALS.md's
    section, HELP PLI, MANUAL.md where the debugger is described. (done 2026-12-01)

## Progress log

- **2026-11-29:** Planned with Phase 119.
- **2026-12-01:** Subtask 1, the survey (Part A). Read the 1983 manual's
  3.2 and 5.1.2, the User's Guide's 2.2 and Appendix A (from the PDF: the
  OCR text of the figures is unreadable), and the VMS 5.5 Debugger
  Manual's E.10 (PL/I), which wasn't among the plan's sources. Compiled
  corpus programs to see what the MACRO file holds today. The author's
  question during the survey, whether `/OBJECT` could write the object
  directly and be the default, is answered in section A.6 and is
  question 1.
- **2026-12-01:** The author reviewed Part A and answered its questions
  (below A.10). The subtask list is A.9's.
- **2026-12-01:** Subtask 2, lines in their routines and traceback by PL/I
  line. The author allowed changes to FORTRAN's and the debugger's code
  where they tie things together.
  - **Listing numbers.** The User's Guide's Figure A-1 (note 5, and the
    A-3 page's included lines numbered 8 to 22 after a `%INCLUDE` at 7)
    numbers every line read, included ones too, in one sequence. So
    `source.Line` gains `Listing`, set by the preprocessor as it reads
    each line (`prep/input.go`'s `reach`). The MACRO file's comments, the
    traceback, and a block's name (`BEGIN$n`, `ON$n`) use it. Messages
    keep the file's own line numbers for now.
  - **`codegen/source.go`** gives each line an owner: the routine of the
    first statement, in source order, ending on or after it (ties to the
    routine written first, so a block's first line is its parent's, at
    the call). A routine writes its own lines up to the statement it has
    reached, and a repeat mark (`;   12=`) where its code is of a line it
    hasn't just shown: a block's head (before `.ENTRY`), a statement over
    several lines (its first line, after them all), an IF's test and its
    THEN action on the next line, a labeled statement (its label's line).
    A DO's step and test stay with its END line. The header's marker
    (`; TBT$ PLI: ...`) follows `.IDENT`, and its explanation is
    rewritten.
  - **`internal/dbgtable`**, Decision 7's shared leaf, begun with PL/I's
    forms: `PLIMarker`, `SourceLine`, `RepeatLine`, `PLILine`, and
    `PLIRoutine` (the last name part; `BEGIN$n` and `ON$n` as
    `BEGIN%n`). FORTRAN's forms stay in `fortran/dbgtable` until
    subtask 9 moves them; its output is unchanged.
  - **govax's MACRO**: `asm/fortranline.go` became `compilerline.go`
    (`compilerLines`, `compilerLine`, `noteCompilerLine`,
    `compilerLineRecords`), obeying either marker. Under PL/I's, the
    traceback's routine begin records are named by `PLIRoutine`, unless
    `.ENABLE DEBUG`, when the routines keep their MACRO names for the
    debugger (subtasks 10 and 11 decide what it shows) and no table of
    PL/I lines is written, as for FORTRAN.
  - **The machine** (`traceline.go`): `fortranTraceLine` became
    `compilerTraceName`, which for a module assembled `/DEBUG` from a
    PL/I MACRO file finds the PL/I line by the comments (repeat marks
    included) and renames the routine. An object assembled `/DEBUG` and
    linked without it has neither, so its rows keep the MACRO names and
    no line, as FORTRAN's keep no line.
  - **IR:** a SELECT with no WHEN true and no OTHERWISE marks its ERROR
    call with the SELECT statement's line; it had been the last WHEN's.
  - **Ours, unconfirmed** (in PLI-MANUAL.md's chapter 17): ON-units as
    `BEGIN%n` (the author's answer 2); a statement's line is the one it
    starts on, its label's; the SELECT's ERROR at the SELECT line.
  - **Tests:** `dbgtable_test.go`; `TestPLITracebackTable` (govax's
    MACRO: names, the line table with repeat marks, none without the
    marker or under `/DEBUG`); `TestPLITracebackLines` (the console: the
    usual way, `/NOOPTIMIZE`, MACRO and LINK `/DEBUG` run `/NODEBUG`, and
    a `/DEBUG` object linked plainly); `TestCompileJoined`,
    `TestCompileInclude`, and dclcmd's include tests with listing
    numbers worked by hand; the codegen and IR goldens regenerated and
    read. The corpus's 22 tracebacks now give a line, each checked by
    hand against its source, and `deeptrace` the names `B` and `A`. A new
    corpus program, `blktrace.pli` with `blktrace.inc`, has a begin
    block, an internal procedure, and an `%INCLUDE` before them, its
    output worked by hand (`BEGIN%12` at 13, `OUTER` at 12, `BLKTRACE`
    at 10). It matched the run exactly but for a `\r` that ends the traceback's
    heading line, which every corpus `.out` with a traceback has. That is
    VMS's own: the heading is one record with its own line end, as the
    VMS 7.1 logs show (`testdata/ftn86/vax/ftn86.log`,
    `testdata/tb70/vax/tb70.log`: `abs PC\r\n`, then the blank line), and
    `corevms/traceback.go` copies it on purpose. Not a deviation.
  - **Docs:** PLI-MANUAL.md's chapter 13 (the source lines, the marker, a
    traceback) and both MACRO examples' headers; chapter 17; PLI-INTERNALS
    (the driver, 9.2); the corpus README.
- **2026-12-01:** The `\r` ending the traceback's heading line, which the
  author asked to log in DEVIATIONS.md, turned out to be VMS's own (the
  VMS 7.1 logs in `testdata/ftn86/vax` and `testdata/tb70/vax` have it),
  so it isn't a deviation; subtask 2's entry now says so.
- **2026-12-01:** Subtask 3, `/OBJECT` by default and `/MACRO` on
  request (Decision 3; the author's answer 1).
  - **`dclcmd/pliobject.go`**: `assemblePLI` hands the compiler's lines
    to `asm` in memory, with the system macro library, before anything
    is written; any error or warning from it is `%PLIG-F-COMPILERBUG,
    ... (MACRO: ...)` and `CLI_PLIERRORS`, nothing written.
    `writePLIObject` writes the object through `writeObjectModule`, the
    half of MACRO's `writeObject` split out for it: language processor
    header `GOVAX PL/I V...` (VAX-11 PL/I's names its compiler), source
    header the command line, and, when `/MACRO` wrote a file, that file
    as the debugger records' source (they number its lines).
  - **The command**: `/[NO]OBJECT[=file]` (new, id 3408, the default
    on, `OBJ` in the default directory) and `/[NO]MACRO[=file]` (now
    off by default; `PLIOptions.MacroGiven`). The order: the output
    names are settled, then the compilation, the assembly, the MACRO
    file, the object. PLIERRORS now says "no object or MACRO file
    written".
  - **`govax pli`**: `--object FILE` (`-o`, which was `--macro`'s),
    `--no-object`, `--macro FILE` (always a value, as the author
    allowed) and `--no-macro`.
  - **Tests**: the corpus, the module programs, the variants, the
    stream, code, and FORTRAN-sharing tests now build with `PLI` and
    `LINK` alone, so every corpus program goes through the in-process
    assembly in both optimizer modes; `TestDispatch_pli` (the
    defaults, `/MACRO`, `/NOMACRO/NOOBJECT`, `/OBJECT=`),
    `TestPLIMacroQualifier`, `TestPLIObject` (the headers),
    `TestPLICompilerBug`, `TestPLIThenMacro` (cmd/govax), and
    `TestPLITracebackLines` gained a by-MACRO case; its `/DEBUG` cases use
    `PLI/MACRO/NOOBJECT` and `MACRO/DEBUG` until `/DEBUG` exists.
  - **Docs**: PLI-MANUAL.md (chapters 1 to 3, the examples, 13), HELP PLI (its
    overview was stale too: it still listed `/OPTIMIZE` as to come),
    MANUAL.md's PL/I section and `govax pli`, PLI-INTERNALS.md, and
    Phase 119's Decisions 3 and 17 marked.

- **2026-12-01:** Subtask 4, `/LIST` and `/SHOW`.
  - **`internal/pli/listing`**: `Make` lays out the listing from the
    preprocessor's record (lines, marks, controls), the messages, and
    each line's nesting level (`Levels`, a walk of the parser's tree).
    Heading line 1: the first external procedure's name and `%TITLE`,
    the time, `GOVAX PL/I V...`, the page; line 2: the IDENT (`V001`, or
    `OPTIONS(IDENT('...'))`'s string, `listing.Ident`) and `%SBTTL`, the
    file's revision date (`rms.Session.RevisionDate`, `pli.File.Revised`),
    its specification's last 44 characters, and its source page, counted
    by form feeds. Each line: its compilation number, level, notation,
    and text; each message's first line under its line, with a caret.
    Paging as FORTRAN's (66 lines). The layout is ours.
  - **Choices (unconfirmed; the figure is missing from the scan)**: a
    block's or group's first statement and its END are at the level of
    what they hold (so the external PROCEDURE is at 1); a line with no
    statement starting on it shows no level; a SELECT, IF, or ON adds no
    level, an ON-unit's begin block does. One notation letter per line,
    the first of `*`, `P`, `I`, `|`. A `%TITLE`/`%SBTTL` before the
    first statement heads page 1; elsewhere the next page. A form feed in
    the source starts a page and counts a source page.
  - **Messages** now carry the line's compilation number
    (`diag.Position.Listing`, set by `source.Pos.Diag`), which places
    each under its line even when an included file is read twice.
  - **`/SHOW`** (`listing.Show`, `With`): Table 3-1's options, each with a
    NO form, ALL, NONE; defaults SOURCE and TERMINAL; `/SHOW` alone is
    ALL; keywords cut short (`diag.FindKeyword`, a copy of FORTRAN's).
    The listing controls' switches narrow what `/SHOW` asks for
    (20.2.3.15's "only effective when you give the appropriate value to
    the /SHOW qualifier"). An included line is listed with SOURCE and
    INCLUDE both; a line a message is about always. MAP, TRACE, and
    EXPANSION are accepted and wait for subtasks 5 and 6; DICTIONARY does
    nothing. `/SHOW=NOTERMINAL` keeps messages off SYS$OUTPUT, with or
    without `/LIST`.
  - **STATISTICS**: each pass's elapsed time and what it made (tokens,
    statements, messages, IR routines and blocks, instructions), the
    total, the lines compiled, and the rate (`listinginput.go`).
  - **The command**: `/[NO]LIST[=file]` (id 3409) and `/SHOW` (id 3410);
    `/LIST` is the default in a batch job (`JobModeName`), as the
    author answered. The listing is written after errors too, as
    FORTRAN's; `PLISAMEFILE` now covers the listing and names the
    qualifier; `CLI_PLIKEYWORD` refuses a bad keyword. `govax pli`:
    `--list`, `--list-file`, `--show`.
  - **Tests**: `internal/pli/listing` (the heading, levels and marks,
    messages in place, the controls, %NOLIST_INCLUDE, statistics, the
    keywords), `TestPLIListing`, `TestDispatch_pli`, `TestPLICommand`.
  - **Docs**: PLI-MANUAL.md's 3, 4.9, and 16.1, HELP PLI, MANUAL.md's `govax
    pli`.
  - **Found on the way**: the merge commit before this subtask had left
    conflict markers in `internal/dclcmd/pli_test.go` (the dclcmd tests
    didn't build); resolved to the HEAD side, which puts the test's
    object beside its source.
- **2026-12-01:** Subtask 5, `/SHOW=TRACE` and `EXPANSION`
  (`listing/replacements.go`). The listing is given the parser's tokens;
  a line with a token the preprocessor made gets, under it, a `T` line per
  replacement and an `E` line. The `T` lines walk each token's `Origin`
  chain: the origins in the order met at each depth, outermost depth
  first, each as `NAME -> text`, its text being the tokens it made itself
  and, for a run made by replacing a name inside it, that name. The `E`
  line is the line's tokens as the parser reads them, joined by blanks
  (none before `,` `;` `)`, after `(`, around `.` and `->`, or before a
  `(` after a name), since the source's spacing is gone by then. A
  statement's tokens on a later line are under that line. The layout is
  ours (no figure survives). Tests: `TestReplacements`. PLI-MANUAL.md's 16.1.
- **2026-12-01:** Subtask 6, the storage map and `/CROSS_REFERENCE`.
  - **The map** (`listing/storagemap.go`, built by `pli/mapinput.go`):
    per block, Figure A-2's columns (name, storage, size in `by` or `bi`,
    line, attributes in lower case; a member indented, its attributes
    starting with its offset), then the psect synopsis, the procedure
    definition map, and the command line. Blocks are titled
    "Procedure X, on line n", "Internal procedure", "Begin block
    BEGIN%n", "ON-unit BEGIN%n", and "Declarations outside every
    procedure". Only after a compilation without errors, as FORTRAN's.
  - **Decision 6, as built**: the listing's map is made from sema's
    blocks, not from the code generator's map. The two show different
    things (the MACRO comments a name's place in the frame or a psect;
    the listing its class, size, line, and attributes), and sema has
    everything the listing needs, so the code generator's `writeMap`
    stays as it was. The psect sizes are the in-process assembly's
    (`asm.Assembler.Psects`, new): the listing is now laid out by
    `pli.Result.MakeListing(psects)` after the command assembles, and the
    synopsis is left out with `/NOOBJECT`.
  - **The cross reference**: sema notes each reference as it resolves
    it (`Symbol.Mentions`, `refs.go`): assigned while `target` resolves
    its first name (`analyzer.assigning`), used otherwise; a reference
    resolved twice at one place (a CALL's entry) noted once; a qualified
    reference also mentions the structures it names; an implicit
    variable's first use noted. Each block's names in alphabetical order,
    labels too (not built-ins), members after their structure as "member
    of S", `D` the declaration's line. A block with none has no table.
    Made after errors too.
  - **The command**: `/[NO]CROSS_REFERENCE` (id 3411), implying `/LIST`
    and `/SHOW=MAP` (Decision 9). `govax pli --cross-reference`.
  - **Choices (unconfirmed)**: the line shown is the name's own line in
    its DECLARE, not the line the DECLARE ends on as Figure A-2 has;
    size blank for a parameter, a `*` extent, or a bound computed at run
    time; entry and file constants are "constant" storage.
  - **Tests**: `TestStorageMap`, `TestCrossReference`, `TestPLIListing`'s
    `/CROSS_REFERENCE` case, `TestDispatch_pli`, `TestPLICommand`.
  - **Docs**: PLI-MANUAL.md's 3 and 16.2, HELP PLI, MANUAL.md.
- **2026-12-01:** Subtask 7, `/CHECK`.
  - **IR** (`ir/lowercheck.go`, `ir.Options.CheckBounds`): each computed
    subscript is held in a temporary and compared with its dimension's
    bounds (`When` of an `Or` of two `Cmp`s, then `PLIG$ERROR(code)`),
    in `elemMem` (now lowering each subscript once, before its two
    possible layouts), `bitElem`, and `starElem` (the bounds read from
    the descriptor, as `starBound` reads them). SUBSTR's arguments are
    lowered once by `substrArgs`, shared by character and bit strings,
    which checks `0 <= i-1 <= LENGTH(s)` and `0 <= j <= LENGTH(s)-(i-1)`;
    without `/CHECK` the code is as before (a fixed result's j still not
    computed, a VARYING one's still held).
  - **GOVAX$PLIRTL**: `PLIG$ERROR`'s codes 10 to 17 (`PLI$_SUBRANGE1`
    to `8`), 18 and 19 (`PLI$_SUBSTR2`, `SUBSTR3`), and 20
    (`PLI$_SUBRANGE`, a ninth or later subscript; VAX-11 PL/I allows
    eight dimensions, govax doesn't limit them). No new entry, so
    GSMATCH is unchanged.
  - **The command**: `/[NO]CHECK[=(ALL,NONE,[NO]BOUNDS)]` (id 3412),
    `pli.CheckKeywords`, `CLI_PLIKEYWORD` for a bad one; the MACRO
    header says when the checks are in; `govax pli --check`.
  - **Not done**: the optimizer doesn't remove a check it could prove
    holds (Part A's A.5 allowed it); REFER'd and CONTROLLED arrays'
    bounds are constants in sema's layout, so are checked as such.
  - **Tests**: the variants corpus's `checks` (built `/CHECK` and
    `/CHECK=BOUNDS/NOOPTIMIZE`), `TestCheckKeywords`, `TestPLIListing`'s
    `/CHECK=OVERFLOW`, `TestPLICommand`.
  - **Docs**: PLI-MANUAL.md's 3, 9.7, and 16.3, HELP PLI, MANUAL.md, the
    corpus README.
- **2026-12-01:** Subtask 8, `/WARNINGS`, `/ERROR_LIMIT`, `/MACHINE_CODE`.
  - **`/[NO]WARNINGS`** (id 3413): the command leaves warnings off
    SYS$OUTPUT; they still count in the summary and the status and stay
    in the listing (A.1's choice).
  - **`/[NO]ERROR_LIMIT[=n]`** (id 3414, a string the command reads):
    `diag.List.Limit`; at the limit's count of errors and warnings the
    list records `ERRLIMIT` (fatal, new) and nothing more (`Stopped`),
    and `Compile` runs no later pass (sema is skipped if the parser
    reached it; a fatal message already stops lowering). The limit is
    checked as each message is reported, so a pass runs on to its end
    but its later messages are dropped. Default 100, `/NOERROR_LIMIT`
    1000, 1 to 32767, else `CLI_PLIKEYWORD`.
  - **`/[NO]MACHINE_CODE[=AFTER|BEFORE|INTERSPERSED]`** (id 3415): the
    MACRO file's code grouped by PL/I line (`pli/machinecode.go`, by its
    source-line comments and repeat marks, `dbgtable.PLILine`; a group
    ends at a storage map, a directive other than `.ENTRY`, or an
    assignment), each line with its offset and bytes from the in-process
    assembly (`asm.Assembler.LineCode`, new, from the listing records the
    assembler keeps under `SetListing`). `MakeListing` now takes a
    `pli.Assembly` (psects and code). Interspersed: under each line;
    BEFORE and AFTER: a "MACHINE CODE" section in the file's order.
    `%NOLIST_MACHINE` hides the code of the lines after it. It implies
    `/LIST` only (not MAP: the manual says only "/MACHINE_CODE implies
    /LIST"); with `/NOOBJECT` the MACRO is still assembled for the listing.
    Bytes are shown in memory order, 8 to a line (ours; Figure A-4's
    order isn't legible).
  - **`govax pli`**: `--no-warnings`, `--error-limit`, `--machine-code`.
  - **Tests**: `TestMachineCode`, `TestErrorLimit`,
    `TestPLIMessagesQualifiers`, `TestPLICommand`.
  - **Docs**: PLI-MANUAL.md's 3 and 16.4, HELP PLI, MANUAL.md.
- **2026-12-01:** Subtask 9, `/DEBUG`'s table (Decision 7).
  - **The shared leaf** `internal/dbgtable` now holds the table's grammar
    (`table.go`: `Prefix`, `PlaceKind` and `Place`, `Bound`, their
    readers and writers) and `/DEBUG`'s keywords (`debug.go`: `Debug`,
    `With`). FORTRAN's `dbgtable` names them by type aliases and
    constants, and `fortran.Debug` is an alias (its `writeDirectives`
    method became `writeDebugDirectives`); FORTRAN's output and tests are
    unchanged. Two new kinds of place: `I` (through a register) and `B`
    (BASED, through a named pointer).
  - **PL/I's records** (`dbgtable/plitable.go`, `;DBG$ PLI ...`, which
    FORTRAN's reader passes over): R (a block's routine, PL/I name,
    parent routine, static link slot, line), V (a variable: type word,
    element size, place, bounds, strides, row-major), M (a member: path,
    bit offset, type, size, bounds and strides with the inherited
    first). The type words are listed there.
  - **The code generator** (`codegen/debugtable.go`, `codegen.Options.Debug`)
    writes each routine's part after its storage map: frame slots (`F`,
    or `P` through a parameter's or a run-time string's address),
    parameters `/OPTIMIZE`'s linkage pass moved (`A`; the pass now keeps
    them in `ir.Routine.Params`), register cells (`R`, `I`), STATIC
    symbols (`S`), BASED variables whose pointer is a name (`B`), and
    CONTROLLED and DEFINED ones unplaced (-). A run-time extent, run-time
    bounds, or `*` bounds is unplaced too (not yet). `ir.Routine.Block`
    is the sema block, for the names with no slot.
  - **The command**: `/[NO]DEBUG[=(...)]` (id 3416), the shared
    keywords; SYMBOLS writes `.ENABLE DEBUG` and the table and turns
    `/MACRO` on (answer 1a); NOTRACEBACK writes `.DISABLE TRACEBACK` and
    no `TBT$ PLI` marker. `govax pli --debug`.
  - **Tests**: `TestPLITable` (dbgtable), `TestDebugTable` (pli, both
    optimizer modes), `TestPLIDebug`, `TestPLITracebackLines`' new
    `PLI/DEBUG` case, `TestPLICommand`.
  - **Docs**: PLI-MANUAL.md's 3 and 13, HELP PLI, MANUAL.md.
- **2026-12-01:** Subtasks 10 and 11, the debugger on PL/I programs. One
  commit: the variables' tests need a break past a routine's prologue
  (11), and the lines' tests read variables (10).
  - **Names and values** (`debugger/pli.go`): the table read per module
    (`pliTables`); a bare name looked for in the block the program is in
    (from SET SCOPE's level), then each block around it, an outer
    block's frame reached through the static link's slot (or, without
    one, its nearest activation); `BLOCK\X` and `MODULE\BLOCK\X` paths
    by PL/I or MACRO name; members by any names along their path, unique
    (10.2.3); subscripts anywhere (A(2).B), ranges, a whole array in
    row-major order; `P->X`, and a BASED variable through its declared
    pointer; a parameter of `*` length by its frame copy's length.
    Shown by type (FIXED BINARY signed in decimal, FIXED DECIMAL with its
    point, strings and pictures quoted, a VARYING string at its length,
    bits as `'1010'B` from the low-order bit, a structure member by
    member); DEPOSIT by type (a decimal value scaled and packed, a bit
    string written in place); EVALUATE; a name in an expression or a
    subscript (`A(I-4)`) is its value (`compilerName`, the evaluator's
    hook, PL/I's then FORTRAN's; `subscripting`). Each FORTRAN hook
    point (EXAMINE, DEPOSIT, EVALUATE, an address, a register location,
    a condition's operand) tries PL/I's first.
  - **Language** (answer 3): modules stay MACRO, the session in hex; SET
    LANGUAGE PLI gives decimal and periods as members (`FieldDots`).
    Under PLI, `OUTER.INNER` reads as a member path, so a routine is
    broken at by its MACRO name before SET LANGUAGE PLI, or by %LINE n
    (A.7 said as much; recorded in the docs).
  - **SHOW SYMBOL** under PLI lists the tables' names first, as
    `data MODULE\BLOCK\NAME`, /ADDRESS saying where each is kept and
    /TYPE its attributes.
  - **Lines** (`debugger/plilines.go`, `machine/traceline.go`): a PL/I
    module is renumbered by its PL/I lines as a FORTRAN one is
    (`numberFortranLines` now reads `dbgtable.PLILine`, repeat marks
    included, in a file with the `TBT$ PLI` marker), and its lines' texts
    are the MACRO file's comments, every line read (`pliLines`), so %LINE
    n, SET BREAK/LINE, SHOW CALLS, TYPE, and EXAMINE/SOURCE count PL/I
    lines. A stop shows "PL/I line n: text" above the MACRO line. STEP
    goes on while the PL/I line is the one it started on; STEP/INTO lands
    on a begin block's first statement. A break at a PL/I routine stops at
    the first code of the routine not on its PROCEDURE or BEGIN line
    (`pliRoutineStart`), past its prologue.
  - **Fixed on the way**: FORTRAN's table reader took a file with only
    PL/I lines (`;DBG$ PLI`) for a FORTRAN table, so a PL/I stop said
    "FORTRAN line" and STEP followed FORTRAN's rule; it now passes PL/I's
    lines over.
  - **Not done** (A.7's list): CONTROLLED and DEFINED variables, run-time
    extents and bounds, `*`-bounds arrays (the table marks them
    unplaced); a register value in an outer call level's frame; DEPOSIT
    of a PICTURE; `SET BREAK INNER` by a PL/I routine name under PLI.
  - **Tests**: `TestPLIVariables` (both optimizer modes),
    `TestPLILinesAndSteps`, `TestPLIBreakAtLine`; FORTRAN's debugger tests
    unchanged.
  - **Docs**: PLI-MANUAL.md's 16.5 (a session run on govax) and 16.2 (SHAPES's
    source), the debugger's HELP PLI_Programs and SET LANGUAGE, MANUAL.md.
- **2026-12-01:** Subtask 12, the close-out. PLI-INTERNALS.md's section 16
  (the listing, `/CHECK`, the table, the debugger, the tests, what's
  left), its forward references to "Phase 132's listing" made present;
  PLI-MANUAL.md's chapter 3's stale "still to come" list replaced by the
  `govax pli` options, chapter 16 complete (16.1 to 16.5); HELP PLI's
  overview; PLAN.md's index row; this doc's status and "Where things
  stand". Each subtask had written its own PLI-MANUAL.md, HELP, and MANUAL.md
  parts as it went.

# Part A — the survey (2026-12-01)

## Summary

- **The manuals give the qualifiers, not the listing.** The 1983 manual's
  3.2 lists every qualifier, `/SHOW`'s options (Table 3-1), and the
  notation characters (Table 3-2). The User's Guide's Appendix A has the
  listing's figures, but the scan is missing the pages with Figure A-1
  (the source listing) and the first pages of A-2 and A-4. What's left
  shows the storage map's tail (a block's variables, the psect synopsis,
  the procedure definition map, the command line), the statistics page,
  and part of a machine code listing. Decision 2 already lets the layout
  be ours. We follow what's legible.
- **One finding changes how lines work.** The MACRO file writes each
  source line once, as a comment, where the parent routine reaches it.
  The code of a BEGIN block, an internal procedure, or an ON-unit is in
  its own routine later in the file, and that routine has no line
  comments at all (`begins.pli`: lines 14 to 26 are written at the call
  in BEGINS, and `BEGINS.BEGIN$13` has none). FORTRAN's rule, "a PC's line
  is the last source comment before it", would give every nested
  routine's code the wrong line. This affects traceback, the debugger's
  STEP, and `/MACHINE_CODE`. **The fix, subtask 2, comes first:** each
  line is written in the routine whose code it starts.
- **Traceback names differ from VMS's.** Today a traceback shows the
  MACRO routine `DEEPTRACE.B`, with no line. VAX-11 PL/I shows `B`, the
  PL/I line, and `BEGIN%n` for an unlabeled block (the 1983 manual's
  5.1.2, read from the PDF: a percent sign, which no MACRO symbol can
  hold).
- **The debugger has a manual.** The VMS 5.5 Debugger Manual's E.10 gives
  PL/I's operators, `()`, `.` and `->` in names, the data types, and
  EXAMINE's examples (a structure shown by its members, a PICTURE in
  quotation marks, `PTR->X`, decimal the default radix). The *VAX-11 PL/I
  Guide to Program Debugging* isn't to hand. Where E.10 is silent, the
  rules are ours, as FORTRAN's were.
- **`/OBJECT` as the default is practical; writing objects without
  MACRO isn't (A.6).** The code generator hands MACRO text to the writer:
  operands such as `BEGINS.S+2(FP)`, directives, and the `$DSCDEF` macro.
  An object writer working from that is an assembler, and govax already
  has one. Running `internal/asm` in-process on the generated lines gives
  `FOO.OBJ` with no `.MAR` file, as the author asked. That fits in one
  subtask.

## A.1 The qualifiers

From the 1983 manual's 3.2 (defaults as it gives them), and what govax
has:

| Qualifier | Manual | govax today | Proposed |
|---|---|---|---|
| `/[NO]CHECK[=option]` | ALL, NONE, [NO]BOUNDS; default /NOCHECK | — | as the manual (A.5) |
| `/[NO]CROSS_REFERENCE` | needs /SHOW=MAP; members listed with their structure | — | as the manual; it turns MAP on rather than refusing (ours) |
| `/[NO]DEBUG[=option]` | ALL, SYMBOLS, NOSYMBOLS, TRACEBACK, NOTRACEBACK, NONE; default TRACEBACK | — | FORTRAN's `Debug` keywords, shared (A.7) |
| `/[NO]ERROR_LIMIT[=n]` | 100; /NOERROR_LIMIT is 1000; at most 32767; errors and warnings count; fatal stops at once | — | as the manual; the limit reached is a fatal message of ours, `ERRLIMIT` |
| `/[NO]G_FLOAT` | | Phase 123 | — |
| `/[NO]LIST[=file]` | /NOLIST interactive, /LIST in batch | — | as the manual, batch included (question 4) |
| `/[NO]MACHINE_CODE[=option]` | AFTER, BEFORE, INTERSPERSED (default); implies /LIST | — | as the manual (A.6) |
| `/[NO]OBJECT[=file]` | **on** by default | — | on by default, in-process (A.6; question 1) |
| `/[NO]OPTIMIZE[=(option,...)]` | options in a User's Guide we lack | /[NO]OPTIMIZE | unchanged: no option keywords (Phase 131's question 7 left it here; no manual lists them) |
| `/SHOW[=(option,...)]` | Table 3-1, below | — | as the manual |
| `/VARIANT[=string]` | | Phase 122 | — |
| `/[NO]WARNINGS` | on; /NOWARNINGS hides warnings, not informationals | — | as the manual; hidden warnings still count in the summary and still appear in the listing (ours) |
| `/LIBRARY` | file qualifier | Phase 119 | — |
| `/[NO]MACRO[=file]` | (govax's) | always written | written only when asked (A.6; question 1) |

**`/SHOW`'s options (Table 3-1).** Defaults: SOURCE and TERMINAL on;
INCLUDE, MAP, DICTIONARY, STATISTICS, TRACE, and EXPANSION off. ALL and
NONE. Naming an option doesn't change the others. `/SHOW` needs `/LIST` to
do anything. Plan for each:

- SOURCE, INCLUDE: the source listing, and included lines in it.
- MAP: the storage map (A.3).
- TERMINAL: messages on SYS$OUTPUT. /SHOW=NOTERMINAL leaves them only in
  the listing. This one works without /LIST.
- STATISTICS: Figure A-3 is per-pass I/O, page faults, and CPU time, then
  "63 lines compiled" and a rate. Ours: each pass's time and what it made
  (tokens, statements, IR blocks, instructions), then lines compiled and
  the rate.
- DICTIONARY: accepted, does nothing (no CDD; `D` never appears).
- TRACE, EXPANSION: the preprocessor's replacements (A.2).

**Messages.** Messages from the command (a conflict, a bad keyword) follow
FORTRAN's (`CLI_FORxxx` conditions, `diag.FindKeyword`, keywords may be
cut short). `/MACHINE_CODE` and `/CROSS_REFERENCE` without `/LIST` imply
it, as the manual's example says ("/MACHINE_CODE implies /LIST"). FORTRAN
refuses `/CROSS_REFERENCE` without `/LIST`; PL/I follows its own manual.

## A.2 The source listing

**What the figures show.** Each page has a two-line heading. Line 1: the
first level-1 procedure's name, the compilation's date and time, and the
compiler's name and version, then `Page n`. Line 2: the IDENT (`V001`
unless OPTIONS(IDENT)), the source file's date and specification (at
most 44 characters), and the source page `(n)`. Then each line: its
number (counting every line read, included ones too), the nesting level
(1 for the outermost procedure, one more inside each internal procedure,
BEGIN block, and DO group), a notation column, and the text. The storage
map and statistics pages come at the end. The map ends with the command
line.

**Table 3-2's notation column.** `|` comment only, `*` not used at compile
time, `P` in a preprocessor procedure, `I` included (with
/SHOW=INCLUDE), `E` the final replacement value (/SHOW=EXPANSION), `T`
each replacement step (/SHOW=TRACE), `D` CDD text (never). The
preprocessor records `|`, `*`, `P`, and `I` already (`prep.Output.Marks`),
and the listing controls with their lines (`Output.Controls`: `%[NO]LIST_x`,
`%PAGE`, `%TITLE`, `%SBTTL`). Each token's `lex.Origin` chain holds the
replacements. Nothing yet turns that into lines for `E` and `T`.

**Proposed:**

- A package `internal/pli/listing`, plain Go like FORTRAN's, given the
  preprocessor's record, the messages, the maps, and the cross reference,
  and producing lines. It writes a listing after errors too, as FORTRAN's
  does.
- The nesting level comes from the parser's tree (each statement's block
  and DO depth), recorded per line. A line holding several statements
  shows the level of its first.
- `E` and `T` are extra lines under the line holding the use. `E` shows
  the use's final text, the tokens it became. `T` shows each step of the
  origin chain, outermost first. Their layout is ours (no figure
  survives).
- `%LIST_MACHINE`/`%NOLIST_MACHINE` turn `/MACHINE_CODE`'s code on and off
  for the lines that follow.
- `%PAGE` starts a page, and `%TITLE` and `%SBTTL` go in the heading,
  `%TITLE` on line 1 after the procedure name (ours: the figure that
  would show where they go is missing).
- Paging as FORTRAN's (66 lines, 132 columns).

## A.3 The storage map and the cross reference

**Figure A-2's map, what survives:** per block ("Begin Block on line 36"),
a table *Identifier Name / Storage / Size / Line / Attributes*: storage
class, size in `by` (bytes) or `bi` (bits), the line the DECLARE ends on,
and the attributes in lower case ("character(30), varying, unaligned").
A member's attributes start with its offset from the structure's base. Then
the **Psect Synopsis** (name, allocation, attributes), the **Procedure
Definition Map** (line, block name: `FLOWERS`, `BEGIN`, ...), and the
**Command Line**. The first page, which lists the external entry points, is
missing from the scan.

**What govax has:** the code generator already writes each routine's map
as MACRO comments (`writeMap`: name, type, place, MACRO symbol) and the
outside-every-procedure map. As with FORTRAN's Decision 12, that becomes
data that both the MACRO comments and the listing use. Sizes and offsets
come from sema's layout. Psect sizes come from the code generator's
psects. The code psect's size is known only after assembly. With
in-process assembly (A.6) it can be shown. Without it, it is left blank.

**Cross reference.** Sema records nothing today. As FORTRAN's Decision
13: `sema` notes each name's declaration, each use, and each assignment
(by line) as it resolves a reference. A structure member is listed by its
own name with "member of S" beside it (the manual: "including all members
of structures as separate entities ... also lists the name of the structure
that contains the member"). A name in a GET or PUT DATA list counts as a
reference (Phase 134's note). Builtins and preprocessor names are left out
(ours). Markers as FORTRAN's: `D` declared, `A` assigned.

## A.4 Lines, routines, and traceback

**The problem (Summary).** `codegen/source.go` writes each source line
once, in file order, when the code generator reaches it in the routine
it's writing. A nested block's statements are reached at the parent's
call, so they're written there, and their code, later in the file, comes
after no comment of its own.

**Proposed (subtask 2):**

- Each `ir.Line` writes its lines **in the routine being generated**. A
  routine's own lines are the ones whose statements it holds, so BEGIN$13
  shows lines 14 to 26 and BEGINS shows 13 (`BEGIN;`) and then 27 on.
  Comments and declarations go with the next statement in the same
  block. Lines no routine holds (a nested procedure's heading, comments
  between procedures) go with the routine that starts there.
- **A line reached again** (a rotated loop's test at the bottom, a DO's
  increment) writes a short repeat comment in the same form, the number
  and `...` with no text. The traceback and STEP readers take its
  number, and the debugger's fallback source view (which reads lines from
  the MACRO comments when the source file can't be found) keeps the first
  text it sees for each line.
- **A PL/I marker**, like FORTRAN's `TracebackMarker`, has govax's MACRO
  build the traceback line table from PL/I lines. It also has MACRO name
  the routines in the traceback records as VAX-11 PL/I does: the last
  part of the name (`B`, not `DEEPTRACE.B`), and `BEGIN%n` for
  `...BEGIN$n`. ON-units are also `BEGIN%n`, n being the ON statement's
  line (an ON-unit is a block; ours, unconfirmed). The MACRO symbols
  don't change, so EXAMINE of `DEEPTRACE.B` still works, and real MACRO
  reads the marker as a comment.
- `machine/traceline.go` and `debugger/fortranlines.go` gain the PL/I
  marker beside FORTRAN's. Both use the same line-comment form, so most
  of the code is shared.
- The golden MACRO files (`codegen/testdata`, 43 of them) change. The
  corpus outputs mustn't.

## A.5 `/CHECK`

The 1983 manual: subscripts and SUBSTR's positions. The User's Guide's
messages name the run-time conditions: `SUBRANGE` ("Subscript range check
error", "issued only if ... compiled with the /CHECK qualifier"), `SUBSTR2`,
`SUBSTR3`. PLIMSG has `PLI$_SUBRANGE`, `SUBRANGE1` to `8`, `SUBSTR2`,
`SUBSTR3` (Phase 127's probe). Table 17-1: ERROR's ONCODE is "a specific
status value associated with the error".

**Proposed:**

- **A failed check raises ERROR with ONCODE `PLI$_SUBRANGEn`**, n being the
  dimension (or `PLI$_SUBSTR2`/`SUBSTR3`), through `PLIG$ERROR`, which
  already signals ERROR with a cause. Which of SUBRANGE and SUBRANGEn VMS
  used is unknown. We choose SUBRANGEn, which says the most (ours,
  unconfirmed).
- **The check is FORTRAN's `INDEX`**, written as an IR operation (Phase 85's
  Decision 1), but faulting through a short branch to a call of
  PLIG$ERROR rather than the SS$_SUBRNG trap. The ON-unit then gets
  ONCODE as above, not SS$_SUBRNG (ours). The optimizer keeps a check
  unless it can prove it holds (Phase 85's Decision 2).
- Bounds that come from REFER, `*` parameters, and CONTROLLED variables
  are read when checked. A cross-section (`A(*,2)`) checks its fixed
  subscripts. SUBSTR checks `1 ≤ i ≤ LENGTH+1` and `0 ≤ j ≤ LENGTH−i+1`
  (Phase 124's table).
- Constant subscripts out of range stay a compile-time SUBRANGE, as now.
  Phase 134's DATA bounds stay always-on (NAME).

## A.6 `/OBJECT`, `/MACRO`, and `/MACHINE_CODE`

**The author's question: can PL/I write `.OBJ` itself, by default?**

- **The interface.** `codegen` builds each routine as `macgen.Item`s, each
  an opcode and **operands as MACRO text** (`BEGINS.S+2(FP)`,
  `G^PLIG$IO_BEGIN`, `#^X40`). Then come directives (`.PACKED`, `.ASCII`,
  `.ADDRESS`, `.PSECT`), local labels, assignments, and the `$DSCDEF`
  macro from the system library. The optimizer's instruction passes work
  on the same text.
- **A writer for objects that bypasses MACRO** would need to parse
  operands and choose their modes, size branches (several passes), lay
  out psects, resolve symbols, and write GSD, TIR relocation, and
  traceback and debug records. That is `internal/asm` and `internal/obj`
  again. Making the IR carry typed operands instead of text would mean
  rewriting the code generator and the optimizer's instruction passes,
  and FORTRAN's too, since they share `macgen`. **That is very large and
  belongs to "Future work".**
- **In-process assembly is small, and gives the same result to the user.**
  The compiler's lines go to `asm.New` and `AssembleLine`, then
  `Object(...)` and the object writer, the same path the MACRO command
  takes. The difference is that no `.MAR` file is written. `PLI FOO`
  writes `FOO.OBJ`, and `/MACRO` adds `FOO.MAR`, as the author asked.
  This is more faithful too: the 1983 manual's default is `/OBJECT`,
  which Decision 3 had made opt-in. It also gives the listing the code
  psect's size, and the machine code listing its offsets and bytes, as
  Figure A-4 has.
- **The catch: the debugger reads the MACRO file.** It reads source lines
  under `/DEBUG` (the object's line table numbers MACRO lines and names
  the MACRO file) and A.7's table of names. Choices (question 1):
  - (a) **Recommended:** `/DEBUG` with SYMBOLS also writes the `.MAR` file,
    since the object must name a file the debugger can read. Without
    SYMBOLS (the default, traceback only), nothing is written but the
    object, whose traceback records hold PL/I lines and names (A.4).
  - (b) The object names the `.PLI` file and numbers PL/I lines, and the
    table goes in the object as records of govax's own. That avoids the
    `.MAR` file but adds a record format and changes how the debugger
    finds tables. It's larger, and not needed now.
- **The invariant stays.** Decision 3's "the MACRO file assembles with
  govax's MACRO with no message" holds as before: the in-process
  assembly *is* that check, so any message it gives is a compiler bug
  (`COMPILERBUG`, fatal). The corpus tests keep assembling the text as
  they do now.
- `/NOOBJECT/NOMACRO` compiles only (the manual's "check the source
  program only for errors"). `/OBJECT=file` and `/MACRO=file` name the
  outputs.
- **Phase 119's Decision 3 and 17 and PLI-MANUAL.md's chapter 13 change**, as do
  every test and example that expects `PLI FOO` to make `FOO.MAR`. The
  `govax pli` subcommand follows the DCL command (`--macro` for the
  `.MAR` file, `--no-object`).

**`/MACHINE_CODE`.** Figure A-4 shows each statement followed by its
code: the object bytes, the offset, and the instruction in lower case.
Proposed: under each source line, the instructions its `ir.Line` starts
(A.4 places them), in source order, wherever their routine is in the
file. With in-process assembly, each instruction gets the assembler's
offset and bytes, as in the figure. AFTER and BEFORE put all the code
after or before the source. Upper case, as govax's MACRO writes it
(ours).

## A.7 `/DEBUG` and the debugger

**The table.** FORTRAN's `dbgtable` (`;DBG$ E/V/S/C/B` comment lines)
describes FORTRAN's types and places. PL/I needs more:

- **Types:** FIXED BINARY (word, longword, byte), FIXED DECIMAL(p,q)
  (packed), FLOAT (F, D, G, H), CHARACTER, CHARACTER VARYING, BIT aligned
  and unaligned (a bit offset), PICTURE (shown as text in quotation marks,
  by E.10), POINTER, OFFSET (with its area), AREA, and LABEL, ENTRY,
  FORMAT, and FILE, which can't be examined (E.10: use EVALUATE/ADDRESS).
- **Places:** static (STATIC, EXTERNAL, GLOBALDEF/REF); AUTOMATIC at a
  block's frame; an outer block's AUTOMATIC from an inner one, through the
  static link's frame slot (`$LINK`); parameters through the argument
  list, or a descriptor for `*` extents; BASED(P) through P's place;
  DEFINED (base plus offset; iSUB-defined left out, ours); CONTROLLED
  (the current generation); REFER (extents from a member).
- **Structures:** members with offsets and levels, arrays of structures,
  and subscripts in any position (`A(2).B` is `A.B(2)`).

**Open question, answered:** a shared leaf `internal/dbgtable` takes what
both use: the prefix, the line grammar, `Place`, `Bound`, and the
source-line and marker forms. `fortran/dbgtable` keeps its types and
records, and its output doesn't change byte for byte.
`internal/pli/dbgtable` (or a PL/I section of the shared leaf) adds PL/I's
records. FORTRAN's debugger tests don't change.

**`/DEBUG`'s keywords** are FORTRAN's (`fortran.Debug`), moved to the
shared leaf so both commands parse them the same way.

**The debugger (E.10 and what FORTRAN's chapter 10 has):**

- **Language.** The session starts in PLI when the main module is
  PL/I's, with radix decimal (E.10: "decimal (the default)"). FORTRAN's
  modules say MACRO, because MACRO writes the module's language. For PL/I,
  the marker could have govax's MACRO write the language code for PL/I.
  No manual here gives the DST code's value (question 3). SET LANGUAGE
  PLI uses PL/I's rules for names.
- **Names:** `X` is the current block's, then each enclosing block's by
  PL/I scope. `ROUTINE\X` and `MODULE\ROUTINE\X` are paths, as VMS's.
  `A.B.C` is a member, partially qualified where PL/I would accept it
  (ours). `A(2,3)`, `A(2).B`, `P->X`, and `X` based on its declared
  pointer. Under PLI, `.` means a member, so a MACRO symbol like
  `BEGINS.I` is reached by path (`BEGINS\I`), or by `SET LANGUAGE MACRO`.
- **EXAMINE** shows each item as its type: a structure by its members
  (E.10's `PART` example), BIT as `'1010'B`, VARYING as its current text,
  PICTURE in quotation marks, POINTER as an address. **DEPOSIT** refuses
  whole arrays, structures, labels, entries, and formats (E.10), and
  reads a value as the target's type. **EVALUATE** covers the E.10
  operators that govax's evaluator has. Decimal constants as packed (E.10)
  only where it changes a result (ours).
- **SET SCOPE n** reaches an activation of a recursive procedure, as
  FORTRAN's does. Breaks at a routine stop after its prologue (the static
  link and parameters copied). **STEP** goes by PL/I line, using A.4's
  marks, and STEP/INSTRUCTION by instruction. SHOW CALLS, %LINE, TYPE, and
  EXAMINE/SOURCE count PL/I lines.
- **SHOW SYMBOL** lists PL/I names with their attributes under /TYPE.
- Optimized code: as FORTRAN's chapter 10 (a variable kept in a register
  is read from it, from the table's register line).

## A.8 Decisions proposed

1. **Lines are written in the routine that holds their code**, with
   repeat marks for code a line reaches again (A.4). This comes before
   anything else that counts lines.
2. **Traceback names and lines as VAX-11 PL/I's**: `B`, `BEGIN%n` (ON-units
   too, ours), and the PL/I line, from a marker that govax's MACRO obeys
   and real MACRO ignores.
3. **`/OBJECT` is the default, by in-process assembly. `/MACRO` writes the
   `.MAR` file only when asked**, and so does `/DEBUG` with symbols
   (question 1). Writing objects without MACRO goes to Future work.
4. **`/CHECK` raises ERROR with ONCODE PLI$_SUBRANGEn, SUBSTR2, or
   SUBSTR3**, by an IR check operation and PLIG$ERROR.
5. **The listing is `internal/pli/listing`**, on the preprocessor's
   record, with `E` and `T` lines made from the origin chains. Its layout
   follows the legible parts of Figures A-2 to A-4.
6. **The storage map becomes data** used by both the MACRO comments and
   the listing. **The cross reference is recorded by sema.**
7. **A shared `internal/dbgtable` leaf** holds the table's grammar and
   `/DEBUG`'s keywords. PL/I's records are its own. FORTRAN's output and
   tests don't change.
8. **`/OPTIMIZE` takes no option keywords** (no manual lists them).
9. **Command conflicts are reported as FORTRAN's are**, but
   `/CROSS_REFERENCE` and `/MACHINE_CODE` imply `/LIST` and MAP, as the
   PL/I manual says.

## A.9 Proposed subtasks

These replace 2 to 8 in the list above once reviewed.

2. **Lines in their routines, and traceback by PL/I line** (Decisions 1
   and 2): the code generator's line marks, the PL/I marker, MACRO's
   PL/I traceback table and names, `machine/traceline.go`. The corpus's
   tracebacks (`deeptrace` and the others) gain lines and VMS's names.
3. **`/OBJECT` by default and `/MACRO` on request** (Decision 3):
   in-process assembly, the command, `govax pli`, HELP PLI, the tests and
   examples that expect a `.MAR` file.
4. **`/LIST` and `/SHOW`**: `internal/pli/listing`, the headings, level
   and notation columns, the listing controls, INCLUDE, SOURCE,
   TERMINAL, DICTIONARY, STATISTICS; batch's default.
5. **`/SHOW=TRACE` and `EXPANSION`**: the preprocessor's replacement
   lines.
6. **The storage map and `/CROSS_REFERENCE`** (Decision 6). (done 2026-12-01)
7. **`/CHECK`** (Decision 4).
8. **`/WARNINGS`, `/ERROR_LIMIT`, `/MACHINE_CODE`.** (done 2026-12-01)
9. **`/DEBUG`'s table** (Decision 7): the shared leaf, PL/I's records,
   written under /DEBUG. (done 2026-12-01)
10. **The debugger's PL/I names and types**: EXAMINE, DEPOSIT, EVALUATE,
    paths and scopes, SET LANGUAGE PLI, SHOW SYMBOL. (done 2026-12-01)
11. **STEP, breaks, and SHOW CALLS by PL/I line**, and the debugger's
    source view. (done 2026-12-01; with subtask 10, one commit, since each
    one's tests need the other)
12. **Close-out**: PLI-MANUAL.md's chapter 16 (and 3, 13), PLI-INTERNALS.md's
    section, HELP PLI, MANUAL.md where the debugger is described.

## A.10 Questions for the review

1. **`/OBJECT` by default** (A.6): in-process assembly, `FOO.OBJ` by
   default and `FOO.MAR` only with `/MACRO`; a direct object writer goes
   to Future work as very large. And under `/DEBUG` with symbols, is the
   `.MAR` file written too (a, recommended), or should the object carry
   the table itself (b)?
2. **Traceback names** (A.4): `B` rather than `DEEPTRACE.B`, `BEGIN%n` for
   begin blocks, and `BEGIN%n` for ON-units too? The manual names only
   blocks and GET/PUT. Our GET and PUT aren't blocks, so they never
   appear.
3. **The debugger's language** (A.7): should PL/I modules say PLI (so the
   session starts in PLI, decimal), with MACRO writing a DST language
   code that no manual here confirms? Or should they stay MACRO like
   FORTRAN's, with the user typing SET LANGUAGE PLI?
4. **`/LIST` in batch** (A.1): the manual's default. FORTRAN's command
   doesn't have it. Adopt it for PLI?
5. **`/CHECK`'s ONCODE**: `PLI$_SUBRANGEn` by dimension, or plain
   `PLI$_SUBRANGE`?

## The author's answers (2026-12-01)

1. **`/OBJECT` by default**, by in-process assembly; `FOO.MAR` only with
   `/MACRO`, and also whenever `/DEBUG` is given (choice a), since the
   debugger reads it. A direct object writer goes to Future work.
2. **Traceback names** as proposed: `B`, `BEGIN%n` for begin blocks, and
   ON-units shown as begin blocks too, `BEGIN%n` at the ON statement's
   line.
3. **The debugger's language follows FORTRAN's model**: PL/I modules say
   MACRO, and the session starts in MACRO's radix. `SET LANGUAGE PLI`
   gives PL/I's names and decimal radix. A.7's first bullet is
   superseded.
4. **`/LIST` is the default in batch**, as the manual says.
5. **`/CHECK`'s ONCODE is `PLI$_SUBRANGEn`**, n the dimension, for the
   detail it gives (`PLI$_SUBSTR2`, `SUBSTR3` for SUBSTR).
