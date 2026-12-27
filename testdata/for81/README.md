# The Phase 81 probe: FORRTL's file statements, and RMS's files

These fixtures are `docs/planning/PHASE-81 - FORTRAN files.md`'s subtask 2. The simh VAX has
no FORTRAN compiler, so VMS's own FORRTL.EXE is called from MACRO, and its behavior
becomes FTNRTL's requirement (only what it does is used, never its code). An RMS
program in MACRO does the same for relative and fixed-length files, whose bytes
become RMS's requirement.

`gen.go` writes everything here but this README and the output files:

    go run testdata/for81/gen.go

| File | What it holds |
| ---- | ------------- |
| `for81.mar` | FORRTL: `FOR$OPEN`, `FOR$CLOSE`, `FOR$INQUIRE`, USEROPEN, segments, REWIND, BACKSPACE, ENDFILE, direct access, FIND, DEFINE FILE, relative files, DELETE, REWRITE, UNLOCK |
| `for81r.mar` | RMS: relative files' layout and operations, keyed `$PUT` and `$GET` on FIX sequential files, odd records, FOP's bits, `$PARSE` with no NAM |
| `for81.com`, `for81b.com` | Build and run both |
| `exchange.cmd`, `copyout.cmd` | The govax console scripts for the exchange volume |
| `vax/for81-vax.txt`, `vax/for81r-vax.txt`, `vax/for81.log` | VMS's run |

## How the programs work

A case is a routine of its own, and each statement in it another, under a handler
that prints each condition, continues from one below severe, and unwinds that
statement from a severe one. So a failure costs one statement, and the case goes on.
After every case the driver closes units 10 to 19.

    #n  title
    =WHAT r=x          a statement or service, and its R0
    =c cond n=x a=x x  a condition: the signal array's size and first two arguments
    =u                 the handler unwound
     fab ... / rab ... the unit's FAB and RAB, through FOR$RAB
     q34 r=x |text|    INQUIRE's answer to one question, by its code
     stat name: ...    a closed file's attributes, by $OPEN with XABFHC
     rec n: ...        its records, the first 32 bytes of each in hex
     vbn n             its blocks in hex, by block I/O, all-zero lines left out
     uo ...            what a USEROPEN routine was given: FAB, RAB, names, XABs

Written bytes come from a buffer holding each offset's low byte, so a record shows
which bytes it holds. A read's buffer starts as 55s.

`FOR$OPEN`'s keywords are in the phase doc, found by calling it over govax.

## The VAX run

Allow several minutes: MACRO has 25,000 lines to read. The output has no times in
it to mask but `DIRECTORY`'s. The PRINT and SUBMIT cases really ask for those: each
file holds a line or two (`$ EXIT` in the CLOSE cases), so a queue that's running
prints or runs something harmless. If nothing is set up they fail, which is one of
the things to see, and `SHOW QUEUE/ALL` in the log shows which it was.

If a case hangs, Ctrl/Y and tell me which `#n` `FOR81-VAX.TXT` or `FOR81R-VAX.TXT`
reached. The likeliest is the last case of `for81.mar`, a record locked by another
unit, which is last for that reason.

1. Build the exchange volume, from the repository root:

       govax console < testdata/for81/exchange.cmd

   This makes `testdata/disks/for81-exchange.dsk` (RD54 size, label FOR81,
   gitignored); hundreds of small files need more index room than an RD51 has. It
   needs `SET RQ2 RD54` at the `sim>` prompt before the attach.
2. Attach it to the simh VAX as a spare drive, DUA2 for example, log in as SYSTEM,
   and:

       $ MOUNT DUA2: FOR81
       $ SET DEFAULT DUA2:[000000]
       $ @FOR81/OUTPUT=FOR81.LOG
       $ DISMOUNT DUA2:

3. Copy the results back, from the repository root:

       govax console < testdata/for81/copyout.cmd

No licensed file goes on the volume, so it needs no erasing.

## Round 1's results

