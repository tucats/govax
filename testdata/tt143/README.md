# The Phase 143 probe: the terminal driver's line editing

These fixtures are `docs/planning/PHASE-143 - terminal line editing.md`'s
subtask 8 ("Probe cases (subtask 8)"). They record, byte for byte, what
VMS's terminal driver (V7.1, the author's simh VAX) sends a terminal while keys are typed at it:
each editing key's echo in overstrike and insert mode, line editing off,
recall and RECALL, Ctrl/O, Ctrl/T, Ctrl/X, type-ahead, a subprocess's
write in the middle of a typed line, and a program's `$QIO` reads with
their modifiers. The bytes, not the screen they make, are what the
oracle test replays on a driven virtual line (Decision 16).

| File | What it holds |
| ---- | ------------- |
| `ttprobe.py` | The driver: runs the VAX's command on a pseudo-terminal, types the script's keys, and logs every byte received. Retired in Phase 178 for `govax probe`; kept for the records it made |
| `tt143.script` | The cases: A the editing keys, B line editing off, C recall, D Ctrl/O, E Ctrl/T, F type-ahead, G a subprocess's write, H the characteristics, R01–R20 TTQIO's reads |
| `ttqio.mar` | TTQIO, a program making 20 `$QIO` reads, one per case R01–R20 (its opening comment has its output's form) |
| `tt143.com` | The VMS side's setup: the terminal's characteristics, the symbol `W`, and TTQIO.EXE, WRITER.COM, and LONG.TXT in SYS$LOGIN |
| `writer.com` | The subprocess cases G01 and G02 spawn |
| `exchange.cmd` | The govax console script that builds the exchange volume |
| `vax/tt143.raw` | VMS's bytes, the log of the run (once run) |

## The log

`vax/tt143.raw` is every byte the VAX sent, as it came, with a marker
line put in before each case and each run of keys typed:

    #### CASE id title
    #### SEND 'the keys, as a Python string'
    #### TIMEOUT 'what a WAIT waited for'
    #### STOPPED in id: why
    #### SKIP id (needs --ctrl-e)
    #### END

The bytes between two markers are what the VAX sent after the first. The
keys of one SEND are typed 50 ms apart, and an escape sequence as one
key, so the echo of each key follows it in the log, near enough for the
oracle to compare.

TTQIO's lines, after each read:

    #R id Q=qio-status ST=iosb-status N=count T=terminator S=its-size D=bytes [W=write-status E=0|1]
    #T id N=type-ahead-count C=first-character
    #X id N=count T=terminator S=its-size D=bytes

A `#X` line is keys left over from the case before, which TTQIO takes
(unechoed, unedited) before each case's read, so that a key VMS treats
otherwise than the script expects stays in its own case.

## Running it

On the Mac, from the repository root:

1. Build the exchange volume:

        go run ./cmd/govax --profile tbprobe --system-file none console < testdata/tt143/exchange.cmd

   It writes `testdata/disks/tt143-exchange.dsk` (local only, gitignored).

2. Start simh as you always do, but behind the driver: put the driver's
   path and `--` before your command, in the same Terminal window.

        python3 testdata/tt143/ttprobe.py -- vax <your simh .ini>

   Until you press `Ctrl+\` (Control and the backslash key, above
   Return; not the slash), the driver passes everything through, so the
   console behaves as it always does. Before booting, at `sim>`, attach
   the exchange volume to a free RQ unit, for example:

        sim> attach rq1 testdata/disks/tt143-exchange.dsk

   simh's Ctrl/E (its stop key, WRU) still works. Case A06 types
   Ctrl/E, so it is skipped unless you move simh's stop key elsewhere
   (`SET CONSOLE WRU=...`) and add `--ctrl-e` before the `--`.

3. Boot, log in as SYSTEM at the console, and set up:

        $ MOUNT DUA1: TT143
        $ @DUA1:[000000]TT143

   It ends with a DIRECTORY of TTQIO.EXE, WRITER.COM, and LONG.TXT, and
   you're at a `$ ` prompt in SYS$LOGIN.

4. Press `Ctrl+\`. The script runs on its own, about 6 minutes, typing
   and waiting. Don't type meanwhile: your keys are dropped (`Ctrl+\`
   stops the script). It ends with `#### END`.

   If a case waits for something that doesn't come, the driver writes
   `#### STOPPED in id`, and your keys go through again: put things
   right by hand (a Ctrl/Y, a prompt), get back to `$ `, and press
   `Ctrl+\` to go on with the next case. To begin at a case, give
   `--start id` before the `--`. TTQIO's cases (R01–R20) need TTQIO
   running, which case I00 does, so begin those at I00.

5. Leave as you always do (LOGOUT, then shut down or stop simh). The
   driver ends when simh does.

The log is `testdata/tt143/vax/tt143.raw`. Each run is added to its end
(each starts with a `#### START` line), so a second run doesn't lose the
first; delete it first for a clean one.

Nothing the log holds comes from VMS's files: it is what the terminal
was sent, the probe's own text echoed, and VMS's messages, which govax's
oracle tests already quote.

## What the cases ask

- **A**, line editing on: each key of the phase doc's A.3 table, at the
  end of a line and in the middle, in overstrike and insert mode; the
  mode resetting at each line; SET TERMINAL/INSERT; Tab; Ctrl/K, Ctrl/L,
  Ctrl/W; PF1 and an unknown CSI sequence; SS3 arrows; F12, F13, F14;
  Ctrl/V before Ctrl/D, Ctrl/H, Ctrl/U, and Return; Ctrl/Z, Ctrl/C, and
  Ctrl/Y with text; a line longer than the width (40), the cursor moving
  across the wrap.
- **B**, SET TERMINAL/NOLINE_EDITING: DEL, Ctrl/U, Ctrl/R; the editing
  keys as data; an arrow; Ctrl/X, Tab, Ctrl/V.
- **C**, recall: 25 commands after RECALL/ERASE; RECALL/ALL; Up past the
  oldest; Down past the newest; a recalled line edited; RECALL n and
  RECALL text; out of range and no match; Up with the buffer erased.
- **D**, Ctrl/O during a TYPE of LONG.TXT: its echo, and the next prompt
  turning output on; Ctrl/O twice.
- **E**, Ctrl/T with SET CONTROL=T (the status line) and without.
- **F**, a line typed ahead during `WAIT`, and Ctrl/X emptying it.
- **G**, a subprocess (SPAWN/NOWAIT) writing while a line is half typed,
  and at an empty prompt.
- **H**, SYSGEN's TTY_DEFCHAR and TTY_DEFCHAR2; SHOW TERMINAL.
- **R01–R20**, TTQIO: a plain read; Up and Ctrl/B in a program's read;
  `IO$M_NOECHO`; `IO$M_TRMNOECHO`; `IO$M_NOFILTR` with DEL and Ctrl/U;
  `IO$M_ESCAPE` with an arrow and with a bad sequence; `IO$M_TIMED`
  (5 seconds, part of a line typed); `IO$_TTYREADALL` with Return its one
  terminator; a terminator mask naming Ctrl/D with line editing on and
  off; Ctrl/U and Ctrl/R with line editing off; `IO$M_PURGE` with keys
  typed ahead; the type-ahead count (`IO$M_TYPEAHDCNT`) and the read
  taking it; `IO$M_CVTLOW`; Ctrl/V before Ctrl/U; a write during a read
  with a character typed, with and without `IO$M_BREAKTHRU`, and before
  any character. A read ended by a hang-up isn't probed: the console
  can't be made to drop; it comes from the manuals.

## The oracle test

`internal/corevms/probe143_test.go` replays the log on driven virtual
lines and compares the echo after each SEND, the bytes around a line end
reduced to one convention (A.7): NUL bytes dropped, a run of CR and LF
holding a LF one line end. `TestProbe143_dcl` replays the DCL cases whose
echo is the terminal driver's own; `TestProbe143_qio` makes each of
TTQIO's reads and compares its `#R`, `#T`, and `#X` lines too. Cases
whose bytes are DCL's own work (the re-prompt after an escape sequence,
RECALL's prompts, Ctrl/T, a TYPE, a subprocess) wait for DCL on a driven
terminal; Phase 150's oracle (`internal/multitest/opr150oracle_test.go`)
replays E01, G01, G02, and H02 at a multiuser govax's console.

The log holds two runs, both on OpenVMS V7.1: the first, all cases until
it stopped at R06 (TTQIO V1.0, before the leftover drain); the second,
I00 to R20 with TTQIO V1.1. The test reads the last run of each case.
