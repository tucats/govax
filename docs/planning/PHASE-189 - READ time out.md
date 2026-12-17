# Phase 189 — READ/TIME_OUT

## Goal

The author's request (2026-12-16): DCL's READ parsed `/TIME_OUT` and
ignored it, a read of the terminal waiting however long it took. READ
is to carry it out as VMS's DCL does, following the DCL Dictionary,
with the simh VAX available for a probe.

## The survey (2026-12-16)

**The manual.** The DCL Dictionary's READ: "/TIME_OUT=n, /NOTIME_OUT
(default). Specifies the number of seconds after which the READ command
is terminated if no input is received. If you enter the /TIME_OUT
qualifier, you must specify a value from 0 to 255. If you enter both
the /ERROR=label and /TIME_OUT qualifiers, and the time limit expires,
the error branch is taken." It says nothing of the status, the message,
the symbol, what was typed, whether "no input" is the whole read or the
time between keys, or what 0 does.

**How VMS does it** (from the manuals, not the probe). DCL's READ is an
RMS `$GET`; RMS's RAB$V_TMO and RAB$B_TMO (0 to 255 seconds) put a time
limit on a terminal read as `IO$M_TIMED` does, and RMS$_TMO, "timeout
period expired" (%X000181B0, a warning), is RMS's status for a time
run out (the File Applications guide, 7.2.3.2, for record locks). The
I/O User's Reference Manual's table 5.6 (Phase 143's survey) makes
`IO$M_TIMED`'s p3 "the maximum time (seconds) that can elapse between
characters", the timer starting with the prompt, the characters
received returned with SS$_TIMEOUT; a 0 reads the type-ahead only.

**govax before.** console.dcl's READ had `time_out /type=$integer`, so a
bare `/TIME_OUT` was already CLI$_VALREQ, and dclshell's READ didn't
look at it. Phase 143 gave `$QIO` reads `IO$M_TIMED` (`terminalRead`'s
`limit` and `deadline`, `expire`, `nextTerminalDeadline` among the
scheduler's timers, a timed read a wait for the host's time), but a
process's own line read, the kind DCL makes (`readTerminalInput`, the
terminal's synchronous read), had no limit. RMS's `$GET` of a
terminal doesn't look at RAB$V_TMO (only a record lock's wait does).

## Decisions

Made before VMS's answers and checked against them (subtask 4): each
names the probe's case; VMS confirmed 1 to 5, 7, and 8, and changed 6;
9 and 10 are its answers.

1. **A line read with a time limit** (`corevms.TerminalReadOptions`'s
   `Timed` and `TimeLimit`). The terminal's synchronous read carries
   `limit` and `timed` as a `$QIO` read carries its limit; its time
   starts with its prompt (`promptHead`) and again at each key that
   reaches the editor, an editing key too (`serviceDriven`, as for a
   `$QIO` read: T06, T17). When it runs out the reader ends it
   (`expireTerminalRead`): the editor's line as far as it was typed,
   and `ErrReadTimeout`. On a terminal the host edits the limit is the
   whole read's, as a `$QIO` read's is there; with the scheduler off
   there is none.
2. **The time between keys** (T06), as IO$M_TIMED's.
3. **The status** (T01–T04): RMS$_TMO, `%RMS-W-TMO, timeout period
   expired`, as READ's other RMS failures are shown. A warning, so a
   procedure's default ON ERROR action isn't taken (T02); /ERROR's label
   is (T03); /END_OF_FILE's isn't (T04).
4. **The symbol** (T05): left as it was, as for any READ that fails;
   what was typed is dropped.
5. **/TIME_OUT=0** (T08–T10): the type-ahead only. A whole line typed
   ahead is read; part of one, or nothing, times out at once.
