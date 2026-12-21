# rms200b: RMS on a tape volume set

Phase 200's second probe (`docs/planning/PHASE-200 - RMS and DCL on
tape.md`, subtask 9; Decision 5). It asks VMS 7.1 to write a file past
the end of a reel, so that the tape ACP ends the volume, asks the
operator for the next one, and goes on there; to read the file back
across the volumes; to skip to the next volume with $NXTVOL; to cross
the volumes with DIRECTORY and COPY; and to refuse a wrong reel loaded
for the next volume. VMS's answers, its operator requests, and the
labels it writes at the end of a volume and the start of the next
settle how govax's tape ACP and RMS handle a volume set.

The probe was written before govax knew volume sets, as rms200 was, and
run at govax first only to try the script.

## The files

- `rms200b.probe` lists the script, the files sent, the reels, and the
  capture. It sends `../rms200/RMS200.MAR`, rms200's program (its
  README describes its commands).
- `rms200b.script` holds the cases, run at OPA0: as SYSTEM.
- `RMS200BQ.COM` deletes every job named RMS200BJ from a queue, P1.
  SETUP runs it on SYS$BATCH, which the first runs on simh used, since
  a queue's jobs outlive a shutdown and run again at the next boot.
- `RMS200BJ.COM` is the batch job each case submits, its case name as
  P1. It mounts the volume set in MUA1: (`MOUNT MUA1: RMS201,RMS202`),
  runs RMS200 with the case's commands as data lines, or a command, and
  dismounts the set, the reel left in.

## How a case runs

A case's job runs as SYSTEM in RMS200B, a batch queue of the probe's
own that SETUP makes anew and CLEANUP deletes, with its jobs, so that OPA0:, the
operator's terminal, is free while the job waits for the next volume.
The script's SERVE waits at OPA0: for OPCOM's request and answers it
(ANSWER): it keeps the request's number for REPLY, takes the reel out
of MUA1:, loads the reel whose label the request names (RMS201,
RMS202, RMS301, or RMS302, for a MOUNT or a REMOUNT), and types
`REPLY/TO=n` with the label as its text. It answers a second and a
third request the same way, noted, and aborts a fourth. Then it waits for the job's end, which `/NOTIFY` tells
at OPA0: as `Job RMS200BJ (queue RMS200B, entry n) completed` (or
`terminated with error status`): the script matches `) completed`,
since OPCOM's acknowledgment of a REPLY, `request n was completed by
operator`, has the word too. LOG waits with `SYNCHRONIZE/ENTRY` until
the job is gone, so that no case starts while the last one's job runs,
then types the job's log, where RMS200's and the commands' output is.

The first run on simh (2026-12-21) matched the acknowledgment as the
job's end from R01 on, so that each later case ran a job behind; only
W01 was sound. Its capture and reels were set aside, and the script
fixed as above. The second run found the first run's last two jobs
still in SYS$BATCH, run again at the boot, ahead of its own: hence the
probe's own queue, and RMS200BQ.COM.

The third run (2026-12-21) was sound from W01 to C01, its reels
byte for byte the first run's. D01's second DIRECTORY, which goes back
to RMS201, and X01's request after the wrong reel, "MOUNT new relative
volume 2 (RMS302)", were each asked again at once after the REPLY, since
the script's reply text was `rms200b`, not the label; the job waited
until it was aborted or stopped. Hence ANSWER's reply with the label,
and X02 and X03, the operator's other answers to a MOUNT NEW.

The fourth run (2026-12-21) was sound but for D01: its second
DIRECTORY, after the REMOUNT of RMS201 (answered with the label), asks
for RMS202 again, a third request, which SERVE then aborted; the job
waited on, asking nothing, until it was stopped two minutes later.
Hence SERVE's third answer, and R02, a request aborted on purpose.

## VMS's run

The fifth run (2026-12-21, VMS 7.1 on simh) is the one kept: 10 cases
passed, every reel byte for byte the fourth run's (set1 and set2 the
first's too). Its capture is `vax/rms200b.capture`, and its reels are
`vax/*.tap`. D01's second DIRECTORY needed three requests (RMS202, the
REMOUNT of RMS201, RMS202 again); R02's job, its request aborted, waited
without asking again until it was stopped seven minutes later, as the
script expects (the case passes with its note). What the runs showed
is in the phase doc's "Volume sets: what VMS 7.1 showed (rms200b)".

MUA1: is loaded with a capacity of a million bytes each time
(`TAPE_LOAD 1 reel CAPACITY 1`, simh's `SET TQ1 CAPACITY=1`), so that
BIG.DAT, 600 records of 2000 bytes, a D record to a block of 2048,
reaches the end of the tape after some 480 blocks.

| Case | What the job does | The request served |
| ---- | ----------------- | ------------------ |
| W01 | INITIALIZE MUA1: RMS201 first (at OPA0:); the job writes BIG.DAT, its $DISPLAY after the records, then SMALL.DAT after it | RMS202 |
| R01 | reads BIG.DAT to its end, then SMALL.DAT | RMS202 |
| N01 | one $GET of BIG.DAT, $NXTVOL, two more $GETs | RMS202 |
| D01 | DIRECTORY/FULL and DIRECTORY of the set | RMS202; then, for the second DIRECTORY, RMS201 (REMOUNT) and RMS202 again |
| C01 | COPY/LOG of BIG.DAT to the disk, DIRECTORY/SIZE=ALL of the copy, TYPE of SMALL.DAT | RMS202 |
| R02 | reads BIG.DAT (GETALL, then one more $GET) | RMS202's request aborted (REPLY/ABORT), and any after it |
| X01 | INITIALIZE MUA1: RMS301 first; the job writes BIG.DAT on the second set | RMS302: RMS399 loaded first, then RMS302 when asked again |
| X02 | INITIALIZE MUA1: RMS501 first; the job writes BIG.DAT on the third set | RMS502: RMS599 loaded, then loaded again with `REPLY/INITIALIZE_TAPE` when asked for a new volume |
| X03 | INITIALIZE MUA1: RMS601 first; the job writes BIG.DAT on the fourth set | RMS602: a blank reel loaded, then loaded again with `REPLY/BLANK_TAPE` when asked for a new volume |

ANSWER replies with the label the request names (`REPLY/TO=n
"RMS202"`): the DCL Dictionary's REPLY says that a REMOUNT or a MOUNT
NEW needs the label as the reply's text, and a plain MOUNT doesn't.
SERVEWRONG and SERVENEW answer the first request with a reel of their
own and the text `rms200b wrong`, which a MOUNT accepts; VMS unloads
a reel it refuses, so SERVENEW loads its reel again before its
second REPLY.

Each read case starts with RMS201 loaded. What VMS asks for at each
point, and whether a REPLY is what it waits for, is the probe's
question: SERVE notes a job that ends with no request, a second or
third request (a fourth is aborted), and a job that doesn't end
(stopped).

## The reels

| Reel | Made as | Brought back to |
| ---- | ------- | --------------- |
| SET1 | blank; INITIALIZE MUA1: RMS201 in W01 | `vax/set1.tap`: RMS201, BIG.DAT's first section and its end-of-volume labels |
| SET2 | blank; INITIALIZE MUA2: RMS202 in SETUP | `vax/set2.tap`: RMS202, BIG.DAT's second section, SMALL.DAT |
| SET3 | blank; INITIALIZE MUA1: RMS301 in X01 | `vax/set3.tap` |
| SET4 | blank; INITIALIZE MUA2: RMS302 in SETUP | `vax/set4.tap` |
| WRONG | blank; INITIALIZE MUA2: RMS399 in SETUP | `vax/wrong.tap`: as initialized, if the ACP only read it |
| SET5 | blank; INITIALIZE MUA1: RMS501 in X02 | `vax/set5.tap` |
| SCRATCH | blank; INITIALIZE MUA2: RMS599 in SETUP | `vax/scratch.tap`: RMS502, if REPLY/INITIALIZE_TAPE took it |
| SET6 | blank; INITIALIZE MUA1: RMS601 in X03 | `vax/set6.tap` |
| BLANK | blank | `vax/blank.tap`: RMS602, if REPLY/BLANK_TAPE took it |

The reels hold only the probe's data, so they may be committed.

## The setup

The built-in `simh` connection, or the author's copy of it, with
`TAPE_LOAD` (and its CAPACITY) and `TAPE_UNLOAD`. The VAX needs
the queue manager (SETUP makes its database if it is missing) and OPA0:
enabled as an operator's
terminal (SETUP's REPLY/ENABLE). Drives MUA1: and MUA2: are used;
simh keeps TQ1's capacity of 1 after the run, until it is set again or
simh restarts.

## Running it

    govax probe --connection simh testdata/rms200b

The run asks for SYSTEM's password. It runs nine jobs, each writing or
reading some 600 blocks; R02 may wait seven minutes after its abort.
The run should take 25 to 35 minutes.

At govax, the same probe runs with `--connection govax` (with `HOME`
set to a scratch directory, so that it is a system of its own), on a
copy of this directory and `../rms200`, since such a run brings its
reels back into `vax/`, where they would take the place of VMS's.

## The oracle

`TestRMS200bOracle` (multitest) runs the probe at govax, a multiuser
system named SIMVAX and dated as VMS's run was, and holds each case but
S00 to VMS's capture, after its masks (simh's console, blank lines,
times, the jobs' accounting, the probes' disk's name), and the nine
reels to VMS's, byte for byte.

Two changes to the script came from the first runs at govax, where a
job goes on at once after a REPLY. OPREPLY types a REPLY and waits for
OPCOM's acknowledgment ("by operator"), and STOPJOB types its STOP/QUEUE
and waits for the job's end, neither waiting for DCL's prompt: what the
answer sets going (the job's next request, its end) can come before the
prompt, and a wait for the prompt moves the script's mark past it,
where the next WAIT FIRST can't see it. On VMS each comes seconds later
(its keys are the same). And R02 waits 20 seconds after its abort at
govax (`IF TARGET GOVAX`), not seven minutes: its job waits on there,
asking nothing, as VMS's did.
