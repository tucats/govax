$!  BUILDPLIGRTL.COM - builds PLIGRTL.EXE, govax's PL/I run-time library,
$!  from its sources in SYS$SOURCES, and installs it as
$!  SYS$SHARE:PLIGRTL.EXE (docs/planning/PHASE-119 - PLI support.md).
$!
$!  RUN and LINK find SYS$SHARE:PLIGRTL.EXE before the copy built into
$!  govax, so the library this builds is the one programs use from then
$!  on. Each build is a new version of the file; to go back to govax's,
$!  delete the versions you made (or PURGE, then rename), or start govax
$!  once with --system-initialize.
$!
$!  The modules are assembled in the order PLIGRTL.OPT links them. To
$!  add a module, add its MACRO line here and its object to PLIGRTL.OPT;
$!  to add an entry point, add it to PLIRTL_VECTOR.MAR's transfer vector and
$!  raise the minor number of PLIGRTL.OPT's GSMATCH.
$!
$!  The library's messages, the PLI facility's, are PLIGMSG.MSG. The
$!  Message utility compiles the file, and the module is linked into
$!  PLIGRTL.EXE last, so that a program that uses the library displays
$!  them. To add a message, add it at the end of PLIGMSG.MSG.
$!
$!  Usage: @SYS$SOURCES:BUILDPLIGRTL
$!
$ on error then goto failed
$ saved_default = f$environment("DEFAULT")
$ set default sys$sources
$ macro/nolist plirtl_vector
$ macro/nolist plirtl_control
$ macro/nolist plirtl_stream
$ macro/nolist plirtl_convert
$ macro/nolist plirtl_bits
$ macro/nolist plirtl_picture
$ macro/nolist plirtl_string
$ macro/nolist plirtl_storage
$ macro/nolist plirtl_condition
$ macro/nolist plirtl_goto
$ macro/nolist plirtl_file
$ macro/nolist plirtl_print
$ macro/nolist plirtl_getlist
$ macro/nolist plirtl_edit
$ macro/nolist plirtl_record
$ macro/nolist plirtl_env
$ macro/nolist plirtl_filebif
$ macro/nolist plirtl_data
$ macro/nolist plirtl_complex
$ message pligmsg
$ link/shareable=pligrtl/nosyslib pligrtl/options
$ copy pligrtl.exe sys$share:pligrtl.exe
$ delete plirtl_*.obj;*,pligmsg.obj;*,pligrtl.exe;*
$ set default 'saved_default'
$ write sys$output "PLIGRTL.EXE built and installed in SYS$SHARE"
$ exit
$!
$ failed:
$ status = $status
$ set default 'saved_default'
$ write sys$output "PLIGRTL.EXE was not built"
$ exit status
