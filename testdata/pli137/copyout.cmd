! COPYOUT.CMD - copies VMS's results off the exchange volume. Written by
! testdata/pli137/gen.go. Run from the repository root, after the VAX has dismounted it:
!
!     mkdir -p testdata/pli137/vax/round3/mar testdata/pli137/vax/round3/pcalc
!     govax --profile tbprobe --system-file none console < testdata/pli137/copyout.cmd
!
MOUNT/CONTAINER="testdata/disks/pli137-exchange.dsk"/NOWRITE DUA5:
COPY/QUIET DUA5:[000000]PLI137.LOG "testdata/pli137/vax/round3/pli137.log"/HOST
COPY/QUIET DUA5:[PLIGRTL]PLIGRTL.MAP "testdata/pli137/vax/round3/pligrtl.map"/HOST
COPY/QUIET/BINARY DUA5:[PLIGRTL]PLIGRTL.EXE "testdata/pli137/vax/round3/pligrtl.exe"/HOST
COPY/QUIET DUA5:[PLIGRTL]PLIGRTL.OPT "testdata/pli137/vax/round3/mar/pligrtl.opt"/HOST
COPY/QUIET DUA5:[PLIGRTL]PLIRTL_VECTOR.OBJ "testdata/pli137/vax/round3/plirtl_vector.obj"/HOST
COPY/QUIET DUA5:[PLIGRTL]PLIRTL_VECTOR.MAR "testdata/pli137/vax/round3/mar/plirtl_vector.mar"/HOST
COPY/QUIET DUA5:[PLIGRTL]PLIRTL_CONTROL.OBJ "testdata/pli137/vax/round3/plirtl_control.obj"/HOST
COPY/QUIET DUA5:[PLIGRTL]PLIRTL_CONTROL.MAR "testdata/pli137/vax/round3/mar/plirtl_control.mar"/HOST
COPY/QUIET DUA5:[PLIGRTL]PLIRTL_STREAM.OBJ "testdata/pli137/vax/round3/plirtl_stream.obj"/HOST
COPY/QUIET DUA5:[PLIGRTL]PLIRTL_STREAM.MAR "testdata/pli137/vax/round3/mar/plirtl_stream.mar"/HOST
COPY/QUIET DUA5:[PLIGRTL]PLIRTL_CONVERT.OBJ "testdata/pli137/vax/round3/plirtl_convert.obj"/HOST
COPY/QUIET DUA5:[PLIGRTL]PLIRTL_CONVERT.MAR "testdata/pli137/vax/round3/mar/plirtl_convert.mar"/HOST
COPY/QUIET DUA5:[PLIGRTL]PLIRTL_BITS.OBJ "testdata/pli137/vax/round3/plirtl_bits.obj"/HOST
COPY/QUIET DUA5:[PLIGRTL]PLIRTL_BITS.MAR "testdata/pli137/vax/round3/mar/plirtl_bits.mar"/HOST
COPY/QUIET DUA5:[PLIGRTL]PLIRTL_PICTURE.OBJ "testdata/pli137/vax/round3/plirtl_picture.obj"/HOST
COPY/QUIET DUA5:[PLIGRTL]PLIRTL_PICTURE.MAR "testdata/pli137/vax/round3/mar/plirtl_picture.mar"/HOST
COPY/QUIET DUA5:[PLIGRTL]PLIRTL_STRING.OBJ "testdata/pli137/vax/round3/plirtl_string.obj"/HOST
COPY/QUIET DUA5:[PLIGRTL]PLIRTL_STRING.MAR "testdata/pli137/vax/round3/mar/plirtl_string.mar"/HOST
COPY/QUIET DUA5:[PLIGRTL]PLIRTL_STORAGE.OBJ "testdata/pli137/vax/round3/plirtl_storage.obj"/HOST
COPY/QUIET DUA5:[PLIGRTL]PLIRTL_STORAGE.MAR "testdata/pli137/vax/round3/mar/plirtl_storage.mar"/HOST
COPY/QUIET DUA5:[PLIGRTL]PLIRTL_CONDITION.OBJ "testdata/pli137/vax/round3/plirtl_condition.obj"/HOST
COPY/QUIET DUA5:[PLIGRTL]PLIRTL_CONDITION.MAR "testdata/pli137/vax/round3/mar/plirtl_condition.mar"/HOST
COPY/QUIET DUA5:[PLIGRTL]PLIRTL_GOTO.OBJ "testdata/pli137/vax/round3/plirtl_goto.obj"/HOST
COPY/QUIET DUA5:[PLIGRTL]PLIRTL_GOTO.MAR "testdata/pli137/vax/round3/mar/plirtl_goto.mar"/HOST
COPY/QUIET DUA5:[PLIGRTL]PLIRTL_FILE.OBJ "testdata/pli137/vax/round3/plirtl_file.obj"/HOST
COPY/QUIET DUA5:[PLIGRTL]PLIRTL_FILE.MAR "testdata/pli137/vax/round3/mar/plirtl_file.mar"/HOST
COPY/QUIET DUA5:[PLIGRTL]PLIRTL_PRINT.OBJ "testdata/pli137/vax/round3/plirtl_print.obj"/HOST
COPY/QUIET DUA5:[PLIGRTL]PLIRTL_PRINT.MAR "testdata/pli137/vax/round3/mar/plirtl_print.mar"/HOST
COPY/QUIET DUA5:[PLIGRTL]PLIRTL_GETLIST.OBJ "testdata/pli137/vax/round3/plirtl_getlist.obj"/HOST
COPY/QUIET DUA5:[PLIGRTL]PLIRTL_GETLIST.MAR "testdata/pli137/vax/round3/mar/plirtl_getlist.mar"/HOST
COPY/QUIET DUA5:[PLIGRTL]PLIRTL_EDIT.OBJ "testdata/pli137/vax/round3/plirtl_edit.obj"/HOST
COPY/QUIET DUA5:[PLIGRTL]PLIRTL_EDIT.MAR "testdata/pli137/vax/round3/mar/plirtl_edit.mar"/HOST
COPY/QUIET DUA5:[PLIGRTL]PLIRTL_RECORD.OBJ "testdata/pli137/vax/round3/plirtl_record.obj"/HOST
COPY/QUIET DUA5:[PLIGRTL]PLIRTL_RECORD.MAR "testdata/pli137/vax/round3/mar/plirtl_record.mar"/HOST
COPY/QUIET DUA5:[PLIGRTL]PLIRTL_ENV.OBJ "testdata/pli137/vax/round3/plirtl_env.obj"/HOST
COPY/QUIET DUA5:[PLIGRTL]PLIRTL_ENV.MAR "testdata/pli137/vax/round3/mar/plirtl_env.mar"/HOST
COPY/QUIET DUA5:[PLIGRTL]PLIRTL_FILEBIF.OBJ "testdata/pli137/vax/round3/plirtl_filebif.obj"/HOST
COPY/QUIET DUA5:[PLIGRTL]PLIRTL_FILEBIF.MAR "testdata/pli137/vax/round3/mar/plirtl_filebif.mar"/HOST
COPY/QUIET DUA5:[PLIGRTL]PLIRTL_DATA.OBJ "testdata/pli137/vax/round3/plirtl_data.obj"/HOST
COPY/QUIET DUA5:[PLIGRTL]PLIRTL_DATA.MAR "testdata/pli137/vax/round3/mar/plirtl_data.mar"/HOST
COPY/QUIET DUA5:[PLIGRTL]PLIRTL_COMPLEX.OBJ "testdata/pli137/vax/round3/plirtl_complex.obj"/HOST
COPY/QUIET DUA5:[PLIGRTL]PLIRTL_COMPLEX.MAR "testdata/pli137/vax/round3/mar/plirtl_complex.mar"/HOST
COPY/QUIET DUA5:[PLIGRTL]PLIGMSG.OBJ "testdata/pli137/vax/round3/pligmsg.obj"/HOST
COPY/QUIET DUA5:[PLIGRTL]PLIGMSG.MSG "testdata/pli137/vax/round3/mar/pligmsg.msg"/HOST
COPY/QUIET DUA5:[PCALC]PCPLATFORM.OBJ "testdata/pli137/vax/round3/pcalc/pcplatform.obj"/HOST
COPY/QUIET DUA5:[PCALC]PCPLATFORM.MAR "testdata/pli137/vax/round3/pcalc/pcplatform.mar"/HOST
COPY/QUIET DUA5:[PCALC]PCMESSAGES.OBJ "testdata/pli137/vax/round3/pcalc/pcmessages.obj"/HOST
COPY/QUIET DUA5:[PCALC]PCMESSAGES.MAR "testdata/pli137/vax/round3/pcalc/pcmessages.mar"/HOST
COPY/QUIET DUA5:[PCALC]PCVALUES.OBJ "testdata/pli137/vax/round3/pcalc/pcvalues.obj"/HOST
COPY/QUIET DUA5:[PCALC]PCVALUES.MAR "testdata/pli137/vax/round3/pcalc/pcvalues.mar"/HOST
COPY/QUIET DUA5:[PCALC]PCARRAYS.OBJ "testdata/pli137/vax/round3/pcalc/pcarrays.obj"/HOST
COPY/QUIET DUA5:[PCALC]PCARRAYS.MAR "testdata/pli137/vax/round3/pcalc/pcarrays.mar"/HOST
COPY/QUIET DUA5:[PCALC]PCLEXER.OBJ "testdata/pli137/vax/round3/pcalc/pclexer.obj"/HOST
COPY/QUIET DUA5:[PCALC]PCLEXER.MAR "testdata/pli137/vax/round3/pcalc/pclexer.mar"/HOST
COPY/QUIET DUA5:[PCALC]PCTREE.OBJ "testdata/pli137/vax/round3/pcalc/pctree.obj"/HOST
COPY/QUIET DUA5:[PCALC]PCTREE.MAR "testdata/pli137/vax/round3/pcalc/pctree.mar"/HOST
COPY/QUIET DUA5:[PCALC]PCSYMBOLS.OBJ "testdata/pli137/vax/round3/pcalc/pcsymbols.obj"/HOST
COPY/QUIET DUA5:[PCALC]PCSYMBOLS.MAR "testdata/pli137/vax/round3/pcalc/pcsymbols.mar"/HOST
COPY/QUIET DUA5:[PCALC]PCFUNCS.OBJ "testdata/pli137/vax/round3/pcalc/pcfuncs.obj"/HOST
COPY/QUIET DUA5:[PCALC]PCFUNCS.MAR "testdata/pli137/vax/round3/pcalc/pcfuncs.mar"/HOST
COPY/QUIET DUA5:[PCALC]PCPOLY.OBJ "testdata/pli137/vax/round3/pcalc/pcpoly.obj"/HOST
COPY/QUIET DUA5:[PCALC]PCPOLY.MAR "testdata/pli137/vax/round3/pcalc/pcpoly.mar"/HOST
COPY/QUIET DUA5:[PCALC]PCMATRIX.OBJ "testdata/pli137/vax/round3/pcalc/pcmatrix.obj"/HOST
COPY/QUIET DUA5:[PCALC]PCMATRIX.MAR "testdata/pli137/vax/round3/pcalc/pcmatrix.mar"/HOST
COPY/QUIET DUA5:[PCALC]PCEVAL.OBJ "testdata/pli137/vax/round3/pcalc/pceval.obj"/HOST
COPY/QUIET DUA5:[PCALC]PCEVAL.MAR "testdata/pli137/vax/round3/pcalc/pceval.mar"/HOST
COPY/QUIET DUA5:[PCALC]PCNUMERIC.OBJ "testdata/pli137/vax/round3/pcalc/pcnumeric.obj"/HOST
COPY/QUIET DUA5:[PCALC]PCNUMERIC.MAR "testdata/pli137/vax/round3/pcalc/pcnumeric.mar"/HOST
COPY/QUIET DUA5:[PCALC]PCPLOT.OBJ "testdata/pli137/vax/round3/pcalc/pcplot.obj"/HOST
COPY/QUIET DUA5:[PCALC]PCPLOT.MAR "testdata/pli137/vax/round3/pcalc/pcplot.mar"/HOST
COPY/QUIET DUA5:[PCALC]PCSTATE.OBJ "testdata/pli137/vax/round3/pcalc/pcstate.obj"/HOST
COPY/QUIET DUA5:[PCALC]PCSTATE.MAR "testdata/pli137/vax/round3/pcalc/pcstate.mar"/HOST
COPY/QUIET DUA5:[PCALC]PCALC.OBJ "testdata/pli137/vax/round3/pcalc/pcalc.obj"/HOST
COPY/QUIET DUA5:[PCALC]PCALC.MAR "testdata/pli137/vax/round3/pcalc/pcalc.mar"/HOST
COPY/QUIET/BINARY DUA5:[PCALC]PCALC.EXE "testdata/pli137/vax/round3/pcalc/pcalc.exe"/HOST
DISMOUNT DUA5:
EXIT
