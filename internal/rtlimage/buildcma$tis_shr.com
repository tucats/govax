$!  BUILDCMA$TIS_SHR.COM - builds CMA$TIS_SHR.EXE, govax's
$!  thread-independent services,
$!  from its sources in SYS$SOURCES, and puts it in SYS$SHARE.
$!
$!  The library this builds runs only on govax: most of its routines are
$!  stubs whose XFC instruction asks govax for the routine (RTLSHIM.MAR
$!  explains how), and govax has none of them yet, so each signals
$!  LIB$_NOTIMPL. Its transfer vector is VMS's, so programs
$!  linked against VMS's CMA$TIS_SHR.EXE run against it.
$!
$!  To move a routine to VAX code:
$!
$!    1. Delete the routine's line from CMA_SHIMS.MAR.
$!    2. Write the routine, an .ENTRY of the same name, in CMA_ERRNO.MAR, or in
$!       a module of its own, CMA_name.MAR, using RTLSHIM's
$!       $RTL_LIBRARY 9 and $RTL_CODE as CMA_ERRNO.MAR does.
$!    3. Add the module's MACRO line below and its object to CMA$TIS_SHR.OPT.
$!    4. Run this procedure.
$!
$!  Never move an entry of CMA_VECTOR.MAR or change CMA$TIS_SHR.OPT's GSMATCH:
$!  programs depend on both.
$!
$!  RUN and LINK find SYS$SHARE:CMA$TIS_SHR.EXE before the copy built into
$!  govax, so the library this builds is the one programs use from then
$!  on. CMA$TIS_SHR.EXE is a known image (STARTUP.COM installs it), and an image
$!  installed with privileges may use only a known one, so with CMKRNL
$!  the new version is installed in the old one's place; without it, ask
$!  the system manager to. To go back to govax's library, delete the
$!  versions you made, or start govax once with --system-initialize.
$!
$!  Usage: @SYS$SOURCES:BUILDCMA$TIS_SHR
$!
$ on error then goto failed
$ saved_default = f$environment("DEFAULT")
$ set default sys$sources
$ library/create/macro rtlshim rtlshim
$ macro/nolist cma_vector+rtlshim/library
$ macro/nolist cma_shims+rtlshim/library
$ macro/nolist cma_errno+rtlshim/library
$ link/shareable=cma$tis_shr/nosyslib/notraceback cma$tis_shr/options
$ copy cma$tis_shr.exe sys$share:cma$tis_shr.exe
$ delete cma_*.obj;*,cma$tis_shr.exe;*,rtlshim.mlb;*
$ set default 'saved_default'
$ if f$privilege("CMKRNL")
$ then
$    install remove sys$share:cma$tis_shr
$    install add sys$share:cma$tis_shr/open/header_resident
$ else
$    write sys$output "Without CMKRNL, CMA$TIS_SHR.EXE is not installed again:"
$    write sys$output "an image installed with privileges can't use it yet"
$ endif
$ write sys$output "CMA$TIS_SHR.EXE built and put in SYS$SHARE"
$ exit
$!
$ failed:
$ status = $status
$ set default 'saved_default'
$ write sys$output "CMA$TIS_SHR.EXE was not built"
$ exit status
