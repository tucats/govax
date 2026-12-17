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
5. **The record's storage, by VMS's answers.** A single-character
   terminator isn't stored in the user's buffer (G03: RSZ 3 for ABC and
   Return); an escape sequence is, after the data, RAB$W_RSZ the data's
   length and RAB$W_STV2 the sequence's (G22). RMS reads into a buffer of
   its own and copies: a record longer than RAB$W_USZ, its terminator
   counted when it's an escape sequence, is `RMS$_RTB` with RAB$L_STV
   the whole length and RAB$W_RSZ the USZ bytes kept, the rest lost (G15,
   G23: STV 7 for a 5-byte buffer; the next `$GET` reads afresh). One
   that fills RMS's own buffer is `RMS$_TNS` (FOR81T's 250 characters
   into 133, Phase 81). RMS's buffer is the larger of RAB$W_USZ and the
   terminal's width (unconfirmed: nothing showed its size).
6. **Ctrl/Z.** Alone, `RMS$_EOF`, RSZ 0, STV 0 (G13); after text, the
   record ends normally with STV %X0001001A and the next `$GET` is
   `RMS$_EOF` at once, nothing written, no prompt (G14).
7. **An escape sequence that isn't an editing key** is dropped by a line
   editor's read unless the read asked for escape sequences
   (`IO$M_ESCAPE`, SET TERMINAL/ESCAPE) or is DCL's (G21: PF1 at a
   /LINE_EDITING terminal didn't end the record; G22 with /ESCAPE did,
   STV %X0003001B). This is `ttline`'s rule for every read, a `$QIO`'s
   included.
