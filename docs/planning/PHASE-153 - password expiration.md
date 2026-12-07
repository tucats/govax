# Phase 153 — Password expiration

**Status:** done 2026-12-07. Planned 2026-12-07, from Phase 151's subtask 8; the plan
reviewed by the author the same day ("The review"). The survey (subtask
1) done 2026-12-07, and its questions answered the same day ("The
survey's review").

The author's decision ([Phase 151](PHASE-151%20-%20multiuser%20close-out.md),
subtask 8, 2026-12-07): "I'd like to add the password expiration
mechanisms used by VMS now that passwords have a meaningful purpose in
govax." A multiuser govax authenticates its SSH users against the
authorization file (Phase 147), and SET PASSWORD lets a user change
their own password (Phase 151), so VMS's rules for when a password must
change now matter.

Subtask 1 is a survey. It reads the manuals and the earlier probes,
writes the probe, and rewrites the decisions and subtasks before any
other work starts.

## Goal

An account's password can expire, and the account itself can expire, as
on VMS. AUTHORIZE sets and shows the rules: `/PWDLIFETIME`,
`/PWDMINIMUM`, `/PWDEXPIRED`, `/EXPIRATION`, and the flags that bear on
them (`PWD_EXPIRED`, `DISFORCE_PWD_CHANGE`, `LOCKPWD`, `DISPWDHIS`). A
login, at the console or over SSH, refuses an expired account. It warns
of a password about to expire, and makes the user set a new password
when it has expired. SET PASSWORD obeys the account's minimum length,
LOCKPWD, and the password history.

## Starting point

