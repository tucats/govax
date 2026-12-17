! EXTRACT4.CMD - copies round 4's LIB158x.OUT files from Phase 158's
! round 4 exchange volume, after the run, to testdata/lib158/vax/. Run
! from the repository root:
!
!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/lib158/extract4.cmd
!
MOUNT/CONTAINER="testdata/disks/lib158r4-exchange.dsk" DUA5
DIRECTORY/SIZE DUA5:[000000]
COPY DUA5:[000000]LIB158K.OUT "testdata/lib158/vax/lib158k-vax.txt"/HOST
COPY DUA5:[000000]LIB158H.OUT "testdata/lib158/vax/lib158h-vax.txt"/HOST
COPY DUA5:[000000]LIB158Y.OUT "testdata/lib158/vax/lib158y-vax.txt"/HOST
DISMOUNT DUA5
