# govax Release Notes

Releases are listed newest first.

---

# govax v1.3 — "STAR Burst"

Version 1.2 filled the sky with STARs: a timesharing VAX that users
reached over SSH. Version 1.3 sends them out in every direction. There
are lots of juicy new features, all of which are explainable. 

Users can now log in from a **web browser**, at a VT100 terminal
that is served from govax. They can log in at the **console**, which is
now a terminal like any other. And at any of those terminals they can
edit with **EDT**, VMS's own editor, in keypad mode, at whatever their
window size is set to.

Underneath, the system has grown toward the VMS that a system manager
knows. Containers go in disk drives as disk packs do, `$MOUNT` and
`$DISMOU` are system services, and SET VOLUME, disk quotas, and
ANALYZE/DISK_STRUCTURE look after the volumes. Every device has a
security profile, and the operator hears of security events as VMS
reports them. RUN creates detached processes. The run-time libraries are
shareable images in `SYS$SHARE`. Two security surveys examined the
multiuser system, and their fixes are in this release.

For developers, **terminal scripts** drive a govax terminal or a real VMS
system, and `govax probe` runs a probe of VMS as one command.

These notes describe what is new since v1.2. The planning documents in
`docs/planning/` record each piece in detail, and the user's manual,
`docs/USERS-GUIDE.md`, describes how to use it.

## The web terminal

Start a multiuser system with `--web` and a port, alone or beside
`--ssh`:

```text
$ govax --multiuser --ssh 2222 --web 8080
...
%GOVAX-I-LISTENING, listening for SSH logins at 127.0.0.1:2222
-GOVAX-I-HOSTKEY, host key SHA256:...
%GOVAX-I-LISTENING, listening for web logins at http://127.0.0.1:8080/
```

Open the address in a browser, press Return, and VMS's login dialog
appears. A good password logs you in at a terminal of your own, `TTW0:`,
`TTW1:`, and so on.

- **A VT100, written from scratch.** The terminal is a VT100 with the
  advanced video option, in plain JavaScript with no libraries and no
  build step. It has double-size lines, the VT100's character sets, VT52
  mode, a status bar, a settings panel that remembers your choices, and
  the bell. Its screen follows the size of the window, and a program
  that switches to 132 columns gets them.
- **The keypad.** The numeric keypad of a Mac or PC keyboard acts as the
  VT100's. For a keyboard without one, an on-screen keypad shows EDT's
  function names when a program puts the keypad in application mode.
- **Paste and copy.** A paste is typed at the terminal's pace, so a
  long one isn't lost.
- **VMS's login dialog** runs in govax, as VMS 7.1's runs at a terminal,
  with its timeouts, retries, and break-in rules. The web and SSH
  listeners share one record of failed logins.
- **HTTPS.** On a loopback address the server speaks HTTP. On any other
  address it speaks HTTPS, with a certificate that govax makes and keeps
  in the system's root, or with your own. govax checks each request's
  origin and host name, limits the connections that haven't logged in
  yet, and can run behind a reverse proxy.
- **Reconnecting.** When a session ends, Return logs in again. A page
  that you leave closes its connection.

The web terminal was tested in Chrome and Safari, in a real browser
driven by govax's own test harness. The EDT probes and the terminal
script corpus all pass through it.

## A multiuser system, grown up

### Logging in at the console

The console of a multiuser system is now a terminal like VMS's `OPA0:`.
No one is logged in when the system starts, unless you name an account
with `--user`. Press Return at the console for VMS's login dialog. Users
log in and out there in turn, and the system runs on between them:

```text

Username: SMITH
Password:
	Welcome to GOVAX 1.3-1782 Emulating OpenVMS 7.1
$ LOGOUT
  SMITH        logged out at 19-DEC-2026 15:24:10.07

Username:
```

The console follows VMS's rules. An account with no password logs in
there without one, as SYSTEM does on a fresh system. SYSTEM can always log
in at the console, even when its account is disabled or someone's
guesses over the network have put it in break-in evasion.

To shut the system down, use SYSMAN's `SHUTDOWN NODE`. It warns every
user on a shrinking schedule, as VMS's does:

```text
$ MCR SYSMAN SHUTDOWN NODE/MINUTES_TO_SHUTDOWN=10/REASON="New disks"
```

### Starting a system

- **One scheme for the options.** `--multiuser` is now a switch.
  `--ssh [address:]port` and `--web [address:]port` start the
  listeners. A profile's `vax.multiuser.ssh` and `vax.multiuser.web`
  keys can supply them, and `vax.multiuser.default` starts a multiuser
  system with no option at all, so `govax --profile server` can start a
  headless server by itself.
- **Each profile is a system of its own.** A profile's host files (its
  system disk, authorization file, queue file, SSH host key, and prompt
  histories) are in its own root directory, `~/.govax/PROFILE_root` by
  default, or the directory that `vax.root` names. A new profile is a
  safe system to experiment on, and `govax config remove` deletes its
  root with it.
- **The node name.** `vax.node.name` gives the system a node name of its
  own. Without it, the node is the host's short name. The name appears
  in SHOW SYSTEM, in `$GETSYI`, in operator messages, and in full device
  names such as `_VAXA$DUA0:`.
