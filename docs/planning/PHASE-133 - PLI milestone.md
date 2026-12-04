# Phase 133 — the PL/I milestone: PCALC, the calculator in PL/I

**Status:** done 2026-12-01; PCALC at a real terminal fixed after it,
2026-12-02 (the progress log's last entry). Planned 2026-11-29; subtask
1, the survey (Part A), done 2026-12-01 and reviewed by the author the
same day (A.9); subtasks 2 to 15 done 2026-12-01. Needs Phases 120 to
132. Part of the PL/I program laid out in `PHASE-119 - PLI support.md`
(Decision 21). What is left is the follow-up list ("Where things
stand") and PHASE-137's VMS round.

## Goal

fcalc, the Fortran 90 milestone's scientific calculator (Phase 111:
16 modules, about 11,000 lines, `internal/fcalc`), rewritten in VAX-11
PL/I as **PCALC**, compiled by govax's PL/I compiler, and shipped as
fcalc is:

- **the same commands and output**: every command of fcalc's language,
  its expression syntax, functions, matrices, polynomials, numeric
  methods, plots, state files, and messages, so that
  `testdata/fcalc`'s scripts drive both;
- **the same scripts** (the author's answer 6 to PHASE-119's review):
  fcalc's tests are input files typed at the prompt
  (`testdata/fcalc/name.in`) and DCL procedures that name the image
  through a symbol; the harness runs each with PCALC in FCALC's place, and
  the procedures (`oneshot.com`, `fcalcd.com`, and the rest) take the
  image from a logical name, `CALC$IMAGE` (FCALC.EXE when undefined), so a
  user can swap PCALC in too. Expected output that names the program
  (`fcalc>`, `%FCALC-E-`, HELP's topic) is compared with the name mapped;
  only a script that still can't be shared gets a PCALC clone, in
  `testdata/pcalc`;
- **held to fcalc**: `TestPcalcMilestone` runs every script of
  `testdata/fcalc` on PCALC and compares with FCALC's output, line for
  line, or by value within a stated tolerance for lines whose numbers come
  from differently ordered arithmetic (complex values by procedures
  rather than intrinsic arithmetic), with every exception listed and
  explained (`pcalcDifferences`);
- **every build mode**: `/OPTIMIZE` and `/NOOPTIMIZE`, paging on and off,
  each a subtest within the 30-second rule (the scripts sharded);
- **shipped**: `internal/pcalc` (sources, `buildpcalc.com`, the committed
  image, `mkpcalc`, `TestCommittedImage`), `SYS$SYSTEM:PCALC.EXE`, its
  sources in `[SYSTEM.SYSHLP.EXAMPLES.PCALC]`, SYLOGIN's `PCALC`, `HELP
  PCALC`;
- **commented for readers learning PL/I**, as fcalc's is for Fortran 90.

## Non-goals

- New calculator features: PCALC is fcalc's twin, not its successor.

## What exists

- fcalc's sources and scripts, its design (lexer, tree, evaluator,
  symbol table, values), and its build and shipping machinery.
- The whole compiler and GOVAX$PLIRTL.

## What must be created

- PCALC's sources: fcalc's modules become external procedures and
  `%INCLUDE` files of declarations (VAX-11 PL/I has no modules), derived
  types become structures, allocatable arrays become BASED or CONTROLLED
  storage, Fortran 90 pointers become POINTERs, COMPLEX becomes a
  structure of two FLOAT BINARY(53) members with procedures, and
  fcalc's I/O becomes stream I/O on SYSIN, SYSPRINT, and files;
- the bugs the port finds in the compiler and GOVAX$PLIRTL, fixed in the
  subtask that found them (Decision 22).

## What must be carried forward

- PHASE-137's VMS round builds PCALC on the simh VAX from its `.MAR`
  files.

## Design notes

- **Port order** follows fcalc's `compiles.txt` dependency order
  (FCPLATFORM, FCKINDS, FCMESSAGES, FCVALUES, FCARRAYS, FCLEXER, FCTREE,
  FCSYMBOLS, FCFUNCS, FCPOLY, FCMATRIX, FCEVAL, FCNUMERIC, FCPLOT,
  FCSTATE, FCALC), each module ported with the scripts that exercise it.
- **Floating format**: fcalc is built `/G_FLOATING`; PCALC is compiled
  `/G_FLOAT` so its FLOAT BINARY(53) is the same G_floating, and results
  agree in the last bit where the arithmetic's order is the same.

## Open questions

- PCALC's prompt and message prefix: `pcalc>` and `%PCALC-` (mapped in
  the comparison), or fcalc's own, so the outputs compare unmapped.
  *(Answered 2026-12-01: PCALC's own, A.9's answer 1.)*
- Whether fcalc's HELP text is shared, with a PCALC topic pointing to it.
  *(Answered 2026-12-01: shared, A.9's answer 2.)*

# Part A — the survey (subtask 1)

fcalc was read module by module, and every PL/I construct the port
needs was tried on the compiler: small programs compiled with
`govax pli --g-float`, and those that compiled linked and run. This part
records what was found: what fcalc is made of (A.1), what the compiler
can't take yet and the three gaps fixed first (A.2), how each Fortran 90
construct is written in VAX-11 PL/I (A.3), the numbers (A.4), I/O and
files (A.5), the harness (A.6), the order and size of the work (A.7),
the subtasks revised (A.8), and the questions for the author (A.9).

## A.1 What fcalc is made of

11,035 lines in 16 files (`internal/fcalc/src`, `compiles.txt`'s
order): FCPLATFORM (120), FCKINDS (91), FCMESSAGES (353), FCVALUES
(1,052), FCARRAYS (396), FCLEXER (356), FCTREE (657), FCSYMBOLS (505),
FCFUNCS (1,432), FCPOLY (347), FCMATRIX (1,509), FCEVAL (1,082),
FCNUMERIC (931), FCPLOT (855), FCSTATE (496), and the main program,
FCALC (853). About half of each file is comment for the reader.

The types the port turns on:

| Fortran 90 type | Members | Where |
|---|---|---|
| `VALUE` | `Z` COMPLEX(RK), `ERR` | FCVALUES: every number, and its error |
| `QUANTITY` | `ROWS`, `COLS`, `S` (a VALUE), `E` a POINTER to a COMPLEX array `(:,:)` | FCARRAYS: a scalar or a matrix |
| `TOKEN` | kind, column, text, number, imaginary | FCLEXER |
| `NODE` | kind, op, column, name, number (a VALUE), `KID` and `NEXT` POINTERs | FCTREE: the parse tree |
| `VARIABLE`, `FUNCTION_ENTRY` | name, a QUANTITY or a tree and text, `LEFT` and `RIGHT` POINTERs | FCSYMBOLS: binary search trees |
| `FRAME` | count, column, eight names, eight QUANTITYs | FCEVAL: a user function's call |
| `BUILTIN` | name, fewest and most arguments | FCFUNCS, FCMATRIX: constant tables |

What it leans on: functions returning VALUE and QUANTITY (nearly every
procedure); defined operators on VALUE (`a + b` is `V_ADD`); OPTIONAL
arguments (the FRAME, and two others); module variables (SAVE) shared
by a module's procedures; allocatable and automatic arrays; internal
procedures; internal READ and WRITE for numbers' text (the lexer's READ,
FCVALUES' `ES` and `F` formats, FCSTATE's shortest round trip);
nonadvancing I/O for the prompt; INQUIRE's EXIST= and OPENED=; files
nested 8 deep (`MAX_DEPTH`); DATE_AND_TIME for a saved file's heading;
RANDOM_NUMBER; and three VMS routines (LIB$GET_FOREIGN, LIB$GETDVI,
LBR$OUTPUT_HELP, in FCPLATFORM).

Complex arithmetic is fcalc's own: `C_ADD`, `C_MUL`, `C_DIV` (Smith's),
`C_ABS`, and the functions (`SQRT_VALUE` and the rest) work on the real
and imaginary parts with REAL intrinsics. Only `REAL`, `AIMAG`, `CMPLX`,
and `CONJG` touch COMPLEX itself. So PCALC, doing the same real
operations in the same order and calling the same MTHRTL routines
(`MTH$GSQRT` and the rest, under `/G_FLOAT`), should give the same bits
nearly everywhere; A.4 has the exceptions. *(Not quite: FCMATRIX's plain
arithmetic, its safe-band product and its eigenvalue iteration, uses
COMPLEX's own operators, ABS, and SQRT. Subtask 9 matches them: a product
in H_floating, MTH$CGABS and MTH$CGSQRT called directly; its log entry
has the detail.)*

## A.2 What the compiler can't take yet

The probes found the compiler takes almost all of it: internal
procedures with structure parameters; BASED scalars and arrays of
scalars with computed bounds, ALLOCATE, FREE, and pointer chains;
recursion (every PL/I procedure may recurse; the RECURSIVE option isn't
VAX-11 PL/I's); `RETURNS(CHARACTER(40) VARYING)` in a concatenation and
as an argument; `PUT STRING EDIT` with E and F formats; a string's
conversion to FLOAT BINARY(53), correctly rounded (`'0.1'` and
`'1.7976931348623157E300'` checked against Python); arrays of
structures with constant bounds and INITIAL; EXTERNAL structures;
`%INCLUDE`; LEAVE of a labeled DO; whole-array assignment of a scalar;
`GET ... OPTIONS(PROMPT(...))`; ENDFILE and UNDEFINEDFILE ON-units;
`ENVIRONMENT(APPEND)`; arrays of FILE VARIABLEs; LIB$GET_FOREIGN and
LIB$GETDVI with null arguments (`OPTIONS(VARIABLE)`); and a PL/I
function passed to LBR$OUTPUT_HELP as its writer.

Three gaps would shape PCALC's code if it were written around them.
The author asked (2026-12-01) that they be fixed first, as the phase's
preliminary subtasks (2 to 4):

1. **Structures in ENTRY declarations, and LIKE on parameters.** `ENTRY(1,
   2 FLOAT BINARY(53), ...)` is NOTIMPL ("a structure's parameter
   descriptor"), so an external procedure can't take a VALUE; and `LIKE`
   in a parameter's declaration is NOTIMPL too. PCALC is 16
   compilations passing VALUEs and QUANTITYs everywhere; written around
   the gap it would pass POINTERs to everything, or be one compilation
   with every procedure internal, and either way it would teach PL/I
   badly. (The 1983 manual's 13.2.2 and 10.2.2.1.) *(Done in subtask 2:
   LIKE on a parameter needed only its level number.)*
2. **AUTOMATIC arrays with bounds computed at block entry**
   (`DECLARE LO(N) FLOAT BINARY(53)` in a procedure or a begin block):
   NOTIMPL. fcalc's automatic and allocatable work arrays (FCNUMERIC's
   pieces, FCPLOT's samples and grid, FCMATRIX's LU) are just this;
   written around it, each would be BASED with an ALLOCATE and a FREE on
   every way out, errors among them. (The 1983 manual's 10.1.1: extents
   of AUTOMATIC data are evaluated at block entry.) *(Done in subtask 3.)*
3. **REFER'd array bounds in a BASED structure, and BASED arrays of
   structures with computed bounds.** `1 BLOCK BASED, 2 COUNT ..., 2
   CELL(N REFER(COUNT)), 3 RE ..., 3 IM ...` and `1 CELLS(N) BASED, 2
   RE, 2 IM` are both NOTIMPL. A QUANTITY's elements are such a block:
   self-describing, reached through any pointer (A.3). (10.2.2.2.) *(Done in
   subtask 4, with BASED arrays of scalars with computed bounds, which
   the survey wrongly took for working.)*

Left to the errata that comes after the milestone, PCALC writing around
them in ordinary VAX-11 PL/I:

- **A `RETURNS(CHARACTER(*))` function outside an assignment, a PUT, or
  a RETURN** (NOTIMPL): PCALC's text functions return `CHARACTER(n)
  VARYING`, which VAX-11 PL/I programs did anyway.
- **DATE and TIME** (NOTIMPL): VAX-11 PL/I's DATE is `yymmdd`, with no
  century, so a saved file's `YYYY-MM-DD hh:mm:ss` heading needs
  `$NUMTIM` (`%INCLUDE $NUMTIM;`, which govax's system definitions have)
  whatever the built-ins do.
- **READONLY on a structure** is an error (`STRUCTATTR`, as the manual's
  10.2.1 says), so the constant tables are STATIC, not READONLY.

## A.3 Fortran 90 in VAX-11 PL/I

| Fortran 90 | PCALC |
|---|---|
| a module | a source file, `PCxxxx.PLI`, of external procedures, and an include file, `PCxxxx.INC`, of what other files use: `%REPLACE` constants, structure templates (`DECLARE 1 VALUE BASED, ...`), its procedures' ENTRY declarations, and its EXTERNAL state. `USE` becomes `%INCLUDE 'PCVALUES.INC';` |
| a module's SAVE'd variables | an EXTERNAL structure named for the module (`PCVALUES_STATE`), declared in its include file; VAX-11 PL/I has no PRIVATE, so a variable no other file names is private by convention, said in a comment. One include file makes every declaration's INITIAL the same (`EXTINITIAL`) |
| `PARAMETER` constants | `%REPLACE` for scalars; constant tables (BUILTINS, the Lanczos coefficients) STATIC arrays and arrays of structures with INITIAL |
| `TYPE` | a BASED structure template; variables and parameters `LIKE` it (gap 1) |
| a function returning a VALUE or QUANTITY | a subroutine with the result as its last parameter, `CALL V_ADD(A, B, R)`: RETURNS takes only a scalar (`RETLENGTH`, the language's rule, not a gap). Functions of scalars stay functions |
| defined operators (`a + b` on VALUEs) | the calls themselves: `V = V / REAL_VALUE(LN10)` is two CALLs. The evaluator says so where it is first seen |
| COMPLEX(RK) | the VALUE's `RE` and `IM` members, FLOAT BINARY(53) under `/G_FLOAT` (G_floating, as fcalc's REAL(8)) |
| `QUANTITY%E`, a pointer to a COMPLEX `(:,:)` | `E` a POINTER to `1 BLOCK BASED, 2 COUNT FIXED BINARY(31), 2 CELL(N REFER(COUNT)), 3 RE, 3 IM` (gap 3), the elements in Fortran's column order with the index computed (`(J-1)*ROWS + I`), so RESHAPE, `(:)`, linear indexes, and SAVE's order stay fcalc's |
| POINTER components, ALLOCATE, DEALLOCATE, ASSOCIATED, NULLIFY | POINTERs, `ALLOCATE ... SET(P)`, `FREE P->NODE`, `P ^= NULL()`, `P = NULL()` |
| automatic and allocatable work arrays | AUTOMATIC arrays with computed bounds (gap 2), in a begin block where the size is known only partway through |
| OPTIONAL arguments | a POINTER that is `NULL()` when absent (the FRAME), or a second entry point |
| internal procedures (CONTAINS) | internal procedures, which see their host's variables as Fortran's do |
| SELECT CASE; EXIT and CYCLE of a named construct | SELECT and WHEN; LEAVE of a labeled DO, and a GOTO to a label on the loop's END for CYCLE (VAX-11 PL/I has no ITERATE) |
| TRIM, ADJUSTL, LEN_TRIM, INDEX, SCAN, VERIFY, IACHAR, ACHAR, REPEAT | `TRIM(s, '', ' ')`, `TRIM(s, ' ', '')`, `LENGTH` of the first, INDEX, SEARCH, VERIFY, RANK, BYTE, COPY; lower case by TRANSLATE |
| `WRITE (text, '(I12)') n` | `PUT STRING(T) EDIT(N)(F(12))`, or `TRIM(CHARACTER(N))` |
| `ES`, `F` formats in internal WRITEs | `PUT STRING ... EDIT` with E and F formats, the text then reworked as fcalc reworks its own (the exponent's digits differ: A.4) |
| internal READ of a number | assignment of the text to a FLOAT BINARY(53), the lexer having checked it is a number |
| INTEGER(2) for LIB$GET_FOREIGN's length | FIXED BINARY(15) |
| RANDOM_NUMBER, RANDOM_SEED | MTH$RANDOM with a seed PCALC keeps (only the properties are tested) |
| DATE_AND_TIME | `$NUMTIM` |

## A.4 Numbers

- **G_floating.** Every source compiled `/G_FLOAT`, every real FLOAT
  BINARY(53).
- **Constants.** A PL/I floating constant is FLOAT DECIMAL of its digits'
  count: `1E0/3E0` is computed in F_floating (the probe printed
  `3.3333334326744080E-001`), and under `/G_FLOAT` a constant of 16 or
  more digits is H_floating. Used with a FLOAT BINARY(53) operand or
  target, a constant is rounded once, from its exact value, to G (PLI-MANUAL.md
  17), as fcalc's `1.0_RK` is. So PCALC never computes with constants
  alone: fcalc's long constants (pi, `LN2`, Lanczos's) become STATIC FLOAT
  BINARY(53) with INITIAL, or stand beside a variable. The first place
  this matters gets a comment for the reader.
- **The same bits.** fcalc's arithmetic is real operations it orders
  itself (A.1), so the same order in PCALC gives the same values, and
  the 12 digits shown hide the rare last-bit difference (a FORTRAN power
  by repeated multiplication against PL/I's `**`, say). Lines that differ
  only so are compared by value, listed in `pcalcDifferences`; the
  expectation is few or none.
- **Formatting.** fcalc writes `ESw.dE3` and `F40.d` and edits the text;
  PCALC writes `E(w,d)` and `F(w,d)`, whose exponent is laid out
  differently (`E-001` or `E-01` by width in the probe), and edits its
  own. Both libraries round half away from zero; the scripts already
  avoid exact decimal ties (fcalc's README). Subtask 5 checks
  GOVAX$PLIRTL's E format to 17 digits against FTNRTL's on the values
  SAVE's shortest round trip writes.

## A.5 Input, output, and files

- **Output** goes through a STREAM OUTPUT file of PCALC's own on
  SYS$OUTPUT, not SYSPRINT: a PRINT file starts a page every 60 lines and
  lays out LIST items at tab stops. Lines are written by `PUT EDIT (...)
  (A)` with a `LINESIZE` past 132, and `SAY` keeps records to 132
  characters as fcalc's does.
- **The prompt.** The transcripts (`fcalc> set echo` at a terminal; the
  prompt's record left open when the input is a procedure's data lines,
  `oneshot.out`) come from FTNRTL's rules for a prompt and a READ, which
  fcalc's `PROMPT_ENDS` (LIB$GETDVI) follows. PCALC must make the same
  lines from GOVAX$PLIRTL's: a PUT left open at a terminal, then a GET.
  This is the riskiest piece of I/O, and subtask 5 tries it first, on a
  small program, at a terminal and from a procedure.
- **Long lines.** At a terminal FTNRTL reads 133 characters of a line and
  leaves the rest for the next READ; `basics.in` and `errors.in` have
  three such lines, and their `.out` files show the split.
  `basics.file.out` and `errors.file.out` are the same scripts read
  whole. PCALC reads a line whole wherever it comes from (to 199, then
  `LINELONG`), so the harness holds those two scripts to the `.file.out`
  files, to be confirmed in subtask 5.
- **Files.** `@` and LOAD nest 8 deep: an array of FILE VARIABLEs, each
  given its own FILE constant (`IN1` to `IN8`), since a FILE constant
  declared in a recursive procedure is one file. A missing file is
  UNDEFINEDFILE; the default type `.fcalc` is ENVIRONMENT's
  DEFAULT_FILE_NAME; LOG's append is `ENVIRONMENT(APPEND)`; SAVE makes a
  new version. INQUIRE's OPENED= (is this file already running?) becomes
  a list of the running files' full names, as LIB$FIND_FILE gives them,
  so two spellings of one file match. The files' types stay `.fcalc`:
  they are the command language's, read by both programs.
- **The foreign command, HELP, and the terminal test** are FCPLATFORM's
  three routines, declared as the probes declared them.

## A.6 The harness

- **The procedures** name the image through a logical name:
  `oneshot.com` and the others start `calc = "$" +
  f$parse(f$trnlnm("CALC$IMAGE"), "FCALC.EXE")`, so FCALC's tests run
  unchanged and PCALC's define `CALC$IMAGE` as PCALC.EXE.
- **`TestPcalcMilestone`** runs every `testdata/fcalc/*.in` on PCALC as
  `TestFcalcMilestone` runs them on FCALC, checks the files written
  against `expected/`, and runs `oneshot.com`. The program's name is
  mapped in the expected text only where PCALC prints its own: the
  prompt at a line's start (`fcalc> `), the messages' prefixes
  (`%FCALC-`, `-FCALC-I-INFILE`), and the saved file's and the log's
  headings (`! fcalc state, saved`, `! fcalc log, opened`). Echoed lines,
  comments, and file names (`setup.fcalc`) aren't mapped.
- **`pcalcDifferences`** lists each line compared by value, or not at
  all, with its reason; it starts empty.
- **Not shared:** `fcalcd.com` (the debugger on FCALC's routines), which
  gets a PCALC session of its own in `testdata/pcalc` (subtask 14).
- **Modes and time.** PCALC is built once per mode (`/OPTIMIZE`,
  `/NOOPTIMIZE`, each with paging off and on) through `testproc.Shared`,
  and the scripts run in shards, so no subtest passes 30 seconds.
- **Fast tests**: `internal/dclcmd` compiles every PCALC file without a
  message (`TestPcalcCompiles`), as `TestFcalcCompiles` does fcalc's.

## A.7 The order and the size

The port follows `compiles.txt`, each step tested by what it can run: a
small driver program in `testdata/pcalc` for the early modules (values
shown, tokens listed, trees printed), then fcalc's scripts as the
evaluator and the main program arrive. PL/I needs more lines than
Fortran 90 for the same work (declarations of every parameter, CALLs for
operators, loops for array expressions); PCALC will be about 15,000
lines with its comments. The compiler bugs the port finds are fixed in
the subtask that finds them (Decision 22), each with a corpus program.

## A.8 The subtasks, revised

Subtasks 2 to 4 are the gaps of A.2; the rest are the provisional list,
renumbered, with the harness after them.

## A.9 Questions for the author

1. **The name in its output** (the open question above): PCALC's own,
   `pcalc> ` and `%PCALC-`, mapped by the harness as A.6 says
   (recommended: it is a program of its own, and its messages are its
   facility's), or fcalc's, so the outputs compare unmapped?
2. **HELP.** Recommended: one copy of the command language's help, the
   FCALC topic, which PCALC's HELP command shows (its examples say
   `fcalc>`), and `HELP PCALC` a short topic of its own saying what PCALC
   is, how it is built, and to see `HELP FCALC` for the language. The
   other way is a PCALC topic generated from FCALC's with the names
   mapped, held in step by a test.
3. **The file names**: `PCxxxx.PLI` and `PCxxxx.INC` for fcalc's
   `FCxxxx.F90` (PCVALUES, PCTREE, ..., and PCALC.PLI), on the system
   volume in `[SYSHLP.EXAMPLES.PCALC]`?
4. **More build modes**: fcalc's milestone also builds `/CHECK=ALL` and
   `/DEBUG`. Should PCALC's add `/CHECK` (bounds) as a mode, beyond the
   goal's four?

**The author's answers** (2026-12-01): the recommendations are
accepted.

1. PCALC has its own prompt, `pcalc> `, and its own messages,
   `%PCALC-`, mapped by the harness as A.6 says.
2. The help is shared: PCALC is above all a demonstration and a test of
   the PL/I compiler, so its HELP command shows the FCALC topic, and
   `HELP PCALC` is a short topic of its own pointing there.
3. `PCxxxx.PLI` and `PCxxxx.INC`, shipped in `[SYSHLP.EXAMPLES.PCALC]`.
4. No recommendation was made; still open. *(Answered in subtask 14: PCALC is built as fcalc is, /CHECK=ALL and /NOOPTIMIZE/DEBUG=ALL beside the goal's four, each running every script.)*

## Subtasks

1. **Survey**: fcalc's modules mapped to PL/I's constructs, the order,
   what PL/I lacks (and how each is written instead), the comparison
   harness. (done 2026-12-01; Part A)
2. **Structures in ENTRY declarations, and LIKE on parameters** (A.2's
   gap 1): structure descriptors in an ENTRY's parameter list, held to a
   procedure's parameters across compilations; `LIKE` in a parameter's
   declaration; a corpus program of external procedures passing
   structures; PLI-MANUAL.md's 7.6 and 7.8. (done 2026-12-01)
3. **AUTOMATIC arrays with computed bounds** (gap 2): in procedures and
   begin blocks, the bounds evaluated at block entry, of scalars,
   strings, and structures; HBOUND and the rest; `/CHECK`; the
   debugger's table (it marks such arrays unplaced today); a corpus
   program; PLI-MANUAL.md's 5.4. (done 2026-12-01)
4. **REFER'd arrays and BASED arrays of structures with computed bounds**
   (gap 3): a REFER'd array bound in a BASED structure, an array of
   structures among them, and a level-1 BASED array of structures whose
   bounds are expressions; a corpus program; PLI-MANUAL.md's 8.6. (done
   2026-12-01)
5. **The harness**, and the I/O first: a small program proving the
   prompt's transcript at a terminal and from a procedure, long lines,
   and the E format to 17 digits (A.4, A.5); `CALC$IMAGE` in fcalc's
   procedures (FCALC's tests unchanged); `TestPcalcMilestone` with the
   name mapped, `pcalcDifferences`, shards. (done 2026-12-01)
6. **Platform, kinds, messages, values.** (done 2026-12-01)
7. **Arrays, lexer, tree.** (done 2026-12-01)
8. **Symbols and functions.** (done 2026-12-01)
9. **Polynomials and matrices.** (done 2026-12-01)
10. **The evaluator.** (done 2026-12-01)
11. **Numeric methods.** (done 2026-12-01)
12. **Plots and state files.** (done 2026-12-01)
13. **The main program**: every script passing. (done 2026-12-01)
14. **Every build mode**; the compiler's tools (`/LIST`, `/DEBUG`) on
    PCALC, and a debugger session of its own (`testdata/pcalc`). (done
    2026-12-01)
15. **Shipping**: `internal/pcalc`, the system volume, SYLOGIN, HELP
    PCALC; PLI-MANUAL.md's PCALC section. (done 2026-12-01)

## Progress log

- **2026-11-29:** Planned with Phase 119.
- **2026-12-01:** Subtask 1, the survey (Part A). fcalc's 16 files read
  for their types and what they lean on; every PL/I construct the port
  needs tried on the compiler with small programs, compiled with
  `/G_FLOAT` and, where they compiled, linked and run. Four gaps were
  found at first: structures in ENTRY declarations with LIKE on
  parameters, BASED arrays of structures and REFER'd arrays with
  computed bounds, `RETURNS(CHARACTER(*))` in expressions, and DATE and
  TIME. The author asked that the gaps PCALC's design depends on be fixed
  first, as preliminary subtasks. Further probes added AUTOMATIC arrays
  with computed bounds to that list, and showed DATE's `yymmdd` can't make
  the saved file's four-digit year anyway (`$NUMTIM` does), so the
  preliminary gaps are A.2's three (subtasks 2 to 4), and the subtasks
  after them are renumbered. Also found: a floating constant's precision
  is its digits' (`1E0/3E0` computed in F_floating), which A.4 turns
  into a rule for PCALC's constants. A.9's questions are for the author.
- **2026-12-01:** The author reviewed the survey (A.9's answers): PCALC
  has its own prompt and message facility, `pcalc> ` and `%PCALC-`;
  the help is FCALC's, shared, `HELP PCALC` pointing to it; the file
  names as proposed. Question 4 (a `/CHECK` build mode) stays open.
- **2026-12-01:** Subtask 2, structures in ENTRY declarations (A.2's
  gap 1). A declared entry's descriptors are grouped by level number, a
  level-1 descriptor taking every later one of a greater level, and each
  structure's become one parameter (`structureParameter`,
  `sema/entries.go`): a structure symbol built from the levels as a
  DECLARE's is, its members named for their places and entered nowhere,
  settled and laid out as an internal procedure's structure parameter.
  So the argument is held to its shape by the existing rule (TOPOLOGY;
  levels need only be logically equivalent, 13.1.8.1) and passed by
  reference, and the code generator needed nothing; ENTRY variables and
  parameters get it too. A descriptor that starts above level 1 is the
  new `DESCLEVEL`; a level-1 descriptor with no members is a scalar (as a
  level-1 name with no members is); `*` extents in one stay NOTIMPL, as
  for an internal procedure's. LIKE on a parameter turned out to work
  already when written with its level number (`DECLARE 1 P LIKE
  VALUE`); the survey's NOTIMPL came from `DECLARE P LIKE VALUE`, which
  `settle` let through to the attribute check for parameters alone. It
  is now `LIKELEVEL`, as for any name. "Held to a procedure's parameters
  across compilations" can only mean at the call: nothing in one
  compilation sees the other's PROCEDURE statement, and VMS's linker
  doesn't compare arguments, so PCALC keeps its ENTRY declarations in
  each module's include file, beside the procedures. *Unconfirmed:*
  LIKE in a descriptor (`ENTRY(1 LIKE VALUE)`) is not accepted: the 1983
  manual gives LIKE only in a declaration, with a name, and its
  descriptor syntax (13.1.7, 13.1.8.1) has none; a preprocessor variable
  holding the descriptors' text does the same work (tried: `ENTRY(VDESC,
  VDESC, VDESC)`), and PCALC's include files may use one. Tests: sema's
  `structparams` golden file (each case and error), the modules corpus's
  `structargs` (three compilations: complex values LIKE a BASED
  template, the result a last parameter and `V_ADD(A, A, A)`, an array of
  structures, a record numbered 1-3-5 and 1-2-3 against its argument's
  2-4-6, a minor structure as argument, an ENTRY variable and parameter;
  output worked by hand), both optimizer modes and paging modes. PLI-MANUAL.md's
  7.6 and 7.8, PLI-INTERNALS.md's new 17.1.
- **2026-12-01:** The author gave leave to work through every remaining
  subtask in order, committing each, and to stop when the phase is done.
- **2026-12-01:** Subtask 3, AUTOMATIC arrays with computed bounds (A.2's
  gap 2). Sema gives such an array `Array.Dynamic`, its bounds analyzed
  once its block's declarations are read and its frame slot the address
  of its first element; an array of structures has the major's
  dimensions computed and its members' own constant (`Computed`, and
  `ConstantDim` for the subscript checks and bound built-ins). The entry
  code (`ir/lowerdynamic.go`) fills a class A descriptor in the frame
  (bounds, extents not below 0, ARSIZE), takes the storage from the stack
  for the block's life, and sets POINTER and A0; the array is then used
  through the `*` parameters' code, which now reads either a passed
  descriptor or the block's own (`descField`), so elements, DIMENSION,
  LBOUND, HBOUND, `/CHECK=BOUNDS`, and passing to `X(*)` came with it; a
  member's place is `dynamicElem`'s. Whole-array uses: a scalar assigned,
  GET and PUT items, an argument (`X(*)` or ANY); `eachElement` takes its
  count as a value. The debugger's table places the array by its
  descriptor (`G:n`, FORTRAN's DescribedFrame) with its computed bounds
  `?:?`, and the PL/I side reads them (`pliDescribed`). Found and fixed on
  the way: (1) a BASED, CONTROLLED, or DEFINED array with computed bounds
  was marked broken with no message, so its statements were dropped and
  the program compiled clean (the survey's A.2 took that for working);
  it is NOTIMPL now, BASED's left to subtask 4. (2) The debugger named an
  array of structures' element's members `T(0)T.ID` (`pliLeaves` trimmed
  the structure's name from a name with subscripts); now `T(0).ID`.
  NOTIMPL, with messages: elements of computed length (`S(N)
  CHARACTER(N)`), unaligned bits, areas, INITIAL, a member with computed
  bounds of its own, whole-array assignment of an array, and whole arrays
  of structures. *Unconfirmed* (the manual doesn't say): an upper bound
  below its lower makes an empty dimension, not an error. Tests: sema's
  `dynarrays` golden; the corpus's `dynarray` (both optimizer modes, both
  paging modes; output worked by hand); `checks` in the `/CHECK` variants
  (a computed lower bound, an array of structures' bound, a member's own
  dimension); the debugger's `TestPLIDynamicArrays`. PLI-MANUAL.md's 5.4 (and
  16.5's list), PLI-INTERNALS.md's 17.2.
- **2026-12-01:** Subtask 4, REFER'd arrays and BASED arrays with computed
  bounds (A.2's gap 3). A BASED structure's member array may have REFER'd
  upper bounds (constant lower bounds), its elements scalars or
  structures, in the major or in a minor structure, members after it
  moving with its size; a level-1 BASED array or array of structures may
  have expression bounds. `Array.Owner` names whose dimensions are the
  computed ones and `AtReference` that they are worked out at each
  reference (`basedShapeOf`: expressions, or REFER objects through the
  reference's locator); elements, the bound built-ins, `/CHECK`, the
  later members' places (`referLength`), and ALLOCATE's size all use it.
  A scalar may be assigned to such an array of scalars whole, and GET and
  PUT take it whole (`elementCount` now takes the reference). Found and
  fixed: (1) a member of a minor structure took the minor's storage
  class, already cleared, so defaulted to AUTOMATIC (a REFER'd array in
  a minor structure was refused, and a BOUNDLOCAL was reported for a
  BASED structure); members now take the major's. (2) A structure whose
  size `sizeNode` couldn't find was broken with no message, its uses
  dropped (a REFER'd array of scalars did this, its element refused by
  `storageBits` for its computed bounds); the element is sized without
  its bounds, and such a structure is NOTIMPL with a message if nothing
  else was reported. Not yet: a non-constant lower bound or an
  expression bound without REFER in a member, a REFER'd array inside an
  array or with REFER inside it, INITIAL in one, a BASED array with
  computed bounds to an `X(*)` parameter, and the debugger, which marks
  such arrays unplaced. *Unconfirmed:* a REFER'd array's lower bounds
  must be constants here; the manual's REFER takes any extent, and
  govax may widen this if a program needs it. Tests: sema's
  `basedarrays` golden (and `refer.pli`'s REFER'd array, its NOTIMPL
  gone); the corpus's `referarr`, output worked by hand, in both
  optimizer and paging modes; `checks` in the `/CHECK` variants (a BASED
  and a REFER'd array's subscripts). PLI-MANUAL.md's 8.6 (and 5.4),
  PLI-INTERNALS.md's 17.3.
- **2026-12-01:** Subtask 5, the harness, and the I/O first. (1) The
  prompt: a probe showed a record READ of SYS$INPUT leaves a STREAM
  file's open line open, at the test console's terminal as from a
  procedure's data lines, the next PUT without SKIP going on in it, so
  PCALC shows a line after its prompt as fcalc does reading a file, and
  its SAY never ends a prompt's line itself (fcalc's PROMPT_ENDS is
  always false for PCALC on govax). `testdata/pcalc/prompt`'s PROMPT does
  it as PCALC will, and `TestPcalcPrompt` holds both transcripts to one
  file worked from the rules. (2) Long lines: GOVAX$PLIRTL reads a line
  whole wherever it comes from, and a record longer than the READ's
  VARYING variable is the ERROR condition (ONCODE 1999139), so PCALC
  reads into a 1,000-character variable and calls a line over 199, or
  that ERROR, LINELONG; `basics` and `errors` are held to their
  `.file.out`, as A.5 expected (no other script echoes a line of 126 to
  133 characters, where a terminal's record room would differ). (3)
  Numbers: `testdata/pcalc/digits` computes 300 values by the same
  G_floating operations in Fortran 90 and PL/I and writes them by ES and
  E at 12, 15, 16, and 17 digits and by F40.d and F(40,d);
  `TestPcalcDigits` found every one the same, so PCALC's display and
  SAVE's shortest round trip can follow fcalc's digit for digit. (VAX
  FORTRAN 77 has no ES: the FORTRAN side is a Fortran 90 source.) (4)
  `oneshot.com` takes its image from `CALC$IMAGE` (FCALC.EXE when
  undefined); fcalc's milestone passes unchanged. (5)
  `TestPcalcMilestone` (internal/console) builds PCALC from
  `internal/pcalc/src` (compiles.txt, each `PLI/G_FLOAT`, the include
  files copied beside the sources) both ways and in both paging modes,
  runs every fcalc script with the name mapped (`pcalcName`; the prompt at
  a line's start, `%FCALC-`, `-FCALC-`, the SAVE and LOG headings), holds
  the files written and `oneshot.com` (with CALC$IMAGE) to fcalc's, and
  compares by value only the lines `pcalcDifferences` lists (empty); it
  skips until PCALC has a main program. `TestPcalcCompiles`
  (internal/dclcmd) compiles every PCALC source three ways, skipping
  until there is one; `TestPcalcHarness` checks the mapping on every
  shared expected file. Sharding was left out: fcalc's whole run is 7
  seconds a build, and each build is a subtest of its own in its own
  process; it can be added if PCALC's is slow. Also seen, not a bug of
  this phase: an unlabeled LEAVE leaves the innermost DO group, a
  `DO; ... END;` among them (PL/I's rule), which PCALC's loops must
  remember (PROMPT's comment says so).
- **2026-12-01:** Subtask 6, platform, kinds, messages, values: the port
  begins, in `internal/pcalc/src` (`compiles.txt` lists the sources:
  PCPLATFORM, PCMESSAGES, PCVALUES). FCKINDS, constants only, is
  `pckinds.inc` alone: whole numbers by `%REPLACE`, floating ones STATIC
  FLOAT BINARY(53) with INITIAL (A.4). Choices made: a VALUE is
  `1 VALUE, 2 Z, 3 RE, 3 IM, 2 ERR`, its Z the shape of a two-member
  template, CNUM, so the C_ routines take a value's Z or (later) a
  matrix's cell; every procedure making a VALUE builds it in a local and
  assigns its result parameter last, so `CALL V_ADD(A, A, A)` is safe;
  ENTRY declarations take structure descriptors from preprocessor
  variables (`%VALUE_D`, `%CNUM_D`); each file's state is an EXTERNAL
  structure (`PCMSG`, `PCVAL`) in its include file, reached by qualified
  names; an OPTIONAL argument becomes a second procedure (FAIL and
  FAIL_TEXT, REPORT and REPORT_SHOWN, FORMAT_VALUE and FORMAT_BESIDE);
  PCALC's output is a STREAM file of its own, SCREEN, on SYS$OUTPUT,
  every record started by SKIP, a prompt's left open; numbers' text is
  parsed by hand (TO_INTEGER), since an assignment of a string to a
  number is warned of. Found: (1) VAX-11 PL/I's SELECT has no expression
  of its own (LEFTOUT), so each WHEN is a test (A.3's table meant this);
  (2) a floating constant must fit its own type's range, so 1E300 is
  written 1.0000000E300 (eight digits make it G_floating), and a
  constant has at most 34 digits (EPS written in 32); (3) COPY with a
  computed count is NOTIMPL outside an assignment or a PUT, written
  around by assigning first: left to the errata. Tests: the twin drivers
  (`testdata/pcalc/drivers/values.f90` on fcalc's FCVALUES and
  `values.pli` on PCALC's, `TestPcalcModules`): 2,000 lines of every
  operator, comparison, and function between twelve values, every format
  at four digit counts, every base, and the messages, the same line for
  line; `TestPcalcCompiles` compiles the three files three ways, silent.
- **2026-12-01:** Subtask 7, arrays, lexer, tree: PCARRAYS, PCLEXER,
  PCTREE. A QUANTITY is fcalc's (ROWS, COLS, S a VALUE by LIKE, E a
  POINTER), its elements a BASED BLOCK with `CELL(BLOCK_SIZE
  REFER(COUNT))` (subtask 4's), in Fortran's column order, each cell a
  CNUM's shape so the C_ routines take one; fcalc's ARRAY_OF of a Fortran
  array becomes NEW_ARRAY, the cells filled, then FINISH_ARRAY (each
  element CLEANed, one element made a scalar). A TOKEN and a NODE are
  BASED templates; the parser's functions return POINTERs; an OPTIONAL
  argument again a second procedure (OPERATION and OPERATION2); a token's
  number is read by GET STRING ... LIST, held to FTNRTL's READ to 17
  digits by the parse twins. Found and fixed: `Q->N = P->N` (a BASED
  structure, or a BASED scalar in a multiple assignment, assigned through
  two locators) generated no code: ir took an assignment of a symbol to
  itself for one that does nothing, which a BASED symbol's two references
  needn't be (`sameStorage`); corpus `basedcopy`. Tests: twin drivers
  `arrays` (made from elements, the in-use count, the display: columns,
  a tiny part shown as zero, a too-wide row in groups, LIST's long line)
  and `parse` (57 lines of every token, operator, precedence, range,
  based number, and error: tokens to 17 digits, each tree and its copy,
  the nodes left in use), both written by `genparse.py` from one list
  of lines so the twins can't drift.
- **2026-12-01:** Subtask 8, symbols and functions: PCSYMBOLS (the two
  binary search trees of BASED entries, entries added and removed through
  POINTER parameters that are the caller's ROOT or a parent's LEFT or
  RIGHT, the callbacks EACH_VARIABLE and EACH_FUNCTION taking ENTRY
  parameters, internal procedures allowed) and PCFUNCS (the table an
  array of structures with an INITIAL list per member; every function).
  APPLY_BUILTIN takes the arguments' parts as two `(*) FLOAT BINARY(53)`
  arrays, since an array of structures with `*` bounds is NOTIMPL, and
  makes them VALUEs again in an AUTOMATIC array whose bound is computed
  at entry (subtask 3), in a begin block whose internal procedures are
  the list functions; KTH's quickselect recurses on parts made in begin
  blocks and passed to its own `X(*)`. Fortran's FRACTION and EXPONENT
  become POWER_OF_TWO (halving and doubling, exact), ANINT NEAREST, and
  RANDOM_NUMBER MTH$RANDOM with a seed PCALC keeps (A.3). Found and
  fixed in the compiler: (1) an internal procedure's MACRO name is its
  outer routine's, a period, and its own, and past 31 characters MACRO
  refused it (OUTOFPHASE or ILLSYMLEN; LONGNAMES.A_RATHER_LONG_PROCEDURE_NAME
  failed, so any long internal name did): such a name is now as much of
  the outer as fits and `.$R<line>C<column>`, unique in a compilation,
  an ENTRY statement's too; (2) a VARYING dummy argument made of a `||`
  of two `CHARACTER(*) VARYING` values took the `||`'s room, up to 65,534,
  as its maximum, a descriptor's word overflowing: capped at 32,767. Both
  in corpus `longnames`. Tests: twin drivers `symbols` (the trees deep,
  every kind of removal, callbacks, constants, functions, the counts after
  clearing) and `funcs` (every built-in on twenty values, each angle mode,
  pairs, lists: 2,414 calls the twins read from `funcs.dat`, which
  `genfuncs.py` writes with them; straight-line twins took FORTRAN two
  and a half minutes to compile, a data file a second), all the same
  line for line. `rand` is compared only where it fails.
- **2026-12-01:** Subtask 9, polynomials and matrices: PCPOLY (roots by
  Durand-Kerner, POLY, POLYVAL; fcalc's CYCLE a `NEXT_GUESS: ;` before the
  loop's END, which can't be labeled) and PCMATRIX (the table of 26
  functions and every one; the product, solves, powers). fcalc's array
  language becomes element loops on AUTOMATIC arrays of CNUMs made in
  begin blocks once their bounds are known (`1 W(N, N) LIKE CNUM`),
  passed whole to `1 Z(*, *) LIKE CNUM` parameters; a section such as
  `W(:, J)` given to MERGE_SORT is copied out and back. The survey was
  wrong that only REAL, AIMAG, CMPLX, and CONJG touch COMPLEX: FCMATRIX's
  safe-band product and eigenvalue iteration use COMPLEX's operators,
  whose product VMS FORTRAN computes by OTS$MULCG_R3, each part rounded
  once from its exact value, and ABS and SQRT, MTH$CGABS and MTH$CGSQRT.
  PCALC's CMUL computes the parts in H_floating, where a product of two G
  numbers is exact, and rounds to G as it stores them; MTH$CGABS and
  MTH$CGSQRT are called directly; a complex number times or divided by a
  real one is done part by part, as FORTRAN does. Unconfirmed: CMUL's
  difference of products is rounded to H's 113 bits before G's 53, a
  double rounding that OTS$MULCG_R3's single one could differ from in a
  last bit in rare cases; the twins show none. *(Resolved in Phase 135:
  VMS's OTS$MULCG_R3 rounds each product before the sum, bit for bit on
  96 pairs, and CMUL now does the same in G_floating.)* Fortran's SUM and
  DOT_PRODUCT are sums from the first term, in that order. IS_ZERO, which
  FCPOLY and FCMATRIX each keep privately, is PCVALUES' once: an external
  procedure's name is the whole program's (LINK found it twice). Found
  and fixed in the compiler: (1) an array of structures with `*` bounds
  was NOTIMPL; it is taken as an array of scalars is, the descriptor's
  element the structure, its members' places dynamicElem's (PLI-MANUAL.md's
  7.6, PLI-INTERNALS 17.4; corpus `starstructs`; goldens `stararrays`,
  `structparams`); (2) an MTHRTL or OTS$ result stored in an enclosing
  block's variable had its R0 overwritten by the block's link
  (`XNORM = SQRT(S)` in HESSENBERG's begin block): the registers are held
  while the place is made (`storeResult`; corpus `uplevelmath`); (3)
  RECURSIVE, which PLI-MANUAL.md said was ignored, was NOTIMPL; now ignored
  (`recurse`'s ACK says it; golden `notimpl`). Tests: the `matrix` twins,
  182 calls (every function, the product, `\`, `/`, `^`, on matrices of
  whole numbers, fractions, complex numbers, 1E150 and 1E-150 parts, and
  every error) read from `matrix.dat`, which `genmatrix.py` writes, 372
  lines the same at 15 digits; `TestPcalcCompiles` with PCPOLY and
  PCMATRIX.
- **2026-12-01:** Subtask 10, the evaluator: PCEVAL. fcalc's OPTIONAL
  frame argument becomes a POINTER to a BASED FRAME, NULL() outside a
  function; a call's frame is an AUTOMATIC structure of CALL_USER's, its
  address passed down, so each level of a recursive function has its own.
  The arguments of a call are evaluated into an array of QUANTITYs made in
  a begin block of the call's count and passed whole to `1 ARGS(*) LIKE
  QUANTITY` (subtask 9's extension), which APPLY_MATRIX takes as it is; a
  matrix literal's parts the same way, the literal's mismatch and release
  routines internal procedures of the begin block. fcalc's index lists,
  allocated arrays of positions, are a BASED INDEXES whose COUNT is its
  REFER, freed by the caller; the call depth, module state, a STATIC
  variable declared beside the procedures. A COMBINE or UNARY result is
  NEW_ARRAY's cells filled with values, no FINISH_ARRAY, as fcalc's
  NEW_ARRAY result is used without ARRAY_OF; PICKED and SECTION use
  FINISH_ARRAY where fcalc uses ARRAY_OF. Names to watch in PL/I: an
  include's `%REPLACE WIDTH BY 132` turned a local WIDTH into a constant,
  QUANTITY's member E made a local E ambiguous, and inside a begin block
  declaring `ARGS(N) LIKE QUANTITY` an outer `S` meant ARGS' member S
  (the innermost declaration wins): renamed. Tests: the `eval` twins, 179
  commands from `eval.dat` (expressions, variables, functions, element
  assignments, EVALUATE_WITH, KNOWN_FUNCTION, every error with its line
  and column), 523 lines the same; no arrays or nodes left in use.
- **2026-12-01:** Subtask 11, numeric methods: PCNUMERIC (SOLVE by the
  secant method and Brent's, INTEGRATE by adaptive Gauss-Kronrod, DIFF by
  Ridders', ROOTS; the readers of commands' parts PCPLOT will use).
  fcalc's `read: do ... exit read` blocks are labeled DO groups left by
  LEAVE; its CYCLE a `NEXT_PART: ;` before the END; its internal
  procedures of internal procedures (SCALAR_OF, REAL_VALUE_AT, KRONROD,
  DIFFERENCE, APART) internal procedures of the external ones; its
  allocatable piece arrays AUTOMATIC arrays of MAX_PIECES; SUM and MAXLOC
  loops from the first; SIGN(TOL, XM) an IF; ROOTS' growing list a BASED
  block of CNUMs with a REFER'd count. QUADPACK's 33-digit constants need
  E0 to be FLOAT DECIMAL (34 digits): without it a constant is FIXED
  DECIMAL, 31 at most (CONSTBIG). fcalc's WIDTH is SPAN (PCMESSAGES.INC's
  `%REPLACE WIDTH`). Found and fixed in the compiler: `IF (FA > 0) = (FB >
  0) THEN` was parsed as an assignment to an array named IF, a reference
  followed by =; a THEN after an operand at parenthesis level 0 can't be
  in an assignment's expression, so such a statement is now an IF
  (`thenAfterOperand`; parse golden `keywords`; corpus `ifparen`).
  Tests: the `numeric` twins, 77 command lines from `numeric.dat`, the
  same 223 lines. At 15 digits INTEGRATE's tolerance, 10^-16 of the
  integral of |f|, can't be met, and every integral ran to all 200 pieces
  (24 seconds); the driver's DIGITS line runs the integrals at 12, fcalc's
  default, and one at 15 (5 seconds). Go's test cache doesn't see files a
  child process reads (`testproc.Isolate`): a changed driver's data needs
  `-count=1`.
- **2026-12-01:** Subtask 12, plots and state files: PCPLOT (TABLE and
  PLOT) and PCSTATE (settings' lines, FILE_NAME, files of commands, SAVE,
  LOG). fcalc's allocatable cells and points are BASED arrays declared
  outside the procedures, their bounds STATIC variables there, set before
  each ALLOCATE, so every procedure of the file sees the same arrays (a
  BASED array with computed bounds can't yet be passed to a `*` bounds
  parameter); fcalc's array of EXPRESSIONs an array of structures passed
  to `1 LIST(*) LIKE EXPRESSION`; NINT NEAREST_WHOLE (a half away from
  zero, exactly); the graph's rows CHARACTER(MAX_WIDTH), shown with
  three-argument TRIM, which trims only the right. Files (A.5): eight
  FILE constants PCIN1 to PCIN8 in an array of FILE VARIABLEs, LIB$FIND_FILE
  for a file's full name (NOFILE, and FILELOOP against the names
  running), a record READ into 1,000 characters with ON ERROR for a line
  too long, ENVIRONMENT(APPEND) for LOG, SYS$NUMTIM for the time, and
  SAVE's shortest round trip by E format and GET STRING LIST at 15, 16,
  and 17 digits. Not done: fcalc's INQUIRE OPENED= also says a file open
  for LOG or SAVE is open; PCALC asks only of the files running. In
  PL/I: ALLOCATE takes one variable (the 1983 manual's 9.5.3), LABEL is a
  word to avoid as a procedure's name, and a `*`-length string array
  can't have `*` bounds yet. Found and fixed in the compiler: (1) a BASED
  array declared outside every procedure with expression bounds crashed
  the compiler (its bounds were never analyzed; `dynamicBounds` on the
  file's block; corpus `filebased`; PLI-MANUAL.md's 5.3); (2) a `||` of two
  `CHARACTER(*) VARYING` values written by PUT gave its item's descriptor
  a length past 65,535 (`concat`'s room capped at 32767; corpus
  `longnames`; IR goldens `functions`, `strfns`). PLI-INTERNALS 17.5 has
  both, and subtask 11's. Tests: the `plot` twins (49 command lines, the
  same 367 lines) and the `state` twins (74 command lines, the same 208
  lines, the headings' times masked).
- **2026-12-01:** Subtask 13, the main program: PCALC.PLI, fcalc's FCALC,
  its internal procedures sharing the session's variables as fcalc's
  CONTAINed ones do (EXECUTE, RUN_LINE, FILE_COMMAND, RUN_FILE, the
  commands); fcalc's STATEMENT is EXPRESSION_LINE and RUN RUN_LINE. Every
  script of fcalc's passes (`TestPcalcMilestone`): eleven scripts in four
  builds (/OPTIMIZE and /NOOPTIMIZE, paging off and on), the files they
  write held to `testdata/fcalc/expected`, and `oneshot.com` with
  CALC$IMAGE naming PCALC; `pcalcDifferences` stays empty, every number
  fcalc's to the digit. Two differences found: (1) a long line echoed
  after the prompt: fcalc's transcripts are laid out as at a terminal,
  where the READ ends the prompt's record and the echoed line starts one
  of 132 characters, while PCALC's prompt is always left open (subtask 5:
  PROMPT_ENDS is false on GOVAX$PLIRTL), and SAY gave its first record
  only RECORD_ROOM less the prompt, 125, as fcalc does reading a file.
  SAY now gives it 132, the prompt's line growing to 139 in SCREEN's 255
  (RECORD_ROOM is gone; the prompt probe's own SAY keeps the 125 it
  documents of a program that keeps to a record). (2) The harness mapped
  SAVE's and LOG's headings only at a line's start; a saved file run under
  SET ECHO shows its heading after the prompt, mapped now too. Each build
  of PCALC (15 compilations, MACRO, LINK) and its eleven scripts takes
  about 6 seconds.
- **2026-12-01:** Subtask 14, every build mode and the tools: A.9's
  fourth question settled as fcalc's milestone has it, `/CHECK=ALL` and
  `/NOOPTIMIZE/DEBUG=ALL` (paging off) beside the four, each running every
  script, the files, and oneshot.com (`pcalcModes`); all six pass, about 6
  seconds each. `TestPcalcTools` compiles each file
  /LIST/CROSS_REFERENCE/SHOW=ALL/MACHINE_CODE=AFTER without a message, its
  listing holding the storage maps, cross references, and code. The
  debugger session, `testdata/pcalc/pcalcd.com` and `pcalcd.dbg`
  (`TestPcalcDebugger`, as fcalc's `TestFcalcDebugger`), found three gaps,
  fixed (PLI-INTERNALS 17.6, PLI-MANUAL.md 16.5): (1) names declared outside
  every procedure weren't in the debug table (each external procedure's
  part now starts with them, its own hiding them); (2) a BASED template
  with no pointer had no line, so `P->NODE.KIND` fell to MACRO's
  expressions (it has one now, placed by `P->`); (3) a chain of `->` was
  cut at the first arrow (now the last, outside parentheses). Test:
  `internal/debugger`'s `TestPLIOutsideAndChains`. The session's expected
  log was written by a run and checked by hand, line by line, against the
  program's state, as fcalc's was. Its echoed `pcalc> fact(3)` comes
  after the session (a PL/I stream line is written when it ends).
- **2026-12-01:** Subtask 15, shipping: `internal/pcalc` (the sources,
  include files, `buildpcalc.com`, and `pcalc.exe` embedded),
  `internal/pcalc/build` (the image built in memory, PL/I compiled with
  its include files from the same tree and its `%INCLUDE` modules from
  `internal/pli/sysdef`, every time and name fixed), `mkpcalc` (`go
  generate ./internal/pcalc`), `TestCommittedImage` and `TestImageShape`
  (GOVAX$PLIRTL, MTHRTL, LIBRTL, LBRSHR). The system volume has
  SYS$SYSTEM:PCALC.EXE and `[SYSHLP.EXAMPLES.PCALC]` (the sources, the
  include files, BUILDPCALC.COM); SYLOGIN.COM defines `PCALC`; HELP PCALC
  is a short topic pointing to HELP FCALC (A.9's answer 2), and PCALC's
  own HELP shows FCALC's, line for line as DCL's
  (`TestPcalcOnSystemVolume`, which also builds and installs PCALC with
  BUILDPCALC.COM and runs `complex.in` on the new image). PLI-MANUAL.md's
  section 18, MANUAL.md (the volume's directories, the calculator's
  section, Appendix E), PLI-INTERNALS 17.7, CLAUDE.md's map. Found and
  fixed: the committed-image check failed one build in five, the compiler
  not reproducible. CSE's choice between two equally large computations
  first used in one statement fell to a Go map's order (`commonOnce`; the
  key text breaks the tie now; `TestCommonSubexpressionsSameEveryTime`);
  ten builds of the image then agreed, byte for byte. Also: the
  repository's `.gitignore` ignores `*.out`, so `git add -A` had left out
  subtask 5's `prompt.out` and Phase 131's five optimizer kernels'
  expected files, which TestPLIPrograms reads: committed in subtask 14.
- 2026-12-02 — After the phase: PCALC's prompt at a real terminal. Run
  at a terminal, PCALC showed no prompt before the first line typed, and
  `pcalc> 10 + 6i` after it: SCREEN was a plain STREAM OUTPUT file, whose
  line PL/I writes only when it ends, so the prompt waited for the next
  SKIP, after the reply. A.5's rule ("a record READ leaves the prompt's
  line open, at the terminal as from a procedure's data lines") held for
  the program's line but not for the screen, and every test typed its
  lines with SET ECHO, so the transcripts couldn't tell. The manual's
  17.2.2 writes a *print* file on a terminal at the end of each PUT (the
  RTL's FLUSH_LINE did, for SYSPRINT), so SCREEN is declared PRINT now,
  with a null ON ENDPAGE(SCREEN) in SAY and SAY_MORE (an ON-unit lasts
  only while its block is active; the twin drivers use PCMESSAGES
  without PCALC's main program), or a form feed would start a page every
  60 lines. Two RTL fixes came with it: a terminal line shown whole that
  nothing ended (a SKIP with no reply since, as SAY('') at the input's
  end) is ended by an empty '+' record, the carriage return its '$' left
  off (PLIG$$WRITE_LINE); and a message the main procedure's default
  handling lets out (UNDERFLOW's warning, a condition resignaled for VMS
  to report, not SS$_UNWIND) ends such a line as a reply does
  (PLIG$$MARK_REPLIED, global now), or that '+' was a blank line after
  FLOUND's and FINERR's messages. Both unconfirmed. PLI-MANUAL.md's 10.8 said
  every PUT to a terminal was written at its end; it says a print file's
  now. `TestPcalcPromptsBeforeReading` types FCALC's and PCALC's lines a
  read at a time and checks the screen ends in the prompt at each read
  (it fails as the user's transcript did with SCREEN STREAM OUTPUT).
  Then, at the author's terminal, one difference from fcalc was left: a
  blank line after EXIT. A record READ (PLIG$READ, PCALC's way of reading
  a line) didn't mark the terminal's line ended as a GET does, so at the
  image's end the prompt's line, already ended by the reply's Return,
  got the empty '+' record too, which govax's terminal shows as a blank
  line; a successful READ at a terminal marks it now. With that right,
  HELP's first line, empty, vanished: SAY went on in the prompt's line
  (PROMPT_ENDS was always no), and an empty rest of a line the reply has
  ended writes nothing. PROMPT_ENDS asks LIB$GETDVI whether SYS$INPUT is
  a terminal now, as fcalc's does, so at a terminal SAY starts a line of
  its own, as fcalc's does; reading a file, nothing changes. The test
  compares PCALC's whole terminal session with FCALC's as well, which
  catches the blank line after EXIT.
  Found the same day, outside PL/I: `RUN SYS$SYSTEM:` (no file name)
  said `-SYSTEM-F-ABORT`, where VMS says `-CLI-E-IMAGEFNF, image file not
  found ...[SYSEXE].EXE;`. RMS's opens of one file took an empty name as
  `*` (ods2's Glob, DIRECTORY's default), so the activator matched every
  image in SYSEXE; they take it as a name now (`openMatches`;
  `TestSystemNames`).

## Where things stand

Phase 133 is done: PCALC runs every one of fcalc's scripts in six
builds, every number fcalc's to the digit, and ships; at a terminal its
session is fcalc's, line for line (2026-12-02). Left for later:

- **The compiler**: an array of `*`-length strings with `*` bounds, a
  BASED array whose bounds are computed passed to a `*` bounds parameter,
  a member with `*` bounds or a `*` extent in a structure parameter, and a
  computed-length COPY outside an assignment or a PUT are each NOTIMPL;
  PCALC writes around each. *(Resolved in Phase 135 but the COPY, which
  is its A.2.1; PCALC keeps its ways round.)*
- **CMUL's double rounding** (subtask 9): the H_floating difference of
  two exact products is rounded to 113 bits, then to 53, where
  OTS$MULCG_R3 rounds once; no twin or script shows a difference, but it
  is unconfirmed. *(Resolved in Phase 135: OTS$MULCG_R3 rounds each
  product; CMUL now computes as it does.)*
- **FILELOOP**: fcalc's INQUIRE OPENED= is true of a file open for LOG or
  SAVE too; PCALC asks only of the files running.
- **The debugger** flattens a file's declarations into each external
  procedure's part of the table, so a member name a file-level structure
  and a procedure's both have is ambiguous unqualified, where PL/I would
  take the procedure's. *(Resolved in Phase 135, subtask 15: the file's
  declarations are a block of their own.)*
- **PHASE-137's VMS round** builds PCALC on the simh VAX from its `.MAR`
  files (carried forward).
