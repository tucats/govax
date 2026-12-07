# The Phase 151 probe: what the multiuser program left unconfirmed

These fixtures are `docs/planning/PHASE-151 - multiuser close-out.md`'s
subtask 5 (its survey's S.3 and decision D.5). The phases of the
multiuser program, 141 to 150, each probed VMS (V7.1, the author's simh
VAX) and left some rules unconfirmed, listed in DEVIATIONS.md. This
probe asks VMS about those that one console session can settle, and
about SET PASSWORD, new in this phase. It records, byte for byte, what
VMS sends the console.

The VAX permits one login, so everything is at the console, as SYSTEM.
Batch jobs, also SYSTEM's, are the second job. The rules that need two
users logged in at once stay "from the manuals' examples".

The milestone's programs are in `milestone/`, with their own README;
they are not part of this probe.

| File | What it holds |
| ---- | ------------- |
| `mu151.script` | The cases, typed by Phase 143's driver, `testdata/tt143/ttprobe.py` |
| `mu151.com` | The VMS side's setup: the terminal, the symbols `W` and `LONGMSG`, and the programs, procedures, and `LONG151.TXT` in SYS$LOGIN |
| `ttidle.mar` | TTIDLE, a write and a timed read `$QIO` to TTA1:, an idle terminal unit (T01) |
| `callme.mar` | CALLME, linked `/DEBUG`, with a routine TWELVE that returns 12 (D01, D03) |
| `lspin.mar` | LSPIN, an image that computes until it is stopped; linked as `LSPIN.EXE` and, `/DEBUG`, as `LSPIND.EXE` (D02, D04) |
| `dbg151.com` | RUN CALLME with the debugger's commands as data lines (D01) |
| `term151.com` | Writes the process's terminal, priorities, mode, and owner (T09, T10) |
| `mu151pw.com`, `mu151pd.com` | Batch jobs that try SET PASSWORD, without and with data lines (P07) |
| `mu151r.com` | The batch job that makes a REQUEST/REPLY (O05, O07) |
| `exchange.cmd` | The govax console script that builds the exchange volume |
| `vax/mu151.raw` | VMS's bytes, the log of the run (once run) |

## Your password is safe

The P cases type `SET PASSWORD` at SYSTEM's console, but every old
password they give is one SYSTEM's can't be (`notmyold1`; the batch
job's `NOTMYOLD1`), so no case can change it. They ask only how SET
PASSWORD refuses: in what order it asks and checks, and with which
messages. If SYSTEM's password happens to be NOTMYOLD1, don't run the
P cases (`--start T01`).

A wrong old password at SET PASSWORD may count as a failed login for
VMS's break-in detection. Case Z99 shows SHOW INTRUSION; if it lists a
record for the console, it delays only the next failed logins, and
`DELETE/INTRUSION_RECORD` removes it.

## The log

`vax/mu151.raw` is every byte the VAX sent, with tt143's marker lines
(`#### CASE`, `#### SEND`, `#### TIMEOUT`, `#### STOPPED`, `#### END`);
see `testdata/tt143/README.md`. The batch jobs' logs are TYPEd into it,
each followed by a line `ENDMARK`. The passwords the P cases type are in
the log's `#### SEND` lines (they are not SYSTEM's), and not in what
the VAX sent, since SET PASSWORD echoes none.

## What the run changes on the VAX

- In SYS$LOGIN (SYSTEM's home): the programs (`TTIDLE`, `CALLME`,
  `LSPIN`, `LSPIND`, their objects), the copied procedures,
  `LONG151.TXT` (10,000 lines), `X151.DAT` (empty), and the batch jobs'
  logs `MU151*.LOG`. T02 may make `T02.TXT` if VMS lets RENAME of a
  terminal go through.
- DCL's recall buffer is erased (T05, T06), and holds T06's 300
  commands afterwards.
- The console's operator classes: O03, O06, and O07 disable and enable
  them again; O06 leaves SECURITY enabled again; Z99 shows them at the
  end.
- O09 sets the console's permanent width to 100. It is set back by hand
  (step 5).
- Broadcasts with `/ALL` (O08) reach every terminal, and OPCOM's
  messages every operator terminal; on the simh VAX that is the console
  alone.

## Running it

On the Mac, from the repository root:

1. Build the exchange volume:

        rm -f testdata/disks/mu151-exchange.dsk
        go run ./cmd/govax --profile tbprobe --system-file none console < testdata/mu151/exchange.cmd

   It writes `testdata/disks/mu151-exchange.dsk` (local only, gitignored).

2. Start simh as you always do, but behind the driver, with this probe's
   script and log, in the same Terminal window:

        python3 testdata/tt143/ttprobe.py --script testdata/mu151/mu151.script --log testdata/mu151/vax/mu151.raw -- vax <your simh .ini>

   Until you press `Ctrl+\`, the driver passes everything through. At
   `sim>`, before booting, attach the exchange volume to a free RQ unit:

        sim> attach rq1 testdata/disks/mu151-exchange.dsk

   The steps and the cases say `DUA1:`; if you attach another unit, use
   it in step 3, and change `DUA1:` in cases V01 and V02 of the script.

3. Boot, log in as SYSTEM at the console, check the batch queue, and set
   up:

        $ SHOW QUEUE SYS$BATCH
        $ MOUNT/SYSTEM DUA1: MU151
        $ @DUA1:[000000]MU151

   The volume is mounted `/SYSTEM`, not privately, so that cases V01 and
   V02 start from a device that no one has allocated. SYS$BATCH must
   exist and be started (`START/QUEUE SYS$BATCH`, with the queue manager
   running) before you press `Ctrl+\`. MU151.COM takes a minute or so
   (it writes LONG151.TXT), shows `LONGMSG is n characters`, and ends
   with SHOW QUEUE and a DIRECTORY of what it built; you're at a `$ `
   prompt in SYS$LOGIN. It may say `%DELETE-W-SEARCHFAIL` (no old logs).

4. Press `Ctrl+\`. The script runs on its own, about 15 minutes; T06's
   300 commands and the batch jobs take most of it. Don't type
   meanwhile: your keys are dropped (`Ctrl+\` stops the script). It ends
   with `#### END`.

   If a case waits for something that doesn't come, the driver writes
   `#### STOPPED in id`, and your keys go through again: put things
   right by hand, get back to `$ `, and press `Ctrl+\` to go on with the
   next case. To begin at a case, give `--start id` before the `--`.
   What might stop, and what to type:

   - **T01**: if TTIDLE's `$QIO` to TTA1: never completes, Ctrl/Y, then
     `STOP`.
   - **T06**: if `RECALL 255` or `RECALL 300` says the command isn't
     there, the case stops after it; just press `Ctrl+\`.
   - **D01**: if the debugger reads the terminal rather than the
     procedure's lines, the driver types EXIT after a minute; if a
     `DBG>` prompt is still there, type `EXIT`.
   - **D02**: if neither `DBG>` nor `$ ` comes after Ctrl/C, press
     Ctrl/Y, then type `EXIT`.
   - **O05**: if no request number shows, type `REPLY/STATUS`, answer
     the request with `REPLY/TO=n "o05 done"`, and go on.
   - **O07**: the job's request has no operator; the case deletes the
     job after 20 seconds, whatever became of it.

5. **By hand, after `#### END`** (the driver passes your keys through and
   still logs what the VAX sends): log out and in again, to see what the
   console keeps across a login, and a login's priorities.

        $ LOGOUT

   Log in as SYSTEM again (the password isn't echoed, so it isn't in the
   log). At the first prompt, before anything else:

        $ WRITE SYS$OUTPUT F$GETJPI("","PRIB"), " ", F$GETJPI("","PRI")
        $ SHOW TERMINAL
        $ SHOW TERMINAL/PERMANENT

   Then set the permanent width back (to 80, or to what S00's SHOW
   TERMINAL/PERMANENT showed at the start of the log):

        $ SET TERMINAL/PERMANENT/WIDTH=80

