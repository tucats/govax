$!  BUILDLBRSHR.COM - builds LBRSHR.EXE, govax's librarian routines,
$!  from their sources in SYS$SOURCES, and puts it in SYS$SHARE.
$!
$!  The library this builds runs only on govax: most of its routines are
$!  stubs whose XFC instruction asks govax to carry the routine out in Go
$!  (RTLSHIM.MAR explains how). Its transfer vector is VMS's, so programs
$!  linked against VMS's LBRSHR.EXE run against it.
$!
$!  To move a routine to VAX code:
$!
$!    1. Delete the routine's line from LBR_SHIMS.MAR.
$!    2. Write the routine, an .ENTRY of the same name, in a module of its
$!       own, LBR_name.MAR, using RTLSHIM's $RTL_LIBRARY 4 and $RTL_CODE
$!       as LIBRTL's LIB_CALLG.MAR does.
$!    3. Add the module's MACRO line below and its object to LBRSHR.OPT,
$!       right after LBR_SHIMS.OBJ: the vector's BRW reaches 32K bytes.
$!    4. Run this procedure.
$!
$!  Never move an entry of LBR_VECTOR.MAR or change LBRSHR.OPT's GSMATCH:
$!  programs depend on both.
$!
$!  RUN and LINK find SYS$SHARE:LBRSHR.EXE before the copy built into
$!  govax, so the library this builds is the one programs use from then
$!  on. LBRSHR.EXE is a known image (STARTUP.COM installs it), and an image
$!  installed with privileges may use only a known one, so with CMKRNL
$!  the new version is installed in the old one's place; without it, ask
$!  the system manager to. To go back to govax's library, delete the
$!  versions you made, or start govax once with --system-initialize.
$!
$!  Usage: @SYS$SOURCES:BUILDLBRSHR
$!
$ on error then goto failed
$ saved_default = f$environment("DEFAULT")
$ set default sys$sources
$ library/create/macro rtlshim rtlshim
$ macro/nolist lbr_vector+rtlshim/library
$ macro/nolist lbr_shims+rtlshim/library
$ link/shareable=lbrshr/nosyslib/notraceback lbrshr/options
$ copy lbrshr.exe sys$share:lbrshr.exe
$ delete lbr_*.obj;*,lbrshr.exe;*,rtlshim.mlb;*
$ set default 'saved_default'
$ if f$privilege("CMKRNL")
$ then
$    install remove sys$share:lbrshr
$    install add sys$share:lbrshr/open/header_resident/shared
$ else
$    write sys$output "Without CMKRNL, LBRSHR.EXE is not installed again:"
$    write sys$output "an image installed with privileges can't use it yet"
$ endif
$ write sys$output "LBRSHR.EXE built and put in SYS$SHARE"
$ exit
$!
$ failed:
$ status = $status
$ set default 'saved_default'
$ write sys$output "LBRSHR.EXE was not built"
$ exit status
