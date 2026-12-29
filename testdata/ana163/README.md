# The Phase 163 probe: ANALYZE/DISK_STRUCTURE

These fixtures are `docs/planning/PHASE-163 - ANALYZE DISK_STRUCTURE.md`'s
subtask 3 ("The probe"). VMS's ANALYZE/DISK_STRUCTURE judges five volumes
govax made, four of them damaged on purpose, and repairs them; the log
records what it says and what it does, for govax's to be held to. The
phase doc's A.6 lists the questions it asks.

| File | What it holds |
| ---- | ------------- |
| `gen/main.go` | Makes the five volumes (`go run ./testdata/ana163/gen`) |
| `volumes.txt` | What `gen` did to each volume, by file number (written by `gen`) |
| `volumes/ana163-N.dsk.gz` | The five volumes as VMS judged them, compressed |
| `genscript.py` | Writes `ana163.script`; run it after changing it |
| `ana163.script` | The cases, typed by Phase 143's driver, `testdata/tt143/ttprobe.py` |
| `vax/ana163.raw` | VMS's bytes, the log of the run (2026-12-10) |
| `vax/ana163-run1.raw` | The first run's log (2026-12-10): S00 to V0E sound; it hung in V0F (below) |

## The volumes

Each is `internal/anldisk/damage`'s sample volume (`BuildSample`): an
RX33, 2,400 blocks with a cluster of 1, made by govax's RMS, with `[A]`
(SMALL.TXT;1 and ;2, NOTES.TXT, MANY.DAT in about ninety extents with an
extension header), `[A.B]` (DEEP.TXT), `[C]` (C01.TXT to C40.TXT, two
directory blocks), and `[D]` (ONE.TXT, TWO.TXT). Each damaged volume has
one kind of damage, so that one problem doesn't hide another (a bad
directory, for one, stops lost files being entered):

| Volume | Label | Damage |
| ------ | ----- | ------ |
| `ana163-0.dsk` | ANA0 | none |
| `ana163-1.dsk` | ANA1 | headers: a checksum, area offsets, dates in the future, an end of file and a high block that disagree with the map, marked for delete, deaccess locked, a .TXT marked a directory, an extension chain's segment number and a link to a header not in use |
| `ana163-2.dsk` | ANA2 | bitmaps: free blocks marked allocated, a file's block marked free, a block two files claim, a header in use with its index file bitmap bit clear, a bit set over a free slot, a delete cut short (the header freed, its bit, entry, and blocks left), a lost extension header |
| `ana163-3.dsk` | ANA3 | directories: an entry naming a file not in use, an entry with the wrong sequence number, a wrong back link, a removed entry, a directory record of an impossible size |
| `ana163-4.dsk` | ANA4 | lost files only: one whose back link is its directory, one with no back link, and a directory, `[A.B]`, holding a file |

`volumes.txt` names each damaged file and its file number. `gen` writes
each container to `testdata/disks/` (local only, like every container)
with a copy, `ana163-N.orig`, kept as it was: VMS's /REPAIR changes the
`.dsk`.

`volumes/` holds the run's five `.orig` files, each compressed with
gzip. VMS's log names blocks (the holes that MANY.DAT's extents took,
the bytes of its retrieval pointers), and those follow from where
govax's file system put each file and each directory block on the day
of the run. A volume that `gen` makes later needn't be laid out the
same, since the file system changes as it comes closer to VMS's. The
tests that hold govax to the log read these files, and nothing writes
them again: a new run of the probe needs new volumes and a new log.

## What the cases do

| Case | What |
| ---- | ---- |
| S00 | The symbol MK (writes `ENDMARK`, which each step waits for), the terminal 132 wide, the version |
| V0A | ANA0 attached to RQ1 but not mounted; ANALYZE of NL:, TT:, a file, a device that doesn't exist; each `$STATUS` |
| V0B | ANA0 mounted (/SYSTEM, for V0F's batch job): a clean run, and as ANALYZE/DISK |
| V0C | Each qualifier the manuals name, to see which VMS 7.1 has |
| V0D | /LIST to the terminal and to a file; /OUTPUT |
| V0E | /USAGE and its records dumped; /STATISTICS; /READ_CHECK |
| V0F | /REPAIR of a clean volume; then a batch job as TESTER, [200,201], without privileges: a scan, /REPAIR, /LIST |
| V1A–V4B | Each damaged volume: attached, mounted, SHOW DEVICE, a scan, /LIST, a dump of some headers; /REPAIR (on ANA3 first /CONFIRM, every repair refused; on ANA4 /CONFIRM, every repair accepted); SHOW DEVICE, a scan again, the volume's files, the headers again; dismounted |
| Z99 | RQ1 detached, the terminal's width put back, the files deleted |

/CONFIRM's answers are typed ahead, a line each (`N` eight times on ANA3,
`Y` eight times on ANA4), since how many prompts come is a question the
probe asks. Answers left over reach DCL as unknown commands, which does
no harm. If the utility throws away type-ahead before it prompts, the
step stops at its timeout: answer the prompts by hand (N for ANA3, Y for
ANA4), then press Ctrl/\ to go on with the next case.

