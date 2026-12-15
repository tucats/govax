# opa185 — VMS's console between and around logins

Phase 185's probe (`docs/planning/PHASE-185 - console logins.md`,
subtask 1), to be run on VMS 7.1 on the author's simh VAX. It records
what govax's console is held to once it logs out and in again while the
system runs: what LOGOUT leaves at OPA0:, how an open account logs in
there, what break-in evasion and DISUSER do at the console, and how
messages reach a console with no one logged in.

`testdata/web180` and `web180b` already recorded the login dialog itself
at OPA0: (the prompts, editing, failures, the control keys, the
timeouts), and `testdata/fit184` the login failures and the break-in
database; this probe asks what they didn't.

The simh VAX's VMS has no license, so it allows logins only at the
console, OPA0:, and every case is there. Batch jobs stand in for a
second user.

| Case | What it asks |
| ---- | ------------ |
| S00 | VMS's version; `SYSGEN SHOW/LGI`; SET LOGINS; SHOW INTRUSION before the cases; SHOW TERMINAL OPA0:; SYS$BATCH, started for the jobs; `REPLY/DISABLE`; the accounts O185, O185N, and H185 made; the helper `OPA185.COM` typed in; the interactive limit saved |
| L01 | LOGOUT at OPA0:: what it writes, 30 seconds watched, and what the next Return starts (the bell and the announcement?) |
| L02 | A Return and a username typed at once after LOGOUT: kept for the dialog, or dropped? |
| L03 | LOGOUT/FULL at OPA0: |
| N01 | O185N, with no password, at OPA0:: is `Password:` asked? |
| B01 | REPLY/ALL from a batch job at an idle console (no one logged in, no dialog) |
| B02 | The same while `Username:` is half typed: are the prompt and the letters written again? |
| B03 | The same while `Password:` is half typed: are the letters before the message kept? |
| B04 | A batch job's REQUEST, with the central class enabled at OPA0: by a session since logged out: does an idle console stay an operator terminal? |
| I01 | SET LOGINS/INTERACTIVE=0, then O185 (no OPER) at OPA0: |
| K01 | STOP/IDENTIFICATION of the console's process by a batch job: what OPA0: shows, and what a Return then does |
| E01 | Six wrong passwords for O185 at OPA0: (more than LGI_BRK_LIM), then its right one: let in? |
| E02 | O185 with DISUSER, its right password, at OPA0: |
| E03 | Six unknown usernames at OPA0: (the console a TERMINAL intruder, as web180's run made it), then O185 and H185 with their right passwords |

What govax does with the answers is the phase doc's: the console's
exemptions are SYSTEM's alone (the author's review), so E01 to E03
record what VMS does for an ordinary account, and any login VMS lets
in that govax refuses is logged in DEVIATIONS.md as govax's choice.

## What the run changes on the VAX

- Three accounts, made in S00 and removed by CLEANUP, with their
  identifiers and the directory SYS$SYSDEVICE:[O185], which all three
  use as SYS$LOGIN:
  - **O185**, UIC [177,1] (a UIC's group is octal), password
    `O185K3VX7M`, no privileges: the ordinary account of the N, I, K,
    and E cases, its wrong password `WRONGPW185`;
  - **O185N**, UIC [177,2], no password (`/NOPASSWORD`, after an
    `ADD` with a password AUTHORIZE needs): an open account;
  - **H185**, UIC [177,3], password `H185T9WQ4P`, every privilege: the
    system manager's part (AUTHORIZE, SET LOGINS, SHOW INTRUSION, the
    batch jobs), so that SYSTEM logs in only in S00 and CLEANUP.
  The passwords are made up for the probe.
- **SYSTEM is never disabled or made an intruder**, and no failure is
  made for it (the author's review of the plan).
- `SYS$SYSDEVICE:[O185]OPA185.COM`, the helper (`OPA185.COM` here,
  typed in by S00): SAVE and LOGINS (the interactive limit kept in
  `OPA185.DAT`, and set back), SHOW and FLAGS (an account's record),
  CLEAR (the console's break-in records deleted, O185's DISUSER
  cleared), LIST (every process), LATER (a batch job, OPA185_what, that
  waits and then does REPLY/ALL, a REQUEST, or a STOP of the console's
  process; its log `OPA185_what.LOG` beside it), GUARD and CALLOFF
  (below).
- **SYS$BATCH** is started in S00 for the jobs, and stopped again
  (`/NEXT`) by CLEANUP, as fit184 found it.
- **Break-in records at the console**: E01 makes `_OPA0:O185` an
  intruder and E03 makes `_OPA0:` one; each case deletes them as H185.
  Before E03, an H185 batch job, the GUARD, starts: it deletes them
  after 5 minutes unless E03 calls it off, so that a console refusing
  H185 too is cleared without SYSTEM. Failing everything, an evasion
  ends by itself after LGI_HID_TIM; nothing is left disabled
  (LGI_BRK_DISUSER is 0 on the author's VAX, web180's S00).
- **The interactive limit** is 0 for a moment in I01, and set back from
  `OPA185.DAT` (by I01, RECOVER, or CLEANUP).
- OPCOM's messages are off at the console from S00 (`REPLY/DISABLE`,
  so that the security alarms the failures raise stay out of the
  dialogs), but for the central class during B04, until CLEANUP's
  `REPLY/ENABLE`.

## Running it

From the repository root, through your simh connection (in your profile
root's `connections/`, which boots the VAX and shuts it down at the
end):

    go run ./cmd/govax probe --connection simh testdata/opa185

govax asks SYSTEM's password, boots VMS, and runs the cases on their
own; the session is `vax/opa185.capture`. The run takes about 30
minutes: S00 types the helper in (a key every 50 ms), the B cases wait
for their jobs, and K01 watches the console for 90 seconds. E03 takes 5
minutes more if H185 is refused. `govax probe --check testdata/opa185`
loads it without running anything.

If the run stops in a case, its RECOVER logs in as H185, sets the
interactive limit back, and clears the break-in records; CLEANUP, at the
end, does the rest as SYSTEM. To clean up by hand, log in as SYSTEM:

    $ @SYS$SYSDEVICE:[O185]OPA185 CALLOFF
    $ @SYS$SYSDEVICE:[O185]OPA185 LOGINS
    $ @SYS$SYSDEVICE:[O185]OPA185 CLEAR
    $ SET DEFAULT SYS$SYSTEM
    $ MCR AUTHORIZE REMOVE O185
    $ MCR AUTHORIZE REMOVE O185N
    $ MCR AUTHORIZE REMOVE H185
    $ DELETE SYS$SYSDEVICE:[O185]*.*;*
    $ SET FILE/PROTECTION=(O:RWED) SYS$SYSDEVICE:[000000]O185.DIR
    $ DELETE SYS$SYSDEVICE:[000000]O185.DIR;*
    $ STOP/QUEUE/NEXT SYS$BATCH
    $ REPLY/ENABLE

## The oracle

multitest's `TestOPA185Oracle` (the phase's subtask 10) replays the
cases at govax and compares them with `vax/opa185.capture`.

## What the run found

Not run yet.
