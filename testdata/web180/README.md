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
it hangs up (the Guide to System Security, 5.7.6). The guide gives
those retries to a dialup line alone, but the run found them at the
console too; the hang-up no case here can record, and the phase doc
says what govax does.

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
  never start one (the guide, 5.7.9: the run found otherwise, below);
  SYSTEM, which is always allowed at the console, isn't used in a
  failure. CLEANUP's SHOW INTRUSION shows what VMS remembered.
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

Run 2026-12-14 on the author's simh VAX (after two runs the script's
mistakes stopped in S00 and D01): 19 cases, all passed. In the
capture's notation, `|` a line ending CR LF, `:` a line as it ends.

**S00.** VMS V7.1, node SIMVAX. `SYSGEN SHOW/LGI`: LGI_BRK_TERM 1,
LGI_BRK_DISUSER 0, LGI_PWD_TMO 30, LGI_RETRY_LIM 3, LGI_RETRY_TMO 20,
LGI_BRK_LIM 5, LGI_BRK_TMO 300, LGI_HID_TIM 300, each its default.
SYS$ANNOUNCE is a character SHOW LOGICAL shows as `.`, the text, and
four spaces; the dialog shows it as eight spaces, the text, and the
four spaces (the character a tab, expanded: unconfirmed). SYS$WELCOME
isn't defined. No intrusion records.

**Starting a dialog (D01, K01 to K04).** Return, Ctrl/C, Ctrl/Y, and
Ctrl/Z at a terminal with no dialog each start one, alike:

    : <BEL><LF>
    |
    |         Welcome to OpenVMS (TM) VAX Operating System, Version V7.1   <SP>
    |
    : <CR>Username:<SP>

A letter (K01) starts nothing, writes nothing, and isn't kept: the
Return after it got an empty `Username:`.

**The username (D01, D02, D05, D06).** Echoed as typed, lowercase
too; its Return is CR LF. An empty one is asked again with only that
CR LF and `<CR>Username: `, no bell or announcement. `  w180  ` logged
in as W180. The editing is a hardcopy terminal's, though OPA0: is a
VT100 after login: Ctrl/U is CR LF and the prompt again (no `^U`);
DEL echoes `\` and the character it erases (`\X`); Ctrl/R closes the
erasure with `\`, then CR LF and the prompt and the line (`<CR>Username:
W18`). 26 characters were echoed whole, and `Password:` asked.
`NOBODY180/BOGUS`:

    | NOBODY180/BOGUS
    | <CR>Unrecognized qualifier - check validity, spelling, and placement
    |  \BOGUS\
    : <CR>Username:<SP>

asked again at once, not counted as a failure.

**Control keys at `Username:` (U0C, U0Y, U0Z).** Ctrl/C and Ctrl/Y
write nothing, and the letters typed stay (`NOB`, Return, then
`Password:`). Ctrl/Z ends the dialog, not counted:

    | *EXIT*
    | <CR>Error reading command input
    : End of file detected<CR>

**The password (D01, D03).** Nothing echoed; its Return is CR LF; then
LOGIN's lines, the welcome, the last logins, and the inquiries, as
conn177 recorded. After a failure the next good login adds
`<BEL><BEL><BEL>        1 failure since last successful login`.

**A failure (D03, D04).** A wrong password, or a username with no
account, alike:

    |                                   the password's Return
    : User authorization failure<CR>

and then the line waits: nothing for 10 seconds, and Return gives
`<LF>` and `<CR>Username: `, no bell or announcement. So a hardwired
terminal has LGI_RETRY_LIM's retries too, which the Guide to System
Security gives only to a dialup line. After the third failure in a row
(D04) the dialog had ended: the next Return started one with the bell
and the announcement.

**Control keys at `Password:` (P0C, P0Y, P0Z).** Each ends the
password as a failure, `User authorization failure` as above. After
Ctrl/C and Ctrl/Y the line waits for Return as after any failure; after
Ctrl/Z the dialog has ended.

**Left unanswered (T01, T02).** `Username:` and `Password:` alike, the
dialog ends with

    : <CR>
    : <LF>
    : Error reading command input
    : Timeout period expired<CR>      (the first two lines CR LF)

10 to 20 seconds after the prompt (the first 10-second watch saw
nothing, the second the message): not LGI_PWD_TMO's 30. `web180b`
times it against the parameters.

**What break-in detection kept (CLEANUP's SHOW INTRUSION).**

       TERMINAL     INTRUDER      9   14-DEC-2026 15:43:01.33  _OPA0:
       TERM_USER    SUSPECT       1   14-DEC-2026 15:40:23.01  _OPA0:W180

W180's one wrong password (D03) is a TERM_USER suspect, its expiration
LGI_BRK_TMO after the failure; the good logins after it didn't clear
it. The usernames with no account were counted against the terminal
alone, and became an intruder at more than LGI_BRK_LIM, though the
guide says they never trigger break-in detection: nine are D04's three,
D05, U0C, U0Y, P0C, P0Y, and P0Z, the expiration 300 seconds after
P0Z's. Not counted: D06's qualifier, U0Z's Ctrl/Z, and T02's timeout.
No login at OPA0: was refused while the record stood (the console is
always allowed). The second run, stopped in D01, also showed a DISUSER
account's login with the right password counted against TERM_USER.
