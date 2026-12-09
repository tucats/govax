$ ! W159CB.COM - the batch job of round 3 of the Phase 159 probe
$ ! (testdata/what159/README.md), submitted as TESTER: a subprocess at
$ ! DCL, then W159CH, which waits ten minutes, so that WHAT sees a batch
$ ! job running an image and a batch job's subprocess.
$ SET NOON
$ SPAWN/NOWAIT/INPUT=NL:/OUTPUT=NL: WAIT 00:10:00
$ RUN SYS$SYSDEVICE:[W159C]W159CH
