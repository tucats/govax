# mnt193b: what mnt193 left open

Phase 193's second probe (`docs/planning/PHASE-193 - mount services.md`,
subtask 2, A.2): the questions the first run, `testdata/mnt193`, raised
or couldn't answer.

- **The messages.** `$DISMOU` writes the DISMOUNT facility's messages
  itself (CANNOTDMT, USERFILES, INSTIMAGE, MARKEDDMT), and mnt193 saw
  the codes of only the three that ended a call. M01 lists every
  message of the facility (115) that F$MESSAGE knows, with its code.
  M02 does the same for MOUNT (114), whose messages `$MOUNT` writes
  under MNT$M_MESSAGE.
- **The item codes.** mnt193's B01 gave `$MNTDEF`'s named codes, 1 to
  `^X29` with gaps. N01 tries each code in the gaps, with a longword 0,
  to see which ones VMS 7.1 takes and which are BADPARAM.
- **G08 again.** mnt193's G08 submitted the probe directory's copy of
  MNT193J.COM, from which TESTER couldn't run MN193. This one runs
  TESTER's own copy.
- **A volume marked for dismount.** K01: a system volume marked while
  another job holds a file open on it: its DISK$ name, SHOW
  DEVICE/FULL, a `$MOUNT` of each kind, and a `$DISMOU` plain, with
  OVR_CHECKS, and with ABORT, while it is marked. K02: a private volume
  marked while its own process holds a file open: its names, and the
  device's allocation once the file is closed.
- **VOLPRO or the volume's owner.** In mnt193's D09, TESTER mounted
  with NODISKQ, DISKQ, OWNER, VPROT, and OVR_IDENT, which the manual
  gives to VOLPRO or the volume's owner, though TESTER is neither.
  SCR191's volume protection gives the world control access, so V01
  takes it away (SET VOLUME/PROTECTION, W:RWD) and runs TESTER's
  mounts again (MNT193J.COM's case V), then gives it back.

## The files

- `mnt193b.probe` — the probe. It sends mnt193's MN193.MAR,
  MNT193J.COM, MNT193D.COM, and MNT193H.COM from `../mnt193`, and
  MSG193.COM from here.
- `mnt193b.script` — the cases, at OPA0: as SYSTEM, the operator.
- `MSG193.COM` — `@MSG193 facility first last`: each message number
  from first to last (decimal) that F$MESSAGE knows, as `#MSG %Xcode
  text`. The codes carry no severity, so every text shows `-W-`.

## Running it

As mnt193: the connection `mnt191`, SCR191 in DUA2:, DUA3: empty.

    govax probe --connection mnt191 testdata/mnt193b

PUTBACK deletes the files K01 and K02 write on SCR191 and TESTER's
copies, gives SCR191 its volume protection back,
`(S:RWCD,O:RWCD,G:RWCD,W:RWCD)` (mnt193's D01 shows it), and DUA2 its
device protection, and leaves DUA2 dismounted.

## The cases

| Case | What it asks |
| ---- | ------------ |
| S00 | VMS's version, the drives, the operator |
| M01 | the DISMOUNT facility's messages and codes |
| M02 | the MOUNT facility's messages and codes |
| N01 | `$MOUNT` with each unnamed item code, `^X13` to `^X2A` |
| G08 | TESTER's assisted `$MOUNT` without TMPMBX and PRMMBX |
| K01 | a system volume marked for dismount, another job's file open |
| K02 | a private volume marked for dismount, its own file open |
| V01 | TESTER's VOLPRO-or-owner options, the world's control access to SCR191 taken away |

## The run

`vax/mnt193b.capture` is the author's run on VMS 7.1 at the simh VAX,
2026-12-19, every case passing. What it showed is in the phase doc's
"What the second probe showed": M01 and M02 are vmsdef's
`mntmessages.go`; N01 is mountrtl's `mountItemRules` and
`TestUnnamedItemCodes`; G08 is the MOUNT/ASSIST rule (TMPMBX or
PRMMBX); K01 and K02 are mountrtl's `TestDismountService` and
`TestMarkedPrivateVolume`; V01 is dclcmd's `mayOverride`, a private
mount asking no privilege.

In G08 no request reached the operators, so its WAIT for one ran its
ELSE ("no request came") and REPLY/ABORT=0 found no such request: the
case passed, as it was written to.

multitest's `TestMNT193Oracle` (subtask 11) is to run the probe at
govax and hold it to the capture.
