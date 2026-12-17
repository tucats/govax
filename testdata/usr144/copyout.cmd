! COPYOUT.CMD - copies Phase 144's probe log off usr144-exchange.dsk into
! testdata/usr144/vax (README.md). Run from the repository root after the
! VAX runs:
!
!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/usr144/copyout.cmd
!
MOUNT/CONTAINER="testdata/disks/usr144-exchange.dsk" DUA5
DIRECTORY DUA5:[USR144LOG]
COPY DUA5:[USR144LOG]USR144.LOG "testdata/usr144/vax/usr144.log"/HOST/QUIET
DISMOUNT DUA5
