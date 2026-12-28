# The Phase 210 mode probe: DCL's mode and stacks, seen from a program

These fixtures are subtask 2 of `docs/planning/PHASE-210 - DCL in
supervisor mode.md`. On VMS, DCL runs in supervisor mode on a stack of
its own, and each image runs in user mode on a stack that lives as long
as the image. *VAX/VMS Internals and Data Structures* describes the
design, for a VMS older than 7.1; what a user-mode program can see of
it on VMS 7.1, and what VMS answers a program that pushes at it, this
probe asks (the author's simh VAX):

- what an image starts with: its PSL, the argument list it is called
  with, the call frames above its own, and what the stack below it
  holds after an image that wrote there;
- whether an image that ends with the T bit set leaves it set for the
  next image;
- where VMS 7.1 keeps the four modes' stacks (the book's addresses are
  an older version's);
- what user mode may do to the supervisor stack's pages: read them,
  write them, change their protection, create them anew, delete them;
- what CHMS and CHMU do with no change mode handler of the program's,
  and with one that `$DCLCMH` declared; whether that handler outlives
  its image;
- what `$ADJSTK` answers user mode about another mode's stack pointer;
- what `$EXIT` does about an exit handler that declares another, an
  exit handler that faults, and no stack to call a handler on;
- what Ctrl/Y does at an image that has disabled its ASTs, and at one
  with no stack; what `JPI$_ASTACT` shows while DCL holds an image at
  its Ctrl/Y prompt; that EXIT there runs the image's exit handlers and
  STOP doesn't.

| File | What it holds |
| ---- | ------------- |
| `mode210.probe` | The probe: its script, the files it sends (MODE210.COM and the two sources), the files it brings back (MD210.EXE, MD210.MAP), its capture |
| `mode210.script` | The cases, in the script language: S00 runs MODE210.COM, then a case for each run |
| `mode210.com` | The VMS side's setup, run by S00 in the probe's directory: the terminal, the symbols `ST` and `AST`, the programs assembled and linked, and the foreign commands `MD` and `MP` |
| `md210.mar` | MD210, the probe program: a foreign command, `MD case [address]` (its opening comment lists the cases and its output's lines) |
| `mp210.mar` | MP210, built only on VMS, linked with the system's symbol table: it shows the five longwords at `CTL$AL_STACK` and leaves the supervisor stack's first pointer in the symbol `MD_SSTK` |
| `vax/mode210.capture` | VMS's session, the capture `govax probe` writes (once it has been run) |
| `vax/md210.exe`, `vax/md210.map` | VMS's LINK's image of MD210 and its full map, brought back from the exchange volume |

## What the cases ask

Each case runs one image, then `ST`, which shows `$STATUS` and
F$MESSAGE's text for it, then SHOW TIME, which shows that the session
goes on. Every run of MD210 starts with three lines of what the image
found when it began, read before it calls anything: its PSL and the
count of its argument list; the number of call frames above its own and
the saved FP that ended the chain; and, of the 1536 longwords from 8192
to 2048 bytes below its frame, how many hold K1's pattern and how many
are zero. It declares an exit handler before anything else, and the
handler writes the status that the image's exit was given.

| Case | Question |
| ---- | -------- |
| P1 | MP210: where the kernel, executive, supervisor, and user stacks start |
| K0 | What an image starts with (K0 is no case of MD210's: the entry lines and a usage line) |
| K1 | The stack below the frame filled with `^XA5A5A5A5` |
| K2, K3 | The next two images: does either find the pattern? A user stack made anew for each image shows none |
| T1 | The T bit set, each trace trap continued by a handler, then `$EXIT`: the image ends with T set |
| T2 | The next image's PSL |
| A1, A2, A3 | `$ADJSTK`, by 0, of the supervisor stack pointer, the user stack pointer, and with the mode omitted |
| E2 | An exit handler that declares another exit handler: is the new one called in the same exit? |
| E3 | An exit handler that divides by zero, with the common one declared before it: is the common one still called, and with which status? |
| X5 | SP made 4, then a jump into `$EXIT`: is the exit handler called, and on which stack? |
| C2 | CHMU with no change mode handler: the condition, and its arguments |
| C3 | `$DCLCMH` declares a user-mode handler, then CHMU: the handler's call and the code it is given |
| C2B | CHMU in the next image: was the handler forgotten with its image? |
| Y1 | Ctrl/Y at an image that called `$SETAST` 0. `AST` at the prompt shows ASTACT and ASTEN; then STOP |
| Y2 | Ctrl/Y at an image whose SP is 4; `AST`; STOP |
| Y3 | Ctrl/Y, `AST`, CONTINUE, Ctrl/Y, EXIT: the exit handler's line |
| Y4 | Ctrl/Y and STOP: no exit handler's line |
| S1 | The highest page of the supervisor stack (the address P1 found): PROBER and PROBEW from user mode, then `$SETPRT` to UW, `$CRETVA`, and `$DELTVA` of the page, each for user mode |
| C1 | CHMS with no change mode handler of the program's: DCL's own handler receives it |
| C4 | CHMS after `$DCLCMH` declared a user-mode handler |
| Z99 | The session goes on |

## What the run changes on the VAX

- The exchange volume, which govax builds for the run and deletes once
  the files are back, is mounted `/SYSTEM` as DUA1: and dismounted at
  the end. The probe's directory on it, `[MODE210]`, gets the programs'
  objects and images and MD210's map.
- The process's symbols `ST`, `AST`, `MD`, `MP`, and `MD_SSTK`, and its
  terminal's width, 132, until it logs out.

Nothing on the system disk changes, and no privileges are needed but
SYSTEM's, for the mount and the system logical name `PROBE_DIR`. MP210
reads the system's symbol table, `SYS$SYSTEM:SYS.STB`, when LINK builds
it, and at run time reads five longwords of the process's own P1 space.

Every program runs in user mode. Three things to know before running
it:

- **S1 asks VMS to change DCL's own stack.** Each of the three services
  should refuse, since the pages belong to supervisor mode and the
  request is user mode's. If VMS carried one out, the process would
  lose DCL, and the session with it. The case is among the last for
  that reason: the cases before it are already in the capture, and
  logging in again is the whole recovery.
- **C1 and C4 hand DCL a CHMS it didn't ask for.** The book says DCL's
  change mode handler passes on a code it doesn't know to a handler of
  the image's, and otherwise reports it. They are last for the same
  reason as S1.
- **Y1 to Y4 loop until Ctrl/Y.** If VMS can't interrupt an image (Y1's
  has disabled its ASTs, Y2's has no stack), the case fails after a
  minute, and the script's RECOVER types Ctrl/Y and STOP. An image that
  neither can stop needs `STOP/IDENTIFICATION` from another process, or
  the simh console's halt.

## Running it

From the repository root, through your simh connection:

    go run ./cmd/govax probe --connection simh testdata/mode210

govax asks SYSTEM's password, builds the exchange volume, boots, runs
the cases, shuts down, and brings back MD210.EXE and MD210.MAP into
`vax/`; the session is `vax/mode210.capture`. `govax probe --check
testdata/mode210` loads it all without running anything. Through the
built-in `manual` connection, you start and leave VMS yourself, as
`testdata/exit175/README.md` describes.

## govax's dry run (2026-12-28, before the VAX run)

The probe ran at govax (build 1.3-1910 and the phase's branch) through
multitest's `TestMode210DryRun`, 25 cases passed. This is govax before
the phase's changes: DCL's stub in user mode, on the stack that the
image uses. What govax did, to compare with VMS's answers:

- **Every run**: `ENTRY PSL 03C00000 ARGS 0`, `ENTRY FRAMES 1 LAST
  FFFFDEAF`. The image is called with an empty argument list (VMS gives
  an image six arguments), from one frame whose saved FP is govax's
  sentinel.
- **K0, K1, K2, K3**: K0 found 1405 of the 1536 longwords zero and none
  with the pattern; K2 and K3 found all 1536 with K1's pattern. Each
  image runs on the stack that the one before it left.
- **T1, T2**: T1's handler continued 16 trace traps before the exit
  handler's line; T2's PSL is `03C00000`. The T bit is cleared by one
  of Phase 209's repairs, which this phase replaces with a PSL made
  anew for each image.
- **A1, A2, A3**: `$ADJSTK` answered `00000024`, SS$_NOPRIV, for every
  mode, the caller's own included.
- **E2**: EXH1, then EXH2 (declared during the exit), then the common
  handler, each with status 1.
- **E3**: EXHB's line, then the divide by zero's message and
  "Improperly handled condition, image exit forced." with the dump;
  `$STATUS` `%X10000484`. The common exit handler wasn't called.
- **X5**: nothing after `CASE X5`; `$STATUS` `%X1000000C`. No exit
  handler ran.
- **C2, C2B**: LOGH once, with SS$_CMODUSER (`00000424`), the code
  `00001234`, the PC, and the PSL; then the message with a traceback,
  and the exit handler with `10000424`.
- **C3**: `$DCLCMH` answered 1 with no previous handler; the handler
  was called once, with code 5.
- **Y1**: Ctrl/Y interrupted the image; `ASTACT 0 ASTEN 7`: no mode
  with an AST active, and user mode's ASTs disabled (the image's
  `$SETAST`). **Y2, Y3**: `ASTACT 0 ASTEN 15`. On VMS, DCL's Ctrl/Y
  prompt is inside a supervisor-mode AST, so ASTACT should show
  supervisor mode's bit.
- **Y3**: after EXIT, no exit handler's line: govax's EXIT at the
  Ctrl/Y prompt of an interrupted image sets `$STATUS` and leaves the
  image as it was. **Y4**: no exit handler's line.
- **S1**: at `7FFEDE00` (MODE210.COM's value, where the phase will put
  the supervisor stack's high end) user mode may read and write, and
  `$SETPRT`, `$CRETVA`, and `$DELTVA` each answered 1: today the page
  is an ordinary page of P1.
- **C1, C4**: LOGH once, with SS$_CMODSUPR (`0000041C`), the code, the
  PC, and the PSL; the message with a traceback; the exit handler with
  `1000041C`. C4's user-mode handler wasn't called.
- **P1**: MP210 isn't built at govax, which has no system symbol table.

## The oracle

None yet. Once VMS's answers are in `vax/`, the phase's subtask 10
holds govax to them with an oracle in `internal/multitest`, which
replaces `TestMode210DryRun`.
