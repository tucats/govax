# The Phase 161 probe: printing

These fixtures are `docs/planning/PHASE-161 - print queues.md`'s subtask
2 (Part D). They record what VMS (the author's simh VAX) does with a line
printer, forms, printer queues, PRINT, print jobs, a batch job's log, and
generic queues, and, byte for byte, what its print symbiont sends the
printer: simh's line printer writes everything it is sent to a host file.

`gen.go` writes every file here but this README; change it, not them, and
run it again from the repository root:

    go run testdata/prt161/gen.go

| File | What it holds |
| ---- | ------------- |
| `prt161.com` | The cases, in sections, each run as `@PRT161 section`: SETUP, DEVICE, FORMS, QUEUES, JOBS, FORMAT, FLAGS, OPTIONS, CONTROL, LOGS, GENERIC, SERVICES, END |
| `prt161z.com` | Removes everything the probe makes; SETUP runs it first and END last, and it may be run by hand |
| `prt161j.com` | The batch job whose log the LOGS cases print (with P1 `FAIL` it ends with an error) |
| `prt161o.com` | Its output, `@PRT161O/OUTPUT=...`, is the VFC file the cases print |
| `prt161q.mar` | `$SNDJBCW` and `$GETQUIW` on printer queues, print jobs, their files, and forms: R0, the IOSB, and every output item's bytes |
| `prt161.script` | The sections, typed by Phase 143's driver, `testdata/tt143/ttprobe.py` |
| `exchange.cmd` | The govax console script that builds the exchange volume |
| `vax/prt161.raw` | The terminal's bytes, the run's log (once run) |
| `vax/prt161.lpt` | The printer's bytes (once run) |

## How the output divides

Every printing case first prints a one-line marker job, `#### CASE id`,
with no flag pages and no form feed, and waits until it has printed; then
the case's job, again waiting until it has printed. So `vax/prt161.lpt`
divides at each `#### CASE` line, and the bytes between two markers are
one case's job (and, where a queue's `/SEPARATE` asks for them, its
separation pages, which a marker gets too). The cases in the DEVICE
section write the printer directly, with no queue, and have no markers;
they come first, in order: D04 to D14.

In the terminal log, each case begins with a line `== id title`, and
each section ends with the line `ENDMARK section`. The procedure runs
with verify on, so each command is shown before its output.

## The files the cases print

SETUP makes them in `PRT161$DISK:[PRT161SCR]` with DCL, so their record
formats are VMS's own; DIRECTORY/FULL and DUMP/RECORD show them in the
log.

| File | What it holds |
| ---- | ------------- |
| `PRT161P.TXT` | 150 numbered lines in mixed case: three pages of 66 (made by OPEN/WRITE) |
| `PRT161PC.TXT`, `PRT161PL.TXT` | The same, converted to variable length with carriage return, and to Stream_LF |
| `PRT161S.TXT`, `PRT161S2.TXT` | Three lines each |
| `PRT161L.LIS` | Two lines, for PRINT's default file type |
| `PRT161W.TXT` | Lines of 80, 132, 133, 200, and 255 characters |
| `PRT161FF.TXT`, `PRT161FC.TXT` | Form feeds at a line's start, alone, and in its middle; a tab; leading and trailing spaces; an escape sequence; a carriage return; an empty line (and the same converted) |
| `PRT161F.DAT` | FORTRAN carriage control: blank, 0, 1, +, $, an unknown character, an empty record |
| `PRT161V.LIS` | DCL's own output file, from `@PRT161O/OUTPUT=` |
| `PRT161B.TXT` | 3000 lines, for the cases that end a job while it prints |

## What the run changes on the VAX

Everything is put back by the END section (PRT161Z.COM):

- Queues `PRT161_A` (on LPA0:), `PRT161_B` to `PRT161_J`, `PRT161_Q*`,
  and the batch queue `PRT161_X`; forms `PRT161_F`, `PRT161_T`,
  `PRT161_N` (and the services' `PRT161_QF`); the characteristic
  `PRT161_C` (number 101).
- **SYS$PRINT**, made on LPA0: for the LOGS section only if the VAX has
  no SYS$PRINT queue, and deleted at its end. If the VAX has one, the
  cases whose log would go to it are passed over, and the probe never
  shows, waits on, or empties its jobs.
- LPA0:'s page length and width (D12 changes them; they are put back at
  once, and again by PRT161Z), and its spooling (Q24 sets it to
  `PRT161_A` for one COPY, then `/NOSPOOLED`).
- System logical names `PRT161$DISK`, `PRT161$PRINTER` (the page length
  and width as found), `PRT161$HADPRINT`, and, while it exists,
  `PRT161$MADE_SYSPRINT`.
- Some jobs run or are queued as TESTER (`/USER=TESTER`); if the VAX has
  no TESTER, those cases fail and the rest go on.
- In SYS$LOGIN: a batch log or two (L07's default log is printed and
  deleted unless the run stops early).

