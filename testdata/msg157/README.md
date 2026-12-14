# The Phase 157 probe: messages

These fixtures are `docs/planning/PHASE-157 - normalized messages.md`'s
subtask 2 (decision D.9). They record what VMS (V7.1, the author's simh
VAX) says when a command can't find, open, or create a file, is given a
file of the wrong kind, or is given a command DCL can't parse. The phase
replaces govax's invented messages for the same failures with these.

The VAX has no layered products, so FORTRAN and PLI aren't probed. Their
messages stay unconfirmed (FORT-F and PLIG-F, as the phase decided).

Everything runs at the console as SYSTEM, in the directory `[MSG157]` on
the exchange volume. One batch job, also SYSTEM's, shows the commands
that a batch job can't be prompted for.

| File | What it holds |
| ---- | ------------- |
| `msg157.script` | The cases, typed by Phase 143's driver, `testdata/tt143/ttprobe.py` |
| `msg157h.script` | Case H01, HELP/MESSAGE's lists, run in round 1 only |
| `cases.py` | The table of cases that `msg157.script` is generated from: edit it, then run `python3 testdata/msg157/cases.py` |
| `messages.script` | The same cases in the terminal scripts' language (Phase 178), written by hand from `cases.py`'s tables with procedures and FOR; termscript's `TestMSG157NewStyle` holds it to `msg157.script` by the keys each case types. Not run on VMS: the probe isn't to be run again |
| `msg157.com` | The VMS side's setup: the terminal, the symbols `W` and `STS`, and the files the cases use, in `[MSG157]` |
| `msg157b.com` | The batch job of case B01: commands missing a required parameter |
| `msg157h.com` | Case H01: each facility's messages, by HELP/MESSAGE, into `[MSG157.HELP]` |
| `exchange.cmd` | The govax console script that builds the exchange volume |
| `extract.cmd` | The govax console script that copies H01's lists back, after the run |
| `vax/msg157.raw` | VMS's bytes, round 1's log (2026-12-08; H01 was then part of `msg157.script`) |
| `vax/round2/msg157.raw` | Round 2's log, for the statuses (2026-12-08) |
| `vax/help/` | H01's lists (local only, gitignored: see below) |

## The log

`vax/msg157.raw` is every byte the VAX sent, with tt143's marker lines
(`#### CASE`, `#### SEND`, `#### TIMEOUT`, `#### STOPPED`, `#### END`);
see `testdata/tt143/README.md`. Every command is followed by `STS`, a
symbol that writes `$STATUS` and its message:

    STATUS %X10A3809C %LINK-F-OPENIN, error opening !AS as input

The condition value says which facility VMS gives a utility's shared
messages, and whether the message was already shown (the inhibit bit,
`%X10000000`).

## Round 1

Round 1 (2026-12-08) ran every case. Its faults, which round 2 fixes:

- `STS` gave F$FAO's `!XL` the string `$STATUS`, so every `STATUS` shows
  the string's address (`%X7FFEC964`). Its F$MESSAGE half is right.
- B01's log went to SYS$LOGIN, because a `/LOG_FILE` name without a
  directory is put there, and the job had ended before SYNCHRONIZE
  looked for it. The log isn't in round 1.
- D08's `COPY "T.TXT Y.TXT` is one parameter on VMS, and DCL prompted
  `_To:`. The script stopped there (`#### STOPPED in D08`), and the
  author typed Ctrl/Z.
- DTSS's OPCOM messages arrived during F13.

The phase doc's "What VMS showed" has what round 1 found.

## Round 2

The same cases, without H01. On the Mac, rebuild the exchange volume
(step 1 below: `msg157.com` changed), then run the driver with round 2's
log:

    mkdir -p testdata/msg157/vax/round2
    python3 testdata/tt143/ttprobe.py --script testdata/msg157/msg157.script --log testdata/msg157/vax/round2/msg157.raw -- vax <your simh .ini>

Then steps 3 to 5 as for round 1. MSG157.COM now sets
SET BROADCAST=NOOPCOM, and case Z99 sets BROADCAST=ALL again. Step 6
isn't needed.

Round 2 ran on 2026-12-08, every case without a stop. Its OPCOM
messages all came after case Z99.

## H01's lists