- **A faster start.** govax no longer refreshes the system disk at every
  start when nothing can have changed it. A one-shot command such as
  `govax 'SHOW TIME'` takes about 24 ms, down from about 74 ms.

### Security

- **The host is closed to remote users.** While `vax.multiuser.host` is
  false, its default, a process that a remote login started can't reach
  the host at all, whatever its privileges: no host files, host images,
  container files, `EDIT/HOST`, or `SPAWN/HOST`. Batch jobs and detached
  processes inherit where their creator came from.
- **Device security.** Every device has an owner, a protection, and an
  ACL, taken from its class's template, as on VMS. `$ASSIGN`, `$ALLOC`,
  ALLOCATE, `$QIO`, and RMS ask the device's profile. A user owns their
  terminal while they are logged in. Other users can't open a printer,
  `OPA0:`, or another user's terminal until the operator allows it with
  `SET SECURITY/CLASS=DEVICE`.
- **Security alarms.** `SET AUDIT` and `SHOW AUDIT` choose the alarms
  that reach the operators' terminals enabled for SECURITY: device
  access, mailboxes, volume mounts, break-ins, and failed logins, in VMS
  7.1's form.
- **Failed logins.** A login tells you how many failed attempts there
  were on your account since the last one, as VMS does.
  `SHOW INTRUSION` lists the break-in database, and `DELETE/INTRUSION_RECORD`
  clears an entry.
- **Two security surveys.** Survey 1 examined the external threats to a
  multiuser system; Survey 2 examined the sizes, counts, and links in
  every binary format govax reads. Their fixes are in this release.
  Among them: VAX code in user mode can no longer reach govax's console
  functions; a multiuser system refuses to run as root; govax's host
  files are readable only by their owner; and a damaged object, library,
  image, save set, or volume is refused rather than trusted.
  `docs/SECURITY.md` is a new guide to running govax safely, with the
  surveys as appendices.

## EDT

`EDIT/EDT` runs an emulation of VMS's EDT editor, and a bare `EDIT` now
runs EDT too. It works at any terminal: the console, SSH, or a browser.

- **Line mode**, with the commands of VMS's EDT: TYPE, INSERT,
  SUBSTITUTE, COPY, MOVE, FILL, buffers, ranges in every form, WRITE,
  INCLUDE, and every SET and SHOW.
- **Keypad mode** at a VT100, with GOLD, repeat counts, DEFINE KEY,
  Ctrl/K, and the keypad diagram that HELP shows. The screen is the
  size of your terminal or window.
- **Nokeypad mode** and hardcopy change mode, for terminals without a
  screen.
- **Startup files and macros**, from `EDTINI.EDT` in your default
  directory or the file that the logical name `EDTINI` names.
- **A journal** of each session, so `EDIT/EDT/RECOVER` restores an edit
  lost to a dropped connection.
- **HELP**, with VMS's topics.

Each piece was checked against VMS 7.1's EDT by a probe. The milestone
session, a FORTRAN program edited in keypad and in line mode, matched
VMS in all 66 of its screens. Chapter 13 of the user's manual is a
guide to EDT. `vax.editor.default` set to `HOST` brings back your host
editor for a bare EDIT.

## Disks and volumes

- **Containers in drives.** A container is to govax what a disk pack is
  to a VAX. Put one in a drive with SYSMAN's `CONTAINER ATTACH`, or
  with `--attach DEV=FILE` on the command line, and MOUNT it with VMS's
  parameters: the device, the volume's label, and a logical name. MOUNT
  checks the label. A drive with nothing in it is empty, and
  MOUNT with `/ASSIST` asks the operator through OPCOM to load it, as VMS
  does. `MOUNT/CONTAINER` attaches a container for one mount. A
  `containers.json` file in the root can list the containers that users
  may attach.
- **`$MOUNT` and `$DISMOU`** are now system services, in MOUNTSHR.EXE
  and DISMNTSHR.EXE, with VMS's transfer vectors, item codes, and
  flags. MOUNT and DISMOUNT are PL/I programs that call them, so your
  own programs can mount volumes as they do. `DISMOUNT` refuses a
  volume with files open, and `/OVERRIDE=CHECKS` marks it for dismount
  when its last file closes.
- **SET VOLUME** changes a mounted volume with every qualifier that VMS
  7.1 accepts: the label, owner, protection, default file protection,
  retention, extension, erase on delete, and more. The changes are
  written in every copy of the home block. `SET SECURITY/CLASS=VOLUME`
  changes the volume's owner, protection, and ACL. A volume's protection
  is now checked before every file's, retention dates are kept, and
  `DELETE/ERASE` erases.
- **Disk quotas.** MOUNT turns on a volume's quotas from its
  `QUOTA.SYS`, in VMS's format. Every allocation is charged as VMS 7.1
  charges it. SYSMAN's `DISKQUOTA` commands and the DISKQUOTA utility
  manage the quota file, `SHOW QUOTA` reports your use, and programs
  have the quota functions of `IO$_ACPCONTROL`. VMS 7.1 accepted a
  quota file that govax made as its own.
