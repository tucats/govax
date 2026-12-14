# web180b — what web180 left open about VMS's login dialog

Phase 180's second probe (`docs/planning/PHASE-180 - web login
dialog.md`), to be run on VMS 7.1 on the author's simh VAX, after
`testdata/web180`. That run found that `Username:` and `Password:`
left unanswered end the dialog 10 to 20 seconds after the prompt,
though LGI_PWD_TMO is 30, and that a failure waits for Return before
asking again, for how long it couldn't say. It also found the
username's editing a hardcopy terminal's (DEL echoing `\X`), seen only
in part. The web terminal's dialog (`internal/logindialog`) is held to
both records.

Every case is at the console, OPA0:, the only line the unlicensed VMS
allows logins at. Every failure is NOBODY180's, which has no account;
no account is made, and SYSTEM is used only to log in and out between
cases.

| Case | What it asks |
| ---- | ------------ |
| B00 | `REPLY/DISABLE`; LGI_PWD_TMO set to 12 and LGI_RETRY_TMO to 45 in the running system (SYSGEN's `WRITE ACTIVE`; both are dynamic), and `SYSGEN SHOW/LGI` |
| B01 | `Username:` unanswered, watched 90 seconds in steps of 5: when it ends names the parameter behind it (12, 45, or neither) |
| B02 | `Password:` unanswered, the same |
| B03 | A failure's wait for Return unanswered, the same; then Return |
| B04 | Letters typed while a failure waits for Return, then Return |
| B05 | At `Username:`, each key alone: `ABC`, DEL, DEL, `X`, DEL, Ctrl/U, `NOBODY18X`, DEL, `0`, DEL, Return: what closes a hardcopy erasure |
| B06 | A username of 70 characters: does the echo stop, is `Password:` asked? |

Each timing case's notes ("5 seconds, nothing") before the output say
how long the wait took, to within 5 seconds. Each case after B00 starts
with no dialog and no one logged in, and its RECOVER (TO_IDLE) brings
the console back there: a Return, then a login as SYSTEM and its
logout.

## What the run changes on the VAX

- LGI_PWD_TMO and LGI_RETRY_TMO in the running system only (nothing is
  written to the parameter file); CLEANUP sets them back to 30 and 20,
  web180's values.
- Login failures for NOBODY180, a TERMINAL intrusion record at OPA0:,
  gone after LGI_HID_TIM or a reboot. CLEANUP's SHOW INTRUSION shows it.
- OPCOM's messages are off at the console from B00 until CLEANUP's
  `REPLY/ENABLE`.

## Running it

From the repository root, through your simh connection:

    go run ./cmd/govax probe --connection simh testdata/web180b

govax asks SYSTEM's password, boots VMS, and runs the cases on their
own; the session is `vax/web180b.capture`. The run takes about 8
minutes: B01 to B03 watch for 90 seconds each. `govax probe --check
testdata/web180b` loads it without running anything.

If a case goes wrong and its RECOVER can't bring the console back, the
probe hands you the keyboard: bring the console to the state with no
dialog and no one logged in, then press `Ctrl+\` to go on. If the run
stops before CLEANUP, set the timers back by hand, logged in as SYSTEM:

    $ MCR SYSGEN
    SYSGEN> USE ACTIVE
    SYSGEN> SET LGI_PWD_TMO 30
    SYSGEN> SET LGI_RETRY_TMO 20
    SYSGEN> WRITE ACTIVE
    SYSGEN> EXIT

## What VMS answered

Run 2026-12-14 on the author's simh VAX: 7 cases, all passed. In the
capture's notation, `|` a line ending CR LF, `:` a line as it ends.

**The timers (B00 to B03).** With LGI_PWD_TMO 12 and LGI_RETRY_TMO 45,
`Username:` and `Password:` left unanswered each ended after eight
5-second watches with nothing, 40 to 45 seconds: LGI_RETRY_TMO times
both prompts, and LGI_PWD_TMO neither (web180's 10 to 20 seconds was
LGI_RETRY_TMO's 20). The text is web180's, `Error reading command
input` and `Timeout period expired`, and the dialog ends. A failure's
wait for Return, left 90 seconds, wrote nothing; the Return after it
started a new dialog, with the bell and the announcement: the wait had
ended silently (when, the silence can't say; the guide's LGI_RETRY_TMO
is govax's choice).

**Letters while a failure waits (B04).** `ABC` echoed nothing; the
Return after it gave `<LF>` and `<CR>Username: ` with an empty line:
the letters were dropped, not kept for the username.

**The hardcopy erasure (B05).** An erasure opens with `\` and closes
with `\` before the next key that isn't DEL echoes anything:

    ABC          ABC
    DEL          \C
    DEL          B
    X            \X
    DEL          \X
    Ctrl/U       \ CR LF, then <CR>Username:<SP>
    NOBODY18X    NOBODY18X
    DEL          \X
    0            \0
    DEL          \0
    Return       \ CR LF, then <CR>Password:<SP>

and the username was the line left, NOBODY18.

**A long username (B06).** 70 characters were echoed whole (the
prompt and they fill the 80 columns). Return gave

    |
    | <CR>Truncation
    : Password:<SP>

`Password:` without its CR, and the password failed as any. web180's
26 characters gave no `Truncation`; where between 26 and 70 it starts
the probe doesn't say.

**Break-in detection (CLEANUP's SHOW INTRUSION).**

       TERMINAL     SUSPECT       4   14-DEC-2026 16:11:54.33  _OPA0:

The four failures (B03 to B06; not B01's or B02's timeouts). The
expiration is 1200 seconds, LGI_BRK_TMO times the count, after the
first failure (B03's, about 15:51:54): each failure moved it on by
LGI_BRK_TMO. web180's suspect of one expired LGI_BRK_TMO after its
failure. LGI_PWD_TMO and LGI_RETRY_TMO were set back to 30 and 20.
