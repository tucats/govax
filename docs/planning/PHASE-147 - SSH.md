# Phase 147 — Multiuser: SSH

**Status:** planned 2026-12-05. Not started.

This phase is part of the multiuser program (Phases 141 and 143–151). The
program's plan, survey, and decisions are in
[Phase 141](PHASE-141%20-%20multiuser.md); this doc refines that plan's
entry for Phase 147 ("Later phases — the subtasks as now seen"). Where the
two differ, this doc wins, and its progress log says why. The program's
"Rules for every commit" (Phase 141, Part C) apply to every subtask here.

Subtask 1 is a survey. It takes the code as it stands when the phase
begins, checks each requirement below against it and against the SSH
package, settles the open questions, and rewrites the requirements and
subtasks as the phase's decisions before any other work starts.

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

## Requirements (proposed; subtask 1 settles them)

1. **The server.** One session channel a connection; `pty-req`,
   `window-change`, and `shell` accepted; every other request refused.
2. **The host key**, created on first use, its file's mode checked.
3. **Authentication and its limits**, as Decision 6 lists them. The
   banner is SYS$ANNOUNCE's text, if it is defined.
4. **Connection to login.** The connection's Line passed to
   `StartInteractive`, with the terminal type and size from the pty
   request and later window changes.
5. **Closing.** Idle timeout, keep-alives, and the connection closed on
   logout, STOP, and shutdown.
6. **EDIT on a remote terminal**, for SYSPRV only, as Decision 11 states,
   after a spike that proves it can be done.
7. **Security.** A review of the listener and of what an unprivileged
   remote account can reach, before the phase closes.
8. **Only `internal/sshline` imports the `ssh` package**, checked by a
   test, as `internal/rms` is the only importer of ods2.

## Subtasks

1. **Survey.** Read what Phases 144 to 146 left and the `ssh` package's
   server API. Settle the open questions. Rewrite the requirements as
   decisions. The author reviews the result.
2. **`internal/sshline`, the server**, with the import check.
3. **The host key.**
4. **Authentication and its limits.**
5. **Connection to login.**
6. **Idle timeout, keep-alives, and closing.**
7. **Tests over the loopback** with the package's own client, under
   `-race`: a login, a wrong password, a full system, a hang-up in the
   middle of a command, two users at once. Only this package's tests
   listen, on a port that the system picks.
8. **EDIT on a remote terminal.** First a spike that opens a
   pseudo-terminal and runs `vi` through it on macOS and Linux. Then the
   relay between the pseudo-terminal and the Line, with the terminal's
   editing set aside and restored, the window size and its changes passed
   on, the process waiting in the scheduler, and the editor ended when
   the connection hangs up or the process is deleted. Without SYSPRV,
   EDIT is refused. If the spike or the relay proves too difficult, EDIT
   is refused on remote terminals, and the progress log says why.
9. **The security review**, recorded in this doc.
10. **Documents.** USERS-GUIDE.md: a section on running a multiuser system,
    adding users with AUTHORIZE, connecting with an SSH client, and the
    limits. VAX-VMS-INTERNALS.md: connections as lines. HELP. Each
    follows `docs/planning/STYLE-GUIDE.md`.

## Open questions for the survey

1. How long is an address refused after repeated failures, and how many
   failures start the refusal? Proposed values are logged as govax's
   choice, unconfirmed against VMS's break-in evasion parameters.
2. Does a refused login (user limit full) close the connection after the
   banner, or after authentication fails with a message?
3. What is shown before the welcome: SYS$ANNOUNCE in the SSH banner, or
   at the start of the session?
4. On Windows, is EDIT on a remote terminal left out (Phase 141, Future
   work), and how is that reported?
5. A headless system (carried forward from Phase 145, D.5 and its
   review): `govax --multiuser port` with standard input that is not a
   terminal, with no console session and ended only by a signal, for a
   server started in the background. Phase 145 refuses it; this phase
   decides how it starts, where its messages go, and how it is
   documented.

## Hands-on checks by the author

The author offered (2026-12-05) to test as an end user what automated
tests cannot confirm. When a subtask below reaches one of these, it is
tested as far as code can test it, the author receives a short checklist
(what to run, what to look for), and the result is recorded in the
progress log. A behavior is not marked verified until the author reports
it.

- Logging in with real SSH clients (OpenSSH on macOS and Linux, PuTTY or Windows OpenSSH): the host key prompt, a wrong password, the welcome, and a window resize.
- EDIT through the pseudo-terminal for an account with SYSPRV: the editor's display, resizing, and the return to DCL.
- Two or more people logged in at once from different machines, if the author can arrange it.

## Out of scope

- TELNET, public-key logins, and disconnected terminals (Phase 141,
  Future work).
- An editor written in Go.

## Where things stand

Not started. Next: subtask 1, the survey.

## Progress log

- **2026-12-05** — Planned from Phase 141's entry for this phase, at the
  author's request, with subtask 1 a survey that brings the plan up to
  date and settles its requirements. The import check (requirement 8)
  was added to make Decision 1's rule testable.
- **2026-12-05** — "Hands-on checks by the author" added: what the
  author, who offered to test as an end user, is to confirm where
  automated tests cannot.