- **ANALYZE/DISK_STRUCTURE** checks an ODS-2 volume as VMS 7.1 does,
  with its messages in its order, and `/REPAIR` repairs it. Volumes
  damaged on purpose and repaired by govax matched the same volumes
  repaired by VMS, block for block. The host command
  `govax analyze --disk-structure [--repair] CONTAINER` checks a volume
  that isn't mounted, such as the system disk after a crash.
- **Files that other processes use.** LIBRARY now waits, as VMS's does,
  for a library that another user is updating, so neither update is
  lost. TYPE, COPY, LINK, and the other commands that read or write a
  whole file share it by RMS's rules, and report `RMS-E-FLK` when another
  process has it.

## Processes and programs

- **RUN (Process).** Any of the process qualifiers makes RUN create a
  process: a subprocess, or with `/DETACHED` a detached process that
  outlives its creator. Every qualifier works, including the quotas,
  privileges, and status flags. `RUN/DETACHED SYS$SYSTEM:LOGINOUT` runs
  a command procedure as its own job. `/DELAY`, `/SCHEDULE`, and
  `/INTERVAL` schedule an image, and the new `CANCEL` command cancels
  it. `SHOW PROCESS/SUBPROCESSES` is new.
- **The run-time libraries are images.** LIBRTL, LIBRTL2, MTHRTL,
  LBRSHR, SECURESHR, DECC$SHR, CMA$TIS_SHR, and the others are now
  shareable images in `SYS$SHARE`, with VMS 7.3's transfer vectors. An
  image linked on VMS runs against them, and an image linked on govax
  names them as VMS's LINK would. A condition that a library routine
  raises is reported in the library, as VMS reports it. Their MACRO-32
  sources are in `SYS$SOURCES`, with build procedures.
- **LIB$ is nearly complete.** Of the 322 entries in VMS's LIBRTL and
  LIBRTL2, govax now has all but 15. New ones include the balanced
  binary trees, `LIB$FIND_IMAGE_SYMBOL`, `LIB$GETQUI`, `LIB$SIM_TRAP`,
  `LIB$DECODE_FAULT`, and `LIB$GET_HOSTNAME`.
- **HFSRTL**, a library unique to govax, gives a properly privileged
  VAX program the host's files: twenty `HFS$` routines that open, read,
  write, and search host files, with definitions for MACRO, FORTRAN,
  and PL/I.
- **Commands as VAX programs.** TYPE, MOUNT, and DISMOUNT are now PL/I
  programs, compiled and linked by govax, over shareable images. Their
  sources are on the system disk, as examples of commands that you can
  write yourself.
- **WHAT** is a utility, written in PL/I, that shows what each user is
  running. A system manager can install it from `SYS$EXAMPLES`. While
  govax carries out a command in Go that VMS runs as an image, Ctrl/T
  and `F$GETJPI` name the image that VMS would run. This also demonstrates
  using INSTALL to grant trusted programs privileges beyond a process's
  own privileges.
- **Terminal reads.** `READ/TIME_OUT` limits a read of the terminal. A
  program's RMS `$GET` of a terminal accepts every RAB option, including
  the time limit and the terminator. `$QIO` accepts item-list reads, and
  read-verify fields format the input as the user types it.
- **I/O counts.** A process's buffered and direct I/O counts, which
  Ctrl/T, SHOW SYSTEM, and LOGOUT report, are now kept as VMS keeps
  them, starting with the terminal.

## Terminal scripts and probes

A terminal script types at a terminal, waits for what it expects,
checks the screen, and captures every byte. govax has a VT100 screen
model to check against, so a script can test a full-screen program
such as EDT.

- `govax --script FILE` runs a script at govax's console.
- `govax script` runs a script against a host program, such as a simh
  VAX running real VMS. `govax script --check` checks a script without
  running it.
- The script language has cases, setup and recovery blocks, procedures,
  loops, and includes, and a built-in library for DCL, EDT, and VMS's
  login dialog.
- A *connection* file says once how to reach a VMS system and leave it,
  so a script says only what it does there. A script never holds a
  password: govax asks for it when the run starts, and keeps it
  encrypted in memory.
- `govax probe DIR` runs a probe of VMS as one command: it sends the
  probe's files, runs its scripts, fetches its results, and keeps its
  capture.

`docs/SCRIPTING.md` is a complete guide, with a tutorial.

## Other new features

- **Messages read as VMS's do.** Every command reports a file that it
  can't use with its facility's OPENIN, OPENOUT, or SEARCHFAIL message
  and RMS's reason, as on VMS. govax's own messages are in one facility,
  `GOVAX`, and no message shows Go's error text unless you set
  `vax.messages.cause`.
- **`DIRECTORY/GRAND_TOTAL`**, and `/TOTAL` with `/SIZE` or `/FULL`, as
  on VMS.
- **Build versions.** Each image and library that govax supplies names
  the govax build that made it, as an image that you link does.
- **A smaller executable.** Release builds are stripped and compress
  their embedded files: 30.1 MB on macOS, down from 48.7 MB.
- **The MACRO-32 manual.** `docs/MACRO32-MANUAL.md` is a new manual for
  the MACRO command, the language, macros and macro libraries, and LINK
  and LIBRARY as a MACRO programmer uses them.

## Changes that might affect you

