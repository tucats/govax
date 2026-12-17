! EXCHANGE4.CMD - builds Phase 158's round 4 exchange volume with govax.
! Run from the repository root:
!
!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/lib158/exchange4.cmd
!
INITIALIZE/CONTAINER "testdata/disks/lib158r4-exchange.dsk" /DEVICE=RD53 LIB158R4
MOUNT/CONTAINER="testdata/disks/lib158r4-exchange.dsk"/WRITE DUA5
COPY "testdata/lib158/lib158r4.com"/HOST DUA5:[000000]LIB158R4.COM
COPY "testdata/lib158/l158w.com"/HOST DUA5:[000000]L158W.COM
COPY "testdata/lib158/l158m.mar"/HOST DUA5:[000000]L158M.MAR
COPY "testdata/lib158/l158u.mar"/HOST DUA5:[000000]L158U.MAR
COPY "testdata/lib158/l158v.mar"/HOST DUA5:[000000]L158V.MAR
COPY "testdata/lib158/lib158k.mar"/HOST DUA5:[000000]LIB158K.MAR
COPY "testdata/lib158/lib158h.mar"/HOST DUA5:[000000]LIB158H.MAR
COPY "testdata/lib158/lib158y.mar"/HOST DUA5:[000000]LIB158Y.MAR
DIRECTORY DUA5:[000000]
DISMOUNT DUA5
