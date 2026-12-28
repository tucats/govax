# Security

This document is about running govax safely, above all as a multiuser
system that other people reach with an SSH client or a web browser. Its
main body is a guide. It explains what govax protects and from whom, what
risks each configuration choice carries, how govax keeps its own files on
the host, and how to set up a system that you can open to a network.

The appendices are the record of the **security surveys**: audits of
govax's code and behaviour. Each records what it looked at, how, what it
found, and what was done about it. Later surveys are added there, and
their results folded into the guide.

Contents:

- [1. The security model](#1-the-security-model)
- [2. What an attacker can try](#2-what-an-attacker-can-try)
- [3. The configuration and its risks](#3-the-configuration-and-its-risks)
- [4. govax's files on the host](#4-govaxs-files-on-the-host)
- [5. Data at rest and encryption](#5-data-at-rest-and-encryption)
- [6. Best practices: a deployment that is safe to open](#6-best-practices-a-deployment-that-is-safe-to-open)
  - [6.1 How to use Tailscale for secure web connections](#61-how-to-use-tailscale-for-secure-web-connections)
- [7. The risks that remain](#7-the-risks-that-remain)
- [Appendix A. Surveys: the index and the method](#appendix-a-surveys-the-index-and-the-method)
- [Appendix B. Survey 1: external threats to a multiuser system (2026-12-15)](#appendix-b-survey-1-external-threats-to-a-multiuser-system-2026-12-15)
- [Appendix C. Survey 2: sizes in what govax's Go code reads (2026-12-15)](#appendix-c-survey-2-sizes-in-what-govaxs-go-code-reads-2026-12-15)
- [Appendix D. Survey 3: tapes in a multiuser system (2026-12-22)](#appendix-d-survey-3-tapes-in-a-multiuser-system-2026-12-22)
- [Appendix E. Survey 4: the vault (2026-12-22)](#appendix-e-survey-4-the-vault-2026-12-22)
- [Appendix F. Survey 5: the host's locks (2026-12-27)](#appendix-f-survey-5-the-hosts-locks-2026-12-27)

The user's guide has the commands and configuration keys in full. Its
sections [Running a multiuser system](USERS-GUIDE.md#running-a-multiuser-system),
[Security of a multiuser system](USERS-GUIDE.md#security-of-a-multiuser-system),
and [Host programs and the host's gate](USERS-GUIDE.md#host-programs-and-the-hosts-gate)
are the operator's reference; this document explains the reasons behind
them and the risks between them.

---

## 1. The security model

### 1.1 Who is trusted with what

A govax system has four kinds of people and programs, each trusted with
something different:

| Who | How they reach govax | What they are trusted with |
| --- | --- | --- |
| **The host user** | The host account that runs the `govax` program | Everything. govax runs with this account's rights on the host: every file it can read, every program it can start. Anyone who can act as this account (or as the host's administrator) controls govax and everything in it. |
| **The operator** | The console, `OPA0:`, the terminal where govax was started | The VAX system. The console is a local terminal: its sessions may use host files and host programs (with `SYSPRV`), and SYSTEM may always log in there. |
| **Remote users** | SSH (`--ssh`) or a browser (`--web`) in a multiuser system, each with a VMS account and password | What their VMS account allows, *inside* the VAX. With `vax.multiuser.host` false (the default) nothing on the host, whatever their privileges. |
| **Anyone on the network** | The listeners' ports, before logging in | Nothing but a login dialog, which they reach only if you give the listeners an address other than the loopback. |

The line that matters most is the one between the VAX and the host.
Inside the VAX, VMS's rules apply: UICs, file protection and ACLs, the
privileges in each account, quotas, and break-in evasion. A user with
`CMKRNL` or `SETPRV` can do anything to the VAX, as on VMS. Crossing
from the VAX to the host is a separate, govax-specific matter. A remote
user should never be able to cross it unless you set `vax.multiuser.host`
to true, and then only with `SYSPRV`.

### 1.2 What govax is, and is not

govax emulates a VAX and gives programs VMS. It isn't a hardened VMS,
and it has a part that VMS never had: the **console's machinery**. That
includes the microkernel, the console's command line, and the `XFC`
instruction, govax's door from VAX code into the emulator. It was built
for a single user at a terminal, who is also the host user. In a
multiuser system that machinery belongs to the operator, and govax must
keep every user's program out of it. Survey 1 found that it didn't, and
closed those doors (Appendix B, findings S1-1 to S1-5).

Two other properties are worth knowing:

- **Much of VMS is Go code, not VAX code.** System services, run-time
  library routines, and most DCL commands run as Go inside the govax
  process. Their privilege checks are in Go, and a program can't patch
  them. A failure in that Go code, a *panic*, is caught where it can
  be: a system service's ends the service call, and in a multiuser
  system a command's ends the command. What Go can't catch, such as the
  host's memory running out, ends the whole govax process: see section 7.
- **One process runs every user.** Every session, every user's program,
  and the operator's console share one host process and one emulated
  CPU. One user's runaway command or program is everyone's problem until
  the scheduler or a limit stops it.

### 1.3 The host lock

With `vax.multiuser.host` false, the default, a process that a remote
login started can't use host files, host programs, or container files.
This holds whatever its privileges and in every access mode, kernel mode
included. The *origin mark* is inherited: subprocesses, detached
processes, and the batch jobs a remote user submits are all remote. The
console's sessions, STARTUP, and what they start are local.

The lock is govax's most important protection for the host. Leave it on
for any system that people outside your own host account can reach.

The lock covers host paths. **`containers.json`** in the root is the one
way through it, a file at a time: with that list there, an operator
(`OPER`) attaches a container to a disk drive by a name the list gives
(SYSMAN's `CONTAINER ATTACH`, `MOUNT/CONTAINER`), and the list says
which host file that is. While the list exists, no other host file can
be named, at the console either. A list that can't be read, isn't
well formed, names one container twice, or that another host account
may write refuses every name, and the operators are told why; it never
falls back to host paths. Without a list, a container is a host path,
which needs `OPER` and the host (`SYSPRV`, and the lock off for a remote
process). A container named on the command line or in the profile
(`--mount`, `--attach`, the system volume) is the host user's, and is
checked for nothing.

A program's own calls go no further. `$MOUNT`'s item list has no item
that names a host file, and a device name that is a host path, or a
file's name, names no device (`SS$_NOSUCHDEV`). MOUNT is a program over
`$MOUNT`, and its `/CONTAINER` calls govax's own routine in MOUNTSHR,
`GOVAX$MOUNT_CONTAINER`, which any program may call too; it asks
exactly what `CONTAINER ATTACH` asks (`OPER`, then the list, or the
host gate without one). A remote process with every privilege is
refused a host path while the lock is on, and a path to no file is
refused the same way, so the refusal tells nothing of the host's files.

Whatever the list, a container must be a regular file: a directory, a
named pipe, or a device node (a raw host disk) is refused. A file
attached to one drive can't be attached to another under another name
or path (it is compared by identity). The file is opened when it is
attached, and that open file is what a mount uses: a file swapped on the
host afterwards isn't the one mounted. CONTAINER SHOW and the operators'
messages name a listed container by its name, and show a host path only
to a process that the host gate allows; the operator log, the host
user's, records each attach with its user, drive, and host file,
MOUNT/CONTAINER's too.

Tape reels follow the same rules. A reel that the list names has the
class `tape`, and goes only in a tape drive. A drive's stacker
(`CONTAINER ATTACH/STEP`) loads each next reel by the rules of the
attach that started the series:

- A series from the list stays in it. Each step reads the list again,
  and a name that the list doesn't have ends the series.
- A series by host path reaches only the next numbered files in the same
  directory, which its first attach was let through the host gate to
  reach.
- With `/CREATE`, a series creates at most 99 blank reels (S3-3).

A series goes on after the operator who started it logs out, since the
stacker belongs to the drive (S3-4). `govax tape`, which reads and
builds reels on the host, is a command that the host user types, and no
VAX process reaches it.

---

## 2. What an attacker can try

This section groups the risks by where the attacker stands. Each item
names the protection and, where a survey found one, the finding.

### 2.1 From the network, before logging in

An attacker who can reach the listeners' ports can:

- **Guess passwords.** Every try is checked with Argon2id (64 MiB, 3
  passes), one check at a time across the whole system. Each refusal
  waits 2 seconds, and an unknown username is answered exactly as a
  wrong password is, in its reply and in its timing. After
  `vax.sysgen.lgi_brk_lim` failures (5) within `vax.sysgen.lgi_brk_tmo`
  (300 seconds), the source is put in **break-in evasion** for about
  `vax.sysgen.lgi_hid_tim` (300 seconds): every login from it is
  refused, even with the right password. A *source* is an address and a
  username, or an address and "any unknown username". An IPv6 address
  counts as its whole /64 network, the block that one host is given.
  The SSH listener and the web listener share one count.

  An attacker with many addresses is a different matter (finding S1-9).
  Evasion counts each address, or IPv6 network, separately. Such an
  attacker is limited by the one-check-at-a-time rate: a check took
  23 ms on the author's computer, so about 40 tries a second, some
  three million a day. govax refuses the commonest passwords when users
  choose their own (SET PASSWORD's dictionary), and can count an
  account's failures from every address together
  (`vax.multiuser.account.failures`, off by default, as on VMS). VMS
  passwords are case-insensitive. A strong password is still what stands
  between that rate and an account.

- **Hold the login slots.** Each listener allows 10 connections waiting
  to log in, 3 from any one address or IPv6 /64 network, each for up to
  60 seconds (`vax.multiuser.pending`, `vax.multiuser.pending.address`,
  `vax.multiuser.grace`). Four IPv4 addresses can keep every slot full,
  and then no one else can log in until they let go. Users already
  logged in are not affected (finding S1-8). A firewall that limits
  connection rates is the remedy.

- **Write to your logs and your terminal.** Before Survey 1, an SSH
  client's username went into the login events as it was sent. Its
  newlines could forge lines in a headless system's log, and its escape
  sequences could command the operator's terminal. Usernames are now
  made safe before they are recorded (finding S1-6).

- **Attack the protocols.** SSH offers only the `x/crypto/ssh`
  package's secure algorithms, and refuses port forwarding, `exec`,
  subsystems, and every request but a terminal and a shell. The web
  server speaks HTTPS off the loopback address. It serves only its own
  page, refuses WebSockets from other sites' pages, sets no cookies, and
  sends a strict content security policy. It compresses only the page's
  files, which are public and the same for every browser. A terminal
  session is never compressed, so the length of what crosses the
  network tells nothing of a password. Phases 147, 180, and 184
  reviewed both listeners in detail; their reviews are in those phases'
  documents.

### 2.2 As a logged-in user without privileges

A user with an ordinary account, or an attacker who has stolen one, has
the VAX to work with. They can write and run their own programs,
MACRO-32 included. They can:

- **Try to escape the VAX's protections.** The VAX's own rules hold:
  HALT, MTPR, and REI to an inner mode fault; system space can't be
  written; `$CMKRNL` and `$SETPRV` refuse what the account doesn't hold.
  A user's condition handler is never called for a fault in an inner
  mode. govax's own doors were open, however. Survey 1 found that any
  program could:
  - run DCL commands as the system's own process, with every privilege
    and the host unlocked (S1-1, critical);
  - halt the whole system with one instruction (S1-2, S1-3);
  - have the microkernel read and write memory in kernel mode for it
    (S1-3);
  - write to the operator's console or the headless log (S1-5).

  All four are fixed. In a multiuser system, `XFC`'s console functions
  now belong to kernel mode, the console's command line is closed to
  every mode, and `CHMK` and `CHME` answer `SS$_ILLSER`, as VMS does
  for a change-mode code with no service.
- **Stop the system for everyone.** A program that read its terminal
  with the C library's `read` stopped every other session until its
  user typed a line (S1-4, fixed). Other ways remain to make the system
  slow for everyone: a long-running DCL command gives up the CPU only
  every `vax.command.slice`, and nothing limits a user's CPU time unless
  their account has `/CPUTIME`. A panic in one of govax's commands
  ends that command, not the system (S1-7, fixed).
- **Fill shared resources.** Disk space on a shared volume (use disk
  quotas), the login units (use `/MAXJOBS`), RAM disks (bounded in total
  by `vax.ramdisk.limit`), the page file (each process's page file
  quota), and the print queues.
- **Use another user's devices, or the system's.** Every device has a
  security profile, from its class's template as on VMS. An ordinary
  user is refused the console's terminal (`OPA0:`), the printers, idle
  terminal units, and another user's terminal, whether to allocate,
  assign, open, read, or write them; and a disk drive until the
  operator opens it. A user's own terminal is theirs while they are
  logged in at it. A mailbox has the protection its creator gave it.
- **Mount and dismount volumes.** A program calls `$MOUNT` and
  `$DISMOU` itself, and they ask what VMS asks: read or control access
  to the drive, `SYSNAM` for a system volume, `GRPNAM` for a group
  volume, `VOLPRO` or the volume's ownership to override its
  protection or to dismount another user's, and `OPER` for the
  operator's items. A volume another job has files open on can't be
  dismounted under it; a privileged `DISMOUNT/OVERRIDE=CHECKS` marks it
  instead, and while it is marked no one opens a new file on it or
  mounts it, the open files are read and closed as before, and the last
  close dismounts it.
- **Use the tape drives.** A user outside the system group can't mount
  a tape until the operator opens a drive (S3-5). A tape that a user
  mounts is that user's alone: another user can't list it, read or
  write its files, or mount it, as for a private disk (S3-1). A user
  who may mount a drive can write a reel up to its physical end, a
  tenth of its capacity past its end of tape, and no further (S3-2). A
  reel attached with `/CAPACITY=0` has no end (S3-6).
- **Change a volume.** SET VOLUME rewrites a mounted volume's home
  block: its label, owner, protection, default file protection,
  extension, retention, and the rest. Only the volume's owner and a
  system user may; neither `VOLPRO` nor an ACL entry giving `CONTROL`
  reaches it, as on VMS. `/ACCESSED` needs `OPER`, and `/SUBSYSTEM`
  `SECURITY`. SET SECURITY/CLASS=VOLUME changes the volume's owner,
  protection, and ACL (the home block and `SECURITY.SYS`) with control
  of it: the owner, a system user, an ACL entry giving `CONTROL`, and
  `VOLPRO`, but `VOLPRO` over a volume mounted /SYSTEM only with
  `SYSNAM` too. A volume mounted /NOWRITE can't be changed. A new label
  is written to the volume and shown at once; the mount keeps the label
  it began with for its `DISK$` name and its files' record locks, so
  processes that opened a file before and after the change still lock
  each other out of its records.
- **Flood the operators.** Any user can send the operators a message
  (`REQUEST`), and a user's actions raise security alarms where the
  security administrator has asked for them: device access refused or
  granted (`SET AUDIT/ALARM/ENABLE=ACCESS`), or any access to an object
  with an alarm ACE while the ACL class is enabled, as it is as
  shipped. A user may put an alarm ACE on an object they control, their
  own terminal or mailbox among them, as on VMS. In a loop, either sends
  messages as fast as the program runs. An operator-assisted `$MOUNT`
  (a volume asked for) is slower: it needs `TMPMBX`, each call waits
  for the operator's reply, so a process has one request out at a time,
  and the request is canceled when the process goes. A terminal whose
  output is backed up (held by Ctrl/S, or a slow connection) past 64 KB is sent none
  until it drains, so a flood can't fill the host's memory. It still
  fills the operators' screens and `OPERATOR.LOG` on the system volume
  (section 7).
- **Read what the configuration says.** `F$CONFIG` shows every
  configuration key, host paths included, to a user with `SYSPRV`, or
  to every user if the operator sets `vax.sysprv.fconfig` false (S1-10).
- **Read system space.** Most of system space is readable from user
  mode: user-mode code runs the system service vectors and the run-time
  library's stubs there. It holds nothing of other users' data. Each
  process's saved registers (its hardware PCB) and privileged stacks are
  closed to user mode. The one exception is process 1's kernel stack,
  which in a multiuser system is the job controller's, not a user's. The
  console's string pool, which every process shared, is closed in a
  multiuser system (S1-12).

govax can't be used to attack other machines. A user can't open a
network connection: the C library's socket routines aren't implemented,
and SSH forwarding is refused. The listeners answer only their own
clients, with nothing to amplify.

### 2.3 As a privileged user

These are as powerful as on VMS, plus what govax adds:

| Privilege | What it gives in govax |
| --- | --- |
| `SYSPRV` | System protection on every object, so AUTHORIZE (the authorization file) and every file. At the console, and remotely when `vax.multiuser.host` is true, the host: host files as the host user, host programs, and over SSH a host editor, whose shell escape is a shell on the host. |
| `CMKRNL`, `CMEXEC` | Kernel or executive mode, and with it any privilege (`$SETPRV` from an inner mode). In kernel mode, a program can still halt the system (`HALT`, `XFC$HALT`), end govax (`XFC$QUIT_EMULATION`), and write to the operator's console. It can't cross the host lock. |
| `SETPRV` | Every privilege. |
| `OPER` | Operator functions: SHUTDOWN, `SET LOGINS`, `$BRKTHRU` to other users, queues, `$MOUNT`'s operator items. Attaching any container that `containers.json` lists to a drive, and taking out any that no one has mounted (section 1.3); with no list, and the host open to it, any container file. Mounting one still needs access to the drive. |
| `SECURITY` | SHOW INTRUSION and DELETE/INTRUSION_RECORD; SET AUDIT and SHOW AUDIT, which choose the security alarms; `REPLY/ENABLE=SECURITY`, which receives them (with `OPER`). |

Give a remote account any of these only if you would trust its owner
with what the table says. `OPER` given to a remote account means trusting
its owner with every container the list names.

Every device has a security profile, as on VMS, made from its class's
template (`SHOW SECURITY/CLASS=SECURITY_CLASS DEVICE`): a disk drive's
and a tape drive's owner is [SYSTEM] and its protection
`S:RWPL,O:RWPL,G:R,W`; a terminal's
and a printer's `S:RWPL,O:RWPL,G,W`. `SET SECURITY/CLASS=DEVICE` (or `SET
PROTECTION/DEVICE`) changes one, with control access to it. A new
mount, and INITIALIZE, need read or control access to the drive, so a
user outside the system group, without `SYSPRV`, mounts nothing in a
drive until the operator opens it (`SET
SECURITY/CLASS=DEVICE/PROTECTION=(W:RWPL)`, or an ACE). A user's own RAM
disk needs no access. The disks' profiles and the templates are kept
across a restart in `SYS$SYSTEM:VMS$OBJECTS.DAT`, and the alarm settings
in `SYS$MANAGER:VMS$AUDIT_SERVER.DAT`, both on the system volume and
both [SYSTEM]'s, `S:RWED,O:RWED,G,W`: a user can't read or change their
way to a device or to quieter alarms. `SYSPRV` and `BYPASS` (and
`READALL`, to read) reach past the files' protection, as they reach
past any file's.

A volume's own protection (SET VOLUME/PROTECTION, SET
SECURITY/CLASS=VOLUME) and ACL are checked at every access to a file
on it, before the file's: R to look up and read, W to write, C to
create, and D to delete and rename. `SYSPRV` and `READALL` give what
they give for any object, the system category's access and reading, so
a volume whose every category is R can't be written even with them;
only `BYPASS` passes it. govax's own work on a volume runs as SYSTEM
with every privilege, `BYPASS` among them, so a narrowed volume, the
system volume too, never stops the system, and the volume's owner
and a system user can always change its protection back, whatever it
says. Every volume govax makes has protection 0 and no ACL, which
costs one comparison per access. A volume's ACL is read from
`SECURITY.SYS` at the mount. A `SECURITY.SYS` whose first block is
damaged (a bad check, lengths outside the block) is read as no profile:
the home block's owner and protection decide, and the ACL is dropped,
so an ACL entry that denied someone no longer does. `SECURITY.SYS` is
the volume owner's, with the volume's default file protection, which
as INITIALIZE gives it (`S:RWED,O:RWED,G:RE,W`) lets neither the group
nor the world write: only the owner, a system user, or someone with the
container on the host can damage it.

### 2.4 On the host

Another account on the same host can attack govax's files directly.
govax keeps its root directory owner-only, but section 4 shows where
that falls short. Anyone who can act as the host user, or as the host's
administrator, can read and change everything: the authorization file,
every container, the configuration (whose keys name host commands that
govax runs). govax can't protect against them. Protect that account.

---

## 3. The configuration and its risks

These are the configuration keys that decide a multiuser system's
exposure. *Default* is govax's when the key isn't set; *Safe* is the
value to use for a system that people outside your own account reach.

### 3.1 Where the system listens

| Key | Default | Safe | The risk |
| --- | --- | --- | --- |
| The address of `vax.multiuser.ssh` (or `--ssh ADDR:PORT`) | `127.0.0.1` | The loopback, or one address behind a firewall | Any other address exposes the SSH login to whoever can reach it. `0.0.0.0` means every interface. |
| The address of `vax.multiuser.web` (or `--web ADDR:PORT`) | `127.0.0.1` | The loopback behind a reverse proxy, or one address behind a firewall | The same, for browsers. |
| `vax.web.insecure` | false | false, unless a proxy on the same host speaks HTTPS for govax | True lets passwords cross the network in the clear. govax warns at start. |
| `vax.web.certificate`, `vax.web.key` | none: govax makes a self-signed certificate | A certificate your users' browsers trust | With a self-signed certificate, users must check the fingerprint govax shows at start. If they click past the warning, an attacker in the middle can capture passwords. |
| `vax.web.proxy` | none | Your proxy's address, if there is one | Without it behind a proxy, every browser seems to come from the proxy. One guesser's evasion then refuses every user's login. Name only proxies you control: a named proxy's `X-Forwarded-For` is believed. |
| `vax.web.origins`, `vax.web.hosts` | none | Only what your proxy's public name needs | Each origin named may open terminals from its pages. |

### 3.2 What users may do

| Key | Default | Safe | The risk |
| --- | --- | --- | --- |
| `vax.multiuser.host` | false | **false** | True lets a remote user with `SYSPRV` read and write the host user's files and run host programs. A stolen password of such an account is then the host account. |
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

govax's defaults follow VMS's, or favor a single user at their own
terminal. Survey 1 found four that are wrong for a system open to a
network (finding S1-10). A multiuser system now handles two of them:

1. `vax.sysprv.fconfig`: unless the configuration sets it, a multiuser
   system acts as if it were true, and only users with `SYSPRV` can read
   the configuration.
2. `vax.multiuser.idle` 0, sessions that never time out: a system that
   listens warns at its start (`%GOVAX-W-NOIDLE`), as it does while
   `vax.multiuser.host` is true (`%GOVAX-W-HOSTOPEN`).

The other two follow VMS, and are the site's to set for each account
(section 6):

3. New accounts have `/MAXJOBS=0`, unlimited, as on VMS.
4. New accounts' minimum password length is 6, VMS's.

### 3.5 Security alarms

govax sends VMS's security alarms, as AUDIT$SERVER's messages, to the
operators' terminals enabled for SECURITY (`REPLY/ENABLE=SECURITY`) and
to `OPERATOR.LOG`. As shipped, the alarms are VMS 7.1's: ACL,
authorization, break-ins, and login failures (`SHOW AUDIT/ALARM`).
`SET AUDIT/ALARM/ENABLE` adds others: device access by condition
(`ACCESS=FAILURE` with `/CLASS=DEVICE`), mailboxes made and deleted
(`CREATE`, `DELETE`), and volumes mounted (`MOUNT`). govax keeps no
audit journal, so `SET AUDIT/AUDIT` is kept and shown, and does nothing.
Only a user with `SECURITY` can see or change the settings, and every
change raises an alarm of its own, which can't be turned off.

Enable what you will read. `ACCESS=SUCCESS` for devices raises an alarm
at every read and write of every device, a flood by itself. If your
users shouldn't be able to raise alarms with ACEs of their own, disable
the ACL class (`SET AUDIT/ALARM/DISABLE=ACL`); the alarms of ACEs you
put on objects go with it.

---

## 4. govax's files on the host

### 4.1 What govax keeps, and how

Each configuration profile has a **root** directory, by default
`~/.govax/PROFILE_root` (`vax.root` names another). govax makes it mode
0700, readable by its owner alone. The profiles themselves are files in
`~/.govax`, written owner-only; the directory is made 0700. An older
`~/.govax` can be 0755 (the author's was, when Survey 1 looked), which
lets other accounts list the profiles and roots, though not enter a
root; a multiuser system tightens it at its start (section 4.3).

| File | Where | Mode when govax makes it | Holds |
| --- | --- | --- | --- |
| Configuration profile | `~/.govax/govax.json` | 0700, in `~/.govax` (0700 when made) | Every profile's keys: host paths and commands. |
| Authorization file (`sysuaf.json`) | the root, or `vax.authorization.file` | 0600; every save written to a temporary file and renamed | Accounts, privileges, Argon2id password hashes. |
| Queue file (`qman.json`) | the root, or `vax.queue.file` | 0600, saved the same way | Queues, jobs, their files' names. |
| System volume | `govax-system.dsk` in the root | 0600 (before Survey 1, 0644) | Every file on the system disk: users' home directories, logs, mail. |
| System volume's refresh stamp | `govax-system.dsk.refreshed`, beside the container | 0600; written to a temporary file and renamed | Which govax executable last brought the system volume up to date (its version, path, size, and time), and the container's size and time then. A forged stamp can only make a start skip that comparison, and anyone who can write it beside the container can usually write the container too. |
| Other containers | where you name them | 0600, a default volume's directory 0700 (before Survey 1, 0644 and 0755) | The files on that volume. |
| Tape reels | where you name them | 0600 (`CONTAINER ATTACH/CREATE`, a stacker's blank reels, `govax tape create`) | The records on that reel: a labeled tape's files, or save sets. |
| The vault's reels and disks | `vax.vault.path`, a subdirectory a user | directories 0700, reels 0600 | Each user's reels, as the vault created them or as you put them there, and any disks you put there. |
| Page file | the root | 0600 | Pages of processes' memory. |
| SSH host key | the root, or `vax.multiuser.hostkey` | 0600, refused at start if group or others may use it | The server's identity. |
| Web certificate key | the root, or `vax.web.key` | 0600, refused at start if group or others may read it | The web server's identity. |
| Command histories (`*history.txt`) | the root, and users' own volumes | 0600 (an older govax made the console's 0644) | The commands SYSTEM and the host's account typed at the console. |
| Print queue directories | `vax.printer.*.queue` | 0700, files 0600 | Print jobs waiting for the host's print command. |
| Container list (`containers.json`) | the root | yours to make; refused if group or others may write it | The containers an operator may attach by name, and their host files (section 1.3). |
| Host log (`govax-host.log`, and the one before it, `.old`) | the root | 0600 | Which host file was locked, what govax couldn't do for it, and which process held it. |
| Lock records | `~/.govax/holders` | directory 0700, records 0600 | A record for each lock a running govax holds: the host file, the process, the profile. Read only to tell the operator who holds a file; a false one misleads that message and nothing else. |

### 4.2 Could someone damage these files?

- **Remote users** can't reach any of them as host files while the host
  is locked. Through VMS, `SYSPRV` lets a user change the authorization
  file with AUTHORIZE, and `OPER` lets them change the queues, as on
  VMS. Give those privileges accordingly.
- **Other host accounts** are kept out by the root's mode 0700, as long
  as the root is govax's own directory, and by each file's own mode.
  Two cases needed care (finding S1-11), and a multiuser system now
  checks both at its start (section 4.3):
  - A **container outside the root** (a default volume such as
    `~/vax/work.dsk`, or one you mount by name) was made 0644 before
    Survey 1, so any account that can reach its directory could read
    every file on it. govax now makes a new container 0600.
  - A **root that already existed** when govax first used it (one you
    made for `vax.root`) keeps the mode it had until a multiuser system
    starts.
- **Two govax programs** at once can't damage a container or these
  files: each locks what it writes (section 4.4).
- **A damaged authorization or queue file** stops govax at start rather
  than being guessed at. Keep a backup of the root.

### 4.3 Does govax check the permissions?

Yes, at each start of a multiuser system, before anyone can log in
(finding S1-11). govax looks at:

- the profile directory, `~/.govax`, and the files and directories
  directly in it;
- the profile's root, and everything in it, at any depth;
- the authorization file, the queue file, and every container mounted
  at the start, the system volume's among them, wherever they are;
- `containers.json`, and every container it lists, wherever it is.

What govax keeps, `~/.govax` and the root and what is in them, it
repairs without asking: a directory that the host's group or others may
use is made 0700, and a file 0600 (its owner's execute bit kept). Each
repair is told on standard output:

```text
%GOVAX-I-MODEFIXED, /home/vax/.govax/default_root/history.txt was 0644, and is now 0600
```

A file outside them, which the configuration names, may be shared on
purpose, so govax only reports it:

```text
%GOVAX-W-HOSTMODE, /data/work.dsk is 0644: other host accounts may use it; make it 0600, or give --repair-permissions
```

Start govax with `--repair-permissions` to have those repaired too.
Links are left alone, and a file that govax can't change (another
account's) is reported. govax also refuses to start with an SSH host key
or a web key that others may read, and tells you the `chmod` to fix it.

Single-user govax checks nothing at its start: its only user is the host
account.

### 4.4 The locks on govax's files

A container in a drive is locked on the host for as long as it is there,
so that no two govax programs write it at once. A program that can write
it keeps every other govax away from it, and programs that only read it
share it. INITIALIZE/CONTAINER, `govax tape`, `govax analyze`, and VAULT
DELETE respect the same locks.

- The locks bind only govax. Another program, `cp` or `rm` among them,
  can still read, change, or delete a container that is in use.
- Another host account that may read a container can lock it too, and
  so keep govax from using it. Keep containers 0600.
- Some network file systems have no locks. govax uses a container there
  all the same, and says so on the console and in the host log
  (`%GOVAX-W-NOLOCK`). Be sure that only one govax uses it.

A user whose command is refused because of a lock is told only that the
container is in use, or that the queue manager can't start. The host file
and the process that holds it are told to the console, OPA0:, and to the
host log, never to a remote terminal, an operator's included.

---

## 5. Data at rest and encryption

govax encrypts nothing it stores. Passwords are kept as Argon2id
hashes, each with its own salt, which is what VMS's hashed passwords are
for: a stolen authorization file can't be read back, only attacked one
guess at a time, at 64 MiB and three passes a guess. Everything else is
in the clear: every file in every container, the queue file, the
histories, the page file (which holds pieces of processes' memory), and
the keys.

**Should govax encrypt its files?** Survey 1 recommends against
encryption inside govax for now, and for host-level encryption instead:

- Encryption protects data from someone who has the files but not the
  key. govax runs unattended (`--headless`) and must open its files at
  every start. Its key would therefore have to be on the same host, next
  to the files or in the host user's keychain. Anyone who can read the
  files as the host user can read the key too.
- What encryption at rest *does* protect against is a lost or stolen
  disk, a discarded machine, or a backup in someone else's hands. The
  host's own encryption covers all of these for every file at once,
  with tested, maintained code: FileVault on macOS, LUKS or fscrypt on
  Linux, BitLocker on Windows.
- Encrypting containers inside govax would cost every block read and
  write, and the code would need its own review. It is a candidate for
  a later survey if a need appears that host encryption can't meet,
  such as backups of single containers kept off the host.

So: turn on the host's disk encryption, keep govax's root on the
encrypted disk, and encrypt your backups of it.

---

## 6. Best practices: a deployment that is safe to open

Follow these steps, in this order, for a govax that people outside
your own account will use. The user's guide has every command in full.

**1. Give govax a host account of its own.** Make an ordinary host
account, never the administrator or root, used for nothing else (a
multiuser system refuses to start as root without `--allow-root`). Keep
your own files out of its reach: everything govax can do on the host,
it does as this account. Put its home on an encrypted disk (section 5).

**2. Lock down its files.** As that account:

```sh
chmod 700 ~/.govax ~/.govax/*_root
chmod -R go-rwx ~/.govax                     # every file and directory in it: owner only
find ~/.govax -perm +044 -print              # lists anything others may still read: should list nothing
```

(On Linux, `find`'s test is `-perm /044`.)

If you keep containers elsewhere, put them in a directory of mode 0700
and make each 0600. To let operators change media without host access,
list the containers they may use in the root's `containers.json`
(section 1.3), mode 0600, and nothing more. A multiuser system does the same for `~/.govax`
and the root at each start, and reports what else is open (section
4.3); `--repair-permissions` repairs that too.

**3. Set the configuration.** At least:

```sh
govax config set vax.multiuser.host=false        # the default; leave it so
govax config set vax.sysprv.fconfig=true         # a multiuser system's default
govax config set vax.multiuser.idle=30
govax config set vax.multiuser.maxusers=8        # what you need
```

**4. Set up the accounts before anyone can connect.** Give SYSTEM a
strong password. Make each user's account with a password of 12 or more
characters, `/PWDMINIMUM=12`, a `/MAXJOBS` of 1 or 2, and only the
privileges ordinary work needs (`TMPMBX` and `NETMBX`). Mark every
account you don't use `DISUSER`. Never give a remote account `SYSPRV`,
`CMKRNL`, `SETPRV`, or `OPER` unless its owner could be trusted with
your host account. See the user's guide's
[Accounts for SSH users](USERS-GUIDE.md#accounts-for-ssh-users).

**5. Give users room of their own.** Put users' files on volumes with
disk quotas (`DISKQUOTA`, SYSMAN), or on volumes of their own, so that
no one can fill a disk that others need. Give accounts that run long
programs a `/CPUTIME` limit.

**6. Choose how the network reaches govax.** Best: leave both listeners
at the loopback, and reach them through something you trust:

- For SSH, a jump host or a VPN (WireGuard, Tailscale) that only your
  users can reach. Then only they can reach govax's port.
- For browsers, Tailscale gives the host a name on your tailnet and a
  certificate for it that every browser trusts (section 6.1).
- For browsers, a reverse proxy (nginx, Caddy) on the same host that
  speaks HTTPS with a trusted certificate. Set `vax.web.insecure` true
  only if that proxy is on the loopback, and set `vax.web.proxy` to its
  address and `vax.web.origins` to its public URL.

If govax must listen on a public address itself, give it one address
(not `0.0.0.0`), and put it behind the host's firewall. Limit the rate
of new connections there to a few a minute from any one address, and
give the web server a certificate that browsers trust.

The node name, which users see in `SHOW SYSTEM`, full device names,
the operator's messages, and `LIB$GET_HOSTNAME`, is the host's short
name unless `vax.node.name` names the node. Set it on a public system
so that the host's name isn't shown to its users. A certificate that
govax makes for itself still names the host (its name is what a
browser connects to), but behind a reverse proxy only the proxy sees
that certificate.

**7. Run it unattended, and watch it.** Run a public system with
`--headless` under the host's service manager (launchd, systemd),
restarted if it ends. The headless log records every login, failure,
refusal, and break-in evasion, with the client's address. Send it where
you keep logs, and look at it. Rules in a tool such as fail2ban can
match its lines `authentication failed for USER from ADDRESS` and
`break-in evasion begins ... from ADDRESS` to block an address at the
firewall, which also stops attackers with many addresses (section 2.1).
At the console, SHOW INTRUSION lists the sources in evasion.

**8. Keep govax current, and back it up.** Build govax with the
latest patch release of its Go version, and rebuild it when Go or
govax's modules have security releases (`go list -m -u all`, and
`govulncheck ./...` from `golang.org/x/vuln`). Most of the
vulnerabilities that reach govax are in Go's own HTTP and TLS server,
which only a new Go fixes (finding S1-16). Back up the root while
govax is stopped, and encrypt the backup.

**A short checklist**, for each start of a public system:

- [ ] govax runs as its own host account, not root.
- [ ] `~/.govax` and the root are 0700; their files 0600.
- [ ] `vax.multiuser.host` is false.
- [ ] `vax.sysprv.fconfig` is true; `vax.multiuser.idle` is set.
- [ ] Every account that can log in has a strong password; unused ones are `DISUSER`.
- [ ] No remote account has `SYSPRV`, `CMKRNL`, `SETPRV`, or `OPER` that it doesn't need.
- [ ] Shared volumes have disk quotas; accounts have `/MAXJOBS`.
- [ ] `vax.node.name` names the node, if the host's name shouldn't be shown.
- [ ] The listeners are at the loopback behind a proxy or VPN, or at one address behind a firewall with rate limits.
- [ ] Browsers see a trusted certificate (section 6.1 shows one way), or users check the fingerprint.
- [ ] The log is collected and watched.
- [ ] govax was built with the latest Go patch release, and `govulncheck ./...` finds nothing it calls.

### 6.1 How to use Tailscale for secure web connections

The certificate that govax makes for itself is signed by govax, so a
browser doesn't trust it. Users must check its fingerprint and click
past a warning, and some browsers won't let them: Safari on an iPad or
iPhone refuses such a certificate outright. A certificate that browsers
trust usually means owning a domain and running a certificate
authority's client. Tailscale gives you both without either:

- A private network (a *tailnet*) that only your own devices, and those
  of people you invite, can reach. govax's port need not be open to
  the internet at all.
- A name for each machine on it, `vaxhost.tail1234.ts.net` (MagicDNS;
  your tailnet has its own `tailNNNN` part).
- A certificate for that name from Let's Encrypt, which every browser
  trusts (`tailscale cert`).

Users then open `https://vaxhost.tail1234.ts.net:8443/` with Tailscale
running on their device, and see no warning.

**What it protects, and what it doesn't.** Everyone on the tailnet can
reach the port, so govax's accounts, passwords, and break-in detection
still matter. Use the tailnet's access controls to let only the people
who should log in reach the web port. govax sees each device's tailnet
address (`100.x.y.z`), so its log and break-in detection tell devices
apart. A certificate from Let's Encrypt is published in the public
Certificate Transparency logs: the machine's tailnet name is then
public, though nothing outside the tailnet can reach it.

**1. Enable HTTPS for the tailnet.** In Tailscale's admin console,
on the DNS page, turn on MagicDNS if it is off, and under HTTPS
Certificates choose Enable HTTPS. This is done once for the tailnet.

**2. Find the machine's name and address.** On the host that runs
govax:

```sh
tailscale status --json | grep -m1 '"DNSName"'
tailscale ip -4
```

The first shows the machine's MagicDNS name, `vaxhost.tail1234.ts.net.`
(use it without the final dot), and the second its tailnet IPv4
address, `100.x.y.z`. The machine's name is also on the Machines page
of the admin console. On a Mac,
the `tailscale` command is in the app,
`/Applications/Tailscale.app/Contents/MacOS/Tailscale`, unless you
have put it on your PATH.

**3. Get the certificate.** Save this script in the profile's root,
as `~/.govax/server_root/tailnet-cert.sh` for a profile named
`server`, with your machine's name in `NAME`:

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
including the Mac App Store's, whose sandbox may keep it from writing a
file in govax's root itself. Run it, and check what it wrote:

```sh
chmod +x ~/.govax/server_root/tailnet-cert.sh
~/.govax/server_root/tailnet-cert.sh
grep BEGIN ~/.govax/server_root/tailnet.pem
openssl x509 -in ~/.govax/server_root/tailnet.pem -noout -subject -issuer -enddate
```

`grep` lists the certificate, then Let's Encrypt's chain (one or more
certificates), then the private key. `openssl` shows the machine's
name as the subject and Let's Encrypt as the issuer. The file's mode
is 0600, which govax requires of a key file.

**4. Configure govax.** Name the file as both the certificate and the
key, add the name to the hosts the web server answers to, and listen at
the tailnet address only:

```sh
govax -p server config set vax.web.certificate=tailnet.pem
govax -p server config set vax.web.key=tailnet.pem
govax -p server config set vax.web.hosts=vaxhost.tail1234.ts.net
govax -p server config set vax.multiuser.web=100.x.y.z:8443
```

A relative path is from the profile's root. govax takes the
certificates and the key from the one file by their kinds. Listening at
`100.x.y.z` rather than `0.0.0.0` keeps the web server off the local
network and every other interface. Then Tailscale must be running when
govax starts, or govax can't listen there. The SSH listener can be put
at the tailnet address the same way (`vax.multiuser.ssh=100.x.y.z:2222`).

**5. Start govax.** It shows the certificate's fingerprint as it
starts listening, and there is no `%GOVAX-I-CERTMADE` line, since
govax uses your certificate rather than making its own.

**6. Connect.** On each user's device (computer, iPad, or phone),
install Tailscale, log in to the tailnet (or accept the machine shared
with them), and open `https://vaxhost.tail1234.ts.net:8443/`. The
address works without `https://` too: govax answers `http://` at its
HTTPS port with a redirect. Use the tailnet name even on the same local
network as the host: the certificate names nothing else, and Tailscale
connects the devices directly when it can.

**7. Renew it.** Let's Encrypt's certificates last 90 days or less,
and `tailscale cert` gets a new one as the old one nears its end. Run
the script every week or so, from cron or launchd. The running server
takes up a new certificate with no restart, as browsers connect a
minute or two after it changes, and reports `%GOVAX-I-CERTRELOADED`
(the user's guide's
[The web server](USERS-GUIDE.md#the-web-server)).

---

## 7. The risks that remain

After the surveys' fixes, these risks remain for a system open to the
internet. Each is an open or accepted finding in an appendix.

- **Some failures can't be caught.** A panic in a command now ends
  only that command, but Go can't recover from running out of memory.
  A file whose sizes ask for more memory than the host has still ends
  govax. Fuzzing found two such sizes, now bounded, and the fuzz targets
  stay to find more (S1-7). Survey 2 bounded the sizes and links it
  found in the files govax's Go code reads (Appendix C).
- **The login slots can be held.** A few IPv4 addresses can keep others
  from logging in for a while (S1-8). A firewall's rate limits are the
  remedy.
- **Many addresses evade break-in detection.** Use strong passwords, a
  firewall, and log-driven blocking; consider
  `vax.multiuser.account.failures` (S1-9).
- **System space is readable from user mode**, as it must be for
  user-mode code to run the system service vectors there. It shows
  where things are, not other users' data (S1-12).
- **Nothing is encrypted at rest** (section 5).
- **A reel without a capacity has no end.** A reel attached with
  `/CAPACITY=0`, or with `vax.tape.capacity` set to 0, grows its host
  file for as long as a program writes to it (S3-6). Give remote users'
  drives reels with a capacity.
- **The vault holds what users write.** Each user can fill up to
  `vax.vault.limit` reels of `vax.vault.capacity` bytes on the host's
  disk (S4-1). Size both to the host.
- **Nothing protects a container on a file system without locks** from
  a second govax (S5-5). Keep containers on a local disk.
- **Kernel mode can still stop the system.** Anyone you give `CMKRNL`
  can halt govax. That is the trust `CMKRNL` means on VMS too.
- **Operators' messages can come in a flood.** A user can send
  `REQUEST`s, or raise security alarms (section 3.5), as fast as a
  program runs. govax bounds what each terminal holds, but the
  operators' screens and `OPERATOR.LOG` take them all, as on VMS. Watch
  the system volume's free space, start a new log (`REPLY/LOG`), and
  disable the alarms you don't need.

---

## Appendix A. Surveys: the index and the method

### A.1 Index

| Survey | Date | Scope | Findings | Fixed |
| --- | --- | --- | --- | --- |
| [1](#appendix-b-survey-1-external-threats-to-a-multiuser-system-2026-12-15) | 2026-12-15 | External threats to a multiuser system: the listeners, an authenticated user's reach (VAX code included), the host's files, denial of service, the configuration's defaults, data at rest | 17 | 13, and 2 mitigated |
| [2](#appendix-c-survey-2-sizes-in-what-govaxs-go-code-reads-2026-12-15) | 2026-12-15 | Sizes, counts, and links in the files and arguments govax's Go code reads: objects, libraries, images, debug symbol tables, save sets, indexed files, ODS-2 volumes, run-time library lengths | 10 | 9 |
| [3](#appendix-d-survey-3-tapes-in-a-multiuser-system-2026-12-22) | 2026-12-22 | Tapes in a multiuser system: the drives and their protection, reels as host files, the container list and stackers, labeled tapes among users, the tape formats' readers | 7 | 3 |
| [4](#appendix-e-survey-4-the-vault-2026-12-22) | 2026-12-22 | The vault: host files it makes for users through the host lock, whose reels a user reaches, the host's disk, the vault as an operator, the VAULT command | 7 | 3 |
| [5](#appendix-f-survey-5-the-hosts-locks-2026-12-27) | 2026-12-27 | The locks on containers and govax's other host files: what a remote user learns or causes when one is refused, the reports to the host, the records of who holds a lock | 8 | 2 |

### A.2 How a survey is done

A survey is a security audit of one area. It has a **scope**, says what
it **looked at** and how, lists its **findings**, and records its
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
- **The clean-room rules hold.** VMS behaviour comes from DIGITAL's
  manuals, the *Internals and Data Structures* book, and probes of real
  VMS, as for any other govax work.

---

## Appendix B. Survey 1: external threats to a multiuser system (2026-12-15)

### B.1 Scope

A govax started with `--multiuser`, `--webserver`, or both, and opened
to the internet. The questions were: what can an attacker on the network
do, and what can a logged-in user do to the VAX, to other users, and to
the host? What denial of service is possible, and can govax be made a
tool against others? How well does govax keep its files on the host,
should it encrypt them, and are its defaults safe? The author asked in
the course of the survey that it also cover whether VAX code can defeat
govax's protections, since govax is not a full VMS, and whether govax
detects and repairs bad permissions on its own files.

### B.2 What was looked at

- **The earlier reviews**: Phase 147's (SSH: algorithms, limits,
  requests, the host key, the authorization file, an unprivileged
  account's reach), Phases 180 and 184's (the web server, its headers
  and origins, TLS, the page, the dialog, slow clients), Phase 186's
  (the host lock). Their tests still stand; this survey didn't repeat
  them.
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
  system loop, panics (seven of govax's binary readers given 20,000
  random inputs each: `obj`, `lbr`, `vmsimage`, `backup`, `dbgsym`),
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
sets `$STATUS`. The session goes on at its prompt. A procedure the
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
firewall rate limits (section 6 now does).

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
limit on failures per account, whatever the address (it slows a
distributed guesser, at the cost of letting anyone slow an account's
logins); add VMS's `DISPWDDIC`-style dictionary check to `SET PASSWORD`.
Until then, rely on strong passwords and log-driven blocking (section
6).

*Mitigated:* all three recommendations. The break-in database counts an
IPv6 address by its /64 network, SHOW INTRUSION writing it as the
network's address (`[2001:DB8:1:2::]::BOB`); the events and alarms
still name the address itself, for log-driven blocking.
`vax.multiuser.account.failures` counts an account's failures from every
address together (off by default, as on VMS: it lets anyone keep a
known account from logging in remotely), its evasion a USERNAME
intruder in SHOW INTRUSION. SET PASSWORD, and the change a login
forces, refuse a password made from the username (`PWDWEAK`) or found in
govax's own dictionary of the passwords guessers try first
(`PWDINDIC`), unless the account has `DISPWDDIC`; AUTHORIZE's passwords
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
by the site (section 6); S1-9 adds the password checks.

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
with `--repair-permissions`. Section 4.3 has the detail. `ods2`'s own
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
so in the user's guide. *Fixed:* `--multiuser` and `--webserver` (since
December 2026, `--multiuser` alone) refuse an effective user id of 0 unless `--allow-root`, a command-line option
with no configuration key, insists.

**S1-14. Nothing is encrypted at rest (Info, accepted).** See section 5.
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
govax was built with (`go.mod` says `go 1.26.0` and names no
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
reports "No vulnerabilities found." `go.mod` now says `toolchain
go1.26.12`, so `go build` fetches and uses it wherever an older Go is
installed (unless `GOTOOLCHAIN` says otherwise; a `go.work` needs the
same line). A Go release later than govax's line still needs a rebuild
(section 6, step 8).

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

## Appendix C. Survey 2: sizes in what govax's Go code reads (2026-12-15)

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
  user (section 1.2). A Go loop that never returns, whether in a command
  or in a system service called from a user's program, stops every
  process until it ends.

The question was which of these readers a user can reach with sizes or
links of their own making, and what each would cost. The author asked
during the survey that it also cover the `ods2` module's reading of a
volume's structures (`INDEXF.SYS`, the bitmaps, the file headers).

### C.2 What was looked at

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
  container (section 1.3), and writing a mounted volume's blocks needs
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
entry in a bucket. It went on until a bucket held the key or was marked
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
(`mappedBlocks`, its real allocation), whatever its record attributes
say. A restore to a volume writes a file a block at a time
(`backup.File.EachBlock`), keeping only which data record holds each
block, 4 bytes a block; the missing ones are zeros. The restored
file's end of file is still the saved one, as VMS keeps it. `rms`'s
`TestSaveForgedEndOfFile` saves a file whose end of file and highest
block claim 2 TB, and `backup`'s `TestEachBlock` holds `EachBlock` to
`Data` over every save set in `testdata/backup69` and the forged file.
A restore to the host still builds the file's bytes in memory, up to
1 GiB, to convert its records; it needs host access, which the host
lock (section 1.3) keeps from remote users.

**S2-4. LINK's buffers (Medium, fixed).** LINK lays a cluster out from
its PSECTs' lengths, 32-bit fields of the objects, and allocated each
image section whole (`cluster.go`) before it checked that the cluster
fit in P0 space. A PSECT of 4 GB, which `.BLKB` makes without forging
anything, was a 4 GB allocation (C.2), and lengths whose sum passed
32 bits wrapped. In a traceback or `/DEBUG` link, `writeDST`
(`pass2.go`) grew the debug symbol table to whatever offset the object's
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
  header's word count of its blocks can say; past that is an error.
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
buffer of its count. A program that passed 2 GB asked for 2 GB, whatever
memory it had. The 16-bit lengths of descriptors and `$QIO` buffers,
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
`machine.ReadBytes` allocated whatever size it was asked for before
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
longer one comes back cut, with `ErrRecordTooBig`, the rest of it passed
over to its delimiter. A Reader has no limit unless it is given one.
VMS's limit for a stream record proved larger than 32,767 bytes: VMS 7.3
read one of 32,768 whole (RMS$_RTB at a 32,767-byte buffer, with
RAB$L_STV 32768: `testdata/sum117`, case X32767). So the `$GET` reader
is given 65,535 bytes, the largest buffer RAB$W_USZ can name (`rms`'s
`maxStreamRecord`), and a record cut there is RMS$_RTB with as much as
fits in the buffer, RAB$L_STV the length it was cut to; what VMS does
with a longer record is unconfirmed. TYPE.EXE and every VAX program read through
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

### D.2 What was looked at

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
drive reports end of tape, and writes go on, as a real reel has tape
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
99th ends the series, and the operators are told why. To go on, the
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

A series goes on after the operator who started it logs out, since the
stacker belongs to the drive. The probe confirmed this: the next step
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

### E.2 What was looked at

- **Names and paths.** `internal/vault` turns a username and a label
  into a path: names of A to Z, 0 to 9, `_`, `$`, and `-` only, upper
  case, a reel's label up to 6 characters and a disk's up to 12, a
  username up to 12. Every path was checked to stay inside the user's
  subdirectory (`TestPathStaysInside`), and `FuzzPath` ran for 10
  seconds. Listing and deletion take regular files only, never a link.
- **Whose reels.** The vault looks only in the requesting process's
  user's subdirectory, and the VAULT command only in the user's own.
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
host with many users, lower the limit or the capacity, as section 3.2
says.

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
to the operators say "Message from user VAULT". An account named VAULT,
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
only from the requesting process's user's subdirectory, and the VAULT
command acts only on the user's own, except `SHOW/USER` and `/ALL`,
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

## Appendix F. Survey 5: the host's locks (2026-12-27)

### F.1 Scope

govax locks each container in a drive, and its other host files, against
other govax programs on the host, and tells the console and a host log
when a lock keeps it from something (section 4.4). The survey asked:

- What can a remote user learn of the host from a refusal?
- Can a user cause a refusal for others, or fill the console or the host's
  disk with reports?
- Can a container still be written by two programs, or written over while
  it is in use?
- Can the records of who holds a lock, or the log, be used against govax?

It is not about the host account itself, which can do anything to these
files (section 2.4).

### F.2 What was looked at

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
checks them at its start (section 4.3), so this needs a container that
was shared on purpose.

**S5-4. Waits (Info, accepted).** A change to the authorization or queue
file waits for another govax's change to end, and nothing else in the
system runs meanwhile. Only a program of the host account can hold those
locks for long. A wait of five seconds is reported to the host log and to
standard error, with the process that holds the lock.

**S5-5. No locks (Info, accepted, reported).** Refusing a container on a
file system that has no locks would make it unusable, so govax goes on
and reports it.

**S5-6. That a file is in use (Info, accepted).** The user's message says
"in use by another govax session". It is about a container the user may
name already, by a host path or a name in the container list, and without
it the refusal would make no sense.

**S5-7. What a remote user sees (Info).** No path, process ID, or profile
reached either remote user. The reports are not operator messages, so no
operator class and no `OPERATOR.LOG` has them.

**S5-8. The records and the log (Info).** Both are made owner-only. A
record is read only after a lock is refused, to a limited size. A damaged
one is passed over, and one whose process has ended is deleted. Control
characters in what they name are shown as `?`, so that a file's name can't
write to the console's terminal or make a false line in the log.

### F.4 Actions taken

| Finding | Change | Tests |
| --- | --- | --- |
| S5-1 | A lock held by each attachment (`rms.MountTable.claim`), `hostlock.Guard` | rms's `TestContainerLock`, dclcmd's `TestMountContainerBusy`, `TestInitializeContainerBusy`, `TestVaultBusy`, sysman's `TestContainerStepBusy`, cmd/govax's `TestHostCommandsBusy` |
| S5-2 | Reports compared by full path (`hostdiag`'s `full`) | hostdiag's `TestLocked`, `TestLockedSpellings` |
| S5-7 | None needed | multitest's `TestLockSecurity207` |
| S5-8 | None needed | hostlock's `TestHolders`, `TestHoldersDamaged` |
