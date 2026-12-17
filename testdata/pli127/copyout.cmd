! COPYOUT.CMD - copies the VAX run's output off the exchange volume.
! Run from the repository root:
!
!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/pli127/copyout.cmd
!
MOUNT/CONTAINER="testdata/disks/pli127-exchange.dsk" DUA5
COPY DUA5:[000000]PLI127.LOG "testdata/pli127/vax/pli127.log"/HOST
COPY DUA5:[000000]PLI127-VAX.TXT "testdata/pli127/vax/pli127-vax.txt"/HOST
COPY DUA5:[000000]PLI127S.TXT "testdata/pli127/vax/pli127s.txt"/HOST
COPY DUA5:[000000]PLI127R.TXT "testdata/pli127/vax/pli127r.txt"/HOST
DISMOUNT DUA5
