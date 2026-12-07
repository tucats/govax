# Phase 153 — Password expiration

**Status:** planned 2026-12-07, from Phase 151's subtask 8; the plan
reviewed by the author the same day ("The review").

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

## Proposed decisions

- **D.1 The record** gains the password lifetime, the minimum length,
  the account's expiration date, and a password history (hashes only,
  for DISPWDHIS). A file written before this phase reads as VMS's
  defaults would give it: no lifetime, minimum 6 (or what SET PASSWORD
  uses now), no expiration. Proposed: a record without the fields
  never expires, so no existing account is locked out by an upgrade.
- **D.2 AUTHORIZE** takes `/PWDLIFETIME`, `/PWDMINIMUM`, `/PWDEXPIRED`
  (`/NOPWDEXPIRED`), and `/EXPIRATION`, with VMS's value forms and
  messages, and shows them in its full report, as Phase 95's probe
  recorded. ADD copies DEFAULT's, so a new password is pre-expired, as on
  VMS. `TestUAF95Round3Oracle` then compares the fields it now takes
  out.
- **D.3 At login**, in VMS's order, with VMS's messages (the survey finds
  them in the manuals, and the probe records them):
  - an expired account is refused;
  - a password expired with `DISFORCE_PWD_CHANGE` set gives a warning
    and the login goes on;
  - otherwise an expired password makes the user set a new one before
    the login goes on, with SET PASSWORD's rules;
  - a password that expires within VMS's warning period gives a warning.
- **D.4 Over SSH**, the password is checked by the listener, before a
  terminal exists. Proposed: an expired password is accepted there, and
  the forced change happens at the session's terminal, after the
  announcement, as at the console. An expired account is refused at
  authentication, as a wrong password is, with the same delay.
- **D.5 SET PASSWORD** obeys the account's minimum, refuses LOCKPWD's
  accounts, and refuses a password in the history unless DISPWDHIS is
  set. Proposed: no dictionary check (DISPWDDIC); it would need a
  dictionary govax doesn't ship. `/GENERATE` and GENPWD are out of scope.
- **D.6 $GETUAI and $SETUAI**, if govax has them, return and set the new
  items; F$GETUAI-style lexicals likewise. The survey checks what exists.
- **D.7 Batch jobs** run whether the password has expired or not, as on
  VMS (a batch job doesn't log in with a password). An expired account's
  jobs are refused. The survey checks this against the manuals.

## The probe

`pwd153`, scripted for `ttprobe.py`, for the author to run on the simh
VAX. The VAX allows one login at a time, so the cases log out and log
in again at the console, as the probe's TESTER account:

- `/PWDEXPIRED`: the forced change, its prompts and messages, a
  verification that differs, a new password that is too short, the same
  password as before, and Ctrl/Y or Ctrl/Z at the prompt.
- `DISFORCE_PWD_CHANGE` with an expired password: the warning.
- An expired account (`/EXPIRATION` in the past).
- A password near its lifetime's end: the warning. The probe sets a short
  lifetime; how it reaches a time near the end without SET TIME on the
  VAX is for the survey (a lifetime of one day, logged in again the next
  day, is one way).
- `/PWDMINIMUM=10`, LOCKPWD, and the history, at SET PASSWORD.
- AUTHORIZE's SHOW of each.
- A batch job of an account whose password has expired.

The probe's passwords are made up, never the author's.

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

## Subtasks (as now seen)

1. **Survey.** The manuals: AUTHORIZE's qualifiers and their values;
   LOGINOUT's messages for an expired account and password; SET
   PASSWORD's rules for minimum, LOCKPWD, and history; $GETUAI's items.
   What govax has of each. Settle the questions; write the probe. The
   author reviews the result.
2. **The probe** run by the author on the simh VAX.
3. **The record and AUTHORIZE** (D.1, D.2), with the uaf95 oracle's
   fields restored.
4. **Login** at the console and in a session (D.3).
5. **SSH** (D.4).
6. **SET PASSWORD's rules** (D.5).
7. **$GETUAI and the lexicals** (D.6), if they exist.
8. **The oracle** for `pwd153`, and DEVIATIONS.md.
9. **Documents**: USERS-GUIDE.md (accounts, logging in, SET PASSWORD,
   the administrator's walkthrough), HELP for AUTHORIZE and SET
   PASSWORD, VAX-VMS-INTERNALS.md, PLAN.md.

## Hands-on checks by the author

Over SSH from a real client, and at the console: a pre-expired account's
first login and its forced change; the warning before expiry; an
expired account refused; SET PASSWORD's minimum and history.

## Out of scope

- Generated passwords (`/GENERATE_PASSWORD`, GENPWD).
- The password dictionary (DISPWDDIC).
- Secondary passwords (`PWD2_EXPIRED`, `/PASSWORD=(a,b)`), unless the
  survey finds them cheap.
- Access times and primary days.

## Where things stand

Planned and reviewed 2026-12-07. Next: Phase 152; then this phase's
survey.

## Progress log

- 2026-12-07: planned, from Phase 151's subtask 8 and the author's
  decision there. A search of the VMS manuals for LOGINOUT's messages was
  not allowed in this session; the survey reads them.
- 2026-12-07: the author's review ("The review"): existing records
  never expire; ADD's password pre-expired; the forced change at the
  session's terminal; SYSTEM's password not pre-expired.
