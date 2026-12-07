# The Phase 153 probe: password and account expiration

These fixtures are `docs/planning/PHASE-153 - password expiration.md`'s
subtask 2. The probe asks VMS (V7.1, the author's simh VAX) what a login
does with an expired password or an expired account: the warnings, the
forced change and its refusals, and the messages. It also asks what SET
PASSWORD does with an account's minimum length, LOCKPWD, and the history
list. It records, byte for byte, what VMS sends the console.

The VAX permits one login, so the cases log out and log in again at the
console, each as one of the probe's accounts. PWD153.COM makes them, as
SYSTEM, each already in the state its case needs. An administrator
account of the probe's own, P153ADM, with SYSPRV and CMKRNL, shows the
accounts with AUTHORIZE between cases, submits the batch jobs, and
removes the accounts at the end.

| File | What it holds |
| ---- | ------------- |
| `pwd153.com` | The VMS side's setup, run as SYSTEM: the directory `SYS$SYSDEVICE:[P153]`, the accounts, and AUTHORIZE's answers to the new qualifiers' values (account P153Q, which no case logs in to) |
| `pwd153b.com` | The batch job J01 submits for three accounts: it writes whose job it is |
| `pwd153.script` | The cases, typed by Phase 143's driver, `testdata/tt143/ttprobe.py` |
| `pwd153r2.com`, `pwd153r2.script` | Round 2's setup and cases (below) |
| `exchange.cmd` | The govax console script that builds the exchange volume |
| `vax/pwd153.raw` | VMS's bytes, round 1's log, PWD153.COM's output ahead of the first case |
| `vax/pwd153r2.raw` | Round 2's log: a first attempt, stopped in K02, then the run (the second `#### START`) |

## The accounts

Every account's home is `SYS$SYSDEVICE:[P153]`, and its UIC is in group
153. Every password is made up for the probe, and none is a word, so
that VMS's password dictionary refuses none of them.

| Account | State | Cases |
| ------- | ----- | ----- |
| P153ADM | SYSPRV, CMKRNL; its password never expires | X01, J01, Z98, Z99 |
| P153A | ADD's defaults: pre-expired, DEFAULT's lifetime and minimum | A01–A07 |
| P153B | pre-expired, DISFORCE_PWD_CHANGE | B01, B02, J01 |
| P153C | an account that expired on 1-JAN-2001 | C01, J01 |
| P153D | an account that expires three minutes after setup | D01 |
| P153E | a password that expires 4 days 23 hours after setup | E01 |
| P153F | a password that expires 5 days 1 hour after setup | E02 |
| P153G | a password with a two-minute lifetime | G01 |
| P153H | pre-expired, no lifetime | H01 |
| P153J | pre-expired, for a batch job | J01 |
| P153L | pre-expired, LOCKPWD | L01 |
| P153M | a minimum length of 10 | M01 |
| P153N | DISPWDHIS | N01 |
| P153Q | none; PWD153.COM's MODIFYs only | (setup) |

## What the cases ask

- **E01, E02**: the warning before a password expires, which the
  security guide says starts five days before: its text, its bell, and
  where it comes among the login's lines. E02 is just outside the five
  days.
- **A01–A07**: the forced change of a pre-expired password. Its
  prompts, and what follows new passwords that differ (A01), one too
  short (A02), one the same as the old (A03), Ctrl/Z (A04), and Ctrl/Y
  (A05). X01 shows the account after them: was a login recorded? A06
  makes the change; A07 logs in with the new password and asks SET
  PASSWORD for the first one again (the history list), then a third.
- **B01, B02**: DISFORCE_PWD_CHANGE. B01's login should warn and let the
  user in; B02's should be refused, with the PWD_EXPIRED flag set.
- **C01, D01**: an expired account's login: refused, with which message
  (ACNTEXPIR, or "user authorization failure").
- **H01**: a pre-expired password with no lifetime: is the change
  forced? (The security guide says the forced change needs a lifetime.)
- **L01**: a pre-expired password on a LOCKPWD account: is a change
  forced, and what does SET PASSWORD say?
- **M01**: SET PASSWORD with a minimum of 10: a new password of 9
  characters (INVPWDLEN's text names the minimum), then 10.
- **N01**: DISPWDHIS: SET PASSWORD back to the password before.
- **J01**: batch jobs, which log in without a password, for a
  pre-expired password (P153J), an expired account (P153C), and an
  account with PWD_EXPIRED set (P153B after B01).
- **G01**: a password whose lifetime has run out by the clock: the same
  forced change as a pre-expired one?
- **Z98**: every account afterward (Pwdchange, Login Fails, the last
  logins, the flags), and SHOW INTRUSION.
- **Z99**: P153ADM removes the other accounts.

Where the script doesn't know VMS's answer, a case waits for any of the
answers it could be, then types Ctrl/Y, which ends a login still asking
for something. H01, L01, and G01 type the new password twice whatever
happens: if no change was asked for, DCL gets them as two commands and
says `%DCL-W-IVVERB` (the probe's made-up passwords, in the log).

## Your password is safe

The script never types SYSTEM's password. S00 logs SYSTEM out, every
other case logs in as one of the probe's accounts, and at the end the
console is left logged out: you log in as SYSTEM yourself (step 5).

The refused logins (B02, C01, D01) may count as failures for VMS's
break-in detection, by the console and those usernames only. Z98 shows
SHOW INTRUSION. A record there delays only those usernames at the
console; `DELETE/INTRUSION_RECORD` removes it.

## Running it

On the Mac, from the repository root:

1. Build the exchange volume:

        rm -f testdata/disks/pwd153-exchange.dsk
        go run ./cmd/govax --profile tbprobe --system-file none console < testdata/pwd153/exchange.cmd

   It writes `testdata/disks/pwd153-exchange.dsk` (local only,
   gitignored).

2. Start simh behind the driver, with this probe's script and log:

        python3 testdata/tt143/ttprobe.py --script testdata/pwd153/pwd153.script --log testdata/pwd153/vax/pwd153.raw -- vax <your simh .ini>

   Until you press `Ctrl+\`, the driver passes everything through. At
   `sim>`, before booting, attach the exchange volume to a free RQ unit:

        sim> attach rq1 testdata/disks/pwd153-exchange.dsk

   PWD153.COM copies its batch job from `DUA1:`; if you attach another
   unit, change `DUA1:` in PWD153.COM's COPY line (or copy PWD153B.COM to
   `SYS$SYSDEVICE:[P153]` by hand after step 3).

3. Boot, log in as SYSTEM at the console, and set up:

        $ SHOW QUEUE SYS$BATCH
        $ MOUNT DUA1: PWD153
        $ @DUA1:[000000]PWD153

   SYS$BATCH must be started. The driver logs everything the VAX sends
   from simh's start, so PWD153.COM's output is in the log, ahead of
   the first case. It ends with
   SHOW QUEUE and SHOW TIME, at a `$ ` prompt. Expect `%DELETE-W-SEARCHFAIL`
   (no old logs) and, for P153Q, AUTHORIZE's refusals of FROB.

4. Press `Ctrl+\` within a minute of PWD153.COM's end (P153D's
   account expires three minutes after setup, and E01 and E02 measure
   from it too, though loosely). The script runs on its own, about ten
   minutes. Don't type meanwhile: your keys are dropped (`Ctrl+\` stops
   the script). It ends with `#### END`.

   If a case waits for something that doesn't come, the driver writes
   `#### STOPPED in id`, and your keys go through again. Put things
   right by hand: Ctrl/Y ends a login that is asking for a password; a
   login that got in needs `LOGOUT`. Leave the console idle and logged
   out, and press `Ctrl+\` to go on with the next case. To begin at a
   case, give `--start id` before the `--`. Cases from A01 on depend on
   the ones before them only as the table says (A07 on A06, B02 on B01,
   J01's P153B on B01).

5. Log in as SYSTEM and remove what is left:

        $ SET DEFAULT SYS$SYSTEM
        $ MCR AUTHORIZE REMOVE P153ADM
        $ DELETE SYS$SYSDEVICE:[P153]*.*;*
        $ SET SECURITY/PROTECTION=(O:RWED) SYS$SYSDEVICE:[000000]P153.DIR
        $ DELETE SYS$SYSDEVICE:[000000]P153.DIR;
        $ SET DEFAULT SYS$LOGIN
        $ SHOW INTRUSION

   and `DISMOUNT DUA1:`.

## Round 2

Round 1 ran on 2026-12-07. Its PWD153.COM gave P153G and P153H the UICs
`[153,8]` and `[153,9]`, which aren't octal, so AUTHORIZE refused them
(UICERR) and G01 and H01 found no account. (PWD153.COM now uses
`[153,15]` and `[153,16]`.) Round 1 also never reached the history
list's refusal: A07's first password had been set by AUTHORIZE, and VMS
let SET PASSWORD go back to it. Round 2 asks those questions, and two
about AUTHORIZE:

| Case | Asks |
| ---- | ---- |
| H01 | Pre-expired with no lifetime: is the change forced? |
| K01 | SET PASSWORD to KA, to KB, back to KA (the history list), then KB again (not different) |
| K02 | AUTHORIZE's `/PWDEXPIRED` with no `/PASSWORD` |
| K03 | The forced change to KA, in the history, then to KC |
| K04 | AUTHORIZE's `/NOPWDEXPIRED` with no `/PASSWORD` |
| P01, P02 | DISFORCE_PWD_CHANGE's last warning sets PWD_EXPIRED; does AUTHORIZE's `/PASSWORD` clear it? |
| G01 | A password whose two-minute lifetime has run out |
| Z98 | The accounts afterward, SHOW INTRUSION (P153ADM now has SECURITY), and the cleanup |

To run it, rebuild the exchange volume (step 1; it now holds
PWD153R2.COM too), then as steps 2 to 5 with round 2's files:

    python3 testdata/tt143/ttprobe.py --script testdata/pwd153/pwd153r2.script --log testdata/pwd153/vax/pwd153r2.raw -- vax <your simh .ini>

    $ MOUNT DUA1: PWD153
    $ @DUA1:[000000]PWD153R2

and `Ctrl+\`, within a minute. PWD153R2.COM adds P153ADM again if it
was removed, and gives it SECURITY either way. Z98 removes round 2's
accounts; P153ADM and `[P153]` are removed by hand, as in step 5. About
five minutes.

## The oracle test

Subtask 8's test replays `vax/pwd153.raw`'s cases at govax and compares
what govax writes with what VMS wrote, case by case, the clock's values
and node names normalized.

## The oracle test

`internal/multitest/pwd153oracle_test.go` (`TestPwd153Oracle`) replays
both rounds' login cases at govax, each at a session of its own, since
govax's console asks no username or password: a case's first three SENDs
are the login, and the rest are typed as the driver typed them. What
govax sends is held to `vax/pwd153.raw` and `vax/pwd153r2.raw`, one SEND
at a time, after masks for what a session's login has no counterpart of
(the license and console messages, SYSLOGIN's terminal inquiry, the
security audit's OPCOM messages). The administrator's cases are held by
the phase's other tests. `PWD153_LOG=file` writes govax's pieces there.
