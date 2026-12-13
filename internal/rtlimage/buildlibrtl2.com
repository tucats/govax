$!  BUILDLIBRTL2.COM - builds LIBRTL2.EXE, the rest of govax's
$!  general-purpose run-time library (eleven translation tables and six
$!  LIB$ routines), from its sources in SYS$SOURCES, and puts it in
$!  SYS$SHARE.
$!
$!  The library this builds runs only on govax: most of its routines are
$!  stubs whose XFC instruction asks govax to carry the routine out in Go
$!  (RTLSHIM.MAR explains how). Its transfer vector is VMS's, so programs
$!  linked against VMS's LIBRTL2.EXE run against it.
$!
$!  To move a routine to VAX code:
$!
$!    1. Delete the routine's line from LIB2_SHIMS.MAR.
$!    2. Write the routine, an .ENTRY of the same name (a label, for a JSB
$!       routine), in a module of its own, LIB2_name.MAR, using RTLSHIM's
$!       $RTL_LIBRARY 2 and $RTL_CODE as LIBRTL's LIB_CALLG.MAR
$!       does.
$!    3. Add the module's MACRO line below and its object to LIBRTL2.OPT.
$!    4. Run this procedure.
$!
$!  Never move an entry of LIB2_VECTOR.MAR or change LIBRTL2.OPT's GSMATCH:
$!  programs depend on both.
$!
$!  RUN and LINK find SYS$SHARE:LIBRTL2.EXE before the copy built into
$!  govax, so the library this builds is the one programs use from then
$!  on. LIBRTL2.EXE is a known image (STARTUP.COM installs it), and an image
$!  installed with privileges may use only a known one, so with CMKRNL
$!  the new version is installed in the old one's place; without it, ask
$!  the system manager to. To go back to govax's library, delete the
$!  versions you made, or start govax once with --system-initialize.
$!
$!  Usage: @SYS$SOURCES:BUILDLIBRTL2
$!
$ on error then goto failed
$ saved_default = f$environment("DEFAULT")
$ set default sys$sources
$ library/create/macro rtlshim rtlshim
$ macro/nolist lib2_vector+rtlshim/library
$ macro/nolist lib2_shims+rtlshim/library
$ link/shareable=librtl2/nosyslib/notraceback librtl2/options
$ copy librtl2.exe sys$share:librtl2.exe
$ delete lib2_*.obj;*,librtl2.exe;*,rtlshim.mlb;*
$ set default 'saved_default'
$ if f$privilege("CMKRNL")
$ then
$    install remove sys$share:librtl2
$    install add sys$share:librtl2/open/header_resident/shared
$ else
$    write sys$output "Without CMKRNL, LIBRTL2.EXE is not installed again:"
$    write sys$output "an image installed with privileges can't use it yet"
$ endif
$ write sys$output "LIBRTL2.EXE built and put in SYS$SHARE"
$ exit
$!
$ failed:
$ status = $status
$ set default 'saved_default'
$ write sys$output "LIBRTL2.EXE was not built"
$ exit status
