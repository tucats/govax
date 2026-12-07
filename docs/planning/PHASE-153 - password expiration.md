# Phase 153 — Password expiration

**Status:** planned 2026-12-07, from Phase 151's subtask 8; the plan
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
    replaced, each with its date (S.3).

  A version 1 record reads as: no lifetime, minimum 8 (what SET
  PASSWORD has enforced so far), no expiration, and not pre-expired
  (review 1). A new file's DEFAULT is VMS 7.1's: 90 days, minimum 6,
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
     - otherwise the forced change, with SET PASSWORD's rules for the
       new password (D.5) and the refusals A01–A05 show. Ctrl/Y (and
       Ctrl/Z, per A04) abandons the login. In a session the connection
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
  password, in this order: the account's minimum (INVPWDLEN with that
  minimum), the syntax, different from the current password (PWDNOTDIF),
  and not in the history list (PWDINHIS) unless DISPWDHIS is set. A
  change adds the password it replaces to the history, clears
  pre-expiry and PWD_EXPIRED, and sets the date. LOCKPWD is as now. The
  dictionary (DISPWDDIC) is not checked: govax ships no dictionary.
  DEVIATIONS.md records this. Where the history check comes among the
  others is for the probe (A03, A07). `/GENERATE`, GENPWD, and
  `/SECONDARY` stay out.
- **D.6 `$GETUAI` and `$SETUAI`**: govax has neither (S.3). Out of scope.
- **D.7 Batch jobs** ask no password, so a password's expiry doesn't
  apply to them. An expired account, and PWD_EXPIRED, act on them as
  J01 shows. Until the probe is run, an expired account's job is
  refused and PWD_EXPIRED is ignored.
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
2. **The probe** run by the author on the simh VAX.
3. **The record** (D.1): version 2, the new fields, the history list and
   its limits, the new file's values, a version 1 file's reading. (done
   2026-12-07)
4. **AUTHORIZE** (D.2): the qualifiers, their default pre-expiry,
   PWDLESSMIN, the full report, the uaf95 oracle's fields restored; HELP
   AUTHORIZE.
5. **SET PASSWORD's rules** (D.5): the account's minimum, the history,
   the clearing of PWD_EXPIRED; the check the forced change shares.
6. **Login** at the console and in a session (D.3): the refusals, the
   warnings, the forced change.
7. **SSH** (D.4), and batch jobs (D.7).
8. **The oracle** for `pwd153`, and DEVIATIONS.md (the dictionary,
   SYSTEM's new record, the history's place, what the probe leaves
   unconfirmed).
9. **Documents**: USERS-GUIDE.md (accounts, logging in, SET PASSWORD,
   the administrator's walkthrough and its AUTHORIZE `/PASSWORD`), HELP
   for AUTHORIZE and SET PASSWORD, VAX-VMS-INTERNALS.md, PLAN.md.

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

The survey is done and reviewed, and the record (subtask 3) is done
(2026-12-07). Next: the author runs the probe (subtask 2; the README's
steps), and subtask 4, AUTHORIZE. Subtasks 3 to 5 don't need the probe's answers to
start; the login's messages and order do.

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
