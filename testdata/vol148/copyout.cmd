! COPYOUT.CMD - copies Phase 148's probe log off vol148-exchange.dsk into
! testdata/vol148/vax (README.md). Run from the repository root after the
! VAX runs:
!
!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/vol148/copyout.cmd
!
MOUNT/CONTAINER="testdata/disks/vol148-exchange.dsk" DUA5
DIRECTORY DUA5:[VOL148LOG]
COPY DUA5:[VOL148LOG]VOL148.LOG "testdata/vol148/vax/vol148.log"/HOST/QUIET
DISMOUNT DUA5
