$!  BUILDHFSRTL.COM - builds HFSRTL.EXE, govax's host file library,
$!  from its sources in SYS$SOURCES, and puts it in SYS$SHARE.
$!
$!  The library this builds runs only on govax: most of its routines are
$!  stubs whose XFC instruction asks govax to carry the routine out in Go
$!  (RTLSHIM.MAR explains how). Its transfer vector is govax's own.
$!
$!  To move a routine to VAX code:
$!
$!    1. Delete the routine's line from HFS_SHIMS.MAR.
$!    2. Write the routine, an .ENTRY of the same name, in a module of its
$!       own, HFS_name.MAR, using RTLSHIM's $RTL_LIBRARY 7 and $RTL_CODE
$!       as LIBRTL's LIB_CALLG.MAR does.
$!    3. Add the module's MACRO line below and its object to HFSRTL.OPT.
$!    4. Run this procedure.
$!
$!  Never move an entry of HFS_VECTOR.MAR: programs depend on it. A new
$!  entry goes at the end, and HFSRTL.OPT's GSMATCH minor id rises with it.
$!
$!  RUN and LINK find SYS$SHARE:HFSRTL.EXE before the copy built into
$!  govax, so the library this builds is the one programs use from then
$!  on. HFSRTL.EXE is a known image (STARTUP.COM installs it), and an image
$!  installed with privileges may use only a known one, so with CMKRNL
$!  the new version is installed in the old one's place; without it, ask
$!  the system manager to. To go back to govax's library, delete the
$!  versions you made, or start govax once with --system-initialize.
$!
$!  Usage: @SYS$SOURCES:BUILDHFSRTL
$!
$ on error then goto failed
$ saved_default = f$environment("DEFAULT")
$ set default sys$sources
$ library/create/macro rtlshim rtlshim
$ macro/nolist hfs_vector+rtlshim/library
$ macro/nolist hfs_shims+rtlshim/library
$ link/shareable=hfsrtl/nosyslib/notraceback hfsrtl/options
$ copy hfsrtl.exe sys$share:hfsrtl.exe
$ delete hfs_*.obj;*,hfsrtl.exe;*,rtlshim.mlb;*
$ set default 'saved_default'
$ if f$privilege("CMKRNL")
$ then
$    install remove sys$share:hfsrtl
$    install add sys$share:hfsrtl/open/header_resident/shared
$ else
$    write sys$output "Without CMKRNL, HFSRTL.EXE is not installed again:"
$    write sys$output "an image installed with privileges can't use it yet"
$ endif
$ write sys$output "HFSRTL.EXE built and put in SYS$SHARE"
$ exit
$!
$ failed:
$ status = $status
$ set default 'saved_default'
$ write sys$output "HFSRTL.EXE was not built"
$ exit status
