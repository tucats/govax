# ans199: ANSI tape volumes and the magtape ACP

Phase 199's probe (`docs/planning/PHASE-199 - ANSI tape volumes.md`,
subtask 6). It asks VMS 7.1 to INITIALIZE and MOUNT labeled tapes, with
their qualifiers and the protection, owner, and accessibility checks,
and it asks the magtape ACP for each of its file functions, a `$QIO` at
a time: IO$_CREATE, IO$_ACCESS, IO$_DEACCESS, IO$_MODIFY, READVBLK and
WRITEVBLK of a file, and IO$_ACPCONTROL's tape functions. VMS's answers
settle the choices that the phase doc's progress log lists as
unconfirmed for subtasks 2 to 5.

The probe was written after govax's ACP had a first form from the
manuals, so it was run at govax before the author ran it on simh. Every
case passed at govax on 2026-12-20, which means only that the script
works there. What govax answered is not what the oracle compares.

The reels are tape images in simh's `.tap` format
(`docs/planning/TAPE-FORMAT.md`). They hold only the probe's own data,
so they may be committed.

## The files

- `ans199.probe` lists the script, the files sent, the reels, and the
  capture.
- `ans199.script` holds the cases, run at OPA0: as SYSTEM.
- `ANS199.MAR` is ANS199, the program that SETUP builds. It reads a
  command a line at a time after the prompt `ACP> `, and issues each as
  a `$QIOW` to the channel that its ASSIGN command assigned. After each
  it writes R0 and the I/O status block, as drv198's DRV198 does
  (`R0=%Xvalue IOSB=%Xstatus N=count DEP=%Xsecond-longword`); after an
  ACP function, the FIB's file ID and wildcard context and the result
  name (`FID=(num,seq,rvn) WCC=context NAME=name`); after a LOOKUP or
  OPEN that succeeds, the record attributes as eight longwords and the
  creation and expiration dates; after a read, where the data went
  (`SUM=`, `LO=`, `HI=`). The FIB is kept from one function to the
  next, as the ACP left it, but a name clears its file ID. RESULT 0
  leaves out the result name's arguments, ATRS 0 a lookup's attribute
  list, and FIBLEN n gives the FIB's descriptor another length, for
  case B01. The program's header lists its commands and modifiers.
- `ANS199D.COM` is `@ANS199D drive`, drv198's DRV198D.COM under the
  probe's name: the drive's `F$GETDVI` items, a line each, then SHOW
  DEVICE/FULL.
- `fixtures/files.tap` is tp197's `vax/files.tap`, which VMS 7.1
  wrote: the volume FILES1 with six files that COPY wrote.

## The reels

