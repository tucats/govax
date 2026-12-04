# Phase 135 — the PL/I errata

**Status:** planned 2026-12-02, at the author's request, between GET and PUT
DATA (Phase 134) and the close-out, which became Phase 137 the same day
(`PHASE-137 - PLI close-out.md`, its VMS round `testdata/pli137`). Subtask 1,
the survey (Part A), was written with the plan and reviewed by the author the
same day ("The author's answers"): the survey's recommendations accepted,
COMPLEX split off as **Phase 136** (`PHASE-136 - PLI COMPLEX.md`), and the
run-time library renamed **PLIGRTL** (subtask 2). Needs Phase 134. Part of the PL/I program laid out in `PHASE-119 - PLI support.md`.
**Done 2026-12-02** ("Where things stand" is the follow-up list).

## Goal

A complete, sorted **to-do list** of what the PL/I program (Phases 119 to 134)
left behind, and as much of it done as the author chooses, before the close-out
holds the whole program to VMS:

- **every NOTIMPL** the compiler still reports, found by reading `internal/pli`
  for `notImpl` and by compiling a probe of each form (A.1 to A.3);
- **every deferred item** in a PL/I phase's "Where things stand" not yet marked
  resolved (A.4 to A.7);
- **what PCALC wrote around** to be written at all (A.5);
- **the probes** still to run on the simh VAX, and those worth writing (A.8);
- **the extensions to VAX-11 PL/I** worth taking from IBM's PL/I, as GET and PUT
  DATA were (A.10): COMPLEX data among them, which PCALC carries by hand.

Each item ends in one of these places, as Phase 113's did: **done** here, with
a test; **its own phase**; **a probe** (for this phase's round or Phase 137's);
**measured and left**; **not planned** (by decision, with the reason); or
**already resolved**, marked where it was written ("*(Resolved in Phase 135.)*").

## Non-goals

- The VMS round, PLI-MANUAL.md's and PLI-INTERNALS.md's finishing, and the test
  suite's timing check: Phase 137's.
- COMPLEX data: Phase 136's (A.10 C1). *(Resolved in Phase 136.)*
- The choices no VAX-11 PL/I can settle (there is none to run): Phase 137 lists
  them; A.9 only counts them.
- FORTRAN's errata (Phase 113 had them); the few non-PL/I items here are those
  the PL/I phases found (A.11).

## What exists

- The whole PL/I program; PCALC shipped; GET and PUT DATA as the model for an
  extension: accepted without remark, a chapter-19 entry in PLI-MANUAL.md, rules from
  IBM's *Enterprise PL/I for z/OS Language Reference* fitted to VAX-11 PL/I and
  each fitting marked **govax**.
- `testdata/pli130`, a probe written and rehearsed on govax but not run on the
  VAX (A.8).

## Where things stand

Done 2026-12-02: the rename, every A.3 defect, A.1.1 to A.1.7, A.2's
forms but A.2.2 and A.2.8, the extensions of groups A and B and C2 to C4,
the probe round P1 to P3 on the simh VAX, the debugger's reach, and the
small fixes, each marked in Part A where it was listed and in the phase
doc it came from. Left, the follow-up list (PLI-INTERNALS.md's 19.13 says
the same for a reader of the compiler):

- **Still NOTIMPL**: A.1.2's BASED and CONTROLLED arrays of computed-length
  strings; A.1.3's remainder (a sized member in an array of structures, a
  union, or a sized array; BASED without REFER, CONTROLLED, and DEFINED
  structures' computed members; `BIT(*)` and `CHARACTER(*) VARYING`
  members); A.1.4's BASED arrays and sized structures; A.1.8 whole; A.2.1
  in a declaration's extents and a DO's limits; A.2.2; A.2.5's
  pseudovariables and whole arrays of computed bounds; A.2.8; A.2.10's
  non-integer iteration factor.
- **Extensions left**: a cross section as an argument; DAYS, DAYSTODATE,
  SECS, SECSTODATE; condition prefixes and SIZE; a compound assignment's
  target with a function reference.
- **Measured and left**: A.1.9, A.4.3, A.6.4, A.6.5. **Not planned**:
  A.4.4, A.4.5, A.6.6, A.7.1, A.7.2 (answer 5); A.7.3 not taken up. **Recorded**:
  A.4.6 (PLIG$ERROR's code 2 left in place, unused) and A.4.7.
- **The debugger** can't place a BASED array of computed bounds, a REFER'd
  structure, or a DEFINED variable whose base is through a pointer, has
  computed subscripts, or is in an array of structures, or whose POSITION
  is computed.
- **Unconfirmed, for Phase 137's list** (each in its log entry and PLI-MANUAL.md's
  chapter 17 or 19): `/CHECK=BOUNDS`'s PLI$_SUBRANGEn for an array copy;
  a DEFINED variable's fit unchecked; the AREA(*) descriptor's class and
  type; the structure dope vector; ComplexDivScaled's power and D and F
  taken as G's code; FORTRAN's part-by-part division by a REAL; the
  extensions' fittings (CENTER, TALLY, compound targets, an unhandled
  CONDITION, ONCHAR's position, STRINGRANGE's return); SET BREAK's rule for
  a shared name.
- **COMPLEX** (C1, and P4) is Phase 136's. *(Resolved in Phase 136; P4
  wasn't needed, mth77 holding MTHRTL's complex routines already.)*

# Part A — the survey (subtask 1, 2026-12-02)

How it was made: every `notImpl` call in `internal/pli` (113 sites, nearly all
in `sema`), every `LEFTOUT` and `NOTATTR` report, and every "Where things stand"
of Phases 119 to 134, then about 110 one-line programs compiled with
`govax pli --no-object` to see which forms still fail and how. The 1983 manual's
Table 19-1 was compared name by name with `sema/builtins.go`. IBM's manual
(`IBM_PL1_Language_Standard.txt`) was searched for each extension named in A.10.

Sizes are rough: **S** an afternoon, **M** a subtask, **L** several subtasks or
a phase of its own.

## A.1 Arrays and strings sized when the program runs (the chief gap)

VAX-11 PL/I evaluates an AUTOMATIC variable's extents at block entry (the 1983
manual's 10.1.1), and a parameter may have `*` extents and bounds (13.1.8). The
common cases work now: Phase 133's subtask 3 did AUTOMATIC arrays of scalars
with computed bounds, subtask 4 BASED arrays and REFER'd bounds, subtask 9
arrays of structures with `*` bounds, Phase 130 `*` bounds of scalars and
`CHARACTER(*) VARYING` and `BIT(*)` parameters. What compiles today, by probe:

| Form | Today |
|---|---|
| `DCL A(N) FLOAT` (AUTOMATIC, N a parameter) | works, elements, PUT, a scalar assigned |
| `DCL C CHAR(N)` (AUTOMATIC) | works, compared and concatenated |
| `DCL 1 A(N), 2 X FLOAT, 2 Y FLOAT` | works |
| `DCL X(*) FLOAT` parameter | works for elements, arguments, the bound built-ins |
| `DCL 1 Y(*), 2 X FIXED` parameter | works |

What doesn't (each `%PLIG-E-NOTIMPL` now):

1. **Whole arrays of computed or `*` bounds used whole** (`sema/arrays.go:528`,
   `:534`; `sema.go:486`, `:636`, `:642`): `A = B` with either of computed
   bounds, an array of `*` bounds as a target (`A = 0` with `A(*)`), PUT and
   GET of a `*` array, DESCRIPTOR of one (`entries.go:482`). The loop the
   constant-bounds case expands to needs its bounds from the descriptor or the
   frame. **M.** *(Resolved in Phase 135, subtask 4, for arrays of
   scalars; a whole array of structures of computed bounds as a target is
   left with A.1.3.)* *(Resolved in Phase 135, subtask 6, for arrays of
   structures, of every storage class and `*` bounds.)*
2. **Arrays of strings of computed length with computed or `*` bounds**
   (`arrays.go:641`, `:663`): `DCL A(N) CHAR(N)`, `DCL A(*) CHAR(*)` — the
   element size is a run-time stride. PCALC wrote around the `*` one. **M.**
   *(Resolved in Phase 135, subtask 5, for AUTOMATIC arrays, of constant
   bounds too, which were a COMPILERBUG, and `(*) CHARACTER(*)`
   parameters; a BASED or CONTROLLED one stays NOTIMPL.)*
3. **Structures with computed or `*` extents in a member**
   (`structures.go:476`, `:598`): `DCL 1 A, 2 X(N) FLOAT`, and a structure
   parameter whose member has `*` bounds or a `*` length. The member offsets after
   such a member become run-time sums. PCALC wrote around the parameter one.
   **M to L.** *(Resolved in Phase 135, subtask 6: AUTOMATIC structures,
   and structure parameters by govax's dope vector. Left NOTIMPL: such a
   member in an array of structures, a union, or a sized array; arrays of
   sized strings; BASED (non-REFER), CONTROLLED, and DEFINED structures'
   computed members; `BIT(*)` and `CHARACTER(*) VARYING` members.)*
4. **INITIAL of an array of computed bounds** (`arrays.go:667`,
   `structures.go:507`): `DCL A(N) FLOAT INIT((N)0)`. **S.** *(Resolved
   in Phase 135, subtask 4, for AUTOMATIC arrays of scalars; a BASED
   one's, made at ALLOCATE, and a structure's stay NOTIMPL.)*
5. **CONTROLLED and DEFINED arrays of computed bounds** (`structures.go:608`,
   `:612`; `decl.go:231`), and AUTOMATIC AREAs of computed size
   (`decl.go:424`). **M.** *(Resolved in Phase 135, subtask 5: arrays of
   scalars and of structures; AUTOMATIC AREA(n) scalars. A CONTROLLED
   structure's member array of computed bounds is A.1.3's.)*
