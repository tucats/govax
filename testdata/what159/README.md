# The Phase 159 probe: images of commands, privileged images, and WHAT's items

These fixtures are `docs/planning/PHASE-159 - WHAT utility.md`'s subtask
2. They ask VMS (V7.1, the author's simh VAX) three things the survey
couldn't settle from the manuals or earlier probes:

- **A. The image each command runs** (D.7, Question 10). While govax
  does a command in Go, JPI$_IMAGNAME is to name the image VMS would
  run. Most of VMS's images are named for their verbs, but not all
  (PLI's is PLIG). W159W, a subprocess, asks for its owner's IMAGNAME as
  fast as it can while WHAT159.COM runs each command three times, with
  the job logical name WHAT159_CMD naming the command (by govax's
  grammar's name for its syntax: `SHOW_SYSTEM`, `CREATE_FDL`, ...). Each
  change of the pair is a line of `W159W.OUT`:

      SHOW_SYSTEM | (none)
      SHOW_SYSTEM | DUA0:[SYS0.SYSCOMMON.][SYSEXE]SHOW.EXE;1

  "(none)" is an empty IMAGNAME. A command DCL does itself shows only
  "(none)"; the first commands (ASSIGN to RECALL) are such controls, as
  govax has them. The full specification also shows the form govax's
  pseudo-image name should copy (device, root, version).
- **B. An image installed with privileges, and its shareable image**
  (Question 7). W159P, linked against W159S, is run uninstalled, then
  installed /PRIVILEGED=WORLD with W159S uninstalled and installed, W159S
  found by a supervisor-mode logical name, an executive-mode one, or
  both; then installed without privileges. The process has given up
  GROUP and WORLD, so W159P's `seen` and `refused` show whether the
  image's WORLD is in effect (TESTER's batch job is in another group).
  Each case is a `#### Bnn` line, W159P's line or VMS's message, and
  `$STATUS`.
- **C. WHAT's items for every process** (D.3 to D.5). W159J lists what a
  wildcard $GETJPI gives for each process: PID, process name, USERNAME,
  TERMINAL, MODE, JOBTYPE, MASTER_PID, OWNER, UIC, CPUTIM, LOGINTIM,
  IMAGNAME, with a batch job of TESTER's (running W159H, with a
  subprocess at DCL) and a subprocess of the login's at DCL. Its heading
  has LIB$GET_HOSTNAME's status (Phase 158's V.15 says LIB$_NOHOSNAM)
  and SYI$_NODENAME.

| File | What it holds |
| ---- | ------------- |
| `what159.com` | The VMS side: makes `SYS$SYSDEVICE:[W159]`, builds the programs, makes the files the commands work on, runs parts A, B, and C, puts everything back, types `W159W.OUT`, and copies it to the exchange volume |
| `w159w.mar` | W159W, part A's watcher |
| `w159p.mar`, `w159p.opt` | W159P, part B's image: W159S's value, JPI$_CURPRIV and IMAGPRIV, and how many processes a wildcard $GETJPI shows and refuses |
| `w159s.mar`, `w159s.opt` | W159S, the shareable image W159P calls |
| `w159j.mar` | W159J, part C's lister |
| `w159h.mar` | W159H, which hibernates four minutes: the batch job's image |
| `w159b.com` | The batch job, submitted as TESTER: a subprocess at DCL, then W159H |
| `what159.script` | The session, typed by Phase 143's driver, `testdata/tt143/ttprobe.py` |
| `exchange.cmd` | The govax console script that builds the exchange volume |
| `extract.cmd` | The govax console script that copies `W159W.OUT` back after the run |
| `vax/what159.raw` | VMS's bytes, the log of the run (parts B and C, and the commands' own output) |
| `vax/w159w-vax.txt` | `W159W.OUT` from the exchange volume |

Every program was assembled, linked, and run on govax before the VMS run
(2026-12-09), W159W watching a DIRECTORY and a RUN. On govax W159W saw
no image for the RUN: an image's whole run there fits in one quantum,
with no disk waits. VMS's activator waits for the disk, which lets W159W
in; running each command three times makes a miss of one run harmless.

## What the run changes on the VAX

`SYS$SYSDEVICE:[W159]` and its files. Everything else is put back: the
queue `W159_Q` (made and deleted, with its jobs), the characteristic
`W159_C`, the known files W159P, W159S, and X, the logical names, the
verb W159VERB, and the process's GROUP and WORLD privileges. Two things
last as long as the login: `SET PROTECTION/DEFAULT` (part A's last
command, to S:RWED,O:RWED,G:RE,W:RE) and `SET CONTROL=T`. `REQUEST`
sends one message, `W159PROBE`, to the operator (it shows at the
console). The batch job runs as TESTER ([200,201]) and logs nothing.

