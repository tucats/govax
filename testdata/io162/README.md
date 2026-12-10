# The Phase 162 probe: I/O counts

These fixtures are `docs/planning/PHASE-162 - IO counts.md`'s subtask 2
("The probe"). They record what each kind of terminal output adds to a
process's I/O counts on VMS (the author's simh VAX): F$GETJPI's BUFIO
and DIRIO, which Ctrl/T's `IO=` adds together. govax counted a command's
own reads, a program's `$QIO`s, and RMS's file I/O, but not Ctrl/T's
line, nothing DCL or a command govax does in Go writes at the
single-user console, and nothing `$BRKTHRU` writes.

| File | What it holds |
| ---- | ------------- |
| `io162.script` | The cases, typed by Phase 143's driver, `testdata/tt143/ttprobe.py` |
| `vax/io162.raw` | VMS's bytes, the log of the run (VMS 7.1, 2026-12-10) |
| `brk162.mar` | BRK162, the second run's program: `$BRKTHRUW` between `$GETJPIW`s |
| `io162b.script` | The second run's cases, written by `genscript.py` from `brk162.mar` |
| `genscript.py` | Writes `io162b.script`; run it after changing `brk162.mar` |
| `vax/io162b.raw` | VMS's bytes, the log of the second run (VMS 7.1, 2026-12-10) |

Nothing else is needed: case S00 types a small procedure, IO162MK.COM,
with CREATE, and runs it to make the files the TYPE cases type
(IO162A.TXT, 10 lines; IO162B.TXT, 20; IO162C.TXT, 60), all in
SYS$LOGIN.

The runs' numbers, and what they settle, are the phase doc's A.4 and
A.5; `multitest`'s `TestDrivenConsoleIOCounts` (the first run) and
`corevms`'s `TestBroadcast_ioCounts` (the second) hold govax's counts to
them.

## How each case measures

S00 defines a global symbol, `IO`, a command writing one line:

    BUFIO=n DIRIO=m

the process's two counts as the line is written. Each case types `IO`
before and after what it measures. `IO` itself adds what its command
line's read and its own line add: case C01's three `IO`s in a row
measure that, to subtract from the others.

| Case | What it measures |
| ---- | ---------------- |
| C01 | `IO` three times: what `IO` adds by itself |
| C02 | an empty line at the prompt |
| C03 | SHOW TIME: one line of DCL's own |
| C04 | WRITE SYS$OUTPUT: a line, then one longer than the terminal's width |
| C05 | SHOW LOGICAL/PROCESS: several lines of DCL's own (count them in the log) |
| C06 | DCL's error message (two lines) |
| C07 | INQUIRE: a prompt and a line read |
| C08 | TYPE (an image): 10 lines, 20 lines, 10 again |
| C09 | TYPE/PAGE of 10 lines, one screen |
| C10 | TYPE/PAGE of 60 lines at 24 lines a page, Ctrl/T at its screens' prompts |
| C11 | Ctrl/T twice at the prompt |
| C12 | Ctrl/T twice at a terminal set NOBROADCAST |
| C13 | Ctrl/T twice after SET BROADCAST=NODCL |
| C14 | REPLY to one's own terminal (`$BRKTHRU`), shown, then refused (NOBROADCAST) |
| C15 | REPLY to one's own terminal twice in a row |
| C16 | HELP/NOPAGE of two topics, each twice |
| C17 | HELP/PAGE of a topic that fits a screen |
| C18 | HELP/PAGE of a long topic, Ctrl/T at its screens' prompts, then Ctrl/Z |
| Z99 | tidy up |

## What the run changes on the VAX

- In SYS$LOGIN: IO162MK.COM and the three files, deleted again by Z99.
- The global symbol IO, deleted by Z99; the local symbols PG0, CT0,
  TT0, C07 stay until you log out.
