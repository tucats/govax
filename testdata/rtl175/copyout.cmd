! COPYOUT.CMD - copies the probe's images, map, and ANALYZE/IMAGE report
! off the exchange volume, testdata/disks/rtl175-exchange.dsk, into
! testdata/rtl175/vax (README.md, step 6). Run from the repository root
! after the VAX run, with simh stopped:
!
!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/rtl175/copyout.cmd
!
! TB175.EXE and TB175D.EXE are VMS's LINK's images of the probe program,
! which the oracle runs on govax; they hold no VMS code.
MOUNT/CONTAINER="testdata/disks/rtl175-exchange.dsk" DUA5
DIRECTORY/SIZE/DATE DUA5:[RTL175]
COPY DUA5:[RTL175]TB175.EXE "testdata/rtl175/vax/tb175.exe"/HOST/BINARY/QUIET
COPY DUA5:[RTL175]TB175D.EXE "testdata/rtl175/vax/tb175d.exe"/HOST/BINARY/QUIET
COPY DUA5:[RTL175]TB175.MAP "testdata/rtl175/vax/tb175.map"/HOST
COPY DUA5:[RTL175]TB175.ANL "testdata/rtl175/vax/tb175.anl"/HOST
DISMOUNT DUA5
