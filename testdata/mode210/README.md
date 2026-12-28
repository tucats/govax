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
| `vax/mode210.capture` | VMS's session, the capture `govax probe` wrote |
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
multitest's `TestMode210DryRun`, which the oracle has since replaced: 25
cases passed. This is govax before the phase's changes: DCL's stub in user mode, on the stack that the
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

## What VMS answered (run 2026-12-28)

Through the author's simh connection, VMS 7.1: 25 cases passed, in
under a minute. DCL went on after every case (Z99).

- **The stacks** (P1). `STACKS kernel end 7FFE6A00 kernel 7FFE7800
  executive 7FFE9800 supervisor 7FFED800 user 7FEAC800`. Each stack
  ends where the next begins, so the kernel stack is 7 pages, the
  executive stack 16, and the supervisor stack 32, from `7FFE9800` to
  `7FFED800`. The Internals book's 16 pages that end at `7FFEDE00`, the
  system service vector, are an older VMS's: on 7.1 three pages lie
  between the supervisor stack and the vector. That the supervisor
  stack reaches all the way down to the executive stack's first pointer
  is the book's layout and not something the probe saw.
- **What an image starts with** (K0). `ENTRY PSL 03C00000 ARGS 6`,
  `ENTRY FRAMES 2 LAST 00000000`: user mode, every flag clear, six
  arguments, and two frames above its own, the second of which has a
  saved FP of 0.
- **A new user stack for each image** (K1 to K3). Every run found all
  1,536 longwords zero, the two after K1 included. Nothing of an image
  is left for the next.
- **The T bit doesn't outlive its image** (T1, T2). T1's handler
  continued 7 trace traps, and T2's PSL is `03C00000`. govax's 16 are
  the exit handler's own instructions, traced. On VMS the exit handler
  ran untraced: its call of LIB$PUT_OUTPUT alone is more than 7
  instructions of user mode. Which instruction of `$EXIT` leaves T
  clear, the probe doesn't show.
- **User mode can read the supervisor stack and can't change it** (S1).
  At `7FFED800`: `PROBE read 1 write 0`, and `$SETPRT`, `$CRETVA`, and
  `$DELTVA` each answered `000001EC`, SS$_PAGOWNVIO.
- **`$ADJSTK`** (A1 to A3) answered `00000024`, SS$_NOPRIV, for the
  supervisor stack, for the caller's own user stack, and with the mode
  omitted. As govax did.
- **A handler declared during the exit is called last** (E2). `EXH1`,
  then the common handler, then `EXH2`. `$EXIT` takes the list as it
  stands, calls those handlers, and then looks at the list again. govax
  called the new handler next, ahead of the one declared first.
- **An exit handler's fault loses the handlers still to be called**
  (E3). EXHB's line, the divide by zero's message, "Improperly handled
  condition, image exit forced." with the dump, and `%X10000484`. The
  common handler wasn't called. As govax did.
- **`$EXIT` with no stack** (X5) is two failures, one after the other.
  First an access violation in `$EXIT` itself, in user mode at a system
  PC (reason 04, a write, address 0, PC 8057CE67, PSL 03C00004),
  reported by the last chance handler, whose dump stops after its first
  heading. Then an opcode fault at `7FEAC396`, an address on the user
  stack, reported in full; the exit handler ran with that status, and
  `$STATUS` is `%X1000043C`. So `$EXIT`'s search for exit handlers runs
  in the caller's mode on the caller's stack, VMS gives an image whose
  stack pointer is useless a stack to end on, and what then runs is an
  accident of what that stack holds. govax ended the image with
  `%X1000000C`, with no message and no exit handler.
- **CHMU** (C2, C3, C2B). As govax did, line for line: SS$_CMODUSER
  with the code, the PC, and the PSL where there is no handler; the
  handler that `$DCLCMH` declared called once with code 5; and no
  handler in the next image.
