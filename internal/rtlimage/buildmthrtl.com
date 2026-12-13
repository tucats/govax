$!  BUILDMTHRTL.COM - builds MTHRTL.EXE, govax's mathematics run-time
$!  library, from its sources in SYS$SOURCES, and puts it in SYS$SHARE.
$!
$!  The library this builds runs only on govax: most of its routines are
$!  stubs whose XFC instruction asks govax to carry the routine out in Go
$!  (RTLSHIM.MAR explains how). Its transfer vector is VMS's, so programs
$!  linked against VMS's MTHRTL.EXE run against it.
$!
$!  To move a routine to VAX code:
$!
$!    1. Delete the routine's line from MTH_SHIMS.MAR.
$!    2. Write the routine, an .ENTRY of the same name (a label, for a JSB
$!       routine), in a module of its own, MTH_name.MAR, using RTLSHIM's
$!       $RTL_LIBRARY 3 and $RTL_CODE as MTH_SIGNAL.MAR does. It raises
$!       the library's conditions by calling MTH$$SIGNAL, as the stubs do.
$!    3. Add the module's MACRO line below and its object to MTHRTL.OPT.
$!    4. Run this procedure.
$!
$!  Never move an entry of MTH_VECTOR.MAR or change MTHRTL.OPT's GSMATCH:
$!  programs depend on both.
$!
$!  RUN and LINK find SYS$SHARE:MTHRTL.EXE before the copy built into
$!  govax, so the library this builds is the one programs use from then
$!  on. MTHRTL.EXE is a known image (STARTUP.COM installs it), and an image
$!  installed with privileges may use only a known one, so with CMKRNL
$!  the new version is installed in the old one's place; without it, ask
$!  the system manager to. To go back to govax's library, delete the
$!  versions you made, or start govax once with --system-initialize.
$!
$!  Usage: @SYS$SOURCES:BUILDMTHRTL
$!
$ on error then goto failed
$ saved_default = f$environment("DEFAULT")
$ set default sys$sources
$ library/create/macro rtlshim rtlshim
$ macro/nolist mth_vector+rtlshim/library
$ macro/nolist mth_shims+rtlshim/library
$ macro/nolist mth_signal+rtlshim/library
$! MTHRTL alone would be the logical name MTHRTL, SYS$SHARE:MTHRTL.EXE:
$! the file types keep these names files in SYS$SOURCES.
$ link/shareable=mthrtl.exe/nosyslib/notraceback mthrtl.opt/options
$ copy mthrtl.exe sys$share:mthrtl.exe
$ delete mth_*.obj;*,mthrtl.exe;*,rtlshim.mlb;*
$ set default 'saved_default'
$ if f$privilege("CMKRNL")
$ then
$    install remove sys$share:mthrtl
$    install add sys$share:mthrtl/open/header_resident/shared
$ else
$    write sys$output "Without CMKRNL, MTHRTL.EXE is not installed again:"
$    write sys$output "an image installed with privileges can't use it yet"
$ endif
$ write sys$output "MTHRTL.EXE built and put in SYS$SHARE"
$ exit
$!
$ failed:
$ status = $status
$ set default 'saved_default'
$ write sys$output "MTHRTL.EXE was not built"
$ exit status
