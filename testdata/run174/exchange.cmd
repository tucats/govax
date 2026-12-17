! EXCHANGE.CMD - builds Phase 174's probe exchange volume with govax.
! Run from the repository root:
!
!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/run174/exchange.cmd
!
INITIALIZE/CONTAINER "testdata/disks/run174-exchange.dsk" /DEVICE=RD53 RUN174
MOUNT/CONTAINER="testdata/disks/run174-exchange.dsk"/WRITE DUA5
COPY "testdata/run174/run174.com"/HOST DUA5:[000000]RUN174.COM
COPY "testdata/run174/detinfo.mar"/HOST DUA5:[000000]DETINFO.MAR
COPY "testdata/run174/tick.mar"/HOST DUA5:[000000]TICK.MAR
COPY "testdata/run174/login174.com"/HOST DUA5:[000000]LOGIN174.COM
COPY "testdata/run174/run174t.com"/HOST DUA5:[000000]RUN174T.COM
COPY "testdata/run174/findpid.com"/HOST DUA5:[000000]FINDPID.COM
COPY "testdata/run174/stopname.com"/HOST DUA5:[000000]STOPNAME.COM
COPY "testdata/run174/r08.com"/HOST DUA5:[000000]R08.COM
DIRECTORY DUA5:[000000]
DISMOUNT DUA5
