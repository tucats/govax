# The Phase 175 exit probe: what DEC C's exit does with its status

These fixtures are subtask 13 of `docs/planning/PHASE-175 - RTL
images.md`. govax's DECC$SHR had a transfer vector like VMS's, but its
DECC$EXIT returned to its caller instead of ending the image. Making it
end the image as VMS's does needed answers no manual on hand gives. This
probe asks VMS 7.1 (the author's simh VAX) by calling VMS's own C
run-time library as a black box:

- what condition value DECC$EXIT gives SYS$EXIT for each status:
  0, 1, values up to 255, values above, `%X10000002` (EXIT_FAILURE's
  value, by an unconfirmed account), and -1;
- what DECC$__POSIX_EXIT, exit compiled with `_POSIX_EXIT`, gives for
  the same; whether it makes C$_EXIT1 to C$_EXIT255, which VMS 7.1's
  DECC$SHR doesn't define as symbols;
- what DECC$_EXIT and DECC$__POSIX__EXIT, C's `_exit`, give;
- whether exit works in a program whose main routine isn't C's, without
  DECC$CRTL_INIT, and with it;
- the order things run on the way out: the routines DECC$ATEXIT
  registered (last first, by C's rules), and the image's $DCLEXH exit
  handlers; and whether `_exit`, or the main routine's return, runs the
  atexit routines.

It was first run on 2026-12-13 through Phase 143's driver, ttprobe.py
(below, "The first run"), and then became Phase 178's milestone: the
same cases in the terminal scripts' language, run by `govax probe`
(`docs/planning/PHASE-178 - running probes.md`, subtask 10).

| File | What it holds |
| ---- | ------------- |
| `exit175.probe` | The probe: its script, the files it sends (EXIT175.COM, EX175.MAR), the files it brings back (EX175.EXE, EX175.MAP), its capture |
| `exit175.script` | The cases, in the script language: S00 runs EXIT175.COM, then a case for each EX command, with `FOR` over each group's values |
| `exit175.com` | The VMS side's setup, run by S00 in the probe's directory: the terminal, the symbol `ST`, EX175 assembled and linked with a full map, and the foreign command `EX` |
| `ex175.mar` | EX175, the probe program: a foreign command, `EX routine value [options]` (its opening comment lists them and its output's lines). It assembles and runs on govax too |
| `vax/exit175.capture` | VMS's session, the capture `govax probe` writes (once it has been run) |
| `vax/exit175.raw` | VMS's bytes from the first run, ttprobe.py's log |
| `vax/ex175.exe`, `vax/ex175.map` | VMS's LINK's image of EX175 and its full map, brought back from the exchange volume |
| `ttprobe/` | The first run's files: its script (`exit175.script`, written by `genscript.py`), its `exit175.com`, and the console scripts that built the exchange volume and brought the files back (`exchange.cmd`, `copyout.cmd`) |

## What the cases ask

Each case runs EX once, then `ST`, which shows `$STATUS` and
F$MESSAGE's text for it. EX175 declares an exit handler before anything
else, and the handler writes the status the image's exit was given, so
the record shows both what reached SYS$EXIT and what DCL then did with it
(a message, or none if the inhibit bit is set).

| Cases | Question |
| ----- | -------- |
| E00–E11 | `exit(value)`, no DECC$CRTL_INIT: 0, 1, 2, 3, 4, SS$_ABORT, 255, 256, `%X10000001`, `%X10000002`, RMS$_FNF, -1 |
| E20–E23 | `exit` after DECC$CRTL_INIT: 0, 1, 2, `%X10000002` |
| P00–P06 | `exit` with `_POSIX_EXIT` (DECC$__POSIX_EXIT): 0, 1, 2, 255, 256, `%X10000002`, and 1 after DECC$CRTL_INIT |
| U00–U03 | `_exit`: 0, 1, 2, and 2 with two atexit routines registered |
| Q00–Q01 | `_exit` with `_POSIX_EXIT`: 1 and 2 |
| A00–A02 | two atexit routines: `exit(0)` without DECC$CRTL_INIT, `exit(2)` with it, and the main routine returning instead |
| R00–R02 | no C routine: the main routine returns 0, 2, `%X10000002`, to compare with what exit gives |

## What the run changes on the VAX

- The exchange volume, which govax builds for the run and deletes once
  the files are back, is mounted `/SYSTEM` as DUA1: and dismounted at
  the end. The probe's directory on it, `[EXIT175]`, gets EX175's
  object, image, and map.
- The process's symbols `ST` and `EX`, and its terminal's width, 132,
  until it logs out.

Nothing on the system disk changes, and no privileges are needed but
SYSTEM's, for the mount and the system logical name `PROBE_DIR`.

## Running it

From the repository root, through your simh connection (a copy of the
built-in `simh.connection` in your profile root's `connections/`,
which boots the VAX with the exchange volume attached as DUA1:, and
shuts it down at the end):

    go run ./cmd/govax probe --connection simh testdata/exit175

govax asks SYSTEM's password, builds the exchange volume, boots, runs
the cases, shuts down, and brings back EX175.EXE and EX175.MAP into
`vax/`; the session is `vax/exit175.capture`. `govax probe --check
testdata/exit175` loads it all without running anything.

Through the built-in `manual` connection, you start and leave VMS
yourself:

    go run ./cmd/govax probe --connection manual testdata/exit175

At its first prompt, start simh and attach the volume the prompt names
before booting (`attach rq1 FILE`), boot, and press `Ctrl+\` at
`Username:`. Start simh itself, not through a shell script that runs
it: in the first run through `manual`, a script that started simh
ended just after probe in, for no reason found, leaving simh running
with no terminal and the probe typing at the shell. The probe logs in and runs. At the end it hands you the
keyboard to leave VMS as you like; once simh has stopped, press
`Ctrl+\`, and the files come back.

## What VMS answered (run 2026-12-13)

- **exit and _exit** (DECC$EXIT, DECC$_EXIT): 0 is SS$_NORMAL; every
  other value is the exit status as it is. 1 stays 1 (success), 2 and
  `%X10000002` stay themselves, -1 reaches the exit handler as
  `FFFFFFFF`. Neither needs DECC$CRTL_INIT.
- **The POSIX forms** (DECC$__POSIX_EXIT, DECC$__POSIX__EXIT): only the
  status's low byte, n, counts (256 is 0, `%X10000002` is 2). 0 is
  SS$_NORMAL. Any other n is C$_EXITn, `%X0035A000` plus n times 8: for
  n = 1 an error with its message inhibited, `%X1035A00A`; for 2 to 255
  a success, `%X0035A011` to `%X0035A7F9`. F$MESSAGE names the facility,
  53, C, but has no text: "%C-E-NOMSG, Message number 1035A00A".
- **atexit** returns 0. Its routines run last first, and before an exit
  handler the program declared earlier. They run after exit, after
  `_exit`, and after the main routine's return: the library runs them
  from an exit handler of its own, declared when atexit is first called.
- **DECC$CRTL_INIT** returns 10.
- **DCL**: after an exit status of -1, `$STATUS` was `%X00038004`
  (%CLI-F-NOMSG), and no message was shown. That is DCL's rule, not the
  C library's, and one value doesn't show what it is.

## The second run, by govax probe (2026-12-14)

Through the author's simh connection, booted, run, and shut down with
no hands but SYSTEM's password, and then through `manual`: 36 cases
passed both times. `vax/exit175.capture` is the simh connection's run.
Every case's output is the first run's. EX175.EXE differs from the
first run's in 10 bytes, at offsets 37–40 and 153–158 of its header,
which look like LINK's times (where they fall, not decoded), and the
map only in its dates, LINK's statistics, its working set limit (512
pages, where the first run's had 812), and the command line.

## The oracle

`internal/multitest`'s `TestExit175Oracle` (`exit175oracle_test.go`)
runs the probe itself at govax, as `govax probe` does through the
built-in `govax` connection, twice: as it stands, EX175 built by govax's
MACRO and LINK; and with `vax/ex175.exe`, VMS's image of it, sent with
the probe's files (in a copy of the probe whose EXIT175.COM doesn't
build it) and running against govax's DECC$SHR. Each case's commands,
their output, and `ST`'s line must match VMS's record, but for E11's
`$STATUS` (DCL's rule for -1, above). The record is
`vax/exit175.capture` when there is one, and `vax/exit175.raw`, the
first run's, until then; the commands are the same in both (the first
run's `MK`, which it typed to wait for each command's end, left out).

## The dry run on govax (2026-12-13)

EX175 assembled, linked, and ran on govax before the VMS run. What govax
showed is the "before" picture:

- `EX E 0` and `EX E 2`: DECC$EXIT returns (`RETURNED R0 00000001`),
  and the image then ends with SS$_NORMAL whatever the status.
- DECC$ATEXIT, DECC$CRTL_INIT, and the POSIX entries signal
  `GOVAX-E-NOTIMPL`.
- `EX R 2` and `EX R 10000002`: the main routine's status reaches the
  exit handler and DCL unchanged.

## The first run, by ttprobe.py (2026-12-13)

`vax/exit175.raw`, `vax/ex175.exe`, and `vax/ex175.map` came from a run
by hand through Phase 143's driver, kept in `ttprobe/` as the record of
how they were made (ttprobe.py is retired; no new probe uses it):

1. `ttprobe/exchange.cmd` built `testdata/disks/exit175-exchange.dsk`
   with EXIT175.COM (`ttprobe/exit175.com`, which made `[EXIT175]` and
   the logical name `EXIT175_DIR`, and the symbol `MK`, whose output
   each step waited for) and EX175.MAR.
2. simh ran behind `testdata/tt143/ttprobe.py --script
   testdata/exit175/ttprobe/exit175.script --log
   testdata/exit175/vax/exit175.raw`, the volume attached as DUA1:.
3. Logged in at the console: `MOUNT DUA1: EXIT175`,
   `@DUA1:[000000]EXIT175`, then `Ctrl+\` to run the cases; Z99 set the
   default back and deassigned `EXIT175_DIR`.
4. With simh stopped, `ttprobe/copyout.cmd` brought EX175.EXE and its
   map back.
