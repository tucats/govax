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

## What VMS answered (run 2026-12-27)

Through the author's simh connection: 15 cases passed, in under a
minute. No run was long: VMS doesn't start the search over.

- **A handler that can't be called ends the search** (H1, H3, H4, H6).
  The call of the handler is an access violation in the search itself
  (reason 0, address 4, a PC in system space, 80000010), and that
  access violation goes straight to the last chance handler:

      %SYSTEM-F-ACCVIO, access violation, reason mask=00, virtual address=00000004, PC=80000010, PSL=03C00004

        Improperly handled condition, image exit forced.

  followed by the dump of the signal arguments, the stack, and the
  registers. No frame is searched for it. LOGH in CD209's frame, above
  the bad handler, is called for neither condition (H1); in H6 LOGH in
  the frame below is called once, for the divide by zero, and never for
  the access violation. The first condition's message isn't written.
  The image ends with `%X1000000C`, and its exit handler runs.
- **A handler that can be called and then faults** (H2, H5) is a
  condition raised in a handler, searched for as any is: the frames the
  first search looked at are passed over, LOGH in CD209's frame is
  called with the opcode fault at depth 1, and the traceback shows the
  divide by zero beneath it. As govax did.
- **A saved FP that names no frame** (F1) ends the walk, and the last
  chance handler gets the condition being searched for, the divide by
  zero. As govax did.
- **`$EXIT` on a stack written over** (X1, X2) ends the image with its
  status, and the exit handler runs. As govax does since Phase 209's
  subtask 1.
- **SYS$SRCHANDLER reached cold** (S01, S02) is an access violation in
  the search too (address 0 both times, PC 80599430), reported by the
  last chance handler in the same way; `%X1000000C`.
- **The handler at `^X7F7F7F7F`** (X4, and X3, the store through a
  pointer never set) can be called on VMS. A user-mode reference to any
  P1 address below the user stack makes the stack grow down to it (the
  Internals book's 16.2.1.3), so the handler's entry mask is a word of
  zeros in a new page, and its first instruction is a HALT, which in
  user mode is an opcode fault:

      %SYSTEM-F-OPCDEC, opcode reserved to Digital fault at PC=7F7F7F81, PSL=03C00000

        Improperly handled condition, image exit forced.

  The fault is in a handler, so its search passes over the frames
  already looked at and comes to the frame at `^X7F7F7F7F`, more zeros,
  where the chain ends. `%X1000043C`, and the exit handler runs. This
  is the report that opened the phase, message for message: govax's
  answer had been VMS's all along, up to the halt that followed it.
- **X3 damaged nothing.** DCL went on after it (Z99).

## What changed in govax

- An exception at SYS$SRCHANDLER itself, which is what the call of a
  handler that can't be read is, isn't searched for: it goes to the last
  chance vector's handler, if the program set one, whose answer is
  ignored, and then to the catch-all's action (`corevms/condition.go`,
  "An error in the search"). govax had started the search over from the
  frame of the first condition, came to the same handler, and so on
  until the user stack was used up: 37,436 messages from the report's
  program before it ended.
- SYS$SRCHANDLER reached with no dispatch at the stack pointer signals
  the same access violation, address 0 (`searchFailure`), where it had
  returned an error of govax's own.
- The dispatcher's other returns for what couldn't happen, which a
  program reaches by damaging the arrays on its own stack, are the
  access violations VMS's dispatcher would take (multitest's
  `TestDispatchRuined209`). One of them read a signal array by its
  count, which a handler can make four billion.

## The oracle

`internal/multitest`'s `TestCond209Oracle` (`cond209oracle_test.go`)
runs the probe itself at govax, as `govax probe` does through the
built-in `govax` connection, and compares each case's commands and
output with `vax/cond209.capture`, line for line, after
`cond209Normalize` has taken out what belongs to each system:

- a PC in the system's own code (VMS's dispatcher is in system space,
  govax's SYS$SRCHANDLER at the top of P1) and the PSL beside it, whose
  condition codes are the dispatcher's;
- the dump's "Stack contents" column, of which the count of lines is
  kept;
- the register dump's values: the registers a program hasn't loaded hold
  what each system's image startup left.

It runs twice. With paging on (`vax.sysgen.paging.enable`), as VMS has
it, all 14 cases match. With paging off, govax's default, the user
stack doesn't grow, so the handler at `^X7F7F7F7F` can't be read: X3
and X4 end as H1 does, with the access violation at 7F7F7F7F in place
of the opcode fault, which the test expects and checks.

## Unconfirmed

- The address of the access violation for SYS$SRCHANDLER reached cold
  is whatever VMS's search read from the stack; it was 0 both times, and
  govax's is always 0.
- A fault while the dispatcher continues a condition or unwinds (its
  arrays made unreadable by a handler) is treated at govax as an error
  in the search; the probe asked only about the call of a handler.
- What VMS's catch-all does with a signal array whose count a handler
  made senseless; govax reports an error in the search.