## Running it

On the Mac, from the repository root:

1. Build the exchange volume:

        rm -f testdata/disks/what159-exchange.dsk
        go run ./cmd/govax --profile tbprobe --system-file none console < testdata/what159/exchange.cmd

   It writes `testdata/disks/what159-exchange.dsk` (local only,
   gitignored).

2. Start simh behind the driver, with this probe's script and log:

        python3 testdata/tt143/ttprobe.py --script testdata/what159/what159.script --log testdata/what159/vax/what159.raw -- vax <your simh .ini>

   Until you press `Ctrl+\`, the driver passes everything through. At
   `sim>`, before booting, attach the exchange volume to a free RQ unit:

        sim> attach rq1 testdata/disks/what159-exchange.dsk

   The script says `DUA1:`. If you attach another unit, change `DUA1:`
   in `what159.script`.

3. Boot, log in as SYSTEM at the console, and mount the volume:

        $ MOUNT DUA1: WHAT159

4. Press `Ctrl+\`. The script runs `@DUA1:[000000]WHAT159` and waits up
   to an hour for its last line, `W159DONE`. Part A takes longest: about
   ninety commands, three times each, with W159W using the CPU beside
   them. When it ends, log out and stop simh as usual.

   If a command hangs (EDIT/TPU, EDIT/EDT, and SYNCHRONIZE are the ones
   most likely to), press `Ctrl+\` to stop the script, then Ctrl/C or
   Ctrl/Y, and `@DUA1:[000000]WHAT159` again after removing that
   command's line, or note it and go on with CONTINUE.

5. Copy W159W's output off the exchange volume:

        go run ./cmd/govax --profile tbprobe --system-file none console < testdata/what159/extract.cmd

## What round 1 showed (2026-12-09)

Part A ran in full. W159W saw an image for every command VMS runs as one,
in most cases on all three runs (`vax/w159w-vax.txt`; the phase doc's
V.1 to V.4 give the table). FORTRAN and PLI aren't installed on the simh
VAX (DCL-W-IVVERB), and SHOW VERSION is govax's own (DCL-W-IVKEYW). SET
ENTRY and DELETE/ENTRY never ran: SUBMIT's `$ENTRY` was local to TRY's
level, so they were DCL-W-INSFPRM.

Parts B and C didn't ask what they meant to:

- VMS's INSTALL refused W159P /PRIVILEGED: `%INSTALL-E-IMGTRACED,
  /TRACEBACK image cannot be a privileged, execute_only, or resident
  image`. Every part B case ran W159P uninstalled. (B07's, installed
  /OPEN without privileges, ran.)
- `SET SECURITY/PROTECTION=(W:RE) *.EXE,W159B.COM` was DCL-W-NOLIST: 7.1's
  SET SECURITY takes one file. W159B.COM stayed unreadable to TESTER, and
  the batch job's login failed (an audit alarm, `%RMS-E-PRV`), so part C
  listed no batch job.

## Round 2

Round 2 (`what159b.com`) asks again what round 1 couldn't: part B with
W159P and W159S linked /NOTRACEBACK, and a case B08 (W159S installed but
named by no logical name); part C with each file's protection set by
itself; and SET ENTRY, SHOW ENTRY, SYNCHRONIZE, and DELETE/ENTRY under
W159W, with the entry kept at the procedure's own level. It reuses
`SYS$SYSDEVICE:[W159]` (W159B.COM names it), clearing it first, and puts
everything back as round 1 did. W159W's output, `W159W2.OUT`, is typed
into the log, so nothing needs copying back.

| File | What it holds |
| ---- | ------------- |
| `what159b.com` | Round 2's VMS side |
| `what159b.script` | Round 2's session for `ttprobe.py` |
| `exchangeb.cmd` | The govax console script that builds round 2's exchange volume |
| `vax/what159b.raw` | VMS's bytes, the log of round 2's run |

As round 1:

1. Build the exchange volume:

        rm -f testdata/disks/what159b-exchange.dsk
        go run ./cmd/govax --profile tbprobe --system-file none console < testdata/what159/exchangeb.cmd

2. Start simh behind the driver:

        python3 testdata/tt143/ttprobe.py --script testdata/what159/what159b.script --log testdata/what159/vax/what159b.raw -- vax <your simh .ini>

   and at `sim>`, `attach rq1 testdata/disks/what159b-exchange.dsk`.

3. Boot, log in as SYSTEM at the console, `MOUNT DUA1: WHAT159B`, and
   press `Ctrl+\`. It takes a few minutes.

## What round 2 showed (2026-12-09)

Everything round 1 missed (`vax/what159b.raw`; the phase doc's V.8 to
V.11):

- SET ENTRY, SHOW ENTRY, DELETE/ENTRY, and SYNCHRONIZE run QUEMAN.
- W159P installed /PRIVILEGED=WORLD runs only when W159S is installed
  *and* found by an executive-mode logical name or as SYS$SHARE's file.
  A supervisor-mode name is ignored (IMAGEFNF for
  `SYS$SHARE:W159S.EXE`); an executive-mode name to an uninstalled W159S
  is `-SYSTEM-F-PRIVINSTALL`. Installed without privileges, W159P runs
  with W159S uninstalled.
- TESTER's batch job ran: MODE 2, TERMINAL "", and its subprocess MODE 2
  too.

## Round 3: WHAT on VMS

Round 3 (`what159c.com`) is the phase's subtask 6: WHAT.EXE and
PLIGRTL.EXE, as govax built them, put on the VAX as
`SYS$EXAMPLES:WHAT.TXT`'s "WHAT on VMS" says (WHAT.EXE in
`SYS$COMMON:[SYSEXE]`, PLIGRTL.EXE in `SYS$COMMON:[SYSLIB]`), and run:

- **A01** whether VMS activates them at all (`WHAT/BATCH`, nothing
  installed). VMS 7.1's own LINK records LIBRTL as LEQUAL 1,14 and MTHRTL
  as 129,32781 (`testdata/cli142/vax`'s maps), as govax's images do, so
  they should. If they don't, the procedure builds both on the VAX
  instead, as `testdata/pli137` built PLIGRTL: PLIGRTL from its MACRO
  sources, WHAT from `WHAT.MAR` (govax's compiler's output for
  WHAT.PLI), linked /NOTRACEBACK with `w159c.opt`; then A01 again and the
  rest with those. `#### images built by govax` (or `VMS`), last, says
  which.
