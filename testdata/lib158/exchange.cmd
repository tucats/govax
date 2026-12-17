! EXCHANGE.CMD - builds Phase 158's probe exchange volume with govax. Run
! from the repository root:
!
!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/lib158/exchange.cmd
!
INITIALIZE/CONTAINER "testdata/disks/lib158-exchange.dsk" /DEVICE=RD53 LIB158
MOUNT/CONTAINER="testdata/disks/lib158-exchange.dsk"/WRITE DUA5
COPY "testdata/lib158/lib158.com"/HOST DUA5:[000000]LIB158.COM
COPY "testdata/lib158/lib158.mar"/HOST DUA5:[000000]LIB158.MAR
COPY "testdata/lib158/l158n.mar"/HOST DUA5:[000000]L158N.MAR
COPY "testdata/lib158/l158s.mar"/HOST DUA5:[000000]L158S.MAR
COPY "testdata/lib158/l158s.opt"/HOST DUA5:[000000]L158S.OPT
COPY "testdata/lib158/l158i.mar"/HOST DUA5:[000000]L158I.MAR
COPY "testdata/lib158/l158i.opt"/HOST DUA5:[000000]L158I.OPT
DIRECTORY DUA5:[000000]
DISMOUNT DUA5
