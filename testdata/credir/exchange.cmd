! EXCHANGE.CMD - builds the Phase 34 oracle's exchange volume with govax.
! Run from the repository root:
!
!     govax console < testdata/credir/exchange.cmd
!
INITIALIZE/CONTAINER "testdata/disks/credir-exchange.dsk" /DEVICE=RD51 CREDIR
MOUNT/CONTAINER="testdata/disks/credir-exchange.dsk"/WRITE DUA1
COPY "testdata/credir/credir.com"/HOST DUA1:[000000]CREDIR.COM
DIRECTORY DUA1:[000000]
DISMOUNT DUA1
