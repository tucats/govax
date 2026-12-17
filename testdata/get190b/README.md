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
| Q02, Q03 | INISTRNG and INIOFFSET: what is echoed; the cursor's place from the line's end in the IOSB |
| Q04, Q05, Q19 | ESCTRMOVR, and an escape sequence with and without the room; the IOSB's last two bytes |
| Q06, Q07 | TIMEOUT 3; TIMED without TIMEOUT |
| Q08, Q09 | Up with NORECALL and without |
| Q10–Q18 | what the driver refuses: a repeated item, an unknown one, a list not whole items, another modifier, an unknown modifier bit, a length where 0 is wanted, ESCTRMOVR or INISTRNG past the buffer, an unknown edit mode |
| Q20, Q21 | an empty list; TERM's short form |
| V01–V04 | a DD-MMM-YY field: AUTO_TAB, a full field, an invalid character, Return |
| V05, V13, V14 | INIOFFSET 9, the field shown; no FILLCHR; NOCLEAR |
| V06–V10 | TERM_DEL, ARROWS, TERM_ARROW, an arrow without ARROWS, TOGGLE |
| V11, V12, V23 | a right-justified field: DELETE, full, OTHERWAY |
| V15, V16 | ALTECHSTR; a write that breaks through |
| V17–V19 | no picture, a short picture, a field past the buffer |
| V20–V22, V24 | the PRINTABLE, ANY, and NUMPUNC classes; TERM beside read verify |
| E01–E06 | RAB$V_ETO: the list's prompt and CVTLOW with RNE set; ETO with no XABTRM; a bad list; a read-verify list; ESCTRMOVR; TIMEOUT |

The capture is `vax/get190b.capture`. The run changes nothing on the VAX
but the probe's own directory on the exchange volume.