- The terminal's page length is set to 24 for the TYPE/PAGE and
  HELP/PAGE cases and put back by Z99 (PG0); SET CONTROL=T is turned
  off again by Z99 unless it was on before (CT0). The terminal is set
  BROADCAST and SET BROADCAST=ALL at the start, and left so.

## Running it

On the Mac, from the repository root:

1. Start simh as you always do, but behind the driver, with this probe's
   script and log, in the same Terminal window:

        python3 testdata/tt143/ttprobe.py --script testdata/io162/io162.script --log testdata/io162/vax/io162.raw -- vax <your simh .ini>

   Until you press `Ctrl+\`, the driver passes everything through. No
   exchange volume is needed.

2. Boot, log in as SYSTEM at the console. You should be at a `$ `
   prompt in SYS$LOGIN (`SET DEFAULT SYS$LOGIN` if not).

3. Press `Ctrl+\`. The script runs on its own, about 3 minutes, typing
   and waiting. Don't type meanwhile: your keys are dropped (`Ctrl+\`
   stops the script). It ends with `#### END`.

   If a case waits for something that doesn't come, the driver writes
   `#### STOPPED in id`, and your keys go through again. The likeliest
   is a HELP/PAGE or TYPE/PAGE still waiting at a screen's prompt when
   the script typed `IO` (C10, C17, C18): press Return (or Ctrl/Z) until
   the `$ ` prompt is back, type `IO` and Return once by hand, so the
   log has the count, then press `Ctrl+\` to go on with the next case.

4. Leave as you always do (LOGOUT, then shut down or stop simh). The
   driver ends when simh does.

The log, `vax/io162.raw`, is every byte the VAX sent, with the driver's
marker lines (`#### CASE`, `#### SEND`, `#### TIMEOUT`, `#### STOPPED`,
`#### END`); see `testdata/tt143/README.md`.

## The second run: `$BRKTHRU` (subtask 2b)

The first run couldn't tell what `$BRKTHRU` adds: REPLY's own I/O hid
it (the phase doc's A.4). BRK162 calls `$BRKTHRUW` itself and measures
with `$GETJPIW` before and after, so nothing else counts. It finds its
terminal with `$GETDVIW` (TT's name). Between five measurements it does
nothing, then one `$BRKTHRUW` to the terminal (BRK$C_DEVICE), then two,
then one to the user SYSTEM (BRK$C_USERNAME), and then writes a line an
interval:

    BRK162 device once: BUFIO n DIRIO n STS 00000001 IOSB 0001 1 0 0

the counts' increases, the `$BRKTHRUW`'s status, and its IOSB: the
status word, then the terminals sent to, timed out, and refused. Last
comes `BRK162 ENDBRK`.

| Case | The terminal |
| ---- | ------------ |
| S00 | BRK162.MAR typed with CREATE, assembled, and linked |
| B01 | BROADCAST: the messages shown |
| B02 | NOBROADCAST: refused |
| B03 | SET BROADCAST=NOGENERAL: the class refused |
| B04 | BROADCAST again, to see the counts repeat |
| Z99 | BRK162's files deleted |

It leaves the terminal BROADCAST and SET BROADCAST=ALL. Run it as the
first, with this script and log, from the `$ ` prompt in SYS$LOGIN:

    python3 testdata/tt143/ttprobe.py --script testdata/io162/io162b.script --log testdata/io162/vax/io162b.raw -- vax <your simh .ini>

Typing the program takes about four minutes (a key every 0.05 seconds),
and the rest of the run about two. Don't type meanwhile. If a
case stops, get back to `$ ` and press `Ctrl+\`, as for the first run.

## A dry run on govax

The same script runs against govax, to check it before a VAX run (from a
scratch directory: with no volume mounted, govax's default directory is
the host's current directory, where S00 makes its files):

    cd <scratch directory>
    python3 <repo>/testdata/tt143/ttprobe.py --script <repo>/testdata/io162/io162.script --log dry.raw -- govax --profile tbprobe --system-file none console
