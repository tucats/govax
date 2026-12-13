# The Phase 175 probe: conditions inside the run-time libraries

These fixtures are subtask 1 of `docs/planning/PHASE-175 - RTL
images.md`. They ask VMS 7.1 (the author's simh VAX) how it reports a
condition raised inside a routine of one of its run-time libraries, so
that govax's images of those libraries can report one the same way:

- what the traceback shows for the library's frame;
- what a condition handler finds in the signal array (the PC) and the
  mechanism array (the frame and depth);
- what the debugger shows at the condition and at a breakpoint on a
  library routine (SHOW CALLS, SHOW IMAGE, SET IMAGE);
- where the libraries are mapped in P0, and in what order;
- what LIB$FIND_IMAGE_SYMBOL returns for a library routine, against the
  address the image activator fixed up;
- how the libraries are installed (INSTALL LIST) and named (SHOW
  LOGICAL).

The libraries' structure (headers, sections, global symbol tables, the
transfer vectors' slot forms) was read from the images on the VMS 7.1
system disk instead (the phase doc's A.6), so this probe doesn't take a
census of them.

| File | What it holds |
| ---- | ------------- |
| `tb175.mar` | TB175, the probe program: a foreign command whose one-letter argument picks the part (its opening comment lists them and its output's form). It assembles and runs on govax too |
| `rtl175.com` | The VMS side's setup: the terminal, the privileges, the symbols `MK` and `ST`, the directory `[RTL175]` on the exchange volume and the logical name `RTL175_DIR`, TB175 assembled and linked twice (`TB175.EXE` with traceback and `/MAP/FULL`, `TB175D.EXE` with `/DEBUG`), and the foreign commands `TB` and `TBD` |
| `genscript.py` | Writes `rtl175.script`; run it after changing it |
| `rtl175.script` | The cases, typed by Phase 143's driver, `testdata/tt143/ttprobe.py` |
| `exchange.cmd` | The govax console script that builds the exchange volume |
| `copyout.cmd` | The govax console script that brings the files back |
| `vax/rtl175.raw` | VMS's bytes, the log of the run (once it has been run) |
| `vax/tb175.exe`, `vax/tb175d.exe`, `vax/tb175.map`, `vax/tb175.anl` | VMS's LINK's images of TB175, its full map, and ANALYZE/IMAGE's report of TB175.EXE, from the exchange volume |

## What the cases ask

| Cases | Question |
| ----- | -------- |
| S00 | VMS's version; each library's logical name, if it has one (`SHOW LOGICAL/FULL`); the library files in SYS$SHARE |
| I01 | Each library as `INSTALL LIST/FULL` shows it |
| T01 | TB M: each library routine's address (`.ADDRESS` cells), FREP0VA, LIB$FIND_IMAGE_SYMBOL's values for LIB$PUT_OUTPUT, LIB$GET_VM, MTH$SQRT, and LBR$INI_CONTROL |
| T02 | TB A: an access violation inside LIB$MOVC3 (LIBRTL) |
| T03 | TB B: MTH$SQRT of -1.0, a condition MTHRTL signals itself |
| T04 | TB C: the same from MTH$SQRT_R3, a JSB routine |
| T05 | TB D: STR$COPY_DX's STR$_ILLSTRCLA (LIBRTL signals it) |
| T06 | TB E: an access violation in the program's routine, called by LIB$CALLG: a library frame between two of the program's |
| T07 | TB G: LBR$INI_CONTROL told to store the index in page 0 (LBRSHR) |
| T08 | TB H: DECC$STRLEN of an address in page 0 (DECC$SHR) |
| D01 | The debugger: SHOW IMAGE at the start, then at the exception inside LIB$MOVC3 SHOW CALLS, EXAMINE %PC, SHOW IMAGE, SET IMAGE LIBRTL and SHOW CALLS again, SHOW SYMBOL/ADDRESS LIB$MOVC3 |
| D02 | The debugger: SET BREAK MTH$SQRT before and after SET IMAGE MTHRTL; at the break SHOW CALLS and EXAMINE %PC; then at the signal SHOW CALLS |
| D03 | The debugger: a breakpoint in the routine LIB$CALLG called, SHOW CALLS; then at its access violation |
| X01 | ANALYZE/IMAGE of TB175.EXE: how VMS's LINK records each library (its global section, ident, and pages) |

Every TB part writes its handler's lines before the traceback, so the
signal array's PC and the mechanism array's depth can be set against the
library's address range, which SHOW IMAGE (D01) gives.

## What the run changes on the VAX

- On the exchange volume: `[RTL175]`, with TB175's objects, images, map,
  and ANALYZE report.
- The process logical name `RTL175_DIR` and the symbols `MK`, `ST`, `TB`,
  and `TBD`, until you log out (case Z99 deassigns the logical name).
- The console's CMKRNL and SYSPRV privileges, enabled for INSTALL LIST.

Nothing on the system disk changes.

## Running it

On the Mac, from the repository root:

1. Build the exchange volume, and make the log's directory:

        rm -f testdata/disks/rtl175-exchange.dsk
        go run ./cmd/govax --profile tbprobe --system-file none console < testdata/rtl175/exchange.cmd
        mkdir -p testdata/rtl175/vax

   It writes `testdata/disks/rtl175-exchange.dsk` (local only,
   gitignored). The driver appends to its log, so move an earlier
   `vax/rtl175.raw` aside before running again.

2. Start simh as you always do, but behind the driver, with this probe's
   script and log, in the same Terminal window:

        python3 testdata/tt143/ttprobe.py --script testdata/rtl175/rtl175.script --log testdata/rtl175/vax/rtl175.raw -- vax <your simh .ini>

   Until you press `Ctrl+\`, the driver passes everything through. At
   `sim>`, before booting, attach the exchange volume to a free RQ unit:

        sim> attach rq1 testdata/disks/rtl175-exchange.dsk

   The steps below say `DUA1:`; use the unit you attached.

3. Boot, log in as SYSTEM at the console, and set up:

        $ MOUNT DUA1: RTL175
        $ @DUA1:[000000]RTL175

   RTL175.COM assembles and links TB175 twice and ends with a DIRECTORY
   of `[RTL175]`, leaving you at `$ ` in RTL175_DIR. Check that TB175.EXE,
   TB175D.EXE, and TB175.MAP are there. LINK may warn of an undefined
   symbol if a library isn't in IMAGELIB; the run goes on, and the log
   shows which.

4. Press `Ctrl+\`. The script runs on its own, a few minutes, typing and
   waiting. Don't type meanwhile: your keys are dropped (`Ctrl+\` stops
   the script). It ends with `#### END`.

   If a case waits for something that doesn't come, the driver writes
   `#### STOPPED in id`, and your keys go through again. Put things right
   by hand: EXIT at `DBG> ` if a debugger case stopped, or a Ctrl/Y. Get
   back to `$ ` in RTL175_DIR, and press `Ctrl+\` to go on with the next
   case. To begin at a case, give `--start id` before the `--`.

5. Leave as you always do (`DISMOUNT DUA1:`, LOGOUT, then shut down or
   stop simh). The driver ends when simh does.

6. Bring the files back, with simh stopped:

        go run ./cmd/govax --profile tbprobe --system-file none console < testdata/rtl175/copyout.cmd

## The oracle

`internal/console`'s `TestRTL175Oracle` (`rtl175oracle_test.go`)
replays `vax/rtl175.raw`'s T01–T08 and D01–D03 on govax twice: with
TB175 as govax's MACRO and LINK build it, and with `vax/tb175.exe` and
`vax/tb175d.exe`, VMS's images of it, running against govax's
libraries. Addresses are compared by what they are (the main image's
exactly; a library's vector or data by its offset; a library's code by
the library), and what VMS shows that govax can't is listed with its
reasons. It also holds govax's INSTALL LIST/FULL of each library to
I01, and govax's TB175.EXE's image sections to X01's `vax/tb175.anl`.
S00 isn't replayed: the libraries' sizes are govax's own.

## The dry run on govax (2026-12-13)

TB175 assembled, linked, and ran on govax before the VMS run, every
part, and RTL175.COM and the debugger sessions D01 and D03 ran through
govax's console. What govax showed is the "before" picture the phase
changes:

- A condition a Go shim raises has the caller's PC and frame. Part A's
  access violation is at `PC=00000958`, inside TB175, with the handler
  at depth 0, as if the program's own instruction had faulted.
- The routines in kernel.asm (LIB$CALLG, DECC$STRLEN) have frames of
  their own, in system space (`80027DCB`), shown with blank columns.
- The libraries aren't images: SHOW IMAGE lists only TB175D, and SET
  IMAGE LIBRTL is `NOSUCHIMAGE`.
- SYS$GETUAI is undefined to govax's LINK; VMS's IMAGELIB puts it in
  SECURESHR.

## The speed programs (`speed/`)

Not part of the probe: Phase 175's speed baseline (its A.7, item 8),
rerun at close-out to compare. CALLS.MAR calls LIB$MOVC3 200,000 times
to move four bytes (a routine in Go, through its shim); LOOP.MAR does
the same moves with MOVC3 in line. From a scratch `HOME`, with host
paths:

    govax macro $PWD/CALLS.MAR && govax link $PWD/CALLS.OBJ
    govax --stats run $PWD/CALLS.EXE

On 2026-12-13, before the images: CALLS 115 ms (1,600,020
instructions, 13.9 million a second), LOOP 35 ms (400,020).

At close-out, the same day, with the images: CALLS 133 ms (1,800,020
instructions, 13.5 million a second; each call one instruction more,
the vector entry's JMP), LOOP 35 ms (400,020). A build from just before
the phase, rerun then, took 121 ms for CALLS. With LIB$MOVC3 moved to
VAX code in a rebuilt LIBRTL (the close-out's dry run), CALLS took 115
ms and 1,600,020 instructions: the JMP, MOVC3, and RET.