| File | What it holds |
| ---- | ------------- |
| `vax/for81-vax.txt` | Cases #0 to #579 of `FOR81`. #580 ran away (the phase doc), so it is cut there |
| `vax/for81r-vax.txt` | `FOR81R`, whole |
| `vax/for81.log` | `FOR81.COM`'s log |
| `vax/for81-blocks.txt` | VMS-made files' blocks, by govax's DUMP/BLOCK on the exchange volume, all-zero lines left out (the programs' own dumps failed with RMS$_UPI) |

## Round 2

`for81c.mar` (72 cases on FORRTL), `for81d.mar` (28 on RMS), and `for81x.mar` (units left
open at image exit) ask what round 1 left open; the phase doc lists it. On its own volume:

    govax console < testdata/for81/exchangec.cmd

makes `testdata/disks/for81c-exchange.dsk` (RD54 size, label FOR81C). At `sim>`, `SET RQ2 RD54`
before the attach. On the VAX:

    $ MOUNT DUA2: FOR81C
    $ SET DEFAULT DUA2:[000000]
    $ @FOR81C/OUTPUT=FOR81C.LOG
    $ DISMOUNT DUA2:

then `govax console < testdata/for81/copyoutc.cmd`. A hang is likeliest in `FOR81C`'s last case, a
record held by another unit: Ctrl/Y, and say so. The volume's own files are still wanted after
that, so please don't erase it. `SYS$BATCH` has 12 of round 1's jobs pending, each `$ EXIT` or an
empty file: `DELETE/ENTRY` or leave them, as the queue is stopped.

`vax/for81d-vax.txt` and `vax/for81c.log` are that run, and `vax/for81c-blocks.txt` the files'
blocks from its volume. `vax/for81c-vax.txt` is `FOR81C` to where it ran away, at a case since
removed, with another; `for81c.mar` now has 69 cases and a guard.

## Round 2's FORRTL program, again

    govax console < testdata/for81/exchangef.cmd

makes `testdata/disks/for81f-exchange.dsk` (RD54 size, label FOR81F). `SET RQ2 RD54` at `sim>`
before the attach, then:

    $ MOUNT DUA2: FOR81F
    $ SET DEFAULT DUA2:[000000]
    $ @FOR81F/OUTPUT=FOR81F.LOG
    $ DISMOUNT DUA2:

then `govax console < testdata/for81/copyoutf.cmd`. If the handler loops, the program says so
and ends rather than running out of stack.

It ran on 2026-10-31, whole: `vax/for81f-vax.txt` and `vax/for81f.log`.

## Round 3: Phase 113's FORRTL round

`docs/planning/PHASE-113 - Fortran errata.md`'s subtask 12b asks VMS what Phases 80, 81,
88, and 112 left unconfirmed that a program can ask FORRTL (A.10), and Fortran 95's zero
widths on output (A.15.3). `gen.go` writes:

| File | What it holds |
| ---- | ------------- |
| `for81g.mar` | 64 cases: the current record after REWIND, BACKSPACE, ENDFILE, and UNLOCK; DELETE by number on a unit not open and on a sequential-access relative unit, and the associated variable after it; record -1 and 0, through FORRTL and RMS's keyed `$GET`; an implicit OPEN's FAB; a last FIX record the end of file cuts short (SHORT.DAT, one block `$WRITE` to a FIX 24 file); a relative file's growth; segment words FORRTL reads (SEGRECFOR); ERRSNS after ERR= or IOSTAT= took an error; the PC and user PC of an error an item's call finds; I0, B0, O0, Z0, F0.d, and the others with w 0; a longword, word, and byte key on a signed word key; units -1 to -4 by logical name |
| `for81t.mar` | At a terminal, by hand: a long line and a short one read from unit 5, unit 6 and ACCEPT read there, 140 and 200 characters written |
| `for81g.com`, `for81h.com` | Build both, define FOR$PRINT, FOR$TYPE, FOR$ACCEPT, and FOR$READ, run FOR81G, show the files |

The output adds three line forms to round 1's: `errsns n= sts= stv= u= c=` (FOR$ERRSNS's five
values), `pc b= i= e=` and `user pc b= i= e=` (a condition's PC, and a FOR$ condition's user
PC, less the places after the statement's begin call, its first item's call, and FOR$IO_END's
call), and `rms $GET name key n: sts= stv= rsz=`, each after a blank. Unit 6's records come among the lines, each
a case's edit and value, then the field between bars.

It goes to the VAX on `testdata/err113`'s volume, in `[FOR81G]`, whose README has the session;
`err113/copyout.cmd` brings back `vax/for81g-vax.txt` and `vax/for81g.log`, and FOR81T's
terminal text is pasted into `vax/for81t.log`.

`TestFor81GProcedure` (`internal/console/for81g_test.go`) runs it on VMS's FORRTL.EXE over
govax (or skips without one on a local volume) and holds it to VMS's run, `vax/for81g-vax.txt`,
but for `for81GDifferences`: FORRTL's own logic runs unchanged there, so this holds govax's RMS.
`TestFor81GOnFTNRTL` runs it on FTNRTL, its FOR$ calls passed on by `testdata/for88`'s
`for88f.mar` and `for81gf.mar` (the item routines by value and reference, and ERRSNS), and holds
it to the same run but for `for81GFTNRTLDifferences`. Each case's condition PC (` pc b=`) is
masked, being wherever the library was loaded. `FOR81G_WRITE` names a file for govax's output,
and `FOR81G_DEBUG` turns on SET DEBUG RMS for the run. FOR81T's terminal session is held by
`TestFortranTerminalLongLine`.