- **`--multiuser` is a switch.** `--multiuser PORT` and `--webserver`
  are refused, with a message that names what replaced them. The keys
  `vax.multiuser.port`, `vax.multiuser.address`, `vax.web.port`, and
  `vax.web.address` are retired. A profile that still has one is warned
  at each start, and told which keys to set instead.
- **Your files have moved.** The first start of the default profile
  moves the files that govax kept in `~/.govax` into
  `~/.govax/default_root`.
- **No one is logged in at a multiuser console at startup.** Use
  `--user` to log in an account at once, or press Return to log in.
- **LOGOUT at a multiuser console no longer shuts the system down.** It
  ends your session, and the console waits for the next login. Use
  `SHUTDOWN NODE`, or set `vax.console.logout.shutdown` to true for the
  old behavior.
- **Remote users can't reach the host**, even with SYSPRV, unless you set
  `vax.multiuser.host` to true.
- **A multiuser system won't run as root.**
- **A bare `EDIT` runs EDT.** By default, `EDIT` runs the EDT editor. You
  can view or set this using the SHOW EDITOR and SET EDITOR commands. Or
  set the configuration key `vax.editor.default` to `HOST` for
  your host editor.
- **MOUNT's second parameter is the volume's label.** To mount a
  container file, use `MOUNT/CONTAINER="file.dsk" DUA1`, or attach it
  first. The old form is refused with a message that names the new
  one.
- **Device names include the node**, as `_VAXA$DUA0:`.
- **govax's messages** use the facility `GOVAX` instead of `VAX`, and
  many message texts have been changed to match VMS's. Check procedures
  that test for particular messages by text value.
- **Unprivileged users** are refused printers, `OPA0:`, and other
  users' terminals until the operator opens them.

## Fidelity and testing

As before, each new subsystem was checked against real VMS 7.1 under
SIMH, and the test suite replays those runs. This release's probes were
the first written as terminal scripts and run with `govax probe`. The web
terminal's VT100 is checked against govax's VT100 screen model over every
capture in the test data and thousands of random streams, and the two
agree on every screen, every hidden state, and every key. The web
terminal itself is tested in real browsers.

The project remains clean room. govax contains no DIGITAL, Compaq, HP,
or VSI code or files, and needs none to run. The unused console ROM
image that the tree carried from eVAX is gone.

## Known limitations

govax still doesn't boot VMS or emulate disk controllers or terminal
hardware. Users log in at the console, over SSH, or from a browser, not
through terminal lines or DECnet. VAX programs have no network to use,
and there are no clusters. The languages that you can build with are
MACRO-32, FORTRAN, and PL/I. govax keeps no security audit journal, so
`SET AUDIT/AUDIT` is recorded but does nothing.

## Where to read more

- `README.md`: installation, a first program, and the two modes.
- `docs/USERS-GUIDE.md`: the user's manual, including "Running a
  multiuser system", the web server, and chapter 13, "The EDT editor".
- `docs/SECURITY.md`: running govax safely, and the security surveys.
- `docs/SCRIPTING.md`: terminal scripts and probes.
- `docs/MACRO32-MANUAL.md`, `docs/PLI-MANUAL.md`, and
  `docs/FORTRAN-MANUAL.md`: the language manuals.
- `docs/PLI-INTERNALS.md` and `docs/FORTRAN-INTERNALS.md`: tours of the
  compilers and their run-time libraries.
- `docs/VAX-VMS-INTERNALS.md`: how govax implements a VAX and presents
  VMS to a program, now including logins from a browser and at the
  console.
- `docs/planning/PLAN.md`: the phase-by-phase history.

---

# govax v1.2 — "My God. It's full of STARs"

Version 1.1 put one STAR on your desk: a VAX that ran VMS for one person
at one terminal. Version 1.2 fills the sky. govax is now a **timesharing
system**. Start it with `--multiuser`, and other people log in with any
SSH client, each to a VMS account of their own. Each user has a process
and a terminal, and all of their programs run at once. The terminal that
you started govax at becomes the operator console, and you have the
operator tools that you remember from VMS.

This release also adds a second compiler, **VAX-11 PL/I**, and a long
list of smaller features: new DCL commands, the file selection
qualifiers, FORTRAN `CONVERT=`, SUMSLP, and the CLI$ routines with
`SET COMMAND`.

These notes describe what is new since v1.1. The planning documents in
`docs/planning/` record each piece in detail, and the user's manual,
`docs/USERS-GUIDE.md`, describes how to use it.

## A multiuser system

### Starting the system

Start govax with `--multiuser`, and `--ssh` with a TCP port:

```text
$ govax --multiuser --ssh 2222
...
%GOVAX-I-LISTENING, listening for SSH logins at 127.0.0.1:2222
-GOVAX-I-HOSTKEY, host key SHA256:ITB5tl8Q72izaUdUhALdRyeg3XRQmF5dAqF/dDuB6M8
%GOVAX-W-NOREMOTE, no remote logins are permitted until remote accounts have passwords
	Welcome to GOVAX 1.2-1440 Emulating OpenVMS 7.1
$
```

The terminal window is now the system console, `OPA0:`, and you are
logged in there as SYSTEM. Give SYSTEM a password with `SET PASSWORD`,
create accounts with `@SYS$MANAGER:ADDUSER` or `AUTHORIZE`, and your
users can connect:

