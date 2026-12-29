# Phase 161 — print queues

**Status:** planned 2026-12-09, from the author's request and the survey
below, and reviewed the same day ("The review": every recommendation
taken). Subtask 1 (this plan) done 2026-12-09. Subtask 2 (the probe)
done 2026-12-09: run on the simh VAX, its answers A.4, Part B adjusted;
the second review answered the same day (every recommendation taken,
and a banner key added, Decisions 4 and 8); the second run (Part D's
section MORE) run the same day, its answers A.5. Subtask 3 (the old
PRINT goes) done 2026-12-09. Subtask 4 (definitions and messages) done
2026-12-09, with a third, short run of the probe (A.6). Subtask 5 (the
host side, `internal/hostprint`) done 2026-12-09. Subtask 6 (printer
devices) done 2026-12-09. Subtask 7 (the database, Version 2) done
2026-12-09. Subtask 8 (printer queues and forms) done 2026-12-09.
Subtasks 9 to 17 done 2026-12-09: the phase is done. "Where things
stand", after the progress log, is the follow-up list and the author's
hands-on checklist.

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

### A.4 What the probe showed (2026-12-09)

One run on the simh VAX (VMS V7.1, node SIMVAX, "VAX 8600";
DEFQUEPRI and MAXQUEPRI 100; no SYS$PRINT, so the probe made one for
LOGS), `testdata/prt161/vax/prt161.raw` (the terminal) and `prt161.lpt`
(every byte sent to LPA0:). The README says how to read them. Each
finding below gives its case; the exact text is in the files.

**What the run did not answer.** About 2 KB of terminal output was lost
between the VAX and the log (raw offset 386924): the rest of F17's
items (PRT161_F's FORM_TRUNCATE on, and DEFAULT's), F18 (F$GETQUI of a
missing form), and F19's echo; F19's DELETE/FORM's `$STATUS` survives
(`%X10040001`). And five flaws of the probe's own:

- Q13's continuation lines began with `$`, so its INITIALIZE (every
  option) and SET QUEUE were `%DCL-W-MAXPARM`; Q14 shows defaults. Q17's
  `/NOLIBRARY` is not 7.1's (`%DCL-W-IVQUAL`). FLAGS and OPTIONS set
  `/DEFAULT`, `/SEPARATE`, and `/FORM_MOUNTED` one at a time, so only
  `/LIBRARY`, `/PROCESSOR`, `/RECORD_BLOCKING`, `/SCHEDULE`,
  `/BLOCK_LIMIT`, `/DESCRIPTION`, and `/OWNER_UIC` on a printer queue
  went unseen.