| Reel | Made as | In | Brought back to |
| ---- | ------- | -- | --------------- |
| SCRATCH | blank | MUA0: from the start (the probe's LOAD) | `vax/scratch.tap`: SCR002 with the A cases' files |
| FILES | a copy of `fixtures/files.tap` | MUA1:, write-locked, before F01 | not brought back; the fixture is never written |
| PROT | blank | MUA2:, before P01 | `vax/prot.tap`: PROT01, with VOL2's protection and owner |
| ACCESS | blank | MUA3:, before C01 | `vax/access.tap`: ACC001, with an owner identifier and an accessibility character |

The script changes reels between cases with the connection's
`TAPE_LOAD` and `TAPE_UNLOAD` (docs/SCRIPTING.md, "Tapes").

## The setup

The built-in `simh` connection, or the author's copy of it in
`~/.govax/default_root/connections/simh.connection`, with `TAPE_LOAD`
and `TAPE_UNLOAD`. The tape drives are simh's TQ as it comes: MUA0: to
MUA3:, a TU81 each, empty at the boot. Nothing on the VAX needs
changing first: the cases that need another UIC change SYSTEM's own
with SET UIC, and CLEANUP puts it back, with SYSTEM's privileges, the
drives' protections, and nothing left mounted or allocated, however
the run ends.

## Running it

    govax probe --connection simh testdata/ans199

The run asks for SYSTEM's password. It types some 450 commands, most of
them to ANS199, and should take 15 to 25 minutes.

At govax, the same probe runs with `--connection govax` (with `HOME`
set to a scratch directory, so that it is a system of its own). Give it
`--output` for the capture. Such a run also brings its reels back into
`vax/`, where they take the place of VMS's, so run it on a copy of the
directory.

## The cases

| Case | What it asks |
| ---- | ------------ |
| S00 | VMS's version, the probe's directory, SHOW DEVICE MU |
| S01 | ANS199 itself: a command, a modifier, and a control function it doesn't know; a LOOKUP and a REWINDVOL on a drive with nothing mounted |
| S02 | SET UIC, which the P and C cases use: a UIC, an identifier, `[NOBODY]`, a bad UIC, the command without CMKRNL; F$USER and SHOW PROCESS after each |
| B01 | a bisection of the first two runs' BADPARAM, on its own volume, BIS001: lookups and opens of files that are there with the FIB's access bits (none, NOWRITE, WRITE), a wildcard, a file ID with and without FINDFID, a directory ID, and the shortest FIB; creates without a version and with IO$M_ACCESS but not FIB$M_WRITE; every file closed before the next function |
| I01 | INITIALIZE with a label of 7 characters, a quoted one with a blank, a lower-case one on the blank reel; the drive before and after MOUNT; SHOW DEVICE; TAPE$; DISMOUNT |
| I02 | INITIALIZE of a mounted labeled volume, and of one not mounted; MOUNT by the old label and the new |
| M01 | MOUNT with the wrong label, with /OVERRIDE=IDENTIFICATION and none, with a logical name; the logical names |
| M02 | MOUNT/BLOCKSIZE of 10, 17, 65,535, and 18; /RECORDSIZE larger than the block and smaller; DEVBUFSIZ and RECSIZ after each |
| M03 | MOUNT/NOWRITE, /SYSTEM, /GROUP, /SHARE, /QUOTA, and /FOREIGN of a labeled tape |
| A01 | the empty volume: lookups by name and wildcard, an OPEN by name and with no name or file ID, DEACCESS and MODIFY with no file, a read and a write with no file |
| A02 | A.DAT created and opened with variable records of 80 bytes; three blocks written; a read of the file being written; an OPEN while it is open; DEACCESS; a lookup and an OPEN; reads to the end and past it; a write of a file opened for reading |
| A03 | B.DAT created and not opened, without attributes; C.DAT with an expiration date (1-JAN-2030), fixed records of 512 bytes; D.DAT undefined; a name of 28 characters with stream records; F.DAT;7 created and not opened |
| A04 | wildcard lookups and their context (FIB$L_WCC) through every file and past the last; `*.DAT`, `%.DAT;*`; versions 7, 6, 0, and -1; the long name in upper and lower case; lookups from the current position; a name with a `*` and no FIB$V_WILD; no name and no file ID; a file ID that is there and one that isn't |
| A05 | each file's record attributes and dates; ATR$C_BLOCKSIZE (11), ASCNAME (16), HDR1_ACC (30), ENDLBLAST (15), BUFFER_OFFSET (48), USERLABEL (12), UIC (21), FPRO (22), REVDATE (18), FILNAM (5) |
| A06 | IO$_ACPCONTROL with A.DAT open: SPACE forward and back, past the end and the beginning, SPACE 0, REWINDFIL, REWINDVOL, POSEND, NEXTVOL, CLSEREXCP, MODIFY; then with no file open: SPACE, REWINDFIL, CLSEREXCP, REWINDVOL and a lookup from there, POSEND and a lookup from there |
| A07 | G.DAT created at POSEND's place with FIB$V_CURPOS; three blocks written; a read before and after SPACE 0; SPACE back and reads; SPACE back and a write in the middle; the file read again |
| A08 | an append to G.DAT, the last file (FIB$M_WRITE without UPDATE); an OPEN for UPDATE closed unwritten; IO$_ACCESS with IO$M_CREATE of a file not there; IO$_CREATE without IO$M_CREATE; a CREATE while a file is open |
| A09 | a create at C.DAT's place and a write of C.DAT before its expiration date; the same write after MOUNT/OVERRIDE=EXPIRATION |
| A10 | MOUNT/NOHDR3: a file created with a short name and one with a long name, and their labels on the reel |
| A11 | MOUNT/NOWRITE: a create and an OPEN for writing refused; ANS199 ending with a file open; SHOW DEVICE; DISMOUNT |
| F01 | FILES, write-locked: MOUNT; the six files by wildcard; TP197T.TXT and TP197B.BIN read; a space past the end; the long name; a create, an OPEN for writing, and POSEND |
| P01 | INITIALIZE/PROTECTION=(S:RWED,O:RWED,G:RE,W)/OWNER_UIC=[200,200] of PROT; MOUNT and the drive as SYSTEM sees it |
| P02 | PROT as a stranger, `[300,300]` with no privileges: MOUNT, /NOWRITE, /PROTECTION, /OVERRIDE=EXPIRATION, INITIALIZE |
| P03 | PROT as `[200,201]`, a member of the owner's group, and as `[200,200]`, its owner: MOUNT, /OVERRIDE=EXPIRATION; then SYSTEM's MOUNT/PROTECTION/OWNER_UIC |
| C01 | INITIALIZE/LABEL=(OWNER_IDENTIFIER:"ANS199",VOLUME_ACCESSIBILITY:"A") of ACCESS; MOUNT without and with /OVERRIDE=ACCESSIBILITY; the same, and /OVERRIDE=OWNER_IDENTIFIER, as a stranger; INITIALIZE over it without the override |

## The first run (2026-12-20)

The author's first run passed S00 to A03 and stopped in A04: a lookup
by file ID 3, when the tape held one file, spaced simh off the end of
its data (`%SIM-ERROR: Unexpected internal error while processing event
for TQ0 which returned 66 - I/O error`), the defect drv198's first run
met (TAPE-FORMAT.md, section 9). A04 lost its lookup of a file ID past
the last file.

In A01 to A04, VMS refused every IO$_ACCESS with SS$_BADPARAM, and
every IO$_CREATE with IO$M_ACCESS; a CREATE without a version was
SS$_BADFILEVER. Only `CREATE F.DAT;7` worked: a version, no
IO$M_ACCESS, and no result name returned. B01 is the next run's first
case, to find what ANS199 passes that the ACP refuses; it runs alone
with `--case S00,B01`.

## The second run (2026-12-20)

B01's first form, run alone, met BADPARAM in every lookup, with the
result name, the attribute list, and the FIB past its file ID each left
out; a create with FIB$M_WRITE worked. Its DEACCESS, with no FIB, was
SS$_INSFARG, which left the file open without its trailers, and the
next create spaced simh off the end of the data. ANS199's DEACCESS now
passes the FIB, and B01 tries the FIB's access bits and the lookup's
forms instead.

## The third run (2026-12-20)

B01's second form, alone, found it: the magnetic tape ACP refuses a
lookup or open by name with SS$_BADPARAM when FIB$W_DID is 0, and with
the directory ID (4,4,0) the same lookup worked and gave the result
name. ANS199 now starts with that directory ID, and B01 sets it to 0
first. The run also showed:

- a lookup by file ID needs FIB$M_FINDFID (SS$_NOSUCHFILE without it,
  though the ACP still goes to the file: the first run's file ID 3,
  past the one file on that reel, spaced simh off the end of its data);
- a lookup by file ID gives no result name;
- a create with no version is SS$_BADFILEVER, and IO$M_ACCESS without
  FIB$M_WRITE is SS$_BADPARAM, both with the directory ID 0;
- the ACP's functions leave the IOSB's second longword 0;
- a file's attributes have FAT$M_NOSPAN (8) added to its record
  attributes, and a file created with no expiration date has the
  creation date as its expiration date.

The A cases' creates now give a version and FIB$M_WRITE, so they make
the files the later cases read; B01 tries the directory ID (1,1,0) and
the refused creates again with (4,4,0).

## The fourth run, the first whole one (2026-12-20)

`vax/first.capture` is the first run of the whole probe, kept for the
refusals it records; the oracle reads the next run's. It showed:

- a lookup by name needs a version, wildcards included (SS$_BADFILEVER,
  though on the empty volume a lookup without one was SS$_NOSUCHFILE);
  `;0` is the latest version, `;6` and `;-1` are SS$_NOSUCHFILE;
- with the directory ID nonzero a lookup is by name: no name, or one
  with a wildcard but no FIB$M_WILD, is SS$_BADFILENAME, even with a
  file ID and FIB$M_FINDFID;
- a wildcard lookup leaves FIB$L_WCC 1 each time and goes on from the
  tape's position; at the end it is SS$_NOMOREFILES, the file ID and
  context cleared;
- IO$_DEACCESS, IO$_READVBLK, and IO$_WRITEVBLK with no file accessed
  fail in R0 with SS$_FILNOTACC (and IO$_ACPCONTROL's tape functions in
  the IOSB); a read of a file open for writing is SS$_NOPRIV in R0; an
  access with a file already accessed is SS$_FILALRACC in R0;
- IO$_MODIFY with no file accessed succeeds;
- IO$_ACCESS with IO$M_CREATE gives SS$_CREATED with no attributes;
  IO$_CREATE without IO$M_CREATE succeeds and makes nothing;
- a create on a volume mounted /NOWRITE is SS$_WRITLCK, and still gives
  the result name;
- a create with no record attributes gets fixed records of 2048 bytes,
  carriage-return carriage control;
- a mounted volume gives the device its owner and its protection (the
  volume's read and write, and physical and logical for every class);
- a stranger's MOUNT of a protected volume is MOUNT-F-NOPRIV, and
  INITIALIZE over it INIT-F-NOBYPASS; a nonblank accessibility field is
  MOUNT-F-FILACCERR and INIT-F-FILACCERR.

Most of A05 to A11 met SS$_BADFILEVER, their names having no version,
and A09's create at the current position, after a lookup that failed,
was at the beginning of the tape. Their names now have versions,
ANS199 shows the FIB's directory ID too (A06's lookups after
IO$_ACPCONTROL were SS$_BADPARAM, as though the ACP had cleared it), A04
looks files up by file ID with the directory ID 0, and NEXTVOL is asked
with no file open, where the run showed it safe.

The first run's cases already showed several things govax does
otherwise:

- An ACP function on a drive with nothing mounted, and a DEACCESS,
  read, or write with no file accessed, fail in `$QIO` itself (R0
  SS$_DEVNOTMOUNT or SS$_FILNOTACC), not in the IOSB.
- SET UIC leaves `$STATUS` %X00030001.
- MOUNT/BLOCKSIZE=65535 of a labeled tape mounts it; /QUOTA is ILLOPT.
- MOUNT/FOREIGN of a labeled tape keeps its label (SCR002).
- SHOW DEVICE of a tape mounted /NOWRITE shows `wrtlck` on its second
  line.
- IO$_DEACCESS on a tape needs the FIB (SS$_INSFARG without it).
- A file's version V is written in HDR1 as generation (V-1)/100+1
  and generation version (V-1) mod 100, as far as `F.DAT;7` shows
  (generation 1, version 06); an empty file's HDR3 has end-of-file
  block 0.

## The fifth run, the oracle's (2026-12-20)

The second run of the whole probe ended without a failure: its capture
is `vax/ans199.capture`, and its reels `vax/scratch.tap`,
`vax/prot.tap`, and `vax/access.tap`. Beyond the fourth run's rules, it
showed:

- a lookup by file ID (the directory ID 0) goes forward from the
  tape's position only, unless FIB$M_FINDFID asks it to look over the
  whole tape; a lookup by name with the directory ID 0 is
  SS$_BADPARAM; a lookup by name without FIB$M_REWIND wraps round to
  the beginning; the result name comes back only for a lookup by name;
- name errors (BADFILEVER, BADFILENAME) are found only against a file
  to compare with: on an empty volume every lookup is SS$_NOSUCHFILE;
- a create at the current position writes over a file that hasn't
  expired (A09's C.DAT): there is no expiration check;
- HDR3 holds a create's record attributes as given; a file without
  them has fixed records of the block size, carriage return; HDR1's
  expiration date is the creation date unless the attribute list gives
  one; a mount /NOHDR3 writes neither HDR3 nor HDR4, the name cut to 17
  characters in HDR1, the result name whole;
- IO$_ACCESS with IO$M_CREATE writes HDR1 without dates, HDR2 with
  undefined records of the block size and no carriage control, and
  keeps none of the attributes given;
- the attributes of a file whose labels have no HDR3 come from HDR2:
  the record size and the largest record, no end-of-file block;
  ATR$C_BLOCKSIZE is HDR2's block length, ATR$C_HDR1_ACC HDR1's
  accessibility character, ATR$C_BUFFER_OFFSET 0, ATR$C_UIC the
  device's owner, ATR$C_FPRO 0, ATR$C_FILNAM the name in RAD-50;
  ATR$C_USERLABEL and ATR$C_ENDLBLAST are SS$_BADATTRIB, after the
  lookup has stored the file ID and the name;
- IO$_MODIFY clears the FIB's file ID and directory ID; IO$_DEACCESS
  stores the file ID, its relative volume 0;
- IO$_ACPCONTROL's REWINDVOL and POSEND with a file open are
  SS$_FILALRACC; SPACE past the file's end is SS$_ENDOFFILE and before
  its beginning SS$_BEGOFFILE, the count 0 when it fails; NEXTVOL and
  REWINDFIL with no file open are SS$_FILNOTACC, CLSEREXCP and
  REWINDVOL succeed;
- a mounted volume with a VOL2 makes its owner the drive's owner UIC
  and its protection the drive's, its read and write as VOL2 gives them
  and execute and delete (logical and physical) granted to every
  category: [200,200] and S:RWPL,O:RWPL,G:RPL,W:PL for
  /PROTECTION=(S:RWED,O:RWED,G:RE,W); MOUNT/PROTECTION and /OWNER_UIC
  give theirs, the protection as given; a volume without a VOL2 is the
  mounter's, its protection all access;
- /OVERRIDE=ACCESSIBILITY needs no privilege, and
  /OVERRIDE=OWNER_IDENTIFIER changes nothing;
- INITIALIZE/PROTECTION writes VOL1 with accessibility `1` and label
  version `4`, HDR1 (and EOF1) with accessibility `1`, and
  `VOL2D%C000200A00200` for (S:RWED,O:RWED,G:RE,W) and [200,200]; what
  those characters encode is the follow-up probe ans199b's question.

## The oracle

Multitest's `TestANS199Oracle` runs the probe at govax, a multiuser
system with the node name SIMVAX, its clock started at the VAX run's
start (2026-12-20 20:45) so that the labels carry the same dates, and
DEFAULT's identifier added, as the VAX's rights database had it. It
compares each case but S00 with `vax/ans199.capture` after masks for
what a run's history leaves (operation counts, lock names, process
IDs), and the reels govax writes with `vax/*.tap`, record by record.
`ans199Differ` and `ans199ReelDiffer` list what govax doesn't yet do as
VMS did, with the reason; the oracle checks them for stale entries. The
only entries are prot.tap's VOL1, VOL2, HDR1, and EOF1, VMS's encoding
of a volume's protection, for ans199b.

With `ANS199_DUMP=FILE` govax's capture is written to FILE; with
`ANS199_CASES=DIR` each case's masked text, VMS's and govax's, and
govax's reels are written to DIR.
