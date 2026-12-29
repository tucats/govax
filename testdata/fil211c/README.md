# The second follow-up to the Phase 211 files probe: a block's limit and the extent cache

This probe is part of the third sitting of `docs/planning/PHASE-211 -
deviations round.md`. The first follow-up, `testdata/fil211b`, showed
two rules of VMS 7.1's file system that govax's doesn't follow, and
left a part of each unasked:

- **A directory's last block is kept short of full.** With entries of
  52 bytes, VMS put eight in the last block and started a new block for
  the ninth, which would fit. The limit is somewhere from 418 to 469
  bytes, and one size of entry can't say where, or whether it is a
  count of bytes at all.
- **Files come from an extent cache**, a tenth of the volume's free
  blocks at a time. Every file of that run was contiguous and 8 blocks.
  It didn't show a file that needn't be contiguous at the cache's end,
  what becomes of a deleted file's blocks, what a dismount does, or a
  volume whose clusters are not one block.

| File | What it holds |
| ---- | ------------- |
| `fil211c.probe` | The probe: its script, the files it sends, the blank disk it makes for DUA2:, its capture |
| `fil211c.script` | The cases, in the script language |
| `fil211c.com` | The VMS side's setup, run by S00: the terminal and the symbol `ST` (SHOW SYMBOL $STATUS) |
| `f211cd.com` | The D cases: a directory made, files made and deleted in it, and the directory file's end of file, allocation, and blocks shown |
| `f211cw.com`, `f211w.fdl` | The W cases: a blank volume initialized, files made on it, and every file's place shown |
| `vax/fil211c.capture` | VMS's session, the capture `govax probe` writes |

## What the cases ask

A directory entry is 14 bytes and the file's name with its type and
the dot between them, made even. The D cases' names are a run of X's
and a number of three digits, and their types a run of T's, so each
case has entries of one size.

| Case | Question |
| ---- | -------- |
| S00 | The starting point: DUA2: loaded |
| D11 to D17 | Entries of 18, 24, 26, 38, 60, 70, and 94 bytes made in the order of their names, enough for two blocks and the start of a third. How many does the last block take before a new one is started? If the limit is 418 bytes used, the counts are 23, 17, 16, 10, 6, 5, and 4. If a block takes entries until three quarters of it is used, they are 22, 16, 15, 11, 7, 6, and 5 |
| D21 to D23 | Entries of 24, 38, and 94 bytes made in the opposite order, so each goes before all the others. The first split is the last block's: how many entries does it keep? |
| D31 | Eight entries of 52 bytes made in order, which is where VMS starts a new block. Then the last entry is given thirteen more versions, 8 bytes each. Does the entry grow in its block until the block is full? |
| D32 | The same, with the versions given to the block's first entry |
| D41 | Twenty-four entries of 52 bytes made in order, three blocks of eight. The middle block's eight are deleted: is the block given back, and do the entries after it move? One of them is made again. Then the last block's eight are deleted, and two more files made |
| W03 | A blank volume of 21600 blocks with a thousand headers made beforehand. Three hundred files of 8 blocks that needn't be contiguous, each made by CREATE/FDL. When what is left of the cache is less than 8 blocks, does a file take it and go on in the next? |
| W04 | The same made by COPY with no qualifier. Does COPY ask for its output's blocks as CREATE/FDL does? |
| W05 | Clusters of 3 blocks, and 260 files by COPY/CONTIGUOUS, each 9 blocks on the volume. Is the cache a tenth of the free blocks, or of the free clusters? |
| W06 | Twenty contiguous files. Four are deleted, one alone and three together. Then three contiguous files, one contiguous file of 16 blocks, and three that needn't be contiguous: do they take the deleted files' blocks? Then the volume is dismounted and mounted, and files of each kind are made again |
| Z99 | The session goes on, and the disk is unloaded |

Each D case dumps the directory file at its start, whenever a new file
moves the directory's end of file, and at its end, so the entries in
each block can be read from the bytes just after each split.

Each W case dumps every file's header into a file and searches it for
the file's name and its blocks' place, as `fil211b`'s did. On VMS the
files come newest first; the oracle pairs each name with its place
before it compares.

## What the run changes on the VAX

- The exchange volume, which govax builds for the run and deletes once
  the capture is back, is mounted `/SYSTEM` as DUA1: and dismounted at
  the end. The probe's directory on it, `[FIL211C]`, gets each D case's
  directory, `[.F211CD]`, which the case removes.
- **DUA2: is loaded with the run's own disk**, a blank file of 21600
  blocks that govax makes and deletes. The connection's DISK_LOAD puts
  it in simh's RQ2 as an RD51, so whatever was attached there is
  detached; nothing of yours is written. Each W case initializes it
  with the label F211W, mounts it, makes its files, and dismounts it.
  Z99 unloads it.
- The process's symbol `ST` and its terminal's width, 132, until it
  logs out.

Nothing on the system disk changes, and SYSTEM's own privileges are
enough.

## Running it

From the repository root, through your simh connection:

    go run ./cmd/govax probe --connection simh testdata/fil211c

The run makes about 1,300 files one command at a time, a little more
than `testdata/fil211b`'s 920, and should take a little longer than
that run did.

## govax's dry run (2026-12-29, before the VAX run)

The probe ran at govax through `TestFil211cOracle`: all twenty cases
passed. What govax answered, to compare with VMS:

