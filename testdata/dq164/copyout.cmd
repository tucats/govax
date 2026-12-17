! COPYOUT.CMD - copies the fourth pass's definition objects off the
! probe's volume, testdata/disks/dq164.dsk, into testdata/dq164/vax
! (README.md, "The fourth pass"). Run from the repository root after the
! VAX run, with simh stopped:
!
!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/dq164/copyout.cmd
!
! An object the run didn't make is a message, and the rest go on.
MOUNT/CONTAINER="testdata/disks/dq164.dsk" DUA5
DIRECTORY DUA5:[DEFS]*.OBJ
COPY DUA5:[DEFS]DEF_FIB.OBJ "testdata/dq164/vax/def_fib.obj"/HOST/BINARY/QUIET
COPY DUA5:[DEFS]DEF_DQF.OBJ "testdata/dq164/vax/def_dqf.obj"/HOST/BINARY/QUIET
DISMOUNT DUA5
