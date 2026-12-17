! EXCHANGE.CMD - builds Phase 153's probe exchange volume with govax.
! Run from the repository root:
!
!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/pwd153/exchange.cmd
!
INITIALIZE/CONTAINER "testdata/disks/pwd153-exchange.dsk" /DEVICE=RD53 PWD153
MOUNT/CONTAINER="testdata/disks/pwd153-exchange.dsk"/WRITE DUA5
COPY "testdata/pwd153/pwd153.com"/HOST DUA5:[000000]PWD153.COM
COPY "testdata/pwd153/pwd153b.com"/HOST DUA5:[000000]PWD153B.COM
COPY "testdata/pwd153/pwd153r2.com"/HOST DUA5:[000000]PWD153R2.COM
DIRECTORY DUA5:[000000]
DISMOUNT DUA5
