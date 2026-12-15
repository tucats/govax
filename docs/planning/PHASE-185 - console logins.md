# Phase 185 — Logins at the console: OPA0: as a terminal

**Status:** planned 2026-12-15; reviewed by the author the same day
("The review" below has the answers, and the decisions have them).
Not begun.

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
  in a browser can't keep the system manager out. The SYSTEM account
  may log in there even when it is disabled, for example when
  LGI_BRK_DISUSER disabled it after a guesser's tries, or when the
  console itself is in break-in evasion. No other account is let past
  either, to keep the attack surface narrow (D.5, D.6).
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
- **OPER and logins.** The DCL Dictionary's SET LOGINS: "Users with
  the OPER privilege are not affected by the limit" (the interactive
  limit; govax's `checkLimits` already lets them past it). Neither the
  Guide, the DCL Dictionary, nor the Internals book's LOGINOUT (23.2.1)
  says that OPER, or the console, lets an account past DISUSER or
  break-in evasion. The only console exemption in the manuals is
  SYSTEM's (above). The author recalled OPER's holders being let in
  at OPA0: when locked out; with no rule found, the exemption is
  SYSTEM's alone (the review, 3).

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

## Decisions (reviewed; settled by the probe's run)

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

(The review, 1: agreed.)

**D.2 The login at boot.** In a multiuser system the account logged
in at boot is `--user`'s (or `-u`'s), else `GOVAX_DEFAULT_USER`'s.
`vax.default.user` is ignored: it is single-user govax's alone (the
review, 2). In the new console, that account is logged in at OPA0: at
boot, with no password asked, as now: the host's user is trusted.
`checkLogin` checks the account before boot, with D.6's SYSTEM rule.
`checkConsoleAccount` (SYSPRV or SETPRV) no longer applies, since that
account's LOGOUT no longer shuts down. With neither, nothing is logged
in at boot. `checkLogin` isn't run, and OPA0: waits once the system is
up. In Phase 184's console (the key true), the account is the same
choice, else SYSTEM.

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
  dialog's (a Return starts it): VMS kept a Return and a username
  typed at once after LOGOUT (opa185's L02).

After a LOGOUT, VMS writes the report and nothing more; the next
Return starts a dialog with the bell and the announcement (L01). After
the console's process is stopped from elsewhere, it writes nothing at
all, and the dialog's first bytes are `<BEL>` CR LF, the cursor being
still after the stopped session's prompt (K01): the dialog starts with
a CR when the line's cursor isn't at its start.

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
- A message during a prompt goes on rows of its own. At `Username:`
  the prompt and the letters typed are then written again
  (`<CR>Username: H18`); at `Password:` nothing is, the message ending
  with a CR, and the letters typed before it are kept (opa185's B02,
  B03). At an idle console a message is written as it comes (B01,
  B04); OPA0:'s operator classes outlast the session that enabled them
  (B04), as `endOperator` already keeps them.

A headless console's writer is the log, as now.

**D.5 Break-in detection at the console.** Every failure at OPA0: is
counted in the one Checker, as VMS's terminal sources: `_OPA0:` for
an unknown username (TERMINAL) and `_OPA0:USERNAME` (TERM_USER),
which SHOW INTRUSION shows as web180's records. Alarms are raised, and
the account's LoginFailures are noted (fit184). The Checker gains
`CheckConsole`, which counts and reports as `Check` does but never
refuses SYSTEM under evasion. The refusal's
delay (`Config.Delay`) still applies at the console.

A guesser at SSH or in a browser can't put OPA0: in evasion at all:
those failures are counted against the guesser's address, never
against `_OPA0:`. So only guessing at the console itself puts an
OPA0: source in evasion, and only LGI_BRK_DISUSER reaches the console
from outside (D.6).

Every other account is refused under its own evasion at OPA0: as
anywhere (the review, 3: SYSTEM alone), and VMS does the same: O185's
right password was refused at OPA0: after six wrong ones (opa185's
E01). Two more rules from the run:

- **A TERMINAL record refuses no account at the console.** `_OPA0:` an
  intruder from unknown usernames, O185 and H185 still logged in
  (E03, as in web180). So `CheckConsole` refuses only for the
  username's own TERM_USER source; the network listeners keep their
  rule (an address in evasion refuses every username from it).
- **A try refused under evasion is counted** in the break-in database
  (E01: `TERM_USER INTRUDER 7` after six wrong passwords and the
  refused try), but not in the account's failures (E03's login said 7:
  E01's six and E02's DISUSER refusal). `Check` today counts nothing
  for a refused try; `CheckConsole` counts it. The listeners' rule is
  left as it is, unconfirmed for a network source.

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
writes a warning after such a login (`%GOVAX-W-DISUSER, SYSTEM is
disabled and may log in only at the console`, govax's own), so that the manager knows to clear the flag. Other refusals
(an expired account, login hours) still apply to SYSTEM, since the
Guide exempts it only from DISUSER (unconfirmed). SYSTEM's rule rests
on the Guide alone: the probe won't disable SYSTEM on the author's
simh VAX (the review, 6). No other account is let past DISUSER at
the console (the review, 3); the probe's E02 records the refusal's
bytes there.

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
with no terminal at the console is an error, and govax doesn't start,
since no one is there to be logged in (the review, 4).
`GOVAX_DEFAULT_USER` with no terminal is ignored: a variable set in
the shell's profile shouldn't keep a server from starting (govax's
choice).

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
console is waiting, and neither does govax (the review, 5). The
USERS-GUIDE.md says to press Return.

**D.15 The interactive limit holds at the console** (reversed by the
probe). With SET LOGINS/INTERACTIVE=0, VMS refused O185 at OPA0:
after its password, `Logins are currently disabled; try again later`,
and the dialog ended (opa185's I01); H185, with OPER, logged in (the
DCL Dictionary: OPER's holders aren't affected). So a dialog's login
at the console is held to `checkLimits` as any terminal's is (the
interactive limit, MAXJOBS, MAXACCTJOBS). The login at boot
(`--user`, `GOVAX_DEFAULT_USER`, or the key's) still looks at no
limit: nothing else is logged in yet. A terminal is told the refusal
as VMS told it: `errLoginsOff` gains `Says`, "Logins are currently
disabled; try again later", which SSH and web logins show too.

**D.16 The web listener's refusals told to the operator** (the
author's, 2026-12-15, from hands-on testing). The web listener refuses
some requests for reasons that usually mean its configuration needs
fixing:

- a Host it doesn't know (`vax.web.hosts`);
- a page whose origin it doesn't allow (`vax.web.origins`);
- a TLS handshake that fails, such as plain HTTP at an HTTPS port;
- its limits on connections waiting to log in, reached.

Today the operator sees none of them. The unknown Host is refused with
no event at all, the origin and the limits are only a headless
system's log lines (runMultiuser gives the listener no `Event`), and
the HTTP server's own errors, the TLS handshakes among them, go to
`io.Discard`.

Most such requests on a listener open to the internet are scanners and
attacks, which the operator doesn't want shown. So by default nothing
more reaches the console; a headless system's log, which already has
the listener's events, gains the unknown Host and the failed
handshakes. **`--verbose`** (the author's suggestion, 2026-12-15) is
the operator saying "I know this is noisy; I'm debugging": every one
of these refusals, and the listener's other events (connections,
logins, their refusals and ends, as a headless log has them), is told
to the operator as it happens, none held back. It is a command-line
option alone, with no configuration key, so that it is never left on
by accident; its short form isn't `-v`, which is the options library's
`--version`. With `--verbose`, each is told:

- **With someone logged in at OPA0:**, as an OPCOM message to the
  console, in the NETWORK class (govax's choice), from the machine's
  goroutine as the security alarms are posted (`PostSecurityAlarm`'s
  way). It goes to OPERATOR.LOG too. An operator who has disabled the
  class (REPLY/DISABLE) isn't shown it, as on VMS.
- **With no one logged in at OPA0:** (a headless system, or the
  console waiting for a login), as a `%GOVAX-W-` message on govax's
  standard output: the log in a headless system, with the time;
  otherwise the host terminal, written through the console's dialog
  (D.4).

Each message names what was refused, the client's address, and the
key to look at. For example, `%GOVAX-W-WEBHOST, web request for
unknown host vax.example.com from 192.0.2.7`, then `-GOVAX-I-REASON,
the host isn't in vax.web.hosts`; the texts follow STYLE-GUIDE.md's
"Message texts". An event that isn't a refusal is an informational
message (`%GOVAX-I-WEBLOGIN, ...`). webline's `Config` gains a
`Problem` hook for these refusals, separate from `Event`, with the TLS
errors read from the HTTP server's `ErrorLog`.

The SSH listener's refusals are logins, already counted and raised as
security alarms, or handshakes from scanners, which are noise. They
are left as they are. VMS has no web listener, so nothing here needs
a probe.

## The review (2026-12-15)

The author's answers to the plan's six questions:

1. **The key's reach.** Agreed: `vax.console.logout.shutdown` true
   restores Phase 184's whole console, its login at boot included
   (D.1).
2. **The account at boot.** In a multiuser system, `--user` or
   `GOVAX_DEFAULT_USER`; `vax.default.user` is ignored (D.2).
3. **Which accounts the console lets in.** Follow VMS. The author
   recalled that an account with OPER may log in at OPA0: even when
   locked out, and asked that, if the manuals had no such rule, the
   exemption be SYSTEM's alone, to keep the attack surface narrow. The
   manuals have none: OPER lets an account past the interactive limit
   (SET LOGINS), and the one console exemption they give is SYSTEM's
   (S.3). So SYSTEM alone is let past DISUSER and evasion at OPA0:
   (D.5, D.6).
4. **`--user` without a terminal** is an error: govax doesn't start
   (D.10).
5. **The waiting line.** Follow VMS: nothing is written (D.14).
6. **The probe's risky case.** SYSTEM isn't disabled on the simh VAX.
   The case is dropped, and SYSTEM's rule rests on the Guide (D.6).

## The probe (`testdata/opa185`)

To be run on VMS 7.1 on the author's simh VAX with `govax probe`. There
is one login (OPA0:), so batch jobs act as a second user. Two scratch
accounts are made in S00 and removed by CLEANUP: O185 (a password, no
privileges) and O185N (`/NOPASSWORD`). SYSTEM is never disabled or
made an intruder (the review, 6), and no failure is made for it. E01
and E03 leave OPA0: sources in evasion. A batch job submitted as
SYSTEM before each clears them afterwards (DELETE/INTRUSION_RECORD),
so the next case's login at the console isn't refused. Failing that,
evasion ends by itself after LGI_HID_TIM; nothing is left disabled.

| Case | What it asks |
| ---- | ------------ |
| S00 | VMS's version, `SYSGEN SHOW/LGI`, the accounts made, `REPLY/DISABLE` |
| L01 | LOGOUT at OPA0: as SYSTEM: what it writes, and what the next Return starts (the bell and announcement, as web180's K01?) |
| L02 | Type-ahead: `RETURN` and a username typed during LOGOUT's report |
| L03 | LOGOUT/FULL at OPA0: |
| N01 | O185N at OPA0:: is `Password:` asked? what is written? |
| E01 | O185 made an intruder at OPA0: (LGI_BRK_LIM + 1 wrong passwords), then the right one: let in? SHOW INTRUSION after |
| E02 | O185 with DISUSER, the right password, at OPA0: |
| E03 | `_OPA0:` made a TERMINAL intruder (unknown usernames, as web180), then O185 with the right password: let in? |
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
   file, the scripts) (written 2026-12-15), and run on the author's
   simh (done 2026-12-15). Its findings are
   logged here, and the decisions are settled against them: above all
   what VMS does at the console under evasion and DISUSER (E01 to
   E03), against govax's SYSTEM-only rule.
2. **The command line** (`cmd/govax`): the console's terminal detected
   (D.10), `--headless` kept as the override, `checkMultiuser`'s "needs
   a terminal" removed; `--user` and the key decide the login at boot
   (D.1, D.2); `checkLogin` and `checkConsoleAccount` scoped; HELP for
   the command line. (done 2026-12-15)
3. **The machine's side** (`corevms`, `console`, `dclshell`):
   `PostConsoleLogin`; `completeInteractive` releasing the console's
   line (`ReturnableLine`); the system loop's end (D.8); `ShutDown`
   with whoever is at OPA0:; SET DEBUG's writer at boot (D.12); the
   console's LOGOUT under the key (D.1); `LoginUndone` no longer
   ending govax (D.7). Tested in corevms and multitest, with a virtual
   console line. (done 2026-12-15)
4. **The login dialog's additions** (`internal/logindialog`):
   `NeedsPassword` (D.7), and a local terminal's restart after the end
   if the package should hold it rather than its caller (D.3); tests
   from web180's and opa185's cases. (done 2026-12-15)
5. **The console dialog** (`cmd/govax/consolelogin.go`, with the key
   hand-off in `hostKeyLine`): the dialog between sessions, the posted
   login, the idle console's writer and the prompt's rewrite (D.4),
   the host terminal's end (D.9). (done 2026-12-15)
6. **The console's rules**: `breakin.Checker.CheckConsole` (D.5: no
   refusal for SYSTEM or for a TERMINAL source, a refused try counted);
   `corevms.CheckConsoleLogin` with SYSTEM's DISUSER waiver and open
   accounts (D.6, D.7), in the dialog, `checkLogin`, and single-user
   govax; `GOVAX-W-DISUSER`; the security alarms' names for a console
   source. (done 2026-12-15)
7. **The operator's commands and histories**: SYSPRV for the
   operator's commands (D.11); histories per account (D.13). (done
   2026-12-15)
