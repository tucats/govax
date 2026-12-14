# xch178 — what a probe's file exchanges rest on

Phase 178's probe (`docs/planning/PHASE-178 - running probes.md`, A.7),
run on VMS 7.1 on the author's simh VAX. It settles what `govax probe`'s
two file exchanges are built on, where neither the manuals nor the
records already in `testdata` say:

| Case | What it asks |
| ---- | ------------ |
| S00 | VMS's version and node; the disks |
| X01 | The exchange volume, attached by simh's startup file from its command line's argument (`attach rq1 %1`): is it DUA1: when VMS is up? `MOUNT/SYSTEM` of it; its directory; `DUMP/RECORD` of TYPEME.TXT, to show the bytes govax's COPY wrote |
| C50, C20, C10 | `ref.txt` typed into CREATE, a line at a time, at 50, 20, and 10 ms a key, then ended with Ctrl/Z: does DIFFERENCES find it the same as REF.TXT, the copy sent on the volume? Its longest record and size. Are keys lost at the faster rates? |
| L01 | A line of 300 characters typed into CREATE: is it one record of 300? |
| T01 | TYPE of TYPEME.TXT (tabs, trailing spaces, a form feed alone on a line, a line of 300 characters), between two marker lines, at the settings the probes run with (VT100, 80 columns) |
| T02 | The same after `SET TERMINAL/TAB/NOWRAP/FORM/WIDTH=255`: the bytes a typed exchange's RECEIVE FILE would read back |
| T03 | The same after `SET TERMINAL/NOTAB/WRAP/NOFORM/WIDTH=80` |
| M01 | The volume mounted `/SYSTEM` across a LOGIN as TESTER (Phase 177's LOGIN logs SYSTEM out first): does TESTER see it mounted? Then LOGIN SYSTEM again and DISMOUNT |

The script's CLEANUP logs back in as SYSTEM and restores the terminal's
settings; the connection's DISCONNECT then shuts VMS down.

| File | What it holds |
| ---- | ------------- |
| `xch178.script` | The cases, in the script language (USERS-GUIDE.md's chapter 14) |
| `ref.txt` | The file the C cases type: a tab, two tabs, an empty line, punctuation (with `<`), a line starting with `$`, a line of 130 characters |
| `typeme.txt` | The file the T cases TYPE. It has trailing spaces and a form feed; keep an editor from tidying them |
| `exchange.cmd` | The govax console script that builds the exchange volume, REF.TXT and TYPEME.TXT in `[XCH178]` |
| `copyout.cmd` | The govax console script that brings back the files the cases made |
| `vax/xch178.capture` | The run's capture (once it has been run) |
| `vax/c50.txt`, `c20.txt`, `c10.txt`, `l300.txt` | The files CREATE made, from the exchange volume |

## What the run changes on the VAX

- On the exchange volume: C50.TXT, C20.TXT, C10.TXT, and L300.TXT in
  `[XCH178]`.
- A login as TESTER (M01), and SYSTEM's again.

Nothing on the system disk changes. The terminal's settings are put
back by CLEANUP.

## Running it

On the Mac, from the repository root (simh runs there too, so the
volume's path below is from it):

1. Build the exchange volume, and make the capture's directory. Build
   it afresh before each run: a run leaves its files on it.

        rm -f testdata/disks/xch178-exchange.dsk
        go run ./cmd/govax --profile xchprobe --system-file none console < testdata/xch178/exchange.cmd
        mkdir -p testdata/xch178/vax

2. Beside your simh configuration, `vax.conf`, make `vax-xch.conf`: the
   same, with the exchange volume attached from the command line's first
   argument before the boot:

        attach rq0 /path/to/rq0-ra92.dsk
        attach rq1 %1
        boot rq0

3. Make the connection `xch178.connection` in your profile root's
   `connections` directory (`~/.govax/default_root/connections`): a copy
   of your `simh.connection` with its CONNECTION line `CONNECTION
   xch178`, and its TRANSPORT running `vax-xch.conf` with the volume's
   path after it:

        TRANSPORT COMMAND "/path/to/vax8600 /path/to/vax-xch.conf testdata/disks/xch178-exchange.dsk"

   It names `ACCOUNT TESTER` as well as SYSTEM (M01 logs in as TESTER;
   give TESTER a password you know first, if it hasn't one).

4. Run the probe:

        govax script --connection xch178 \
            --output testdata/xch178/vax/xch178.capture testdata/xch178/xch178.script

   govax asks for SYSTEM's and TESTER's passwords, then boots VMS, runs
   the cases (a few minutes; C10 types fastest), and shuts VMS down.

5. Bring the files back, with simh stopped:

        go run ./cmd/govax --profile xchprobe --system-file none console < testdata/xch178/copyout.cmd

6. By hand, one more question (A.7, 1): what simh does with `attach rq1
   %1` when no argument is given. Start `vax8600 vax-xch.conf` in a
   terminal window with nothing after it, note what simh writes at the
   attach and whether it boots, then leave it as you like (Ctrl/E and
   EXIT at `sim>` once VMS is up, or log in and shut down). Note it in
   the phase doc's progress log.

## The dry run on govax (2026-12-13)

Before the VAX run, the script ran at govax (`govax --script
testdata/xch178/xch178.script`, a fresh profile, the volume built by
`exchange.cmd` and mounted from its host file under IF TARGET GOVAX,
M01's LOGIN TESTER under IF TARGET VMS): every case's waits met, each
typed file the same as REF.TXT by DIFFERENCES and, copied out, by `cmp`
against `ref.txt`, L300.TXT one record of 300. That checks the script,
not VMS; what VMS does is the run's to say.

## What it found (the run of 2026-12-13)

All ten cases passed, the run unattended from the password prompt to
simh's `Goodbye`.

- **X01**: `attach rq1 %1` with the volume's path on simh's command line
  attaches it before the boot; VMS shows it as `SIMVAX$DUA1:`, an RD53,
  online and not mounted, and `MOUNT/SYSTEM DUA1: XCH178` mounts it.
  With no argument (step 6, by hand), simh writes `Too few arguments` at
  the attach line and boots all the same.
- **C50, C20, C10**: CREATE took REF.TXT whole at every rate:
  DIFFERENCES found no difference, and the copies brought back are
  `ref.txt` byte for byte (tabs, the empty line, `<`, the line of 130).
  10 ms a key loses nothing while a read is posted.
- **L01**: a line of 300 characters is one record of 300.
- **T01** (VT100, 80 columns: `Tab`, `Wrap`, `No Form`): tabs sent as
  tabs; the line of 300 wrapped at 80 with CR LF; the form feed sent as
  line feeds to the page's end (as Phase 177's milestone saw).
- **T02** (`/TAB/NOWRAP/FORM/WIDTH=255`): the file's bytes exactly: tabs,
  the trailing spaces, the form feed as `<FF>`, the line of 300 unbroken,
  each record ended by CR LF. These are a typed exchange's settings.
- **T03** (`/NOTAB`): tabs expanded to spaces to the next multiple of 8.
- **M01**: the volume mounted `/SYSTEM` stays mounted across LOGOUT and a
  login as TESTER, and again as SYSTEM; DISMOUNT then dismounts it. But
  TESTER can't read `[XCH178]` (`-RMS-E-PRV`): the directory govax's
  CREATE/DIRECTORY made has no world access, so an exchange must give
  its directories and files world access for a script that logs in as
  another account.

Set against the same script at govax, three differences were govax's
(Phase 178's subtask 3 fixed them):

- `SET TERMINAL/WIDTH=n` sends `<ESC>[?3h` (132-column mode) when n is
  over 80 and `<ESC>[?3l` when it isn't, then `<ESC>>`, before the
  prompt; govax sends neither.
- At a `/NOFORM` terminal, a form feed is sent as line feeds to the end
  of the page; govax sends the form feed.
- DUMP at an 80-column terminal shows 16 bytes a line (four longwords,
  `48435820 2D205458 542E454D 45505954 TYPEME.TXT - XCH 000000`); govax
  always shows 32, the 132-column form, and has no `/WIDTH`.

The rest differs as the console differs from a govax line (`_OPA0:` at
300 baud against `_TTA0:` at 9600) or by where the capture's breaks fall.

## The oracle

multitest's `TestXCH178Terminal` (Phase 178's subtask 3) runs the cases'
SET TERMINALs, X01's DUMP/RECORD, and T01 to T03's TYPEs at govax, with
TYPEME.TXT written as `exchange.cmd` writes it, and holds them to
`vax/xch178.capture`: SET TERMINAL's escape sequences byte for byte,
DUMP's 80-column lines and its second page, TYPE's lines under each
setting (T02's bytes exactly), and the line feeds a form feed is sent as
(DUMP's second heading a whole number of pages below its first, T03's
line after the form feed the first of a page). The rest of the probe's
answers set Phase 178's typed exchange (the terminal's settings for
RECEIVE FILE, the key delay for TYPE FILE into CREATE) and the container
exchange's MOUNT and protection, and the later subtasks' tests hold govax
to them.
