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

| File | What it holds |
| ---- | ------------- |
| `ex175.mar` | EX175, the probe program: a foreign command, `EX routine value [options]` (its opening comment lists them and its output's lines). It assembles and runs on govax too |
| `exit175.com` | The VMS side's setup: the terminal, the symbols `MK` and `ST`, the directory `[EXIT175]` on the exchange volume and the logical name `EXIT175_DIR`, EX175 assembled and linked with a full map, and the foreign command `EX` |
| `genscript.py` | Writes `exit175.script`; run it after changing it |
| `exit175.script` | The cases, typed by Phase 143's driver, `testdata/tt143/ttprobe.py` |
| `exchange.cmd` | The govax console script that builds the exchange volume |
| `copyout.cmd` | The govax console script that brings the files back |
| `vax/exit175.raw` | VMS's bytes, the log of the run (once it has been run) |
| `vax/ex175.exe`, `vax/ex175.map` | VMS's LINK's image of EX175 and its full map, from the exchange volume |

## What the cases ask

Each case runs EX once, then `ST`, which shows `$STATUS` and
F$MESSAGE's text for it. EX175 declares an exit handler before anything
else, and the handler writes the status the image's exit was given, so
the log shows both what reached SYS$EXIT and what DCL then did with it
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

- On the exchange volume: `[EXIT175]`, with EX175's object, image, and
  map.
- The process logical name `EXIT175_DIR` and the symbols `MK`, `ST`, and
  `EX`, until you log out (case Z99 deassigns the logical name).

Nothing on the system disk changes, and no privileges are needed.

## Running it

On the Mac, from the repository root:

1. Build the exchange volume, and make the log's directory:

        rm -f testdata/disks/exit175-exchange.dsk
        go run ./cmd/govax --profile tbprobe --system-file none console < testdata/exit175/exchange.cmd
        mkdir -p testdata/exit175/vax

   It writes `testdata/disks/exit175-exchange.dsk` (local only,
   gitignored). The driver appends to its log, so move an earlier
   `vax/exit175.raw` aside before running again.

2. Start simh as you always do, but behind the driver, with this probe's
   script and log, in the same Terminal window:

        python3 testdata/tt143/ttprobe.py --script testdata/exit175/exit175.script --log testdata/exit175/vax/exit175.raw -- vax <your simh .ini>

   Until you press `Ctrl+\`, the driver passes everything through. At
   `sim>`, before booting, attach the exchange volume to a free RQ unit:

        sim> attach rq1 testdata/disks/exit175-exchange.dsk

   The steps below say `DUA1:`; use the unit you attached.

3. Boot, log in at the console, and set up:

        $ MOUNT DUA1: EXIT175
        $ @DUA1:[000000]EXIT175

   EXIT175.COM assembles and links EX175 and ends with a DIRECTORY of
   `[EXIT175]`, leaving you at `$ ` in EXIT175_DIR. Check that EX175.EXE
   and EX175.MAP are there.

4. Press `Ctrl+\`. The script runs on its own, a minute or two, typing
   and waiting. Don't type meanwhile: your keys are dropped (`Ctrl+\`
   stops the script). It ends with `#### END`.

   If a case waits for something that doesn't come, the driver writes
   `#### STOPPED in id`, and your keys go through again. Get back to
   `$ ` in EXIT175_DIR (a Ctrl/Y if EX175 hangs), and press `Ctrl+\` to
   go on with the next case. To begin at a case, give `--start id`
   before the `--`.

5. Leave as you always do (`DISMOUNT DUA1:`, LOGOUT, then shut down or
   stop simh). The driver ends when simh does.

6. Bring the files back, with simh stopped:

        go run ./cmd/govax --profile tbprobe --system-file none console < testdata/exit175/copyout.cmd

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

## The oracle

`internal/console`'s `TestExit175Oracle` (`exit175oracle_test.go`)
replays every case on govax twice: with EX175 as govax's MACRO and LINK
build it, and with `vax/ex175.exe`, VMS's image of it, running against
govax's DECC$SHR. Each case's output and `ST`'s line must match VMS's,
but for E11's `$STATUS` (DCL's rule for -1, above).

## The dry run on govax (2026-12-13)

EX175 assembled, linked, and ran on govax before the VMS run. What govax
showed is the "before" picture:

- `EX E 0` and `EX E 2`: DECC$EXIT returns (`RETURNED R0 00000001`),
  and the image then ends with SS$_NORMAL whatever the status.
- DECC$ATEXIT, DECC$CRTL_INIT, and the POSIX entries signal
  `GOVAX-E-NOTIMPL`.
- `EX R 2` and `EX R 10000002`: the main routine's status reaches the
  exit handler and DCL unchanged.
