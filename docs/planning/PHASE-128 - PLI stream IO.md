# Phase 128 — PL/I stream I/O

**Status:** planned (2026-11-29). Needs Phases 124 and 127. Part of the
PL/I program laid out in `PHASE-119 - PLI support.md` (Decision 12).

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
  options are recorded, and applied there.
- PUT DATA and GET DATA: full PL/I, not VAX-11 PL/I.

## What exists

- Phase 120's minimal SYSPRINT LIST output; Phase 124's conversion
  routines; RMS's sequential files and the terminal; FTNRTL's units,
  records, and formats as a model.

## What must be created

- GOVAX$PLIRTL's file control block and file modules (`plig_file.mar`:
  open, close, implicit open, the TITLE and default name rules),
  `plig_putlist.mar`, `plig_getlist.mar`, `plig_edit.mar` (format items),
  `plig_print.mar` (pages, lines, ENDPAGE);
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
- How E format rounds and lays out its exponent (the manual's examples
  are the rule; the IBM manual where they don't settle it).

## Subtasks (provisional)

1. **Survey**: chapters 16 and 17, Tables 16-1 to 16-3 and 17-1.
2. **Files**: the FCB, OPEN, CLOSE, implicit opening, SYSIN, SYSPRINT,
   UNDEFINEDFILE.
3. **PUT LIST** of every type, SKIP, LINE, PAGE.
4. **GET LIST** of every type, ENDFILE.
5. **Format items for output**: A, B, F, E, P, X, COLUMN, SKIP.
6. **Format items for input.**
7. **FORMAT statements and R; format lists with repetition.**
8. **Print files**: pages, lines, TAB, ENDPAGE, LINENO, PAGENO.
9. **PUT STRING and GET STRING.**
10. **Conversion errors** and stream positioning.
11. **End to end**: reports with headings and page breaks, programs
    reading terminal input (`name.in`).
12. **Close-out**: PLI-INTERNALS.md's section on stream I/O; PLI.md's
    chapter.

## Progress log

- **2026-11-29:** Planned with Phase 119.
