! COPYOUT.CMD - copies the third run's definition objects off
! prt161-exchange.dsk into testdata/prt161/vax (README.md). Written by
! testdata/prt161/gen.go. Run from the repository root after the VAX runs:
!
!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/prt161/copyout.cmd
!
! An object the run didn't make is a message, and the rest go on.
MOUNT/CONTAINER="testdata/disks/prt161-exchange.dsk" DUA5
DIRECTORY DUA5:[000000]*.OBJ
COPY DUA5:[000000]DEF_LP.OBJ "testdata/prt161/vax/def_lp.obj"/HOST/BINARY/QUIET
COPY DUA5:[000000]DEF_PSM.OBJ "testdata/prt161/vax/def_psm.obj"/HOST/BINARY/QUIET
COPY DUA5:[000000]DEF_QMAN.OBJ "testdata/prt161/vax/def_qman.obj"/HOST/BINARY/QUIET
COPY DUA5:[000000]DEF_SMB.OBJ "testdata/prt161/vax/def_smb.obj"/HOST/BINARY/QUIET
DISMOUNT DUA5
