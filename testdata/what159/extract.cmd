! EXTRACT.CMD - copies W159W.OUT from Phase 159's exchange volume, after
! the run, to testdata/what159/vax/w159w-vax.txt. Run from the repository
! root:
!
!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/what159/extract.cmd
!
MOUNT/CONTAINER="testdata/disks/what159-exchange.dsk" DUA5
DIRECTORY/SIZE DUA5:[000000]
COPY DUA5:[000000]W159W.OUT "testdata/what159/vax/w159w-vax.txt"/HOST
DISMOUNT DUA5
