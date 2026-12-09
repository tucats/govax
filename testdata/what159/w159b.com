$ ! W159B.COM - the batch job of the Phase 159 probe's part C
$ ! (testdata/what159/README.md), submitted as TESTER: a subprocess at
$ ! DCL, then W159H, which waits four minutes, so that W159J sees a
$ ! batch job running an image and a batch job's subprocess.
$ SET NOON
$ SPAWN/NOWAIT/INPUT=NL:/OUTPUT=NL: WAIT 00:04:00
$ RUN SYS$SYSDEVICE:[W159]W159H
