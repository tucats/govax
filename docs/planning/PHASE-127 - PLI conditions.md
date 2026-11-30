# Phase 127 — PL/I conditions: ON-units, SIGNAL, and non-local GOTO

**Status:** planned (2026-11-29). Needs Phase 125. Part of the PL/I
program laid out in `PHASE-119 - PLI support.md` (Decisions 11, 16).

## Goal

PL/I's condition handling as VAX-11 PL/I builds it on VMS's (the 1983
manual's chapter 15, the User's Guide's chapter 17):

- **ON** for every condition of Table 15-1 (ANYCONDITION, ENDFILE,
  ENDPAGE, ERROR, FINISH, FIXEDOVERFLOW, KEY, OVERFLOW, UNDEFINEDFILE,
  UNDERFLOW, VAXCONDITION(value), ZERODIVIDE), with an ON-unit (a
  statement or BEGIN block) or SYSTEM; **REVERT**; **SIGNAL**;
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
- Whether ERROR's default action for a warning-severity VMS condition is
  to continue (the manual's text suggests it).

## Subtasks (provisional)

1. **Survey**: chapter 15, User's Guide 17, the probe written.
2. **The PLIMSG probe** run on the simh VAX; `PLI$_` values in `vmsdef`,
   our texts, `$PLIDEF` values for Phase 130.
3. **ON, REVERT, SIGNAL** and the ON-unit table; `PLIG$HANDLER` for the
   computational conditions.
4. **ON-units as nested blocks**, ONCODE, ONARGSLIST, VAXCONDITION,
   ANYCONDITION.
5. **Non-local GOTO** and unwinding, from ON-units and nested blocks.
6. **RESIGNAL and each condition's completion rule.**
7. **The main procedure's default handling and FINISH.**
8. **End to end**: programs that recover from overflow and zero division,
   a recursive search abandoned by a GOTO, FINISH cleanup, traceback of
   an unhandled condition.
9. **Close-out**: PLI-INTERNALS.md's section on conditions; PLI.md's
   chapter.

## Progress log

- **2026-11-29:** Planned with Phase 119.
