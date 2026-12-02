# The PL/I program's VMS round

Does a PL/I program govax's compiler made run on a real VMS, if PLIGRTL goes with it?
(`docs/planning/PHASE-137 - PLI close-out.md`.) This is `testdata/f90r`'s pattern, for the
whole PL/I corpus (`testdata/pli`, its `modules` and `variants`, and the optimizer's kernels,
`testdata/opt131/kernels`) and PCALC, the milestone program (`internal/pcalc/src`). There's
no VAX-11 PL/I compiler on the VAX, and none is needed: the compiler's output is MACRO-32,
and PLIGRTL is MACRO-32 too, so VMS's MACRO and LINK build everything here from source.
Nothing of govax's runs on the VAX but its compiler's output.

It is the first time PLIGRTL runs on a real VAX: its stream and record I/O on VMS's RMS, its
conditions under VMS's condition handling, and its calls of VMS's LIBRTL, MTHRTL, and OTS$
routines. The condition messages are VMS's own (SYS$MESSAGE:PLIMSG.EXE, whose texts govax's
are not), so those lines are expected to differ.

## The files

| File | What it is |
| --- | --- |
| `gen.go` | Writes the rest: `go run testdata/pli137/gen.go`, after the corpus, PCALC, or PLIGRTL's modules change |
| `exchange.cmd` | Makes the volume: PLIGRTL's sources in `[PLIGRTL]`; the corpus's sources and include files in `[PLI]`, and each program compiled by govax both ways into a directory of its own, `[NAME]` by `/OPTIMIZE` (the default) and `[NAMEN]` by `/NOOPTIMIZE`, with the files it reads (`NAME.DAT`, a file its source names, `NAME.IN`, `NAME.FDL`); each program of several modules both ways, `[M_NAME]` and `[M_NAMEN]` (its FORTRAN modules compiled by govax's FORTRAN, its MACRO modules as they are); each line of `variants/builds.txt` in `[V_NAMEn]`, n the line's number, from the sources in `[VARIANTS]`; PCALC's sources in `[PCALCSRC]`, built `/G_FLOAT` both ways, `[PCALC]` and `[PCALCN]`, each with fcalc's scripts and the files they run |
| `pli137.com` | On VMS: assembles and links PLIGRTL and defines it; builds PCALC in each directory, runs every one of fcalc's scripts, shows the files the scripts wrote record by record, and runs `ONESHOT.COM` with `CALC$IMAGE` naming PCALC; then assembles, links, and runs each program (making its indexed file from `NAME.FDL` first, reading `NAME.IN` if it has one, and TYPEing the files its `name.type` lists), a program of several modules in each order of its `links.txt` |
| `pli137.opt` | The options that link a program against PLIGRTL. govax's LINK finds PLIGRTL by itself; VMS's has to be told |
| `copyout.cmd` | Copies the log, PLIGRTL's objects, image, map, and the sources VMS built, and PCALC's `.MAR` files, objects, and image (its optimized build) to `vax/roundN`, gen.go's `results` |

## Running it

1. Build the volume, from the repository root (it makes `testdata/disks/pli137-exchange.dsk`,
   label PLI137, RD54 size; INITIALIZE's `/HEADERS=6000` and `/DIRECTORIES=800`, as
   `testdata/f90r`'s, so VMS 7.1's file system never meets an extension header):

       go build -o govax ./cmd/govax
       ./govax --profile tbprobe --system-file none console < testdata/pli137/exchange.cmd

2. On VMS, with the disk attached to simh as DUA1 (no privileges needed):

       $ MOUNT DUA1: PLI137
       $ SET DEFAULT DUA1:[000000]
       $ @PLI137/OUTPUT=PLI137.LOG
       $ DISMOUNT DUA1:

   Nothing waits for input. A program's condition messages also show at the terminal, many of
   them on purpose: the corpus tests its conditions.

3. Copy the results back (to `vax/round2`, gen.go's `results`):

       mkdir -p testdata/pli137/vax/round2/mar testdata/pli137/vax/round2/pcalc
       ./govax --profile tbprobe --system-file none console < testdata/pli137/copyout.cmd

`TestPLI137Procedure` (`internal/console/pli137_test.go`) runs the same procedure on govax,
so a mistake in it shows here first: PLIGRTL builds with no message, PCALC in both builds
prints each of fcalc's scripts' lines as `TestPcalcMilestone` holds them, writes the files
`testdata/fcalc/expected` holds, and runs `ONESHOT.COM` as `oneshot.out` says; and every
program prints its `name.out` (a variant, its expected file after what PLI said), but for
`pli137FileDifferences`.
To run side by side, the test splits the procedure into three parts (`pli137Shards`), each
with PLIGRTL's build and a third of the units (PCALC's two builds in the first two), each on
a volume of its own; the checks read their logs' sections joined as one run's.

## What writing a file changes

A `name.out` is what the program prints at the test terminal; the procedure's runs write a
log file and read their input from files. Three things follow, each listed in
`pli137FileDifferences` with what must still hold, so that it can't hide another difference:

- **SYSPRINT's width.** At a terminal SYSPRINT's line size is the terminal's width, 80
  columns on the test terminal; writing a file it is 132. LIST's items fill longer
  lines, and an item over 80 columns isn't split. The text, without its blanks and line
  ends, is the same.
- **The open line.** A PUT's line is written to a terminal as it goes, and to a file when it
  ends, so the line a condition interrupts is written as SYSPRINT closes at image exit,
  after the condition's messages. The lines are the same, in another order.
- **Prompts.** A prompt (a PUT's open line before a GET, OPTIONS(PROMPT)) is written to a
  terminal and not to a file, and the lines a terminal showed as one are separate records.

## What came back

`vax/round1/` is round 1, the author's run on VMS 7.1 (a simh VAX 8600), 2 December 2026: the
log, PLIGRTL's objects, image, map, and the sources VMS built (`mar/`), and PCALC's `.MAR`
files, objects, and image (`pcalc/`). PLIGRTL assembled and linked with no message, and every
program built; the procedure ran to its end. `TestPLI137Oracle` holds govax's run to its log,
two kinds of line compared by what they mean rather than their characters: a PL/I message by
its identification (`-PLI-F-FIXOVF`), its text being VMS's PLIMSG.EXE's on one side and govax's
on the other; and the frames VMS's traceback shows in shareable images, which govax's leaves
out. What it found:

- **A GOTO out of an ON-unit** ran off the stack on VMS: `%SYSTEM-W-UNWIND` and an empty
  traceback, then a fault (21 programs, and PCALC's scripts that leave an ON-unit by GOTO,
  which went wrong after). PLIGRTL's PLIG$GOTO signals a condition and unwinds from its handler
  by an explicit depth, counted along every frame; but that condition is raised inside the
  ON-unit's handler, and VMS's `$UNWIND` doesn't count the frames the first condition's search
  passed over (the Internals book, 4.4.5), and can't stop in the handler's establisher at all
  (4.4.6), where the label most often is. PLIGRTL now unwinds in two steps (PLIRTL_CONDITION's
  CALL_UNIT), and govax's `$UNWIND` counts as VMS's does, which also makes VMS's own FORRTL stop
  where it stopped on VMS (`testdata/for80`, case #853).
- **A file's name in a message** came out as garbage, or as `'!AD'`: VMS's PLIMSG texts take
  a name as `!AD`, a length and an address, where PLIGRTL passed a descriptor (UNDEFF,
  DATANAME). PLIGRTL now passes the length and address, and govax's texts take `!AD` too.
- **ALLOCATE with an OFFSET to set** stored the new storage's address in it unconverted, which
  govax's memory happened to forgive and VMS's didn't (SIZEDSTRUCT, an access violation).
- **The rest** are `pli137VMSDifferences`'s, each with its reason: govax's own names VMS
  hasn't (FTN$SECNDS, GOVAX-I-NOGENERATION), the traceback's routine names (govax's MACRO
  takes the compiler's), a PC in PLIGRTL, TYPE of a print file into a batch log (DEVIATIONS.md),
  and two last bits of H_floating (OTS$POWHJ_R3 and MTH$HSQRT, within Phase 77's limits).

`pli137AwaitingVMS` lists the sections round 1 made with the PLIGRTL and compiler these
changed, which round 2 is to check.

The scripts use DUA5 on govax, since the author's startup mounts XFER on DUA2. Before a later
round, rename the old volume in `testdata/disks` (`exchange.cmd` makes a new one), and point
`gen.go`'s `results` at the next round's directory.
