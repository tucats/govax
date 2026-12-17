! EXTRACT.CMD - copies LIB158.OUT from Phase 158's exchange volume, after
! the run, to testdata/lib158/vax/lib158-vax.txt. Run from the repository
! root:
!
!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/lib158/extract.cmd
!
MOUNT/CONTAINER="testdata/disks/lib158-exchange.dsk" DUA5
DIRECTORY/SIZE DUA5:[000000]
COPY DUA5:[000000]LIB158.OUT "testdata/lib158/vax/lib158-vax.txt"/HOST
DISMOUNT DUA5
