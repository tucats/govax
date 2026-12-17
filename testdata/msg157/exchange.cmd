! EXCHANGE.CMD - builds Phase 157's probe exchange volume with govax.
! Run from the repository root:
!
!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/msg157/exchange.cmd
!
INITIALIZE/CONTAINER "testdata/disks/msg157-exchange.dsk" /DEVICE=RD53 MSG157
MOUNT/CONTAINER="testdata/disks/msg157-exchange.dsk"/WRITE DUA5
COPY "testdata/msg157/msg157.com"/HOST DUA5:[000000]MSG157.COM
COPY "testdata/msg157/msg157b.com"/HOST DUA5:[000000]MSG157B.COM
COPY "testdata/msg157/msg157h.com"/HOST DUA5:[000000]MSG157H.COM
DIRECTORY DUA5:[000000]
DISMOUNT DUA5
