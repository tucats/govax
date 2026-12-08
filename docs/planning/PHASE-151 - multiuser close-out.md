# Phase 151 — Multiuser: the milestone and close-out

**Status:** done 2026-12-07. Planned 2026-12-05; begun 2026-12-07. The
author's hands-on checks of the milestone and the walkthrough are not
yet reported ("Hands-on checks by the author").

This phase is part of the multiuser program (Phases 141 and 143–151). The
program's plan, survey, and decisions are in
[Phase 141](PHASE-141%20-%20multiuser.md); this doc refines that plan's
entry for Phase 151 ("Later phases — the subtasks as now seen"). Where the
two differ, this doc wins, and its progress log says why. The program's
"Rules for every commit" (Phase 141, Part C) apply to every subtask here.

Subtask 1 is a survey. It gathers what Phases 141 and 143 to 150 left,
checks the milestone against the system as it stands, settles the open
questions, and rewrites the requirements and subtasks as the phase's
decisions before any other work starts.

## Goal

The multiuser program ends with its milestone met, its VMS probes run,
its behavior under load measured, and its documents finished.

The milestone (Phase 141, "Goal"): four scripted users log in over SSH at
once, as different accounts. Each compiles, links, and runs a program;
two exchange messages through a mailbox; all append to one shared file
under record locks; one runs a CPU-bound image while another types
commands, and the typing user's commands come back promptly; one mounts a
private volume, which is gone when they log out; the operator broadcasts a
message, lists the users, and shuts down. The output of each session, the
files, and the volume's structure all check.

## Starting point

Each phase of the program, 143 to 150, and its "Where things stand"
follow-up list. The probes that each phase ran, or deferred to one round
here. The rules that each phase logged as unconfirmed, listed in
DEVIATIONS.md.

## Governing decisions (Phase 141)

- **The review, question 7, one footing for both modes**: whether the
  single-user console moves onto sessions and `ttline` too is decided
  here, when the cost is known.
- **Every decision of Part B**, which the milestone exercises.

## Survey (subtask 1, 2026-12-07)

### S.1 Where the program stands

Every phase from 141 to 150 is done. What each left, in brief (the full
lists are gathered in subtask 8):