```text
alice@laptop % ssh -p 2222 smith@vaxhost
```

Without `--multiuser`, govax is the single-user system that it was in
v1.1. The section "Running a multiuser system" in the user's manual walks
an administrator through setting up a system and running it, in ten
steps.

### Users and their processes

- **Interactive processes.** Each login receives an interactive process,
  created as the VMS job controller and LOGINOUT create one, with a
  terminal of its own (`TTA0:`, `TTA1:`, and so on). The login runs the
  welcome message, the last-login lines, and the login procedures.
- **Fair scheduling.** All users' programs run under the VMS scheduling
  rules. A user who is typing receives a response promptly while other
  users compute. A long DCL command, such as a large COPY or a compile,
  yields the CPU so that it doesn't stop the other sessions. Under a test
  load of eight SSH users, four of them computing, the median response
  time of a short command was under 1 ms.
- **A terminal driver.** govax is now the terminal driver for every
  terminal. The line editing, recall, type-ahead, Ctrl/S and Ctrl/Q,
  Ctrl/O, and broadcast messages that break through a line being typed
  all behave as the VMS 7.1 driver does.
- **Logout and hang-up.** `LOGOUT` ends a session. A connection that
  drops deletes its session, as a hang-up does on VMS.
- **No console.** `--headless` runs a system with no console at all. Its
  log goes to standard output, and a signal shuts it down.

### Tools for the operator

The operator console has the commands that a VMS operator uses:

- `SHOW USERS` and `SHOW SYSTEM`, to see who is logged in and what is
  running.
- `REPLY`, `REPLY/ALL`, and `REQUEST`, with OPCOM, numbered requests, and
  the operator log file, `SYS$MANAGER:OPERATOR.LOG`.
- `SET LOGINS/INTERACTIVE`, to limit the number of users.
- `STOP/ID`, to end a process.
- `LOGOUT` at the console, which asks for confirmation, warns every
  user, ends the batch jobs, runs `SYS$MANAGER:SYSHUTDWN.COM`, and shuts
  the system down.

Users have `SET BROADCAST`, `SHOW BROADCAST`, `SHOW TERMINAL`,
`SET PROCESS/NAME`, and the Ctrl/T status line.

### Security

- **SSH logins** are checked against the authorization file. Passwords
  are hashed with Argon2id. A failed login takes the same time whether
  or not the account exists, so a client can't use it to discover
  account names. Break-in evasion follows the rules in the VMS *Guide to
  System Security*, and break-in attempts are reported to the operator
  as security alarms.
- **The host key** is an Ed25519 key that govax generates the first time
  it starts a multiuser system. Its fingerprint is displayed at every
  start.
- **Password and account expiration** follow the VMS rules. AUTHORIZE
  accepts `/PWDLIFETIME`, `/PWDMINIMUM`, `/PWDEXPIRED`, and
  `/EXPIRATION`. `SET PASSWORD` enforces the minimum length and refuses
  a password from the account's history. A login warns you when your
  password is about to expire, and requires you to change it when it has
  expired.
- **Operator-only commands.** Commands that operate on the emulated
  machine or the host, such as `SET DEBUG` and `SET RADIX`, are reserved
  for the operator. On a multiuser system, access to host files and host
  programs, including `EDIT` and `SPAWN/HOST`, always requires the
  SYSPRV privilege. `SPAWN/HOST` works only at the console. `EDIT` runs
  your editor at your own terminal, even over SSH.

### Devices and volumes among users

Each mounted volume now has an owner, as on VMS. `MOUNT` accepts
`/SYSTEM`, `/GROUP`, and `/SHARE`. On a multiuser system, a volume that
you mount without them is private to your job, and it is dismounted
when you log out. `ALLOCATE` and `DEALLOCATE` are new, and an ordinary
user can create RAM disks within a limit that the configuration sets.

### Debugging side by side

Every process now has a VMS debugger of its own. Several users can debug
their programs at the same time, each at a `DBG>` prompt, while the
other processes continue to run. A breakpoint in a shareable image stops
only the process that set it. The debugger reads and writes memory in
user mode, so it can't reach system space.

The machine debugger, which stops the whole machine and works in kernel
mode, is now a separate command, `SYSDEBUG` (or `DEBUG/SYSTEM`), and it
requires the CMKRNL privilege.

## PL/I

govax has a second compiler. The `PLI` command compiles DIGITAL's
**VAX-11 PL/I**, the ANSI General-Purpose Subset with DIGITAL's
extensions, as described in the 1983 *Programming in VAX-11 PL/I* and the
*VAX-11 PL/I User's Guide*. The compiler supports:

- The preprocessor: `%REPLACE`, `%INCLUDE` from files and text
  libraries, `%IF`, `%DO`, preprocessor procedures, and `/VARIANT`.
- FIXED BINARY and FIXED DECIMAL of any precision and scale, and FLOAT in
  the F, D, G, and H formats.
- CHARACTER and BIT strings, VARYING strings, and PICTURE data.
- Every DO form, SELECT, nested procedures and begin blocks, recursion,
  ENTRY statements, and LABEL and ENTRY values.
