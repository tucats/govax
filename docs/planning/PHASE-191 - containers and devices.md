# Phase 191: Containers and devices

## Goal

A container file is to a govax disk drive what a disk pack is to a
VAX's drive: the operator puts it in, and MOUNT then mounts the volume
on it, by its label, as VMS's MOUNT does. Today govax's MOUNT takes the
container's host path where VMS's takes the volume label (`MOUNT DUA1
"mydata.dsk"`), so a command procedure written on VMS (`MOUNT DUA1:
MYDATA WORK`) doesn't run on govax unchanged. The author asked
(2026-12-17) for:

1. MOUNT with VMS's parameters, the container named by a qualifier of
   govax's own: `MOUNT/CONTAINER="mydata.dsk" DUA1 MYDATA` mounts the
   volume labeled MYDATA from that container on DUA1.
   `/OVERRIDE=IDENTIFICATION` skips the label check, for a volume
   mounted privately, as on VMS.
2. Commands in SYSMAN that attach a container to a disk device without
   mounting it, detach it, and list what is attached (all, one device,
   or the devices whose names begin with a prefix such as `DUA`). With
   a container attached, MOUNT needs no `/CONTAINER` and takes none.
3. A MOUNT of a device with nothing attached works as a MOUNT of an
   empty drive on VMS. With `/ASSIST`, VMS's default, the operator is
   asked to mount the volume, which in govax means attaching its
   container. With `/NOASSIST` it fails.
4. `containers.json` in the profile's root: when present, only the
   containers it names may be attached, each by its name, which maps
   to the host path. When absent, the path given is used as it is.
5. `/CONTAINER` and attaching need OPER, as an operator's hands put a
   pack in a drive.
6. The containers the command line and the configuration name (the
   system volume, the default volume, `--mount`) are always allowed,
   and are host paths, whether or not `containers.json` exists.

The author also asked for three checks: that the design still lets an
administrator lock the host down, against SECURITY.md and its surveys;
that the assumptions about MOUNT/ASSIST hold, so that a VMS procedure can
mount a volume with the operator's help when nothing is attached yet or
the label doesn't match; and that MOUNT's privileges match VMS's for the
operations that compare. The three checks are below, before the
decisions. A probe of VMS 7.1 on the author's simh VAX (`testdata/mnt191`)
settles what the manuals leave open.

## Survey

### What govax does today

