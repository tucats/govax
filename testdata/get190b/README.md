# get190b: item-list reads, read-verify mode, and RAB$V_ETO

Phase 190's second probe (`docs/planning/PHASE-190 - terminal GET.md`,
subtask 9): what VMS 7.1's terminal driver does with an item-list read,
`IO$_READVBLK!IO$M_EXTEND` and its `$TRMDEF` items, in the default edit
mode and in read-verify mode (`TRM$K_EM_RDVERIFY`), and what its RMS does
with a `$GET`'s RAB$V_ETO and a XABTRM. The I/O User's Reference
Manual's 5.3.1.3 and 5.3.1.4 describe them; the cases ask what the manual
leaves open, which the phase doc logs as unconfirmed.

## The files

- `get190b.probe` — the probe: the script, the files sent, the capture.
- `get190b.script` — the cases, at OPA0: as SYSTEM.
- `IL190.COM` — assembles and links IL190 and defines the foreign
  command IL (case S00).
- `IL190.MAR` — `IL case`: one read, the one its table `CASES` names (an
  item list, a buffer size, a function, and whether the read is a
  `$QIOW`, a `$QIO` that a breakthrough write meets 3 seconds later, or
  RMS's `$GET` with RAB$V_ETO), then a line: `#Q R0=... IOSB=... D=...`
  for a `$QIO`, `#R STS=... STV=... RSZ=... D=...` for RMS, D the
  buffer's bytes in hex (filled with periods, 2E, before the read).

## Running it

    govax probe --connection simh testdata/get190b

## The cases

| Case | What it asks |
| ---- | ------------ |
| S00 | VMS's version, the terminal, IL190 built |
| Q01 | the manual's example list: CVTLOW, NOEDIT, Return and $ the terminators |
| Q02, Q22–Q24, Q28, Q29 | INISTRNG abc with INIOFFSET 1, 0, 2, 3, 5, and 4: what is echoed, and the line |
| Q03 | INISTRNG and Left twice: the cursor's place from the line's end in the IOSB |
| Q04, Q05, Q19 | ESCTRMOVR, and an escape sequence with and without the room; the IOSB's last two bytes |
| Q06, Q07 | TIMEOUT 3; TIMED without TIMEOUT |
| Q08, Q09, Q26 | Up with NORECALL and without; Down with NORECALL |
| Q10–Q18 | what the driver refuses: a repeated item, an unknown one, a list not whole items, another modifier, an unknown modifier bit, a length where 0 is wanted, ESCTRMOVR or INISTRNG past the buffer, an unknown edit mode |
| Q20, Q21, Q30 | an empty list; TERM's short form (Ctrl/G alone), Return typed, Ctrl/Z typed |
| Q25 | INISTRNG as long as the buffer |
| Q27 | a line editing read's default terminators and Ctrl/G |
| V01–V04 | a DD-MMM-YY field from its start: AUTO_TAB, a full field, an invalid character, Return |
| V05, V13, V14, V33 | INIOFFSET 9, the field shown; no FILLCHR; NOCLEAR; INIOFFSET 3 |
| V06 | TERM_DEL |
| V07–V09 | the arrows without TM_ESCAPE |
| V25–V27, V36 | the arrows with TM_ESCAPE: Left, TERM_ARROW at the start and the end, no ARROWS |
| V10, V20 | a field with no INIOFFSET: where typing starts |
| V11, V12, V34, V38–V42 | a right-justified field: DELETE, full, the index |
| V15, V16 | ALTECHSTR; a write that breaks through |
| V17–V19 | no picture, a short picture, a field past the buffer |
| V21, V22, V24, V43, V46–V48 | the ANY and NUMPUNC classes; TERM beside read verify; Return in an ANY field |
| V23, V30–V32, V35, V37 | the modes: R_JUST with OTHERWAY and TOGGLE, with TOGGLE, with all three and ARROWS; OTHERWAY without TOGGLE; TOGGLE without ARROWS; R_JUST with ARROWS |
| V28, V29, V44, V45 | TOGGLE and the arrows, a second character inserted; AUTO_TAB with the status byte valid; a full field with it valid |
| E01–E07 | RAB$V_ETO: the list's prompt and CVTLOW with RNE set; ETO with no XABTRM; a bad list; a read-verify list; ESCTRMOVR; TIMEOUT; the status byte valid |

The capture is `vax/get190b.capture`. VMS's earlier runs, of the
probe's earlier versions, are kept because the phase doc's decisions
cite them: `vax/get190b-run1.capture` (V1.0 of IL190, without Q22 to
Q30, V25 to V48, and E07; some of its cases disturbed by keys a case
before them left typed ahead, which the script now clears, CLEAN, or
doesn't type), `vax/get190b-run2.capture` (V1.1, without Q29, Q30, and
V37 to V48), and `vax/get190b-run3.capture` (V1.2, without V46 to V48;
V43 recovered, its read never ending).
The run changes nothing on the VAX but the probe's own directory on the
exchange volume.

## The oracle

`internal/multitest`'s `TestGet190bOracle` runs the probe at govax
(`RunProbe`, the hardware clock, for Q06's time limit) and compares each
case with the fourth run's capture, byte for byte. S00 (the version and
the simh console's SHOW TERMINAL) is left out, one CR LF at either end
of a case (where the capture splits a line DCL ends while CLEAN waits),
and E07's output from the probe's closing commands on. V43 is recovered
at govax as at VMS, its read never ending; no other case may fail. The
list of cases that differ is empty and checked for stale entries.
