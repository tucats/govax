# Phase 190: RMS's $GET of a terminal, every option

## Goal

A program's `$GET` of a terminal does what VMS's RMS does with every
field of the RAB that a terminal read reads. Phase 189 gave DCL's READ
its /TIME_OUT; its follow-up was the same limit through the RAB
(RAB$V_TMO, RAB$B_TMO). Looking at it showed the rest of the terminal
`$GET` incomplete, and the author asked that gaps found be finished in
the phase (2026-12-17): "let's aspire to make things complete when we
discover gaps."

## Survey

**What the RMS Reference Manual (OpenVMS 7.3-1) says.**

- RAB$B_TMO (7.24): 0 to 255 seconds, used only with RAB$V_TMO. "For a
  Get service using a terminal device, this value specifies the number
  of seconds to wait between the characters being typed. If you specify
  0 along with RAB$V_TMO, the current contents of the type-ahead buffer
  are returned." RMS$_TMO when it runs out.
- RAB$L_ROP's terminal options (7.19) "map directly into equivalent
  modifiers to the QIO function code": RAB$V_CCO (cancel Ctrl/O),
  RAB$V_CVT (upper case), RAB$V_ETO (a XABTRM's item list describes the
  read, and "all other RAB$L_ROP options specific to terminal devices
  are ignored (including the RAB$V_TMO option)"), RAB$V_PMT (the
  prompt), RAB$V_PTA (purge the type-ahead), RAB$V_RNE (no echo),
  RAB$V_RNF (no filter: Ctrl/U, Ctrl/R, and DELETE passed to the
  program), RAB$V_TMO.
- $GET, terminal input: Ctrl/Z is end of file (RMS$_EOF); "RMS takes the
  data you enter before the Ctrl/Z but the next Get service returns a
  single end-of-file error". Escape sequences, with the terminal's
  escape recognition on, "are returned in the record buffer. The record
  size (RAB$W_RSZ) is the offset within the buffer (RAB$L_RBF) to the
  beginning of the escape sequence. The high-order word of the status
  value field (RAB$W_STV2) contains the length of the escape sequence";
  RMS$_PES, a partial escape sequence, leaves the rest for the next
  read.
- RAB$L_STV: "For record-oriented devices such as terminals and
  mailboxes, the second longword of the I/O status block is returned in
  the RAB$L_STV field, whenever the completion status (RAB$L_STS) is a
  success code" (for a terminal read: the terminator character, and in
  the high word the terminator's size). "The record size field
  (RAB$W_RSZ) always reports the amount of data returned, regardless of
  the completion status."

**What govax did.** `rms/terminal.go`'s `terminalRecord` read RAB$V_PMT
alone; a record was read as bytes (a driven terminal's line flattened
into the text and a newline, `lineBytes`), so the terminator was lost:
RAB$L_STV was always 0, an escape sequence was a line end, and none of
CVT, RNE, RNF, PTA, CCO, TMO, or ETO did anything. The terminal driver
had every modifier a `$QIO` read can ask for (`readSpec`), but no
item-list read (`IO$M_EXTEND`), and govax has no `$TRMDEF`: its values
must come from real VMS's output (the clean-room rules).

## Decisions

1. **A driven terminal's `$GET` is a record read.** RMS's `$GET` of a
   driven terminal reads as VMS's RMS does, one terminal read with the
   RAB's options as its modifiers, and gets back the line and its
   terminator (`rms.TerminalRecord`), as a `$QIO` read does; its
   prompt and echo keep a line read's layout (Phase 177's). A terminal
   the host edits keeps the byte path (its terminator is a carriage
   return).
2. **RAB$V_TMO** is Phase 189's timed line read (`readSpec.timed`):
   RMS$_TMO, the record what was typed (RAB$W_RSZ its length).
3. **RAB$L_STV** is the read's IOSB's second longword on success: the
   terminator, its size in the high word.
4. The probe, `testdata/get190`, asks VMS 7.1 the rest; its program
   `TRMVAL` prints `$TRMDEF`'s values, for govax's `$TRMDEF` and the
   item-list reads of a second round.

## Subtasks

1. The probe, `testdata/get190` (README.md, `get190.probe`,
   `get190.script`, `GT190.COM`, `GT190.MAR`, `TRMVAL.MAR`), checked
   by a run at govax (TRMVAL's case fails there until govax has
   `$TRMDEF`). (done 2026-12-17)
2. RAB$V_TMO in `rms/terminal.go` and corevms's hooks. (done
   2026-12-17)
3. The record read: a driven terminal's `$GET` with its terminator,
   RAB$L_STV, escape sequences in the buffer (RSZ, STV2, RMS$_PES),
   Ctrl/Z, and the options CVT, RNE, RNF, PTA, CCO.
4. The probe run on VMS 7.1 on the author's simh VAX; its answers
   folded in; an oracle (`TestGet190Oracle`).
5. `$TRMDEF` from VMS's values (`starlet.mar`, `vmsdef`); item-list
   reads, `$QIO`'s `IO$_READVBLK!IO$M_EXTEND` and RMS's RAB$V_ETO with
   a XABTRM, read-verify mode included; a second probe round for them.
6. The documents and the close-out.

## Progress log

**2026-12-17 — planned; subtasks 1 and 2.** Subtask 2's code was
written first, then the survey that widened the phase. RAB$V_TMO: a
terminal `$GET` reads RAB$B_TMO when RAB$V_TMO is set and asks
`AwaitTerminal` for a timed read (`rms.TerminalRead`'s `Timed` and
`TimeLimit`; corevms's `AwaitTerminal` gives the read Phase 189's
`readSpec.timed` and `limit`); when the read goes ahead,
`ExpireTerminal` (corevms's `expireTerminalRead`) ends one whose time
ran out, and the `$GET` returns RMS$_TMO with what was typed as its
record, RAB$W_RSZ its length (`getTerminal` stores it as it stores a
RMS$_TNS record). Tests: rms's `TestSysGet_timedOut`,
`TestSysGet_timedInTime`, `TestSysGet_tmoWithoutBit` (stand-in hooks);
corevms's `TestTimedGet_driven` and `TestTimedGet_inTime`.

The probe, `testdata/get190`: GT190 makes one `$GET` of TT: (two with
the option 2) with the options its command line's letters ask for and
writes its STS, RSZ, STV, time, and buffer; TRMVAL writes `$TRMDEF`'s
values for the names the I/O manual's item-list section gives. Run at
govax with a scratch HOME: 29 cases, all run; S01 fails to assemble, as
expected (no `$TRMDEF`). govax's answers before subtask 3: TMO as
designed (G01 300 hundredths, G02 RSZ 2 and AB, G06 at once), STV
always 0, CVT, RNF, and PTA doing nothing, Ctrl/G not a terminator,
PF1 a line end.

## Where things stand

Waiting for the probe's run on VMS (subtask 4); subtask 3 next.
