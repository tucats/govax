! COPYOUT.CMD - copies the VAX run's output off the exchange volume.
! Written by testdata/for114/gen.go. Run from the repository root:
!
!     govax console < testdata/for114/copyout.cmd
!
MOUNT/CONTAINER="testdata/disks/for114-exchange.dsk" DUA5
COPY DUA5:[000000]FOR114-VAX.TXT "testdata/for114/vax/for114-vax.txt"/HOST
COPY DUA5:[000000]FOR114.LOG "testdata/for114/vax/for114.log"/HOST
COPY DUA5:[000000]DEF_CVT.OBJ "testdata/for114/vax/def_cvt.obj"/HOST/BINARY
DISMOUNT DUA5