6. Leave as you always do (LOGOUT, then shut down or stop simh). DUA1 is
   dismounted already, by case V02. The driver ends when simh does. To
   tidy SYS$LOGIN afterwards:

        $ DELETE SYS$LOGIN:TTIDLE.*;*, CALLME.*;*, LSPIN.*;*, LSPIND.EXE;*, -
          DBG151.COM;*, TERM151.COM;*, MU151*.*;*, LONG151.TXT;*, -
          X151.DAT;*, T02.TXT;*

The log is `testdata/mu151/vax/mu151.raw`. Each run is added to its end
(each starts with a `#### START` line); delete it first for a clean run.

Nothing the log holds comes from VMS's files: it is what the terminal was
sent, the probe's own text echoed, and VMS's messages.

## What the cases ask

Each case names the DEVIATIONS.md entry (by phase) whose unconfirmed
rule it asks about.

- **S00**: SHOW TERMINAL, SHOW TERMINAL/PERMANENT, and REPLY/STATUS as
  the run starts.
- **P, SET PASSWORD (151).** P01 a wrong old password: does SET PASSWORD
  refuse it at once, or ask for the new password first (the driver
  answers a "New password:" prompt after 8 seconds)? With which message,
  facility, and severity, and what `$STATUS`? P02 the same, the new
  password too short (`ab`); P03 with a hyphen (`bad-pw1`); P04 the two
  new ones differing: if VMS asks for them before checking the old one,
  which check comes first? P05 Ctrl/Z at "Old password:". P06 Up at
  "Old password:": is anything recalled or shown? P07 SET PASSWORD in a
  batch job, without data lines and with them.
