# The Phase 211 password probe

This probe is part of the third sitting of `docs/planning/PHASE-211 -
deviations round.md`. It asks VMS 7.1, on the author's simh VAX, what
`testdata/tty211` failed to ask about SET PASSWORD.

That probe's account was T211, and every new password that it tried
began `T211`. VMS refuses such a password as too easy to guess,
`%SYSTEM-F-PWDWEAK`, before it looks at the old password or at the
history. So three of its questions got that one answer. This probe's
account is Q211, and its passwords don't begin with that.

| File | What it holds |
| ---- | ------------- |
| `pwd211.probe` | The probe: its script and its capture. It sends no files |
| `pwd211.script` | The cases, in the script language |
| `vax/pwd211.capture` | VMS's session, the capture `govax probe` writes |

## What the cases ask

Q211's password is the same at each case's start: G211, a scratch
account with every privilege, sets it with AUTHORIZE. Each SET PASSWORD
is followed by `SHOW SYMBOL $STATUS`.

| Case | Question | The entry in DEVIATIONS.md |
| ---- | -------- | -------------------------- |
| S00 | The starting point: the two accounts made | |
| Q01 | A wrong old password with a new one that has nothing wrong with it: the message and `$STATUS`. Then the right old password: the change is made | [Phase 151], SET PASSWORD's condition values |
| Q02 | A new password that is the old one. The same with a wrong old password typed: which is reported? | [Phase 151] |
| Q03 | A new password that begins with the username | [Phase 153], PWDWEAK |
| Q04 | A new password with the username inside it | [Phase 153] |
| Q05 | A new password that ends with the username | [Phase 153] |
| Q06 | A new password that begins with the username backwards | [Phase 153] |
| Q07 | Two changes, then back to the password before, which the user set: is it in the history? The same with a wrong old password typed: which is reported? Then back to the first password, which AUTHORIZE set | [Phase 153], the history |
| Q08 | A word with digits after it, `COMPUTER42`: is it in the dictionary? | [Phase 153], the dictionary's rules |
| Q09 | A word with a digit before it, `4COMPUTER` | [Phase 153] |
| Z99 | What is left: Q211's record, and the break-in records | |

The cleanup logs in as SYSTEM, shows the break-in records, and removes
what S00 made.

## What the run changes on the VAX

- **Two accounts, Q211 and G211**, with their identifiers, UICs
  [177,13] and [177,14], from S00 to the cleanup, which removes them
  with `MCR AUTHORIZE REMOVE`. G211 has every privilege for that time.
  If a UIC is in use on your VAX, change both lines of S00.
- **A directory, `SYS$SYSDEVICE:[Q211]`**, owned by [177,13], from S00
  to the cleanup. Nothing is put in it.
- Q211's password is changed and set back many times. SYSTEM's is never
  touched, and no case makes a failed login.

The probe needs no exchange volume, no printer, and no queue manager.
Nothing else on the system disk changes.

## Running it

From the repository root, through your simh connection:

    go run ./cmd/govax probe --connection simh testdata/pwd211

govax asks SYSTEM's password, boots, runs the cases, shuts down, and
brings back the session as `vax/pwd211.capture`. `govax probe --check
testdata/pwd211` loads it all without running anything.

The run takes about ten minutes: eleven cases, and all but the first
log in and out twice. A case that ends "recovered" is an answer too.

**If the run stops with someone logged in**, the cleanup still runs: it
brings the console back to no one logged in, logs in as SYSTEM, and
removes the accounts and the directory. If the cleanup fails too, do it
by hand as SYSTEM:

    $ SET DEFAULT SYS$SYSTEM
    $ MCR AUTHORIZE REMOVE Q211
    $ MCR AUTHORIZE REMOVE G211
    $ SET FILE/PROTECTION=(O:RWED) SYS$SYSDEVICE:[000000]Q211.DIR
    $ DELETE SYS$SYSDEVICE:[000000]Q211.DIR;*

