! EXCHANGE.CMD - builds Phase 175's probe exchange volume with govax.
! Run from the repository root:
!
!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/rtl175/exchange.cmd
!
INITIALIZE/CONTAINER "testdata/disks/rtl175-exchange.dsk" /DEVICE=RD53 RTL175
MOUNT/CONTAINER="testdata/disks/rtl175-exchange.dsk"/WRITE DUA5
COPY "testdata/rtl175/rtl175.com"/HOST DUA5:[000000]RTL175.COM
COPY "testdata/rtl175/tb175.mar"/HOST DUA5:[000000]TB175.MAR
DIRECTORY DUA5:[000000]
DISMOUNT DUA5