- **B01, B02** WHAT not installed, the process without GROUP and WORLD:
  SYSTEM's own processes only (the login and its two subprocesses; VMS's
  servers are SYSTEM's too, but mode OTHER).
- **C01 to C11** PLIGRTL installed /OPEN/SHARED/HEADER_RESIDENT and WHAT
  /PRIVILEGED=(WORLD), the process still without GROUP and WORLD: WHAT
  sees TESTER's batch job (running W159CH) and its subprocess too, under
  each qualifier and sort order; then DCL's refusals (CONFLICT, NOTNEG,
  MAXPARM). `INSTALL LIST/FULL` shows both entries.

The login has two subprocesses, `W159C_SUB` at DCL and `W159C_IMG`
running W159CH (ten minutes' hibernation, round 2's W159H made longer);
TESTER's job, `w159cb.com`, a subprocess at DCL, then W159CH.

| File | What it holds |
| ---- | ------------- |
| `what159c.com` | Round 3's VMS side |
| `w159cb.com` | The batch job, submitted as TESTER |
| `w159ch.mar` | W159CH, which hibernates ten minutes |
| `w159c.opt` | The fallback's options: WHAT linked against SYS$SHARE:PLIGRTL |
| `what159c.script` | Round 3's session for `ttprobe.py` |
| `exchangec.cmd` | The govax console script that builds round 3's exchange volume: the above, WHAT.CLD, WHAT.PLI, the two images, and in `[MAR]` PLIGRTL's sources and options and WHAT.MAR |
| `vax/what159c.raw` | VMS's bytes, the log of round 3's run |

The procedure was run on govax first, as a multiuser system booted from
its system volume with TESTER's account, both ways: as written, and
forced down the fallback (2026-12-09). Both ran to `W159CDONE`.

### What round 3 showed (2026-12-09)

- **govax's WHAT.EXE doesn't run on VMS.** ANALYZE/IMAGE found no error
  in either image, and VMS activated both, but A01 stopped at once:

        %PLI-F-ERROR, PL/I ERROR condition.
        -PLI-W-VAXCOND, User defined condition, 00000434.
        %SYSTEM-F-OPCCUS, opcode reserved to customer fault at PC=000021DD, PSL=03C00000

  PC 21DD is in WHAT.EXE's own code: the stub of govax's CLI$PRESENT
  (`MOVL #900,R0`, then XFC), which govax's LINK puts in every image that
  calls a CLI$ routine (Phase 142's Decision 6; DEVIATIONS.md's Phase 142
  entry). The fallback ran: PLIGRTL from its MACRO sources and WHAT from
  `WHAT.MAR`, both with VMS's MACRO and LINK, which assembled and linked
  them with no message, and those ran. govax's PLIGRTL.EXE has no such
  stub, but the run never tried it with a WHAT built on VMS, so whether
  it runs unchanged is still open. WHAT.TXT's "WHAT on VMS" now builds
  both on the VAX.
