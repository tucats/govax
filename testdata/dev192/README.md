# dev192: device security, templates, and alarms

Phase 192's probe (`docs/planning/PHASE-192 - device security.md`,
subtask 2): what VMS 7.1 gives each device class as its template and
each device as its profile; what `$ASSIGN`, `$ALLOC`, DCL's ALLOCATE,
and `$QIO` ask of a profile, for an account with no privileges and for
SYSTEM without its privileges; a template changed; SET AUDIT's alarms
on devices; and which profiles, templates, and alarm settings a boot
keeps. The *Guide to System Security* (OpenVMS VAX 6.0, 4.8.3 and
chapter 6) and the DCL Dictionary's SET AUDIT describe these; the cases
ask what they leave open.

## The files

- `dev192.probe` — the probe: the script, the files sent, the capture.
- `dev192.script` — the cases, at OPA0: as SYSTEM, which is also an
  operator enabled for SECURITY, so the alarms are in the capture.
- `DV192.MAR` — DV192, built in SETUP: one device service a run
  (`DV op device [number]`): `$ASSIGN`, `$ALLOC`, a read or write
  `$QIO` of a terminal, a disk, or a mailbox, virtual, logical, or
  physical, `$CREMBX` of a permanent mailbox, `$DELMBX`. It writes R0
  and the IOSB. A disk's writes put back the block they read, so the
  volume never changes.
- `DEV192J.COM` — the batch job, run as TESTER (UIC [200,201], no
  privileges): P1 names the case.
- `DEV192S.COM` — `@DEV192S device`: SHOW SECURITY, `F$GETDVI`'s items
  (`?` where it refuses one), and SHOW DEVICE/FULL; `#NODEV` for a
  device the VAX hasn't.
- `DEV192A.COM` — the alarm settings saved (`SAVE`, SHOW AUDIT/ALARM
  into `AUD192.LIS`) and ACL alarms turned on and off around H04 only if
  they were off.
- `DEV192T.COM` — `@DEV192T template protection`: SET
  SECURITY/CLASS=SECURITY_CLASS/PROFILE=TEMPLATE, on one line.

## What it changes, and puts back

VMS keeps a disk's profile, the class templates, and SET AUDIT's
settings across a boot, so the probe changes them only where it puts
them back. PUTBACK (in the script) runs at the end of every run, through
CLEANUP, however the run ends:

- the alarms it enables (`ACCESS`, `CREATE`, `DELETE`, `DEACCESS` for
  DEVICE, and `MOUNT`) disabled, and ACL alarms disabled only if they
  were off when SETUP saved the settings;
- the MAILBOX and TERMINAL templates set to the Guide's values,
  `(S:RWPL,O:RWPL,G:RWPL,W:RWPL)` and `(S:RWPL,O:RWPL,G,W)`;
- DUA2:'s and DUA3:'s profiles set to the DISK template's,
  `(S:RWPL,O:RWPL,G:R,W)`, and TTA1:'s and TTA2:'s to the TERMINAL
  template's, their ACLs deleted;
- the mailboxes, the queue DEV192_LPQ, and TESTER's copies deleted.

**After the run, check two things in the capture.** S00's SHOW AUDIT/ALL
against PUTBACK's last SHOW AUDIT/ALARM: an alarm the VAX had before the
run that PUTBACK disabled must be enabled again by hand. And A01's
templates against the values above: if the VAX's MAILBOX or TERMINAL
template was something else, set it back with `@DEV192T`.

## The setup

The probe needs, beyond simh's usual system disk (rq0, never touched)
and exchange (rq1):

- **rq2** holding the scratch volume labeled `SCR191` (mnt191's,
  `/Users/tom/Projects/vax/data/scr191.dsk`); DUA3: stays empty;
- **the line printer** enabled, so VMS finds LPA0: at boot, printing to
  a new host file;
- **the tape drives**, which simh's VAX 8600 has enabled as it comes
  (TQ, TS, TU: VMS's MUA0:, MSA0:, MTA0:), no tape in them; the cases
  look at MUA0: and MTA0: only if VMS finds them.

simh's configuration file `/Users/tom/Projects/vax/bin/vax-dev192.conf`:

    attach rq0 /Users/tom/Projects/vax/data/rq0-ra92.dsk
    attach rq1 %1
    attach rq2 /Users/tom/Projects/vax/data/scr191.dsk
    set lpt enabled
    attach -n lpt /Users/tom/Projects/vax/data/dev192.lpt
    boot rq0

and the connection `dev192` (`~/.govax/default_root/connections/dev192.connection`)
is `mnt191.connection` with `vax-dev192.conf` in its TRANSPORT. G01
types `BOOT RQ0` at `sim>` to boot again, as the file's last line does;
a configuration that boots otherwise needs G01's REBOOT changed.

On the VAX, before the run (once, at the console): TTA1: and TTA2:
must be terminal units no one is logged in at, and no queue of the
VAX's own may be started on LPA0: (`SHOW QUEUE/DEVICE/ALL`; stop one
with `STOP/QUEUE/NEXT name`, and start it again after the run).

