# The Phase 158 probe: LIBRTL's census and LIB$FIND_IMAGE_SYMBOL

These fixtures are `docs/planning/PHASE-158 - rounding out LIB.md`'s
subtask 1. govax's LIBRTL transfer vector is VMS 7.3's
(`vmsdef.ImageSymbols`), but probes run on VMS 7.1 (the author's simh
VAX). The probe answers two questions:

- **The census.** Which of 7.3's LIBRTL.EXE and LIBRTL2.EXE entries does
  7.1 have, and does each sit at the same place in its image? A routine
  7.1 has is built and held to 7.1's behavior. A routine only 7.3 has is
  built from the VSI manual and marked unconfirmed.
- **LIB$FIND_IMAGE_SYMBOL** (subtask 3). The manuals leave several of
  its rules open: what it signals for a symbol or image it can't find,
  whether it takes the 7.x flags argument, how it treats an image that is
  already active, a second call, a file name that is spelled differently
  or given by a logical name, and whether an image it activates runs its
  LIB$INITIALIZE routines.

The census asks LIB$FIND_IMAGE_SYMBOL itself, so if the routine doesn't
work as expected, the census shows that too.

| File | What it holds |
| ---- | ------------- |
| `gen.go` | Writes `l158n.mar` from `vmsdef.ImageSymbols`: `go run testdata/lib158/gen.go` |
| `l158n.mar` | The census's name table (written by `gen.go`): every universal symbol of 7.3's LIBRTL.EXE (305) and LIBRTL2.EXE (17), in transfer-vector order, and two names 7.3 lacks (`LIB$GET_LOGICAL`, `LIB$CVT_TIME`) |
| `lib158.mar` | The program: part C, the census; part B, cases B01 to B18 |
| `l158s.mar`, `l158s.opt` | L158S, a shareable image: a routine `SHR_ADD`, relocatable data `SHR_DATA` (12345), and a universal constant `SHR_ABS` (42) |
| `l158i.mar`, `l158i.opt` | L158I, a shareable image with one LIB$INITIALIZE routine, which adds one to the universal `INI_COUNT` and prints a line |
| `lib158.com` | The VMS side: makes `SYS$SYSDEVICE:[L158]`, builds everything, runs LIB158 to `LIB158.OUT`, and copies that back to the exchange volume |
| `lib158.script` | The session, typed by Phase 143's driver, `testdata/tt143/ttprobe.py` |
| `exchange.cmd` | The govax console script that builds the exchange volume |
| `extract.cmd` | The govax console script that copies `LIB158.OUT` back after the run |
| `vax/lib158.raw` | VMS's bytes, the log of the run (VMS V7.1, 2026-12-09) |
| `vax/lib158-vax.txt` | `LIB158.OUT` from the exchange volume |

## What it showed

7.1 has every one of the 322 symbols, each at 7.3's offset. The phase
doc's "Round 1's results" (V.1 to V.11) gives the rest.

## The output

Every call is made under a condition handler that records the first
condition signaled and unwinds, so a line shows both the status in R0
and any signal. `sig=n` gives n longwords of the signal array (the PC and
PSL are left out, since they differ between runs and systems), then those
longwords, padded with zeros to five.

- `C image name at xxxxxxxx`: the image has the name. The value is the
  symbol's offset from the image's reference symbol (`LIB$GET_VM` in
  LIBRTL, `LIB$CVT_DX_DX` in LIBRTL2), so it doesn't depend on where the
  image is mapped. In 7.3's vector these offsets are fixed, so a
  difference shows that 7.1 laid out its vector differently.
- `C image name R0=xxxxxxxx sig=...`: the image hasn't the name, or the
  call failed.
- `Bnn what it asks R0=xxxxxxxx sig=...`: a case of part B, followed by
  `  label: value` lines for what it found: a difference between two
  values (hex), or a value read through the symbol (decimal). The
  L158I case also prints `L158I SINIT: n arguments` if the image's
  initialization routine runs.

| Case | Asks |
| ---- | ---- |
| B01 | LIBRTL's LIB$GET_VM: LIBRTL is already active; is the value the address `G^LIB$GET_VM` gives? |
| B02 | A symbol LIBRTL hasn't: what is signaled? |
| B03 | An image that isn't there |
| B04, B05 | A device (`SYS$SHARE:LIBRTL`) or a file type (`LIBRTL.EXE`) in the file name: SS$_IVLOGNAM, as the manual says? |
| B06 | A lowercase symbol: uppercased? |
| B07 | The 7.x flags argument with LIB$M_FIS_MIXEDCASE (16): does 7.1 take five arguments, and is the lowercase name then not found? |
| B08 | L158S's `SHR_ADD`, found through `image-name` `SYS$DISK:[].EXE`, and called |
| B09 | `SHR_DATA`: its value, and its distance from `SHR_ADD` |
| B10 | `SHR_ABS`: a constant's value, not relocated? |
| B11 | `SHR_ADD` again: the same address? |
| B12 | `l158s` in lowercase: a second copy of the image (the manual: a lexically different name does that)? Setting B09's `SHR_DATA` to 99 shows whether they share it |
| B13 | `L158LOG`, a logical name for L158S's file, with the default `SYS$SHARE:.EXE`: found, and a further copy? |
| B14 | A symbol L158S hasn't |
| B15 | Two arguments only |
| B16, B17 | L158I: does activation run its LIB$INITIALIZE routine (its line, and `INI_COUNT`), and does a second call run it again? |
| B18 | MIXEDCASE with L158S's `shr_add` |

## Running it

On the Mac, from the repository root:

1. Build the exchange volume:

        rm -f testdata/disks/lib158-exchange.dsk
        go run ./cmd/govax --profile tbprobe --system-file none console < testdata/lib158/exchange.cmd

   It writes `testdata/disks/lib158-exchange.dsk` (local only,
   gitignored).

2. Start simh behind the driver, with this probe's script and log:

        python3 testdata/tt143/ttprobe.py --script testdata/lib158/lib158.script --log testdata/lib158/vax/lib158.raw -- vax <your simh .ini>

   Until you press `Ctrl+\`, the driver passes everything through. At
   `sim>`, before booting, attach the exchange volume to a free RQ unit:

        sim> attach rq1 testdata/disks/lib158-exchange.dsk

   The script says `DUA1:`. If you attach another unit, change
   `DUA1:` in `lib158.script`.

3. Boot, log in as SYSTEM at the console, and mount the volume:

        $ MOUNT DUA1: LIB158

4. Press `Ctrl+\`. The script runs `@DUA1:[000000]LIB158` and types
   `LIB158.OUT`. When it ends, log out and stop simh as usual.

5. Copy the output off the exchange volume:

        go run ./cmd/govax --profile tbprobe --system-file none console < testdata/lib158/extract.cmd

## What the run changes on the VAX

`SYS$SYSDEVICE:[L158]` and its files. Nothing else: the logical name
`L158LOG` is deassigned at the end.
