# Phase 199 — ANSI volumes: labels, INITIALIZE, MOUNT, the tape ACP

**Status:** drafted 2026-12-20 with the tape program's plan, to reserve
the number; not started. The program's plan, decisions, and the
author's review are in
[Phase 197](PHASE-197%20-%20tapes%20plan%20and%20containers.md) (Parts A
to C). When this phase starts, its survey and decisions are written
here, and the subtasks below are revised from what the phases before it
found.

## Goal

ANSI-labeled tapes as VMS writes and reads them: the labels
(`internal/ansilabel`), INITIALIZE and MOUNT of a labeled tape with
their qualifiers and checks, and the tape ACP's file functions
(IO$_CREATE, IO$_ACCESS, IO$_DEACCESS, IO$_ACPCONTROL's positioning), so
a program can make and find files on a tape by name (the author's items
2 to 4).

## Survey

To be written when the phase starts, from the probe and the fixtures
the phases before it left.

## Decisions

The program's are Phase 197's Part B. This phase's own are written here
when it starts.

## Subtasks (draft)

1. `internal/ansilabel`, a leaf: VOL1, VOL2, HDR1 to HDR4, EOF1 to EOF4,
   EOV1 to EOV4, read and written; Julian dates (`cyyddd`); generation
   and version numbers both ways; ANSI and VMS file names (17
   characters, the quoted forms, HDR4); HDR2's fields and its
   implementation-dependent field; HDR3's RMS attributes in hex, from
   VMS's tapes; VOL2's owner and protection. A fuzz test.
2. INITIALIZE of a tape: the volume label and the empty file VMS writes,
   /DENSITY, /PROTECTION and /OWNER_UIC (VOL2), /LABEL=(OWNER_IDENTIFIER,
   VOLUME_ACCESSIBILITY), the first file's expiration and
   /OVERRIDE=EXPIRATION, the drive's protection.
3. MOUNT of a labeled tape: the label read and checked (INCVOLLABEL),
   /BLOCKSIZE (ILLANSIBS), /RECORDSIZE, /OVERRIDE=(ACCESSIBILITY,
   EXPIRATION, IDENTIFICATION, OWNER_IDENTIFIER), /PROTECTION, /[NO]HDR3,
   /[NO]UNLOAD, /[NO]WRITE, NOVOLACC and NOFILACC; `$MOUNT`'s tape items
   taken; DISMOUNT, which without /NOUNLOAD takes the reel out of the
   drive (detaches it), as simh's VMS 7.1 did (tp197's U01: the probe's
   DETACH afterwards found "Unit not attached"; moved here from Phase
   197's subtask 5); SHOW DEVICE/FULL and `F$GETDVI` of a mounted tape.
4. The tape ACP's file functions: IO$_CREATE (at the end of the volume
   set, at BOT with FIB$V_REWIND, at FIB$V_CURPOS), IO$_ACCESS (a name,
   wildcards, version 0, FIB$V_REWIND), virtual blocks within a file
   section, IO$_DEACCESS's trailer labels, IO$_MODIFY (a no-op, the
   user-label attributes BADATTRIB), the attributes read and written.
5. IO$_ACPCONTROL's tape functions: REWINDFIL, REWINDVOL, POSEND,
   NEXTVOL, SPACE, CLSEREXCP.
6. The probe ans199 and `TestANS199Oracle` (captures and tapes).
7. The documents.

## Probe

`ans199`, run on the author's simh VAX by `govax probe` (Phase 197,
subtask 6) before the code it settles; its captures and its `.tap` files
are committed in `testdata/ans199`, and its oracle compares both (Phase
197, Decision 11).

## Where things stand

Drafted; not started.

## Progress log

### 2026-12-20

- Drafted from Phase 197's plan, to reserve the number.
