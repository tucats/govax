! EXTRACTB.CMD - copies round 2's LIB158x.OUT files from Phase 158's
! round 2 exchange volume, after the run, to testdata/lib158/vax/. Run
! from the repository root:
!
!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/lib158/extractb.cmd
!
MOUNT/CONTAINER="testdata/disks/lib158b-exchange.dsk" DUA5
DIRECTORY/SIZE DUA5:[000000]
COPY DUA5:[000000]LIB158T.OUT "testdata/lib158/vax/lib158t-vax.txt"/HOST
COPY DUA5:[000000]LIB158Q.OUT "testdata/lib158/vax/lib158q-vax.txt"/HOST
COPY DUA5:[000000]LIB158D.OUT "testdata/lib158/vax/lib158d-vax.txt"/HOST
COPY DUA5:[000000]LIB158P.OUT "testdata/lib158/vax/lib158p-vax.txt"/HOST
COPY DUA5:[000000]LIB158F.OUT "testdata/lib158/vax/lib158f-vax.txt"/HOST
COPY DUA5:[000000]LIB158X.OUT "testdata/lib158/vax/lib158x-vax.txt"/HOST
COPY DUA5:[000000]LIB158N.OUT "testdata/lib158/vax/lib158n-vax.txt"/HOST
DISMOUNT DUA5
