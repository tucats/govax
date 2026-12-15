# Phase 185 — Logins at the console: OPA0: as a terminal

**Status:** planned 2026-12-15, for the author's review. Not begun.

PLAN.md's candidate phase "A LOGOUT at OPA0 that leaves the system up"
(the author's request at Phase 184's hands-on check, 2026-12-15),
taken up as a phase of its own. This doc is the plan: the survey,
done while planning, the decisions proposed, the questions for the
author's review, the probe, and the subtasks. The review may change any
of it. Where it does, the progress log says why.

## Goal

A multiuser govax's console behaves as a VMS system's console does:

- The operator logs out at OPA0: as at any terminal, and the system
  stays up. OPA0: then waits. A Return starts VMS's login dialog
  (`Username:`, `Password:`), and the next person to log in there may
  be a different user. OPA0: may be logged in and out any number of
  times while the system runs.
- Without `--user`, a multiuser govax logs no one in at boot. As on
  VMS, the operator presses Return at the console and logs in.
  `--user` logs that account in at OPA0: at boot, as now.
- The console stays special in the way VMS's is. A guesser at SSH or
  in a browser can't keep the system manager out: break-in evasion
  never refuses a login at OPA0:. The SYSTEM account may log in there
  even when it is disabled, for example when LGI_BRK_DISUSER disabled
  it after a guesser's tries.
- `vax.console.logout.shutdown` true keeps Phase 184's console, where
  the console's LOGOUT is the system's shutdown. The default (false or
  absent) is the new console.
- A server started in the background, with `nohup` or by a service
  manager, still works. Its console has no terminal.

Single-user govax is unchanged, except for the SYSTEM rule in D.6. The
dialog's bytes at OPA0: are already VMS's: `testdata/web180` was run
entirely at OPA0:. This phase's own probe (`testdata/opa185`) asks
what web180 didn't: what LOGOUT leaves at OPA0:, open accounts,
evasion and DISUSER at the console, and messages arriving at an idle
console.

## The survey (2026-12-15, while planning)

### S.1 The console's life today

`cmd/govax/multiuser.go`'s `runMultiuser`, after boot:

