# The Phase 158 probe: LIBRTL's census, LIB$FIND_IMAGE_SYMBOL, and rounds 2 to 4

These fixtures are `docs/planning/PHASE-158 - rounding out LIB.md`'s
subtask 1. govax's LIBRTL transfer vector is VMS 7.3's
(`vmsdef.ImageSymbols`), but probes run on VMS 7.1 (the author's simh
VAX). The probe answers two questions:

- **The census.** Which of 7.3's LIBRTL.EXE and LIBRTL2.EXE entries does
  7.1 have, and does each sit at the same place in its image? A routine
  7.1 has is built and held to 7.1's behavior. A routine only 7.3 has is
  built from the VSI manual and marked unconfirmed.
- **LIB$FIND_IMAGE_SYMBOL** (subtask 3). The manuals leave several of
  its rules open: what it signals for a symbol or image it can't find,
  whether it takes the 7.x flags argument, how it treats an image that is
  already active, a second call, a file name that is spelled differently
  or given by a logical name, and whether an image it activates runs its
  LIB$INITIALIZE routines.

The census asks LIB$FIND_IMAGE_SYMBOL itself, so if the routine doesn't
work as expected, the census shows that too.

| File | What it holds |
| ---- | ------------- |
| `gen.go` | Writes `l158n.mar` from `vmsdef.ImageSymbols`: `go run testdata/lib158/gen.go` |
| `l158n.mar` | The census's name table (written by `gen.go`): every universal symbol of 7.3's LIBRTL.EXE (305) and LIBRTL2.EXE (17), in transfer-vector order, and two names 7.3 lacks (`LIB$GET_LOGICAL`, `LIB$CVT_TIME`) |
| `lib158.mar` | The program: part C, the census; part B, cases B01 to B18 |
| `l158s.mar`, `l158s.opt` | L158S, a shareable image: a routine `SHR_ADD`, relocatable data `SHR_DATA` (12345), and a universal constant `SHR_ABS` (42) |
| `l158i.mar`, `l158i.opt` | L158I, a shareable image with one LIB$INITIALIZE routine, which adds one to the universal `INI_COUNT` and prints a line |
| `lib158.com` | The VMS side: makes `SYS$SYSDEVICE:[L158]`, builds everything, runs LIB158 to `LIB158.OUT`, and copies that back to the exchange volume |
| `lib158.script` | The session, typed by Phase 143's driver, `testdata/tt143/ttprobe.py` |
| `exchange.cmd` | The govax console script that builds the exchange volume |
| `extract.cmd` | The govax console script that copies `LIB158.OUT` back after the run |
| `vax/lib158.raw` | VMS's bytes, the log of the run (VMS V7.1, 2026-12-09) |
| `vax/lib158-vax.txt` | `LIB158.OUT` from the exchange volume |

## What round 1 showed

7.1 has every one of the 322 symbols, each at 7.3's offset. The phase
doc's "Round 1's results" (V.1 to V.11) gives the rest.

## The output

Every call is made under a condition handler that records the first
condition signaled and unwinds, so a line shows both the status in R0
and any signal. `sig=n` gives n longwords of the signal array (the PC and
PSL are left out, since they differ between runs and systems), then those
longwords, padded with zeros to five.

- `C image name at xxxxxxxx`: the image has the name. The value is the
  symbol's offset from the image's reference symbol (`LIB$GET_VM` in
  LIBRTL, `LIB$CVT_DX_DX` in LIBRTL2), so it doesn't depend on where the
  image is mapped. In 7.3's vector these offsets are fixed, so a
  difference shows that 7.1 laid out its vector differently.
- `C image name R0=xxxxxxxx sig=...`: the image hasn't the name, or the
  call failed.
- `Bnn what it asks R0=xxxxxxxx sig=...`: a case of part B, followed by
  `  label: value` lines for what it found: a difference between two
  values (hex), or a value read through the symbol (decimal). The
  L158I case also prints `L158I SINIT: n arguments` if the image's
  initialization routine runs.

