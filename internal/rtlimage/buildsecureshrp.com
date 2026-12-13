$!  BUILDSECURESHRP.COM - builds SECURESHRP.EXE, the protected image
$!  SECURESHR uses, from its sources in
$!  SYS$SOURCES, and puts it in SYS$SHARE.
$!
$!  The library this builds runs only on govax: most of its routines are
$!  stubs whose XFC instruction asks govax to carry the routine out in Go
$!  (RTLSHIM.MAR explains how). Its transfer vector is VMS's, so programs
$!  linked against VMS's SECURESHRP.EXE run against it.
$!
$!  To move a routine to VAX code:
$!
$!    1. Delete the routine's line from SECP_SHIMS.MAR.
$!    2. Write the routine, an .ENTRY of the same name, in a module of its
$!       own, SECP_name.MAR, using RTLSHIM's $RTL_LIBRARY 6 and $RTL_CODE
$!       as LIBRTL's LIB_CALLG.MAR does.
$!    3. Add the module's MACRO line below and its object to SECURESHRP.OPT.
$!    4. Run this procedure.
$!
$!  Never move an entry of SECP_VECTOR.MAR or change SECURESHRP.OPT's GSMATCH:
$!  programs depend on both.
$!
$!  RUN and LINK find SYS$SHARE:SECURESHRP.EXE before the copy built into
$!  govax, so the library this builds is the one programs use from then
$!  on. SECURESHRP.EXE is a known image (STARTUP.COM installs it), and an image
$!  installed with privileges may use only a known one, so with CMKRNL
$!  the new version is installed in the old one's place; without it, ask
$!  the system manager to. To go back to govax's library, delete the
$!  versions you made, or start govax once with --system-initialize.
$!
$!  Usage: @SYS$SOURCES:BUILDSECURESHRP
$!
$ on error then goto failed
$ saved_default = f$environment("DEFAULT")
$ set default sys$sources
$ library/create/macro rtlshim rtlshim
$ macro/nolist secp_vector+rtlshim/library
$ macro/nolist secp_shims+rtlshim/library
$ link/shareable=secureshrp/nosyslib/notraceback secureshrp/options
$ copy secureshrp.exe sys$share:secureshrp.exe
$ delete secp_*.obj;*,secureshrp.exe;*,rtlshim.mlb;*
$ set default 'saved_default'
$ if f$privilege("CMKRNL")
$ then
$    install remove sys$share:secureshrp
$    install add sys$share:secureshrp/open/header_resident/shared/protected
$ else
$    write sys$output "Without CMKRNL, SECURESHRP.EXE is not installed again:"
$    write sys$output "an image installed with privileges can't use it yet"
$ endif
$ write sys$output "SECURESHRP.EXE built and put in SYS$SHARE"
$ exit
$!
$ failed:
$ status = $status
$ set default 'saved_default'
$ write sys$output "SECURESHRP.EXE was not built"
$ exit status
