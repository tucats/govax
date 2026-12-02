# Phase 136 — the PL/I close-out and the VMS round

**Status:** planned (2026-11-29, as Phase 134; Phase 135 from 2026-12-01;
Phase 136 from 2026-12-02, when the errata became Phase 135). Needs Phase
135 (and so 134 and 133). Part of the PL/I
program laid out in `PHASE-119 - PLI support.md` (Decisions 3, 20, 23).

## Goal

The PL/I program finished and checked on a real VAX:

- **the VMS round** (`testdata/pli136`): a volume of GOVAX$PLIRTL's sources,
  every corpus program's `.MAR` files (both optimizer settings), and
  PCALC's, made by a generator; a procedure that has VMS 7.1's MACRO and
  LINK build GOVAX$PLIRTL, link every program against it, and run each,
  logging the output; run on the simh VAX; `TestPLI136Oracle` holds
  govax's run of the same procedure to VMS's log, with every difference
  listed and explained. As FORTRAN's rounds did (`testdata/ftn86`,
  `testdata/f90r`), it checks govax's MACRO, LINK, CPU, and RMS as much as
  the compiler;
- **the documents finished**: PLI.md as a complete manual (every chapter,
  "Differences from VAX-11 PL/I", the GOVAX$PLIRTL entry table, the ENVIRONMENT
  table, PCALC), PLI-INTERNALS.md complete (a map of the source at the
  end), HELP PLI, MANUAL.md's pointer section, VAX-VMS-INTERNALS.md where
  PL/I touches its mechanisms;
- **the test suite's shape**: `tools/testtimes` over every PL/I test, none
  over 30 seconds on the development machine;
- **the follow-up list**: "Where things stand", what the program left.

## Non-goals

- New language features.

## What exists

- The whole program; FORTRAN's VMS rounds as the model.

## What must be created

- `testdata/pli136` (generator, procedures, exchange and copy-out
  scripts, `vax/` logs) and its oracle test.

## What must be carried forward

- The follow-up list, less what Phase 135 (the errata) settles.

## Subtasks (provisional)

1. **The VMS round's generator and procedure**, rehearsed on govax
   (`TestPLI136Procedure`).
2. **The round on the simh VAX**; the oracle; fixes for what it finds.
3. **PLI.md finished.**
4. **PLI-INTERNALS.md finished.**
5. **The test suite's timing check; PLAN.md's summary; the close-out.**

## Progress log

- **2026-11-29:** Planned with Phase 119.
- **2026-12-02:** Renumbered 136 (`testdata/pli136`, `TestPLI136Oracle`), the
  errata, PHASE-135, coming first. Its follow-up list is the errata's
  Part A where that phase settles an item; what the errata leaves stays
  for this phase's list.
