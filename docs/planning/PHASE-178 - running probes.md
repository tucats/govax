# Phase 178 — running probes

**Status:** planned 2026-12-13 (subtask 1, this doc), from Phase 176's
Part D outline ("Phase 178 — running probes"). Part B's decisions are
recommendations; the author confirmed the four that most shape the
phase, Decisions 1, 3, 6, and 7, as recommended the same day (marked
confirmed).
"Where things stand", after the progress log, is the follow-up list.

Phase 176 made the script language, and Phase 177 the connections a
script reaches VMS by. A probe is still run by hand, though: build an
exchange volume with a govax console script, start simh behind
ttprobe.py, attach the volume at `sim>`, boot, log in, mount it, run the
setup procedure, press Ctrl/\, leave VMS, then copy the results off the
volume with a second console script. Phase 178 makes that one command,
`govax probe DIR`, through the developer's own connection, with a
password prompt as the only step left to the person. ttprobe.py is then
retired.

## Goal

- **`govax probe DIR …`**: each probe run in turn through the run's
  connection: connect, the probe's files sent, login, its script, its
  files brought back, disconnect. A probe's directory says what to send,
  what to run, and what to bring back, in a small file of its own; it
  names no host, simulator, or password. One password prompt at the
  start serves every probe in the run.
- **File exchanges**, a connection's choice behind one interface: a
  *container* (govax builds an ODS-2 volume holding the files, the
  connection attaches it, govax copies the results off it afterwards),
  and *typed* (text files typed into VMS through the terminal, results
  brought back by TYPE), which works over any terminal.
- **Probe records as cases**: one reader that gives a probe's record,
  a ttprobe `.raw` log or a capture, as its cases, so the oracles stop
  each splitting logs their own way; a converter from a ttprobe script
  to the script language.
- **The milestone**: exit175 rewritten in the script language and run by
  `govax probe` through the author's simh connection, booted, run, shut
  down, its files brought back, with no step by hand but the password;
  the same probe through the `manual` connection; its oracle replaying
  the same script at govax. msg157's cases rewritten with `FOR`. ttprobe.py
  kept for the records it made, used for no new probe.

## Part A — the survey (2026-12-13)

### A.1 What was read

Phase 176's Part D (the outline) and Part A (the survey of every probe
and its runs); Phase 177's doc (connections, LOGIN, CLEANUP, the probe
conn177, and the author's runs of subtask 8); termscript's `typefile.go`
(Phase 176's TYPE FILE), `connection.go`, and `ends.go` (the reserved
`EXCHANGE` words); `testdata/tt143/ttprobe.py`; the READMEs, exchange
and copy-out scripts of rtl175, exit175, and msg157; the oracles that
read `.raw` logs; `dclcmd/init_container.go` and `rms.InitializeContainer`;
`cmd/govax/historyvol.go` (cmd/govax reading and writing volume files
through `rms.Session`); the author's simh configuration
(`vax.conf`, two lines: `attach rq0 …ra92.dsk`, `boot rq0`).

### A.2 How a probe runs today

Every recent probe's README has the same six steps (rtl175's, exit175's):

1. `go run ./cmd/govax --profile tbprobe --system-file none console <
   testdata/X/exchange.cmd`: INITIALIZE/CONTAINER an RD53 in
   `testdata/disks/X-exchange.dsk` (gitignored), MOUNT it as DUA5, COPY
   the probe's `.com` and `.mar` files to `[000000]`, DISMOUNT.
2. `python3 testdata/tt143/ttprobe.py --script … --log vax/X.raw -- vax
   <ini>`; at `sim>`, `attach rq1 testdata/disks/X-exchange.dsk` by hand.
3. Boot, log in as SYSTEM, `MOUNT DUA1: X`, `@DUA1:[000000]X` (the setup
   procedure makes `[X]`, assembles and links, defines `X_DIR`).
4. Ctrl/\: ttprobe types the cases. On a wait not met the keyboard is
   the person's; Ctrl/\ goes on with the next case.
5. Leave by hand: DISMOUNT, LOGOUT, shut down or stop simh.
6. `… console < testdata/X/copyout.cmd`: MOUNT the container, COPY the
   results to `vax/` (`/BINARY` for images), DISMOUNT.

72 probe directories have an `exchange.cmd`; 17 probes' READMEs name ttprobe.py;
7 have a Python generator of their script (`genscript.py`, msg157's
`cases.py`). Steps 1, 2's attach, 3, 5, and 6 are what Phase 178
automates; 4 is what Phase 176 and 177 already give (cases, RECOVER,
the keyboard after an unrecovered failure, `--from`).

### A.3 The records and their readers

A ttprobe log is VMS's bytes between marker lines: `\n#### CASE id
title\n`, `\n#### SEND 'keys'\n`, `\n#### TIMEOUT …\n`, `\n#### END\n`.
The probes driven by a DCL procedure instead (sel139, cli142, dif116,
...) write their own `#### CASE id: title` lines with WRITE SYS$OUTPUT.
The readers of ttprobe logs:

- multitest's `oracleLog` (`opr150oracle_test.go`): each case's pieces,
  one per SEND, the last run of a case kept; used by the opr150, tt143,
  mu151, pwd153, run174, lbr155, shr155, and msg157 oracles. Beside it,
  `oracleReplay` types a ttprobe script at govax's console itself
  (SEND, WAIT, WAITOR, WAITRE and SENDF, SLEEP).
- console's `readProbeLog` (rtl175, exit175): steps per case.
- dclcmd's `probeCommands` and `readProbeLog` (prt161, dq164),
  symbiont's `probeEntries` (prt161), anldisk's oracle (ana163),
  dclshell's what159 oracles, termscript's `tt143_test.go`.

Each splits at the markers in its own way, then reads the case's bytes
for what its subsystem needs. A capture has the same parts (`# 12 CASE
X01 "…"`, each statement noted before its keys, `DecodeCapture` giving
the bytes back), so one reader can give either form as cases and
pieces.

`tt143_test.go`'s `tt143Convert` already turns a ttprobe script into the
script language (Phase 165's subtask 13), for tt143's DCL cases.

### A.4 Attaching a container

The container must be on a disk the VAX sees before VMS mounts it. With
simh there are three ways:

- **at boot, by the configuration**: a line `attach rq1 FILE` before
  `boot`. simh passes the arguments after a startup file's name on its
  command line to the file as `%1` to `%9`, so `vax8600 vax.conf
  /path/exchange.dsk` with `attach rq1 %1` in `vax.conf` attaches the
  run's container with no `sim>` step (unconfirmed for the author's
  simh, V4.0: the probe, A.7);
- **at `sim>` before BOOT**: CONNECT types `ATTACH RQ1 …` (the library's
  `simh` connection stops at `sim>` first);
- **while VMS runs**: Ctrl/E to `sim>`, ATTACH, CONTINUE. Ctrl/E is the
  forbidden key, and a unit appearing under a running VMS is a risk;
  not used.

