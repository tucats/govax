# ans199b: a tape volume's protection and owner, as VMS writes them

Phase 199's second probe (`docs/planning/PHASE-199 - ANSI tape
volumes.md`, subtask 8). ans199's case P01 showed that VMS 7.1's
INITIALIZE/PROTECTION/OWNER_UIC writes labels that govax's don't match.
For `/PROTECTION=(S:RWED,O:RWED,G:RE,W)/OWNER_UIC=[200,200]` they were:

- VOL1 with the accessibility character `1` (position 11) and the label
  standard version `4` (position 80);
- `VOL2D%C000200A00200`, then spaces;
- HDR1 and EOF1 with the accessibility character `1` (position 54).

One sample can't say what those characters encode. This probe
initializes fourteen reels, each with a different protection and owner,
and brings every reel back, so that the labels can be compared. Each
case also mounts its volume and writes the drive's owner UIC and
protection as `F$GETDVI` gives them, which is how VMS reads the labels
back.

The reels are tape images in simh's `.tap` format
(`docs/planning/TAPE-FORMAT.md`). They hold only the probe's own
labels, so they may be committed.

## The files

- `ans199b.probe` lists the script, the fourteen blank reels V01 to
  V14 (each brought back to `vax/vNN.tap`), and the capture. Its LOAD
  puts V01 in MUA0: before the script runs.
- `ans199b.script` holds the cases, run at OPA0: as SYSTEM. Between two
  cases, the connection's `TAPE_UNLOAD` and `TAPE_LOAD` put the next
  reel in MUA0:. The last reel stays there, and the probe's own last
  step takes it out.

## The cases

S00 shows VMS's version and the tape drives. Each other case
initializes its reel as VOLnnn and calls LOOK, which mounts the volume,
writes `OWNUIC=` and `VPROT=` from `F$GETDVI`, and dismounts it.

| Case | /PROTECTION | /OWNER_UIC | What it varies |
| ---- | ----------- | ---------- | -------------- |
| V01 | (S:RWED,O:RWED,G:RWED,W:RWED) | [200,200] | all access |
| V02 | (S,O,G,W) | [200,200] | no access |
| V03 | (S:R,O:R,G:R,W:R) | [200,200] | read only |
| V04 | (S:W,O:W,G:W,W:W) | [200,200] | write only |
| V05 | (S:E,O:E,G:E,W:E) | [200,200] | execute only |
| V06 | (S:D,O:D,G:D,W:D) | [200,200] | delete only |
| V07 | (S:RWED,O:RWED,G:RWED,W:R) | [200,200] | the world category alone |
| V08 | (S:RW,O:R,G:W,W) | [200,200] | each category its own |
| V09 | (S:RWED,O:RWED,G:RE,W) | [1,4] | the owner, against ans199's P01 |
| V10 | (S:RWED,O:RWED,G:RE,W) | [377,1] | the owner's group and member |
| V11 | (S:RWED,O:RWED,G:RE,W) | [37776,123456] | a large group and member |
| V12 | none | [200,200] | an owner without a protection |
| V13 | (S:RWED,O:RWED,G:RE,W) | [200,200] | with `/LABEL=VOLUME_ACCESSIBILITY:"A"`, mounted /OVERRIDE=ACCESSIBILITY |
| V14 | (S:RWED,O:RWED,G:RE,W) | none | the owner from the process's UIC, [200,200] by SET UIC |

## The setup

The same as ans199's: the built-in `simh` connection, or the author's
copy of it, with `TAPE_LOAD` and `TAPE_UNLOAD`, and simh's TQ as it
comes, MUA0: to MUA3: empty at the boot. Only MUA0: is used. CLEANUP
puts back SYSTEM's UIC and privileges and dismounts MUA0:, however the
run ends.

## Running it

    govax probe --connection simh testdata/ans199b

The run asks for SYSTEM's password. It loads fourteen reels in turn and
should take 5 to 10 minutes.

At govax, multitest's `TestANS199bProbe` runs the same probe (with
`ANS199_DUMP=FILE`, it writes govax's capture to FILE).

## The run (2026-12-20)

The author's run on simh ended without a failure: `vax/ans199b.capture`
and `vax/v01.tap` to `vax/v14.tap`. The labels show VMS's VOL2:

    VOL2D%Cwgggggammmmm

`D%C`, then two fields of six characters: the world's access and the
owner's group, then the group's access and the owner's member. Each
field is its number in six octal digits, the first offset by the
access: `0` for none (`000200`), `A` for read (`A00200`, member 123456
as `B23456`). A category that may write gets a blank field, with no
number:

| Case | /PROTECTION | VOL2 | VMS read back |
| ---- | ----------- | ---- | ------------- |
| V01 | (S:RWED,O:RWED,G:RWED,W:RWED) | `D%C` and blanks | owner [SYSTEM], all access |
| V02 | (S,O,G,W) | `D%C000200000200` | [DEFAULT], G and W: ED |
| V03 | read only | `D%CA00200A00200` | [DEFAULT], G and W: RED |
| V04 | write only | `D%C` and blanks | [SYSTEM], all access |
| V05, V06 | execute only, delete only | `D%C000200000200` | [DEFAULT], G and W: ED |
| V07 | (S:RWED,O:RWED,G:RWED,W:R) | `D%CA00200` and a blank | [200,4], G: RWED, W: RED |
| V08 | (S:RW,O:R,G:W,W) | `D%C000200` and a blank | [200,4], G: RWED, W: ED |
| V09 to V11 | ans199's | `D%C000001A00004`, `D%C000377A00001`, `D%C037776B23456` | each owner, G: RED, W: ED |
| V12 | none | no VOL2 | [SYSTEM], all access |
| V13 | ans199's, accessibility `A` | `D%C000200A00200` | [DEFAULT], all access |
| V14 | ans199's, the owner from SET UIC | `D%C000200A00200` | [DEFAULT], G: RED, W: ED |

So VOL2 keeps only the group's and the world's read and write, and keeps
write-only as read and write. A blank field reads back as read, write,
execute, and delete, and its number as the mounter's own (SYSTEM's
[1,4] gave V07 and V08 the owner [200,4]). The system's and owner's
access always read back RWED.

A protected volume's VOL1 has the implementation identifier
`DECFILE11A`, the label standard version `4`, and the accessibility
character `1`, unless /LABEL gives another (V13's `A`). Its HDR1 and
EOF1 have the accessibility character `1`. An unprotected volume's
VOL1 (V12, /OWNER_UIC alone) has none of these, and version `3`. VMS
mounted a `1` volume without /OVERRIDE=ACCESSIBILITY. V13, mounted
/OVERRIDE=ACCESSIBILITY, had its VOL2's owner but all access.

## The oracle

Multitest's `TestANS199bProbe` runs the probe at govax, dated as VMS's
run was, and compares each case but S00 with `vax/ans199b.capture`, and
the reels govax writes with VMS's, record by record, as
`TestANS199Oracle` does for ans199. Every case and every record
matches.
