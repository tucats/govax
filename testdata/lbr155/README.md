# The Phase 155 probe: a library another process holds

These fixtures are `docs/planning/PHASE-155 - library updates.md`'s
subtask 5. The probe asks VMS (V7.1, the author's simh VAX) what
LIBRARIAN, LINK, and LIBRARY/LIST do with a library that another process
has open. VMS 7.1's LBR$OPEN is known to wait up to 120 seconds for
another process's hold (`testdata/help90`'s LBR90X, X13 and X14). What
isn't known is whether LIBRARIAN, which opens libraries with the same
routines, waits as long, and what it says when it gives up. Also
unknown: what a Ctrl/Y does to its wait, whether a reader (LINK,
LIBRARY/LIST) waits, and whether an RMS open with no sharing makes
LIBRARIAN wait. govax's answers to these are its own until this probe's
log settles them. The log records, byte for byte, what VMS sends the
console.

The VAX permits one login, so the second process is a subprocess:
`SPAWN/NOWAIT` runs the holder, LBR155H, which opens a library with the
LBR$ routines and keeps it open while the foreground runs a command
against the library. VMS arbitrates file sharing between processes, so
a subprocess is another opener as much as another user's job would be.

| File | What it holds |
| ---- | ------------- |
| `l155.com` | The VMS side's setup: the directory `SYS$SYSDEVICE:[L155]`, the holder assembled and linked, `L155.TLB` (text, module ONE), `L155O.OLB` (object, module SUB155), and the symbol `HOLD` |
| `lbr155h.mar` | The holder: `HOLD Mnnnn name` opens library `name` to update (M = `U`) or to read (`R`), holds it `nnnn` seconds, and closes it, writing LBR$OPEN's and LBR$CLOSE's statuses and the times |
| `sub155.mar`, `main155.mar` | A module for the object library, and a program H05 links against it |
| `h07.com` | H07's holder: DCL's `OPEN/READ/WRITE` of `L155.TLB` for 30 seconds |
| `one.txt` to `four.txt` | Text modules to insert |
| `lbr155.script` | The cases, typed by Phase 143's driver, `testdata/tt143/ttprobe.py` |
| `exchange.cmd` | The govax console script that builds the exchange volume |
| `vax/lbr155.raw` | VMS's bytes, once the probe is run |

## What the cases ask

Each case spawns a holder, waits three seconds for it to open the
library, and runs one command in the foreground. `TS` writes the time
and `$STATUS` before and after the command, so the log shows how long it
waited and how it ended. The holder's own log, typed at the end of the
case, shows when it opened and closed the library.

