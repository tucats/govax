# vol194: SET VOLUME

Phase 194's probe (`docs/planning/PHASE-194 - SET VOLUME.md`, subtask
2): what VMS 7.1's SET VOLUME does to a mounted volume, and what the
volume's home block and security profile then decide.

- **Where each value goes.** Each qualifier is set alone (case B) and
  the volume looked at with HOM194: the home block, INDEXF.SYS's VBN 2,
  decoded a field at a time, and SECURITY.SYS's first record, the
  volume's profile, as its items. That shows which field and which
  volume characteristics bit each qualifier writes, whether
  SECURITY.SYS changes too, and whether the revision date moves.
- **Which qualifiers VMS 7.1 VAX takes** (case A: STRUCTURE_LEVEL,
  VOLUME_CHARACTERISTICS, WRITETHROUGH, and SUBSYSTEM are later or
  Alpha's), their values' ranges and defaults (B), and their errors
  (C).
- **What a dismount keeps** (D01), and whether SET VOLUME writes a
  mount's own `/OWNER_UIC` and `/PROTECTION` into the home block (D02).
- **SET SECURITY/CLASS=VOLUME** (G01): what it writes, where the
  volume's ACL goes, and whether the ACL survives a dismount.
- **Who may** (E): TESTER, neither the owner nor privileged; the
  owner; CONTROL by an ACL entry; VOLPRO, on a /SYSTEM volume without
  SYSNAM and on a private volume TESTER mounted. `/ACCESSED` without
  OPER.
- **What the volume's protection refuses** (F): TESTER's directory,
  type, create, copy in and out, append, rename, SET SECURITY, and
  delete in `DUA2:[VOL194]`, for the world's W:, W:R, W:RW, W:RWC, and
  W:RWD; then SYSTEM with every category R, without privileges and
  with each of SYSPRV, READALL, and BYPASS.
- **The label** (H01): VOLNAM, LOGVOLNAM, the DISK$ name, and MOUNT
  under the old label and the new.
- **Retention** (I01): a file's expiration date when it is made, read,
  and written.
- **Erase on delete** (J): what a deleted file's blocks hold afterwards,
  for the volume's ERASE_ON_DELETE, neither, SET FILE/ERASE_ON_DELETE,
  DELETE/ERASE, and PURGE/ERASE. LB194 reads the volume's logical
  blocks while it is mounted Files-11, so no foreign mount is needed.

## The files

- `vol194.probe` — the probe.
- `vol194.script` — the cases, at OPA0: as SYSTEM.
- `HOM194.COM` — `@HOM194 device`: the home block's fields (`#HOM`
  lines, in hex; the labels and names in quotes; any byte of the
  reserved areas that isn't zero), then SECURITY.SYS's header and items
  (`#SEC` lines). It reads both files with DCL's READ, so their first
  records must be 512 bytes.
- `LB194.MAR` — the block reader, a foreign command (LOG_IO):
  `LB FIND device marker` reads every block and counts those holding
  the marker, setting the local symbols LB_COUNT and LB_FIRST;
  `LB SHOW device lbn` shows a block's first 64 bytes and whether every
  byte of it is the same.
- `MRK194.COM` — `@MRK194 file marker`: eighty records of the marker
  repeated, so that every block of the file holds it.
- `U194.COM` — the script's housekeeping (mount, dismount, the values
  put back, PUTBACK, and AUTH, AUTHORIZE run from SYS$SYSTEM, where it
  finds SYSUAF.DAT), so that the lines the script types fit the screen.
- `VOL194J.COM` — the batch jobs: TESTER's E1 to E4, E4P, and F, and
  SYSTEM's S.

## Running it

As mnt193: the connection `mnt191`, SCR191 in DUA2:, DUA3: empty, and
TESTER, UIC [200,201], with TMPMBX and NETMBX.

    govax probe --connection mnt191 testdata/vol194

SETUP grants TESTER VOLPRO as an authorized privilege (`MODIFY
TESTER/PRIVILEGES=VOLPRO`, not a default one, through U194's AUTH) and makes `DUA2:[VOL194]`,
TESTER's, open to the world, with KEEP.TXT and APP.TXT. Each case
starts by mounting SCR191 /SYSTEM and ends by dismounting it, giving
back what it changed (U194's RESTORE: label SCR191, owner [1,4],
protection (S:RWCD,O:RWCD,G:RWCD,W:RWCD), file protection
(S:RWED,O:RWED,G:RE,W), extension 5, accessed 3, windows 7, no
retention, no data checks, no erase, high-water marking, mount
verification). PUTBACK also deletes `[VOL194]`, the volume's ACL, and
the logs, and takes VOLPRO back from TESTER.

What the run can't give back: the volume's user name, which case B12
leaves as SYSTEM (`/USER_NAME` with no value is the process's), and the
revision date, if SET VOLUME moves it. The first run's S00 records the
volume as it was.

Case I01 waits two and a half minutes. Case J reads the whole volume
(138,672 blocks) twice per case, 64 blocks a read.

## The run

The author ran the probe on VMS 7.1 at the simh VAX on 2026-12-19
(39 cases); `vax/vol194.capture` is that run. multitest's
`TestVOL194Oracle` runs the probe at govax and compares each case with
it, S00 (each system's own setup) left out. What can't read the same on
two systems is masked first (`vol194Masks`): the volume's creation date,
the profile's check (its first longword, the XOR of the rest), its item
2 (0200 on SCR191 alone, 0208 as ods2 writes it), file IDs and times,
the boot block at LBN 0, where the files' blocks are, HELP's texts, and
a SYNCHRONIZE of a job VMS had already lost. Every case matches after
that; `TestVOL194Diff` compares a saved govax capture (`VOL194_DUMP`,
`VOL194_GOT`) without running the probe again.