- BASED, CONTROLLED, DEFINED, and AREA storage, with ALLOCATE and FREE.
- ON-units for every condition, SIGNAL, REVERT, and non-local GOTO.
- Stream I/O (LIST, EDIT, and DATA) and record I/O on sequential,
  relative, and indexed files.
- Calls to and from MACRO-32, FORTRAN, and the VMS system services and
  run-time libraries.

govax also accepts several IBM PL/I features as extensions, among them
COMPLEX data, GET and PUT DATA, ITERATE, compound assignment, and array
expressions. Chapter 19 of the PL/I manual lists them.

As with FORTRAN, the compiler produces annotated MACRO-32, which govax
assembles directly into an object module. Use `/MACRO` to keep the MACRO
file and read it. The run-time library, PLIGRTL, is written in MACRO-32
and built by the govax MACRO assembler and linker. It also runs on a
real VAX. Every test program was compiled to MACRO-32 by govax, then
assembled, linked with PLIGRTL, and run on VMS 7.1 with the VMS MACRO
assembler and linker. Its output there was compared with its output on
govax.

The milestone program is **PCALC**, the FCALC calculator rewritten in
PL/I. It is on the system disk. Type `PCALC` at the prompt to try it.
`docs/PLI-MANUAL.md` is the user's manual, and `docs/PLI-INTERNALS.md` is
a guided tour of the compiler and its run-time library.

## Other new features

- **File selection qualifiers.** The file commands accept `/BEFORE`,
  `/SINCE`, `/CREATED`, `/MODIFIED`, `/BACKUP`, `/EXPIRED`, `/BY_OWNER`,
  `/EXCLUDE`, and `/CONFIRM`, as VMS does.
- **New DCL commands.** `SEARCH`, `APPEND`, `SET DIRECTORY`, `RECALL`,
  `SET PASSWORD`, `SHOW USERS`, `SHOW TERMINAL`, `ALLOCATE`,
  `DEALLOCATE`, `REPLY`, `REQUEST`, and `SET LOGINS`. COPY can now
  concatenate several input files into one output file.
- **SUMSLP.** `EDIT/SUM` applies SUMSLP update files, and
  `MACRO/UPDATE` assembles a source file with its updates applied. Their
  output matches that of VMS 7.1.
- **Commands of your own.** `SET COMMAND` adds verbs from a command
  definition (CLD) file, and a program can parse its own commands with
  the `CLI$` routines (`CLI$PRESENT`, `CLI$GET_VALUE`, `CLI$DCL_PARSE`,
  and `CLI$DISPATCH`). `SYS$SYSROOT:[SYSHLP.EXAMPLES.CLI]` holds LEDGER,
  a complete example written in PL/I.
- **FORTRAN `CONVERT=`.** OPEN accepts the `CONVERT=` keyword, so a
  FORTRAN program can read and write unformatted files of IEEE, IBM, and
  CRAY numbers. LIBRTL gains `CVT$CONVERT_FLOAT`, which matches VMS on
  every one of 1,321 test cases.
- **Process accounting.** A process is now charged only for the CPU time
  that the emulated machine spends running it. SHOW SYSTEM, `LOGOUT/FULL`,
  and `--stats` report the time accordingly.
- **The Windows console** now echoes and edits a line as macOS and Linux
  terminals do.
- **Printing.** govax has eight line printers, `LPA0:` to `LPA7:`, that
  print on the host through a command you configure (`lp` by default),
  and printer queues and generic queues with VMS's commands: `PRINT`,
  `INITIALIZE/QUEUE/ON=`, `DEFINE/FORM`, `SET PRINTER`, `SHOW PRINTER`,
  and the printing forms of `SHOW QUEUE`, `SET ENTRY`, `$SNDJBC`, and
  `$GETQUI`. The pages, with their flag, burst, and trailer pages, match
  what VMS 7.1 printed. A batch job's log is printed when it ends, and a
  program can spool a file when it closes it.

## Changes that might affect you

- **FORTRAN produces an object module by default**, as VAX FORTRAN does.
  It no longer writes a `.MAR` file unless you specify `/MACRO` or
  `/DEBUG`. You no longer need a separate MACRO step.
- **`DEBUG` debugs your own process.** It is the VMS debugger, in
  single-user govax too. The machine debugger is now `SYSDEBUG`.
- **The console line editor is the VMS one.** govax no longer uses a
  host line-editing library. Every read at the console, including `$`,
  `DBG>`, INQUIRE, and a program's reads, is edited by the govax terminal
  driver, with the VMS editing keys. The keys from the old library
  (Ctrl/K, Ctrl/W, Ctrl/R search, and Tab) are gone. Ctrl/R now
  redisplays the line, as on VMS. Ctrl/T, Ctrl/O, and `SET TERMINAL` now
  work at the single-user console.
- **Ctrl/Y interrupts a program** and returns you to the DCL prompt, as
  on VMS. It no longer ends govax. At the single-user console, a second
  Ctrl/Y still exits govax immediately. Ctrl/C and Ctrl/Y at the prompt
  display `Interrupt`, and Ctrl/Z displays `Exit`.
- **The interactive console uses the host clock by default.** Scripts,
  pipes, one-shot commands, and tests continue to use the
  instruction-count clock.
- **SIGTERM and SIGHUP end govax cleanly**, as `EXIT` does, so writes to
  mounted volumes are no longer lost.