6. **The values** (T12): a $NUMBER (`%X10` is 16), 0 to 255; another
   number is CLI$_INVRANGE with the number (`\256\`, `\-1\`), a value
   that isn't one CLI$_NUMBER (`\ABC\`), none CLI$_VALREQ; /NOTIME_OUT
   is no limit. (Before VMS's answer: an $INTEGER, CLI$_IVVALU and
   BADINTEGER.)
7. **Not the terminal** (T13, T14): a file OPEN opened, and a
   procedure's data lines, are read with no limit, the qualifier
   accepted.
8. **Where it applies.** Process 1's DCL at a driven console
   (`Interpreter.readTerminalTimed`, through `readDrivenWith`) and a
   session's or subprocess's DCL (`subprocessCLI.readTerminalTimed`).
   A console the host reads for DCL, not driven (none but some tests'),
   has no limit.
9. **READ's prompt** (every case's `T> `, T12's `V> `, with or without
   /TIME_OUT): written as it is, with no carriage return before it
   (PromptPlain), where govax wrote a line read's after one.
10. **The row a timed out read leaves** (T01, T05, T08, T16): ended with
    CR LF (`expireLine`), and what comes next starts with no carriage
    return of its own, a record (`ABC\r\nERROR LABEL`) or DCL's prompt
    (`Data:\t\r\n\x00$ `, the cursor `bare`), where after a line Return
    ended the next record starts with one (T07). A read that doesn't
    echo ends the row too (unconfirmed). A timed `$QIO` read's end is
    unchanged (Phase 143's, unconfirmed).

## Subtasks

1. The probe, `testdata/read189` (README.md, `read189.probe`,
   `read189.script`, `RTMO.COM`), checked by a run at govax through the
   built-in govax connection. (done 2026-12-16)
2. The timed line read in corevms (`export.go`, `terminal.go`,
   `driven.go`; `timedread_test.go`'s `TestTimedLineRead_*`) and
   READ/TIME_OUT in dclshell (`dclfile.go`, `subcli.go`), with the
   decisions above. (done 2026-12-16)
3. The probe run on VMS 7.1 on the author's simh VAX: `govax probe
   --connection simh testdata/read189`, its capture
   `vax/read189.capture`. (done 2026-12-16)
4. The answers folded in; an oracle replaying the capture at govax
   (`TestRead189Oracle`, the timings held to a tolerance); HELP READ,
   USERS-GUIDE.md's READ, DEVIATIONS.md's READ entry; the close-out.
   (done 2026-12-16)

## Progress log

**2026-12-16.** Planned; subtasks 1 and 2. The probe asks VMS 7.1 the
open questions, 18 cases at OPA0: as SYSTEM, most through `RTMO.COM`,
which times one READ with F$TIME in hundredths of a second (ELAPSED).
Run at govax (`govax probe --connection govax`, a scratch HOME), every
case runs; govax's answers: T01 `%RMS-W-TMO, timeout period expired`,
$STATUS %X000181B0, X unchanged; T02 the procedure goes on; T06 the
time between keys (ELAPSED 1405, 5 seconds after C); T08 to T10 the
type-ahead at once (ELAPSED 0); T11 ELAPSED 101 and 100; T12 256, 1000,
and -1 IVVALU, a bare /TIME_OUT VALREQ, ABC and %X10 BADINTEGER; T17
Ctrl/U starting the time again (ELAPSED 709). Two things for VMS to
settle beyond the decisions: where the next output goes after a timed
out read (govax writes `%RMS-W-TMO` and the procedure's next line on
the prompt's row, after what was typed), and what /ERROR's label does
at DCL's prompt (T16: govax leaves CLI$_USGOTO, %X10038148, with no
message, as for any branch at the terminal).

**2026-12-16 — the web terminal's answerback.** At the author's
request, while the probe ran: a READ/TIME_OUT after ENQ can read a
terminal's answerback, but the web terminal's answerback was printable
ASCII only, so it couldn't end the READ with a Return. The VT100 User
Guide's "Setting the Answerback Message" allows "up to 20 characters,
including space and control characters". The settings now keep the
answerback in terminal scripts' notation (`GOVAX<CR>`), and
`answerbackBytes` (static/settings.js) sends its bytes: a control
character's ASCII name, SP, LT, DEL, `<^X>`, or `<xHH>` below 80, in
either case, one byte each; any other `<` is itself, so the field never
refuses what is typed; at most 20 bytes are sent. The field takes up to
100 characters, with a placeholder and a title saying how. Tests:
jstest/settings.test.js, and TestBrowserFrame's answerback `ANS 1<CR>`
answering ENQ with a carriage return. USERS-GUIDE.md's settings, and
DEVIATIONS.md's web terminal entry marked resolved.

**2026-12-16 — subtasks 3 and 4, the phase done.** The author ran the
probe on the simh VAX: 18 cases, 0 failures (README.md, "The run").
VMS confirmed the status and message, the ON action, the labels, the
symbol, the time between keys (T06 13.43 seconds, T17 6.48 after
Ctrl/U), /TIME_OUT=0, and the files and data lines. What it changed:
the qualifier is a $NUMBER refused with INVRANGE (Decision 6; console.dcl's
`/type=$number`, `readTimeOut`); READ's prompt is written as it is
(Decision 9; `readTerminalRecord`, `readTerminalTimed`); a timed out
read's row is ended with CR LF and the cursor left `bare` (Decision 10;
`expireLine`). VMS's limits run on a once-a-second timer, so its reads
ended up to a second early (1 second: 0.43 and 0.69). RTMO.COM's
STATUS line printed a string's address at VMS (DEVIATIONS.md's Phase
116 F$FAO entry). multitest's `TestRead189Oracle` runs the probe at
govax (a 5-minute budget; it takes about 1¾) and holds every case to
VMS's bytes but S00, the STATUS lines, and ELAPSED, held within 1.5
seconds. DEVIATIONS.md's READ bullet marked resolved, and its F$FAO
entry given this probe.

## Where things stand

Done. Unconfirmed: a no-echo read's timeout ending its row; a timed
`$QIO` read's end. Follow-up: RMS's `$GET` of a terminal with
RAB$V_TMO, a program's READ/TIME_OUT, the same limit through the RAB.
