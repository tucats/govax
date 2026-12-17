! COPYOUT.CMD - copies the VAX run's output off the exchange volume.
! Run from the repository root:
!
!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/pli130/copyout.cmd
!
MOUNT/CONTAINER="testdata/disks/pli130-exchange.dsk" DUA5
COPY DUA5:[000000]PLI130.LOG "testdata/pli130/vax/pli130.log"/HOST
COPY DUA5:[000000]PLI130-VAX.TXT "testdata/pli130/vax/pli130-vax.txt"/HOST
DISMOUNT DUA5
