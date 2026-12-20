# TQ: reading a record with the error flag stops the simulator

## Summary

On the VAX simulator, a TMSCP read of a SIMH-format tape image's record
whose length words carry the error flag (bit 31, "record has an error")
stops the whole simulator. The console shows:

```text
%SIM-ERROR: Unexpected internal error while processing event for TQ1 which returned 66 - I/O error

I/O error, PC: 80590F53 (BEQL 80590F5B)
sim>
```

The VMS read never completes.

We would expect the read to fail as a data error, such as a parity
error with the position lost, the way a bad block on a real tape does.

## Environment

- simh: `VAX 8600 simulator V4.0-0 Current`, git commit id `47b7ddab`
- Guest: OpenVMS VAX V7.1
- TQ as it comes, with no SET commands for it in the configuration
  file. VMS sees TQn as MUAn:, a TU81.
- Host: macOS

## How to reproduce it

`flag.tap` is a 184-byte image:

```text
50 00 00 00  00 01 02 ... 4f  50 00 00 00   a record of 80 bytes
50 00 00 80  80 81 82 ... cf  50 00 00 80   a record of 80 bytes, error flag set
00 00 00 00                                 tape mark
00 00 00 00                                 tape mark
(end of file)
```

`TQFLAG.MAR` is a self-contained MACRO-32 program. It uses only system
services and `LIB$PUT_OUTPUT`.

1. Attach TQ0 to a copy of the image:

   ```text
   sim> ATTACH TQ0 flag.tap
   sim> CONTINUE
   ```

2. At VMS, build the program and mount the tape foreign:

   ```text
   $ MACRO TQFLAG
   $ LINK TQFLAG
   $ MOUNT/FOREIGN MUA0:
   $ RUN TQFLAG
   ```

TQFLAG rewinds and reads the first record, which works. It then reads
the flagged record, and that read stops simh. Each step prints its
`$QIOW` status and its I/O status block.

## What we saw

We first met this in a longer test of VMS's magnetic tape driver, on
TQ1. A program read records one at a time from an image made for the
test: records of 80, 8, 100, and 1 bytes, then a 512-byte record with
the error flag set. Every read before the flagged record worked, the 8-
and 1-byte records included. The read of the flagged record stopped
simh as shown in the summary.

TQFLAG's own output on simh (to be added after it is run):

```text
(output here)
```