- **MOUNT's parameters** are `device` and `file`
  (`internal/bootdata/files/console.dcl`, `verb mount`). The file is the
  container's host path; for an MD device, a RAM disk, it is the volume
  label. A missing file is asked for at the terminal ("_Container
  file: "), or is `%DCL-W-INSFPRM` without one
  (`dclcmd/mount.go`, `askContainerFile`). There is no logical-name
  parameter, and the volume's label is never checked against anything:
  `DISK$label` is defined from whatever label the volume has.
  DEVIATIONS.md's msg157 entry keeps this ("its second parameter is a
  container file, not a volume label (K08#3, #4). Kept.").
- **`/ASSIST` and `/NOASSIST`** are accepted and change nothing (Phase
  148): a failed mount returns its error at once. Phase 148's probe met
  VMS's `/ASSIST` by accident (its M04 waited on the operator, the
  console running the probe, with `%MOUNT-I-OPRQST, device
  _SIMVAX$DUA2: is not available for mounting`) and moved every probe
  MOUNT to `/NOASSIST`.
- **The kinds of volume** (Phase 148): `/SYSTEM` needs SYSNAM, `/GROUP`
  GRPNAM, `/SHARE` and a private volume nothing; with none, a multiuser
  system's MOUNT is private and a single-user session's is system-wide.
  `/QUOTA` and `/NOQUOTA` are unchecked ("VOLPRO or the volume's owner,
  on VMS: unchecked here", `mountQuotas`).
- **The host's gate.** A container is a host file, so MOUNT of one asks
  `HostCommandAllowed`: SYSPRV when `vax.sysprv.host` is on (always, in
  a multiuser system), and before that Phase 186's lock, which refuses a
  remote job's process whatever its privileges while
  `vax.multiuser.host` is false. A RAM disk isn't a host file and isn't
  gated.
- **The devices.** A disk device exists once DEFINE/DEVICE defines it or
  a MOUNT makes it (`mountedDiskOptions`, sized from the container). A
  name `deviceNameValid` rejects is `%MOUNT-F-NOSUCHDEV`.
- **Containers from outside DCL.** The system volume
  (`MountSystemVolume`), `--mount` and `--mount-write DEVICE=PATH`
  (`cmd/govax/grammar.go`, mounted after the system volume, read-only
  unless `-write`), and `vax.default.volume.*` (`MountDefaultVolume`).
  None goes through the grammar or the gate.
- **The probes' exchange** (Phase 178): `library/probe.inc`'s
  EXCHANGE_MOUNT already has two forms. At VMS the connection attached
  the container (simh's `attach rq1 %1`) and the probe mounts it by
  label; at govax it types `MOUNT/SYSTEM device "path"`.
- **One container on two devices.** `rms.MountTable.Mount` doesn't
  refuse a container already mounted on another device: `MOUNT DUA1
  "x.dsk"` and `MOUNT/WRITE DUA2 "x.dsk"` give two writers to one file,
  each with its own copy of the volume's bitmaps, and the volume is
  corrupted. `SameContainer` compares paths only for MOUNT/SHARE's
  check. The system container is open to the same mistake. This phase
  fixes it (Decision 1).
- **SYSMAN** (`internal/sysman`, `sysman.dcl`) has SHUTDOWN NODE,
  DISKQUOTA, SET and SHOW ENVIRONMENT and PROFILE, DO, SPAWN, and
  **ATTACH**, VMS's: `ATTACH process-name` moves the terminal to another
  process. A container ATTACH would share the verb (Question 3).
- **OPCOM** (Phase 150, `corevms/opcom.go`, `opcomreply.go`) has numbered
  requests, `REPLY/TO`, `/ABORT`, `/PENDING`, `/STATUS`, operator classes
  (DISKS and DEVICES among them), the operator log, and REQUEST/REPLY's
  wait (`dclshell/dclrequest.go`): the other processes run while it
  waits, and Ctrl/Y ends it. The console starts enabled for every class
  but REPLY and SOFTWARE (`defaultOperatorClasses`).
- **How much uses the old form.** About 337 files hold `MOUNT device
  "container"`: 228 `.cmd` files in `testdata` (most are the govax side
  of a probe's file exchange), about 100 Go files (tests and
  generators), USERS-GUIDE.md, three old phase docs, a help file, and a
  few scripts.

### What VMS's MOUNT does (the DCL Dictionary, OpenVMS 7.3-1)

- **Format:** `MOUNT device-name[:][,...] [volume-label[,...]]
  [logical-name[:]]`. A Files-11 label is 1 to 12 characters. "You must
  include a device name and a volume label (unless you specify
  /OVERRIDE=IDENTIFICATION or use the /FOREIGN or /NOLABEL qualifier)."
  With those qualifiers, "to specify a logical name ... type any
  alphanumeric characters in the volume-label parameter position."
- **What MOUNT checks:** "that the device has not been allocated to
  another user, that a volume is physically loaded on the device
  specified, and that the label on the volume matches the label
  specified." The default logical name is `DISK$volume-label`; a logical
  name given is defined as well, "in the process logical name table,
  unless you specify /GROUP or /SYSTEM".
- **Privileges** (the Dictionary's table): `/GROUP` GRPNAM, `/SYSTEM`
  SYSNAM, `/QUOTA` VOLPRO or the volume's owner, `/OVERRIDE=ACCESSIBILITY,
  EXPIRATION, LOCK, SHADOW` and `/OWNER_UIC`, `/PROTECTION`, `/FOREIGN`
  VOLPRO or the owner, `/ACCESSED`, `/CACHE`, `/WINDOWS`, `/PROCESSOR`
  OPER. Every mount needs "read (R) or control (C) access to that
  device". `/OVERRIDE=IDENTIFICATION` needs no privilege, but "the volume
  must be mounted /NOSHARE (either explicitly or by default)", and it is
  "incompatible with the /GROUP and /SYSTEM qualifiers". "Only the volume
  identifier field is overridden. Volume protection, if any, is
  preserved."
- **`/ASSIST` (the default):** "If a failure occurs, the operator or user
  can either abort the operation or correct the error condition to allow
  the operation to continue." Disk requests go to DISK and DEVICE
  operators. "If no operator terminal is enabled to receive and respond
  to a mount assist request, a message is displayed informing the user
  of the situation. If a volume is placed in the requested drive, no
  additional operator response is necessary. If the mount request
  originates from a batch job and no operator terminal is enabled to
  receive messages, the mount is aborted."
- **The examples** show the dialog:

  ```
  $ MOUNT DYA1: TESTSYS/COMMENT="Volume in cabinet 6."
  %MOUNT-I-OPRQST, Please mount volume TESTSYS in device _DYA1:
  Volume in cabinet 6.
  %MOUNT-I-MOUNTED TESTSYS mounted on _DYA1:
  %MOUNT-I-OPRQSTDON, operator request canceled - mount
  ```

  Ctrl/Y and EXIT give `%MOUNT-I-OPRQSTCAN, operator request canceled`.
  A device allocated to another user gives `%MOUNT-I-OPRQST, Device
  _DYA1: is not available for mounting.`, and MOUNT waits for it, then
  asks for the volume. With no operator: `%MOUNT-I-NOOPR, no operator
  available to service request`, and the user waits or presses Ctrl/Y.
- **`/COMMENT=string`** (at most 78 characters) goes with the request to
  the operator and to SYS$OUTPUT; **`/NOMESSAGE`** keeps the request
  from SYS$OUTPUT.
- **The operator's side** (REPLY): `REPLY/TO=n` completes the request,
  `REPLY/ABORT=n` refuses it (`%MOUNT-F-OPRABORT, mount aborted by
  operator`), and `REPLY/TO=n "SUBSTITUTE device-name"` (or `"S
  device"`) redirects the mount to another drive, the user's logical
  name then naming that one. REPLY's Example 4 shows a request as an
  operator sees it:

  ```
  %%%%%%%%%% OPCOM, 24-DEC-2001 10:20:50.39 %%%%%%%%%%%
  request 5 from user ROBINSON
  Please mount volume GRAPHIC_FILES in device _DUA11:
  Shelf 4 - slot B
  ```

- **The System Messages manual** adds `BATCHNOOPR, no operator available
  to service batch request`, `WRONGVOL, device 'device-name' contains the
  wrong volume` (with the SUBSTITUTE reply), `NODEVAVL, device
  'device-name' is not available for mounting`, and `VOLIDENT, label =
  'volume-label', owner = 'user-name', format = 'volume-format'`, shown
  "after INCVOLLABEL or NOHOMEBLK errors occur on a MOUNT request".
- **`/UNLOAD` (the default) and `/NOUNLOAD`** say whether the volume is
  unloaded at its dismount. On a disk drive, unloading spins it down.

### What VMS 7.1 did (the probe, `testdata/mnt191`, first run)

The first run (2026-12-17, `vax/mnt191-run1.capture`) answered most of
what the manuals left open. Its job logs' statuses are lost (the job
file gave F$FAO a string), and B08 stopped at a second prompt; the
second run repeats those, with three cases added (below).

- **The drives.** A loaded drive never mounted and an empty one look
  the same: SHOW DEVICE says `Online`; `F$GETDVI` says EXISTS, AVL, not
  MNT, DEVSTS %X4, STS %X10, DEVCHAR %X1C454008, MAXBLOCK 0, VOLNAM
  blank. Once a mount has brought a drive online, DEVCHAR has DEV$M_RCT
  too (%X1C454108, govax's `diskDevChar`) and MAXBLOCK is the volume's
  size, also after DISMOUNT. simh shows an empty RQ unit as an RX50
  (its MEDIA_NAME and DEVTYPE), simh's own choice. A unit the system
  hasn't is `%SYSTEM-W-NOSUCHDEV` to F$GETDVI and SHOW DEVICE.
- **Device protection.** Every drive shows `Owner UIC [SYSTEM]` and
  `Dev Prot S:RWPL,O:RWPL,G:R,W`: world has no access.
- **Labels.** The label is compared exactly, as typed: an unquoted
  label is upper case already, a quoted `"scr191"` is
  `%MOUNT-F-INCVOLLABEL, incorrect volume label` (%X1072010C), and so
  are `WRONG`, `"scr191.dsk"`, and 15 characters. A trailing blank
  matches (labels are blank-padded to 12). INCVOLLABEL is followed by
  `-MOUNT-I-VOLIDENT, label = 'SCR191      ', owner = '            ',
  format = 'DECFILE11B  '`.
- **The prompts.** With no label, MOUNT asks `_Label: ` and then
  `_Log name: ` (the logical-name parameter prompts too). In a batch job
  it is `%DCL-W-INSFPRM`.
- **Logical names.** The logical-name parameter is defined beside
  `DISK$label`, in the same table and mode: the job table [super] for a
  private or shared volume, `LNM$GROUP_gggggg` [super] for /GROUP, the
  system table [exec] for /SYSTEM. Both go at DISMOUNT.
- **`/OVERRIDE=IDENTIFICATION`** mounts whatever the label, given or
  not, and defines `DISK$` with the volume's real label; a label
  position holds the place of a logical name (`... DUA2: X WORK191`).
  With /SYSTEM, /GROUP, or /SHARE it is `%MOUNT-F-CONFQUAL, conflicting
  qualifiers` (%X1072802C); /NOSHARE is accepted.
- **The empty drive, `/NOASSIST`:** `%MOUNT-F-MEDOFL, medium is offline`
  (%X107201A4). A drive the system hasn't: `%MOUNT-F-NOSUCHDEV`
  (%X1072090C).
- **The request** (operator classes DISKS and DEVICES). The operator
  sees OPCOM's banner, `Request n, from user SYSTEM on SIMVAX`, `Please
  mount volume SCR191 in device _SIMVAX$DUA3:`, and the comment. The
  requester sees `%MOUNT-I-OPRQST, Please mount volume SCR191 in device
  _SIMVAX$DUA3:` and the comment on the next line; with `/NOMESSAGE`,
  nothing until the final message.
- **Ctrl/Y and EXIT** at the waiting MOUNT: `%MOUNT-I-OPRQSTCAN,
  operator request canceled`; the operator sees `Request n was
  canceled`. `$STATUS` is left as it was before the MOUNT.
- **No operator, interactive:** `%MOUNT-I-OPRQST, ...` then
  `%MOUNT-I-NOOPR, no operator available to service request`, and a
  wait; after Ctrl/Y and EXIT nothing more is shown (no request was
  made). **No operator, batch:** `%MOUNT-I-OPRQST, ...` then
  `%MOUNT-F-BATCHNOOPR, no operator available to service batch
  request`. Request numbers are used by the attempt all the same (G01
  used two).
- **REPLY's answers**, as the job's log shows them:
  - `/ABORT=n "text"`: `%MOUNT-I-OPREPLY, text`, the line `hh:mm:ss.cc,
    request n was aborted by operator _SIMVAX$OPA0:`, a blank line,
    `%MOUNT-F-OPRABORT, mount aborted by operator`. With no text,
    `%MOUNT-I-OPREPLY, ` is followed by the same line.
  - `/TO=n "SUBSTITUTE DUA2"` (and `"s dua2"`): `%MOUNT-I-OPREPLY,
    SUBSTITUTE DUA2`, the completed line, then `%MOUNT-I-MOUNTED, SCR191
    mounted on _SIMVAX$DUA2:`; the logical names point to DUA2.
  - `/TO=n "h02 done"`, text that isn't SUBSTITUTE, with no volume put
    in: `%MOUNT-I-OPREPLY`, then `%MOUNT-I-OPRQST, error in operator
    reply, type = 9, status = 8029, ID = 1,  reply = /H02 DONE` and
    `%MOUNT-F-BADREPLY, invalid operator reply message`, and a new
    request is made (the operator sees the error as a message from the
    user, then the new request). Plain `/TO=n` is the second run's H07.
  - `/PENDING=n "text"`: `%MOUNT-I-OPREPLY, text` and `..., request n is
    pending by operator _SIMVAX$OPA0:`; the wait goes on.
  - A job stopped while it waits: `%JBC-F-JOBABORT`, then OPRQSTCAN; the
    operator sees the request canceled.
- **The wrong volume, assisted:** the operator gets a message (not a
  request), `device _SIMVAX$DUA2: contains the wrong volume`, then the
  request `Please mount volume WRONG in device _SIMVAX$DUA2:`; the
  requester sees both as OPRQST lines. **A device another job has
  mounted:** the request is `device _SIMVAX$DUA2: is not available for
  mounting.`
- **The volume put in the drive** (P01, simh's attach by hand): the
  waiting MOUNT completes by itself, `%MOUNT-I-MOUNTED, SCR191B mounted
  on _SIMVAX$DUA3:` and `%MOUNT-I-RQSTDON, operator request canceled;
  mount completed successfully` (the Dictionary's OPRQSTDON wording is
  VMS 7.3's); the operator sees `Request n was satisfied.`
- **A DISMOUNT's default `/UNLOAD`** changes nothing on simh's drive:
  MOUNT works again with no operator (Decision 10 holds without a
  deviation).
- **TESTER** (no privileges): every new mount is `%MOUNT-F-NOPRIV,
  insufficient privilege or object protection violation`, private,
  `/SHARE`, `/OVERRIDE=IDENTIFICATION`, `/QUOTA`, and `/NOQUOTA` alike
  (the device protection above); `/SYSTEM` is `%MOUNT-F-NOSYSNAM,
  operation requires SYSNAM privilege` and `/GROUP` `%MOUNT-F-NOGRPNAM,
  operation requires GRPNAM privilege`, checked first. Joining a
  volume SYSTEM mounted /SHARE was allowed (Phase 148's vol148).
  `INITIALIZE DUA2: SCR191` is `%INIT-F-NOVOLPRO, operation requires
  VOLPRO privilege`.
- **INITIALIZE of a drive:** with a volume mounted, `%SYSTEM-F-DEVMOUNT,
  device is already mounted` (%X6C); of the empty drive,
  `%INIT-F-MEDOFL, medium is offline` (%X107501A4); SYSTEM's of the
  scratch volume succeeds silently, leaving VMS's ten reserved files.

### What VMS 7.1 did (the second run)

The second run (2026-12-17, `vax/mnt191.capture`, the oracle's): 44
cases, every one passed.

- **`_Log name:` answered with Return** (B08): no logical name, and the
  mount goes on, `%MOUNT-I-MOUNTED`. Both prompts answered (B10): the
  name is defined, `"WORK191" [super] = "SIMVAX$DUA2:"
  [concealed,terminal]` in the job table.
- **Plain `REPLY/TO=n`** with the drive still empty (H07): the
  operator's terminal shows `hh:mm:ss.cc, request n was completed by
  operator _SIMVAX$OPA0:`; the requester sees `%MOUNT-I-OPREPLY, ` and
  that line, then MOUNT looks at the drive again, finds it empty, and
  makes a new request (`%MOUNT-I-OPRQST, Please mount ...` again; the
  operator sees `Request n+1`). No error message: an empty reply isn't
  BADREPLY.
- **The statuses**: OPRABORT %X107281F4 (with `/NOMESSAGE`, %X007281F4,
  the inhibit bit clear), BATCHNOOPR %X107281FC, NOPRIV %X10720024,
  NOSYSNAM %X10722814, NOGRPNAM %X1072281C, INIT's NOVOLPRO %X107528AC,
  INSFPRM %X00038048. A MOUNT ended by STOP/QUEUE/ENTRY leaves
  `$STATUS` %X00048084 in the log, the job's own.
- **SHOW SECURITY/CLASS=DEVICE DUA2:** a blank line, then
  `_SIMVAX$DUA2: object of class DEVICE`, `     Owner: [SYSTEM]`,
  `     Protection: (System: RWPL, Owner: RWPL, Group: R, World)`,
  `     Access Control List: <empty>`. `SET SECURITY/CLASS=DEVICE
  /PROTECTION=(W:RWPL) DUA2:` says nothing, and changes only world's
  field.
- **TESTER with world RWPL on the drive** (O02): private, `/SHARE`,
  `/OVERRIDE=IDENTIFICATION`, `/QUOTA`, and `/NOQUOTA` mounts all
  succeed. `/QUOTA` and `/NOQUOTA` need no VOLPRO for a private mount
  (TESTER doesn't own SCR191): the manual's rule is not checked there.
  `/QUOTA` on a volume without QUOTA.SYS is `%MOUNT-W-QUOTAFNF, quota
  file not found on volume` and `-SYSTEM-W-NOSUCHFILE, no such file`,
  then MOUNTED. `/SYSTEM` and `/GROUP` are still NOSYSNAM and NOGRPNAM.
  `INITIALIZE DUA2: SCR191` is still `%INIT-F-NOVOLPRO`: INITIALIZE asks
  VOLPRO (or the volume's ownership) whatever the drive's protection,
  so with world access nothing changes for it.

### simh's model

simh's `attach rq2 file.dsk` puts a container in a drive; `detach rq2`
takes it out; VMS sees an RQ unit with nothing attached as a drive with
no pack in it. The attachment outlives a DISMOUNT: the pack stays in the
drive. The author's design follows it.

## The three checks

### MOUNT/ASSIST: the assumptions hold

The author's assumption is that a VMS procedure's MOUNT, with nothing
attached or the wrong volume attached, asks the operator, and that the
operator's attach lets it go on. The Dictionary supports every part:

- **Nothing attached** is VMS's "no volume physically loaded": with
  `/ASSIST`, MOUNT sends "Please mount volume LABEL in device _DUA1:" to
  the DISKS and DEVICES operators and waits.
- **The attach is the answer.** "If a volume is placed in the requested
  drive, no additional operator response is necessary": MOUNT notices
  the volume, mounts it, and cancels its own request (OPRQSTDON). In
  govax, SYSMAN's attach wakes the waiting MOUNT, so the operator needs
  no REPLY. `REPLY/ABORT` ends the mount; `REPLY/TO=n "SUBSTITUTE DUA2"`
  sends it to a drive that has the container already.
- **The wrong label** is WRONGVOL: the operator is asked, and can detach
  the wrong container and attach the right one, or substitute another
  drive. A procedure with the wrong label in it is the user's to fix
  (Ctrl/Y).
- **A batch job** waits if an operator is enabled for DISKS or DEVICES
  and fails with BATCHNOOPR if none is. **An interactive MOUNT** with no
  operator shows NOOPR and waits.

Four points need care in govax:

1. **A single-user govax** has one terminal, the console, which is both
   the requester and the only operator. Nothing can attach while its
   MOUNT waits, so VMS's rule (wait until Ctrl/Y) only hangs a procedure
   (Question 4).
2. **`/ASSIST` covers more than an empty drive.** A device allocated to
   another process or already mounted (NODEVAVL) is a request too (Phase
   148's M04, the Dictionary's Example 5). govax's MOUNT refuses those at
   once today (`mountRefusal`), and its tests rely on it under the
   default `/ASSIST`. They move to `/NOASSIST`, as Phase 148's probe did.
3. **The exact texts** (the operator's banner, the WRONGVOL and NODEVAVL
   requests, what `REPLY/TO=n` with no attachment does, the `/NOASSIST`
   failure for an empty drive, OPRQSTDON's second line, BATCHNOOPR's
   status) are for the probe.
4. **MOUNT is a Go command** (`dclcmd`, which knows nothing of DCL), but
   the wait needs DCL's: the other processes must run, and Ctrl/Y must
   end it. REQUEST/REPLY's wait in `dclshell` is the model; MOUNT gets a
   hook from the shell for it.

### MOUNT's privileges against VMS's

| Operation | VMS | govax after this phase |
| --- | --- | --- |
| MOUNT, private or `/SHARE` | No privilege; R or C access to the device | The same: the device's protection checked (Decision 17) |
| `/GROUP` | GRPNAM | GRPNAM (unchanged) |
| `/SYSTEM` | SYSNAM | SYSNAM (unchanged) |
| `/OVERRIDE=IDENTIFICATION` | No privilege; private only; not with `/GROUP`, `/SYSTEM`, or `/SHARE` | The same |
| `/QUOTA`, `/NOQUOTA` | VOLPRO, or the user's UIC the volume's owner; not checked for a private mount (the probe's O02) | The same: checked for `/SYSTEM`, `/GROUP`, and `/SHARE`, not for a private mount (the gap Phase 164 left) |
| `/OVERRIDE=LOCK`, `SECURITY` | VOLPRO, or the owner | The same check; no other effect (Decision 4) |
| Answering a mount request (`REPLY/TO`, `/ABORT`) | OPER, at an operator terminal | OPER (unchanged, Phase 150) |
| Putting a pack in a drive | No command: an operator's hands | `CONTAINER ATTACH` and `/CONTAINER`: OPER, as the person who answers mount requests holds OPER |
| Taking a pack out | The same | `CONTAINER DETACH`: OPER |
| MOUNT of a container today | (none) | The host gate. Now only `/CONTAINER` and ATTACH ask it, and with `containers.json` not at all (Decision 7) |

What the table changes for users: a MOUNT of an attached volume asks no
host gate, so a user, remote or not, with R or C access to the drive may
mount the volume the operator attached, as a VMS user mounts a pack the
operator loaded. A drive's default protection gives that access to the
system group only (Decision 17), so the operator opens a drive to other
users with SET SECURITY. Attaching becomes the only crossing to the
host.

### The security audit: the lockdown holds

Taking SECURITY.md in order:

- **The line between the VAX and the host (sections 1.1 and 1.3).**
  Today the lock keeps a remote process away from container files
  entirely. After the phase there are two ways to cross:
  - *With no `containers.json`*, `/CONTAINER` and ATTACH take a host path
    and need OPER **and** the host gate: SYSPRV in a multiuser system,
    and with `vax.multiuser.host` false, nothing at all for a remote
    process. That is narrower than today, which asks only the gate.
  - *With `containers.json`*, a name chooses one of the files the
    administrator listed, and no other host file can be named. The lock
    doesn't apply to a listed name (Question 2): the list is the
    administrator's explicit grant, and its purpose is to let an operator who has no
    host access attach media. SECURITY.md's section 1.3 then says that
    the lock covers host paths, and that `containers.json` is the one
    way through it, file by file.
- **Privileged users (section 2.3).** OPER's row gains "attach any
  container `containers.json` lists, and with no list and host access,
  any container file". Give OPER to a remote account only if you would
  trust its owner with every listed container.
- **The files in the root (section 4).** `containers.json` decides what
  reaches the host, so it is kept like the authorization file. It lives
  in the root (0700). A multiuser start checks its mode with the others
  (S1-11, `cmd/govax/hostmodes.go`), and govax refuses to use a list
  that another host account can write. The listed containers' modes are
  checked as the mounted containers' are.
- **Failing closed.** A `containers.json` that can't be read, isn't a
  JSON object of paths and path entries (Decision 6), names one
  container twice in different cases, or is writable by others refuses
  every name, says why, and tells the operator (OPCOM). It never falls
  back to host paths.
- **What a name can reach.** Only a regular file, after symbolic links
  are followed: a device node (a raw host disk) or a FIFO (a FIFO's open
  would block govax) is refused, listed or not. A container already
  attached to another device is refused by file identity, not by path
  (Decision 1), which keeps the system container from being attached
  twice.
- **Time of check and time of use.** ATTACH opens the file and keeps it
  open; MOUNT uses that open file. A file swapped on the host after the
  attach isn't the one mounted.
- **What is shown (S1-10).** `CONTAINER SHOW` and the messages name a
  listed container by its name. A host path is shown only to a process
  that the host gate allows: the console, or SYSPRV with the lock off.
  `containers.json` isn't a configuration key, so `F$CONFIG` doesn't show
  it.
- **The ods2 reader (Survey 2).** Every container is read through the
  same hardened code. A listed container is the administrator's; an
  unlisted path needs host access, which already means the host account.
- **The audit trail.** Each attach and detach is an OPCOM message to
  the DISKS and DEVICES operators and a record in the operator log:
  who, which device, which container (its name; its path only in the
  log, which is the host user's).
- **The command line (item 6).** Whoever writes the command line or the
  profile is the host user, so the exemption opens nothing new.
- **Denial of service.** A waiting MOUNT holds only its own process.
  Mount requests can fill the operators' terminals as REQUEST already
  can. An OPER user can attach a container to every free drive, and
  detach only volumes that nobody has mounted.

The conclusion: an administrator can still close the host completely
(no `containers.json`, `vax.multiuser.host` false: no remote process
can attach anything), open exactly a list (`containers.json`), or open
it to SYSPRV (`vax.multiuser.host` true, no list). The phase's security
review (subtask 18) checks this against the code and adds the tests.

## Decisions

Settled 2026-12-17: the author took every recommendation in the
questions below, which are kept with their answers.

1. **The attachment.** A disk device's container is held in RMS's
   mount table (`rms.MountTable`, where the host openers already are):
   the device, the container's name as given, its host path, the open
   file, whether the drive is write-locked, and its kind. A *standing*
   attachment (SYSMAN's attach, `--attach`, `--mount`, the default
   volume, the system volume) lasts until it is detached or the system
   ends. A *mount's* attachment (`/CONTAINER`) ends when the volume's
   last mount does, so that `MOUNT/CONTAINER ... DISMOUNT ...
   MOUNT/CONTAINER` works. Attachments aren't saved across a restart:
   standing ones come from the command line or from SYSTARTUP_VMS.COM's
   SYSMAN lines, the VMS way. One container is attached to one device at
   a time, by file identity (`os.SameFile` on the open file), which
   fixes the two-writers hazard in the survey.
2. **MOUNT's parameters are VMS's:** device, volume label, logical name.
   The label is compared with the volume's exactly as typed (DCL
   upper-cases one not quoted), trailing blanks ignored (the probe's
   B03 and B07). A mismatch is
   `%MOUNT-F-INCVOLLABEL`, with VOLIDENT if the probe shows it. A missing
   label is asked for at the terminal with VMS's prompt (probe), or is
   `%DCL-W-INSFPRM`. A logical name given is defined beside
   `DISK$label`, in the table the probe shows for each kind. An MD
   device's label works as today.
3. **`/CONTAINER="name"`** attaches the container for this mount, then
   mounts it. It is refused on a device that has an attachment
   (`%MOUNT-F-...`, govax's text, naming `CONTAINER DETACH`). Who may
   use it is Decision 7. With `/CONTAINER` the label may be omitted,
   and the volume is then mounted whatever its label (Question 1); a
   label given is checked.
4. **`/OVERRIDE=IDENTIFICATION`** skips the label check, and the label
   parameter may be omitted (or hold any name, for the logical name
   after it). It makes a private volume, in a single-user session too,
   and is refused with `/SHARE`, `/GROUP`, and `/SYSTEM` (VMS's message,
   from the probe). It needs no privilege. The grammar takes VMS's other
   keywords. LOCK and SECURITY ask for VOLPRO or ownership and otherwise
   change nothing, since govax neither write-locks a volume for errors
   nor has SECURITY.SYS. The tape keywords do what VMS does on a disk
   (probe). Each such choice is logged as unconfirmed.
5. **A drive with nothing attached is empty.** `/NOASSIST` fails with
   VMS's message for an empty drive (the probe; `MEDOFL` is likely).
   `/ASSIST`, the default, is VMS's operator-assisted mount:
   - The request goes through OPCOM to the DISKS and DEVICES operators:
     "Please mount volume LABEL in device _DUA1:", with `/COMMENT`'s
     line. The requester sees `%MOUNT-I-OPRQST` unless `/NOMESSAGE`.
   - The process waits as REQUEST/REPLY waits: the others run, and
     Ctrl/Y cancels it (OPRQSTCAN).
   - An attach to the device wakes MOUNT, which mounts the volume and
     cancels its request (MOUNTED, OPRQSTDON, and the operator told that
     the request was canceled).
   - `REPLY/ABORT=n` gives OPRABORT, `REPLY/TO=n "SUBSTITUTE dev"` (or
     `"S dev"`) retries on that device, `REPLY/PENDING` keeps the
     request waiting, and plain `REPLY/TO=n` does what the probe shows.
   - With no operator, an interactive MOUNT shows NOOPR and waits, and
     a batch job, a detached process, or STARTUP fails with BATCHNOOPR.
     In a single-user system the console's own request can't be
     answered, so MOUNT shows OPRQST and NOOPR, then fails as
     `/NOASSIST` would (Question 4), a deviation logged in
     DEVIATIONS.md.
   - The wrong volume (WRONGVOL) and a device not available (NODEVAVL)
     are requests too.
6. **`containers.json`** is `ROOT/containers.json`, a JSON object from
   names to host paths. A path is taken from the root when relative
   (`hfs.FromRoot`), as configuration keys' paths are. Names are compared
   case-insensitively, since DCL uppercases an unquoted parameter. The
   file is read at each use, so an administrator's change takes effect
   at once, and it fails closed (the security check above). When
   present, it binds everyone, the console included, for `/CONTAINER`
   and `CONTAINER ATTACH`. The command line's and configuration's
   containers aren't looked up in it (item 6). A named file must exist
   and be a regular file; INITIALIZE/CONTAINER doesn't create listed
   names (Question 5). An entry is a path, or an object
   `{"path": "...", "write": false}`, a container that is always
   attached write-locked (Question 2).
7. **Who may attach.** `CONTAINER ATTACH`, `CONTAINER DETACH`, `CONTAINER
   SHOW`, and `/CONTAINER` need OPER. With no `containers.json`, attaching
   also asks the host gate (`HostCommandAllowed`). With one, a listed
   name needs OPER alone, the host gate not asked, so that an operator
   with no host access can attach what the administrator allowed
   (Question 2). MOUNT of an attached volume asks only VMS's privileges
   (the table above) and the device's protection (Decision 17), and no
   longer the host gate. `/QUOTA` and `/NOQUOTA` ask for VOLPRO or
   ownership for a mount others share (`/SYSTEM`, `/GROUP`, `/SHARE`;
   `/SHARE` unconfirmed), and nothing for a private one (the probe's
   O02), and MOUNT/QUOTA of a volume with no QUOTA.SYS warns
   QUOTAFNF and mounts.
8. **SYSMAN's container commands**, a component and its functions, as
   `DISKQUOTA ADD` is, since SYSMAN's ATTACH is VMS's process ATTACH
   (Question 3):
   - `CONTAINER ATTACH device[:] "name" [/NOWRITE]` makes the disk
     device if the system hasn't one, sized from the container, as MOUNT
     does today. `/NOWRITE` write-locks the drive: every mount of it is
     read-only, with VMS's WRITELOCK message.
   - `CONTAINER DETACH device[:]` refuses a device with a volume mounted
     and the system volume's device. It leaves the device, empty.
   - `CONTAINER SHOW [device[:]]` lists the attachments: the device, the
     container's name, whether it is write-locked, the volume's label and
     whether it is mounted, and the kind: static (it outlives its
     volume's mounts) or dynamic (DISMOUNT ends it), the author's words
     (2026-12-17). A device name may be a prefix (`DUA` lists every DUA
     unit). A host file is named by its name and type alone; `/FULL`
     gives its path on a line of its own under the drive's, "Path:",
     however long, with a blank line between drives (the author's
     layout, 2026-12-17). The host path is shown only as the security
     check says.

   Each attach and detach is an OPCOM message and an operator log
   record. Messages use the SYSMAN facility, in the style guide's form.
   The commands run in a procedure (`$ MCR SYSMAN CONTAINER ATTACH ...`)
   as at SYSMAN's prompt.
9. **The command line.** `--mount` and `--mount-write` keep their
   meaning: a standing attachment, then a system mount with no label
   check. A new `--attach DEVICE=PATH` (and `--attach-nowrite`, a
   write-locked drive) attaches without mounting, as simh's `attach`
   does, so that STARTUP or a script mounts by label. The default volume
   and the system volume become standing attachments. None is looked up
   in `containers.json`.
10. **DISMOUNT** leaves a standing attachment in place, the pack still in
    the drive, as simh leaves it, so that `DISMOUNT DUA1` and `MOUNT DUA1
    LABEL` work again. A mount's attachment goes with its volume.
    `/UNLOAD` and `/NOUNLOAD` are accepted on both commands. If the probe
    shows VMS needing the operator again after a default `/UNLOAD`, that
    is logged as a deliberate deviation: a govax drive has no spin-up
    button.
11. **Which drives exist.** A disk device exists once DEFINE/DEVICE, an
    attach, or a mount has made it. A MOUNT of a disk name that
    `deviceNameValid` accepts but the system hasn't is treated as an
    empty drive (the request, or the `/NOASSIST` failure), not as
    NOSUCHDEV. Without that, an operator-assisted mount could never
    reach a drive nothing was ever attached to. This is a deviation,
    logged. A name that can't be a disk stays NOSUCHDEV.
    *(Narrowed in subtask 11: only units 0 to 7 of a disk controller,
    `D` and a letter, a controller letter, are empty drives from the
    start, `driveExists`; a higher unit nothing has made is NOSUCHDEV,
    as VMS 7.1's DUA9 was, E02, and VMS 7.3's DUA999, msg157's K08.
    Otherwise an assisted MOUNT of DUA999 waited for an operator where
    VMS refuses it. The eight are govax's choice.)*
12. **SHOW DEVICE and `$GETDVI`** of an attached, unmounted drive and of
    an empty one say what VMS 7.1 says for a loaded drive and an empty
    one (the probe: the status column, `F$GETDVI`'s EXISTS, AVL, MNT,
    VOLNAM, MAXBLOCK, DEVSTS).
13. **The old form goes.** The second parameter is a label. A label that
    can't be one (with a `.`, a `/`, a `[`, or more than 12 characters)
    gets VMS's refusal (probe), and a second line naming `/CONTAINER` (a
    `vmserrors.Reason`), so that a user who types the old form learns
    the new one. The tree's 337 uses are rewritten by a one-off tool,
    `MOUNT DUA1 "x.dsk"` becoming `MOUNT/CONTAINER="x.dsk" DUA1`, each
    volume of the same kind as before (Question 1).
14. **The probes' exchange.** The govax connection attaches the exchange
    with `--attach`, and multitest's `RunProbe` does it with an option,
    so EXCHANGE_MOUNT has one form: `MOUNT/SYSTEM device label` at both
    targets.
15. **Not in this phase:** `$MOUNT` (the system service; govax has
    none), volume sets, `/FOREIGN`, `/BIND`, and VMS's other
    OPER-and-VOLPRO qualifiers (`/WINDOWS`, `/CACHE`, `/PROCESSOR`,
    `/OWNER_UIC`, `/PROTECTION`). The grammar refuses them as it does
    today. The rest of device security is a candidate phase (Decision
    17's scope).
16. **INITIALIZE of an attached container** (Question 5): VMS's
    `INITIALIZE device[:] label` is carried out on the container
    attached to the device, which keeps its size, with VMS's
    privileges (VOLPRO, or the owner of the volume written over). A
    device with a volume mounted, or with nothing attached, is refused
    as VMS refuses it (the probe). A write-locked attachment refuses
    it.
17. **Device protection** (Question 9). A disk drive's security profile
    already exists, system-wide (`corevms/secobjects.go`): VMS's
    default, owner [SYSTEM] and `S:RWPL,O:RWPL,G:R,W`, until
    `$SET_SECURITY` changes it. This phase puts it to use:
    - A new mount (private, `/SHARE`'s first, `/GROUP`, `/SYSTEM`,
      `/OVERRIDE=IDENTIFICATION`) and INITIALIZE need R or C access to
      the device under the usual rules (the system group, SYSPRV,
      BYPASS, GRPPRV, the owner), else `%MOUNT-F-NOPRIV`. NOSYSNAM and
      NOGRPNAM come first, as VMS gave them. Joining a volume another
      mounted /SHARE isn't checked (Phase 148's vol148: TESTER joined
      SYSTEM's with the default protection). INITIALIZE asks VOLPRO or
      the volume's ownership first (`%INIT-F-NOVOLPRO` whatever the
      drive's protection, O01 and O02), then the device access
      (`%INIT-F-NOPRIV`'s place unconfirmed: only a privileged user
      reaches it).
    - OPER does not grant the access: an operator outside the system
      group needs SYSPRV, or a drive opened to it, to mount, as on
      VMS. `CONTAINER ATTACH` and `DETACH` ask for OPER alone, since
      loading a pack is no access to the device.
    - `SET SECURITY/CLASS=DEVICE` with `/PROTECTION` and `/OWNER`, and
      `SHOW SECURITY/CLASS=DEVICE`, reach the profile under
      `$SET_SECURITY`'s and `$GET_SECURITY`'s rules (CONTROL access to
      change it), `/ACL` among them. The check is `security.Check` over
      the whole profile, so a device's ACL counts in it as a file's
      does, at no extra cost.
    - SHOW DEVICE/FULL's "Dev Prot" and "Owner UIC" for a disk come
      from the profile.
    - The profile lasts until the system stops, not across a boot
      (VMS keeps some in VMS$OBJECTS.DAT; a govax operator sets them in
      SYSTARTUP_VMS.COM). Unconfirmed, logged in DEVIATIONS.md.

    **Scope** (the author's rule: all of device protection here if it
    is three subtasks or fewer beyond the minimum, else the minimum).
    The rest is five: ALLOCATE, `$ASSIGN`, and `$ALLOC` checking the
    profile; logical and physical I/O checked against its L and P bits
    as well as LOG_IO and PHY_IO; every device class's default profile
    (terminals, printers, mailboxes, tapes, NL:, template devices), a
    probe of its own; profiles kept across a boot; and security alarms
    and audits on devices. So this phase does the minimum above, and
    the rest is PLAN.md's candidate phase "Device security".

## Questions for the author's review, and the answers

The author answered on 2026-12-17: "Go with your recommendations on all
eight questions. For #7, no need for a config key. For #8, I'm okay with
you adding/manipulating devices and volumes as long as you don't damage
rq0 (the boot volume)."

1. **The label with `/CONTAINER`.** Your example gives one (`MYDATA`).
   May it be left out with `/CONTAINER`, meaning "whatever volume the
   container holds"? `/CONTAINER` is govax's own, so no VMS procedure
   uses it, and the rewrite of the tree's 337 uses becomes one for one:
   `MOUNT DUA1 "x.dsk"` becomes `MOUNT/CONTAINER="x.dsk" DUA1`, each
   volume of the same kind as before. Without it, the rewrite needs each
   container's label, and many of the probes' containers are local-only
   and can't be read; or it needs `/OVERRIDE=IDENTIFICATION`, which makes
   every such volume private, and that breaks tests where a batch job
   or another process reads it. *Recommended: optional with
   `/CONTAINER`, checked when given; required otherwise, as on VMS.*

   **Answer:** optional with `/CONTAINER`, checked when given.
2. **The lock and the list.** With `containers.json` present, may an
   OPER process that the host gate refuses (a remote login while
   `vax.multiuser.host` is false, or one without SYSPRV) attach a listed
   container? *Recommended: yes.* That is the list's purpose, an
   operator with no host access attaching media the administrator
   allowed, and it reaches nothing but the listed files. SECURITY.md
   says so plainly. A related choice: may an entry be
   `{"path": "...", "write": false}` as well as a string, so that an
   administrator can publish a reference volume no one can change?
   *Recommended: yes; it costs little.*

   **Answer:** yes to both: a listed container needs OPER alone, and an
   entry may be `{"path": "...", "write": false}`.
3. **SYSMAN's names.** SYSMAN already has VMS's `ATTACH process-name`.
   Options:
   - (a) `CONTAINER ATTACH`, `CONTAINER DETACH`, `CONTAINER SHOW`, a
     component and a function, as `DISKQUOTA ADD` is. *Recommended.*
   - (b) Your names, `ATTACH`, `DETACH`, and `CONTAINERS`, with ATTACH
     taking a container when it has two parameters and a process when it
     has one. A forgotten container name then tries to attach the
     terminal to a process named DUA1.

   **Answer:** (a), `CONTAINER ATTACH`, `CONTAINER DETACH`, `CONTAINER SHOW`.
4. **A single-user system's own request.** In a single-user govax the
   console is the requester and the only operator, and nothing can
   attach while MOUNT waits. Options:
   - (a) VMS's rule: OPRQST and NOOPR, then a wait that only Ctrl/Y ends.
   - (b) OPRQST and NOOPR, then the `/NOASSIST` failure, so that a
     procedure's error handling runs. *Recommended*, logged as a
     deviation.

   In a multiuser system the requester's own terminal counts as an
   operator, as on VMS, since another operator may enable later.

   **Answer:** (b) in a single-user system.
5. **INITIALIZE of an attached container.** VMS's `INITIALIZE DUA2:
   LABEL` is `%SYSTEM-W-NOSUCHDEV` today (Phase 157). With attachments
   it can be carried out on the attached container (ods2 initializes
   volumes already), so a VMS procedure's `INITIALIZE` and `MOUNT` pair
   runs, and an operator can attach a blank listed container that a user
   then initializes. *Recommended: in this phase, as an extra subtask
   (VMS's privileges: VOLPRO, or the owner of the volume being
   written over).* Making a new listed container's file stays with
   INITIALIZE/CONTAINER and the host gate.

   **Answer:** in this phase (subtask 16).
6. **Device protection.** VMS requires R or C access to the device to
   mount on it. govax's devices have no protection
   (`SET PROTECTION/DEVICE`, SHOW DEVICE/FULL's "Dev Prot"). It is a
   subsystem of its own. *Recommended: a candidate phase; logged in
   DEVIATIONS.md.*

   **Answer:** a candidate phase, logged in DEVIATIONS.md. *(Revisited
   in Question 9: the protection is in this phase.)*
7. **The option's name.** `--attach DEVICE=PATH` and `--attach-nowrite`,
   and no configuration key for standing attachments, since
   SYSTARTUP_VMS.COM's SYSMAN lines are the VMS way and a headless
   profile can carry `--attach` in its start. Or would you like a key
   (`vax.attach`)?

   **Answer:** `--attach` and `--attach-nowrite`, and no key.
8. **The probe** needs a setup on your simh VAX: rq2 attached to a
   scratch volume labeled `SCR191` (`INITIALIZE DUA2: SCR191` once), rq3
   left empty, and for the one case done by hand a second scratch
   container labeled `SCR191B`. Is that convenient?

   **Answer:** yes; devices and volumes may be added and changed, as
   long as rq0, the boot volume, is never harmed.

9. **Device protection, again** (raised by the probe's first run,
   2026-12-17). Question 6 left device protection for a later phase,
   but VMS 7.1 refused TESTER every new mount, private included, with
   `%MOUNT-F-NOPRIV`: a disk drive is owned by [SYSTEM] with
   `S:RWPL,O:RWPL,G:R,W`, so an account outside the system group with
   no privileges mounts nothing of its own. govax lets any user mount a
   private volume. After this phase that means any remote user can
   mount, and so allocate, a container the operator attached, and hold
   it from everyone else. Options:
   - (a) As answered: no device protection; logged as a deviation.
   - (b) Disk drives get VMS's default owner and protection, and a new
     mount and INITIALIZE check them (R or C, under the usual rules:
     SYSPRV, BYPASS, the system group). `SET SECURITY/CLASS=DEVICE`
     with /PROTECTION and /OWNER, and `SHOW SECURITY/CLASS=DEVICE`, let
     an operator open a drive to users; the second run's O02 shows what
     `W:RWPL` allows. Device ACLs and the rest of device security stay a
     candidate phase. *Recommended*: it matches VMS 7.1, and it keeps
     an attached container the operator's to hand out.

   **Answer:** (b), in this phase (Decision 17, subtask 17).

## The probe (`testdata/mnt191`)

Run with `govax probe` (Phase 178) on VMS 7.1 on the author's simh VAX:
SYSTEM at OPA0, the operator, enabled for every class; TESTER (UIC
[200,201], no privileges) as a batch job; requests made from batch jobs
so that OPA0 can answer them. `WAIT MATCH ... INTO` takes each request's
number for the REPLY. Every MOUNT but the assisted ones is `/NOASSIST`.

- **A. The drives.** SHOW DEVICE and SHOW DEVICE/FULL of DUA2 (loaded,
  not mounted) and DUA3 (empty); `F$GETDVI`'s EXISTS, AVL, MNT, VOLNAM,
  MAXBLOCK, DEVSTS, and MEDIA_NAME for both, and for DUA9 (no such unit).
- **B. Labels.** `MOUNT DUA2: SCR191`; DISMOUNT; the same again, to see
  whether a default `/UNLOAD` needs the operator; `/NOUNLOAD`; a label in
  lower case, quoted; `WRONG` (INCVOLLABEL, VOLIDENT?); `"scr191.dsk"`; a
  label of 13 characters; no label in a batch job; no label at the
  terminal (the prompt's text).
- **C. The logical name.** `MOUNT DUA2: SCR191 WORK191`, private,
  `/SYSTEM`, `/GROUP`: `SHOW LOGICAL/FULL` of WORK191 and DISK$SCR191,
  and after DISMOUNT.
- **D. `/OVERRIDE=IDENTIFICATION`**: with no label; with a wrong one;
  with a label position and a logical name; with `/SYSTEM`, `/GROUP`,
  `/SHARE`; `DISK$SCR191` and `F$GETDVI`'s VOLNAM after it.
- **E. The empty drive, `/NOASSIST`**: `MOUNT/NOASSIST DUA3: SCR191`, and
  DUA9.
- **F. Assisted, at OPA0 itself**: `MOUNT DUA3: SCR191/COMMENT="f191"`:
  OPA0's two views, Ctrl/Y, EXIT (OPRQSTCAN), and what the operator is
  shown at the cancel.
- **G. No operator, interactive**: after `REPLY/DISABLE`, the same MOUNT
  (NOOPR), Ctrl/Y; then `REPLY/ENABLE`.
- **H.–K. Assisted, a batch job, OPA0 answering**: `REPLY/STATUS` showing
  the request; `REPLY/ABORT=n` (OPRABORT, `$STATUS`); `REPLY/TO=n` with no
  volume; `REPLY/TO=n "SUBSTITUTE DUA2"` and `"s dua2"` (where it
  mounts, where WORK191 points); `REPLY/PENDING=n` then `/ABORT`;
  `/NOMESSAGE`'s log.
- **L. The wrong volume**, assisted: `MOUNT DUA2: WRONG` from a batch job
  (the WRONGVOL request), aborted.
- **M. A device not available**, assisted: DUA2 mounted privately at
  OPA0, the batch job's MOUNT (the NODEVAVL request), aborted.
- **N. No operator, batch**: after `REPLY/DISABLE`, BATCHNOOPR and
  `$STATUS`.
- **O. TESTER's privileges**: private, `/SHARE`, `/OVERRIDE=ID`,
  `/SYSTEM`, `/GROUP`, `/QUOTA`, `/NOQUOTA`.
- **Q. INITIALIZE** (Decision 16): `INITIALIZE DUA2: SCR191` with DUA2
  mounted; `INITIALIZE DUA3: X` of the empty drive; TESTER's `INITIALIZE
  DUA2: SCR191` of SYSTEM's volume; SYSTEM's, which succeeds (the volume
  keeps its label, so the cases after it still find it).
- **Added for the second run:** B10 (both prompts answered), H07
  (`REPLY/TO=n` with no text and no volume), and O02 (TESTER again,
  with DUA2's protection `W:RWPL` for the job, then VMS's default put
  back).
- **P. By hand** (INTERACT, the one case that needs Ctrl/E): a batch
  job's `MOUNT DUA3: SCR191B` waiting; the author stops simh, types
  `attach rq3` with the second container and `cont`, and the mount
  completes by itself (OPRQSTDON, the operator's view). Then DISMOUNT
  and `detach rq3` the same way.

multitest's `TestMNT191Oracle` runs the probe at govax, with govax's
drives set up to match: DUA2 attached to a copy of the scratch volume,
DUA3 empty. It holds every case but P to VMS's capture. P's rule is
tested by a multitest test of its own.

## Subtasks

1. **The plan**: this doc, the PLAN.md row. (done 2026-12-17)
2. **The probe**: `testdata/mnt191`'s probe, script, and README; the
   author's run on the simh VAX; the findings folded into the decisions
   and the unconfirmed rules settled. (done 2026-12-17)
3. **Attachments in RMS**: the attachment table in `rms.MountTable`
   (attach, detach, look up, the held file, the kinds, write lock), one
   container on one device by file identity, a mount from an
   attachment, `ContainerPaths` covering attachments; tests in rms.
   (done 2026-12-17)
4. **`containers.json`**: loading and validating it, failing closed,
   resolving names, the regular-file rule, the optional entry form
   (`"write": false`); the multiuser start's mode check; tests.
   (done 2026-12-17)
5. **SYSMAN's container commands**: grammar, OPER and the host gate or
   the list, the messages, OPCOM's events and the operator log, the
   prefix listing, SYSMANHELP's topics; tests in sysman.
   (done 2026-12-17)
6. **MOUNT's parameters**: the label and its check (INCVOLLABEL,
   VOLIDENT), the label prompt, the logical name and its table, the old
   form's second line; tests in dclcmd.
   (done 2026-12-17)
7. **`/OVERRIDE`**: IDENTIFICATION and its conflicts, the default kind
   it makes, the other keywords; tests.
   (done 2026-12-17)
8. **`/CONTAINER`**: a mount's attachment, the refusal on an attached
   device, OPER and the gate or the list, the attachment ending with the
   volume; DISMOUNT and `/UNLOAD`; tests.
   (done 2026-12-17)
9. **`/QUOTA` and `/NOQUOTA`'s privilege**: VOLPRO, or the volume's
   owner; tests.
   (done 2026-12-17)
10. **The empty drive**: `/NOASSIST`'s failure, the drives that exist
    (Decision 11), SHOW DEVICE and `$GETDVI` of loaded and empty drives;
    tests.
    (done 2026-12-17)
11. **The operator-assisted mount**: the request through OPCOM, the wait
    in `dclshell`'s hands, waking on an attach, REPLY's answers and
    SUBSTITUTE, Ctrl/Y, NOOPR and BATCHNOOPR, `/COMMENT`, `/NOMESSAGE`,
    WRONGVOL and NODEVAVL, the single-user rule (Question 4); multitest
    tests with an operator at one terminal and a user at another.
    (done 2026-12-17)
12. **The command line**: `--attach` and `--attach-nowrite`; `--mount`,
    the default volume, and the system volume as standing attachments;
    their exemption from the list; `HELP GOVAX`; tests in cmd/govax.
    (done 2026-12-17)
13. **The probes' exchange**: the govax connection's `--attach`,
    `RunProbe`'s option, EXCHANGE_MOUNT's one form; the oracles that run
    probes (`TestExit175Oracle` and the rest) still pass.
    (done 2026-12-17)
14. **The tree moved**: the rewrite tool, run over testdata, tests, and
    generators; tests that relied on an immediate refusal under the
    default `/ASSIST` made `/NOASSIST`; the full suite green (done 2026-12-17).
15. **The oracle**: `TestMNT191Oracle` and case P's test (done
    2026-12-17).
16. **INITIALIZE of an attached container** (Decision 16):
    VMS's `INITIALIZE device label` on an attachment, its privileges;
    tests (done 2026-12-17).
17. **Device protection** (Decision 17): MOUNT's and INITIALIZE's
    check of R or C access, `SET SECURITY/CLASS=DEVICE` (/PROTECTION,
    /OWNER, /ACL) and `SHOW SECURITY/CLASS=DEVICE`, SHOW DEVICE/FULL's
    owner and protection of a disk from the profile; tests in dclcmd and
    a multitest test of an unprivileged user refused, then allowed once
    the operator opens the drive (the probe's O01 and O02) (done
    2026-12-17).
18. **The security review**: the check above re-walked against the code;
    multitest tests of every path (the console, a remote OPER with the
    lock on and off, with and without a list, a batch job, SYSPRV
    without OPER, a malformed or open list, one file on two devices, a
    FIFO and a device node, a path swapped after the attach);
    SECURITY.md's sections 1.3, 2.3, 3.2, 4.1, 4.3, and 6 updated
    (done 2026-12-17).
19. **The documents**: USERS-GUIDE.md (MOUNT, DISMOUNT, SYSMAN, the
    command line, every example that mounts), HELP MOUNT, DISMOUNT,
    SYSMAN CONTAINER, and GOVAX, VAX-VMS-INTERNALS.md's volumes,
    SCRIPTING.md's exchange, DEVIATIONS.md (msg157's MOUNT item
    resolved; the new deviations), CLAUDE.md (done 2026-12-17).
20. **The author's hands-on check**: a checklist (attach and mount at
    the console; a remote operator's attach with and without a list; an
    assisted mount answered by an attach from another terminal; a VMS
    procedure run unchanged) (done 2026-12-17).
21. **The close-out**: PLAN.md's summary, "Where things stand" (done
    2026-12-17).

## Progress log

### 2026-12-17

- Planned at the author's request. The survey read `dclcmd/mount.go`,
  `mountkind.go`, `console.dcl`'s MOUNT, `cmd/govax`'s `--mount`,
  SYSMAN, OPCOM, `library/probe.inc`, and SECURITY.md, and in the
  manuals the DCL Dictionary's MOUNT, DISMOUNT, and REPLY, the System
  Messages manual's MOUNT messages, and the User's Manual's 6.7.4.
  Found on the way: one container can be mounted on two devices at
  once, the system container included (Decision 1); SYSMAN's ATTACH is
  VMS's process ATTACH (Question 3); `/QUOTA` and `/NOQUOTA` are
  unchecked (Decision 7). Waiting on the author's review.
- The author's review: every recommendation taken, no configuration key
  for standing attachments, and leave to add and change the simh VAX's
  devices and volumes so long as rq0, the boot volume, is never harmed.
  The answers are folded into the decisions; Decision 16 (INITIALIZE of
  an attached container) and the probe's case Q are new. Subtask 1
  done.

- Subtask 2 begun: `testdata/mnt191`'s probe, script (S00 to Z01, and
  P01 by hand), batch job (`MNT191J.COM`), `$GETDVI` helper
  (`DVI191.COM`), and README. `govax probe --check` passes with no
  warnings. With the author's leave, the simh side is set up: two
  RD53-sized scratch volumes made by govax, `scr191.dsk` (SCR191) and
  `scr191b.dsk` (SCR191B), beside the system disk in
  `~/Projects/vax/data`; `vax-mnt191.conf`, the usual configuration with
  rq2 attached to SCR191 and rq3 left empty (rq0 as always, untouched);
  and the connection `mnt191` in the default profile's root. Waiting on
  the author's run: `govax probe --connection mnt191 testdata/mnt191`.

- The probe's first run (the author's, 2026-12-17): 41 cases, 40
  passed and B08 recovered (it met a second prompt, `_Log name:`). Its
  findings are in the survey's new section. Two faults of the probe's
  own: the job file wrote `$STATUS`, a string symbol, with F$FAO's
  `!XL`, so every job status shows as `%X7FFEC964`, the string's
  address; and A01's `SHOW DEVICE DUA2:,DUA3:` isn't allowed (NOLIST).
  Both are fixed, B08 answers both prompts, and B10, H07, and O02 are
  added for a second run. The first capture is kept as
  `vax/mnt191-run1.capture`. TESTER's NOPRIV on every new mount is
  Question 9.
- The author's answer to Question 9: device protection is in this phase.
  The survey found most of it there already: a disk's profile, VMS's
  default, held system-wide and changed by `$SET_SECURITY`; what's
  missing is MOUNT's and INITIALIZE's check, SET and SHOW SECURITY's
  DEVICE class, and SHOW DEVICE/FULL's reading of the profile. Decision
  17 and subtask 17 are new; the later subtasks are renumbered. The
  author is running the probe a second time.
- Scope, by the author's rule (all of it if no more than three subtasks
  beyond the minimum): the rest of device security is five, so the
  minimum stays, ACLs included since the check reads them anyway; the
  rest is PLAN.md's new candidate phase, "Device security".

- The probe's second run (the author's): 44 cases, all passed; its
  capture `vax/mnt191.capture` is the oracle's. Settled: Return at
  `_Log name:`, plain `REPLY/TO` (a new request), the statuses, SHOW and
  SET SECURITY/CLASS=DEVICE's forms, and from O02 two corrections:
  `/QUOTA` and `/NOQUOTA` need nothing for a private mount (Decision 7),
  and INITIALIZE asks VOLPRO before the device (Decision 17). Subtask 2
  done. The author asked for a run-through: subtask to subtask, a
  commit each, stopping at the phase's end or when the author is
  needed.

- Subtask 3: `rms/attach.go`. `MountTable.Attach` opens the container
  and holds it (`AttachOptions`: the name, the path, write-locked,
  `LockIfReadOnly` for a host file that can't be written, the kind);
  `Detach`, `AttachmentOf`, `Attachments(prefix)`, `AttachedTo`,
  `MountAttached`, `DetachAll`. A mount reads the held file through a
  container of rms's own (`heldImage`, `writableHeldImage`, raw CD-ROM
  dumps read as diskimage reads them), whose Close closes nothing; so
  ods2 is unchanged. The path is checked to be a regular file before the
  open and again after (by identity), and on Unix opened with
  O_NONBLOCK, so a named pipe swapped in can't hang govax. `Mount(device,
  path, writable)` keeps its meaning for its callers: a mount's own
  attachment, or the drive's when it holds the same file; so the
  one-drive rule now covers every mount. A dismount ends a mount's own
  attachment; DismountAll closes every one. `ContainerPaths` and
  `SameContainer` cover attachments, the latter by identity. corevms's
  `TestNoUncheckedHostAccess` names the open's reason. The full suite
  passed but for TestGet190bOracle and webline's TestKeepAlive, which
  passed alone (the known flakes under load).

- Subtask 4: `internal/containerlist`, a leaf (hfs's path rule only).
  `Load(root)` gives nil and no error with no list, a `*List`, or an
  `*Error` saying why the list can't be used: not a regular file,
  writable by another host account (mode, not on Windows), over a
  megabyte, not a JSON object, a name twice in any case (read token by
  token, since Go's decoder keeps a repeated key's last value silently),
  a name empty, blank-edged, over 255 characters, or with a control
  character, an entry neither a string nor `{"path", "write"}` (unknown
  fields refused), an empty path. Relative paths are from the root
  (`hfs.FromRoot`). `Lookup` (any case), `Entries`, `NameOf` (by
  identity). Whether a listed file exists and is regular is the
  attach's check (subtask 3), at use. cmd/govax's multiuser start
  checks the modes of the listed containers that exist
  (`listedContainers`); the list itself is in the root, whose tree is
  checked already. The list's read is named in
  `TestNoUncheckedHostAccess`.

- Subtask 5: the rules live in one place, `dclcmd/containers.go`:
  `AttachContainer(ContainerRequest)` and `DetachContainer`, for SYSMAN,
  MOUNT/CONTAINER, and the command line (`Trusted`). They check the
  drive (a disk's name with a unit, by logical name too; not a RAM
  disk; a device of the name that isn't a disk refused), OPER, and the
  list or the host gate; make the drive's device, sized from the
  container (`attachedDiskOptions`); and tell the operators. A host file
  that can't be written write-locks the drive. A refusal is a
  `*ContainerError`, and `ExplainContainer` gives it as idents both
  facilities share (NOTLISTED, BADLIST, DRIVEFULL, INUSE, NOTREGULAR,
  NOTBLOCKS, OPENIN with RMS's condition, NODISK, RAMDISK, NOCONTAINER,
  VOLMOUNTED, NOOPER) or a system condition (the gate's NOPRIV,
  IVDEVNAM, NOSUCHDEV). corevms's `containernotice.go` sends the news
  to the DISKS and DEVICES operators (`opcClassDisks`,
  `opcClassDevices`), from the user, as REQUEST's messages are; a
  container attached by host path is named by its file name alone in
  quotes, and the log alone has the path (`opcomSendLogged`). A list
  that can't be used is told to the operators too. SYSMAN's
  `container.go`: CONTAINER ATTACH device container [/NOWRITE], DETACH,
  SHOW [device-prefix], a refusal as NODERR and the cause, as
  DISKQUOTA's. SHOW lists the drive, the container (the list's name; a
  path only to a process the host gate allows; else "(host file)"), the
  volume label read from the home block (`rms.AttachedLabel`, mounted or
  not), and the state. DCL reaches the console's command context through
  the interpreter's new `CommandContext` hook. SYSMANHELP has CONTAINER
  and its three subtopics. The suite passed but for webline's
  TestBrowserPasteCopy, a timing flake that passed alone. The tests of
  the gate's refusals at a remote login are subtask 18's (multitest).
- Settled from the probe for subtask 6: the label is compared exactly as
  typed (DCL upper-cases one not quoted), its trailing blanks ignored;
  Decision 2's "case-insensitively" was the plan's guess, corrected
  there.
- Subtask 6: CONSOLE.DCL's MOUNT has VMS's parameters, device, label,
  and logical_name, and `MountCommand` takes a `MountRequest`. The label
  is checked against the home block of the volume in the drive
  (`rms.AttachedIdentity`) before anything is mounted: a wrong one is
  INCVOLLABEL, now at VMS's number (%X1072010C), with VOLIDENT under it
  naming the volume (label, owner, and format, each padded to 12); a
  drive with nothing in it is MEDOFL (%X107201A4); subtask 10 finishes
  the empty drive. The mount is of the attachment
  (`MountAttachedAs`), which DISMOUNT leaves. With no label, MOUNT asks
  `_Label: ` (again while empty) and `_Log name: `, as B08 and B10
  showed; Ctrl/Z drops the command, and no terminal is INSFPRM (B09).
  The logical name goes beside DISK$label, in its table and mode
  (`defineMountName`), is recorded on the volume for its job
  (`rms.SetMountName`; job 0 for a system or group volume), and is
  deleted wherever DISK$label is: DISMOUNT, a job's leaving, the base
  dropped, the volume aborted. A shared volume's join puts the name in
  the joining job's table (unconfirmed for a system or group volume's
  join). The old form stays until subtask 14 rewrites the tree: a
  second parameter that can't be a label (longer than 12, or with ".",
  "/", "\\", "[", or ":") on a drive with nothing attached is a container
  file attached for the mount, under the host gate as before. The
  "_Container file: " prompt is gone. Tests: dclcmd's TestMountLabel,
  TestMountLogicalName, TestMountEmptyDrive; console's TestMountPrompt
  rewritten for the label prompts. multitest's vol148 setup now
  attaches its two containers to DUA2 and DUA3, as the packs were in
  VMS's drives, rather than naming files like labels; dcl's grammar
  tests know MOUNT's three parameters. The suite passed.
- Subtask 7: `/OVERRIDE=(keyword,...)` takes the DCL Dictionary's ten
  keywords (CONSOLE.DCL's `mount_override`). IDENTIFICATION skips the
  label and its prompts, a label given holding the logical name's place
  (D03), and makes a private volume in a single-user session too
  (`mountKind`); with /SYSTEM, /GROUP, or /SHARE it is CONFQUAL
  (%X1072802C), before any other check. ACCESSIBILITY, EXPIRATION,
  LOCK, SECURITY, and SHADOW_MEMBERSHIP need the volume's ownership (the
  home block's owner UIC, now in `rms.VolumeIdentity`) or VOLPRO
  (corevms's new rule `MOUNT/OVERRIDE`, which subtask 9's `/QUOTA` will
  share); without either, `%MOUNT-F-NOPRIV` (%X10720024). Otherwise the
  keywords change nothing: govax neither write-locks a volume for its
  errors nor has SECURITY.SYS, shadowing, or tapes. Unconfirmed, for
  DEVIATIONS.md: NOPRIV as the refusal's status; the keywords' having no
  effect, rather than VMS's on a disk; a RAM disk's keywords asking for
  VOLPRO alone, its owner unknown before it is mounted. Tests: dclcmd's
  TestMountOverrideIdentification (D01 to D07) and
  TestMountOverrideKeywords; multitest's TestMountOverride191 (an
  ordinary user's LOCK refused, IDENTIFICATION mounted).
- Subtask 8 (committed with subtask 7, whose files it shares):
  `MOUNT/CONTAINER="name"` attaches the container for the mount through
  `AttachContainer` (OPER, then the list or the host gate; a drive
  that holds a container refused, DRIVEFULL), then mounts it
  (`mountInDrive`, the path every mount of an attached drive takes). The
  label is optional with `/CONTAINER` and checked when given (Question
  1); a mount that fails takes the container out again, and DISMOUNT
  ends it with the volume. A refusal is the container message under
  MOUNT's facility at severity F (`vmserrors.MountContainerCodes`, the
  idents SYSMAN's share; NOOPER's text is "/CONTAINER requires OPER
  privilege"), with its second lines, or the host gate's NOPRIV as
  MOUNT's (%X10720024). A container whose home block can't be read
  before the mount is left to the mount to explain, and its label
  checked afterwards. `/UNLOAD` and `/NOUNLOAD` are taken by MOUNT and
  DISMOUNT and change nothing (Decision 10). Tests: dclcmd's
  TestMountContainer and TestMountContainerList; multitest's
  TestMountOverride191 has an ordinary user's /CONTAINER refused.
  MOUNT's and DISMOUNT's HELP describe the label, the logical name,
  `/CONTAINER`, `/OVERRIDE`, and `/UNLOAD` now (TestEveryQualifierHasHelp
  wants a line for each qualifier); the rest of the documents are
  subtask 19's. The suite passed but for webline's
  TestCertificateOwnRemade, a shutdown flake that passed alone.

- Subtask 9: `/QUOTA` and `/NOQUOTA` of a volume others share
  (/SYSTEM, /GROUP, /SHARE) need the volume's ownership or VOLPRO,
  checked with /OVERRIDE's keywords in `mayOverride` before the mount,
  the same rule (`MOUNT/OVERRIDE`) and the same refusal, MOUNT's
  NOPRIV; a private mount's need nothing (O02). A /SHARE that joins a
  mounted volume ignores the other qualifiers, as before, so is not
  checked. Unconfirmed, for DEVIATIONS.md: /SHARE's check, and NOPRIV
  as the status. Test: multitest's TestMountQuota191 (ALICE's private
  /QUOTA warns QUOTAFNF and mounts, /NOQUOTA mounts, /SHARE with either
  is refused). The suite passed but for multitest's TestGet190Oracle, a
  terminal timing flake (the line feed after a Ctrl/U's echo) that
  passed alone.

- Subtask 10: MEDOFL for an empty drive was subtask 6's; a disk name
  the system hasn't is an empty drive too (Decision 11's deviation;
  VMS 7.1 said NOSUCHDEV, E02), so that the assisted mount of subtask 11
  can reach it. `$GETDVI` of a disk now says what VMS 7.1's said of
  its DUA drives, loaded or empty alike until a mount (A01, A02, B01):
  DVI$_STS is UCB$V_ONLINE (%X10), and a mounted volume's adds VALID,
  LCL_VALID, and UNLOAD, and DEADMO for a private volume (%X21C10;
  corevms's `unitStatus`, the bits from the Internals book's UCB);
  DVI$_DEVSTS has bit 2 for a DU disk (`devSts`; what it means is
  unconfirmed); DEV$M_RCT and the drive's size come with its first
  mount and stay after DISMOUNT (vol148's D02, mnt191's Z01), so an
  attached drive starts without RCT (`attachedDiskOptions`),
  `mountInDrive` gives it and records the volume's size, and
  DVI$_MAXBLOCK is 0 for a drive that hasn't RCT (a RAM disk keeps its
  size). SHOW
  DEVICE's line was already VMS's ("Online"). Unconfirmed, for
  DEVIATIONS.md: DEADMO's absence for a system or group volume, and the
  UNLOAD bit's presence after MOUNT/NOUNLOAD (VMS would clear it).
  Test: dclcmd's TestEmptyDrive (A02's items of a loaded drive, an
  emptied one, and DUA9; SHOW DEVICE; MEDOFL; B01's of a mounted one).
  labelSystem now attaches through `AttachContainer`, as SYSMAN does,
  so that the drive's device exists. The suite passed but for
  multitest's TestGet190bOracle, its known timing flake.

- The author's review of CONTAINER SHOW (2026-12-17): a host path is
  long, so the listing gives the file's name and type alone
  (`govax-system.dsk`), and `CONTAINER SHOW/FULL` gives each drive's
  line without the container, then "Container: NAME" for a listed one
  and "Path: \"...\"" (to a process with host access, else "(host
  file)" for a host-path one) on lines of their own, a blank line
  between drives. The status's "for its mount" became the author's
  "dynamic", and every other attachment says "static". SYSMANHELP's
  SHOW has /FULL and an example. Tests: sysman's
  TestContainerAttachShowDetach.

- Subtask 11: the operator-assisted mount (dclcmd's `assist.go`,
  corevms's `mountrequest.go`), held to the probe's F01 to P01. MOUNT
  takes `/[NO]ASSIST`, `/COMMENT`, and `/[NO]MESSAGE` (MountQualifiers'
  Assist, Comment, Message; ASSIST and MESSAGE default on). A mount of
  the volume in a drive (`mountFromDrive`: the label asked for first,
  then `mountDrive`, one try) that fails with MEDOFL, INCVOLLABEL, or
  DEVALLOC asks the operators (`assistedMount`), unless /NOASSIST:
  "Please mount volume LABEL in device _NODE$DUA3:" with /COMMENT's
  line; the wrong volume told first in a "Message from user" ("device
  _NODE$DUA2: contains the wrong volume", the requester shown it as
  OPRQST too, L01); another job's drive "device _NODE$DUA2: is not
  available for mounting." (M01). The request is OPCOM's, numbered, to
  DISKS and DEVICES (`MountRequest`), and its answers carry REPLY's
  kind, text, and line now (`OperatorAnswer.Kind`, `Reply`, `Line`).
  MOUNT waits through dclshell's `CommandWait` until an answer comes or
  the drive changes (`driveState`: the attachment, the mount, the
  allocation), then tries again: done after a change, MOUNTED, RQSTDON,
  and the operators told "Request n was satisfied." (P01). /ABORT is
  OPREPLY, then OPRABORT (%X107281F4, H01; with /NOMESSAGE DCL shows it,
  %X007281F4, H06); /PENDING is shown and the wait goes on (H05); /TO
  with no text tries again, a new request if it still fails (H07);
  "SUBSTITUTE dev" or any abbreviation, either case, mounts on dev
  (H03, H04); other text is a bad reply, the operators sent "error in
  operator reply, type = 9, status = 8029, ID = 1,  reply = /TEXT" with
  the answer's line cut after "operator _", the requester shown the
  same as OPRQST, then BADREPLY, then a new request (H02). Ctrl/Y and
  EXIT give it up, OPRQSTCAN when a request was out, $STATUS kept
  (`Context.KeepStatus`, dclshell's `KeepCommandStatus`; F01, G01). With
  no operator, OPRQST then NOOPR and the wait for the drive (G01); a
  process not interactive fails with BATCHNOOPR (%X107281FC, N01). In a
  single-user system an interactive process's mount says OPRQST and
  NOOPR and fails as /NOASSIST would (Question 4). A deleted process's
  requests are canceled (`withdrawMountRequests`, H02 and H07's stopped
  jobs). Decision 11 narrowed: units 0 to 7 of a disk controller are
  empty drives from the start, a higher unit nothing made NOSUCHDEV
  (`driveExists`), as VMS's DUA9 (E02) and DUA999 (msg157's K08, off
  that oracle's list of differences now). MOUNT's HELP describes
  /ASSIST, /COMMENT, and /MESSAGE. Unconfirmed, for DEVIATIONS.md: the
  numbers of OPRQST, OPREPLY, NOOPR, OPRQSTCAN, RQSTDON, and BADREPLY
  (govax's); the request's words for /OVERRIDE=IDENTIFICATION's mount,
  which names no label ("Please mount a volume in device ..."); DEVMOUNT
  (a volume mounted already) not assisted; an operator enabled after
  NOOPR not sent the request; the mount tried again on any change in
  the drive, the request kept while the trouble stays the same and
  replaced when it changes; the single-user rule (a deviation).
  Tests: multitest's TestMountAssistAttach191, Replies191, Cancel191,
  Troubles191, NoOperator191, Batch191, and HangUp191; dclcmd's
  TestMountAssistSingleUser and TestEmptyDrive (DUA5 and DKB7 empty,
  DUA9 and DUA999 NOSUCHDEV). Lint: an unused `deleteMountName` gone.

- Subtask 12: `--attach DEVICE=PATH` and `--attach-nowrite` (cmd/govax's
  `addAttach`, dclcmd's `AttachStanding`) put a container in a drive, a
  standing attachment, write-locked for the second, nothing mounted;
  they are carried out with `--mount`'s, in the order given, after the
  system volume. `--mount`, `--mount-write`, the default volume, and
  the system volume are standing attachments now (`MountStanding`:
  attached unless the container is in the drive already, then mounted,
  the drive learning its RCT and size, `driveMounted`; a failed mount
  takes the container out, and so does a wrong label of the system or
  default volume), so CONTAINER SHOW calls them static, and DISMOUNT
  then MOUNT by label mounts them again. A trusted attachment (the
  command line's and the configuration's) isn't looked up in
  containers.json and tells OPCOM nothing, as VMS's boot tells it
  nothing of its drives. The old form's transitional rule takes a drive
  holding that same container (`SameContainer`), so `DISMOUNT DUA1` and
  `MOUNT DUA1 "same.dsk"` still work until subtask 14. HELP STARTUP's
  step 2 names the options; HELP GOVAX lists no options (`govax --help`
  is the grammar's). Test: cmd/govax's TestRun_attach (the three kinds,
  with a containers.json that names nothing in the root). The suite
  passed.

- Subtask 13: probe.inc's EXCHANGE_MOUNT has one form,
  `MOUNT/SYSTEM/NOASSIST device label`, at VMS and govax alike (the
  /NOASSIST so that a volume that isn't there fails the probe rather
  than waiting for an operator; the steps renumbered, the IF gone).
  At govax booted in-process (TRANSPORT GOVAX) the boot can attach one
  volume, so a run's probes always share one (`sharedExchangeRun`,
  `exchange/probes.dsk`, as --keep-connected's), put in the exchange's
  drive by an --attach request added for the boot. multitest's
  `RunProbe` attaches the probe's volume (`AttachStanding`) before the
  run and takes it out after, before the files are collected. Tests:
  termscript's TestProbeSteps and the rest (the typed MOUNT), cmd/govax's
  TestProbeRunGovax (one mount with or without --keep-connected), and
  multitest's probe oracles (TestExit175Oracle, TestGet190Oracle and
  b, TestRead189Oracle, TestProbeAtGovax, whose capture's typed MOUNT
  changed), which pass. SCRIPTING.md's "The exchange" says so. The
  suite passed but for TestProbeAtGovax before its change.

- Subtask 14: the tree moved to `/CONTAINER`. A one-off tool (Python,
  not kept: three regular expressions over each line) rewrote
  `MOUNT[/quals] DEV "file"` as `MOUNT/CONTAINER="file"[/quals] DEV`,
  and the Go forms whose quote ends a string (`\"` + path, or a raw
  string's `"` then backquote) as `MOUNT[/quals] DEV /CONTAINER="...`,
  leaving RAM disks (MD), whose second parameter is a label, and lines
  already with `/CONTAINER` or `/NOASSIST`. It ran over the 333 files
  that had the old form (testdata, tests, generators, procedures;
  testdata/mnt191, captures, and Markdown left out) and changed 329.
  Two of its matches crossed a string's end (hostpaths_test's
  `" + h(...)`, mountlabel_test's messages) and were put right by
  hand. The guide's examples were rewritten too, its MOUNT chapter left
  to subtask 19; the planning docs are history and keep the old form.
  `mount.go` lost the old form's branch and `oldFormContainer`; a
  /SHARE join names the volume by its label, else the `/CONTAINER`
  file. A label that can't be one (`notALabel`: over 12 characters, or
  with `.`, `/`, `\`, `[`, or `:`) is refused as VMS refuses it,
  INCVOLLABEL, with `-GOVAX-I-REASON, a container file is named by
  /CONTAINER: MOUNT/CONTAINER="file" device` under it
  (`containerHint`), and no operator is asked. No test needed
  `/NOASSIST` added: a single-user system's MOUNT gets no operator and
  fails at once, and the multiuser tests' mounts name containers. Four
  tests changed for `/CONTAINER`'s OPER, asked after the kind's SYSNAM
  and before the host gate: console's TestVolumeCommandPrivileges
  (SYSNAM, then NOOPER, then OPER) and TestHostPathsNeedSYSPRV (OPER
  given, so the gate is what it tests; the gate's refusal under MOUNT
  is `%MOUNT-F-NOPRIV`, as subtask 8 made it), and the unprivileged
  reviews' sshline TestSSHUnprivileged and webline TestWebUnprivileged
  (NOOPER: an unprivileged remote user never reaches the gate). dclcmd's
  TestMountLabel checks the REASON line. The suite passed but for
  TestGet190Oracle (in TestSystemMode), a known flake that passed
  alone.

- Subtask 15: the oracle. multitest's `TestMNT191Oracle` runs the
  probe at a multiuser govax's console, as the VAX's OPA0 was: in a
  single-user session MOUNT's default kind is system (Phase 148's
  Decision 3), not VMS's private, and EXIT at a Ctrl/Y level ends the
  console's session (F01). The node is SIMVAX; TESTER is [200,201] with
  a directory on the system disk; SYS$BATCH is started; DUA2 holds a
  fresh SCR191 (a static attachment) and DUA3 nothing. P01 is skipped
  there (`RunProbeSelecting`, a `termscript.Selection`) and is
  `TestMNT191P01`: the batch job's MOUNT waits, SYSMAN's CONTAINER
  ATTACH typed at OPA0 satisfies it, and the job's log reads as VMS's.
  The script's REQUEST now submits the job itself and waits for its
  request (govax's requests reached OPA0 before SUBMIT's prompt, VMS's
  after it); README.md says so. `mnt191Masks` even out OPCOM's times and
  numbers, the job tables' names and quotas, a volume logical name's
  node, the systems' own volumes, the accounting figures, a prompt a
  broadcast came to, SYNCHRONIZE's NOSUCHENT, govax's REASON line, and
  the carriage returns. Case by case, the run found these, each fixed:
  - SHOW DEVICE names a disk with the node, `SIMVAX$DUA2:`, as MOUNTED
    does, `_SIMVAX$DUA2:` (`diskName`, `driveName`), and SHOW
    DEVICE/FULL is VMS 7.1's layout: the sentence wrapped at 80
    columns (`wrapSentence`), the rows in VMS's columns (`vmsRow`), the
    drive's geometry, the volume's rows (owner, protection, and extend
    quantity from its home block, rms's `Home`), XQP's cache rows as
    VMS's fixed figures, and the Volume Status. A process without SHARE
    sees DEVALLOC in place of the owner and protection row of another
    job's volume, the rest shown, as vol148's J06 showed in its second
    run. RD53s have VMS's 1020 cylinders (DISK-DEVICES.md corrected).
  - A starting drive, D?? units 0 to 7, is found by its name wherever a
    device is looked up (corevms's `FindDrive`: $GETDVI, SHOW DEVICE),
    an empty RX50 until something is attached (A01, A02); F$GETDVI's
    NOSUCHDEV has its segment line, as IVDEVNAM's.
  - MOUNT's kinds are refused with MOUNT's NOSYSNAM and NOGRPNAM, as
    VMS's (D05, D06), and its NOPRIV says VMS's text.
  - The accounting's "Mounted volumes" counts the job's mounts (H03,
    H04).
  - REPLY's operator functions leave $STATUS SS$_NORMAL (G01).
  - STOP/QUEUE/ENTRY (and DELETE/ENTRY) of a job running an image, or a
    command that stands for one (MOUNT waiting for an operator), ends
    the image as $FORCEX does and lets the job go on (H02, H07): MOUNT
    says `%JBC-F-JOBABORT, job aborted during execution` and OPRQSTCAN,
    $STATUS is %X00048084, the procedure (SET NOON) goes on to its
    EXIT, the job ends with its own status, and its log has no logout
    report. A job at its DCL is deleted as before (bat98's case 178).
    corevms's `settleJobs` asks the machine's `StopImage` hook
    (dclshell's `StopJobImage`): a waiting command is ended through
    dclcmd's `Context.ForcedExit` (not $FORCEX's AST, which the
    process's DCL would take), an image by `ForceExit`.
    `TestMNT191StopJob` is H07's stop alone.

  Tests changed for the device names and layout: cmd/govax's
  TestRun_systemVolume and TestRun_attach (any node, the host's there),
  console's device, mount, RAM disk, default-volume, and system-volume
  tests, multitest's mount tests (NOSYSNAM, NOGRPNAM, the /FULL rows),
  and the vol148 and mu151 oracles' node masks. `mnt191Pending` holds
  O01, O02, Q02, and Q03 for subtasks 16 and 17; `mnt191Differences`
  holds H07, whose VMS OPCOM repeated the request during the first
  SYNCHRONIZE, as it didn't in H02 on the same timeline. For
  DEVIATIONS.md (subtask 19), unconfirmed or govax's own: a DISK$ name's
  equivalence has no node (RMS takes none in a device name); a
  SYNCHRONIZE of a job already gone keeps Phase 98's end (VMS said
  NOSUCHENT); when OPCOM repeats a request (H07); an empty drive's type,
  RX50; the cache rows' fixed figures; SHOW DEVICE D lists a starting
  drive only once it has been named; a job table's quota isn't shown;
  VMS's CR LF CR lines compared without the CRs; OPCOM's word that a
  stopped job's request was canceled comes after the stopper's prompt
  (masked); and a stopped VAX image (only MOUNT's stop was probed) and
  a stopped job's logout without its report.

- Subtask 16: INITIALIZE of an attached container. `INITIALIZE device
  label` writes a new volume over the container attached to the drive,
  which keeps its size, through the attachment's own open file (rms's
  `InitializeAttached`; ods2's `volume.Initialize` clears the fixed
  structures itself, so the old volume's blocks there don't survive),
  owned by the caller's UIC, VMS's default /OWNER_UIC; it says nothing
  and leaves SS$_NORMAL (Q03). A missing label is asked for, `_Label: `.
  The refusals, in order: IVDEVNAM and NOSUCHDEV, as before; a volume
  mounted, SYSTEM-F-DEVMOUNT (Q01); an empty drive, `%INIT-F-MEDOFL`
  (%X107501A4, Q02); another's volume without VOLPRO,
  `%INIT-F-NOVOLPRO` (%X107528AC, O01's line; the DCL Dictionary's rule:
  a blank disk, or a volume the caller's UIC or [0,0] owns, needs
  nothing; corevms's rule INITIALIZE); a write-locked drive,
  `%INIT-F-WRITLCK` (unconfirmed). INIT's statuses are VMS's numbers,
  facility 117 (`vmserrors/codes_init.go`, `INITFacility`), the message
  shown and STS$M_INHIB_MSG set, as MOUNT's. HELP INITIALIZE and the
  guide's INITIALIZE section describe it (no longer "isn't carried
  out"). Tests: dclcmd's TestInitializeDevice (Q01 to Q03, a size kept,
  NOSUCHDEV, a write-locked drive) and TestInitializeDeviceOwner
  (NOVOLPRO, a volume [0,0] or the caller owns, a blank disk, VOLPRO);
  console's HELP test; the oracle, Q02 and Q03 off its pending list.
  Unconfirmed, for DEVIATIONS.md: MEDOFL is asked before the volume's
  ownership (VMS's order for an unprivileged user and an empty drive
  wasn't probed), WRITLCK's message, and a label over 12 characters
  (ods2's refusal, `%DCL-E-INITFAIL`).

- Subtask 17: device protection. A disk drive's profile (corevms's
  `deviceProfiles`, system-wide, VMS's default until changed) is now
  used. MOUNT's new mounts (private, /SHARE's first, /GROUP, /SYSTEM,
  /OVERRIDE=IDENTIFICATION, /CONTAINER) ask for read or control access
  to the drive (corevms's `MayUseDevice`, `security.Check` over the
  profile with its ACL), else `%MOUNT-F-NOPRIV` (%X10720024, O01),
  after NOSYSNAM, NOGRPNAM, DEVALLOC, and DEVMOUNT and before MEDOFL;
  with /CONTAINER, after OPER and before the container is put in the
  drive, so a refused mount tells the operators nothing. A /SHARE that
  joins a volume isn't checked, and a RAM disk (MDAn, the user's own)
  isn't either. INITIALIZE asks after NOVOLPRO, `%INIT-F-NOPRIV`
  (%X10750024). SET SECURITY/CLASS=DEVICE (/PROTECTION in a device's
  letters, RWPL; /OWNER; /ACL with /AFTER, /REPLACE, /DELETE, the ACE
  words READ, WRITE, PHYSICAL, LOGICAL, CONTROL; /DEFAULT; /LOG) and
  SHOW SECURITY/CLASS=DEVICE (`dclcmd/devicesecurity.go`, as the QUEUE
  class's) read and change it: showing needs read or control access,
  changing control, and the owner follows $SET_SECURITY's rule; a
  refusal is `%SYSTEM-F-NOPRIV` alone. SHOW DEVICE/FULL's Owner UIC and
  Dev Prot are the profile's. `security.ParseProtectionLetters` parses
  a code in any class's letters (`DeviceLetters`, `DeviceAccessNames`).
  Asking for a drive's profile no longer makes the drive (`FindDrive`
  made an empty RX50 record, and a container attached afterwards then
  kept that type: TestEmptyDrive caught it); a starting drive's profile
  is kept by its name. Tests: dclcmd's TestDeviceSecurity (O02's
  layout, W:RWPL, /OWNER and /ACL, SHOW DEVICE/FULL, /DEFAULT/LOG, a
  file's letter refused, NOSUCHDEV, an unmade drive's type kept),
  multitest's TestDeviceProtection191 (ALICE refused MOUNT, /SHARE,
  INITIALIZE, SHOW, and SET, then allowed once SYSTEM gives the world
  RWPL on one drive and her an ACE on the other, still unable to change
  the profile); the assist and override tests, which mount as ALICE,
  first open their drives as O02 did (`openDrives`); the oracle, O01 and
  O02 off its pending list, which is now empty. Unconfirmed, for
  DEVIATIONS.md: MOUNT's NOPRIV ahead of MEDOFL, INITIALIZE's NOPRIV
  after NOVOLPRO, SHOW SECURITY's refusal without read access (VMS's
  TESTER wasn't asked), a device letter's syntax error, and the RAM disk
  exemption (govax's own: a user's RAM disk is hers).

- Subtask 18: the security review. The audit ("The security audit: the
  lockdown holds") re-walked against the code, item by item:
  - The two crossings hold (`dclcmd/containers.go`'s AttachContainer):
    OPER first (`mayOperate`), then with a list only a listed name,
    the lock not asked (Question 2), and without one the host gate
    (`HostCommandAllowed`). `Trusted` is set only by the command line's
    and the configuration's containers (cmd/govax).
  - The list fails closed (`containerlist.Load`: unreadable, not an
    object, a name twice in any case, an unknown entry, group or world
    writable), the operators told (`ContainerNotice`). It lives in the
    root, which the start's check repairs (S1-11); the containers it
    lists are reported with the mounted ones (`listedContainers`).
  - What a name reaches: `rms.openAttachment` stats the path, refuses
    anything but a regular file, opens it with O_NONBLOCK (a FIFO
    swapped in after the stat can't block govax), and checks the open
    file again, by identity. One file under two names is refused by
    identity (InUseError). MOUNT uses the attachment's open file.
  - What is shown: CONTAINER SHOW gives a listed container's name and a
    path only where the host gate allows; OPCOM's messages the name or
    the file's base name.
  - Found and fixed: a MOUNT/CONTAINER's attach (a mount's own, gone at
    its dismount) left no record, though it reaches a host file. It is
    now a record in the operator log alone, with the user, the drive,
    and the host file (`corevms.ContainerMounted`): the terminals hear
    nothing, as they hear nothing of VMS's mounts. The dismount that
    ends it isn't recorded (rms ends it, below OPCOM).
  - Device protection (subtask 17) comes after OPER and the host, before
    the container is put in the drive, so a refused MOUNT/CONTAINER
    leaves the drive empty and tells the operators nothing.

  Tests (multitest's `containersec191_test.go`, every user at a remote
  line): TestContainerSecurity191Locked (the lock on, no list: SYSTEM
  with every privilege refused a path by SYSMAN and MOUNT/CONTAINER,
  CAROL with OPER too, and SYSTEM's batch job, its log read; the console
  attaches); TestContainerSecurity191Open (the lock off: SYSTEM attaches,
  CAROL without SYSPRV refused the host, DAVE with SYSPRV and no OPER
  NOOPER, ALICE NOOPER, a refused mount leaves the drive empty; the
  operator log's records of SYSMAN's attach and a mount's);
  TestContainerSecurity191List (the lock on, a list: CAROL attaches a
  listed name, refused a path and an unlisted name, one file under two
  names, a FIFO, and /dev/null; ALICE NOOPER; MOUNT/CONTAINER of a
  listed name refused by the drive's protection with the drive left
  empty; CONTAINER SHOW/FULL gives the name and no path; a file renamed
  over the attached one's path isn't the one mounted);
  TestContainerSecurity191BadList (not JSON, a name twice, mode 0666:
  every name and a path refused BADLIST, the operator told). SECURITY.md:
  section 1.3 (the list as the one way through the lock, and what a
  container may be), 2.3 (OPER's row; a drive's protection), 3.2
  (`containers.json`'s row), 4.1 (the list's row), 4.3 (the list and
  its containers checked at the start), and 6 (step 2: a list for
  operators).

- Subtask 19: the documents. USERS-GUIDE.md: the Containers section
  rewritten (MOUNT/CONTAINER with a label; a new "Containers in drives":
  SYSMAN's CONTAINER commands, static and dynamic containers, OPER,
  the two ways a container is named, `containers.json`'s form and its
  failing closed, regular files only, `--attach`); MOUNT and DISMOUNT
  (the format with the label, logical name, /ASSIST, /OVERRIDE, and
  /CONTAINER; the label check with VMS's INCVOLLABEL; an empty drive,
  MEDOFL, and the operator-assisted mount, the single-user rule; who
  may mount, the drive's protection; DISMOUNT and /UNLOAD; a join's
  label only); the command line's `--attach` and `--attach-nowrite` rows
  and the start's step 2; the host gate's paragraphs (a listed name
  isn't a host path); Devices (eight drives a controller has, SHOW
  DEVICE/FULL's owner and protection from the profile); SET SECURITY's
  DEVICE class with VMS's default and an example, and SHOW SECURITY's.
  Every MOUNTED message and SHOW DEVICES row of an example now names
  the node (`_GOVAX$DUA1:`, `GOVAX$MDA0:`), as subtask 15 made govax
  name a disk; the new examples were run at govax (HOME a scratch
  directory, `vax.node.name` GOVAX). HELP: SET SECURITY's and SHOW
  SECURITY's /CLASS=DEVICE, SYSMAN's CONTAINER commands and an example,
  GOVAX's new Containers topic; SYSMANHELP's CONTAINER says the log
  records a MOUNT/CONTAINER's host file (HELP MOUNT, DISMOUNT, and
  INITIALIZE were their subtasks'). VAX-VMS-INTERNALS.md: 3.6's mount
  table holds the drives' containers; 8's drives (empty drives, the
  first mount's RCT and size); 9.2's "Containers in drives" (standing
  and a mount's own attachments, the open file, identity, the one place
  that decides, OPCOM) and MOUNT's label, MEDOFL, /ASSIST, and the
  drive's protection. SCRIPTING.md's exchange was subtask 13's.
  DEVIATIONS.md: msg157's MOUNT item marked resolved where written, and
  a Phase 191 entry listing the deviations the log set aside (the
  single-user rule, the request's repetition and words, a stopped job,
  empty drives, names and fixed rows, MOUNT's and INITIALIZE's order of
  checks, device protection's reach, the audit's dismount). CLAUDE.md:
  the phase in the overview, device security among the candidates, and
  rms's attachments and `containerlist` in the map. RELEASE.md, the
  v1.2 notes, is left for the next release's notes.

- Subtask 20: the author's hands-on check passed (the checklist that
  was here: the console's attach and mount, a remote operator with and
  without `containers.json`, an assisted mount answered from another
  terminal, a VMS procedure run unchanged).
- Subtask 21: the close-out. PLAN.md's index row and summary; CLAUDE.md;
  this section, the follow-up list; `build -i`.

### 2026-12-21

- At the author's request (a side task during Phase 201): a container
  goes only in its own kind of drive, so that a mistake can't write a
  tape's labels over a disk's home block, or a volume over a reel.
  `internal/containerkind`, a leaf, identifies a file from its first
  bytes: a disk by "DECFILE11" in the format field of a home block in
  block 1, or a raw CD-ROM's sync, and a tape by a record first and
  well-formed objects after it, 16 of them or to the end of the medium.
  What shows neither (an empty file, a container of zeros, raw data) is
  unknown and let through, since nothing in it is lost to a write.
  `containers.json` takes `"class": "disk"` or `"tape"`, any case,
  anything else refusing the list (it fails closed); the class counts
  for a container attached by name and, through `List.EntryOf`, for the
  same file attached by its path (`--attach`, `--mount`, ATTACH REEL).
  rms's `Attach` refuses with a `*WrongKindError` (`checkKind`, before
  NOTBLOCKS, so a reel in a disk drive is told as a reel), which is
  `-SYSMAN-E-ISTAPE` or `ISDISK` (`%MOUNT-F-` from MOUNT/CONTAINER and
  the command line), the reason on the line below. rms's own raw CD
  check became `containerkind.IsRawCD`. Tests: containerkind's on VMS's
  reels and a fresh volume, containerlist's classes, and SYSMAN's
  `TestContainerKinds` and `TestContainerClass`. HELP (SYSMAN's
  CONTAINER, MOUNT's /CONTAINER, GOVAX), USERS-GUIDE.md, and
  VAX-VMS-INTERNALS.md describe it.

## Where things stand

Phase 191 done 2026-12-17: every subtask, with the author's hands-on
check. The follow-ups:

- **Device security** beyond MOUNT and INITIALIZE (PLAN.md's candidate
  phase): ALLOCATE, `$ASSIGN`, and I/O asking the profile, the W, P, and
  L bits checked, each device class's default from a probe, profiles
  kept across a boot, alarms and audits.
- **`$MOUNT` and `$DISMOU`**, the system services (Decision 15).
  *(Taken up as Phase 193, planned 2026-12-18.)*
- **The unconfirmed rules** in DEVIATIONS.md's Phase 191 entry, for a
  probe round when one is worth it: when OPCOM repeats a request (H07),
  the order of MOUNT's and INITIALIZE's checks for an unprivileged user,
  SHOW SECURITY/CLASS=DEVICE refused, a stopped image other than
  MOUNT's.
- **A dismount's end of a mount's own attachment** in the operator log
  (rms ends it, below OPCOM).
- **RELEASE.md**: the next release's notes say that MOUNT's second
  parameter is a label, and that a drive's protection applies.