So the connection, not govax, attaches the container, and needs only
its host path: `<$EXCHANGE>`, substituted in its TRANSPORT COMMAND and
its statements. On VMS, the exchange is mounted after the login. A
private MOUNT is dismounted when its process logs out, and a probe's
script may LOGIN as another account (Phase 177), so the exchange is
mounted `/SYSTEM` (SYSTEM's privileges) and dismounted at the end.

### A.5 A typed exchange

Phase 176's TYPE FILE types a host file a line at a time (each line on
govax once the session reads, on a blind terminal at SET KEYDELAY's
pace), refusing a line wider than the screen less two. Typed into
`CREATE file`, ended by Ctrl/Z, it sends a text file over any terminal:
a real VAX by telnet included. At simh's 50 ms a key, a 200-line MACRO
source of 40 characters a line is 8,000 keys, about seven minutes:
slow, but unattended.

Bringing a text file back is TYPE at VMS and the bytes between two
marker lines taken from the session's output. What the terminal driver
does to them depends on the terminal's settings: a tab expanded unless
`/TAB`, a long line wrapped unless `/NOWRAP`, a form feed turned into
line feeds unless `/FORM` (Phase 177's milestone saw the fill), and a
line's end written as CR LF. A binary file can't come back this way
without a decoder at VMS; DUMP's hex could be read back, but that is a
candidate, not planned.

### A.6 The govax side

- `rms.InitializeContainer` makes the container; `rms.Session`, as
  `historyvol.go` uses it, reads and writes its files, so `govax probe`
  builds and empties the exchange in-process, with no console script.
  Only `rms` touches a volume (CLAUDE.md), so a small package over `rms`
  does it.
- At TRANSPORT GOVAX, the container is mounted in govax by the same
  MOUNT the script types, govax's console taking a host container as a
  device; the probe runs the same there.
- multitest's `RunScript` and `CompareCapture` let an oracle run a
  probe's script at govax and compare captures case by case; a probe
  run there (files sent through the same exchange) makes the oracle the
  probe's own run.
- Phase 177 reserved `EXCHANGE` in a CONNECTION and `REQUIRES EXCHANGE`
  in a script.

### A.7 What the probe has to settle

1. simh's startup-file arguments: `vax8600 vax.conf FILE` with `attach
   rq1 %1`, the container seen as DUA1: and mounted; and simh's
   behaviour when the argument is missing (a probe run with no
   exchange).
2. CREATE fed by typed lines at 50, 20, and 10 ms a key: a tab, an empty
   line, a line of 132 characters, a line of 300; what CREATE echoes;
   whether keys are lost at the faster rates.
3. TYPE of a file of known bytes (tabs, a form feed, a line of 300
   characters, trailing spaces) under `SET TERMINAL/TAB/NOWRAP/FORM`
   and a wide `/WIDTH`, and under the defaults: what the session
   receives.
4. `MOUNT/SYSTEM` of the exchange surviving a LOGOUT and a LOGIN as
   another account; DISMOUNT of it afterwards.

### A.8 What isn't asked for

FTP or Kermit to a networked VAX; a binary sent or fetched over a typed
exchange (a DUMP reader, a decoder program); converting the ttprobe
probes' scripts (they are records, and their oracles keep replaying
them); several terminals in one script (Phase 177's candidate).

## Part B — decisions

**1. A probe is a directory with a `NAME.probe` file (confirmed).**
The file is in the script language, one block, as a connection is:

```text
! exit175.probe: Phase 175's exit probe.
PROBE exit175
    SCRIPT "exit175.script"
    SEND "exit175.com"
    SEND "ex175.mar"
    FETCH "EX175.EXE" AS "vax/ex175.exe" BINARY
    FETCH "EX175.MAP" AS "vax/ex175.map"
    CAPTURE "vax/exit175.capture"
    ACCOUNT SYSTEM
END PROBE
```

- `SCRIPT` (any number, run in order in one session; `NAME.script` if
  none), `SEND "host" [AS "VMSNAME"] [BINARY]` (any number), `FETCH
  "VMSNAME" AS "host" [BINARY]` (any number; wildcards in VMSNAME bring
  back every match into a host directory, as msg157's `*.TXT`),
  `CAPTURE` (`vax/NAME.capture` if none), and `ACCOUNT` (the account the
  exchange is mounted and emptied as; SYSTEM if none).
- The name is the directory's, as a connection's is its file's. Host
  paths are from the probe's directory. A BINARY line makes the probe
  need a container exchange (Decision 3).
- `govax probe DIR` finds the one `*.probe` in DIR (or is given the file);
  `govax probe --check DIR` loads it with its scripts and connection, as
  `govax script --check` does.

**2. The run's order, and its parts as statements.** Loaded, a probe is
one flat list, labelled as Phase 177's are:

1. the connection's CONNECT;
2. **probe in** (labels `exit175.probe:N`): `LOGIN account`, the
   exchange mounted (or the files typed in), the logical name `PROBE_DIR`
   defined for the probe's directory, `SET DEFAULT PROBE_DIR`;
3. the scripts, each with its CLEANUP;
4. **probe out**: `LOGIN account` (a no-op unless the script logged in as
   another), the typed files brought back, the exchange dismounted;
5. the connection's DISCONNECT;
6. after the transport has ended, the container's files copied out.

Probe out runs however the scripts ended, as CLEANUP does, so what a
failed probe made still comes back. Probe in and out call library
procedures (`probe.inc`'s `EXCHANGE_MOUNT`, `EXCHANGE_DISMOUNT`), which
a connection may replace as it replaces the login dialogs. The scripts
need no changes for a probe: they begin with `LOGIN SYSTEM`, already
done, and find their files in the default directory.

**3. Exchanges: `EXCHANGE CONTAINER "DUA1:"` or `EXCHANGE TYPED` in the
connection (confirmed).**

- **CONTAINER "device"**: govax builds an RD53-sized volume (or `BLOCKS
  n`), labelled `PROBES`, with each probe's files in `[NAME]`, in the
  profile root's `exchange/` directory. The connection attaches it its
  own way through `<$EXCHANGE>`, its host path (in TRANSPORT COMMAND and
  in its statements); VMS sees it as the device named, mounted
  `/SYSTEM` (A.4). After the transport has ended, govax copies the
  FETCH files off it and deletes it; if a fetch fails, the container is
  kept and a message names it.
- **TYPED**: each SEND typed into `CREATE` by TYPE FILE (BINARY refused
  when loading), into `SYS$LOGIN:[NAME]`; each FETCH by a new statement,
  `RECEIVE FILE "VMSNAME" INTO "host"`, which types the TYPE between
  markers and writes the lines between them to the host file. Like TYPE
  PASSWORD, RECEIVE FILE stands only in the library and a probe's
  generated lists, since it writes host files.
- A connection with no EXCHANGE line has none, and a probe with files
  is refused through it, with a message naming the need. The built-ins:
  `simh` CONTAINER "DUA1:" (its comment shows `attach rq1 %1`), `telnet`
  TYPED, `manual` CONTAINER "DUA1:" with the INTERACT naming the file to
  attach (today's way), `govax` CONTAINER, `ssh-govax` TYPED.
- `REQUIRES EXCHANGE CONTAINER` (or TYPED) in a script, for a script
  run by `govax script` that needs one.

**4. One container for a session.** Without `--keep-connected`, each
probe has a session of its own (connect, probe, disconnect) and a
container of its own. With it, every probe runs in one session, after
one CONNECT, with one container holding every probe's directory
(attached once, at boot), and DISCONNECT once at the end; refused for a
connection with `LOGINS 1` only when a probe needs a second login.

**5. Passwords once.** `govax probe` loads every probe and script first,
asks every account's password (Phase 177's `askPasswords`, the accounts
of all the lists), and only then connects. A probe that fails to load
stops the run before anything starts.

**6. Records as cases (confirmed).** termscript gains `ReadRecord(path)`,
giving a ttprobe `.raw` log or a capture as a `Record`: its cases in
order, each with its id, title, and pieces (the bytes after each SEND,
or after each statement that types keys), the last run of a case kept.
multitest's `oracleLog` and console's `readProbeLog` move onto it; the
other readers (A.3) move where they only split cases, keeping their own
reading of a case's bytes; the DCL-procedure logs aren't ttprobe's and
keep their readers. `tools/ttconvert` turns a ttprobe script into the
script language, from `tt143Convert` (SEND to TYPE or KEY, WAIT to WAIT
TIMEOUT, WAITOR to WAIT … ELSE, WAITRE and SENDF to WAIT MATCH and
`<$1>`, SLEEP), and tt143's test uses it. The ttprobe probes aren't
converted (A.8).

**7. The milestone is exit175 (confirmed).** Its 37 cases (236 lines of
ttprobe script) rewritten in the script language from ttconvert's
output, `genscript.py` replaced by `FOR` where it generated, with
`exit175.probe` (EX175.EXE and its map come back, so CONTAINER). The
author runs `govax probe testdata/exit175` through their simh
connection, and again through `manual`; `TestExit175Oracle` reads the
capture through `ReadRecord` when it is present (the `.raw` otherwise)
and replays the script at govax with the probe's own lists. rtl175 is
the larger alternative (debugger sessions, 214 lines). msg157's 85 cases
are rewritten with FOR from `cases.py`'s tables, held to the old script
by their keys, as `TestEDT172NewStyle` holds edt172's; it isn't re-run.

**8. ttprobe.py retired.** It stays in `testdata/tt143` with the records
it made, and their READMEs keep how they were run. VAX-VMS-INTERNALS.md's
12.4 is rewritten for one driver: a new probe is a directory with a
`.probe`, a script, and its files, run by `govax probe`. govax script
already has what ttprobe offered (the keyboard after an unrecovered
failure, `--from`).

**9. Messages and options.** New govax messages for a probe's load, its
exchange, and its fetch (`GOVAX_PROBE…`), by `vmserrors.DefineMessage`;
`govax probe` takes `--connection`, `--keep-connected`, `--case`,
`--from`, `--check`, and `--expand`. No new configuration key is
expected; if one is, it goes in `configKeys` and `HELP CONFIGURATION
KEYS`.

## Part C — subtasks

1. **The survey and plan** (this doc; done 2026-12-13).
2. **The probe** (A.7; `testdata/xch178`; done 2026-12-13): simh's `%1` attach, CREATE
   fed by typed lines, TYPE's bytes under the terminal's settings, and
   MOUNT/SYSTEM across a LOGIN; run with `govax script --connection
   simh` and a container made by hand. Needs the author.
3. **The probe's deviations** (found by subtask 2; done 2026-12-13): SET TERMINAL/WIDTH's
   132-column mode sequences, a form feed sent as line feeds to the
   page's end at a `/NOFORM` terminal, DUMP's 80-column form and
   `/WIDTH`; tests held to `vax/xch178.capture`.
4. **The manifest**: `NAME.probe` parsed (`termscript/probe.go`),
   loaded with its scripts and connection, `govax probe --check` and
   `--expand`; tests (done 2026-12-13).
5. **The container exchange**: the connection's `EXCHANGE` line,
   `<$EXCHANGE>`, the container built and emptied over `rms`,
   `probe.inc`, probe in and out, MOUNT/SYSTEM, TRANSPORT GOVAX, and
   `REQUIRES EXCHANGE`; tests at govax (done 2026-12-13).
6. **The typed exchange**: SEND by TYPE FILE into CREATE (the width
   rule for a wide terminal), `RECEIVE FILE`, the terminal settings
   from the probe; tests on the fake terminal and at govax (done
   2026-12-13).
7. **`govax probe`**: the run (the passwords once, each probe's
   session, `--keep-connected`, `--case` and `--from`, captures and
   fetched files, the summary, messages); multitest's `RunProbe` for
   oracles; tests (done 2026-12-13).
8. **Records as cases**: `ReadRecord`, the oracles moved onto it, and
   `tools/ttconvert` with tt143's test on it (done 2026-12-13).
9. **msg157 with FOR**: the cases rewritten, held to the old script's
   keys (done 2026-12-13).
10. **The milestone**: exit175 in the script language with its
   `.probe`, its oracle on the capture and the probe's lists; the
   author's runs through simh and `manual`; ttprobe.py retired. Needs
   the author (done 2026-12-14).
11. **Documentation**: USERS-GUIDE.md's chapter 14 (a section on probes,
    and the EXCHANGE line in 14.11), VAX-VMS-INTERNALS.md's 12.4,
    termscript's doc.go, CLAUDE.md's map, PLAN.md (done 2026-12-14).
12. **SCRIPTING.md** (added 2026-12-14 at the author's request):
    USERS-GUIDE.md's chapter 14, about a tenth of the guide, moved into
    `docs/SCRIPTING.md`, a document that stands alone ("everything about
    scripting": what scripts are for, to a user and in govax's
    development, the tutorial, the reference, connections, probes, and
    scripts as tests); chapter 14 cut to an introduction and a summary
    of the command lines, linking to it; the references to chapter 14
    elsewhere moved to it (done 2026-12-14).
13. **The author's hands-on check**: a probe of their own through their
    connection, `--keep-connected` over two probes, a probe that fails
    with its files still brought back (done 2026-12-14).
14. **The close-out** (done 2026-12-14).

## Progress log

### 2026-12-13

- Subtask 1, the survey and plan (done 2026-12-13): Part A from Phase
  176's Part D and survey, Phase 177's connections, ttprobe.py, the
  probes' READMEs and exchange scripts (72 probes build an exchange
  volume, 17 READMEs name ttprobe.py), the readers of ttprobe logs, govax's
  container code, and the author's simh configuration; Part B's nine
  decisions, four marked to confirm; Part C's twelve subtasks.

- The author confirmed Decisions 1 (`NAME.probe`), 3 (the two
  exchanges and the built-ins' choices), 6 (`ReadRecord`, ttconvert, the
  old probes left as they are), and 7 (exit175 the milestone, msg157 with
  FOR) as recommended.

- Subtask 2, the probe, prepared (2026-12-13; the run on the VAX
  pending): `testdata/xch178`, its script in the script language (ten
  cases: S00, X01, C50, C20, C10, L01, T01 to T03, M01, and a CLEANUP),
  `ref.txt` and `typeme.txt` (the bytes typed and typed back),
  `exchange.cmd` and `copyout.cmd`, and its README, which has the
  author make `vax-xch.conf` (`attach rq1 %1` before the boot) and an
  `xch178.connection` running it with the volume's path, then one step
  by hand (simh with no argument). CREATE_TYPED and TYPE_BETWEEN are
  procedures of the script; the key delay of a C case is a procedure's
  parameter in SET KEYDELAY.
  - A dry run at govax first, as Phase 176's A.6, 6 advises: the script's
    one mistake was govax's MOUNT of a host container (device and host
    file, no label), under IF TARGET GOVAX. Then every case's waits met;
    C50, C20, and C10 the same as REF.TXT by DIFFERENCES, and by `cmp`
    once copied out; L300.TXT one record of 300; TYPE's output between
    the markers, tabs and the form feed sent as they are at govax.

- Subtask 2, the probe (done 2026-12-13): the author ran it on the simh
  VAX by `xch178.connection` (simh's `vax-xch.conf` attaching the volume
  from `%1`), all ten cases passing, unattended from the password
  prompt to simh's `Goodbye`, and simh with no argument by hand. The
  record is `vax/xch178.capture` and the four files CREATE made; the
  README's "What it found" has the details. What it settles:
  - **A.7, 1**: `attach rq1 %1` attaches the run's container before the
    boot, VMS seeing it as DUA1:; with no argument simh writes `Too few
    arguments` and boots anyway, so one `vax-xch.conf` serves runs with
    and without an exchange. The library's `simh` connection's comment
    will show it (Decision 3).
  - **A.7, 2**: CREATE loses no key at 10 ms while a read is posted:
    TYPE FILE into CREATE at the connection's key delay is safe, and a
    typed exchange may lower the delay for its lines (subtask 6 chooses).
  - **A.7, 3**: `SET TERMINAL/TAB/NOWRAP/FORM/WIDTH=255` gives a file's
    bytes back exactly, each record ended by CR LF; RECEIVE FILE sets it
    and puts back what SHOW TERMINAL showed before.
  - **A.7, 4**: MOUNT/SYSTEM holds across LOGIN as another account; but
    the probe's directory needs world access for that account to read
    it, so the container exchange makes `[NAME]` and its files
    `W:RWED` (Decision 3; govax's choice, VMS having no say).
  - **Three of govax's differences** (subtask 3, added): SET
    TERMINAL/WIDTH's `<ESC>[?3h` or `<ESC>[?3l` and `<ESC>>`; a form feed
    as line feeds at a `/NOFORM` terminal; DUMP's 80-column form.
  - Subtasks 3 to 12 are now 4 to 13.

- Subtask 3, the probe's deviations (done 2026-12-13). The author gave
  leave the same day to go on through the phase, a commit a subtask,
  stopping at its end or when they are needed.
  - **A form feed at a /NOFORM terminal** (`corevms/outq.go`'s
    `formFeed`): line feeds to the next page's top, then a CR, the
    driver counting the rows it has sent since the page's top
    (`cursorState.line`: every line feed, the echo's and a wrap's
    included; a form feed sent under /FORM puts it at the top). Read
    from xch178 with Phase 172's F01 (edt172f) and the DUMPs in edt166:
    in every case VMS's line feeds were the page's length less the rows
    since its top, each record's leading LF counted, which Phase 172's
    survey, counting `a` and `b` apart, had missed. Where VMS's CR fell
    among them follows no rule the records show, and xch178's T01 sent
    one line feed more than govax's count gives (DEVIATIONS.md's new
    Phase 178 entry). At a page of 0 nothing is sent, as ana163's DUMP
    showed.
  - **SET TERMINAL's modes** (`dclcmd/terminal.go`'s
    `sendTerminalModes`): with /WIDTH, `CSI ? 3 h` over 80 columns and
    `CSI ? 3 l` otherwise, then ESC > (ESC = for /APPLICATION_KEYPAD,
    unconfirmed), unformatted, at a VT100 or later, as every SET
    TERMINAL in the captures since Phase 166 had them; none at an LA36
    (edt168), nor at mu151's console once /PERMANENT made it its
    permanent LA36 (mu151's O09#2, listed: govax's console's permanent
    set is a VT100's).
  - **DUMP** (`dclcmd/dump.go`): the 80-column form, 16 bytes a line,
    by default when SYS$OUTPUT is a terminal narrower than 132 columns;
    `/WIDTH=80` or `132` (grammar and HELP DUMP); pages of 60 lines, a
    record's lines moved whole to the next page, the form feed and the
    heading again, as xch178's X01 and ana163's DUMP/RECORD showed.
  - Tests: multitest's `TestXCH178Terminal` (the probe's SET
    TERMINALs, X01's DUMP, and T01 to T03's TYPEs held to the capture,
    and the form feeds' rows on both), corevms's `TestFormatFormFeed`,
    console's `TestDumpWidthAndPages`. Oracles moved with it: opr150's
    B08 and C06 and edt172f's F01 now match VMS and left their lists;
    `TestEDT172Milestone` compares L01 with govax's form feeds (its
    `formFeeds` work-around gone, `edt172Typed` reading a form feed's
    line feeds back); the for81 and prot93 oracles, VMS's batch logs,
    dump in the 132-column form; ADDUSER's transcript check passes over
    SET TERMINAL's ESC >.
  - USERS-GUIDE.md's DUMP, HELP DUMP, and DEVIATIONS.md (the Phase 143,
    150, and 172 items marked resolved) updated.
- **Subtask 4, the manifest (done).**
  - `termscript/probe.go`: `ParseProbe` reads a probe file's one PROBE
    block (Decision 1): SCRIPT, SEND "host" [AS "NAME.TYPE"] [BINARY],
    FETCH "NAME.TYPE" AS "host" [BINARY], CAPTURE, ACCOUNT, each
    mistake a `SyntaxError` at its line. Choices made there: a name at
    VMS is NAME.TYPE alone (no device, directory, or version; each part
    up to 39 characters), in capitals; a SEND's name is the host file's
    unless AS gives one, and two SENDs of one name are refused; a
    wildcard FETCH (`*`, `%`) needs a host path ending in "/"; the
    PROBE's name must be its directory's, when the file is named with
    one. `NeedsContainer` says whether a BINARY line asks for a
    container (subtask 5 refuses a typed exchange then).
  - `LoadProbe` loads the file, then each script by `ParseWith` with
    the run's options (connection, console, columns), the scripts read
    from the probe's directory by `LoadOptions.ReadFile`; a script that
    can't be read is an error at its SCRIPT line (line 1 for the
    default NAME.script). The connection, loaded with each script, is
    the first's.
  - `govax probe` (`cmd/govax/probe.go`, the grammar's new subcommand):
    a directory's one `*.probe` or the file named; several probes, each
    loaded before any runs; the connection as `govax script` finds it
    (`--connection`, `vax.script.connection`, `manual`). `--check` shows
    each script's warnings and `GOVAX-I-PROBECHECKED` (scripts,
    statements, warnings); `--expand` the CONNECT, each script's
    statements labelled with its file's name (`demo.script:1.2`), and
    the DISCONNECT. A mistake in the probe file is the new
    `GOVAX-F-PROBESYNTAX`, one in a script `SCRIPTSYNTAX`. A run
    without `--check` is refused until subtask 7. Probe in and out
    (Decision 2) join the expansion with subtask 5.
  - Tests: termscript's `TestParseProbe`, `TestParseProbeDefaults`,
    `TestParseProbeErrors`, `TestLoadProbe`, `TestLoadProbeErrors`;
    cmd/govax's `TestProbeCheck`, `TestProbeFind`,
    `TestProbeCheckErrors`.
- **Subtask 5, the container exchange (done).**
  - **The connection's EXCHANGE line** (`termscript/connection.go`):
    `EXCHANGE CONTAINER "DUA1:" [BLOCKS n]` (n from 1,000 to an RA92's
    2,940,951; an RD53's size when not given) or `EXCHANGE TYPED`, once.
    `<$EXCHANGE>` is the run's volume's host path
    (`LoadOptions.Exchange`), a name every line may substitute (the
    expander's `globals`, beside its scopes); in TRANSPORT COMMAND it is
    quoted for `/bin/sh`, and nothing at all with no volume, so simh's
    `%1` is left out and simh goes on, as xch178 showed. The command as
    written is `Connection.Written`, which `--check --library` shows,
    with the EXCHANGE.
  - **The built-ins** (Decision 3): `simh` CONTAINER "DUA1:" (its
    TRANSPORT ending `<$EXCHANGE>`, its comment showing `attach rq1
    %1`), `manual` CONTAINER "DUA1:" (its INTERACT naming the file to
    attach when there is one, by `IF "<$EXCHANGE>" EQ ""`), `govax`
    CONTAINER "DUA1:", `telnet` and `ssh-govax` TYPED.
  - **`REQUIRES EXCHANGE CONTAINER`** (or TYPED, `ends.go`): met by a
    connection whose EXCHANGE names it; otherwise a RequirementError
    saying what the connection has.
  - **Probe in and out** (`termscript/probe.go`): written by
    `probeText` from the connection's exchange as lines of the script
    language and expanded by the expander as a connection's blocks are
    (`LoadOptions.probe`, unexported; `expandProbe`), labelled
    `NAME.probe:N`, Source the probe file. In: `LOGIN account`,
    `EXCHANGE_MOUNT "DUA1:" "PROBES" "<$EXCHANGE>"`, `PROBE_DIRECTORY
    "DUA1:[NAME]"`; out: `LOGIN account`, `EXCHANGE_DISMOUNT "DUA1:"`.
    With no exchange, in is the LOGIN and out nothing. An error in them
    (an ACCOUNT the connection doesn't name, say) is the probe file's,
    at its PROBE line. Refused when loading: a probe with files through
    a connection with no exchange; a BINARY file through a typed one;
    any probe through a typed one until subtask 6.
  - **`library/probe.inc`**: EXCHANGE_MOUNT (`MOUNT/SYSTEM dev label`
    at VMS; at govax the container's host path, as govax's MOUNT takes
    it), PROBE_DIRECTORY (`DEFINE/SYSTEM PROBE_DIR`, `SET DEFAULT
    PROBE_DIR`), EXCHANGE_DISMOUNT (SET DEFAULT SYS$LOGIN, DEASSIGN/SYSTEM
    PROBE_DIR, DISMOUNT), and DCL_CHECKED (a WAIT FIRST for DCL's prompt
    failing on `-E-` or `-F-` before it). Loaded when a probe's steps
    are expanded, as vms.inc is for LOGIN, unless the connection or the
    script defines all three, in which case theirs are used (some
    without the rest is an error). Choices made, unconfirmed: PROBE_DIR
    a system logical name, like the /SYSTEM mount, so a LOGIN as
    another account keeps it; the volume mounted whenever the
    connection's exchange is a container, files or none; DCL_CHECKED's
    reading of an error as `-E-` or `-F-` in what comes before the
    prompt.
  - **`LoadedProbe.Run`**: the connection's CONNECT, probe in, each
    script with its CLEANUP (its cases offset among the session's by
    the runner's new `caseBase`, `Session.cleanup` split out of
    `Session.end`), probe out under Options.Abort however the scripts
    ended, DISCONNECT. A failed probe in runs no script; a script that
    ends doesn't stop the next unless the operator stopped the run or
    the session ended; a script's settings hold for those after it.
    Subtask 7 builds `govax probe`'s run on it. (Its capture's last
    line still says "script NAME.probe ended"; subtask 7's messages.
    *(Done in subtask 7: "probe NAME ended".)*)
  - **`internal/exchange`** (new, over `rms`): `Build` makes the volume
    (`rms.InitializeContainer`, label PROBES, RD53 unless BLOCKS),
    `[NAME]` for each probe and its sent files, both `W:RWED` laid over
    the defaults (Decision 3), a BINARY file by COPY's /BINARY;
    `Collect` copies a probe's fetches off it, a wildcard's matches
    into a host directory named NAME.TYPE in lower case (govax's choice,
    as the `vax/` directories name files), each failure joined into
    the error without stopping the rest.
  - **cmd/govax**: `govax probe --check` loads the connection first and
    gives a container connection's probes `<$EXCHANGE>` as
    `ROOT/exchange/NAME.dsk` (`exchangePath`, where subtask 7's run
    builds it); `--expand` shows probe in and out.
  - **multitest's `RunProbe`** (subtask 7's, made now for the tests at
    govax): the probe loaded with the built-in govax connection, its
    volume built in a temporary directory, `LoadedProbe.Run` at the
    driven console, its fetches copied into a directory the test gives.
  - Tests: termscript's `TestProbeSteps`, `TestProbeStepsErrors`,
    `TestProbeRun` (the fake terminal: the order, both scripts' cases,
    a failed MOUNT with probe out still run), the EXCHANGE errors in
    `TestConnectionErrors`, REQUIRES EXCHANGE in `TestRequires`,
    probe.inc in the library tests; `exchange`'s `TestBuildAndCollect`
    (text, binary byte for byte, wildcards), `TestCollectFailures`,
    `TestBuildFailure`; multitest's `TestProbeAtGovax` (MOUNT/SYSTEM of
    the host container on DUA1:, the script's files made in DUA1:[DEMO]
    by a procedure sent, DISMOUNT, the files fetched by name and by
    wildcard); cmd/govax's check tests with an exchange.
  - USERS-GUIDE.md's 14.11: the simh example's TRANSPORT and EXCHANGE,
    and an EXCHANGE row; the rest of the probe chapter is subtask 11's.
- **Subtask 6, the typed exchange (done).**
  - **The steps** (`probeText`): probe in is `LOGIN account`,
    `TYPED_DIRECTORY "NAME"`, and a `TYPED_SEND "NAME.TYPE" "host"` for
    each SEND; probe out is `LOGIN account`, a `RECEIVE FILE "NAME.TYPE"
    INTO "host"` for each FETCH (its host path worked out when loading,
    from the probe's directory or `LoadOptions.FetchDir`), and
    `TYPED_DONE`. A connection replaces the three typed procedures
    together, as it does the container's three (each exchange's own
    list, `loadProbeInc`'s argument).
  - **probe.inc**: TYPED_DIRECTORY (SET DEFAULT SYS$LOGIN,
    `CREATE/DIRECTORY/PROTECTION=(W:RWED) [.NAME]`, SET DEFAULT into it,
    `DEFINE/SYSTEM PROBE_DIR 'F$ENVIRONMENT("DEFAULT")'`, a translation
    that holds for any account where SYS$LOGIN wouldn't), TYPED_SEND
    (CREATE, SYNC QUIET 1, TYPE FILE, SYNC QUIET 2, Ctrl/Z, then
    DCL_CHECKED), TYPED_DONE (SYS$LOGIN again, PROBE_DIR deassigned; the
    directory and its files stay on VMS, a later run's above them:
    govax's choice).
  - **The width rule**: in a probe's steps TYPE FILE checks no width
    (`stepColumns`): a line typed into CREATE is one record however the
    echo wraps (xch178's L01, 300 characters at a width of 80), so a
    sent file's long lines go as they are. Lines longer than 300 are
    unconfirmed. The keys go at the connection's key delay; A.7, 2 found
    10 ms safe, but the delay isn't lowered for the lines (govax's
    choice: one rule, the connection's).
  - **`RECEIVE FILE`** (`termscript/receive.go`, a new statement, in the
    keyword list): it reads SHOW TERMINAL's Width and Tab, Wrap, and
    Form, sets `/TAB/NOWRAP/FORM/WIDTH=255` (A.7, 3), types each file
    (a wildcard listed first by `DIRECTORY/NOHEADING/NOTRAILING`, each
    match named in lower case), asks `SHOW SYMBOL $STATUS` of it, writes
    what came between the TYPE's echo and DCL's next prompt as the host
    file (VMS's CR before the first record dropped, each CR LF a line's
    end), and puts the settings back with one SET TERMINAL. Each
    command waits for DCL's prompt with its NUL ("\r\0$ "), so it
    runs at DCL's own prompt. A file whose TYPE fails (an even status)
    doesn't stop the others; the statement fails at the end naming each.
    Like TYPE PASSWORD it stands only in a probe's own steps and the
    library's files (`mayReceive`), since it writes host files.
  - **LoadProbe** now checks each SEND's file can be read, a missing
    one an error at its SEND line (for either exchange: `--check` finds
    it).
  - **A limit found**: a form feed (or any control character but tab)
    in a file sent typed doesn't arrive at govax, whose line editing
    ignores the control keys it doesn't edit with (ttline's rule). What
    VMS's CREATE makes of a typed Ctrl/L is unconfirmed, a case for a
    later probe; a typed exchange is documented as for text without
    them. RECEIVE FILE brings a form feed back as it is.
  - multitest's `RunProbeWith` (a connection of the test's; a typed one
    builds no volume, and its fetched files are looked for where RECEIVE
    FILE wrote them).
  - Tests: termscript's `TestProbeTypedSteps` (the steps, a 200-column
    line sent, RECEIVE FILE refused in a script), `TestReceiveFile` (the
    fake VMS: settings read and put back, a tab and a form feed, VMS's
    leading CR, a wildcard, a failed TYPE that doesn't stop the next);
    multitest's `TestTypedProbeAtGovax` (a TRANSPORT GOVAX connection
    with EXCHANGE TYPED: the files typed into CREATE in [.DEMO], a
    procedure sent and run, files received by name and by wildcard,
    tabs, an empty line, and trailing spaces as they were); cmd/govax's
    `TestProbeCheckTyped` (the built-in telnet connection, and a BINARY
    fetch refused).
- **Subtask 7, `govax probe` (done).**
  - **Four lists of steps**: a probe's steps are now Mount, In, Out, and
    Dismount (numbered on from one another, `NAME.probe:1` to `:8` for a
    container), each starting with the account's LOGIN, which does
    nothing when the session is logged in as it already. Probe out's
    putting away is a procedure of its own, probe.inc's new
    `PROBE_DONE` (SET DEFAULT SYS$LOGIN, PROBE_DIR deassigned), and
    `EXCHANGE_DISMOUNT` is the DISMOUNT alone; a connection replacing
    the container's procedures replaces all four. So a shared exchange
    can be mounted once, before the first probe, and dismounted once,
    after the last (Decision 4).
  - **`termscript.ProbeRun`** (`proberun.go`): probes in turn on one
    session, CONNECT before the first and DISCONNECT after the last, each
    probe's mount and dismount around it unless `Shared`; `Begin(i)`
    before each probe's first event, the capture so far written, for the
    caller to give the rest to the probe's own file; one Result for
    each probe, its failures, cases, capture, and output since its start,
    the capture ending with `# probe NAME ended, N failures` and its
    cases' counts (`ProbeEndText`); the session is finished after the
    last. A CONNECT that failed, or a run stopped, has each probe after
    say so in its capture. `LoadedProbe.Run` is a ProbeRun of one.
  - **`LoadedProbe.Select`**: `--case` and `--from` over a probe's
    cases, every script's in order (a range may cross from one script
    into the next); `Script.Select`'s work is `selectIn`, its errors
    naming "the probe's scripts". `Probe.Fetched(dir)`: the files a typed
    exchange's RECEIVE FILE left (multitest's code, moved).
  - **The command** (`cmd/govax/proberun.go`): every probe loaded first,
    a probe named twice refused, `--case`/`--from` only for a run of
    one probe; every account's password asked once (`askAccounts`, split
    out of `askPasswords`; PROBEPWD when no one can give them); then a
    session for each probe, or one for the run with `--keep-connected`
    or through a TRANSPORT GOVAX connection (govax boots once, in this
    process, through `scriptOptions.prepared`; each probe still mounts
    its own volume unless `--keep-connected`). A session builds its
    volumes (`ROOT/exchange/NAME.dsk`, or `probes.dsk` shared), runs the
    transport through --script's `scriptRun` (now with `runs`, `ended`,
    `closeCapture`, and `sharedPasswords`; the signal handling is
    `catchStops`, shared with `govax script`), and, once the transport
    has ended, copies each probe's fetches off its volume, which is
    removed when they all came back and kept otherwise (PROBEFETCH, the
    reason on a REASON line). Each probe is reported: PROBEFETCHED with
    the count of files, PROBEEND with SCRIPTCASES; a run of several
    ends with PROBESRUN; the status is 1 unless every probe passed and
    brought its files back. The operator's stop ends the run: the
    probes not reached are named. Captures (`probeCaptures`) are each
    probe's own, their directories made.
  - **Messages**: PROBEEND, PROBEFETCHED, PROBEFETCH, PROBESEL,
    PROBESRUN, PROBEPWD (Decision 9). exchange's reasons name a file as
    `[NAME]FILE` without its private device, and a file not there as
    "isn't on the exchange volume".
  - Tests: termscript's `TestProbeRunSeveral` (two probes, own and
    shared exchange, Begin, each Result's capture and cases),
    `TestProbeSelect`; cmd/govax's `TestProbeRunHost` (a shell program
    on a pseudo-terminal answering as DCL: one probe, its volume
    removed, its capture; two with `--keep-connected`, one mount, a
    failed fetch keeping the shared volume, PROBESRUN) and
    `TestProbeRunGovax` (the govax connection: a file sent, copied,
    fetched; two probes in one boot, two mounts or, kept connected,
    one); `TestProbeCheckErrors` gained PROBEPWD, `--case` over two
    probes, and a probe named twice.
  - Unconfirmed (govax's choices): the shared volume is
    `probes.dsk`; a run's probes after an operator's stop don't run;
    a probe whose files didn't all come back counts as failed though
    its scripts passed.
- **Subtask 8, records as cases (done).**
  - **`termscript.ReadRecord`** (`record.go`; `ParseRecord` for text): a
    ttprobe log (it holds a `\n#### ` marker) or a capture as a
    `Record`, its cases in order, each with its id, title, `Lead` (what
    came before its first keys), and pieces: `Keys` (a log's SEND's,
    decoded from Python's repr; a capture's TYPE or SEND, a TYPE with
    its Return; "" for KEY and TYPE FILE, which a capture doesn't spell
    out), `Sent` (the marker or the statement), `Output` (up to the next
    marker, or the next statement that types keys, or the case's end),
    and a log's `TimedOut` and `Late` (what followed a TIMEOUT marker,
    which the old readers dropped). A case run twice is its last run in
    the place of its first; after END, STOPPED, or SKIP the bytes are
    no case's; a capture's cases run from `# n CASE id "title"` to `# n
    END CASE id outcome`. `Bytes` and `Outputs` for the readers.
  - **Readers moved onto it**: multitest's `oracleLog` (the opr150,
    tt143, mu151, pwd153, run174, lbr155, shr155, and msg157 oracles),
    console's `readProbeLog` (rtl175, exit175: each step's command is now
    the keys decoded, not the repr's text, and a SEND in double quotes is
    no longer skipped), corevms's probe143 `loadProbe` (its own
    `pythonString` gone), and tt143's comparison (the log and the
    capture both). Every oracle passes as before, and so each reads a
    capture as well as a log, which subtask 10's exit175 needs. Left
    with their own readers, since they search the text by their own
    rules rather than only split it into cases: anldisk's (a SEND found
    by its quoted text, and V0E's dump read across the MK typed ahead),
    dclcmd's SHOW TERMINAL one, symbiont's (a form feed before a
    marker), and the DCL-procedure logs (`#### CASE id:`, written by
    WRITE SYS$OUTPUT: sel139, vol148, showusers, what159).
  - **`termscript.ConvertTTProbe`** (`ttconvert.go`) and
    **`tools/ttconvert`**, its command (`-o`, `-until`, `-gap`;
    tools/README.md): each ttprobe CASE a CASE block (its title quoted);
    SEND to TYPE (printable text and a Return), KEY (one key with a
    name: RETURN, TAB, ESCAPE, DELETE, CTRL/A to CTRL/Z), or SEND in the
    notation; WAIT to WAIT, its TIMEOUT unless 20 (`SET TIMEOUT 20` at
    the top); WAITRE to WAIT MATCH; SENDF's `{n}` to `<$n>`; WAITOR to a
    `WAIT FIRST TIMEOUT secs` whose `WHEN TIMEOUT` types the keys and
    waits again (WAIT … ELSE runs a single statement, and WAITOR's other
    branch is two: the decision's "WAIT … ELSE" became WAIT FIRST);
    SLEEP stays; NEEDS leaves its case out with a comment (`ctrl-e`
    said as "Ctrl/E, simh's stop key"); `#` comments kept as `!`, the
    source's opening block apart. ttprobe's pacing: `SET KEYDELAY 50`,
    and a SLEEP of the gap after each send, so a WAIT after it sees
    what ttprobe's did. `ConvertOptions.Quiet` keeps tt143's D02 rule.
    exit175, opr150, msg157, dq164, and tt143 convert and pass `govax
    script --check` (opr150 with three warnings, lines wider than the
    screen, as its probe typed them).
  - **tt143**: its test converts through ConvertTTProbe (header, D02's
    quiet wait, until I00); `testdata/script165/tt143.script` is
    rewritten in CASE blocks (its README says so; a capture made from
    the old NOTE form no longer splits into cases).
  - Tests: termscript's `TestConvertTTProbe` (each form, NEEDS, Until,
    errors), `TestRecordLog`, `TestRecordCapture`, and tt143's
    `TestTT143Script` and `TestTT143CompareSelf` on the new forms.
