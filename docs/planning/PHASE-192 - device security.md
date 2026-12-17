# Phase 192: Device security

## Goal

Every device has a security profile (owner, protection, ACL), and the
profile decides who may use the device, as on VMS. Phase 191 gave a disk
drive its profile and checked it at MOUNT and INITIALIZE. This phase does
the rest of PLAN.md's candidate phase "Device security":

1. **Each device class's template.** A device takes its first profile
   from its class's template: DISK, TERMINAL, PRINTER, MAILBOX, TAPE,
   and DEFAULT for the rest (NL:). SHOW SECURITY/CLASS=SECURITY_CLASS
   DEVICE shows the templates, and SET SECURITY/CLASS=SECURITY_CLASS
   /PROFILE=TEMPLATE=name changes one for the devices made after it.
2. **`$ASSIGN`, `$ALLOC`, and ALLOCATE ask the profile.** Assigning a
   channel to a device that isn't shareable, and allocating any device,
   need read, write, or control access.
3. **`$QIO` asks the profile.** A read needs R access and a write W
   access to a device that isn't shareable. Logical and physical I/O
   ask for the L and P bits as well as LOG_IO and PHY_IO.
4. **Terminals change hands at login.** A terminal's owner becomes the
   user's UIC at login and goes back to [SYSTEM] at logout, so idle
   units, OPA0:, and the printers are closed to ordinary users, and a
   user's own terminal is open to them.
5. **Profiles kept across a boot.** Disks' profiles and the class
   templates are kept, as VMS keeps them in VMS$OBJECTS.DAT; the other
   devices' are made again at each boot.

A probe of VMS 7.1 on the author's simh VAX (`testdata/dev192`) settles
the templates and what the manual leaves open.

Security alarms and audits on device access were also on the candidate
list. They need VMS's auditing subsystem, which govax doesn't have
(Question 1).

## Survey

### What govax does today

- **Three kinds of device protection.** A disk drive has a profile
  (`corevms/secobjects.go`, `deviceProfile`, held on the System by
  device name): VMS's DISK template, [1,4] and `(S:RWPL,O:RWPL,G:R,W)`,
  until `$SET_SECURITY` or SET SECURITY/CLASS=DEVICE changes it. A
  mailbox keeps its own protection mask and owner, from `$CREMBX`'s
  `promsk` and the creator's UIC (`mailbox.go`), and `$ASSIGN` asks it
  for read or write access (`mayAssign`). A printer's `DVI$_VPROT` is a
  constant (`getdvi.go`, `printerProtection`, from `testdata/prt161`'s
  D03) that decides nothing. Every other device has no protection.
  `findDeviceObject` gives every device the disks' default profile, so
  SHOW SECURITY/CLASS=DEVICE of TTA0: shows the DISK template's values.
- **`$ASSIGN`** (`corevms/devices.go`, `serviceSysAssign`) refuses a
  device allocated to another job (SS$_DEVALLOC, unless SHARE or the
  same process tree) and a mailbox the process may neither read nor
  write (SS$_NOPRIV). It asks nothing else. A device that isn't
  shareable becomes the assigner's (`newChannel`), as VMS's implicit
  allocation.
- **`$ALLOC` and ALLOCATE** (`devices.go`, `allocateDevice`;
  `dclcmd/allocate.go`) refuse a device allocated to another
  (DEVALLOC), a mounted one or a mailbox (DEVMOUNT), and nothing else.
  `$ALLOC` has no spooled devices to need ALLSPOOL (`privrules.go`).
