# TQ: a forward space from the end of a tape image stops the simulator

## Summary

On the VAX simulator, a TMSCP forward space (VMS's `IO$_SKIPRECORD`)
that starts at the end of a SIMH-format tape image's data stops the
whole simulator. The console shows:

```text
%SIM-ERROR: Unexpected internal error while processing event for TQ0 which returned 66 - I/O error

I/O error, PC: 80590F5B (BBS R1,@#80004EC0,80590F47)
sim>
```

The VMS command never completes. `CONTINUE` resumes the VAX, but the
tape request that failed stays outstanding.

The image ends right after two tape marks, with no end-of-medium marker
(`0xFFFFFFFF`) after them. That is how an image looks after VMS writes
a blank tape: the file ends where the data ends. A *read* at the same
position doesn't fail this way. VMS gets a position-lost error, the
same as at an end-of-medium marker.

We would expect the space to fail the same way the read does, with the
end of the file treated as the end of the medium.

## Environment

- simh: `VAX 8600 simulator V4.0-0 Current`, git commit id `47b7ddab`
- Guest: OpenVMS VAX V7.1
- TQ as it comes, with no SET commands for it in the configuration
  file. VMS sees TQ0 as MUA0:, a TU81.
- Host: macOS 27.3

## How to reproduce it

`TQEOF.MAR` is a self-contained MACRO-32 program. It uses only system
services and `LIB$PUT_OUTPUT`.

1. Attach TQ0 to a new, empty file:

   ```text
   sim> ATTACH TQ0 empty.tap
   sim> CONTINUE
   ```

2. At VMS, build the program and mount the blank tape foreign:

   ```text
   $ MACRO TQEOF
   $ LINK TQEOF
   $ MOUNT/FOREIGN MUA0:
   $ RUN TQEOF
   ```

TQEOF writes one 80-byte record and two tape marks, and rewinds. It
then spaces forward one record at a time: over the record, over the
first tape mark, and over the second. Each step prints its `$QIOW`
status and its I/O status block. The fourth space starts at the end of
the data, and that one stops simh.

After the writes, the image is 96 bytes:

```text
50 00 00 00  00 01 02 ... 4f  50 00 00 00   one record of 80 bytes
00 00 00 00                                 tape mark
00 00 00 00                                 tape mark
(end of file)
```

## What we saw

I first saw this in a longer test of VMS's magnetic tape driver. A
program issued `IO$_SKIPRECORD` with a count of 1, one call at a time,
on a tape that VMS had written: six records, a tape mark, a record, and
two tape marks. The space over the second tape mark completed with
SS$_ENDOFFILE and a count of 1. The next space stopped simh as shown in
the summary.

In the same test, two `IO$_READLBLK` calls at the end of the same
image each returned status `%X01F4` (position lost) without trouble.

TQEOF's own output on simh:

```text
$ MACRO TQEOF
$ LINK TQEOF
$ MOUNT/FOREIGN MUA0:
%MOUNT-I-MOUNTED,  mounted on _SIMVAX$MUA0:
$ RUN TQEOF
$ASSIGN MUA0:: R0=%X00000001
REWIND: R0=%X00000001 IOSB status=%X0001 count=0
WRITELBLK of 80 bytes: R0=%X00000001 IOSB status=%X0001 count=80
WRITEOF: R0=%X00000001 IOSB status=%X0001 count=0
WRITEOF: R0=%X00000001 IOSB status=%X0001 count=0
REWIND: R0=%X00000001 IOSB status=%X0001 count=0
SKIPRECORD 1 over the record: R0=%X00000001 IOSB status=%X0001 count=1
SKIPRECORD 1 over the first tape mark: R0=%X00000001 IOSB status=%X0870 count=1
SKIPRECORD 1 over the second tape mark: R0=%X00000001 IOSB status=%X0870 count=1
Next: SKIPRECORD 1 from the end of the data
%SIM-ERROR: Unexpected internal error while processing event for TQ0 which returned 66 - I/O error

I/O error, PC: 80590F5B (BBS R1,@#80004EC0,80590F47)
sim> cont

SKIPRECORD 1 from the end of the data: R0=%X00000001 IOSB status=%X008C count=1
$ 

```
