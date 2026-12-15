# Phase 184 — The web terminal: the milestone and close-out

**Status:** begun 2026-12-14; done 2026-12-15, which finished the web terminal program (Phases 179 to 184). "Where things stand" is the program's follow-up list.

This phase is part of the web terminal program (Phases 179 to 184).
The program's plan, survey, and decisions are in
[Phase 179](PHASE-179%20-%20web%20terminal%20plan%20and%20server.md);
this doc refines that plan's entry for Phase 184. Where the two differ,
this doc wins, and its progress log says why. The program's "Rules for
every commit" apply to every subtask here.

Subtask 1 is a survey. It takes the code as it stands when the phase
begins, gathers the earlier phases' follow-ups, and rewrites the
subtasks before any other work starts.

## Goal

The program's milestone (Phase 179's "The milestone") passes: VMS's
login dialog in the browser; the EDT milestone session typed into the
browser giving VMS's screens at 24 × 80 and the hand-worked ones at
other sizes; the core and vtscreen agreeing over every stream; the
console, SSH, and browsers working at once; a security review of the
whole; and the author's hands-on check. The documents describe the web
terminal for its users and for the next developer.

Added by the author at the phase's start (2026-12-14), from what the
testing of Phases 180 to 183 turned up: **fit and finish for remote
logins**. A system manager of a govax reached by SSH and browsers gets
what VMS gives one: an account's login failures counted and reported
at its next login, the break-in database shown and cleared (SHOW
INTRUSION, DELETE/INTRUSION_RECORD), and SYSMAN's SHUTDOWN NODE, a
shutdown announced to the users minutes ahead.

## The survey (subtask 1, 2026-12-14)

### S.1 The earlier phases' follow-ups

From each "Where things stand" (Phases 179 to 183) and DEVIATIONS.md's
entries for the program ([Phase 179] to [Phase 182]):

| Follow-up | From | Where it goes |
| --------- | ---- | ------------- |
| An account's login failures aren't counted, so a login after one isn't told "N failures since last successful login" (web180's D03) | 180 | Subtask 3 |
| sshline under a client that stops reading: its channel's writes wait on SSH's window, as the web line's waited on TCP's | 180 | Subtask 9 (the resources a client can take) |
| tools/look has its own small script language; scripts through the browser may let it run terminal scripts | 182 | Subtask 6 |
| EDT's milestone through the browser, the multiuser mix, the security review of the page, USERS-GUIDE.md's section finished | 183 | Subtasks 7 to 10 |
| DEVIATIONS.md [Phase 179] to [Phase 182]: govax's choices (TTW, one limit, a missing Origin; the dialog's unconfirmed points; the core's open points; the key table) | 179–182 | Stay open; the close-out (subtask 13) reviews each, and the security review (subtask 9) the dialog's |

Phase 179's own follow-ups (the refusals' form, `Server.Close`'s close
frame) and Phase 182's (`received` capped, the plain page) were done in
Phases 179 and 183.

### S.2 Login failures: what govax has

