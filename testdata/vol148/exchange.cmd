! EXCHANGE.CMD - builds Phase 148's probe volumes with govax: the exchange
! volume (VOL148, the procedures and the log's directory) and the two
! scratch volumes the probe mounts (V148A and V148B, each holding
! V148.TXT). Run from the repository root:
!
!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/vol148/exchange.cmd
!
INITIALIZE/CONTAINER "testdata/disks/vol148-exchange.dsk" /DEVICE=RD53 VOL148
MOUNT/CONTAINER="testdata/disks/vol148-exchange.dsk"/WRITE DUA5
CREATE/DIRECTORY DUA5:[VOL148LOG]
COPY "testdata/vol148/vol148.com"/HOST DUA5:[000000]VOL148.COM
COPY "testdata/vol148/vol148b.com"/HOST DUA5:[000000]VOL148B.COM
COPY "testdata/vol148/vol148s.com"/HOST DUA5:[000000]VOL148S.COM
DIRECTORY/OWNER/PROTECTION DUA5:[000000...]
DISMOUNT DUA5
INITIALIZE/CONTAINER "testdata/disks/vol148-a.dsk" /DEVICE=RD53 V148A
MOUNT/CONTAINER="testdata/disks/vol148-a.dsk"/WRITE DUA5
COPY "testdata/vol148/v148.txt"/HOST DUA5:[000000]V148.TXT
SET SECURITY/PROTECTION=(W:RE) DUA5:[000000]V148.TXT
SET SECURITY/PROTECTION=(W:RE) DUA5:[000000]000000.DIR
DIRECTORY/OWNER/PROTECTION DUA5:[000000]
DISMOUNT DUA5
INITIALIZE/CONTAINER "testdata/disks/vol148-b.dsk" /DEVICE=RD53 V148B
MOUNT/CONTAINER="testdata/disks/vol148-b.dsk"/WRITE DUA5
COPY "testdata/vol148/v148.txt"/HOST DUA5:[000000]V148.TXT
SET SECURITY/PROTECTION=(W:RE) DUA5:[000000]V148.TXT
SET SECURITY/PROTECTION=(W:RE) DUA5:[000000]000000.DIR
DIRECTORY/OWNER/PROTECTION DUA5:[000000]
DISMOUNT DUA5
