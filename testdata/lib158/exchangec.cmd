! EXCHANGEC.CMD - builds Phase 158's round 3 exchange volume with govax.
! Run from the repository root:
!
!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/lib158/exchangec.cmd
!
INITIALIZE/CONTAINER "testdata/disks/lib158c-exchange.dsk" /DEVICE=RD53 LIB158C
MOUNT/CONTAINER="testdata/disks/lib158c-exchange.dsk"/WRITE DUA5
COPY "testdata/lib158/lib158c.com"/HOST DUA5:[000000]LIB158C.COM
COPY "testdata/lib158/l158w.com"/HOST DUA5:[000000]L158W.COM
COPY "testdata/lib158/l158m.mar"/HOST DUA5:[000000]L158M.MAR
COPY "testdata/lib158/l158u.mar"/HOST DUA5:[000000]L158U.MAR
COPY "testdata/lib158/l158v.mar"/HOST DUA5:[000000]L158V.MAR
COPY "testdata/lib158/lib158e.mar"/HOST DUA5:[000000]LIB158E.MAR
COPY "testdata/lib158/lib158o.mar"/HOST DUA5:[000000]LIB158O.MAR
COPY "testdata/lib158/lib158g.mar"/HOST DUA5:[000000]LIB158G.MAR
COPY "testdata/lib158/lib158a.mar"/HOST DUA5:[000000]LIB158A.MAR
COPY "testdata/lib158/lib158i.mar"/HOST DUA5:[000000]LIB158I.MAR
COPY "testdata/lib158/l158l.mar"/HOST DUA5:[000000]L158L.MAR
COPY "testdata/lib158/l158l.opt"/HOST DUA5:[000000]L158L.OPT
DIRECTORY DUA5:[000000]
DISMOUNT DUA5
