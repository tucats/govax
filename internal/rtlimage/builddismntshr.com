$!  BUILDDISMNTSHR.COM - builds DISMNTSHR.EXE, govax's dismount services
$!  library, from its sources in SYS$SOURCES, and puts it in SYS$SHARE.
$!
$!  The library this builds runs only on govax: its routines are
$!  stubs whose XFC instruction asks govax to carry the routine out in Go
$!  (RTLSHIM.MAR explains how). Its transfer vector is VMS's, so programs
$!  linked against VMS's DISMNTSHR.EXE run against it.
$!
$!  To move a routine to VAX code:
$!
$!    1. Delete the routine's line from DMT_SHIMS.MAR.
$!    2. Write the routine, an .ENTRY of the same name, in a module of its
$!       own, DMT_name.MAR, using RTLSHIM's $RTL_LIBRARY 11 and $RTL_CODE
$!       as LIBRTL's LIB_CALLG.MAR does.
$!    3. Add the module's MACRO line below and its object to DISMNTSHR.OPT.
$!    4. Run this procedure.
$!
$!  Never move an entry of DMT_VECTOR.MAR or change DISMNTSHR.OPT's GSMATCH:
$!  programs depend on both.
$!
$!  RUN and LINK find SYS$SHARE:DISMNTSHR.EXE before the copy built into
$!  govax, so the library this builds is the one programs use from then
$!  on. DISMNTSHR.EXE is a known image (STARTUP.COM installs it), and an image
$!  installed with privileges may use only a known one, so with CMKRNL
$!  the new version is installed in the old one's place; without it, ask
$!  the system manager to. To go back to govax's library, delete the
$!  versions you made, or start govax once with --system-initialize.
$!
$!  Usage: @SYS$SOURCES:BUILDDISMNTSHR
$!
$ on error then goto failed
$ saved_default = f$environment("DEFAULT")
$ set default sys$sources
$ library/create/macro rtlshim rtlshim
$ macro/nolist dmt_vector+rtlshim/library
$ macro/nolist dmt_shims+rtlshim/library
$ link/shareable=dismntshr/nosyslib/notraceback dismntshr/options
$ copy dismntshr.exe sys$share:dismntshr.exe
$ delete dmt_*.obj;*,dismntshr.exe;*,rtlshim.mlb;*
$ set default 'saved_default'
$ if f$privilege("CMKRNL")
$ then
$    install remove sys$share:dismntshr
$    install add sys$share:dismntshr/open/header_resident/shared/protected
$ else
$    write sys$output "Without CMKRNL, DISMNTSHR.EXE is not installed again:"
$    write sys$output "an image installed with privileges can't use it yet"
$ endif
$ write sys$output "DISMNTSHR.EXE built and put in SYS$SHARE"
$ exit
$!
$ failed:
$ status = $status
$ set default 'saved_default'
$ write sys$output "DISMNTSHR.EXE was not built"
$ exit status
