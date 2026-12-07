# The multiuser milestone's programs

These files are the programs and procedures of the multiuser program's
milestone (`docs/planning/PHASE-151 - multiuser close-out.md`, subtasks
2 and 3). Four users log in at once, as different accounts in group
[200]: ALICE, BOB, CAROL, and DAVE. The operator is SYSTEM, at the
console. Two tests run it: `internal/multitest/milestone_test.go` on
virtual lines, and `internal/sshline/milestone_test.go` with each user
an SSH client on the loopback. Both take the users, their scripts, and
the checks from `internal/multitest/milestone.go`, which copies each
file to the home directory of the users named below, on the scratch
volume DUA1.

| File | User | What it does |
| ---- | ---- | ------------ |
| `mbxa.for` | ALICE | MBXA: creates two temporary mailboxes, open to every user (a protection mask of zero), writes their device names to MBX.NAM and then MBX.RDY, sends `HELLO FROM ALICE` through the first, and prints the answer it reads from the second |
| `mbxb.for` | BOB | MBXB: reads the names from DUA1:[ALICE]MBX.NAM, reads ALICE's greeting from the first mailbox and prints it, and answers `HELLO FROM BOB` in the second |
| `hello.pli` | BOB | HELLO: prints the sum of the squares of 1 to 10, 385 |
| `spin.mar` | CAROL | SPIN: the CPU-bound image, about five million instructions between `SPIN STARTED` and `SPIN DONE` |
| `greet.mar` | DAVE | GREET: prints `DAVE'S PROGRAM RAN` |
| `append.com` | all | Opens DUA1:[SHARED]LOG.DAT with `OPEN/APPEND/SHARE=WRITE`, makes a flag file, waits until all four users have the file open, and appends 20 records, `NAME nn` |
| `waitfor.com` | all | Waits until the file P1 names, and P2's if given, exists |

What each user types, in order:

- **ALICE**: `FORTRAN MBXA`, `LINK MBXA`, `@APPEND`, `RUN MBXA`.
- **BOB**: `PLI HELLO`, `LINK HELLO`, `RUN HELLO`, `FORTRAN MBXB`,
  `LINK MBXB`, `@APPEND`, `@WAITFOR DUA1:[ALICE]MBX.RDY`, `RUN MBXB`,
  then makes DUA1:[SHARED]MAIL.DONE.
- **CAROL**: `MACRO SPIN`, `LINK SPIN`, `@APPEND`, waits for MAIL.DONE
  and DAVE.READY, then `RUN SPIN`, so that nothing else computes while
  it runs.
- **DAVE**: `MACRO GREET`, `LINK GREET`, `RUN GREET`, `@APPEND`, a RAM
  disk of his own (`DEFINE/DEVICE MDA5`), a private volume on it (`MOUNT
  MDA5: DAVEVOL`), a COPY to it and a DIRECTORY of it, then makes
  DUA1:[SHARED]DAVE.READY. While SPIN runs, he types `SHOW TIME`, which
  must come back before CAROL's quantum ends; then `LOGOUT`.
- **The operator**, once DAVE has logged out and the others are done:
  `SHOW DEVICE MDA5` (no such device: the volume and its disk went with
  DAVE's logout), `REPLY/ALL`, `SHOW USERS`, `LOGOUT/SHUTDOWN`.

The test then checks each session's transcript, the shared file's 81
records (its first and each user's 20, each once and whole), and the
scratch volume's structure (`rms.MountTable.VerifyVolume`).

The mailbox exchange is two FORTRAN programs because govax's DCL can't
OPEN a mailbox, which VMS's can (DEVIATIONS.md, Phase 151).

The expected output was worked out by hand from the programs, not
copied from a run.
