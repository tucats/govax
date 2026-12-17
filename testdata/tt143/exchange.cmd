! EXCHANGE.CMD - builds Phase 143's probe exchange volume with govax.
! Run from the repository root:
!
!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/tt143/exchange.cmd
!
INITIALIZE/CONTAINER "testdata/disks/tt143-exchange.dsk" /DEVICE=RD53 TT143
MOUNT/CONTAINER="testdata/disks/tt143-exchange.dsk"/WRITE DUA5
COPY "testdata/tt143/tt143.com"/HOST DUA5:[000000]TT143.COM
COPY "testdata/tt143/ttqio.mar"/HOST DUA5:[000000]TTQIO.MAR
COPY "testdata/tt143/writer.com"/HOST DUA5:[000000]WRITER.COM
DIRECTORY DUA5:[000000]
DISMOUNT DUA5
