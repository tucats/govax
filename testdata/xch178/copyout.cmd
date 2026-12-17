! COPYOUT.CMD - copies the files the probe's cases made off the exchange
! volume, testdata/disks/xch178-exchange.dsk, into testdata/xch178/vax
! (README.md). Run from the repository root after the VAX run, with
! simh stopped:
!
!     go run ./cmd/govax --profile xchprobe --system-file none console < testdata/xch178/copyout.cmd
MOUNT/CONTAINER="testdata/disks/xch178-exchange.dsk" DUA5
DIRECTORY/SIZE=ALL/DATE DUA5:[XCH178]
COPY DUA5:[XCH178]C50.TXT "testdata/xch178/vax/c50.txt"/HOST
COPY DUA5:[XCH178]C20.TXT "testdata/xch178/vax/c20.txt"/HOST
COPY DUA5:[XCH178]C10.TXT "testdata/xch178/vax/c10.txt"/HOST
COPY DUA5:[XCH178]L300.TXT "testdata/xch178/vax/l300.txt"/HOST
DISMOUNT DUA5
