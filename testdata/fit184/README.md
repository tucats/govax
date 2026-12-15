# fit184 — login failures, the break-in database, and SHUTDOWN NODE

Phase 184's probe (`docs/planning/PHASE-184 - web terminal
milestone.md`, subtask 2, the survey's S.5), to be run on VMS 7.1 on
the author's simh VAX. It records what the phase's fit and finish for
remote logins is held to:

- an account's login failures, counted in its record and reported at
  its next login (`N failures since last successful login`);
- the break-in database: SHOW INTRUSION and DELETE/INTRUSION_RECORD,
  their qualifiers, privileges, and messages;
- SYSMAN's SHUTDOWN NODE: its refusals, its warnings to users and
  their schedule, SHUTDOWN$TIME, the logins it disables, the process
  that runs it, and a shutdown run to its end.

The simh VAX's VMS has no license, so it allows logins only at the
console, OPA0:, and every case is there.

| Case | What it asks |
| ---- | ------------ |
| S00 | VMS's version; `SYSGEN SHOW/LGI`; SET LOGINS; SHOW INTRUSION before the cases; any SHUTDOWN$ logical names; SHOW SYSTEM; SYS$BATCH; `REPLY/DISABLE`; the accounts F184 and H184 made; the helper `FIT184.COM` and F02's batch job typed in |
| F01 | Two wrong passwords for F184, then its login: the banner's line; F$GETJPI's LOGIN_FAILURES and LAST_LOGIN_I; AUTHORIZE's `Login Fails:` before and after |
| F02 | One failure, then a batch job's login as F184 (SUBMIT/USER, SYS$BATCH started for it and stopped again), then an interactive one: does the batch job clear the count? |
| F03 | F184 DISUSER, a login with the right password, DISUSER cleared, a login: is the refusal a failure in the record? |
| F04 | F184 DISREPORT, two failures, a login (no last-login or failure lines?), the count after it, a login with the flag clear |
| F05 | Ten failures (five, the break-in record deleted, five), then a login: the line at two digits |
| I01 | One failure for F184 and six for NOBODY184 (no account): SHOW INTRUSION, `/TYPE=SUSPECT`, `/TYPE=INTRUDER`, `/TYPE=ALL`, `/NODE`, `/OLD`, `/OUTPUT` |
| I02 | SHOW INTRUSION and DELETE/INTRUSION_RECORD as F184, with neither SECURITY nor CMKRNL |
| I03 | DELETE/INTRUSION_RECORD of a source with no record, of `_OPA0:F184`, `OPA0:`, `_OPA0:`; SHOW INTRUSION after each, and on an empty database |
| H01 | SYSMAN SHUTDOWN NODE with only OPER (30 minutes ahead), and with SHUTDOWN$MINIMUM_MINUTES 15 (10 minutes ahead): refused? (each cancelled at once if not) |
| H02 | `MCR SYSMAN SHUTDOWN NODE/MINUTES=12/REASON="PROBE 184"/REBOOT_TIME="at noon"`; the session stays logged in (the shutdown is its subprocess), SET LOGINS every 30 seconds, the warnings with their times; the shutdown cancelled (FIT184.COM's CANCEL) about 5 minutes before it and watched past its time |
| H03 | SHUTDOWN NODE/MINUTES_TO_SHUTDOWN=2 run to its end, with H184 logged in: the last warnings, OPCOM's messages, the console's last lines; then EXIT at simh's `sim>` |

## What the run changes on the VAX

- Two accounts, made in S00 and removed at the end (by H03, or by
  CLEANUP if the run stops before it), with their identifiers and the
  directory SYS$SYSDEVICE:[F184], which both use as SYS$LOGIN:
  - **F184**, UIC [176,4] (a UIC's group is octal), password
    `F184R7KQ2W`, no privileges: the account whose failures are
    counted, its wrong password `WRONGPW184`;
  - **H184**, UIC [176,5], password `H184M2RW8T`, every privilege: the
    system manager's part (AUTHORIZE, SHOW INTRUSION, SYSMAN, the
    helper), so that SYSTEM logs in only in S00 and CLEANUP.
  The passwords are made up for the probe.
- `SYS$SYSDEVICE:[F184]FIT184.COM`, the helper (`FIT184.COM` here,
  typed in by S00): SAVE (the interactive limit kept in `FIT184.DAT`),
  SHOW and FLAGS (F184's record), CLEAR (F184's break-in records
  deleted, its flags cleared), LIST (every process), CANCEL (a
  shutdown in progress stopped: any process named SHUTDOWN..., and any
  subprocess of SMISERVER or of the session running it; SET LOGINS
  back to the saved limit; SHUTDOWN$TIME deassigned).
- Break-in records at the console: F184's (`_OPA0:F184`), deleted
  between cases so that F184 never passes LGI_BRK_LIM, and I01's
  TERMINAL intruder (`_OPA0:`), deleted by I03. web180 found that an
  intruder record at OPA0: refused no login there.
- OPCOM's messages are off at the console from S00 (`REPLY/DISABLE`,
  so that the security alarms the failures raise stay out of the
  dialogs) until H02, which turns them on to record what the operator
  sees.
- **H02 starts a real shutdown**, 8 minutes ahead, and cancels it about
  4 minutes in, before the 1-minute mark stops the queues. If stopping
  its process doesn't stop it, VMS shuts down at the 8 minutes: restart
  simh, log in as SYSTEM, and run the cleanup by hand (below).
- **H03 shuts VMS down**, and ends simh. The run ends with it: neither
  CLEANUP nor the connection's DISCONNECT runs afterwards, so H03 does
  CLEANUP's work first.

## Running it

From the repository root, through your simh connection (in your profile
root's `connections/`):

    go run ./cmd/govax probe --connection simh testdata/fit184

govax asks SYSTEM's password, boots VMS, and runs the cases on their
own; the session is `vax/fit184.capture`. The run takes about 40
minutes: S00 types the helper in (a key every 50 ms), H02 takes about
14 minutes, and H03 about 4. `govax probe --check testdata/fit184`
loads it without running anything.

The second run (F02 and H02 again, after the first run's mistakes,
below) was

    go run ./cmd/govax probe --connection simh --case S00,F02,H02 \
        --output testdata/fit184/vax/fit184b.capture testdata/fit184

and the third (H02 again, the session staying with its shutdown) is

    go run ./cmd/govax probe --connection simh --case S00,H02 \
        --output testdata/fit184/vax/fit184c.capture testdata/fit184

about 20 minutes; CLEANUP removes the accounts, and the connection's
DISCONNECT shuts VMS down as usual.

If a case goes wrong and its RECOVER can't bring the console back, the
probe hands you the keyboard: bring the console to the state with no
dialog and no one logged in (log out if you're logged in; if
`Username:` is showing, press Ctrl/Z), then press `Ctrl+\` to go on
with the next case. If H184 can't log in (an intruder record, say),
SYSTEM always can at the console: `DELETE/INTRUSION_RECORD _OPA0:H184`
(or the record SHOW INTRUSION shows), and log out.

H02's INTERACT, if H184 can't log in after the logins are disabled,
asks you to log in as SYSTEM, type `@SYS$SYSDEVICE:[F184]FIT184
CANCEL`, and log out, before the shutdown's time; or to let the VAX go
down and restart simh.

**The cleanup by hand**, after a run that stopped with the VAX down
(as SYSTEM, after simh is restarted):

    $ SET DEFAULT SYS$SYSTEM
    $ MCR AUTHORIZE REMOVE F184
    $ MCR AUTHORIZE REMOVE H184
    $ DELETE SYS$SYSDEVICE:[F184]*.*;*
    $ SET FILE/PROTECTION=(O:RWED) SYS$SYSDEVICE:[000000]F184.DIR
    $ DELETE SYS$SYSDEVICE:[000000]F184.DIR;*
    $ DEASSIGN/SYSTEM SHUTDOWN$MINIMUM_MINUTES
    $ REPLY/ENABLE

## What VMS answered

**The first run**, 2026-12-14 (`vax/fit184.capture`): 12 cases, all
passed, but two didn't ask what they meant to. F02's batch job never
ran: SYS$BATCH was stopped (`pending status caused by queue stopped
state`), and the job, entry 1, was left pending. H02's WAIT MATCH took
the node's name from the first part of the line to arrive (`SIMV`), so
SYSMAN's environment named a node that doesn't exist and SHUTDOWN NODE
answered `%SYSMAN-I-NODERR, error returned from node SIMV` /
`-SYSTEM-W-NOSUCHDEV, no such device available`: no shutdown began.
Both are fixed for the second run. In the capture's notation, `|` a
line ending CR LF, `:` a line as it ends.

**S00.** VMS V7.1, node SIMVAX; the LGI parameters as web180 found
them (LGI_BRK_LIM 5, LGI_BRK_TMO 300, LGI_HID_TIM 300, LGI_BRK_TERM 1,
LGI_BRK_DISUSER 0); `%SET-I-INTSET, login interactive limit = 64,
current interactive value = 1`; no SHUTDOWN$ logical names. No
SMISERVER process is running.

**The failure count (F01, F03, F04, F05).**

- A wrong password adds one to the account's count (AUTHORIZE's
  `Login Fails:     2`); so does a DISUSER account's login with the
  right password (F03: `User authorization failure`, and the count 1).
- The next interactive login writes, after the last-login lines (or
  after the welcome, when there are none):

      : <BEL><BEL><BEL>        2 failures since last successful login<CR>

  eight spaces before the number at 1, 2, and 10 alike; `1 failure`
  in the singular. Then the record's count is 0. In the session,
  F$GETJPI's LOGIN_FAILURES is the count before the login (2, 1, 10),
  and LAST_LOGIN_I the login before this one.
- DISREPORT (F04): neither the last-login lines nor the failure line;
  the login still resets the count, and LOGIN_FAILURES is still 2.
- F05: five failures, the break-in record deleted, five more: the
  count was 10, and no evasion (five failures aren't more than
  LGI_BRK_LIM).

**SHOW INTRUSION (I01 to I03).**

    | <CR>Intrusion       Type       Count        Expiration         Source
    | --------------  ---------  -----  -----------------------  --------------------
    |    TERMINAL     INTRUDER      6   14-DEC-2026 20:57:32.93  _OPA0:
    |    TERM_USER    SUSPECT       1   14-DEC-2026 20:57:02.95  _OPA0:F184

- Six usernames with no account made the terminal an intruder (more
  than LGI_BRK_LIM), as web180 found; it refused no login at OPA0:.
  A suspect's expiration is its failure's time plus LGI_BRK_TMO. The
  TERMINAL record came first, here and in web180, though F184's
  failure was earlier.
- `/TYPE=SUSPECT` and `/TYPE=INTRUDER` show only that type; `/TYPE=ALL`
  is SHOW INTRUSION. `/OUTPUT=file` writes the same lines to the file
  and nothing to the terminal.
- An empty database, or none of the type asked: `%SHOW-F-NOINTRUDERS,
  no intrusion records match specification`, `$STATUS` `%X107880BC`.
- `/NODE` isn't a qualifier at VMS 7.1: `%DCL-W-IVQUAL`, `\NODE\`.
- `/OLD` showed the kernel-mode database: `TERM_USER INTRUDER 20
  _OPA0:F184` (every failure of the run, the deletions not applied)
  and the TERMINAL record, each line followed by a run of NULs.
- Without SECURITY (F184, I02), SHOW INTRUSION and
  DELETE/INTRUSION_RECORD alike: `%SYSTEM-F-NOSECURITY, operation
  requires SECURITY privilege`, `$STATUS` `%X10002934`.
- DELETE/INTRUSION_RECORD writes nothing when it deletes. Its source
  is the record's as SHOW shows it: `_OPA0:F184`, `_OPA0:` (`OPA0:`
  matched nothing). No match: `%SECSRV-E-NOSUCHINTRUDER, no intruder
  or suspect matches your specification`; an empty database:
  `%SECSRV-E-CIADBEMPTY, no intruders or suspects currently exist`.
  `$STATUS` is `%X00000001` after each.

**SHUTDOWN NODE (H01 to H03).**

- SYSMAN writes `<ESC>)0<ESC>=` before its first line and `<ESC>>`
  after its last, around a command on MCR's line too.
- With only OPER, TMPMBX, and NETMBX: at once, `%SYSMAN-I-NODERR, error
  returned from node SIMVAX` / `-SYSTEM-F-NOPRIV, insufficient
  privilege or object protection violation`.
- With SHUTDOWN$MINIMUM_MINUTES 15 and `/MINUTES_TO_SHUTDOWN=10`:
  `%SYSMAN-I-SHUTDOWN, SHUTDOWN request sent to node SIMVAX`, and then
  nothing: no warning, no SHUTDOWN$TIME, and no process ten seconds
  later. The shutdown was refused where no one saw it.
- SET ENVIRONMENT/NODE asks `Remote Password: ` and answers
  `%SYSMAN-I-ENV, current command environment:` with the nodes and
  `Username H184 will be used on nonlocal nodes`.
- A 2-minute shutdown (H03), requested at 21:02:57: warnings at 21:03:00,
  21:04:00, and 21:05:00, each

      |
      | <BEL>SHUTDOWN message on SIMVAX from user H184 at SIMVAX Batch   21:03:00<BEL>
      | SIMVAX will shut down in 2 minutes; back up later.  Please log off node SIMVAX.
      | PROBE 184 H03<BEL><BEL>
      |
      | <CR><NUL>$<SP>

  (`1 minute` in the singular, then `0 minutes`), and DCL's prompt
  written again after each. Nothing was seen at the 1-minute mark. At
  0, OPCOM's `Audit server shutting down` alarm, then from user H184:
  `H184_1, SIMVAX shutdown was requested by the operator.`, then
  `<HT>SYSTEM SHUTDOWN COMPLETE - use console to halt system`. The
  shutdown ran in the session's subprocess, `H184_1`.

**The VAX after the first run.** The pending batch job, entry 1 on
SYS$BATCH, is still there; the second run's F02 starts the queue, so it
runs then (as F184, who exists again by then), and is harmless.

**The second run**, 2026-12-14 (`vax/fit184b.capture`, S00, F02, and
an earlier H02 whose SYSMAN set its environment to the local node, then
logged H184 out while the shutdown went on).

- **F02.** SYS$BATCH was stopped, entry 1 still pending; started, it
  ran the new job (entry 2) at once. In the batch job, LOGIN_FAILURES
  was 1; afterwards the record's count was still 1 and its last
  non-interactive login the job's: **a batch login doesn't reset the
  count**. The interactive login after it wrote `    Last
  non-interactive login on ...` and then `1 failure since last
  successful login`.
- **SET ENVIRONMENT/NODE=SIMVAX**, the local node, asked no password:
  `%SYSMAN-I-ENV, current command environment:`, `<HT>Individual
  nodes: SIMVAX`, `<HT>Username H184 will be used on nonlocal nodes`.
  SHUTDOWN NODE then said `%SYSMAN-I-SHUTDOWN, SHUTDOWN request sent to
  node SIMVAX`, and the shutdown was still the session's subprocess,
  `H184_1` (owner H184): with no SMISERVER, the environment changed
  nothing.
- **The first warning** came at once (21:44:01, the request's second):

      | <BEL>SHUTDOWN message on SIMVAX from user H184 at SIMVAX Batch   21:44:01<BEL>
      | SIMVAX will shut down in 12 minutes; back up at noon.
      | PROBE 184<BEL><BEL>

  `/REBOOT_TIME`'s text follows `back up` as given; at 12 minutes
  there was no `Please log off node SIMVAX.`, which the 2- and
  0-minute warnings had.
- **SHUTDOWN$TIME**: `"SHUTDOWN$TIME" [exec] = "14-DEC-2026
  21:56:01.02" (LNM$SYSTEM_TABLE)`, the request's time plus the
  minutes.
