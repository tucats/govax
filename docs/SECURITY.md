# Security

This document describes how to run govax safely, especially as a multiuser
system that other people reach with an SSH client or a web browser. The
main body is a guide. It explains what govax protects and from whom, which
risks each configuration choice carries, how govax keeps its files on the
host, and how to set up a system that you can open to a network.

The appendices are the record of the **security surveys**, which are
audits of the govax code and its behavior. Each appendix records what the
survey examined, how it examined it, what it found, and what was done
about it. Each new survey is added there, and its results are folded into
the guide.

Contents:

- [1. The security model](#1-the-security-model)
- [2. Risks by attacker position](#2-risks-by-attacker-position)
- [3. Configuration risks](#3-configuration-risks)
- [4. Host files](#4-host-files)
- [5. Data at rest and encryption](#5-data-at-rest-and-encryption)
- [6. Best practices: a deployment that is safe to open](#6-best-practices-a-deployment-that-is-safe-to-open)
  - [6.1 Tailscale for secure web connections](#61-tailscale-for-secure-web-connections)
- [7. Remaining risks](#7-remaining-risks)
- [Appendix A. Surveys: index and method](#appendix-a-surveys-index-and-method)
- [Appendix B. Survey 1: external threats to a multiuser system (2026-12-15)](#appendix-b-survey-1-external-threats-to-a-multiuser-system-2026-12-15)
- [Appendix C. Survey 2: sizes in the formats that the Go code reads (2026-12-15)](#appendix-c-survey-2-sizes-in-the-formats-that-the-go-code-reads-2026-12-15)
- [Appendix D. Survey 3: tapes in a multiuser system (2026-12-22)](#appendix-d-survey-3-tapes-in-a-multiuser-system-2026-12-22)
- [Appendix E. Survey 4: the vault (2026-12-22)](#appendix-e-survey-4-the-vault-2026-12-22)
- [Appendix F. Survey 5: host locks (2026-12-27)](#appendix-f-survey-5-host-locks-2026-12-27)
- [Appendix G. Survey 6: a review of the guide against the code (2026-12-27)](#appendix-g-survey-6-a-review-of-the-guide-against-the-code-2026-12-27)
- [Appendix H. Survey 7: programs that damage their own process (2026-12-28)](#appendix-h-survey-7-programs-that-damage-their-own-process-2026-12-28)
- [Appendix I. Survey 8: what an image can reach of its command interpreter (2026-12-28)](#appendix-i-survey-8-what-an-image-can-reach-of-its-command-interpreter-2026-12-28)
- [Appendix J. Survey 9: message files (2026-12-30)](#appendix-j-survey-9-message-files-2026-12-30)

The user's guide has the commands and configuration keys in full. Its
sections [Running a multiuser system](USERS-GUIDE.md#running-a-multiuser-system),
[Security of a multiuser system](USERS-GUIDE.md#security-of-a-multiuser-system),
and [Host programs and the host's gate](USERS-GUIDE.md#host-programs-and-the-hosts-gate)
are the operator's reference. This document explains the reasons behind
them and the risks between them.

---

## 1. The security model

### 1.1 Trust boundaries

A govax system has four kinds of people and programs. Each is trusted
with something different.

| Who | How they reach govax | What they are trusted with |
| --- | --- | --- |
| **The host user** | The host account that runs the `govax` program | Everything. govax runs with this account's rights on the host: every file it can read, every program it can start. Anyone who can act as this account (or as the host's administrator) controls govax and everything in it. |
| **The operator** | The console, `OPA0:`, the terminal where govax was started | The VAX system. The console is a local terminal: its sessions may use host files and host programs (with `SYSPRV`), and SYSTEM may always log in there. |
| **Remote users** | SSH (`--ssh`) or a browser (`--web`) in a multiuser system, each with a VMS account and password | What their VMS account allows, *inside* the VAX. With `vax.multiuser.host` false (the default), their processes are refused the host regardless of privileges. Some privileges still reach it indirectly ([section 2.3](#23-privileged-users)). |
| **Anyone on the network** | The listeners' ports, before logging in | Nothing but a login dialog, which they reach only if you give the listeners an address other than the loopback. |

The most important boundary is the one between the VAX and the host.
Inside the VAX, the VMS rules apply: UICs, file protection and ACLs, the
privileges in each account, quotas, and break-in evasion. A user with
`CMKRNL` or `SETPRV` can do anything to the VAX, as on VMS. Crossing
from the VAX to the host is a separate matter that is specific to govax.
With `vax.multiuser.host` false, govax refuses the host to every process
that a remote login started. With the key true, such a process needs
`SYSPRV`.

That refusal is not the whole boundary. Some privileges let a remote
user change the files that the console sessions and the system start
run, and those run with the host open. [Section 2.3](#23-privileged-users) lists them (finding
S6-2). Treat an account that holds one of them as an account that can
reach the host. To close that route, set `vax.multiuser.unprivileged`
to true. govax then refuses every remote login to such an account, and
the account logs in at the console only.

### 1.2 Properties of govax that affect security

govax emulates a VAX and gives programs VMS. It is not a hardened VMS,
and it has a part that VMS never had: the **console machinery**. That
machinery is the microkernel, the command line of the console, and the
`XFC` instruction, which is the door from VAX code into the emulator. It
was built for a single user at a terminal, who is also the host user. In
a multiuser system the machinery belongs to the operator, and govax
keeps every user's program out of it ([Appendix B](#appendix-b-survey-1-external-threats-to-a-multiuser-system-2026-12-15), findings S1-1 to
S1-5).

Two other properties affect security:

- **Much of VMS is Go code, not VAX code.** System services, run-time
  library routines, and most DCL commands run as Go inside the govax
  process. Their privilege checks are in Go, and a program can't patch
  them. A failure in that Go code, a *panic*, is caught where possible.
  A panic in a system service ends the service call, and in a multiuser
  system a panic in a command ends the command. An error that the Go
  code returns while it works for the program of a user ends that
  program, not the system ([Appendix H](#appendix-h-survey-7-programs-that-damage-their-own-process-2026-12-28), finding S7-2). A
  failure that Go can't catch, such as the host running out of memory,
  ends the whole govax process ([section 7](#7-remaining-risks)).
- **A service runs to its end inside one instruction.** While the Go
  code of a system service runs, no other process runs. A service that
  follows a list in the memory of a program must therefore set a limit
  on the list or do the work in parts, because the program controls
  where the list ends (findings S7-4 to S7-6).
- **One process runs every user.** Every session, every user's program,
  and the operator's console share one host process and one emulated
  CPU. A runaway command or program of one user affects everyone until
  the scheduler or a limit stops it.
- **DCL is separated from the program that it runs, as on VMS.** The
  command interpreter of a process runs in supervisor mode on a
  supervisor stack that user mode can't write. Each program runs in
  user mode on a user stack that is created for it and deleted after
  it. Nothing that a program leaves in its stack, its registers, or its
  PSL reaches DCL or the next program ([Appendix I](#appendix-i-survey-8-what-an-image-can-reach-of-its-command-interpreter-2026-12-28)).

### 1.3 The host lock

With `vax.multiuser.host` false (the default), a process that a remote
login started can't use host files, host programs, or container files.
The refusal applies regardless of the privileges of the process and in
every access mode, including kernel mode. The *origin mark* is
inherited: subprocesses, detached processes, and the batch jobs that a
remote user submits are all remote. The console sessions, STARTUP, and
the processes that they start are local.

The lock is the most important protection that govax gives the host.
Leave it on for any system that people outside your own host account
can reach.

The lock governs each process. It does not govern the files that a
local process is told to run. A console session runs the system login
procedure and the images on the system volume, and the system start
runs its startup procedures, all with the host open. A remote user who
can change those files, or the names that find them, reaches the host
when the operator next logs in or the system next starts ([section 2.3](#23-privileged-users),
finding S6-2). When the key `vax.multiuser.unprivileged` is true, govax
refuses a remote login to every account that can make such a change.

The lock covers host paths. The file **`containers.json`** in the root
is the one way through it, one file at a time. When that list exists,
an operator (`OPER`) attaches a container to a disk drive by a name from
the list (the SYSMAN command `CONTAINER ATTACH`, or `MOUNT/CONTAINER`),
and the list specifies which host file that name means. While the list
exists, no other host file can be named, even at the console. govax
refuses every name when the list can't be read, isn't well formed,
names one container twice, or can be written by another host account.
It reports the reason to the operators, and it never falls back to host
paths. Without a list, a container is a host path, which requires `OPER`
and access to the host (`SYSPRV`, and the lock off for a remote
process). A container named on the command line or in the profile
(`--mount`, `--attach`, the system volume) belongs to the host user, and
govax applies none of these checks to it.

A program's own calls reach no further. The item list of `$MOUNT` has no
item that names a host file. A device name that is a host path, or the
name of a file, names no device (`SS$_NOSUCHDEV`). MOUNT is a program
that calls `$MOUNT`. Its `/CONTAINER` qualifier calls a govax routine in
MOUNTSHR, `GOVAX$MOUNT_CONTAINER`, which any program may also call. That
routine makes exactly the checks that `CONTAINER ATTACH` makes: `OPER`,
then the list, or the host gate when there is no list. While the lock is
on, a remote process with every privilege is refused a host path. A path
to no file is refused the same way, so the refusal reveals nothing about
the files of the host.

With or without the list, a container must be a regular file. govax
refuses a directory, a named pipe, or a device node (a raw host disk). A
file that is attached to one drive can't be attached to another drive
under another name or path, because govax compares files by identity.
govax opens the file when it is attached, and a mount uses that open
file. A file that is swapped on the host afterward is not the one
mounted. CONTAINER SHOW and the operator messages name a listed
container by its name, and show a host path only to a process that the
host gate allows. The operator log, which belongs to the host user,
records each attach with its user, drive, and host file, including an
attach that MOUNT/CONTAINER makes.

Tape reels follow the same rules. A reel that the list names has the
class `tape`, and goes only in a tape drive. The stacker of a drive
(`CONTAINER ATTACH/STEP`) loads each next reel by the rules of the
attach that started the series:

- A series from the list stays in the list. Each step reads the list
  again, and a name that the list doesn't have ends the series.
- A series by host path reaches only the next numbered files in the same
  directory, which the host gate allowed its first attach to reach.
- With `/CREATE`, a series creates at most 99 blank reels (S3-3).

A series continues after the operator who started it logs out, because
the stacker belongs to the drive (S3-4). The `govax tape` command, which
reads and builds reels on the host, is a command that the host user
types. No VAX process reaches it.

---

## 2. Risks by attacker position

This section groups the risks by the position of the attacker. Each item
names the protection and, where a survey produced one, the finding.

### 2.1 Network access before login

An attacker who can reach the listener ports can try the following:

- **Guess passwords.** govax checks every try with Argon2id (64 MiB, 3
  passes), one check at a time across the whole system. Each refusal
  waits 2 seconds. govax answers an unknown username exactly as it
  answers a wrong password, in its reply and in its timing. After
  `vax.sysgen.lgi_brk_lim` failures (5) within `vax.sysgen.lgi_brk_tmo`
  (300 seconds), govax puts the source in **break-in evasion** for about
  `vax.sysgen.lgi_hid_tim` (300 seconds). During evasion, govax refuses
  every login from the source, even with the right password. A *source*
  is an address and a username, or an address and "any unknown
  username". An IPv6 address counts as its whole /64 network, which is
  the block that one host receives. The SSH listener and the web
  listener share one count.

  An attacker with many addresses is a different matter (finding S1-9).
  Evasion counts each address, or IPv6 network, separately. Such an
  attacker is limited by the rate of one check at a time. A check took
  23 ms on the author's computer, which allows about 40 tries a second,
  or about three million a day. govax refuses the most common passwords
  when users choose their own (the dictionary of SET PASSWORD). It can
  also count the failures of an account from every address together
  (`vax.multiuser.account.failures`, off by default, as on VMS). VMS
  passwords are case-insensitive. A strong password is still the only
  protection between that rate and an account.

- **Hold the login slots.** Each listener allows 10 connections that are
  waiting to log in, 3 from any one address or IPv6 /64 network, each
  for up to 60 seconds (`vax.multiuser.pending`,
  `vax.multiuser.pending.address`, `vax.multiuser.grace`). Four IPv4
  addresses can keep every slot full, and then no one else can log in
  until they release the slots. Users who are already logged in are not
  affected (finding S1-8). The remedy is a firewall that limits
  connection rates.

- **Hold connections to the web server.** The limits above count
  terminal connections. Every other connection to the web server holds
  a file descriptor of the govax process, which every session shares.
  The server holds at most 256 such connections, and 64 from one
  address (`vax.web.connections`, `vax.web.connections.address`). It
  closes a connection past a limit at once. It also ends a connection
  that sends no request within 10 seconds, is idle for 60 seconds, or
  requires more than 30 seconds to read a reply. A client with 4 IPv4
  addresses can still keep every place full, and then the page does not
  load for anyone else. Users who are already logged in are not affected
  (finding S6-8). The remedy is a firewall or a reverse proxy that
  limits the connections from one address.

- **Write to your logs and your terminal.** An SSH client's username can
  hold any bytes. govax makes a username safe before it records it, so
  that its newlines can't forge lines in the log of a headless system,
  and its escape sequences can't command the operator's terminal
  (finding S1-6). A recorded username is one word, because govax
  replaces its spaces too, so a line of the log names one address
  (S6-1).

- **Attack the protocols.** SSH offers only the secure algorithms of the
  `x/crypto/ssh` package. It refuses port forwarding, `exec`,
  subsystems, and every request except a terminal and a shell. The web
  server uses HTTPS at every address except the loopback, and speaks
  HTTP/1.1 only. It serves only its own page, refuses WebSockets from
  the pages of other sites, sets no cookies, and sends a strict content
  security policy. It compresses only the files of the page, which are
  public and the same for every browser. It never compresses a terminal
  session, so the length of the data that crosses the network reveals
  nothing about a password. The security reviews of both listeners are
  in the planning documents of Phases 147, 180, and 184.

### 2.2 Unprivileged users

A user with an ordinary account, or an attacker who has stolen one, has
the VAX to work with. Such a user can write and run programs, including
MACRO-32 programs. The user can try the following:

- **Escape the protections of the VAX.** The rules of the VAX hold:
  HALT, MTPR, and REI to an inner mode fault; system space can't be
  written; `$CMKRNL` and `$SETPRV` refuse what the account doesn't hold.
  govax never calls a user's condition handler for a fault in an inner
  mode. The doors of govax itself are closed in a multiuser system. The
  console functions of `XFC` belong to kernel mode, the command line of
  the console is closed to every mode, and `CHMK` and `CHME` return
  `SS$_ILLSER`, as VMS does for a change-mode code with no service.
  Without those rules, any program could do the following:
  - run DCL commands as the system's own process, with every privilege
    and the host unlocked (S1-1, critical);
  - halt the whole system with one instruction (S1-2, S1-3);
  - have the microkernel read and write memory in kernel mode for it
    (S1-3);
  - write to the operator's console or the headless log (S1-5).
- **Stop the system for everyone.** A program that reads its terminal
  with the `read` routine of the C library waits without stopping the
  other sessions (S1-4). A panic in a govax command ends that command,
  not the system (S1-7). A program that damages its own process stops
  only itself. Such a program can write over its call frames, delete or
  protect the pages of its stack, forge the frame of an AST, make a
  chain of call frames that never ends, or jump into the middle of a
  system service. The program ends with a VMS condition, and the user
  continues at the next prompt ([Appendix H](#appendix-h-survey-7-programs-that-damage-their-own-process-2026-12-28), findings S7-1 to
  S7-9). A program can't make itself deaf to Ctrl/Y, so the user at its
  terminal can always interrupt it. A program also can't reach the
  command interpreter of its own session. It can't run code in
  supervisor mode, write the stack of DCL, or cause DCL to act on a
  request that the user did not enter ([Appendix I](#appendix-i-survey-8-what-an-image-can-reach-of-its-command-interpreter-2026-12-28),
  findings S8-1 to S8-8). Other ways remain to slow the
  system for everyone. A long-running DCL command gives up the CPU only
  every `vax.command.slice`, and nothing limits a user's CPU time
  unless the account has `/CPUTIME`.
- **Bring messages of their own.** A program's image may hold its own
  messages, an image may point to a message file, and SET MESSAGE gives
  a process a message file that can replace the text of any message,
  a system message included. All of that changes only what the user's
  own process is shown. govax reads such a file with the user's own
  access and through the host lock, so a remote user can name no host
  file. A file that an image points to is read with the user's access
  too, never with the privileges of an installed image. A message file
  can hold 4,096 blocks at most. An image that is installed with
  privileges is shown no text from the user's message file, because the
  `$FAO` directives of a text read the memory of the image that shows it
  ([Appendix J](#appendix-j-survey-9-message-files-2026-12-30), findings
  S9-1 to S9-6).
- **Fill shared resources.** These are disk space on a shared volume
  (use disk quotas), the login units (use `/MAXJOBS`), RAM disks
  (bounded in total by `vax.ramdisk.limit`), the page file (the page
  file quota of each process), and the print queues. The process quotas
  of each account bound the timers, pending I/O requests, ASTs,
  temporary mailboxes, and open files that a job can hold at one time
  (`/TQELM`, `/BIOLM`, `/DIOLM`, `/ASTLM`, `/BYTLM`, and `/FILLM`).
- **Use another user's devices, or the system's.** Every device has a
  security profile, which comes from the template of its class, as on
  VMS. govax refuses an ordinary user the console terminal (`OPA0:`),
  the printers, idle terminal units, and another user's terminal,
  whether the user tries to allocate, assign, open, read, or write them.
  It also refuses a disk drive until the operator opens it. A user's own
  terminal belongs to that user while the user is logged in at it. A
  mailbox has the protection that its creator gave it.
- **Mount and dismount volumes.** A program can call `$MOUNT` and
  `$DISMOU` itself. Those services require what VMS requires: read or
  control access to the drive, `SYSNAM` for a system volume, `GRPNAM`
  for a group volume, `VOLPRO` or ownership of the volume to override
  its protection or to dismount another user's volume, and `OPER` for
  the operator's items. A volume on which another job has files open
  can't be dismounted. A privileged `DISMOUNT/OVERRIDE=CHECKS` marks it
  for dismount instead. While it is marked, no one opens a new file on
  it or mounts it, the open files are read and closed as before, and the
  last close dismounts it.
- **Use the tape drives.** A user outside the system group can't mount
  a tape until the operator opens a drive (S3-5). A tape that a user
  mounts belongs to that user alone. Another user can't list it, read or
  write its files, or mount it, as for a private disk (S3-1). A user who
  may mount a drive can write a reel up to its physical end, which is a
  tenth of its capacity past its end of tape (S3-2). A reel attached
  with `/CAPACITY=0` has no end (S3-6).
- **Change a volume.** SET VOLUME rewrites the home block of a mounted
  volume: its label, owner, protection, default file protection,
  extension, retention, and other fields. Only the owner of the volume
  and a system user may use it. Neither `VOLPRO` nor an ACL entry that
  grants `CONTROL` is enough, as on VMS. `/ACCESSED` requires `OPER`,
  and `/SUBSYSTEM` requires `SECURITY`. SET SECURITY/CLASS=VOLUME
  changes the owner, protection, and ACL of the volume (the home block
  and `SECURITY.SYS`). It requires control of the volume, which the
  owner, a system user, an ACL entry that grants `CONTROL`, and `VOLPRO`
  have. For a volume mounted /SYSTEM, `VOLPRO` is enough only with
  `SYSNAM` too. A volume mounted /NOWRITE can't be changed. A new label
  is written to the volume and shown at once. The mount keeps the label
  that it began with for its `DISK$` name and for the record locks of
  its files, so processes that opened a file before and after the change
  still lock each other out of its records.
- **Send text to the operators.** Any user can send the operators a
  message (`REQUEST`, or the `$SNDOPR` service from a program). The text
  reaches the operator terminals, `OPERATOR.LOG`, and, on a headless
  system, the log. govax replaces each control character in the text
  with `?` and each tab with a space, so a message can't hold an escape
  sequence for the operator's terminal. A message can hold line breaks.
  In the log of a headless system, each line of a message after the
  first begins with 4 spaces, so the text of a user never begins a line
  of the log (S6-1).
- **Flood the operators.** A user's actions also raise security alarms
  where the security administrator has asked for them: device access
  refused or granted (`SET AUDIT/ALARM/ENABLE=ACCESS`), or any access to
  an object with an alarm ACE while the ACL class is enabled, which it
  is as shipped. A user may put an alarm ACE on an object that the user
  controls, including the user's own terminal or mailbox, as on VMS. In
  a loop, a `REQUEST` or an alarm sends messages as fast as the program
  runs. An operator-assisted `$MOUNT` (a request for a volume) is
  slower. It requires `TMPMBX`, and each call waits for the operator's
  reply, so a process has one request outstanding at a time. The request
  is canceled when the process ends. A terminal whose output is backed
  up past 64 KB (held by Ctrl/S, or on a slow connection) receives no
  more until it drains, so a flood can't fill the memory of the host. A
  flood still fills the operators' screens and `OPERATOR.LOG` on the
  system volume ([section 7](#7-remaining-risks)).
- **Read the configuration.** `F$CONFIG` shows every configuration key,
  host paths included, to a user with `SYSPRV`, or to every user if the
  operator sets `vax.sysprv.fconfig` false (S1-10). `SHOW EDITOR`
  displays the command of the host editor and the host directory in
  which EDIT/HOST works to the same users only. It displays the default
  editor, which names nothing on the host, to every user (S6-4).
- **Read system space.** Most of system space is readable from user
  mode, because user-mode code runs the system service vectors and the
  run-time library stubs there. It holds none of the data of other
  users. The saved registers of each process (its hardware PCB) and its
  privileged stacks are closed to user mode. The one exception is the
  kernel stack of process 1, which in a multiuser system belongs to the
  job controller, not to a user. The string pool of the console is
  closed in a multiuser system (S1-12).
- **State a very large window.** An SSH client or a browser states the
  size of its window. govax holds the size to 511 columns by 255 rows,
  which are the VMS limits for a terminal (S6-3).

govax can't be used to attack other machines. A user can't open a
network connection, because the socket routines of the C library aren't
implemented and SSH forwarding is refused. The listeners answer only
their own clients, with nothing to amplify.

### 2.3 Privileged users

A privileged user is as powerful as on VMS, and also has what govax
adds:

| Privilege | What it gives in govax |
| --- | --- |
| `SYSPRV` | System protection on every object, so AUTHORIZE (the authorization file) and every file. At the console, and remotely when `vax.multiuser.host` is true, the host: host files as the host user, host programs, and over SSH a host editor, whose shell escape is a shell on the host. Remotely with the lock on, the host indirectly (see below). |
| `CMKRNL`, `CMEXEC` | Kernel or executive mode, and with it any privilege (`$SETPRV` from an inner mode). In kernel mode, a program can still halt the system (`HALT`, `XFC$HALT`), end govax (`XFC$QUIT_EMULATION`), and write to the operator's console. Its own process stays behind the host lock, but it reaches the host indirectly (see below). |
| `SETPRV` | Every privilege. |
| `OPER` | Operator functions: SHUTDOWN, `SET LOGINS`, `$BRKTHRU` to other users, queues, `$MOUNT`'s operator items. Attaching any container that `containers.json` lists to a drive, and taking out any that no one has mounted ([section 1.3](#13-the-host-lock)); with no list, and the host open to it, any container file. Mounting one still needs access to the drive. |
| `SECURITY` | SHOW INTRUSION and DELETE/INTRUSION_RECORD; SET AUDIT and SHOW AUDIT, which choose the security alarms; `REPLY/ENABLE=SECURITY`, which receives them (with `OPER`). |
| `BYPASS`, `READALL` | Every file regardless of its protection (`READALL` to read only). `BYPASS` writes the files of the system volume, and so reaches the host indirectly (see below). |
| `SYSNAM` | The system logical names, executive-mode ones included, which name the procedures and images that every session runs (see below). |
| `LOG_IO`, `PHY_IO` | The blocks of a mounted volume, including the system volume (see below). |
| A UIC in the system group | No privilege, but the system category of every protection code. A group number of `vax.sysgen.maxsysgroup` (8) or lower writes the files of the system volume (see below). |
| `GRPNAM`, `GRPPRV` | The logical names of the UIC group, and system access to the files of its members. Either privilege changes the procedures and images that another member of the group runs at a login (see below). |

Give a remote account any of these only if you would trust its owner
with what the table describes. `OPER` given to a remote account means
trusting its owner with every container that the list names.

**Privileges that reach the host indirectly.** The host lock refuses the
host to a remote process, but a console session and the system start
are local, and they run files that the VAX holds:

- A console login runs the procedure that the system logical name
  `SYS$SYLOGIN` names, and then the login procedure of the account.
- The operator's commands run images from the system volume
  (`TYPE.EXE`, `VMOUNT.EXE`, the run-time libraries).
- The system start runs `STARTUP.COM` and `SYSTARTUP_VMS.COM`.

A remote user who can change one of those files, or a name that finds
one, has commands run with the host open at the operator's next login
or at the next start. The following give that ability (finding S6-2,
which has a probe for 6 of these routes):

- `SYSPRV` or `BYPASS`, which write the files of the system volume;
- a UIC whose group is `vax.sysgen.maxsysgroup` (8) or lower, which
  gives the system category of every protection code with no privilege
  at all;
- `SYSNAM`, which redefines the system logical names;
- `LOG_IO` or `PHY_IO`, which write the blocks of a mounted volume;
- `CMKRNL`, `CMEXEC`, or `SETPRV`, which give all of the above;
- `GRPNAM`, which defines the logical names of a UIC group, when a
  privileged account is in the same group;
- `GRPPRV`, which writes the files of the members of a UIC group, when
  a privileged account is in the same group.

The 2 group privileges are routes for the following reasons. A login
finds the logical names of its group before the system names, so a
group definition of `SYS$SYLOGIN` or `SYS$SYSTEM` redirects the login
of every member. The files of a member include the login procedure of
that member.

An account that holds any of these privileges, and that logs in both
remotely and at the console, is a route of its own. A remote session
writes the login procedure of its own account. The console login of the
same account then runs that procedure with every privilege that the
account holds.

**The key that closes the indirect routes.** The key
`vax.multiuser.unprivileged` closes all of these routes. When the key
is true, govax refuses a login at an SSH or web terminal to every
privileged account. An account is privileged when either of the
following is true:

- It holds, authorized or by default, one of the 13 privileges that
  the *Guide to System Security* places in the category "All"
  ("potential to control the system"), or one of the 2 group
  privileges. The 13 privileges are `BYPASS`, `CMEXEC`, `CMKRNL`,
  `DETACH` (`IMPERSONATE`), `DOWNGRADE`, `LOG_IO`, `PFNMAP`, `PHY_IO`,
  `SETPRV`, `SHARE`, `SYSNAM`, `SYSPRV`, and `UPGRADE`. The 2 group
  privileges are `GRPNAM` and `GRPPRV`.
- The group of its UIC is the value of `vax.sysgen.maxsysgroup` (8 by
  default) or lower. The SYSTEM account is such an account.

The user who is refused receives the same refusal as for a wrong
password ("User authorization failure" at a web terminal). govax counts
and reports the failure in the same way as any other failed login. A
batch job that a remote user submits for a privileged account ends with
the status `LGI$_RESTRICT`, and `$CREPRC` returns the same status for a
detached `LOGINOUT` that a remote process runs for one. A login at the
console is not affected. A system that listens reports the setting at
its start (`%GOVAX-I-UNPRIVILEGED`).

govax refuses the login, and does not accept it with the privileges
removed. A remote session would still write the files of its own
account, and the console login of the same account would run them.

The key has a cost. No one can administer the system remotely. The
operator works at the console, and each person who needs both kinds of
access has 2 accounts. For that reason the default is false. When the
key is true, the following still require your care:

- An image that you install with privileges grants them to every user
  who runs it, remote users included.
- An ACL that you write, or a protection code that you loosen, grants
  the access that it specifies. Give no remote account write access to
  a file that a privileged account runs.
- The key refuses the 15 privileges above and no others. A remote
  account keeps `OPER`, `READALL`, `VOLPRO`, `SECURITY`, `WORLD`, and
  `SYSGBL`, with the abilities that the table above describes. No probe
  examines a route to the host through `VOLPRO` or `SYSGBL`. Give
  neither privilege to a remote account.
- A privileged user who chooses to run a file that a remote user wrote
  runs it with the host open.

Every device has a security profile, as on VMS, which govax creates from
the template of its class (`SHOW SECURITY/CLASS=SECURITY_CLASS DEVICE`).
The owner of a disk drive and of a tape drive is [SYSTEM], and its
protection is `S:RWPL,O:RWPL,G:R,W`. The protection of a terminal and of
a printer is `S:RWPL,O:RWPL,G,W`. `SET SECURITY/CLASS=DEVICE` (or `SET
PROTECTION/DEVICE`) changes a profile, and requires control access to
the device. A new mount, and INITIALIZE, require read or control access
to the drive. A user outside the system group, without `SYSPRV`,
therefore mounts nothing in a drive until the operator opens it (`SET
SECURITY/CLASS=DEVICE/PROTECTION=(W:RWPL)`, or an ACE). A user's own RAM
disk requires no access. The profiles of the disks and the templates are
kept across a restart in `SYS$SYSTEM:VMS$OBJECTS.DAT`, and the alarm
settings in `SYS$MANAGER:VMS$AUDIT_SERVER.DAT`. Both files are on the
system volume, belong to [SYSTEM], and have the protection
`S:RWED,O:RWED,G,W`, so a user can't read or change them to gain a
device or to quiet the alarms. `SYSPRV` and `BYPASS` (and `READALL`, to
read) pass the protection of these files, as they pass the protection of
any file.

The protection of a volume (SET VOLUME/PROTECTION, SET
SECURITY/CLASS=VOLUME) and its ACL are checked at every access to a file
on it, before the protection of the file: R to look up and read, W to
write, C to create, and D to delete and rename. `SYSPRV` and `READALL`
give what they give for any object, which is the access of the system
category and read access. A volume whose every category is R therefore
can't be written even with them. Only `BYPASS` passes it. The work that
govax itself does on a volume runs as SYSTEM with every privilege,
including `BYPASS`. A narrowed volume, even the system volume, therefore
never stops the system, and the owner of the volume and a system user
can always change its protection back. Every volume that govax creates
has protection 0 and no ACL, which costs one comparison per access.
govax reads the ACL of a volume from `SECURITY.SYS` at the mount. If the
first block of `SECURITY.SYS` is damaged (a bad check, or lengths
outside the block), govax reads it as no profile. The owner and
protection in the home block then decide, and the ACL is dropped, so an
ACL entry that denied someone access no longer does. `SECURITY.SYS`
belongs to the owner of the volume and has the default file protection
of the volume. The protection that INITIALIZE assigns
(`S:RWED,O:RWED,G:RE,W`) lets neither the group nor the world write.
Only the owner, a system user, or someone with the container on the host
can damage the file.

### 2.4 Other host accounts

Another account on the same host can attack the files of govax directly.
govax keeps its root directory owner-only, and [section 4](#4-host-files) describes where
that protection falls short. Anyone who can act as the host user, or as
the administrator of the host, can read and change everything: the
authorization file, every container, and the configuration, whose keys
name host commands that govax runs. govax can't protect against them.
Protect that account.

---

## 3. Configuration risks

These configuration keys decide the exposure of a multiuser system.
*Default* is the value that govax uses when the key isn't set. *Safe* is
the value to use for a system that people outside your own account
reach.

### 3.1 Listener addresses

| Key | Default | Safe | The risk |
| --- | --- | --- | --- |
| The address of `vax.multiuser.ssh` (or `--ssh ADDR:PORT`) | `127.0.0.1` | The loopback, or one address behind a firewall | Any other address exposes the SSH login to whoever can reach it. `0.0.0.0` means every interface. |
| The address of `vax.multiuser.web` (or `--web ADDR:PORT`) | `127.0.0.1` | The loopback behind a reverse proxy, or one address behind a firewall | The same, for browsers. |
| `vax.web.insecure` | false | false, unless a proxy on the same host speaks HTTPS for govax | True lets passwords cross the network in the clear. govax warns at start. |
| `vax.web.certificate`, `vax.web.key` | none: govax makes a self-signed certificate | A certificate your users' browsers trust | With a self-signed certificate, users must check the fingerprint govax shows at start. If they click past the warning, an attacker in the middle can capture passwords. |
| `vax.web.connections`, `vax.web.connections.address` | 256, 64 | The defaults, or less on a host with few file descriptors | Each connection holds a file descriptor of the one process. A limit that is too high lets a client use them up (S6-8). |
| `vax.web.proxy` | none | Your proxy's address, if there is one | Without it behind a proxy, every browser seems to come from the proxy. One guesser's evasion then refuses every user's login. Name only proxies you control: a named proxy's `X-Forwarded-For` is believed. |
| `vax.web.origins`, `vax.web.hosts` | none | Only what your proxy's public name needs | Each origin named may open terminals from its pages. |

### 3.2 User permissions

| Key | Default | Safe | The risk |
| --- | --- | --- | --- |
| `vax.multiuser.host` | false | **false** | True lets a remote user with `SYSPRV` read and write the host user's files and run host programs. A stolen password of such an account is then the host account. |
| `vax.multiuser.unprivileged` | false | **true**, unless you administer the system remotely | False lets privileged accounts log in remotely. Such an account can change the files that the console sessions run, and so reach the host regardless of the value of `vax.multiuser.host` (S6-2, [section 2.3](#23-privileged-users)). True refuses those logins. |
| `vax.sysprv.host` | false | (ignored: a multiuser system acts as if true) | In single-user govax, false lets every process use host files. A multiuser system always requires `SYSPRV`. |
| `vax.sysprv.fconfig` | true in a multiuser system, false otherwise | **true** | False lets every user read the configuration, which names host paths, the editor and printer commands, and anything else in the profile (S1-10). |
| `vax.multiuser.maxusers` | 8 | What your users need | One account with no `/MAXJOBS` can take every unit. |
| `vax.multiuser.idle` | 0 (no limit) | **15 to 60 minutes** | A session left open stays logged in for ever, for whoever finds the terminal (S1-10). A system that listens warns of 0 at its start. |
| `containers.json` (a file, not a key) | none | **A list, or none** | A list lets an `OPER` user attach each container and reel it names, through the host lock. Name in it only the containers and reels you would hand to every operator. Without it, a host path needs the host. |
| `vax.tape.capacity` | unset: a TU81 reel, 188,743,680 bytes | **Unset, or a capacity** | 0 gives every reel attached without `/CAPACITY` no end, so a user who may mount its drive can fill the host's disk (S3-6). |
| `vax.vault.path` | none | **None, or a directory of its own** | The vault creates and loads reels for users' requests, through the host lock, in its directory alone, each user's in a subdirectory of their own (Survey 4). |
| `vax.vault.limit`, `vax.vault.capacity` | 100 reels and disks; a TU81 reel | **What your host's disk holds** | Each user can make up to the limit's reels, each up to the capacity: 100 TU81 reels are about 19 GB a user. Lower either for many users (S4-1). |
| `vax.ramdisk.limit` | 512000 blocks (250 MB) | Lower on a small host | Users can define RAM disks, which take host memory, up to this total. |
| `vax.editor.command`, `vax.printer.*.command` | per host | Commands you trust | govax runs these on the host: the editor for a user allowed `EDIT/HOST`, the printer command for any print job. |
| `vax.messages.cause` | false | **false** | True adds the Go error text to messages at every terminal, remote ones included. That text can name host paths (S6-5). Set it only while you look for a fault. A system that listens issues a warning at its start while the key is true (`%GOVAX-W-CAUSEOPEN`). |
| `vax.sysgen.maxsysgroup` | 8 | 8, or lower | Every account whose UIC group is at or below it has system access to every file, with no privilege ([section 2.3](#23-privileged-users)). Give remote accounts a higher group. |
| `vax.startup.procedure` | none | None, or a file that only the host user can write | govax runs it as SYSTEM, with the host open, at every start. The permission check at start examines a procedure that is a host file (S6-6). |

### 3.3 Break-in detection

| Key | Default | Meaning |
| --- | --- | --- |
| `vax.sysgen.lgi_brk_lim` | 5 | Failures from a source before evasion begins. |
| `vax.sysgen.lgi_brk_tmo` | 300 s | How long a failure is remembered (each adds to it). |
| `vax.sysgen.lgi_hid_tim` | 300 s | How long evasion lasts, with a random part added. |
| `vax.sysgen.lgi_brk_disuser` | false | True disables the account itself when evasion begins. That stops a guesser for good, but it lets anyone lock out any account whose name they know. Leave it false for SYSTEM's sake. |
| `vax.sysgen.lgi_retry_lim`, `_retry_tmo`, `_pwd_tmo` | VMS's | The login dialog's retries and timeouts. |
| `vax.multiuser.account.failures` | 0 (none) | govax's own: the failures an account may have from every address together before its logins from the network are refused for a while. It slows a guesser with many addresses, but lets anyone who knows an account's name keep it from logging in remotely. Consider it for a system whose usernames aren't public. |
| `vax.multiuser.pending`, `.pending.address`, `.grace` | 10, 3, 60 s | Each listener's limits on logins not yet made: in all, from one address or IPv6 /64, and the seconds each may take. Raise the second if your users share one address; lower the first and the grace under a flood. |

### 3.4 Gaps in the defaults

The defaults of govax follow those of VMS, or suit a single user at
their own terminal. Four of them are wrong for a system that is open to
a network (finding S1-10). A multiuser system handles two of them:

1. `vax.sysprv.fconfig`: unless the configuration sets the key, a
   multiuser system acts as if it were true, and only users with
   `SYSPRV` can read the configuration.
2. `vax.multiuser.idle`: when the value is 0, sessions never time out.
   A system that listens issues a warning at its start
   (`%GOVAX-W-NOIDLE`). It also issues one while `vax.multiuser.host` is
   true (`%GOVAX-W-HOSTOPEN`), and one while `vax.messages.cause` is
   true (`%GOVAX-W-CAUSEOPEN`).

The other two follow VMS, and the site sets them for each account
([section 6](#6-best-practices-a-deployment-that-is-safe-to-open)):

3. New accounts have `/MAXJOBS=0`, which is unlimited, as on VMS.
4. The minimum password length of a new account is 6, as on VMS.

### 3.5 Security alarms

govax sends the VMS security alarms, as messages from AUDIT$SERVER, to
the operator terminals that are enabled for SECURITY
(`REPLY/ENABLE=SECURITY`) and to `OPERATOR.LOG`. As shipped, the alarms
are those of VMS 7.1: ACL, authorization, break-ins, and login failures
(`SHOW AUDIT/ALARM`). `SET AUDIT/ALARM/ENABLE` adds others: device
access by condition (`ACCESS=FAILURE` with `/CLASS=DEVICE`), mailboxes
created and deleted (`CREATE`, `DELETE`), and volumes mounted (`MOUNT`).
govax keeps no audit journal, so it stores and displays the settings of
`SET AUDIT/AUDIT`, and they have no effect. Only a user with `SECURITY`
can display or change the settings. Every change raises an alarm of its
own, which can't be turned off.

Enable only the alarms that you will read. `ACCESS=SUCCESS` for devices
raises an alarm at every read and write of every device, which is a
flood by itself. If your users shouldn't be able to raise alarms with
their own ACEs, disable the ACL class (`SET AUDIT/ALARM/DISABLE=ACL`).
That also disables the alarms of the ACEs that you put on objects.

---

## 4. Host files

### 4.1 Files and their modes

Each configuration profile has a **root** directory, which is
`~/.govax/PROFILE_root` by default (`vax.root` names another). govax
creates it with mode 0700, so that only its owner can use it. The
profiles themselves are in a file in `~/.govax`, which govax writes
owner-only, and govax creates that directory with mode 0700. If
`~/.govax` has a more open mode, such as 0755, other accounts can list
the profiles and roots, though they can't enter a root. A multiuser
system tightens the directory at its start ([section 4.3](#43-permission-checks-at-start)).

| File | Where | Mode when govax makes it | Holds |
| --- | --- | --- | --- |
| Configuration profile | `~/.govax/govax.json` | 0700, in `~/.govax` (0700 when made) | Every profile's keys: host paths and commands. |
| Authorization file (`sysuaf.json`) | the root, or `vax.authorization.file` | 0600; every save written to a temporary file and renamed | Accounts, privileges, Argon2id password hashes. |
| Queue file (`qman.json`) | the root, or `vax.queue.file` | 0600, saved the same way | Queues, jobs, their files' names. |
| System volume | `govax-system.dsk` in the root | 0600 | Every file on the system disk: users' home directories, logs, mail. |
| System volume's refresh stamp | `govax-system.dsk.refreshed`, beside the container | 0600; written to a temporary file and renamed | Which govax executable last brought the system volume up to date (its version, path, size, and time), and the container's size and time then. A forged stamp can only make a start skip that comparison, and anyone who can write it beside the container can usually write the container too. |
| Other containers | where you name them | 0600, a default volume's directory 0700 | The files on that volume. |
| Tape reels | where you name them | 0600 (`CONTAINER ATTACH/CREATE`, a stacker's blank reels, `govax tape create`) | The records on that reel: a labeled tape's files, or save sets. |
| The vault's reels and disks | `vax.vault.path`, a subdirectory a user | directories 0700, reels 0600 | Each user's reels, as the vault created them or as you put them there, and any disks you put there. |
| Page file | the root | 0600 | Pages of processes' memory. |
| SSH host key | the root, or `vax.multiuser.hostkey` | 0600, refused at start if group or others may use it | The server's identity. |
| Web certificate key | the root, or `vax.web.key` | 0600, refused at start if group or others may read it | The web server's identity. |
| Command histories (`*history.txt`) | the root, and users' own volumes | 0600 | The commands SYSTEM and the host's account typed at the console, without the commands that have a `/PASSWORD` value (S6-9). |
| Print queue directories | `vax.printer.*.queue` | 0700, files 0600 | Print jobs waiting for the host's print command. govax puts no file in a queue directory that belongs to another host account (S6-6). |
| Container list (`containers.json`) | the root | yours to make; refused if group or others may write it | The containers an operator may attach by name, and their host files ([section 1.3](#13-the-host-lock)). |
| Host log (`govax-host.log`, and the one before it, `.old`) | the root | 0600 | Which host file was locked, what govax couldn't do for it, and which process held it. |
| Lock records | `~/.govax/holders` | directory 0700, records 0600 | A record for each lock a running govax holds: the host file, the process, the profile. Read only to tell the operator who holds a file; a false one misleads that message and nothing else. |
| Web certificate (when govax makes one) | the root | 0644 when made; 0600 after the next start of a multiuser system | The public certificate of the web server. |
| SSH public key (`.pub`) | beside the host key | 0600 | The public half of the server's identity. |
| Script captures, CPU profiles | where you name them | the host's default for a new file (usually 0644) | What a scripted session displayed; the profile of a run. |

These modes are those of macOS and Linux. Files on Windows have no such
modes, and govax neither checks nor repairs them there. On Windows, the
protection of these files is the access control list of the directory
that holds them, which is yours to set (finding S6-7). A multiuser
system on Windows reports at its start that it performs no check
(`%GOVAX-I-NOMODECHECK`).

### 4.2 Threats to the files

- **Remote users** can't reach any of these files as host files while
  the host is locked. Through VMS, `SYSPRV` lets a user change the
  authorization file with AUTHORIZE, and `OPER` lets a user change the
  queues, as on VMS. Give those privileges accordingly.
- **Other host accounts** are kept out by mode 0700 on the root, as long
  as the root is a directory that govax owns, and by the mode of each
  file. Two cases need care (finding S1-11), and a multiuser system
  checks both at its start ([section 4.3](#43-permission-checks-at-start)):
  - A **container outside the root** (a default volume such as
    `~/vax/work.dsk`, or one that you mount by name). govax creates a
    new container with mode 0600. Any account that can reach the
    directory of a container with a more open mode can read every file
    on it.
  - A **root that already existed** when govax first used it (one that
    you created for `vax.root`). It keeps its mode until a multiuser
    system starts.
- **Two govax programs** that run at once can't damage a container or
  these files, because each locks what it writes ([section 4.4](#44-file-locks)).
- **A damaged authorization or queue file** stops govax at its start.
  govax does not guess at the contents of such a file. Keep a backup of
  the root.

### 4.3 Permission checks at start

A multiuser system checks the permissions at each start, before anyone
can log in (finding S1-11). govax examines the following:

- the profile directory, `~/.govax`, and the files and directories
  directly in it;
- the root of the profile, and everything in it, at any depth;
- the authorization file, the queue file, and every container that is
  mounted at the start, including the system volume, wherever they are;
- `containers.json`, and every container that it lists, wherever it is;
- the vault directory and everything in it, the print queue directories
  and the files in them, a page file on the host, and a startup
  procedure on the host (`vax.startup.procedure`), wherever they are.

govax repairs what it owns, which is `~/.govax`, the root, and their
contents, without asking. It changes a directory that the group or
others may use to 0700, and a file to 0600 (the execute bit of its owner
is kept). It reports each repair on standard output:

```text
%GOVAX-I-MODEFIXED, /home/vax/.govax/default_root/history.txt was 0644, and is now 0600
```

A file outside those directories, which the configuration names, may be
shared on purpose, so govax only reports it:

```text
%GOVAX-W-HOSTMODE, /data/work.dsk is 0644: other host accounts may use it; make it 0600, or give --repair-permissions
```

Start govax with `--repair-permissions` to have those files repaired
too. govax leaves links alone, and it reports a file that it can't
change (one that belongs to another account). govax also refuses to
start with an SSH host key or a web key that others may read, and
displays the `chmod` command that corrects it.

A mode states what accounts other than the owner may do, so the check
also examines 2 more things (finding S6-6):

- **The owner of each place.** Another host account can change a file
  or directory that belongs to it, regardless of the mode:

  ```text
  %GOVAX-W-HOSTOWNER, /data/work.dsk belongs to another host account (user id 502), which may change it; make it this account's
  ```

- **The directories above each place**, up to the top of the file
  system. An account that may write a directory may replace what it
  holds, including a container of mode 0600. govax reports a directory
  that the group or others may write, unless it is sticky, as `/tmp`
  is. It also reports a directory that belongs to an account other than
  the host account of govax and root:

  ```text
  %GOVAX-W-HOSTDIR, /data, which holds /data/work.dsk, is 0777: other host accounts may replace what it holds
  ```

govax never changes the owner of a place, and never changes a directory
above a place, even with `--repair-permissions`. Correct what these 2
messages report yourself. A startup procedure matters most, because
govax runs it as SYSTEM, with the host open, at every start.

The check has limits:

- It examines the places at the start only. It does not examine a
  container that is attached later, or a file that changes afterward.
- It does not examine access control lists or the other protections
  that a host has beyond owners and modes.
- It is not made on Windows, where the start reports
  `%GOVAX-I-NOMODECHECK` instead ([section 4.1](#41-files-and-their-modes)).

Single-user govax checks nothing at its start, because its only user is
the host account.

### 4.4 File locks

A container in a drive is locked on the host for as long as it is there,
so that no two govax programs write it at once. A program that can write
the container keeps every other govax program away from it, and programs
that only read it share it. INITIALIZE/CONTAINER, `govax tape`, `govax
analyze`, and VAULT DELETE respect the same locks.

- The locks bind only govax. Another program, such as `cp` or `rm`, can
  still read, change, or delete a container that is in use.
- Another host account that may read a container can also lock it, and
  so keep govax from using it. Keep containers at mode 0600.
- Some network file systems have no locks. govax uses a container there
  anyway, and reports that on the console and in the host log
  (`%GOVAX-W-NOLOCK`). Make sure that only one govax program uses it.

A user whose command is refused because of a lock is told only that the
container is in use, or that the queue manager can't start. govax
reports the host file and the process that holds it to the console,
OPA0:, and to the host log. It never reports them to a remote terminal,
even an operator's.

---

## 5. Data at rest and encryption

govax encrypts nothing that it stores. It keeps passwords as Argon2id
hashes, each with its own salt, which serves the purpose of the hashed
passwords of VMS. A stolen authorization file can't be read back. It can
only be attacked one guess at a time, at 64 MiB and three passes a
guess. Everything else is in the clear: every file in every container,
the queue file, the histories, the page file (which holds pieces of the
memory of processes), and the keys.

The command histories record each command line that is typed at the
console. govax leaves 2 kinds of line out of the files, because they
can hold passwords (S6-9):

- A command that has a `/PASSWORD` qualifier with a value, as in an
  `AUTHORIZE` command with `/PASSWORD=`.
- A reply to an INQUIRE command, which is how a command procedure asks
  for a password.

The session that typed such a line still recalls it, as on VMS, until
the session ends or the user enters RECALL/ERASE. A history file can
still hold a secret that govax can't recognize, such as a password in a
symbol assignment. Protect the history files as you protect the
authorization file.

**Encryption inside govax.** Survey 1 recommends host-level encryption
instead of encryption inside govax, for these reasons:

- Encryption protects data from someone who has the files but not the
  key. govax runs unattended (`--headless`) and must open its files at
  every start. Its key would therefore have to be on the same host, next
  to the files or in the keychain of the host user. Anyone who can read
  the files as the host user can read the key too.
- Encryption at rest *does* protect against a lost or stolen disk, a
  discarded machine, or a backup in someone else's hands. The encryption
  of the host covers all of these for every file at once, with tested,
  maintained code: FileVault on macOS, LUKS or fscrypt on Linux,
  BitLocker on Windows.
- Encrypting containers inside govax would cost every block read and
  write, and the code would need its own review. It is a candidate for
  a later survey if a need appears that host encryption can't meet,
  such as backups of single containers that are kept off the host.

Therefore, turn on the disk encryption of the host, keep the root of
govax on the encrypted disk, and encrypt your backups of it.

---

## 6. Best practices: a deployment that is safe to open

Follow these steps, in this order, for a govax that people outside
your own account will use. The user's guide has every command in full.

**1. Give govax a host account of its own.** Create an ordinary host
account that is used for nothing else, never the administrator or root.
A multiuser system refuses to start as root without `--allow-root`. On
Windows, root is a process that runs elevated, with the full rights of
an administrator.
Keep your own files out of the reach of that account, because
everything that govax can do on the host, it does as this account. Put
its home on an encrypted disk ([section 5](#5-data-at-rest-and-encryption)).

**2. Lock down its files.** As that account:

```sh
chmod 700 ~/.govax ~/.govax/*_root
chmod -R go-rwx ~/.govax                     # every file and directory in it: owner only
find ~/.govax -perm +044 -print              # lists anything others may still read: should list nothing
```

(On Linux, the test of `find` is `-perm /044`.)

If you keep containers elsewhere, put them in a directory of mode 0700
and give each mode 0600. To let operators change media without host
access, list the containers that they may use in the `containers.json`
file of the root ([section 1.3](#13-the-host-lock)), with mode 0600, and list nothing more.
A multiuser system does the same for `~/.govax` and the root at each
start, and reports what else is open ([section 4.3](#43-permission-checks-at-start)).
`--repair-permissions` repairs that too.

**3. Set the configuration.** Set at least these keys:

```sh
govax config set vax.multiuser.host=false        # the default; leave it so
govax config set vax.multiuser.unprivileged=true # privileged accounts log in at the console only
govax config set vax.sysprv.fconfig=true         # a multiuser system's default
govax config set vax.multiuser.idle=30
govax config set vax.multiuser.maxusers=8        # what you need
```

**4. Set up the accounts before anyone can connect.** Give SYSTEM a
strong password. Create each user's account with a password of 12 or
more characters, `/PWDMINIMUM=12`, a `/MAXJOBS` of 1 or 2, and only the
privileges that ordinary work needs (`TMPMBX` and `NETMBX`). Mark every
account that you don't use `DISUSER`. Never give a remote account a
privilege that [section 2.3](#23-privileged-users) lists (`SYSPRV`, `BYPASS`, `SYSNAM`,
`CMKRNL`, `CMEXEC`, `SETPRV`, `LOG_IO`, `PHY_IO`, `GRPNAM`, `GRPPRV`, or
`OPER`), or a UIC in the system group, unless its owner could be
trusted with your host account. When `vax.multiuser.unprivileged` is
true (step 3), govax enforces this rule for every item in the list
except `OPER`. Such an account, SYSTEM included, logs in at the console
only. Give each person who needs both kinds of access 2 accounts, and
put the privileged account in a UIC group that no remote account
shares. See
[Accounts for SSH users](USERS-GUIDE.md#accounts-for-ssh-users) in the
user's guide.

**5. Give users room of their own.** Put users' files on volumes with
disk quotas (`DISKQUOTA`, SYSMAN), or on volumes of their own, so that
no one can fill a disk that others need. Give accounts that run long
programs a `/CPUTIME` limit.

**6. Choose how the network reaches govax.** The best arrangement
leaves both listeners at the loopback, and reaches them through
something that you trust:

- For SSH, use a jump host or a VPN (WireGuard, Tailscale) that only
  your users can reach. Then only they can reach the port of govax.
- For browsers, Tailscale gives the host a name on your tailnet and a
  certificate for it that every browser trusts ([section 6.1](#61-tailscale-for-secure-web-connections)).
- For browsers, you can also use a reverse proxy (nginx, Caddy) on the
  same host that speaks HTTPS with a trusted certificate. Set
  `vax.web.insecure` true only if that proxy is on the loopback, and
  set `vax.web.proxy` to its address and `vax.web.origins` to its
  public URL.

If govax must listen on a public address itself, give it one address
(not `0.0.0.0`), and put it behind the firewall of the host. Limit the
rate of new connections there to a few a minute from any one address,
and give the web server a certificate that browsers trust.

The node name is the short name of the host unless `vax.node.name`
names the node. Users see it in `SHOW SYSTEM`, in full device names, in
the operator messages, and from `LIB$GET_HOSTNAME`. Set the key on a
public system so that the name of the host isn't shown to its users. A
certificate that govax creates for itself still names the host, because
that name is what a browser connects to. Behind a reverse proxy, only
the proxy sees that certificate.

**7. Run it unattended, and watch it.** Run a public system with
`--headless` under the service manager of the host (launchd, systemd),
restarted if it ends. The headless log records every login, failure,
refusal, and break-in evasion, with the address of the client. Send it
where you keep logs, and read it. Rules in a tool such as fail2ban can
match its lines `authentication failed for USER from ADDRESS` and
`break-in evasion begins ... from ADDRESS` to block an address at the
firewall, which also stops attackers with many addresses ([section 2.1](#21-network-access-before-login)).
Anchor each rule to the start of the line, where the time is. Only
govax begins a line of the log with a time, and USER is always one
word. The text of an operator message, which any user can send, is on
lines that begin with 4 spaces. At the console, SHOW INTRUSION lists
the sources in evasion.

**8. Keep govax current, and back it up.** Build govax with the
latest patch release of its Go version, and rebuild it when Go or
the modules of govax have security releases (`go list -m -u all`, and
`govulncheck ./...` from `golang.org/x/vuln`). Most of the
vulnerabilities that reach govax are in the HTTP and TLS server of Go,
which only a new Go release corrects (finding S1-16). Back up the root
while govax is stopped, and encrypt the backup.

**A short checklist**, for each start of a public system:

- [ ] govax runs as its own host account, not root.
- [ ] `~/.govax` and the root are 0700; their files 0600.
- [ ] `vax.multiuser.host` is false.
- [ ] `vax.multiuser.unprivileged` is true, or every privileged account that logs in remotely belongs to someone you trust with the host account.
- [ ] `vax.sysprv.fconfig` is true; `vax.multiuser.idle` is set.
- [ ] Every account that can log in has a strong password; unused ones are `DISUSER`.
- [ ] No remote account has a privilege from [section 2.3](#23-privileged-users), or a UIC in the system group, that it doesn't need.
- [ ] Shared volumes have disk quotas; accounts have `/MAXJOBS`.
- [ ] `vax.node.name` names the node, if the name of the host shouldn't be shown.
- [ ] The listeners are at the loopback behind a proxy or VPN, or at one address behind a firewall with rate limits.
- [ ] Browsers see a trusted certificate ([section 6.1](#61-tailscale-for-secure-web-connections) shows one way), or users check the fingerprint.
- [ ] The log is collected and watched.
- [ ] govax was built with the latest Go patch release, and `govulncheck ./...` finds nothing it calls.

### 6.1 Tailscale for secure web connections

The certificate that govax creates for itself is signed by govax, so a
browser doesn't trust it. Users must check its fingerprint and click
past a warning, and some browsers don't allow that: Safari on an iPad
or iPhone refuses such a certificate outright. A certificate that
browsers trust usually requires that you own a domain and run the
client of a certificate authority. Tailscale provides the following
without either:

- A private network (a *tailnet*) that only your own devices, and those
  of people whom you invite, can reach. The port of govax need not be
  open to the internet at all.
- A name for each machine on it, `vaxhost.tail1234.ts.net` (MagicDNS;
  your tailnet has its own `tailNNNN` part).
- A certificate for that name from Let's Encrypt, which every browser
  trusts (`tailscale cert`).

Users then open `https://vaxhost.tail1234.ts.net:8443/` with Tailscale
running on their device, and see no warning.

**What it protects, and what it doesn't.** Everyone on the tailnet can
reach the port, so the accounts, passwords, and break-in detection of
govax still matter. Use the access controls of the tailnet to let only
the people who should log in reach the web port. govax sees the tailnet
address of each device (`100.x.y.z`), so its log and break-in detection
tell devices apart. A certificate from Let's Encrypt is published in the
public Certificate Transparency logs. The tailnet name of the machine is
then public, though nothing outside the tailnet can reach it.

**1. Enable HTTPS for the tailnet.** In the Tailscale admin console,
on the DNS page, turn on MagicDNS if it is off, and under HTTPS
Certificates choose Enable HTTPS. You do this once for the tailnet.

**2. Find the name and address of the machine.** On the host that runs
govax:

```sh
tailscale status --json | grep -m1 '"DNSName"'
tailscale ip -4
```

The first command shows the MagicDNS name of the machine,
`vaxhost.tail1234.ts.net.` (use it without the final dot). The second
shows its tailnet IPv4 address, `100.x.y.z`. The name of the machine is
also on the Machines page of the admin console. On a Mac, the
`tailscale` command is in the app,
`/Applications/Tailscale.app/Contents/MacOS/Tailscale`, unless you
have put it on your PATH.

**3. Get the certificate.** Save this script in the root of the
profile, as `~/.govax/server_root/tailnet-cert.sh` for a profile named
`server`, with the name of your machine in `NAME`:

```sh
#!/bin/sh
# Get or renew this machine's tailnet certificate for govax's web server.
# The certificate, its chain, and the key go to one file, readable by
# its owner only; govax reads that file for both.
set -e
NAME=vaxhost.tail1234.ts.net
FILE=$HOME/.govax/server_root/tailnet.pem
TAILSCALE=tailscale     # on a Mac: /Applications/Tailscale.app/Contents/MacOS/Tailscale
umask 077
"$TAILSCALE" cert --cert-file - --key-file - "$NAME" > "$FILE.new"
if cmp -s "$FILE.new" "$FILE"; then
    rm "$FILE.new"; echo "unchanged"
else
    mv "$FILE.new" "$FILE"; echo "new certificate in $FILE"
fi
```

The script has `tailscale cert` write to its standard output, and the
shell writes the file. That works with every edition of Tailscale,
including the one from the Mac App Store, whose sandbox may keep it from
writing a file in the root of govax itself. Run the script, and check
what it wrote:

```sh
chmod +x ~/.govax/server_root/tailnet-cert.sh
~/.govax/server_root/tailnet-cert.sh
grep BEGIN ~/.govax/server_root/tailnet.pem
openssl x509 -in ~/.govax/server_root/tailnet.pem -noout -subject -issuer -enddate
```

`grep` lists the certificate, then the chain of Let's Encrypt (one or
more certificates), then the private key. `openssl` shows the name of
the machine as the subject and Let's Encrypt as the issuer. The mode of
the file is 0600, which govax requires of a key file.

**4. Configure govax.** Name the file as both the certificate and the
key, add the name to the hosts that the web server answers to, and
listen at the tailnet address only:

```sh
govax -p server config set vax.web.certificate=tailnet.pem
govax -p server config set vax.web.key=tailnet.pem
govax -p server config set vax.web.hosts=vaxhost.tail1234.ts.net
govax -p server config set vax.multiuser.web=100.x.y.z:8443
```

A relative path is from the root of the profile. govax finds the
certificates and the key in the one file by their kinds. Listening at
`100.x.y.z` instead of `0.0.0.0` keeps the web server off the local
network and every other interface. Tailscale must then be running when
govax starts, or govax can't listen there. You can put the SSH listener
at the tailnet address the same way (`vax.multiuser.ssh=100.x.y.z:2222`).

**5. Start govax.** It shows the fingerprint of the certificate as it
starts listening. There is no `%GOVAX-I-CERTMADE` line, because govax
uses your certificate and does not create its own.

**6. Connect.** On each user's device (computer, iPad, or phone),
install Tailscale, log in to the tailnet (or accept the machine shared
with them), and open `https://vaxhost.tail1234.ts.net:8443/`. The
address works without `https://` too, because govax answers `http://`
at its HTTPS port with a redirect. Use the tailnet name even on the same
local network as the host. The certificate names nothing else, and
Tailscale connects the devices directly when it can.

**7. Renew it.** The certificates of Let's Encrypt last 90 days or
less, and `tailscale cert` obtains a new one as the old one nears its
end. Run the script every week or so, from cron or launchd. The running
server loads a new certificate with no restart, as browsers connect a
minute or two after it changes, and reports `%GOVAX-I-CERTRELOADED`
(see [The web server](USERS-GUIDE.md#the-web-server) in the user's
guide).

---

## 7. Remaining risks

These risks remain for a system that is open to the internet. Each is
an open or accepted finding in an appendix.

- **Some failures can't be caught.** A panic in a command ends only
  that command, but Go can't recover from running out of memory. A file
  whose sizes ask for more memory than the host has still ends govax.
  The sizes that fuzzing found are bounded, and the fuzz targets stay to
  find more (S1-7). Survey 2 bounded the sizes and links that it found
  in the files that the Go code reads ([Appendix C](#appendix-c-survey-2-sizes-in-the-formats-that-the-go-code-reads-2026-12-15)).
  Survey 7 bounded the counts that it found in the memory of a running
  program (S7-4, S7-6), and its random test stays to find more (S7-11).
- **The login slots can be held.** A few IPv4 addresses can keep others
  from logging in for a while (S1-8). The remedy is the rate limits of
  a firewall.
- **The web server can be held.** A few IPv4 addresses can fill the
  limit on its connections, and then the page does not load for others
  (S6-8). The remedy is the same.
- **Many addresses evade break-in detection.** Use strong passwords, a
  firewall, and log-driven blocking, and consider
  `vax.multiuser.account.failures` (S1-9).
- **A privileged remote account can reach the host.** The host lock
  stops the processes of the account, not the files that it plants for
  a local session (S6-2). Set `vax.multiuser.unprivileged` to true, or
  give no remote account the privileges in
  [section 2.3](#23-privileged-users). When the key is true, the routes
  that remain are the ones that you open. They are an image that you
  install with privileges, an ACL that you write, and a file from a
  remote user that a privileged user chooses to run.
- **Users can put text in the operator messages and the headless log.**
  The text holds no control characters and begins no line of the log,
  but a rule that isn't anchored to the start of a line can still match
  it (S6-1).
- **System space is readable from user mode**, as it must be for
  user-mode code to run the system service vectors there. It shows
  where things are, not the data of other users (S1-12). A program can
  also read the supervisor stack of its own process, as it can on VMS
  7.1. The stack holds what DCL left there for that user (S8-9).
- **Nothing is encrypted at rest** ([section 5](#5-data-at-rest-and-encryption)). The command
  histories leave out the lines that govax recognizes as holding a
  password, and no others (S6-9).
- **A reel without a capacity has no end.** A reel that is attached
  with `/CAPACITY=0`, or with `vax.tape.capacity` set to 0, grows its
  host file for as long as a program writes to it (S3-6). Give the
  drives of remote users reels with a capacity.
- **The vault holds what users write.** Each user can fill up to
  `vax.vault.limit` reels of `vax.vault.capacity` bytes on the disk of
  the host (S4-1). Size both to the host.
- **Nothing protects a container on a file system without locks** from
  a second govax program (S5-5). Keep containers on a local disk.
- **The permission check at start has limits**
  ([section 4.3](#43-permission-checks-at-start)), and is not made on
  Windows, where govax does not examine access control lists (S6-6,
  S6-7).
- **Kernel mode can still stop the system.** Anyone to whom you give
  `CMKRNL` can halt govax. That is the trust that `CMKRNL` means on VMS
  too. An error in the Go code of a service that kernel-mode or
  executive-mode code called also stops the system, as a bugcheck from
  those modes stops VMS (S7-2). So does a process whose saved context
  the CPU refuses to load, which no unprivileged program is known to
  cause (S7-10).
- **Operator messages can come in a flood.** A user can send
  `REQUEST`s, or raise security alarms ([section 3.5](#35-security-alarms)), as fast as a
  program runs. govax bounds what each terminal holds, but the
  operators' screens and `OPERATOR.LOG` receive them all, as on VMS.
  Watch the free space of the system volume, start a new log
  (`REPLY/LOG`), and disable the alarms that you don't need.

---

## Appendix A. Surveys: index and method

### A.1 Index

| Survey | Date | Scope | Findings | Fixed |
| --- | --- | --- | --- | --- |
| [1](#appendix-b-survey-1-external-threats-to-a-multiuser-system-2026-12-15) | 2026-12-15 | External threats to a multiuser system: the listeners, an authenticated user's reach (VAX code included), the host's files, denial of service, the configuration's defaults, data at rest | 17 | 13, and 2 mitigated |
| [2](#appendix-c-survey-2-sizes-in-the-formats-that-the-go-code-reads-2026-12-15) | 2026-12-15 | Sizes, counts, and links in the files and arguments govax's Go code reads: objects, libraries, images, debug symbol tables, save sets, indexed files, ODS-2 volumes, run-time library lengths | 10 | 9 |
| [3](#appendix-d-survey-3-tapes-in-a-multiuser-system-2026-12-22) | 2026-12-22 | Tapes in a multiuser system: the drives and their protection, reels as host files, the container list and stackers, labeled tapes among users, the tape formats' readers | 7 | 3 |
| [4](#appendix-e-survey-4-the-vault-2026-12-22) | 2026-12-22 | The vault: host files it makes for users through the host lock, whose reels a user reaches, the host's disk, the vault as an operator, the VAULT command | 7 | 3 |
| [5](#appendix-f-survey-5-host-locks-2026-12-27) | 2026-12-27 | The locks on containers and govax's other host files: what a remote user learns or causes when one is refused, the reports to the host, the records of who holds a lock | 8 | 2 |
| [6](#appendix-g-survey-6-a-review-of-the-guide-against-the-code-2026-12-27) | 2026-12-27 | The guide against the code: statements that no longer hold, and the risk surfaces it omitted (the host's insulation, the listeners, host files, operator messages) | 9 | 7, and 1 closed by a key |
| [7](#appendix-h-survey-7-programs-that-damage-their-own-process-2026-12-28) | 2026-12-28 | Programs that damage their own process: call frames, the stack and its pages, condition handling, unwinding, ASTs, and the PSL, in an unprivileged user's program | 12 | 9 |
| [8](#appendix-i-survey-8-what-an-image-can-reach-of-its-command-interpreter-2026-12-28) | 2026-12-28 | What an image can reach of its command interpreter: the entries of DCL, its mode and stack, what one image leaves for the next, the change mode instructions, exit, and Ctrl/Y | 12 | 6 |
| [9](#appendix-j-survey-9-message-files-2026-12-30) | 2026-12-30 | Message files: the reader of a message section, the process message file of SET MESSAGE, the file that a message pointer names, and what a text of the user's own can do | 10 | 3 |

### A.2 Survey method

A survey is a security audit of one area. It has a **scope**, states what
it **examined** and how, lists its **findings**, and records its
**actions**.

- **Look at the code and try it.** Each claim is checked by a probe: a
  test that does what an attacker would, at a whole govax. For a
  multiuser system that is `internal/multitest`, with sessions logged in
  as remote and console users at once. A probe that finds a hole stays
  as the fix's regression test, and fails without the fix.
- **Findings** are numbered `Sn-m` (survey *n*, finding *m*), each with
  a severity:
  - *Critical*: an unprivileged or unauthenticated person gains control
    of the VAX or the host.
  - *High*: one person can stop the system for everyone, or reach memory
    or functions their mode or privileges shouldn't.
  - *Medium*: misuse with a limited effect, or a weakness an attacker
    needs more to exploit.
  - *Low*: hardening.
  - *Info*: a property a user should know, not a defect.

  Each finding's status is *Fixed* (with its tests), *Open* (with a
  recommendation), or *Accepted* (with the reason).
- **The guide follows the surveys.** A survey that changes what an
  operator should do updates sections 1 to 7, and the user's guide.
- **Earlier reviews count.** The phase documents of the SSH listener
  (147), the web server (180, 184), and the host lock (186) each have a
  security review. A survey builds on them and doesn't repeat them.
- **The clean-room rules hold.** VMS behavior comes from DIGITAL's
  manuals, the *Internals and Data Structures* book, and probes of real
  VMS, as for any other govax work.

---

## Appendix B. Survey 1: external threats to a multiuser system (2026-12-15)

### B.1 Scope

A govax started as a multiuser system and opened to the internet. (At
the time of the survey its options were `--multiuser` and `--webserver`.
The web listener is now `--multiuser --web`.) The questions were: what
can an attacker on the network do, and what can a logged-in user do to
the VAX, to other users, and to the host? What denial of service is
possible, and can govax be made a tool against others? How well does govax keep its files on the host,
should it encrypt them, and are its defaults safe? The author asked in
the course of the survey that it also cover whether VAX code can defeat
govax's protections, since govax is not a full VMS, and whether govax
detects and repairs bad permissions on its own files.

### B.2 Material examined

- **The earlier reviews**: the review of Phase 147 (SSH: algorithms,
  limits, requests, the host key, the authorization file, the reach of
  an unprivileged account), the reviews of Phases 180 and 184 (the web
  server, its headers and origins, TLS, the page, the dialog, slow
  clients), and the review of Phase 186 (the host lock). Their tests
  still stand, and this survey didn't repeat them.
- **The configuration**: every key in `cmd/govax/audit.go`'s
  `configKeys` that bears on exposure, its default, and its HELP text.
- **The host's files**: every place govax creates a file or directory
  (`os.Create`, `OpenFile`, `WriteFile`, `MkdirAll`, `CreateTemp`, and
  `ods2`'s container creation), with its mode, and every place it checks
  one.
- **VAX code's reach into Go**, probed from an unprivileged remote
  account's own MACRO-32 programs in a multiuser system with the
  operator logged in:
  - `XFC`'s every selector (`cpu/xfc.go`);
  - the microkernel's `CHMK` dispatcher (`kernel.asm`'s `exe$chmk`,
    `exe$dispatch`, `exe$table`);
  - the privileged instructions (HALT, MTPR, REI to kernel mode);
  - stores to and loads from system space, read-only and executive-only
    pages included;
  - `$CMKRNL` and `$SETPRV` without the privileges;
  - a condition handler of the user's own for a fault in kernel mode;
  - the C library's entries (which are implemented, and which reach the
    host);
  - the shim table's govax-internal entries (`EXE$CLI_COMMAND`,
    `EXE$INPUT`, `EXE$OPEN` and its fellows).
- **The pre-login paths**: the break-in database's keys and growth, the
  Checker's serialization, the pending limits, password rules and
  hashing, what reaches the events, OPCOM, and the log from a client
  before it logs in (SSH usernames, the web's Origin and Host headers).
- **Denial of service and misuse**: a terminal read's effect on the
  system loop, panics (seven of govax's binary readers, in the packages
  `obj`, `lbr`, `vmsimage`, `backup`, and `dbgsym`, given 20,000 random
  inputs each),
  RAM disks, the print queues' host files, outbound network access.

### B.3 Findings

| # | Severity | Finding | Status |
| --- | --- | --- | --- |
| S1-1 | Critical | `XFC$CONSOLE_CMD` ran any DCL command as the system's process, with every privilege, outside the host lock | Fixed |
| S1-2 | High | `XFC$HALT` from user mode halted the whole system | Fixed |
| S1-3 | High | The microkernel's `CHMK` dispatcher served every mode: halt, quit, and kernel-mode reads and writes on the caller's arguments | Fixed |
| S1-4 | High | A program's `read(0, ...)` stopped the whole system until its line came | Fixed |
| S1-5 | Medium | `XFC$CONSOLE_PUT` and `_WRITE` from user mode wrote to the operator's terminal and the headless log | Fixed |
| S1-6 | Medium | An SSH username's control characters reached the events, OPCOM, the log, and SHOW INTRUSION before login | Fixed |
| S1-7 | Medium | A panic outside the services, shims, and compilers ended every session | Fixed |
| S1-8 | Medium | Four addresses can hold every login slot | Mitigated |
| S1-9 | Medium | Break-in evasion counts each address alone: many addresses evade it | Mitigated |
| S1-10 | Low | Defaults favor a single user: `F$CONFIG` open, no idle limit, no `/MAXJOBS`, short passwords | Fixed |
| S1-11 | Medium | Containers are 0644 and their directories 0755; an existing root isn't tightened; govax checks no file's mode but its two keys | Fixed |
| S1-12 | Low | System space is readable from user mode; the console's string pool is writable by every mode and shared by every process | Fixed |
| S1-13 | Low | govax runs as root without a word | Fixed |
| S1-14 | Info | Nothing is encrypted at rest | Accepted |
| S1-15 | Info | Kernel mode (`CMKRNL`) can still halt or end govax and write to the console | Accepted |
| S1-16 | High | Built with go1.26.0, govax calls 32 known vulnerabilities in Go's standard library, several of them crashes or exhaustion of its HTTPS server from the network | Fixed |
| S1-17 | Low | On macOS, a host program started as a connection was accepted could inherit the connection, and keep it open after govax closed it | Fixed |

**S1-1. The console's command line, open to every program (Critical, fixed).**
`XFC #3`, `XFC$CONSOLE_CMD`, takes a counted string and runs it as a
console command line. It had no check of mode or system. In a multiuser
system the command ran in the machine's one console interpreter, as
process 1, the job controller: user SYSTEM, every privilege, origin
local. An unprivileged remote user's program could therefore run
`SET PROCESS/PRIVILEGES=ALL` (as process 1), `TYPE` a host file
(which the probe read), AUTHORIZE, or `SPAWN/HOST`. That is the host
account. The command's output went to the operator's console, not to
the user, but the user could have redirected it to a file of their own.

**S1-2. A halt in one instruction (High, fixed).** `XFC #^X7B` and
`#^X7C`, `XFC$HALT_SILENT` and `XFC$HALT`, had no mode check: the
microkernel uses them from user mode at boot. From any user's program in
a multiuser system they halted the CPU, and with it every session
(`GOVAX-S-HALTED`).

**S1-3. The microkernel's dispatcher, in kernel mode for anyone (High, fixed).**
The microkernel installs a `CHMK` handler for the single-user console's
own programs. Its dispatcher takes the code from the instruction,
checks only its range (0 to 7), and calls the routine in kernel mode,
with the *caller's* argument pointer as the routine's argument list.
govax's VMS services never use CHMK (they are `XFC$P1VECTOR`), so in a
multiuser system only a user's own program could reach it. The probes
showed:

- `CHMK #7` is `XFC$QUIT_EMULATION` in kernel mode: the system halted.
- `CHMK #1` runs `exe$halt` in kernel mode, which faulted there.
- `CHMK #4` is `EXE$WRITE` in kernel mode: it read 16 bytes of the
  executive stack, a page user mode can't read, and wrote them to the
  caller's terminal. That is a read of any address.
- `CHMK #3` is `EXE$READ` in kernel mode, fid 0: it stores a line typed
  at the caller's terminal at any address. The probe reached the store
  (and was stopped there by S1-4). With it, a user could type two bytes
  over the low word of the SCB's own CHMK vector, aiming it into the
  console's string pool. The pool is writable from user mode (S1-12),
  so the program could have put a jump to its own routine there. Its
  next CHMK would then have run that routine in kernel mode, which can
  `$SETPRV` every privilege. The probe didn't complete the chain, but
  each step was shown.

**S1-4. One terminal read stopped everyone (High, fixed).** `EXE$READ`
with fid 0, the C library's `read` of standard input, read the
terminal *in place*, on the system loop's goroutine. Until the user
typed a line, nothing else ran: no other session, no timer, no
keep-alive. In a multiuser test this was a deadlock, since the line
itself waits for the system loop. DECC$GETS and EXE$INPUT already
waited properly, in LEF, while other processes ran.

**S1-5. The operator's console, open to every program (Medium, fixed).**
`XFC #1` and `#4` (and `CHMK #0`) write to the machine's console output.
In a multiuser system that is the operator's host terminal, or the log
of a headless system. A user could put any text, escape sequences
included, on the operator's screen, or forge lines in the log, such as
a fake `authentication failed ... from ADDRESS` to make a log-driven
blocker ban someone else's address.

**S1-6. Usernames before login (Medium, fixed).** An SSH client's
username, which can hold any bytes, was only trimmed and uppercased
before it went into the Checker's events (the console's OPCOM messages,
the headless log), its alarms, and the break-in database that SHOW
INTRUSION lists. The probe's username held a newline, which forged a log
line, and escape sequences that set the operator's window title and
cleared their screen. The web dialog was already safe: it takes printable
characters only, at most 32. The web server's report of a refused Origin
header printed the header unquoted.

**S1-7. A panic ended every session (Medium, fixed).** System services,
run-time library shims, callbacks, and the FORTRAN and PL/I compilers
recover from a Go panic, which becomes an error for the one caller.
DCL's commands and utilities didn't: a panic there ended the govax
process, and so every session. The utilities read files that users can write:
LINK's objects, LIBRARY's libraries, ANALYZE's images, objects, and RMS
files, BACKUP's save sets, DIFFERENCES' inputs. Seven readers were given
20,000 random inputs each, and none panicked. That is evidence of
careful code, not proof. *Recommendation:* recover from a panic at
the command dispatcher of a multiuser system, ending that command with
an error (and its process, if its state can't be trusted), reporting the
panic to the operator, and leaving the rest running. Add Go fuzz targets
for the binary readers. *Fixed:* in a multiuser system, a panic in a
command typed at DCL's prompt, in a login procedure, or in a batch job
ends that command with `%GOVAX-F-CMDPANIC`, which names its verb, and
sets `$STATUS`. The session continues at its prompt. A procedure the
command ran in is ended with it. The operator gets an OPCOM message
naming the process, the user, the panic, and where in govax it
happened. The process is kept: a command's state is the interpreter's,
which unwinds as an interrupted command does. Fuzz targets now cover
the object language, libraries, images, debug symbol tables, and save
sets. In about five minutes they found three faults, all fixed:

- an image whose global symbol table claimed 4 billion records made the
  image reader ask for 100 GB;
- a save set's file whose size claimed 2 TB made a restore ask for
  that much;
- `backup.ParseHeader` read past a short block.

Go can't recover from running out of memory, so a fault of the first
two kinds would have ended govax even with the panic caught.

**S1-8. The login slots can be held (Medium, mitigated).** Each listener
allows 10 pending logins, 3 per address, each for 60 seconds, and the
Checker runs one Argon2id check at a time across the system. Four
addresses (or one IPv6 network) can keep every pending slot full, and
many connections can keep the Checker busy, so that others' logins
wait. Users already logged in aren't affected. The limits aren't
configurable. *Recommendation:* count IPv6 addresses by their /64 for
the per-address limits, make the limits configuration keys, and document
firewall rate limits ([section 6](#6-best-practices-a-deployment-that-is-safe-to-open) now does).

*Mitigated:* each listener counts its pending logins from IPv6 by /64
network (`breakin.SourceAddress`), and the three limits are
configuration keys, `vax.multiuser.pending`, `.pending.address`, and
`vax.multiuser.grace`, for both listeners. A few IPv4 addresses can
still fill the slots for as long as the grace; the firewall's rate
limits remain the remedy for a flood, and users logged in are never
affected.

**S1-9. Many addresses evade break-in detection (Medium, mitigated).** A
source is a whole address, as on VMS. An attacker with many addresses is
never put in evasion, and is limited only by the Checker's rate (about
40 tries a second where a check takes 23 ms, as it did on the author's
computer). Passwords are case-insensitive and have no
dictionary check, and a new account's minimum is 6 characters (VMS's).
*Recommendation:* count IPv6 sources by /64; consider a system-wide
limit on failures per account, regardless of the address (it slows a
distributed guesser, at the cost of letting anyone slow an account's
logins); add VMS's `DISPWDDIC`-style dictionary check to `SET PASSWORD`.
Until then, rely on strong passwords and log-driven blocking ([section 6](#6-best-practices-a-deployment-that-is-safe-to-open)).

*Mitigated:* all three recommendations. The break-in database counts an
IPv6 address by its /64 network, SHOW INTRUSION writing it as the
network's address (`[2001:DB8:1:2::]::BOB`); the events and alarms
still name the address itself, for log-driven blocking.
`vax.multiuser.account.failures` counts an account's failures from every
address together (off by default, as on VMS: it lets anyone keep a
known account from logging in remotely), its evasion a USERNAME
intruder in SHOW INTRUSION. SET PASSWORD, and the change a login
forces, refuse a password that has the username in it (`PWDWEAK`) or is
found in govax's own dictionary of the passwords guessers try first
(`PWDINDIC`), unless the account has `DISPWDDIC`. The dictionary is a
short list, so a listed word with digits after it is refused too, which
VMS, with its long list, does not do. AUTHORIZE's passwords
are the manager's choice, as on VMS. A guesser with many IPv4 addresses
is still limited only by the check rate and the passwords' strength.

**S1-10. Defaults favored a single user (Low, fixed).** `vax.sysprv.fconfig`
false, `vax.multiuser.idle` 0, new accounts' `/MAXJOBS=0`, and their
`/PWDMINIMUM=6` all follow VMS or single-user convenience. In a
multiuser system the first two expose host paths and leave forgotten
sessions open. *Recommendation:* in a multiuser system, warn at start
when `vax.sysprv.fconfig` is false or `vax.multiuser.idle` is 0, or
change those defaults for a multiuser system.

*Fixed:* the two that matter only once users connect. In a multiuser
system, F$CONFIG needs `SYSPRV` unless the configuration gives
`vax.sysprv.fconfig` (`System.FConfigRequired`). A system that listens
tells the operator at its start of `vax.multiuser.idle` 0
(`%GOVAX-W-NOIDLE`) and of `vax.multiuser.host` true
(`%GOVAX-W-HOSTOPEN`), on standard output with the listeners' lines.
`/MAXJOBS` and `/PWDMINIMUM` stay VMS's defaults, set for each account
by the site ([section 6](#6-best-practices-a-deployment-that-is-safe-to-open)); S1-9 adds the password checks.

**S1-11. Host files' modes (Medium, fixed).** The sibling module `ods2`
creates containers 0644 (`diskimage/container.go`), and govax makes a
default volume's directory 0755 (`dclcmd/defvolume.go`). In the root
(0700) that does no harm, but a container elsewhere is readable by any
host account that can reach its directory, and it holds every file on
the volume. A root that already existed isn't tightened (`MkdirAll`
leaves an existing directory's mode alone). On the author's computer,
`~/.govax` was 0755 and the console's `history.txt` 0644, both left by
older versions of govax; the root's 0700 kept them from harm, but
nothing would have told the author. govax checks the mode of the SSH
host key and the web key only, and refuses rather than repairs.
*Recommendation* (the author's request): make containers 0600 and their
directories 0700. At the start of a multiuser system, check `~/.govax`,
the root, the authorization and queue files, the page file, the system
volume, and every container mounted at start. Report anything that
group or others may use, and repair it: by default when govax made the
file, and with a prompt or a `--repair-permissions` option otherwise.

*Fixed:* govax makes a new container 0600 (`rms.InitializeContainer`
makes the file before `ods2` does, so the umask doesn't decide) and a
default volume's directory 0700. A multiuser system checks the places
above at its start (`cmd/govax/hostmodes.go`): `~/.govax` and the root,
govax's own, are repaired and each repair told; the authorization and
queue files and mounted containers elsewhere are reported, and repaired
with `--repair-permissions`. [Section 4.3](#43-permission-checks-at-start) has the detail. `ods2`'s own
`diskimage.Create` still uses 0644, for its own command line; govax no
longer depends on it.

**S1-12. System space is visible, and the string pool shared (Low, fixed).**
System space is mapped readable from user mode (URKW): the microkernel's
code and data, the system page table, the SCB. That isn't secret in
VMS either, but it tells an attacker where everything is.
`XFC$VMR` and `XFC$VMW` translate any address to a physical one for any
mode. The console's string pool, 4 KB at `CONSOLE$STRINGPOOL`, is
mapped writable by every mode and shared by every process. In a
multiuser system it carries the operator's console expressions, and it
was the landing place that S1-3's chain needed. The author notes that
the pool predates DCL and users, and may serve no purpose now.
*Recommendation:* remove the string pool, or map it kernel-write only.
Review whether system space needs to be readable from user mode in a
multiuser system, and make `XFC$VMR` and `XFC$VMW` kernel-only there.

*Fixed:* a multiuser system closes the string pool when process 1
becomes the job controller (`Machine.CloseStringPool`): its pages are
cleared and made kernel-only (KW), and a quoted string in a console or
debugger expression, SHOW STRING_POOL, and CANCEL STRINGS are refused
with `%CLI-E-POOLCLOSED`. A later VMINIT closes it again. `XFC$VMR` and
`XFC$VMW` are kernel-only there, as the console selectors are. The
review of system space: it stays readable from user mode, since
user-mode code runs the system service vectors, shims, and CLI stubs
there, and a VAX's instruction fetch is a read. What would leak another
process's state is already kernel-only: each hardware PCB (its saved
registers) and the privileged stacks. The process page tables remain
readable; they show a process's layout, not its data.

*Corrected 2026-12-21:* a review of VAX-VMS-INTERNALS.md's section 5.8
found that the sentence above wasn't so for the kernel stacks: every
process's was URKW, S0's default, so any process could read any other's
kernel frames. A new process's kernel stack is now kernel-only (KW), as
VMS's is (`corevms.System.BuildStacks`; console's `TestBuildStacks`).
Process 1's stays URKW, since the console builds the frame that CALLs a
program there (MODE-STACKS.md); in a multiuser system process 1 is the
job controller, and no user's session runs in it.

**S1-13. govax ran as root without a word (Low, fixed).** Nothing stops
or warns an operator who starts a multiuser system as root or as the
host's administrator. The host account is everything a host lock or a
`SYSPRV` user's reach is measured against. *Recommendation:* refuse
to start a multiuser system as root (with an option to insist), and say
so in the user's guide. *Fixed:* a multiuser system (`--multiuser`)
refuses an effective user id of 0 unless `--allow-root`, a command-line
option with no configuration key, insists.

**S1-14. Nothing is encrypted at rest (Info, accepted).** See [section 5](#5-data-at-rest-and-encryption).
Host-level encryption is the recommendation. Encryption inside govax
would need its key on the same host, and would protect little that host
encryption doesn't.

**S1-15. Kernel mode can still stop the system (Info, accepted).** In a
multiuser system, kernel mode keeps `XFC`'s console functions, `HALT`,
and `XFC$QUIT_EMULATION`. A process with `CMKRNL` can therefore halt
govax or write to the operator's console. That is the trust `CMKRNL`
carries on VMS. The host lock holds in kernel mode, and the console's
command line is refused there too.

**S1-16. The Go toolchain was behind its security releases (High,
fixed).** `govulncheck ./...` (golang.org/x/vuln, run 2026-12-15 after
the survey's other work) finds 32 vulnerabilities that govax's code
calls. All are in Go's standard library as of go1.26.0, the toolchain
govax was built with (`go.mod` specified `go 1.26.0` and named no
`toolchain`). The ones that matter most are reachable from the network
before login, through the web listener's `net/http` and `crypto/tls`
server:

- HTTP/2 and HTTP/1 server crashes (GO-2026-6617, an HPACK encoder race;
  GO-2026-6859, a `MaxBytesReader` header race). A crash ends every
  session.
- Memory and CPU exhaustion in the HTTP/2 server (GO-2026-6603, Trailer
  headers; GO-2026-6611, repeated window changes; GO-2026-6612, flow
  control), in MIME header parsing (GO-2026-6608), and in Range headers
  (GO-2026-6609).
- `ReadHeaderTimeout` not applied to the unencrypted HTTP/2 check
  (GO-2026-6089), which weakens the pending-connection limit's
  60-second grace.
- TLS: an unauthenticated KeyUpdate record that stalls a connection
  (GO-2026-4870), too many post-handshake messages (GO-2026-6090), and
  Encrypted Client Hello faults (GO-2026-5856, GO-2026-6607).
- Certificate verification (`crypto/x509`: GO-2026-4599, -4600, -4866,
  -4946, -4947, -5037, -6809). The web listener verifies no client
  certificates, so these reach only the check of its own certificate's
  chain when it is loaded. The SSH listener reaches `encoding/asn1`'s
  missing recursion limit (GO-2026-5972) through `x/crypto/ssh`'s key
  parsing.

The rest are in packages only the test harness reaches (`browsertest`'s
HTTP client) or are for Windows. A further 21 are in standard packages
govax imports, or that its modules contain, but its code doesn't call
(`html/template`, `net/mail`, `archive/tar`, `os.Root`, ...). None is in
the `golang.org/x` modules: `x/crypto` v0.59.0, `x/sys` v0.50.0,
`x/term` v0.48.0, and `x/text` v0.44.0 have no known vulnerability that
reaches govax.

go1.26.12 fixes every one of them: built with it, `govulncheck ./...`
reports "No vulnerabilities found." `go.mod` now specifies `toolchain
go1.26.12`, so `go build` fetches and uses it wherever an older Go is
installed (unless `GOTOOLCHAIN` specifies otherwise; a `go.work` needs the
same line). A Go release later than govax's line still needs a rebuild
([section 6](#6-best-practices-a-deployment-that-is-safe-to-open), step 8).

*Corrected 2026-12-27:* Survey 6 found that the web listener's TLS
configuration offers `http/1.1` only (`NextProtos`, and an empty
`TLSNextProto`, in `webline/server.go`), and has since 2026-12-14, the
day before this survey. A client therefore can't negotiate HTTP/2 over
TLS with it. The HTTP/2 server faults in the list above were in code
that govulncheck counts as called, but they were not reachable from the
network that way. The HTTP/1 and TLS items stand. This was read in the
code, and not tried with a client.

**S1-17. A connection inherited by a host program (Low, fixed; found
2026-12-27, after the survey).** On macOS, Go accepts a connection and
marks it close-on-exec in two steps, with no lock against a process
being started between them. A host program that govax started in that
moment (an editor for EDIT, a print queue's command) inherited the
connection of whoever was connecting just then, and so did everything
the program started. Two things followed. When govax closed the
connection (a logout, a refused login, a connection past the pending
limit), the far end wasn't told until the program ended, which for an
editor may be hours. And the program held an open descriptor of another
user's connection, which it could read and write. The programs are the
ones the operator configured, not the attacker's choice, and the moment
is a few instructions long, though a busy host stretches it. It was
found as tests that waited for a server's close and saw it only when a
`sleep 5` started beside them ended. Linux marks the connection in the
accepting call, and Windows gives a child no handle it isn't told to, so
neither had the fault.

**What held.** Checked and found sound:

- The VAX's own boundaries: HALT and MTPR in user mode (`SS$_OPCDEC`), REI
  to kernel mode (`SS$_ROPRAND`), stores to system space and loads from
  executive-only pages (`SS$_ACCVIO`), `$CMKRNL` without `CMKRNL`
  (`SS$_NOPRIV`), `$SETPRV` beyond the account (`SS$_NOTALLPRIV`).
- A user's condition handler is not called for a fault in an inner mode.
- The host gate exempts no access mode.
- `$BRKTHRU` to another user needs `OPER`.
- The C library's network routines (`socket`, `connect`,
  `gethostbyname`, ...) and `system`, `popen`, and the `exec` family
  are not implemented. `open` reaches only host files, through the gate.
  No user can direct an outbound connection, and nothing answers with
  more than it was sent: govax can't be made a tool against others.
- `EXE$CLI_COMMAND`, the subprocess CLI's shim, acts only on the
  caller's own CLI.
- The profile directory and file, the authorization file, the queue file,
  the page file, the histories, the keys, and the print queues' files are
  owner-only, and the authorization and queue files are saved atomically.
- RAM disks are bounded in total; a print job's host file is deleted
  when its command succeeds.
- The web dialog's usernames are printable and at most 32 characters.

**Not examined, for a later survey:**

- Each system service's and shim's handling of addresses passed from an
  inner mode on an outer mode's behalf. They run in the caller's mode,
  so the CPU's checks apply, but no one has looked at each one.
- Isolation among processes in the lock manager, global sections,
  mailboxes, and logical name tables, beyond what VMS's protection
  rules give.
- A malicious container mounted by a trusted user (the `ods2` reader).
- The quotas' adequacy against a determined user (page file, CPU time,
  subprocesses, detached processes).
- Windows hosts.

### B.4 Actions taken

Most fixes are in effect only in a multiuser system: the single-user
console, where the console's user is the host user, is unchanged. The
exceptions apply everywhere: the toolchain (S1-16), the listeners'
accepts (S1-17), a new container's
mode (S1-11), and the bounds on the readers' sizes (S1-7). The probes
became regression tests, and each fails without its fix.

| Finding | The change | Tests |
| --- | --- | --- |
| S1-1, S1-2, S1-5 | `cpu.ConsoleGuard`, which `machine.Machine` implements: once process 1 is a multiuser system's job controller, `XFC$CONSOLE_CMD` is the privileged-instruction fault in every mode, and `XFC$CONSOLE_WRITE`, `_READ`, `_PUT`, `XFC$HALT`, and `XFC$HALT_SILENT` are that fault outside kernel mode (`SS$_OPCDEC`, as for HALT). `cpu/xfc.go`, `machine/services.go`. | multitest's `TestSecurity1XFCConsole` |
| S1-3 | In such a system, `CHMK` and `CHME` answer `SS$_ILLSER` in R0 and go on, as VMS answers a change-mode code with no service (*Internals and Data Structures*, 9.4.3), whatever the mode: the microkernel's dispatcher is out of reach. `cpu/handlefault.go`. | multitest's `TestSecurity1CHMK` (CHMK 0, 1, 3, 4, 7, and CHME) |
| S1-4 | `EXE$READ` fid 0 reads through `readSharedConsoleLine`, waiting in LEF like DECC$GETS. `corevms/file.go`. | multitest's `TestSecurity1ReadTerminal` (the operator's session goes on while the read waits) |
| S1-6 | `breakin.SafeUsername`: the Checker keeps, counts, and reports a username with each byte that isn't printable ASCII as `?`, and one over 32 bytes cut and marked `...`. Neither can name an account, so the try fails as an unknown username's. The web server quotes a refused Origin. `breakin/checker.go`, `webline/problem.go`. | breakin's `TestSafeUsername`, `TestCheckSafeUsername`; sshline's `TestUsernameControlCharacters` |
| S1-7 | `dclshell`'s `dispatchGuarded` (`panicguard.go`): in a multiuser system, each command at level 0, in a login procedure, or in a batch job is run under a recover that ends it with `GOVAX_CMDPANIC` (`%GOVAX-F-CMDPANIC`), sets `$STATUS`, and posts the operator a report (the process, the user, the panic's text made printable, and four of govax's frames). A process being deleted still unwinds. Fuzz targets for the readers (`FuzzDecodeModule`, `FuzzDecodeSubrecord`, `FuzzDecodeCommand`, lbr's `FuzzOpen`, `FuzzReadImage`, backup's `FuzzRead` and `FuzzRecords`, dbgsym's `FuzzRead` and `FuzzReadDST`), and what they found: the global symbol table's room bounded by the file (`vmsimage/image.go`), a save set's file read for at most 1 GiB (`backup`'s `maxFileBlocks`), and `ParseHeader` safe on a short block. | multitest's `TestSecurity1CommandPanic`, `TestSecurity1CommandPanicBatch`; vmsimage's `TestForgedGSTCount`; backup's `TestForgedFileSize`; the fuzz targets' seeds |
| S1-8 | `breakin.SourceAddress`: an IPv6 address counted as its /64 network by both listeners' pending limits (`sshline`'s and `webline`'s `admit`). The limits are `vax.multiuser.pending`, `.pending.address`, and `vax.multiuser.grace` (`cmd/govax/loginlimits.go`). | breakin's `TestSourceAddress`; sshline's and webline's `TestPendingIPv6Network`; cmd/govax's `TestLoginLimits` |
| S1-9 | The break-in database counts IPv6 by /64 (`Checker.Check`), and with `vax.multiuser.account.failures` an account from every address (`breakin.Rules.AccountLimit`, SHOW INTRUSION's USERNAME class). SET PASSWORD and the forced change refuse `PWDWEAK` and `PWDINDIC` passwords, last, unless `DISPWDDIC` (`uaf/dictionary.go`). | breakin's `TestIPv6Network`, `TestAccountLimit`, `TestAccountLimitEvents`; uaf's `TestInDictionary`, `TestTooEasy`, `TestCheckPasswordDictionary`; multitest's `TestSecurity1PasswordDictionary` and `TestIntrusionCommands` |
| S1-10 | A multiuser system makes F$CONFIG need `SYSPRV` when `vax.sysprv.fconfig` isn't given (`corevms`'s `FConfigKeySet` and `FConfigRequired`, set by the machine), and one that listens warns at its start of no idle limit and of an open host (`cmd/govax/warnings.go`). | multitest's `TestSecurity1FConfig`; cmd/govax's `TestStartWarnings` |
| S1-11 | A new container is made 0600 and a default volume's directory 0700 (`rms/initialize.go`, `dclcmd/defvolume.go`). A multiuser system's start checks the modes of `~/.govax`, the root, the authorization and queue files, and the mounted containers (`rms.MountTable.ContainerPaths`), repairs govax's own, and reports the rest, which `--repair-permissions` repairs (`cmd/govax/hostmodes.go`). | rms's `TestInitializeContainerMode`, `TestContainerPaths`; cmd/govax's `TestCheckHostModes`, `TestWithin` |
| S1-12 | `Machine.CloseStringPool`, called by `console.BecomeJobController` (and again after a VMINIT): the pool's pages cleared and made KW, the evaluator's `NoStrings`, SHOW STRING_POOL and CANCEL STRINGS refused (`CLI_POOLCLOSED`). `XFC$VMR` and `XFC$VMW` join the selectors kernel-only in such a system (`cpu/xfc.go`). | multitest's `TestSecurity1StringPool` |
| S1-13 | `--allow-root` (`cmd/govax/asroot.go`): a multiuser system, by `--multiuser` or a profile's `vax.multiuser.default`, refuses to start with an effective user id of 0 without it. The option has no configuration key, so it is never left on by accident. | cmd/govax's `TestCheckRunAsRoot` |
| S1-16 | `go.mod`'s `toolchain go1.26.12`: govax is built with the Go release that fixes every vulnerability govulncheck found. | `go test ./...` under go1.26.12; `govulncheck ./...` clean |
| S1-17 | `internal/forksafe`: both listeners accept through `forksafe.Listener`, which accepts and marks the connection while holding `syscall.ForkLock` for reading, so no fork comes between (`sshline`'s and `webline`'s `Serve`). | forksafe's `TestNoChildInherits` (connections closed at once while child processes are started; it fails with Go's own listener on macOS) |

Found while testing the fixes, and fixed: multitest's
`TestBrowserScriptCorpus` (its `typefile` case, and so `TestSystemMode`)
had failed since Phase 186. Its browser session, a remote one, worked in
a host directory, which the host lock now refuses. Like Phase 186's
other such tests, it now opens the host for itself. Browser tests skip
where there is no browser, so the failure had gone unseen.

The documents changed with them: HELP XFC and VAX-VMS-INTERNALS.md
(XFC's console functions and the CHMK dispatcher in a multiuser system),
the user's guide (its security sections point here), and CLAUDE.md.

---

## Appendix C. Survey 2: sizes in the formats that the Go code reads (2026-12-15)

### C.1 Scope

govax's utilities and services are Go code that reads VMS's binary
formats: object files, libraries, images, debug symbol tables, save
sets, indexed and relative files, and an ODS-2 volume's own structures.
Each format holds sizes, counts, and links. When a reader trusts one
before it has checked it against the bytes that hold it, a few bytes of
a file can make govax allocate gigabytes, or follow a chain of links
around a cycle forever.

Either ends every session, not just the one user's:

- **Go can't recover from running out of memory.** S1-7's guard catches
  a panic in a command, but a failed allocation is fatal, not a panic.
- **A loop in Go stalls the whole system.** One host process runs every
  user ([section 1.2](#12-properties-of-govax-that-affect-security)). A Go loop that never returns, whether in a command
  or in a system service called from a user's program, stops every
  process until it ends.

The question was which of these readers a user can reach with sizes or
links of their own making, and what each would cost. The author asked
during the survey that it also cover the `ods2` module's reading of a
volume's structures (`INDEXF.SYS`, the bitmaps, the file headers).

### C.2 Material examined

- **How a user can supply each format.** Mostly with no privilege:
  - object files, libraries, and images are the user's own files;
  - LINK, LIBRARY, MACRO's `/LIBRARY`, HELP's `/LIBRARY`, RUN, the
    debugger, ANALYZE, and `LBR$` from a program all read them;
  - an indexed or relative file's blocks can be written with block I/O
    (`FAB$V_BIO` and `$WRITE`), or restored from a save set the user
    wrote, the restore taking the saved record attributes as they are;
  - a file's record attributes, its end of file among them, can be
    written by its owner with `IO$_MODIFY` and `ATR$C_RECATTR`, as on
    VMS.

  A volume's own structures can be forged only by someone who can
  already do worse: the host lock keeps a remote user from mounting a
  container ([section 1.3](#13-the-host-lock)), and writing a mounted volume's blocks needs
  `LOG_IO` or `PHY_IO`. A damaged container that an operator mounts, or
  analyzes with `govax analyze --disk-structure`, reaches them too.
- **Each reader's allocations, loops, and recursion**, in `lbr`, `obj`,
  `link`, `vmsimage`, `machine` (the image activator), `dbgsym`, the
  debugger, `backup`, `rms`, `isam`, `anl`, `anldisk`, `fdl`, `edt`'s
  journal, and `ods2` (`volume`, `ondisk`, `rms`). The questions were:
  - Does a field size a `make`, or the room set aside for an `append`?
  - Is a loop bounded by a count from the file?
  - Does a loop that follows links check for a cycle?
- **The run-time library's and services' arguments**: lengths that a
  user's program passes, which Go allocates for before it reads VAX
  memory. A 16-bit length (a descriptor's) is at most 64 KB and wasn't
  counted. A 32-bit one was.
- **Probes**, for the two most serious findings, as temporary tests:
  - a macro library from the testdata whose module's data block links to
    a block linked to itself: `lbr.Library.Module` reached a 19 GB heap
    within three seconds;
  - an indexed file from `testdata/idx88`'s save set whose root index
    bucket is no longer marked last and links to itself: a keyed `Find`
    of a value above every key was still running after three seconds,
    and never ends.

  LINK was tried at a whole govax: govax's own MACRO assembled
  `.BLKB ^XFFFF0000`, and LINK allocated its 4 GB image section before
  refusing the cluster with `CONFMEM`. macOS hands out an allocation
  that size without touching it, so it cost little there. Linux, with
  its default overcommit, refuses one larger than memory and swap,
  which is fatal.

### C.3 Findings

| # | Severity | Finding | Status |
| --- | --- | --- | --- |
| S2-1 | High | An indexed file's bucket chains were followed without a cycle check: one keyed `$GET` could stall the whole system | Fixed |
| S2-2 | High | A library's record and history chains were followed without a bound: reading one module could exhaust the host's memory | Fixed |
| S2-3 | Medium | BACKUP sized its buffer from a file's end of file, which the file's owner can set | Fixed |
| S2-4 | Medium | LINK allocated a cluster's whole image section, and its traceback table to any offset, before checking either | Fixed |
| S2-5 | Medium | `OTS$MOVE3`, `OTS$MOVE5`, and `EXE$WRITE` allocated a 32-bit length before reading a byte | Fixed |
| S2-6 | Medium | The debugger allocated and looped by sizes and bounds from an image's debug symbol table | Fixed |
| S2-7 | Medium | `ods2` sized the storage bitmap and QUOTA.SYS's records from unchecked fields, and followed extension headers without a cycle check | Fixed |
| S2-8 | Low | Long loops in Go didn't give up the CPU | Fixed |
| S2-9 | Low | A stream file's record has no length limit | Fixed |
| S2-10 | Info | The readers found sound | — |

**S2-1. An indexed file's bucket chains (High, fixed).** Each level of an
indexed file's tree is a chain of buckets, linked by their next pointers,
and the last one is marked last. `isam`'s keyed descent (`descend`,
`search.go`) moves sideways along a level when the key is above every
entry in a bucket. It continued until a bucket held the key or was marked
last, with no check that it had been there before. A program's keyed
`$GET`, DCL's `READ/KEY`, and every keyed lookup of a file whose chain
looped therefore never returned. That happened on the system loop, so
the whole system stopped. These followed a chain without a check as
well:
- `scanFrom` and `Walk` (keyed sequential reads, and the statistics
  that use `Walk`);
- the delete of an alternate key's entry (`change.go`);
- a put's own descent and its search for a value's last bucket
  (`split.go`'s `descendTo` and `lastFor`);
- `CheckCompression` (`compress.go`) and `Dump`.

`Check` kept a set of the buckets it had seen, and ANALYZE/RMS_FILE's
walks (`inspect.go`) were already bounded by the file's allocation. A
user forges such a file with block I/O on an indexed file of their own,
or by restoring one from a save set they wrote, and needs no privilege
for either.
*Fixed:* every walk along a level goes through one guard, `isam`'s
`chain`, which remembers the buckets it has left and refuses to go back
to one. The map is made at the first step, so a lookup that stays in one
bucket costs nothing. A loop is the file's corruption
(`isam.CorruptError`), which fails the call as the file's other damage
does. `isam`'s `loop_test.go` makes loops at the data level and the
root's level of `testdata/idx88`'s files (the tests hang with the guard
off), and `FuzzBucketLinks` rewrites any bucket's link and last mark in
them: random bytes rarely make a loop, so the other readers' fuzzing
didn't find this.

**S2-2. A library's chains (High, fixed).** A module's records are a
chain through the library's data blocks, each block naming the next.
`lbr.Library.Module` read records until the end-of-module record. A
chain that looped without one never ended, and each pass appended
records: the probe's heap passed 19 GB in three seconds. Every reader of
a library reached it:
- LIBRARY's `/EXTRACT`, `/LIST`, and the rest;
- LINK's `/LIBRARY`, MACRO's macro libraries, and HELP's `/LIBRARY`;
- `LBR$GET_RECORD` from a program.

The same shape was elsewhere in `lbr`:
- **The update history** (`history.go`) read up to 65,535 records of up
  to 64 KB each. A chain that looped returned 4 GB.
- **The updater's `newBlock`** grew the file to the header's next free
  VBN, a 32-bit field: 2 TB for a forged one.
- **Deleting a module** followed its records to their end with no bound.
- **`find`**, the updater's descent of an index, had no check for a
  cycle, nor that a block was in the file.

The DCX expansion is sound: each bit in gives at most one byte out. So
are `readIndex`, which keeps a set of the blocks it has seen, and so
`Slot`, which reads descriptors past the header's count through it.
*Fixed:* a chain that doesn't loop can't carry more bytes than the
library holds, so `Module`, the history's reader, and `DeleteData`
count the bytes they read against the file's size, and a chain past it
is `lbr.ErrChainLoop` (`ErrBadHistory` for the history; the `LBR$`
routines give `LBR$_INTRNLERR`). `find` keeps a set of the blocks it
has been to and checks each is in the file; `InsertKey` finds its path
before it counts the key, so a damaged index changes nothing. `newBlock`
takes the block past the file's end when the header's next VBN is beyond
it or names the header, and the free lists' heads are checked the same
way. `lbr`'s `chain_test.go` makes each loop (the tests hang with the
module's bound off), and `FuzzOpen` reads the history too.

**S2-3. BACKUP's buffer and a file's end of file (Medium, fixed).**
`rms.SaveFile.blocks` (`save.go`) allocated a file's used blocks, from
its end-of-file block (for a relative or indexed file, its highest
block), before reading them. The file's owner can set both to anything
with `IO$_MODIFY` and `ATR$C_RECATTR`, as on VMS. A restore also writes
a save set's record attributes whole, so it can leave an end of file
past the file's allocation. A BACKUP of such a file asked for up to
2 TB. The reverse direction was bounded by S1-7: a save set's file is
read for at most 1 GiB. That was still 1 GiB of zeros held for each
such file, more than its save set can hold.
*Fixed:* a save reads at most the blocks the file's map holds
(`mappedBlocks`, its real allocation), regardless of its record
attributes. A restore to a volume writes a file a block at a time
(`backup.File.EachBlock`), keeping only which data record holds each
block, 4 bytes a block; the missing ones are zeros. The restored
file's end of file is still the saved one, as VMS keeps it. `rms`'s
`TestSaveForgedEndOfFile` saves a file whose end of file and highest
block claim 2 TB, and `backup`'s `TestEachBlock` holds `EachBlock` to
`Data` over every save set in `testdata/backup69` and the forged file.
A restore to the host still builds the file's bytes in memory, up to
1 GiB, to convert its records; it needs host access, which the host
lock ([section 1.3](#13-the-host-lock)) keeps from remote users.

**S2-4. LINK's buffers (Medium, fixed).** LINK lays a cluster out from
its PSECTs' lengths, 32-bit fields of the objects, and allocated each
image section whole (`cluster.go`) before it checked that the cluster
fit in P0 space. A PSECT of 4 GB, which `.BLKB` makes without forging
anything, was a 4 GB allocation (C.2), and lengths whose sum passed
32 bits wrapped. In a traceback or `/DEBUG` link, `writeDST`
(`pass2.go`) grew the debug symbol table to any offset that the object's
commands set, also up to 4 GB. A repeated store of a 32-bit count
(`STO_RB`, `STO_RW`, `STO_RL`) ran billions of times, each looking for
its section, before leaving its section ended it (S2-8).
*Fixed:*
- A cluster is laid out in 64-bit sums, and one past P0 space gets no
  image sections: placing it is real LINK's `CONFMEM`, as before, with
  nothing allocated for it. The free list's check is in 64 bits too.
- An image section is held by page, a page made when a nonzero byte is
  first stored in it. A writable section's empty pages, demand-zero in
  the image, cost nothing; a read-only one's are written to the image
  as zeros, as real LINK writes them, bounded by P0 space.
- The debug symbol table may grow to 64 MB (`maxDST`), twice what the
  header's word count of its blocks can express. A larger table is an
  error.
- A repeated store is checked whole against its section (or `maxDST`)
  before any of it is made, and made 64 KB at a time.

`link`'s `sizes_test.go` links a 4 GB PSECT and two whose sum wraps
(`CONFMEM`, under 64 MB allocated), a writable PSECT of almost 1 GB
with a longword at each end (under 64 MB, an image of a few blocks),
and an object whose repeated store's count is forged.

**S2-5. 32-bit lengths from programs (Medium, fixed).** `OTS$MOVE3`
and `OTS$MOVE5`, and their JSB forms, take 32-bit lengths. They
allocated the destination's length (`otsstring.go`'s `moveLong`) before
moving a byte. `EXE$WRITE` (`corevms/file.go`), the C library's `write`,
did the same with its count, and `EXE$READ` read a host file into a
buffer of its count. A program that passed 2 GB asked for 2 GB, regardless of
the memory that it had. The 16-bit lengths of descriptors and `$QIO` buffers,
and the CLD reader's own 1 MB cap, are sound.
*Fixed:* each checks its whole range first and moves 64 KB at a time.
`moveLong` reads each page's protection, as `PROBE` does, and a range
the caller can't reach faults at its first such page, before a byte is
moved; MOVC5's own overlap rule is kept, the pieces going from the end
back when the destination overlaps the source past its start.
`EXE$READ` and `EXE$WRITE` check the buffer as a driver checks a `$QIO`
buffer (`accessible`), a buffer the caller can't reach being no
transfer, as a failing store already was. `librtl`'s `TestOTSMoveLarge`
moves 200 KB overlapping either way and fills 2 GB (under 16 MB
allocated); `corevms`'s `TestShimExeLengths` writes and reads 4 GB
(none) and 200 KB (whole).

**S2-6. The debugger and a forged symbol table (Medium, fixed).** A
FORTRAN variable's size and an array's bounds come from the image's
debug symbol table (for a FORTRAN program, comment lines of its MACRO
file), or from a descriptor the running program set. DEPOSIT to a
CHARACTER or LOGICAL variable allocated its size (`fortran.go`), up to
4 GB, and padded a string to it a byte at a time. An array section's
subscripts were listed from its bounds (`fortranref.go`), up to 2^31 of
them, and their product over several dimensions after that; an
assumed-size array's last dimension has no upper bound at all, so a
typed `A(2,1:2000000000)` did it with no forging. EXAMINE of a MACRO
array printed every element its bounds named, until a read faulted, and
`machine.ReadBytes` allocated any size that it was asked for before
reading a byte. Any user can RUN their own image /DEBUG, and write its
symbol table by hand in MACRO.
*Fixed:*
- One reference may name at most a million array elements
  (`maxElements`); past that the command fails with `DBG_INSVIRMEM`,
  as VMS's debugger fails when its own memory runs out. A triplet's
  values are counted before they're listed, and a whole array's or a
  section's elements before they're built, with the count saturating
  rather than overflowing.
- DEPOSIT refuses a CHARACTER variable longer than VAX FORTRAN's
  65,535 bytes or a LOGICAL longer than 8.
- `ReadBytes` reads a byte of each page first, failing with
  `DBG_NOACCESSR` at the first page the program can't read before it
  makes the buffer.

`debugger`'s `TestSectionTooLarge` examines sections of 2 and 4 billion
elements of an assumed-size array, `TestElementCount` counts forged
bounds, and `TestDepositForgedSize` deposits to a CHARACTER and a
LOGICAL of 4 GB. The million is govax's; `INSVIRMEM`'s text is from
VMS's debugger, unconfirmed by a probe.

**S2-7. `ods2`'s structures (Medium, fixed).** Reached through a volume
that is already damaged, or one forged by a privileged user or by
whoever made a container that the operator mounts:
- **The storage bitmap** (`volume/bitmap.go`'s `loadBitmap`, read for
  every file created or extended and for SHOW DEVICE's counts) was sized
  from the storage control block's volume size, which nothing checked
  against the container. At a cluster factor of 1 that is 512 MB.
  `AnalyzeDisk` adds five bytes a cluster, about 20 GB. govax's own
  ANALYZE/DISK_STRUCTURE (`anldisk`) takes the smaller of the volume's
  size and the container's, and doesn't call it.
- **QUOTA.SYS's records** (`volume/quota.go`) had room set aside by the
  file's end-of-file block, up to 4 billion blocks × 16 records.
- **A file's extension headers** (`volume/file.go`'s `buildFile`) were
  followed with no check of their segment numbers. A header that is its
  own extension looped forever, appending its map each time. `anldisk`'s
  stage 3 checks the segment numbers.

The index file's bitmap is sized by a 16-bit field (at most 32 MB), and
directories are bounded: an ellipsis stops at VMS's depth limit
(`rms/search.go`'s `maxDirDepth`), and back links at 64 (`acpfilespec.go`).
*Fixed* in `ods2` v0.1.40, which govax's `go.mod` now requires:
- the bitmap is for the smaller of the volume's size and the
  container's (`Container.Blocks`), as `anldisk` takes them, summed in
  64 bits; `AnalyzeDisk`'s tables follow it;
- QUOTA.SYS is read only for the blocks its map holds;
- each extension header's segment number must be one more than the
  header's before it, as VMS numbers them (`volume.ErrBadExtension`),
  which also bounds a chain at 65,536 headers.

`ods2`'s `TestOpenBitmapForgedVolumeSize`,
`TestOpenQuotaFileForgedEndOfFile`, and `TestOpenFIDRefusesExtensionLoop`
(a header its own extension, two naming each other, a number skipped)
hold them.

**S2-8. Long Go loops hold the CPU (Low, fixed).** A command gives up
the CPU only at its yield points (`vax.command.slice`), and a system
service not at all. Bounded loops that a user could make long held the
whole system for as long as they ran: LINK's repeated store, of up to
4 billion steps (S2-4); EXAMINE of an array with a forged bound (S2-6).
These ended, unlike S2-1's.
*Fixed:* the work is bounded. LINK's repeated store is checked whole
and made 64 KB at a time (S2-4), and one debugger reference names at
most a million elements (S2-6). LINK is also given its command's yield
point (`link.Options.Yield`, from `dclcmd`'s `yieldPoint`), which it
calls between the modules of its second pass and between the pieces of
a repeated store, so a large link gives the machine up as COPY does;
`link`'s `TestLinkYields` counts the calls. What still runs without
yielding is bounded by real memory, not by a field: a run-time library
move of a range the program can reach (`OTS$MOVE5` of 1 GB, as one
`MOVC5` instruction of 1 GB), and the debugger's million elements,
which take seconds at most.

**S2-9. A stream record has no length limit (Low, fixed).** `ods2`'s record
reader (`rms/reader.go`'s `nextStream`) collects a stream record's bytes
until its delimiter. A file with none is one record, however long, all
in memory: TYPE of a 500 MB stream file without a line feed holds
500 MB. The size is bounded by the file's real data (quotas, the volume)
rather than a field, so this is hardening. VMS's RMS refuses a record
longer than its buffer (`RMS$_RTB`) and its 32,767-byte limit.
*Recommendation:* stop a stream record at RMS's limit, as VMS does.
*Fixed:* `ods2` v0.1.41's `Reader.SetMaxRecord` limits a record: a
longer one is returned truncated, with `ErrRecordTooBig`, and the rest of
it is skipped to its delimiter. A Reader has no limit unless it is given one.
VMS's limit for a stream record proved larger than 32,767 bytes: VMS 7.3
read one of 32,768 whole (RMS$_RTB at a 32,767-byte buffer, with
RAB$L_STV 32768: `testdata/sum117`, case X32767). So the `$GET` reader
is given 65,535 bytes, the largest buffer RAB$W_USZ can name (`rms`'s
`maxStreamRecord`), and a record truncated there is RMS$_RTB with as much as
fits in the buffer, RAB$L_STV the length it was truncated to. What VMS
does with a longer record is unconfirmed. TYPE.EXE and every VAX program read through
`$GET`. The commands govax carries out in Go (TYPE's fallback, COPY,
SEARCH, PRINT) hold the whole file in memory anyway, as much as its
size, which the user's disk quota bounds, so one record's limit would
not lessen what they hold. `rms`'s `TestSysGet_streamRecordLimit` and
`ods2`'s `TestReaderMaxRecord` test it.

**S2-10. The readers found sound (Info).** Each of these checks its
sizes against the bytes that hold them, or is bounded by a 16-bit field:
- the object language (each record at most 64 KB);
- `lbr`'s index walk (a set of blocks seen) and DCX expansion;
- `vmsimage`'s reference and protection lists, and its global symbol
  table since S1-7;
- the image activator: 16-bit section page counts, loops that stop at
  unmapped VAX memory, and no allocation for a demand-zero section when
  paging is on;
- `dbgsym`'s records and debug module table;
- `backup`'s blocks and records since S1-7;
- `isam`'s bucket sizes (a byte, at most 63 blocks) and `Check`;
- ANALYZE/OBJECT and /IMAGE (over `obj` and `vmsimage`);
- `anldisk` (the volume's size capped by the container's, and extension
  chains checked);
- FDL's values (the FAB's and XABs' own fields, bucket sizes checked 1
  to 63);
- EDT's journal (RMS records);
- directory searches and back links (bounded);
- descriptors and `$QIO` buffers (16-bit lengths);
- the CLD reader (1 MB).

The fuzz targets S1-7 added found S1-7's three. Random bytes rarely make
a cycle, which is why S2-1 and S2-2 needed a probe written for them.

---

## Appendix D. Survey 3: tapes in a multiuser system (2026-12-22)

### D.1 Scope

govax's tape drives, `MUA0:` to `MUA3:` by default, hold reels that are
host files in simh's tape image format. A user mounts a reel as a
labeled volume, whose files RMS and DCL read and write, or foreign, for
the driver's functions. A drive can have a stacker, which attaches the
next reel of a series each time the drive unloads one.

The survey asked what a user at a remote terminal can do with these
while the host is locked (`vax.multiuser.host` false, the default):

- Which reels can they attach, create, or reach through a stacker?
- Can they make govax write to the host without limit?
- Can they reach a tape that another user has mounted?
- Can a reel's bytes, or a label's, harm the readers?

It builds on the security reviews of containers in drives, `$MOUNT`,
and SET VOLUME (multitest's `containersec191_test.go`,
`mountsec193_test.go`, and `volsec194_test.go`), and doesn't repeat
them.

### D.2 Material examined

- **Attaching reels.** SYSMAN's `CONTAINER ATTACH` of a reel, with
  `/CREATE`, `/STEP`, and `/CAPACITY`, by a name from `containers.json`
  and by a host path. The probes ran as a remote operator (`OPER`, and
  `OPER` with `SYSPRV`) under the host lock.
- **Stackers.** Each step is an attach that the stepper makes when the
  drive unloads a reel (`dclcmd/reelstep.go`). The questions were:
  - Does a step reach anything that the first attach couldn't?
  - Does it still work, and still check the list, after the operator
    who started the series logs out?
  - How many reels can one series create?
- **Writing a reel.** The driver's write functions, a labeled tape's
  files, and BACKUP to tape. The question was how large a user can make
  a reel's host file.
- **Mounted tapes among users.** An unprivileged user tried every route
  to a labeled tape that another user had mounted: DIRECTORY, TYPE,
  COPY in both directions, DCL's OPEN, F$SEARCH, F$FILE_ATTRIBUTES,
  BACKUP, INITIALIZE, SET MAGTAPE, and MOUNT. The channel paths
  (`$ASSIGN` and `$QIO` to the drive) were read in the code.
- **The host side.** `govax tape` (`internal/tapehost`), which reads and
  builds reels, and the terminal scripts' `ATTACH REEL`, which loads a
  drive out of band. The modes of the reel files govax creates.
- **The readers.** The tape image reader (`tapeimage`), the ANSI label
  parser (`ansilabel`), and the save set reader on tape (`backup`).
  Each fuzz target ran for 20 seconds.

### D.3 Findings

| # | Severity | Finding | Status |
| --- | --- | --- | --- |
| S3-1 | High | Any user could list and read the files on a labeled tape that another user had mounted | Fixed |
| S3-2 | Medium | A reel had no physical end: writes past its end of tape grew its host file without limit | Fixed |
| S3-3 | Low | A stacker series with `/CREATE` created blank reels without limit | Fixed |
| S3-4 | Info | A stacker's steps keep the authority of the attach that started the series | — |
| S3-5 | Info | Tape drives are closed to users outside the system group | — |
| S3-6 | Info | A reel attached with `/CAPACITY=0` has no end | Accepted |
| S3-7 | Info | The host-side tools and the readers found sound | — |

**S3-1. Another user's tape (High, fixed).** A labeled tape that one
user mounts is that user's alone, as a disk mounted without `/SHARE`
is. MOUNT refused a second user the drive (`DEVALLOC`), and `$ASSIGN`
refused them a channel. RMS, though, found the tape for any process.
The rule of who reaches a mounted volume (`Environment.VolumeReach`)
looked only at disks' mounts, and rms's tape lookups never asked it.
With no privilege, a user could list another user's tape with
DIRECTORY, type its files, copy them off, and write files to it. The
probe first used an empty tape, where DIRECTORY found nothing, so the
hole showed only once the tape held a file.
*Fixed:* `VolumeReach` rules a tape's mount by its owner, as it rules a
disk's. rms finds a tape for a process only through `lookupTape`, and
the Session methods that take a tape's device ask `reachTape` first.
`TestNoUncheckedVolumes` holds rms to this: every tape lookup outside
the check is named, with its reason. A second user's tries now end as
they do for a private disk, with `RMS$_DNR` and `SS$_DEVALLOC`.

**S3-2. A reel's physical end (Medium, fixed).** A reel has a capacity,
188,743,680 bytes unless the attach gives another. At the capacity the
drive reports end of tape, and writes continue, as a real reel has tape
past its end-of-tape marker. Nothing ended them. A program that wrote
records in a loop to a tape mounted foreign grew the reel's host file
until the host's disk was full. Any user who may mount a drive can do
this.
*Fixed:* a reel has a physical end, a tenth of its capacity past it,
and at least 1 million bytes (`tapeimage`'s `PhysicalEnd`). A write
that would pass it fails with nothing written. The driver gives
`SS$_ENDOFTAPE` with a byte count of 0, as a real drive does when the
tape runs off its reel.

**S3-3. A stacker's blank reels (Low, fixed).** With `/CREATE`, a
stacker creates each next reel of its series that doesn't exist. Every
DISMOUNT steps the drive, so a user who may mount it could create one
blank reel after another, without limit. Past 99, the number in the
name widened (`set_100.tap`). Only a series that an operator started by
host path, or that the host user started on the command line, could do
this. A series from the container list ends at the first name that the
list doesn't have.
*Fixed:* a series creates at most 99 blank reels. The step after the
99th ends the series, and the operators are told why. To continue, the
operator attaches the next reel with `/STEP/CREATE` again.

**S3-4. A stacker's authority (Info).** Each step is decided by the
rules of the attach that started the series:
- A series from the container list stays in it. Each step reads the
  list again, and a name that the list doesn't have, or a list that
  can't be used, ends the series.
- A series by host path was let through the host gate by its first
  attach. A step changes only the number in the file name, so it
  reaches only a file in the same directory.
- A series from the command line (`--attach-step`) is the host user's.

A series continues after the operator who started it logs out, because
the stacker belongs to the drive. The probe confirmed this: the next step
read the list again, loaded the next listed reel, and ended the series
at a name that the list lacks.

**S3-5. Tape drives' protection (Info).** The tape drives' template is
a disk drive's, `S:RWPL,O:RWPL,G:R,W`, with the owner [SYSTEM]. A user
outside the system group, without `SYSPRV`, can't mount or initialize a
tape until the operator opens a drive. A user who may mount a drive may
write a reel up to its physical end (S3-2).

**S3-6. A reel without an end (Info, accepted).** `/CAPACITY=0`, or
`vax.tape.capacity` set to 0, gives a reel no end of tape and so no
physical end, as simh's `CAPACITY=0` does. Its writes grow its host
file without limit. That is the operator's choice, made at the attach.
Don't give a drive with such a reel to users you don't trust with the
host's disk.

**S3-7. The host-side tools and the readers (Info).** These were found
sound:
- `govax tape` is a command that the host user types. No VAX process
  reaches `internal/tapehost`: only `cmd/govax` imports it
  (`TestOnlyCommandLine`).
- The terminal scripts' `ATTACH REEL` loads a drive through a host
  task. Only the script engine posts one, in a script that the host
  user runs (`govax --script`). Nothing a VAX process does posts a
  host task.
- govax creates reel files 0600: `CONTAINER ATTACH/CREATE`, a stacker's
  blank reels, and `govax tape create`.
- The fuzz targets of `tapeimage`, `ansilabel`, and `backup` found no
  fault in the code. `FuzzFileSpec`'s own check was out of date: it
  refused a relative version (`;-1`), which a file specification for a
  tape may have. The check was corrected.

### D.4 Actions taken

| Finding | Change | Tests |
| --- | --- | --- |
| S3-1 | `VolumeReach` rules tape mounts; rms's `lookupTape` and `reachTape`; the guard covers tape lookups | multitest's `TestTapeSecurity203Private`, rms's `TestNoUncheckedVolumes` |
| S3-2 | `tapeimage`'s `PhysicalEnd`; rms's `TapeEOT` outcome for a refused write; the driver's `SS$_ENDOFTAPE` with a count of 0 | tapeimage's `TestPhysicalEnd`, rms's `TestTapeUnit_physicalEnd` |
| S3-3 | `maxStackerCreated`, 99 blank reels a series | sysman's `TestContainerStepCreateLimit` |
| S3-4 | None needed | multitest's `TestTapeSecurity203StepAfterLogout`, `TestTapeSecurity203HostLocked` |
| S3-7 | `FuzzFileSpec`'s check | the fuzz targets |

## Appendix E. Survey 4: the vault (2026-12-22)

### E.1 Scope

The vault (`--vault`, `vax.vault.*`; `docs/USING-TAPES.md`, section 9)
is govax's automated operator for tapes. When MOUNT, BACKUP, or a
volume set asks for a volume by its label, the vault creates or loads
the user's container of that label from a host directory and answers
the request. It writes host files for users whose processes the host
lock (`vax.multiuser.host` false) keeps from the host. The survey
asked:

- Can a user make the vault create, read, or write a host file outside
  its directory, or another user's?
- Can a user reach another user's reels through it?
- How much of the host's disk can a user make it fill?
- Can its actions or its name be used to mislead the operators?
- Does the VAULT command show or change more than the user's own?

It builds on Survey 3, whose findings for reels and drives apply to the
vault's reels too, and doesn't repeat them.

### E.2 Material examined

- **Names and paths.** `internal/vault` turns a username and a label
  into a path: names of A to Z, 0 to 9, `_`, `$`, and `-` only,
  uppercase, a reel's label up to 6 characters and a disk's up to 12, a
  username up to 12. Every path was checked to stay inside the user's
  subdirectory (`TestPathStaysInside`), and `FuzzPath` ran for 10
  seconds. Listing and deletion take regular files only, never a link.
- **Whose reels.** The vault looks only in the subdirectory of the user
  whose process made the request, and the VAULT command only in the
  user's own.
  `VAULT SHOW/USER` and `/ALL` were tried without OPER.
- **Drives.** A request for a drive that the user may not use was
  tried with MOUNT and BACKUP (multitest's
  `TestVaultDriveProtection204`). The vault's loading was read for which
  reels it takes out of a drive (`dclcmd/vault.go`'s `vaultMakeRoom`).
- **The host's disk.** The limit, the capacity of the reels the vault
  creates and loads, and `VAULT CREATE`, which creates reels at a
  user's word.
- **As an operator.** The vault's messages and answers, and an account
  named VAULT. A wrong reel under a guessed label, and a request made
  again after it is refused.
- **The files' modes.** The directories and reels the vault creates.

### E.3 Findings

| # | Severity | Finding | Status |
| --- | --- | --- | --- |
| S4-1 | Medium | A reel in the vault could have no end, and the limit times the capacity is large by default | Fixed, and guidance |
| S4-2 | Low | On a shared drive, one user's request or mount could take another's reel before it was mounted | Fixed |
| S4-3 | Low | An account named VAULT would send messages that look like the vault's | Accepted |
| S4-4 | Info | A new account with a departed user's name gets their reels | Accepted |
| S4-5 | Info | The vault's host files stay in its directory and are owner-only | — |
| S4-6 | Info | A user reaches only their own reels, and only in drives they may use | — |
| S4-7 | Info | A refused reel isn't loaded again for the same wait | Fixed |

**S4-1. The host's disk (Medium, fixed, and guidance).** The vault
gave its reels `vax.vault.capacity`, or by default the capacity that a
reel attached without `/CAPACITY` gets. With `vax.tape.capacity` set to
0, that is none, and a reel in the vault grew its host file for as long
as a program wrote to it. The vault now never gives a reel no end:
`vax.vault.capacity` takes 1 or more, and with it unset, a reel gets
`vax.tape.capacity`'s capacity, or a TU81's when that is 0
(`VaultReelCapacity`). A user can still fill `vax.vault.limit` reels,
100 by default, of that capacity: 100 TU81 reels are about 19 GB. On a
host with many users, lower the limit or the capacity, as [section 3.2](#32-user-permissions)
describes.

**S4-2. A shared drive (Low, fixed).** When the vault loaded a reel
for one user's request, the reel was idle in the drive until that
user's process mounted it. In that moment, two things could take it
from them:

- Another user's request for the same drive, served then, took the
  reel out and loaded their own. The first user's MOUNT or BACKUP then
  found the other reel, refused it by its label, and asked again or
  failed.
- Another user's mount already waiting on the drive woke for the new
  reel. A MOUNT failed on its label (INCVOLLABEL), and a BACKUP's
  first reel, mounted foreign, was mounted, leaving the first user's
  MOUNT refused (DEVMOUNT).

No data crossed: every path checks the label, and a BACKUP asks before
it writes over a reel with another label. Now the vault holds a reel
it loaded for a request for that process (a hold) until a volume is
mounted from it, the process ends, or a minute passes. Another user's
request for the drive waits for the hold to end, and another user's
mount waiting on the drive doesn't wake for a reel held for someone
else. Once the first user's volume is mounted, the others are refused
as for any drive in use. The minute is for a requester that never
mounts; a drive for each user remains the better arrangement, as
Survey 3's S3-5 advises for tapes in general.

**S4-3. An account named VAULT (Low, accepted).** The vault's messages
to the operators show "Message from user VAULT". An account named VAULT,
sending `REQUEST`s, would show the same words. The vault's answers to
requests come from the operator `_NODE$VAULT:`, which is no terminal,
and its messages begin with the word VAULT. Don't create an account
named VAULT.

**S4-4. A departed user's reels (Info, accepted).** The vault knows a
user by name. If an account is removed and another made with the same
name, the new account owns the old one's reels. When you remove an
account, remove its subdirectory of the vault too, or keep its reels
elsewhere.

**S4-5. The vault's host files (Info).** The vault makes each user's
subdirectory 0700 and each reel 0600, and writes nowhere but its
directory. A user names only a label, which the vault checks against
its rules, never a host path. The host lock is not weakened: a user
can put no file on the host but a reel in their own subdirectory, of
the vault's capacity, and read none but their own reels, through
the drive.

**S4-6. Whose reels, which drives (Info).** The vault serves a request
only from the subdirectory of the user whose process made it, and the
VAULT command acts only on the user's own, except `SHOW/USER` and `/ALL`,
which need OPER. A drive's protection is checked before any request is
made, so the vault loads nothing in a drive the user may not use. A
reel that someone else loaded is never taken out.

**S4-7. A wrong reel loaded again and again (Info, fixed).** For a set
mounted with one label, the vault names a later volume by BACKUP's
rule. If the reel of that name is not the set's volume, the tape ACP
refuses it and asks again. The vault would have loaded the same reel
for each request, without end. It now leaves a request made again
after a refused reel to a person (`vaultNeed`).

### E.4 Actions taken

| Finding | Change | Tests |
| --- | --- | --- |
| S4-1 | `ParseVaultCapacity` (1 or more), `VaultReelCapacity` for every load and create | dclcmd's `TestParseVaultValues`, `TestVaultReelCapacity` |
| S4-2 | The vault's holds (`vaultHold`, `VaultHeldForAnother`), a container marked when a volume is mounted from it (`rms.Attachment`'s `Used`) | multitest's `TestVaultSharedDrive204` |
| S4-5 | None needed | vault's `TestPathStaysInside`, `FuzzPath` |
| S4-6 | None needed | multitest's `TestVaultDriveProtection204`, `TestVaultCommand204`, `TestVaultMount204` |
| S4-7 | `vaultNeed` gives no need after a refused reel | multitest's `TestVaultVolumeSet204` |

---

## Appendix F. Survey 5: host locks (2026-12-27)

### F.1 Scope

govax locks each container in a drive, and its other host files, against
other govax programs on the host, and tells the console and a host log
when a lock keeps it from something ([section 4.4](#44-file-locks)). The survey asked:

- What can a remote user learn of the host from a refusal?
- Can a user cause a refusal for others, or fill the console or the host's
  disk with reports?
- Can a container still be written by two programs, or written over while
  it is in use?
- Can the records of who holds a lock, or the log, be used against govax?

It is not about the host account itself, which can do anything to these
files ([section 2.4](#24-other-host-accounts)).

### F.2 Material examined

- **What the user is told.** Every message made from a refused lock was
  traced from its source. A container was held by another program, and
  the queue manager's lock too, while two remote users, an operator and
  SYSTEM with every privilege, asked for them five times each with every
  operator class enabled. Their terminals and `OPERATOR.LOG` were searched
  for the host's paths, the process ID, and the profile
  (`TestLockSecurity207`).
- **Every opener of a container**: attaching, mounting, INITIALIZE, the
  analyses, the tape commands, the probes' exchange volumes, the vault,
  and the stackers, each run against a container that was held.
- **The reports.** How often they repeat, what decides that two are the
  same, and what a file's name can write to the console or the log.
- **The records and the log**: their modes, their sizes, what is done with
  a damaged record or one left by a crash.
- **Waits.** Where govax waits for a lock instead of being refused.

### F.3 Findings

| # | Severity | Finding | Status |
| --- | --- | --- | --- |
| S5-1 | Medium | Two govax programs could write one container, and INITIALIZE/CONTAINER could write over one in use | Fixed |
| S5-2 | Low | A file spelled in many ways was reported each time | Fixed |
| S5-3 | Low | A host account that may read a container can lock it | Accepted, guidance |
| S5-4 | Info | A wait for a lock stops the whole system | Accepted |
| S5-5 | Info | A file system without locks protects nothing | Accepted, reported |
| S5-6 | Info | A remote user learns that a file is in use by another govax | Accepted |
| S5-7 | Info | Nothing else of the host reaches a remote user | — |
| S5-8 | Info | The records and the log are owner-only, bounded, and decide nothing | — |

**S5-1. Two writers (Medium, fixed).** Only the system volume was
locked. Any other container could be mounted for writing by two govax
programs, each writing its own picture of the volume, which damaged it
within a few files. INITIALIZE/CONTAINER wrote over a container that was
mounted, in the same session or another, and VAULT DELETE and the `govax
tape` commands changed one another program had. Each now takes the
container's lock first and is refused if it is held. INITIALIZE also asks
its own session's drives, which holds where the host has no locks.

**S5-2. Many reports (Low, fixed).** A repeated refusal is reported once
in five minutes, so that a user can't fill the console. The rule compared
the path as it was typed, so a user allowed to name host files could have
one file reported any number of times, as `./A`, `././A`, and so on. It
now compares the full path. The log starts anew past 1 MB and keeps one
old copy.

**S5-3. A lock from another account (Low, accepted).** On macOS and Linux
a file that a program can open for reading can be locked by it. Another
host account that may read a container could hold its lock and keep govax
from mounting it. govax makes containers 0600, and a multiuser system
checks them at its start ([section 4.3](#43-permission-checks-at-start)), so this needs a container that
was shared on purpose.

**S5-4. Waits (Info, accepted).** A change to the authorization or queue
file waits for another govax's change to end, and nothing else in the
system runs meanwhile. Only a program of the host account can hold those
locks for long. A wait of five seconds is reported to the host log and to
standard error, with the process that holds the lock.

**S5-5. No locks (Info, accepted, reported).** Refusing a container on a
file system that has no locks would make it unusable, so govax continues
and reports it.

**S5-6. That a file is in use (Info, accepted).** The user's message states
"in use by another govax session". It is about a container the user may
name already, by a host path or a name in the container list, and without
it the refusal would make no sense.

**S5-7. What a remote user sees (Info).** No path, process ID, or profile
reached either remote user. The reports are not operator messages, so no
operator class and no `OPERATOR.LOG` has them.

**S5-8. The records and the log (Info).** Both are made owner-only. A
record is read only after a lock is refused, to a limited size. A damaged
one is skipped, and one whose process has ended is deleted. Control
characters in what they name are shown as `?`, so that a file's name can't
write to the console's terminal or make a false line in the log.

### F.4 Actions taken

| Finding | Change | Tests |
| --- | --- | --- |
| S5-1 | A lock held by each attachment (`rms.MountTable.claim`), `hostlock.Guard` | rms's `TestContainerLock`, dclcmd's `TestMountContainerBusy`, `TestInitializeContainerBusy`, `TestVaultBusy`, sysman's `TestContainerStepBusy`, cmd/govax's `TestHostCommandsBusy` |
| S5-2 | Reports compared by full path (`hostdiag`'s `full`) | hostdiag's `TestLocked`, `TestLockedSpellings` |
| S5-7 | None needed | multitest's `TestLockSecurity207` |
| S5-8 | None needed | hostlock's `TestHolders`, `TestHoldersDamaged` |

---

## Appendix G. Survey 6: a review of the guide against the code (2026-12-27)

### G.1 Scope

Each of the first five surveys examined one area. This survey reviewed
the guide itself, sections 1 to 7, against the code. It asked:

- Is each statement of the guide still true?
- Which risk surfaces does the guide omit? The review looked in
  particular at the insulation of the host from govax, at the SSH and
  web listeners, and at the host files and their modes.

This survey differs from the others in its method. Its findings come
from reading the code. None was confirmed by a probe at a running
system, and none was fixed when the survey ended. Each finding states
what was read. A probe for each finding is the first step of the work
that follows, and G.3 and G.4 record that work for each finding.

### G.2 Material examined

- **The guide.** Every statement in sections 1 to 7 that the code can
  confirm, including the password hashing parameters, the pending
  limits, the headers of the web server and its use of HTTPS, the
  reading of `X-Forwarded-For`, and the modes in [section 4.1](#41-files-and-their-modes).
- **The configuration.** Each key that HELP CONFIGURATION KEYS
  documents, for whether it bears on security and whether the guide
  names it.
- **Host files.** Every place in `cmd` and `internal` where code other
  than tests creates or changes a host file or directory, with its
  mode, and the permission check at start (`cmd/govax/hostmodes.go`).
- **Commands.** The commands that a remote session is refused: the
  operator commands (`dclshell/operator.go`), the commands of process 1
  (`dclshell/subcli.go`), and the commands that change the
  configuration (every call of `settings.Set`).
- **The host gate** (`corevms/hostaccess.go`), and the files that a
  local process runs and a remote user could change: the login
  procedures (`dclshell/dclloginproc.go`), the startup procedures, and
  the protection of the files of the system volume
  (`sysvol/profile.go`).
- **The SSH listener** (`sshline/server.go`, `line.go`):
  authentication, requests, limits, and window sizes.
- **The web listener** (`webline/server.go`, `redirect.go`,
  `certificate.go`, and `cmd/govax/webtls.go`): timeouts, limits, TLS,
  headers, origins, hosts, and proxies.
- **Operator messages** (`corevms/opcom.go`, `operator.go`) and the
  headless log (`cmd/govax/headless.go`).

### G.3 Findings

| # | Severity | Finding | Status |
| --- | --- | --- | --- |
| S6-1 | Medium | Operator messages carry a user's text unfiltered, to the operator's terminal and the headless log | Fixed |
| S6-2 | High | A privileged remote user can reach the host through the files that local sessions and the system start run | Closed by `vax.multiuser.unprivileged`; open by default, with guidance |
| S6-3 | Low | An SSH client's window width has no upper bound | Fixed |
| S6-4 | Low | `SHOW EDITOR` shows the host editor's command and scratch directory to every user | Fixed |
| S6-5 | Info | `vax.messages.cause` adds Go error text, host paths included, to messages at every terminal | Accepted, with a warning |
| S6-6 | Low | The permission check at start examines modes only, and omits some files outside the root | Fixed |
| S6-7 | Low | On Windows the checks of modes and of the root account have no effect | Fixed, with a limit; checked on Windows by the author |
| S6-8 | Medium | The web server limits neither its page connections nor the time of a reply | Fixed |
| S6-9 | Low | The command histories keep passwords that are given on a command line | Fixed |

**S6-1. Operator messages carry a user's text (Medium, fixed 2026-12-28).** The
`$SNDOPR` service, which the REQUEST command calls and any program may
call, takes its message text as bytes from the caller's buffer
(`serviceSysSndopr`, `corevms/operator.go`). `opcomSendLogged`
(`corevms/opcom.go`) sends that text unchanged to every enabled
operator terminal and to `OPERATOR.LOG`. On a headless system it passes
the text to `System.ConsoleLog`, which `eventLog`
(`cmd/govax/headless.go`) writes to standard output after the time,
with no check of its characters. The console is enabled for most
operator classes from the start.

An unprivileged user can therefore do what S1-5 and S1-6 closed by
other routes. A message that holds escape sequences reaches the
operator's host terminal. A message that holds a line break, followed
by text in the form of a log line, puts a false line in the headless
log, such as an `authentication failed ... from ADDRESS` line that
makes a log-driven blocker ban another person's address. VMS also
delivers such text to its operator terminals. The difference is that
the console of govax is a terminal of the host, and that the guide
recommends rules that act on the log.
*Recommendation:* replace the control characters in the text of a
message, as `breakin.SafeUsername` and `hostdiag` do for theirs, at
least for the console and the headless log, and write each line of a
message to the log with a mark that a user can't produce.
*Fixed:* the probe is a program with no privilege that calls `$SNDOPR`.
Its text set the title of the operator's window, cleared the screen,
and, on a headless system, began a line of the log with
`authentication failed for SYSTEM from 10.0.0.9`. Three changes closed
it.

- OPCOM replaces the control characters in every line of every message
  that it sends or logs (`opcomLines`). A tab becomes a space, and each
  other character of the C0 set, DEL, and the C1 set becomes `?`. The
  replacement is in OPCOM and not in `$SNDOPR`, because the text of a
  request is not the only text that a user chooses. A MOUNT comment, a
  process name, and a file name in a security alarm reach the operator
  in the same way. A line feed remains a line break, as programs use
  it.
- The headless log applies one rule to every text that it receives
  (`logText`). Each line of an event after the first begins with 4
  spaces, and a control character becomes `?`. Only govax begins a line
  with a time.
- A username in the events of the break-in Checker is one word
  (`breakin.SafeUsername` replaces spaces too). The work on this
  finding found that a client could state the username
  `X from 10.0.0.9` before any login, and the log line then named two
  addresses.

At an operator terminal, a message can still hold line breaks, so a
user can write lines under the OPCOM banner that look like a second
message. VMS allows the same. Whether the OPCOM of VMS replaces control
characters is not confirmed (`docs/DEVIATIONS.md`).

**S6-2. The host, by way of a local session (High, closed by a key 2026-12-28, open by default).** The host
lock refuses the host to a remote job's processes
(`Environment.hostLocked`). It decides by the origin of the process
that asks. It does not consider who wrote the file that a local process
runs. Local processes run files that the VAX holds:

- A login runs the procedure that `SYS$SYLOGIN` names, a system logical
  name that `STARTUP.COM` defines in executive mode, and then the login
  procedure of the account (`dclshell/dclloginproc.go`). A console
  login is local.
- The verbs TYPE, MOUNT, and DISMOUNT run images from the system volume
  (`TYPE.EXE`, `VMOUNT.EXE`, `DISMOUNT.EXE`), and those images call the
  run-time library images in `SYS$SHARE`.
- The system start runs `STARTUP.COM` and `SYSTARTUP_VMS.COM`.

The files of the system volume belong to [1,4] with the protection
`S:RWED,O:RWED,G:RE,W:RE` (`sysvol/profile.go`), so an unprivileged
user outside the system group can't change them. A remote user can
change them, or redirect the names that find them, with any of the
following:

- `SYSPRV` or `BYPASS`;
- a UIC group of `vax.sysgen.maxsysgroup` or lower, with no privilege;
- `SYSNAM`, by a new definition of `SYS$SYLOGIN` or of a system
  directory's name;
- `LOG_IO` or `PHY_IO`, by writing the blocks of the volume;
- kernel mode (`CMKRNL`), which gives every privilege, and which in
  principle can also change the memory and page tables of a local
  process directly.

The commands that such a user plants then run in the operator's
session, as the operator's account, with the host open. The guide
stated that a remote user reaches nothing on the host "whatever their
privileges", and that `CMKRNL` "can't cross the host lock". Both
statements were true of the user's own processes only, and the guide
now describes the indirect route (sections 1.1, 1.3, and 2.3) and names
the privileges in its best practices.
*Recommendation:* write a probe for each route first. Then consider
which of the routes govax should close, for example by running a
console session's system login procedure and the system images only
from files that the system volume's manifest still matches, and by
telling the operator at a console login when one does not.
*Probed 2026-12-28:* multitest's `TestSecurity6HostByLocalSession` has
a probe for each of 6 routes. In each probe, a remote user is first
refused a copy of a host file. The user then plants that copy command.
A second account logs in at the console and enters no command of its
own. The host file is then in a directory that the remote user reads.
All 6 routes work in a system with the default configuration:

| Route | What the remote user holds | What the user changes | Who logs in at the console |
| --- | --- | --- | --- |
| The system login procedure | `SYSPRV` | A new version of `SYS$MANAGER:SYLOGIN.COM` | SYSTEM |
| The same file | A UIC in group 1, and no privilege | A new version of `SYS$MANAGER:SYLOGIN.COM` | SYSTEM |
| The name of the procedure | `SYSNAM` | `SYS$SYLOGIN` in the system table, defined to name a file of the remote user | SYSTEM |
| The login procedure of the account | Nothing that the remote session uses. The account is authorized `SYSPRV` | `LOGIN.COM` of its own account, which enables `SYSPRV` | The same account |
| A group logical name | `GRPNAM` | `SYS$SYLOGIN` in the group table | An account of the same group that is authorized `SYSPRV` |
| The login procedure of a group member | `GRPPRV` | `LOGIN.COM` of the other account | An account of the same group that is authorized `SYSPRV` |

The last 3 routes came from the work on the probes. The fourth route
shows that a privileged account must not log in both remotely and at
the console. An account with no privilege that does so reaches nothing,
because a multiuser system requires `SYSPRV` for the host even at the
console.

`BYPASS`, `LOG_IO`, `PHY_IO`, and `CMKRNL` have no probe of their own,
because each reaches the same files with more work. The images that the
verbs run and the startup procedures have no probe either. They are
files of the same volume with the same protection.

*The choices.* The routes are not faults in a check. They follow from 2
facts. The console session trusts the system volume. These privileges
have the same meaning on govax as on VMS. Closing the login procedure
alone would not help, because the next command of the operator runs a
verb from the grammar, or an image, that the same user can replace. The
choices were the following:

1. **Record where a file came from.** A file or a logical name that a
   remote job creates or changes carries a mark. The host is closed to
   a process while it runs a marked procedure or image, as it is closed
   to a remote process. The mark must survive in the volume, and a
   remote user must not be able to remove it. This choice closes the
   routes through files and names. It does not close `LOG_IO`,
   `PHY_IO`, or `CMKRNL`, which write below the file system. It is the
   largest change, and it changes the data that the volume stores.
2. **Keep the accounts that hold these privileges from remote logins,
   under a key.** This choice closes every route. It also ends remote
   administration, so it can't be the default.
3. **Accept the routes, and report them at each start.**

*Decided and done 2026-12-28:* choice 2, as the key
`vax.multiuser.unprivileged` ([section 2.3](#23-privileged-users)). Choice 1 is a candidate phase
(`planning/PLAN.md`, "Origin marks"). The key is false by default, so
the finding stays open for a system that does not set it.

When the key is true, govax refuses a remote login to an account that
holds any of 15 privileges, authorized or by default, or whose UIC
group is `MAXSYSGROUP` or lower (`corevms/remoteprivilege.go`,
`RemoteRules.Refuses`). The 15 privileges are the 13 privileges of the
category "All" in the *Guide to System Security* (Appendix A of the
OpenVMS VAX 6.0 edition), with `GRPNAM` and `GRPPRV`, which the fifth
and sixth probes showed to be routes. The rule is applied in 3 places:

- The password check of both listeners applies it
  (`RemoteRules.Check`, from `newChecker` in `cmd/govax`). The refusal
  has the same cost as any other refusal, and the client can't
  distinguish it from one.
- The start of a remote session applies it (`StartInteractive`), which
  covers every way of starting a session.
- The start of a batch job that a remote process submitted applies it,
  and so does `$CREPRC` for a detached `LOGINOUT` of a remote process.
  Each ends with `LGI$_RESTRICT`, the VMS condition for a login class
  that an account may not use.

As a second defense, `LogIn` removes the 15 privileges from the
authorized and default masks of every login of a remote job
(`withholdRemote`). At present, an account that holds one of them never
reaches that code. The masking protects a login path that a later
change adds without the refusal.

An earlier form of the key admitted the account without the
privileges. The fourth probe showed why that is not enough. The remote
session writes the files of its own account, and the console login of
the same account runs them with the privileges.

*Tests:* multitest's `TestSecurity6HostUnprivileged` runs the 6 routes
with the key true. Each remote login is refused with
`LOGIN-F-RESTRICT`, and the console login fetches nothing. The test
fails when the refusal is disabled.
`TestSecurity6ConsoleKeepsPrivileges` verifies the logins that the key
does not affect. An account with `OPER` logs in remotely and holds the
privilege, and an account with `SYSPRV` enables the privilege at the
console. In `corevms`, `TestRemoteWithheld`, `TestRemoteRules`,
`TestLogInRemoteUnprivileged`, and `TestRemoteLoginRefusal` verify the
rule. In `cmd/govax`, `TestSecurity6UnprivilegedListener` starts a
whole govax and logs in over SSH. SYSTEM is refused with the correct
password when the key is true, and is accepted when the key is false.
`TestSecurity6UnprivilegedAuthenticator`, `TestSecurity6RemoteWarning`,
and `TestStartNotices` verify the check and the messages at the start.

*Not examined:* a route through `VOLPRO` or `SYSGBL`, which a remote
account keeps when the key is true. The table and the access mode that
the VMS login uses to translate `SYS$SYLOGIN` are not confirmed. govax
translates the name in the same way as any file name, so it finds a
group or job name before the system name.

**S6-3. An SSH window's width (Low, fixed 2026-12-28).** A browser's
terminal is held to 511 columns (`webline/line.go`, `maxColumns`). The
SSH listener takes the 32-bit width of a `pty-req` or `window-change`
request as the client sends it (`sshline/server.go`), and
`Terminal.refreshChars` (`corevms/termchars.go`) stores it as the
device buffer size of the terminal. RMS sizes the buffer of a terminal
read from that width (`rms/terminal.go`, `terminalBuffer`), and the
screen-oriented commands lay out their output by it. The survey did not
trace what a width of several billion costs. If any of those users
allocates by the width, one logged-in user can end govax, which would
make this finding High.
*Recommendation:* hold an SSH window to the limits of the web line. Then
probe the widest window that remains.
*Fixed:* the probe asked for a window of 4,000,000,000 columns by 70,000
rows, at the login and by a window change. Nothing failed, so the
severity stays Low. `$GETDVI` reported a width of -294967296, SHOW
TERMINAL reported 10240, and the page length was 112, because each used
a different part of the number. HELP wrote its list of topics as one
line. The SSH listener now holds a window to 511 columns by 255 rows
(`windowSize`). The terminal itself bounds the size that its line
reports to the same limits (`corevms`, `boundSize`), so a line of any
other kind is bounded too.

**S6-4. SHOW EDITOR (Low, fixed 2026-12-28).** S1-10 made `F$CONFIG`
require `SYSPRV` in a multiuser system, because the configuration names host
paths and commands. SET EDITOR is an operator command, but SHOW EDITOR
is open to every session (`dclcmd/edit.go`, `ShowEditor`). It displays
`vax.editor.default`, `vax.editor.command`, and the scratch directory,
which is a host path.
*Recommendation:* hold SHOW EDITOR to the gate of `F$CONFIG`
(`ConfigAllowed`), or show a remote session the default editor only.
*Fixed:* the probe confirmed the finding. SHOW EDITOR now displays the
command and the scratch directory only to a process that the gate of
`F$CONFIG` allows. It displays the default editor to every user, because
a user needs to know which editor EDIT runs.

**S6-5. Go error text in messages (Info, accepted 2026-12-28, with a warning).** With
`vax.messages.cause` true, a message that govax creates from a host
error is followed by the Go text of that error (`-GOVAX-I-CAUSE`). The
switch is one for the whole process (`vmserrors.ShowCause`), so remote
terminals receive the text too, and the text of a host error usually
names a host path. The key is false by default and is for finding
faults. The guide now lists it in [section 3.2](#32-user-permissions).
*Recommendation:* show the cause only to a process that the host gate
allows, or warn at the start of a system that listens with the key
true, as `%GOVAX-W-HOSTOPEN` does.
*Accepted:* the key stays one switch for the whole of govax. A message
is made into text by the error itself (`VMSError.Error`), which has no
process to ask, so a cause for some processes and not others would
need every place that displays an error to pass the process along. The
key is false by default, and the operator who sets it is looking for a
fault. A system that listens now issues `%GOVAX-W-CAUSEOPEN` at its
start while the key is true (`cmd/govax/warnings.go`), so the choice is
not made by accident. No probe of the text at a remote terminal was
written.

**S6-6. The limits of the permission check (Low, fixed 2026-12-28).**
`checkHostModes` (`cmd/govax/hostmodes.go`) examines the mode bits of
each place. It does not examine the owner of a file, or the directory
that holds a container outside the root, where another account that
can write the directory can replace a container of mode 0600. Its
places are `~/.govax`, the root, the authorization and queue files, the
mounted containers, and the listed containers
(`multiuserHostFiles`). It omits the following when they are outside
the root: the vault directory (`vax.vault.path`), the print queue
directories (`vax.printer.*.queue`), the page file
(`vax.sysgen.paging.file`), and the file that `vax.startup.procedure`
names. The last matters most, because govax runs that procedure as
SYSTEM, with the host open, at every start. A startup procedure that
another host account can write gives that account the host user's
files. The guide now states these limits in [section 4.3](#43-permission-checks-at-start).
*Recommendation:* add those four places to the check, and report a
file whose owner is not the host user.
*Fixed:* the probe started a headless system whose startup procedure
was a host file of mode 0666 in a directory of mode 0777, outside the
root. The procedure ran as SYSTEM and the start reported nothing. The
check now covers the 4 places (`multiuserHostFiles`,
`multiuserHostTrees`). It reports a place that belongs to another host
account (`%GOVAX-W-HOSTOWNER`). It also reports each directory above a
place that lets another account replace what the directory holds
(`%GOVAX-W-HOSTDIR`), which answers the container of mode 0600 in a
directory that others can write. The owner is read through a new leaf
package, `internal/hostowner`.

The work found one more exposure of the same kind. A printer with no
`vax.printer.*.queue` key keeps its files in a directory with a known
name in the temporary directory of the host, and `MkdirAll` accepts a
directory that another account made there first. `hostprint` now puts
no file in a queue directory that belongs to another account
(`ErrQueueOwner`), and the job fails as any job does whose host file
can't be written.

**S6-7. Windows hosts (Low, fixed 2026-12-28, with a limit).** Survey 1 listed Windows
hosts as not examined. This survey read the checks, and did not run
them on Windows:

- The mode checks of the SSH host key, the web key, and
  `containers.json` return at once on Windows, as their comments state.
- `checkHostModes` has no such test. Go reports a mode of 0666 for a
  writable file on Windows, and its `Chmod` there changes only the
  read-only attribute. The check would therefore report a repair of
  every file at every start, and repair nothing.
- `checkRunAsRoot` tests for an effective user id of 0, which Windows
  never reports, so an administrator's start is not refused.

The guide now states in [section 4.1](#41-files-and-their-modes) that these protections are those
of macOS and Linux.
*Recommendation:* skip `checkHostModes` on Windows, report in one line
that it was skipped, and decide whether govax should examine the access
control lists there.
*Fixed:* a multiuser system on Windows no longer runs `checkHostModes`.
Its start reports `%GOVAX-I-NOMODECHECK` in one line instead
(`hostHasModes`). The root check now asks each host its own question
(`runsAsRoot`). On Windows the question is whether the process runs
elevated, with the full rights of an administrator, and such a start
is refused without `--allow-root`. An ordinary process of an
administrator under User Account Control is not elevated, and starts.

These changes were built for Windows and their logic is tested on
macOS and Linux. The author ran the check on Windows on 2026-12-28. The
start reported `%GOVAX-I-NOMODECHECK`, and an elevated start was
refused without `--allow-root`.

*Limit:* govax does not examine Windows access control lists. Whether
it should is undecided. Until then, the protection of the host files
on Windows is the access control list of the directory that holds
them, as [section 4.1](#41-files-and-their-modes) states.

**S6-8. Connections to the web server (Medium, fixed 2026-12-28).** The
pending limits (S1-8) count connections that have been upgraded to a
terminal. The HTTP server beneath them (`webline/server.go`) sets a
time limit for a request's headers (10 seconds), an idle limit (60
seconds), and a header size. It sets no limit on the number of
connections, and no time limit for writing a reply. A client can open
many connections, and can read each reply as slowly as it likes. Each
connection holds a file descriptor of the govax process, and a process
with none left can open no container, host file, or connection for
anyone. The SSH listener is not affected in the same way, because it
counts every connection from its accept.
*Recommendation:* limit the connections of the web listener in all and
by address, as the pending limits do, and set a write time limit for
the page's files. Until then, the remedy is the firewall or proxy that
[section 6](#6-best-practices-a-deployment-that-is-safe-to-open) already recommends.
*Fixed:* the probe opened connections that sent nothing. The server
took every one, and held each until the 10 seconds for a request had
passed. The server now counts each connection from its accept
(`webline/connlimit.go`), in all and by address (an IPv6 address by its
/64 network), and closes one past a limit at once, with no reply. The
limits are `vax.web.connections` (256) and `vax.web.connections.address`
(64). A connection returns its place when it closes, or when it
becomes a terminal, because the pending limits and the terminal units
count terminals. The connections of a proxy that `vax.web.proxy` names
pass the limit by address, because they belong to the clients of the
proxy. A reply has
30 seconds to be written. The operator is told of a refused connection
at most once a minute (`%GOVAX-W-WEBFULL`, with `--verbose` or in the
log of a headless system).

The limits bound what the server holds. They do not stop a few
addresses from filling them, which the guide states with the pending
limits.

**S6-9. Passwords in the command histories (Low, fixed 2026-12-28).**
govax keeps the lines typed at the `$`, `DBG>`, and `ASM>` prompts in
history files (`cmd/govax/history.go`), in the root for the console and
on the volume of an account that has one. The files have mode 0600,
and nothing filters their lines. The AUTHORIZE command accepts a whole
AUTHORIZE command on its line, so a password that is given that way
(`/PASSWORD=`) is kept in the clear. The survey did not determine
whether lines typed at the `UAF>` prompt are kept. [Section 5](#5-data-at-rest-and-encryption) now
describes the risk.
*Recommendation:* do not record a line that holds `/PASSWORD`, or
record it with the value removed.
*Fixed:* the probe typed 2 AUTHORIZE commands with `/PASSWORD=`, a reply
to an INQUIRE, and a MODIFY command at the `UAF>` prompt. The history
file held the first 3 in the clear. It did not hold the line typed at
`UAF>`, which answers the question that the survey left open. The files
now leave out a command with a `/PASSWORD` value, however PASSWORD is
shortened (`holdsPassword`), and every reply to an INQUIRE
(`dclshell.ReplyRecall`). The recall buffer of the session keeps both,
as the buffer of VMS does. A history file that an earlier govax wrote
loses such commands when govax first reads it.

**What held.** These statements of the guide were checked against the
code and found correct:

- Passwords are hashed with Argon2id at 64 MiB and 3 passes, and an
  account with no password can't log in remotely.
- Each listener allows 10 pending logins, 3 from an address, for 60
  seconds, and counts an IPv6 address by its /64 network.
- The SSH listener offers password and keyboard-interactive
  authentication only, refuses every channel but one session, and
  refuses every request but a terminal, a window change, and a shell.
- The web server uses HTTPS at every address except the loopback unless
  `vax.web.insecure` is true, requires TLS 1.2 or later, and sends the
  headers and the content security policy that [section 2.1](#21-network-access-before-login) describes.
  It refuses a request whose Host header it doesn't know, and a
  WebSocket whose Origin is neither its own nor a listed one. It reads
  `X-Forwarded-For` from its end, and believes it only from a listed
  proxy.
- Only two commands change the configuration. SET EDITOR is held to
  the operator, and SET PROMPT/PERMANENT to `SYSPRV`.
- The modes in [section 4.1](#41-files-and-their-modes) are the modes that the code gives.
- The counts in the index of [Appendix A](#appendix-a-surveys-index-and-method) are correct.

**Corrections to earlier surveys.** S1-16's list includes faults of the
HTTP/2 server. The web listener has offered HTTP/1.1 only since the day
before Survey 1, and a note at S1-16 now states that. B.1 named options
that have since changed, and B.2 named five packages for its seven
readers; both are reworded.

**Not examined, for a later survey:**

- The page of the web terminal: what the bytes of a session can make
  the browser do (reports that the terminal sends back, the clipboard,
  the settings it stores).
- The host print commands: what a user's job contributes to the command
  line besides the file.
- The items that Survey 1 left for a later survey, which are still
  open.

### G.4 Actions taken

The survey itself changed no code. Its nine findings were open when it
ended, and this table records the change that the survey made to the
guide for each. The work on each finding followed as a task of its own,
and the second table records it.

| Finding | Change to the guide |
| --- | --- |
| S6-1 | [Section 2.2](#22-unprivileged-users) ("Send text to the operators"); a caution in [section 6](#6-best-practices-a-deployment-that-is-safe-to-open), step 7; [section 7](#7-remaining-risks) |
| S6-2 | Sections 1.1 and 1.3 no longer state that no privilege reaches the host; [section 2.3](#23-privileged-users) has the indirect routes and four new rows in its table; [section 3.2](#32-user-permissions) has `vax.sysgen.maxsysgroup`; [section 6](#6-best-practices-a-deployment-that-is-safe-to-open), step 4, and the checklist name the privileges; [section 7](#7-remaining-risks) |
| S6-3 | [Section 2.2](#22-unprivileged-users) ("State a very large window"); [section 7](#7-remaining-risks) |
| S6-4 | [Section 2.2](#22-unprivileged-users) ("Read the configuration") |
| S6-5 | [Section 3.2](#32-user-permissions) has `vax.messages.cause` |
| S6-6 | [Section 4.3](#43-permission-checks-at-start) states the limits of the check; [section 3.2](#32-user-permissions) has `vax.startup.procedure`; [section 7](#7-remaining-risks) |
| S6-7 | Sections 4.1 and 4.3 state that the modes and the check are those of macOS and Linux; [section 7](#7-remaining-risks) |
| S6-8 | [Section 2.1](#21-network-access-before-login) ("Hold connections to the web server"); [section 7](#7-remaining-risks) |
| S6-9 | [Section 5](#5-data-at-rest-and-encryption); the histories' row in [section 4.1](#41-files-and-their-modes); [section 7](#7-remaining-risks) |

[Section 4.1](#41-files-and-their-modes)'s table also gained rows for the web certificate, the SSH
public key, and script captures and CPU profiles, which it had omitted.
[Section 2.1](#21-network-access-before-login) now states that the web server speaks HTTP/1.1 only.

The prose and headings of the whole document were revised to
`planning/STYLE-GUIDE.md` in the same change. Sections keep their
numbers and order, and every code block is unchanged. The headings that
changed have new anchors; no other document linked to the old ones.

The findings as they were worked:

| Finding | Date | Change | Tests |
| --- | --- | --- | --- |
| S6-4 | 2026-12-28 | SHOW EDITOR displays the host lines only to a process that `ConfigAllowed` allows (`dclcmd/edit.go`) | multitest's `TestSecurity6ShowEditor` |
| S6-1 | 2026-12-28 | OPCOM replaces the control characters of every message (`corevms/opcom.go`, `opcomLines`); the headless log indents each line of an event after the first (`cmd/govax/headless.go`, `logText`); a reported username is one word (`breakin.SafeUsername`) | multitest's `TestSecurity6OperatorText`, `TestSecurity6OperatorLog`, `TestSecurity6HeadlessLog`; corevms's `TestOpcomLines`, `TestSndopr_controlCharacters`; cmd/govax's `TestLogText`, `TestEventLogLines`; breakin's `TestSafeUsername`, `TestCheckSafeUsername` |
| S6-9 | 2026-12-28 | The history files omit a command with a `/PASSWORD` value and every INQUIRE reply (`cmd/govax/history.go`, `holdsPassword`, `historyRecall.AddReply`; `dclshell/recall.go`, `ReplyRecall`) | cmd/govax's `TestSecurity6HistoryPasswords`, `TestSecurity6HistoryFileCleaned`, `TestHoldsPassword` |
| S6-5 | 2026-12-28 | Accepted. A system that listens warns at its start while `vax.messages.cause` is true (`cmd/govax/warnings.go`, `%GOVAX-W-CAUSEOPEN`) | cmd/govax's `TestStartWarnings` |
| S6-6 | 2026-12-28 | The check at start covers the vault directory, the print queue directories, a host page file, and a host startup procedure; it reports another account's place (`%GOVAX-W-HOSTOWNER`) and a directory above a place that others may write (`%GOVAX-W-HOSTDIR`) (`cmd/govax/hostmodes.go`, `internal/hostowner`); a print queue directory of another account's is refused (`hostprint/names.go`) | cmd/govax's `TestSecurity6StartupProcedureMode`, `TestCheckHostDirectories`, `TestCheckHostOwners`, `TestHostModeTrees`, `TestHostStartupProcedure`, `TestPrintQueueDirectories`; hostowner's `TestOther`; hostprint's `TestQueueOwner` |
| S6-7 | 2026-12-28 | On Windows the start reports `%GOVAX-I-NOMODECHECK` and performs no mode check (`cmd/govax/hostmodes.go`, `hostHasModes`), and a start that runs elevated is refused without `--allow-root` (`cmd/govax/asroot_windows.go`). Checked on Windows by the author 2026-12-28. Access control lists are not examined | cmd/govax's `TestHostHasModes`, `TestCheckRunAsRoot` |
| S6-8 | 2026-12-28 | The web server counts its connections that are not terminals, in all and by address, and closes one past a limit (`webline/connlimit.go`; `vax.web.connections`, `vax.web.connections.address`); a reply has 30 seconds (`WriteTimeout`); `%GOVAX-W-WEBFULL` | webline's `TestSecurity6Connections`, `TestSecurity6ConnectionsInAll`, `TestSecurity6TerminalNotCounted`, `TestSecurity6TerminalOverTLSNotCounted`, `TestSecurity6ReplyTimeLimit`; cmd/govax's `TestWebProblemLines` |
| S6-2 | 2026-12-28 | Probes for 6 routes, each of which works by default. The key `vax.multiuser.unprivileged` refuses a remote login to every privileged account, which closes all 6. The finding stays open for a system that leaves the key false. Origin marks are a candidate phase | multitest's `TestSecurity6HostByLocalSession`, `TestSecurity6HostUnprivileged`, and `TestSecurity6ConsoleKeepsPrivileges`; `corevms`'s `TestRemoteRules` and 3 more; `cmd/govax`'s `TestSecurity6UnprivilegedListener` and 3 more |
| S6-3 | 2026-12-28 | A window held to 511 by 255 in the SSH listener (`sshline/server.go`, `windowSize`) and at every terminal (`corevms/termchars.go`, `boundSize`) | sshline's `TestSecurity6WindowSize`, `TestSecurity6WindowSizeAtLogin`, corevms's `TestChars_resize` |

---

## Appendix H. Survey 7: programs that damage their own process (2026-12-28)

### H.1 Scope

The survey began with a bug report. A PL/I program stored through a
pointer that it never set, and a multiuser system sometimes stopped
with `GOVAX-S-HALTED`. The program needed no privilege. The survey
asked:

- Did the program write memory that is not its own?
- What can an unprivileged program do to its own process that stops the
  system, or that stops every other process for a time?
- What can such a program do that ends the session of its user, or that
  the user can't stop?
- What does the user see of the internal errors of govax?

It is not about a program that attacks another process or the system
directly. Survey 1 covers those routes ([Appendix B](#appendix-b-survey-1-external-threats-to-a-multiuser-system-2026-12-15)).

### H.2 Material examined

- **The report.** The pointer held a saved frame pointer that an earlier
  call left on the stack. The stores wrote over the call frames of the
  program, up to the top of its stack. A MACRO program that continues
  to write upward faults at the first byte of the system service
  vector, which user mode can't write.
- **Every route of an error.** The run loop receives an error when the
  engine stops. Each route by which that error is judged was read, and
  each case that a program can reach was tried at a multiuser system
  (multitest's `TestProcessFailure209` and its variants).
- **A probe on VMS 7.1.** `testdata/cond209` asked VMS what its search
  for a condition handler does with call frames that a program wrote
  over. 15 cases ran. govax is held to the capture
  (`TestCond209Oracle`).
- **Programs that ruin the state of the dispatcher.** 7 programs change
  the signal array, the pages that hold it, or the stack that an AST
  needs (`TestDispatchRuined209`).
- **A random test.** `TestProcessAbuseRandom209` generates MACRO
  programs from a number. Each program establishes handlers and ASTs,
  damages its frames, its stack pointer, and the pages of its stack,
  and then exits, faults, signals, unwinds, or jumps into a service.
  Its handler also damages the signal and mechanism arrays. An
  unprivileged user runs the programs one after another at a remote
  terminal, and every fourth program also runs as a detached process.
  The test runs with paging enabled and with paging disabled. After
  the last fix, 4,800 programs ran at 6 seeds with no failure. Each
  ordinary test run includes 80 programs.
- **The faults as programs.** Each fault that the random test found is
  also a short program in a test of its own (`TestImageDamage209`,
  `TestSearchLoop209`, `TestControlYDeaf209`).

Each test requires the same results. The system continues, every
session returns to its prompt, the user sees no internal text of govax,
the operator receives no report, no process remains, and a sound
program runs afterward.

### H.3 Findings

| # | Severity | Finding | Status |
| --- | --- | --- | --- |
| S7-1 | High | An image that exited with its call frames written over halted the system | Fixed |
| S7-2 | High | An internal error in a service for one program stopped the system | Fixed |
| S7-3 | Low | A handler that could not be called started the search again, thousands of times | Fixed |
| S7-4 | High | A count in a signal array sized an allocation of up to 16 GB | Fixed |
| S7-5 | High | A chain of call frames that never ends stopped every process | Fixed |
| S7-6 | High | `$UNWIND` around such a chain used the memory of the host | Fixed |
| S7-7 | High | A forged PSL in the frame of an AST stopped the system at the next context switch | Fixed |
| S7-8 | Low | Damage to the user stack or the PSL outlasted the image and ended the session | Fixed |
| S7-9 | Low | A program could make itself deaf to Ctrl/Y | Fixed |
| S7-10 | Info | A saved context that the CPU refuses to load still stops the system | Accepted |
| S7-11 | Info | The barrier of S7-2 covers the errors that the survey did not find | — |
| S7-12 | Info | No write reached memory that does not belong to the program | — |

**S7-1. Image exit with no frame (High, fixed).** govax starts an image
on a call frame at the top of the user stack, and image exit looked for
that frame to return through it. A program that wrote over the frame
left nothing to find, and image exit halted the CPU. A multiuser system
treats a halt as the failure of the system. A program of 3
instructions that clears FP and calls `$EXIT` was enough. Image exit no
longer depends on the stack of the image. When the frame is gone, the services end the image, and
the command interpreter restores its own registers.

**S7-2. An internal error stops only its process (High, fixed).** A
system service returned an internal error for a state that its author
believed impossible, and any error that the run loop did not recognize
stopped the system. One instruction was enough. It was a jump to the
service that searches for a condition handler. About 27 such returns in the
system services depend on memory or registers that a program controls.
An error that arrives while the CPU is in user or supervisor mode now
ends the image of that process with `SS$_BUGCHECK`, as VMS treats a
bugcheck from those modes. The user sees the VMS message. govax reports
the internal text to the console and the host log only
(`%GOVAX-E-PROCFAIL`), and reports one kind of failure of one user once
in 5 minutes, so a program in a loop can't fill either. An error in
kernel or executive mode still stops the system. The console process of
a single-user govax still displays the error itself.

**S7-3. The search started again (Low, fixed).** A program wrote an
address that can't be called over the handler of a call frame. The call
of that handler faulted, and govax searched for a handler for the new
fault from the same frame. The search repeated until the stack was
used up. The program of the report wrote 74,872 lines first. VMS 7.1
sends an error in the search directly to the last chance handler, with
one report, and govax now does the same.

**S7-4. A count from the signal array (High, fixed).** A condition
handler can store any count in the signal array. The handler of last
resort allocated memory for that many longwords and then read them. A
count of 4 billion requests 16 GB, and Go can't recover when the host
runs out of memory. A count below 3 or above 256 is now an error in
the search (S7-3).

**S7-5. A chain of frames that never ends (High, fixed).** The search
for a handler follows the saved frame pointers and ends at a saved
value of 0. A program that makes a frame its own caller has a chain
that never ends. On VMS such a process computes without end, like any
loop. In govax the search is Go code inside one instruction, so every
process stopped, and no one could type a command to end the program.
The search now examines at most 128 frames in one execution of its
instruction. Between two parts the scheduler runs the other processes,
and Ctrl/Y reaches the program.

**S7-6. An unwind without a limit (High, fixed).** `$UNWIND` accepts a
count of frames to remove, and govax listed the frames in its own
memory before it removed them. A count of 2 billion around a chain that
never ends would use all of the memory of the host, which Go can't
recover from. `$UNWIND` now returns `SS$_INSFRAME` for more than
4,194,304 frames, before it unwinds anything.

**S7-7. A forged PSL in the frame of an AST (High, fixed).** An AST
routine returns through a frame on its own stack that holds the PSL of
the interrupted code. govax refused a more privileged mode in that
frame and accepted the rest. A user-mode program stored a PSL with an
interrupt priority level of 31 and bits that must be zero. Its ASTs
were then never delivered, and at its next turn the CPU refused to load
its context, which stopped the system. The AST exit now applies the
rules of the REI instruction, as the VMS exit does by executing one. A
PSL that REI refuses is a reserved operand fault in the program.

**S7-8. Damage that outlasted the image (Low, fixed).** On VMS the user
stack belongs to one image, and DCL runs on the supervisor stack. At
the time of this survey, the command interpreter of govax ran in user
mode on the same stack as every image of the process. A program that deleted
or protected the pages of its stack, wrote over the stack to its top,
or ended with the trace bit set in the PSL left the interpreter unable
to run, and the session of the user ended. Only that user was affected.
The first fix was a set of repairs. Image rundown repaired the pages of
the stack, the interpreter restored its own frames and cleared the
flags of the PSL, and RUN in single-user govax cleared the flags when
it started an image. govax now follows the design of VMS, which needs
no repairs. The interpreter runs in supervisor mode on a stack of its
own. [Appendix I](#appendix-i-survey-8-what-an-image-can-reach-of-its-command-interpreter-2026-12-28)
is the review of that change.

**S7-9. Deaf to Ctrl/Y (Low, fixed).** govax delivered the Ctrl/Y of
DCL to the image as a user-mode AST. A program that disabled its ASTs
with `$SETAST`, or whose AST routine never returned, did not receive
it. With S7-5 such a program could compute without end, and it could
be stopped only from another process. The
VMS DCL uses a supervisor-mode AST, which a user-mode program can't
hold back. The govax AST now follows the same rules.

**S7-10. A context that can't be loaded (Info, accepted).** If the CPU
refuses the saved context of a process at a context switch, the system
stops. The context is in system space, which no user-mode program can
write, and S7-7 was the one known route to it. A guard there would hide
a defect of govax, so the route stays as it is.

**S7-11. Errors that the survey did not find (Info).** About 100
returns in the run-time library routines pass an error on, and the
survey did not read each one. The barrier of S7-2 applies to all of
them, and the random test searches for them. A count from the memory of
a program that sizes an allocation in Go is the one kind that the
barrier can't cover, because Go can't recover from running out of
memory. S7-4 and S7-6 were of that kind.

**S7-12. No protection was broken (Info).** In every case the program
wrote only its own memory. That memory is its stack, its call frames,
and the frames that govax builds on its stack. System space refused each write. The
faults were in what govax did next with that memory, not in what the
program was able to write.

### H.4 Actions taken

| Finding | Change | Tests |
| --- | --- | --- |
| S7-1 | Image exit ends an image whose frame is gone (`cpu.ImageEnder`, `machine.EndImageWithoutFrame`) | cpu's `TestImageExitWithoutFrame`, dclshell's `TestImageExitRuinedStackProcessOne`, multitest's `TestImageExitRuinedStack` |
| S7-2 | The barrier in `machine.StepMachine` (`machine/processfailure.go`), the report (`hostdiag.Reporter.ProcessFailed`) | multitest's `TestProcessFailure209`, `TestProcessFailure209Detached`, `TestProcessFailure209Debugged`, dclshell's `TestProcessFailure209SingleUser`, hostdiag's `TestProcessFailed` |
| S7-3 | An error in the search goes to the last chance handler (`corevms/condition.go`) | multitest's `TestCond209Oracle`, corevms's `TestSrchandler_handlerCannotBeCalled` |
| S7-4 | The signal array read by a bounded count | multitest's `TestDispatchRuined209` |
| S7-5 | The search in parts of 128 frames (`searchSlice`, `Environment.Again`) | corevms's `TestSrchandler_frameLoop`, multitest's `TestSearchLoop209` |
| S7-6 | `maxUnwindFrames` | corevms's `TestUnwind_frameLoop`, multitest's `TestImageDamage209` |
| S7-7 | The AST exit asks `cpu.REIAllows` | corevms's `TestServiceSysClrastRefusesPSL`, multitest's `TestImageDamage209` |
| S7-8 | `restoreUserStack` at image rundown, the frames of the command interpreter (`dclshell/subcli.go`), and the PSL flags (`machine.ImageClearedPSL`). *(Phase 210 replaced these repairs. The command interpreter runs in supervisor mode on the supervisor stack, with its own PSL, and each image starts on a new user stack: `resetUserStack` in `corevms/userstack.go`.)* | multitest's `TestImageDamage209`, dclshell's `TestImageExitRuinedStackProcessOne` |
| S7-9 | The AST of the command interpreter (`corevms/ast.go`) | corevms's `TestCLIASTNotHeldBack`, `TestCLIASTOrder`, multitest's `TestControlYDeaf209` |
| All | None further | multitest's `TestProcessAbuseRandom209` |

The guide changed in sections 1.2, 2.2, and 7. The user's guide
describes the report of S7-2 under
[the host log](USERS-GUIDE.md#which-session-has-a-file-the-host-log).
The rules that the survey could not confirm on VMS are in
`DEVIATIONS.md`.

---

## Appendix I. Survey 8: what an image can reach of its command interpreter (2026-12-28)

### I.1 Scope

Survey 7 ended with repairs. The command interpreter of a process ran
in user mode on the stack of the image that it ran, so govax repaired
the stack, the registers, and the PSL after each image. VMS has no such
repairs. Its DCL runs in supervisor mode on a stack of its own, and
each image runs in user mode on a stack that lasts as long as the
image. govax now follows that design, and this survey is the review of
the change. It asked:

- Can an unprivileged image run code of its own, or the code of DCL, in
  supervisor mode?
- Can an image write what DCL keeps: its stack, its registers, its PSL,
  and its handlers?
- Can an image cause DCL to act on a false belief: that the image has
  ended, that the user typed Ctrl/Y, or that a program asked for a
  command level?
- Can an image keep the terminal from its user, or end the session?
- Does anything that one image leaves reach the next image of the
  process?

It is not about what a privileged image can do. An image with `CMKRNL`
can reach every mode, as on VMS ([section 2.3](#23-privileged-users)).

### I.2 Material examined

- **The VMS design.** Chapters 21 and 23 of *VAX/VMS Internals and Data
  Structures* describe how DCL starts an image, how an image ends, and
  what image rundown does. The 25 steps of rundown in the book were
  compared with the rundown of govax, step by step.
- **A probe on VMS 7.1.** `testdata/mode210` asked VMS what a user-mode
  program sees of the separation. 25 cases ran. They cover the state
  that an image starts with, the stack that the previous image left,
  the T bit from one image to the next, CHMS and CHMU, `$ADJSTK`, exit
  handlers, Ctrl/Y at an image with its ASTs disabled or with no stack,
  and the supervisor stack as user mode sees it. govax is held to the
  capture (`TestMode210Oracle`), at a single-user system, in a session
  of a multiuser system, and with the image that the VMS linker built.
- **Every read of the mode of the caller.** A system service judges a
  request by the mode of its caller. 62 places in the system services
  read that mode, and each now reads it through one function
  (`callerMode`). A census ran the test suites and recorded each place
  that DCL reached as the caller. It found 5 places, and none of them
  returns a different answer in supervisor mode, because the Go code of
  DCL already named supervisor mode where a mode matters.
- **Each entry of DCL, tried from an image.** The tests enter or
  imitate each one from a user-mode program: the instruction that
  enters the Go code of DCL (`TestShimDoor210`), the change mode
  instructions (`TestPause210`), the exit of an image and the exits
  that end a process (`TestStub210`, `TestProcessEnd210`), and Ctrl/Y
  (`TestControlY210`). Each test reads the context of DCL afterward:
  its PSL, its stack pointer, its place in its loop, and the user stack
  pointer.
- **A random test.** `TestCLIAbuseRandom210` generates MACRO programs
  that aim at the command interpreter. A program reads the address of
  the DCL entries from memory that user mode may read. It then jumps
  into and calls the entries at any offset, and declares them as exit
  handlers, AST routines, exception vectors, and change mode handlers
  for every access mode. It aims `$SETPRT`, `$DELTVA`, `$CRETVA`,
  `$ADJSTK`, and `$EXPREG` at the supervisor stack, stores there, and
  points SP there. It executes every change mode instruction with and
  without a stack, and an REI with the PSL of DCL. One program in 3
  loops until the user stops it, and the user answers each Ctrl/Y
  prompt with STOP, EXIT, CONTINUE, or another RUN. 2,720 programs ran,
  half with paging enabled. Each ordinary test run includes 120.

Each test requires the same results. DCL prompts again with its own
context unchanged, a sound program runs afterward, the system
continues, and no process remains.

### I.3 Findings

| # | Severity | Finding | Status |
| --- | --- | --- | --- |
| S8-1 | Medium | An image could enter the Go code of DCL, and DCL treated the image as ended | Fixed |
| S8-2 | Low | The command interpreter ran in user mode on the stack of the image | Fixed |
| S8-3 | Medium | The contents of the user stack passed from one image to the next | Fixed |
| S8-4 | Medium | The flags of the PSL of an image followed it into an inner mode | Fixed |
| S8-5 | Medium | A search for a condition handler could leave the supervisor stack | Fixed |
| S8-6 | Low | The supervisor stack of every process was in system space | Fixed |
| S8-7 | Info | One request enters DCL through a change of mode, and an image can't forge it | — |
| S8-8 | Info | An image can't hold back Ctrl/Y, with or without a stack | — |
| S8-9 | Info | User mode can read the supervisor stack and the entries of DCL | Accepted |
| S8-10 | Info | The callbacks that change the symbols and keys of DCL run in the mode of the image | Accepted |
| S8-11 | Info | The console of single-user govax follows the same design | — |
| S8-12 | Info | The random test found no fault | — |

**S8-1. The entry of DCL was open to any code (Medium, fixed).** DCL is
Go code, and a process reaches it from a few VAX instructions in system
space, the *stub*, through one `XFC` instruction. Any program could
execute the same two instructions. The Go code accepted the instruction
of the image as the instruction of the stub. DCL then concluded that
the image had ended, and it carried out the next commands of the user
while the image was still active and had not been run down. In a test,
the session of the user showed a wrong status and continued. The survey
did not explore what a program could gain on purpose. One possibility
is a command that runs while the privileges of an installed image are
still in effect. The Go code now checks who entered it. The PSL must show
supervisor mode, and the PC must be one of the `XFC` instructions of
the stub. A user-mode program can forge neither value. For any other
caller the instruction does nothing and returns `SS$_NOPRIV`.

**S8-2. DCL in the mode and on the stack of the image (Low, fixed).**
This is the cause of S7-8, and the repairs of Survey 7 treated its
effects. The stub now runs in supervisor mode on the supervisor stack,
and an image starts as a change to user mode with a PSL of its own.
An image ends through `$EXIT`, which calls the exit handlers of user
mode and then the termination handler that DCL declared in supervisor
mode. Nothing that ends an image reads the stack of the image. DCL
resumes with a new PSL, a fixed stack pointer, and no call frame, so it
restores nothing. The repairs of S7-8 are removed.

**S8-3. One image read the stack of the previous image (Medium,
fixed).** With paging off, the pages of the user stack stayed with the
process, and each image found what the previous image had left there.
When the probe first ran at govax, an image filled 1,536 longwords of
the stack, and the next two images read all of them back. An image that
is installed with privileges runs in the process of the user who runs
it. The next program of that user could read anything that such an
image left on its stack.
On VMS the stack is created for each image and deleted at rundown.
govax now deletes the stack at image rundown. With paging off, rundown
instead resets each page that is reserved for the stack to a page of
zeros. Every image starts on a stack of zeros, as on VMS 7.1.

**S8-4. PSL flags that followed an image inward (Medium, fixed).** When
the CPU entered an inner mode for an AST or for an exit handler, govax
changed only the mode in the PSL. The T bit and the trap enables of the
interrupted code stayed set. This was harmless while only privileged
code ran in an inner mode. With DCL in supervisor mode, an image that
set the T bit and exited would have caused a trace trap in the
termination handler of DCL, in supervisor mode. A test of Survey 7
showed exactly that as soon as the stub moved. Each entry to an inner
mode now starts with a new PSL: the start of an image, the return to
DCL, the inner modes of `$EXIT`, an AST, and a change mode handler that
a process declared.

**S8-5. A handler search that left the supervisor stack (Medium,
fixed).** A condition in supervisor mode is searched for through the
call frames, from the frame pointer upward. The frame of the Ctrl/Y AST
of DCL, and the frame of its change mode handler, hold the frame
pointer of the interrupted image. A search that began in supervisor
mode would have continued into the frames of the image and called a
condition handler of the image in supervisor mode. With S8-4, that was
a route for an image to run its own code in supervisor mode. The route
was closed before DCL moved. A search that begins in supervisor mode
now examines only frames on the supervisor stack.

**S8-6. Supervisor stacks in system space (Low, fixed).** The
supervisor stack of each process was in S0, which every process maps.
The supervisor-mode code of one process could therefore have written
the stack of another. Each process now has its supervisor stack in its
own P1 space, at the address where VMS 7.1 has it. User mode can read
the pages and can't write them. The pages belong to supervisor mode, so
`$SETPRT`, `$CRETVA`, and `$DELTVA` refuse a request from user mode
with `SS$_PAGOWNVIO`, as VMS 7.1 does.

**S8-7. One request through a change of mode (Info).** The CHMS
instruction is the way from user mode into supervisor mode, and DCL
declares a handler for it. One request arrives there, which is the
pause of `LIB$PAUSE`. The Go code of the library routine marks the
request in the same instruction that causes the trap. A CHMS that a
program executes itself carries no mark, and DCL answers it as the VMS
DCL answered the probes: with `CLI$_INVREQTYP` for most codes, with
`SS$_ACCVIO` for codes 2 to 4, and with the exit of the image for
code 1. An image can exit by itself, so no answer gives it anything
new. The handler reads the change mode code, which the CPU wrote on the
supervisor stack, and compares it with constants. It reads nothing else
that the image supplied: no register and no memory.

**S8-8. Ctrl/Y always reaches DCL (Info).** The Ctrl/Y AST of DCL is a
supervisor-mode AST on the supervisor stack. A user-mode program can't
disable it, and it needs no stack of the image. In the probe, VMS 7.1
interrupted an image whose stack pointer addressed no memory, and govax
does the same. At the prompt, STOP ends the image at once. EXIT lets
the image exit, so an exit handler that loops keeps the image running
until the user types Ctrl/Y again and then STOP.

**S8-9. What user mode can still read (Info, accepted).** User mode can
read the supervisor stack, as it can on VMS 7.1. The stack holds the
exit control block of DCL and the frames of its traps and ASTs. It
holds none of the state of the Go code of DCL. User mode can also read
and execute the stub, because the stub is in system space (S1-12).
Because of the check of S8-1, that access is harmless. User mode can
also read the image driver, the procedure that starts the image of the
process. The driver is in a page of the P1 of the process, so no other
process can reach it. Kernel mode owns the page and only kernel mode
can write it, so an image can't change its own driver.

**S8-10. Callbacks in the mode of the image (Info, accepted).** On VMS,
every callback of an image reaches DCL through a CHMS. In govax, the
routines that read or change the symbols, the control keys, and the
command to chain to are Go code that runs in the mode of the image.
They change only the DCL state of the process of the caller, which the
user of that process can change with commands anyway. A new routine of
this kind must ask who entered it, as the check of S8-1 does.

**S8-11. The console of single-user govax (Info).** The console is the
terminal of the host user, so it is not a boundary
([section 1.1](#11-trust-boundaries)). It follows the same design
anyway. After the system starts, the
console reads commands in supervisor mode, each image runs in user mode
on a new user stack, and the end of an image reads nothing of the
stack of the image. A program that damages itself there leaves the
console as it was.

**S8-12. The random test (Info).** 2,720 programs that aim at the
command interpreter each returned to the prompt of DCL with the context
of DCL unchanged. The faults that the search found were in its own
script. The test stays in the suite.

### I.4 Actions taken

| Finding | Change | Tests |
| --- | --- | --- |
| S8-1 | The Go code of DCL checks the mode and the PC of its caller (`fromStub`, `dclshell/subcli.go`) | multitest's `TestShimDoor210`, `TestCLIAbuseRandom210` |
| S8-2 | The stub in supervisor mode (`corevms.ResumeInterpreter`), an image started as a change of mode (`cpu.Engine.StartImage`), `$EXIT` searching inward (`corevms/exit.go`) | cpu's `TestXfcShimImageCall`, corevms's `TestServiceSysExit_searchesInward`, `TestResumeInterpreter`, multitest's `TestStub210`, `TestProcessEnd210` |
| S8-3 | `resetUserStack` and `deleteImageP1` (`corevms/userstack.go`, `corevms/vaspace.go`) | multitest's `TestMode210Oracle` (cases K1 to K3), console's `TestStackRundown`, `TestUserStackPagingOff` |
| S8-4 | A new PSL at each entry to a mode (`StartImage`, `ResumeInterpreter`, `corevms/ast.go`, `cpu/handlefault.go`) | corevms's `TestNextASTNewPSL`, cpu's `TestXfcChangeModeTrap`, multitest's `TestStub210`, `TestControlY210` |
| S8-5 | `leftStack` (`corevms/condition.go`) | corevms's `TestLeftStack`, `TestSrchandler_supervisorModeLeavesUserFrames` |
| S8-6 | The supervisor stack in P1 (`corevms/regions.go`) | console's `TestSupervisorStackInP1`, `TestSupervisorASTOnP1Stack`, multitest's `TestMode210Oracle` (case S1) |
| S8-7 | The change mode handler of DCL (`dclshell/dclpause.go`, `corevms/changemode.go`) | corevms's `TestSetChangeModeHandler`, multitest's `TestPause210`, console's `TestConsoleCHMS210` |
| S8-8 | The Ctrl/Y AST in supervisor mode (`corevms/ast.go`) | corevms's `TestCLIASTNotHeldBack`, `TestSetAsideCLIAST`, multitest's `TestControlY210` |
| S8-11 | The console in supervisor mode (`machine/run.go`) | console's `TestConsoleSupervisor210`, `TestConsoleControlYExit210` |
| All | None further | multitest's `TestCLIAbuseRandom210` |

The guide changed in sections 1.2 and 2.2. The rules that the survey
could not confirm on VMS are in `DEVIATIONS.md`.

---

## Appendix J. Survey 9: message files (2026-12-30)

### J.1 Scope

A VMS program can bring its own messages. The Message utility compiles
a source file of messages, and the linker puts the compiled *message
section* in an image. A process finds a message's text in three places,
in this order: the sections of the images that it runs, the *process
message file* that SET MESSAGE names, and the system's messages. An
image may also hold a *message pointer*: the specification of a message
file, in place of the messages. govax now does all of this, where
before it kept every message in tables of its own. This survey is the
review of the change. It asked:

- Can the bytes of an image or a message file, which a user supplies,
  cost govax more than their size, or make its reader fail?
- Whose access reads the process message file and the file of a
  pointer? Can either read a file that the user could not read, or a
  file of the host?
- Can one process change what another process is shown?
- What can a text do, besides being read? A text is a `$FAO` control
  string, and the user may choose it.

It is not about what a message says. By design a process message file
can replace the text of any message for its own process, as it can on
VMS.

### J.2 Material examined

- **The VMS design.** Section 30.2 of *VAX/VMS Internals and Data
  Structures* describes how `$GETMSG` finds a message file, and the DCL
  Dictionary describes SET MESSAGE. Two probes on VMS 7.1,
  `testdata/msg214` and `testdata/msg214b`, recorded what the Message
  utility and the linker write and what the services answer. 47 cases
  ran in the second probe. govax is held to both
  (`TestMsg214Oracle`, `TestMsg214bOracle`).
- **The readers.** A message section is read by
  `internal/message/section`, and an image's vectors of sections by
  `internal/vmsimage`. Both were read against the rule of Survey 2:
  every size, count, and offset in a file is a claim that the reader
  checks before it uses it. The fuzzers of the section reader, the
  image reader, the test of a message file, and the Message utility's
  compiler ran again (`FuzzParse`, `FuzzRead`, `FuzzReadImage`,
  `FuzzMessageFileEntries`, `FuzzCompile`).
- **A random test.** `TestMessageRandom214` makes message source files
  at random within the limits of the language. It puts them in a
  program, in a shareable image, behind a pointer, and in the process
  message file, and it looks every value up through `$GETMSG`. A model
  that knows nothing of the compiler, the linker, or the format
  predicts each answer. 4,000 cases ran, with 8,482 modules and 58,043
  lookups. Each ordinary test run includes 60.
- **Probes at a whole govax.** `internal/multitest`'s
  `msgsec214_test.go` logs in a user with no privilege at a remote
  terminal, and the operator at the console. The user names host files
  and closed files to SET MESSAGE, runs a program with a pointer as a
  plain image and as an image installed with a privilege, and sets a
  message file whose text reads memory.

### J.3 Findings

| # | Severity | Finding | Status |
| --- | --- | --- | --- |
| S9-1 | High | An image could make the reader parse one message section thousands of times | Fixed |
| S9-2 | Medium | A message file of any size was read whole and kept for the process | Fixed |
| S9-3 | Medium | A text of the user's choosing was formatted with the arguments of a privileged image | Fixed |
| S9-4 | Info | The file of a pointer is read with the user's own access, by names that the user of a privileged image does not choose | — |
| S9-5 | Info | SET MESSAGE reads its file under the access checks and the host lock | — |
| S9-6 | Info | A pointer finds a file of a mounted volume, and nothing else | — |
| S9-7 | Info | A process message file is its own process's | — |
| S9-8 | Info | A message file can replace the text of any message for its process | Accepted |
| S9-9 | Info | The search reads the list that govax keeps, not the memory of the process | — |
| S9-10 | Info | The fuzzers and the random test found no fault in the readers | — |

**S9-1. One section, parsed many times (High, fixed).** An image lists
its message sections in a *vector*, one entry for each section. The
reader took up to 41 entries from a vector and parsed the section of
each. Nothing in the format stops every entry from naming the same
section, and nothing stops an image from having many vectors: a header
of image sections can describe the same blocks thousands of times. The
index of a section can also name one message record for every code,
and the reader copied the record's text for each. A file of a few
megabytes could therefore cost govax thousands of times its size in
memory, and minutes of work, inside the one step that reads the file.
That step is the activation of an image, SET MESSAGE, ANALYZE/IMAGE, or
a link with a shareable image, and any user can take each of them. No
other process runs during the step, and a host that runs out of memory
ends govax for everyone. The survey found this by reading the reader,
and did not build such a file at full size. The reader now has three
rules. A section is parsed once for a file, and every entry that names
it shares the result. The sections of one file hold together no more
bytes than the file has, which the sections that a linker writes
always satisfy. The names and texts of a section share one copy of the
section's bytes. What a file's messages cost in memory is now bounded
by a small multiple of the file's size.

**S9-2. A message file of any size (Medium, fixed).** VMS maps a
message file into the address space of the process, where the quotas
of the process bound it. govax keeps the messages in its own memory,
and no quota bounds that. SET MESSAGE read its file whole, whatever
its size, and kept the messages for the life of the process. A message
file can now hold 4,096 blocks at most. A facility of 4,095 messages,
each with the longest text, needs about 2,300. SET MESSAGE checks the
size before it reads, and refuses a larger file with `SS$_VASFULL`. The
files that the pointers of one program name are held to the same limit
together, because a program can hold any number of pointers, and one
lookup of an unknown value follows each of them. A file that would pass
the limit is treated as a file that is not there.

**S9-3. A user's text and a privileged image's arguments (Medium,
fixed).** `$PUTMSG` and the report of a signal format a text with
`$FAO`. The directives of the text say what each argument is. A
directive such as `!AC` reads a string at the address that an argument
holds, and a text with more directives than the message has arguments
reads the longwords that follow them. An image's own texts were written
with the image. A process message file is the user's choice, and it can
give a text of the user's own to any value that an image shows. For an
ordinary image that reaches nothing new, because the directives read
the process's own memory in user mode. An image that is installed with
privileges may hold in memory what only its privileges let it read,
and its user has no other way to look there. A probe set a message
file whose text read a string of the image through an argument. While
an image that is installed with privileges runs, govax no longer
searches the process message file. The texts of such an image come from
the image, from the files of its pointers (S9-4), and from the system.
DCL uses the file again when it reports the final status of the image,
after the image has run down, and DCL shows that text unformatted.
Whether VMS searches the process message file for such an image is
unconfirmed. Neither the manuals nor the book says, and the probes did
not ask.

**S9-4. The file of a pointer (Info).** A pointer holds a file
specification that the author of the image wrote. `$GETMSG` reads the
file the first time that a value is not found before the pointer, so
the system opens the file for the image. govax opens it with the
credentials of the process without the privileges that an installed
image added. For an image that is installed with privileges, only
executive-mode and kernel-mode logical names lead to the file, as they
lead to the shareable images of such an image. An installed image with
`READALL` therefore shows its user nothing of a file that the user
could not read, and the user's logical name does not choose the file
that a privileged image reads. The probe removed each rule in turn and
failed each time. Both rules are govax's own. VMS's are unconfirmed.

**S9-5. SET MESSAGE and its file (Info).** The command reads its file
through RMS with the user's access. A file that is closed to the user
is refused with `RMS$_PRV`. A user at a remote terminal who names a
host file is refused by the host lock with the same answer, whether the
host file exists or not, so the command tells nothing of the host's
files. The size limit is asked after the access checks, so it tells
nothing of a file that the user may not read. After any refusal the
process has no message file.

**S9-6. What a pointer can name (Info).** The text of a pointer comes
from an image that a user supplies, so it can be anything. govax parses
it as a VMS file specification with the default `SYS$MESSAGE:.EXE`, and
it finds a file of a mounted volume or nothing. A wildcard, a host
path, a node name, a device that is not a disk, and a text that RMS
can't parse all find nothing, and a pointer that finds nothing is not
an error. A pointer inside a pointer's file is not followed, so a
lookup opens at most one file for each pointer of the image.

**S9-7. A process message file is its own process's (Info).** The file
belongs to one process. A probe set a file that replaced the text of
`RMS$_FNF`. The user's own process showed the new text. Another user,
the operator, and the user's next session showed the system's text. A
subprocess starts with no message file. Nothing that the system writes
on behalf of a process, such as an operator message or an alarm, takes
its text from the message file of that process.

**S9-8. A file can replace any text for its process (Info, accepted).**
A process message file, and the sections of an image, can give a text
of their own to any value, a system message included. The image's
sections come first in the search, so a program can also show its user
a false system message. This is the design of VMS, and it is how a
site translates or rewords messages. It changes what one process is
shown. It can't change a condition's value or its severity, which is
what a program acts on.

**S9-9. The search reads govax's list (Info).** VMS finds the message
sections of an image through a vector of instructions in the control
region of the process, and reads the sections in the memory of the
process. govax reads each image's sections from the image file when it
activates the image, and searches that list. The sections are mapped
with the image, so a program can see them. A program that writes over
them, or over anything else in its address space, changes nothing that
`$GETMSG` answers, and can't lead the search to memory of its choosing.

**S9-10. The fuzzers and the random test (Info).** The fuzzers found no
input that makes a reader fail. The first runs of the random test
found two faults, both in the test's own model. They are worth
recording, because each is a rule that a user may meet. An image's own
message modules are searched before the files of its pointers,
whatever the order of the LINK command: the linker puts the two kinds
in two image sections, and the read-only one comes first. And facility
2047 with the customer's bit is the GOVAX facility, which the system's
messages have. The test also showed that govax's LINK refuses two
modules that define one symbol, such as `name$_FACILITY` from two
modules that name one facility. What VMS's LINK does is unconfirmed.

### J.4 Actions taken

| Finding | Change | Tests |
| --- | --- | --- |
| S9-1 | `section.Reader`: one parse for each section of a file, the budget of the file's size; `Parse` shares one copy of the section's bytes (`internal/message/section`); one Reader for an image (`vmsimage`'s `messageVectors`) | section's `TestReaderSharesSections`, `TestReaderBudget`, `TestParseSharesText`, vmsimage's `TestMessageVectorsRepeated` |
| S9-2 | `vmsimage.MaxMessageFile`, `rms.ReadRawFileUpTo`, SET MESSAGE's `SS$_VASFULL` (`dclcmd/setmessage.go`), `corevms.MaxPointerFiles` | rms's `TestReadRawFileUpTo`, corevms's `TestMessagePointers`, multitest's `TestMessageSecurity214Files` |
| S9-3 | `findMessage` passes the process message file by while an image has installed privileges (`corevms/imagemessages.go`) | corevms's `TestProcessMessageFilePrivilegedImage`, multitest's `TestMessageSecurity214Privileged` |
| S9-4 | `Environment.OwnCredentials`, `readMessagePointer` (`machine/imagemessages.go`) | corevms's `TestOwnCredentials`, multitest's `TestMessagePointer214Access` |
| S9-5 | None | multitest's `TestMessageSecurity214Files` |
| S9-6 | None | rms's `TestFindMessageFile` |
| S9-7 | None | multitest's `TestMessageSecurity214Processes` |
| S9-10 | None | `TestMessageRandom214`, the fuzzers |

The guide changed in section 2.2. The rules that the survey could not
confirm on VMS are in the phase document of the message utility
(`planning/PHASE-214 - message utility.md`) and in `DEVIATIONS.md`.
