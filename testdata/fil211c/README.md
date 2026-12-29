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

## The oracle

`internal/multitest`'s `TestFil211cOracle` runs the probe at govax.
Until `vax/fil211c.capture` is here it only checks that every case
runs, and skips. With the capture it compares each case's output with
VMS's.