- **`$QIO`.** Disk logical and physical block I/O ask LOG_IO (or
  PHY_IO) and PHY_IO alone (`disklogical.go`, `ruleDiskLogical`,
  `ruleDiskPhysical`, Phase 94's probe cases 271 to 277). A terminal's
  `IO$_SETCHAR` asks LOG_IO or PHY_IO. No function asks the device's
  protection.
- **Terminals.** A login makes the line's unit (TTA*n*, TTW*n*, OPA0:)
  and sets the device's owner (`OwnUIC`, `PID`): SHOW TERMINAL says
  "Owner: ALICE". Logging out gives OPA0: back to [1,4]
  (`multitest/console_test.go`). The profile doesn't follow the owner.
- **An experiment** (a throwaway multitest test, 2026-12-17, two
  unprivileged users ALICE and BOB in group 200):
  - ALICE's `OPEN/WRITE X _TTA1:` of BOB's terminal: `%SYSTEM-W-DEVALLOC`.
    A logged-in user's terminal is already closed to others.
  - ALICE's `ALLOCATE TTA1:` before BOB logged in succeeded; BOB's
    login then took TTA1 anyway, and ALICE's open of it was DEVALLOC.
    So an allocation doesn't let her read his keys.
  - ALICE's `OPEN/WRITE Y _TTA5:` of an idle unit succeeded, the write
    going nowhere (as VMS 7.1 wrote to an idle unit for SYSTEM in
    `testdata/mu151`'s T01).
  - ALICE's `ALLOCATE OPA0:` and `ALLOCATE LPA0:` **succeeded**. On VMS
    both are refused to a user outside the system group by the
    TERMINAL and PRINTER templates (`G,W`: no access). An unprivileged
    user can take the console's device or a printer with no queue
    started on it.
  - ALICE's `SHOW SECURITY/CLASS=DEVICE TTA0:` of her own terminal:
    `%SYSTEM-F-NOPRIV`. The profile is the disks' default, owned by
    [SYSTEM], not by her.
  - `ALLOCATE NLA0:` is DEVMOUNT; what VMS 7.1 says is for the probe.
- **The security classes** (`getsecurity.go`, `securityClasses`) are
  read-only objects with access names. govax has no templates: SHOW
  SECURITY/CLASS=SECURITY_CLASS shows each class's own profile only.
- **`$CHECK_ACCESS` and `$CHKPRO`** already take a device's profile
  (`DeviceProfile`), so they follow whatever this phase decides.
- **No auditing.** Alarm and audit ACEs are kept, shown, and matched,
  and do nothing (DEVIATIONS.md, Phase 93). govax's only alarms are the
  listeners' break-in alarms (`alarm.go`, Phase 150), sent in
  AUDIT$SERVER's form; there is no SET AUDIT, no journal, no ANALYZE/AUDIT.
- **No tapes, no spooled devices, no `/FOREIGN` mounts.** The printers
  are held by their queue's symbiont when it's started (Phase 161,
  `holdPrinters`), not spooled with SET DEVICE/SPOOLED.

### What VMS does (*OpenVMS VAX 6.0 Guide to System Security*, 4.8.3 and 5.5.2)

- **Types of access.** A shareable device has read, write, physical,
  logical, and control access. A device that isn't shareable has only
  read, write, and control; "the device driver rather than the
  operating system's security policy defines the access requirements
  for other types of operations."
- **`$ASSIGN`.** "Assigning a channel to a nonspooled, nonshareable
  device requires read access, write access, control access, or any
  combination. Assigning a channel to a shareable device has no access
  requirement." The VSI system services text says the same of `$ALLOC`:
  "Read, write, or control access to the device is required."
- **`$QIO` to a disk or tape.** "Any logical I/O function requires
  physical or logical access plus read access to read a block
  (READLBLK) or write access to write a block (WRITELBLK). Any physical
  I/O function requires physical access plus either read access ... or
  write access." Virtual I/O on a Files-11 volume is the file's and the
  volume's business. "Access to devices without mounted volumes
  requires privilege." What LOG_IO and PHY_IO do beside these is open
  (the probe's D).
- **`$QIO` to other devices.** Virtual I/O is made logical. For a
  shareable device (a mailbox), logical I/O needs privilege or L
  access, physical I/O privilege or P access. For one that isn't
  shareable (a terminal, a printer), "the operating system checks only
  for read or write access to perform virtual and logical I/O
  functions. Any physical I/O function requires privilege." Table 4-3
  lists the functions: READVBLK, READLBLK, READPBLK, READPROMPT,
  TTYREADALL, TTYREADPALL, and the others need read access; WRITEVBLK,
  WRITELBLK, WRITEPBLK, and the others need write access.
- **Templates** (4.8.3.4), owner [SYSTEM] in each:

  | Template | Class | Protection |
  | --- | --- | --- |
  | BUS, CARD READER, COMMUNICATION | DC$_BUS, DC$_CARD, DC$_SCOM | S:RWPL,O:RWPL,G,W |
  | DEFAULT | the rest | S:RWPL,O:RWPL,G:RWPL,W:RWPL |
  | DISK | DC$_DISK | S:RWPL,O:RWPL,G:R,W |
  | MAILBOX | DC$_MAILBOX | S:RWPL,O:RWPL,G:RWPL,W:RWPL |
  | PRINTER | DC$_LP | S:RWPL,O:RWPL,G,W |
  | REALTIME, WORKSTATION | DC$_REALTIME, DC$_WORKSTATION | S:RWPL,O:RWPL,G:RWPL,W:RWPL |
  | TAPE | DC$_TAPE | S:RWPL,O:RWPL,G:R,W |
  | TERMINAL | DC$_TERM | S:RWPL,O:RWPL,G,W |

- **A new device's profile** (4.8.3.5). Devices made at configuration
  take their class's template. Disks and tapes too; "once the device is
  visible within a cluster, its profile, with any modifications, is
  retained across system restarts", and a later change to the template
  doesn't reach them. A device cloned from a template device takes the
  template device's profile. A mailbox takes the MAILBOX template, its
  owner the creator's UIC, its protection `promsk` when that isn't 0.
  A terminal takes the TERMINAL template, "when LOGINOUT.EXE runs, ...
  the owner becomes the UIC of the process logging in", and the
  original profile comes back at logout.
- **Privileges** (4.8.3.6). "All logical or physical I/O to a spooled
  device requires privilege." LOG_IO and PHY_IO let a process do
  logical and physical `$QIO`s; PHY_IO grants LOG_IO.
- **Permanence** (4.8.3.8, 4.8.9.5). Disks' and tapes' profiles are kept
  in VMS$OBJECTS.DAT; other devices' are made again at each boot. The
  security class objects and their templates are kept there too.
- **Changing a template** (5.5.2.2): `SET SECURITY/CLASS=SECURITY_CLASS
  /PROFILE=TEMPLATE=MAILBOX /PROTECTION=(S:RWPL,O:RWPL,G,W) DEVICE`
  changes it for new mailboxes; each existing one is changed by SET
  SECURITY/CLASS=DEVICE. It needs control or write access to the
  security class object, whose template is S:RW,O:RW,G:R,W:R (4.8.9).
  SHOW SECURITY/CLASS=SECURITY_CLASS DEVICE shows the class object's own
  profile, then each template ("Template: DISK", owner, protection,
  ACL).
- **Auditing** (4.8.3.7). For a device that isn't shareable, an access
  event at `$ASSIGN`; for a shareable one, at `$QIO`; creation and
  deletion of a virtual device (a mailbox). Each needs SET AUDIT's
  classes enabled and AUDIT$SERVER's journal (chapter 6).

### What the manual leaves open (for the probe)

- Whether VMS 7.1's templates are the 6.0 guide's, and what SHOW
  SECURITY/CLASS=SECURITY_CLASS DEVICE prints.
- The order of `$ASSIGN`'s refusals (DEVALLOC, NOPRIV), and its
  status for a device the process may not use.
- Whether LOG_IO or PHY_IO stands in for the L and P bits, or is needed
  as well, on a Files-11 volume, and what a process with L access but
  no privilege gets.
- Whether a terminal's read and write checks are made at `$ASSIGN`
  only or at each `$QIO` (a channel assigned with R access writing).
- A terminal's profile while its user is logged in (owner, and whether
  the protection changes), and OPA0:'s.
- NL:'s, MBA0:'s (the mailbox template device), a mailbox's, and
  LPA0:'s profiles; ALLOCATE of NLA0:.
- `F$GETDVI`'s OWNUIC and VPROT for each class.
- SET PROTECTION/DEVICE, the old form, on 7.1.
- Whether a disk's changed profile and a changed template survive a
  reboot (case G, by hand).

## Decisions

These are recommendations until the author's review (the questions
below).

1. **One profile for every device.** The System's table of profiles,
   keyed by device name, holds one for each device that exists. A
   device gets its profile when it is made: `iodev` Define of a disk,
   a terminal unit at login or at startup, `$CREMBX`'s mailbox, NLA0:,
   a printer. `findDeviceObject`, SHOW SECURITY, `$GET_SECURITY`,
   `$SET_SECURITY`, `$CHECK_ACCESS`, and `$CHKPRO` all read it. A
   mailbox's protection and owner move into its profile, and
   `printerProtection` goes; `DVI$_VPROT` and SHOW DEVICE/FULL's "Dev
   Prot" and "Owner UIC" come from the profile where the probe says VMS
   took them from it. A device deleted (a mailbox, a TTW unit retired)
   takes its profile with it; a disk's stays (Decision 7).
2. **The templates** are the guide's table, as the probe confirms them,
   in a table keyed by device class (the table-driven way govax models
   such things). govax has disks, terminals, printers, mailboxes, and
   NL:, so DISK, TERMINAL, PRINTER, MAILBOX, and DEFAULT are used; TAPE
   and the rest are shown and changeable and decide nothing, since
   govax makes no such devices. A changed template reaches devices made
   afterwards only, as on VMS.
3. **SHOW and SET SECURITY/CLASS=SECURITY_CLASS** gain DEVICE's
   templates: SHOW lists the class object's profile, then each template,
   in VMS's layout (from the probe); `SET ... /PROFILE=TEMPLATE=name
   /PROTECTION /OWNER /ACL DEVICE` changes one, with write or control
   access to the DEVICE class object (S:RW,O:RW,G:R,W:R, owner
   [SYSTEM]). Other classes' templates stay as they are (files keep
   their own defaults; nothing else in govax makes objects from a
   template). `$SET_SECURITY` and `$GET_SECURITY`'s template items
   follow if VMS's are in the System Services manual; else DCL only,
   logged.
4. **Terminals** (`TERMINAL`, S:RWPL,O:RWPL,G,W): a unit's profile is
   the template while idle; a login sets its owner to the user's UIC
   (the profile's owner and the device's `OwnUIC` the same field, not
   two), and logout puts the template's owner back. The protection
   doesn't change at login unless the probe shows it does. OPA0: is a
   terminal like the others. TTW units, made per browser, are terminals
   cloned from a template; their profile is the TERMINAL template
   (VMS's TTW-like units, LTA and RTA, cloned from a template device
   whose profile is the template's).
5. **`$ASSIGN`, `$ALLOC`, and ALLOCATE** ask the profile under
   `security.Check`: for `$ASSIGN`, a device that isn't shareable needs
   R, W, or C access, a shareable one (a disk, NL:, a mailbox) nothing
   beyond what a mailbox asks today (its read or write check stays,
   now over its profile); for `$ALLOC` and ALLOCATE, R, W, or C for any
   device. The refusal is SS$_NOPRIV, after DEVALLOC or before it as
   the probe shows. govax's own processes that hold devices (a
   symbiont's printer, the login's terminal) don't go through `$ASSIGN`
   and aren't asked.
6. **`$QIO`** asks the profile through one table, function code to the
   access it needs, beside the drivers' own function tables: for a
   device that isn't shareable, Table 4-3's read and write functions
   need R and W (checked at each `$QIO` or at `$ASSIGN`, as the probe
   shows), and physical I/O needs PHY_IO. For a disk, logical I/O needs
   L or P access with R or W, physical I/O P with R or W; whether LOG_IO
   and PHY_IO replace or join these is the probe's D, and Phase 94's
   rules (`ruleDiskLogical`, `ruleDiskPhysical`) are rewritten to match.
   A mailbox's logical I/O needs L or LOG_IO, physical P or PHY_IO. A
   refusal is `$QIO`'s R0, SS$_NOPRIV, as Phase 94's are.
7. **Permanence: SYS$SYSTEM:VMS$OBJECTS.DAT** on the system volume,
   VMS's file by name, govax's format by content (VMS's record layout
   is not in the manuals: a sequential file of govax's own records, one
   per disk profile or changed template, the format documented in the
   code; unconfirmed). It is written on each change of a disk's profile
   or of a template, and read when the system starts, before
   STARTUP.COM, so that SYSTARTUP_VMS.COM sees the kept profiles. A
   missing file is the templates as shipped; a file that can't be read
   is the same, and the operator is told (OPCOM, and `--verbose`). Each
   profile root has its own system volume, so each profile its own
   objects (Phase 173). Disks only: govax has no tapes.
8. **SET PROTECTION/DEVICE**, if VMS 7.1 still takes it (the probe's
   F), is SET SECURITY/CLASS=DEVICE/PROTECTION by another name.
9. **Auditing is not in this phase** (Question 1): alarms and audits of
   device access need SET AUDIT's event classes, AUDIT$SERVER, and the
   journal, which serve files, logins, and privileges as much as
   devices. PLAN.md gets a candidate phase "Security auditing".
10. **Nothing else changes for the console of a single-user govax.**
    Its process has SYSTEM's UIC and privileges, so the profiles never
    refuse it; the rules are the same in every system, as privileges
    are.
11. **What relied on the old openness** is fixed in the phase: tests
    and probes' govax sides that ALLOCATE or open a device as an
    unprivileged user, RUN/DETACH's `/INPUT` and `/OUTPUT` of a
    terminal (Phase 174), WHAT, and the batch jobs' NLA0:.

## Questions for the author's review

1. **Auditing.** Security alarms and audits on device access need VMS's
   auditing subsystem (SET and SHOW AUDIT, AUDIT$SERVER and
   SECURITY.AUDIT$JOURNAL, ANALYZE/AUDIT, alarm and audit ACEs firing
   on files and devices alike). I recommend leaving it out of this phase
   and adding a candidate phase "Security auditing" that does it for
   every object class at once. Or should a first step (device alarms
   only, to OPCOM's SECURITY class, as the listeners' break-in alarms
   are sent) be done here?
2. **Where the kept profiles live.** I recommend
   SYS$SYSTEM:VMS$OBJECTS.DAT on the system volume (VMS's place, kept
   with the system, backed up with it, and separate for each profile).
   The other choice is a host file in the profile's root
   (`objects.json`), easier to read and repair from the host but not
   where a VMS administrator looks.
3. **The probe's by-hand steps.** Case G needs a reboot of the simh VAX
   mid-probe (set a disk's profile and a template, SHUTDOWN, boot, look
   again, put them back). Is a reboot all right, and does your simh VAX
   have a tape drive (TQ, MUA0:) configured, so the TAPE template can be
   seen on a device? If not, the manual's word stands, logged as
   unconfirmed.
4. **Strictness for existing users.** With VMS's templates, an
   unprivileged user can no longer ALLOCATE or open idle terminal units,
   OPA0:, or a printer (COPY to LPA0: with no queue started, which
   Phase 161 allowed). I recommend VMS's templates as they are; an
   administrator opens a device with SET SECURITY, kept across a boot
   for disks, in SYSTARTUP_VMS.COM for the rest. Or should a
   configuration key loosen the printers?

## The probe (`testdata/dev192`)

Run with `govax probe` on VMS 7.1 on the author's simh VAX: SYSTEM at
OPA0:, TESTER (UIC [200,201], no privileges) as a batch job, as in
`testdata/mnt191`. Programs in MACRO do the `$ASSIGN`, `$ALLOC`, and
`$QIO` cases and write each status in hex. Every profile changed is put
back at the end.

- **A. Templates and profiles.** SHOW SECURITY/CLASS=SECURITY_CLASS
  DEVICE; SHOW SECURITY/CLASS=DEVICE and SHOW DEVICE/FULL of OPA0:,
  TTA1: (idle), NLA0:, MBA0:, a mailbox made by a program (with `promsk`
  0 and not 0), LPA0:, DUA2:, and MUA0: if there is one; `F$GETDVI`'s
  OWNUIC, VPROT, PID, and DEVCHAR's SHR bit for each.
- **B. TESTER's `$ASSIGN` and `$ALLOC`.** TTA1:, OPA0: (SYSTEM logged
  in there), LPA0: (its queue stopped, then started), NLA0:, DUA2:
  (mounted and not), MBA0:, SYSTEM's mailbox. DCL's ALLOCATE of the
  same. Then SYSTEM gives TTA1: `W:R`, `W:W`, and an ACL granting TESTER
  READ, and TESTER tries again; and an allocated device (DEVALLOC or
  NOPRIV first).
- **C. `$QIO` to a terminal.** TESTER's channel to TTA1: with `W:R`
  only: IO$_WRITEVBLK, IO$_WRITELBLK, IO$_READVBLK with a time-out;
  with `W:W` only, the read; IO$_WRITEPBLK with `W:RWPL`.
- **D. Logical and physical I/O on a disk.** DUA2: mounted /SYSTEM by
  SYSTEM: TESTER's IO$_READLBLK and IO$_READPBLK of block 1 with the
  default protection, `W:R`, `W:RL`, `W:RP`, `W:RWL`, and WRITELBLK with
  `W:RWL` (the volume a scratch one); the same unmounted. SYSTEM with
  LOG_IO and PHY_IO turned off by SET PROCESS/PRIVILEGES, with `S:R`
  only.
- **E. Templates changed.** SYSTEM's SET SECURITY/CLASS=SECURITY_CLASS
  /PROFILE=TEMPLATE=MAILBOX/PROTECTION=(S:RWPL,O:RWPL,G,W) DEVICE; a new
  mailbox's profile and an old one's; TESTER's attempt at the same
  (NOPRIV?); the template put back.
- **F. The old form.** SET PROTECTION=(W:R)/DEVICE TTA1:, and SHOW
  SECURITY after it.
- **G. Across a boot** (by hand, Question 3): SYSTEM sets DUA3:'s
  profile and the TERMINAL template, and TTA1:'s; reboot; SHOW SECURITY
  of each; all put back.

multitest's `TestDEV192Oracle` runs the probe at govax with the drives
and units matched, and holds every case but G to VMS's capture; G's
rule has a test of its own that restarts a system on the same root.

## Subtasks

1. **The plan**: this doc, the PLAN.md row, the candidate phase marked.
   (done 2026-12-17)
2. **The probe**: `testdata/dev192`'s probe, scripts, programs, and
   README; the author's run on the simh VAX; the findings folded into
   the decisions and the open rules settled.
3. **One profile per device** (Decisions 1, 4): the table on the
   System, each device's profile made with it, mailboxes' and printers'
   protection folded in, a terminal's owner at login and logout,
   profiles going with deleted devices; SHOW SECURITY, SHOW
   DEVICE/FULL, and `$GETDVI` from it; tests in corevms.
4. **The templates** (Decisions 2, 3): the class table, SHOW and SET
   SECURITY/CLASS=SECURITY_CLASS's templates, the class object's
   access, the services' items if any; tests in corevms and dclcmd.
5. **`$ASSIGN`, `$ALLOC`, and ALLOCATE** (Decision 5): the checks and
   their order; tests in corevms and a multitest test (ALICE refused
   OPA0:, LPA0:, and an idle unit, then allowed once the operator opens
   one).
6. **`$QIO`** (Decision 6): the function table, terminals' and
   printers' read and write, physical I/O, disks' L and P with LOG_IO
   and PHY_IO, mailboxes'; Phase 94's rules rewritten; tests.
7. **SET PROTECTION/DEVICE** (Decision 8), if the probe shows it.
8. **VMS$OBJECTS.DAT** (Decision 7): the format, written on a change,
   read at start before STARTUP.COM, the missing and unreadable file;
   a multitest test across a restart on one root.
9. **The tree** (Decision 11): what relied on the old openness fixed;
   the full suite green.
10. **The oracle**: `TestDEV192Oracle`.
11. **The security review**: the experiment's findings (OPA0:, the
    printers, idle units) re-walked; multitest tests of each path at a
    remote terminal; SECURITY.md's devices and its survey's lists.
12. **The documents**: USERS-GUIDE.md (SET and SHOW SECURITY, ALLOCATE,
    SHOW DEVICE, the system manager's devices), HELP, VAX-VMS-INTERNALS.md
    (a device's protection), DEVIATIONS.md (Phase 93's and Phase 191's
    device bullets), PLAN.md's candidate "Security auditing", CLAUDE.md.
13. **The author's hands-on check**: a checklist (an unprivileged user
    refused a printer and OPA0:; the operator opens a device; a
    template changed and a new mailbox; a disk's profile kept across a
    restart).
14. **The close-out**: PLAN.md's summary, "Where things stand".

## Progress log

### 2026-12-17

- Planned. The survey read `corevms`'s devices, mailboxes, `$GETDVI`,
  and the security objects, the *Guide to System Security*'s 4.8.3,
  4.8.9, and 5.5.2, and VSI's `$ALLOC` and `$ASSIGN`. A throwaway
  multitest test (not kept) showed an unprivileged user allocating
  OPA0: and LPA0: and opening an idle terminal unit, and a logged-in
  user's terminal already refused to others.

## Where things stand

Planned 2026-12-17; the questions above wait for the author's review.
