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
   templates are kept on the system volume, as VMS keeps them in
   VMS$OBJECTS.DAT; the other devices' are made again at each boot.
6. **Security alarms on devices.** SET AUDIT/ALARM and SHOW AUDIT, and
   the alarms a device's access raises (by its class, or by an alarm ACE
   on its ACL) and a mailbox's creation and deletion, sent to the
   operators enabled for SECURITY, as AUDIT$SERVER sends them. The
   alarm settings are kept across a boot.

A probe of VMS 7.1 on the author's simh VAX (`testdata/dev192`) settles
the templates, the alarms' texts, and what the manuals leave open.

Audits, the other half of VMS's security auditing (the journal
SECURITY.AUDIT$JOURNAL and ANALYZE/AUDIT), and alarms for objects other
than devices, are left to a candidate phase of their own (Question 1).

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
  deletion of a virtual device (a mailbox). Each is reported when SET
  AUDIT has its event class enabled (chapter 6).

### What VMS's alarms are (the DCL Dictionary's SET AUDIT; the guide's chapter 6)

- **SET AUDIT** "provides the management interface to the security
  auditing system" and needs SECURITY. `/ALARM` makes it apply to
  alarms, "messages displayed on an operator terminal" enabled with
  REPLY/ENABLE=SECURITY; `/AUDIT` to audits, records in the audit
  journal. `/ENABLE` and `/DISABLE` (processed last) take the event
  keywords; `/CLASS` names the object class for the object keywords,
  FILE by default. "Values set by the command are saved so it is
  unnecessary to set them each time the system starts up."
- **The keywords** that concern devices: `ACCESS=(condition[:access,...])`,
  every object of a class (conditions ALL, BYPASS, FAILURE, GRPPRV,
  READALL, SUCCESS, SYSPRV; accesses READ, WRITE, LOGICAL, PHYSICAL,
  CONTROL, and the others); `ACL`, "an event requested by an audit or
  alarm ACE in the access control list of an object"; and the creation
  and deletion of objects. The use of SET AUDIT itself is always
  reported ("This category cannot be disabled", 6.1). The others
  (BREAKIN, LOGIN, LOGFAILURE, AUTHORIZATION, PRIVILEGE, ...) are
  events of logins and the system.
- **An alarm's text** is AUDIT$SERVER's OPCOM message, which govax
  already sends for the listeners' break-in alarms (`alarm.go`, Phase
  150): "Security alarm (SECURITY) on node, system id: n", "Auditable
  event: Object access", the time, PID, process name, username, process
  owner, terminal, then "Object class name: DEVICE", "Object name:",
  "Access requested:", "Status:", and "Privileges used:" (the guide's
  example 6-5, an audit record of the same event). VMS 7.1's exact
  fields for a device are the probe's.
- **govax today** has REPLY/ENABLE=SECURITY (needing SECURITY,
  `ruleReplySecurity`) and AUDIT$SERVER's message form, and sends the
  listeners' break-in alarms whatever is set: no SET AUDIT decides
  them.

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
- Whether a disk's changed profile, a changed template, and SET AUDIT's
  settings survive a reboot (case G).
- SHOW AUDIT's layout and VMS 7.1's alarm settings as shipped; the
  text of a device's alarms (access, ACL, a mailbox made and deleted),
  and of SET AUDIT's own; which access a refused `$ASSIGN` names.

### What the probe showed (VMS 7.1, 2026-12-18)

`testdata/dev192/vax/dev192.capture` (every case but G01) and
`dev192-g01.capture` (G01 run again by itself). TESTER is [200,201]
(group PROT93), SYSTEM [1,4]; the drives are as the README sets them,
MUA0:, MSA0:, and MTA0: there with no tape.

- **The templates (A01)** are the guide's, eleven of them, in this
  order: DISK, TAPE, COMMUNICATION, TERMINAL, CARDREADER, PRINTER,
  WORKSTATION, REALTIME, BUS, MAILBOX, DEFAULT. Each is owned by
  [SYSTEM] but MAILBOX, owned by **[0,0]** (the creator, at `$CREMBX`).
  The DEVICE class object is [SYSTEM] (S:RW,O:RW,G:R,W:R), and the
  SECURITY_CLASS class object has one template, DEFAULT, the same.
  SHOW SECURITY/CLASS=SECURITY_CLASS DEVICE prints the class object's
  profile, then each template indented two ("  Template: DISK") with its
  owner, protection, and ACL indented six.
- **The profiles (A02).** Idle TTA1: and TTA2:, OPA0: (SYSTEM logged in),
  LPA0:: the TERMINAL and PRINTER templates, owner [SYSTEM]; the disks
  and tapes: DISK and TAPE's. **NLA0: is owned by [1,1]**, the DEFAULT
  template's protection. **MBA0: doesn't exist** (`F$GETDVI`'s EXISTS is
  false). A mailbox's owner is its creator's UIC, and its protection is
  `promsk`'s: 0 gives (S:RWPL,O:RWPL,G:RWPL,W:RWPL), FF00 gives
  (S:RWPL,O:RWPL,G,W). SHOW DEVICE/FULL's "Owner UIC" and "Dev Prot"
  and `F$GETDVI`'s OWNUIC and VPROT are the profile's, VPROT written
  with a file's letters ("SYSTEM=RWED, OWNER=RWED, GROUP=R, WORLD":
  P is E, L is D). A terminal's DEVTYPE is 0 until a user sets it.
