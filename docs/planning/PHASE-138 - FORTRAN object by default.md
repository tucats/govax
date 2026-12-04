# Phase 138 — FORTRAN: the object by default

**Status:** planned and done 2026-12-02, at the author's request: the
FORTRAN command given what Phase 132's subtask 3 gave PLI.

## Goal

`FORTRAN` writes the object module by default, as VAX FORTRAN does, by
handing the compiler's MACRO-32 to govax's MACRO in memory; the `.MAR`
file is written only with `/MACRO`, or with `/DEBUG` (SYMBOLS), whose
debugger reads it.

## What existed

- `FORTRAN` wrote `NAME.MAR` by default (`/NOMACRO` to write none), and
  `/OBJECT` (off by default) called the MACRO command on the file just
  written; `/OBJECT/NOMACRO` was refused with `CLI_FOROBJECT`.
- PLI's object, Phase 132's `pliobject.go`: the compiler's lines
  assembled by `asm.Assembler` in memory, any message a COMPILERBUG,
  written by `writeObjectModule`, the MACRO command's writer.
- A FORTRAN program's traceback lines come from the `; TBT$ FORTRAN`
  marker, which govax's MACRO reads (Phase 110), so a traceback needs no
  MACRO file. The debugger does: `machine.numberFortranLines` and the
  debugger's names read the file the object's debugger records name.

## Decisions

1. **The same rules as PLI's.** `/[NO]OBJECT[=file]`, `/OBJECT` the
   default; `/[NO]MACRO[=file]`, `/NOMACRO` the default; `/DEBUG` with
   SYMBOLS writes the MACRO file whatever `/MACRO` says (the author's
   request); `/NOOBJECT` without `/MACRO` only compiles. The object's
   language header is `GOVAX FORTRAN V1.0-n`, its source header the
   command.
2. **Shared code.** PLI's assembly and writing move to
   `dclcmd/compiledobject.go` (`assembleCompiled`,
   `writeCompiledObject`); `pliobject.go` and the new `fortranobject.go`
   keep only each compiler's name and message.
3. **COMPILERBUG.** A message from the assembly is
   `%FORT-F-COMPILERBUG` (new in `fortran/diag`), the command failing
   with `FORERRORS` and nothing written.
4. **Order.** After a clean compilation: the object's name settled, the
   MACRO assembled, then module files, the MACRO file, the object (whose
   debugger records name the MACRO file).
5. **`CLI_FOROBJECT` retired.** Its message number's slot is kept (`_`
   in the list), so the later CLI messages keep theirs. `FORERRORS` now
   says "no object or MACRO file written".
6. **`govax fortran`.** Kept compatible: `--object` (now the default, a
   no-op), `--object-file FILE`, a new `--no-object`, and `--macro FILE`
   (still `-o`) writing the MACRO file too. Moving `-o` to the object, as
   `govax pli` has it, would silently change what an existing command
   line writes.
7. **The VMS rounds' scripts** need `.MAR` files for VMS's MACRO: their
   FORTRAN commands say `/MACRO/NOOBJECT` (`testdata/f90r/gen.go`,
   `testdata/ftn86/gen.go`, regenerated; `dbg85`, `dbg89`, `vms88`
   exchange scripts by hand). `fcalcd.com` and BUILDFCALC.COM lose their
   MACRO steps.

## Subtasks

1. **The command, its tests, and the docs** (done 2026-12-02).

## Progress log

- **2026-12-02:** Subtask 1. `dclcmd`: `compiledobject.go` (shared),
  `fortranobject.go`, `fortran.go`'s options (`MacroGiven`, `Object`
  string, `NoObject`) and order; the console's binding; `console.dcl`'s
  commentary; `govax fortran`'s flags. Tests: `TestFortranObjectAndMacro`,
  `TestFortranObjectNamed`, `TestFortranObjectHeaders`,
  `TestFortranCompilerBug` (dclcmd); `TestFortranObjectQualifier`
  rewritten (console); `TestFortranThenMacro` (cmd/govax) as PLI's. Some
  fifty console test files lost their `MACRO` step after `FORTRAN`, and
  those that read a `.MAR` file ask for it with `/MACRO`; the debugger's
  `compiledImage` keeps its plain compile and `MACRO/DEBUG` through
  `FORTRAN/MACRO/NOOBJECT`. Docs: FORTRAN-MANUAL.md (sections 1, 3, 4, 5, 7, and
  the examples), MANUAL.md, FORTRAN-INTERNALS.md (section 40),
  PLI-INTERNALS.md, HELP FORTRAN, FCALC, HINTS, SPECIFY.

## Where things stand

- The FORTRAN round's README files describe the commands as they were
  when VMS ran them; the generators now write `/MACRO/NOOBJECT`, which
  makes the same `.MAR` files.
