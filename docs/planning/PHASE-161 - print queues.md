# Phase 161 — print queues

**Status:** planned 2026-12-09, from the author's request and the survey
below, and reviewed the same day ("The review": every recommendation
taken). Subtask 1 (this plan) done 2026-12-09. Subtask 2 (the probe)
written and rehearsed 2026-12-09; waiting on the author's run on the
simh VAX.

The author's request (2026-12-09), in one phase even if it has more
subtasks than usual: support VMS's PRINT command and print queues.

- One or more line printer devices, `LPAn:`. A file sent to one is
  printed on the host by a host command, `vax.printer.<device>.command`,
  in which a `%FILE%` token (in any case) is replaced by the name of
  the file to print. The file is first written to the printer's queue
  directory, `vax.printer.<device>.queue`, named for the queue and the
  file: MYJOB.LOG printed on SYS$PRINT is `SYS_PRINT-MYJOB.LOG` (no
  `$`, which some hosts' shells and file systems mishandle).
- With no `.queue`, the directory is `govax-<device>-queue` in the
  host's temporary directory (`/tmp/govax-lpa0-queue/`,
  `C:\Temp\govax-lpa0-queue\`), made when a file is first queued. With
  no `.command`, it is `lp %FILE%` on macOS and Linux and
  `Get-Content -Path "%FILE%" | Out-Printer` on Windows.
- When the command ends without an error, the file in the queue
  directory is deleted; when it fails, the file stays.
- Print queues bound to printers (SYS$PRINT on LPA0:), and PRINT to a
  queue, the queue manager printing each job with the printer's command
  as VMS's prints them.
- SUBMIT prints a batch job's log on SYS$PRINT (or the queue
  `/PRINTER` names) when there is one, and keeps the log when there
  isn't; `/[NO]PRINTER`, `/[NO]KEEP`, and the rest say what becomes of
  it.
- govax's own PRINT command, eVAX's, goes: every use of it (tests,
  STARTUP.COM) and every mention of it is removed or replaced, so the
  only PRINT is VMS's.

## Goal

A govax with VMS's printing: line printer devices that print on the
host, printer queues on them made and managed by VMS's commands, PRINT
and its qualifiers, print jobs shown, changed, and deleted as batch jobs
are, `$SNDJBC` and `$GETQUI` for printer queues and forms, and a batch
job's log printed after the job, each held to real VMS output from a
probe; and no trace of the old PRINT.

## Part A — the survey (2026-12-09)

### A.1 What VMS has

From the DCL Dictionary (7.3-1; PRINT, INITIALIZE/QUEUE, START/QUEUE,
SET QUEUE, SHOW QUEUE, DEFINE/FORM, SET PRINTER, SHOW PRINTER, SUBMIT),
the System Services manual's `$SNDJBC` and `$GETQUI`, and *VAX/VMS
Internals and Data Structures*.

**Printer devices.** A line printer is device class `DC$_LP`; LP11
(`DT$_LP11`) and LPA11 (`DT$_LPA11`) are the types govax's definitions
already name. SET PRINTER sets its characteristics (`/PAGE`, `/WIDTH`,
`/[NO]LOWERCASE`, `/[NO]CR`, `/[NO]FF`, `/[NO]WRAP`, `/[NO]TRUNCATE`,
...), SHOW PRINTER shows them, SHOW DEVICE lists the device. A program
may write to the device directly; a device set `/SPOOLED` sends such
output to a queue instead.

**Printer queues.** INITIALIZE/QUEUE without `/BATCH` makes an output
(printer) queue; `/ON=device` names its printer, one started queue to a
device. Beyond a batch queue's attributes, a printer queue has
`/DEFAULT=(option,...)` (FEED, FLAG, BURST, TRAILER, FORM=form: what a
job gets unless it says otherwise), `/SEPARATE=(option,...)` (FLAG,
BURST, TRAILER, RESET=module: what every job gets, whatever it says),
`/FORM_MOUNTED`, `/[NO]ENABLE_GENERIC`, `/LIBRARY` (the device control
library), `/PROCESSOR` (the symbiont image, PRTSMB by default),
`/RECORD_BLOCKING`, `/SCHEDULE=[NO]SIZE`, and `/BLOCK_LIMIT`. START/QUEUE
takes `/ALIGN`, `/BACKWARD`, `/FORWARD`, `/TOP_OF_FILE`, `/SEARCH`;
STOP/QUEUE takes `/ABORT` (end the job printing now) and `/REQUEUE`.
SHOW QUEUE shows `Printer queue SYS$PRINT, idle, on NODE::LPA0, mounted
form DEFAULT`. A *generic* queue (`/GENERIC=(queue,...)`) holds jobs
until one of its execution queues can take them.

**Forms.** A form (DEFINE/FORM name number, `/LENGTH`, `/WIDTH`,
`/MARGIN`, `/STOCK`, `/[NO]TRUNCATE`, `/[NO]WRAP`, `/DESCRIPTION`,
`/SETUP`, `/SHEET_FEED`) says a page's size and margins. Form DEFAULT,
number 0, always exists. A job asking for a form not mounted on its
queue waits.

**PRINT.** `PRINT filespec[,...]` queues files as one job, by default on
SYS$PRINT, named for its first file; the default file type is `.LIS`;
a wildcard selects files, and the file selection qualifiers (Phase 139)
apply. It says `Job MYJOB (queue SYS$PRINT, entry 412) started on
SYS$PRINT` (or `pending`, `holding`) and sets `$ENTRY`. It needs R
access to each file and S access to the queue. The file is held by its
file ID, so the version queued is the one printed. Its qualifiers:

| Kind | Qualifiers |
| --- | --- |
| Job | `/AFTER`, `/CHARACTERISTICS`, `/FORM`, `/HOLD`, `/IDENTIFY`, `/JOB_COUNT`, `/NAME`, `/NOTE`, `/NOTIFY`, `/OPERATOR`, `/PARAMETERS`, `/PRIORITY`, `/QUEUE` (`/DEVICE`), `/REMOTE`, `/RESTART` (the default), `/RETAIN`, `/USER` |
| Job's flag pages | `/BURST`, `/FLAG`, `/TRAILER` (each `=ALL` or `=ONE` before the files, or for one file after it) |
| File (positional) | `/COPIES`, `/DELETE`, `/FEED`, `/HEADER`, `/LOWERCASE`, `/PAGES`, `/PASSALL`, `/SETUP`, `/SPACE` |
| Selection | `/BACKUP`, `/BEFORE`, `/BY_OWNER`, `/CONFIRM`, `/CREATED`, `/EXCLUDE`, `/EXPIRED`, `/MODIFIED`, `/SINCE` |

**The symbiont.** A printer queue's jobs are printed by a symbiont
process (PRTSMB), which reads each file, formats it for the form
(carriage control, `/FEED`'s page breaks, `/HEADER`'s page headings,
`/SPACE`'s double spacing, `/PAGES`' range, `/COPIES`), adds the flag,
burst, and trailer pages the job and queue ask for, and writes the
device. A job's `/DELETE` files are deleted after printing.

**A batch job's log.** SUBMIT's `/PRINTER[=queue]` (the default,
SYS$PRINT) prints the log after the job, then deletes it unless `/KEEP`;
`/NOPRINTER` doesn't print it and keeps it unless `/NOKEEP`. With no
SYS$PRINT, the implied `/PRINTER` keeps the log and an explicit one is
`JBC$_NODSTQUE` at SUBMIT (Phase 98's A.4).

**Services.** `$SNDJBC`'s queue functions take a printer queue's items
(`SJC$_DEVICE_NAME`, `SJC$_DEFAULT_FORM_NAME`, `SJC$_FORM_NAME`, the
`/DEFAULT` and `/SEPARATE` flags); its job and file items the print
options (`SJC$_FILE_COPIES`, `SJC$_FILE_BURST`, `SJC$_PAGE_HEADER`,
`SJC$_DOUBLE_SPACE`, `SJC$_FIRST_PAGE`, `SJC$_LAST_PAGE`, ...);
`SJC$_DEFINE_FORM` and `SJC$_DELETE_FORM` the forms. `$GETQUI` has
`QUI$_DISPLAY_FORM` and a printer queue's and file's items.

### A.2 What govax has today

- **Batch queues, whole** (Phase 98): `internal/jobqueue`, the database
  as JSON (`vax.queue.file`, format `Version` 1), with only batch
  queues (`doc.go`: "Only batch queues are kept (Decision 1)");
  `corevms`'s queue manager (`queues.go`, `queueops.go`, `jobops.go`,
  `batch.go`, `sndjbc.go`, `getqui.go`), the manager's lock, `/RETAIN`,
  restart, `/NOTIFY` (Phase 150), characteristics (Phase 158).
  INITIALIZE/QUEUE without `/BATCH` is `JBC$_NOTSUPPORTED`
  (`queueops.go`).
- **The log and printing**: `jobqueue.Job` keeps `Keep`, `NoKeep`,
  `NoPrinter`; `afterJob` (`batch.go`) deletes a `/NOKEEP` log; SUBMIT's
  `/PRINTER` naming a missing queue is `JBC$_NODSTQUE`
  (`jobops.go`); `$GETQUI`'s `JOB_LOG_SPOOL` follows `/NOPRINTER`.
  Nothing prints.
- **Definitions**: `vmsdef` has the `SJC$_`, `QUI$_`, and `JBC$_`
  symbols, the form items, `SJC$_DEVICE_NAME`, `SJC$_DEFINE_FORM`,
  `JBC$_NOSUCHFORM`, `DC$_LP`, `DT$_LP11`, `DT$_LPA11` (generated
  from the definition files), and the JBC messages (`jbcmessages.go`).
  The image name table already gives PRINT SUBMIT's image
  (`dclshell/imagname.go`), and `dclcmd/filenames.go` its message facility
  number.
- **Devices** (`internal/io`): classes disk, terminal, mailbox; no
  printer class or unit. SHOW DEVICE, DEFINE/DEVICE, `$GETDVI`.
- **Host commands**: EDIT runs the host editor (`vax.editor.command`);
  `internal/hostpty` runs a host program on a pseudo-terminal. Nothing
  runs a host command and waits for its status.
- **Configuration**: every key is reserved by its exact name
  (`cmd/govax/audit.go`'s `configKeys`, through `gopackages`'
  `settings.Reserve`); there is no wildcard key, so `vax.printer.*`
  must be a fixed list of names.
- **The old PRINT.** `console.dcl`'s `verb print` (and `verb
  echo/alias=print`), bound in `console/commands.go` to
  `machine.PrintItems` (`machine/clear.go`): quoted text and console
  expressions in the console radix. It is an operator command in a
  multiuser system (`dclshell/operator.go`), described in `print.hlp`,
  USERS-GUIDE.md (the operator commands' table, the console commands'
  table, "VMS has commands that govax does not, including PRINT", and
  the batch section's "there are no print queues"), and SET RADIX's
  help. Its uses: STARTUP.COM (one `print " "`), `testdata/dcl/vax.init`
  (five lines), and about 150 `PRINT "..."` lines in test procedures,
  mostly in `internal/console` (`dclflow_test.go` 53,
  `dclverify_test.go` 21, `dclcontroly_test.go` 21, `dclinput_test.go`
  16, `procedure_test.go` 14, `dclstatus_test.go` 9, and a few each
  elsewhere), almost all a quoted string; a few print an expression
  (`PRINT 1`, `PRINT NEG`). `multitest/operator_test.go` tests the
  refusal of PRINT and ECHO.

### A.3 What the references leave open

For the probe (Part D) to answer:

1. The messages and output of PRINT (each form, each error), SHOW
   QUEUE and SHOW QUEUE/FULL of a printer queue, SHOW ENTRY and SHOW
   ENTRY/FULL of a print job, SHOW QUEUE/FORM, SHOW PRINTER, SHOW
   DEVICE LPA0 and its `/FULL`.
2. What the symbiont writes to the device, byte for byte: a plain file;
   `/FEED` and the form's length; `/HEADER`'s heading; `/SPACE`;
   `/PAGES`; `/COPIES` and `/JOB_COUNT`; `/PASSALL`; FORTRAN and print
   (VFC) carriage control; a long line with the form's `/WRAP` and
   `/TRUNCATE`; and the flag, burst, and trailer pages (`/FLAG`,
   `/BURST`, `/TRAILER`, the queue's `/DEFAULT` and `/SEPARATE`, and
   `/NOTE` on the flag page). simh's line printer writes to a host file,
   so this is exact.
3. The defaults: a new printer queue's `/DEFAULT` and `/SEPARATE`, form
   DEFAULT's length, width, and margins, a print job's `/RESTART` and
   `/RETAIN`.
4. A second queue on a started queue's device; a direct write to
   LPA0: while a queue is on it, and while none is; SET DEVICE/SPOOLED.
5. A batch job's log printed: its print job's name, owner, and entry;
   what SHOW ENTRY says of the batch job meanwhile; `/KEEP`,
   `/NOKEEP`, `/NOPRINTER`, `/PRINTER=queue` with SYS$PRINT present.
6. `$SNDJBC` and `$GETQUI` of printer queues, print jobs, their files,
   and forms: each item's bytes, as `bat98q.mar` did for batch queues.
7. A job for a form its queue hasn't mounted; STOP/QUEUE/ABORT and
   /REQUEUE of a printing job; DELETE/ENTRY of one.
8. Generic queues, if the review keeps them (question 4): routing among
   two execution queues, SHOW QUEUE of each.

## Part B — decisions

**Decision 1 — scope.** Line printer devices, printer (output)
execution queues, forms, PRINT, print jobs in the existing job
commands, the symbiont's formatting, SUBMIT's log printing, and the
services and lexical functions for all of them. Generic printer queues
are in if the review says so (question 4). Out: server and terminal
queues, `/REMOTE` (no DECnet), device control libraries (`/LIBRARY`,
`/SETUP`, `/SEPARATE=RESET`, a form's `/SETUP`: accepted where the
grammar must take them, refused `JBC$_NOTSUPPORTED` when given a value
other than none), `/PROCESSOR` other than PRTSMB, START/QUEUE's
`/ALIGN`, `/BACKWARD`, `/FORWARD`, `/SEARCH` (refused, and logged), and
SET DEVICE/SPOOLED (unless the probe shows it simple).

**Decision 2 — the old PRINT goes, ECHO with it.** `verb print` and
`verb echo`, their binding, `Machine.Print`/`PrintItems`, the operator
table's entry, and `print.hlp` are removed; VMS's PRINT takes the verb.
Every procedure line using the old PRINT becomes `WRITE SYS$OUTPUT`
(quoted strings as they are; the few expressions become a DCL symbol or
`F$FAO`, or EXAMINE where a machine value is the point), so each test
keeps its meaning. STARTUP.COM's `print " "` becomes `write sys$output
""`; `testdata/dcl/vax.init` is checked for a reader and changed or
removed. SET RADIX stays (EXAMINE and DEPOSIT use it); its help no
longer names PRINT. Printing a machine expression is EXAMINE's, or the
debugger's EVALUATE. ECHO is the same command under a name VMS doesn't
have, so it goes too (question 6). Between the subtask that removes it
and the one that adds VMS's PRINT, PRINT is `%DCL-W-IVVERB`.

**Decision 3 — printer devices.** A printer is an `LPAn:` unit of
class `DC$_LP`, type `DT$_LP11`, with VMS's characteristics for one
(record-oriented, output only, carriage control; the probe's SHOW
DEVICE/FULL and `$GETDVI` items). LPA0: always exists, as on a VAX with
a printer; LPA1: to LPA7: exist when either of their keys is
configured (question 1). SHOW DEVICE, SHOW DEVICE/FULL, `F$GETDVI`,
`$GETDVI`, SET PRINTER, and SHOW PRINTER (page length and width,
lowercase, and the few characteristics the symbiont uses) know them.

**Decision 4 — configuration.** `vax.printer.lpaN.queue` and
`vax.printer.lpaN.command`, N 0 to 7: sixteen reserved keys in
`configKeys`, in HELP CONFIGURATION KEYS. `.queue` is a host directory
(a relative one is from govax's working directory), made with its
parents, mode 0700, when a file is first put in it; its default is
`os.TempDir()`'s `govax-lpaN-queue`. `.command`'s default is `lp
%FILE%`, or on Windows `Get-Content -Path "%FILE%" | Out-Printer`. The
keys are read when a file is printed, so a change takes effect for the
next file without a restart. Only the operator (whoever edits govax's
configuration) sets them; no VMS user can.

**Decision 5 — the host command.** It runs through the host's shell,
since the Windows default is a pipeline: `/bin/sh -c` on macOS and
Linux, `powershell -NoProfile -NonInteractive -Command` on Windows,
in the queue directory. `%FILE%`, in any case, is replaced by the
file's full host path, quoted for the shell unless the command already
has it inside double quotes, as the Windows default does. A command
without `%FILE%` gets the quoted path appended as its last word
(question 2). The command's standard input is empty; its output and
errors are kept for the failure message (Decision 10). Every part of
the file's name is govax's own (Decision 6), never a user's text, so
nothing a VMS user types reaches the shell. No time limit: STOP/QUEUE
/ABORT or DELETE/ENTRY of the job kills the command.

**Decision 6 — the queue directory's files.** A file is named for its
queue and its VMS name and type: the queue's name with each `$` made
`_`, a hyphen, then the file's name and type, without version or
directory (`SYS_PRINT-MYJOB.LOG`). A file written directly to the
device (Decision 11) takes the device's name (`LPA0-MYJOB.LOG`). If a
file of that name is already there (an earlier failed print), the new
one adds `_2`, `_3`, ... to its name before the type
(`SYS_PRINT-MYJOB_2.LOG`). Each of a job's files is its own host file,
printed in order, the job's flag and burst pages in the first and its
trailer pages in the last, so a host file holds what VMS's symbiont
would have sent the device for that file.

**Decision 7 — when a file reaches the queue directory.** When its job
starts printing, not at PRINT: the job holds its files by file ID in
the queue database until then, as VMS's does, so SET ENTRY's changes
apply, a pending job costs no host space, and a file deleted before its
job prints is the error VMS gives. The queue directory therefore holds
the files printing now and those whose command failed (question 3).

**Decision 8 — the symbiont.** govax's symbiont is Go, in the queue
manager (`corevms`), not a VAX process (VMS's PRTSMB is; a
DEVIATIONS.md entry). It reads each file through RMS with the system's
access (PRINT checked the user's R access when the job was queued),
formats it as Part A.1's symbiont does, to the form's length and width,
in host text (lines end in `\n`, or `\r\n` on Windows; a page break is
a form feed), held to the probe's bytes (Part D) for the layout of each
page, heading, and flag page. TYPE's rendering of carriage control
(`rms`) is the one it uses, not a second copy.

**Decision 9 — printing a job.** A started printer queue runs one job
at a time (its job limit is 1). The manager starts a pending job as it
starts a batch job: the job is executing, the symbiont writes its first
file, runs the command on a goroutine, and the manager learns of its
end at its next turn (as a batch process's end is learned), then the
next file, and so on. When every file is done the job completes with
SS$_NORMAL: `/DELETE` files are deleted, `/NOTIFY` tells the user, and
`/RETAIN` keeps or removes it as for a batch job. Only the session
running the queue manager prints (Phase 98's Decision 4). A job printing
when govax stops is restarted from its first file when the queues come
back (print jobs are `/RESTART` by default; the probe confirms).

**Decision 10 — a failed print.** A command that can't start or exits
with a nonzero status ends the job with a new condition,
`%GOVAX-E-PRINTFAIL, host print command failed, exit status !UL` (the
style guide's "Message texts"), the file left in the queue directory;
the job's later files aren't printed, and `/RETAIN=ERROR` keeps it to be
seen. The operator console gets an OPCOM message (class PRINTER, Phase
150) naming the queue, the entry, the host file, and the command's
first line of error output. The queue stays started for the next job.

**Decision 11 — writing to the device.** A program or command that
opens LPAn: for output (COPY to it, OPEN/WRITE, `/OUTPUT=LPA0:`, a
`$CREATE` on it) writes records that RMS collects in the device's queue
directory, formatted as the symbiont formats a file with the default
form and no flag pages; closing it runs the device's command, as
Decision 10 says when it fails. While a started queue is on the device,
a direct open is refused as the probe shows VMS refusing it (A.3, 4).

**Decision 12 — the database.** `jobqueue`'s format becomes Version 2:
a queue gains its kind (batch, printer, and generic if kept), device,
mounted form, `/DEFAULT` and `/SEPARATE` options; a job its form,
`/JOB_COUNT`, `/OPERATOR`, `/PARAMETERS`, and the flag-page options; a
file its print options (copies, `/PAGES`, header, space, feed, passall,
delete, the per-file flag-page options); the database its forms, with
DEFAULT always present. A Version 1 file loads as Version 2 (every
queue a batch queue), and is saved as Version 2. The rules tables
(`queueRules`, `jobRules`) gain what differs for a printer queue, so
they still read in one place.

**Decision 13 — SUBMIT's log.** When a batch job ends, its log is
printed unless `/NOPRINTER` or `/NOLOG_FILE`: a print job on
`/PRINTER`'s queue, or SYS$PRINT if it exists, named and owned as the
probe shows (A.3, 5), with `/DELETE` unless `/KEEP`. With no queue to
print on, the log is kept, as now. `$GETQUI`'s `JOB_LOG_SPOOL` and
`JOB_LOG_DELETE` and SHOW ENTRY/FULL follow.

**Decision 14 — no SYS$PRINT by default.** A new system has LPA0: but
no queue on it, as it has no SYS$BATCH (Phase 98's Decision 11). The
seeded SYSTARTUP_VMS.COM gains a commented block that makes SYS$PRINT
on LPA0: and starts it when it doesn't exist.

**Decision 15 — tests print nothing.** The command runs through a
`Runner` the System holds, the host shell by default; tests give a
runner that records each command and file, or fails on request. A
test of the real runner uses a command that copies the file (`cp` on
macOS and Linux, `Copy-Item` on Windows) into a test directory. No test
reaches a host printer.

## Part C — subtasks

Each is one commit, with tests, stopping for review.

1. **The survey** (done 2026-12-09): Part A, this plan.
2. **The probe**: `testdata/prt161` (Part D), written and rehearsed
   (2026-12-09), run on the simh VAX by the author through `ttprobe.py`;
   A.3 answered as A.4, and Part B adjusted.
3. **The old PRINT goes** (Decision 2): the verb, ECHO, the binding,
   `Machine.Print`, the operator entry, `print.hlp`; every test,
   STARTUP.COM, `vax.init`, and document changed; `multitest`'s operator
   test drops PRINT and ECHO.
4. **Definitions and messages**: what the probe shows `vmsdef` lacks
   (printer device characteristics, any `SJC$`/`QUI$` item or flag),
   `GOVAX-E-PRINTFAIL` and the OPCOM text; the service macros' new
   items in bootdata if any.
5. **The host side** (Decisions 4, 5, 6, 15): a leaf package,
   `internal/hostprint`: the queue directory, the host file's name, the
   command and `%FILE%`, the shell, the `Runner`, deleting on success;
   the sixteen keys in `configKeys` and HELP CONFIGURATION KEYS.
6. **Printer devices** (Decision 3): the LP class and units in
   `internal/io`, SHOW DEVICE, `$GETDVI`/`F$GETDVI`, SET PRINTER, SHOW
   PRINTER; held to the probe.
7. **The database** (Decision 12): Version 2, the loading of Version 1,
   forms, the printer queue's and print job's fields, the rules.
8. **Printer queues and forms**: INITIALIZE/QUEUE `/ON` and the rest,
   START/QUEUE, STOP/QUEUE `/ABORT`, SET QUEUE, DELETE/QUEUE, SHOW QUEUE
   for printer queues; one started queue to a device; DEFINE/FORM,
   DELETE/FORM, SHOW QUEUE/FORM; `$SNDJBC`'s queue and form functions;
   held to the probe.
9. **PRINT, not yet printed**: the verb, its qualifiers (positional
   ones included), and the file selection qualifiers; `$SNDJBC`'s job
   and file functions for print jobs; `$ENTRY` and the messages; SHOW
   ENTRY, SET ENTRY, DELETE/ENTRY of print jobs, on a stopped queue;
   `HELP PRINT`; held to the probe.
10. **The symbiont** (Decision 8): a job's files formatted for its form
    and options, and the flag, burst, and trailer pages; held to the
    probe's printer output byte for byte (layout; host line endings).
11. **Printing** (Decisions 9, 10): the manager starting print jobs,
    the command on a goroutine, its end, `/DELETE`, `/NOTIFY`,
    `/RETAIN`, a failure and its OPCOM message, STOP/QUEUE/ABORT and
    DELETE/ENTRY killing the command, `/JOB_COUNT`, restart.
12. **Writing to the device** (Decision 11): RMS's output to LPAn:,
    printed on close; refused while a queue has the device.
13. **SUBMIT's log** (Decision 13): the log printed after the job, its
    deletion, `/PRINTER=queue`, `/NOPRINTER`, `/KEEP`; held to the
    probe.
14. **`$GETQUI` and `F$GETQUI`**: printer queues', print jobs', files',
    and forms' items, `QUI$_DISPLAY_FORM`; SHOW QUEUE and SHOW ENTRY on
    them as now; held to the probe's decoded items.
15. **Generic queues** (kept by the review): `/GENERIC=(...)`,
    routing, `/[NO]ENABLE_GENERIC`, SHOW QUEUE.
16. **End to end**: a multiuser scenario: two users print on SYS$PRINT
    and a second queue on LPA1:, a held job, a failing command and its
    kept file, a batch job's log printed and deleted, govax stopped with
    a job pending and started again; SYSTARTUP_VMS.COM's commented block
    (Decision 14).
17. **The close-out**: USERS-GUIDE.md (a section on printing, and the
    old PRINT's mentions gone), HELP for PRINT, the printer forms of
    INITIALIZE/QUEUE and the rest, SET and SHOW PRINTER, DEFINE/FORM,
    `lexicals.hlp`; VAX-VMS-INTERNALS.md (the symbiont); DEVIATIONS.md
    (the symbiont in Go; anything unconfirmed); PLAN.md; CLAUDE.md; a
    checklist for the author's hands-on printing on macOS and Windows.

## Part D — the probe (subtask 2)

`testdata/prt161/` (its README has the run's steps and the rehearsal),
written as Phase 150's `opr150` was: `gen.go` writes the procedures, the
services program, the exchange volume's script, and a `ttprobe.py`
script that types the sections, so the terminal's whole text, `/NOTIFY`'s
and OPCOM's messages too, is in `vax/prt161.raw`. simh's line printer is
attached to a new host file (`attach -n lpt testdata/prt161/vax/prt161.lpt`)
before booting, so every byte VMS sends LPA0: is kept. The probe works on
LPA0: and on queues and forms of its own (`PRT161_*`), puts LPA0:'s page
length, width, and spooling back, makes SYS$PRINT only if the VAX has
none (deleting it after), and never prints anything a host printer sees.
Every wait is bounded.

`PRT161.COM` runs one section at a time (`@PRT161 section`):

- **SETUP**: the environment (version, SYSGEN's DEFQUEPRI and MAXQUEPRI,
  the queues and forms there are, SYS$PRINT), the checks (LPA0: exists;
  no started queue but the probe's is on it), and the files to print,
  made with DCL so their record formats are VMS's own: 150 numbered
  lines (OPEN/WRITE's, and converted to variable length with carriage
  return and to Stream_LF), three-line files, a `.LIS` file, lines of 80
  to 255 characters, form feeds and other control characters, FORTRAN
  carriage control (CONVERT/FDL), DCL's own VFC output, 3000 lines.
- **DEVICE** (D01–D14): SHOW DEVICE, SHOW PRINTER, F$GETDVI's items;
  each file COPYed to LPA0:, OPEN/WRITE, TYPE/OUTPUT; SET PRINTER's page
  and width; ALLOCATE.
- **FORMS** (F01–F22): DEFINE/FORM with each attribute and each error,
  SHOW QUEUE/FORM, F$GETQUI DISPLAY_FORM, DELETE/FORM.
- **QUEUES** (Q01–Q25): INITIALIZE/QUEUE/ON, F$GETQUI's queue items, a
  second queue on LPA0: and its start, a direct write with a queue
  started, no `/ON`, a missing device, a disk, every option, a printer
  queue's batch-only options, SET QUEUE, `/BATCH` of a printer queue,
  SHOW QUEUE's kinds, SET DEVICE/SPOOLED.
- **JOBS** (J00–J94): PRINT on the stopped queue with each qualifier and
  error (positional ones, `=ONE`, `/PAGES`' forms, `/USER`, `/REMOTE`,
  7.3's `/STYLE`, the selection qualifiers), SHOW ENTRY/FULL and
  F$GETQUI's entry and file items, SET ENTRY with each qualifier,
  DELETE/ENTRY.
- **FORMAT** (P01–P22), **FLAGS** (P30–P51), **OPTIONS** (P60–P77):
  the queue started, `/RETAIN=ALL`; each job printed after a one-line
  marker job (`#### CASE id`), then shown as retained: the files under
  `/FEED`, `/HEADER`, `/SPACE`, `/PAGES`, `/COPIES`, `/JOB_COUNT`,
  `/PASSALL`; flag, burst, and trailer pages by the job, by the file,
  `=ONE`, with `/NOTE`, and by the queue's `/SEPARATE` and `/DEFAULT`;
  forms PRT161_F (wrap, margins), PRT161_T (truncate), PRT161_N; a job
  for a form not mounted; `/LOWERCASE`, `/SETUP`, `/PARAMETERS`,
  `/NOTIFY`, `/DELETE`; a file deleted, renamed, or given a newer version
  before its held job prints.
- **CONTROL** (P80–P90): a 3000-line job, three copies, ended while it
  prints by STOP/QUEUE/ABORT, /REQUEUE/HOLD, DELETE/ENTRY, a pause and
  resume, /NEXT, /RESET; `/OPERATOR`; SYNCHRONIZE; `/AFTER`; two jobs by
  priority; SET ENTRY while printing.
- **LOGS** (L01–L13): batch jobs on `PRT161_X` with each log disposition
  (the default, `/KEEP`, `/NOPRINTER`, `/NOPRINTER/NOKEEP`,
  `/PRINTER=PRT161_A` stopped and its job deleted, the default log file,
  `/NOLOG_FILE`, a failing job, a missing and a batch `/PRINTER`,
  `/NOTIFY`), each with SYS$PRINT, the log, and SHOW ENTRY; a held job's
  display and LOG_QUEUE.
- **GENERIC** (G01–G13): `/GENERIC=(PRT161_A)` and its items; a job
  routed, waiting while the target is stopped, the generic queue
  stopped; `/GENERIC` with no list and `/NOENABLE_GENERIC`; the errors;
  deleting a target.
- **SERVICES**: `prt161q.mar`, 56 calls of `$SNDJBCW` and `$GETQUIW`
  (forms defined, shown, and deleted; printer, `SJC$_PRINTER`, generic,
  and kindless queues created and shown; ENTER_FILE with every print
  item; CREATE_JOB/ADD_FILE/CLOSE_JOB; DISPLAY_FILE of each file;
  ALTER_JOB and ALTER_QUEUE; the errors), each output item's bytes shown,
  as `bat98q.mar`.
- **END**: PRT161Z.COM, and the printer as it was.

## The review

Questions for the author:

1. **Which printers exist** (Decision 3): LPA0: always, and LPA1: to
   LPA7: when one of their keys is configured? Or only units named in
   the configuration (then no LPA0: on an unconfigured govax)?
   *Recommendation:* LPA0: always, the others when configured.
2. **A command without `%FILE%`** (Decision 5): append the file's path
   as its last word, or give the file on the command's standard input?
   *Recommendation:* append it, as `lp` and most print commands take a
   file name.
3. **When a file reaches the queue directory** (Decision 7): when its
   job starts printing, as VMS's symbiont reads it then; or at PRINT,
   so the directory holds every queued job's files until printed?
   *Recommendation:* when it starts printing.
4. **Generic queues** (Decision 1, subtask 15): in this phase, or later?
   *Recommendation:* in this phase; they are small beside the rest, and
   many VMS sites' SYS$PRINT is one.
5. **Flag, burst, and trailer pages** (Decision 8): print them as VMS's
   symbiont does, from the probe's bytes, when a job or queue asks?
   *Recommendation:* yes; with VMS's defaults a job asks for none.
6. **ECHO** (Decision 2): remove it with PRINT? *Recommendation:* yes;
   VMS has no ECHO.
7. **The probe** (Part D): may it attach simh's line printer to a host
   file, make PRT161_ queues, and, only if the VAX has none, a SYS$PRINT
   it deletes after?
8. **A failed print** (Decision 10): the job ends with
   `GOVAX-E-PRINTFAIL`, the file stays, the operator gets an OPCOM
   message, and the queue goes on with its next job? *Recommendation:*
   yes.

The answers (2026-12-09): yes to every recommendation, and go ahead
with the probe. So: LPA0: always and LPA1: to LPA7: when configured
(Decision 3); a command without `%FILE%` gets the path appended
(Decision 5); a file reaches the queue directory when its job starts
printing (Decision 7); generic queues are in this phase (Decision 1,
subtask 15); flag, burst, and trailer pages as VMS prints them (Decision
8); ECHO goes with the old PRINT (Decision 2); the probe may attach the
line printer, make its PRT161_ queues, and a SYS$PRINT it deletes after
when the VAX has none (Part D); and a failed print is Decision 10's.

## Progress log

- **2026-12-09** Subtask 1: read the request; read Phase 98's doc
  (Decision 1 left printer queues and VMS's PRINT for later, and its
  review recorded the author's wish to retire the old PRINT then);
  surveyed `jobqueue` (Version 1, batch only), `corevms`'s queue manager
  and `afterJob`, SUBMIT's `/PRINTER`, `/KEEP`, and `/NOPRINTER`
  handling, `internal/io`'s device classes (no printer), `vmsdef`'s
  definitions (the `SJC$_`, `QUI$_`, form, and LP symbols already
  there), `configKeys` (exact names only, so the printer keys are a
  fixed list), and the old PRINT: its grammar, binding, operator entry,
  help, USERS-GUIDE.md rows, STARTUP.COM's and `vax.init`'s lines, and
  about 150 uses in tests; read the DCL Dictionary's PRINT and its
  qualifiers. Wrote Parts A to D and the review.
- **2026-12-09** The review: every recommendation taken (the answers
  under "The review"). Subtask 2: wrote `testdata/prt161` (`gen.go`, its
  README) from Part D, reworked into sections a ttprobe.py script types
  one at a time (so the terminal's broadcasts are kept, as Phase 150's
  were), with the printer's bytes divided by marker jobs; the services
  program reuses `bat98q.mar`'s generator. Rehearsed on govax with a
  scratch volume: SETUP's files are made (govax's OPEN/WRITE makes VFC
  files, so SETUP converts the plain and form-feed files to variable
  length and Stream_LF too, whatever VMS's OPEN/WRITE turns out to make),
  JOBS, SERVICES, and END run to their ends, and `prt161q.mar` assembles
  with nothing undefined but the routines it calls. One fix from the
  rehearsal: the procedure's header no longer holds the end marker's
  words, which verify echoes. Waiting on the author's run.
