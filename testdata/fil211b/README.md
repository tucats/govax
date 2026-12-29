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

## The run at the VAX (2026-12-29)

All eight cases passed at the simh VAX, VMS 7.1. Three things came of
them.

**DUMP's pages.** VMS's DUMP began a page, with the file's heading, for
every block of a directory file, at 132 columns, where three blocks fit
on a page of 60 lines. govax's DUMP put three on a page, and now gives
each block a page of its own.

**A directory file's blocks** (D01 to D04). An entry here is 52 bytes,
and nine fill a block.

- *Entries made in order* (D01): eight to a block, 416 bytes. VMS
  starts a new block for the ninth, which would fit. The last block of
  the directory is the one that an entry made in order goes to.
- *An entry that belongs in the middle of a block of eight* (D03's 045
  and 135) is put there: the block then holds nine.
- *A block of nine that needs a tenth* is split in half, five and five,
  the new entry counted (D03's 005; D02 after its first split).
- *The last block, split* (D02's first split: nine entries and a tenth
  that goes before them) keeps eight and gives the new block two.
- *Entries deleted* (D04): a block that still has an entry stays as it
  is, with one entry or five, and nothing moves between blocks. With
  every entry deleted the end of file is block 1 again, and the
  allocation stays 6.

So an entry that fits in its block goes there, except at the end of the
directory, where the last block is kept to eight of these entries: by
an append, and by a split. The limit is between 418 and 469 bytes used.
One size of entry can't say what the limit is: room for one more entry
of the largest size, 94 bytes, fits, and so does three quarters of the
block. `testdata/fil211c` asks with names of other lengths.

*`testdata/fil211c`'s answer corrects the first of these.* VMS doesn't
start a block for the ninth entry: the last block takes nine, and the
tenth splits it, eight and two, at three quarters of the block. D01's
dump was taken after all thirty files were made, and shows the blocks
that the splits left. That probe's README has the rule.

**Where each file goes** (W01 and W02). Of the 400 files, VMS put the
first 118 where govax does in W01, and the first 255 in W02. The index
file's pieces are govax's in both. Then VMS left free blocks that
govax's files take:

| Case | Free blocks that VMS left | The file after them |
| ---- | ------------------------- | ------------------- |
| W01 | 2256 to 2258 | F0119, at 2259 |
| W01 | 4195 to 4197 | F0361, at 4198 |
| W02 | 2155 to 2159 | F0256, at 2160 |

VMS's extent cache explains each to the block. The file system keeps
free extents in a cache, a tenth of the volume's free blocks at most
(the system parameter ACP_EXTLIMIT, 100 tenths of a percent), and
allocates from the cache first:

1. A request that the cache can't meet is met from the storage bitmap,
   at the first free run that fits and isn't in the cache.
2. The cache is then filled from the bitmap's next free blocks, a tenth
   of the blocks that were free before the request, the fraction
   dropped.
3. A contiguous request needs one cached extent that holds it. What is
   left of the cache when the next 8-block file doesn't fit stays
   there, free, and step 1 puts the file after it.

In W01 the volume had 21,563 free blocks when the directory was made,
of 100 blocks, at block 2 (21,455 after it and the template, which
took 108). The cache then took 2,156: blocks 102 to
1033 and 1035 to 2258, on either side of the second home block. The
template, 115 files, the index file's growth of 1,197 blocks, and 3
more files used all but 4 blocks before the home block and 3 at the
end, 2256 to 2258. F0119 came from the bitmap at 2259, with 19,314
blocks free, and the cache took the next 1,931: room for 241 files and
3 blocks, 4195 to 4197. In W02 the volume had 20,579 free blocks, the
cache took 2,057, to block 2159, and 5 blocks were left after the 255th
file.

What the probe doesn't show: where a file that needn't be contiguous
goes when the cache has a short piece left, what a deleted file's
blocks do, and what a dismount leaves. `testdata/fil211c` asks.

## The oracle

`internal/multitest`'s `TestFil211bOracle` runs the probe at a
single-user govax and holds each case to VMS's capture. The four D
cases match, since the `ods2` module splits a directory's blocks as
VMS does. W01 and W02 are on its list of differences,
`fil211bDifferences`: the extent cache is ods2's to follow (PLAN.md's
candidate phase, "Where a file goes"). A case that comes to match fails
the test, so the list shrinks as ods2 changes.
