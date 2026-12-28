# The Phase 209 condition probe: handlers that can't be called

These fixtures are subtask 3 of `docs/planning/PHASE-209 - a process's
failure.md`. A program that writes over its own stack leaves call frames
whose handler longwords, saved frame pointers, and return addresses are
whatever it stored. What VMS's search for a condition handler does with
such frames, no manual on hand says. This probe asks VMS 7.1 (the
author's simh VAX):

- what the search does when a frame's handler can't be called: the
  address can't be read, or the procedure there faults on its first
  instruction; whether the frames above are still offered the first
  condition, the second, or neither; whether the search starts again
  from the frame the condition happened in, and so never ends but by
  running out of stack;
- what it does when a frame's saved FP names no frame;
- what `$EXIT` does when FP is zero, or its caller's frame has been
  written over, and whether exit handlers still run;
- what happens to a program that jumps to SYS$SRCHANDLER, the
  dispatcher's own entry, with no condition being dispatched;
- what happens to the program of the bug report that opened the phase:
  a store through a pointer that was never set, which writes over
  everything from its own frame up until the store faults.

| File | What it holds |
| ---- | ------------- |
| `cond209.probe` | The probe: its script, the files it sends (COND209.COM and the three sources), the files it brings back (CD209.EXE, CD209.MAP), its capture |
| `cond209.script` | The cases, in the script language: S00 runs COND209.COM, then a case for each run |
| `cond209.com` | The VMS side's setup, run by S00 in the probe's directory: the terminal, the symbol `ST`, the three programs assembled and linked, and the foreign command `CD` |
| `cd209.mar` | CD209, the probe program: a foreign command, `CD case` (its opening comment lists the cases and its output's lines) |
| `cs209a.mar`, `cs209b.mar` | Two programs of one instruction: a jump to SYS$SRCHANDLER, with the stack as the image's start left it, and with eight longwords of zero on it |
| `vax/cond209.capture` | VMS's session, the capture `govax probe` writes (once it has been run) |
| `vax/cd209.exe`, `vax/cd209.map` | VMS's LINK's image of CD209 and its full map, brought back from the exchange volume |

## What the cases ask

Each case runs one image, then `ST`, which shows `$STATUS` and
F$MESSAGE's text for it, then SHOW TIME, which shows that the session
goes on. CD209 declares an exit handler before anything else, and the
handler writes the status the image's exit was given. LOGH, its
condition handler, writes each call it gets (the condition, the signal
array, the mechanism array's depth and frame) and resignals; at its
ninth call it ends the image with SS$_ABORT, so that a search that
never ends does.

| Case | Question |
| ---- | -------- |
| H1 | CD209 (handler LOGH) calls MID (handler: address 4, which no mode can read), which calls INNER, which divides by zero. Is LOGH called, with which condition, at what depth? |
| H2 | The same, MID's handler a procedure that can be called and whose first instruction is an opcode reserved to DIGITAL: the fault happens in a handler's own frame |
| H3 | The bad handler (address 4) in the frame the condition happened in |
| H4 | H1 with no handler in CD209's frame: what the last handlers show |
| H5 | H2 with no handler in CD209's frame |
| H6 | H1, and the frame the condition happened in has LOGH too. LOGH is called first and resignals; the search comes to address 4. Does LOGH see the access violation, at depth 0 again (the search started over), and how many times? |
| F1 | CD209 (LOGH) makes its own frame's saved FP 4 and divides by zero: a frame chain that can't be followed |
| X1 | FP cleared, then `$EXIT` with status 1 |
| X2 | The frame of CD209's caller written over (20 bytes of `^X7F`), then `$EXIT` with status 1 |
| X4 | The same, then a divide by zero: the caller's frame names the handler `^X7F7F7F7F` |
| S01 | `RUN CS209A`: a jump to SYS$SRCHANDLER |
| S02 | `RUN CS209B`: the same over eight longwords of zero |
| X3 | Everything from CD209's frame up written over until the store faults |

## What the run changes on the VAX

- The exchange volume, which govax builds for the run and deletes once
  the files are back, is mounted `/SYSTEM` as DUA1: and dismounted at
  the end. The probe's directory on it, `[COND209]`, gets the three
  programs' objects and images and CD209's map.
- The process's symbols `ST` and `CD`, and its terminal's width, 132,
  until it logs out.

Nothing on the system disk changes, and no privileges are needed but
SYSTEM's, for the mount and the system logical name `PROBE_DIR`.

Every program runs in user mode and writes only what user mode may
write, so nothing it does should reach past its own process. Three
things to know before running it:

- **A run may take minutes.** If VMS starts the search over after a
  handler that can't be called (H1, H3, H4, H6, X4), the image ends
  only when the user stack can grow no more, which is at SYSTEM's
  paging file quota; until then it uses the paging file up to that
  quota. Each run has ten minutes; a case whose image hasn't ended by
  then fails, and the script's RECOVER types Ctrl/Y and STOP.
- **X3 is last** because it writes over whatever VMS keeps above the
  user stack that user mode can write. If that damages the process (DCL
  itself runs in it), the cases before it are already in the capture.
  Z99, after it, shows whether the session went on.
- **S01 and S02 need SYS$SRCHANDLER as a symbol LINK knows.** If VMS's
  LINK doesn't, the capture shows its warning in S00, the two images
  jump to address 0, and the cases answer nothing; that is harmless.

## Running it

From the repository root, through your simh connection:

    go run ./cmd/govax probe --connection simh testdata/cond209

govax asks SYSTEM's password, builds the exchange volume, boots, runs
the cases, shuts down, and brings back CD209.EXE and CD209.MAP into
`vax/`; the session is `vax/cond209.capture`. `govax probe --check
testdata/cond209` loads it all without running anything. Through the
built-in `manual` connection, you start and leave VMS yourself, as
`testdata/exit175/README.md` describes.

## govax's dry run (2026-12-27, before the VAX run)

The probe ran at govax (build 1.3-1898) through multitest's `RunProbe`,
15 cases passed. What govax did, to compare with VMS's answers:

- **H1, H3, H4, X4, X3**: nothing written after `CASE`, no exit
  handler's line, `$STATUS` `%X1000000C`. The call of the handler
  faulted, the search for that fault's handler started from the same
  frame and came to the same handler, and so on until the user stack
  was used up, when the image ended as one whose stack can't hold a
  condition does (`testdata/pg67`, part Q).
- **H6** shows the same loop from inside: LOGH's first call was the
  divide by zero at depth 0, and its next seven were the access
  violation (reason 0, address 4, PC 7FFEE118, which is
  SYS$SRCHANDLER) at depth 0, in the same frame; its ninth ended the
  image, `LIMIT`, with SS$_ABORT, and the exit handler ran.
- **H2, H5**: the reserved opcode fault in the handler was offered to
  LOGH once (H2: depth 1, CD209's frame), then reported with a
  traceback that shows the divide by zero beneath it, and the image
  ended with `%X1000043C`; the exit handler ran.
- **F1**: LOGH once (depth 0), then the divide by zero's message and
  "Improperly handled condition, image exit forced." with the dump of
  the signal arguments and registers; `%X10000484`; the exit handler
  ran.
- **X1, X2**: the exit handler's line with status 1, `$STATUS`
  `%X00000001`.
- **S01, S02**: the console's process showed govax's own text
  ("SYS$SRCHANDLER reached at SP ... with no condition being
  dispatched there") and `%X0000002C`; in any other process the image
  ends with SS$_BUGCHECK. Subtask 3 gives the case VMS's answer.

## What VMS answered

Not yet run.

## The oracle

To be written when VMS's capture is here: multitest's
`TestCond209Oracle`, running the probe at govax as `TestExit175Oracle`
runs `testdata/exit175`.
