# The Phase 174 probe: RUN (Process)

These fixtures are subtask 2 of `docs/planning/PHASE-174 - RUN
process.md`. They ask VMS 7.1 (the author's simh VAX) what RUN (Process)
does: what a detached process and a RUN subprocess have, with each of
RUN's qualifiers; what RUN and CANCEL say; LOGINOUT with and without
`/AUTHORIZE`; how `/DELAY`, `/SCHEDULE`, and `/INTERVAL` call an image
again; and what a creator without privileges may do. The phase doc's A.6
lists the questions.

The VAX permits one login, so the cases run at the console as SYSTEM. A
batch job as TESTER ([200,201], no privileges) is the creator without
privileges. Two MACRO programs answer most questions from inside the
new process:

- **DETINFO** writes what its process has (PID, owner, master, user,
  UIC, mode, terminal, priorities, privilege masks, status flags,
  quotas, image, the translations of SYS$INPUT, SYS$OUTPUT, SYS$ERROR,
  SYS$COMMAND, TT, SYS$DISK, SYS$LOGIN, SYS$LOGIN_DEVICE, and
  SYS$SCRATCH, the default directory, and what LIB$PUT_OUTPUT and
  LIB$GET_FOREIGN return) to `RUN174_DIR:name.TXT`, name being its
  process name. A process whose name starts with F then faults, for
  `/DUMP`.
- **TICK** appends a line each time it is called, with a call count
  kept in its own memory, to `RUN174_DIR:name.TXT`, and its exit handler
  appends one when the image exits. A name starting with E returns an
  error from the third call, and one starting with X calls `$EXIT`
  there.

| File | What it holds |
| ---- | ------------- |
| `genscript.py` | Writes `run174.script`; run it after changing it |
| `run174.script` | The cases, typed by Phase 143's driver, `testdata/tt143/ttprobe.py` |
| `run174.com` | The VMS side's setup: the terminal, privileges, the symbols `MK`, `ST`, `W`, `QBIG`, `QLOW`, the directory `[RUN174]` that anyone may write, the system logical name `RUN174_DIR`, DETINFO and TICK built there |
| `detinfo.mar`, `tick.mar` | The two programs (they assemble and run on govax too) |
| `login174.com` | The procedure the LOGINOUT cases read as SYS$INPUT |
| `run174t.com` | TESTER's batch job (part T) |
| `findpid.com`, `stopname.com` | Find, or stop, a process by name in any group |
| `r08.com` | RUN in a command procedure (case R10) |
| `exchange.cmd` | The govax console script that builds the exchange volume |
| `copyout.cmd` | The govax console script that brings the files back |
| `vax/run174.raw` | VMS's bytes, the log of the second run (2026-12-12), all 39 cases |
| `vax/run174-crash.raw` | The first run's log, to case R07, where `RUN/DETACHED/PRIORITY=32` bug-checked VMS 7.1 (INVEXCEPTN in RUNDET.EXE); the case is no longer in the script |
| `vax/files/` | The reports, TICK's files, and the logs, from the exchange volume after the second run |

## The log

`vax/run174.raw` is every byte the VAX sent, with tt143's marker lines
(`#### CASE`, `#### SEND`, `#### TIMEOUT`, `#### STOPPED`, `#### END`);
see `testdata/tt143/README.md`. Each command is followed by `MK`, which
writes `ENDMARK`, and the script waits for it. `ST` writes `$STATUS` as
`STATUS %Xnnnnnnnn`, but wrongly: `$STATUS` is a string symbol, and
F$FAO formats a string given to `!XL` as its address, so every console
`STATUS` line (and R08.COM's) shows `%X7FFEC964`, the string's address.
The TESTER job's `SHOW SYMBOL $STATUS` lines are the real values
(the phase doc's A.7). Every report, file, and log is TYPEd into the raw
log as well, every version. `copyout.cmd` keeps only the newest of
each.

## What the run changes on the VAX

- On the exchange volume: `[RUN174]`, with DETINFO and TICK, the
  procedures, the reports, and the logs. RUN174.COM sets the volume's
  protection so TESTER can write there.
- The system logical name `RUN174_DIR`, until case Z99 deassigns it.
- TESTER's MAXDETACH is set to 2 for the batch job, then set back to
  what AUTHORIZE showed before (case T00 reads it). If the run stops
  between the two, put it back by hand (`MCR AUTHORIZE MODIFY
  TESTER/MAXDETACH=n` in SYS$SYSTEM, n as the log's `Maxdetach:` shows).
- The batch job's log, `RUN174T.LOG`, in `[RUN174]`.
- Case L02 and L03 log in detached processes with `/AUTHORIZE`, so
  SYLOGIN.COM and SYSTEM's LOGIN.COM run in them (that is one of the
  questions).
- Case P07 may leave `DETINFO.DMP` in `[RUN174]`.
- The console's privileges are enabled for the session (RUN174.COM),
  and every process the script makes is stopped by its end (Z99 shows
  SHOW SYSTEM to confirm).

## Running it

On the Mac, from the repository root:

1. Build the exchange volume, and make the log's directory:

        rm -f testdata/disks/run174-exchange.dsk
        go run ./cmd/govax --profile tbprobe --system-file none console < testdata/run174/exchange.cmd
        mkdir -p testdata/run174/vax/files

   It writes `testdata/disks/run174-exchange.dsk` (local only, gitignored).
   The driver appends to its log, so move an earlier
   `vax/run174.raw` aside before running again.

2. Start simh as you always do, but behind the driver, with this probe's
   script and log, in the same Terminal window:

        python3 testdata/tt143/ttprobe.py --script testdata/run174/run174.script --log testdata/run174/vax/run174.raw -- vax <your simh .ini>

   Until you press `Ctrl+\`, the driver passes everything through. At
   `sim>`, before booting, attach the exchange volume to a free RQ unit:

        sim> attach rq1 testdata/disks/run174-exchange.dsk

   The steps below say `DUA1:`; use the unit you attached.

3. Boot, log in as SYSTEM at the console, check the batch queue, and set
   up:

        $ SHOW QUEUE SYS$BATCH
        $ MOUNT/SYSTEM DUA1: RUN174
        $ @DUA1:[000000]RUN174

   SYS$BATCH must be started (case T00 submits TESTER's job and waits
   for it). RUN174.COM assembles and links the two programs, ends with
   SHOW QUEUE and a DIRECTORY of `[RUN174]`, and leaves you at `$ ` in
   RUN174_DIR. Check that DETINFO.EXE and TICK.EXE are there.

4. Press `Ctrl+\`. The script runs on its own, about 15 minutes, typing
   and waiting. Don't type meanwhile: your keys are dropped (`Ctrl+\`
   stops the script). It ends with `#### END`.

   If a case waits for something that doesn't come, the driver writes
   `#### STOPPED in id`, and your keys go through again: put things
   right by hand (a Ctrl/Y, a Return at a prompt such as `_File:` or
   `SYSGEN>`, or EXIT at `DBG>` if case R07's `/DEBUG` starts the
   debugger in the console's own process), get back to `$ ` in RUN174_DIR, and press `Ctrl+\` to go
   on with the next case. To begin at a case, give `--start id` before
   the `--`. If the run stops inside T00, check TESTER's MAXDETACH
   (above).

5. Leave as you always do (`DISMOUNT DUA1:`, LOGOUT, then shut down or
   stop simh). The driver ends when simh does.

6. Bring the files back, with simh stopped:

        go run ./cmd/govax --profile tbprobe --system-file none console < testdata/run174/copyout.cmd

## What the cases ask

| Cases | Question (A.6) |
| ----- | -------------- |
| S00 | The starting point: VMS's version and node, SYSTEM's privileges and quotas, MAXDETACH, SYSGEN's PQL parameters |
| R01–R06 | The streams: a detached process and a subprocess given all, none, or some; no name; `/NODETACHED` alone; `/OUTPUT` of 63 and 64 characters (1, 2, 5) |
| R07 | RUN's errors: an image that isn't there, a 16-character name, `/PRIORITY=32`, a bad UIC, a wildcard, `/DEBUG`, `/MAILBOX` with no mailbox, the `_File:` prompt (5) |
| R08–R09 | A hibernating detached process and subprocess as F$GETJPI, SHOW PROCESS, SHOW SYSTEM, and SHOW USERS show them; a name taken (2, 5) |
| R10 | RUN in a command procedure, and with SET MESSAGE's parts off (5) |
| P01–P07 | `/PRIVILEGES`, `/PRIORITY`, the status flags, `/UIC` three ways, `/TRUSTED`, `/ON`, `/DUMP` (2, 3, 11) |
| Q01–Q04 | Quotas: above SYSTEM's with and without DETACH, below PQL_M, a subprocess's, `/TIME_LIMIT` (4) |
| L01–L05 | LOGINOUT: without and with `/AUTHORIZE`, `/UIC` and the quota qualifiers with it, `/ERROR` and `/JOB_TABLE_QUOTA`, as a subprocess (6) |
| H01–H06 | Scheduling: `/DELAY` alone, `/INTERVAL` then CANCEL then STOP, an error and `$EXIT` from the third call, `/SCHEDULE` three ways, `/DELAY` with `/INTERVAL` (7) |
| H07–H08 | CANCEL's words; bad times and a zero interval (5, 8) |
| T00–T02 | TESTER: another UIC, quotas and priority above its own, the flags that need privileges, `/AUTHORIZE`, MAXDETACH, CANCEL of SYSTEM's process, a detached process that outlives the job and a subprocess that doesn't (3, 4, 6, 8, 9, 10) |
| Z99 | The end: everything stopped, the logical name deassigned |
