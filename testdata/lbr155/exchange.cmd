! EXCHANGE.CMD - builds Phase 155's probe exchange volume with govax.
! Run from the repository root:
!
!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/lbr155/exchange.cmd
!
INITIALIZE/CONTAINER "testdata/disks/lbr155-exchange.dsk" /DEVICE=RD53 LBR155
MOUNT/CONTAINER="testdata/disks/lbr155-exchange.dsk"/WRITE DUA5
COPY "testdata/lbr155/l155.com"/HOST DUA5:[000000]L155.COM
COPY "testdata/lbr155/lbr155h.mar"/HOST DUA5:[000000]LBR155H.MAR
COPY "testdata/lbr155/sub155.mar"/HOST DUA5:[000000]SUB155.MAR
COPY "testdata/lbr155/main155.mar"/HOST DUA5:[000000]MAIN155.MAR
COPY "testdata/lbr155/h07.com"/HOST DUA5:[000000]H07.COM
COPY "testdata/lbr155/one.txt"/HOST DUA5:[000000]ONE.TXT
COPY "testdata/lbr155/two.txt"/HOST DUA5:[000000]TWO.TXT
COPY "testdata/lbr155/three.txt"/HOST DUA5:[000000]THREE.TXT
COPY "testdata/lbr155/four.txt"/HOST DUA5:[000000]FOUR.TXT
DIRECTORY DUA5:[000000]
DISMOUNT DUA5
