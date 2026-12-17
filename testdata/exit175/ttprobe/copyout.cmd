! COPYOUT.CMD - copies the probe's image and map off the exchange volume,
! testdata/disks/exit175-exchange.dsk, into testdata/exit175/vax
! (README.md, step 6). Run from the repository root after the VAX run,
! with simh stopped:
!
!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/exit175/ttprobe/copyout.cmd
!
! EX175.EXE is VMS's LINK's image of the probe program, which the oracle
! runs on govax; it holds no VMS code.
MOUNT/CONTAINER="testdata/disks/exit175-exchange.dsk" DUA5
DIRECTORY/SIZE/DATE DUA5:[EXIT175]
COPY DUA5:[EXIT175]EX175.EXE "testdata/exit175/vax/ex175.exe"/HOST/BINARY/QUIET
COPY DUA5:[EXIT175]EX175.MAP "testdata/exit175/vax/ex175.map"/HOST
DISMOUNT DUA5
