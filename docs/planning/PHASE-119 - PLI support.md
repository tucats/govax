# Phase 119 — PL/I: the plan, the decisions, and the groundwork

**Status:** done (2026-11-30); "Where things stand", before the progress
log, is the follow-up list. Subtask 1 (this plan: Part A, the
survey; Part B, the decisions; Part C, the phases, with a skeletal doc
for each of Phases 120 to 134) is done: the author reviewed it the same
day and answered questions 2, 3, 5, and 6 ("The review", at the end);
the decisions and later phases' docs follow the answers. Questions 1, 4,
7, and 8 weren't raised in the review and stand as proposed unless the
author says otherwise. Subtask 2 (the compiler's skeleton and the PLI
command) is done (2026-11-30), and so are subtask 3 (the source pass,
2026-11-30) and subtask 4 (the run-time library's pipeline and the
built-in images, 2026-11-30) and subtask 5 (`tools/testtimes`,
2026-11-30) and subtask 6 (the close-out, 2026-11-30). Phase 120 is
next. The run-time library,
first named PLIGRTL, is GOVAX$PLIRTL since 2026-11-30 (the author's
direction; "The review").

govax has one high-level language compiler, FORTRAN (Phases 74–115). It
reads VAX FORTRAN and Fortran 90/95 and writes an annotated MACRO-32
file, which govax's own MACRO assembles and LINK links against FTNRTL.EXE,
a run-time library written in MACRO-32. This program adds a second
compiler, built the same way: a **PL/I compiler** for the language of
DIGITAL's VAX-11 PL/I. It is invoked by the `PLI` DCL command, reads a
`.PLI` source file from the host or from a Files-11 volume, and writes a
**MACRO-32 source file**. MACRO assembles that file, and LINK links it
against **GOVAX$PLIRTL.EXE**, a shareable image of PL/I run-time routines that
we write in MACRO-32 ourselves. It serves the role VMS's PLIRTL.EXE does,
and its `GOVAX$` prefix says it is govax's own: a different image from
PLIRTL, with its own entry names (`PLIG$`), so a govax system can hold
both. RUN then runs the program:

```
$ PLI METRIC               ! METRIC.PLI -> METRIC.MAR
$ MACRO METRIC             ! METRIC.MAR -> METRIC.OBJ
$ LINK METRIC              ! METRIC.OBJ + GOVAX$PLIRTL.EXE, LIBRTL, MTHRTL -> METRIC.EXE
$ RUN METRIC
```

