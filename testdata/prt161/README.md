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
| `prt161.com` | The cases, in sections, each run as `@PRT161 section`: SETUP, DEVICE, FORMS, QUEUES, JOBS, FORMAT, FLAGS, OPTIONS, CONTROL, LOGS, GENERIC, SERVICES, MORE (the second run's), END |
| `prt161z.com` | Removes everything the probe makes; SETUP runs it first and END last, and it may be run by hand |
| `prt161j.com` | The batch job whose log the LOGS cases print (with P1 `FAIL` it ends with an error) |
| `prt161o.com` | Its output, `@PRT161O/OUTPUT=...`, is the VFC file the cases print |
| `prt161w.com` | The batch job MORE runs as TESTER: a direct write to LPA0: while a queue holds it |
| `prt161q.mar` | `$SNDJBCW` and `$GETQUIW` on printer queues, print jobs, their files, and forms: R0, the IOSB, and every output item's bytes (the first run's SERVICES) |
| `prt161r.mar` | The same, for the second run's MORE: the file items by a wildcard entry and by a queue's jobs, and ALTER_QUEUE's items one at a time |
| `prt161.script` | The first run's sections, typed by Phase 143's driver, `testdata/tt143/ttprobe.py` |
| `prt161b.script` | The second run's: SETUP, MORE, END |
| `prt161c.script` | The third run's: SETUP, DEFS, END |
| `def_lp.mar`, `def_psm.mar`, `def_qman.mar`, `def_smb.mar` | The third run's definition probe: `$LPDEF`, `$PSMMSGDEF`, `$QMANMSGDEF`, and `$SMBMSGDEF` called with `GLOBAL`, so each object's global symbols are the macro's names and values |
| `exchange.cmd` | The govax console script that builds the exchange volume |
| `copyout.cmd` | The govax console script that copies the third run's objects back into `vax/` |
| `decode.go` | Turns `vax/def_*.obj` into `defined.txt`, names and values only (not written by `gen.go`) |
| `vax/prt161.raw`, `vax/prt161.lpt` | The first run's terminal and printer bytes |
| `vax/prt161b.raw`, `vax/prt161b.lpt` | The second run's |
| `vax/prt161c.raw`, `vax/prt161c.lpt`, `vax/def_*.obj`, `defined.txt` | The third run's |

## How the output divides