- **The authorization file is now version 2**, to hold the password
  expiration fields. An account in an older file never expires.
- **`PRINT` is VMS's command.** The console's `PRINT`, which displayed
  the value of an expression, is gone; use the debugger's `EVALUATE`. The queue database is now version 2; an older
  file is read and saved in the new format.
- **SUBMIT prints a batch job's log** when `SYS$PRINT` exists, and
  deletes it after it prints, unless you give `/KEEP` or `/NOPRINTER`.

## Fidelity and testing

As in v1.1, each new subsystem was checked against real VMS 7.1 under
SIMH, and the test suite replays those runs. The multiuser program had
its own probes for the terminal driver, SHOW USERS, volumes, messages
between the operator and users, and password expiration. Its milestone test has
four users log in over SSH; compile, link, and run FORTRAN, PL/I, and
MACRO programs; exchange messages through mailboxes; append to one
shared file under record locks; and watch the operator shut the system
down.

The project remains clean room. govax contains no DIGITAL, Compaq, HP,
or VSI code or files, and needs none to run.

## Known limitations

govax still doesn't boot VMS or emulate disk controllers or terminal
hardware. Users log in over SSH, not through terminal lines or DECnet.
VAX programs have no network to use, and there are no clusters. The
languages that you can build with are MACRO-32, FORTRAN, and PL/I.

## Where to read more

- `README.md`: installation, a first program, and the two modes.
- `docs/USERS-GUIDE.md`: the user's manual, including "Running a
  multiuser system".
- `docs/PLI-MANUAL.md` and `docs/FORTRAN-MANUAL.md`: the language
  manuals.
- `docs/PLI-INTERNALS.md` and `docs/FORTRAN-INTERNALS.md`: tours of the
  compilers and their run-time libraries.
- `docs/VAX-VMS-INTERNALS.md`: how govax implements a VAX and presents
  VMS to a program, now including terminals, sessions, and the system
  loop.
- `docs/planning/PLAN.md`: the phase-by-phase history.

---

# govax v1.1 — "A STAR Is Born"

DIGITAL's engineers called the first VAX, the VAX-11/780, "STAR" while
they were building it. The name fits this release. Version 1.0 was a VAX
processor: a faithful instruction set, memory management, and a console
where you could assemble a few instructions and step through them. Version
1.1 is what grew around that processor. A VAX program running under govax
now sees **VMS**, from the user's side of the terminal: a DCL prompt, files
on Files-11 disks, logical names, processes, a run-time library, compilers,
a linker, a debugger, accounts, and batch jobs.

These notes describe what to expect. The planning documents in
`docs/planning/` record each piece in detail, and the user's manual,
`docs/USERS-GUIDE.md`, tells you how to use it.

## What it feels like now

Start govax and you get a `$` prompt. The first time it runs, govax makes
itself a system disk (`~/.govax/govax-system.dsk`, mounted as `DUA0:`)
holding `STARTUP.COM`, the help libraries, the system macro library, the
run-time libraries, and their sources. A startup procedure runs, then your
login procedure, and you're at DCL, logged in as `SYSTEM`, or as any
account you've made.

From there it should feel familiar to anyone who used VMS:

```text
$ CREATE/DIRECTORY [.WORK]
$ SET DEFAULT [.WORK]
$ FORTRAN HELLO
$ LINK HELLO
$ RUN HELLO
Hello from a VAX that isn't there
$ DIRECTORY/SIZE
```

Every one of those commands is govax's own, written from DIGITAL's
manuals. None of it comes from VMS. Where the manuals didn't settle a
question, the answer came from running the same thing on real VMS 7.1 or
7.3, under SIMH, and govax's test suite replays those runs to keep it
honest.

## The big pieces

### DCL, the command language

The console is a real DCL interpreter. Command procedures run with `@`,
with parameters P1 to P8, command levels and local symbols, symbol
substitution, expressions, `$STATUS` and `ON`, labels and `GOTO`, block
`IF`, `GOSUB`, `CALL`/`SUBROUTINE`, and the lexical functions. `OPEN`,
`READ`, `WRITE`, and `INQUIRE` work on files. `SET VERIFY`, Ctrl/Y, `STOP`,
`SPAWN`, `ATTACH`, and `WAIT` all behave as VMS's do. The file commands
(`DIRECTORY`, `TYPE`, `COPY`, `RENAME`, `DELETE`, `PURGE`, `DUMP`,
`DIFFERENCES`, `CREATE`, `EDIT`) and the `SHOW` commands lay out their
output the way VMS does. `HELP` is VMS help, read from `.HLB` help
libraries and organized the same way.

### Files and RMS

RMS reads and writes real ODS-2 volumes: the same container files SIMH
uses, so you can move files between govax and a real VMS system. Logical
names are VMS's, with tables, search lists, concealed devices, and rooted
directories. Sequential, relative, and indexed files are laid out on disk
exactly as VMS lays them out, so VMS's own `ANALYZE/RMS_FILE` accepts
govax's indexed files. Processes can share files with record locking.
`BACKUP` reads and writes VMS save sets, `CONVERT` and `CREATE/FDL` build
files from FDL, and RAM disks (`MDA0:`) give you fast scratch space.

### Programs and processes

