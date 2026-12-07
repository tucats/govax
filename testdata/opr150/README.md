# The Phase 150 probe: operators and users

These fixtures are `docs/planning/PHASE-150 - operators and users.md`'s
subtask 2 ("Probe cases"). They record, byte for byte, what VMS (V7.1,
the author's simh VAX) sends the console while REPLY, REQUEST, OPCOM,
SET BROADCAST, SET LOGINS, SHOW TERMINAL, Ctrl/T, and the `/NOTIFY`
notices are used: the messages' text, the bells, and how a message that
arrives while a line is being typed is shown and the line redisplayed.

The VAX permits one login, so everything is at the console, as SYSTEM.
Batch jobs, also SYSTEM's, are the second job: one asks the operator for
a reply, and the console answers it. Messages between two users'
terminals, and SHOW USERS with several users, rest on the manuals.

| File | What it holds |
| ---- | ------------- |
| `opr150.script` | The cases, typed by Phase 143's driver, `testdata/tt143/ttprobe.py` |
| `opr150.com` | The VMS side's setup: the terminal, the symbol `W`, and the files below copied or built in SYS$LOGIN |
| `spin.mar` | SPIN, an image that hibernates for five seconds, linked as `S.EXE` and `SPINNINGFORAVERYLONGTIME.EXE` (Ctrl/T while an image runs) |
| `replier.com`, `requester.com` | The subprocesses that send a REPLY and a REQUEST while a line is half typed (B09, B10, O11) |
| `opr150r.com` | The batch job that makes a REQUEST/REPLY (O08, O09) |
| `opr150bb.com` | The batch job that tries SET BROADCAST, SHOW BROADCAST, SHOW TERMINAL, and REPLY/ENABLE without a terminal (B12) |
| `opr150ok.com`, `opr150er.com` | The batch jobs that succeed and fail, for SUBMIT/NOTIFY (N01–N04) |
| `exchange.cmd` | The govax console script that builds the exchange volume |
| `vax/opr150.raw` | VMS's bytes, the log of the run (once run) |

## The log

`vax/opr150.raw` is every byte the VAX sent, with tt143's marker lines
(`#### CASE`, `#### SEND`, `#### TIMEOUT`, `#### STOPPED`, `#### END`);
see `testdata/tt143/README.md`. The batch jobs' logs are TYPEd into it,
each followed by a line `ENDMARK`.

Two statements were added to the driver for this probe. `WAITRE` waits
for a regular expression and keeps its groups. `SENDF` types keys with
`{1}` replaced by the first group. Cases O08 and O09 use them to answer
OPCOM's request by its number, which the script can't know in advance.

## What the run changes on the VAX

- In SYS$LOGIN (SYSTEM's home): the copied procedures, SPIN's object
  and two images, and the batch jobs' logs `OPR150*.LOG`.
- The console's settings are restored as the cases go: SET BROADCAST=ALL,
  SET TERMINAL/BROADCAST, the operator classes (REPLY/ENABLE, and
  REPLY/ENABLE=SECURITY), SET LOGINS/INTERACTIVE=64, the OPER and
  SECURITY privileges, SET NOCONTROL=T. Case Z99 shows them at the end.
  If your console was set otherwise before (another interactive limit,
  or operator classes other than all of them), set them back by hand.
- Case O12's REPLY/LOG starts a new operator log file,
  `SYS$MANAGER:OPERATOR.LOG`.
- Broadcasts with `/ALL` reach every terminal, and OPCOM's messages every
  operator terminal; on the simh VAX that is the console alone.

## Running it

On the Mac, from the repository root:

1. Build the exchange volume:

        rm -f testdata/disks/opr150-exchange.dsk
        go run ./cmd/govax --profile tbprobe --system-file none console < testdata/opr150/exchange.cmd

   It writes `testdata/disks/opr150-exchange.dsk` (local only, gitignored).

2. Start simh as you always do, but behind the driver, with this probe's
   script and log, in the same Terminal window:

        python3 testdata/tt143/ttprobe.py --script testdata/opr150/opr150.script --log testdata/opr150/vax/opr150.raw -- vax <your simh .ini>

   Until you press `Ctrl+\`, the driver passes everything through. At
   `sim>`, before booting, attach the exchange volume to a free RQ unit:

        sim> attach rq1 testdata/disks/opr150-exchange.dsk

   The steps below say `DUA1:`; use the unit you attached.

3. Boot, log in as SYSTEM at the console, check the batch queue, and set
   up:

        $ SHOW QUEUE SYS$BATCH
        $ MOUNT DUA1: OPR150
        $ @DUA1:[000000]OPR150

   SYS$BATCH must exist and be started (`START/QUEUE SYS$BATCH`, with the
   queue manager running) before you press `Ctrl+\`: SHOW QUEUE must not
   say "stopped". In the first run it was stopped, and case B12 waited
   until it was started by hand. OPR150.COM ends with SHOW QUEUE and a
   DIRECTORY of what it built, and you're at a `$ ` prompt in SYS$LOGIN.

4. Press `Ctrl+\`. The script runs on its own, about 10 minutes, typing
   and waiting; the batch jobs take most of it. Don't type meanwhile:
   your keys are dropped (`Ctrl+\` stops the script). It ends with
   `#### END`.

   If a case waits for something that doesn't come, the driver writes
   `#### STOPPED in id`, and your keys go through again: put things
   right by hand (a Ctrl/Y, a prompt; at O10, a REQUEST still waiting
   for its reply ends with Ctrl/C and then Ctrl/Z), get back to `$ `, and
   press `Ctrl+\` to go on with the next case. To begin at a case, give
   `--start id` before the `--`.

5. **By hand, after `#### END`** (the driver passes your keys through and
   still logs what the VAX sends): log out and in again, to see what the
   console keeps across a login.

        $ SET BROADCAST=NOMAIL
        $ REPLY/DISABLE=PRINTER
        $ LOGOUT

   Log in as SYSTEM again (the password isn't echoed, so it isn't in the
   log), then:

        $ SHOW BROADCAST
        $ REPLY/STATUS
        $ SET BROADCAST=ALL
        $ REPLY/ENABLE

6. Leave as you always do (DISMOUNT DUA1:, LOGOUT, then shut down or stop
   simh). The driver ends when simh does. To tidy SYS$LOGIN afterwards:

        $ DELETE SYS$LOGIN:OPR150*.*;*, REPLIER.COM;*, REQUESTER.COM;*, -
          SPIN.OBJ;*, S.EXE;*, SPINNINGFORAVERYLONGTIME.EXE;*

The log is `testdata/opr150/vax/opr150.raw`. The run of 2026-12-06 is its
only one: every case, B12's job log TYPEd after the steps by hand (the
queue had been stopped when B12 ran), and the steps by hand. The
`STATUS %X7FFEC964` lines carry no status (see the phase doc's A.11).
Each run is added to its end
(each starts with a `#### START` line); delete it first for a clean run.

Nothing the log holds comes from VMS's files: it is what the terminal was
sent, the probe's own text echoed, and VMS's messages.

## What the cases ask

- **S00**: SHOW BROADCAST and REPLY/STATUS as the run starts.
- **B, REPLY's messages and the broadcast classes.** B01 REPLY/USERNAME to
  one's own user at an empty prompt: the header that precedes the text,
  and REPLY's own notice (`/NOTIFY`, the default). B02 REPLY/TERMINAL to
  one's own terminal with `/BELL`. B03 `/ALL/URGENT/BELL`, B04
  `/ALL/SHUTDOWN/BELL`: their prefixes and bells. B05 REPLY with no
  qualifier, and `/USERNAME` with no name. B06 without OPER: REPLY to
  one's own user and terminal, `/ALL`, `/ENABLE`, `/STATUS`, and SET
  LOGINS with and without a value. B07 SET BROADCAST=NOGENERAL, B08 SET
  TERMINAL/NOBROADCAST: is a REPLY to oneself shown, and what does REPLY
  report? B09 a subprocess's REPLY arriving while half a line is typed;
  B10 the same with the cursor in the middle of the line. B11 SHOW
  BROADCAST after NONE, (NOALL,USER1), NOMAIL, and ALL. B12 a batch job's
  SET BROADCAST, SHOW BROADCAST, SHOW TERMINAL, and REPLY/ENABLE. B13
  `/NONOTIFY`. B14 REPLY to an idle terminal (TTA1:) and to a user who
  isn't logged in.
- **O, OPCOM and REQUEST.** O01 REPLY/ENABLE, O02 REPLY/DISABLE of two
  classes, O03 REPLY/STATUS: OPCOM's answers. O04 REPLY/ENABLE=SECURITY
  without SECURITY. O05 REQUEST with no reply asked; O06 to a class no
  terminal is enabled for; O07 after SET BROADCAST=NOOPCOM. O08 a batch
  job's REQUEST/REPLY answered by REPLY/PENDING and REPLY/TO; O09 one
  answered by REPLY/ABORT (each job's log shows the requester's side).
  O10 REQUEST/REPLY at the console, Ctrl/C, and Ctrl/Z to cancel. O11
  OPCOM's message arriving while half a line is typed. O12 REPLY/LOG,
  and the classes restored.
- **L, SET LOGINS.** L01 `/INTERACTIVE=5` and `F$GETSYI("IJOBLIM")`; L02
  `/INTERACTIVE` and no qualifier; L03 `=0` (any message about logins
  disabled), then 64 again.
- **T, SHOW TERMINAL.** T01 `/BRIEF`; T02 an idle unit; T03 a disk and a
  device that doesn't exist; T04 `/PERMANENT`.
- **C, Ctrl/T.** C01 in the middle of a typed line; C02 during WAIT; C03
  while an image runs, with a short and a long image name; C04 in a
  subprocess, before and after its own SET CONTROL=T, and while it runs
  an image; C05 after SET BROADCAST=NODCL; C06 after SET
  TERMINAL/NOBROADCAST.
- **N, notices.** N01 SUBMIT/NOTIFY of a job that succeeds, at an empty
  prompt; N02 its notice arriving while half a line is typed; N03 a job
  that fails; N04 after SET BROADCAST=NOQUEUE; N05 SPAWN/NOWAIT/NOTIFY
  after SET BROADCAST=NODCL; N06 SPAWN/NOTIFY without `/NOWAIT`.
- **Z99**: SHOW BROADCAST, REPLY/STATUS, and SET LOGINS as the run ends.
- **By hand** (step 5): whether the console's broadcast classes and its
  operator classes survive a logout and a new login.

Phase 143's log already holds Ctrl/T at an empty prompt (E01),
SPAWN/NOWAIT/NOTIFY's notice (G01, G02), and SHOW TERMINAL with no
qualifier (H02); this probe doesn't repeat them.

## The oracle test

`internal/multitest/opr150oracle_test.go`'s TestOpr150Oracle (the
phase's subtask 10) types `opr150.script` at a multiuser govax's
console, as the driver typed it, SYSTEM there with the procedures and
SPIN built in its home, SYS$BATCH started. What govax sends from each
SEND to the next is held to what VMS sent, once both are brought to one
convention (no NULs or carriage returns, GOVAX for SIMVAX, the times,
Ctrl/T's counts, the batch jobs' accounting, and the STATUS lines
masked). `oracleDifferences` lists each piece that still differs, with
its reason; B12's job log is held to the one TYPEd by hand after the
run. The same test replays tt143's E01, G01, G02, and H02.

To see govax's bytes, set `OPR150_LOG` to a file name when running the
test.