Every printing case first prints a one-line marker job, `#### CASE id`,
with no flag pages and no form feed, and waits until it has printed; then
the case's job, again waiting until it has printed. So `vax/prt161.lpt`
divides at each `#### CASE` line, and the bytes between two markers are
one case's job (and, where a queue's `/SEPARATE` asks for them, its
separation pages, which a marker gets too). The cases in the DEVICE
section write the printer directly, with no queue, and have no markers;
they come first, in order: D04 to D14. In MORE, a case that writes the
printer directly writes a line `#### DIRECT id` first (M01, M01B, and,
if VMS lets them, M11 and M12).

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
| `PRT161F.DAT` | FORTRAN carriage control: blank, 0, 1, +, $, NUL, an unknown character, each control alone, an empty record (CREATE/FDL, then OPEN/APPEND, so each record's first byte is its control) |
| `PRT161F2.DAT` | The same text CONVERTed to FORTRAN carriage control from variable length with carriage return (the first run's PRT161F.DAT was CONVERTed from DCL's VFC file, and CONVERT gave every record a blank control) |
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
  no TESTER, those cases fail and the rest go on. MORE's M12 is a batch
  job as TESTER, its log in `[PRT161LOG]`.
- MORE makes LPA0: `/LOWERCASE` for its last cases and puts it back
  `/UPPERCASE` (as the first run found it), with the system logical name
  `PRT161$LOWER` defined meanwhile, so PRT161Z puts it back if the run
  stops there.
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

### The second run

The second run (the phase doc's second review, question 1) is SETUP,
MORE, and END, about ten minutes, in a fresh login on the same VAX. Build
the exchange volume again (step 1: it now holds PRT161W.COM and
PRT161R.MAR), then follow steps 2 to 5 with the second script, log, and
printer file:

    python3 testdata/tt143/ttprobe.py --script testdata/prt161/prt161b.script --log testdata/prt161/vax/prt161b.raw -- vax <your simh .ini>

    sim> attach rq1 testdata/disks/prt161-exchange.dsk
    sim> attach -n lpt testdata/prt161/vax/prt161b.lpt

MORE asks again what the first run left open: the FORTRAN file's
controls (COPYed to the printer and printed); F$GETQUI's form items
(F17's, partly lost), and a printer queue with every option (Q13's,
which never ran); `/PARAMETERS` in VMS's syntax (J25's); a job's file
items by F$GETQUI and `$GETQUI` (`prt161r.mar`), and ALTER_QUEUE's items
one at a time; a direct write to LPA0:, while a started queue holds it,
by SYSTEM without SHARE and by TESTER; a job stopped, requeued, deleted,
paused, and changed while it prints (a 3000-line file, 255 copies, each
acted on two seconds in and deleted after, so the printer file grows by
a few megabytes, not the 16 MB a whole job would be); and, with LPA0:
lower case, flag, burst, trailer, and header pages, the error text a
failed job prints, and a `/LOWERCASE` job.

### The third run

The third run (the phase doc's subtask 4) is SETUP, DEFS, and END, a
few minutes, in a fresh login on the same VAX. Build the exchange volume
again (step 1: it now holds the `DEF_*.MAR` files), then follow steps 2
to 5 with the third script, log, and printer file:

    python3 testdata/tt143/ttprobe.py --script testdata/prt161/prt161c.script --log testdata/prt161/vax/prt161c.raw -- vax <your simh .ini>

    sim> attach rq1 testdata/disks/prt161-exchange.dsk
    sim> attach -n lpt testdata/prt161/vax/prt161c.lpt

Then, after simh has stopped, bring the objects back and decode them:

    go run ./cmd/govax --profile tbprobe --system-file none console < testdata/prt161/copyout.cmd
    go run testdata/prt161/decode.go

DEFS asks for what the definitions and messages need and neither run
showed: each definition macro's names and values (C01: `$LPDEF`, the
printer's characteristic bits; `$PSMMSGDEF`, whose OPENIN a failed job
ends with; `$QMANMSGDEF`, whose QUENOTSTART OPCOM showed; `$SMBMSGDEF`;
a macro VMS 7.1 doesn't have is an assembly error and no object); each
SET PRINTER characteristic set and put back, with SHOW PRINTER and
DEVDEPEND and DEVDEPEND2 after each (C02; `PRT161$BITS` tells PRT161Z to
put them all back if the run stops there); the condition vector
`F$GETQUI` gives for a job whose file was deleted before it printed
(C03); and whether a printed `/DELETE` file is there while its job is
retained, and after DELETE/ENTRY (C04).

## The rehearsal

The procedures were rehearsed on govax (2026-12-09) with a scratch copy
of the exchange volume, LPA0:'s check removed: SETUP makes every file
(govax's OPEN/WRITE makes VFC files, which is why SETUP also converts
the plain and form-feed files to variable length and Stream_LF), and
JOBS, SERVICES, and END run to their ends, their printing commands
refused, as govax has none yet. `prt161q.mar` assembles with govax's
MACRO with no undefined symbol but the four routines it calls.

The second run's SETUP, MORE, and END were rehearsed the same way on
2026-12-09: SETUP's FORTRAN files hold each control as written (DUMP),
MORE runs to its end, its printing and queue commands refused or waiting
out their limits, and `prt161r.mar` assembles, links, and runs, each
service answering govax's NOSUCHQUE or NOTSUPPORTED.

The third run's SETUP, DEFS, and END were rehearsed the same way on
2026-12-09: DEFS runs to its end, the definition macros undefined
(govax's MACRO library has none of them), SET and SHOW PRINTER, the
printer queue, and PRINT refused, as govax has none of them yet.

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
was corrected after the run (Q13's continuations, Q17 without
`/NOLIBRARY`, J25's `/PARAMETERS`, the FORTRAN file, J01A's file items by
a wildcard entry, CONTROL's jobs of 255 copies acted on sooner), so
`prt161.com` is no longer, line for line, the procedure that made
`vax/prt161.raw`: that one is in the commit that added the run
(`198a475d`). The second run, below, asks the questions again.

To read `prt161.lpt`, divide it at each `#### CASE` line (the text before
the first is SETUP's and DEVICE's direct writes). Each case's bytes begin
with the form feed that ends its marker job, and where a queue's
`/SEPARATE` asks for them, they hold the next marker's flag page and the
marker's own trailer page too.

## The second run (2026-12-09)

The author ran SETUP, MORE, and END on the same VAX on 2026-12-09,
18:30 to 18:33 (`#### START 2026-12-09 18:30:23` to `#### END`), kept as
`vax/prt161b.raw` and `vax/prt161b.lpt`. Nothing was lost and every case
ran; what it showed is the phase doc's A.5. Divide `prt161b.lpt` at each
`#### CASE` and `#### DIRECT` line: M01 and M01B are direct writes, the
rest marker jobs. M11's and M12's direct writes were refused, so they
have no line of their own. M20 to M26 are most of the file's 6 MB: each
job printed some 500 KB to 1.7 MB before it was ended.

## The third run (2026-12-09)

The author ran SETUP, DEFS, and END on the same VAX on 2026-12-09, 19:27
to 19:29, kept as `vax/prt161c.raw` and `vax/prt161c.lpt`, then brought
the objects back with `copyout.cmd` and ran `decode.go`. What it showed
is the phase doc's A.6. Only `$LPDEF` assembled: VMS 7.1 has no
`$PSMMSGDEF`, `$QMANMSGDEF`, or `$SMBMSGDEF` (each an unrecognized
statement), so their objects hold no names and `defined.txt` lists
`$LPDEF`'s alone. `prt161c.lpt` holds only C03's and C04's marker jobs
and C04's file.

## The oracle tests

The phase's subtasks 6 to 15 hold govax to this probe's
output, each its own part (the device, forms, queues, PRINT, the
symbiont's bytes, the logs, the services).
The printer's bytes are `internal/symbiont`'s `TestSymbiontFirstRun`
(`prt161.lpt`, P01 to P77) and `TestSymbiontSecondRun` (`prt161b.lpt`,
M13 to M15 and M30 to M38); PRINT's and SET ENTRY's terminal text is
`internal/dclcmd`'s `TestPrintJobsOracle`.
F$GETQUI's items are `TestPrintJobsOracle`'s (J01 to J64),
`TestGetquiFormsOracle` (M02, M03), `TestGetquiPrinterQueueOracle` (Q02,
M07), and `TestGetquiPrintJobOracle` (M08 to M09A); the services'
item sizes `internal/corevms`'s `TestGetquiForms` and
`TestGetquiPrintItems`. `$SNDJBC`'s print job items (services 20 to 39
and the second run's 3 to 9) are `TestSndjbcPrintJobItems`; its generic
queue (services 14, 18, 40, 41) `TestSndjbcGenericQueue`.
The GENERIC section's G01 to G13 are `internal/dclcmd`'s
`TestGenericQueuesOracle`.
The LOGS section's L01 to L11 (and C04's retained `/DELETE` file) are
`internal/dclcmd`'s `TestBatchLogPrinted`, `TestBatchLogPrinter`, and
`TestBatchLogPrints`.
