# The Phase 144 probe: an interactive login's process, SHOW USERS, SET PROCESS/NAME

These fixtures are `docs/planning/PHASE-144 - interactive processes.md`'s
subtask 2 (decision D.17). They ask VMS (V7.1, the author's simh VAX) what
the survey could not settle from the manuals or from earlier probes:

- **SHOW USERS**: its heading and columns, with one interactive user
  alone, then with a subprocess and a batch job running; each qualifier
  the 7.3-1 DCL Dictionary lists, a username that matches, a prefix,
  wildcards, and one that matches nothing (D.14).
- **The processes' `$GETJPI` items**: MODE, JOBTYPE, CREPRC_FLAGS,
  TERMINAL, MASTER_PID, OWNER, and the counts, for every process on the
  system, the console's interactive process and the job controller's
  among them; and a subprocess's own view (D.9).
- **The interactive limit**: `F$GETSYI("IJOBLIM")` and SET LOGINS (D.6).
- **SET PROCESS/NAME**: a new name, mixed case, a name taken in the group,
  15 and 16 characters, an empty name, no value, another process named,
  and the `_OPA0:` form a second login keeps (D.10).
- **The terminal devices**: each terminal's `$GETDVI` items, SHOW DEVICE
  T, and SHOW DEVICE/FULL of the console and of an idle unit (D.2).

The login text and LOGOUT's brief text were captured by earlier probes
(`testdata/uaf95/vax/terminal.log`). Step 5 below captures LOGOUT/FULL and
a fresh login at the console.

| File | What it holds |
| ---- | ------------- |
| `usr144.com` | The run: cases in sections (J, U, S, N, D), each followed by its `$STATUS` and message |
| `usr144s.com` | The subprocess case S03 spawns: its own view of itself |
| `usr144b.com` | The batch job case S02 submits: a WAIT, so that SHOW USERS has a batch user |
| `exchange.cmd`, `copyout.cmd` | The govax console scripts that build the exchange volume and bring the log back |
| `vax/` | VMS 7.1's answers: `usr144.log`, and `terminal.log` (the terminal's text, step 5), from the run of 2026-12-05 |

Each case in the log starts with a `#### CASE id: title` line, then its
command (the procedure runs with SET VERIFY), what it wrote, and a
`STATUS %Xnnnnnnnn message` line. The SET PROCESS/NAME cases add a
`NAME "..."` line, the process's name after the command. The $GETJPI
cases write three to five lines per process, starting `PROCESS pid
"name" USER username`. The $GETDVI cases write lines starting `DEVICE
name`.

## What the run changes on the VAX

Nothing that lasts. It spawns a subprocess, `USR144_SUB` (a three-minute
WAIT), and another, `USR144_VIEW`, which runs `usr144s.com` and ends. It
makes a batch queue, `USR144_Q`, starts it, and submits a job,
`USR144_J` (a three-minute WAIT). At its end it stops the subprocess,
deletes the job, and stops and deletes the queue. It renames the
process several times and gives it back the name it had (case N13).

## The VAX run

1. **Build the exchange volume**, from the repository root on the host:

       rm -f testdata/disks/usr144-exchange.dsk
       go run ./cmd/govax --profile tbprobe --system-file none console < testdata/usr144/exchange.cmd

   This makes `testdata/disks/usr144-exchange.dsk` (RD53, label USR144,
   gitignored). Check that `%MOUNT-I-MOUNTED` names USR144.

2. **Attach it** to the simh VAX on a free disk unit, at the `sim>`
   prompt:

       attach rq1 testdata/disks/usr144-exchange.dsk

   The steps below say `DUA1:`; use the unit you attached.

3. **Log in as SYSTEM at the console**, with the queue manager running
   (`SHOW QUEUE/MANAGER`; `START/QUEUE/MANAGER` if not). Keep the
   terminal's text from here to the end of step 5.

4. **Mount the volume and run the probe:**

       $ MOUNT DUA1: USR144
       $ @DUA1:[000000]USR144

   It writes one line to the terminal when it ends; its log is
   `DUA1:[USR144LOG]USR144.LOG`, whose last line is `USR144 FINISHED`. It
   takes about half a minute.

5. **At the terminal**, after the run:

       $ SHOW USERS
       $ DISMOUNT DUA1:
       $ LOGOUT/FULL

   Then log in again as SYSTEM, and at the first prompt:

       $ LOGOUT

   Paste the terminal's text, from step 3's login to the last logout,
   into `testdata/usr144/vax/terminal.log` on the host.

6. **Detach** the volume:

       sim> detach rq1

7. **Bring the log back**, from the repository root:

       mkdir -p testdata/usr144/vax
       go run ./cmd/govax --profile tbprobe --system-file none console < testdata/usr144/copyout.cmd

If a run stops partway, delete what it left before running it again:
`STOP USR144_SUB` if SHOW SYSTEM lists it, `DELETE/ENTRY` the job
`USR144_J` if SHOW QUEUE USR144_Q lists it, then `STOP/QUEUE/NEXT
USR144_Q` and `DELETE/QUEUE USR144_Q`. If the process's name is not
SYSTEM, `SET PROCESS/NAME=SYSTEM`.

## The run of 2026-12-05

The author ran the probe on 2026-12-05. The phase doc's A.12 says what it
settled. Two flaws in that run's USR144.COM have since been fixed, for
any later run:

- Its DELETE/QUEUE failed with QUENOTSTOP, because STOP/QUEUE/NEXT had
  not yet stopped the queue, so `USR144_Q` was left on the VAX. Delete it
  by hand: `STOP/QUEUE/NEXT USR144_Q`, wait until SHOW QUEUE USR144_Q
  shows it stopped, then `DELETE/QUEUE USR144_Q`. USR144.COM now waits
  for the queue to stop.
- Case D04 found no idle unit, because an idle unit's `$GETDVI` PID is
  "", not 00000000. It now looks for an empty PID.

The status hex in the log is always `%X7FFEC964`, because `$STATUS` is a
string symbol on VMS (Phase 139). The message text after it is right.
The SET PROCESS/NAME cases print the status from a CALLed subroutine,
which the CALL resets to `%CLI-S-NORMAL`, so their messages are what
count.

## The rehearsal

The run was rehearsed on govax (2026-12-05) on a copy of the exchange
volume, with a queue manager of its own: every case ran and wrote its
status, the loops over processes and devices ended, and the subprocess,
job, and queue were gone at the end. govax lacked SHOW USERS, SET LOGINS,
SET PROCESS/NAME, and `F$GETSYI("IJOBLIM")` then, which are this phase's
to add.

## The oracle

Once the log is back, the subtasks that implement what it settles (SHOW
USERS, SET PROCESS/NAME, the attributes) hold govax to it: their tests
replay the cases that govax can reproduce on its own processes, and the
phase doc's decisions cite the log.
