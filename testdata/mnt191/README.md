# mnt191: MOUNT of a drive, loaded or empty, and the operator's help

Phase 191's probe (`docs/planning/PHASE-191 - containers and devices.md`,
subtask 2): what VMS 7.1's MOUNT does with a drive that holds the right
volume, the wrong one, or none; its volume labels, its logical-name
parameter, and `/OVERRIDE=IDENTIFICATION`; the operator-assisted mount
(`/ASSIST`, VMS's default), OPCOM's requests, and REPLY's answers,
`SUBSTITUTE` among them; and what an account with no privileges may
mount and initialize. The DCL Dictionary's MOUNT and REPLY and the
System Messages manual describe these; the cases ask what they leave
open; the phase doc's survey records what both runs found.

## The files

- `mnt191.probe` — the probe: the script, the files sent, the capture.
- `mnt191.script` — the cases, at OPA0: as SYSTEM, which is also the
  operator. An assisted mount is made by a batch job, so that OPA0 can
  answer its request.
- `MNT191J.COM` — the batch job: P1 names the case, whose MOUNT it
  runs; then the status, WORK191 and DISK$SCR191, and SHOW DEVICE of
  DUA2: and DUA3:. Its case `O` runs as TESTER (UIC [200,201], no
  privileges): each MOUNT and INITIALIZE, its status, and a DISMOUNT.
- `DVI191.COM` — `@DVI191 device`: F$GETDVI's EXISTS, AVL, MNT, ALL,
  SWL, DEVSTS, STS, DEVCHAR, VOLNAM, MAXBLOCK, MEDIA_NAME, DEVTYPE,
  and DEVCLASS, one line each, `?` where F$GETDVI refuses one.

## The setup

The probe needs two drives beyond simh's usual two (rq0, the system
disk, never touched by the probe, and rq1, the exchange):

- **rq2** holds a scratch volume labeled `SCR191`;
- **rq3** is empty, until case P01 puts the second scratch volume,
  labeled `SCR191B`, in it by hand.

Both scratch volumes are RD53-sized ODS-2 containers made by govax (a
throwaway profile, `HOME` a scratch directory):

    INITIALIZE/CONTAINER "scr191.dsk" /DEVICE=RD53 SCR191
    INITIALIZE/CONTAINER "scr191b.dsk" /DEVICE=RD53 SCR191B

On the author's machine they are in `/Users/tom/Projects/vax/data`,
beside the system disk. simh's configuration file
`/Users/tom/Projects/vax/bin/vax-mnt191.conf` is the probes' usual one
with rq2 added:

    attach rq0 /Users/tom/Projects/vax/data/rq0-ra92.dsk
    attach rq1 %1
    attach rq2 /Users/tom/Projects/vax/data/scr191.dsk
    boot rq0

and the connection `mnt191` (`~/.govax/default_root/connections/mnt191.connection`)
is the author's `simh` connection with that configuration file. The
cases change the scratch volumes (Q03 initializes SCR191 again); a run
needs only that each still holds an ODS-2 volume with its label.

For case P01, the attach typed at `sim>` is

    attach rq3 /Users/tom/Projects/vax/data/scr191b.dsk

## The script since the runs

After the second run, the REQUEST procedure was changed for govax,
where a batch job's mount request reaches OPA0 before SUBMIT's prompt
rather than after it: REQUEST now types the SUBMIT itself (JOB's, the
same keys), waits for the request's number, then for the prompt, so
that it finds the request in either order. The keys the script types
are as they were, so the capture in `vax/` stands; only the script's
waits changed. multitest's `TestMNT191Oracle` runs the probe at govax.

## Running it

    govax probe --connection mnt191 testdata/mnt191

The run asks for SYSTEM's password. Case P01 hands the keyboard over
(INTERACT): press Ctrl/E, type the attach above and `CONT` at `sim>`,
wait for OPCOM's message that the mount is done, then press Ctrl/\\.

## The cases

| Case | What it asks |
| ---- | ------------ |
| S00 | VMS's version, SHOW DEVICE D, the operator's classes, SYS$BATCH |
| A01, A02 | SHOW DEVICE and $GETDVI of a loaded drive (DUA2), an empty one (DUA3), and one the system hasn't (DUA9) |
| B01 | the right label: MOUNTED, DISK$SCR191, $GETDVI while mounted, and after DISMOUNT |
| B03–B07 | a label in lower case; the wrong label; a host file's name (govax's old MOUNT); 15 characters; a trailing blank |
| B08, B10, B09 | no label: the prompts at the terminal (`_Label:`, `_Log name:`), Return at the second; both answered; in a batch job |
| C01–C04 | the logical-name parameter for a private, system, group, and shared volume, and after DISMOUNT |
| D01–D07 | `/OVERRIDE=IDENTIFICATION`: no label, a wrong one, a label position and a logical name, with /SYSTEM, /GROUP, /SHARE, /NOSHARE |
| E01, E02 | `/NOASSIST` on the empty drive, and on DUA9 |
| F01 | an assisted mount at OPA0 itself, the operator's terminal: the request seen twice, Ctrl/Y and EXIT |
| G01 | the same with OPA0 disabled as an operator: NOOPR |
| H01–H07 | a batch job's assisted mount, OPA0 answering: REPLY/STATUS and /ABORT; /TO with text and no volume; /TO "SUBSTITUTE DUA2" and "s dua2"; /PENDING then /ABORT; the job's /NOMESSAGE; /TO with no text and no volume |
| L01 | the wrong volume, assisted: the request's text |
| M01 | a drive another job has mounted, assisted |
| N01 | a batch job with no operator: BATCHNOOPR |
| O01, O02 | TESTER: private, /SHARE, /OVERRIDE=IDENTIFICATION, /SYSTEM, /GROUP, /QUOTA, /NOQUOTA, and INITIALIZE of SYSTEM's volume; O02 with DUA2's device protection giving world RWPL, put back to VMS's default afterwards |
| Q01–Q03 | INITIALIZE of a drive with a volume mounted, of the empty drive, and SYSTEM's of the scratch volume |
| Z01 | MOUNT after a DISMOUNT's default /UNLOAD (last, since it may leave DUA2 needing the operator) |
| P01 | by hand: the volume put in the empty drive answers a waiting request |

The capture is `vax/mnt191.capture`, the second run (2026-12-17, every
case passed). `vax/mnt191-run1.capture` is the
first run (2026-12-17), before B10, H07, and O02, whose job logs show
`#STATUS %X7FFEC964` for every status (the job file passed the string
`$STATUS` to F$FAO's `!XL`, which wrote its address), and whose B08
stopped at the second prompt it didn't expect, `_Log name:`.

multitest's `TestMNT191Oracle` runs the probe at a multiuser govax's
console, as the VAX's OPA0 was, with DUA2 attached to a fresh SCR191
volume and DUA3 empty, and holds every case but S00 and P01 to the
capture, masked as `mnt191Masks` says (OPCOM's times and numbers, the
systems' own volumes and accounting figures, the carriage returns);
`mnt191Pending` lists the cases later subtasks finish, and
`mnt191Differences` the cases govax answers otherwise (H07's repeated
request). `TestMNT191P01` is P01: a batch job's mount answered by
SYSMAN's CONTAINER ATTACH typed at OPA0, its log held to VMS's.
`TestMNT191StopJob` is H07's stop alone. `TestMNT191Diff` compares a
capture of govax's run (`MNT191_DUMP`, then `MNT191_GOT`) case by case,
for working on the oracle.
