$!  BUILDLIBRTL.COM - builds LIBRTL.EXE, govax's general-purpose run-time
$!  library, from its sources in SYS$SOURCES, and puts it in SYS$SHARE.
$!
$!  The library this builds runs only on govax: most of its routines are
$!  stubs whose XFC instruction asks govax to carry the routine out in Go
$!  (RTLSHIM.MAR explains how). Its transfer vector is VMS's, so programs
$!  linked against VMS's LIBRTL.EXE run against it.
$!
$!  To move a routine to VAX code:
$!
$!    1. Delete the routine's line from LIB_SHIMS.MAR.
$!    2. Write the routine, an .ENTRY of the same name (a label, for a JSB
$!       routine), in a module of its own, LIB_name.MAR, using RTLSHIM's
$!       $RTL_LIBRARY 1 and $RTL_CODE as LIB_CALLG.MAR does.
$!    3. Add the module's MACRO line below and its object to LIBRTL.OPT.
$!    4. Run this procedure.
$!
$!  Never move an entry of LIB_VECTOR.MAR or change LIBRTL.OPT's GSMATCH:
$!  programs depend on both.
$!
$!  RUN and LINK find SYS$SHARE:LIBRTL.EXE before the copy built into
$!  govax, so the library this builds is the one programs use from then
$!  on. LIBRTL.EXE is a known image (STARTUP.COM installs it), and an image
$!  installed with privileges may use only a known one, so with CMKRNL
$!  the new version is installed in the old one's place; without it, ask
$!  the system manager to. To go back to govax's library, delete the
$!  versions you made, or start govax once with --system-initialize.
$!
$!  Usage: @SYS$SOURCES:BUILDLIBRTL
$!
$ on error then goto failed
$ saved_default = f$environment("DEFAULT")
$ set default sys$sources
$ library/create/macro rtlshim rtlshim
$ macro/nolist lib_vector+rtlshim/library
$ macro/nolist lib_shims+rtlshim/library
$ macro/nolist lib_callg+rtlshim/library
$ link/shareable=librtl/nosyslib/notraceback librtl/options
$ copy librtl.exe sys$share:librtl.exe
$ delete lib_*.obj;*,librtl.exe;*,rtlshim.mlb;*
$ set default 'saved_default'
$ if f$privilege("CMKRNL")
$ then
$    install remove sys$share:librtl
$    install add sys$share:librtl/open/header_resident/shared
$ else
$    write sys$output "Without CMKRNL, LIBRTL.EXE is not installed again:"
$    write sys$output "an image installed with privileges can't use it yet"
$ endif
$ write sys$output "LIBRTL.EXE built and put in SYS$SHARE"
$ exit
$!
$ failed:
$ status = $status
$ set default 'saved_default'
$ write sys$output "LIBRTL.EXE was not built"
$ exit status