- **T, terminals (141, 143, 144).** T01 a `$QIO` write and timed read to
  TTA1:, a unit no one is logged in at (govax: SS$_DEVOFFLINE). T02 OPEN/WRITE of
  another idle unit, TTA2:, a WRITE to it, and RENAME of TTA2: and of
  TT: (govax: RMS$_IOP). T03 a character inserted 9 and then 11 columns
  from a line's end: is the move back 9 backspaces or `CSI 009 D`, and
  11 backspaces or `CSI 011 D`? (Phase 143's probe saw 7 backspaces and
  `CSI 010 D`.) T04 Ctrl/U on a line wrapped at width 40, at its end and
  with the cursor on the second row. T05 Up past the oldest recalled
  command. T06 300 commands, then RECALL/ALL: how many does DCL keep?
  RECALL 254, 255, and 300. T07 Ctrl/O, then Ctrl/O again during a
  TYPE: is "Output on" echoed? T08 Ctrl/Y during WAIT, the cursor at the
  left margin. T09 `F$GETJPI("","TERMINAL")` and the priorities in a
  subprocess spawned on the terminal (Phase 144's probe saw only one
  spawned with `/INPUT=NL:`). T10 the base and current priority at the
  prompt and in a procedure; step 5 asks them again at a login's first
  prompt.
- **V, volumes (148).** V01 ALLOCATE, a plain MOUNT, DISMOUNT: is the
  device still allocated? V02 a plain MOUNT (which allocates the
  device), DEALLOCATE while it is mounted, DISMOUNT: is it still
  allocated, and what does DEALLOCATE say then? V03 `COPY NL:` to a new
  file, and DIRECTORY/FULL of it (its record format and attributes). V04
  COPY to NL: with `/LOG`, of one file and of a wildcard.
- **D, the debugger (149).** D01 the debugger's commands read from a
  procedure's data lines: are they shown after `DBG>`? D02 Ctrl/C during
  GO: what the debugger says. D03 CALL of a routine that returns 12: is
  "value returned" shown? D04 `$STATUS` after Ctrl/Y and EXIT, and after
  Ctrl/Y and STOP (govax: SS$_CONTROLY).
- **O, the operator (150).** O01 REPLY/TERMINAL to TTA99:, which doesn't
  exist, and to NLA0:. O02 a REPLY of 600 characters (govax cuts it to
  511), if DCL lets a symbol and a command be that long: the symbol's
  length is shown first. O03 REPLY/DISABLE, then REPLY/ENABLE, with
  REPLY/STATUS after each: the "has been disabled" and "has been
  enabled" lines. O04 REPLY/TO a request that isn't outstanding. O05
  REPLY/STATUS with a batch job's request outstanding: how is it shown?
  O06 REPLY/DISABLE and /ENABLE with no keyword, without the SECURITY
  privilege: which classes? O07 a batch job's REQUEST/REPLY with no
  operator enabled: answered at once with "No operator coverage", or
  left waiting? O08 REPLY/ALL/URGENT/SHUTDOWN: whose header and bells?
  O09 SET TERMINAL/PERMANENT/WIDTH=100; step 5 logs out and in to see
  whether the console comes back at the permanent width.
- **Z99**: SHOW INTRUSION, REPLY/STATUS, and SHOW TERMINAL as the run
  ends.

## The oracle test

Subtask 6 writes it, once the log is in: it types `mu151.script` at a
multiuser govax's console, as the driver typed it, and holds what govax
sends to what VMS sent, as `internal/multitest/opr150oracle_test.go`
does for Phase 150's probe.
