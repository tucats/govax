# Phase 147 — Multiuser: SSH

**Status:** planned 2026-12-05. Survey done and reviewed 2026-12-06.
Done 2026-12-06. The author's hands-on checks and the F$CONFIG question
were answered the same day (progress log).

This phase is part of the multiuser program (Phases 141 and 143–151). The
program's plan, survey, and decisions are in
[Phase 141](PHASE-141%20-%20multiuser.md); this doc refines that plan's
entry for Phase 147 ("Later phases — the subtasks as now seen"). Where the
two differ, this doc wins, and its progress log says why. The program's
"Rules for every commit" (Phase 141, Part C) apply to every subtask here.

Subtask 1 is a survey. It takes the code as it stands when the phase
begins, checks each requirement of the plan against it and against the
SSH package, settles the open questions, and rewrites the requirements
and subtasks as the phase's decisions (Parts A and B) before any other
work starts.

## Goal

govax listens for SSH connections. A user connects, is authenticated
against the authorization file, and receives an interactive process on a
terminal of their own. The listener resists password guessing, offers
nothing but a shell, and closes the connection when the user logs out,
when the process is stopped, or when the system shuts down. Accounts with
SYSPRV may use EDIT on a remote terminal through a host pseudo-terminal.
USERS-GUIDE.md describes how to run a multiuser system and how to connect to it.

## Starting point

- **Lines** (Phase 141): a connection becomes a `corevms.Line`, as the
  host terminal and the virtual line are.
- **Line editing** (Phase 143), **interactive processes** (Phase 144,
  `StartInteractive` from a begun `Login`), **the system loop and
  `--multiuser`** (Phase 145), and **the gates for commands** (Phase
  146).
- **The SSH package is already in the module graph.**
  `golang.org/x/crypto` is a direct dependency (for Argon2id), and its
  `ssh` package is pure Go.
- **Accounts**: `uaf.CheckPassword`, the DISUSER flag, the CLI, and the
  authorization file's host lock.

## Governing decisions (Phase 141)

- **Decision 1, SSH by `golang.org/x/crypto/ssh`.** The listener is a
  package of its own, `internal/sshline`, the only importer of the `ssh`
  package. It turns a connection into a `Line`.
- **Decision 6, authentication at the connection.** The password callback
  checks the account as LOGINOUT does and the password with
  `uaf.CheckPassword`, reading the authorization file under its host lock.
  Usernames are uppercased. An account with no password is refused. A
  login is refused, with the reason in the banner, when the user limit,
  MAXJOBS, or the process table is full. Guessing is slowed: one
  Argon2id check at a time, a delay after a failure, three tries a
  connection, and an address refused for a while after repeated
  failures. Only password and keyboard-interactive authentication; no
  public keys, `exec`, subsystems, or forwarding. A session with no pty
  is a terminal without echo. The host key is an Ed25519 key that govax
  creates the first time (`~/.govax/ssh_host_ed25519_key`, mode 0600).
- **Decision 11, EDIT on a remote terminal**, for accounts with SYSPRV,
  through a host pseudo-terminal opened with `golang.org/x/sys`, with no
  cgo. If that proves too difficult, EDIT is refused on remote terminals
  (the author allowed for this at the review).
- **Decision 14**: a lost connection deletes its process tree; STOP/ID
  closes the connection.
- **Decision 15**: the listening address defaults to the loopback;
  `vax.multiuser.idle` closes idle connections.
- **The review, question 5**: SYSTEM may log in over the network if it
  has a password.

## Sources

- RFCs 4251 to 4254 (the SSH architecture, authentication, transport, and
  connection protocols), through the `ssh` package's documentation.
- The *Guide to System Security*: break-in detection and evasion, login
  classes.
- The `golang.org/x/sys/unix` documentation, for pseudo-terminals.

# Part A — The survey

Read on 2026-12-06: `corevms/line.go`, `corevms/driven.go`,
`corevms/termobj.go`, `corevms/termchars.go`, `corevms/interactive.go`,
`corevms/login.go`, `corevms/authorization.go`, `corevms/hangup.go`,
`corevms/shutdown.go`, `dclshell/runsystem.go`, `dclshell/offload.go`,
`dclshell/sessionio.go`, `dclcmd/edit.go`, `dclcmd/context.go`,
`console/multiuser.go`, `cmd/govax/multiuser.go`,
`cmd/govax/hostkeyline.go`, `cmd/govax/authorization.go`,
`cmd/govax/pty_darwin_test.go`, `cmd/govax/pty_linux_test.go`,
`uaf/password.go`, `uaf/file.go`, `uaf/names.go`,
`multitest/multitest.go`; the `ssh` package of `golang.org/x/crypto`
v0.59.0 (`server.go`, `keys.go`); and section 5.7 of the *Guide to System
Security* (OpenVMS VAX 6.0, pages 5-31 to 5-36).

## A.1 What a connection must become

Everything a connection needs on the machine's side exists. A driven
line is a `KeyLine` (`SetKeys`: the line pushes keys to the Terminal's
driver from its own goroutine) with `Size`, `Type`, `HangUp`, and
`SetWakeUp`. The multiuser console's `hostKeyLine` is exactly that
shape, and is the model for the SSH line. `StartInteractive(line,
login, JobRemote)` checks the limits, takes the lowest free unit, makes
the Terminal, and creates the process. `completeInteractive` closes the
line when the process ends, however it ends.

Findings:

- **No goroutine but the machine's can start a login.** `BeginLogin`
  writes the last-login time through `UpdateAuthorization`, and
  `StartInteractive` reads the process table. Both are the machine's.
  Today only the harness (`multitest.Login`) and the console call them,
  on the machine's goroutine. A connection's goroutine needs a way to ask
  the system loop to do it, and to receive the answer.
- **`System.Authorization()` is the machine's too.** It keeps a cache
  without a lock. The listener's password check must read the file
  itself (`uaf.Load`). It needs no host lock to do so: `Save` writes a
  temporary file and renames it, so a reader always sees a whole file.
  Decision 6's "under its host lock" is not needed for a read.
- **`BeginLogin` checks the account again** (`LoginRecord`), so an
  account disabled between the password check and the login is still
  refused.

## A.2 The `ssh` package

`golang.org/x/crypto` v0.59.0 is a direct dependency already, and its
`ssh` package is pure Go. Its server side is `ssh.NewServerConn(conn,
config)`, which runs the handshake and authentication and returns the
connection, its channel requests, and its global requests. Useful
`ServerConfig` fields:

| Field | Use |
|---|---|
| `PasswordCallback`, `KeyboardInteractiveCallback` | The two methods offered. With `PublicKeyCallback` and `GSSAPIWithMICConfig` nil, no other method is offered. |
| `MaxAuthTries` | Tries a connection. 0 means 6, so it is set explicitly. |
| `BannerCallback` | Text sent before authentication: SYS$ANNOUNCE's place. |
| `BannerError` | An authentication error that carries a banner message. |
| `PreAuthConnCallback` | The connection before authentication, which may send banners. |
| `ServerVersion` | The identification string (default `SSH-2.0-Go`). |
| `AuthLogCallback` | Called for every attempt, with the method and the error. |

