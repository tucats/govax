# mnt193: the `$MOUNT` and `$DISMOU` services

Phase 193's probe (`docs/planning/PHASE-193 - mount services.md`,
subtask 2): what VMS 7.1's `$MOUNT` and `$DISMOU` do when a program
calls them, beside the MOUNT and DISMOUNT commands, which govax is to
make callers of the services (the phase's Decision 12). The cases ask
what VSI's system services pages and the DCL Dictionary leave open (the
phase doc's "What the manuals leave open"): the statuses a program gets
back, which messages the service writes itself, the order of the
checks, the item list's errors, the logical names, the
operator-assisted mount from a program, `$DISMOU`'s flags, a volume
with files open on it, and the MOUNT alarm.

VMS keeps `$MOUNT` in SYS$SHARE:MOUNTSHR.EXE and `$DISMOU` in
SYS$SHARE:DISMNTSHR.EXE (the phase doc's A.1), so MN193 links against
both, and case A01 shows how LINK found them.

## The files

- `mnt193.probe` — the probe: the script, the files sent, the capture.
- `mnt193.script` — the cases, at OPA0: as SYSTEM, which is also the
  operator, so the mount requests and alarms are in the capture.
- `MN193.MAR` — MN193, built in SETUP and run as the foreign command
  `MN`: one service call a run, its item list made from named tokens
  (`MN MOUNT DEV=DUA2: VOL=SCR191 LOG=WORK193 SYSTEM NOASSIST`, `MN
  DISMOU DUA2: NOUNLOAD`, `MN ASSIGN DUA2:`, `MN DEFS`). It writes R0
  and the message `$GETMSG` gives for it. The names are looked up in
  tables built from `$MNTDEF` and `$DMTDEF` with `.IF DF`, so a name VMS
  7.1 doesn't define is reported (`#UNDEF`), never assembled as zero.
  MN193.MAR's header lists every token.
- `MNT193J.COM` — the batch jobs (P1 the case): TESTER's (T, TW, H, S,
  S2, M) and SYSTEM's operator-assisted mounts (G, GS, GM), and the
  subprocess of case F06 (ALLOC).
- `MNT193D.COM` — `LOOK device`: F$GETDVI's items for a drive (MNT,
  DMT, ALL, MOUNTCNT, REFCNT, OWNUIC, PID, VPROT, VOLNAM, ...), and
  F$GETJPI's VOLUMES for the process running it.
- `MNT193H.COM` — the holder: a batch job that holds a file on DUA2:
  open until case I stops it.

## What it changes, and puts back

PUTBACK (in the script) runs at the end of every run, through CLEANUP,
however the run ends:

- DUA2: dismounted and deallocated, and its profile set back to the
  DISK template's, `(S:RWPL,O:RWPL,G:R,W)` (D09 opens it to the world);