| Case | Holder | Foreground | Asks |
| ---- | ------ | ---------- | ---- |
| H01 | update, 20 s | `LIBRARY/TEXT/INSERT L155 TWO.TXT` | Does LIBRARIAN wait for the hold to go, and then insert? |
| H02 | update, 30 min | `LIBRARY/TEXT/INSERT L155 THREE.TXT` | How long does LIBRARIAN wait before it gives up, and with what message and `$STATUS`? |
| H03 | (H02's) | the same, Ctrl/Y after 10 s, `CONTINUE`, Ctrl/Y, `EXIT` | What Ctrl/Y does to the wait; does CONTINUE resume it; `$STATUS` after EXIT |
| H04 | (H02's) | `LIBRARY/TEXT/LIST L155` | Does a reader wait for an update hold? |
| H05 | update, 30 min, on `L155O.OLB` | `LINK MAIN155,L155O/LIBRARY` | Does LINK wait for a library being updated, and its message if it gives up? |
| H06 | read, 30 min | `LIBRARY/TEXT/LIST`, then `/INSERT ... FOUR.TXT` | Does a reader share a read hold at once; does an updater wait for it? |
| H07 | DCL `OPEN/READ/WRITE`, 30 s | `LIBRARY/TEXT/INSERT L155 FOUR.TXT` | Does LIBRARIAN wait for an RMS open with no sharing, or fail at once? |
| Z99 | none | `LIBRARY/TEXT/LIST/HISTORY`, `SHOW PROCESS/SUBPROCESSES` | Which inserts were made; no holder left |

H02 to H04 share one holder, which H04 stops; H05 and H06 stop theirs.
A command given up on is allowed 400 seconds.

## Running it

On the Mac, from the repository root:

1. Build the exchange volume:

        rm -f testdata/disks/lbr155-exchange.dsk
        go run ./cmd/govax --profile tbprobe --system-file none console < testdata/lbr155/exchange.cmd

   It writes `testdata/disks/lbr155-exchange.dsk` (local only,
   gitignored).

2. Start simh behind the driver, with this probe's script and log:

        python3 testdata/tt143/ttprobe.py --script testdata/lbr155/lbr155.script --log testdata/lbr155/vax/lbr155.raw -- vax <your simh .ini>

   Until you press `Ctrl+\`, the driver passes everything through. At
   `sim>`, before booting, attach the exchange volume to a free RQ unit:

        sim> attach rq1 testdata/disks/lbr155-exchange.dsk

   L155.COM copies from `DUA1:`; if you attach another unit, change
   `DUA1:` in its COPY line.

3. Boot, log in at the console (any account that may create
   `SYS$SYSDEVICE:[L155]`; SYSTEM will do), and set up:

        $ MOUNT DUA1: LBR155
        $ @DUA1:[000000]L155

   L155.COM ends with the two libraries' listings and SHOW TIME, at a
   `$ ` prompt, the default `SYS$SYSDEVICE:[L155]`. Expect
   `%DELETE-W-SEARCHFAIL` the first time (nothing to delete).

4. Press `Ctrl+\`. The script runs on its own: between ten and twenty
   minutes, depending on how long VMS's commands wait. Don't type
   meanwhile: your keys are dropped (`Ctrl+\` stops the script). It
   ends with `#### END`.

   If a case waits for something that doesn't come, the driver writes
   `#### STOPPED in id` and your keys go through again. Put things
   right by hand: `STOP L155H2` (or `L155H5`, `L155H6`) ends a holder,
   and `SHOW PROCESS/SUBPROCESSES` lists them. Then press `Ctrl+\` to go
   on with the next case, or give `--start id` before the `--` to begin
   at one. A case's holder must not be left running into the next.

5. Remove what is left:

        $ STOP L155H2
        $ STOP L155H5
        $ STOP L155H6
        $ SET DEFAULT SYS$LOGIN
        $ DELETE SYS$SYSDEVICE:[L155]*.*;*
        $ SET SECURITY/PROTECTION=(O:RWED) SYS$SYSDEVICE:[000000]L155.DIR
        $ DELETE SYS$SYSDEVICE:[000000]L155.DIR;
        $ DISMOUNT DUA1:

   (`%SYSTEM-W-NONEXPR` for a holder already gone.) Copy
   `testdata/lbr155/vax/lbr155.raw` back with the repository.

## What VMS did

The author ran the probe on 2026-12-08 (`vax/lbr155.raw`). LIBRARIAN
waited for an update hold and then inserted (H01), and gave up after about
two minutes with `%LIBRAR-F-OPENIN` (the library named without its
version) over `-RMS-E-FLK`, `$STATUS` %X1086109C (H02). A Ctrl/Y paused
its wait at DCL's prompt, and CONTINUE resumed it (H03); the Ctrl/Y also
deleted the holder, a `SPAWN/NOWAIT` with no /INPUT, which shares the
terminal, so H04's LIBRARY/LIST found no holder. LINK waited for an object
library held to update and gave up as LIBRARIAN does, `%LINK-F-OPENIN`
with the version, %X1064109C (H05). A read hold let LIBRARY/LIST go at
once and made an insert wait, its OPENIN naming the version (H06).
LIBRARIAN waited for DCL's OPEN/READ/WRITE (H07). LIBRARY/LIST/HISTORY
listed the history's lines in place of the modules (Z99).

Before the probe, govax's readers didn't wait, a Ctrl/Y ended LIBRARY's
wait, and its `$STATUS` was RMS$_FLK. The phase doc's subtask 6 made
govax do as VMS did.

## The oracle test

`internal/multitest`'s `TestLbr155Oracle` types `lbr155.script` at a
multiuser govax's console and holds what govax sends to the log, one
SEND at a time, with the times masked. It shortens the waits so that the
replay takes seconds: the commands' two minutes are three seconds
(`dclcmd.SetLibraryWait`), H01's holder holds two seconds, the WAITs are
fractions of a second, and H07.COM waits 1.5 seconds; each is masked back
to VMS's text. Its differences, each with its reason, are
`lbr155Differences`.
