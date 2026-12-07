# Phase 150 — Multiuser: operators and users

**Status:** done 2026-12-07. The survey (subtask 1) done and reviewed
2026-12-06; the probe (subtask 2), the broadcast path (subtask 3),
REPLY's messages (subtask 4), OPCOM per terminal with REQUEST
(subtask 5), SET LOGINS (subtask 6), SHOW TERMINAL with permanent
characteristics (subtask 7), Ctrl/T (subtask 8), and the notices as
broadcasts (subtask 9) done 2026-12-06; the oracle (subtask 10) and the
documents (subtask 11) done 2026-12-07. The author's hands-on checks
are to come.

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

## A.11 What the probe settled (2026-12-06)

`testdata/opr150/vax/opr150.raw`, VMS 7.1 on the author's simh VAX, every
case run (B12 stopped while SYS$BATCH was stopped; its job ran once the
queue was started, and its log is TYPEd at the end). The bytes are in the
log; this is what they say. The `STATUS %X7FFEC964` lines are no
statuses: on VMS, F$FAO's `!XL` of `$STATUS` printed the same value
after every command, which suggests `$STATUS` is a string symbol there
(govax's is an INTEGER; see "Found, for later" in the progress log).

**REPLY's messages** (B01–B05, B13, B14).

- The header is `Reply received on NODE from user USER at
  _NODE$TERM:   hh:mm:ss` (three spaces before the time), then the text
  on its own line. `/URGENT`: `*URGENT* message on NODE from user ...`;
  `/SHUTDOWN`: `SHUTDOWN message on NODE from user ...`.
- `/BELL` puts one BEL before the header; with `/URGENT` a second after
  the header's time; with `/SHUTDOWN` one after the header and two after
  the text.
- A message is `\r\n`, the header, `\r\n`, the text, `\r\n`, at the
  terminal's cursor.
- REPLY's notice to the sender (`/NOTIFY`, the default) is a broadcast of
  its own (it broke through a typed line in B09): `User SYSTEM has been
  notified on SIMVAX.` for `/USERNAME=name`, `Terminal _SIMVAX$OPA0: has
  been notified.` for `/TERMINAL`, `1 terminal has been notified on
  SIMVAX.` for `/ALL` and for `/USERNAME` with no name. `/NONOTIFY` has
  none.
- A REPLY that reaches no terminal says nothing at all, with no error:
  NOGENERAL (B07), NOBROADCAST (B08), a user not logged in (B14). An idle
  unit counts as notified (B14: `Terminal _SIMVAX$TTA1: has been
  notified.`).
- REPLY with no qualifier is `%DCL-W-VALREQ, missing qualifier or keyword
  value - supply all required values`.

**Privileges** (B06, O04).

- Without OPER, every REPLY broadcast fails, to one's own user and
  terminal too: `%OPCOM-F-NOOPER, operation requires OPER privilege`.
- REPLY/ENABLE without OPER, and REPLY/ENABLE=SECURITY without SECURITY,
  give no error to the command; OPCOM answers with a message whose body is
  `An illegal operator request was made`.
- REPLY/STATUS works without OPER.
- SET LOGINS/INTERACTIVE=n without OPER is `%SYSTEM-F-NOOPER, operation
  requires OPER privilege`; the display needs nothing.

**A message while a line is typed** (B09, B10, O11, C01, N02). The
message goes out on a new row (`\r\n` first), and then the prompt and the
line are written again (`\r\0$ W "half`). With the cursor in the middle of
the line, backspaces then put the cursor back where it was. That is D.1's
breakthrough write with refresh, as Phase 143's driver does it.

**SET BROADCAST and SHOW BROADCAST** (S00, B07, B08, B11, B12, the steps
by hand).

- SHOW BROADCAST writes `Broadcasts are enabled for all classes`, or
  `Broadcasts are disabled for all classes`, or `Broadcasts are currently
  disabled for:` followed by each class on its own line, indented four
  spaces.
- NOBROADCAST adds `Terminal is set "No Broadcast"; no broadcast messages
  will be displayed.`
- `SET BROADCAST=(NOALL,USER1)`, the manual's example, is an error on VMS
  7.1: `%DCL-W-NOTNEG, qualifier or keyword not negatable - remove "NO" or
  omit`, then ` \NOALL\`.
- In a batch job, SET BROADCAST gives `%SET-W-READERR, error reading
  broadcast classes` and `-SET-W-NOTTERM, input device is not a
  terminal`; SHOW BROADCAST gives the same with SHOW-W-.
- SHOW TERMINAL in a batch job is `%SYSTEM-F-IVDEVNAM, invalid device
  name`. REPLY/ENABLE in a batch job says nothing.
- **A login resets the classes**: SET BROADCAST=NOMAIL, LOGOUT, a new
  login at the console, and SHOW BROADCAST says all are enabled.
- Every SET TERMINAL writes `ESC >` (keypad numeric mode) to the terminal.

**OPCOM** (S00, B06, O01–O12, the steps by hand).

- A message is `\r\n`, then `BEL%%%%%%%%%%%  OPCOM  dd-MMM-yyyy
  hh:mm:ss.cc  %%%%%%%%%%%`, then its lines. The day has a leading space
  when it is one digit (`OPCOM   6-DEC-2026`). The last line ends with a
  bare LF, then `\r\n`.
- REPLY/ENABLE, /DISABLE, and /STATUS are each answered with one message,
  `Operator status for operator _SIMVAX$OPA0:`, then the enabled classes,
  separated by `, ` and wrapped so that no line passes 79 columns. There
  is no separate "operator enabled" message.
- **The console's operator classes survive a login**: REPLY/DISABLE=
  PRINTER, LOGOUT, a new login, and REPLY/STATUS still lacks PRINTER.
- REQUEST with no reply asked: `Message from user SYSTEM on SIMVAX`, then
  `_SIMVAX$OPA0:, text`, with the requester's terminal before the comma.
  With `/REPLY`: `Request n, from user SYSTEM on SIMVAX`. A batch job's
  request names its process instead of a terminal (`BATCH_2, O08 please
  answer`). Request numbers start at 1.
- REQUEST/TO a class no terminal is enabled for, with no reply asked,
  says nothing, with no error (O06). Under SET BROADCAST=NOOPCOM the
  console shows no OPCOM message (O07).
- The requester waiting for a reply sees `%OPCOM-S-OPRNOTIF, operator has
  been notified, waiting... hh:mm:ss.cc`. (The manual's text is
  `operator notified, waiting...`.)
- REPLY/TO: the operator sees BEL, the text, and `hh:mm:ss.cc, request n
  was completed by operator _SIMVAX$OPA0:`; the requester sees
  `%OPCOM-S-OPREPLY, ` then the same two lines, and the REQUEST ends.
- REPLY/PENDING: the operator sees nothing; the requester sees the
  OPREPLY form ending `request n is pending by operator ...`, then a new
  OPRNOTIF line, and waits on.
- REPLY/ABORT: `... was aborted by operator ...`, to both, and the
  REQUEST ends.
- Ctrl/C during REQUEST/REPLY echoes the Cancel notice, then
  `%OPCOM-I-RQST_PROMPT, REQUEST - Enter message or cancel request with
  control/Z.` and `REQUEST - Message? `. Ctrl/Z there echoes Exit; OPCOM
  tells the operators `Request 3 was canceled`; the requester sees
  `%OPCOM-S-OPREPLY, ` and the same OPCOM message, without its BEL.
- REPLY/LOG writes three OPCOM messages: `Logfile was closed by operator
  _SIMVAX$OPA0:` with `Logfile was SIMVAX::SYS$SYSROOT:[SYSMGR]OPERATOR.LOG;37`;
  `Logfile has been initialized by operator _SIMVAX$OPA0:` with `Logfile
  is ...;38`; and `Operator status for operator
  SIMVAX::SYS$SYSROOT:[SYSMGR]OPERATOR.LOG;38` with the log's classes.

**SET LOGINS** (B06, L01–L03, Z99). Each form writes `%SET-I-INTSET,
login interactive limit = n, current interactive value = 1`, the new
limit when one is given. `=0` is accepted. `F$GETSYI("IJOBLIM")` follows
the limit.

**SHOW TERMINAL** (T01–T04).

- `/BRIEF`: the `Terminal:` line, then `Terminal Characteristics:` with
  `Speed:`, `Page:`, `Width:` and twelve characteristics in three
  columns.
- An idle unit shows `Device_Type: Unknown       Owner: No Owner`, speeds
  9600, and its own characteristics (Autobaud, No Tab, No ANSI_CRT, ...).
- A disk is `%SYSTEM-F-IVDEVNAM, invalid device name`. A device that
  doesn't exist is `%SYSTEM-W-NOSUCHDEV, no such device available`.
- **`/PERMANENT` shows a different set**: the console's permanent
  characteristics are an LA36, 132 columns, Hardcopy, No ANSI_CRT. VMS
  keeps a terminal's permanent characteristics apart from its current
  ones.

**Ctrl/T** (C01–C06).

- The line is `NODE::process hh:mm:ss image CPU=hh:mm:ss.cc PF=n IO=n
  MEM=n`. It names the process (`SIMVAX::SYSTEM_1` in a subprocess), not
  the user.
- The image field is nine characters, left-justified and cut to nine
  (`S        `, `SPINNINGF`); at DCL level it is `  (DCL)  `, so the line
  reads `hh:mm:ss   (DCL)   CPU=`.
- At a read, `\r\n`, the line, `\r\n`, and the line being typed is
  redisplayed. During WAIT or an image, `\r`, the line, `\r\n`.
- In a subprocess Ctrl/T worked before its own SET CONTROL=T, so the
  setting comes from the parent or from the terminal.
- After SET BROADCAST=NODCL, and after SET TERMINAL/NOBROADCAST, the key
  shows nothing.

**Notices** (N01–N06).

- SUBMIT/NOTIFY's notice is `\r\n\r\n BEL BEL Job NAME (queue
  SYS$BATCH, entry n) completed\r\n`, or `terminated with error status`
  and then the message (`%SYSTEM-F-ABORT, abort`). It breaks through a
  typed line, which is then redisplayed.
- SET BROADCAST=NOQUEUE silences it, and NODCL silences SPAWN/NOTIFY's.
- SPAWN/NOTIFY without `/NOWAIT` is `%DCL-W-NOTIFY, /NOTIFY not allowed -
  do not use with /WAIT or in batch jobs`.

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
   checks the target's own setting. Every login starts with every class
   enabled, the console's too (A.11: VMS resets them at a login). With
   SYS$COMMAND not a terminal, SET and SHOW BROADCAST give READERR and
   NOTTERM (A.11). SHOW BROADCAST's lines are the probe's, not the
   manual's; `(NOALL,...)` is NOTNEG, as on VMS 7.1.

6. **REPLY's messages** (requirement 2; A.8). A command in Go in
   `internal/dclcmd`, sending through D.1 with class GENERAL, URGENT
   (`/URGENT`), or SHUTDOWN (`/SHUTDOWN`). The header, the bells, the
   notice back to the sender (itself a GENERAL broadcast to the sender's
   terminal), the silence when no terminal is reached, and VALREQ for no
   qualifier are A.11's. Every broadcast needs OPER, to one's own user
   and terminal too (`%OPCOM-F-NOOPER`; A.11 settles A.8's ambiguity). An
   idle unit counts as notified. `/WAIT` and `/NODE` are accepted and
   change nothing. The tape qualifiers are out of scope.

7. **OPCOM per terminal** (requirement 3; A.3).

   - The operator state keeps a class mask per terminal. `OPA0:` starts
     enabled for every class, as now; another terminal starts with none.
   - OPCOM's messages go through D.1, class OPCOM, to every terminal
     enabled for any of the message's classes, not to the sender's
     terminal. A request is answered OPC$_NOPERATOR only when no
     terminal at all is enabled for its classes.
   - The banner becomes VMS 7.1's (A.3).
   - REPLY/ENABLE and /DISABLE act on the terminal REPLY is typed at.
     OPCOM answers each with one status message (A.11). Without OPER, or
     SECURITY for that class, the answer is OPCOM's `An illegal operator
     request was made`, and the command itself reports no error. In a
     batch job they do nothing, silently. `$SNDOPR`'s OPC$_RQ_TERME acts
     on the terminal its buffer names instead of on the console.
   - A message names the requester's terminal before the text, or its
     process name when it has none (A.11). Request numbers start at 1.
     REQUEST/TO a class nobody is enabled for, with no reply asked, is
     silent.
   - An enablement on a unit ends with its session, since every unit is
     remote (SSH) and the manual disables a remote operator at logout.
     `/TEMPORARY` is accepted, the same thing. The console's lasts, across
     a login too (A.11).
   - REPLY/STATUS needs no privilege (A.11). /TO, /ABORT, and /PENDING are
     the operator's reply, extended with abort and pending, each in
     A.11's words to the operator and to the requester; each needs OPER
     and an enabled terminal.
   - **The operator log** (question 7, agreed 2026-12-06). OPCOM writes
     every message it sends, banner and all, to `SYS$MANAGER:OPERATOR.LOG`
     on the system volume, whichever terminals are enabled. The log is an
     operator of its own, enabled for every class at first; A.11's
     REPLY/LOG status message names it (`NODE::SYS$SYSROOT:[SYSMGR]
     OPERATOR.LOG;n`). A new version is begun when the system starts.
     REPLY/LOG closes the log and begins a new version, with A.11's three
     messages; REPLY/NOLOG closes it and begins none, until a REPLY/LOG.
     Both need OPER and an enabled terminal (the manual). Each message is
     written and the file flushed as it is sent, so that a crash loses
     none. A system with no system volume (`--system-file none`) has no
     log, and REPLY/LOG says so (its message unconfirmed).
   - On a headless system, where there is no `OPA0:`, OPCOM's messages
     for the console go to standard output, the listener's log
     (govax's choice; agreed on review, question 5). govax's own
     operator commands stay the console's (Phase 146, Decision 8), so a
     headless system still has no one to give them.

8. **REQUEST** (A.3, A.8). New, so that REPLY/TO, /PENDING, and /ABORT
   have a requester at DCL level: `/TO` (CENTRAL by default) and
   `/REPLY`, the OPRNOTIF and OPREPLY messages, and the Ctrl/C dialogue.
   It makes an OPCOM request with a reply mailbox, as `$SNDOPR` does, and
   waits in the scheduler for the reply. Its messages, `/PENDING`'s
   second wait, and the Ctrl/C dialogue are A.11's.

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
   as now, when every unit is taken. Every form of SET LOGINS writes the
   INTSET message with the limit as it now is (A.11). Setting it without
   OPER is `%SYSTEM-F-NOOPER`. `$STATUS` is `%X107781BB`.

10. **SHOW TERMINAL** (requirement 5; A.7). From the device record, in
    tt143 H02's layout, with `/BRIEF` in the manual's. `Owner:` is the
    owning job's username; an idle unit has none. Speeds show 9600 for
    every terminal (govax's choice: its lines have no speed; the console's
    300 on the simh VAX is an oracle difference, as Phase 94's is). A
    terminal another user's job owns omits the speeds, fills, width,
    page, and parity (the manual). `/BRIEF` and an idle unit's display
    (`Owner: No Owner`, `Device_Type: Unknown`) are A.11's. A disk is
    IVDEVNAM, a device that doesn't exist NOSUCHDEV. `/PERMANENT` needs
    LOG_IO or PHY_IO and shows the permanent set (D.15).

11. **Ctrl/T** (requirement 6; A.5, A.9). The status line is tt143 E01's:
    `NODE::process hh:mm:ss image CPU=hh:mm:ss.cc PF=n IO=n MEM=n`: the
    process name, and the image's name in nine columns, left-justified
    and cut to nine, `  (DCL)  ` at DCL level (A.11). PF is the page faults, IO the direct and buffered I/O
    counts added, MEM the working set's pages in use (unconfirmed which
    count). It is a DCL-class broadcast to the terminal, so NOBROADCAST
    and SET BROADCAST=NODCL silence it (the User's Manual), and a line
    being typed is redisplayed after it. The process described is the
    one the terminal is attached to (`Terminal.Attached`); a subprocess
    shows it without its own SET CONTROL=T (A.11), so the setting is the
    terminal's for as long as a process attached to it has it on. It works at
    every driven terminal whose DCL has SET CONTROL=T, the multiuser
    console's included (`noteSessionControlT` no longer skips it). In
    single-user govax Ctrl/T does nothing (question 3): the console's
    prompt is readline's, and USERS-GUIDE.md says so.

12. **Notices as broadcasts** (requirement 7; A.4).

    - SUBMIT/NOTIFY's message: class QUEUE, to each terminal of the
      job's user (D.2's BRK$C_USERNAME), two bells, in A.11's bytes.
    - SPAWN/NOTIFY: added to the grammar and to LIB$SPAWN's
      `CLI$M_NOTIFY`; only with `/NOWAIT` and in an interactive process
      (the manual; `%DCL-W-NOTIFY` otherwise, A.11); class DCL; tt143
      G01's bytes, two bells.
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

15. **Permanent terminal characteristics** (question 8, agreed
    2026-12-06; A.11's T04). Each terminal's device record keeps two
    sets, as VMS's UCB does: the current one (DEVTYPE, DEVBUFSIZ,
    DEVDEPEND, DEVDEPEND2, as now) and a permanent one.

    - IO$_SETMODE and SET TERMINAL change the current set. IO$_SETCHAR
      and SET TERMINAL/PERMANENT (LOG_IO or PHY_IO) change the permanent
      set, and the current one with it (unconfirmed: the I/O User's
      Reference Manual's SET CHARACTERISTICS sets both).
    - IO$_SENSEMODE and SHOW TERMINAL read the current set;
      IO$_SENSECHAR and SHOW TERMINAL/PERMANENT the permanent one.
      `$GETDVI` reports the current set.
    - The permanent set starts as the terminal's characteristics when its
      record is made: a driven terminal's defaults (termchars.go's VT100,
      the line's size), an idle unit's record (usr144's D04). The simh
      console's permanent LA36 is its boot default, not govax's
      (an oracle difference).
    - When a session ends, its terminal's current set returns to the
      permanent one (VMS restores a terminal's characteristics at logout;
      unconfirmed for the console). A unit's next login starts from it.
    - The driver goes on reading the current set (refreshChars).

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

Raised by the probe (A.11), each a difference with VMS that the rule of
the review (question 2) would remove (answered 2026-12-06, "The review of
questions 7 and 8"):

7. **The operator log file.** VMS's OPCOM writes every message to
   `SYS$MANAGER:OPERATOR.LOG`, and REPLY/LOG closes it and starts a new
   version, with three OPCOM messages (A.11). Proposed: govax writes it
   too, on the system volume, and REPLY/LOG and /NOLOG act as VMS's do.
   It was out of scope in the survey. In, or left out (REPLY/LOG then
   only announcing)?
8. **Permanent terminal characteristics.** VMS keeps a terminal's
   permanent characteristics apart from its current ones (A.11's T04).
   govax has one set, and SET TERMINAL/PERMANENT changes it. Proposed:
   keep a permanent set in each terminal's device record, which SET
   TERMINAL/PERMANENT changes and SHOW TERMINAL/PERMANENT shows, and to
   which a terminal returns when its session ends. In this phase, or
   logged as a deviation for later?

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

## The review of questions 7 and 8 (2026-12-06)

7. **The operator log file**: govax keeps one (D.7).
8. **Permanent terminal characteristics**: in this phase (D.15).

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
   DEVIATIONS.md. (done 2026-12-06)
3. **The broadcast path and `$BRKTHRU`** (D.1–D.5): the targets, the
   IOSB's words, NOBROADCAST and the classes, the breakthrough write and
   the redisplay, SET BROADCAST and SHOW BROADCAST. (done 2026-12-06)
4. **REPLY's messages** (D.6). (done 2026-12-06)
5. **OPCOM per terminal, REPLY's operator qualifiers, and REQUEST** (D.7,
   D.8, D.13): the banner, the operator log file and REPLY/LOG and
   /NOLOG, the listener's events, the headless log. (done 2026-12-06)
6. **SET LOGINS/INTERACTIVE** (D.9). (done 2026-12-06)
7. **SHOW TERMINAL and permanent characteristics** (D.10, D.15): the two
   sets in the device record, IO$_SETCHAR and IO$_SENSECHAR, SET
   TERMINAL/PERMANENT, the return to the permanent set at a session's
   end, and SHOW TERMINAL with `/BRIEF` and `/PERMANENT`. (done 2026-12-06)
8. **Ctrl/T's status line** (D.11). (done 2026-12-06)
9. **Notices as broadcasts** (D.12): SUBMIT/NOTIFY, SPAWN/NOTIFY, the
   shutdown notice. (done 2026-12-06)
10. **The oracle**: tt143's E01, G01, G02, and H02 and the new probe's
    cases replayed on driven virtual lines (`internal/multitest`), each
    difference listed with its reason. (done 2026-12-07)
11. **Documents.** USERS-GUIDE.md (REPLY, REQUEST, SET BROADCAST, SHOW
    BROADCAST, SET LOGINS, SHOW TERMINAL, SPAWN/NOTIFY, Ctrl/T, the
    operator), HELP, VAX-VMS-INTERNALS.md (broadcasts and OPCOM), and
    DEVIATIONS.md. Each follows `docs/planning/STYLE-GUIDE.md`.
    (done 2026-12-07)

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
- SHOW TERMINAL/PERMANENT after SET TERMINAL/PERMANENT, across a logout and a new login at the same unit.
- SPAWN/NOWAIT/NOTIFY's notice arriving at a real terminal, mid-line and at an empty prompt.

## Out of scope

- MAIL and PHONE (Phase 141, Future work).
- The magnetic tape file system's requests and REPLY's tape qualifiers.
- Broadcast mailboxes (BRDCSTMBX) and `$BRKTHRU`'s screen formatting
  (D.4).
- SHOW USERS/PAGE (the review, question 6).
- Ctrl/T in single-user govax (the review, question 3).

## Where things stand

The phase is done (2026-12-07): every subtask, and the author has
answered every question. What follows from it:

- The author's hands-on checks ("Hands-on checks by the author"), with
  two added in subtask 11: SET TERMINAL/PERMANENT across logins, and
  SPAWN/NOWAIT/NOTIFY at a real terminal. None is yet reported.
  *(Folded into Phase 151's hands-on checks.)*
- The oracle's differences that are govax's own, open in DEVIATIONS.md:
  SET TERMINAL's ESC >, a line's end (LF before or CR LF after), and a
  subprocess's write held while its parent's line is typed (tt143's
  G01).
- The rules marked unconfirmed in DEVIATIONS.md's Phase 150 entry, for
  a probe with two logins (Phase 151's probe round, or a VMS that allows
  them). *(Phase 151's probe settled what one console could; the rest
  are in DEVIATIONS.md's Phase 151 list for several logins.)*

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
- **2026-12-06** — Subtask 2 done: the author ran the probe on the simh
  VAX (`testdata/opr150/vax/opr150.raw`), every case and the steps by
  hand. B12 waited because SYS$BATCH had not been started; the job ran
  once it was, and its log was TYPEd at the end, so nothing is lost.
  A.11 records the answers. The decisions changed by them: D.5 (a login
  resets the broadcast classes), D.6 (OPER for every REPLY broadcast;
  the notice is a broadcast; silence when nothing is reached), D.7
  (OPCOM's one status answer, "An illegal operator request was made",
  REPLY/STATUS unprivileged, the console's classes kept across a
  login), D.8, D.9, D.10, D.11 (the process name; a nine-column image
  field), D.12. Questions 7 and 8 added (the operator log file,
  permanent terminal characteristics). Found, for later, outside this
  phase: F$FAO's `!XL` of `$STATUS` printed the same value after every
  command on VMS, which suggests VMS's `$STATUS` is a string symbol
  where govax's is an INTEGER (unconfirmed; a probe of
  `F$TYPE($STATUS)` would settle it); and VMS's SET TERMINAL writes
  `ESC >` (keypad numeric) each time. Both go to DEVIATIONS.md in
  subtask 11. *(Settled in subtask 11: govax's `$STATUS` is a string
  symbol too, since Phase 50, and the value is VMS's F$FAO printing the
  string's address, DEVIATIONS.md's Phase 116 entry.)*
- **2026-12-06** — The author answered questions 7 and 8: govax keeps an
  operator log file, and permanent terminal characteristics are taken in
  this phase. D.7 gains the log, and D.15 is new; subtasks 5 and 7 carry
  them; the log leaves "Out of scope".
- **2026-12-06** — Subtask 3 done: the broadcast path
  (`corevms/broadcast.go`). `System.breakThrough` writes a message to one
  terminal as a driver write with breakthru, canCtrlO, and refresh, or an
  ordinary write at a terminal that isn't driven, after checking
  NOBROADCAST (the device record's TT$M_NOBRDCST) and the classes SET
  BROADCAST disabled, which are the Terminal's (`brkOff`), so each new
  session starts with all enabled. `$BRKTHRU` now finds its targets
  (`breakthroughTargets`): the caller's terminal, a named terminal (OPER
  for one another user's job owns; a terminal device with no line is an
  idle unit, counted as sent), each terminal of a user
  (`System.UserTerminals`), every interactive job's terminal
  (`interactiveTerminals`: the sessions', and process 1's when it isn't a
  multiuser job controller, which is single-user govax's console), and
  every terminal, the idle units counted in the fourth IOSB word.
  `BRK$M_NOREFRESH` is honored. `System.Broadcast` is the path govax's own
  senders will use. SET BROADCAST and SHOW BROADCAST
  (`dclcmd/broadcast.go`), in the probe's words, with NOTNEG for
  `(NOALL,...)` and READERR/NOTTERM without a terminal. In single-user
  govax `$BRKTHRU` writes to the console as before; its IOSB for
  BRK$C_ALLTERMS now counts a terminal device with no line as refusing
  the message (priv94 case 254 was already excused). Tests:
  `corevms/broadcast_test.go` (mid-line with and without refresh,
  refusals, targets), `multitest/broadcast_test.go` (SET and SHOW
  BROADCAST, a new login's classes, a broadcast mid-line on virtual
  lines), `dclcmd/broadcast_test.go`. The unconfirmed rules are in
  DEVIATIONS.md's Phase 150 entry.
- **2026-12-06** — Subtask 4 done: REPLY's messages
  (`corevms/reply.go`, `dclcmd/reply.go`, the REPLY verb in
  `console.dcl`). `/ALL` (every terminal with a line), `/USERNAME` with
  or without names, and `/TERMINAL` (an idle unit counts as notified),
  each a broadcast of class GENERAL, URGENT, or SHUTDOWN through
  `breakThrough`, under A.11's header, with A.11's bells; the notice to
  the sender is a GENERAL broadcast to its own terminal, and silence when
  nothing is reached. OPER is needed for every broadcast
  (`ruleReplyBroadcast`; `%OPCOM-F-NOOPER`). No qualifier is VALREQ.
  `/WAIT` and `/NODE` are accepted. HELP REPLY is new, and HELP SET
  BROADCAST and SHOW BROADCAST (subtask 3's) are written now, since every
  verb and qualifier must have help (`TestEveryVerbHasHelp`); subtask 11
  reviews them. The grammar's dialect has no CLD-style CONFLICT, so
  REPLY's exclusive qualifiers are govax's BADQUALIFIERCOMBO (in
  DEVIATIONS.md with the other unconfirmed rules). Test:
  `multitest/reply_test.go` (REPLY/USERNAME and /TERMINAL reaching other
  sessions, one mid-line, /ALL/URGENT/BELL, a class refused, NOOPER for a
  user's own terminal, the operator's notices).
- **2026-12-06** — Subtask 5 done: OPCOM per terminal
  (`corevms/opcom.go`). OPCOM keeps each operator terminal's classes:
  the console's, every class but REPLY and SOFTWARE at first and kept
  across logins, and each other terminal's from its REPLY/ENABLE to its
  session's end (`endOperator`, from `completeInteractive`). A message is
  sent (`opcomSend`) to every terminal enabled for one of its classes,
  as a broadcast of class OPCOM under VMS 7.1's banner with its BEL, and
  to the terminal an answer is for; with no console terminal (a headless
  system) the console's messages go to `System.ConsoleLog`, which
  `cmd/govax/headless.go` sets to its log. Every message is written to
  `SYS$MANAGER:OPERATOR.LOG` through process 1's rms session, the file
  opened, appended to, and closed each time; the first message after
  boot begins a new version. `$SNDOPR`'s functions now act on the
  terminal their buffer names, and answer as REPLY's do. REPLY's
  operator qualifiers (`corevms/opcomreply.go`; the grammar, the
  dispatcher, `dclcmd/reply.go`): /ENABLE and /DISABLE with their
  keywords, /TEMPORARY (accepted), /STATUS, /LOG and /NOLOG with A.11's
  three messages, /TO, /PENDING, and /ABORT; a refused one is OPCOM's
  "An illegal operator request was made" at the terminal
  (`ruleReplyOperator`, `ruleReplySecurity`); in a batch job they do
  nothing. REQUEST (`dclshell/dclrequest.go`), /TO and /REPLY: the
  message names the requester's terminal or process; /REPLY makes a
  numbered request and waits as SYNCHRONIZE does, showing OPRNOTIF and
  each OPREPLY in A.11's words, and a Ctrl/C there gives the
  `REQUEST - Message?` dialogue, Ctrl/Z cancelling. The SSH listener's
  break-in events (`sshline.Config.Alarm`) are posted to the machine
  (`System.PostSecurityAlarm`, `corevms/alarm.go`) and sent, when it
  next serves logins, as AUDIT$SERVER's SECURITY alarms; a headless
  system logs them as before, with no alarm. HELP REPLY gains the
  operator qualifiers, HELP REQUEST is new. The OPCOM banner tests in
  `internal/console` (`operator_test.go`, `priv94oracle_test.go`) follow
  the new banner. Tests: `corevms/operator_test.go` (the functions, the
  answers, the alarm), `sshline/breakin_test.go` (TestEvasionAlarms),
  `multitest/opcom_test.go` (an operator at a user's terminal, ALICE's
  illegal request, REQUEST/TO reaching the right terminals, the
  enablement ending with the session, REQUEST/REPLY answered by
  /PENDING and /TO, the Ctrl/C dialogue and Ctrl/Z, the operator log and
  REPLY/LOG and /NOLOG). The unconfirmed rules are in DEVIATIONS.md.
- **2026-12-06** — Subtask 6 done: SET LOGINS
  (`corevms/interactive.go`, `dclcmd/logins.go`). The interactive limit
  is apart from the units: `SetTerminalUnits` (vax.multiuser.maxusers)
  makes the units, and the limit is one more until SET
  LOGINS/INTERACTIVE=n sets it (`SetInteractiveLimit`, 0 or more), so a
  default system's IJOBLIM is 9. `InteractiveCount` counts every
  interactive job's master, the console's session (or single-user
  govax's process 1) among them; at the limit a login is EXQUOTA, at 0
  LOGDISABL, and an account with OPER authorized passes. Every form
  writes INTSET with the limit and the count, $STATUS %X107781BB;
  setting the limit without OPER is SYSTEM-F-NOOPER (`ruleSetLogins`).
  The grammar's `$integer` can't tell `/INTERACTIVE` from
  `/INTERACTIVE=0`, so the value is read as text. HELP SET LOGINS is
  new; HELP CONFIGURATION KEYS, USERS-GUIDE.md's refused logins, and
  VAX-VMS-INTERNALS.md's terminal units say how the limit counts. Tests:
  `multitest/limits_test.go` (TestSetLogins: the forms, NOOPER, $STATUS,
  IJOBLIM, LOGDISABL, EXQUOTA, OPER's exemption; IJOBLIM's defaults
  updated).
- **2026-12-06** — Subtask 7 done: SHOW TERMINAL and permanent
  characteristics. The device record keeps a second set, `Permanent`
  (`iodev.TerminalChars`), taken from the current one before that first
  changes (`corevms/termchars.go`'s `keepPermanent`). IO$_SETCHAR sets
  both sets, IO$_SENSECHAR reads the permanent one; SET
  TERMINAL/PERMANENT changes the qualifiers' characteristics in each set
  from its own values, so a session's type and size stay. A session's end
  returns its unit (and the console) to the permanent set; a login on a
  unit whose permanent set was changed starts from it, a VT100's type,
  display bits, and the line's size laid over it (`loginChars`), and
  otherwise from the driven defaults. SHOW TERMINAL (`dclcmd/
  showterminal.go`) shows the current or, with LOG_IO or PHY_IO,
  `/PERMANENT` set, in VMS 7.1's layout, `/BRIEF`'s twelve, `/OUTPUT`;
  another user's terminal without speeds or size; a disk IVDEVNAM, no
  device NOSUCHDEV. The single-user console's STARTUP.COM record gains a
  new driven terminal's DEVDEPEND and DEVDEPEND2, so that SHOW TERMINAL
  and F$GETDVI describe a VT100 of 24 lines rather than a record of
  zeros. Three TT2$ bits and TT$_VT300_SERIES are only in vmsdef's
  library symbols, which the command reads too. HELP SHOW TERMINAL is
  new, HELP SET TERMINAL/PERMANENT and VAX-VMS-INTERNALS.md say what the
  two sets are. Tests: `dclcmd/showterminal_test.go` (the formatter held
  character for character to the probe's T01, T02, T04 and tt143's H02;
  owners; type names), `corevms/qio_test.go` (SETMODE, SETCHAR,
  SENSECHAR, the session's end; the login's characteristics),
  `multitest/showterminal_test.go` (a unit's permanent set across two
  sessions, NOPRIV, another user's terminal, an idle unit, NLA0:).
  Subtask 6's commit also fixed `sshline`'s TestRunHostProgram, which
  hung under load: one read could bring both of its first two lines,
  and `readUntil` keeps nothing past what it waits for.
- **2026-12-06** — Subtask 8 done: Ctrl/T's status line
  (`corevms/ctrlt.go`). `offerInterrupts` shows it when the hook
  `TerminalStatus` is unset (a test's now): the process the terminal is
  attached to, in the probe's layout, `NODE::name hh:mm:ss image
  CPU=hh:mm:ss.cc PF= IO= MEM=`, the image column the file name in nine
  columns or `  (DCL)  `, MEM the resident pages SHOW SYSTEM counts. It
  is a DCL-class breakthrough write with refresh, refused at NOBROADCAST
  or NODCL, and a new `writeOpts.ownRow` puts it on a row of its own when
  no line is being typed (a new line if the cursor is mid-row, a carriage
  return if not), so its bytes are the probe's C01, C02, and C04's.
  `noteSessionControlT` no longer skips the multiuser console, and is
  asked again when the terminal comes back from a subprocess (SPAWN's
  return, ATTACH). HELP KEYS gains Ctrl/T, HELP SET CONTROL and
  USERS-GUIDE.md's control keys say what it does (a new "Ctrl/T"
  section). Tests: `corevms/ctrlt_test.go` (the image and CPU columns),
  `multitest/ctrlt_test.go` (mid-line, during WAIT, in a subprocess
  before its own SET CONTROL=T, NODCL and NOBROADCAST, another user's
  terminal without SET CONTROL=T, the console). The probe's `W "..."`
  lines were ABVERB in the test, which typed WRITE SYS$OUTPUT instead,
  and a difference was logged; wrongly, since the probe's set-up
  procedure defines `W :== WRITE SYS$OUTPUT` (corrected in subtask 10).
  `multitest`'s
  TestShowSystemSessions, which failed once under the full suite's load,
  expected the null process to get all of a 0.3-second WAIT; DCL's own
  instructions as the wait begins are SYSTEM's, and a host stall
  stretches them, so it now allows 10 ms.
- **2026-12-06** — Subtask 9 done: the notices are broadcasts. A new
  `System.notice` (`corevms/broadcast.go`) is a breakthrough write of a
  class on a row of its own (`writeOpts.ownRow`), the typed line written
  again after it; Ctrl/T's line uses it too. SUBMIT/NOTIFY's message
  (`batch.go`'s `notifyJob`) goes to `UserTerminals(user)` as class
  QUEUE in the probe's N01 bytes, `\r\n` and two bells before it. SPAWN
  gains `/NOTIFY` (grammar, `SpawnOptions.Notify`, CLI$M_NOTIFY);
  without `/NOWAIT`, or in a batch job, DCL refuses it with
  `%DCL-W-NOTIFY` (CLI$_NOTIFY's text, N06). LIB$SPAWN keeps CLI$M_NOTIFY
  with CLI$M_NOWAIT, and `completeSpawn` sends "Subprocess NAME has
  completed" with two bells to the spawner's terminal, class DCL
  (tt143's G02). The shutdown notice (`NotifySessions`) is a SHUTDOWN
  broadcast. Single-user govax's console gets them as before. HELP SPAWN
  /NOTIFY is new, HELP SUBMIT /NOTIFY and USERS-GUIDE.md's SPAWN and
  SUBMIT say what the notices look like and which class silences them.
  Tests: `multitest/spawnnotify_test.go` (the bytes at an empty prompt,
  DCL-W-NOTIFY, NODCL), `multitest/notify_test.go` (the bytes, and a
  NOQUEUE terminal of the same user not told).
- **2026-12-07** — Subtask 10 done: the oracle.
  `multitest/opr150oracle_test.go` types the opr150 probe's script, and
  tt143's E01, G01, G02, and H02, at a multiuser govax's console as the
  probe's driver typed them (SYSTEM's home on the scratch volume, the
  procedures and SPIN built there, SYS$BATCH started, 63 units for VMS's
  interactive limit of 64), and holds what govax sends from each SEND to
  the next to VMS's bytes, both brought to one convention (no NULs or
  carriage returns, the node, times, Ctrl/T's counts, the jobs'
  accounting, the STATUS lines masked). A SEND is typed with
  `Line.KeysWhen` (new: keys as they are, chosen when typed) once the
  machine is idle and its WAITs have seen their text; a SLEEP waits only
  while a host wait is pending, since the system loop moves the clock to
  the next timer at once. `oracleDifferences` lists the 16 pieces that
  differ, each with its reason; B12's job log, which the author TYPEd by
  hand, is held to the replay's. The replay found, and the subtask fixed:
  the multiuser console's Ctrl/C and Ctrl/Y went down process 1's path,
  so REQUEST's Ctrl/C dialogue never came (`isConsoleTerminal` is false
  once process 1 is the job controller); OPCOM's messages and REPLY's
  started with a blank row and ended without one, where VMS's start on a
  row of their own and end with a blank row, and REPLY's notice to the
  sender had a blank row before it (all now `System.notice`'s); OPCOM's
  answers to a requester and to the operator end with a blank row;
  REQUEST's failure after /ABORT showed a bare "%" in a batch log (now
  inhibited, as VMS showed nothing); and SET TERMINAL/DEVICE_TYPE set the
  type alone, where VMS 7.1 sets the VT100 series' default
  characteristics (the DCL Dictionary's list: No Hostsync, No Eightbit,
  ANSI_CRT, Advanced_video, DEC_CRT, 80 by 24, and the rest; tt143's
  H02 now matches). Three differences are govax's own and open in
  DEVIATIONS.md: SET TERMINAL's ESC >, a line's end, and the order of a
  write held during a read (tt143's G01). The rest are the run's: the
  queue stopped at B12, SYNCHRONIZE's timing (O08, O09), no operator log
  volume (O12), no DUA0 (T03), the simh console's permanent LA36 (T04),
  and a type-ahead (C04). Subtask 8's DEVIATIONS bullet saying `W` was
  ABVERB is withdrawn: the probe's set-up procedure defines `W :== WRITE
  SYS$OUTPUT`, and the replay types `W` as the probe did.
- **2026-12-07** — Subtask 11 done: the documents. USERS-GUIDE.md gains
  "Messages between the operator and users" in the multiuser chapter
  (broadcasts and their classes, a message arriving mid-line, operator
  terminals and REQUEST, the operator log, getting ready for a
  shutdown), a paragraph on the commands that need OPER rather than the
  console, OPCOM's line in a headless system's log, the break-in
  events as security alarms, and, in 6.6, SET LOGINS, SHOW TERMINAL,
  SET BROADCAST and SHOW BROADCAST, REPLY, and REQUEST, with SET
  TERMINAL's /NOBROADCAST and permanent set. Every example is govax's
  output, taken from scenarios on driven virtual lines and a
  single-user run. HELP REPLY, REQUEST, SET BROADCAST, SET LOGINS, SHOW
  BROADCAST, and SHOW TERMINAL, written in subtasks 3 to 7, were checked
  against the code and needed no change. VAX-VMS-INTERNALS.md gains
  7.20, "Broadcasts and the operator" (`$BRKTHRU`'s modifiers and the
  driven terminal, targets and the IOSB, refusals, govax's notices and
  their classes, OPCOM as Go code with its state, requests, the
  interactive limit), the old 7.20 and 7.21 renumbered, a "No OPCOM
  process" item among what isn't VMS's, and two older sentences
  corrected (OPCOM writes to every operator terminal; break-in events
  are security alarms). The `$STATUS` finding of 2026-12-06 is not a new
  deviation: govax's `$STATUS` has been a string symbol since Phase 50,
  and the repeated value is VMS's F$FAO printing the string's address,
  which DEVIATIONS.md's Phase 116 entry records (a sentence added
  there). The ESC > bullet was added in subtask 10. PLAN.md has the
  phase's summary, and Phase 141's table marks its row 16 resolved. Two
  hands-on checks are added for the author: SET TERMINAL/PERMANENT
  across logins and SPAWN/NOWAIT/NOTIFY.