- **SHOW SECURITY of a device (A03)** asks READ access
  (`$GET_SECURITY`'s ACL alarm in H04 says so): TESTER is refused
  (NOPRIV) every device whose world category has nothing, and shown
  NLA0: and DEV192_MB0. The templates' SHOW needs the class object's
  READ, which the world has.
- **`$ASSIGN` and `$ALLOC` (B01–B05)**, TESTER's:
  - A device allocated to another process (OPA0: at SYSTEM's login,
    TTA2: allocated by SYSTEM, LPA0: held by its started queue's
    symbiont) is **DEVALLOC**, before the protection is asked: TTA2: at
    (W:RWPL) is still DEVALLOC.
  - A nonshareable device (a terminal, LPA0:, a tape) without R, W, or
    C access: `$ASSIGN` and `$ALLOC` NOPRIV. TTA1: at (W:R), at (W:W),
    or with an ACE granting TESTER READ: both succeed.
  - A shareable device (a disk, NLA0:, a mailbox): `$ASSIGN` succeeds
    whatever the protection (DUA2: at (G:R,W), DEV192_MBP at (G,W));
    `$ALLOC` asks the protection (NOPRIV for both).
  - `$ALLOC` of a mounted disk is **DEVMOUNT**, of NLA0: **DEVALLOC**
    (govax says DEVMOUNT), and of a mailbox the world may use succeeds.
  - DCL's ALLOCATE gives the same statuses; RMS's OPEN of LPA0: is
    RMS$_PRV with its queue stopped and **RMS$_DNR** with it started.
- **`$QIO` to a terminal (C01)**, TESTER's channel to TTA1:: virtual
  and logical reads need R, virtual and logical writes W, checked at
  each `$QIO` (a channel assigned at (W:R) can't write). Physical reads
  and writes are **NOPRIV even at (W:RWPL)**: privilege only.
- **`$QIO` to a mailbox (C02).** At (G,W), TESTER's `$ASSIGN` succeeds
  and every read and write, virtual or logical, is NOPRIV; at the
  template's protection all succeed.
- **Block I/O on a disk (D01, D02)** needs privilege whatever the
  profile. TESTER's logical and physical reads of DUA2: are NOPRIV at
  (W), (W:R), (W:RL), (W:RP), (W:RWL), (W:RWP), mounted, and at
  (W:RWLP) not mounted. SYSTEM with BYPASS, SYSPRV, READALL, GRPPRV,
  LOG_IO, and PHY_IO turned off is refused at (S:R), (S:RL), and
  (S:RWPL); LOG_IO gives the logical read, not the physical; PHY_IO
  gives both. The L and P bits gave nothing anywhere the probe looked;
  a `/FOREIGN` mount was not tried.
- **A changed template (E01)** reaches no mailbox: with MAILBOX at
  (G,W), a new mailbox with `promsk` 0 is still (G:RWPL,W:RWPL), and an
  old one unchanged. TESTER's change of a template is NOPRIV (the class
  object gives the world R only).
- **SET PROTECTION=(W:R)/DEVICE (F01)** works on 7.1, $STATUS
  %X10000001, and changes only the categories given, as SET
  SECURITY/PROTECTION does ((W:R) on (S:RWPL,O:RWPL,G,W) is
  (S:RWPL,O:RWPL,G,W:R)).
- **SHOW AUDIT (S00, H01)**: `/ALARM` lists "System security alarms
  currently enabled for:", `/AUDIT` the audits, neither both; `/ALL`
  adds the journal, the server, and archiving first. As shipped on this
  VAX, alarms and audits are ACL, Authorization, Audit: illformed,
  Breakin: dialup,local,remote,network,detached, Logfailure:
  batch,dialup,local,remote,network,subprocess,detached. A class's
  settings follow as "  DEVICE access:" and "    Failure:     read,..."
  or "    Other:       create,deaccess,delete".
- **SET AUDIT/ALARM (H02, H05–H08)** raises its own alarm, "Security
  alarm state set", heading "Security alarm (SECURITY) and security
  audit (SECURITY)" (the AUDIT event is audited too). With `/CLASS` it
  names "Object class name: DEVICE" and "Alarm flags:" that class's
  (`FAILURE: (READ,WRITE,PHYSICAL,LOGICAL,CONTROL)` for an ACCESS keyword
  without accesses, `OTHER: (CREATE,DEACCESS,DELETE)`, or `none`);
  without, every system flag enabled after the change
  (`ACL,MOUNT,AUTHORIZATION`, then BREAKIN:, LOGFAIL:, AUDIT: lines,
  continued 27 columns in). `/ENABLE=MOUNT/DISABLE=MOUNT` raises two,
  the enable then the disable, and leaves it disabled. TESTER's SHOW
  AUDIT and SET AUDIT: **NOSECURITY** (%X10002934), not NOPRIV.
- **A device's access alarm (H02–H04)**, heading "Security alarm
  (SECURITY) on node, system id: n", is "Auditable event: Object
  access", an "Event information:" line for `$ASSIGN` ("channel
  assignment request ($ASSIGN)"), `$ALLOC` ("device allocation request
  ($ALLOC)"), and `$GET_SECURITY` ("object security profile display
  request ($GET_SECURITY)") but none for a `$QIO`; Event time, PID,
  Process name, Username, Process owner, "Terminal name:" for an
  interactive process only, Image name, Object class name, Object name
  (`_node$dev:`); for a failure, "Object owner:" and "Object protection:
  SYSTEM:RWPL, OWNER:RWPL, GROUP:, WORLD:"; Access requested; Status.
  What raised one:
  - ACCESS=FAILURE: a refused `$ASSIGN` of TTA1: (Access requested
    READ) and a refused mailbox read. **No alarm** for DEVALLOC (OPA0:)
    nor for a disk read refused for want of LOG_IO: only the profile's
    refusals are alarms.
  - ACCESS=SUCCESS: SYSTEM's `$ASSIGN` of TTA1: (READ,WRITE), a disk's
    logical read (READ, at the `$QIO`; the `$ASSIGN` of a shareable
    device raises none), a mailbox write (two alarms, WRITE and then
    LOGICAL), `$ALLOC` of TTA2: (READ,WRITE). VMS's own SET AUDIT image
    raises some through its mailboxes; govax's SET AUDIT has none.
  - ACL, with an ACE `(ALARM=SECURITY,ACCESS=READ+WRITE+SUCCESS+FAILURE)`:
    the matching accesses only (SYSTEM's SHOW SECURITY, TESTER's
    refused `$ASSIGN`, TESTER's mailbox write, SYSTEM's `$ASSIGN`), not
    SET SECURITY/ACL, which asks CONTROL.
  - CREATE and DELETE: "Object creation" (no Access requested) at
    `$CREMBX` of a permanent mailbox, "Object deletion" (Access
    requested: LOGICAL) at `$DELMBX`. **DEACCESS raised nothing** at a
    terminal's `$DASSGN`.
  - MOUNT (a system event, not a class's): "Volume mount", Object class
    name VOLUME, the volume's owner and protection, Volume name, Device
    name, Mount flags (`/NOASSIST/MESSAGE/SYSTEM`); "Volume dismount"
    with Logical name and Dismount flags.
  - No "Privileges used:" line appeared: no access in the probe was
    granted by a privilege.
- **Across a boot (G01).** DUA3:'s profile, the TERMINAL template, and
  the alarm settings are kept. TTA1:'s profile is not: after the boot
  every terminal, OPA0: included, has the TERMINAL template as changed.
  The permanent mailboxes are gone.

## Decisions

The author's review is folded in; so is the probe (2026-12-18).

1. **One profile for every device.** The System's table of profiles,
   keyed by device name, holds one for each device that exists. A
   device gets its profile when it is made: `iodev` Define of a disk,
   a terminal unit at login or at startup, `$CREMBX`'s mailbox, NLA0:
   (owner [1,1], the DEFAULT template's protection), a printer. A
   mailbox's profile is its creator's UIC and `promsk`'s protection, 0
   meaning (S:RWPL,O:RWPL,G:RWPL,W:RWPL); the MAILBOX template decides
   nothing at `$CREMBX`, as on VMS 7.1 (E01). `findDeviceObject`, SHOW SECURITY, `$GET_SECURITY`,
   `$SET_SECURITY`, `$CHECK_ACCESS`, and `$CHKPRO` all read it. A
   mailbox's protection and owner move into its profile, and
   `printerProtection` goes. The profile's owner is its own field
   (`iodev.Device.Security`), not the device's OwnUIC: a channel
   assigned to a terminal makes the assigner its OwnUIC (the implicit
   allocation) but not the owner its protection is checked against, or
   TESTER's channel at (W:R) would have written as owner (C01). A login
   sets both; `DVI$_VPROT` and SHOW DEVICE/FULL's "Dev
   Prot" and "Owner UIC" come from the profile where the probe says VMS
   took them from it (it does: A02), VPROT in a file's letters. A device deleted (a mailbox, a TTW unit retired)
   takes its profile with it; a disk's stays (Decision 7).
2. **The templates** are VMS 7.1's eleven, in its order (A01), in a
   table keyed by device class (the table-driven way govax models such
   things); MAILBOX's owner is [0,0]. govax has disks, terminals,
   printers, mailboxes, and NL:, so DISK, TERMINAL, and PRINTER decide
   profiles; MAILBOX and DEFAULT, like TAPE and the rest, are shown and
   changeable and decide nothing (A02, E01). A changed template reaches
   devices made afterwards only, and every terminal at the next boot
   (G01).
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
   doesn't change at login (the probe could show only SYSTEM's own
   login; the guide's rule, unconfirmed beyond it). OPA0: is a terminal
   like the others. A terminal's profile is made again at each start
   from the template (G01). TTW units, made per browser, are terminals
   cloned from a template; their profile is the TERMINAL template
   (VMS's TTW-like units, LTA and RTA, cloned from a template device
   whose profile is the template's).
5. **`$ASSIGN`, `$ALLOC`, and ALLOCATE** ask the profile under
   `security.Check`: for `$ASSIGN`, a device that isn't shareable needs
   R, W, or C access, a shareable one (a disk, NL:, a mailbox) nothing:
   the mailbox's `$ASSIGN` check goes, its reads and writes asked at
   the `$QIO` instead (B01, C02). For `$ALLOC` and ALLOCATE, R, W, or C
   for any device. The order (B): allocated to another process,
   DEVALLOC; mounted, DEVMOUNT; then the profile, NOPRIV; then, for
   `$ALLOC`, a device another process has a channel to, DEVALLOC (NLA0:;
   where this falls against NOPRIV is unconfirmed, NLA0: being open to
   all). govax's own processes that hold devices (a
   symbiont's printer, the login's terminal) don't go through `$ASSIGN`
   and aren't asked.
6. **`$QIO`** asks the profile through one table, function code to the
   access it needs, beside the drivers' own function tables: Table
   4-3's read and write functions need R and W, at each `$QIO` (C01),
   on a terminal, a printer, and a mailbox; physical I/O to a terminal
   or printer needs PHY_IO whatever the profile (C01). A disk's block
   I/O keeps Phase 94's rules (`ruleDiskLogical`, `ruleDiskPhysical`:
   LOG_IO or PHY_IO, and PHY_IO), the profile asking nothing more (D01,
   D02); virtual I/O stays the file's and volume's. A mailbox's write
   also raises a LOGICAL access event (H03); whether L access is needed
   beside W the probe can't say (its mailboxes had L), so govax asks
   R or W only and reports the LOGICAL event as an alarm where L is
   granted (unconfirmed). A refusal is `$QIO`'s R0, SS$_NOPRIV, as
   Phase 94's are. RMS's open of a printer held by its symbiont is
   RMS$_DNR (B02).
7. **Permanence: SYS$SYSTEM:VMS$OBJECTS.DAT** on the system volume
   (Question 2), VMS's file by name, govax's format by content (VMS's
   record layout is not in the manuals: a sequential file of govax's
   own records, one per disk profile or changed template, the format
   documented in the code; unconfirmed). It is written on each change
   of a disk's profile or of a template, and read when the system
   starts, before STARTUP.COM, so that SYSTARTUP_VMS.COM sees the kept
   profiles. A missing file is the templates as shipped; a file that
   can't be read is the same, and the operator is told (OPCOM, and
   `--verbose`). Each profile root has its own system volume, so each
   profile its own objects (Phase 173). Disks only: govax has no tapes.
   Only the system's own code writes the file; it is protected
   (S:RWED,O:RWED,G,W), owned by [SYSTEM], so a user can't edit their
   way to a device.
8. **SET PROTECTION/DEVICE** is SET SECURITY/CLASS=DEVICE/PROTECTION
   by another name, the categories given changed and the rest kept
   (F01); its $STATUS %X10000001.
9. **Alarms are in this phase; audits aren't** (Question 1).
   - **SET AUDIT/ALARM** with `/ENABLE`, `/DISABLE` (processed last,
     each raising its own alarm: H08), and `/CLASS`, needing SECURITY
     (refused NOSECURITY: H07), keeps every event keyword VMS 7.1
     takes, so that SHOW AUDIT shows what was set. SHOW AUDIT (with
     `/ALARM`, `/AUDIT`, `/ALL`) in VMS's layout (S00, H01), and SHOW
     AUDIT itself needs SECURITY. The settings as shipped are this
     VAX's (S00), alarms and audits alike.
   - **What raises an alarm here**: a device's access granted or
     refused by its profile, by `ACCESS` with `/CLASS=DEVICE` (the
     condition: success, failure, or the privilege that granted it; the
     access asked) or by an alarm ACE on its ACL with `ACL` enabled; not
     a DEVALLOC or DEVMOUNT, nor a refusal for want of LOG_IO or PHY_IO
     (H02); a permanent mailbox made or deleted, by CREATE and DELETE
     (H05; *any* mailbox, as subtask 10 found: VMS 7.1 raised them for
     its SET AUDIT image's temporary mailboxes too); a volume mounted
     or dismounted, by MOUNT (H06, a system
     event the probe showed cheap to have); and every SET AUDIT
     (VMS's AUDIT event, which can't be disabled). DEACCESS is kept and
     raises nothing for a device, as on VMS 7.1 (H05). The listeners'
     break-in alarms (Phase 150) come under `BREAKIN` and are sent only
     while it is enabled, as it is as shipped.
   - **Where access is checked**, so where an alarm is raised: at
     `$ASSIGN` for a device that isn't shareable, at `$QIO` (each read
     and write, H03), at `$ALLOC`, at SHOW SECURITY (READ, with
     `$GET_SECURITY`'s event information) and SET SECURITY (CONTROL),
     MOUNT, and INITIALIZE. A device's profile is checked in one Go
     function (`security.Check` behind it), which raises the alarm, so
     no path can check without it (a test lists the callers, as
     `TestNoUncheckedAccess` does for RMS).
   - **The alarm** is AUDIT$SERVER's OPCOM message of the SECURITY
     class, sent as `alarm.go` sends one, with the fields VMS 7.1 gave
     (the survey's last section): the event information line for
     `$ASSIGN`, `$ALLOC`, and `$GET_SECURITY`, the terminal for an
     interactive process, the owner and protection for a failure.
     An alarm raised by a `$QIO` on every block would flood the
     operators as on VMS; govax doesn't thin them.
   - **Other classes' events** (files' access and ACL alarms, logins,
     privileges, authorization) are kept by SET AUDIT and raise
     nothing here; **`/AUDIT`** is kept and shown, and SET AUDIT/AUDIT
     warns that govax keeps no journal (a govax message). Both are
     PLAN.md's new candidate "Security auditing", with the journal and
     ANALYZE/AUDIT.
   - **The settings are kept across a boot**, as VMS keeps them, in
     SYS$MANAGER:VMS$AUDIT_SERVER.DAT on the system volume (VMS's name,
     govax's format, protected as VMS$OBJECTS.DAT is).
10. **Nothing else changes for the console of a single-user govax.**
    Its process has SYSTEM's UIC and privileges, so the profiles never
    refuse it; the rules are the same in every system, as privileges
    are.
11. **What relied on the old openness** is fixed in the phase: tests
    and probes' govax sides that ALLOCATE or open a device as an
    unprivileged user, RUN/DETACH's `/INPUT` and `/OUTPUT` of a
    terminal (Phase 174), WHAT, the batch jobs' NLA0:, and COPY to
    LPA0: by a user outside the system group with no queue started
    (Phase 161), now refused as on VMS (Question 4).

## Questions for the author's review, and the answers

The author answered on 2026-12-17: "1. alarms should go in this phase
2. on the system volume. 3. Yes, you can reboot the simh as part of the
probe. 4. Keep VMS's rule".

1. **Auditing.** Security alarms and audits on device access need VMS's
   auditing subsystem (SET and SHOW AUDIT, AUDIT$SERVER and
   SECURITY.AUDIT$JOURNAL, ANALYZE/AUDIT, alarm and audit ACEs firing
   on files and devices alike). I recommended leaving it out and adding
   a candidate phase "Security auditing", or else doing a first step
   here: device alarms, to OPCOM's SECURITY class.
   **Answer: alarms go in this phase** (Decision 9). Audits and other
   classes' alarms are the candidate phase.
2. **Where the kept profiles live**: SYS$SYSTEM:VMS$OBJECTS.DAT on the
   system volume, or a host file in the profile's root.
   **Answer: on the system volume** (Decision 7), and so are the alarm
   settings.
3. **The probe's by-hand steps.** Case G needs a reboot of the simh VAX
   mid-probe. Is that all right, and is there a tape drive (MUA0:)?
   **Answer: the reboot is all right.** The tape drive wasn't answered:
   the probe looks for MUA0: and skips its cases if there is none.
4. **Strictness for existing users.** With VMS's templates, an
   unprivileged user can no longer ALLOCATE or open idle terminal
   units, OPA0:, or a printer (COPY to LPA0: with no queue started,
   which Phase 161 allowed). VMS's templates, or a configuration key
   loosening the printers?
   **Answer: keep VMS's rule** (Decision 11); no key.

## The probe (`testdata/dev192`)

Run with `govax probe` on VMS 7.1 on the author's simh VAX: SYSTEM at
OPA0:, TESTER (UIC [200,201], no privileges) as a batch job, as in
`testdata/mnt191`. Programs in MACRO do the `$ASSIGN`, `$ALLOC`, and
`$QIO` cases and write each status in hex. SYSTEM is enabled for the
SECURITY class (REPLY/ENABLE=SECURITY) throughout, so OPA0:'s capture
holds every alarm. Every profile, template, and alarm setting changed is
put back at the end. MUA0:'s cases run only if SHOW DEVICE MU finds it.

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
- **H. Alarms.** SHOW AUDIT/ALL as shipped; SET AUDIT/ALARM
  /ENABLE=ACCESS=(FAILURE,SUCCESS)/CLASS=DEVICE, and OPA0:'s view of
  TESTER's refused and granted `$ASSIGN` of TTA1:, a `$QIO` on SYSTEM's
  mailbox, and SYSTEM's own (SYSPRV and BYPASS conditions, enabled one
  at a time); `ACL` enabled and an alarm ACE on TTA1:
  (`(ALARM=SECURITY,ACCESS=READ+WRITE+SUCCESS+FAILURE)`), the same
  accesses; a mailbox made and deleted with the creation and deletion
  keywords; SET AUDIT's own alarm; TESTER's SET AUDIT and SHOW AUDIT
  (NOPRIV?); `/DISABLE` with `/ENABLE` on one line; SHOW AUDIT after
  each; everything disabled again.
- **G. Across a boot** (Question 3; last, as it reboots the VAX; run
  again by itself after the first run, 2026-12-18):
  SYSTEM sets DUA3:'s profile, TTA1:'s, the TERMINAL template, and an
  alarm (`ACCESS=FAILURE` for DEVICE); the script runs SHUTDOWN and
  boots the VAX through the connection (the author's go-ahead,
  2026-12-17), logs in again, and shows each with SHOW SECURITY and SHOW
  AUDIT; then all are put back.

multitest's `TestDEV192Oracle` runs the probe at govax with the drives
and units matched, and holds every case but G to VMS's capture; G's
rule has a test of its own that restarts a system on the same root.

As written (subtask 2), the probe adds to these: D02, SYSTEM's block
I/O with BYPASS, SYSPRV, LOG_IO, and PHY_IO turned off (the L and P
bits for a process in the system category); H05's DEACCESS; and H06,
the `MOUNT` event, an alarm Decision 9 leaves out unless the probe shows
it worth having. `testdata/dev192/README.md` has the final list, the
setup, and what the run changes and puts back.

## Subtasks

1. **The plan**: this doc, the PLAN.md row, the candidate phase marked.
   (done 2026-12-17)
2. **The probe**: `testdata/dev192`'s probe, scripts, programs, and
   README (written 2026-12-17); the author's run on the simh VAX; the
   findings folded into the decisions and the open rules settled.
   (done 2026-12-18)
3. **One profile per device** (Decisions 1, 4): the table on the
   System, each device's profile made with it, mailboxes' and printers'
   protection folded in, a terminal's owner at login and logout,
   profiles going with deleted devices; SHOW SECURITY, SHOW
   DEVICE/FULL, and `$GETDVI` from it; tests in corevms.
   (done 2026-12-18)
4. **The templates** (Decisions 2, 3): the class table, SHOW and SET
   SECURITY/CLASS=SECURITY_CLASS's templates, the class object's
   access, the services' items if any; tests in corevms and dclcmd.
   (done 2026-12-18)
5. **`$ASSIGN`, `$ALLOC`, and ALLOCATE** (Decision 5): the checks and
   their order, through the one checking function (Decision 9); tests
   in corevms and a multitest test (ALICE refused OPA0:, LPA0:, and an
   idle unit, then allowed once the operator opens one).
   (done 2026-12-18)
6. **`$QIO`** (Decision 6): the function table, terminals' and
   printers' read and write, physical I/O, disks' L and P with LOG_IO
   and PHY_IO, mailboxes'; Phase 94's rules rewritten; tests.
   (done 2026-12-18)
7. **SET PROTECTION/DEVICE** (Decision 8), if the probe shows it.
   (done 2026-12-18)
8. **VMS$OBJECTS.DAT** (Decision 7): the format, written on a change,
   read at start before STARTUP.COM, the missing and unreadable file;
   a multitest test across a restart on one root.
   (done 2026-12-18)
9. **SET AUDIT and SHOW AUDIT** (Decision 9): the grammar, every
   keyword kept, SECURITY, `/ENABLE` and `/DISABLE`'s order, `/AUDIT`'s
   warning, SHOW AUDIT's layout, SET AUDIT's own alarm,
   VMS$AUDIT_SERVER.DAT; tests in dclcmd and corevms.
   (done 2026-12-18)
10. **Device alarms** (Decision 9): the checking function raising them
    (the condition and access matched against the settings and against
    alarm ACEs), mailboxes made and deleted, the listeners' break-in
    alarms under BREAKIN, the test that no device check goes around it;
    multitest tests with a security operator at one terminal.
    (done 2026-12-18)
11. **The tree** (Decision 11): what relied on the old openness fixed;
    the full suite green.
    (done 2026-12-18)
12. **The oracle**: `TestDEV192Oracle`.
    (done 2026-12-18)
13. **The security review**: the experiment's findings (OPA0:, the
    printers, idle units) re-walked; alarms that can't be silenced by a
    user, nor raised in a flood by one (a `$QIO` loop) without the
    operator having asked for them; the kept files' protection;
    multitest tests of each path at a remote terminal; SECURITY.md's
    devices, alarms, and its survey's lists.
    (done 2026-12-18)
14. **The documents**: USERS-GUIDE.md (SET and SHOW SECURITY, SET and
    SHOW AUDIT, ALLOCATE, SHOW DEVICE, the system manager's devices and
    alarms), HELP, VAX-VMS-INTERNALS.md (a device's protection, alarms),
    DEVIATIONS.md (Phase 93's and Phase 191's device bullets, Phase 150's
    alarms), PLAN.md's candidate "Security auditing", CLAUDE.md.
    (done 2026-12-18)
15. **The author's hands-on check**: a checklist (an unprivileged user
    refused a printer and OPA0:; the operator opens a device; a
    template changed and a new mailbox; an alarm on a terminal seen at
    the console; a disk's profile and an alarm setting kept across a
    restart).
    (done 2026-12-18)
16. **The close-out**: PLAN.md's summary, "Where things stand".
    (done 2026-12-18)

## Progress log

### 2026-12-17

- Planned. The survey read `corevms`'s devices, mailboxes, `$GETDVI`,
  and the security objects, the *Guide to System Security*'s 4.8.3,
  4.8.9, and 5.5.2, and VSI's `$ALLOC` and `$ASSIGN`. A throwaway
  multitest test (not kept) showed an unprivileged user allocating
  OPA0: and LPA0: and opening an idle terminal unit, and a logged-in
  user's terminal already refused to others.
- The author's review: alarms in this phase, the kept profiles on the
  system volume, the simh VAX may be rebooted in the probe, VMS's rule
  for printers. Folded into the goal, the survey (VMS's alarms, from
  the DCL Dictionary's SET AUDIT and the guide's chapter 6), Decisions
  7, 9, and 11, the probe's G and H, and subtasks 9, 10, and 13.
- Subtask 2, the probe written: `testdata/dev192` (README.md, the probe
  and script, DV192.MAR, and four procedures). DV192 makes one device
  service a run (`DV op device [n]`): `$ASSIGN`, `$ALLOC`, a terminal's,
  disk's, or mailbox's read or write, virtual, logical, or physical,
  `$CREMBX` of a permanent mailbox, `$DELMBX`; a disk's writes put back
  the block they read. TESTER's cases are a batch job, as in mnt191.
  VMS keeps the templates, disks' profiles, and alarm settings across a
  boot, so the script puts back all it changes (PUTBACK, from CLEANUP
  too), ACL alarms only if they were off (`DEV192A.COM` reads SHOW
  AUDIT's listing saved at SETUP; the Guide's 6.6.1 has them on as
  shipped). G01 reboots through simh: SYSMAN's SHUTDOWN NODE, `BOOT
  RQ0` at `sim>`, LOGIN_DIALOG, the exchange mounted again. The program
  and procedures were run on a scratch govax for their syntax, and `govax
  probe --check` passes with no warnings. Along the way govax showed
  what the survey said: a new mailbox's SHOW SECURITY is the DISK
  template while its SHOW DEVICE/FULL and `DVI$_VPROT` give its own
  mask, and SHOW SECURITY/CLASS=SECURITY_CLASS is refused (IVKEYW).
  Waiting for the author's run.

### 2026-12-18

- **Subtask 2, the first run.** The author ran the probe on the simh
  VAX (`testdata/dev192/vax/dev192.capture`): 23 cases of 24 ran
  through, MUA0:, MSA0:, and MTA0: there (simh's VAX 8600 has its tape
  controllers enabled as it comes). G01 shut down and booted, then
  failed after the login: LOGIN_DIALOG's end had seen DCL's first
  prompt, and REBOOT's SYNC waited for a second. The cleanup ran
  outside the probe's directory, the exchange not mounted again, so
  DEV192T.COM, DEV192A.COM, and DV192.EXE weren't found: the TERMINAL
  template G01 set (G:R) wasn't put back (the alarms were, and ACL
  alarms were on from the start, as S00 shows; the profiles were;
  the mailboxes went with the boot). Fixed in the script: REBOOT
  doesn't wait for a second prompt; REMOUNT, called by REBOOT and
  first by PUTBACK, mounts the exchange and defines PROBE_DIR again
  where a boot took them away; RECOVER stops a batch job only where
  `$ENTRY` is defined. G01 is run again by itself
  (`--case G01`, into `vax/dev192-g01.capture`); its PUTBACK puts the
  TERMINAL template back. Seen on the way: VMS's accounting report shows
  a CPU time too small to measure as `17-NOV-1858 00:00:00.00`; govax
  shows `0 00:00:00.00` (TestAccountingDelta), and the oracle masks the
  line.

- **Subtask 2, G01 run again** by itself (`vax/dev192-g01.capture`):
  through the boot this time. A disk's profile, a template, and the
  alarm settings are kept; a terminal's profile is made again from the
  template; permanent mailboxes are gone. The cleanup put everything
  back.
- **Subtask 2 done: the findings folded in.** The survey's new section
  "What the probe showed" and Decisions 1, 2, 4, 5, 6, 8, and 9. What
  the probe changed: a mailbox's profile is its `promsk`'s, the
  template deciding nothing; `$ASSIGN` of a shareable device asks
  nothing, a mailbox's reads and writes asked at the `$QIO`; the order
  DEVALLOC, DEVMOUNT, NOPRIV; physical I/O to a terminal needs PHY_IO
  whatever the profile; a disk's block I/O keeps Phase 94's privilege
  rules, the L and P bits deciding nothing; SET AUDIT and SHOW AUDIT
  need SECURITY (NOSECURITY); only the profile's refusals are alarms;
  DEACCESS raises nothing; MOUNT alarms are cheap and kept. Unconfirmed:
  where a channel-held `$ALLOC`'s DEVALLOC falls against NOPRIV; whether
  a mailbox's write needs L; a terminal's protection at an ordinary
  user's login.

- **Subtask 3 done: one profile per device.** `iodev.Device.Security`
  holds each device's profile (owner, protection, ACL), so a deleted
  mailbox takes its profile with it; the device table calls the System
  when it makes a device (`DeviceTable.Made`), and `devprofile.go`
  gives it its class's template, a template owned by the creator ([0,0],
  MAILBOX's) giving the device's own owner (NLA0:'s [1,1], a mailbox's
  creator). The eleven templates are VMS 7.1's, in its order (changed by
  subtask 4). A disk's changed profile is kept by name
  (`System.keptProfiles`, for subtask 8 to write), so a drive made
  afterwards takes it; the old map of changed profiles is gone. A
  mailbox's protection moved from `Mailbox.Protection` into its
  profile, `$CREMBX`'s `promsk` whatever the template. A login makes
  the user the terminal's owner and keeps the profile it had, put back
  at logout (`loginProfile`, `logoutProfile`). `DVI$_VPROT` (and the
  DIB's) and SHOW DEVICE/FULL's "Dev Prot" are the profile's; a
  mounted disk's VPROT its volume's, as A02 showed. SET
  SECURITY/PROFILE=DEFAULT puts back the device's own class's template
  (`DeviceSecurity.Template`), not the DISK template for every device.
  Tests: `devprofile_test.go` (the templates, a profile per class,
  Redefine, a disk's kept profile, a terminal's at login), a mailbox's
  owner in `mbxprot_test.go`. corevms, dclcmd, console, and multitest
  pass unchanged: no oracle held a terminal's or printer's VPROT.

- **Subtask 4 done: the templates.** `corevms/templates.go`: every
  security class's own profile is [SYSTEM], (S:RW,O:RW,G:R,W:R), as A01
  showed DEVICE's and SECURITY_CLASS's (it was every access before,
  unconfirmed); `ShowClassSecurity` gives a class's profile and its
  templates (DEVICE's eleven as they are now, SECURITY_CLASS's DEFAULT,
  none for the others, unconfirmed), and `ChangeDeviceTemplate` changes
  one of DEVICE's with write or control access to the class, else
  NOPRIV; an unknown template is NOSUCHOBJECT (unconfirmed). DCL:
  `dclcmd/classsecurity.go`, SHOW SECURITY/CLASS=SECURITY_CLASS in A01's
  layout, and SET SECURITY/CLASS=SECURITY_CLASS/PROFILE=TEMPLATE[=name]
  with /PROTECTION, /OWNER, and /ACL (no name is DEFAULT, the DCL
  Dictionary's rule); CONSOLE.DCL's SET SECURITY gains /PROFILE. A
  class's own profile and other classes' templates can't be changed
  (NOPRIV). `$GET_SECURITY` and `$SET_SECURITY` have no template items
  in the manuals, so templates are DCL's only. Tests: dclcmd's
  `TestDeviceTemplates` (the layout and order, a template changed
  reaching a terminal made afterwards and not one made before,
  /PROFILE=TEMPLATE alone, SECURITY_CLASS's own, an unknown name),
  corevms's `TestDeviceTemplateAccess` (an ordinary user reads and is
  refused a change).
- Subtask 4's CONSOLE.DCL /PROFILE had no help line, which the console
  suite's `TestEveryQualifierHasHelp` caught after the commit (the
  subtask's run was filtered): SET SECURITY's /PROFILE and /CLASS's
  SECURITY_CLASS added to `set.hlp` with subtask 5. Lesson kept: the
  console suite runs whole before each commit.

- **Subtask 5 done: `$ASSIGN`, `$ALLOC`, and ALLOCATE.**
  `corevms/devaccess.go`: `deviceAccess`, the one function every
  device check goes through (subtask 10 raises its alarms), with the
  event that asked (`$ASSIGN`, `$ALLOC`, `$QIO`, the security services,
  MOUNT); `mayUseDevice` (R, W, or C by the device's profile);
  `ownedByAnother` (allocated to another process outside the tree, or
  a device that isn't shareable owned by one: a logged-in user's
  terminal, a symbiont's printer); `othersChannels`. `$ASSIGN`: a
  device another holds is DEVALLOC (SHARE still passes), then one that
  isn't shareable needs R, W, or C, else NOPRIV; a shareable one (a
  disk, NL:, a mailbox) asks nothing, so the mailbox's old `$ASSIGN`
  check (Phase 144, unconfirmed) went: C02 showed TESTER assigning a
  mailbox closed to it and refused each read and write, which the
  existing `$QIO` checks already did. `$ALLOC`'s order: DEVALRALLOC,
  DEVALLOC (held by another), DEVMOUNT (a mailbox no longer is: B01
  allocated one), NOPRIV (the profile), DEVALLOC (another's channel:
  the Internals book's 18.2.1, "the device reference count is
  nonzero"; the caller's own channels don't count, unconfirmed; NLA0:
  always counts, as B01's was). RMS's and DCL's opens of an idle
  terminal unit or a printer ask the same as `$ASSIGN` (NOPRIV, which
  RMS gives as RMS$_PRV); DCL's OPEN shows it as OPENIN or OPENOUT over
  RMS$_PRV, $STATUS %X1001829A as B01's (the name shown as typed,
  unconfirmed). A started queue's printer is its symbiont's, DEVALLOC
  first, so OPEN is RMS$_DNR as B02's.
- Tests: corevms's `devaccess_test.go` (`TestAssignNeedsAccess`,
  `TestAssignOwnedByAnother`, `TestAllocOrder`: B01's devices in its
  order, `TestOpenRecordDeviceNeedsAccess`); the mailbox tests brought
  to C02 (`TestMailboxProtection_assign`, `_setprot`), and
  `TestServiceSysAllocErrors`' mailbox now allocated. multitest: the
  tests where ALICE and BOB allocate RAM disks have the operator open
  the drives first (`openRAMDisks`), as VMS's DISK template refuses
  them (B01's DUA2:); `TestTerminalFiles` (mu151 ran as SYSTEM) has
  ALICE refused an idle TTA6: with OPENOUT and RMS$_PRV, and TTA7:
  opened by the operator. The whole console and multitest suites pass,
  and sshline, webline, consoledialog, cmd/govax.

- **Subtask 6 done: `$QIO`.** `corevms/qioaccess.go`: one table,
  device class and function code to the access it needs, asked at
  `$QIO`'s step 4 (after the function is found, SS$_ILLIOFUNC first)
  through `deviceAccess`, a refusal `$QIO`'s R0 SS$_NOPRIV with the
  event flag set and nothing queued. A terminal's virtual and logical
  reads (READVBLK, READLBLK, TTYREADALL, TTYREADPALL, READPROMPT) need
  R and its writes W, at each `$QIO` (C01); its physical reads and
  writes need PHY_IO whatever the profile (`ruleTerminalPhysical`,
  C01; whether P is also asked of a process with PHY_IO is
  unconfirmed, govax asking nothing more, as D01 showed of a disk's L
  and P). A mailbox's reads and writes, and WRITEOF, need R and W by
  its profile: the driver's own checks (by UIC and mask alone) moved
  into the table, so an ACL on a mailbox now counts too; physical
  functions as virtual, unconfirmed. RMS's open of a mailbox asks the
  same through `mayOpenMailbox`. The null device asks nothing. A
  disk's block I/O keeps Phase 94's rules in its driver
  (`ruleDiskLogical`, `ruleDiskPhysical`), the profile asking nothing
  more (D01, D02): nothing to rewrite. Printers have no `$QIO` driver
  in govax (LP isn't in `ioDrivers`), so there is nothing to ask yet;
  the table takes a printer's row when one comes. Sense and set mode
  ask the profile nothing (their privileges are the drivers').
- A single-user govax's process 1 never logged in at a terminal line,
  so its terminal (TTA0:) kept [SYSTEM] as owner and no owner process:
  a `--user` outside the system group would have been refused its own
  terminal's `$QIO`. `Environment.OwnConsoleTerminal`, called by the
  machine's LogIn and at each VMINIT's process 1, makes the user the
  terminal's owner process, owner UIC, and profile owner, now or when
  STARTUP.COM defines the device (`System.consoleUser`, asked by
  `giveProfile`). SHOW DEVICE/FULL TT: now shows SYSTEM as the owner
  process, as VMS shows the console's user.
- Tests: corevms's `TestQIOAsksProfile` (W:R refuses the writes, W:W
  the reads, on a channel already assigned; physical writes with and
  without PHY_IO; the null device) and `TestOwnConsoleTerminal` (the
  device defined before and after the login). The mailbox protection
  tests pass unchanged. Console, multitest, corevms, dclcmd, dclshell,
  sshline, webline, machine, cmd/govax, debugger, and edt pass; once,
  under load from three suites at once, system mode's
  `TestConsoleDialogScript` ran out of its minute, and passed alone and
  in a rerun of `TestSystemMode` (a flake, to watch).

- **Subtask 7 done: SET PROTECTION/DEVICE.** CONSOLE.DCL's SET
  PROTECTION gains /DEVICE; `dclcmd.SetProtection` takes it to SET
  SECURITY/CLASS=DEVICE/PROTECTION, the categories given changed and the
  rest kept, $STATUS %X10000001 (F01). Unconfirmed: /DEVICE with no code
  changes nothing, and /DEVICE with /DEFAULT is CLI's CONFLICT. HELP SET
  PROTECTION gains the form and /DEVICE. dclcmd's
  `TestSetProtectionDevice`; the console suite passes (/DE, now
  ambiguous, is in no test or procedure).

- **Subtask 8 done: VMS$OBJECTS.DAT.** `corevms/objectsfile.go`:
  SYS$SYSTEM:VMS$OBJECTS.DAT (DUA0:[SYSTEM.SYSEXE] on the system
  volume), text records, the first `GOVAX$OBJECTS 1`, then one record
  an object: `DISK name owner protection acl` for each kept disk
  profile, and `TEMPLATE name ...` for each DEVICE template that
  differs from VMS's as shipped, the owner and mask in hexadecimal and
  the ACL's entries as VMS lays them out in hexadecimal, or `-`.
  Written on each change of a disk's profile (`deviceObject.set`) or a
  template (`ChangeDeviceTemplate`): a new version owned by [SYSTEM],
  (S:RWED,O:RWED,G,W), and the old purged. Read when the machine makes
  each System (`machine.newRTL`, at STARTUP.COM's VMINIT, before its
  DEFINE/DEVICEs and SYSTARTUP_VMS.COM; RunStartup's start was too
  early, no System yet), and every device already made but a mailbox
  takes its profile again from what was read. Both go through a
  session of the system's own (`objectsSession`, system credentials),
  so that a user's change, or a single-user `--user`, doesn't need
  SYS$SYSTEM. A missing file is the templates as shipped; one that
  can't be read (`decodeObjects`: the header, five fields, the hex, an
  ACL that decodes, a known template and kind) is the same, and the
  operator is told, `%GOVAX-W-OBJECTS, VMS$OBJECTS.DAT not read` with a
  REASON line (a new message), through `PostOperatorReport`: OPCOM's
  NETWORK class and OPERATOR.LOG, the idle console, or the console's
  output. A write that fails is told the same way ("not written").
- multitest's `Options.SystemVolumeFile` names the system volume's
  host file, so that two Systems boot from one volume.
- Tests: corevms's `TestObjectsRoundTrip` and `TestObjectsBadFile`;
  multitest's `TestSecurityObjectsAcrossBoot` (a RAM disk's protection,
  DUA0:'s ACL, and the TERMINAL template changed; the file one version,
  [SYSTEM], (RWED,RWED,,); a second boot on the volume: the RAM disk
  defined again takes its kept profile, DUA0: has its ACL, the template
  is changed and ALICE's terminal has it with ALICE its owner; the file
  damaged, a third boot's MDA1: is the template's and OPERATOR.LOG has
  the report), in both modes. Console, multitest, corevms, dclcmd,
  dclshell, machine, cmd/govax, sshline, webline pass.

- **Subtask 9 done: SET AUDIT and SHOW AUDIT.** `corevms/audit.go` is
  the events: the flags (ACL, CONNECTION, INSTALL, MOUNT, NCP, SYSGEN,
  TIME, AUTHORIZATION, IDENTIFIER), the options with keywords (AUDIT,
  BREAKIN, LOGIN, LOGFAILURE, LOGOUT, PRIVILEGE, PROCESS), and each
  class's ACCESS conditions and kinds of access and its CREATE,
  DEACCESS, DELETE; shipped as VMS 7.1's (S00: ACL, AUTHORIZATION,
  AUDIT=ILLFORMED, BREAKIN's five, LOGFAILURE's seven), alarms and
  audits alike. `auditset.go` is SET AUDIT (SECURITY, else
  SS$_NOSECURITY, H07; every keyword checked before anything changes;
  /ENABLE then /DISABLE, each its own "Security alarm state set" alarm,
  H08) and SHOW AUDIT (S00, H01, H02, H05's layout). The alarm is an
  OPCOM message of the SECURITY class from AUDIT$SERVER: the head,
  then "Alarm flags:" with the flags, BREAKIN, LOGFAIL (its list broken
  after a comma), and AUDIT last (H07, H08); for a class's events,
  "Object class name:" and the class's own events, `FAILURE: (READ,...)`,
  `OTHER: (CREATE,DEACCESS,DELETE)`, or `none` (H02, H04, H05).
  `auditfile.go` keeps both sets in SYS$MANAGER:VMS$AUDIT_SERVER.DAT
  (DUA0:[SYSTEM.SYSMGR]), text records after `GOVAX$AUDIT 1`, written
  as VMS$OBJECTS.DAT is and read with it at the machine's start
  (`LoadSecurityFiles`); a file that can't be read is the shipped
  settings and a report to the operator.
- The grammar: SET AUDIT's /ENABLE and /DISABLE are a keyword type,
  `audit_events`, whose keywords take `$any` lists, so that DCL reads
  `(ACCESS=(SUCCESS:READ,WRITE),MOUNT)` (a plain `$any` list ended
  ACCESS's value at the colon's list, MAXPARM). `dcl.Result`'s new
  `KeywordTexts` gives each keyword as typed with its value, as
  CLI$GET_VALUE does; corevms takes `=` or `:` after a keyword. A
  keyword the type hasn't, read on that path, reached DCL unwrapped as
  govax's UNRECOGNIZED: `dcl.CommandError` now makes it IVKEYW (ABKEYW
  for an ambiguous one), as on the plain path.
- `dclcmd/audit.go`: /ENABLE or /DISABLE without /ALARM or /AUDIT is
  CLI's INSFPRM; /AUDIT's settings are kept and `%GOVAX-I-NOJOURNAL,
  audit settings kept, but no audit journal is written` (a new
  message). HELP SET AUDIT and HELP SHOW AUDIT.
- Unconfirmed: the places of the options and conditions VMS 7.1 didn't
  show (LOGIN, LOGOUT, PRIVILEGE, PROCESS; BYPASS, GRPPRV, READALL,
  SYSPRV), the classes' kinds of access but DEVICE's, the alarm's
  wrapping width (56, which breaks LOGFAIL's where VMS did), the system
  id (0: govax has no SCSSYSTEMID), SHOW AUDIT/ALL's server sections (VMS's
  values as shipped), INSFPRM, the "Security audit state set" alarm for
  /AUDIT, a line naming both a class's events and the system's raising
  the class's alarm only, an option keyword with no value (all its
  values), and PRIVILEGE's privilege names (not kept).
- Tests: corevms's `TestShowAuditShipped`, `TestAuditApply`,
  `TestAuditAlarmFlags` (H08's lines), `TestAuditFileRoundTrip`,
  `TestSetAuditAlarm`; dclcmd's `TestSetShowAudit`; multitest's
  `TestAuditSettingsAcrossBoot`.

- **Subtask 10 done: device alarms.** `corevms/devalarm.go`:
  `deviceAccess` now decides through `checkDevice` (each access asked
  in turn, so that an alarm names what was granted: SYSTEM's `$ASSIGN`
  "READ,WRITE", CONTROL left out when anything else was; a refusal the
  first asked, "READ") and raises the alarm the settings or an alarm
  ACE ask for: ACCESS's conditions (SUCCESS, FAILURE, and BYPASS,
  READALL, SYSPRV, GRPPRV by what gave the access) and kinds, or with
  ACL enabled an alarm ACE whose accesses and SUCCESS or FAILURE match.
  The alarm is "Object access" in VMS 7.1's form (H02 to H04): the
  event information for `$ASSIGN`, `$ALLOC`, and `$GET_SECURITY` (and
  `$SET_SECURITY`, govax's guess), PID, process name, and username in
  15 columns, the process's owner, the terminal for an interactive
  process, the image (govax's utilities name theirs: SETSHOSECUR.EXE,
  VMOUNT.EXE), the device's full name, its owner and protection for a
  failure, the access, and the status. Every caller of a device's
  profile goes through it: `$ASSIGN`, `$ALLOC` and ALLOCATE, `$QIO`,
  RMS's open of a terminal, printer, or mailbox (a mailbox's as a
  `$QIO`'s, without event information), `$GET_SECURITY` and SHOW
  SECURITY, `$SET_SECURITY` and SET SECURITY (deviceObject's MayRead
  and MayChange, which had asked mayAny), MOUNT's and INITIALIZE's
  check (`MayUseDevice`, no event information). corevms's
  `TestNoUncheckedDeviceAccess` fails any function that reaches a
  device's profile and checks a profile itself, and any caller of
  `checkDevice` but deviceAccess and `observeDevice`.
- `observeDevice` reports an access a privilege decides, as the
  profile would have: a mailbox's read or write asks LOGICAL after its
  READ or WRITE, two alarms as VMS 7.1 gave (H03; an ACE for READ and
  WRITE raises only the first, H04), and a disk's block read or write,
  after the driver's privilege check passes, READ or WRITE (H03's
  logical read). Only a granted access is reported; one the profile
  refuses is neither refused nor reported (unconfirmed).
- Mailboxes: "Object creation" at `$CREMBX`, "Object deletion" (Access
  requested: LOGICAL) when the mailbox goes, temporary or permanent
  (H05; whether VMS raises a permanent one's at `$DELMBX` is
  unconfirmed). DEACCESS is kept and raises nothing.
- Volumes (`dclcmd/volumealarm.go`, corevms's `RaiseVolumeAlarm`):
  "Volume mount" after a MOUNT (from a drive, a container, or a RAM
  disk; a /SHARE that joins a mount raises none, unconfirmed), with the
  volume's owner and protection (RWCD), the label in 15 columns, the
  device without its underscore in 64, and the flags; "Volume dismount"
  after a DISMOUNT that succeeds, the device with its underscore, the
  DISK$ logical name, and the flags. VMS 7.1 gave
  "/NOASSIST/MESSAGE/SYSTEM" and "/NOUNLOAD"; the other flags' names and
  places (by name, NO aside), plain DISMOUNT's "/UNLOAD", and /ABORT's
  are unconfirmed. DismountCommand takes /NOUNLOAD for it.
- The listeners' break-in alarms (`alarm.go`) are sent only while
  BREAKIN is enabled for their class: NETWORK, or LOCAL for a try at
  the console.
- An alarm raised while one is sent is dropped (`System.alarming`), so
  that writing an alarm can't raise another.
- Tests: corevms's `TestAccessFailureAlarm`, `TestAccessSuccessAlarm`,
  `TestACLAlarm`, `TestMailboxEventAlarms`, `TestBreakinAlarmGated`,
  `TestProtectionText`, `TestNoUncheckedDeviceAccess`; multitest's
  `TestDeviceAlarms` (CAROL, with OPER and SECURITY, the security
  operator: ALICE's SHOW SECURITY of OPA0: and ALLOCATE of an idle
  terminal, the operator's MOUNT and DISMOUNT of a RAM disk, each its
  alarm at CAROL's terminal and none at ALICE's).

- **Subtask 11 done: the tree.** What relied on the old openness was
  fixed as subtask 5 found it (multitest's RAM disks opened to the
  world by the operator, `openRAMDisks`; TestTerminalFiles's terminal
  write refused with RMS$_PRV; mbxprot's and devices' mailbox cases).
  `go vet ./...` is clean, and `go test ./...` passes but for two of
  webline's timing tests under the whole suite's load (TestKeepAlive's
  answering browser taken to be lost, TestConn177Oracle's login echo
  not yet written), which pass alone and three times over: the known
  keep-alive flakes. Every oracle, the probes' govax sides among them
  (RUN/DETACH's run174, WHAT's, the batch jobs' NLA0:, Phase 161's
  printing, which prints as SYSTEM or through its queue), passes
  unchanged.

- **Subtask 12 done: the oracle.** multitest's `TestDEV192Oracle` runs
  the probe at govax, at a multiuser console set up as the VAX was
  (`dev192System`: node SIMVAX, SCR191 attached to DUA2, the idle
  units TTA1 and TTA2, the tapes defined, LPA0: upper case as VMS's
  LP11 was, TESTER [200,201] and the identifier PROT93 for group 200),
  and holds every case but S00 and G01 to VMS's capture. The masks even
  out PIDs, times, the alarms' system id and image, mailbox units, the
  system volume's label and owner, I/O counts and accounting, the VAX's
  DECnet rights (NET$MANAGE, SYS$NODE_SIMVAX), a SYNCHRONIZE of a job
  gone, a command's first letter echoed before an alarm broke into the
  read, and the alarms of VMS's SETAUDIT.EXE's own mailboxes. H03's
  program line after a mailbox write is evened out alone (VMS's
  AUDIT$SERVER sent the write's second alarm after it). A02 is compared
  on its profiles and security items only (`dev192Focus`); the rest is
  the simh VAX's hardware (RD54, TU81, TE16, MSCP's DEVCHAR2 bits).
  B02 is listed as differing: VMS's print symbiont is a process owning
  LPA0:. `TestDEV192Diff` compares a saved capture case by case.
- What the oracle found, fixed:
  - An alarm's PID, process name, username, and volume name are padded
    to 16 columns, not 15 (H02–H06).
  - SET AUDIT's `$STATUS` is SS$_NORMAL; SET AUDIT and SHOW AUDIT
    without SECURITY show %SYSTEM-F-NOSECURITY with `$STATUS`
    %X10002934, as SHOW INTRUSION does (H07); SHOW AUDIT has `/OUTPUT`.
  - A device deallocated with no channel to it has no owner left
    (`iodev.Device.Deallocate`): the PID a deleted process left on TTA1:
    had refused every later `$ASSIGN` with SS$_DEVALLOC (B04, C01).
  - `$ALLOC` and ALLOCATE give the device's full name,
    `_SIMVAX$TTA1:`, in the message and the logical name's value, as
    VMS 7.1 did here and in vol148's A03.
  - SHOW SECURITY/CLASS=DEVICE of a disk with a volume mounted shows
    the volume's profile after the device's (A02, D01, D02).
  - F$GETDVI finds the drives the system has from the start (DUA3:,
    empty, existed to `$GETDVI` but not to DCL).
  - DVI$_DEVCHAR2 has DEV$M_NNM for every device but NLA0:; DVI$_OWNUIC
    is the profile's owner when the record has none (the tapes); a
    mailbox no channel holds reports no owner PID (E01); DVI$_REFCNT and
    SHOW DEVICE/FULL count an allocation for every class (the Internals
    book, 18.2.1, step 4; B05: 1 for a terminal SYSTEM allocated).
  - F$GETJPI's UIC, and DVI$_OWNUIC's text, name the group's
    identifier when the group has one, `[PROT93,TESTER]`.
- Unconfirmed: a volume the process can't see shows nothing after its
  device under SHOW SECURITY/CLASS=DEVICE; govax's record still counts
  channels only (the allocation is added where the count is reported).

- **Subtask 13 done: the security review.** multitest's
  `TestDeviceSecurityReview` walks the survey's experiment again at a
  remote terminal: ALICE, an ordinary user, is refused OPA0: (NOPRIV
  with no one logged in at the console; DEVALLOC with SYSTEM there, the
  oracle's B01), LPA0: (NOPRIV), an idle unit's OPEN/WRITE (RMS$_PRV),
  BOB's terminal (DEVALLOC), a change to OPA0:'s profile, SET AUDIT and
  SHOW AUDIT (NOSECURITY), and TYPE and DELETE of VMS$OBJECTS.DAT and
  VMS$AUDIT_SERVER.DAT (RMS$_PRV); her own terminal is hers to show and
  to put an alarm ACE on; SYSTEM's settings stand after her tries.
- **Found and fixed: a flood held in the host's memory.** A broadcast
  (`notice`, `breakThrough`: OPCOM's messages, alarms among them,
  `$BRKTHRU`, REPLY) never waits at the output queue's water marks, so a
  terminal whose line didn't drain (Ctrl/S held, a quiet connection)
  queued every message sent to it in the host's memory, without end.
  Any user can send operators messages (REQUEST), and raise alarms where
  they are enabled. A broadcast now goes to a driven terminal only while
  its queue holds less than `noticeBacklog` (64 KB, 16 times the high-water
  mark); one past it is dropped, the terminal counted as refusing it, as
  VMS's OPCOM gives up on a terminal whose `$BRKTHRU` write times out
  (unconfirmed: VMS's `$BRKTHRU` counts a timeout in the IOSB's third
  word; govax counts it refused). Tests: corevms's
  `TestBroadcast_backlog` (2000 `$BRKTHRU`s at a held terminal) and
  multitest's `TestOperatorFloodBounded` (600 REQUESTs from ALICE at
  CAROL's held terminal). This bounds memory, and thins nothing at a
  terminal that drains (Decision 9 stands).
- **Alarm ACEs.** The *Guide to System Security* (VMS 6.0, 3.10.2) lets
  a user add an alarm or audit ACE to an object they own or control,
  and the ACL class is enabled as shipped, so a user can raise alarms
  of their own in a loop; govax follows VMS. What a flood still costs
  (the operators' screens, OPERATOR.LOG on the system volume, as a
  REQUEST loop already could) and the remedies (disable ACL, REPLY/LOG,
  watch the volume) are SECURITY.md's 2.2, 3.5, and 7.
- **SECURITY.md**: 2.2's devices and floods, 2.3's SECURITY privilege
  and every device's profile (kept across a restart, the kept files'
  protection), a new 3.5 on security alarms, and 7's floods. Survey 1
  and 2 have no device findings to update.

- **Subtask 14 done: the documents.** USERS-GUIDE.md: SET
  SECURITY/CLASS=DEVICE for every device (the access each command and
  service asks, shareable devices, the templates, a terminal owned at
  login, the volume shown after its drive, SET PROTECTION/DEVICE,
  /DEFAULT the class's template, VMS$OBJECTS.DAT) and
  /CLASS=SECURITY_CLASS with /PROFILE=TEMPLATE; SHOW SECURITY's classes;
  ALLOCATE's profile and full name; SHOW DEVICE/FULL's reference count;
  the multiuser chapter's devices and alarms; new sections SET AUDIT and
  SHOW AUDIT. Its examples were run at govax (a scratch multitest
  session). HELP: SET SECURITY's and SHOW SECURITY's device class for
  every device, and SECURITY_CLASS. VAX-VMS-INTERNALS.md's 8.1: `$ALLOC`'s
  order and the reference count, and new paragraphs on protection (the
  profile, the templates, `deviceAccess`, `qioaccess.go`, the kept
  files) and alarms (the settings, `wantsAlarm`, the form, the broadcast
  backlog); 8.2's `$ASSIGN`. DEVIATIONS.md: Phase 26's `$ALLOC`
  NOPRIV and DEVALLOC and the SHARE bullet, Phase 93's profile and
  auditing bullets, and Phase 191's device protection marked resolved
  (in part where the rest stays: volumes, file alarms, audits), Phase
  153's login-failure alarms noted (SET AUDIT keeps them, nothing
  raised); a new Phase 192 entry gathers the phase's unconfirmed rules
  and its own choices. PLAN.md: the candidate "Security auditing" (the
  journal, ANALYZE/AUDIT, other classes' alarms and audits), Device
  security marked taken up. CLAUDE.md: the phase's line and corevms's
  map.

- **Subtask 15 done: the author's hands-on check** passed, every item
  of the checklist: an unprivileged user refused a printer and OPA0:
  (and an idle unit, her own terminal hers); the operator opening a
  device to her with SET SECURITY and closing it with SET
  PROTECTION/DEVICE; the MAILBOX template changed and a new mailbox
  taking it; an "Object access" alarm from her refused ALLOCATE seen at
  the console enabled for SECURITY; a drive's profile and the SET AUDIT
  setting kept across a restart, and the two kept files refused her.
- **Subtask 16 done: the close-out.** PLAN.md's summary and row,
  CLAUDE.md, this section; `build -i`.

## Where things stand

Phase 192 done 2026-12-18: every subtask, with the author's hands-on
check. The follow-ups:

- **Security auditing** (PLAN.md's candidate phase): the audit journal
  that `/AUDIT`'s settings would fill, ANALYZE/AUDIT, and the other
  classes' events as alarms and audits (files' access and their alarm
  and audit ACEs, logins, logouts and login failures, privileges,
  AUTHORIZE, processes). SET AUDIT keeps their settings today and raises
  nothing for them.
- **The unconfirmed rules** in DEVIATIONS.md's Phase 192 entry, for a
  probe round when one is worth it: an ordinary user's terminal
  protection at login, where a channel-held `$ALLOC` falls against
  NOPRIV, a mailbox's write and L access, SET AUDIT's options VMS 7.1
  didn't show, the dismount and mount flags' names.
- **The broadcast backlog** (`noticeBacklog`, 64 KB): govax's own; a
  `$BRKTHRU` timeout counted as VMS counts it (the IOSB's third word)
  would need its `timout` honored (Phase 150's bullet).
- **The print symbiont as a process** (B02, the oracle's one listed
  difference): VMS's symbiont is a process with channels to LPA0:, its
  owner (SHOW DEVICE/FULL's owner process and reference count 2);
  govax's symbiont is no process, and LPA0: shows no owner.
- **Volumes' and logical name tables' profiles** can still be read and
  not changed (Phase 93's bullet).
- **RELEASE.md**: the next release's notes say that every device has a
  profile, that ALLOCATE and opens of terminals and printers ask it,
  and that SET AUDIT raises security alarms.