| Case | Asks |
| ---- | ---- |
| B01 | LIBRTL's LIB$GET_VM: LIBRTL is already active; is the value the address `G^LIB$GET_VM` gives? |
| B02 | A symbol LIBRTL hasn't: what is signaled? |
| B03 | An image that isn't there |
| B04, B05 | A device (`SYS$SHARE:LIBRTL`) or a file type (`LIBRTL.EXE`) in the file name: SS$_IVLOGNAM, as the manual says? |
| B06 | A lowercase symbol: uppercased? |
| B07 | The 7.x flags argument with LIB$M_FIS_MIXEDCASE (16): does 7.1 take five arguments, and is the lowercase name then not found? |
| B08 | L158S's `SHR_ADD`, found through `image-name` `SYS$DISK:[].EXE`, and called |
| B09 | `SHR_DATA`: its value, and its distance from `SHR_ADD` |
| B10 | `SHR_ABS`: a constant's value, not relocated? |
| B11 | `SHR_ADD` again: the same address? |
| B12 | `l158s` in lowercase: a second copy of the image (the manual: a lexically different name does that)? Setting B09's `SHR_DATA` to 99 shows whether they share it |
| B13 | `L158LOG`, a logical name for L158S's file, with the default `SYS$SHARE:.EXE`: found, and a further copy? |
| B14 | A symbol L158S hasn't |
| B15 | Two arguments only |
| B16, B17 | L158I: does activation run its LIB$INITIALIZE routine (its line, and `INI_COUNT`), and does a second call run it again? |
| B18 | MIXEDCASE with L158S's `shr_add` |

## Running round 1

On the Mac, from the repository root:

1. Build the exchange volume:

        rm -f testdata/disks/lib158-exchange.dsk
        go run ./cmd/govax --profile tbprobe --system-file none console < testdata/lib158/exchange.cmd

   It writes `testdata/disks/lib158-exchange.dsk` (local only,
   gitignored).

