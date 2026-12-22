# bck201: BACKUP on tape

Phase 201's probe (`docs/planning/PHASE-201 - BACKUP on tape.md`):
VMS 7.1's BACKUP writing, listing, restoring, and comparing save sets on
tape, on the author's simh VAX (a VAX 8600, `MUA1:` a TU81 on the TQ).
It settles what the manual and tp197's `saveset.tap` leave open: the
labels BACKUP writes itself (VOL1 on /REWIND, HDR1 and HDR2, EOF1 and
EOF2, EOV1 and EOV2 at the end of a reel), its label checks and
questions at the terminal, the tape qualifiers, a damaged block, and a
save set across two reels.

## Files

- `bck201.probe` lists the script, the files sent, and the reels.
- `bck201.script` holds the cases, run at OPA0: as SYSTEM.
- `BCK201M.COM` makes the data files in the probe's directory, the same
  bytes on any system: MID.DAT (160 records) and BIG1.DAT and BIG2.DAT
  (2,800 records each, some 1.4 megabytes together, more than a reel of
  a million bytes holds), each record 250 bytes, its number, a space,
  and a letter repeated.
- `BCK201J.COM` is case M04's batch job: the save set across two reels
  with /ASSIST, then its listing.
- `BCK201Q.COM` deletes the jobs an earlier run left in the queue.
- tp197's `TP197D.COM` (the drive's items and SHOW DEVICE/FULL),
  `TP197T.TXT`, and `tp197b.bin` are sent too, the last two as the small
  files the save sets hold.
- `fixtures/damaged.tap` is tp197's `vax/saveset.tap`, which VMS wrote,
  with one byte changed in the second block of its first save set,
  TP197.BCK (the block holding TP197B.BIN's data), the record's error
  flag left clear: simh stops when VMS reads a flagged record
  (`testdata/simh`'s tqflag). `mkfixtures/main.go` writes it (`go run
  ./testdata/bck201/mkfixtures`).

## The reels

| Reel | Made | Cases |
|------|------|-------|
| BLANK1 | blank | W01, W02, W09, R01, R02: label BCK001, several save sets |
| NAMED | blank | W03: labelled from the save set's name |
| NEWREEL | tp197's `fixtures/notansi.tap` | W03: loaded after NEW (an empty reel there halts simh) |
| EXPIRY | blank | W04: an expiration date in the future |
| PROT | blank | W05: protection, owner, density |
| BLOCKS | blank | W06: block and group sizes |
| NONANSI | tp197's `fixtures/notansi.tap` | W07: an 80-byte record that isn't VOL1 |
| LABELLED | blank | W08: initialized, mounted labelled, then foreign |
| EXACT | blank | W10: /EXACT_ORDER |
| DAMAGED | `fixtures/damaged.tap` | R03: a block changed |
| MV1, MV2 | blank, a million bytes each | M01 to M03: a save set across both |
| AS1, AS2 | blank, a million bytes each | M04: the same, in a batch job |

Every reel is brought back into `vax/` after the run.

## The cases

| Case | What it asks |
|------|--------------|
| S00 | VMS's version, the files the save sets hold, the drive |
| W01 | a blank reel, not mounted: BACKUP's own mount refused (QUIT, which unloads the reel); OVERWRITE with /REWIND/LABEL; the drive after it; the listing |
| W02 | save sets appended: the label given, the label taken from the save set's name, a name that matches no label (QUIT) |
| W03 | a blank reel labelled from the save set's name (OVERWRITE), one appended; a save set for another label, NEW, and a blank reel loaded for it; OVERWRITE of a labelled reel |
| W04 | /TAPE_EXPIRATION in the future; a /REWIND over the unexpired reel (QUIT); /IGNORE=LABEL_PROCESSING |
| W05 | /PROTECTION, /BY_OWNER, /DENSITY with /REWIND; /DENSITY without it |
| W06 | /BLOCK_SIZE 10000, 2048 with /GROUP_SIZE=3, 65535 with /GROUP_SIZE=0 and /NOCRC, 2047, 65536 |
| W07 | a reel that isn't ANSI: /NOREWIND (QUIT), then /REWIND (OVERWRITE, if asked); the listing |
| W08 | a reel the user mounted labelled, then foreign |
| W09 | /RELEASE_TAPE |
| W10 | /EXACT_ORDER: a label out of order (QUIT), the tape's own label kept, with /IGNORE=LABEL_PROCESSING |
| R01 | listings: the reel with no save set named, a wildcard, by name, from the tape's position, a save set not there |
| R02 | a restore, a restore with /SELECT, /COMPARE, and /COMPARE against a changed copy |
| R03 | the damaged reel: the listing, a restore (the block repaired from its XOR group?), a restore with /NOCRC |
| M01 | a save set across two blank reels (OVERWRITE each), BACKUP asking for the next at the terminal (/NOASSIST) |
| M02 | its listing from the second reel (VMS lists that volume alone, NOT1STVOL), then from the first across both |
| M03 | its restore across both reels, and the files compared |
| M04 | the same in a batch job with /ASSIST: the operator at OPA0: answers OVERWRITE for each blank reel and loads each reel BACKUP asks for through OPCOM |

BACKUP's questions are answered by the script's procedures: ASKED
answers a question a case expects; FINISH answers any other QUIT (or
OVERWRITE, where a case says), and ends a request for a volume, at the
terminal or through OPCOM, with Ctrl/Y, noting it, so that no case
hangs; READY and READWANTS load the reel asked for and answer YES.
Each BACKUP command is followed by its `$STATUS`.

What the first run showed shapes the cases (the phase doc's log of
2026-12-21): BACKUP's own mount refuses a blank reel, with /REWIND or
without ("its label does not match the one requested"), so each blank
reel's first save set answers OVERWRITE; QUIT unloads the reel, so the
reel is loaded again after each; and every command but M04's batch job
says /NOASSIST, since without it BACKUP asks through OPCOM and the
terminal waits.

## Running it

    govax probe --connection simh testdata/bck201

The connection must define TAPE_LOAD (with CAPACITY) and TAPE_UNLOAD,
as the built-in simh connection does. A run at govax (`--connection
govax`) writes its own reels into `vax/` too: delete them afterwards,
since `vax/` holds VMS's.
