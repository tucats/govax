# The Phase 213 RMS probe: a terminal and a mailbox opened for blocks

This probe follows the hands-on check of
`docs/planning/PHASE-213 - JSON library.md`. `JSON$PARSE_FILE` opens a
file for record or block access (`FAB$M_GET` and `FAB$M_BRO`) by a FAB
that is zero but for its name and access. It then reads the file by
blocks (`RAB$M_BIO` and `$READ`) if `$OPEN` stored a record format of
stream-LF, undefined, or fixed 512, and by records (`$GET`) otherwise.

The author ran the sample program on VMS 7.1 at the simh VAX with its
file's name a logical name for the terminal, and again for a mailbox.
Both worked. On govax both failed with `RMS$_IOP`: `$OPEN` left the
record format 0, which is undefined, so the library asked for blocks,
and govax's `$READ` refuses a device that has none.

The library and govax were fixed without the answer (the library reads
a record-oriented device by records, and govax's `$OPEN` of a terminal
reports its characteristics). The probe asks which of two things VMS
does, so that govax's RMS can do the same:

- `$OPEN` stores a record format for such a device, so the library
  read it by records, or
- `$OPEN` leaves the record format as it was, and `$READ` reads a
  terminal's line or a mailbox's message.

| File | What it holds |
| ---- | ------------- |
| `rms213.probe` | The probe: its script, the files it sends (RMS213.COM and the source), the files it brings back (RM213.EXE, RM213.MAP), its capture |
| `rms213.script` | The cases, in the script language: S00 runs RMS213.COM, then a case for each run |
| `rms213.com` | The VMS side's setup, run by S00 in the probe's directory: the terminal, the symbol `ST`, RM213 assembled and linked, and the foreign command `RM` |
| `rm213.mar` | RM213, the probe program: a foreign command, `RM case` (its opening comment lists the cases and its output's lines) |
| `vax/rms213.capture` | VMS's session, the capture `govax probe` writes |
| `vax/rm213.exe`, `vax/rm213.map` | VMS's LINK's image of RM213 and its full map, brought back from the exchange volume |

## What the cases ask

A case is a device and a way of reading. Each opens the device twice.
The first `$OPEN` (the line `LOOK`) is by a FAB whose output fields
hold values that no device has (RFM 1, RAT 1, ORG 16, MRS 77, FSZ 9,
DEV and SDC all ones), which shows the fields that `$OPEN` stores. The
second (the line `OPEN`) is by a FAB with those fields zero, as the
library's is. Then `$CONNECT`, three reads, and `$CLOSE`, each with its
status and STV. A read's line shows the record's length and its first
60 bytes.

| Case | Device | Read by |
| ---- | ------ | ------- |
| MG | A temporary mailbox, by its logical name, that holds two messages and an end of file | `$GET` |
| MB | The same | `RAB$M_BIO` at `$CONNECT`, then `$READ` |
| NG, NB | `NL:` | `$GET`, `$READ` |
| TG, TB | `TT:`. The script types a line at each of the first two reads and Ctrl/Z at the third | `$GET`, `$READ` |
| IG, IB | `SYS$INPUT`, the terminal as a process-permanent file, with the same keys | `$GET`, `$READ` |
| Z99 | The session goes on | |

Each line that the script types starts with `!`. If a read fails and
the program is gone when the line arrives, DCL takes it for a comment.

## What the run changes on the VAX

- The exchange volume, which govax builds for the run and deletes once
  the files are back, is mounted `/SYSTEM` as DUA1: and dismounted at
  the end. The probe's directory on it, `[RMS213]`, gets the object,
  the image, and its map.
- The process's symbols `ST` and `RM`, and its terminal's width, 132,
  until it logs out.
- Temporary mailboxes with the logical name `RM213_MBX` in the job's
  table, each gone with its image.

Nothing on the system disk changes. The program needs no privilege
that SYSTEM doesn't have (TMPMBX for the mailbox).

## Running it

From the repository root, through your simh connection:

    go run ./cmd/govax probe --connection simh testdata/rms213

govax asks SYSTEM's password, builds the exchange volume, boots, runs
the cases, shuts down, and brings back RM213.EXE and RM213.MAP into
`vax/`; the session is `vax/rms213.capture`. `govax probe --check
testdata/rms213` loads it all without running anything.

The run takes about a minute beside the boot and the shutdown: nothing
in it waits but the terminal's reads, for the script's keys.

multitest's `TestRMS213Oracle` runs the probe at govax and holds each
case to the capture, line for line. Two values belong to the system
that ran the probe, and the test takes them out: the channel number in
`FAB$L_STV` after `$OPEN`, and the PID in `RAB$L_STV` after `$GET` of a
mailbox's message.

## VMS's answers (2026-12-30)

The author ran the probe on VMS 7.1 at the simh VAX: 10 cases, all
passed. Both things are true, and the first one is the reason that the
library worked there.

- **`$OPEN` stores the file attributes of a device that holds no
  files.** For the mailbox, `NL:`, and `TT:`, it stored a record format
  of 2 (`FAB$C_VAR`) over 1 and over 0, an organization of 0 over 16, a
  maximum record size of 0 over 77, and a fixed control size of 0 over
  9. For `SYS$INPUT` it stored the same, with a fixed control size of 2.
  The record attributes stayed as given (1 and 0). `FAB$L_STV` is the
  channel: `%X70` for the mailbox, `%X50` for `NL:` and `TT:`, `%X40`
  for `SYS$INPUT`.
- **`$GET`** reads each of them. For a mailbox's message, `RAB$L_STV` is
  `0000020F` for both messages, which is the PID of the process that
  wrote them. For a terminal's line it is the terminator, `0001000D`.
- **`$CONNECT` with `RAB$M_BIO` succeeds** for all four.
- **`$READ` of `TT:`** reads a line, with `RMS$_NORMAL` and a STV of 0.
  Ctrl/Z is echoed as for `$GET`, and it is a line of no characters with
  `RMS$_NORMAL`: `$READ` of a terminal never reports an end of file.
- **`$READ` of `NL:`** is `RMS$_EOF`.
- **`$READ` of the mailbox** is `RMS$_SYS` (`0001C10C`) with
  `SS$_MBTOOSML` (`0000019C`) in the STV: the read asked for the 512
  bytes of the buffer, and the mailbox's largest message is 256.
- **`$READ` of `SYS$INPUT`**, a process-permanent file, is `RMS$_IOP`.

In IB the script typed its first line when it saw READING, and the
`$READ` had failed by then. DCL took the line as a comment, as planned.
The capture has the case's lines in another grouping for that reason,
and the test compares the case whole.

govax was changed to give each of these answers
(`internal/rms/deviceread.go`, `storeDeviceFormat`), and the oracle
holds every case with no listed difference. Not asked, and govax's
choice: `$READ` of a mailbox with a buffer that the mailbox allows (a
message, then `RMS$_EOF` at the end-of-file message), and `$WRITE` to
any of these devices (`RMS$_IOP`).

## govax's dry run (2026-12-30, before the VAX run)

The probe ran at govax through `TestRMS213Oracle`: every case passed.
What govax answered, to compare with VMS:

- **`$OPEN`'s fields.** For the mailbox and `NL:`, DEV and SDC are
  `0C150001`, MRS is stored as 0, and RFM, RAT, ORG, and FSZ stay as
  given. For `TT:`, DEV and SDC are `0C040007` and the rest stays as
  given. For `SYS$INPUT` the same, with FSZ stored as 2.
- **MG**: both messages, then `RMS$_EOF` (`0001827A`).
- **NG**: `RMS$_EOF` at the first read.
- **TG, IG**: both lines, each with a STV of `0001000D`, then
  `RMS$_EOF` at Ctrl/Z.
- **MB, NB, TB, IB**: `$CONNECT` with `RAB$M_BIO` succeeds, and the
  first `$READ` is `RMS$_IOP` (`00018574`). This is the answer that
  the probe is for.
