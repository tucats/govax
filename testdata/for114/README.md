# The Phase 114 probe: CONVERT= and CVT$CONVERT_FLOAT

These fixtures are `docs/planning/PHASE-114 - FORTRAN CONVERT.md`'s subtask 1. The simh VAX
has no FORTRAN compiler, so VMS's own FORRTL.EXE is called from MACRO, as in `testdata/for81`
and `testdata/for88`, and what it does becomes FTNRTL's requirement (only what it does is
used, never its code). FORRTL does every floating conversion by calling LIBRTL's
`CVT$CONVERT_FLOAT`, a documented routine (the VSI LIB$ manual's CVT$ chapter), so the probe
also calls that routine directly, row by row.

`gen.go` writes everything here but this README, `decode.go`, `for114f.mar`, `for114x.mar`, and the output files:

    go run testdata/for114/gen.go

| File | What it holds |
| ---- | ------------- |
| `for114.mar` | Part C: 1,321 calls of `CVT$CONVERT_FLOAT`, each a row of a table (the input's type, the output's, the options, the argument count, 16 bytes of input, a title); part F: 80 FORRTL cases |
| `for114m.mar` | The `CVT$_` condition values the manual names, and `FOR$_FLOCONFAI`, with `$GETMSG`'s texts (LINK may warn of names VMS lacks) |
| `def_cvt.mar` | `$CVTDEF GLOBAL`: its values from the object (MACRO may refuse it if VMS 7.1 has no such macro) |
| `for114.com`, `for114b.com` | Build and run them |
| `exchange.cmd`, `copyout.cmd` | The govax console scripts for the exchange volume |
| `decode.go` | Turns `vax/def_cvt.obj` into `defined.txt`, names and values only, and FOR114M's lines in `vax/for114.log` into `messages.txt`, the `CVT$_` values |
| `defined.txt`, `messages.txt` | What `decode.go` wrote; `internal/vmsdef/gen` merged them, and mkdefs makes `$CVTDEF` from `defined.txt` |
| `for114f.mar` | By hand (subtask 5): the item routines (`FOR$IO_x_R`, `FOR$IO_X_DA`) and `FOR$ERRSNS` passed on to FTNRTL, beside testdata/for88's `for88f.mar`, which passes the statements |
| `for114x.mar` | By hand (subtask 4): five failing statements under a handler that prints every longword of FLOCONFAI's signal array and `$PUTMSG`'s text, and a failing READ's items after it |
| `for114d.mar` | Round 2 (subtask 6), written by `gen.go`: 15 cases of direct and keyed I/O the probe left out (DEFINE FILE and `FOR$CONVERTnnn`, relative files, REWRITE, failing statements), sections D1 to D4; run on VMS's FORRTL over govax, not the VAX |
| `vax/` | VMS 7.1's run (2026-11-29): `for114-vax.txt`, `for114.log`, `def_cvt.obj`; and `for114x-forrtl.txt`, FOR114X run on VMS's FORRTL over govax (no VAX run); `for114d-forrtl.txt`, FOR114D the same way |

## What the output says

Part C's lines are `#Cn title in=bytes s=status out=bytes`: the input's bytes as they lay in
memory, the routine's R0, and the output's bytes (the output is filled with 55s first, so
bytes the routine didn't write show as 55). A title is `IN>OUT`, `BE` when the options are
`^X20` (what FORRTL passes for BIG_ENDIAN, CRAY, and IBM), or `opt=n`. After the rows, each
status seen once with its `$GETMSG` text (`msg`).

Part F's lines are for88's: `=ROUTINE r=R0` after a statement, `=c` for a condition a handler
saw (its value, argument count, and two arguments), `=u` when it unwound the statement,
`q48` INQUIRE's CONVERT=, `stat` and `rec` a file's attributes and records in hex (read by RMS,
so as they lie on the disk), a READ's items in hex after it (filled with 55s first), and
`errsns` FOR$ERRSNS's five values.

| Section | Cases |
| ------- | ----- |
| F1 | Every kind of item (INTEGER\*1, \*2, \*4, LOGICAL\*2, \*4, the four REALs, three COMPLEXes, text, and arrays through `FOR$IO_X_DA`) written under each CONVERT=, the record, and read back the same way |
| F2 | Each VAX format's values (decimals, limits, reserved operands, dirty zeros, ties of each rounding) written under each CONVERT= that converts the format |
| F3 | The foreign formats' values (IEEE's limits, denormals, infinities, NaNs; IBM's and CRAY's limits and unnormalized forms) written as bytes, and read under each CONVERT= |
| F4 | A failing item among good ones, in a READ and a WRITE, a complex part, an array element |
| F5 | `FOR$CONVERTnnn`: each value, cases and blanks, a bad one, against OPEN's CONVERT=, defined after the OPEN, not three digits, a unit opened by its WRITE, a formatted unit |
| F6 | Direct access |
| F7 | An indexed file whose integer key is converted: the records' order, and a keyed READ's value |
| F8 | A formatted unit with CONVERT= |

## FORRTL's interface, found over govax (2026-11-29)

A MACRO program called FORRTL with a logging stand-in for `CVT$CONVERT_FLOAT` in govax's
LIBRTL (the phase doc's A.2; the stand-in wasn't kept). FORRTL calls
`CVT$CONVERT_FLOAT(in, in_type, out, out_type, options)` with five arguments, `in` and `out`
the same address: a copy of the item when writing, the program's own variable when reading.
The type codes:

| Code | Format | Code | Format |
| ---- | ------ | ---- | ------ |
| 0 | VAX F | 5 | IEEE T |
| 1 | VAX D | 6 | IBM long |
| 2 | VAX G | 7 | IBM short |
| 3 | VAX H | 8 | CRAY |
| 4 | IEEE S | 9 | IEEE X |

The options are 0, or `^X20` (`CVT$M_BIG_ENDIAN`) for BIG_ENDIAN, CRAY, and IBM. The integers'
byte order FORRTL changes itself. What VMS's run settled is the phase doc's A.8; among it, a keyed
READ's key value is *not* converted (the rehearsal had been misread), and every record of F2 and
F3 failed whole, since FORRTL's FLOCONFAI is fatal to the statement and each record held a value
that fails: part C's rows are the per-value answers.

## The VAX run

Allow several minutes: MACRO has 20,000 lines to read. If a case hangs, Ctrl/Y and say which
line `FOR114-VAX.TXT` reached.

1. Build the exchange volume, from the repository root (already done for the first run):

       govax console < testdata/for114/exchange.cmd

   This makes `testdata/disks/for114-exchange.dsk` (RD54 size, label FOR114).

2. On the VAX, mount it as DUA5, and run the procedure from its top directory:

       $ MOUNT DUA5: FOR114
       $ SET DEFAULT DUA5:[000000]
       $ @FOR114/OUTPUT=FOR114.LOG
       $ DISMOUNT DUA5:

3. Back on the host:

       govax console < testdata/for114/copyout.cmd
       go run testdata/for114/decode.go

   which bring back `vax/for114-vax.txt`, `vax/for114.log`, and `vax/def_cvt.obj`, and write
   `defined.txt`.

## Over govax

`internal/console`'s `TestFor114Oracle` runs FOR114 on VMS's FORRTL from a local volume over
govax's `CVT$CONVERT_FLOAT` (subtask 4) and holds both parts to `vax/for114-vax.txt`, every
case the same; `TestFor114XOracle` holds FOR114X to `vax/for114x-forrtl.txt` (`FOR114X_WRITE`
rewrites it). Both skip without FORRTL.EXE on a local volume.

`TestFor114OnFTNRTL` runs FOR114 on FTNRTL instead (subtask 5), linked with `for114f.mar` and
for88's `for88f.mar`, and holds every case of both parts to VMS's run; `TestFor114XOnFTNRTL` holds
FOR114X on FTNRTL to its FORRTL run, addresses masked. Neither needs FORRTL.EXE.

Before subtask 3, every `CVT$CONVERT_FLOAT` call was GOVAX-E-NOTIMPL, so part C showed only the
inputs, and part F's floating items failed with FOR$_FLOCONFAI; the run was rehearsed so (it
assembles, links against VMS's FORRTL from a local volume, and runs to its end).
