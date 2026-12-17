! EXCHANGEB.CMD - builds Phase 158's round 2 exchange volume with govax.
! Run from the repository root:
!
!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/lib158/exchangeb.cmd
!
INITIALIZE/CONTAINER "testdata/disks/lib158b-exchange.dsk" /DEVICE=RD53 LIB158B
MOUNT/CONTAINER="testdata/disks/lib158b-exchange.dsk"/WRITE DUA5
COPY "testdata/lib158/lib158b.com"/HOST DUA5:[000000]LIB158B.COM
COPY "testdata/lib158/l158w.com"/HOST DUA5:[000000]L158W.COM
COPY "testdata/lib158/l158m.mar"/HOST DUA5:[000000]L158M.MAR
COPY "testdata/lib158/l158u.mar"/HOST DUA5:[000000]L158U.MAR
COPY "testdata/lib158/lib158t.mar"/HOST DUA5:[000000]LIB158T.MAR
COPY "testdata/lib158/lib158q.mar"/HOST DUA5:[000000]LIB158Q.MAR
COPY "testdata/lib158/lib158d.mar"/HOST DUA5:[000000]LIB158D.MAR
COPY "testdata/lib158/lib158p.mar"/HOST DUA5:[000000]LIB158P.MAR
COPY "testdata/lib158/lib158f.mar"/HOST DUA5:[000000]LIB158F.MAR
COPY "testdata/lib158/lib158x.mar"/HOST DUA5:[000000]LIB158X.MAR
COPY "testdata/lib158/lib158n.mar"/HOST DUA5:[000000]LIB158N.MAR
COPY "testdata/lib158/l158s.mar"/HOST DUA5:[000000]L158S.MAR
COPY "testdata/lib158/l158s.opt"/HOST DUA5:[000000]L158S.OPT
COPY "testdata/lib158/l158j.mar"/HOST DUA5:[000000]L158J.MAR
COPY "testdata/lib158/l158j.opt"/HOST DUA5:[000000]L158J.OPT
COPY "testdata/lib158/l158k.mar"/HOST DUA5:[000000]L158K.MAR
COPY "testdata/lib158/l158k.opt"/HOST DUA5:[000000]L158K.OPT
DIRECTORY DUA5:[000000]
DISMOUNT DUA5
