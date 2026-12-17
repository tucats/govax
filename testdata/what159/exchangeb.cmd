! EXCHANGEB.CMD - builds round 2 of Phase 159's probe exchange volume with govax. Run
! from the repository root:
!
!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/what159/exchangeb.cmd
!
INITIALIZE/CONTAINER "testdata/disks/what159b-exchange.dsk" /DEVICE=RD53 WHAT159B
MOUNT/CONTAINER="testdata/disks/what159b-exchange.dsk"/WRITE DUA5
COPY "testdata/what159/what159b.com"/HOST DUA5:[000000]WHAT159B.COM
COPY "testdata/what159/w159b.com"/HOST DUA5:[000000]W159B.COM
COPY "testdata/what159/w159w.mar"/HOST DUA5:[000000]W159W.MAR
COPY "testdata/what159/w159h.mar"/HOST DUA5:[000000]W159H.MAR
COPY "testdata/what159/w159j.mar"/HOST DUA5:[000000]W159J.MAR
COPY "testdata/what159/w159s.mar"/HOST DUA5:[000000]W159S.MAR
COPY "testdata/what159/w159s.opt"/HOST DUA5:[000000]W159S.OPT
COPY "testdata/what159/w159p.mar"/HOST DUA5:[000000]W159P.MAR
COPY "testdata/what159/w159p.opt"/HOST DUA5:[000000]W159P.OPT
DIRECTORY DUA5:[000000]
DISMOUNT DUA5
