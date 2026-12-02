$!  BUILDPLIRTL.COM - builds GOVAX$PLIRTL.EXE, govax's PL/I run-time library,
$!  from its sources in SYS$SOURCES, and installs it as
$!  SYS$SHARE:GOVAX$PLIRTL.EXE (docs/planning/PHASE-119 - PLI support.md).
$!
$!  RUN and LINK find SYS$SHARE:GOVAX$PLIRTL.EXE before the copy built into
$!  govax, so the library this builds is the one programs use from then
$!  on. Each build is a new version of the file; to go back to govax's,
$!  delete the versions you made (or PURGE, then rename), or start govax
$!  once with --system-initialize.
$!
$!  The modules are assembled in the order GOVAX$PLIRTL.OPT links them. To
$!  add a module, add its MACRO line here and its object to GOVAX$PLIRTL.OPT;
$!  to add an entry point, add it to PLIRTL_VECTOR.MAR's transfer vector and
$!  raise the minor number of GOVAX$PLIRTL.OPT's GSMATCH.
$!
$!  Usage: @SYS$SOURCES:BUILDPLIRTL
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
$ link/shareable=govax$plirtl/nosyslib govax$plirtl/options
$ copy govax$plirtl.exe sys$share:govax$plirtl.exe
$ delete plirtl_*.obj;*,govax$plirtl.exe;*
$ set default 'saved_default'
$ write sys$output "GOVAX$PLIRTL.EXE built and installed in SYS$SHARE"
$ exit
$!
$ failed:
$ status = $status
$ set default 'saved_default'
$ write sys$output "GOVAX$PLIRTL.EXE was not built"
$ exit status