- PRT161F.DAT was CONVERTed from OPEN/WRITE's VFC file, and CONVERT turns
  each record's VFC prefix into a FORTRAN control byte (a blank), so
  every record's control was blank: a blank is a line feed (P17, P64),
  and `0`, `1`, `+`, `$` went untested. (CONVERT's VFC-to-FORTRAN rule is
  itself a finding for govax's CONVERT.)
- A 3000-line, three-copy job printed in under a second (P80:
  submitted 17:34:20.78, completed 21.67), before the probe's two-second
  wait, so P80–P85's STOP/QUEUE/ABORT, /REQUEUE/HOLD, DELETE/ENTRY,
  pause, /NEXT, and /RESET met an idle queue, and P90's SET ENTRY a
  finished job. Ending a job while it prints is untested.
- J25's `/PARAMETERS=(ALPHA,"b c",(D=1,E=2))` is bad syntax
  (`%DCL-W-VALREQ`); P72's `/PARAMETERS=(ALPHA,BETA)` shows the form.
- F$GETQUI and `$GETQUI`'s DISPLAY_FILE after a DISPLAY_ENTRY of one
  entry number is `%JBC-E-NOJOBCTX` (J01A; services 22, 29–31, 35), so
  no file item was shown; whether VMS keeps no file context after a
  non-wildcard DISPLAY_ENTRY, or the probe's flags were wrong, is open.
  Services 48's ALTER_QUEUE item list was refused `JBC$_INVITMCOD`.

Every one of these is answered by the second run (A.5).

**The printer (DEVICE).** LPA0: is `Printer LPA0:, device type LP11, is
online, record-oriented device, carriage control.`; page width 132,
length 66, `No Carriage_return Formfeed Uppercase`, `No Passall No Wrap
No Printall`, `No Fallback No Tab Truncate`, protection `S:RWPL,O:RWPL,G,W`,
default buffer size 132 (SET PRINTER/WIDTH changes it too). F$GETDVI:
DEVCLASS 67, DEVTYPE 1, DEVBUFSIZ 132, DEVDEPEND 1107296290, DEVCHAR
134479875, DEVCHAR2 512, STS 16, FULLDEVNAM `_SIMVAX$LPA0:`. A direct
write (COPY: `$STATUS` `%X00000001`; OPEN/WRITE's CLOSE `%X00010001`;
TYPE/OUTPUT `%X10000001`) goes through the driver alone: each record on
its own line as its carriage control says, no pages and no final form
feed, tabs expanded to spaces, an escape dropped, CR and FF kept, letters
uppercased (the device isn't `/LOWERCASE`), lines cut at the width
(`/TRUNCATE`). Direct writes worked while a queue was started on the
device (Q06, Q07), but the probe was SYSTEM, which has SHARE: SHOW
DEVICE then says `allocated`, owner process `SYMBIONT_1`, so a user
without SHARE would presumably get `SYSTEM-W-DEVALLOC` (unconfirmed).
SET DEVICE/SPOOLED=(queue,disk) (Q24) makes SHOW DEVICE give the
intermediate disk's type (`RD53`), `device is spooled through an
intermediate device`, `Intermediate device: DUA1:`, `Associated queue:
PRT161_A`, and a COPY to LPA0: becomes a job of the file's name at
`/PRIORITY=100` holding `_SIMVAX$DUA1:[]PRT161S.TXT;1 /DELETE`, a
directory-less file on the intermediate disk.

**Forms (FORMS, SERVICES 1–11).** DEFAULT is number 0, `System-defined
default`, `/LENGTH=66 /MARGIN=(BOTTOM=6) /STOCK=DEFAULT /TRUNCATE
/WIDTH=132`. A new form's description is its name; it truncates unless
`/WRAP` (FORM_FLAGS 4 for WRAP, 2 for TRUNCATE); its bottom margin is 6.
Redefining a name or number changes the form. The errors:
`JBC$_DUPFORMNAME` (`%X10048262`), `JBC$_DUPFORM` (`%X10048162`), a bad
value `%QUEMAN-F-INVQUAVAL` (`%X10FB132C`), `JBC$_INCFORMPAR`
(`%X1004816C`), a bad name `%QUEMAN-F-INVFORNAM` (`%X10FB801C`);
DELETE/FORM of a missing form `%DELETE-W-SEARCHFAIL` and
`-JBC-E-NOSUCHFORM` (`%X10931238`), of DEFAULT or a form in use
`%DELETE-E-NOTDELETED` and `-JBC-E-REFERENCED` (`%X1093137A`); SHOW
QUEUE/FORM of a missing one `JBC$_NOSUCHFORM` (`%X1004815A`).
`$GETQUI`'s form items come back in their own sizes whatever the buffer:
FORM_LENGTH and the top and bottom margins one byte, FORM_WIDTH and the
left and right margins two, FORM_NUMBER and FORM_FLAGS four;
DISPLAY_FORM by number 0 is DEFAULT; a missing form is `JBC$_NOSUCHFORM`
in the IOSB with R0 success.

**Printer queues (QUEUES, GENERIC).** A new one: `Printer queue
PRT161_A, stopped, on LPA0:, mounted form DEFAULT` and `  /BASE_PRIORITY=4
/DEFAULT=(FEED,FORM=DEFAULT) /OWNER=[SYSTEM]
/PROTECTION=(S:M,O:D,G:R,W:S)`; once started, `idle, on SIMVAX::LPA0:`
(and `/RETAIN` after the protection when set). F$GETQUI: QUEUE_STATUS
4096 (stopped), QUEUE_FLAGS 29500416, JOB_LIMIT 1, BASE_PRIORITY 4,
PROTECTION `SYSTEM=E, OWNER=D, GROUP=R, WORLD=W`, and of the flags only
RECORD_BLOCKING, FILE_PAGINATE, JOB_SIZE_SCHED, GENERIC_SELECTION TRUE.
A second queue on a started queue's device is made, but its START is
OPCOM's `%QMAN-I-QUENOTSTART, queue PRT161_B could not be started on
node SIMVAX` and `-SYSTEM-W-DEVALLOC`, DCL's `%SYSTEM-W-DEVALLOC`
(`%X10000840`), and it stays stopped. No `/ON`: made, and START is
`SYSTEM-F-IVDEVNAM` (`%X10000144`); `/ON` of a missing device or a disk
is accepted, and START of the missing device's is `SYSTEM-W-NOSUCHDEV`
(`%X10000908`); the probe didn't start the disk's queue (Q12), and
govax's START of a device that isn't a printer is `SYSTEM-F-IVDEVNAM`
(unconfirmed; subtask 8).
`/JOB_LIMIT`, `/CPUDEFAULT`, `/WSDEFAULT` on a printer queue, `/DEFAULT`
on a batch queue, `/GENERIC` with `/DEFAULT` or `/ON` are all
`%DCL-W-CONFLICT`; SET QUEUE/ON is `%DCL-W-IVQUAL` in 7.1; INITIALIZE
/QUEUE/BATCH of a printer queue `JBC$_INCQUETYP`. STOP/QUEUE of an idle
queue makes it `paused`; START resumes it; `/NEXT` and `/RESET` stop
it; START of a started queue is `JBC$_STARTED` (`%X1004805A`). SHOW
QUEUE/DEVICE, `/DEVICE=PRINTER`, `/BRIEF` put a blank line between
queues; `/GENERIC` doesn't. DELETE/QUEUE of a generic queue's target is
`-JBC-E-REFERENCED`.

A generic queue: `Generic printer queue PRT161_G` (`, stopped` when it
is) and `  /GENERIC=(PRT161_A) /OWNER=[SYSTEM] /PROTECTION=(...)`;
QUEUE_FLAGS 29499904, DEVICE_NAME empty. A job PRINTed to it moves to a
started target at once, keeping its entry (`Job G03 (queue PRT161_A,
entry 228) started on PRT161_A`); with the target stopped it waits,
`Job G04 (queue PRT161_G, entry 229) pending` with no reason line, SHOW
ENTRY `Pending (check execution queues)` `On generic printer queue
PRT161_G`, and moves when the target starts; the generic queue stopped
is `Pending (queue stopped) (check execution queues)`. `/GENERIC` with
no list takes any printer queue `/ENABLE_GENERIC` (the default); SET
QUEUE/NOENABLE_GENERIC shows `/NOENABLE_GENERIC` after `/DEFAULT=`.
`/GENERIC=(batch queue)` is `JBC$_INCQUETYP`, of a missing queue
`JBC$_NODSTQUE` (`%X100480C2`).

**PRINT (JOBS).** No SYS$PRINT and no `/QUEUE`: `%PRINT-F-CREJOB, error
creating job` `-JBC-E-NOSUCHQUE, no such queue` (`%X10BF800C`). The
message: `Job PRT161S (queue PRT161_A, entry 27) pending` and `     pending
status caused by queue stopped state` (`form/stock mismatch`,
`characterstic mismatch` [sic], `lowercase attribute not present on
queue`), or `started on PRT161_A`, `holding`, `holding until
10-DEC-2026 00:00` (the day padded to two: ` 9-DEC`); none with
`/NOIDENTIFY`. A job's priority is DEFQUEPRI, 100. `/DEVICE` is
`/QUEUE`; `.LIS` the default type; a wildcard, `+`, or a comma makes one
job named for the first file, a later file's missing type the earlier's.
A missing file alone: `%PRINT-E-OPENIN, error opening
DUA1:[PRT161SCR]NOSUCH161.TXT; as input` `-RMS-E-FNF`, then CREJOB
(`%X10BF800C`); among others the others are queued (`%X10BF109A`). PRINT
to a batch queue is accepted (`On stopped batch queue`, no blocks, no
`/FORM`). A directory file is accepted. `/USER=TESTER` makes TESTER's
job. A 40-character `/NAME` is kept; SHOW ENTRY puts the user on the
next line. `/PAGES=(5,2)`, `/COPIES=0` or `256`, `/JOB_COUNT=0`,
`/PRIORITY=256`: `%PRINT-F-INVQUAVAL, value '(5,2)' invalid for /PAGES
qualifier` (`%X10BF132C`); `/FLAG=WHAT` `%DCL-W-IVKEYW`; `/REMOTE`
`%DCL-W-CONFLICT`; `/STYLE` (7.3) `%DCL-W-IVQUAL`. The selection
qualifiers select.

SHOW ENTRY/FULL: `On stopped printer queue PRT161_A`, then `Submitted
<date> <job options>`, then a `File:` line per file with its options,
then for a finished job `Completed <date> on queue PRT161_A` (status
`Retained on completion` or `Retained on error` with the error's lines
indented 7). The job line's options, alphabetical by keyword with `NO`
set aside: `/BURST /CHAR=(101) /FLAG /NOFEED /FORM=PRT161_F
(stock=PRT161_STOCK) /JOB_COUNT=3 /LOWER /NOTE="..." /NOTIFY
/OPERATOR="..." /PARAM=("X") /PRIORITY=10 /NORESTART /RETAIN=ERROR
/TRAILER` (`/RETAIN=UNTIL="10-DEC-2026 00:00"`, `/AFTER` not shown);
the file line's: `/BURST /COPIES=5 /DELETE /NOFEED /FLAG /HEADER
/PAGES=(2,4) /PASSALL /SETUP=(M) /SPACE /TRAILER`. `/PAGES=(3,"")` is
shown `/PAGES=(3,""` (VMS's own slip). A line past about 120 columns
breaks before the next option, the rest indented 9 (job) or 13 (file).
`/BURST`, `/FLAG`, `/TRAILER` before the files appear on both lines for
a one-file job and on the job line only for more, but print around every
file either way (FLAGS); `=ONE` appears on the job line. Blocks are the
files' blocks times their copies times the job count.

SHOW QUEUE lists a printer queue's pending jobs by priority, then size
(the queue schedules by size), then entry; a job waiting for its stock
came after a lower-priority one (J46: unconfirmed as a rule); holding
jobs last. Another user's jobs are `(1 intervening job containing 1
block)` without `/ALL`. SET ENTRY (`%X10040001`) changes each option
above, `/COPIES` on every file of a multi-file job, `/RELEASE` and
`/HOLD`; `/FORM` of a missing form `JBC$_NOSUCHFORM`, `/REQUEUE` to a
batch queue `JBC$_INCQUETYP` (`%X1004811C`), `/DELETE`
`JBC$_INVITMCOD` (`%X10048064`). DELETE/ENTRY of a deleted entry:
`%DELETE-E-NOTDELETED, error deleting 28` `-JBC-E-NOSUCHJOB`; SHOW ENTRY
of it a blank line and `JBC$_NOSUCHENT`. Deleting a pending `/NOTIFY`
job tells its user `Job PRT161NAMED (queue PRT161_A, entry 35) terminated
with error status` and `%JBC-F-JOBDELETE, job deleted before execution`.
F$GETQUI of a pending job: JOB_STATUS 2048, JOB_FLAGS 32768,
PENDING_JOB_REASON 64, JOB_RESTART TRUE (print jobs restart by default),
JOB_FILE_PAGINATE FALSE.

**The symbiont's text (FORMAT, OPTIONS).** A job starts at the top of a
page (the queue's start, and each job's end, sent a form feed). Its
first record has no prefix; each later record is preceded by a line feed,
or, when the page's lines are used, by a form feed instead. A page has
the form's length less its margins: 60 lines on DEFAULT (66 − 6), 17 on
PRT161_F (20 − 1 − 2), 14 on PRT161_T (20 − 6), 24 on PRT161_N (30 −
6). Each file, and each copy, ends with a form feed. VFC, variable with
carriage return, and Stream_LF files print alike (P01, P02A, P02B).

- `/NOFEED` (or the queue's `/DEFAULT=NOFEED`): no page breaks, only the
  final form feed; `/FEED` overrides the queue.
- `/SPACE`: each record preceded by two line feeds, 30 records a page.
- `/PAGES=(2,3)`: pages 2 and 3 as they would have fallen; `/PAGES=2` is
  pages 1 to 2; `(3,"")` 3 to the end.
- `/HEADER`: each page begins with a heading the page's width: the file's
  full name (`_SIMVAX$DUA1:[PRT161SCR]PRT161P.TXT;1`) at the left, the
  print time ` 9-DEC-2026 17:30` from column 72 (1-based) on a 132-column
  page, `PAGE n` from column 123, padded with spaces; then `\n\n\r` and
  the page's first record unprefixed: 58 records a page. On a narrower
  form the date is left out (P62: name, six spaces, `PAGE n`, at 53
  columns). With `/NOFEED` the heading recurs every 66 lines with no form
  feed (P09); with `/SPACE` it is followed by `\n\n\n\n\r`.
- `/PASSALL`: the records' bytes alone, no line feeds between them, no
  folding, tabs and escapes as they are, no truncation (P15, P20).
- A record's own form feed at its start replaces the line feed before it
  in a carriage-return file, and the record after a form-feed-only record
  has no prefix (P14A); in a VFC file the prefix stays (P14). A form feed
  inside a record is just sent.
- The form: its top margin is blank lines at each page's top, its left
  margin spaces before each line, its right margin narrows the line;
  `/WRAP` continues a long record on the next line at the left margin
  (continuation lines count as lines), `/TRUNCATE` cuts it.
- The driver still applies (LPA0: has no LOWERCASE): text uppercased,
  tabs expanded, escapes dropped, lines cut at 132.
- `/LOWERCASE` on a device without it pends forever, `needs lowercase
  device` (P70).
- `/SETUP=module`: the symbiont opens the device control library, absent
  on this VAX, so the job fails (P71).

**Flag, burst, and trailer pages (FLAGS).** Each is one page of 132
columns, every line uppercased by the driver:

- A *file flag page* (`/FLAG`): a three-line border (ten of a letter,
  four spaces, 104 of a digit, four spaces, ten of the letter, the middle
  line's digits broken by `  DIGITAL EQUIPMENT CORPORATION - OPENVMS VAX
  VERSION V7.1  `); the user name in a 7-row block font; the file's
  name, then its type and version, in the font at double size (each row
  twice, each column doubled; `.` drawn as `....`; *corrected by A.5:*
  two blocks, `PRT161S` and `.TXT;1`, and no job name); a paragraph
  `FILE _SIMVAX$DUA1:[PRT161SCR]PRT161S.TXT;1 (19,2,0), LAST REVISED ON
  9-DEC-2026 17:30, IS A 1 BLOCK SEQUENTIAL FILE OWNED BY UIC [SYSTEM].
  THE RECORDS ARE VARIABLE LENGTH WITH A FIXED CONTROL SIZE OF 2 BYTES
  AND PRINT FILE (PRN) CARRIAGE CONTROL.  THE LONGEST RECORD IS 31
  BYTES.`; `/NOTE`'s `NOTE: text`; a paragraph `JOB P30 (111) QUEUED TO
  PRT161_A ON 9-DEC-2026 17:30 BY USER SYSTEM, UIC [SYSTEM], UNDER
  ACCOUNT SYSTEM AT PRIORITY 100, STARTED ON PRINTER _SIMVAX$LPA0: ON
  9-DEC-2026 17:30 FROM QUEUE PRT161_A.`, each wrapped at 132; the border
  again.
- A *burst page* (`/BURST`, which brings its flag page): a flag page, six
  lines of `OPENVMS` repeated (indented 10 and 14 by turns, meant to lie
  across the fold), and a second flag page, all on one page.
- A *file trailer page* (`/TRAILER`): `END OF FILE` in the 7-row font
  with border pieces beside rows 3–5, the user, the job and file names in
  the 7-row font, a `QUALIFIERS: /FEED /FORM=DEFAULT /LENGTH=66
  /LIBRARY=SYS$LIBRARY:SYSDEVCTL.TLB /MARGIN=(BOTTOM=6) /TRAILER
  /TRUNCATE /WIDTH=132` line low on the page, the FILE paragraph, the JOB
  paragraph (`COMPLETED ON PRINTER`), the border, and a two-line column
  ruler (`         1         2...`, `123456789012...`) at the bottom.
- The *job's* pages (the queue's `/SEPARATE`): a job flag page has a
  border of the digit alone (132 of it, the banner line in its middle
  row, A.5), the user at double size, the job name and
  `JOB nnn` in the 7-row font, the JOB paragraph, and no FILE paragraph;
  a job trailer page has `END OF JOB`, an operator's box (`RECEIVED:`,
  `DATE    :`, `OPERATOR:` with dotted lines) beside `JOB nnn`, and the
  ruler; a job burst page is the bars and a job flag page.
- The border's letter steps through A–Z from one separation page to the
  next and its digit varies with the job (D/1, F/3, ... for entries 111,
  113, ...; not a rule the probe settles).
- Placement: `/FLAG`, `/BURST`, `/TRAILER` before the files put pages
  around each file; `=ONE` only before the first or after the last; after
  a file, around that file. The job's pages wrap the files' (P44: job
  flag, then flag, text, trailer per file, then job trailer). The queue's
  `/DEFAULT=(FLAG,TRAILER)` applies when the job says nothing, and the
  job's `/NOFLAG` overrides it; `/SEPARATE` always applies.

**Running a job (OPTIONS, CONTROL).** The symbiont opens each file as
the job's owner: TESTER's `/USER=TESTER` job of SYSTEM's file printed its
flag page, then `%PSM-E-OPENIN, ERROR OPENING
_SIMVAX$DUA1:[PRT161SCR]PRT161S.TXT;1 AS INPUT` and
`-SYSTEM-F-NOPRIV, ...` on the paper, and ended `Retained on error` with
`%PSM-E-OPENIN, error opening !AS as input` (VMS leaves the `!AS`) and
the reason under it (P40). A file deleted before its job prints is the
same with `-RMS-E-FNF` and `-SYSTEM-W-NOSUCHFILE` (P75); a renamed file
prints, and so does the queued version when a newer one exists (P76,
P77): files are held by file ID. `/DELETE` deletes the file after
printing (P74). `/NOTIFY` tells the user `Job P73 (queue PRT161_A, entry
176) completed`. `/OPERATOR` sends OPCOM `%JBC-I-REQUEST, service
required on queue PRT161_A for job P86 user SYSTEM` and its text; the
job printed at once, the queue never paused. SYNCHRONIZE waits for a
print job. `/AFTER` holds the job until then. Of two pending jobs the
higher priority prints first. `/PARAMETERS` changes nothing printed.

**A batch job's log (LOGS).** With SYS$PRINT present, SUBMIT's log is
printed on it as a job of the batch job's name and owner, the next entry,
at priority 100, its file `/DELETE /HEADER` (`/HEADER` alone with
`/KEEP`), carrying `/NOTIFY` (both notices come: the batch job's and
`Job L12 (queue SYS$PRINT, entry 225) completed`). `/NOPRINTER` keeps
the log unprinted; `/NOPRINTER/NOKEEP` deletes it; `/PRINTER=PRT161_A`
puts the job there (the batch job's options show `/PRINT=PRT161_A`, and
F$GETQUI's LOG_QUEUE names it); `/NOLOG_FILE` prints nothing; a failing
job's log prints the same. `/PRINTER=NOSUCH161` is `%SUBMIT-F-CREJOB`
`-JBC-E-NODSTQUE, no such destination queue` (`%X10C1800C`), a batch
queue `-JBC-F-INCDSTQUE, inconsistent destination queue type`. The
default log is SYS$LOGIN's (`/LOG=SIMVAX$DUA0:[SYS0.][SYSMGR]L07.LOG;`).
A printed `/DELETE` log was still on disk while its retained job stayed
in the queue (L01, L07, L09, L12), and P74's file was gone after its
retained job's DELETE/ENTRY; DELETE/ENTRY of a log's job not yet
printed left the log (L05A). So a `/DELETE` file goes when its printed
job leaves the queue (unconfirmed: the probe listed no log after its
job's deletion).

**Services (SERVICES).** `$SNDJBC`'s CREATE_QUEUE with every printer
item, with only `SJC$_PRINTER`, generic, and with no kind or device all
succeed; ENTER_FILE to a generic queue succeeds; ENTER_FILE with
FILE_COPIES 0 is `JBC$_INVPARVAL` (IOSB `%X00048114`), but FIRST_PAGE 5
and LAST_PAGE 2 are accepted (DCL's PRINT refuses them); DELETE_FORM of
a form a queue uses and DELETE_QUEUE of a generic's target are
`JBC$_REFERENCED`. Each item's bytes are in the raw log, the oracle for
subtask 14.

### A.5 What the second run showed (2026-12-09)

The second run (Part D's MORE, `prt161b.script`), SETUP to END in a
fresh login, 18:30 to 18:33: `testdata/prt161/vax/prt161b.raw` and
`prt161b.lpt` (6 MB, most of it the stopped jobs' lines). Nothing was
lost, and every case ran. Its printer file divides at `#### CASE` and
`#### DIRECT` lines.

**The FORTRAN file (M01, M13, M15, M34).** Written by CREATE/FDL and
OPEN/APPEND, each record's first byte its control (DUMP/RECORD). The
symbiont and a direct COPY send the same records (M01 and M13 differ
only in the marker's and the job's form feeds): a blank, and an unknown
control (`X`), is a line feed before the text; `0` two line feeds; `1` a
form feed; `+` a carriage return (overprint); `$` a line feed (what
differs from a blank, the line's end, an LP11's stream doesn't show); a
NUL control a carriage return, as `+`; an empty record a line feed and
nothing. A control alone is its motion with no text, and `+` alone at a
line's start sends nothing. Under `/HEADER` (M15) a `1` starts a new
page with its heading, and a heading after a page ended by a NUL or `+`
record is preceded by a carriage return. The driver's rules apply as to
other files (upper case in M13, lower case in M34).

**CONVERT to FORTRAN carriage control.** CONVERT from a carriage-return
file to a FORTRAN one puts a blank control before every record, as it
did from a VFC file (PRT161F2.DAT; M01B, M14): the source's first byte
is text, not a control. VMS's CONVERT adds the control byte whenever the
source isn't FORTRAN (a finding for govax's CONVERT).

**Forms and queue options (M02–M07).** F17's and F18's lost items:
PRT161_F's FORM_TRUNCATE is FALSE and FORM_WRAP TRUE; DEFAULT is number
0, 66 by 132, margins 0/6/0/0, stock DEFAULT, `System-defined default`,
FORM_FLAGS 2, FORM_TRUNCATE TRUE; a missing form's F$GETQUI is `""`,
`$STATUS` `%X00030001`. Q13's every option: `/FULL` shows `<Phase 161
queue>` on a line of its own, then `/BASE_PRIORITY=3
/BLOCK_LIMIT=(10,1000) /DEFAULT=(BURST,FLAG=ONE,FORM=PRT161_F
(stock=PRT161_STOCK),TRAILER=ONE) /LIBRARY=PRT161LIB /OWNER=[SYSTEM]
/PROCESSOR=PRTSMB /PROTECTION=(...) /RETAIN=ERROR /SCHEDULE=(NOSIZE)
/SEPARATE=(BURST,FLAG,TRAILER)`, wrapped before an item that would pass
the line's end (the trailing blank kept); `/OWNER_UIC=[1,4]` shows as
`[SYSTEM]`; `/DEFAULT`'s `NOFEED` isn't shown. QUEUE_FLAGS 25386312;
QUEUE_FILE_BURST TRUE, but QUEUE_FILE_FLAG and QUEUE_FILE_TRAILER FALSE
for `FLAG=ONE` and `TRAILER=ONE`; QUEUE_JOB_FLAG, _BURST, and _TRAILER
TRUE from `/SEPARATE`; JOB_SIZE_MINIMUM 10, _MAXIMUM 1000;
QUEUE_JOB_SIZE_SCHED FALSE.

**PRINT (M08, M09).** `/PARAMETERS=(ALPHA,"b c","D=1")` shows
`/PARAM=("ALPHA","b c","D=1")`. A file's own qualifiers show on its
`File:` line (`/COPIES=2 /FLAG`, `/HEADER /PAGES=(1,1) /SPACE`), and the
job's size counts copies (24 blocks).

**File items (M09A; `prt161r.mar` 7–21).** A DISPLAY_ENTRY in wildcard
mode (F$GETQUI's `"WILDCARD"`, `QUI$M_SEARCH_WILDCARD`) sets the job
context; each DISPLAY_FILE then moves to the next file, `JBC$_NOMOREFILE`
after the last (F$GETQUI `""`), and a second wildcard DISPLAY_ENTRY of
the same number is `JBC$_NOMOREENT`. A queue context (a wildcard
DISPLAY_QUEUE) and DISPLAY_JOB do the same, `JBC$_NOMOREJOB` at the end.
A non-wildcard DISPLAY_ENTRY sets none (`JBC$_NOJOBCTX`), as the system
services manual says: the first run's answer was right. Values:
JOB_STATUS 4 (holding); FILE_FLAGS 560 for `/COPIES=2/FLAG` and 776 for
`/HEADER/PAGES=(1,1)/SPACE`; FILE_PAGINATE TRUE for both; FIRST_PAGE and
LAST_PAGE 0 when not given; FILE_IDENTIFICATION `(21,1,0)`. The items'
sizes are in the raw log (JOB_COPIES, FILE_COPIES, and PRIORITY one
byte; FIRST_PAGE four; FILE_IDENTIFICATION 28 bytes).

**ALTER_QUEUE's items (`prt161r.mar` 24–35).** On a stopped printer
queue, FORM_NAME, DEFAULT_FORM_NAME, FILE_FLAG and NO_FILE_FLAG,
JOB_BURST and NO_JOB_BURST, QUEUE_DESCRIPTION, and RECORD_BLOCKING are
accepted; LIBRARY_SPECIFICATION, NO_LIBRARY_SPECIFICATION, and PROCESSOR
are `JBC$_INVITMCOD` (VMS 7.1's ALTER_QUEUE takes none of them, as its
SET QUEUE has no `/LIBRARY`, though INITIALIZE/QUEUE, a CREATE_QUEUE,
does); JOB_LIMIT is `JBC$_ITMREMOVED` (`%X00048273`, informational:
meaningless for a printer queue).

**A direct write while a queue holds the printer (M11, M12).** For a
user without SHARE (SYSTEM with it removed, and TESTER in a batch job
with TMPMBX and NETMBX), OPEN/WRITE and COPY to LPA0: are `-RMS-E-DNR,
device not ready, not mounted, or unavailable` (`$STATUS` `%X10018272`
and `%X106710A2`), ALLOCATE is `%SYSTEM-W-DEVALLOC` (`%X00000840`), and
nothing reaches the paper. SHOW DEVICE shows `Online alloc` and the owner
`SYMBIONT_1`.

**Ending a job while it prints (M20–M26).** Each job (255 copies of a
141-block file) was acted on about two seconds in, mid-copy:

- STOP/QUEUE/ABORT: the paper gets a form feed, two line feeds,
  `%JBC-F-JOBABORT, job aborted during execution`, and a form feed; the
  job is `Retained on error` with that message (the queue retaining
  all) and `Completed ... on queue`; the queue goes on, idle.
- STOP/QUEUE/REQUEUE/HOLD: the paper gets `%JBC-F-JOBREQUEUE, job aborted
  during execution and then requeued` the same way; the job is `Holding`,
  with no trace of the run.
- DELETE/ENTRY: the paper gets the JOBABORT text, and the entry is gone,
  retained or not (`%JBC-E-NOSUCHENT`).
- STOP/QUEUE (a pause): the queue is `paused` and the job `Suspended at
  block 1269` (the blocks of the copies done, 9 × 141); START/QUEUE
  resumes it where it stopped, `Printing at block 2397`, its file line
  `(printing) copy 18)` (VMS's unbalanced parenthesis).
- STOP/QUEUE/NEXT: the queue is `busy, stop pending`, and the job prints
  on; the queue stops when the job ends (here, deleted).
- STOP/QUEUE/RESET: the queue stops at once with only a form feed on the
  paper, and the job is back, `Pending (queue stopped)`, to start over.
- SET ENTRY of the printing job: `%JBC-E-EXECUTING, job executing on
  queue prevents requested operation` (`%X100480FA`).

**The printer lower case (M30–M38).** SET PRINTER/LOWERCASE gives
DEVDEPEND 1107296418, 128 more than upper case: bit 7 is lower case. A
queue started on it shows `Lowercase` among its `/FULL` items, after
`/DEFAULT=(...)`, and QUEUE_LOWERCASE TRUE; a `/LOWERCASE` job prints
(M35). The symbiont's own text is mixed case, folded only by an
uppercase driver: the banner line `Digital Equipment Corporation -
OpenVMS VAX Version V7.1` (22 digits, two blanks, 56 characters, two
blanks, 22 digits; in a job page's 132-digit border, 36 on each side);
`File _SIMVAX$DUA1:[...] (21,1,0), last revised on ..., is a 1 block
sequential file owned by UIC [SYSTEM].  The records are ...`; `Job M30
(26) queued to ... started on printer ...`; `NOTE: text` (the label in
capitals, the text as given); the burst bars `OpenVMS`; the heading's
`Page 1`; the trailer's `Qualifiers: /BURST /FEED /FLAG ...` (no
`/LOWERCASE` in it); the operator box's `Received:`, `Date    :`, and
`Operator:`; the error lines `%PSM-E-OPENIN, error opening ... as
input`, `-SYSTEM-F-NOPRIV, insufficient privilege or object protection
violation`, and `-RMS-E-FNF, file not found`. The block-font letters are
capitals either way (the user name, the file's name, `END OF FILE`,
`JOB`), and so are the user and file names in text. Each blank line of
a flag or trailer page is a single space. The file's text passes in its
own case (`Mixed Case`); the driver still drops the escape and expands
tabs (M33). TESTER's flag page has `UIC [PROT93,TESTER], under account
  at priority` (no account).

### A.6 What the third run showed (2026-12-09)

The third run (Part D's DEFS, `prt161c.script`), SETUP to END, 19:27 to
19:29: `testdata/prt161/vax/prt161c.raw`, `prt161c.lpt` (the two marker
jobs and C04's three lines), and the objects `vax/def_*.obj`, decoded
into `defined.txt`.

- **`$LPDEF`** (C01): `LP$V_CR` 0, `MECHFORM` 1 (SHOW PRINTER's
  `Formfeed`), `PRINTALL` 2, `DAVFU` 3, `WRAP` 4, `TRUNCATE` 5, `TAB` 6,
  `LOWER` 7, `PASSALL` 8, `FALLBACK` 9, `SIXELS` 10, `BITMAPPED` 11,
  `PAGE_L` bits 24 to 31 (the page length); `LP$_LP11` 1, `LP$_LA11` 2,
  `LP$_LA180` 3. So LPA0:'s DEVDEPEND, 1107296290, is page length 66,
  MECHFORM, and TRUNCATE.
- **No `$PSMMSGDEF`, `$QMANMSGDEF`, or `$SMBMSGDEF`** in VMS 7.1: each is
  `%MACRO-E-UNRECSTMT`, and its object holds nothing.
- **SET PRINTER** (C02): each characteristic set its `$LPDEF` bit in
  DEVDEPEND and nothing in DEVDEPEND2, and its opposite cleared it, each
  `$STATUS` `%X10000001`; SHOW PRINTER shows it (`Carriage_return`,
  `Fallback`, `No Formfeed`, `Passall`, `Printall`, `Tab`, `No
  Truncate`, `Wrap`). `/POLLED` is not 7.1's (`%DCL-W-IVQUAL`,
  `%X00038240`). Each SET PRINTER counts one operation in SHOW PRINTER's
  `Operations completed`, and SHOW PRINTER's characteristic lines are
  laid out with tabs.
- **A failed job's condition** (C03): SHOW ENTRY/FULL shows three lines
  under `Retained on error`, `%PSM-E-OPENIN, error opening !AS as input`,
  `-RMS-E-FNF, file not found`, `-SYSTEM-W-NOSUCHFILE, no such file`: a
  job keeps a vector of conditions, not one. F$GETQUI's
  CONDITION_VECTOR is the string `"0106109A"`, the first condition in
  hexadecimal: PSM is facility 262, and its OPENIN the shared message's
  number (govax's F$GETQUI gave the item as a number; corrected).
- **A printed `/DELETE` file** (C04): there while its job is retained
  (`Retained on completion`, its file line `/DELETE`), gone two seconds
  after DELETE/ENTRY. Decision 13's reading is confirmed.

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
SET DEVICE/SPOOLED (unless the probe shows it simple). *(After the
probe:)* it isn't simple: a spooled device's output is a directory-less
file on the intermediate disk, queued when closed (A.4), which govax's
volumes have no way to make. SET DEVICE/SPOOLED on a printer is refused,
and logged in DEVIATIONS.md.

**Decision 2 — the old PRINT goes, ECHO with it.** `verb print` and
`verb echo`, their binding, `Machine.Print`/`PrintItems`, the operator
table's entry, and `print.hlp` are removed; VMS's PRINT takes the verb.
Every procedure line using the old PRINT becomes `WRITE SYS$OUTPUT`
(quoted strings as they are; the few expressions become a DCL symbol or
`F$FAO`, or EXAMINE where a machine value is the point), so each test
keeps its meaning. STARTUP.COM's `print " "` becomes `write sys$output
""`; `testdata/dcl/vax.init` is checked for a reader and changed or
removed. SET RADIX stays (EXAMINE and DEPOSIT use it); its help no
longer names PRINT. *(As done, subtask 3: STARTUP.COM's line went, and
the microkernel writes the blank line after its banner, which a one-shot
command doesn't show, at the author's word; `vax.init` has no reader and
is eVAX's own file, so it stays as eVAX wrote it; the console has no
EXAMINE, so SET RADIX's readers are INITIALIZE/VAX's count and SHOW
STACK, and a test that needed the old PRINT to be an image types a file
instead.)* Printing a machine expression is EXAMINE's, or the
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
*(After the probe, A.4:)* The characteristics, texts, and `$GETDVI`
values are LPA0:'s on the VAX (width 132, length 66, buffer size 132
following the width, FORMFEED, TRUNCATE, no TAB so tabs are expanded,
no PRINTALL so an escape is dropped), but a govax printer is
`/LOWERCASE` by default (the second review's question 2): a host printer
prints lower case, and with VMS's uppercase-only LP11 every job would
print in capitals and a `/LOWERCASE` job would never print. DEVDEPEND
carries the bit, so it differs from the VAX's 1107296290 by it
(unconfirmed which bit: the definitions' `LP$M_LOWER`). *(The second
run, A.5:)* bit 7 (128): DEVDEPEND 1107296418 when lower case, as SET
PRINTER/LOWERCASE made it on the VAX, and a lower-case queue's `/FULL`
shows `Lowercase` and its QUEUE_LOWERCASE is TRUE. *(The third run,
A.6:)* every characteristic is its `$LPDEF` bit (`LP$M_CR` ...
`LP$M_FALLBACK`), the page length DEVDEPEND's top byte; SET PRINTER has
no `/POLLED` (7.1's DCL refuses it), so govax's has none either.

**Decision 4 — configuration.** `vax.printer.lpaN.queue`,
`vax.printer.lpaN.command`, and `vax.printer.lpaN.banner` (the
second review's answer), N 0 to 7: twenty-four reserved keys in
`configKeys`, in HELP CONFIGURATION KEYS. `.banner` is the text of the
flag and trailer pages' banner line (Decision 8). `.queue` is a host directory
(a relative one is from govax's working directory), made with its
parents, mode 0700, when a file is first put in it; its default is
`os.TempDir()`'s `govax-lpaN-queue`. `.command`'s default is `lp
%FILE%`, or on Windows `Get-Content -Path "%FILE%" | Out-Printer`. The
keys are read when a file is printed, so a change takes effect for the
next file without a restart. Only the operator (whoever edits govax's
configuration) sets them; no VMS user can. *(The author, at subtask 5:)*
each also has a default key, `vax.printer.default.queue`, `.command`,
and `.banner`, which a printer whose own key isn't set uses, so one set
of keys configures every printer alike and a printer's own keys
fine-tune it; then the platform's default. Twenty-seven keys. The
default keys make no printer exist: LPA1: to LPA7: exist only when one
of their own keys is set (Decision 3). A shared `default.queue` is
safe, a host file's name beginning with its queue's or device's
(Decision 6). A `.queue` with a leading `~/` is in the home directory,
as `vax.queue.file` is.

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
/ABORT or DELETE/ENTRY of the job kills the command. *(As built,
subtask 5:)* `%FILE%` is quoted for where it stands: bare, a quoted
word (single quotes, a quote in the path escaped); inside the command's
own double quotes, the path's `\`, `"`, `$`, and backquote escaped
(PowerShell: `` ` ``, `"`, `$`); inside its single quotes, a quote in
the path escaped. The first line of the command's standard error (or,
when it wrote none, of its standard output) is the failure's
`-GOVAX-I-REASON`; a shell that can't start is status 127, and a
command killed by a signal 128 plus the signal, as a POSIX shell
reports them. The Runner can kill a command (its whole process group
on macOS and Linux), but Decision 9's later reading (A.5) is that
ending a job leaves a command already running to finish, so subtask 11
kills one only if govax must, not when a job ends.

**Decision 6 — the queue directory's files.** A file is named for its
queue and its VMS name and type: the queue's name with each `$` made
`_` (*as built:* every character but a letter, a digit, `_`, and `-`,
in the queue's name and in the file's, so a VMS name's `$` too), a
hyphen, then the file's name and type, without version or
directory (`SYS_PRINT-MYJOB.LOG`). A file written directly to the
device (Decision 11) takes the device's name (`LPA0-MYJOB.LOG`). If a
file of that name is already there (an earlier failed print), the new
one adds `_2`, `_3`, ... to its name before the type
(`SYS_PRINT-MYJOB_2.LOG`). Each of a job's files is its own host file,
printed in order, the job's flag and burst pages in the first and its
trailer pages in the last, so a host file holds what VMS's symbiont
would have sent the device for that file. *(After the probe:)* a file's
copies, and its own flag, burst, and trailer pages, are in its one host
file; `/JOB_COUNT` prints the job's host files again, in order.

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

*(After the probe, A.4; this replaces the paragraph above where they
differ.)* The symbiont opens each file as the job's owner, not with the
system's access: a file the owner can't read, or one deleted since, is
`PSM-E-OPENIN` with its reason, written on the paper and kept with the
job, which ends `Retained on error` (with VMS's `!AS` left in SHOW
ENTRY's line, since it is VMS's text). Files are opened by file ID, so a
rename or a newer version doesn't change what prints. Its work is in two
layers, each tested on its own:

- *The device stream*, byte for byte VMS's (A.4's "The symbiont's text"
  and "Flag, burst, and trailer pages"): records prefixed by a line feed
  or, at a page's end, a form feed; each file and copy ending in a form
  feed; the form's margins, `/WRAP` and `/TRUNCATE`; `/FEED`, `/SPACE`,
  `/PAGES`, `/HEADER`, `/PASSALL`; a carriage-return file's leading form
  feeds; then the driver's rules for the device (uppercase unless
  LOWERCASE, tabs expanded, escapes dropped, the width cut). The probe's
  `prt161.lpt` is its oracle, case by case, except where the second
  review chooses govax's own text.
- *The host file* (Decision 16): that stream as host text.

The flag, burst, and trailer pages are VMS's layout with govax's own
7-row block font (5 columns by 7 rows in a 6-column cell, matching the
glyphs the probe printed; the rest drawn in the same style); the border's
letter steps A–Z per separation page and its digit is the entry number's
last (govax's rule, unconfirmed). *(Subtask 10 found VMS's rule in the
probe's output: the letter counts the files printed since the queue
started, A–Z, and the digit the jobs, 0–9.)* *(The second review:)* the banner
line, where VMS's border prints `DIGITAL EQUIPMENT CORPORATION -
OPENVMS VAX VERSION V7.1`, is `vax.printer.lpaN.banner`'s text, or when
the key is unset or empty `govax - OpenVMS VAX Version ` and the
version `F$GETSYI("VERSION")` gives (`V7.3`): the second run showed
VMS's own line in mixed case, `Digital Equipment Corporation - OpenVMS
VAX Version V7.1` (A.5), so govax's is in the same case, its own name
written as it is, and an uppercase printer prints it `GOVAX - OPENVMS
VAX VERSION V7.3`, the review's text. It is centered in the border's
digits (104 on a file's page, 132 on a job's) with two spaces on either
side, as VMS's is; when the digits don't divide evenly the extra one is
on the right (govax's rule, unconfirmed). A text longer than 100
characters is cut to 100, and a control character in it prints as a
space. The symbiont's other text is VMS's, in VMS's case (A.5); a file
flag page names the file in two double-size blocks and not the job. The configured text
is printed as given, and an `/UPPERCASE` printer's driver folds it as it
folds the rest. The burst bars stay `OPENVMS`, as VMS's. The trailer's
QUALIFIERS line names
`/LIBRARY=SYS$LIBRARY:SYSDEVCTL.TLB` as VMS's does, though govax has no
device control library.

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
*(After the probe:)* it does (JOB_RESTART TRUE). A queue's pending jobs
go by priority, then size (a printer queue schedules by size by
default), then entry. `/OPERATOR` sends OPCOM's `JBC$_REQUEST` and the
job's text and prints without pausing the queue, as the VAX did. Ending
a job while it prints (STOP/QUEUE/ABORT, /REQUEUE, DELETE/ENTRY) is
untested on the VAX (A.4); it follows the DCL Dictionary, the command
killed and the host file kept or deleted as a failure or a success would
leave it, unconfirmed unless the second run answers it. *(The second
run, A.5:)* each is as the VAX does it. The symbiont stops between
records; the host file being written gets the VMS stream's ending (a
form feed, two line feeds, `%JBC-F-JOBABORT, job aborted during
execution` or `%JBC-F-JOBREQUEUE, ...`, a form feed; only the form feed
for `/RESET`) and goes to the command, so what was printed is printed;
a file whose command is already running is left to finish. The job then
is `Retained on error` with JOBABORT (ABORT), `Holding` (REQUEUE/HOLD),
gone (DELETE/ENTRY), or `Pending` on a stopped queue (`/RESET`). A
pause stops between records and resumes there, the job `Suspended at
block n` (the blocks of its finished copies) meanwhile; `/NEXT` lets the
job finish; SET ENTRY of a printing job is `JBC$_EXECUTING`.

**Decision 10 — a failed print.** A command that can't start or exits
with a nonzero status ends the job with a new condition,
`%GOVAX-E-PRINTFAIL, host print command failed, exit status !UL` (the
style guide's "Message texts"), the file left in the queue directory;
the job's later files aren't printed, and `/RETAIN=ERROR` keeps it to be
seen. The operator console gets an OPCOM message (class PRINTER, Phase
150) naming the queue, the entry, the host file, and the command's
first line of error output. The queue stays started for the next job.
*(Subtask 4's wording:)* the OPCOM message is

    %GOVAX-E-PRINTFAIL, host print command failed, exit status 1
    -GOVAX-I-PRINTJOB, job MYJOB (queue SYS$PRINT, entry 412) not printed
    -GOVAX-I-HOSTFILE, host file "/tmp/govax-lpa0-queue/SYS_PRINT-MYJOB.LOG" kept
    -GOVAX-I-REASON, lp: Error - The printer or class does not exist.

each line a condition of govax's facility (`vmsdef.GovaxPrintFail`,
`GovaxPrintJob`, `GovaxHostFile`, messages 4 to 6), the last only when
the command wrote an error line; the job's own condition, which SHOW
ENTRY shows under `Retained on error`, is the first line's.
*(Changed in the close-out, subtask 17:)* PRINTFAIL has no `$FAO`
argument (`host print command failed`), since a job keeps its condition
without arguments and SHOW QUEUE showed `exit status !UL`; the status
is a line of its own after it, `-GOVAX-I-EXITSTATUS, the command's exit
status was 1` (message 7), when the command ran.

**Decision 11 — writing to the device.** A program or command that
opens LPAn: for output (COPY to it, OPEN/WRITE, `/OUTPUT=LPA0:`, a
`$CREATE` on it) writes records that RMS collects in the device's queue
directory, formatted as the symbiont formats a file with the default
form and no flag pages; closing it runs the device's command, as
Decision 10 says when it fails. While a started queue is on the device,
a direct open is refused as the probe shows VMS refusing it (A.3, 4).
*(After the probe, which changes both points:)* a direct write is the
driver's alone, not the symbiont's: each record on its own line by its
carriage control, no pages, no final form feed, and the device's rules
(case, tabs, escapes, width). A started queue's symbiont holds the
device allocated, so a direct open is `SS$_DEVALLOC` unless the user has
SHARE (the VAX's SYSTEM wrote freely; unconfirmed for a user without
SHARE); then both may write, each to its own host file. *(The second
run, A.5:)* without SHARE, RMS's open is `RMS$_DNR` (OPEN/WRITE's
`%X10018272`, COPY's `%X106710A2`) and ALLOCATE `SS$_DEVALLOC`.

**Decision 12 — the database.** `jobqueue`'s format becomes Version 2:
a queue gains its kind (batch, printer, and generic if kept), device,
mounted form, `/DEFAULT` and `/SEPARATE` options; a job its form,
`/JOB_COUNT`, `/OPERATOR`, `/PARAMETERS`, and the flag-page options; a
file its print options (copies, `/PAGES`, header, space, feed, passall,
delete, the per-file flag-page options); the database its forms, with
DEFAULT always present. A Version 1 file loads as Version 2 (every
queue a batch queue), and is saved as Version 2. *(The third run,
A.6:)* a job's condition becomes its vector, up to three condition
values (the symbiont's, then the reason's, as SHOW ENTRY shows them), a
Version 1 job's one condition its first. The rules tables
(`queueRules`, `jobRules`) gain what differs for a printer queue, so
they still read in one place.

**Decision 13 — SUBMIT's log.** When a batch job ends, its log is
printed unless `/NOPRINTER` or `/NOLOG_FILE`: a print job on
`/PRINTER`'s queue, or SYS$PRINT if it exists, named and owned as the
probe shows (A.3, 5), with `/DELETE` unless `/KEEP`. With no queue to
print on, the log is kept, as now. `$GETQUI`'s `JOB_LOG_SPOOL` and
`JOB_LOG_DELETE` and SHOW ENTRY/FULL follow. *(After the probe:)* the
print job has the batch job's name, owner, and `/NOTIFY`, the next
entry, the default priority, and one file, the log, `/HEADER` (with
`/DELETE` unless `/KEEP`); a failed batch job's log prints too. A
`/DELETE` file, the log's or PRINT's, is deleted when its printed job
leaves the queue: at once, or at DELETE/ENTRY when the queue retains it
(A.4's reading of L01 and P74, confirmed by the third run's C04, A.6). Deleting the print job
before it prints leaves the log.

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

**Decision 16 — the host file** (after the probe). VMS's device stream
puts a line feed *before* each record, and a form feed before the first
record of a new page; a host text file ends each line. So the host file
is the stream with each prefix moved to end the line before it: every
line ends in `\n` (`\r\n` on Windows), a page break is a form feed at
the start of the next page's first line, and a carriage return inside a
line stays as it is. The form feed that ends the job is left off (the
second review's question 4): the host's print command ends its own last
page, and a trailing one would cost a blank sheet on many host printers.
A `/PASSALL` file's bytes are written as they are.

## Part C — subtasks

Each is one commit, with tests, stopping for review.

1. **The survey** (done 2026-12-09): Part A, this plan.
2. **The probe** (done 2026-12-09): `testdata/prt161` (Part D), written
   and rehearsed, run on the simh VAX by the author through
   `ttprobe.py`; A.3 answered as A.4, and Part B adjusted (Decisions 1,
   3, 6, 8, 9, 11, 13, and a new 16). A second, short run for what the
   first left open (the second review's question 1) answered it all:
   A.5, and Decisions 3, 8, 9, and 11 settled.
3. **The old PRINT goes** (Decision 2) (done 2026-12-09): the verb,
   ECHO, the binding, `Machine.Print`, the operator entry, `print.hlp`;
   every test, STARTUP.COM, `vax.init`, and document changed;
   `multitest`'s operator test drops PRINT and ECHO.
4. **Definitions and messages** (done 2026-12-09): what the probe shows `vmsdef` lacks
   (printer device characteristics, any `SJC$`/`QUI$` item or flag),
   `GOVAX-E-PRINTFAIL` and the OPCOM text; the service macros' new
   items in bootdata if any. *(With the third run, Part D's DEFS: `$LPDEF`
   from real MACRO's object, the PSM facility from a job's condition;
   A.6.)*
5. **The host side** (Decisions 4, 5, 6, 15) (done 2026-12-09): a leaf package,
   `internal/hostprint`: the queue directory, the host file's name, the
   command and `%FILE%`, the shell, the `Runner`, deleting on success;
   the twenty-seven keys (with the default keys) in `configKeys` and
   HELP CONFIGURATION KEYS.
6. **Printer devices** (Decision 3) (done 2026-12-09): the LP class and units in
   `internal/io`, SHOW DEVICE, `$GETDVI`/`F$GETDVI`, SET PRINTER, SHOW
   PRINTER; held to the probe.
7. **The database** (Decision 12) (done 2026-12-09): Version 2, the loading of Version 1,
   forms, the printer queue's and print job's fields, the rules.
8. **Printer queues and forms** (done 2026-12-09): INITIALIZE/QUEUE `/ON` and the rest,
   START/QUEUE, STOP/QUEUE `/ABORT`, SET QUEUE, DELETE/QUEUE, SHOW QUEUE
   for printer queues; one started queue to a device; DEFINE/FORM,
   DELETE/FORM, SHOW QUEUE/FORM; `$SNDJBC`'s queue and form functions;
   held to the probe.
9. **PRINT, not yet printed** (done 2026-12-09): the verb, its qualifiers (positional
   ones included), and the file selection qualifiers; `$SNDJBC`'s job
   and file functions for print jobs; `$ENTRY` and the messages; SHOW
   ENTRY, SET ENTRY, DELETE/ENTRY of print jobs, on a stopped queue;
   `HELP PRINT`; held to the probe.
10. **The symbiont** (Decision 8) (done 2026-12-09): a job's files formatted for its form
    and options, and the flag, burst, and trailer pages; held to the
    probe's printer output byte for byte (layout; host line endings).
11. **Printing** (Decisions 9, 10) (done 2026-12-09): the manager starting print jobs,
    the command on a goroutine, its end, `/DELETE`, `/NOTIFY`,
    `/RETAIN`, a failure and its OPCOM message, STOP/QUEUE/ABORT and
    DELETE/ENTRY killing the command, `/JOB_COUNT`, restart.
12. **Writing to the device** (Decision 11) (done 2026-12-09): RMS's output to LPAn:,
    printed on close; refused while a queue has the device.
13. **SUBMIT's log** (Decision 13) (done 2026-12-09): the log printed after the job, its
    deletion, `/PRINTER=queue`, `/NOPRINTER`, `/KEEP`; held to the
    probe.
14. **`$GETQUI` and `F$GETQUI`** (done 2026-12-09): printer queues', print jobs', files',
    and forms' items, `QUI$_DISPLAY_FORM`; SHOW QUEUE and SHOW ENTRY on
    them as now; held to the probe's decoded items.
14A. **`$SNDJBC`'s print job and file items** (added by subtask 14; done 2026-12-09):
    ENTER_FILE, CREATE_JOB, ADD_FILE, and ALTER_JOB's FILE_COPIES,
    JOB_COPIES, FIRST_PAGE, LAST_PAGE, FILE_BURST, FILE_FLAG,
    FILE_TRAILER (each with `_ONE` and `NO_`), PAGE_HEADER,
    DOUBLE_SPACE, PASSALL, PAGINATE, NOTE, OPERATOR_REQUEST, a job's
    FORM_NAME, LOWERCASE, CHARACTERISTIC_NAME; a job to a printer queue
    a print job; held to the services programs' calls (`prt161q.mar`'s
    20 to 47, `prt161r.mar`'s 3 to 23). Subtask 9 meant to do them, but
    they were `JBC$_NOTSUPPORTED`.
15. **Generic queues** (kept by the review; done 2026-12-09): `/GENERIC=(...)`,
    routing, `/[NO]ENABLE_GENERIC`, SHOW QUEUE.
16. **End to end** (done 2026-12-09): a multiuser scenario: two users print on SYS$PRINT
    and a second queue on LPA1:, a held job, a failing command and its
    kept file, a batch job's log printed and deleted, govax stopped with
    a job pending and started again; SYSTARTUP_VMS.COM's commented block
    (Decision 14).
17. **The close-out** (done 2026-12-09): USERS-GUIDE.md (a section on printing, and the
    old PRINT's mentions gone), HELP for PRINT, the printer forms of
    INITIALIZE/QUEUE and the rest, SET and SHOW PRINTER, DEFINE/FORM,
    `lexicals.hlp`; VAX-VMS-INTERNALS.md (the symbiont); DEVIATIONS.md
    (the symbiont in Go; anything unconfirmed); PLAN.md; CLAUDE.md; a
    checklist for the author's hands-on printing on macOS and Windows.
18. **Listings that print on a page** (done 2026-12-10; the author's
    report after the hands-on printing): FORTRAN's and PL/I's listings
    paged 66 lines, so the symbiont's /FEED (the DEFAULT form's bottom
    margin of 6) broke each page after 60 lines and left 6 on a sheet of
    their own. They now page as the LIB$ manual's LIB$LP_LINES suggests
    and MACRO's listing does: LIB$LP_LINES (SYS$LP_LINES, else 66) less
    six, 60 lines, 57 below the heading. USERS-GUIDE.md gains the `lp`
    options that fit a line printer page on a sheet of US Letter or A4.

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
- **MORE** (M00–M39), the second run's alone (`prt161b.script`: SETUP,
  MORE, END; the second review's question 1): the FORTRAN file, now
  written by CREATE/FDL and OPEN/APPEND so each record's first byte is
  its control (and a CONVERTed copy beside it), COPYed to LPA0: and
  printed; F$GETQUI's form items again; the printer queue with every
  option (Q13, its continuation lines fixed); `/PARAMETERS` in VMS's
  syntax; a two-file job's file items by a wildcard DISPLAY_ENTRY;
  `prt161r.mar` (37 calls: the file items by a wildcard entry and by a
  queue's jobs, a specific entry's, and ALTER_QUEUE's items one at a
  time); a direct write to LPA0: while a started queue holds it, by SYSTEM
  without SHARE and by TESTER in a batch job (`prt161w.com`); the FORTRAN
  file through the symbiont; a 255-copy job stopped, requeued, deleted,
  paused, sent `/NEXT` and `/RESET`, and changed by SET ENTRY two seconds
  into printing; and LPA0: made lower case for flag, burst, trailer,
  header, and separation pages, a failed job's text on the paper, the
  form-feed and FORTRAN files, and a `/LOWERCASE` job.
- **DEFS** (C01–C04), the third run's alone (`prt161c.script`: SETUP,
  DEFS, END; subtask 4): `$LPDEF`, `$PSMMSGDEF`, `$QMANMSGDEF`, and
  `$SMBMSGDEF` assembled with `GLOBAL` (`def_*.mar`), whose objects
  `copyout.cmd` brings back and `decode.go` turns into `defined.txt`, as
  Phase 98's definition probe did; each SET PRINTER characteristic
  (`/CR`, `/FALLBACK`, `/NOFF`, `/PASSALL`, `/POLLED`, `/PRINTALL`,
  `/TAB`, `/NOTRUNCATE`, `/WRAP`) set and put back, with SHOW PRINTER and
  DEVDEPEND and DEVDEPEND2 after each; the condition vector of a job
  whose file was deleted before it printed; and a printed `/DELETE` file
  looked for while its job is retained and after DELETE/ENTRY.
- **END**: PRT161Z.COM, and the printer as it was.

The first run's flaws (A.4) are corrected in `gen.go` where they were
(Q13, Q17's `/NOLIBRARY` in a case of its own, J25, the FORTRAN file,
J01A's file items, CONTROL's jobs), so a whole run again would ask them
right; MORE asks them for the second run.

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

### The second review (after the probe, 2026-12-09)

1. **A second, short run.** The first run left open (A.4): FORTRAN
   carriage control `0`, `1`, `+`, `$`; ending a job while it prints
   (STOP/QUEUE/ABORT, /REQUEUE/HOLD, DELETE/ENTRY); a printer queue's
   `/LIBRARY`, `/PROCESSOR`, `/RECORD_BLOCKING`, `/SCHEDULE`,
   `/BLOCK_LIMIT`, `/DESCRIPTION`, `/OWNER_UIC`; F$GETQUI and
   `$GETQUI`'s file items; F17–F19's lost lines; a direct write by a
   user without SHARE while a queue holds the device. A new section of
   the same procedure, about five minutes, with a FORTRAN file written by
   a FORTRAN-style FDL from a variable-length file, a printing job slowed
   so it is still printing when stopped (simh's LP11 character time,
   `deposit lpt time`, raised for that section, or a far larger file),
   and `QUI$_SEARCH_WILDCARD` for the file items.
   *Recommendation:* yes, before subtask 10 (the symbiont); the subtasks
   before it don't depend on it.
2. **Lower case.** A govax printer `/LOWERCASE` by default (Decision 3),
   unlike VMS's LP11? *Recommendation:* yes; otherwise everything prints
   in capitals, and `/LOWERCASE` jobs never print.
3. **The flag page's banner line and burst bars.** VMS prints
   `DIGITAL EQUIPMENT CORPORATION - OPENVMS VAX VERSION V7.1` in every
   border and `OPENVMS` in the burst bars. *Recommendation:* the border's
   line `GOVAX - OPENVMS VAX VERSION V7.3`, from the version govax
   reports (`F$GETSYI("VERSION")`), and the bars `OPENVMS` as VMS's.
4. **The host file's last form feed** (Decision 16). *Recommendation:*
   leave it off; keep every other form feed.

*The answers (2026-12-09):* yes to all four, and a key more:
`vax.printer.lpaN.banner` sets the banner line's text, the recommended
line its default (Decisions 4 and 8).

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
- **2026-12-09** Subtask 2, the run. The author's first run filled the
  VAX's system disk (QMAN-E-WRITEERR, RMS-F-FUL in OPCOM); after freeing
  space (11046 blocks) the whole probe ran again from the start, one
  clean run from 17:29 to 17:40, kept as `vax/prt161.raw` and
  `vax/prt161.lpt` (1.6 MB; P80–P85's three-copy jobs are most of it).
  P70's `/LOWERCASE` job pended three minutes in WAITQ before the probe
  went on, as it should have been handled like P65's (shown, not waited
  for). Read every section against the printer's bytes, divided by the
  marker jobs (a scratch script split the file by `#### CASE`), and wrote
  A.4: the answers and the five flaws of the probe's own (Q13's `$`
  continuations, the FORTRAN file's blank controls from CONVERT, the
  jobs that printed before they could be stopped, J25's syntax, the file
  items' context), and 2 KB of terminal output lost from FORMS. Adjusted
  Decisions 1 (SET DEVICE/SPOOLED stays out), 3 (lower case), 6 (copies
  in one host file), 8 (the symbiont as the job's owner; the device
  stream and the host file as two layers; the flag pages' font and
  border), 9 (order, `/OPERATOR`, restart), 11 (direct writes are the
  driver's; SHARE), 13 (the log's job; when `/DELETE` deletes), and added
  16 (the host file). Found on the way, for govax's CONVERT later: VMS's
  CONVERT from a VFC file to FORTRAN carriage control writes the VFC
  prefix as a FORTRAN control byte (a blank) before each record. The
  second review's four questions are open.
- **2026-12-09** The second review: yes to all four, and a key more,
  `vax.printer.lpaN.banner`, the banner line's text (Decisions 4 and 8;
  24 keys). Wrote the second run: section MORE of the same procedure,
  typed by `prt161b.script` after SETUP and before END, with its batch
  job `prt161w.com` and services program `prt161r.mar` (Part D). Fixed
  the first run's flaws in `gen.go` where they were, sharing their cases
  with MORE: Q13's continuation lines (a command beginning with a tab is
  now written as a continuation), Q17's `/NOLIBRARY` (VMS 7.1 has none)
  as a case of its own, J25's `/PARAMETERS`, the FORTRAN file
  (CREATE/FDL, then OPEN/APPEND), J01A's file items (the system services
  manual says only a wildcard DISPLAY_ENTRY sets the job context
  DISPLAY_FILE needs, so the first run's NOJOBCTX was VMS's right answer
  to the probe's wrong question), and CONTROL's jobs (255 copies, the
  start looked for every 0.2 seconds). `prt161q.mar` keeps its cases as
  run, so its output stays the oracle. Rehearsed SETUP, MORE, and END
  on govax with a scratch volume (README.md).
