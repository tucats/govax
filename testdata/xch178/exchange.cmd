! EXCHANGE.CMD - builds Phase 178's probe exchange volume with govax.
! Run from the repository root:
!
!     go run ./cmd/govax --profile xchprobe --system-file none console < testdata/xch178/exchange.cmd
!
! REF.TXT is the file the C cases type into CREATE and compare with;
! TYPEME.TXT the file the T cases TYPE.
INITIALIZE/CONTAINER "testdata/disks/xch178-exchange.dsk" /DEVICE=RD53 XCH178
MOUNT/CONTAINER="testdata/disks/xch178-exchange.dsk"/WRITE DUA5
CREATE/DIRECTORY DUA5:[XCH178]
COPY "testdata/xch178/ref.txt"/HOST DUA5:[XCH178]REF.TXT
COPY "testdata/xch178/typeme.txt"/HOST DUA5:[XCH178]TYPEME.TXT
DIRECTORY/SIZE=ALL DUA5:[XCH178]
DISMOUNT DUA5