The package also offers `MarshalPrivateKey` and `ParsePrivateKey`
(OpenSSH's key format) and `ServerConn.SendRequest`, which sends
`keepalive@openssh.com`.

What the package does not do is limit anything outside one connection's
authentication: how many connections may be in authentication at once,
how long the handshake may take, how fast one address may retry. Those
are govax's own, through `net.Conn` deadlines and counts in the
listener.

## A.3 Passwords and guessing

`uaf.CheckPassword` is Argon2id at 64 MiB, 3 passes, and 4 lanes.
Measured on 2026-12-06 on the development machine, one check of a wrong
password takes 24 to 25 ms. Four connections checking at once would take
256 MiB. Checking one at a time bounds the memory to 64 MiB and the rate
to about 40 guesses a second on this machine, before any delay or
break-in evasion applies.

`CheckPassword` refuses an empty hash: an account with no password
matches nothing, as Decision 6 requires. An unknown username today would
return at once, without an Argon2id check, which reveals by timing which
usernames exist.

## A.4 VMS's break-in rules

The *Guide to System Security* (section 5.7.6 and pages 5-33 to 5-35)
describes them:

- **LGI_RETRY_LIM and LGI_RETRY_TMO.** A dial-up user has three tries,
  with 20 seconds allowed between them, before the line is dropped.
- **LGI_BRK_LIM** (default 5). Only failures for invalid passwords count,
  each from a source. For a network login, the source is the remote node
  and the remote username. Invalid usernames "never trigger break-in
  detection", but are counted together, per terminal, for security
  alarms.
- **LGI_BRK_TMO** (default 300 seconds). The first failure from a source
  expires LGI_BRK_TMO later. Each further failure adds another
  LGI_BRK_TMO to the expiry. If no failure comes before the expiry, the
  source is forgiven. A successful login does not reset the count.
- **Evasion.** When a source's failures exceed LGI_BRK_LIM, logins from
  that source are refused, even with the right password, for
  LGI_HID_TIM times a random number from 1 to 1.5. The guide does not
  give LGI_HID_TIM's default.
- **LGI_BRK_TERM** and **LGI_BRK_DISUSER** change what is counted and
  disable the account. **SHOW INTRUSION** lists the database.

govax has none of this. `vmsdef` has the SYI$ item codes (for example
`SYI$_LGI_HID_TIM`), and the `vax.sysgen.*` keys are the place for the
parameters (`machine/sysgen.go`).

## A.5 The accounts

`uaf.Record` keeps the VMS flags by name, but LOGINOUT's checks
(`LoginRecord`) act only on DISUSER and the CLI. Flags that matter to a
remote login:

- **AUTOLOGIN**: on VMS the account may log in only by automatic login,
  never with a username and password (AUTHORIZE's description of the
  flag). govax has no automatic login, so it could refuse the account over
  SSH.
- **PWD_EXPIRED**: VMS makes the user set a new password at login. govax
  does not enforce it at the console either (Phase 95 left expiry and
  lifetimes; Phase 141, "Future work"). *(Planned as Phase 153.)*
- **CAPTIVE**, **RESTRICTED**, **DISCTLY**: not enforced anywhere yet.

The record has no access restrictions (VMS's /NOREMOTE, the primary and
secondary days, the hours). Those are not in scope.

## A.6 The banner and the welcome

SYS$ANNOUNCE is a logical name, so only the machine can translate it.
VMS shows it before the `Username:` prompt, and the SSH banner is shown
at the same point: after the host key is accepted and before the
password is asked. The listener's goroutine cannot translate it, so the
system loop must hand the listener a copy. SYS$WELCOME and the last-login
lines are already written by the session's DCL (Phase 144, Decision 3).

## A.7 Closing a connection

- **Logout and STOP/ID** both reach `completeInteractive`, which closes a
  driven line after its output queue drains (`closeLine`). An SSH line
  only has to close its channel and its connection there.
- **A hang-up** (the line's `HangUp`) deletes the process tree with
  SS$_HANGUP (`hangup.go`). A lost connection, a failed keep-alive, and
  an idle timeout can all become a hang-up.
- **Keep-alives and idle timeouts** do not exist. `vax.multiuser.idle` is
  validated and documented (Phase 145, Decision 5), and nothing reads it.
- **Shutdown** (`shutdown.go`) notifies and deletes the sessions, but has
  no listener to stop. A connection that arrives during the shutdown
  would reach a login request that the loop no longer serves.

## A.8 The terminal's details

- **The size.** `Terminal.lineSize` reads `Line.Size` whenever the
  characteristics are looked at, so a window change needs only to update
  what the line reports.
- **The type.** `Terminal.Type` is the line's, and nothing reads it: a
  unit's record is a VT100 whatever the client sends. The client's TERM
  matters only for a host program (D.10).
- **No pty.** Nothing lets a line say that it has no echo. A line from
  `ssh -T host < script` sends LF at the end of each line, which the
  driver does not treat as a terminator (VMS's terminator is CR).

## A.9 EDIT and the host's pseudo-terminal

- `dclcmd.Edit` refuses EDIT on a remote terminal with
  `%VAX-E-NOTREMOTE`, before the host gate (`hostCommandPrivilege`), which
  a multiuser system forces to SYSPRV.
- A command runs a host program through `Context.LendTerminal`, which
  `Interpreter.TerminalLender` supplies at the console only. At the
  multiuser console it is `hostKeyLine`'s lender, which pauses the key
  pump and gives the host terminal back its own modes while the program
  runs.
- **The spike's risk is small.** `cmd/govax`'s tests already open a
  pseudo-terminal without cgo on both systems (`pty_darwin_test.go`:
  `/dev/ptmx`, `TIOCPTYGRANT`, `TIOCPTYUNLK`, `TIOCPTYGNAME`;
  `pty_linux_test.go`). Starting the editor with the pseudo-terminal as
  its controlling terminal is `os/exec` with `Setsid`, `Setctty`, and
  `Ctty`.
- **The wait already exists.** Phase 146's offload (`Context.Offload`)
  runs work on a goroutine while the process waits in the scheduler, and
  abandons it when the process is deleted. The relay is such work.
- **The console still stops the machine** for EDIT and a SPAWN/HOST that
  waits (Phase 146, Decision 9, left for this phase).
- **Windows.** govax builds there (`terminal_windows.go`). Its
  pseudo-console is a different mechanism (Phase 141, Decision 11).

## A.10 A headless system

`checkMultiuser` refuses `--multiuser` when standard input is not a
terminal, and `runMultiuser` assumes a console session. The operator is
the console session (Phase 146, Decision 8), so a system without one has
no operator.

## A.11 The import rule

No test checks that `internal/rms` is ods2's only importer. The check for
the `ssh` package (requirement 8) is the first of its kind.

# Part B — Decisions

Proposed; each is the author's to change. "D.n" names decision n.
"Unconfirmed" marks a rule that no manual or probe settles; each becomes
an entry in DEVIATIONS.md when its subtask lands. "govax's choice" marks
a rule that VMS has no counterpart for.

1. **The package** (requirement 1; A.2, A.11). `internal/sshline` is the
   only importer of `golang.org/x/crypto/ssh`. It knows nothing of the
   machine. A `Server` is given a listener and four things: the host key,
   the limits, a function that checks a username and password
   (`Authenticate`), and a function that logs a line in (`Login`).
   cmd/govax supplies them. So the package's protocol tests run without a
   machine, and its integration tests (D.12) with one. The import check
   is a test in `sshline` that reads the imports of every `.go` file in
   the module (`go/parser`, imports only) and fails on another importer.
   The same test checks ods2's rule for `internal/rms`. *(Dropped in
   subtask 2: the rule is not true. `dclcmd`, `anl`, `librtl`, and
   `tools/odscheck` import ods2 too.)*

2. **Channels and requests** (requirement 1).

   - One `session` channel a connection. A second one, and every other
     channel type (`direct-tcpip`, `x11`, `forwarded-tcpip`), is
     refused. Global requests are refused.
   - On the session: `pty-req` is accepted once, before `shell` (the
     terminal type, columns, and rows; the modes are ignored);
     `window-change` is accepted at any time; `shell` is accepted once,
     and starts the login (D.7). `exec`, `subsystem`, `env`, `x11-req`,
     `auth-agent-req@openssh.com`, `signal`, and `break` are refused.
   - `ServerVersion` is `SSH-2.0-govax`, with no build number in it.
   - From the connection's accept to `shell`, 60 seconds are allowed;
     then the connection closes (govax's choice; OpenSSH allows 120).
   - At most 10 connections may be between accept and login at once, and
     3 from one address; more are closed at accept (govax's choice;
     OpenSSH's MaxStartups is 10).

3. **The host key** (requirement 2). The file is `vax.multiuser.hostkey`,
   by default `~/.govax/ssh_host_ed25519_key`. If it does not exist,
   govax makes an Ed25519 key and writes it in OpenSSH's format
   (`MarshalPrivateKey`), mode 0600, in a directory of mode 0700, with
   its public key beside it (`.pub`, mode 0644). A key of another type
   that the package can parse is accepted, so that an existing key may be
   used. On Unix, govax refuses to start when the file can be read or
   written by the group or others, with a message that names the file and
   `chmod 600`, as sshd refuses. A key with a passphrase is refused. When
   the listener starts, the console (or standard output, D.9) shows:

   ```
   %GOVAX-I-LISTENING, listening for SSH logins at 127.0.0.1:2222
   -GOVAX-I-HOSTKEY, host key SHA256:...
   ```

   so that the operator can give users the fingerprint to compare.

4. **Authentication** (requirement 3; A.1, A.3, A.5).

   - Password and keyboard-interactive (one `Password:` prompt, with
     echo off) are the only methods. `MaxAuthTries` is LGI_RETRY_LIM, 3.
   - The username is trimmed and uppercased.
   - The check runs on the connection's goroutine: `uaf.Load` of the
     System's authorization file (no lock; A.1), `LoginRecord`'s checks,
     then `uaf.CheckPassword`. Refused: an unknown account, DISUSER, a CLI
     that is not DCL, no password, and AUTOLOGIN (from AUTHORIZE's
     description; unconfirmed by a run). PWD_EXPIRED is not enforced, as
     at the console (A.5).
   - Every refusal gets the same reply, with no hint of the reason. An
     unknown username is checked against a fixed hash, so that it costs
     the same time as a known one.
   - One Argon2id check runs at a time, across the server.
   - A failed try waits 2 seconds before its reply (govax's choice).

5. **Break-in detection and evasion** (requirement 3; A.4), VMS's rules
   as the guide describes them, with one addition:

   - **The source** is the client's address and the username, as VMS
     counts a remote node and a remote username. Failures for unknown
     usernames from one address are counted together, as one source.
     VMS only raises an alarm for those; govax counts them toward
     evasion too, because a network listener receives username sprays
     (govax's choice).
   - **The count and its expiry**: LGI_BRK_TMO from the first failure,
     extended by LGI_BRK_TMO for each further one. A source whose count
     exceeds LGI_BRK_LIM is refused for LGI_HID_TIM times a random number
     from 1 to 1.5. While it is refused, its tries get the usual reply
     after the usual delay, and no Argon2id check is made. A success does
     not reset the count.
   - **The parameters** are configuration keys, each validated and under
     HELP CONFIGURATION KEYS, and reported by F$GETSYI:
     `vax.sysgen.lgi_brk_lim` (5), `vax.sysgen.lgi_brk_tmo` (300
     seconds), `vax.sysgen.lgi_hid_tim` (300 seconds; VMS's default is
     unconfirmed), and `vax.sysgen.lgi_retry_lim` (3).
   - The database lives in memory and is lost at shutdown. LGI_BRK_TERM,
     LGI_BRK_DISUSER, security alarms, and SHOW INTRUSION are future
     work. *(Security alarms resolved in Phase 150; LGI_BRK_DISUSER and
     SHOW INTRUSION in Phase 184.)*

6. **The banner** (open question 3; A.6). SYS$ANNOUNCE's text is the SSH
   banner (`BannerCallback`), shown where VMS shows it, before the
   password is asked. The system loop keeps a copy for the listener: it
   looks at the translation at most once a second, and when the
   translation changes, it takes the text (reading the file through RMS
   for the `@file` form). With no SYS$ANNOUNCE there is no banner. The
   welcome and the last-login lines are unchanged.

7. **Connection to login** (requirement 4; A.1, A.8).

   - After `shell`, the connection's goroutine posts a login request
     (the line and the username) with `System.PostLogin`, which is safe
     from any goroutine and raises the wake-up. The system loop serves
     requests when it polls for events: `BeginLogin`, then
     `StartInteractive(line, login, JobRemote)`. The answer goes back on
     a channel.
   - **A refusal** (open question 2): the message
     (`%LOGIN-F-EXQUOTA, maximum number of users exceeded - try again
     later`, USEREXC, ACNTEXC, or `%SYSTEM-F-NOSLOT`) is written to the
     session, the exit status is 1, and the connection closes. This
     comes after authentication, as LOGINOUT checks the limits after the
     password. During a shutdown a request is refused with
     `%GOVAX-I-SHUTDOWN, the system is shutting down`.
   - **The line** is sshline's: a `KeyLine` whose keys come from the
     channel. `Size` is the pty's, updated by `window-change`, which
     also raises the wake-up. `Type` is the pty's TERM; the unit stays a
     VT100 (A.8), and TERM is passed to a host editor (D.10).
   - **No pty**: the terminal has no echo (TT$M_NOECHO from the start,
     through a new optional `Line` method that `startSession` reads), and
     each LF that the line receives, or CR LF, becomes one CR. This is how
     `ssh -T host < script` works.

8. **Closing** (requirement 5; Decisions 13 and 14; A.7).

   - **Logout and STOP/ID**: `closeLine` sends `exit-status` 0 and closes
     the channel and the connection, after the output has gone.
   - **A lost connection**: the line hangs up, and the process tree is
     deleted with SS$_HANGUP, as today.
   - **Keep-alives**: once logged in, `keepalive@openssh.com` every 30
     seconds. After 3 go unanswered, the line hangs up (govax's choice,
     OpenSSH's ClientAliveInterval and ClientAliveCountMax).
   - **Idle**: a session is idle only while a read waits at its terminal
     (`Terminal.ReadArmed`: DCL's prompt, or a program's read) and no key
     has come. A running program, computing or writing output, is never
     idle, however long it runs, and stops the idle clock (the review,
     question 2). After `vax.multiuser.idle` minutes of idleness, the
     terminal writes `%GOVAX-W-IDLE, no input for n minutes; the
     connection is closed` and its line hangs up. The rule needs the
     Terminal's state, so the System checks it when it looks at its
     terminals, not sshline. The console is never closed for being idle.
     VMS has no counterpart (govax's choice).
   - **Shutdown**: the listener is closed first, and connections not yet
     logged in are closed. The order of Phase 145's Decision 7 follows.

9. **A headless system** (open question 5; A.10). `--headless`, with
   `--multiuser` and a port other than 0, starts a system with no console
   session. Standard input is not read. No password is asked: no one
   logs in at the console. Boot messages, the listening lines, and the
   listener's events (logins, logouts, refusals, the start of an evasion),
   each with a time stamp, go to standard output. SIGTERM, SIGHUP, and
   SIGINT shut the system down as Decision 13 does, without questions.
   Without `--headless`, standard input that is not a terminal is still
   refused, and the message names `--headless`, so that a redirected
   input never starts a server by accident. The operator's commands
   (Phase 146, Decision 8) are no one's on a headless system until
   Phase 150. In a system with a console, the listener's events are not
   shown in this phase: the operator's terminal is not interrupted, and
   Phase 150's operator messages are their place.

10. **EDIT on a remote terminal** (requirement 6; Decision 11; open
    question 4; A.9).

    - **`internal/hostpty`**, a leaf package: open a pseudo-terminal,
      start a command on it as its controlling terminal, and set its
      size. It supports macOS and Linux. On other systems it reports that
      pseudo-terminals are not supported. The tests' `openPTY` moves
      there.
    - **The relay** belongs to the line. sshline's line has a method that
      runs a host program on a pseudo-terminal. While the program runs,
      the channel's keys go to the program, not the Terminal; the
      program's output goes to the channel; a window change sets the
      pseudo-terminal's size; TERM is the client's. When the program
      ends, the keys go back to the Terminal. If the line hangs up or the
      process is deleted, the program's process group receives SIGHUP,
      and SIGKILL 2 seconds later.
    - **The wait**: EDIT runs the editor through `Context.Offload`, so the
      process waits in the scheduler while the others run, and deletion
      abandons the work and ends the editor.
    - **The gate**: `TerminalLender` returns the session's lender when its
      line can run a host program. On a remote terminal, EDIT needs
      SYSPRV (the forced host gate) and such a line; otherwise it is
      refused with `%VAX-E-NOTREMOTE`, as today. On Windows it is always
      refused there, and USERS-GUIDE.md says so; ConPTY stays future
      work. SPAWN/HOST stays refused on a remote terminal.
    - **The console**: EDIT and a SPAWN/HOST that waits run offloaded
      too, so the machine runs while the operator edits (Phase 146,
      Decision 9's leftover).
    - The spike comes first, as planned: `vi` through `hostpty` on both
      systems. If the relay proves too difficult, EDIT stays refused on
      remote terminals and the progress log says why.

11. **Security** (requirement 7). Subtask 10 reviews, and records here:
    the listener (pre-login limits, deadlines, the package's algorithm
    defaults, refused requests); the host key and the authorization
    file's handling; and what an unprivileged remote account can reach:
    host files, SPAWN/HOST, EDIT, the operator's commands, DEBUG (off
    until Phase 149), MOUNT of a host container file, privileged images
    and $CMKRNL, F$CONFIG and SHOW CONFIGURATION, and resources (MAXJOBS,
    PRCLM, the page file, CPU). Each gap is fixed in the subtask or
    logged, by the program's rules.

12. **Tests** (requirement 8; subtasks 2 to 9). sshline's own tests open
    sockets, on a port the system picks, under `-race`, with the
    package's own client:

    - **Protocol**, with fake `Authenticate` and `Login`: the refused
      channels and requests; the deadline; the caps.
    - **Authentication and evasion**, with a fake clock: three tries;
      the delay; the same reply for every refusal; an unknown username's
      cost; the break-in counts, expiry, and evasion.
    - **Integration**, with a `multitest` system in system mode: a login
      and its welcome; a wrong password; a full system (EXQUOTA); a
      hang-up in the middle of a command; two users at once; STOP/ID
      closing a connection; the idle timeout and keep-alives with a short
      interval; a shutdown with users logged in; no pty.
    - **The import check.**

## Answers to the open questions

1. **Break-in values.** VMS's model and defaults: 5 failures, a window
   of 300 seconds that grows with each failure, and evasion for 300
   seconds times 1 to 1.5. Each is a `vax.sysgen.*` key. LGI_HID_TIM's
   default is unconfirmed. Unknown usernames count per address, which is
   govax's addition (D.5).
2. **A refused login** is refused after authentication, in the session,
   with LOGINOUT's message, and then the connection closes (D.7).
3. **SYS$ANNOUNCE** is the SSH banner, before the password (D.6).
4. **Windows**: EDIT on a remote terminal is refused with
   `%VAX-E-NOTREMOTE`, as today, and USERS-GUIDE.md says so (D.10).
5. **A headless system** needs `--headless`, logs to standard output,
   and ends on a signal (D.9).

## Questions for the review

Answered at the review (2026-12-06); see "The review" below.

1. **Break-in evasion** (D.5): VMS's defaults, and counting unknown
   usernames per address toward evasion. Agreed?
2. **The idle timeout** (D.8): keys only, so that a long program with
   output but no typing is still closed. Or should output count as
   activity?
3. **`--headless`** (D.9): an explicit option, rather than starting
   headless whenever standard input is not a terminal. Agreed, and is the
   name right?
4. **The listener's events at the console** (D.9): not shown in this
   phase, to leave the operator's typing alone until Phase 150. Or should
   an evasion's start be written to the console now?
5. **The console's EDIT and SPAWN/HOST** (D.10): offloaded in this
   phase, since the remote EDIT needs the same mechanism?
6. **AUTOLOGIN accounts** (D.4): refused over SSH?

## The review (2026-12-06)

The author's answers:

1. **Break-in evasion**: VMS's defaults, and unknown usernames counted
   per address toward evasion, as proposed (D.5).
2. **The idle timeout**: a long-running program must not count toward
   it. Changed: the idle clock runs only while a read waits at the
   terminal with no key typed (D.8).
3. **`--headless`**: agreed, and the name kept (D.9).
4. **The listener's events at the console**: left until Phase 150
   (D.9).
5. **The console's EDIT and SPAWN/HOST**: offloaded in this phase
   (D.10).
6. **AUTOLOGIN accounts**: refused over SSH, at least for now (D.4).

## The security review (2026-12-06)

Subtask 10, D.11's list. Read from the code and probed: an account with
no privileges (BOB) logged in over SSH typed each command, and
`TestSSHUnprivileged` (sshline) keeps the probe. Two gaps were fixed,
and the rest are logged or left to the author.

**The listener.**

- Before login: 60 seconds to authenticate, 10 connections pending, 3
  from one address, 3 tries a connection; break-in evasion (D.5).
  Tested (subtasks 2 and 4).
- Passwords: Argon2id, one check at a time (64 MiB each), the same
  reply and a 2-second delay for every refusal, and a decoy hash for an
  unknown or refused account, so neither the reply nor the time tells
  which accounts exist.
- Requests: one session a connection; `pty-req`, `window-change`, and
  `shell` only; every other request and channel type is refused.
  `TestRefusedRequests` tries `exec`, `subsystem`, `env`, `tcpip-forward`,
  `direct-tcpip`, and a second session.
- **Fixed: the algorithms.** The package's defaults offered two it
  calls insecure: the `diffie-hellman-group14-sha1` key exchange and the
  `hmac-sha1-96` MAC. The server now offers `ssh.SupportedAlgorithms()`'s
  key exchanges, ciphers, and MACs (ML-KEM and Curve25519 first;
  AES-GCM, ChaCha20-Poly1305, AES-CTR; SHA-2 MACs and `hmac-sha1`).
  `TestNoInsecureAlgorithms` dials with each insecure set and is refused.
- The identification is `SSH-2.0-govax`, with no version. The banner is
  SYS$ANNOUNCE from the system table in executive mode only.

**The host key and the authorization file.** The key is Ed25519, made
with `O_EXCL` at mode 0600 in a 0700 directory, and refused if its
group or others may use it; its fingerprint is shown at every start.
The authorization file is 0600 in a 0700 directory, written by an
atomic rename, and read afresh for each try.

**What an unprivileged remote account reaches.** Refused, as the probe
shows:

- host files, by any name, before and after a SET PROCESS/PRIVILEGES
  that isn't authorized (NOTALLPRIV); a host default directory;
- SPAWN/HOST (NOTREMOTE), EDIT (NOPRIV; with SYSPRV it runs: Decision
  10), MOUNT of a container, and INITIALIZE/CONTAINER;
- the operator's commands (PRINT and SET EDITOR probed, NOTOPER; SET
  DEBUG and SET RADIX are in the same table); DEBUG, RUN/DEBUG, ASM
  (NOTMULTI);
- kernel mode: the user's own image calling $CMKRNL gets NOPRIV, and
  INSTALL needs CMKRNL;
- other users: their directories (protection), STOP/ID of their
  processes (NOPRIV), AUTHORIZE (the file's protection: NAOFIL).

**Fixed: the console's terminal lent to a batch job.** A DCL with no
terminal, a batch job's, counted as being at the console, so on a
multiuser system its SPAWN/HOST or EDIT ran on the operator's host
terminal, taking its keys and screen. It took SYSPRV, but SYSPRV is
not the console. `TerminalLender` now lends no terminal to a DCL with
none on a multiuser system, and SPAWN/HOST asks `TerminalLender` rather
than taking the console's lender itself. The program runs with the
job's log as its output and no input. `TestBatchJobLendsNoTerminal`
(multitest) fails without the fix.

**SYSPRV over SSH is a host shell.** EDIT's editor is a host program,
and editors have shell escapes (vi's `:!sh`). An account allowed EDIT
over SSH can therefore run any host command as the user govax runs as.
That is what the host gate already means (SYSPRV is host access, as at
the console), but the user's guide must say so plainly (subtask 11).

**Resources.**

- Bounded by the quotas the account has: PRCLM (subprocesses, 1 by
  default), the page file quota (32,768 pages a process), CPU time if
  the account has a limit.
- MAXJOBS is 0 (unlimited) for a new account, as on VMS, so one account
  can take every unit up to `vax.multiuser.maxusers`. The operator's
  remedy is AUTHORIZE's /MAXJOBS (subtask 11 documents it).
- **Logged:** govax has no disk quotas, so a user can fill a volume
  others write to (DEVIATIONS.md).

**Left to the author.** F$CONFIG reads any configuration key in any
session (Phase 146 kept it available to everyone, as a display). Over
SSH that shows a remote user the host's paths (the system volume, the
authorization file, the host key, the editor) and anything else the
host user put in govax's profile. None of govax's own keys is a
secret. The question is in "Where things stand".

Also seen, and accepted: SHOW SYSTEM and SHOW PROCESS name the node
after the host's own name, which a user who connected to it knows.

## Subtasks

Rewritten by the survey (2026-12-06) and confirmed by the review
(2026-12-06). "D.n" is
Part B's decision n. Each is one commit, tested, with the docs it
touches.

1. **Survey.** Read what Phases 144 to 146 left and the `ssh` package's
   server API. Settle the open questions. Rewrite the requirements as
   decisions. The author reviews the result. (done 2026-12-06)
2. **`internal/sshline`, the server** (D.1, D.2). The `Server`, its
   channels and requests, the deadline and the caps, and the import
   check. Tests with fake `Authenticate` and `Login`. (done 2026-12-06)
3. **The host key** (D.3). Made on first use, its mode checked, the
   fingerprint shown. (done 2026-12-06)
4. **Authentication and break-in evasion** (D.4, D.5). The two methods,
   the account checks, the fixed hash, one check at a time, the delay;
   the break-in database; the `vax.sysgen.lgi_*` keys, their HELP, and
   F$GETSYI. (done 2026-12-06)
5. **Connection to login** (D.6, D.7). `System.PostLogin` served by the
   system loop; the refusals; the line, its size, window changes, and no
   pty; the SYS$ANNOUNCE banner; cmd/govax starting the listener with
   `--multiuser`'s address and the listening lines. (done 2026-12-06)
6. **Closing** (D.8). Exit status, keep-alives, the idle timeout, and the
   listener in the shutdown. (done 2026-12-06)
7. **A headless system** (D.9). `--headless`, its log, and its signals.
   (done 2026-12-06)
8. **Integration tests over the loopback** (D.12), under `-race`, each
   case listed there, the idle timeout's among them: a long command is
   not closed, a prompt left alone is. (done 2026-12-06)
9. **EDIT on a remote terminal** (D.10). First the spike: `hostpty`, and
   `vi` run through it on macOS and Linux. Then the relay, the offload,
   the gate, and the console's EDIT and SPAWN/HOST offloaded. If the spike
   or the relay proves too difficult, EDIT stays refused on remote
   terminals, and the progress log says why. (done 2026-12-06)
10. **The security review** (D.11), recorded in this doc. (done
    2026-12-06)
11. **Documents.** USERS-GUIDE.md: running a multiuser system, headless
    too; adding users with AUTHORIZE; connecting with an SSH client and
    checking the host key's fingerprint; break-in evasion and the limits;
    EDIT on a remote terminal. VAX-VMS-INTERNALS.md: connections as
    lines, and break-in evasion. HELP. Each follows
    `docs/planning/STYLE-GUIDE.md`. (done 2026-12-06)

## Hands-on checks by the author

The author offered (2026-12-05) to test as an end user what automated
tests cannot confirm. When a subtask below reaches one of these, it is
tested as far as code can test it, the author receives a short checklist
(what to run, what to look for), and the result is recorded in the
progress log. A behavior is not marked verified until the author reports
it.

- Logging in with real SSH clients (OpenSSH on macOS and Linux, PuTTY or Windows OpenSSH): the host key prompt, a wrong password, the welcome, and a window resize.
- EDIT through the pseudo-terminal for an account with SYSPRV: the editor's display, resizing, and the return to DCL.
- The same on Linux, where the tests ran only as cross-compiles (hostpty's Linux half is untested here).
- EDIT and a SPAWN/HOST that waits at the console, multiuser and single-user, now offloaded: the editor's display and keys as before, and another session's command answered meanwhile.
- Two or more people logged in at once from different machines, if the author can arrange it.
- A headless system (D.9) started in the background, its log, and its end on a signal.

## Out of scope

- TELNET, public-key logins, and disconnected terminals (Phase 141,
  Future work).
- An editor written in Go.

## Where things stand

All eleven subtasks are done (2026-12-06). Open:

- The author's hands-on checks ("Hands-on checks by the author"):
  reported 2026-12-06, "most everything worked perfectly"; the three
  findings and LOGOUT/SHUTDOWN are done (progress log). Linux, and two
  clients at once, reported the same day: they worked. Nothing is left
  to check.

From the security review, F$CONFIG: answered 2026-12-06, the site
decides with vax.sysprv.fconfig (progress log).

Found, for later: a run that ends on a forced exit (a second signal)
leaves its volumes' bitmaps unwritten, as any crash does; a volume
damaged that way needs a repair that govax doesn't have yet (tools/
odscheck finds the damage). *(Resolved 2026-12-06: CLAUDE.md and
VAX-VMS-INTERNALS.md said `internal/rms` was ods2's only importer; they
now say it is the only one that reads or writes a volume, the others
importing leaf types.)*

## Progress log

- **2026-12-05** — Planned from Phase 141's entry for this phase, at the
  author's request, with subtask 1 a survey that brings the plan up to
  date and settles its requirements. The import check (requirement 8)
  was added to make Decision 1's rule testable.
- **2026-12-05** — "Hands-on checks by the author" added: what the
  author, who offered to test as an end user, is to confirm where
  automated tests cannot.
- **2026-12-06** — Subtask 1, the survey, drafted (Parts A and B). The
  machine side is ready: a driven `KeyLine` like the console's
  `hostKeyLine`, `StartInteractive`, and `completeInteractive` closing the
  line. Missing: a way for a connection's goroutine to ask the system
  loop for a login (D.7's `PostLogin`), since `BeginLogin` and
  `System.Authorization` are the machine's; the password check reads the
  file itself, safely, because saves are atomic renames (A.1). One
  Argon2id check takes about 25 ms and 64 MiB here (A.3). Break-in
  evasion follows the *Guide to System Security*'s LGI_ rules (A.4, D.5).
  EDIT's pseudo-terminal is low risk: the tests already open one without
  cgo on macOS and Linux, and Phase 146's offload supplies the wait (A.9).
  A headless system needs an explicit `--headless` (D.9). The plan's
  requirements and open questions are replaced by Part B and its answers;
  the subtasks are rewritten (eleven, with headless and the integration
  tests their own).
- **2026-12-06** — Reviewed. The author agreed to the proposals for
  questions 1 and 3 to 6, and changed question 2: a long-running program
  must not count toward the idle timeout. D.8 now runs the idle clock only
  while a read waits at the terminal with no key typed, which the System
  checks, not sshline. "The review" added. Subtask 1 is done.
- **2026-12-06** — Subtask 2 done. `internal/sshline`: `Server` (`New`,
  `Serve`, `Close`, which stops the listener and closes the connections
  not yet logged in, and `Wait`) and `Line`, a `KeyLine` whose keys come
  from the session channel. One session a connection; `pty-req` before
  `shell`, `window-change` at any time; everything else refused, global
  requests and other channel types included. A session closed before
  `shell` leaves the connection free to open another within its grace.
  The client's EOF is not a hang-up, so a script's commands still run
  (`ssh -T host < script`); the connection's end is. A script's LF, and
  CR LF, become one CR. govax's hang-up sends `exit-status` (0, or 1 for
  a refused login, whose text is written first). The limits before login
  (60 s grace, 10 pending, 3 an address) close a connection at accept.
  `TestOnlyImporter` walks the module's files; the ods2 half of D.1's
  check was dropped (the rule isn't true; "Where things stand"). Tests
  over the loopback with the package's own client, under `-race`.
- **2026-12-06** — Subtask 3 done. `sshline.LoadHostKey(path)` reads the
  key, or makes an Ed25519 key in OpenSSH's format (mode 0600, its
  directory 0700 if new, with `.pub` beside it, 0644, the comment
  `govax host key`). It returns the signer and the SHA-256 fingerprint.
  It refuses a key file its group or others may read or write (not
  checked on Windows), a key with a passphrase, and a file that is not a
  key. Other key types that the package parses (ECDSA, RSA) are accepted.
  The listening lines that show the fingerprint come with the listener's
  start in subtask 5.
- **2026-12-06** — Subtask 4 done. `corevms.CheckRemoteLogin(f, username,
  password)` is LOGINOUT's check on a copy of the authorization file,
  with no password and AUTOLOGIN (new `uaf.FlagAUTOLOGIN`) refused; its
  verdict tells a wrong password from an unknown username from a refused
  account, for break-in counting. Every path costs one Argon2id check:
  unknown and refused accounts are checked against a decoy hash, so the
  time does not reveal which accounts exist or are disabled. sshline's
  `Config.Authenticate` now returns that verdict (`AuthResult`);
  `Server.check` refuses a source in evasion without a check, runs one
  check at a time, counts failures, and waits `FailureDelay` (2 s) before
  any refusal. Keyboard-interactive asks one `Password: ` question, echo
  off. The break-in database (`breakin.go`) follows the guide; its tests
  replay the guide's example on a fake clock. An unknown-username
  source's evasion refuses the whole address (D.5's intent: refusing only
  unknown usernames would refuse nothing). The LGI_ parameters are
  `corevms.Sysgen` fields with `vax.sysgen.lgi_*` keys (positive
  integers), HELP CONFIGURATION KEYS, and F$GETSYI items; cmd/govax hands
  them to the listener in subtask 5. The host key's file accesses are
  named in `hostAccessReasons`. DEVIATIONS.md has the phase's entry.
- **2026-12-06** — Subtask 5 done. `System.PostLogin(line, username)`
  (`corevms/postlogin.go`) queues a login from any goroutine and waits;
  `pollEvents` serves the queue (`serviceLogins`, an atomic flag keeping
  the empty case lock-free), as it already starts batch jobs: refused
  during a shutdown, else `BeginLogin` and `StartInteractive(...,
  JobRemote)`, a refusal returned as a `*LoginRefusal` with the message's
  `%`. `CloseLogins` refuses what waits and what comes after, so no
  connection waits forever. A line with `Echo() false` (an SSH session
  without a pty) gets TT$M_NOECHO at login. A line that reports a window
  change (`TakeResize`) has its unit's size refreshed when the System
  polls its events (`serviceResizes`), since a session at its prompt has
  its read armed already, and refreshes only at the next read.
  SYS$ANNOUNCE: the system loop (`dclshell/announce.go`) translates it in
  the system table, in executive mode, at most once a second (a user's
  own SYS$ANNOUNCE is not the banner), reads the `@file` form as process 1
  when the value changes, and keeps the text in the System
  (`SetAnnouncement`, `Announcement`) for `sshline.Config.Banner`.
  cmd/govax (`listener.go`) loads the host key, listens at `--multiuser`'s
  address or `vax.multiuser.address` (default `127.0.0.1`), writes
  `%GOVAX-I-HOSTKEYMADE` (the first time), `%GOVAX-I-LISTENING`, and
  `-GOVAX-I-HOSTKEY` before the terminal goes raw, checks passwords
  against the authorization file read at each try, hands the LGI_
  parameters to the server, and at shutdown closes the listener and the
  logins before the sessions are ended. `multitest.RunUntil` runs the
  system loop until a condition, for clients on their own goroutines.
  Tests: PostLogin's login, refusals, CloseLogins, and no echo
  (multitest); a real SSH login, command, and LOGOUT, the banner, and the
  window's size and its change (sshline, against a multitest system with
  a console session); the authenticator and the listen address; and an
  end-to-end run at a pseudo-terminal that listens, answers as an SSH
  server, and stops listening at shutdown (cmd/govax). USERS-GUIDE.md's
  paragraph on `PORT` no longer says nothing listens.
- **2026-12-06** — Subtask 6 done. Exit status and the listener's place in
  the shutdown came with subtasks 2 and 5. Keep-alives: once logged in,
  `Server.keepAlive` sends `keepalive@openssh.com` every
  `KeepAliveInterval` (30 s), one at a time, and takes the connection as
  lost after `KeepAliveMax` (3) intervals unanswered; the test freezes a
  TCP proxy between client and server. The idle timeout
  (`corevms/idlelogout.go`): the driver notes when the last key came; the
  System, at most every 100 ms when it polls its events, starts a
  terminal's idle clock when it first sees a read armed, stops it when
  none is, and after the limit (from the later of the clock's start and
  the last key) writes `%GOVAX-W-IDLE, no input for n minutes; the
  connection is closed` and closes the line after its output drains, a
  hang-up that deletes the session. The console is never closed. Host
  time, not the machine's. cmd/govax reads `vax.multiuser.idle`
  (`SetIdleLimit`); its HELP and USERS-GUIDE.md entries say what idle
  means. `multitest.RunUntil` now types the Lines' scripts, and
  `Line.Feed` types at once. Tests: a session at its prompt closed while
  another runs a longer WAIT untouched, then closed at its prompt, the
  console never; keys typed more often than the limit keep a session.
- **2026-12-06** — Subtask 7 done. `--headless` (cmd/govax `headless.go`)
  needs `--multiuser` and a port other than 0; without it, standard
  input that isn't a terminal is still refused, and the message now names
  `--headless`. No login is asked for. `runHeadless` starts the listener
  with `sshline.Config.Event` writing to standard output, each line after
  the time (`_6-DEC-2026 09:47:07`, VMS's absolute time to the second),
  catches SIGINT as well as SIGTERM and SIGHUP (`catchShutdownSignals`
  takes extra signals), runs the system loop until a shutdown is
  requested, and shuts down with no operator: the listener and the logins
  closed, `ShutDown(nil)`, whose console messages go to process 1's
  output, the log. sshline's events: a login, its refusal and why, a
  connection's end (not after a refusal, which said so), a failed
  password with why when the user is unknown or the account refused, and
  evasion's start. In a system with a console, `Event` is nil (D.9).
  **A scheduler bug found and fixed**: with process 1 parked and no other
  process, a reschedule that found no one cleared the scheduler's
  request, and the next `Schedule` took the "nothing asked" path and left
  process 1 on the CPU, which the system loop reports as a failure
  ("chose process 1, which is parked"). A console session hid it. Now
  `Schedule` chooses whenever there is no current process, asked or not.
  An idle headless system costs the host nothing (0.06 s of CPU in 6 s).
  `TestOnlyImporter` now skips test files: a test that is an SSH client
  tests govax from outside. Tests: `TestHeadless` (no terminal; the
  listening lines and the log; the identification; a wrong password
  logged; SIGTERM, status 0, "the system is down") and
  `TestHeadlessNeedsPort`, plus checkMultiuser's cases. USERS-GUIDE.md:
  `--headless` in the options table, "A system with no console", and the
  refusals.
- **2026-12-06** — Subtask 8 done. `internal/sshline/integration_test.go`:
  real clients over the loopback, logged in to a multitest system (the
  harness keeps the console's Line, for the shutdown's operator). A wrong
  password and an unknown user refused before any session, then a login;
  a full system (`Limit: 1`; the console's session isn't counted, as
  `vax.multiuser.maxusers` says) writing `%LOGIN-F-EXQUOTA` and exit
  status 1; a connection closed during a 30-second WAIT, its session gone
  at once; two users, BOB's command answered while ALICE's waits, neither
  seeing the other's output; STOP/ID from the console, exit status 0;
  keep-alives every 20 ms answered while a prompt sits, then the idle
  timeout closing it; a shutdown with two users, one in a WAIT, each told
  `%GOVAX-I-SHUTDOWN` and ended with status 0, with no login after; no
  pty, a script's LF lines run without echo and LOGOUT's report sent.
  Lines' login and welcome were TestSSHLogin's (subtask 5). Each test is
  isolated in a process of its own; the package passes under `-race`,
  four times over. Nothing in govax needed changing.
- **2026-12-06** — Subtask 9 done. The spike first: `internal/hostpty`
  (a leaf; `Open`, `Start`, `SetSize`, `Wait`, `HangUp`, `Close`) runs
  `vi` on a pseudo-terminal, and keys typed at the master edit and save
  a file (`TestVi`, macOS; the Linux half is cross-compiled and vetted,
  for the author's check). Found on the way: macOS refuses `TIOCSWINSZ`
  at a master whose slave isn't open, so the first size is set at the
  slave; and `os.File.Fd` both races with `Close` and makes the file
  blocking, so that a `Close` no longer ends a `Read`, so every ioctl goes
  through `SyscallConn().Control`. cmd/govax's tests' `openPTY` became
  `hostpty.Open`. The relay (`sshline/relay.go`): `Line.RunHostProgram`
  starts the program on a pseudo-terminal of the window's size, with the
  client's `TERM`; while it runs, the pump writes the keys to the master
  as they came, the master's output goes to the channel, a window change
  sets the size; a hang-up (`hungUp`, a channel closed with `hung`)
  sends the program's group SIGHUP and SIGKILL 2 s later; a program that
  leaves a child holding the terminal still ends the relay (the master
  closed 100 ms after the program's end). The gate: `corevms`'s
  `Terminal.HostProgramRunner` gives a line's runner if it
  `CanRunHostProgram` (a pty, and `hostpty.Supported`), which
  `TerminalLender` returns at a remote terminal; EDIT refuses with
  NOTREMOTE only at a remote terminal with no lender; the host gate
  (SYSPRV) is asked as before. SPAWN/HOST stays refused remotely. The
  wait: `dclcmd.OffloadHostProgram` runs EDIT's editor, and a SPAWN/HOST
  program that waits at the console, as offloaded work, so the machine
  runs the others meanwhile (Phase 146's Decision 9 leftover: the
  console's EDIT and SPAWN/HOST no longer stop the system). A deleted
  process's program is hung up on: `HostCommand` makes the command with
  a context whose `Cancel` sends SIGHUP and kills after 2 s, and a
  watcher cancels it when the baton says the command is gone. For that,
  the offload's baton takes a nil call, which reports at once whether
  the process has been deleted without queuing anything: a watcher's
  call queued after the work had ended would wait forever. The race
  detector caught the watcher's first form, which read `cmd.Process`
  while `Start` set it. Tests: hostpty's start, size, hang-up and kill,
  and `vi`; the relay's keys, output, `TERM`, size and its change, the
  keys' return, hang-up, a leftover child, and no pty; the watcher's
  SIGHUP and kill; over SSH, CAROL (SYSPRV) edits a new file while BOB's
  command is answered, the file saved and typed; BOB (no SYSPRV) refused
  NOPRIV; no pty refused NOTREMOTE; the connection lost mid-edit, the
  session gone, the editor's process gone, nothing saved. The host-access
  audit names `HostCommand`, `hostpty.Start`, and `Open`. HELP EDIT and
  SPAWN, USERS-GUIDE.md, VAX-VMS-INTERNALS.md, and CLAUDE.md updated.
- **2026-12-06** — Subtask 10 done: "The security review (2026-12-06)"
  above. Probed as an unprivileged SSH user (`TestSSHUnprivileged`
  keeps it). Fixed: the server offered the ssh package's default
  algorithms, two of which it calls insecure (now its supported lists;
  `TestNoInsecureAlgorithms`); and a DCL with no terminal, a batch
  job's, was lent the console's host terminal on a multiuser system
  (`TerminalLender` now lends none, and SPAWN/HOST asks it;
  `TestBatchJobLendsNoTerminal`). Logged: no disk quotas (DEVIATIONS.md,
  with EDIT at an SSH terminal). For subtask 11: SYSPRV over SSH is a
  host shell through the editor, and MAXJOBS is the remedy for one
  account taking every unit. For the author: F$CONFIG. Also fixed, found
  by running multitest under `-race`: subtask 5's `postLogin` test
  helper read `s.C.RTL` from its goroutine.
- **2026-12-06** — Subtask 11 done. USERS-GUIDE.md: "Logging in with an
  SSH client" (the host key and its fingerprint, the banner, the session,
  scripts with `ssh -T`, refused logins, lost connections and the idle
  timeout), "Accounts for SSH users" (who can't log in, MAXJOBS),
  "Failed logins and break-in evasion", and "Security of a multiuser
  system"; the LGI_ keys in "System parameters"; AUTOLOGIN in the
  accounts section; the stale "not yet supported" sentence gone. Their
  examples were checked against real OpenSSH 9 on macOS: the
  `(user@host) Password:` prompt (keyboard-interactive first), a script
  under `-T`, `exec request failed` for a command line, the key exchange
  (`mlkem768x25519-sha256`, Ed25519). VAX-VMS-INTERNALS.md: 7.19 "Logins
  over SSH" (the old 7.19 is 7.20, its bullets brought up to date). HELP:
  GOVAX MULTIUSER, and CONFIGURATION's multiuser paragraph. Found and
  fixed on the way:
  - OpenSSH reported each logout as "Connection closed by remote host",
    because the line closed the TCP connection itself right after the
    channel. It now gives the client 2 seconds to close it first, as
    any SSH server does.
  - A window change reached the pseudo-terminal after `Size` reported
    it, and one between `RunHostProgram`'s reading the size and setting
    the relay was lost: `TestRunHostProgram` hung under load. The size
    is now set under the line's lock, and checked again once the relay
    is set.
  - Probing with `timeout` and `pkill` together sent govax two SIGTERMs
    a moment apart: the second forced an exit, and the system volume
    lost its bitmaps (odscheck: files with headers and directory
    entries, marked free). A wrapper that forwards a signal to its
    process group does the same. A repeat within a second of the first
    is now the same request (`catchShutdownSignals`,
    `TestSameSignalTwice`; USERS-GUIDE.md says so).
  Phase 146's doc has its EDIT and console items marked resolved.
- **2026-12-06** — The author's hands-on checks: "most everything worked
  perfectly." Three findings, one request, all done:
  - A terminal's owner. On VMS a terminal belongs to the account logged
    in at it for the session (the owner process and its UIC, shown by
    identifier: `"TOM"`, `[TOM]`), OPA0: too when the console's login is
    another user's, and its owner UIC is [SYSTEM] again when the process
    ends. govax set the owner PID at login but left the UIC SYSTEM's,
    and SHOW DEVICE/FULL named UICs only by octal. The session's start
    now sets the UIC too, the console's end puts SYSTEM's back (a unit's
    is made idle, as before), and SHOW DEVICE/FULL names a UIC by its
    rights identifier.
  - SHOW DEVICE TT showed every TT unit: govax matched the name as a
    prefix without translating it. VMS translates a logical name first,
    so it shows the process's own terminal. govax now does
    (`rms.PhysicalDevice`, as MOUNT does), and, by the DCL Dictionary's
    defaults, a name that ends in a unit number is that device alone
    (DUA1, not DUA10). `TestIdleUnits`'s "SHOW DEVICE TT" was govax's
    own (the probe typed `SHOW DEVICE T`); it is now `SHOW DEVICE TTA`.
  - SUBMIT/NOTIFY from an SSH session told no one: the notice went to
    the job controller's terminal, which a multiuser system's process 1
    has given up. SJC$_NOTIFY broadcasts "to each logged-in terminal of
    the user who submitted the job" (VSI's system services manual), and
    now does: each session logged in as the job's user, none if there
    is none; single-user govax's console as before
    (`TestSubmitNotifyMultiuser`).
  - LOGOUT/SHUTDOWN, the author's request: govax's own qualifier. At a
    multiuser system's console, the shutdown with neither question, the
    console saying "Shutting down VMS and logging out n users." Batch
    jobs executing are ended, as after a Y (my choice: the qualifier
    says the operator knows what follows). Any other session gets
    VAX-E-NOTOPER and stays logged in; in single-user govax it has no
    effect (`TestConsoleLogoutShutdown`, which also checks the owners
    and SHOW DEVICE TT). HELP LOGOUT and USERS-GUIDE.md have it.
- **2026-12-06** — The author agreed to /SHUTDOWN's ending the batch
  jobs without asking, and asked that its line count them: with jobs
  executing it reads "Shutting down VMS, logging out 3 users, and ending
  2 batch jobs." (`shutdownNotice`, `TestConsoleLogoutShutdownJobs`).
- **2026-12-06** — F$CONFIG, the security review's question: the
  author chose a key, the site's decision. `vax.sysprv.fconfig` true
  makes F$CONFIG need SYSPRV (SS$_NOPRIV without it; `ruleFConfig`,
  `ConfigAllowed`); false, the default, leaves it to everyone. It isn't
  forced on in a multiuser system, as host access is. STARTUP.COM's
  F$CONFIG calls run as SYSTEM, which holds SYSPRV, so the key doesn't
  stop them (`TestFConfigNeedsSYSPRV`'s startup case, which fails when
  process 1 lacks SYSPRV). The author also renamed Phase 97's key for a
  common prefix: `vax.host.sysprv` is now `vax.sysprv.host`, with no
  support for the old name (govax has no outside users yet). Code, HELP,
  USERS-GUIDE.md, and VAX-VMS-INTERNALS.md use the new names; the phase
  docs keep the old one as written, Phase 97's with a note.
- **2026-12-06** — At the author's request, `vax.link.library`, the old
  name `vax.library` replaced, is gone: from configKeys, HELP, the
  user's guide, and the two places that still read it as a fallback
  (`dclcmd.HostLibraryDir`, `machine.libraryDir`). No deployment uses
  it.
- **2026-12-06** — The author's Linux checks: govax on Linux as the
  server, with a macOS client and with a Linux client. "All worked
  great": hostpty's Linux half, untested here until now, is confirmed.
- **2026-12-06** — The author's last check: two clients logged in at
  once, from different machines, both working, one of them in EDIT. All
  of "Hands-on checks by the author" is confirmed. CLAUDE.md and
  VAX-VMS-INTERNALS.md corrected on ods2's importers (rms alone touches a
  volume; `dclcmd`, `librtl`, and `anl` import `ondisk.Uic`,
  `volume.ErrDirectoryName`, and `vmstime`; `tools/odscheck` is a module
  of its own).
- **2027-01-01** — The idle timeout warns first, at the author's request:
  one minute before the line closes (half the limit when it is under two
  minutes), the terminal is sent `%GOVAX-W-IDLEWARN, idle session closes in
  1 minute - press any key to keep it`, a broadcast of class URGENT with the
  bell, so that a line partly typed is kept and written again. A key starts
  the clock again, and the next idle time has a warning of its own. A
  terminal that refuses the broadcast is closed without one
  (`corevms/idlelogout.go`; multitest's `TestIdleWarning` and
  `TestIdleWarningRefused`).
