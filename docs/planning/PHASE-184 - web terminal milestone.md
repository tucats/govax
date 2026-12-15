# Phase 184 — The web terminal: the milestone and close-out

**Status:** begun 2026-12-14; the survey (subtask 1) done, the probe
(subtask 2) next.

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
| DEVIATIONS.md [Phase 179] to [Phase 182]: govax's choices (TTW, one limit, a missing Origin; the dialog's unconfirmed points; the core's open points; the key table) | 179–182 | Stay open; the close-out (subtask 12) reviews each, and the security review (subtask 9) the dialog's |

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
web180 was: every case at OPA0:, a scratch account F184 made in setup
and removed by CLEANUP.

| Case | What it asks |
| ---- | ------------ |
| S00 | SYSGEN's LGI parameters; SHOW INTRUSION on an empty database (and DELETE/INTRUSION_RECORD of every record first, so it is empty); the account F184 made (no privileges) |
| F01 | Two wrong passwords for F184, then the right one: the banner's failure line; F$GETJPI's LOGIN_FAILURES; AUTHORIZE SHOW F184's `Login Fails:` from SYSTEM before and after |
| F02 | One wrong password, then a batch job as F184 (SUBMIT/USER), then a login: does the batch job's login reset the count? |
| F03 | F184 set DISUSER, a login with the right password, DISUSER cleared, a login: is the refusal a failure in the record? |
| F04 | F184 set DISREPORT, two failures, a login: no last-login and failure lines? |
| F05 | Ten failures, a login: the line at two digits (F184 becomes an intruder past LGI_BRK_LIM: the cases' order deletes its record between) |
| I01 | SHOW INTRUSION, /TYPE=SUSPECT, /TYPE=INTRUDER, /TYPE=ALL, /OUTPUT (the file typed), /NODE, /OLD after F01 to F05 |
| I02 | SHOW INTRUSION and DELETE/INTRUSION_RECORD as F184 (no SECURITY, no CMKRNL) |
| I03 | DELETE/INTRUSION_RECORD of a source that has no record, of `_OPA0:F184`, of `_OPA0:`; SHOW INTRUSION after each |
| H01 | SYSMAN SHUTDOWN NODE as F184 (no privileges); `/MINUTES_TO_SHUTDOWN=2` with SHUTDOWN$MINIMUM_MINUTES defined as 5 |
| H02 | SYSMAN SHUTDOWN NODE/MINUTES_TO_SHUTDOWN=8/REASON="PROBE 184"/REBOOT_TIME="later": SYSMAN's answer; SHOW LOGICAL SHUTDOWN$TIME; SHOW SYSTEM; every broadcast to the console with its time, for 7 minutes; at 5 minutes left, a logout and a login as F184 (refused?), then SYSTEM's login; the shutdown's process stopped and the logins restored (SET LOGINS/INTERACTIVE); SHOW LOGICAL SHUTDOWN$TIME after |
| H03 | *(Optional, the author's choice: it shuts the VAX down.)* SHUTDOWN NODE/MINUTES_TO_SHUTDOWN=0 as the last case: the console's lines to the end |

H02 takes about 9 minutes. Its cancelling is the risky part: if
stopping the shutdown's process doesn't stop it, the VAX shuts down,
and its RECOVER can't bring the console back; the author restarts simh.

### S.6 Decisions (proposed, for the probe to settle)

1. **The failure count is the record's.** uaf's record gains
   `LoginFailures` (VMS's LOGFAILS), written by the listeners' checks
   through `Config.Authenticate`'s caller in cmd/govax (a
   `WrongPassword` adds one; a `Refused` as the probe's F03 says). A
   successful interactive login reads it into `LastLogin` and clears it
   (BeginLogin's update, which already writes the time); the banner's
   line follows the last-login lines, both left out under DISREPORT.
   AUTHORIZE's SHOW and `JPI$_LOGIN_FAILURES` report it.
2. **The intrusion database is the System's.** breakin's database is
   given to corevms's System by cmd/govax (an interface in corevms,
   breakin staying a leaf), so DCL's SHOW INTRUSION and
   DELETE/INTRUSION_RECORD reach it; a single-user govax, with no
   listener, has an empty one. A source's class: a known username's
   failures at a listener are NETWORK, `ADDRESS::USERNAME`; the
   unknown usernames' from an address are NETWORK `ADDRESS::` (VMS's
   TERMINAL class names a terminal, and a listener's unit is a new one
   at each connection, so the address stands for the terminal); an
   IPv6 address is written in brackets. `/NODE` shows the one node's
   counts as VMS's example does; `/OLD`, VAX's pre-6.1 database, shows
   the same records (govax has one database). LGI_BRK_DISUSER is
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
   ends it.

## Subtasks (rewritten by the survey)

1. **The survey of what remains**: the earlier phases' follow-ups,
   DEVIATIONS.md's entries for the program, and the author's fit and
   finish for remote logins; subtasks rewritten. (done 2026-12-14)

*Fit and finish for remote logins* (added by the author, 2026-12-14):

2. **The probe** (`testdata/fit184`, S.5): its script, README, and
   probe file; run by the author at the simh VAX; its record read
   into S.6's decisions, which become firm.
3. **Login failures** (Decision 1): uaf's `LoginFailures`; the
   listeners' failures counted in the record; the banner's line,
   DISREPORT; AUTHORIZE SHOW's `Login Fails:`; `JPI$_LOGIN_FAILURES`
   and F$GETJPI's LOGIN_FAILURES. Tests in uaf, corevms, authorize,
   and a login through SSH and the web line after failures; an oracle
   of F01 to F05.
4. **SHOW INTRUSION and DELETE/INTRUSION_RECORD** (Decision 2): the
   database reachable from the System; the two commands in the grammar
   with VMS's privileges, qualifiers, layout, and messages;
   LGI_BRK_DISUSER; HELP's entries. Tests in breakin and dclcmd; an
   oracle of I01 to I03.
5. **SYSMAN SHUTDOWN NODE** (Decision 3): the command and its
   qualifiers in sysman.dcl and SYSMAN's help; the System's countdown,
   its broadcasts, SHUTDOWN$TIME, logins disabled, the queues stopped,
   the shutdown at 0; cancelling. Tests in sysman and multitest (a
   countdown on a fast clock, users told, a nonoperator refused, the
   system ended); an oracle of H01 and H02.

*The milestone and close-out:*

6. **Scripts through the browser** (Decision 17; the review wants
   them): a connection whose transport is the harness's browser, so a
   terminal script's keys are key events and its screen is the
   emulator's picture, its capture the bytes the page received; the
   EDT probes, `testdata/edt172`, and the script corpus run that way,
   and SCRIPTING.md's connections section says how. tools/look may run
   a terminal script in place of its own language (Phase 182's
   follow-up).
7. **The milestone**: items 1 to 3 as tests (multitest and the
   harness), at 24 × 80, 132 × 50, and 100 × 30.
8. **The multiuser mix**: the console, an SSH session, and two
   browsers at once; SHOW USERS, SHOW TERMINAL, WHAT; a tab closed
   mid-command; SHUTDOWN NODE with browsers and SSH connected, its
   warnings seen in each; failures from SSH and a browser counted
   together in SHOW INTRUSION.
9. **The security review** of the whole (as Phase 147's): the server,
   the dialog, the page (its CSP, no inline script, no third-party
   origin, nothing kept but settings), what an unprivileged web user
   reaches (as SSH's list; SHOW INTRUSION and SHUTDOWN NODE among the
   commands checked), and the resources a client can take (sshline
   under a client that stops reading, Phase 180's follow-up). Recorded
   in this doc; gaps fixed or logged.
10. **USERS-GUIDE.md and VAX-VMS-INTERNALS.md**: the chapter on the web
    terminal (starting it, the keys, the keypad, sizes, HTTPS and the
    certificate, running behind a proxy, what a browser keeps); login
    failures, SHOW INTRUSION, DELETE/INTRUSION_RECORD, and SHUTDOWN
    NODE where the guide covers logins, security, and SYSMAN; HELP's
    configuration keys; the internals' section on a terminal line
    reached by a browser, and on the break-in database.
11. **The author's hands-on check**: the milestone's item 6, and the
    fit and finish (a wrong password then a login in a browser; SHOW
    INTRUSION; a SHUTDOWN NODE/MINUTES=2 with a browser and SSH
    connected), with a checklist; results logged.
12. **The close-out**: PLAN.md's summary, CLAUDE.md, DEVIATIONS.md, the
    follow-up list ("Where things stand"), and candidate phases (VMS's
    virtual terminals, if the review left them for later;
    SYS$SYSTEM:SHUTDOWN.COM run by hand, if Decision 3 leaves it).

## Where things stand

The survey is done. Next is subtask 2, the probe: its script is to be
written, then run by the author at the simh VAX. H02 cancels a shutdown
in progress, and H03 (optional) shuts the VAX down; both need the
author's agreement.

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
