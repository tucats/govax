$!  BUILDDECC$SHR.COM - builds DECC$SHR.EXE, govax's C run-time library,
$!  from its sources in SYS$SOURCES, and puts it in SYS$SHARE.
$!
$!  The library this builds runs only on govax: most of its routines are
$!  stubs whose XFC instruction asks govax to carry the routine out in Go
$!  (RTLSHIM.MAR explains how). Its transfer vector is VMS's, so programs
$!  linked against VMS's DECC$SHR.EXE run against it.
$!
$!  To move a routine to VAX code:
$!
$!    1. Delete the routine's line from DEC_SHIMS.MAR.
$!    2. Write the routine, an .ENTRY of the same name, in DEC_CRTL.MAR, or in
$!       a module of its own, DEC_name.MAR, using RTLSHIM's
$!       $RTL_LIBRARY 8 and $RTL_CODE as DEC_CRTL.MAR does.
$!    3. Add the module's MACRO line below and its object to DECC$SHR.OPT.
$!    4. Run this procedure.
$!
$!  Never move an entry of DEC_VECTOR.MAR or change DECC$SHR.OPT's GSMATCH:
$!  programs depend on both.
$!
$!  RUN and LINK find SYS$SHARE:DECC$SHR.EXE before the copy built into
$!  govax, so the library this builds is the one programs use from then
$!  on. DECC$SHR.EXE is a known image (STARTUP.COM installs it), and an image
$!  installed with privileges may use only a known one, so with CMKRNL
$!  the new version is installed in the old one's place; without it, ask
$!  the system manager to. To go back to govax's library, delete the
$!  versions you made, or start govax once with --system-initialize.
$!
$!  Usage: @SYS$SOURCES:BUILDDECC$SHR
$!
$ on error then goto failed
$ saved_default = f$environment("DEFAULT")
$ set default sys$sources
$ library/create/macro rtlshim rtlshim
$ macro/nolist dec_vector+rtlshim/library
$ macro/nolist dec_shims+rtlshim/library
$ macro/nolist dec_crtl+rtlshim/library
$ link/shareable=decc$shr/nosyslib/notraceback decc$shr/options
$ copy decc$shr.exe sys$share:decc$shr.exe
$ delete dec_*.obj;*,decc$shr.exe;*,rtlshim.mlb;*
$ set default 'saved_default'
$ if f$privilege("CMKRNL")
$ then
$    install remove sys$share:decc$shr
$    install add sys$share:decc$shr/open/header_resident/shared
$ else
$    write sys$output "Without CMKRNL, DECC$SHR.EXE is not installed again:"
$    write sys$output "an image installed with privileges can't use it yet"
$ endif
$ write sys$output "DECC$SHR.EXE built and put in SYS$SHARE"
$ exit
$!
$ failed:
$ status = $status
$ set default 'saved_default'
$ write sys$output "DECC$SHR.EXE was not built"
$ exit status