- **Logging out ended the shutdown.** H184 logged out 34 seconds in;
  its subprocess went with it, and with it the shutdown: no warning
  came after, the interactive limit stayed 64 (F184, with no OPER,
  logged in 6 minutes before the shutdown's time), and nothing
  happened at 21:56. SHUTDOWN$TIME stayed defined until CANCEL
  deassigned it (`/SYSTEM/EXECUTIVE_MODE`).

**The third run**, 2026-12-14 (`vax/fit184c.capture`, S00 and H02):
SYS$BATCH stopped and empty (the first run's entry 1 gone). H02's
session stayed with its shutdown, `MCR SYSMAN SHUTDOWN
NODE/MINUTES=12/REASON="PROBE 184"/REBOOT_TIME="at noon"`, requested at
22:17:36:

- **The warnings** came at 22:17:36 (12 minutes) and 22:23:36 (6
  minutes), nothing between them; the shutdown was cancelled at about
  4.8 minutes, so what follows 6 is unseen. With H03's 2, 1, and 0
  (a 2-minute shutdown), the schedule fits halving the time left,
  a minute at the least (12, 6, 3?, ...; 2, 1, 0), unconfirmed
  between 6 and 0.
- **`Please log off node SIMVAX.`** joined the line at 6 minutes, when
  the logins were disabled:

      | <BEL>SHUTDOWN message on SIMVAX from user H184 at SIMVAX Batch   22:23:36<BEL>
      | SIMVAX will shut down in 6 minutes; back up at noon.  Please log off node SIMVAX
      | .
      | PROBE 184<BEL><BEL>

  (one line, wrapped by the terminal at 80 columns).
- **The interactive limit** was 64 at every SET LOGINS until the 6-minute
  warning, and 0 at the first one after it: `%SET-I-INTSET, login
  interactive limit = 0, current interactive value = 1`.
- **SHUTDOWN$TIME** `[exec] = "14-DEC-2026 22:29:36.88"`, the same at
  12 minutes and at 5.
- **Stopping the subprocess** (`H184_1`, owner H184) cancelled the
  shutdown: no warning came after it, and nothing happened at 22:29:36.
  The limit and SHUTDOWN$TIME were restored by FIT184.COM's CANCEL,
  not by VMS: as the second run's logout showed, a shutdown ended
  early leaves SHUTDOWN$TIME defined (and, past 6 minutes, the limit
  0).

Already recorded, by every probe run through the simh connection, whose
DISCONNECT shuts VMS down with `MCR SYSMAN SHUTDOWN
NODE/MINUTES_TO_SHUTDOWN=0/REASON="end of a script run"` (the end of
`testdata/web180/vax/web180.capture`): the same warning at 0 minutes,
the subprocess `SYSTEM_1`, and the console's last lines.

## The replay at govax

multitest's `TestBrowserFit184`
(`internal/multitest/fit184browser_test.go`, Phase 184's subtask 7)
runs this script at govax through a real browser, by the library's
`web-govax` connection: its logins are VMS's dialog at the web
terminal, F184's and H184's passwords typed by the script as at VMS,
SYSTEM's given by the test. It runs S00, F01 to F05, I01 to I03, and
H01 (H02 and H03 take a quarter of an hour of real minutes and end at
simh's console; multitest's `TestShutdownNode` and
`TestShutdownNodeCancel` hold their rules), with three changes, since
the logins come from the browser's address, not OPA0:: the break-in
sources deleted are the address's (`127.0.0.1::F184` and `127.0.0.1::`
for `_OPA0:F184` and `_OPA0:`), SET KEYDELAY is 0, and LGI_BRK_LIM is
6, so that I01's six usernames with no account leave the address a
suspect (govax refuses every login from an intruder's address, as VMS
does a network source's, where VMS's console went on). The system has
a queue manager and SYS$BATCH, stopped, for F02.

Each case's facts (the banner's failure line, LOGIN_FAILURES,
AUTHORIZE's `Login Fails:`, the authorization failures, the SHOW,
SECSRV, SYSTEM, and SYSMAN messages, `$STATUS`, and SHOW INTRUSION's
types and counts) are held to VMS's, F02's from the second run's
capture: all match but I01's and I03's INTRUDER lines, SUSPECT at
govax for the limit's sake. The replay found SHOW LOGICAL of a wildcard
that matched nothing writing no `%SHOW-S-NOTRAN`, and the system and
group tables' headers without `,system` and `,group` (S00), both fixed.
