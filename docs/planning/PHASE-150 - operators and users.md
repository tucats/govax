# Phase 150 — Multiuser: operators and users

**Status:** planned 2026-12-05. The survey (subtask 1) done and
reviewed 2026-12-06; the probe (subtask 2) is next.

This phase is part of the multiuser program (Phases 141 and 143–151). The
program's plan, survey, and decisions are in
[Phase 141](PHASE-141%20-%20multiuser.md); this doc refines that plan's
entry for Phase 150 ("Later phases — the subtasks as now seen"). Where the
two differ, this doc wins, and its progress log says why. The program's
"Rules for every commit" (Phase 141, Part C) apply to every subtask here.

Subtask 1 is a survey. It takes the code as it stands when the phase
begins, checks each requirement below against it and against the DCL
Dictionary and the System Services manual, settles the open questions,
and rewrites the requirements and subtasks as the phase's decisions before
any other work starts.

This phase needs the multiuser mode of Phase 145. It does not depend on
Phases 148 or 149.

## Goal

The operator and the users can reach each other. Broadcast messages reach
each user's terminal, including in the middle of a line that is being
typed. REPLY sends messages to users and terminals, and enables terminals
as operator terminals. OPCOM's messages appear on `OPA0:` and on the
terminals that REPLY enables. SET LOGINS limits interactive logins. SHOW
TERMINAL and SHOW USERS/FULL describe any terminal and user. Ctrl/T shows
a status line, and batch jobs' `/NOTIFY` reaches the user's terminal.

## Starting point

- **`$BRKTHRU` writes its message once, to the console**, and the
  operator terminal is the console, enabled for every class
  (`corevms/operator.go`; finding 16). Its permission rules were probed in
  Phase 94.
- **There is no REPLY, SET LOGINS, SET BROADCAST, or SHOW TERMINAL.** SET
  TERMINAL has `/BROADCAST` among its characteristics.
- **SHOW USERS** exists from Phase 144, without `/FULL`. *(Resolved in Phase 144: SHOW USERS has `/FULL`, held to VMS 7.1's output.)*
- **OPCOM's terminal** follows the console's name (Phase 141).
- **The line editor** (Phase 143) can redisplay the line being typed.
- **SET DEBUG's trace reaches `OPA0:` through its driver** (fixed
  2026-12-06, before this phase began: the raw host terminal showed its
  lines with no carriage return, written over a program's output).
  `System.ConsoleMessages` and `drivenState.message`
  (`corevms/consolemsg.go`) put a message on a row of its own, ahead of
  whatever holds the output, and redisplay a line being typed below it;
  `drivenState.onMessage` keeps the next write from writing over it.
  The author checked it at a real terminal (2026-12-06): a FORTRAN
  program's RMS trace readable, its output between the trace lines, and a
  command line partly typed at the console shown again below a burst of
  trace lines, the cursor where typing left off.
  `$BRKTHRU` and OPCOM's messages still go through `writeConsole`, an
  ordinary (forced) write to the writer's own terminal, held while a line
  is being typed; subtasks 2 and 4 may build on this path.
- **Ctrl/T** acts at once and calls a hook (Phase 143), with no status
  line yet.

## Governing decisions (Phase 141)

- **Decision 5**: the console is `OPA0:`, where OPCOM's messages go.
- **Decision 8**: Ctrl/T acts at once, read or no read.
- **Decision 13**: the shutdown notice is a broadcast; this phase makes
  broadcasts reach every terminal.

## Sources

- The OpenVMS 7.3-1 *DCL Dictionary*: REPLY, REQUEST, SET BROADCAST, SHOW
  BROADCAST, SET CONTROL (Ctrl/T), SET LOGINS, SHOW TERMINAL, SHOW USERS,
  SPAWN/NOTIFY, SUBMIT/NOTIFY.
- VSI's system services pages (`VSI-system-services-1.txt`): `$BRKTHRU`
  and `$BRKTHRUW`, whose description is fuller than DIGITAL's.
- The *OpenVMS User's Manual* (7.3-1, `OVMS_731_USERS.pdf`): Ctrl/T
  (1.10.4), SHOW TERMINAL (2.8).
- The *OpenVMS System Messages* manual (7.3, `OVMS_73_SYS_MES.PDF`):
  LOGIN-F-LOGDISABL, and OPCOM's request messages.
- Earlier probes' logs of VMS 7.1 (A.9): `testdata/tt143/vax/tt143.raw`
  (byte for byte), `testdata/usr144`, `testdata/priv94`, and the OPCOM
  messages that happened to arrive during `testdata/bat98`, `dcl50`, and
  `lib57`.

## Requirements (Part B settles each)

1. **One broadcast path.** `$BRKTHRU` to one terminal, to a user's
   terminals, to all users, and to every terminal, obeying each
   terminal's NOBROADCAST and its SET BROADCAST classes. A message
   arriving in the middle of a line being typed is written above the
   line, and the line is redisplayed. SET BROADCAST and SHOW BROADCAST.
   Every other sender below uses the same path.
2. **REPLY's messages**: `/ALL`, `/USERNAME`, `/TERMINAL`, `/BELL`,
   `/URGENT`, `/SHUTDOWN`, `/NOTIFY`.
3. **OPCOM per terminal**: its messages on `OPA0:` and on the terminals
   that REPLY/ENABLE names; REPLY's operator qualifiers (`/ENABLE`,
   `/DISABLE`, `/TEMPORARY`, `/STATUS`, `/TO`, `/ABORT`, `/PENDING`,
   `/LOG`); REQUEST, whose requests REPLY answers.
