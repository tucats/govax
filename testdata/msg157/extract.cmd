! EXTRACT.CMD - copies the HELP/MESSAGE lists of case H01 from Phase
! 157's exchange volume, after the run, to testdata/msg157/vax/help/
! (local only: see README.md). Run from the repository root:
!
!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/msg157/extract.cmd
!
MOUNT/CONTAINER="testdata/disks/msg157-exchange.dsk" DUA5
DIRECTORY/SIZE DUA5:[MSG157.HELP]
COPY DUA5:[MSG157.HELP]*.TXT "testdata/msg157/vax/help/"/HOST
DISMOUNT DUA5