HELP/MESSAGE's lists are the text of VMS's message help database, so
they stay on this machine (`.gitignore`). The phase cites a message
from them where it uses one. If H01's statuses show that a facility
alone (no search string) didn't list the facility's messages, compare
`LINK_OPENIN.TXT`, a search for the word OPENIN, and rerun H01 alone
(`msg157h.script`) with `msg157h.com` changed to give a search string.

In round 1, `/BRIEF` worked and a facility alone listed its messages.
The database has no facility COPY, APPEND, DELETE, PURGE, TYPE, DIRECT,
or SHR: the utilities' shared messages (OPENIN and the rest) are in none
of the lists. `extract.cmd` names the copies `LINK.TXT;1` (a govax bug
the phase doc lists); rename them without `;1`.

## What the run changes on the VAX

- On the exchange volume: `[MSG157]` and its files, the batch job's log
  `MSG157B.LOG` (from round 2), and `[MSG157.HELP]`. Round 1's batch log
  is `SYS$LOGIN:MSG157B.LOG`; delete it when you like.
- SET BROADCAST=NOOPCOM while the cases run (round 2), and
  SET BROADCAST=ALL at the end.
- The terminal's width is set to 132, so long messages aren't wrapped.
  Set it back with `SET TERMINAL/WIDTH=80` afterwards if you like.
- The commands that fail name only devices that don't exist
  (`NOSUCHDEV:`, `DUA999:`). MOUNT, DISMOUNT, and INITIALIZE are used only
  on them. SUBMIT and PRINT name only files that don't exist.

## Running it

On the Mac, from the repository root:

1. Build the exchange volume:

        rm -f testdata/disks/msg157-exchange.dsk
        go run ./cmd/govax --profile tbprobe --system-file none console < testdata/msg157/exchange.cmd

   It writes `testdata/disks/msg157-exchange.dsk` (local only, gitignored).

2. Start simh as you always do, but behind the driver, with this probe's
   script and log, in the same Terminal window:

        mkdir -p testdata/msg157/vax
        python3 testdata/tt143/ttprobe.py --script testdata/msg157/msg157.script --log testdata/msg157/vax/msg157.raw -- vax <your simh .ini>

   Until you press `Ctrl+\`, the driver passes everything through. At
   `sim>`, before booting, attach the exchange volume to a free RQ unit:

        sim> attach rq1 testdata/disks/msg157-exchange.dsk

   The steps below say `DUA1:`; use the unit you attached.

3. Boot, log in as SYSTEM at the console, check the batch queue, and set
   up:

        $ SHOW QUEUE SYS$BATCH
        $ MOUNT DUA1: MSG157
        $ @DUA1:[000000]MSG157

   SYS$BATCH must exist and be started (`START/QUEUE SYS$BATCH`, with the
   queue manager running) before you press `Ctrl+\`, or case B01 waits.
   MSG157.COM ends with SHOW QUEUE, a DIRECTORY of what it built, and
   SHOW DEFAULT, which must be `DUA1:[MSG157]`. You're at a `$ ` prompt.

4. Press `Ctrl+\`. The script runs on its own: 226 commands, each
   followed by `STS`, then the batch job. It
   takes perhaps 15 minutes. Don't type meanwhile: your keys are dropped
   (`Ctrl+\` stops the script). It ends with `#### END`.

   If a case waits for something that doesn't come, the driver writes
   `#### STOPPED in id`, and your keys go through again. Put things
   right by hand (a Ctrl/Y, or Ctrl/Z at a prompt), get back to `$ `, and
   press `Ctrl+\` to go on with the next case. To begin at a case, give
   `--start id` before the `--`.

5. Leave as you always do (DISMOUNT DUA1:, LOGOUT, then shut down or stop
   simh). The driver ends when simh does.

6. Copy H01's lists back:

        mkdir -p testdata/msg157/vax/help
        go run ./cmd/govax --profile tbprobe --system-file none console < testdata/msg157/extract.cmd

Each run is added to the end of the log (each starts with a `#### START`
line); delete the log first for a clean run.

Nothing the log holds comes from VMS's files. It is what the terminal
was sent: the probe's own text echoed, and VMS's messages.

## What the cases ask

