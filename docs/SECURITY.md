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
- [7. The risks that remain](#7-the-risks-that-remain)
- [Appendix A. Surveys: the index and the method](#appendix-a-surveys-the-index-and-the-method)
- [Appendix B. Survey 1: external threats to a multiuser system (2026-12-15)](#appendix-b-survey-1-external-threats-to-a-multiuser-system-2026-12-15)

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
| **Remote users** | SSH (`--multiuser`) or a browser (`--webserver`), each with a VMS account and password | What their VMS account allows, *inside* the VAX. With `vax.multiuser.host` false (the default) nothing on the host, whatever their privileges. |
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
  sends a strict content security policy. Phases 147, 180, and 184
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
- **Read what the configuration says.** `F$CONFIG` shows every
  configuration key, host paths included, to a user with `SYSPRV`, or
  to every user if the operator sets `vax.sysprv.fconfig` false (S1-10).
- **Read system space.** Most of system space is readable from user
  mode: user-mode code runs the system service vectors and the run-time
  library's stubs there. It holds nothing of other users' data. Each
  process's saved registers (its hardware PCB) and privileged stacks are
  kernel-only, and the console's string pool, which every process
  shared, is closed in a multiuser system (S1-12).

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
| `OPER` | Operator functions: SHUTDOWN, `SET LOGINS`, `$BRKTHRU` to other users, queues. |
| `SECURITY` | SHOW INTRUSION and DELETE/INTRUSION_RECORD. |

Give a remote account any of these only if you would trust its owner
with what the table says.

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
| `vax.multiuser.address` (or `--multiuser ADDR:PORT`) | `127.0.0.1` | The loopback, or one address behind a firewall | Any other address exposes the SSH login to whoever can reach it. `0.0.0.0` means every interface. |
| `vax.web.address` (or `--webserver ADDR:PORT`) | `127.0.0.1` | The loopback behind a reverse proxy, or one address behind a firewall | The same, for browsers. |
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
| Other containers | where you name them | 0600, a default volume's directory 0700 (before Survey 1, 0644 and 0755) | The files on that volume. |
| Page file | the root | 0600 | Pages of processes' memory. |
| SSH host key | the root, or `vax.multiuser.hostkey` | 0600, refused at start if group or others may use it | The server's identity. |
| Web certificate key | the root, or `vax.web.key` | 0600, refused at start if group or others may read it | The web server's identity. |
| Command histories (`*history.txt`) | the root, and users' own volumes | 0600 (an older govax made the console's 0644) | The commands SYSTEM and the host's account typed at the console. |
| Print queue directories | `vax.printer.*.queue` | 0700, files 0600 | Print jobs waiting for the host's print command. |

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
- **A damaged authorization or queue file** stops govax at start rather
  than being guessed at. Keep a backup of the root.

### 4.3 Does govax check the permissions?

Yes, at each start of a multiuser system, before anyone can log in
(finding S1-11). govax looks at:

- the profile directory, `~/.govax`, and the files and directories
  directly in it;
- the profile's root, and everything in it, at any depth;
- the authorization file, the queue file, and every container mounted
  at the start, the system volume's among them, wherever they are.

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
and make each 0600. A multiuser system does the same for `~/.govax`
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
- For browsers, a reverse proxy (nginx, Caddy) on the same host that
  speaks HTTPS with a trusted certificate. Set `vax.web.insecure` true
  only if that proxy is on the loopback, and set `vax.web.proxy` to its
  address and `vax.web.origins` to its public URL.

If govax must listen on a public address itself, give it one address
(not `0.0.0.0`), and put it behind the host's firewall. Limit the rate
of new connections there to a few a minute from any one address, and
give the web server a certificate that browsers trust.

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
- [ ] The listeners are at the loopback behind a proxy or VPN, or at one address behind a firewall with rate limits.
- [ ] Browsers see a trusted certificate, or users check the fingerprint.
- [ ] The log is collected and watched.
- [ ] govax was built with the latest Go patch release, and `govulncheck ./...` finds nothing it calls.

---

## 7. The risks that remain

After Survey 1's fixes, these risks remain for a system open to the
internet. Each is an open finding in Appendix B with a recommendation.

- **Some failures can't be caught.** A panic in a command now ends
  only that command, but Go can't recover from running out of memory.
  A file whose sizes ask for more memory than the host has still ends
  govax. Fuzzing found two such sizes, now bounded, and the fuzz targets
  stay to find more (S1-7).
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
- **Kernel mode can still stop the system.** Anyone you give `CMKRNL`
  can halt govax. That is the trust `CMKRNL` means on VMS too.

---

## Appendix A. Surveys: the index and the method

### A.1 Index

| Survey | Date | Scope | Findings | Fixed |
| --- | --- | --- | --- | --- |
| [1](#appendix-b-survey-1-external-threats-to-a-multiuser-system-2026-12-15) | 2026-12-15 | External threats to a multiuser system: the listeners, an authenticated user's reach (VAX code included), the host's files, denial of service, the configuration's defaults, data at rest | 16 | 12, and 2 mitigated |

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

**S1-13. govax ran as root without a word (Low, fixed).** Nothing stops
or warns an operator who starts a multiuser system as root or as the
host's administrator. The host account is everything a host lock or a
`SYSPRV` user's reach is measured against. *Recommendation:* refuse
to start a multiuser system as root (with an option to insist), and say
so in the user's guide. *Fixed:* `--multiuser` and `--webserver` refuse
an effective user id of 0 unless `--allow-root`, a command-line option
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
exceptions apply everywhere: the toolchain (S1-16), a new container's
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
| S1-13 | `--allow-root` (`cmd/govax/asroot.go`): a multiuser system, by `--multiuser`, `--webserver`, or a profile's keys, refuses to start with an effective user id of 0 without it. The option has no configuration key, so it is never left on by accident. | cmd/govax's `TestCheckRunAsRoot` |
| S1-16 | `go.mod`'s `toolchain go1.26.12`: govax is built with the Go release that fixes every vulnerability govulncheck found. | `go test ./...` under go1.26.12; `govulncheck ./...` clean |

Found while testing the fixes, and fixed: multitest's
`TestBrowserScriptCorpus` (its `typefile` case, and so `TestSystemMode`)
had failed since Phase 186. Its browser session, a remote one, worked in
a host directory, which the host lock now refuses. Like Phase 186's
other such tests, it now opens the host for itself. Browser tests skip
where there is no browser, so the failure had gone unseen.

The documents changed with them: HELP XFC and VAX-VMS-INTERNALS.md
(XFC's console functions and the CHMK dispatcher in a multiuser system),
the user's guide (its security sections point here), and CLAUDE.md.