- **CHMS reaches DCL, which answers and returns** (C1). No condition:
  `RETURNED R0 00038822`, which is CLI$_INVREQTYP, "invalid request
  type". DCL's change mode handler takes the code for a request it
  doesn't know, puts that status in R0, and the image goes on from the
  instruction after the CHMS. govax signaled SS$_CMODSUPR. **C4**: the
  same, and the user-mode handler wasn't called (`CMH calls 0`), since
  `$DCLCMH` from user mode declares a handler for CHMU. C4's `RETURNED
  R0 00000001` is not the CHMS's answer: MD210 writes the handler's
  line first, and that write leaves its own status in R0.
- **Ctrl/Y interrupts an image that has disabled its ASTs, and one with
  no stack** (Y1, Y2). At the prompt, `ASTACT 0`, with `ASTEN 7` in Y1
  (the image's `$SETAST`) and `15` in Y2. So no AST is active in any
  mode while DCL reads commands at its Ctrl/Y prompt: DCL's AST has
  ended by then, and DCL is in supervisor mode at its ordinary level
  with the image set aside. As govax showed.
- **STOP at the Ctrl/Y prompt** (Y1, Y2, Y4) runs no exit handler and
  leaves `$STATUS` `%X00000001`. govax kept the `$STATUS` of the
  command before.
- **EXIT at the Ctrl/Y prompt runs the image's exit handlers** (Y3):
  `EXITHANDLER status 00000980`, SS$_CLIFRCEXT, "CLI forced exit".
  `$STATUS` afterward is the one before EXIT (`%X00010001`, which the
  `AST` command's WRITE left), so EXIT with no status keeps `$STATUS`
  and the image's exit status doesn't replace it. govax ran no exit
  handler.

## What changed in govax

`docs/planning/PHASE-210 - DCL in supervisor mode.md` has the list (its
gaps G13 to G19, and Decision 12 for the stack's address). DCL runs in
supervisor mode on a supervisor stack where VMS 7.1 has it, in every
process, process 1 of a single-user govax included. Each image starts
in user mode on a new user stack, with a new PSL and six arguments.
`$EXIT` takes the exit handlers as VMS does. A CHMS reaches DCL's change
mode handler. Ctrl/Y is a supervisor-mode AST, EXIT at its prompt runs
the image's exit handlers, and STOP leaves SS$_NORMAL.

## The oracle

`internal/multitest`'s `TestMode210Oracle` (`mode210oracle_test.go`)
runs the probe at govax, as `govax probe` runs it, and compares each
case's output with `vax/mode210.capture` line for line. It runs five
times:

- at a single-user govax, where the probe runs in process 1 at the
  console's own DCL, with paging off and on;
- in a session of a multiuser govax, with paging off and on;
- in a session once more, with VMS's own image, `vax/md210.exe`, in
  place of the one that govax's MACRO and LINK build.

S00, the setting up, isn't compared: its lines are the system's version
and node name and a directory listing. SHOW TIME's answer is compared
by its form only, and so are the stack's contents and the registers in
a condition's dump, which hold each system's own addresses.

The differences that are expected are listed in the test, each with its
reason. A listed difference that no longer differs fails the test.

| Where | VMS | govax | Reason |
| ----- | --- | ----- | ------ |
| Every run of MD210 | `ENTRY FRAMES 2` | `ENTRY FRAMES 1` | VMS calls an image from two frames. govax's driver is one procedure. Both chains end with a saved FP of 0 |
| T1 | `TBITS 7` | `TBITS 2` | govax's `$EXIT` is one instruction, which clears the T bit. Which instruction of VMS's clears it, the probe doesn't show |
| The `AST` command | `ASTCNT 48` | `ASTCNT 50` | VMS's DCL has two ASTs outstanding against the limit of 50 while it reads commands. govax's DCL is Go and holds none of the quota |
| P1 | the `STACKS` line, then `$STATUS` `%X00000001` | no line, and `%X00010001` | MP210 is built only where the system has a symbol table, so at govax nothing runs, and `$STATUS` is what S00's WRITE left |
| X5 | two failures, and the exit handler called | the access violation's status, no message, no exit handler | The whole case. What VMS does depends on what the stack held |