8. **The layout.** A record read's prompt starts at the left margin with
   no carriage return of its own, even where one is owed (G10). A record
   read that leaves its row open (an escape sequence, RNE, RNF's Ctrl/U)
   owes the next formatted write a CR LF (`cursorState.crlfOwed`). A
   timed read that runs out at the left margin owes a CR (`crOwed`, G08);
   elsewhere it echoes CR LF. A notice (Interrupt, Output off) starts
   with CR LF away from the margin, with the owed CR at it, or with
   nothing; it ends with CR LF and owes a blank row (`blankOwed`), paid
   by the next formatted write or a prompt that isn't a record read's
   (G26, mu151's T08 and D04). The rule also made edt169c C05's picture
   7 match VMS.
9. **RAB$V_CCO** cancels Ctrl/O, which every read does already: G26 and
   G27 showed the prompt written with and without it. RAB$V_RNF passes
   Ctrl/U, Ctrl/R, and DELETE to the read, where the default terminators
   end the record with them (G18: Ctrl/U, STV %X00010015; Ctrl/R and
   DELETE unconfirmed). A bad escape sequence is `RMS$_RER` with
   SS$_BADESCAPE in RAB$L_STV (unconfirmed: G24's ESC X was a whole
   sequence on VMS).

## Subtasks

1. The probe, `testdata/get190` (README.md, `get190.probe`,
   `get190.script`, `GT190.COM`, `GT190.MAR`, `TRMVAL.MAR`), checked
   by a run at govax (TRMVAL's case fails there until govax has
   `$TRMDEF`). (done 2026-12-17)
2. RAB$V_TMO in `rms/terminal.go` and corevms's hooks. (done
   2026-12-17)
3. The record read: a driven terminal's `$GET` with its terminator,
   RAB$L_STV, escape sequences in the buffer (RSZ, STV2, RMS$_PES),
   Ctrl/Z, and the options CVT, RNE, RNF, PTA, CCO. (done 2026-12-17)
4. The probe run on VMS 7.1 on the author's simh VAX; its answers
   folded in; an oracle (`TestGet190Oracle`). (done 2026-12-17)
5. `$TRMDEF` from VMS's values: `testdata/get190/defined.txt`,
   govax's macro library's `$TRMDEF`, `vmsdef.ProbedDefinitions` for
   FORTRAN, PL/I, and LINK. (done 2026-12-17)
6. Item-list reads: `$QIO`'s `IO$_READVBLK!IO$M_EXTEND`, its items in the
   default edit mode (MODIFIERS, PROMPT, TERM, TIMEOUT, INISTRNG,
   INIOFFSET, ESCTRMOVR, EDITMODE), and its IOSB. (done 2026-12-17)
7. RMS's RAB$V_ETO with a XABTRM. (done 2026-12-17)
8. Read-verify mode (TRM$K_EM_RDVERIFY): the picture, initial, and
   fill strings, justification, AUTO_TAB, the arrows, TOGGLE. (done
   2026-12-17)
9. A second probe round for subtasks 6 to 8, run on VMS 7.1; its
   answers folded in. (done 2026-12-17)
10. The documents and the close-out. (done 2026-12-17)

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

**2026-12-17 — subtasks 3 and 4.** The author ran the probe on VMS 7.1
(`govax probe --connection simh testdata/get190`, no failures); the
capture is `testdata/get190/vax/get190.capture`. Its answers are
Decisions 5 to 9.

The record read: `rms.Context.ReadTerminal` (corevms's
`Environment.ReadTerminalRecord`, `corevms/recordread.go`) reads one
record at a driven terminal, as a `$QIO` read queues (`readSpec.record`):
the line, its terminator, and a status (`rms.TerminalRecord`: ended, end
of file, timed out, full, bad or partial escape). A terminal the host
edits keeps the byte path (`terminalBytes`), its terminator a carriage
return. `rms/termrecord.go`'s `storeTerminalRecord` stores it by
Decision 5 and sets RAB$L_STV; `getTerminal` reads into
`terminalBuffer(usz)`, the larger of USZ and `Context.TerminalWidth`.
The driver (`driven.go`): a record read's Ctrl/Z after text sets
`eofNext`, and the next record read ends at once; its prompt at the
margin is written bare; `endTimedRow` is a timed read's end (Decision 8);
`notice` and `outq.go`'s `format` carry the owed CR, CR LF, and blank
row. `ttline`'s editor drops a sequence that isn't an editing key
(Decision 7).

Tests: rms's `TestTerminalRecord_options` and
`TestTerminalRecord_store` (stand-in hooks, ten storage cases); corevms's
`TestRecordRead_terminator`, `_options`, `_ctrlZ`, `_notDriven`, and
`TestDriven_qioDropsSequence`; ttline's terminator cases; and
multitest's `TestGet190Oracle`, which runs the probe at govax and holds
it to VMS's capture: every case matches but S01 (TRMVAL, subtask 5).
Its masks: GT190's T= (the time) within 1.5 seconds, and SHOW
TERMINAL's body (VMS's simh console has 300 baud and no host sync). GT190
waits on `$SETIMR`, so the oracle runs with the hardware clock.
Changes the oracle found elsewhere: corevms's `TestDriven_qio` (PF1
needs ESCAPE), `TestDriven_interruptAtMargin` and `TestOutput_ctrlO`
(the notices' starts), and `TestEDT169Oracle`'s list (edt169c C05's
picture 7 now matches; DEVIATIONS.md's Phase 172 entry marked).

**2026-12-17 — subtask 5.** The old subtask 5 (`$TRMDEF`, item-list
reads, RAB$V_ETO, read verify, a probe round) is split into subtasks 5
to 9. `$TRMDEF`: S01's 39 names and values are
`testdata/get190/defined.txt`, the list `internal/bootdata/mkdefs`
makes govax's `$TRMDEF` macro from, as earlier probes' lists made
theirs. They are VMS's names, which neither VMS's definition files that
`vmsdef`'s generated tables come from nor an earlier probe held, so
`vmsdef` keeps them in a table of their own, `ProbedDefinitions`
(`probeddefs.go`), apart from govax's own names (`GovaxDefinitions`):
`DefinitionValues` merges it, so FORTRAN's `INCLUDE '($TRMDEF)'` and
PL/I's `%INCLUDE $TRMDEF;` declare them (`$TRMDEF` in
`DefinitionFamilies`), and LINK's `GovaxSymbols` resolves them.
`TestTRMDEFValues` holds the table to the list. Only the names TRMVAL
printed are defined: the `TRM$V_TM_` bit numbers and any `TRM$S_` or
`TRM$_` code the manual doesn't name are not (unconfirmed). S01 now
matches VMS, so `TestGet190Oracle` has no case pending.

**2026-12-17 — subtask 6.** The I/O User's Reference Manual's 5.3.1.3
(VSI's edition, the PDF in the manuals folder) has the read: p1 and p2
the buffer, p3 an access mode, p5 and p6 the item list, 12-byte items
(a length word, the code word, the value or address, a longword of 0,
as its example's ITEM macro writes them), no repeated code, and no
modifier but IO$M_EXTEND. Its Figure 5.15 has the IOSB: the status, the
offset to the terminator, the terminator's character, a reserved byte
(read-verify's status bits), the terminator's length, and the cursor's
position from the line's end, each a byte.

The driver's reads are one description now, `qioRead` (`ttdriver.go`):
`qioRead` (the method) makes it from a request's arguments and
modifiers, `itemListRead` (`ttitemlist.go`) from its items, and
`terminalRead` carries either out, on a driven terminal through the
editor (`drivenQIORead`, the description's fields copied into its
`readSpec`) and on one the host edits through `readQIOLine`. The items:
TRM$_MODIFIERS's bits are the IO$M_ modifiers of the same names, and
NOEDIT and NORECALL turn the read's line editing and its recall off
(`readSpec.noEdit`, `noRecall`); TRM$_TERM is a terminator mask as p4's
quadword is, its length word the mask's size (`terminatorMask`, shared
with p4's); TRM$_TIMEOUT times the read; TRM$_INISTRNG starts the line,
echoed from TRM$_INIOFFSET (ttline's `Params.EchoFrom`); TRM$_ESCTRMOVR
takes bytes from the data's share of the buffer for an escape sequence
that ends the read (ttline's `Params.EscapeRoom`); the IOSB's last byte
is `len(Line) - Cursor` (ttline's new `Result.Cursor`). At a terminal
the host edits the initial text is the data's start, written after the
prompt from its offset on.

Decided, unconfirmed (the second probe round asks): SS$_BADPARAM, from
$QIO, for a list that isn't whole items, a repeated or unknown code, an
unknown modifier bit, a length where the manual wants 0, a modifier
beside IO$M_EXTEND, an edit mode that isn't 0 or 1, and ESCTRMOVR
larger than the buffer; INIOFFSET past the text is its end; the
initial text is cut to the buffer; "from EOL" is from the end of the
line typed, not of the buffer. Read-verify mode is refused with
SS$_BADPARAM until subtask 8, and its items are read but unused.

Tests: ttline's `TestInitialEchoFrom`, `TestEscapeRoom`,
`TestResultCursor`; corevms's `TestItemListRead_modifiers` (the
manual's example list: CVTLOW, a prompt, Return and $ as terminators),
`_initial`, `_escapeRoom`, `_timeoutAndRecall` (TIMEOUT 0, NORECALL,
NOEDIT), `_badParam`, and `_host`.

**2026-12-17 — subtask 7.** RAB$V_ETO (`rms/eto.go`): the RMS
Reference's 7.19 has the XABTRM's item list describe the read and every
other terminal option of RAB$L_ROP ignored, RAB$V_TMO named; RAB$V_PMT
is one of them, the prompt TRM$_PROMPT. `terminalRecord` finds the
XABTRM in RAB$L_XAB's chain (`xabChainAt`, `xabChain`'s walk for any
chain's start) and asks a new hook, `Context.TerminalItems`, for the
read its list describes: corevms's `TerminalItems` parses the list as
an item-list `$QIO`'s (`readItems`, `applyItems`) and gives back an
`rms.TerminalRead`, which has grown the fields only a list asks for
(`Terminators`, `TrmNoEcho`, `Escape`, `NoEdit`, `NoRecall`,
`Initial`, `EchoFrom`, `EscapeRoom`); `ReadTerminalRecord` copies them
into its `readSpec`. The record is stored as any terminal record is.
At a terminal the host edits only the prompt and the time limit act,
as with the RAB's options.

Decided, unconfirmed (the probe round asks): ETO with no XABTRM is a
read with no items, the ROP options still set aside; a wrong chain is
RMS$_COD, RMS$_XAB, or RMS$_IMX with the XAB's address in RAB$L_STV, as
a FAB's; a list the driver refuses is RMS$_RER with its status
(SS$_BADPARAM, SS$_ACCVIO) in RAB$L_STV, RSZ 0 (a new
`TerminalRefused` status).

Tests: rms's `TestETO_itemList`, `TestETO_noXAB`, `TestETO_refused`
(stand-in hooks); corevms's `TestItemListRead_record` (an ETO record at
a driven terminal: prompt, initial text from its offset, CVTLOW, PF1 in
the ESCTRMOVR room).

**2026-12-17 — subtask 8.** Read-verify mode, from the manual's
5.3.1.4 and Table 5.7, is a mode of the line editor (`ttline/verify.go`,
`Params.Verify`, a `Verify` of the picture, fill and clear characters,
the modifiers, and the alternate echo): the field is `Params.Initial`,
`Line` and `Cursor` give the field and the cursor's index in it, and
the result says `Verify`, `FieldFull`, and `OtherWay`. The driver's
`verifyRead` checks the list and makes the field; `drivenReadStatus`
gives its IOSB (the status byte's TRM$V_ST_FIELD_FULL and
TRM$V_ST_OTHERWAY, the cursor's index last); a write or a message that
reaches the screen ends the read with SS$_OPINCOMPL (`abortVerify`,
from `emit` and `message`); at a terminal the host edits the field's
editor takes the line's characters (`readVerifyLine`); and RMS's
RAB$V_ETO carries a field too (`TerminalRead.Verify`; RMS$_RER with
SS$_OPINCOMPL when broken into, `TerminalIncomplete`).

The manual's rules: each picture byte a mask of `TRM$M_CV_` classes, 0
a marker; invalid characters not echoed, ending the read as its
terminator; a left-justified field shown as the prompt and the first
INIOFFSET characters, the leading markers always, the cursor at the
first data position; a right-justified field's prompt and initial
string, the cursor after it, the whole written again after each key;
full field (left: the last data position typed; right: a non-fill in
the first data position), AUTO_TAB ending it with no terminator, else
the next character the terminator, its index one past the field
(zero-based left, one-based right); DELETE the only editing; ARROWS,
TERM_ARROW, TERM_DEL, TOGGLE, OTHERWAY, NOCLEAR; ALTECHSTR after the
first character; SS$_OPINCOMPL. Decided, unconfirmed: the classes'
edges (PRINTABLE space to tilde, ANY all but control characters and
DEL; CVTLOW applied before the check, the terminator kept as typed);
the IOSB's offset word the field's length and the terminator stored
after the field where the buffer has room; FILLCHR's absence a space
for both; NOCLEAR showing a fill to the right of a typed character as
itself; an escape sequence the read doesn't take ending it; DELETE at
the start without TERM_DEL ignored; a right-justified field's
overstrike replacing its last position; the field longer than the
buffer SS$_BADPARAM. INIOFFSET means two things in the manual: Table
5.7's "the character in the initial string where echoing starts" (a
default-mode read, subtask 6) and 5.3.1.4's "number of initial string
characters" shown (read-verify); govax follows each where it is said,
and the probe round asks both.

Tests: ttline's `TestVerify_leftJustified`, `_full`, `_shown`,
`_delete`, `_arrows`, `_toggle`, `_rightJustified`; corevms's
`TestItemListRead_verify`, `_verifyBadParam`, `_verifyBrokenInto`,
`_verifyHost`, `_verifyRecord`.

**2026-12-17 — subtask 9, the probe written.** `testdata/get190b`:
IL190.MAR, a table of 51 reads (an item list, a buffer size, and
whether the read is a `$QIOW`, a `$QIO` a breakthrough write meets 3
seconds in, or RMS's `$GET` with RAB$V_ETO), each printing its R0 or
STS and STV, the IOSB, and the buffer in hex; the script's cases Q01
to Q21 (default-mode item lists and what the driver refuses), V01 to
V24 (read verify), and E01 to E06 (ETO). Run at govax first: every
case ran (52 passed), the answers those of the decisions above; the
capture was govax's, so it was not kept. One fix to the probe on the
way: MACRO splits a macro argument at a space, so the fill strings
(`^A/* /`) went in angle brackets.

**2026-12-17 — subtask 9, VMS's first answers.** The author ran
get190b on the simh VAX (its capture kept as
`testdata/get190b/vax/get190b-run1.capture`). Five cases didn't run
(keys one case left typed ahead reached DCL, or a prompt the script
waited for never came); the rest answered, and govax now follows them:

- **IOSB+5** is all ones (%XFF) for every item-list read but a read
  verify with ARROWS or TOGGLE, where it is Table 5.30's status byte
  (Q01, V01, V07, V10). RMS's RAB$L_STV after RAB$V_ETO is the IOSB's
  second longword, those bytes included (E04 %X0000FF00, E05
  %X0003FF1B): `rms.TerminalRecord.Info`, corevms's `extendedBytes`.
- **The refusals** govax had decided were all VMS's (Q10 to Q18,
  SS$_BADPARAM from `$QIO`), and an INISTRNG longer than the buffer is
  one too (Q17), where govax had cut it.
- **A partial escape** ends the read as the sequence fills the room,
  its rest left typed ahead (Q05: ESC O stored, the P typed at DCL);
  the IOSB's terminator byte is 0, its size the part stored
  (%X0002FF00).
- **NORECALL** makes Up Ctrl/B, which ends a default-set read (Q08:
  the terminator %X02, echoed as itself).
- **A read's own terminator set** is the whole of it with line editing
  on: Return didn't end Q21's read (its set Ctrl/A alone; Ctrl/A itself
  was the editor's insert toggle).
- **After an item-list read** the next record starts as after any
  line read: CR LF when the read left its row open ('$', an escape
  sequence, a field ended without Return), a CR after Return's CR LF
  (Q01, Q03, V01). govax's rule was RMS's and DCL's reads only; it is
  now every driven read's that writes on the row, a prompt or an echo
  (`owe` in driven.go), the outq tests' `$QIO` reads included. Decided,
  unconfirmed: a `$QIO` read with IO$M_NOECHO and no prompt owes
  nothing (script165's keypad program, which writes its own rows).
- **A write that breaks into a read-verify read** leaves its row owed
  CR LF, as a read that left its row open does: VMS 7.1 wrote "NEWS",
  then CR LF before the next record (V16; `emit` in outq.go).
- **TIMED without TIMEOUT** (a limit of 0) runs out at once, its prompt
  written as an armed read's, with no carriage return owed before it,
  and its row ended with CR LF (Q07): `poll` now lays out as `start`
  and `endTimedRow` do.
- **Read verify:** with no INIOFFSET the field starts at its end, so the
  first character typed is the terminator, the field full (V10, V20,
  V21, V24); INIOFFSET n shows the field up to n and starts the cursor
  there (V05, V13), so 5.3.1.4's "number of initial string characters"
  and Table 5.7's "where echoing starts" are one rule. The cursor byte
  is the zero-based index in a left-justified field (V02 9, V03 1, V07
  3), 0 for a field AUTO_TAB ended without a valid status byte (V01),
  and in a right-justified field how many characters it holds (V11 2
  for " 13", V12 3 for "123"). TRM$V_ST_FIELD_FULL is AUTO_TAB's
  alone: V10's 'a' into a full field left the status byte 0.
  NOCLEAR shows every fill after the first other character, a
  marker's too, as itself (V14 "**-   -  "). ALTECHSTR comes before the
  first character's echo (V15 "!!12-"). Without TM_ESCAPE, ESC is a
  character no class takes: it ends the read alone, the rest of the
  arrow's sequence typed ahead (V07, V08). Read verify sets TRM$_TERM
  aside (V22). R_JUST with OTHERWAY and TOGGLE was SS$_BADPARAM (V23).
- **RMS:** RAB$V_ETO with no XABTRM is RMS$_XNF, RAB$L_STV 0, nothing
  read (E02); an item list the driver refuses is RMS$_SYS with its
  status in RAB$L_STV (E03), not RMS$_RER.

Still open, and asked by the probe's second run: what INIOFFSET does in
a default-mode read (Q02's INIOFFSET 1 wrote "abc" and no prompt); an
editing read's default set and a control key with no editing function
(Ctrl/G, Q27); Down with NORECALL (Q26); an initial string as long as
the buffer (Q25); the arrows with TM_ESCAPE (V25 to V27, V36), TOGGLE
(V28, V35), the valid status byte with AUTO_TAB (V29, E07), and which of
R_JUST, OTHERWAY, and TOGGLE V23 refused (V30 to V32). The script now
clears what a case leaves typed ahead (CLEAN), types no key after a
read VMS refused, and starts the cases that test classes from the
field's start (INIOFFSET 0: V21, V24).

**2026-12-17 — subtask 9, VMS's second answers.** The author ran the
probe's second version (`vax/get190b-run2.capture`); every case ran.
Where govax differed:

- **INIOFFSET in a default-mode read is one-based:** 0 echoes the
  prompt and the whole string; n echoes the string from its nth
  character and no prompt, the prompt and what comes before taken to be
  on the screen (Q02 "abc", Q23 "bc", Q24 "c" for "abc" and 1, 2, 3); an
  offset past the string is SS$_BADPARAM (Q28). ttline's
  `Params.Preloaded` and `preload`.
- **An initial string that fills the buffer** ends the read at once,
  no terminator (Q25), where govax had cut it to leave room for a key.
- **Return outside a read's own terminator set** is data with line
  editing on, echoed as a new line (Q21 stored "a\rb", Ctrl/G the
  terminator): `returnAsData`. Ctrl/G with the default set did nothing
  (Q27), and Down with NORECALL nothing (Q26), as govax had it.
- **ANY takes Tab** (V21 stored "~\t", then X typed into the full field
  ended it).
- **Insert mode leaves the cursor on the character inserted** (V28:
  "Xb." and three backspaces, the index 1).
- **Right** moves over the last data position to the field's end, and
  only there does TERM_ARROW end the read (V36: X the terminator at 9).
  TRM$V_ST_FIELD_FULL stays clear there as it did in V10: in both runs
  only AUTO_TAB set it (V29, E07).
- **The modifiers VMS refuses together:** OTHERWAY without TOGGLE
  (V32), TOGGLE without ARROWS (V35), TOGGLE in a right-justified field
  (V30, V31; V23 by either).
- **Confirmed as govax had them:** the arrows with TM_ESCAPE (V25, V26,
  V27), INIOFFSET in a field (V33), AUTO_TAB's status byte valid with
  ARROWS (V29, E07: %X09000100), E01's RNE set aside.

- **The right-justified field's index** is its last position's while
  any fill is left, the field's length once it is full: 2 for "  1"
  (V34) and " 13" (V11) in a field of three, 3 for "123" (V12). govax
  had counted the characters held, which V34 refuted.

Still open: whether that index rule holds for an empty field and for
two characters. The probe's third version asks it
(V38 to V42), with R_JUST and ARROWS (V37), Return in an ANY position
(V43), a second character inserted (V44), a full field typed with ARROWS
valid (V45), INIOFFSET one past the string (Q29), and Ctrl/Z beside an
own set (Q30).

Comparing each case's whole output, not only its IOSB, showed three
echo differences the second run had too, now as VMS has them: a $QIO
read whose time runs out ends its row if it wrote on it, a prompt or an
echo ("Q> \r\n", Q06; `expire`, as a line or record read's already
did); a read its initial string fills is delivered as it starts, not at
the next key, which it had swallowed (Q25; ttline's `Editor.Done`); and
Ctrl/U's redraw on the prompt's row writes the prompt from its last line
feed, its carriage return included ("\r\e[K\r\0$ \e[K" at DCL, Q05,
V07 to V09), where Ctrl/H writes only what follows the carriage return
(tt143's A07; `promptRowText` beside `promptTail`).

**2026-12-17 — subtask 9, VMS's third answers.** The author ran the
probe's third version (`vax/get190b-run3.capture`, 83 cases, V43
recovered):

- **INIOFFSET one past the string** is taken: Q29 (4 for "abc") echoed
  only the "d" typed, the line "abcd"; 5 is refused (Q28). A read-verify
  offset past the field stays refused (unconfirmed).
- **R_JUST with ARROWS** is SS$_BADPARAM (V37), so a right-justified
  field takes neither ARROWS nor TOGGLE.
- **The right-justified index** is the last position's, past it only
  when a character the field would take, typed into the full field,
  ended the read: 2 for "", "12", and "123" with Return, and after
  DELETEs (V38 to V42, V41's "123" refuting the rule of the second
  answers), 3 for "123" and 4 (V12).
- **Confirmed as govax had them:** a second character inserted goes in
  before the first, the cursor staying put (V44: "aYXb"); a full field
  with ARROWS ends at the next character, FIELD_FULL clear (V45);
  Ctrl/Z outside an own set is neither data nor a terminator (Q30:
  "ab" for a, Ctrl/Z, b, Ctrl/G).
- **Return in an ANY field** didn't end V43's read: Return, X, Return,
  X, Return were each echoed, Return as CR LF, and the read went on
  until Ctrl/Y. govax ends the read at Return there, for now. The
  probe's fourth version asks whether Return is stored (V46: Return,
  a, b, c), ends a full field (V47: a, b, Return), and what it does at
  the second position (V48: a, Return, b, c).

**2026-12-17 — subtask 9, VMS's fourth answers; the oracle.** The
fourth run (`vax/get190b.capture`, 86 cases, V43 recovered as before)
settled Return in an ANY field: it is neither data nor the terminator
while the field has room, but is echoed as CR LF and sends the cursor
back to the field's first position, the echo going on from the new
row's first column (V46: Return, a, b, c stored "ab", c the
terminator; V48: a, Return, b, c stored "bc"; V43: Return, X, Return, X,
Return never filled the field). In a full field it ends the read as any
key does (V47). Whether the characters before it are kept or cleared
shows in none of the cases (unconfirmed: govax keeps them, to be
written over). Ctrl/Y's notice after that row starts with "\r", as
after a finished line's Return, so a running read whose echo ends a row
with CR LF owes a carriage return (`echoEditor`; Return as data's the
same, unconfirmed).

multitest's `TestGet190bOracle` runs the probe at govax and holds every
case to the capture byte for byte, but S00, one CR LF at either end of a
case (the capture's split of a line DCL ends while CLEAN waits), and
E07's output from the probe's closing commands on; V43 is recovered at
govax as at VMS. No case is pending. Subtask 9 is done.

**2026-12-17 — subtask 10, the close-out.** VAX-VMS-INTERNALS.md's
item-list paragraph has the probes' answers: TRM$_INIOFFSET counted from
one, a starting text that fills the buffer, an own terminator set and
Return as data, Right to the field's end, Tab and Return at an ANY
position, a right-justified field's arrows and index, and the status
byte's FIELD_FULL as AUTO_TAB's. MACRO32-MANUAL.md lists `$TRMDEF` among
the definitions. PLAN.md has the phase's row and summary, CLAUDE.md its
sentence and `ttline`'s read-verify fields. The user's manuals describe
no terminal `$QIO` or RAB option this phase changed, and DEVIATIONS.md
has no entry it resolves.

The full suite found a regression of the third round's Ctrl/U rule:
Up's recall, which redraws through the same routine, had written the
prompt's carriage return too (cmd/govax's `TestScriptExamples`, the
session example). VMS's tt143 record has both forms: Ctrl/U, Ctrl/X,
and Ctrl/R wrote "\r\e[K\r\0$ ", Up "\r\e[K\0\0\0$ ". The redraw
now takes the prompt's last row with its carriage return for Ctrl/U
and Ctrl/R only (`redrawInPlace`).

The G18+G19 race was looked for and not found. The bytes of the failure
say the Return's echo was queued (the carriage return a finished line
owes is set only when the cursor is at the margin after that echo) and
then didn't reach the record; the drain writes the queue's chunks in
order, Ctrl/O's discard keeps echoes, and the capture writer gives back
every byte however a script event splits a line (a pending CR or a
partial line is written out, `DecodeCapture` returns the same bytes).
Three runs of `TestGet190Oracle` beside the console suite, and two
alone, passed.

## Where things stand

The phase is done. Follow-ups:

- **The G18+G19 race** (above): seen twice under the full suite's load,
  never alone or beside the console suite. A next look would log the
  driven line's writes and the capture's events with times, in the
  oracle's run, until it fails.
- **Unconfirmed rules** this phase decided, each logged where it was
  made: a read-verify INIOFFSET past the field; whether Return at an
  ANY position keeps or clears the characters before it, and its rule
  in a right-justified field; RMS's own buffer's size; Ctrl/R and DELETE under RAB$V_RNF;
  a bad escape sequence's RMS$_RER; Return as data's owed carriage
  return.