- **Subtask 9, msg157 with FOR (done).**
  - `testdata/msg157/messages.script`, written by hand from `cases.py`'s
    tables: a procedure `STATUS command TIMEOUT=60` (the command, DCL's
    prompt, STS, the prompt: cases.py's `case` for one command),
    `MISSING_FILE id title before after` (a CASE whose FOR runs the
    command with no directory, a missing directory, and a missing
    device: cases.py's `three`), `MISSING_OUTPUT` (its `two`), the F and
    O tables as a line each, FOR over the files or commands that differ
    in one word (W01, K01, K03 to K06, K08, D09, D10), and the rest as
    STATUS lines; D08's prompted COPY a WAIT FIRST with Ctrl/Z, as
    ttconvert writes WAITOR; S00, B01, and Z99 as they were. ttprobe's
    pace is kept (KEYDELAY 50, a SLEEP 0.05 after each TYPE). msg157h.script
    (H01) is left as it was.
  - termscript's `TestMSG157NewStyle` holds it to `msg157.script` read
    through ConvertTTProbe: the same 85 cases in order, and in each the
    same 461 runs of keys in order (a WAITOR's, typed only if its wait
    times out, compared as such); and no lint warnings. A deliberate
    change to one command (F03's T2.TXT) fails it at that case and key.
    The script isn't run on VMS (Decision 7); the README lists it.

- **Subtask 10, the milestone, prepared (the author's runs pending).**
  - `testdata/exit175` is a probe: `exit175.probe` (Decision 1's, as
    written there), `exit175.script` in the script language, and a new
    `exit175.com` for the probe's directory (no `[EXIT175]` made, no
    `EXIT175_DIR`, no `MK`: each DCL statement waits for DCL's prompt
    itself, and EX names the image by the procedure's own directory).
    The script: S00 runs EXIT175.COM (TIMEOUT 300), then one procedure,
    `EX_CASE routine id arguments...`, makes each case (EX's command,
    then ST), called from a FOR over each group's values, a value of two
    words (`"E00 0"`) giving the call two of its words, since a FOR's
    value is put into the line as written; A00 to A02 are three calls.
    The 35 EX cases and their commands are the first run's, in order;
    Z99 is gone (probe out puts the directory away).
  - The first run's files moved to `testdata/exit175/ttprobe/`
    (`exit175.script`, `genscript.py`, the old `exit175.com`,
    `exchange.cmd`, `copyout.cmd`), their paths updated; the README
    has "The first run" with its steps, and its "Running it" is now
    `govax probe --connection simh testdata/exit175`, and `manual`'s.
  - **`TestExit175Oracle` moved to multitest** (console's is gone): it
    runs the probe at govax by `RunProbe`, through the built-in govax
    connection, and compares each EX case's commands and their output
    (echo and prompts out, MK's steps out) with VMS's record, read by
    `ReadRecord` from `vax/exit175.capture` when present and
    `vax/exit175.raw` otherwise. It runs twice: the probe as it is
    (govax's MACRO and LINK), and a copy of it in a temporary
    directory that sends VMS's `vax/ex175.exe` (padded to whole blocks)
    as EX175.EXE, its EXIT175.COM's MACRO and LINK lines dropped and its
    FETCHes too. Both pass against the `.raw`, E11's `$STATUS` apart as
    before.
  - The CLI path: `govax probe --connection govax` on a scratch copy
    ran all 36 cases (a fresh HOME), fetched both files, and wrote the
    capture; `--check` through the built-in `simh` (539 statements, its
    CONNECT and DISCONNECT) and `manual` (495) loads.
  - ttprobe.py's docstring and tt143's README say it's retired, kept for
    the records it made.

### 2026-12-14

- **Subtask 10, the milestone (done).** The author's runs:
  - **Through simh** (`govax probe --connection simh testdata/exit175`):
    the author's own `simh.connection` in their profile root predated
    the EXCHANGE line, so the probe was refused at loading ("the
    connection simh has no exchange"). Its TRANSPORT now runs
    `vax-xch.conf <$EXCHANGE>` (theirs, which attaches its argument as
    RQ1 and boots) and it has `EXCHANGE CONTAINER "DUA1:"`; the
    original is kept beside it as `simh.connection.bak`. Then the run
    booted, ran 36 cases, shut down, and brought EX175.EXE and its map
    back, with no hands but the password.
  - **Through `manual`**: the first try stopped just after probe in.
    The author had started simh by `bootvax`, a zsh script that runs
    simh without `exec`, and attached the volume at sim> after Ctrl/E.
    The script's shell ended between probe in and the script's first
    key, and simh, its child, ran on with launchd its parent and no
    terminal, while the interactive shell took the terminal back and
    got the script's keys (`zsh: no matches found`). Not reproduced: a
    pseudo-terminal resize (the script's `SET SIZE`, a plain
    TIOCSWINSZ) didn't end simh directly, under `zsh -c`, under an
    interactive zsh, a zsh script like `bootvax`, nor a booted copy
    of the author's VMS disk. Unexplained, logged as seen. With simh
    started directly by `vax-xch.conf` and the volume's path, the run
    passed; the README now says to start simh itself.
  - That run's capture overwrote the simh run's, so the simh run was
    made again: `vax/exit175.capture` is its, 36 cases passed. Every
    case's output is the first run's (`TestExit175Oracle` passes on the
    capture, the author's check and ours); EX175.EXE differs from the
    first run's in 10 header bytes that look like LINK's times, the map
    in dates, statistics, the working set limit, and the command line.
    The fetched files replace the first run's.
  - The milestone stands as Part A's goal put it: exit175 rewritten,
    run by `govax probe` through the author's simh connection with no
    step by hand but the password, through `manual`, and replayed at
    govax by its oracle. ttprobe.py is retired.

- **Subtask 11, the documentation (done).**
  - USERS-GUIDE.md: a new 14.12, "Probes: `govax probe`" (the probe
    directory and its file, a table of its lines, the run's steps and
    what `--expand` shows of them, the two exchanges and the message
    for a connection with none, what an older connection of one's own
    needs, the options and several probes, the messages, and the
    records of earlier probes with `tools/ttconvert`); "Scripts as
    tests" becomes 14.13, its two references renumbered; 14.4 points
    to 14.12. The EXCHANGE line was in 14.11's table already (subtask
    5).
  - VAX-VMS-INTERNALS.md's 12.4, "Asking VMS: probes", rewritten for
    one driver (a probe's directory, `govax probe` and connections, the
    exchanges, the oracle running the very probe at govax, failures,
    ttprobe.py retired and its records read alike), its contents entry
    with it.
  - termscript's doc.go: probes (the four lists, RECEIVE FILE,
    ProbeRun, internal/exchange) and records (ReadRecord,
    ConvertTTProbe). CLAUDE.md's map: termscript's entry, and
    `internal/exchange`. PLAN.md: Phase 178's row (its outline row,
    a duplicate, removed).
  - `HELP CONFIGURATION KEYS`' `vax.script.connection` says `govax
    probe` reads it too (it does: `cmd/govax/connection.go`), the help
    library regenerated; USERS-GUIDE.md's options table says so.

- **`govax probe --output FILE`** (the author's choice, after the
  `manual` run wrote over the simh run's capture): the capture of a run
  of one probe, in place of its CAPTURE, a path from the current
  directory as `govax script --output`'s; refused with several probes
  ("--output names one probe's capture") and with `--check`. Tested in
  `TestProbeRunHost` (the earlier capture kept, the new one written,
  both refusals); USERS-GUIDE.md's 14.12 has it.

- **Subtask 12, SCRIPTING.md (done; added at the author's request).**
  USERS-GUIDE.md's chapter 14 had grown to some 1,270 lines, about a
  tenth of the guide.
  - `docs/SCRIPTING.md` (about 1,400 lines) stands alone: a new
    section 1, "What terminal scripts are for" (what a user might use a
    script for, how govax's development uses them, the two kinds of
    terminal, the command lines at a glance, how to read the document),
    then the chapter's sections moved whole, 14.n becoming section
    n+1, their cross-references and anchors renumbered (an `--expand`
    listing's labels, `14.1` and `14.2`, left as they are), and a
    section 14 widened to "Scripts as tests, and in govax's
    development": the corpus, Go tests (`RunProbe` added), oracles
    (`ReadRecord`, `TestExit175Oracle` the model, ttprobe's records),
    a new probe step by step, and where things are. Section 13's
    "Records of earlier probes" became a pointer to it.
  - USERS-GUIDE.md's chapter 14 (about 70 lines; the guide 14,411 lines
    to 13,218): what a script is and why one would, a link to
    SCRIPTING.md, and the three command lines' options (`--script`,
    `govax script`, `govax probe`).
  - References moved: CLAUDE.md (the docs list gains SCRIPTING.md;
    termscript's manual), termscript's doc.go and script.go,
    vtscreen's doc.go, `library/probe.inc`, multitest's tutorial test
    and cmd/govax's script test (comments), VAX-VMS-INTERNALS.md's
    12.4, and the READMEs of script176 (its table's sections),
    xch178, and edt172, and ttprobe.py. Planning docs keep "chapter
    14" as history. SCRIPTING.md's anchors all resolve (checked by a
    script).

- **Subtask 13, the author's hands-on check (done).** The author ran
  a probe of their own through their simh connection, two probes in
  one session with `--keep-connected`, and a probe with a failing case
  whose files still came back; everything went as expected. They also
  read SCRIPTING.md and approved it.
- **Subtask 14, the close-out (done).**
  - **The whole suite** (`go test ./...`) passed at the first run;
    `go vet ./...` and golangci-lint over termscript, exchange,
    credential, multitest, cmd/govax, tools/ttconvert, and vmserrors
    are clean.
  - **PLAN.md**: the phase's summary ("Running probes") and its row.
    **CLAUDE.md**: Phase 178 done.
  - **Ignored test data**: none of the phase's (`testdata/exit175`,
    `xch178`, `msg157`, `tt143`); msg157's `vax/help/` is ignored on
    purpose (VMS's help text), and `script165/fullscreen.out` is still
    a run's leftover.
  - **DEVIATIONS.md**: the "[Phase 178]" entry (a form feed's CR, the
    rows counted, SET TERMINAL's sequences, DUMP's pages) stays open,
    its parts unconfirmed.

## Where things stand

The phase is done. Follow-ups:

- Unexplained: in the first `manual` run of exit175, simh started by
  the author's `bootvax` (a zsh script running simh without `exec`)
  lost its shell just after probe in, leaving simh running with no
  terminal (subtask 10's log). Not reproduced; simh started directly
  ran cleanly. If it recurs, the shell's exit status (`bootvax; echo
  $?`) would name the signal.
- DEVIATIONS.md's "[Phase 178]" entry is open: a form feed's CR, the
  rows counted, SET TERMINAL's sequences, and DUMP's pages, each
  unconfirmed.
- A case for a later probe: what VMS's CREATE makes of a form feed
  (Ctrl/L) typed into its read (subtask 6's limit).
- Seen in the first dry run, not yet asked of VMS: at govax, `SET
  DEFAULT DUA1:[XCH178]` with no DUA1: is taken without a word, and a
  CREATE then writes the file in the host's working directory (four
  files the dry run left in the repository's top directory, removed).
  What VMS's SET DEFAULT says of a device that doesn't exist is a case
  for a later probe.