8. **The interactive limit at the console** (D.15): the dialog's
   login held to `checkLimits`; `errLoginsOff`'s `Says` for every
   terminal. (done 2026-12-15)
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
   (`t.Parallel()` or `testproc.Isolate`). (done 2026-12-15)
10. **The oracle**: multitest's `TestOPA185Oracle` replays opa185's
    cases at govax, and its list of differing cases is checked for
    stale entries. (done 2026-12-15)
11. **The web listener's refusals told to the operator** (D.16, the
    author's, 2026-12-15): webline's `Problem` hook (the unknown
    Host, the origin, a failed TLS handshake, the pending limits),
    the headless log's new lines, `--verbose`, the GOVAX messages, and
    the route with `--verbose`, OPCOM's NETWORK class with a console
    session, otherwise govax's standard output or the idle console.
    Tests in webline (each refusal reported), and in multitest
    (nothing at the console without `--verbose`; with it, the OPCOM
    message at a console session, the GOVAX line at an idle console
    and in a headless log). (done 2026-12-15)
12. **The documents**: USERS-GUIDE.md (the multiuser chapter: logging
    in at the console, logging out, `--user`, running as a server
    with `nohup`, `--headless`; the key's row), HELP LOGOUT, HELP
    CONFIGURATION KEYS, the command line's help, VAX-VMS-INTERNALS.md
    7.18, and the web listener's refusals (D.16) in the web terminal
    chapter; DEVIATIONS.md's [Phase 184] "LOGOUT at a multiuser system's
    console" resolved and moved, with new entries for what stays
    unconfirmed; CLAUDE.md. (done 2026-12-15)
13. **The author's hands-on check**, from a checklist:
    - a boot with no `--user`, then Return and SYSTEM;
    - LOGOUT, then a login as another user;
    - SHOW USERS from SSH meanwhile;
    - a guesser at SSH with LGI_BRK_DISUSER 1 disabling SYSTEM, then
      SYSTEM let in at the console with the warning;
    - `nohup govax --multiuser 2222 &` on the Mac, and the terminal
      closed;
    - SHUTDOWN NODE with the console idle;
    - a browser at a host name not in `vax.web.hosts`, with and
      without `--verbose`, with someone logged in at the console and
      with no one.

    (done 2026-12-15)
14. **The close-out**: PLAN.md's index row and summary, the candidate
    phase marked taken up, "Where things stand". (done 2026-12-15)

## Where things stand

Done 2026-12-15: planned, reviewed, probed on the author's simh VAX
(`testdata/opa185`), carried out in fourteen subtasks, and checked by
the author by hand. A multiuser govax's console is a terminal like the
others: no one is logged in at boot without `--user`, Return starts
VMS's login dialog, users log in and out there in turn while the
system runs, SYSTEM is never locked out of it, and SHUTDOWN NODE or a
host signal shuts the system down. `vax.console.logout.shutdown` true
keeps Phase 184's console. `--verbose` tells the operator of the web
listener's refusals and events.

The follow-ups:

- What stays unconfirmed is DEVIATIONS.md's [Phase 185] "Logins at
  the console": SYSTEM's exemption by name, its other refusals at the
  console, a refused try's count at the network listeners, B04's
  OPCOM line feeds, and tt143's R20 echo after a record.
- The owed line feed (`lfOwed`) applies to driven lines; a key's echo
  still takes it first, where VMS 7.1 echoed on the record's row
  (R20). A probe of more echo cases would settle the rule.
- `--verbose` covers the web listener alone; the SSH listener's
  refusals stay as they are (D.16).
- PLAN.md's remaining candidates (VMS's virtual terminals,
  SHUTDOWN.COM by hand) are the next ideas.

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
- The author's review ("The review"): D.1 agreed; the account at boot
  `--user` or `GOVAX_DEFAULT_USER`, never `vax.default.user`, in a
  multiuser system; follow VMS at the console, the author recalling
  OPER's holders let in there when locked out; `--user` without a
  terminal an error; nothing written while the console waits; SYSTEM
  never disabled on the simh VAX. The manuals were searched for an OPER
  exemption at the console (the Guide to System Security, the DCL
  Dictionary, the Internals book's 23.2): OPER passes only the
  interactive limit (SET LOGINS), and the one console exemption is
  SYSTEM's. The author's follow-up: with no rule found, SYSTEM alone,
  to keep the attack surface narrow. The probe records VMS's behavior
  for an ordinary account (E01 to E03) in place of SYSTEM's case. D.2, D.5, D.6, D.10, and
  D.14 rewritten to match; GOVAX_DEFAULT_USER with no terminal is
  ignored (govax's choice).
- Subtask 1, the probe written: `testdata/opa185` (README.md,
  opa185.probe, opa185.script, and OPA185.COM, the helper S00 types
  in), modeled on fit184 (a privileged scratch account, H185, does the
  manager's part, and batch jobs stand in for a second user) and
  web180 (the dialog's procedures). Its cases follow the plan's table,
  with a few changes. B03 was added (a broadcast during `Password:`)
  and the OPCOM request became B04. The OPER account was dropped with
  the review's follow-up. E01 to E03 ask, for an ordinary account
  (O185), about an account intruder, DISUSER, and the console as an
  intruder, the last trying H185 too. Before E03, a GUARD batch job
  starts that clears the console's records after 5 minutes unless E03
  calls it off, so that a console refusing H185 is cleared without
  SYSTEM. The B cases start the dialog about 5 seconds before the
  job's time, since a prompt left unanswered ends after LGI_RETRY_TMO
  (20 seconds, web180b). `govax probe --check testdata/opa185`: 1362
  statements, no warnings (the procedure first named WATCH, a
  statement's keyword, renamed LISTEN).
- Subtask 1 done: the author ran opa185 on the simh VAX (about 15
  minutes, every case passed, CLEANUP left the VAX as it was). Its
  findings (the README's "What the run found"):
  - LOGOUT at OPA0: writes the report and nothing more, and the next
    Return starts a dialog with the bell and the announcement (L01,
    L03). Type-ahead after LOGOUT is kept for the dialog (L02).
  - An open account is asked no password (N01; D.7 stands).
  - A broadcast reaches an idle console. During `Username:`, VMS
    writes the prompt and the letters again after it; during
    `Password:`, nothing, and the letters before it are kept (B01 to
    B03). OPA0:'s operator classes outlast the session that enabled
    them (B04). D.4 is settled.
  - SET LOGINS/INTERACTIVE=0 refuses a login at the console without
    OPER, `Logins are currently disabled; try again later`, which ends
    the dialog (I01). D.15 is reversed: the dialog's login is held to
    the limit, and `errLoginsOff` gains the terminal's text.
  - A STOP of the console's process writes nothing at OPA0:, and the
    next dialog starts `<BEL>` CR LF (K01; D.3).
  - Evasion holds at the console for an ordinary account (E01), so
    govax's SYSTEM-only exemption matches VMS there. A DISUSER account
    is refused and counted as a suspect (E02). A TERMINAL record from
    unknown usernames refuses no account at the console (E03). A try
    refused under evasion counts in the break-in database but not in
    the account. D.5 is rewritten with those rules.
  - Every login on the unlicensed VAX wrote `%LICENSE-I-NOLICENSE` and
    `%LOGIN-S-LOGOPRCON, login allowed from OPA0:`. govax writes
    neither, and the oracle drops them, as pwd153's does.
- The author added a later subtask from hands-on testing: the web
  listener's refusals that usually mean its configuration needs fixing
  (an unknown Host, a disallowed origin, a failed TLS handshake, the
  pending limits) are told to the operator: as OPCOM messages to the
  console when someone is logged in there, otherwise as a GOVAX
  message on govax's standard output. The survey found all of them
  silent at a system with a console. The unknown Host has no event at
  all, the others are only a headless system's log lines, and the
  HTTP server's errors go to `io.Discard`. Recorded as D.16 and
  subtask 11, before the documents, so that they describe it. The
  documents, the hands-on check, and the close-out are now 12 to 14.
- The author's follow-up on D.16: most such refusals on an open
  listener are scanners and attacks, so they stay off the console by
  default, and `--verbose` (a command-line option alone; not `-v`,
  which is `--version`) tells the operator all of them, and the
  listener's other events, with nothing held back. The throttle is
  dropped. A headless log gains the unknown Host and the failed
  handshakes by default, since it already has the listener's events.
- Subtask 2 done, the command line:
  - `cmd/govax/consoleplan.go`: `consoleHasTerminal` (D.10) is true
    when standard input and output are terminals and govax is in the
    terminal's foreground process group (`foregroundTerminal`,
    TIOCGPGRP against getpgrp on Unix; always true elsewhere), so
    macOS's nohup, which leaves standard input the terminal, and a
    shell's `&` both give a system with no console. `--headless` stays
    as the override; the inferred case is `headlessInferred`.
  - `planConsole` (D.1, D.2) gives the console's account: `--user`,
    else `GOVAX_DEFAULT_USER`, else SYSTEM in the classic console (the
    key true); `vax.default.user` is ignored in a multiuser system
    (`grammar.go`'s `--user` action no longer reads it). `--user` with
    no terminal refuses the start. `checkConsoleAccount` (SYSPRV or
    SETPRV) applies only in the classic console; `checkLogin` takes the
    account it checks.
  - `checkMultiuser`'s "needs a terminal" is gone. A system with no
    terminal and no port is refused (`--multiuser 0 would have no
    users: the console has no terminal ...`), after the run-limit and
    command checks, so those keep their messages.
  - Interim, until subtask 5: a console with a terminal and no
    account still logs SYSTEM in at boot (`bootAccount`).
  - Tests: `TestPlanConsole`, `TestConsoleHasTerminal`,
    `TestCheckMultiuser` rewritten, and `notterminal_e2e_test.go`
    (Darwin and Linux): a system started with standard input from
    /dev/null is headless, so is one started as a background job of an
    interactive shell on a pseudo-terminal (`set -m`), and the three
    refusals. USERS-GUIDE.md's refusals, "A system with no console",
    the server profile's example, and the option table, and HELP GOVAX
    and HELP CONFIGURATION KEYS (`vax.default.user`,
    `vax.multiuser.headless`) say so; the messages in USERS-GUIDE.md
    were run at a scratch govax.
- Subtask 3 done, the machine's side (`corevms/consoleline.go`):
  - `System.ConsoleReturns` says the console is this phase's. False is
    Phase 184's, and cmd/govax leaves it false until subtask 5's dialog
    is there to take the line, so govax's console is unchanged for now.
  - `ReturnableLine` (`Release(typeAhead, column)`): when the console's
    session ends (LOGOUT, a STOP, an abandoned password change),
    `completeInteractive` asks `closeLine` to give the line back rather
    than hang it up (`returnsLine`: the console's device, a returning
    console, a ReturnableLine, and no shutdown asked for). Once its
    output has gone, the driver lets go of the line as at a hang-up and
    passes on the type-ahead (opa185's L02) and the cursor's column
    (K01's CR). A line given back is given back before the drain says
    it is done, so whoever waits for the output finds it given back
    (a race the first full run found). During a shutdown the console's
    line hangs up as before.
  - `PostConsoleLogin(start)`: a login request whose steps are the
    caller's, served by `serviceLogins` on the machine's goroutine, so
    the console package's `StartConsoleSession` (the home chosen as for
    process 1) runs there. `ConsoleSession()` is whoever is at OPA0:.
  - The idle console (D.4): `SetIdleConsole(w)` makes a Terminal with no
    line whose output is w, used only while no one is at OPA0:
    (`idleConsoleTerminal`). OPCOM's console messages, REPLY/ALL and a
    REPLY or $BRKTHRU to OPA0: by name, SET DEBUG's trace
    (`ConsoleMessages`), SYSHUTDWN.COM's lines and the shutdown's
    reports (`IdleConsoleWriter`, `WriteIdleConsole`) go there. It is
    refused a broadcast as OPA0:'s record says (NOBROADCAST), and a
    REPLY/ALL counts it among the terminals notified.
  - dclshell: at a returning console, LOGOUT logs out as at any
    terminal and LOGOUT/SHUTDOWN is GOVAX-E-USESYSMAN
    (`consoleShutsDown`); `ShutDown` takes whoever is at OPA0: and
    reports to the idle console when no one is.
  - console: SET DEBUG's writer is installed once, in
    `BecomeJobController` (D.12), not at each console login.
  - cmd/govax's `runMultiuser`: with a returning console the loop ends
    only at a shutdown, the shutdown takes `ConsoleSession()`, and an
    abandoned login no longer exits 1 (D.7, D.8).
  - multitest: `Options.ConsoleReturns`, `Line.LoginAgain` (a new
    session on the same line), `Line.Released`; corevms's
    `DrivenVirtualLine` is a ReturnableLine whose type-ahead is held
    for the next Terminal on it. `consolereturns_test.go`: LOGOUT and a
    login as another user and LOGOUT again, LOGOUT/SHUTDOWN refused,
    type-ahead kept, a STOP's release with its column, REPLY/ALL, REPLY
    to OPA0:, and an OPCOM request at the idle console, a shutdown
    hanging the line up, and a login posted from another goroutine.
    Five of the six fail with the mode off.
- Subtask 4 done, logindialog's additions (`console_test.go`, each case
  held to the bytes opa185's capture has):
  - `Config.NeedsPassword`: an open account's username is checked at
    its Return, with no `Password:` (N01).
  - `Refuse(text)`: a check's refusal with the caller's text and a CR,
    ending the dialog (`EndRefused`), not counted as a failure (I01).
  - `Message(text)`: a message at the waiting line, by the rule the
    capture shows: LF (CR LF when the cursor is after text on its row),
    the text with CR LF line ends, a CR; at `Username:`, LF and the
    prompt and letters again (B01 to B03). OPCOM's messages end with a
    bare LF before that CR on VMS (B04, and every OPCOM message at a
    session in S00); govax's OPCOM text has none to keep, so the
    dialog writes CR LF there, a difference subtask 10 lists.
  - The cursor tracked through the dialog's own output (`LineStart`),
    and set by its caller (`SetLineStart`): a dialog started after
    text on a row begins `<BEL>` CR LF (K01).
  - The restart after a dialog's end stays the caller's: a new
    `Dialog`, given the last one's `LineStart` (D.3).
- Subtask 5 done, the console's dialog (`cmd/govax/consolelogin.go`):
  - `consoleDialog` runs logindialog on its own goroutine. Keys, the
    idle console's messages (it is the `SetIdleConsole` writer), the
    line's release, and the stop are left for it under a lock with a
    wake-up, so the machine's goroutine and the line's pump never
    wait for it. Its output and the messages are written in one order.
  - A check is through the shared Checker, as `_OPA0:`'s source. On a
    login the line is detached and the keys typed after the password
    are put back on it, before any it holds (`hostKeyLine.detach`,
    `unread`); the login is posted (`PostConsoleLogin`, the session
    started by `console.StartConsoleSession` with its recall), and the
    session's driver takes the keys. A refusal of the login is told
    with its text (`Refuse`) and the keys come back to a new dialog.
  - `hostKeyLine.Release` (a ReturnableLine) detaches the session's
    driver, puts its type-ahead first, and tells the dialog, which
    starts a new one with the cursor's column (K01's CR). corevms's
    `ReturnableLine.Release` now takes a `finish` function, so the line
    stops giving keys to the driver before the type-ahead is taken
    (no key can be lost between the two).
  - `runMultiuser`: with the key absent or false, `ConsoleReturns` on,
    the dialog the idle console's writer, a login at boot only for
    `--user` or `GOVAX_DEFAULT_USER`, and the dialog started with the
    line when no one is logged in. At the end, the dialog is stopped
    after the shutdown's lines are shown, and the line hung up if no
    session holds it. The interim `bootAccount` is gone.
  - The checks are still the remote ones (`CheckRemoteLogin`) until
    subtask 6, so an open account, a fresh SYSTEM among them, can't
    log in at the dialog yet.
  - Tests: `consolelogin_test.go` (a login and its type-ahead, a
    release with the column and a message at the idle console, a
    refusal, a failure, the input's end), race-clean;
    `TestMultiuserSignals` gives `--user SYSTEM`, and
    `TestMultiuserSignalsIdle` shuts down an idle console by signal
    after a Return started the dialog. A Return typed before govax
    takes the terminal raw is the host's line feed, which starts no
    dialog (`pressReturnForDialog` presses until one starts).
- Subtask 6 done, the console's rules:
  - corevms: `ConsoleLoginRecord` is `LoginRecord` with SYSTEM's
    DISUSER waived (D.6), the record coming back with the flag so that
    the login can say so; `BeginConsoleLogin` uses it for process 1
    (single-user govax, `machine/login.go`) and the console's sessions
    (`console.StartConsoleSession`). `CheckConsoleLogin` is
    `CheckRemoteLogin`'s counterpart: the waiver, AUTOLOGIN refused, an
    open account let in with no password (D.7), the decoy hash for an
    unknown username as before. `ConsoleNeedsPassword` tells the dialog
    whether to ask (an unknown username is asked, as VMS asks).
  - `GOVAX-W-DISUSER`, "SYSTEM is disabled and may log in only at the
    console" (the message style's one clause), written after the last logins' lines at a
    session's start (dclshell's `startInteractive`, by the process's
    UAF flags: only the console's SYSTEM can have DISUSER there), and
    by single-user govax after `checkLogin`, which takes the console's
    record now.
  - breakin: `Checker.CheckConsole` (D.5). Config's
    `ConsoleAuthenticate` (the console's rules) and `ConsoleExempt`
    (SYSTEM). For any other account, a try is refused while the pair
    of username and terminal (`_OPA0:`) is an intruder, as E01 found,
    counted in the database and not in the account. A TERMINAL record
    alone (unknown usernames at the console) refuses no one, as E03
    found: only the pair's own record (`refusedPair`) refuses a try
    there. SYSTEM is never refused
    under evasion; its tries are counted, and their events and alarms
    told, as anyone's.
  - corevms's intrusion records: a terminal source (`_OPA0:`) is
    shown by SHOW INTRUSION as VMS shows it (`TERM_USER` for the pair,
    `TERMINAL` for unknown usernames, E01 to E03), and its security
    alarms name it in a `Terminal` field rather than `Remote address`.
  - cmd/govax: `newChecker` gives the Checker both rule sets
    (`authenticator` takes the rules, `loginRules`), the dialog checks
    through `CheckConsole` and asks `ConsoleNeedsPassword`.
  - Tests: corevms's `TestCheckConsoleLogin`, `TestConsoleLoginRecord`,
    and `TestIntrusionsAtConsole`; breakin's `console_test.go`; cmd/govax's
    `TestCheckLoginDisabledSystem`, and at a pseudo-terminal,
    `TestConsoleLogins` (a fresh SYSTEM, open, logs in twice with a
    LOGOUT between and no `Password:`) and `TestConsoleDisabledSystem`
    (SYSTEM with DISUSER and a password: a wrong one refused, the
    right one let in with the warning), which fails with the remote
    rules in the dialog. A child govax takes a test's own
    authorization file through `withAuthorization`.
- Subtask 7 done, the operator's commands and histories:
  - D.11: at a returning console, the operator's commands (SET DEBUG,
    SET RADIX, SET EDITOR, SYSDEBUG, through dclshell's
    `OperatorOnly`) need SYSPRV among the session's current
    privileges, asked through the privilege gate (`ruleOperator`,
    commandRules' `OPERATOR`, so SET DEBUG PRIVILEGES traces it). The
    refusal is a message of its own, `%GOVAX-E-OPERPRIV, SET RADIX is
    an operator command and needs SYSPRV`, since NOTOPER's "use the
    console" is wrong for someone at it (a change to D.11's wording,
    govax's choice). The other sessions' NOTOPER is unchanged, and so
    is Phase 184's console (the key true), whose account is the one
    govax was started for.
  - D.13: `setConsoleRecall` takes the account govax was started for
    (`--user`'s, or none). The profile's host history files serve
    SYSTEM and that account only (`hostHistoryFor`); any other
    account's recall is its volume files with `vax.console.history`,
    else memory alone.
  - Tests: multitest's `TestConsoleReturnsOperatorPrivilege` (SYSTEM
    with SYSPRV and without, then ALICE at the console), cmd/govax's
    `TestHostHistoryFor`.
- Subtask 8 done, the interactive limit at the console (D.15):
  - console: `LoginAtConsole` is `StartConsoleSession` held to the
    limits (corevms's `CheckLoginLimits`, `checkLimits`), and the
    dialog logs in through it; the login at boot looks at none, as
    before. multitest's `Line.LoginAgain` logs in as the dialog does.
  - `errLoginsOff` (`loginsOff`) says `Logins are currently disabled;
    try again later` at every terminal, SSH's and the web's too; its
    condition stays LOGIN-F-LOGDISABL. The dialog writes it with a CR
    and ends (`Refuse`, subtask 4).
  - HELP SET LOGINS and USERS-GUIDE.md's three mentions say what the
    terminal shows.
  - Test: multitest's `TestConsoleReturnsLoginsOff` (ALICE refused at
    0, SYSTEM with OPER let in).
- Subtask 9 done, the tests' sweep:
  - The dialog moved from cmd/govax to `internal/consoledialog`, so that
    multitest runs the one cmd/govax runs: `Dialog` (`New`, `Run`,
    `Stop`, `Released`, `Write`, `Reading`) over a `Line` (`SetKeys`,
    `Detach`, `Unread`, `Write`), with its `Config` (the checks, the
    login, the shutdown, and `Waiting`, told when it begins to wait
    for a key). cmd/govax's `hostKeyLine` is a `Line`; its tests
    (`consolelogin_test.go`) stay there, for the line's side.
    `RefusalText` also takes a `LoginError` as its terminal shows it.
  - corevms: `DrivenVirtualLine` is a `Line` too (`Detach`, `Unread`),
    tells its `SetOnRelease` function each release, and holds the
    Terminal of the session on it (`HoldTerminal`, `Session`), nil
    once given back. `VirtualLine.Poke` calls the line's notification.
    `ScriptTerminal.SetDialog`: at a console with a dialog, WAIT INPUT
    asks the Terminal of whoever is logged in now, and between
    sessions the dialog (`Reading`).
  - multitest: `Options.ConsoleDialog` (no one logged in at the start,
    the dialog on a driven line, as cmd/govax runs it), `System.Console`
    (`Type`, `Output`, `Text`, `Reading`, `RunUntil`, `Drive`,
    `RunScript` with a script's passwords), and `System.Checker`, the
    one break-in Checker that StartWeb and the dialog share (both rule
    sets, as `newChecker`). `ShutDown` takes whoever is at the console
    now. The plan's names (`ConsoleLine`, `LoginConsoleDialog`) were
    taken or not needed: `Console` is the console with its dialog, and
    `LoginConsole` stays for `--user`'s path.
  - Tests (`consoledialog_test.go`): logins in turn as SYSTEM (open, no
    `Password:`) and ALICE with LOGOUTs between, nothing written while
    the console waits, the dialog after LOGOUT starting BEL LF (L01); a
    STOP from another session writing nothing at OPA0: and the next
    dialog starting BEL CR LF (K01); SYSTEM made an intruder from a
    network address and disabled, refused there and let in at the
    console with the warning; SHUTDOWN NODE with no one at the console,
    OPCOM's messages and the last line at the idle console; and a
    terminal script logging in, typing, and logging out there as two
    accounts. consoledialog's `TestReading`. The `nohup`-style starts
    are subtask 2's `notterminal_e2e_test.go`, and cmd/govax's pty
    tests already give `--user` or the key (subtask 5).
- Subtask 10 done, the oracle (multitest's `opa185oracle_test.go`):
  - `TestOPA185Oracle` replays the 13 cases after S00 piece by piece at
    a System with the console's dialog, as webline's oracle replays
    web180: a piece's keys typed, the system run until the console
    reads again, govax's answer held to the bytes VMS sent after them,
    a case's pieces joined (VMS's record splits output where the
    script typed). S00's setup is the test's: O185, O185N (open), H185
    (every privilege), the simh VAX's SYS$ANNOUNCE, and REPLY/DISABLE
    by a session at the console. The jobs' deeds are typed by H185 at
    another terminal at the piece where the record shows them
    (`opa185Events`: B01's to B03's REPLY/ALL, B04's REQUEST, K01's
    STOP); L02's keys are typed ahead (`opa185TypeAhead`); OPA185.COM's
    CLEAR, FLAGS, and LOGINS are done in Go or at another terminal, and
    its LATER, CALLOFF, WAIT, and the logs passed over. In a session
    only LOGOUT, SHOW INTRUSION, REPLY, SET LOGINS/INTERACTIVE=0, and
    WRITE are compared; a login's piece up to its first line feed. The
    node, times, LOGOUT/FULL's accounting, the broadcast's sender, the
    request's process, and OPCOM's bare LF are normalized.
  - What it found, fixed:
    - The owed line feed (`corevms/outq.go`, `drivenState.lfOwed`): a
      driven line's formatted write that ends CR LF sends the CR and
      owes the LF until more output comes, as VMS's driver ends a
      record. A record's end is a write's own last newline, as
      govax's writers and $QIO's carriage control end one; a program's
      own CR LF goes as it is (KEYPAD's script). LOGOUT's last line
      leaves the cursor on its row, and the next dialog's BEL LF
      starts there (L01, L03); a line given back drops the owed LF, a
      hang-up sends it, and Ctrl/O throwing a write away drops its
      LF. On the way: opr150's O10#1 is VMS's now (its difference
      gone, DEVIATIONS.md's "A line's end" resolved), and mu151's
      `moveLF`, the oracle's way of moving VMS's LF to govax's place,
      is gone too: the LF after "LSPIN STARTED" goes with the next
      output on both. tt143's R20 keeps its note: VMS echoes a key
      typed after a record on the record's row, govax after the owed
      LF. corevms's unit tests of the driver expect the owed LF.
    - SYS$ANNOUNCE's text ends with a line feed as the system keeps
      it, which logindialog wrote as an extra empty row; its lines are
      now each ended CR LF (the web's dialog too). The console's
      dialog takes the announcement when it starts, at the Return, not
      when the console was given back (consoledialog's `Run`).
    - The Return at `Password:` after a message there (the cursor at a
      row's start) is a line feed alone (B03; logindialog's
      `passwordKey`).
  - `opa185Differences`: B04, two OPCOM messages in a row in a
    session. VMS ends each message's last line with a bare LF and
    begins the next with the LF its record owes; govax's notice ends
    CR LF and begins on a row of its own with a CR. The screen's rows
    are the same.
- Subtask 11 done, the web listener's refusals told to the operator
  (D.16):
  - webline: `Problem` (`problem.go`), a refusal with its kind
    (`ProblemHost`, `ProblemOrigin`, `ProblemTLS`, `ProblemPending`),
    the client's address, and what was refused, told to
    `Config.Problem`, or as an Event's line with none. The unknown
    Host had no event before; it is reported now. The HTTP server's
    `ErrorLog` is read for the failed handshakes (`errorLog`,
    `tlsProblem`); the rest of what net/http logs is still dropped,
    and so is a handshake that ended in EOF, a browser's spare
    connection closed unused, which is no refusal (govax's choice).
  - corevms: `PostOperatorReport` (`report.go`), posted by any
    goroutine and sent by the machine with the security alarms: an
    OPCOM message of the NETWORK class (bit 6) while someone is logged
    in at the console (`operatorConsoleTerminal`), so REPLY/DISABLE
    hides it and OPERATOR.LOG keeps it; else the idle console's
    writer; else the report's fallback.
  - cmd/govax: `--verbose` (no key, no short form, refused without
    `--webserver`), and `webreport.go`'s messages: `GOVAX-W-WEBHOST`,
    `WEBORIGIN`, `WEBTLS` (with a reason for the common handshake
    failures, and Go's text only on `-GOVAX-I-CAUSE` with
    `vax.messages.cause`), `WEBBUSY`, each with a `-GOVAX-I-REASON`
    naming the key where one applies; the listener's other events as
    `%GOVAX-I-WEBEVENT, text`, one ident for them all where D.16's
    example had `WEBLOGIN` (the events are lines of text, not kinds).
    With no console the fallback is standard output, CR LF for the raw
    terminal. A headless system's log has the refusals as event lines,
    and with `--verbose` as the messages, a line each.
  - Tests: webline's `TestProblems`, `TestProblemsAsEvents`,
    `TestProblemTLS` (plain HTTP at HTTPS; an idle connection closed,
    no Problem), `TestTLSProblemLines`; corevms's `TestOperatorReport`
    (OPCOM at a session, NETWORK disabled, the idle console, the
    fallback); multitest's `TestConsoleDialogReports` (the idle
    console's rows, then OPCOM at SYSTEM's session); cmd/govax's
    `TestWebProblemLines`, `TestWebReportsQuiet` (no hooks without
    `--verbose`), `TestHeadlessWebRefusals` (the log's line, quiet and
    verbose), and `TestVerboseNeedsWebserver`.
- Subtask 12 done, the documents:
  - USERS-GUIDE.md: the first start (step 1: the console waits, Return
    and SYSTEM, LOGOUT leaving the system up), SYSTEM's password asked
    at the console once it has one (step 2), the console's messages
    while no one is logged in (step 6), step 8's LOGOUT; "A multiuser
    system"'s console bullet and its `--multiuser 0` example; a new
    "Logging in at the console" (the dialog, open accounts, the
    console's failures, SYSTEM never locked out and its
    `GOVAX-W-DISUSER`, SET LOGINS, LOGOUT and STOP, the histories by
    account), its SMITH example run on govax; "Shutting down" with the
    key's two consoles; the idle console at SHUTDOWN NODE's end; the
    operator's commands needing SYSPRV at the console
    (`GOVAX-E-OPERPRIV`); single-user govax's disabled SYSTEM; the
    recall section's note; the web server's **Refused requests** and
    `--verbose`; the command line table's `--user` and `--verbose`;
    the key's row.
  - HELP: LOGOUT's description, CONFIGURATION KEYS'
    `vax.console.logout.shutdown`, and GOVAX MULTIUSER (the console's
    logins, SYSTEM's, SHUTDOWN NODE, the web terminal no longer
    "unfinished", `--verbose`); the help library regenerated.
  - VAX-VMS-INTERNALS.md: 7.18's console as a terminal like the others
    (no login at boot, the dialog and its rules, the line given back,
    the idle console's writer, the key's console), the operator's
    commands' SYSPRV, the shutdown's LOGOUT, the operator's reports,
    multitest's `ConsoleDialog`; 7.20's Problems; 8.5's owed line feed.
  - DEVIATIONS.md: [Phase 184] "LOGOUT at a multiuser system's
    console" resolved and moved to DEVIATIONS-RESOLVED.md; a new
    [Phase 185] "Logins at the console" with what stays unconfirmed
    (SYSTEM by name, its other refusals, a refused try's count at the
    listeners, B04, R20's echo, govax's own reports and histories).
  - CLAUDE.md: `internal/consoledialog`, webline's `Problem`s, and
    multitest's `ConsoleDialog` and `Console` in the architecture map.
- Subtask 13 done, the author's hands-on check: every item of the
  checklist ran as expected (a boot with no `--user` and SYSTEM's
  login at Return; LOGOUT and another user's login; SHOW USERS from
  SSH; SYSTEM disabled by a guesser and let in at the console with the
  warning; `nohup` with the terminal closed; SHUTDOWN NODE with the
  console idle; a browser at an unknown host with and without
  `--verbose`, with and without a console session). The author: "I
  like the --verbose messaging, and the OPCOM messages were clear."
- Subtask 14 done, the close-out: PLAN.md's index row and summary, the
  candidate phase marked done, "Where things stand", CLAUDE.md's
  overview.