- **The authorization file** (`internal/uaf`) keeps the password's hash
  and `PasswordChanged`, the time of the last change. It keeps no
  lifetime, minimum, or expiration. The flags `PWD_EXPIRED`,
  `PWD2_EXPIRED`, `DISFORCE_PWD_CHANGE`, `LOCKPWD`, `DISPWDHIS`,
  `DISPWDDIC`, and `GENPWD` are kept and shown, but nothing acts on them
  (Phase 147's A-list: "PWD_EXPIRED: VMS makes the user set a new
  password at login. govax does not enforce it").
- **AUTHORIZE** refuses `/PWDLIFETIME`, `/PWDMINIMUM`, `/PWDEXPIRED`,
  `/EXPIRATION`, and `/GENERATE_PASSWORD` as IVQUAL
  (`internal/bootdata/files/authorize.dcl`; Phase 95's A.3). Its full
  report leaves out the password's minimum, lifetime, and change, and
  `TestUAF95Round3Oracle` takes them out of VMS's report before
  comparing.
- **Phase 95's probe** (`testdata/uaf95`) recorded VMS 7.1's DEFAULT
  record: password lifetime 90 days, minimum 6, pre-expired. ADD copies
  DEFAULT, so on VMS a new account's password starts pre-expired. govax's
  ADD leaves no pre-expired password, since nothing would act on it.
- **SET PASSWORD** (Phase 151, step 6a) checks a length of 8 to 32,
  VMS's minimum on the simh VAX, not the account's own.
- **Logins**: the console's login (`internal/console/login.go`) and SSH's
  (`corevms.CheckRemoteLogin`, then the session's login) check the
  password and the DISUSER flag.

## Survey (subtask 1, 2026-12-07)

### S.1 What was read

- *Guide to System Security* (VAX 6.0): 3.4–3.7 (logins, their
  failures, changing a password, password and account expiration) and
  5.6.4–5.6.6 (lifetime, the forced change, the minimum, the dictionary,
  the history list, LOCKPWD).
- *System Management Utilities Reference* (A–L), AUTHORIZE's ADD,
  MODIFY, and RENAME qualifiers: `/EXPIRATION`, `/PWDEXPIRED`,
  `/PWDLIFETIME`, `/PWDMINIMUM`, `/PASSWORD`.
- *System Messages* (7.3): LOGIN's ACNTEXPIR, PWDEXPIR, FRCPWDERR,
  NOTVALID, DISUSER, INVPWD.
- The DCL Dictionary's SET PASSWORD.
- `internal/vmsdef`'s message table: SYSTEM's INVPWDLEN, PWDINHIS,
  PWDINDIC, PWDWEAK, PWDNOTDIF, PWDSYNTAX; CLI's PWDLOCKED.
- Phase 95's probe (`testdata/uaf95`): VMS 7.1's reports of new and
  modified records. Phase 151's (`testdata/mu151`): SET PASSWORD's
  order and messages.

### S.2 What VMS does

**AUTHORIZE.**

- `/PWDLIFETIME=delta` (`[dddd-][hh:mm:ss.cc]`, `"120-"`), `NONE` or
  `/NOPWDLIFETIME` for none. The report shows `90 00:00` or `(none)`.
- `/PWDMINIMUM=n`. Only SET PASSWORD enforces it. AUTHORIZE takes a
  shorter password and says `%UAF-I-PWDLESSMIN` (Phase 95's case 45 saw
  it for `/NOPASSWORD`).
- `/PWDEXPIRED` is the default whenever a password is set: ADD, MODIFY,
  COPY, or RENAME with `/PASSWORD` makes it pre-expired unless
  `/NOPWDEXPIRED` is given. The report's `Pwdchange:` shows
  `(pre-expired)`. This is not the `PWD_EXPIRED` flag. LOGINOUT sets
  that flag when a user has had a last chance to change an expired
  password and has not taken it, and while it is set the account can't
  log in. A password change clears it.
- `/EXPIRATION=time` and `/NOEXPIRATION`. ADD copies DEFAULT's, which is
  none. The report shows `31-DEC-2030 00:00`.
- VMS 7.1's new file (Phase 95's probe): DEFAULT has a lifetime of 90
  days, a minimum of 6, and a pre-expired password. SYSTEM has a
  lifetime of **30 days**, a minimum of **8**, and a pre-expired
  password.

**At login** (the security guide's 3.5 and 3.7):

- An expired account is refused. The guide says the user sees "User
  authorization failure". *System Messages* lists ACNTEXPIR ("your
  account has expired - contact your system manager") and PWDEXPIR
  ("your password has expired - contact your system manager") without
  the note that DISUSER and INVPWD have, that NOTVALID is what the user
  sees. So which text the user sees is for the probe (C01, B02).
- Within five days of a password's expiry, at each login: `WARNING --
  Your password expires on Thursday 19-DEC-1993 15:00`, with the bell,
  below the new-mail message.
- An expired password: `Your password has expired; you must set a new
  password to log in`, then `New password:` and `Verification:`. No old
  password is asked. Ctrl/Y abandons the login, and the next login asks
  again. The guide says the forced change applies "only when a password
  expiration date is specified with /PWDLIFETIME" (probe H01).
- With DISFORCE_PWD_CHANGE: one last warning, `WARNING -- Your
  password has expired; update immediately with SET PASSWORD!`. The login
  goes on and PWD_EXPIRED is set, so the next login is refused unless
  the password is changed first.
- `Username: NAME/NEW_PASSWORD` asks for a change at any login.
- FRCPWDERR, "error changing expired password", is the forced change's
  failure.

**Batch jobs** log in with no password (the guide's 3.4). What an
expired account or PWD_EXPIRED does to one is for the probe (J01).

**SET PASSWORD.**

- The minimum is the account's. INVPWDLEN's text is "password length
  must be between !UB and 32 characters", where the number is the
  account's minimum. The 8 that Phase 151's probe saw was SYSTEM's
  minimum on the simh VAX, not a system-wide value.
- The new password is checked against a dictionary (PWDINDIC) unless the
  account has DISPWDDIC.
- It is checked against the history list (PWDINHIS) unless the account
  has DISPWDHIS. VMS keeps the list in a file of its own,
  `SYS$SYSTEM:VMS$PASSWORD_HISTORY.DATA`, not in the UAF. A password
  replaced is added to it. Entries are kept for 365 days, and an
  account's list holds 60; the logical names
  `SYS$PASSWORD_HISTORY_LIFETIME` and `SYS$PASSWORD_HISTORY_LIMIT` change
  these. An account's entries go when the account is removed.
- LOCKPWD refuses the change (PWDLOCKED). A change resets the
  password's date and clears PWD_EXPIRED.

### S.3 What govax has

The "Starting point" list stands. The survey adds:

- **The console asks no password.** `cmd/govax`'s `checkLogin`: whoever
  starts govax at the host is trusted to be any account (the author's
  request, 2026-12-06). Only SSH asks for a password. VMS's forced
  change asks for no old password, so a forced change at the console
  needs none either. A headless system has no console login. The
  console forces the change too (the survey's review, 2).
- **A session's start** (`dclshell`'s `startInteractive`) writes the
  welcome, then the last logins' lines, then runs the login procedures.
  The warnings and the forced change go between the last logins' lines
  and the login procedures, where VMS has them.
- **The authorization file** is JSON, `"version": 1`. A version 2 lets
  a reader tell a record from before this phase (D.1).
- **A password check is an Argon2id hash**, about 24 ms on the
  development machine (M5 Max), and longer on slower hosts. Checking a
  new password against 60 history entries, each with its own salt,
  would take 60 hashes: over a second here. D.1 gives an account's
  history one salt, so one hash checks the whole list.
- **No `$GETUAI` or `$SETUAI`.** Only `vmsdef`'s generated tables name
  them. VMS has no `F$GETUAI` lexical. D.6 of the plan has nothing to
  do.
- **ADDUSER.COM** passes `/PASSWORD`, so after this phase its new
  account's password is pre-expired, as on VMS.
- **`TestUAF95Round3Oracle`** replaces VMS's `Pwdminimum` and
  `Pwdlifetime` (`unkeptLines`). Subtask 4 removes that replacement.

## Decisions

The plan's proposals, rewritten after the survey; the review's four
answers are kept.

- **D.1 The record.** The file becomes version 2. A record gains:
  - the password lifetime (none, or a duration);
  - the minimum length;
  - the account's expiration (none, or a time);
  - whether the password is pre-expired;
  - the password history: one salt, and the hashes of the passwords
    the user chose, each with the date it was replaced (S.3). A
    password AUTHORIZE gives has no entry (round 1's A07, round 2's
    K01).

  A version 1 record reads as: no lifetime, minimum 8 (what SET
  PASSWORD has enforced so far), no expiration, and not pre-expired
  (review 1). DEFAULT, the template, which never logs in, takes a new
  file's values instead (the hands-on test's review, 2026-12-07). A new file's DEFAULT is VMS 7.1's: 90 days, minimum 6,
  pre-expired. SYSTEM has minimum 8, is not pre-expired (review 4), and
  has no lifetime (the survey's review, 1; VMS's has 30 days, a
  difference for DEVIATIONS.md). The history list is in the record, not a
  file of its own. No program can tell the difference: govax has no
  service that reads either. Removing an account removes its history,
  as on VMS. The limits are 60 entries and 365 days, unless
  `SYS$PASSWORD_HISTORY_LIMIT` and `SYS$PASSWORD_HISTORY_LIFETIME` are
  defined in the system table.
- **D.2 AUTHORIZE** takes `/PWDLIFETIME` (`/NOPWDLIFETIME`, `NONE`),
  `/PWDMINIMUM`, `/PWDEXPIRED` (`/NOPWDEXPIRED`), and `/EXPIRATION`
  (`/NOEXPIRATION`) on ADD, MODIFY, and COPY, with VMS's value forms.
  The probe's P153Q settles the messages for bad values. `/PWDEXPIRED`
  is the default whenever `/PASSWORD` is given, so MODIFY's
  `/PASSWORD` pre-expires the password, as on VMS (S.2). An
  administrator who gives SYSTEM its first password with AUTHORIZE, not
  SET PASSWORD, must then change it at the next login. USERS-GUIDE.md's
  walkthrough says so. PWDLESSMIN is given for any password shorter than
  the record's minimum. The full report shows the four fields as VMS
  7.1's did. The PWD_EXPIRED flag, kept already, now does something.
- **D.3 At login**, interactive, at the console and in a session, in
  this order:
  1. LoginRecord's checks gain the expired account and the PWD_EXPIRED
     flag (with the message C01 and B02 show).
  2. The welcome and the last logins' lines.
  3. An expired password (pre-expired, or its lifetime has passed, as
     H01 and G01 settle):
     - with DISFORCE_PWD_CHANGE: the last warning, and PWD_EXPIRED set;
     - with LOCKPWD: `Your password has expired; contact your system
       manager`, and the login ends (L01);
     - otherwise the forced change, with SET PASSWORD's rules for the
       new password (D.5), checked after the verification, each refusal
       followed by `Please try again or press <CTRL/Y> to abort login`
       and the question again (A01–A04). Ctrl/Z asks again; Ctrl/Y
       abandons the login, which then changes nothing in the record
       (A05, X01). In a session the connection
       ends; at the console govax exits with status 1, as a refused
       login does now.
  4. A password within five days of expiry: the warning, with the bell.

  An account with no password has nothing to expire. The console
  applies all of it, the forced change included (the survey's review,
  2): it asks no old password, as VMS's forced change doesn't, and an
  abandoned change exits govax with status 1.
- **D.4 SSH** (review 3): `CheckRemoteLogin` refuses an expired account
  and the PWD_EXPIRED flag as `RemoteRefused`, with the same delay as
  any refusal. It accepts an expired password, and the change is made at
  the session's terminal (D.3).
- **D.5 SET PASSWORD and the forced change** share one check of a new
  password, after the verification: the account's minimum (INVPWDLEN
  with that minimum), the syntax, different from the current password
  (PWDNOTDIF), and not in the history list (PWDINHIS) unless DISPWDHIS
  is set. SET PASSWORD's messages are `%SET-F-INVPWDLEN, password length
  must be between 10 and 32 characters; password not changed`,
  `%SET-F-PWDNOTDIF, new password must be different from current
  password` (no "; password not changed", which govax's adds today), and
  `%SYSTEM-F-PWDINHIS, password found in history list; please choose a
  new password`. The forced change writes the same texts capitalized,
  with no prefix. A change remembers the new password in the history,
  clears pre-expiry and PWD_EXPIRED, and sets the date. LOCKPWD is as
  now. The dictionary (DISPWDDIC) is not checked: govax ships no
  dictionary. DEVIATIONS.md records this. `/GENERATE`, GENPWD, and
  `/SECONDARY` stay out.
- **D.6 `$GETUAI` and `$SETUAI`**: govax has neither (S.3). Out of scope.
- **D.7 Batch jobs** ask no password, so a password's expiry doesn't
  apply to them. An expired account's job, and a PWD_EXPIRED account's,
  are refused at the job's login (J01: started, no log, no login
  recorded).
- **D.8 Unconfirmed until the probe** (subtask 2): the five days'
  warning period (E01, E02), the message texts and the lines' order,
  and what follows each refusal at the forced change. These are logged
  as unconfirmed in DEVIATIONS.md if the run doesn't settle them.

## The probe

`testdata/pwd153` (written 2026-12-07; its README says how to run it):
PWD153.COM, run as SYSTEM, adds 14 accounts: P153ADM, an administrator
of the probe's own, and 13 others, each in the state its case needs. Then
`pwd153.script` runs under `ttprobe.py`. It logs SYSTEM out, logs in as
each account in turn, and never types SYSTEM's password. The cases:

| Case | Asks |
| ---- | ---- |
| E01, E02 | The warning 4 days 23 hours before expiry, and none 5 days 1 hour before |
| A01–A05 | The forced change: verifications that differ, too short, the same as the old, Ctrl/Z, Ctrl/Y |
| X01 | The account after the abandoned changes (last login, failures) |
| A06, A07 | The change made; SET PASSWORD back to the first password (history), then a third |
| B01, B02 | DISFORCE_PWD_CHANGE: the last warning, then the refusal |
| C01, D01 | An account expired long ago, and one just expired |
| H01 | Pre-expired with no lifetime: forced or not |
| L01 | Pre-expired with LOCKPWD; SET PASSWORD under LOCKPWD |
| M01 | SET PASSWORD with a minimum of 10 |
| N01 | DISPWDHIS: back to the password before |
| J01 | Batch jobs: pre-expired, an expired account, PWD_EXPIRED |
| G01 | A lifetime run out by the clock |
| Z98, Z99 | Every account afterward, SHOW INTRUSION; the cleanup |

PWD153.COM also tries AUTHORIZE's new qualifiers' values, good and bad,
on P153Q.

## The probe's run, round 1 (2026-12-07)

The author ran `pwd153` on the simh VAX (VMS V7.1);
`testdata/pwd153/vax/pwd153.raw`. Every login was at the console, OPA0.
SYSLOGIN's terminal inquiry follows each login's last line, and
AUDIT$SERVER's OPCOM messages are interleaved with the output, as
on that system. Three cases stopped: G01 and H01 because their accounts
were never made (PWD153.COM's UICs `[153,8]` and `[153,9]` aren't octal;
AUTHORIZE said `%UAF-E-UICERR`), and L01 because VMS refused the login
(below).

| Case | VMS 7.1 did | For govax |
| ---- | ----------- | --------- |
| setup | `/PWDMINIMUM=12` taken (no limit of 10). `/PWDLIFETIME=0` shows `(none)`. `/PWDLIFETIME=FROB` and `/EXPIRATION=FROB`: `%CLI-W-IVVALU, invalid value syntax - see command documentation`, nothing else. `/PASSWORD` shorter than the minimum: `%UAF-I-PWDLESSMIN`. `/PASSWORD` alone: `(pre-expired)`; with `/NOPWDEXPIRED`: the date. SHOW/BRIEF's directory column says `Expired` for an expired account, as it says `Disuser`. | AUTHORIZE (subtask 4). |
| S00 | The report: `Expiration:  1-JAN-2001 00:00` (or `(none)`), `Pwdlifetime:          4 23:00` (days, then hh:mm, right-aligned in 16), `Pwdchange:   7-DEC-2026 14:14` or `(pre-expired)`; the flags `DisForce_Pwd_Change`, `LockPwd`, `DisPwdHis`, `Pwd_Expired` (shown before DisForce_Pwd_Change, Z98). | Subtask 4. |
| E01 | 4 days 23 hours before expiry: after the welcome line, `\a\aWARNING - Your password expires on Saturday, 12-DEC-2026 13:14` (one hyphen, a comma after the day, two bells; the time to the minute). | Confirmed (D.3). |
| E02 | 5 days 1 hour before: no warning. The period is five days. | Confirmed. |
| A01 | The forced change: after the welcome line a blank line, `\a\a\aYour password has expired; you must set a new password to log in`, two blank lines, `New password: `, then `Verification: `. A verification that differs: `New password verification error; please try again` and `Verification: ` again. | D.3. |
| A02 | Too short: the verification is asked first, then `Password length must be between 6 and 32 characters; password not changed`, `Please try again or press <CTRL/Y> to abort login`, two blank lines, `New password: `. No `%SET-` prefix. | D.3, D.5. |
| A03 | The same as the current one: `New password must be different from current password`, then as A02. | D.3. |
| A04 | Ctrl/Z at `New password:`: `Please try again or press <CTRL/Y> to abort login`, and asked again. | D.3: Ctrl/Z doesn't abandon. |
| A05 | Ctrl/Y: `*INTERRUPT*`, and the login ends. | D.3. |
| X01 | After A01–A05: no login recorded, Login Fails 0, still pre-expired. | An abandoned change changes nothing. |
| A06 | The change made: nothing is written; the login goes on. The password's date is the change's. | D.3. |
| A07 | The next login: no forced change. SET PASSWORD back to the first password (set by AUTHORIZE) was **taken**. | A password AUTHORIZE sets doesn't enter the history (D.1, D.5). |
| B01 | DISFORCE_PWD_CHANGE: after the welcome line, `\a\a\aWARNING - Your password has expired; update immediately with SET PASSWORD!`, and the login goes on. PWD_EXPIRED is set (Z98). | D.3. |
| B02 | The next login: after `Password:`, before the welcome, `Your password has expired; contact your system manager`; refused. Login Fails stays 0. | D.3. |
| C01, D01 | An expired account: `Your account has expired; contact your system manager`, before the welcome; refused. D01 expired three minutes after setup. Login Fails 0. | D.3. |
| L01 | Pre-expired with LOCKPWD: after the welcome line, `Your password has expired; contact your system manager` (no bells), and the login ends. No login recorded. | D.3: no forced change for LOCKPWD; refused. |
| M01 | Minimum 10: `%SET-F-INVPWDLEN, password length must be between 10 and 32 characters; password not changed`. | Confirmed (D.5). |
| N01 | DISPWDHIS: SET PASSWORD back to the first was taken, but the first had been set by AUTHORIZE (A07), so this says nothing. | Round 2. |
| J01 | Batch: a pre-expired password's job ran (its non-interactive login recorded, the password still pre-expired). An expired account's job and a PWD_EXPIRED account's job were started, left no log, and recorded no login. | D.7: both refused. |
| Z98 | As above. SHOW INTRUSION needed SECURITY (`%SYSTEM-F-NOSECURITY`), which P153ADM lacked. | Round 2. |

Round 2 (`pwd153r2`, the README's "Round 2"), for the author to run,
asks what round 1 missed: H01 and G01, the history list's refusal at SET
PASSWORD and at the forced change, AUTHORIZE's `/PWDEXPIRED` and
`/NOPWDEXPIRED` without `/PASSWORD`, whether AUTHORIZE's `/PASSWORD`
clears PWD_EXPIRED, and SHOW INTRUSION.

## The probe's run, round 2 (2026-12-07)

`testdata/pwd153/vax/pwd153r2.raw`. The author stopped a first attempt
in K02, removed its accounts, and ran the whole round again. The log
holds both; the second START is the run.

| Case | VMS 7.1 did | For govax |
| ---- | ----------- | --------- |
| H01 | Pre-expired with no lifetime: the login goes on, with no change asked and no warning. | Not expired (D.3; `uaf`'s `PasswordExpired`, fixed). |
| K01 | SET PASSWORD to KA, to KB, then back to KA: `%SYSTEM-F-PWDINHIS, password found in history list; please choose a new password`. KB to KB: `%SET-F-PWDNOTDIF, new password must be different from current password`. Both after the verification. | D.5. |
| K02 | AUTHORIZE's `/PWDEXPIRED` with no `/PASSWORD`: `(pre-expired)`. | D.2. |
| K03 | The forced change, at a login with a last login: the welcome line, `    Last interactive login on Monday,  7-DEC-2026 14:33`, a blank line, the bells and the message. KA, in the history: `Password found in history list; please choose a new password`, `Please try again or press <CTRL/Y> to abort login`; KC taken. | D.3, D.5. |
| K04 | `/PWDEXPIRED` and then `/NOPWDEXPIRED`, with no `/PASSWORD`: the date of the last change is shown again. Pre-expiry is a mark over the date, not a date of its own. | D.2: `/NOPWDEXPIRED` clears the mark only (the record's separate field). |
| P01 | DISFORCE_PWD_CHANGE's last warning, as B01. | Confirmed. |
| P02 | `Pwd_Expired DisForce_Pwd_Change`; AUTHORIZE's `/PASSWORD=.../NOPWDEXPIRED` clears PWD_EXPIRED. | D.2. |
| G01 | A lifetime run out by the clock: the same forced change as a pre-expired password. `Pwdlifetime:          0 00:02`. | D.3. |
| Z98 | SHOW INTRUSION: no records. The refusals of expired accounts and passwords made none. | D.3: no break-in records. |

## Questions for the review

1. **D.1: existing records.** Should a record written before this phase
   never expire (proposed), or take DEFAULT's 90 days from its last
   change, as a VMS upgrade would? The second could lock users out of a
   system on its first start after the upgrade.
2. **D.2: ADD's pre-expired password.** VMS's ADD gives a pre-expired
   password through DEFAULT. Should govax's do the same (proposed), which
   changes what `@SYS$MANAGER:ADDUSER` and the user's guide's examples
   do?
3. **D.4: SSH.** A forced change at the session's terminal (proposed),
   or the SSH protocol's own password change, which some clients offer
   (`keyboard-interactive`)?
4. **SYSTEM's password.** Phase 95's new file gives SYSTEM a pre-expired
   password, as VMS does. With this phase it would have to be changed at
   the first login. Is that wanted at the console of a new govax, where
   it is the only account?

## The review (2026-12-07)

1. **Existing records** never expire. Few govax systems exist, so the
   risk is narrow.
2. **ADD** gives a pre-expired password, as VMS's does through DEFAULT.
3. **SSH**: the forced change is at the session's terminal.
4. **SYSTEM's password** is not pre-expired in a new file, a courtesy
   to the person starting a new govax (VMS's is; a deliberate
   difference, for DEVIATIONS.md).

## Questions after the survey

1. **SYSTEM's lifetime in a new file.** VMS 7.1's new SYSTEM has a
   30-day lifetime (S.2). With that lifetime, the console's SYSTEM would
   have to choose a new password every 30 days, even though the console
   asks no password. Proposed: no lifetime, as with review 4's courtesy;
   DEVIATIONS.md records the difference. The other choice is VMS's 30
   days.
2. **The console** asks no password (S.3). Proposed: it applies D.3 in
   full, as VMS's console does: the warnings, and a forced change of an
   expired password ("New password:", "Verification:"; VMS asks no old
   password there either). An administrator can then make the console's
   user choose their own password, and an abandoned change exits govax.
   The other choice: the console warns only, since no password was used
   to log in there.

## The survey's review (2026-12-07)

1. **SYSTEM's lifetime** in a new file: none.
2. **The console** forces the change of an expired password, as VMS's
   does.

## Subtasks (as now seen)

1. **Survey.** The manuals, the earlier probes, and what govax has (S.1
   to S.3); the decisions and subtasks rewritten; the probe written
   (`testdata/pwd153`). The author reviews the result. (done 2026-12-07)
2. **The probe** run by the author on the simh VAX: rounds 1 and 2
   ("The probe's run"). (done 2026-12-07)
3. **The record** (D.1): version 2, the new fields, the history list and
   its limits, the new file's values, a version 1 file's reading. (done
   2026-12-07)
4. **AUTHORIZE** (D.2): the qualifiers, their default pre-expiry,
   PWDLESSMIN, the full report, the uaf95 oracle's fields restored; HELP
   AUTHORIZE. (done 2026-12-07)
5. **SET PASSWORD's rules** (D.5): the account's minimum, the history,
   the clearing of PWD_EXPIRED; the check the forced change shares.
   (done 2026-12-07)
6. **Login** at the console and in a session (D.3): the refusals, the
   warnings, the forced change. (done 2026-12-07)
7. **SSH** (D.4), and batch jobs (D.7). (done 2026-12-07)
8. **The oracle** for `pwd153`, and DEVIATIONS.md (the dictionary,
   SYSTEM's new record, the history's place, what the probe leaves
   unconfirmed). (done 2026-12-07)
9. **Documents**: USERS-GUIDE.md (accounts, logging in, SET PASSWORD,
   the administrator's walkthrough and its AUTHORIZE `/PASSWORD`), HELP
   for AUTHORIZE and SET PASSWORD, VAX-VMS-INTERNALS.md, PLAN.md. (done
   2026-12-07)

## Hands-on checks by the author

Over SSH from a real client, and at the console: a pre-expired account's
first login and its forced change; the warning before expiry; an
expired account refused; SET PASSWORD's minimum and history.

## Out of scope

- Generated passwords (`/GENERATE_PASSWORD`, GENPWD).
- The password dictionary (DISPWDDIC).
- Secondary passwords (`PWD2_EXPIRED`, `/PASSWORD=(a,b)`). They would
  need a second "Password:" prompt and a second SSH password, which
  makes them more than cheap.
- Access times and primary days.
- `$GETUAI` and `$SETUAI` (D.6).
- `Username: NAME/NEW_PASSWORD`: govax's console asks no username, and
  SSH's username comes from the client.

## Where things stand

The phase is done (2026-12-07): every subtask, 1 to 9, and the fixes the
author's first hands-on test found. Left for later:

- The author's hands-on checks (above): over SSH from a real client and
  at the console, a pre-expired account's first login and its forced
  change, the warning before expiry, an expired account refused, and
  SET PASSWORD's minimum and history. In particular Ctrl/Y at the
  single-user console's forced change, which no automated test types:
  the driven console's driver may echo its own `Interrupt` there before
  govax's `*INTERRUPT*` (unverified; a session's echo is quiet).
- DEVIATIONS.md's Phase 153 entry: the dictionary, and the choices the
  probe left unconfirmed.
- The out-of-scope items above, should they be wanted: generated and
  secondary passwords, access times, `$GETUAI`/`$SETUAI`,
  `/NEW_PASSWORD`.

## Progress log

- 2026-12-07: planned, from Phase 151's subtask 8 and the author's
  decision there. A search of the VMS manuals for LOGINOUT's messages was
  not allowed in this session; the survey reads them.
- 2026-12-07: the author's review ("The review"): existing records
  never expire; ADD's password pre-expired; the forced change at the
  session's terminal; SYSTEM's password not pre-expired.
- 2026-12-07: subtask 1, the survey (S.1 to S.3). The manuals read:
  the security guide, AUTHORIZE's reference, *System Messages*, and the
  DCL Dictionary. Found: `/PWDEXPIRED` is the default whenever
  AUTHORIZE sets a password; INVPWDLEN's minimum is the account's, so
  SET PASSWORD's fixed 8 was SYSTEM's own minimum; VMS's new SYSTEM
  record has a 30-day lifetime and a minimum of 8; VMS keeps the history
  list in a file of its own; govax's console asks no password; govax
  has no `$GETUAI`. The history list is to have one salt per account,
  since one Argon2id hash takes about 24 ms here. The decisions are
  rewritten (D.1 to D.8) and the probe is written, `testdata/pwd153`:
  23 cases on 14 accounts, run from SYSTEM's console without typing
  SYSTEM's password. Two questions for the author.
- 2026-12-07: the author's review of the survey ("The survey's
  review"): SYSTEM has no lifetime in a new file; the console forces the
  change of an expired password. D.1 and D.3 updated.
- 2026-12-07: subtask 3, the record. `internal/uaf`'s file is version 2:
  a record has `password_lifetime` (a VMS delta time,
  `"90-00:00:00.00"`; `uaf.Lifetime`, `ParseLifetime`, which AUTHORIZE
  will use), `password_minimum` (always written, since 0 is a value),
  `password_pre_expired`, `expiration`, and `password_history`. A
  version 1 file is read as version 2 (`upgrade`): minimum 8, nothing
  else set. A new file's DEFAULT has 90 days, minimum 6, pre-expired;
  SYSTEM minimum 8 only. `Record.SetPassword` sets a password with its
  history entry, retires the one it replaces, and holds the list to
  `HistoryLimits` (VMS's 60 and 365 days by default; the logical names
  are read by the callers, subtasks 5 and 6). `InHistory` checks a
  proposed password with one hash per salt (one, normally).
  `AccountExpired`, `PasswordExpires`, and `PasswordExpired` are the
  login's tests. A pre-expired password counts as expired whatever the
  lifetime, until H01 says otherwise. With no password, nothing
  expires. AUTHORIZE's ADD, COPY, and RENAME now `ForgetPassword`, so a
  copied account doesn't inherit the source's history. A record's field
  error now names the field's line, not the username's (`valueError`'s
  `field`). Not yet: AUTHORIZE and SET PASSWORD still set the password
  directly, without a history entry (subtasks 4 and 5). Choices left
  unconfirmed: past the count limit the oldest entry is dropped (the
  security guide says VMS then requires generated passwords), and the
  history is recorded under DISPWDHIS too.
- 2026-12-07: subtask 2, the probe's round 1, run by the author
  (`vax/pwd153.raw`) and recorded ("The probe's run, round 1"). Settled:
  the five days' warning and its text, the forced change's text and
  each refusal (checked after the verification; asked again until
  Ctrl/Y), the refusals' texts for an expired account and for
  PWD_EXPIRED, LOCKPWD's refusal at an expired password, the minimum's
  INVPWDLEN, and batch jobs (an expired password runs; an expired
  account and PWD_EXPIRED don't). Found: a password AUTHORIZE sets
  doesn't enter the history. My error lost G01 and H01 (non-octal UICs
  in PWD153.COM, now fixed). Round 2 written, `pwd153r2`, for those two,
  the history's refusal, AUTHORIZE's `/[NO]PWDEXPIRED` alone, whether
  AUTHORIZE clears PWD_EXPIRED, and SHOW INTRUSION.
- 2026-12-07: subtask 2's round 2, run by the author
  (`vax/pwd153r2.raw`) and recorded ("The probe's run, round 2"). Both
  logs are trimmed at `#### END`: what followed was the author's own
  session. Settled: a pre-expired password with no lifetime isn't
  expired; the history refusal's texts, at SET PASSWORD and at the forced
  change; `/PWDEXPIRED` and `/NOPWDEXPIRED` alone; AUTHORIZE's
  `/PASSWORD` clears PWD_EXPIRED; a lifetime run out by the clock forces
  the change; no intrusion records. `uaf` follows: `PasswordExpired`
  needs a lifetime, and `SetPassword` takes a `PasswordChange` whose
  `Remember` is false for AUTHORIZE's passwords. Subtask 2 done.
- 2026-12-07: subtask 4, AUTHORIZE. ADD, COPY, MODIFY, and DEFAULT take
  `/[NO]PWDLIFETIME` (NONE and 0 are none), `/PWDMINIMUM` (0 to 255),
  `/[NO]PWDEXPIRED`, and `/[NO]EXPIRATION` (`authorize.dcl`). A bad
  lifetime or time is `%CLI-W-IVVALU` with no segment line, and changes
  nothing (P153Q). `/PASSWORD` pre-expires unless `/NOPWDEXPIRED` goes
  with it, clears PWD_EXPIRED (P02), and enters no history (round 1's
  A07; `Record.SetPasswordHash`). `/PWDEXPIRED` and `/NOPWDEXPIRED` alone
  set the mark only, so the change's date comes back (K04). A password
  under the minimum is taken, PWDLESSMIN ahead of MDFYMSG (P153Q); ADD
  and COPY say it ahead of ADDMSG and COPMSG (unconfirmed: the probe
  asked MODIFY). The pre-expired mark is kept with no password, which
  `/NOPASSWORD` gives too: VMS 7.1's SHOW said "(pre-expired)" after
  `/NOPASSWORD` (Phase 95's case 46); `PasswordExpired` already says no
  password never expires. The full report's Expiration, Pwdminimum,
  Pwdlifetime (`90 00:00`, `0 00:02`), and Pwdchange (`(pre-expired)`)
  are the record's; a date's day is blank-padded (` 7-DEC-2026 14:14`),
  the last logins' too. The brief report shows "Expired" for an expired
  account; a disabled one still says "Disuser" (which wins is
  unconfirmed). The `Utility` takes `Now` (the system's clock, now
  `corevms.System.Now`), `ParseTime` (DCL's, so `/EXPIRATION=TOMORROW`
  and `"+30-"` work as `/SINCE`'s do), and `HistoryLimits`. The uaf95
  oracle compares every field now (`unkeptLines` gone); case 123's
  reason is only `/ACCESS`. HELP: UAFHELP's qualifiers, and DCL's HELP
  AUTHORIZE and USERS-GUIDE.md no longer say the qualifiers are refused
  (subtask 9 finishes the documents). Tests: `authorize/expiry_test.go`
  (P153Q's MODIFYs replayed, the report's lines, PWDLESSMIN on ADD and
  COPY) and console's `TestAuthorizeExpirationTimes`. Round 2's log had
  grown past its trim (the driver kept writing after `#### END`): put
  back as committed.
- 2026-12-07: subtask 5, SET PASSWORD's rules. `uaf`'s
  `CheckPasswordForm` (the account's minimum, at most 32, then the
  characters) and `CheckPasswordReuse` (not the current password, then
  not in the history unless DISPWDHIS) return a `Refusal`, the reason
  only; SET PASSWORD checks the old password between them, as before.
  `ChangePassword` sets a password the user chose: remembered, not
  pre-expired, PWD_EXPIRED cleared. `dclshell`'s `passwordRefusal` has
  the words, which the forced change will capitalize: PWDNOTDIF without
  "; password not changed" (K01), and the history's refusal
  `%SYSTEM-F-PWDINHIS`, SS's condition with the fatal severity shown
  (its status unconfirmed). `corevms`'s `PasswordHistoryLimits` reads
  `SYS$PASSWORD_HISTORY_LIMIT` and `_LIFETIME` from the system table at
  executive mode (the guide's `DEFINE/SYSTEM/EXEC`); a value not a number
  in range counts as undefined (unconfirmed). AUTHORIZE now gets them too.
  The fixed minimum of 8 is gone: the multitest accounts copy DEFAULT's 6.
  Choices left unconfirmed: an empty new password is refused even with a
  minimum of 0 (INVPWDLEN). Tests: `uaf/newpassword_test.go`, multitest's
  `TestSetPasswordRules` (M01, K01, A07, DISPWDHIS, a limit of 1, the
  marks cleared).
- 2026-12-07: subtask 6, the login. `corevms.LoginRecord` takes the time
  and refuses an expired account (ACNTEXPIR) and PWD_EXPIRED (PWDEXPIR);
  a `LoginError`'s `Says` is what the terminal shows, VMS 7.1's "Your
  account has expired; contact your system manager" (C01) and "Your
  password has expired; ..." (B02), which the console's `checkLogin` and
  a refused remote login (`serveLogin`) now write; `CheckRemoteLogin` and
  `RemoteLoginPossible` take the time too. Every login path goes through
  it, batch jobs included. `dclshell`'s `loginpassword.go` is D.3's
  steps 3 and 4, after the last logins' lines: LOCKPWD ends the login
  (L01), DISFORCE_PWD_CHANGE gives the last warning and sets PWD_EXPIRED
  (B01), an expired password is changed (A01 to A06, K03, G01: the
  texts and blank lines as the probe logged them, each refusal
  capitalized from SET PASSWORD's, the bells), and the five days'
  warning (E01, with the day blank-padded as the last logins' lines
  are, unconfirmed). A session reads the passwords with
  `readLoginSecret`: Ctrl/Y, which DCL takes while `loginRead` is set,
  drops the read so the driver doesn't prompt again, and the login
  writes `*INTERRUPT*`. An abandoned login, or LOCKPWD's, is taken back
  (`Environment.UndoLogin`: the last login's time restored, X01) and the
  session's process goes with no logout report. Single-user govax's
  console calls `ConsoleLoginPassword` before the login procedures: an
  abandoned login exits with status 1; a multiuser console's abandoned
  session shuts the system down (its process deleted) and exits with
  status 1 (`LoginUndone`). govax's choices, unconfirmed: a one-shot
  command (`govax "command"`) skips steps 3 and 4 as it skips the login
  procedures; LOCKPWD is checked before DISFORCE_PWD_CHANGE; Ctrl/Z at
  "Verification:" starts again at "New password:"; at the host's input
  read a line at a time, its end abandons the login; no blank line after
  a change made (VMS's log has audit lines there). Test helpers that
  gave a password with no date (multitest's `setPasswords`, sshline's
  system) now give it as `/NOPWDEXPIRED` does, dated now: DEFAULT's
  lifetime made an undated password long expired. Tests: multitest's
  `TestForcedPasswordChange` and `TestLoginPasswordRules`, cmd/govax's
  `TestRun_expiredPassword`.
- 2026-12-07: subtask 7, SSH and batch jobs. Subtask 6's `LoginRecord`
  did the work; this subtask tests it. `CheckRemoteLogin` refuses an
  expired account and PWD_EXPIRED as `RemoteRefused` (with the decoy's
  hash, so the time is any refusal's, and no break-in record, as round
  2's Z98 found), and lets an expired password in. sshline's
  `TestSSHExpiredPassword`: a pre-expired password is changed at the
  session's terminal over SSH, and an account that expired after the
  listener's look is refused when the login is served, the session
  showing VMS's text and ending with status 1. multitest's
  `TestBatchExpiry` (J01): a pre-expired password's job runs and leaves
  it pre-expired; an expired account's job and a PWD_EXPIRED account's
  leave no log and record no login.
- 2026-12-07: subtask 8, the oracle and DEVIATIONS.md. `TestPwd153Oracle`
  (`internal/multitest/pwd153oracle_test.go`) replays both rounds' 21
  login cases, each at a session of its own: the first three SENDs are
  the login, VMS's password piece is held to the session's first output
  (with the Return's line feed), and the rest go through Phase 150's
  `oracleReplay`. The accounts are made with govax's AUTHORIZE as the
  probe's procedures made them; G01's lifetime and D01's expiration are
  run out by setting the record just before. Masks: the console login's
  license and LOGOPRCON lines, the welcome, SYSLOGIN's terminal inquiry,
  AUDIT$SERVER's OPCOM messages and their stray lines, a day and time to
  the minute, and the logout line's final line feed (VMS ends a record
  with CR). Found and fixed: VMS writes a blank line after a forced
  change made (A06, K03, G01); govax now does. The one difference left
  is the run's: M01#5's INVPWDLEN wraps at the session's 80 columns,
  where the VAX's console had 132. The administrator's cases (AUTHORIZE's
  reports, J01's jobs) are left to the other tests. DEVIATIONS.md: a
  Phase 153 entry (no dictionary, SYSTEM's new record, the history's
  place and pruning, version 1 records, the console, the unconfirmed
  choices, what isn't provided), and Phase 95's, 147's, and 151's items
  this phase did, marked resolved where they were written.
- 2026-12-07: subtask 9, the documents. USERS-GUIDE.md: startup's
  login step, the refusals, "Password and account expiration" in
  Accounts and logging in (the rules, the warning, the forced change,
  DISFORCE_PWD_CHANGE, LOCKPWD, batch jobs, the history and its logical
  names), AUTHORIZE's flags, the walkthrough's pre-expired password,
  ADDUSER's new line, SSH accounts, SET PASSWORD's minimum and messages,
  and the differences list. The examples were run on govax (a scratch
  authorization file under a throwaway profile, removed after).
  ADDUSER.COM says its account's password is pre-expired
  (`TestAddUser` holds it). HELP SET PASSWORD and HELP AUTHORIZE
  (DCL's), and UAFHELP's `/FLAGS` (which said only DISUSER did
  anything); the libraries regenerated. VAX-VMS-INTERNALS.md: 7.15's
  record, "A password's life", the login's refusals, "An expired
  password at login", 7.19's check, the differences, the file map.
  PLAN.md: the index and a summary. Phase done.
- 2026-12-07: the author's hands-on test, first findings. (1) ADDUSER's
  password prompts ran together on one row: since Phase 152 the console
  is a driven terminal, which echoes nothing of a no-echo read, its
  Return included, as VMS's driver does; ADDUSER.COM now ends each row
  itself (`write sys$output ""`), as a VMS procedure must. multitest's
  `TestAddUserPasswordRows` holds it at a driven console (it fails on
  the old procedure). (2) An account ADDUSER added on the author's
  system wasn't made to change its pre-expired password over SSH: the
  file was version 1, so its DEFAULT had been read as "no lifetime,
  minimum 8", and a pre-expired password with no lifetime doesn't
  expire (H01). The author's decision: a version 1 file's DEFAULT takes
  a new file's rules (90 days, minimum 6, pre-expired); the other
  records still never expire (`upgrade`, `TestUpgrade`). A file already
  upgraded keeps its DEFAULT: `AUTHORIZE MODIFY
  DEFAULT/PWDLIFETIME=90-/PWDMINIMUM=6/PWDEXPIRED` gives it VMS's.
