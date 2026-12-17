! COPYOUT.CMD - copies Phase 142's probe logs off cli142-exchange.dsk into
! testdata/cli142/vax (README.md). Written by testdata/cli142/gen.go. Run
! from the repository root after the VAX runs:
!
!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/cli142/copyout.cmd
!
MOUNT/CONTAINER="testdata/disks/cli142-exchange.dsk" DUA5
DIRECTORY DUA5:[CLI142LOG]
COPY DUA5:[CLI142LOG]CLI142.LOG "testdata/cli142/vax/cli142.log"/HOST/QUIET
COPY DUA5:[CLI142LOG]CLIQ.MAP "testdata/cli142/vax/cliq.map"/HOST/QUIET
COPY DUA5:[CLI142LOG]CLIP.MAP "testdata/cli142/vax/clip.map"/HOST/QUIET
COPY DUA5:[CLI142LOG]CLI142R2.LOG "testdata/cli142/vax/cli142r2.log"/HOST/QUIET
COPY DUA5:[CLI142LOG]CLI142R2C.LIS "testdata/cli142/vax/cli142r2c.lis"/HOST/QUIET
COPY DUA5:[CLI142LOG]CLI142R2G.LIS "testdata/cli142/vax/cli142r2g.lis"/HOST/QUIET
DISMOUNT DUA5
