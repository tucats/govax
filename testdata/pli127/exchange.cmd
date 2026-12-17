! EXCHANGE.CMD - builds Phase 127's probe exchange volume with govax.
! Run from the repository root:
!
!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/pli127/exchange.cmd
!
INITIALIZE/CONTAINER "testdata/disks/pli127-exchange.dsk" /DEVICE=RD53 PLI127
MOUNT/CONTAINER="testdata/disks/pli127-exchange.dsk"/WRITE DUA5
COPY "testdata/pli127/pli127.mar"/HOST DUA5:[000000]PLI127.MAR
COPY "testdata/pli127/pli127p.mar"/HOST DUA5:[000000]PLI127P.MAR
COPY "testdata/pli127/pli127.com"/HOST DUA5:[000000]PLI127.COM
DIRECTORY DUA5:[000000]
DISMOUNT DUA5