## Running it

On the Mac, from the repository root:

1. Build the exchange volume:

        rm -f testdata/disks/prt161-exchange.dsk
        go run ./cmd/govax --profile tbprobe --system-file none console < testdata/prt161/exchange.cmd

   It writes `testdata/disks/prt161-exchange.dsk` (local only, gitignored).

2. Make the output directory, then start simh as you always do, but behind
   the driver, with this probe's script and log, in the same Terminal
   window:

        mkdir -p testdata/prt161/vax
        python3 testdata/tt143/ttprobe.py --script testdata/prt161/prt161.script --log testdata/prt161/vax/prt161.raw -- vax <your simh .ini>

   Until you press `Ctrl+\`, the driver passes everything through. At
   `sim>`, **before booting**, attach the exchange volume to a free RQ
   unit and the line printer to a new host file:

        sim> show lpt
        sim> attach rq1 testdata/disks/prt161-exchange.dsk
        sim> attach -n lpt testdata/prt161/vax/prt161.lpt

   If `show lpt` says the printer is disabled, `set lpt enabled` first
   (before booting, so VMS finds LPA0: when it configures its devices).
   `-n` makes a new, empty file. The script says `DUA1:`; if you attach
   the volume to another unit, change `DUA1` in `prt161.script` (or run
   `gen.go` after changing it there).

3. Boot, log in as SYSTEM at the console, and check:

        $ SHOW DEVICE LP
        $ SHOW QUEUE/MANAGER
        $ SHOW QUEUE/ALL

   LPA0: must be there and online, and the queue manager running
   (`START/QUEUE/MANAGER` if it isn't). If one of the VAX's own queues is
   started on LPA0:, stop it (`STOP/QUEUE/NEXT name`) and start it again
   after the run. Then:

        $ MOUNT/SYSTEM DUA1: PRT161

4. Press `Ctrl+\`. The script types each section and waits for its end;
   don't type meanwhile (your keys are dropped; `Ctrl+\` stops the
   script). It ends with `#### END`. The whole run should take well
   under an hour; FORMAT, FLAGS, OPTIONS, and CONTROL take the longest,
   each job waiting for the printer.

   If SETUP finds something wrong, it says `PRT161 SETUP FAILED` and
   why, the script stops (`#### STOPPED`), and your keys go through
   again: put it right, and press `Ctrl+\` to go on, or begin again with
   `--start S` before the `--`. Any section can be run again by itself
   (`--start id`, the CASE ids in `prt161.script`); SETUP must have run
   first in the same login. If a run stops partway and you won't go on,
   `@PRT161$DISK:[000000]PRT161Z` removes what it made.

5. Leave as you always do (`DISMOUNT DUA1:`, LOGOUT, then shut down or
   stop simh), restarting any queue you stopped in step 3. The driver
   ends when simh does. `detach lpt` (or simh's exit) closes the printer
   file.

The run's results are `testdata/prt161/vax/prt161.raw` and
`testdata/prt161/vax/prt161.lpt`. Each run of the driver is added to the
raw log's end (each starts with a `#### START` line); delete it first
for a clean run. Nothing either file holds comes from VMS's files: it is
what the terminal and the printer were sent, the probe's own text, and
VMS's messages and page layouts.

## The rehearsal

The procedures were rehearsed on govax (2026-12-09) with a scratch copy
of the exchange volume, LPA0:'s check removed: SETUP makes every file
(govax's OPEN/WRITE makes VFC files, which is why SETUP also converts
the plain and form-feed files to variable length and Stream_LF), and
JOBS, SERVICES, and END run to their ends, their printing commands
refused, as govax has none yet. `prt161q.mar` assembles with govax's
MACRO with no undefined symbol but the four routines it calls.

## The run (2026-12-09)

The author ran the probe on the simh VAX (VMS V7.1, node SIMVAX) on
2026-12-09. The first try filled the VAX's system disk; after space was
freed, the whole probe ran again from the start, and the files here are
that one clean run (`#### START 2026-12-09 17:29:14` to `#### END`).
What it showed is the phase doc's A.4, which also lists what it left
open: 2 KB of terminal output lost in FORMS (F17 to F19), and five flaws
of the probe's own (Q13's continuation lines, PRT161F.DAT's blank
FORTRAN controls, the CONTROL jobs that printed before they could be
stopped, J25's syntax, and the file items' search context). `gen.go`
still has those flaws; a second run is the phase doc's second review,
question 1.

To read `prt161.lpt`, divide it at each `#### CASE` line (the text before
the first is SETUP's and DEVICE's direct writes). Each case's bytes begin
with the form feed that ends its marker job, and where a queue's
`/SEPARATE` asks for them, they hold the next marker's flag page and the
marker's own trailer page too.

## The oracle tests

None yet: the phase's subtasks 6 to 15 hold govax to this probe's
output, each its own part (the device, forms, queues, PRINT, the
symbiont's bytes, the logs, the services).