## Round 3b: what round 3 left open

`docs/planning/PHASE-113 - Fortran errata.md`'s subtask 13e held FTNRTL to round 3 and
left a few questions, which round 3b asks. `gen.go`'s `round3b` and `term3b` write:

| File | What it holds |
| ---- | ------------- |
| `for81k.mar` | 28 cases, a section per question: A, the associated variable (`asv`) and INQUIRE's NEXTREC (`q42`) after DELETE by number, in orders where round 3's two candidate rules differ; B, OTS$CVT_L_TO, _TZ, and _TI called directly into a field of no columns and of one (R0, then the 12 bytes from 4 before the field, bars before the call), for round 3's `0` before an O0 or Z0 field of 0; C, REWRITE and DELETE after a direct READ, with and without UNLOCK, on a relative file and a sequential FIX one; D, a key that is an unsigned word (UW.IDX, made by RMS with DTP=BN2) and a signed word's limits, read by longwords and words; E, the user PC of errors found at an item's call or the begin call (ENDDURREA at a `/`, OUTSTAOVE, INPSTAREQ, an unformatted ENDDURREA, FILNOTFOU; with two items, `i=` is the second item's call); F, REWRITE after BACKSPACE on records ONE to FOUR, so the records show which one changed |
| `for81w.mar` | At a terminal, by hand: a line of exactly 133 characters, then a short one; one of 132, then a short one |
| `for81k.com`, `for81l.com` | Build both, run FOR81K with its output in FOR81K-VAX.TXT, list the files |
| `exchangek.cmd`, `copyoutk.cmd` | The exchange volume, `testdata/disks/for81k-exchange.dsk`, and the copy back |

The session, from the repository root:

    go build -o govax ./cmd/govax
    ./govax --profile tbprobe --system-file none console < testdata/for81/exchangek.cmd

In simh, attach `testdata/disks/for81k-exchange.dsk` as DUA1, then:

    $ MOUNT DUA1: FOR81K
    $ SET DEFAULT DUA1:[000000]
    $ @FOR81K/OUTPUT=FOR81K.LOG
    $ RUN FOR81W
    $ DISMOUNT DUA1:

Paste the terminal's text from `$ RUN FOR81W` to its end into `vax/for81w.log`. FOR81W's
cases say what to type. For each line of 133 or 132 characters, type exactly that many
(a ruler helps: `1234567890` thirteen times and then `123` or `12`), then Return, and wait:
if the short line's prompt is answered at once, with nothing typed, note it; that is
the question. Then, with the volume back on the host:

    ./govax --profile tbprobe --system-file none console < testdata/for81/copyoutk.cmd

`TestFor81KProcedure` (`internal/console/for81k_test.go`) runs FOR81K on VMS's FORRTL.EXE
over govax (or skips without one on a local volume) and holds it to VMS 7.1's run,
`vax/for81k-vax.txt`, but for `for81KDifferences`; `TestFor81KOnFTNRTL` holds FTNRTL to it
but for `for81KFTNRTLDifferences`. `FOR81K_WRITE` names a file for govax's output. The phase
doc's subtask 13e2 has what the run settled.

FOR81W's first run (`vax/for81w.log`) read lines of 121 and 119 characters, so its
question is still open. To run it again, paste these lines rather than type them, the
first at case #0 and the second at case #2, each followed by Return:

    1234567890123456789012345678901234567890123456789012345678901234567890123456789012345678901234567890123456789012345678901234567890123
    123456789012345678901234567890123456789012345678901234567890123456789012345678901234567890123456789012345678901234567890123456789012

and after each, wait a moment: if the next case's short line is read at once, with
nothing typed, note it.

## What the tests hold

`internal/console/for81rms_test.go` runs the RMS programs on govax, on a fresh RD54 volume as
DUA2: `TestFor81RMSOracle` holds `FOR81R` to `vax/for81r-vax.txt` and `TestFor81RelativeOracle`
`FOR81D` to `vax/for81d-vax.txt`, line for line but for the channel VMS's `$CREATE` leaves in
FAB$L_STV. Each then DUMPs the relative files VMS's volume had (`R*.DAT`; `D*`, `E*`, and `B*.DAT`)
and holds their blocks to `vax/for81-blocks.txt` and `vax/for81c-blocks.txt`, all-zero lines left
out and file IDs masked. `FOR81R_OUT` or `FOR81D_OUT` names a file for govax's output.
