# The follow-up to the Phase 211 files probe: placement and directory blocks

This probe is part of subtask 18b of `docs/planning/PHASE-211 -
deviations round.md`. The files probe, `testdata/fil211`, left two
questions when it was run at the VAX:

- **Where the file system puts each of a run of files.** Its W01 and
  W02 made 400 files of 8 blocks and meant to show each one's first
  block. VMS 7.1's DUMP/OUTPUT made a new version of its output for
  each file that the wildcard found, and the probe searched the newest
  version, so only the last file's place came back. It was 6 blocks
  later than govax's in one run and 5 in the other.
- **How a directory file's blocks fill.** Thirty entries made in a
  directory took 3 more blocks of the directory file on VMS and 5 on
  govax.

| File | What it holds |
| ---- | ------------- |
| `fil211b.probe` | The probe: its script, the files it sends, the blank disk it makes for DUA2:, its capture |
| `fil211b.script` | The cases, in the script language |
| `fil211b.com` | The VMS side's setup, run by S00: the terminal and the symbol `ST` (SHOW SYMBOL $STATUS) |
| `f211bd.com` | D01 to D04: a directory made, files made and deleted in it, and the directory file's end of file, allocation, and blocks shown after each step |
| `f211bw.com`, `f211w.fdl` | W01 and W02: a blank volume initialized, 400 files of 8 blocks made on it, and every file's place shown |
| `vax/fil211b.capture` | VMS's session, the capture `govax probe` writes |

## What the cases ask

| Case | Question | From |
| ---- | -------- | ---- |
| S00 | The starting point: DUA2: loaded | |
| D01 | Thirty files made in a new directory in the order of their names. Every name has 37 characters, so an entry takes 52 bytes and nine fill a block. How many entries does each block hold? | `docs/DEVIATIONS.md`, [Phase 139], "A directory file's blocks" |
| D02 | The same thirty made in the opposite order, each new entry going before all the others | the same |
| D03 | Eighteen made in order, which fill two blocks. Then one that belongs in the middle of the first block, one in the middle of the second, one before the first entry, and one after the last. Where does VMS split a full block, and which entries move? | the same |
| D04 | Thirty made in order, then ten deleted (the second block's nine and one of the third's), then all of them, then one more made. Is an emptied block given back, and where does the end of file go? | the same |
| W01 | A blank volume of 21600 blocks, initialized with 16 headers and an index file that grows a block at a time. Four hundred files of 8 blocks are made on it, one at a time, by COPY/CONTIGUOUS. Where is each file put? The directory's and the template's places are shown first | [Phase 113], "Where VMS's file system puts a file" |
| W02 | The same with a thousand headers made beforehand, so the index file never grows | the same |
| Z99 | The session goes on, and the disk is unloaded | |

Each of D01 to D04 dumps the directory file after every step, so the
entries in each block can be read from the bytes.

W01 and W02 dump every file's header into a file and search it for the
file's name and its blocks' place: 800 lines each. On VMS the files
come newest first, a version of the dump for each; on govax, whose DUMP
writes one file, in the order of their names. The oracle pairs each
name with its place before it compares.

## What the run changes on the VAX

- The exchange volume, which govax builds for the run and deletes once
  the capture is back, is mounted `/SYSTEM` as DUA1: and dismounted at
  the end. The probe's directory on it, `[FIL211B]`, gets the cases'
  directories, which each case removes.
- **DUA2: is loaded with the run's own disk**, a blank file of 21600
  blocks that govax makes and deletes. The connection's DISK_LOAD puts
  it in simh's RQ2 as an RD51, so whatever was attached there is
  detached; nothing of yours is written. W01 and W02 each initialize
  it with the label F211W, mount it, fill it, and dismount it. Z99
  unloads it.
- The process's symbol `ST` and its terminal's width, 132, until it
  logs out.

Nothing on the system disk changes, and SYSTEM's own privileges are
enough.

## Running it

From the repository root, through your simh connection:

    go run ./cmd/govax probe --connection simh testdata/fil211b

The run takes about as long as `testdata/fil211`'s did: W01 and W02
each make four hundred files one command at a time.

## The oracle

`internal/multitest`'s `TestFil211bOracle` runs the probe at a
single-user govax. Until `vax/fil211b.capture` is here it only checks
that every case runs, and skips.