## The first run

The first run (`vax/ana163-run1.raw`) hung in V0F: SYS$BATCH was
stopped, so the batch job stayed pending and SYNCHRONIZE waited for
good; V0F never dismounted ANA0, and V1A's swap of RQ1 under the mounted
volume left VMS in mount verification ("contains the wrong volume") for
the rest of the run. Since then V0F starts SYS$BATCH before it submits,
and each volume's first case interrupts whatever the case before left
hanging (Ctrl/Y) and dismounts DUA1: before simh touches RQ1.

## What the run changes on the VAX

- SYS$BATCH is started (V0F), and left started.

- RQ1 (DUA1:) is detached at the start of each volume's cases, set to an
  RX33, and attached to the volume; Z99 leaves it detached. If your
  simh setup attaches something else to RQ1, attach it again afterwards.
- In SYS$LOGIN: ANA163*.* and STATS.DAT, deleted by Z99; in
  `SYS$SYSDEVICE:[TESTER]`, the batch job's log and listing, deleted by
  V0F.
- The global symbol MK, deleted by Z99; the local symbol W0 stays until
  you log out.
- The terminal is set /PAGE=0 and back to its width by Z99, but its page
  length isn't put back.

The volumes are attached one at a time and only to RQ1; nothing writes to
the system disk but the files above. A damaged volume is mounted, so
VMS's file system reads it: the damage is in files and directories the
mount doesn't touch, and only /REPAIR writes. If VMS's file system crashes
on one (it did on a govax volume once, in Phase 111), the log up to then
is still the answer, and the case it stopped in says which volume.

## Running it

On the Mac, from the repository root (simh must run there too: the
script attaches `testdata/disks/ana163-N.dsk` by that relative path):

1. Make the volumes:

        go run ./testdata/ana163/gen

2. Start simh as you always do, behind the driver, with `--ctrl-e` (the
   script stops simh with Ctrl/E to attach each volume), in the same
   Terminal window:

        python3 testdata/tt143/ttprobe.py --ctrl-e --script testdata/ana163/ana163.script --log testdata/ana163/vax/ana163.raw -- vax <your simh .ini>

3. Boot, log in as SYSTEM, make sure DUA1: isn't mounted
   (`SHOW DEVICE DUA1:`), and at the `$ ` prompt press Ctrl/\. The
   script runs every case; it takes a few minutes. The log ends with
   `#### END`; log out and leave simh as you would.

4. Keep the containers as /REPAIR left them: they are VMS's repairs, for
   govax's to be compared with. Leave them in `testdata/disks/` (the
   `.orig` copies are the damaged volumes as they went in). Don't run
   `gen` again before subtask 8 has read them.

## What came back

The second run, 2026-12-10 (`vax/ana163.raw`), ran every case. The
phase doc's A.7 answers A.6's questions from it, and its progress log
has the detail. In brief:

- V0A to V0F: a clean run is the start line and OPENQUOTA; the fatal
  errors' messages and `$STATUS` (facility 165); which qualifiers VMS
  7.1 has (/HOMEBLOCKS yes; /LOCK_VOLUME, /SHADOW, /STATISTICS no);
  /LIST's layout; /USAGE's records, dumped; TESTER's OPENINDEX and
  LOCKVOL.
- V1A to V4A: each damaged volume's messages, in order, with their
  second lines.
- V1B to V4B, and V3C: what /REPAIR says and does, and /CONFIRM's
  questions. The containers VMS repaired were kept (local only, as
  `testdata/disks/ana163-N.vmsrepaired`) and compared with govax's
  repairs of the `.orig` copies block by block.

The tests that replay the log, in `internal/anldisk` unless named:

| Test | Holds govax to |
| ---- | -------------- |
| `TestProbeOracle` | each volume's first scan (V0B, V1A to V4A), message for message |
| `TestProbeRepairOracle` | the /REPAIR runs (V1B, V2B, V3C, V3B, V4B), questions and answers too, and the files left in [SYSLOST] |
| `TestUsageOracle` | /USAGE's 62 records (V0E), byte for byte but the time |
| `TestListing` | /LIST's rows (V0D), an extension header's included |
| `dclcmd`'s `TestAnalyzeDiskStructureDevice` | V0A's fatal errors and `$STATUS` |

Each makes the volumes again with `damage.ProbeVolumes`, so the tests
need no container. Where govax differs on purpose (FREESPADRIFT's
correct value after an ALLOCEXT, MANY.DAT's repair), the phase doc's
subtask 6 entry says why.
