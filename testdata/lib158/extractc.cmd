! EXTRACTC.CMD - copies round 3's LIB158x.OUT files from Phase 158's
! round 3 exchange volume, after the run, to testdata/lib158/vax/. Run
! from the repository root:
!
!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/lib158/extractc.cmd
!
MOUNT/CONTAINER="testdata/disks/lib158c-exchange.dsk" DUA5
DIRECTORY/SIZE DUA5:[000000]
COPY DUA5:[000000]LIB158E.OUT "testdata/lib158/vax/lib158e-vax.txt"/HOST
COPY DUA5:[000000]LIB158O.OUT "testdata/lib158/vax/lib158o-vax.txt"/HOST
COPY DUA5:[000000]LIB158G.OUT "testdata/lib158/vax/lib158g-vax.txt"/HOST
COPY DUA5:[000000]LIB158A.OUT "testdata/lib158/vax/lib158a-vax.txt"/HOST
COPY DUA5:[000000]LIB158I.OUT "testdata/lib158/vax/lib158i-vax.txt"/HOST
DISMOUNT DUA5
