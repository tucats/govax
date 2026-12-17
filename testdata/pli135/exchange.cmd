! EXCHANGE.CMD - builds Phase 135's probe exchange volume with govax.
! Run from the repository root:
!
!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/pli135/exchange.cmd
!
INITIALIZE/CONTAINER "testdata/disks/pli135-exchange.dsk" /DEVICE=RD53 PLI135
MOUNT/CONTAINER="testdata/disks/pli135-exchange.dsk"/WRITE DUA5
COPY "testdata/pli130/pli130.mar"/HOST DUA5:[000000]PLI130.MAR
COPY "testdata/pli130/pli130.com"/HOST DUA5:[000000]PLI130.COM
COPY "testdata/pli135/cmplx135.mar"/HOST DUA5:[000000]CMPLX135.MAR
COPY "testdata/pli135/shr135.mar"/HOST DUA5:[000000]SHR135.MAR
COPY "testdata/pli135/pli135.com"/HOST DUA5:[000000]PLI135.COM
DIRECTORY DUA5:[000000]
DISMOUNT DUA5
