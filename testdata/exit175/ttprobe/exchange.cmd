! EXCHANGE.CMD - builds Phase 175's exit probe exchange volume with govax.
! Run from the repository root:
!
!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/exit175/ttprobe/exchange.cmd
!
INITIALIZE/CONTAINER "testdata/disks/exit175-exchange.dsk" /DEVICE=RD53 EXIT175
MOUNT/CONTAINER="testdata/disks/exit175-exchange.dsk"/WRITE DUA5
COPY "testdata/exit175/ttprobe/exit175.com"/HOST DUA5:[000000]EXIT175.COM
COPY "testdata/exit175/ex175.mar"/HOST DUA5:[000000]EX175.MAR
DIRECTORY DUA5:[000000]
DISMOUNT DUA5