## govax's dry run (2026-12-29, before the VAX run)

The probe ran at govax through `TestPwd211Oracle`: all eleven cases
passed. What govax answered, to compare with VMS:

- **Q01**: `%SET-F-PWDNOTVAL` (`%X10770004`). The right old password
  then makes the change (`%X00030001`).
- **Q02**: `%SET-F-PWDNOTDIF` (`%X1077238C`). With a wrong old
  password typed, PWDNOTVAL.
- **Q03**: `%SYSTEM-F-PWDWEAK` (`%X10000E7C`).
- **Q04 to Q06**: each password is accepted.
- **Q07**: the password that the user set before is refused,
  `%SYSTEM-F-PWDINHIS` (`%X10000E74`). With a wrong old password
  typed, PWDNOTVAL. The password that AUTHORIZE set is accepted.
- **Q08**: `%SYSTEM-F-PWDINDIC` (`%X10000E6C`).
- **Q09**: accepted.

The statuses of PWDNOTVAL, PWDNOTDIF, and PWDINHIS are govax's own
making, from the ones that `testdata/tty211` showed.

## The run at the VAX (2026-12-29)

All eleven cases passed. VMS 7.1's answers:

- **Q01**: `%SET-F-PWDNOTVAL, old password validation error; password
  not changed`, `$STATUS` `%X107780D4`. The right old password makes
  the change and leaves `%X10000001`: a success, with the bit that says
  there is no message to show.
- **Q02**: `%SET-F-PWDNOTDIF, new password must be different from
  current password`, `%X1077810C`. With a wrong old password typed,
  PWDNOTVAL: the old password is checked first.
- **Q03 to Q05**: `%SYSTEM-F-PWDWEAK`, `%X10000E7C`, each time. The
  rule is a password that has the username in it, at its start, in its
  middle, or at its end.
- **Q06**: accepted. A password that begins with the username
  backwards is not too easy to guess.
- **Q07**: the password that the user set before is refused,
  `%SYSTEM-F-PWDINHIS`, `%X10000E74`. With a wrong old password typed,
  PWDNOTVAL: the history is looked at after the old password. The
  password that AUTHORIZE set is accepted, so AUTHORIZE's passwords
  are not in the history.
- **Q08 and Q09**: both accepted. VMS refused `COMPUTER`
  (`testdata/tty211`'s P03), so its dictionary is searched for the
  password whole.

What govax changed: PWDNOTVAL's and PWDNOTDIF's statuses, the status
that a change leaves, and the PWDWEAK rule, which was "begins with the
username". The order of the checks was VMS's already.

What govax keeps: its dictionary refuses a listed word with digits,
`$`, or `_` after it, so `COMPUTER42` is PWDINDIC there. govax's list
is short, and those are what a guesser tries next (`docs/SECURITY.md`,
finding S1-9).

Two things in the capture are not the probe's questions:

- **Security alarms.** The console is an operator's terminal, and each
  change to the authorization file, AUTHORIZE's and SET PASSWORD's
  alike, writes an alarm there ("System UAF record modification"; a
  password's change names the old and new password dates). govax
  writes no alarm for the authorization file.
- **Q211's record** (Z99) has `LGICMD: LOGIN` and `Queprio: 0`, which
  are the DEFAULT record's on this VAX. govax's DEFAULT record has no
  login procedure named and a queue priority of 4, as VMS 7.3's had
  (`testdata/uaf95`).

The capture holds no password but the ones that the script made up for
its two accounts. SYSTEM's shows as `TYPE PASSWORD SYSTEM`.

## The oracle

`internal/multitest`'s `TestPwd211Oracle` runs the probe at a multiuser
govax whose console has VMS's login dialog, as `TestTty211Oracle` does,
in three parts at once, and compares each case's output with VMS's.
It takes out the security alarms, the two fields of Q211's record that
are the DEFAULT record's, and the record's dates. Q08 is listed as
differing, with its reason; a listed case that comes to match fails the
test.
