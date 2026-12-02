$!  BUILDPCALC.COM - builds PCALC.EXE, the scientific calculator written in
$!  VAX-11 PL/I, from its sources in the directory this procedure is in,
$!  SYS$SYSROOT:[SYSHLP.EXAMPLES.PCALC] on the system volume.
$!
$!  PCALC is govax's example of a whole PL/I program: fcalc (in
$!  [SYSHLP.EXAMPLES.FCALC]) rewritten in PL/I, a file of external
$!  procedures for each of fcalc's modules, PCxxxx.PLI, and beside each an
$!  include file of what the others need from it, PCxxxx.INC, commented for
$!  a reader learning PL/I. HELP FCALC describes the calculator as a user
$!  sees it; govax's PL/I manual (section 18) describes PCALC as a program.
$!
$!  The files are compiled in the order below, fcalc's; each reads the
$!  include files it names with %INCLUDE, from this directory. PCALC must be
$!  compiled /G_FLOAT: its FLOAT BINARY(53) numbers need G_floating's range.
$!
$!  The image is left in the directory; with "INSTALL" as P1 it is also
$!  copied to SYS$SYSTEM:PCALC.EXE, where the PCALC symbol SYLOGIN.COM
$!  defines finds it (a new version of govax's own; delete yours to go
$!  back). To change PCALC, copy the directory's files to one of your own
$!  and run your copy of this procedure there.
$!
$!  Usage: @SYS$SYSROOT:[SYSHLP.EXAMPLES.PCALC]BUILDPCALC [INSTALL]
$!
$ on error then goto failed
$ saved_default = f$environment("DEFAULT")
$ here = f$environment("PROCEDURE")
$ set default 'f$parse(here,,,"DEVICE")''f$parse(here,,,"DIRECTORY")'
$ sources = "PCPLATFORM,PCMESSAGES,PCVALUES,PCARRAYS,PCLEXER,PCTREE," + -
    "PCSYMBOLS,PCFUNCS,PCPOLY,PCMATRIX,PCEVAL,PCNUMERIC,PCPLOT,PCSTATE,PCALC"
$ n = 0
$ compile:
$ file = f$element(n, ",", sources)
$ if file .eqs. "," then goto link
$ pli/g_float 'file'
$ n = n + 1
$ goto compile
$ link:
$ link/executable=pcalc pcalc,pcplatform,pcmessages,pcvalues,pcarrays,-
    pclexer,pctree,pcsymbols,pcfuncs,pcpoly,pcmatrix,pceval,pcnumeric,-
    pcplot,pcstate
$ delete *.obj;*
$ if f$edit(p1,"UPCASE") .eqs. "INSTALL" then copy/quiet pcalc.exe sys$system:pcalc.exe
$ set default 'saved_default'
$ write sys$output "PCALC.EXE built"
$ exit
$!
$ failed:
$ status = $status
$ set default 'saved_default'
$ write sys$output "PCALC.EXE was not built"
$ exit status
