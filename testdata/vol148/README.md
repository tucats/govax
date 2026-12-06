# The Phase 148 probe: volumes and devices among users

These fixtures are `docs/planning/PHASE-148 - volumes among users.md`'s
subtask 11 (decision D.11). They ask VMS (V7.1, the author's simh VAX) what
the phase took from the manuals, or chose, about volumes and devices
shared between jobs. The VAX permits one login, so the other jobs are
batch jobs: one as SYSTEM (the same user, another job) and one as TESTER
(UIC [200,201], another user in another group).

- **MOUNT's four kinds** (cases M01 to M14): a plain MOUNT (private),
  `/SHARE`, `/GROUP`, and `/SYSTEM`; the messages, SHOW DEVICE and
  SHOW DEVICE/FULL, `SHOW LOGICAL/FULL DISK$...` (which table each name
  goes in), and `F$GETDVI`'s MNT, MOUNTCNT, ALL, SHR, PID, OWNUIC,
  REFCNT, TRANSCNT, VOLNAM, LOGVOLNAM, and DEVCHAR; a second MOUNT of
  each; two kinds at once.
- **Another job** (B10 to B60, the batch jobs' J01 to J15 and K01 to
  K08): DIRECTORY, OPEN, and `F$SEARCH` of the console job's private
  volume, its shared volume, its group volume, and its system volume;
  MOUNT/SHARE of each (joining a shared one, then leaving it, and
  leaving it mounted as the job ends); DISMOUNT of each; ALLOCATE of a
  private volume's device; SHOW DEVICE/FULL of each, as another user.
- **DISMOUNT of each kind** (D01 to D12): what goes with it (the
  DISK$ name, the allocation).
- **ALLOCATE and DEALLOCATE** (A01 to A17): a device, again, with a
  logical name (and again), `/GENERIC`, a controller's name with no
  unit, a list, a mounted /SYSTEM volume, a device that doesn't exist;
  MOUNT of an allocated device, DEALLOCATE of it mounted, DISMOUNT (is it
  still allocated?), MOUNT/SHARE of an allocated device; DEALLOCATE/ALL,
  DEALLOCATE of a device not allocated, DEALLOCATE/ALL with a device.
- **A subprocess** (S01 to S13, its T01 to T12): a subprocess reaches
  its parent's private volume; a subprocess ALLOCATEs a device, mounts it
  privately, and ends with it mounted, and its parent looks.
- **The terminal** (step 6 below): LOGOUT with a private and a shared
  volume mounted, and a new login's SHOW DEVICE.

What still needs a second *interactive* user rests on the manuals.

| File | What it holds |
| ---- | ------------- |
| `vol148.com` | The run: cases in sections (M, B, S, D, A), each followed by its `$STATUS` and message |
| `vol148b.com` | The batch job the run submits four times: round 1 (private and shared) and round 2 (group and system), as SYSTEM and as TESTER |
| `vol148s.com` | The subprocess the run spawns twice: READ (the parent's private volume) and OWN (its own) |
| `v148.txt` | The file each scratch volume holds, `[000000]V148.TXT` |
| `exchange.cmd`, `copyout.cmd` | The govax console scripts that build the three volumes and bring the log back |
| `vax/` | VMS 7.1's answers, once the probe has run: `vol148.log`, and `terminal.log` (step 6) |

Each case in the log starts with a `#### CASE id: title` line, then its
command (the procedure runs with SET VERIFY), what it wrote, and a
`STATUS %Xnnnnnnnn message` line. `CALL DVI` writes three lines starting
`DEVICE name`, `  PID`, and `  VOLNAM`. A batch job's log and a
subprocess's listing are typed into the log where the run waits for them.

## What the run changes on the VAX

Nothing that lasts but the exchange volume's own protection. The run sets
the exchange volume's protection to allow world write and create, and its
`[VOL148LOG]` directory's to allow world write, so that TESTER's jobs can
write their logs there. It mounts and dismounts the two scratch volumes,
allocates and deallocates their devices, submits four jobs to SYS$BATCH
(each waited for), and spawns two subprocesses (each waited for). It
leaves the scratch volumes dismounted and their devices deallocated. A
batch job as SYSTEM, which has SYSNAM and GRPNAM, does not try DISMOUNT
of the group and system volumes (it would dismount them for everyone).

## The VAX run

1. **Build the volumes**, from the repository root on the host:

       rm -f testdata/disks/vol148-exchange.dsk testdata/disks/vol148-a.dsk testdata/disks/vol148-b.dsk
       go run ./cmd/govax --profile tbprobe --system-file none console < testdata/vol148/exchange.cmd

   This makes three RD53 containers in `testdata/disks/` (gitignored):
   `vol148-exchange.dsk` (label VOL148: the procedures and `[VOL148LOG]`),
   `vol148-a.dsk` (V148A), and `vol148-b.dsk` (V148B), each scratch
   volume holding `V148.TXT`. Check that `%MOUNT-I-MOUNTED` names each of
   the three.

2. **Attach them** to the simh VAX on three free disk units, at the
   `sim>` prompt:

       attach rq1 testdata/disks/vol148-exchange.dsk
       attach rq2 testdata/disks/vol148-a.dsk
       attach rq3 testdata/disks/vol148-b.dsk

   The steps below say `DUA1:`, `DUA2:`, and `DUA3:`; use the units you
   attached. Mount only the exchange volume: the probe mounts the other
   two itself.

3. **Log in as SYSTEM at the console**, and check what the run needs:

       $ SHOW QUEUE SYS$BATCH
       $ MCR AUTHORIZE SHOW TESTER

   SYS$BATCH must be there and started (`START/QUEUE SYS$BATCH`), with
   the queue manager running (`START/QUEUE/MANAGER`). TESTER must have a
   UIC outside SYSTEM's group ([200,201]) and a home directory that
   exists. Keep the terminal's text from here to the end of step 6.

4. **Mount the exchange volume /SYSTEM**, so that TESTER's jobs reach it:

       $ MOUNT/SYSTEM DUA1: VOL148

5. **Run the probe**, giving the scratch volumes' devices as P2 and P3:

       $ @DUA1:[000000]VOL148 "" DUA2: DUA3:

   It writes one line to the terminal when it ends; its log is
   `DUA1:[VOL148LOG]VOL148.LOG`, whose last line is `VOL148 FINISHED`. It
   takes a few minutes: it waits for each batch job. The messages of the
   commands that fail show on the terminal too (SYS$ERROR): that is
   expected.

6. **At the terminal**, after the run, type each command:

       $ MOUNT/NOASSIST DUA2: V148A
       $ MOUNT/NOASSIST/SHARE DUA3: V148B
       $ SHOW DEVICE D
       $ SHOW LOGICAL DISK$*
       $ LOGOUT

   Then log in again as SYSTEM, and at the first prompt:

       $ SHOW DEVICE D
       $ SHOW LOGICAL DISK$*
       $ DISMOUNT DUA2:
       $ DISMOUNT DUA3:
       $ DEALLOCATE DUA2:
       $ SHOW DEVICE D
       $ DISMOUNT DUA1:

   The two DISMOUNTs and the DEALLOCATE may fail, if LOGOUT took the
   volumes and the allocation with it; that is what they ask. Paste the
   terminal's text, from step 3's login to the last command, into
   `testdata/vol148/vax/terminal.log` on the host.

7. **Detach** the volumes:

       sim> detach rq1
       sim> detach rq2
       sim> detach rq3

8. **Bring the log back**, from the repository root:

       mkdir -p testdata/vol148/vax
       go run ./cmd/govax --profile tbprobe --system-file none console < testdata/vol148/copyout.cmd

Every MOUNT in the probe is `/NOASSIST`. VMS's default, `/ASSIST`, makes
a mount that fails ask the operator (an OPCOM request, `%MOUNT-I-OPRQST`)
and wait for a reply, and the console, the only operator terminal, is the
one running the probe: the first run of 2026-12-06 stopped that way at
case M04. Ctrl/Y ends such a wait, and the procedure with it.

If a run stops partway, put things back before running it again: `STOP
VOL148_S1` and `STOP VOL148_S2` if SHOW SYSTEM lists them; `DELETE/ENTRY`
any job named `VOL148_B1` or `VOL148_B2` that SHOW QUEUE SYS$BATCH lists;
then `DISMOUNT DUA2:` and `DISMOUNT DUA3:` while SHOW DEVICE shows them
mounted (a shared volume mounted twice by the job needs two), and
`DEALLOCATE/ALL`. The run deletes the batch logs it finds
before it submits each job again.

## The rehearsal

The run was rehearsed on govax (2026-12-06) in a multiuser system
(`internal/multitest`, system mode) with a TESTER account in group 200,
SYS$BATCH started, and the volumes made by `exchange.cmd`, the scratch
volumes mounted from container files named V148A and V148B: every case
ran, and the log ends `VOL148 FINISHED`. What govax said differs from
what the phase's decisions expect in a few places, for the replay to
settle once VMS has answered:

- govax's `F$GETDVI` has no TRANSCNT or LOGVOLNAM item (%DCL-W-IVKEYW),
  so `CALL DVI`'s second and third lines are missing in its log;
- govax's DISMOUNT has no `/ABORT` (case K08, %DCL-W-IVQUAL);
- `F$MESSAGE` knows neither govax's `%DCL-E-BADQUALIFIERCOMBO` (M05) nor
  its `%MOUNT-F-INCVOLLABEL` (J13), so their STATUS lines say NOMSG;
- `/GENERIC` (A06) found no device, since a device MOUNT makes has no
  media name in govax.

The rehearsal also found two govax defects, fixed with the probe: a
session's command procedure run with `/OUTPUT` wrote each message twice
to the file and never to the terminal (`TestSessionProcedureOutputMessages`
in `internal/multitest`); and a command's `%SYSTEM-F-DEVNOTMOUNT` showed
RMS's own text after VMS's ("Device DUA3 not mounted: directory: rms:
...").

## The replay

The probe ran on VMS 7.1 on 2026-12-06 (`vax/vol148.log`, and
`vax/terminal.log` for step 6), and the phase's design doc's A.9 records
what it settled. `TestVol148Oracle` (`internal/multitest/vol148_test.go`)
replays it: it builds the volumes as `exchange.cmd` does, sets up the
rehearsal's system, runs VOL148.COM as SYSTEM at the console, and
compares each case of govax's log with the VAX's. Then it runs step 6:
SYSTEM, logged in at a line of its own (govax's console LOGOUT shuts the
system down), mounts the scratch volumes privately and /SHARE and logs
out. Both must be dismounted and the private one's device deallocated.

Each case's answers are compared, not its layout: the messages, the
STATUS lines, `CALL DVI`'s three lines, `F$SEARCH`'s line, SHOW
LOGICAL/FULL's DISK$ lines, and the probe's own lines. Node names, PIDs,
and job tables' names are normalized. A DISK$ name's equivalence is too:
VMS's is the device's name with the node's (`SIMVAX$DUA2:`), govax's the
physical name (`_DUA2:`). SHOW DEVICE's tables, SHOW DEVICE/FULL (whose
layout is govax's own), and DIRECTORY's listings aren't compared.

One case still differs, listed in the test's `vol148Differences`: M05,
two kinds at once, is govax's `%DCL-E-BADQUALIFIERCOMBO` and VMS's
`%DCL-W-CONFLICT`. The procedure's first command, `SET VOLUME`, is
`%DCL-W-IVKEYW` on govax, which has no SET VOLUME; the probe runs on
without it. Set `VOL148_LOG` to a file name to keep govax's log and the
console's transcript from a run.