- **D11 to D17**: a block takes entries until one doesn't fit: 28, 21,
  19, 13, 8, 7, and 5 to a block.
- **D21 to D23**: the first split is in half.
- **D31 and D32**: the entry grows in its block until the block is
  full, at the thirteenth version (the twelfth added), and the split
  puts the last entry in a new block.
- **D41**: govax's blocks hold nine of these entries, so the first
  deletions leave two in its middle block. Its last block, emptied by
  the second deletions, is given back: the end of file moves down.
- **W03 to W06**: each file goes in the first free blocks, so the
  deleted files' blocks are taken by the next files made, and a
  dismount changes nothing.

The dry run found that govax's COPY had no `/ALLOCATION`, which W06
uses for its files of 16 blocks. It has it now.

## The run at the VAX (2026-12-29)

All nineteen cases passed at the simh VAX, VMS 7.1.

**A directory file's blocks** (D11 to D41). The procedure dumps the
directory when its end of file moves, and that is what settled the
rule: with entries of every size the end of file moved when a block's
entries no longer fit, not before.

| Entry, bytes | Fit in a block | The file that moved the end of file | The blocks then |
| ------------ | -------------- | ----------------------------------- | --------------- |
| 18 | 28 | 029 | 22 and 7 |
| 24 | 21 | 022 | 16 and 6 |
| 26 | 19 | 020 | 15 and 5 |
| 38 | 13 | 014 | 11 and 3 |
| 60 | 8 | 009 | 7 and 2 |
| 70 | 7 | 008 | 6 and 2 |
| 94 | 5 | 006 | 5 and 1 |

- *A block takes every entry that fits.* `testdata/fil211b`'s reading,
  that the last block is closed at eight entries of 52 bytes, was
  wrong: its dumps were taken after the files were made, and showed
  the blocks that the splits had left.
- *The directory's last block, when an entry doesn't fit, is split at
  three quarters.* The split is beside the last name's record that
  starts below byte 384 of the block as it was: after that record when
  the new entry goes after it, and before it otherwise. Entries made
  in order (D11 to D17) leave the block filled just past the mark, and
  the new block gets the rest with the new entry. Entries made in the
  opposite order (D21 to D23) each go before all the others, and the
  first split leaves the same counts, the new entry among them: 16 and
  6, 11 and 3, 5 and 1.
- *Any other block is split in half*: D21 to D23's second splits are
  11 and 11, 7 and 7, and 3 and 3.
- *A name's versions are one record*, and it grows in its block until
  the block is full, at the thirteenth version here. The split then
  leaves the names whose records end below the mark: seven names and
  the one with the versions when that one is the last (D31), and five
  and three when it is the first (D32).
- *A block that deletions empty is given back* (D41): the end of file
  moves down, and the blocks after it move down. An entry that goes
  before a last block of eight is put there, and the block holds nine.

The mark is above 380 bytes and at 384 or below (a record that starts
at 380 is the last to stay; one that starts at 384 moves). For the
blocks that aren't the last, entries of one size say only that they
are divided evenly.

**File numbers.** From D12 on, the files have other numbers on VMS
than on govax, which gives a new file the lowest free number. After
D11's 55 files were deleted, VMS gave D12's files the numbers 49 to
71, then 72 to 82, which no file had had, then 17 to 24. From D14 on
each case's first three files got 17 to 19 and the rest 52 and up,
and 20 to 51 stayed unused. A cache of deleted files' numbers would
explain it; the probe wasn't written to ask. The oracle compares the
directory's blocks with each file's number and sequence number
written over.

**Where each file goes** (W03 to W06).

- *A file that needn't be contiguous takes the first free blocks, in
  pieces* (W03, W04). The 116th of the 300 files has two pieces, the 4
  blocks before the second home block and the 4 after it, where govax
  puts the whole file after the home block; the 184 files after it
  are 4 blocks earlier on VMS. At the end of the cache, block 2159, a
  file took the cache's last block and the 7 after it. COPY with no
  qualifier (W04) does as CREATE/FDL does (W03).
- *Clusters of 3 blocks* (W05): all 260 files are where govax's are.
  The first cache is 2,058 blocks, a tenth of the 20,574 that were
  free made up to whole clusters: the template, 101 files, 6 blocks
  left before the home block, and 126 files after it, with none left
  at the end. A cache of 2,055 blocks, the fraction of a cluster
  dropped, would have left 6 blocks free at 2160.
- *Deleted files' blocks* (W06) are taken by the next file that fits
  them. The deletions left a hole of 8 blocks and one of 24. Three
  contiguous files took the first hole and 16 blocks of the second,
  the contiguous file of 16 blocks went after the last file, and a
  file that needn't be contiguous took the 8 blocks that were left. A
  dismount and mount changed nothing. All 34 files are where govax's
  are.

## The oracle

`internal/multitest`'s `TestFil211cOracle` runs the probe at a
single-user govax and holds each case to VMS's capture. The D cases
match with the files' numbers written over (`fil211cMaskFileIDs`),
since the `ods2` module splits a directory's blocks as VMS does. W05
and W06 match. W03 and W04 are on its list of differences,
`fil211cDifferences`: a file in pieces is ods2's to follow, with the
extent cache (PLAN.md's candidate phase, "Where a file goes").
