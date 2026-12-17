! EXCHANGE.CMD - builds the exchange volume for Phase 64's probe
! (testdata/pg64/README.md). Run from the repository root:
!
!     govax console < testdata/pg64/exchange.cmd
!
INITIALIZE/CONTAINER "testdata/disks/pg64-exchange.dsk" /DEVICE=RD51 PG64
MOUNT/CONTAINER="testdata/disks/pg64-exchange.dsk"/WRITE DUA1
COPY "testdata/pg64/pg64.mar"/HOST DUA1:[000000]PG64.MAR
COPY "testdata/pg64/pg64v.mar"/HOST DUA1:[000000]PG64V.MAR
COPY "testdata/pg64/pg64.com"/HOST DUA1:[000000]PG64.COM
COPY "testdata/pg64/pg64l.com"/HOST DUA1:[000000]PG64L.COM
COPY "testdata/pg64/pg64x.com"/HOST DUA1:[000000]PG64X.COM
COPY "testdata/pg64/pg64m.com"/HOST DUA1:[000000]PG64M.COM
DIRECTORY DUA1:[000000]
DISMOUNT DUA1
