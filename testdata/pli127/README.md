# The Phase 127 probe: the PLI facility's condition values

These fixtures are `docs/planning/PHASE-127 - PLI conditions.md`'s
subtask 1 (written) and subtask 2 (run). They ask VMS 7.1 on the simh VAX for
every message of the PLI facility in `SYS$MESSAGE:PLIMSG.EXE`: its number,
its condition value, the number of `$FAO` arguments its text takes, and
its identification (`ENDFILE`, `ERROR`, `ZERODIV`, ...). PL/I programs see
these values as `ONCODE()` and as `PLI$_` global symbols, so govax's must
be VMS's (PHASE-119's Decision 16). **No message text is asked for or
kept**: every `$GETMSG` call selects only the facility's name or only the
identification. govax's texts are written by us (`vmsdef/plimessages.go`).

PLIMSG.EXE is VMS's, used as a black box through `$GETMSG`; PLIRTL.EXE's
code is never looked at (PHASE-119's review, answer 3). Stage 2 links once
against PLIRTL.EXE so that LINK may resolve `PLI$_` symbols from its
symbol table, if the default libraries don't define them.

| File | What it holds |
| ---- | ------------- |
| `pli127.mar` | Stage 1: finds the facility's number and lists every message number `$GETMSG` knows, with its value, `$FAO` count, user value, and identification |
| `pli127p.mar` | Stage 2's fixed half: prints each `PLI$_ident` symbol's value as LINK defined it |
| `pli127.com` | Runs both stages; writes stage 2's other half, `PLI127N.MAR`, from stage 1's lines |
| `exchange.cmd`, `copyout.cmd` | The govax console scripts for the exchange volume |
| `decode.go` | Writes `plimsg.txt` from `vax/`: the PLI facility's own messages' `PLI$_` values |
| `plimsg.txt` | What `decode.go` wrote; `internal/vmsdef/gen -into library -values` merged it into `LibrarySymbols` |
| `vax/` | The VAX run's output (2026-12-01): `pli127.log`, `pli127-vax.txt`, `pli127s.txt`, `pli127r.txt` |

## How it works

**Stage 1.** `PLI127` first prints `PLI$_ERROR` as LINK resolved it (0,
with LINK's warning, if no default library defines it). If that is not 0,
its bits 16 to 27 are the facility's number. Otherwise it scans the
facility numbers 1 to 4095, asking `$GETMSG` for just the facility's name
(flags 8) of message numbers 0 to 63 in each, with and without the
facility-specific bit, until one says `%PLI`. Then it asks for the
identification (flags 2) of each of the facility's 8,192 message numbers
(bits 3 to 15 of a value) and writes a line for each one found
(`SS$_NORMAL`, not `SS$_MSGNOTFND`).

`$GETMSG` shows the severity of the value it is given, not the message's
own (VMS's rule, which govax follows), so stage 1's values have severity
0. Stage 2 finds the real ones.

**Stage 2.** `PLI127.COM` turns each of stage 1's `M` lines into a
`.LONG PLI$_ident` in `PLI127N.MAR` and links it twice: with the default
libraries (`PLI127S.TXT`), and with `SYS$LIBRARY:PLIRTL/SHAREABLE`
(`PLI127R.TXT`). LINK fills each longword in with the symbol's value,
severity included, or warns and leaves it 0.

## What the output says

`PLI127-VAX.TXT` (stage 1):

    K PLI$_ERROR xxxxxxxx         LINK's value of PLI$_ERROR, 0 if none
    F PLI number ^Xnnnn how       the facility's number, by "link" or "scan"
    N PLI                         no facility named PLI was found
    M nnnn xxxxxxxx f u %IDENT    a message: number (hex), value (severity 0),
                                  $FAO arguments, user value, identification
    E count                       how many messages were found

`PLI127S.TXT` and `PLI127R.TXT` (stage 2):

    S PLI$_IDENT xxxxxxxx         the symbol's value as LINK defined it (0: undefined)

## Running it

The scan, if it is needed, makes up to 524,288 `$GETMSG` calls; allow a few
minutes.

1. Build the exchange volume, from the repository root:

       go run ./cmd/govax --profile tbprobe --system-file none console < testdata/pli127/exchange.cmd

   This makes `testdata/disks/pli127-exchange.dsk` (RD53 size, label PLI127).

2. On the VAX, mount it as DUA5, and run the procedure from its top
   directory:

       $ MOUNT DUA5: PLI127
       $ SET DEFAULT DUA5:[000000]
       $ @PLI127/OUTPUT=PLI127.LOG
       $ DISMOUNT DUA5:

3. Back on the host:

       go run ./cmd/govax --profile tbprobe --system-file none console < testdata/pli127/copyout.cmd

   which brings `pli127.log`, `pli127-vax.txt`, `pli127s.txt`, and
   `pli127r.txt` back into `vax/`.

4. Then, from the repository root:

       go run testdata/pli127/decode.go
       go run ./internal/vmsdef/gen -into library -values testdata/pli127/plimsg.txt

`internal/vmsdef`'s `TestPLIMessagesAsVMS` holds `plimessages.go` (the
messages, with govax's own texts) and `LibrarySymbols` to
`vax/pli127-vax.txt` and `vax/pli127s.txt`.

## The VAX run (2026-12-01)

VMS 7.1 on a VAX 8600 (simh), PLIMSG.EXE and PLIRTL.EXE of 10-DEC-1996.
LINK found `PLI$_ERROR` (001E802C), so the facility, 30, came without the
scan. Stage 1 found 965 message numbers: 129 of PLI's own (^X1000 to
^X1080), and 836 system and shared messages, which `$GETMSG` shows under
any facility's name (`docs/DEVIATIONS.md` records the 103 shared ones govax
lacks). Both of stage 2's links gave the same values: the default
libraries define all 129 `PLI$_` symbols. NOSHARE is both a shared
message's identification and one of PLI's, so `pli127s.txt` lists
`PLI$_NOSHARE` twice; `decode.go` takes it once.

## The rehearsal (2026-12-01)

The procedure was run on govax before the VAX run, on a copy of the
exchange volume, both ways:

- `@PLI127 FOR`, naming the FOR facility, which govax has: the scan found
  FOR at 24, stage 1 listed the 72 messages of `vmsdef/formessages.go`,
  and stage 2's link gave their values with severities
  (`FOR$_NOTFORSPE` 0018800C), 13 of them undefined in govax's libraries.
- `@PLI127`: govax has no PLIMSG.EXE or PLIRTL.EXE, so `DIRECTORY`, `SET
  MESSAGE`, and the PLIRTL link fail; `PLI$_ERROR` is 0, the scan of all
  4,095 facilities (9.4 million instructions) ends with `N PLI`, and the
  procedure runs to its end.
