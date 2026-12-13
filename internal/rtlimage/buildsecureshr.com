$!  BUILDSECURESHR.COM - builds SECURESHR.EXE, govax's security services
$!  library, from its sources in
$!  SYS$SOURCES, and puts it in SYS$SHARE.
$!
$!  The library this builds runs only on govax: most of its routines are
$!  stubs whose XFC instruction asks govax to carry the routine out in Go
$!  (RTLSHIM.MAR explains how). Its transfer vector is VMS's, so programs
$!  linked against VMS's SECURESHR.EXE run against it.
$!
$!  To move a routine to VAX code:
$!
$!    1. Delete the routine's line from SEC_SHIMS.MAR.
$!    2. Write the routine, an .ENTRY of the same name, in a module of its
$!       own, SEC_name.MAR, using RTLSHIM's $RTL_LIBRARY 5 and $RTL_CODE
$!       as LIBRTL's LIB_CALLG.MAR does.
$!    3. Add the module's MACRO line below and its object to SECURESHR.OPT.
$!    4. Run this procedure.
$!
$!  Never move an entry of SEC_VECTOR.MAR or change SECURESHR.OPT's GSMATCH:
$!  programs depend on both.
$!
$!  RUN and LINK find SYS$SHARE:SECURESHR.EXE before the copy built into
$!  govax, so the library this builds is the one programs use from then
$!  on. SECURESHR.EXE is a known image (STARTUP.COM installs it), and an image
$!  installed with privileges may use only a known one, so with CMKRNL
$!  the new version is installed in the old one's place; without it, ask
$!  the system manager to. To go back to govax's library, delete the
$!  versions you made, or start govax once with --system-initialize.
$!
$!  Usage: @SYS$SOURCES:BUILDSECURESHR
$!
$ on error then goto failed
$ saved_default = f$environment("DEFAULT")
$ set default sys$sources
$ library/create/macro rtlshim rtlshim
$ macro/nolist sec_vector+rtlshim/library
$ macro/nolist sec_shims+rtlshim/library
$ link/shareable=secureshr/nosyslib/notraceback secureshr/options
$ copy secureshr.exe sys$share:secureshr.exe
$ delete sec_*.obj;*,secureshr.exe;*,rtlshim.mlb;*
$ set default 'saved_default'
$ if f$privilege("CMKRNL")
$ then
$    install remove sys$share:secureshr
$    install add sys$share:secureshr/open/header_resident/shared
$ else
$    write sys$output "Without CMKRNL, SECURESHR.EXE is not installed again:"
$    write sys$output "an image installed with privileges can't use it yet"
$ endif
$ write sys$output "SECURESHR.EXE built and put in SYS$SHARE"
$ exit
$!
$ failed:
$ status = $status
$ set default 'saved_default'
$ write sys$output "SECURESHR.EXE was not built"
$ exit status