1. Before boot, `checkLogin` (`authorization.go`) refuses an account
   that may not log in (DISUSER among them) with its LOGIN message,
   and govax exits 1. No password is asked: whoever starts govax at
   the host is trusted (the author's rule, 2026-12-06).
   `checkConsoleAccount` refuses a console account that holds neither
   SYSPRV nor SETPRV ("an account that can't shut the system down
   can't start it"). The account is `loginAccount()`: `--user`, else
   `GOVAX_DEFAULT_USER`, else `vax.default.user`, else SYSTEM.
2. Process 1 becomes JOB_CONTROL (`console.BecomeJobController`).
3. The listeners start, with one break-in `Checker` (`newChecker`).
4. The host terminal goes raw as a `hostKeyLine`
   (`hostKeyTerminal`), and `console.StartConsoleSession` logs
   `loginAccount()` in at OPA0: on it. `corevms.StartConsoleSession`
   is `StartInteractive` without the limits, at the console's device.
   It also installs SET DEBUG's writer, `ConsoleMessages`, every time
   it runs.
5. The operator's recall histories are made for `loginAccount()`
   (`historyStoreFor`, with the profile's host history file as a
   fallback or seed).
6. `RunSystem` runs until `sys.ShutdownRequested() ||
   operator.Deleted`. The console session's process going for any
   reason ends the system, including another user's STOP.
7. `ShutDown(operator)` ends the other sessions, then deletes the
   console session last. If a console login was abandoned at an
   expired password's change (Phase 153, Decision 3), govax exits 1.

`--headless` (Phase 147, Decision 9; `headless.go`) runs the same
system with no console session. Standard input isn't read, the boot's
messages, the listeners' events, and OPCOM's console messages
(`sys.ConsoleLog`) go to standard output with the time, and SIGTERM,
SIGHUP, or SIGINT shuts the system down. Without `--headless`,
`checkMultiuser` refuses to start a multiuser system whose standard
input isn't a terminal.

### S.2 What assumes the console session lasts as long as the system

| Where | What it assumes | What changes |
| ----- | --------------- | ------------ |
| `runMultiuser`'s loop condition | the system ends when `operator.Deleted` | ends only at a shutdown request (D.8) |
| `corevms.completeInteractive` | a session's end closes its line (`closeLine`) or hangs it up | the console's line is given back to the console's dialog, not closed (D.3) |
| `corevms.serviceHangUps`, `consoleLine` | the console line's hang-up is the console session's, and asks for the shutdown | the host terminal's end still shuts down, with or without anyone logged in (D.9) |
| `console.StartConsoleSession` | runs once, so it installs SET DEBUG's writer | the writer is installed once, at boot (D.12) |
| `dclshell.ShutDown(operator)` | the operator was fixed at boot | takes whoever is at OPA0: when the shutdown comes, possibly no one; `reportShutdown`'s last line goes to an idle console (D.4) |
| `opcomSend`, `operatorConsoleTerminal` | no console Terminal means headless (`ConsoleLog`) | an idle console with a terminal gets the messages too (D.4) |
| `dclshell.isOperator`, `OperatorOnly` | the OPA0: session is the operator | anyone can log in at OPA0: now, so the operator's commands also need SYSPRV (D.11) |
| `checkLogin`, `checkConsoleAccount` | the console account is fixed before boot | only for `--user`; the SYSPRV/SETPRV check only with the key true (D.2) |
| the histories (`lazyHistory`, `historyStoreFor`) | one account at OPA0: for the system's life | chosen at each login, by its account (D.13) |
| `operator.LoginUndone()` → exit 1 | an abandoned password change ends govax | the session ends and OPA0: waits (D.7) |
| `logoutCommand`, `consoleLogout` | the console's LOGOUT is refused or shuts down | with the key absent or false, an ordinary LOGOUT (D.1) |
| `checkMultiuser` | no terminal is an error without `--headless` | no terminal means a console without one (D.10) |
| multitest `LoginConsole`, cmd/govax's pty tests | a console session exists from boot | they give the user explicitly, or type the dialog (subtask 9) |

`IsConsoleSession`, `StartConsoleSession`'s exemption from the
interactive limits, the console's device record reset by
`removeTerminal`, OPCOM's console enabling (`endOperator` keeps
OPA0:'s), and `LendTerminal` (a host editor at the console) are
per-session already and need nothing.

### S.3 What VMS does

- **The console is a terminal like the others.** The Guide to System
  Security, 5.7.8, says a user starts a login "by turning [the
  terminal] on and pressing Return if directly connected". web180
  recorded the whole dialog at OPA0:. Return, Ctrl/C, Ctrl/Y, or
  Ctrl/Z starts one. A dialog that ends without a login, after
  LGI_RETRY_LIM failures, a timeout, or Ctrl/Z, leaves the console
  waiting for the next Return. A remote line would hang up instead.
  `internal/logindialog` already has this conversation byte for byte.
- **SYSTEM at the console.** The Guide, 5.7.9, on LGI_BRK_DISUSER: "A
  malicious user can put all known accounts, including yours, out of
  service in a short time. To recover, you must log in on the system
  console where the SYSTEM account is always allowed to log in."
- **Evasion at the console.** web180's run made `_OPA0:` a TERMINAL
  INTRUDER (nine unknown usernames), yet "No login at OPA0: was
  refused while the record stood" (its README). The run didn't test
  an account whose own TERM_USER source was an intruder.
- **DISUSER.** The Guide, 5.7.8, step 1: "If DISUSER is set, the login
  attempt fails." This applies to every account but SYSTEM at the
  console (above).
- **Open accounts.** The Guide, 3.3: "When you log in to an open
  account, the system does not prompt you for a password". A fresh
  govax's SYSTEM has no password.
- **Unprivileged users at the console.** The Guide, A.20: "A
  nonprivileged user can log in on the console terminal to respond to
  operator requests".

The probe still has to ask: what LOGOUT writes at OPA0: and what
follows it, type-ahead after a logout, an open account's login, an
account in evasion and a DISUSER account at OPA0:, a broadcast or
OPCOM message at an idle console and during `Username:`, SET
LOGINS/INTERACTIVE=0 at the console, and a STOP of the console's
process.

### S.4 `--headless` and `nohup`

`nohup` doesn't behave the same everywhere. GNU's (Linux) redirects a
terminal standard input from /dev/null. macOS's only ignores SIGHUP
and sends standard output to `nohup.out`, so standard input is still
the terminal. A process in the background that reads its terminal
stops (SIGTTIN), and one that sets the terminal raw stops too
(SIGTTOU). So `nohup govax --multiuser 2222 &` fails today on both
hosts, for different reasons: on Linux it's refused ("needs a
terminal"), and on macOS it would stop when it took the terminal.
Only `--headless` makes it work.

With a console that can wait for a login, "headless" no longer means
"nobody logs in at the console". It means "the console has no
terminal". govax can tell that by itself (D.10), which makes the
option a rarely needed override.

## Decisions (proposed, for the review)

**D.1 Two consoles, chosen by the key.** With
`vax.console.logout.shutdown` true, the console is Phase 184's,
exactly: `loginAccount()` is logged in at boot, after `checkLogin`
and `checkConsoleAccount`, the console's LOGOUT is the system's
shutdown (with its question; `/SHUTDOWN` without it), and the console
session's process going ends the system. The key is for testing and
debugging, as Phase 184 made it, and every test that sets it
(multitest's `Options.ConsoleLogout`) keeps working unchanged. With
the key absent or false, the default, the console is this phase's:

- LOGOUT at OPA0: logs the session out, with its report, as at any
  terminal, and OPA0: waits.
- LOGOUT/SHUTDOWN at OPA0: is still refused (`GOVAX-E-USESYSMAN`).
- SYSMAN's SHUTDOWN NODE and the host's signals are the ways to shut
  down.

(Question 1 asks whether the key should govern only the LOGOUT,
leaving the login at boot to `--user` in both consoles.)

**D.2 The login at boot.** In the new console, `--user` (or `-u`)
logs that account in at OPA0: at boot, with no password asked, as now:
the host's user is trusted. `checkLogin` checks the account before
boot, with D.6's SYSTEM rule. `checkConsoleAccount` (SYSPRV or SETPRV)
no longer applies, since that account's LOGOUT no longer shuts down.
Without `--user`, nothing is logged in at boot. `checkLogin` isn't
run, and OPA0: waits once the system is up. (Question 2:
`GOVAX_DEFAULT_USER` and `vax.default.user`.)

**D.3 The console's line between sessions.** The host terminal stays
raw for govax's whole run, as it is now. Between sessions its keys go
to a console dialog. This is a goroutine in cmd/govax
(`consolelogin.go`) that runs `internal/logindialog` as webline's
`runDialog` does: each key and the time in, the bytes out, each try
checked through the shared Checker (D.5). A login is posted to the
machine (`sys.PostConsoleLogin`, beside `PostLogin`), which runs
`BeginLogin` and `StartConsoleSession` on its own goroutine. The
line's keys are handed over:

- `hostKeyLine.SetKeys` gives the keys to the session's driver at
  login.
- At the session's end, `completeInteractive` gives the line back to
  the dialog instead of closing it. The line gets an optional
  interface (`corevms.ReturnableLine`: `Release()`), which the console
  line implements.
- Keys typed after LOGOUT and before the dialog starts are the
  dialog's (a Return starts it).

A dialog that ends without a login (Ctrl/Z, LGI_RETRY_LIM failures, a
timeout) leaves a fresh `Dialog`, waiting, with nothing hung up
(web180). Considered and not taken: an OPA0: Terminal that lasts the
whole run, with the dialog run inside the machine. That would be
closer to VMS's UCB, but it would rework corevms's
Terminal-per-session model, and webline's design is the precedent for
a dialog run outside the machine.

**D.4 Messages at an idle console.** Some output must reach the host
terminal while no one is logged in at OPA0:: OPCOM's messages,
broadcasts (REPLY/ALL, SHUTDOWN NODE's warnings), SET DEBUG's trace,
and the shutdown's last lines. While the console is idle, the console
dialog is the writer for all of it, because it owns the line.

- `sys.ConsoleLog` points at it. `opcomSend` already falls back to
  `ConsoleLog` when there is no console Terminal.
- `ConsoleMessages`' fallback and `reportShutdown` with no operator
  point there too.
- A message during a prompt goes on rows of its own. Then the prompt,
  and what was typed of a username, are written again. A password
  never is. Whether VMS rewrites the prompt is a probe case. Without
  it, govax's choice is the terminal driver's rewrite after a
  broadcast.

A headless console's writer is the log, as now.

**D.5 Break-in detection at the console.** Every failure at OPA0: is
counted in the one Checker, as VMS's terminal sources: `_OPA0:` for
an unknown username (TERMINAL) and `_OPA0:USERNAME` (TERM_USER),
which SHOW INTRUSION shows as web180's records. Alarms are raised, and
the account's LoginFailures are noted (fit184). But evasion never
refuses a login at OPA0: (web180's observation). The Checker gains
`CheckConsole`, which counts and reports but never refuses, so a
guesser at SSH or in a browser can never lock the console out. The
refusal's delay (`Config.Delay`) still applies at the console.

**D.6 SYSTEM at the console.** The account named SYSTEM
(`uaf.SystemRecord().Username`, by name; whether VMS goes by the
name or by UIC [1,4] is unconfirmed) logs in at the console even with
DISUSER set, as the Guide's 5.7.9 says. Its password, if it has one,
is still checked. Every other account with DISUSER is refused at
OPA0: as anywhere else (5.7.8). The rule covers every way in at the
console:

- the dialog;
- `--user SYSTEM` at boot;
- single-user govax's process 1.

Today a DISUSER'd SYSTEM can't even start govax, and with
LGI_BRK_DISUSER 1 a guesser at SSH can cause exactly that. govax
writes a warning after such a login (`%GOVAX-W-DISUSER, the SYSTEM
account is disabled; it may log in only at the console`, govax's
own), so that the manager knows to clear the flag. Other refusals
(an expired account, login hours) still apply to SYSTEM, since the
Guide exempts it only from DISUSER (unconfirmed). (Question 3 asks
whether to widen this to every account.)

**D.7 Passwords at the console.** The dialog checks the password as
the listeners do. A remote login refuses an account with no password
(`CheckRemoteLogin`). At the console, such an open account logs in
without being asked for one (the Guide's 3.3), so a fresh govax's
first login is Return, `SYSTEM`, and the session. `logindialog.Config`
gains `NeedsPassword func(username) bool`, asked at the username's
Return (nil, always). An unknown username is still asked its
password, so the dialog doesn't tell which accounts exist. An expired
password is changed at the session's terminal after the login, as a
remote login's is (Phase 153, Decision 4). If the change is
abandoned, the session ends and OPA0: waits; govax no longer exits 1.
A console account's check is an authenticator of its own
(`corevms.CheckConsoleLogin`), so that D.6 and the open accounts never
apply to a remote login.

**D.8 The system's life.** In the new console, the system loop runs
until a shutdown is asked for:

- SYSMAN's SHUTDOWN NODE;
- a host signal;
- the host terminal's end (D.9).

The console session's going, by LOGOUT, STOP, or an abandoned
password change, returns OPA0: to waiting. `ShutDown` takes whoever
is logged in at OPA0: at that moment, possibly no one, and still
deletes that session last.

**D.9 The host terminal's end** (EOF on standard input, the terminal
window closed, SIGHUP) still shuts the system down, as now. With the
host terminal gone there is no console to log in at. This applies
whether anyone is logged in at OPA0: or not.

**D.10 A console with no terminal.** A multiuser govax's console has
a terminal when standard input and standard output are both terminals
and govax is in the terminal's foreground process group. Otherwise
the system runs as `--headless` runs today (a log on standard output,
the signals shutting it down), with no option needed. So `nohup govax
--multiuser 2222 &` works on Linux and macOS alike, and so does a
service manager's start.

`--headless` and `vax.multiuser.headless` stay, meaning "don't take
the terminal even if there is one" (a terminal pane that should show
the log, say), with their present rule that a port is needed. `--user`
with no terminal at the console is refused, since no one is there to
be logged in (Question 4).

**D.11 The operator's commands** (SET DEBUG, SET RADIX, SET EDITOR:
they change govax itself or its configuration) need the console
session and SYSPRV among the process's current privileges, as the
host already does (`HostRequiresSYSPRV`). An unprivileged user at
OPA0: gets `GOVAX-E-NOTOPER`, its text naming the privilege.

**D.12 SET DEBUG's writer** is installed once, when process 1 becomes
the job controller, not at each console login.

**D.13 The histories.** Each login at OPA0: gets its recall histories
by its own account: the volume files in its SYS$LOGIN, as now. The
profile's host history files (the fallback and SYSTEM's seed) serve
only SYSTEM and `--user`'s account. Any other account's recall is
kept in memory, as an SSH user's is, so one user's commands are never
recalled by the next.

**D.14 The console after boot.** VMS writes nothing to say the
console is waiting. govax writes one line after the listeners' lines,
when no one is logged in at boot: `%GOVAX-I-CONSOLE, press Return to
log in` (govax's own; Question 5).

**D.15 SET LOGINS/INTERACTIVE=0** doesn't keep anyone from logging in
at OPA0:. `StartConsoleSession` already looks at no limit. The probe
confirms it.

## Questions for the author's review

1. **The key's reach.** D.1 makes `vax.console.logout.shutdown` true
   restore Phase 184's whole console, including the login at boot as
   `loginAccount()`. The alternative is that the key governs only the
   LOGOUT: without `--user` the console waits even with the key true,
   and whoever logs in at OPA0: then shuts down with LOGOUT (and must
   be able to, or LOGOUT is refused with SHUTPRIV). D.1 is simpler and
   leaves every test that sets the key alone. Which do you want?
2. **`GOVAX_DEFAULT_USER` and `vax.default.user`.** Do they log in at
   OPA0: at boot as `--user` does, or are they single-user govax's
   alone? The plan says single-user's alone: only `--user` on the
   command line logs anyone in at a multiuser boot.
3. **Which accounts the console lets in.** Your request said
   "accounts designated as disabled or suspected intrusions". The
   plan follows VMS: evasion never refuses any login at OPA0:
   (web180), but DISUSER is waived for SYSTEM alone (the Guide's
   5.7.9). Every account allowed at the console despite DISUSER would
   go further than VMS. Is SYSTEM alone enough?
4. **`--user` without a terminal** (nohup, a service): refuse to
   start (the plan), or ignore it with a warning?
5. **The waiting line** (D.14): `%GOVAX-I-CONSOLE, press Return to
   log in` after boot, or nothing, as VMS?
6. **The probe's risky case.** Logging in as a DISUSER'd SYSTEM at
   OPA0: on your simh VAX can only be undone by someone who can still
   log in. The case would submit a batch job as SYSTEM first, which
   waits 90 seconds and then clears the flag
   (`MC AUTHORIZE MODIFY SYSTEM/FLAGS=NODISUSER`). A job already
   running keeps going after its account is disabled. Run that case,
   or leave D.6 resting on the Guide alone?

## The probe (`testdata/opa185`)

To be run on VMS 7.1 on the author's simh VAX with `govax probe`. There
is one login (OPA0:), so batch jobs act as a second user. A scratch
account, O185 (with a password), and an open one, O185N
(`/NOPASSWORD`), are made in S00 and removed by CLEANUP.

| Case | What it asks |
| ---- | ------------ |
| S00 | VMS's version, `SYSGEN SHOW/LGI`, the accounts made, `REPLY/DISABLE` |
| L01 | LOGOUT at OPA0: as SYSTEM: what it writes, and what the next Return starts (the bell and announcement, as web180's K01?) |
| L02 | Type-ahead: `RETURN` and a username typed during LOGOUT's report |
| L03 | LOGOUT/FULL at OPA0: |
| N01 | O185N at OPA0:: is `Password:` asked? what is written? |
| E01 | O185 made an intruder at OPA0: (LGI_BRK_LIM + 1 wrong passwords), then the right one: let in? SHOW INTRUSION after |
| E02 | O185 with DISUSER, the right password, at OPA0: |
| E03 | (if Question 6 says so) SYSTEM with DISUSER at OPA0:, the batch job's safety net running |
| B01 | REPLY/ALL from a batch job to an idle OPA0: |
| B02 | The same arriving while `Username:` is half typed: is the prompt and the text written again? |
| B03 | An OPCOM message (a batch job's REQUEST) at an idle OPA0: with `REPLY/ENABLE` |
| I01 | SET LOGINS/INTERACTIVE=0, LOGOUT, a login at OPA0: |
| K01 | STOP/ID of OPA0:'s process from a batch job: what OPA0: shows |

## Subtasks

Each is one commit (or a few), tested, with `build -i` after the
significant ones. Subtask 1 needs the author's simh run. Subtasks 2 to
8 depend only on the decisions, apart from the details the probe
settles (D.4's rewrite and the logout's bytes), which subtask 10 fits.

1. **The probe**: `testdata/opa185` written (its README, the probe
   file, the scripts), and run on the author's simh. Its findings are
   logged here, and the decisions are settled against them.
2. **The command line** (`cmd/govax`): the console's terminal detected
   (D.10), `--headless` kept as the override, `checkMultiuser`'s "needs
   a terminal" removed; `--user` and the key decide the login at boot
   (D.1, D.2); `checkLogin` and `checkConsoleAccount` scoped; HELP for
   the command line.
3. **The machine's side** (`corevms`, `console`, `dclshell`):
   `PostConsoleLogin`; `completeInteractive` releasing the console's
   line (`ReturnableLine`); the system loop's end (D.8); `ShutDown`
   with whoever is at OPA0:; SET DEBUG's writer at boot (D.12); the
   console's LOGOUT under the key (D.1); `LoginUndone` no longer
   ending govax (D.7). Tested in corevms and multitest, with a virtual
   console line.
4. **The login dialog's additions** (`internal/logindialog`):
   `NeedsPassword` (D.7), and a local terminal's restart after the end
   if the package should hold it rather than its caller (D.3); tests
   from web180's and opa185's cases.
5. **The console dialog** (`cmd/govax/consolelogin.go`, with the key
   hand-off in `hostKeyLine`): the dialog between sessions, the posted
   login, the idle console's writer and the prompt's rewrite (D.4),
   the host terminal's end (D.9).
6. **The console's rules**: `breakin.Checker.CheckConsole` (D.5);
   `corevms.CheckConsoleLogin` with SYSTEM's DISUSER waiver and open
   accounts (D.6, D.7), in the dialog, `checkLogin`, and single-user
   govax; `GOVAX-W-DISUSER`; the security alarms' names for a console
   source.
7. **The operator's commands and histories**: SYSPRV for the
   operator's commands (D.11); histories per account (D.13).
8. **The waiting line** (D.14) and SET LOGINS at the console (D.15).
9. **The tests' sweep**: multitest gains a console with no one logged
   in (`ConsoleLine`: keys typed to the dialog, the bytes it wrote)
   and `LoginConsoleDialog`, with `LoginConsole` kept for `--user`'s
   path. cmd/govax's pty tests of a multiuser govax give `--user`, or
   the key where they test Phase 184's console. New tests: logout and
   login again as another user, a STOP of the console's process, a
   SYSTEM disabled by LGI_BRK_DISUSER after an SSH guesser's tries and
   then let in at OPA0:, `nohup`-style starts (standard input not a
   terminal; a background process group), and SHUTDOWN NODE with the
   console idle. The console tests follow the parallel rules
   (`t.Parallel()` or `testproc.Isolate`).
10. **The oracle**: multitest's `TestOPA185Oracle` replays opa185's
    cases at govax, and its list of differing cases is checked for
    stale entries.
11. **The documents**: USERS-GUIDE.md (the multiuser chapter: logging
    in at the console, logging out, `--user`, running as a server
    with `nohup`, `--headless`; the key's row), HELP LOGOUT, HELP
    CONFIGURATION KEYS, the command line's help, VAX-VMS-INTERNALS.md
    7.18; DEVIATIONS.md's [Phase 184] "LOGOUT at a multiuser system's
    console" resolved and moved, with new entries for what stays
    unconfirmed; CLAUDE.md.
12. **The author's hands-on check**, from a checklist:
    - a boot with no `--user`, then Return and SYSTEM;
    - LOGOUT, then a login as another user;
    - SHOW USERS from SSH meanwhile;
    - a guesser at SSH with LGI_BRK_DISUSER 1 disabling SYSTEM, then
      SYSTEM let in at the console with the warning;
    - `nohup govax --multiuser 2222 &` on the Mac, and the terminal
      closed;
    - SHUTDOWN NODE with the console idle.
13. **The close-out**: PLAN.md's index row and summary, the candidate
    phase marked taken up, "Where things stand".

## Where things stand

Planned 2026-12-15; the author's review is next.

## Progress log

### 2026-12-15

- The plan written, from the author's request and the survey above:
  `runMultiuser`, `headless.go`, `authorization.go`, corevms's
  `interactive.go`, `hangup.go`, `postlogin.go`, `opcom.go`, dclshell's
  `shutdown.go`, `operator.go`, and `subcli.go`, webline's
  `dialog.go`, `internal/logindialog`, `internal/breakin`, web180's
  README, and the Guide to System Security (OpenVMS VAX 6.0), 3.3,
  5.7.8, 5.7.9, A.20. macOS's `nohup(1)` leaves standard input alone
  (S.4).