4. **SET LOGINS/INTERACTIVE**, and the messages for a refused login.
5. **SHOW TERMINAL** of any terminal. *(SHOW USERS/FULL resolved in Phase
   144.)*
6. **Ctrl/T's status line.**
7. **Notices as broadcasts**: batch jobs' `/NOTIFY`, SPAWN/NOTIFY (new),
   and the shutdown notice.
8. **The SSH listener's events at the console**, which Phase 147 left to
   this phase.

# Part A — The survey

## A.1 `$BRKTHRU` now

`breakthrough` (`corevms/operator.go`) checks its arguments as VMS does
(Phase 94's probe holds the privilege rules), then writes the message
once, through `env.writeConsole`: the *calling process's own* terminal,
whatever the target. `breakthroughTerminals` only counts: own terminal 1,
a device 1, the caller's own user 1 and another user 0, all users 1, all
terminals the number of TT devices. The IOSB's third and fourth words
are always 0. `flags`, `reqid` (beyond its range check), and `timout`
(beyond its range check) do nothing.

`writeConsole` is `Terminal.write`, which on a driven terminal is
`drivenOutput.Write`: a forced ordinary write, *held* while a read is
started (`drivenState.held`) and queued when the read ends. So in a
multiuser system today, a broadcast sent while its target is typing a
line appears after the line is finished, and it appears on the sender's
terminal, not the target's.

## A.2 The driver already breaks through

Phase 143 gave the driven terminal the write options a broadcast needs
(`corevms/outq.go`): `writeOpts.breakthru` (IO$M_BREAKTHRU: never held by
a read), `canCtrlO` (IO$M_CANCTRLO), and `refresh` (IO$M_REFRESH: the
prompt and the line typed so far are shown again after the write). `emit`
puts a write that goes out while a line is shown on a row of its own.
VSI's `$BRKTHRU` page says the service is exactly that: an
`IO$_WRITEVBLK` with `IO$M_BREAKTHRU`, `IO$M_CANCTRLO`, and, unless
`BRK$M_NOREFRESH`, `IO$M_REFRESH`, on a channel to each target. So the
per-terminal write exists; what is missing is choosing the terminals and
calling it on each.

Ctrl/S (`drivenState.stopped`) stops the drain, not the queue: a
breakthrough write made during Ctrl/S is queued and goes out at Ctrl/Q.

A terminal's characteristics, NOBROADCAST among them (`TT$M_NOBRDCST`
in DEVDEPEND), live in its device record (`termchars.go`), where SET
TERMINAL changes them. Nothing reads NOBROADCAST yet.

## A.3 OPCOM now

`operatorState` holds *one* class mask, the console's, and the
outstanding requests. `opcomMessage` writes through `env.writeConsole`,
so in a multiuser system a `$SNDOPR` from a user at `TTA1:` puts the
OPCOM message on `TTA1:` and not on `OPA0:`: a defect of the kind this
phase exists to fix. `operatorEnable` ignores the terminal its buffer
names. `operatorTerminal` names the console, `_NODE$OPA0:`, whoever asks.

**The banner is wrong.** govax writes

    %%%%%%%%%%% OPCOM    30-DEC-1988 12:57:32.25

