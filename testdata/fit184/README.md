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
| S00 | VMS's version; `SYSGEN SHOW/LGI`; SET LOGINS; SHOW INTRUSION before the cases; any SHUTDOWN$ logical names; SHOW SYSTEM; `REPLY/DISABLE`; the accounts F184 and H184 made; the helper `FIT184.COM` and F02's batch job typed in |
| F01 | Two wrong passwords for F184, then its login: the banner's line; F$GETJPI's LOGIN_FAILURES and LAST_LOGIN_I; AUTHORIZE's `Login Fails:` before and after |
| F02 | One failure, then a batch job's login as F184 (SUBMIT/USER), then an interactive one: does the batch job clear the count? |
| F03 | F184 DISUSER, a login with the right password, DISUSER cleared, a login: is the refusal a failure in the record? |
| F04 | F184 DISREPORT, two failures, a login (no last-login or failure lines?), the count after it, a login with the flag clear |
| F05 | Ten failures (five, the break-in record deleted, five), then a login: the line at two digits |
| I01 | One failure for F184 and six for NOBODY184 (no account): SHOW INTRUSION, `/TYPE=SUSPECT`, `/TYPE=INTRUDER`, `/TYPE=ALL`, `/NODE`, `/OLD`, `/OUTPUT` |
| I02 | SHOW INTRUSION and DELETE/INTRUSION_RECORD as F184, with neither SECURITY nor CMKRNL |
| I03 | DELETE/INTRUSION_RECORD of a source with no record, of `_OPA0:F184`, `OPA0:`, `_OPA0:`; SHOW INTRUSION after each, and on an empty database |
| H01 | SYSMAN SHUTDOWN NODE with only OPER (30 minutes ahead), and with SHUTDOWN$MINIMUM_MINUTES 15 (10 minutes ahead): refused? (each cancelled at once if not) |
| H02 | SHUTDOWN NODE/MINUTES_TO_SHUTDOWN=8/REASON="PROBE 184"/REBOOT_TIME="later" from SYSMAN with its environment the local node; the warnings watched in 30-second steps; H184 logs out, F184 (no OPER) tries to log in about 4 minutes before the shutdown, H184 logs in again; the shutdown cancelled (FIT184.COM's CANCEL) and watched past its time |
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
10 minutes, and H03 about 4. `govax probe --check testdata/fit184`
loads it without running anything.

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

Not yet run.

Already recorded, by every probe run through the simh connection, whose
DISCONNECT shuts VMS down with `MCR SYSMAN SHUTDOWN
NODE/MINUTES_TO_SHUTDOWN=0/REASON="end of a script run"` (the end of
`testdata/web180/vax/web180.capture`, 2026-12-14): SYSMAN answers at
once and DCL's prompt comes back; the shutdown runs in a subprocess of
the session (OPCOM names it `SYSTEM_1`), and its warning is

    <BEL>SHUTDOWN message on SIMVAX from user SYSTEM at SIMVAX Batch   15:40:21<BEL>
    SIMVAX will shut down in 0 minutes; back up later.  Please log off node SIMVAX.
    end of a script run<BEL><BEL>

followed by OPCOM's audit server and `SYSTEM_1, SIMVAX shutdown was
requested by the operator.`, then `SYSTEM SHUTDOWN COMPLETE - use
console to halt system`.