- **WHAT's form is VMS's.** Every WHAT line from B01 to C08 reads as
  govax's: the heading (" 9-DEC-2026", the day in two places, from
  $ASCTIM), the columns, the mark, the terminal of a subprocess (its
  master's) and of a batch job (BATCH), `(DCL)` for a process at DCL,
  the orders, "No processes selected", "showing 1 user", and $STATUS 1.
  Not installed and without GROUP and WORLD, WHAT showed SYSTEM's three
  processes only (B01); installed with WORLD, TESTER's two as well (C01).
  DCL's refusals (C09 to C11) and their statuses are govax's too.
- **SHOW QUEUE/FULL** wrote the day in two places
  (`Submitted  9-DEC-2026`, two blanks), where govax wrote one; and named the job's
  file by its device, `_SIMVAX$DUA0:[W159C]W159CB.COM;1`, though it was
  submitted through SYS$SYSDEVICE, a concealed name, which govax kept.
  Both fixed: the queue's times are $ASCTIM's, and SUBMIT records a file
  as NAM$V_NOCONCEAL names it.
- **INSTALL LIST/FULL** left "Current / Maximum shared" out for WHAT,
  which wasn't installed /OPEN, and for PLIGRTL, a shareable image
  installed /SHARED, showed the column `Lnkbl` (after Prot's) and
  "Global section count = 3", its three shareable sections. govax
  showed the line for every entry and neither of the others. All three
  fixed.
- **Not a difference:** VMS's LINK echoes an options file's lines under
  SET VERIFY, as govax's does. ANALYZE/IMAGE names the file through
  SYS$COMMON on VMS and through SYS$SYSROOT on govax, whose system has one
  root (Phase 91's Decision 1). The CPU times differ, as they always do
  (DEVIATIONS.md's Phase 140 entry).

### What round 3 changes on the VAX

`SYS$SYSDEVICE:[W159C]` and its files stay (and `[W159C.MAR]`, if the
fallback ran). Everything else is put back: the two images deleted from
`SYS$COMMON`, both known file entries removed, the queue `W159C_Q` and
its job deleted, the subprocesses stopped, GROUP and WORLD given back. A
process logical name PLIGRTL, if the login has one, is deassigned
(`SHOW LOGICAL/FULL PLIGRTL` first records any). The verb WHAT stays in
the login's command table until logout. If `SYS$SYSTEM:WHAT.EXE` or
`SYS$SHARE:PLIGRTL.EXE` is already there, the procedure does nothing.

### Running round 3

As round 2:

1. Build the exchange volume:

        rm -f testdata/disks/what159c-exchange.dsk
        go run ./cmd/govax --profile tbprobe --system-file none console < testdata/what159/exchangec.cmd

2. Start simh behind the driver:

        python3 testdata/tt143/ttprobe.py --script testdata/what159/what159c.script --log testdata/what159/vax/what159c.raw -- vax <your simh .ini>

   and at `sim>`, `attach rq1 testdata/disks/what159c-exchange.dsk`.

3. Boot, log in as SYSTEM at the console, `MOUNT DUA1: WHAT159C`, and
   press `Ctrl+\`. It takes a few minutes; longer if the fallback
   builds PLIGRTL.

## The oracle tests

- `internal/dclshell`'s `TestWhat159ImageTableOracle` (part A): for each
  command both rounds ran, the image VMS ran (from `vax/w159w-vax.txt`
  and the `W159W2.OUT` typed into `vax/what159b.raw`), or none, against
  govax's table of pseudo-image names and its DCL's own commands.
- `internal/dclshell`'s `TestWhat159PrivilegedImageOracle` (part B):
  round 2's cases B01 to B08 replayed on govax from the log's own
  commands, line for line, with the disk's names and W159P's process
  counts evened out.
- `internal/multitest`'s `TestWhat159ProcessItemsOracle` (part C): the
  login at OPA0, a subprocess, and TESTER's batch job with its
  subprocess, and W159J's heading and lines for those four processes,
  with times, CPU times, PIDs, and the job's number evened out.
- `internal/multitest`'s `TestWhat159OnVMSOracle` (round 3): the
  procedure itself, on a multiuser govax booted from its system volume,
  DUA1 holding what the exchange volume held; every line from its
  `PROCESSES` label to its `PUT_BACK` label against `vax/what159c.raw`
  (SHOW QUEUE/FULL, WHAT under each qualifier, INSTALL LIST/FULL, DCL's
  refusals), with the times, WHAT's CPU times and durations, the PIDs
  (named by the process each line shows), the day, the disk's name, and
  INSTALL LIST's headings evened out.