2. Start simh behind the driver, with this probe's script and log:

        python3 testdata/tt143/ttprobe.py --script testdata/lib158/lib158.script --log testdata/lib158/vax/lib158.raw -- vax <your simh .ini>

   Until you press `Ctrl+\`, the driver passes everything through. At
   `sim>`, before booting, attach the exchange volume to a free RQ unit:

        sim> attach rq1 testdata/disks/lib158-exchange.dsk

   The script says `DUA1:`. If you attach another unit, change
   `DUA1:` in `lib158.script`.

3. Boot, log in as SYSTEM at the console, and mount the volume:

        $ MOUNT DUA1: LIB158

4. Press `Ctrl+\`. The script runs `@DUA1:[000000]LIB158` and types
   `LIB158.OUT`. When it ends, log out and stop simh as usual.

5. Copy the output off the exchange volume:

        go run ./cmd/govax --profile tbprobe --system-file none console < testdata/lib158/extract.cmd

## What round 1 changes on the VAX

`SYS$SYSDEVICE:[L158]` and its files. Nothing else: the logical name
`L158LOG` is deassigned at the end.

# Round 2

Round 2 (written 2026-12-09) asks what round 1 found 7.1 has: the
trees, LIB$GETQUI, the node name routines, LIB$GET_ACCNAM_BY_CONTEXT,
LIB$DECODE_FAULT, LIB$SIM_TRAP, the Tier D entries (OTS$DIV_PK_LONG and
_SHORT, CVT$FTOF, FOR$CNV_OUT_x), the Tier C routines as black boxes,
and LIB$FIND_IMAGE_SYMBOL's two open questions (V.3, V.10). It is seven
programs, so a call that hangs or kills its image loses only that
program's output. The node name routines, which ask DECnet-Plus's name
service, run last.

| File | What it holds |
| ---- | ------------- |
| `l158m.mar` | The macros and constants the programs share (`TRY`, `SAY`, `DESC`, ...). It has no `.TITLE` or `.END`: each program is assembled after it, `MACRO L158M+LIB158T` |
| `l158u.mar` | L158U, linked into each program: `TRYCALL` calls a routine under `HANDLER`, which records the first condition and unwinds with it in R0; `SHOWR` prints a case's line; `PRINT` formats with `$FAOL`; `CLASSIFY` turns an address into something that reads the same on any system |
| `lib158t.mar` | LIB158T: LIB$INSERT_TREE, LOOKUP_TREE, and TRAVERSE_TREE. Each insertion sequence dumps the tree's nodes (links as node offsets, balance words as stored), so VMS's balancing shows |
| `lib158q.mar` | LIB158Q: LIB$GETQUI on the queue LIB158B.COM sets up, LIB$GET_HOSTNAME, and LIB$GET_ACCNAM_BY_CONTEXT over `$GET_SECURITY`'s contexts |
| `lib158d.mar` | LIB158D: LIB$SIM_TRAP (T01 to T11) and LIB$DECODE_FAULT (D01 to D24) on faulting instructions; the action routine records every argument |
| `lib158p.mar` | LIB158P: OTS$DIV_PK_LONG and _SHORT (P01 to P17), CVT$FTOF (C01 to C31), FOR$CNV_OUT_I, _L, _O, _Z (F01 to F10) |
| `lib158x.mar` | LIB158X: LIB$CVTDF, GET_OPCODE, the UID routines, PARSE_NCB, the VM_*_P forms, each called with guessed argument lists |
| `lib158f.mar` | LIB158F: LIB$_ACTIMAGE's message text (F01, F02), the argument L158J's LIB$INITIALIZE routine gets (F03), and L158K, which needs L158S (F04 to F07) |
| `lib158n.mar` | LIB158N: the node name routines over a table of names, and BUILD_NODESPEC |
| `l158j.mar`, `l158j.opt` | L158J, a shareable image whose LIB$INITIALIZE routine records its argument count, its arguments, and what the first points to, in universal cells |
| `l158k.mar`, `l158k.opt` | L158K, a shareable image linked against L158S: `K_CALL` calls `SHR_ADD`; `K_SDATA` holds `SHR_DATA`'s address |
| `l158w.com` | The job LIB158B.COM submits, held, for LIB158Q |
| `lib158b.com` | The VMS side: makes `SYS$SYSDEVICE:[L158B]`, builds everything, sets up LIB158Q's queue, characteristics, and job, runs each program to `LIB158x.OUT`, takes the queue down, and copies the .OUT files back |
| `lib158b.script` | The session, typed by `testdata/tt143/ttprobe.py` |
| `exchangeb.cmd`, `extractb.cmd` | The govax console scripts that build round 2's exchange volume and copy the .OUT files back to `vax/lib158x-vax.txt` |
| `vax/lib158b.raw` | VMS's bytes, the log of round 2's run (VMS V7.1, 2026-12-09) |
| `vax/lib158t-vax.txt` ... `vax/lib158n-vax.txt` | Each program's .OUT file from the exchange volume |

## What round 2 showed

Five programs ran to the end. LIB158D crashed in its first
LIB$DECODE_FAULT case, D01, so its remaining cases didn't run. LIB158P
hung in P12, the first OTS$DIV_PK_SHORT case, and was interrupted. The
author ran LIB158F, X, and N by hand after that. The phase doc's
"Round 2's results" (V.12 to V.24) gives what the output shows.

The quoted strings in `lib158x.mar` and `lib158n.mar` lost their
quotation marks. In MACRO-32, `""` inside a string joins two strings
and is not a quotation mark, so `"NODE::""TASK=FOO"""` is
`NODE::TASK=FOO`. Round 3 uses another delimiter for a string that
holds a quotation mark.

## Round 2's output

Every case's line is as round 1's: the label, R0, and the condition
`HANDLER` recorded (`sig=n` and n longwords, PC and PSL left out). An
untouched cell shows as 55555555 (a longword), 5555 (a word), or dots
(a string). Each program's header comments describe its other lines.
Addresses are printed so they read the same on any system: as offsets
from a label of the program, from a node pool, or from the faulting
instruction (`pc+3`), or as `CLASSIFY`'s codes (an offset into the
program's data; ^XEE000000 plus an offset into a registers array;
FFFFFFFF for an address it doesn't know). LIB158D's `CLS2` adds two
more: an address below ^X200 as itself, and one near the faulting
instruction as ^XCC000100 plus its offset.

Some lines do differ between systems, by design: LIB$GET_HOSTNAME's
name, the node name routines' answers for the host's own name, the
file specification in LIB$_ACTIMAGE's message, and the raw value of the
argument L158J's routine gets. The oracle masks them.

Some of the calls are guesses: LIB158X's argument lists, and LIB158D's
call of the signal procedure in two orders (D22 and D23 the manual's
format, D24 its example's). A wrong guess may fault; the handler catches
that, and the line records it.

## Running round 2

As round 1, with round 2's files:

1. Build the exchange volume:

        rm -f testdata/disks/lib158b-exchange.dsk
        go run ./cmd/govax --profile tbprobe --system-file none console < testdata/lib158/exchangeb.cmd

2. Start simh behind the driver, with round 2's script and log:

        python3 testdata/tt143/ttprobe.py --script testdata/lib158/lib158b.script --log testdata/lib158/vax/lib158b.raw -- vax <your simh .ini>

   At `sim>`, attach the volume: `attach rq1 testdata/disks/lib158b-exchange.dsk`.

3. Boot, log in as SYSTEM at the console (the queue commands need
   OPER), and mount the volume: `$ MOUNT DUA1: LIB158B`.

4. Press `Ctrl+\`. The script runs `@DUA1:[000000]LIB158B` and types the
   .OUT files. If a program hangs (LIB158N is the likeliest), press
   Ctrl/Y and type `EXIT`, which ends the procedure too, then copy the
   .OUT files there are with `COPY LIB158%.OUT DUA1:[000000]` and tidy
   up as the last section says.

5. Copy the output off the volume:

        go run ./cmd/govax --profile tbprobe --system-file none console < testdata/lib158/extractb.cmd

## What round 2 changes on the VAX

`SYS$SYSDEVICE:[L158B]` and its files. The queue `L158$BATCH`, its job,
and the characteristics `L158_C1` and `L158_C2` are deleted after
LIB158Q runs, and the logical names `L158S`, `L158J`, and `L158K` are
deassigned at the end. A run that stops early leaves them: delete them
by hand (`DELETE/QUEUE L158$BATCH`, `DELETE/CHARACTERISTIC L158_C1`,
`L158_C2`, `DEASSIGN L158S`, ...).


# Round 3

Round 3 (written 2026-12-09) asks what round 2 left open: DECODE_FAULT,
which crashed LIB158D in its first case; DIV_PK_SHORT, which hung
LIB158P; the CVT$FTOF and FOR$CNV_OUT cases those losses kept from
running; GETQUI's queue functions without the search-number; the
strings round 2 meant to quote; and what a LIB$INITIALIZE routine's one
argument is. The phase doc's "Round 2's results" says why each is asked.

Each case runs in an image of its own. A program's main routine hands
its table of cases to `RUNPARTS` (L158V), which runs the case the
foreign command names (`R3 7`) under a 30-second timer. If the timer
fires, the image prints `** timed out after 30 seconds` and ends. A
crash ends only that image. LIB158C.COM runs every case and adds each
image's output to the program's .OUT file. When an image ends any way
but normally, it adds a line saying how. A crash's report goes both
to the terminal (so to the session's log) and into the .OUT file,
since SYS$OUTPUT and SYS$ERROR are different files there.

| File | What it holds |
| ---- | ------------- |
| `l158v.mar` | L158V, linked into each program: `RUNPARTS` and its watchdog. A case number's hundreds choose a variant of the case (`PFORM`); case 0 prints the header; past the last case it returns ^X10001233 |
| `l158m.mar` | Round 2's macros, with round 3's `MAIN`, `PART`, and `ENDPART` added |
| `lib158e.mar` | LIB158E: LIB$DECODE_FAULT's cases D01 to D24 (LIB158D's machinery), and T09, SIM_TRAP as the faulting routine's own handler (case 25). Variant 1 passes the action routine as a ZEM descriptor, 2 as a BPV descriptor, 0 as round 2 did. The action routine prints a line as soon as it is called |
| `lib158o.mar` | LIB158O: OTS$DIV_PK_LONG with other precision-data values (P11, P18 to P23, P26), OTS$DIV_PK_SHORT small to large (P12 to P15, P17, P24, P25), CVT$FTOF (C01 to C31), FOR$CNV_OUT_x (F01 to F10) |
| `lib158g.mar` | LIB158G: LIB$GETQUI's queue and job functions with the search-number left out (G10 repeats round 2's call) |
| `lib158a.mar` | LIB158A: the node name routines and BUILD_NODESPEC over names with quotation marks (case 1), $GETMSG of ^X03B08492 (case 2), LIB$PARSE_NCB (cases 3 to 8). Strings with quotation marks use `/.../` or `%...%` |
| `lib158i.mar` | LIB158I: its own LIB$INITIALIZE routine's first argument, and L158L's, each as an offset from its image's LIB$INITIALIZE |
| `l158l.mar`, `l158l.opt` | L158L, L158J with a cell holding LIB$INITIALIZE's address |
| `lib158c.com` | The VMS side: makes `SYS$SYSDEVICE:[L158C]`, builds everything, sets up round 2's queue, runs every case, takes the queue down, copies the .OUT files back, and asks two DCL questions (D1, D2) whose answers are in the session's log |
| `lib158c.script` | The session, typed by `testdata/tt143/ttprobe.py` |
| `exchangec.cmd`, `extractc.cmd` | The govax console scripts that build round 3's exchange volume and copy the .OUT files back to `vax/lib158x-vax.txt` |
| `vax/lib158c.raw` | The session on VMS 7.1 (2026-12-09), D1 and D2's answers included |
| `vax/lib158e-vax.txt` ... `vax/lib158i-vax.txt` | Each program's .OUT file from the exchange volume |

## What round 3 showed

Round 3 ran to the end. Three LIB158E cases crashed (form 0, D20, and
D24) and five DIV_PK_SHORT cases timed out (P12 to P14, P17, P25); each
lost only its own image. A crashed image took about a minute to run
down, which looks like a hang but isn't. The phase doc's "Round 3's
results" (V.25 to V.38) gives what the output shows. In short:
DECODE_FAULT wants its action routine by descriptor; DIV_PK_SHORT's
time grows with the quotient; GETQUI's queue functions work without the
search-number; and VMS lets a subroutine CALL a label outside it (D1),
which govax refused.

## Running round 3

As round 2, with round 3's files:

1. Build the exchange volume:

        rm -f testdata/disks/lib158c-exchange.dsk
        go run ./cmd/govax --profile tbprobe --system-file none console < testdata/lib158/exchangec.cmd

2. Start simh behind the driver, with round 3's script and log:

        python3 testdata/tt143/ttprobe.py --script testdata/lib158/lib158c.script --log testdata/lib158/vax/lib158c.raw -- vax <your simh .ini>

   At `sim>`, attach the volume: `attach rq1 testdata/disks/lib158c-exchange.dsk`.

3. Boot, log in as SYSTEM at the console, and mount the volume:
   `$ MOUNT DUA1: LIB158C`.

4. Press `Ctrl+\`. The script runs `@DUA1:[000000]LIB158C`, about 110
   images, and types the .OUT files. No case should hang for more than
   30 seconds, though a crashed image can take a minute to run down.
   If the procedure stops anyway, Ctrl/Y and `EXIT` end it;
   then copy the .OUT files there are with
   `COPY LIB158%.OUT DUA1:[000000]` and tidy up as the last section says.

5. Copy the output off the volume:

        go run ./cmd/govax --profile tbprobe --system-file none console < testdata/lib158/extractc.cmd

## What round 3 changes on the VAX

`SYS$SYSDEVICE:[L158C]` and its files. The queue `L158$BATCH`, its job,
and the characteristics `L158_C1` and `L158_C2` are deleted after
LIB158G runs, and the logical name `L158L` is deassigned at the end. A
run that stops early leaves them: delete them by hand
(`DELETE/QUEUE L158$BATCH`, `DELETE/CHARACTERISTIC L158_C1`, `L158_C2`,
`DEASSIGN L158L`).

# Round 4

Round 4 (written 2026-12-09) asks what round 3 left open: where
OTS$DIV_PK_LONG's precision-data stops scaling, what makes
OTS$DIV_PK_SHORT slow, LIB$GETQUI's job functions and TRANSLATE_QUEUE,
and LIB$PARSE_NCB's other arguments. The phase doc's "Round 3's
results" says why each is asked. Each case runs in an image of its
own, as in round 3. L158V now takes the watchdog's seconds after the
case number (`R4 36 120`), 30 if they're left out.

| File | What it holds |
| ---- | ------------- |
| `l158v.mar` | L158V, as in round 3, with the watchdog's seconds as an optional second number |
| `lib158k.mar` | LIB158K: OTS$DIV_PK_LONG with precision-data from 30 to 65534 and from -1 to ^X80000000 (K01 to K25), and OTS$DIV_PK_SHORT's quotients from small and large data, each with its CPU time (S01 to S11; S11 under a 120-second watchdog) |
| `lib158h.mar` | LIB158H: LIB$GETQUI's TRANSLATE_QUEUE without search-flags (H01 to H03), and DISPLAY_JOB after a wildcard DISPLAY_QUEUE, the job's items read with QUI$M_SEARCH_FREEZE_CONTEXT (H04 to H15) |
| `lib158y.mar` | LIB158Y: LIB$PARSE_NCB with two, three, and five arguments, strings of 8 bytes and dynamic, and blocks with optional data, an object number, a node address, an account, and an object name (Y01 to Y11) |
| `lib158r4.com` | The VMS side: makes `SYS$SYSDEVICE:[L158R4]`, builds everything, sets up round 2's queue and job, runs every case, takes the queue down, copies the .OUT files back, and asks two DCL questions (D3, D4) whose answers are in the session's log |
| `lib158r4.script` | The session, typed by `testdata/tt143/ttprobe.py` |
| `exchange4.cmd`, `extract4.cmd` | The govax console scripts that build round 4's exchange volume and copy the .OUT files back to `vax/lib158x-vax.txt` |
| `vax/lib158r4.raw` | The session on VMS 7.1 (2026-12-09), D3 and D4's answers included |
| `vax/lib158k-vax.txt`, `vax/lib158h-vax.txt`, `vax/lib158y-vax.txt` | Each program's .OUT file from the exchange volume |

## What round 4 showed

Round 4 ran to the end. No image crashed. Every OTS$DIV_PK_SHORT case
with precision-data other than 0 ran past its watchdog, S11 past 120
seconds, while the cases with data 0 took no measurable time, so it is
the data, not the quotient's size, that keeps the routine from
returning. The phase doc's "Round 4's results" (V.39 to V.43) gives what
the output shows: where DIV_PK_LONG's precision-data stops scaling,
LIB$GETQUI's job items, PARSE_NCB's third argument (the list's length),
and that a CALL of a missing label ends a subroutine or a procedure
even with SET NOON, as govax does.

LIB158K's `cpu=` lines are the CPU time each DIV_PK_SHORT call took, in
10-millisecond units. They vary from run to run, and govax's won't
match VMS's.

## Running round 4

As round 3, with round 4's files:

1. Build the exchange volume:

        rm -f testdata/disks/lib158r4-exchange.dsk
        go run ./cmd/govax --profile tbprobe --system-file none console < testdata/lib158/exchange4.cmd

2. Start simh behind the driver, with round 4's script and log:

        python3 testdata/tt143/ttprobe.py --script testdata/lib158/lib158r4.script --log testdata/lib158/vax/lib158r4.raw -- vax <your simh .ini>

   At `sim>`, attach the volume: `attach rq1 testdata/disks/lib158r4-exchange.dsk`.

3. Boot, log in as SYSTEM at the console, and mount the volume:
   `$ MOUNT DUA1: LIB158R4`.

4. Press `Ctrl+\`. The script runs `@DUA1:[000000]LIB158R4`, about 50
   images, and types the .OUT files. No case should hang for more than
   30 seconds, except S11, which may take 120; a crashed image can take
   a minute to run down. If the procedure stops anyway, Ctrl/Y and
   `EXIT` end it; then copy the .OUT files there are with
   `COPY LIB158%.OUT DUA1:[000000]` and tidy up as the last section
   says.

5. Copy the output off the volume:

        go run ./cmd/govax --profile tbprobe --system-file none console < testdata/lib158/extract4.cmd

## What round 4 changes on the VAX

`SYS$SYSDEVICE:[L158R4]` and its files. The queue `L158$BATCH` and its
job are deleted after LIB158H runs. A run that stops early leaves
them: delete them by hand (`DELETE/QUEUE L158$BATCH`).

# The oracle tests

These tests in `internal/librtl` build the programs as the procedures did
and hold their output to the `vax/` files:

| Test | Programs | What it evens out |
| ---- | -------- | ----------------- |
| `TestLib158FindImageSymbolOracle` (and `...PagingOracle`, with paging on) | LIB158, LIB158F | The signal's stack descriptor, the device and root in LIB$_ACTIMAGE's string, F03's offset into govax's LIB$INITIALIZE, and the census's offsets |
| `TestLib158TreesOracle` | LIB158T | Nothing |
| `TestLib158GetquiOracle` | LIB158Q, LIB158G, LIB158H | H10's submission time |
| `TestLib158NodeNameOracle` | LIB158N, LIB158A | Nothing: the node is named SIMVAX for the test |
| `TestLib158FaultOracle` | LIB158D's SIM_TRAP cases, LIB158E | The cases VMS crashed on, which aren't run: LIB158D's DECODE_FAULT cases (its output ends at the first), and LIB158E's cases 1, 120, and 124, whose crash reports and RUNPART lines are taken out of VMS's log. govax's own answers to those three are checked instead |
| `TestLib158TierCOracle` | LIB158X, LIB158Y | The VM_*_P cases' addresses (X41 to X48), held instead to VMS's pattern: a freed block is the next one given, and LIB$VM_MALLOC's isn't the _P heap's |
| `TestLib158TierDOracle` | LIB158P, LIB158O, LIB158K | The OTS$DIV_PK_SHORT cases VMS never returned from: LIB158P is cut at P12, and LIB158O's and LIB158K's are skipped, their watchdog lines taken out of VMS's; govax's quotients for some are checked instead. LIB158K's CPU times |
