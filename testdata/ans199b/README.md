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

At govax, multitest's `TestANS199bProbe` runs the same probe and checks
that it runs without a failure (with `ANS199_DUMP=FILE`, it writes its
capture to FILE). Every case passed at govax on 2026-12-20, which shows
only that the script works there.

## The oracle

Once VMS's run is in `vax/`, `TestANS199bProbe` will compare each case
but S00 with `vax/ans199b.capture`, and the reels govax writes with
VMS's, record by record, as `TestANS199Oracle` does for ans199.
