! EXCHANGE.CMD - builds Phase 130's probe exchange volume with govax.
! Run from the repository root:
!
!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/pli130/exchange.cmd
!
INITIALIZE/CONTAINER "testdata/disks/pli130-exchange.dsk" /DEVICE=RD53 PLI130
MOUNT/CONTAINER="testdata/disks/pli130-exchange.dsk"/WRITE DUA5
COPY "testdata/pli130/pli130.mar"/HOST DUA5:[000000]PLI130.MAR
COPY "testdata/pli130/pli130.com"/HOST DUA5:[000000]PLI130.COM
DIRECTORY DUA5:[000000]
DISMOUNT DUA5