6. **A BASED array of computed bounds given to a `*` bounds parameter**
   (`args.go:213`), and a packed array of bit strings to one (`:222`): it needs a
   descriptor made from the BASED declaration's bounds. PCALC wrote around it
   (its plot arrays are file-level BASED). **S to M.** *(Resolved in
   Phase 135, subtask 4: the descriptor made at the call; the packed
   array by an aligned dummy copy. PCALC keeps its way round, being
   VAX-11 PL/I either way.)*
7. **AREA(*) parameters** (Phase 126's list): NOTIMPL, and the message is wrong
   — `DCL X AREA(*)` reports "an array of CHARACTER(*) VARYING" (A.3).
   *(Resolved in Phase 135, subtask 5, by the User's Manual's descriptor:
   the extent in DSC$W_LENGTH, then the address.)*
8. **Arrays of unaligned bit strings with computed or `*` bounds**
   (`arrays.go:639`, `:661`, `structures.go:867`); a REFER'd bit string or
   VARYING string (`decl.go:374`); REFER in an array of structures or a union,
   REFER'd strings in a REFER'd array, SIZE of a REFER structure
   (`refer.go`, `storagefns.go:36`). **M** together; rare in practice.
9. **A `BIT(*)` value's temporaries** take 4 KB of the frame, the most a bit
   string can be (Phase 130); a room sized when the program runs would do.
   **S**, measured and left unless the author wants it.

## A.2 Other VAX-11 PL/I forms still NOTIMPL

1. **Strings of a computed length outside an assignment, a PUT, or a RETURN**
   (`convert.go:736`): `IF COPY('A',N) = C`, `IF HIGH(N) = C`, a
   `RETURNS(CHARACTER(*))` function in a comparison or as an argument. The room
   on the stack must be given back on each of a branch's edges (Phase 124). PCALC
   wrote around it. **M.** *(Resolved in Phase 135, subtask 7: CALL
   arguments, and the tests of IF, WHEN, and DO's WHILE and UNTIL, the test's
   value computed before its branch; a declaration's extents and a DO's limits
   stay NOTIMPL.)*
2. **An ENTRY statement whose RETURNS differs from its procedure's**
   (`entries.go:140`), and a function entry of a subroutine. **M.**
3. **An element of a label array with a computed subscript as a value**
   (`L = M(I)`, `scope.go:509`). `GOTO M(I)` works. **S.** *(Resolved in
   Phase 135, subtask 7.)*
4. **A CALL of a qualified reference** (`CALL S.E`, an ENTRY member,
   `scope.go:557`). **S.** *(Resolved in Phase 135, subtask 7, with an
   array of structures' member by either form, `T(2).G` or `T.G(2)`.)*
5. **PUT STRING to a `CHARACTER(*)` parameter, a pseudovariable, or a whole
   array of computed bounds** (`stream.go:185`–`208`); **a pseudovariable as a
   GET's target** (`GET LIST(SUBSTR(C,1,2))`, `stream.go:339`). **S to M.**
   *(Resolved in Phase 135, subtask 7, for `CHARACTER(*)` parameters. The
   pseudovariables, and a whole array of computed bounds, are left: each
   needs a compiler temporary that sema has no way to make without its
   showing in the map, the cross reference, and the debugger's table.)*
6. **STRING of a structure of bit strings with arrays in it**
   (`overlay.go:191`). **S.** *(Resolved in Phase 135, subtask 7.)*
7. **DIVIDE in a STATIC array's bounds** (`arrays.go:336`). **S.**
   *(Resolved in Phase 135, subtask 7: DIVIDE of integer constants folds
   in any bound.)*
8. **Record I/O**: a computed Boolean in OPEN's or CLOSE's ENVIRONMENT list
    (`environment.go:208`), DEFAULT_FILE_NAME and IGNORE_LINE_MARKS of a
    computed value in a declaration (`files.go:210`, `:218`), a `CHARACTER(*)`
    or `BIT(*)` variable or a REFER structure as INTO/FROM (`record.go:399`,
    `:403`), BIT and picture KEYTO variables (`record.go:274`). **M**
    together.
9. **A main procedure whose RETURNS isn't returned in R0** (`sema.go:251`):
    the language's own limit, probably an error rather than NOTIMPL. **S.**
    *(Resolved in Phase 135, subtask 7: MAINRETURNS. The check had stood
    before OPTIONS(MAIN) was read and never fired.)*
10. **A computed-position, no-length** SUBSTR-like reference
    (`storagefns.go:85`), a computed iteration factor of a non-integer type
    (`initial.go:233`), conversions and comparisons sema has no pair for
    (`sema.go:784`, `expr.go:406`, `:518`): each reached only by unusual
    programs; the survey found no ordinary program that hits them. **S** to
    make each a clear error or a conversion. *(Resolved in Phase 135,
    subtask 7: INT and POSINT compute the field's length; a noncomputational
    value converted or compared is NOCONVERT or NOCOMPARE. A non-integer
    iteration factor stays NOTIMPL, and so does a conversion or comparison
    of two computational types sema has no rule for, none known.)*

## A.3 Defects the survey's probes found

1. **DATE and TIME are NOTIMPL.** Both are in the 1983 manual's Table 19-1
   (DATE `yymmdd`, TIME `hhmmssxx`), named in `sema/builtins.go`, and listed
   in PHASE-119's scope with LIB$DATE_TIME and `$NUMTIM`, but no phase compiled
   them; PCALC called SYS$NUMTIM instead (Phase 133's A.2). The preprocessor's
   own DATE and TIME work. **S.** This is VAX-11 PL/I, not an extension.
   *(Resolved in Phase 135, subtask 3.)*
2. **`CALL E(1)`, E an array of ENTRY VARIABLEs**, reports "E takes no
   arguments" (EMPTYARG), with a constant or a computed subscript; and
   `I = E(1)`, E an array of entry variables with RETURNS, reports ENTRYUSE;
   a function reference through an array of entries is NOTIMPL
   (`scope.go:497`). The subscript is read as an argument list. `X = E(1); CALL X;` works.
   **S to M.** *(Resolved in Phase 135, subtask 3: `CALL E(1)`,
   `CALL E(1)(X)`, `F(1)()`. `I = F(1)` stays ENTRYUSE, as `I = F` does
   for a scalar ENTRY variable: a function is invoked only with an
   argument list, even an empty one.)*
3. **AREA(*) parameter's message** names "an array of CHARACTER(*) VARYING":
   `decl.go:398`'s catch-all for a `*` extent assumes the only others are
   arrays of strings. **S** (with A.1.7). *(Resolved in Phase 135,
   subtask 3: "an AREA(\*) parameter"; the NOTIMPL itself is A.1.7's.)*
4. **`codegen` could refuse an empty `Switch`** outright (Phase 134: a CASEL
   with no targets looped; nothing makes one now). **S.** *(Resolved in
   Phase 135, subtask 3: not refused but written as its default's BRW.)*

## A.4 Run time (GOVAX$PLIRTL) and conditions

1. **A normal return from an ERROR ON-unit for a GET's conversion** ends the
   image, as every ERROR GOVAX$PLIRTL raises does; Phase 128's A.14 (going on
   with the next item) is not done. IBM's CONVERSION condition with ONSOURCE
   and ONCHAR would be the way to do it well (A.10, group C). **M.** *(Resolved in Phase 135, subtask 12: a CONVERSION ON-unit that fixes the
   field with ONSOURCE or ONCHAR has the conversion begin again and the
   GET go on; an ERROR ON-unit's normal return still ends the image.)*
2. **A GOTO out of an ON-unit during PUT STRING or GET STRING** leaves the
   statement's FCB (and a GET's field buffer) allocated (Phase 128). **S to M.**
   *(Resolved in Phase 135, subtask 15: the next STRING statement gives
   back each one a GOTO left.)*
3. **The PUT path is per call** (Phase 131's subtask 11): IO_BEGIN, an IO_PUT
   per item, IO_END, tens of instructions each. Measured and left, unless the
   author wants a batched interface. **L.**
4. **The terminal's RAB bits** (NO_ECHO, NO_FILTER, PURGE_TYPE_AHEAD,
   CANCEL_CONTROL_O) are set and ignored by govax's terminal (Phase 128).
   Not planned unless the terminal gains them.
5. **ENVIRONMENT options accepted, not honored** (MULTIBLOCK_COUNT and the
   rest, SPOOL, the tape options; Phase 129): not planned, govax's RMS doesn't
   use them.
6. **PLIG$ERROR's code 2** is unused (Phase 127): remove or leave. **S.**
7. **A program without OPTIONS(MAIN)** has no default handling, as the manual
   says (Phase 127): recorded, nothing to do.

## A.5 What PCALC wrote around

From Phase 133's A.2, its log, and its "Where things stand". Each is either a
gap above or an extension in A.10:

| PCALC wrote | Because | Item |
|---|---|---|
| complex values as `1 CNUM, 2 RE, 2 IM` with CMUL, CDIV, MTH$CGABS called by hand | VAX-11 PL/I has no COMPLEX | A.10 C1 |
| `APPLY_BUILTIN` taking two `(*) FLOAT` arrays, not `(*)` of CNUM | arrays of structures with `*` bounds (since fixed) | resolved in Phase 133 |
| plot arrays as file-level BASED with STATIC bounds | A BASED array of computed bounds to a `*` parameter | A.1.6 |
| text functions returning `CHARACTER(n) VARYING` | `RETURNS(CHARACTER(*))` outside an assignment | A.2.1 |
| no `*`-length string arrays with `*` bounds | NOTIMPL | A.1.2 |
| `SYS$NUMTIM` for a saved file's heading | DATE and TIME NOTIMPL, and DATE has no century | A.3.1, A.10 B4 |
| a `NEXT_PART: ;` before a loop's END for Fortran's CYCLE | no ITERATE | A.10 A1 |
| `W(:, J)` copied out and back for MERGE_SORT | no cross sections | A.10 B1 |
| SUM and DOT_PRODUCT as loops | no array expressions or reductions | A.10 B1, B2 |
| element loops for fcalc's whole-array arithmetic | no array expressions | A.10 B1 |
| constant tables STATIC, not READONLY | READONLY on a structure is STRUCTATTR (the manual's rule) | not a gap |
| 16 compilations and `%INCLUDE` files for 16 modules | no modules | A.10 D3 (PACKAGE) |
| `IS_ZERO` once in PCVALUES | an external name is the whole program's | the language |
| `SIGN(TOL, XM)` as an IF; NINT and ANINT by hand | no two-argument sign transfer | not worth an extension |
| ALLOCATE of one variable per statement | 9.5.3 | A.10 A6 |
| `LABEL` avoided as a procedure name | a keyword-shaped identifier parsed as the attribute | A.11.4 (check) |

PCALC's CMUL double rounding (H then G) is a probe (A.8 P2). *(Resolved in
subtask 13: VMS's OTS$MULCG_R3 rounds each product, and CMUL now does too.)* Its INQUIRE
OPENED= difference (FILELOOP asks only of the files running) is PCALC's choice,
left.

## A.6 The debugger and the compiler's other tools

1. **The debugger doesn't reach** CONTROLLED or DEFINED variables, a string or
   array with an extent computed at block entry, an array parameter with `*`
   bounds, or a register value at an outer call level; DEPOSIT of a PICTURE is
   refused (Phase 132). With A.1 done, the block-entry extents matter more.
   **M.** *(Resolved in Phase 135, subtask 14: every one, and sized
   structures' members; DEFINED on a base through a pointer, with computed
   subscripts, or in an array of structures, or with a computed POSITION,
   stays unplaced, as do BASED arrays of computed bounds and REFER'd
   structures.)*
2. **`SET BREAK` by a PL/I routine's own name** (`INNER`, `BEGIN%16`) under
   `SET LANGUAGE PLI` (Phase 132). **S.** *(Resolved in Phase 135,
   subtask 15.)*
3. **A file-level structure's member** is ambiguous unqualified where a
   procedure's own should win (Phase 133). **S.** *(Resolved in Phase
   135, subtask 15: the file's declarations are a block of their own.)*
4. **`/CHECK` keeps every check**, even one the optimizer could prove holds
   (Phase 132). Measured and left.
5. **The optimizer's "not done" list** (Phase 131): a stepped address for a
   column walk, the static link in a register, a function's value from R0,
   sharing registers between slots, folding `3*5` in the IR. Each measured and
   left; the author may pick any.
6. **Future work, non-goals**: real DST records and an object writer that
   doesn't go through MACRO (Phase 132). Not planned.

## A.7 Interoperation

1. **Real VAX-11 PL/I object code**: govax's bit-string, ENTRY value, and
   CHARACTER(n) function-result conventions, and its heap, generation, and
   AREA(*) headers, aren't VMS PLIRTL's (Phases 125, 126). Not planned
   (PHASE-119's non-goal: no PLIRTL-compatible library).
2. **FOR$ names in FTNRTL** (Phase 130): the User's Guide's 19-9 calls
   `FOR$SECNDS`; govax's FTNRTL has only `FTN$SECNDS`. **The author's
   decision**: add FOR$ aliases for the documented FORRTL routines a PL/I or
   MACRO program may call, or not.
3. **STR$, OTS$, and MTH$ definition modules**, and the services only VMS
   5.0's manual documents (Phase 130). **M** for the modules; the services
   not planned (the scan is too noisy).

## A.8 Probes for the simh VAX

Phase 137's round builds the corpus and PCALC on VMS. These are the others:

- **P1 — `testdata/pli130`, the AST unwound by a handler.** Written and
  rehearsed on govax; not run. Settles DEVIATIONS.md's "[Phase 130] An AST
  unwound by a condition handler stays active": if VMS delivers the third AST,
  `$UNWIND` out of an AST is to clear its active state. **Run in this phase.**
  *(Done in subtask 13: VMS delivers it; the unwind now ends the AST.)*
- **P2 — complex products, OTS$MULCG_R3 against CMUL** (new). A VAX FORTRAN
  program multiplying and dividing a few thousand COMPLEX*16 pairs (random and
  near-cancelling parts), writing each result in hex. govax replays the same
  pairs through PCALC's CMUL and through its own OTS$MULCG_R3 and OTS$DIVCG_R3.
  Settles Phase 133's unconfirmed double rounding, and checks the routines a
  COMPLEX extension would call (A.10 C1). **S** to write. *(Done in subtask
  13, in MACRO, 96 pairs: VMS's routines work an instruction at a time, each
  product rounded; govax's and CMUL now do.)*
- **P3 — the 103 shared messages' texts** (new, optional). A MACRO program
  calling `$GETMSG` for each of the 103 SHR$ numbers DEVIATIONS.md's "[Phase
  127] Shared messages under another facility's name" lists, writing the texts
  so govax's `sharedMessages` can have them. Real VMS output, so within the
  clean-room rule. **S.** *(Done in subtask 13: all 128 numbers, 116 with a
  message; `sharedMessages` is now VMS's table.)*
- **P4 — complex math routines** (new, if C1 is taken): MTH$CGSQRT, CGEXP,
  CGLOG, CGSIN, CGCOS, and OTS$POWCGCG_R3 and POWCGJ_R3 on a grid that includes
  the branch cuts, if Phase 113's or Phase 77's probes didn't already cover
  them (to check before writing).

No probe can settle the compiler's unconfirmed choices: VMS on the simh VAX has
no VAX-11 PL/I compiler (A.9).

## A.9 Unconfirmed choices

Phases 121 to 134 left about 90 choices marked *unconfirmed* (listings' layout,
LIST's spacing, packed members' alignment, ENDPAGE's moves, ONKEY's text, the
FCB layouts, PUT DATA's spacing, ...), each in its phase's "Where things stand"
and in PLI-MANUAL.md's chapter 17. None can be probed. Phase 137 gathers them in
PLI-MANUAL.md; this phase leaves them.

## A.10 Extensions to VAX-11 PL/I from IBM's PL/I

Candidates from IBM's *Enterprise PL/I Language Reference*, chosen for what a
VAX-11 PL/I programmer of the 1980s would have used and for what PCALC needed.
Each would be accepted without remark and listed in PLI-MANUAL.md's chapter 19, as GET
and PUT DATA are. Where an IBM rule conflicts with VAX-11 PL/I's, VAX-11 PL/I
wins and the fitting is marked **govax**. **Recommended** marks the survey's
picks; the author decides.

### Group A — small, everyday forms

- **A1 — ITERATE** (go to the next iteration of a DO group, optionally
  labeled), as LEAVE is. Fortran's CYCLE; PCALC needed it six times.
  **S. Recommended.**
- **A2 — DO UPTHRU, DOWNTHRU, and DO LOOP (FOREVER)**: a loop whose test
  can't overflow, and a loop with no test. **S. Recommended.**
- **A3 — compound assignments** `+=`, `-=`, `*=`, `/=`, `||=`, `&=`, `|=`,
  the target evaluated once. Multiple targets (`A, B = 0`) already compile.
  **S. Recommended.**
- **A4 — SELECT (expression)** with `WHEN (a, b, c)`, and OTHER for
  OTHERWISE: both LEFTOUT now (the parser knows them). A CASEL where the
  values are constant integers in a small range. **S to M. Recommended.**
- **A5 — UNALIGNED and NONVARYING**, the defaults VAX-11 PL/I leaves unnamed;
  IBM programs write them. **S. Recommended.**
- **A6 — ALLOCATE and FREE of a list** (`ALLOCATE A, B SET(P)` per item).
  **S.**
- **A7 — hexadecimal constants** `'FF'X` (character) and `'FF'XN` (FIXED
  BINARY), beside VAX-11 PL/I's `'FF'B4`. **S.**

### Group B — arrays, strings, and dates

- **B1 — array expressions and cross sections**: `A = B + C * 2` element by
  element on arrays of the same bounds, prefix operators, a scalar as any
  operand, and `A(*, J)` as a cross section wherever an array may stand (an
  argument to a `*` parameter by a descriptor with a stride, as Fortran 90's
  sections are). The 1983 manual allows assignment of arrays and scalars;
  IBM's general rule is the extension. Needs A.1.1 first. **M to L.
  Recommended.**
- **B2 — array built-ins**: SUM, PROD, ANY, ALL (IBM's names), and POLY.
  With B1. **S** each once B1's loops exist. **Recommended** with B1.
- **B3 — string built-ins**: UPPERCASE, LOWERCASE, CENTER (CENTRE), LEFT,
  RIGHT, REVERSE, REPEAT (IBM's, `COPY`'s near twin with a different count),
  TALLY, INDEXR, SEARCHR, VERIFYR, MAXLENGTH, and (VAX-11's three-argument TRIM
  already covers IBM's TRIM). In GOVAX$PLIRTL or in line.
  **M** for the set. **Recommended** (UPPERCASE and LOWERCASE at least).
- **B4 — date and time**: DATETIME (`yyyymmddhhmmssttt`, with the century
  DATE lacks), DAYS, DAYSTODATE, SECS, SECSTODATE, on LIB$ and `$NUMTIM`. With
  A.3.1. **S to M. Recommended** (DATETIME at least).
- **B5 — integer and bit built-ins**: REM, IAND, IOR, IEOR, INOT, ISLL, ISRL,
  RAISE2, and PRECISION, SUBTRACT (the arithmetic family VAX-11 has ADD,
  MULTIPLY, DIVIDE of). **S.**

### Group C — COMPLEX data, and conditions

- **C1 — COMPLEX** (the author's request; Phase 136's, with FIXED and
  H_floating, by the author's answers). IBM's PL/I has it fully: the COMPLEX
  attribute on FLOAT (and FIXED) data, imaginary constants (`2.5I`), the
  built-ins COMPLEX (CPLX), REAL and IMAG (also as pseudovariables), CONJG, ABS,
  and the mathematical built-ins on complex arguments (SQRT, EXP, LOG, SIN, COS,
  TAN, SINH, COSH, TANH, ATAN, ATANH), `**`, `=` and `^=` only, the C format
  item, and LIST's form (`1.5+2.0I`). On the VAX it is FORTRAN's COMPLEX: two
  floats side by side (F, D, G; H has no MTHRTL complex routines, so complex H
  would need GOVAX$PLIRTL's own), `+` and `-` in line, `*` and `/` by
  OTS$MULCG_R3/OTS$DIVCG_R3 and their siblings, ABS and the functions MTHRTL's
  MTH$C*, `**` OTS$POWC*. FORTRAN's codegen has the same calls to copy the
  pattern from. Touches sema's arithmetic table, conversions, the IR's
  three-address forms, PUT/GET LIST and EDIT, GET/PUT DATA, the debugger.
  **L — a phase of its own, or this phase's largest group. Recommended,
  FLOAT only** (FIXED COMPLEX is rare and doubles the work; the question below).
- **C2 — CONVERSION with ONSOURCE and ONCHAR**: IBM's condition for a bad
  character in a conversion, its pseudovariables letting an ON-unit repair the
  field and retry. VAX-11 PL/I raises ERROR with ONCODE CNVERR; the extension
  would raise CONVERSION first, ERROR its default action, so VAX-11 programs see
  no change. Does A.4.1 properly. **M.**
- **C3 — SUBSCRIPTRANGE, STRINGRANGE, and SIZE**, enabled by condition
  prefixes (`(SUBRG):`) — which Phase 121 made an error — or by `/CHECK`. govax's
  `/CHECK=BOUNDS` already signals a VMS range error; these would name the PL/I
  condition. **M.**
- **C4 — programmer-named conditions**: `DCL C CONDITION`, `ON CONDITION(C)`,
  `SIGNAL CONDITION(C)`. VAX-11 PL/I has VAXCONDITION for this; IBM's is more
  readable and maps to a condition value of govax's own facility. **S to M.**

### Group D — larger language features

- **D1 — GENERIC** entry declarations (one name, chosen among entries by the
  arguments' types). **M.** Not recommended now.
- **D2 — structure expressions and BY NAME** (`S = S + 1`; `S = T, BY NAME;`).
  **M.** Not recommended.
- **D3 — PACKAGE** with EXPORTS (IBM's modules, which PCALC's 16 compilations
  stand in for). Changes the file block's scoping and EXTERNAL naming. **L.**
  Not recommended for this program.
- **D4 — DEFINE ORDINAL** (enumerations, with ORDINALNAME, ORDINALPRED,
  ORDINALSUCC). **M.** Optional.
- **D5 — LOCATE** (record output by locate mode). **M.** Not recommended.

### Not proposed

Multitasking and EVENT, the DEFAULT statement, CHECK, HANDLE and DEFINE
STRUCTURE, IBM's VALUE named constants (VAX-11's VALUE means something else),
and the rest of IBM's several hundred built-ins: little value to a VAX
programmer, or a clash with VAX-11 PL/I.

## A.11 Beside the compiler

1. **DEVIATIONS.md, "[Phase 127] Shared messages"**: open; P3 would close it.
2. **DEVIATIONS.md, "[Phase 130] An AST unwound"**: open; P1 settles it.
3. **A flaky test** (Phase 132): `TestLinkAgainstGovaxShareableImages` once
   found MAIN2.EXE's header differing from VMS's at 0xA8, past the bytes it
   masks; passed on every rerun. Investigate. **S.** *(Resolved in
   Phase 135, subtask 15: a race on the build version, and a mask 8
   bytes short.)*
4. **`LABEL` as a procedure's name** (Phase 133): check whether a keyword-shaped
   name the parser takes for the attribute is the language's rule or a parser
   defect; fix if the latter. **S.** *(Resolved in Phase 135, subtask 3:
   neither. LABEL, FILE, and ENTRY name procedures, functions, external
   entries, and file-level declarations without trouble; PCALC's note was
   caution, not a defect found. Sema's golden `entries` holds it.)*

## A.12 What the survey proposes

The survey's recommendation, for the author's review:

1. **Do all of A.3** (DATE and TIME first: they are VAX-11 PL/I).
2. **Do A.1.1 to A.1.7 and A.2.1, A.2.3 to A.2.7**: the dynamic-sizing gaps
   and the small NOTIMPLs, so no ordinary VAX-11 PL/I program meets a NOTIMPL;
   make A.2.9 and A.2.10 clear errors. A.1.8 and A.2.2, A.2.8 if time
   allows; A.1.9 measured and left.
3. **Run P1 and P2** in one simh session; P3 too if the author wants
   DEVIATIONS.md's entry closed.
4. **Extensions: group A whole; B1 to B4; C1 (FLOAT COMPLEX)**; C2 if A.4.1 is
   to be done at all. Group D not.
5. **The debugger's A.6.1** once A.1 is done; A.6.2 and A.6.3 small.
6. **A.4.2, A.11.3, A.11.4** as small fixes.

If C1 is taken, it is big enough to be Phase 135's second part or a phase of its
own before the close-out; the author's choice.

## Open questions

1. Which items of A.1 and A.2 to do; whether any is "not planned".
2. Which extensions of A.10; in particular, **COMPLEX FLOAT only, or FIXED
   too**, and complex H_floating (GOVAX$PLIRTL's own routines) or F, D, G only.
3. COMPLEX in this phase or a phase of its own (renumbering the close-out to
   137)?
4. Should PCALC be rewritten to use the extensions it lacked (COMPLEX,
   ITERATE, array expressions), or stay a VAX-11 PL/I program? The survey says
   stay: it shows what VAX-11 PL/I can do, and Phase 137 builds it on VMS's
   MACRO and LINK; a short corpus program per extension shows the extensions.
5. FOR$ aliases in FTNRTL (A.7.2).
6. P3: worth an exchange-volume round for 103 message texts?
7. An extension that IBM's and VAX-11's rules collide on (C2's CONVERSION
   before ERROR, C3's prefixes that Phase 121 made an error): accept the
   fitting as described?

## The author's answers (2026-12-02)

The plan is accepted with the survey's recommendations (A.12), and:

1. **A.1 and A.2**: as A.12 proposes.
2. **Extensions**: group A whole, B1 to B5, and C1 to C4, for completeness
   at a reasonable cost (C2 with A.4.1; B5, C2, C3, and C4 added at a second
   reading the same day). Group D not.
3. **COMPLEX is a phase of its own**, before the close-out: **Phase 136**
   (`PHASE-136 - PLI COMPLEX.md`), the close-out renumbered 137. **FIXED too,
   and H_floating**: FIXED BINARY and FIXED DECIMAL COMPLEX, and complex H
   with the run-time library's own routines where MTHRTL has none.
4. **PCALC stays pure VAX-11 PL/I**: it should be possible, in principle, to
   build and run it on a real VAX with VAX-11 PL/I (not provable here, there
   being none). It uses no extension, now or after this phase.
5. **No FOR$ aliases in FTNRTL** (A.7.2): PLI-MANUAL.md says that on govax the
   FORRTL routine a VMS manual names has an FTN$ equivalent
   (`FOR$SECNDS` is `FTN$SECNDS`), with a table of those a PL/I program is
   likely to call. *Not planned* for FTNRTL itself.
6. **A new simh run**: yes, P1, P2, and P3; P4 goes with Phase 136.
7. **The fittings of C2 and C3** to VAX-11 PL/I: as described.

And one change the survey didn't list, from the author's review with other
developers: **GOVAX$PLIRTL is renamed PLIGRTL** (PLIGRTL.EXE in SYS$SHARE).
The `GOVAX$` prefix is used nowhere else, while the entry points are all
`PLIG$`; the library's name should match its entries and not stand out
beside SYS$SHARE's other libraries. This reverses PHASE-119's naming
("The library's name", 2026-11-30), to be marked there when subtask 2 is
done.

# Part B — what Phase 135 does

Everything A.12 recommends, but COMPLEX (Phase 136), in this order:

- **First, the rename**, so the rest is written with the new name.
- **Then the defects** (A.3), DATE and TIME first.
- **Then the gaps** of A.1 and A.2, which an ordinary VAX-11 PL/I program
  could meet.
- **Then the extensions**, groups A and B whole and C2 to C4 (with A.4.1).
  Each is
  accepted without remark and listed in PLI-MANUAL.md's chapter 19, as GET and PUT
  DATA are, with a corpus program of its own; none is used by PCALC.
- **The probe round** (P1 to P3) whenever its programs are ready; the author
  runs it on the simh VAX.
- **The debugger and the small fixes**, then the close-out.

### The rename (subtask 2)

- **What changes**: the image, `PLIGRTL.EXE` (`plirtl.Name`, the built-in
  image table, the locator's logical name `PLIGRTL`); its options file
  `PLIGRTL.OPT` and build procedure `BUILDPLIGRTL.COM` on the system volume
  (`sysvol`'s manifest and its tests); the committed images rebuilt by `go
  generate` (`internal/plirtl`'s, and `internal/pcalc`'s, whose shareable
  image list names the library); HELP PLI and HELP SYSTEM_VOLUME (the help
  library rebuilt); PLI-MANUAL.md, PLI-INTERNALS.md, MANUAL.md, PERFORMANCE.md,
  CLAUDE.md, comments throughout `internal/pli` and the corpus's READMEs and
  expected output where the name is printed.
- **What doesn't**: the entry points (`PLIG$`), the message facility (`PLI$_`,
  VMS's), the Go package `internal/plirtl` and its `plirtl_*.mar` sources
  (internal names, as `internal/ftnrtl`'s are), and the planning record:
  phase docs before this one keep the name they were written with, PLAN.md's
  table and PHASE-119's decision noting the rename.
- **GSMATCH**: the minor id raised, as with any change to the image.
- **No alias for the old name**: an image a user linked against
  GOVAX$PLIRTL.EXE on their own volume must be relinked; PLI-MANUAL.md's chapter 14
  says so. (A system volume refreshed by govax's manifest gets PLIGRTL.EXE;
  the old file, if left, is harmless.)
- **The `GOVAX` facility** of the run-time library's own causes
  (GOVAX-I-NOGENERATION, GOVAX-I-FREENULL) is left: those are govax's
  messages, not the library's name (the author, 2026-12-02).

## Subtasks

1. **Survey** (Part A) (done 2026-12-02).
2. **The rename**: GOVAX$PLIRTL becomes PLIGRTL (done 2026-12-02).
3. **DATE and TIME, and the A.3 defects** (with A.11.4's LABEL check)
   (done 2026-12-02).
4. **Whole arrays of computed and `*` bounds** (A.1.1, A.1.4, A.1.6)
   (done 2026-12-02).
5. **Strings, areas, and storage classes of computed extents** (A.1.2,
   A.1.5, A.1.7) (done 2026-12-02).
6. **Structures of computed extents** (A.1.3, and a whole array of
   structures of computed bounds as a target, left by subtask 4; A.1.8
   if it falls out). Split from subtask 5 at its end, the subtasks
   after it renumbered. (done 2026-12-02).
7. **Strings of computed length anywhere** (A.2.1) and the small NOTIMPLs
   (A.2.3 to A.2.10; A.2.2 if time allows) (done 2026-12-02; A.2.2, A.2.8,
   and A.2.5's pseudovariables left, see the log).
8. **Extensions, group A** (ITERATE, UPTHRU/DOWNTHRU/LOOP, compound
   assignment, SELECT (expression), UNALIGNED and NONVARYING, ALLOCATE of a
   list, hexadecimal constants) (done 2026-12-02).
9. **Extensions, B1 and B2**: array expressions, cross sections, the array
   built-ins (done 2026-12-02; a cross section as an argument left).
10. **Extensions, B3 and B4**: the string built-ins, DATETIME and its family
    (done 2026-12-02; DAYS, DAYSTODATE, SECS, SECSTODATE left).
11. **Extensions B5 and C4**: the integer and bit built-ins (REM, IAND,
    IOR, IEOR, INOT, ISLL, ISRL, RAISE2, PRECISION, SUBTRACT);
    programmer-named conditions. Split from the old subtask 11 at its
    start, the subtasks after it renumbered. (done 2026-12-02).
12. **Extensions C2 and C3**: CONVERSION with ONSOURCE and ONCHAR, and
    with it A.4.1 (an ON-unit's return going on with the next item);
    SUBSCRIPTRANGE, STRINGRANGE, and SIZE with condition prefixes and
    `/CHECK`. (done 2026-12-02; condition prefixes and SIZE left.)
13. **The probe round**: P1, P2, P3 written (P1 exists), run by the author on
    the simh VAX, oracle tests; DEVIATIONS.md's two entries settled.
    (done 2026-12-02)
14. **The debugger's reach** (A.6.1), with the listing's map of sized
    structures. Split at its end, the rest made subtask 15 and the
    close-out renumbered. (done 2026-12-02)
15. **SET BREAK by a PL/I routine's name, a file-level member's scope,
    and the small fixes** (A.6.2, A.6.3, A.4.2, A.11.3) (done 2026-12-02).
16. **Close-out**: PLI-MANUAL.md (chapters 14, 17, 19, and the FTN$ table of answer
    5), PLI-INTERNALS.md, HELP PLI, resolved items marked where they were
    written, PLAN.md's summary (done 2026-12-02).

## Progress log

- **2026-12-02:** Planned at the author's request, between Phase 134 and the
  close-out, which was renumbered 136 (its doc, `testdata/pli136`,
  `TestPLI136Oracle`, and later the same day 137, and the forward references in Phases 119 to 134,
  CLAUDE.md, and PLI-INTERNALS.md changed). Subtask 1, the survey, written the
  same day: every `notImpl` site in `internal/pli`, every PL/I phase's "Where
  things stand", and about 110 one-line probe programs compiled with
  `govax pli --no-object`. Found: DATE and TIME, VAX-11 built-ins, still
  NOTIMPL; `CALL E(1)` on an array of entry variables misread as arguments;
  AREA(*)'s NOTIMPL message naming CHARACTER(*) VARYING.
- **2026-12-02:** The author's review ("The author's answers"): A.12
  accepted; COMPLEX, FIXED and H included, split off as Phase 136 and the
  close-out renumbered 137; PCALC stays VAX-11 PL/I; no FOR$ aliases; a new
  simh run; and GOVAX$PLIRTL to be renamed PLIGRTL, subtask 2. Part B and
  the subtasks written; `PHASE-136 - PLI COMPLEX.md` planned.
- **2026-12-02:** The author's second reading: B5, C2, C3, and C4 taken
  too (subtask 10, now 11); the `GOVAX` message facility stays. Subtask 1 done.
- **2026-12-02:** Subtask 2, the rename. GOVAX$PLIRTL is PLIGRTL:
  `plirtl.Name`, so the built-in image table, the locator's logical name,
  the system volume's PLIGRTL.EXE and PLIGRTL.OPT, and BUILDPLIGRTL.COM
  (`internal/bootdata/files/buildpligrtl.com`); GSMATCH 1,38; the version
  text `PLIGRTL V1.0` (TestPLIRTL's padding now eight blanks); HELP PLI and
  HELP SYSTEM_VOLUME, the help library rebuilt; PLI-MANUAL.md (chapter 1 says the
  old name's programs must be linked again), PLI-INTERNALS.md, MANUAL.md,
  PERFORMANCE.md, CLAUDE.md; comments through `internal/pli` and the
  corpus. `go generate` rebuilt plirtl.exe, pcalc.exe (its shareable image
  list names the library), and helplib.hlb. The tests that no other name
  finds the image now try GOVAX$PLIRTL. Phase 119's original name was
  PLIGRTL (its "The library's name"), so this goes back to it; that
  decision is marked. Phase docs before 135 keep the old name. No alias.
  `go test ./...` passes.
- **2026-12-02:** Subtask 3, DATE and TIME and the A.3 defects. **DATE()
  and TIME()** (A.3.1): sema's `clockBuiltin` (CHARACTER(6) and (8),
  `FnDate`, `FnTime`), the IR's call with a temporary's address, and two
  new PLIGRTL entries, `PLIG$DATE` and `PLIG$TIME` (vector offsets 496 and
  504, PLIRTL_CONTROL, from `$NUMTIM`); GSMATCH 1,39; plirtl.exe and
  pcalc.exe rebuilt. Corpus `datetime` checks both against SYS$NUMTIM.
  **Arrays of ENTRY variables** (A.3.2): `CALL E(I)`, `CALL E(I)(X)`, and
  `F(I)(...)` in an expression, the element made the callee's `Value`
  (`isEntryArray`, `entryElement`, `callElement`; `functionRef`'s body
  now `invoke`); corpus `entarray`, sema golden `entries`. `I = F(1)`
  stays ENTRYUSE (a function needs its argument list, as `I = F` does).
  **AREA(\*)'s message** (A.3.3) is its own. **An empty `Switch`**
  (A.3.4) is a BRW to its default (`TestEmptySwitch`). **LABEL** (A.11.4)
  is no defect: every form probed compiles. Found on the way and fixed:
  a PUT LIST or EDIT item of a noncomputational type went to the IR as
  FIXED BINARY, writing a pointer's or ENTRY variable's first longword as
  a number, and an entry or label *constant* crashed the compiler
  (COMPILERBUG); PUT converts its items to characters (17.1.2.4), so it
  is now `%PLIG-E-NOTOUTPUT` (PUT DATA had its DATATYPE already). And
  two leftovers of subtask 2: PLI-MANUAL.md's and PLI-INTERNALS.md's links to
  the renamed headings, and the transfer vector's comment still giving
  the old name. PLI-MANUAL.md (6.10's DATE and TIME after the string built-ins,
  7.8's arrays of entries, 10.3's NOTOUTPUT, chapter 14's table),
  PLI-INTERNALS.md's new chapter 19, HELP PLI (help library rebuilt).
- **2026-12-02:** Subtask 4, whole arrays of computed and `*` bounds.
  Sema: `runTimeArray` (computed or `*` bounds, scalars) is accepted as
  an assignment's value, a target, and a PUT or GET item;
  `sameRunTimeArray` checks the element type, the dimensions, and the
  bounds both arrays have as constants (ARRAYASSIGN otherwise). The IR's
  `eachArrayElement` (`lowerwhole.go`) walks whole arrays in row-major
  order, by one count when every array is row-major, by a loop per
  dimension through the strides when a `*` parameter of two or more
  dimensions is involved (its argument may be FORTRAN's, by columns);
  fill, PUT, GET, PUT DATA, and the new `copyArray` use it, and
  `elementCount` counts a `*` array. Under `/CHECK=BOUNDS` an array copy
  compares each dimension's bounds first, a difference being
  PLI$_SUBRANGEn for that dimension (govax's choice: 10.1.4 requires
  the same bounds and names no condition; unconfirmed). INITIAL of an
  AUTOMATIC array of computed bounds (A.1.4) runs the computed-factor
  path from its first item, bounded by the entry's count. A BASED array
  of computed bounds to a `*` parameter gets a descriptor made at the
  call (`basedDescArg`); a packed array of bit strings an aligned dummy
  copy (`alignedCopy`; the callee's changes are lost, as a dummy's are).
  And `DESCRIPTOR(A)` of any whole array of scalars, NOTIMPL for every
  array before, is that class A descriptor. Left: arrays of structures
  of computed bounds used whole (A.1.3's subtask), INITIAL of a BASED
  computed-bounds array. Tests: corpus `wholedyn`; `starargs` extended
  (FORTRAN's column-major M(*,*) written, filled, and copied whole;
  `DESCRIPTOR(A)` to a MACRO entry, MACSUMD, reading its class);
  variant `checks` (copies with bounds alike and unlike in each
  dimension); sema goldens `dynarrays`, `stararrays`, `basedarrays`.
  PLI-MANUAL.md (5.4, 7.6, 7.9's DESCRIPTOR, 8.6), PLI-INTERNALS.md 19.2.
- **2026-12-02:** Subtask 5, strings, areas, and storage classes of
  computed extents. **Arrays of CHARACTER(n), n an expression** (A.1.2):
  an AUTOMATIC one is an array of computed bounds even with constant
  bounds (`DECLARE A(4) CHARACTER(N)` had been a COMPILERBUG, its
  elements laid out as CHARACTER(*) slots), its length computed at entry
  into the descriptor's DSC$W_LENGTH (`fillDescriptor`, split from
  `dynamicEntry`), every element size read from there (`elementLength`),
  and an element's place a temporary of its address and length
  (`stringElement`, `ir/lowerstrarray.go`), as a CHARACTER(*) string's
  is; `(*) CHARACTER(*)` parameters the same through the argument's
  descriptor, given any array of fixed strings (`starElementOK`). Found
  on the way: `itemAt` read a Star type as VARYING, so a whole array's
  PUT read a length word that isn't there. BASED and CONTROLLED arrays
  of such strings are NOTIMPL with their own message. **DEFINED arrays
  of computed bounds** (A.1.5): the descriptor at block entry (9.7: the
  extent at activation, the base at each reference), the A0 slot
  holding A0's distance from the first element, added to the base's
  address at each reference (`definedA0`) and filled into the
  descriptor when passed; matched to the base by element type, shape,
  or overlay kind, its fit in the base unchecked (govax's choice,
  unconfirmed: 9.7 names no check). Found on the way: `nthElement`
  replaced an indexed place's index, so a whole-array walk of an array
  defined on `B(I)` started at B(1); an indexed place is now an address
  in a temporary. **CONTROLLED arrays of computed bounds**: the bounds
  evaluated at each ALLOCATE (`a.usesLocator` on them there), the class
  A descriptor in the generation after its header and the elements after
  that (`ir/lowerctlarray.go`), each reference loading the newest
  generation's descriptor into temporaries and working as a `*`
  parameter does (`arrayInfo`, `controlledInfo`); `pushGeneration` and
  `checkedNewest` factored out of ALLOCATE and `generation`. Arrays of
  structures too, for DEFINED and CONTROLLED. **AUTOMATIC AREA(n)**
  scalars: the run-time extent strings' entry code, the first longword
  cleared when there is one; a Star area's Size is 8, its slot's.
  **AREA(\*) parameters** (A.1.7): the descriptor as the User's Manual's
  ALLOCATE_IN_AREA reads it (`FIXED BINARY(15)` size, a filler word, the
  address): DSC$W_LENGTH the extent, read zero-extended; class S and
  type Z govax's (unconfirmed). New `%PLIG-E-AREADESC` for an area over
  65,535 bytes; a non-area argument is AREAASSIGN; assignment to or from
  an AREA(\*) stays AREAASSIGN. The whole-array NOTIMPL's two messages
  are one, naming bounds or length known only when the program runs.
  **Split**: A.1.3, structures with computed extents in a member, is a
  design of its own (member offsets as run-time sums), so it is
  subtask 6 and the subtasks after it are renumbered. The debugger's
  view of the new forms is subtask 14's (A.6.1; numbered 13 when written). Tests: corpus
  `strarrays` and `dynstore` (worked by hand; `dynstore` reads an AREA(\*)
  descriptor the sample's way); sema goldens `areas`, `controlled`,
  `defined`, `dynarrays`, `stararrays`, `notimpl`, `basedarrays`. PLI-MANUAL.md
  (5.4, 5.7's table, stale since Phase 126 for BASED, CONTROLLED,
  DEFINED, and parameters, 7.6, 8.3, 8.4, 8.5), PLI-INTERNALS.md 19.3;
  Phase 126's items marked.
- **2026-12-02:** Subtask 6, structures of computed extents. **Whole
  arrays of structures** of computed or `*` bounds (A.1.1's leftover):
  sema's `runTimeAggregate` and `sameRunTimeArray` (structures by
  `shapeKey`, unconnected arrays UNCONNECTED) let them be assigned,
  given a scalar, and read and written; the IR's walk takes run-time
  dimensions (`dim` of values, `allDims` from the owner's descriptor or
  BASED bounds), so AUTOMATIC, BASED, REFER'd, CONTROLLED, DEFINED, and
  `*` arrays of structures, and their members whole, go through PUT,
  GET, PUT DATA, and fill; `copyArray` copies them. `SIZE` and `ADDR` of
  a whole array of computed bounds, NOTIMPL before, are its elements'
  bytes now and its first element's address. **AUTOMATIC structures
  with sized members** (A.1.3): sema's `sized.go` lays a member of
  computed size (an array of computed bounds, `CHARACTER(n)`, `AREA(n)`)
  out with none and gives every name `Member.After`, the last sized
  member before it; the entry code (`ir/lowersized.go`) computes the
  sizes, makes the storage, and keeps for each sized member the address
  past it, so a member's place is a slot's address plus its constant
  offset; a sized array has a class A descriptor of its own
  (`fillDescriptorFrom`), the owner of its dimensions (`dynamicElem` and
  `starBound` ask `Array.Owner`). Whole: PUT, GET, fill, SIZE
  (`sizedSize`), ADDR, and assignment to or from a structure of its
  shape with other sizes, member by member (`sizedMatch`, `copySized`).
  **Structure parameters with `*` members**: a dope vector of govax's
  (unconfirmed: the User's Guide names one, CMPLXDOPE, and describes
  none): the structure's address, then each `*` member's length or
  bounds, longwords in order; `dopeArgument`/`dopeMatch` in sema,
  `dopeArg` and `sizedParameter` in the IR, the parameter laid out as an
  AUTOMATIC sized structure is. Left NOTIMPL with messages of their
  own: sized members in arrays of structures, unions, and sized arrays;
  arrays of sized strings or areas; INITIAL on a sized array; assigning
  a structure with a sized area; BASED (but REFER), CONTROLLED, and
  DEFINED structures' computed members; `*` members in an array of
  structures parameter; `BIT(*)` and `CHARACTER(*) VARYING` members.
  A.1.8 didn't fall out and stays as it was. Found on the way and fixed:
  PUT LIST of a structure with a POINTER or AREA member wrote it as a
  number (now NOTOUTPUT, and NOTINPUT for GET); a whole structure with
  REFER in it, which PLI-MANUAL.md said wasn't accepted, failed in the compiler
  (now NOTIMPL). The sema dump marks sized members and their `After`;
  the listing's storage map and the debugger's table still give a sized
  structure's members their constant offsets alone (subtask 14, with
  A.6.1).
  Tests: corpus `wholestruct`, `sizedstruct`, `dopestruct` (worked by
  hand); sema goldens `sized` (new), `refer`, `dynarrays`,
  `basedarrays`, `structparams`. PLI-MANUAL.md (5.4, 5.5, 7.6, 8.6, 10.3),
  PLI-INTERNALS.md 19.4; Phases 125's and 133's items marked.
- **2026-12-02:** Subtask 7. **Strings made on the stack** (A.2.1): sema's
  `stackOK` covers CALL and the tests too, and counts what it allows
  (`stackUsed`); `test` returns whether its test made one, kept on the
  statement (`If.TestStacked`, `Do`/`DoSpec` `WhileStacked` and
  `UntilStacked`, `When.Stacked`); the IR's `branchStacked` computes such a
  test's value in a temporary inside `withStack` and branches on it, and
  CALL is lowered in `withStack`. NOTIMPL's text is now "outside a
  statement's expression". **Label values** (A.2.3): `sema.LabelElement`,
  lowered by `storeLabelElement`, compares as GOTO's computed element does.
  **CALL S.E** (A.2.4): `callReference`, with `subscriptsLeft` reading
  `CALL T.G(2)`'s list as subscripts. **PUT STRING** to a `CHARACTER(*)`
  parameter (A.2.5). **STRING** of bit structures with arrays (A.2.6).
  **DIVIDE** folded in `integerConstant` (A.2.7). **MAINRETURNS** (A.2.9).
  **INT/POSINT** with a computed position and no length; **NOCONVERT** and
  **NOCOMPARE** (A.2.10). Left, each M and rarely met: A.2.2 (ENTRY
  RETURNS), A.2.5's pseudovariables (PUT STRING's and GET's targets) and
  whole arrays of computed bounds, which need a compiler temporary sema
  can't make yet without it showing in the map and the debugger's table,
  and A.2.8's record I/O forms. Tests: corpus `stacktests` and
  `smallforms` (values worked by hand, both optimizer modes); sema goldens
  `strfns` and `storfns`. PLI-MANUAL.md (strings made on the stack, label
  values, entry members, INT, PUT STRING), PLI-INTERNALS.md 19.5.
  A CALL in a stack scope has a side effect PCALC shows: a VARYING dummy
  argument for a `CHARACTER(*) VARYING` parameter is made on the stack for
  the call (`room`), not in a frame slot sized for the longest string, so
  PCALC's EXECUTE frame went from 32,820 bytes to 56 and SHOW_QUANTITY's
  from 132,240 to 1,036; `internal/pcalc/pcalc.exe` regenerated.
- **2026-12-02:** Subtask 8, group A, every item. **ITERATE** (A1):
  `ast.Leave`/`sema.Leave` with `Iterate`; the IR's continuation block,
  placed only when an ITERATE uses it (`doBody`), so no other code
  changes; BADITERATE. **UPTHRU, DOWNTHRU, DO LOOP, DO FOREVER** (A2):
  IBM's expansion, the limit held and compared after UNTIL, the step 1
  or -1 (`thruDo`, `DoSpec.Thru`). **Compound assignments** (A3): `+=
  -= *= /= **= ||= &= |=`, the operator against its `=`
  (`compoundAt`); one target (COMPOUNDTARGETS, govax's choice); the
  target evaluated twice, so a function reference in it is NOTIMPL
  (IBM evaluates it once). IBM's `^=` (exclusive or) is left out: it is
  VAX-11 PL/I's not-equal. **SELECT (e)** and **OTHER** (A4): e held
  (`HeldSelect`), each WHEN value compared by `=`'s rules; a compare
  chain, not the survey's CASEL, which would only be faster; a subject
  of run-time length NOTIMPL; SELECTSUBJ for a noncomputational one.
  **UNALIGNED, NONVARYING** (A5), UNALIGNED allowed on a structure (IBM
  inherits it; VAX-11's members are unaligned already). **ALLOCATE and
  FREE of lists** (A6). **Hex constants** (A7): `'..'X` and `'..'XN`
  (1 to 8 digits, FIXED BINARY(31)), only after a string of hex digits,
  which keeps a preprocessor test's string-then-name reading
  (`prep/testdata/values.pli`); HEXODD, HEXLONG. %REPLACE refuses the
  new words but LOOP and FOREVER, which a VAX-11 program may well use as
  names. Tests: corpus `ibmforms` (worked by hand, both modes); goldens
  `leftout.ast`; `TestEveryAttributeWord`. PLI-MANUAL.md chapter 19 and 7.2,
  PLI-INTERNALS.md 19.6, HELP PLI Extensions.
- **2026-12-02:** Subtask 9, B1 and B2. **Array expressions**: sema
  writes the expression for one element, each whole array (and a cross
  section's `*`) subscripted by loop indices, Held parts from
  `HeldIndex` (`arrayexpr.go`); an `ArrayAssign` is lowered as loops over
  the target's bounds (`arrayLoop` on `arrayShape`), so computed and `*`
  bounds work. Shapes are checked where bounds are constants
  (ARRAYSHAPE, ARRAYBOUNDS); bounds known only when the program runs
  aren't compared (govax's choice). **Cross sections** in array
  expressions and as their targets; as an argument, which needs a
  descriptor with a stride, CROSSSECT (left). **SUM, PROD, ANY, ALL,
  POLY** (`ArrayReduce`), IBM's result types fitted to 31 digits; POLY
  by a running power rather than Horner's rule. A test's straight-line
  parts couldn't hold a reduction's loop, so `cond` computes them first
  (`hoistReduces`, `sema.Reduces`). Strings as SUM's elements, which IBM
  converts, are refused (BUILTINTYPE). Tests: corpus `arrayexprs` (worked
  by hand, both modes); goldens `arrays`, `datadirected`. PLI-MANUAL.md
  chapter 19 and 5.x's arrays, PLI-INTERNALS.md 19.7, HELP PLI
  Extensions.
- **2026-12-02:** Subtask 10, B3 and B4. **Built of VAX-11 PL/I's** in
  sema (`ibmstrings.go`, through an `ast.Analyzed` node so a program's own
  names can't capture them): UPPERCASE, LOWERCASE (TRANSLATE), REPEAT
  (COPY), LEFT, RIGHT, CENTER/CENTRE (SUBSTR, COPY, `||`; CENTER is
  CENTERLEFT, and an x longer than n loses its ends equally, govax's
  choice). **In PLIGRTL**: REVERSE, INDEXR, SEARCHR, VERIFYR, TALLY
  (overlapping places counted, govax's choice), DATETIME; vector offsets
  512 to 552, GSMATCH 1,40; PCALC's image regenerated. MAXLENGTH a
  constant but for a `CHARACTER(*) VARYING` parameter. Character strings
  only (IBM's take bit strings too). IBM's DAYS, DAYSTODATE, SECS, and
  SECSTODATE, which take its date patterns, are left: the survey asked
  for DATETIME at least. Found on the way: PLIG$TIME runs on into
  CLOCK_FIELDS, so a routine put between them broke TIME; the corpus's
  `datetime` caught it, and a comment there says so now. Tests: corpus
  `ibmstrings` (values worked by hand, IBM's examples among them).
  PLI-MANUAL.md chapter 19 and PLIGRTL's table, PLI-INTERNALS.md 19.8, HELP PLI.
- **2026-12-02:** Subtask 11 split at its start, as its entry allowed: B5
  and C4 here, C2, C3, and A.4.1 as subtask 12; the probe round is now
  13, the debugger 14, the close-out 15. **B5** (`ibmints.go`): REM
  (TRUNC's, x's sign), IAND/IOR/IEOR (two or more)/INOT as `Op`s; ISLL
  and ISRL by EXTZV and INSV, since ASHL traps on the bits it shifts out
  (the IR's check refusing a computed Ash count went: ASHL takes one);
  RAISE2 of an integer by Ash, of anything else by `* 2E0**n`; PRECISION
  as DECIMAL, BINARY, or FLOAT(x, p, q), whose conversion isn't merged
  with a following one (a plain convertTo was, losing the cut);
  SUBTRACT as ADD(x, -y, ...). FIXED BINARY(31) throughout (no UNSIGNED,
  no FIXED BINARY(63)). **C4**: `DCL c CONDITION` (class `ConditionName`,
  EXTERNAL, no storage) or contextual; ON, SIGNAL, REVERT
  `CONDITION(c)` as VAXCONDITION of a `CondConst`, a quadword's address
  in a psect `CND$name` overlaid by name. Unhandled, it is PL/I's ERROR
  with VAXCONDITION's message at warning severity and goes on; IBM's
  default is a message only, so an ERROR ON-unit sees it here (govax's,
  noted in PLI-MANUAL.md). Tests: corpus `ibmints` (worked by hand). PLI-MANUAL.md
  chapter 19, PLI-INTERNALS.md 19.9, HELP PLI.
- **2026-12-02:** Subtask 12, C2 and C3. **CONVERSION** (C2): PLIGRTL's
  text conversions call PLIG$$CONVERSION, which copies the text with the
  bad character's position (govax's rule: the first that can't stand in
  such a string, else the first nonblank) and signals PLI$_CNVERR as
  condition 14; only an ON CONVERSION unit takes it (not ANYCONDITION);
  ONSOURCE() and ONCHAR() read it and, assigned to, fix it, and the
  conversion begins again; unfixed or untaken, PLIG$ERROR(8) is raised
  from PLIG$$CONVERSION as before. Raising it in the main handler was
  tried first and missed the main procedure's ON ERROR (a nested signal
  skips the frames being handled). A GET's field the same, so A.4.1 is
  done that way. PLIGRTL: PLIG$ONSOURCE, PLIG$ONCHAR, PLIG$SET_ONSOURCE,
  PLIG$SET_ONCHAR at 560 to 584, GSMATCH 1,41, PCALC regenerated.
  `cnverr`, `cnvget`, and `biterr`'s tracebacks show one more library
  frame, PLIG$$CONVERSION's (their messages unchanged). A picture's, an
  edit's, and a too large number's failures stay ERROR. **SUBSCRIPTRANGE,
  STRINGRANGE** (C3): PLIG$ERROR's `/CHECK` codes signal their cause
  first, conditions 15 and 16, their own ON-units only, then ERROR;
  STRINGRANGE's normal return is ERROR too (govax's; IBM revises SUBSTR).
  Left: condition prefixes (still LEFTOUT; `/CHECK` turns the checks
  on) and SIZE (VAX-11's FIXEDOVERFLOW). Tests: corpus `conversion`, the
  variant `ranges` (/CHECK), golden `conditions` (CONVERSION now a
  condition). PLI-MANUAL.md chapter 19 and PLIGRTL's table, PLI-INTERNALS.md
  19.10, HELP PLI.
- **2026-12-02:** Subtask 13, the probe round, written and rehearsed on
  govax; waiting for the author's run on the simh VAX. `testdata/pli135`:
  one exchange volume (`exchange.cmd`, `copyout.cmd`) with P1 as it is
  (`testdata/pli130`), **P2** `cmplx135.mar` (from `gen.go`, a fixed seed:
  96 G_floating complex pairs, 32 of them nearly cancelling, through VMS's
  OTS$MULCG_R3 and OTS$DIVCG_R3, results in hex), and **P3**
  `shr135.mar` (`$GETMSG`, flags 15, for each shared number ^X200 to
  ^X27F under facility 30), run by `PLI135.COM`. Tests:
  `TestPLI135Complex` (line for line against VMS once there; the form
  until then), `TestPLI135Messages` (the form; VMS's texts are to be
  imported, not compared). P4 isn't written: C1 (COMPLEX) is Phase 136's,
  which can take it. After the run: the oracle comparison for P2 (and
  PCALC's CMUL against it), P3's texts into `sharedMessages`, P1's
  answer to DEVIATIONS.md's Phase 130 entry.
- **2026-12-02:** Subtask 13 finished: the author ran the round on the simh
  VAX (VMS 7.1, a VAX 8600; its clock was some 10 hours off, so the logs'
  times mean nothing), and the output is in `testdata/pli130/vax` and
  `testdata/pli135/vax`. **P1:** VMS delivers the third AST at once
  (`ran=1`): an unwind out of an AST routine ends the AST. govax's
  `finishUnwind` now clears the mode's active AST when the surviving frame
  lies above the AST's frame; `TestPLI130Probe` matches every line, and
  DEVIATIONS.md's Phase 130 entry moved to DEVIATIONS-RESOLVED.md. PLI-MANUAL.md,
  PLI-INTERNALS.md, and VAX-VMS-INTERNALS.md's 7.7 say so. **P2:** 64 of the
  96 products and 69 of the quotients differed from govax's (each part
  rounded once from its exact value) in a last bit; every one of the 192
  matches the instruction-at-a-time form (`vaxfloat.ComplexMulSteps`,
  `ComplexDivSteps`), where Smith's algorithm and a reciprocal form miss 43
  to 77. mth77's limit cases (an overflow where c*c would underflow, a 0.0
  where it would overflow, no underflow signaled under FU) show the divisor
  is first scaled by a power of two, which changes no rounding:
  `vaxfloat.ComplexDivScaled` (the power taken is unconfirmed; only the range
  shows it). `ComplexMul` and `ComplexDiv`, the exact forms, are gone;
  MTHRTL's OTS$MULCx and OTS$DIVCx and FORTRAN's folding use the step forms,
  D and F taken to be the same code as G (unconfirmed). That made FORTRAN's
  COMPLEX divided by a REAL (OTS$DIVCG_R3 of (c, 0.0)) round twice more than
  PCALC's part-by-part division: govax's FORTRAN now divides each part when
  the divisor's imaginary part is a constant 0.0, as Phase 133's notes took
  FORTRAN to do (unconfirmed: no VAX FORTRAN listing settles it), and folds
  the same way (`complexArith`); `nof90.sum` rewritten for `complex.for`,
  `complexg.for`, and `numeric.for`; FCALC.EXE rebuilt. PCALC's CMUL
  computes in G_floating, a step at a time (Phase 133's double rounding
  resolved), PCALC.EXE rebuilt; the twins agree. mth77's oracle no longer
  needs its 200-unit tolerance for the quotients. **P3:** VMS 7.1 has 116
  shared messages, ^X200 to ^X273 (the rest NOMSG); `sharedMessages` is now
  all of them, generated from the output, which corrected SHR$_NOFILES ("no
  files selected"; govax had DIRECTORY's own "no files found").
  `TestPLI135Messages` holds every line to VMS's; DEVIATIONS.md's Phase 127
  entry keeps only its three VMS 7.3 identifications.
- **2026-12-02:** Subtask 14, the debugger's reach (A.6.1), split at its
  end: A.6.2, A.6.3, A.4.2, and A.11.3 are subtask 15, the close-out 16.
  **The table** (`dbgtable`'s `table.go`, `plitable.go`) has three new
  places: `H:n`, a `*` bounds parameter's descriptor at argument n (the
  argument list, since `/OPTIMIZE` may move the frame copy to a
  register); `C:sym`, a CONTROLLED variable's anchor, its newest
  generation 16 bytes past the header, an array's descriptor there, a
  `CHARACTER(N)`'s length in the header; `E:bits:desc:base`, a DEFINED
  variable's base reference (a name, a member's path, or an element of
  constant subscripts), constant POSITION, and for computed bounds the
  frame descriptor. An M line may end with a base place for a sized
  structure's member: its After's past slot (`P:`, or `I:` in a register
  cell), a sized string's address-and-length slot, a sized array's
  descriptor (`G:`). The IR keeps those slots in `Program.Debug`
  (`DebugSlots`), and the register allocator links a moved slot to its
  cell (`Slot.Cell`). Strings of computed length were placed already
  (`P:`); the unplaced rule is `reachable`. Found on the way: a
  CONTROLLED variable's STATIC anchor line was followed by an unplaced
  line, which the reader kept. **The debugger**: `pliStorage` returns a
  `pliWhere` (a descriptor's address beside the storage's, and a bit
  offset); `pliDescribed` takes DSC$W_LENGTH for `CHARACTER(*)` elements
  and walks FL_COLUMN descriptors by columns; a sized structure's members
  with bases are found with it (`pliMemberBases`); NOTALLOC for a
  CONTROLLED variable with no generation. **Registers at an outer level**:
  a register cell of an outer block or call level is read from what the
  call saved (`frameRegisters`), not the CPU, which held the inner
  routine's own. **DEPOSIT of a PICTURE** edits through
  `internal/pli/picture` (a number, or characters the picture could
  make; IVALOUTBNDS otherwise). **The listing's map** (subtask 6's
  leftover): a sized structure has no size, and a member after a sized
  one is `offset n by after MID`, from that member's end. Unplaced still:
  DEFINED on a base through a pointer, with computed subscripts (iSUB
  among them), in an array of structures, or with a computed POSITION;
  BASED arrays of computed bounds and REFER'd structures. Tests:
  `TestDebugTable` (new places); `TestPLIReach` (every form, examined and
  deposited, both modes, an outer routine's register cells reused by the
  inner one; checked to fail without `frameRegisters`);
  `TestPLIColumnMajorArgument` (FORTRAN's `%DESCR` of `IA(2:3,4)`,
  checked to fail without the column walk); `TestSizedStructureMap`.
  PLI-MANUAL.md 16.2 and 16.5, PLI-INTERNALS.md 19.11 and 16.6 marked; Phase
  132's item marked.
- **2026-12-02:** Subtask 15. **SET BREAK by a PL/I name** (A.6.2): the
  debugger's `evalWhole`, when an expression fails, tries
  `pliRoutineAddress` (`plilines.go`), the table's PL/I names: `INNER`,
  `BEGIN%16`, a path of the blocks around (`DBGP\INNER`, under PLI
  `DBGP.INNER`), the module's name first if given; so SET BREAK, SET
  TRACE, CANCEL BREAK, /RETURN, and EXAMINE/SOURCE take them. A name two
  blocks have is the one PL/I's scope finds from the current block, else
  one in its module, else the first sorted (govax's; VMS's unconfirmed).
  **The file's block** (A.6.3): the declarations outside every procedure
  are a table block of their own, `$FILE.` (`dbgtable.PLIFileBlock`),
  written once (`writeFileTable`) when the file declares a variable, the
  parent of each external procedure, so the walk outward lets a
  procedure's `PS.E` hide the file's `FS.E`; SHOW SYMBOL names its
  variables `MODULE\NAME`. BASED pointers and DEFINED bases are now
  found by `MODULE\MACRO-name\`, as a PL/I name may be two blocks'.
  **STRING's FCB** (A.4.2): PLIGRTL keeps the string FCBs in use on
  `STRING_LIST` (a link longword past the file fields, STRING_FCB 88),
  each with its statement's state in `FCB_BUSYSTATE`; `STRING_BEGIN`,
  given the statement's frame, first gives back each whose state is at or
  below it (a GOTO left it: PLIG$IO_BEGIN's RECURSIO rule), with its GET
  field buffer (`STRING_FREE`). No new entry, GSMATCH unchanged;
  plirtl.exe rebuilt. Corpus `strgoto` (worked by hand): 100 abandoned
  statements had leaked 285,600 bytes by LIB$STAT_VM, now 0. **The flaky
  test** (A.11.3): `TestLink_imageHeaderNames` and `TestMacro_headers`
  ran in parallel while setting `dclcmd.BuildVersion`, which every LINK
  reads, so MAIN2.EXE could get `GOVAX V1.0-118` for its linker ID, past
  the mask, which also began the IHI block at 0x58, not 0x60 (reproduced
  with the old mask and a set version: 0xA8 is `1`). Both tests isolated
  (`testproc.Isolate`); the mask covers the whole linker ID. Found on the
  way: the debugger's HELP PLI_Programs still said CONTROLLED and DEFINED
  variables are unknown (subtask 14 had made them known); rewritten with
  SET BREAK's names, the help library rebuilt. Tests:
  `TestPLIBreakAtRoutineName`, `TestPLIFileLevelScope` (checked to fail
  without the file block), `TestDebugTableFileBlock`, corpus `strgoto`.
  PLI-MANUAL.md 16.5, PLI-INTERNALS.md 19.12 (12.10, 16.6, and 17.6 marked);
  Phases 128, 132, and 133's items marked.
- **2026-12-02:** Subtask 16, the close-out. **PLI-MANUAL.md**: 12.5 gains the
  FTN$ table (answer 5: FORRTL's FOR$SECNDS, DATE, DATE_T_DS, TIME,
  TIME_T_DS, IDATE, JDATE, ERRSNS, EXIT, and JMVBITS by their FTN$ names;
  the names the for83 probe called FORRTL by); chapter 14's source list
  gains PLIRTL_DATA.MAR, and the `PLI$_` values "are" VMS's; 7.7 and
  chapter 17 no longer say a string of computed length stands only in an
  assignment or a PUT (nor that conversions are `OTS$_INPCONERR`, which
  Phase 127 had ended); chapter 17 gains the phase's VAX-11 choices
  (array copies' bounds under /CHECK, DEFINED's fit, the AREA(*)
  descriptor, the dope vector, DATE and TIME, a STRING statement left by
  GOTO, a CONVERSION ON-unit going on, the debugger's shared names);
  chapter 19 says PCALC uses no extension. **PLI-INTERNALS.md** 19.13,
  what the errata leave. **HELP PLI**: Strings (conversion errors are
  ERROR, CONVERSION first), Conditions (IBM's four), VMS (FTN$ names),
  PLIGRTL (the old name, and the clock's, data-directed, and ONSOURCE
  routines); the help library rebuilt. **Marked where written**: Phases
  124, 125, 127, 128, 130, and 134's items this phase resolved. **PLAN.md**:
  the table's row and a Phase 135 paragraph. "Where things stand" written.
  The phase is done.