**Fidelity means what it meant for FORTRAN** (PHASE-74's Decision 2).
The goal is to compile and run PL/I programs correctly. Matching
DIGITAL's compiler's object code, listings, or messages is **not** a
goal, and govax has no VAX-11 PL/I compiler to compare with. The
manuals set the target in three ways:

- the **language** to accept (VAX-11 PL/I's syntax and meaning);
- the **run-time behavior** a program can observe (values, conversions,
  stream I/O layouts, ON conditions and ONCODE values, file behavior);
- how a PL/I program **calls VMS**: system services, RTL routines,
  argument-passing mechanisms, condition handling, and global symbols.

A second goal is **teaching**, as for FORTRAN. The compiler's Go code is
written for someone who has never written a compiler or never met the
VAX: each pass explains what it does and why, and the MACRO it writes
explains itself, with the PL/I source as comments line by line. A new
document, `docs/PLI-INTERNALS.md`, grows phase by phase into a guided tour
of the compiler and GOVAX$PLIRTL. A new user's manual, `docs/PLI-MANUAL.md`, is the
user's side; MANUAL.md gets a short section that points to it.

## Sources

- ***Programming in VAX-11 PL/I*** (AA-L057B-TE, November 1983; OCR text
  `~/Documents/Technical Doc/VMS/Programming_in_VAX-11_PLI_1983.txt` beside
  its PDF). An informal guide with reference sections for VAX-11 PL/I
  V2: program structure (chapter 7, with Table 7-2, every statement, and
  Table 7-3, every attribute), data types (8, with Table 8-1's implied
  attributes and Table 8-4's picture characters), storage classes (9),
  arrays and structures (10), declarations and scope (11), expressions
  and conversions (12 and Appendix A), procedures and argument passing
  (13), control (14), ON conditions (15, Table 15-1), files (16, with the
  ENVIRONMENT options of Table 16-4), stream I/O (17, Table 17-1's format
  items), record I/O (18), built-in functions (19, Table 19-1), the
  preprocessor (20, Tables 20-1 and 20-2), and system services (Appendix
  B). **This is the main language reference.**
- ***VAX-11 PL/I User's Guide*** (AA-H951A-TE, August 1980, V1.0 on VMS
  V2.0; OCR text `VAX-11_PL1_Users_Manual_1980.txt`). The compiler and
  the VMS environment: the PLI command and INCLUDE libraries (chapter 2),
  the ENVIRONMENT options in full (6), files and RMS (9 to 13: sequential,
  relative, and indexed files, sharing and locking), procedure calling
  and non-PL/I procedures (14), global symbols (15), status values (16),
  condition handling and its relation to VMS handlers (17, with Table
  17-1, ONCODE's values, and the ONARGSLIST layout), storage and program
  sections (18), and the messages (Appendix B). Where it and the 1983
  manual differ, the 1983 manual is the later version and wins.
- ***IBM Enterprise PL/I for z/OS Language Reference*** (V5.3, 2019;
  `IBM_PL1_Language_Standard.txt`). Used **only** to settle a rule the VAX
  manuals leave ambiguous or incomplete (Decision 1). It describes a far
  larger language; nothing in it is a requirement unless the VAX manuals
  name the feature. Each use is cited in the phase doc where it settled
  something.
- **The VAX-11 PL/I Encyclopedic Reference is not in the folder.** It is
  the language's full definition. Where the plan needs a rule only it
  would give, the phase marks the choice unconfirmed and collects it in
  PLI-MANUAL.md's "Differences from VAX-11 PL/I".
- **The calling standard** (*OpenVMS Calling Standard*, VAX chapter), the
  **RTL manuals** (LIB$, MTH$, OTS$, STR$), the **System Services
  Reference Manual** and VSI's text, the ***VAX MACRO and Instruction Set
  Reference Manual***, and for files the ***RMS Reference Manual*** and the
  ***Guide to OpenVMS File Applications***, as for FORTRAN.

The clean-room rules (CLAUDE.md) apply as before. The compiler and
GOVAX$PLIRTL are written from the manuals above. VMS's PLIRTL.EXE is neither
used nor studied: GOVAX$PLIRTL is our own design, its entries whatever the
compiler's design needs (the review's answer 3: no reverse engineering of
PLIRTL's interfaces, not even as a black box). VMS's message file `SYS$MESSAGE:PLIMSG.EXE`, on
the local VMS 7.1 system disk, gives PL/I's condition values through
`$GETMSG` on the simh VAX (Decision 16's probe); its texts aren't copied.
The definitions a PL/I program INCLUDEs come from govax's own `vmsdef`
tables (Decision 18), never from VMS's PLISYSDEF.TLB, which isn't on the
local disk anyway (it came with the compiler kit).

# Part A — the survey

## What a compiler does, briefly

The passes are FORTRAN's (PHASE-74's Part A, and FORTRAN-INTERNALS.md),
with one more at the front, PL/I's **preprocessor**:

```
 METRIC.PLI
     |
     v
 source text ----- lines, comments (/* */), string constants that
     |             span lines, %INCLUDE of files and text modules
     v
 preprocessor ---- %DECLARE, %assignments, %IF, %DO, %GOTO,
     |             %PROCEDURE, %REPLACE, %ACTIVATE: compile-time
     |             statements run, replacements made     -> program text
     v
 lexer ----------- free-form tokens; keywords aren't reserved, so a
     |             statement is classified by its shape  -> tokens
     v
 parser ---------- statements, nested blocks, attribute lists,
     |             expressions by precedence             -> syntax tree
     v
 semantic analysis  block structure and scope, the default and
     |             contextual declaration rules, attribute sets made
     |             complete (Table 8-1), derived types of every
     |             operation, conversions, storage layout -> typed program
     v
 lowering -------- blocks to routines with static links, conversions
     |             and string moves made explicit, I/O and ON-units
     |             to run-time calls                      -> IR (basic blocks)
     v
 optimizer ------- optional, later (Phase 131)            -> better IR
     v
 code generator -- VAX instructions, packed decimal and bit-field
     |             instructions, the calling standard    -> MACRO-32 text
     v
 METRIC.MAR  --MACRO-->  METRIC.OBJ  --LINK (GOVAX$PLIRTL, LIBRTL, MTHRTL)-->  METRIC.EXE
```

The VAX was designed with languages like PL/I and COBOL in mind, and the
back end leans on that: packed decimal arithmetic (`ADDP4`, `MULP`,
`DIVP`, `CVTLP`, `CVTPT`, `CVTTP`), `EDITPC` for pictures, the bit-field
instructions (`EXTV`, `INSV`, `FFS`) for unaligned bit strings, and the
character instructions for strings (`MOVC5`, `CMPC5`, `LOCC`, `SPANC`,
`MATCHC`, `MOVTC`). govax's CPU has every one of them (Phase 35, and
`TestEveryInstructionImplemented`).

## What govax already has

Everything the FORTRAN program built that isn't FORTRAN's own:

- **MACRO-32 and LINK** (`internal/asm`, `internal/link`): the language,
  macros, psects, listings, traceback and debugger records; images and
  shareable images with transfer vectors and GSMATCH; overlaid psects,
  which PL/I's EXTERNAL variables use as FORTRAN's COMMON blocks do.
- **A run-time library pipeline**: FTNRTL (`internal/ftnrtl`) is MACRO
  sources built into a committed, embedded shareable image by govax's own
  MACRO and LINK (`go generate`, `TestCommittedImage`), found by RUN and
  LINK as the locator's last place (`rms.ImageLocator`'s `Builtin`,
  `dclcmd`'s `ftnrtlSource`), placed on the system volume with its
  sources and BUILDFTN.COM (Phase 87). GOVAX$PLIRTL follows it exactly; the
  locator's single built-in image becomes a list (Decision 14).
- **LIBRTL, MTHRTL, OTS$, STR$, CVT$** in Go (`internal/librtl`,
  `internal/mthrtl`): every MTH$ function PL/I's mathematical built-ins
  need, in every floating format; OTS$'s conversions both ways
  (`OTS$CVT_T_x`, `OTS$$CVT_x_T_R8`); LIB$GET_VM and the zones (PL/I's
  ALLOCATE and AREAs); LIB$SIGNAL, LIB$STOP, LIB$ESTABLISH, LIB$MATCH_COND
  (ON-units); LIB$DATE_TIME and `$NUMTIM` (DATE, TIME).
- **The VAX's arithmetic in Go** (`internal/vaxfloat`): every floating
  format, exact values and the CPU's rounding, for folding constants. The
  CPU's packed decimal code (`internal/cpu/decimal*.go`, `editpc.go`) is
  exported to Go where LIBRTL needed it; constant folding of FIXED
  DECIMAL can use the same rules.
- **RMS** with sequential, relative, and **indexed** files (Phase 88), FAB,
  RAB, NAM, and XAB blocks, record locking and sharing, block I/O, RFAs,
  `$DISPLAY`; and the File Applications guide's rules. PL/I's record I/O
  and its seventy-odd ENVIRONMENT options are, in the User's Guide's own
  Appendix C, a mapping onto these.
- **Condition handling** as VMS does it (Phase 70 and the Internals book):
  frame handlers at `0(FP)`, signal and mechanism arrays, `$UNWIND`,
  unwinding through frames, exit handlers, traceback. PL/I's ON-units are
  built on it (Decision 11).
- **Text libraries and HELP** (`internal/lbr`, `internal/help`): LIBRARY/TEXT
  and INCLUDE from a module, as FORTRAN's `INCLUDE '(module)'`; HELP
  libraries built from `.HLP` sources.
- **VMS's definitions** (`internal/vmsdef`): every symbolic constant and
  message, from which FORTRAN's definition modules are generated
  (`internal/fortran/sysdef`). PL/I's are generated the same way.
- **The FORTRAN compiler** (`internal/fortran`, about 120,000 lines with
  tests): not reusable as a whole (its front end is FORTRAN's), but its
  design, its MACRO writer (`codegen.Writer`: columns, the 132-character
  limit), its instruction list and the code-level passes over it
  (`codegen.Code`, `opt/peephole.go`, `opt/branches.go`: branch lengths
  that MACRO checks but doesn't fix), its listing layout, and its `/DEBUG`
  table of comments read by the debugger (`dbgtable`) are all models,
  and some are shared outright (Decision 4).
- **Test machinery**: `internal/testproc` (tests in child processes,
  `Parallel`, `Shared`), the corpus runners (`runFortranCorpus`'s shards of
  16 programs), the oracle style of the VMS rounds (`testdata/ftn86`,
  `testdata/f90r`), and `testdata/fcalc`'s scripts, which the milestone's
  port is held to.
- **The simh VAX** with VMS 7.1: it has `SYS$LIBRARY:PLIRTL.EXE` and
  `SYS$MESSAGE:PLIMSG.EXE` (found 2026-11-29 on `testdata/disks/rq0-ra92.dsk`,
  in `[VMS$COMMON.SYSLIB]` and `[VMS$COMMON.SYSMSG]`) but no PL/I
  compiler and no PLISYSDEF.TLB.

## What govax lacks

- **A PL/I front end**: all of it. PL/I's syntax is unlike FORTRAN's:
  free form, nested blocks, attribute lists in any order, factored
  declarations, contextual and implicit declaration, and a compile-time
  preprocessor that is a small language of its own.
- **Data types FORTRAN never needed**: FIXED DECIMAL (packed decimal,
  with PL/I's precision and scale rules for every operation), FIXED BINARY
  with a scale factor, BIT strings (unaligned, any length), CHARACTER
  VARYING, PICTURE, POINTER and OFFSET, AREA, LABEL, ENTRY, and FILE
  values.
- **A run-time library**: GOVAX$PLIRTL, all of it: stream I/O (LIST and EDIT,
  print files, pages and lines), record I/O, the file control block and
  ENVIRONMENT, conversions between strings and every arithmetic type,
  ON-unit dispatch, non-local GOTO, AREA management, CONTROLLED stacks.
- **PL/I's condition values and messages**: `vmsdef` has no `PLI$_`
  values. Decision 16's probe captures them from PLIMSG.EXE on the simh
  VAX; the texts are ours.
- **Several built-in images**: the locator knows one built-in image
  (FTNRTL). GOVAX$PLIRTL and the milestone's image need it to be a table.
- **Sharing between compilers**: the MACRO writer and instruction list
  live in `internal/fortran/codegen`, which a second compiler shouldn't
  import (Decision 4).

## The language: VAX-11 PL/I

VAX-11 PL/I is the **ANSI PL/I General-Purpose Subset** ("Subset G",
X3.74) with DIGITAL's extensions. The 1983 manual's compiler announces
itself as `%PLIG-` ("the VAX-11 PL/I Subset G compiler"), and warns when
a program uses something that belongs to full PL/I rather than the
subset. Grouped by how much work each is:

- **Program structure**: external procedures, internal procedures, BEGIN
  blocks, nesting and scope; `OPTIONS(MAIN)`; ENTRY statements; all
  procedures recursive (RECURSIVE is accepted and ignored); free-form
  source, `/* */` comments, `%INCLUDE`.
- **Statements** (Table 7-2): assignment (multiple targets), null,
  ALLOCATE, BEGIN, CALL, CLOSE, DECLARE, DELETE, DO (simple, WHILE, UNTIL,
  controlled with TO/BY/REPEAT, lists of specifications), END, ENTRY,
  FORMAT, FREE, GET, GOTO, IF/THEN/ELSE, LEAVE, ON, OPEN, PROCEDURE, PUT,
  READ, RETURN, REVERT, REWRITE, SELECT/WHEN/OTHERWISE, SIGNAL, STOP,
  WRITE.
- **Attributes** (Table 7-3): computational types FIXED and FLOAT, BINARY
  and DECIMAL with precision and scale, PICTURE, CHARACTER [VARYING], BIT
  [ALIGNED]; POINTER, OFFSET, AREA, LABEL, ENTRY [RETURNS] [OPTIONS], FILE
  with its description attributes; storage classes AUTOMATIC, STATIC,
  BASED, CONTROLLED, DEFINED [POSITION], parameter; INTERNAL, EXTERNAL,
  GLOBALDEF, GLOBALREF, READONLY, VALUE; dimension, INITIAL, LIKE, REFER,
  UNION, ANY, BUILTIN, VARIABLE.
- **Expressions**: the operators of Table 12-1 and their precedence
  (Table 12-2), PL/I's derived precision and scale for each operation,
  and the conversion rules of Appendix A between every pair of types;
  pseudovariables (SUBSTR, UNSPEC, STRING, ONSOURCE-like ones as the
  manual lists them).
- **Built-in functions** (Table 19-1): arithmetic (ABS, ADD, CEIL, DIVIDE,
  FLOOR, MAX, MIN, MOD, MULTIPLY, ROUND, SIGN, TRUNC), mathematical (ACOS
  to TANH, in radians and degrees), string (BOOL, COLLATE, COPY, HIGH,
  INDEX, LENGTH, LOW, SEARCH, STRING, SUBSTR, TRANSLATE, TRIM, VERIFY),
  conversion (BINARY, BIT, BYTE, CHARACTER, DECIMAL, FIXED, FLOAT, RANK,
  UNSPEC), condition (ONARGSLIST, ONCODE, ONFILE, ONKEY), array
  (DIMENSION, HBOUND, LBOUND), storage (ADDR, ALLOCATION, INT, NULL,
  OFFSET, POINTER, POSINT, SIZE), time (DATE, TIME), file (LINENO,
  PAGENO), and DESCRIPTOR, VALID; built-in subroutines RESIGNAL, DISPLAY,
  EXTEND, FLUSH, NEXT_VOLUME, REWIND, SPACEBLOCK.
- **Conditions** (Table 15-1): ANYCONDITION, ENDFILE, ENDPAGE, ERROR,
  FINISH, FIXEDOVERFLOW, KEY, OVERFLOW, UNDEFINEDFILE, UNDERFLOW,
  VAXCONDITION(value), ZERODIVIDE; ON, REVERT, SIGNAL; the default
  handling of a main procedure.
- **Stream I/O**: GET and PUT with LIST, EDIT, SKIP, LINE, PAGE, and
  STRING; the format items of Table 17-1 (A, B and B1 to B4, COLUMN, E,
  F, LINE, P, PAGE, R, SKIP, TAB, X); FORMAT statements; print files,
  pages and lines.
- **Record I/O and files**: OPEN with every file description attribute
  and TITLE, CLOSE; READ, WRITE, REWRITE, DELETE with INTO, FROM, SET,
  KEY, KEYTO; SEQUENTIAL, DIRECT, KEYED access to sequential, relative,
  and indexed files; the ENVIRONMENT options (User's Guide chapter 6);
  the file-handling built-in subroutines.
- **The preprocessor** (chapter 20): `%DECLARE`, `%assignment`, `%IF`,
  `%DO`, `%END`, `%GOTO`, `%PROCEDURE`, `%RETURN`, `%REPLACE`, `%ACTIVATE`,
  `%DEACTIVATE`, `%INCLUDE`, `%ERROR`, `%WARN`, `%INFORM`, `%FATAL`, the
  listing controls (`%[NO]LIST_...`, `%PAGE`, `%TITLE`, `%SBTTL`), and the
  preprocessor built-ins of Table 20-2 (with VARIANT, the `/VARIANT`
  qualifier's value).
- **Left out** (Decision 1): `%DICTIONARY` (the Common Data Dictionary,
  as FORTRAN's DICTIONARY), the SORT procedures' convenience (callable if
  govax ever has SORT), DECnet task-to-task files (a file name with a node
  opens as RMS would, and fails), and every full-PL/I feature the VAX
  manuals don't name: COMPLEX data, multitasking, CHECK, SIZE,
  STRINGRANGE, SUBSCRIPTRANGE and CONDITION conditions, PUT DATA, DEFAULT
  statements, array expressions beyond what the manual shows, and the
  IBM manual's hundreds of built-ins. *(GET DATA and PUT DATA are
  the exception, a govax extension, added 2026-12-01 and accepted at its
  review the same day. Resolved in Phase 134: done 2026-12-02, with the
  NAME condition and DATAFIELD, and listed in PLI-MANUAL.md's chapter 19.)*

Two consequences for the milestone: VAX-11 PL/I has **no COMPLEX type**,
so the PL/I calculator carries complex values as structures of two FLOAT
BINARY(53) members with procedures for their arithmetic; and it has
**no modules**, so the calculator's sixteen Fortran 90 modules become
external procedures and `%INCLUDE` files of declarations (Phase 133).

# Part B — decisions (proposed 2026-11-29, for review)

**Decision 1 — the dialect is VAX-11 PL/I** as *Programming in VAX-11
PL/I* (1983) describes it, with the 1980 User's Guide for the compiler
and VMS environment; where they differ, 1983 wins. The IBM manual settles
only what both leave ambiguous or incomplete, and never adds a feature.
A feature the compiler doesn't support yet is a compile-time error
(`%PLIG-E-NOTIMPL`, naming it), never silently wrong code; a feature left
out for good (`%DICTIONARY`, full PL/I) is an error that says so.
*(Note, 2026-12-01: at the author's request, Phase 134 plans one
exception, data-directed GET and PUT, taken from IBM's PL/I as a govax
extension; its survey, A.2, says how the exception is bounded. The
author accepted it at the phase's review: PLI-MANUAL.md lists such extensions
in a section of their own. Done 2026-12-02: PLI-MANUAL.md's chapter 19, "What
govax PL/I has that VAX-11 PL/I doesn't", is that section, with
data-directed I/O its first entry.)*

**Decision 2 — what "correct" means.** Faithful to the manuals' language
rules (scope, declaration defaults, derived precision and scale,
conversions, DO iteration, storage), to the run-time behavior they
document (LIST and EDIT layouts, print files, the condition rules and
ONCODE values, file attributes and ENVIRONMENT), and to the VAX calling
standard. Free to differ: object code, optimizations, psect contents
beyond what the manuals name, the compiler's messages and listing
layout, and GOVAX$PLIRTL's internals and entry points. Where the manuals are
silent, a phase makes a choice and records it; PLI-MANUAL.md collects them as
"Differences from VAX-11 PL/I". `docs/DEVIATIONS.md` stays for ISA and VMS
fidelity issues.

**Decision 3 — the compiler writes MACRO-32 source, and only that**, as
FORTRAN does. The `.MAR` file must assemble with govax's MACRO with no
message (an invariant every test checks), and should with VMS's MACRO
(the VMS round, Phase 137). One source file (or `+` concatenation) makes
one `.MAR` file and one object module, named for the first external
procedure; each procedure and BEGIN block is a routine in it. `/OBJECT`
(Phase 132) runs MACRO for the user, opt-in, as FORTRAN's does.
*(Changed in Phase 132, its Decision 3: `/OBJECT` is the default, as
VAX-11 PL/I's, the compiler's MACRO assembled by govax's MACRO in the
same command; the `.MAR` file is written only with `/MACRO`. The
invariant stands: that assembly gives no message, or it is a
COMPILERBUG.)*

**Decision 4 — the compiler is pure Go, in `internal/pli` and its
subpackages**, one per pass, each with a `doc.go` that teaches it:

| Package | Pass |
|---|---|
| `internal/pli` | the driver: `Compile(Options, Files) Result`, the pass order, the outputs |
| `internal/pli/diag` | messages: `%PLIG-s-IDENT, text`, the line and a pointer to the column |
| `internal/pli/source` | source text: lines, comments, string constants across lines, `%INCLUDE` |
| `internal/pli/prep` | the preprocessor (Phase 122; Phases 119–121 pass text through, with `%INCLUDE` and `%REPLACE`) |
| `internal/pli/lex` | tokens |
| `internal/pli/ast` | the syntax tree |
| `internal/pli/parse` | the parser |
| `internal/pli/sema` | blocks and scope, declarations, attribute sets, types, conversions, storage |
| `internal/pli/ir` | the intermediate representation and the lowering into it |
| `internal/pli/opt` | the optimizer (Phase 131) |
| `internal/pli/codegen` | instruction selection, registers, the MACRO it writes |
| `internal/pli/sysdef` | govax's definition modules for `%INCLUDE` (Phase 130) |

PL/I gets **its own IR and code generator**, not FORTRAN's: packed
decimal, bit strings, varying strings, nested blocks with static links,
and ON-units would each change FORTRAN's IR for no gain to FORTRAN, and
`TestNoF90Unchanged`'s lesson is that a language's compiler is safest
when another's changes can't reach it. What is **shared**, because it
knows nothing of either language, moves out of `internal/fortran` into a
new package, `internal/macgen`: the MACRO writer (`Writer`), the
instruction list (`Code`, `Bound`, `Check`), and the passes over it
(peephole and branch lengths). FORTRAN's golden `.mar` files are the move's
test: byte for byte unchanged (Phase 120's subtask 2). *Accepted by
the author (the review's answer 2), knowing that FORTRAN must then be
retested whenever `macgen` changes: every subtask that touches `macgen`
runs FORTRAN's codegen goldens and corpus, and each PL/I phase's
close-out runs FORTRAN's whole suite.* The compiler
imports `macgen`, `vaxfloat`, `vmsdef`, and `lbr`, and nothing of the
machine, the console, or RMS; it reads files through an interface the PLI
command supplies, so it is tested on in-memory sources.
`internal/dclcmd/pli.go` is the command.

**Decision 5 — the preprocessor is a pass of its own, between the
source and the lexer.** PL/I's `%` statements are a language (variables,
expressions, IF, DO, GOTO, procedures) that rewrites the program's text
before the compiler proper sees it. Done as a separate pass over tokens,
it produces the text the lexer reads, with each token's origin (file,
line, column, and whether a replacement produced it) kept for messages
and listings. Until Phase 122 the pass handles only `%INCLUDE`,
`%REPLACE`, and the listing controls; any other `%` statement is NOTIMPL.

**Decision 6 — keywords aren't reserved; statements are classified by
shape.** `IF IF = THEN THEN THEN = ELSE; ELSE ELSE = IF;` is legal PL/I.
The parser decides a statement's kind from its first tokens: a label
prefix (`name:`), then an assignment (a reference followed by `=` or `,`
at the outer level) before a keyword statement. Keywords are matched as
identifiers in context, with their abbreviations (`DCL`, `PROC`, `BIN`,
`DEC`, `CHAR`, `PTR`, ...). The parser is hand-written recursive descent
with precedence climbing for expressions (Table 12-2: `**` and prefix
operators, `*` `/`, infix `+` `-`, `||`, comparisons, `&`, `|`), and its
doc comment explains the classification with these examples.

**Decision 7 — semantic analysis completes every declaration and types
every operation.**

- **Blocks and scope**: each PROCEDURE and BEGIN block is a scope;
  a name's declaration is found in the innermost containing block;
  undeclared names are declared contextually (a name used as a label, a
  file, an entry, or in BASED's pointer) or implicitly, with Subset G's
  warning (the manual's 3.4: "undeclared variables ... belong to full
  PL/I"). *(Narrowed by Phase 121's review: only the 1983 manual's
  contextual declarations, labels, entry constants, SYSIN and SYSPRINT,
  and built-ins; a BASED pointer and an entry used without declaration
  are not.)*
- **Attribute sets are made complete** by Table 8-1's defaults (FIXED is
  BINARY(31,0), DECIMAL is FIXED(10,0), FLOAT is BINARY(24), ...),
  conflicts are errors, and factored declarations and LIKE are expanded.
- **Every operation's result type** follows PL/I's rules (12.4.1): the
  common base and scale of mixed operands, the derived precision of
  `+ - * /` on FIXED values, the conversions of Appendix A, and the
  operator's family (arithmetic, string, bit, comparison).
- **Constant expressions** fold with `vaxfloat` for FLOAT and exact
  decimal arithmetic for FIXED, giving bit for bit what the CPU computes.
- **Storage**: each block's AUTOMATIC frame layout, STATIC layout, BASED
  and structure member offsets with VAX-11 PL/I's alignment rules
  (unaligned BIT, ALIGNED, CHARACTER, VARYING's word), and EXTERNAL
  variables as psects.

**Decision 8 — the IR is typed expression trees in basic blocks**, as
FORTRAN's, with PL/I's own operations: decimal arithmetic with a
precision and scale, bit-string operations (extract, insert, logical
operations over any length), string moves with padding or truncation,
varying-string length updates, conversions as explicit nodes, calls of
GOVAX$PLIRTL routines, and the block structure made explicit (a frame per
block, a static link per nested block). Lowering makes the implicit
explicit (dummy arguments, conversions, string temporaries); the code
generator picks the VAX's instructions. Branches are the generator's job
(MACRO doesn't lengthen them), done by `macgen`'s branch pass.

**Decision 9 — storage follows PL/I, not FORTRAN.** AUTOMATIC is the
default, so every block activation has its own variables in its stack
frame and every procedure is recursive and reentrant, as the manual says
of VAX-11 PL/I. STATIC INTERNAL variables live in a writable psect;
STATIC EXTERNAL variables are each an overlaid psect named for the
variable (as FORTRAN COMMON blocks are, so PL/I and FORTRAN can share
them: the User's Guide's 18.1.3); GLOBALDEF and GLOBALREF are global
symbols; BASED storage is wherever a pointer says; CONTROLLED storage is a
stack of generations kept by GOVAX$PLIRTL. The psects:

| Psect | Holds | Attributes |
|---|---|---|
| `$CODE` | instructions | PIC, SHR, EXE, NOWRT |
| `$PDATA` | constants, descriptors, formats, READONLY STATIC | PIC, SHR, NOEXE, NOWRT |
| `$DATA` | STATIC INTERNAL variables | PIC, NOSHR, NOEXE, WRT |
| `name` (each STATIC EXTERNAL) | the variable | OVR, GBL, SHR, WRT, LONG |

The User's Guide's 18.1.2 names VAX-11 PL/I's own psects; Phase 121's
survey reads it and adopts its names where they matter to a program
(sharing with FORTRAN and MACRO), our names elsewhere.

**Names** in the `.MAR` file: an external procedure's entry is its name,
a global symbol; a nested block's routine is `outer.inner` (a BEGIN block
`outer.BEGIN$n`, as VAX-11 PL/I's traceback shows "BEGIN$n", n its line);
storage of STATIC variables is `block.name`; AUTOMATIC variables are
offsets from FP, named in the storage map comment and in `/DEBUG`'s
table. PL/I names hold `_` and `$` and no periods, so `block.name` never
collides with a user's name. Names past MACRO's 31 characters get a
numbered form, as FORTRAN's do.

**Decision 10 — the VAX calling standard, and PL/I's argument rules.**

- Every procedure and BEGIN block is a `.ENTRY` routine called by CALLS
  or CALLG. Its entry mask sets IV and DV, so integer and decimal
  overflow trap and FIXEDOVERFLOW can be raised (Table 17-1 gives its
  ONCODE as `SS$_INTOVF` or `SS$_DECOVF`).
- **A nested block receives its parent's frame pointer (its static
  link) in R1**, set by the caller before the CALLS, and saves it in its
  own frame; a reference to an outer block's AUTOMATIC variable walks the
  links. External procedures have none, so their argument lists are
  exactly the calling standard's. An ENTRY or LABEL value of a nested
  block is two longwords, the address and the frame. (How an internal
  procedure passed to non-PL/I code gets its link, a thunk or a refusal,
  is Phase 125's question.)
- **PL/I to PL/I**: arguments by reference. An argument whose type
  doesn't match the parameter's (or an expression, or a constant) is
  passed as a dummy argument, a temporary of the parameter's type. A
  parameter with `*` extents (`CHARACTER(*)`, `(*)` bounds) receives a
  descriptor (class S, VS, or A), so its length and bounds are known.
- *The author accepted the static link in R1 (the review's answer 5):
  the VAX calling standard comes first, so PL/I calls FORTRAN and is
  called by it, which is tested along the way (Phase 125's subtask 9,
  Phase 130's subtask 6), not only at the end.*
- **To non-PL/I procedures**: `VALUE` and `REFERENCE` in parameter
  descriptors, the `DESCRIPTOR` built-in, `ANY`, `OPTIONS(VARIABLE)`,
  and omitted trailing arguments, as the User's Guide's chapter 14 and the
  1983 manual's 13.2.2 describe; so system services, LIB$ routines, and
  FORTRAN and MACRO routines are callable, and PL/I procedures are usable
  as callbacks, AST routines, and handlers.
- **Function values** come back in R0 (to 32 bits), R0:R1 (64 bits), or,
  for strings, structures, and H_floating, through a hidden first
  argument (a descriptor for a string); a main procedure with
  `RETURNS(FIXED BINARY(31))` returns its status in R0, others return
  `SS$_NORMAL`.

**Decision 11 — ON-units are VMS condition handlers through GOVAX$PLIRTL.**

- A block that executes ON statements has, in its frame, a small
  **ON-unit table** (a cell per condition it names, with the file or
  condition value, the ON-unit's address, and the establishing frame),
  and its entry code puts GOVAX$PLIRTL's handler, `PLIG$HANDLER`, at `0(FP)`.
  ON fills a cell, REVERT empties it, and leaving the block drops them.
- When VMS calls the handler with a condition, it maps the condition to
  PL/I's (`SS$_INTOVF` and `SS$_DECOVF` to FIXEDOVERFLOW, `SS$_FLTDIV` and
  `SS$_INTDIV` to ZERODIVIDE, `PLI$_ENDFILE` to ENDFILE for its file, any
  value to VAXCONDITION(value), ...), finds the cell (or ANYCONDITION's,
  or ERROR's), and calls the ON-unit, compiled as a nested block of the
  establishing block, with ONCODE, ONFILE, ONKEY, and ONARGSLIST
  available from the signal it is handling.
- An ON-unit that ends normally continues the program where the manual
  says each condition continues; one that does a **GOTO out of itself**
  (or out of any nested block) is a **non-local GOTO**: GOVAX$PLIRTL's
  `PLIG$GOTO` unwinds to the target's frame with `$UNWIND` and jumps to
  the label, so handlers and FINISH-like cleanup in the frames passed
  run as VMS runs them.
- SIGNAL is LIB$SIGNAL of the condition's value; RESIGNAL makes the
  handler return `SS$_RESIGNAL`; a main procedure's default handling (an
  ERROR ON-unit's search, then FINISH, then VMS's catch-all) is in
  GOVAX$PLIRTL, established by the main procedure's entry code; FINISH is also
  signaled at STOP and at the main procedure's RETURN.

**Decision 12 — the run-time interface is a call per I/O step, with
descriptors**, as FORTRAN's Decision 12. A GET or PUT becomes a *begin*
call naming the file (or STRING), the form (LIST or EDIT), and the
statement's options (SKIP, PAGE, LINE); an *item* call per data item
with a VMS descriptor of its type (packed decimal, bit string, and
varying string descriptors included) and, for EDIT, its format item; and
an *end* call. Formats are compiled into a table of format items in
`$PDATA` (their widths may be expressions, so an item's numbers can be
run-time values the compiled code supplies). Record I/O statements are a
call each, with a control block. A file is a **file control block**
(FCB) that GOVAX$PLIRTL owns: a FILE constant is a cell in the program holding
the FCB's address, made by GOVAX$PLIRTL at the first OPEN (explicit or
implicit) from a static file description the compiler writes (name,
attributes, ENVIRONMENT options, TITLE).

**Decision 13 — GOVAX$PLIRTL is MACRO-32 we write, built by govax's own MACRO
and LINK, and always available**, exactly as FTNRTL (PHASE-74's Decision
13):

- **Where:** `internal/plirtl`: the MACRO sources (`mar/plirtl_*.mar`, a
  module per subject: the vector, control and STOP, conditions and
  ON-units, non-local GOTO, storage and AREAs, conversions, stream
  output, stream input, format items, print files, record I/O, files and
  ENVIRONMENT, built-in subroutines), the options file, and the committed
  `plirtl.exe`, embedded (`go:embed`). `go generate ./internal/plirtl`
  (`mkplirtl`) rebuilds it with `internal/asm` and `internal/link`;
  `TestCommittedImage` checks a fresh build against it.
- **Found:** last, after a logical name, `SYS$SHARE:`, and the host
  library directory, so `DEFINE GOVAX$PLIRTL` to one's own build takes
  precedence; LINK resolves `PLIG$` names from it with no options file.
  On the system volume: `SYS$SHARE:GOVAX$PLIRTL.EXE`, its sources in
  `SYS$SOURCES`'s tree with `BUILDPLIRTL.COM`, refreshed as FTNRTL's are.
- **A transfer vector** with fixed offsets and `GSMATCH=LEQUAL`, the minor
  id raised with each new entry.
- **Names:** entries are `PLIG$...` (never VMS PLIRTL's `PLI$`, so the two
  images can't collide); condition values are VMS's `PLI$_` values
  (Decision 16).
- **What it uses:** RMS directly, LIBRTL (LIB$GET_VM, LIB$SIGNAL,
  LIB$STOP, OTS$ conversions, LIB$DATE_TIME), MTHRTL, and system services;
  its writable data in NOSHR psects.
- **Its comments** follow the teaching standard.

**Decision 14 — the image locator and LINK learn several built-in
images.** `rms.ImageLocator`'s `Builtin` and LINK's `ftnrtlSource` become
a table of built-in images (name, bytes, symbol source, the prefix LINK
asks it about), FTNRTL its first row and GOVAX$PLIRTL its second (Phase 119's
subtask 4); the milestone's image is a built-in program, not a library
(Decision 21).

**Decision 15 — floating point and decimal.** FLOAT BINARY(p) is
F_floating to p = 24, D_floating to 53 (G_floating under `/G_FLOAT`), and
H_floating to 113; FLOAT DECIMAL(p) likewise by decimal digits, by the
manual's Table 8-3 (Phase 123 confirms every boundary). *(Changed by Phase 123's review: Table 8-3's note 2 allows H only under
`/G_FLOAT`; without it FLOAT BINARY stops at 53 and DECIMAL at 15, a
larger precision the warning FLOATPREC.)* FIXED DECIMAL(p,q)
is packed decimal of p digits (p ≤ 31); FIXED BINARY(p,q) a byte, word,
or longword by p (p ≤ 31), with q fractional bits. Constants are converted
at compile time and written in hex or as packed bytes (`.PACKED` where
MACRO allows it), with the source's spelling in a comment.

**Decision 16 — PL/I's condition values are VMS's; the texts are ours.**
A probe on the simh VAX (Phase 127's subtask 2) reads PLIMSG.EXE through
`$GETMSG` for every message number of the PLI facility, recording each
value and identification (`PLI$_ENDFILE`, `PLI$_ERROR`, `PLI$_CNVERR`,
...), which go into `vmsdef` as data. govax's message texts for them are
written by us (`vmsdef/plimessages.go`), as FOR's were. So ONCODE, a
program's tests of `PLI$_` values, `$GETMSG`, and traceback all agree with
VMS, and `%PLI-F-ERROR, PL/I ERROR condition` reads as on VMS. The
compiler's messages are `%PLIG-s-ident` (VAX-11 PL/I's own facility name,
and govax's "G" as well), with identifications and texts of our own.

**Decision 17 — the PLI command.** `PLI file[,...]` compiles each file
to a `.MAR` named for the source, written where MACRO's `/OBJECT` writes
its file; `file+file` compiles the concatenation; `file/LIBRARY` is a
text library for `%INCLUDE`. Default type `.PLI`. Each qualifier of the
1983 manual's 3.2 arrives with the phase that needs it:

| Qualifier | Phase |
|---|---|
| `/MACRO[=file]`, `/NOMACRO` (check only), `/LIBRARY` | 119 |
| `/[NO]G_FLOAT` | 123 |
| `/VARIANT[=string]` | 122 |
| `/[NO]OPTIMIZE` | 131 |
| `/[NO]LIST`, `/SHOW`, `/[NO]CROSS_REFERENCE`, `/[NO]CHECK`, `/[NO]WARNINGS`, `/ERROR_LIMIT`, `/[NO]DEBUG`, `/[NO]MACHINE_CODE`, `/[NO]OBJECT` (runs MACRO; off by default) | 132 |

`$STATUS` is the worst message's severity, and no `.MAR` file is written
after an error. *(Changed in Phase 132: `PLI file` writes the object
by default and the `.MAR` file only with `/MACRO`; `/NOMACRO` is the
default, and `/NOOBJECT` without `/MACRO` is check only. Nothing is
written after an error.)* `govax pli` is the one-shot form. `HELP PLI` documents the
command (PHASE-90's Decision 10 tests hold every qualifier to a help
line).

**Decision 18 — `%INCLUDE` and the system definitions.** `%INCLUDE
'file'` (or `%INCLUDE file;`) reads a file, default type `.PLI`, relative
to the including file. `%INCLUDE module;` reads a text library's module:
those named with `/LIBRARY`, then `PLI$LIBRARY`, then
`SYS$LIBRARY:PLISYSDEF.TLB` if there is one, and last govax's own modules,
generated in Go from `vmsdef` (`internal/pli/sysdef`): `$SSDEF`, `$RMSDEF`,
`$IODEF`, `$JPIDEF`, `$DVIDEF`, `$SYIDEF`, `$LNMDEF`, `$PSLDEF`, `$STSDEF`,
`$DSCDEF`, PL/I's own `$PLIDEF` (the `PLI$_` values), the
`PLI_FILE_DISPLAY` structure DISPLAY fills, and one module per system
service and common RTL routine declaring it as an ENTRY with its
parameter descriptors (the User's Guide's 15.3 and the 1983 manual's
Appendix B), so `%INCLUDE SYS$ASSIGN;` works as on VMS.

**Decision 19 — diagnostics.** As FORTRAN's: a message names the file,
line, and column, quotes the line, and points at the column; the compiler
goes on after an error where it can; NOTIMPL names the feature:

```
%PLIG-E-UNDECLARED, the name COUNTR is used but never declared
  at line 14 of DUA1:[WORK]METRIC.PLI;1
        COUNTR = COUNTR + 1;
        ^
```

The 1983 manual's compiler also ends with `%PLIG-I-SUMMARY, Completed
with n error(s), n warning(s), n informational message(s)`; ours does.

**Decision 20 — testing, and the 30-second rule.**

- **Each pass is unit-tested in its own package** (`internal/pli/...`),
  with golden dumps of tokens, trees, symbol tables, storage maps, IR,
  and code. These tests never start a machine, so they are fast and run
  in parallel by default.
- **The corpus**, `testdata/pli/`: each `name.pli` with its expected
  `name.out` (and `name.in`), worked by hand from the manuals; compiled,
  assembled, linked, and run on govax by `TestPLIPrograms` in
  `internal/console`. Every phase adds programs for what it built, and
  every program stays. Every `.MAR` must assemble without a message.
- **Parallel and short**: every top-level test starts with `t.Parallel()`
  or isolates itself (`testproc.Isolate`); a corpus runs as subtests in
  shards (`testproc.Parallel`) sized so that **no single subtest runs
  longer than 30 seconds** on the development machine, each mode
  (optimized or not, paging on or off) its own subtest. A small tool,
  `tools/testtimes` (Phase 119's subtask 5), reads `go test -json` and
  lists every test over a limit; each phase's close-out runs it on the
  PL/I tests and splits any test over 30 seconds.
- **GOVAX$PLIRTL's routines** are also tested directly from MACRO programs, as
  FTNRTL's are.
- **On VMS** (Phase 137): VMS's MACRO and LINK build GOVAX$PLIRTL and every
  corpus program from govax's `.MAR` files on the simh VAX and run them;
  their output must be govax's. There's no PL/I compiler there to compare
  with, so this checks our code on a real VAX, not our reading of PL/I.

**Decision 21 — the milestone is the calculator, rewritten in PL/I.**
fcalc (Phase 111, about 11,000 lines of Fortran 90 in 16 modules) is
rewritten as a PL/I program of the same commands and output, called
**PCALC** (the review's question 6). Its sources ship on the system
volume beside fcalc's, its image is `SYS$SYSTEM:PCALC.EXE`, SYLOGIN
defines `PCALC`, and `HELP PCALC` describes it. It is held to
`testdata/fcalc`'s scripts: for every feature the two share, PCALC's
output is FCALC's, line for line, or the difference is listed and
explained (complex values computed by procedures rather than intrinsic
arithmetic may differ in a last digit; such lines are compared by value).
*The name accepted by the author (the review's answer 6).* **The same
scripts drive both** where that's practical: fcalc's tests are input files
(`testdata/fcalc/name.in`, typed at the prompt) and DCL procedures that
name the image through a symbol (`fcalc = "$" + f$parse("FCALC.EXE")`), so
the harness runs each with PCALC in FCALC's place, and the procedures take
the image from a logical name (`CALC$IMAGE`, FCALC.EXE when undefined)
rather than spelling it. Only where a script can't be shared (output that
names the program, `fcalc>` and `%FCALC-`, compared with the name mapped;
HELP's topic) does PCALC get a clone of its own (Phase 133).

**Decision 22 — what the program finds missing elsewhere, it fixes**,
as PHASE-74's Decision 21: bugs in MACRO, LINK, RMS, the CPU, the
services, or LIBRTL found along the way are fixed in the subtask that
found them, with a test, logged in the phase doc (and DEVIATIONS.md for
fidelity issues). Nothing in the FORTRAN compiler changes behavior because
of this program; a FORTRAN golden file changing is a failure.

**Decision 23 — the code and the documents teach.**

- each compiler package's `doc.go` is a short tutorial on its pass, with
  a worked example from PL/I to its output;
- comments explain PL/I's peculiarities where the code handles them
  (unreserved keywords, contextual declaration, derived precision,
  conversions between strings and numbers, ON-units, static links) and
  the VAX's where the generator uses them (packed decimal, EDITPC,
  unaligned bit fields, frames);
- `docs/PLI-INTERNALS.md` is the guided tour, a section per phase;
  `docs/PLI-MANUAL.md` the user's manual; MANUAL.md has a short section pointing
  to PLI-MANUAL.md. Every example in PLI-MANUAL.md is run on govax.

## A sketch of the generated MACRO

For this program:

```pli
SQUARES: PROCEDURE OPTIONS(MAIN);
    DECLARE I FIXED BINARY(31);
    DO I = 1 TO 5;
        PUT SKIP LIST(I, I*I);
    END;
END SQUARES;
```

the `.MAR` file would look roughly like this (Phase 120 settles the
details):

```
        .TITLE  SQUARES
        .IDENT  /01/
;
; Compiled by govax PL/I V1.0-nnn on 29-NOV-2026 14:05:11.20
; from DUA1:[WORK]SQUARES.PLI;1
;
; Storage map for SQUARES
;   I        FIXED BINARY(31)   AUTOMATIC   -4(FP)
;
        .PSECT  $PDATA,PIC,CON,REL,LCL,SHR,NOEXE,RD,NOWRT,LONG
SQUARES.$K1:    ...                     ; PUT SKIP LIST's control block:
                                        ; the file (SYSPRINT), LIST, SKIP(1)

        .PSECT  $CODE,PIC,CON,REL,LCL,SHR,EXE,RD,NOWRT,LONG
;      1  SQUARES: PROCEDURE OPTIONS(MAIN);
        .ENTRY  SQUARES,^M<IV,DV>       ; the main procedure
        MOVAB   G^PLIG$MAIN_HANDLER,(FP); PL/I's default condition handling
        SUBL2   #8,SP                   ; the frame: I and a temporary
;      2      DECLARE I FIXED BINARY(31);
;      3      DO I = 1 TO 5;
        MOVL    #1,-4(FP)               ; I = 1
SQUARES.$1:                             ; the loop's test
        CMPL    -4(FP),#5               ; I > 5?
        BLEQ    SQUARES.$2
        BRW     SQUARES.$3              ; done
SQUARES.$2:
;      4          PUT SKIP LIST(I, I*I);
        PUSHAB  SQUARES.$K1             ; PUT SKIP LIST to SYSPRINT
        CALLS   #1,G^PLIG$PUT_BEGIN
        ...                             ; an item call for I, one for I*I
        CALLS   #0,G^PLIG$PUT_END
;      5      END;
        INCL    -4(FP)                  ; I = I + 1
        BRW     SQUARES.$1
SQUARES.$3:
;      6  END SQUARES;
        PUSHL   #0                      ; FINISH, then the status
        CALLS   #1,G^PLIG$MAIN_RETURN
        RET
        .END    SQUARES
```

# Part C — the phases

| Phase | Subject | Builds on |
|---|---|---|
| **119** | The plan (this doc); the PLI command and the compiler's skeleton; source text and `%INCLUDE`; GOVAX$PLIRTL's pipeline and the locator's built-in images; `tools/testtimes`; the documents begun | — |
| **120** | First light: every pass for a small subset (a main procedure, FIXED BINARY and CHARACTER, assignment, arithmetic, IF, DO, PUT LIST to SYSPRINT), `internal/macgen` shared with FORTRAN, the end-to-end harness | 119 |
| **121** | The whole front end: every statement parsed; blocks and scope, the declaration rules, attribute sets, factored declarations, arrays, structures and LIKE, INITIAL, `%REPLACE`; storage layout of every class | 120 |
| **122** | The preprocessor: compile-time variables, expressions, `%IF`, `%DO`, `%GOTO`, `%PROCEDURE`, `%ACTIVATE`, the diagnostics statements, listing controls, `/VARIANT`, `%INCLUDE` of text library modules | 121 |
| **123** | Arithmetic: FIXED BINARY with scale, FIXED DECIMAL, FLOAT BINARY and DECIMAL in every format, derived precision and scale, conversions among them, the arithmetic and mathematical built-ins | 121 |
| **124** | Strings, bits, and pictures: CHARACTER and VARYING, BIT and ALIGNED, PICTURE and EDITPC, conversions between strings and numbers (Appendix A), the string and conversion built-ins, pseudovariables | 123 |
| **125** | Control flow and procedures: every DO form, SELECT, LEAVE, GOTO and label values, BEGIN blocks, internal procedures and static links, recursion, parameters, dummy arguments, `*` extents, RETURNS, ENTRY, entry values, calls to non-PL/I procedures | 124 |
| **126** | Storage classes and based data: BASED and POINTER, ALLOCATE and FREE, AREA and OFFSET, CONTROLLED, DEFINED and POSITION, REFER, UNION, EXTERNAL, GLOBALDEF/GLOBALREF, READONLY, VALUE, the storage built-ins | 125 |
| **127** | Conditions: ON, REVERT, SIGNAL, every condition, ON-units through GOVAX$PLIRTL, non-local GOTO and unwinding, ONCODE and its siblings, RESIGNAL, the main procedure's default handling and FINISH; the PLIMSG probe | 125 |
| **128** | Stream I/O: files and their attributes, OPEN and CLOSE, SYSIN and SYSPRINT, GET and PUT LIST, EDIT with every format item, FORMAT, STRING, print files (pages, lines, ENDPAGE, LINENO, PAGENO), ENDFILE and UNDEFINEDFILE | 124, 127 |
| **129** | Record I/O and files: READ, WRITE, REWRITE, DELETE, KEY and KEYTO, SEQUENTIAL, DIRECT, and KEYED access to sequential, relative, and indexed files, the ENVIRONMENT options, the file-handling built-in subroutines, KEY, sharing and locking | 128 |
| **130** | PL/I and VMS: govax's definition modules, system services and RTL routines, global symbols, status values, PL/I procedures as handlers, ASTs, and callbacks, exit handlers, interoperation with FORTRAN and MACRO | 126, 129 |
| **131** | The optimizer, `/OPTIMIZE` | 130 |
| **132** | Compiler usability: listings, the map, cross references, `/CHECK`, `/WARNINGS`, `/ERROR_LIMIT`, `/MACHINE_CODE`, `/OBJECT`, `/DEBUG` and the debugger on PL/I programs, traceback by PL/I line | 128 |
| **133** | The milestone: PCALC, fcalc rewritten in PL/I, held to fcalc's scripts and shipped | all of 120–132 |
| **134** | GET DATA and PUT DATA, data-directed stream I/O from IBM's PL/I, a govax extension (added 2026-12-01; see Decision 1's note; done 2026-12-02) | 128, 133 |
| **135** | The errata: every NOTIMPL and deferred item of Phases 119 to 134, the probes still to run on the simh VAX, and the extensions to VAX-11 PL/I chosen from IBM's PL/I (added 2026-12-02) | 134 |
| **136** | COMPLEX data, FLOAT and FIXED, F to H, from IBM's PL/I, a govax extension (added 2026-12-02) | 135 |
| **137** | The close-out and the VMS round: GOVAX$PLIRTL and the corpus built and run by VMS's MACRO and LINK, PLI-MANUAL.md and PLI-INTERNALS.md finished, the program's follow-up list (Phase 135, then 136, until 2026-12-02) | 136 |

Each later phase has a skeletal planning doc of its own, with its goal,
non-goals, what exists, what must be created, what it carries forward,
design notes, open questions, and provisional subtasks. The survey that
starts each phase may change them, as each FORTRAN phase's did.

- [PHASE-120 - PLI first light](PHASE-120%20-%20PLI%20first%20light.md)
- [PHASE-121 - PLI front end](PHASE-121%20-%20PLI%20front%20end.md)
- [PHASE-122 - PLI preprocessor](PHASE-122%20-%20PLI%20preprocessor.md)
- [PHASE-123 - PLI arithmetic](PHASE-123%20-%20PLI%20arithmetic.md)
- [PHASE-124 - PLI strings bits and pictures](PHASE-124%20-%20PLI%20strings%20bits%20and%20pictures.md)
- [PHASE-125 - PLI control flow and procedures](PHASE-125%20-%20PLI%20control%20flow%20and%20procedures.md)
- [PHASE-126 - PLI storage classes and based data](PHASE-126%20-%20PLI%20storage%20classes%20and%20based%20data.md)
- [PHASE-127 - PLI conditions](PHASE-127%20-%20PLI%20conditions.md)
- [PHASE-128 - PLI stream IO](PHASE-128%20-%20PLI%20stream%20IO.md)
- [PHASE-129 - PLI record IO and files](PHASE-129%20-%20PLI%20record%20IO%20and%20files.md)
- [PHASE-130 - PLI and VMS](PHASE-130%20-%20PLI%20and%20VMS.md)
- [PHASE-131 - PLI optimizer](PHASE-131%20-%20PLI%20optimizer.md)
- [PHASE-132 - PLI compiler usability](PHASE-132%20-%20PLI%20compiler%20usability.md)
- [PHASE-133 - PLI milestone](PHASE-133%20-%20PLI%20milestone.md)
- [PHASE-134 - PLI GET and PUT DATA](PHASE-134%20-%20PLI%20GET%20and%20PUT%20DATA.md) (added 2026-12-01)
- [PHASE-135 - Errata](PHASE-135%20-%20Errata.md) (added 2026-12-02)
- [PHASE-136 - PLI COMPLEX](PHASE-136%20-%20PLI%20COMPLEX.md) (added 2026-12-02)
- [PHASE-137 - PLI close-out](PHASE-137%20-%20PLI%20close-out.md) (Phase 134 until 2026-12-01, Phase 135 and 136 on 2026-12-02)

Each subtask is one commit with its tests, sized as the FORTRAN
program's were, and the work stops for review after each. govax works
after every subtask: a PL/I feature not yet built is a compile-time
NOTIMPL, and nothing else in govax changes behavior.

## Phase 119 — groundwork subtasks (this phase)

1. **The survey and plan** (done 2026-11-29; this doc, the skeletal docs
   of Phases 120 to 134, PLAN.md's rows and section, CLAUDE.md's overview,
   `docs/PLI-MANUAL.md` and `docs/PLI-INTERNALS.md` begun, MANUAL.md's pointer),
   reviewed by the author the same day.
2. **The compiler's skeleton and the PLI command** (done 2026-11-30): the driver
   (`internal/pli`: `Options`, `Compile`, `Result`), `diag` with
   `%PLIG-` messages and the closing SUMMARY, the PLI verb in
   `console.dcl` with `/MACRO`, `/NOMACRO`, and `/LIBRARY`,
   `dclcmd.Context.PLI` reading sources from the host or a volume and
   writing the `.MAR` file, `+` concatenation, `govax pli`, `HELP PLI`.
   The compiler at this stage writes a header, each source line as a
   comment, and `.END`: an empty module that MACRO assembles cleanly.
   Tests in `internal/pli` (in memory) and `internal/dclcmd` (host and
   volume files).
3. **Source text** (done 2026-11-30) (`internal/pli/source`): lines into a text stream with
   positions, `/* */` comments (across lines, never nested), string
   constants with doubled apostrophes across lines, the margins question
   (VAX-11 PL/I reads every column; the survey confirms), tabs, form
   feeds, and `%INCLUDE 'file';` and `%INCLUDE file;` of files (nested,
   with a depth limit, relative to the including file, default `.PLI`),
   each character's file, line, and column kept for messages and the
   `.MAR` comments.
4. **GOVAX$PLIRTL's pipeline and the built-in images** (done 2026-11-30) (`internal/plirtl`):
   the package, its first module (a version routine and `PLIG$STOP`), the
   transfer vector, `mkplirtl`, the embedded image and
   `TestCommittedImage`; Decision 14's table of built-in images in the
   locator and LINK, FTNRTL moved onto it unchanged; the system volume's
   `SYS$SHARE:GOVAX$PLIRTL.EXE`, its sources, and `BUILDPLIRTL.COM` (the
   manifest refreshed). A MACRO program calls GOVAX$PLIRTL, links with no
   options file, and runs, in both paging modes; FTNRTL's tests pass
   unchanged.
5. **`tools/testtimes`** (done 2026-11-30): reads `go test -json` output and lists tests
   (and subtests) over a limit, slowest first, with a `-fail` mode for a
   close-out's check; documented in the README of `tools/` and used on
   the PL/I packages from here on.
6. **Close-out** (done 2026-11-30): CLAUDE.md's package descriptions (`internal/pli`,
   `internal/plirtl`), HELP PLI, PLI-MANUAL.md's chapter skeleton with the
   PLI command, PLI-INTERNALS.md's first sections (the passes, the
   preprocessor's place, the source pass), PLAN.md.

## Future work (not planned)

- An object file writer, so PL/I needn't go through MACRO.
- Real VMS debugger records (DST) of the PL/I source; Phase 132 uses the
  FORTRAN way, a table of comments the govax debugger reads.
- Full PL/I beyond Subset G and DIGITAL's extensions; COMPLEX data.
- `%DICTIONARY` and the CDD; SORT callable interface; DECnet task-to-task
  files.
- A PLIRTL-compatible library, so images VMS's PL/I compiler made run
  without VMS's PLIRTL.EXE.

## Questions for the review

1. **The dialect.** VAX-11 PL/I as the 1983 *Programming in VAX-11 PL/I*
   describes it, the 1980 User's Guide for the compiler and VMS side, the
   IBM manual only to settle ambiguity (Decision 1). Agreed?
2. **Sharing with FORTRAN.** PL/I gets its own IR and code generator; the
   MACRO writer, instruction list, and code-level passes move from
   `internal/fortran` to a shared `internal/macgen`, FORTRAN's output
   unchanged byte for byte (Decision 4). Or should PL/I copy them and
   leave FORTRAN's code untouched?
3. **PLIRTL as a black box.** The plan doesn't use VMS's PLIRTL.EXE at
   all. FORRTL was called from MACRO probes to settle FTNRTL's behavior
   (PHASE-80); PLIRTL's entry points aren't documented, so the same is
   much harder here. Confirm that PLIRTL is off the table, and that the
   PLIMSG probe (condition values only, Decision 16) is welcome.
4. **Names.** `PLI` (the command), `%PLIG-` (the compiler's messages, as
   VAX-11 PL/I's), `PLIG$` (GOVAX$PLIRTL's entries), `PLI$_` (VMS's condition
   values), `internal/pli`, `internal/plirtl`, `internal/macgen`.
5. **The static link in R1** (Decision 10), keeping external argument
   lists standard, with the question of internal procedures passed to
   non-PL/I code left to Phase 125's survey. Acceptable?
6. **The milestone's name.** PCALC (`SYS$SYSTEM:PCALC.EXE`, `HELP
   PCALC`), shipped beside FCALC (Decision 21)? And should the PL/I
   version keep fcalc's command language exactly, so the same scripts
   drive both?
7. **`/OPTIMIZE` as the default** once the corpus passes both ways, as
   FORTRAN's became (Phase 131)?
8. **The 30-second rule** (Decision 20): enforced by `tools/testtimes` at
   each close-out rather than by a failing test, since a busy machine can
   slow any test. Agreed?

## The review (2026-11-29)

The author's answers, numbered by the questions above; the decisions and
the later phases' docs have been changed to follow them.

2. **Sharing with FORTRAN.** **Answer** Create the common MACRO writer,
   knowing FORTRAN must be retested periodically (Decision 4's note).
3. **PLIRTL.** **Answer** PLIRTL is more opaque, larger, and more complex;
   don't reverse-engineer its interfaces. GOVAX$PLIRTL starts from scratch, its
   entries what the compiler's design needs. PLIMSG's values are wanted
   (Decision 16; Phase 127's probe).
5. **The static link in R1.** **Answer** Acceptable: the VAX calling
   standard must be kept so PL/I can call FORTRAN code, which should be a
   test along the way (Decision 10's note; Phases 125 and 130).
6. **PCALC.** **Answer** PCALC is the name. Ideally a logical name or
   symbol swaps PCALC in for FCALC so fcalc's scripts are reused; if
   that's not practical, PCALC gets a clone of them (Decision 21's note,
   Phase 133's design).

**The library's name** (2026-11-30, at subtask 4). The author renamed
the run-time library from PLIGRTL to **GOVAX$PLIRTL**, so it is plainly
govax's own while serving PLIRTL's role. Its entries stay `PLIG$` (short,
distinct from PLIRTL's `PLI$`, and matching the compiler's `%PLIG-`
messages); the Go package is `internal/plirtl` (`plirtl.opt`,
`plirtl.exe`, `mar/plirtl_*.mar`, `mkplirtl`), and on the system volume
the image is SYS$SHARE:GOVAX$PLIRTL.EXE, beside SYS$SOURCES's
GOVAX$PLIRTL.OPT and BUILDPLIRTL.COM. The plan, the later phases' docs,
PLAN.md, and the manuals were changed to the new name. *(Reversed in Phase
135, subtask 2, 2026-12-02: renamed back to **PLIGRTL**, after its `PLIG$`
entries, at the author's review with other developers, the `GOVAX$` prefix
being used nowhere else; SYS$SHARE:PLIGRTL.EXE, PLIGRTL.OPT,
BUILDPLIGRTL.COM. Phase docs before 135 keep the name they were written
with.)*

Questions 1 (the dialect), 4 (the names), 7 (`/OPTIMIZE` as the default),
and 8 (the 30-second rule checked by `tools/testtimes`) weren't raised;
they stand as proposed.

## Where things stand

Phase 119 is done (2026-11-30). govax has the PLI command (`/MACRO`,
`/NOMACRO`, `/LIBRARY`, `+` and `,`), the compiler's driver and messages,
the source pass with `%INCLUDE` of files, GOVAX$PLIRTL's pipeline with its
first two routines, the table of built-in images, and `tools/testtimes`.
A PL/I source compiles to a MACRO file holding its lines as comments, which
MACRO assembles to an empty module; nothing is code yet.

Left for later phases, each named where it belongs:

- **Phase 120**: `internal/macgen` (the MACRO writer and instruction list
  moved out of `internal/fortran`, FORTRAN's output unchanged byte for
  byte), replacing `internal/pli/macro.go`; the lexer, parser, sema, IR,
  and code generator for a first subset; `testdata/pli` and
  `TestPLIPrograms`; PLI-MANUAL.md's chapters 2 and 13 and PLI-INTERNALS.md's
  section 4. *(Resolved in Phase 120.)*
- **Phase 121**: `%REPLACE` (the source pass reports it NOTIMPL now).
- **Phase 122**: the preprocessor, `internal/pli/prep`, taking over
  `%INCLUDE` from the source pass; `%INCLUDE module;` from text libraries
  (the `/LIBRARY` element is read and checked now, but not searched); the
  open question of a `%INCLUDE` inside a `%IF` that isn't taken.
- **Phase 127**: `PLIG$STOP` signaling FINISH before it ends the image;
  STOP's status, SS$_NORMAL, is govax's choice, unconfirmed. *(Resolved
  in Phase 127: STOP calls PLIG$FINISH; the status stays SS$_NORMAL.)*
- **Every PL/I phase's close-out**: `tools/testtimes -fail` on the PL/I
  tests, splitting any test over 30 seconds (README in `tools/`).

## Progress log

- **2026-11-29:** Survey written (Part A), decisions proposed (Part B),
  and the phases laid out (Part C), with skeletal docs for Phases 120 to
  134. The local VMS 7.1 system disk was checked for PL/I's pieces: it
  has PLIRTL.EXE and PLIMSG.EXE, and no compiler or PLISYSDEF.TLB.
  `docs/PLI-MANUAL.md` and `docs/PLI-INTERNALS.md` begun as skeletons, MANUAL.md
  given a pointer to PLI-MANUAL.md, PLAN.md and CLAUDE.md updated. For review
  before any implementation.
- **2026-11-29:** The author reviewed the plan ("The review"): `macgen`
  shared with FORTRAN, retested periodically; PLIRTL not studied, PLIMSG's
  values captured; the static link in R1, with PL/I calling FORTRAN tested
  along the way; PCALC, reusing fcalc's scripts through a logical name
  where practical. Decisions 4, 10, and 21, the Sources, and Phases 125,
  130, and 133's docs follow the answers. Subtask 1 done.
- **2026-11-30:** Subtask 2, the compiler's skeleton and the PLI command.
  `internal/pli` is the driver (`Options`, `File`, `Result`,
  `Compile(Options, []File)`: one compilation of one file or of several
  joined by `+`, named for the first by `ModuleName`), and
  `internal/pli/diag` its messages (`%PLIG-s-IDENT`, the line quoted and a
  caret under its column, drawn over blanks rather than FORTRAN's dashes;
  the table has NOTIMPL and SUMMARY). The closing `%PLIG-I-SUMMARY` is
  written only when a compilation reported something (`List.Summary`), so
  a clean compilation says nothing, as MACRO and LINK do: govax's choice,
  the 1983 manual showing only compilations with messages. The compiler
  writes `.TITLE`, `.IDENT`, a header naming the files, libraries, and
  command, each source line as a numbered comment, and `.END`; MACRO
  assembles it with no message. Since `internal/macgen` is Phase 120's
  subtask 2, the few lines of MACRO layout this needs are `internal/pli`'s
  own `macro.go`, to give way to macgen's `Writer` then (FORTRAN untouched
  meanwhile). The PLI verb (`console.dcl`, ids 3400 to 3404: SOURCES
  joinable with `/HOST` and positional `/LIBRARY`, and `/[NO]MACRO[=file]`),
  the console's binding, and `dclcmd.Context.PLI` (`pli.go`: FORTRAN's
  element type and grouping reused; sources from a volume or the host,
  default type `.PLI`; the MACRO file by `outputLocation`; a `/LIBRARY`
  element read and checked as a text library and named in the header,
  the `%INCLUDE` search being subtask 3's); `CLI_PLIERRORS`,
  `CLI_PLIWARNINGS`, `CLI_PLISAMEFILE`, `CLI_PLINOSOURCE`. `govax pli`
  (`--macro`, `--no-macro`), HELP PLI (`bootdata/files/help/pli.hlp`,
  `helplib.hlb` rebuilt), PLI-MANUAL.md's chapter 3, and MANUAL.md's pointer.
  Tests: `internal/pli` (in memory, each MACRO file assembled by
  `internal/asm`), `internal/pli/diag`, `internal/dclcmd`'s `pli_test.go`
  (volume and host files, `+`, `,`, `/LIBRARY`, `/MACRO`, `/NOMACRO`),
  `internal/console`'s `TestDispatch_pli` (through DCL), and `cmd/govax`'s
  `TestPLICommand` and `TestPLIThenMacro`. Found along the way and fixed
  (Decision 22): `TestLink68Oracle` failed from today's date on, its mask
  of a map's GSMATCH ident keeping the blanks before the right-aligned
  numbers, which a later link time's longer minor id takes one of; the mask
  now takes them too.
- **2026-11-30:** Subtask 3, the source pass, `internal/pli/source`
  (`doc.go` teaches it). `Read` makes a compilation's files one `Text`:
  `Chars`, a `Pos` (line and column) for each, and `Lines`, every line in
  the order read (an included file's after the line its `%INCLUDE` ends
  on). The rules are the 1983 manual's 7.2.2 and 7.4: free form, every
  column read (no margins; the survey's question settled by 7.4.1); a
  line end is a newline but inside a string constant, where it is dropped
  and the string goes on at the next line's column 1; a comment is one
  blank at its `/*`, may span lines, and doesn't nest; `''` inside a
  string is left for the lexer. A file is scanned as one run of cells
  (each line's characters, then a newline cell), so a comment, a string,
  or a `%INCLUDE` statement crosses lines simply. `%INCLUDE 'file';`
  (7.4.3) reads the file through a `source.Opener` where the statement
  stands, after a blank; blanks, line ends, and comments may separate its
  parts; at most four deep (`MaxIncludeDepth`, the manual's limit), the
  fifth INCLDEPTH and a file that can't be read INCLOPEN, both fatal and
  stopping the reading, as the manual says. `%INCLUDE module;` (a bare
  name, a text library's module, by 7.4.3 and the User's Guide's 2.4.1,
  not a file as the subtask's wording had it) is NOTIMPL until Phase
  122's subtask 7, and every other `%` statement NOTIMPL with its text
  left in the stream. New messages: UNCLOSEDCOMMENT, UNCLOSEDSTRING (the
  string closed at the file's end so later passes see a whole token),
  BADINCLUDE (reading goes on past the statement's `;` on its line, or at
  the line's end), INCLOPEN, INCLDEPTH. govax's choices (no VAX-11 PL/I
  to ask; accepted by the author 2026-11-30): a comment or string open at a file's end is an
  error there, never running on into a file joined by `+`; `% INCLUDE`,
  blanks between the `%` and the keyword, is accepted, as IBM's PL/I
  accepts it; two apostrophes split by a line end are a string's end and
  another's start, not one apostrophe. The driver runs the pass first and
  writes `Text.Lines` into the MACRO file, an included line marked with
  its depth (`;1   3  ...`, as FORTRAN's) under a comment naming the file,
  and `; Continuing file` when reading goes back to one. The PLI command's
  opener is `dclcmd`'s `pliIncludes` (a bare name in the including file's
  device and directory, the 1983 manual's 4.3.3; a host path relative to
  its directory; type PLI), sharing FORTRAN's rule through the new
  `relatedInclude`. Found along the way: a host `.MAR` source was compiled
  before PLISAMEFILE refused it, and the new header's `%INCLUDE` comment
  made that a BADINCLUDE; the MACRO file's place is now settled, and the
  same file refused, before compiling (`pliMacroLocation`). Tests:
  `internal/pli/source` (positions, comments, strings, unclosed ones,
  `+`, the manual's Figure 7-1, nesting, every failure), `internal/pli`'s
  `TestCompileInclude`, and `internal/dclcmd`'s `TestPLIIncludeVolume`,
  `TestPLIIncludeMissing`, and `TestPLIIncludeHost`. PLI-MANUAL.md's chapter 4
  and HELP PLI (`helplib.hlb` rebuilt) describe the source rules and
  `%INCLUDE`.
- **2026-11-30:** Subtask 4, GOVAX$PLIRTL's pipeline and the built-in
  images. During it the author renamed the library from PLIGRTL to
  GOVAX$PLIRTL ("The review"), and every doc follows. `internal/plirtl`
  is FTNRTL's twin: `mar/plirtl_vector.mar` (the transfer vector,
  `$$PLIG_VECTOR`, its reader's guide pointing to FTN_VECTOR.MAR's) and
  `mar/plirtl_control.mar` (`PLIG$VERSION`, 0, returning ^X00010000 and
  the text "GOVAX$PLIRTL V1.0"; `PLIG$STOP`, 8), `plirtl.opt`
  (GSMATCH=LEQUAL,1,1), the committed `plirtl.exe` (3,584 bytes),
  `mkplirtl`, and `build`'s `TestCommittedImage` and `TestImage` (each
  entry's offset, and no universal symbol the test doesn't know). PL/I's
  STOP (the 1983 manual's 14.8) writes nothing, unlike FORTRAN's; for now
  `PLIG$STOP` is `$EXIT` with SS$_NORMAL, which runs the exit handlers
  and closes the image's files: signaling FINISH first is Phase 127's,
  and the status govax's choice, unconfirmed (the manuals give none).
  FTNRTL's build became `internal/rtlbuild` (a `Library`: name, options
  file, source directory, time), which both libraries' `build` packages
  call; FTNRTL's image is unchanged byte for byte. Decision 14's table is
  `internal/builtinimage` (`Images`: name, the prefix LINK asks about,
  bytes; `Find`, the locator's `Builtin` in `machine.ImageLocator` and
  `dclcmd.Context.ImageLocator`), and `dclcmd`'s `ftnrtlSource` became
  `builtinSource`, one per row (`builtinSources`, in `LinkSources` and
  `BuiltinSources`); `TestImagesAreTheirNames` holds each image's
  universal symbols to its prefix. The system volume has
  `[SYSTEM.SYSLIB]GOVAX$PLIRTL.EXE`, and in `[SYSTEM.SOURCES]` the
  modules, `GOVAX$PLIRTL.OPT`, and `BUILDPLIRTL.COM`
  (`bootdata/files/buildplirtl.com`); the manifest takes them at the next
  writable start, as any new supplied file (`sysvol.Refresh`).
  `TestBuildProcedureModules` checks both procedures against their options
  files. Tests: `internal/console`'s `TestPLIRTL` (a MACRO program calling
  both entries, linked with no options file, run against the built-in
  image, then against one built with MACRO and LINK/SHAREABLE and named by
  `DEFINE GOVAX$PLIRTL`, at run time and by LINK; both paging modes) and
  `TestSystemPLIRTL` (SYS$SHARE's copy, BUILDPLIRTL.COM's new version used
  after it); `TestFTNRTL` and `TestSystemFTNRTL` pass unchanged, and
  `TestLink_libraryLogicalNames` counts the new source. HELP PLI
  (`helplib.hlb` rebuilt), PLI-MANUAL.md, and PLI-INTERNALS.md name the library.
- **2026-11-30:** Subtask 5, `tools/testtimes`, a command in the govax
  module (standard library only, so `go test ./...` runs its tests). It
  reads `go test -json` output from files named, each read separately, or
  standard input, and lists the tests over `-limit` (default 30s) slowest
  first, the test's own `Elapsed` its time; `-top n`, `-fail` (status 1 if
  any test is over or never ended), and `-parents`. By default a test with
  subtests isn't judged, its time including its wait for them: the rule is
  about each piece of work, and a parent marked by any subtest's `run`
  event, even a level whose own event never came. A test that started and
  never ended (a timeout, a crash) is listed apart, and `-fail` counts it.
  Lines that aren't JSON are counted and skipped. Found while trying it:
  the `Time` stamps of a parallel test's events are when Go printed them,
  often long after it ended (TestPLIRTL's `pass` 0.63s after its `cont`,
  its `Elapsed` 0.04s), so the tool reads only `Elapsed`. `tools/README.md`
  (new) describes it beside `build` and `odscheck`, with the close-out's
  command. Run on the PL/I tests (`internal/pli/...`, `internal/plirtl/...`,
  `builtinimage`, `rtlbuild`, and `-run PLI` in `dclcmd`, `console`, and
  `cmd/govax`): 36 tests, none over 30 seconds, the slowest
  `TestSystemPLIRTL` at 0.63s. Tests: `tools/testtimes`'s `main_test.go`
  (reading, parents, judging, the report, `-top`, `-fail`, files, usage).
- **2026-11-30:** Subtask 6, the close-out. CLAUDE.md describes
  `internal/pli` (the driver, `diag`, `source`), `internal/plirtl` (an
  entry of its own now, no longer a note under FTNRTL's),
  `internal/rtlbuild`, and `internal/builtinimage`. HELP PLI has a
  GOVAX$PLIRTL topic (where it's found, how to rebuild it, its two
  routines), and the `/HOST` text's typo is fixed ("identifies it as");
  `helplib.hlb` rebuilt. PLI-MANUAL.md: the status, chapter 14 (GOVAX$PLIRTL:
  where LINK and RUN find it, building one's own, the transfer vector and
  GSMATCH, a table of its routines), chapter 17's list of govax's choices
  so far (the summary only when something was reported; an open comment
  or string ending at its file; `% INCLUDE`; apostrophes split by a line
  end; STOP's status), and the contents' link to chapter 14, broken by
  the library's rename. PLI-INTERNALS.md: the status, section 2's "What
  exists so far" and "How GOVAX$PLIRTL is built and found", and section 3,
  the source pass (cells, comments, line ends and strings, `%INCLUDE`,
  SIEVE.PLI followed through the pass with the `Text` it makes, and the
  preprocessor's place, `%INCLUDE` moving into it in Phase 122). PLAN.md's
  row and section. `tools/testtimes -fail` on the PL/I tests (44, with
  `tools/testtimes`'s own): none over 30 seconds, the slowest
  `TestSystemPLIRTL` at 0.63s. Phase 119 done.