- **2026-12-09** The second run: the author ran SETUP, MORE, and END on
  the simh VAX, 18:30 to 18:33, kept as `vax/prt161b.raw` and
  `vax/prt161b.lpt`; nothing lost. Read it all and wrote A.5: FORTRAN
  carriage control (and CONVERT's blank control from any non-FORTRAN
  source), the lost form items, Q13's options, the file items by a
  wildcard entry (NOJOBCTX was right), ALTER_QUEUE's refused items, a
  direct write without SHARE (`RMS$_DNR`), each way of ending a job
  while it prints, and the lower-case printer: DEVDEPEND bit 7, and the
  symbiont's own text in mixed case. Corrected A.4 in place (a file flag
  page names the file in two blocks, not the job; a job page's border
  carries the banner line). Settled Decisions 3 (the bit), 8 (the
  default banner `govax - OpenVMS VAX Version V7.3`, in VMS's case), 9
  (ending a job), and 11 (`RMS$_DNR`). Subtask 2 is done.
- **2026-12-09** The author: keep govax's printers lower case (the
  default banner stays `govax - OpenVMS VAX Version V7.3`, and an
  upper-case printer folds it). Subtask 3, the old PRINT's removal: the
  verb and ECHO (`console.dcl`), their binding, `Machine.Print` and
  `PrintItems`, the `DCLSymbol` hook and `numericSymbol` only PRINT
  used, the operator entry, and `print.hlp`; `hints.hlp` and `set.hlp`
  (RADIX and VERBOSE) no longer name it. PRINT and ECHO are
  `%DCL-W-IVVERB` (`TestCommands_noEcho`). At the author's word
  STARTUP.COM's `print " "` went and the microkernel writes the blank
  line after `%SYSTEM-S-INIT` itself (`exe$printinitmsg`), only when the
  console is verbose, so a one-shot command's output has none, as
  before. The tests' PRINT lines became `WRITE SYS$OUTPUT`. What that
  showed: the old PRINT counted as an image (DCL skipped the data lines
  after it, and Ctrl/Y's command ended the procedure), and WRITE is
  DCL's own, its `$STATUS` `%X00010001` (VMS 7.3, `testdata/dcl50`'s
  `probe50f.log`), not PRINT's `%X00030001`. So the tests of data lines
  and Ctrl/Y type a file for their image (`typeCommand`), and those of
  `$STATUS` expect WRITE's. The operator tests use SET RADIX;
  `TestSessionVerbose` uses a RAM disk's report; the debugger's split
  table drops ECHO and PRINT; `TestWhat159ImageTableOracle` leaves VMS's
  PRINT unproven until subtask 9; err113b's DCL2 and msg157's F29 differ
  from VMS by IVVERB until then. `testdata/dcl/vax.init`, eVAX's own
  file, which nothing reads, and `testdata/what159`'s VMS PRINT stay.
  Found: govax's `TYPE NL:` is `%TYPE-W-SEARCHFAIL`, where VMS's
  presumably types nothing (unconfirmed); a follow-up. Subtask 3 is
  done. *(Resolved the same day, below.)*