| Phase | Left open |
| --- | --- |
| 141 | Two unconfirmed rules: a `$QIO` to a terminal unit with no line (SS$_DEVOFFLINE), and RMS's open of a terminal that isn't the process's own. |
| 143 | The output queue's water marks on a slow line; a dozen unconfirmed echo rules (DEVIATIONS.md). |
| 144 | Unconfirmed rules for several users: the order of a login's checks, MAXJOBS counting, SHOW USERS's order with several users. The author's hands-on checks are logged. |
| 145 | The gopackages bug (an option action's error dropped before the default verb), worked around; its fix needs a tagged gopackages release. |
| 146 | LIBRARY takes no claim on the library it rewrites; ods2 extends a file a block at a time and reads a whole directory for each lookup. |
| 147 | Nothing to check. A forced exit leaves bitmaps unwritten (a repair is future work: tools/odscheck). |
| 148 | `%DCL-W-CONFLICT` vs `BADQUALIFIERCOMBO`; `SIMVAX$DUA2:` vs `_DUA2:`; SET VOLUME missing; two unsettled DISMOUNT/ALLOCATE rules. |
| 149 | Ten follow-ups: DBG> echo from a file, Ctrl/C's message, a GO's speed (2.6M vs 17M instructions a second), SYS$INPUT a mailbox, CALL's "value returned", SYSDEBUG's runs untested by code, `$STATUS` after Ctrl/Y, and three untested paths. |
| 150 | Three oracle differences that are govax's own (ESC >, a line's end, tt143's G01); its five hands-on checks are not yet reported. |

### S.2 The milestone against the system as it stands

Each part of the milestone, and what the test has to build on:

1. **Four users log in over SSH as different accounts.** Done in
   pieces: `internal/sshline/system_test.go` boots a multitest system in
   system mode behind a real server, with two accounts that have
   passwords (`TestSSHTwoUsers`). The milestone adds two accounts.
2. **Each compiles, links, and runs a program.** Each part works in a
   session: FORTRAN and PLI are offloaded to the host (Phase 146),
   MACRO and LINK yield. `Options.Homes` gives each account a home
   directory on a scratch volume. The milestone uses one FORTRAN, one
   PL/I, and two MACRO programs, so that both offloaded compilers and
   the yielding commands run at once. A compile must not take the test
   past the 30-second rule for PL/I subtests.
3. **Two exchange messages through a mailbox.** No DCL verb creates a
   mailbox (CREATE/MAILBOX is not in govax's grammar), so this takes a
   program. `$CREMBX` puts a temporary mailbox's logical name in
   LNM$TEMPORARY_MAILBOX, which is LNM$JOB, so another user can't see
   it. Proposed: the creator writes the mailbox's device name
   (`F$GETDVI` or the program itself) to a file the other user reads,
   and the other user's program assigns the device by that name. A
   temporary mailbox made with a zero protection mask is open to every
   user on VMS, so neither account needs a privilege. If govax's
   mailbox protection refuses this, the test finds a fidelity question
   for DEVIATIONS.md, not a reason to grant a privilege.
4. **All append to one shared file under record locks.** DCL's
   `OPEN/APPEND/SHARE=WRITE` gives SHRGET, SHRPUT, SHRUPD, and SHRDEL
   (`rms/dclfile.go`), and RMS's sharing and record locks have stood
   since Phase 47. Each user appends lines with their name and a count,
   in a loop that interleaves with the others; the test checks that
   every line is there once and intact.
5. **A CPU-bound image while another user types.** The harness can type
   in the middle of a command in system mode: `TypeWhen` is asked
   between bursts (`runSystem`). `TestFairness` skips system mode
   because a DCL command's yields aren't bursts; a VAX image's quantum
   ends are, so this part runs in both modes. "Promptly" is measured in
   instructions (D.3).
6. **A private volume, gone at logout.** An ordinary user can define a
   RAM disk within `vax.ramdisk.user` (Phase 148), and a plain MOUNT
   makes a private volume. The test checks, from another session, that
   the device is neither mounted nor defined after the owner logs out.
7. **The operator broadcasts, lists the users, and shuts down.**
   `REPLY/ALL`, `SHOW USERS`, and `LOGOUT/SHUTDOWN` at the console
   session (`LoginConsole`), with `System.ShutDown` after the loop
   stops, as `TestSSHShutdownWithUsers` does.
8. **The checks.** Each session's transcript; the shared file's
   records; the scratch volume's structure through
   `rms.MountTable.VerifyVolume` (ods2's ANALYZE/DISK pass, used since
   Phase 47's stress tests).

Nothing in the milestone needs a new feature. The test may still find
bugs, which are fixed in the subtask that finds them.

### S.3 The probes

Every probe that Phase 141's list gave to one console session has run:
`tt143` (the editing keys' echo), `usr144` (the login and LOGOUT text,
SHOW USERS, `F$GETJPI`), `vol148` (MOUNT's kinds), and `opr150` (REPLY,
OPCOM, SHOW TERMINAL, Ctrl/T, a broadcast in the middle of a line).
Each has its oracle test.

What one console session could still settle is the set of rules that
the phases marked unconfirmed after their probes ran. A last probe,
`testdata/mu151`, typed by `tt143/ttprobe.py` as the earlier ones were,
would ask these:

- **Terminals (141, 143, 144)**: a `$QIO` read and write to an idle
  terminal unit; `OPEN/WRITE` of another, idle terminal and RENAME of
  a terminal; a cursor move back of 9 and of 11 columns; Ctrl/U on a
  wrapped row; Up past the oldest recalled command, and how many
  commands RECALL/ALL lists after 300; Ctrl/O twice (Output on); Ctrl/Y
  at the left margin; `F$GETJPI("","TERMINAL")` in a subprocess spawned
  on the terminal; a login's base and current priority, from LOGIN.COM.
- **Volumes (148)**: ALLOCATE, a plain MOUNT, DISMOUNT, then SHOW
  DEVICE (is it still allocated?); DEALLOCATE of a device that a plain
  MOUNT allocated; `COPY NL: X.DAT` and DIRECTORY/FULL of it; `COPY
  X.DAT NL:/LOG`.
- **The debugger (149)**: DBG> commands from a procedure's data lines,
  as the log shows them; Ctrl/C during GO; CALL's "value returned";
  `$STATUS` after Ctrl/Y and EXIT at command level 0.
- **The operator (150)**: REPLY/TERMINAL to a device that doesn't exist
  and to NLA0:; a REPLY of over 511 characters; REPLY/DISABLE then
  REPLY/ENABLE at the console; REPLY/TO with no request outstanding;
  REPLY/STATUS with a request outstanding; REPLY/ENABLE with no
  keyword without the SECURITY privilege; REQUEST/REPLY from a batch
  job with no operator enabled; REPLY/URGENT/SHUTDOWN; SET
  TERMINAL/PERMANENT/WIDTH=100, then a logout and login.

The rules that need two logins at once stay "from the manuals'
examples" (Requirement 5).

### S.4 Load

Nothing measures several users on the host's clock yet. `TestFairness`
(Phase 146) bounds one user's delay in instructions, on the
instruction-count clock. A measurement of response time as people see
it needs the host's clock and real connections, so it can't run in the
normal suite: its numbers depend on the machine and on what else the
host is doing.

### S.5 The open questions

1. **Can the SSH milestone run in the normal suite?** Yes. Phase 147
   settled the pattern: `internal/sshline`'s tests boot a multitest
   system in system mode behind a server on the loopback, on a port the
   system picks, with the ssh package's own clients on goroutines. The
   SSH half goes there (`internal/sshline/milestone_test.go`), the
   virtual-line half in `internal/multitest`. (cmd/govax's
   `TestMultiuserListens` and `TestMultiuserEndToEnd` listen too, since
   Phase 147: the rule "only sshline's tests listen" now reads "only
   sshline's and cmd/govax's end-to-end tests".)
2. **What counts as prompt?** In the tests, on the instruction-count
   clock: the typing user's short command ends within two quanta of the
   computing users' instructions after its line is typed. That is the
   scheduler's promise. The typing user's process is boosted by the
   terminal read, so it preempts at once or at the current quantum's
   end. Under load, on the host's clock: proposed, a median of 100 ms
   and a worst case of 250 ms for SHOW TIME with eight users, four of
   them running CPU-bound images, on the development machine. A person
   sees 100 ms as immediate.
3. **Which probes are outstanding?** None from Phase 141's list (S.3).
   Proposed: the one round, `mu151`, above.

### S.6 Found in the survey

- **No SET PASSWORD.** A user can't change their own password. Only
  AUTHORIZE can set one, which needs SYSPRV, and puts the password on
  the command line, where RECALL keeps it. For a system that others log
  in to, this is the first thing an administrator's guide would tell a
  user to do. VMS's SET PASSWORD prompts for the old password and the
  new one twice, without echo, and checks the minimum length (Phase 141
  "Future work" names SET PASSWORD's expiry rules, not the command).
  Proposed: a subtask here, before the documents (Question 2).
- **README.md** says nothing of the multiuser mode.
- **VAX-VMS-INTERNALS.md** has the sections Requirement 4 asked for
  already: 7.12 (the terminal), 7.17 (interactive logins), 7.18 (a
  multiuser system, with the system loop), 7.19 (SSH), and 7.20
  (broadcasts and the operator). What's left is a read through them for
  consistency, now that the program is done, and an overview at 7.18's
  start that ties them together.
- **USERS-GUIDE.md**'s multiuser material is a reference, in section 3
  ("A multiuser system", 13 subsections). It has no walkthrough: what to
  do first, in order, to run a system for others. The author asked
  (2026-12-07) for one: "how to get started in multiuser", covering how
  to make sure that SYSTEM has a password, creating accounts for remote
  users, monitoring the system, and startup and shutdown; "basically
  'How to be a govax admin'".

## Decisions

- **D.1 The milestone test, twice.** On virtual lines in
  `internal/multitest/milestone_test.go`; over SSH in
  `internal/sshline/milestone_test.go`, with `-race`. Both run in system
  mode, as a multiuser govax runs: only there is the operator a console
  session (`LoginConsole`) that can REPLY and shut down. Both share the
  programs and the checks. The programs live in
  `testdata/mu151/milestone/`, with a README. *(Revised in subtask 2:
  the plan had the virtual-line test run in both modes.)*
- **D.2 The milestone's mailbox** is a temporary one, passed by device
  name through a file (S.2, item 3). No account in the milestone holds
  a privilege but the console's SYSTEM. *(Revised in subtask 2: two
  mailboxes, one each way, and both halves FORTRAN programs, since
  govax's DCL can't OPEN a mailbox; DEVIATIONS.md, Phase 151.)*
- **D.3 Prompt, in the tests**: the short command ends within two
  quanta of other users' instructions after it is typed (S.5, 2).
  *(Revised in subtask 2: before the computing process's quantum ends.
  Two quanta was what govax then gave, and it hid two faults.)*
- **D.4 The load measurement** is an env-gated test,
  `GOVAX_LOAD=1 go test ./internal/sshline -run TestLoad -v`, on the
  host's clock with real SSH clients on the loopback: eight users, four
  of them computing, four typing a short command at random intervals;
  it reports the median, 95th percentile, and worst response times, and
  fails only past five times D.3's host-clock targets, so that a busy
  host doesn't fail it. The numbers and the method go to PERFORMANCE.md
  as a study.
- **D.5 The probe round** is one probe, `mu151`, scripted for
  `ttprobe.py` (S.3). Writing it is one subtask; the author runs it on
  the simh VAX; the oracle and DEVIATIONS.md's updates are the next.
- **D.6 The administrator's guide** is a new subsection of
  USERS-GUIDE.md's chapter 2, "Getting started", after "What happens at
  startup": a walkthrough, in order, that links to section 3's
  reference rather than repeating it. A new chapter would renumber
  chapters 6 to 14, whose section numbers other documents cite. Its
  outline:
  1. The first start: `govax --multiuser 0` at a terminal, and what you
     see.
  2. Give SYSTEM a password (SET PASSWORD, or AUTHORIZE), and check that
     `%GOVAX-W-NOREMOTE` is gone.
  3. Open the listener: the port, the address (loopback or all
     interfaces), and the host key's fingerprint for your users.
  4. Create accounts for remote users: `@SYS$MANAGER:ADDUSER` or
     AUTHORIZE ADD, the home directory, the UIC and group, the
     privileges an ordinary user gets, MAXJOBS.
  5. Site startup and shutdown files: SYSTARTUP_VMS.COM (SYS$WELCOME,
     SYS$ANNOUNCE, the volumes everyone uses, mounted /SYSTEM) and
     SYSHUTDWN.COM.
  6. Watch the system: SHOW USERS, SHOW SYSTEM, SHOW TERMINAL, Ctrl/T,
     the operator's messages (REPLY/ENABLE) and the operator log, and a
     headless system's log.
  7. Talk to users and manage them: REPLY/ALL and /USERNAME, SET LOGINS
     to keep new logins out, STOP/ID, break-in evasion and what an
     administrator does about it.
  8. Shut down: LOGOUT at the console, LOGOUT/SHUTDOWN, signals, and a
     headless system run as a service.
  9. Look after the data: BACKUP of the volumes, and what a forced exit
     costs.
  10. A security checklist: the loopback default, passwords, SYSPRV and
     the host's gate, `vax.multiuser.idle`, no disk quotas.

  Each example is run on govax, as the guide's are. The author's
  hands-on check follows it step by step from a fresh install.
- **D.7 One footing for both modes** stays subtask 6's: the cost first,
  then the author's decision. A first look: the single-user console
  reads its lines through `ergochat/readline` with three histories
  ($, DBG>, ASM>) kept in files, and every console oracle replays
  process 1's DCL. Moving it would touch the console suite's
  expectations of echo, and the Windows console's path. The survey
  expects a cost of a phase of its own.

## Requirements

1. **The milestone as a test**, over SSH on the loopback and on virtual
   lines (D.1 to D.3).
2. **SET PASSWORD** (agreed in the review): the command, its
   prompts without echo, the old password's check, the minimum length,
   and the change written to the authorization file.
3. **The VMS probe round**: `mu151`, with its oracle test (D.5). The
   rules that need several logins stay "from the manuals' examples".
4. **Load**: D.4, and what PERFORMANCE.md should say.
5. **Documents**, each following `docs/planning/STYLE-GUIDE.md`:
   USERS-GUIDE.md (the administrator's walkthrough, D.6, and a read
   through section 3's multiuser reference); VAX-VMS-INTERNALS.md
   (S.6); HELP; README.md (single-user and multiuser modes).
6. **DEVIATIONS.md**: the program's entries, with every unconfirmed
   rule either confirmed by the probe or kept with its reason. The rules
   from the manuals' examples are listed together, so that a later
   round on a licensed system can check them all.
7. **The follow-up list**: each phase's "Where things stand" gathered
   into one list in this doc.
8. **One footing for both modes**: the decision, and if it is yes, a
   phase planned for it.

## Subtasks

1. **Survey.** Read each phase's "Where things stand" and DEVIATIONS.md's
   entries for the program. Check that the milestone can be scripted as
   it stands. Settle the open questions. The author reviews the result.
   (done 2026-12-07; reviewed the same day)
2. **The milestone test** on virtual lines (D.1 to D.3), with its
   programs in `testdata/mu151/milestone/`. (done 2026-12-07)
3. **The milestone over SSH** on the loopback, with `-race`. (done
   2026-12-07)
4. **SET PASSWORD** (Requirement 2), with HELP SET PASSWORD. (done
   2026-12-07)
5. **The probe**, `testdata/mu151`, written for the author to run on the
   simh VAX. (done 2026-12-07)
6. **The probe's oracle** and DEVIATIONS.md's updates from it. The run
   ("The probe's run") asks for these fixes, each a step (done
   2026-12-07):
   - 6a. SET PASSWORD in VMS's order, with its messages; Up ends its
     read; a batch job's data lines. (done 2026-12-07)
   - 6b. The line editor and DCL's recall: `CSI nnn D` from 8 columns,
     Up past the oldest command, Ctrl/Y at the left margin; and
     `F$GETJPI`'s TERMINAL in a subprocess. (done 2026-12-07)
   - 6c. Idle terminal units: `$QIO` and RMS's OPEN of one; RENAME of a
     terminal. (done 2026-12-07)
   - 6d. The debugger: its commands from the terminal in a procedure,
     Ctrl/C during GO, CALL's value returned. (done 2026-12-07)
   - 6e. The operator and the terminal: REPLY to NLA0:, REPLY/TO with no
     such request, REPLY/DISABLE without SECURITY, /URGENT with
     /SHUTDOWN; SET TERMINAL/PERMANENT. (done 2026-12-07)
   - 6f. The oracle test, replaying the log's keys at a multiuser
     console; DEVIATIONS.md. (done 2026-12-07)
   - 6g. OPERATOR.LOG's first and last records, as the author saw them on
     the simh VAX: "Logfile has been initialized by operator ..." when
     the system starts, and at shutdown the shutdown's message and
     "Logfile was closed by operator ..." (the author's note,
     2026-12-07). (done 2026-12-07)
7. **Load measurements** (D.4) and PERFORMANCE.md's study. (done
   2026-12-07)
8. **One footing for both modes**: the cost, the author's decision, and
   its record here and in PLAN.md. **AUTHOR INPUT** with regard to "one footing"
   for the CLI readline, I would like the single-user mode to use the same
   command line editing mechanisms as multi-user; single-user shouldn't feel
   different from multi-user except in the ways directly related to the added
   multi-user functionality. Additonally, I'd like to add the password
   expiration mechanisms used by VMS now that passwords have a meaningful
   purpose in govax. The cost, a first look: a phase of its own for
   each. The decision is recorded, and planned as [Phase
   152](PHASE-152%20-%20one%20footing.md), one footing (the single-user
   console's terminal on the driver and `ttline`, readline removed; the
   console as a session left as future work), and [Phase
   153](PHASE-153%20-%20password%20expiration.md), password expiration.
   Each plan has questions for the author's review. (done 2026-12-07)
9. **Documents**: USERS-GUIDE.md's administrator's walkthrough (D.6) and
   the read through section 3's multiuser reference; VAX-VMS-INTERNALS.md;
   HELP; README.md, which explains the single-user and multiuser modes.
   (done 2026-12-07)
10. **DEVIATIONS.md** and the follow-up list. (done 2026-12-07)
11. **PLAN.md's section on the program**, finished. (done 2026-12-07)

Subtasks 5 and 6 depend on the author's run of the probe; the others
can go on meanwhile.

## Questions for the review

1. **The probe round** (S.3, D.5): is a last probe, `mu151`, wanted,
   with the cases above? Proposed: yes; any of its cases can be dropped.
2. **SET PASSWORD** (S.6): add it in this phase, before the documents?
   Proposed: yes. The walkthrough's first step would otherwise tell an
   administrator to type SYSTEM's password on AUTHORIZE's command line,
   and users could never change the password they were given.
3. **Where the walkthrough goes** (D.6): chapter 2, after "What happens
   at startup", as "Running a multiuser system"? Or a separate document,
   `docs/ADMIN-GUIDE.md`, linked from chapter 2 and README.md?
   Proposed: chapter 2.
4. **The load targets** (S.5, 2): a median of 100 ms and a worst case
   of 250 ms for a short command, eight users, four computing.
5. **Phase 150's hands-on checks**, not yet reported: fold them into
   this phase's milestone check (below), so that you run one session
   for both? Proposed: yes.

## The review (2026-12-07)

The author agreed to every proposed answer:

1. **The probe round**: `mu151`, with S.3's cases.
2. **SET PASSWORD**: added in this phase (subtask 4), before the
   documents.
3. **The walkthrough**: a section of USERS-GUIDE.md's chapter 2, after
   "What happens at startup", named "Running a multiuser system".
4. **The load targets**: a median of 100 ms and a worst case of 250 ms
   for a short command, eight users, four computing.
5. **Phase 150's hands-on checks**: folded into this phase's (below).

## The probe's run (2026-12-07)

The author ran `mu151` on the simh VAX (VMS V7.1) on 2026-12-07; the
log is `testdata/mu151/vax/mu151.raw`. Every case ran. Four stopped
and were continued by hand: P04 (VMS asked for the verification again,
below), and T04, T05, and T06, whose waits were the script's mistakes
(T04's left the terminal at width 40 for the rest of the run, which
wraps the log's lines there; T05's and T06's missed the carriage return
VMS writes before an output line). One mistake runs through the whole
log: the `STATUS` lines used `F$FAO("!XL", $STATUS)`, which formats
`$STATUS`'s string's address, so no case shows a status (opr150's log
has the same lines, its A.11).

What the run settled, case by case. "Fix" means govax is to do as VMS
did (the author's rule, VMS's behavior by default); "confirmed" that
govax already did; "kept" that govax keeps its own rule, with the
reason.

| Case | What VMS did | govax |
| ---- | ------------ | ----- |
| P01–P04 | SET PASSWORD asks for all three passwords before it checks any. A verification that differs is `%SET-I-PWDNOTVER, new password verification error; please try again`, and "Verification:" is asked again. Then the new password's length, before the old password: `%SET-F-INVPWDLEN, password length must be between 8 and 32 characters; password not changed` (P02, and P03's 7 characters). Last the old password: `%SET-F-PWDNOTVAL, old password validation error; password not changed`. The verification asked again timed out after a while, `%RMS-F-TMO, timeout period expired`. | Fix (asked and checked in VMS's order, the messages' text and severity, the minimum 8). Unconfirmed: where the syntax and "not different" checks come, their text (by the pattern, `...; password not changed`), the read's time limit. |
| P05 | Ctrl/Z at "Old password:": a new line, and DCL's prompt; no message, no Exit. | Confirmed. |
| P06 | Up at "Old password:" ends the read, as Return does: "New password:" is asked. | Fix. |
| P07 | In a batch job SET PASSWORD reads the job's data lines as the passwords (PWDNOTVAL for the wrong ones). With no data lines it says nothing. | Fix (govax refused it, `%SET-F-NOTTERM`). |
| T01 | `$QIO` to TTA1:, a unit with no one at it: the write completes (SS$_NORMAL, 25 bytes), the timed read times out (SS$_TIMEOUT). | Fix (govax: SS$_DEVOFFLINE). |
| T02 | OPEN/WRITE of TTA2:, another idle unit, and a WRITE to it succeed. RENAME of TTA2: and of TT: is `%RENAME-E-OPENIN, error opening TTA2:[SYSMGR].; as input` and `-RMS-E-FNF`. | Fix (govax opened it as a disk, and RENAME gave RMS$_IOP). |
| T03 | A move back of 9 columns is `CSI 009 D`, of 11 `CSI 011 D` (Phase 143's probe: 7 backspaces). | Fix: the threshold is 8 or 9; govax takes 8, where `CSI nnn D` (7 bytes) is shorter than the backspaces (unconfirmed for 8). |
| T04 | Ctrl/U at the end of a line wrapped onto a second row erases that row only (CR, `ESC [K`, `ESC [K`); the first row's characters stay in the line. | Confirmed (govax's rule); the oracle holds the echo. |
| T05 | Up past the oldest recalled command gives an empty line, and Up again the same. | Fix (govax: Up did nothing there). |
| T06 | RECALL/ALL after 300 commands lists 254; RECALL 254 recalls the oldest. | Confirmed. |
| T07 | Ctrl/O during the TYPE: "Output off", and TYPE ended at once; the two Ctrl/O typed at the prompt after it echoed nothing. "Output on" wasn't seen. | Output on stays unconfirmed. |
| T08, D04 | Ctrl/Y with the cursor at the left margin: `Interrupt` on that row, no blank line before it. | Fix. |
| T09 | `F$GETJPI("","TERMINAL")` in a subprocess spawned on the terminal is empty. | Fix (govax gave the owner's terminal). |
| T10 | Base priority 4; current 9 at the prompt, 8 in a procedure, 7 in a new subprocess, 9 at a login's first prompt. | Recorded; govax's boosts follow the Internals book, and the oracle masks priorities. |
| V01 | A device ALLOCATEd before a plain MOUNT is still allocated after its DISMOUNT ("Online alloc"). | Confirmed. |
| V02 | DEALLOCATE of a device a plain MOUNT allocated, while mounted: `%SYSTEM-F-DEVMOUNT`. After DISMOUNT it isn't allocated, and DEALLOCATE is `%SYSTEM-W-DEVNOTALLOC, device not allocated`. | Confirmed as far as govax had a rule; the oracle holds the rest. |
| V03 | COPY NL: makes an empty file of variable-length records, carriage-return carriage control. | Confirmed. |
| V04 | `%COPY-S-COPIED, ...X151.DAT;1 copied to NL: (0 records)`; a wildcard's lines, then `%COPY-S-NEWFILES, 2 files created`. | The oracle holds them. |
| D01 | In a procedure at a terminal the debugger read its commands from the terminal, not the procedure's data lines, which DCL then skipped: `%DCL-W-SKPDAT, image data (records not beginning with "$") ignored`. | Fix (govax read the data lines). |
| D02 | Ctrl/C during GO: a new `DBG>` prompt, nothing else. | Fix (govax: `%VAX-I-ATTENTION, execution interrupted at PC = ...`). |
| D03 | CALL TWELVE: `value returned is 0000000C`. | Fix (missing in govax). |
| D04 | `$STATUS` after Ctrl/Y and EXIT or STOP: not shown (the STATUS mistake). | Still unconfirmed. |
| O01 | REPLY/TERMINAL=TTA99 (no such device): `%SYSTEM-F-NOSUCHDEV`. To NLA0:, nothing at all. | Confirmed for TTA99; fix for NLA0: (govax: SS$_IVDEVNAM). |
| O02 | A 600-character quoted string: `%DCL-W-TKNOVF, command element is too long - shorten`, DCL's 255-character limit on a token in V7.1. | Kept: a limit later VMS versions raised, which would break longer strings that govax's procedures may use. REPLY's cut at 511 can't be reached from DCL on V7.1; it stays for `$SNDOPR`. |
| O03 | REPLY/DISABLE: "Operator _SIMVAX$OPA0: has been disabled, username SYSTEM"; REPLY/STATUS then: "An illegal operator request was made"; REPLY/ENABLE: "has been enabled, username SYSTEM", then the status message. | The oracle holds the text. |
| O04 | REPLY/TO a request that isn't outstanding: OPCOM's "No such request". | Fix (govax: "An illegal operator request was made"). |
| O05 | REPLY/STATUS with a request outstanding: the status message, then the request again in its own message, with its own time. | Confirmed. |
| O06 | Without SECURITY, REPLY/DISABLE with no keyword leaves SECURITY enabled (the status message lists it; no "has been disabled"). REPLY/ENABLE enabled the rest. | Fix (govax disabled SECURITY too). |
| O07 | A batch job's REQUEST/REPLY with no operator enabled: `%OPCOM-S-OPRNOTIF, operator has been notified, waiting...`, then at once `%OPCOM-S-OPREPLY,`, OPCOM's banner, and "No operator coverage for request 2". | The oracle holds the text. |
| O08 | REPLY/URGENT/SHUTDOWN: `%DCL-W-CONFLICT`, `\SHUTDOWN\`. | Fix: the two exclude each other (govax's grammar refuses with its usual BADQUALIFIERCOMBO, DEVIATIONS.md's standing difference). |
| O09 | SET TERMINAL/PERMANENT/WIDTH=100 made the current set the permanent one, whole: an LA36, Hardcopy, width 100. After a logout and login the current set came from the login's inquiry (a VT100, the window's 158 by 42); the permanent width stayed 100. | Fix: SET TERMINAL/PERMANENT sets both from the permanent set's values. The login's part is confirmed. |
| Z99 | SHOW INTRUSION: no records; the wrong passwords at SET PASSWORD made none. | Recorded. |

## Hands-on checks by the author

The author offered (2026-12-05) to test as an end user what automated
tests cannot confirm. When a subtask below reaches one of these, it is
tested as far as code can test it, the author receives a short checklist
(what to run, what to look for), and the result is recorded in the
progress log. A behavior is not marked verified until the author reports
it.

- The milestone, run by hand over SSH: the scripted sessions repeated interactively where the author can, and the manual's multiuser section followed step by step from a fresh install.
- The administrator's walkthrough (D.6), followed step by step from a
  fresh install.
- SET PASSWORD at a real SSH client: no echo, and the new password
  works at the next login.
- Phase 150's five checks, carried
  in: a broadcast or REPLY arriving mid-line at a real terminal; Ctrl/T's
  status line; an OPCOM message at an SSH user's terminal after
  REPLY/ENABLE there; SHOW TERMINAL/PERMANENT after SET
  TERMINAL/PERMANENT, across a logout and login at the same unit; and
  SPAWN/NOWAIT/NOTIFY's notice, mid-line and at an empty prompt.

## Out of scope

- The items in Phase 141's "Future work", unless subtask 8 plans one.

## The program's follow-up list

Each phase's "Where things stand" (141, 143 to 150), and what this phase
and Phases 152 and 153 left, gathered in one place (Requirement 7).
Items that a later phase did are marked where they were written. The
rules that only a probe can settle are DEVIATIONS.md's, its Phase 151
entry listing those that need several logins.

**Fidelity, for a later phase**

- DCL's OPEN of a mailbox (`%SYSTEM-F-DEVNOTMOUNT`); VMS's DCL opens one
  as a record device (151).
- `%DCL-W-CONFLICT` where govax says `BADQUALIFIERCOMBO`: MOUNT's two
  kinds at once (148, M05) and REPLY's /ALL, /USERNAME, and /TERMINAL
  together (150). The grammar can say CONFLICT since step 6e
  (`disallow ... /conflict`, used by REPLY/URGENT/SHUTDOWN); the rest of
  the grammar's DISALLOWs could use it where VMS's CLD does.
- SET VOLUME is missing (148).
- A DISK$ name's equivalence is `_DUA2:`, VMS's `SIMVAX$DUA2:` (148).
- SET TERMINAL's ESC >, a line's end (CR LF after where VMS writes LF
  before), and a subprocess's write held while its parent's line is
  typed (tt143's G01) (150).
- The debugger's terminal modes (ESC =, ESC ) 0), DIRECTORY/FULL laid out
  for a narrow terminal, and the order of an expression's checks (151,
  the oracle's differences).
- The operator log begun at the first message, not at boot (150).

**Robustness and speed**

- LIBRARY takes no claim on the library it rewrites, so another user's
  LIBRARY in between is lost (146). *(Resolved in Phase 155.)*
- ods2 extends a file a block at a time, and reads a whole directory for
  each lookup (146).
- A forced exit leaves volumes' bitmaps unwritten, and govax can't
  repair such a volume; `tools/odscheck` finds the damage, and is to
  seed an ANALYZE/DISK_STRUCTURE/REPAIR phase (147).
- A process debugger's GO runs about 2.6 million instructions a second,
  against the machine debugger's 17 million (149).
- The output queue's water marks, never measured on a slow line (143).
- The gopackages bug (an option action's error dropped before the
  default verb), worked around in `cmd/govax/grammar.go`; its fix needs
  a tagged gopackages release (145).

**Untested paths** (149): SYS$INPUT a mailbox in the debugger; SYSDEBUG's
GO, STEP, and CALL in a multiuser system; DEBUG after LIB$PAUSE; DEBUG at
the Ctrl/Y level of a procedure. And one display slip: EXAMINE names a
label from the data psect before it.

**Future work** (Phase 141's list, not planned): TELNET; an editor in Go;
EDIT through a pseudo-terminal on Windows; disconnected terminals;
public-key logins; MAIL and PHONE; the single-user console's DCL as a
session (Phase 152's D.2). Phase 153's out-of-scope items (generated and
secondary passwords, access times, `$GETUAI` and `$SETUAI`,
`/NEW_PASSWORD`) and its password dictionary are its own doc's.

**The author's hands-on checks** ("Hands-on checks by the author",
above): the milestone by hand over SSH, the walkthrough from a fresh
install, SET PASSWORD at a real client, and Phase 150's five.

## Where things stand

Subtasks 1 to 8 are done (2026-12-07): the probe's fixes, its oracle
(`TestMu151Oracle`), OPERATOR.LOG's first and last records, and the
load measurements (`TestLoad`, PERFORMANCE.md's study). Subtask 8 is
done: the author's decision is planned as Phases 152 (one footing) and
153 (password expiration), both reviewed by the author the same day.
Phases 152 and 153 are done (2026-12-07), and so are subtasks 9 to 11:
the documents, DEVIATIONS.md and the follow-up list, and PLAN.md. The
phase, and with it the multiuser program, is done. What it left is "The
program's follow-up list", above. The administrator's walkthrough waits for the
author's hands-on check from a fresh install ("Hands-on checks by the
author").

## Progress log

- **2026-12-05** — Planned from Phase 141's entry for this phase, at the
  author's request, with subtask 1 a survey that gathers the program's
  state and settles the close-out's requirements.
- **2026-12-05** — The probe round limited to one console session, since
  the author's simh VAX has no VMS license and permits one login; the
  rules that need several logins are gathered in DEVIATIONS.md for a later
  round on a licensed system.
- **2026-12-05** — "Hands-on checks by the author" added: what the
  author, who offered to test as an end user, is to confirm where
  automated tests cannot.
- **2026-12-07** — Work begins. The author asked that the documents
  subtask include a section of USERS-GUIDE.md on getting started with a
  multiuser system ("How to be a govax admin"): making sure SYSTEM has a
  password, creating accounts for remote users, monitoring the system,
  startup and shutdown. It is D.6.
- **2026-12-07** — Subtask 1, the survey (S.1 to S.6). Every phase of
  the program is done. The milestone needs no new feature: each of its
  parts already works in a session, and the harnesses of Phases 144 and
  147 can script it on virtual lines and over SSH (S.2). Every probe of
  Phase 141's list has run; a last one, `mu151`, would ask what the
  phases left unconfirmed that one console can settle (S.3). Found:
  govax has no SET PASSWORD, so a remote user can't change their
  password (S.6). The requirements and subtasks are rewritten as the
  decisions D.1 to D.7: SET PASSWORD and the probe each become a
  subtask, the probe's oracle another, so the phase has eleven. Five
  questions for the author's review.
- **2026-12-07** — Reviewed. The author agreed to every proposed answer
  ("The review"): the probe `mu151`, SET PASSWORD in this phase, the
  walkthrough in chapter 2, the load targets, and Phase 150's hands-on
  checks folded into this phase's. Subtask 1 is done.
- **2026-12-07** — Subtask 2: the milestone on virtual lines,
  `TestMilestone` (`internal/multitest/milestone_test.go`), with its
  programs in `testdata/mu151/milestone/` (FORTRAN, PL/I, and MACRO;
  the README says what each user does). Four users and the operator
  run it in system mode in under half a second. It found three things:
  - **DCL's OPEN of a mailbox** is refused (`%SYSTEM-F-DEVNOTMOUNT`):
    OPEN takes any name but NL: as a file on a volume. VMS's DCL opens a
    mailbox as a record device. The exchange became two FORTRAN
    programs (D.2), and the gap is listed in DEVIATIONS.md's new Phase
    151 entry for a later phase.
  - **A woken process didn't preempt between the system loop's bursts.**
    The loop's `PollEvents` completes a terminal read, and `wakeWaiters`
    made the reader computable, boosted, but didn't ask the engine to
    reschedule (`reportEvent` does): the engine calls the scheduler only
    when its budget, the rest of the quantum, runs out. DAVE's SHOW TIME
    waited for CAROL's quantum to end. Fixed: `wakeWaiters` asks the
    engine when a process it wakes may preempt.
  - **A session's DCL yielded after each command at its terminal.**
    `commandBoundary` hands the CPU back after every command, which is
    how procedures interleave; a yield counts as a quantum's end, so
    DAVE, at priority 9 after his read's boost, went behind CAROL at 9,
    and his prompt waited for her next quantum to end. VMS's DCL goes
    straight on to its read. Fixed: at an interactive terminal's command
    level 0, a session's or subprocess's DCL polls the host programs and
    reads the next command; procedures and batch jobs still yield after
    each command, and process 1's DCL lends the CPU as before.
  With both, DAVE's command comes back in 20,000 instructions (two of
  the loop's 10,000-instruction bursts, its granularity), against a
  quantum of 100,000; before them it took exactly 200,000, which D.3's
  bound of two quanta let pass. D.3 is now "before the quantum ends".
  The full suite passes.
- **2026-12-07** — Subtask 3: the milestone over SSH, `TestSSHMilestone`
  (`internal/sshline/milestone_test.go`). The users, their scripts, the
  operator's commands, and the checks moved from subtask 2's test into
  `internal/multitest/milestone.go`, exported, so that both tests hold
  the same milestone. Here each user is a client of the ssh package's
  own, logged in to sshline's server on the loopback, one at a time (the
  listener lets three connections from one address wait for a login);
  each script's next line is sent when the session shows a new prompt,
  from the system loop's look between bursts, and DAVE's SHOW TIME when
  CAROL's SPIN has started. The operator is the console session, as in
  the package's other tests. After the operator's LOGOUT/SHUTDOWN the
  test shuts down as cmd/govax does (the listener, the logins, the
  sessions), and each client's connection ends with exit status 0.
  DAVE's command came back while SPIN ran, in 20,000 instructions, as on
  virtual lines; over SSH the count is logged rather than bounded, since
  the keys cross the host's goroutines while the machine runs. It passed
  five runs under `-race` (about 7 seconds each, 1 second without), and
  the virtual-line test ten runs; sshline's tests pass with `-race`, and
  multitest's in both modes. Nothing in govax needed a change.
- **2026-12-07** — Subtask 4: SET PASSWORD
  (`internal/dclshell/setpassword.go`), from the DCL Dictionary. It asks
  for the old password, the new one, and the new one again ("Old
  password:", "New password:", "Verification:"), none of them echoed or
  kept for recall, and writes the new password's hash to the
  authorization file. At a session's terminal the read is a no-echo
  read with an empty recall list (`TerminalReadOptions.NoEcho`, new);
  at process 1's console, the host terminal's echo is turned off as
  INQUIRE's /NOECHO does. Refusals, each leaving the password as it
  was: a wrong old password (`%SET-E-PWDNOTVAL`, at once, before the new
  one is asked for), the two new ones differing (`PWDNOTVER`), a
  character other than a letter, digit, `$`, or `_` (`PWDSYNTAX`), a
  length outside 6 to 32 (`%SYSTEM-F-INVPWDLEN`), the old password again
  (`PWDNOTDIF`), an account with the LOCKPWD flag (`PWDLOCKED`, new in
  `uaf`'s flags), and a batch job (`%SET-F-NOTTERM`). An account with no
  password takes an empty old one, which is how SYSTEM gets its first.
  Blanks typed in a password are dropped, as the Dictionary says, now in
  logins too (`uaf.normalPassword` had trimmed only the ends). Tests:
  multitest's `TestSetPassword` (three users at once: each refusal, a
  change, a first password, a locked one; no password in a transcript;
  Up recalls the command before) and `TestSetPasswordBatch`, and the
  console's `TestSetPasswordProcessOne`. HELP SET PASSWORD and
  USERS-GUIDE.md's entry are written. The choices no manual
  settles are listed in DEVIATIONS.md for the probe to check.
  Also: corevms's `TestNoUncheckedHostAccess` now names
  `multitest/milestone.go`'s `SetUpMilestone`, test support that copies
  the milestone's programs in, which subtask 2's commit left out.
- **2026-12-07** — The author, trying SET PASSWORD at the single-user
  console, saw a blank row after each prompt, where VMS's (on simh)
  shows the next prompt on the next row. At process 1's console the
  host terminal, its echo off, still echoes the Return (the Unix
  driver's ECHONL, the Windows line discipline), and SET PASSWORD added
  a new line of its own. Fixed: there it adds none; a session's terminal,
  which echoes nothing of a no-echo read, still gets SET PASSWORD's.
  `TestSetPasswordProcessOne` now stands in for the host's echo switch.
- **2026-12-07** — Subtask 5: the probe `testdata/mu151`, 36 cases for
  `tt143/ttprobe.py` at the console, as SYSTEM, with batch jobs as the
  second job. They ask what S.3 listed, the phases' unconfirmed rules
  that one console can settle (terminals, volumes, the debugger, the
  operator), and SET PASSWORD's (P01 to P07). The P cases give only old
  passwords SYSTEM's can't be, so they can't change it: they ask in what
  order SET PASSWORD asks and checks (a "New password:" prompt after a
  wrong old one is answered by the driver's WAITOR), its messages, Ctrl/Z
  and Up at its prompt, and a batch job's. New programs: TTIDLE (a
  `$QIO` write and timed read to TTA1:), CALLME (a routine returning 12,
  for the debugger's CALL), LSPIN (computes until stopped). MU151.COM,
  the setup, ran on govax as a check, and the three programs assemble
  with govax's MACRO; `ttprobe.py` parses the script. The README says
  how to run it, what might stop and what to type then, and a logout
  and login by hand at the end (the permanent width, a login's
  priorities). For the author to run.
- **2026-12-07** — The author ran `mu151` on the simh VAX. Every case
  ran; P04 stopped where VMS asked for the verification again, and T04,
  T05, and T06 on the script's own waits. "The probe's run" lists what
  each case settled: SET PASSWORD's order and messages, and some twenty
  rules of the program, half confirmed and half to fix. Subtask 6 is
  split into steps 6a to 6f for the fixes and the oracle.
- **2026-12-07** — Step 6a: SET PASSWORD as VMS's. It asks for all three
  passwords, then checks the new one's length and characters, then the
  old one, then that they differ; a verification that differs is
  `%SET-I-PWDNOTVER` and asked again. Its refusals are `%SET-F-` with
  "; password not changed". The minimum is 8 (VMS's for SYSTEM). Up and
  Down end a read that doesn't echo (`ttline`), and such a read recalls
  nothing on a driven terminal. A batch job's data lines are its
  passwords (with none, nothing happens), shown as image verification
  shows data. The tests, HELP SET PASSWORD, USERS-GUIDE.md, and
  DEVIATIONS.md follow.
- **2026-12-07** — Step 6b. `ttline` writes a move back of 8 columns or
  more as `CSI nnn D` (VMS: 9 and 11 so, 7 as backspaces; 8 is govax's
  choice, where the sequence is the shorter). Up past the oldest line of
  a CLI's recall buffer draws an empty line, again at each Up, as DCL's
  did in T05 and in tt143's C08 with the buffer erased; Down then
  recalls the oldest. The debugger's DBG> and SYSDBG> buffers do the same
  (unconfirmed). A Ctrl/C or Ctrl/Y taken with the cursor at the left
  margin echoes Interrupt on that row after a carriage return, no blank
  row before it (T08, D04). `JPI$_TERMINAL` is empty for a subprocess
  (T09). Tests: `ttline`'s recall cases and `TestLefts`,
  `TestDriven_interruptAtMargin`; multitest's expectations for the
  Interrupt echo, the debugger's empty recall, and a subprocess's
  terminal changed with them.
- **2026-12-07** — Step 6c. A terminal device with no Terminal behind it
  (an idle unit) is no longer offline: its channel reaches an idle
  Terminal of its own (termobj.go's `idleTerminal`), never ready, with
  no output, so a `$QIO` write completes with its count and a read waits
  in the unit's queue, a timed one ending with SS$_TIMEOUT, as T01's did.
  A read still waiting when a login takes the unit ends with SS$_ABORT
  (unconfirmed). RMS opens an idle unit as a record device (recdevice.go:
  `$PUT` goes nowhere, `$GET` waits), and refuses a terminal someone else
  is at, or one allocated to another process, with SS$_DEVALLOC
  (unconfirmed). DCL's OPEN takes a terminal before it looks for a volume
  (corevms's `OpenTerminalFile`): an idle unit as T02's OPEN/WRITE TTA2:,
  and the process's own terminal by name, OPEN/READ X TT:, which READ
  and WRITE then read and write as SYS$COMMAND, a gap the survey hadn't
  listed; DCL's READ of an idle unit is at its end at once
  (unconfirmed). RENAME of a terminal passes its search and is
  `%RENAME-E-OPENIN, error opening TT:[dir].; as input` with
  `-RMS-E-FNF`, the device as typed, as T02's; `$RENAME` itself says
  RMS$_FNF for a terminal as the old name (RMS$_IOP still as the new).
  A Session knows the terminals now (`Session.Terminals`, the process's
  Environment). Tests: `TestTerminal_channels` (the idle unit's write,
  timed read, and read aborted by a login), multitest's
  `TestTerminalFiles`, console's `TestDCLFile_ownTerminal`, and rms's
  rename cases. DEVIATIONS.md's Phase 141 entry marks its two rules
  resolved.
- **2026-12-07** — Step 6d. A session's debugger reads DBG> lines from
  the terminal whenever the process has one, in a procedure too, as D01's
  did; DCL then skips the procedure's data lines with SKPDAT. A batch
  job's debugger still reads the job's file. The single-user console's
  machine debugger still takes a procedure's data lines (`readingInput`):
  left for subtask 8, as its procedures and tests are built on it. Ctrl/C
  during a session's GO is taken quietly (`Terminal.InterruptQuietly`):
  the driver echoes a new line, not Interrupt, and the process target
  reports no `%VAX-I-ATTENTION` (D02); Ctrl/Y's echo is still Interrupt,
  with no message after it (unconfirmed). CALL says `value returned is
  0000000C`, R0, when the routine returns (D03): the debugger counts its
  open CALLs, and a target says whether a return is a CALL's (`InCall`);
  EXIT's own call of SYS$EXIT says nothing. Tests: multitest's
  `TestDebuggerAsVMS151` (the probe's CALLME and a spinning image), and
  `TestMultiuserDebugSessions`' Ctrl/C expectation. DEVIATIONS.md's Phase
  149 bullets and USERS-GUIDE.md follow.
- **2026-12-07** — Step 6e. REPLY/TERMINAL to a device that doesn't exist
  is `%SYSTEM-F-NOSUCHDEV`, the status made fatal as VMS's REPLY showed
  it, and to a device that isn't a terminal (NLA0:) says nothing (O01).
  OPCOM answers REPLY/STATUS at a terminal not enabled with "An illegal
  operator request was made" (O03), and REPLY/TO, /PENDING, or /ABORT of
  a request that isn't outstanding with "No such request" (O04).
  REPLY/DISABLE with no classes, without the SECURITY privilege, leaves
  SECURITY enabled, and OPCOM answers with the status message (O06).
  REPLY/URGENT/SHUTDOWN is `%DCL-W-CONFLICT` with `\SHUTDOWN\` (O08):
  the grammar's dialect gains `disallow expr /conflict`, which refuses
  as a CLD's DISALLOW does, and REPLY's is `shutdown and urgent`, so the
  segment is SHUTDOWN. SET TERMINAL/PERMANENT changes the permanent set,
  then makes the current set a copy of it (O09); the login's inquiry
  still sets the session's type and size. Tests: multitest's
  `TestOperatorAsVMS151`, dcl's `TestDisallowConflictSwitch`. HELP REPLY
  and SET TERMINAL, USERS-GUIDE.md, and DEVIATIONS.md's Phase 150 entry
  follow.
- **2026-12-07** — Step 6f. `TestMu151Oracle` (multitest) replays
  `mu151` at a multiuser console set up as the VAX was: SYSTEM's home
  `[SYSMGR]`, the probe's files on a volume MU151 mounted /SYSTEM (a RAM
  disk, MDA1, which MOUNT finds again by its label; the V cases' keys
  name it and the output's name is masked to DUA1), MU151.COM run there.
  The replay (opr150's, made general) types a WAITOR's keys, as the
  VAX's driver did each time; only the SENDs VMS's log has for the four
  cases the run stopped in, Ctrl/Z ending P04's second verification,
  which VMS's timed out; and an interrupt key after a WAIT while a
  program computes (LSPIN). Its masks: rows wrapped at 40 columns are
  joined (T04 left the terminal so), DECdtss's OPCOM events, the VAX's
  device names and SYS$LOGIN, ids, priorities, the debugger's banner,
  and the terminal modes VMS set and govax doesn't (kept, DEVIATIONS.md).
  A key typed while a program runs is moved past the line feed VMS's
  next record starts with. Thirteen pieces still differ, each listed
  with its reason (the simh console's LA36, a batch job VMS forgot before
  SYNCHRONIZE, TYPE's Ctrl/O coming after govax's TYPE ends; and govax's
  kept choices: TKNOVF, DIRECTORY/FULL at 40 columns, an expression's
  checks, SHOW INTRUSION). The replay takes 11 seconds.

  The oracle found these, fixed as VMS's: Interrupt and Output off are
  followed by a blank row (VMS's next record or prompt starts with its
  line feed; T07, T08, D04), and the debugger's quiet Ctrl/C writes its
  new line only off the margin (D02); Ctrl/O typed while a read waits
  does nothing (T07); Ctrl/U and Ctrl/X in a read with no echo write
  nothing (P06); Ctrl/U on a wrapped line's later row redraws that row in
  place, CR, `ESC [ K`, the rest, `ESC [ K` (T04); a `$QIO` write to
  another terminal no longer marks the process's own line open (T01);
  COPY/LOG to NL: names the output as given and counts records (V04);
  `$DALLOC` of a mounted device is DEVMOUNT before the access mode's
  check (V02); and a request no operator covers takes a number, "No
  operator coverage for request n" (O07). Tests updated to the VMS
  forms: ttline's wrap cases, corevms's `TestOutput_ctrlO` and
  `TestDriven_interruptAtMargin`, dclcmd's `TestCopyNull`, multitest's
  attention and debugger tests. DEVIATIONS.md (Phases 143, 148, 150,
  151), VAX-VMS-INTERNALS.md, and USERS-GUIDE.md follow.

- 2026-12-07: step 6g, OPERATOR.LOG's first and last records, from the
  author's look at the simh VAX's log. A new version of the log now
  opens with OPCOM's "Logfile has been initialized by operator
  _GOVAX$OPA0:" and "Logfile is name", then the log's "Operator
  status" (as REPLY/LOG's new version did on VMS: opr150), written to the
  file only, before the message that began it. A multiuser shutdown,
  after SYSHUTDWN.COM, sends OPCOM's "Message from user SYSTEM on GOVAX /
  _GOVAX$OPA0:, GOVAX shutdown was requested by the operator.", then
  "Logfile was closed by operator _GOVAX$OPA0: / Logfile was ...", and
  disables the console ("has been disabled", at the console alone, the
  log closed). Single-user govax's end writes the closing record to the
  file only (`CloseOperatorLog`, from `EndSession`). VMS begins its log
  at boot; govax still begins it at the first message, so a system that
  sends none makes no version (kept, DEVIATIONS.md's Phase 150 entry).
  At the author's word, the log's file name, in its records and in
  REPLY/LOG's messages, no longer starts with VMS's `GOVAX::`: govax's
  RMS doesn't parse a node, and a name in the log should be one that can
  be opened as written.
  Who VMS names in the shutdown's "Message from user" was SYSTEM, as
  govax does; at which point in VMS's shutdown the record is written is
  unconfirmed. Tests: multitest's `TestShutdownOperatorLog` and
  `TestEndSessionOperatorLog`. USERS-GUIDE.md, REPLY's help,
  VAX-VMS-INTERNALS.md, and DEVIATIONS.md follow.

- 2026-12-07: subtask 7, the load measurements (D.4). `TestLoad`
  (`internal/sshline/load_test.go`), run with `GOVAX_LOAD=1` (or `idle`
  for the baseline): eight SSH clients on the loopback, the host's clock
  driving the timer; four users run LSPIN, a billion-instruction loop,
  and four type SHOW TIME, DIRECTORY, and RUN HELLO in turn, 30 commands
  each after a random pause of 200 to 1200 ms, each timed from Return
  sent to the next prompt received. On the author's M5 Max, three runs
  under load gave a median of 0.5 to 0.7 ms and a worst of 1.4 ms (the
  targets: 100 ms and 250 ms), with the machine running about 29 million
  instructions a second for the computing users; the idle baseline was
  no faster (RUN HELLO 2.0 ms against 1.1 ms, a single 6.4 ms outlier),
  most likely the host waking an idle core (unconfirmed). The terminal
  read's priority boost has the typing user's process preempt the
  computing images at once. The test fails only past five times either
  target. PERFORMANCE.md has the study.

- 2026-12-07: subtask 8, one footing for both modes. The cost, a first
  look at `cmd/govax`: single-user reads its prompt with readline and a
  program's reads in the host's cooked mode (or `linediscipline` on
  Windows), with `attentionStdin`, `promptKeys`, `promptOutput`, and the
  history files around them, about 2,000 lines with their tests; the
  multiuser console is `hostKeyLine` and the driver on every host. The
  console suite drives DCL through `Dispatch`, so its oracles don't see
  the change. The author's decision (subtask 8's note) is planned as two
  phases: [Phase 152](PHASE-152%20-%20one%20footing.md), the single-user
  console's terminal on the driver, readline removed, process 1 still
  the console's DCL (the console as a session is a larger change, left
  as future work unless the review asks for it); and [Phase
  153](PHASE-153%20-%20password%20expiration.md), VMS's password and
  account expiration, AUTHORIZE's qualifiers, the login's checks and
  forced change, SET PASSWORD's rules, with a probe. PLAN.md's index
  has both.
- 2026-12-07: the author reviewed Phases 152 and 153 and put them before
  this phase's documents. This phase waits at subtask 9 until they are
  done.
- 2026-12-07: subtask 9, the documents. USERS-GUIDE.md's chapter 2 has a
  new section, "Running a multiuser system" (D.6): ten steps, from the
  first start to a security checklist, each linking to section 3's
  reference rather than repeating it. Its examples were run on govax in
  a scratch HOME, the console at a pseudo-terminal and the users with
  OpenSSH's client, both driven by `expect`: the first start and the
  NOREMOTE warning, SET PASSWORD for SYSTEM, ADDUSER, the first SSH
  login's forced change, SHOW USERS and SHOW SYSTEM, SET LOGINS,
  STOP/ID, REPLY, SYSTARTUP_VMS.COM's banner, welcome, and MOUNT/SYSTEM,
  a BACKUP to the host, and the shutdown. Section 3's reference now
  points to the walkthrough and names SET PASSWORD where it says where
  passwords come from. VAX-VMS-INTERNALS.md's 7.18 opens with an overview
  that follows a session through the line, the driver, the login, and
  the system (7.12, 7.17 to 7.21, 8.5, 9.2); the rest of the program's
  sections, read through, were already current, since the step 6 fixes
  and Phase 152 had updated them. HELP GOVAX MULTIUSER names SET
  PASSWORD, the first login's change, and the walkthrough. README.md has
  a new section, "Share it", on the two modes, and no longer calls govax
  single-user; three slips there are fixed too (a broken link, "10 to 20
  million MIPS", two typos).

  Found and fixed while writing the walkthrough:
  - **BACKUP from `[000000...]` stopped at BADBLK.SYS.** On a volume
    whose size isn't a multiple of its cluster (the default volume, an
    RD54 of 311,200 blocks, cluster 3), BADBLK.SYS maps the partial last
    cluster, as VMS's INIT does (a probe's RD54 made on the simh VAX has
    the same 3-block file), and its last block is past the end of the
    container. The save's read of it failed, and the failure ended the
    search: `%BACKUP-E-SEARCHFAIL`, and nothing after BADBLK.SYS saved,
    SMITH's files among them. Now a file that a save can't read is
    `%BACKUP-E-READERR` with the reason, and the save goes on; a block
    past the device's end is `-SYSTEM-F-IVADDR` (`rms.SaveFile.blocks`).
    The choices are unconfirmed (DEVIATIONS.md, Phase 151). Test:
    console's `TestBackupSaveUnreadableFile`. USERS-GUIDE.md's BACKUP
    entry says so.
  - **ADDUSER told only how to log in to single-user govax** (`govax
    --user`). With a password given, it now adds that the user can also
    log in with an SSH client to a multiuser system
    (`TestAddUser`).
- 2026-12-07: subtask 10, DEVIATIONS.md and the follow-up list. Each of
  the program's entries (Phases 141 and 143 to 151) now ends with what
  it keeps and why: govax's own design (the job controller in Go, SSH,
  commands in Go), an oracle difference left open, or a rule that needs
  several logins. Those rules, from the manuals' examples or govax's
  reading of them, are gathered in one list in the Phase 151 entry,
  by subject, for a probe round on a VMS that permits a second login,
  with the few that one console could still settle. Two items were
  stale: Phase 147's "no security alarms" (Phase 150 added them) and
  Phase 149's console data lines, which Phase 152 left as they were
  (kept, with the reason). "The program's follow-up list", above,
  gathers each phase's "Where things stand"; the items later phases did
  are marked where they were written (Phases 141, 148, 149, 150).
- 2026-12-07: subtask 11, PLAN.md. The program's section is marked done,
  and "The remaining phases" gives way to this phase's summary; the
  index's row says done. The phase is done, the author's hands-on checks
  of the milestone and the walkthrough waiting to be reported.
- 2026-12-08: after the phase, at the author's request, SET DEBUG's
  trace on a multiuser console starts each line with the PID of the
  process that was current when the line was begun, `00000000` when none
  was, so the operator can tell whose trace a line is
  (`corevms/consolemsg.go`; `TestConsoleMessages_pid`,
  `TestConsoleDebugOutput`). The single-user console's trace is as it
  was. USERS-GUIDE.md's operator commands and VAX-VMS-INTERNALS.md's
  console section say so.
