# The Phase 130 probe: a condition signaled in an AST routine

These fixtures are `docs/planning/PHASE-130 - PLI and VMS.md`'s subtask 8
(A.12). A PL/I program's AST routine may signal a condition that an
ON-unit of the interrupted program takes (the User's Guide's 19-6 to
19-8), and that ON-unit may leave by GOTO, which unwinds out of the AST.
There is no VAX-11 PL/I to run, so the probe asks VMS what its condition
handling does around an AST, in MACRO, with nothing of PL/I's: the
answers are VMS's own, which govax's must be.

| File | What it holds |
| ---- | ------------- |
| `pli130.mar` | The probe: two tests, each a `$DCLAST` of a routine that signals with LIB$SIGNAL |
| `pli130.com` | Assembles, links, and runs it, its output to `PLI130-VAX.TXT` |
| `exchange.cmd`, `copyout.cmd` | The govax console scripts for the exchange volume |
| `vax/` | The VAX run's output, once it has run: `pli130.log`, `pli130-vax.txt` |

## What it asks

**Test 1.** MAIN establishes HANDLER in its own frame and declares an AST,
AST1, which writes a line, signals COND1 (a facility's own informational
value, `0800A3C3`) with LIB$SIGNAL, and writes another. Is HANDLER called
for a condition signaled at AST level? What is the mechanism array's depth
(how many frames lie between the AST routine and MAIN: is there an AST
dispatcher's frame between them?), and is its frame MAIN's? When HANDLER
returns SS$_CONTINUE, does AST1 go on after its LIB$SIGNAL?

**Test 2.** DRIVER, which MAIN calls, establishes HANDLER and declares
AST2, which signals COND2 (`0800A3CB`). HANDLER unwinds with `$UNWIND`,
no depth given (to the establisher's caller, MAIN) and the new PC RESUME,
a label in MAIN, as a PL/I GOTO out of an ON-unit to an outer block's
label would. Does MAIN go on at RESUME? Then MAIN declares AST3: is it
delivered at once, or is the AST that was unwound still active, so that
user-mode ASTs stay blocked? If it isn't delivered, `$SETAST(1)` is called
(its status says whether ASTs were enabled), and whether AST3 has run is
asked again.

## What the output says

`PLI130-VAX.TXT`:

    T1 AST1 before                  AST1 runs, before its LIB$SIGNAL
    H1 xxxxxxxx d=n f=MAIN a=n      HANDLER called for COND1: the depth,
                                    the establisher's frame (MAIN or
                                    OTHER), the signal array's count
    T1 AST1 after                   AST1 went on after LIB$SIGNAL
    T1 MAIN after                   MAIN after its $DCLAST
    H2 xxxxxxxx d=n f=DRIVER        HANDLER called for COND2
    T2 RESUME                       MAIN went on at RESUME
    T2 DCLAST xxxxxxxx ran=n        the third $DCLAST's status; AST3 ran
    T2 SETAST xxxxxxxx ran=n        $SETAST(1)'s status (1 SS$_WASCLR,
                                    9 SS$_WASSET); AST3 ran since
    E                               the end

## Running it

1. Build the exchange volume, from the repository root:

       go run ./cmd/govax --profile tbprobe --system-file none console < testdata/pli130/exchange.cmd

   This makes `testdata/disks/pli130-exchange.dsk` (RD53 size, label
   PLI130).

2. On the VAX, mount it as DUA5, and run the procedure from its top
   directory:

       $ MOUNT DUA5: PLI130
       $ SET DEFAULT DUA5:[000000]
       $ @PLI130/OUTPUT=PLI130.LOG
       $ DISMOUNT DUA5:

3. Back on the host:

       go run ./cmd/govax --profile tbprobe --system-file none console < testdata/pli130/copyout.cmd

   which brings `pli130.log` and `pli130-vax.txt` back into `vax/`.

`internal/console`'s `TestPLI130Probe` runs `pli130.mar` on govax and,
once `vax/pli130-vax.txt` is there, holds govax's lines to it, line for
line; until then, to what the manuals settle (the lines' prefixes in
`pli130Manual`), leaving the depths and the third AST to the VAX.

## The rehearsal (2026-12-01)

The procedure was run on govax, on a copy of the exchange volume:

    T1 AST1 before
    H1 0800A3C3 d=2 f=MAIN a=3
    T1 AST1 after
    T1 MAIN after
    H2 0800A3CB d=2 f=DRIVER
    T2 RESUME
    T2 DCLAST 00000001 ran=0
    T2 SETAST 00000009 ran=0
    E

govax calls the handler across the AST (with a depth of 2: one frame
between AST1 and MAIN), continues the AST after SS$_CONTINUE, and unwinds
out of it to RESUME; after the unwind the AST stays active, so AST3 is
never delivered, even after `$SETAST(1)` (ASTs were enabled). Whether VMS
does the same is the run's question.

The rehearsal found a mistake of the probe's own first draft: `$UNWIND`
given the mechanism array's depth unwinds to the establisher (DRIVER),
not its caller, so RESUME ran in DRIVER's frame and MAIN's code after
the call ran twice. VSI's text says so (a depth counts frames from the
signaler; none given is the establisher's caller); the probe now gives
none.

## The VAX run (2026-12-02)

Run on VMS 7.1 (a simh VAX 8600) with Phase 135's probe round
(`testdata/pli135`); `vax/` holds its log and output (the clock was about
10 hours off, so the times in the log mean nothing). VMS's lines match
the rehearsal's but the last two:

    T2 DCLAST 00000001 ran=1
    T2 SETAST 00000009 ran=1

VMS delivers the third AST at once: the unwind out of AST2
ends that AST, though nothing returned through the AST's exit. govax's
`$UNWIND` now does the same (`corevms`'s `finishUnwind`), and
`TestPLI130Probe` holds every line to VMS's.