(the System Services manual's example). VMS 7.1 writes, in every OPCOM
message the earlier probes caught (`bat98/vax/terminal.log`,
`dcl50/vax/probe50y.log`, `lib57/vax/lib57-term.log`),

    %%%%%%%%%%%  OPCOM  16-NOV-2026 11:24:41.69  %%%%%%%%%%%
    Message from user AUDIT$SERVER on SIMVAX

Two spaces each side of `OPCOM`, two before the closing run of eleven
`%`. The second line's form matches govax's. `internal/console`'s
`operator_test.go` and `priv94oracle_test.go` match the old banner and
change with it.

There is no REQUEST command, so no DCL user can make a request that
REPLY/TO would answer; only a program's `$SNDOPR` can.

## A.4 Notices that don't broadcast

- **Batch `/NOTIFY`** (`batch.go`'s `notifyJob`): in a multiuser system,
  `env.session.write` to each session of the job's user; in single-user
  govax, the console. The text is VMS 7.1's (Phase 98). The write is the
  ordinary held one of A.1: it waits for a line being typed to end.
- **SPAWN/NOTIFY** doesn't exist. The grammar has no `/NOTIFY` on SPAWN,
  and LIB$SPAWN accepts `CLI$M_NOTIFY` and ignores it (`spawn.go`).
- **The shutdown notice** (`shutdown.go`'s `NotifySessions`): the same
  held write, to every session but the console's.

## A.5 Ctrl/T now

The driver notes Ctrl/T when the terminal's `SetControlT` is on
(`driven.go`), and `offerInterrupts` calls `System.TerminalStatus(t)`,
which nobody sets. DCL's SET CONTROL=T reaches `SetControlT` only for a
session's terminal: `noteSessionControlT` skips the console
(`isConsoleTerminal`), so Ctrl/T does nothing at the multiuser console,
which is a driven terminal like any other. In single-user govax the
console's keys are read by readline at the prompt and by the host's
cooked mode while a program runs (`cmd/govax/attention.go`); Ctrl/T
reaches neither.

## A.6 The interactive limit now

`System.InteractiveLimit` is both the limit and the number of terminal
units (`SetInteractiveLimit` makes the units, at least 1); it is
`vax.multiuser.maxusers`, 8 by default. `checkLimits` refuses a login
with LOGIN-F-EXQUOTA when the interactive jobs, the console's not
counted, reach it. `F$GETSYI("IJOBLIM")` reports it. Nothing exempts an
OPER user, and nothing can set the limit to 0.

## A.7 SHOW TERMINAL now

There is no SHOW TERMINAL. Everything it shows is in the device record:
the type (DEVTYPE), the width (DEVBUFSIZ), the page length and the TT$
bits (DEVDEPEND), the TT2$ bits (DEVDEPEND2). govax's terminals have no
line speed; the console's `$QIO` sense mode reports 0, which the Phase 94
oracle already excuses (`priv94LineSpeed`).

## A.8 What the manuals say

- **REPLY** (DCL Dictionary). `/ALL`, `/USERNAME[=(names)]`, and
  `/TERMINAL=(names)` broadcast, are mutually exclusive, and each
  "requires OPER"; the description adds, "To broadcast to a terminal
  other than your own, you must have OPER privilege." `/BELL` rings one
  bell, two with `/URGENT`, three with `/SHUTDOWN`. The receiving
  terminal sees the message "prefixed with the terminal name, the user
  name of the sender, and ... the node name." The text is 1 to 511
  characters. REPLY with no qualifier is an error. `/ENABLE[=classes]`,
  `/DISABLE[=classes]`, `/STATUS`, `/LOG`, `/TO`, `/PENDING` require
  OPER, and SECURITY for the SECURITY class; `/ENABLE` and `/DISABLE`
  can't be given in a batch job. "When an operator logs out from a
  remote or a dial-in terminal, the operator terminal is automatically
  disabled." `/TEMPORARY` makes the enablement last the session.
  "Operator messages are printed on the system console terminal unless
  that terminal is explicitly disabled." `/NOTIFY` (the default) sends
  the sender "a message describing success." `/WAIT` and `/NODE` concern
  OPCOM's delivery and clusters. The tape qualifiers answer the magnetic
  tape file system.
- **REQUEST**. Up to 128 characters, to the operators of `/TO`'s classes
  (CENTRAL by default). With `/REPLY`, `%OPCOM-S-OPRNOTIF, operator
  notified, waiting...hh:mm:ss.cc`, then `%OPCOM-S-OPREPLY, text` when
  answered; Ctrl/C during the wait asks `REQUEST - Message?`, and Ctrl/Z
  there cancels the request.
- **SET BROADCAST** classes: GENERAL (REPLY and `$BRKTHRU`'s default),
  PHONE, MAIL, QUEUE, SHUTDOWN, URGENT, DCL (Ctrl/T and SPAWN/NOTIFY),
  OPCOM, USER1–USER16; ALL and NONE. "SYS$COMMAND must be a terminal."
  **SHOW BROADCAST** lists the disabled classes in `BRK$C_` order, or
  "Broadcasts are enabled for all classes", and adds a note when the
  terminal is NOBROADCAST.
- **`$BRKTHRU`** (VSI). The IOSB's words: status, terminals sent to,
  terminals whose write timed out, terminals set NOBROADCAST. Ctrl/S
  stops a broadcast, "the value of timout is usually exceeded and the
  attempted write to the terminal fails"; `timout` 0 waits forever.
  BRK$C_ALLTERMS skips AUTOBAUD terminals. OPER is needed for more than
  one terminal, for a terminal allocated to another user, and for
  another user. `BRK$M_NOREFRESH` drops the redisplay; `BRK$M_SCREEN`,
  `BRK$M_BOTTOM`, and the erase count place the message on a DEC_CRT
  screen.
- **SET LOGINS**. Requires OPER to set. "Users with the OPER privilege
  are not affected by the limit." Not retroactive.
- **LOGIN-F-LOGDISABL**, "logins are currently disabled - try again
  later" (System Messages).
- **Ctrl/T** (DCL Dictionary, SET CONTROL; User's Manual 1.10.4): "node
  and user names, current time, current process, CPU usage, number of
  page faults, level of I/O activity, and memory usage". The terminal
  must be BROADCAST for the line to appear. The User's Manual's example
  shows an image's name where DCL's shows `(DCL)`.
- **SHOW TERMINAL** of a terminal allocated to another user omits the
  speeds, fills, width, page, and parity. `/BRIEF`, `/FULL` (the
  default), `/PERMANENT` (LOG_IO or PHY_IO).
- **SPAWN/NOTIFY**: only with `/NOWAIT`, refused in a noninteractive
  process, a DCL-class broadcast.

## A.9 What earlier probes already settled

Three of this phase's outputs were captured byte for byte by Phase 143's
probe (`testdata/tt143/vax/tt143.raw`), and none is replayed by a test
yet:

- **Ctrl/T at the DCL prompt** (case E01). After SET CONTROL=T, the
  key at an empty `$ ` prompt gives
  `\r\nSIMVAX::SYSTEM 21:02:04   (DCL)   CPU=00:00:00.83 PF=5853 IO=7196 MEM=363\r\n`
  then the prompt again, `\r\0$ `. After SET NOCONTROL=T the key is
  ignored (not echoed).
- **SPAWN/NOWAIT/NOTIFY's notice at an empty prompt** (cases G01 and
  G02): `\r\n\a\aSubprocess SYSTEM_1 has completed\r\n`, then
  `\r\0$ `. Two bells.
- **SHOW TERMINAL at `OPA0:`** (case H02): the whole display, with
  `Owner: SYSTEM`, speeds of 300, and the characteristics in four
  columns.

From Phase 144's probe (`testdata/usr144`): `F$GETSYI("IJOBLIM")` is 64;
SET LOGINS with no qualifier writes `%SET-I-INTSET, login interactive
limit = 64, current interactive value = 1` with SYSTEM alone at the
console, so VMS counts the console's login; `$STATUS` after it is
`%X107781BB` (the message, inhibited). The simh VAX has 32 terminal
units, TTA0 to TTD7, all idle.

From Phase 94's (`testdata/priv94`, cases 253–261): BRK$C_ALLTERMS with
OPER gave an IOSB of 1 sent and 32 in the fourth word, the 32 idle units.
The oracle excuses it today ("govax's one terminal takes it").

## A.10 What Phases 143–147 left to this phase

- Phase 143: Ctrl/T's status line, broadcasts in the middle of a line,
  SHOW TERMINAL.
- Phase 144: SHOW USERS/PAGE, broadcasts to a user's terminal, SET LOGINS
  changing the limit.
- Phase 147 (D.9 and the review's question 4): the SSH listener's events
  at a console, and the operator of a headless system, who has none.

# Part B — Decisions

Proposed; each is the author's to change. "D.n" names decision n.
"Unconfirmed" marks a rule that no manual or probe settles; each becomes
an entry in DEVIATIONS.md when its subtask lands. "govax's choice" marks
a rule that VMS has no counterpart for. "The probe" is subtask 2's.

1. **One broadcast path** (requirement 1; A.1, A.2). corevms gains one
   function that sends a message to a list of terminals, with a class
   (`BRK$C_`), carriage control, and whether to refresh. For each
   terminal:

   - a terminal set NOBROADCAST, or with the class disabled by SET
     BROADCAST, is skipped and counted in the IOSB's fourth word
     (unconfirmed for the class: the manual names only NOBROADCAST);
   - a driven terminal gets a breakthrough write (`breakthru`,
     `canCtrlO`, and `refresh` unless `BRK$M_NOREFRESH`), which a read
     never holds;
   - a terminal that isn't driven (single-user govax's console) gets the
     write it gets today.

   `$BRKTHRU`, REPLY, OPCOM, Ctrl/T, and the notices of D.12 all use it.
   Nothing else writes to another process's terminal.

2. **The targets** (A.8; priv94). Own terminal (sndtyp 0): the caller's
   terminal, none for a process without one. BRK$C_DEVICE: the named
   terminal; one that another user's job owns needs OPER (the manual;
   SS$_NOOPER). BRK$C_USERNAME: the terminal of each interactive job of
   that user. BRK$C_ALLUSERS: the terminal of every interactive job, the
   console's among them. BRK$C_ALLTERMS: those, and each idle unit,
   which is counted in the fourth word as VMS 7.1 counted its 32
   (priv94 254, whose oracle exception then goes when govax runs with
   units; unconfirmed why VMS counts them there). The privilege checks
   stay as Phase 94 probed them.

3. **Ctrl/S and `timout`** (open question 2). The message is queued like
   any breakthrough write and appears at Ctrl/Q, as VMS's appears when
   the terminal resumes. `timout` is checked and has no other effect: no
   write is ever counted as timed out (the third word is 0). A deviation,
   logged: VMS gives up on a stopped terminal after `timout` seconds.

4. **`$BRKTHRU`'s flags.** `BRK$M_NOREFRESH` is honored.
   `BRK$M_SCREEN`, `BRK$M_BOTTOM`, and the erase count are ignored, every
   terminal getting the carcon form, as a terminal without DEC_CRT does
   (a deviation, logged). `BRK$M_CLUSTER` is meaningless on one node.
   Broadcast mailboxes (BRDCSTMBX) are out of scope.

5. **SET BROADCAST and SHOW BROADCAST** (A.8). The class mask belongs to
   the terminal (`corevms.Terminal`), as NOBROADCAST does, so a sender
   checks the target's own setting. A unit's Terminal is made at each
   login, so each login starts with every class enabled; the console's
   mask lasts as long as the system (unconfirmed: the probe's optional
   case G01 can settle whether VMS keeps the console's across a login).
   SYS$COMMAND not a terminal is an error (its message from the probe).
   SHOW BROADCAST's lines are the manual's examples, checked by the probe.

6. **REPLY's messages** (requirement 2; A.8). A command in Go in
   `internal/dclcmd`, sending through D.1 with class GENERAL, URGENT
   (`/URGENT`), or SHUTDOWN (`/SHUTDOWN`). The header that precedes the
   text, the bells' placement, the `/NOTIFY` message back to the sender,
   and the error for no qualifier come from the probe. Privileges: OPER
   for `/ALL`, and for `/USERNAME` or `/TERMINAL` naming anyone or
   anything but the sender's own user and terminal; the probe checks the
   exception (A.8 is ambiguous). `/WAIT` and `/NODE` are accepted and
   change nothing. The tape qualifiers are out of scope.

7. **OPCOM per terminal** (requirement 3; A.3).

   - The operator state keeps a class mask per terminal. `OPA0:` starts
     enabled for every class, as now; another terminal starts with none.
   - OPCOM's messages go through D.1, class OPCOM, to every terminal
     enabled for any of the message's classes, not to the sender's
     terminal. A request is answered OPC$_NOPERATOR only when no
     terminal at all is enabled for its classes.
   - The banner becomes VMS 7.1's (A.3).
   - REPLY/ENABLE and /DISABLE act on the terminal REPLY is typed at
     (OPER; SECURITY for SECURITY; refused in a batch job). OPCOM
     answers with "operator enabled" / "operator disabled" and the
     status, in the probe's form. `$SNDOPR`'s OPC$_RQ_TERME acts on the
     terminal its buffer names instead of on the console.
   - An enablement on a unit ends with its session, since every unit is
     remote (SSH) and the manual disables a remote operator at logout.
     `/TEMPORARY` is accepted, the same thing. The console's lasts.
   - REPLY/STATUS, /TO, /ABORT, and /PENDING are the operator functions
     `operator.go` already has (status, reply), extended with abort and
     pending; each needs OPER and an enabled terminal.
   - REPLY/LOG and /NOLOG announce as `OPC$_RQ_LOGI` does today; govax
     keeps no operator log file (out of scope).
   - On a headless system, where there is no `OPA0:`, OPCOM's messages
     for the console go to standard output, the listener's log
     (govax's choice; agreed on review, question 5). govax's own
     operator commands stay the console's (Phase 146, Decision 8), so a
     headless system still has no one to give them.

8. **REQUEST** (A.3, A.8). New, so that REPLY/TO, /PENDING, and /ABORT
   have a requester at DCL level: `/TO` (CENTRAL by default) and
   `/REPLY`, the OPRNOTIF and OPREPLY messages, and the Ctrl/C dialogue.
   It makes an OPCOM request with a reply mailbox, as `$SNDOPR` does, and
   waits in the scheduler for the reply. The probe gives its messages
   (a batch job makes the request, answered at the console).

9. **SET LOGINS** (requirement 4; A.6). The limit (IJOBLIM) is separated
   from the units: `vax.multiuser.maxusers` makes the units at boot, and
   SET LOGINS/INTERACTIVE=n sets the limit, 0 or more, needing OPER.
   The count is every interactive job, the console's included, as VMS
   counts it (usr144: 1 with SYSTEM alone). So that a fresh system
   still admits `maxusers` users besides the console, the default
   limit becomes `maxusers` + 1, and `F$GETSYI("IJOBLIM")` reports 9
   instead of 8 (agreed on review, question 2: match VMS wherever there
   is no clear reason to differ). A login is refused with
   LOGIN-F-LOGDISABL when the limit is 0 and LOGIN-F-EXQUOTA when the
   count has reached it, unless the account has OPER among its
   authorized privileges (the manual; whether VMS checks authorized or
   default privileges is unconfirmed). A login also finds no free unit,
   as now, when every unit is taken. SET LOGINS with or without
   `/INTERACTIVE` and no value writes the usr144 message; with a value
   the manual's example says the same message follows. `$STATUS` is
   `%X107781BB`.

10. **SHOW TERMINAL** (requirement 5; A.7). From the device record, in
    tt143 H02's layout, with `/BRIEF` in the manual's. `Owner:` is the
    owning job's username; an idle unit has none. Speeds show 9600 for
    every terminal (govax's choice: its lines have no speed; the console's
    300 on the simh VAX is an oracle difference, as Phase 94's is). A
    terminal another user's job owns omits the speeds, fills, width,
    page, and parity (the manual). `/PERMANENT` needs LOG_IO or PHY_IO
    and shows the same characteristics, since govax keeps no separate
    permanent set (as SET TERMINAL/PERMANENT does today). A device that
    isn't a terminal gets the probe's message.

11. **Ctrl/T** (requirement 6; A.5, A.9). The status line is tt143 E01's:
    `NODE::name hh:mm:ss image CPU=hh:mm:ss.cc PF=n IO=n MEM=n`, with
    `   (DCL)   ` at DCL level. Which name (user or process) and the image
    field's width come from the probe (a subprocess, a short and a long
    image name). PF is the page faults, IO the direct and buffered I/O
    counts added, MEM the working set's pages in use (unconfirmed which
    count). It is a DCL-class broadcast to the terminal, so NOBROADCAST
    and SET BROADCAST=NODCL silence it (the User's Manual), and a line
    being typed is redisplayed after it. The process described is the
    one the terminal is attached to (`Terminal.Attached`). It works at
    every driven terminal whose DCL has SET CONTROL=T, the multiuser
    console's included (`noteSessionControlT` no longer skips it). In
    single-user govax Ctrl/T does nothing (question 3): the console's
    prompt is readline's, and USERS-GUIDE.md says so.

12. **Notices as broadcasts** (requirement 7; A.4).

    - SUBMIT/NOTIFY's message: class QUEUE, to each terminal of the
      job's user (D.2's BRK$C_USERNAME), its bytes from the probe.
    - SPAWN/NOTIFY: added to the grammar and to LIB$SPAWN's
      `CLI$M_NOTIFY`; only with `/NOWAIT` and in an interactive process
      (the manual); class DCL; tt143 G01's bytes, two bells.
    - The shutdown notice: class SHUTDOWN, to every interactive job's
      terminal but the operator's (Decision 13).
    - In single-user govax each goes to the console as now.

13. **The SSH listener's events** (requirement 8; A.10). A break-in
    evasion's start, and a login refused under one, become OPCOM
    messages of the SECURITY class, in the AUDIT$SERVER form the bat98
    log shows (`Security alarm (SECURITY) and security audit
    (SECURITY) on NODE, system id: ...`, `Auditable event: ...`), the
    event's name unconfirmed. Logins, logouts, and failed passwords
    aren't shown at the console, as VMS shows them only when its audit
    alarms are set for them (govax has no SET AUDIT). A headless system
    logs all of them to standard output as now. (Question 4: only
    alarm-style messages at the console, agreed on review.)

14. **Single-user govax** (Tests). `$BRKTHRU` still writes to the console
    as today, and every command of this phase works there with the one
    terminal: REPLY to oneself, REQUEST and REPLY/TO between a program
    and the console, SET BROADCAST, SHOW TERMINAL, SET LOGINS (which has
    no logins to limit).

## Answers to the open questions

1. **Ctrl/T's status line on VMS 7.1**: tt143 E01 has it at DCL level
   (A.9). The probe adds an image's form, a subprocess's, the middle of a
   typed line, and NODCL. VMS 7.3 isn't at hand; 7.1's is held.
2. **A broadcast to a terminal held by Ctrl/S** waits on VMS, and fails
   after `timout` seconds if one was given (VSI's `$BRKTHRU` page). D.3:
   govax queues it, shown at Ctrl/Q, and never times out.
3. **REPLY's privileges** (A.8): OPER for every qualifier that broadcasts
   or acts as an operator, SECURITY besides for the SECURITY class. The
   probe settles the exception for one's own user and terminal, and
   `/ABORT`, which the manual leaves unstated.

## Questions for the review

1. **The probe first.** The probe was subtask 9. It is moved to subtask
   2, so that REPLY's header, OPCOM's replies, REQUEST's messages, and
   Ctrl/T's fields are known before they are written, as Phase 148 probed
   during its survey. Agreed?
2. **IJOBLIM** (D.9). Count the console's login, as VMS does, and raise
   the default limit to `maxusers` + 1, so `F$GETSYI("IJOBLIM")` says 9
   on a default system? Or keep Phase 144's rule (the console not
   counted, the limit 8), and show SET LOGINS's count without the
   console, unlike VMS?
3. **Ctrl/T in single-user govax.** (a) None: the console's prompt is
   readline's, where Ctrl/T transposes characters. (b) While a program
   runs, by the host's status key: on macOS, Ctrl/T is the terminal's
   STATUS character and raises SIGINFO, which govax could take; Linux has
   no equivalent. Recommended: (a), single-user's console being
   readline's by Phase 143's decision.
4. **The listener's events** (D.13). Break-ins only, as SECURITY alarms?
   Or also logins and logouts at the console, as govax's own messages
   (VMS shows them only with audit alarms enabled)?
5. **A headless system** (D.7). OPCOM's console messages to standard
   output, and govax's own operator commands (Phase 146, Decision 8)
   still no one's, as now? The alternative, a REPLY-enabled terminal with
   OPER as govax's operator, would hand govax's own controls to a remote
   user.
6. **SHOW USERS/PAGE** (Phase 144 left it here). It is a screen pager
   with no other use; out of scope?

## The review (2026-12-06)

The author's answers:

1. **The probe first**: agreed; it is subtask 2.
2. **IJOBLIM**: count the console's login and raise the default limit to
   `maxusers` + 1 (D.9). As a rule for the phase: where govax differs
   from VMS with no clear reason to, it matches VMS.
3. **Ctrl/T in single-user govax**: it does nothing there, and the
   documents say so (D.11).
4. **The listener's events**: only alarm-style messages at the console
   (D.13).
5. **A headless system**: agreed (D.7).
6. **SHOW USERS/PAGE**: out of scope.

## Subtasks

1. **Survey.** Read `operator.go`, the Phase 94 probes of `$BRKTHRU`,
   and what Phases 143 to 145 left. Settle the open questions. Rewrite
   the requirements as decisions. The author reviews the result.
   (done 2026-12-06)
2. **Probe**, by one user at the console (the author's simh VAX permits
   one login; Phase 141, "Probes"), byte for byte with tt143's
   `ttprobe.py`. Its cases are listed below. A README and the log in
   `testdata/opr150/`; what it settles goes into Part A as A.11 and into
   the decisions before subtask 3. REPLY's messages as another user's
   terminal displays them, and SHOW USERS with several users, rest on the
   manuals' examples, marked so and listed as unconfirmed in
   DEVIATIONS.md. (Materials written 2026-12-06; the run is the
   author's.)
3. **The broadcast path and `$BRKTHRU`** (D.1–D.5): the targets, the
   IOSB's words, NOBROADCAST and the classes, the breakthrough write and
   the redisplay, SET BROADCAST and SHOW BROADCAST.
4. **REPLY's messages** (D.6).
5. **OPCOM per terminal, REPLY's operator qualifiers, and REQUEST** (D.7,
   D.8, D.13): the banner, the listener's events, the headless log.
6. **SET LOGINS/INTERACTIVE** (D.9).
7. **SHOW TERMINAL** (D.10).
8. **Ctrl/T's status line** (D.11).
9. **Notices as broadcasts** (D.12): SUBMIT/NOTIFY, SPAWN/NOTIFY, the
   shutdown notice.
10. **The oracle**: tt143's E01, G01, G02, and H02 and the new probe's
    cases replayed on driven virtual lines (`internal/multitest`), each
    difference listed with its reason.
11. **Documents.** USERS-GUIDE.md (REPLY, REQUEST, SET BROADCAST, SHOW
    BROADCAST, SET LOGINS, SHOW TERMINAL, SPAWN/NOTIFY, Ctrl/T, the
    operator), HELP, VAX-VMS-INTERNALS.md (broadcasts and OPCOM), and
    DEVIATIONS.md. Each follows `docs/planning/STYLE-GUIDE.md`.

### Probe cases (subtask 2)

`testdata/opr150/README.md` lists the cases and says how to run them;
`opr150.script` types them. SYSTEM at `OPA0:`, behind tt143's
`ttprobe.py` (with two statements added, `WAITRE` and `SENDF`, to answer
OPCOM's request by its number). Batch jobs, also SYSTEM's, are the
second job. The cases restore the console's settings as they go.

- **B** (B01–B14): REPLY to one's own user and terminal, `/BELL`,
  `/URGENT`, `/SHUTDOWN`, `/NONOTIFY`, no qualifier, without OPER; SET
  BROADCAST=NOGENERAL and SET TERMINAL/NOBROADCAST against it; a
  subprocess's REPLY arriving mid-line, at the end and in the middle of
  the line; SHOW BROADCAST's forms; SET BROADCAST in a batch job; REPLY
  to an idle unit and to a user not logged in.
- **O** (O01–O12): REPLY/ENABLE, /DISABLE, /STATUS, SECURITY without the
  privilege; REQUEST, to a disabled class, under NOOPCOM; a batch job's
  REQUEST/REPLY answered by /PENDING and /TO, and by /ABORT; Ctrl/C and
  Ctrl/Z during the console's own REQUEST/REPLY; OPCOM's message
  mid-line; REPLY/LOG.
- **L** (L01–L03): SET LOGINS with a value, without, 0, and
  `F$GETSYI("IJOBLIM")`.
- **T** (T01–T04): SHOW TERMINAL/BRIEF, of an idle unit, of a disk and of
  no device, /PERMANENT.
- **C** (C01–C06): Ctrl/T mid-line, during WAIT, during two images (a
  short name and a long one), in a subprocess, under NODCL and
  NOBROADCAST.
- **N** (N01–N06): SUBMIT/NOTIFY at an empty prompt, mid-line, of a
  failure, under NOQUEUE; SPAWN/NOTIFY under NODCL and without /NOWAIT.
- **By hand** after the script: a logout and a new login, then SHOW
  BROADCAST and REPLY/STATUS (whether the console keeps its classes).

## Tests

- A broadcast to all users on virtual lines, one of them in the middle of
  typing a line, the line redisplayed intact; NOBROADCAST and a disabled
  class each counted in the IOSB's fourth word.
- REPLY/USERNAME and /TERMINAL reaching another session's terminal; the
  privilege refusals.
- REPLY/ENABLE on a user's terminal, and an OPCOM message that reaches
  it; its enablement gone after the session logs out; a `$SNDOPR` from a
  user reaching `OPA0:` and not the user.
- REQUEST/REPLY in one session answered by REPLY/TO at the console.
- SET LOGINS/INTERACTIVE=0 refusing a new login with LOGDISABL, an OPER
  account admitted, and the operator's session unaffected.
- SHOW TERMINAL of one's own terminal, another's, an idle unit's.
- Ctrl/T at a session's terminal and at the console, mid-line.
- SUBMIT/NOTIFY and SPAWN/NOTIFY arriving while a line is typed.
- The oracle of subtask 10.
- Single-user `$BRKTHRU` unchanged.

## Hands-on checks by the author

The author offered (2026-12-05) to test as an end user what automated
tests cannot confirm. When a subtask below reaches one of these, it is
tested as far as code can test it, the author receives a short checklist
(what to run, what to look for), and the result is recorded in the
progress log. A behavior is not marked verified until the author reports
it.

- A broadcast or REPLY arriving while the user is typing a line in a real terminal: the message above the line, the line redisplayed.
- Ctrl/T's status line at a real terminal.
- An OPCOM message reaching an SSH user's terminal after REPLY/ENABLE there.

## Out of scope

- MAIL and PHONE (Phase 141, Future work).
- The magnetic tape file system's requests and REPLY's tape qualifiers.
- An operator log file (`OPERATOR.LOG`).
- Broadcast mailboxes (BRDCSTMBX) and `$BRKTHRU`'s screen formatting
  (D.4).
- SHOW USERS/PAGE (the review, question 6).
- Ctrl/T in single-user govax (the review, question 3).

## Where things stand

The survey is done and reviewed (2026-12-06). The probe's materials are
in `testdata/opr150/` (subtask 2). Next: the author's run on the simh
VAX, by its README; then what it settles goes into Part A as A.11 and
into the decisions, and subtask 3 begins.

## Progress log

- **2026-12-05** — Planned from Phase 141's entry for this phase, at the
  author's request, with subtask 1 a survey that brings the plan up to
  date and settles its requirements. SET BROADCAST was added to
  requirement 1, since `$BRKTHRU` obeys its classes.
- **2026-12-05** — The probe (subtask 9) limited to what one console
  session can do, since the author's simh VAX permits one login; messages
  between users rest on the manuals' examples.
- **2026-12-05** — "Hands-on checks by the author" added: what the
  author, who offered to test as an end user, is to confirm where
  automated tests cannot.
- **2026-12-06** — Subtask 1, the survey: Parts A and B, the answers to
  the open questions, six questions for the review, and the subtasks
  rewritten (eleven). Found: `$BRKTHRU` and OPCOM write to the *sender's*
  terminal in a multiuser system, and their writes wait for a typed line
  to end (A.1, A.3); OPCOM's banner differs from VMS 7.1's (A.3); Phase
  143's probe already holds Ctrl/T's line, SPAWN/NOTIFY's notice, and
  SHOW TERMINAL at `OPA0:`, none yet replayed (A.9); VMS counts the
  console's login in SET LOGINS's count (A.9). Added to the phase:
  REQUEST (so that REPLY/TO has a DCL requester), SPAWN/NOTIFY, SHOW
  BROADCAST, and the listener's events from Phase 147. The probe moved
  from subtask 9 to subtask 2 (question 1).
- **2026-12-06** — The author's review ("The review (2026-12-06)"): all
  six proposals agreed, question 2 decided for VMS's count, with the rule
  that govax matches VMS wherever it differs with no clear reason to.
  Subtask 1 done.
- **2026-12-06** — Subtask 2's materials: `testdata/opr150/` (README,
  the script of 47 cases, the setup procedure, SPIN, the subprocess and
  batch procedures, the exchange volume's script). tt143's `ttprobe.py`
  gained `WAITRE` and `SENDF`, so a case can answer an OPCOM request by
  the number OPCOM gives it; tt143's script still parses unchanged.
  Checked on the host: the script parses, `WAITRE`/`SENDF` against a fake
  VAX, the exchange volume builds, and SPIN assembles, links under both
  names, and runs five seconds under govax. The run on VMS is the
  author's. The case list differs from the survey's draft: SUBMIT/USER
  isn't needed (the batch jobs are SYSTEM's), and B10, B13, B14, O10's
  Ctrl/C dialogue, O11, and N02's mid-line notice were added.
