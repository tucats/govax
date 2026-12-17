! EXCHANGE.CMD - builds Phase 144's probe exchange volume with govax.
! Run from the repository root:
!
!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/usr144/exchange.cmd
!
INITIALIZE/CONTAINER "testdata/disks/usr144-exchange.dsk" /DEVICE=RD53 USR144
MOUNT/CONTAINER="testdata/disks/usr144-exchange.dsk"/WRITE DUA5
CREATE/DIRECTORY DUA5:[USR144LOG]
COPY "testdata/usr144/usr144.com"/HOST DUA5:[000000]USR144.COM
COPY "testdata/usr144/usr144s.com"/HOST DUA5:[000000]USR144S.COM
COPY "testdata/usr144/usr144b.com"/HOST DUA5:[000000]USR144B.COM
DIRECTORY/OWNER/PROTECTION DUA5:[000000...]
DISMOUNT DUA5
