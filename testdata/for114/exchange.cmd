! EXCHANGE.CMD - builds the probe's exchange volume with govax.
! Written by testdata/for114/gen.go. Run from the repository root:
!
!     govax console < testdata/for114/exchange.cmd
!
INITIALIZE/CONTAINER "testdata/disks/for114-exchange.dsk" /DEVICE=RD54 FOR114
MOUNT/CONTAINER="testdata/disks/for114-exchange.dsk"/WRITE DUA5
COPY "testdata/for114/for114.mar"/HOST DUA5:[000000]FOR114.MAR
COPY "testdata/for114/for114m.mar"/HOST DUA5:[000000]FOR114M.MAR
COPY "testdata/for114/def_cvt.mar"/HOST DUA5:[000000]DEF_CVT.MAR
COPY "testdata/for114/for114.opt"/HOST DUA5:[000000]FOR114.OPT
COPY "testdata/for114/for114.com"/HOST DUA5:[000000]FOR114.COM
COPY "testdata/for114/for114b.com"/HOST DUA5:[000000]FOR114B.COM
DIRECTORY DUA5:[000000]
DISMOUNT DUA5
