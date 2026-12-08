$!  BUILDDCLSHR.COM - builds DCLSHR.EXE and TYPE.EXE from their sources in
$!  the directory this procedure is in, SYS$SYSROOT:[SYSHLP.EXAMPLES.DCLSHR]
$!  on the system volume.
$!
$!  DCLSHR.EXE is a shareable image of routines for DCL commands written as
$!  programs: its file list routines read a command's file parameter and
$!  its file selection qualifiers and give the command each file they
$!  select. TYPE.EXE is the TYPE command, a PL/I program that uses them.
$!  README.TXT says what each file is.
$!
$!  The shareable image is built first, from its transfer vector (MACRO)
$!  and its routines (PL/I), with the options in DCLSHR.OPT; then TYPE,
$!  linked against the DCLSHR.EXE just made, with the options in TYPE.OPT.
$!
$!  The images are left in the directory; with "INSTALL" as P1 they are
$!  also copied to SYS$SHARE:DCLSHR.EXE and SYS$SYSTEM:TYPE.EXE, where DCL
$!  finds them (new versions of govax's own; delete yours to go back). To
$!  change TYPE, copy the directory's files to one of your own, build
$!  there, and try your TYPE.EXE with RUN, or as a foreign command, before
$!  you install it: DCL runs SYS$SYSTEM:TYPE.EXE for every TYPE command.
$!
$!  Usage: @SYS$SYSROOT:[SYSHLP.EXAMPLES.DCLSHR]BUILDDCLSHR [INSTALL]
$!
$ on error then goto failed
$ saved_default = f$environment("DEFAULT")
$ here = f$environment("PROCEDURE")
$ set default 'f$parse(here,,,"DEVICE")''f$parse(here,,,"DIRECTORY")'
$ macro dclshr_vector
$ pli dclfiles
$ pli dclselect
$ link/shareable=dclshr dclshr/options
$ pli type
$ link type/options
$ delete *.obj;*
$ if f$edit(p1,"UPCASE") .nes. "INSTALL" then goto done
$ copy/quiet dclshr.exe sys$share:dclshr.exe
$ copy/quiet type.exe sys$system:type.exe
$ done:
$ set default 'saved_default'
$ write sys$output "DCLSHR.EXE and TYPE.EXE built"
$ exit
$!
$ failed:
$ status = $status
$ set default 'saved_default'
$ write sys$output "DCLSHR.EXE and TYPE.EXE were not built"
$ exit status
