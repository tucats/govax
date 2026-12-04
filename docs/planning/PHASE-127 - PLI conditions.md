# Phase 127 — PL/I conditions: ON-units, SIGNAL, and non-local GOTO

**Status:** done 2026-12-01. Subtask 1, the survey (Part A) and the probe
(`testdata/pli127`), written 2026-12-01, its recommendations accepted under
the author's standing instruction and A.15's question 1 answered by the
author the same day ("The review"); subtasks 2 to 10 done 2026-12-01.
"Where things stand", at the end, is the follow-up list. Needs Phase 125.
Part of the PL/I program laid out in `PHASE-119 - PLI support.md`
(Decisions 11, 16).

## Goal

PL/I's condition handling as VAX-11 PL/I builds it on VMS's (the 1983
manual's chapter 15, the User's Guide's chapter 17):

- **ON** for every condition of Table 15-1 (ANYCONDITION, ENDFILE,
  ENDPAGE, ERROR, FINISH, FIXEDOVERFLOW, KEY, OVERFLOW, UNDEFINEDFILE,
  UNDERFLOW, VAXCONDITION(value), ZERODIVIDE), with an ON-unit (a
  statement or BEGIN block) or SYSTEM *(SYSTEM is IBM's, not VAX-11
  PL/I's: dropped by the survey, A.2)*; **REVERT**; **SIGNAL**;
- the ON-unit table in each establishing frame and GOVAX$PLIRTL's
  `PLIG$HANDLER` (Decision 11), mapping VMS's conditions to PL/I's;
- **ON-units** compiled as nested blocks, with **ONCODE**, **ONFILE**,
  **ONKEY**, and **ONARGSLIST** (the signal and mechanism arrays, the
  User's Guide's 17.1.3 layout);
- **completion** of an ON-unit by each condition's rule, **RESIGNAL**,
  and **non-local GOTO** out of ON-units and nested blocks to any
  enclosing block's label (constant or variable), unwinding the frames
  between (`PLIG$GOTO` over `$UNWIND`);
- **the main procedure's default handling** (the 1983 manual's list:
  ENDPAGE's PUT PAGE, ERROR then FINISH then VMS's catch-all, UNDERFLOW's
  message and zero with `OPTIONS(UNDERFLOW)`, others as ERROR) and
  **FINISH** at STOP, at the main procedure's return, and at an
  unhandled error;
- PL/I's condition values in `vmsdef` from the **PLIMSG probe**, with
  govax's texts (`%PLI-F-ERROR, PL/I ERROR condition`).

## Non-goals

- The I/O conditions' sources (ENDFILE, ENDPAGE, KEY, UNDEFINEDFILE are
  signaled by Phases 128 and 129); this phase makes them handleable and
  tests them with SIGNAL.
- Full PL/I's CHECK, CONDITION, SIZE, STRINGRANGE, SUBSCRIPTRANGE.

## What exists