- **2026-12-09** A device that holds no files, which subtask 3 found:
  the author ran on the simh VAX (VMS 7.1) `TYPE NL:`, which typed
  nothing, `$STATUS` `%X10000001`, and `DIRECTORY NLA0:` and `DIRECTORY
  MBA1:`, each `%DIRECT-E-OPENIN, error opening NLA0:[SYSMGR]*.*;* as
  input` over `-SYSTEM-F-NOTFILEDEV, device is not file structured`,
  `$STATUS` `%X100001CC`. govax had `RMS$_DEV` from `$PARSE` for each.
  Now a device is file-structured if it is a disk or its DEVCHAR has
  `DEV$M_FOD` (`iodev.Device.FileStructured`; the null device, a
  mailbox, and a terminal aren't), and NL finds NLA0 in the device
  table. RMS's `$PARSE` of a name on one that isn't succeeds with DID 0,
  the device's own DEVCHAR in `FAB$L_DEV` and `FAB$L_SDC`, and no search
  context; `$SEARCH` finds the name once, its resultant the expanded
  name, then `RMS$_NMF` (`rms.FileDeviceFinder`, the Session's
  `DeviceFileStructured`). So TYPE.EXE opens the device: `TYPE NL:`
  types nothing, `TYPE TT:` types what is typed. Go's TYPE and DIRECTORY
  say the same (`TestTypeNullDevice`, both TYPEs). `F$PARSE("NL:")`,
  which was `""`, is now a name. The author then ran on VMS 7.1 `TYPE
  NLA0:*.*`: `%TYPE-W-OPENIN, error opening NLA0:[SYSMGR]*.*; as input`
  over `-RMS-F-WLD`, so `$SEARCH` finds a wildcard name too, and `$OPEN`
  refuses it (as govax's did once `$SEARCH` gave it; a first try that
  made `$SEARCH` fail it with `SS$_NOTFILEDEV` was taken back); and
  `F$PARSE("NL:")` `NL:[SYSMGR].;` and `F$SEARCH("NL:")` `""`, as govax
  gives them. Unconfirmed: `TYPE NLA0:*.*`'s `$STATUS` (govax
  `%X10951098`, TYPE's OPENIN).
- **2026-12-09** Subtask 4, the definitions and messages. Read the two
  runs' terminal logs and printer bytes for every message, and
  `vmsdef`'s tables for each. `vmsdef` had every `SJC$_`, `QUI$_`, and
  `JBC$_` value the probe used (the service programs assemble on govax
  with nothing undefined but their routines, so the `$SJCDEF` and
  `$QUIDEF` macros need nothing new), but no text for twelve of the JBC
  conditions the probe printed: INCQUETYP, INCDSTQUE, NOSUCHFORM,
  DUPFORM, DUPFORMNAME, INCFORMPAR, NOMOREFILE, NOMOREENT, ITMREMOVED,
  JOBREQUEUE (from the printer's bytes), and REQUEST, with its three
  parameters (taken to be `!AS`, unconfirmed); and INVITMCOD's text,
  Phase 158's unconfirmed "invalid item code", is VMS's "invalid item
  code or option code". Added them (`jbcmessages.go`), and
  `TestJBCMessagesAsVMS` now holds the JBC messages to this probe's
  terminal logs too (a text with parameters matched as a pattern; 35 or
  more checked). QUEMAN's INVFORNAM, `%X10FB801C` (F14), is
  `vmsdef.QuemanInvForNam`. govax's own: `GOVAX-E-PRINTFAIL, host print
  command failed, exit status !UL`, and the OPCOM message's two lines
  after it, `-GOVAX-I-PRINTJOB, job !AS (queue !AS, entry !UL) not
  printed` and `-GOVAX-I-HOSTFILE, host file !AS kept`, then
  `-GOVAX-I-REASON` with the command's first error line (Decision 10's
  wording; `TestPrintingMessages`). What neither run showed:
  `DEVDEPEND`'s bits for every printer characteristic but lower case
  (bit 7); FORMFEED and TRUNCATE are bits 1 and 5, in an order the runs
  don't settle; the PSM facility's number, which SHOW ENTRY needs to
  show a job's `%PSM-E-OPENIN`; and the QMAN facility's. No manual here
  has `$LPDEF`, so, as Phase 98 did for `$SJCDEF`, a third, short run
  asks real MACRO: section DEFS (`prt161c.script`: SETUP, DEFS, END)
  assembles `$LPDEF`, `$PSMMSGDEF`, `$QMANMSGDEF`, and `$SMBMSGDEF` with
  `GLOBAL` (`def_*.mar`; `copyout.cmd` brings the objects back,
  `decode.go` writes `defined.txt`), sets each SET PRINTER
  characteristic and puts it back with DEVDEPEND after each, shows a
  failed job's condition vector, and settles when a printed `/DELETE`
  file goes (Decision 13's unconfirmed reading). Rehearsed SETUP, DEFS,
  and END on govax with a scratch volume. Waiting on the author's run;
  then `defined.txt` goes into `vmsdef` (`gen -values`), `$LPDEF` into
  govax's macro library (`mkdefs`) and `DefinitionFamilies`, and the
  PSM messages into the tables.
- **2026-12-09** Subtask 4, the third run: the author ran SETUP, DEFS,
  and END on the simh VAX, 19:27 to 19:29 (`vax/prt161c.raw`,
  `prt161c.lpt`), and `copyout.cmd` and `decode.go` after it; what it
  showed is A.6. `$LPDEF`'s 31 names went into `vmsdef`'s Symbols (`gen
  -values testdata/prt161/defined.txt`), into govax's macro library
  (`mkdefs` reads the list; `go generate ./internal/bootdata`), and into
  the FORTRAN and PL/I definition modules (`DefinitionFamilies`'s
  `$LPDEF`); `TestDefinitionProbeObjects` now assembles `def_lp.mar` with
  govax's macros and finds real MACRO's object, record for record. The
  three message macros VMS 7.1 doesn't have, so the PSM facility came
  from C03's condition, `%X0106109A`: `vmsdef.PSMFacility` (262) in
  `otherFacilities`, and `PSMOpenIn`, the shared OPENIN in it, which
  formats as SHOW ENTRY showed it, `!AS` and all
  (`TestPrintingMessages`). QMAN's number stays unknown, and nothing
  needs it: QUENOTSTART is OPCOM's text, which subtask 8 writes as the
  probe shows it. Found and fixed: F$GETQUI's CONDITION_VECTOR, a number
  in govax, is VMS's eight hexadecimal digits of the first condition
  (`FormHex`; `TestItemForms`, `TestItemText`). For later subtasks: a
  job's condition is a vector of three (Decision 12, subtask 7); SET
  PRINTER has no `/POLLED` in 7.1, counts one operation, and SHOW
  PRINTER's lines use tabs (subtask 6); C04 confirmed Decision 13's
  `/DELETE` timing. Subtask 4 is done.
- **2026-12-09** Subtask 5, the host side. The author added default
  keys: `vax.printer.default.queue`, `.command`, and `.banner`, which a
  printer without its own key uses before the platform's default
  (Decision 4; 27 keys); they make no printer exist. Wrote
  `internal/hostprint`, a leaf: the keys (`Keys`, `Key`, `DefaultKey`),
  `Configured` (a unit's own keys only), `Resolve` (own key, default
  key, platform default, read through a `Settings` function its caller
  gives, so the package imports nothing; `~/` and relative directories
  made absolute), `HostFileName` and `Printer.Create` (the queue
  directory made 0700 with its parents, the file 0600 and new, `_2`,
  `_3` when the name is taken; any character but a letter, a digit,
  `_`, or `-` made `_`, the file's name's `$` too, so the shell sees
  none of a user's text), `Printer.CommandFor` (`%FILE%` in any case,
  quoted for the shell where it stands, Decision 5's note), the
  `Runner` (`ShellRunner`: `/bin/sh -c` or PowerShell, in the queue
  directory, no standard input, output kept to 4 KB for the first error
  line, cancellation killing the process group; `Recorder` for tests),
  and `Printer.Print`, which deletes the file when the command
  succeeds. Tests: each key's fallback, the names, the modes, the
  quoting for sh and PowerShell, and real commands through `/bin/sh`
  (`cp` from a directory named with a space, both quotes, `$`, and a
  backquote, the file bare, in double quotes, and in single quotes; a
  failure's status and error line, the file kept; a canceled `sleep`
  killed). The keys are in `configKeys` (`hostprint.Keys`) and HELP
  CONFIGURATION KEYS's new "Printers" (each unit's keys described once
  as `vax.printer.lpaN.FIELD`, which `TestConfigKeysHaveHelp` accepts).
  Settled with the author's change: Decision 5's killing of a command
  against Decision 9's later reading (a running command left to
  finish), noted for subtask 11. Not tested here: PowerShell's commands
  on a Windows host (the quoting is tested as text; the real-command
  test runs Copy-Item there), for the close-out's Windows checklist.
  Subtask 5 is done.
- **2026-12-09** Subtask 6, the printer devices. `internal/io` has the
  class `DeviceClassLP` (`DC$_LP`, 67, "printer"), its types LP11, LA11,
  and LA180 (the `DT$_` codes, which are `$LPDEF`'s `LP$_`), and
  `StatusOnline` (`UCB$M_ONLINE`, 16), which a printer is given when it
  is defined, as VMS 7.1's LPA0:'s STS was (DEFINE/DEVICE has no
  qualifier for a status). STARTUP.COM defines LPA0: always, and LPA1:
  to LPA7: each when one of its own keys is set (`F$CONFIG`, an empty
  value not set, as `hostprint.Configured` reads them; the default keys
  make none), at startup, so a new unit's key takes a restart (HELP
  CONFIGURATION KEYS says so): DEVCHAR 134479875, DEVCHAR2 512,
  DEVBUFSIZ 132, owner [1,4], DEVDEPEND 1107296418, VMS 7.1's LPA0: with
  `LP$M_LOWER` (Decision 3). `F$GETDVI`'s VPROT of a printer is VMS's
  `SYSTEM=RWED, OWNER=RWED, GROUP, WORLD` (`printerProtection`); its
  other items were already read from the device record. SHOW DEVICE/FULL
  of a printer is VMS's layout (`showRecordDeviceFull`, "Printer", the
  page row, and the three characteristic lines with VMS's tabs,
  `printerLines`); SHOW PRINTER is the same display, with `/OUTPUT`.
  Corrected on the way, as D01 and probe 2 show them: SHOW DEVICE/FULL of
  a record device (a terminal, a mailbox, NLA0:, a printer) has a blank
  line before and after it, as VMS's has, which govax's hadn't (a disk's
  layout, approximate already, is as it was); and SHOW DEVICE leaves
  `$STATUS` `%X10000001` after a listing, where govax's was
  `%X00030001`. SET PRINTER (`corevms`'s `lpsettings.go`, as SET
  TERMINAL's `ttsettings.go`): the switches (`dclcmd.PrinterSwitches`,
  each its `LP$M_` bit, /FF MECHFORM, /UPPERCASE /NOLOWERCASE), the type
  qualifiers, /PAGE 1 to 255 into DEVDEPEND's top byte, /WIDTH 0 to
  65535 into the width and the buffer size (D12); OPER (`ruleSetPrinter`,
  a command rule); a printer allocated to another job is
  `SS$_DEVALLOC` without SHARE; each SET PRINTER counts one operation;
  `$STATUS` `%X10000001`; no /POLLED. Tests (`internal/dclcmd`'s
  `printer_oracle_test.go`, on `consoletest.NewSystem`): D01 to D03 and
  C02 replayed command by command against the logs (LPA0: made upper
  case first, as the VAX's was), D12 and D13's SET and SHOW PRINTER
  without their copies' operations, the units from their keys
  (isolated), every switch and type through the grammar, and the
  refusals. HELP SET PRINTER and SHOW PRINTER are written now, since
  `TestEveryQualifierHasHelp` holds every qualifier to a help line (the
  close-out may extend them); SHOW DEVICES's help, USERS-GUIDE.md's
  devices, and VAX-VMS-INTERNALS.md's 11.8 name the printers. Unconfirmed
  (VMS 7.1 was seen only to succeed): SET PRINTER without OPER,
  `%SET-W-NOTSET` over `-SYSTEM-F-NOPRIV`; SET PRINTER and SHOW PRINTER of a
  device that isn't a printer, NOTSET over IVDEVNAM and IVDEVNAM, as SHOW
  TERMINAL of a disk; /LOG, taken and silent; /UNKNOWN, type 0, shown
  "unknown"; /PAGE and /WIDTH's ranges, the DCL Dictionary's. Found and
  fixed: subtask 5 left `corevms`'s `TestNoUncheckedHostAccess` failing,
  `hostprint`'s `Printer.Create` and `ShellRunner.Run` not in its list of
  reasons; they are, with theirs. Subtask 6 is done.
- **2026-12-09** Subtask 7, the database. `jobqueue.Version` is 2. A
  queue has a `Kind` (BATCH, PRINTER, GENERIC; a Version 1 file's are
  batch) and a printer queue's fields: `Device`, `Form` (mounted) and
  `DefaultForm` (both DEFAULT when new), `Defaults` (/DEFAULT's NOFEED and
  FLAG, BURST, TRAILER as `Pages`: DEFAULT, NONE, ALL, ONE), `Separate`,
  a generic queue's `Generic` list, `NoEnableGeneric`, `Processor`,
  `NoRecordBlocking`, `NoSizeSchedule`, `BlockMinimum`/`BlockMaximum`,
  and `Lowercase` (the printer's, which the manager records when it
  starts the queue; subtask 8). `Queue.check` keeps each kind to its own
  fields (a printer or generic queue's job limit 1, no working-set or CPU
  values, as DCL's CONFLICTs say). A job has its `Form`, `Characteristics`
  (now kept: a job waits for them), `JobCount`, `Operator`, `Lowercase`,
  and the job-wide `Feed` (a `Switch`: DEFAULT, OFF, ON, VMS's value and
  `_EXP` bits) and `Flag`, `Burst`, `Trailer`; a file its `Blocks`,
  `Copies`, `FirstPage`/`LastPage`, `Header`, `Space`, `Passall`,
  `Delete`, and its own `Feed`, `Flag`, `Burst`, `Trailer`. A job's
  condition is `Conditions`, up to three (`Condition()` the first;
  `FinishVector`, which `Finish` calls with one), and `$GETQUI`'s
  CONDITION_VECTOR returns all three; SHOW ENTRY shows each, `%` then
  `-`. Forms (`forms.go`): DEFAULT always there; `DefineForm` and
  `DeleteForm` with F02 to F22's answers (DUPFORMNAME, DUPFORM for number
  0 too, INVFORNAM, INCFORMPAR for margins past the page, a change of a
  name with its own number), the DCL Dictionary's ranges, and its rules
  that /WRAP and /TRUNCATE conflict and a used form's stock can't change
  (`JBC$_STKNOTCHANGE`); `Form.SetWrap` turns truncation off, as
  PRT161_F's /WRAP did. A Version 1 file (`version1.go`) is read with its
  job's `condition` made the vector's first, DEFAULT added, and is saved
  as Version 2; a Version 2 file with `condition` is refused. The rules:
  `CreateQueueOf` (an existing queue of another kind `JBC$_INCQUETYP`, as
  INITIALIZE/QUEUE/BATCH of a printer queue was); `StartQueue` of a
  printer queue with no device `SS$_IVDEVNAM`, and of one whose printer a
  started (or paused, or stopping) queue holds `SS$_DEVALLOC`
  (`DeviceQueue`; `Check` refuses two started queues on one printer);
  a missing form `JBC$_NOSUCHFORM`, a generic queue's missing queue
  `JBC$_NODSTQUE` and batch queue `JBC$_INCQUETYP`; DELETE/QUEUE of a
  generic queue's queue `JBC$_REFERENCED`; STOP/QUEUE/RESET of a printer
  queue requeues its printing job (M26) where a batch queue's ends with
  QUERESET; SET ENTRY/REQUEUE and STOP/QUEUE/REQUEUE between a printer
  (or generic) queue and a batch queue `JBC$_INCQUETYP`; `Submit` gives
  a job on a printer queue its queue's default form. `print.go`: a
  printer queue suits a job when the job's form's stock is the mounted
  form's, the queue has the job's characteristics (any queue checks
  those), it prints lower case if the job is `/LOWERCASE`, and the job's
  size (`Job.Size`, blocks times copies times job count) is within
  `/BLOCK_LIMIT`; `NextJob` takes the suited pending job of highest
  priority, then (scheduling by size) the smallest, then the first
  submitted, and a generic queue starts none; `PendingReasons` gives
  PENDING_JOB_REASON's bits (corevms's `$GETQUI` now uses it), a
  mismatch before the queue's state, as J14, J16, and J23 named theirs on
  a stopped queue; `Order` lists pending jobs the same way, those waiting
  for their stock last (J46). Tests (`print_test.go`): the forms against
  F01 to F15 and M02, the queues against QUEUES and GENERIC, the jobs'
  order against J46, the reasons, the moves, the reset, the vector, a
  Version 1 file read and saved, and every field written and read back.
  Unconfirmed, govax's choices: a form number past 9999 is
  `JBC$_INVPARVAL` (VMS 7.1 took 1000); a page of one line or column is
  allowed; a redefinition keeps the attributes it doesn't give; a job's
  use of a form counts for STKNOTCHANGE and REFERENCED as a queue's did;
  a job for a generic queue gets form DEFAULT; whether VMS sets
  PEND_QUEUE_STATE beside a mismatch's bit; that only a stock mismatch
  sorts a job last (J46's one case); and a job's characteristics checked
  on a batch queue too. USERS-GUIDE.md's `vax.queue.file`, HELP
  CONFIGURATION KEYS, and VAX-VMS-INTERNALS.md's database paragraph say
  what the file now holds. Subtask 7 is done.

- 2026-12-09 — **Subtask 8, printer queues and forms.** INITIALIZE/QUEUE
  without `/BATCH` makes a printer queue (`dclcmd`'s `InitializeQueue`
  picks the kind; corevms's `CreateQueue(name, kind, start, set)`), with
  `/ON`, `/DEFAULT`, `/SEPARATE`, `/FORM_MOUNTED`, `/[NO]RECORD_BLOCKING`,
  `/SCHEDULE`, `/BLOCK_LIMIT`, `/[NO]ENABLE_GENERIC`, `/PROCESSOR=PRTSMB`,
  and `/LIBRARY` (`printqueues.go`); START/QUEUE and SET QUEUE take them
  too, SET QUEUE without `/ON`, `/LIBRARY`, `/PROCESSOR` (IVQUAL, Q17,
  Q18). CONSOLE.DCL's two `disallow ... /conflict`s give Q15's, Q16's,
  and Q20's `%DCL-W-CONFLICT` naming the qualifier VMS named. START of a
  printer queue (jobqueue's `StartQueueOn`, corevms's `startQueue`)
  finds the device through its logical names, a `node::` of this node
  dropped: missing `NOSUCHDEV`, no device or not a printer `IVDEVNAM`, a
  printer another started queue holds `DEVALLOC`, compared by the
  physical name the queue keeps (`Queue.Printer`), and the printer's
  `LP$M_LOWER` kept as `Lowercase`. A refused START records the node, as
  VMS's did (Q04's `on SIMVAX::LPA0:` after it): jobqueue's new `Kept`
  refusal is saved by `Update` and returned, and `queueNotStarted` sends
  OPCOM's two messages (QUENOTSTART, then the reason) from
  QUEUE_MANAGE; INITIALIZE/QUEUE/START does the same (Q08). A change that
  gives a queue another kind's attributes (SET QUEUE/JOB_LIMIT of a
  printer queue, `$SNDJBC`'s DEVICE_NAME on a batch queue) keeps the rest
  and is `JBC$_ITMREMOVED`, also a `Kept`. STOP/QUEUE/ABORT and
  `/REQUEUE` without `/ENTRY` act on the queue's executing job
  (`executingEntry`), none `JBC$_NOSUCHJOB`. SHOW QUEUE shows each kind
  as VMS 7.1 did (`queueHeading`, `queueAttributes`): a printer queue's
  device without a node until a start was tried, its mounted form and
  `/DEFAULT`'s `FORM=` with their stocks when another name, `Lowercase`,
  no `/JOB_LIMIT`; `/RETAIN` alone for every job's retention, batch
  queues' too; the attributes wrapped as M05 and M38Q wrapped them (an
  attribute whole when it fits, a list in parentheses broken after a
  comma, `attributePieces`); `/DEVICE[=PRINTER]`, `/GENERIC`, and
  `/BATCH` choose kinds. DEFINE/FORM, DELETE/FORM, SHOW QUEUE/FORM
  (`dclcmd/forms.go`, corevms's `forms.go`) with F01 to F22's answers:
  QUEMAN's INVQUAVAL for `/LENGTH` and `/WIDTH`, INVFORNAM, `/WRAP`
  applied before `/TRUNCATE`, DELETE's SEARCHFAIL and NOTDELETED.
  `$SNDJBC` (`sndjbcprint.go`): CREATE_QUEUE without BATCH a printer
  queue, the printer queue and form items, DEFINE_FORM and DELETE_FORM
  (by name or number), ALTER_QUEUE's LIBRARY_SPECIFICATION and PROCESSOR
  `JBC$_INVITMCOD` as VMS 7.1's. Help for every new qualifier, DEFINE
  /FORM and DELETE /FORM topics. Tests: `dclcmd`'s
  `printqueue_oracle_test.go` replays F01 to F16 and F20 to F22, Q01,
  Q03, Q04, Q08 to Q12, Q13B, Q15 to Q22 (OPCOM's time masked; the
  probe's harness now joins a command echo wrapped at 132), M05 and M06
  less `/LIBRARY`, and M38Q's wrap; corevms's `TestSndjbcForms`; the
  batch probe's cases 46 to 48 (INITIALIZE, SHOW, DELETE of a printer
  queue) now VMS's, `queueDifferences` empty. Differences, Decision 1:
  `/LIBRARY=name`, `/SEPARATE=RESET=`, a form's `/SETUP` or
  `/PAGE_SETUP` naming a module, and a `/PROCESSOR` other than PRTSMB are
  `JBC$_NOTSUPPORTED` (VMS 7.1 took F15's `/SETUP=PRT161MOD`).
  Unconfirmed, govax's choices: START of a device that isn't a printer
  `IVDEVNAM`; SET QUEUE of another kind's qualifiers `ITMREMOVED`; OPCOM
  classes CENTRAL and PRINTER for QUENOTSTART; `Lowercase` before
  `/NOENABLE_GENERIC`, and `/NORECORD_BLOCKING` after `/PROTECTION`; a
  `/BLOCK_LIMIT` with no minimum shown as its maximum alone; a started
  generic queue's heading without a state (G01's) and a paused one's
  with it; SHOW QUEUE of kinds none of the queues named has prints
  nothing; `/DEVICE=SERVER` and `TERMINAL` choose none; a form number
  past 9999 and a `/MARGIN` keyword it hasn't are QUEMAN's INVQUAVAL and
  DCL's IVKEYW. Subtask 8 is done.
- 2026-12-09 — **Subtask 9, PRINT, not yet printed.** PRINT
  (`dclcmd/print.go`, CONSOLE.DCL's `verb print`): the file qualifiers
  positional (given after a file, that file's; before the files, every
  file's), the job's own, the file selection qualifiers, `/REMOTE` a
  CONFLICT. The default queue SYS$PRINT, `/DEVICE` the same as `/QUEUE`.
  The first file defaults to .LIS, each next one to the type of the one
  before it (`findJobFiles`); a missing file is `%PRINT-E-OPENIN` and is
  passed over, all missing `%PRINT-F-CREJOB` over the file's RMS
  condition. `$ENTRY` and the message, the pending line naming the
  queue's stopped state or the job's mismatches (form/stock,
  "characterstic", lowercase; `jobqueue`'s `PendingReasons`). A job's
  blocks are its files' used blocks (`JobFile.Blocks`); its options are
  VMS's from the probe: `/BURST`, `/FLAG`, `/TRAILER`, `/FEED` given
  before the files are the job's, and also its file's when it has one;
  `=ONE`; `/PAGES=n`, `(m,n)`, `(m,"")`, the last shown without its
  closing parenthesis as VMS 7.1 showed it; `/COPIES`, `/JOB_COUNT`,
  `/PRIORITY` out of range `%PRINT-F-INVQUAVAL` with the value as
  typed; `/FORM` by name or number, a missing one `JBC$_NOSUCHFORM`;
  `/CHARACTERISTICS`; `/RETAIN`; `/NORESTART`; `/OPERATOR`;
  `/LOWERCASE`. SHOW ENTRY and SHOW QUEUE of print jobs: the Blocks
  column, a name past 15 characters on its own line, the job's and each
  file's options in VMS's order and wrap (`printJobOptions`,
  `printFileOptions`), `On stopped printer queue`, and the pending
  reasons. SET ENTRY takes PRINT's options (a file option for every
  file; `/DELETE` `JBC$_INVITMCOD`, as J94 showed). Two fixes on the way:
  a keyword-typed qualifier's value (`/BURST=ONE`) is `Result.Keyword`,
  not `String`, and a list value's element that opens parentheses
  (`/PARAMETERS=(A,(D=1,E=2))`) is `%DCL-W-VALREQ` alone, as VMS 7.1
  gave it (`dcl`'s `bareError`). HELP PRINT, and SET ENTRY's new
  qualifiers. Tests: `dclcmd`'s `TestPrintJobsOracle` replays J01 to
  J46, J46 to J70, J70 to J94, and J60 to J64 but for F$GETQUI (subtask
  14) and J74's header line, whose extra quote shows a DCL expression
  difference (DEVIATIONS.md); its files written as the probe wrote them,
  by OPEN/WRITE, so their blocks are VMS's. err113b's DCL2 and msg157's
  F29 are VMS's now. Differences, Decision 1: `/SETUP` is
  `JBC$_NOTSUPPORTED` (J24 prints without it, J84 sets none).
  Unconfirmed: SET ENTRY's refusal of a value is PRINT's INVQUAVAL; the
  intervening jobs' plural; a one-file job's `=ONE`; `/PAGES=(1,n)`
  shown so. Subtask 9 is done.
- 2026-12-09 — **Subtask 10, the symbiont.** A new leaf package,
  `internal/symbiont`, knowing nothing of RMS or the queue manager: a
  `Job` carries its files as `Reader`s of records (data, a print file's
  prefix and postfix bytes) and the facts its pages print; `Printer`
  keeps a queue's counts. Two layers (Decision 8). The device stream:
  `text.go` lays records on the form's pages by their carriage control
  (no motion before a page's first record, a line feed before the rest,
  a form feed past the page's lines; top margin lines `" "`, the left
  margin, /WRAP's lines counted, /TRUNCATE, /SPACE, /PAGES, /NOFEED,
  /HEADER's line with the name, date, and page and its carriage return;
  a return a record asks for sent only before a record that doesn't move
  the paper; FORTRAN's controls; a carriage-return file's leading form
  feed as its motion); `pages.go` the file and job flag, burst, and
  trailer pages in `font.go`'s block letters; `driver.go` the LP
  driver's capitals, tabs, escapes, NULs, and width; `printer.go` a
  job's placement of pages and copies, an open failure's lines ending
  the job. The host file (`host.go`, Decision 16): each line ended,
  `\r\n` on request, a page break a form feed starting the next line,
  the job's last left off, a /PASSALL file's bytes untouched.
  Found on the way, from the probe's bytes: the border's digit is not
  the entry's last but a count of the jobs since the queue started
  (0–9), as the letter counts the files (A–Z); a queue's start sends a
  form feed only if something printed since the last start; /PAGES
  ending a file sends the form feed and the next page's top margin, and
  no closing form feed; a wrapped line's end returns the carriage; an
  empty record still gets the left margin; the heading is indented by
  it; a job flag page is the form's lines less one. Tests:
  `TestSymbiontFirstRun` replays P01 to P77 and `TestSymbiontSecondRun`
  M13 to M15 and M30 to M38 (the lower-case printer), every marker job
  and queue restart with them, each case's bytes held to `prt161.lpt`'s
  and `prt161b.lpt`'s but the minutes in the pages' times; P63 and P71
  are skipped (DEVIATIONS.md; *P63 resolved in Phase 211*); `TestHostFile` the host layer.
  Unconfirmed (DEVIATIONS.md): a file with no carriage control printed
  as a carriage-return file; flag and trailer pages once per file of
  each /JOB_COUNT copy, job pages once around them; the burst bars'
  count on other widths, `(W−22)/9`; the trailer's `EOJ` short form; the
  glyphs C G H Q U V W Z and the punctuation, govax's own; the heading's
  date column, 71. Reading the files through RMS and the queue
  manager's use of it are subtask 11's. Subtask 10 is done.
- 2026-12-09 — **Subtask 11, printing.** `corevms/printjobs.go`: the
  job controller's `settleJobs` gives a printer queue's job to
  `startPrintJob`, which reads its files through RMS
  (`rms.MountTable.ReadPrintFile`, new: by file ID, as the job's owner,
  whose R is checked; each record with its VFC bytes, and the facts the
  flag pages print) and has the queue's symbiont lay them out
  (`System.printers`, one per queue, made afresh when the queue starts
  from stopped, so the border's letter and digit start again). What it
  makes is divided into host files, one per file of each /JOB_COUNT copy
  (`symbiont.Piece.Copy`, new), each written to the queue directory in
  turn and printed by `hostprint` on a goroutine; the job controller
  learns of a command's end at its next look at the time
  (`pollPrintJobs` from `pollQueueTimer`) and prints the next, or ends
  the job: SS$_NORMAL, /DELETE's files deleted and /NOTIFY told; a
  failed command `GOVAX-E-PRINTFAIL`, its host file kept, the OPCOM
  message of Decision 10 to the CENTRAL and PRINTER operators; a file
  that couldn't be opened `PSM-E-OPENIN` and its reason
  (`SS$_NOSUCHFILE`, `SS$_NOPRIV`) as the job's condition vector, the
  lines printed in its place. A job ended while its command runs (ABORT,
  REQUEUE, DELETE/ENTRY, RESET) lets the command finish and prints no
  more; a paused queue holds its job between host files; a session's
  end cancels the commands and requeues the jobs (/RESTART, Decision 9).
  /OPERATOR's `%JBC-I-REQUEST` goes to the operators as the job starts,
  VMS's P86 text. The runner is the System's (`PrintHost`, from
  `Machine.PrintRunner`): cmd/govax gives the host's shell; with none, a
  console a test makes writes no host file and runs nothing, so no test
  can print (Decision 15, made safe by default). Tests: `dclcmd`'s
  `TestPrintJob*`, with a runner that keeps each host file: one file;
  two files twice with /FLAG (four host files, letters A–D); a failure
  and its kept file; a file deleted before its job printed; /DELETE and
  /NOTIFY; STOP/QUEUE/ABORT and DELETE/ENTRY while printing; /OPERATOR.
  Unconfirmed (DEVIATIONS.md): the symbiont formats a whole job when it
  starts, so an operation ending a job never finds it between two
  records, and the host file being printed doesn't get VMS's
  `%JBC-F-JOBABORT` ending; /DELETE's files are deleted by the job
  controller, only when the whole job printed; a file deleted since it
  was queued is `SS$_NOSUCHFILE`; the flag pages' words for record
  formats other than VFC print files. Subtask 11 is done.
- 2026-12-09 — **Subtask 12, writing to the device.** `symbiont.Direct`:
  a direct write's device stream, each record moved by its carriage
  control (the first too), a return sent only before a record that
  doesn't move the paper, no pages and no final form feed; held to the
  second run's bytes before its first marker (OPEN/WRITE's record and
  COPY of both FORTRAN files, M01 and M01B; `TestDirectWrites`).
  `corevms/printdirect.go`: a printer is a record device
  (`OpenRecordDevice`), so a program's `$CREATE` of LPA0: (TYPE.EXE's
  /OUTPUT, a SYS$OUTPUT on it) collects its records; DCL's OPEN/WRITE
  takes it through `OpenPrinterFile` (`dclshell`'s `printerStream`); COPY
  to it reads each file by ID with its carriage control
  (`CopyToPrinter`, `dclcmd`'s `copyToPrinter`). Closing writes the
  records as host text to `LPAn-NAME.TYP` in the queue directory (the
  name RMS's FAB gave, through the new `rms.NamedRecordDevice`;
  `LPA0-OUTPUT` for none) and runs the command; a failure goes to the
  operators without a job line. A started queue's symbiont holds its
  printer (`holdPrinters`, from `settleJobs`): allocated, owner
  `"SYMBIONT_1"` (`iodev.Device.Holder`, new), as M12's SHOW
  DEVICE/FULL showed; let go when the queue stops. Without SHARE, COPY
  and OPEN/WRITE are `RMS$_DNR` (`%X106710A2`, `%X10018272`) and
  ALLOCATE `DEVALLOC`, as M11; with SHARE each writes its own host file.
  `$STATUS` as A.4's: COPY `%X00000001`, CLOSE `%X00010001`, TYPE
  `%X10000001`. Test: `dclcmd`'s `TestPrintDirect`. Unconfirmed or
  different (DEVIATIONS.md): the owner's PID is 0 (VMS's SYMBIONT_1 is a
  process) and its reference count 0; `SYMBIONT_n` is the unit plus one;
  a program's records are taken as carriage-return records whatever its
  FAB's RAT; the printer's protection isn't checked; the host file of a
  direct write begins with an empty line, the first record's line feed;
  the Go utilities' own /OUTPUT (DIRECTORY/OUTPUT=LPA0:) is still
  `RMS$_DNR`. Subtask 12 is done.
- 2026-12-09 — **Subtask 13, SUBMIT's log.** A batch job's end
  (`afterJob`) enters its log's print job (`printLog`): unless
  `/NOPRINTER` or `/NOLOG_FILE`, on `/PRINTER`'s queue, else SYS$PRINT
  if it is there and prints; the batch job's name, user, and `/NOTIFY`,
  priority 100, the queue's default form, one file, the log, `/HEADER`,
  with `/DELETE` unless `/KEEP`; a failed job's log too. A log not
  printed is deleted only for `/NOKEEP`. SUBMIT checks `/PRINTER`'s
  queue in the database's update: not there `JBC$_NODSTQUE`, not a
  printer's or generic `JBC$_INCDSTQUE` (`%X10C1800C`, L10 and L11);
  bare `/PRINTER` is SYS$PRINT (BAT98's G15). The job keeps the queue
  (`jobqueue.Job.LogQueue`): SHOW ENTRY's `/PRINT=PA` (L05),
  F$GETQUI's LOG_QUEUE, $SNDJBC's `SJC$_LOG_QUEUE`; `SJC$_LOG_DELETE`
  and `NO_LOG_DELETE` now set `/KEEP` too. A printed `/DELETE` file now
  goes when its job leaves the queue, not when it ends: a job ending
  well on a printer queue is `Printed`; the database notes each printed
  job it removes (`TakeReleased`), and `updateJobs` deletes their
  `/DELETE` files after the write (`deletePrinted`), so a retained
  job's file stays until DELETE/ENTRY (C04), and an unprinted job's
  deletion leaves its file (L05A). Tests: `dclcmd`'s
  `TestBatchLogPrinted` (L01 to L04, L08, L09), `TestBatchLogPrinter`
  (L05, L05A, L10, L11), `TestBatchLogPrints` (the log printed through
  the capture runner, `/NOTIFY`, retained, deleted at DELETE/ENTRY).
  Unconfirmed (DEVIATIONS.md): bare `/PRINTER` isn't shown as `/PRINT=`;
  a log whose queue went away is kept; `SJC$_LOG_QUEUE` on an existing
  job isn't checked; a failed print job keeps its `/DELETE` files.
  Subtask 13 is done.
- 2026-12-09 — **Subtask 14, `$GETQUI` and `F$GETQUI`.** DISPLAY_FORM
  (`quiDisplayForm`): by name, by number (0 is DEFAULT), or a wildcard
  search in order of name to `JBC$_NOMOREFORM`; a missing form
  `JBC$_NOSUCHFORM`; F$GETQUI takes a number for it too. The printing
  items (`corevms/getquiprint.go`), each in VMS 7.1's size: a form's
  (FORM_LENGTH and its top and bottom margins a byte, its width and
  left and right margins a word, FORM_FLAGS); a printer or generic
  queue's QUEUE_FLAGS (PRINTER or GENERIC, /DEFAULT's FILE_PAGINATE and
  file pages, /SEPARATE's job pages, RECORD_BLOCKING, JOB_SIZE_SCHED,
  GENERIC_SELECTION, SWAP: Q02's 29500416, M07's 25386312), DEVICE_NAME,
  the forms and their stocks (DEFAULT for a generic queue, as service 18
  gave), PROCESSOR, JOB_SIZE_MINIMUM and _MAXIMUM, GENERIC_TARGET,
  PENDING_JOB_BLOCK_COUNT, QUEUE_STATUS's QUEUE_LOWERCASE; a print
  job's JOB_COPIES and JOB_COPIES_DONE (a byte), FORM_NAME, FORM_STOCK,
  JOB_SIZE, OPERATOR_REQUEST, CHARACTERISTICS, and JOB_FLAGS's
  LOWERCASE and job file options with their `_EXP` bits (no
  JOB_LOG_SPOOL); a file's FILE_FLAGS (its own BURST, FLAG, TRAILER with
  `_EXP`, DELETE, DOUBLE_SPACE, PAGE_HEADER, PASSALL, and PAGINATE when
  it is paginated: M09A's 560 and 776), FILE_COPIES (a byte),
  FIRST_PAGE, LAST_PAGE, FILE_SETUP_MODULES, and FILE_IDENTIFICATION's
  28 bytes (a counted device name in 16, the file ID, the directory ID:
  a job's file now keeps its directory's ID, its header's back link,
  `rms.JobFile.Directory`, `jobqueue.File.Directory`), which F$GETQUI
  writes as `(21,1,0)`. The kind flags select queues by kind (PRINTER
  and SYMBIONT printer queues, GENERIC generic ones, BATCH batch ones).
  Found: VMS 7.1's F$GETQUI signals `%JBC-E-NOJOBCTX` (J01A's
  DISPLAY_FILE after a DISPLAY_ENTRY by number), where govax gave "";
  govax now signals it, and NOQUECTX the same (unconfirmed). Tests:
  `dclcmd`'s `TestPrintJobsOracle` now replays J01 to J64's F$GETQUI
  lines too, `TestGetquiFormsOracle` (M02, M03),
  `TestGetquiPrinterQueueOracle` (Q02, M07 but for /LIBRARY),
  `TestGetquiPrintJobOracle` (M08 to M09A, the file IDs checked against
  F$FILE_ATTRIBUTES's); `corevms`'s `TestGetquiForms` (services 3 to
  10's sizes and searches), `TestGetquiPrintItems` (services 16's and
  the second run's 7 to 10), `TestGetquiQueueKinds`. HELP LEXICALS
  F$GETQUI. Found missing: `$SNDJBC`'s print job and file items
  (ENTER_FILE's FILE_COPIES, JOB_COPIES, a job's FORM_NAME, ...) are
  `JBC$_NOTSUPPORTED`, so services 20 to 47 can't yet be replayed: new
  subtask 14A. Unconfirmed (DEVIATIONS.md): FILE_FLAGS gives a file's
  own flag pages, not those its job or queue gives it; GENERIC_TARGET's
  several queues are separated by commas; FILE_STATUS's EXECUTING is a
  batch job's only; JOB_COPIES_DONE and FILE_COPIES_DONE are 0. Subtask
  14 is done.
- 2026-12-09: subtask 14A, `$SNDJBC`'s print job and file items
  (`corevms/sndjbcprintjob.go`). ENTER_FILE, CREATE_JOB, ADD_FILE, and
  ALTER_JOB take JOB_COPIES, FORM_NAME, OPERATOR_REQUEST and its NO_,
  LOWERCASE and NO_LOWERCASE, CHARACTERISTIC_NAME and _NUMBER and
  NO_CHARACTERISTICS (a job's, looked up when the function runs), and
  the file options FILE_COPIES, FIRST_PAGE, LAST_PAGE, PAGE_HEADER,
  DOUBLE_SPACE, PASSALL (each but the numbers with its NO_), FILE_BURST,
  FILE_FLAG, FILE_TRAILER (each with `_ONE` and NO_), PAGINATE and
  NO_PAGINATE, and NO_FILE_SETUP_MODULES (FILE_SETUP_MODULES stays
  `JBC$_NOTSUPPORTED`, Decision 1). Where an option goes follows VMS
  7.1: ENTER_FILE's page and feed options are the job's (service 21's
  JOB_FLAGS %X0010A2DA), ADD_FILE's the file's alone (the second run's
  FILE_FLAGS 560 with JOB_FLAGS only RESTART); a one-file job's page
  choices are its file's too, as PRINT's are. A job in a printer or
  generic queue is a print job however entered (`SubmitJob` sets
  `Job.Print` by the queue's kind), RESTART on unless NO_RESTART
  (services 21 and 28), DELETE_FILE each file's /DELETE. JOB_COPIES or
  FILE_COPIES outside 1 to 255 is `JBC$_INVPARVAL` (service 38);
  FIRST_PAGE after LAST_PAGE is taken (service 39); a form not defined
  is NOSUCHFORM (service 37). Test: `corevms`'s
  `TestSndjbcPrintJobItems` (services 20, 21, 24 to 28, 33, 34, 37 to
  39, and the second run's 3 to 9: JOB_FLAGS, JOB_COPIES, FORM_NAME and
  FORM_STOCK, NOTE, OPERATOR_REQUEST, PRIORITY, JOB_SIZE (6, then 2;
  govax's two-file job 3), FILE_FLAGS 560 and 776). Service 40 (ENTER_FILE to a generic
  queue) is subtask 15's. Unconfirmed (DEVIATIONS.md): CREATE_JOB's file
  options are made to each file ADD_FILE adds; ENTER_FILE's file options
  to each of its files; a one-file job's page choices its file's; ADD_FILE's
  DELETE_FILE in a batch job is the job's /DELETE. Subtask 14A is done.
- 2026-12-09: subtask 15, generic queues. The queue database already
  kept a generic queue (its kind, list, `/NOENABLE_GENERIC`, the
  refusals NODSTQUE, INCQUETYP, and REFERENCED) and SHOW QUEUE showed
  it; what was missing was making one and its jobs going anywhere.
  INITIALIZE/QUEUE takes `/GENERIC[=(queue,...)]` (a value optional;
  CONFLICT with `/ON`, `/DEFAULT`, `/SEPARATE`, and the other printer
  qualifiers, G08 and G11), START/QUEUE `/GENERIC=(...)` to change the
  list; `/BATCH/GENERIC` is `JBC$_NOTSUPPORTED` (Decision 1). `$SNDJBC`'s
  CREATE_QUEUE takes GENERIC_QUEUE and NO_GENERIC_QUEUE and
  GENERIC_TARGET, the request's targets together the list (service
  14). Routing is `jobqueue.Database.RouteGeneric`, the job controller's
  first step each time it settles the queues (`settleJobs`): a started
  generic queue's pending jobs, in the order it would take them, go to
  the first of its queues (or, with no list, any printer queue
  `/ENABLE_GENERIC`, by name) that is started, has nothing else it
  would start, and suits the job; the job keeps its entry, so PRINT's
  message is `Job G03 (queue PRT161_A, entry 228) started on PRT161_A`
  (G03, G07). A job waiting in a generic queue: PRINT gives no reason
  line (G04, G05); SHOW ENTRY/FULL and SHOW QUEUE/FULL `Pending (check
  execution queues)`, `Pending (queue stopped) (check execution
  queues)` when the generic queue is stopped; SHOW ENTRY's queue line
  `On generic printer queue PRT161_G`, no state for a started one.
  QUEUE_FLAGS of a generic queue has QUEUE_PRINTER as well as
  QUEUE_GENERIC, and no GENERIC_SELECTION (G02's 29499904; govax gave
  no PRINTER). Tests: `dclcmd`'s `TestGenericQueuesOracle` (G01 to G13,
  every line), `TestGenericQueueChoices`; `corevms`'s
  `TestSndjbcGenericQueue` (services 14, 18, 40, 41); `jobqueue`'s
  `TestRouteGeneric`. HELP INITIALIZE /QUEUE /GENERIC and START /QUEUE
  /GENERIC. Fixed on the way: `TestPrintDirect` compared the host files
  in the order their commands finished, which under a loaded full suite
  wasn't always the order printed; it compares them by name. Unconfirmed
  (DEVIATIONS.md): which queue takes a job when several could (the
  list's first; by name with no list); that a queue with a job of its
  own to start takes none from a generic queue; the brief listing's
  plain `Pending`; a generic job's PENDING_JOB_REASON. Subtask 15 is
  done.
- 2026-12-09: subtask 16, end to end, every print through the host's
  own shell (`hostprint.ShellRunner`), its command one that copies the
  host file into a directory of the test's (`cp`; `Copy-Item` on
  Windows), never a printer (Decision 15). `multitest`'s
  `TestPrintingMultiuser`: a multiuser govax, SYS$PRINT on LPA0: and
  LAB_PRINT on LPA1: (LPA1: made by its own keys), ALICE and BOB
  printing on SYS$PRINT at once, ALICE's held job printing when
  released, BOB's job to LAB_PRINT printed, then, LPA1:'s command made
  to fail, his next retained on error with its host file kept in LPA1:'s
  queue directory, and ALICE's batch job's log printed on SYS$PRINT (its
  header line and accounting, as VMS's) and deleted. `console`'s
  `TestPrintJobAcrossSessions`: a job entered on a stopped SYS$PRINT
  waits through govax's stop; the next session's manager finds it
  `Pending (queue stopped)`, and it prints when SYS$PRINT starts.
  SYSTARTUP_VMS.COM gains Decision 14's commented block, "print queue",
  which starts the manager, makes SYS$PRINT on LPA0: if there is none,
  and starts it; `TestSystartupPrintBlock` runs it uncommented, twice
  (`startupBlock` now shared with `TestSystartupBatchBlock`). By hand,
  the real `govax` (HOME in a scratch directory, its profile's
  `vax.printer.default.command` `cp %FILE% <dir>/`): PRINT/FLAG, a
  generic queue's job routed to SYS$PRINT, and /COPIES=2 (two copies, a
  form feed between) came out in the directory as expected. Subtask 16
  is done.
- 2026-12-09: a fix to subtask 14A: `$SNDJBC`'s ENTER_FILE looked at its
  queue's kind (`queuePrints`) before `SubmitJob` refused a request with
  no queue database, and reading the database at "" locked `.lock` in
  the working directory (a test run left `internal/console/.lock`,
  committed by mistake with subtask 16 and removed). With no database it
  looks at none.
- 2026-12-09: subtask 17, the close-out. RMS's `$CLOSE` carries out
  FAB$V_SPL: the file is entered on SYS$PRINT (`rms.Context.PrintFile`,
  `corevms`'s `printClosed`), deleted after printing with DLT; PL/I's
  SPOOL sets it, so its manual's "no print queue" went. `rms`'s
  `TestFOPPrintFile`, `dclcmd`'s `TestPrintOnClose` (a MACRO program
  with FOP=<SPL,DLT>). A scripted run for the guide's examples showed
  `exit status !UL` raw in SHOW QUEUE and after SYNCHRONIZE: a job keeps
  its condition without `$FAO` arguments, so PRINTFAIL has none now, and
  the status is its own OPCOM line, `-GOVAX-I-EXITSTATUS, the command's
  exit status was N` (message 7), when the command ran (Decision 10's
  note). USERS-GUIDE.md: section 6.12, Printing (configuring, queues,
  forms, generic queues, a failed print, the other ways to print, its
  examples from that run), chapter 4's Printers keys, and the old
  "no print queues" and "PRINT is missing" lines; HELP for every printing
  command was written with its subtask. VAX-VMS-INTERNALS.md 7.16's
  Printing paragraph and 7.22; DEVIATIONS.md's Phase 98 and F29 items
  marked resolved; RELEASE.md's v1.2 notes; PLAN.md; CLAUDE.md. Subtask
  17 is done, and with it the phase.

## Where things stand

The phase is done (2026-12-09). Left for later:

- **DCL's CLOSE/DISPOSITION** (`=PRINT`, `=SUBMIT`, `=DELETE`): govax's
  CLOSE has no `/DISPOSITION`; the RMS side (SPL, SCF, DLT at `$CLOSE`)
  is there for it.
- **Generic batch queues** (`/BATCH/GENERIC`, JBC$_NOTSUPPORTED) and
  **server and terminal queues**, beyond Decision 1's scope; autostart
  queues (`/AUTOSTART_ON`) likewise.
- **The Go utilities' `/OUTPUT` to a printer** (`DIRECTORY/OUTPUT=LPA0:`)
  is still RMS$_DNR (DEVIATIONS.md).
- **STOP/QUEUE/ABORT in the middle of a file**: the symbiont lays out a
  whole job at once, so an abort never cuts a file short (DEVIATIONS.md).
- **PLIGRTL's default PAGESIZE** is a fixed 60; VMS's is SYS$LP_LINES
  less six (Phase 128's A.3), as the listings now are (subtask 18).
- DEVIATIONS.md's Phase 161 entry: J74's expression rule, P63's
  Qualifiers line, and the unconfirmed choices. *(J74 and P63 resolved
  in Phase 211.)*

### The author's hands-on checklist

The tests print nothing (Decision 15); this is what only a real printer
shows. With a fresh `qman.json` (or `vax.queue.file` pointed at a new
file):

1. **macOS or Linux, the default command.** Leave
   `vax.printer.default.command` unset (it is `lp %FILE%`). In govax:
   `START/QUEUE/MANAGER`, `INITIALIZE/QUEUE/ON=LPA0:/START SYS$PRINT`,
   `PRINT/FLAG SYS$MANAGER:SYSTARTUP_VMS.COM`. Expect a flag page (the
   banner, SYSTEM and the job name in block letters), then the file,
   lower case, each page starting on a new sheet; and the host file gone
   from `$TMPDIR/govax-lpa0-queue/` afterward.
2. **Copies and a held job.** `PRINT/HOLD/COPIES=2 file`, `SHOW QUEUE`,
   `SET ENTRY/RELEASE n`. Expect two copies, each on its own sheet.
3. **A wide form.** `DEFINE/FORM WIDE 10/WIDTH=132/LENGTH=66`,
   `SET QUEUE/FORM_MOUNTED=WIDE SYS$PRINT`, `PRINT/FORM=WIDE` a file with
   long lines. Expect lines cut at 132 columns, and to see whether the
   host's `lp` wraps or shrinks them (a `-o cpi=` or `-o landscape`
   option in the command may be wanted: note which).
4. **A failure.** Set `vax.printer.lpa1.command` to `lp -d NOSUCH
   %FILE%`, restart govax, `REPLY/ENABLE`, `INITIALIZE/QUEUE/ON=LPA1:/
   RETAIN=ERROR/START LAB_PRINT`, `PRINT/QUEUE=LAB_PRINT file`. Expect the
   OPCOM message (PRINTFAIL, EXITSTATUS, PRINTJOB, HOSTFILE, and `lp`'s
   error as REASON), the job `Retained on error`, and the host file kept.
5. **A batch log.** `SUBMIT` a short procedure with SYS$PRINT started.
   Expect its log printed with its header line and deleted afterward.
6. **Windows.** The same steps 1, 2, and 4 in a PowerShell terminal,
   where the default command is `Get-Content -Path "%FILE%" |
   Out-Printer`: the default printer should print the file, its lines
   ended CR LF; for step 4, a command such as `Out-Printer -Name NOSUCH`.
7. **The startup block.** Uncomment SYSTARTUP_VMS.COM's "print queue"
   lines, restart govax twice, and check `SHOW QUEUE SYS$PRINT` each
   time (one queue, started).
- 2026-12-10: subtask 18, after the author's hands-on printing: a PL/I
  listing's page printed with 6 lines on a sheet of their own. The
  listings (FORTRAN's and PL/I's, "the layout is ours", Phases 132 and
  earlier) paged 66 lines; the DEFAULT form's bottom margin of 6 makes
  the symbiont's /FEED start a page after 60, as VMS's does. The LIB$
  manual's LIB$LP_LINES description suggests a listing take LIB$LP_LINES
  less three lines of top margin and three of bottom, and MACRO's
  listing (held to real MACRO's) is 60 lines. So: `lnm.Database`'s
  `PrinterLines` (LIB$LP_LINES's rule, which `librtl` now calls) and
  `ListingPageLines` (less six); the FORTRAN and PL/I commands read it
  before compiling, and `fortran.Options.PageLines` and
  `pli.Options.PageLines` carry it to the listing (60 when 0). Tests:
  `lnm`'s `TestPrinterLines`, FORTRAN's `TestTitles` and `TestPages`
  (60, 66, and 30), PL/I's `TestPageLength`. By hand: a 200-line PL/I
  and FORTRAN program's listings page 60 lines, and 66 with
  `DEFINE SYS$LP_LINES 72`. The author's `lp` options (landscape,
  `cpi=13`, `lpi=8.5`, quarter-inch margins) printed a flag page on one
  sheet of Letter; `cupsfilter` shows A4 needs `lpi=8.75` (at 8.5 a
  66-line page runs onto a second sheet). USERS-GUIDE.md's 6.12 gives
  both. Subtask 18 is done.
- 2026-12-10: the first full run on a day of two digits failed 15 oracle
  tests in `console`, `dclcmd`, and `multitest`, none about printing and
  every one in its time masks: VMS's logs were captured on the first
  nine days of a month, their dates padded with a blank (" 9-DEC-2026")
  that a masked date on the 10th doesn't have. `console`'s `unpadDay`,
  which some tests already used, is now `testproc.UnpadDay`, applied
  before the masks in sel139's, cli142's (whose CLI value lengths are
  masked as well), the printing oracles', and `multitest`'s shared
  `oracleMasks`; pwd153's last-login mask and `TestDirectoryDates`' column
  patterns take either form. The full suite passes.
- 2026-12-10: `multitest`'s `TestPrintingMultiuser` failed now and then
  under the full suite's load, its last wait running out its minute on
  "Total of 1 file.": it typed `DIRECTORY LOGME.LOG` once the batch log's
  host copy was there, but the print command copies the file before the
  job controller sees the command end, and only then does the job leave
  SYS$PRINT and its /DELETE log go. A 2-second sleep after the command
  reproduced it every time. The DIRECTORY now waits (`TypeWhen`) for
  SYS$PRINT to have no jobs in the queue database, which also covers the
  queue directory's check after it. The other printing tests already
  waited on SYNCHRONIZE or retried.