- **Where a password is checked.** Only at the network listeners: SSH
  (`internal/sshline`) and the web line (`internal/webline`'s
  `dialog.go`), both through the one `breakin.Checker` cmd/govax makes
  (`listener.go`'s `newChecker`), whose `Config.Authenticate` gives
  `OK`, `WrongPassword`, `UnknownUser`, or `Refused`. The console's
  session is logged in without a password, and a batch job, a detached
  process (RUN/DETACHED/AUTHORIZE, Phase 174), and a subprocess ask for
  none.
- **The authorization file** (`internal/uaf`) keeps the last
  interactive and non-interactive logins' times, but no failure count
  (`uaf/doc.go`: "no access times or login failure counts yet").
  AUTHORIZE's SHOW writes `Login Fails:     0` always
  (`authorize/report.go`), and $GETJPI's `JPI$_LOGIN_FAILURES` is 0
  (`corevms/login.go`'s `LastLogin`).
- **The banner's last-login lines** are `LastLogin.LastLoginText`
  (corevms), written by dclshell's `dclsession.go`; the DISREPORT flag
  is in uaf's flag names but nothing reads it.
- **What VMS does** (the *Guide to System Security*, 6.0, 3.4.2, and
  web180's record): the account's record counts its login failures,
  "an incorrect password ... the only source of login failure that is
  counted"; the next successful login writes, after the last-login
  lines, `<BEL><BEL><BEL>        1 failure since last successful login`
  ("2 failures" in the guide's example), and resets the count. The
  last-login and failure lines are suppressed together (DISREPORT).
  Open for the probe: whether a batch job's login resets the count;
  whether a refused login (DISUSER, an expired account) with the right
  password counts in the record (it counted toward break-in, web180);
  the line's form at 10 and more; F$GETJPI's LOGIN_FAILURES in the
  session; AUTHORIZE's `Login Fails:` before and after.

### S.3 The break-in database: what govax has

- **`internal/breakin`** keeps sources (an address and a username, or
  an address and "" for every username with no account), each with a
  count, an expiration, and an evasion's end: the rules of the guide's
  5.7.9 (LGI_BRK_LIM, LGI_BRK_TMO, LGI_HID_TIM), held by
  `breakin_test.go`. The database lives in the Checker, which only
  cmd/govax holds; nothing in DCL can see it.
- **The thresholds are configuration items already**: `vax.sysgen.lgi_brk_lim`,
  `lgi_brk_tmo`, and `lgi_hid_tim` (corevms's `sysgen.go`, F$GETSYI's
  items), defaulting to the guide's 5 and 300 seconds and an
  unconfirmed 300. VMS's rules are known (the guide, the DCL
  Dictionary's SHOW INTRUSION, web180's record), so no threshold of
  govax's own is needed. LGI_BRK_TERM (count by terminal and username,
  or username alone) and LGI_BRK_DISUSER (set DISUSER on an account
  that becomes an intruder) aren't kept.
- **SHOW INTRUSION** (DCL Dictionary, DCLII-336; the guide's 5.7.9)
  needs SECURITY; `/TYPE=ALL|SUSPECT|INTRUDER`, `/OUTPUT`, `/NODE`
  (a cluster's per-node counts), `/OLD` (VAX's kernel-mode database
  before 6.1). VMS 7.1 wrote (web180's record, case 78):

      Intrusion       Type       Count        Expiration         Source
      --------------  ---------  -----  -----------------------  --------------------
         TERMINAL     INTRUDER      9   14-DEC-2026 15:43:01.33  _OPA0:
         TERM_USER    SUSPECT       1   14-DEC-2026 15:40:23.01  _OPA0:W180

  The classes and their sources: NETWORK `node::username`, TERMINAL
  `terminal:`, TERM_USER `terminal:username`, USERNAME `username` (a
  detached process's creator). An empty database is
  `%SHOW-F-NOINTRUDERS, no intrusion records match specification`
  (DELETE/INTRUSION_RECORD's example 6, after a DELETE; the probe sees
  SHOW's own).
- **DELETE/INTRUSION_RECORD source** (DCLI-156) needs CMKRNL and
  SECURITY; `/NODE`. Not in govax's grammar.
- **A network login's source.** The simh VAX allows a login only at
  OPA0: (it has no license), so no probe sees a remote login's record.
  The manuals' NETWORK class, `node::username`, is the nearest: a
  govax listener's source is a host address and a username.

### S.4 Shutdown: what govax has

- **The shutdown itself** (Phase 145, Decision 7; `corevms/shutdown.go`,
  `dclshell/shutdown.go`): asked for by the console's LOGOUT (with its
  question), LOGOUT/SHUTDOWN, the end of the console's input, or
  SIGTERM/SIGHUP; the other sessions are sent
  `%GOVAX-I-SHUTDOWN, the system is shutting down` as a SHUTDOWN-class
  broadcast, deleted, the batch jobs ended, SYS$MANAGER:SYSHUTDWN.COM
  run, the console's session deleted, govax ends. No warning ahead,
  and only the console's operator can ask for it.
- **What it can build on**: broadcasts of class SHUTDOWN (Phase 150,
  REPLY/SHUTDOWN), SET LOGINS/INTERACTIVE (`corevms/interactive.go`'s
  `SetInteractiveLimit`), the system logical name table, SYSMAN
  (`internal/sysman`, Phase 164: DISKQUOTA, SET PROFILE, DO, SPAWN; its
  grammar `sysman.dcl`, its help `sysmanhelp`), and the system loop's
  timers.
- **What VMS does** (*VMS System Manager's Manual*'s SYSMAN reference,
  "SHUTDOWN NODE", in the docs folder's "VMS SYSAdmin II.pdf", 7-125
  to 7-128): requires SETPRV, or CMKRNL, EXQUOTA, LOG_IO, OPER, SYSNAM,
  SYSPRV, TMPMBX, and WORLD. Qualifiers `/AUTOMATIC_REBOOT`,
  `/CLUSTER_SHUTDOWN`, `/DISABLE_AUTOSTART=n`, `/INVOKE_SYSHUTDOWN`
  (the default), `/MINUTES_TO_SHUTDOWN=n` (0 by default; at least
  SHUTDOWN$MINIMUM_MINUTES if that system logical is defined),
  `/POWER_OFF`, `/REASON=text`, `/REBOOT_CHECK`, `/REBOOT_TIME=time`,
  `/REMOVE_NODE`, `/SAVE_FEEDBACK`, `/SPIN_DOWN_DISKS`. SYSMAN answers
  `%SYSMAN-I-SHUTDOWN, SHUTDOWN request sent to node`, and the
  shutdown runs in a subprocess of the SMISERVER process, so its
  operator may log out. In order: broadcasts at decreasing intervals
  telling users to log off; SHUTDOWN$TIME defined; at 6 minutes or
  less, nonoperator logins disabled; at 1 minute, the queues and the
  queue manager stopped; at 0, SYS$MANAGER:SYSHUTDWN.COM; the user
  processes stopped; volumes dismounted; the operator log closed;
  `SYSTEM SHUTDOWN COMPLETE - USE CONSOLE TO HALT SYSTEM`. The
  manual's broadcast:

      SHUTDOWN message on NODE21, from user SYSTEM at NODE21$0PA0: 12:00:00:20
      NODE21 will shut down in 15 minutes; back up later. Please log off NODE21.
      SOFTWARE UPGRADE

  Open for the probe: the schedule of the warnings and their exact
  text at VMS 7.1 (the minutes left, `/REBOOT_TIME`'s words, the
  reason's line, the broadcast's header for a non-clustered node);
  what a nonoperator sees at a refused login in the last 6 minutes;
  the process that runs it (SHOW SYSTEM) and whether stopping it
  cancels the shutdown; SHUTDOWN$TIME's form; SHUTDOWN$MINIMUM_MINUTES's
  refusal; the refusal without privileges; the console's last lines.
  The procedure SYS$SYSTEM:SHUTDOWN.COM is DIGITAL's text, so it isn't
  read (the clean-room rule); its output is the probe's to record.

### S.5 The probe (subtask 2)

`testdata/fit184`, run by `govax probe` at the author's simh VAX, as
web180 was: every case at OPA0:. Two scratch accounts are made in S00:
F184, an ordinary user whose failures are counted, and H184, with every
privilege, which does the system manager's part, so that SYSTEM logs in
only in S00 and CLEANUP. A helper procedure, `FIT184.COM`, typed in by
S00, clears F184's break-in records between cases (so that it never
passes LGI_BRK_LIM), lists the processes, and cancels a shutdown in
progress. The README has the details.

| Case | What it asks |
| ---- | ------------ |
| S00 | SYSGEN's LGI parameters; SET LOGINS; SHOW INTRUSION before the cases; SHOW SYSTEM; the accounts and the helper made |
| F01 | Two wrong passwords for F184, then the right one: the banner's failure line; F$GETJPI's LOGIN_FAILURES; AUTHORIZE's `Login Fails:` before and after |
| F02 | One wrong password, then a batch job as F184 (SUBMIT/USER), then a login: does the batch job's login reset the count? |
| F03 | F184 set DISUSER, a login with the right password, DISUSER cleared, a login: is the refusal a failure in the record? |
| F04 | F184 set DISREPORT, two failures, a login: no last-login and failure lines? Is the count reset? |
| F05 | Ten failures (five, the record deleted, five), a login: the line at two digits |
| I01 | SHOW INTRUSION, /TYPE=SUSPECT, /TYPE=INTRUDER, /TYPE=ALL, /NODE, /OLD, /OUTPUT, with a TERM_USER suspect and a TERMINAL intruder |
| I02 | SHOW INTRUSION and DELETE/INTRUSION_RECORD as F184 (no SECURITY, no CMKRNL) |
| I03 | DELETE/INTRUSION_RECORD of a source that has no record, of `_OPA0:F184`, `OPA0:`, `_OPA0:`; SHOW INTRUSION after each and on an empty database |
| H01 | SYSMAN SHUTDOWN NODE with only OPER; and with SHUTDOWN$MINIMUM_MINUTES 15 and `/MINUTES_TO_SHUTDOWN=10`: refused? (cancelled at once if not) |
| H02 | SYSMAN SET ENVIRONMENT to the local node (so that SMISERVER runs the shutdown), SHUTDOWN NODE/MINUTES_TO_SHUTDOWN=8/REASON="PROBE 184"/REBOOT_TIME="later": SYSMAN's answer; SHUTDOWN$TIME; the processes; the warnings in 30-second steps; H184 logs out, F184 (no OPER) tries to log in about 4 minutes before the shutdown, H184 logs in again; the shutdown cancelled and watched past its time. If SET ENVIRONMENT asks no password (it fails), the shutdown is the session's subprocess, and the session stays logged in |
| H03 | SHUTDOWN NODE/MINUTES_TO_SHUTDOWN=2 run to its end with H184 logged in, after the cleanup; then EXIT at simh's `sim>`: the run ends there |

A 0-minute shutdown is recorded already: the simh connection's
DISCONNECT ends every run with one, and web180's capture ends with its
warning, `SIMVAX will shut down in 0 minutes; back up later.  Please
log off node SIMVAX.`, the reason on the next line, the shutdown run by
the session's subprocess `SYSTEM_1`, and the console's `SYSTEM SHUTDOWN
COMPLETE - use console to halt system`.

H02 takes about 10 minutes. Its cancelling is the risky part: if
stopping the shutdown's process doesn't stop it, the VAX shuts down,
and the author restarts simh (the README's cleanup by hand). H03 ends
the run, so neither CLEANUP nor the connection's DISCONNECT runs after
it, and it does CLEANUP's work first. The author agreed to both
(2026-12-14).

### S.6 Decisions (settled by the probe's three runs)

1. **The failure count is the record's.** uaf's record gains
   `LoginFailures` (VMS's LOGFAILS), written by the listeners' checks
   through `Config.Authenticate`'s caller in cmd/govax (a
   `WrongPassword` adds one; a `Refused` as the probe's F03 says). A
   successful interactive login reads it into `LastLogin` and clears it
   (BeginLogin's update, which already writes the time); the banner's
   line follows the last-login lines, both left out under DISREPORT.
   AUTHORIZE's SHOW and `JPI$_LOGIN_FAILURES` report it.
   *The first run (fit184's README):* a wrong password counts, and so
   does a DISUSER account's login with the right password (so
   `Refused` counts, the other refusals unconfirmed); the line is
   `<BEL><BEL><BEL>` and eight spaces, then `N failures since last
   successful login` (`1 failure`), after the last-login lines or the
   welcome; the login resets the record's count, and the session's
   LOGIN_FAILURES keeps the count before it; DISREPORT leaves out the
   last-login and failure lines, and still resets the count. *The
   second run:* a batch login doesn't reset it (the job's
   LOGIN_FAILURES is the count too).
2. **The intrusion database is the System's.** breakin's database is
   given to corevms's System by cmd/govax (an interface in corevms,
   breakin staying a leaf), so DCL's SHOW INTRUSION and
   DELETE/INTRUSION_RECORD reach it; a single-user govax, with no
   listener, has an empty one. A source's class: a known username's
   failures at a listener are NETWORK, `ADDRESS::USERNAME`; the
   unknown usernames' from an address are NETWORK `ADDRESS::` (VMS's
   TERMINAL class names a terminal, and a listener's unit is a new one
   at each connection, so the address stands for the terminal); an
   IPv6 address is written in brackets. *The first run:* SHOW
   INTRUSION's layout, `/TYPE`, `/OUTPUT`, and messages are VMS 7.1's
   (README); `/NODE` isn't a qualifier at 7.1, so govax has none;
   `/OLD`, VAX's pre-6.1 kernel database, is accepted and shows the same
   records (govax has one database; VMS's showed different counts and
   NULs). Without SECURITY both commands are `%SYSTEM-F-NOSECURITY`.
   DELETE/INTRUSION_RECORD matches a record's source exactly as SHOW
   writes it, says nothing when it deletes,
   `%SECSRV-E-NOSUCHINTRUDER` or `%SECSRV-E-CIADBEMPTY` when it can't,
   and leaves `$STATUS` 1 either way. VMS listed TERMINAL before
   TERM_USER whatever their order in time; govax lists by class
   (TERMINAL, TERM_USER, NETWORK, USERNAME), then by source
   (unconfirmed). LGI_BRK_DISUSER is
   added (`vax.sysgen.lgi_brk_disuser`, 0 by default, as VMS's);
   LGI_BRK_TERM isn't (a network source has no terminal to drop).
3. **SHUTDOWN NODE is SYSMAN's**, the countdown the System's: SYSMAN
   checks the privileges, the minimum, and the qualifiers, and asks the
   System for a shutdown at a time with its reason and reboot time; the
   System's timer broadcasts VMS's warnings (class SHUTDOWN) on the
   probe's schedule, defines SHUTDOWN$TIME, sets the interactive limit
   to 0 for nonoperators at 6 minutes, stops the queues at 1, and at 0
   runs the shutdown that exists (Phase 145), with VMS's last lines at
   the console. If the probe shows a process doing it, govax shows one
   too, and stopping it cancels as VMS's does. `/AUTOMATIC_REBOOT`,
   `/CLUSTER_SHUTDOWN`, `/DISABLE_AUTOSTART`, `/POWER_OFF`,
   `/REBOOT_CHECK`, `/REMOVE_NODE`, `/SAVE_FEEDBACK`, and
   `/SPIN_DOWN_DISKS` are accepted and change nothing (govax can't
   reboot itself, and has no cluster or AUTOGEN), each logged in
   DEVIATIONS.md. govax ends at the end, as the console's LOGOUT
   ends it. *The first run:* without the privileges, SYSMAN answers at
   once `%SYSMAN-I-NODERR, error returned from node SIMVAX` /
   `-SYSTEM-F-NOPRIV`; under SHUTDOWN$MINIMUM_MINUTES it says the
   request was sent and nothing follows; the shutdown is a subprocess
   of the session (`H184_1`; no SMISERVER runs on the simh VAX); a
   2-minute one warned at 2, 1, and 0 minutes, a minute apart, in
   VMS's form (README), and nothing was seen at the 1-minute mark. The
   schedule from more minutes, SHUTDOWN$TIME, the logins disabled at
   6, `/REBOOT_TIME`'s text, and cancelling wait for the second run
   (H02). *The second run:* SHUTDOWN$TIME is an executive-mode system
   name, the request's time plus the minutes; the first warning comes
   at once, `/REBOOT_TIME`'s text after `back up` (`back up at noon.`),
   and at 12 minutes without `Please log off node SIMVAX.`; SYSMAN's
   environment set to the local node changes nothing (the shutdown is
   still the session's subprocess), and the session's logout ends the
   shutdown, SHUTDOWN$TIME left defined. So govax's shutdown belongs to
   the session that asked for it, and ends with it. *The third run:*
   warnings at 12 and 6 minutes, nothing between (with the 2-minute
   one's 2, 1, 0: halving the time left, a minute at least; unconfirmed
   below 6); `Please log off node NODE.` joins the line from 6
   minutes, when the interactive limit goes to 0; stopping the
   subprocess cancels the shutdown, leaving SHUTDOWN$TIME and the
   limit as they are. **Settled for subtask 5:** the countdown is a
   subprocess of the requesting process, named as VMS's
   (`USERNAME_n`), so SHOW SYSTEM shows it, and STOP or the session's
   logout cancels it as on VMS; a nonoperator's refusal while the
   limit is 0 is govax's existing SET LOGINS rule (the simh VAX's one
   login couldn't try one).

## Subtasks (rewritten by the survey)

1. **The survey of what remains**: the earlier phases' follow-ups,
   DEVIATIONS.md's entries for the program, and the author's fit and
   finish for remote logins; subtasks rewritten. (done 2026-12-14)

*Fit and finish for remote logins* (added by the author, 2026-12-14):

2. **The probe** (`testdata/fit184`, S.5): its script, README, and
   probe file (written 2026-12-14); run by the author at the simh VAX
   (three runs); its record read into S.6's decisions, which become
   firm. (done 2026-12-14)
3. **Login failures** (Decision 1): uaf's `LoginFailures`; the
   listeners' failures counted in the record; the banner's line,
   DISREPORT; AUTHORIZE SHOW's `Login Fails:`; `JPI$_LOGIN_FAILURES`
   and F$GETJPI's LOGIN_FAILURES. Tests in uaf, corevms, authorize,
   and a login through SSH and the web line after failures; an oracle
   of F01 to F05. (done 2026-12-14; the F cases' sessions replayed at
   govax are subtask 7's)
4. **SHOW INTRUSION and DELETE/INTRUSION_RECORD** (Decision 2): the
   database reachable from the System; the two commands in the grammar
   with VMS's privileges, qualifiers, layout, and messages;
   LGI_BRK_DISUSER; HELP's entries. Tests in breakin and dclcmd; an
   oracle of I01 to I03. (done 2026-12-14; I01 to I03's sessions
   replayed at govax are subtask 7's)
5. **SYSMAN SHUTDOWN NODE** (Decision 3): the command and its
   qualifiers in sysman.dcl and SYSMAN's help; the System's countdown,
   its broadcasts, SHUTDOWN$TIME, logins disabled, the queues stopped,
   the shutdown at 0; cancelling. Tests in sysman and multitest (a
   countdown on a fast clock, users told, a nonoperator refused, the
   system ended); an oracle of H01 and H02. (done 2026-12-14; the
   queues aren't stopped at 1, nothing having been seen there, and the
   oracle is the warnings' text held to every capture's, and the
   multitest cases H01 to H03's rules; H02 and H03's sessions replayed
   at govax are subtask 7's)

*The milestone and close-out:*

6. **Scripts through the browser** (Decision 17; the review wants
   them): a connection whose transport is the harness's browser, so a
   terminal script's keys are key events and its screen is the
   emulator's picture, its capture the bytes the page received; the
   EDT probes, `testdata/edt172`, and the script corpus run that way,
   and SCRIPTING.md's connections section says how. tools/look may run
   a terminal script in place of its own language (Phase 182's
   follow-up). (done 2026-12-14; the library's `web-govax`, TRANSPORT
   BROWSER; edt166 to edt171's oracles, edt172's milestone, and the
   corpus pass through Chrome; Safari's run waits for the hands-on
   check, its automation not drawing while the author was away)
7. **The milestone**: items 1 to 3 as tests (multitest and the
   harness), at 24 × 80, 132 × 50, and 100 × 30; and fit184's F, I,
   and H cases replayed at govax through a dialog that asks for
   passwords (subtask 6's connection), as far as govax can run them.
   (done 2026-12-15; item 1 by webline's browser oracles, item 2 by
   multitest's TestBrowserEDT172Milestone and TestBrowserEDT172Sizes,
   item 3 Phase 181's TestVT100CrossCheck; fit184's S00 to H01 by
   TestBrowserFit184, H02 and H03 left to multitest's shutdown tests)
8. **The multiuser mix**: the console, an SSH session, and two
   browsers at once; SHOW USERS, SHOW TERMINAL, WHAT; a tab closed
   mid-command; SHUTDOWN NODE with browsers and SSH connected, its
   warnings seen in each; failures from SSH and a browser counted
   together in SHOW INTRUSION. (done 2026-12-15; sshline's
   `TestMix184`, in Chrome; leaving the page now hangs the line up)
9. **The security review** of the whole (as Phase 147's): the server,
   the dialog, the page (its CSP, no inline script, no third-party
   origin, nothing kept but settings), what an unprivileged web user
   reaches (as SSH's list; SHOW INTRUSION and SHUTDOWN NODE among the
   commands checked), and the resources a client can take (sshline
   under a client that stops reading, Phase 180's follow-up). Recorded
   in this doc; gaps fixed or logged. (done 2026-12-15; "The security
   review" below: a hang-up no longer waits on a client that has
   stopped reading, over SSH or the web)
10. **USERS-GUIDE.md and VAX-VMS-INTERNALS.md**: the chapter on the web
    terminal (starting it, the keys, the keypad, sizes, HTTPS and the
    certificate, running behind a proxy, what a browser keeps); login
    failures, SHOW INTRUSION, DELETE/INTRUSION_RECORD, and SHUTDOWN
    NODE where the guide covers logins, security, and SYSMAN; HELP's
    configuration keys; the internals' section on a terminal line
    reached by a browser, and on the break-in database. (done
    2026-12-15; USERS-GUIDE.md's "The web server" gains what the
    browser keeps and running behind a proxy, the tutorial the web
    listener, section 6 SHOW INTRUSION and DELETE/INTRUSION_RECORD;
    VAX-VMS-INTERNALS.md's new 7.20, "Logins from a browser")
11. **The author's hands-on check**: the milestone's item 6, and the
    fit and finish (a wrong password then a login in a browser; SHOW
    INTRUSION; a SHUTDOWN NODE/MINUTES=2 with a browser and SSH
    connected), with a checklist; results logged. (done 2026-12-15; the
    browser tests under Safari, multitest's fixed by the harness's keys
    (the log); the checklist passed in Safari and Chrome)
12. **The console's LOGOUT behind a key** (the author's, at the
    hands-on check): LOGOUT and LOGOUT/SHUTDOWN at a multiuser
    system's console shut the system down only when
    `vax.console.logout.shutdown` is present and true; otherwise they
    are refused (GOVAX-E-USESYSMAN), the operator sent to SYSMAN's
    SHUTDOWN NODE, which warns the users. The key is for testing and
    debugging. (done 2026-12-15)
13. **The close-out**: PLAN.md's summary, CLAUDE.md, DEVIATIONS.md, the
    follow-up list ("Where things stand"), and candidate phases (VMS's
    virtual terminals, if the review left them for later;
    SYS$SYSTEM:SHUTDOWN.COM run by hand, if Decision 3 leaves it; a
    LOGOUT at OPA0 that leaves the system up, the console waiting for
    Return and a login, as VMS's does, the author's request at subtask
    12). (done 2026-12-15)

## The security review (subtask 9, 2026-12-15)

The whole web terminal as it stands at the program's end, with the
fit and finish of this phase. Phase 180's review of the server and the
dialog ("The security review" in its doc) is the base: its table's
items are still tests, and pass. This review adds the page, the
commands an unprivileged user reaches over each listener, and the
resources a client can hold. Each item is listed with what holds it
(tests in `internal/webline` unless another package is named).

| Item | What holds it |
| ---- | ------------- |
| Phase 180's list: HTTPS, the key file, origins, no cookies, the headers, proxies, methods, the limits before login, oversized frames, guessing across listeners, the password never echoed nor kept, net/http and crypto/tls in webline alone | Phase 180's table, unchanged; `TestPage` and `TestHTTPS` for the headers |
| The page: no script or style written in it, no style or handler attributes; nothing naming another origin; no HTML or code made from a string (innerHTML, eval, Function), nothing fetched; nothing kept in the browser but the settings in localStorage (no cookies, session storage, IndexedDB, caches, or service worker) | `TestPageFiles` (new; each kind of breach planted once to see it fail); the policy in a browser, `TestBrowserPage` (no errors) |
| Leaving the page ends the session, even where the browser keeps the page to go back to | `TestBrowserReconnect` (subtask 8's fix) |
| What an unprivileged account reaches at a web terminal: the host's gate (host files, SPAWN/HOST, EDIT/HOST, a container's MOUNT and INITIALIZE, a host default), the operator's commands (SET RADIX, SET EDITOR, SYSDEBUG, ASM), privileges not authorized, the break-in database (SHOW INTRUSION, DELETE/INTRUSION_RECORD: NOSECURITY), the logins and the shutdown (SET LOGINS: NOOPER; SYSMAN's SHUTDOWN NODE: SYSMAN-F-NOOPER), other users' processes, AUTHORIZE | `TestWebUnprivileged` (new); sshline's `TestSSHUnprivileged`, Phase 184's four commands added |
| One Checker for both listeners, in a whole system: failures by SSH and in a browser one record | sshline's `TestMix184` |
| A client that stops reading: the hang-up | `TestSlowReader`, sshline's `TestSlowReader` (below) |

**Found and fixed: a hang-up waiting on the client.** govax hangs a
line up on the machine's goroutine: a logout, STOP, the idle limit, a
shutdown. Both listeners wrote to the client there. The SSH line sent
the exit status and closed its channel, and a client that had stopped
reading its socket held that write until the network gave up: the
keep-alive couldn't end it, the hang-up having claimed the line first,
so the whole system stopped, for good. The web line wrote the state and
the close frame within each write's deadline, the keep-alive's limit,
so the system stopped for up to 90 seconds a write. Now neither waits:
the farewell is written on a goroutine of its own, and the connection
is closed closeGrace (2 seconds) after the hang-up, whatever the client
has done, which ends every write still waiting, the session's output's
among them (`sshline/line.go`'s and `webline/line.go`'s `close`).
sshline's `TestSlowReader` (a client that stops reading its channel,
then one that stops reading its socket) and webline's (now with the
default limit) fail without the change and pass with it, under `-race`
too. The session's output itself still waits on its client, at the
driver's high-water mark, as output to a VMS terminal held by Ctrl/S
waits: only that session waits, and the line's loss or hang-up ends
it.

**Accepted, and why.**

- The page keeps what it has sent and received (8 MiB each) in its own
  memory for the test hook (`govaxTerminal.sent`), the password typed
  at the dialog among it. It is the tab's alone: nothing is written to
  the browser's storage, and only the page's own scripts can read it,
  the policy allowing no other script and the page's opener policy no
  other window. It goes with the tab.
- Plain page requests (not WebSockets) are not counted against
  MaxPending: each is bounded by the header timeout (10 seconds) and
  the idle timeout (60 seconds), the page's files fitting in the
  network's buffers, so a slow reader of them holds its connection a
  minute at most. The host's limit on open files bounds their number,
  as for any HTTP server.
- Behind a reverse proxy that `vax.web.proxy` doesn't name, every
  browser comes from the proxy's address. The failures of usernames with
  no account count together by address, as VMS's do, so a guesser's
  evasion of them would refuse every login through the proxy. That is
  VMS's rule for a terminal server too; the user's guide (subtask 10)
  tells an operator behind a proxy to name it.
- SYSTEM, or any account with OPER, can shut the system down from a
  browser with SHUTDOWN NODE, as from any VMS terminal; the warnings
  reach every terminal (`TestMix184`).

## Where things stand

Done 2026-12-15, and with it the web terminal program (Phases 179 to
184): a multiuser govax given `--webserver` serves a VT100 written from
scratch in plain JavaScript, VMS's login dialog runs in the line, and
EDT, the scripts, and the probes work through a real browser, in Chrome
and Safari; the author's hands-on check passed. Remote logins have
VMS's login failures, break-in database (SHOW INTRUSION,
DELETE/INTRUSION_RECORD), and SHUTDOWN NODE, and the console's LOGOUT
shuts down only with `vax.console.logout.shutdown` true. The
follow-ups:

- **Candidate phases** (PLAN.md's list): VMS's virtual terminals (a
  closed tab or a dropped SSH connection keeping its session,
  `DISCONNECT`, the reconnection dialog); a LOGOUT at OPA0 that leaves
  the system up, the console waiting for Return and a login (the
  author's request at subtask 12); SYS$SYSTEM:SHUTDOWN.COM run by hand,
  VMS's questions in front of the same countdown.
- **DEVIATIONS.md** [Phase 179] to [Phase 184] stay open. Each is
  govax's choice where no manual or probe settled the point: the units
  (TTW, one limit, a missing Origin), the dialog's unconfirmed keys and
  limits, the VT100 core's readings of the User Guide, the key table,
  the page's own behavior (paste, reconnecting, the keypad), and
  fit184's unconfirmed rules. The ones a probe at the simh VAX could
  settle: the dialog's (a username over 32 characters, the control keys
  at `Username:`, a failure's wait), SHOW INTRUSION's order within a
  class, which refusals count as failures, and SHUTDOWN NODE's schedule
  between 6 and 0 minutes from more than 2. A new entry, "LOGOUT at a
  multiuser system's console", records the console's LOGOUT, which
  differs from VMS's until the candidate phase.
- **Safari's browser tests** pass, but a run now and then loses a test
  or two at "starting the browser" or at a screenshot of the wrong
  size, Safari's window not drawn (covered by others); run again, they
  pass. Safari must not be running when they start (browsertest's
  doc.go). `TestMix184` needs two browsers at once, so it skips under
  Safari, which allows one WebDriver session.
- **console's TestControlY_levelZero/CONTINUE** spun for minutes in
  the close-out's full run (2026-12-15), stopped by hand: its two
  Ctrl/Y's are 50 ms apart on a timer, and under the full suite's load
  the second came while DCL was still taking the first, so CONTINUE
  resumed the endless image with nothing to stop it (the stacks showed
  the machine in the image, both keys sent). It passes alone (the
  package in 71 s, the test ×3). Its second Ctrl/Y should wait for
  DCL's prompt, not a timer. Not this program's, nor caused by it.
  *(Resolved 2026-12-15, after the close-out: the test's input, a
  `cueReader`, types the first Ctrl/Y until DCL reads its Ctrl/Y level
  and the second from CONTINUE's line until DCL reads again, a key and
  a read never interleaving; 8 copies × 25 runs at once pass.)*
- **multitest's host directory**: a script run at a whole system whose
  device name is lost (as Safari's dropped `$` did) writes its files in
  the package's directory, the tests' working directory; 100 were left
  there before subtask 11's fix. Giving multitest's systems a scratch
  working directory would keep a failing run from leaving files in the
  tree.

## Progress log

### 2026-12-14

- Planned with the program (Phase 179's doc).
- The author added three items at the phase's start, "fit and finish
  for remote logins", noticed during the program's testing: login
  failures counted and reported as VMS does (web180's D03), SHOW
  INTRUSION (the rules VMS's, or a reasonable guess with the
  thresholds as configuration items), and SYSMAN's SHUTDOWN NODE with
  /MINUTES_TO_SHUTDOWN's warnings. They are subtasks 3 to 5, ahead of
  the milestone so that the multiuser mix, the security review, the
  documents, and the hands-on check cover them, with a probe before
  them (subtask 2); the author offered to run one.
- Subtask 1, the survey (S.1 to S.6). The intrusion rules are VMS's
  own, from the *Guide to System Security* (5.7.9), the DCL
  Dictionary, and web180's record; their thresholds are
  `vax.sysgen.lgi_brk_lim`, `lgi_brk_tmo`, and `lgi_hid_tim` already,
  so no new configuration item is needed but LGI_BRK_DISUSER's.
  SHUTDOWN NODE is from the *System Manager's Manual*'s SYSMAN
  reference ("VMS SYSAdmin II.pdf", 7-125); its warnings' schedule and
  text are the probe's. The original subtasks 2 to 8 are now 6 to 12,
  each widened to take in the new commands.
- The author agreed to H02 and H03, and asked for the probe script.
  Subtask 2's script written: `testdata/fit184` (`fit184.script`,
  `fit184.probe`, `FIT184.COM`, README.md), 12 cases, checked by `govax
  probe --check`. Changed from the survey's plan: a second scratch
  account, H184, with every privilege, does the system manager's part,
  so that the cases never log SYSTEM in or out behind the script
  engine's back, and so that SYSMAN's SET ENVIRONMENT, which asks the
  user's password, can be answered by the script (TYPE PASSWORD is a
  login dialog's alone). H01's refusals are asked far enough ahead
  (30 and 10 minutes) to be cancelled if VMS takes them. H03 runs a
  2-minute shutdown to its end rather than a 0-minute one, since every
  run's DISCONNECT records a 0-minute one already (web180's capture).
- The probe's first run (the author, 2026-12-14; `vax/fit184.capture`):
  12 cases passed. Read into the README's "What VMS answered" and S.6:
  Decisions 1 and 2 settled. Two cases asked nothing. F02's batch job
  stayed pending on a stopped SYS$BATCH, so F02 now starts the queue for
  it and stops it again (/NEXT). H02's `WAIT MATCH "NODE=(...)"`
  matched the first part of the line to arrive (`SIMV`), so SYSMAN's
  environment named no node and its shutdown was refused; the pattern
  now ends at a `;` the command writes after the name. The lesson for
  scripts: a WAIT MATCH whose pattern can match a prefix of what is
  coming must end on something that marks the end. H02 is now 12
  minutes (are warnings a minute apart above 10?), falls back to SYSMAN's
  default environment when the local node's can't run a shutdown (no
  SMISERVER runs on the simh VAX), and then stays logged in, showing
  SET LOGINS every 30 seconds.
- The probe's second run (S00, F02, H02; `vax/fit184b.capture`): a
  batch login doesn't reset the failure count (Decision 1 settled).
  H02's shutdown, with SYSMAN's environment the local node, was still
  the session's subprocess, and ended when H184 logged out 34 seconds
  in: only the first warning came. H02 now stays logged in with its
  shutdown, for a third run (S00 and H02).
- The probe's third run (S00, H02; `vax/fit184c.capture`): the session
  stayed with its 12-minute shutdown. Warnings at 12 and 6 minutes;
  `Please log off` from 6, with the interactive limit 0; stopping the
  subprocess cancelled it. Decision 3 settled; subtask 2 done.
- Subtask 3, login failures. uaf's record has `LoginFailures`
  (`login_failures` in the JSON, left out when 0) and
  `File.NoteLoginFailure`, up to a word's 65535; `FlagDISREPORT`.
  cmd/govax's `authenticator` counts a failure in the host file under
  its lock (`noteLoginFailure`) when corevms's `RemoteCheck.Failed`
  says so: a wrong password, or an account refused whatever the
  password. `BeginLogin` clears the count at an interactive login,
  after `Previous` has read it into `LastLogin.LoginFailures`, which
  `JPI$_LOGIN_FAILURES` reports; `LastLoginText` adds VMS's line after
  the last-login lines and gives nothing under DISREPORT; `UndoLogin`
  puts the count back. AUTHORIZE SHOW's `Login Fails:` is the count.
  Tests: uaf's `TestLoginFailures`, corevms's `TestLoginFailures` and
  `TestFit184FailureLines` (the formatter held to each of the six
  failure lines in the three captures), authorize's
  `TestLoginFailsReport`, cmd/govax's `TestAuthenticator` (counted for
  a wrong password and for DISUSER, not for an unknown user), and
  webline's `TestWebLoginFailures` (two wrong passwords in the dialog,
  then the banner's line and LOGIN_FAILURES through a whole system,
  and no line at the login after). SSH's banner is the same session's
  (PostLogin), its count the same authenticator's. The F cases'
  sessions themselves can't run at govax yet: the probe logs out of
  the console and in again through VMS's dialog with passwords, which
  a govax connection doesn't type; they join subtask 7, after subtask
  6's connection. The unconfirmed choices are DEVIATIONS.md's
  "[Phase 184] Login failures".
- Subtask 4, SHOW INTRUSION and DELETE/INTRUSION_RECORD. breakin's
  Checker gives its database (`Records`, `Delete`); an intruder's
  expiration is now its evasion's end, not the later of that and its
  failures' window: the DCL Dictionary says SHOW INTRUSION shows when
  the evasion ends, and VMS 7.1's intruders (fit184's I01, web180's)
  expired LGI_HID_TIM after they became ones, while web180b's TERMINAL
  SUSPECT with 4 failures expired 20 minutes after its first, as the
  guide's cumulative window has it. corevms's System holds the database
  through an interface (`SetIntrusionDatabase`; `intrusion.go`'s
  `Intrusions`, `IntrusionSource`, `DeleteIntrusionRecord`), which
  cmd/govax's `newChecker` sets to its Checker; with no listener it is
  empty. dclcmd's `intrusion.go` has the commands, privileges as rules
  (`SHOW INTRUSION`, `DELETE/INTRUSION_RECORD` refused as
  `SS$_NOSECURITY` with the message's bit, %X10002934, as VMS's image
  left it; CMKRNL's own rule), SHOW-F-NOINTRUDERS (%X107880BC), and
  SECSRV's two messages with `$STATUS` SS$_NORMAL itself.
  console.dcl has `SHOW INTRUSION [/TYPE] [/OUTPUT] [/OLD]` (no
  `/NODE`, as at 7.1) and `DELETE/INTRUSION_RECORD source`; HELP has
  both. LGI_BRK_DISUSER is `vax.sysgen.lgi_brk_disuser` (0 or 1, 0 by
  default), `SYI$_LGI_BRK_DISUSER` and F$GETSYI's; cmd/govax's
  `checkerAlarm` sets DISUSER in the account at an evasion's start
  (`disableIntruder`). USERS-GUIDE.md's break-in section and key table
  say so, and mention login failures. Tests: breakin's `TestRecords`
  and `TestCheckerRecords`; corevms's `TestIntrusionSource` and
  `TestIntrusions`; dclcmd's `TestIntrusionLayout` (the line format
  held to each of VMS's records in fit184's, web180's, and web180b's
  captures, the heading too); multitest's `TestIntrusionCommands` (the
  commands at a whole system over a real Checker, as the operator and
  as an unprivileged user); cmd/govax's `TestBreakinDisuser`;
  machine's `TestSysgenBrkDisuser`. The unconfirmed choices are
  DEVIATIONS.md's "[Phase 184] The intrusion database".
- Subtask 5, SYSMAN SHUTDOWN NODE. sysman.dcl has `SHUTDOWN NODE` and
  every qualifier of the manual's; `internal/sysman/shutdown.go` checks
  the privileges (SETPRV, or all eight; `NODERR` and `-SYSTEM-F-NOPRIV`
  otherwise, H01), SHUTDOWN$MINIMUM_MINUTES (the request "sent" and
  nothing done), and /MINUTES_TO_SHUTDOWN, then calls the Utility's
  `Shutdown`, and answers `%SYSMAN-I-SHUTDOWN` (a new SYSMAN message,
  at the list's end). dclshell's `startNodeShutdown` spawns the
  countdown (NL: in and out, /NOWAIT, named as SPAWN names it, so
  `SYSTEM_1`) and gives its CLI a task, `subprocessCLI.task`, which
  `runInterpreter` runs in place of reading commands: `countDown`
  defines SHUTDOWN$TIME (executive mode, the request's time plus the
  minutes), and for each warning sets the interactive limit to 0 from
  6 minutes, sends it (corevms's `WarnOfShutdown`, REPLY/ALL/SHUTDOWN/
  BELL with the header's terminal `NODE Batch`, ReplyRequest's new
  `From`), and waits as WAIT does for the next
  (`NextShutdownWarning`, halving the minutes left); at 0,
  `ShutdownMessages` (the audit server's alarm, then "USER_1, NODE
  shutdown was requested by the operator." from the asker), then
  `RequestNodeShutdown` and the hold. The shutdown that exists
  (Phase 145) then runs with three differences: no `%GOVAX-I-SHUTDOWN`
  notice, SYSHUTDWN.COM left out under /NOINVOKE_SYSHUTDOWN,
  OperatorShutdown not saying again who asked, and the console's
  `<HT>SYSTEM SHUTDOWN COMPLETE - use console to halt system` last.
  A minute is the System's `ShutdownMinute` (a test's shorter). STOP
  of the subprocess or the asker's logout unwinds the task at its wait
  and cancels the shutdown, SHUTDOWN$TIME and the limit left as they
  are. Single-user govax refuses it, `%GOVAX-E-ONLYMULTI` (new).
  SYSMAN's HELP has `SHUTDOWN NODE`; USERS-GUIDE.md has "Shutting down
  with warnings: SHUTDOWN NODE" and a row in SYSMAN's table. Tests:
  corevms's `TestNextShutdownWarning`, `TestShutdownWarningCaptures`
  (the text held to each of the 12 warnings in the probes' captures,
  fit184's six, the 6-minute one wrapped at 80 columns, and the
  connections' 0-minute ones), and `TestShutdownWarningText`; sysman's
  `TestShutdownNode` (the refusals and the minimum, single-user);
  multitest's `TestShutdownNode` (a 7-minute shutdown on a 60 ms
  minute: an OPER-only user refused, warnings at 7, 4, 2, 1, and 0 with
  their headers, SHOW SYSTEM's `SYSTEM_1`, SHUTDOWN$TIME, OPCOM's
  lines, the limit 0, the user logged out with no notice, the console's
  last line) and `TestShutdownNodeCancel` (the minimum, STOP, and the
  asker's logout, each leaving the system up past its time). The
  unconfirmed choices are DEVIATIONS.md's "[Phase 184] SHUTDOWN NODE";
  Phase 145's entry notes it.
- Subtask 6, scripts through the browser. termscript's connections take
  `TRANSPORT BROWSER ["url"]` (`TransportBrowser`, `Connection.URL`; its
  TARGET GOVAX), and the library has `web-govax.connection`, which logs
  in by vms.inc's dialog. A terminal may answer the host itself
  (`SelfAnswerer`): Pump then notes the model's replies in the capture
  without feeding them. browsertest's `Terminal` (`terminal.go`) is the
  page as a script's terminal: a KEY or TYPE's bytes decoded back into
  key presses by the modes the page is in (`keySteps`, followed from the
  bytes it received in a vtscreen of its own: DECCKM counts only under
  DECKPAM, as the VT100's keys do), its Output the test hook's
  `received`, Resize by `ResizeScreen` (the window sized by the page's
  cell, step by step), HangUp the page left for about:blank, and
  `Restart` for a script after another at the same page. Given a `Host`
  it knows when govax reads: the line's Terminal's read armed and output
  drained, the machine idle, and the keys and bytes counted at both ends
  equal (webline's `KeysReceived`, `BytesSent`; corevms's
  `TerminalHolder` gives a line its Terminal). multitest's `web.go`
  (`StartWeb`, `SetPassword`, `RunInBackground`) puts a whole system
  behind a web listener. govax's own binary can't drive a browser:
  `govax script` and `govax probe` refuse the transport (`--check`
  still loads it), naming `go run ./tools/look -script FILE`, which runs a
  terminal script at a fresh govax by web-govax and leaves its capture
  and a last screenshot (its SYNCs text waits, govax being another
  process). Two bugs the browser found: a key webline counted before the
  driver had it, and a machine still flagged idle after a key's wake-up,
  so that a script typed after a Ctrl/Y before DCL had taken it (edt166's
  C02, Q03, B06 through the browser). webline now counts a key once it
  is pushed, and `System.Wake` clears the idle flag, as
  `ScriptTerminal.Feed` did for the console. And one harness bug:
  Chrome's output went through pipes, which a helper process could hold
  open after the browser ended, so a test's end waited minutes; it goes
  to a scratch file now. Tests: termscript's `TestConnectionBrowser`,
  `TestSelfAnswerer`; browsertest's `TestKeySteps`; multitest's
  `TestBrowserScript` (LOGIN's dialog, SHOW TERMINAL, Ctrl/Y, SET SIZE 100
  30, the keypad, LOGOUT; the page's picture the model's),
  `TestBrowserEDT172Milestone` (the files and VMS's capture as
  `TestEDT172Milestone` holds them), `TestBrowserEDT166Oracle` to
  `TestBrowserEDT171Oracle` (the oracles made to take a runner,
  `oracleRun`), and `TestBrowserScriptCorpus` (each capture byte for
  byte but the console's first output); tools/look's
  `TestLoadTerminalScript`. SCRIPTING.md's connections section and
  tools/README.md say how.

### 2026-12-15

- Subtask 7, the milestone. **Item 1**, the login dialog in a browser:
  webline's oracles are made to type at a connection (`oracleConn`):
  their own WebSocket, or a browser's page (`oracle_browser_test.go`,
  `pageConn`), each piece's keys key events (browsertest's `PressKeys`,
  now exported) and govax's answer read from the bytes the page
  received; the page's screen at the end is vtscreen's of the same
  bytes. `TestBrowserWeb180Oracle`, `TestBrowserWeb180bOracle`, and
  `TestBrowserConn177Oracle` pass. web180's K02 begins a dialog with
  Ctrl/C, which the page, after a session's end, took for nothing: it
  now connects again on Return, Ctrl/C, Ctrl/Y, or Ctrl/Z, sending that
  key first, as VMS's dialog begins on each (main.js's `LOGIN_KEYS`;
  USERS-GUIDE.md and Phase 183's doc say so). **Item 2**: the milestone
  at 24 × 80 was subtask 6's; `TestBrowserEDT172Sizes` runs
  edt172s.script at 132 × 50 and 100 × 30, each SET SIZE the window
  resized, its hand-worked EXPECTs met. **Item 3** is Phase 181's
  `TestVT100CrossCheck`. **fit184** at govax through the browser,
  `TestBrowserFit184`: the probe's own script with the sources
  deleted the browser address's, no key delay, and LGI_BRK_LIM 6; a
  queue manager and SYS$BATCH stopped for F02. Each case's facts are
  held to VMS's: all match but I01's and I03's INTRUDER lines (SUSPECT
  at 6). It runs in 41 seconds. To run it: the browser Terminal's
  session ends only at govax's shutdown (a page after a logout takes a
  Return, as a VMS terminal does); multitest's `StartWeb` gives the
  system a host authorization file and cmd/govax's authenticator (the
  file read at each try, a failure counted in the account) and the
  System its intrusion database with the LGI_BRK rules; webline's
  Config has `Connected` (each line as its connection begins, so a
  harness counts a failed dialog's keys) and a Line `DialogReading`
  (the dialog waits for a key), from which `Web.Reading` answers before
  a login and after a hang-up. The replay found SHOW LOGICAL of a
  wildcard that matched nothing writing no `%SHOW-S-NOTRAN`, and the
  system and group tables' /FULL headers without `,system` and `,group`:
  both VMS 7.1's now (console's `TestShowLogical_tableListing`), a job
  table's quota still not shown (DEVIATIONS.md's "[Phase 184] SHOW
  LOGICAL/FULL's headers, and fit184 at a web terminal").
  browsertest's Close now gives `ErrKilled` when Chrome had to be
  killed, which `ForTest` logs: under the whole suite's load Chrome may
  take over 10 seconds to close, which isn't what a test tests.
- Subtask 8, the multiuser mix: sshline's `TestMix184`
  (`mix184_test.go`), one system on the host's clock, as a multiuser
  govax's always is, with the operator at the console, BOB by SSH, and
  SYSTEM and ALICE each at a page in a Chrome of their own (the test
  skips under Safari, one WebDriver session at a time); the SSH server
  is given the web listener's Checker (multitest's `Web.Checker`), as
  cmd/govax gives every listener the one. CAROL's wrong password at a
  page and by SSH is one SUSPECT, `127.0.0.1::CAROL`, count 2. SHOW
  TERMINAL at each is its own unit (OPA0:, TTA0:, TTW0:, TTW1:); SHOW
  USERS and WHAT (installed /PRIVILEGED=WORLD, its verb by SET COMMAND)
  at each see every user. ALICE's page left in the middle of a `WAIT
  00:10:00` must delete her process, and didn't: Chrome keeps a page it
  leaves to go back to (its back/forward cache) with its WebSocket open,
  so the line never dropped. The page now closes its connection on
  `pagehide` (connection.js's `close`), as a terminal switched off
  drops its line; webline's `TestBrowserReconnect` checks it (failing
  without the change), and USERS-GUIDE.md says that going to another
  page ends the session as closing the tab does. ALICE logs in again in
  the same browser; SYSTEM's `SHUTDOWN NODE/MINUTES_TO_SHUTDOWN=2` is
  warned of at the console, by SSH, and at both pages, at 2, 1, and 0
  minutes; at its end the loop stops (multitest's `RunInBackground` now
  stops at a shutdown asked for, and returns a channel closed when it
  has), the listeners close (`Web.Close`), the system shuts down, the
  console's last line is VMS's, the SSH session ends, and both pages
  show "shutdown". Under the instruction-count clock multitest uses by
  default, the idle processes' CPU times grew with the clock's jumps to
  the next timer; a multiuser govax always has the host's clock, and on
  it they don't, so the test runs on it.
- Subtask 9, the security review ("The security review" above).
  `TestPageFiles` holds the page's files to what the review found
  (nothing inline, no other origin, no HTML or code from strings,
  nothing kept but the settings); `TestWebUnprivileged` is SSH's list
  of an unprivileged account's commands at a web terminal, with SHOW
  INTRUSION, DELETE/INTRUSION_RECORD, SET LOGINS, and SYSMAN's SHUTDOWN
  NODE, which `TestSSHUnprivileged` gains too: each refused (EDIT/HOST
  NOTREMOTE at a web line, which has no host terminal to relay an
  editor to). Phase 180's follow-up, sshline under a client that stops
  reading, found the hang-up waiting on the client: for good over SSH
  (the exit status written on the machine's goroutine, the keep-alive
  unable to end it), up to 90 seconds a write over the web. Both lines
  now write their farewell on a goroutine and close the connection
  closeGrace after the hang-up; sshline's new `TestSlowReader` and
  webline's, tightened to the default limit, fail without the change.
  Phase 180's other follow-up, Server.Close and a pending connection,
  was Phase 183's.
- Subtask 10, the documents. USERS-GUIDE.md: "The web server" loses
  its "still being tested" note and gains "What the browser keeps"
  (the settings only; the session's bytes in the tab's memory) and
  "Behind a proxy" (the WebSocket passed on; `vax.web.proxy`,
  `vax.web.hosts`, `vax.web.origins`, and `vax.web.insecure` as the
  proxy needs them; why an unnamed proxy makes every browser one
  break-in source); the getting-started walk-through's listener step
  adds `--webserver`; its "Users and their sessions" said govax had no
  SHOW INTRUSION, and now names it and DELETE/INTRUSION_RECORD; the
  security checklist and "Security of a multiuser system" cover the web
  server; section 6 has SHOW INTRUSION and DELETE/INTRUSION_RECORD
  (their example the mix's); LGI_BRK_LIM's row, and its HELP
  CONFIGURATION KEYS text (helplib.hlb rebuilt), count browsers'
  failures with SSH's. The web terminal chapter's other parts (starting
  it, the keys, the keypad, sizes, HTTPS and the certificate) were
  Phases 179 to 183's, and SHUTDOWN NODE's and the login failures'
  subtasks 3 to 5's. VAX-VMS-INTERNALS.md: a new 7.20, "Logins from a
  browser" (the listener, a WebSocket as a line, the dialog before the
  login, the page, hang-ups and writes), 7.20 to 7.22 moved on by one;
  7.19's break-in paragraph now the whole database (suspects and
  intruders, LGI_BRK_DISUSER, the System's intrusion database for SHOW
  INTRUSION, the account's count) and its hang-up not waiting on the
  client; 7.18 has SHUTDOWN NODE; 7.23's list no longer says there is no
  SHOW INTRUSION.
- Subtask 11, the author's hands-on check, begun. The author ran the
  browser tests under Safari: browsertest's and webline's passed;
  multitest's (the EDT oracles, edt172, fit184, the script corpus)
  failed, every one. Safari refuses the driver's sessions when it is
  already running (its user's), so it must be quit first; browsertest's
  doc.go and safari.go say so. The cause of the failures: every `$`,
  `*`, `@`, `(` a script typed was lost (`SYS$SYSDEVICE` reached DCL as
  `SYSSYSDEVICE`), so each script's files went to the host's default
  directory, `internal/multitest`, and nothing after matched. Safari's
  WebDriver, given a shifted character on the digit row with Shift held
  (as pressActions holds it, keys.go's table saying the key is
  shifted), gives the page a dead key (key "Dead", code "Unidentified"),
  which types nothing; without Shift, the character with code
  "Unidentified". Pressing the digit with Shift held gives the page
  what a person's keyboard does (`$`, Digit4, shiftKey). webDriverKey
  now presses a Digit code's key as its digit, but with Ctrl held:
  CTRL/@ and CTRL/^ give the page nothing as Ctrl, Shift, and the
  digit, and their key as Ctrl, Shift, and the character (webline's
  TestBrowserKeys found it, and TestWebDriverKeys now checks both). The other shifted
  characters (letters, `?`, `~`, `_`, `{`) came through as themselves
  and are unchanged. TestBrowserKeys typed every printable character
  but counted the page's key events, never their keys; it now checks
  each one's key (10 failures without the change), and
  TestWebDriverKeys checks `$`'s actions. Webline's Safari tests never
  typed a shifted digit, which is why they passed. The 100 files the
  two failed runs left in `internal/multitest` were removed. With the
  change, multitest's browser tests pass under Safari (389 s), and
  browsertest's and webline's still do, Chrome's too. A run now and
  then loses a test or two at "starting the browser"
  (`requestAnimationFrame` never ran) or at a screenshot of the wrong
  size, and passes when run again: Safari's window not drawn, as when
  other windows cover it (doc.go says to leave it uncovered).
- Subtask 11 done: the author's hands-on check passed (the milestone's
  item 6 in Safari and Chrome: EDT with the Mac's keypad and the
  on-screen one, a resized window, copy and paste; a wrong password
  then a login in a browser, "1 failure"; SHOW INTRUSION and
  DELETE/INTRUSION_RECORD; SHUTDOWN NODE/MINUTES_TO_SHUTDOWN=2 with a
  browser and SSH connected; a tab sent to another page and back).
- Subtask 12, added by the author at the hands-on check: LOGOUT at a
  multiuser system's console ends every session at once, its users told
  only that the system is shutting down, where SHUTDOWN NODE warns them
  minutes ahead. So the console's LOGOUT, with or without /SHUTDOWN,
  now shuts the system down only when `vax.console.logout.shutdown` is
  present and true (dclshell's `LogoutShutsDown`), a key for testing
  and debugging; otherwise it is refused before the privilege check
  and any question, the session staying logged in:
  `%GOVAX-E-USESYSMAN, LOGOUT can't shut down the system - use SYSMAN
  SHUTDOWN NODE`, with `-GOVAX-I-REASON, vax.console.logout.shutdown
  isn't true`. A single-user govax's LOGOUT, a user's, and EXIT at the
  console (which never ended the session there) are unchanged, and so
  are the host's signals and the end of the console's input. multitest
  gains `Options.ConsoleLogout`, set by the tests of that LOGOUT
  (TestConsoleSession, TestConsoleLogoutShutdown and its Jobs,
  TestShutdown, TestShutdownSiteProcedure, TestShutdownOperatorLog,
  TestMilestone, sshline's TestSSHMilestone); the new
  TestConsoleLogoutRefused holds the default. cmd/govax's end-to-end
  tests give the govax they run the key for that run only
  (`withSettings`, `GOVAX_TEST_SETTINGS`, applied with
  `settings.SetDefault`, the author's suggestion, so no profile is
  written). HELP LOGOUT, HELP CONFIGURATION KEYS, USERS-GUIDE.md (the
  walk-through's shutdown is SHUTDOWN NODE; "Shutting down"; the key's
  row), and VAX-VMS-INTERNALS.md 7.18 say so. The author's second
  request, a LOGOUT at OPA0 that leaves the system up, the console
  waiting for Return and a login as VMS's does, is a phase of its own
  (the console's login is checked before boot by cmd/govax, and the
  system loop ends when the console session's process goes): a
  candidate for the close-out's list.
- Subtask 13, the close-out. PLAN.md: the phase index's row, the
  program's heading done, summaries of Phases 182, 183, and 184 beside
  179's to 181's, and two candidate phases (a LOGOUT at OPA0 that
  leaves the system up; SYS$SYSTEM:SHUTDOWN.COM by hand); VMS's virtual
  terminals were already there. DEVIATIONS.md: each of the program's
  entries reviewed and left open (govax's choices; the ones a probe
  could settle listed above); [Phase 182]'s key entry gains Safari's
  shifted digits; a new [Phase 184] entry for the console's LOGOUT.
  The earlier docs' follow-ups marked where they were written: Phase
  179's status (planned and done 2026-12-14, the program done with
  Phase 184) and its Phase 180 item, Phase 182's tools/look item, and
  Phase 183's hand-off. webline's browser_test.go's SA4006 (a session
  assigned and never used) fixed. CLAUDE.md names the program done.
  The full suite: 117 packages pass; console's
  TestControlY_levelZero/CONTINUE hung under the load, a timing race
  in the test (the follow-ups), and the package passes alone.
- After the close-out, at the author's request: the race in console's
  TestControlY_levelZero/CONTINUE fixed (the follow-ups). A Ctrl/Y
  typed while DCL reads its Ctrl/Y level is that read's, dropped when
  the handler returns, so the second key can't be typed as DCL takes
  CONTINUE's line (tried first: the image ran on); it is typed every
  10 ms from then until DCL's next read, under the reader's lock.