## Running it

    govax probe --connection dev192 testdata/dev192

The run asks for SYSTEM's password, which G01's login after the boot
uses too. G01, the last case, shuts VMS down with SYSMAN's SHUTDOWN
NODE, waits for `sim>`, types `BOOT RQ0`, waits for the startup's end,
logs in again, and mounts the exchange volume again. If the VAX doesn't
stop at `sim>` by itself, the script hands over the keyboard: press
Ctrl/E, then Ctrl/\\, and it boots. The whole run should take about
half an hour, most of it the batch jobs and the boot.

G01 can be run again by itself, into a capture of its own, the first
run's kept:

    govax probe --connection dev192 --case G01 \
        --output testdata/dev192/vax/dev192-g01.capture testdata/dev192

## The cases

| Case | What it asks |
| ---- | ------------ |
| S00 | VMS's version, SHOW DEVICE, SHOW AUDIT/ALL as the VAX has it, the printer's queues |
| A01 | SHOW SECURITY/CLASS=SECURITY_CLASS of DEVICE (the templates) and of SECURITY_CLASS |
| A02 | each device's profile, `$GETDVI` items, and SHOW DEVICE/FULL, as SYSTEM sees them: OPA0:, TTA1:, TTA2:, NLA0:, MBA0:, a mailbox with the template's protection and one closed to group and world, LPA0:, DUA0:, DUA2:, DUA3:, the tapes |
| A03 | the same profiles as TESTER may see them |
| B01 | TESTER's `$ASSIGN`, `$ALLOC`, and ALLOCATE of each device; a direct write to LPA0: with its queue stopped |
| B02 | the same of LPA0: with a queue started on it |
| B03 | the same of DUA2: with its volume mounted /SYSTEM |
| B04 | TTA1: opened to TESTER by W:R, W:W, and an ACL granting TESTER READ |
| B05 | TTA2: allocated to SYSTEM: DEVALLOC or NOPRIV first, closed and open |
| C01 | TESTER's reads and writes of TTA1:, virtual, logical, and physical, under W:R, W:W, and W:RWPL |
| C02 | TESTER's reads and writes of the two mailboxes, virtual and logical |
| D01 | TESTER's logical and physical block reads and write-backs on DUA2:, mounted, under W, W:R, W:RL, W:RP, W:RWL, W:RWP, then not mounted under W:RWLP |
| D02 | SYSTEM without BYPASS, SYSPRV, LOG_IO, PHY_IO, READALL, and GRPPRV: block I/O with R alone, then LOG_IO, then PHY_IO, then RL, then RWPL |
| E01 | the MAILBOX template closed to group and world: a new mailbox's profile and an old one's; TESTER's attempt to change the template |
| F01 | SET PROTECTION/DEVICE, the old form |
| H01 | SHOW AUDIT, /ALARM, and /AUDIT |
| H02 | `ACCESS=FAILURE` for DEVICE: the alarms of TESTER's refusals (TTA1:, OPA0:, DUA2:'s blocks, a mailbox) |
| H03 | `ACCESS=SUCCESS` for DEVICE, a few seconds only: SYSTEM's `$ASSIGN`, a block read, a mailbox write, `$ALLOC` |
| H04 | an alarm ACE on TTA1: and on a mailbox, ACL alarms on: TESTER's access and SYSTEM's |
| H05 | `CREATE`, `DELETE`, and `DEACCESS` for DEVICE: a mailbox made and deleted, a channel deassigned |
| H06 | `MOUNT`: a mount and a dismount |
| H07 | TESTER's SHOW AUDIT and SET AUDIT |
| H08 | `/ENABLE` and `/DISABLE` of one keyword on one line |
| G01 | across a boot: DUA3:'s profile, TTA1:'s, the TERMINAL template, and an alarm set, the VAX rebooted, each shown again |

Every SET AUDIT raises an alarm of its own, so OPA0:'s view of each is in
the capture too.

The capture is `vax/dev192.capture`, from the author's run on
2026-12-18 (G01 run again the same day). multitest's `TestDEV192Oracle`
runs the probe at govax, set up as the VAX was (`dev192System`), and
holds every case but S00 (each system's own setup) and G01 (a reboot;
`TestSecurityObjectsAcrossBoot` and `TestAuditSettingsAcrossBoot` hold
its rule) to it, after masks for what each system has of its own (PIDs,
times, the system volume, the VAX's DECnet rights, its SET AUDIT image's
own mailboxes). A02 is compared on its profiles and security items
only, the rest being the simh VAX's hardware; B02 is listed as
differing (VMS's print symbiont is a process that owns LPA0:).
`TestDEV192Diff` compares a saved govax capture (`DEV192_DUMP`,
`DEV192_GOT`) case by case, for working on the oracle.