- VMS condition handling (Phase 70 and earlier): frame handlers,
  `$UNWIND`, LIB$SIGNAL, LIB$STOP, LIB$MATCH_COND, traceback, exit
  handlers; integer and decimal overflow traps (Phase 70's `inttrap.go`).
- Phase 125's LABEL and ENTRY values with frames.

## What must be created

- **The probe** (`testdata/pli127`; wanted by the author, PHASE-119's
  review, answer 3): a MACRO program on the simh VAX that
  finds the PLI facility's number from one known message and calls
  `$GETMSG` for each message number, printing each value and
  identification (no texts kept), and a procedure to run it; its log in
  `vax/`; the values into `vmsdef` (`PLI$_` names) with a test holding
  them to the log.
- `vmsdef/plimessages.go` (our texts), GOVAX$PLIRTL's `plig_condition.mar`
  (the handler, the main handler, FINISH, ONCODE and its siblings) and
  `plig_goto.mar` (non-local GOTO).
- sema's ON, REVERT, SIGNAL, and ON-unit restrictions (what an ON-unit
  may contain, the manual's 15.1.1); the frame's ON-unit table in the IR.

## What must be carried forward

- Phases 128 and 129 signal their conditions through one GOVAX$PLIRTL routine
  (`PLIG$SIGNAL_FILE`) carrying the file, so ONFILE and default handling
  work for them unchanged.
- Each condition's continuation rule, as a table in GOVAX$PLIRTL with its
  source in the manual.

## Design notes

- **One handler per frame**: VMS allows one handler at `0(FP)`; a block
  with ON statements gets `PLIG$HANDLER` there at entry, and the table's
  cells say which ON-units are live. A block without ON statements has no
  handler, so the search passes to its caller as PL/I's dynamic rule
  requires.
- **ON-units as nested blocks**: called by the handler with the
  establishing frame as their static link, so they see that block's
  variables. A GOTO out is a non-local GOTO to the label's frame; normal
  completion returns to the handler, which returns SS$_CONTINUE (or, for
  ERROR of fatal severity, goes on to FINISH and resignals).
- **Non-local GOTO**: `PLIG$GOTO(label address, frame)` unwinds with
  `$UNWIND` to the frame (handlers of the frames passed see SS$_UNWIND),
  then jumps; govax's `$UNWIND` is VMS's (Phase 70).

## Open questions

- Which hardware conditions VAX-11 PL/I's handler maps to which PL/I
  conditions beyond Table 17-1 (`SS$_FLTOVF_F` and the fault forms).
  *(Answered by the survey, A.4 and A.9: both forms; MTHRTL's
  FLOOVEMAT and FLOUNDMAT too, unconfirmed.)*
- Whether ERROR's default action for a warning-severity VMS condition is
  to continue (the manual's text suggests it). *(Answered by the survey,
  A.10: it is reported and the program goes on.)*

## Subtasks

Revised by the survey (A.14; A.15, question 13).

1. **Survey** (done 2026-12-01): chapter 15, 16.5, and 19.2's condition
   built-ins; the User's Guide's chapters 4.1.1 and 17 and Appendix B; the
   probe written and rehearsed on govax (`testdata/pli127`), written as
   Part A.
2. **The PLIMSG probe** (done 2026-12-01) run on the simh VAX; `PLI$_` values in `vmsdef`
   (they are also what Phase 130's `$PLIDEF` module declares), our texts
   in `vmsdef/plimessages.go`, a test holding both to the run.
3. **ON, REVERT, SIGNAL** (done 2026-12-01) and the ON-unit table; `PLIG$HANDLER` and its
   condition map for the computational conditions; sema's rules
   (CNDNAMEVAL, NOTINTVAL, RETURNON).
4. **ON-units as nested blocks** (done 2026-12-01), ONCODE, ONARGSLIST, ONFILE, ONKEY,
   VAXCONDITION, ANYCONDITION, SS$_UNWIND to an ON-unit.
5. **Non-local GOTO** (done 2026-12-01) and unwinding (`PLIG$GOTO`), from ON-units and
   nested blocks, through label constants of enclosing blocks and LABEL
   values of other activations.
6. **RESIGNAL, each condition's completion rule, and conditions within
   ON-units** (done 2026-12-01) (the search past the earlier condition's frames, A.6).
7. **The main procedure's default handling and FINISH** (done 2026-12-01): `PLIG$MAIN_HANDLER`,
   STOP's and the main RETURN's FINISH, the exit handler's, the
   unhandled condition's message in PL/I's terms.
8. **The interim conditions become PL/I's** (done 2026-12-01): `PLIG$ERROR`'s codes,
   the conversions' `OTS$_` values, MTHRTL's conditions, LIB$GET_VM's
   failure (A.12).
9. **End to end** (done 2026-12-01): programs that recover from overflow and zero division,
   a recursive search abandoned by a GOTO, FINISH cleanup, traceback of
   an unhandled condition.
10. **Close-out** (done 2026-12-01): PLI-INTERNALS.md's section on conditions; PLI-MANUAL.md's
    chapter; HELP PLI's topic.

## Progress log

- **2026-11-29:** Planned with Phase 119.
- **2026-12-01:** Subtask 1, the survey, written as Part A: the 1983
  manual's chapter 15, 16.5, 14.8, and 19.2's ONARGSLIST, ONCODE, ONFILE,
  and ONKEY; the User's Guide's 4.1.1 (Table 4-1), chapter 17, and
  Appendix B's run-time messages; what earlier phases left. The scanned
  User's Guide has only its odd pages (the PDF too), so 17.1.1, 17.2.2's
  start, 17.3.3's start, 17.4's start and 17.4.1's first half are lost;
  what survives, with the 1983 manual, settles both of the phase's open
  questions (A.8, A.10). Found: a second condition raised in an ON-unit
  is searched for in the frames the first one's search passed, the same
  ON-unit and all (the Guide's 17.4.3, Figure 17-7), where VMS's own
  search skips them (A.6); floating overflow, divide, and underflow are
  faults on the VAX, so an ON-unit's normal return re-executes the
  instruction (A.9); the Guide's Table 4-1 and 17.4.1 disagree on FINISH
  after a fatal ERROR (A.10); `ON ... SYSTEM` and SNAP aren't VAX-11
  PL/I's (Phase 121 already reports them LEFTOUT), so the goal's "or
  SYSTEM" goes (A.2). The probe (`testdata/pli127`: `pli127.mar`,
  `pli127p.mar`, `pli127.com`, the exchange scripts, README) finds the
  PLI facility's number, from `PLI$_ERROR` if LINK defines it and by a
  scan of `$GETMSG`'s facility names otherwise, and lists every message's
  value and identification, no text; since `$GETMSG` shows the asked-for
  severity, not the message's, a second stage LINKs a `.LONG PLI$_ident`
  per message to get each value whole (A.13). Rehearsed on govax with FOR
  in PLI's place (the 72 FOR messages, their severities from LINK) and
  with PLI (no PLIMSG.EXE: the scan of all 4,095 facilities ends with
  `N PLI`); govax has no SEARCH, so the procedure TYPEs its output.
- **2026-12-01:** The review: accepted under the author's standing
  instruction, but for question 1 (A.15), which touches Phase 119's
  answer 3 and waits for the author ("The review").
- **2026-12-01:** Question 1 answered: PLIRTL and PLIMSG may be used for
  messages and condition values, short of working out PLIRTL's entry
  points and parameters; the probe's link against PLIRTL.EXE stays.
- **2026-12-01:** Subtask 2, the PLIMSG probe. The author ran it on the
  simh VAX (VMS 7.1, a VAX 8600; PLIMSG.EXE and PLIRTL.EXE of
  10-DEC-1996); its output is `testdata/pli127/vax/`. LINK found
  `PLI$_ERROR` (001E802C) in the default libraries, so the facility,
  **30** (^X1E), came without the scan. `$GETMSG` knows 965 message
  numbers of it: **129 of PLI's own** (^X1000 to ^X1080: VAXCOND, ENDPAGE,
  ENDFILE, UNDFILE, KEY, ERROR, ANYCOND, ZERODIV, FIXOVF, FINISH, then the
  run-time errors, CNVERR, IOERROR, FILENAME, NOSELECT, LABELRANGE,
  INCRETURN, ..., and full PL/I's conditions, CONVERSION, SIZE,
  STRRANGE, SUBRG, AREA, ..., which VAX-11 PL/I's manuals lack), and the
  836 system and shared messages `$GETMSG` shows under any facility's
  name. Stage 2's two links agree: the default libraries define all 129
  `PLI$_` symbols, severities included. Results for the plan (A.16):
  there is **no PLI message for OVERFLOW or UNDERFLOW**; ENDPAGE and
  VAXCOND are warnings, FINISH a success, the other conditions fatal,
  and the secondary errors informational. `testdata/pli127/decode.go`
  writes `plimsg.txt` (the 129 values), merged into `LibrarySymbols` by
  `internal/vmsdef/gen -into library -values`, so LINK resolves `PLI$_`
  names; `vmsdef/plimessages.go` (`PLIFacility`, `pliMessages`) has the
  messages, VMS's identifications and `$FAO` counts with texts of our
  own (`%PLI-F-ERROR, PL/I ERROR condition`), found by `LookupMessage`;
  facility 30 is named PLI for the shared messages. `TestPLIMessagesAsVMS`
  holds all of it to the run. Found: VMS 7.1 has 103 shared (SHR$)
  messages govax lacks, and shows three long system identifications cut
  to 15 characters; logged in DEVIATIONS.md (no texts to add them from),
  known to the test. Checked on govax: a MACRO program signaling
  `PLI$_ENDFILE` with a file name gets `%PLI-F-ENDFILE, PL/I ENDFILE
  condition, file SYSPRINT` and the traceback.
- **2026-12-01:** Subtask 3, ON, REVERT, and SIGNAL. sema
  (`conditions.go`): Table 15-1's conditions by GOVAX$PLIRTL's numbers
  (`CondCode`), each with the value SIGNAL signals (A.16); `On` (the
  condition, the ON-unit block, its cell), `Revert`, `Signal`, and
  `Resignal` (CALL RESIGNAL(), no arguments); a single-statement ON-unit
  made a begin block while the declarations are read (`wrapOnUnit`, which
  now reports BADACTION), every ON-unit a nested block marked `OnUnit`;
  a file's condition takes SYSIN or SYSPRINT (`fileRef`, shared with the
  FILE option; the FILE attribute is still Phase 128's); VAXCONDITION's
  value converted to FIXED BINARY(31); messages CONDNAME, CNDNAMEVAL,
  CONDFILE, CONDVALUE, NOTINTVAL, RETURNON (in an ON-unit and its begin
  blocks, not its procedures); a block with ON statements reserves its
  ON-unit table at the top of its frame (`OnTableSize`: 16 bytes a cell,
  the count at -4(FP)). The IR (`lowercondition.go`): `SetHandler` puts
  PLIG$HANDLER at 0(FP), and the entry code (and each entry point's) sets
  the count and empties the cells; ON makes the ON-unit's routine
  (`outer.ON$n`) and calls PLIG$ON(cell, condition, qualifier, routine);
  REVERT calls PLIG$REVERT; SIGNAL calls LIB$SIGNAL with the condition's
  value, a file's condition with three arguments more (the file's name
  by descriptor, for the message's !AS; the file's cell; flags, 1 for
  SIGNAL); a file's identity is its cell, an external longword in a
  section named for it (Decision 12's "cell in the program holding the
  FCB's address", made here for Phase 128); `GlobalAddr` is a global
  symbol's address (G^). GOVAX$PLIRTL's PLIRTL_CONDITION: PLIG$ON,
  PLIG$REVERT, PLIG$HANDLER (the condition map from VMS values to PL/I
  conditions, hardware traps and faults, the PLI$_ values, MTHRTL's
  FLOOVEMAT and FLOUNDMAT; the frame's cells searched VAXCONDITION, the
  condition's own (its file's), ANYCONDITION; the ON-unit called through
  CALL_UNIT with CALLG of the handler's own argument list, R1 the
  establisher's FP), and PLIG$RESIGNAL (finds the ON-unit's frame by its
  saved PC, UNIT_RETURN, and sets CALL_UNIT's flag); vector entries 232
  to 256, GSMATCH 1,11. Found while testing: the storage map called every
  routine "an external procedure"; now a begin block, an internal
  procedure, and an ON-unit are named so. Corpus: `conds.pli` (both
  paging modes); goldens `conditions` in sema (every message), ir, and
  codegen; `statements` changed. PLI-MANUAL.md's 9.1 to 9.3, and 6.9.
- **2026-12-01:** Subtask 4, the condition built-ins. ON-units were
  nested blocks from subtask 3 (VAXCONDITION and ANYCONDITION too); here
  ONCODE(), ONARGSLIST(), ONFILE(), and ONKEY() (sema's `onBuiltin`, four
  new `Fn`s of `BuiltinCall`): inside an ON-unit or a begin block in one
  (the same `inOnUnit` as RETURNON) they read the ON-unit's argument list,
  which every ON-unit's entry code saves from AP (`$ARGLIST`; the IR's
  `Register` takes AP now) and the built-ins reach through the static
  links (`onArgs`); anywhere else they are the constants 0, NULL(), and
  ''. ONCODE is GOVAX$PLIRTL's PLIG$ONCODE(argument list) (the signal
  array's value), ONARGSLIST the argument list itself, and ONFILE and
  ONKEY PLIG$ONFILE and PLIG$ONKEY(argument list, string, length), which
  copy a file condition's name (at most 31 characters) or key (255) into a
  frame temporary, the null string for a SIGNAL's (flags bit 0) or any
  other condition. A file condition's signal now has four arguments: the
  name, the cell, the flags, and the key's descriptor (0 for none).
  Vector entries 264 to 280, GSMATCH 1,12. SS$_UNWIND reaching an
  ON-unit needs an unwind, so it is tested with subtask 5's non-local
  GOTO. Corpus: `oncode.pli` (both paging modes); goldens `conditions` in
  sema, ir, and codegen extended. PLI-MANUAL.md's 9.3.
- **2026-12-01:** Subtask 5, non-local GOTO. sema: a GOTO to a label of
  a block around its own (`Goto.Block`), a constant element of an outer
  label array (a computed subscript NOTIMPL), and an outer label as a
  LABEL value (`LabelConst.Block`), each marking the blocks between as
  needing the static link (`upLevel`); the NOTIMPLs go. The IR: the
  label's block is the outer routine's, found through its lowerer (kept
  by block while nested blocks are lowered, `outerLabel`) and marked
  `Exported`, which codegen labels ROUTINE.$Gn so a nested routine can
  name it (`CodeAddr`, and `SetLabel` with an outer routine and its
  frame); the GOTO is a call of PLIG$GOTO(address, frame), the frame the
  static link walked out. A GOTO through a LABEL value of another
  activation (`JumpVia`) calls PLIG$GOTO instead of PLIG$ERROR(2), whose
  code 2 is unused now. GOVAX$PLIRTL's new PLIRTL_GOTO: PLIG$GOTO puts
  GOTO_HANDLER in its own frame and signals PLI$_INTERNAL with the
  address and frame; the handler, called first (depth 0), counts the
  frames from PLIG$GOTO's out to the target and calls $UNWIND(depth,
  address), so every frame between has its handler called with
  SS$_UNWIND (VAXCONDITION(SS$_UNWIND) and ANYCONDITION ON-units run) and
  the label's frame resumes at the label; a target not on the stack
  resignals, which VMS reports as PLI$_INTERNAL. Vector entry 288,
  GSMATCH 1,13. Checked: out of an ON-unit (through CALL_UNIT, the
  handler's, and VMS's dispatcher frames), out of a begin block, through
  a LABEL value three calls down, 20,000 escapes from a ZERODIVIDE
  ON-unit in a loop, then an unhandled condition still reported. An
  exception's signal and mechanism arrays stay on the stack of the frame
  it happened in until that frame returns, as on VMS. Found while
  testing: NOTIMPL's "a ENTRY value" (now `diag.Article`). Corpus:
  `nonlocal.pli` (both paging modes); goldens `nonlocal` in ir and
  codegen, sema's `gotos` and `conditions`, codegen's `gotos` (PLIG$GOTO).
  PLI-MANUAL.md's 7.3 and 9.4.
- **2026-12-01:** Subtask 6, completion and conditions inside ON-units.
  RESIGNAL was subtask 3's. **Faults** (revisiting A.9 and question 6's
  guard, which would end a loop whose ON-unit mends a divisor and meets
  another zero at the same PC): an ON-unit that ends normally after
  SS$_FLTOVF_F, SS$_FLTDIV_F, or SS$_FLTUND_F has the program go on after
  the faulting instruction, as after a trap (CALL_UNIT moves the signal
  array's PC with SKIP, which decodes the instruction's length: the
  opcodes that can fault, the F, D, G, and H ADD, SUB, MUL, and DIV and the
  narrowing CVTs, in a table with their operands' sizes, and the operand
  specifiers by the VAX Architecture's modes; an opcode not in the table
  is resignaled); its result is left undefined, as 15.1.4 says.
  **Conditions inside an ON-unit** (A.6): CALL_UNIT's frame has
  NESTED_HANDLER, which VMS calls after the ON-unit's own frames and
  before it skips to the first condition's establisher's caller; it
  searches the PL/I frames from the first condition's frame (the
  establisher's index less the mechanism array's depth, counted along the
  frame chain from CALL_UNIT's, whose own AP it keeps at -8(FP), a frame's
  saved AP being its caller's) out to the establisher, calling an ON-unit
  it finds with the second condition and a mechanism array naming its
  frame, going on past one that resignals. The per-frame search is
  SEARCH_FRAME, PLIG$HANDLER's too. Found while testing: inside the
  image, the name PLIG$HANDLER is the routine, not the vector entry a
  program's frames hold, so the vector has a global label of its own for
  it, PLIG$$HANDLER_ENTRY. Checked with /G_FLOAT too (DIVG, DIVH).
  Corpus: `onfaults.pli` (both paging modes). PLI-MANUAL.md's 9.4.
- **2026-12-01:** Subtask 7, the main procedure's default handling and
  FINISH. Every main procedure now has PLIG$MAIN_HANDLER at 0(FP) and an
  ON-unit table, its count alone when it has no ON statements (sema's
  `Block.OnTableSize`), and its RETURN and END call PLIG$FINISH before the
  value goes in R0 (codegen). PLIG$MAIN_HANDLER: the main procedure's own
  ON-units, then, for a condition none took (A.10): ENDPAGE and FINISH go
  on; UNDERFLOW writes the condition's message with its severity made a
  warning (the program goes on: govax's choice) and clears FU in the
  signal array's PSL, so the instruction runs again and gives zero; a
  fatal ERROR runs FINISH and is resignaled; any other is ERROR,
  searched for (`WALK_FRAMES` with PLI$_ERROR, the original signal array,
  so ONCODE is the original) in every frame from the condition's out,
  and with none reported in PL/I's terms (`PLI_MESSAGE`: PLI$_ERROR with
  the condition's severity, then the PL/I condition's message, a file's
  with its name, VAXCOND with the value for a condition PL/I has no name
  for, nothing more for OVERFLOW and UNDERFLOW) before VMS reports it.
  `WALK_FRAMES` (from, to, depth, or every frame to the stack's end) is
  now NESTED_HANDLER's search too, and knows a main procedure's frames
  by a second vector label, PLIG$$MAIN_ENTRY. FINISH (PLIG$FINISH, once,
  whichever comes first): STOP (PLIG$STOP calls it before $EXIT), the
  main procedure's end, a fatal ERROR, and image exit otherwise, through
  an exit handler PLIG$ON declares with the first FINISH ON-unit
  (EXIT_FINISH), which SYSPRINT's exit handler also calls first, so a
  FINISH ON-unit's PUT at exit is written; it searches every active
  frame with a PLI$_FINISH signal array of its own, the innermost ON-unit
  taking it, and with none writes nothing (Table 4-1). STOP in a FINISH
  ON-unit therefore ends the program rather than looping as the User's
  Guide's 17.4.3 warns (once only; unconfirmed). Vector entries 296 and
  304, GSMATCH 1,14. The seventeen corpus programs that end in an
  unhandled condition gained the PL/I lines (checked to differ from
  their old outputs by those lines only), and `flound` now goes on after
  its underflow; tests holding a main procedure's frame offsets or MACRO
  file (TestCompileMetric and the rest) and every golden with a main
  procedure changed; PLI-MANUAL.md's METRIC and SQUARES listings, and
  PLI-INTERNALS.md's. Corpus: `finish.pli` (both paging modes),
  `finerr.pli`. PLI-MANUAL.md's 9.6. The full suite passed.
- **2026-12-01:** Subtask 8, the interim conditions become PL/I's.
  PLIG$ERROR(code) now signals PLI$_ERROR with the cause as a second
  message (the User's Guide's 16.5.3's chain) by LIB$SIGNAL, so ERROR and
  ANYCONDITION ON-units take it: 1 PLI$_NOSELECT, 3 PLI$_LABELRANGE, 4
  PLI$_INCRETURN, 5 GOVAX-I-NOGENERATION, 6 PLI$_NOVIRMEM, 7 (new: FREE
  of a null pointer, split from 6) GOVAX-I-FREENULL, 8 PLI$_CNVERR, 9
  PLI$_CVTPICERR; the two govax causes are messages of govax's own
  facility (vmsdef's `GovaxNoGeneration`, `GovaxFreeNull`). An ON-unit
  that ends normally can't continue these: the image exits with
  PLI$_ERROR (unconfirmed). The conversions (PLIRTL_CONVERT's three, a
  float too large for its format among them, and PLIRTL_PICTURE's two)
  call PLIG$ERROR instead of LIB$STOP of OTS$_INPCONERR or
  OTS$_OUTCONERR. PLIG$ONCODE gives the cause for such an ERROR (Table
  17-1's "specific status value"; 16.5.2's ONCODE() = RMS$_RNF). MTHRTL's
  conditions other than FLOOVEMAT and FLOUNDMAT stay VMS conditions PL/I
  has no name for, ERROR by the main procedure's default. Found while
  testing: a GOTO from an ON-unit to an element of an outer block's label
  array by a computed subscript was NOTIMPL, now compiled as a chain of
  tests and non-local GOTOs (LABELRANGE for none). The six corpus
  programs ending in these errors (selerr, ctlerr, cnverr, biterr,
  picbad, picerr) show the PLI$_ERROR chain, status %X101E802C, the four
  conversions with PLIG$ERROR's frame added to their tracebacks; their
  comments and README rows updated. Corpus: `errcodes.pli` (with its
  `.msg`; both paging modes). PLI-MANUAL.md's 9.7, and the ERROR texts in 6.10,
  7.2, 7.7, 8.2, 8.4, and 17. The full suite passed.
- **2026-12-01:** Subtask 9, end to end. The subtasks' corpus programs
  cover recovery from overflow and zero division (`conds`, `onfaults`),
  a recursive search abandoned by a GOTO (`nonlocal`), FINISH (`finish`,
  `finerr`), and the error causes (`errcodes`); two more put them
  together. `evaluate.pli`: a recursive-descent evaluator of seven
  expressions whose evaluating procedure's ON-units take a division by
  zero, an overflow, and a syntax error the parser signals as a
  VAXCONDITION value of its own, each going to a label of that procedure
  past the EXPR, TERM, and FACTOR activations between, and whose FINISH
  ON-unit writes the summary. `deeptrace.pli`: a division by zero three
  procedures deep with no ON-unit, its PL/I report, VMS's message and a
  traceback of the three procedures, then the middle procedure's FINISH
  ON-unit at image exit. Both worked by hand and right at their first run.
- **2026-12-01:** Subtask 10, the close-out: PLI-INTERNALS.md's section
  11 (VMS's side, the ON-unit table and the handlers, what an ON-unit
  knows, how one ends, the main procedure's default and FINISH, testing,
  what is left), its section 2's transfer vector, and its earlier
  sections' "until Phase 127"; PLI-MANUAL.md's chapter 9 finished (9.1 to 9.8)
  and its other chapters' mentions; HELP PLI Conditions, and the
  GOVAX$PLIRTL topic's routines (helplib.hlb regenerated); PLAN.md's row
  and summary; the earlier phase docs' follow-up items this phase did
  marked "Resolved in Phase 127" where they were written; "Where things
  stand" below. `tools/testtimes -fail` on the PL/I tests: none of 298
  over 30 seconds (none over 5). The full suite passed.

# Part A — the survey (2026-12-01)

What PL/I's conditions must do, from the 1983 manual (*Programming in
VAX-11 PL/I*: chapter 15, 16.5, 14.8, and 19.2, cited by section) and the
1980 *VAX-11 PL/I User's Guide* (UG, cited by section; its scan has odd
pages only, so some of chapter 17 is lost), with what govax has and the
choices this phase makes.

## A.1 Where earlier phases left conditions

- **The parser** reads ON (`ast.On`: the condition, its parenthesized
  file or value, the on-unit), REVERT, and SIGNAL; `ON ... SNAP` and
  `ON ... SYSTEM;` are LEFTOUT (Phase 121). sema checks an on-unit's
  statement kind (BADACTION) and reports ON as NOTIMPL; REVERT and
  SIGNAL are NOTIMPL too. ONARGSLIST, ONCODE, ONFILE, ONKEY, and the
  RESIGNAL subroutine are known built-in names, not compiled.
- **The hardware conditions already happen**: every routine's entry mask
  sets IV and DV (integer and decimal overflow trap), and a procedure
  with `OPTIONS(UNDERFLOW)` sets PSW<FU> with BISPSW after its `.ENTRY`.
  They reach VMS's catch-all.
- **The interim ERRORs** (A.12): `PLIG$ERROR(code)` writes a `%PLIG-F-ERROR`
  line and does LIB$STOP of SS$_ABORT: 1, an unmatched SELECT; 2, a GOTO
  through a LABEL value of another activation; 3, a label array element
  that labels nothing; 4, a function's END reached; 5, a CONTROLLED
  variable with no generation; 6, ALLOCATE's or FREE's failure. The
  conversions signal `OTS$_INPCONERR` and `OTS$_OUTCONERR` with LIB$STOP.
- **STOP** is `PLIG$STOP`: `$EXIT` of SS$_NORMAL, no FINISH. The main
  procedure's RETURN is a RET (R0 = 1); the image's exit handler (Phase
  120's) writes SYSPRINT's last line. No handler is at `0(FP)` anywhere
  (Phase 120 left `PLIG$MAIN_HANDLER` and `PLIG$MAIN_RETURN` here).
- **Blocks and labels** (Phase 125): every block, begin blocks included,
  is a routine with its own frame, called with its parent's FP in R1 (the
  static link); a begin block's RETURN is passed out by a code in R0. A
  LABEL value is two longwords, the statement's address and its
  activation's FP. A GOTO to a label of another block is NOTIMPL in sema
  (`a GOTO out of its block`), and one through a LABEL value of another
  activation is `PLIG$ERROR` code 2 at run time.
- **VMS's side** (Phase 70 and earlier): frame handlers at `0(FP)`, the
  signal and mechanism arrays, LIB$SIGNAL, LIB$STOP, `$UNWIND` (depth and
  new PC; each removed frame's handler called with SS$_UNWIND), the
  search's "multiply active signals" skip (`pastSearchedFrames`, after a
  handler's own frame's handler is called), exit handlers called from
  `$EXIT`'s own context, the catch-all (message and traceback; the image
  ends only for a severe condition or LIB$STOP).

## A.2 The ON statement (15.1)

- `ON condition on-unit;` is executable: it establishes the on-unit for
  the rest of its block's activation and every activation dynamically
  descended from it, until the block ends, a REVERT, or another ON for the
  same condition in the same block (which replaces it). An ON in a
  descendant block hides it while that block is active.
- **The conditions** (Table 15-1): ANYCONDITION, ENDFILE(f), ENDPAGE(f),
  ERROR, FINISH, FIXEDOVERFLOW, KEY(f), OVERFLOW, UNDEFINEDFILE(f),
  UNDERFLOW, VAXCONDITION(e), ZERODIVIDE; the abbreviations sema knows
  for them as the manual gives them. A parenthesized argument on any
  other is CNDNAMEVAL (UG, E); a file condition's argument must be a file
  constant or variable (the UG's message is on a lost page: govax's
  name, unconfirmed); VAXCONDITION's is an expression **evaluated when
  the ON statement runs** (15.1.4), converted to FIXED BINARY(31), a
  noninteger value NOTINTVAL (UG, W).
- **The on-unit** (15.1.1): one unlabeled statement other than DECLARE,
  DO, END, ENTRY, FORMAT, IF, ON, PROCEDURE, RETURN, SELECT; or an
  unlabeled begin block, which may hold anything but RETURN (RETURNON,
  UG, E, at any depth inside it); or a null statement. A file condition
  needs a file; ENDPAGE's a PRINT file (Phase 128 checks).
- **SYSTEM and SNAP**: neither is in the 1983 manual's ON statement, and
  Phase 121 reports both LEFTOUT. The goal's "or SYSTEM" is IBM's; it
  goes (A.15, question 2).

## A.3 REVERT and SIGNAL (15.2, 15.3)

- `REVERT condition;` cancels the current block's on-unit for that
  condition (with the same file or value), if it has one; otherwise it
  does nothing. The outer activations' on-units, or the default, apply
  again.
- `SIGNAL condition;` signals it. Footnote 1 of the UG's Table 17-1: for
  a PL/I condition "the ONCODE value corresponds to the condition message
  associated with the condition, for example, PLI$_UNDFILE, PLI$_KEY", so
  SIGNAL ZERODIVIDE is LIB$SIGNAL of `PLI$_ZERODIV`, not of a hardware
  value; SIGNAL VAXCONDITION(e) is LIB$SIGNAL of e's value. A SIGNAL of a
  file condition carries the file (ONFILE is then the null string, 19.2:
  so the file only finds the on-unit). Each condition's `PLI$_` value
  comes from the probe (A.13).
- After an on-unit for a SIGNAL ends normally, the statement after the
  SIGNAL runs (15.1.3: "ON-units that execute as a result of a SIGNAL
  statement" are the predictable case).

## A.4 What each condition is, and how its on-unit completes (15.1.3, 15.1.4)

| Condition | Raised by | ONCODE (UG Table 17-1) | Normal completion |
|---|---|---|---|
| ANYCONDITION | any condition no specific on-unit takes | its value | as that condition's |
| ENDFILE(f) | GET or READ past the end (Phases 128, 129) | PLI$_ENDFILE | the statement after the GET or READ |
| ENDPAGE(f) | PUT past the page size (Phase 128) | PLI$_ENDPAGE | line set to 1, the PUT goes on *(read by Phase 128's survey, its A.6: line 1 only if the ON-unit starts a page; otherwise the line counts on)* |
| ERROR | the RTL's errors, SIGNAL ERROR, the default for others | the original error's value | "unpredictable", but for documented cases |
| FINISH | STOP, the main procedure's RETURN or END, image exit, SIGNAL FINISH | PLI$_FINISH | after SIGNAL FINISH: the next statement; otherwise the program ends |
| FIXEDOVERFLOW | SS$_INTOVF, SS$_DECOVF | either | back to the point of interruption, "unpredictable" |
| KEY(f) | a key error (Phase 129) | RMS$_RNF, RMS$_DUP, ... or a PLI$_ value | the statement after |
| OVERFLOW | SS$_FLTOVF (SS$_FLTOVF_F on this VAX, A.9) | SS$_FLTOVF | the point of interruption, "unpredictable" |
| UNDEFINEDFILE(f) | OPEN's failure (Phases 128, 129) | an RMS$_ or PLI$_ value | after an explicit OPEN, the next statement; see 15.1.4 for the implicit |
| UNDERFLOW | SS$_FLTUND (_F), only under `OPTIONS(UNDERFLOW)` | SS$_FLTUND | the point of interruption, "unpredictable" |
| VAXCONDITION(v) | a condition whose value is v | v | the point of interruption |
| ZERODIVIDE | SS$_INTDIV, SS$_FLTDIV (and DIVP's, which is SS$_FLTDIV), SS$_FLTDIV_F | SS$_FLTDIV | the point of interruption, "unpredictable" |

- **The condition map** is a table in GOVAX$PLIRTL (the phase's "each
  condition's continuation rule, as a table ... with its source in the
  manual"): VMS value (without severity) to PL/I condition, every
  `PLI$_` value of a PL/I condition included, so SIGNAL's and the
  hardware's meet.
- **A condition's search within one frame** (UG 17.4.2): a VAXCONDITION
  on-unit for the exact value first, then the PL/I condition's on-unit
  (with its file, for a file condition), then ANYCONDITION.
- **SS$_UNWIND**: during an unwind, each removed frame's handler is
  called with SS$_UNWIND; VAX-11 PL/I gives it to a VAXCONDITION(SS$_UNWIND)
  or ANYCONDITION on-unit of that frame (UG 17.4.3's last page), and the
  unwind goes on when the on-unit ends. An ANYCONDITION on-unit that
  leaves by GOTO is therefore entered again by its own unwind; the UG's
  "special coding" (17.3.3, a lost page) is presumably a test of ONCODE()
  for SS$_UNWIND, and govax's corpus does that.

## A.5 The ON-unit table and the handlers (Decision 11)

- **One handler per frame.** A block (procedure, begin block, or on-unit)
  whose own statements include ON has, at block entry, `PLIG$HANDLER` put
  at `0(FP)` and an **ON-unit table** in its frame: a cell per ON
  statement of the block (the count fixed at compile time), each four
  longwords: the condition's number (0, empty), its qualifier (the file's
  address, or VAXCONDITION's value), the on-unit routine's address, and
  0 (reserved). The table's address and count are at a fixed place the
  handler finds from FP: govax puts the table's address at `-4(FP)` and
  its count first in the table (unconfirmed layout; VAX-11 PL/I's isn't
  documented).
- **ON** fills its own cell, first emptying any other live cell of the
  block for the same condition and qualifier; **REVERT** empties the live
  cell for the condition and qualifier. The frame's going away drops them
  all. A block with no ON statements has no handler, so VMS's search
  passes it to its caller, as PL/I's dynamic rule wants (15.1.2).
- **The main procedure** (OPTIONS(MAIN)) always gets a handler,
  `PLIG$MAIN_HANDLER`: its own cells (if it has ON statements) and then
  the default handling (A.10). Every ENTRY of a block sets its handler,
  as every entry sets up its frame.
- **On-units are nested blocks** (`outer.ON$n`, as `outer.BEGIN$n`):
  routines the handler calls with CALLG of its own argument list (the
  signal and mechanism arrays' addresses) and R1 = the establishing
  block's FP, the static link, so they see that block's variables
  (15.1.3: "as if it were a procedure having no parameters"). A
  statement on-unit is compiled as a begin block holding it.
- **Handler results**: an on-unit's normal end returns SS$_CONTINUE; a
  CALL RESIGNAL() in it sets a flag the handler reads after the on-unit
  returns (15.4: "resignalling does not occur until execution of the
  ON-unit is completed"), and the handler returns SS$_RESIGNAL. A frame
  with no cell for the condition returns SS$_RESIGNAL at once.

## A.6 Conditions raised inside an on-unit (UG 17.4.3)

The UG's Figure 17-7: ERROR is signaled in C; B's ERROR on-unit runs;
inside it FIXEDOVERFLOW is signaled, and "PL/I locates the ON-unit
established for FIXEDOVERFLOW conditions in procedure C". And: "if the
second condition is the same condition as the first, and the ON-unit does
not establish another ON-unit, the same ON-unit will be executed
repeatedly", and STOP in a FINISH or ANYCONDITION on-unit loops for ever.
So PL/I searches **the frames the first condition's search passed**,
which VMS's own search skips (the "multiply active signals" rule: after a
handler's own frame, it goes on above the establisher).

- VMS does call the handler's own frame's handler before skipping. So
  `PLIG$HANDLER` (and the main handler) put a second routine,
  `PLIG$NESTED_HANDLER`, at their own `0(FP)` while an on-unit runs. It
  gets any condition raised in the on-unit after the on-unit's own
  frames, and searches the frames from the earlier condition's frame
  upward (found from the earlier mechanism array: the frame chain from
  the handler's frame to its establisher, `depth` frames above the
  condition's) by the same PL/I rules, calling the on-unit it finds as
  the handler would, and then returning SS$_CONTINUE or SS$_RESIGNAL. On
  SS$_RESIGNAL VMS goes on above the establisher, as for any condition.
- The loops the UG describes then happen as on VMS (A.15, question 3).

## A.7 Non-local GOTO (14.6, UG 17.3.3)

- A GOTO to a label of an enclosing block (a label constant, reached
  through the static links' frames), a GOTO through a LABEL value of
  another activation, and a GOTO out of an on-unit are non-local: the
  frames between the current one and the label's are removed, each
  frame's handler first seeing SS$_UNWIND (the UG's Figure 17-5, and its
  "each call frame ... is examined to determine if a condition ON-unit
  exists for that frame. If so, the ON-unit is called with the condition
  value SS$_UNWIND").
- **`PLIG$GOTO(address, frame)`** does it with VMS's `$UNWIND`, which
  works only inside a condition's handling. So PLIG$GOTO puts a handler
  of its own at its `0(FP)` and signals a condition private to
  GOVAX$PLIRTL (a value of govax's, unconfirmed: VAX-11 PL/I's mechanism
  is undocumented); its handler, the first VMS calls, counts the frames
  from the signal's to the target and calls `$UNWIND(depth, address)`, so
  the target frame resumes at the label. The same path serves every
  non-local GOTO, inside an on-unit or not, and unwinds through a
  handler's and VMS's dispatcher frames when it leaves an on-unit.
- After the unwind the target frame's SP is what it was when it made the
  call that led away; code after a label doesn't depend on SP (stack
  strings keep their addresses in slots), so a loop of GOTOs out of
  calls made with arguments half pushed would only grow the stack. The
  codegen's pushes are balanced within a statement, so no case is known.
- sema: a GOTO to a label of an enclosing block becomes a `Goto` with the
  label's block; NONLOCALGOTO's NOTIMPL and `PLIG$ERROR` code 2 go.
  A GOTO into a block that isn't active (an inner block's label) stays
  an error (Phase 125).

## A.8 ONCODE, ONARGSLIST, ONFILE, ONKEY (19.2, UG 17.1.3)

- **ONARGSLIST()** "returns a pointer to the location in memory of the
  argument list for an exception condition", whose layout is the UG's
  Figure 17-2: the count, the signal array's address, the mechanism
  array's (count 4, the establisher's frame, the depth, R0, R1). That is
  the handler's own argument list, which it passes to the on-unit with
  CALLG: ONARGSLIST is the on-unit's AP. Outside an on-unit, null.
- **ONCODE()** is the signal array's condition value, FIXED BINARY(31);
  0 outside an on-unit. **ONFILE()** is the file constant's name, a
  VARYING string, from the file a file condition's signal carries (Phase
  128's `PLIG$SIGNAL_FILE`); the null string outside an on-unit or for a
  SIGNAL. **ONKEY()** is the key, the same way (Phase 129).
- "Outside an on-unit" is **lexical**: in the on-unit's block or a block
  nested in it, the built-ins read the on-unit's AP through the static
  links; anywhere else they are the constants 0, null, and ''. A
  procedure called from an on-unit is outside it (19.2: "in any context
  other than an ON-unit, it returns zero").
- For an ERROR on-unit reached by the default handling (A.10), the
  arguments are the original condition's, so ONCODE is its value (UG
  Table 17-1's "a specific status value associated with the error"); the
  mechanism array's frame is then the main procedure's, not the on-unit's
  establisher's (unconfirmed).

## A.9 Faults, traps, and continuing

- On this VAX, integer overflow, integer divide by zero, decimal
  overflow, and DIVP's divide by zero are **traps** (the instruction has
  finished; SS$_CONTINUE goes on after it); floating overflow, divide by
  zero, and underflow are **faults** (SS$_FLTOVF_F, SS$_FLTDIV_F,
  SS$_FLTUND_F: the instruction hasn't finished, and SS$_CONTINUE runs it
  again). The UG's Table 17-1 names the trap forms (SS$_FLTOVF,
  SS$_FLTUND, SS$_FLTDIV), from the 11/780's early microcode; the map
  takes both forms (the phase's first open question).
- An OVERFLOW or ZERODIVIDE on-unit that ends normally after a fault
  would run the instruction again and fault again, for ever. The manual
  calls the continuation "unpredictable"; govax stops the loop: the
  handler remembers the PC of a fault it continued, and the same fault at
  the same PC next is the ERROR condition (A.15, question 6).
- **UNDERFLOW's default** (15, the main handler's list): "a message is
  printed and execution continues. The value that caused the condition
  is replaced by zero." With PSW<FU> clear the VAX gives 0 itself, so the
  handler writes the message, clears FU in the signal array's saved PSL,
  and continues: the instruction runs again and stores 0. FU stays clear
  for the rest of that activation (CALLS and RET keep it per frame), so a
  second underflow in it is 0 with no message (unconfirmed; A.15,
  question 6).
- MTHRTL's routines signal their own conditions. govax maps
  MTH$_FLOOVEMAT to OVERFLOW and MTH$_FLOUNDMAT to UNDERFLOW, and leaves
  the rest (MTH$_UNDEXP, MTH$_SQUROONEG, MTH$_LOGZERNEG, ...) to the
  default, where they become ERROR (unconfirmed: the manuals don't say;
  the phase's first open question).

## A.10 The main procedure's default handling, and FINISH

**The default** (15; UG 17.4.1), only in a program with an
OPTIONS(MAIN) procedure (17.4.2: otherwise conditions go on to VMS):

1. ENDPAGE: PUT PAGE for the file, then continue (Phase 128 gives the
   PUT PAGE; until then, continue).
2. ERROR of fatal severity: signal FINISH; if a FINISH on-unit runs and
   leaves by GOTO or signals another condition, the program goes on;
   otherwise (none, or it ends normally) resignal to VMS, which writes the
   message and traceback and ends the image.
3. UNDERFLOW: message, zero, continue (A.9).
4. Anything else: ERROR "with the severity of the original condition":
   an ERROR on-unit found runs, and if it ends normally the program goes
   on; with none, resignal to VMS, which writes the message and
   traceback and ends the image only if the condition is severe. **This
   answers the phase's second open question**: a warning or error
   severity condition with no on-unit is reported and the program goes on.

- **How**: the specific search has already passed every frame when the
  signal reaches the main handler (each PL/I frame's handler declined
  it). The main handler then walks the frame chain itself, innermost
  first, from the condition's frame up to its own, for an ERROR cell, and
  calls the first it finds as `PLIG$HANDLER` would (A.8's arguments).
  FINISH after a fatal ERROR is searched the same way.
- **The message in PL/I's terms**: the UG's 4.1.1 ("If there is a default
  PL/I condition handler, the message describes the error that occurred
  in PL/I terms") and Appendix B (FIXOVF "is displayed when the
  FIXEDOVERFLOW condition occurs or is signaled and no ON-unit exists";
  16.5.3's `%PLI-F-ERROR, PL/I ERROR condition.` and its `-PLI-I-`
  lines). govax: the main handler writes `%PLI-F-ERROR, PL/I ERROR
  condition` and the PL/I condition's line (`-PLI-F-ZERODIV, ...`) with
  `$PUTMSG`, then resignals, so VMS's catch-all writes the original
  condition's message and the traceback (unconfirmed shape; A.15,
  question 7).
- **Table 4-1 disagrees with 17.4.1**: its footnote 1 says "If the
  FINISH condition is signaled by the PL/I default condition handler
  following an ERROR condition, no FINISH ON-unit is executed", where
  17.4.1 and the 1983 manual's chapter 15 say the FINISH on-unit is
  "given a chance to execute". govax follows the 1983 manual, the
  dialect's first source (PHASE-119's Decision 1).

**FINISH** is signaled (Table 15-1, 15.1.4, 14.8):

- by **STOP** (`PLIG$STOP`: LIB$SIGNAL of PLI$_FINISH, which finds
  on-units in every active block, then `$EXIT`). The texts disagree on a
  FINISH on-unit that leaves by GOTO: 15.1.4 says that after STOP, the
  main RETURN, or image exit "the program terminates", while Table 4-1
  says "If the ON-unit does not execute a nonlocal GOTO, the program
  terminates". govax follows Table 4-1: a GOTO unwinds past PLIG$STOP
  and the program goes on; any other end of the on-unit reaches the
  `$EXIT` (unconfirmed);
- by the **main procedure's RETURN or END**: `PLIG$MAIN_RETURN`
  (deferred here by Phase 120) signals it before the RET, while the main
  frame and its on-units exist;
- by **image exit** otherwise (an unhandled severe condition, `$EXIT`
  from anywhere, Ctrl/Y and EXIT): GOVAX$PLIRTL's exit handler signals it
  once, if STOP or the main RETURN hasn't, while `$EXIT`'s caller's
  frames are still below it; an on-unit in "any block that is active"
  (15.1.5) runs;
- by **SIGNAL FINISH**: the next statement after a normal end.

PLI$_FINISH is success severity (UG Appendix B), so with no on-unit the
default resignals it and VMS writes nothing for it outside the debugger
(Table 4-1's footnote 2): the main handler simply continues it
(unconfirmed).

## A.11 SIGNAL's values and the main handler's map

The probe (A.13) gives the `PLI$_` values. The UG's Appendix B names,
among its odd pages: ENDPAGE's (its ident on a lost page), ERROR,
FINISH, FIXOVF, KEY, UNDFILE, VAXCOND ("User-defined condition"), and
ZERODIV; ENDFILE and the run-time error identifications (CNVERR,
IOERROR, FILENAME, NOTKEYD, ...) appear in 16.5.3 and Table 17-1. The
map's rows for OVERFLOW and UNDERFLOW wait for the probe's names.

## A.12 The interim conditions become PL/I's

- `PLIG$ERROR(code)` signals PLI$_ERROR (fatal) with a secondary
  condition naming the cause: a `PLI$_` value where PLIMSG has one that
  fits, else a govax `PLIG$_` value of its own (its texts the present
  ones). Its LIB$STOP becomes LIB$SIGNAL, so an ERROR on-unit can
  handle it; code 2 (a non-local GOTO) goes, as PLIG$GOTO does it.
- The conversions' `OTS$_INPCONERR` and `OTS$_OUTCONERR` become
  PLI$_ERROR with PLI$_CNVERR (UG Table 17-1's example), when the probe
  confirms the name; LIB$GET_VM's failure (`PLIG$ALLOCATE`) the same with
  LIB$_INSVIRMEM.
- Every old test that expects `%PLIG-F-ERROR` and SS$_ABORT changes with
  them, in the subtask that changes them.

## A.13 The PLIMSG probe (`testdata/pli127`)

- **Stage 1** (`pli127.mar`): `PLI$_ERROR` as LINK resolved it (0 if no
  default library defines it); if 0, a scan of facility numbers 1 to
  4095, asking `$GETMSG` for the facility's name only (flags 8) of
  message numbers 0 to 63 with and without the facility-specific bit,
  until one says `%PLI`; then the identification only (flags 2) of each
  of its 8,192 message numbers, with the `$FAO` count and user value.
  `SET MESSAGE SYS$MESSAGE:PLIMSG` first, so `$GETMSG` knows its
  messages.
- **Stage 2** (`pli127.com`, `pli127p.mar`): `$GETMSG`'s line shows the
  severity of the value it was given, not the message's (VMS's rule;
  govax's follows dcl50's probe), so the severities come from LINK: the
  procedure writes a `.LONG PLI$_ident` for each message into
  `PLI127N.MAR` and links it with the default libraries, and again with
  `SYS$LIBRARY:PLIRTL/SHAREABLE` in case only PLIRTL's symbol table
  defines them (A.15, question 1).
- **No text** is asked for. The rehearsal on govax, with FOR in PLI's
  place, gave the 72 FOR messages and their severities; with PLI, the
  scan of 4,095 facilities ran to `N PLI` (no PLIMSG.EXE) in 9.4 million
  instructions.
- If neither link defines a value, its severity comes from UG Appendix
  B where its page survives, else is govax's choice, each marked in
  `plimessages.go`.

## A.14 New messages and pieces

- sema, from the UG: CNDNAMEVAL (E), NOTINTVAL (W), RETURNON (E); govax's
  own for a file condition's argument that isn't a file (the UG's is on
  a lost page), and the NOTIMPL of ON, REVERT, SIGNAL, the built-ins, and
  non-local GOTO removed.
- GOVAX$PLIRTL: `plirtl_condition.mar` (PLIG$HANDLER, PLIG$MAIN_HANDLER,
  PLIG$NESTED_HANDLER, PLIG$SIGNAL, PLIG$REVERT/ON helpers if the inline
  code grows, PLIG$RESIGNAL, PLIG$MAIN_RETURN, the exit handler's FINISH,
  the condition map), `plirtl_goto.mar` (PLIG$GOTO), `PLIG$SIGNAL_FILE`
  for Phases 128 and 129; GSMATCH's minor id raised with each entry.
- `vmsdef/plimessages.go` (subtask 2): the `PLI$_` values and govax's
  texts; `PLI$_` symbols for LINK.

## A.15 Questions for the review

1. **The probe links against PLIRTL.EXE** (stage 2's second link) only
   so that LINK reads `PLI$_` values from its symbol table, if the
   default libraries lack them; nothing of PLIRTL is run or looked at.
   Phase 119's answer 3 put PLIRTL off the table. Acceptable, or should
   stage 2 use the default libraries only (severities then from UG
   Appendix B, partly lost, and govax's choices)?
2. **SYSTEM and SNAP** stay LEFTOUT; the goal's "or SYSTEM" goes?
3. **Conditions inside an on-unit** searched in the earlier condition's
   frames (`PLIG$NESTED_HANDLER`), so Figure 17-7 works, and the loops
   the UG describes (the same on-unit again; STOP in a FINISH on-unit)
   happen as on VMS?
4. **The ON-unit table**: a cell per ON statement in the frame, its
   address at `-4(FP)`; handlers only in blocks with ON statements and in
   the main procedure?
5. **Non-local GOTO by PLIG$GOTO** signaling a private condition its own
   handler turns into `$UNWIND` to the label, for every non-local GOTO?
6. **Faults**: an OVERFLOW or ZERODIVIDE on-unit's normal end after a
   floating fault continues once, and the same fault at the same PC next
   is ERROR; UNDERFLOW's default clears FU in the saved PSL so the
   instruction gives 0, later underflows in that activation 0 silently?
7. **The unhandled condition's message**: `%PLI-F-ERROR` and the PL/I
   condition's line by `$PUTMSG`, then VMS's own message and traceback?
8. **ONCODE and its siblings lexical**: an on-unit's AP through the
   static links, constants elsewhere?
9. **FINISH**: STOP, the main RETURN (PLIG$MAIN_RETURN), and an exit
   handler for any other exit, once; after a fatal ERROR the FINISH
   on-unit runs (the 1983 manual and 17.4.1, not Table 4-1's footnote)?
10. **SIGNAL** of a PL/I condition signals its `PLI$_` value (Table 17-1's
    footnote 1), of a file condition with the file?
11. **MTHRTL's conditions**: FLOOVEMAT to OVERFLOW, FLOUNDMAT to
    UNDERFLOW, the rest ERROR by default?
12. **The interim ERRORs** become PLI$_ERROR with a cause (A.12), LIB$STOP
    becoming LIB$SIGNAL so on-units can handle them?
13. **The subtasks** as revised (the list above)?

## A.16 What the probe found (2026-12-01)

- PLI is facility 30; its 129 messages, with values, are
  `vmsdef/plimessages.go` and `LibrarySymbols` (subtask 2's log).
- **SIGNAL** of each PL/I condition (A.3) signals: ENDFILE `PLI$_ENDFILE`
  (001E8014, F), ENDPAGE `PLI$_ENDPAGE` (001E8008, W), UNDEFINEDFILE
  `PLI$_UNDFILE` (001E801C, F), KEY `PLI$_KEY` (001E8024, F), ERROR
  `PLI$_ERROR` (001E802C, F), ZERODIVIDE `PLI$_ZERODIV` (001E803C, F),
  FIXEDOVERFLOW `PLI$_FIXOVF` (001E8044, F), FINISH `PLI$_FINISH`
  (001E8049, S). PLIMSG has no OVERFLOW or UNDERFLOW message, so SIGNAL
  OVERFLOW and SIGNAL UNDERFLOW signal the values Table 17-1 gives for
  them, SS$_FLTOVF and SS$_FLTUND (unconfirmed). `PLI$_ANYCOND`
  (001E8034, F) and `PLI$_VAXCOND` (001E8000, W) exist; SIGNAL
  ANYCONDITION isn't in the manual (15.3 takes "one of the condition
  names described in Section 15.1.4", which ANYCONDITION is: govax
  signals `PLI$_ANYCOND`, unconfirmed), and VAXCOND is the message an
  unhandled SIGNAL VAXCONDITION would show (UG B: "User-defined
  condition") where its value has no message of its own.
- **The interim ERRORs** (A.12) have PLIMSG causes: an unmatched SELECT
  `PLI$_NOSELECT` (F), a label array element that labels nothing
  `PLI$_LABELRANGE` (F), a function's END reached `PLI$_INCRETURN` (F,
  read from its name), a conversion `PLI$_CNVERR` (I, a secondary
  message), storage `PLI$_NOVIRMEM` (I). A CONTROLLED variable with no
  generation has none fitting; it keeps a govax cause.
- The file messages (IOERROR, FILENAME, the ENVIRONMENT options' INV and
  CON messages) are Phases 128 and 129's to signal.

## The review (2026-12-01)

The author's standing instruction, given 2026-11-30, is to accept the
survey's recommendations for each next phase: questions 2 to 13 are
accepted as proposed. Question 1 touched the author's own answer to
PHASE-119's question 3 (PLIRTL), so it waited for the author.

1. **Answer** (2026-12-01): "I'm happy to do what you need to get the
   best info regarding messages and PLIRTL at this point (short of
   reverse-engineering entrypoints and their parameters)." Stage 2's
   link against PLIRTL.EXE stays: PLIRTL and PLIMSG may be used for
   condition values and messages; their entry points and parameters are
   still not to be worked out.

## Where things stand

The phase is done. Left for later, each where it belongs:

- **The I/O conditions' sources** (Phases 128 and 129): ENDFILE,
  ENDPAGE, KEY, and UNDEFINEDFILE are signaled only by SIGNAL so far.
  GOVAX$PLIRTL's own signals of them (`PLIG$SIGNAL_FILE`) are to use the
  file convention of A.16 and `ir/lowercondition.go`: the value, 4, the
  file's name by descriptor, the file's cell, flags (0), and the key's
  descriptor; the file's cell is an external longword in a section named
  for the file, which this phase makes for SYSIN, SYSPRINT, and any file
  a condition names, for the FCB's address. ONFILE and ONKEY read them
  already. ENDPAGE's default has no page to put out until Phase 128.
  ONFILE for an I/O error's VAXCONDITION or ERROR (16.5.1) depends on how
  those signals carry the file. *(Resolved in Phase 128 for ENDFILE,
  ENDPAGE, and UNDEFINEDFILE, signaled by `PLIG$$SIGNAL_FILE` with the
  file's block as its cell, and ENDPAGE's default page; KEY is Phase
  129's.)*
- **The FILE attribute** is NOTIMPL (Phase 128), so a file condition names
  SYSIN or SYSPRINT only. *(Resolved in Phase 128: any file constant; a
  FILE VARIABLE in a condition is NOTIMPL, on Phase 128's follow-up
  list.)*
- **govax's choices, unconfirmed**: the report in PL/I's terms for an
  unhandled condition (`%PLI-F-ERROR` with the condition's severity, then
  the PL/I condition's line); UNDERFLOW's default message shown as a
  warning, and a second underflow in the same activation zero with no
  message (FU stays clear); an ERROR ON-unit that ends normally for one of
  GOVAX$PLIRTL's errors exiting the image with PLI$_ERROR; FINISH run
  once, so STOP in a FINISH ON-unit ends the program rather than looping
  as the User's Guide's 17.4.3 describes; a floating fault continued past
  its instruction (the manual's "unpredictable"); SIGNAL OVERFLOW and
  UNDERFLOW signaling SS$_FLTOVF and SS$_FLTUND; MTHRTL's FLOOVEMAT and
  FLOUNDMAT as OVERFLOW and UNDERFLOW; the FINISH ON-unit run after a
  fatal ERROR (the 1983 manual and 17.4.1, against Table 4-1's footnote);
  the ON-unit table's layout; PLIG$GOTO's condition, PLI$_INTERNAL, seen
  only for a LABEL value of an activation that has ended; ONFILE at most
  31 characters and ONKEY 255; the GOVAX causes NOGENERATION and
  FREENULL; a mechanism array of depth 0 for an ON-unit the main
  procedure's default or NESTED_HANDLER calls.
- **Shared messages**: VMS 7.1 shows 103 shared (SHR$) messages under any
  facility's name that govax lacks, and three system identifications
  shorter than govax's (DEVIATIONS.md, "Shared messages under another
  facility's name"). *(Resolved in Phase 135, subtask 13, for the
  messages: VMS 7.1's 116 shared messages, from a probe, are govax's;
  the three identifications stay in DEVIATIONS.md.)*
- **PLIG$ERROR's code 2** (a non-local GOTO, before PLIG$GOTO) is unused.
- **A program without OPTIONS(MAIN)** has no default handling, as the
  manual says: its unhandled conditions go to VMS as they are, and its
  FINISH at STOP runs ON-units and is otherwise silent.
