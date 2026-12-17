# read189 — READ/TIME_OUT

Phase 189's probe (`docs/planning/PHASE-189 - READ time out.md`), to
be run on VMS 7.1 on the author's simh VAX:

```sh
govax probe --connection simh testdata/read189
```

The DCL Dictionary says only that `/TIME_OUT=n` is the seconds "after
which the READ command is terminated if no input is received", from 0
to 255, and that with `/ERROR=label` the error branch is taken when
the time runs out. The probe asks VMS what that leaves open, at OPA0:,
logged in as SYSTEM.

`RTMO.COM`, sent to the probe's directory, makes one READ/TIME_OUT of
SYS$COMMAND with the prompt `T> `, its symbol `X` starting as `OLD`,
and shows how long the READ took in hundredths of a second
(`ELAPSED=`, from F$TIME before and after), its status, and `X` with
its length. Its P2 chooses the READ: alone (the procedure's ON action
as it is), with `/ERROR=ERR`, with `/END_OF_FILE=EOF`, after a
3-second WAIT for keys typed ahead, or of SYS$INPUT, its data line
after it.

| Case | What it asks |
| ---- | ------------ |
| S00 | VMS's version, the directory, RTMO.COM typed |
| T01 | READ/TIME_OUT=3 at DCL's prompt, nothing typed: the message, `$STATUS`, the symbol |
| T02 | In a procedure, no /ERROR: is the procedure's ON action (ON ERROR THEN EXIT) taken? |
| T03 | With /ERROR=label: the branch and `$STATUS` |
| T04 | With /END_OF_FILE=label and no /ERROR: is the end of file label taken? |
| T05 | `ABC` typed with no Return: is it the symbol's? |
| T06 | Keys 3 seconds apart under /TIME_OUT=5: the time between keys, or the whole read's? |
| T07 | A line typed in time |
| T08 | /TIME_OUT=0, nothing typed |
| T09 | /TIME_OUT=0, a line typed ahead (during a WAIT) |
| T10 | /TIME_OUT=0, part of a line typed ahead |
| T11 | /TIME_OUT=1, twice: how long a second is |
| T12 | The qualifier's values: 255, 256, 1000, -1, none, `ABC`, `%X10`, and /NOTIME_OUT |
| T13 | READ/TIME_OUT of a file OPEN opened |
| T14 | READ/TIME_OUT of SYS$INPUT in a procedure: its data line |
| T15 | Ctrl/Z in a timed read |
| T16 | /ERROR=label at DCL's prompt |
| T17 | `AB` and Ctrl/U after 3 seconds under /TIME_OUT=4: does an editing key start the time again? |

The capture is `vax/read189.capture`. The run changes nothing on the
VAX but the probe's own directory on the exchange volume.

## The run (2026-12-16)

Run by the author on VMS 7.1 on the simh VAX: 18 cases, 0 failures.
VMS's answers: a time run out is `%RMS-W-TMO, timeout period expired`
(RMS$_TMO, a warning: the procedure's ON action isn't taken; /ERROR's
label is, /END_OF_FILE's isn't), the symbol left as it was and what
was typed dropped; the limit is the time between keys, Ctrl/U one of
them (T06 ended 13.43 seconds in, T17 6.48); /TIME_OUT=0 reads the
type-ahead only; files and data lines aren't limited. /TIME_OUT is a
number in DCL's sense (`%X10` is 16): out of 0 to 255 is
`%DCL-W-INVRANGE` with the value (`\256\`, `\-1\`), not a number
`%DCL-W-NUMBER`. READ's prompt is written with no carriage return
before it; a timed out read's row is ended with CR LF, the next record
or prompt starting with no carriage return of its own. VMS's limits run
on a once-a-second timer: its 1-second reads took 0.43 and 0.69
seconds, its 3-second ones 2.44 to 2.97.

RTMO.COM's STATUS line printed %X7FFEC964 for every READ at VMS:
`S = $STATUS` copies `$STATUS`, a string symbol, and F$FAO's `!XL`
printed the string's address (DEVIATIONS.md's Phase 116 F$FAO entry).
The interactive cases' `SHOW SYMBOL $STATUS` lines show the statuses.

## The oracle

multitest's `TestRead189Oracle` runs the probe at govax, through the
govax connection, and holds each case's output to VMS's byte for byte
but S00 (the version), RTMO.COM's STATUS lines, and its ELAPSED times,
which must be within 1.5 seconds of VMS's. It takes about two minutes.
