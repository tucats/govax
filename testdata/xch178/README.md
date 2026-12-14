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

## The oracle

None yet: the probe's answers set Phase 178's typed exchange (the
terminal's settings for RECEIVE FILE, the key delay for TYPE FILE into
CREATE) and the container exchange's MOUNT, and its subtasks 4 and 5's
tests hold govax to them.
