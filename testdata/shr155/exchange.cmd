! EXCHANGE.CMD - builds Phase 155's second probe exchange volume with
! govax. Run from the repository root:
!
!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/shr155/exchange.cmd
!
INITIALIZE/CONTAINER "testdata/disks/shr155-exchange.dsk" /DEVICE=RD53 SHR155
MOUNT/CONTAINER="testdata/disks/shr155-exchange.dsk"/WRITE DUA5
COPY "testdata/shr155/s155.com"/HOST DUA5:[000000]S155.COM
COPY "testdata/shr155/s155h.com"/HOST DUA5:[000000]S155H.COM
COPY "testdata/shr155/s155m.mar"/HOST DUA5:[000000]S155M.MAR
COPY "testdata/shr155/s155c.com"/HOST DUA5:[000000]S155C.COM
COPY "testdata/shr155/one.txt"/HOST DUA5:[000000]ONE.TXT
COPY "testdata/shr155/rd.txt"/HOST DUA5:[000000]RD.TXT
COPY "testdata/shr155/upd.txt"/HOST DUA5:[000000]UPD.TXT
DIRECTORY DUA5:[000000]
DISMOUNT DUA5