Several processes run at once under VMS's scheduling rules: subprocesses,
detached processes, mailboxes, common event flags, global sections, and a
lock manager. A VMS paging system is available as an option, with working
sets, the free and modified page lists, a page file, and images that page
in from their files. You can watch it from `SHOW MEMORY` and
`SHOW WORKING_SET`.

### The run-time library

About 170 `LIB$` routines are here (strings, descriptors, conversions,
dates and times, memory zones, condition handling, file searches, the CLI
routines, `LIB$SPAWN`), along with the whole mathematics library (`MTH$`
and the `OTS$` powers), much of `STR$`, the librarian routines (`LBR$`),
and the security services. All of them are written in Go and reached from
VAX code exactly as the real libraries are. An unhandled error prints a
proper `%TRACE` traceback.

### Building programs

- **MACRO-32** assembles to VMS object modules, with macros, listings, and
  cross references. govax's own `STARLET.MLB` is written from the manuals.
- **LINK** builds executable and shareable images: transfer vectors,
  `GSMATCH`, options files, clusters, maps, and `/DEBUG`.
- **LIBRARY** maintains object, macro, text, help, and shareable-image
  libraries.
- **ANALYZE** reports on objects, images, and RMS files.

These tools write their output byte for byte as VMS's do. Objects and
images built by govax run on a real VAX, and objects and images built on a
VAX run under govax.

### FORTRAN

This is the biggest single addition. govax has its own FORTRAN compiler.
It reads **VAX FORTRAN** (FORTRAN-77 with DEC's extensions: structures and
records, `INCLUDE`, NAMELIST, indexed and relative file I/O, the system
subroutines), **Fortran 90** (free form, modules, derived types, array
syntax, allocatable arrays, pointers, interfaces and generics, recursion,
nonadvancing I/O), and the **Fortran 95** additions (`FORALL`, `PURE` and
`ELEMENTAL`, `NULL()`, default initialization).

The compiler writes annotated MACRO-32, which MACRO and LINK turn into an
image. If you want to see how a compiler targets the VAX, you can read
every instruction it produced next to the line of source that produced it.
It has an optimizer, listings, cross references, `/CHECK`, `/STANDARD`,
and `/DEBUG`. Its run-time library, FTNRTL, is itself written in MACRO-32
and built by govax's own tools. Two milestones prove it out: the classic
**DUNGEON** adventure game (local only, never shipped) plays move for move
as it does on a VAX, and **FCALC**, a scientific calculator of about
11,000 lines of Fortran 90, ships on the system disk. Type `FCALC` at the
prompt to try it.

### The debugger

A debugger modeled on the VMS debugger starts with `RUN/DEBUG` and gives
you a `DBG>` prompt. It provides breakpoints, tracepoints, watchpoints,
`STEP`, `EXAMINE`/`DEPOSIT` with symbolic disassembly, `SHOW CALLS`, and
`SET SCOPE`. It reads MACRO and FORTRAN symbols, so you can examine
FORTRAN arrays, records, and pointers by name.

### Users, security, and batch

govax keeps an authorization file. `AUTHORIZE` manages it, `ADDUSER.COM`
makes an account, and `govax --user NAME` logs in as one. Owners,
protection codes, ACLs, and privileges are checked on every access, so you
can see what an unprivileged user is refused. You can also restrict access
to host files with the SYSPRV privilege if you want to. Batch queues work
too: `SUBMIT` runs a job as a detached process with a log file, and queues
and jobs persist from one govax session to the next.

## Fidelity, and how it's checked

The goal throughout has been "the same as VMS," and that claim is tested.
Most subsystems have a probe: a program or procedure that was run on real
VMS under SIMH, with VMS's output committed under `testdata/`. Oracle tests
then run the same thing on govax and compare the results line by line, and
sometimes byte by byte. Where govax still knowingly differs from VMS,
`docs/DEVIATIONS.md` says so.

The project is clean room. govax contains no DIGITAL, Compaq, HP, or VSI
code or files, and needs none to run.

## What it still isn't

govax doesn't boot VMS and doesn't emulate disk controllers or terminal
hardware. Use SIMH for that. It has no networking, no print queues, no
clusters, and no compilers besides MACRO-32 and FORTRAN. It's a
single-user VMS for programs, which is enough to write, run, study, and
debug them, and to learn how VMS worked underneath.

## Where to read more

- `README.md`: installing and a first program.
- `docs/USERS-GUIDE.md`: the user's manual, covering every command, MACRO,
  LINK, the debugger, and FORTRAN in chapter 14.
- `docs/VAX-VMS-INTERNALS.md`: a tour of how govax implements a VAX and
  presents VMS to a program.
- `docs/FORTRAN-INTERNALS.md`: a tour of the compiler and FTNRTL, for
  anyone who wants to write a compiler for the VAX.
- `docs/planning/PLAN.md`: the phase-by-phase history behind all of the
  above.

---

# govax v1.0 "Just Getting STARted"

This is the first official release of govax!

- This is a port of the C version (named eVAX)
- Lots of fixes to improve emulator fidelity to the VAX instruction set
  architecture (ISA)
- Initial support for VAX/VMS RMS operations against Files-11 disk
  container images (the same containers used by `simh`, for example).
