! EXCHANGEC.CMD - builds round 3 of Phase 159's probe exchange volume
! (WHAT on VMS) with govax. Run from the repository root:
!
!     go run ./cmd/govax --profile tbprobe --system-file none console < testdata/what159/exchangec.cmd
!
! [000000] holds the procedure, the batch job, the waiting image's source,
! WHAT.CLD, and the images govax built: WHAT.EXE (internal/what) and
! PLIGRTL.EXE (internal/plirtl), as SYS$SYSTEM and SYS$SHARE have them.
! [MAR] holds what the fallback builds them from on VMS: PLIGRTL's MACRO
! sources and options, and WHAT.MAR, WHAT.PLI as govax's compiler makes
! it (as the PLI command compiles it, /OPTIMIZE).
!
INITIALIZE/CONTAINER "testdata/disks/what159c-exchange.dsk" /DEVICE=RD53 WHAT159C
MOUNT/CONTAINER="testdata/disks/what159c-exchange.dsk"/WRITE DUA5
COPY "testdata/what159/what159c.com"/HOST DUA5:[000000]WHAT159C.COM
COPY "testdata/what159/w159cb.com"/HOST DUA5:[000000]W159CB.COM
COPY "testdata/what159/w159ch.mar"/HOST DUA5:[000000]W159CH.MAR
COPY "testdata/what159/w159c.opt"/HOST DUA5:[000000]W159C.OPT
COPY "internal/what/src/what.cld"/HOST DUA5:[000000]WHAT.CLD
COPY "internal/what/src/what.pli"/HOST DUA5:[000000]WHAT.PLI
COPY/BINARY "internal/what/what.exe"/HOST DUA5:[000000]WHAT.EXE
COPY/BINARY "internal/plirtl/plirtl.exe"/HOST DUA5:[000000]PLIGRTL.EXE
CREATE/DIRECTORY DUA5:[MAR]
COPY "internal/plirtl/plirtl.opt"/HOST DUA5:[MAR]PLIGRTL.OPT
COPY "internal/plirtl/mar/plirtl_vector.mar"/HOST DUA5:[MAR]PLIRTL_VECTOR.MAR
COPY "internal/plirtl/mar/plirtl_control.mar"/HOST DUA5:[MAR]PLIRTL_CONTROL.MAR
COPY "internal/plirtl/mar/plirtl_stream.mar"/HOST DUA5:[MAR]PLIRTL_STREAM.MAR
COPY "internal/plirtl/mar/plirtl_convert.mar"/HOST DUA5:[MAR]PLIRTL_CONVERT.MAR
COPY "internal/plirtl/mar/plirtl_bits.mar"/HOST DUA5:[MAR]PLIRTL_BITS.MAR
COPY "internal/plirtl/mar/plirtl_picture.mar"/HOST DUA5:[MAR]PLIRTL_PICTURE.MAR
COPY "internal/plirtl/mar/plirtl_string.mar"/HOST DUA5:[MAR]PLIRTL_STRING.MAR
COPY "internal/plirtl/mar/plirtl_storage.mar"/HOST DUA5:[MAR]PLIRTL_STORAGE.MAR
COPY "internal/plirtl/mar/plirtl_condition.mar"/HOST DUA5:[MAR]PLIRTL_CONDITION.MAR
COPY "internal/plirtl/mar/plirtl_goto.mar"/HOST DUA5:[MAR]PLIRTL_GOTO.MAR
COPY "internal/plirtl/mar/plirtl_file.mar"/HOST DUA5:[MAR]PLIRTL_FILE.MAR
COPY "internal/plirtl/mar/plirtl_print.mar"/HOST DUA5:[MAR]PLIRTL_PRINT.MAR
COPY "internal/plirtl/mar/plirtl_getlist.mar"/HOST DUA5:[MAR]PLIRTL_GETLIST.MAR
COPY "internal/plirtl/mar/plirtl_edit.mar"/HOST DUA5:[MAR]PLIRTL_EDIT.MAR
COPY "internal/plirtl/mar/plirtl_record.mar"/HOST DUA5:[MAR]PLIRTL_RECORD.MAR
COPY "internal/plirtl/mar/plirtl_env.mar"/HOST DUA5:[MAR]PLIRTL_ENV.MAR
COPY "internal/plirtl/mar/plirtl_filebif.mar"/HOST DUA5:[MAR]PLIRTL_FILEBIF.MAR
COPY "internal/plirtl/mar/plirtl_data.mar"/HOST DUA5:[MAR]PLIRTL_DATA.MAR
COPY "internal/plirtl/mar/plirtl_complex.mar"/HOST DUA5:[MAR]PLIRTL_COMPLEX.MAR
PLI/MACRO=DUA5:[MAR]WHAT.MAR/NOOBJECT DUA5:[000000]WHAT.PLI
DIRECTORY DUA5:[000000...]
DISMOUNT DUA5
