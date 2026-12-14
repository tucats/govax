# web180 — VMS's login dialog at a terminal

Phase 180's probe (`docs/planning/PHASE-180 - web login dialog.md`,
subtask 1), to be run on VMS 7.1 on the author's simh VAX. It records
the login dialog that the web terminal's dialog (`internal/logindialog`)
is held to, where `testdata/conn177`'s C04, the only dialog recorded
before, doesn't say: an empty username, editing, failures, the control
keys, long and odd usernames, which keys start a dialog, and the
timeouts.

The simh VAX's VMS has no license, so it allows logins only at the
console, OPA0:. Every case is at OPA0:, a hardwired terminal. A web
terminal is a remote line, where VMS allows LGI_RETRY_LIM tries before
it hangs up (the Guide to System Security, 5.7.6); no case here can
record that, and the phase doc says what govax does instead.

| Case | What it asks |
| ---- | ------------ |
| S00 | VMS's version; `SYSGEN SHOW/LGI` (LGI_PWD_TMO, LGI_RETRY_LIM, LGI_RETRY_TMO, the break-in parameters); SYS$ANNOUNCE and SYS$WELCOME; SHOW TERMINAL and SHOW INTRUSION before the cases; `REPLY/DISABLE`; the account W180 made; SYSTEM logged out |
| D01 | Return at a terminal with no dialog; an empty answer to `Username:` twice; a good login as W180; SHOW TERMINAL after it |
| D02 | DEL, Ctrl/U, and Ctrl/R at `Username:`, each echo alone; then `  w180  ` (lowercase, blanks around it) |
| D03 | A wrong password for W180, then 10 seconds to see whether `Username:` comes back by itself |
| D04 | A username with no account, three times in a row |
| D05 | A username of 26 characters: does the echo stop at 12, and is it refused before or after `Password:`? |
| D06 | `NOBODY180/BOGUS`: a qualifier after the username |
| U0C, U0Y, U0Z | Ctrl/C, Ctrl/Y, Ctrl/Z at `Username:` after a few letters, then Return |
| P0C, P0Y, P0Z | The same at `Password:` |
| K01 to K04 | A letter, Ctrl/C, Ctrl/Y, Ctrl/Z at a terminal with no dialog: which start one? |
| T01, T02 | `Username:`, then `Password:`, left unanswered for 120 seconds in steps of 10: when does VMS give up, and what does it write? |

Each case after S00 starts with no dialog and no one logged in, and its
RECOVER (TO_IDLE) brings the console back there: a Return, then a login
as W180 and its logout.

## What the run changes on the VAX

- The account W180, UIC [173,1] (a UIC's group is octal), its
  identifier, and the directory SYS$SYSDEVICE:[W180] are made in S00
  and removed by CLEANUP. Its password, `W180Q4XJ9P`, is made up for
  the probe.
- Login failures: one wrong password for W180 (D03), and the rest for
  NOBODY180, which has no account. Only wrong passwords for an account
  that exists count toward a break-in evasion (more than LGI_BRK_LIM, 5,
  at one terminal for one username), and usernames that don't exist
  never start one (the guide, 5.7.9); SYSTEM, which is always allowed at
  the console, isn't used in a failure. CLEANUP's SHOW INTRUSION shows
  what VMS remembered.
- OPCOM's messages are off at the console from S00 (`REPLY/DISABLE`, so
  that the security alarms the failures raise don't fall in the
  dialogs) until CLEANUP's `REPLY/ENABLE`.

## Running it

From the repository root, through your simh connection (in your profile
root's `connections/`, which boots the VAX and shuts it down at the
end):

    go run ./cmd/govax probe --connection simh testdata/web180

govax asks SYSTEM's password, boots VMS, and runs the cases on their
own; the session is `vax/web180.capture`. The run takes about 15
minutes: T01 and T02 wait two minutes each, and the others pause to let
the capture show what each key does. `govax probe --check
testdata/web180` loads it without running anything.

If a case goes wrong and its RECOVER can't bring the console back, the
probe hands you the keyboard: bring the console to the state with no
dialog and no one logged in (log out if you're logged in; if
`Username:` is showing, log in as W180 with the password above and log
out), then press `Ctrl+\` to go on with the next case.

## What VMS answered

Not run yet.
