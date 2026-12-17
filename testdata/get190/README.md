# get190: a terminal $GET and its RAB's options

Phase 190's probe (`docs/planning/PHASE-190 - terminal GET.md`): what
VMS 7.1's RMS does with a program's `$GET` of the terminal: RAB$V_TMO
and RAB$B_TMO, RAB$L_STV and RAB$W_RSZ, terminators, Ctrl/Z, a full
buffer, escape sequences, and the terminal options CVT, RNE, RNF, PTA,
and CCO. It also has VMS print `$TRMDEF`'s values, which govax's own
`$TRMDEF` is made from (its system macros come from the manuals and
real MACRO's output, never VMS's macro text).

## The files

- `get190.probe` — the probe: the script, the files sent, the capture.
- `get190.script` — the cases, at OPA0: as SYSTEM.
- `GT190.COM` — assembles and links GT190 and TRMVAL and defines the
  foreign command GT (case S00).
- `GT190.MAR` — `GT seconds options`: one `$GET` of TT: (two with the
  option 2) with the RAB's options the letters ask for, each followed by
  a line `#Gn STS=%X... RSZ=n STV=%X... T=hundredths D=bytes` (the
  program's header has the letters and the line's fields).
- `TRMVAL.MAR` — writes `NAME=%Xvalue` for each `$TRMDEF` name the I/O
  User's Reference Manual's item-list read section names (case S01).

## Running it

    govax probe --connection simh testdata/get190

At govax (`--connection govax`, a scratch HOME) every case runs but
S01, which needs a `$TRMDEF` govax doesn't have yet.

## The cases

| Case | What it asks |
| ---- | ------------ |
| S00 | VMS's version, the directory, the programs built |
| S01 | `$TRMDEF`'s values |
| G01 | TMO 3, a prompt, nothing typed: RMS$_TMO, RSZ, STV, the time |
| G02 | TMO 3, AB typed: RSZ and the buffer when the time runs out |
| G03 | TMO 5, a line in time: STV for Return |
| G04 | RAB$B_TMO without RAB$V_TMO: no limit |
| G05–G07 | TMO 0: a line typed ahead, nothing, part of a line |
| G08 | TMO 3 with no prompt |
| G09 | TMO 3 with RNE: how a read with no echo ends its row |
| G10 | a timed-out `$GET`, then another: where its prompt goes |
| G11 | keys 2 seconds apart under TMO 5: the time between keys |
| G12 | Ctrl/G ending a record: STV |
| G13, G14 | Ctrl/Z alone, and after AB (then a second `$GET`) |
| G15 | a 5-byte buffer, 7 characters typed: the status, STV, the rest |
| G16–G18 | CVT, RNE, RNF |
| G19, G20 | PTA and type-ahead, and the same without PTA |
| G21–G25 | PF1 at the terminal as it is and with /ESCAPE; an escape sequence that doesn't fit; a bad one; Up with /ESCAPE/NOLINE_EDITING |
| G26, G27 | Ctrl/O on before the `$GET`, without and with CCO |

The capture is `vax/get190.capture`. The run changes nothing on the
VAX but the probe's own directory on the exchange volume (each case
that sets the terminal sets it back).

## The run

Run 2026-12-17 on VMS 7.1 on the author's simh VAX, at OPA0:, with no
failures; the capture is VMS's. Its answers are the phase doc's
Decisions 5 to 9: Return's STV %X0001000D and the terminator not
stored; RMS$_TMO with STV 0 and the record typed; an escape sequence
stored after the data; RMS$_RTB with STV the whole length when the
record (its escape sequence counted) passes RAB$W_USZ; Ctrl/Z alone
RMS$_EOF, after AB a record with STV %X0001001A and then RMS$_EOF at
once; PF1 dropped at a /LINE_EDITING terminal without /ESCAPE.

## The oracle

`internal/multitest`'s `TestGet190Oracle` runs the probe at govax
(`RunProbe`, the hardware clock, since GT190 waits on `$SETIMR`) and
compares each case with the capture. It masks GT190's T= within 1.5
seconds and SHOW TERMINAL's body (the simh console's speed and host
sync). S01 is listed as differing until govax has `$TRMDEF`; the list
is checked for stale entries.