- **S00**: SHOW DEFAULT and SHOW DEVICE D as the run starts.
- **F, a file that isn't there** (F01 to F34). Each command is given a
  missing file in the default directory, then a file in a directory that
  doesn't exist (`[.NOSUCHDIR]`), then a file on a device that doesn't
  exist (`NOSUCHDEV:`): TYPE, COPY, APPEND, RENAME, DELETE, PURGE,
  DIRECTORY, DUMP, DIFFERENCES, SEARCH, CONVERT, ANALYZE/RMS_FILE,
  BACKUP's save set, EDIT/SUM, OPEN, `@`, SET FILE, SET SECURITY, SHOW
  SECURITY, CREATE/FDL, SET COMMAND, RUN, MACRO, LINK, LIBRARY/LIST,
  ANALYZE/OBJECT, ANALYZE/IMAGE, SUBMIT, PRINT; LINK's library and options
  file, MACRO's library, and LIBRARY/INSERT's module and library. F35 to
  F37: the second of two files is the missing one (TYPE, LINK, MACRO).
- **W01, wildcards that match nothing**, for thirteen commands.
- **O, an output that can't be created** (O01 to O20): an output in a
  directory that doesn't exist, then on a device that doesn't exist, for
  COPY, APPEND, RENAME, CONVERT, MACRO/OBJECT and /LIST, LINK/EXECUTABLE
  and /MAP, LIBRARY/CREATE, /EXTRACT, and /LIST, ANALYZE/OBJECT and
  /RMS_FILE's /OUTPUT, DIRECTORY, DIFFERENCES, and SEARCH's /OUTPUT,
  BACKUP's save set, OPEN/WRITE, DUMP/OUTPUT, and TYPE/OUTPUT.
- **K, files of the wrong kind.**
  - K01: LINK of text, of text named `.OBJ`, of an empty file, of a
    directory file, and of an image.
  - K02: LINK of a library with nothing to include, of a module the
    library doesn't have, of text and of an empty file as a library, of
    an options file with only a comment, of one with an unknown option,
    and with `/EXECUTABLE` and `/SHAREABLE` both.
  - K03: LIBRARY/LIST of text, of an empty file, and of a directory file
    as a library; `/ONLY`, `/EXTRACT`, and `/DELETE` of a module that
    isn't there; `/INSERT` of text and of an empty file as an object.
  - K04: ANALYZE/OBJECT of text and of an empty file; ANALYZE/IMAGE of
    text, of an empty file, and of an object.
  - K05: RUN of text, of an empty file, of an object, and of a directory
    file.
  - K06: MACRO of text that isn't MACRO, and of an empty file.
  - K07: SET COMMAND/OBJECT of text that isn't a command definition.
  - K08: MOUNT, DISMOUNT, and INITIALIZE of devices that don't exist.
- **D, DCL's own messages.** D01 an undefined symbol; D02 too many
  parameters; D03 a qualifier's missing value; D04 conflicting
  qualifiers; D05 an unknown qualifier; D06 unknown keywords (SET, SHOW,
  a qualifier's value, ON); D07 an unknown verb; D08 an unterminated
  string; D09 expressions that can't be evaluated (none, 1/0, a missing
  operand, an unclosed parenthesis, an unknown operator, a number too
  large, a bad hexadecimal number); D10 lexical functions (unknown,
  missing arguments, F$INTEGER of text). D30 to D35 run small procedures
  that fail: GOTO and CALL to labels that aren't there, RETURN without
  GOSUB, GOSUB nested too deeply, ENDIF without IF, and IF without THEN.
  IF without THEN is in a procedure because, typed at the prompt, DCL
  might prompt for the rest of the command.
- **B01, missing parameters**, in a batch job, which can't be prompted:
  COPY, COPY with one parameter, DEFINE, DIRECTORY/OUTPUT, LINK, MACRO,
  LIBRARY, RUN, TYPE, OPEN, SET DEFAULT, and an assignment with no value.
- **H01** (`msg157h.script`): HELP/MESSAGE's list of each facility's
  messages (above).
- **Z99**: SHOW DEFAULT as the run ends.

Protection (RMS$_PRV) and locks (RMS$_FLK) aren't repeated:
`testdata/prot93` and `testdata/shr155` hold them.

## The govax side

The script was run on govax before the VAX run (2026-12-08), with its
commands typed at a console with the exchange volume mounted as DUA1,
to check that every case ends at a prompt. That run also found bugs
that the phase doc lists (RUN of a directory file runs it, and IF
without THEN typed at the prompt swallows the following lines).

The oracle test that replays these cases against govax comes with the
phase's later subtasks. It holds govax's output to `vax/msg157.raw`
once both are brought to one convention (the volume's name, times, the
batch job's accounting).
