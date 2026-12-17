! COPYOUT2.CMD - copies round 2's log off sel139-exchange.dsk into
! testdata/sel139/vax (README.md). Written by testdata/sel139/gen.go.
! Run from the repository root after the VAX runs:
!
!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/sel139/copyout2.cmd
!
MOUNT/CONTAINER="testdata/disks/sel139-exchange.dsk" DUA5
DIRECTORY DUA5:[SEL139LOG]
COPY DUA5:[SEL139LOG]SEL139C.LOG "testdata/sel139/vax/sel139c.log"/HOST/QUIET
DISMOUNT DUA5
