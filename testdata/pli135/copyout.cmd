! COPYOUT.CMD - copies the VAX run's output off the exchange volume.
! Run from the repository root:
!
!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/pli135/copyout.cmd
!
MOUNT/CONTAINER="testdata/disks/pli135-exchange.dsk" DUA5
COPY DUA5:[000000]PLI135.LOG "testdata/pli135/vax/pli135.log"/HOST
COPY DUA5:[000000]PLI130.LOG "testdata/pli130/vax/pli130.log"/HOST
COPY DUA5:[000000]PLI130-VAX.TXT "testdata/pli130/vax/pli130-vax.txt"/HOST
COPY DUA5:[000000]CMPLX135-VAX.TXT "testdata/pli135/vax/cmplx135-vax.txt"/HOST
COPY DUA5:[000000]SHR135-VAX.TXT "testdata/pli135/vax/shr135-vax.txt"/HOST
DISMOUNT DUA5