- the MOUNT alarm disabled (J01 enables it; the VAX's SHOW AUDIT/ALL
  in dev192's S00 shows it off before);
- the files case I writes on SCR191 (`[000000]MN193*.*`) deleted, and
  MN193.EXE removed from the known file list if I04 left it there;
- OPA0: enabled as an operator again (G07 disables it);
- the logical names SCR_DEV and WORK193, and TESTER's copies and logs,
  deleted.

## The setup

As `testdata/mnt191`'s: simh's VAX with the scratch volume `SCR191` in
rq2 (DUA2:) and rq3 (DUA3:) empty, through the connection `mnt191`
(`~/.govax/default_root/connections/mnt191.connection`, the
configuration `/Users/tom/Projects/vax/bin/vax-mnt191.conf`). No case
needs the author's hands at `sim>`. The cases write on SCR191 and
delete what they wrote. Z01, the last case, may leave DUA2 unloaded.
If the next probe finds DUA2 off line, put the volume back with
`attach rq2 /Users/tom/Projects/vax/data/scr191.dsk` at `sim>`.

On the VAX, SYS$BATCH must exist (SETUP starts it), and TESTER
(`SYS$SYSDEVICE:[TESTER]`, UIC [200,201], no privileges) must be
there, as for mnt191 and dev192.

## Running it

    govax probe --connection mnt191 testdata/mnt193

The run asks for SYSTEM's password. It should take about half an hour,
most of it the batch jobs and the operator-assisted mounts. A case can
be run again by itself, into a capture of its own:

    govax probe --connection mnt191 --case G04 \
        --output testdata/mnt193/vax/mnt193-g04.capture testdata/mnt193

## The cases

| Case | What it asks |
| ---- | ------------ |
| S00 | VMS's version, the drives, the operator, SYS$BATCH |
| A01 | MN193's map searched for the two images and their services; INSTALL LIST/FULL of both; their modules in IMAGELIB |
| B01 | `MN DEFS`: every `$MNTDEF` and `$DMTDEF` name MN193 knows, and its value |
| C01–C05 | the item list: none, unreadable, no DEVNAM, a length of zero, an unknown code, code 0, an unreadable buffer |
| C06–C08 | VOLNAM truncated, too long, in lower case, missing, with and without OVR_IDENT; OVR_IDENT with SHARE, SYSTEM, and GROUP |
| C09–C12 | two DEVNAMs and VOLNAMs; the tape items, the shadow-set items, VOLSET, FOREIGN, NOLABEL on a disk; MNT$_FLAGS four bytes long, and empty |
| C13 | DEVNAM a logical name, a terminal, the null device, a drive the VAX hasn't, a bad name, the empty drive |
| D01–D07 | SYSTEM's `$MOUNT` with no flags, SHARE, GROUP, SYSTEM, NOWRITE, NODISKQ and DISKQ, OWNER and VPROT, each beside the MOUNT command's equivalent |
| D08, D09 | TESTER's `$MOUNT` of each kind, the OPER items, OWNER and VPROT, refusals with two problems at once, the empty drive; D09 with DUA2 open to the world |
| E01–E04 | the messages: a mount, a wrong label, NOWRITE, DISKQ, the empty drive, without and with MNT$M_MESSAGE |
| F01–F04 | LOGNAM for a private, shared, group, and system volume, after the mount and after the dismount |
| F05, F06 | a subprocess's private mount; a subprocess that allocated the drive, then ended |
| G01, G02 | an assisted `$MOUNT` at OPA0: the request, Ctrl/Y and EXIT; with MESSAGE, Ctrl/Y, CONTINUE, then EXIT |
| G03–G07 | a batch job's: the waiting process's state, REPLY/ABORT; REPLY/TO "SUBSTITUTE DUA2"; MESSAGE in the log; the job stopped while it waits; no operator |
| G08 | TESTER's assisted mount without TMPMBX and PRMMBX |
| H01 | `$DISMOU`'s each flag on SYSTEM's private volume |
| H02, H03 | the device's errors; a logical name for the device |
| H04–H07 | TESTER's `$DISMOU`, plain and ABORT, of SYSTEM's system, group, private, and shared volumes |
| H08 | a volume two jobs share: the mount count at each step, and a job that ends with its mount |
| I01 | another job's file open: `$DISMOU`, then OVR_CHECKS; DMT; an open and a channel on the marked volume; the job stopped |
| I02 | the same with DISMOUNT, then DISMOUNT/OVERRIDE=CHECKS |
| I03, I04 | SYSTEM's own file open, then closed; an installed image on the volume |
| J01 | the MOUNT alarm: a program's mount and dismount, then the commands' |
| Z01 | `$DISMOU` with no flags, then `$MOUNT` again (last, since it may unload the drive) |

## The run

`vax/mnt193.capture` is the author's run on VMS 7.1 at the simh VAX,
2026-12-19, every case passing. G08 in it isn't valid: the job ran the
probe directory's MNT193J.COM, whose MN193 TESTER couldn't activate
(`-RMS-E-PRV`). REQUEST now submits the copy in the log's directory,
and `testdata/mnt193b` runs G08 again, with the questions the run left
open. What the run showed is in the phase doc's "What the probe
showed".

In batch, MNT193D.COM's PID line prints an address (`%X7FFEC96C`): the
PID is a string of hex digits, so F$TYPE calls it INTEGER, and F$FAO's
`!XL` takes the string's address. The oracle masks that line.

multitest's `TestMNT193Oracle` (subtask 11) is to run the probe at
govax and hold it to the capture.
