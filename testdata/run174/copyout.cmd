! COPYOUT.CMD - copies the probe's reports, TICK's files, and the logs
! off the exchange volume, testdata/disks/run174-exchange.dsk, into
! testdata/run174/vax/files (README.md, step 6). Run from the repository
! root after the VAX run, with simh stopped:
!
!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/run174/copyout.cmd
!
! Everything copied was also TYPEd into the raw log; these are the files
! themselves, every version, for the oracle tests to read.
MOUNT/CONTAINER="testdata/disks/run174-exchange.dsk" DUA5
DIRECTORY/SIZE/DATE DUA5:[RUN174]
COPY DUA5:[RUN174]*.TXT;* "testdata/run174/vax/files/"/HOST
COPY DUA5:[RUN174]*.LOG;* "testdata/run174/vax/files/"/HOST
COPY DUA5:[RUN174]*.ERR;* "testdata/run174/vax/files/"/HOST
DISMOUNT DUA5
